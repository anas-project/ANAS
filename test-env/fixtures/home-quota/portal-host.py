#!/usr/bin/env python3
"""Fixed host checks for the portal usage-limit acceptance (FILEACCESS-T-036).

Runs as root inside the disposable portal VM only. The browser script calls it
with one of a few fixed operations; nothing from the page becomes shell text.

  quota                      {"enabled": bool} for the userdata filesystem
  home <user> | share        the qgroup of that Home or the shared directory
  smb-put <user> <n>         sign in over SMB and put a small file (creates the Home)
  smb-fill <user> <MiB>      write MiB over SMB; report disk full and that note.txt survived
  smb-clean <user>           remove the fill file
  audit                      counts of portal storage audit records

The private fixture (0600, root) names the workspace, the samba_fs address and
the test passwords.
"""
# TEST_CASES: FILEACCESS-T-036
from pathlib import Path
import json, os, re, subprocess, sys, tempfile

FIXTURE = Path('/root/portal/host-fixture.json')


def load():
    st = FIXTURE.stat()
    if st.st_uid != 0 or st.st_mode & 0o077:
        raise SystemExit('private fixture required')
    return json.loads(FIXTURE.read_text())


def userdata(f):
    return Path(f['workspace']) / 'userdata' / 'samba_fs'


def qgroup(path):
    out = subprocess.run(['btrfs', 'qgroup', 'show', '-reF', '--raw', str(path)], capture_output=True, text=True)
    if out.returncode != 0:
        return {'enabled': False, 'error': out.stderr.strip()[:200]}
    ino = os.stat(path).st_ino
    subvol = subprocess.run(['btrfs', 'inspect-internal', 'rootid', str(path)], capture_output=True, text=True, check=True).stdout.strip()
    for line in out.stdout.splitlines():
        cols = line.split()
        if cols and cols[0] == '0/' + subvol:
            limit = cols[3]
            return {'enabled': True, 'subvolume': ino == 256, 'rfer': int(cols[1]), 'excl': int(cols[2]), 'max_rfer': None if limit == 'none' else int(limit)}
    return {'enabled': True, 'error': 'qgroup missing'}


def home_path(f, user):
    # The Provider's own record of which directory is this person's Home.
    state = Path(f['workspace']) / 'data/samba_fs/var/anas-file-access'
    for record in state.rglob('*.json'):
        try:
            data = json.loads(record.read_text())
        except Exception:
            continue
        if isinstance(data, dict) and data.get('username', '').lower() == user.lower() and str(data.get('relative', '')).startswith('Home/'):
            return userdata(f) / data['relative']
    path = userdata(f) / 'Home' / user
    if path.is_dir():
        return path
    raise SystemExit('Home not found')


def smb(f, user, commands):
    with tempfile.NamedTemporaryFile('w', delete=False, dir='/root/portal') as auth:
        auth.write('username=%s\npassword=%s\ndomain=%s\n' % (user, f['passwords'][user], f['netbios_domain']))
    os.chmod(auth.name, 0o600)
    try:
        return subprocess.run(['smbclient', '//%s/Home' % f['samba_fs_ip'], '-A', auth.name, '-m', 'SMB3', '-c', commands],
                              capture_output=True, text=True, timeout=300, cwd='/root/portal')
    finally:
        os.unlink(auth.name)


def main():
    f = load()
    op, args = sys.argv[1], sys.argv[2:]
    if op == 'quota':
        print(json.dumps({'enabled': qgroup(userdata(f))['enabled']}))
    elif op == 'home':
        print(json.dumps(qgroup(home_path(f, args[0]))))
    elif op == 'share':
        print(json.dumps(qgroup(userdata(f) / 'Share')))
    elif op == 'smb-put':
        Path('/root/portal/note.txt').write_text('portal acceptance note %s\n' % args[1])
        r = smb(f, args[0], 'put note.txt note.txt')
        if r.returncode != 0:
            raise SystemExit('smb put failed: ' + (r.stdout + r.stderr)[-300:])
        print(json.dumps({'ok': True}))
    elif op == 'smb-fill':
        mib = int(args[1])
        blob = Path('/root/portal/fill.bin')
        with blob.open('wb') as out:
            out.write(os.urandom(mib << 20))
        r = smb(f, args[0], 'put fill.bin fill.bin')
        blob.unlink()
        text = r.stdout + r.stderr
        full = 'NT_STATUS_DISK_FULL' in text or 'Disk quota exceeded' in text
        if r.returncode != 0 and not full:
            raise SystemExit('smb write failed: ' + text[-300:])
        # Qgroup usage changes at the next transaction commit; commit now so
        # the kernel and Core report the write that just happened.
        subprocess.run(['btrfs', 'filesystem', 'sync', str(userdata(f))], capture_output=True, timeout=120)
        note = home_path(f, args[0]) / 'note.txt'
        print(json.dumps({'disk_full': full, 'existing_intact': note.read_text().startswith('portal acceptance note')}))
    elif op == 'smb-clean':
        smb(f, args[0], 'del fill.bin')
        subprocess.run(['btrfs', 'filesystem', 'sync', str(userdata(f))], capture_output=True, timeout=120)
        print(json.dumps({'ok': True}))
    elif op == 'audit':
        counts = {'limit_intent': 0, 'limit_result': 0, 'limit_refused': 0, 'quota_result': 0}
        for log in (Path(f['workspace']) / 'data/user_portal/audit').rglob('*'):
            if not log.is_file():
                continue
            for line in log.read_text(errors='replace').splitlines():
                try:
                    r = json.loads(line)
                except Exception:
                    continue
                if r.get('action') == 'storage.limit.update':
                    counts['limit_intent' if r.get('phase') == 'intent' else 'limit_result'] += 1
                    counts['limit_refused'] += r.get('service') == 'refused'
                elif r.get('action') == 'storage.quota.update' and r.get('phase') == 'result':
                    counts['quota_result'] += 1
        print(json.dumps(counts))
    else:
        raise SystemExit('unknown operation')


if __name__ == '__main__':
    main()
