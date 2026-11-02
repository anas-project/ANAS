#!/usr/bin/env python3
"""M0 backend experiment only: real pinned Dovecot, synthetic introspection."""
import contextlib
import hashlib
import http.server
import imaplib
import json
import os
import pathlib
import re
import secrets
import ssl
import subprocess
import sys
import threading
import time
import urllib.parse

if len(sys.argv) != 3:
    raise SystemExit(
        "usage: server-mail-access-prototype.py ABSOLUTE_TEST_ROOT TEST_NETNS"
    )
ROOT = pathlib.Path(sys.argv[1])
if (
    not ROOT.is_absolute()
    or ROOT.is_symlink()
    or not re.fullmatch(r"anas-mail-access-test-\d{8}-[a-f0-9]{6}", ROOT.name)
):
    raise SystemExit("an explicit mail-access test root is required")
ROOT = ROOT.resolve(strict=True)
namespace = sys.argv[2]
if not re.fullmatch(r"ma-[a-f0-9]{6}", namespace):
    raise SystemExit("invalid test namespace")
if (
    os.stat("/proc/self/ns/net").st_ino == os.stat("/proc/1/ns/net").st_ino
    or os.stat("/proc/self/ns/net").st_ino != os.stat("/run/netns/" + namespace).st_ino
):
    raise SystemExit("run inside the explicit private test network namespace")
SOCKET = "unix:///run/" + ROOT.name + ".sock"
NAME = "anas_mail_access_test_" + ROOT.name.rsplit("-", 1)[1]
BASE = "ghcr.io/docker-mailserver/docker-mailserver:16.0.1"
imaplib.Commands["MOVE"] = ("SELECTED",)
REPORT = {
    "prototype_only": True,
    "checks": [],
    "limitations": [
        "Synthetic token introspection, no actual user delegation/IAM/refresh",
        "Standalone Dovecot config inside the pinned DMS image, not formal Module delivery",
        "SMTP, client-side synchronization and product time limits not accepted here",
    ],
}


def docker(*args, check=True):
    p = subprocess.run(
        ["sudo", "-n", "docker", "-H", SOCKET, *args],
        stdout=subprocess.PIPE,
        stderr=subprocess.STDOUT,
        timeout=120,
    )
    if check and p.returncode:
        (ROOT / "evidence/last-command.log").write_bytes(p.stdout)
        raise RuntimeError("private test Docker operation failed: " + args[0])
    return p


def note(name, **data):
    REPORT["checks"].append({"name": name, **data})
    print(json.dumps(REPORT["checks"][-1]), flush=True)


def write(name, text, mode=0o600):
    p = ROOT / "input" / name
    p.write_text(text)
    p.chmod(mode)


observed = docker("info", "--format", "{{.DockerRootDir}}").stdout.decode().strip()
if observed != str(ROOT / "daemon/docker"):
    raise SystemExit("Docker data root is not this test root")
(ROOT / "evidence").mkdir(exist_ok=True)
(ROOT / "input").mkdir(exist_ok=True)

records = {}
for name, user, group, context in [
    ("app_a", "boxa", "app-readonly", "11111111-1111-4111-8111-111111111111"),
    ("app_b", "boxa", "app-readonly", "22222222-2222-4222-8222-222222222222"),
    ("webmail", "boxa", "webmail-rw", "33333333-3333-4333-8333-333333333333"),
    ("other_box", "boxb", "webmail-rw", "44444444-4444-4444-8444-444444444444"),
    ("unknown_group", "boxa", "unrecognized", "55555555-5555-4555-8555-555555555555"),
]:
    records[name] = {
        "token": secrets.token_hex(32),
        "username": user,
        "acl_groups": group,
        "anas_context": context,
        "active": True,
        "subscriptions_filename": "subscriptions" if group == "webmail-rw" else "",
    }


class Introspection(http.server.BaseHTTPRequestHandler):
    def do_POST(self):
        try:
            if (
                self.path != "/introspect"
                or int(self.headers.get("Content-Length", "0")) > 4096
            ):
                self.send_error(400)
                return
            token = urllib.parse.parse_qs(
                self.rfile.read(int(self.headers.get("Content-Length", "0"))).decode()
            ).get("token", [""])[0]
            item = next(
                (
                    r
                    for r in records.values()
                    if secrets.compare_digest(r["token"], token)
                ),
                None,
            )
            protocol = self.headers.get("X-Dovecot-Auth-Protocol", "")
            if not item or not item["active"] or protocol != "imap":
                raw = json.dumps({"active": False}).encode()
            else:
                raw = json.dumps(
                    {k: v for k, v in item.items() if k != "token"}
                ).encode()
            self.send_response(200)
            self.send_header("Content-Type", "application/json")
            self.send_header("Content-Length", str(len(raw)))
            self.end_headers()
            self.wfile.write(raw)
        except Exception:
            self.send_error(400)

    def log_message(self, *_):
        pass


