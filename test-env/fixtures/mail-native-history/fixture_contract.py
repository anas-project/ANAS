"""Private, local-to-owned-guest fixture contracts; no network or Docker at import."""
# CASE_DRAFT: MAILMOD-T-080 historical-source compatibility subset only
from pathlib import Path, PurePosixPath
import datetime, hashlib, json, os, re, stat, subprocess, time, uuid

PURPOSE = "genuine37-routes-to39-local-native-direct"
PROTOCOL_SHA = "d87902919e1e9afb2524b42fcfbd8fcc40ce81daf12013e8c14f6b0ae19f8d09"
DESIGN_BUDGET_SHA = "06bd378050c4a68a1ac6c301594b6170df0360dd7b3be8ff94be081d8c35663a"
PHASES = {"dms": (700, 6905), "postgres-roundcube": (600, 6305),
          "historical-certificates": (250, 6055), "native-window": (700, 3995), "writer-fence": (45, 3650), "teardown": (1605, 2045)}
# The complete45 writer fence now precedes teardown. Tail is bookkeeping100+Core1945.
ARTIFACT_ROLES = {"source_inventory", "dms_elf", "dms_test_elf", "old_elf", "current_elf",
                  "old_source_manifest", "old_selected_manifest", "current_source_manifest", "current_selected_manifest"}
BUILD_PATHS = {"old_elf": "private/bin/old37-service.test", "current_elf": "private/bin/current39-service.test",
               "old_source_manifest": "private/builds/old37-source-manifest.json",
               "old_selected_manifest": "private/builds/old37-selected-manifest.json",
               "current_source_manifest": "private/builds/current39-source-manifest.json",
               "current_selected_manifest": "private/builds/current39-selected-manifest.json",
               "source_inventory": "private/builds/foundation-source-inventory.json"}
FILE_PATHS = {"store_config": "/input/roundcube-store.json", "native_config": "/input/roundcube-native.json",
              "dms_config": "/input/dms.json", "dms_native_config": "/input/native.json",
              "dms_certificate": "/input/cert.pem", "dms_key": "/input/key.pem",
              "prefix_runtime": "/native-history/private/prefix-runtime.json",
              "vps_runtime": "/native-history/private/vps-runtime.json",
              "source_certificate": "/native-history/private/source-tls/cert.pem",
              "source_key": "/native-history/private/source-tls/key.pem",
              "notify_certificate": "/native-history/private/notify-tls/cert.pem",
              "notify_key": "/native-history/private/notify-tls/key.pem"}
FORBIDDEN_MODES = {"MAIL_DMS_COMBINED_ONLY", "MAIL_DMS_CROSSHOST_SKIP_INTAKE", "MAIL_DMS_WORKER_SKIP_INTAKE",
 "MAIL_DMS_DOMAIN_SKIP_INTAKE", "MAIL_DMS_GUARD_SKIP_INTAKE", "MAIL_DMS_PUBLIC_SKIP_INTAKE",
 "MAIL_DMS_TRANSFER_REJECT_TEST", "MAIL_DMS_NATIVE_OUTBOUND", "MAIL_DMS_NATIVE_OUTBOUND_ONLY",
 "MAIL_DMS_NATIVE_INTAKE_QUOTA", "MAIL_DMS_INTAKE_NORMAL_ONLY", "MAIL_DMS_FILTER_PROBE", "MAIL_DMS_MILTER_PROBE",
 "MAIL_DMS_NATIVE_PROOF_CRASH", "MAIL_DMS_NATIVE_PROOF_ENOSPC", "MAIL_DMS_NATIVE_FILTER_EDITS",
 "MAIL_NATIVE_VPS_CROSSHOST", "MAIL_NATIVE_VPS_PUBLIC", "MAIL_NATIVE_WORKER_TEST", "MAIL_NATIVE_DMS_OUTBOUND",
 "MAIL_NATIVE_TEST_HLONG_DOMAIN", "MAIL_NATIVE_RESEND_PUBLIC", "MAIL_NATIVE_VPS_GUARD_TEST",
 "MAIL_NATIVE_VPS_FORWARD_TEST", "MAIL_NATIVE_VPS_OFFLINE_TEST", "MAIL_NATIVE_WORKER_RETRY_TEST", "MAIL_DMS_REPEAT_READBACK"}
