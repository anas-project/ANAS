<?php
declare(strict_types=1);
namespace OCA\AnasOIDCLogout\Controller;

use OCA\UserOIDC\Db\Provider;
use OCA\UserOIDC\Db\ProviderMapper;
use OCA\UserOIDC\Db\SessionMapper;
use OCA\UserOIDC\Service\DiscoveryService;
use OCP\AppFramework\Controller;
use OCP\AppFramework\Http\Attribute\NoAdminRequired;
use OCP\AppFramework\Http\Attribute\NoCSRFRequired;
use OCP\AppFramework\Http\Attribute\PublicPage;
use OCP\AppFramework\Http\Attribute\UseSession;
use OCP\AppFramework\Http\DataDisplayResponse;
use OCP\AppFramework\Http\RedirectResponse;
use OCP\AppFramework\Http\Response;
use OCP\AppFramework\Utility\ITimeFactory;
use OCP\IConfig;
use OCP\IRequest;
use OCP\ISession;
use OCP\IURLGenerator;
use OCP\IUserSession;
use OCP\Security\ISecureRandom;

class LogoutController extends Controller {
    private const COOKIE = '__Host-anas_oidc_logout';
    private const TTL = 300;

    public function __construct(
        IRequest $request,
        private ProviderMapper $providers,
        private SessionMapper $sessions,
        private DiscoveryService $discovery,
        private ISession $session,
        private IUserSession $users,
        private IURLGenerator $urls,
        private IConfig $config,
        private ISecureRandom $random,
        private ITimeFactory $clock,
    ) {
        parent::__construct('anas_oidc_logout', $request);
    }

    // Called only for the native user_oidc SLS controller by the middleware.
    public function start(): ?Response {
        $id = $this->session->get('oidc.providerid');
        if ($id === null) {
            return null; // Local recovery users and other backends stay native.
        }
        $provider = $this->providers->getProvider((int)$id);
        if ($provider->getIdentifier() !== 'anas') {
            return null;
        }
        $idToken = $this->session->get('oidc.id_token');
        $this->sessions->deleteFromNcSessionId($this->session->getId());
        $this->users->logout();
        $this->session->clear();

        $context = [
            'state' => $this->random->generate(64, ISecureRandom::CHAR_ALPHANUMERIC),
            'expires' => $this->clock->getTime() + self::TTL,
            'provider' => (int)$id,
            'client' => $provider->getClientId(),
            'discovery' => $provider->getDiscoveryEndpoint(),
            'return' => $provider->getPostLogoutUri(),
        ];
        // The one-time state lives only in the signed cookie below. Requests still in
        // flight from the old page may rewrite the server session (Redis, no locking),
        // so the callback must not depend on it.
        // Commit the local revocation and anonymous flow before a slow IAM call.
        $this->session->close();
        // Discovery is deliberately after the local token/session revocation.
        $response = $this->redirectToIAM($provider, $context, is_string($idToken) ? $idToken : null);
        $expires = (new \DateTime())->setTimestamp($context['expires']);
        $response->addCookie(self::COOKIE, $this->encodeContext($context), $expires, 'Lax');
        return $this->privateResponse($response);
    }

    #[PublicPage]
    #[NoAdminRequired]
    #[NoCSRFRequired]
    #[UseSession]
    public function complete(string $state = ''): Response {
        $context = $this->readContext($state);
        if ($context === null) {
            return $this->message('Invalid or expired sign-out response / 退出响应无效或已过期', 403);
        }
        if ($this->users->isLoggedIn()) {
            return $this->message('A new session is active. Sign out again / 已有新登录，请重新退出', 409);
        }
        $provider = $this->managedProvider($context);
        if ($provider === null) {
            return $this->message('Sign-out configuration changed / 退出配置已改变', 409);
        }
        $target = $provider->getPostLogoutUri() ?: $this->urls->getAbsoluteURL('/');
        $response = new RedirectResponse($target);
        $response->addCookie(self::COOKIE, '', (new \DateTime())->setTimestamp(1), 'Lax');
        return $this->privateResponse($response);
    }

    #[PublicPage]
    #[NoAdminRequired]
    #[NoCSRFRequired]
    #[UseSession]
    public function retry(string $state = ''): Response {
        $context = $this->readContext($state);
        if ($context === null || $this->users->isLoggedIn()) {
            return $this->message('Invalid or expired sign-out request / 退出请求无效或已过期', 403);
        }
        $provider = $this->managedProvider($context);
        if ($provider === null) {
            return $this->message('Sign-out configuration changed / 退出配置已改变', 409);
        }
        $this->session->close();
        // A retry uses the IAM's browser session and client_id; no ID token is
        // retained in the cookie, application database, or URL of this page.
        return $this->privateResponse($this->redirectToIAM($provider, $context, null));
    }

