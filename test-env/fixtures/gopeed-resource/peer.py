#!/usr/bin/env python3
"""Bounded stdlib HTTP/BT fixture. No public network or Docker operations."""
# TEST_CASES: GPRES-T-001, GPLAYOUT-T-001
import hashlib
import http.client
import http.server
import json
import os
from pathlib import Path
import socket
import socketserver
import struct
import sys
import threading
import time


def enc(v):
    if isinstance(v, int):
        return b'i' + str(v).encode() + b'e'
    if isinstance(v, str):
        v = v.encode()
    if isinstance(v, bytes):
        return str(len(v)).encode() + b':' + v
    return b'd' + b''.join(enc(k) + enc(x) for k, x in sorted(v.items())) + b'e'


class Pace:
    def __init__(self, rate):
        self.rate, self.next, self.lock = rate, 0, threading.Lock()

    def wait(self, n):
        with self.lock:
            self.next = max(time.monotonic(), self.next) + n / self.rate
            target = self.next
        time.sleep(max(0, target - time.monotonic()))


def exact(c, n):
    b = bytearray()
    while len(b) < n:
        p = c.recv(n - len(b))
        if not p:
            raise EOFError('peer disconnected')
        b.extend(p)
    return bytes(b)


def send(c, kind, data=b''):
    c.sendall(struct.pack('!IB', len(data) + 1, kind) + data)


def message(c):
    n, = struct.unpack('!I', exact(c, 4))
    if n > 1 << 20:
        raise ValueError('oversized BT message')
    return exact(c, n) if n else b''


def handshake(infohash, suffix):
    return b'\x13BitTorrent protocol' + bytes(8) + bytes.fromhex(infohash) + (b'-ANRES1-' + suffix).ljust(20, b'0')[:20]


