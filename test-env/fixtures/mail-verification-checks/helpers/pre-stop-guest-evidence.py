"""Exact T122 original evidence only; no SQL, API, queue, browser or replay."""
from pathlib import Path
import hashlib,json,os,re,stat,sys,tarfile
os.umask(0o077)
assert os.geteuid()==0 and Path('/sys/firmware/qemu_fw_cfg').is_dir()
assert Path('/var/lib/cloud/data/instance-id').read_text().strip()==C['vm_id']
scope=Path(C['scope']);inputs=Path(C['inputs']);started=C['case_started']
assert type(started) is bool and C['attempt']=='r1' and C['test_case']=='MAILMOD-T-122'
assert scope==Path('/var/lib/anas-mail-go-test-'+C['vm_id'].removeprefix('anas-mail-lab-'))
assert inputs==Path('/opt/anas-mail-formal-'+C['vm_id'].removeprefix('anas-mail-lab-'))

def regular(p,private=True):
 assert p.is_absolute() and p.resolve()==p and not any(q.is_symlink() for q in [p,*p.parents])
 s=p.lstat();assert stat.S_ISREG(s.st_mode) and s.st_uid==0 and s.st_nlink==1
 if private:assert stat.S_IMODE(s.st_mode)==0o600
 b=p.read_bytes();z=p.lstat()
 assert (s.st_dev,s.st_ino,s.st_size,s.st_mtime_ns,s.st_ctime_ns)==(z.st_dev,z.st_ino,z.st_size,z.st_mtime_ns,z.st_ctime_ns)
 return b

def read(p):return json.loads(regular(p))
def sha(p,private=True):return hashlib.sha256(regular(p,private)).hexdigest()
def put(p,value):
 with p.open('x') as f:os.fchmod(f.fileno(),0o600);json.dump(value,f,indent=2);f.write('\n');f.flush();os.fsync(f.fileno())
def ended(row):
 assert type(row['pid']) is int and row['pid']>1 and re.fullmatch(r'[0-9]+',row['starttime'])
 try:
  v=(Path('/proc')/str(row['pid'])/'stat').read_text().rsplit(')',1)[1].split()
  return v[19]!=row['starttime'] or v[0]=='Z'
 except FileNotFoundError:return True

def one(journal,suffix):
 matches=sorted(journal.glob('*-'+suffix+'.json'));assert len(matches)==1
 return read(matches[0])

fixture=Path(C['formal_fixture']);assert sha(fixture)==C['formal_fixture_sha256'];cfg=read(fixture)
assert cfg['vm_id']==C['vm_id'] and cfg['scope']==str(scope) and cfg['provider']=='llng'
assert cfg['workspace']==str(scope/'formal-r1/llng/workspace') and cfg['prefix']=='mfl'+C['vm_id'].removeprefix('anas-mail-lab-')[:6]+'_'
assert cfg['core_sha256']==C['core_sha256'] and cfg['mail_sha256']==C['mail_sha256']
job=scope/'t122-owner-r1';case=scope/'cui/r1';stage=inputs/'t122-runner-r1';export=inputs/'t122-case-export-r1'
for root,pattern,allowed in [(scope,'t122-owner-*',{job} if started else set()),(scope/'cui','*',{case} if started else set()),(inputs,'t122-runner-*',{stage} if started else set()),(inputs,'t122-case-export-*',{export} if started else set())]:
 assert (set(root.glob(pattern)) if root.exists() else set())==allowed,'another or partial T122 attempt omitted'
for old in ['r098','r106','r107','r112','r113','r114','r115','r116','r119','r120']:
 assert not (scope/old).exists(),'another case component exists in this scope'
