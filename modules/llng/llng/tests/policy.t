# TEST_CASES: LLNG-READY-T-009
use strict;
use warnings;
use Test::More;
use POSIX ();
use File::Temp qw(tempdir);
use JSON qw(decode_json);
use FindBin;
use lib "$FindBin::Bin/..";
use Anas::LLNG::PolicyRecipients;
require DirectoryRevoke;

my $anchor = '11111111-2222-4333-8444-555555555555';
my $dir = tempdir(CLEANUP => 1);
my $recipients = Anas::LLNG::PolicyRecipients->new(dir => $dir);
my $key = $recipients->key($anchor, 'photos');
$recipients->register($anchor, 'photos', {allowed => 1, admin => 1});
is($recipients->records->{$key}->{version}, 1, 'first real authorization remembers its recipient');
$recipients->register($anchor, 'photos', {allowed => 0, admin => 0});
is_deeply($recipients->records->{$key}->{state}, {allowed => 1, admin => 1}, 'another login cannot hide a pending policy transition');
is((stat "$dir/policy-recipients.json")[2] & 0777, 0600, 'recipient references stay private');
$recipients->advance($key, 1, {allowed => 0, admin => 0});
$recipients->advance($key, 1, {allowed => 0, admin => 0});
is($recipients->records->{$key}->{version}, 2, 'committed update can be retried without duplicating a transition');
$recipients->advance($key, 2, {allowed => 1, admin => 1});
is($recipients->records->{$key}->{version}, 3, 'regrant creates a distinct generation for a later withdrawal');
$recipients->advance($key, 3, {allowed => 1, admin => 0});
$recipients->register($anchor, 'photos', {allowed => 1, admin => 1});
is_deeply([@{$recipients->records->{$key}}{qw(version state)}], [5, {allowed => 1, admin => 1}],
    'a login granted admin before the watcher saw the regrant raises the flag, so its loss is delivered');
$recipients->register($anchor, 'photos', {allowed => 1, admin => 1});
is($recipients->records->{$key}->{version}, 5, 'a login with unchanged flags does not create a generation');
$recipients->advance($key, 4, {allowed => 1, admin => 1});
is_deeply([@{$recipients->records->{$key}}{qw(version state)}], [5, {allowed => 1, admin => 1}],
    'the watcher\'s own regrant update from the older generation is absorbed');
eval {$recipients->advance($key, 8, {allowed => 0, admin => 0})};
like($@, qr/version changed/, 'unexpected future update is rejected');
eval {$recipients->register('../foreign', 'photos', {allowed => 1})};
like($@, qr/invalid policy recipient identity/, 'malformed identity cannot become a recipient');

{ package PolicyDirectory;
  sub profile { $_[0]->{profile} }
  sub enabled { $_[1] && !$_[1]->{disabled} }
}
{ package PolicyPortal;
  sub conf { $_[0]->{conf} }
  sub loadedModules { {'Lemonldap::NG::Portal::Issuer::OpenIDConnect' => $_[0]->{oidc}} }
  sub setMacros {}
  sub buildRule { sub {$_[1]->{hGroups}->{Photos}} }
}
{ package PolicyOIDC;
  sub getRP { $_[1] eq 'photos' ? 'rp' : undef }
  sub rpOptions { $_[0]->{options} }
  sub getUserIDForRP { $_[0]->{wrong_subject} ? 'different' : $_[3]->{anasIdentityAnchor} }
  sub get_issuer { 'https://auth.example/' }
  sub getAudiences { ['photos'] }
  sub getSignAlg { 'RS256' }
  sub createJWT { $_[0]->{payload} = $_[1]; return 'signed-synthetic-token' }
  sub encryptToken { $_[2] }
  sub ua { $_[0]->{ua} }
}
{ package PolicyUA;
  sub post { $_[0]->{url} = $_[1]; $_[0]->{form} = $_[2]; return bless {code => $_[0]->{code}}, 'PolicyResponse' }
}
{ package PolicyResponse; sub code { $_[0]->{code} } }
{ package PolicyRevoker;
  our @ISA = ('Anas::LLNG::DirectoryRevoke');
  sub sessions { {} } # No SSO, access or refresh tokens remain after logout.
  sub request { bless {data => $_[1]}, 'PolicyRequest' }
}
{ package PolicyRequest; sub sessionInfo { $_[0]->{data} } }
my $ua = bless {code => 204}, 'PolicyUA';
my $options = {oidcRPMetaDataOptionsClientID => 'photos', oidcRPMetaDataOptionsRule => 'Photos',
    oidcRPMetaDataOptionsLogoutType => 'back', oidcRPMetaDataOptionsLogoutUrl => 'https://photos.example/logout'};
