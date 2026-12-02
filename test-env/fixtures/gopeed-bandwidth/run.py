#!/usr/bin/env python3
"""Root-only fixture in a new net/mount namespace; no Docker/NAT/host link changes."""
import base64
import hashlib
import http.server
import importlib.util
import json
import os
from pathlib import Path
import secrets
import socket
import socketserver
import struct
import subprocess
import sys
import threading
import time

ROOT = Path(sys.argv[1]).resolve()
assert os.geteuid() == 0 and ROOT.parent == Path('/tmp') and ROOT.name.startswith('anas-gpd-bandwidth-')
assert os.readlink('/proc/self/ns/net') != os.environ['ANAS_INITIAL_NETNS']
subprocess.run(['mount', '--make-rprivate', '/'], check=True)
spec = importlib.util.spec_from_file_location('wire', ROOT / 'peer.py')
wire = importlib.util.module_from_spec(spec)
spec.loader.exec_module(wire)
SIZE, PIECE = 32 << 20, 256 << 10
source = ROOT / 'payload.bin'
source.write_bytes(os.urandom(SIZE))
payload = source.read_bytes()
INFO = {'name': 'payload.bin', 'piece length': PIECE, 'length': SIZE,
        'pieces': b''.join(hashlib.sha1(payload[i:i+PIECE]).digest() for i in range(0, SIZE, PIECE))}
INFOHASH = hashlib.sha1(wire.enc(INFO)).hexdigest()
TORRENT = wire.enc({'announce': 'http://10.45.0.1:8080/announce', 'info': INFO})
DIGEST = hashlib.sha256(payload).hexdigest()
lock = threading.Lock()
counts = {'source': [0, 0], 'received': [0, 0], 'rejected_handshakes': [0, 0]}
processes, logs = [], []
report = {'source_sha256': DIGEST, 'size': SIZE, 'phases': {}, 'status': 'running'}


def run(*args):
    return subprocess.check_output(args, text=True).strip()


class Tracker(http.server.BaseHTTPRequestHandler):
    def log_message(self, *args):
        pass
    def do_GET(self):
        body = wire.enc({'interval': 3, 'complete': 1, 'incomplete': 0,
                         'peers': socket.inet_aton('10.45.0.1') + struct.pack('!H', 6881)})
        self.send_response(200)
        self.send_header('Content-Length', str(len(body)))
        self.end_headers()
        self.wfile.write(body)