identities={};commands=[];actual=None;case_roots=[];daemon=None
if started:
 assert C['actual_job']==str(job) and C['actual_output']==str(case)
 assert read(job/'exit.json')['exit_code']==0 and read(job/'stdout')==C['actual_job_result']
 identities={name:read(job/(name+'-identity.json')) for name in ['driver','operation','runner']}
 assert all(ended(row) for row in identities.values()) and identities['runner']==C['actual_job_result']['exact_runner_identity']
 actual=read(case/'summary.json');assert actual==C['actual_job_result']['actual']
 assert actual['schema']=='anas.mail-T122-case-result/v1' and actual['case_id']=='MAILMOD-T-122'
 assert actual['input_sha256']==C['guest_input_sha256'] and type(actual['case_passed']) is bool
 assert C['actual_job_result']['runner_exit_code']==(0 if actual['case_passed'] else 1)
 assert actual['case_status']==('PASS' if actual['case_passed'] else 'FAIL')
 assert actual['normal_configuration_restored'] is True and actual['Full_daemon_stopped'] is True
 assert actual['browser_known_clean_terminal'] is True and actual['inspection_required'] is False and actual['scope_closed'] is False
 assert sha(stage/'server-mail-verification-checks-e2e.py')==C['guest_runner_sha256']
 assert sha(stage/'input.json')==C['guest_input_sha256']
 v=read(stage/'input.json');assert v['vm_id']==C['vm_id'] and v['scope']==str(scope) and v['workspace']==cfg['workspace']
 assert v['products']['sha256']==C['product_manifest_sha256'] and v['sources']==C['guest_sources']
 assert sorted(p.name for p in stage.iterdir())==sorted(Path(row['path']).name for row in C['staged_files'])
 for row in C['staged_files']:
  p=Path(row['path']);assert p.parent==stage and len(regular(p))==row['bytes'] and sha(p)==row['sha256']
 journal=case/'private/journal';full=case/'private/full'
 assert not list(journal.glob('*-outcome-unknown.json'))
 assert one(journal,'normal-restoration')=={'original_config':True,'original_Secret_unset':True,'normal_apply_health':True,'queue_empty':True}
 locked=one(journal,'full-locked-birth');stopped=one(journal,'full-stopped');daemon=locked
 assert stopped['identity']==locked and stopped['normal_stop'] is True and stopped['original_child_returncode'] in (0,-15) and ended(locked)
 assert locked['exe']==str(inputs/'bin/anasd')
 spawn=one(journal,'full-spawn-intent');assert spawn['argv']==[str(inputs/'bin/anasd'),'--config',str(full/'anasd.json')]
 assert locked['cmdline_sha256']==hashlib.sha256(b'\0'.join(os.fsencode(x) for x in spawn['argv'])+b'\0').hexdigest()
 intents=[read(p) for p in sorted(journal.glob('*-command-intent.json'))]
 births=[read(p) for p in sorted(journal.glob('*-command-birth.json'))]
 results=[read(p) for p in sorted(journal.glob('*-command-result.json'))]
 assert len(intents)==len(births)==len(results) and len({x['label'] for x in intents})==len(intents)
 assert [x['label'] for x in intents]==[x['label'] for x in births]==[x['label'] for x in results]
 for intent,birth,result in zip(intents,births,results):
  assert ended(birth['identity']) and result['original_child_terminal'] is True
  assert result['elapsed_seconds']<=intent['timeout']+intent['original_tail'] and intent['original_tail']==15
  if intent['mutation']:assert result['returncode']==0
  commands.append({'label':intent['label'],'identity':birth['identity'],'original_returncode':result['returncode']})
 queue=[x for x in results if x['label']=='after-restore-queue'];assert len(queue)==1 and queue[0]['returncode']==0
 assert not regular(full/'after-restore-queue.stdout').strip()
 http_intents=[read(p) for p in sorted(journal.glob('*-http-intent.json'))]
 http_results={x['request_id']:x for x in [read(p) for p in sorted(journal.glob('*-http-result.json'))]}
 not_sent={x['request_id'] for x in [read(p) for p in sorted(journal.glob('*-http-not-dispatched.json'))] if x['actual_dispatches']==0}
 for intent in http_intents:
  if intent['method']!='GET':
   assert intent['request_id'] in http_results or intent['request_id'] in not_sent
   if intent['request_id'] in http_results:
    reply=http_results[intent['request_id']];assert reply['response_validated'] is True and reply['actual_dispatches']==1 and reply['elapsed_seconds']<=120
 request=read(case/'browser-request.json');response=read(case/'browser-response.json')
 assert request['input_sha256']==C['guest_input_sha256'] and response['request_sha256']==sha(case/'browser-request.json')
 assert response['input_sha256']==request['input_sha256'] and response['nonce']==request['nonce'] and response['vm_id']==C['vm_id']
 assert [x['label'] for x in response['jobs']]==['ordinary-capture','administrator-capture','actual-checks']
 for index,bundle in enumerate(response['jobs']):
  assert bundle['source_sha256']==v['sources']['capture' if index<2 else 'observer']['sha256']
  for key in ['process_result','owned_initial','owned_final','stdout','stderr']:
   row=bundle[key];p=Path(row['path']);assert p.is_relative_to(case/'private/browser-copy') and sha(p)==row['sha256'] and len(regular(p))==row['bytes']
  result=read(Path(bundle['process_result']['path']));initial=read(Path(bundle['owned_initial']['path']));final=read(Path(bundle['owned_final']['path']))
  assert result['timed_out'] is False and result['owned_descendants_stopped'] is True and result['observation_error'] is None and result['cleanup_error'] is None
  assert initial['initial_observation_error'] is None and final['unresolved_user_changes']==[] and final['identities']
  assert any(x['pid']==initial['root_pid'] for x in final['identities'])
  assert result['exit_code']==0 if index<2 else result['exit_code'] in (0,1)
 evidence=response['evidence'];assert sha(Path(evidence['path']))==evidence['sha256']
 original=read(Path(evidence['path']));assert original['unknown_write'] is False and original['draft']['state'] in ['unchanged','restored']
 assert (read(Path(response['jobs'][2]['process_result']['path']))['exit_code']==0)==(original['outcome']=='PASS')
 inventory=read(export/'inventory.json');ack=read(export/'host-ACK.json')
 assert ack=={'inventory_sha256':sha(export/'inventory.json'),'complete_member_comparison':True}
 assert ack['inventory_sha256']==C['case_export_inventory_sha256']
 for row in inventory['files']:
  p=Path('/')/row['path'];assert p.is_relative_to(case) or p.is_relative_to(job) or p.is_relative_to(stage)
  assert len(regular(p))==row['bytes'] and sha(p)==row['sha256']
 case_roots=[case,job,stage,export]
