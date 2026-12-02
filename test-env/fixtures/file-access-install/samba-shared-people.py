"""Additional roles only in the marked, fresh shared-file fixture domain."""
# TEST_CASES: FILEACCESS-T-032
import os
import runpy
import subprocess

if os.environ.get("ANAS_SAMBA_IDENTITY_FIXTURE") != "offline-disposable-v1":
    raise SystemExit("not the disposable directory")
runpy.run_path("/fixture-input/base-people.py", run_name="__main__")
subprocess.run(["samba-tool", "group", "add", "File Admins"], check=True)
subprocess.run(["samba-tool", "group", "addmembers", "File Admins", "jane doe"], check=True)
subprocess.run(["samba-tool", "group", "addmembers", "File Writers", "o_brien"], check=True)
