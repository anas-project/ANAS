# TEST_CASES: MAILMOD-T-124, MAILMOD-T-127, MAILMOD-T-128, MAILMOD-T-129, MAILMOD-T-130, MAILMOD-T-131, MAILMOD-T-132
"""Install steps (baseline) and requirement groups.

A baseline is one VM with Core, the console and Mail installed for a commit and
provider, saved as a standalone qcow2. Groups boot an overlay on it with guest
networking disabled and run their checks inside the guest.
"""
import hashlib
import json
import subprocess
import time
import urllib.error
import urllib.parse
import urllib.request
from pathlib import Path

GUEST_INPUTS = '/home/anas-test/inputs'
# Test mail domain. Another domain (e.g. the VPS direct-receipt domain) gets its own baseline;
# run.py sets it from --domain for both `baseline` and `group`.
DEFAULT_DOMAIN = 'nan.hlong.wang'
DOMAIN = DEFAULT_DOMAIN
INSTALL = f'sudo python3 {GUEST_INPUTS}/guest/install.py'


def sha256(path):
    h = hashlib.sha256()
    with open(path, 'rb') as f:
        for block in iter(lambda: f.read(1 << 20), b''):
            h.update(block)
    return h.hexdigest()


def baseline_path(root, commit, provider):
    suffix = '' if DOMAIN == DEFAULT_DOMAIN else f'-{DOMAIN}'
    return root / 'baselines' / f'{commit}-{provider}{suffix}.qcow2'


