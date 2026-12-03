"""Disposable QEMU guest for Mail acceptance runs on the nans test server.

One VM per run: a qcow2 overlay on a read-only backing image, a cloud-init
seed with a per-run SSH key, QEMU user networking with only a loopback SSH
port forward. Shutdown is a normal ACPI power-down; a forced quit is used only
when the guest does not stop in time and is recorded as such.
"""
import json
import secrets
import shlex
import shutil
import socket
import subprocess
import time
from pathlib import Path

QEMU = shutil.which('qemu-system-x86_64') or '/usr/bin/qemu-system-x86_64'
QEMU_IMG = shutil.which('qemu-img') or '/usr/bin/qemu-img'
GENISOIMAGE = shutil.which('genisoimage') or '/usr/bin/genisoimage'
GUEST_USER = 'anas-test'


def _free_port():
    with socket.socket() as s:
        s.bind(('127.0.0.1', 0))
        return s.getsockname()[1]


class VM:
    def __init__(self, workdir, backing, *, cpus=4, memory_mib=6144, disk_gib=80, network=False):
        self.dir = Path(workdir)
        self.backing = Path(backing)
        self.cpus, self.memory_mib, self.disk_gib = cpus, memory_mib, disk_gib
        # network=False: QEMU user net with restrict=on (no outbound access).
        self.network = network
        self.name = 'anas-mail-acc-' + secrets.token_hex(4)
        self.port = None
        self.proc = None
        self.disk = self.dir / 'disk.qcow2'

    # -- lifecycle -----------------------------------------------------------
    def create(self):
        self.dir.mkdir(mode=0o700, parents=True, exist_ok=False)
        for key in ('guest-key', 'host-key'):
            subprocess.run(['ssh-keygen', '-q', '-t', 'ed25519', '-N', '', '-C', self.name,
                            '-f', str(self.dir / key)], check=True, timeout=15)
        host_priv = (self.dir / 'host-key').read_text()
        host_pub = (self.dir / 'host-key.pub').read_text().strip()
        guest_pub = (self.dir / 'guest-key.pub').read_text().strip()
        user_data = '\n'.join([
            '#cloud-config',
            'users:',
            f'  - name: {GUEST_USER}',
            '    groups: [sudo]',
            '    shell: /bin/bash',
            '    sudo: ["ALL=(ALL) NOPASSWD:ALL"]',
            '    lock_passwd: true',
            f'    ssh_authorized_keys: ["{guest_pub}"]',
            'ssh_pwauth: false',
            'disable_root: true',
            'package_update: false',
            'package_upgrade: false',
            'ssh_deletekeys: true',
            'ssh_keys:',
            '  ed25519_private: |',
            *['    ' + line for line in host_priv.splitlines()],
            f'  ed25519_public: {host_pub}',
            '',
        ])
        (self.dir / 'user-data').write_text(user_data)
        (self.dir / 'meta-data').write_text(f'instance-id: {self.name}\nlocal-hostname: anas-mail-acceptance\n')
        subprocess.run([GENISOIMAGE, '-quiet', '-output', str(self.dir / 'seed.iso'), '-volid', 'cidata',
                        '-joliet', '-rock', str(self.dir / 'user-data'), str(self.dir / 'meta-data')],
                       check=True, timeout=30)
        subprocess.run([QEMU_IMG, 'create', '-q', '-f', 'qcow2', '-F', 'qcow2', '-b', str(self.backing),
                        str(self.disk), f'{self.disk_gib}G'], check=True, timeout=30)

    def start(self, boot_timeout=300):
        self.port = _free_port()
        (self.dir / 'known_hosts').write_text(
            f'[127.0.0.1]:{self.port} ' + (self.dir / 'host-key.pub').read_text())
        restrict = 'off' if self.network else 'on'
        argv = [QEMU, '-name', self.name, '-machine', 'q35,accel=kvm', '-cpu', 'host',
                '-smp', str(self.cpus), '-m', str(self.memory_mib),
                '-drive', f'file={self.disk},format=qcow2,if=virtio',
                '-drive', f'file={self.dir / "seed.iso"},format=raw,media=cdrom,readonly=on',
                '-netdev', f'user,id=net0,restrict={restrict},ipv6=off,hostfwd=tcp:127.0.0.1:{self.port}-:22',
                '-device', 'virtio-net-pci,netdev=net0,romfile=', '-device', 'virtio-rng-pci',
                '-display', 'none', '-serial', f'file:{self.dir / "serial.log"}', '-monitor', 'none',
                '-qmp', f'unix:{self.dir / "qmp.sock"},server=on,wait=off']
        (self.dir / 'qemu-argv.json').write_text(json.dumps(argv, indent=1))
        log = (self.dir / 'qemu.log').open('ab')
        self.proc = subprocess.Popen(argv, stdin=subprocess.DEVNULL, stdout=log, stderr=subprocess.STDOUT)
        deadline = time.monotonic() + boot_timeout
        probe = f'test -f /var/lib/cloud/instance/boot-finished && test "$(cat /var/lib/cloud/data/instance-id)" = {self.name}'
        while time.monotonic() < deadline:
            if self.proc.poll() is not None:
                raise RuntimeError(f'QEMU exited during boot ({self.proc.returncode}); see {self.dir}/qemu.log')
            try:
                if subprocess.run(self.ssh_argv(probe), stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL,
                                  timeout=10).returncode == 0:
                    return
            except subprocess.TimeoutExpired:
                pass
            time.sleep(2)
        raise RuntimeError('guest boot timed out')

    def _qmp(self, command):
        with socket.socket(socket.AF_UNIX) as s:
            s.settimeout(10)
            s.connect(str(self.dir / 'qmp.sock'))
            f = s.makefile('rw')
            f.readline()
            for name in ('qmp_capabilities', command):
                f.write(json.dumps({'execute': name}) + '\n')
                f.flush()
                while True:
                    reply = json.loads(f.readline())
                    if 'return' in reply or 'error' in reply:
                        break
            return reply

    def stop(self, timeout=180):
        """Power down normally; force quit only on timeout. Returns a result dict."""
        result = {'normal_shutdown': False, 'forced_quit': False, 'qemu_exit': None}
        if self.proc is None or self.proc.poll() is not None:
            result['qemu_exit'] = None if self.proc is None else self.proc.returncode
            return result
        try:
            self._qmp('system_powerdown')
            self.proc.wait(timeout=timeout)
            result['normal_shutdown'] = True
        except Exception:
            result['forced_quit'] = True
            try:
                self._qmp('quit')
                self.proc.wait(timeout=30)
            except Exception:
                self.proc.kill()
                self.proc.wait(timeout=30)
        result['qemu_exit'] = self.proc.returncode
        return result

    def remove_disk(self):
        for name in ('disk.qcow2', 'seed.iso', 'guest-key', 'host-key', 'qmp.sock'):
            (self.dir / name).unlink(missing_ok=True)

    # -- access --------------------------------------------------------------
    def _ssh_opts(self):
        return ['-F', '/dev/null', '-i', str(self.dir / 'guest-key'), '-o', 'BatchMode=yes',
                '-o', 'IdentitiesOnly=yes', '-o', 'StrictHostKeyChecking=yes',
                '-o', f'UserKnownHostsFile={self.dir / "known_hosts"}', '-o', 'GlobalKnownHostsFile=/dev/null',
                '-o', 'ConnectTimeout=5', '-o', 'ServerAliveInterval=10', '-o', 'ServerAliveCountMax=3']

    def ssh_argv(self, command, forwards=()):
        extra = []
        for local, remote in forwards:
            extra += ['-L', f'127.0.0.1:{local}:{remote}']
        return ['ssh', *self._ssh_opts(), *extra, '-p', str(self.port), f'{GUEST_USER}@127.0.0.1', command]

    def copy_to(self, sources, dest, timeout=900):
        subprocess.run(['scp', '-q', '-r', *self._ssh_opts(), '-P', str(self.port), *map(str, sources),
                        f'{GUEST_USER}@127.0.0.1:{dest}'], check=True, timeout=timeout)

    def copy_from(self, source, dest, timeout=900):
        subprocess.run(['scp', '-q', '-r', *self._ssh_opts(), '-P', str(self.port),
                        f'{GUEST_USER}@127.0.0.1:{source}', str(dest)], check=True, timeout=timeout)

    def shell_helper(self):
        """Write ./guest-ssh so a person can inspect a kept VM."""
        path = self.dir / 'guest-ssh'
        path.write_text('#!/bin/sh\nexec ' + shlex.join(self.ssh_argv('')[:-1]) + ' "$@"\n')
        path.chmod(0o700)
