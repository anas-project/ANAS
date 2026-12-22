#!/usr/bin/env python3
# TEST_CASES: GPD-T-031
"""Real release Hook/Compose/entrypoint integration in one disposable guest.

Inputs and lifecycle orchestration are fixtures, not Core's installer. The
original Traefik/LLNG/PostgreSQL Compose files, Hooks, provider and image
entrypoints are executed without replacements. No fake OIDC responses exist.
"""
import base64
import hashlib
import http.client
import http.cookiejar
from html.parser import HTMLParser
import io
import json
import os
from pathlib import Path
import re
import secrets
import shutil
import socket
import ssl
import subprocess
import tempfile
import time
import urllib.parse
import urllib.request
import urllib.response


class LoginForm(HTMLParser):
    def __init__(self):
        super().__init__()
        self.forms = []
        self.current = None

    def handle_starttag(self, tag, attrs):
        attrs = dict(attrs)
        if tag == 'form':
            self.current = {'action': attrs.get('action', ''), 'fields': {}}
            self.forms.append(self.current)
        elif tag == 'input' and self.current is not None and attrs.get('name'):
            if attrs.get('type') not in ('checkbox', 'radio') or 'checked' in attrs:
                self.current['fields'][attrs['name']] = attrs.get('value', '')

    def handle_endtag(self, tag):
        if tag == 'form':
            self.current = None


