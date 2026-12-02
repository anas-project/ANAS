#!/usr/bin/env python3
"""Run one disposable full-chain VM for Home usage limits on the lab host.

  run.py <run-dir>

<run-dir> must be a new directory under the invoking user's home and contain
inputs.tar and inputs-sha256.txt. QEMU runs as the unprivileged user with
user-mode NAT (outbound only, for building the samba_fs image) and a loopback
SSH forward. No TAP, bridge, host Docker socket, shared directory or block
device is attached; the VM disk is a fresh overlay deleted afterwards.
"""
# TEST_CASES: FILEACCESS-T-035
from pathlib import Path
import grp, hashlib, json, os, secrets, socket, subprocess, sys, time

TOOLS = Path('/var/tmp/anas-gopeed-tools-20261112-djhqrkjt')
BASE = TOOLS / 'debian-13-base.qcow2'
BASE_SHA = '5754395abffb1d384d50f6d0945d46d1beb7be42a7e786e4fc4a6f27270ab16f'


def digest(path):
    h = hashlib.sha256()
    with path.open('rb') as f:
        for block in iter(lambda: f.read(1 << 20), b''):
            h.update(block)
    return h.hexdigest()


def main():
    root = Path(sys.argv[1]).resolve()
    if not str(root).startswith(str(Path.home()) + '/anas-home-quota-') or root.stat().st_uid != os.getuid():
        raise SystemExit('unexpected run directory')
    reports, vm = root / 'reports', root / 'vm'
    if reports.exists() or vm.exists():
        raise SystemExit('run directory already used')
    if digest(BASE) != BASE_SHA:
        raise SystemExit('base image mismatch')
    if subprocess.run(['pgrep', '-x', 'qemu-system-x86'], stdout=subprocess.DEVNULL).returncode == 0:
        raise SystemExit('another QEMU is running')
    expected = (root / 'inputs-sha256.txt').read_text().split()[0]
    if digest(root / 'inputs.tar') != expected:
        raise SystemExit('inputs changed')
    os.umask(0o077)
    reports.mkdir()
    vm.mkdir()
    identity = 'anas-home-quota-' + secrets.token_hex(5)
    with socket.socket() as probe:
        probe.bind(('127.0.0.1', 0))
        port = probe.getsockname()[1]
    subprocess.run(['ssh-keygen', '-q', '-t', 'ed25519', '-N', '', '-C', identity, '-f', str(vm / 'key')], check=True)
    subprocess.run(['ssh-keygen', '-q', '-t', 'ed25519', '-N', '', '-C', identity + '-host', '-f', str(vm / 'host')], check=True)
    (vm / 'known_hosts').write_text('[127.0.0.1]:%d %s' % (port, (vm / 'host.pub').read_text()))
    user_data = ('#cloud-config\nusers:\n  - name: anas-test\n    groups: [sudo]\n    shell: /bin/bash\n'
                 '    sudo: ["ALL=(ALL) NOPASSWD:ALL"]\n    lock_passwd: true\n    ssh_authorized_keys:\n      - '
                 + (vm / 'key.pub').read_text().strip() + '\nssh_pwauth: false\ndisable_root: true\npackage_update: false\n'
                 'ssh_keys:\n  ed25519_private: |\n' + ''.join('    ' + l + '\n' for l in (vm / 'host').read_text().splitlines())
                 + '  ed25519_public: ' + (vm / 'host.pub').read_text())
    (vm / 'user-data').write_text(user_data)
    (vm / 'meta-data').write_text('instance-id: %s\nlocal-hostname: anas-home-quota\n' % identity)
    (vm / 'network-config').write_text('version: 2\nethernets:\n  enp1s0:\n    match:\n      name: "en*"\n    dhcp4: true\n    dhcp6: false\n')
    subprocess.run([str(TOOLS / 'bin/xorriso'), '-as', 'mkisofs', '-output', str(vm / 'seed.iso'), '-volid', 'cidata', '-joliet', '-rock',
                    str(vm / 'user-data'), str(vm / 'meta-data'), str(vm / 'network-config')], stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL, check=True)
    subprocess.run([str(TOOLS / 'bin/qemu-img'), 'create', '-q', '-f', 'qcow2', '-F', 'qcow2', '-b', str(BASE), str(vm / 'disk.qcow2'), '40G'], check=True)
    (reports / 'lab.json').write_text(json.dumps({'identity': identity, 'port': port, 'memory_mib': 6144, 'network': 'user-mode NAT outbound, loopback SSH only', 'shares': False}, indent=2) + '\n')
    argv = ['timeout', '--signal=TERM', '--kill-after=15s', '5400', 'sudo', '-n', '/usr/bin/setpriv', '--reuid=%d' % os.getuid(),
            '--regid=%d' % grp.getgrnam('kvm').gr_gid, '--clear-groups', '--bounding-set=-all', '--inh-caps=-all', '--ambient-caps=-all', '--no-new-privs',
            str(TOOLS / 'bin/qemu-system-x86_64'), '-name', identity, '-machine', 'q35,accel=kvm', '-cpu', 'host', '-smp', '4', '-m', '6144',
            '-drive', 'file=%s,format=qcow2,if=virtio' % (vm / 'disk.qcow2'), '-drive', 'file=%s,format=raw,media=cdrom,readonly=on' % (vm / 'seed.iso'),
            '-netdev', 'user,id=net0,hostfwd=tcp:127.0.0.1:%d-:22' % port, '-device', 'virtio-net-pci,netdev=net0,romfile=',
            '-device', 'virtio-rng-pci', '-display', 'none', '-serial', 'file:%s' % (reports / 'serial.log'), '-monitor', 'none']
    qemu = subprocess.Popen(argv, stdout=(reports / 'qemu.log').open('xb'), stderr=subprocess.STDOUT)
    ssh = ['ssh', '-i', str(vm / 'key'), '-o', 'BatchMode=yes', '-o', 'ConnectTimeout=5', '-o', 'StrictHostKeyChecking=yes',
           '-o', 'UserKnownHostsFile=' + str(vm / 'known_hosts'), '-p', str(port), 'anas-test@127.0.0.1']
    code = 1
    try:
        deadline = time.monotonic() + 240
        while time.monotonic() < deadline:
            if qemu.poll() is not None:
                raise RuntimeError('VM exited during boot')
            if subprocess.run(ssh + ['test -f /var/lib/cloud/instance/boot-finished'], stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL, timeout=10).returncode == 0:
                break
            time.sleep(3)
        else:
            raise RuntimeError('VM boot timeout')
        scp = ['scp', '-q', '-i', str(vm / 'key'), '-o', 'BatchMode=yes', '-o', 'StrictHostKeyChecking=yes', '-o', 'UserKnownHostsFile=' + str(vm / 'known_hosts'), '-P', str(port)]
        subprocess.run(scp + [str(root / 'inputs.tar'), 'anas-test@127.0.0.1:/home/anas-test/inputs.tar'], check=True, timeout=600)
        command = ('test "$(sha256sum /home/anas-test/inputs.tar | cut -d" " -f1)" = %s && sudo -n mkdir /inputs && '
                   'sudo -n tar -xf /home/anas-test/inputs.tar -C /inputs && sudo -n timeout --signal=TERM --kill-after=20s 5000 bash /inputs/guest.sh') % expected
        with (reports / 'guest.log').open('w') as log:
            code = subprocess.run(ssh + [command], stdout=log, stderr=subprocess.STDOUT, timeout=5200).returncode
        saved = subprocess.run(ssh + ['sudo -n test -s /fixture/logs/samba-fs-release.tar && sudo -n chmod 0644 /fixture/logs/samba-fs-release.tar'], timeout=30)
        if saved.returncode == 0:
            subprocess.run(scp + ['anas-test@127.0.0.1:/fixture/logs/samba-fs-release.tar', str(reports / 'samba-fs-release.tar')], timeout=900)
        for name in ['build.log', 'docker.log', 'apt.log', 'home-quota-chain-dc.log', 'home-quota-chain-fs.log', 'home-quota-chain-fs-plain.log']:
            body = subprocess.run(ssh + ['sudo -n cat /fixture/logs/' + name], capture_output=True, timeout=30)
            if body.returncode == 0:
                (reports / name).write_bytes(body.stdout)
    finally:
        subprocess.run(ssh + ['sudo -n systemctl poweroff'], stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL, timeout=15)
        try:
            qemu.wait(timeout=90)
        except subprocess.TimeoutExpired:
            qemu.terminate()
            qemu.wait(timeout=30)
        for name in ['disk.qcow2', 'seed.iso', 'key', 'host', 'user-data']:
            path = vm / name
            if path.exists():
                path.unlink()
    text = (reports / 'guest.log').read_text(errors='replace') if (reports / 'guest.log').exists() else ''
    passed = code == 0 and 'HOME_QUOTA_FULL_CHAIN_PASSED' in text and '--- PASS: TestHomeQuotaInstalledFullChain' in text
    (reports / 'result.json').write_text(json.dumps({'identity': identity, 'exit': code, 'passed': passed}, indent=2) + '\n')
    print('PASSED' if passed else 'FAILED', code)
    return 0 if passed else 1


if __name__ == '__main__':
    sys.exit(main())
