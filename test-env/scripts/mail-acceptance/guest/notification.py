#!/usr/bin/env python3
# TEST_CASES: MAILMOD-T-131, MAILMOD-T-132
"""Notification-only public endpoint for an isolated Mail VM. No public login or admin API."""
import hashlib
import hmac
import http.client
import ipaddress
import json
import re
import secrets
import socket
import ssl
import subprocess
import sys
import tempfile
import threading
import time
import traceback
import urllib.error
import urllib.request
from contextlib import contextmanager
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
from pathlib import Path

import cloud_intake as ci
import notification_checks
import source_enable as se
import transfer as t
import vps_intake as vi

PATH = '/api/ingress/notify'
FIELDS = {'schema', 'source_id', 'generation', 'notification_id', 'message_id', 'mailbox_id', 'endpoint'}
VPS = t.OUT.name == 't132'


def private_certificate(host):
    """Cover the assigned host on the VM's internal TLS listener, using only its disposable CA."""
    certs = t.TRUST.parent
    ca = certs.parent / 'ca'
    key = certs / (t.DOMAIN + '.key')
    leaf = certs / (t.DOMAIN + '.crt')
    t.require(re.fullmatch(r'[a-z0-9-]+\.trycloudflare\.com', host), 'unexpected tunnel hostname')
    with tempfile.TemporaryDirectory(dir=certs) as tmp:
        csr, ext, crt = (Path(tmp) / suffix for suffix in ('request', 'extensions', 'leaf'))
        ext.write_text(f'subjectAltName=DNS:{t.DOMAIN},DNS:*.{t.DOMAIN},DNS:{host}\n')
        t.sh(['openssl', 'req', '-new', '-key', key, '-subj', '/CN=' + t.DOMAIN, '-out', csr])
        t.sh(['openssl', 'x509', '-req', '-in', csr, '-CA', ca / 'ca.crt', '-CAkey', ca / 'ca.key',
              '-set_serial', '0x' + secrets.token_hex(16), '-days', '1', '-extfile', ext, '-out', crt])
        t.sh(['openssl', 'verify', '-CAfile', ca / 'ca.crt', '-verify_hostname', host, crt])
        crt.chmod(0o644)
        crt.replace(leaf)
    t.check('VM private certificate covers the assigned hostname', sha256=hashlib.sha256(leaf.read_bytes()).hexdigest())


def reconcile_private_dns(host, done):
    """Core waits for Samba during apply. Its test zone only owns the original private name."""
    cmd = ['docker', 'exec', 'acc_samba_dc']
    public = f'inner/{host}/mail'

    def domains():
        entries = t.sh(cmd + ['printenv', 'DOMAINS']).strip().split(',')
        return entries if entries.count(public) == 1 else None

    entries = t.wait('Samba container for the notification deployment', domains, 1800, 3)
    entries[entries.index(public)] = f'inner/mail.{t.DOMAIN}/mail'
    # The standard reconciler holds its own lock and still verifies all managed records.
    t.sh(cmd + ['env', 'DOMAINS=' + ','.join(entries), 'bash', '/usr/local/bin/anas_zone.sh'], timeout=180)
    done.set()


class Bridge(ThreadingHTTPServer):
    def __init__(self):
        super().__init__(('127.0.0.1', 0), Receiver)
        self.events = []
        self.saved = {}
        self.key = None
        self.mode = 'pass'
        self.lock = threading.Lock()
        self.ctx = ssl.create_default_context(cafile=str(t.TRUST))
        self.probe = secrets.token_hex(12)

    def forward(self, raw, timestamp, signature):
        # No remote path, Host, cookies, redirects or other headers are passed through.
        conn, _ = self.local_mail(10)
        try:
            conn.request('POST', PATH, raw, {'Host': self.origin.removeprefix('https://'), 'Content-Type': 'application/json',
                         'X-ANAS-Mail-Time': timestamp, 'X-ANAS-Mail-Signature': signature})
            response = conn.getresponse()
            return response.status, response.read(1025)
        finally:
            conn.close()

    def replay(self, message_id, tamper=False):
        raw, timestamp, signature, _ = self.saved[message_id]
        if tamper:
            signature = ('1' if signature[0] == '0' else '0') + signature[1:]
        return self.forward(raw, timestamp, signature)[0]

    def local_mail(self, timeout):
        # Always connect directly to the guest's Traefik, even after the hostname changes.
        origin = t.module_env('mail')['MAIL_URL']
        t.require(origin in (t.ORIGIN['mail'], self.origin), 'unexpected rendered Mail origin')
        host = origin.removeprefix('https://').split(':')[0]
        conn = http.client.HTTPSConnection(t.ENTRY_IP, t.PORT, context=self.ctx, timeout=timeout)
        raw = socket.create_connection((t.ENTRY_IP, t.PORT), timeout=timeout)
        conn.sock = self.ctx.wrap_socket(raw, server_hostname=host)
        return conn, origin


