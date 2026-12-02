#!/usr/bin/env python3
# TEST_CASES: MAILMOD-T-110
"""Owned, predeclared four-canary peer. No queue/control-plane operations.

This process is started only by the independently frozen T110 guest runner.
Complete received DATA bytes are saved before the corresponding SMTP reply.
Private event files include actual wire details; stdout contains counts only.
"""
import base64
import ctypes
import datetime as dt
import email
import email.policy
import hashlib
import ipaddress
import json
import os
from pathlib import Path
import re
import signal
import socket
import ssl
import sys
import tempfile
import threading
import time


def publish_ready(root, value):
    """Publish one complete private identity without replacing any ready path."""
    if sys.platform != 'linux':
        raise RuntimeError('ready-publish-platform-unavailable')
    libc = ctypes.CDLL(None, use_errno=True)
    rename = getattr(libc, 'renameat2', None)
    if rename is None:
        raise RuntimeError('ready-publish-noreplace-unavailable')
    rename.argtypes = [ctypes.c_int, ctypes.c_char_p, ctypes.c_int, ctypes.c_char_p, ctypes.c_uint]
    rename.restype = ctypes.c_int
    fd, temporary = tempfile.mkstemp(prefix='.ready-', suffix='.tmp', dir=root)
    try:
        with os.fdopen(fd, 'w') as out:
            os.fchmod(out.fileno(), 0o600)
            json.dump(value, out);out.flush();os.fsync(out.fileno())
        if rename(-100, os.fsencode(temporary), -100, os.fsencode(root/'ready.json'), 1) != 0:
            raise OSError(ctypes.get_errno(), 'ready-publish-noreplace-failed')
        directory = os.open(root, os.O_RDONLY | os.O_DIRECTORY | os.O_NOFOLLOW | os.O_CLOEXEC)
        try:
            os.fsync(directory)
        finally:
            os.close(directory)
    finally:
        try:
            os.unlink(temporary)
        except FileNotFoundError:
            pass


os.umask(0o077)
j = json.load(sys.stdin)
assert set(j) == {'root','host','ip','cert','key','sender','canaries','credentials'}
root = Path(j['root'])
assert re.fullmatch(r'/run/anas-t098-[a-f0-9]{24}', str(root)) and not root.exists()
assert j['host'] == 'mailstore.nan.hlong.wang'
assert ipaddress.ip_address(j['ip']).version == 4 and ipaddress.ip_address(j['ip']).is_private
assert re.fullmatch(r'[a-z0-9._+-]+@nan\.hlong\.wang', j['sender'])
for field in ['cert','key']:
    p = Path(j[field])
    assert p.is_absolute() and '..' not in p.parts
assert set(j['canaries']) == {'connection','rate','quota','permanent'}
by_recipient = {}
for kind, item in j['canaries'].items():
    assert set(item) == {'marker','recipient','message_id','subject','body'}
    assert re.fullmatch(r'[a-f0-9]{24}', item['marker'])
    assert item['recipient'] == 't110-'+kind+'-'+item['marker']+'@controlled.invalid'
    assert item['message_id'] == '<t110-'+kind+'-'+item['marker']+'@nan.hlong.wang>'
    assert item['subject'] == 'ANAS T110 '+kind+' '+item['marker']
    assert item['body'] == 'Controlled outbound results '+kind+' '+item['marker']+'\n'
    assert item['recipient'] not in by_recipient
    by_recipient[item['recipient']] = kind
assert set(j['credentials']) == {'username','password'}
assert j['credentials']['username'] == 't098-relay_a'
assert isinstance(j['credentials']['password'], str) and len(j['credentials']['password']) >= 32
root.mkdir(mode=0o700)
ctx = ssl.SSLContext(ssl.PROTOCOL_TLS_SERVER)
ctx.minimum_version = ssl.TLSVersion.TLSv1_2
ctx.load_cert_chain(j['cert'], j['key'])
done = threading.Event()
lock = threading.RLock()
threads = []
connections = set()
events = []
attempts = {kind: 0 for kind in j['canaries']}
accepted = {kind: 0 for kind in j['canaries']}


def stamp():
    return dt.datetime.now(dt.timezone.utc).isoformat()


