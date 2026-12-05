# TEST_CASES: LLNG-READY-T-009
# Runs against the patched native issuer in the candidate image.
use strict;
use warnings;
use Test::More;
use Lemonldap::NG::Portal::Issuer::OpenIDConnect;

my $class = 'Lemonldap::NG::Portal::Issuer::OpenIDConnect';
my (@sent, %down);
{ package SidPortal;
  sub processHook { push @{$_[0]->{failed}}, $_[4]->{_oidc_sid} if $_[2] eq 'anasBackChannelLogoutFailed'; 0 }
  sub updateSession { push @sent, "fence:$_[3]" if $_[2]->{_anasLogoutStarted} }
}
{ package SidRequest;
  sub userData { $_[0]->{userData} }
  sub data { $_[0]->{data} //= {} }
}
no warnings qw(redefine once);
local *Lemonldap::NG::Portal::Issuer::OpenIDConnect::getRP = sub { $_[1] };
local *Lemonldap::NG::Portal::Issuer::OpenIDConnect::rpOptions = sub { return +{map {$_ => {
    oidcRPMetaDataOptionsClientID => $_, oidcRPMetaDataOptionsLogoutUrl => "https://$_/logout",
    oidcRPMetaDataOptionsLogoutType => 'back', oidcRPMetaDataOptionsLogoutSessionRequired => 1}} qw(a b)} };
local *Lemonldap::NG::Portal::Issuer::OpenIDConnect::conf = sub { return +{} };
local *Lemonldap::NG::Portal::Issuer::OpenIDConnect::p = sub { $_[0]->{portal} };
local *Lemonldap::NG::Portal::Issuer::OpenIDConnect::_backChannelLogout = sub {
    my ($self, $req, $rp, $info) = @_;
    push @sent, "$rp:" . $self->getSidFromSession($rp, $info);
    return $down{$rp} ? 1 : 0;
};
use warnings qw(redefine once);
my $issuer = bless {portal => bless({}, 'SidPortal')}, $class;
my $req = bless {userData => {_session_id => 'browser', _oidcConnectedRPIDs => 'a,b',
    _anasOidcSid_a1 => 'a', _anasOidcSid_a2 => 'a', _anasOidcSid_b1 => 'b'}}, 'SidRequest';
$down{b} = 1;
$issuer->logout($req);
is($sent[0], 'fence:browser', 'session refuses new code exchanges before any application is notified');
is_deeply([sort @sent[1 .. $#sent]], ['a:a1', 'a:a2', 'b:b1'], 'IAM logout notifies every authorization with its own sid');
is_deeply($issuer->{portal}->{failed}, ['b1'], 'only the failed delivery is handed to the retry queue');
@sent = ();
delete @{$req->{userData}}{grep {/^_anasOidcSid_/} keys %{$req->{userData}}};
$down{b} = 0;
$issuer->logout($req);
shift @sent;
is(scalar(@sent), 2, 'sessions from before the patch still notify each client once');
like($sent[0], qr/\A[ab]:.{20,}\z/, 'derived sid is used when no authorization sid was recorded');
my $first = $issuer->generateNonce;
isnt($first, $issuer->generateNonce, 'each authorization sid is random');
done_testing;
