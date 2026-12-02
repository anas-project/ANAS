# TEST_CASES: MAILMOD-T-080
"""One native-history owner, one restricted transport; unbound source cannot run.

No VM creation, provider action, browser or generic command interface lives here.
Normal bootstrap/prelease and final39 artifacts are separate reviewed inputs.
"""
import sys
sys.dont_write_bytecode = True
from pathlib import Path, PurePosixPath
import argparse
import ast
import datetime
import hashlib
import json
import math
import os
import re
import shlex
import stat
import subprocess
import tarfile
import time
import owner_orchestration as g

FINAL_INPUTS_FROZEN = False
EXPECTED_FINAL_INPUTS_SHA256 = 'UNBOUND_ROOT_REVIEWED_FINAL39_INPUTS'
EXPECTED_SCOPE_ID = 'UNBOUND_NATIVE_SCOPE_ID'
PURPOSE = g.PURPOSE
SSH = ['ssh', '-o', 'BatchMode=yes', '-o', 'StrictHostKeyChecking=yes',
       '-o', 'ConnectTimeout=8', '-o', 'ServerAliveInterval=10',
       '-o', 'ServerAliveCountMax=3', 'nan@nans.lan']
HOLDER_SHA = 'ba0931f9fa78cef119678c7c484012dfbff02599f71d82862f3eabd09fc3a16e'
OWNER_CONTROL_SHA = 'ce5647f5bd1a0fd9a928960e8f81d477449f53b0c9255b362ed4e642dfb4c547'
CLOSE_SECONDS, POST_SECONDS = 1945, 450
MAX_ARCHIVE, MAX_METADATA = 8 << 30, 32 << 20
BOOTSTRAP = "import hashlib,json,os,pathlib,re,select,stat,struct,sys,time\nos.umask(0o077)\ndef need(v):\n if not v:raise RuntimeError('native-fixed-stage-refused')\ndef pairs(rows):\n d={}\n for k,v in rows:need(k not in d);d[k]=v\n return d\ndef encode(v):return (json.dumps(v,ensure_ascii=False,indent=2,allow_nan=False)+'\\n').encode()\ndef decode(b):return json.loads(b,object_pairs_hook=pairs,parse_constant=lambda x:(_ for _ in ()).throw(RuntimeError('nonfinite')))\nend=time.monotonic()+120\nos.set_blocking(0,False);os.set_blocking(1,False)\ndef rd(n):\n out=[]\n while n:\n  left=end-time.monotonic();need(left>0 and select.select([0],[],[],left)[0])\n  try:b=os.read(0,min(n,1<<20))\n  except BlockingIOError:continue\n  need(b);out.append(b);n-=len(b)\n return b''.join(out)\ndef wr(b):\n while b:\n  left=end-time.monotonic();need(left>0 and select.select([],[1],[],left)[1])\n  try:n=os.write(1,b)\n  except BlockingIOError:continue\n  need(n>0);b=b[n:]\ndef receive():\n h=rd(9);k=h[:1];n=struct.unpack('>Q',h[1:])[0]\n need(k in [b'J',b'B'] and 0<n<=1<<20);b=rd(n);return k,decode(b) if k==b'J' else b\ndef send(v):\n b=encode(v);need(len(b)<=1<<20);wr(b'J'+struct.pack('>Q',len(b))+b)\ndef directory(p,make=False):\n need(p.is_absolute() and p.resolve()==p and all(not q.is_symlink() for q in [p,*p.parents]))\n if make:p.mkdir(mode=0o700)\n s=p.lstat();need(stat.S_ISDIR(s.st_mode) and s.st_uid==0 and stat.S_IMODE(s.st_mode)==0o700)\ndef parents(p,root):\n if p==root:return\n need(p.is_relative_to(root))\n if not p.exists():parents(p.parent,root);p.mkdir(mode=0o700)\n directory(p)\ndef put(p,b):\n fd=os.open(p,os.O_WRONLY|os.O_CREAT|os.O_EXCL|os.O_NOFOLLOW,0o600)\n with os.fdopen(fd,'wb') as f:f.write(b);f.flush();os.fsync(f.fileno())\n d=os.open(p.parent,os.O_RDONLY|os.O_DIRECTORY|os.O_NOFOLLOW)\n try:os.fsync(d)\n finally:os.close(d)\nneed(os.geteuid()==0 and pathlib.Path('/sys/firmware/qemu_fw_cfg').is_dir())\nk,h=receive();need(k==b'J' and set(h)=={'type','purpose','run_id','scope_id','hard_deadline_unix','control_sha256','files'})\nneed(h['type']=='stage' and h['purpose']=='genuine37-routes-to39-local-native-direct' and re.fullmatch('[a-f0-9]{12}',h['scope_id']) and re.fullmatch('[a-f0-9]{32}',h['run_id']))\nneed(pathlib.Path('/var/lib/cloud/data/instance-id').read_text().strip()=='anas-mail-lab-'+h['scope_id'])\nneed(type(h['hard_deadline_unix']) in [int,float] and 0<h['hard_deadline_unix']-time.time()<=14400)\nscope=pathlib.Path('/var/lib/anas-mail-go-test-'+h['scope_id']);directory(scope)\nroot=scope/'native-owner-staged-r1';need(not root.exists() and not (scope/'native-history/r1').exists() and not (scope/'native-owner-orchestration/r1').exists());directory(root,True)\nneed(type(h['files']) is list and 19<=len(h['files'])<=41)\nnames=set();size=0;runtime=set()\nfor r in h['files']:\n need(set(r)=={'path','sha256','bytes','mode'} and re.fullmatch('[a-f0-9]{64}',r['sha256']) and type(r['bytes']) is int and 0<=r['bytes']<=256<<20 and r['mode'] in [0o600,0o700])\n p=pathlib.Path(r['path']);need(p.is_absolute() and '..' not in p.parts and p.is_relative_to(root) and str(p) not in names)\n rel=p.relative_to(root)\n need(rel.parts[0] in ['runtime','artifacts'] or rel.as_posix()=='orchestration-control.json')\n if rel.parts[0]=='runtime':need(len(rel.parts)==2 and r['mode']==0o600);runtime.add(rel.name)\n names.add(str(p));size+=r['bytes'];need(size<=1<<30);parents(p.parent,root)\n fd=os.open(p,os.O_WRONLY|os.O_CREAT|os.O_EXCL|os.O_NOFOLLOW,r['mode']);got=0;digest=hashlib.sha256()\n with os.fdopen(fd,'wb') as f:\n  os.fchmod(f.fileno(),r['mode'])\n  while got<r['bytes']:\n   k,b=receive();need(k==b'B' and len(b)<=r['bytes']-got);f.write(b);digest.update(b);got+=len(b)\n  f.flush();os.fsync(f.fileno())\n need(got==r['bytes'] and digest.hexdigest()==r['sha256'] and time.monotonic()<end)\nneed(runtime=={'fixture_contract.py','foundation.py','teardown.py','native_run.py','owner_inputs.py','go_jobs.py','owner_orchestration.py','owner_host.py'})\ncontrol=root/'orchestration-control.json';need(control.is_file() and hashlib.sha256(control.read_bytes()).hexdigest()==h['control_sha256'])\nv=decode(control.read_bytes());need(v['run_id']==h['run_id'] and v['scope']['id']==h['scope_id'] and v['hard_deadline_unix']==h['hard_deadline_unix'])\nrows={r['path']:r for r in h['files']}\nfor n,r in v['runtime_sources'].items():\n need(r['path']==str(root/'runtime'/n) and rows[r['path']]==dict(r,mode=0o600))\nfor r in v['stage_files']:need(rows[r['source']['path']]==dict(r['source'],mode=r['mode']))\nneed(set(rows)=={str(root/'runtime'/n) for n in runtime}|{str(control)}|{r['source']['path'] for r in v['stage_files']})\nhandoff=time.monotonic_ns()\nsend({'type':'staged','run_id':h['run_id'],'scope_id':h['scope_id'],'control_sha256':h['control_sha256'],'files_sha256':hashlib.sha256(encode(h['files'])).hexdigest()})\nk,b=receive();need(k==b'J' and set(b)=={'type','run_id','host_stage_seconds'} and b['type']=='begin' and b['run_id']==h['run_id'] and type(b['host_stage_seconds']) in [int,float] and 0<=b['host_stage_seconds']<=120)\nput(root/'actual-stage.json',encode({'schema':'anas.mail-native-history-actual-stage/v1','purpose':h['purpose'],'run_id':h['run_id'],'control_sha256':h['control_sha256'],'host_stage_seconds':b['host_stage_seconds'],'guest_handoff_monotonic_ns':handoff,'clock_domain':pathlib.Path('/proc/sys/kernel/random/boot_id').read_text().strip()}))\nneed(time.monotonic()<end)\nos.execv(sys.executable,[sys.executable,'-u',str(root/'runtime/owner_orchestration.py'),'--control',str(control),'--control-sha256',h['control_sha256']])\n"
HELPER_PINS = {'btrfs-cleanup-export.py': 'db9bede0325e9f9c41d043787b53f8bbb1f8f063b98604bab5990834e39ec235', 'final-inspection.py': 'e0ad9ec6053796b79d63c0502f6d8699cb401107c553c5461aa3fde1f5eb82e6', 'normal-btrfs-cleanup.py': 'bbdf98d5d81d9224ad73a9f933c650381fa8e5ba5263a889fc78bb330deb0040', 'normal-core-stop.py': 'e389e19a3612155c90d747bbb1a2edd4e18d1f348c1607417070446037ace078', 'physical-pre-stop-guard.py': '913d1809a605813b225afda141ab8928f993c63916622de5fcda7c39c5a01ada', 'physical-reports-export.py': 'bd0a5393ce91bb967e79dae2eae54ae451f24ea6f28a0941bce926c6e04746f5', 'pre-stop-guest-evidence.py': '71820bd2c17ba5cb561cc16969df9e9c08c16cee8e3941c5131f3f1b1d1047b3', 'release-once.py': '978999cc6e1b1ea07d664896d2ba020d8b9f90d377e30e5bded6b79e6fb024e1', 'stop-controller-evidence.py': 'ff51645050cf7d5a98ac510d5e03d74d85dcf568e669019be3c353b2b4a3ab73'}
HELPERS = {'btrfs-cleanup-export.py': "from pathlib import Path\nimport os,sys,tarfile,stat\nassert os.geteuid()==0 and Path('/var/lib/cloud/data/instance-id').read_text().strip()==C['vm_id']\nroot=Path(C['inputs'])/'cleanup-btrfs-evidence';assert root.resolve()==root and root.is_dir()\nwith tarfile.open(fileobj=sys.stdout.buffer,mode='w|gz') as archive:\n for p in [root,*sorted(root.rglob('*'))]:\n  assert p.resolve()==p and not p.is_symlink();s=p.lstat();assert stat.S_ISDIR(s.st_mode) or stat.S_ISREG(s.st_mode)\n  archive.add(p,arcname=p.relative_to('/').as_posix(),recursive=False)\n", 'final-inspection.py': "from pathlib import Path\nimport os,json,time\nassert os.getuid()==1000\nroot=Path(C['physical_scope']);assert root.resolve()==root and root.stat().st_uid==1000\nresult=json.loads((root/'reports/result.json').read_bytes());baseline=json.loads((root/'reports/baseline-comparison-after.json').read_bytes());qargs=json.loads((root/'reports/qemu-argv.json').read_bytes())\nassert result['phase']=='stopped' and result['lab']['identity']==C['vm_id'] and result['cleanup']['cleanup_passed'] and result['cleanup']['qemu_exit']==0 and not result['cleanup']['forced_quit_requested']\nassert baseline['full_baseline_equal'] and baseline['protected_unchanged']\nsession=root/'pre-lease-session-r2';identity=json.loads((session/'identity.json').read_bytes());ended=json.loads((session/'result.json').read_bytes())\nassert identity['pid']==C['holder_pid'] and identity['start_ticks']==C['holder_ticks']\nassert ended['session_pid']==identity['pid'] and ended['session_start_ticks']==identity['start_ticks'] and ended['reason']=='owner_stopped_after_original_full_baseline' and ended['failure'] is None and not ended['owner_inspection_required']\nassert ended['same_session_at_exit'] is True and ended['owner_lease_extended'] is False and ended['host_service_changes'] is False and ended['signals_sent_to_other_processes'] is False\nbound=ended['completed_owner_observation'];assert bound['baseline_completed_while_this_session_alive'] is True and bound['original_full_baseline_equal'] is True and bound['original_protected_unchanged'] is True and bound['baseline_checks_changed'] is False\nbefore=root/'reports/baseline-before.json';fresh=root/'pre-lease-host-admission-r2/reports/baseline-before.json';assert before.read_bytes()==fresh.read_bytes()\nassert ended['owner_hard_deadline_unix']==C['hard_deadline_unix']\nowner=Path('/proc')/str(C['owner_pid'])\ntry:owner_gone=(owner/'stat').read_text().rsplit(')',1)[1].split()[19]!=C['owner_ticks']\nexcept FileNotFoundError:owner_gone=True\nmatches=[];qemu_matches=[]\nfor p in Path('/proc').iterdir():\n if not p.name.isdigit():continue\n try:\n  args=(p/'cmdline').read_bytes().split(bytes([0]));args=[a for a in args if a]\n  if any(C['physical_scope'].encode() in a or C['vm_id'].encode() in a for a in args):matches.append({'pid':int(p.name),'comm':(p/'comm').read_text().strip()})\n  if args==[a.encode() for a in qargs]:qemu_matches.append(int(p.name))\n except (FileNotFoundError,ProcessLookupError,PermissionError):pass\nassert owner_gone and not matches and not qemu_matches\nassert type(C['tunnel_started']) is bool\nif C['tunnel_started']:\n # A normally stopped browser tunnel retains its evidence directory.\n tunnel_dir=root/'browser-forwarding-r1'\n assert tunnel_dir.resolve()==tunnel_dir and not tunnel_dir.is_symlink() and tunnel_dir.stat().st_uid==1000\n for tunnel_file in [tunnel_dir/'owner.json',tunnel_dir/'stopped.json']:\n  assert tunnel_file.resolve()==tunnel_file and not tunnel_file.is_symlink() and tunnel_file.is_file() and tunnel_file.stat().st_uid==1000 and tunnel_file.stat().st_nlink==1\n tunnel_owner=json.loads((tunnel_dir/'owner.json').read_bytes());tunnel_stopped=json.loads((tunnel_dir/'stopped.json').read_bytes())\n assert tunnel_owner==C['browser_inner'] and tunnel_owner['scope']==str(tunnel_dir) and tunnel_owner['guest_instance']==C['vm_id'] and tunnel_owner['hard_scope_deadline_utc']==C['hard_deadline_utc']\n assert tunnel_stopped['status'] in ['terminated_owned_group_and_exit_verified','already_exited']\n assert tunnel_stopped=={'ok':True,'status':tunnel_stopped['status'],'ports':tunnel_owner['ports'],'scope':str(tunnel_dir)}\n try:tunnel_birth_gone=(Path('/proc')/str(tunnel_owner['pid'])/'stat').read_text().rsplit(')',1)[1].split()[19]!=tunnel_owner['process_start_ticks']\n except FileNotFoundError:tunnel_birth_gone=True\n assert tunnel_birth_gone\n tunnel_matches=[];tunnel_argv=[v.encode() for v in tunnel_owner['argv']]\n assert tunnel_owner['pid']==tunnel_owner['process_group'] and tunnel_owner['argv'][0]=='timeout'\n for tunnel_proc in Path('/proc').iterdir():\n  if not tunnel_proc.name.isdigit():continue\n  try:\n   tunnel_args=[v for v in (tunnel_proc/'cmdline').read_bytes().split(bytes([0])) if v]\n   tunnel_group=int((tunnel_proc/'stat').read_text().rsplit(')',1)[1].split()[2])\n   if tunnel_args==tunnel_argv or tunnel_args==tunnel_argv[2:] or any(str(tunnel_dir).encode() in v for v in tunnel_args) or tunnel_group==tunnel_owner['process_group']:tunnel_matches.append(int(tunnel_proc.name))\n  except (FileNotFoundError,ProcessLookupError,PermissionError):pass\n assert not tunnel_matches,'exact stopped tunnel identity/group/argv still present'\nelse:\n assert C['purpose']=='genuine37-routes-to39-local-native-direct' and C['case_started'] is True and C['fixture_stopped'] is True and C['native_owner_result']['fixture_stopped'] is True and C['native_owner_result']['run_id']==C['run_id'] and C['browser_inner'] is None\n assert not os.path.lexists(root/'browser-forwarding-r1')\n matches_unstarted=[]\n for candidate_proc in Path('/proc').iterdir():\n  if not candidate_proc.name.isdigit():continue\n  try:\n   candidate_args=(candidate_proc/'cmdline').read_bytes().split(bytes([0]))\n   if any(str(root/'browser-forwarding-r1').encode() in v for v in candidate_args) or (b'-N' in candidate_args and os.fsencode(root/'vm/guest-key') in candidate_args):matches_unstarted.append(int(candidate_proc.name))\n  except (FileNotFoundError,ProcessLookupError,PermissionError):pass\n assert not matches_unstarted,'never-started tunnel later appeared'\n\nprint(json.dumps({'result':result,'baseline':baseline,'observed_unix':time.time(),'owner_identity_gone':owner_gone,'exact_scope_process_matches':matches,'exact_QEMU_argv_matches':qemu_matches,'bounded_admission_session':ended,'new_owner_initial_snapshot_matches_same_session_fresh_snapshot':True,'browser_forwarding_evidence_retained':C['tunnel_started'],'browser_tunnel_never_started_verified':not C['tunnel_started'],'exact_tunnel_birth_argv_and_group_gone':True}))\n", 'normal-btrfs-cleanup.py': "from pathlib import Path\nimport json,hashlib,os,subprocess\nos.umask(0o077)\nassert os.geteuid()==0 and Path('/var/lib/cloud/data/instance-id').read_text().strip()==C['vm_id']\nb=Path(C['inputs']);p=b/'cleanup-formal-btrfs.py'\nassert hashlib.sha256(p.read_bytes()).hexdigest()==C['cleanup_sha256'] and hashlib.sha256((b/'formal-core.py').read_bytes()).hexdigest()==C['formal_controller_sha256']\nr=subprocess.run(['python3',str(p)],capture_output=True);j=json.loads(r.stdout);print(json.dumps({'cleanup':j,'exit_code':r.returncode,'source_sha256':C['cleanup_sha256']}));assert r.returncode==0 and j['success']\n", 'normal-core-stop.py': '"""Original R4 normal stop, with identity parameters supplied by the frozen controller."""\nfrom pathlib import Path\nimport json,hashlib,os,subprocess,datetime as dt\nos.umask(0o077)\nassert os.geteuid()==0 and Path(\'/var/lib/cloud/data/instance-id\').read_text().strip()==C[\'vm_id\']\np=Path(C[\'inputs\'])/\'formal-core.py\';assert hashlib.sha256(p.read_bytes()).hexdigest()==C[\'formal_controller_sha256\']\nassert hashlib.sha256((Path(C[\'inputs\'])/\'bin/anas\').read_bytes()).hexdigest()==C[\'core_sha256\']\nprior=json.loads((Path(C[\'inputs\'])/\'normal-native-history-pre-stop-r1/result.json\').read_bytes())\nassert prior[\'passed\'] is True and prior[\'vm_id\']==C[\'vm_id\'] and prior[\'exact_owned_host_processes_remaining\']==[]\nfor proc in Path(\'/proc\').iterdir():\n if not proc.name.isdigit():continue\n try:assert (proc/\'comm\').read_text().strip() not in [\'anas\',\'anasd\'],\'unresolved prior Core or daemon\'\n except (FileNotFoundError,ProcessLookupError,PermissionError):pass\nproof=Path(C[\'inputs\'])/\'normal-final-core-stop-r1\';proof.mkdir(mode=0o700)\n(proof/\'intent.json\').write_text(json.dumps({\'started_utc\':dt.datetime.now(dt.timezone.utc).isoformat(),\'Core_sha256\':C[\'core_sha256\'],\'stop_once\':True})+\'\\n\')\nr=subprocess.run([\'python3\',str(p),\'llng\',\'stop\'],capture_output=True)\n(proof/\'stdout\').write_bytes(r.stdout);(proof/\'stderr\').write_bytes(r.stderr)\nj=json.loads(r.stdout);result={\'normal_Core_stop\':j,\'exit_code\':r.returncode,\'formal_source_sha256\':C[\'formal_controller_sha256\'],\'Core_sha256\':C[\'core_sha256\'],\'original_stop_timeout_seconds\':240,\'proof\':str(proof)}\n(proof/\'result.json\').write_text(json.dumps(result,indent=2)+\'\\n\')\nprint(json.dumps(result))\nassert r.returncode==0 and j[\'ok\'] and j[\'phase\']==\'stop\'\n', 'physical-pre-stop-guard.py': "from pathlib import Path\nimport os,json,hashlib,time\nroot=Path(C['physical_scope']);assert os.getuid()==1000 and root.resolve()==root and root.stat().st_uid==1000\nassert hashlib.sha256((root/'owner_control.py').read_bytes()).hexdigest()==C['owner_control_sha256']\ns=json.loads((root/'reports/owner-status.json').read_bytes())\nassert s['phase']=='ready' and s['lab']['identity']==C['vm_id'] and s['lab']['root']==str(root) and s['lab']['owner_pid']==C['owner_pid'] and s['hold_until_unix']==C['hard_deadline_unix']\nassert (Path('/proc')/str(C['owner_pid'])/'stat').read_text().rsplit(')',1)[1].split()[19]==C['owner_ticks']\nassert not (root/'release').exists()\nassert type(C['tunnel_started']) is bool\nif C['tunnel_started']:\n p=root/'browser-forwarding-r1/owner.json';assert p.resolve()==p and not p.is_symlink()\n t=json.loads(p.read_bytes());assert t==C['browser_inner'] and t['guest_instance']==C['vm_id'] and t['scope']==str(root/'browser-forwarding-r1') and t['hard_scope_deadline_utc']==C['hard_deadline_utc']\n proc=Path('/proc')/str(t['pid']);assert (proc/'stat').read_text().rsplit(')',1)[1].split()[19]==t['process_start_ticks']\n assert (proc/'cmdline').read_bytes().rstrip(b'\\0').split(b'\\0')==[x.encode() for x in t['argv']]\nelse:\n assert C['purpose']=='genuine37-routes-to39-local-native-direct' and C['case_started'] is True and C['fixture_stopped'] is True and C['native_owner_result']['fixture_stopped'] is True and C['native_owner_result']['run_id']==C['run_id'] and C['browser_inner'] is None\n assert not os.path.lexists(root/'browser-forwarding-r1')\n matches=[]\n for proc in Path('/proc').iterdir():\n  if not proc.name.isdigit():continue\n  try:\n   args=(proc/'cmdline').read_bytes().split(bytes([0]))\n   if any(str(root/'browser-forwarding-r1').encode() in v for v in args) or (b'-N' in args and os.fsencode(root/'vm/guest-key') in args):matches.append(int(proc.name))\n  except (FileNotFoundError,ProcessLookupError,PermissionError):pass\n assert not matches,'never-started tunnel has a matching process'\nprint(json.dumps({'owner_current':True,'deadline_unchanged':True,'exact_owned_browser_tunnel_current':C['tunnel_started'],'browser_tunnel_never_started_verified':not C['tunnel_started'],'observed_unix':time.time()}))\n", 'physical-reports-export.py': "from pathlib import Path\nimport os,sys,tarfile,stat,json\nassert os.getuid()==1000\nroot=Path(C['physical_scope']);assert root.resolve()==root and root.stat().st_uid==1000\nassert type(C['tunnel_started']) is bool\nif C['tunnel_started']:\n # A normally stopped browser tunnel retains its evidence directory.\n tunnel_dir=root/'browser-forwarding-r1'\n assert tunnel_dir.resolve()==tunnel_dir and not tunnel_dir.is_symlink() and tunnel_dir.stat().st_uid==1000\n for tunnel_file in [tunnel_dir/'owner.json',tunnel_dir/'stopped.json']:\n  assert tunnel_file.resolve()==tunnel_file and not tunnel_file.is_symlink() and tunnel_file.is_file() and tunnel_file.stat().st_uid==1000 and tunnel_file.stat().st_nlink==1\n tunnel_owner=json.loads((tunnel_dir/'owner.json').read_bytes());tunnel_stopped=json.loads((tunnel_dir/'stopped.json').read_bytes())\n assert tunnel_owner==C['browser_inner'] and tunnel_owner['scope']==str(tunnel_dir) and tunnel_owner['guest_instance']==C['vm_id'] and tunnel_owner['hard_scope_deadline_utc']==C['hard_deadline_utc']\n assert tunnel_stopped['status'] in ['terminated_owned_group_and_exit_verified','already_exited']\n assert tunnel_stopped=={'ok':True,'status':tunnel_stopped['status'],'ports':tunnel_owner['ports'],'scope':str(tunnel_dir)}\n try:tunnel_birth_gone=(Path('/proc')/str(tunnel_owner['pid'])/'stat').read_text().rsplit(')',1)[1].split()[19]!=tunnel_owner['process_start_ticks']\n except FileNotFoundError:tunnel_birth_gone=True\n assert tunnel_birth_gone\n tunnel_matches=[];tunnel_argv=[v.encode() for v in tunnel_owner['argv']]\n assert tunnel_owner['pid']==tunnel_owner['process_group'] and tunnel_owner['argv'][0]=='timeout'\n for tunnel_proc in Path('/proc').iterdir():\n  if not tunnel_proc.name.isdigit():continue\n  try:\n   tunnel_args=[v for v in (tunnel_proc/'cmdline').read_bytes().split(bytes([0])) if v]\n   tunnel_group=int((tunnel_proc/'stat').read_text().rsplit(')',1)[1].split()[2])\n   if tunnel_args==tunnel_argv or tunnel_args==tunnel_argv[2:] or any(str(tunnel_dir).encode() in v for v in tunnel_args) or tunnel_group==tunnel_owner['process_group']:tunnel_matches.append(int(tunnel_proc.name))\n  except (FileNotFoundError,ProcessLookupError,PermissionError):pass\n assert not tunnel_matches,'exact stopped tunnel identity/group/argv still present'\nelse:\n assert C['purpose']=='genuine37-routes-to39-local-native-direct' and C['case_started'] is True and C['fixture_stopped'] is True and C['native_owner_result']['fixture_stopped'] is True and C['native_owner_result']['run_id']==C['run_id'] and C['browser_inner'] is None\n assert not os.path.lexists(root/'browser-forwarding-r1')\n matches_unstarted=[]\n for candidate_proc in Path('/proc').iterdir():\n  if not candidate_proc.name.isdigit():continue\n  try:\n   candidate_args=(candidate_proc/'cmdline').read_bytes().split(bytes([0]))\n   if any(str(root/'browser-forwarding-r1').encode() in v for v in candidate_args) or (b'-N' in candidate_args and os.fsencode(root/'vm/guest-key') in candidate_args):matches_unstarted.append(int(candidate_proc.name))\n  except (FileNotFoundError,ProcessLookupError,PermissionError):pass\n assert not matches_unstarted,'never-started tunnel later appeared'\n\npaths=[root/'reports',root/'owner.stdout',root/'owner.stderr',root/'launch-identity.json',root/'preparation.json',root/'pre-lease-session-r2',root/'pre-lease-host-admission-r2']+([root/'browser-forwarding-r1'] if C['tunnel_started'] else [])\nwith tarfile.open(fileobj=sys.stdout.buffer,mode='w|gz') as archive:\n for top in paths:\n  assert top.resolve()==top and top.exists()\n  for p in [top,*sorted(top.rglob('*'))] if top.is_dir() else [top]:\n   assert p.resolve()==p and not p.is_symlink();s=p.lstat();assert stat.S_ISDIR(s.st_mode) or stat.S_ISREG(s.st_mode)\n   archive.add(p,arcname=p.relative_to(root).as_posix(),recursive=False)\n", 'pre-stop-guest-evidence.py': '"""Exact native STOPPED evidence; no Docker/PG/API/native action or new observation."""\nfrom pathlib import Path\nimport hashlib,importlib.util,json,os,re,stat,sys,tarfile\nos.umask(0o077)\nassert os.geteuid()==0 and Path(\'/sys/firmware/qemu_fw_cfg\').is_dir()\nassert Path(\'/var/lib/cloud/data/instance-id\').read_text().strip()==C[\'vm_id\']\nassert C[\'purpose\']==\'genuine37-routes-to39-local-native-direct\' and C[\'case_started\'] is True and C[\'fixture_stopped\'] is True\nscope=Path(C[\'scope\']);inputs=Path(C[\'inputs\']);sid=C[\'vm_id\'].removeprefix(\'anas-mail-lab-\')\nassert re.fullmatch(\'[a-f0-9]{12}\',sid) and scope==Path(\'/var/lib/anas-mail-go-test-\'+sid) and inputs==Path(\'/opt/anas-mail-formal-\'+sid)\nstaged=scope/\'native-owner-staged-r1\';work=scope/\'native-owner-orchestration/r1\';case=scope/\'native-history/r1\'\ndef regular(p):\n assert p.is_absolute() and p.resolve()==p and all(not q.is_symlink() for q in [p,*p.parents])\n s=p.lstat();assert stat.S_ISREG(s.st_mode) and s.st_uid==0 and s.st_nlink==1 and s.st_size<=256<<20\n b=p.read_bytes();z=p.stat();assert (s.st_dev,s.st_ino,s.st_size,s.st_mtime_ns,s.st_ctime_ns)==(z.st_dev,z.st_ino,z.st_size,z.st_mtime_ns,z.st_ctime_ns)\n return b\ndef read(p):return json.loads(regular(p))\ndef sha(p):return hashlib.sha256(regular(p)).hexdigest()\ndef ended(v):\n assert type(v[\'pid\']) is int and v[\'pid\']>1 and re.fullmatch(\'[0-9]+\',str(v[\'start_ticks\']))\n try:r=(Path(\'/proc\')/str(v[\'pid\'])/\'stat\').read_text().rsplit(\')\',1)[1].split();return r[19]!=str(v[\'start_ticks\']) or r[0]==\'Z\'\n except FileNotFoundError:return True\ndef ref(r):\n p=Path(r[\'path\']);assert p.is_relative_to(case) or p.is_relative_to(work)\n b=regular(p);assert len(b)==r[\'bytes\'] and hashlib.sha256(b).hexdigest()==r[\'sha256\'];return json.loads(b)\nfixture=Path(C[\'formal_fixture\']);assert sha(fixture)==C[\'formal_fixture_sha256\'];cfg=read(fixture)\nassert cfg[\'vm_id\']==C[\'vm_id\'] and cfg[\'scope\']==str(scope) and cfg[\'provider\']==\'llng\'\nassert cfg[\'workspace\']==str(scope/\'formal-r1/llng/workspace\') and cfg[\'prefix\']==\'mfl\'+sid[:6]+\'_\'\nassert cfg[\'core_sha256\']==C[\'core_sha256\'] and cfg[\'mail_sha256\']==C[\'mail_sha256\']\nassert sha(staged/\'orchestration-control.json\')==C[\'control_sha256\'];control=read(staged/\'orchestration-control.json\')\nassert control[\'run_id\']==C[\'run_id\'] and control[\'scope\'][\'vm_id\']==C[\'vm_id\'] and control[\'hard_deadline_unix\']==C[\'hard_deadline_unix\']\nassert C[\'native_owner_result_ref\'][\'path\']==str(work/\'result.json\')\nactual=ref(C[\'native_owner_result_ref\']);assert actual==C[\'native_owner_result\']\nassert actual[\'status\'] in [\'COMPATIBILITY_SUBSET_PASS\',\'KNOWN_CLEAN_FAIL\'] and actual[\'fixture_stopped\'] is True and actual[\'owner_inspection_required\'] is False and actual[\'runtime_unknown\'] is False\nassert actual[\'normal_scope_close_required\'] is True and actual[\'normal_scope_close_seconds\']==1945 and actual[\'post_release_seconds\']==450\nassert read(work/\'identity.json\')==C[\'native_owner_identity\'] and ended(C[\'native_owner_identity\'])\nseal=C[\'native_return_seal\'];assert seal[\'type\']==\'return-sealed\' and seal[\'run_id\']==C[\'run_id\'] and seal[\'result_sha256\']==C[\'native_owner_result_ref\'][\'sha256\']\nbudget=ref(seal[\'budget_ref\']);assert budget[\'schema\']==\'anas.mail-native-history-actual-budget/v1\' and budget[\'full_original_seconds\']==7785\nassert all(seal[\'actual_budget\'][\'used_seconds\'][k]>=v for k,v in budget[\'used_seconds\'].items())\nassert all(0<=seal[\'actual_budget\'][\'used_seconds\'][k]<=v for k,v in budget[\'limits\'].items())\nassert all(0<=budget[\'used_seconds\'][k]<=v for k,v in budget[\'limits\'].items())\nassert all(budget[\'used_seconds\'][k]>=v for k,v in actual[\'actual_budget\'][\'used_seconds\'].items())\nplan=read(case/\'private/foundation-plan.json\');plan_sha=sha(case/\'private/foundation-plan.json\')\nfor phase,expected in [(\'writer-fence\',\'FENCED\'),(\'teardown\',\'STOPPED\')]:\n result=read(case/\'private/foundation\'/phase/\'result.json\')\n assert result[\'schema\']==\'anas.mail-native-history-foundation-phase-result/v1\' and result[\'purpose\']==C[\'purpose\'] and result[\'run_id\']==C[\'run_id\'] and result[\'plan_sha256\']==plan_sha and result[\'phase\']==phase and result[\'status\']==expected and result[\'runtime_unknown\'] is False\n for r in result[\'commands\']:\n  terminal=ref(r);assert terminal[\'runtime_unknown\'] is False and type(terminal[\'rc\']) is int\n  assert ended(terminal)\n if phase==\'teardown\':\n  data=result[\'data\'];assert data[\'original_runtime_credentials_removed\'] is True and data[\'core_stop_executed_here\'] is False and data[\'remaining_complete_scope_close_seconds\']==1945\n  for r in data[\'runtime_credentials\']:assert r[\'state\'] in [\'removed\',\'absent\'] and not Path(r[\'path\']).exists()\nexport=ref(actual[\'sealed_raw_export\']);assert export[\'owner_export_receipt_sha256\']==C[\'owner_export_receipt\'][\'sha256\'] and export[\'plan_sha256\']==plan_sha\nledger=ref(actual[\'final_go_ledger\']);assert ledger[\'schema\']==\'anas.mail-native-history-go-executions/v1\' and ledger[\'run_id\']==C[\'run_id\'] and ledger[\'plan_sha256\']==plan_sha\nnames=[\'old37\',\'migrate39\',\'pre-native39\',\'native39\'];records=[]\nfor i,r in enumerate(ledger[\'executions\']):\n execution=ref(r);assert execution[\'phase\']==names[i] and execution[\'runtime_unknown\'] is False and execution[\'rc\'] in [0,1]\n assert ended(execution)\n result=read(case/\'private\'/(names[i]+\'-result.json\'))\n assert result[\'phase\']==names[i] and result[\'run_id\']==C[\'run_id\'] and result[\'database_closed\'] is True and ended(result)\n assert result[\'status\']==(\'PASS\' if execution[\'rc\']==0 else \'FAIL\') and all(x[\'cancel_requested\'] is True and x[\'join_observed\'] is True for x in result[\'source_stops\'])\n if i<len(ledger[\'executions\'])-1:assert result[\'status\']==\'PASS\'\n records.append({\'phase\':names[i],\'status\':result[\'status\'],\'exact_birth_gone\':True})\nif actual[\'status\']==\'COMPATIBILITY_SUBSET_PASS\':assert len(records)==4 and all(x[\'status\']==\'PASS\' for x in records)\nif not records:\n zero=read(work/\'zero-Go-not-started.json\');assert zero[\'actual_Go_intents\']==zero[\'actual_Go_results\']==zero[\'actual_Go_commands\']==[] and zero[\'no_Go_record_fabricated\'] is True\npaths=[str(staged/\'runtime\'/n) for n in [\'owner_orchestration.py\',\'owner_inputs.py\',\'go_jobs.py\',\'native_run.py\']]\npaths += [str(case/\'private/bin\'/n) for n in [\'old37-service.test\',\'current39-service.test\']]\npaths += [\'/native-history/private/bin/old37-service.test\',\'/native-history/private/bin/current39-service.test\',\'/input/service.test\',\'/input/mail-dms.test\',str(inputs/\'bin/anasd\'),str(inputs/\'bin/anas\')]\nfound=[]\nfor p in Path(\'/proc\').iterdir():\n if not p.name.isdigit():continue\n try:\n  args=(p/\'cmdline\').read_bytes().split(b\'\\0\');s=(p/\'stat\').read_text().rsplit(\')\',1)[1].split()\n  if s[0]!=\'Z\' and any(x.encode() in args for x in paths):found.append({\'pid\':int(p.name),\'start_ticks\':s[19]})\n except (FileNotFoundError,ProcessLookupError):pass\nassert not found\nproof=inputs/\'normal-native-history-pre-stop-r1\';proof.mkdir(mode=0o700)\nvalue={\'schema\':\'anas.mail-native-history-pre-stop-readonly/v1\',\'passed\':True,\'vm_id\':C[\'vm_id\'],\'purpose\':C[\'purpose\'],\'run_id\':C[\'run_id\'],\'original_native_result_sha256\':C[\'native_owner_result_ref\'][\'sha256\'],\'original_native_status\':actual[\'status\'],\'case_started\':True,\'fixture_stopped\':True,\'exact_owned_host_processes_remaining\':[],\'actual_Go_records\':records,\'no_result_rewritten\':True,\'no_new_Docker_PG_API_native_action\':True}\nwith (proof/\'result.json\').open(\'x\') as f:os.fchmod(f.fileno(),0o600);json.dump(value,f,indent=2);f.write(\'\\n\');f.flush();os.fsync(f.fileno())\nroots=[case,work,staged,proof,Path(C[\'formal_fixture\']),inputs/\'formal-core.py\',inputs/\'evidence\',scope/\'formal-r1/llng/controller-state.json\',scope/\'formal-r1/llng/evidence\']\nseen=set()\nwith tarfile.open(fileobj=sys.stdout.buffer,mode=\'w|gz\') as archive:\n for top in roots:\n  assert top.resolve()==top and top.exists()\n  for p in [top,*sorted(top.rglob(\'*\'))] if top.is_dir() else [top]:\n   assert p.resolve()==p and not p.is_symlink();s=p.lstat();assert stat.S_ISREG(s.st_mode) or stat.S_ISDIR(s.st_mode)\n   name=p.relative_to(\'/\').as_posix();assert name not in seen;seen.add(name);archive.add(p,arcname=name,recursive=False)\n', 'release-once.py': "from pathlib import Path\nimport os,json,hashlib,subprocess\nroot=Path(C['physical_scope']);assert os.getuid()==1000 and root.resolve()==root and root.stat().st_uid==1000\nassert hashlib.sha256((root/'owner_control.py').read_bytes()).hexdigest()==C['owner_control_sha256']\nj=json.loads((root/'reports/owner-status.json').read_bytes());assert j['phase']=='ready' and j['lab']['identity']==C['vm_id'] and j['hold_until_unix']==C['hard_deadline_unix']\nassert (Path('/proc')/str(C['owner_pid'])/'stat').read_text().rsplit(')',1)[1].split()[19]==C['owner_ticks']\nassert type(C['tunnel_started']) is bool\nif C['tunnel_started']:\n # A normally stopped browser tunnel retains its evidence directory.\n tunnel_dir=root/'browser-forwarding-r1'\n assert tunnel_dir.resolve()==tunnel_dir and not tunnel_dir.is_symlink() and tunnel_dir.stat().st_uid==1000\n for tunnel_file in [tunnel_dir/'owner.json',tunnel_dir/'stopped.json']:\n  assert tunnel_file.resolve()==tunnel_file and not tunnel_file.is_symlink() and tunnel_file.is_file() and tunnel_file.stat().st_uid==1000 and tunnel_file.stat().st_nlink==1\n tunnel_owner=json.loads((tunnel_dir/'owner.json').read_bytes());tunnel_stopped=json.loads((tunnel_dir/'stopped.json').read_bytes())\n assert tunnel_owner==C['browser_inner'] and tunnel_owner['scope']==str(tunnel_dir) and tunnel_owner['guest_instance']==C['vm_id'] and tunnel_owner['hard_scope_deadline_utc']==C['hard_deadline_utc']\n assert tunnel_stopped['status'] in ['terminated_owned_group_and_exit_verified','already_exited']\n assert tunnel_stopped=={'ok':True,'status':tunnel_stopped['status'],'ports':tunnel_owner['ports'],'scope':str(tunnel_dir)}\n try:tunnel_birth_gone=(Path('/proc')/str(tunnel_owner['pid'])/'stat').read_text().rsplit(')',1)[1].split()[19]!=tunnel_owner['process_start_ticks']\n except FileNotFoundError:tunnel_birth_gone=True\n assert tunnel_birth_gone\n tunnel_matches=[];tunnel_argv=[v.encode() for v in tunnel_owner['argv']]\n assert tunnel_owner['pid']==tunnel_owner['process_group'] and tunnel_owner['argv'][0]=='timeout'\n for tunnel_proc in Path('/proc').iterdir():\n  if not tunnel_proc.name.isdigit():continue\n  try:\n   tunnel_args=[v for v in (tunnel_proc/'cmdline').read_bytes().split(bytes([0])) if v]\n   tunnel_group=int((tunnel_proc/'stat').read_text().rsplit(')',1)[1].split()[2])\n   if tunnel_args==tunnel_argv or tunnel_args==tunnel_argv[2:] or any(str(tunnel_dir).encode() in v for v in tunnel_args) or tunnel_group==tunnel_owner['process_group']:tunnel_matches.append(int(tunnel_proc.name))\n  except (FileNotFoundError,ProcessLookupError,PermissionError):pass\n assert not tunnel_matches,'exact stopped tunnel identity/group/argv still present'\nelse:\n assert C['purpose']=='genuine37-routes-to39-local-native-direct' and C['case_started'] is True and C['fixture_stopped'] is True and C['native_owner_result']['fixture_stopped'] is True and C['native_owner_result']['run_id']==C['run_id'] and C['browser_inner'] is None\n assert not os.path.lexists(root/'browser-forwarding-r1')\n matches_unstarted=[]\n for candidate_proc in Path('/proc').iterdir():\n  if not candidate_proc.name.isdigit():continue\n  try:\n   candidate_args=(candidate_proc/'cmdline').read_bytes().split(bytes([0]))\n   if any(str(root/'browser-forwarding-r1').encode() in v for v in candidate_args) or (b'-N' in candidate_args and os.fsencode(root/'vm/guest-key') in candidate_args):matches_unstarted.append(int(candidate_proc.name))\n  except (FileNotFoundError,ProcessLookupError,PermissionError):pass\n assert not matches_unstarted,'never-started tunnel later appeared'\n\nassert not (root/'release').exists(),'release already exists; never replay'\nr=subprocess.run(['python3',str(root/'owner_control.py'),'release'],capture_output=True);assert r.returncode==0;print(r.stdout.decode(),end='')\n", 'stop-controller-evidence.py': '"""Export the actual stop receipt and controller before the Btrfs unmount."""\nfrom pathlib import Path\nimport json,os,stat,sys,tarfile\nassert os.geteuid()==0 and Path(\'/var/lib/cloud/data/instance-id\').read_text().strip()==C[\'vm_id\']\ninputs=Path(C[\'inputs\']);scope=Path(C[\'scope\']);proof=inputs/\'normal-final-core-stop-r1\'\nresult=json.loads((proof/\'result.json\').read_bytes());actual=result[\'normal_Core_stop\']\nassert result[\'exit_code\']==0 and actual[\'ok\'] is True and actual[\'phase\']==\'stop\' and actual[\'provider\']==\'llng\'\nevidence=Path(actual[\'evidence\']);assert evidence.parent==scope/\'formal-r1/llng/evidence\' and evidence.name.endswith(\'-stop\') and evidence.resolve()==evidence\ncontroller=scope/\'formal-r1/llng/controller-state.json\';assert json.loads(controller.read_bytes())[\'explicitly_stopped\'] is True\nroots=[proof,evidence,controller]\nwith tarfile.open(fileobj=sys.stdout.buffer,mode=\'w|gz\') as archive:\n for top in roots:\n  assert top.resolve()==top and top.exists()\n  for p in [top,*sorted(top.rglob(\'*\'))] if top.is_dir() else [top]:\n   assert p.resolve()==p and not p.is_symlink();s=p.lstat();assert stat.S_ISREG(s.st_mode) or stat.S_ISDIR(s.st_mode)\n   archive.add(p,arcname=p.relative_to(\'/\').as_posix(),recursive=False)\n'}


