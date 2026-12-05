# TEST_CASES: LLNG-READY-T-009
use strict;
use warnings;
use Test::More;
use File::Temp qw(tempdir);
use JSON qw(encode_json decode_json);
use FindBin;
use lib "$FindBin::Bin/..";
require DirectoryWatch;

{ package TestAdapter;
  sub plan { $_[0]->{scans}++; return {remove => {type => 'remove'}, logout => {type => 'notify'}} }
  sub apply {
    my ($self, $action) = @_;
    # Deleting grants before the callback is durable would lose retries.
    my $state = Anas::LLNG::DirectoryJournal->load($self->{dir} . '/pending.json');
    die 'notification was not persisted' unless $state->{pending}->{logout};
    push @{$self->{applied}}, $action->{type};
    die 'temporary application outage' if $action->{type} eq 'notify' && $self->{fail};
    return {limitation => 'vikunja'} if $action->{type} eq 'notify' && $self->{limited};
    return;
  }
}
my $dir = tempdir(CLEANUP => 1);
my $path = "$dir/events.jsonl";
sub event {
    my ($seq) = @_;
    open my $fh, '>>', $path or die $!;
    print {$fh} encode_json({seq => $seq, op => 'Modify', dn => 'CN=test', attributes => ['member']}) . "\n";
    close $fh;
}
sub worker {
    my ($adapter) = @_;
    return Anas::LLNG::DirectoryWatch->new(state => $dir, adapter => $adapter, log => sub {},
        journal => Anas::LLNG::DirectoryJournal->new(path => $path, attributes => {member => 1}));
}
my $adapter = bless {dir => $dir, fail => 1, applied => []}, 'TestAdapter';
my $watch = worker($adapter);
event(1);
$watch->tick(100);
is($watch->{cursor}, 1, 'durable plan commits journal although a receiver fails');
{ open my $hf, '<', "$dir/health.json"; my $hh = do {local $/; decode_json(<$hf>)}; close $hf;
  is($hh->{pending}, 1, 'health counts the pending callback');
  is($hh->{oldest_pending}, 100, 'health exposes the oldest pending item');
  like($hh->{last_error}->{error}, qr/\Atemporary application outage\z/, 'health keeps only the fixed error class'); }
@{$adapter->{applied}} = ();
$watch->tick(105);
is_deeply($adapter->{applied}, ['notify'], 'first retry after 5 seconds');
$watch->tick(110); $watch->tick(114);
is_deeply($adapter->{applied}, ['notify'], 'second retry backs off to 10 seconds');
$watch->tick(115);
is_deeply($adapter->{applied}, ['notify', 'notify'], 'retry continues after backoff');
@{$adapter->{applied}} = ('remove', 'notify');
is_deeply($adapter->{applied}, ['remove', 'notify'], 'native grant removal precedes callback');
ok(-f "$dir/pending.json", 'failed callback retained durably');
my $restart = worker($adapter);
ok($restart->{pending}->{logout}, 'restart restores pending callback');
$adapter->{fail} = 0;
$restart->tick(101);
is($restart->{cursor}, 1, 'successful retry commits after restart');
is(scalar(keys %{$restart->{pending}}), 0, 'acknowledged callback cleared');
my $scans = $adapter->{scans};
event(2); $restart->tick(106);
event(3); $restart->tick(107);
event(4); $restart->tick(108);
is($adapter->{scans}, $scans, 'burst is debounced');
$restart->tick(111);
is($adapter->{scans}, $scans + 1, 'continuing burst cannot postpone indefinitely');
is($restart->{cursor}, 4, 'single successful reconcile covers burst');
$restart->tick(412);
is($adapter->{scans}, $scans + 2, 'periodic authoritative reconcile without events');
open my $bad, '>', "$dir/cursor.json"; print {$bad} '{broken'; close $bad;
my $recovered = worker($adapter);
is($recovered->{cursor}, 0, 'corrupt cursor triggers full reconciliation');
$recovered->tick(413);
is($recovered->{cursor}, 4, 'full reconciliation establishes a valid cursor');
$adapter->{limited} = 1;
event(5); $recovered->tick(418); $recovered->tick(423);
is($recovered->{cursor}, 5, 'accepted unsupported client does not block event acknowledgement');
my $limited = worker($adapter);
is_deeply($limited->{limitations}, {vikunja => {reason => 'no-backchannel', last_seen => 423}},
    'accepted limitation survives restart separately from pending failures');