FORBIDDEN_INPUTS = {"MAIL_NATIVE_VPS_CROSSHOST_INPUT", "MAIL_NATIVE_VPS_PUBLIC_INPUT", "MAIL_NATIVE_WORKER_INPUT",
 "MAIL_NATIVE_VPS_CROSSHOST_CONFIG", "MAIL_NATIVE_VPS_PUBLIC_CONFIG", "MAIL_NATIVE_WORKER_CONFIG",
 "MAIL_NATIVE_RESEND_NONCE", "MAIL_NATIVE_RESEND_KIND"}

class Refused(RuntimeError): pass
class Incomplete(RuntimeError): pass
class KnownFailure(RuntimeError): pass
class Unknown(RuntimeError): pass

def require(value, reason):
    if not value: raise Refused(reason)

def now(): return datetime.datetime.now(datetime.timezone.utc).isoformat().replace("+00:00", "Z")
def digest(raw): return hashlib.sha256(raw).hexdigest()
def exact_keys(value, keys): require(type(value) is dict and set(value) == set(keys), "exact object keys required")
def reject_pairs(pairs):
    result = {}
    for key, value in pairs:
        require(key not in result, "duplicate JSON key")
        result[key] = value
    return result

def decode(raw):
    return json.loads(raw.decode("utf-8"), object_pairs_hook=reject_pairs,
                      parse_constant=lambda _: (_ for _ in ()).throw(Refused("nonfinite JSON number")))

def canonical(path):
    p = Path(path)
    require(p.is_absolute() and p.resolve() == p, "canonical absolute path required")
    require(not any(q.is_symlink() for q in [p, *p.parents]), "symlink path refused")
    return p

def directory(path, mode=0o700):
    p = canonical(path); s = p.lstat()
    require(stat.S_ISDIR(s.st_mode) and s.st_uid == os.geteuid() and stat.S_IMODE(s.st_mode) == mode,
            "owned directory mode mismatch")
    return p

def mkdir(path, mode=0o700):
    p = canonical(path)
    require(not p.exists(), "new directory already exists")
    p.mkdir(mode=mode); os.chmod(p, mode)
    return directory(p, mode)

def ensure_directory(path, mode=0o700):
    p = canonical(path)
    return directory(p, mode) if p.exists() else mkdir(p, mode)

def file_bytes(path, mode=0o600, limit=1 << 20):
    p = canonical(path)
    fd = os.open(p, os.O_RDONLY | os.O_NOFOLLOW | os.O_CLOEXEC)
    with os.fdopen(fd, "rb") as f:
        s = os.fstat(f.fileno())
        require(stat.S_ISREG(s.st_mode) and s.st_nlink == 1 and s.st_uid == os.geteuid()
                and stat.S_IMODE(s.st_mode) == mode and s.st_size <= limit, "file ownership/mode/size refused")
        raw = f.read(limit + 1)
        after = os.fstat(f.fileno()); named = p.lstat()
        require(len(raw) == s.st_size and (s.st_dev, s.st_ino, s.st_size, s.st_mtime_ns, s.st_ctime_ns)
                == (after.st_dev, after.st_ino, after.st_size, after.st_mtime_ns, after.st_ctime_ns)
                and (s.st_dev, s.st_ino) == (named.st_dev, named.st_ino), "file changed while reading")
        return raw

def ref(path, mode=0o600, limit=8 << 20):
    raw = file_bytes(path, mode, limit)
    return {"path": str(path), "sha256": digest(raw), "bytes": len(raw)}

def read_ref(value, mode=0o600, limit=8 << 20):
    exact_keys(value, {"path", "sha256", "bytes"})
    require(type(value["path"]) is str and type(value["bytes"]) is int and value["bytes"] >= 0
            and type(value["sha256"]) is str and re.fullmatch(r"[0-9a-f]{64}", value["sha256"]), "bad file reference")
    raw = file_bytes(value["path"], mode, limit)
    require(len(raw) == value["bytes"] and digest(raw) == value["sha256"], "file reference changed")
    return raw

