#!/usr/bin/env python3
# TEST_CASES: GPD-T-030
"""No listener, external DNS request, or Docker call in these transport tests."""
import importlib.util
from pathlib import Path
import struct
import unittest
from unittest.mock import Mock, patch

spec = importlib.util.spec_from_file_location('release_build_dns', Path(__file__).with_name('release-build-dns.py'))
transport = importlib.util.module_from_spec(spec)
spec.loader.exec_module(transport)


class DNSBoundary(unittest.TestCase):
    def query(self):
        return struct.pack('!6H', 29, 0x0100, 1, 0, 0, 0)+b'\x08registry\x06docker\x02io\0\0\1\0\1'

    def call(self, query=None, peer='127.0.0.1', answer=None, failure=None):
        socket = Mock()
        handler = object.__new__(transport.Forward)
        handler.request = (self.query() if query is None else query, socket)
        handler.client_address = (peer, 12345)
        opener = Mock()
        if failure:
            opener.open.side_effect = failure
        else:
            response = Mock()
            response.read.return_value = answer
            context = Mock()
            context.__enter__ = Mock(return_value=response)
            context.__exit__ = Mock(return_value=False)
            opener.open.return_value = context
        with patch.object(transport.urllib.request, 'build_opener', return_value=opener):
            handler.handle()
        return opener, socket

    def test_real_response_is_forwarded_without_fabricated_addresses(self):
        answer = struct.pack('!6H', 0, 0x8180, 1, 0, 0, 0)+self.query()[12:]
        opener, socket = self.call(answer=answer)
        self.assertEqual(opener.open.call_args.args[0].full_url, 'https://1.1.1.1/dns-query')
        self.assertEqual(opener.open.call_args.kwargs, {'timeout': 10})
        socket.sendto.assert_called_once_with(struct.pack('!H', 29)+answer[2:], ('127.0.0.1', 12345))

    def test_nonlocal_and_malformed_input_never_reach_resolver(self):
        for query, peer in [(self.query(), '10.0.2.2'), (b'', '127.0.0.1'),
                            (b'x'*4097, '127.0.0.1'),
                            (struct.pack('!6H', 29, 0x8100, 1, 0, 0, 0), '127.0.0.1'),
                            (struct.pack('!6H', 29, 0x0100, 2, 0, 0, 0), '127.0.0.1')]:
            opener, socket = self.call(query=query, peer=peer)
            opener.open.assert_not_called()
            socket.sendto.assert_not_called()

    def test_timeout_and_invalid_response_fail_without_lab_dns_fallback(self):
        for answer, failure in [(None, TimeoutError()), (b'x', None), (b'x'*4097, None),
                                (struct.pack('!6H', 0, 0x0100, 1, 0, 0, 0), None)]:
            opener, socket = self.call(answer=answer, failure=failure)
            opener.open.assert_called_once()
            socket.sendto.assert_called_once_with(struct.pack('!6H', 29, 0x8182, 0, 0, 0, 0), ('127.0.0.1', 12345))


if __name__ == '__main__':
    unittest.main()
