#!/usr/bin/env python3
# TEST_CASES: MAILMOD-T-122
"""CUI-only Full Console / Config adapter. No case or remote command on import.

Derives the exact normal T099 enrollment and CAS branch; retains its socket20,
Full startup35, CLI180/300 and daemon15. A new absolute management exchange120
includes open/body/result journaling. Timeout after dispatch is never replayed.
The source is a candidate; only the separately bound main may instantiate it.
"""
import contextlib
import copy
import datetime as dt
import hashlib
import http.client
import http.cookiejar
import json
import os
from pathlib import Path
import re
import signal
import socket
import ssl
import stat
import subprocess
import threading
import time
import urllib.error
import urllib.parse
import urllib.request

SOCKET_SECONDS = 20
EXCHANGE_SECONDS = 120
FULL_STARTUP_SECONDS = 35
DAEMON_STOP_SECONDS = 15
CONFIG_PATH = '/api/v1/workspaces/main/config'
PATHS = frozenset(['/api/v1/system', '/api/v1/auth/csrf',
    '/api/v1/auth/bootstrap/exchange', '/api/v1/auth/enrollment/handoffs',
    '/api/v1/auth/enrollment/exchange', '/api/v1/auth/enrollment/owner',
    '/api/v1/auth/login', CONFIG_PATH])
SERVICE_FIELDS = ('service_api_url', 'service_api_workspace',
                  'service_api_credentials_dir', 'service_api_socket_dir')


class GateError(RuntimeError):
    pass


class OutcomeUnknown(GateError):
    pass


def require(value, reason):
    if not value:
        raise GateError(reason)


def canonical(value):
    p = Path(value)
    require(p.is_absolute() and '..' not in p.parts and p.resolve() == p,
            'noncanonical-owned-path')
    require(not any(x.is_symlink() for x in [p, *p.parents]), 'symlink-owned-path')
    return p


def sha(path):
    with Path(path).open('rb') as f:
        return hashlib.file_digest(f, 'sha256').hexdigest()


def unique_json(raw):
    def pairs(items):
        value = {}
        for key, item in items:
            require(key not in value, 'duplicate-json-key')
            value[key] = item
        return value
    return json.loads(raw, object_pairs_hook=pairs)


def read_private(value, maximum=4 * 1024 * 1024):
    p = canonical(value)
    st = p.lstat()
    require(stat.S_ISREG(st.st_mode) and st.st_nlink == 1
            and st.st_uid == os.geteuid() and stat.S_IMODE(st.st_mode) == 0o600
            and st.st_size <= maximum, 'private-file-identity')
    return unique_json(p.read_bytes())


def durable(path, value):
    path = canonical(path)
    raw = json.dumps(value, ensure_ascii=False, separators=(',', ':')).encode() + b'\n'
    fd = os.open(path, os.O_WRONLY | os.O_CREAT | os.O_EXCL | os.O_CLOEXEC, 0o600)
    with os.fdopen(fd, 'wb') as out:
        out.write(raw)
        out.flush()
        os.fsync(out.fileno())
    dfd = os.open(path.parent, os.O_RDONLY | os.O_DIRECTORY)
    try:
        os.fsync(dfd)
    finally:
        os.close(dfd)


def durable_bytes(path, raw):
    path = canonical(path)
    fd = os.open(path, os.O_WRONLY | os.O_CREAT | os.O_EXCL | os.O_CLOEXEC, 0o600)
    with os.fdopen(fd, 'wb') as out:
        out.write(raw)
        out.flush()
        os.fsync(out.fileno())
    dfd = os.open(path.parent, os.O_RDONLY | os.O_DIRECTORY)
    try:
        os.fsync(dfd)
    finally:
        os.close(dfd)


def process_identity(pid):
    p = Path('/proc') / str(pid)
    return {'pid': pid, 'starttime': (p / 'stat').read_text().rsplit(')', 1)[1].split()[19],
            'exe': os.readlink(p / 'exe'),
            'cmdline_sha256': hashlib.sha256((p / 'cmdline').read_bytes()).hexdigest()}


class Journal:
    def __init__(self, root):
        self.root = canonical(root)
        self.root.mkdir(mode=0o700)
        self.number = 0

    def write(self, kind, value):
        require(re.fullmatch(r'[a-z0-9-]{1,70}', kind), 'journal-kind')
        self.number += 1
        path = self.root / ('%04d-%s.json' % (self.number, kind))
        durable(path, value)
        return path


