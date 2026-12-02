#!/usr/bin/env python3
# TEST_CASES: MAILMOD-T-122
"""T122 exact known terminal / actually never-dispatched normal closure."""
from pathlib import Path,PurePosixPath
import argparse,ast,datetime,hashlib,importlib.util,json,os,re,shlex,shutil,stat,subprocess,tarfile,time
ROOT=Path('/Users/whl/Documents/anas/test-env/reports/mail-acceptance-final-20261115-r1')
FINAL_INPUTS_FROZEN=False
HOLDER_SHA='ba0931f9fa78cef119678c7c484012dfbff02599f71d82862f3eabd09fc3a16e'
OWNER_CONTROL_SHA='ce5647f5bd1a0fd9a928960e8f81d477449f53b0c9255b362ed4e642dfb4c547'
CLOSE_SECONDS=1945
POST_RELEASE_SECONDS=450
SSH=['ssh','-o','BatchMode=yes','-o','StrictHostKeyChecking=yes','-o','ConnectTimeout=8','-o','ServerAliveInterval=10','-o','ServerAliveCountMax=3','nan@nans.lan']
def sha(p):
 with Path(p).open('rb') as f:return hashlib.file_digest(f,'sha256').hexdigest()
def read(p):
 p=Path(p);assert p.is_absolute() and p.resolve()==p and not any(x.is_symlink() for x in [p,*p.parents])
 s=p.lstat();assert stat.S_ISREG(s.st_mode) and s.st_nlink==1
 return json.loads(p.read_bytes())
def put(p,value):
 with p.open('x') as f:os.fchmod(f.fileno(),0o600);json.dump(value,f,indent=2);f.write('\n');f.flush();os.fsync(f.fileno())
