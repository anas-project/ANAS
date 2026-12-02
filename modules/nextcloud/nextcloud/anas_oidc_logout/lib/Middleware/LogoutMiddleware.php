<?php
declare(strict_types=1);
namespace OCA\AnasOIDCLogout\Middleware;

use OCA\AnasOIDCLogout\Controller\LogoutController;
use OCP\AppFramework\Controller;
use OCP\AppFramework\Http\Response;
use OCP\AppFramework\Middleware;

class LogoutResponse extends \Exception {
    public function __construct(public readonly Response $response) {
        parent::__construct('managed OIDC logout');
    }
}

class LogoutMiddleware extends Middleware {
    public function __construct(private LogoutController $logout) {}

    public function beforeController(Controller $controller, string $methodName) {
        if (is_a($controller, 'OCA\\UserOIDC\\Controller\\LoginController') && $methodName === 'singleLogoutService') {
            $response = $this->logout->start();
            if ($response !== null) {
                throw new LogoutResponse($response);
            }
        }
    }

    public function afterException(Controller $controller, string $methodName, \Exception $exception) {
        if ($exception instanceof LogoutResponse) {
            return $exception->response;
        }
        throw $exception;
    }
}
