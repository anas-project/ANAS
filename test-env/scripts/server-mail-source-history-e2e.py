#!/usr/bin/env python3
# TEST_CASES: MAILMOD-T-108
"""Isolated T108 draft: real source authentication history, normal admin reads and nonempty schema31 cold restore. Derived owned-fixture/Core primitives retain their original timeouts. This is not the T100 eight-stage scenario and has no execution approval until final inputs are frozen."""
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
import urllib.parse

CORE = '653faa3c42b2de7955249d4f14c96478753d6dfc1bfe89cbc986413fcdbb6ace'
ANASD = '1c0a6ae8487e77ecb11a8de7a1a3e825b890932ef23f65ca3e060f22dc8f8d79'
MAIL = '744c3dc19daf07fbc002db399d8a8c611e76aaf5b95c60cd55fd8fc61b7cfdcc'
HELPER = 'b00863af49e51a818ceea5df2474528de3fed478143d265adcfd8f3536b8d425'
CONFIG_HELPER = '0f3108b1ae74609fbb87e4dd5255c3e5012329d9ef83296939da9ad8bd55d7ed'
RELAY = '18b7cbb3f07ae8b3c6a75ebc65c101f308474df68c812ed9aa33bdb67b5e9289'
COMPOSE = '76b324fc4454eb1e686f3219bfe796111872954952c200b16207995237a4aa52'
OLD_LEASES = {'anas-mail-lab-9d667210397c': '2026-11-14T16:46:31+00:00'}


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



# Isolated draft. These reference products are not a final launch approval.
SCHEMA31 = "b48e9cc4d57d21c98992aade286a01f5ed10eb866e6ca08a7a9a8ace9a207c43"
OBSERVER_SHA256 = "ffc88cf167596bb8751f6f1587798cd4f325f10adb036e4f13ae149935b49138"
FINAL_INPUTS_FROZEN = True
API_FIELDS = ("id source_id generation subject_kind stage category reason source_reason_at first_observed_at last_observed_at last_started_at retry_until observations count_unit recovered_at recovery_stage").split()
TIME_FIELDS = {"source_reason_at", "first_observed_at", "last_observed_at", "last_started_at", "retry_until", "recovered_at"}

def instant(value):
    if value is None:
        return None
    require(isinstance(value, str), "actual timestamp must be a string")
    parsed = dt.datetime.fromisoformat(value.replace("Z", "+00:00"))
    require(parsed.tzinfo is not None, "actual timestamp lacks timezone")
    return parsed.astimezone(dt.timezone.utc).isoformat()

def api_projection(row):
    value = {key: row[key] for key in API_FIELDS}
    value["id"] = str(value["id"])
    for key in TIME_FIELDS:
        value[key] = instant(value[key])
    return value

