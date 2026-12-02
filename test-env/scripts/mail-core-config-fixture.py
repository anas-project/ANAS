#!/usr/bin/env python3
# TEST_CASES: MAILMOD-T-100
"""Protected Core configuration used by the owned Mail restore acceptance.

All writes use the real anasd ConfigService, its issued bootstrap session, CSRF
and a strong If-Match validator. The caller supplies the checked guest,
workspace, binaries, private command recorder and lease guard. No values print.
"""
import copy
import ctypes
import hashlib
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
import tempfile
import time
import urllib.error
import urllib.request


class ConfigGateError(RuntimeError):
    pass


def require(value, reason):
    if not value:
        raise ConfigGateError(reason)


def canonical(value):
    path = Path(value)
    require(path.is_absolute() and '..' not in path.parts and path.resolve() == path,
            'canonical owned configuration path required')
    require(not any(item.is_symlink() for item in [path, *path.parents]),
            'configuration path contains a symlink')
    return path


def private_json(path, value):
    with canonical(path).open('x') as target:
        os.fchmod(target.fileno(), 0o600)
        json.dump(value, target, indent=2)
        target.write('\n')


def file_sha(path):
    return hashlib.sha256(Path(path).read_bytes()).hexdigest()


def module_root_binding(fixture, inputs, workspace, *, require_view=True):
    """Verify the complete public local bundle; this is not an OCI install."""
    inputs, workspace = canonical(inputs), canonical(workspace)
    root = canonical(fixture['module_root'])
    manifest = canonical(fixture['module_root_manifest'])
    expected = fixture['module_root_manifest_sha256']
    require(root == inputs/'modules-sid-r1'
            and manifest == inputs/'module-root-sid-r1-manifest.json'
            and re.fullmatch(r'[a-f0-9]{64}', expected or ''),
            'explicit local module root binding differs')
    info = manifest.stat()
    require(stat.S_ISREG(info.st_mode) and stat.S_IMODE(info.st_mode) == 0o600
            and info.st_uid == 0 and info.st_nlink == 1 and info.st_size <= 16*1024*1024,
            'private public-bundle manifest differs')
    raw = manifest.read_bytes()
    require(hashlib.sha256(raw).hexdigest() == expected, 'public module manifest changed')
    document = json.loads(raw)
    require(document.get('schema') == 'anas.mail-module-root-manifest/v1'
            and document.get('module_root') == str(root) and root.is_dir()
            and root.stat().st_uid == 0
            and type(document.get('root_mode')) is int
            and stat.S_IMODE(root.stat().st_mode) == document['root_mode']
            and isinstance(document.get('entries'), list) and 0 < len(document['entries']) <= 50000,
            'public module manifest or root metadata differs')
    actual = []
    for base, directories, files in os.walk(root, followlinks=False):
        for name in directories+files:
            path = canonical(Path(base)/name)
            relative = path.relative_to(root).as_posix()
            require(relative and all(part not in ['', '.', '..'] for part in relative.split('/')),
                    'module entry escaped its exact root')
            info = path.lstat()
            require(info.st_uid == 0, 'public module entry ownership changed')
            row = {'path': relative, 'mode': stat.S_IMODE(info.st_mode)}
            if stat.S_ISDIR(info.st_mode):
                row['type'] = 'directory'
            elif stat.S_ISREG(info.st_mode):
                require(info.st_nlink == 1, 'public module file is multiply linked')
                row.update(type='file', size=info.st_size, sha256=file_sha(path))
            else:
                raise ConfigGateError('module root contains an unsupported filesystem node')
            actual.append(row)
    actual.sort(key=lambda row: row['path'])
    require(actual == document['entries'], 'module tree bytes, modes or exact inventory changed')
    binding = {key: fixture[key] for key in
               ['module_root', 'module_root_manifest', 'module_root_manifest_sha256']}
    if require_view:
        view = canonical(workspace/'.anas/module-view.json')
        info = view.stat()
        require(stat.S_ISREG(info.st_mode) and info.st_uid == 0 and info.st_nlink == 1
                and stat.S_IMODE(info.st_mode) == 0o600 and info.st_size <= 4096,
                'local bundle fixture view metadata differs')
        raw = view.read_bytes()
        require(json.loads(raw) == {'api_version': 'anas.module-view/v1',
                'digest': 'local-fixture-sha256:'+expected, 'module_root': str(root), 'installations': {}},
                'workspace does not use the exact local bundle fixture view')
        binding['module_view_sha256'] = hashlib.sha256(raw).hexdigest()
    return binding


