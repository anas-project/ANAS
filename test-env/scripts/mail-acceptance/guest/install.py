#!/usr/bin/env python3
"""Install ANAS Core + Mail inside the disposable acceptance VM (run as root).

Subcommands, run in this order by the runner's baseline plan:
  system                 apt packages (docker, btrfs, openssl); needs guest network
  btrfs                  loop-backed Btrfs at /srv/anas-acc (in fstab, survives reboot)
  images DIR             docker load every *.tar in DIR
  core-base PROVIDER     anas init (from a loopback module registry) + lock/plan/render/apply
  console                anasd console as a systemd unit, owner enrollment
  enable-mail            snapshot, Mail/Bookkeeping/Portal config, apply
  wait-healthy           wait until every workspace container is healthy

Inputs are in /home/anas-test/inputs: bin/anas, bin/anasd, bundles/*.tar.gz.
State: /srv/anas-acc/{workspace,console,registry}. Domain: nan.hlong.wang.

Direct host install (no VM): skip `system`, and set ANAS_ACC_ENTRY_IP to the
host's LAN address. ANAS_ACC_CHINESE_SPEEDUP=true turns on
global.chinese_speedup while keeping the preloaded ghcr.io image names.
"""
import argparse
import hashlib
import http.client
import http.cookiejar
import http.server
import json
import os
import re
import secrets
import socket
import ssl
import subprocess
import sys
import tarfile
import threading
import time
import urllib.error
import urllib.parse
import urllib.request
import uuid
from pathlib import Path

INPUTS = Path('/home/anas-test/inputs')
CORE = INPUTS / 'bin' / 'anas'
ANASD = INPUTS / 'bin' / 'anasd'
FS_IMAGE = Path('/var/lib/anas-acc.btrfs')
ROOT = Path('/srv/anas-acc')
WORKSPACE = ROOT / 'workspace'
CONSOLE = ROOT / 'console'
STATE = ROOT / 'install-state.json'
# A baseline may use another test domain (written by the runner; see groups.py).
DOMAIN = (Path('/home/anas-test/inputs/domain').read_text().strip()
          if Path('/home/anas-test/inputs/domain').is_file() else 'nan.hlong.wang')
ENTRY_IP = os.environ.get('ANAS_ACC_ENTRY_IP', '10.0.2.15')
SPEEDUP = os.environ.get('ANAS_ACC_CHINESE_SPEEDUP', '').lower() == 'true'
PLATFORM = 'linux/' + {'x86_64': 'amd64', 'aarch64': 'arm64'}[os.uname().machine]
PREFIX = 'acc_'
CONSOLE_PORT = 19699
CONSOLE_ORIGIN = f'https://anas.{DOMAIN}:{CONSOLE_PORT}'
SERVICE_ORIGIN = f'https://portal.{DOMAIN}:{CONSOLE_PORT}'


def log(*a):
    print(*a, flush=True)


def run(argv, *, timeout=1200, check=True, env=None, capture=False):
    log('+', ' '.join(map(str, argv)))
    p = subprocess.run([str(x) for x in argv], env=env, timeout=timeout, stdin=subprocess.DEVNULL,
                       stdout=subprocess.PIPE if capture else None, stderr=None, text=True)
    if check and p.returncode:
        raise SystemExit(f'command failed ({p.returncode}): {argv[0]} {argv[1] if len(argv) > 1 else ""}')
    return p


def state():
    return json.loads(STATE.read_text()) if STATE.exists() else {}


def save_state(**kw):
    s = state()
    s.update(kw)
    STATE.write_text(json.dumps(s, indent=1))
    STATE.chmod(0o600)


def core_env():
    env = {k: v for k, v in os.environ.items()
           if not k.startswith(('ANAS_', 'MAIL_')) and k.lower() not in ('http_proxy', 'https_proxy', 'all_proxy')}
    env['ANAS_RUNTIME_ENTRY_IP'] = ENTRY_IP
    return env


def core(*args, timeout=1200, env=None):
    p = run([CORE, *args], timeout=timeout, env=env or core_env(), capture=True)
    doc = json.loads(p.stdout)
    if isinstance(doc, dict) and doc.get('ok') is False:
        raise SystemExit(f'anas {args[0]} reported failure: {p.stdout[:2000]}')
    return doc