my $oidc = bless {ua => $ua, options => {rp => $options}}, 'PolicyOIDC';
my $portal = bless {oidc => $oidc, conf => {customPluginsParams => {anasPolicyClients => 'photos'},
    oidcRPMetaDataOptions => {rp => $options}, oidcRPMetaDataExportedVars => {rp => {role => 'anasRole'}}}}, 'PolicyPortal';
my $directory = bless {profile => {anasIdentityAnchor => $anchor, hGroups => {Photos => 1, Admins => 1}}}, 'PolicyDirectory';
my $revoker = bless {portal => $portal, directory => $directory, recipients => $recipients, admin_group => 'Admins'}, 'PolicyRevoker';
is_deeply($revoker->plan, {}, 'unchanged policy sends no revocation');
delete $directory->{profile}->{hGroups}->{Admins};
my $plan = $revoker->plan;
my ($notification) = grep {$_->{type} eq 'notify'} values %$plan;
my ($advance) = grep {$_->{type} eq 'policy-state'} values %$plan;
ok($notification && $advance, 'role withdrawal is delivered even after every native grant is gone');
$revoker->apply($advance);
$ua->{code} = 301;
eval {$revoker->apply($notification)};
like($@, qr/delivery pending/, 'redirect is not a policy acknowledgement');
$ua->{code} = 500;
eval {$revoker->apply($notification)};
like($@, qr/delivery pending/, 'receiver failure remains retryable');
$ua->{code} = 204;
$revoker->apply($notification);
my $payload = $oidc->{payload};
is($payload->{sub}, $anchor, 'native subject remains the permanent directory anchor');
ok(!exists($payload->{sid}) && !exists($payload->{nonce}), 'policy event is subject scoped and carries no nonce');
is_deeply($payload->{aud}, ['photos'], 'policy event targets only the registered application');
is_deeply($payload->{sub_id}, {format => 'iss_sub', iss => 'https://auth.example/', sub => $anchor}, 'policy event carries the bound issuer and subject');
my $event = 'https://schemas.openid.net/secevent/caep/event-type/session-revoked';
is($payload->{events}->{$event}->{event_timestamp}, POSIX::ceil($notification->{policy_cutoff}), 'retry keeps the original security cutoff');
like($payload->{events}->{$event}->{event_timestamp}, qr/\A[1-9][0-9]*\z/, 'event timestamp is integer Unix seconds');
is_deeply($payload->{events}->{$event}->{initiating_entity}, 'policy', 'policy initiated');
is(scalar(keys %{$payload->{events}}), 2, 'policy event has exactly two members');
ok(exists($payload->{events}->{'http://schemas.openid.net/event/backchannel-logout'}), 'ordinary logout event accompanies the policy event');
like($payload->{jti}, qr/\A[0-9a-f]{48}\z/, 'delivery uses an unpredictable fresh token id');
my $first_id = $payload->{jti}; $revoker->apply($notification);
isnt($oidc->{payload}->{jti}, $first_id, 'delivery retry gets a fresh JWT id without moving the cutoff');
is_deeply($revoker->plan, {}, 'acknowledged role transition does not keep revoking new credentials');
$oidc->{wrong_subject} = 1;
eval {$revoker->apply($notification)};
like($@, qr/subject changed/, 'mismatched native subject fails closed');
$oidc->{wrong_subject} = 0;
eval {$revoker->apply({%$notification, policy_cutoff => time + 60})};
like($@, qr/invalid policy cutoff/, 'future cutoff cannot revoke future grants');
$directory->{profile}->{disabled} = 1;
ok(scalar(grep {$_->{type} eq 'notify'} values %{$revoker->plan}), 'account disable remains a separate withdrawal');
open my $broken, '>', "$dir/policy-recipients.json" or die $!;
print {$broken} '{broken'; close $broken;
eval {$recipients->records};
like($@, qr/invalid policy recipient state/, 'corruption never silently loses delivery recipients');
done_testing;
