from pathlib import Path
import json,hashlib,os,subprocess
os.umask(0o077)
assert os.geteuid()==0 and Path('/var/lib/cloud/data/instance-id').read_text().strip()==C['vm_id']
b=Path(C['inputs']);p=b/'cleanup-formal-btrfs.py'
assert hashlib.sha256(p.read_bytes()).hexdigest()==C['cleanup_sha256'] and hashlib.sha256((b/'formal-core.py').read_bytes()).hexdigest()==C['formal_controller_sha256']
r=subprocess.run(['python3',str(p)],capture_output=True);j=json.loads(r.stdout);print(json.dumps({'cleanup':j,'exit_code':r.returncode,'source_sha256':C['cleanup_sha256']}));assert r.returncode==0 and j['success']