def pin(row, mode=0o600, maximum=256 << 20):
    return g.read_ref(row, mode, maximum)


def checked_ref(path):
    return g.stream_ref(path)


def local_birth(pid):
    r = subprocess.run(['ps', '-p', str(pid), '-o', 'lstart='],
                       capture_output=True, text=True, timeout=5)
    return None if r.returncode else r.stdout.strip()


def validate_inputs(path, expected):
    raw = g.file_bytes(path, maximum=32 << 20)
    g.require(g.digest(raw) == expected and re.fullmatch('[a-f0-9]{64}', expected), 'exact-host-input')
    v = g.decode(raw)
    g.exact(v, {'schema', 'purpose', 'run_id', 'scope_id', 'hard_deadline_unix',
                'runtime_root', 'approved_inputs_sha256', 'control', 'runtime_sources',
                'artifacts', 'normal_context', 'prelease_review'})
    g.require(v['schema'] == 'anas.mail-native-history-host-input/v1' and v['purpose'] == PURPOSE
              and re.fullmatch('[a-f0-9]{32}', v['run_id'])
              and v['scope_id'] == EXPECTED_SCOPE_ID
              and re.fullmatch('[a-f0-9]{12}', v['scope_id'])
              and v['approved_inputs_sha256'] == EXPECTED_FINAL_INPUTS_SHA256
              and re.fullmatch('[a-f0-9]{64}', EXPECTED_FINAL_INPUTS_SHA256), 'frozen-host-identity')
    R = g.private_directory(v['runtime_root'])
    g.require(re.fullmatch('runtime-r[0-9]+', R.name), 'owned-runtime-root')
    F = g.private_directory(R / 'formal')
    g.exact(v['normal_context'], {'owner_context', 'adaptation', 'ready', 'launch', 'bootstrap',
        'admission', 'baseline_binding', 'holder', 'normal_products_manifest', 'normal_build_review'})
    ctx = {k: g.decode(pin(row)) for k, row in v['normal_context'].items()}
    c, m, ready, launch = [ctx[k] for k in ['owner_context', 'adaptation', 'ready', 'launch']]
    sid = v['scope_id']
    g.require(c['schema'] == 'anas.mail-runtime-owner-context/v1' and c['provider'] == 'llng'
              and c['formal_root'] == str(F) and c['vm_id'] == m['vm_id'] == ready['lab']['identity']
              == 'anas-mail-lab-' + sid, 'actual-normal-owner-context')
    g.require(c['scope'] == m['scope'] == '/var/lib/anas-mail-go-test-' + sid
              and c['inputs'] == m['inputs'] == '/opt/anas-mail-formal-' + sid
              and c['physical_scope'] == m['physical_scope'] == ready['lab']['root'] == launch['root']
              and c['guest_ssh'] == c['physical_scope'] + '/guest-ssh', 'actual-owned-scope-paths')
    g.require(c['hard_deadline_unix'] == m['hard_deadline_unix'] == ready['hold_until_unix']
              == v['hard_deadline_unix'] and c['hard_deadline_utc'] == m['hard_deadline_utc'],
              'original-no-renewal-deadline')
    g.require(ready['phase'] == 'ready' and ready['docker_ready'] is True
              and ready['baseline_fully_unchanged'] is True and ready['baseline_protected_unchanged'] is True
              and ready['lab']['max_seconds'] == 14400
              and ready['lab']['owner_pid'] == launch['pid'], 'original-live-admission')
    products = ctx['normal_products_manifest']
    g.require(m['products'] == products and products['schema_version'] == 39
              and launch['product_manifest_sha256'] == v['normal_context']['normal_products_manifest']['sha256']
              and c['core_sha256'] == products['core_sha256']
              and c['mail_sha256'] == products['binaries']['anas-mail']['sha256']
              and c['formal_controller_sha256'] == m['files']['formal-core.py']['adapted_sha256'],
              'actual-normal39-product-binding')
    bootstrap, admission, baseline, holder = [ctx[k] for k in ['bootstrap','admission','baseline_binding','holder']]
    g.require(bootstrap['passed'] is True and bootstrap['normal_Core_bootstrap'] is True
              and bootstrap['vm_id'] == c['vm_id'] and bootstrap.get('remote_outcome_unconfirmed') is False
              and not bootstrap.get('owner_inspection_required'), 'normal-bootstrap-complete')
    g.require(admission['passed'] is True and all(admission['cross_scope_acceptance_checks'].values())
              and admission['new_owner_baseline_comparison_exclusions'] == []
              and baseline['all_bytes_equal'] is True and baseline['full_fields_equal'] is True
              and baseline['new_owner_initial_snapshot_sha256'] == admission['snapshot_sha256']
              and baseline['session_identity_sha256'] == admission['session_after_snapshot']['identity_sha256']
              and holder['remote']['scope'] == c['physical_scope']
              and holder['remote']['helper_sha256'] == HOLDER_SHA, 'original-full-baseline-and-holder')
    review = g.decode(pin(v['prelease_review']))
    g.exact(review, {'schema','purpose','run_id','scope_id','approved_inputs_sha256',
                     'control_sha256','full_seconds','post_release_seconds','approved','source_sha256'})
    g.require(review['schema'] == 'anas.mail-native-history-prelease-review/v1'
              and review['purpose'] == PURPOSE and review['run_id'] == v['run_id']
              and review['scope_id'] == sid and review['approved'] is True
              and review['approved_inputs_sha256'] == EXPECTED_FINAL_INPUTS_SHA256
              and review['control_sha256'] == v['control']['sha256']
              and review['source_sha256'] == checked_ref(__file__)['sha256']
              and review['full_seconds'] == 7785 and review['post_release_seconds'] == 450,
              'identity-specific-root-reviewed-prelease')
    control = g.decode(pin(v['control']))
    g.require(control['run_id'] == v['run_id'] and control['scope']['vm_id'] == c['vm_id']
              and control['scope']['guest_root'] == c['scope']
              and control['approved_inputs_sha256'] == EXPECTED_FINAL_INPUTS_SHA256
              and control['hard_deadline_unix'] == c['hard_deadline_unix'], 'host-guest-identical-control')
    g.require(set(v['runtime_sources']) == g.RUNTIME_NAMES
              and set(control['runtime_sources']) == g.RUNTIME_NAMES, 'exact-eight-source-auxiliary-closure')
    stage_root = Path(c['scope']) / 'native-owner-staged-r1'
    uploads = []
    for name in sorted(g.RUNTIME_NAMES):
        row = v['runtime_sources'][name]
        raw = pin(row)
        target = stage_root / 'runtime' / name
        g.require(control['runtime_sources'][name] == {**row, 'path': str(target)}, 'runtime-file-pin')
        if name in g.REVIEWED_PINS:
            normalized = g.normalized_dependency(name, raw, EXPECTED_FINAL_INPUTS_SHA256, control['runtime_sources'])
            g.require(g.digest(normalized) == g.REVIEWED_PINS[name], 'only-reviewed-runtime-bindings')
        uploads.append((row, str(target), 0o600))
    g.require(v['runtime_sources']['owner_host.py']['sha256'] == checked_ref(__file__)['sha256']
              and v['runtime_sources']['owner_orchestration.py']['sha256'] == checked_ref(g.__file__)['sha256'],
              'actual-both-owner-sources')
    g.require(type(v['artifacts']) is list and 10 <= len(v['artifacts']) <= 32, 'fixed-native-artifact-count')
    artifacts = {}
    for row in v['artifacts']:
        g.exact(row, {'local', 'guest', 'mode'})
        dst = Path(row['guest'])
        g.require(dst.is_relative_to(stage_root/'artifacts') and '..' not in dst.parts
                  and dst.name != '' and str(dst) not in artifacts and row['mode'] in [0o600,0o700],
                  'strict-private-artifact-path')
        actual = g.stream_ref(row['local']['path'], row['mode'], 256 << 20)
        g.require(actual == row['local'], 'actual-staging-artifact')
        artifacts[str(dst)] = row
        uploads.append((row['local'], str(dst), row['mode']))
    g.require({x['source']['path'] for x in control['stage_files']} == set(artifacts), 'exact-stage-set')
    for x in control['stage_files']:
        a = artifacts[x['source']['path']]
        g.require(x['source'] == {**a['local'], 'path': a['guest']} and x['mode'] == a['mode'], 'stage-byte-binding')
    # Approved input and its build/source/tool manifests are fixed by the producer;
    # the host also binds their normal product/review refs to the actual bootstrap.
    mapping = {x['destination']: artifacts[x['source']['path']]['local'] for x in control['stage_files']}
    binding = g.decode(pin(mapping[control['producer_binding']['path']]))
    for key in ['ready','owner_context','bootstrap']:
        g.require(binding[key]['sha256'] == v['normal_context'][key]['sha256']
                  and mapping[binding[key]['path']]['sha256'] == v['normal_context'][key]['sha256'],
                  'same-actual-bootstrap-context-on-both-ends')
    approved = g.decode(pin(mapping[binding['approved_inputs']['path']]))
    g.require(mapping[binding['approved_inputs']['path']]['sha256'] == EXPECTED_FINAL_INPUTS_SHA256
              and approved['normal_schema_version'] == 39, 'approved-final39-inputs')
    for key in ['normal_products_manifest','normal_build_review']:
        g.require(approved[key]['sha256'] == v['normal_context'][key]['sha256']
                  and mapping[approved[key]['path']]['sha256'] == v['normal_context'][key]['sha256'],
                  'normal-build-and-bootstrap-review-identical')
    uploads.append((v['control'], str(stage_root/'orchestration-control.json'), 0o600))
    return v, R, F, ctx, control, uploads


