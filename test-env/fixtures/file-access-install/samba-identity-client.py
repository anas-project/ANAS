"""Literal-credential SMB client for the offline test domain only.

smbclient's authentication-file parser treats '%' as a password separator.
Use the library credential setter to actually transmit the tested account,
not a truncated substitute. All endpoints and file operations are fixed.
"""
# TEST_CASES: FILEACCESS-T-025, FILEACCESS-T-027
from pathlib import Path
import os
import sys

from samba.credentials import Credentials, DONT_USE_KERBEROS
from samba.samba3 import libsmb_samba_internal as libsmb
from samba.samba3 import param

assert os.environ.get("ANAS_SAMBA_IDENTITY_FIXTURE") == "offline-disposable-v1"
assert len(sys.argv) == 3
name, action = sys.argv[1:]
assert name in ("jane doe", "o'brien", "o_brien", "sam%U")
assert action in ("list", "read")
values = {}
for line in (Path("/fixture-auth") / name).read_text().splitlines():
    key, value = line.split("=", 1)
    values[key.strip()] = value.strip()
assert values["username"] == name and values["domain"] == "FACCESS"
lp = param.get_context()
lp.load("/etc/samba/smb.conf")
creds = Credentials()
creds.guess(lp)
creds.set_domain("FACCESS")
creds.set_username(name)
creds.set_password(values["password"])
creds.set_kerberos_state(DONT_USE_KERBEROS)
assert creds.get_username() == name
conn = libsmb.Conn("127.0.0.1", "Home", lp, creds)
if action == "list":
    conn.list("\\")
else:
    data = conn.loadfile("Downloads\\native-name")
    assert data == name.encode(), "SMB read another account's file"
    Path("/fixture-transfer/native-name.txt").write_bytes(data)
print("LITERAL_SMB_SESSION_VERIFIED")