def prepare_local_fixture_view(fixture, inputs, source_workspace, target_workspace):
    """Called only after the complete real offline saved-set comparison."""
    binding = module_root_binding(fixture, inputs, source_workspace)
    module_root_binding(fixture, inputs, target_workspace, require_view=False)
    source = canonical(Path(source_workspace)/'.anas/module-view.json')
    target = canonical(Path(target_workspace)/'.anas/module-view.json')
    require(source != target and target.parent.is_dir()
            and target.parent.stat().st_uid == 0 and target.parent.stat().st_mode & 0o022 == 0,
            'unsafe restored fixture view destination')
    raw, created = source.read_bytes(), False
    if target.exists():
        require(module_root_binding(fixture, inputs, target_workspace) == binding,
                'existing target fixture view metadata differs; never read or overwrite it')
        require(target.read_bytes() == raw, 'existing target module view differs; never overwrite it')
    else:
        descriptor, temporary = tempfile.mkstemp(prefix='.module-view-t100-', dir=target.parent)
        temporary = Path(temporary)
        try:
            with os.fdopen(descriptor, 'wb') as stream:
                os.fchmod(stream.fileno(), 0o600); stream.write(raw); stream.flush(); os.fsync(stream.fileno())
            libc = ctypes.CDLL(None, use_errno=True)
            require(hasattr(libc, 'renameat2'), 'exclusive atomic fixture publication is unavailable')
            if libc.renameat2(-100, os.fsencode(temporary), -100, os.fsencode(target), 1) != 0:
                raise OSError(ctypes.get_errno(), 'exclusive local fixture view publication failed')
            created = True
            descriptor = os.open(target.parent, os.O_RDONLY | os.O_DIRECTORY | os.O_NOFOLLOW)
            try: os.fsync(descriptor)
            finally: os.close(descriptor)
        finally:
            if temporary.exists():
                temporary.unlink()
    require(module_root_binding(fixture, inputs, target_workspace) == binding,
            'restored local fixture view does not match the original source binding')
    return {'created': created, 'existing_view_verified': not created, 'path': str(target),
            'module_view_sha256': binding['module_view_sha256'],
            'after_complete_offline_saved_set_comparison': True,
            'product_restore_evidence': False}


def process_identity(pid):
    root = Path('/proc')/str(pid)
    return {'pid': pid, 'starttime': (root/'stat').read_text().rsplit(')', 1)[1].split()[19],
            'exe': os.readlink(root/'exe'),
            'cmdline_sha256': hashlib.sha256((root/'cmdline').read_bytes()).hexdigest()}


def sensitive_strings(value):
    """Match individual opaque input values, including JSON-valued Secrets."""
    if isinstance(value, str):
        try:
            structured = json.loads(value)
        except (ValueError, TypeError):
            structured = None
        if isinstance(structured, (dict, list)):
            yield from sensitive_strings(structured)
        elif len(value) >= 16:
            yield value
    elif isinstance(value, dict):
        for child in value.values():
            yield from sensitive_strings(child)
    elif isinstance(value, list):
        for child in value:
            yield from sensitive_strings(child)


class NoRedirect(urllib.request.HTTPRedirectHandler):
    def redirect_request(self, request, *args, **kwargs):
        raise ConfigGateError('official configuration redirects are forbidden')