def nested(value, key):
    if isinstance(value, dict):
        if key in value:
            return value[key]
        value = list(value.values())
    if isinstance(value, list):
        for item in value:
            found = nested(item, key)
            if found is not None:
                return found
    return None


# -- system ------------------------------------------------------------------
def cmd_system(_a):
    env = dict(os.environ, DEBIAN_FRONTEND='noninteractive')
    # Debian cloud images keep the archive URL in /etc/apt/mirrors/*.list (mirror+file: sources).
    for path in [Path('/etc/apt/sources.list'), *Path('/etc/apt/sources.list.d').glob('*'),
                 *Path('/etc/apt/mirrors').glob('*.list')]:
        if path.is_file():
            path.write_text(re.sub(r'https?://(deb|security)\.debian\.org', 'http://mirrors.tuna.tsinghua.edu.cn',
                                   path.read_text()))
    run(['apt-get', 'update', '-q'], env=env, timeout=900)
    run(['apt-get', 'install', '-y', '-q', '--no-install-recommends', 'docker.io', 'docker-cli', 'docker-compose', 'docker-buildx',
         'btrfs-progs', 'openssl', 'ca-certificates', 'chromium', 'chromium-driver', 'python3-selenium'],
        env=env, timeout=1800)
    hosts = Path('/etc/hosts')
    names = ' '.join(f'{h}.{DOMAIN}' for h in ('anas', 'portal', 'mail', 'webmail', 'auth', 'mailstore'))
    if names not in hosts.read_text():
        with hosts.open('a') as f:
            f.write(f'{ENTRY_IP} {names}\n')
    # The nans LAN answers every plain DNS query (any server) with proxy fake-IPs,
    # which fail DNSSEC; Samba DC's validating BIND, the DNS server modules use,
    # then returns SERVFAIL for signed names such as api.cloudflare.com. Give the
    # guest resolver (BIND's forwarder) encrypted upstreams that return real answers.
    # Only unfiltered resolvers: a mainland resolver answers *.workers.dev with
    # unrelated addresses, so a failover to it broke Worker installs intermittently.
    # Only Google: DoT to 1.1.1.1/1.0.0.1 is reset or stalls on this network, and each
    # return to a blocked server cost a lookup timeout. Stale answers cover short
    # upstream stalls for names already seen (api.cloudflare.com, the Workers).
    dot = Path('/etc/systemd/resolved.conf.d/anas-test-dot.conf')
    dot.parent.mkdir(exist_ok=True)
    dot.write_text('[Resolve]\nDNS=8.8.8.8#dns.google 8.8.4.4#dns.google\nDNSOverTLS=yes\nDomains=~.\n'
                   'StaleRetentionSec=1d\n')
    # systemd-resolved reads drop-ins as its own user; this script runs with umask 077.
    dot.parent.chmod(0o755)
    dot.chmod(0o644)
    # The uplink's DHCP server (QEMU's 10.0.2.3) would stay a second DNS route; the
    # global DoT setting then sends every query over TLS to 10.0.2.3:853, which never
    # answers, and a lookup without a positive answer waits for it and times out.
    links = []
    for network in Path('/run/systemd/network').glob('*.network'):
        drop = Path('/etc/systemd/network') / f'{network.name}.d' / 'anas-test-no-dhcp-dns.conf'
        drop.parent.mkdir(parents=True, exist_ok=True)
        drop.write_text('[DHCPv4]\nUseDNS=no\n\n[DHCPv6]\nUseDNS=no\n\n[IPv6AcceptRA]\nUseDNS=no\n')
        for d in (drop.parent.parent, drop.parent):
            d.chmod(0o755)
        drop.chmod(0o644)
        links += re.findall(r'(?m)^Name=(\S+)', network.read_text())
    run(['networkctl', 'reload'])
    if links:
        run(['networkctl', 'reconfigure', *links])
    run(['systemctl', 'restart', 'systemd-resolved'])
    status = subprocess.run(['resolvectl', 'status'], capture_output=True, text=True).stdout
    if '+DNSOverTLS' not in status:
        raise SystemExit('systemd-resolved did not enable DNS over TLS')
    def link_dns(text):
        return [b.splitlines()[0] for b in re.split(r'(?m)^(?=Link )', text)[1:] if 'DNS Servers:' in b]
    deadline = time.monotonic() + 30
    while (servers := link_dns(status)) and time.monotonic() < deadline:
        time.sleep(1)
        status = subprocess.run(['resolvectl', 'status'], capture_output=True, text=True).stdout
    if servers:
        raise SystemExit(f'a network link still supplies DNS servers: {servers}')
    run(['systemctl', 'enable', '--now', 'docker'])
    run(['docker', 'compose', 'version'])


