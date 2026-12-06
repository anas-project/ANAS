<?php
declare(strict_types=1);

// Execute the shipped controller with isolated Nextcloud service doubles. The
// real AppFramework, cookie attributes and OIDC flow also require container E2E.
namespace OCP {
    interface IRequest { public function getCookie($name); }
    interface IConfig { public function getSystemValueString($key); }
    interface ISession { public function get($key); public function getId(); public function set($key, $value); public function remove($key); public function clear(); public function close(); }
    interface IUserSession { public function logout(); public function isLoggedIn(); }
    interface IURLGenerator { public function linkToRouteAbsolute($name, $args = []); public function getAbsoluteURL($path); }
}
namespace OCP\Security {
    interface ISecureRandom { public const CHAR_ALPHANUMERIC = 'abcdefghijklmnopqrstuvwxyz0123456789'; public function generate($length, $characters); }
}
namespace OCP\AppFramework\Utility { interface ITimeFactory { public function getTime(); } }
namespace OCP\AppFramework {
    class Controller { public function __construct($name, protected $request) {} }
}
namespace OCP\AppFramework\Http {
    class Response {
        public array $headers = [];
        public array $cookies = [];
        public function __construct(public int $status = 200) {}
        public function addHeader($key, $value) { $this->headers[$key] = $value; }
        public function addCookie($name, $value, $expireDate = null, $sameSite = 'Lax') { $this->cookies[$name] = $value; }
    }
    class DataDisplayResponse extends Response {
        public function __construct(public string $data, int $status, array $headers) { parent::__construct($status); $this->headers = $headers; }
    }
    class RedirectResponse extends Response {
        public function __construct(public string $target) { parent::__construct(302); }
    }
}
namespace OCA\UserOIDC\Db {
    class Provider {
        public string $identifier = 'anas';
        public string $client = 'virtual-client';
        public function getIdentifier() { return $this->identifier; }
        public function getClientId() { return $this->client; }
        public function getDiscoveryEndpoint() { return 'https://auth.example.test/.well-known/openid-configuration'; }
        public function getPostLogoutUri() { return 'https://portal.example.test/signed-out?native=1'; }
        public function getEndSessionEndpoint() { return ''; }
    }
    class ProviderMapper {
        public function __construct(public Provider $provider) {}
        public function getProvider(int $id): Provider { if ($id !== 1) { throw new \RuntimeException('unknown'); } return $this->provider; }
    }
    class SessionMapper {
        public function deleteFromNcSessionId($id) { $GLOBALS['events'][] = 'delete-token'; }
    }
}
namespace OCA\UserOIDC\Service {
    class DiscoveryService {
        public bool $failed = false;
        public string $endpoint = 'https://auth.example.test/logout';
        public function obtainDiscovery($provider): array {
            $GLOBALS['events'][] = 'discovery';
            if ($this->failed) { throw new \RuntimeException('virtual IAM unavailable'); }
            return ['end_session_endpoint' => $this->endpoint];
        }
    }
}
namespace {
    require dirname(__DIR__) . '/nextcloud/anas_oidc_logout/lib/Controller/LogoutController.php';
    function check(bool $value, string $message): void { if (!$value) { throw new \RuntimeException($message); } }
    function fixture(): array {
        $GLOBALS['events'] = [];
        $request = new class implements \OCP\IRequest { public array $cookies = []; public function getCookie($name) { return $this->cookies[$name] ?? null; } };
        $session = new class implements \OCP\ISession {
            public array $values = ['oidc.providerid' => 1, 'oidc.id_token' => 'virtual-token-not-a-credential'];
            public function get($key) { return $this->values[$key] ?? null; }
            public function getId() { return 'virtual-session'; }
            public function set($key, $value) { $this->values[$key] = $value; }
            public function remove($key) { unset($this->values[$key]); }
            public function clear() { $GLOBALS['events'][] = 'clear'; $this->values = []; }
            public function close() { $GLOBALS['events'][] = 'commit'; }
        };
        $users = new class implements \OCP\IUserSession {
            public bool $loggedIn = true;
            public function logout() { $GLOBALS['events'][] = 'logout'; $this->loggedIn = false; }
            public function isLoggedIn() { return $this->loggedIn; }
        };
        $urls = new class implements \OCP\IURLGenerator {
            public function linkToRouteAbsolute($name, $args = []) { return 'https://cloud.example.test/' . $name . ($args ? '?' . http_build_query($args) : ''); }
            public function getAbsoluteURL($path) { return 'https://cloud.example.test' . $path; }
        };
        $config = new class implements \OCP\IConfig { public function getSystemValueString($key) { return 'virtual-test-hmac-key'; } };
        $random = new class implements \OCP\Security\ISecureRandom { public function generate($length, $characters) { return str_repeat('a', $length); } };
        $clock = new class implements \OCP\AppFramework\Utility\ITimeFactory { public int $now = 1700000000; public function getTime() { return $this->now; } };
        $provider = new \OCA\UserOIDC\Db\Provider();
        $discovery = new \OCA\UserOIDC\Service\DiscoveryService();
        $controller = new \OCA\AnasOIDCLogout\Controller\LogoutController($request, new \OCA\UserOIDC\Db\ProviderMapper($provider), new \OCA\UserOIDC\Db\SessionMapper(), $discovery, $session, $users, $urls, $config, $random, $clock);
        return compact('controller', 'request', 'session', 'users', 'provider', 'discovery', 'clock');
    }
    $checks = [];
    $f = fixture();
    $response = $f['controller']->start();
    check($GLOBALS['events'] === ['delete-token', 'logout', 'clear', 'commit', 'discovery'], 'discovery preceded durable local logout');
    check($response->status === 302 && str_contains($response->target, 'state=' . str_repeat('a', 64)), 'secure redirect lacks bound state');
    check($response->headers['Cache-Control'] === 'no-store', 'logout response is cacheable');
    check(!str_contains(implode('', $response->cookies), 'virtual-token'), 'ID token retained in cookie');
    $f['request']->cookies = $response->cookies;
    check($f['controller']->complete(str_repeat('b', 64))->status === 403, 'wrong state accepted');
    $original = $f['request']->cookies;
    // In-flight requests from the old page may rewrite the server session; the
    // signed cookie alone must still complete the callback.
    $f['session']->values = ['unrelated' => 'rewritten by an in-flight request'];
    $done = $f['controller']->complete(str_repeat('a', 64));
    check($done->status === 302, 'matching callback rejected after session rewrite');
    check(($done->cookies['__Host-anas_oidc_logout'] ?? null) === '', 'completion did not clear the state cookie');
    $f['request']->cookies = $done->cookies;
    check($f['controller']->complete(str_repeat('a', 64))->status === 403, 'callback replayed after the browser cleared its cookie');
    // Accepted residual risk: the same browser still holding the cookie may
    // replay within the TTL (it only repeats the local redirect), never after it.
    $f['request']->cookies = $original;
    check($f['controller']->complete(str_repeat('a', 64))->status === 302, 'same-browser replay inside the TTL changed behaviour');
    $f['clock']->now += 300;
    check($f['controller']->complete(str_repeat('a', 64))->status === 403, 'replay accepted after the TTL');
    $checks[] = 'local-first/state/wrong-state/session-rewrite/replay-after-clear/replay-within-ttl/replay-after-ttl/no-token-cookie/no-store';