config = """dovecot_config_version = 2.4.1
dovecot_storage_version = 2.4.1
base_dir = /run/mail-access-probe
state_dir = /var/lib/mail-access-probe
log_path = /dev/stderr
protocols = imap
listen = 127.0.0.1
ssl = required
ssl_server_cert_file = /probe/cert.pem
ssl_server_key_file = /probe/key.pem
ssl_client_ca_file = /probe/cert.pem
auth_mechanisms = xoauth2
auth_cache_size = 0
auth_username_format = %{user}
mail_uid = 5000
mail_gid = 5000
first_valid_uid = 5000
mail_home = /var/mail/probe/%{user}
mail_driver = maildir
mail_path = ~/Maildir
namespace inbox {
  inbox = yes
  separator = /
  prefix =
}
userdb passwd-file {
  passwd_file_path = /probe/userdb
}
oauth2 {
  introspection_url = https://127.0.0.1:18888/introspect
  introspection_mode = post
  username_attribute = username
  active_attribute = active
  active_value = true
  force_introspection = yes
  send_auth_headers = yes
}
oauth2_fields {
  userdb_acl_groups = %{oauth2:acl_groups}
  userdb_mailbox_subscriptions_filename = %{oauth2:subscriptions_filename}
  user_anas_context = %{oauth2:anas_context}
  userdb_user_anas_context = %{oauth2:anas_context}
}
mail_plugins {
  acl = yes
}
protocol imap {
  mail_plugins {
    imap_acl = yes
  }
}
acl_driver = vfile
acl_globals_only = yes
acl_defaults_from_inbox = yes
acl owner {
  rights = lr
}
acl group-override=webmail-rw {
  rights = lrwstipekxa
}
service imap-login {
  inet_listener imap {
    port = 0
  }
  inet_listener imaps {
    port = 19993
    ssl = yes
  }
}
"""
write("dovecot.conf", config, 0o644)
write(
    "userdb",
    "boxa::5000:5000::/var/mail/probe/boxa::\nboxb::5000:5000::/var/mail/probe/boxb::\n",
    0o644,
)
server = http.server.ThreadingHTTPServer(("127.0.0.1", 18888), Introspection)
sslctx = ssl.SSLContext(ssl.PROTOCOL_TLS_SERVER)
sslctx.load_cert_chain(ROOT / "input/cert.pem", ROOT / "input/key.pem")
server.socket = sslctx.wrap_socket(server.socket, server_side=True)
threading.Thread(target=server.serve_forever, daemon=True).start()
clientctx = ssl.create_default_context(cafile=str(ROOT / "input/cert.pem"))
clients = []


def connect(record, username=None, expect=True):
    c = imaplib.IMAP4_SSL("127.0.0.1", 19993, ssl_context=clientctx, timeout=8)
    try:
        item = records[record]
        c.authenticate(
            "XOAUTH2",
            lambda challenge: f'user={username or item["username"]}\x01auth=Bearer {item["token"]}\x01\x01'.encode()
            if not challenge
            else b"",
        )
        if not expect:
            raise AssertionError("unauthorized login accepted")
    except imaplib.IMAP4.error:
        c.shutdown()
        if expect:
            raise
        return None
    clients.append(c)
    return c


def unsubscribe_attempt(client, owner):
    assert owner.subscribe("Archive")[0] == "OK"
    assert any(b"Archive" in row for row in owner.lsub()[1] if row)
    result = client.unsubscribe("Archive")
    assert any(
        b"Archive" in row for row in owner.lsub()[1] if row
    ), "app removed owner subscription"
    return result


