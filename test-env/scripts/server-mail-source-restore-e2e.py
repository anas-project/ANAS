#!/usr/bin/env python3
# TEST_CASES: MAILMOD-T-100
"""Production relay and nonempty Mail source state across a real Core restore.

Only the sole isolated-guest owner runs these phases. The relay is a separate
guest process and uses no Docker network. Core backup/empty restore is performed
by the owner between drain and restored-auth; this runner never invents a backup,
inserts ledger rows, changes clocks, or treats readiness=503 as source evidence.
Every phase is single use and leaves its private state and original failures.
"""
import argparse
import copy
import datetime as dt
import email
from email.message import EmailMessage
from email.policy import SMTP
import hashlib
import http.client
import importlib.util
import ipaddress
import json
import os
from pathlib import Path
import re
import signal
import smtplib
import socket
import ssl
import stat
import subprocess
import time
import uuid

CORE = '653faa3c42b2de7955249d4f14c96478753d6dfc1bfe89cbc986413fcdbb6ace'
ANASD = '58443524b150258808ea3069184ee1563dc006539605be876db6bd5e61bd7058'
MAIL = '1001394141d40e155369a9ffbe04c8fe04e7b4208bd66d6b38d1bdf478f47a2b'
HELPER = 'b00863af49e51a818ceea5df2474528de3fed478143d265adcfd8f3536b8d425'
CONFIG_HELPER = '0f3108b1ae74609fbb87e4dd5255c3e5012329d9ef83296939da9ad8bd55d7ed'
RELAY = '9525ab3fedc029b80c8f96636f3784c38861994d6d9d0d679a45ac91e8b3f263'
COMPOSE = '76b324fc4454eb1e686f3219bfe796111872954952c200b16207995237a4aa52'
OLD_LEASES = {'anas-mail-lab-9d667210397c': '2026-11-14T16:46:31+00:00'}
GTUBE = 'XJS*C4JDBQADN1.NSBN3*2IDNEN*GTUBE-STANDARD-ANTI-UBE-TEST-EMAIL*C.34X'
EMPTY_ROUTES = hashlib.sha256(b'[]').hexdigest()


class GateError(RuntimeError):
    pass


def require(value, reason):
    if not value:
        raise GateError(reason)


def sha(path):
    return hashlib.sha256(Path(path).read_bytes()).hexdigest()


def canonical(value):
    path = Path(value)
    require(path.is_absolute() and '..' not in path.parts and path.resolve() == path,
            'canonical absolute owned path required')
    require(not any(item.is_symlink() for item in [path, *path.parents]), 'symlink in owned path')
    return path


def private(path):
    path = canonical(path)
    st = path.stat()
    require(stat.S_ISREG(st.st_mode) and st.st_nlink == 1 and st.st_mode & 0o077 == 0,
            'private regular input required')
    require(st.st_size <= 16*1024*1024, 'private input exceeds the bounded fixture')
    return json.loads(path.read_bytes())


def put(path, value):
    with canonical(path).open('x') as target:
        os.fchmod(target.fileno(), 0o600)
        json.dump(value, target, indent=2)
        target.write('\n')


def load_module(name, path, expected):
    require(sha(path) == expected, 'frozen helper changed')
    spec = importlib.util.spec_from_file_location(name, path)
    module = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(module)
    return module


def identifier(value):
    require(str(uuid.UUID(value)) == value, 'canonical actual identity required')
    return value


def process_identity(pid):
    p = Path('/proc')/str(pid)
    return {'pid': pid, 'starttime': (p/'stat').read_text().rsplit(')', 1)[1].split()[19],
            'exe': os.readlink(p/'exe'),
            'cmdline_sha256': hashlib.sha256((p/'cmdline').read_bytes()).hexdigest()}