def write(path, raw, mode=0o600, parent_mode=0o700):
    p = canonical(path); directory(p.parent, parent_mode)
    if isinstance(raw, str): raw = raw.encode()
    require(type(raw) is bytes, "bytes required")
    fd = os.open(p, os.O_WRONLY | os.O_CREAT | os.O_EXCL | os.O_NOFOLLOW | os.O_CLOEXEC, mode)
    with os.fdopen(fd, "wb") as f:
        os.fchmod(f.fileno(), mode); f.write(raw); f.flush(); os.fsync(f.fileno())
    d = os.open(p.parent, os.O_RDONLY | os.O_DIRECTORY | os.O_NOFOLLOW)
    try: os.fsync(d)
    finally: os.close(d)

def put(path, value): write(path, (json.dumps(value, ensure_ascii=False, indent=2, allow_nan=False) + "\n").encode())
def read(path, limit=8 << 20): return decode(file_bytes(path, limit=limit))

def ticks(pid):
    try:
        value = Path("/proc") / str(pid) / "stat"
        fields = value.read_text().rsplit(")", 1)[1].split()
        return int(fields[19])
    except FileNotFoundError: return None

def uuid_value(value):
    require(type(value) is str and str(uuid.UUID(value)) == value and value != str(uuid.UUID(int=0)), "canonical nonzero UUID required")
    return value

