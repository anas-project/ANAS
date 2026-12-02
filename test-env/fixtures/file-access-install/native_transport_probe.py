"""Diagnostic only: exercise libc's descriptor exec in the actual member.

This never grants access or substitutes a different helper. A successful probe
is not acceptance of the Samba module. The test does not run outside the
explicit disposable domain fixture.
"""
# TEST_CASES: FILEACCESS-T-028, FILEACCESS-T-029
import ctypes
import json
import os
import pathlib
import platform

if (os.environ.get("ANAS_SAMBA_IDENTITY_FIXTURE") != "offline-disposable-v1" or
        pathlib.Path("/run/fixture-marker").read_text().strip() != "ANAS_DISPOSABLE_FILEACCESS_INSTALL_V1" or
        os.geteuid() != 0 or platform.machine() not in {"x86_64", "aarch64"}):
    raise SystemExit("not the private diagnostic fixture")

for executable, arguments, label in [
        ("/usr/bin/true", [b"true"], "system-elf"),
        ("/usr/local/bin/anas-samba-file-access", [b"anas-samba-file-access", b"inspect-identity"], "go-helper")]:
    # Some distribution tools are symlinks. Resolve this fixed diagnostic
    # tool first; the production helper still forbids a symlink executable.
    path = str(pathlib.Path(executable).resolve(strict=True))
    child = os.fork()
    if child == 0:
        library = ctypes.CDLL(None, use_errno=True)
        fd = os.open(path, os.O_RDONLY | os.O_NOFOLLOW | os.O_CLOEXEC)
        null = os.open("/dev/null", os.O_RDWR)
        os.dup2(null, 0)
        os.dup2(null, 2)
        status = library.syscall(436, ctypes.c_uint(3), ctypes.c_uint(0xffffffff), ctypes.c_uint(4))
        if status != 0:
            print(json.dumps({"probe": "close_range", "target": label, "errno": ctypes.get_errno()}), flush=True)
            os._exit(124)
        argv = (ctypes.c_char_p * (len(arguments) + 1))(*arguments, None)
        env = (ctypes.c_char_p * 1)(None)
        library.fexecve(fd, argv, env)
        print(json.dumps({"probe": "fexecve", "target": label, "errno": ctypes.get_errno()}), flush=True)
        os._exit(126)
    _, status = os.waitpid(child, 0)
    print(json.dumps({"probe": "pinned-elf-exec", "target": label, "exit": os.waitstatus_to_exitcode(status),
                      "architecture": platform.machine()}), flush=True)
