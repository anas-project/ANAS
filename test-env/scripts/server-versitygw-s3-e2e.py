#!/usr/bin/env python3
# TEST_CASES: S3-T-001
"""Real S3/Resource/empty-workspace restore acceptance in an isolated daemon.

The two small consumer Modules are private test fixtures, never release input.
The companion pinned AWS SDK client receives credentials only through stdin.
"""
import argparse
import importlib.util
import json
import os
import pathlib
import re
import secrets
import shlex
import shutil
import subprocess
import sys
import time

spec = importlib.util.spec_from_file_location("workspace_helpers", pathlib.Path(__file__).with_name("immich-workspace-e2e.py"))
helpers = importlib.util.module_from_spec(spec)
spec.loader.exec_module(helpers)


def preflight(args):
    workspace = pathlib.Path(args.workspace)
    if sys.platform != "linux" or os.geteuid() != 0:
        raise RuntimeError("isolated Linux/Btrfs root execution required")
    if workspace.parent != pathlib.Path("/data") or not re.fullmatch(r"anas-s3-workspace-[a-f0-9]{8,32}", workspace.name):
        raise RuntimeError("a fresh /data/anas-s3-workspace-<hex> is required")
    if workspace.parent.resolve() != workspace.parent or any(pathlib.Path(str(workspace) + suffix).exists() for suffix in (".saved", ".backups")):
        raise RuntimeError("workspace and evidence paths must be fresh")
    if args.verify_existing:
        if workspace.resolve() != workspace or not workspace.is_dir():
            raise RuntimeError("existing test workspace must be a real directory")
        saved = json.loads(pathlib.Path(str(workspace) + ".reports/input-config.json").read_text())
        if saved["global"]["container_prefix"] != "anas_s3_" + workspace.name.rsplit("-", 1)[-1] + "_" or saved["global"]["email"] != "fixture@example.test":
            raise RuntimeError("existing workspace is not this driver's disposable fixture")
    elif any(pathlib.Path(str(workspace) + suffix).exists() for suffix in ("", ".reports")):
        raise RuntimeError("workspace and evidence paths must be fresh")
    namespace = os.environ.get("ANAS_UPGRADE_NETNS_PATH", "")
    if not re.fullmatch(r"/(?:var/)?run/netns/anas-[a-zA-Z0-9_-]+", namespace) or not os.path.samestat(os.stat(namespace), os.stat("/proc/self/ns/net")):
        raise RuntimeError("runner must enter the explicitly selected test network namespace")
    host = os.environ.get("DOCKER_HOST", "")
    if not re.fullmatch(r"unix:///(?:var/)?run/anas[^/]*(?:test|e2e)[^/]*\.sock", host):
        raise RuntimeError("explicit isolated ANAS test Docker socket required")
    root = helpers.command(["docker", "info", "--format", "{{.DockerRootDir}}"]).decode().strip()
    if not re.search(r"anas.*(?:test|e2e)", root):
        raise RuntimeError("fresh isolated test Docker daemon required; existing containers are never removed")
    ids = helpers.command(["docker", "ps", "-aq"]).decode().split()
    if ids:
        if not args.verify_existing:
            raise RuntimeError("fresh isolated daemon required")
        for row in json.loads(helpers.command(["docker", "inspect", *ids])):
            directory = row["Config"].get("Labels", {}).get("com.docker.compose.project.working_dir", "")
            if not directory.startswith(str(workspace / ".anas/deployments") + "/"):
                raise RuntimeError("unrelated test containers exist; no mutation allowed")
    if helpers.command(["findmnt", "-n", "-o", "FSTYPE", "--target", workspace.parent]).decode().strip() != "btrfs":
        raise RuntimeError("real Btrfs is required")
    for binary in (args.anas, args.sdk):
        if not pathlib.Path(binary).is_file() or not os.access(binary, os.X_OK):
            raise RuntimeError("explicit ANAS and SDK binaries required")
    if not helpers.read_yaml(pathlib.Path(args.modules) / "versitygw/module.yml")["version"] == "1.7.0":
        raise RuntimeError("fixed VersityGW source version changed")
    if not re.fullmatch(r"sha256:[0-9a-f]{64}", args.image_id):
        raise RuntimeError("explicit tested candidate image ID required")
    actual = helpers.command(["docker", "image", "inspect", "ghcr.io/anas-project/anas-versitygw:1.7.0-r4", "--format", "{{.Id}}"] ).decode().strip()
    if actual != args.image_id:
        raise RuntimeError("candidate image does not match the explicit baseline")
    return workspace


