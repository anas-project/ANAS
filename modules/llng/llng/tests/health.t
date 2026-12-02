# TEST_CASES: LLNG-READY-T-009
use strict;
use warnings;
use Test::More;
use File::Temp qw(tempdir);
use JSON qw(encode_json);

my $state = tempdir(CLEANUP => 1);
sub probe {
    my ($document) = @_;
    unlink "$state/health.json";
    if (defined $document) {
        open my $fh, '>', "$state/health.json" or die $!;
        print {$fh} ref($document) ? encode_json($document) : $document;
        close $fh or die $!;
    }
    my $pid = fork;
    die 'fork failed' unless defined $pid;
    unless ($pid) {
        # Reject even an attempted load of the large portal dependency tree.
        $INC{'Lemonldap/NG/Portal.pm'} = undef;
        local $ENV{LLNG_DIRWATCH_STATE_DIR} = $state;
        @ARGV = ('--healthcheck');
        open STDERR, '>', '/dev/null' or exit 99;
        do '/opt/anas/directory-watch.pl';
        exit 98; # The health branch must always return an explicit status.
    }
    waitpid $pid, 0;
    return $? >> 8;
}
is(probe({checked => time, pending => 0}), 0, 'fresh healthy status needs no portal initialization');
isnt(probe({checked => time, pending => 1}), 0, 'pending revocation still rejects readiness');
isnt(probe({checked => time - 361, pending => 0}), 0, 'stale status still rejects readiness');
isnt(probe(undef), 0, 'missing status still rejects readiness');
isnt(probe('{invalid'), 0, 'corrupt status still rejects readiness');
done_testing;
