#!/usr/bin/env python3
"""Build current test binaries and run one offline, disposable ARM64 VM.

All assets must already exist and match assets.json. This driver never starts
the host's Docker or mounts a host directory in the VM. The optional identity
test creates an isolated, disposable test domain inside the offline VM only.
"""
# TEST_CASES: FILEACCESS-T-022, FILEACCESS-T-023, FILEACCESS-T-024, FILEACCESS-T-025, FILEACCESS-T-026, FILEACCESS-T-027, FILEACCESS-T-028, FILEACCESS-T-029, GPD-T-003
from pathlib import Path
import argparse
import gzip
import hashlib
import json
import os
import platform
import re
import shutil
import stat
import subprocess
import time


def sha(path: Path) -> str:
    with path.open("rb") as file:
        return hashlib.file_digest(file, "sha256").hexdigest()


def release_metadata(text, *, architectures=("arm64", "amd64")):
    """Malformed/truncated serial evidence fails without interrupting cleanup."""
    # A native KVM run requests AMD64 only; the existing cross-architecture
    # run must still provide both results. Never infer scope from the output.
    expected = set(architectures)
    if not expected or len(expected) != len(architectures) or not expected <= {"arm64", "amd64"}:
        raise ValueError("invalid explicitly requested architecture scope")
    images, seen, valid = [], set(), True
    for line in text.splitlines():
        if not line.startswith("ANAS_RELEASE_IMAGE_METADATA="):
            continue
        try:
            item = json.loads(line.removeprefix("ANAS_RELEASE_IMAGE_METADATA="))
            arch = item["architecture"]
            if arch not in expected or arch in seen or not re.fullmatch(r"sha256:[a-f0-9]{64}", item["image_id"]) or type(item["size"]) is not int or item["size"] <= 0:
                raise ValueError("invalid image metadata")
            if item["entrypoint"] != ["/usr/bin/tini", "--", "/usr/local/bin/anas-entrypoint.sh"]:
                raise ValueError("substituted entrypoint")
            seen.add(arch)
            images.append(item)
        except (ValueError, TypeError, KeyError):
            valid = False
    return images, valid and seen == expected


def archive_entry(output, name, *, source=None, body=b"", mode=stat.S_IFDIR | 0o755, inode=1):
    size = source.stat().st_size if source is not None else len(body)
    if source is not None:
        mode = stat.S_IFREG | (0o755 if name.startswith("inputs/bin/") else 0o644)
    encoded = name.encode() + b"\0"
    fields = [inode, mode, 0, 0, 1, 0, size, 0, 0, 0, 0, len(encoded), 0]
    header = b"070701" + b"".join(f"{value:08x}".encode() for value in fields) + encoded
    output.write(header)
    output.write(b"\0" * (-len(header) % 4))
    if source is not None:
        with source.open("rb") as file:
            shutil.copyfileobj(file, output, 1 << 20)
    else:
        output.write(body)
    output.write(b"\0" * (-size % 4))


