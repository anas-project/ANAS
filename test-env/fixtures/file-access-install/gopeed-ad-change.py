"""Fixed directory operations in the new test domain, not an HTTP API."""
# TEST_CASES: GPD-T-011, GPD-T-012
import os
import sys
from pathlib import Path

# Do not expose directory exception payloads (which may include connection
# details) in ordinary test output. Stage and numeric LDAP result are enough
# to distinguish fixture setup from a failure of the actual revocation path.
stage = "fixture"

def report_failure(kind, value, _traceback):
    code = value.args[0] if value.args and type(value.args[0]) is int else None
    # Complete diagnostics stay only in the newly marked container's private
    # /run directory. The owner copies them to private evidence before cleanup.
    try:
        if (os.environ.get("ANAS_GOPEED_AD_FIXTURE") == "offline-ad-v1"
                and Path("/run/fixture-marker").read_text()
                == "ANAS_DISPOSABLE_FILEACCESS_INSTALL_V1\n"):
            fd = os.open("/run/anas-directory-operation-error",
                         os.O_WRONLY | os.O_CREAT | os.O_EXCL, 0o600)
            with os.fdopen(fd, "w") as diagnostic:
                diagnostic.write(stage + ": " + kind.__name__ + ": " + str(value))
    except OSError:
        pass
    print("DIRECTORY_OPERATION_FAILED stage=" + stage + " type=" + kind.__name__
          + " code=" + str(code), file=sys.stderr)

sys.excepthook = report_failure

import ldb
from samba.credentials import Credentials
from samba.param import LoadParm
from samba.samdb import SamDB

if os.environ.get("ANAS_GOPEED_AD_FIXTURE") != "offline-ad-v1":
    raise SystemExit("not the disposable directory")
if Path("/run/fixture-marker").read_text() != "ANAS_DISPOSABLE_FILEACCESS_INSTALL_V1\n":
    raise SystemExit("wrong directory scope")
lp = LoadParm()
lp.load_default()
if lp.get("realm") != "FILEACCESS.TEST":
    raise SystemExit("not the fixture authority")
lp.set("tls cafile", "/fixture-trust/ca.crt")
lp.set("tls crlfile", "/fixture-trust/ca.crl")
lp.set("tls verify peer", "as_strict_as_possible")
stage = "credentials"
credentials = Credentials()
credentials.guess(lp)
# The fixture changes directory data through verified LDAPS, not a negotiated
# Kerberos/NTLM session depending on the container's KDC discovery environment.
# An explicit bind DN selects the LDAP bind; TLS/CA/hostname checks stay on.
credentials.set_bind_dn("CN=Administrator,CN=Users,DC=fileaccess,DC=test")
credentials.set_password("Only-Disposable-Fixture-2026!")
# The LDAP operation goes through the real DC, generating its native DSDB audit.
stage = "connect"
db = SamDB(url="ldaps://dc.fileaccess.test", credentials=credentials, lp=lp)
base = "DC=fileaccess,DC=test"
def text(value):
    return value.decode("utf-8") if isinstance(value, bytes) else str(value)

stage = "lookup"
if sys.argv[1:] == ["verify"]:
    # DNS name dc.fileaccess.test resolves to this same loopback listener in
    # the fixture, but the certificate has no IP SAN. A wrong peer name must
    # fail even with the right CA, CRL and credentials; no write is attempted.
    try:
        SamDB(url="ldaps://127.0.0.1", credentials=credentials, lp=lp)
    except ldb.LdbError:
        pass
    else:
        raise RuntimeError("TLS peer-name verification was bypassed")
    for account, anchor in (("alice", "11111111-1111-4111-8111-111111111111"),
                            ("bob", "22222222-2222-4222-8222-222222222222")):
        person = db.search(base=base, expression="(sAMAccountName=" + account + ")",
                           attrs=["anasIdentityAnchor"])
        if len(person) != 1 or text(person[0]["anasIdentityAnchor"][0]) != anchor:
            raise RuntimeError("fixture identity changed")
    print("ACTUAL_DIRECTORY_MUTATION_CLIENT_VERIFIED")
    raise SystemExit(0)

if sys.argv[1:] in (["remove-alice"], ["add-alice"]):
    person = db.search(base=base, expression="(sAMAccountName=alice)",
                       attrs=["anasIdentityAnchor"])
    if len(person) != 1 or text(person[0]["anasIdentityAnchor"][0]) != "11111111-1111-4111-8111-111111111111":
        raise SystemExit("fixture identity changed")
    change = ldb.Message()
    change.dn = ldb.Dn(db, "CN=Gopeed Users,CN=Users," + base)
    operation = ldb.FLAG_MOD_DELETE if sys.argv[1] == "remove-alice" else ldb.FLAG_MOD_ADD
    change["member"] = ldb.MessageElement(str(person[0].dn), operation, "member")
elif sys.argv[1:] in (["disable-bob"], ["enable-bob"]):
    person = db.search(base=base, expression="(sAMAccountName=bob)",
                       attrs=["anasIdentityAnchor", "userAccountControl"])
    if len(person) != 1 or text(person[0]["anasIdentityAnchor"][0]) != "22222222-2222-4222-8222-222222222222":
        raise SystemExit("fixture identity changed")
    change = ldb.Message()
    change.dn = person[0].dn
    current = int(text(person[0]["userAccountControl"][0]))
    disable = sys.argv[1] == "disable-bob"
    if bool(current & 2) == disable:
        raise RuntimeError("fixture account state was not the expected opposite")
    change["userAccountControl"] = ldb.MessageElement(
        str(current | 2 if disable else current & ~2), ldb.FLAG_MOD_REPLACE,
        "userAccountControl")
else:
    raise SystemExit("unsupported fixture operation")
stage = "modify"
db.modify(change)
print("ACTUAL_DIRECTORY_MUTATION_APPLIED")
