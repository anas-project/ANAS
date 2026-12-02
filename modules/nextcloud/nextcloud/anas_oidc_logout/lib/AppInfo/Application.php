<?php
declare(strict_types=1);
namespace OCA\AnasOIDCLogout\AppInfo;

use OCA\AnasOIDCLogout\Middleware\LogoutMiddleware;
use OCP\AppFramework\App;
use OCP\AppFramework\Bootstrap\IBootstrap;
use OCP\AppFramework\Bootstrap\IBootContext;
use OCP\AppFramework\Bootstrap\IRegistrationContext;

class Application extends App implements IBootstrap {
    public function __construct(array $urlParams = []) {
        parent::__construct('anas_oidc_logout', $urlParams);
    }
    public function register(IRegistrationContext $context): void {
        $context->registerMiddleware(LogoutMiddleware::class, true);
    }
    public function boot(IBootContext $context): void {}
}
