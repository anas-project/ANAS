<?php
declare(strict_types=1);

// Mounted as lib/base.php in an isolated PHP container. Use the real bundled
// Symfony input/output classes; substitute only application bootstrapping.
require '/usr/src/nextcloud/3rdparty/autoload.php';
class LDAPFixtureApplication {
    private bool $autoExit = true;
    public function setAutoExit(bool $value): void { $this->autoExit = $value; }
    public function loadCommands(\Symfony\Component\Console\Input\InputInterface $input, \Symfony\Component\Console\Output\ConsoleOutputInterface $output): void {
        if ($output->getVerbosity() !== \Symfony\Component\Console\Output\OutputInterface::VERBOSITY_QUIET ||
            !($output->getErrorOutput() instanceof \Symfony\Component\Console\Output\NullOutput)) {
            throw new \RuntimeException('native bootstrap output was not suppressed');
        }
        // Nextcloud first binds the global definition, which knows only the
        // command argument. Its native ArgvInput defers the remaining values
        // until Symfony binds the selected command's complete definition.
        try {
            $input->bind(new \Symfony\Component\Console\Input\InputDefinition([
                new \Symfony\Component\Console\Input\InputArgument('command'),
            ]));
        } catch (\RuntimeException $error) {
        }
        $input->bind(new \Symfony\Component\Console\Input\InputDefinition(array_map(
            fn($name) => new \Symfony\Component\Console\Input\InputArgument($name, \Symfony\Component\Console\Input\InputArgument::REQUIRED),
            ['command', 'configID', 'configKey', 'configValue'],
        )));
    }
    public function run($input, $output): int {
        $expected = 'virtual-ldap-password-not-a-credential';
        if ($this->autoExit || $input->getArguments() !== [
            'command' => 'ldap:set-config', 'configID' => 's01',
            'configKey' => 'ldapAgentPassword', 'configValue' => $expected,
        ] || str_contains(file_get_contents('/proc/self/cmdline'), $expected) ||
            str_contains(implode(' ', $_SERVER['argv']), $expected)) {
            throw new \RuntimeException('LDAP stdin console boundary failed');
        }
        $output->writeln($expected); // NullOutput must discard native output.
        echo "LDAP stdin console boundary passed\n";
        return 0;
    }
}
class LDAPFixtureServer {
    public function get(string $id): LDAPFixtureApplication {
        if ($id !== \OC\Console\Application::class) { throw new \RuntimeException('unexpected service'); }
        return new LDAPFixtureApplication();
    }
}
class OC { public static $server; }
OC::$server = new LDAPFixtureServer();
