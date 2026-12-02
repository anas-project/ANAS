#!/usr/bin/env python3
# TEST_CASES: MAILMOD-T-105
"""One actual managed-SMTP delivery with complete MIME and same-incarnation logs.

Imports frozen T098 primitives without changing the parent, product, TLS checks,
original refresh assertions or cleanup. This is an independent narrow observation;
no 451, domain-override matrix or public/provider delivery is performed.
"""
import argparse
import base64
import calendar
import contextlib
import copy
import datetime as dt
import email
import email.policy
import hashlib
import importlib.util
import json
import os
from pathlib import Path
import re
import stat
import time

OUTBOUND_HELPER = '18c68392a7e6a06165e6dd85963d65e575fe4524289db95a08b05edc73e5508b'
PEER_SHA256 = '601744528f989238055b882fea989c180097fba503a93e3cc51317ad16976f6f'
OBSERVATION_BUDGET_SECONDS = 360
MINIMUM_ADMISSION_SECONDS = 5010
MAX_LOG_BYTES = 16 * 1024 * 1024
MAX_MIME_BYTES = 131072


class ObservationError(RuntimeError):
    pass


def ensure(value, message):
    if not value:
        raise ObservationError(message)


def stamp_ns(value):
    ensure(isinstance(value, str), 'timestamp type differs')
    match = re.fullmatch(r'(\d{4}-\d\d-\d\dT\d\d:\d\d:\d\d)(?:\.(\d{1,9}))?(?:Z|\+00:00)', value)
    ensure(match is not None, 'timestamp is not explicit UTC')
    seconds = calendar.timegm(time.strptime(match[1], '%Y-%m-%dT%H:%M:%S'))
    return seconds * 1_000_000_000 + int((match[2] or '').ljust(9, '0'))


def write_bytes(path, raw):
    with Path(path).open('xb') as stream:
        os.fchmod(stream.fileno(), 0o600)
        stream.write(raw)
        stream.flush()
        os.fsync(stream.fileno())


def read_regular(path, limit=MAX_LOG_BYTES):
    path = Path(path)
    ensure(path.is_absolute() and path.resolve() == path and not any(x.is_symlink() for x in [path, *path.parents]),
           'observation file is not canonical')
    fd = os.open(path, os.O_RDONLY | os.O_NOFOLLOW | os.O_CLOEXEC | os.O_NONBLOCK)
    with os.fdopen(fd, 'rb') as stream:
        before = os.fstat(stream.fileno())
        ensure(stat.S_ISREG(before.st_mode) and before.st_nlink == 1 and before.st_size <= limit,
               'observation file missing, unsupported or beyond cap')
        raw = stream.read(limit + 1)
        after = os.fstat(stream.fileno())
    ensure(len(raw) <= limit and before.st_size <= after.st_size
           and (before.st_dev, before.st_ino, before.st_mode, before.st_nlink) ==
               (after.st_dev, after.st_ino, after.st_mode, after.st_nlink),
           'observation file changed identity, truncated or exceeded cap')
    return raw, {'device': before.st_dev, 'inode': before.st_ino, 'mode': stat.S_IMODE(before.st_mode),
                 'uid': before.st_uid, 'gid': before.st_gid, 'read_bytes': len(raw)}


def continued_file(path, original, retain=None):
    raw, meta = read_regular(path)
    if retain is not None:
        retain(raw, meta)
    ensure(all(meta[k] == original['meta'][k] for k in ['device', 'inode', 'mode', 'uid', 'gid'])
           and raw.startswith(original['raw']), 'observed log rotated, truncated or rewrote its preimage')
    return raw, meta


def native_startup_checks(original, current, previous, running, start_utc):
    before, after = original['meta'], current['meta']
    return {
        'new_DMS_container': previous['Id'] != running['Id'],
        'same_pinned_image_and_name': previous['Image'] == running['Image'] and previous['Name'] == running['Name'],
        'same_exact_native_log_bind': previous['native_log_bind'] == running['native_log_bind'],
        'created_after_preimage_and_started_after_created':
            stamp_ns(running['StartedAt']) >= stamp_ns(running['Created']) >= stamp_ns(start_utc),
        'same_device_inode_uid_gid': all(after[k] == before[k] for k in ['device', 'inode', 'uid', 'gid']),
        'entire_pre_apply_prefix_retained': current['raw'].startswith(original['raw']),
        'same_mode_or_only_0644_to_0640': before['mode'] == after['mode'] or
                                           (before['mode'], after['mode']) == (0o644, 0o640),
    }


def docker_streams(raw, since, until):
    ensure(not raw or raw.endswith(b'\n'), 'Docker log ends in a partial record')
    streams = {'stdout': bytearray(), 'stderr': bytearray()}
    for line in raw.splitlines():
        row = json.loads(line)
        ensure(isinstance(row, dict) and row.get('stream') in streams and isinstance(row.get('log'), str),
               'Docker log record shape unsupported')
        stamp = stamp_ns(row.get('time'))
        if since <= stamp <= until:
            streams[row['stream']].extend(row['log'].encode())
    return {name: bytes(value) for name, value in streams.items()}