class MailCoreConfig:
    """One exact workspace and a single sequence of confirmed owned writes."""

    PUBLIC = {'mail.ingress_sources', 'mail.ingress_capacity_bytes', 'mail.outbound_routing'}
    SECRETS = {'mail.ingress_credentials': 'MAIL_INGRESS_CREDENTIALS',
               'mail.outbound_passwords': 'MAIL_OUTBOUND_PASSWORDS'}

    def __init__(self, *, scope, workspace, core, core_sha256, anasd, anasd_sha256,
                 output, env, command, guard, module_guard, public_fields, secret_fields, port=19700):
        require(os.geteuid() == 0 and os.name == 'posix', 'owned Linux guest root required')
        self.scope, self.workspace = canonical(scope), canonical(workspace)
        self.core, self.anasd, self.output = canonical(core), canonical(anasd), canonical(output)
        require(self.workspace.is_relative_to(self.scope) and self.output.is_relative_to(self.scope),
                'configuration helper escaped its exact owned scope')
        require(re.fullmatch(r'[a-f0-9]{64}', core_sha256 or '')
                and re.fullmatch(r'[a-f0-9]{64}', anasd_sha256 or '')
                and file_sha(self.core) == core_sha256 and file_sha(self.anasd) == anasd_sha256,
                'official binaries differ from their frozen identities')
        self.core_sha256, self.anasd_sha256 = core_sha256, anasd_sha256
        self.public_fields, self.secret_fields = set(public_fields), set(secret_fields)
        require(self.public_fields and self.public_fields <= self.PUBLIC
                and self.secret_fields and self.secret_fields <= self.SECRETS.keys(),
                'configuration fields outside the bounded Mail acceptance')
        require(isinstance(port, int) and 19000 <= port <= 19999, 'dedicated loopback console port required')
        self.port, self.origin = port, 'https://127.0.0.1:'+str(port)
        self.env, self.command, self.guard = dict(env), command, guard
        self.module_guard = module_guard
        self.output.mkdir(mode=0o700)
        self.jar, self.csrf = http.cookiejar.CookieJar(), None
        self.daemon = self.daemon_identity = None
        self.daemon_out = self.daemon_err = None
        self.counter = 0
        self.owned_config = self.owned_etag = self.owned_secrets = None
        self.mutation_attempted = False
        self.indeterminate = False

    def _guard(self):
        self.guard()
        self.module_guard()
        require(file_sha(self.core) == self.core_sha256 and file_sha(self.anasd) == self.anasd_sha256,
                'official binary changed during acceptance')
        if self.daemon is not None:
            require(self.daemon.poll() is None
                    and process_identity(self.daemon.pid) == self.daemon_identity,
                    'official owned configuration daemon identity changed')

    def _core(self, label, *args, timeout=45):
        code, raw = self.command(label, [str(self.core), *map(str, args), '--json'], timeout=timeout)
        result = json.loads(raw)
        require(code == 0 and result.get('ok') is True, 'official Core operation did not succeed')
        return result

    def _http(self, method, path, value=None, etag=None):
        if method != 'GET':
            self._guard()
        require(path in ['/api/v1/system', '/api/v1/auth/csrf',
                         '/api/v1/auth/bootstrap/exchange', '/api/v1/workspaces/main/config'],
                'unsupported official management path')
        headers = {'Accept': 'application/json', 'Cache-Control': 'no-store'}
        body = None
        if value is not None:
            body = json.dumps(value, separators=(',', ':')).encode()
            headers.update({'Content-Type': 'application/json', 'Origin': self.origin,
                            'X-CSRF-Token': self.csrf or ''})
        if etag is not None:
            headers['If-Match'] = etag
        request = urllib.request.Request(self.origin+path, data=body, headers=headers, method=method)
        try:
            response = self.client.open(request, timeout=15)
        except urllib.error.HTTPError as error:
            response = error
        with response:
            raw = response.read(4*1024*1024+1)
            status, validator = response.status, response.headers.get('ETag')
        require(len(raw) <= 4*1024*1024, 'official management response exceeded its limit')
        self.counter += 1
        private_json(self.output/('http-%03d.json' % self.counter),
                     {'method': method, 'path': path, 'status': status,
                      'etag': validator, 'body': raw.decode()})
        require(status == 200, 'official protected management API returned an unexpected status')
        if path.endswith('/config'):
            candidates = [secret['value'] for secret in (self.owned_secrets or {}).values()
                          if secret['state'] == 'set']
            if isinstance(value, dict):
                candidates.extend(item.get('value') for item in value.get('sensitive', {}).values())
            for needle in sensitive_strings(candidates):
                require(needle.encode() not in raw and json.dumps(needle)[1:-1].encode() not in raw,
                        'managed input exposed by configuration API')
        return json.loads(raw), validator

    def start(self):
        self._guard()
        for family, address in [(socket.AF_INET, ('127.0.0.1', self.port)),
                                (socket.AF_INET6, ('::1', self.port))]:
            with socket.socket(family) as probe:
                probe.bind(address)
        tls = self.output/'console-tls'
        tls.mkdir(mode=0o700)
        config = self.output/'anasd.json'
        private_json(config, {'api_version': 'anas.console-config/v1', 'mode': 'loopback',
                             'port': self.port, 'console_store': str(self.output/'console-store'),
                             'workspaces': [{'id': 'main', 'path': str(self.workspace)}],
                             'tls': {'temporary': {'certificate': str(tls/'temp-console.crt'),
                                                   'private_key': str(tls/'temp-console.key'),
                                                   'ip_addresses': ['127.0.0.1', '::1']}}})
        bootstrap = self._core('official-console-TLS', 'console', 'tls', '--self-signed',
                               '--config', config, '--ttl', '30m')
        require(bootstrap.get('state') == 'bootstrap' and bootstrap.get('token'),
                'official bootstrap token was not issued')
        self.daemon_out = (self.output/'anasd.stdout').open('xb')
        self.daemon_err = (self.output/'anasd.stderr').open('xb')
        for stream in [self.daemon_out, self.daemon_err]:
            os.fchmod(stream.fileno(), 0o600)
        self.daemon = subprocess.Popen([str(self.anasd), '--config', str(config)], env=self.env,
                                       stdout=self.daemon_out, stderr=self.daemon_err, start_new_session=True)
        self.daemon_identity = process_identity(self.daemon.pid)
        private_json(self.output/'owned-daemon.json', self.daemon_identity)
        trust = ssl.create_default_context(cafile=str(tls/'temp-console.crt'))
        trust.minimum_version = ssl.TLSVersion.TLSv1_2
        self.client = urllib.request.build_opener(urllib.request.ProxyHandler({}),
                       urllib.request.HTTPSHandler(context=trust),
                       urllib.request.HTTPCookieProcessor(self.jar), NoRedirect())
        deadline = time.monotonic()+25
        while True:
            require(self.daemon.poll() is None, 'official configuration daemon exited before serving')
            try:
                state, _ = self._http('GET', '/api/v1/system')
                break
            except (OSError, urllib.error.URLError):
                require(time.monotonic() < deadline, 'official loopback console did not become available')
                time.sleep(.25)
        require(state.get('console_state') == 'bootstrap', 'new console store was not in bootstrap state')
        csrf, _ = self._http('GET', '/api/v1/auth/csrf')
        self.csrf = csrf['csrf_token']
        session, _ = self._http('POST', '/api/v1/auth/bootstrap/exchange', {'token': bootstrap['token']})
        require(session.get('state') == 'bootstrap', 'official protected session was not established')
        self.csrf = session['csrf_token']
        return self.capture()

    def read(self):
        self._guard()
        document, etag = self._http('GET', '/api/v1/workspaces/main/config')
        require(document.get('managed') is True and isinstance(document.get('config'), dict)
                and etag and re.fullmatch(r'"[^"\r\n]+"', etag), 'managed config and strong validator required')
        fields = {item['path']: item for item in document['fields']}
        for path in self.public_fields:
            require(fields.get(path, {}).get('editable') and not fields[path].get('sensitive'),
                    'official public Mail field is not editable')
        for path in self.secret_fields:
            field = fields.get(path, {})
            require(field.get('editable') and field.get('sensitive') and field.get('store_input')
                    and field.get('sensitive_state') in ['set', 'unset'], 'managed Mail input is unavailable')
        return document, etag

    def _secrets(self, document):
        fields = {item['path']: item for item in document['fields']}
        result = {}
        for path in sorted(self.secret_fields):
            state, value = fields[path]['sensitive_state'], None
            if state == 'set':
                value = self._core('read-owned-managed-input', 'config', 'secret', 'get',
                                   self.SECRETS[path], '-w', self.workspace)['value']
                require(isinstance(value, str), 'official managed input was not a string')
            result[path] = {'state': state, 'value': value}
        return result

    def capture(self):
        require(self.owned_config is None, 'configuration baseline was already captured')
        document, etag = self.read()
        secrets = self._secrets(document)
        self.owned_config, self.owned_etag = copy.deepcopy(document['config']), etag
        self.owned_secrets = copy.deepcopy(secrets)
        baseline = {'document': document, 'etag': etag, 'secrets': secrets}
        private_json(self.output/'initial-managed-state.json', baseline)
        return baseline

    def assert_owned(self):
        document, etag = self.read()
        require(document['config'] == self.owned_config and etag == self.owned_etag
                and self._secrets(document) == self.owned_secrets,
                'configuration changed outside this test; do not overwrite it')
        return document

    def set_values(self, public, sensitive=None):
        """Only explicit fields change; absent input means preserve, not unset."""
        sensitive = sensitive or {}
        require(set(public) <= self.public_fields and set(sensitive) <= self.secret_fields,
                'configuration mutation escaped its exact Mail fields')
        require(public or sensitive, 'empty configuration mutation')
        self.assert_owned()
        document = copy.deepcopy(self.owned_config)
        for path, value in public.items():
            require(isinstance(value, str), 'Mail config input must retain its string type')
            module, field = path.split('.')
            document.setdefault('modules', {}).setdefault(module, {}).setdefault('config', {})[field] = value
        wanted_secrets = copy.deepcopy(self.owned_secrets)
        for path, mutation in sensitive.items():
            require(isinstance(mutation, dict)
                    and (set(mutation) == {'operation'} and mutation['operation'] == 'unset'
                         or set(mutation) == {'operation', 'value'} and mutation['operation'] == 'set'
                         and isinstance(mutation['value'], str)), 'explicit managed Secret operation required')
            wanted_secrets[path] = {'state': 'set' if mutation['operation'] == 'set' else 'unset',
                                    'value': mutation.get('value')}
        self.mutation_attempted = True
        # A timeout or failed readback leaves the owned write outcome unknown.
        # Callers must not apply or restore configuration after that boundary.
        self.indeterminate = True
        saved, commit_etag = self._http('PUT', '/api/v1/workspaces/main/config',
                                       {'config': document, 'sensitive': sensitive}, self.owned_etag)
        require(saved.get('config') == document, 'official saved configuration differs')
        readback, readback_etag = self.read()
        require(readback['config'] == document and readback_etag == commit_etag
                and self._secrets(readback) == wanted_secrets,
                'official readback did not confirm exact config and managed input')
        self.owned_config, self.owned_etag = copy.deepcopy(document), readback_etag
        self.owned_secrets = wanted_secrets
        self.indeterminate = False
        return readback

    def close(self):
        if self.daemon is None:
            return
        try:
            if self.daemon.poll() is None:
                require(process_identity(self.daemon.pid) == self.daemon_identity,
                        'owned daemon identity changed; owner inspection required')
                os.killpg(self.daemon.pid, signal.SIGTERM)
                self.daemon.wait(timeout=15)
            require(self.daemon.returncode in [0, -signal.SIGTERM],
                    'owned daemon did not stop cleanly; owner inspection required')
        finally:
            for stream in [self.daemon_out, self.daemon_err]:
                if stream is not None:
                    stream.close()