def _copy_inputs(run, out):
    vm = run.vm
    subprocess.run(vm.ssh_argv(f'mkdir -p {GUEST_INPUTS}'), check=True, timeout=30)
    here = Path(__file__).resolve().parent
    vm.copy_to([run.products / 'bin', run.products / 'bundles', run.products / 'images', here / 'guest'],
               GUEST_INPUTS + '/', timeout=1800)
    subprocess.run(vm.ssh_argv(f'chmod 0755 {GUEST_INPUTS}/bin/*'), check=True, timeout=30)
    subprocess.run(vm.ssh_argv(f'printf %s {DOMAIN} > {GUEST_INPUTS}/domain'), check=True, timeout=30)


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
    meta = {'commit': run.commit, 'provider': run.provider, 'domain': DOMAIN, 'run_id': run.id,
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
    # Baseline diagnostics can leave a root-owned __pycache__. Move the entire
    # old directory aside in the disposable overlay without touching its contents.
    subprocess.run(run.vm.ssh_argv(f'mv {GUEST_INPUTS}/guest {GUEST_INPUTS}/guest.baseline'), check=True, timeout=30)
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


CF_DIR = Path('~/.config/anas-mail-test').expanduser()
CF_API = 'https://api.cloudflare.com/client/v4'
GUEST_CF = '/home/anas-test/cf'


def _cf(token, method, path):
    """One Cloudflare API call from nans; the token never leaves this process."""
    req = urllib.request.Request(CF_API + path, method=method,
                                 headers={'Authorization': 'Bearer ' + (CF_DIR / f'cf-{token}-token').read_text().strip()})
    for attempt in range(5):  # cleanup must survive a dropped TLS connection; deletes are idempotent
        try:
            with urllib.request.urlopen(req, timeout=60) as r:
                return r.status, json.loads(r.read() or b'{}')
        except urllib.error.HTTPError as e:
            return e.code, json.loads(e.read() or b'{}')
        except (urllib.error.URLError, OSError):
            if attempt == 4:
                raise
            time.sleep(5 * (attempt + 1))


def _copy_tokens(run, out):
    """The test needs the deployment, routing and read-only observation tokens in its Mail request."""
    subprocess.run(run.vm.ssh_argv(f'install -d -m 0700 {GUEST_CF}'), check=True, timeout=30)
    # T-127's second source needs its own routing/observation pair: a source's tokens may
    # not be shared with another source. Copy the pair when present; T-127 requires it.
    names = ['cf-mgmt-token', 'cf-routing-token', 'cf-observe-token', 'cf-routing-b-token', 'cf-observe-b-token']
    run.vm.copy_to([CF_DIR / n for n in names if (CF_DIR / n).is_file()], GUEST_CF + '/', timeout=60)
    subprocess.run(run.vm.ssh_argv(f'chmod 0600 {GUEST_CF}/*'), check=True, timeout=30)


def _cloud_cleanup(case):
    def cleanup(run, out):
        """Remove the Workers, their routing rules and the R2 buckets this run created; read back absence."""
        names = run.dir / 'evidence' / case / 'cloud-resources.json'
        if not names.is_file():
            return {'created': None}
        c = json.loads(names.read_text())
        resources = c.get('resources') or [{'worker': c['worker'], 'bucket': c['bucket']}]
        done = [_cloud_remove(c['account'], c['zone'], r['worker'], r['bucket']) for r in resources]
        out.write(json.dumps(done, indent=1))
        left = [d['left'] for d in done if any(d['left'].values())]
        if left:
            raise RuntimeError(f'cloud resources remain: {left}')
        return done
    return cleanup


def _cloud_remove(account, zone, worker, bucket):
    done = {'worker': worker, 'rules': [], 'objects': 0}
    for _ in range(3):  # a rule written just before Mail stopped may appear on a later listing
        status, rules = _cf('routing', 'GET', f'/zones/{zone}/email/routing/rules?per_page=50')
        mine = [r for r in rules.get('result') or []
                if any(a.get('type') == 'worker' and worker in (a.get('value') or []) for a in r.get('actions', []))]
        if not mine:
            break
        for rule in mine:
            s, _ = _cf('routing', 'DELETE', f'/zones/{zone}/email/routing/rules/{rule["id"]}')
            done['rules'].append({'matchers': [m.get('value') for m in rule.get('matchers', [])], 'delete': s})
        time.sleep(5)
    done['worker_delete'] = _cf('mgmt', 'DELETE', f'/accounts/{account}/workers/scripts/{worker}?force=true')[0]
    base = f'/accounts/{account}/r2/buckets/{bucket}'
    # A final object can appear between the empty listing and bucket deletion.
    # On conflict, list this run's bucket again instead of replaying the test.
    for attempt in range(3):
        while True:
            status, listed = _cf('mgmt', 'GET', base + '/objects?per_page=1000')
            if status == 404:
                break
            if status != 200 or not isinstance(listed.get('result'), list):
                raise RuntimeError(f'R2 object listing failed: HTTP {status}')
            if not listed['result']:
                break
            for obj in listed['result']:
                key = urllib.parse.quote(obj['key'], safe='')
                code, _ = _cf('mgmt', 'DELETE', f'{base}/objects/{key}')
                if code not in (200, 204, 404):
                    raise RuntimeError(f'R2 object deletion failed: HTTP {code}')
                done['objects'] += 1
        code = 404 if status == 404 else _cf('mgmt', 'DELETE', base)[0]
        done.setdefault('bucket_attempts', []).append(code)
        done['bucket_delete'] = code
        if code != 409 or attempt == 2:
            break
        time.sleep(5)
    if done['bucket_delete'] not in (200, 204, 404):
        raise RuntimeError(f"R2 bucket deletion failed: {done['bucket_attempts']}")
    # Read back: no worker, no bucket, no rule pointing at the worker.
    script_status, scripts = _cf('observe', 'GET', f'/accounts/{account}/workers/scripts')
    bucket_status, buckets = _cf('mgmt', 'GET', f'/accounts/{account}/r2/buckets')
    rule_status, rules = _cf('routing', 'GET', f'/zones/{zone}/email/routing/rules?per_page=50')
    if (script_status, bucket_status, rule_status) != (200, 200, 200) or not (
            isinstance(scripts.get('result'), list) and isinstance(rules.get('result'), list)
            and isinstance(buckets.get('result'), dict) and isinstance(buckets['result'].get('buckets'), list)):
        raise RuntimeError('Cloudflare cleanup readback unavailable')
    done['left'] = {'worker': any(x['id'] == worker for x in scripts.get('result') or []),
                    'bucket': any(b['name'] == bucket for b in (buckets.get('result') or {}).get('buckets', [])),
                    'rules': sum(1 for r in rules.get('result') or [] for a in r.get('actions', [])
                                 if a.get('type') == 'worker' and worker in (a.get('value') or []))}
    return done


def _cloud_case(run, case_id, case, script):
    """Run one Cloudflare-backed guest case, collect its evidence, stop Mail, remove cloud resources."""
    run.step('copy-guest-scripts', func=_copy_guest_scripts, timeout=120)
    run.step('copy-cloudflare-tokens', func=_copy_tokens, timeout=120)
    run.step('wait-healthy', guest=f'{INSTALL} wait-healthy', timeout=900)
    try:
        run.step(case_id, guest=f'cd {GUEST_INPUTS}/guest && sudo python3 {script} /srv/anas-acc/{case} {GUEST_CF}',
                 timeout=5400)
    finally:
        out = run.dir / 'evidence'
        out.mkdir(exist_ok=True)
        subprocess.run(run.vm.ssh_argv(f'sudo rm -rf {GUEST_CF}; sudo tar -C /srv/anas-acc -cf - {case}'),
                       stdout=(out / f'{case}.tar').open('wb'), stderr=subprocess.DEVNULL, timeout=120)
        subprocess.run(['tar', '-C', str(out), '-xf', str(out / f'{case}.tar')], timeout=60)
        # A running Mail keeps publishing routing rules for its sources; stop it so
        # the cleanup cannot race a rule written after its listing.
        subprocess.run(run.vm.ssh_argv('sudo docker stop -t 30 acc_mail'), stdout=subprocess.DEVNULL,
                       stderr=subprocess.DEVNULL, timeout=120)
        run.step('cloud-cleanup', func=_cloud_cleanup(case), timeout=900)


def source_enable(run):
    """MAILMOD-R-039/R-065/R-070/R-077 inbound via MAILMOD-T-124 (needs guest networking)."""
    _cloud_case(run, 'MAILMOD-T-124', 't124', 'source_enable.py')


source_enable.network = True


def source_switch(run):
    """MAILMOD-R-062 explicit Worker/R2 -> Worker/R2 switch via MAILMOD-T-127 (needs guest networking)."""
    _cloud_case(run, 'MAILMOD-T-127', 't127', 'source_switch.py')


source_switch.network = True



def source_switch_faults(run):
    """MAILMOD-R-062 switch fault paths (restart mid-write, partial switch) via MAILMOD-T-128."""
    _cloud_case(run, 'MAILMOD-T-128', 't128', 'source_switch_faults.py')


source_switch_faults.network = True

def cloud_intake(run):
    """Worker/R2 half of MAILMOD-R-040/R-041/R-057/R-059/R-060 via MAILMOD-T-129."""
    _cloud_case(run, 'MAILMOD-T-129', 't129', 'cloud_intake.py')


cloud_intake.network = True

def _copy_vps_inputs(run, out):
    """T-130 needs the restricted SSH key, the VPS certificate and the VPS description (vps.json)."""
    names = ['vps-deploy', 'vps-cert.crt', 'vps-cert.key', 'vps.json']
    missing = [n for n in names if not (CF_DIR / n).is_file()]
    if missing:
        raise RuntimeError(f'VPS inputs missing in {CF_DIR}: {missing}')
    subprocess.run(run.vm.ssh_argv(f'install -d -m 0700 {GUEST_CF}'), check=True, timeout=30)
    run.vm.copy_to([CF_DIR / n for n in names], GUEST_CF + '/', timeout=60)
    subprocess.run(run.vm.ssh_argv(f'chmod 0600 {GUEST_CF}/*'), check=True, timeout=30)


def vps_intake(run, case='t130', script='vps_intake.py'):
    """MAILMOD-R-075 and the VPS half of R-041/R-057/R-059/R-060 via MAILMOD-T-130.

    Needs a baseline for the VPS domain (--domain) and a VPS prepared by its root
    (relay bootstrap published, restricted account installed). The relay this run installs
    stays on the VPS; reset the VPS before the next run."""
    run.step('copy-guest-scripts', func=_copy_guest_scripts, timeout=120)
    run.step('copy-vps-inputs', func=_copy_vps_inputs, timeout=120)
    run.step('wait-healthy', guest=f'{INSTALL} wait-healthy', timeout=900)
    try:
        run.step('MAILMOD-T-' + case[1:], guest=f'cd {GUEST_INPUTS}/guest && sudo python3 {script} /srv/anas-acc/{case} {GUEST_CF}',
                 timeout=5400)
    finally:
        out = run.dir / 'evidence'
        out.mkdir(exist_ok=True)
        subprocess.run(run.vm.ssh_argv(f'sudo rm -rf {GUEST_CF}; sudo tar -C /srv/anas-acc -cf - {case}'),
                       stdout=(out / f'{case}.tar').open('wb'), stderr=subprocess.DEVNULL, timeout=120)
        subprocess.run(['tar', '-C', str(out), '-xf', str(out / f'{case}.tar')], timeout=60)


vps_intake.network = True


def _copy_tunnel(run, out):
    here = Path(__file__).resolve().parent
    patch = run.products / 'notification-origin.patch'
    files = json.loads((run.products / 'products.json').read_text())['files']
    if 'notification-origin.patch' not in files or sha256(patch) != files['notification-origin.patch']['sha256']:
        raise RuntimeError('notification baseline required')
    binary = here.parent / 'cloudflared'
    run.vm.copy_to([binary], GUEST_INPUTS + '/', timeout=120)
    return {'cloudflared_sha256': sha256(binary)}


def cloud_notify(run):
    run.step('copy-tunnel', func=_copy_tunnel, timeout=150)
    _cloud_case(run, 'MAILMOD-T-131', 't131', 'notification.py')


def vps_notify(run):
    run.step('copy-tunnel', func=_copy_tunnel, timeout=150)
    vps_intake(run, 't132', 'notification.py')


cloud_notify.network = vps_notify.network = True

GROUPS = {'transfer': transfer, 'cloud-intake': cloud_intake, 'vps-intake': vps_intake, 'source-enable': source_enable, 'source-switch': source_switch,
          'cloud-notify': cloud_notify, 'vps-notify': vps_notify,
          'source-switch-faults': source_switch_faults}
