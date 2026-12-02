"""Observe only the fresh fixture's actual Samba audit stream.

The existing normalization, sequence and rotation code is reused unchanged.
This is a test-only reader, not an alternate directory or token issuer.
"""
# TEST_CASES: GPD-T-011
import os
import signal
import sys
import time
from pathlib import Path

if os.environ.get("ANAS_GOPEED_AD_FIXTURE") != "offline-ad-v1":
    raise SystemExit("explicit isolated AD fixture required")
if Path("/run/fixture-marker").read_text() != "ANAS_DISPOSABLE_FILEACCESS_INSTALL_V1\n":
    raise SystemExit("wrong fixture marker")
sys.path.insert(0, "/fixture-anchor")
from anchor_worker import AuditFollower
from event_journal import DEFAULT_ATTRIBUTES, EventJournal, normalize_change, parse_audit_line

target = Path("/fixture-events/events.jsonl")
target.touch(exist_ok=False)
target.chmod(0o644)
journal = EventJournal(target)
follower = AuditFollower(Path("/var/log/samba-audit/dsdb.json"))
running = True

def stop(*_):
    global running
    running = False

signal.signal(signal.SIGTERM, stop)
signal.signal(signal.SIGINT, stop)
while running:
    for line in follower.lines():
        raw = parse_audit_line(line)
        if raw is None:
            continue
        row = normalize_change(raw, DEFAULT_ATTRIBUTES,
            lambda dn: dn.lower().endswith(",dc=fileaccess,dc=test"))
        if row is not None:
            journal.append(row)
    time.sleep(0.25)
follower.close()
