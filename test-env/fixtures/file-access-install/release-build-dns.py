#!/usr/bin/env python3
# TEST_CASES: GPD-T-030
"""Loopback-only DNS-over-HTTPS transport for a disposable public build VM.

The lab resolver uses fake-IP answers in 198.18/15. Do not allow that private
range through the build firewall. Query a fixed public HTTPS resolver with
normal CA verification instead; package signatures and image digests remain
the content authority. This is not a production service or a host DNS change.
"""
import os
from pathlib import Path
import socketserver
import struct
import urllib.request


class Forward(socketserver.BaseRequestHandler):
    def handle(self):
        query, sock = self.request
        if not 12 <= len(query) <= 4096 or self.client_address[0] != '127.0.0.1':
            return
        ident, flags, questions, answers, authorities, extra = struct.unpack('!6H', query[:12])
        if flags & 0xF800 or questions != 1 or answers or authorities or extra > 1:
            return
        try:
            request = urllib.request.Request('https://1.1.1.1/dns-query', data=query,
                                             headers={'Content-Type': 'application/dns-message',
                                                      'Accept': 'application/dns-message'})
            opener = urllib.request.build_opener(urllib.request.ProxyHandler({}))
            with opener.open(request, timeout=10) as response:
                body = response.read(4097)
            if not 12 <= len(body) <= 4096 or not body[2] & 0x80:
                raise ValueError('invalid fixed-resolver response')
            # The transaction ID belongs to the requesting local resolver.
            sock.sendto(struct.pack('!H', ident)+body[2:], self.client_address)
        except Exception:
            # A failed resolver must not silently fall back to the lab DNS.
            sock.sendto(struct.pack('!6H', ident, 0x8182, 0, 0, 0, 0), self.client_address)


class Server(socketserver.ThreadingUDPServer):
    daemon_threads = True


if __name__ == '__main__':
    if (os.geteuid() != 0 or Path('/run/anas-fileaccess-install/marker').read_text() != 'ANAS_DISPOSABLE_FILEACCESS_INSTALL_V1\n'
            or not Path('/var/lib/cloud/data/instance-id').read_text().startswith('anas-fa-native-')):
        raise SystemExit('disposable build guest required')
    Server(('127.0.0.1', 53), Forward).serve_forever()
