#!/usr/bin/env python3
# TEST_CASES: MAILMOD-T-080
"""One guest native-history sequence. Unbound source is never executable.

The original four programs and two input/Go producers remain separate pinned
inputs. This controller adds no provider operation, command retry or signal.
"""
import sys
sys.dont_write_bytecode = True
from pathlib import Path, PurePosixPath
import argparse
import ast
import base64
import contextlib
import datetime
import hashlib
import importlib
import json
import math
import os
import re
import select
import stat
import struct
import tarfile
import time
import subprocess

FINAL_INPUTS_FROZEN = False
EXPECTED_FINAL_INPUTS_SHA256 = 'UNBOUND_ROOT_REVIEWED_FINAL39_INPUTS'
PURPOSE = 'genuine37-routes-to39-local-native-direct'
FULL_SECONDS = 7785
CLOSE_SECONDS = 1945
POST_RELEASE_SECONDS = 450
EXPORT_SECONDS = 300
EXPORT_TAIL_SECONDS = 3695
GO_PHASES = ('old37', 'migrate39', 'pre-native39')
ALL_GO_PHASES = GO_PHASES + ('native39',)
RUNTIME_NAMES = {
    'fixture_contract.py', 'foundation.py', 'teardown.py', 'native_run.py',
    'owner_inputs.py', 'go_jobs.py', 'owner_orchestration.py', 'owner_host.py',
}
REVIEWED_PINS = {
    'fixture_contract.py': '43f397aaf8b311d13b887c06223ac6e9775c5ee3ab031c37103b687b59bfb657',
    'foundation.py': 'f1f69d10abd10140ba08c80f8805bced0325961330b37d8dfba9fe34df20e393',
    'teardown.py': '20f3dc603ee61d5748190137f731f8584952fd4e42a95b280af8b66fe4ce2e8a',
    'native_run.py': 'b7054cb96ce83623e1cb3fba860469d137bccb11033a2445e393ce6d18f68632',
    'owner_inputs.py': '90a48b3b95da9f30d887fecdf112547222a1599beb21ebb8832f4e63eae87bff',
    'go_jobs.py': '21a6febdfa664c4ec98aec5c795c9135d01365bff3aa0a4ee2078195905d922d',
}
PRODUCER_INTERFACE_SHA256 = 'ee1ff1a457979985c156075ff6a6da7024c635efe86e0161631ea700042d5235'
DMS_PROFILE_SHA256 = 'fed6e612b9150d23fdfa745f5bfb04725c0959604a570ddef95ce2e6dd44abca'
BOOTSTRAP_STAGE_MAX_SECONDS = 120
LIMITS = {'stage180': 180, 'bookkeeping100': 100}
SAFE_ENV = {'PATH': '/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin',
            'LANG': 'C.UTF-8', 'TZ': 'UTC'}


class Refused(RuntimeError):
    pass


class Unknown(RuntimeError):
    pass


def require(value, label):
    if not value:
        raise Refused(label)


def now():
    return datetime.datetime.now(datetime.timezone.utc).isoformat()


def digest(raw):
    return hashlib.sha256(raw).hexdigest()


def pairs(rows):
    result = {}
    for k, v in rows:
        require(k not in result, 'duplicate-json-key')
        result[k] = v
    return result


def decode(raw):
    return json.loads(raw, object_pairs_hook=pairs,
                      parse_constant=lambda _: (_ for _ in ()).throw(Refused('nonfinite-json')))


def encoded(value):
    return (json.dumps(value, ensure_ascii=False, indent=2, allow_nan=False) + '\n').encode()


def exact(value, keys):
    require(type(value) is dict and set(value) == set(keys), 'exact-fields-required')


def canonical(path):
    p = Path(path)
    require(p.is_absolute() and '..' not in p.parts and p.resolve() == p
            and all(not q.is_symlink() for q in [p, *p.parents]), 'canonical-path-required')
    return p


def private_directory(path, create=False):
    p = canonical(path)
    if create:
        p.mkdir(mode=0o700)
    s = p.lstat()
    require(stat.S_ISDIR(s.st_mode) and s.st_uid == os.geteuid()
            and stat.S_IMODE(s.st_mode) == 0o700, 'owned-private-directory-required')
    return p


def ensure_private(path):
    p = canonical(path)
    if not p.exists():
        ensure_private(p.parent)
        p.mkdir(mode=0o700)
    return private_directory(p)


def file_bytes(path, mode=0o600, maximum=256 << 20):
    p = canonical(path)
    before = p.lstat()
    require(stat.S_ISREG(before.st_mode) and before.st_uid == os.geteuid()
            and before.st_nlink == 1 and stat.S_IMODE(before.st_mode) == mode
            and before.st_size <= maximum, 'private-regular-file-required')
    fd = os.open(p, os.O_RDONLY | os.O_NOFOLLOW | os.O_CLOEXEC)
    with os.fdopen(fd, 'rb') as f:
        raw = f.read(maximum + 1)
        after = os.fstat(f.fileno())
    fields = ('st_dev', 'st_ino', 'st_size', 'st_mtime_ns', 'st_ctime_ns')
    require(len(raw) == before.st_size and all(getattr(before, k) == getattr(after, k)
            for k in fields), 'input-changed-during-read')
    return raw


def ref(path, mode=0o600, maximum=256 << 20):
    raw = file_bytes(path, mode, maximum)
    return {'path': str(path), 'sha256': digest(raw), 'bytes': len(raw)}


def stream_ref(path, mode=0o600, maximum=8 << 30, end=None):
    """Bounded-memory hash, exact original file identity before/after every read."""
    p = canonical(path)
    before = p.lstat()
    require(stat.S_ISREG(before.st_mode) and before.st_uid == os.geteuid()
            and before.st_nlink == 1 and stat.S_IMODE(before.st_mode) == mode
            and 0 <= before.st_size <= maximum, 'bounded-regular-stream-required')
    h, size = hashlib.sha256(), 0
    fd = os.open(p, os.O_RDONLY | os.O_NOFOLLOW | os.O_CLOEXEC)
    with os.fdopen(fd, 'rb') as source:
        while True:
            if end is not None:
                require(time.monotonic() < end, 'original-stream-window-ended')
            block = source.read(1 << 20)
            if not block:
                break
            size += len(block)
            require(size <= maximum, 'bounded-stream-length')
            h.update(block)
        after = os.fstat(source.fileno())
    fields = ('st_dev', 'st_ino', 'st_size', 'st_mtime_ns', 'st_ctime_ns')
    require(size == before.st_size and all(getattr(before, k) == getattr(after, k)
            for k in fields), 'stream-source-changed')
    return {'path': str(p), 'sha256': h.hexdigest(), 'bytes': size}


