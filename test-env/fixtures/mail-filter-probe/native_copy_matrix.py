# TEST_CASES: MAILMOD-T-007
"""Explicit disposable DMS: crash the proof/LMTP process around real delivery.

The input is a copy already reconstructed from the actual Rspamd transcript.
Each case has a different private Received nonce; no external mail is used.
This supplements, and does not replace, the actual filtering transcript tests.
"""
import argparse
import email.utils
import errno
import json
import multiprocessing
import os
from pathlib import Path
import pwd
import secrets
import signal
import smtplib
import socket
import struct
import subprocess
import time

from copy_store import CopyStore


def native_send(target, data):
    with smtplib.LMTP('/var/run/dovecot/lmtp', timeout=20) as client:
        return 451 if client.sendmail('', [target], data) else 250


def worker(root, key, target, filtered, received, phase, pipe):
    def checkpoint(current):
        if current == phase:
            pipe.send(current)
            pipe.recv()
    store = CopyStore(root, checkpoint=checkpoint)
    store.prepare(key, target, filtered, received)
    path = Path(root).parent / 'lmtp.sock'
    path.unlink(missing_ok=True)
    postfix = pwd.getpwnam('postfix')
    with socket.socket(socket.AF_UNIX) as listener:
        listener.bind(str(path))
        os.chown(path, 0, postfix.pw_gid)
        os.chmod(path, 0o660)
        listener.listen(8)
        listener.settimeout(30)
        pipe.send('ready')
        # Multiple connections exercise independently authenticated LMTP calls.
        for _ in range(4):
            try:
                conn, _ = listener.accept()
            except socket.timeout:
                return
            with conn, conn.makefile('rwb', buffering=0) as stream:
                pid, uid, _ = struct.unpack('3i', conn.getsockopt(socket.SOL_SOCKET, socket.SO_PEERCRED, 12))
                assert pid > 0 and uid == postfix.pw_uid
                conn.settimeout(20)
                stream.write(b'220 native copy matrix\r\n')
                recipient = False
                while True:
                    line = stream.readline(4097)
                    if not line:
                        break
                    assert len(line) <= 4096
                    if line.upper().startswith(b'LHLO '):
                        stream.write(b'250 native matrix\r\n')
                    elif line.upper() == b'MAIL FROM:<>\r\n':
                        recipient = False
                        stream.write(b'250 sender\r\n')
                    elif line.lower() == ('rcpt to:<' + target + '>\r\n').encode():
                        recipient = True
                        stream.write(b'250 recipient\r\n')
                    elif line.upper() == b'DATA\r\n' and recipient:
                        stream.write(b'354 continue\r\n')
                        data = bytearray()
                        while True:
                            row = stream.readline(65537)
                            assert row and len(row) <= 65536 and len(data) <= 1 << 20
                            if row == b'.\r\n':
                                break
                            data.extend(row[1:] if row.startswith(b'..') else row)
                        result = store.deliver(key, target, bytes(data), native_send)
                        stream.write((str(result) + ' durable result\r\n').encode())
                    elif line.upper() == b'QUIT\r\n':
                        stream.write(b'221 done\r\n')
                        break
                    else:
                        stream.write(b'550 invalid matrix command\r\n')


def client(root, target, incoming):
    postfix = pwd.getpwnam('postfix')
    program = """import smtplib,sys
try:
 with smtplib.LMTP(sys.argv[1],timeout=20) as c:
  result=c.sendmail('',[sys.argv[2]],sys.stdin.buffer.read())
  print(next(iter(result.values()))[0] if result else 250)
except smtplib.SMTPResponseException as e:print(e.smtp_code)
"""
    return subprocess.Popen(['python3', '-c', program, str(Path(root).parent / 'lmtp.sock'), target],
                            stdin=subprocess.PIPE, stdout=subprocess.PIPE, stderr=subprocess.PIPE,
                            user=postfix.pw_uid, group=postfix.pw_gid, extra_groups=[]), incoming


def count(target, nonce):
    data = subprocess.check_output(['/usr/bin/doveadm', 'search', '-u', target, 'HEADER', 'Received', nonce])
    return len(data.splitlines())


