"""Install steps (baseline) and requirement groups.

A baseline is one VM with Core, the console and Mail installed for a commit and
provider, saved as a standalone qcow2. Groups boot an overlay on it with guest
networking disabled and run their checks inside the guest.
"""
import hashlib
import json
import subprocess
from pathlib import Path

GUEST_INPUTS = '/home/anas-test/inputs'
INSTALL = f'sudo python3 {GUEST_INPUTS}/guest/install.py'


def sha256(path):
    h = hashlib.sha256()
    with open(path, 'rb') as f:
        for block in iter(lambda: f.read(1 << 20), b''):
            h.update(block)
    return h.hexdigest()


def baseline_path(root, commit, provider):
    return root / 'baselines' / f'{commit}-{provider}.qcow2'


def _copy_inputs(run, out):
    vm = run.vm
    subprocess.run(vm.ssh_argv(f'mkdir -p {GUEST_INPUTS}'), check=True, timeout=30)
    here = Path(__file__).resolve().parent
    vm.copy_to([run.products / 'bin', run.products / 'bundles', run.products / 'images', here / 'guest'],
               GUEST_INPUTS + '/', timeout=1800)
    subprocess.run(vm.ssh_argv(f'chmod 0755 {GUEST_INPUTS}/bin/*'), check=True, timeout=30)


def install(run):
    if not (run.products / 'images' / f'complete-{run.provider}').is_file():
        raise SystemExit(f'images not built; run: run.py images --commit {run.commit} --provider {run.provider}')
    run.step('copy-inputs', func=_copy_inputs, timeout=1800)
    run.step('system', guest=f'{INSTALL} system', timeout=1800)
    run.step('btrfs', guest=f'{INSTALL} btrfs', timeout=120)
    run.step('images', guest=f'{INSTALL} images {GUEST_INPUTS}/images', timeout=1800)
    run.step('core-base', guest=f'{INSTALL} core-base {run.provider}', timeout=2400)
    run.step('console', guest=f'{INSTALL} console', timeout=600)
    run.step('enable-mail', guest=f'{INSTALL} enable-mail', timeout=2400)
    # Free guest disk before the image is saved: the loaded images stay in Docker.
    run.step('trim', guest=f'sudo rm -rf {GUEST_INPUTS}/images && sudo fstrim -av', timeout=600)


def save_baseline(run):
    """Called after the VM has shut down cleanly: flatten the overlay into a baseline."""
    if not run.state.get('vm_stop', {}).get('normal_shutdown'):
        raise RuntimeError('VM did not shut down cleanly; baseline not saved')
    root = run.products.parent.parent
    dest = baseline_path(root, run.commit, run.provider)
    dest.parent.mkdir(exist_ok=True)
    part = dest.with_suffix('.qcow2.part')
    subprocess.run(['qemu-img', 'convert', '-O', 'qcow2', str(run.vm.disk), str(part)], check=True, timeout=3600)
    part.replace(dest)
    dest.chmod(0o400)
    meta = {'commit': run.commit, 'provider': run.provider, 'run_id': run.id,
            'products_sha256': run.state['products_sha256'], 'bytes': dest.stat().st_size, 'sha256': sha256(dest)}
    dest.with_suffix('.json').write_text(json.dumps(meta, indent=1))
    run.state['baseline'] = meta


COLLECT = ('sudo sh -c \'docker ps -a --format "{{.Names}} {{.Image}} {{.Status}}"; echo; '
           'for c in $(docker ps -a --format "{{.Names}}"); do echo "### $c"; docker logs --tail 300 "$c" 2>&1; done; '
           'echo "### anasd"; tail -n 500 /srv/anas-acc/console/anasd.log 2>/dev/null; '
           'echo "### install-state"; cat /srv/anas-acc/install-state.json 2>/dev/null; '
           'echo "### journal"; journalctl -b --no-pager -n 300\'')


def collect(run):
    with (run.logs / 'collect.log').open('wb') as out:
        subprocess.run(run.vm.ssh_argv(COLLECT), stdin=subprocess.DEVNULL, stdout=out,
                       stderr=subprocess.STDOUT, timeout=300)


def _copy_guest_scripts(run, out):
    """Groups run the guest scripts of this runner, not the copy saved in the baseline."""
    subprocess.run(run.vm.ssh_argv(f'rm -rf {GUEST_INPUTS}/guest'), check=True, timeout=30)
    run.vm.copy_to([Path(__file__).resolve().parent / 'guest'], GUEST_INPUTS + '/', timeout=60)


def transfer(run):
    """MAILMOD-R-068 via MAILMOD-T-123."""
    run.step('copy-guest-scripts', func=_copy_guest_scripts, timeout=120)
    run.step('wait-healthy', guest=f'{INSTALL} wait-healthy', timeout=900)
    try:
        run.step('MAILMOD-T-123', guest=f'sudo python3 {GUEST_INPUTS}/guest/transfer.py /srv/anas-acc/t123', timeout=1800)
    finally:
        out = run.dir / 'evidence'
        out.mkdir(exist_ok=True)
        subprocess.run(run.vm.ssh_argv('sudo tar -C /srv/anas-acc -cf - t123'), stdout=(out / 't123.tar').open('wb'),
                       stderr=subprocess.DEVNULL, timeout=120)


GROUPS = {'transfer': transfer}
