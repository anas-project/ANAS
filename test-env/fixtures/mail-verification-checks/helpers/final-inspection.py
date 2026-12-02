from pathlib import Path
import os,json,time
assert os.getuid()==1000
root=Path(C['physical_scope']);assert root.resolve()==root and root.stat().st_uid==1000
result=json.loads((root/'reports/result.json').read_bytes());baseline=json.loads((root/'reports/baseline-comparison-after.json').read_bytes());qargs=json.loads((root/'reports/qemu-argv.json').read_bytes())
assert result['phase']=='stopped' and result['lab']['identity']==C['vm_id'] and result['cleanup']['cleanup_passed'] and result['cleanup']['qemu_exit']==0 and not result['cleanup']['forced_quit_requested']
assert baseline['full_baseline_equal'] and baseline['protected_unchanged']
session=root/'pre-lease-session-r2';identity=json.loads((session/'identity.json').read_bytes());ended=json.loads((session/'result.json').read_bytes())
assert identity['pid']==C['holder_pid'] and identity['start_ticks']==C['holder_ticks']
assert ended['session_pid']==identity['pid'] and ended['session_start_ticks']==identity['start_ticks'] and ended['reason']=='owner_stopped_after_original_full_baseline' and ended['failure'] is None and not ended['owner_inspection_required']
assert ended['same_session_at_exit'] is True and ended['owner_lease_extended'] is False and ended['host_service_changes'] is False and ended['signals_sent_to_other_processes'] is False
bound=ended['completed_owner_observation'];assert bound['baseline_completed_while_this_session_alive'] is True and bound['original_full_baseline_equal'] is True and bound['original_protected_unchanged'] is True and bound['baseline_checks_changed'] is False
before=root/'reports/baseline-before.json';fresh=root/'pre-lease-host-admission-r2/reports/baseline-before.json';assert before.read_bytes()==fresh.read_bytes()
assert ended['owner_hard_deadline_unix']==C['hard_deadline_unix']
owner=Path('/proc')/str(C['owner_pid'])
try:owner_gone=(owner/'stat').read_text().rsplit(')',1)[1].split()[19]!=C['owner_ticks']
except FileNotFoundError:owner_gone=True
matches=[];qemu_matches=[]
for p in Path('/proc').iterdir():
 if not p.name.isdigit():continue
 try:
  args=(p/'cmdline').read_bytes().split(bytes([0]));args=[a for a in args if a]
  if any(C['physical_scope'].encode() in a or C['vm_id'].encode() in a for a in args):matches.append({'pid':int(p.name),'comm':(p/'comm').read_text().strip()})
  if args==[a.encode() for a in qargs]:qemu_matches.append(int(p.name))
 except (FileNotFoundError,ProcessLookupError,PermissionError):pass
assert owner_gone and not matches and not qemu_matches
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

print(json.dumps({'result':result,'baseline':baseline,'observed_unix':time.time(),'owner_identity_gone':owner_gone,'exact_scope_process_matches':matches,'exact_QEMU_argv_matches':qemu_matches,'bounded_admission_session':ended,'new_owner_initial_snapshot_matches_same_session_fresh_snapshot':True,'browser_forwarding_evidence_retained':C['tunnel_started'],'browser_tunnel_never_started_verified':not C['tunnel_started'],'exact_tunnel_birth_argv_and_group_gone':True}))