class Plan:
    def __init__(self, path):
        raw = file_bytes(path); value = decode(raw)
        exact_keys(value, {"schema", "purpose", "run_id", "scope", "case_root", "fixture_parent", "source_root",
                           "docker", "artifacts", "history", "design_ref", "hard_deadline_unix"})
        require(value["schema"] == "anas.mail-native-history-foundation-plan/v1" and value["purpose"] == PURPOSE,
                "foundation plan schema/purpose mismatch")
        require(type(value["run_id"]) is str and re.fullmatch(r"[a-f0-9]{32}", value["run_id"]), "run ID format")
        exact_keys(value["scope"], {"id", "vm_id", "guest_root"})
        sid = value["scope"]["id"]
        require(type(sid) is str and re.fullmatch(r"[a-f0-9]{12}", sid), "scope ID format")
        require(value["scope"]["vm_id"] == "anas-mail-lab-" + sid, "VM/scope mismatch")
        self.scope = directory(value["scope"]["guest_root"])
        require(self.scope == Path("/var/lib/anas-mail-go-test-" + sid), "owned guest root mismatch")
        self.case = directory(value["case_root"])
        require(self.case == self.scope / "native-history/r1", "case path mismatch")
        self.private = directory(self.case / "private")
        require(canonical(path) == self.private / "foundation-plan.json", "fixed plan path required")
        self.fixture = canonical(value["fixture_parent"])
        require(self.fixture == self.case / ("anas-mail-runtime-test-" + sid), "fixture path mismatch")
        self.dms = self.fixture / "dms-fixture"; self.rc = self.dms / "roundcube-fixture"
        self.source = canonical(value["source_root"])
        require(self.source.is_relative_to(self.scope) and not self.source.is_relative_to(self.case) and self.source.is_dir(), "public source path scope")
        exact_keys(value["docker"], {"path", "sha256", "data_root"})
        self.docker = canonical(value["docker"]["path"])
        require(self.docker.is_relative_to(self.scope), "Docker wrapper outside exact owned scope")
        wrapper = file_bytes(self.docker, 0o700, 1 << 20)
        require(digest(wrapper) == value["docker"]["sha256"], "Docker wrapper hash mismatch")
        self.data_root = canonical(value["docker"]["data_root"])
        require(self.data_root != Path("/var/lib/docker") and "anas-mail-go-test-" in str(self.data_root), "default Docker storage refused")
        exact_keys(value["history"], {"owner_anchor", "prefix_source_id", "vps_source_id"})
        for v in value["history"].values(): uuid_value(v)
        require(value["history"]["prefix_source_id"] != value["history"]["vps_source_id"], "duplicate source IDs")
        require(type(value["hard_deadline_unix"]) in (int, float) and 0 < value["hard_deadline_unix"] - time.time() <= 14400,
                "actual independent lease deadline required")
        require(value["design_ref"]["sha256"] == DESIGN_BUDGET_SHA, "reviewed new design budget reference required")
        require(canonical(value["design_ref"]["path"]).is_relative_to(self.private), "private staged design ref required")
        read_ref(value["design_ref"])
        for key in FORBIDDEN_MODES: require(os.environ.get(key, "") in ("", "0"), "nonselected native mode refused")
        for key in FORBIDDEN_INPUTS: require(not os.environ.get(key, ""), "external native source mode refused")
        require(type(value["artifacts"]) is list and len(value["artifacts"]) == len(ARTIFACT_ROLES), "artifact closure roles")
        artifacts = {}
        for a in value["artifacts"]:
            exact_keys(a, {"role", "path", "sha256", "bytes"})
            role = a["role"]; require(role in ARTIFACT_ROLES and role not in artifacts, "artifact role duplicate/unknown")
            expected = (self.case / BUILD_PATHS[role]) if role in BUILD_PATHS else self.source / "test-artifacts" / ("anas-mail-dms" if role == "dms_elf" else "mail-dms.test")
            require(canonical(a["path"]) == expected, "fixed artifact path mismatch")
            r = {k: a[k] for k in ["path", "sha256", "bytes"]}
            body = read_ref(r, 0o700 if role.endswith("_elf") else 0o600, 256 << 20)
            if role.endswith("_elf"):
                require(body[:6] == b"\x7fELF\x02\x01" and body[18:20] == b"\x3e\x00", "Linux amd64 executable required")
            artifacts[role] = r
        require(set(artifacts) == ARTIFACT_ROLES, "incomplete artifact roles")
        inventory = decode(read_ref(artifacts["source_inventory"], limit=16 << 20))
        exact_keys(inventory, {"schema", "source_root", "files"})
        require(inventory["schema"] == "anas.mail-native-history-public-source-inventory/v1"
                and inventory["source_root"] == str(self.source) and type(inventory["files"]) is list
                and 1 <= len(inventory["files"]) <= 10000, "source inventory shape")
        source_rows = {}
        for x in inventory["files"]:
            exact_keys(x, {"path", "sha256", "bytes", "mode"})
            rel = PurePosixPath(x["path"])
            require(not rel.is_absolute() and ".." not in rel.parts and str(rel) == x["path"] and x["path"] not in source_rows,
                    "source inventory path")
            require(type(x["mode"]) is int and x["mode"] in (0o600, 0o644, 0o700, 0o755), "source mode")
            b = file_bytes(self.source / str(rel), x["mode"], 256 << 20)
            require(len(b) == x["bytes"] and digest(b) == x["sha256"], "source input changed")
            source_rows[str(rel)] = x
        actual = set()
        for p in self.source.rglob("*"):
            require(not p.is_symlink(), "source symlink refused")
            if p.is_file(): actual.add(str(p.relative_to(self.source)))
            else: require(p.is_dir(), "nonregular source input")
        require(actual == set(source_rows), "public source inventory exact set mismatch")
        self.value = value; self.sha256 = digest(raw); self.path = Path(path); self.artifacts = artifacts
        self.source_rows = source_rows; self.sid = sid; self.run_id = value["run_id"]
        self.deadline = value["hard_deadline_unix"]
        self.names = {"dms": "anas_mail_history_dms_" + sid, "postgres": "anas_mail_history_pg_" + sid,
                      "roundcube": "anas_mail_history_rc_" + sid, "network": "anas_mail_history_net_" + sid}
        self.images = {"dms": "anas-mail-history-dms:" + sid, "roundcube": "anas-mail-history-rc:" + sid}

    def source_bytes(self, rel):
        require(rel in self.source_rows, "source dependency missing")
        x = self.source_rows[rel]; b = file_bytes(self.source / rel, x["mode"], 256 << 20)
        require(digest(b) == x["sha256"] and len(b) == x["bytes"], "source dependency drift")
        return b

    def container_path(self, path):
        p = canonical(path)
        if p.is_relative_to(self.dms / "input"): return "/input/" + str(p.relative_to(self.dms / "input"))
        require(p.is_relative_to(self.case), "path outside case")
        return "/native-history/" + str(p.relative_to(self.case))

    def host_path(self, path):
        p = PurePosixPath(path)
        require(str(p) == path and p.is_absolute() and ".." not in p.parts, "container path syntax")
        if p.is_relative_to(PurePosixPath("/input")): return self.dms / "input" / str(p.relative_to("/input"))
        require(p.is_relative_to(PurePosixPath("/native-history")), "container path scope")
        return self.case / str(p.relative_to("/native-history"))

    def private_ref(self, path, mode=0o600, limit=8 << 20):
        r = ref(path, mode, limit); r["path"] = self.container_path(path); return r

