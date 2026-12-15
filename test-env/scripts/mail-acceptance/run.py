#!/usr/bin/env python3
"""Mail Module acceptance runner for the nans test server.

Usage (on nans, as nan):
  run.py baseline --commit SHA [--provider llng] [--domain D]
  run.py group NAME --commit SHA [--provider llng] [--domain D] [--keep-vm]
  run.py images --commit SHA [--arch arm64]  (after prepare.py uploaded the products;
                                 arm64 needs qemu binfmt on the build host)
  run.py list

Each run gets its own directory under runs/ with run.json, written after every
step: commit, group, provider, per-step command, exit code, duration and log.
A failed or interrupted run keeps its evidence; fix the cause and start a new
run. Nothing here depends on wall-clock budgets beyond each step's timeout.
Layout and decisions: the design review
dev-docs/reviews/2026-12-02-mail-acceptance-simplification.md.
"""
import argparse
import datetime
import hashlib
import json
import os
import signal
import subprocess
import sys
import tarfile
import time
import traceback
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent))
import groups  # noqa: E402
import images  # noqa: E402
from vm import VM  # noqa: E402

ROOT = Path(os.environ.get('ANAS_MAIL_ACC_ROOT', '~/anas-mail-acceptance')).expanduser()
EVIDENCE = Path(os.environ.get('ANAS_MAIL_ACC_EVIDENCE', '~/anas-mail-acceptance-evidence')).expanduser()
BASE_IMAGE = ROOT / 'images' / 'debian-13-base.qcow2'
HERE = Path(__file__).resolve().parent


def now():
    return datetime.datetime.now(datetime.timezone.utc).isoformat(timespec='seconds')


def sha256(path):
    h = hashlib.sha256()
    with open(path, 'rb') as f:
        for block in iter(lambda: f.read(1 << 20), b''):
            h.update(block)
    return h.hexdigest()


class StepFailed(Exception):
    pass


class Run:
    def __init__(self, kind, name, commit, provider):
        self.commit = commit
        self.provider = provider
        self.products = ROOT / 'commits' / commit
        if not (self.products / 'products.json').is_file():
            raise SystemExit(f'products for {commit} not uploaded: {self.products}/products.json missing')
        stamp = datetime.datetime.now(datetime.timezone.utc).strftime('%Y%m%dT%H%M%SZ')
        self.id = f'{stamp}-{name}-{provider}-{commit[:10]}'
        self.dir = ROOT / 'runs' / self.id
        self.logs = self.dir / 'logs'
        self.logs.mkdir(parents=True, mode=0o700)
        self.vm = None
        self.state = {
            'run_id': self.id, 'kind': kind, 'group': name, 'commit': commit, 'provider': provider,
            'products_sha256': sha256(self.products / 'products.json'),
            'runner_sha256': {p.name: sha256(p) for p in sorted(HERE.rglob('*')) if p.is_file() and '__pycache__' not in p.parts},
            'started': now(), 'ended': None, 'result': 'running', 'steps': [],
        }
        self.save()

    def save(self):
        tmp = self.dir / 'run.json.tmp'
        tmp.write_text(json.dumps(self.state, indent=1, ensure_ascii=False))
        tmp.replace(self.dir / 'run.json')

    def step(self, name, *, guest=None, host=None, func=None, timeout=600):
        """Run one step. guest: shell command in the VM; host: argv on nans; func: callable(run)."""
        index = len(self.state['steps']) + 1
        log = self.logs / f'{index:02d}-{name}.log'
        record = {'name': name, 'started': now(), 'timeout': timeout, 'log': str(log.relative_to(self.dir))}
        if guest is not None:
            record['guest'] = guest
        if host is not None:
            record['host'] = host
        self.state['steps'].append(record)
        self.save()
        started = time.monotonic()
        try:
            if func is not None:
                with log.open('w') as out:
                    value = func(self, out)
                record['exit'] = 0
                if value is not None:
                    record['value'] = value
            else:
                argv = self.vm.ssh_argv(guest) if guest is not None else host
                with log.open('wb') as out:
                    proc = subprocess.run(argv, stdin=subprocess.DEVNULL, stdout=out, stderr=subprocess.STDOUT,
                                          timeout=timeout)
                record['exit'] = proc.returncode
        except subprocess.TimeoutExpired:
            record['exit'] = None
            record['error'] = f'timeout after {timeout}s'
        except Exception as e:  # keep the traceback with the step
            record['exit'] = None
            record['error'] = f'{type(e).__name__}: {e}'
            with log.open('a') as out:
                traceback.print_exc(file=out)
        record['seconds'] = round(time.monotonic() - started, 1)
        record['ended'] = now()
        self.save()
        print(f"[{record['ended']}] {name}: exit={record['exit']} {record['seconds']}s"
              + (f" ({record['error']})" if record.get('error') else ''), flush=True)
        if record['exit'] != 0:
            raise StepFailed(name)
        return record

    def finish(self, result):
        self.state['result'] = result
        self.state['ended'] = now()
        self.save()
        EVIDENCE.mkdir(mode=0o700, exist_ok=True)
        archive = EVIDENCE / f'{self.id}.tar.gz'
        skip = {'disk.qcow2', 'seed.iso', 'guest-key', 'host-key', 'qmp.sock'}
        with tarfile.open(archive, 'w:gz') as tar:
            tar.add(self.dir, arcname=self.id, filter=lambda t: None if Path(t.name).name in skip else t)
        archive.chmod(0o600)
        self.state['evidence'] = {'path': str(archive), 'bytes': archive.stat().st_size, 'sha256': sha256(archive)}
        self.save()
        print(json.dumps({'run_id': self.id, 'result': result, 'evidence': self.state['evidence']}), flush=True)