def native_witness(raw, marker, recipient):
    ensure(re.fullmatch(r'[a-f0-9]{24}', marker) is not None, 'invalid private message marker')
    mid = ('<t098-' + marker + '@nan.hlong.wang>').encode()
    qids = set()
    for line in raw.splitlines():
        if b'postfix' not in line or b'cleanup' not in line:
            continue
        match = re.search(rb'\b([A-Za-z0-9]{5,64}):\s+message-id=' + re.escape(mid) + rb'(?:\s|$)', line)
        if match:
            qids.add(match[1])
    ensure(len(qids) <= 1, 'multiple native queue identities for the single message')
    if not qids:
        return False
    queue_id = next(iter(qids))
    exact_to = rb'\b' + re.escape(queue_id) + rb':\s+to=<' + re.escape(recipient.encode()) + rb'>,'
    sent = [line for line in raw.splitlines() if b'postfix' in line and re.search(exact_to, line)
            and b'status=sent ' in line and b'250 2.0.0 controlled peer persisted' in line]
    ensure(len(sent) <= 1, 'more than one native sent witness for the single message')
    return len(sent) == 1


def secret_patterns(password, username):
    ensure(isinstance(password, str) and len(password) >= 32 and isinstance(username, str) and username,
           'actual managed SMTP secret unavailable for observation')
    return {'literal': password.encode(), 'LOGIN_password_base64': base64.b64encode(password.encode()),
            'PLAIN_empty_authzid_base64': base64.b64encode(('\0' + username + '\0' + password).encode()),
            'PLAIN_same_authzid_base64': base64.b64encode((username + '\0' + username + '\0' + password).encode())}


def complete_log_options(driver, options):
    ensure(driver == 'json-file' and isinstance(options, dict), 'unsupported effective Docker logging policy')
    ensure(set(options) <= {'mode', 'max-size', 'max-file'}
           and all(isinstance(k, str) and isinstance(v, str) for k, v in options.items()),
           'unknown or invalid Docker log options prevent complete observation')
    ensure(options.get('mode', 'blocking') == 'blocking'
           and options.get('max-size', '-1') == '-1'
           and options.get('max-file', '1') == '1',
           'Docker logging may drop or rotate records')
    return {'driver': 'json-file', 'mode': 'blocking', 'max_size': 'unlimited', 'rotation': 'disabled'}


def daemon_logging_arguments(argv):
    ensure(isinstance(argv, list) and len(argv) > 1 and all(isinstance(x, str) and x for x in argv),
           'actual dockerd argv unavailable')
    values = {'host': [], 'data-root': [], 'config-file': [], 'log-driver': [], 'log-opt': []}
    i = 1
    while i < len(argv):
        arg = argv[i]
        key = None; value = None
        if arg == '-H':
            key = 'host'
        elif arg.startswith('-H') and not arg.startswith('--'):
            key, value = 'host', arg[2:]
        elif arg.startswith('--'):
            word = arg[2:]
            name = word.split('=', 1)[0]
            if name in values:
                key = name
                if '=' in word:
                    value = word.split('=', 1)[1]
            elif name.startswith('log-') and name not in ['log-level', 'log-format']:
                raise ObservationError('unknown dockerd logging argument')
        if key is not None:
            if value is None:
                i += 1
                ensure(i < len(argv) and not argv[i].startswith('-'), 'missing dockerd logging or ownership argument')
                value = argv[i]
            ensure(bool(value), 'empty dockerd logging or ownership argument')
            values[key].append(value)
        i += 1
    ensure(len(values['host']) == 1 and len(values['data-root']) == 1
           and len(values['config-file']) <= 1 and len(values['log-driver']) <= 1,
           'duplicate or ambiguous dockerd ownership or logging argument')
    options = {}
    for item in values['log-opt']:
        ensure('=' in item, 'dockerd log option has no explicit value')
        key, value = item.split('=', 1)
        ensure(key and value and key not in options, 'duplicate or empty dockerd log option')
        options[key] = value
    return values, options