class Budget:
    """Actual fixed deadlines. No timeout catch silently changes an allocation."""
    def __init__(self, hard_deadline_unix, journal, clock=time.monotonic, wall=time.time):
        self.hard = hard_deadline_unix
        self.clock, self.wall, self.journal = clock, wall, journal
        self.active = None
        self.records = []

    @contextlib.contextmanager
    def phase(self, name, seconds, following):
        require(self.active is None, 'nested-phase')
        require(self.hard - self.wall() > seconds + following, 'complete-suffix-unavailable')
        began = self.clock()
        self.active = {'name': name, 'seconds': seconds, 'following': following,
                       'began': began, 'deadline': began + seconds}
        self.journal.write('phase-intent', self.active)
        terminal = False
        try:
            yield
            require(self.clock() <= self.active['deadline'], 'phase-completed-late')
            terminal = True
        finally:
            fixed = self.active
            record = dict(fixed, work_elapsed_seconds=self.clock() - began,
                          work_terminal_within_window=terminal)
            self.active = None
            sealed = False
            try:
                self.journal.write('phase-result', record)
                sealed = True
            finally:
                # The immutable journal describes the work observed BEFORE its
                # own fsync. The returned/summary record includes that real cost.
                final = dict(record, elapsed_seconds=self.clock() - began,
                    phase_record_sealed=sealed,
                    terminal_within_window=terminal and sealed and self.clock() <= fixed['deadline'])
                self.records.append(final)
            require(self.clock() <= fixed['deadline'], 'phase-record-completed-late')

    def admit(self, complete_seconds):
        require(self.active is not None, 'call-without-phase')
        require(self.active['deadline'] - self.clock() >= complete_seconds,
                'full-call-window-unavailable')
        require(self.hard - self.wall() > complete_seconds + self.active['following'],
                'call-and-following-suffix-unavailable')


@contextlib.contextmanager
def exchange_alarm(seconds):
    """One main-thread alarm; no child, second request, or remote state probe."""
    require(threading.current_thread() is threading.main_thread(), 'HTTP-main-thread-required')
    require(signal.getitimer(signal.ITIMER_REAL) == (0.0, 0.0), 'existing-alarm')
    previous = signal.getsignal(signal.SIGALRM)
    def elapsed(_signal, _frame):
        raise TimeoutError('management-exchange-deadline')
    signal.signal(signal.SIGALRM, elapsed)
    signal.setitimer(signal.ITIMER_REAL, seconds)
    try:
        yield
    finally:
        signal.setitimer(signal.ITIMER_REAL, 0)
        signal.signal(signal.SIGALRM, previous)


class NoRedirect(urllib.request.HTTPRedirectHandler):
    def redirect_request(self, request, *args, **kwargs):
        return None