    $f = fixture(); $f['discovery']->failed = true;
    $response = $f['controller']->start();
    check(!$f['users']->loggedIn && $response->status === 200 && str_contains($response->data, 'incomplete'), 'IAM failure did not retain local sign-out');
    $f['request']->cookies = $response->cookies;
    $f['discovery']->failed = false;
    $retry = $f['controller']->retry(str_repeat('a', 64));
    check($retry->status === 302 && !str_contains($retry->target, 'id_token_hint'), 'retry retained token or could not resume');
    $f['clock']->now += 300;
    check($f['controller']->complete(str_repeat('a', 64))->status === 403, 'expiry boundary accepted');
    $checks[] = 'IAM-failure/retry/expiry';

    foreach (['new-login', 'client-change', 'foreign-browser', 'tampered-cookie'] as $scenario) {
        $f = fixture(); $response = $f['controller']->start(); $f['request']->cookies = $response->cookies;
        if ($scenario === 'new-login') { $f['users']->loggedIn = true; }
        if ($scenario === 'client-change') { $f['provider']->client = 'replacement-client'; }
        if ($scenario === 'foreign-browser') { $f['request']->cookies = []; } // another browser has no state cookie
        if ($scenario === 'tampered-cookie') { $f['request']->cookies['__Host-anas_oidc_logout'] .= 'changed'; }
        check(in_array($f['controller']->complete(str_repeat('a', 64))->status, [403, 409], true), $scenario . ' accepted');
        $checks[] = $scenario;
    }
    $f = fixture(); $f['discovery']->endpoint = 'http://auth.example.test/logout';
    check($f['controller']->start()->status === 200 && !$f['users']->loggedIn, 'insecure IAM endpoint used');
    $f = fixture(); $f['provider']->identifier = 'unmanaged';
    check($f['controller']->start() === null && $f['users']->loggedIn, 'other provider was intercepted');
    $f = fixture(); $f['session']->values = [];
    check($f['controller']->start() === null && $f['users']->loggedIn, 'recovery session was intercepted');
    $checks[] = 'insecure-endpoint/other-provider/recovery';
    echo json_encode(['passed' => true, 'checks' => $checks], JSON_THROW_ON_ERROR) . "\n";
}