def main():
    if (os.geteuid() != 0 or
            Path('/run/anas-fileaccess-install/marker').read_text() != 'ANAS_DISPOSABLE_FILEACCESS_INSTALL_V1\n' or
            not Path('/var/lib/cloud/data/instance-id').read_text().startswith('anas-fa-native-') or
            'anas_fileaccess_fixture=1' not in Path('/proc/cmdline').read_text().split()):
        raise SystemExit('marked disposable identity guest required')
    docker = ['docker', '--host', 'unix:///run/docker.sock']
    logs = Path('/fixture/logs')
    serial = 0
    phase = 'scope'

    def command(argv, data=None, timeout=45, check=True):
        nonlocal serial
        serial += 1
        try:
            p = subprocess.run(argv, input=data, capture_output=True, timeout=timeout)
        except subprocess.TimeoutExpired:
            # Never expose credential-bearing argv in a traceback.
            raise RuntimeError('identity command deadline at '+phase) from None
        # Commands can include synthetic passwords or OIDC material. Keep
        # raw command output private and never reflect argv in shared errors.
        path = logs/('identity-private-%04d.log' % serial)
        path.write_bytes(p.stdout+b'\n'+p.stderr)
        path.chmod(0o600)
        if check and p.returncode:
            raise RuntimeError('identity command failed at '+phase)
        return p

    def run(*args, **kwargs):
        return command(docker+list(args), **kwargs)

    if run('info', '--format', '{{.DockerRootDir}}').stdout.decode().strip() != '/fixture/docker':
        raise SystemExit('wrong Docker root')
    built = json.loads(Path('/inputs/built-images.json').read_text())
    pg = json.loads(Path('/inputs/postgres-built.json').read_text())
    images = {k: v['image_id'] for k, v in built['images'].items()}
    images['postgres'] = pg['images']['postgres']['image_id']
    for image in images.values():
        if json.loads(run('image', 'inspect', image).stdout)[0]['Id'] != image:
            raise RuntimeError('exact built image missing')
    root = Path(tempfile.mkdtemp(prefix='identity-release-', dir='/fixture'))
    root.chmod(0o755)
    prefix = root.name.replace('-', '')+'_'
    data, certs, trust, runtime = [root/n for n in ['data', 'certs', 'trust', 'runtime']]
    for path in [data, certs, trust, runtime, root/'catalog', root/'catalog/assets']:
        path.mkdir(mode=0o755, parents=True, exist_ok=True)
    modules = root/'modules'
    for module in ['traefik', 'postgres', 'llng']:
        shutil.copytree('/inputs/release-modules/'+module, modules/module)
    result = {'passed': False, 'scope': 'exact release images and actual Hook/Compose/entrypoints; real database/AD/native OIDC; fixture lifecycle inputs, not Core installer or Gopeed application session acceptance'}
    envs, secret_store = {}, {}
    started = []
    ad_network, dc = prefix+'ad', prefix+'dc'
    forward = Path('/proc/sys/net/ipv4/ip_forward').read_text()
    if forward not in ('0\n', '1\n'):
        raise RuntimeError('unexpected guest forwarding state')

    def inspect(name):
        return json.loads(run('inspect', name).stdout)[0]

    def wait(reason, predicate, seconds=90):
        deadline = time.monotonic()+seconds
        while time.monotonic() < deadline:
            if predicate():
                return
            time.sleep(0.5)
        raise RuntimeError(reason)

    def hook(module, action, env):
        payload = {'abi': 'anas.module-hook/v1', 'module': module, 'phase': action,
                   'workdir': str(modules/module), 'env': env, 'secrets': secret_store.setdefault(module, {})}
        response = json.loads(command(['/inputs/hooks/'+module], data=json.dumps(payload).encode()).stdout)
        env.update(response.get('env', {}))
        secret_store[module].update(response.get('secrets', {}))
        for category, base in [('files', modules/module), ('runtime_files', runtime/module)]:
            for name, content in response.get(category, {}).items():
                target = base/name
                if not target.resolve().is_relative_to(base.resolve()) or Path(name).is_absolute():
                    raise RuntimeError('Hook output escaped its private directory')
                target.parent.mkdir(parents=True, exist_ok=True)
                target.write_text(content)
                target.chmod(0o600)
        return response

    def write_env(module, env):
        path = modules/module/'.env'
        for key, value in env.items():
            if not re.fullmatch(r'[A-Z][A-Z0-9_]*', key) or not isinstance(value, str) or '\0' in value:
                raise RuntimeError('invalid frozen environment')
        # Compose's .env parser accepts escaped double-quoted values. Escape
        # interpolation as well: LDAP $user and private PEMs must remain exact.
        path.write_text(''.join(k+'='+json.dumps(v.replace('$', '$$'))+'\n' for k, v in sorted(env.items())))
        path.chmod(0o600)
        envs[module] = env

    def compose(module, *args, **kwargs):
        path = modules/module
        return command(docker+['compose', '--project-directory', str(path), '--env-file', str(path/'.env'),
                               '-p', prefix+module, '-f', str(path/'docker-compose.yml')]+list(args), **kwargs)

    def source_unchanged():
        for module in ['traefik', 'postgres', 'llng']:
            for name in ['docker-compose.yml', 'module.yml']:
                if (modules/module/name).read_bytes() != (Path('/inputs/release-modules')/module/name).read_bytes():
                    raise RuntimeError('original Module/Compose changed')

    base = {'BASE_DOMAIN': 'fixture.test', 'SERVER_NAME': 'Disposable ANAS release',
            'CONTAINER_PREFIX': prefix, 'NETWORK_PREFIX': prefix, 'TRAEFIK_BASE_PORT': '18447',
            'DATA_PATH': str(data), 'ANAS_IMAGE_REGISTRY': 'ghcr.io/anas-project',
            'ANAS_TLS_CERTS_DIR': str(certs), 'ANAS_TLS_INTERNAL_CA_NAME': 'anas-internal-ca.crt',
            'ANAS_TLS_TRUST_BUNDLE_NAME': 'trust.pem', 'LOCAL_DNS_SERVER': '172.28.201.10'}
    dc_created = network_created = False
    try:
        phase = 'new-directory'
        Path('/proc/sys/net/ipv4/ip_forward').write_text('1\n')
        samba = Path('/inputs/samba-image-id').read_text().strip()
        if not re.fullmatch(r'sha256:[0-9a-f]{64}', samba):
            raise RuntimeError('invalid fixed directory image')
        # The IAM module is on its original proxy/database bridges. An internal
        # DC-only bridge has no return route to them, even when the guest can
        # forward packets. Use an ordinary bridge inside the already restricted
        # disposable VM; no physical-host network or public egress is added.
        run('network', 'create', '--subnet=172.28.201.0/24', ad_network)
        network_created = True
        run('run', '-d', '--name', dc, '--hostname=dc', '--network', ad_network, '--ip=172.28.201.10',
            '--network-alias=dc.fileaccess.test', '--add-host=dc.fileaccess.test:127.0.0.1', '--cap-add=SYS_ADMIN',
            '--entrypoint=/bin/bash', '--env', 'ANAS_SAMBA_IDENTITY_FIXTURE=offline-disposable-v1',
            '--mount', 'type=bind,src=/run/anas-fileaccess-install/marker,dst=/run/fixture-marker,readonly',
            '--mount', 'type=bind,src=/inputs/ad,dst=/fixture-input,readonly',
            '--mount', 'type=bind,src='+str(trust)+',dst=/fixture-trust', samba, '/fixture-input/samba-identity-guest.sh', 'dc')
        dc_created = True
        wait('fresh directory did not become ready', lambda: run('exec', dc, 'python3', '-c',
             "import socket; socket.create_connection(('127.0.0.1',636),1).close()", check=False).returncode == 0, 180)
        # Use an ordinary platform group. No test user receives AD domain
        # administrator rights. Each login relies on exactly one grant.
        grants = {'APP_gopeed': 'alice', 'APP_all': 'bob', 'Admins': 'o_brien'}
        for group, person in grants.items():
            run('exec', dc, 'samba-tool', 'group', 'add', group)
            run('exec', dc, 'samba-tool', 'group', 'addmembers', group, person)
            members = run('exec', dc, 'samba-tool', 'group', 'listmembers', group).stdout
            if members.decode().splitlines() != [person]:
                raise RuntimeError('unexpected application admission membership')
        phase = 'certificate-and-proxy'
        run('run', '--rm', '--network', 'none', '--entrypoint', 'openssl',
            '--mount', 'type=bind,src='+str(certs)+',dst=/work', images['traefik'],
            'req', '-x509', '-newkey', 'rsa:2048', '-nodes', '-days', '1',
            '-keyout', '/work/key.pem', '-out', '/work/cert.pem', '-subj', '/CN=auth.fixture.test',
            '-addext', 'subjectAltName=DNS:auth.fixture.test,DNS:auth-manager.fixture.test,DNS:auth-test.fixture.test,DNS:proxy.fixture.test,DNS:gopeed.fixture.test')
        combined = (certs/'cert.pem').read_bytes()+(trust/'ca.crt').read_bytes()
        (certs/'trust.pem').write_bytes(combined)
        # update-ca-certificates requires one certificate per .crt input.
        # Keep the directory CA distinct from the combined TLS trust bundle.
        (certs/'anas-internal-ca.crt').write_bytes((trust/'ca.crt').read_bytes())
        proxyenv = dict(base, MODULE_NAME='traefik', TRAEFIK_DOMAIN_PREFIX='proxy',
                        TRAEFIK_LOCAL_ADMIN_USERNAME='fixtureadmin', TRAEFIK_LOCAL_ADMIN_PASSWORD=secrets.token_hex(24),
                        LEGO_CERTS_PATH=str(certs), LEGO_CERT_NAME='cert.pem', LEGO_KEY_NAME='key.pem',
                        ANAS_MODULE_RUNTIME_STATE_PATH=str(runtime/'traefik'), DOCKER_SOCKET_PATH='/run/docker.sock')
        hook('traefik', 'calculate', proxyenv)
        hook('traefik', 'render_env', proxyenv)
        write_env('traefik', proxyenv)
        compose('traefik', 'up', '-d', '--no-build', '--pull', 'never', 'anas_traefik')
        started.append('traefik')
        wait('original proxy not healthy', lambda: run('exec', prefix+'traefik', 'traefik', 'healthcheck', '--ping', check=False).returncode == 0, 30)
        proxy_before = inspect(prefix+'traefik')
        phase = 'database-and-resource'
        pgenv = dict(base, POSTGRES_USERNAME='postgres', POSTGRES_ADMINER_ENABLED='false', ANAS_FORWARD_AUTH_MIDDLEWARE='unused')
        hook('postgres', 'calculate', pgenv)
        hook('postgres', 'render_env', pgenv)
        resource_password = secrets.token_hex(32)
        pgenv.update(ANAS_RESOURCE_DATABASE='lemonldap_ng', ANAS_RESOURCE_USERNAME='lemonldap_ng', ANAS_RESOURCE_PASSWORD=resource_password)
        write_env('postgres', pgenv)
        compose('postgres', 'up', '-d', '--no-build', '--pull', 'never', 'anas_postgres')
        started.append('postgres')
        # This pinned Compose version has no run --pull option. The verified
        # image is already loaded and the entire guest has no public network.
        compose('postgres', 'run', '--rm', '--no-deps', 'anas_postgres_provision', 'ensure', timeout=150)
        observed = compose('postgres', 'run', '--rm', '--no-deps', 'anas_postgres_provision', 'inspect', timeout=40)
        if json.loads(observed.stdout) != {'exists': True, 'ready': True}:
            raise RuntimeError('real database provider did not confirm resource')
        pg_before = inspect(prefix+'postgres')
        phase = 'actual-hook-client-registration'
        llng = dict(base, LLNG_DOMAIN_PREFIX='auth', LLNG_MANAGER_DOMAIN_PREFIX='auth-manager', LLNG_TEST_DOMAIN_PREFIX='auth-test',
                    LLNG_DB_TYPE='postgres', LLNG_DB_NAME='lemonldap_ng', LLNG_DB_HOST=prefix+'postgres', LLNG_DB_PORT='5432',
                    LLNG_DB_USERNAME='lemonldap_ng', LLNG_DB_PASSWORD=resource_password, LLNG_NETWORK_DB=pgenv['POSTGRES_NETWORK_NAME'],
                    LLNG_LOG_LEVEL='warn', LLNG_ENABLE_TEST='false', LLNG_WORKERS='2',
                    ANAS_IDENTITY_OIDC_CLIENTS='gopeed', ANAS_IDENTITY_SAML_CLIENTS='', ANAS_IAM_BINDING__GOPEED__INTERFACE='oidc',
                    SAMBA_DC_ADMIN_GROUP_NAME='Admins', SAMBA_DC_BASE_GROUPS_DN='CN=Users,DC=fileaccess,DC=test',
                    SAMBA_DC_BASE_GROUPS_ROLE_DN='CN=Users,DC=fileaccess,DC=test', SAMBA_DC_BASE_USERS_DN='OU=People,DC=fileaccess,DC=test',
                    SAMBA_DC_LDAPS_PORT='636', SAMBA_DC_LDAPS_SERVER_URL='ldaps://dc.fileaccess.test',
                    SAMBA_DC_PASSWORD_BIND_DN='CN=svc_reader,OU=Service Accounts,DC=fileaccess,DC=test',
                    SAMBA_DC_PASSWORD_BIND_PASSWORD='Only-Disposable-Fixture-2026!',
                    SAMBA_DC_USER_CLASS_FILTER='(objectClass=user)', SAMBA_DC_USER_ENABLED_FILTER='(!(userAccountControl:1.2.840.113556.1.4.803:=2))',
                    SAMBA_DC_USER_NAME='sAMAccountName', SAMBA_DC_USER_EMAIL='mail', SAMBA_DC_USER_COMPLEX_PASS='true',
                    SAMBA_DC_USER_MIN_PASS_LENGTH='8', SAMBA_DC_USER_PASSWORD_HISTORY='24',
                    TRAEFIK_HOSTNAME=prefix+'traefik', TRAEFIK_DOMAIN_FULL=proxyenv['TRAEFIK_DOMAIN_FULL'], ANAS_APP_CATALOG_DIR=str(root/'catalog'))
        hook('llng', 'calculate', llng)
        policy = json.loads(Path('/inputs/gopeed-policy.json').read_text())
        policy['domain_prefix'] = 'gopeed'
        policy['users'] = {}
        gpenv = dict(base, ANAS_USER_INSTANCE_TEMPLATE='1', SAMBA_DC_APP_FILTER='true', SAMBA_DC_ADMIN_GROUP_NAME='Admins')
        gpenv.update({'GOPEED_'+k.upper(): v if isinstance(v, str) else json.dumps(v, separators=(',', ':')) for k, v in policy.items()})
        registered = hook('gopeed', 'calculate', gpenv)
        if registered.get('secrets') or registered['env'].get('ANAS_IAM_CLIENT__GOPEED__ALLOW_GROUPS') != 'APP_gopeed,APP_all,Admins':
            raise RuntimeError('unexpected enrollment bindings or admission groups')
        llng.update({k: v for k, v in registered['env'].items() if k.startswith('ANAS_IAM_CLIENT__GOPEED__')})
        hook('llng', 'render_env', llng)
        if llng['OIDC_RP__GOPEED__CLIENT_ID'] != 'anas-gopeed' or llng['OIDC_RP__GOPEED__PUBLIC_CLIENT'] != '1':
            raise RuntimeError('real Hook registration missing')
        write_env('llng', llng)
        # Compose serializes literal dollars as $$ in its reusable config
        # document. Validate the actual container environment below instead
        # of mistaking that serialization escape for a changed LDAP filter.
        json.loads(compose('llng', 'config', '--format', 'json').stdout)
        source_unchanged()
        phase = 'original-iam-entrypoint'
        compose('llng', 'up', '-d', '--no-build', '--pull', 'never', 'anas_llng')
        started.append('llng')
        configured = dict(value.split('=', 1) for value in inspect(prefix+'llng')['Config']['Env'])
        for key in ['LLNG_LDAP_AUTH_FILTER', 'LLNG_OIDC_SERVICE_PRIVATE_KEY', 'DB_PASSWORD']:
            if configured[key] != llng[key]:
                raise RuntimeError('actual environment encoding changed a private value')
        wait('original LLNG configuration never became ready', lambda: run('exec', prefix+'llng', 'test', '-f', '/run/llng-configured', check=False).returncode == 0, 120)
        # Independent, bounded transport observations from the actual IAM
        # container. They do not edit its hosts, DNS, TLS policy or directory.
        # Only booleans/codes are retained; no bind credentials or raw errors.
        phase = 'directory-transport-observation'
        routes = run('exec', dc, 'ip', '-j', 'route', 'show')
        dns = run('exec', prefix+'llng', 'timeout', '--kill-after=1', '4',
                  'getent', 'ahostsv4', 'dc.fileaccess.test', check=False, timeout=8)
        tcp = run('exec', prefix+'llng', 'timeout', '--kill-after=1', '4',
                  'perl', '-MIO::Socket::INET', '-e',
                  "my $s=IO::Socket::INET->new(PeerAddr=>'172.28.201.10',PeerPort=>636,Timeout=>2); exit($s ? 0 : 1);",
                  check=False, timeout=8)
        transport_observation = {'dns_exact': dns.returncode == 0 and bool(dns.stdout.strip()) and
                                 all(line.split()[0] == b'172.28.201.10' for line in dns.stdout.splitlines()),
                                 'direct_tcp': tcp.returncode == 0,
                                 'directory_routes': json.loads(routes.stdout)}
        for mode in ['system', 'bundle']:
            transport_observation['tls_'+mode] = False
            if not transport_observation['dns_exact'] or not transport_observation['direct_tcp']:
                continue
            probe = run('exec', prefix+'llng', 'timeout', '--kill-after=1', '5',
                        'perl', '-MJSON', '-MNet::LDAP', '-e', r'''
                my @ca=$ARGV[0] eq 'bundle' ? (cafile=>'/certs/trust.pem') : ();
                my $ldap=Net::LDAP->new('ldaps://dc.fileaccess.test',timeout=>3,verify=>'require',@ca);
                my %r=(tls=>$ldap ? JSON::true : JSON::false);
                if ($ldap) {
                    my $m=$ldap->bind($ENV{SAMBA_DC_PASSWORD_BIND_DN},password=>$ENV{SAMBA_DC_PASSWORD_BIND_PASSWORD});
                    $r{bind}=0+$m->code; $ldap->unbind;
                }
                print encode_json(\%r);
            ''', mode, check=False, timeout=9)
            if probe.returncode == 0:
                observed_transport = json.loads(probe.stdout)
                transport_observation['tls_'+mode] = observed_transport['tls']
                transport_observation['bind_'+mode] = observed_transport.get('bind')
        transport_observation['guest_forwarding'] = Path('/proc/sys/net/ipv4/ip_forward').read_text().strip() == '1'
        Path('/fixture/artifacts/identity-transport.json').write_text(json.dumps(transport_observation, indent=2)+'\n')
        if (not all(transport_observation.get(k) for k in ['dns_exact', 'direct_tcp', 'tls_system', 'tls_bundle']) or
                any(transport_observation.get('bind_'+mode) != 0 for mode in ['system', 'bundle'])):
            raise RuntimeError('directory transport prerequisites unavailable')
        context = ssl.create_default_context(cafile=str(certs/'trust.pem'))
        issuer = llng['LLNG_DOMAIN_FULL']+'/'

        class ExactHTTPS(http.client.HTTPSConnection):
            def connect(self):
                sock = socket.create_connection(('127.0.0.1', 18447), self.timeout)
                self.sock = context.wrap_socket(sock, server_hostname=self.host)

        def request(path, data=None, jar=None):
            url = urllib.parse.urljoin(issuer, path)
            u = urllib.parse.urlsplit(url)
            if u.scheme != 'https' or u.netloc != 'auth.fixture.test:18447':
                raise RuntimeError('request left exact identity origin')
            req = urllib.request.Request(url, data=data)
            if data is not None:
                req.add_header('Content-Type', 'application/x-www-form-urlencoded')
            if jar is not None:
                jar.add_cookie_header(req)
            c = ExactHTTPS(u.hostname, u.port, timeout=10, context=context)
            try:
                c.request(req.get_method(), urllib.parse.urlunsplit(('', '', u.path, u.query, '')), body=data, headers=dict(req.header_items()))
                response = c.getresponse()
                body = response.read((2 << 20)+1)
                if len(body) > 2 << 20:
                    raise RuntimeError('oversize native identity response')
                if jar is not None:
                    jar.extract_cookies(urllib.response.addinfourl(io.BytesIO(body), response.headers, url, response.status), req)
                return response.status, response.headers, body
            finally:
                c.close()

        phase = 'actual-proxy-discovery'
        discovery = None

        def discovered():
            nonlocal discovery
            try:
                status, _, raw = request('.well-known/openid-configuration')
                candidate = json.loads(raw)
                if status == 200 and candidate.get('issuer') == issuer:
                    discovery = candidate
                    return True
            except (OSError, ValueError, http.client.HTTPException):
                pass
            return False

        wait('actual Docker-provider route not ready', discovered, 35)
        jwks = json.loads(request(discovery['jwks_uri'])[2])
        if not any(key.get('kty') == 'RSA' for key in jwks.get('keys', [])):
            raise RuntimeError('native signing keys absent')
        # The release image has Perl, not an assumed Python installation.
        native = run('exec', prefix+'llng', 'perl', '-MJSON', '-e',
                     'my @f=glob "/var/lib/lemonldap-ng/conf/lmConf-[0-9]*.json"; @f=sort {($a=~/(\\d+)\\.json$/)[0]<=>($b=~/(\\d+)\\.json$/)[0]} @f; open my $h,"<",$f[-1] or die; local $/; my $c=decode_json(<$h>); my $o=$c->{oidcRPMetaDataOptions}->{gopeed}; print encode_json({public=>$o->{oidcRPMetaDataOptionsPublic},pkce=>$o->{oidcRPMetaDataOptionsRequirePKCE},redirect=>$o->{oidcRPMetaDataOptionsRedirectUris},logout=>$o->{oidcRPMetaDataOptionsLogoutUrl},subject=>$o->{oidcRPMetaDataOptionsUserIDAttr},storage=>$c->{globalStorage},ldapVerify=>$c->{ldapVerify}});')
        observed = json.loads(native.stdout)
        if (str(observed['public']) != '1' or str(observed['pkce']) != '1' or observed['subject'] != 'anasIdentityAnchor' or
                observed['redirect'] != registered['env']['ANAS_IAM_CLIENT__GOPEED__REDIRECT_URIS'] or
                observed['logout'] != registered['env']['ANAS_IAM_CLIENT__GOPEED__OIDC_LOGOUT_URI'] or
                observed['storage'] != 'Apache::Session::Browseable::PgJSON' or observed['ldapVerify'] != 'require'):
            raise RuntimeError('native registration or storage diverged')
        phase = 'database-tables'
        tables = run('exec', '-e', 'PGPASSWORD='+resource_password, prefix+'postgres', 'psql', '-X', '-h', '127.0.0.1', '-U', 'lemonldap_ng', '-d', 'lemonldap_ng', '-Atc',
                     "SELECT tablename FROM pg_tables WHERE schemaname='public' ORDER BY tablename").stdout.decode().splitlines()
        if not {'sessions', 'psessions', 'oidcsessions', 'samlsessions', 'cassessions', 'notifications', 'lmconfig'}.issubset(tables):
            raise RuntimeError('original IAM database schema incomplete')
        result.update(original_hook_compose=True, original_entrypoints=True, actual_proxy_route=True,
                      strict_tls=True, native_discovery=True, native_jwks=True, native_rp_registration=True,
                      database_resource=True, database_schema=True, ldap_verification_required=True)
        phase = 'real-directory-oidc'

        def unb64(value):
            return base64.urlsafe_b64decode(value+'='*((-len(value)) % 4))

        def der(tag, body):
            size = len(body)
            encoded = size.to_bytes(max(1, (size.bit_length()+7)//8), 'big')
            length = bytes([size]) if size < 128 else bytes([128+len(encoded)])+encoded
            return bytes([tag])+length+body

        def verified_claims(token, nonce, person):
            parts = token.split('.')
            if len(parts) != 3:
                raise RuntimeError('native ID token structure invalid')
            header, claims = [json.loads(unb64(v)) for v in parts[:2]]
            keys = [k for k in jwks['keys'] if k.get('kid') == header.get('kid') and k.get('kty') == 'RSA']
            if header.get('alg') != 'RS256' or len(keys) != 1:
                raise RuntimeError('native ID token signing key is not unique')
            numbers = []
            for key in ['n', 'e']:
                value = unb64(keys[0][key])
                if value[0] & 128:
                    value = b'\x00'+value
                numbers.append(der(2, value))
            body = base64.encodebytes(der(48, b''.join(numbers)))
            pem = b'-----BEGIN RSA PUBLIC KEY-----\n'+body+b'-----END RSA PUBLIC KEY-----\n'
            paths = {'native-oidc-public.pem': pem, 'native-oidc.sig': unb64(parts[2]),
                     'native-oidc.input': (parts[0]+'.'+parts[1]).encode()}
            try:
                for name, content in paths.items():
                    (certs/name).write_bytes(content)
                    (certs/name).chmod(0o600)
                run('exec', prefix+'traefik', 'openssl', 'dgst', '-sha256', '-verify', '/certs/native-oidc-public.pem',
                    '-signature', '/certs/native-oidc.sig', '/certs/native-oidc.input')
            finally:
                for name in paths:
                    (certs/name).unlink(missing_ok=True)
            audience = claims.get('aud')
            subject = {'alice': '11111111-1111-4111-8111-111111111111', 'bob': '22222222-2222-4222-8222-222222222222',
                       'o_brien': '55555555-5555-4555-8555-555555555555'}[person]
            if (claims.get('iss') != issuer or audience not in ('anas-gopeed', ['anas-gopeed']) or
                    claims.get('nonce') != nonce or claims.get('sub') != subject or
                    not isinstance(claims.get('exp'), int) or claims['exp'] <= time.time()):
                raise RuntimeError('native ID token claims invalid')

        def authenticate(person, jar, interactive):
            verifier, nonce, state = [secrets.token_urlsafe(32) for _ in range(3)]
            redirect = registered['env']['ANAS_IAM_CLIENT__GOPEED__REDIRECT_URIS']
            challenge = base64.urlsafe_b64encode(hashlib.sha256(verifier.encode()).digest()).decode().rstrip('=')
            parameters = {'response_type': 'code', 'client_id': 'anas-gopeed', 'redirect_uri': redirect,
                          'scope': 'openid profile email', 'state': state, 'nonce': nonce,
                          'code_challenge': challenge, 'code_challenge_method': 'S256'}
            if not interactive:
                parameters['prompt'] = 'none'
            url = discovery['authorization_endpoint']+'?'+urllib.parse.urlencode(parameters)
            payload, submitted, code = None, False, None
            for _ in range(15):
                status, headers, body = request(url, payload, jar)
                payload = None
                if status in (301, 302, 303, 307, 308):
                    location = urllib.parse.urljoin(url, headers['Location'])
                    u = urllib.parse.urlsplit(location)
                    if urllib.parse.urlunsplit((u.scheme, u.netloc, u.path, '', '')) == redirect:
                        query = urllib.parse.parse_qs(u.query)
                        if query.get('state') != [state] or 'error' in query or len(query.get('code', [])) != 1:
                            raise RuntimeError('native authorization refused')
                        code = query['code'][0]
                        break
                    url = location
                    continue
                if status != 200 or not interactive or submitted:
                    raise RuntimeError('native login did not reach the registered callback')
                parser = LoginForm()
                parser.feed(body.decode())
                forms = [f for f in parser.forms if 'user' in f['fields'] and 'password' in f['fields']]
                if len(forms) != 1:
                    raise RuntimeError('native password form is not unique')
                form = forms[0]
                form['fields'].update(user=person, password='Only-Disposable-Fixture-2026!')
                payload = urllib.parse.urlencode(form['fields']).encode()
                url = urllib.parse.urljoin(url, form['action'])
                submitted = True
            if code is None or interactive and not submitted:
                raise RuntimeError('native authorization code missing')
            status, _, raw = request(discovery['token_endpoint'], urllib.parse.urlencode({
                'grant_type': 'authorization_code', 'client_id': 'anas-gopeed', 'redirect_uri': redirect,
                'code': code, 'code_verifier': verifier}).encode())
            if status != 200:
                raise RuntimeError('native PKCE token exchange failed')
            verified_claims(json.loads(raw)['id_token'], nonce, person)

        alice, bob = http.cookiejar.CookieJar(), http.cookiejar.CookieJar()
        authenticate('alice', alice, True)
        authenticate('bob', bob, True)
        result.update(real_ad_login_two_users=True, native_pkce_and_signed_id_tokens=True)
        phase = 'platform-admin-only'
        authenticate('o_brien', http.cookiejar.CookieJar(), True)
        result.update(application_group_only=True, app_all_only=True, platform_admin_only=True)
        phase = 'iam-restart'
        before = inspect(prefix+'llng')
        compose('llng', 'stop', '--timeout', '15', 'anas_llng')
        stopped = inspect(prefix+'llng')['State']
        if stopped['Running'] or stopped['Pid'] != 0:
            raise RuntimeError('IAM stop was not confirmed')
        compose('llng', 'start', 'anas_llng')
        wait('IAM original entrypoint failed on restart', lambda: run('exec', prefix+'llng', 'test', '-f', '/run/llng-configured', check=False).returncode == 0, 120)
        wait('IAM discovery did not recover', discovered, 35)
        authenticate('alice', alice, False)
        after = inspect(prefix+'llng')
        if before['Id'] != after['Id'] or before['State']['StartedAt'] == after['State']['StartedAt']:
            raise RuntimeError('IAM restart changed original container')
        for name, original in [(prefix+'traefik', proxy_before), (prefix+'postgres', pg_before)]:
            now = inspect(name)
            if any(now['State'][k] != original['State'][k] for k in ['Pid', 'StartedAt']) or now['Id'] != original['Id']:
                raise RuntimeError('IAM restart affected another service')
        source_unchanged()
        result.update(passed=True, iam_restart=True, unaffected_database_and_proxy=True, images=images,
                      persisted_native_session_after_restart=True, issuer=issuer,
                      scope='exact built images, original Hooks/Compose/entrypoints and actual PostgreSQL provider/schema; real AD password/PKCE/signed tokens and persisted session restart; HTTP protocol client, not browser/Gopeed application session or Core installer acceptance')
    finally:
        result['last_phase'] = phase
        for module in reversed(started):
            name = prefix+module
            p = run('logs', '--tail', '120', name, check=False)
            (logs/('identity-'+module+'-private.log')).write_bytes(p.stdout+p.stderr)
            (logs/('identity-'+module+'-private.log')).chmod(0o600)
            compose(module, 'down', '--timeout', '15', check=True, timeout=70)
        if dc_created:
            p = run('logs', '--tail', '40', dc, check=False)
            (logs/'identity-directory-private.log').write_bytes(p.stdout+p.stderr)
            (logs/'identity-directory-private.log').chmod(0o600)
            run('rm', '--force', dc)
        if network_created:
            run('network', 'rm', ad_network)
        Path('/proc/sys/net/ipv4/ip_forward').write_text(forward)
        shutil.rmtree(root)
        Path('/fixture/artifacts/identity-runtime-result.json').write_text(json.dumps(result, indent=2)+'\n')
    print('RELEASE_IDENTITY_RUNTIME_VERIFIED=true')


if __name__ == '__main__':
    main()