# -- btrfs -------------------------------------------------------------------
def cmd_btrfs(_a):
    ROOT.mkdir(mode=0o700, exist_ok=True)
    if not FS_IMAGE.exists():
        with FS_IMAGE.open('xb') as f:
            f.truncate(40 * 2**30)
        FS_IMAGE.chmod(0o600)
        run(['mkfs.btrfs', '-q', '-d', 'single', '-m', 'single', FS_IMAGE])
    line = f'{FS_IMAGE} {ROOT} btrfs loop,compress=zstd:3,noatime 0 0\n'
    fstab = Path('/etc/fstab')
    if line not in fstab.read_text():
        with fstab.open('a') as f:
            f.write(line)
    if run(['mountpoint', '-q', ROOT], check=False).returncode:
        run(['mount', ROOT])
    ROOT.chmod(0o700)


# -- images ------------------------------------------------------------------
def cmd_images(a):
    for path in sorted(Path(a.dir).glob('*.tar')):
        run(['docker', 'image', 'load', '-i', path], timeout=900)
    run(['docker', 'image', 'ls', '--format', '{{.Repository}}:{{.Tag}} {{.ID}}'])


# -- loopback module registry --------------------------------------------------
class ModuleRegistry:
    """Serve the commit's module bundles as the official OCI catalog on 127.0.0.1:443.

    Core init only installs Modules from an OCI catalog; the guest has no network,
    so ghcr.io is pointed at this loopback server for the duration of init.
    """

    def __init__(self):
        self.dir = ROOT / 'registry'
        self.routes = {}
        self.server = None
        self.hosts_before = None
        self.dnat = None

    def _artifact(self, repository, release, kind, media, body):
        def digest(b):
            return 'sha256:' + hashlib.sha256(b).hexdigest()
        empty = b'{}'
        layer = digest(body)
        manifest = json.dumps({
            'schemaVersion': 2, 'mediaType': 'application/vnd.oci.image.manifest.v1+json', 'artifactType': kind,
            'config': {'mediaType': 'application/vnd.oci.empty.v1+json', 'digest': digest(empty), 'size': 2},
            'layers': [{'mediaType': media, 'digest': layer, 'size': len(body)}]},
            sort_keys=True, separators=(',', ':')).encode()
        md = digest(manifest)
        base = '/v2/anas-project/' + repository
        for ref in (release, md):
            self.routes[f'{base}/manifests/{ref}'] = (manifest, 'application/vnd.oci.image.manifest.v1+json', md)
        self.routes[f'{base}/blobs/{layer}'] = (body, media, layer)
        self.routes[f'{base}/blobs/{digest(empty)}'] = (empty, 'application/vnd.oci.empty.v1+json', digest(empty))
        self.routes[f'{base}/tags/list'] = (json.dumps({'name': 'anas-project/' + repository, 'tags': [release]}).encode(),
                                            'application/json', None)

    def __enter__(self):
        self.dir.mkdir(mode=0o700, exist_ok=True)
        catalog = []
        for path in sorted((INPUTS / 'bundles').glob('*.tar.gz')):
            body = path.read_bytes()
            with tarfile.open(path, 'r:gz') as t:
                meta = t.extractfile('package.yml').read().decode()
            fields = {k: re.search(rf'^{k}: ([A-Za-z0-9_.-]+)$', meta, re.M).group(1)
                      for k in ('name', 'release', 'repository')}
            self._artifact(fields['repository'], fields['release'], 'application/vnd.anas.module.v1',
                           'application/vnd.anas.module.bundle.v1.tar+gzip', body)
            catalog.append({'module': fields['name'], 'repository': fields['repository'],
                            'release': fields['release'], 'platforms': [PLATFORM]})
        body = json.dumps({'api_version': 'anas.module-catalog/v1', 'source_commit': 'mail-acceptance',
                           'modules': catalog}, sort_keys=True, separators=(',', ':')).encode()
        self._artifact('anas-module-catalog', 'stable', 'application/vnd.anas.module.catalog.v1',
                       'application/vnd.anas.module.catalog.v1+json', body)
        cert, key = self.dir / 'cert.pem', self.dir / 'key.pem'
        run(['openssl', 'req', '-x509', '-newkey', 'ec', '-pkeyopt', 'ec_paramgen_curve:prime256v1', '-nodes',
             '-days', '2', '-subj', '/CN=ANAS-acceptance-OCI', '-addext', 'subjectAltName=DNS:ghcr.io',
             '-keyout', key, '-out', cert], timeout=30)
        routes = self.routes

        class Handler(http.server.BaseHTTPRequestHandler):
            protocol_version = 'HTTP/1.0'

            def log_message(self, *args):
                pass

            def do_GET(self):
                route = routes.get(self.path)
                if route is None:
                    self.send_error(404)
                    return
                body, media, sha = route
                self.send_response(200)
                self.send_header('Content-Type', media)
                self.send_header('Content-Length', str(len(body)))
                self.send_header('Docker-Distribution-Api-Version', 'registry/2.0')
                if sha:
                    self.send_header('Docker-Content-Digest', sha)
                self.end_headers()
                self.wfile.write(body)

        # A host whose 443 is taken (mm2: v2ray) sets ANAS_ACC_REGISTRY_PORT; a loopback-only DNAT
        # then sends 127.0.0.3:443 to it for the duration of init and is removed on exit.
        port = int(os.environ.get('ANAS_ACC_REGISTRY_PORT') or 443)
        self.ip = '127.0.0.1' if port == 443 else '127.0.0.3'
        self.server = http.server.ThreadingHTTPServer((self.ip, port), Handler)
        tls = ssl.SSLContext(ssl.PROTOCOL_TLS_SERVER)
        tls.load_cert_chain(cert, key)
        self.server.socket = tls.wrap_socket(self.server.socket, server_side=True)
        threading.Thread(target=self.server.serve_forever, daemon=True).start()
        hosts = Path('/etc/hosts')
        self.hosts_before = hosts.read_text()
        hosts.write_text(self.hosts_before + f'\n{self.ip} ghcr.io # ANAS acceptance module registry\n')
        if port != 443:
            self.dnat = ['-d', self.ip + '/32', '-p', 'tcp', '--dport', '443', '-j', 'DNAT',
                         '--to-destination', f'{self.ip}:{port}']
            run(['iptables', '-t', 'nat', '-I', 'OUTPUT', '1', *self.dnat])
        self.env = dict(core_env(), SSL_CERT_FILE=str(cert), ANAS_MODULE_CACHE=str(self.dir / 'cache'),
                        ANAS_DEFAULT_SOURCE='official')
        return self

    def __exit__(self, *exc):
        if self.dnat:
            run(['iptables', '-t', 'nat', '-D', 'OUTPUT', *self.dnat], check=False)
        if self.hosts_before is not None:
            Path('/etc/hosts').write_text(self.hosts_before)
        if self.server:
            self.server.shutdown()
            self.server.server_close()