def observe_owned_daemon(pid, expected_ticks, fixture):
    ensure(type(pid) is int and pid > 1 and re.fullmatch(r'[1-9][0-9]*', expected_ticks) is not None,
           'exact owned dockerd PID and start ticks required')
    proc = Path('/proc') / str(pid)
    def identity():
        ticks = (proc / 'stat').read_text().rsplit(')', 1)[1].split()[19]
        exe = os.readlink(proc / 'exe'); info = (proc / 'exe').stat()
        ensure(ticks == expected_ticks and Path(exe).name == 'dockerd' and not exe.endswith(' (deleted)')
               and proc.stat().st_uid == 0, 'owned dockerd process identity differs')
        return {'pid': pid, 'start_ticks': ticks, 'executable': exe,
                'executable_device': info.st_dev, 'executable_inode': info.st_ino}
    before = identity()
    cmdline = (proc / 'cmdline').read_bytes()
    ensure(0 < len(cmdline) <= 65536 and cmdline.endswith(b'\0'), 'owned dockerd command line unavailable')
    argv = [part.decode() for part in cmdline[:-1].split(b'\0')]
    values, flags = daemon_logging_arguments(argv)
    ensure(values['host'] == [fixture['docker_host']] and values['data-root'] == [fixture['docker_root']],
           'dockerd does not own the exact fixture socket and data root')
    config_path = Path(values['config-file'][0] if values['config-file'] else '/etc/docker/daemon.json')
    ensure(config_path.is_absolute() and config_path.resolve() == config_path
           and not any(x.is_symlink() for x in [config_path, *config_path.parents]),
           'loaded dockerd configuration path is ambiguous')
    exists = config_path.exists()
    if exists:
        info = config_path.stat()
        raw, meta = read_regular(config_path, 65536)
        fields = ['dev', 'ino', 'mode', 'uid', 'gid', 'size', 'mtime_ns', 'ctime_ns']
        config_meta = {key: getattr(info, 'st_' + key) for key in fields}
        ensure(config_meta == {key: getattr(config_path.stat(), 'st_' + key) for key in fields},
               'dockerd configuration changed while reading')
        def unique_object(pairs):
            ensure(len(pairs) == len(dict(pairs)), 'duplicate dockerd configuration key')
            return dict(pairs)
        config = json.loads(raw, object_pairs_hook=unique_object)
        ensure(isinstance(config, dict), 'dockerd configuration shape invalid')
    else:
        raw = None; config = {}; config_meta = None
    ensure(not (values['log-driver'] and 'log-driver' in config)
           and not (flags and 'log-opts' in config), 'conflicting file and flag Docker logging policy')
    driver = values['log-driver'][0] if values['log-driver'] else config.get('log-driver', 'json-file')
    options = flags if flags else config.get('log-opts', {})
    policy = complete_log_options(driver, options)
    ensure(identity() == before and (proc / 'cmdline').read_bytes() == cmdline
           and config_path.exists() == exists, 'owned dockerd changed during policy observation')
    return {'identity': before, 'cmdline': cmdline, 'config_path': str(config_path), 'config_exists': exists,
            'config_bytes': raw, 'config_meta': config_meta, 'policy': policy,
            'logging_flags': {'driver': values['log-driver'], 'options': flags},
            'configuration_logging': {key: config[key] for key in ['log-driver', 'log-opts'] if key in config}}


READ_MIME = r'''
import json,os,re,stat,sys
from pathlib import Path
j=json.load(sys.stdin);root=Path(j['root'])
assert re.fullmatch(r'/run/anas-t098-[a-f0-9]{24}',str(root))
p=root/'accepted-1.eml';assert root.is_dir() and not root.is_symlink()
fd=os.open(p,os.O_RDONLY|os.O_NOFOLLOW|os.O_CLOEXEC|os.O_NONBLOCK)
with os.fdopen(fd,'rb') as stream:
 before=os.fstat(stream.fileno())
 assert stat.S_ISREG(before.st_mode) and before.st_nlink==1 and stat.S_IMODE(before.st_mode)==0o600
 assert 0<before.st_size<131072
 raw=stream.read(131073);after=os.fstat(stream.fileno())
 assert (before.st_dev,before.st_ino,before.st_size,before.st_mtime_ns,before.st_ctime_ns)==(after.st_dev,after.st_ino,after.st_size,after.st_mtime_ns,after.st_ctime_ns)
 assert len(raw)==before.st_size
sys.stdout.buffer.write(raw)
'''


