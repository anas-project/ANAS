from pathlib import Path
import os,json,hashlib,time
root=Path(C['physical_scope']);assert os.getuid()==1000 and root.resolve()==root and root.stat().st_uid==1000
assert hashlib.sha256((root/'owner_control.py').read_bytes()).hexdigest()==C['owner_control_sha256']
s=json.loads((root/'reports/owner-status.json').read_bytes())
assert s['phase']=='ready' and s['lab']['identity']==C['vm_id'] and s['lab']['root']==str(root) and s['lab']['owner_pid']==C['owner_pid'] and s['hold_until_unix']==C['hard_deadline_unix']
assert (Path('/proc')/str(C['owner_pid'])/'stat').read_text().rsplit(')',1)[1].split()[19]==C['owner_ticks']
assert not (root/'release').exists()
assert type(C['tunnel_started']) is bool
if C['tunnel_started']:
 p=root/'browser-forwarding-r1/owner.json';assert p.resolve()==p and not p.is_symlink()
 t=json.loads(p.read_bytes());assert t==C['browser_inner'] and t['guest_instance']==C['vm_id'] and t['scope']==str(root/'browser-forwarding-r1') and t['hard_scope_deadline_utc']==C['hard_deadline_utc']
 proc=Path('/proc')/str(t['pid']);assert (proc/'stat').read_text().rsplit(')',1)[1].split()[19]==t['process_start_ticks']
 assert (proc/'cmdline').read_bytes().rstrip(b'\0').split(b'\0')==[x.encode() for x in t['argv']]
else:
 assert C['case_started'] is False and C['browser_inner'] is None
 assert not os.path.lexists(root/'browser-forwarding-r1')
 matches=[]
 for proc in Path('/proc').iterdir():
  if not proc.name.isdigit():continue
  try:
   args=(proc/'cmdline').read_bytes().split(bytes([0]))
   if any(str(root/'browser-forwarding-r1').encode() in v for v in args) or (b'-N' in args and os.fsencode(root/'vm/guest-key') in args):matches.append(int(proc.name))
  except (FileNotFoundError,ProcessLookupError,PermissionError):pass
 assert not matches,'never-started tunnel has a matching process'
print(json.dumps({'owner_current':True,'deadline_unchanged':True,'exact_owned_browser_tunnel_current':C['tunnel_started'],'browser_tunnel_never_started_verified':not C['tunnel_started'],'observed_unix':time.time()}))
