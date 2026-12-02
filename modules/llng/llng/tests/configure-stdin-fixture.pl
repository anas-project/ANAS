use strict;
use warnings;
my $value = "virtual-llng-secret\nwith-quotes\"";
my @expected = ('--user=www-data', '--group=www-data', '-yes', '1', '-force', '1', 'addKey',
    'oidcRPMetaDataOptions/fixture', 'oidcRPMetaDataOptionsClientSecret', $value,
    'oidcRPMetaDataOptions/fixture', 'oidcRPMetaDataOptionsLogoutUrl', '');
die "native input changed\n" unless @ARGV == @expected && join("\0", @ARGV) eq join("\0", @expected);
open my $proc, '<', '/proc/self/cmdline' or die "process arguments unavailable\n";
my $command = do { local $/; <$proc> };
die "fixture value in OS argv\n" if index($command, 'virtual-llng-secret') >= 0;
if (exists $ENV{ANAS_LLNG_SAVE_RESULT}) {
    require Lemonldap::NG::Common::Conf;
    Lemonldap::NG::Common::Conf->saveConf({});
}
die "$value\n" if $ENV{ANAS_LLNG_CLI_FIXTURE_FAIL};
print STDOUT "$value\n";
print STDERR "$value\n";
1;