def build_runner(base):
    class Observation(base.Run):
        def __init__(self, args):
            super().__init__(args)
            self.observer_spent = 0.0
            self.observation_complete = False
            self.surfaces = {}
            self.runtime = {}
            self.native_preimage = None
            self.native_runtime_preimage = None
            self.daemon_policy = None
            self.summary.update(schema='anas.mail-smtp-secret-observation/v1', test_case='MAILMOD-T-105',
                requirements=['MAILMOD-R-046'], observation_extra_budget_seconds=OBSERVATION_BUDGET_SECONDS,
                minimum_admission_seconds=MINIMUM_ADMISSION_SECONDS, managed_secret_profiles_observed=1,
                boundary='One protected managed SMTP password, verified STARTTLS/AUTH delivery, receiver-captured complete MIME and exact Go/DMS/daemon/peer log windows. No external provider, 451, domain matrix, other Secret category or general host-log audit.',
                inherited_primitive_phase_labels='MAILMOD-T-098 labels identify unchanged helper primitives, not another T098 case execution')

        @contextlib.contextmanager
        def observation(self, label):
            self.admit(OBSERVATION_BUDGET_SECONDS)
            began = time.monotonic()
            try:
                yield
            finally:
                elapsed = time.monotonic() - began
                self.observer_spent += elapsed
                self.summary['checks'].setdefault('observation_segments', []).append(
                    {'phase': label, 'elapsed_seconds': round(elapsed, 3)})
                ensure(self.observer_spent <= OBSERVATION_BUDGET_SECONDS, 'additional observation budget exceeded')

        def check_daemon_logging(self, initial=False):
            with self.observation('owned-dockerd-log-policy-' + ('before' if initial else 'after')):
                observed = observe_owned_daemon(self.a.docker_daemon_pid,
                                                self.a.docker_daemon_start_ticks, self.f.config)
                phase = 'before' if initial else 'after'
                if initial:
                    self.daemon_policy = observed
                    self.policy_observed_at = dt.datetime.now(dt.timezone.utc).isoformat()
                else:
                    ensure(observed == self.daemon_policy,
                           'owned dockerd identity arguments or configuration changed during observation')
                write_bytes(self.secret / ('owned-dockerd-commandline-' + phase + '.bin'), observed['cmdline'])
                if observed['config_exists']:
                    write_bytes(self.secret / ('owned-dockerd-configuration-' + phase + '.bin'), observed['config_bytes'])
                base.put(self.secret / ('owned-dockerd-log-policy-' + phase + '.json'), {
                    key: value for key, value in observed.items() if key not in ['cmdline', 'config_bytes']})
                self.summary['checks']['owned_daemon_logging_policy_' + phase] = {
                    'exact_fixture_socket_and_data_root': True, 'same_PID_start_ticks_executable': True,
                    'explicit_file_or_default_absence_observed': True,
                    'blocking_no_rotation_no_unknown_logging_options': True,
                    'private_original_argv_config_bytes_retained': True,
                    'before_after_identity_argv_config_bytes_equal': not initial}

        def native_log_path(self, row):
            mounts = [m for m in row['Mounts'] if m['Destination'] == '/var/log/mail']
            wanted = self.f.workspace / 'data/mail/maillogs'
            ensure(len(mounts) == 1 and mounts[0]['Type'] == 'bind' and mounts[0]['RW']
                   and Path(mounts[0]['Source']) == wanted, 'native mail log is not the exact owned bind mount')
            return base.canonical(wanted / 'mail.log')

        def read_log_observation(self, label, path, original=None):
            ensure(re.fullmatch(r'[a-z0-9-]+', label) is not None, 'invalid private observation label')
            retained = False
            def retain(raw, meta):
                nonlocal retained
                write_bytes(self.secret / (label + '.bin'), raw)
                base.put(self.secret / (label + '-metadata.json'), dict(meta, pathname=str(path),
                         observed_at=dt.datetime.now(dt.timezone.utc).isoformat()))
                retained = True
            try:
                if original is None:
                    raw, meta = read_regular(path)
                    retain(raw, meta)
                else:
                    raw, meta = continued_file(path, original, retain=retain)
            except BaseException as error:
                base.put(self.secret / (label + '-read-result.json'), {'passed': False,
                         'complete_raw_and_metadata_retained': retained,
                         'strict_continuity_requested': original is not None,
                         'error_class': type(error).__name__})
                raise
            base.put(self.secret / (label + '-read-result.json'), {'passed': True,
                     'complete_raw_and_metadata_retained': retained,
                     'strict_continuity_requested': original is not None})
            return raw, meta

        def prepare_native_window(self):
            with self.observation('native-log-preimage-before-apply'):
                row = self.dms()
                self.native_path = self.native_log_path(row)
                self.native_previous_container = {key: row[key] for key in ['Id', 'Image', 'Name', 'Created', 'RestartCount']}
                self.native_previous_container['StartedAt'] = row['State']['StartedAt']
                self.native_previous_container['native_log_bind'] = {
                    key: next(m for m in row['Mounts'] if m['Destination'] == '/var/log/mail')[key]
                    for key in ['Type', 'Source', 'Destination', 'RW']}
                base.put(self.secret / 'native-log-preimage-container.json', self.native_previous_container)
                raw, meta = self.read_log_observation('native-log-preimage', self.native_path)
                self.native_preimage = {'raw': raw, 'meta': meta}
                self.native_window_start = dt.datetime.now(dt.timezone.utc).isoformat()
                base.put(self.secret / 'native-log-window-origin.json', {
                    'observation_start_utc': self.native_window_start, 'pathname': str(self.native_path),
                    'original_preimage_bytes': len(raw), 'metadata': meta})

        def exact_container(self, suffix):
            row = self.f.inspect(suffix)
            ensure(row['Image'] == self.required_images[suffix] and row['State']['Running']
                   and not row['State'].get('Paused'), 'observed container identity or state differs')
            ident = {key: row[key] for key in ['Id', 'Image', 'Name', 'Created', 'RestartCount', 'LogPath']}
            ident['StartedAt'] = row['State']['StartedAt']
            ident['log_config'] = row['HostConfig']['LogConfig']
            ensure(row['Config'].get('Tty') is False, 'merged TTY streams prevent complete log observation')
            ensure(self.daemon_policy is not None, 'owned daemon logging policy has not been observed')
            complete_log_options(ident['log_config'].get('Type'), ident['log_config'].get('Config'))
            ensure(stamp_ns(ident['Created']) >= stamp_ns(self.policy_observed_at),
                   'observed runtime container predates the actual daemon policy check')
            expected = Path(self.f.config['docker_root']) / 'containers' / row['Id'] / (row['Id'] + '-json.log')
            ensure(Path(row['LogPath']) == expected, 'Docker log path outside the exact owned container')
            base.canonical(expected)
            ensure(not list(expected.parent.glob(expected.name + '.*')), 'Docker log rotation makes coverage incomplete')
            stamp_ns(ident['Created']); stamp_ns(ident['StartedAt'])
            if suffix == 'mail_dms':
                ensure(self.native_log_path(row) == self.native_path, 'native log mount changed')
                ident['native_log_bind'] = {
                    key: next(m for m in row['Mounts'] if m['Destination'] == '/var/log/mail')[key]
                    for key in ['Type', 'Source', 'Destination', 'RW']}
            return ident

        def begin_runtime_window(self):
            with self.observation('runtime-container-identities-before-send'):
                for suffix in ['mail', 'mail_dms']:
                    ident = self.exact_container(suffix)
                    raw, meta = self.read_log_observation(suffix.replace('_', '-') + '-log-before-send', ident['LogPath'])
                    self.runtime[suffix] = {'identity': ident, 'raw': raw, 'meta': meta}
                base.put(self.secret / 'runtime-log-identities-before-send.json',
                         {name: row['identity'] for name, row in self.runtime.items()})
                raw, meta = self.read_log_observation('native-log-after-startup', self.native_path)
                current = {'raw': raw, 'meta': meta}
                checks = native_startup_checks(self.native_preimage, current, self.native_previous_container,
                                               self.runtime['mail_dms']['identity'], self.native_window_start)
                base.put(self.secret / 'native-log-startup-continuity.json', {
                    'checks': checks, 'before_mode': self.native_preimage['meta']['mode'], 'after_mode': meta['mode'],
                    'original_pre_apply_bytes': len(self.native_preimage['raw']), 'after_startup_bytes': len(raw)})
                ensure(all(checks.values()), 'native log startup continuity or precise permission boundary differs')
                self.native_runtime_preimage = current
                self.summary['checks']['native_log_startup_boundary'] = dict(checks,
                    original_pre_apply_window_preserved=True,
                    permission_tightening_observed=self.native_preimage['meta']['mode'] != meta['mode'],
                    subsequent_runtime_continuity_is_strict=True)

        def observe_mime(self, marker, peer, accepted):
            with self.observation('complete-received-MIME'):
                ensure(accepted.get('raw_file') == 'accepted-1.eml' and
                       type(accepted.get('raw_bytes')) is int and 0 < accepted['raw_bytes'] < MAX_MIME_BYTES,
                       'receiver MIME evidence binding missing')
                code, raw = self.command('complete-actual-peer-MIME', [self.f.docker, 'exec', '-i',
                    self.peer['container']['Id'], 'python3', '-c', READ_MIME],
                    json.dumps({'root': self.peer['root']}).encode(), timeout=30)
                ensure(code == 0 and len(raw) == accepted['raw_bytes']
                       and hashlib.sha256(raw).hexdigest() == accepted['raw_sha256'],
                       'independently read MIME differs from the actual DATA event')
                msg = email.message_from_bytes(raw, policy=email.policy.default)
                expected = {'From': peer['sender'], 'To': peer['recipient'], 'Subject': 'ANAS T098 ' + marker,
                            'Message-ID': '<t098-' + marker + '@nan.hlong.wang>'}
                ensure(all(msg.get_all(k) == [v] for k, v in expected.items())
                       and msg.get_body(preferencelist=('plain',)).get_content().strip() == 'Controlled outbound ' + marker,
                       'complete received MIME headers or body differ')
                write_bytes(self.secret / 'complete-received-message.eml', raw)
                base.put(self.secret / 'complete-received-message-binding.json', accepted)
                self.surfaces['complete_received_MIME'] = raw
                self.summary['checks']['complete_received_MIME'] = {'receiver_DATA_buffer_saved_before_250': True,
                    'private_regular_0600': True, 'independent_bytes_length_and_event_hash_equal': True,
                    'bytes': len(raw), 'body_and_envelope_exact': True}

        def collect_runtime_logs(self, marker, recipient):
            with self.observation('native-mail-log-delivery-witness'):
                deadline = time.monotonic() + 30
                ensure(self.native_runtime_preimage is not None, 'native startup continuity was not verified')
                previous = self.native_runtime_preimage
                read_number = 0
                while True:
                    read_number += 1
                    raw, meta = self.read_log_observation('native-log-delivery-' + f'{read_number:03d}',
                                                          self.native_path, previous)
                    previous = {'raw': raw, 'meta': meta}
                    appended = raw[len(self.native_preimage['raw']):]
                    if native_witness(appended, marker, recipient):
                        break
                    ensure(time.monotonic() < deadline, 'same-message native Message-ID queue sent witness unavailable')
                    time.sleep(.2)
                write_bytes(self.secret / 'actual-native-mail-window.log', appended)
                base.put(self.secret / 'actual-native-mail-window-metadata.json', {
                    'before': self.native_preimage['meta'], 'after_startup': self.native_runtime_preimage['meta'],
                    'after': meta, 'start_utc': self.native_window_start,
                    'end_utc': dt.datetime.now(dt.timezone.utc).isoformat(), 'bytes': len(appended),
                    'preimage_unchanged': True, 'same_message_queue_sent_witness': True})
                self.surfaces['DMS_native_mail_log'] = appended
            with self.observation('Go-DMS-exact-container-log-windows'):
                cutoff = dt.datetime.now(dt.timezone.utc).isoformat()
                for suffix, before in self.runtime.items():
                    ident = before['identity']
                    path = Path(ident['LogPath'])
                    ensure(not list(path.parent.glob(path.name + '.*')), 'Docker log rotated before read')
                    raw, meta = self.read_log_observation(suffix.replace('_', '-') + '-log-before-cli', path, before)
                    ensure(stamp_ns(cutoff) >= stamp_ns(ident['StartedAt']) >= stamp_ns(ident['Created']),
                           'runtime log time window moved backwards')
                    expected = docker_streams(raw, stamp_ns(ident['Created']), stamp_ns(cutoff))
                    _, stdout = self.command('observed-' + suffix + '-docker-logs', [self.f.docker, 'logs',
                        '--since', ident['Created'], '--until', cutoff, ident['Id']], timeout=30)
                    stderr = (self.secret / (f'{self.counter:03d}-observed-' + suffix + '-docker-logs.stderr')).read_bytes()
                    ensure(stdout == expected['stdout'] and stderr == expected['stderr'],
                           'Docker log response is incomplete or differs from exact json-file records')
                    final, final_meta = self.read_log_observation(suffix.replace('_', '-') + '-log-after-cli',
                                                                  path, {'raw': raw, 'meta': meta})
                    ensure(not list(path.parent.glob(path.name + '.*')) and self.exact_container(suffix) == ident,
                           'observed container or log identity changed during collection')
                    ensure(docker_streams(final, stamp_ns(ident['Created']), stamp_ns(cutoff)) == expected,
                           'records for the closed log time window arrived after collection')
                    write_bytes(self.secret / ('actual-' + suffix + '-json-log-records.jsonl'), final)
                    for stream, data in expected.items():
                        self.surfaces[suffix + '_Docker_' + stream] = data
                    base.put(self.secret / ('actual-' + suffix + '-log-window.json'), {
                        'identity': ident, 'since_utc': ident['Created'], 'until_utc': cutoff,
                        'initial': before['meta'], 'final': final_meta, 'no_rotation_or_truncation': True,
                        'CLI_equals_exact_json_records': True, 'stdout_bytes': len(stdout), 'stderr_bytes': len(stderr)})
                self.summary['checks']['runtime_log_windows'] = {
                    'exact_ids_and_incarnations_before_and_after': True,
                    'includes_tested_container_startup_through_delivery': True,
                    'fixed_native_bind_log_same_inode_preimage_and_delivery_witness': True,
                    'Docker_CLI_equals_closed_window_json_records': True, 'no_rotation_truncation_or_cap': True,
                    'empty_Go_streams_are_truthful_reads_not_independent_delivery_proof': True}
                self.observation_complete = True

        def single_delivery(self):
            self.admit(base.CASE_BUDGET_SECONDS)
            routing = {'default': 'relay_a', 'profiles': [{'id': 'relay_a', 'provider': 'smtp',
                       'host': 'mailstore.nan.hlong.wang', 'port': 2587, 'tls': 'starttls', 'username': 't098-relay_a'}],
                       'domains': {}}
            document = copy.deepcopy(self.original['config'])
            document.setdefault('modules', {}).setdefault('mail', {}).setdefault('config', {})['outbound_routing'] = json.dumps(routing, separators=(',', ':'))
            self.prepare_native_window()
            self.save_config(document, {'operation': 'set', 'value': json.dumps({'relay_a': self.passwords['relay_a']}, separators=(',', ':'))})
            self.apply('secret-observation-starttls'); self.native_readback(routing); self.refresh()
            self.begin_runtime_window()
            marker = os.urandom(12).hex()
            peer = self.start_peers(marker, temporary_once=False)
            self.observed_peer_marker = marker
            raw = self.docker('single-secret-observation-OAuth-SMTP', 'exec', '-i', '--user', '65532:65532',
                self.dms()['Id'], 'python3', '-c', base.SUBMIT, stdin=json.dumps({'credential': self.state['credential'],
                'transport': self.state['transport'], 'marker': marker, 'recipient': peer['recipient']}).encode(), timeout=45)
            base.require(json.loads(raw) == {'verified_submission_TLS': True, 'actual_OAuth_AUTH': True, 'accepted_DATA': True},
                         'actual native submission did not succeed')
            deadline = time.monotonic() + 50
            while True:
                events = self.peer_events()
                ensure(not any(x['event'] != 'accepted' for x in events), 'controlled peer observed rejection or protocol failure')
                if events:
                    ensure(len(events) == 1 and events[0]['mode'] == 'starttls' and events[0]['body_exact']
                           and events[0]['authenticated'] and events[0]['tls'] in ['TLSv1.2', 'TLSv1.3']
                           and events[0]['sender'] == '<' + peer['sender'] + '>'
                           and events[0]['recipient'] == '<' + peer['recipient'] + '>',
                           'actual single delivery route TLS body envelope or count differs')
                    break
                ensure(time.monotonic() < deadline, 'single native delivery did not reach the controlled peer')
                time.sleep(.5)
            self.queue_empty(wait=15); time.sleep(.5)
            ensure(self.peer_events() == events, 'additional controlled SMTP event occurred')
            self.observe_mime(marker, peer, events[0])
            self.collect_runtime_logs(marker, peer['recipient'])
            self.stop_peers()
            self.summary['checks']['single_route_delivery'] = {'protected_config_and_managed_Secret': True,
                'actual_OAuth_submission': True, 'verified_upstream_STARTTLS_AUTH': True, 'accepted_count': 1,
                'client_submissions': 1, 'temporary_451_count': 0, 'domain_override_count': 0,
                'body_envelope_exact': True, 'queue_empty': True}

        def scan_closed_surfaces(self):
            with self.observation('closed-daemon-peer-HTTP-and-secret-scan'):
                ensure(self.observation_complete, 'runtime log or MIME collection was incomplete')
                ensure(self.daemon and self.daemon.poll() is not None and self.peer is None,
                       'dedicated log processes are not closed')
                for label, path in [('dedicated_daemon_stdout', self.secret / 'anasd.stdout'),
                                    ('dedicated_daemon_stderr', self.secret / 'anasd.stderr'),
                                    ('controlled_peer_stdout', self.secret / ('peer-' + self.observed_peer_marker + '.stdout')),
                                    ('controlled_peer_stderr', self.secret / ('peer-' + self.observed_peer_marker + '.stderr'))]:
                    raw, meta = read_regular(path)
                    ensure(meta['mode'] == 0o600, 'dedicated observed log is not private')
                    self.surfaces[label] = raw
                ensure(json.loads(self.surfaces['controlled_peer_stdout']) == {'stopped': True, 'accepted': 1}
                       and not self.surfaces['controlled_peer_stderr'], 'controlled peer did not close with one delivery')
                responses = sorted(self.secret.glob('http-*.json'))
                ensure(len(responses) >= 8, 'protected HTTP response collection incomplete')
                for index, path in enumerate(responses):
                    raw, meta = read_regular(path)
                    ensure(meta['mode'] == 0o600, 'HTTP observation is not private')
                    self.surfaces['protected_HTTP_' + str(index + 1)] = raw
                patterns = secret_patterns(self.passwords['relay_a'], 't098-relay_a')
                results = {name: {'bytes': len(raw), 'matches': {kind: raw.count(value) for kind, value in patterns.items()}}
                           for name, raw in self.surfaces.items()}
                matches = sum(count for row in results.values() for count in row['matches'].values())
                base.put(self.secret / 'secret-observation-safe-counts.json', {'complete': True, 'surfaces': results,
                    'total_matches': matches, 'credential_values_or_hashes': False})
                self.summary['checks']['actual_secret_nonexposure'] = {'complete': True, 'surfaces': results,
                    'total_matches': matches, 'private_inputs_and_intentional_Secret_readbacks_excluded': True,
                    'credential_values_or_hashes_emitted': False}
                ensure(matches == 0, 'actual managed SMTP secret or AUTH encoding found on observed surface')

        def execute(self):
            failure = None; began = time.monotonic()
            try:
                # Retain the complete conservative parent's two-phase allowance although this case sends once.
                self.admit(2 * base.CASE_BUDGET_SECONDS + base.NATIVE_CAPTURE_PHASES * base.NATIVE_CAPTURE_BUDGET_SECONDS
                           + base.NATIVE_SERVING_PAIR_PHASES * base.NATIVE_SERVING_PAIR_EXTRA_SECONDS
                           + OBSERVATION_BUDGET_SECONDS)
                self.check_daemon_logging(initial=True)
                self.healthy(); self.queue_empty(); self.start_daemon()
                self.original, etag = self.read_config()
                field = next(x for x in self.original['fields'] if x['path'] == 'mail.outbound_passwords')
                self.original_secret_state = field['sensitive_state']
                if self.original_secret_state == 'set':
                    self.original_secret = self.core('read-original-managed-input', 'config', 'secret', 'get',
                        'MAIL_OUTBOUND_PASSWORDS', '-w', self.f.workspace, '--json')['value']
                self.last_owned_config = copy.deepcopy(self.original['config']); self.last_owned_etag = etag
                self.last_owned_secret_state = self.original_secret_state; self.last_owned_secret_value = self.original_secret
                base.put(self.secret / 'original-config.json', self.original)
                self.single_delivery()
            except BaseException as error:
                failure = error
                self.summary['failure'] = str(error) if isinstance(error, (ObservationError, base.GateError, self.h.GateError)) else type(error).__name__
            finally:
                self.cleaning = True
                try:
                    self.stop_peers()
                    if self.indeterminate:
                        self.summary.update(transaction_cleanup_deferred_to_owner=True, owner_inspection_required=True)
                    elif self.changed and self.original:
                        self.queue_empty(wait=15)
                        mutation = {'operation': 'unset'} if self.original_secret_state == 'unset' else {'operation': 'set', 'value': self.original_secret}
                        self.save_config(self.original['config'], mutation); self.apply('restore-original')
                        after, _ = self.read_config()
                        base.require(after['config'] == self.original['config'], 'original public config representation not restored')
                        field = next(x for x in after['fields'] if x['path'] == 'mail.outbound_passwords')
                        base.require(field['sensitive_state'] == self.original_secret_state, 'original Secret set/unset representation not restored')
                        if self.original_secret_state == 'set':
                            secret = self.core('check-restored-managed-input', 'config', 'secret', 'get',
                                'MAIL_OUTBOUND_PASSWORDS', '-w', self.f.workspace, '--json')
                            base.require(secret['value'] == self.original_secret, 'original managed Secret bytes differ')
                        self.summary['checks']['exact_original_public_and_Secret_state_restored'] = True
                        self.queue_empty()
                    if not self.indeterminate:
                        self.healthy(); self.summary['checks']['healthy_after'] = True
                except BaseException as error:
                    failure = failure or error; self.summary['owner_inspection_required'] = True
                    self.summary['cleanup_failure'] = str(error) if isinstance(error, (ObservationError, base.GateError, self.h.GateError)) else type(error).__name__
                try:
                    self.stop_daemon()
                except BaseException as error:
                    failure = failure or error; self.summary['daemon_cleanup_failure'] = type(error).__name__
                    self.summary['owner_inspection_required'] = True
                if not failure:
                    try:
                        self.check_daemon_logging(initial=False)
                        self.scan_closed_surfaces()
                    except BaseException as error:
                        failure = error
                        self.summary['observation_failure'] = str(error) if isinstance(error, (ObservationError, base.GateError)) else type(error).__name__
                if failure and 'actual_secret_nonexposure' not in self.summary['checks']:
                    self.summary['checks']['actual_secret_nonexposure'] = {'complete': False, 'total_matches': None,
                        'zero_match_PASS_not_claimed': True}
                self.summary['passed'] = failure is None
                self.summary['elapsed_seconds'] = round(time.monotonic() - began, 3)
                self.summary['observation_elapsed_seconds'] = round(self.observer_spent, 3)
                self.summary['credential_values_or_hashes_emitted'] = False
                self.state['schema'] = 'anas.mail-protocol-state/v1'
                base.put(self.secret / 'current-state.json', self.state); base.put(self.a.output / 'summary.json', self.summary)
            print(json.dumps(self.summary), flush=True)
            return 0 if self.summary['passed'] else 1
    return Observation


