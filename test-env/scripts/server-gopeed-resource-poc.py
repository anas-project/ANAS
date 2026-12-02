#!/usr/bin/env python3
"""Two real Gopeed instances; bounded load, isolated cgroups, Docker read-only."""
# TEST_CASES: GPRES-T-001, GPLAYOUT-T-001
import argparse
import base64
import fcntl
import hashlib
import http.client
import json
import os
from pathlib import Path
import secrets
import signal
import socket
import statistics
import subprocess
import sys
import time


def private(path, value):
    path.write_text(json.dumps(value, indent=2))
    path.chmod(0o600)


def cmd(argv, **kwargs):
    return subprocess.run(list(map(str, argv)), capture_output=True, check=True, timeout=30, **kwargs).stdout.decode()


def sha(path):
    h = hashlib.sha256()
    with path.open('rb') as f:
        for b in iter(lambda: f.read(1 << 20), b''):
            h.update(b)
    return h.hexdigest()


def enc(v):
    if isinstance(v, int):
        return b'i' + str(v).encode() + b'e'
    if isinstance(v, str):
        v = v.encode()
    if isinstance(v, bytes):
        return str(len(v)).encode() + b':' + v
    return b'd' + b''.join(enc(k) + enc(x) for k, x in sorted(v.items())) + b'e'


def docker_snapshot():
    # Never add Docker mutations to this harness.
    ids = cmd(['docker', 'ps', '-aq']).split()
    rows = json.loads(cmd(['docker', 'inspect', *ids])) if ids else []
    return sorted([{'id': x['Id'], 'image': x['Image'], 'name': x['Name'],
                    'started': x['State']['StartedAt'], 'restarts': x['RestartCount']}
                   for x in rows], key=lambda x: x['id'])


def kv(path):
    result = {}
    for line in path.read_text().splitlines():
        if ':' in line:
            k, v = line.split(':', 1)
            try:
                result[k] = int(v.strip().split()[0])
            except (ValueError, IndexError):
                pass
    return result


class UnixConnection(http.client.HTTPConnection):
    def __init__(self, path):
        super().__init__('localhost', timeout=15)
        self.path = str(path)

    def connect(self):
        self.sock = socket.socket(socket.AF_UNIX)
        self.sock.settimeout(self.timeout)
        self.sock.connect(self.path)


def worker(root, who, role):
    info = json.loads((root / who / 'ns-info.json').read_text())
    pid = info['child-pid']
    netfd = os.open(f'/proc/{pid}/ns/net', os.O_RDONLY)
    owner = fcntl.ioctl(netfd, 0xb701)  # NS_GET_USERNS; same ownership method as isolation PoC.
    if role == 'gopeed':
        argv = ['/gopeed', '-c', '/config.json']
    elif role == 'fixture':
        argv = ['/usr/bin/python3', '/peer.py', 'serve', '/fixture']
    elif role == 'leecher':
        argv = ['/usr/bin/python3', '/peer.py', 'leech', '/fixture', 'bt.bin']
    else:
        raise ValueError('unknown owned worker role')
    try:
        p = subprocess.run(['nsenter', f'--user=/proc/self/fd/{owner}', '--preserve-credentials',
                            f'--mount=/proc/{pid}/ns/mnt', f'--net=/proc/{pid}/ns/net',
                            f'--pid=/proc/{pid}/ns/pid', '--', 'nsenter', '--user=/proc/1/ns/user',
                            '--preserve-credentials', '--', *argv], pass_fds=(owner,))
        raise SystemExit(p.returncode)
    finally:
        os.close(owner)
        os.close(netfd)