class ActualBudget:
    """Disjoint actual intervals. Producer subreceipts are not elapsed estimates.

    The host's measured staging span and the guest bootstrap handoff overlap
    conservatively. Their clock domains are never subtracted from each other.
    Every guest gap, fsync and return is in one interval; after export these
    records stay outside the exported case tree.
    """
    LIMIT = dict(LIMITS, dms=700, **{'postgres-roundcube': 600,
        'historical-certificates': 280, 'old37': 1030, 'migrate39': 230,
        'pre-native39': 70, 'native-window': 700, 'export': 300,
        'writer-fence': 45, 'teardown': 1605})

    def __init__(self, entry_ns, host_stage_seconds, bootstrap_start_ns):
        require(type(host_stage_seconds) in (int, float)
                and math.isfinite(host_stage_seconds) and 0 <= host_stage_seconds <= 120,
                'actual-host-staging-within-original120')
        require(type(bootstrap_start_ns) is int and bootstrap_start_ns <= entry_ns,
                'actual-same-guest-bootstrap-start')
        self.cursor, self.current = bootstrap_start_ns, 'stage180'
        self.cursor_wall = None
        self.used = {k: 0.0 for k in self.LIMIT}
        self.used['stage180'] = host_stage_seconds
        self.host_stage_seconds = host_stage_seconds
        self.rows = []

    def settle(self, category=None, at_ns=None, at_wall=None):
        at = time.monotonic_ns() if at_ns is None else at_ns
        require(type(at) is int and self.cursor <= at <= time.monotonic_ns(),
                'actual-budget-time-order')
        elapsed = (at - self.cursor) / 1e9
        self.used[self.current] += elapsed
        require(at_ns is None or type(at_wall) is str, 'original-wall-time-required-for-retrospective-boundary')
        wall = now() if at_ns is None else at_wall
        self.rows.append({'allocation': self.current, 'start_monotonic_ns': self.cursor,
                          'end_monotonic_ns': at, 'elapsed_seconds': elapsed,
                          'start_wall_at': self.cursor_wall, 'end_wall_at': wall})
        self.cursor, self.cursor_wall = at, wall
        require(self.used[self.current] <= self.LIMIT[self.current],
                'actual-original-allocation-exhausted')
        if category is not None:
            require(category in self.LIMIT, 'fixed-budget-allocation')
            self.current = category

    def snapshot(self):
        self.settle()
        return {'schema': 'anas.mail-native-history-actual-budget/v1',
                'clock_domain': boot_id(), 'limits': self.LIMIT, 'used_seconds': self.used.copy(),
                'host_stage_seconds': self.host_stage_seconds, 'actual_intervals': list(self.rows),
                'no_estimated_elapsed': True, 'no_clock_cross_subtraction': True,
                'full_original_seconds': 7785, 'scope_close_reserved_seconds': 1945,
                'post_release_separate_seconds': 450}


def read_ref(row, mode=0o600, maximum=256 << 20):
    exact(row, {'path', 'sha256', 'bytes'})
    require(type(row['sha256']) is str and re.fullmatch('[a-f0-9]{64}', row['sha256'])
            and type(row['bytes']) is int and row['bytes'] >= 0, 'strict-file-reference')
    raw = file_bytes(row['path'], mode, maximum)
    require(len(raw) == row['bytes'] and digest(raw) == row['sha256'], 'file-reference-differs')
    return raw


def write(path, raw, mode=0o600):
    p = canonical(path)
    private_directory(p.parent)
    require(type(raw) is bytes, 'bytes-only')
    fd = os.open(p, os.O_WRONLY | os.O_CREAT | os.O_EXCL | os.O_NOFOLLOW | os.O_CLOEXEC, mode)
    with os.fdopen(fd, 'wb') as f:
        os.fchmod(f.fileno(), mode)
        f.write(raw)
        f.flush()
        os.fsync(f.fileno())
    fd = os.open(p.parent, os.O_RDONLY | os.O_DIRECTORY | os.O_NOFOLLOW)
    try:
        os.fsync(fd)
    finally:
        os.close(fd)


def put(path, value):
    write(path, encoded(value))


def read(path):
    return decode(file_bytes(path, maximum=32 << 20))


def boot_id():
    value = Path('/proc/sys/kernel/random/boot_id').read_text().strip()
    require(re.fullmatch('[a-f0-9-]{36}', value), 'guest-clock-domain-required')
    return value


def birth(pid):
    p = Path('/proc') / str(pid)
    try:
        raw = (p / 'stat').read_text()
        ticks = raw.rsplit(')', 1)[1].split()[19]
        return {'pid': pid, 'start_ticks': ticks, 'exe': os.readlink(p / 'exe'),
                'argv_sha256': digest((p / 'cmdline').read_bytes())}
    except FileNotFoundError:
        return None


def gate(deadline, seconds, tail=0):
    remaining = deadline - time.time()
    require(math.isfinite(remaining) and remaining > seconds + tail,
            'complete-original-window-and-tail-unavailable')
    return remaining


class Channel:
    """Length framed, bounded private pipe. No reconnect, request retry or signal."""
    MAXIMUM = 1 << 20

    def __init__(self, reader, writer):
        self.reader = reader
        self.writer = writer
        os.set_blocking(reader, False)
        os.set_blocking(writer, False)

    @staticmethod
    def ready(fd, end, writing=False):
        left = end - time.monotonic()
        if left <= 0:
            raise Unknown('original-channel-window-exhausted')
        inputs, outputs, _ = select.select([] if writing else [fd],
                                          [fd] if writing else [], [], left)
        if not (outputs if writing else inputs):
            raise Unknown('original-channel-window-exhausted')

    def raw_read(self, length, end):
        chunks = []
        while length:
            self.ready(self.reader, end)
            try:
                raw = os.read(self.reader, min(length, self.MAXIMUM))
            except BlockingIOError:
                continue
            if not raw:
                raise Unknown('owner-channel-ended-without-confirmation')
            chunks.append(raw)
            length -= len(raw)
        return b''.join(chunks)

    def raw_write(self, raw, end):
        view = memoryview(raw)
        while view:
            self.ready(self.writer, end, True)
            try:
                n = os.write(self.writer, view)
            except BlockingIOError:
                continue
            if n <= 0:
                raise Unknown('owner-channel-write-not-confirmed')
            view = view[n:]

    def send(self, value, end):
        raw = encoded(value)
        require(len(raw) <= self.MAXIMUM, 'control-frame-too-large')
        self.raw_write(b'J' + struct.pack('>Q', len(raw)) + raw, end)

    def binary(self, raw, end):
        require(0 < len(raw) <= self.MAXIMUM, 'binary-frame-size')
        self.raw_write(b'B' + struct.pack('>Q', len(raw)) + raw, end)

    def receive(self, end):
        header = self.raw_read(9, end)
        kind, length = header[:1], struct.unpack('>Q', header[1:])[0]
        require(kind in (b'J', b'B') and 0 < length <= self.MAXIMUM, 'frame-header-refused')
        raw = self.raw_read(length, end)
        return kind, decode(raw) if kind == b'J' else raw