else:
 assert C['actual_job_result'] is None and not C['actual_job'] and not C['actual_output']
 assert not C['staged_files'] and C['guest_sources'] is None
paths=[job/'driver.py',job/'operation.py',stage/'server-mail-verification-checks-e2e.py',inputs/'bin/anasd',inputs/'bin/anas']
found=[]
for p in Path('/proc').iterdir():
 if not p.name.isdigit():continue
 try:
  args=(p/'cmdline').read_bytes().split(b'\0');row=(p/'stat').read_text().rsplit(')',1)[1].split()
  if row[0]!='Z' and (any(os.fsencode(x) in args for x in paths) or any(b'server-mail-verification-checks-e2e.py' in x for x in args)):
   found.append({'pid':int(p.name),'start_ticks':row[19]})
 except (FileNotFoundError,ProcessLookupError):pass
assert not found,'exact original Core/daemon/case command remains live'
proof=inputs/'normal-t122-pre-stop-r1';proof.mkdir(mode=0o700)
put(proof/'intent.json',{'read_only':True,'vm_id':C['vm_id'],'attempt':'r1','test_case':'MAILMOD-T-122','case_started':started,'replayed':False})
put(proof/'job-identities.json',identities);put(proof/'original-command-births.json',commands);put(proof/'original-Full-birth.json',daemon)
put(proof/'result.json',{'schema':'anas.mail-T122-pre-stop-readonly/v1','passed':True,'vm_id':C['vm_id'],
 'test_case':'MAILMOD-T-122','attempt':'r1','case_started':started,'case_passed':actual['case_passed'] if started else None,
 'actual_summary_sha256':sha(case/'summary.json') if started else None,'actual_case_restored_and_terminal':True if started else None,
 'no_initial_or_case_started_proved':not started,'all_original_job_and_management_births_ended':True,
 'original_three_browser_jobs_verified':True if started else None,'exact_owned_host_processes_remaining':[],
 'no_new_API_or_SQL_or_queue_action':True,'no_result_rewritten':True,'PG_inventory_equality_claimed':False})
roots=case_roots+[proof,fixture,inputs/'formal-core.py',inputs/'evidence',scope/'formal-r1/llng/controller-state.json',scope/'formal-r1/llng/evidence']
seen=set()
with tarfile.open(fileobj=sys.stdout.buffer,mode='w|gz') as archive:
 for top in roots:
  assert top.resolve()==top and top.exists()
  for p in [top,*sorted(top.rglob('*'))] if top.is_dir() else [top]:
   assert p.resolve()==p and not p.is_symlink();s=p.lstat();assert stat.S_ISREG(s.st_mode) or stat.S_ISDIR(s.st_mode)
   name=p.relative_to('/').as_posix();assert name not in seen;seen.add(name);archive.add(p,arcname=name,recursive=False)
