"""Export the actual stop receipt and controller before the Btrfs unmount."""
from pathlib import Path
import json,os,stat,sys,tarfile
assert os.geteuid()==0 and Path('/var/lib/cloud/data/instance-id').read_text().strip()==C['vm_id']
inputs=Path(C['inputs']);scope=Path(C['scope']);proof=inputs/'normal-final-core-stop-r1'
result=json.loads((proof/'result.json').read_bytes());actual=result['normal_Core_stop']
assert result['exit_code']==0 and actual['ok'] is True and actual['phase']=='stop' and actual['provider']=='llng'
evidence=Path(actual['evidence']);assert evidence.parent==scope/'formal-r1/llng/evidence' and evidence.name.endswith('-stop') and evidence.resolve()==evidence
controller=scope/'formal-r1/llng/controller-state.json';assert json.loads(controller.read_bytes())['explicitly_stopped'] is True
roots=[proof,evidence,controller]
with tarfile.open(fileobj=sys.stdout.buffer,mode='w|gz') as archive:
 for top in roots:
  assert top.resolve()==top and top.exists()
  for p in [top,*sorted(top.rglob('*'))] if top.is_dir() else [top]:
   assert p.resolve()==p and not p.is_symlink();s=p.lstat();assert stat.S_ISREG(s.st_mode) or stat.S_ISDIR(s.st_mode)
   archive.add(p,arcname=p.relative_to('/').as_posix(),recursive=False)
