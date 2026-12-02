"""Literal percent-username SMB credentials for the new shared-file fixture."""
# TEST_CASES: FILEACCESS-T-032
from pathlib import Path
import os
import sys

from samba.credentials import Credentials, DONT_USE_KERBEROS
from samba.samba3 import libsmb_samba_internal as libsmb
from samba.samba3 import param

if os.environ.get("ANAS_SAMBA_IDENTITY_FIXTURE") != "offline-disposable-v1":
    raise SystemExit("not the disposable member")
if Path("/run/fixture-marker").read_text() != "ANAS_DISPOSABLE_FILEACCESS_INSTALL_V1\n":
    raise SystemExit("not the marked fixture")
if len(sys.argv) != 3:
    raise SystemExit("fixed share and operation required")
share, action = sys.argv[1:]
if share not in {"Collective_" + mode + "_" + guest
                 for mode in ("all_rw", "all_read_group_write")
                 for guest in ("No", "Yes")} or action not in {"read", "write"}:
    raise SystemExit("unregistered fixture operation")
values = {}
for line in Path("/fixture-auth/sam%U").read_text().splitlines():
    key, value = line.split("=", 1)
    values[key.strip()] = value.strip()
if values["username"] != "sam%U" or values["domain"] != "FACCESS":
    raise SystemExit("wrong fixture person")
lp = param.get_context()
lp.load("/etc/samba/smb.conf")
creds = Credentials()
creds.guess(lp)
creds.set_domain("FACCESS")
creds.set_username("sam%U")
creds.set_password(values["password"])
creds.set_kerberos_state(DONT_USE_KERBEROS)
if creds.get_username() != "sam%U":
    raise SystemExit("literal username was not retained")
conn = libsmb.Conn("127.0.0.1", share, lp, creds)
if action == "read":
    if conn.loadfile("Downloads\\from-consumer") != b"shared payload":
        raise SystemExit("wrong shared content")
else:
    conn.savefile("Downloads\\from-consumer", b"shared payload")
print("LITERAL_SHARED_CREDENTIAL_VERIFIED")
