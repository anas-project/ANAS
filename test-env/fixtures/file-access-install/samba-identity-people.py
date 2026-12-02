"""Populate only the fresh, isolated FILEACCESS.TEST test domain."""
# TEST_CASES: FILEACCESS-T-025, FILEACCESS-T-026, FILEACCESS-T-027
import os
import subprocess
import uuid

import ldb
from samba.auth import system_session
from samba.param import LoadParm
from samba.samdb import SamDB

if os.environ.get("ANAS_SAMBA_IDENTITY_FIXTURE") != "offline-disposable-v1":
    raise SystemExit("not the isolated identity fixture")
lp = LoadParm()
lp.load_default()
if lp.get("realm") != "FILEACCESS.TEST" or lp.get("server role") != "active directory domain controller":
    raise SystemExit("not the fresh fixture authority")
base = "DC=fileaccess,DC=test"
for ou in ("People", "Service Accounts"):
    subprocess.run(["samba-tool", "ou", "create", "OU=" + ou + "," + base], check=True)
password = "Only-Disposable-Fixture-2026!"
for name, ou in (("alice", "People"), ("bob", "People"), ("jane doe", "People"),
                 ("o'brien", "People"), ("o_brien", "People"), ("sam%U", "People"), ("svc_reader", "Service Accounts")):
    subprocess.run(["samba-tool", "user", "create", name, password, "--userou=OU=" + ou], check=True)
subprocess.run(["samba-tool", "group", "add", "File Writers"], check=True)
subprocess.run(["samba-tool", "group", "addmembers", "File Writers", "alice"], check=True)
db = SamDB(url="/var/lib/samba/private/sam.ldb", session_info=system_session(), lp=lp)
for name, text in (("alice", "11111111-1111-4111-8111-111111111111"),
                   ("bob", "22222222-2222-4222-8222-222222222222"),
                   ("jane doe", "33333333-3333-4333-8333-333333333333"),
                   ("o'brien", "44444444-4444-4444-8444-444444444444"),
                   ("o_brien", "55555555-5555-4555-8555-555555555555"),
                   ("sam%U", "66666666-6666-4666-8666-666666666666")):
    rows = db.search(base=base, scope=ldb.SCOPE_SUBTREE,
                     expression="(sAMAccountName=" + name + ")", attrs=["objectSid"])
    if len(rows) != 1:
        raise SystemExit("fixture person is not unique")
    change = ldb.Message()
    change.dn = rows[0].dn
    for key, value in (("anasIdentityAnchor", text.encode()),
                       ("mS-DS-ConsistencyGuid", uuid.UUID(text).bytes_le)):
        change[key] = ldb.MessageElement(value, ldb.FLAG_MOD_REPLACE, key)
    db.modify(change)
print("ISOLATED_FIXTURE_PEOPLE_READY")