# -- core --------------------------------------------------------------------
def base_config(provider):
    samba = {'anchor_scan_interval': 10}
    # BIND validates DNSSEC; some cloud resolvers (mm2: Oracle 169.254.169.254 via resolved) drop it,
    # so every external name fails. Such hosts set e.g. ANAS_ACC_DNS_FORWARDERS='1.1.1.1; 8.8.8.8;'.
    if os.environ.get('ANAS_ACC_DNS_FORWARDERS'):
        samba['dns_forwarders'] = os.environ['ANAS_ACC_DNS_FORWARDERS']
    return {'modules': {'samba_dc': {'config': samba},
                        'postgres': {'config': {'adminer_enabled': False}},
                        'traefik': {'config': {'base_port': 10000}}, 'user_portal': {}},
            'identity': {'iam': {'provider': provider}},
            'global': {'base_domain': DOMAIN, 'email': 'admin@' + DOMAIN, 'timezone': 'Asia/Shanghai',
                       'default_language': 'zh-CN', 'virtual_domain': True, 'host_ip': ENTRY_IP,
                       'container_prefix': PREFIX, 'network_prefix': PREFIX,
                       'chinese_speedup': SPEEDUP, 'chinese_build_speedup': False},
            # Speedup would point images at the CNB mirror; the loaded images are named for ghcr.io.
            **({'env': {'ANAS_IMAGE_REGISTRY': 'ghcr.io/anas-project'}} if SPEEDUP else {})}


