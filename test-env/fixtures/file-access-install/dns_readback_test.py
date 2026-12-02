"""Use real Samba's DNS codec; absence on a workstation is an explicit skip."""
# TEST_CASES: FILEACCESS-T-028, FILEACCESS-T-029
import importlib.util
from pathlib import Path
import socket
import struct
import threading
import unittest
from unittest.mock import patch

try:
    import samba.dcerpc.dns  # noqa: F401
except ImportError:
    AVAILABLE = False
else:
    AVAILABLE = True


def name_wire(name):
    return b"".join(bytes([len(label)]) + label.encode("ascii") for label in name.split(".")) + b"\0"


def response(transaction, *, flags=0x8400, qname="fs.ad.test", qtype=1, qclass=1,
             answer_name=None, address="192.0.2.42", count=1, answer_class=1):
    # Construct the oracle with Python struct/socket, not the production
    # Samba serializer or validator. Exercise actual DNS name compression.
    question = name_wire(qname) + struct.pack("!HH", qtype, qclass)
    owner = b"\xc0\x0c" if answer_name is None else name_wire(answer_name)
    answer = owner + struct.pack("!HHIH", 1, answer_class, 30, 4) + socket.inet_aton(address)
    return struct.pack("!HHHHHH", transaction, flags, 1, count, 0, 0) + question + answer * count


@unittest.skipUnless(AVAILABLE, "requires the real Samba runtime; not a passing wire-codec test")
class DNSReadbackTests(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        product = Path("/usr/local/libexec/anas-samba-dns-readback.py")
        if not product.is_file():
            product = Path(__file__).resolve().parents[3] / "modules/samba_fs/samba_fs/root/usr/local/libexec/anas-samba-dns-readback.py"
        spec = importlib.util.spec_from_file_location("dns_readback", product)
        cls.module = importlib.util.module_from_spec(spec)
        spec.loader.exec_module(cls.module)

    def test_exact_compressed_record_and_bad_replies(self):
        verify = lambda data: self.module.verified_answer(data, 0x1234, "fs.ad.test", "192.0.2.42")
        good = response(0x1234)
        self.assertEqual(verify(good), "192.0.2.42")
        bad = {
            "transaction": response(0x1235), "not-reply": response(0x1234, flags=0),
            "rcode": response(0x1234, flags=0x8403), "opcode": response(0x1234, flags=0x8c00),
            "truncated-flag": response(0x1234, flags=0x8600),
            "question-name": response(0x1234, qname="other.ad.test"),
            "question-type": response(0x1234, qtype=28), "question-class": response(0x1234, qclass=3),
            "answer-name": response(0x1234, answer_name="other.ad.test"),
            "answer-class": response(0x1234, answer_class=3),
            "wrong-address": response(0x1234, address="192.0.2.99"),
            "no-answer": response(0x1234, count=0), "multiple": response(0x1234, count=2),
            "short": good[:10], "partial": good[:-1], "trailing": good + b"private-extra",
            "oversize": good + b"x" * 4096,
        }
        for label, data in bad.items():
            with self.subTest(label=label), self.assertRaises((ValueError, RuntimeError)):
                verify(data)

    def test_real_udp_query_and_source_boundary(self):
        with socket.socket(socket.AF_INET, socket.SOCK_DGRAM) as authority, socket.socket(socket.AF_INET, socket.SOCK_DGRAM) as outsider:
            authority.bind(("127.0.0.1", 0))
            authority.settimeout(2)
            failures = []

            def answer():
                try:
                    wire, peer = authority.recvfrom(512)
                    transaction, flags, questions = struct.unpack("!HHH", wire[:6])
                    self.assertEqual((flags, questions), (0, 1))
                    self.assertEqual(wire[12:], name_wire("fs.ad.test") + b"\0\1\0\1")
                    outsider.sendto(response(transaction, address="192.0.2.99"), peer)
                    authority.sendto(response(transaction), peer)
                except BaseException as error:
                    failures.append(error)

            thread = threading.Thread(target=answer, daemon=True)
            thread.start()
            with patch.object(self.module, "DNS_PORT", authority.getsockname()[1]), patch.object(self.module, "QUERY_TIMEOUT", 1):
                self.assertEqual(self.module.readback("fs.ad.test.", "127.0.0.1", "192.0.2.42"), "192.0.2.42")
            thread.join(2)
            self.assertFalse(thread.is_alive())
            self.assertEqual(failures, [])

    def test_timeout_does_not_use_hosts_or_fallback(self):
        with socket.socket(socket.AF_INET, socket.SOCK_DGRAM) as silence:
            silence.bind(("127.0.0.1", 0))
            with patch.object(self.module, "DNS_PORT", silence.getsockname()[1]), patch.object(self.module, "QUERY_TIMEOUT", 0.05):
                with self.assertRaises(TimeoutError):
                    self.module.readback("localhost", "127.0.0.1", "127.0.0.1")


if __name__ == "__main__":
    unittest.main()