def identity():
    p = Path('/proc')/str(os.getpid())
    return {'pid': os.getpid(), 'starttime': (p/'stat').read_text().rsplit(')', 1)[1].split()[19],
            'exe': os.readlink(p/'exe'), 'cmdline_sha256': hashlib.sha256((p/'cmdline').read_bytes()).hexdigest()}


def record(row):
    with lock:
        row = dict(row, sequence=len(events)+1, observed_at=stamp(), monotonic_ns=time.monotonic_ns())
        with (root/'events.jsonl').open('a') as out:
            os.fchmod(out.fileno(), 0o600)
            out.write(json.dumps(row, separators=(',', ':'))+'\n');out.flush();os.fsync(out.fileno())
        events.append(row)


def save_data(kind, number, raw):
    name = 'data-'+kind+'-'+str(number)+'.eml'
    with (root/name).open('xb') as f:
        os.fchmod(f.fileno(), 0o600);f.write(raw);f.flush();os.fsync(f.fileno())
    return {'raw_file': name, 'raw_bytes': len(raw), 'raw_sha256': hashlib.sha256(raw).hexdigest()}


def session(raw):
    conn = raw
    stream = None
    secure = False
    authenticated = False
    sender = None
    selected = None
    receiving = False
    try:
        conn.settimeout(20)
        stream = conn.makefile('rb')
        def send(value):
            conn.sendall(value.encode('ascii')+b'\r\n')
        def line():
            value = stream.readline(65537)
            if not value:
                return None
            assert len(value) <= 65536 and value.endswith(b'\r\n')
            return value[:-2].decode('ascii')
        send('220 controlled owned T110 relay')
        while not done.is_set():
            value = line()
            if value is None:
                return
            if value.startswith('EHLO ') or value.startswith('HELO '):
                send('250-controlled\r\n250 AUTH PLAIN' if secure else '250-controlled\r\n250 STARTTLS')
            elif value == 'STARTTLS' and not secure:
                send('220 Begin TLS');stream.close()
                old = conn;conn = ctx.wrap_socket(conn, server_side=True);stream = conn.makefile('rb');secure = True
                with lock:
                    connections.discard(old);connections.add(conn)
            elif (value == 'AUTH PLAIN' or value.startswith('AUTH PLAIN ')) and secure:
                encoded = value[11:] if value.startswith('AUTH PLAIN ') else ''
                if not encoded:
                    send('334 ');encoded = line()
                parts = base64.b64decode(encoded, validate=True).decode().split('\0')
                wanted = j['credentials']
                authenticated = len(parts) == 3 and parts[0] in ['', wanted['username']] and parts[1:] == [wanted['username'], wanted['password']]
                send('235 2.7.0 authenticated' if authenticated else '535 5.7.8 rejected')
                if not authenticated:
                    record({'event': 'authentication-rejected', 'mode': 'starttls'});return
            elif value.startswith('MAIL FROM:') and authenticated:
                sender = value.removeprefix('MAIL FROM:').split(' ', 1)[0]
                assert sender == '<'+j['sender']+'>'
                selected = None;send('250 2.1.0 sender')
            elif value.startswith('RCPT TO:') and authenticated and sender:
                address = value.removeprefix('RCPT TO:').split(' ', 1)[0]
                assert address.startswith('<') and address.endswith('>')
                kind = by_recipient.get(address[1:-1])
                if kind is None:
                    record({'event': 'unexpected-recipient', 'mode': 'starttls'});send('550 5.1.1 outside exact owned recipients');continue
                if kind == 'permanent':
                    with lock:
                        attempts[kind] += 1;number = attempts[kind]
                    record({'event': 'permanent-rejected', 'kind': kind, 'attempt': number, 'smtp_code': 550,
                            'enhanced_status': '5.1.1', 'reply': '550 5.1.1 owned recipient rejected',
                            'authenticated': True, 'mode': 'starttls', 'tls': conn.version(),
                            'sender': sender, 'recipient': address, 'DATA_received': False})
                    selected = None;send('550 5.1.1 owned recipient rejected');continue
                assert selected is None
                selected = kind;send('250 2.1.5 recipient')
            elif value == 'DATA' and authenticated and sender and selected:
                receiving = True;send('354 send message');body = bytearray()
                while True:
                    chunk = stream.readline(65537)
                    assert chunk and len(chunk) <= 65536 and chunk.endswith(b'\r\n')
                    if chunk == b'.\r\n':
                        break
                    if chunk.startswith(b'..'):
                        chunk = chunk[1:]
                    body.extend(chunk);assert len(body) < 131072
                raw_body = bytes(body);item = j['canaries'][selected]
                msg = email.message_from_bytes(raw_body, policy=email.policy.default)
                wanted_headers = {'From': j['sender'], 'To': item['recipient'], 'Subject': item['subject'], 'Message-ID': item['message_id']}
                assert all(msg.get_all(key) == [value] for key, value in wanted_headers.items())
                plain = msg.get_body(preferencelist=('plain',))
                assert plain is not None and plain.get_content().replace('\r\n', '\n') == item['body']
                with lock:
                    attempts[selected] += 1;number = attempts[selected]
                    binding = save_data(selected, number, raw_body)
                    temporary = selected in ['rate', 'quota'] and number == 1
                    if not temporary:
                        accepted[selected] += 1
                    code = 451 if temporary else 250
                    reply = ('451 4.7.0 Rate limit exceeded' if selected == 'rate' else '451 4.7.0 Account quota exceeded') if temporary else '250 2.0.0 controlled peer persisted'
                    record(dict(binding, event='temporary-rejected' if temporary else 'accepted', kind=selected,
                                attempt=number, smtp_code=code, enhanced_status='4.7.0' if temporary else '2.0.0',
                                reply=reply, authenticated=True, mode='starttls', tls=conn.version(),
                                sender=sender, recipient='<'+item['recipient']+'>', body_exact=True,
                                saved_before_reply=True))
                send(reply);receiving = False;sender = None;selected = None
            elif value == 'RSET':
                sender = None;selected = None;send('250 reset')
            elif value == 'NOOP':
                send('250 ok')
            elif value == 'QUIT':
                send('221 bye');return
            else:
                record({'event': 'unexpected-protocol-command', 'mode': 'starttls'})
                send('530 authentication required')
    except (TimeoutError, socket.timeout) as error:
        if receiving or sender or selected:
            record({'event': 'session-error', 'mode': 'starttls', 'error_type': type(error).__name__})
    except Exception as error:
        if not done.is_set():
            record({'event': 'session-error', 'mode': 'starttls', 'error_type': type(error).__name__})
    finally:
        with lock:
            connections.discard(conn);connections.discard(raw)
        try:
            if stream is not None:stream.close()
        except Exception:pass
        try:conn.close()
        except Exception:pass