def wait_healthy(suffixes, timeout=900):
    deadline = time.monotonic() + timeout
    pending = set(suffixes)
    while pending and time.monotonic() < deadline:
        for suffix in sorted(pending):
            p = subprocess.run(['docker', 'inspect', '--format', '{{json .State}}', PREFIX + suffix],
                               capture_output=True, text=True)
            if p.returncode == 0:
                s = json.loads(p.stdout)
                if s.get('Running') and (s.get('Health') or {}).get('Status') in ('healthy', None):
                    pending.discard(suffix)
        if pending:
            time.sleep(3)
    if pending:
        run(['docker', 'ps', '-a', '--format', '{{.Names}} {{.Status}}'], check=False)
        raise SystemExit('not healthy: ' + ', '.join(sorted(pending)))
    log('healthy:', ', '.join(sorted(suffixes)))


def services(provider, mail):
    s = ['samba_dc', 'samba_dc_anchor', 'postgres', 'traefik', 'user_portal', provider]
    return s + (['mail', 'mail_dms', 'mail_webmail', 'bookkeeping'] if mail else [])


def cmd_core_base(a):
    if WORKSPACE.exists():
        raise SystemExit('workspace already exists')
    cfg = ROOT / 'base-config.json'
    cfg.write_text(json.dumps(base_config(a.provider), indent=1))
    with ModuleRegistry() as registry:
        init = core('init', '--config', cfg, '-y', '--json', WORKSPACE, env=registry.env)
    if nested(init, 'btrfs') is not True or nested(init, 'data_is_subvolume') is not True:
        raise SystemExit('workspace is not on a snapshot-capable Btrfs subvolume')
    for phase in ('lock', 'plan', 'render'):
        core(phase, '-w', WORKSPACE, '--json')
    core('apply', '-w', WORKSPACE, '-y', '--json')
    save_state(provider=a.provider, base_applied=True)
    wait_healthy(services(a.provider, False))
    core('status', '-w', WORKSPACE, '--json')


# -- console -----------------------------------------------------------------
class Console:
    def __init__(self):
        certs = WORKSPACE / 'data/lego/certs/certificates'
        self.paths = {'certificate': certs / f'{DOMAIN}.crt', 'private_key': certs / f'{DOMAIN}.key',
                      'issuer': certs / f'{DOMAIN}.issuer.crt', 'trust_bundle': certs / 'anas-trust-bundle.crt',
                      'internal_ca': certs / 'anas-internal-ca.crt', 'issuer_marker': certs / '.issuer'}
        self.jar = http.cookiejar.CookieJar()
        self.csrf = None
        trust = ssl.create_default_context(cafile=str(self.paths['trust_bundle']))

        class Connection(http.client.HTTPSConnection):
            def connect(conn):
                raw = socket.create_connection((ENTRY_IP, CONSOLE_PORT), timeout=30)
                conn.sock = trust.wrap_socket(raw, server_hostname=f'anas.{DOMAIN}')

        class Handler(urllib.request.HTTPSHandler):
            def https_open(handler, request):
                return handler.do_open(Connection, request, context=trust)

        class NoRedirect(urllib.request.HTTPRedirectHandler):
            def redirect_request(self, *args):
                return None
        self.opener = urllib.request.build_opener(urllib.request.ProxyHandler({}), Handler(),
                                                  urllib.request.HTTPCookieProcessor(self.jar), NoRedirect())

    def http(self, method, path, value=None, expected=200, form=False):
        headers = {'Accept': 'application/json', 'Origin': CONSOLE_ORIGIN}
        data = None
        if value is not None:
            if form:
                data = urllib.parse.urlencode(value).encode()
                headers['Content-Type'] = 'application/x-www-form-urlencoded'
            else:
                data = json.dumps(value).encode()
                headers['Content-Type'] = 'application/json'
        if self.csrf and method != 'GET':
            headers['X-CSRF-Token'] = self.csrf
        req = urllib.request.Request(CONSOLE_ORIGIN + path, data=data, method=method, headers=headers)
        try:
            resp = self.opener.open(req, timeout=60)
            status, body = resp.status, resp.read()
        except urllib.error.HTTPError as e:
            status, body = e.code, e.read()
        if status != expected:
            raise SystemExit(f'{method} {path}: HTTP {status}, expected {expected}: {body[:500]!r}')
        return json.loads(body) if body.strip() else {}