def serve(root):
    cfg = json.loads((root / 'fixture.json').read_text())
    payload = root / 'payload.bin'
    size, piece = cfg['size'], cfg['piece']
    http_pace, bt_pace = Pace(cfg['rate']), Pace(cfg['rate'])
    counters = {'http_bytes': 0, 'bt_bytes': 0, 'bt_connections': 0}
    lock = threading.Lock()

    class Handler(http.server.BaseHTTPRequestHandler):
        def log_message(self, *args):
            pass

        def do_HEAD(self):
            self.do_GET()

        def do_GET(self):
            if self.path.startswith('/announce'):
                data = enc({'interval': 5, 'complete': 1, 'incomplete': 0,
                            'peers': socket.inet_aton('127.0.0.1') + struct.pack('!H', 6881)})
            elif self.path == '/stats':
                with lock:
                    data = json.dumps(counters).encode()
            elif self.path.startswith('/payload'):
                start, end, code = 0, size - 1, 200
                r = self.headers.get('Range')
                if r:
                    lo, hi = r.removeprefix('bytes=').split('-')
                    start, end, code = int(lo), int(hi) if hi else size - 1, 206
                if not 0 <= start <= end < size:
                    self.send_error(416)
                    return
                self.send_response(code)
                self.send_header('Content-Length', str(end - start + 1))
                self.send_header('Accept-Ranges', 'bytes')
                if code == 206:
                    self.send_header('Content-Range', f'bytes {start}-{end}/{size}')
                self.end_headers()
                if self.command == 'HEAD':
                    return
                try:
                    with payload.open('rb') as f:
                        f.seek(start)
                        left = end - start + 1
                        while left:
                            b = f.read(min(left, 32768))
                            http_pace.wait(len(b))
                            self.wfile.write(b)
                            left -= len(b)
                            with lock:
                                counters['http_bytes'] += len(b)
                except (BrokenPipeError, ConnectionResetError):
                    pass
                return
            else:
                self.send_error(404)
                return
            self.send_response(200)
            self.send_header('Content-Length', str(len(data)))
            self.end_headers()
            if self.command != 'HEAD':
                self.wfile.write(data)

    class Relay(http.server.BaseHTTPRequestHandler):
        def log_message(self, *args):
            pass

        def relay(self):
            body = self.rfile.read(int(self.headers.get('Content-Length', 0)))
            c = http.client.HTTPConnection('127.0.0.1', 9999, timeout=20)
            try:
                c.request(self.command, self.path, body, dict(self.headers))
                r = c.getresponse()
                data = r.read()
                self.send_response(r.status)
                self.send_header('Content-Length', str(len(data)))
                self.end_headers()
                self.wfile.write(data)
            finally:
                c.close()

        do_GET = do_POST = do_PUT = do_DELETE = relay

    class UnixServer(socketserver.ThreadingMixIn, socketserver.UnixStreamServer):
        daemon_threads = True

    class Seed(socketserver.BaseRequestHandler):
        def handle(self):
            c = self.request
            c.settimeout(200)
            try:
                h = exact(c, 68)
                if h[28:48].hex() not in cfg['torrents']:
                    raise ValueError('unknown infohash')
                with lock:
                    counters['bt_connections'] += 1
                c.sendall(handshake(h[28:48].hex(), b'SEED'))
                count = (size + piece - 1) // piece
                bits = bytearray([255] * ((count + 7) // 8))
                if count % 8:
                    bits[-1] = 255 << (8 - count % 8) & 255
                send(c, 5, bits)
                send(c, 1)
                with payload.open('rb') as f:
                    while True:
                        m = message(c)
                        if not m or m[0] != 6:
                            continue
                        i, off, n = struct.unpack('!III', m[1:])
                        at = i * piece + off
                        if not (0 < n <= 16384 and 0 <= off < piece and at + n <= size):
                            raise ValueError('invalid block')
                        f.seek(at)
                        b = f.read(n)
                        bt_pace.wait(n)
                        send(c, 7, m[1:9] + b)
                        with lock:
                            counters['bt_bytes'] += n
            except (EOFError, OSError):
                pass

    class TCPServer(socketserver.ThreadingMixIn, socketserver.TCPServer):
        allow_reuse_address = True
        daemon_threads = True

    servers = [http.server.ThreadingHTTPServer(('127.0.0.1', 8080), Handler),
               TCPServer(('127.0.0.1', 6881), Seed), UnixServer('/ipc/api.sock', Relay)]
    os.chmod('/ipc/api.sock', 0o600)
    for s in servers:
        threading.Thread(target=s.serve_forever, daemon=True).start()
    while True:
        time.sleep(10)


def leech(root, torrent):
    cfg = json.loads((root / 'fixture.json').read_text())
    infohash = next(k for k, v in cfg['torrents'].items() if v == torrent)
    received = 0
    h = hashlib.sha256()
    pace = Pace(cfg['rate'])
    started = time.monotonic()
    with socket.create_connection(('127.0.0.1', 6882), timeout=60) as c:
        c.sendall(handshake(infohash, b'LEECH'))
        reply = exact(c, 68)
        assert reply[28:48].hex() == infohash
        send(c, 2)
        while True:
            m = message(c)
            if m and m[0] == 1:
                break
        for at in range(0, cfg['size'], 16384):
            i, off = divmod(at, cfg['piece'])
            n = min(16384, cfg['size'] - at)
            send(c, 6, struct.pack('!III', i, off, n))
            while True:
                m = message(c)
                if m and m[0] == 7:
                    break
            assert struct.unpack('!II', m[1:9]) == (i, off) and len(m[9:]) == n
            h.update(m[9:])
            received += n
            pace.wait(n)
    result = {'bytes': received, 'sha256': h.hexdigest(), 'seconds': time.monotonic() - started,
              'verified': h.hexdigest() == cfg['sha256'], 'source': 'Gopeed peer port 6882'}
    Path('/ipc/leech-result.json').write_text(json.dumps(result))
    assert result['verified'] and received == cfg['size']
    print(json.dumps(result), flush=True)


if __name__ == '__main__':
    if sys.argv[1] == 'serve':
        serve(Path(sys.argv[2]))
    elif sys.argv[1] == 'leech':
        leech(Path(sys.argv[2]), sys.argv[3])
    else:
        raise SystemExit('unknown fixture role')