def receive_blob(channel, path, length, expected, end, maximum):
    g.require(type(length) is int and 0 <= length <= maximum
              and re.fullmatch('[a-f0-9]{64}', expected), 'fixed-stream-declaration')
    g.private_directory(path.parent)
    h, total = hashlib.sha256(), 0
    fd = os.open(path, os.O_WRONLY | os.O_CREAT | os.O_EXCL | os.O_NOFOLLOW, 0o600)
    with os.fdopen(fd, 'wb') as out:
        while total < length:
            kind, block = channel.receive(end)
            g.require(kind == b'B' and type(block) is bytes and 0 < len(block) <= length-total,
                      'exact-binary-frame-length')
            h.update(block); out.write(block); total += len(block)
        out.flush(); os.fsync(out.fileno())
    g.require(total == length and h.hexdigest() == expected and time.monotonic() < end,
              'same-window-complete-stream-hash')


def verify_archive(path, target, rows, case_root, end):
    """Every offered regular file exactly once; no links, traversal, extras or omission."""
    expected, total = {}, 0
    for row in rows:
        g.exact(row, {'path','sha256','bytes','mode'})
        p = PurePosixPath(row['path'])
        g.require(p.is_absolute() and '..' not in p.parts and p.is_relative_to(PurePosixPath(case_root))
                  and type(row['bytes']) is int and 0 <= row['bytes'] <= MAX_ARCHIVE
                  and row['mode'] in [0o600,0o644,0o700] and re.fullmatch('[a-f0-9]{64}', row['sha256']),
                  'fixed-export-member-reference')
        name = p.relative_to('/').as_posix()
        g.require(name not in expected, 'unique-export-inventory')
        expected[name] = row; total += row['bytes']
    g.require(expected and total <= MAX_ARCHIVE, 'bounded-export-inventory')
    g.private_directory(target, True)
    seen = set()
    with tarfile.open(path, 'r:gz') as tf:
        for member in tf:
            g.require(time.monotonic() < end and member.name in expected and member.name not in seen
                      and member.isfile() and not member.issparse(), 'exact-regular-tar-member')
            row = expected[member.name]
            g.require(member.size == row['bytes'] and member.mode == row['mode'], 'exact-member-mode-size')
            dest = target / member.name
            g.ensure_private(dest.parent)
            digest, size = hashlib.sha256(), 0
            with tf.extractfile(member) as inp, dest.open('xb') as out:
                os.fchmod(out.fileno(), 0o600)
                while True:
                    g.require(time.monotonic() < end, 'same-export-window-member-read')
                    block = inp.read(1 << 20)
                    if not block: break
                    size += len(block); g.require(size <= member.size, 'member-overrun')
                    digest.update(block); out.write(block)
                out.flush(); os.fsync(out.fileno())
            g.require(size == row['bytes'] and digest.hexdigest() == row['sha256'], 'every-original-member-byte')
            seen.add(member.name)
    g.require(seen == set(expected) and time.monotonic() < end, 'full-inventory-equality')
    return {'regular_files': len(seen), 'regular_bytes': total, 'full_inventory_equal': True,
            'all_regular_bytes_verified': True}