class Suite:
    def __init__(self, args, workspace):
        self.args, self.workspace = args, workspace
        self.reports = pathlib.Path(str(workspace) + ".reports")
        self.reports.mkdir(mode=0o700, exist_ok=args.verify_existing)
        self.fixture = self.reports / "fixture/modules"
        if args.verify_existing:
            self.reports = self.reports / ("verification-" + secrets.token_hex(4))
            self.reports.mkdir(mode=0o700)
        self.backups = pathlib.Path(str(workspace) + ".backups")
        self.prefix = "anas_s3_" + workspace.name.rsplit("-", 1)[-1] + "_"
        self.report = {"status": "running", "checks": {}, "workspace": str(workspace), "docker_host": os.environ["DOCKER_HOST"], "binary_sha256": {"anas": helpers.digest(args.anas), "sdk": helpers.digest(args.sdk)}}
        self.report["scope"] = "recovery" if args.recovery_only else "full"
        self.phase = "prepare"

    def cli(self, label, *args, success=True):
        self.phase = label
        result = subprocess.run([self.args.anas, *map(str, args), "--json"], capture_output=True, timeout=1800)
        helpers.write_private_bytes(self.reports / (label + ".json"), result.stdout)
        helpers.write_private_bytes(self.reports / (label + ".stderr"), result.stderr)
        assert (result.returncode == 0) == success, "ANAS operation outcome: " + label
        return json.loads(result.stdout)

    def mark(self, name):
        self.report["checks"][name] = True
        print("PASS: " + name, flush=True)

    def load(self):
        active = helpers.read_yaml(self.workspace / ".anas/state/active.yml")["active_deployment"]
        root = self.workspace / ".anas/deployments" / active
        manifest = helpers.read_yaml(root / "deployment.yml")
        self.envs, self.directories = {}, {}
        for name in ("versitygw", "s3first", "s3second", "lego"):
            source = manifest["modules"][name].get("artifact_deployment") or active
            directory = self.workspace / ".anas/deployments" / source / "modules" / name
            self.directories[name] = directory
            self.envs[name] = helpers.env_file(directory / ".env")
        provider = self.envs["versitygw"]
        tls = self.envs["lego"]
        def principal(name):
            env = self.envs[name]
            key = "ANAS_OBJECT_STORAGE_RESOURCE__" + name.upper() + "__OBJECTS__"
            return {"Access": env[key + "ACCESS_KEY_ID"], "Secret": env[key + "SECRET_ACCESS_KEY"], "Bucket": env[key + "BUCKET"]}
        self.input = {"Endpoint": provider["VERSITYGW_ENDPOINT"], "EntryIP": self.args.host_ip, "Region": provider["VERSITYGW_REGION"],
                      "CAFile": str(pathlib.Path(tls["ANAS_TLS_CERTS_DIR"]) / tls["ANAS_TLS_INTERNAL_CA_NAME"]), "ProbeBucket": "anas-e2e-" + secrets.token_hex(4),
                      "Root": {"Access": provider["VERSITYGW_ROOT_ACCESS_KEY"], "Secret": provider["VERSITYGW_ROOT_SECRET_KEY"]}, "First": principal("s3first"), "Second": principal("s3second")}
        assert self.input["First"]["Access"] != self.input["Second"]["Access"] and self.input["First"]["Secret"] != self.input["Second"]["Secret"]
        for name, other in (("s3first", "Second"), ("s3second", "First")):
            text = (self.directories[name] / ".env").read_text()
            assert self.input[other]["Secret"] not in text and self.input["Root"]["Secret"] not in text
        # Persist only sanitized metadata in the acceptance report.
        self.report["images"] = json.loads(helpers.command(["docker", "inspect", self.prefix + "versitygw", "--format", "{{json .Image}}"] ))
        assert self.report["images"] == self.args.image_id, "runtime candidate image changed"

    def wait_ready(self, label):
        """apply/restart/start return once containers are started, not when
        Traefik routes to a healthy gateway. Wait for both before any client
        request so a startup window is never read as an S3 result."""
        self.phase = label + "-readiness"
        host = self.input["Endpoint"].split("://", 1)[1].split("/", 1)[0]
        name, port = host.rsplit(":", 1)
        deadline = time.monotonic() + 180
        while time.monotonic() < deadline:
            health = subprocess.run(["docker", "inspect", self.prefix + "versitygw", "--format", "{{.State.Health.Status}}"], capture_output=True, timeout=30)
            if health.stdout.decode().strip() == "healthy":
                probe = subprocess.run(["curl", "-sS", "-o", "/dev/null", "-w", "%{http_code}", "--cacert", self.input["CAFile"], "--max-time", "10",
                                        "--resolve", name + ":" + port + ":" + self.args.host_ip, "https://" + host + "/"], capture_output=True, timeout=30)
                # Anonymous S3 access is refused by the gateway itself (403);
                # 404 is Traefik without a route yet.
                if probe.stdout.decode() == "403":
                    return
            time.sleep(2)
        raise RuntimeError("gateway did not become healthy and routed: " + label)

    def sdk(self, label, mode, first=None):
        self.phase = label
        request = dict(self.input, Mode=mode)
        if first is not None:
            request["First"] = first
        result = subprocess.run([self.args.sdk], input=json.dumps(request).encode(), capture_output=True, timeout=360)
        helpers.write_private_bytes(self.reports / (label + ".json"), result.stdout)
        assert result.returncode == 0, "real AWS SDK failed: " + label
        assert json.loads(result.stdout)["passed"] is True
        self.mark(label)

    def provider(self, label, principal, operation, success=True):
        self.phase = label
        env = self.envs["versitygw"]
        values = {"ADMIN_ACCESS_KEY": env["VERSITYGW_ROOT_ACCESS_KEY"], "ADMIN_SECRET_KEY": env["VERSITYGW_ROOT_SECRET_KEY"],
                  "ADMIN_ENDPOINT_URL": "http://127.0.0.1:7071", "VGW_REGION": env["VERSITYGW_REGION"],
                  "ANAS_RESOURCE_BUCKET": principal["Bucket"], "ANAS_RESOURCE_ACCESS_KEY_ID": principal["Access"], "ANAS_RESOURCE_SECRET_ACCESS_KEY": principal["Secret"]}
        script = "set -eu\n" + "\n".join("export " + key + "=" + shlex.quote(value) for key, value in values.items()) + "\n" + (self.directories["versitygw"] / "providers/object_storage/provision.sh").read_text()
        result = subprocess.run(["docker", "exec", "-i", self.prefix + "versitygw", "sh", "-s", "--", operation], input=script.encode(), capture_output=True, timeout=150)
        assert (result.returncode == 0) == success, "Provider operation outcome: " + label
        if not success:
            assert b"already belongs to another principal" in result.stderr
        self.mark(label)

    def run(self):
        if self.args.verify_existing:
            if self.args.recovery_only:
                self.load()
                self.verify_recovery()
            else:
                self.verify()
            return
        source = pathlib.Path(self.args.modules).resolve()
        fixture = self.fixture
        shutil.copytree(source, fixture)
        for item in ("go.mod", "go.sum"):
            shutil.copyfile(source.parent / item, fixture.parent / item)
        shutil.copytree(source.parent / "contracts", fixture.parent / "contracts")
        for name in ("s3first", "s3second"):
            directory = fixture / name
            directory.mkdir()
            (directory / "module.yml").write_text(f'''api_version: anas.module/v1
kind: Module
name: {name}
version: 0.0.1
revision: 1
status: developing
abi:
  supports: [anas.module-hook/v1]
runtime:
  type: compose
  compose_file: docker-compose.yml
dependencies:
  contracts:
    - name: object_storage
      version: ">=1.0.0 <2.0.0"
      selected_by: object_storage_type
      interfaces: [s3]
      default: s3
resources:
  requires:
    - id: objects
      contract: object_storage
      binding: object_storage_type
      spec:
        bucket: anas-e2e-{name}
        credential:
          policy: generated
        deletion_policy: retain
config:
  defaults:
    object_storage_type: auto
  types:
    object_storage_type: string
''')
            (directory / "docker-compose.yml").write_text('services:\n  fixture:\n    image: docker.io/library/alpine:3.22.1\n    command: [sleep, infinity]\n    network_mode: none\n    env_file: [.env]\n')
        config = {"modules": {"s3first": {}, "s3second": {}, "versitygw": {}, "traefik": {"config": {"base_port": self.args.port}}},
                  "rollback": {"snapshot": {"backend": "btrfs"}}, "global": {"base_domain": "s3" + secrets.token_hex(4) + ".test", "virtual_domain": True,
                  "email": "fixture@example.test", "timezone": "Etc/UTC", "container_prefix": self.prefix, "network_prefix": self.prefix,
                  "host_ip": self.args.host_ip, "host_lan_ip": self.args.host_lan_ip, "host_lan_bridge_ip": self.args.host_lan_bridge_ip}}
        path = self.reports / "input-config.json"
        helpers.write_json(path, config)
        self.cli("init", "init", self.workspace, "-c", path, "--module-root", fixture, "-y")
        self.cli("apply", "apply", "-w", self.workspace, "--module-root", fixture, "--update-lock", "-y")
        self.verify()

    def verify(self):
        fixture = self.fixture
        self.load()
        self.wait_ready("deployed")
        original = dict(self.input["First"])
        self.sdk("s3-protocol-and-two-resource-isolation", "exercise")
        self.provider("ensure-idempotent", original, "ensure")
        self.provider("inspect-ready", original, "inspect")
        self.provider("owner-conflict-rejected", dict(original, Bucket=self.input["Second"]["Bucket"]), "ensure", success=False)
        self.sdk("owner-conflict-preserves-second", "verify")
        self.provider("rotate-one-principal", dict(original, Secret=secrets.token_hex(24)), "rotate_credential")
        self.sdk("retired-credential-rejected", "reject", first=original)
        self.provider("restore-managed-resource-secret", original, "ensure")
        self.cli("repeat-apply", "apply", "-w", self.workspace, "--module-root", fixture, "--update-lock", "-y")
        self.load()
        assert self.input["First"] == original
        self.wait_ready("repeat-apply")
        self.cli("restart", "restart", "-w", self.workspace)
        self.wait_ready("restart")
        self.sdk("restart-persistence", "verify")
        self.verify_recovery()

    def verify_recovery(self):
        original = dict(self.input["First"])
        self.wait_ready("pre-recovery")
        self.sdk("pre-recovery-resource-state", "verify")
        self.backups.mkdir(mode=0o700)
        hashes = {str(path.relative_to(self.workspace)): helpers.digest(path) for path in (self.workspace / "config.yml", self.workspace / ".anas/secrets.yml")}
        created = self.cli("backup-create", "backup", "create", "-w", self.workspace, "--to", self.backups, "--mode", "copy", "-y")
        self.cli("backup-verify", "backup", "verify", "--to", self.backups, "--backup-id", created["backup_id"])
        self.cli("stop", "stop", "-w", self.workspace)
        self.workspace.rename(pathlib.Path(str(self.workspace) + ".saved"))
        assert not self.workspace.exists()
        # The backup contract requires an initialized empty workspace. Init
        # creates its metadata only; no service or Resource is provisioned.
        self.cli("empty-init", "init", self.workspace, "-c", self.fixture.parents[1] / "input-config.json", "--module-root", self.fixture, "-y")
        assert not (self.workspace / "data/versitygw").exists()
        restored = self.cli("empty-restore", "backup", "restore", "-w", self.workspace, "--from", self.backups, "--backup-id", created["backup_id"], "-y")
        assert all(helpers.digest(self.workspace / path) == digest for path, digest in hashes.items())
        if any(step.startswith("anas apply ") for step in restored.get("next_steps", [])):
            self.cli("restored-apply", "apply", "-w", self.workspace, "--module-root", self.fixture, "--update-lock", "-y")
        else:
            self.cli("restored-start", "start", "-w", self.workspace)
        self.load()
        assert self.input["First"] == original
        self.wait_ready("restored")
        self.sdk("empty-workspace-resource-object-and-iam-restore", "verify")
        self.report.update(status="passed", backup_id=created["backup_id"])