class Receiver(BaseHTTPRequestHandler):
    protocol_version = 'HTTP/1.1'

    def log_message(self, *_):
        pass

    def do_POST(self):
        bridge = self.server
        self.connection.settimeout(10)
        if self.path != PATH or self.headers.get_content_type() != 'application/json':
            self.send_error(404)
            return
        length = self.headers.get('Content-Length', '')
        if not length.isdecimal() or not 0 < int(length) <= 4096 or 'Transfer-Encoding' in self.headers:
            self.send_error(413)
            return
        raw = self.rfile.read(int(length))
        timestamp = self.headers.get('X-ANAS-Mail-Time', '')
        signature = self.headers.get('X-ANAS-Mail-Signature', '')
        if (not bridge.key or not re.fullmatch(r'\d{10}', timestamp) or abs(time.time() - int(timestamp)) > 300
                or not re.fullmatch(r'[a-f0-9]{64}', signature)
                or not hmac.compare_digest(signature, hmac.digest(bridge.key, timestamp.encode() + b'.' + raw, 'sha256').hex())):
            self.send_response(401)
            self.send_header('X-ANAS-Probe', bridge.probe)
            self.send_header('Content-Length', '0')
            self.end_headers()
            return
        body = json.loads(raw)
        if set(body) != FIELDS or body['endpoint'] != bridge.origin + PATH:
            self.send_error(400)
            return
        mid = body['message_id']
        with bridge.lock:
            attempt = 1 + sum(e['message_id'] == mid for e in bridge.events)
            mode = bridge.saved.setdefault(mid, (raw, timestamp, signature, bridge.mode))[3]
            event = dict(body, at=time.time(), mode=mode, status=0, body_sha256=hashlib.sha256(raw).hexdigest())
            bridge.events.append(event)
        if mode == 'retry' and attempt == 1:
            # Send a real response prefix then stall past the five-second sender deadline.
            event['status'] = 202
            self.send_response(202)
            self.send_header('Content-Type', 'application/json')
            self.send_header('Cache-Control', 'no-store, no-transform')
            self.send_header('Transfer-Encoding', 'chunked')
            self.send_header('X-Accel-Buffering', 'no')
            self.end_headers()
            # A fixed-length short response is buffered by the tunnel. Stream a
            # partial JSON body under the receipt limit so clients see the headers.
            try:
                for i in range(16):
                    self.wfile.write(b'40\r\n' + (b'{' if not i else b' ') + b' ' * 63 + b'\r\n')
                    self.wfile.flush()
                    time.sleep(0.45)
                self.wfile.write(b'0\r\n\r\n')
            except (BrokenPipeError, ConnectionResetError):
                pass
            return
        if mode == 'pass':
            status, data = bridge.forward(raw, timestamp, signature)
            if status == 202:
                # Check after the actual handler responded, before returning the ACK to the source.
                event['recorded'] = t.sql("SELECT count(*) FROM mail.ingress_notice "
                                          f"WHERE body_sha256='{event['body_sha256']}'") == '1'
        else:
            status, data = (429 if mode == 'retry' and attempt == 2 else 503), b'{}'
        event['status'] = status
        self.send_response(status)
        self.send_header('Content-Type', 'application/json')
        self.send_header('Content-Length', str(len(data)))
        self.end_headers()
        self.wfile.write(data)


def reachable(bridge):
    # The guest resolver can cache NXDOMAIN for newly created tunnel names.
    # Use the same public DNS-over-HTTPS service as the MX probe, keeping TLS and SNI.
    host = bridge.origin.removeprefix('https://')
    req = urllib.request.Request(f'https://cloudflare-dns.com/dns-query?name={host}&type=A',
                                 headers={'Accept': 'application/dns-json'})
    conn = http.client.HTTPSConnection(host, timeout=12)
    try:
        with urllib.request.urlopen(req, timeout=12) as r:
            ips = [ipaddress.IPv4Address(a['data']) for a in json.load(r).get('Answer', []) if a['type'] == 1]
        if not ips or not ips[0].is_global:
            return False
        raw = socket.create_connection((str(ips[0]), 443), timeout=12)
        conn.sock = ssl.create_default_context().wrap_socket(raw, server_hostname=host)
        conn.request('POST', PATH, b'{}', {'Content-Type': 'application/json', 'User-Agent': 'anas-acceptance/1'})
        response = conn.getresponse()
        return response.status == 401 and response.getheader('X-ANAS-Probe') == bridge.probe
    except (OSError, http.client.HTTPException):
        return False
    finally:
        conn.close()


