from pathlib import Path
import os,sys,tarfile,stat,json
assert os.getuid()==1000
root=Path(C['physical_scope']);assert root.resolve()==root and root.stat().st_uid==1000
assert type(C['tunnel_started']) is bool
if C['tunnel_started']:
 # A normally stopped browser tunnel retains its evidence directory.
 tunnel_dir=root/'browser-forwarding-r1'
 assert tunnel_dir.resolve()==tunnel_dir and not tunnel_dir.is_symlink() and tunnel_dir.stat().st_uid==1000
 for tunnel_file in [tunnel_dir/'owner.json',tunnel_dir/'stopped.json']:
  assert tunnel_file.resolve()==tunnel_file and not tunnel_file.is_symlink() and tunnel_file.is_file() and tunnel_file.stat().st_uid==1000 and tunnel_file.stat().st_nlink==1
 tunnel_owner=json.loads((tunnel_dir/'owner.json').read_bytes());tunnel_stopped=json.loads((tunnel_dir/'stopped.json').read_bytes())
 assert tunnel_owner==C['browser_inner'] and tunnel_owner['scope']==str(tunnel_dir) and tunnel_owner['guest_instance']==C['vm_id'] and tunnel_owner['hard_scope_deadline_utc']==C['hard_deadline_utc']
 assert tunnel_stopped['status'] in ['terminated_owned_group_and_exit_verified','already_exited']
 assert tunnel_stopped=={'ok':True,'status':tunnel_stopped['status'],'ports':tunnel_owner['ports'],'scope':str(tunnel_dir)}
 try:tunnel_birth_gone=(Path('/proc')/str(tunnel_owner['pid'])/'stat').read_text().rsplit(')',1)[1].split()[19]!=tunnel_owner['process_start_ticks']
 except FileNotFoundError:tunnel_birth_gone=True
 assert tunnel_birth_gone
 tunnel_matches=[];tunnel_argv=[v.encode() for v in tunnel_owner['argv']]
 assert tunnel_owner['pid']==tunnel_owner['process_group'] and tunnel_owner['argv'][0]=='timeout'
 for tunnel_proc in Path('/proc').iterdir():
  if not tunnel_proc.name.isdigit():continue
  try:
   tunnel_args=[v for v in (tunnel_proc/'cmdline').read_bytes().split(bytes([0])) if v]
   tunnel_group=int((tunnel_proc/'stat').read_text().rsplit(')',1)[1].split()[2])
   if tunnel_args==tunnel_argv or tunnel_args==tunnel_argv[2:] or any(str(tunnel_dir).encode() in v for v in tunnel_args) or tunnel_group==tunnel_owner['process_group']:tunnel_matches.append(int(tunnel_proc.name))
  except (FileNotFoundError,ProcessLookupError,PermissionError):pass
 assert not tunnel_matches,'exact stopped tunnel identity/group/argv still present'
else:
 assert C['case_started'] is False and C['browser_inner'] is None
 assert not os.path.lexists(root/'browser-forwarding-r1')
 matches_unstarted=[]
 for candidate_proc in Path('/proc').iterdir():
  if not candidate_proc.name.isdigit():continue
  try:
   candidate_args=(candidate_proc/'cmdline').read_bytes().split(bytes([0]))
   if any(str(root/'browser-forwarding-r1').encode() in v for v in candidate_args) or (b'-N' in candidate_args and os.fsencode(root/'vm/guest-key') in candidate_args):matches_unstarted.append(int(candidate_proc.name))
  except (FileNotFoundError,ProcessLookupError,PermissionError):pass
 assert not matches_unstarted,'never-started tunnel later appeared'

paths=[root/'reports',root/'owner.stdout',root/'owner.stderr',root/'launch-identity.json',root/'preparation.json',root/'pre-lease-session-r2',root/'pre-lease-host-admission-r2']+([root/'browser-forwarding-r1'] if C['tunnel_started'] else [])
with tarfile.open(fileobj=sys.stdout.buffer,mode='w|gz') as archive:
 for top in paths:
  assert top.resolve()==top and top.exists()
  for p in [top,*sorted(top.rglob('*'))] if top.is_dir() else [top]:
   assert p.resolve()==p and not p.is_symlink();s=p.lstat();assert stat.S_ISDIR(s.st_mode) or stat.S_ISREG(s.st_mode)
   archive.add(p,arcname=p.relative_to(root).as_posix(),recursive=False)
