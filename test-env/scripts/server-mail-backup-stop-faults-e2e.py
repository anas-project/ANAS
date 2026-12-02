#!/usr/bin/env python3
# TEST_CASES: MAILMOD-T-085
"""Exercise the real Core backup stop barrier in an owned QEMU Mail fixture.

The wrapper replaces only one selected Compose stop/observation result. All
other calls reach the actual isolated daemon. No product timeout is shortened.
Raw command output and Docker inspect data stay in the private run directory.
"""

import argparse
import hashlib
import json
import os
from pathlib import Path
import re
import shutil
import signal
import subprocess
import sys
import time


def require(condition, message):
    if not condition:
        raise RuntimeError(message)


def write_json(path, value):
    path.write_text(json.dumps(value, indent=2, ensure_ascii=False) + "\n")
    path.chmod(0o600)


def command(argv, env, timeout=90):
    process = subprocess.Popen(argv, env=env, stdout=subprocess.PIPE,
                               stderr=subprocess.PIPE, start_new_session=True)
    try:
        stdout, stderr = process.communicate(timeout=timeout)
    except subprocess.TimeoutExpired:
        os.killpg(process.pid, signal.SIGTERM)
        try:
            stdout, stderr = process.communicate(timeout=10)
        except subprocess.TimeoutExpired:
            os.killpg(process.pid, signal.SIGKILL)
            stdout, stderr = process.communicate()
        raise RuntimeError("test command exceeded its outer deadline") from None
    return process.returncode, stdout, stderr


def parse_args():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--vm-id", required=True)
    parser.add_argument("--core", type=Path, required=True)
    parser.add_argument("--core-sha256", required=True)
    parser.add_argument("--workspace", type=Path, required=True)
    parser.add_argument("--container-prefix", required=True)
    parser.add_argument("--docker-socket", type=Path, required=True)
    parser.add_argument("--docker-root", type=Path, required=True)
    parser.add_argument("--report-root", type=Path, required=True)
    return parser.parse_args()


# The fixed configuration contains paths and a synthetic fault mode, no secrets.
# It is read from the wrapper's own private directory, not forwarded environment.
WRAPPER = r'''#!/usr/bin/python3
import json, os, pathlib, subprocess, sys, time
root = pathlib.Path(__file__).resolve().parent
cfg = json.loads((root / "fault.json").read_text())
args = sys.argv[1:]
project = args[args.index("--project-name") + 1] if "--project-name" in args else ""
target = bool(args and args[0] == "compose" and project == cfg["project"])
marker = root / "injected.json"
def mark(stage):
    fd = os.open(marker, os.O_WRONLY | os.O_CREAT | os.O_EXCL, 0o600)
    with os.fdopen(fd, "w") as handle:
        json.dump({"mode": cfg["mode"], "stage": stage, "pid": os.getpid(), "at": time.time()}, handle)
        handle.flush()
        os.fsync(handle.fileno())
if target and args[-1:] == ["stop"] and not marker.exists():
    if cfg["mode"] == "stop-error":
        mark("before-real-stop")
        sys.stderr.write("synthetic owned Mail stop failure\n")
        sys.exit(42)
    if cfg["mode"] == "stop-timeout":
        mark("waiting-for-real-Core-timeout")
        time.sleep(300)
        (root / "wrapper-timeout-finished-naturally").touch(mode=0o600, exist_ok=False)
        sys.exit(99)
    if cfg["mode"] == "stop-success-writer-running":
        mark("stop-acknowledged-without-stopping")
        sys.exit(0)
    if cfg["mode"] == "stopped-observation-unknown":
        result = subprocess.run([cfg["docker"], *args])
        if result.returncode != 0:
            sys.exit(result.returncode)
        (root / "real-stop-complete").touch(mode=0o600, exist_ok=False)
        sys.exit(0)
if (target and cfg["mode"] == "stopped-observation-unknown"
        and args[-4:] == ["ps", "--all", "--format", "json"]
        and (root / "real-stop-complete").exists() and not marker.exists()):
    mark("actual-stop-succeeded-observation-failed")
    sys.stderr.write("synthetic owned Mail status unavailable\n")
    sys.exit(43)
os.execv(cfg["docker"], [cfg["docker"], *args])
'''