class HostOwner:
    def __init__(self, v, R, F, ctx, control, uploads, entry):
        self.v, self.R, self.F, self.ctx, self.control, self.uploads = v,R,F,ctx,control,uploads
        self.c, self.entry = ctx['owner_context'], entry
        self.deadline = self.c['hard_deadline_unix']
        self.folder = F / 'native-history-owner-r1'
        g.private_directory(self.folder, True)
        self.private = g.private_directory(self.folder/'private', True)
        self.child = None; self.channel = None; self.actual = None; self.identity = None
        self.exported = None; self.book_used = 0.0; self.result = None
        self.summary = {'schema':'anas.mail-native-history-host-owner/v1','purpose':PURPOSE,
            'run_id':v['run_id'],'vm_id':self.c['vm_id'],'scope':self.c['scope'],
            'hard_deadline_unix':self.deadline,'source_sha256':checked_ref(__file__)['sha256'],
            'full_original_seconds':7785,'normal_scope_close_seconds':1945,'post_release_seconds':450,
            'whole_T080_passed':False,'remote_launch_count':0,'replay_count':0,'signals_sent':False,
            'completed':False,'owner_inspection_required':False,'normal_steps':[]}

    def book(self, start):
        self.book_used += time.monotonic()-start
        guest = 0 if self.result is None else getattr(self, 'return_seal', {}).get('actual_budget', self.result['actual_budget'])['used_seconds']['bookkeeping100']
        g.require(self.book_used + guest <= 100, 'combined-actual-owner-bookkeeping100')

    def start(self):
        end = self.entry + 120
        g.require(time.monotonic() < end, 'original-stage120-before-SSH')
        # Fixed Python bootstrap has no arbitrary shell/code input. File contents
        # are exact frozen data, verified before exec of the one fixed guest path.
        inner = shlex.join(['sudo','-n','python3','-u','-c',BOOTSTRAP])
        argv = SSH + [shlex.join([self.c['guest_ssh'], inner])]
        g.put(self.private/'launch-intent.json', {'argv':argv,'started_at':g.now(),
            'original_stage_seconds':120,'run_id':self.v['run_id'],'replay':False,
            'control_sha256':self.v['control']['sha256']})
        self.stderr = (self.private/'guest.stderr').open('xb'); os.fchmod(self.stderr.fileno(),0o600)
        self.child = subprocess.Popen(argv, stdin=subprocess.PIPE, stdout=subprocess.PIPE, stderr=self.stderr)
        self.summary['remote_launch_count'] = 1
        identity = {'pid':self.child.pid,'ps_lstart':local_birth(self.child.pid),'argv_sha256':g.digest(g.encoded(argv))}
        g.require(identity['ps_lstart'] is not None, 'actual-local-SSH-birth')
        g.put(self.private/'local-SSH-identity.json', identity)
        self.channel = g.Channel(self.child.stdout.fileno(), self.child.stdin.fileno())
        rows = [{'path':target,'sha256':row['sha256'],'bytes':row['bytes'],'mode':mode}
                for row,target,mode in self.uploads]
        header = {'type':'stage','purpose':PURPOSE,'run_id':self.v['run_id'],
                  'scope_id':self.v['scope_id'],'hard_deadline_unix':self.deadline,
                  'control_sha256':self.v['control']['sha256'],'files':rows}
        self.channel.send(header,end)
        for row,target,mode in self.uploads:
            before = g.stream_ref(row['path'],mode,256<<20,end=end)
            g.require(before == row,'fixed-upload-source')
            with open(row['path'],'rb') as inp:
                while True:
                    block=inp.read(g.Channel.MAXIMUM)
                    if not block:break
                    self.channel.binary(block,end)
            g.require(g.stream_ref(row['path'],mode,256<<20,end=end)==before,'upload-source-unchanged')
        kind, staged = self.channel.receive(end)
        g.exact(staged, {'type','run_id','scope_id','control_sha256','files_sha256'})
        g.require(kind==b'J' and staged=={'type':'staged','run_id':self.v['run_id'],
            'scope_id':self.v['scope_id'],'control_sha256':self.v['control']['sha256'],
            'files_sha256':g.digest(g.encoded(rows))}, 'actual-guest-staged-ACK')
        elapsed = time.monotonic()-self.entry
        g.require(elapsed<120,'complete-staging-in-original120')
        self.channel.send({'type':'begin','run_id':self.v['run_id'],'host_stage_seconds':elapsed},end)
        g.put(self.private/'staging.json', {'actual_host_stage_seconds':elapsed,'clock_domain':'Mac-monotonic',
            'finished_at':g.now(),'staged':staged,'no_guest_clock_forged':True})
        g.require(time.monotonic()<end,'begin-return-within-original120')
        self.native_end = min(self.entry+7785-1945,time.monotonic()+self.deadline-time.time()-1945)

    def export(self, offer):
        g.exact(offer, {'type','metadata_bytes','metadata_sha256','archive_bytes','archive_sha256',
                        'remaining_export_seconds'})
        left=offer['remaining_export_seconds']
        g.require(type(left) in [int,float] and math.isfinite(left) and 0<left<=300,'original-export-remainder')
        end=min(self.native_end,time.monotonic()+left)
        # Guest keeps its original absolute end and rejects even a locally verified
        # ACK arriving late; no host timestamp can renew that deadline.
        meta=self.private/'original-export-offer.json'; archive=self.private/'pre-teardown-raw.tar.gz'
        receive_blob(self.channel,meta,offer['metadata_bytes'],offer['metadata_sha256'],end,MAX_METADATA)
        m=g.read(meta)
        g.exact(m, {'schema','purpose','run_id','plan_sha256','archive','files','original_window_seconds',
                    'guest_started_monotonic_ns','guest_deadline_monotonic_ns','clock_domain','not_a_cold_backup'})
        g.require(m['schema']=='anas.mail-native-history-owner-export-offer/v1' and m['purpose']==PURPOSE
                  and m['run_id']==self.v['run_id'] and m['original_window_seconds']==300
                  and m['not_a_cold_backup'] is True
                  and m['guest_deadline_monotonic_ns']-m['guest_started_monotonic_ns']==300*10**9
                  and m['archive']['bytes']==offer['archive_bytes']
                  and m['archive']['sha256']==offer['archive_sha256'], 'same-original-export')
        receive_blob(self.channel,archive,offer['archive_bytes'],offer['archive_sha256'],end,MAX_ARCHIVE)
        checks=verify_archive(archive,self.private/'pre-teardown-extracted',m['files'],
                              self.c['scope']+'/native-history/r1',end)
        receipt={'schema':'anas.mail-native-history-owner-export-receipt/v1','purpose':PURPOSE,
            'run_id':self.v['run_id'],'plan_sha256':m['plan_sha256'],'archive_sha256':offer['archive_sha256'],
            'archive_bytes':offer['archive_bytes'],'files_sha256':g.digest(g.encoded(m['files'])),
            'actual_offer_sha256':offer['metadata_sha256'],'checks':checks,'finished_at':g.now(),
            'original_guest_deadline_monotonic_ns':m['guest_deadline_monotonic_ns'],
            'guest_original_deadline_still_authoritative':True}
        p=self.private/'export-receipt.json';g.put(p,receipt)
        self.exported=checked_ref(p)
        ack={'type':'export-verified','run_id':self.v['run_id'],'plan_sha256':m['plan_sha256'],
             'archive_sha256':offer['archive_sha256'],'archive_bytes':offer['archive_bytes'],
             'files_sha256':receipt['files_sha256'],'owner_export_receipt_sha256':self.exported['sha256'],
             'all_regular_bytes_verified':True}
        self.channel.send(ack,end)
        g.require(time.monotonic()<end,'original-export-ACK-not-renewed')

    def observe(self):
        seen_started=False; sequence=0
        while True:
            kind, row=self.channel.receive(self.native_end)
            g.require(kind==b'J' and type(row) is dict,'fixed-owner-control-frame')
            began=time.monotonic()
            if row.get('type')=='started':
                g.require(not seen_started,'one-original-guest-start')
                g.exact(row, {'type','run_id','scope','control_sha256','identity','hard_deadline_unix'})
                g.require(row['run_id']==self.v['run_id'] and row['scope']==self.control['scope']
                          and row['control_sha256']==self.v['control']['sha256']
                          and row['hard_deadline_unix']==self.deadline,'actual-original-guest-identity')
                self.identity=row['identity'];seen_started=True
                g.put(self.private/'guest-identity.json',row);self.book(began)
            elif row.get('type')=='progress':
                g.require(seen_started,'progress-after-original-start')
                g.exact(row, {'type','phase','status','remaining_seconds'})
                g.require(row['phase'] in ['plan','input',*g.GO_PHASES,'dms','postgres-roundcube',
                    'historical-certificates','native-window','writer-fence','teardown'], 'fixed-phase-progress')
                sequence+=1;g.put(self.private/('progress-%03d.json'%sequence),row);self.book(began)
            elif row.get('type')=='export':
                g.require(seen_started and self.exported is None,'one-export-only')
                self.export(row)
            elif row.get('type')=='result':
                g.require(seen_started,'result-after-start')
                g.exact(row, {'type','result','result_ref'})
                result=row['result']; self.result=result
                g.require(result['schema']=='anas.mail-native-history-owner-result/v1'
                          and result['purpose']==PURPOSE and result['run_id']==self.v['run_id']
                          and result['scope']==self.control['scope']
                          and result['hard_deadline_unix']==self.deadline
                          and row['result_ref']['sha256']==g.digest(g.encoded(result))
                          and row['result_ref']['bytes']==len(g.encoded(result))
                          and row['result_ref']['path']==self.c['scope']+'/native-owner-orchestration/r1/result.json',
                          'exact-original-guest-result')
                self.actual=row['result_ref'];g.put(self.private/'guest-result.json',row);self.book(began)
                break
            else:
                raise g.Unknown('unexpected-owner-control-frame')
        began=time.monotonic()
        # This final read starts before the guest's final sealing/return. Its real
        # span conservatively covers the last fsync/frame/process-return tail;
        # a late/missing final frame is not a clean terminal.
        remaining=min(self.native_end-time.monotonic(),100-self.book_used-
                      result['actual_budget']['used_seconds']['bookkeeping100'])
        g.require(remaining>0,'original-final-return-window')
        kind,seal=self.channel.receive(min(self.native_end,time.monotonic()+remaining))
        g.exact(seal, {'type','run_id','result_sha256','budget_ref','actual_budget'})
        g.require(kind==b'J' and seal['type']=='return-sealed' and seal['run_id']==self.v['run_id']
                  and seal['result_sha256']==self.actual['sha256']
                  and seal['budget_ref']['path']==self.c['scope']+'/native-owner-orchestration/r1/return-budget.json',
                  'same-original-return-seal')
        b=seal['actual_budget']
        g.require(b['limits']==g.ActualBudget.LIMIT and all(0<=b['used_seconds'][k]<=v for k,v in b['limits'].items())
                  and all(b['used_seconds'][k]>=v for k,v in result['actual_budget']['used_seconds'].items()),
                  'final-actual-allocation-did-not-reset')
        self.return_seal=seal;g.put(self.private/'guest-return-sealed.json',seal)
        remaining=min(self.native_end-time.monotonic(),100-self.book_used-b['used_seconds']['bookkeeping100']-
                      (time.monotonic()-began))
        g.require(remaining>0,'original-return-bookkeeping-remains')
        try:rc=self.child.wait(timeout=remaining)
        except subprocess.TimeoutExpired:raise g.Unknown('original-SSH-not-terminal-no-signal-or-replay')
        g.require(os.read(self.child.stdout.fileno(),1)==b'', 'no-extra-frame-after-terminal')
        self.stderr.flush();os.fsync(self.stderr.fileno());self.stderr.close()
        g.put(self.private/'transport-result.json',{'exit_code':rc,'signals_sent':False,'replayed':False,
            'guest_identity':self.identity,'result_ref':self.actual,'finished_at':g.now()})
        self.book(began)
        g.require(rc==0 and result['fixture_stopped'] is True and result['normal_scope_close_required'] is True
                  and result['owner_inspection_required'] is False and result['runtime_unknown'] is False
                  and result['status'] in ['COMPATIBILITY_SUBSET_PASS','KNOWN_CLEAN_FAIL']
                  and result['no_signals_or_replay'] is True and self.exported is not None,
                  'only-original-known-clean-terminal-may-close')
        g.require(result['sealed_raw_export'] is not None and result['final_go_ledger'] is not None,
                  'actual-export-and-Go-prefix-required')
        self.summary.update(compatibility_subset_passed=result['compatibility_subset_passed'],
            known_clean_terminal=True,original_FAIL_preserved=result['status']=='KNOWN_CLEAN_FAIL',
            actual_guest_result=self.actual,host_bookkeeping_seconds=self.book_used)

    def run(self):
        try:
            self.start();self.observe();self.normal_close()
            self.summary['completed']=True
        except BaseException as error:
            self.summary.update(completed=False,owner_inspection_required=True,error_type=type(error).__name__,
                                no_automatic_retry=True,exact_started_process_preserved=True)
        finally:
            # No kill/terminate/signal is sent even if the one SSH process is alive.
            g.put(self.folder/'summary.json',self.summary)
        return 0 if self.summary['completed'] else 2

    def check_no_tunnel(self):
        for name in ['browser-tunnel-r1.json','browser-tunnel-r1-stopped.json',
                     'browser-outer-ssh-r1.stdout','browser-outer-ssh-r1.stderr']:
            g.require(not os.path.lexists(self.F/'evidence'/name),'native-never-creates-browser-tunnel')
        rows=subprocess.run(['ps','-axo','pid=,command='],capture_output=True,text=True,timeout=10)
        g.require(rows.returncode==0 and not any('ssh ' in l and ' -N ' in l
            and '127.0.0.1:10000:127.0.0.1:' in l and 'nan@nans.lan' in l
            for l in rows.stdout.splitlines()), 'exact-no-native-Mac-tunnel')

    def normal_close(self):
        # Original 1945; the guest's 1605 fixture teardown does not replace it.
        g.gate(self.deadline,1945)
        folder=g.private_directory(self.F/'normal-close-native-history-r1',True)
        private=g.private_directory(folder/'private',True)
        c,m=self.c,self.ctx['adaptation'];launch=self.ctx['launch'];holder=self.ctx['holder']
        C={**c,'purpose':PURPOSE,'run_id':self.v['run_id'], 'case_started':True,
            'fixture_stopped':True,'native_owner_result':self.result,'native_owner_result_ref':self.actual,
            'native_owner_identity':self.identity,'owner_export_receipt':self.exported,
            'native_return_seal':self.return_seal,
            'owner_pid':launch['pid'],'owner_ticks':launch['start_ticks'],
            'holder_pid':holder['remote']['pid'],'holder_ticks':holder['remote']['start_ticks'],
            'owner_control_sha256':OWNER_CONTROL_SHA,
            'cleanup_sha256':m['files']['cleanup-formal-btrfs.py']['adapted_sha256'],
            'tunnel_started':False,'browser_inner':None,
            'control_sha256':self.v['control']['sha256']}
        guest_command=SSH+[shlex.join([c['guest_ssh'],'sudo -n python3 -'])]
        host_command=SSH+['python3 -']
        g.put(private/'actual-inputs.json',{'runtime_parameters':C,'original_helper_sources':HELPER_PINS,
            'original_CLOSE_seconds':1945,'post_release_separate_seconds':450})
        steps=self.summary['normal_steps']
        def code(name):
            body='C='+repr(C)+'\n'+HELPERS[name];ast.parse(body)
            g.write(private/name,body.encode());return body.encode()
        def gate(seconds):g.gate(self.deadline,seconds)
        def run(label,argv,body,timeout,archive=False):
            g.require(timeout>0 and not (private/(label+'.intent.json')).exists(),'no-close-replay')
            began=time.monotonic();end=began+timeout
            g.put(private/(label+'.intent.json'),{'label':label,'started_at':g.now(),
                  'original_timeout_seconds':timeout,'attempt':1,'remote_replayed':False})
            outpath=private/(label+('.tar.gz' if archive else '.stdout'))
            try:
                with outpath.open('xb') as out,(private/(label+'.stderr')).open('xb') as err:
                    os.fchmod(out.fileno(),0o600);os.fchmod(err.fileno(),0o600)
                    child=subprocess.run(argv,input=body,stdout=out,stderr=err,timeout=timeout)
                    out.flush();os.fsync(out.fileno());err.flush();os.fsync(err.fileno())
            except subprocess.TimeoutExpired:
                g.put(private/(label+'.result.json'),{'timed_out':True,'runtime_unknown':True,
                    'local_SSH_only_terminated':True,'remote_operation_replayed':False})
                raise g.Unknown('original-close-terminal-unknown')
            record={'label':label,'exit_code':child.returncode,'elapsed_seconds':time.monotonic()-began,
                    'timeout_seconds':timeout,'timed_out':False,'remote_operation_replayed':False}
            g.put(private/(label+'.result.json'),record);steps.append(record)
            g.require(child.returncode==0,'normal-close-step-not-confirmed')
            if archive:
                target=g.private_directory(private/(label+'-extracted'),True);names=set();rows=[];total=0
                with tarfile.open(outpath,'r:gz') as tf:
                    for member in tf:
                        rel=PurePosixPath(member.name)
                        g.require(time.monotonic()<end and member.name not in names and not rel.is_absolute()
                            and '..' not in rel.parts and (member.isfile() or member.isdir())
                            and not member.issparse(),'normal-export-regular-only')
                        names.add(member.name);dest=target/rel
                        if member.isdir():g.ensure_private(dest);continue
                        g.ensure_private(dest.parent);h=hashlib.sha256();size=0
                        with dest.open('xb') as out,tf.extractfile(member) as inp:
                            os.fchmod(out.fileno(),0o600)
                            while True:
                                g.require(time.monotonic()<end,'original-normal-export-window')
                                block=inp.read(1<<20)
                                if not block:break
                                size+=len(block);total+=len(block)
                                g.require(size<=member.size and total<=MAX_ARCHIVE,'bounded-normal-export')
                                out.write(block);h.update(block)
                            out.flush();os.fsync(out.fileno())
                        g.require(size==member.size,'complete-normal-member')
                        rows.append({'path':member.name,'bytes':size,'sha256':h.hexdigest()})
                g.put(private/(label+'-sealed-members.json'),rows)
                record.update(archive=checked_ref(outpath),private_extracted=str(target),
                              regular_files=len(rows),uncompressed_regular_bytes=total,full_member_bytes_verified=True)
            else:record['actual']=g.read(outpath)
            g.put(folder/(label+'-summary.json'),record)
            g.require(time.monotonic()<=end,'normal-step-return-seal-exceeds-original-window')
            return record
        pre_end=time.monotonic()+300
        self.check_no_tunnel()
        members=[]
        for p in sorted(self.folder.rglob('*')):
            g.require(not p.is_symlink(),'local-native-no-links')
            if p.is_file():members.append(checked_ref(p))
        g.put(private/'local-native-originals.json',members)
        guard=run('physical-pre-stop-guard',host_command,code('physical-pre-stop-guard.py'),min(30,pre_end-time.monotonic()))
        g.require(guard['actual']['owner_current'] is True
            and guard['actual']['browser_tunnel_never_started_verified'] is True,'normal-owner-current')
        pre=run('pre-stop-complete-evidence',guest_command,code('pre-stop-guest-evidence.py'),pre_end-time.monotonic(),True)
        observed=g.read(Path(pre['private_extracted'])/Path(c['inputs']).relative_to('/')/'normal-native-history-pre-stop-r1/result.json')
        g.require(observed['passed'] is True and observed['vm_id']==c['vm_id']
                  and observed['original_native_result_sha256']==self.actual['sha256']
                  and observed['exact_owned_host_processes_remaining']==[], 'native-specific-pre-stop-proof')
        gate(1645)
        stop=run('normal-core-stop-once',guest_command,code('normal-core-stop.py'),240)
        g.require(stop['actual']['exit_code']==0 and stop['actual']['normal_Core_stop']['ok'] is True
                  and stop['actual']['normal_Core_stop']['phase']=='stop','normal-Core-stop')
        gate(1405)
        exported=run('stop-controller-before-unmount',guest_command,code('stop-controller-evidence.py'),300,True)
        sealed=g.read(Path(exported['private_extracted'])/Path(c['inputs']).relative_to('/')/'normal-final-core-stop-r1/result.json')
        g.require(sealed==stop['actual'],'original-stop-export-before-unmount')
        gate(1105)
        cleanup=run('normal-btrfs-cleanup',guest_command,code('normal-btrfs-cleanup.py'),300)
        g.require(cleanup['actual']['cleanup']['success'] is True,'normal-Btrfs-cleanup')
        gate(805);run('btrfs-cleanup-evidence',guest_command,code('btrfs-cleanup-export.py'),300,True)
        gate(505);self.check_no_tunnel()
        g.put(folder/'browser-tunnel-never-started.json',{'started':False,'stop_executed':False,
                'original_60_seconds_preserved_unused':True})
        run('owner-release-once',host_command,code('release-once.py'),30)
        began=time.monotonic();time.sleep(55)
        wait={'label':'original-wait-55','elapsed_seconds':time.monotonic()-began}
        steps.append(wait);g.put(folder/'wait55.json',wait)
        self.check_no_tunnel()
        final=run('complete-host-baseline',host_command,code('final-inspection.py'),60)
        g.require(final['actual']['baseline']['full_baseline_equal']
                  and final['actual']['baseline']['protected_unchanged']
                  and final['actual']['owner_identity_gone'], 'original-full-host-baseline')
        post_end=time.monotonic()+450
        local_identity=g.read(self.R/'session-r2/private/local-SSH-identity.json')
        local_result=g.read(self.R/'session-r2/transport-result.json')
        g.require(local_result['exit_code']==0 and local_result['signals_sent'] is False
                  and local_result['process_replayed'] is False
                  and local_result['original_SSH_identity']==local_identity==holder['local_SSH'],
                  'original-holder-SSH-terminal')
        g.require(local_birth(local_identity['pid'])!=local_identity['ps_lstart'],'exact-holder-birth-ended')
        self.check_no_tunnel()
        run('physical-reports-after-proven-stop',host_command,code('physical-reports-export.py'),300,True)
        g.require(time.monotonic()<=post_end,'original-separate-postrelease450')
        self.summary.update(completed=True,normal_Core_stop_once=True,normal_VM_shutdown=True,full_host_baseline_equal=True,
            protected_host_baseline_equal=True,owner_identity_gone=True,holder_identity_gone=True,
            fixture_stopped_before_Core=True,post_release_not_used_to_extend_lease=True,
            completed_at=g.now())
        g.put(folder/'completion.json',self.summary)


def main():
    entry=time.monotonic();os.umask(0o077)
    p=argparse.ArgumentParser(description=__doc__)
    p.add_argument('--inputs',type=Path,required=True);p.add_argument('--sha256',required=True)
    args=p.parse_args()
    g.require(FINAL_INPUTS_FROZEN is True and sys.platform=='darwin','unbound-or-nonMac-owner-refused')
    v,R,F,ctx,control,uploads=validate_inputs(args.inputs,args.sha256)
    g.gate(v['hard_deadline_unix'],7785)
    owner=HostOwner(v,R,F,ctx,control,uploads,entry)
    return owner.run()


if __name__=='__main__':
    try:raise SystemExit(main())
    except SystemExit:raise
    except BaseException as error:
        print(json.dumps({'owner_inspection_required':True,'error_type':type(error).__name__,
                          'remote_replayed':False,'no_remote_signal_sent':True}),file=sys.stderr)
        raise SystemExit(2)