def main() -> int:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--assets", type=Path, required=True, help="Verified Docker/rootfs/modloop assets")
    parser.add_argument("--kernel-dir", type=Path, required=True, help="Verified vfkit, Image and initramfs-virt")
    parser.add_argument("--go-root", type=Path, required=True, help="Existing Go toolchain root; never downloaded")
    parser.add_argument("--output", type=Path, required=True, help="New directory, must not already exist")
    parser.add_argument("--gopeed-binary", type=Path, help="Optional, separately built pinned ARM64 engine; no UI acceptance")
    parser.add_argument("--gopeed-admission", action="store_true", help="Actual Core/job/hostd startup and failure-stop in the offline VM")
    parser.add_argument("--samba-identity", action="store_true", help="Test a fresh AD/member pair inside this offline VM")
    parser.add_argument("--native-build-bundle", type=Path, help="Offline source/compiler bundle for the native Samba adapter")
    parser.add_argument("--native-module", type=Path, help="Previously built ARM64 Samba 4.23.6 native adapter")
    parser.add_argument("--release-build-bundle", type=Path, help="Verified offline inputs for the exact r8 Dockerfile, ARM64 and AMD64")
    parser.add_argument("--release-dns-probe", action="store_true", help="Only diagnose AMD64 runtime-stage startup; not a release/native acceptance run")
    args = parser.parse_args()
    if args.gopeed_admission and (not args.gopeed_binary or args.release_build_bundle or args.samba_identity):
        parser.error("admission uses the explicit API engine and a separate bounded runtime fixture")
    if args.release_dns_probe and not (args.release_build_bundle and args.samba_identity):
        parser.error("the bounded DNS probe requires release inputs and an isolated domain")
    if args.samba_identity and not (args.native_build_bundle or args.native_module or args.release_build_bundle):
        parser.error("the Samba identity fixture requires an explicit native module or offline build bundle")
    if args.native_build_bundle and args.native_module:
        parser.error("select one native module input")
    if args.release_build_bundle and (args.native_build_bundle or args.native_module):
        parser.error("release images must use their own built native module, not a substituted artifact")
    if platform.system() != "Darwin" or platform.machine() != "arm64":
        parser.error("this fixture driver requires an Apple Silicon Mac")
    if os.geteuid() == 0:
        parser.error("run the host driver as an ordinary user")
    fixture = Path(__file__).resolve().parent
    repository = fixture.parents[2]
    output = args.output.absolute()
    assets, kernels, toolchain = args.assets.resolve(), args.kernel_dir.resolve(), args.go_root.resolve()
    for path in [output, assets, kernels, toolchain]:
        if any(character in str(path) for character in ",\n\r"):
            parser.error("paths containing commas or line breaks are unsupported")
    expected = json.loads((fixture / "assets.json").read_text())
    verified = {}
    for name, record in expected.items():
        source = (kernels if name in {"vfkit", "Image", "initramfs-virt"} else assets) / name
        if not source.is_file() or source.stat().st_size != record["bytes"] or sha(source) != record["sha256"]:
            parser.error("asset size or digest mismatch: " + name)
        verified[name] = source
    if not (toolchain / "bin/go").is_file():
        parser.error("Go toolchain is missing")
    output.mkdir(mode=0o700, parents=False, exist_ok=False)
    binary_dir = output / "bin"
    binary_dir.mkdir()
    environment = os.environ.copy()
    environment.update(GOROOT=str(toolchain), GOTOOLCHAIN="local", GOPROXY="off", GOSUMDB="off",
                       GOOS="linux", GOARCH="arm64", CGO_ENABLED="0")
    environment["PATH"] = str(toolchain / "bin") + ":" + environment["PATH"]
    jobs = [
        ("file-access-prepare", ["build", "./cmd/anas-file-access-prepare"]),
        ("file-access-guard", ["build", "./cmd/anas-file-access-guard"]),
        ("fileaccess-docker.test", ["test", "-c", "./internal/fileaccess"]),
        ("runner-docker.test", ["test", "-c", "./internal/runner"]),
    ]
    if args.gopeed_binary is not None:
        if not args.gopeed_binary.is_file():
            parser.error("explicit upstream engine binary is missing")
        jobs.append(("engine-guard", ["build", "./modules/gopeed/engine/guard"]))
        shutil.copyfile(args.gopeed_binary, binary_dir / "gopeed")
    if args.samba_identity:
        jobs.extend([
            ("samba-identity.test", ["test", "-c", "./modules/samba_fs/fileaccess"]),
            ("anas-samba-file-access", ["build", "./modules/samba_fs/fileaccess/cmd"]),
        ])
    if args.gopeed_admission:
        jobs.extend([("anas-hostd", ["build", "./cmd/anas-hostd"]),
                     ("admission-init", ["build", "./test-env/fixtures/file-access-install/admission-init"])])
    with (output / "compile.log").open("w") as log:
        for name, job in jobs:
            flags = ["-trimpath", "-buildvcs=false"]
            if args.gopeed_admission:
                flags += ["-ldflags", "-X github.com/anas-project/ANAS/internal/buildinfo.Version=0.1.1-admission-fixture -X github.com/anas-project/ANAS/internal/buildinfo.Commit=feb3934a65ecfb66c6832bd8de9af2125412568e"]
            command = [str(toolchain / "bin/go")] + job[:-1] + flags + ["-o", str(binary_dir / name), job[-1]]
            subprocess.run(command, cwd=repository, env=environment, stdout=log, stderr=subprocess.STDOUT, check=True, timeout=150)
    initramfs, disk, console = output / "initramfs", output / "disposable.raw", output / "console.log"
    inputs = [("inputs/" + name, fixture / name) for name in ["guest-bootstrap.sh", "poweroff.py"]]
    inputs += [("inputs/bin/" + name, binary_dir / name) for name, _ in jobs]
    if args.release_build_bundle:
        inputs += [("inputs/release-build.tar", args.release_build_bundle),
                   ("inputs/build-release.sh", fixture / "build-release.sh"),
                   ("inputs/release-server.py", fixture / "release-server.py")]
        if args.release_dns_probe:
            marker=output/"dns-probe"
            marker.write_text("offline-runtime-dns-only\n")
            inputs.append(("inputs/release-dns-probe",marker))
    if args.native_build_bundle:
        inputs += [("inputs/native-build.tar",args.native_build_bundle),
                   ("inputs/native/build.sh",repository/'modules/samba_fs/samba_fs/native/build.sh'),
                   ("inputs/native/vfs_anas_home.c",repository/'modules/samba_fs/samba_fs/native/vfs_anas_home.c'),
                   ("inputs/build-native.sh",fixture/'build-native.sh')]
    if args.native_module:
        inputs.append(("inputs/bin/anas_home.so",args.native_module))
    if args.gopeed_binary is not None:
        inputs.append(("inputs/bin/gopeed", binary_dir / "gopeed"))
    if args.samba_identity:
        inputs.extend(("inputs/samba-identity/" + target, repository / source) for target, source in [
            ("run.sh", "test-env/fixtures/file-access-install/samba-identity-guest.sh"),
            ("people.py", "test-env/fixtures/file-access-install/samba-identity-people.py"),
            ("client.py", "test-env/fixtures/file-access-install/samba-identity-client.py"),
            ("dns-readback-test.py", "test-env/fixtures/file-access-install/dns_readback_test.py"),
            ("native-transport-probe.py", "test-env/fixtures/file-access-install/native_transport_probe.py"),
            ("install-identity-schema.sh", "modules/samba_dc/samba_dc/root/usr/local/bin/install-identity-schema.sh"),
            ("smb.conf.envsubst", "modules/samba_fs/samba_fs/root/etc/samba/smb.conf.envsubst"),
            ("nsswitch.conf", "modules/samba_fs/samba_fs/root/etc/nsswitch.conf"),
            ("with-contenv", "modules/samba_fs/samba_fs/root/usr/bin/with-contenv"),
        ])
    with initramfs.open("xb") as file:
        with verified["initramfs-virt"].open("rb") as original:
            shutil.copyfileobj(original, file)
        with gzip.GzipFile(fileobj=file, mode="wb", compresslevel=1, mtime=0) as compressed:
            inode = 50000
            for name in ["assets", "inputs", "inputs/bin", "inputs/samba-identity", "inputs/native"]:
                inode += 1
                archive_entry(compressed, name, inode=inode)
            inode += 1
            archive_entry(compressed, "init", body=(fixture / "guest-init.sh").read_bytes(), mode=stat.S_IFREG | 0o755, inode=inode)
            for name in ["samba-dc-rootfs.tgz", "docker-28.5.1.tgz", "docker-compose", "modloop-virt"]:
                inode += 1
                archive_entry(compressed, "assets/" + name, source=verified[name], inode=inode)
            for name, source in inputs:
                inode += 1
                archive_entry(compressed, name, source=source, inode=inode)
            archive_entry(compressed, "TRAILER!!!", mode=0, inode=inode + 1)
    disk_bytes = (12 if args.release_build_bundle else 5) << 30
    with disk.open("xb") as file:
        file.truncate(disk_bytes)
    evidence = {"assets": expected, "binaries": {name: sha(binary_dir / name) for name, _ in jobs},
                "initramfs": sha(initramfs), "no_nic": True, "no_host_shares": True, "disk_bytes": disk_bytes,
                "samba_identity_fixture": args.samba_identity,
                "source_inputs": {name: sha(source) for name, source in inputs if not name.startswith("inputs/bin/")}}
    if args.gopeed_binary is not None:
        evidence["upstream_engine_sha256"] = sha(binary_dir / "gopeed")
        evidence["upstream_ui_acceptance"] = False
    if args.gopeed_admission:
        evidence["admission_scope"] = "Core, shared job queue, real activated hostd, kernel limits and API engine; synthetic person, test PID1 activation, no UI/OIDC/systemd sandbox acceptance"
    if args.native_module:
        evidence["native_module_sha256"] = sha(args.native_module)
    command = [str(verified["vfkit"]), "--cpus", "2", "--memory", "4096" if args.release_build_bundle else "2560", "--bootloader",
               "linux,kernel=" + str(verified["Image"]) + ",initrd=" + str(initramfs) + ",cmdline=console=hvc0 rdinit=/init panic=0 anas_fileaccess_fixture=1",
               "--device", "virtio-serial,logFilePath=" + str(console), "--device", "virtio-rng",
               "--device", "virtio-blk,path=" + str(disk)]
    started = time.monotonic()
    exit_code = 124
    try:
        with (output / "vfkit.log").open("w") as log:
            try:
                process = subprocess.run(command, stdout=log, stderr=subprocess.STDOUT, timeout=1800 if args.release_build_bundle else 420)
                exit_code = process.returncode
            except subprocess.TimeoutExpired:
                evidence["timed_out"] = True
    finally:
        evidence["vm_exit"] = exit_code
        evidence["elapsed_seconds"] = round(time.monotonic() - started, 3)
        text = console.read_text(errors="replace") if console.exists() else ""
        evidence["console_sha256"] = hashlib.sha256(text.encode()).hexdigest()
        if args.release_build_bundle and not args.release_dns_probe:
            evidence["release_images"], evidence["release_metadata_valid"] = release_metadata(text)
            evidence["amd64_execution"] = "QEMU user emulation on the isolated ARM64 Linux VM; not physical AMD64 acceptance"
        if args.release_dns_probe:
            evidence["scope"]="AMD64 runtime-stage DNS diagnostic only; no release/native acceptance"
        # These two paths were exclusively created by this invocation. Keep
        # logs, hashes and test binaries; discard only its large scratch files.
        disk.unlink()
        initramfs.unlink()
        # Exact case names distinguish a passing subtest from its failing
        # parent. VM poweroff success is not acceptance success.
        def test_passed(name):
            return any(line.strip().startswith("--- PASS: " + name + " (") for line in text.splitlines())
        checks = {"preparation": test_passed("TestDockerInstalledPreparationAndActualIdentity"),
                  "core_compose": test_passed("TestFileAccessInstalledCoreComposeLifecycle")}
        if args.release_build_bundle and not args.release_dns_probe:
            checks["release_build_arm64"] = "ANAS_RELEASE_IMAGE_VERIFIED=arm64" in text
            checks["release_build_amd64"] = "ANAS_RELEASE_IMAGE_VERIFIED=amd64" in text
            checks["release_image_metadata"] = evidence["release_metadata_valid"]
        if args.gopeed_binary is not None:
            checks["gopeed_fixed_identity"] = test_passed("TestDockerInstalledPinnedGopeedHTTPAndRestart")
        if args.gopeed_admission:
            checks["gopeed_core_hostd_admission"] = test_passed("TestGopeedInstalledCoreHostdAdmission")
        if args.samba_identity and not args.release_build_bundle:
            checks["samba_identity"] = test_passed("TestSambaInstalledIdentityAndSharedHomeEnsure")
        if args.samba_identity and args.release_build_bundle and not args.release_dns_probe:
            checks["release_runtime_arm64"] = test_passed("TestSambaInstalledReleaseImages/arm64")
            checks["release_runtime_amd64"] = test_passed("TestSambaInstalledReleaseImages/amd64")
        if args.release_dns_probe:
            checks["dns_probe_amd64"] = test_passed("TestSambaInstalledDNSRegistration/amd64")
        if args.samba_identity and args.gopeed_binary is not None and not args.release_build_bundle:
            checks["gopeed_real_alice"] = test_passed("TestSambaInstalledIdentityAndSharedHomeEnsure/real-gopeed-alice")
            checks["gopeed_real_apostrophe"] = test_passed("TestSambaInstalledIdentityAndSharedHomeEnsure/real-gopeed-o'brien")
        passed = exit_code == 0 and "ANAS_INSTALL_BOOTSTRAP_EXIT=0" in text and all(checks.values())
        evidence["checks"] = checks
        evidence["passed"] = passed
        (output / "evidence.json").write_text(json.dumps(evidence, indent=2) + "\n")
    print(json.dumps({"passed": passed, "evidence": str(output), "vm_exit": exit_code}))
    if not passed:
        print(text[-16000:])
    return 0 if passed else 1


if __name__ == "__main__":
    raise SystemExit(main())