def main():
    os.umask(0o077)
    args = parse_args()
    require(os.geteuid() == 0, "run only inside the owned guest as root")
    require(re.fullmatch(r"anas-mail-lab-[a-f0-9]{12}", args.vm_id), "invalid guest identity")
    identity = Path("/var/lib/cloud/data/instance-id").read_text().strip()
    dmi = " ".join(p.read_text().strip() for p in [
        Path("/sys/class/dmi/id/sys_vendor"), Path("/sys/class/dmi/id/product_name")])
    require(identity == args.vm_id and "QEMU" in dmi, "not the explicitly owned QEMU guest")
    suffix = args.vm_id.removeprefix("anas-mail-lab-")
    scope = Path("/var/lib/anas-mail-go-test-" + suffix)
    require(args.workspace.is_absolute() and args.workspace.resolve() == args.workspace
            and args.workspace.is_relative_to(scope) and args.workspace.is_dir(), "unexpected workspace")
    require(args.report_root.is_absolute() and args.report_root.is_relative_to(scope)
            and not args.report_root.exists()
            and args.report_root.parent.resolve() == args.report_root.parent,
            "report directory must be new and inside the owned scope")
    require(re.fullmatch(r"[a-z][a-z0-9_]{5,60}_", args.container_prefix), "invalid fixture prefix")
    require(args.docker_socket == Path("/run/anas-mail-test-" + suffix + ".sock")
            and args.docker_socket.is_socket(), "unexpected Docker socket")
    require(args.docker_root == scope / "docker"
            and args.docker_root.resolve() == args.docker_root, "unexpected Docker data root")
    require(args.core.is_file() and not args.core.is_symlink()
            and re.fullmatch(r"[a-f0-9]{64}", args.core_sha256)
            and hashlib.sha256(args.core.read_bytes()).hexdigest() == args.core_sha256,
            "Core executable identity mismatch")
    docker = shutil.which("docker")
    require(docker is not None, "Docker CLI missing")
    docker = str(Path(docker).resolve())
    env = dict(os.environ, DOCKER_HOST="unix://" + str(args.docker_socket))
    for key in ["DOCKER_CONTEXT", "DOCKER_TLS", "DOCKER_TLS_VERIFY", "DOCKER_CERT_PATH"]:
        env.pop(key, None)

    def d(*parts):
        code, output, _ = command([docker, "--host", env["DOCKER_HOST"], *parts], env)
        require(code == 0, "isolated Docker observation failed")
        return output

    info = json.loads(d("info", "--format", "{{json .}}"))
    require(Path(info["DockerRootDir"]) == args.docker_root, "Docker daemon root mismatch")

    def inspect_fixture():
        ids = d("ps", "-aq").decode().split()
        require(ids, "fixture has no containers")
        all_records = json.loads(d("inspect", *ids))
        records = {}
        for item in all_records:
            labels = item.get("Config", {}).get("Labels") or {}
            project = labels.get("com.docker.compose.project", "")
            if not project.startswith(args.container_prefix):
                continue
            directory = Path(labels.get("com.docker.compose.project.working_dir", "/"))
            require(directory.resolve() == directory and directory.is_relative_to(args.workspace / ".anas/deployments"),
                    "fixture project has a foreign workspace")
            records[item["Id"]] = item
        require(any((r["Config"].get("Labels") or {}).get("com.docker.compose.project")
                    == args.container_prefix + "mail" for r in records.values()), "real Mail project missing")
        require(any((r["Config"].get("Labels") or {}).get("com.docker.compose.project")
                    == args.container_prefix + "postgres" for r in records.values()), "real PostgreSQL project missing")
        return records

    def configuration(item):
        mounts = sorted(item.get("Mounts", []), key=lambda mount: mount["Destination"])
        require(len({mount["Destination"] for mount in mounts}) == len(mounts), "duplicate mount destination")
        return {"Config": item["Config"], "HostConfig": item["HostConfig"], "Image": item["Image"], "Mounts": mounts}

    def healthy(records, before=None):
        for identity, item in records.items():
            state = item["State"]
            expected_running = before[identity]["State"]["Running"] if before is not None else state["Running"]
            if state["Running"] != expected_running:
                return False
            if expected_running and state.get("Health", {}).get("Status", "healthy") != "healthy":
                return False
        return True

    initial = inspect_fixture()
    require(healthy(initial), "fixture must be healthy before fault injection")
    require(all(item["State"]["Running"] for item in initial.values()
                if (item["Config"].get("Labels") or {}).get("com.docker.compose.project")
                == args.container_prefix + "mail"), "all real Mail services must be running")
    require(any(item["State"]["Running"] for item in initial.values()
                if (item["Config"].get("Labels") or {}).get("com.docker.compose.project")
                == args.container_prefix + "postgres"), "real PostgreSQL must be running")
    transactions = args.workspace / ".anas/state/transactions"
    require(not any(transactions.glob("*.yml")), "fixture has an unresolved recovery transaction")
    args.report_root.mkdir(mode=0o700)
    private = args.report_root / "private"
    private.mkdir(mode=0o700)
    write_json(private / "initial-inspect.json", initial)
    summary = {"schema": "anas.mail-backup-stop-faults/v1", "vm_id": args.vm_id,
               "core_sha256": args.core_sha256, "workspace": str(args.workspace),
               "cases": [], "passed": False, "failure": None}
    snapshots = args.workspace / "snapshots"
    snapshot_names = sorted(path.name for path in snapshots.iterdir()) if snapshots.exists() else []
    try:
        for mode in ["stop-error", "stop-timeout", "stop-success-writer-running", "stopped-observation-unknown"]:
            print(json.dumps({"starting": mode}), flush=True)
            run = private / mode
            run.mkdir(mode=0o700)
            destination = run / "backup"
            destination.mkdir(mode=0o700)
            wrapper = run / "docker"
            wrapper.write_text(WRAPPER)
            wrapper.chmod(0o700)
            write_json(run / "fault.json", {"mode": mode, "project": args.container_prefix + "mail", "docker": docker})
            arguments = [str(args.core), "backup", "plan", "--to", str(destination),
                         "--mode", "copy", "-w", str(args.workspace), "--json"]
            code, stdout, stderr = command(arguments, env, timeout=180)
            (run / "plan.stdout").write_bytes(stdout)
            (run / "plan.stderr").write_bytes(stderr)
            require(code == 0, "real backup plan failed before fault injection")
            plan = json.loads(stdout)
            plan = plan.get("data", plan)
            require(plan.get("stop_containers") is True, "real backup plan would not stop writers")
            before = inspect_fixture()
            require(set(before) == set(initial) and healthy(before, initial), "fixture changed before fault injection")
            write_json(run / "before-inspect.json", before)
            child_env = dict(env, PATH=str(run) + os.pathsep + env.get("PATH", "/usr/bin:/bin"))
            arguments[2] = "create"
            arguments.append("--yes")
            start = time.monotonic()
            code, stdout, stderr = command(arguments, child_env, timeout=600)
            elapsed = time.monotonic() - start
            (run / "create.stdout").write_bytes(stdout)
            (run / "create.stderr").write_bytes(stderr)
            require((run / "injected.json").is_file(), "selected fault was not reached")
            result = json.loads(stdout)
            error = result.get("error") or {}
            require(code != 0 and isinstance(error, dict) and error.get("code") == "stop_failed",
                    "actual Core did not report stop_failed")
            require(result.get("ok") is not True and result.get("success") is not True,
                    "failed backup was reported successful")
            require(not list(destination.iterdir()), "failed stop created a backup artifact")
            names_after = sorted(path.name for path in snapshots.iterdir()) if snapshots.exists() else []
            require(names_after == snapshot_names, "failed stop created a snapshot")
            if mode == "stop-timeout":
                require(145 <= elapsed < 500, "real Core 150-second stop timeout was not exercised")
                require(not (run / "wrapper-timeout-finished-naturally").exists()
                        and "context deadline exceeded" in error.get("message", ""),
                        "wrapper completion was mistaken for the actual Core stop deadline")
            until = time.monotonic() + 180
            while True:
                after = inspect_fixture()
                require(set(after) == set(before), "backup compensation changed container identities")
                if healthy(after, before):
                    break
                require(time.monotonic() < until, "backup compensation did not restore service health")
                time.sleep(2)
            write_json(run / "after-inspect.json", after)
            require(all(configuration(before[key]) == configuration(after[key]) for key in before),
                    "backup compensation changed container configuration")
            require(not any(transactions.glob("*.yml")), "backup stop recovery transaction remained")
            summary["cases"].append({"mode": mode, "passed": True, "core_exit_code": code,
                                     "error_code": "stop_failed", "elapsed_seconds": round(elapsed, 3),
                                     "fault_reached": True, "no_backup_or_snapshot": True,
                                     "same_containers_and_configuration": True, "services_healthy": True})
            write_json(args.report_root / "summary.json", summary)
            print(json.dumps(summary["cases"][-1]), flush=True)
        summary["passed"] = True
    except BaseException as exc:
        # Assertion text is fixed and contains no command output or credentials.
        summary["failure"] = str(exc) if isinstance(exc, RuntimeError) else type(exc).__name__
        raise
    finally:
        write_json(args.report_root / "summary.json", summary)


if __name__ == "__main__":
    try:
        main()
    except BaseException as exc:
        if isinstance(exc, SystemExit):
            raise
        print(json.dumps({"failed": type(exc).__name__, "private_evidence_retained": True}), file=sys.stderr)
        raise SystemExit(1)