def normalized_dependency(name, raw, final_sha, runtime_rows):
    text = raw.decode()
    if name != 'fixture_contract.py':
        tree = ast.parse(text)
        nodes = [n for n in tree.body if isinstance(n, ast.Assign)
                 and len(n.targets) == 1 and isinstance(n.targets[0], ast.Name)
                 and n.targets[0].id == 'FINAL_INPUTS_FROZEN']
        require(len(nodes) == 1 and nodes[0].lineno == nodes[0].end_lineno
                and ast.literal_eval(nodes[0].value) is True, 'runtime-final-flag-required')
        lines = text.splitlines(keepends=True)
        i = nodes[0].lineno - 1
        lhs, rhs = lines[i].split('=', 1)
        require(rhs.strip() == 'True', 'only-full-assignment-runtime-flag')
        lines[i] = lhs + '=' + rhs.replace('True', 'False', 1)
        text = ''.join(lines)
    if name == 'owner_inputs.py':
        require(text.count(repr(final_sha)) == 1, 'one-final-input-pin-required')
        text = text.replace(repr(final_sha), repr('UNBOUND_ROOT_REVIEWED_FINAL39_INPUTS'), 1)
    if name == 'go_jobs.py':
        pin = runtime_rows['owner_inputs.py']['sha256']
        require(text.count(repr(pin)) == 1, 'one-producer-runtime-pin-required')
        text = text.replace(repr(pin), repr('UNBOUND_FINAL39_RUNTIME_OWNER_INPUTS_SHA'), 1)
    return text.encode()


def load_runtime(control):
    root = Path(__file__).resolve().parent
    rows = control['runtime_sources']
    require(type(rows) is dict and set(rows) == RUNTIME_NAMES, 'complete-eight-source-runtime')
    for name, row in rows.items():
        require(Path(row['path']) == root / name, 'runtime-source-path')
        raw = read_ref(row)
        if name in REVIEWED_PINS:
            normalized = normalized_dependency(name, raw, EXPECTED_FINAL_INPUTS_SHA256, rows)
            require(digest(normalized) == REVIEWED_PINS[name], 'reviewed-source-differs')
    require(not any(n in sys.modules for n in ['go_jobs', 'owner_inputs', 'native_run',
                                             'fixture_contract', 'foundation', 'teardown']),
            'uncontrolled-runtime-module-already-loaded')
    sys.path.insert(0, str(root))
    g = importlib.import_module('go_jobs')
    require(g.FINAL_INPUTS_FROZEN is True and g.o.FINAL_INPUTS_FROZEN is True
            and g.o.EXPECTED_FINAL_INPUTS_SHA256 == EXPECTED_FINAL_INPUTS_SHA256,
            'same-final39-runtime-inputs-required')
    return g, g.o, g.w, g.c, g.t, g.w.f


class GoDispatchGuard:
    """One fixed producer context; checks timing at the original Popen boundary.

    This audit hook does not replace subprocess, source functions, argv, clocks,
    or receipts. All other events and inactive fixture phases are untouched.
    """
    def __init__(self, budget):
        self.budget = budget
        self.active = None

    def begin(self, plan, phase, seconds):
        require(self.active is None and phase in GO_PHASES and seconds in (1030,230,70),
                'one-fixed-Go-dispatch-context')
        self.active = {'plan': plan, 'phase': phase, 'seconds': seconds,
                       'roles': [], 'observations': []}

    def __call__(self, event, args):
        if event != 'subprocess.Popen' or self.active is None:
            return
        a = self.active
        folder = a['plan'].private / 'go-commands' / a['phase']
        intent, dispatch = read(folder / 'intent.json'), read(folder / 'dispatch.json')
        require(intent['schema'] == 'anas.mail-native-history-go-command-intent/v1'
                and intent['purpose'] == PURPOSE and intent['run_id'] == a['plan'].run_id
                and intent['plan_sha256'] == a['plan'].sha256 and intent['phase'] == a['phase']
                and intent['original_timeout_seconds'] == a['seconds']
                and dispatch['phase_seconds'] == a['seconds'], 'original-Go-intent-and-clock')
        argv = args[1]
        require(type(argv) in (list, tuple) and all(type(x) is str for x in argv), 'fixed-argv-audit')
        if not a['roles']:
            require(list(argv) == intent['argv'], 'first-original-Go-Popen-only')
            self.budget.settle(a['phase'], dispatch['monotonic_ns'], dispatch['wall_at'])
            gate(a['plan'].deadline, a['seconds'], dispatch['tail_seconds'])
            role, timeout = 'original-Go', 0
        else:
            require(list(argv) != intent['argv'], 'original-Go-never-replayed')
            matches = []
            for name, window in [('birth',15),('pg',10)]:
                if name == 'pg' and a['phase'] != 'old37':
                    continue
                path = folder / name / 'intent.json'
                if path.exists():
                    row = read(path)
                    if row['argv'] == list(argv):
                        require(row['phase'] == a['phase'] and row['run_id'] == a['plan'].run_id
                                and row['kind'] == 'read' and row['original_timeout_seconds'] == window,
                                'original-readonly-Go-tail')
                        matches.append((name,window))
            require(len(matches) == 1 and matches[0][0] not in a['roles'], 'fixed-single-readonly-tail')
            role, timeout = matches[0]
        if timeout:
            gate(a['plan'].deadline, timeout, dispatch['tail_seconds'])
        require(time.monotonic_ns() + timeout*10**9 <= dispatch['deadline_monotonic_ns'],
                'complete-original-Go-phase-before-Popen')
        a['roles'].append(role)
        a['observations'].append({'role': role, 'argv_sha256': digest(encoded(list(argv))),
                                  'monotonic_ns': time.monotonic_ns(),
                                  'original_dispatch_monotonic_ns': dispatch['monotonic_ns']})

    def end(self):
        require(self.active is not None, 'original-Go-context-present')
        a = self.active
        self.active = None
        return {'schema': 'anas.mail-native-history-original-Go-admission/v1', 'purpose': PURPOSE,
                'run_id': a['plan'].run_id, 'phase': a['phase'], 'observations': a['observations'],
                'original_seconds': a['seconds'], 'no_argv_timeout_or_receipt_changed': True}