@contextmanager
def tunnel(bridge):
    binary = Path('/home/anas-test/inputs/cloudflared')
    binary.chmod(0o700)
    config = t.OUT / 'cloudflared.yml'
    config.write_text('{}\n')
    args = [str(binary), '--config', str(config), 'tunnel', '--no-autoupdate', '--metrics', '127.0.0.1:0',
            '--protocol', 'http2', '--url', 'http://127.0.0.1:' + str(bridge.server_port)]
    for attempt, delay in enumerate((0, 90, 180)):
        time.sleep(delay)
        path = t.OUT / f'tunnel-{attempt}.log'
        with path.open('w') as log, subprocess.Popen(args, stderr=log, stdout=log) as proc:
            try:
                def ready():
                    return proc.poll() is not None or re.search(
                        r'https://([a-z0-9-]+)\.trycloudflare\.com', path.read_text())
                match = t.wait('temporary notification address', ready, 80, 1)
                if match is True:
                    if 'status 429' in path.read_text() and attempt < 2:
                        print('tunnel creation rate limited, waiting before retry', flush=True)
                        continue
                    raise RuntimeError('tunnel stopped before connecting')
                bridge.origin = match[0]
                threading.Thread(target=bridge.serve_forever, daemon=True).start()
                try:
                    t.wait('public endpoint denies unsigned POST', lambda: reachable(bridge), 120, 3)
                    t.check('public notification endpoint reachable and requires authentication', origin=bridge.origin)
                    yield match[1]
                    return
                finally:
                    bridge.shutdown()
            finally:
                proc.terminate()
                try:
                    proc.wait(15)
                except subprocess.TimeoutExpired:
                    proc.kill()


def main(bridge):
    instance = Path('/var/lib/cloud/data/instance-id').read_text().strip()
    t.require(t.PREFIX == 'acc_' and re.fullmatch(r'anas-mail-acc-[a-f0-9]{8}', instance),
              'notification test requires a disposable acceptance VM')
    t.require(t.DOMAIN == ('vps.nan.hlong.wang' if VPS else 'nan.hlong.wang'), 'test domain required')
    se._disable_dnsbl()
    primary = f'{se.USERNAME}@{t.DOMAIN}'
    with tunnel(bridge) as label:
        admin, _ = se.seed_admin()
        revision = se.call(admin, '/api/setup')['state']['revision']
        draft = vi.vps_draft() if VPS else se.worker_draft(ci.GIB)
        draft.update(notification_url=bridge.origin, notification_secret_ref='secrets.MAIL_NOTIFY')
        revision = se.save_draft(admin, revision, draft)
        se.drop_direct_receipt(admin)
        se.core('config', 'set', '-w', se.host.WORKSPACE, '--json', 'mail.domain_prefix', 'acc-' + label)
        host = bridge.origin.removeprefix('https://')
        private_certificate(host)
        dns_ready = threading.Event()
        threading.Thread(target=reconcile_private_dns, args=(host, dns_ready), daemon=True).start()
        admin.local_mail = bridge.local_mail
        if VPS:
            vi.internal_dns_record()
            source = vi.install_vps(admin, revision)
        else:
            source = se.install_worker(admin, revision, se.read_tokens(), 'anas-acc-' + secrets.token_hex(5), ci.GIB)
            revision, draft = se.save_source_address(admin, revision, draft, source)
        t.require(dns_ready.wait(30), 'private Mail DNS record verified by Samba')
        bridge.key = bytes.fromhex(ci.credentials(source['id'])['notification'])
        box_id = se.own_box(admin, primary)['id']
        before = se.summary(se.verify(admin, revision))['checks']['notification']
        t.require(before != 'passed', 'configuration alone cannot prove delivery')
        se.inbound_verify(admin, revision, source['id'], box_id, primary)
        ready = se.wait_inbound_enabled(admin, revision)
        t.require(ready['checks']['notification'] == 'passed', f'canary notification: {ready}')
        t.check('separate notification readiness after authenticated canary', before=before, after=ready)
        notification_checks.run(source, primary, box_id, bridge)


if __name__ == '__main__':
    t.OUT.mkdir(parents=True, exist_ok=True, mode=0o700)
    result = {'case': 'MAILMOD-T-' + t.OUT.name[1:],
              'requirements': ['MAILMOD-R-056', 'MAILMOD-R-057', 'MAILMOD-R-059'], 'passed': False}
    with Bridge() as bridge:
        try:
            main(bridge)
            result['passed'] = True
        except Exception as exc:
            result.update(error=f'{type(exc).__name__}: {exc}', traceback=traceback.format_exc())
            ci.dump_failure()
        finally:
            t.save('notifications.json', bridge.events)
            t.save('api-calls.json', {label: s.calls for label, s in t.SESSIONS})
            t.save('result.json', {**result, **se.RESULT, 'checks': t.CHECKS})
    print(json.dumps({k: result[k] for k in ('passed', 'error') if k in result}))
    sys.exit(0 if result['passed'] else 1)
