#!/usr/bin/env python3
"""One gated, rate-limited BT source; four sources are used in either layout."""
# TEST_CASES: GPLAYOUT-T-001
import http.client
import http.server
import importlib.util
import json
import os
from pathlib import Path
import socket
import socketserver
import struct
import sys
import threading
import time

spec = importlib.util.spec_from_file_location('wire', '/wire.py')
wire = importlib.util.module_from_spec(spec)
spec.loader.exec_module(wire)


def serve(root, index, relay):
    config = json.loads((root / 'fixture.json').read_text())
    item = config['items'][index]
    size, piece = config['size'], config['piece']
    seed_port = 16881 + index
    pace, gate = wire.Pace(config['rate_each']), threading.Event()
    lock = threading.Lock()
    counters = {'index': index, 'bytes': 0, 'connections': 0, 'opened': None, 'first_byte': None, 'last_byte': None}

    class Handler(http.server.BaseHTTPRequestHandler):
        def log_message(self, *args):
            pass

        def do_GET(self):
            if self.path.startswith('/announce'):
                body = wire.enc({'interval': 5, 'complete': 1, 'incomplete': 0,
                                 'peers': socket.inet_aton('127.0.0.1') + struct.pack('!H', seed_port)})
            elif self.path == '/stats':
                with lock:
                    body = json.dumps(counters).encode()
            else:
                self.send_error(404)
                return
            self.send_response(200)
            self.send_header('Content-Length', str(len(body)))
            self.end_headers()
            self.wfile.write(body)

        def do_POST(self):
            if self.path != '/open':
                self.send_error(404)
                return
            with lock:
                counters['opened'] = time.monotonic()
            gate.set()
            self.send_response(200)
            self.send_header('Content-Length', '2')
            self.end_headers()
            self.wfile.write(b'{}')

    class Seed(socketserver.BaseRequestHandler):
        def handle(self):
            c = self.request
            c.settimeout(180)
            try:
                h = wire.exact(c, 68)
                assert h[28:48].hex() == item['infohash']
                with lock:
                    counters['connections'] += 1
                c.sendall(wire.handshake(item['infohash'], b'SOURCE' + str(index).encode()))
                count = (size + piece - 1) // piece
                bits = bytearray([255] * ((count + 7) // 8))
                if count % 8:
                    bits[-1] = 255 << (8 - count % 8) & 255
                wire.send(c, 5, bits)
                wire.send(c, 1)
                with (root / item['name']).open('rb') as f:
                    while True:
                        m = wire.message(c)
                        if not m or m[0] != 6:
                            continue
                        i, off, n = struct.unpack('!III', m[1:])
                        at = i * piece + off
                        assert 0 < n <= 16384 and 0 <= off < piece and at + n <= size
                        if not gate.wait(120):
                            raise TimeoutError('start barrier not released')
                        f.seek(at)
                        b = f.read(n)
                        pace.wait(n)
                        wire.send(c, 7, m[1:9] + b)
                        with lock:
                            now = time.monotonic()
                            counters['first_byte'] = counters['first_byte'] or now
                            counters['last_byte'] = now
                            counters['bytes'] += n
            except (EOFError, OSError):
                pass

    class Relay(http.server.BaseHTTPRequestHandler):
        def log_message(self, *args):
            pass

        def proxy(self):
            path, port = self.path, 9999
            if path.startswith('/fixture/'):
                _, _, num, tail = path.split('/', 3)
                assert num in ['0', '1', '2', '3'] and tail in ['open', 'stats']
                port, path = 8080 + int(num), '/' + tail
            c = http.client.HTTPConnection('127.0.0.1', port, timeout=20)
            try:
                body = self.rfile.read(int(self.headers.get('Content-Length', 0)))
                c.request(self.command, path, body, dict(self.headers))
                r = c.getresponse()
                data = r.read()
                self.send_response(r.status)
                self.send_header('Content-Length', str(len(data)))
                self.end_headers()
                self.wfile.write(data)
            finally:
                c.close()

        do_GET = do_POST = do_PUT = do_DELETE = proxy

    class TCP(socketserver.ThreadingMixIn, socketserver.TCPServer):
        allow_reuse_address = True
        daemon_threads = True

    class Unix(socketserver.ThreadingMixIn, socketserver.UnixStreamServer):
        daemon_threads = True

    servers = [http.server.ThreadingHTTPServer(('127.0.0.1', 8080 + index), Handler), TCP(('127.0.0.1', seed_port), Seed)]
    if relay:
        servers.append(Unix('/ipc/api.sock', Relay))
        os.chmod('/ipc/api.sock', 0o600)
    for server in servers:
        threading.Thread(target=server.serve_forever, daemon=True).start()
    while True:
        time.sleep(10)


if __name__ == '__main__':
    assert sys.argv[1] == 'serve'
    serve(Path(sys.argv[2]), int(sys.argv[3]), sys.argv[4] == '1')