def main():
    os.umask(0o077)
    parser = argparse.ArgumentParser(description=__doc__)
    for name in ['fixture', 'state', 'output', 'helper', 'anasd', 'outbound-helper', 'observation-peer']:
        parser.add_argument('--' + name, type=Path, required=True)
    for name in ['fixture-sha256', 'expected-vm-id', 'hard-deadline-utc']:
        parser.add_argument('--' + name, required=True)
    parser.add_argument('--docker-daemon-pid', type=int, required=True)
    parser.add_argument('--docker-daemon-start-ticks', required=True)
    args = parser.parse_args()
    ensure(re.fullmatch(r'anas-mail-lab-[a-f0-9]{12}', args.expected_vm_id) is not None, 'invalid owner VM')
    inputs = Path('/opt/anas-mail-formal-' + args.expected_vm_id.removeprefix('anas-mail-lab-'))
    for path, wanted in [(args.outbound_helper, OUTBOUND_HELPER), (args.observation_peer, PEER_SHA256)]:
        ensure(path.is_relative_to(inputs), 'frozen helper outside formal input root')
        raw, _ = read_regular(path)
        ensure(hashlib.sha256(raw).hexdigest() == wanted, 'frozen helper source changed')
        if path == args.observation_peer:
            verified_peer_source = raw.decode()
    spec = importlib.util.spec_from_file_location('t105_frozen_core_primitives', args.outbound_helper)
    base = importlib.util.module_from_spec(spec); spec.loader.exec_module(base)
    # Select the separately frozen controlled peer before creating the runner or starting any process.
    base.PEERS = verified_peer_source
    return build_runner(base)(args).execute()


if __name__ == '__main__':
    raise SystemExit(main())
