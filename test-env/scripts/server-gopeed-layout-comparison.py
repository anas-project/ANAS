#!/usr/bin/env python3
"""ABBA comparison: 4 x 1 BT versus 1 x 4 BT, same aggregate budgets."""
# TEST_CASES: GPLAYOUT-T-001
import argparse
import base64
import importlib.util
import json
import os
from pathlib import Path
import secrets
import subprocess
import sys
import time

spec = importlib.util.spec_from_file_location('resource_base', Path(__file__).with_name('resource-base.py') if
        Path(__file__).with_name('resource-base.py').exists() else Path(__file__).with_name('server-gopeed-resource-poc.py'))
base = importlib.util.module_from_spec(spec)
spec.loader.exec_module(base)


def enter(root, who, role):
    cfg = json.loads((root / 'trial.json').read_text())
    if role == 'gopeed':
        os.sched_setaffinity(0, cfg['cpu_set'])
    else:
        os.sched_setaffinity(0, cfg['source_cpu_set'])
    if role.startswith('source'):
        # Reuse namespace entry, but select the bounded source invocation.
        import fcntl
        info = json.loads((root / who / 'ns-info.json').read_text())
        pid = info['child-pid']
        netfd = os.open(f'/proc/{pid}/ns/net', os.O_RDONLY)
        owner = fcntl.ioctl(netfd, 0xb701)
        index = int(role.removeprefix('source'))
        relay = '1' if cfg['layout'] == 'four' or index == 0 else '0'
        try:
            p = subprocess.run(['nsenter', f'--user=/proc/self/fd/{owner}', '--preserve-credentials',
                   f'--mount=/proc/{pid}/ns/mnt', f'--net=/proc/{pid}/ns/net', f'--pid=/proc/{pid}/ns/pid',
                   '--', 'nsenter', '--user=/proc/1/ns/user', '--preserve-credentials', '--',
                   '/usr/bin/python3', '/peer.py', 'serve', '/fixture', str(index), relay], pass_fds=(owner,))
            raise SystemExit(p.returncode)
        finally:
            os.close(owner)
            os.close(netfd)
    base.worker(root, who, role)


