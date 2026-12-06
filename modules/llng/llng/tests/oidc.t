use strict;
use warnings;
use Test::More;
use Lemonldap::NG::Portal::Plugins::AnasOIDC;
use Lemonldap::NG::Portal::Main;
use Lemonldap::NG::Portal::Main::Constants qw(PE_OK PE_ERROR PE_RENEWSESSION PE_REDIRECT PE_SENDRESPONSE);

{ package TestIssuer;
  sub getRP { $_[1] eq 'unknown' ? undef : $_[1] }
  sub rpOptions { { public => {oidcRPMetaDataOptionsPublic => 1}, reauth => {oidcRPMetaDataOptionsPublic => 1}, confidential => {} } }
  sub reAuth { Lemonldap::NG::Portal::Main::Constants::PE_RENEWSESSION() }
  sub _validateRedirectUri { $_[3] eq 'https://portal.example/callback' }
  sub returnRedirectError { $_[1]->{native_error} = {uri => $_[2], error => $_[3], state => $_[6]}; Lemonldap::NG::Portal::Main::Constants::PE_REDIRECT() }
}
{ package TestRequest;
  sub data { $_[0]->{data} ||= {} }
  sub pdata { $_[0]->{pdata} ||= {} }
  sub sessionInfo { {anasIdentityAnchor => 'fixture-identity'} }
  sub id { $_[0]->{anonymous} ? undef : ($_[0]->{id} // 'old-session') }
}
{ package TestCleaner;
  sub conf { {whatToTrace => 'anasIdentityAnchor'} }
  sub logger { bless {}, 'TestLogger' }
  sub auditLog { }
}
{ package TestLogger; sub debug {} sub error {} }
{ package TestTokens;
  sub createToken { my ($self, $data) = @_; my $id = ++$self->{next}; $self->{$id} = $data; return $id; }
  sub getToken { delete $_[0]->{$_[1]} }
}
{ package TestDirectory;
  sub refresh { $_[0]->{denied} ? Lemonldap::NG::Portal::Main::Constants::PE_ERROR() : Lemonldap::NG::Portal::Main::Constants::PE_OK() }
}

my $conf = { customPluginsParams => { anasReauthClients => 'reauth' } };
my $directory = bless {}, 'TestDirectory';
my $plugin = Lemonldap::NG::Portal::Plugins::AnasOIDC->new(conf => $conf, oidc => bless({}, 'TestIssuer'), directory => $directory, reauthTokens => bless({}, 'TestTokens'));
my $req = bless {}, 'TestRequest';
my %valid = (client_id => 'public', code_challenge_method => 'S256', code_challenge => ('A' x 43));
my $anonymous = bless {anonymous => 1}, 'TestRequest';
$directory->{denied} = 1;
my %silent = (%valid, prompt => 'none', response_type => 'code', scope => 'openid profile email', redirect_uri => 'https://portal.example/callback', state => 'bound-state');
is($plugin->checkAuthorization($anonymous, {%silent}), PE_REDIRECT, 'anonymous silent request returns native login_required');
is_deeply($anonymous->{native_error}, {uri => 'https://portal.example/callback', error => 'login_required', state => 'bound-state'}, 'silent error preserves registered callback and state');
for my $invalid ({redirect_uri => 'https://foreign.example/callback'}, {response_type => 'token'}, {scope => 'profile'}) {
    is($plugin->checkAuthorization($anonymous, {%silent, %$invalid}), PE_ERROR, 'invalid anonymous request cannot redirect');
}
is($plugin->checkAuthorization($anonymous, {%valid, client_id => 'reauth', prompt => 'login'}), PE_OK, 'anonymous reauthentication reaches native login');
is($plugin->checkAuthorization($anonymous, {%valid, code_challenge_method => 'plain'}), PE_ERROR, 'anonymous public client still requires S256');
$directory->{denied} = 0;
is($plugin->checkAuthorization($req, {%valid}), PE_OK, 'public S256 accepted');
for my $method ('plain', '', 's256') {
    is($plugin->checkAuthorization($req, {%valid, code_challenge_method => $method}), PE_ERROR, 'public downgrade rejected');
}
is($plugin->checkAuthorization($req, {%valid, code_challenge => 'short'}), PE_ERROR, 'invalid SHA256 challenge rejected');
is($plugin->checkAuthorization($req, {client_id => 'confidential'}), PE_OK, 'confidential native flow preserved');
is($plugin->checkAuthorization($req, {client_id => 'unknown'}), PE_OK, 'unknown client left to native validator');
my $reauth = {%valid, client_id => 'reauth', prompt => 'login'};
is($plugin->checkAuthorization($req, $reauth), PE_RENEWSESSION, 'SSO cookie cannot satisfy fresh authentication');
is($plugin->authenticatedNow($req), PE_OK, 'actual authentication marked');
is($plugin->checkAuthorization($req, $reauth), PE_OK, 'fresh credentials satisfy reauthentication');
ok(!exists($reauth->{prompt}), 'do not loop after a slow successful authentication');
my $next = bless {}, 'TestRequest';
is($plugin->checkAuthorization($next, {%valid, client_id => 'reauth'}), PE_RENEWSESSION, 'freshness does not leak to another request');
$directory->{denied} = 1;
is($plugin->checkAuthorization($req, {%valid}), PE_ERROR, 'old SSO cookie cannot bypass current directory status');
is($plugin->checkDirectory($req), PE_ERROR, 'SAML uses the same current directory check');
$directory->{denied} = 0;
my $request = {%valid, client_id => 'reauth', state => 'one', prompt => 'login'};
my $initial = bless {}, 'TestRequest';
is($plugin->checkAuthorization($initial, {%$request}), PE_RENEWSESSION, 'start redirect-bound interaction');
my $login = bless {pdata => $initial->pdata, id => 'new-session'}, 'TestRequest';
$plugin->authenticatedNow($login);
is($plugin->recordAuthentication($login), PE_OK, 'native successful authentication creates one-time proof');
my $proof = $login->pdata->{anasReauthProof};
Lemonldap::NG::Portal::Main::cleanPdata(bless({}, 'TestCleaner'), $login);
is($login->pdata->{anasReauthProof}, $proof, 'native endAuth cleanup preserves the redirect proof');
my $callback = bless {pdata => $login->pdata, id => 'new-session'}, 'TestRequest';
is($plugin->checkAuthorization($callback, {%$request}), PE_OK, 'proof survives native redirect without another authentication');
ok(!exists($callback->pdata->{keepPdata}), 'completed proof leaves no persistent cookie field');
$callback->pdata->{anasReauthProof} = $proof;
is($plugin->checkAuthorization($callback, {%$request}), PE_RENEWSESSION, 'consumed proof cannot be replayed');
for my $wrong ('state', 'session', 'subject') {
    my $value = {digest => $plugin->requestDigest($request), session => 'new-session', subject => 'fixture-identity'};
    $value->{digest} = 'wrong' if $wrong eq 'state';
    $value->{$wrong} = 'wrong' if $wrong ne 'state';
    my $other = bless {id => 'new-session', pdata => {anasReauthProof => $plugin->reauthTokens->createToken($value)}}, 'TestRequest';
    is($plugin->checkAuthorization($other, {%$request}), PE_RENEWSESSION, 'proof cannot cross '.$wrong.' binding');
}
{
    no warnings qw(redefine once);
    local *Lemonldap::NG::Portal::Lib::OIDCPlugin::init = sub { 1 };
    local *Lemonldap::NG::Portal::Plugins::AnasOIDC::addUnauthRoute = sub {};
    local *Lemonldap::NG::Portal::Plugins::AnasOIDC::addAuthRoute = sub {};
    local *Lemonldap::NG::Portal::Plugins::AnasOIDC::logger = sub { bless {}, 'TestLogger' };
    my $policy_conf;
    local *Lemonldap::NG::Portal::Plugins::AnasOIDC::conf = sub { $policy_conf };
    my $policies = [{name => 'portal', protocol => 'oidc', groups => ['APP_user_portal']}];
    $policy_conf = {
        customPluginsParams => {anasAccountClients => 'portal', anasAccountPolicies => JSON::to_json($policies)}
    };
    my $native = Lemonldap::NG::Portal::Plugins::AnasOIDC->new;
    ok($native->init, 'native policy projection initializes without opening sealed Hook files');
    is_deeply($native->accountPolicies, $policies, 'native configuration retains complete account policies');
    for my $invalid (undef, '', '{broken', '{}', 'null') {
        $policy_conf = {
            customPluginsParams => {anasAccountClients => 'portal', anasAccountPolicies => $invalid}
        };
        my $bad = Lemonldap::NG::Portal::Plugins::AnasOIDC->new;
        ok(!$bad->init, 'missing or malformed policy projection fails closed');
    }
}
{
    # Code exchange and refresh re-check the directory (contract section 5.6).
    package TokenSession; sub data { $_[0]->{data} } sub remove { $_[0]->{removed} = 1 }
    package TokenIssuer;
    sub getAuthorizationCode { $_[0]->{codes}->{$_[1]} }
    sub getRefreshToken { $_[0]->{refresh}->{$_[1]} }
    sub sendOIDCError { "error:$_[2]:$_[3]" }
    package TokenPortal;
    sub getApacheSession { $_[0]->{sessions}->{$_[1]} }
    sub conf { $_[0]->{conf} }
    sub buildRule { my $rule = $_[1]; sub { $_[1]->{hGroups}->{$rule} } }
    package TokenDirectory;
    sub profile { die "directory unavailable\n" if $_[0]->{down}; $_[0]->{profiles}->{$_[1]} }
    sub enabled { $_[1] && $_[1]->{enabled} }
    package TokenRequest;
    sub param { $_[0]->{params}->{$_[1]} }
    sub data { $_[0]->{data} ||= {} }
    sub response { $_[0]->{response} = $_[1] if @_ > 1; $_[0]->{response} }
    package main;
    no warnings qw(redefine once);
    local *Lemonldap::NG::Portal::Plugins::AnasOIDC::logger = sub { bless {}, 'TokenLogger' };
    { package TokenLogger; sub warn {} }
    my $anchor = '11111111-2222-4333-8444-555555555555';
    my $session = bless {data => {anasIdentityAnchor => $anchor}}, 'TokenSession';
    my $directory = bless {profiles => {$anchor => {enabled => 1, hGroups => {APP_x => {}}}}}, 'TokenDirectory';
    my $token_conf = {oidcRPMetaDataOptions => {x => {oidcRPMetaDataOptionsRule => 'APP_x'}}};
    my $portal = bless {sessions => {sso => $session}, conf => $token_conf}, 'TokenPortal';
    my $issuer = bless {}, 'TokenIssuer';
    my $plugin = Lemonldap::NG::Portal::Plugins::AnasOIDC->new(
        conf => $token_conf, oidc => $issuer, directory => $directory, p => $portal);
    local *Lemonldap::NG::Portal::Plugins::AnasOIDC::conf = sub { $token_conf };
    my $fresh = sub {
        $issuer->{codes} = {c => bless {data => {user_session_id => 'sso'}}, 'TokenSession'};
        $issuer->{refresh} = {online => bless({data => {user_session_id => 'sso'}}, 'TokenSession'),
            offline => bless({data => {anasIdentityAnchor => $anchor}}, 'TokenSession')};
    };
    my $call = sub {
        my ($grant, %params) = @_;
        my $req = bless {params => \%params}, 'TokenRequest';
        return ($plugin->checkTokenRequest($req, 'x', $grant), $req->{response});
    };
    $fresh->();
    is(($call->('authorization_code', code => 'c'))[0], PE_OK, 'admitted user exchanges code');
    is(($call->('refresh_token', refresh_token => 'online'))[0], PE_OK, 'admitted user refreshes online grant');
    is(($call->('refresh_token', refresh_token => 'offline'))[0], PE_OK, 'admitted user refreshes offline grant');
    is(($call->('refresh_token', refresh_token => 'unknown'))[0], PE_OK, 'unknown token left to native error');
    is(($call->('client_credentials'))[0], PE_OK, 'other grants untouched');
    $directory->{profiles}->{$anchor}->{hGroups} = {};
    my ($status, $response) = $call->('authorization_code', code => 'c');
    is_deeply([$status, $response], [PE_SENDRESPONSE, 'error:invalid_grant:400'], 'removed app group cannot exchange code');
    ok($issuer->{codes}->{c}->{removed}, 'refused code is removed');
    ($status, $response) = $call->('refresh_token', refresh_token => 'online');
    is_deeply([$status, $response], [PE_SENDRESPONSE, 'error:invalid_grant:400'], 'removed app group cannot refresh');
    ok($issuer->{refresh}->{online}->{removed}, 'refused refresh token is removed');
    $fresh->();
    $directory->{profiles}->{$anchor} = {enabled => 0, hGroups => {APP_x => {}}};
    is(($call->('refresh_token', refresh_token => 'offline'))[0], PE_SENDRESPONSE, 'disabled user cannot refresh offline grant');
    delete $directory->{profiles}->{$anchor};
    $fresh->();
    is(($call->('authorization_code', code => 'c'))[0], PE_SENDRESPONSE, 'deleted user cannot exchange code');
    $fresh->();
    $directory->{down} = 1;
    ($status, $response) = $call->('refresh_token', refresh_token => 'online');
    is_deeply([$status, $response], [PE_SENDRESPONSE, 'error:temporarily_unavailable:503'], 'directory outage fails closed');
}
# Section 5.5: any authorization registers the user with every negotiated CAEP application.
{
    my (@registered, %allowed);
    no warnings qw(redefine once);
    local *Lemonldap::NG::Portal::Plugins::AnasOIDC::p = sub { undef };
    local *Lemonldap::NG::Portal::Plugins::AnasOIDC::logger = sub { bless {}, 'TestLogger' };
    local *Anas::LLNG::PolicyRecipients::state = sub { return +{allowed => $allowed{$_[3]} ? 1 : 0, admin => 0} };
    local *Anas::LLNG::PolicyRecipients::new = sub { bless {}, $_[0] };
    local *Anas::LLNG::PolicyRecipients::register = sub { push @registered, [$_[2], $_[3]->{allowed}] };
    use warnings qw(redefine once);
    local $conf->{customPluginsParams}->{anasPolicyClients} = 'photos,mesh';
    $directory->{denied} = 0;
    %allowed = (photos => 1);
    is($plugin->checkAuthorization($req, {client_id => 'confidential'}), PE_OK, 'ordinary application authorized');
    is_deeply(\@registered, [['mesh', 0], ['photos', 1]], 'user registered with every CAEP application, with its current admission');
    @registered = ();
    is($plugin->checkAuthorization($req, {client_id => 'mesh'}), PE_ERROR, 'requested CAEP application still requires admission');
}
# AUTHUX-R-002: only the bare entry without its own target lands on the portal home.
{ package TestHomeRequest;
  sub urldc { $_[0]->{urldc} = $_[1] if @_ > 1; $_[0]->{urldc} }
  sub param { $_[0]->{params}->{$_[1]} }
  sub path_info { $_[0]->{path} }
  sub wantJSON { $_[0]->{json} }
}
{
    # conf is a weak reference: keep both configurations alive for the whole block.
    my ($homeConf, $offConf) = ({customPluginsParams => {anasPortalHome => 'https://portal.example/'}}, {customPluginsParams => {}});
    my $home = Lemonldap::NG::Portal::Plugins::AnasOIDC->new(conf => $homeConf);
    my $bare = bless {path => '/', params => {}}, 'TestHomeRequest';
    is($home->portalHome($bare), PE_OK, 'portal home keeps native processing');
    is($bare->{urldc}, 'https://portal.example/', 'bare entry targets the configured portal home');
    for my $own ({path => '/', params => {url => 'aHR0cHM6Ly9hcHAuZXhhbXBsZS8='}}, {path => '/', params => {logout => 1}},
                 {path => '/', params => {}, urldc => 'https://app.example/'}, {path => '/oauth2/authorize', params => {}},
                 {path => '/', params => {}, json => 1}) {
        my $r = bless {%$own}, 'TestHomeRequest';
        $home->portalHome($r);
        is($r->{urldc}, $own->{urldc}, 'a request with its own target or route is unchanged');
    }
    my $off = Lemonldap::NG::Portal::Plugins::AnasOIDC->new(conf => $offConf);
    my $plain = bless {path => '/', params => {}}, 'TestHomeRequest';
    $off->portalHome($plain);
    is($plain->{urldc}, undef, 'without a portal registration the native menu stays');
}

done_testing();