try:
    info = json.loads(docker("info", "--format", "{{json .}}").stdout)
    assert str(ROOT / "daemon/docker") == info["DockerRootDir"]
    image = (
        docker("image", "inspect", BASE, "--format", "{{.Id}}").stdout.decode().strip()
    )
    assert image in (
        "sha256:d0fe7668defe157aad57ea31b1707ad1e2fb57d7a91bdf17cbdf876549946c86",
        "sha256:4b35cb5d547b3cb7e2de20ce5c0687f4f4bd3694665277dda319246be115b527",
    )
    docker(
        "run",
        "-d",
        "--name",
        NAME,
        "--label",
        "anas.mail-access-test=" + str(ROOT),
        "--network",
        "host",
        "--memory",
        "160m",
        "--cpus",
        "1",
        "--pids-limit",
        "128",
        "--mount",
        "type=bind,src=" + str(ROOT / "input") + ",dst=/probe,readonly",
        "--entrypoint",
        "/usr/sbin/dovecot",
        BASE,
        "-F",
        "-c",
        "/probe/dovecot.conf",
    )
    for _ in range(40):
        try:
            c = imaplib.IMAP4_SSL("127.0.0.1", 19993, ssl_context=clientctx, timeout=1)
            c.shutdown()
            break
        except (OSError, imaplib.IMAP4.error):
            time.sleep(0.25)
    else:
        raise RuntimeError("test Dovecot readiness failed")
    version = docker("exec", NAME, "dovecot", "--version").stdout.decode().strip()
    note("fixed_backend", image=image, version=version)
    try:
        untrusted = imaplib.IMAP4_SSL(
            "127.0.0.1", 19993, ssl_context=ssl.create_default_context(), timeout=2
        )
        untrusted.shutdown()
        raise AssertionError("untrusted test certificate accepted")
    except ssl.SSLCertVerificationError:
        note("untrusted_tls_rejected")
    docker(
        "exec",
        NAME,
        "install",
        "-d",
        "-o",
        "5000",
        "-g",
        "5000",
        "/var/mail/probe/boxa",
        "/var/mail/probe/boxb",
    )
    # Normal mailbox owner creates folders and content over actual IMAP.
    normal = connect("webmail")
    normal.create("Archive")
    normal.create("DeleteMe")
    assert normal.subscribe("Archive")[0] == "OK"
    assert any(b"Archive" in row for row in normal.lsub()[1] if row)
    assert normal.unsubscribe("Archive")[0] == "OK"
    note("normal_subscription_control_passed")
    mime = b'From: synthetic@example.test\r\nTo: synthetic@example.test\r\nSubject: Backend probe\r\nMIME-Version: 1.0\r\nContent-Type: multipart/mixed; boundary=p\r\n\r\n--p\r\nContent-Type: text/plain\r\n\r\nSynthetic\r\n--p\r\nContent-Type: application/octet-stream\r\nContent-Disposition: attachment; filename="probe.bin"\r\nContent-Transfer-Encoding: base64\r\n\r\nAAH/\r\n--p--\r\n'
    assert normal.append("INBOX", None, None, mime)[0] == "OK"
    normal.select("INBOX")
    assert normal.search(None, "ALL")[0] == "OK"
    unknown = connect("unknown_group")
    unknown_rights = unknown.myrights("INBOX")
    assert (
        unknown_rights[0] == "OK" and b" ".join(unknown_rights[1]).split()[-1] == b"lr"
    )
    unknown.logout()
    note("unknown_group_cannot_gain_write_rights")
    a = connect("app_a")
    b = connect("app_b")
    a.select("INBOX", readonly=True)
    b.select("INBOX", readonly=True)
    typ, data = a.fetch("1", "(BODY.PEEK[])")
    assert typ == "OK" and any(isinstance(v, tuple) and v[1] == mime for v in data)
    note("exact_mime_and_attachment", sha256=hashlib.sha256(mime).hexdigest())
    typ, data = a.myrights("INBOX")
    assert typ == "OK"
    rights = b" ".join(data).decode()
    note("app_acl", rights=rights)
    assert rights.split()[-1] == "lr"
    connect("app_a", "boxb", expect=False)
    note("cross_mailbox_login_denied")
    # Obtain a selected (rather than client-EXAMINE) session for adversarial writes.
    try:
        a.select("INBOX")
    except imaplib.IMAP4.readonly:
        pass
    server_readonly = "READ-ONLY" in a.untagged_responses
    a.is_readonly = True  # Bypass imaplib's READ-ONLY guard so writes reach the server.
    note("select_mode", server_readonly=server_readonly)
    results = {}
    for title, operation in [
        ("store_seen", lambda: a.store("1", "+FLAGS", r"(\Seen)")),
        ("store_flagged", lambda: a.store("1", "+FLAGS", r"(\Flagged)")),
        ("store_deleted", lambda: a.store("1", "+FLAGS", r"(\Deleted)")),
        ("append", lambda: a.append("INBOX", None, None, mime)),
        ("copy", lambda: a.copy("1", "Archive")),
        ("move", lambda: a._simple_command("MOVE", "1", "Archive")),
        ("create", lambda: a.create("Forbidden")),
        ("delete_folder", lambda: a.delete("DeleteMe")),
        ("rename", lambda: a.rename("Archive", "Renamed")),
        ("setacl", lambda: a.setacl("INBOX", "boxa", "lrwstipekxa")),
        ("deleteacl", lambda: a.deleteacl("INBOX", "owner")),
        ("expunge", lambda: a.expunge()),
        ("subscribe", lambda: a.subscribe("Archive")),
        ("unsubscribe", lambda: unsubscribe_attempt(a, normal)),
        ("create_child", lambda: a.create("INBOX/ForbiddenChild")),
    ]:
        try:
            typ, data = operation()
            results[title] = {"status": typ, "reply": [str(x) for x in data]}
            if title in ("subscribe", "unsubscribe"):
                results[title]["normal_lsub"] = [str(x) for x in normal.lsub()[1]]
        except imaplib.IMAP4.error as e:
            results[title] = {"status": "CLIENT-OR-SERVER-ERROR", "reply": str(e)}
    note("write_attempts", results=results)
    for operation in (
        "append",
        "copy",
        "move",
        "create",
        "delete_folder",
        "rename",
        "setacl",
        "deleteacl",
        "create_child",
        "subscribe",
    ):
        assert results[operation]["status"] == "NO", "write not rejected: " + operation
    assert all(
        b"Forbidden" not in f for f in normal.list()[1] if f
    ), "app created folder"
    note(
        "restricted_mutation_checks_passed",
        no_op_ok_responses=[
            "store_seen",
            "store_flagged",
            "store_deleted",
            "expunge",
            "unsubscribe",
        ],
    )
    note("folders_after_attempts", folders=[str(x) for x in normal.list()[1]])
    # Even non-PEEK reads must not mark Seen under the restricted rights.
    typ, data = a.fetch("1", "(BODY[])")
    assert typ == "OK"
    normal.select("INBOX")
    typ, flags = normal.fetch("1", "FLAGS")
    assert typ == "OK" and all(
        b"\\Seen" not in f and b"\\Flagged" not in f and b"\\Deleted" not in f
        for f in flags
        if isinstance(f, bytes)
    )
    assert normal.search(None, "ALL")[1] == [b"1"]
    assert normal.select("Archive")[1] == [b"0"]
    assert normal.select("DeleteMe")[0] == "OK"
    note("mailbox_content_flags_preserved")
    # Fake introspection revocation is explicitly not an actual grant workflow.
    records["app_a"]["active"] = False
    connect("app_a", expect=False)
    who = docker(
        "exec", NAME, "doveadm", "-c", "/probe/dovecot.conf", "who", "-1"
    ).stdout.decode()
    (ROOT / "evidence/connections-before.txt").write_text(who)
    started = time.monotonic()
    kick = docker(
        "exec",
        NAME,
        "doveadm",
        "-c",
        "/probe/dovecot.conf",
        "kick",
        "-f",
        "user_anas_context",
        records["app_a"]["anas_context"],
    ).stdout.decode()
    try:
        a.noop()
        raise AssertionError("revoked connection still usable")
    except (imaplib.IMAP4.abort, OSError):
        pass
    assert b.noop()[0] == "OK" and normal.noop()[0] == "OK"
    note(
        "targeted_kick",
        elapsed_seconds=round(time.monotonic() - started, 3),
        result=kick.strip(),
        other_application_alive=True,
        normal_owner_alive=True,
    )
    # Owner write control after the restricted operations and targeted kick.
    normal.select("INBOX")
    assert normal.store("1", "+FLAGS", r"(\Flagged)")[0] == "OK"
    assert normal.create("OwnerCanWrite")[0] == "OK"
    note("normal_owner_write_control_passed")
    REPORT["finished"] = True
    REPORT["backend_observations_verified"] = True
    REPORT["formal_requirement_acceptance"] = False
except Exception as e:
    REPORT["error"] = type(e).__name__ + ": " + str(e)
    raise
finally:
    for c in clients:
        with contextlib.suppress(Exception):
            c.logout()
    server.shutdown()
    with contextlib.suppress(Exception):
        (ROOT / "evidence/dovecot.log").write_bytes(
            docker("logs", NAME, check=False).stdout
        )
    if docker("inspect", NAME, check=False).returncode == 0:
        label = (
            docker(
                "inspect",
                NAME,
                "--format",
                '{{index .Config.Labels "anas.mail-access-test"}}',
            )
            .stdout.decode()
            .strip()
        )
        assert label == str(ROOT)
        docker("rm", "-f", "-v", NAME)
    (ROOT / "evidence/result.json").write_text(json.dumps(REPORT, indent=2) + "\n")