class Seed(socketserver.BaseRequestHandler):
    def handle(self):
        c = self.request
        c.settimeout(180)
        c.setsockopt(socket.IPPROTO_TCP, socket.TCP_NODELAY, 1)
        who = int(self.client_address[0].split('.')[2]) - 1
        try:
            if wire.exact(c, 68)[28:48].hex() != INFOHASH:
                with lock:
                    counts['rejected_handshakes'][who] += 1
                return  # Gopeed may attempt encrypted negotiation first.
            c.sendall(wire.handshake(INFOHASH, b'SOURCE'))
            wire.send(c, 5, b'\xff' * (SIZE // PIECE // 8))
            wire.send(c, 1)
            while True:
                m = wire.message(c)
                if not m or m[0] != 6:
                    continue
                i, off, n = struct.unpack('!III', m[1:])
                at = i * PIECE + off
                assert 0 < n <= 16384 and at + n <= SIZE
                wire.send(c, 7, m[1:9] + payload[at:at+n])
                with lock:
                    counts['source'][who] += n
        except (EOFError, OSError):
            pass


class Server(socketserver.ThreadingMixIn, socketserver.TCPServer):
    allow_reuse_address = True
    daemon_threads = True


def start(args, log_name):
    log = (ROOT / log_name).open('wb')
    logs.append(log)
    p = subprocess.Popen(args, stdout=log, stderr=log)
    processes.append(p)
    return p


def api(pid, token, path, method='GET', data=None):
    helper = """import urllib.request,json,sys
u,t,m,d=sys.argv[1:]
r=urllib.request.Request('http://127.0.0.1:9999/api/v1/'+u,data=None if d=='null' else d.encode(),method=m,headers={'X-Api-Token':t,'Content-Type':'application/json'})
print(urllib.request.urlopen(r,timeout=5).read().decode())
"""
    raw = subprocess.check_output(['nsenter', '-t', str(pid), '-n', '/usr/bin/python3', '-c', helper, path, token, method, json.dumps(data)], text=True, stderr=subprocess.DEVNULL)
    body = json.loads(raw)
    assert body['code'] == 0, body
    return body.get('data')


def measure(kind, seconds=12):
    time.sleep(2)
    with lock:
        before = list(counts[kind])
    at = time.monotonic()
    time.sleep(seconds)
    elapsed = time.monotonic() - at
    with lock:
        after = list(counts[kind])
    bps = [(b-a)/elapsed for a,b in zip(before,after)]
    result = {'seconds': elapsed, 'bytes_per_second': bps, 'total_bytes_per_second': sum(bps)}
    print(json.dumps({kind: result}), flush=True)
    report['phases'][kind] = result
    return result


def leech(index, ip, port=6882):
    h = hashlib.sha256()
    with socket.create_connection((ip, port), timeout=90) as c:
        c.settimeout(90)
        c.setsockopt(socket.IPPROTO_TCP, socket.TCP_NODELAY, 1)
        c.sendall(wire.handshake(INFOHASH, b'LEECH'))
        assert wire.exact(c, 68)[28:48].hex() == INFOHASH
        wire.send(c, 2)
        while True:
            m = wire.message(c)
            if m and m[0] == 1:
                break
        # Pipeline sixteen blocks to exceed the shared cap comfortably.
        positions = list(range(0, SIZE, 16384))
        for pos in range(0, len(positions), 16):
            pending = {}
            for at in positions[pos:pos+16]:
                i, off = divmod(at, PIECE)
                pending[(i,off)] = min(16384, SIZE-at)
                wire.send(c, 6, struct.pack('!III', i, off, pending[(i,off)]))
            blocks = {}
            while pending:
                m = wire.message(c)
                if m and m[0] == 7:
                    i,off = struct.unpack('!II', m[1:9])
                    assert len(m[9:]) == pending.pop((i,off))
                    blocks[(i,off)] = m[9:]
                    if index >= 0:
                        with lock:
                            counts['received'][index] += len(m[9:])
            for key in sorted(blocks):
                h.update(blocks[key])
    assert h.hexdigest() == DIGEST
    if index >= 0:
        report.setdefault('uploads_verified', []).append(index)


try:
    run('ip', 'link', 'set', 'lo', 'up')
    run('ip', 'addr', 'add', '10.45.0.1/32', 'dev', 'lo')
    peers = []
    tokens = []
    for i in range(2):
        p = start(['unshare', '--net', '/bin/sleep', '240'], f'ns-{i}.log')
        time.sleep(.2)
        assert p.poll() is None
        peers.append(p.pid)
        host, peer = f'vethabcde{i}', f'peer{i}'
        run('ip', 'link', 'add', host, 'type', 'veth', 'peer', 'name', peer)
        run('ip', 'link', 'set', peer, 'netns', str(p.pid))
        run('ip', 'addr', 'add', f'10.45.{i+1}.1/24', 'dev', host)
        run('ip', 'link', 'set', host, 'up')
        run('nsenter', '-t', str(p.pid), '-n', 'ip', 'link', 'set', 'lo', 'up')
        run('nsenter', '-t', str(p.pid), '-n', 'ip', 'addr', 'add', f'10.45.{i+1}.2/24', 'dev', peer)
        run('nsenter', '-t', str(p.pid), '-n', 'ip', 'link', 'set', peer, 'up')
        run('nsenter', '-t', str(p.pid), '-n', 'ip', 'route', 'add', '10.45.0.1/32', 'via', f'10.45.{i+1}.1')
        home = ROOT / f'user{i}'
        for name in ['state', 'downloads']:
            (home/name).mkdir(parents=True, mode=0o700)
        token = secrets.token_hex(32)
        tokens.append(token)
        cfg = {'address': '127.0.0.1', 'port': 9999, 'apiToken': token, 'storageDir': str(home/'state'),
               'whiteDownloadDirs': [str(home/'downloads')], 'downloadConfig': {'downloadDir': str(home/'downloads'), 'maxRunning': 1}}
        (home/'config.json').write_text(json.dumps(cfg))
        os.chmod(home/'config.json', 0o600)
        # Processes start after shaping, so the fixture never sends unlimited engine traffic first.
    net = {'Scope': secrets.token_hex(16), 'DownloadBPS': 2<<20, 'UploadBPS': 1<<20,
           'Links': [{'Instance': f'u{i}', 'Interface': f'vethabcde{i}', 'Class': i+2,
                      'DownloadBPS': (1536 if i == 0 else 768)<<10, 'UploadBPS': (768 if i == 0 else 512)<<10} for i in range(2)]}
    (ROOT/'network.json').write_text(json.dumps(net))
    os.chmod(ROOT/'network.json', 0o600)
    env = dict(os.environ, ANAS_RUNTIME_NETWORK_NATIVE='1', ANAS_RUNTIME_NETWORK_CONFIG=str(ROOT/'network.json'))
    subprocess.run([str(ROOT/'network.test'), '-test.run=^TestRuntimeNetworkNativePrivateNamespace$', '-test.v'], env=env, check=True)
    tracker = http.server.ThreadingHTTPServer(('10.45.0.1', 8080), Tracker)
    seed = Server(('10.45.0.1', 6881), Seed)
    for server in [tracker, seed]:
        threading.Thread(target=server.serve_forever, daemon=True).start()
    capacity_at = time.monotonic()
    leech(-1, '10.45.0.1', 6881)
    report['source_capacity_bps'] = SIZE / (time.monotonic()-capacity_at)
    assert report['source_capacity_bps'] > 8*(1<<20), report['source_capacity_bps']
    ids = []
    for i, pid in enumerate(peers):
        home = ROOT/f'user{i}'
        start(['nsenter', '-t', str(pid), '-n', str(ROOT/'gopeed'), '-c', str(home/'config.json')], f'gopeed-{i}.log')
        for retry in range(60):
            try:
                cfg = api(pid, tokens[i], 'config')
                break
            except Exception:
                time.sleep(.2)
        else:
            raise RuntimeError('Gopeed API not ready')
        cfg['protocolConfig']['bt'].update({'listenPort': 6882, 'seedKeep': True})
        api(pid, tokens[i], 'config', 'PUT', cfg)
        ids.append(api(pid, tokens[i], 'tasks', 'POST', {'req': {'url': 'data:application/x-bittorrent;base64,'+base64.b64encode(TORRENT).decode()}, 'opts': {'path': str(home/'downloads'), 'name': 'payload.bin'}}))
    result = measure('source')
    assert 1.5*(1<<20) < result['total_bytes_per_second'] <= 2*(1<<20)*1.08, result
    assert result['bytes_per_second'][1] <= (768<<10)*1.08, result
    deadline = time.monotonic()+75
    while time.monotonic() < deadline:
        if all(api(pid, tokens[i], 'tasks/'+ids[i])['status'] == 'done' for i,pid in enumerate(peers)):
            break
        time.sleep(1)
    else:
        raise RuntimeError('download completion timeout')
    for i in range(2):
        assert hashlib.sha256((ROOT/f'user{i}/downloads/payload.bin').read_bytes()).hexdigest() == DIGEST
    errors = []
    def receive(i):
        try:
            leech(i, f'10.45.{i+1}.2')
        except Exception as e:
            errors.append(repr(e))
    threads = [threading.Thread(target=receive, args=(i,), daemon=True) for i in range(2)]
    for t in threads:
        t.start()
    result = measure('received', 15)
    assert .7*(1<<20) < result['total_bytes_per_second'] <= (1<<20)*1.08, result
    assert result['bytes_per_second'][1] <= (512<<10)*1.08, result
    for t in threads:
        t.join(95)
    assert not errors and all(not t.is_alive() for t in threads), errors
    assert sorted(report['uploads_verified']) == [0,1]
    report['status'] = 'passed'
finally:
    for p in reversed(processes):
        if p.poll() is None:
            p.terminate()
    for p in reversed(processes):
        try:
            p.wait(timeout=5)
        except subprocess.TimeoutExpired:
            p.kill()
            p.wait()
    for log in logs:
        log.close()
    (ROOT/'result.json').write_text(json.dumps(report, indent=2))
    print(json.dumps(report), flush=True)