is(scalar(keys %{$limited->{pending}}), 0, 'accepted limitation does not remain a failed callback');
open my $health, '<', "$dir/health.json"; my $h = do {local $/; decode_json(<$health>)}; close $health;
is_deeply($h->{limited_clients}, ['vikunja'], 'health exposes the accepted client limitation');

{ package PolicyRetryAdapter;
  sub plan { {policy => {type => 'notify', policy_cutoff => ++$_[0]->{cutoff}}} }
  sub apply {
    my ($self, $action) = @_;
    push @{$self->{attempts}}, $action->{policy_cutoff};
    die 'receiver unavailable' unless $self->{ready};
  }
}
my $policy_dir = tempdir(CLEANUP => 1);
my $policy_adapter = bless {cutoff => 100, attempts => []}, 'PolicyRetryAdapter';
my $policy_worker = sub {
    Anas::LLNG::DirectoryWatch->new(state => $policy_dir, adapter => $policy_adapter,
        journal => Anas::LLNG::DirectoryJournal->new(path => $path, attributes => {member => 1}), log => sub {});
};
my $pending_policy = $policy_worker->();
$pending_policy->tick(1000);
$pending_policy->tick(1301);
is_deeply($policy_adapter->{attempts}, [101, 101], 'full reconciliation during outage cannot move the captured policy cutoff');
my $resumed_policy = $policy_worker->();
$policy_adapter->{ready} = 1;
$resumed_policy->tick(1302);
is($policy_adapter->{attempts}->[-1], 101, 'restart delivers the original cutoff even when a new plan was generated');
is(scalar(keys %{$resumed_policy->{pending}}), 0, 'only successful receiver acknowledgement clears policy delivery');
# Failed ordinary logouts handed over by the portal join the durable plan.
{ package OutboxAdapter;
  sub plan { {} }
  sub takeLogouts { $_[0]->{recipients}->takeLogouts }
  sub apply { my ($self, $action) = @_; push @{$self->{sent}}, $action->{session}->{_oidc_sid};
    die "receiver down\n" if $self->{down}; return }
}
{
    require Anas::LLNG::PolicyRecipients;
    my $state = tempdir(CLEANUP => 1);
    my $recipients = Anas::LLNG::PolicyRecipients->new(dir => $state);
    $recipients->queueLogout({type => 'notify', rp => 'rp', client => 'app',
        session => {anasIdentityAnchor => 'a', _oidc_logout_sub => 'a', _oidc_sid => 'sid-1'}});
    my @files = glob("$state/logout-outbox/*.json");
    is(scalar @files, 1, 'portal hands a failed logout to the shared private directory');
    is((stat $files[0])[2] & 0777, 0600, 'queued logout is private');
    my $outbox = bless {recipients => $recipients, down => 1, sent => []}, 'OutboxAdapter';
    my $w = Anas::LLNG::DirectoryWatch->new(state => $state, adapter => $outbox, log => sub {},
        journal => Anas::LLNG::DirectoryJournal->new(path => "$state/none.jsonl", attributes => {}));
    $w->{reconciled} = 1000;
    $w->tick(1001);
    is_deeply($outbox->{sent}, ['sid-1'], 'queued logout is attempted');
    ok(!glob("$state/logout-outbox/*.json"), 'handoff file removed once the plan owns it');
    my ($key) = keys %{Anas::LLNG::DirectoryJournal->load("$state/pending.json")->{pending}};
    like($key, qr/\Alogout:[0-9a-f]{32}\z/, 'failed delivery stays in the durable plan');
    $w->tick(1003);
    is(scalar @{$outbox->{sent}}, 1, 'retry waits for backoff');
    $outbox->{down} = 0;
    $w->tick(1007);
    is_deeply($outbox->{sent}, ['sid-1', 'sid-1'], 'receiver back up receives the same sid');
    is(scalar keys %{Anas::LLNG::DirectoryJournal->load("$state/pending.json")->{pending}}, 0, 'delivered logout leaves the plan');
}
done_testing;