class AccountBook:
    """Original stage180/bookkeeping100, cumulative same-guest monotonic receipts."""

    def __init__(self, private, work, run_id):
        self.private, self.work, self.run_id = private, work, run_id
        self.domain = boot_id()
        self.rows = {k: [] for k in LIMITS}
        self.totals = {k: 0.0 for k in LIMITS}
        self.last = {k: 0 for k in LIMITS}
        self.last_wall = {k: None for k in LIMITS}
        self.timeline = None
        self.accounts = {}
        self.frozen = False
        self.counter = 0
        ensure_private(private / 'owner-accounts')
        ensure_private(private / 'owner-accounting')

    def account(self, allocation):
        require(not self.frozen and allocation in LIMITS, 'no-producer-after-export-seal')
        rows = self.rows[allocation]
        if (allocation, len(rows)) not in self.accounts:
            path = self.private / 'owner-accounts' / (allocation + '-%04d.json' % len(rows))
            value = {'schema': 'anas.mail-native-history-preparation-account/v1',
                     'purpose': PURPOSE, 'run_id': self.run_id, 'clock_domain': self.domain,
                     'allocation': allocation, 'limit_seconds': LIMITS[allocation],
                     'used_seconds': self.totals[allocation], 'receipts': list(rows)}
            put(path, value)
            self.accounts[(allocation, len(rows))] = ref(path)
        return self.accounts[(allocation, len(rows))]

    def append(self, allocation, row):
        require(not self.frozen and boot_id() == self.domain, 'same-clock-open-account-required')
        v = decode(read_ref(row))
        require(v['schema'] == 'anas.mail-native-history-preparation-receipt/v1'
                and v['purpose'] == PURPOSE and v['run_id'] == self.run_id
                and v['allocation'] == allocation and v['clock_domain'] == self.domain,
                'actual-preparation-receipt-identity')
        a, b = v['start_monotonic_ns'], v['end_monotonic_ns']
        require(type(a) is int and type(b) is int and self.last[allocation] <= a <= b
                <= time.monotonic_ns(), 'actual-monotonic-receipt-order')
        elapsed = (b - a) / 1e9
        require(abs(elapsed - v['elapsed_seconds']) < 1e-8
                and abs(v['used_before_seconds'] - self.totals[allocation]) < 1e-8
                and abs(v['used_after_seconds'] - self.totals[allocation] - elapsed) < 1e-8,
                'preparation-not-reset-or-interpolated')
        upstream = decode(read_ref(v['upstream_account']))
        require(upstream['receipts'] == self.rows[allocation]
                and abs(upstream['used_seconds'] - self.totals[allocation]) < 1e-8,
                'original-account-prefix-required')
        require(row not in self.rows[allocation], 'duplicate-preparation-receipt')
        self.rows[allocation].append(row)
        self.totals[allocation] += elapsed
        self.last[allocation] = b
        self.last_wall[allocation] = v['finished_at']
        return v['within_original_allocation'] is True

    def charge(self, allocation, operation, start_ns, started_at, upstream):
        require(not self.frozen, 'late-private-account-write-refused')
        end = time.monotonic_ns()
        elapsed = (end - start_ns) / 1e9
        self.counter += 1
        path = self.private / 'owner-accounting' / ('%04d-' % self.counter + operation + '.json')
        value = {'schema': 'anas.mail-native-history-preparation-receipt/v1',
                 'purpose': PURPOSE, 'run_id': self.run_id, 'operation': operation,
                 'clock_domain': self.domain, 'allocation': allocation,
                 'start_monotonic_ns': start_ns, 'end_monotonic_ns': end,
                 'elapsed_seconds': elapsed, 'started_at': started_at, 'finished_at': now(),
                 'upstream_account': upstream, 'used_before_seconds': self.totals[allocation],
                 'used_after_seconds': self.totals[allocation] + elapsed,
                 'within_original_allocation': self.totals[allocation] + elapsed <= LIMITS[allocation]}
        put(path, value)
        return self.append(allocation, ref(path))

    def catch_up(self, allocation, intervals, until_ns=None, until_wall=None):
        """Publish only actual uncovered same-clock owner spans, in time order.

        The immutable producer prefix is never retroactively rewritten. Eligible
        later gaps are appended; the independent full timeline covers all time.
        """
        require(allocation == 'bookkeeping100', 'owner-gap-accounting-is-bookkeeping-only')
        for interval in intervals:
            if interval['allocation'] != allocation:
                continue
            a = max(interval['start_monotonic_ns'], self.last[allocation])
            b = interval['end_monotonic_ns']
            if until_ns is not None:
                b = min(b, until_ns)
            if b <= a:
                continue
            start_wall = self.last_wall[allocation] if a == self.last[allocation] else interval['start_wall_at']
            end_wall = until_wall if until_ns is not None and b == until_ns else interval['end_wall_at']
            require(start_wall is not None and end_wall is not None, 'actual-wall-observations-required')
            upstream = self.account(allocation)
            self.counter += 1
            elapsed = (b-a)/1e9
            path = self.private / 'owner-accounting' / ('%04d-owner-observed-gap.json' % self.counter)
            value = {'schema': 'anas.mail-native-history-preparation-receipt/v1',
                     'purpose': PURPOSE, 'run_id': self.run_id, 'operation': 'owner-observed-gap',
                     'clock_domain': self.domain, 'allocation': allocation,
                     'start_monotonic_ns': a, 'end_monotonic_ns': b, 'elapsed_seconds': elapsed,
                     'started_at': start_wall, 'finished_at': end_wall, 'upstream_account': upstream,
                     'used_before_seconds': self.totals[allocation],
                     'used_after_seconds': self.totals[allocation]+elapsed,
                     'within_original_allocation': self.totals[allocation]+elapsed <= LIMITS[allocation]}
            put(path, value)
            require(self.append(allocation, ref(path)), 'actual-original-bookkeeping100-exhausted')

    @contextlib.contextmanager
    def segment(self, allocation, operation):
        require(self.timeline is not None and allocation == 'bookkeeping100', 'actual-owner-timeline-required')
        self.timeline.settle(allocation)
        self.catch_up(allocation, self.timeline.rows)
        try:
            yield
        finally:
            self.timeline.settle('bookkeeping100')
            self.catch_up(allocation, self.timeline.rows)

    def check(self, allocation):
        require(self.totals[allocation] <= LIMITS[allocation], 'original-account-exhausted')

    def seal(self):
        require(not self.frozen, 'account-already-sealed')
        path = self.private / 'owner-accounts-before-export.json'
        put(path, {'schema': 'anas.mail-native-history-owner-accounts/v1', 'purpose': PURPOSE,
                   'run_id': self.run_id, 'clock_domain': self.domain,
                   'totals': dict(self.totals), 'receipts': self.rows,
                   'limits': LIMITS, 'within_original_limits':
                       {k: self.totals[k] <= LIMITS[k] for k in LIMITS}})
        self.frozen = True
        return ref(path)