class FullAdapter:
    def __init__(self, *, fixture, core, anasd, modules, module_guard, root,
                 journal, budget, env, exchange_io=None, alarm=exchange_alarm,
                 popen=subprocess.Popen, clock=time.monotonic):
        self.f, self.core_path, self.anasd = fixture, canonical(core), canonical(anasd)
        self.modules, self.module_guard = canonical(modules), module_guard
        self.root = canonical(root)
        self.root.mkdir(mode=0o700)
        self.journal, self.budget, self.env = journal, budget, dict(env, ANAS_RUNTIME_ENTRY_IP=self.f.config['entry_ip'])
        self.exchange_io, self.alarm, self.popen, self.clock = exchange_io, alarm, popen, clock
        self.origin = 'https://anas.nan.hlong.wang:19699'
        self.socket_dir = self.root / 'socket'
        self.credentials_root = self.root / 'credentials'
        self.client_dir = self.credentials_root / 'mail-cui'
        self.owner_password = 'CUIowner!' + os.urandom(24).hex()
        self.csrf = None
        self.jar = http.cookiejar.CookieJar()
        self.daemon = self.daemon_identity = None
        self.daemon_out = self.daemon_err = None
        self.unknown = False
        self.unknown_reasons = []
        self.config_pending = False
        self.original = self.last_config = self.last_etag = None
        self.changed = False
        self.config_restored = False
        self.daemon_stopped = False
        self.orphan_commands = []
        self.http_number = 0

    def mark_unknown(self, reason):
        self.unknown = True
        self.unknown_reasons.append(reason)
        # Mark memory before fsync; a failing journal cannot restore permission.
        self.journal.write('outcome-unknown', {'reason': reason, 'follow_on_mutation': False})

    def require_mutation(self):
        require(not self.unknown and not self.config_pending, 'unknown-forbids-follow-on-write')
        self.module_guard()

    def command(self, label, argv, timeout, *, mutation=False):
        self.budget.admit(timeout + 15)
        if mutation:
            self.require_mutation()
        self.module_guard()
        self.journal.write('command-intent', {'label': label, 'argv': list(map(str, argv)),
             'timeout': timeout, 'original_tail': 15, 'mutation': mutation})
        began = self.clock()
        self.budget.admit(timeout + 15)
        proc = self.popen(list(map(str, argv)), env=self.env, stdin=subprocess.DEVNULL,
                          stdout=subprocess.PIPE, stderr=subprocess.PIPE, start_new_session=True)
        try:
            birth = process_identity(proc.pid)
            self.journal.write('command-birth', {'label': label, 'identity': birth})
            out, err = proc.communicate(timeout=timeout)
        except BaseException:
            self.orphan_commands.append({'label': label, 'pid': proc.pid})
            # No SIGKILL / lifecycle replay. The sole owner inspects the original job.
            self.mark_unknown('command-terminal-unknown')
            raise
        try:
            durable_bytes(self.root / (label + '.stdout'), out)
            durable_bytes(self.root / (label + '.stderr'), err)
            self.journal.write('command-result', {'label': label, 'returncode': proc.returncode,
                'elapsed_seconds': self.clock() - began, 'original_child_terminal': True})
            require(self.clock() - began <= timeout + 15, 'command-record-completed-late')
        except BaseException:
            # A terminal child without its durable original response cannot confer
            # permission for the next lifecycle write or a guessed restoration.
            self.mark_unknown('command-result-record-unknown')
            raise
        if proc.returncode != 0:
            if mutation:
                self.mark_unknown('lifecycle-nonzero-not-restored')
            raise GateError('command-rejected')
        return out

    def core(self, label, *args, timeout=180, mutation=False):
        if args[0] in ('lock', 'plan', 'render', 'apply'):
            require('--module-root' in args
                    and args[args.index('--module-root') + 1] == self.modules,
                    'actual-module-root-required')
        raw = self.command(label, [self.core_path, *args], timeout, mutation=mutation)
        try:
            result = unique_json(raw)
            require(isinstance(result, dict) and result.get('ok') is True, 'core-response-invalid')
            return result
        except BaseException:
            if mutation:
                self.mark_unknown('lifecycle-response-invalid')
            raise

    def _io(self, method, pathname, value, etag, form):
        headers = {'Accept': 'application/json', 'Cache-Control': 'no-store'}
        body = None
        if method != 'GET':
            headers.update(Origin=self.origin, **{'X-CSRF-Token': self.csrf or ''})
        if value is not None:
            headers['Content-Type'] = 'application/x-www-form-urlencoded' if form else 'application/json'
            body = (urllib.parse.urlencode(value) if form else json.dumps(value, separators=(',', ':'))).encode()
        if etag:
            headers['If-Match'] = etag
        request = urllib.request.Request(self.origin + pathname, data=body, headers=headers, method=method)
        try:
            response = self.client.open(request, timeout=SOCKET_SECONDS)
        except urllib.error.HTTPError as error:
            response = error
        with response:
            raw = response.read(4 * 1024 * 1024 + 1)
            require(len(raw) <= 4 * 1024 * 1024, 'management-body-too-large')
            return response.status, response.headers.get('ETag'), response.headers.get('Location'), raw

    def http(self, method, pathname, value=None, etag=None, expected=200, form=False):
        allowed = {'GET': {'/api/v1/system', '/api/v1/auth/csrf', CONFIG_PATH},
                   'PUT': {CONFIG_PATH},
                   'POST': PATHS - {'/api/v1/system', '/api/v1/auth/csrf', CONFIG_PATH}}
        require(method in allowed and pathname in allowed[method], 'unsupported-management-request')
        if method == 'PUT':
            require(etag is not None and isinstance(value, dict), 'Config-CAS-required')
        if method != 'GET':
            require(not self.unknown, 'unknown-forbids-management-write')
            self.module_guard()
        self.budget.admit(EXCHANGE_SECONDS)
        self.http_number += 1
        request_id = self.http_number
        began = self.clock()
        dispatched = False
        try:
            # H includes the intent, the one open/body read, validation, and fsync.
            # The unchanged socket20 is not mistaken for a total request deadline.
            with self.alarm(EXCHANGE_SECONDS):
                intent = self.journal.write('http-intent', {'request_id': request_id, 'method': method,
                    'path': pathname, 'socket_seconds': SOCKET_SECONDS,
                    'absolute_seconds': EXCHANGE_SECONDS, 'planned_dispatches': 1})
                remaining = EXCHANGE_SECONDS - (self.clock() - began)
                require(remaining >= SOCKET_SECONDS, 'management-before-dispatch-budget')
                self.budget.admit(remaining)
                dispatched = True
                status, validator, location, raw = (self.exchange_io or self._io)(
                    method, pathname, value, etag, form)
                require(self.clock() - began <= EXCHANGE_SECONDS, 'management-response-late')
                require(isinstance(raw, bytes) and len(raw) <= 4 * 1024 * 1024,
                        'management-raw-shape')
                durable_bytes(self.root / ('http-%04d.body' % request_id), raw)
                if status == 303:
                    require(location == self.origin + '/' and not raw.strip(), 'enrollment-origin')
                require(self.owner_password.encode() not in raw, 'secret-in-management-response')
                result = unique_json(raw) if raw.strip() else {}
                require(status == expected, 'management-rejected')
                self.journal.write('http-result', {'request_id': request_id,
                    'intent': str(intent), 'status': status, 'etag': validator,
                    'location': location, 'elapsed_seconds': self.clock() - began,
                    'socket_seconds': SOCKET_SECONDS, 'absolute_seconds': EXCHANGE_SECONDS,
                    'actual_dispatches': 1, 'response_validated': True})
                require(self.clock() - began <= EXCHANGE_SECONDS, 'management-record-late')
                return result, validator
        except BaseException:
            if dispatched and method != 'GET':
                self.mark_unknown('management-write-outcome-unknown')
            elif not dispatched:
                self.journal.write('http-not-dispatched', {'request_id': request_id,
                    'actual_dispatches': 0, 'intent_may_exist': True})
            # A fixed GET may diagnose a write only with the original expected
            # tuple; this method does not retry it or confer any mutation right.
            raise

    def dms(self):
        self.budget.admit(20)
        row = self.f.inspect('mail_dms')
        require(row['State']['Running'] and row['Image'] == self.f.config['images']['mail_dms'],
                'actual-DMS-identity')
        mounts = [m for m in row['Mounts'] if m['Destination'] == '/var/mail-state']
        require(len(mounts) == 1 and mounts[0]['Type'] == 'bind' and mounts[0]['RW']
                and canonical(mounts[0]['Source']) == self.f.workspace / 'data/mail/mailstate',
                'native-data-outside-owned-workspace')
        require(not any((row['HostConfig'].get('PortBindings') or {}).get(str(port) + '/tcp')
                        for port in (2587, 2465)), 'native-peer-port-published')
        return row

    def healthy(self):
        self.budget.admit(500)
        require(len(self.f.config['images']) == 10
                and len(self.f.config['dependency_suffixes']) == 8, 'health-cardinality')
        self.f.guard()
        self.f.healthy_dependencies()
        for name in ('mail', 'postgres'):
            row = self.f.inspect(name)
            require(row['State']['Running'] and not row['State'].get('Paused')
                    and row['State'].get('Health', {}).get('Status') == 'healthy',
                    'actual-dependency-unhealthy')

    def queue_empty(self, label):
        self.budget.admit(65)
        row = self.dms()
        raw = self.command(label, [self.f.docker, 'exec', row['Id'], 'postqueue', '-j'], 30)
        require(not raw.strip(), 'original-native-queue-not-empty')

    def _locked_identity(self, provisional, expected, deadline):
        observed = provisional
        empty = hashlib.sha256(b'').hexdigest()
        while True:
            require(self.clock() < deadline, 'Full-startup35-identity-elapsed')
            require(self.daemon.poll() is None, 'Full-daemon-exited-before-lock')
            require(all(observed[k] == provisional[k] for k in ('pid', 'starttime', 'exe')),
                    'Full-startup-birth-changed')
            require(observed['cmdline_sha256'] in (empty, expected), 'Full-startup-argv-changed')
            if observed['cmdline_sha256'] == expected:
                self.daemon_identity = observed
                self.journal.write('full-locked-birth', observed)
                return
            time.sleep(min(.3, max(0, deadline - self.clock())))
            observed = process_identity(self.daemon.pid)

    def start_full(self):
        require(self.daemon is None, 'Full-already-started')
        for family, address in ((socket.AF_INET, ('127.0.0.1', 19699)),
                                (socket.AF_INET6, ('::1', 19699))):
            with socket.socket(family) as probe:
                probe.bind(address)
        row = self.dms()
        certmount = [m for m in row['Mounts'] if m['Destination'] == '/certs']
        require(len(certmount) == 1 and certmount[0]['Type'] == 'bind'
                and not certmount[0]['RW'], 'normal-readonly-TLS-mount')
        certroot = canonical(certmount[0]['Source'])
        require(certroot.is_relative_to(self.f.workspace / 'data'), 'TLS-owned-workspace')
        names = {'certificate': 'nan.hlong.wang.crt', 'private_key': 'nan.hlong.wang.key',
                 'issuer': 'nan.hlong.wang.issuer.crt', 'trust_bundle': 'anas-trust-bundle.crt',
                 'internal_ca': 'anas-internal-ca.crt', 'issuer_marker': '.issuer'}
        paths = {k: canonical(certroot / v) for k, v in names.items()}
        require(all(p.is_file() for p in paths.values()), 'normal-TLS-files-missing')
        require(paths['issuer_marker'].read_text().strip() == 'internal', 'normal-internal-issuer')
        actual_env = dict(x.split('=', 1) for x in row['Config']['Env'] if '=' in x)
        require(actual_env.get('SSL_CERT_PATH') == '/certs/' + names['certificate']
                and actual_env.get('SSL_KEY_PATH') == '/certs/' + names['private_key'], 'normal-serving-pair')
        self.command('normal-lego-verification', ['openssl', 'verify', '-CAfile', paths['trust_bundle'],
                    '-verify_hostname', 'anas.nan.hlong.wang', paths['certificate']], 60)
        require(len(str(self.socket_dir / 'install.sock')) < 100, 'service-socket-length')
        self.socket_dir.mkdir(mode=0o750)
        os.chown(self.socket_dir, 0, 65532)
        os.chmod(self.socket_dir, 0o750)
        cfg = {'api_version': 'anas.console-config/v1', 'mode': 'loopback', 'port': 19699,
          'allowed_dns_hosts': ['anas.nan.hlong.wang'], 'console_store': str(self.root / 'console-store'),
          'workspaces': [{'id': 'main', 'path': str(self.f.workspace)}],
          'tls': {'lego': {'base_domain': 'nan.hlong.wang', **{k: str(v) for k, v in paths.items()}}},
          'service_api': {'credentials_dir': str(self.credentials_root), 'clients': [
            {'id': 'mail-cui', 'enabled': True, 'uid': 65532, 'gid': 65532,
             'grants': [{'permission': 'mail.verification.read', 'workspace': 'main', 'resources': ['mail']}]}]},
          'mail_install_socket': {'directory': str(self.socket_dir), 'group_id': 65532}}
        config = self.root / 'anasd.json'
        durable(config, cfg)
        self.daemon_out = (self.root / 'anasd.stdout').open('xb')
        self.daemon_err = (self.root / 'anasd.stderr').open('xb')
        for stream in (self.daemon_out, self.daemon_err):
            os.fchmod(stream.fileno(), 0o600)
        argv = [str(self.anasd), '--config', str(config)]
        self.journal.write('full-spawn-intent', {'argv': argv, 'startup_seconds': FULL_STARTUP_SECONDS})
        self.budget.admit(FULL_STARTUP_SECONDS + 9 * EXCHANGE_SECONDS + 180 + 15)
        self.daemon = self.popen(argv, env=self.env, stdout=self.daemon_out,
                                 stderr=self.daemon_err, start_new_session=True)
        deadline = self.clock() + FULL_STARTUP_SECONDS
        first = process_identity(self.daemon.pid)
        self.journal.write('full-provisional-birth', first)
        require(first['pid'] == self.daemon.pid and first['exe'] == str(self.anasd), 'Full-first-exe')
        expected = hashlib.sha256(b'\0'.join(os.fsencode(x) for x in argv) + b'\0').hexdigest()
        self._locked_identity(first, expected, deadline)
        trust = ssl.create_default_context(cafile=str(paths['trust_bundle']))
        leaf = re.search(r'-----BEGIN CERTIFICATE-----.*?-----END CERTIFICATE-----',
                         paths['certificate'].read_text(), re.S)
        require(leaf is not None, 'normal-leaf-missing')
        expected_leaf = ssl.PEM_cert_to_DER_cert(leaf.group(0))
        class Connection(http.client.HTTPSConnection):
            def connect(connection):
                require(connection.host == 'anas.nan.hlong.wang' and connection.port == 19699,
                        'management-target-changed')
                raw = socket.create_connection(('127.0.0.1', 19699), timeout=SOCKET_SECONDS)
                connection.sock = trust.wrap_socket(raw, server_hostname='anas.nan.hlong.wang')
                require(connection.sock.getpeercert(binary_form=True) == expected_leaf, 'management-leaf-changed')
        class Handler(urllib.request.HTTPSHandler):
            def https_open(handler, request):
                return handler.do_open(Connection, request, context=trust)
        self.client = urllib.request.build_opener(urllib.request.ProxyHandler({}), Handler(),
                        urllib.request.HTTPCookieProcessor(self.jar), NoRedirect())
        while True:
            require(self.clock() < deadline, 'Full-startup35-serving-elapsed')
            require(self.daemon.poll() is None, 'Full-daemon-exited-before-serving')
            try:
                system, _ = self.http('GET', '/api/v1/system')
                if system.get('console_state') == 'enrollment':
                    break
            except (OSError, urllib.error.URLError):
                pass
            require(self.clock() < deadline, 'Full-startup35-serving-elapsed')
            time.sleep(min(.3, max(0, deadline - self.clock())))
        token = self.core('normal-enrollment-token', 'console', 'token', '--config', config,
                          '--ttl', '30m', '--json')
        require(token.get('state') == 'enrollment' and token.get('token'), 'normal-enrollment-token')
        csrf, _ = self.http('GET', '/api/v1/auth/csrf')
        self.csrf = csrf['csrf_token']
        session, _ = self.http('POST', '/api/v1/auth/bootstrap/exchange', {'token': token['token']})
        require(session.get('state') == 'enrollment', 'normal-enrollment-exchange')
        self.csrf = session['csrf_token']
        handoff, _ = self.http('POST', '/api/v1/auth/enrollment/handoffs', expected=201)
        require(handoff.get('target_origin') == self.origin
                and handoff.get('form_action') == self.origin + '/api/v1/auth/enrollment/exchange',
                'normal-enrollment-target')
        self.http('POST', '/api/v1/auth/enrollment/exchange', {'handoff': handoff['handoff']},
                  expected=303, form=True)
        cookies = [c.value for c in self.jar if c.name == '__Host-anas_enrollment_csrf']
        require(len(cookies) == 1, 'normal-enrollment-CSRF')
        self.csrf = cookies[0]
        owner, _ = self.http('POST', '/api/v1/auth/enrollment/owner',
                             {'password': self.owner_password}, expected=201)
        require(owner.get('state') == 'full', 'normal-Full-owner')
        csrf, _ = self.http('GET', '/api/v1/auth/csrf')
        self.csrf = csrf['csrf_token']
        session, _ = self.http('POST', '/api/v1/auth/login', {'password': self.owner_password})
        require(session.get('state') == 'full', 'normal-Full-login')
        self.csrf = session['csrf_token']
        system, _ = self.http('GET', '/api/v1/system')
        require(system.get('console_state') == 'full', 'normal-Full-state')
        token_path = canonical(self.client_dir / 'token')
        st = token_path.stat()
        require(st.st_uid == st.st_gid == 65532 and st.st_nlink == 1
                and stat.S_IMODE(st.st_mode) == 0o400, 'normal-service-credential-delivery')
        require((self.socket_dir / 'install.sock').is_socket(), 'normal-service-socket')
        self.journal.write('full-enrolled', {'mode': 'full', 'permission': 'mail.verification.read',
            'workspace': 'main', 'resources': ['mail'], 'credential_value_or_hash_emitted': False})

    def read_config(self):
        doc, etag = self.http('GET', CONFIG_PATH)
        require(doc.get('managed') is True and isinstance(doc.get('config'), dict)
                and isinstance(etag, str) and re.fullmatch(r'"[^"\r\n]+"', etag), 'managed-config-validator')
        fields = {x['path']: x for x in doc.get('fields', [])}
        field = fields.get('mail.outbound_passwords', {})
        require(field.get('editable') and field.get('sensitive') and field.get('store_input')
                and field.get('sensitive_state') == 'unset', 'minimal-original-Secret-not-unset')
        return doc, etag

    def capture_config(self):
        require(self.original is None, 'baseline-already-captured')
        doc, etag = self.read_config()
        values = doc['config'].get('modules', {}).get('mail', {}).get('config', {})
        require(not any(values.get(k) for k in SERVICE_FIELDS), 'original-service-integration-present')
        self.original = copy.deepcopy(doc['config'])
        self.last_config, self.last_etag = copy.deepcopy(self.original), etag
        self.journal.write('original-managed-state', {'config': self.original, 'etag': etag,
                                                    'Secret_state': 'unset'})

    def save_config(self, wanted):
        self.require_mutation()
        require(self.original is not None and self.last_config is not None, 'missing-owned-config')
        current, etag = self.read_config()
        require(current['config'] == self.last_config and etag == self.last_etag,
                'configuration-not-last-owned')
        self.config_pending = True
        self.changed = True
        try:
            saved, committed = self.http('PUT', CONFIG_PATH,
                {'config': wanted, 'sensitive': {'mail.outbound_passwords': {'operation': 'unset'}}}, etag)
            require(saved.get('config') == wanted and committed, 'saved-config-differs')
            reread, final_etag = self.read_config()
            require(reread['config'] == wanted and final_etag == committed, 'config-readback-unconfirmed')
            self.journal.write('owned-config-commit', {'etag': final_etag, 'config': wanted,
                               'Secret_state': 'unset', 'readback_confirmed': True})
            self.last_config, self.last_etag = copy.deepcopy(wanted), final_etag
            self.config_pending = False
        except BaseException:
            self.mark_unknown('config-write-or-readback-unknown')
            raise

    def attach(self):
        wanted = copy.deepcopy(self.original)
        values = wanted.setdefault('modules', {}).setdefault('mail', {}).setdefault('config', {})
        values.update(service_api_url=self.origin, service_api_workspace='main',
                      service_api_credentials_dir=str(self.client_dir),
                      service_api_socket_dir=str(self.socket_dir))
        self.save_config(wanted)

    def wait_healthy(self, label):
        self.budget.admit(680)
        deadline = self.clock() + 180
        required = sorted(set(self.f.config['dependency_suffixes']) | {'mail', 'postgres'})
        snapshots = []
        while True:
            statuses = []
            for suffix in required:
                remaining = deadline - self.clock()
                require(remaining > 0, 'original-health180-elapsed')
                raw = self.f.command(['inspect', self.f.prefix + suffix], timeout=min(10, remaining))
                rows = unique_json(raw)
                require(len(rows) == 1, 'ambiguous-owned-service')
                row = rows[0]
                directory = canonical((row['Config'].get('Labels') or {}).get(
                    'com.docker.compose.project.working_dir', '/'))
                require(row['Name'] == '/' + self.f.prefix + suffix
                        and row['Image'] == self.f.config['images'][suffix]
                        and directory.is_relative_to(self.f.workspace / '.anas/deployments'),
                        'owned-service-identity-changed')
                if suffix == 'mail_dms':
                    mounts = [m for m in row['Mounts'] if m['Destination'] == '/var/mail-state']
                    require(len(mounts) == 1 and mounts[0]['Type'] == 'bind' and mounts[0]['RW']
                            and canonical(mounts[0]['Source']) == self.f.workspace / 'data/mail/mailstate',
                            'native-data-mount-changed-during-health')
                state = row['State']
                statuses.append({'service': suffix, 'id': row['Id'], 'running': state['Running'],
                    'paused': bool(state.get('Paused')), 'health': state.get('Health', {}).get('Status')})
            require(self.clock() <= deadline, 'original-health-observation-late')
            snapshots.append(statuses)
            if all(x['running'] and not x['paused'] and x['health'] == 'healthy' for x in statuses):
                self.journal.write('apply-health-observations', {'phase': label, 'observations': snapshots})
                self.healthy()
                return
            time.sleep(min(2, max(0, deadline - self.clock())))

    def apply(self, label):
        self.require_mutation()
        self.queue_empty(label + '-queue')
        for phase in ('lock', 'plan', 'render'):
            self.core(label + '-' + phase, phase, '-w', self.f.workspace,
                      '--module-root', self.modules, '--json', mutation=True)
        self.core(label + '-apply', 'apply', '-w', self.f.workspace, '--module-root', self.modules,
                  '--no-snapshot', '--allow-risky', '-y', '--json', timeout=300, mutation=True)
        self.wait_healthy(label)

    def verify_mounts(self):
        self.budget.admit(40)
        mail = self.f.inspect('mail')
        for destination, source in (('/run/anas/service-client', self.client_dir),
                                    ('/run/anas/mail-install', self.socket_dir)):
            mounts = [m for m in mail['Mounts'] if m['Destination'] == destination]
            require(len(mounts) == 1 and mounts[0]['Type'] == 'bind' and not mounts[0]['RW']
                    and canonical(mounts[0]['Source']) == source, 'actual-service-mount-changed')
        raw = (Path('/proc') / str(mail['State']['Pid']) / 'status').read_text()
        for name in ('Uid', 'Gid'):
            found = re.search(r'^' + name + r':\s+([0-9\t ]+)$', raw, re.M)
            require(found is not None and found.group(1).split() == ['65532'] * 4,
                    'actual-Mail-service-identity')
        self.dms()

    def authenticate_restore(self):
        # The full apply + browser path can outlast LocalSessionIdleTTL30m.
        # This is a new normal owner login for restoration, never a renewal of
        # the original Mail verification run/receipt or a replay of an unknown.
        self.require_mutation()
        csrf, _ = self.http('GET', '/api/v1/auth/csrf')
        require(isinstance(csrf.get('csrf_token'), str) and csrf['csrf_token'],
                'restore-preauth-CSRF-unconfirmed')
        self.csrf = csrf['csrf_token']
        session, _ = self.http('POST', '/api/v1/auth/login', {'password': self.owner_password})
        try:
            require(session.get('state') == 'full' and isinstance(session.get('csrf_token'), str)
                    and session['csrf_token'], 'restore-new-Full-session-unconfirmed')
            self.csrf = session['csrf_token']
            self.journal.write('restore-fresh-normal-login', {'state': 'full',
                'original_verification_expiry_extended': False, 'prior_session_reused_as_proof': False,
                'config_CAS_still_required': True, 'credential_value_or_hash_emitted': False})
        except BaseException:
            self.mark_unknown('restore-new-login-record-unknown')
            raise

    def restore(self):
        self.require_mutation()
        require(self.changed and self.original is not None, 'no-owned-config-to-restore')
        self.queue_empty('before-restore-queue')
        self.authenticate_restore()
        self.save_config(copy.deepcopy(self.original))
        self.apply('restore-original-CUI-config')
        current, _ = self.read_config()
        require(current['config'] == self.original, 'original-config-not-restored')
        self.healthy()
        self.queue_empty('after-restore-queue')
        self.config_restored = True
        self.journal.write('normal-restoration', {'original_config': True, 'original_Secret_unset': True,
                            'normal_apply_health': True, 'queue_empty': True})

    def stop_full(self):
        if self.daemon is None:
            return
        self.budget.admit(DAEMON_STOP_SECONDS)
        require(not self.unknown and not self.config_pending, 'unknown-needs-owner-inspection')
        try:
            if self.daemon.poll() is None:
                require(self.daemon_identity is not None
                        and process_identity(self.daemon.pid) == self.daemon_identity,
                        'owned-Full-birth-not-locked-or-changed')
                self.journal.write('full-stop-intent', {'identity': self.daemon_identity,
                    'signal': 'SIGTERM', 'grace_seconds': DAEMON_STOP_SECONDS})
                # A durable intent can consume time; recheck the full original
                # grace and actual locked birth immediately before the one signal.
                self.budget.admit(DAEMON_STOP_SECONDS)
                require(process_identity(self.daemon.pid) == self.daemon_identity
                        and os.getpgid(self.daemon.pid) == self.daemon.pid, 'Full-stop-birth-changed')
                os.killpg(self.daemon.pid, signal.SIGTERM)
                self.daemon.wait(timeout=DAEMON_STOP_SECONDS)
            require(self.daemon.returncode in (0, -signal.SIGTERM), 'Full-exit-not-normal')
            self.journal.write('full-stopped', {'identity': self.daemon_identity,
                'original_child_returncode': self.daemon.returncode, 'normal_stop': True})
            self.daemon_stopped = True
        except BaseException:
            self.mark_unknown('Full-stop-unknown')
            raise
        finally:
            for stream in (self.daemon_out, self.daemon_err):
                if stream is not None:
                    stream.close()