class Run:
    def __init__(self, args):
        require(FINAL_INPUTS_FROZEN, "T108 draft product/observer inputs are not finally frozen")
        self.a, self.counter, self.manager = args, 0, None
        self.indeterminate, self.stopped_mail = False, None
        self.summary = {'schema': 'anas.mail-source-history/v1', 'test_case': 'MAILMOD-T-108',
                        'phase': args.phase, 'passed': False, 'checks': {}, 'commands': [],
                        'credential_values_or_hashes_emitted': False,
                        'boundary': 'New schema31 actual source fault/recovery history and normal cold restore only. No T100 rerun, forced retention, notification fault, Cloudflare/public delivery or schema32 claim.'}
        require(os.geteuid() == 0 and re.fullmatch(r'anas-mail-lab-[a-f0-9]{12}', args.expected_vm_id),
                'explicit owned Linux guest required')
        require(sha(args.fixture) == args.fixture_sha256, 'owner-selected immutable fixture changed')
        self.cfg = private(args.fixture)
        suffix = args.expected_vm_id.removeprefix('anas-mail-lab-')
        self.scope = canonical('/var/lib/anas-mail-go-test-'+suffix)
        self.inputs = canonical('/opt/anas-mail-formal-'+suffix)
        self.workspace = canonical(self.cfg['workspace'])
        provider = self.cfg['provider']
        require(provider == 'llng', 'formal provider differs')
        source = self.scope/'formal-r1'/provider/'workspace'
        target = self.scope/'formal-r1'/'restore-r108'/'workspace'
        want_workspace = target if (args.phase.startswith('restored-') or args.phase == 'finish') else source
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
        require(args.output.is_relative_to(self.scope/'r108') and not args.output.exists(),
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
        self.offline = args.phase in ['cold-activate', 'relay-stop']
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
        self.relay_root = self.scope/'r108'/'external-relay'
        self.summary.update(core_sha256=CORE, mail_sha256=MAIL, relay_sha256=RELAY,
                            anasd_sha256=ANASD, vm_id=args.expected_vm_id,
                            script_sha256=sha(__file__), hard_deadline_utc=self.deadline.isoformat(),
                            module_binding=self.module_binding,
                            module_view_scope='Explicit local bundle acceptance fixture; not OCI or product restore evidence.')
        if args.phase != 'prepare':
            require(self.state.get('schema') == 'anas.mail-source-history-private/v1'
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
        tag = 'relay-'+str(time.monotonic_ns())
        streams = [(self.secret/(tag+'.stdout')).open('xb'), (self.secret/(tag+'.stderr')).open('xb')]
        for stream in streams:
            os.fchmod(stream.fileno(), 0o600)
        process = subprocess.Popen([str(self.a.relay), str(config_path)], env=self.env,
                                   stdout=streams[0], stderr=streams[1], start_new_session=True)
        self.state['relay_process'] = process_identity(process.pid)
        self.state['relay_config'] = str(config_path)
        put(self.secret/(tag+'-process.json'), self.state['relay_process'])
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
        marker = self.state['marker']; message_id = '<t108-'+marker+'-'+kind+'@nan.hlong.wang>'
        require(kind == 'clean' and kind not in self.state['message_ids'],
                'message phase is single use')
        msg = EmailMessage(policy=SMTP)
        msg['From'] = address; msg['To'] = address; msg['Subject'] = 'ANAS T108 '+kind+' '+marker
        msg['Message-ID'] = message_id
        msg.set_content('Controlled production source '+kind+' '+marker+'\n')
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

    def save_state(self, completed_phase):
        self.state['completed_phase'] = completed_phase
        self.state['observed_at'] = dt.datetime.now(dt.timezone.utc).isoformat()
        put(self.secret/'state.json', self.state)

    def checkpoint(self, label):
        put(self.secret/('checkpoint-'+label+'-'+str(time.monotonic_ns())+'.json'), self.state)

    def cold_lineage(self, activated):
        require(self.a.cold_state is not None and canonical(self.a.cold_state).is_relative_to(self.scope/'r108'),
                'complete owner cold-controller evidence is required')
        cold = private(self.a.cold_state)
        target = self.scope/'formal-r1'/'restore-r108'/'workspace'
        backups = self.scope/'formal-r1'/'r108-cold-backups'
        target_prefix = ('mh8c' if self.cfg['provider'] == 'casdoor' else 'mh8l')+self.a.expected_vm_id[-12:-6]+'_'
        require(cold.get('schema') == 'anas.mail-source-history-cold-state/v1'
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
            require(canonical(cold[field]).is_relative_to(self.scope/'r108'), 'cold evidence path escaped owned case')
        source = private(Path(cold['source_state_path']))
        require(source.get('completed_phase') == 'seal-history' and source.get('vm_id') == self.a.expected_vm_id,
                'cold capture did not use the real sealed stable history phase')
        for field in ['source', 'mailbox', 'message_ids', 'cold_metadata', 'cold_files', 'cold_routes',
                      'owned_managed_config', 'owned_managed_secret', 'module_binding', 'sealed_history']:
            require(source[field] == self.state[field], 'restored source state belongs to a different cold subject')
        created = private(Path(cold['actual_backup_result_path']))
        require(created.get('ok') is True and created.get('mode') == 'snapshot'
                and all(created.get(k) == cold[k] for k in ['backup_id', 'snapshot_id']),
                'cold-controller state does not match the actual Core backup result')
        capture = private(Path(cold['capture_result_path']))
        require(capture.get('schema') == 'anas.mail-source-history-cold/v1' and capture.get('phase') == 'capture-restore'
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
            require(canonical(cold['activation_result_path']).is_relative_to(self.scope/'r108'),
                    'activation evidence escaped owned case')
            activation = private(Path(cold['activation_result_path']))
            require(activation.get('schema') == 'anas.mail-source-history-cold/v1' and activation.get('phase') == 'activate'
                    and activation.get('passed') is True and activation.get('script_sha256') == cold['controller_sha256']
                    and activation.get('source_runner_sha256') == sha(__file__)
                    and activation.get('module_binding') == self.module_binding
                    and all(activation.get('checks', {}).get(key) is True for key in [
                        'offline_saved_set_rechecked_before_activation', 'normal_Core_prefix_binding_lock_plan_render_apply',
                        'exact_restored_Mail_ELF_and_dependencies_healthy', 'external_current_state_unchanged_by_activation',
                        'actual_schema31_history_rows_and_sequence_before_page', 'real_completed_message_preserved']),
                    'real normal Core activation did not finish successfully')
            require(self.state['credentials'] == source['credentials'] == self.state['nas_credentials']
                    and self.state['cold_routes'] == source['cold_routes'],
                    'external source configuration changed across this real cold backup')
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
        self.state = {'schema': 'anas.mail-source-history-private/v1', 'vm_id': self.a.expected_vm_id,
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
        self.send('clean')
        metadata, files = self.await_clean()
        self.state.update(active_routes=routes, active_metadata=metadata, active_files=files,
                          owned_managed_config=copy.deepcopy(self.manager.owned_config),
                          owned_managed_secret=copy.deepcopy(self.manager.owned_secrets))
        self.state['nas_credentials'] = copy.deepcopy(credentials)
        self.state['original_relay_config'] = str(config_path)
        self.history_snapshot('prepared-schema31')
        self.save_state('prepare')
        self.summary['checks'].update(real_normal_config_and_managed_source_Secret=True,
            real_formal_directory_to_production_relay_routes=True, actual_completed_message_and_dedup=True,
            single_clean_message_only_no_GTUBE_or_unfinished_task=True,
            real_nonempty_pull_progress=True, relay_outside_Core_workspace_and_Docker_network=True)

    def await_clean(self):
        end = time.monotonic()+150
        while True:
            meta = self.metadata()
            rows = meta['messages']
            if len(rows) == 1 and rows[0]['phase'] == 'complete' and rows[0]['native_state'] in ['stored', 'processed']:
                require(rows[0]['acknowledged_at'] and rows[0]['completed_at'], 'actual native completion lacks source acknowledgement')
                require(meta['poll'] and meta['poll'][0]['last_success'], 'real pull progress absent')
                files = self.observe_files(meta)
                require(len(files['messages'][self.state['message_ids']['clean']]) == 1
                        and files['unfinished_originals'] == {}, 'actual clean-copy count or pending original differs')
                return meta, files
            require(time.monotonic() < end, 'actual clean source message did not complete')
            time.sleep(2)

    def history_snapshot(self, label):
        source = identifier(self.state['source']['id'])
        query = "BEGIN READ ONLY; SELECT json_build_object('pg_now',clock_timestamp(),"
        query += "'history',COALESCE((SELECT json_agg(row_to_json(q)) FROM (SELECT * FROM mail.ingress_observation ORDER BY id) q),'[]'::json),"
        query += "'sequence',(SELECT row_to_json(q) FROM (SELECT last_value,is_called FROM mail.ingress_observation_id_seq) q),"
        query += "'migrations',(SELECT json_agg(row_to_json(q)) FROM (SELECT version,checksum FROM mail.schema_migration ORDER BY version) q)); ROLLBACK;"
        value = self.f.sql(self.cfg['mail_db'], query)
        put(self.secret/('history-'+label+'-'+str(time.monotonic_ns())+'.json'), value)
        require(isinstance(value, dict) and set(value) == {'pg_now', 'history', 'sequence', 'migrations'}, 'actual history observation shape differs')
        migrations = value['migrations']
        require(len(migrations) == 31 and [x['version'] for x in migrations] == list(range(1,32))
                and migrations[-1]['checksum'] == SCHEMA31, 'actual runtime does not have exact schema31')
        require(isinstance(value['history'], list) and len(value['history']) <= 20, 'actual history exceeded this bounded scenario')
        for row in value['history']:
            require(row['source_id'] == source and row['generation'] == self.state['source']['generation'], 'unrelated history appeared in dedicated source scope')
            require(row['reason'] == 'unknown' and row['source_reason_at'] is None and row['retry_until'] is None,
                    'authentication observations cannot manufacture retention or rate-limit reason')
            require(row['subject_kind'] in ['status', 'poll'] and row['stage'] in ['status','list'],
                    'unexpected delivery/notification history in clean authentication scenario')
        require(isinstance(value['sequence'], dict) and set(value['sequence']) == {'last_value','is_called'}, 'actual history sequence is absent')
        return value

    def bind_admin(self):
        require(self.a.admin_browser is not None and canonical(self.a.admin_browser).is_relative_to(self.scope), 'fresh actual administrator artifact required')
        browser = private(self.a.admin_browser)
        require(browser.get('schema') == 'anas.mail-source-history-admin-private/v1'
                and browser.get('provider') == 'llng' and browser['origins']['mail'] == 'https://mail.nan.hlong.wang:10000',
                'normal Mail-only administrator capture differs')
        cookies = browser.get('cookies')
        require(isinstance(cookies, list) and len(cookies) == 1, 'one normal actual Mail session required')
        c = cookies[0]
        require(c['domain'] == 'mail.nan.hlong.wang' and c['name'] == '__Host-anas-mail-session'
                and c['secure'] is True and c['httpOnly'] is True and c['path'] == '/'
                and isinstance(c['value'], str) and 0 < len(c['value']) < 512
                and not any(x in c['value'] for x in '\r\n;'), 'actual secure administrator cookie invalid')
        self.admin = browser
        who = self.admin_read('/api/me', 'actual-admin-identity')
        view = self.admin_read('/api/mailboxes', 'actual-admin-capability')
        require(who['body']['anchor'] == self.state['mailbox']['owner_anchor']
                and view['body'].get('can_configure') is True
                and view['body'].get('username') == who['body']['username'], 'fresh normal administrator or person binding differs')

    def admin_read(self, path, label):
        parsed = urllib.parse.urlsplit(path)
        require(parsed.scheme == '' and parsed.netloc == '' and parsed.fragment == ''
                and parsed.path in ['/api/me','/api/mailboxes','/api/ingress','/api/ingress/history'], 'unexpected actual administrator endpoint')
        require(parsed.path == '/api/ingress/history' or parsed.query == '', 'unexpected administrator query')
        response = self.f.public(self.admin, 'mail', path)
        put(self.secret/(label+'-'+str(time.monotonic_ns())+'.json'), response)
        require(response['status'] == 200 and isinstance(response['body'], dict), 'actual administrator API did not return its required response')
        text = json.dumps(response['body'])
        secrets = [*self.state['credentials'].values(), *self.state['nas_credentials'].values()]
        for value in self.state.get('retired_readers', []): secrets.append(value)
        require(all(value not in text for value in secrets), 'actual public response exposed a source credential')
        return response

    def status_observation(self, expected):
        result = self.admin_read('/api/ingress', 'actual-status-'+expected)['body']
        require(result.get('public_ready') is False and len(result.get('sources', [])) == 1, 'actual source status falsely reported public readiness or different inventory')
        value = result['sources'][0]
        require(value['id'] == self.state['source']['id'] and value['generation'] == self.state['source']['generation']
                and value['cloud_check'] == expected and value['local_check'] == 'observed'
                and value['history_check'] == 'observed' and value['history_recording_check'] == 'recorded',
                'actual source/history observation differs')
        return value

    def history_api(self, snapshot, label):
        expected = [api_projection(row) for row in reversed(snapshot['history'])]
        collected, before = [], ''
        for page_index in range(21):
            query = {'source_id': self.state['source']['id'], 'generation': self.state['source']['generation'], 'limit':'1'}
            if before: query['before'] = before
            result = self.admin_read('/api/ingress/history?'+urllib.parse.urlencode(query), label+'-page')['body']
            require(set(result) == {'entries','next_before','pre_migration_history_unknown'}
                    and result['pre_migration_history_unknown'] is True and len(result['entries']) <= 1, 'actual bounded history page shape differs')
            for item in result['entries']:
                require(set(item) == set(API_FIELDS), 'history API exposed an unexpected field')
                collected.append(api_projection(item))
            next_before = result['next_before']
            require(next_before == '' or (result['entries'] and next_before == result['entries'][-1]['id']
                    and re.fullmatch(r'[1-9][0-9]{0,18}', next_before)
                    and (not before or int(next_before) < int(before))), 'actual history cursor is not descending')
            if not next_before: break
            before = next_before
        else: raise GateError('actual history pagination exceeded bounded scenario')
        require(collected == expected, 'actual safe history API differs from private persistent rows')
        return collected

    def rotate_reader(self, label, original=False):
        before = self.relay_http('/v1/routes')
        runtime = private(Path(self.state['original_relay_config']))
        old = self.state['credentials']['reader']
        wanted = self.state['nas_credentials']['reader'] if original else os.urandom(32).hex()
        require(wanted != old, 'reader transition must be a distinct real configuration')
        runtime['reader'] = wanted
        config = self.relay_root/('runtime-'+label+'.json')
        put(config, runtime)
        self.stop_relay()
        self.state.setdefault('retired_readers', []).append(old)
        self.state['credentials']['reader'] = wanted
        self.start_relay(config)
        self.relay_http('/v1/routes', reader=old, expected=401)
        require(self.relay_http('/v1/routes') == before, 'reader rotation changed source identity or accepted routes')
        require(self.state['credentials']['control'] == self.state['nas_credentials']['control'], 'source control identity changed')
        self.state['reader_transition_observed_at'] = dt.datetime.now(dt.timezone.utc).isoformat()
        self.checkpoint('reader-'+label)

    def wait_poll(self, failed, timeout):
        end = time.monotonic()+timeout
        while True:
            meta = self.metadata()
            rows = meta['poll']
            require(len(rows) == 1 and rows[0]['generation'] == self.state['source']['generation'], 'current poll source generation differs')
            row = rows[0]
            wanted = row['last_error'] == 'source-authentication' and row['failure_count'] > 0 if failed else row['last_error'] == '' and row['failure_count'] == 0 and row['last_success'] is not None and instant(row['last_success']) >= instant(self.state['reader_transition_observed_at'])
            if wanted and row['lease_token'] is None: return meta
            require(time.monotonic() < end, 'natural production source poll did not reach expected state')
            time.sleep(2)

    def auth_rows(self, snapshot, kind, recovered):
        return [row for row in snapshot['history'] if row['subject_kind'] == kind
                and row['category'] == 'source-authentication' and (row['recovered_at'] is not None) == recovered]

    def seed_history(self):
        self.admit(2550); self.healthy(); self.relay_guard()
        require(self.state['completed_phase'] == 'prepare', 'completed clean production source preparation required')
        self.bind_admin()
        self.rotate_reader('fault-one')
        self.wait_poll(True, 960)
        self.status_observation('authentication-failed')
        first = self.history_snapshot('first-real-fault')
        require(self.auth_rows(first,'poll',False) and self.auth_rows(first,'status',False), 'actual poll and status authentication faults absent')
        self.rotate_reader('restore-one', original=True)
        self.status_observation('observed'); self.wait_poll(False, 960)
        closed = self.history_snapshot('first-real-recovery')
        require(self.auth_rows(closed,'poll',True) and self.auth_rows(closed,'status',True)
                and all(row['recovered_at'] is not None for row in closed['history']), 'later real operations did not preserve and close first faults')
        self.state['first_recovered_history'] = closed
        self.rotate_reader('fault-two')
        self.status_observation('authentication-failed')
        opened = self.history_snapshot('second-real-fault')
        pending = self.auth_rows(opened,'status',False)
        require(len(pending) == 1 and pending[0]['id'] not in [x['id'] for x in closed['history']], 'second actual status fault did not create a new unresolved episode')
        self.state['unresolved_history_id'] = pending[0]['id']
        # History is still changing during an actual outage; the UI binds its own real response.
        self.save_state('seed-history')
        self.summary['checks'].update(real_reader_failure_recovery_recorded=True, real_closed_and_open_episodes_coexist=True,
            fault_reader_still_revoked_for_normal_UI=True, same_source_generation_and_routes=True)

    def ui_result(self, phase):
        require(self.a.ui_result is not None and canonical(self.a.ui_result).is_relative_to(self.scope), 'sealed actual DOM observation result required')
        value = private(self.a.ui_result)
        require(value.get('schema') == 'anas.mail-source-history-actual-observe/v1' and value.get('test_case') == 'MAILMOD-T-108'
                and value.get('passed') is True and value.get('phase') == phase
                and value.get('script_sha256') == OBSERVER_SHA256
                and value.get('source_id') == self.state['source']['id'] and value.get('generation') == self.state['source']['generation']
                and str(self.state['unresolved_history_id']) in value.get('history_ids', [])
                and value.get('same_response_DOM_equal') is True and value.get('only_expected_read_requests') is True,
                'actual normal history UI evidence is absent or mismatched')
        return value

    def seal_history(self):
        self.admit(1200); self.healthy(); self.relay_guard()
        require(self.state['completed_phase'] == 'seed-history', 'real fault preparation required')
        self.ui_result('fault'); self.bind_admin()
        self.rotate_reader('restore-two', original=True)
        meta = self.wait_poll(False, 960)
        require(self.state['credentials'] == self.state['nas_credentials'], 'original source reader not restored')
        require(private(Path(self.state['relay_config'])) == private(Path(self.state['original_relay_config'])), 'source runtime configuration not exactly restored')
        first = self.history_snapshot('prebackup-first')
        self.history_api(first, 'actual-prebackup-history')
        second = self.history_snapshot('prebackup-second')
        require(first['history'] == second['history'] and first['sequence'] == second['sequence'], 'history changed during pure local/API reads')
        pending = self.auth_rows(second,'status',False)
        require(len(pending) == 1 and pending[0]['id'] == self.state['unresolved_history_id']
                and any(row['recovered_at'] is not None for row in second['history'])
                and all(row['recovered_at'] is not None or row['id'] == pending[0]['id'] for row in second['history']),
                'exact closed/unresolved history baseline not stable')
        require(all(row['phase'] == 'complete' for row in meta['messages']), 'active task would invalidate stable snapshot baseline')
        files = self.observe_files(meta)
        self.state.update(sealed_history=second,cold_metadata=meta,cold_files=files,cold_routes=self.relay_http('/v1/routes'))
        self.save_state('seal-history')
        self.summary['checks'].update(poll_recovered_only_after_natural_deadline=True, status_episode_unrecovered_without_later_status_call=True,
            exact_history_and_sequence_stable=True, source_config_and_reader_exactly_restored=True, no_SQL_or_clock_or_deadline_mutation=True)

    def assert_restored_history(self, snapshot):
        old = self.state['sealed_history']
        require(snapshot['history'] == old['history'] and snapshot['sequence'] == old['sequence']
                and snapshot['migrations'] == old['migrations'], 'actual restored history rows or sequence differ from sealed recovery set')
        meta = self.metadata(); prior = self.state['cold_metadata']
        require(meta['bindings'] == prior['bindings'] and len(meta['messages']) == 1, 'restored source/import identity differs')
        for field in ['id','binding_id','source_id','generation','message_id','mailbox_id','observation','expected_sha256','sha256','phase','native_state','created_at','acknowledged_at','completed_at']:
            require(meta['messages'][0][field] == prior['messages'][0][field], 'restored completed native result changed')
        require(meta['poll'][0]['cursor'] == prior['poll'][0]['cursor']
                and meta['poll'][0]['generation'] == prior['poll'][0]['generation'], 'restored source generation or real cursor differs')
        require(self.observe_files(meta) == self.state['cold_files'], 'restored native message bytes or multiplicity differs')
        require(self.relay_http('/v1/routes') == self.state['cold_routes'], 'normal cold restore changed independent source route state')

    def restored_history(self):
        self.admit(360); self.healthy(); self.relay_guard(); self.cold_lineage(True)
        require(self.state['completed_phase'] == 'seal-history', 'sealed original history required')
        before = self.history_snapshot('restored-before-status-page')
        self.assert_restored_history(before)
        self.bind_admin()
        self.history_api(before, 'actual-restored-history-before-status')
        after = self.history_snapshot('restored-after-DB-only-API')
        self.assert_restored_history(after)
        self.save_state('restored-history')
        self.summary['checks'].update(actual_nonempty_schema31_cold_restore=True, exact_history_rows_and_sequence_before_page=True,
            actual_admin_history_API_did_not_recover_source_status=True, source_generation_and_one_native_copy_preserved=True)

    def finish(self):
        self.admit(480); self.healthy(); self.relay_guard(); self.cold_lineage(True)
        require(self.state['completed_phase'] == 'restored-history', 'actual restored DB-only comparison required')
        self.ui_result('recovered'); self.bind_admin()
        after = self.history_snapshot('after-intentional-status-recovery')
        before = self.state['sealed_history']
        require(after['sequence'] == before['sequence'] and after['migrations'] == before['migrations']
                and len(after['history']) == len(before['history']), 'actual recovery fabricated or removed history')
        changed = []
        for old,new in zip(before['history'],after['history']):
            if old == new: continue
            require(old['id'] == self.state['unresolved_history_id'] and old['recovered_at'] is None
                    and new['recovered_at'] is not None and new['recovery_stage'] == old['stage'] == 'status'
                    and instant(new['recovered_at']) >= instant(old['last_observed_at']), 'later status changed unrelated or unobserved history')
            require({k:v for k,v in old.items() if k not in ['recovered_at','recovery_stage']}
                    == {k:v for k,v in new.items() if k not in ['recovered_at','recovery_stage']}, 'recovery changed original fault facts')
            changed.append(old['id'])
        require(changed == [self.state['unresolved_history_id']], 'matching postrestore recovery was not actually observed')
        self.history_api(after, 'actual-final-history')
        require(self.relay_http('/v1/routes') == self.state['cold_routes'], 'source external state changed before finish')
        self.state['final_history'] = after
        self.summary['checks'].update(later_real_status_recovers_only_matching_episode=True, old_history_facts_and_sequence_preserved=True)
        _, raw = self.command('normal-restored-Core-stop', [self.cfg['core'],'stop','-w',self.workspace,'--json'], timeout=300, lifecycle=True)
        require(json.loads(raw).get('ok') is True, 'normal restored Core stop failed')
        self.offline_guard(); self.stop_relay()
        self.save_state('finish')
        self.summary['checks'].update(normal_Core_and_exact_relay_stopped=True, no_unrelated_service_or_scope_changed=True)


def main():
    os.umask(0o077)
    parser = argparse.ArgumentParser(description='Isolated T108 actual source history and normal schema31 cold restore; candidate only until root freezes all inputs.')
    parser.add_argument('--phase', required=True, choices=['prepare','seed-history','seal-history','restored-history','finish','relay-stop'])
    for name in ['fixture','state','output','helper','config-helper','anasd','relay']:
        parser.add_argument('--'+name, required=True, type=Path)
    for name in ['fixture-sha256','expected-vm-id','hard-deadline-utc']: parser.add_argument('--'+name, required=True)
    parser.add_argument('--relay-ip', default='10.0.2.15')
    for name in ['cold-state','admin-browser','ui-result']: parser.add_argument('--'+name, type=Path)
    args=parser.parse_args(); started=time.monotonic(); run=None
    try:
        require(re.fullmatch(r'[a-f0-9]{64}', OBSERVER_SHA256), 'T108 draft inputs not frozen; no execution permitted')
        run=Run(args)
        if args.phase == 'relay-stop':
            run.stop_relay()
        else:
            getattr(run,args.phase.replace('-','_'))()
        run.summary['passed']=True
    except Exception as error:
        if run is not None:
            run.summary['failure']={'type':type(error).__name__,'reason':str(error) if isinstance(error,GateError) else 'private exception'}
            put(run.secret/'failure.json', {'type':type(error).__name__,'message':str(error)})
        else:
            print(json.dumps({'schema':'anas.mail-source-history/v1','test_case':'MAILMOD-T-108','passed':False,'stage':'owned fixture guard','type':type(error).__name__}))
            return 1
    finally:
        if run is not None:
            if run.manager is not None:
                if run.manager.indeterminate:
                    run.indeterminate=True;run.summary['configuration_write_indeterminate']=True
                try:run.manager.close()
                except Exception as error:
                    run.summary['passed']=False;run.summary['configuration_daemon_cleanup_failed']=True
                    put(run.secret/'daemon-cleanup-failure.json',{'type':type(error).__name__,'message':str(error)})
            if run.stopped_mail is not None or run.indeterminate:
                run.summary['owner_inspection_required']=True
            if not run.summary['passed'] and run.state.get('credentials') != run.state.get('nas_credentials'):
                run.summary['owner_inspection_required']=True;run.summary['reader_restoration_unconfirmed']=True
            run.summary['elapsed_seconds']=round(time.monotonic()-started,3)
            put(args.output/'result.json',run.summary);print(json.dumps(run.summary))
    return 0 if run is not None and run.summary['passed'] else 1

if __name__=='__main__':
    raise SystemExit(main())