def validate_control(path, expected):
    raw = file_bytes(path, maximum=32 << 20)
    require(re.fullmatch('[a-f0-9]{64}', expected) and digest(raw) == expected,
            'exact-immutable-orchestration-control-required')
    v = decode(raw)
    exact(v, {'schema', 'purpose', 'run_id', 'scope', 'hard_deadline_unix',
              'approved_inputs_sha256', 'producer_binding', 'runtime_sources', 'stage_files',
              'producer_interface_sha256', 'DMS_profile_sha256'})
    require(v['schema'] == 'anas.mail-native-history-orchestration-control/v1'
            and v['purpose'] == PURPOSE and re.fullmatch('[a-f0-9]{32}', v['run_id']),
            'orchestration-control-identity')
    exact(v['scope'], {'id', 'vm_id', 'guest_root'})
    sid = v['scope']['id']
    require(re.fullmatch('[a-f0-9]{12}', sid) and v['scope']['vm_id'] == 'anas-mail-lab-' + sid
            and v['scope']['guest_root'] == '/var/lib/anas-mail-go-test-' + sid,
            'exact-owned-scope')
    scope = private_directory(v['scope']['guest_root'])
    require(Path('/var/lib/cloud/data/instance-id').read_text().strip() == v['scope']['vm_id'],
            'actual-vm-identity-differs')
    staged = private_directory(scope / 'native-owner-staged-r1')
    require(canonical(path) == staged / 'orchestration-control.json'
            and Path(__file__).resolve() == staged / 'runtime/owner_orchestration.py',
            'exact-prestaged-runtime-control')
    require(v['approved_inputs_sha256'] == EXPECTED_FINAL_INPUTS_SHA256
            and re.fullmatch('[a-f0-9]{64}', EXPECTED_FINAL_INPUTS_SHA256)
            and v['producer_interface_sha256'] == PRODUCER_INTERFACE_SHA256
            and v['DMS_profile_sha256'] == DMS_PROFILE_SHA256, 'final-input-contract-pins')
    require(type(v['hard_deadline_unix']) in (int, float)
            and 0 < v['hard_deadline_unix'] - time.time() <= 14400,
            'one-real-immutable-lease-required')
    case = scope / 'native-history/r1'
    require(v['producer_binding']['path'] == str(case / 'private/owner-binding.json'),
            'fixed-producer-binding-path')
    return v, scope, staged, case


def stage_private_inputs(control, staged, case, c, entry_ns):
    require(not case.exists() and not case.is_symlink(), 'native-case-already-started')
    ensure_private(case.parent)
    private_directory(case, True)
    private = private_directory(case / 'private', True)
    rows = control['stage_files']
    require(type(rows) is list and 10 <= len(rows) <= 32, 'bounded-exact-private-stage-set')
    destinations = set()
    for row in rows:
        exact(row, {'source', 'destination', 'mode'})
        target = canonical(row['destination'])
        require(target.is_relative_to(private) and target not in destinations
                and row['mode'] in (0o600, 0o700), 'unique-private-stage-destination')
        source = canonical(row['source']['path'])
        require(source.is_relative_to(staged / 'artifacts') and not source.is_relative_to(case),
                'only-frozen-prestaged-native-inputs')
        require((time.monotonic_ns() - entry_ns) / 1e9 < BOOTSTRAP_STAGE_MAX_SECONDS,
                'original120-private-copy-window-exhausted')
        raw = read_ref(row['source'], row['mode'])
        ensure_private(target.parent)
        write(target, raw, row['mode'])
        require(ref(target, row['mode']) == {**row['source'], 'path': str(target)}, 'staged-bytes-differ')
        destinations.add(target)
    binding = decode(read_ref(control['producer_binding']))
    approved = decode(read_ref(binding['approved_inputs']))
    expected = {private / 'owner-binding.json'}
    expected.update(Path(binding[k]['path']) for k in
                    ['approved_inputs', 'ready', 'owner_context', 'bootstrap', 'design_ref'])
    expected.update(Path(approved[k]['path']) for k in ['normal_products_manifest', 'normal_build_review'])
    expected.update(case / c.BUILD_PATHS[k] for k in c.BUILD_PATHS if k != 'source_inventory')
    require(destinations == expected, 'private-staging-set-is-not-exact')
    require((time.monotonic_ns() - entry_ns) / 1e9 < BOOTSTRAP_STAGE_MAX_SECONDS,
            'known-stage-ended-outside-original120')
    return private