class Trial(base.Bench):
    def __init__(self, controller, label, layout):
        self.controller, self.label, self.layout = controller, label, layout
        root = controller.root.parent / ('anas-gopeed-resource-test-' + controller.root.name.rsplit('-', 1)[-1] + label)
        root.mkdir(mode=0o700)
        args = argparse.Namespace(workspace=str(root), artifacts=controller.args.artifacts)
        super().__init__(args)
        self.prefix = controller.prefix + '-' + label
        self.names = ['user0', 'user1', 'user2', 'user3'] if layout == 'four' else ['one']
        self.assign = {i: self.names[i] if layout == 'four' else 'one' for i in range(4)}
        self.fixture = controller.root / 'fixture'
        self.fixture_config = json.loads((self.fixture / 'fixture.json').read_text())
        self.ids, self.task_rows = {}, []
        self.report.update({'label': label, 'layout': layout, 'workload': self.fixture_config})

    def scope(self, who, role):
        name = f'{self.prefix}-{who}-{role}.scope'
        self.units.append(name)
        limit = (384 if self.layout == 'four' else 1536) if role == 'gopeed' else 128
        tasks = (64 if self.layout == 'four' else 256) if role == 'gopeed' else 128
        log = (self.ev / f'{who}-{role}.log').open('wb')
        proc = subprocess.Popen(['systemd-run', '--user', '--scope', '--unit=' + name,
                   '-p', 'MemoryAccounting=yes', '-p', 'CPUAccounting=yes', '-p', 'IOAccounting=yes',
                   '-p', f'MemoryMax={limit}M', '-p', 'MemorySwapMax=0', '-p', f'TasksMax={tasks}',
                   '/usr/bin/python3', str(self.controller.root / 'driver.py'), '--workspace', str(self.root),
                   'worker', who, role], stdin=subprocess.DEVNULL, stdout=log, stderr=log, start_new_session=True)
        log.close()
        if role == 'gopeed':
            for _ in range(60):
                try:
                    path = base.cmd(['systemctl', '--user', 'show', name, '-p', 'ControlGroup', '--value']).strip()
                    cg = Path('/sys/fs/cgroup' + path)
                    for raw in (cg / 'cgroup.procs').read_text().split():
                        if Path('/proc', raw, 'cmdline').read_bytes().split(b'\0')[0] == b'/gopeed':
                            self.cg[who], self.pids[who] = cg, int(raw)
                            assert int((cg / 'memory.max').read_text()) == limit << 20
                            assert (cg / 'memory.swap.max').read_text().strip() == '0'
                            assert int((cg / 'pids.max').read_text()) == tasks
                            assert sorted(os.sched_getaffinity(int(raw))) == self.controller.cpu_set
                            return proc
                except (FileNotFoundError, subprocess.CalledProcessError):
                    pass
                time.sleep(.2)
            raise RuntimeError('Gopeed did not become ready: ' + name)
        return proc

    def fixture_request(self, index, action, method='GET'):
        c = base.UnixConnection(self.root / self.assign[index] / 'ipc/api.sock')
        try:
            c.request(method, f'/fixture/{index}/{action}')
            r = c.getresponse()
            assert r.status == 200
            return json.loads(r.read())
        finally:
            c.close()

    def prepare(self):
        self.guard()
        self.before = base.docker_snapshot()
        base.private(self.ev / 'docker-before.json', self.before)
        base.private(self.root / 'trial.json', {'layout': self.layout, 'cpu_set': self.controller.cpu_set,
                    'source_cpu_set': self.controller.source_cpu_set})
        binary = Path(self.args.artifacts) / 'inputs/gopeed-web-v1.9.3-linux-amd64/gopeed'
        bwrap = Path(self.args.artifacts) / 'tools/usr/bin/bwrap'
        self.tokens = {w: secrets.token_hex(32) for w in self.names}
        base.private(self.root / 'secrets.json', self.tokens)
        for who in self.names:
            home = self.root / who
            for n in ['', 'state', 'downloads', 'ipc']:
                (home / n).mkdir(mode=0o700, exist_ok=True)
            (home / 'hosts').write_text('127.0.0.1 localhost source\n')
            base.private(home / 'config.json', {'address': '127.0.0.1', 'port': 9999,
                'apiToken': self.tokens[who], 'storageDir': '/state', 'whiteDownloadDirs': ['/downloads'],
                'downloadConfig': {'downloadDir': '/downloads', 'maxRunning': 1 if self.layout == 'four' else 4}})
            args = [str(bwrap), '--unshare-user', '--uid', '1000', '--gid', '1000', '--unshare-pid',
                '--unshare-net', '--unshare-ipc', '--unshare-uts', '--hostname', 'gplay-' + who,
                '--ro-bind', '/usr', '/usr', '--ro-bind', '/bin', '/bin', '--ro-bind', '/lib', '/lib',
                '--ro-bind', '/lib64', '/lib64', '--proc', '/proc', '--dev', '/dev', '--tmpfs', '/tmp',
                '--dir', '/etc', '--ro-bind', str(home / 'hosts'), '/etc/hosts', '--ro-bind', str(binary), '/gopeed',
                '--ro-bind', str(self.controller.root / 'peer.py'), '/peer.py',
                '--ro-bind', str(self.controller.root / 'wire.py'), '/wire.py', '--ro-bind', str(self.fixture), '/fixture',
                '--ro-bind', str(home / 'config.json'), '/config.json', '--bind', str(home / 'state'), '/state',
                '--bind', str(home / 'downloads'), '/downloads', '--bind', str(home / 'ipc'), '/ipc',
                '--setenv', 'HOME', '/state', '--setenv', 'GOMAXPROCS', '2', '--chdir', '/state', '--remount-ro', '/']
            log = (self.ev / (who + '-namespace.log')).open('wb')
            with (home / 'ns-info.json').open('wb') as info:
                p = subprocess.Popen(args + ['--info-fd', str(info.fileno()), '/bin/sleep', '2400'],
                        pass_fds=(info.fileno(),), stdin=subprocess.DEVNULL, stdout=log, stderr=log, start_new_session=True)
            log.close()
            self.holders[who] = {'pid': p.pid, 'start': self.proc_stat(p.pid)['start']}
            for _ in range(60):
                try:
                    if json.loads((home / 'ns-info.json').read_text()).get('child-pid'):
                        break
                except json.JSONDecodeError:
                    pass
                time.sleep(.1)
            for index in range(4):
                if self.assign[index] == who:
                    self.scope(who, 'source' + str(index))
            self.scope(who, 'gopeed')
            for _ in range(80):
                try:
                    if self.api(who, 'info')['version'] == '1.9.3':
                        break
                except (OSError, ValueError):
                    pass
                time.sleep(.2)
            else:
                raise RuntimeError('API not ready')
            config = self.api(who, 'config')
            config['protocolConfig']['bt'].update({'listenPort': 16890, 'seedKeep': True})
            self.api(who, 'config', 'PUT', config)
            base.private(self.ev / (who + '-effective-config.json'), config)
        for index in range(4):
            for _ in range(80):
                try:
                    self.fixture_request(index, 'stats')
                    break
                except (OSError, ValueError):
                    time.sleep(.2)
            else:
                raise RuntimeError('source not ready')
        self.report['processes'] = {'gopeed': self.pids, 'holders': self.holders, 'units': self.units,
                                   'cgroups': {w: str(c) for w, c in self.cg.items()}}
        self.report['limits'] = {'aggregate_memory_mib': 1536, 'aggregate_tasks_max': 256,
                                'cpu_set': self.controller.cpu_set, 'source_cpu_set': self.controller.source_cpu_set,
                                'cpu_control': 'shared two-CPU affinity, not cgroup CPUQuota', 'GOMAXPROCS': 2,
                                'memory_max_bytes': {w: int((c / 'memory.max').read_text()) for w, c in self.cg.items()},
                                'pids_max': {w: int((c / 'pids.max').read_text()) for w, c in self.cg.items()}}
        self.log('READY ' + self.label + ' layout=' + self.layout)

    def tasks(self):
        rows = []
        for index, tid in self.ids.items():
            task = self.api(self.assign[index], 'tasks/' + tid)
            assert task['protocol'] == 'bt'
            if task['status'] == 'error':
                raise RuntimeError('BT task failed: ' + repr(task)[:500])
            rows.append({'index': index, 'id': tid, 'protocol': task['protocol'], 'status': task['status'],
                         'downloaded': task['progress']['downloaded'], 'speed': task['progress']['speed']})
        return rows

    def sample(self, phase):
        row = super().sample(phase)
        task_row = {'phase': phase, 'mono': row['mono'], 'time': row['time'], 'tasks': self.tasks()}
        self.task_rows.append(task_row)
        with (self.ev / 'tasks.jsonl').open('a') as f:
            f.write(json.dumps(task_row) + '\n')
        return row

    def create_tasks(self):
        for index, item in enumerate(self.fixture_config['items']):
            u = 'data:application/x-bittorrent;base64,' + base64.b64encode((self.fixture / (item['name'] + '.torrent')).read_bytes()).decode()
            self.ids[index] = self.api(self.assign[index], 'tasks', 'POST', {'req': {'url': u},
                            'opts': {'path': '/downloads', 'name': item['name']}})
        for _ in range(80):
            if all(self.fixture_request(i, 'stats')['connections'] >= 1 for i in range(4)):
                break
            time.sleep(.2)
        else:
            raise RuntimeError('not all four BT sources connected before barrier')
        assert len(self.tasks()) == 4
        self.report['barrier_mono'] = time.monotonic()
        self.report['gate_responses'] = [self.fixture_request(i, 'open', 'POST') for i in range(4)]
        base.private(self.ev / 'task-ids.json', self.ids)
        self.save()

    def completed(self):
        return len(self.ids) == 4 and all(t['status'] == 'done' for t in self.tasks())

    def aggregate(self):
        rows = [json.loads(line) for line in (self.ev / 'samples.jsonl').read_text().splitlines()]
        result = {}
        selections = {p: [r for r in rows if r['phase'] == p] for p in self.report['phases']}
        start = self.report['barrier_mono']
        selections['steady_download'] = [r for r in rows if start + 15 <= r['mono'] <= start + 55]
        active = [r for r in self.task_rows if start + 15 <= r['mono'] <= start + 55]
        assert len(active) >= 30 and all(len(r['tasks']) == 4 and all(t['status'] == 'running' and
                   0 < t['downloaded'] < self.fixture_config['size'] for t in r['tasks']) for r in active)
        for phase, samples in selections.items():
            assert len(samples) >= 2
            duration = samples[-1]['mono'] - samples[0]['mono']
            a, b = samples[0]['users'], samples[-1]['users']
            cpu_seconds = sum(b[w]['cpu_seconds'] - a[w]['cpu_seconds'] for w in a)
            record = {'seconds': duration, 'samples': len(samples), 'cpu_seconds': cpu_seconds,
                'cpu_mean_pct_one_core': cpu_seconds / duration * 100,
                'io_delta': {k: sum(b[w]['io'][k] - a[w]['io'][k] for w in a) for k in a[next(iter(a))]['io']}}
            for key in ['rss_kib', 'pss_kib', 'cgroup_bytes', 'threads', 'fds']:
                values = [sum(r['users'][w][key] for w in a) for r in samples]
                record[key] = {'mean': sum(values) / len(values), 'peak': max(values), 'end': values[-1]}
            for key in ['anon', 'file', 'sock', 'slab']:
                values = [sum(r['users'][w]['cgroup_memory'].get(key, 0) for w in a) for r in samples]
                record['cgroup_' + key] = {'mean': sum(values) / len(values), 'peak': max(values)}
            result[phase] = record
        self.report['aggregate'] = result
        self.report['steady_all_four_active_samples'] = len(active)

    def run(self):
        self.prepare()
        time.sleep(5)
        self.phase('idle_empty', seconds=20)
        self.phase('download', work=self.create_tasks, finished=self.completed, timeout=180)
        manifest = []
        for index, item in enumerate(self.fixture_config['items']):
            p = self.root / self.assign[index] / 'downloads' / item['name']
            assert p.stat().st_size == self.fixture_config['size'] and base.sha(p) == item['sha256']
            with p.open('rb') as f:
                os.fsync(f.fileno())
            manifest.append({'index': index, 'path': str(p.relative_to(self.root)), 'sha256': item['sha256'],
                             'bytes': p.stat().st_size, 'allocated_bytes': p.stat().st_blocks * 512})
        self.report['verified_files'] = manifest
        self.report['source_stats'] = [self.fixture_request(i, 'stats') for i in range(4)]
        assert all(x['bytes'] >= self.fixture_config['size'] for x in self.report['source_stats'])
        self.phase('idle_with_bt_history', seconds=20)
        self.aggregate()
        self.report['status'] = 'passed'
        self.report['finished'] = time.time()
        self.save()

    def cleanup(self):
        status = self.report['status']
        try:
            super().cleanup()
        except RuntimeError:
            # Other jobs may create disposable containers. Protect the exact
            # containers present when this comparison began, retaining the full
            # inventory difference rather than treating additions as our writes.
            expected = ['existing Docker baseline changed (no Docker mutation was issued)']
            if self.report.get('cleanup', {}).get('errors') != expected:
                raise
            after = json.loads((self.ev / 'docker-after.json').read_text())
            self.controller.check_protected(after)
            self.report['cleanup']['external_inventory_changes'] = self.controller.inventory_delta(self.before, after)
            self.report['cleanup']['errors'] = []
            self.report['cleanup']['protected_containers_unchanged'] = True
            self.report['status'] = status
            self.save()
        if self.report['status'] == 'passed':
            for item in self.report['verified_files']:
                path = self.root / item['path']
                assert path.is_file() and not path.is_symlink() and base.sha(path) == item['sha256']
                path.unlink()
            self.report['cleanup']['verified_outputs_removed'] = True
            self.save()