listener = socket.socket()
listener.setsockopt(socket.SOL_SOCKET, socket.SO_REUSEADDR, 1)
listener.bind((j['ip'], 2587));listener.listen(8);listener.settimeout(.5)

def accept_loop():
    while not done.is_set():
        try:
            conn, _ = listener.accept()
        except socket.timeout:
            continue
        except OSError:
            return
        with lock:
            if len(connections) >= 16:
                record({'event': 'connection-bound-exceeded'});conn.close();continue
            connections.add(conn)
        thread = threading.Thread(target=session, args=(conn,), daemon=True)
        threads.append(thread);thread.start()

signal.signal(signal.SIGTERM, lambda *_: done.set())
signal.signal(signal.SIGINT, lambda *_: done.set())
accept_thread = threading.Thread(target=accept_loop, daemon=True);accept_thread.start()
publish_ready(root, identity())
while not done.wait(.2):
    pass
listener.close();accept_thread.join(timeout=2)
with lock:
    open_connections = list(connections)
for conn in open_connections:
    try:conn.shutdown(socket.SHUT_RDWR)
    except OSError:pass
    conn.close()
for thread in threads:
    thread.join(timeout=2)
assert not any(thread.is_alive() for thread in threads)
print(json.dumps({'stopped': True, 'accepted': sum(accepted.values()),
                  'permanent_rejections': attempts['permanent'],
                  'temporary_rejections': sum(row['event'] == 'temporary-rejected' for row in events)}))