class Phase:
    def __init__(self, plan, phase, entry_monotonic=None):
        require(phase in PHASES, "unknown phase")
        self.plan = plan; self.name = phase; self.seconds, self.tail = PHASES[phase]
        require(plan.deadline - time.time() > self.seconds + self.tail, "complete phase and exact future tail unavailable")
        self.started = now(); self.end = (time.monotonic() if entry_monotonic is None else entry_monotonic) + self.seconds
        require(self.end > time.monotonic(), "phase input verification exhausted its own window")
        folder = ensure_directory(plan.private / "foundation")
        self.folder = mkdir(folder / phase)
        self.commands = []; self.started_child = None; self.resources = []
        put(self.folder / "intent.json", {"schema": "anas.mail-native-history-foundation-phase-intent/v1", "purpose": PURPOSE,
            "run_id": plan.run_id, "phase": phase, "plan_sha256": plan.sha256, "started_at": self.started,
            "phase_seconds": self.seconds, "later_reserved_seconds": self.tail, "hard_deadline_unix": plan.deadline})

    def admit(self, seconds):
        if self.end - time.monotonic() < seconds or self.plan.deadline - time.time() < seconds + self.tail:
            raise Incomplete("full original command timeout unavailable; command not started")

    def pause(self): self.admit(1); time.sleep(1)

    def run(self, argv, data=None, timeout=120, check=True, kind="read"):
        require(type(argv) is list and argv and all(type(s) is str and "\x00" not in s for s in argv), "fixed argv required")
        require(type(timeout) is int and timeout > 0 and kind in {"read", "create", "write", "test", "normal-stop", "remove"}, "command contract")
        self.admit(timeout)
        n = len(self.commands) + 1; folder = mkdir(self.folder / ("command-%03d" % n))
        if data is not None: write(folder / "stdin.bin", data)
        intent = {"schema": "anas.mail-native-history-command-intent/v1", "run_id": self.plan.run_id,
                  "plan_sha256": self.plan.sha256, "phase": self.name, "sequence": n, "argv": argv,
                  "kind": kind, "original_timeout_seconds": timeout, "started_at": now(),
                  "stdin_present": data is not None}
        put(folder / "intent.json", intent)
        output = folder / "stdout-stderr.bin"
        fd = os.open(output, os.O_WRONLY | os.O_CREAT | os.O_EXCL | os.O_NOFOLLOW, 0o600)
        child = None
        try:
            with os.fdopen(fd, "wb") as f:
                os.fchmod(f.fileno(), 0o600)
                child = subprocess.Popen(argv, stdin=subprocess.PIPE if data is not None else subprocess.DEVNULL,
                    stdout=f, stderr=subprocess.STDOUT, cwd=self.plan.source,
                    env={"PATH": "/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin", "LANG": "C.UTF-8", "TZ": "UTC"})
                self.started_child = child; start_ticks = ticks(child.pid)
                put(folder / "started.json", {"pid": child.pid, "start_ticks": start_ticks or 0,
                    "birth_observed": start_ticks is not None, "observed_at": now()})
                try: child.communicate(input=data, timeout=timeout)
                except subprocess.TimeoutExpired:
                    put(folder / "unknown.json", {"state": "UNKNOWN", "pid": child.pid, "start_ticks": start_ticks or 0,
                        "reason": "original-command-timeout", "no_signal_or_replay": True, "observed_at": now()})
                    raise Unknown("command terminal unavailable; preserve exact child without signal")
                f.flush(); os.fsync(f.fileno())
            self.started_child = None
            terminal = {"schema": "anas.mail-native-history-command-terminal/v1", "run_id": self.plan.run_id,
                        "plan_sha256": self.plan.sha256, "phase": self.name, "sequence": n, "argv": argv,
                        "kind": kind, "rc": child.returncode, "pid": child.pid, "start_ticks": start_ticks or 0,
                        "finished_at": now(), "stdout_stderr": self.plan.private_ref(output, limit=256 << 20),
                        "original_timeout_seconds": timeout, "runtime_unknown": False}
            put(folder / "terminal.json", terminal); self.commands.append(ref(folder / "terminal.json"))
            raw = file_bytes(output, limit=256 << 20)
            result = subprocess.CompletedProcess(argv, child.returncode, raw)
            result.evidence = ref(folder / "terminal.json")
            if check and result.returncode: raise KnownFailure("owned command returned nonzero; raw preserved")
            return result
        except BaseException:
            if child is not None and child.poll() is None:
                # No generic finally kill, stop, rm, replay, or forced wait is allowed.
                self.started_child = child
            raise

    def docker(self, *args, **kwargs):
        require(digest(file_bytes(self.plan.docker, 0o700)) == self.plan.value["docker"]["sha256"], "Docker wrapper changed")
        return self.run([str(self.plan.docker), *args], **kwargs)

    def resource(self, role, result, expected):
        require(role in {"dms", "postgres", "roundcube", "network"} and result.returncode == 0, "resource creation not confirmed")
        ids = re.findall(rb"(?m)^[a-f0-9]{64}$", result.stdout)
        require(len(ids) == 1, "creation reply lacks one exact Docker ID")
        identifier = ids[0].decode()
        folder = ensure_directory(self.plan.private / "resources")
        value = {"schema": "anas.mail-native-history-created-resource/v1", "run_id": self.plan.run_id,
                 "plan_sha256": self.plan.sha256, "role": role, "id": identifier,
                 "name": self.plan.names[role], "expected": expected, "create_terminal": result.evidence}
        put(folder / (role + ".json"), value); self.resources.append(ref(folder / (role + ".json")))
        return identifier

    def finish(self, status, data=None, error_type=""):
        require(status in {"HELD", "FENCED", "INCOMPLETE", "FAIL", "UNKNOWN", "STOPPED"}, "phase status")
        if self.started_child is not None and self.started_child.poll() is None: status = "UNKNOWN"
        if status in {"HELD", "FENCED", "STOPPED"} and time.monotonic() > self.end:
            status = "INCOMPLETE"
            data = {**(data or {}), "known_local_completion_after_phase_window": True}
        value = {"schema": "anas.mail-native-history-foundation-phase-result/v1", "purpose": PURPOSE,
                 "run_id": self.plan.run_id, "phase": self.name, "plan_sha256": self.plan.sha256,
                 "started_at": self.started, "finished_at": now(), "status": status,
                 "runtime_unknown": status == "UNKNOWN", "case_passed": False,
                 "commands": self.commands, "resources": self.resources, "data": data or {}, "error_type": error_type}
        put(self.folder / "result.json", value)
        print(json.dumps({"phase": self.name, "status": status, "runtime_unknown": value["runtime_unknown"],
                          "private_result": str(self.folder / "result.json"), "case_passed": False}))
        return value