def main():
 os.umask(0o077);assert FINAL_INPUTS_FROZEN is True,'T122 closer is not bound or admitted'
 close_began=time.monotonic();close_wall=time.time()
 parser=argparse.ArgumentParser();parser.add_argument('--binding',required=True);parser.add_argument('--binding-sha256',required=True)
 parser.add_argument('--helpers-manifest',required=True);parser.add_argument('--helpers-sha256',required=True);parser.add_argument('--not-started',action='store_true');args=parser.parse_args()
 assert sha(args.binding)==args.binding_sha256
 b=read(args.binding);bridge_source=Path(b['bridge']['path']);assert sha(bridge_source)==b['bridge']['sha256']
 spec=importlib.util.spec_from_file_location('t122_close_bridge_library',bridge_source);h=importlib.util.module_from_spec(spec);spec.loader.exec_module(h)
 binding,binding_raw,guest_input,products=h.load_binding(args.binding,args.binding_sha256)
 B=Path(binding['formal_base']);R=B.parent;started=not args.not_started
 assert R.parent==ROOT and R.name.startswith('runtime-r') and B.name=='formal'
 F=B/'normal-close-T122-r1';P=F/'private';assert not F.exists(),'normal close already started; inspect without replay'
 SOURCE=B/'frozen/T122-close-helpers';HELPERS_SHA=args.helpers_sha256
 assert Path(args.helpers_manifest)==B/'frozen/T122-close-helpers-manifest.json' and sha(args.helpers_manifest)==HELPERS_SHA
 helpers=read(args.helpers_manifest)
 expected={'pre-stop-guest-evidence.py','normal-core-stop.py','stop-controller-evidence.py','normal-btrfs-cleanup.py','btrfs-cleanup-export.py','physical-pre-stop-guard.py','release-once.py','final-inspection.py','physical-reports-export.py'}
 assert set(helpers['files'])==expected
 for name,row in helpers['files'].items():
  assert Path(row['path'])==SOURCE/name and sha(row['path'])==row['sha256']
 PRODUCTS_SHA=binding['product_manifest']['sha256']
 c=read(B/'owner-context.json');manifest=read(B/'adaptation-manifest-r1.json');ready=read(R/'ready.json');launch=read(R/'owner-launch-r2/result.json')
 owners=read(B/'T122-owner-adaptation-r1.json');bootstrap=read(B/'fresh-llng-bootstrap-summary-r1.json')
 admission=read(R/'pre-lease-host-admission-r2/result.json');baseline_binding=read(R/'owner-initial-baseline-binding-r2.json');holder=read(R/'session-r2/ready.json')
 assert c==read(binding['owner_context']['path']) and c['schema']=='anas.mail-runtime-owner-context/v1' and c['formal_root']==str(B) and c['provider']=='llng'
 assert re.fullmatch(r'anas-mail-lab-[a-f0-9]{12}',c['vm_id']);suffix=c['vm_id'].removeprefix('anas-mail-lab-')
 assert c['scope']==manifest['scope']=='/var/lib/anas-mail-go-test-'+suffix and c['inputs']==manifest['inputs']=='/opt/anas-mail-formal-'+suffix
 assert c['vm_id']==manifest['vm_id']==ready['lab']['identity']==owners['vm_id']==binding['vm_id']
 assert c['physical_scope']==manifest['physical_scope']==ready['lab']['root']==launch['root']==owners['physical_scope']
 assert c['hard_deadline_unix']==manifest['hard_deadline_unix']==ready['hold_until_unix']==owners['hard_deadline_unix'] and c['hard_deadline_utc']==manifest['hard_deadline_utc']==owners['hard_deadline_utc']==binding['hard_deadline_utc']
 assert c['guest_ssh']==c['physical_scope']+'/guest-ssh'
 assert ready['phase']=='ready' and ready['docker_ready'] is True and ready['baseline_fully_unchanged'] is True and ready['baseline_protected_unchanged'] is True
 assert ready['lab']['max_seconds']==14400 and ready['lab']['owner_pid']==launch['pid']==owners['owner_pid'] and launch['start_ticks']==owners['owner_start_ticks']
 assert launch['product_manifest_sha256']==PRODUCTS_SHA==owners['products_sha256'] and manifest['products']==products and products['schema_version']==39
 assert products['all_five_ELFs_normally_rebuilt'] is True and products['runtime_images_must_be_rebuilt'] is True and products['fresh_fixture_required'] is True
 assert owners['formal_adaptation_manifest_sha256']==sha(B/'adaptation-manifest-r1.json') and owners['launch_sha256']==sha(R/'owner-launch-r2/result.json') and owners['ready_sha256']==sha(R/'ready.json')
 assert owners['binding_sha256']==args.binding_sha256 and owners['helpers_manifest_sha256']==HELPERS_SHA
 assert c['formal_controller_sha256']==manifest['files']['formal-core.py']['adapted_sha256'] and c['core_sha256']==products['binaries']['anas']['sha256'] and c['mail_sha256']==products['binaries']['anas-mail']['sha256']
 assert bootstrap['passed'] is True and bootstrap['vm_id']==c['vm_id'] and bootstrap['normal_Core_bootstrap'] is True and bootstrap.get('remote_outcome_unconfirmed') is False and not bootstrap.get('owner_inspection_required')
 assert admission['passed'] is True and all(admission['cross_scope_acceptance_checks'].values()) and admission['new_owner_baseline_comparison_exclusions']==[]
 assert baseline_binding['all_bytes_equal'] is True and baseline_binding['full_fields_equal'] is True and baseline_binding['new_owner_initial_snapshot_sha256']==admission['snapshot_sha256']
 assert holder['remote']['scope']==c['physical_scope'] and holder['remote']['helper_sha256']==HOLDER_SHA
 assert baseline_binding['session_identity_sha256']==admission['session_after_snapshot']['identity_sha256']
 assert manifest['T122_case']=='checks' and owners['test_case']=='MAILMOD-T-122' and manifest['complete_T122_admission_remaining_seconds']==12590
 assert owners['files']['run-T122-owner-r1.py']['sha256']==binding['case_owner']['sha256'] and owners['files']['close-T122-runtime-r1.py']['sha256']==sha(__file__)==binding['scope_closer']['sha256']
 transport=B/'frozen/owned-browser-transport-r2.py';assert sha(transport)==h.TRANSPORT_SHA
 browser=h.module(transport,'t122_close_original_transport',h.TRANSPORT_SHA)
 owner_module=h.module(binding['case_owner']['path'],'t122_close_original_owner',binding['case_owner']['sha256']);assert owner_module.FINAL_INPUTS_FROZEN is True
 case_root=B/'owned-checks/t122-r1';case_path=case_root/'summary.json';bridge_root=B/'owned-checks/t122-r1-browser-handoff';bridge_path=bridge_root/'summary.json'
 dispatch_root=B/'owned-checks/t122-r1-dispatch';tools_root=B/'private/t122-tool-gates-checks-r1';export_root=B/'private/T122-case-export-r1'
 def absent(p):assert not os.path.lexists(p),'never-dispatched path exists'
 def local_unstarted():
  for p in [case_root,bridge_root,dispatch_root,tools_root,export_root]:absent(p)
  assert not (B/'owned-checks').exists() or not list((B/'owned-checks').glob('t122-*'))
  needles=[binding[k]['path'] for k in ['case_owner','bridge']]+[str(B/'frozen'/name) for name in ['mail-outbound-delivery-role-capture.mjs','mail-verification-checks-actual-observe.mjs']]+[binding['tools']['module']['path']]
  rows=subprocess.run(['ps','-axo','pid=,lstart=,command='],capture_output=True,text=True,timeout=10);assert rows.returncode==0
  matches=[x.split(None,1)[0] for x in rows.stdout.splitlines() if any(n in x for n in needles)]
  assert not matches,'actual case/bridge/capture argv remains'
  return {'no_initial_or_case_intent_or_output':True,'exact_local_capture_case_bridge_browser_matches':[],'empty_tool_report_not_used':True}
 owner=None;actual=None;bridge=None;local_roots=[];case_results=[]
 if started:
  owner=read(case_path)
  assert owner['schema']=='anas.mail-T122-sole-owner-case/v1' and owner['test_case']=='MAILMOD-T-122' and owner['vm_id']==c['vm_id'] and owner['attempt']=='r1'
  assert owner['normal_close_ready'] is True and owner['known_clean_terminal'] is True and owner['owner_inspection_required'] is False and owner['remote_outcome_unconfirmed'] is False
  assert owner['guest_job_launch_count']==owner['bridge_start_count']==1 and owner['signals_sent_to_case_or_bridge'] is False and owner['Core_or_guest_job_replayed'] is False
  assert owner['owner_sha256']==binding['case_owner']['sha256'] and owner['common_sha256']==binding['common']['sha256']
  assert owner['input_sha256']==binding['guest_input']['guest']['sha256'] and owner['guest_runner_sha256']==binding['guest_runner']['guest']['sha256']
  actual=owner['actual'];owner_module.known_case(actual,binding)
  assert owner['passed']==actual['actual']['case_passed'] and owner['private_export']['host_ACK_known'] is True and owner['private_export']['complete_original_guest_members_verified'] is True
  dispatch=owner_module.validate_dispatch(h,binding,browser,dispatch_root,owner)
  assert sha(bridge_path)==owner['bridge_summary_sha256'];bridge=read(bridge_path)
  owner_module.browser_terminal(h,binding,browser,bridge,bridge_root/'private')
  assert owner['bridge_exit_code']==0 and owner['exact_bridge_birth_gone'] is True
  born=read(case_root/'private/bridge-process-identity.json');assert born['source_sha256']==binding['bridge']['sha256']
  now=browser.birth(born['kernel_identity']['pid']);assert now is None or browser.identity(now)!=born['kernel_identity']
  assert set((B/'owned-checks').glob('t122-*'))=={case_root,bridge_root,dispatch_root},'another case attempt exists'
  local_roots=[case_root,bridge_root,dispatch_root,tools_root,export_root]
  case_results=[{'test_case':'MAILMOD-T-122','attempt':'r1','passed':owner['passed'],'known_terminal':True,'cleanup_confirmed':True,'owner_summary_sha256':sha(case_path),'bridge_summary_sha256':sha(bridge_path),'original_guest_failure_preserved':not owner['passed']}]
 else:
  local_unstarted()
  case_results=[{'test_case':'MAILMOD-T-122','attempt':'r1','passed':None,'execution':'NOT_EXECUTED','no_initial_or_case_started_proved':True,'PG_inventory_equality_claimed':False}]
 tunnel_path=B/'evidence/browser-tunnel-r1.json';tunnel_stop=B/'evidence/browser-tunnel-r1-stopped.json'
 tunnel_started=os.path.lexists(tunnel_path)
 if tunnel_started:
  tunnels=read(tunnel_path);assert tunnels['ok'] is True and tunnels['inner']['guest_instance']==c['vm_id'] and tunnels['inner']['hard_scope_deadline_utc']==c['hard_deadline_utc']
  absent(tunnel_stop);browser_inner=tunnels['inner']
 else:
  assert not started,'started case lacks actual tunnel'
  absent(tunnel_path);absent(tunnel_stop);browser_inner=None
 def check_unstarted_tunnel():
  if not tunnel_started:
   assert not started;local_unstarted();absent(tunnel_path);absent(tunnel_stop)
   for filename in ['browser-outer-ssh-r1.stdout','browser-outer-ssh-r1.stderr']:absent(B/'evidence'/filename)
   rows=subprocess.run(['ps','-axo','pid=,command='],capture_output=True,text=True,timeout=10);assert rows.returncode==0
   assert not any('ssh ' in line and ' -N ' in line and '127.0.0.1:10000:127.0.0.1:' in line and 'nan@nans.lan' in line for line in rows.stdout.splitlines()),'ambiguous forwarding process'
 tunnel_source=B/'browser-tunnel-stop-r1.py';assert sha(tunnel_source)==manifest['files'][tunnel_source.name]['adapted_sha256']
 C={**c,'owner_pid':launch['pid'],'owner_ticks':launch['start_ticks'],'holder_pid':holder['remote']['pid'],'holder_ticks':holder['remote']['start_ticks'],'owner_control_sha256':OWNER_CONTROL_SHA,'cleanup_sha256':manifest['files']['cleanup-formal-btrfs.py']['adapted_sha256'],'attempt':'r1','test_case':'MAILMOD-T-122','case_started':started,'tunnel_started':tunnel_started,'actual_job_result':actual,'actual_job':owner['guest_job_directory'] if started else '', 'actual_output':owner['guest_output'] if started else '', 'product_manifest_sha256':PRODUCTS_SHA,'guest_runner_sha256':binding['guest_runner']['guest']['sha256'] if started else None,'guest_input_sha256':binding['guest_input']['guest']['sha256'] if started else None,'guest_sources':guest_input['sources'] if started else None,'staged_files':[x['guest'] for x in binding['staged_files']] if started else [],'case_export_inventory_sha256':owner['private_export']['inventory_sha256'] if started else None,'browser_inner':browser_inner}
 remaining=c['hard_deadline_unix']-close_wall;assert remaining>CLOSE_SECONDS,'original1945 was unavailable at close entry'
 assert time.monotonic()<close_began+300,'read-only prelude exhausted original pre300'
 F.mkdir(mode=0o700);P.mkdir(mode=0o700)
 put(P/'actual-inputs.json',{'context':c,'owner_launch':launch,'holder':holder,'helpers_manifest_sha256':HELPERS_SHA,'formal_adaptation_sha256':sha(B/'adaptation-manifest-r1.json'),'T122_owner_adaptation_sha256':sha(B/'T122-owner-adaptation-r1.json'),'case_results':case_results,'runtime_parameters':C})
 summary={'schema':'anas.mail-T122-normal-closure/v1','vm_id':c['vm_id'],'physical_scope':c['physical_scope'],'original_hard_deadline_utc':c['hard_deadline_utc'],'source_sha256':sha(__file__),'helpers_manifest_sha256':HELPERS_SHA,'case_results':case_results,'no_case_result_rewritten':True,'normal_close_reserved_seconds':1945,'post_release_export_and_local_verification_reserved_seconds':450,'admission_remaining_seconds':remaining,'original_tunnel_reserve_seconds':60,'browser_tunnels_started':tunnel_started,'unused_tunnel_reserve_seconds':0 if tunnel_started else 60,'whole_T122_passed':None,'normal_steps':[],'completed':False,'owner_inspection_required':False,'runtime_unknown':False,'no_replay_or_forced_kill':True,'started_utc':datetime.datetime.now(datetime.timezone.utc).isoformat()}
 guest_command=SSH+[shlex.join([c['guest_ssh'],'sudo -n python3 -'])];host_command=SSH+['python3 -']
 def code(name):
  row=helpers['files'][name];p=Path(row['path']);assert sha(p)==row['sha256'];raw='C='+repr(C)+'\n'+p.read_text();ast.parse(raw)
  destination=P/name
  with destination.open('x') as f:os.fchmod(f.fileno(),0o600);f.write(raw)
  return raw.encode()
 def gate(seconds):assert c['hard_deadline_unix']-time.time()>seconds,'full remaining original stages unavailable; inspect without replay'
 def run(label,argv,body,timeout,archive=False):
  assert timeout>0 and not (P/(label+'.intent.json')).exists()
  put(P/(label+'.intent.json'),{'label':label,'started_utc':datetime.datetime.now(datetime.timezone.utc).isoformat(),'timeout_seconds':timeout,'operation_attempt':1,'remote_operation_replayed':False})
  outpath=P/(label+('.tar.gz' if archive else '.stdout'));began=time.monotonic()
  try:
   with outpath.open('xb') as out,(P/(label+'.stderr')).open('xb') as err:
    child=subprocess.run(argv,input=body,stdout=out,stderr=err,timeout=timeout)
  except subprocess.TimeoutExpired:
   summary['runtime_unknown']=True
   put(P/(label+'.result.json'),{'label':label,'timed_out':True,'result_unknown':True,'local_SSH_only_terminated':True,'remote_operation_replayed':False});raise
  record={'label':label,'exit_code':child.returncode,'elapsed_seconds':round(time.monotonic()-began,3),'timeout_seconds':timeout,'timed_out':False,'remote_operation_replayed':False}
  summary['normal_steps'].append(record);put(P/(label+'.result.json'),record)
  if child.returncode!=0:
   summary['runtime_unknown']=True
   raise RuntimeError('step did not confirm completion; inspect without replay')
  if archive:
   target=P/(label+'-extracted');target.mkdir(mode=0o700);names=set();rows=[];total=0
   with tarfile.open(outpath,'r:gz') as tf:
    for m in tf:
     rel=PurePosixPath(m.name);assert m.name not in names and not rel.is_absolute() and '..' not in rel.parts and (m.isfile() or m.isdir());names.add(m.name)
     q=target/rel
     if m.isdir():q.mkdir(mode=0o700,parents=True,exist_ok=True)
     else:
      q.parent.mkdir(mode=0o700,parents=True,exist_ok=True)
      with q.open('xb') as f,tf.extractfile(m) as stream:os.fchmod(f.fileno(),0o600);shutil.copyfileobj(stream,f)
      assert q.stat().st_size==m.size;total+=m.size;rows.append({'path':m.name,'bytes':m.size,'sha256':sha(q)})
   put(P/(label+'-sealed-members.json'),rows)
   record.update(archive=str(outpath),sha256=sha(outpath),bytes=outpath.stat().st_size,members=len(names),regular_files=len(rows),uncompressed_regular_bytes=total,private_extracted=str(target),full_member_bytes_verified=True)
  else:
   try:record['actual']=read(outpath)
   except BaseException:
    summary['runtime_unknown']=True;raise
  put(F/(label+'-summary.json'),record)
  print(json.dumps({'label':label,'exit_code':child.returncode,'elapsed_seconds':record['elapsed_seconds'],'evidence':str(F/(label+'-summary.json'))}),flush=True)
  return record
 try:
  pre_end=close_began+300
  local_members=[]
  if not started:put(P/'no-initial-or-case-local-proof.json',local_unstarted())
  for top in local_roots:
   assert top.resolve()==top and top.exists()
   for p in [top,*sorted(top.rglob('*'))] if top.is_dir() else [top]:
    assert not p.is_symlink() and p.resolve()==p
    s=p.lstat();assert stat.S_ISREG(s.st_mode) or stat.S_ISDIR(s.st_mode)
    if p.is_file():
     assert s.st_nlink==1 and s.st_uid==os.getuid() and s.st_mode&0o077==0
     local_members.append({'path':str(p),'sha256':sha(p),'bytes':s.st_size})
  check_unstarted_tunnel()
  put(P/'local-case-and-bridge-sealed-members.json',local_members)
  guard=run('physical-pre-stop-guard',host_command,code('physical-pre-stop-guard.py'),min(30,pre_end-time.monotonic()))
  assert guard['actual']['owner_current'] is True and guard['actual']['exact_owned_browser_tunnel_current']==tunnel_started and guard['actual']['browser_tunnel_never_started_verified']==(not tunnel_started)
  pre=run('pre-stop-complete-evidence',guest_command,code('pre-stop-guest-evidence.py'),pre_end-time.monotonic(),True)
  observed=read(Path(pre['private_extracted'])/Path(c['inputs']).relative_to('/')/'normal-t122-pre-stop-r1/result.json')
  assert observed['passed'] is True and observed['vm_id']==c['vm_id'] and observed['case_started']==started and observed['case_passed']==(owner['passed'] if started else None)
  assert observed['exact_owned_host_processes_remaining']==[] and observed['all_original_job_and_management_births_ended'] is True
  if started:assert observed['actual_case_restored_and_terminal'] is True and observed['original_three_browser_jobs_verified'] is True
  else:assert observed['no_initial_or_case_started_proved'] is True and observed['actual_case_restored_and_terminal'] is None and observed['PG_inventory_equality_claimed'] is False
  summary['sealed_pre_stop_archive_sha256']=pre['sha256'];summary['sealed_actual_case_summary_sha256']=observed['actual_summary_sha256']
  gate(1645)
  stop=run('normal-core-stop-once',guest_command,code('normal-core-stop.py'),240)
  assert stop['actual']['exit_code']==0 and stop['actual']['normal_Core_stop']['ok'] is True and stop['actual']['normal_Core_stop']['phase']=='stop'
  gate(1405)
  stop_export=run('stop-controller-before-unmount',guest_command,code('stop-controller-evidence.py'),300,True)
  sealed_stop=read(Path(stop_export['private_extracted'])/Path(c['inputs']).relative_to('/')/'normal-final-core-stop-r1/result.json')
  assert sealed_stop==stop['actual']
  gate(1105)
  cleanup=run('normal-btrfs-cleanup',guest_command,code('normal-btrfs-cleanup.py'),300)
  assert cleanup['actual']['cleanup']['success'] is True
  gate(805)
  run('btrfs-cleanup-evidence',guest_command,code('btrfs-cleanup-export.py'),300,True)
  gate(505)
  if tunnel_started:
   tunnel=run('normal-browser-tunnel-stop',['python3',str(tunnel_source)],None,60)
   assert tunnel['actual']['inner']['ok'] is True
  else:
   check_unstarted_tunnel();put(F/'browser-tunnel-never-started.json',{'started':False,'stop_executed':False,'original_60_seconds_preserved_unused':True})
  check_unstarted_tunnel()
  release=run('owner-release-once',host_command,code('release-once.py'),30)
  began=time.monotonic();time.sleep(55)
  wait={'label':'original-wait-55','elapsed_seconds':time.monotonic()-began};summary['normal_steps'].append(wait);put(F/'wait55.json',wait)
  check_unstarted_tunnel()
  final=run('complete-host-baseline',host_command,code('final-inspection.py'),60)
  assert final['actual']['baseline']['full_baseline_equal'] and final['actual']['baseline']['protected_unchanged'] and final['actual']['owner_identity_gone']
  assert time.monotonic()-close_began<=CLOSE_SECONDS,'original whole1945 close window exceeded'
  post_end=time.monotonic()+450
  local_identity=read(R/'session-r2/private/local-SSH-identity.json');local_result=read(R/'session-r2/transport-result.json')
  assert local_result['exit_code']==0 and local_result['signals_sent'] is False and local_result['process_replayed'] is False and local_result['original_SSH_identity']==local_identity
  assert local_identity==holder['local_SSH']
  observed=subprocess.run(['ps','-p',str(local_identity['pid']),'-o','lstart='],capture_output=True,text=True,timeout=5)
  assert observed.returncode!=0 or observed.stdout.strip()!=local_identity['ps_lstart']
  summary.update(bounded_session_transport_exit_code=0,exact_local_SSH_identity_gone=True,baseline_verified_utc=datetime.datetime.now(datetime.timezone.utc).isoformat())
  check_unstarted_tunnel()
  run('physical-reports-after-proven-stop',host_command,code('physical-reports-export.py'),300,True)
  assert time.monotonic()<=post_end,'post-release export/local verification exceeded its separate reserve'
  summary.update(completed=True,normal_Core_stop_once=True,stop_controller_exported_before_unmount=True,normal_VM_shutdown=True,full_host_baseline_equal=True,protected_host_baseline_equal=True,owner_identity_gone=True,finished_utc=datetime.datetime.now(datetime.timezone.utc).isoformat())
 except BaseException as error:
  summary.update(owner_inspection_required=True,error_type=type(error).__name__,stopped_after_recorded_steps=True)
 finally:put(F/'completion.json',summary)
 print(json.dumps({'completion':str(F/'completion.json'),'sha256':sha(F/'completion.json'),'completed':summary['completed'],'owner_inspection_required':summary['owner_inspection_required']}),flush=True)
 return 0 if summary['completed'] else 1
if __name__=='__main__':raise SystemExit(main())