class Comparison:
    def __init__(self, args):
        self.args, self.root = args, Path(args.workspace).resolve()
        assert self.root.parent == Path.home() and self.root.name.startswith('anas-gopeed-layout-test-')
        self.prefix = 'anas-gplay-' + self.root.name.rsplit('-', 1)[-1]
        cpus = sorted(os.sched_getaffinity(0))
        assert len(cpus) >= 4, 'four logical CPUs required to isolate sources from downloader affinity'
        self.cpu_set, self.source_cpu_set = cpus[:2], cpus[2:4]
        self.report = {'status': 'running', 'started': time.time(), 'trials': [], 'order': ['four', 'one', 'one', 'four']}

    def save(self):
        base.private(self.root / 'comparison.json', self.report)

    @staticmethod
    def inventory_delta(before, after):
        a, b = {x['id']: x for x in before}, {x['id']: x for x in after}
        return {'added': [x for k, x in b.items() if k not in a],
                'removed': [x for k, x in a.items() if k not in b],
                'changed': [{'before': a[k], 'after': b[k]} for k in a.keys() & b.keys() if a[k] != b[k]]}

    def check_protected(self, after):
        current = {x['id']: x for x in after}
        assert all(current.get(x['id']) == x for x in self.protected), 'protected pre-existing Docker container changed'

    def prepare(self):
        fixture = self.root / 'fixture'
        fixture.mkdir(mode=0o700)
        piece, size = 256 << 10, 128 << 20
        config = {'piece': piece, 'size': size, 'rate_each': 2 << 20, 'rate_total': 8 << 20, 'items': []}
        import hashlib
        for index in range(4):
            name = f'torrent-{index}.bin'
            block = hashlib.sha256(f'ANAS Gopeed layout comparison {index}'.encode()).digest() * (piece // 32)
            hashes, digest = [], hashlib.sha256()
            with (fixture / name).open('wb') as f:
                for _ in range(size // piece):
                    f.write(block)
                    hashes.append(hashlib.sha1(block).digest())
                    digest.update(block)
                f.flush()
                os.fsync(f.fileno())
            info = {'name': name, 'length': size, 'piece length': piece, 'pieces': b''.join(hashes), 'private': 1}
            (fixture / (name + '.torrent')).write_bytes(base.enc({'announce': f'http://source:{8080+index}/announce', 'info': info}))
            config['items'].append({'name': name, 'sha256': digest.hexdigest(), 'infohash': hashlib.sha1(base.enc(info)).hexdigest()})
        base.private(fixture / 'fixture.json', config)
        self.before = base.docker_snapshot()
        self.protected = json.loads(Path(self.args.protected_baseline).read_text()) if self.args.protected_baseline else self.before
        self.check_protected(self.before)
        base.private(self.root / 'docker-before.json', self.before)
        base.private(self.root / 'docker-protected-baseline.json', self.protected)
        binary = Path(self.args.artifacts) / 'inputs/gopeed-web-v1.9.3-linux-amd64/gopeed'
        assert base.sha(binary) == '8a581d66d1420f9cd188a0cfe1324e26bbaf3270aa251e08158deb685066f208'
        self.report['environment'] = {'uname': base.cmd(['uname', '-a']), 'cpu': base.cmd(['lscpu']),
             'initial_mem_kib': base.kv(Path('/proc/meminfo')), 'filesystem': base.cmd(['df', '-T', str(self.root)]),
             'gopeed_sha256': base.sha(binary), 'source_hashes': {n: base.sha(self.root / n)
                for n in ['driver.py', 'resource-base.py', 'peer.py', 'wire.py']},
             'cpu_set': self.cpu_set, 'source_cpu_set': self.source_cpu_set,
             'protected_docker_count': len(self.protected),
             'note': 'user namespace/process sandbox, not Docker/OCI container runtime overhead'}
        self.report['workload'] = config
        self.save()

    def run(self):
        self.prepare()
        for label, layout in [('a1', 'four'), ('b1', 'one'), ('b2', 'one'), ('a2', 'four')]:
            trial = Trial(self, label, layout)
            try:
                trial.run()
            except BaseException as e:
                trial.report.update({'status': 'failed', 'error': repr(e)})
                trial.save()
                raise
            finally:
                try:
                    trial.cleanup()
                finally:
                    self.report['trials'].append({'label': label, 'layout': layout, 'workspace': str(trial.root),
                                                  'report': trial.report})
                    self.save()
        after = base.docker_snapshot()
        base.private(self.root / 'docker-after.json', after)
        self.check_protected(after)
        self.report.update({'status': 'passed', 'finished': time.time(), 'docker_unchanged': after == self.before,
                            'protected_containers_unchanged': True,
                            'external_inventory_changes': self.inventory_delta(self.before, after)})
        self.save()


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument('--workspace', required=True)
    parser.add_argument('--artifacts', default='/home/whl/anas-gopeed-process-test-20261103-c5c778')
    parser.add_argument('--protected-baseline', default='')
    parser.add_argument('action', choices=['run', 'worker'])
    parser.add_argument('who', nargs='?')
    parser.add_argument('role', nargs='?')
    args = parser.parse_args()
    if args.action == 'worker':
        enter(Path(args.workspace), args.who, args.role)
        return
    comparison = Comparison(args)
    try:
        comparison.run()
    except BaseException as e:
        comparison.report.update({'status': 'failed', 'error': repr(e), 'finished': time.time()})
        comparison.save()
        raise


if __name__ == '__main__':
    main()