class Run:
    def __init__(self, args):
        self.a, self.counter, self.manager = args, 0, None
        self.indeterminate, self.stopped_mail = False, None
        self.summary = {'schema': 'anas.mail-source-restore/v1', 'test_case': 'MAILMOD-T-100',
                        'phase': args.phase, 'passed': False, 'checks': {}, 'commands': [],
                        'credential_values_or_hashes_emitted': False,
                        'boundary': 'Real production local relay, formal Core/AD/PG/DMS, managed source configuration and real cold restore. No Cloudflare/public SMTP reachability or complete two-source replacement claimed.'}
        require(os.geteuid() == 0 and re.fullmatch(r'anas-mail-lab-[a-f0-9]{12}', args.expected_vm_id),
                'explicit owned Linux guest required')
        require(sha(args.fixture) == args.fixture_sha256, 'owner-selected immutable fixture changed')
        self.cfg = private(args.fixture)
        suffix = args.expected_vm_id.removeprefix('anas-mail-lab-')
        self.scope = canonical('/var/lib/anas-mail-go-test-'+suffix)
        self.inputs = canonical('/opt/anas-mail-formal-'+suffix)
        self.workspace = canonical(self.cfg['workspace'])
        provider = self.cfg['provider']
        require(provider in ['casdoor', 'llng'], 'formal provider differs')
        source = self.scope/'formal-r1'/provider/'workspace'
        target = self.scope/'formal-r1'/'restore-r100'/'workspace'
        want_workspace = target if args.phase.startswith('restored-') else source
        require(self.workspace == want_workspace and self.cfg['scope'] == str(self.scope)
                and self.cfg['vm_id'] == args.expected_vm_id and self.cfg['domain'] == 'nan.hlong.wang'
                and self.cfg['docker_root'] == str(self.scope/'docker')
                and self.cfg['docker_host'] == 'unix:///run/anas-mail-test-'+suffix+'.sock'
                and self.cfg['docker'] == '/opt/anas-mail-go-test-'+suffix+'/bin/docker'
                and self.cfg['core'] == str(self.inputs/'bin/anas')
                and self.cfg['core_sha256'] == CORE and self.cfg['mail_sha256'] == MAIL,
                'exact formal source or empty-restore fixture differs')
        require(Path('/var/lib/cloud/data/instance-id').read_text().strip() == args.expected_vm_id
                and Path('/sys/firmware/qemu_fw_cfg').is_dir(), 'guest identity differs')
        self.deadline = dt.datetime.fromisoformat(args.hard_deadline_utc.replace('Z', '+00:00'))
        require(self.deadline.tzinfo is not None and self.deadline.utcoffset() == dt.timedelta(0),
                'explicit UTC owner lease required')
        if args.expected_vm_id in OLD_LEASES:
            require(self.deadline <= dt.datetime.fromisoformat(OLD_LEASES[args.expected_vm_id]),
                    'existing guest lease may not be extended')
        for path in [args.output, args.fixture, args.state]:
            canonical(path)
            require(path.is_relative_to(self.scope), 'input/output escaped owned scope')
        require(args.output.is_relative_to(self.scope/'r100') and not args.output.exists(),
                'new exact phase output required')
        for path, expected in [(args.helper, HELPER), (args.config_helper, CONFIG_HELPER),
                               (args.anasd, ANASD), (args.relay, RELAY)]:
            require(canonical(path).is_relative_to(self.inputs) and sha(path) == expected,
                    'frozen runtime tool differs')
        self.h = load_module('mail_source_restore_fixture', args.helper, HELPER)
        self.ch = load_module('mail_source_managed_configuration', args.config_helper, CONFIG_HELPER)
        self.module_binding = self.ch.module_root_binding(self.cfg, self.inputs, self.workspace)
        self.modules = Path(self.module_binding['module_root'])
        require(sha(self.modules/'mail/docker-compose.yml') == COMPOSE, 'owned module bundle differs')
        self.offline = args.phase in ['external-advance', 'relay-stop']
        if self.offline:
            args.output.mkdir(mode=0o700)
            self.secret = args.output/'private'; self.secret.mkdir(mode=0o700)
            self.f = None
            self.env = {k: v for k, v in os.environ.items() if not k.startswith(('ANAS_', 'MAIL_', 'DOCKER_'))
                        and k.lower() not in ['http_proxy', 'https_proxy', 'all_proxy']}
            self.env.update(DOCKER_HOST=self.cfg['docker_host'], DOCKER_CONFIG=str(self.scope/'r037-docker-client'),
                            PATH=str(Path(self.cfg['docker']).parent)+':/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin')
            self.offline_guard()
        else:
            self.f = self.h.Fixture(self.cfg, args.output)
            self.secret, self.env = self.f.private, dict(self.f.env)
        self.env['ANAS_RUNTIME_ENTRY_IP'] = '10.0.2.15'
        self.state = private(args.state)
        self.relay_root = self.scope/'r100'/'external-relay'
        self.summary.update(core_sha256=CORE, mail_sha256=MAIL, relay_sha256=RELAY,
                            anasd_sha256=ANASD, vm_id=args.expected_vm_id,
                            script_sha256=sha(__file__), hard_deadline_utc=self.deadline.isoformat(),
                            module_binding=self.module_binding,
                            module_view_scope='Explicit local bundle acceptance fixture; not OCI or product restore evidence.')
        if args.phase != 'prepare':
            require(self.state.get('schema') == 'anas.mail-source-private/v1'
                    and self.state['vm_id'] == args.expected_vm_id
                    and self.state['source_workspace'] == str(source)
                    and self.state['relay_root'] == str(self.relay_root)
                    and self.state['module_binding'] == self.module_binding, 'phase lineage differs')
            identifier(self.state['source']['id']); identifier(self.state['source']['generation'])
            identifier(self.state['mailbox']['id']); identifier(self.state['mailbox']['owner_anchor'])

    def admit(self, seconds):
        require((self.deadline-dt.datetime.now(dt.timezone.utc)).total_seconds() >= seconds+300,
                'owner lease cannot fit phase plus normal cleanup reserve')

    def module_guard(self):
        require(self.ch.module_root_binding(self.cfg, self.inputs, self.workspace) == self.module_binding,
                'source root or fixture view changed during acceptance')

    def command(self, label, args, stdin=None, timeout=60, check=True, lifecycle=False):
        self.admit(timeout+10)
        if args and str(args[0]) == self.cfg['core']:
            self.module_guard()
        self.counter += 1
        stem = self.secret/('%03d-%s' % (self.counter, label))
        began = time.monotonic()
        # A running Core command keeps its own file descriptors if the owner
        # must inspect an indeterminate lifecycle. Never leave it writing to a
        # closed harness pipe or terminate a separate Core child implicitly.
        with stem.with_suffix('.stdout').open('xb') as stdout, stem.with_suffix('.stderr').open('xb') as stderr:
            os.fchmod(stdout.fileno(), 0o600); os.fchmod(stderr.fileno(), 0o600)
            process = subprocess.Popen(list(map(str, args)), env=self.env, stdin=subprocess.PIPE,
                                       stdout=stdout, stderr=stderr, start_new_session=True)
            try:
                process.communicate(stdin, timeout=timeout)
            except subprocess.TimeoutExpired:
                self.indeterminate = True
                put(stem.with_suffix('.process.json'), process_identity(process.pid))
                if lifecycle:
                    self.summary.update(owner_inspection_required=True, lifecycle_indeterminate=True)
                    raise GateError('Core lifecycle is still running; owner must inspect its recorded process')
                os.killpg(process.pid, signal.SIGTERM)
                try:
                    process.communicate(timeout=10)
                except subprocess.TimeoutExpired:
                    self.summary.update(owner_inspection_required=True)
                    raise GateError('exact diagnostic process did not terminate normally')
                raise GateError('bounded actual command timed out: '+label)
        out = stem.with_suffix('.stdout').read_bytes()
        self.summary['commands'].append({'phase': label, 'exit_code': process.returncode,
                                         'elapsed_seconds': round(time.monotonic()-began, 3)})
        require(not check or process.returncode == 0, 'actual command failed: '+label)
        return process.returncode, out

    def offline_guard(self):
        require(sha(self.cfg['docker']) == self.cfg['docker_sha256'] and sha(self.cfg['core']) == CORE,
                'offline frozen tools differ')
        for args, expected in [(['info', '--format', '{{.DockerRootDir}}'], self.cfg['docker_root']),
                               (['ps', '--format', '{{.Names}}'], '')]:
            row = subprocess.run([self.cfg['docker'], *args], env=self.env, capture_output=True, timeout=15)
            require(row.returncode == 0 and row.stdout.decode().strip() == expected,
                    'real Core source/target must be stopped before changing external state')

    def healthy(self):
        require(self.f is not None, 'running formal fixture required')
        self.f.guard(); self.f.healthy_dependencies()
        for name in ['mail', 'postgres']:
            state = self.f.inspect(name)['State']
            require(state['Running'] and not state.get('Paused') and state.get('Health', {}).get('Status') == 'healthy',
                    'local Mail dependency is unhealthy')

    def wait_healthy(self):
        end = time.monotonic()+180
        while True:
            states = [self.f.inspect(name) for name in sorted(set(self.cfg['dependency_suffixes'])|{'mail', 'postgres'})]
            require(all(row['Image'] == self.cfg['images'][row['Name'].removeprefix('/'+self.f.prefix)]
                        for row in states if row['Name'].removeprefix('/'+self.f.prefix) in self.cfg['images']),
                    'immutable production image changed after apply')
            if all(row['State']['Running'] and not row['State'].get('Paused')
                   and row['State'].get('Health', {}).get('Status') == 'healthy' for row in states):
                self.healthy(); return
            require(time.monotonic() < end, 'normal Core apply did not reach actual service health')
            time.sleep(2)

    def managed(self):
        self.manager = self.ch.MailCoreConfig(scope=self.scope, workspace=self.workspace,
            core=self.cfg['core'], core_sha256=CORE, anasd=self.a.anasd, anasd_sha256=ANASD,
            output=self.secret/'managed-config', env=self.env, command=self.command,
            guard=self.f.guard, module_guard=self.module_guard,
            public_fields=['mail.ingress_sources', 'mail.ingress_capacity_bytes'],
            secret_fields=['mail.ingress_credentials'])
        baseline = self.manager.start()
        return baseline

    def apply(self, label):
        self.admit(700)
        for phase in ['lock', 'plan', 'render', 'apply']:
            args = [self.cfg['core'], phase, '-w', self.workspace, '--module-root', self.modules, '--json']
            if phase == 'apply':
                args += ['--no-snapshot', '--allow-risky', '-y']
            _, raw = self.command(label+'-'+phase, args, timeout=300 if phase == 'apply' else 180, lifecycle=True)
            require(json.loads(raw).get('ok') is True, 'official Core phase did not report success')
        self.wait_healthy()
        self.stopped_mail = None

    def mount(self, suffix, destination):
        row = self.f.inspect(suffix)
        require(row['Image'] == self.cfg['images'][suffix], 'exact container image differs')
        mounts = [m for m in row['Mounts'] if m['Destination'] == destination and m['Type'] == 'bind']
        require(len(mounts) == 1, 'exact managed mount missing')
        source = canonical(mounts[0]['Source'])
        require(source.is_relative_to(self.workspace), 'managed mount escaped exact workspace')
        return source

    def runtime_sources(self):
        root = self.mount('mail', '/run/anas/mail-identity')
        path = canonical(root/'config.json')
        require(path.is_file() and path.stat().st_size < 1024*1024, 'bounded deployed Mail configuration missing')
        cfg = json.loads(path.read_bytes())
        put(self.secret/('runtime-config-'+str(time.monotonic_ns())+'.json'), cfg)
        return cfg

    def observe_admin_status(self, label):
        response = self.f.public(self.state['browser_observer'], 'mail', '/api/ingress')
        put(self.secret/('actual-admin-source-status-'+label+'.json'), response)
        if response['status'] == 401:
            self.summary['checks']['admin_status_'+label] = {'observed': False,
                'reason': 'previous_actual_IAM_session_no_longer_authorized; fresh observer required'}
            return
        require(response['status'] == 200 and response['body'].get('public_ready') is False,
                'actual administrator source status failed or reported public readiness')
        values = response['body'].get('sources', [])
        require(len(values) == 1 and values[0]['id'] == self.state['source']['id'],
                'actual administrator status describes a different source')
        value = values[0]
        require(value['mode'] == self.state['source']['mode'] and value['local_check'] == 'observed'
                and value['cloud_check'] == 'observed' and value['local']['last_poll']
                and value['local']['backlog'] >= 1 and value['local']['task_errors'] >= 1
                and value['cloud']['capacity_bytes'] == self.state['source']['capacity_bytes']
                and value['cloud']['delivered_days'] == self.state['source']['delivered_days'],
                'actual nonempty source status differs from persistent pipeline state')
        raw = json.dumps(response['body'])
        require(all(secret not in raw for secret in self.state['credentials'].values()),
                'source administrator API exposed a runtime credential')
        self.summary['checks']['admin_status_'+label] = {'observed': True,
            'real_last_success_present': True, 'real_backlog': value['local']['backlog'],
            'real_task_errors': value['local']['task_errors'],
            'actual_capacity_bytes': value['cloud']['capacity_bytes'],
            'actual_delivered_days': value['cloud']['delivered_days'],
            'UI_display_not_asserted_by_this_API_observer': True}

    def metadata(self):
        source, box = identifier(self.state['source']['id']), identifier(self.state['mailbox']['id'])
        query = "BEGIN READ ONLY; SELECT json_build_object('pg_now',clock_timestamp(),"
        parts = []
        for key, table, where, order in [
            ('route', 'mail.ingress_route_state', "source_id='%s'" % source, 'source_id'),
            ('operations', 'mail.ingress_route_operation', "source_id='%s'" % source, 'created_at,id'),
            ('bindings', 'mail.ingress_binding', "source_id='%s'" % source, 'id'),
            ('messages', 'mail.ingress_message', "source_id='%s'" % source, 'id'),
            ('poll', 'mail.ingress_poll', "source_id='%s'" % source, 'source_id'),
            ('mailbox', 'mail.mailbox', "id='%s'" % box, 'id'),
            ('addresses', 'mail.address', "mailbox_id='%s'" % box, 'address')]:
            parts.append("'%s',COALESCE((SELECT json_agg(row_to_json(q)) FROM (SELECT * FROM %s WHERE %s ORDER BY %s) q),'[]'::json)" % (key, table, where, order))
        return self.f.sql(self.cfg['mail_db'], query+','.join(parts)+'); ROLLBACK;')

    def observe_files(self, metadata):
        root = self.mount('mail_dms', '/var/mail')
        box = self.state['mailbox']
        require(re.fullmatch(r'store_[a-f0-9]{32}', box['storage_ref']), 'actual storage reference differs')
        home = canonical(root/box['storage_ref'])
        require(home.is_dir(), 'actual native mailbox storage missing')
        wanted = set(self.state['message_ids'].values())
        messages = {key: [] for key in wanted}
        visited = 0
        for directory, dirs, files in os.walk(home, followlinks=False):
            require(not any((Path(directory)/d).is_symlink() for d in dirs), 'mailbox contains symlink')
            if Path(directory).name not in ['cur', 'new']:
                continue
            for name in files:
                visited += 1; require(visited <= 5000, 'fixture mailbox inventory exceeded bound')
                path = canonical(Path(directory)/name)
                st = path.stat(); require(stat.S_ISREG(st.st_mode), 'native message is not regular')
                raw = path.read_bytes(); parsed = email.message_from_bytes(raw)
                message_id = str(parsed.get('Message-ID', ''))
                if message_id in wanted:
                    messages[message_id].append({'sha256': hashlib.sha256(raw).hexdigest(), 'bytes': len(raw),
                        'relative': str(path.relative_to(home)), 'uid': st.st_uid, 'gid': st.st_gid,
                        'mode': stat.S_IMODE(st.st_mode), 'subject': str(parsed.get('Subject', ''))})
        native = self.mount('mail_dms', '/var/mail-state')/'anas-control'/'intake'
        staging = self.mount('mail', '/var/lib/anas-mail-ingress')/self.state['source']['id']
        retained = {}
        for row in metadata['messages']:
            require(re.fullmatch(r'[a-f0-9]{64}', row['id']), 'actual intake key invalid')
            if row['phase'] == 'complete':
                continue
            item = {}
            for label, path in [('native', native/row['id']/'raw.eml'), ('NAS_staging', staging/(row['id']+'.eml'))]:
                path = canonical(path)
                require(path.is_file(), 'unfinished real original is missing')
                raw = path.read_bytes()
                require(hashlib.sha256(raw).hexdigest() == row['sha256'], 'retained original bytes differ from actual ledger')
                item[label] = {'bytes': len(raw), 'sha256': hashlib.sha256(raw).hexdigest(),
                               'mode': stat.S_IMODE(path.stat().st_mode)}
            retained[row['id']] = item
        return {'messages': messages, 'unfinished_originals': retained}

    def relay_guard(self):
        expected = self.state['relay_process']
        require(process_identity(expected['pid']) == expected and sha(Path('/proc')/str(expected['pid'])/'exe') == RELAY,
                'exact owned production relay process changed')
        require(self.state['relay_config'].startswith(str(self.relay_root)+'/'), 'relay config escaped its scope')
        cmdline = (Path('/proc')/str(expected['pid'])/'cmdline').read_bytes().split(b'\0')
        require(cmdline == [str(self.a.relay).encode(), self.state['relay_config'].encode(), b''],
                'relay command is not the exact production runtime config')

    def relay_http(self, path, *, reader=None, method='GET', value=None, expected=200):
        require(path in ['/v1/routes', '/v1/status', '/v1/messages'], 'unexpected production source endpoint')
        self.relay_guard()
        source = self.state['source']
        context = ssl.create_default_context(cafile=str(self.relay_root/'public-ca.crt'))
        context.minimum_version = ssl.TLSVersion.TLSv1_2
        connection = http.client.HTTPSConnection(self.state['relay_ip'], 18443, timeout=8, context=context)
        secret = reader or (self.state['credentials']['control'] if method == 'POST' else self.state['credentials']['reader'])
        headers = {'Authorization': 'Bearer '+secret, 'Accept': 'application/json', 'Cache-Control': 'no-store'}
        body = None
        if value is not None:
            body = json.dumps(value, separators=(',', ':')).encode(); headers['Content-Type'] = 'application/json'
        try:
            connection.request(method, path, body=body, headers=headers)
            response = connection.getresponse(); raw = response.read(4*1024*1024+1)
            status = response.status
            require(len(raw) <= 4*1024*1024, 'source reply exceeded bound')
            put(self.secret/('source-http-'+str(time.monotonic_ns())+'.json'),
                {'path': path, 'method': method, 'status': status, 'body': raw.decode(errors='replace')})
            require(status == expected, 'actual authenticated production source status differs')
            if expected != 200:
                return {'status': status}
            result = json.loads(raw)
            require(result.get('source_id') == source['id'] and result.get('generation') == source['generation'],
                    'real source identity differs')
            return result
        finally:
            connection.close()

    def start_relay(self, config_path):
        require(canonical(config_path).is_relative_to(self.relay_root), 'relay runtime path escaped its scope')
        streams = [(self.secret/'relay.stdout').open('xb'), (self.secret/'relay.stderr').open('xb')]
        for stream in streams:
            os.fchmod(stream.fileno(), 0o600)
        process = subprocess.Popen([str(self.a.relay), str(config_path)], env=self.env,
                                   stdout=streams[0], stderr=streams[1], start_new_session=True)
        self.state['relay_process'] = process_identity(process.pid)
        self.state['relay_config'] = str(config_path)
        put(self.secret/'owned-relay-process.json', self.state['relay_process'])
        self.checkpoint('relay-started')
        for stream in streams:
            stream.close()
        end = time.monotonic()+15
        while True:
            require(process.poll() is None, 'production relay exited before readiness')
            try:
                self.relay_http('/v1/status'); break
            except (OSError, ssl.SSLError):
                require(time.monotonic() < end, 'production relay did not become available')
                time.sleep(.2)
        return process

    def stop_relay(self):
        self.relay_guard()
        identity = self.state['relay_process']
        os.kill(identity['pid'], signal.SIGTERM)
        end = time.monotonic()+20
        while (Path('/proc')/str(identity['pid'])).exists():
            # A finished detached process may briefly remain as a zombie.
            try:
                status = (Path('/proc')/str(identity['pid'])/'stat').read_text().rsplit(')', 1)[1].split()
            except FileNotFoundError:
                break
            require(status[19] == identity['starttime'], 'relay PID was reused during shutdown')
            if status[0] == 'Z':
                break
            require(process_identity(identity['pid']) == identity, 'relay process changed during shutdown')
            require(time.monotonic() < end, 'production relay did not stop; owner inspection required')
            time.sleep(.2)
        self.summary['checks']['exact_production_relay_stopped_normally'] = True

    def send(self, kind):
        self.relay_guard()
        box = self.state['mailbox']; address = self.state['address']
        require(re.fullmatch(r'[a-z0-9._+-]+@nan\.hlong\.wang', address), 'only owned synthetic address allowed')
        marker = self.state['marker']; message_id = '<t100-'+marker+'-'+kind+'@nan.hlong.wang>'
        require(kind in ['clean', 'rejected', 'draining'] and kind not in self.state['message_ids'],
                'message phase is single use')
        msg = EmailMessage(policy=SMTP)
        msg['From'] = address; msg['To'] = address; msg['Subject'] = 'ANAS T100 '+kind+' '+marker
        msg['Message-ID'] = message_id
        msg.set_content(GTUBE+'\n' if kind == 'rejected' else 'Controlled production source '+kind+' '+marker+'\n')
        raw = msg.as_bytes()
        with (self.secret/(kind+'.eml')).open('xb') as target:
            os.fchmod(target.fileno(), 0o600); target.write(raw)
        context = ssl.create_default_context(cafile=str(self.relay_root/'public-ca.crt'))
        context.minimum_version = ssl.TLSVersion.TLSv1_2
        client = smtplib.SMTP(self.state['relay_ip'], 12525, timeout=15)
        try:
            client.ehlo('controlled.nan.hlong.wang'); client.starttls(context=context); client.ehlo('controlled.nan.hlong.wang')
            require(client.mail(address)[0] == 250 and client.rcpt(address)[0] == 250,
                    'real relay rejected its already confirmed own target')
            code, reply = client.data(raw)
            put(self.secret/(kind+'-submission.json'), {'code': code, 'reply': reply.decode(errors='replace')})
            require(code == 250, 'production relay did not persist actual SMTP DATA')
        finally:
            try: client.quit()
            except Exception: client.close()
        self.state['message_ids'][kind] = message_id
        self.checkpoint('SMTP-'+kind+'-accepted')
        self.summary['checks']['real_verified_TLS_SMTP_'+kind] = True

    def await_messages(self, wanted_complete, count):
        end = time.monotonic()+150
        while True:
            meta = self.metadata()
            messages = meta['messages']
            complete = [x for x in messages if x['phase'] == 'complete' and x['native_state'] in ['stored', 'processed']]
            rejected = [x for x in messages if x['phase'] == 'native' and x['native_state'] == 'rejected'
                        and x['acknowledged_at'] is None and x['completed_at'] is None]
            if len(messages) == count and len(complete) == wanted_complete and len(rejected) == 1:
                require(meta['poll'] and meta['poll'][0]['last_success'] and meta['poll'][0]['route_revision'] > 0,
                        'actual pull progress has never succeeded')
                files = self.observe_files(meta)
                require(all(len(files['messages'][self.state['message_ids'][kind]]) == 1 for kind in ['clean', 'draining']
                            if kind in self.state['message_ids'])
                        and files['messages'][self.state['message_ids']['rejected']] == [],
                        'actual native stored-message or rejected-message count differs')
                require(len(files['unfinished_originals']) == 1, 'actual unacknowledged original was not retained')
                return meta, files
            require(time.monotonic() < end, 'real source/native pipeline did not reach required persistent outcomes')
            time.sleep(2)

    def save_state(self, completed_phase):
        self.state['completed_phase'] = completed_phase
        self.state['observed_at'] = dt.datetime.now(dt.timezone.utc).isoformat()
        put(self.secret/'state.json', self.state)

    def checkpoint(self, label):
        put(self.secret/('checkpoint-'+label+'-'+str(time.monotonic_ns())+'.json'), self.state)

    def cold_lineage(self, activated):
        require(self.a.cold_state is not None and canonical(self.a.cold_state).is_relative_to(self.scope/'r100'),
                'complete owner cold-controller evidence is required')
        cold = private(self.a.cold_state)
        target = self.scope/'formal-r1'/'restore-r100'/'workspace'
        backups = self.scope/'formal-r1'/'r100-cold-backups'
        target_prefix = ('mfrc' if self.cfg['provider'] == 'casdoor' else 'mfrl')+self.a.expected_vm_id[-12:-6]+'_'
        require(cold.get('schema') == 'anas.mail-source-cold-state/v1'
                and cold.get('vm_id') == self.a.expected_vm_id
                and cold.get('source_workspace') == self.state['source_workspace']
                and cold.get('target_workspace') == str(target) and cold.get('target_prefix') == target_prefix
                and cold.get('backups') == str(backups) and cold.get('source_runner_sha256') == sha(__file__)
                and cold.get('core_sha256') == CORE and cold.get('mail_sha256') == MAIL
                and cold.get('module_binding') == self.module_binding
                and cold.get('offline_saved_set_exact') is True and cold.get('empty_Btrfs_Core_restore') is True
                and cold.get('source_stopped') is True and cold.get('activated') is activated
                and re.fullmatch(r'[a-f0-9]{64}', cold.get('controller_sha256', '')),
                'complete actual Core cold-restore lineage differs')
        require(set(cold.get('trees', {})) == {'data', 'userdata'}
                and all(row.get('exact') is True and row.get('entries', -1) >= 0 and row.get('bytes', -1) >= 0
                 for row in cold['trees'].values()) and cold['trees']['data']['entries'] > 0,
                 'full offline saved-set comparison is absent')
        view = cold.get('target_fixture_view', {})
        require(view.get('path') == str(target/'.anas/module-view.json')
                and view.get('after_complete_offline_saved_set_comparison') is True
                and view.get('product_restore_evidence') is False
                and view.get('module_view_sha256') == self.module_binding['module_view_sha256']
                and self.ch.module_root_binding(self.cfg, self.inputs, target) == self.module_binding,
                'explicit post-comparison target fixture view differs')
        require(re.fullmatch(r'[A-Za-z0-9._:-]{1,128}', cold.get('backup_id', ''))
                and re.fullmatch(r'[A-Za-z0-9._:-]{1,128}', cold.get('snapshot_id', '')),
                'actual cold snapshot identity is missing')
        for field in ['source_state_path', 'actual_backup_result_path', 'capture_result_path']:
            require(canonical(cold[field]).is_relative_to(self.scope/'r100'), 'cold evidence path escaped owned case')
        source = private(Path(cold['source_state_path']))
        require(source.get('completed_phase') == 'drain' and source.get('vm_id') == self.a.expected_vm_id,
                'cold capture did not use the real completed draining phase')
        for field in ['source', 'mailbox', 'message_ids', 'cold_metadata', 'cold_files', 'cold_routes',
                      'owned_managed_config', 'owned_managed_secret', 'module_binding']:
            require(source[field] == self.state[field], 'restored source state belongs to a different cold subject')
        created = private(Path(cold['actual_backup_result_path']))
        require(created.get('ok') is True and created.get('mode') == 'snapshot'
                and all(created.get(k) == cold[k] for k in ['backup_id', 'snapshot_id']),
                'cold-controller state does not match the actual Core backup result')
        capture = private(Path(cold['capture_result_path']))
        require(capture.get('schema') == 'anas.mail-source-cold/v1' and capture.get('phase') == 'capture-restore'
                and capture.get('passed') is True and capture.get('script_sha256') == cold['controller_sha256']
                and capture.get('source_runner_sha256') == sha(__file__)
                and capture.get('module_binding') == self.module_binding
                and capture.get('saved_trees') == cold['trees']
                and all(capture.get('checks', {}).get(key) is True for key in [
                    'actual_Core_cold_snapshot_and_verify', 'independent_relay_live_across_Core_stop_and_restore',
                    'real_empty_Btrfs_target_restored', 'all_config_Secret_and_data_bytes_modes_owners_equal',
                    'no_service_started_before_offline_compare',
                    'local_fixture_view_prepared_only_after_full_offline_compare']), 'real cold-controller phase did not finish successfully')
        require(canonical(backups/cold['backup_id']).is_dir() and target.is_dir(), 'actual backup or restored target is absent')
        _, mount = self.command('actual-restored-Btrfs-boundary', ['findmnt', '-n', '-o', 'FSTYPE,TARGET', '-T', target])
        fields = mount.decode().strip().split()
        require(len(fields) == 2 and fields[0] == 'btrfs' and Path(fields[1]) == self.scope/'formal-r1',
                'real restored workspace left its owned Btrfs mount')
        if activated:
            require(canonical(cold['target_fixture']) == self.a.fixture
                    and self.cfg['prefix'] == target_prefix and self.workspace == target,
                    'target API/native observation did not use the actual restored fixture')
            require(canonical(cold['activation_result_path']).is_relative_to(self.scope/'r100'),
                    'activation evidence escaped owned case')
            activation = private(Path(cold['activation_result_path']))
            require(activation.get('schema') == 'anas.mail-source-cold/v1' and activation.get('phase') == 'activate'
                    and activation.get('passed') is True and activation.get('script_sha256') == cold['controller_sha256']
                    and activation.get('source_runner_sha256') == sha(__file__)
                    and activation.get('module_binding') == self.module_binding
                    and all(activation.get('checks', {}).get(key) is True for key in [
                        'offline_saved_set_rechecked_before_activation', 'normal_Core_prefix_binding_lock_plan_render_apply',
                        'exact_restored_Mail_ELF_and_dependencies_healthy', 'external_current_state_unchanged_by_activation']),
                    'real normal Core activation did not finish successfully')
            require(self.state.get('actual_backup') == {k: cold[k] for k in ['backup_id', 'snapshot_id']}
                    and self.state['previous_reader'] == source['credentials']['reader']
                    and self.state['credentials']['control'] == source['credentials']['control'],
                    'external credential change is not bound to this real cold backup')
        else:
            require(self.a.state == Path(cold['source_state_path']) and self.state['credentials'] == source['credentials']
                    and self.state['relay_process'] == cold['relay_process'],
                    'post-backup external change did not start from the exact still-live source')
        return cold

    def prepare(self):
        self.admit(1200); self.healthy()
        capture = self.state
        require(capture['source_workspace'] == str(self.workspace) and capture['source_prefix'] == self.f.prefix
                and capture['core_sha256'] == CORE and capture['mail_sha256'] == MAIL,
                'actual IAM/native capture differs from this formal source')
        self.h.validate_browser(capture['browser'], self.cfg['provider'])
        live = self.f.public(capture['browser'], 'mail', '/api/me')
        require(live['status'] == 200, 'source actual IAM session is not currently authorized')
        admin = self.f.public(capture['browser'], 'mail', '/api/ingress')
        require(admin['status'] == 200 and admin['body'].get('sources') == [],
                'fresh actual administrator with unused source status required')
        box_id = identifier(capture['credential']['mailbox_id'])
        box = self.f.sql(self.cfg['mail_db'], "BEGIN READ ONLY; SELECT row_to_json(q) FROM (SELECT * FROM mail.mailbox WHERE id='%s') q; ROLLBACK;" % box_id)
        require(box and box['state'] == 'active' and box['owner_anchor'] == live['body']['anchor'],
                'actual selected mailbox is unavailable or belongs to another person')
        baseline = self.managed()
        old = baseline['document']['config']['modules']['mail'].get('config', {})
        require(json.loads(old.get('ingress_sources') or '[]') == []
                and baseline['secrets']['mail.ingress_credentials']['state'] == 'unset',
                'dedicated source acceptance requires an unused source configuration')
        require(not self.relay_root.exists(), 'production relay directory already exists')
        self.relay_root.mkdir(mode=0o700)
        relay_ip = str(ipaddress.ip_address(self.a.relay_ip))
        require(ipaddress.ip_address(relay_ip).is_private and not ipaddress.ip_address(relay_ip).is_loopback,
                'independent guest private interface required')
        _, interfaces = self.command('actual-private-interface', ['ip', '-j', '-4', 'address', 'show'])
        require(any(a.get('local') == relay_ip for row in json.loads(interfaces) for a in row.get('addr_info', [])),
                'selected relay IP is not assigned to this owned guest')
        for port in [18443, 12525]:
            with socket.socket() as probe: probe.bind((relay_ip, port))
        certs = self.mount('mail_dms', '/certs')
        ca = canonical(certs.parent/'ca'/'ca.crt'); key = canonical(certs.parent/'ca'/'ca.key')
        require(ca.is_file() and key.is_file() and ca.is_relative_to(self.workspace/'data')
                and ca.read_bytes() == (certs/'anas-internal-ca.crt').read_bytes(), 'actual owned Core CA differs')
        (self.relay_root/'public-ca.crt').write_bytes(ca.read_bytes())
        (self.relay_root/'public-ca.crt').chmod(0o600)
        leaf, leaf_key, csr = [self.relay_root/x for x in ['relay.crt', 'relay.key', 'relay.csr']]
        ext = self.relay_root/'relay.extensions'
        ext.write_text('basicConstraints=critical,CA:FALSE\nkeyUsage=critical,digitalSignature,keyEncipherment\nextendedKeyUsage=serverAuth\nsubjectAltName=IP:'+relay_ip+',DNS:relay.nan.hlong.wang\n'); ext.chmod(0o600)
        self.command('owned-relay-leaf-request', ['openssl', 'req', '-new', '-newkey', 'rsa:2048', '-nodes',
                     '-keyout', leaf_key, '-out', csr, '-subj', '/CN=relay.nan.hlong.wang'])
        self.command('owned-Core-CA-sign-relay-leaf', ['openssl', 'x509', '-req', '-in', csr, '-CA', ca,
                     '-CAkey', key, '-set_serial', '0x'+os.urandom(16).hex(), '-days', '1', '-sha256',
                     '-extfile', ext, '-out', leaf])
        for name in [relay_ip, 'relay.nan.hlong.wang']:
            self.command('verified-relay-leaf', ['openssl', 'verify', '-CAfile', ca,
                         '-verify_ip' if name == relay_ip else '-verify_hostname', name, leaf])
        source = {'id': str(uuid.uuid4()), 'generation': str(uuid.uuid4()), 'provider': 'cloud-relay', 'mode': 'active',
                  'origin': 'https://'+relay_ip+':18443', 'domains': ['nan.hlong.wang'],
                  'capacity_bytes': 64*1024*1024, 'delivered_days': 7, 'notifications': False, 'ipv4_only': True}
        credentials = {'reader': os.urandom(32).hex(), 'control': os.urandom(32).hex()}
        runtime = {'schema': 'anas.mail-vps-runtime/v1', 'directory': str(self.relay_root/'ledger'),
            'source_id': source['id'], 'generation': source['generation'], 'domains': source['domains'],
            'capacity_bytes': source['capacity_bytes'], 'delivered_days': source['delivered_days'],
            'listen': relay_ip+':18443', 'certificate_host': relay_ip, **credentials,
            'tls_certificate': leaf.read_text(), 'tls_private_key': leaf_key.read_text(),
            'notification_origin': '', 'notification_secret': '', 'notification_ca': '',
            'smtp_listen': relay_ip+':12525', 'smtp_hostname': 'relay.nan.hlong.wang'}
        config_path = self.relay_root/'runtime-original.json'; put(config_path, runtime)
        self.state = {'schema': 'anas.mail-source-private/v1', 'vm_id': self.a.expected_vm_id,
            'source_workspace': str(self.workspace), 'source_prefix': self.f.prefix,
            'module_binding': copy.deepcopy(self.module_binding),
            'relay_root': str(self.relay_root), 'relay_ip': relay_ip, 'source': source,
            'credentials': credentials, 'mailbox': box, 'address': capture['credential']['default_address'],
            'marker': os.urandom(12).hex(), 'message_ids': {}, 'original_managed': baseline,
            'browser_observer': capture['browser'],
            'browser_public': {**capture['browser'], 'cookies': [], 'challenge': None}}
        self.command('production-relay-initialize', [self.a.relay, 'init', config_path])
        self.start_relay(config_path)
        self.manager.set_values({'mail.ingress_sources': json.dumps([source], separators=(',', ':')),
                                 'mail.ingress_capacity_bytes': str(source['capacity_bytes'])},
                                {'mail.ingress_credentials': {'operation': 'set', 'value': json.dumps({source['id']: credentials}, separators=(',', ':'))}})
        self.checkpoint('active-configuration-committed')
        self.apply('explicit-active-source')
        deployed = self.runtime_sources()
        require(deployed['Sources'] == [{**source, 'credentials': credentials}], 'normal deployed source or managed input differs')
        end = time.monotonic()+90
        while True:
            routes = self.relay_http('/v1/routes')
            matching = [b for b in routes['bindings'] if b['address'] == self.state['address'] and b['closed_sequence'] is None]
            if len(matching) == 1 and matching[0]['mailbox_id'] == box['id'] and matching[0]['owner_anchor'] == box['owner_anchor']:
                break
            require(time.monotonic() < end, 'actual source routes were not published from formal directory')
            time.sleep(1)
        self.send('clean'); self.send('rejected')
        metadata, files = self.await_messages(1, 2)
        self.state.update(active_routes=routes, active_metadata=metadata, active_files=files,
                          owned_managed_config=copy.deepcopy(self.manager.owned_config),
                          owned_managed_secret=copy.deepcopy(self.manager.owned_secrets))
        self.observe_admin_status('active')
        self.save_state('prepare')
        self.summary['checks'].update(real_normal_config_and_managed_source_Secret=True,
            real_formal_directory_to_production_relay_routes=True, actual_completed_message_and_dedup=True,
            actual_native_GTUBE_rejection_retains_original_without_source_ACK=True,
            real_nonempty_pull_progress=True, relay_outside_Core_workspace_and_Docker_network=True)

    def drain(self):
        self.admit(1000); self.healthy(); self.relay_guard()
        require(self.state['completed_phase'] == 'prepare', 'fresh prepared source lineage required')
        self.managed()
        require(self.manager.owned_config == self.state['owned_managed_config']
                and self.manager.owned_secrets == self.state['owned_managed_secret'], 'source config changed outside this acceptance')
        original = self.relay_http('/v1/routes')
        mail = self.f.inspect('mail'); self.stopped_mail = {'id': mail['Id'], 'image': mail['Image']}
        self.command('controlled-owned-consumer-stop', [self.f.docker, 'stop', '--time', '20', mail['Id']], timeout=35)
        require(not self.f.inspect('mail')['State']['Running'], 'controlled consumer did not stop')
        # The independent source remains alive and accepts while the NAS consumer
        # is absent. This exact third item is the real draining-backlog witness.
        self.send('draining')
        require(len(self.metadata()['messages']) == 2, 'stopped consumer unexpectedly imported the backlog witness')
        self.state['source']['mode'] = 'draining'
        self.manager.set_values({'mail.ingress_sources': json.dumps([self.state['source']], separators=(',', ':'))})
        self.checkpoint('draining-configuration-committed')
        self.apply('explicit-draining-source')
        metadata, files = self.await_messages(2, 3)
        end = time.monotonic()+90
        while True:
            routes = self.relay_http('/v1/routes')
            metadata = self.metadata()
            if routes['revision'] > original['revision'] and routes['bindings'] and all(b['closed_sequence'] is not None for b in routes['bindings']) and metadata['route'][0]['revision'] == routes['revision'] and all(b['closed_sequence'] is not None for b in metadata['bindings']):
                break
            require(time.monotonic() < end, 'explicit draining did not close actual source bindings')
            time.sleep(1)
        require({b['id']: {k: v for k, v in b.items() if k != 'closed_sequence'} for b in routes['bindings']}
                == {b['id']: {k: v for k, v in b.items() if k != 'closed_sequence'} for b in original['bindings']},
                'draining changed a mailbox ownership or immutable acceptance boundary')
        require(metadata['mailbox'][0]['id'] == self.state['mailbox']['id']
                and metadata['mailbox'][0]['owner_anchor'] == self.state['mailbox']['owner_anchor'], 'mailbox identity changed during draining')
        require(self.manager.owned_config['modules']['mail']['config'].get('outbound_routing')
                == self.state['original_managed']['document']['config']['modules']['mail'].get('config', {}).get('outbound_routing'),
                'explicit receiving drain changed outbound configuration')
        self.state.update(cold_metadata=metadata, cold_files=files, cold_routes=routes,
                          owned_managed_config=copy.deepcopy(self.manager.owned_config),
                          owned_managed_secret=copy.deepcopy(self.manager.owned_secrets))
        self.observe_admin_status('draining')
        self.save_state('drain')
        self.summary['checks'].update(explicit_managed_mode_applied_and_each_binding_closed=True,
            actual_old_source_backlog_completed_after_draining=True, original_completed_dedup_preserved=True,
            unfinished_rejected_original_retained=True, mailbox_ownership_and_outbound_unchanged=True,
            production_relay_remains_live_independently=True)
        self.summary['boundary_R062'] = 'Real explicit single-source draining and backlog convergence. A new active direct-relay replacement is not claimed; production requires an existing public routing binding/cutover proof for that separate path.'

    def external_advance(self):
        self.admit(180); self.offline_guard(); self.relay_guard()
        require(self.state['completed_phase'] == 'drain', 'actual completed drain required')
        cold = self.cold_lineage(False)
        before = self.relay_http('/v1/routes')
        require(before == self.state['cold_routes'], 'external source changed before intentional post-backup conflict')
        self.stop_relay()
        runtime = private(Path(self.state['relay_config']))
        old_reader = self.state['credentials']['reader']
        runtime['reader'] = os.urandom(32).hex()
        self.state['previous_reader'] = old_reader
        self.state['credentials']['reader'] = runtime['reader']
        config_path = self.relay_root/'runtime-rotated.json'; put(config_path, runtime)
        self.start_relay(config_path)
        self.relay_http('/v1/routes', reader=old_reader, expected=401)
        require(self.relay_http('/v1/routes') == before, 'credential rotation changed durable source data')
        operation = str(uuid.uuid4())
        after = self.relay_http('/v1/routes', method='POST', value={
            'source_id': self.state['source']['id'], 'generation': self.state['source']['generation'],
            'expected_revision': before['revision'], 'operation_id': operation,
            'fingerprint': EMPTY_ROUTES, 'routes': []})
        require(after['revision'] == before['revision']+1 and after['operation_id'] == operation
                and after['bindings'] == before['bindings'] and after['fingerprint'] == EMPTY_ROUTES,
                'real external compare-and-swap did not preserve closed bindings')
        self.state.update(external_routes=after, actual_backup={'backup_id': cold['backup_id'], 'snapshot_id': cold['snapshot_id']})
        self.save_state('external-advance')
        self.summary['checks'].update(real_Core_snapshot_result_bound=True, source_route_state_survived_Core_cold_stop=True,
            actual_independent_reader_rotation=True, old_reader_explicitly_401_new_reader_200=True,
            actual_post_backup_external_CAS_revision_advanced=True, every_revoked_binding_stayed_closed=True)

    def preserved(self, meta, files):
        # Record the same observation before any preservation assertion. These
        # private originals survive a failed comparison without another read.
        put(self.secret/'actual-preservation-metadata.json', meta)
        put(self.secret/'actual-preservation-files.json', files)
        old = self.state['cold_metadata']
        require(len(meta['route']) == 1 and meta['route'][0]['revision'] == old['route'][0]['revision'],
                'restored NAS silently adopted unrecognized external revision')
        for key in ['source_id', 'generation', 'fingerprint', 'reserved_capacity_bytes', 'source_identity_fingerprint']:
            require(meta['route'][0][key] == old['route'][0][key], 'restored source reservation changed')
        require(meta['bindings'] == old['bindings'], 'restored immutable route bindings differ')
        previous = {row['id']: row for row in old['messages']}
        current = {row['id']: row for row in meta['messages']}
        require(set(previous) == set(current), 'restored import/dedup inventory changed')
        stable = ['id', 'binding_id', 'source_id', 'generation', 'message_id', 'mailbox_id', 'observation',
                  'expected_sha256', 'sha256', 'phase', 'native_state', 'created_at', 'acknowledged_at', 'completed_at']
        for key in previous:
            require(all(previous[key][field] == current[key][field] for field in stable),
                    'restored completed or unfinished import identity/result changed')
        for field in ['id', 'owner_anchor', 'kind', 'protocol_login', 'storage_ref', 'roundcube_key', 'created_at']:
            require(meta['mailbox'][0][field] == old['mailbox'][0][field], 'restored mailbox ownership or storage changed')
        require(files == self.state['cold_files'], 'restored native message bytes or retained original changed')
        require(meta['poll'][0]['cursor'] == old['poll'][0]['cursor']
                and meta['poll'][0]['route_revision'] >= old['poll'][0]['route_revision'], 'restored pull progress regressed')

    def restored_auth(self):
        self.admit(220); self.healthy(); self.relay_guard()
        require(self.state['completed_phase'] == 'external-advance', 'post-snapshot actual external change required')
        self.cold_lineage(True)
        self.managed()
        current = self.manager.owned_config['modules']['mail']['config']
        original = self.state['owned_managed_config']['modules']['mail']['config']
        require(current == original and self.manager.owned_secrets == self.state['owned_managed_secret'],
                'restored managed Mail configuration or referenced Secret bytes differ')
        deployed = self.runtime_sources()
        expected = {**self.state['source'], 'credentials': {**self.state['credentials'], 'reader': self.state['previous_reader']}}
        require(deployed['Sources'] == [expected], 'restored runtime did not use real saved source inputs')
        self.relay_http('/v1/routes', reader=self.state['previous_reader'], expected=401)
        require(self.relay_http('/v1/routes') == self.state['external_routes'], 'external source did not retain its current state')
        end = time.monotonic()+90
        while True:
            meta = self.metadata()
            if meta['poll'] and meta['poll'][0]['last_error'] == 'source-authentication':
                break
            require(time.monotonic() < end, 'restored production consumer did not record actual invalid source credential')
            time.sleep(2)
        files = self.observe_files(meta); self.preserved(meta, files)
        readiness = self.f.public(self.state['browser_public'], 'mail', '/readyz')
        put(self.secret/'actual-readiness.json', readiness)
        require(readiness['status'] == 503 and readiness['body'].get('enabled') is False
                and readiness['body'].get('can_enable') is False, 'invalid source credentials reported public readiness')
        self.state['restored_auth_metadata'] = meta
        self.save_state('restored-auth')
        self.summary['checks'].update(actual_restored_managed_config_and_Secret_reference_bytes=True,
            actual_old_credential_401_healthy_new_credential_200=True,
            production_pull_records_source_authentication_error=True, no_public_ready_claim=True,
            real_nonempty_routes_progress_dedup_and_unfinished_state_preserved=True,
            actual_native_original_bytes_and_unique_completed_copies_preserved=True)

    def restored_conflict(self):
        self.admit(1000); self.healthy(); self.relay_guard()
        require(self.state['completed_phase'] == 'restored-auth', 'actual invalid-credential restore observation required')
        self.cold_lineage(True)
        self.managed()
        require(self.manager.owned_config['modules']['mail']['config'] == self.state['owned_managed_config']['modules']['mail']['config']
                and self.manager.owned_secrets == self.state['owned_managed_secret'], 'restored source changed before explicit credential repair')
        self.manager.set_values({}, {'mail.ingress_credentials': {'operation': 'set',
            'value': json.dumps({self.state['source']['id']: self.state['credentials']}, separators=(',', ':'))}})
        self.apply('explicit-restored-reader-rotation')
        require(self.runtime_sources()['Sources'] == [{**self.state['source'], 'credentials': self.state['credentials']}],
                'normal Core apply did not deliver the new managed reader')
        end = time.monotonic()+90
        while True:
            meta = self.metadata()
            if any(row['last_error'] == 'source-state-unrecognized' for row in meta['operations']):
                break
            require(time.monotonic() < end, 'production reconciliation did not report actual external revision conflict')
            time.sleep(2)
        files = self.observe_files(meta); self.preserved(meta, files)
        require(self.relay_http('/v1/routes') == self.state['external_routes'], 'restored NAS overwrote the real external revision')
        self.healthy()
        self.state['restored_conflict_metadata'] = meta
        self.save_state('restored-conflict')
        self.summary['checks'].update(explicit_managed_reader_rotation_applied=True,
            production_route_readback_records_unrecognized_external_state=True,
            current_external_revision_and_closed_bindings_unchanged=True,
            restored_snapshot_did_not_overwrite_or_revive_routes=True,
            completed_and_unfinished_message_state_preserved_without_duplicate=True,
            all_formal_dependencies_healthy=True)


