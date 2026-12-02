# TEST_CASES: FILEACCESS-T-022, FILEACCESS-T-023, FILEACCESS-T-024, FILEACCESS-T-025
from pathlib import Path
import os,ctypes
assert "anas_fileaccess_fixture=1" in Path("/proc/cmdline").read_text()
assert Path("/run/anas-fileaccess-install/marker").read_text().strip()=="ANAS_DISPOSABLE_FILEACCESS_INSTALL_V1"
os.sync()
ctypes.CDLL(None).reboot(0x4321fedc)