def prior(plan, phase):
    p = plan.private / "foundation" / phase / "result.json"; v = read(p)
    require(v["schema"] == "anas.mail-native-history-foundation-phase-result/v1" and v["purpose"] == PURPOSE
            and v["run_id"] == plan.run_id and v["plan_sha256"] == plan.sha256 and v["phase"] == phase
            and v["status"] == "HELD" and v["runtime_unknown"] is False, "prior foundation not exactly held")
    for r in v["commands"]:
        t = decode(read_ref(r)); require(t["runtime_unknown"] is False and type(t["rc"]) is int, "prior command lacks terminal")
        raw_ref = dict(t["stdout_stderr"]); raw_ref["path"] = str(plan.host_path(raw_ref["path"])); read_ref(raw_ref, limit=256 << 20)
    return v


# Fixed read-only program for the future sole owner45-second fence. It is never
# run by a normal-stop path. The owner must retain its actual execution/streams.
FENCE_READ_SCRIPT = r"""import hashlib,json,os,pathlib,re,stat
root=pathlib.Path('/native-history'); private=root/'private'
def need(v):
 if not v: raise RuntimeError('native-writer-fence-refused')
def pairs(rows):
 out={}
 for k,v in rows:
  need(k not in out);out[k]=v
 return out
def load(p):
 s=p.lstat();need(stat.S_ISREG(s.st_mode) and s.st_nlink==1 and s.st_uid==os.geteuid() and stat.S_IMODE(s.st_mode)==0o600 and not p.is_symlink() and s.st_size<=8*1024*1024)
 b=p.read_bytes();return json.loads(b,object_pairs_hook=pairs),hashlib.sha256(b).hexdigest()
plan,psha=load(private/'foundation-plan.json')
paths=['/input/dms.test','/input/service.test','/native-history/private/bin/old37-service.test','/native-history/private/bin/current39-service.test']
active=[]
for p in pathlib.Path('/proc').iterdir():
 if not p.name.isdigit():continue
 try:
  b=(p/'cmdline').read_bytes()
 except FileNotFoundError:continue
 need(len(b)<=65536)
 argv=[v.decode('utf-8','strict') for v in b.split(b'\0') if v]
 if argv and argv[0] in paths:active.append({'pid':int(p.name),'argv':argv})
births=[];results=[]
for phase in ['old37','migrate39','pre-native39','native39']:
 intent=private/(phase+'-intent.json'); result=private/(phase+'-result.json')
 need(intent.exists()==result.exists())
 if not result.exists():continue
 value,rsha=load(result);need(value['run_id']==plan['run_id'] and value['phase']==phase and value['status']!='UNKNOWN')
 pid=value['pid'];old=value['start_ticks'];need(type(pid) is int and pid>1 and type(old) is str and re.fullmatch('[1-9][0-9]*',old))
 try:current=int((pathlib.Path('/proc')/str(pid)/'stat').read_text().rsplit(')',1)[1].split()[19])
 except FileNotFoundError:current=0
 births.append({'phase':phase,'pid':pid,'expected_start_ticks':old,'current_start_ticks':str(current)})
 results.append({'phase':phase,'sha256':rsha})
need(not active and all(x['current_start_ticks']!=x['expected_start_ticks'] for x in births))
print(json.dumps({'schema':'anas.mail-native-history-container-writer-fence/v1','run_id':plan['run_id'],'plan_sha256':psha,'queried_elf_paths':paths,'active':active,'births':births,'go_results':results}))
"""
PG_FENCE_SQL = "SELECT json_build_object('database','anas_mail_cold_1025','role','anas_mail_model','active_clients',(SELECT count(*) FROM pg_stat_activity WHERE pid<>pg_backend_pid() AND (usename='anas_mail_model' OR datname='anas_mail_cold_1025')),'postmaster_started_at',to_char(pg_postmaster_start_time() AT TIME ZONE 'UTC','YYYY-MM-DD\"T\"HH24:MI:SS.US\"Z\"'));"
FENCE_INVENTORY_ARGS = ['ps', '-a', '--no-trunc', '--format', '{{json .}}']
GO_PHASES = [('old37','old_elf','^TestPrepareNativeHistoricalRoutes37$',1000,1030),
             ('migrate39','current_elf','^TestMigrateNativeHistoricalRoutes39$',200,230),
             ('pre-native39','current_elf','^TestCheckNativeHistoricalFixture39$',40,70),
             ('native39','current_elf','^TestRoundcubeNativeMailProtocol$',420,450)]