def main():
    os.umask(0o077)
    parser = argparse.ArgumentParser(description=__doc__)
    for name in ("anas", "sdk", "modules", "workspace", "host-ip", "host-lan-ip", "host-lan-bridge-ip", "image-id"):
        parser.add_argument("--" + name, required=True)
    parser.add_argument("--port", type=int, required=True)
    parser.add_argument("--verify-existing", action="store_true", help="recheck only this driver's disposable fixture, before any backup/restore attempt")
    parser.add_argument("--recovery-only", action="store_true", help="verify seeded Resource data and the complete empty-workspace restore; requires --verify-existing")
    args = parser.parse_args()
    if args.recovery_only and not args.verify_existing:
        parser.error("--recovery-only requires --verify-existing")
    suite = Suite(args, preflight(args))
    try:
        suite.run()
    except BaseException as error:
        suite.report.update(status="failed", failed_phase=suite.phase, error_type=type(error).__name__, failure_origin=helpers.failure_origin(error))
    finally:
        helpers.write_json(suite.reports / "report.json", suite.report)
    print(json.dumps({"status": suite.report["status"], "report": str(suite.reports / "report.json"), "retained_for_inspection": True}))
    return 0 if suite.report["status"] == "passed" else 1


if __name__ == "__main__":
    sys.exit(main())