class Bench:
    def __init__(self, args):
        self.args, self.root = args, Path(args.workspace).resolve()
        if self.root.parent != Path.home() or not self.root.name.startswith('anas-gopeed-resource-test-'):
            raise ValueError('fresh owned home-directory workspace required')
        self.ev = self.root / 'evidence'
        self.ev.mkdir(mode=0o700, exist_ok=True)
        self.units, self.holders, self.cg, self.pids = [], {}, {}, {}
        self.report = {'status': 'running', 'phases': {}, 'workload': {}, 'started': time.time()}
        self.tick = os.sysconf('SC_CLK_TCK')
        self.before = None
        self.prefix = 'anas-gpres-' + self.root.name.rsplit('-', 1)[-1]

    def save(self):
        private(self.ev / 'result.json', self.report)

    def log(self, message):
        print(time.strftime('%Y-%m-%dT%H:%M:%SZ', time.gmtime()), message, flush=True)
        self.save()

    def guard(self):
        available = kv(Path('/proc/meminfo'))['MemAvailable'] * 1024
        disk = os.statvfs(self.root)
        if available < 768 * (1 << 20) or disk.f_bavail * disk.f_frsize < 2 * (1 << 30):
            raise RuntimeError('host memory/disk guard reached; stopping owned load')

    def scope(self, who, role):
        name = f'{self.prefix}-{who}-{role}.scope'
        self.units.append(name)
        log = (self.ev / f'{who}-{role}.log').open('wb')
        p = subprocess.Popen(['systemd-run', '--user', '--scope', '--unit=' + name,
                              '-p', 'MemoryAccounting=yes', '-p', 'CPUAccounting=yes', '-p', 'IOAccounting=yes',
                              '-p', 'MemoryMax=' + ('768M' if role == 'gopeed' else '128M'),
                              '-p', 'MemorySwapMax=0', '-p', 'TasksMax=128',
                              '/usr/bin/python3', str(Path(__file__).resolve()), '--workspace', str(self.root),
                              'worker', who, role], stdin=subprocess.DEVNULL, stdout=log, stderr=log,
                             start_new_session=True)
        log.close()
        if role == 'gopeed':
            for _ in range(60):
                try:
                    c = cmd(['systemctl', '--user', 'show', name, '-p', 'ControlGroup', '--value']).strip()
                    cg = Path('/sys/fs/cgroup' + c)
                    for raw in (cg / 'cgroup.procs').read_text().split():
                        proc = Path('/proc') / raw
                        if (proc / 'cmdline').read_bytes().split(b'\0')[0] == b'/gopeed':
                            self.cg[who], self.pids[who] = cg, int(raw)
                            return p
                except (FileNotFoundError, subprocess.CalledProcessError):
                    pass
                time.sleep(.2)
            raise RuntimeError('Gopeed cgroup/process did not become ready: ' + name)
        return p

    def api(self, who, path, method='GET', body=None):
        c = UnixConnection(self.root / who / 'ipc/api.sock')
        headers = {'X-Api-Token': self.tokens[who], 'Content-Type': 'application/json'}
        try:
            c.request(method, '/api/v1/' + path, json.dumps(body) if body is not None else None, headers)
            r = c.getresponse()
            data = json.loads(r.read())
            if r.status != 200 or data.get('code') != 0:
                raise RuntimeError('Gopeed API rejected ' + path + ': ' + repr(data)[:500])
            return data['data']
        finally:
            c.close()

    def prepare(self):
        self.guard()
        assert not (self.root / 'alice').exists(), 'fresh application state required'
        self.before = docker_snapshot()
        private(self.ev / 'docker-before.json', self.before)
        old = Path(self.args.artifacts)
        binary = old / 'inputs/gopeed-web-v1.9.3-linux-amd64/gopeed'
        bwrap = old / 'tools/usr/bin/bwrap'
        assert sha(binary) == '8a581d66d1420f9cd188a0cfe1324e26bbaf3270aa251e08158deb685066f208'
        self.report['environment'] = {
            'uname': cmd(['uname', '-a']).strip(), 'cpu': cmd(['lscpu']), 'memory_initial_kib': kv(Path('/proc/meminfo')),
            'filesystem': cmd(['df', '-T', str(self.root)]), 'lsblk': cmd(['lsblk', '-o', 'NAME,MAJ:MIN,TYPE,SIZE,ROTA,MOUNTPOINT']),
            'gopeed_sha256': sha(binary), 'driver_sha256': sha(Path(__file__).resolve()),
            'peer_sha256': sha(self.root / 'peer.py'), 'bwrap_sha256': sha(bwrap),
            'docker_count': len(self.before), 'memory_limit_each_mib': 768, 'swap_limit_each': 0,
            'cpu_quota': 'none', 'source_network': 'independent loopback namespaces; no public peers',
            'measurement': 'separate cgroup for each Gopeed; fixture and leecher excluded from Gopeed metrics'}
        fixture = self.root / 'fixture'
        fixture.mkdir(mode=0o700)
        size, piece, rate = self.args.size_mib << 20, 256 << 10, self.args.rate_mib << 20
        block = hashlib.sha256(b'ANAS Gopeed resource experiment v1').digest() * (piece // 32)
        hashes, digest = [], hashlib.sha256()
        with (fixture / 'payload.bin').open('wb') as f:
            for _ in range(size // piece):
                f.write(block)
                hashes.append(hashlib.sha1(block).digest())
                digest.update(block)
            f.flush()
            os.fsync(f.fileno())
        cfg = {'size': size, 'piece': piece, 'rate': rate, 'sha256': digest.hexdigest(), 'torrents': {}}
        for name in ['bt.bin', 'mixed-bt.bin']:
            info = {'name': name, 'length': size, 'piece length': piece, 'pieces': b''.join(hashes), 'private': 1}
            torrent = enc({'announce': 'http://source:8080/announce', 'info': info})
            (fixture / (name + '.torrent')).write_bytes(torrent)
            cfg['torrents'][hashlib.sha1(enc(info)).hexdigest()] = name
        private(fixture / 'fixture.json', cfg)
        self.report['workload'] = cfg
        self.tokens = {w: secrets.token_hex(32) for w in ['alice', 'bob']}
        private(self.root / 'secrets.json', self.tokens)
        for who in ['alice', 'bob']:
            home = self.root / who
            for n in ['', 'state', 'downloads', 'ipc']:
                (home / n).mkdir(mode=0o700, exist_ok=True)
            (home / 'hosts').write_text('127.0.0.1 localhost source\n')
            private(home / 'config.json', {'address': '127.0.0.1', 'port': 9999,
                    'apiToken': self.tokens[who], 'storageDir': '/state', 'whiteDownloadDirs': ['/downloads'],
                    'downloadConfig': {'downloadDir': '/downloads', 'maxRunning': 2}})
            args = [str(bwrap), '--unshare-user', '--uid', '1000', '--gid', '1000', '--unshare-pid',
                    '--unshare-net', '--unshare-ipc', '--unshare-uts', '--hostname', 'gpres-' + who,
                    '--ro-bind', '/usr', '/usr', '--ro-bind', '/bin', '/bin', '--ro-bind', '/lib', '/lib',
                    '--ro-bind', '/lib64', '/lib64', '--proc', '/proc', '--dev', '/dev', '--tmpfs', '/tmp',
                    '--dir', '/etc', '--ro-bind', str(home / 'hosts'), '/etc/hosts',
                    '--ro-bind', str(binary), '/gopeed', '--ro-bind', str(self.root / 'peer.py'), '/peer.py',
                    '--ro-bind', str(fixture), '/fixture', '--ro-bind', str(home / 'config.json'), '/config.json',
                    '--bind', str(home / 'state'), '/state', '--bind', str(home / 'downloads'), '/downloads',
                    '--bind', str(home / 'ipc'), '/ipc', '--setenv', 'HOME', '/state', '--chdir', '/state',
                    '--remount-ro', '/']
            log = (self.ev / (who + '-namespace.log')).open('wb')
            with (home / 'ns-info.json').open('wb') as info:
                p = subprocess.Popen(args + ['--info-fd', str(info.fileno()), '/bin/sleep', '1800'],
                                     pass_fds=(info.fileno(),), stdin=subprocess.DEVNULL,
                                     stdout=log, stderr=log, start_new_session=True)
            log.close()
            self.holders[who] = {'pid': p.pid, 'start': self.proc_stat(p.pid)['start']}
            for _ in range(50):
                try:
                    if json.loads((home / 'ns-info.json').read_text()).get('child-pid'):
                        break
                except json.JSONDecodeError:
                    pass
                time.sleep(.1)
            self.scope(who, 'fixture')
            self.scope(who, 'gopeed')
            for _ in range(60):
                try:
                    if self.api(who, 'info')['version'] == '1.9.3':
                        break
                except (OSError, ValueError):
                    pass
                time.sleep(.25)
            else:
                raise RuntimeError('API not ready')
            config = self.api(who, 'config')
            config['protocolConfig']['http']['connections'] = 4
            config['protocolConfig']['bt'].update({'listenPort': 6882, 'seedKeep': True})
            # Preserve the complete protocol map: partial replacement crashes upstream v1.9.3.
            self.api(who, 'config', 'PUT', config)
            private(self.ev / (who + '-effective-config.json'), config)
        self.report['processes'] = {'gopeed': self.pids, 'cgroups': {w: str(c) for w, c in self.cg.items()},
                                    'holders': self.holders, 'units': self.units}
        self.log('READY two independent Gopeed instances')

    def proc_stat(self, pid):
        s = Path(f'/proc/{pid}/stat').read_text().rsplit(')', 1)[1].split()
        return {'cpu_seconds': (int(s[11]) + int(s[12])) / self.tick, 'start': s[19]}

    def allocation(self, directory):
        files = [p.stat() for p in directory.rglob('*') if p.is_file()]
        return {'logical_bytes': sum(p.st_size for p in files), 'allocated_bytes': sum(p.st_blocks * 512 for p in files), 'files': len(files)}

    def sample(self, phase):
        self.guard()
        row = {'phase': phase, 'time': time.time(), 'mono': time.monotonic(), 'users': {}}
        for who, pid in self.pids.items():
            proc, cg = Path('/proc') / str(pid), self.cg[who]
            smaps = kv(proc / 'smaps_rollup')
            status = kv(proc / 'status')
            memory = {x.split()[0]: int(x.split()[1]) for x in (cg / 'memory.stat').read_text().splitlines()}
            cpu = {x.split()[0]: int(x.split()[1]) for x in (cg / 'cpu.stat').read_text().splitlines()}
            row['users'][who] = {**self.proc_stat(pid), 'rss_kib': smaps['Rss'], 'pss_kib': smaps['Pss'],
                    'private_kib': smaps.get('Private_Clean', 0) + smaps.get('Private_Dirty', 0),
                    'rss_hwm_kib': status['VmHWM'], 'swap_kib': status.get('VmSwap', 0),
                    'threads': status['Threads'], 'fds': len(list((proc / 'fd').iterdir())),
                    'io': kv(proc / 'io'), 'cgroup_bytes': int((cg / 'memory.current').read_text()),
                    'cgroup_memory': memory, 'cgroup_cpu': cpu,
                    'memory_events': (cg / 'memory.events').read_text(),
                    'io_stat': (cg / 'io.stat').read_text() if (cg / 'io.stat').exists() else None}
        row['host'] = {'mem_kib': kv(Path('/proc/meminfo')), 'load': Path('/proc/loadavg').read_text(),
                       'cpu_stat': Path('/proc/stat').read_text().splitlines()[0],
                       'diskstats': Path('/proc/diskstats').read_text()}
        with (self.ev / 'samples.jsonl').open('a') as f:
            f.write(json.dumps(row) + '\n')
        return row

    def phase(self, name, seconds=None, work=None, finished=None, timeout=210):
        self.log('START ' + name)
        disk_before = {w: {n: self.allocation(self.root / w / n) for n in ['state', 'downloads']} for w in self.pids}
        rows = [self.sample(name)]
        if work:
            work()
        start = time.monotonic()
        completed_at = None
        while True:
            if time.monotonic() - start > timeout:
                raise TimeoutError('phase did not complete: ' + name)
            time.sleep(1)
            rows.append(self.sample(name))
            if seconds is not None and time.monotonic() - start >= seconds:
                break
            if finished and finished():
                if completed_at is None:
                    completed_at = time.monotonic()
                # Let only these test files reach storage; never global sync/drop_caches.
                if time.monotonic() - completed_at >= 5:
                    break
        elapsed = rows[-1]['mono'] - rows[0]['mono']
        out = {'seconds': elapsed, 'samples': len(rows), 'users': {}, 'disk_before': disk_before,
               'disk_after': {w: {n: self.allocation(self.root / w / n) for n in ['state', 'downloads']} for w in self.pids}}
        for who in self.pids:
            samples = [r['users'][who] for r in rows]
            first, last = samples[0], samples[-1]
            cpu = [(b['cpu_seconds'] - a['cpu_seconds']) / (rb['mono'] - ra['mono']) * 100
                   for ra, rb, a, b in zip(rows, rows[1:], samples, samples[1:])]
            out['users'][who] = {'cpu_mean_pct_one_core': (last['cpu_seconds'] - first['cpu_seconds']) / elapsed * 100,
                    'cpu_peak_1s_pct_one_core': max(cpu),
                    'io_delta': {k: last['io'][k] - first['io'][k] for k in first['io']},
                    'memory_events_end': last['memory_events']}
            for key in ['rss_kib', 'pss_kib', 'private_kib', 'cgroup_bytes', 'threads', 'fds']:
                values = [s[key] for s in samples]
                out['users'][who][key] = {'mean': statistics.mean(values), 'peak': max(values), 'end': values[-1]}
            for key in ['anon', 'file', 'kernel_stack', 'pagetables', 'sock', 'slab']:
                values = [s['cgroup_memory'].get(key, 0) for s in samples]
                out['users'][who]['cgroup_' + key] = {'mean': statistics.mean(values), 'peak': max(values), 'end': values[-1]}
        out['pair_rss_peak_kib'] = max(sum(r['users'][w]['rss_kib'] for w in self.pids) for r in rows)
        out['pair_cgroup_peak_bytes'] = max(sum(r['users'][w]['cgroup_bytes'] for w in self.pids) for r in rows)
        self.report['phases'][name] = out
        self.log('DONE ' + name)

    def create(self, who, kind):
        if kind.endswith('bt.bin'):
            u = 'data:application/x-bittorrent;base64,' + base64.b64encode((self.root / 'fixture' / (kind + '.torrent')).read_bytes()).decode()
        else:
            u = 'http://source:8080/payload?task=' + kind
        tid = self.api(who, 'tasks', 'POST', {'req': {'url': u}, 'opts': {'path': '/downloads', 'name': kind}})
        self.ids.setdefault(who, {})[kind] = tid

    def completed(self, kinds):
        all_done = True
        for who in self.pids:
            for kind in kinds:
                task = self.api(who, 'tasks/' + self.ids[who][kind])
                if task['status'] == 'error':
                    raise RuntimeError('task failed: ' + repr(task)[:1000])
                if task['status'] != 'done':
                    all_done = False
        return all_done

    def verify(self, kinds):
        for who in self.pids:
            for kind in kinds:
                path = self.root / who / 'downloads' / kind
                assert path.stat().st_size == self.report['workload']['size']
                assert sha(path) == self.report['workload']['sha256']
                with path.open('rb') as f:
                    os.fsync(f.fileno())
        self.report.setdefault('verified_files', []).extend([who + '/' + kind for who in self.pids for kind in kinds])

    def run(self):
        self.prepare()
        self.ids = {}
        time.sleep(10)
        self.phase('idle_empty', seconds=60)
        for phase, kinds in [('http_concurrent', ['http.bin']), ('bt_concurrent', ['bt.bin']),
                             ('http_bt_mixed', ['mixed-http.bin', 'mixed-bt.bin'])]:
            def work(kinds=kinds):
                for who in self.pids:
                    for kind in kinds:
                        self.create(who, kind)
            self.phase(phase, work=work, finished=lambda kinds=kinds: self.completed(kinds))
            self.verify(kinds)
            private(self.ev / 'task-ids.json', self.ids)
        self.phase('seeding_upload', work=lambda: [self.scope(w, 'leecher') for w in self.pids],
                   finished=lambda: all((self.root / w / 'ipc/leech-result.json').exists() for w in self.pids))
        for who in self.pids:
            result = json.loads((self.root / who / 'ipc/leech-result.json').read_text())
            assert result['verified'] and result['bytes'] == self.report['workload']['size']
            self.report.setdefault('leecher_results', {})[who] = result
            stats = self.api(who, 'tasks/' + self.ids[who]['bt.bin'] + '/stats')
            private(self.ev / (who + '-bt-stats.json'), stats)
        self.phase('idle_with_bt_history', seconds=60)
        self.report['status'] = 'passed'
        self.report['finished'] = time.time()
        self.save()

    def cleanup(self):
        errors = []
        for unit in reversed(self.units):
            if not unit.startswith(self.prefix + '-'):
                raise RuntimeError('refusing foreign unit')
            subprocess.run(['systemctl', '--user', 'stop', unit], capture_output=True, timeout=20)
        for who, identity in self.holders.items():
            pid = identity['pid']
            try:
                if self.proc_stat(pid)['start'] == identity['start']:
                    os.killpg(pid, signal.SIGTERM)
            except ProcessLookupError:
                pass
            except FileNotFoundError:
                pass
        time.sleep(1)
        for who, pid in self.pids.items():
            if Path(f'/proc/{pid}').exists():
                errors.append('Gopeed remains: ' + who)
        after = docker_snapshot()
        private(self.ev / 'docker-after.json', after)
        if self.before is not None and after != self.before:
            errors.append('existing Docker baseline changed (no Docker mutation was issued)')
        self.report['cleanup'] = {'errors': errors, 'units': self.units, 'docker_unchanged': after == self.before,
                                  'ended': time.time()}
        if errors:
            self.report['status'] = 'failed'
        self.save()
        if errors:
            raise RuntimeError('; '.join(errors))


def main():
    p = argparse.ArgumentParser()
    p.add_argument('--workspace', required=True)
    p.add_argument('--artifacts', default='/home/whl/anas-gopeed-process-test-20261103-c5c778')
    p.add_argument('--size-mib', type=int, default=128)
    p.add_argument('--rate-mib', type=int, default=2)
    p.add_argument('action', choices=['run', 'worker'])
    p.add_argument('who', nargs='?')
    p.add_argument('role', nargs='?')
    args = p.parse_args()
    root = Path(args.workspace).resolve()
    if args.action == 'worker':
        worker(root, args.who, args.role)
        return
    if not 64 <= args.size_mib <= 256 or not 1 <= args.rate_mib <= 4:
        p.error('bounded size/rate required')
    bench = Bench(args)
    try:
        bench.run()
    except BaseException as e:
        bench.report['status'] = 'failed'
        bench.report['error'] = repr(e)
        bench.log('FAILED ' + repr(e))
        raise
    finally:
        bench.cleanup()


if __name__ == '__main__':
    main()