def run(root, target, filtered):
    context = multiprocessing.get_context('spawn')
    phases = [name + '.' + step for name in ('info', 'filtered.eml', 'ready', 'delivery.eml', 'started', 'completed') for step in ('before_commit', 'after_commit', 'durable')]
    phases += ['before_native', 'after_native', 'before_response']
    results = []
    for phase in phases:
        directory = root / phase
        # The socket's parent must be traversable by Postfix; the proof directory
        # itself remains root-only. No source or private copy is made readable.
        directory.mkdir(mode=0o711)
        proof = directory / 'proof'
        key, nonce = secrets.token_hex(32), secrets.token_hex(32)
        received = ('Received: by anas-controlled-intake (' + nonce + '); ' + email.utils.formatdate(usegmt=True)).encode()
        incoming = b'Received: discarded untrusted local trace\r\n' + filtered
        parent, child = context.Pipe()
        process = context.Process(target=worker, args=(proof, key, target, filtered, received, phase, child))
        current_client = None
        process.start()
        try:
            assert parent.poll(20), phase + ' did not start'
            first = parent.recv()
            if first == 'ready':
                current_client, data = client(proof, target, incoming)
                current_client.stdin.write(data)
                current_client.stdin.close()
                current_client.stdin = None
                assert parent.poll(30), phase + ' was not reached'
                first = parent.recv()
            assert first == phase
            process.kill()
            process.join(5)
            assert process.exitcode == -signal.SIGKILL
            if current_client:
                current_client.communicate(timeout=25)
            started, completed = (proof / key / 'started').exists(), (proof / key / 'completed').exists()
            parent.close()
            parent, child = context.Pipe()
            process = context.Process(target=worker, args=(proof, key, target, filtered, received, None, child))
            process.start()
            assert parent.poll(20) and parent.recv() == 'ready'
            expected = 250 if completed or not started else 451
            # Concurrent protocol calls after restart must agree, and the actual
            # Dovecot copy count must never increase beyond one.
            clients = [client(proof, target, incoming) for _ in range(4)]
            for p, data in clients:
                p.stdin.write(data); p.stdin.close(); p.stdin = None
            for p, _ in clients:
                output, _ = p.communicate(timeout=30)
                assert p.returncode == 0 and output.strip() == str(expected).encode(), phase
            process.join(5)
            assert process.exitcode == 0
            copies = count(target, nonce)
            assert copies <= 1 and (expected != 250 or copies == 1), phase
            results.append({'boundary': phase, 'reply': expected, 'native_copies': copies})
            print('PASS native LMTP process kill/restart ' + phase, flush=True)
        finally:
            if process.is_alive():
                process.kill()
            process.join(5)
            if current_client and current_client.poll() is None:
                current_client.kill(); current_client.communicate()
            parent.close()
    # An actual small tmpfs, supplied only by the disposable fixture, exercises
    # ENOSPC without filling the host filesystem or mocking fsync/write.
    quota = Path('/proof-quota')
    capacity = os.statvfs(quota)
    assert capacity.f_blocks * capacity.f_frsize <= 65536
    quota.chmod(0o711)
    proof = quota / 'proof'
    store = CopyStore(proof)
    filler = quota / 'fill'
    exhausted = False
    with filler.open('wb', buffering=0) as stream:
        try:
            while True:
                stream.write(b'x' * 4096)
        except OSError as exc:
            assert exc.errno == errno.ENOSPC
            exhausted = True
    assert exhausted
    key, nonce = secrets.token_hex(32), secrets.token_hex(32)
    received = ('Received: by anas-controlled-intake (' + nonce + '); ' + email.utils.formatdate(usegmt=True)).encode()
    try:
        store.prepare(key, target, filtered, received)
        raise AssertionError('full proof filesystem unexpectedly prepared')
    except OSError as exc:
        assert exc.errno == errno.ENOSPC
    assert not (proof / key / 'ready').exists() and count(target, nonce) == 0
    filler.unlink()
    parent, child = context.Pipe()
    process = context.Process(target=worker, args=(proof, key, target, filtered, received, None, child))
    process.start()
    try:
        assert parent.poll(20) and parent.recv() == 'ready'
        clients = [client(proof, target, b'Received: discarded trace\r\n' + filtered) for _ in range(4)]
        for p, data in clients:
            p.stdin.write(data); p.stdin.close(); p.stdin = None
        for p, _ in clients:
            output, _ = p.communicate(timeout=30)
            assert p.returncode == 0 and output.strip() == b'250'
        process.join(5)
        assert process.exitcode == 0 and count(target, nonce) == 1
        results.append({'boundary': 'actual-tmpfs-enospc-and-recovery', 'reply': 250, 'native_copies': 1})
        print('PASS actual proof filesystem ENOSPC, no completion, recovery and one native copy', flush=True)
    finally:
        if process.is_alive():
            process.kill()
        process.join(5)
        parent.close()
    return results


if __name__ == '__main__':
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('input')
    args = parser.parse_args()
    assert os.environ.get('MAIL_DMS_BOUND_COPY_PROBE') == '1'
    cfg = json.loads(Path(args.input).read_text())
    root = Path(cfg['root'])
    assert str(root).startswith('/var/mail-state/anas-native-copy-matrix-') and not root.exists()
    root.mkdir(mode=0o711)
    outcome = run(root, cfg['target'], Path(cfg['filtered']).read_bytes())
    (root / 'result.json').write_text(json.dumps({'passed': True, 'scope': 'real native LMTP proof process boundaries using a previously verified Rspamd copy', 'cases': outcome}, indent=2))
    print('PASS all 21 native protocol process boundaries and concurrent replay', flush=True)