GO_ENV = {"MAIL_NATIVE_HISTORY_TEST": "1", "MAIL_NATIVE_HISTORY_INPUT": "/native-history/private/input.json",
 "MAIL_STORE_TEST_CONFIG": "/input/roundcube-store.json", "MAIL_ROUNDCUBE_NATIVE_CONFIG": "/input/roundcube-native.json",
 "MAIL_NATIVE_VPS_TEST": "1", "MAIL_NATIVE_VPS_FORWARD_TEST": "0", "MAIL_NATIVE_VPS_OFFLINE_TEST": "0",
 "MAIL_NATIVE_VPS_GUARD_TEST": "0", "MAIL_NATIVE_RESEND_PUBLIC": "0", "MAIL_NATIVE_TEST_HLONG_DOMAIN": "0",
 "MAIL_NATIVE_VPS_CROSSHOST_CONFIG": "", "MAIL_NATIVE_VPS_PUBLIC_CONFIG": "", "MAIL_NATIVE_WORKER_CONFIG": "",
 "MAIL_NATIVE_RESEND_NONCE": "", "MAIL_NATIVE_RESEND_KIND": ""}

def go_argv(plan, phase, dms_id):
    selected = [x for x in GO_PHASES if x[0] == phase]
    require(len(selected) == 1 and re.fullmatch(r"[a-f0-9]{64}", dms_id), "exact Go command phase/container")
    name, role, selector, go_seconds, command_seconds = selected[0]
    argv = [str(plan.docker), "exec"]
    for key, value in sorted(GO_ENV.items()): argv += ["-e", key + "=" + value]
    argv += [dms_id, "/native-history/" + BUILD_PATHS[role], "-test.v", "-test.count=1",
             "-test.run", selector, "-test.timeout", str(go_seconds) + "s"]
    return argv, command_seconds