def cmd_console(_a):
    CONSOLE.mkdir(mode=0o700, exist_ok=True)
    socket_dir = CONSOLE / 'socket'
    socket_dir.mkdir(mode=0o750, exist_ok=True)
    os.chown(socket_dir, 0, 65532)
    os.chmod(socket_dir, 0o750)
    credentials = CONSOLE / 'credentials'
    con = Console()
    grants = {'mail-transfer': ('mail.verification.read', 'mail.address-transfer.issue',
                                'mail.address-transfer.authority.consume', 'mail.ingress.install',
                                'mail.outbound.configure'),
              'portal-transfer': ('mail.address-transfer.consume', 'mail.address-transfer.authority.issue')}
    cfg = {'api_version': 'anas.console-config/v1', 'mode': 'lan', 'port': CONSOLE_PORT,
           'allowed_dns_hosts': [f'anas.{DOMAIN}', f'portal.{DOMAIN}'], 'console_store': str(CONSOLE / 'store'),
           'workspaces': [{'id': 'main', 'path': str(WORKSPACE)}],
           'tls': {'lego': {'base_domain': DOMAIN, **{k: str(v) for k, v in con.paths.items()}}},
           'service_api': {'credentials_dir': str(credentials), 'clients': [
               {'id': cid, 'enabled': True, 'uid': 65532, 'gid': 65532,
                'grants': [{'permission': p, 'workspace': 'main', 'resources': ['mail']} for p in perms]}
               for cid, perms in grants.items()]},
           'mail_install_socket': {'directory': str(socket_dir), 'group_id': 65532}}
    config = CONSOLE / 'anasd.json'
    config.write_text(json.dumps(cfg, indent=1))
    Path('/etc/systemd/system/anas-acc-anasd.service').write_text(
        '[Unit]\nDescription=ANAS console (mail acceptance)\nAfter=docker.service\nRequires=docker.service\n'
        f'[Service]\nExecStart={ANASD} --config {config}\nRestart=on-failure\n'
        f'StandardOutput=append:{CONSOLE}/anasd.log\nStandardError=append:{CONSOLE}/anasd.log\n'
        '[Install]\nWantedBy=multi-user.target\n')
    run(['systemctl', 'daemon-reload'])
    run(['systemctl', 'enable', '--now', 'anas-acc-anasd.service'])
    deadline = time.monotonic() + 120
    while True:
        try:
            if con.http('GET', '/api/v1/system').get('console_state') == 'enrollment':
                break
        except (OSError, SystemExit):
            pass
        if time.monotonic() > deadline:
            raise SystemExit('console did not reach enrollment state')
        time.sleep(1)
    token = core('console', 'token', '--config', config, '--ttl', '30m', '--json')
    con.csrf = con.http('GET', '/api/v1/auth/csrf')['csrf_token']
    session = con.http('POST', '/api/v1/auth/bootstrap/exchange', {'token': token['token']})
    con.csrf = session['csrf_token']
    handoff = con.http('POST', '/api/v1/auth/enrollment/handoffs', expected=201)
    con.http('POST', '/api/v1/auth/enrollment/exchange', {'handoff': handoff['handoff']}, expected=303, form=True)
    con.csrf = next(c.value for c in con.jar if c.name == '__Host-anas_enrollment_csrf')
    password = 'Acc-owner-' + secrets.token_hex(16)
    owner = con.http('POST', '/api/v1/auth/enrollment/owner', {'password': password}, expected=201)
    if owner.get('state') != 'full':
        raise SystemExit('enrollment did not reach full state')
    (CONSOLE / 'owner-password').write_text(password)
    (CONSOLE / 'owner-password').chmod(0o600)
    for cid in grants:
        if not (credentials / cid / 'token').is_file():
            raise SystemExit(f'service credential for {cid} was not delivered')
    save_state(console=True, service={'origin': SERVICE_ORIGIN, 'workspace': 'main',
                                      'mail_credentials_dir': str(credentials / 'mail-transfer'),
                                      'portal_credentials_dir': str(credentials / 'portal-transfer'),
                                      'socket_dir': str(socket_dir)})


