#!/usr/bin/env python3
"""Verify the member's A record against its explicit DC, not NSS or hosts."""
import ipaddress
import secrets
import socket
import sys

from samba.dcerpc import dns
from samba.ndr import ndr_pack, ndr_unpack

DNS_PORT = 53
QUERY_TIMEOUT = 5.0
MAX_REPLY = 4096


def verified_answer(wire, transaction, name, expected):
    if not 12 <= len(wire) <= MAX_REPLY:
        raise ValueError("invalid DNS frame size")
    reply = ndr_unpack(dns.name_packet, wire, allow_remaining=False)
    if (reply.id != transaction or not reply.operation & dns.DNS_FLAG_REPLY or
            reply.operation & (dns.DNS_OPCODE | dns.DNS_RCODE | dns.DNS_FLAG_TRUNCATION) or
            reply.qdcount != 1 or reply.ancount != 1):
        raise ValueError("unverified DNS reply")
    question, answer = reply.questions[0], reply.answers[0]
    if (question.name.rstrip(".").lower() != name or question.question_type != dns.DNS_QTYPE_A or
            question.question_class != dns.DNS_QCLASS_IN or
            answer.name.rstrip(".").lower() != name or answer.rr_type != dns.DNS_QTYPE_A or
            answer.rr_class != dns.DNS_QCLASS_IN or answer.rdata != expected):
        raise ValueError("DNS record does not match")
    return expected


def readback(name, server, expected):
    # Numeric IPv4 is already the supported member-registration scope. Never
    # resolve the authority using the machine's /etc/hosts or search domains.
    server = str(ipaddress.IPv4Address(server))
    expected = str(ipaddress.IPv4Address(expected))
    name = name.rstrip(".").lower()
    if not name or len(name) > 253 or any(not label or len(label) > 63 for label in name.split(".")):
        raise ValueError("invalid DNS name")
    question = dns.name_question()
    question.name, question.question_type, question.question_class = name, dns.DNS_QTYPE_A, dns.DNS_QCLASS_IN
    request = dns.name_packet()
    request.id, request.operation = secrets.randbelow(65536), dns.DNS_OPCODE_QUERY
    request.qdcount, request.questions = 1, [question]
    request.answers, request.nsrecs, request.additional = [], [], []
    with socket.socket(socket.AF_INET, socket.SOCK_DGRAM) as transport:
        transport.settimeout(QUERY_TIMEOUT)
        transport.connect((server, DNS_PORT))
        transport.sendall(ndr_pack(request))
        # A connected UDP socket accepts responses only from the selected
        # DC/port. Samba's existing DNS parser handles compression safely.
        wire = transport.recv(MAX_REPLY + 1)
    return verified_answer(wire, request.id, name, expected)


def main(argv):
    if len(argv) != 3:
        return 2
    try:
        print(readback(*argv))
        return 0
    except (OSError, ValueError, RuntimeError, TypeError, IndexError):
        # The calling script emits a fixed stage/status. No server-supplied
        # data, exception text, traceback or credentials are logged here.
        return 1


if __name__ == "__main__":
    raise SystemExit(main(sys.argv[1:]))