    private function redirectToIAM(Provider $provider, array $context, ?string $idToken): Response {
        try {
            $metadata = $this->discovery->obtainDiscovery($provider);
            $endpoint = $provider->getEndSessionEndpoint() ?: ($metadata['end_session_endpoint'] ?? '');
            $parts = parse_url($endpoint);
            if (!is_array($parts) || ($parts['scheme'] ?? '') !== 'https' || empty($parts['host']) || isset($parts['user']) || isset($parts['fragment'])) {
                throw new \RuntimeException('no secure registered end-session endpoint');
            }
            $parameters = [
                'post_logout_redirect_uri' => $this->urls->linkToRouteAbsolute('anas_oidc_logout.logout.complete'),
                'client_id' => $provider->getClientId(),
                'state' => $context['state'],
            ];
            if ($idToken !== null && $idToken !== '') {
                $parameters['id_token_hint'] = $idToken;
            }
            return new RedirectResponse($endpoint . (str_contains($endpoint, '?') ? '&' : '?') . http_build_query($parameters, '', '&', PHP_QUERY_RFC3986));
        } catch (\Throwable $error) {
            $retry = $this->urls->linkToRouteAbsolute('anas_oidc_logout.logout.retry', ['state' => $context['state']]);
            return $this->message('Nextcloud signed out; unified sign-out is incomplete / Nextcloud 已退出，统一退出未完成', 200, $retry);
        }
    }

    private function managedProvider(array $context): ?Provider {
        try {
            $provider = $this->providers->getProvider($context['provider']);
            return $provider->getIdentifier() === 'anas' && $provider->getClientId() === $context['client'] &&
                $provider->getDiscoveryEndpoint() === $context['discovery'] && $provider->getPostLogoutUri() === $context['return'] ? $provider : null;
        } catch (\Throwable $error) {
            return null;
        }
    }

    private function encodeContext(array $context): string {
        $body = base64_encode(json_encode($context, JSON_THROW_ON_ERROR));
        return $body . '.' . hash_hmac('sha256', $body, $this->config->getSystemValueString('secret'));
    }

    private function readContext(string $state): ?array {
        $cookie = $this->request->getCookie(self::COOKIE);
        if (!is_string($cookie) || strlen($cookie) > 2048 || !preg_match('/^[A-Za-z0-9]{64}$/D', $state)) {
            return null;
        }
        $parts = explode('.', $cookie);
        if (count($parts) !== 2 || !hash_equals(hash_hmac('sha256', $parts[0], $this->config->getSystemValueString('secret')), $parts[1])) {
            return null;
        }
        $body = base64_decode($parts[0], true);
        $context = $body === false ? null : json_decode($body, true);
        if (!is_array($context) || !is_string($context['state'] ?? null) || !is_int($context['provider'] ?? null) ||
            !is_string($context['client'] ?? null) || !array_key_exists('discovery', $context) || !array_key_exists('return', $context) ||
            !is_int($context['expires'] ?? null) || $context['expires'] <= $this->clock->getTime() ||
            $context['expires'] > $this->clock->getTime() + self::TTL || !hash_equals($context['state'], $state)) {
            return null;
        }
        // Accepted residual risk: within the TTL the same browser, holding this
        // cookie, can replay the callback; it only repeats the local redirect.
        return $context;
    }

    private function message(string $message, int $status, ?string $retry = null): Response {
        $html = '<!doctype html><meta charset="utf-8"><title>Sign out / 退出</title><h1>' . htmlspecialchars($message, ENT_QUOTES, 'UTF-8') . '</h1>';
        if ($retry !== null) {
            $html .= '<p><a href="' . htmlspecialchars($retry, ENT_QUOTES, 'UTF-8') . '">Retry unified sign-out / 重试统一退出</a></p>';
        }
        return $this->privateResponse(new DataDisplayResponse($html, $status, ['Content-Type' => 'text/html; charset=utf-8']));
    }

    private function privateResponse(Response $response): Response {
        $response->addHeader('Cache-Control', 'no-store');
        $response->addHeader('Referrer-Policy', 'no-referrer');
        return $response;
    }
}