# -- mail --------------------------------------------------------------------
def cmd_enable_mail(_a):
    s = state()
    if not s.get('console') or s.get('mail_applied'):
        raise SystemExit('console must be enrolled and Mail not yet applied')
    provider, svc = s['provider'], s['service']
    core('stop', '-w', WORKSPACE, '--json', timeout=300)
    label = 'mail-pre-bootstrap'
    core('snapshot', 'create', '-w', WORKSPACE, '--label', label, '--include-userdata', '--json', timeout=900)
    snaps = [x for x in nested(core('snapshot', 'list', '-w', WORKSPACE, '--json'), 'snapshots') if x.get('label') == label]
    if len(snaps) != 1 or not snaps[0].get('complete') or not snaps[0].get('healthy'):
        raise SystemExit('expected one complete healthy snapshot')
    snapshot = snaps[0]['id']
    core('snapshot', 'verify', '-w', WORKSPACE, '--json', snapshot, timeout=900)
    native = {'schema': 'anas.mail-native-admission-runtime/v1', 'generation': str(uuid.uuid4()),
              'smtp_host': f'mailstore.{DOMAIN}', 'smtpd_services': ['smtp/inet', 'submission/inet', 'submissions/inet'],
              'queue_route_version': 'protocol-login-target/v1', 'admission_version': 'rcpt-eom-atomic/v1',
              'max_admissions': 64, 'domains': [DOMAIN], 'receiving_mode': 'direct'}
    cfg = base_config(provider)
    cfg['modules']['samba_dc']['config'].update(
        mail_directory_enabled=True, mail_domain=DOMAIN, mail_initial_source_domain=DOMAIN,
        mail_initial_snapshot_id=snapshot,
        mail_management_policy=json.dumps({'domains': [DOMAIN], 'protected_addresses': [], 'max_additional': 2,
                                           'max_aliases': 10, 'capacity_bytes': 2147483648, 'send_per_minute': 30}))
    cfg['modules']['mail'] = {'config': {
        'native_inbound': json.dumps(native, separators=(',', ':')), 'service_api_url': svc['origin'],
        'service_api_workspace': svc['workspace'], 'service_api_credentials_dir': svc['mail_credentials_dir'],
        'service_api_socket_dir': svc['socket_dir']}}
    cfg['modules']['bookkeeping'] = {}
    cfg['modules']['user_portal']['config'] = {'service_api_url': svc['origin'], 'service_api_workspace': svc['workspace'],
                                               'service_api_credentials_dir': svc['portal_credentials_dir']}
    path = ROOT / 'mail-config.json'
    path.write_text(json.dumps(cfg, indent=1))
    with ModuleRegistry() as registry:
        core('config', 'import', '-w', WORKSPACE, '--json', path, env=registry.env)
        for phase in ('lock', 'plan', 'render'):
            core(phase, '-w', WORKSPACE, '--json', env=registry.env)
    core('apply', '-w', WORKSPACE, '--allow-risky', '-y', '--json')
    save_state(mail_applied=True, snapshot_id=snapshot)
    wait_healthy(services(provider, True))
    core('status', '-w', WORKSPACE, '--json')


def cmd_wait_healthy(_a):
    s = state()
    wait_healthy(services(s['provider'], s.get('mail_applied', False)))
    run(['systemctl', 'is-active', 'anas-acc-anasd.service'])


def main():
    p = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    sub = p.add_subparsers(dest='cmd', required=True)
    sub.add_parser('system')
    sub.add_parser('btrfs')
    s = sub.add_parser('images')
    s.add_argument('dir')
    s = sub.add_parser('core-base')
    s.add_argument('provider', choices=('llng',))
    sub.add_parser('console')
    sub.add_parser('enable-mail')
    sub.add_parser('wait-healthy')
    a = p.parse_args()
    if os.geteuid() != 0:
        raise SystemExit('run as root inside the acceptance VM')
    os.umask(0o077)
    {'system': cmd_system, 'btrfs': cmd_btrfs, 'images': cmd_images, 'core-base': cmd_core_base,
     'console': cmd_console, 'enable-mail': cmd_enable_mail, 'wait-healthy': cmd_wait_healthy}[a.cmd](a)


if __name__ == '__main__':
    sys.exit(main())