class GuestOwner:
    def __init__(self, control, scope, case, work, modules, channel, book, budget):
        self.control, self.scope, self.case, self.work = control, scope, case, work
        self.g, self.o, self.w, self.c, self.t, self.f = modules
        self.channel, self.book, self.budget = channel, book, budget
        self.runtime_unknown_seen = False
        self.dispatch_guard = GoDispatchGuard(budget)
        sys.addaudithook(self.dispatch_guard)
        self.plan_path = case / 'private/foundation-plan.json'
        self.binding_path = Path(control['producer_binding']['path'])
        self.deadline = control['hard_deadline_unix']
        self.plan = None
        self.events = []
        self.compatibility = False
        self.inspection = False
        self.failure_kind = None
        self.account_ref = None
        self.external_start = time.monotonic_ns()

    def progress(self, phase, status, reference=None):
        row = {'phase': phase, 'status': status, 'observed_at': now(),
               'monotonic_ns': time.monotonic_ns(), 'reference': reference}
        self.events.append(row)
        put(self.work / ('event-%03d.json' % len(self.events)), row)
        self.channel.send({'type': 'progress', 'phase': phase, 'status': status,
                           'remaining_seconds': self.deadline - time.time()},
                          min(time.monotonic() + max(0, self.deadline - time.time() - CLOSE_SECONDS),
                              time.monotonic() + max(0, 100 - self.budget.used['bookkeeping100'])))
        self.budget.settle()

    def producer(self, operation):
        allocation = 'stage180' if operation in ('plan', 'input') else 'bookkeeping100'
        self.budget.settle(allocation)
        self.book.catch_up('bookkeeping100', self.budget.rows)
        self.book.check(allocation)
        account = self.book.account(allocation)
        self.budget.settle()
        if operation == 'plan':
            outcome = self.o.create_plan(self.binding_path, account)
        elif operation == 'input':
            outcome = self.o.seal_input(self.plan_path, self.binding_path, account)
        else:
            self.dispatch_guard.begin(self.plan, operation, self.g.BUDGETS[operation])
            try:
                outcome = self.g.run_go_phase(self.plan_path, self.binding_path, operation, account)
            finally:
                admission = self.dispatch_guard.end()
                put(self.work / ('Go-admission-' + operation + '.json'), admission)
        if outcome.get('runtime_unknown') is True or outcome.get('status') == 'UNKNOWN':
            self.runtime_unknown_seen = True
        # The dispatch file is produced by the unchanged Go producer. Preparation
        # and its fsync are bookkeeping; from this actual dispatch through return
        # and all producer result/fsync work is in the original Go+transport phase.
        if operation in GO_PHASES:
            folder = self.plan.private / 'go-commands' / operation
            dispatch = folder / 'dispatch.json'
            if dispatch.exists():
                d = read(dispatch)
                dispatch_ns = d['monotonic_ns']
                self.budget.settle(operation, dispatch_ns, d['wall_at'])
                execution = folder / 'execution.json'
                if execution.exists():
                    x = read(self.plan.private / 'owner-producers' / operation / 'clock.json')
                    ended_ns = x['actual_command']['end_monotonic_ns']
                    require(time.monotonic_ns() <= min(dispatch_ns + self.g.BUDGETS[operation] * 10**9,
                                                      ended_ns + 30 * 10**9),
                            'actual-Go-return-fsync-exceeded-original-phase-or-transport30')
        try:
            self.budget.settle('bookkeeping100')
        except Refused:
            if outcome.get('runtime_unknown') is True or outcome.get('status') == 'UNKNOWN':
                raise Unknown('unknown-producer-also-exceeded-original-allocation')
            raise
        require(outcome['schema'] == 'anas.mail-native-history-owner-producer-outcome/v1'
                and outcome['purpose'] == PURPOSE and outcome['run_id'] == self.control['run_id']
                and outcome['operation'] == operation, 'actual-producer-outcome')
        require(decode(read_ref(ref(self.case / 'private/owner-producers' / operation / 'outcome.json')))
                == outcome, 'actual-producer-receipt-mismatch')
        prep = decode(read_ref(outcome['preparation']))
        # Never insert a late owner receipt into the producer's already frozen
        # upstream prefix. The complete live timeline (and Popen audit guard)
        # includes any account-seal -> producer-entry gap independently.
        require(self.book.append(allocation, outcome['preparation']), 'original-producer-account-exhausted')
        self.book.catch_up('bookkeeping100', self.budget.rows)
        self.progress(operation, outcome['status'],
                      ref(self.case / 'private/owner-producers' / operation / 'outcome.json'))
        if outcome['runtime_unknown'] is True or outcome['status'] == 'UNKNOWN':
            raise Unknown('producer-outcome-unknown')
        if outcome['status'] != 'COMPLETE':
            self.failure_kind = 'known-' + operation + '-' + outcome['status'].lower()
            return False
        self.book.check(allocation)
        self.budget.settle()
        return True

    def phase(self, name):
        # Entry precedes Plan verification exactly as in the original main.
        self.budget.settle(name)
        entry = time.monotonic()
        plan = self.c.Plan(self.plan_path)
        if name == 'native-window':
            context = self.w.preflight(plan)
            job = self.w.NativeWindow(plan, entry)
            with (self.work / (name + '.stdout')).open('x') as out:
                os.fchmod(out.fileno(), 0o600)
                with contextlib.redirect_stdout(out):
                    self.w.execute(plan, job, context)
                    out.flush()
                    os.fsync(out.fileno())
            result = self.c.read(job.folder / 'result.json')
        else:
            job = self.c.Phase(plan, name, entry)
            try:
                function = {'dms': self.f.dms, 'postgres-roundcube': self.f.postgres_roundcube,
                            'historical-certificates': self.f.historical_certificates,
                            'writer-fence': self.t.writer_fence, 'teardown': self.t.teardown}[name]
                value = function(plan, job)
                state = {'writer-fence': 'FENCED', 'teardown': 'STOPPED'}.get(name, 'HELD')
                with (self.work / (name + '.stdout')).open('x') as out:
                    os.fchmod(out.fileno(), 0o600)
                    with contextlib.redirect_stdout(out):
                        result = job.finish(state, value)
                        out.flush()
                        os.fsync(out.fileno())
            except BaseException as exc:
                state = ('UNKNOWN' if isinstance(exc, self.c.Unknown)
                         or (job.started_child is not None and job.started_child.poll() is None)
                         else 'INCOMPLETE' if isinstance(exc, self.c.Incomplete) else 'FAIL')
                with (self.work / (name + '.stdout')).open('x') as out:
                    os.fchmod(out.fileno(), 0o600)
                    with contextlib.redirect_stdout(out):
                        result = job.finish(state, error_type=type(exc).__name__)
                        out.flush()
                        os.fsync(out.fileno())
        if result.get('runtime_unknown') is True or result.get('status') == 'UNKNOWN':
            self.runtime_unknown_seen = True
        # No new action follows a known late return, even if its inner receipt
        # was written just before the original deadline.
        try:
            self.budget.settle('bookkeeping100')
        except Refused:
            if result.get('runtime_unknown') is True or result.get('status') == 'UNKNOWN':
                raise Unknown('unknown-phase-also-exceeded-original-allocation')
            raise
        require(time.monotonic() <= entry + ({'historical-certificates': 280}.get(name,
                    self.c.PHASES[name][0])), 'actual-phase-return-outside-original-window')
        require(result['run_id'] == self.control['run_id'] and result['plan_sha256'] == plan.sha256,
                'original-phase-receipt-identity')
        self.progress(name, result['status'], ref(job.folder / 'result.json'))
        if result['runtime_unknown'] is True or result['status'] == 'UNKNOWN':
            raise Unknown('original-phase-outcome-unknown')
        expected = {'writer-fence': 'FENCED', 'teardown': 'STOPPED'}.get(name, 'HELD')
        if result['status'] != expected:
            self.failure_kind = 'known-' + name + '-' + result['status'].lower()
            return False
        return True

    def foundation_profile(self):
        first = file_bytes(self.plan.dms / 'evidence/cold-start.log')
        second = file_bytes(self.plan.dms / 'evidence/native.log')
        lines = re.findall(rb'(?m)^[ \t]*--- (PASS|FAIL|SKIP): ([^ \n]+) \([0-9.]+s\)$',
                           first + b'\n' + second)
        outcomes = {}
        for state, name in lines:
            name, state = name.decode(), state.decode()
            require(name not in outcomes, 'duplicate-DMS-outcome')
            outcomes[name] = state
        require(outcomes.get('TestDMSNativeReadback') == 'PASS'
                and outcomes.get('TestDMSNativeIntake') == 'PASS', 'original-DMS-top-not-passed')
        expected_skips = {'TestDMSNativeOutbound',
                         'TestDMSNativeIntake/full_native_proof_above_twenty_MiB'}
        require({k for k, v in outcomes.items() if v == 'SKIP'} == expected_skips
                and not any(v == 'FAIL' for v in outcomes.values()), 'original-DMS-profile-differs')
        value = {'schema': 'anas.mail-native-history-DMS-profile/v1', 'purpose': PURPOSE,
                 'run_id': self.plan.run_id, 'addendum_sha256': DMS_PROFILE_SHA256,
                 'actual_outcomes': outcomes, 'expected_actual_skips': sorted(expected_skips),
                 'other_disabled_modes': 'NOT_RUN', 'not_all_foundation_tests_zero_skip': True}
        put(self.plan.private / 'DMS-profile-outcomes.json', value)

    def known_clean_ledger(self):
        """Preserve wrapper index, or exclusively publish only the actual clean prefix."""
        states = self.t.foundation_states(self.plan)
        bound = self.t.resources(self.plan, states)
        ledger = self.plan.private / 'go-executions.json'
        if ledger.exists():
            records, row = self.t.validate_go_records(self.plan, bound)
            return records, row
        actual = []
        for phase in ALL_GO_PHASES:
            a = self.plan.private / (phase + '-intent.json')
            b = self.plan.private / (phase + '-result.json')
            require(a.exists() == b.exists(), 'missing-Go-pair-is-not-clean-failure')
            if a.exists():
                actual.append(phase)
        require(actual == list(GO_PHASES[:len(actual)]) and len(actual) <= 3,
                'unsealed-Go-prefix-or-native-dispatch-refused')
        root = self.plan.private / 'go-commands'
        folders = {p.name for p in root.iterdir()} if root.exists() else set()
        require(folders == set(actual), 'command-without-Go-result-refused')
        if not actual:
            require(self.failure_kind is not None and states, 'actual-foundation-failure-required-for-zero-Go')
            require(not any((self.plan.private / 'owner-producers' / x).exists()
                            for x in GO_PHASES), 'attempted-Go-cannot-be-zero')
        records = [self.g.check_job(self.plan, phase, bound, require_success=False) for phase in actual]
        require(all(r['result']['status'] == 'PASS' for r in records[:-1]), 'continued-after-FAIL')
        if records:
            require(records[-1]['result']['status'] == 'FAIL',
                    'do-not-create-successful-pre-native-or-partial-success-ledger')
        if not actual:
            put(self.work / 'zero-Go-not-started.json',
                {'schema': 'anas.mail-native-history-no-Go-dispatch/v1', 'purpose': PURPOSE,
                 'run_id': self.plan.run_id, 'plan_sha256': self.plan.sha256,
                 'foundation_states': states, 'actual_resource_names': sorted(bound),
                 'actual_Go_intents': [], 'actual_Go_results': [], 'actual_Go_commands': [],
                 'no_Go_record_fabricated': True, 'failure_kind': self.failure_kind})
        value = {'schema': 'anas.mail-native-history-go-executions/v1', 'purpose': PURPOSE,
                 'run_id': self.plan.run_id, 'plan_sha256': self.plan.sha256,
                 'executions': [r['execution_ref'] for r in records]}
        self.c.put(ledger, value)
        return self.t.validate_go_records(self.plan, bound)

    def export_and_wait(self):
        # Every byte transfer, local extraction/hash and acknowledgment uses the
        # one original300 window. No private file is appended after its set freezes.
        self.budget.settle('export')
        started = time.monotonic()
        end = started + EXPORT_SECONDS
        gate(self.deadline, EXPORT_SECONDS, EXPORT_TAIL_SECONDS)
        self.account_ref = self.book.seal()
        paths = self.t.export_paths(self.plan)
        rows = []
        for p in paths:
            require(time.monotonic() < end, 'export300-ended-before-archive')
            mode = stat.S_IMODE(p.lstat().st_mode)
            require(mode in (0o600, 0o644, 0o700), 'export-original-mode')
            row = stream_ref(p, mode, end=end)
            rows.append({**row, 'mode': mode})
        tarpath = self.work / 'pre-teardown-raw.tar.gz'
        with tarpath.open('xb') as output:
            os.fchmod(output.fileno(), 0o600)
            with tarfile.open(fileobj=output, mode='w:gz', format=tarfile.PAX_FORMAT) as archive:
                for p, row in zip(paths, rows):
                    require(time.monotonic() < end, 'export300-ended-during-archive')
                    before = p.lstat()
                    header = archive.gettarinfo(str(p), arcname=p.relative_to('/').as_posix())
                    require(header.isfile() and header.size == row['bytes'], 'export-regular-only')
                    with p.open('rb') as stream:
                        archive.addfile(header, stream)
                    after = p.lstat()
                    require((before.st_dev, before.st_ino, before.st_size, before.st_mtime_ns, before.st_ctime_ns)
                            == (after.st_dev, after.st_ino, after.st_size, after.st_mtime_ns, after.st_ctime_ns),
                            'export-source-changed')
            output.flush()
            os.fsync(output.fileno())
        archive_row = stream_ref(tarpath, maximum=8 << 30, end=end)
        metadata = {'schema': 'anas.mail-native-history-owner-export-offer/v1', 'purpose': PURPOSE,
                    'run_id': self.plan.run_id, 'plan_sha256': self.plan.sha256,
                    'archive': archive_row, 'files': rows, 'original_window_seconds': EXPORT_SECONDS,
                    'guest_started_monotonic_ns': round(started * 1e9),
                    'guest_deadline_monotonic_ns': round(end * 1e9),
                    'clock_domain': boot_id(), 'not_a_cold_backup': True}
        metapath = self.work / 'export-offer.json'
        put(metapath, metadata)
        # Metadata is chunked too; a large exact inventory is not truncated to a frame.
        meta = file_bytes(metapath, maximum=32 << 20)
        self.channel.send({'type': 'export', 'metadata_bytes': len(meta), 'metadata_sha256': digest(meta),
                           'archive_bytes': archive_row['bytes'], 'archive_sha256': archive_row['sha256'],
                           'remaining_export_seconds': end - time.monotonic()}, end)
        for offset in range(0, len(meta), Channel.MAXIMUM):
            self.channel.binary(meta[offset:offset + Channel.MAXIMUM], end)
        with tarpath.open('rb') as source:
            while True:
                block = source.read(Channel.MAXIMUM)
                if not block:
                    break
                self.channel.binary(block, end)
        kind, ack = self.channel.receive(end)
        require(kind == b'J', 'one-actual-export-ack-required')
        exact(ack, {'type', 'run_id', 'plan_sha256', 'archive_sha256', 'archive_bytes',
                    'files_sha256', 'owner_export_receipt_sha256', 'all_regular_bytes_verified'})
        require(ack['type'] == 'export-verified' and ack['run_id'] == self.plan.run_id
                and ack['plan_sha256'] == self.plan.sha256 and ack['archive_sha256'] == archive_row['sha256']
                and ack['archive_bytes'] == archive_row['bytes']
                and ack['files_sha256'] == digest(encoded(rows)) and ack['all_regular_bytes_verified'] is True
                and re.fullmatch('[a-f0-9]{64}', ack['owner_export_receipt_sha256']),
                'actual-export-ack-mismatch')
        require(time.monotonic() < end, 'original-export300-exhausted-before-descriptor')
        descriptor = {'schema': 'anas.mail-native-history-pre-teardown-export/v1', 'purpose': PURPOSE,
                      'run_id': self.plan.run_id, 'plan_sha256': self.plan.sha256,
                      'archive_sha256': archive_row['sha256'], 'archive_bytes': archive_row['bytes'],
                      'sealed_at': now(), 'owner_export_receipt_sha256': ack['owner_export_receipt_sha256'],
                      'files': rows}
        self.c.put(self.plan.private / 'pre-teardown-export.json', descriptor)
        self.t.validate_export(self.plan)
        require(time.monotonic() < end, 'original-export300-finished-late')
        put(self.work / 'export-clock.json',
            {'started_monotonic_ns': round(started * 1e9), 'finished_monotonic_ns': time.monotonic_ns(),
             'original_seconds': 300, 'no_renewal': True, 'ack': ack,
             'actual_export': ref(self.plan.private / 'pre-teardown-export.json')})
        answer = ref(self.plan.private / 'pre-teardown-export.json')
        self.budget.settle('bookkeeping100')
        require(time.monotonic() < end, 'export300-includes-final-fsync-and-return')
        return answer

    def run(self):
        status = 'INSPECTION_REQUIRED'
        close_eligible = False
        ledger_ref = None
        exported = None
        try:
            if not self.producer('plan'):
                raise Refused('plan-not-complete-no-fixture-cleanup-assumed')
            self.plan = self.c.Plan(self.plan_path)
            okay = True
            for name in ('dms', 'postgres-roundcube', 'historical-certificates'):
                if not self.phase(name):
                    okay = False
                    break
            if okay:
                with self.book.segment('bookkeeping100', 'DMS-profile'):
                    self.foundation_profile()
                okay = self.producer('input')
            if okay:
                for name in GO_PHASES:
                    if not self.producer(name):
                        okay = False
                        break
            if okay:
                # No host roundtrip, status query, renewed precheck or new timestamp.
                okay = self.phase('native-window')
                self.compatibility = okay
            with self.book.segment('bookkeeping100', 'known-clean-prefix-validation'):
                records, ledger_ref = self.known_clean_ledger()
            exported = self.export_and_wait()
            if not self.phase('writer-fence'):
                raise Refused('original-writer-fence-not-complete')
            if not self.phase('teardown'):
                raise Refused('original-fixture-teardown-not-complete')
            close_eligible = True
            status = 'COMPATIBILITY_SUBSET_PASS' if self.compatibility else 'KNOWN_CLEAN_FAIL'
        except BaseException as exc:
            self.inspection = True
            status = 'UNKNOWN' if self.runtime_unknown_seen or isinstance(exc, (Unknown, self.c.Unknown)) else 'INSPECTION_REQUIRED'
            self.failure_kind = self.failure_kind or type(exc).__name__
        budget_result = None
        try:
            budget_result = self.budget.snapshot()
            put(self.work / 'actual-budget.json', budget_result)
            self.budget.settle()
        except BaseException as exc:
            self.inspection, close_eligible = True, False
            if status != 'UNKNOWN':
                status = 'INSPECTION_REQUIRED'
            self.failure_kind = self.failure_kind or type(exc).__name__
        final = {'schema': 'anas.mail-native-history-owner-result/v1', 'purpose': PURPOSE,
                 'run_id': self.control['run_id'], 'scope': self.control['scope'],
                 'hard_deadline_unix': self.deadline, 'status': status,
                 'compatibility_subset_passed': self.compatibility and close_eligible,
                 'whole_T080_passed': False, 'fixture_stopped': close_eligible,
                 'normal_scope_close_required': close_eligible,
                 'normal_scope_close_seconds': 1945, 'post_release_seconds': 450,
                 'runtime_unknown': status == 'UNKNOWN', 'owner_inspection_required': self.inspection,
                 'failure_kind': self.failure_kind, 'actual_events': self.events,
                 'final_go_ledger': ledger_ref, 'sealed_raw_export': exported,
                  'accounts_before_export': self.account_ref,
                  'actual_budget': budget_result,
                 'fixed_pre_native60_not_renewed': True, 'no_signals_or_replay': True,
                 'finished_at': now(), 'finished_monotonic_ns': time.monotonic_ns()}
        put(self.work / 'result.json', final)
        self.budget.settle()
        self.channel.send({'type': 'result', 'result': final,
                           'result_ref': ref(self.work / 'result.json')},
                           min(time.monotonic() + max(0, self.deadline - time.time() - CLOSE_SECONDS),
                               time.monotonic() + max(0, 100 - self.budget.used['bookkeeping100'])))
        self.budget.settle()
        put(self.work / 'return-budget.json', self.budget.snapshot())
        self.budget.settle()
        seal = {'type': 'return-sealed', 'run_id': self.control['run_id'],
                'result_sha256': ref(self.work / 'result.json')['sha256'],
                'budget_ref': ref(self.work / 'return-budget.json'),
                'actual_budget': self.budget.snapshot()}
        self.channel.send(seal, min(time.monotonic() + max(0, self.deadline - time.time() - CLOSE_SECONDS),
                                    time.monotonic() + max(0, 100 - self.budget.used['bookkeeping100'])))
        self.budget.settle()
        return 0 if close_eligible else 2