def main():
    os.umask(0o077)
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--phase', required=True, choices=['prepare', 'drain', 'external-advance', 'restored-auth', 'restored-conflict', 'relay-stop'])
    for name in ['fixture', 'state', 'output', 'helper', 'config-helper', 'anasd', 'relay']:
        parser.add_argument('--'+name, required=True, type=Path)
    parser.add_argument('--fixture-sha256', required=True)
    parser.add_argument('--expected-vm-id', required=True)
    parser.add_argument('--hard-deadline-utc', required=True)
    parser.add_argument('--relay-ip', default='10.0.2.15')
    parser.add_argument('--cold-state', type=Path)
    args = parser.parse_args()
    started = time.monotonic(); run = None
    try:
        run = Run(args)
        if args.phase == 'relay-stop':
            run.stop_relay()
        else:
            getattr(run, args.phase.replace('-', '_'))()
        run.summary['passed'] = True
    except Exception as error:
        if run is not None:
            run.summary['failure'] = {'type': type(error).__name__, 'reason': str(error) if isinstance(error, GateError) else 'private exception'}
            put(run.secret/'failure.json', {'type': type(error).__name__, 'message': str(error)})
        else:
            print(json.dumps({'schema': 'anas.mail-source-restore/v1', 'test_case': 'MAILMOD-T-100',
                              'passed': False, 'stage': 'owned fixture guard', 'type': type(error).__name__}))
            return 1
    finally:
        if run is not None:
            if run.manager is not None:
                if run.manager.indeterminate:
                    run.indeterminate = True
                    run.summary['configuration_write_indeterminate'] = True
                try: run.manager.close()
                except Exception as error:
                    run.summary['passed'] = False
                    run.summary['configuration_daemon_cleanup_failed'] = True
                    put(run.secret/'daemon-cleanup-failure.json', {'type': type(error).__name__, 'message': str(error)})
            # Retain source configuration, pending mail and the external relay.
            # They are the backup subject; forgetting the reservation is not a
            # valid cleanup. Any stopped/ambiguous lifecycle needs owner review.
            if run.stopped_mail is not None or run.indeterminate:
                run.summary['owner_inspection_required'] = True
            run.summary['elapsed_seconds'] = round(time.monotonic()-started, 3)
            put(args.output/'result.json', run.summary)
            print(json.dumps(run.summary))
    return 0 if run is not None and run.summary['passed'] else 1


if __name__ == '__main__':
    raise SystemExit(main())
