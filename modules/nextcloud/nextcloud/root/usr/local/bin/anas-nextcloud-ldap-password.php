<?php
declare(strict_types=1);

// Use the unchanged native command and encrypted LDAP configuration storage.
// Only PHP's in-memory console input contains the stdin password, never OS argv.
if (PHP_SAPI !== 'cli' || $argc !== 2 || !preg_match('/^[A-Za-z0-9_-]{1,64}$/D', $argv[1])) {
    fwrite(STDERR, "Invalid managed LDAP configuration\n");
    exit(2);
}
$anasLDAPConfigId = $argv[1];
$anasLDAPPassword = stream_get_contents(STDIN);
if ($anasLDAPPassword === false || $anasLDAPPassword === '') {
    fwrite(STDERR, "Missing managed LDAP credential\n");
    exit(2);
}
define('OC_CONSOLE', 1);
try {
    require '/var/www/html/lib/base.php';
    $input = new \Symfony\Component\Console\Input\ArgvInput([
        'occ', 'ldap:set-config', $anasLDAPConfigId,
        'ldapAgentPassword', $anasLDAPPassword,
    ]);
    $output = new \Symfony\Component\Console\Output\NullOutput();
    $bootstrapOutput = new \Symfony\Component\Console\Output\ConsoleOutput(
        \Symfony\Component\Console\Output\OutputInterface::VERBOSITY_QUIET,
    );
    $bootstrapOutput->setErrorOutput($output);
    $application = \OC::$server->get(\OC\Console\Application::class);
    $application->setAutoExit(false);
    $application->loadCommands($input, $bootstrapOutput);
    exit($application->run($input, $output));
} catch (\Throwable $error) {
    fwrite(STDERR, "Managed LDAP credential update failed\n");
    exit(1);
}