def main():
    entry_ns, entry_wall = time.monotonic_ns(), now()
    os.umask(0o077)
    p = argparse.ArgumentParser(description=__doc__)
    p.add_argument('--control', type=Path, required=True)
    p.add_argument('--control-sha256', required=True)
    args = p.parse_args()
    require(FINAL_INPUTS_FROZEN is True and sys.platform == 'linux',
            'unbound-or-nonlinux-orchestration-refused')
    control, scope, staged, case = validate_control(args.control, args.control_sha256)
    stage = read(staged / 'actual-stage.json')
    exact(stage, {'schema', 'purpose', 'run_id', 'control_sha256', 'host_stage_seconds',
                  'guest_handoff_monotonic_ns', 'clock_domain'})
    require(stage['schema'] == 'anas.mail-native-history-actual-stage/v1'
            and stage['purpose'] == PURPOSE and stage['run_id'] == control['run_id']
            and stage['control_sha256'] == args.control_sha256 and stage['clock_domain'] == boot_id(),
            'actual-staging-receipt-required')
    budget = ActualBudget(entry_ns, stage['host_stage_seconds'], stage['guest_handoff_monotonic_ns'])
    gate(control['hard_deadline_unix'], FULL_SECONDS - 180)
    work = scope / 'native-owner-orchestration/r1'
    ensure_private(work.parent)
    private_directory(work, True)
    identity = birth(os.getpid())
    require(identity is not None, 'actual-orchestration-birth-required')
    put(work / 'identity.json', identity)
    channel = Channel(sys.stdin.fileno(), sys.stdout.fileno())
    channel.send({'type': 'started', 'run_id': control['run_id'], 'scope': control['scope'],
                  'control_sha256': args.control_sha256, 'identity': identity,
                  'hard_deadline_unix': control['hard_deadline_unix']},
                 time.monotonic() + max(0, control['hard_deadline_unix'] - time.time()))
    modules = load_runtime(control)
    private = stage_private_inputs(control, staged, case, modules[3], entry_ns)
    book = AccountBook(private, work, control['run_id'])
    book.timeline = budget
    upstream = book.account('stage180')
    modules[1].validate_binding(Path(control['producer_binding']['path']))
    require(book.charge('stage180', 'private-stage-and-identity', entry_ns, entry_wall, upstream),
            'complete-original-stage180-exhausted')
    budget.settle('bookkeeping100')
    owner = GuestOwner(control, scope, case, work, modules, channel, book, budget)
    return owner.run()


if __name__ == '__main__':
    try:
        raise SystemExit(main())
    except BaseException as error:
        # Only error type is public. Never render private input or Secret values.
        if isinstance(error, SystemExit):
            raise
        print(json.dumps({'owner_inspection_required': True, 'error_type': type(error).__name__,
                          'remote_operation_replayed': False}), file=sys.stderr, flush=True)
        raise SystemExit(2)

