"""Original R4 normal stop, with identity parameters supplied by the frozen controller."""
from pathlib import Path
import json,hashlib,os,subprocess,datetime as dt
os.umask(0o077)
assert os.geteuid()==0 and Path('/var/lib/cloud/data/instance-id').read_text().strip()==C['vm_id']
p=Path(C['inputs'])/'formal-core.py';assert hashlib.sha256(p.read_bytes()).hexdigest()==C['formal_controller_sha256']
assert hashlib.sha256((Path(C['inputs'])/'bin/anas').read_bytes()).hexdigest()==C['core_sha256']
prior=json.loads((Path(C['inputs'])/'normal-t122-pre-stop-r1/result.json').read_bytes())
assert prior['passed'] is True and prior['vm_id']==C['vm_id'] and prior['exact_owned_host_processes_remaining']==[]
for proc in Path('/proc').iterdir():
 if not proc.name.isdigit():continue
 try:assert (proc/'comm').read_text().strip() not in ['anas','anasd'],'unresolved prior Core or daemon'
 except (FileNotFoundError,ProcessLookupError,PermissionError):pass
proof=Path(C['inputs'])/'normal-final-core-stop-r1';proof.mkdir(mode=0o700)
(proof/'intent.json').write_text(json.dumps({'started_utc':dt.datetime.now(dt.timezone.utc).isoformat(),'Core_sha256':C['core_sha256'],'stop_once':True})+'\n')
r=subprocess.run(['python3',str(p),'llng','stop'],capture_output=True)
(proof/'stdout').write_bytes(r.stdout);(proof/'stderr').write_bytes(r.stderr)
j=json.loads(r.stdout);result={'normal_Core_stop':j,'exit_code':r.returncode,'formal_source_sha256':C['formal_controller_sha256'],'Core_sha256':C['core_sha256'],'original_stop_timeout_seconds':240,'proof':str(proof)}
(proof/'result.json').write_text(json.dumps(result,indent=2)+'\n')
print(json.dumps(result))
assert r.returncode==0 and j['ok'] and j['phase']=='stop'