def execute(run, plan, *, backing, keep_vm=False, network=False, on_success=None):
    """Boot a VM on `backing`, run plan(run) steps, always collect and stop."""
    result = 'failed'
    run.vm = VM(run.dir / 'vm', backing, network=network)
    stopping = {'signal': None}

    def interrupt(signum, _frame):
        stopping['signal'] = signum
        raise KeyboardInterrupt
    signal.signal(signal.SIGTERM, interrupt)
    try:
        run.step('vm-create', func=lambda r, out: r.vm.create(), timeout=120)
        run.step('vm-boot', func=lambda r, out: r.vm.start(), timeout=360)
        run.vm.shell_helper()
        plan(run)
        result = 'passed'
    except StepFailed:
        pass
    except KeyboardInterrupt:
        result = 'interrupted'
    finally:
        if run.vm.proc is not None and run.vm.proc.poll() is None:
            try:
                groups.collect(run)
            except Exception as e:
                run.state['collect_error'] = f'{type(e).__name__}: {e}'
        if keep_vm and result != 'passed':
            run.state['vm_kept'] = {'dir': str(run.vm.dir), 'ssh': str(run.vm.dir / 'guest-ssh'),
                                    'pid': run.vm.proc.pid if run.vm.proc else None}
            print(f'VM kept for inspection: {run.vm.dir}/guest-ssh  (stop: kill {run.state["vm_kept"]["pid"]})')
        else:
            run.state['vm_stop'] = run.vm.stop()
            if result == 'passed' and on_success is not None:
                try:
                    on_success(run)
                except Exception as e:
                    result = 'failed'
                    run.state['on_success_error'] = f'{type(e).__name__}: {e}'
            run.vm.remove_disk()
        run.finish(result)
    return result


def cmd_baseline(args):
    run = Run('baseline', 'baseline', args.commit, args.provider)
    if not BASE_IMAGE.is_file():
        raise SystemExit(f'missing {BASE_IMAGE}')
    result = execute(run, lambda r: groups.install(r), backing=BASE_IMAGE, keep_vm=args.keep_vm, network=True,
                     on_success=groups.save_baseline)
    return 0 if result == 'passed' else 1


def cmd_group(args):
    if args.name not in groups.GROUPS:
        raise SystemExit(f'unknown group {args.name}; known: {", ".join(groups.GROUPS)}')
    baseline = groups.baseline_path(ROOT, args.commit, args.provider)
    if not baseline.is_file():
        raise SystemExit(f'no baseline for {args.commit} {args.provider} {args.domain}; '
                         f'run: run.py baseline --commit {args.commit} --domain {args.domain}')
    run = Run('group', args.name, args.commit, args.provider)
    run.state['baseline'] = {'path': str(baseline), 'sha256': sha256(baseline.with_suffix('.json'))}
    plan = groups.GROUPS[args.name]
    result = execute(run, plan, backing=baseline, keep_vm=args.keep_vm, network=getattr(plan, 'network', False))
    return 0 if result == 'passed' else 1


def cmd_images(args):
    commit_dir = ROOT / 'commits' / (args.commit if args.arch == 'amd64' else f'{args.commit}-{args.arch}')
    if not (commit_dir / 'products.json').is_file():
        raise SystemExit(f'products for {args.commit} not uploaded')
    (commit_dir / 'images').mkdir(exist_ok=True)
    with (commit_dir / 'images' / 'build.log').open('ab') as log:
        manifest = images.build_all(commit_dir, log, args.provider, args.arch)
    print(json.dumps({'commit': args.commit, 'images': len(manifest)}))
    return 0


def cmd_list(_args):
    for path in sorted((ROOT / 'runs').glob('*/run.json')):
        s = json.loads(path.read_text())
        failed = next((x['name'] for x in s['steps'] if x.get('exit') != 0), '')
        print(f"{s['run_id']:60} {s['result']:12} {failed}")
    return 0


def main():
    p = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    sub = p.add_subparsers(dest='command', required=True)
    for name in ('baseline', 'group'):
        s = sub.add_parser(name)
        if name == 'group':
            s.add_argument('name')
        s.add_argument('--commit', required=True)
        s.add_argument('--provider', choices=('llng',), default='llng')
        s.add_argument('--keep-vm', action='store_true', help='leave a failed VM running for inspection')
        s.add_argument('--domain', default=groups.DEFAULT_DOMAIN,
                       help='test mail domain; another domain has its own baseline (e.g. the VPS test domain)')
    s = sub.add_parser('images', help='build container images for an uploaded commit')
    s.add_argument('--commit', required=True)
    s.add_argument('--provider', choices=('llng',), default='llng')
    s.add_argument('--arch', choices=('amd64', 'arm64'), default='amd64')
    sub.add_parser('list')
    args = p.parse_args()
    if hasattr(args, 'domain'):
        groups.DOMAIN = args.domain
    os.umask(0o077)
    return {'baseline': cmd_baseline, 'group': cmd_group, 'images': cmd_images,
            'list': cmd_list}[args.command](args)


if __name__ == '__main__':
    sys.exit(main())
