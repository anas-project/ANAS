#!/usr/bin/perl
use strict;
use warnings;

my $action = shift @ARGV // '';
die "invalid LLNG configuration operation\n"
    unless !@ARGV && $action =~ /\A(?:set|addKey|delKey)\z/;
binmode STDIN;
my $body = do { local $/; <STDIN> };
die "missing LLNG configuration input\n" unless defined($body) && $body =~ /\0\z/;
my @values = split /\0/, $body, -1;
pop @values;

# Keep the same pinned native CLI, including its UID/GID handling and save/
# reload semantics. Only its in-process arguments contain configuration values.
@ARGV = ('--user=www-data', '--group=www-data', '-yes', '1', '-force', '1', $action, @values);
open my $errors, '>&', \*STDERR or die "LLNG configuration output unavailable\n";
open STDOUT, '>', '/dev/null' or die "LLNG configuration output unavailable\n";
open STDERR, '>', '/dev/null' or die "LLNG configuration output unavailable\n";
my $native = '/usr/share/lemonldap-ng/bin/lemonldap-ng-cli';
if (!-r $native) {
    print {$errors} "LLNG native configuration entry unavailable\n";
    exit 1;
}
my $completed = eval {
    require Lemonldap::NG::Common::Conf;
    my $save = Lemonldap::NG::Common::Conf->can('saveConf')
        or die "LLNG configuration persistence unavailable\n";
    # The pinned Manager CLI reports some save failures only on stderr and
    # then returns normally. Preserve its native save/reload implementation,
    # but make every non-positive storage result fail this configuration step.
    no warnings qw(redefine once);
    local *Lemonldap::NG::Common::Conf::saveConf = sub {
        my $result = $save->(@_);
        die "LLNG configuration persistence failed\n"
            unless defined($result) && $result > 0;
        return $result;
    };
    do $native;
    die $@ if $@;
    1;
};
if (!$completed) {
    print {$errors} "LLNG configuration $action failed\n";
    exit 1;
}
