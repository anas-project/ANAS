"""Fixed T118/T122 Mac tool checks. Imported only by a separately frozen owner.

No browser, network, product mutation, signal, or retry is performed here. A read worker
that does not return a full terminal result is retained for sole-owner inspection.
"""
# TEST_CASES: MAILMOD-T-118 MAILMOD-T-122
from pathlib import Path
import copy,datetime,hashlib,json,os,re,stat,subprocess,sys,time
TOOLS_SHA='b0c24b9c4c520a7c04400b8d8f8ae5524c4bb4d0b5c65f0fe315f6d4b1e94d92'
TOTAL_NS=30_000_000_000
NODE='/Users/whl/.asdf/installs/nodejs/22.14.0/bin/node'
PYTHON='/opt/homebrew/Cellar/python@3.15/3.15.2/Frameworks/Python.framework/Versions/3.15/bin/python3.15'
CHROME='/Users/whl/Documents/anas/test-env/reports/mail-acceptance-final-20261115-r1/control/immutable-browser-tool-cache-r2/GoogleChrome.app/Contents/MacOS/Google Chrome'
REPO=Path('/Users/whl/Documents/anas')
ROOT=REPO/'test-env/reports/mail-acceptance-final-20261115-r1'
SOURCES={'initial-native':('mail-restore-replay-llng.mjs','791e97c5c0623f25c6d13932f38ff3d907f736bbec23626fd4dafe1776fb1e51'),
 'capture':('mail-outbound-delivery-role-capture.mjs','fcd9a30cefb915319e4f44602887cc053f50771b6f719e55ecfb084ff4857f07'),
 'observer':('mail-outbound-delivery-actual-observe.mjs','bdddb60dc71c6f28ffb66ef5dfa4807e7ccb3757f80539115a0da3156657f19c')}
PHASES={'native-facts-and-access':[('owner-final',True),('peer-denied',True),('admin-denied',True),('owner-disabled',False)],
 'restart-unknown':[('owner-pending',True),('owner-after-restart',True),('owner-final',True)],'unread-after-restart':[('owner-final',True)]}
LETTERS={'native-facts-and-access':'a','restart-unknown':'b','unread-after-restart':'c'}
T122_JOBS=[('ordinary-capture','mail-outbound-delivery-role-capture.mjs','fcd9a30cefb915319e4f44602887cc053f50771b6f719e55ecfb084ff4857f07'),('administrator-capture','mail-outbound-delivery-role-capture.mjs','fcd9a30cefb915319e4f44602887cc053f50771b6f719e55ecfb084ff4857f07'),('actual-checks','mail-verification-checks-actual-observe.mjs','cb5798c16bd5e8eb2c10063f3ff505148bef50ba8f1759202843adfef78a1e95')]
WORKER_CODE="import hashlib,runpy,sys;from pathlib import Path;p=Path(sys.argv[1]);assert hashlib.sha256(p.read_bytes()).hexdigest()==sys.argv[2];m=runpy.run_path(str(p));raise SystemExit(m['worker'](Path(sys.argv[3])))"
class ToolGateError(RuntimeError):pass

def need(ok,reason):
 if not ok:raise ToolGateError(reason)
def bounded(deadline):need(time.monotonic_ns()<deadline,'tool-verification-budget-exhausted')
def canonical(p):
 p=Path(p);need(p.is_absolute() and p.resolve()==p and not any(q.is_symlink() for q in [p,*p.parents]),'noncanonical-input');return p

def raw(p,deadline,private=False,tool=False):
 bounded(deadline);p=canonical(p);before=p.lstat()
 need(stat.S_ISREG(before.st_mode) and (tool or before.st_nlink==1),'input-type')
 if private:need(before.st_uid==os.getuid() and stat.S_IMODE(before.st_mode)==0o600,'private-input-mode')
 limit=1024*1024 if private else 128*1024*1024
 need(before.st_size<=limit,'input-size');chunks=[]
 with p.open('rb') as stream:
  while True:
   bounded(deadline);part=stream.read(1024*1024);bounded(deadline)
   if not part:break
   chunks.append(part)
 after=p.lstat();fields=lambda s:(s.st_dev,s.st_ino,s.st_size,s.st_mtime_ns,s.st_ctime_ns,s.st_mode,s.st_uid,s.st_gid,s.st_nlink)
 need(fields(before)==fields(after),'input-changed-during-read');return b''.join(chunks)

def digest(p,deadline):
 bounded(deadline);p=Path(p);before=p.lstat();need(stat.S_ISREG(before.st_mode),'tool-file-type');h=hashlib.sha256()
 with p.open('rb') as stream:
  while True:
   bounded(deadline);part=stream.read(1024*1024);bounded(deadline)
   if not part:break
   h.update(part)
 after=p.lstat();fields=lambda s:(s.st_dev,s.st_ino,s.st_size,s.st_mtime_ns,s.st_ctime_ns,s.st_mode,s.st_uid,s.st_gid,s.st_nlink)
 need(fields(before)==fields(after),'tool-file-changed');return h.hexdigest(),before.st_size

def ref_check(row,deadline,tool=False):
 need(set(row)=={'path','sha256','bytes'},'file-reference-keys');p=canonical(row['path']);s=p.lstat()
 need(stat.S_ISREG(s.st_mode) and (tool or s.st_nlink==1),'file-reference-type')
 actual,size=digest(p,deadline);need(actual==row['sha256'] and size==row['bytes'],'file-reference-drift')

def inventory(root,deadline):
 root=canonical(root);need(root.is_dir(),'tool-tree-root');rows=[]
 for p in sorted(root.rglob('*'),key=lambda p:p.relative_to(root).as_posix()):
  bounded(deadline);s=p.lstat();row={'path':p.relative_to(root).as_posix(),'mode':format(stat.S_IMODE(s.st_mode),'04o')}
  if stat.S_ISLNK(s.st_mode):row.update(kind='symlink',target=os.readlink(p),resolved_relative_path=p.resolve(strict=True).relative_to(root).as_posix())
  elif stat.S_ISDIR(s.st_mode):row.update(kind='directory')
  else:
   sha,size=digest(p,deadline);row.update(kind='file',sha256=sha,bytes=size)
  rows.append(row)
 bounded(deadline);return rows

def resolution_alias(row,deadline):
 bounded(deadline);link=REPO/'node_modules/node_modules';target=REPO/'node_modules'
 need(row=={'path':str(link),'kind':'symlink','rawtarget':str(target),'canonical_target':str(target),'mode':'0755','uid':os.getuid(),'nlink':1},'package-resolution-alias-binding')
 canonical(target);bounded(deadline);before=link.lstat();bounded(deadline);raw_before=os.readlink(link);bounded(deadline)
 need(stat.S_ISLNK(before.st_mode) and format(stat.S_IMODE(before.st_mode),'04o')==row['mode'] and before.st_uid==row['uid'] and before.st_nlink==row['nlink'],'package-resolution-alias-type')
 need(raw_before==row['rawtarget'] and link.resolve(strict=True)==target,'package-resolution-alias-target');bounded(deadline)
 raw_after=os.readlink(link);bounded(deadline);after=link.lstat();bounded(deadline)
 fields=lambda s:(s.st_dev,s.st_ino,s.st_size,s.st_mtime_ns,s.st_ctime_ns,s.st_mode,s.st_uid,s.st_gid,s.st_nlink)
 need(fields(before)==fields(after) and raw_before==raw_after,'package-resolution-alias-changed')
 return fields(after),raw_after

def resolution(start,name,expected,deadline,alias):
 for parent in [Path(start),*Path(start).parents]:
  bounded(deadline);candidate=parent/'node_modules'/name
  if os.path.lexists(candidate):
   link=REPO/'node_modules/node_modules'
   if candidate.parent==link and name in ('playwright','playwright-core'):
    before=resolution_alias(alias,deadline);need(Path(expected)==REPO/'node_modules'/name,'package-resolution-shadow')
    bounded(deadline);resolved=canonical(candidate.resolve(strict=True));bounded(deadline)
    for component in [candidate,*candidate.parents]:
     bounded(deadline);need(component==link or not component.is_symlink(),'noncanonical-input')
    need(resolved==Path(expected),'package-resolution-shadow')
    need(resolution_alias(alias,deadline)==before,'package-resolution-alias-changed')
   else:need(canonical(candidate)==Path(expected),'package-resolution-shadow')
   return
 raise ToolGateError('package-resolution-absent')

def labels(subcase,test_case='MAILMOD-T-118'):
 if test_case=='MAILMOD-T-122':
  need(subcase=='checks','T122-fixed-subcase');return [row[0] for row in T122_JOBS]
 need(test_case=='MAILMOD-T-118' and subcase in PHASES,'fixed-test-case-and-subcase');return ['initial-native']+[label for phase,fresh in PHASES[subcase] for label in ([phase+'-capture'] if fresh else [])+[phase+'-observer']]

def source_for(ctx,index):
 label=labels(ctx['subcase'],ctx['test_case'])[index]
 if ctx['test_case']=='MAILMOD-T-122':return T122_JOBS[index][1:]
 return SOURCES['initial-native' if index==0 else label.rsplit('-',1)[1]]

def evidence_folder(ctx):
 name=('t118-tool-gates-'+LETTERS[ctx['subcase']] if ctx['test_case']=='MAILMOD-T-118' else 't122-tool-gates-checks')+'-'+ctx['attempt']
 return Path(ctx['formal_base'])/'private'/name

def context(base,c,subcase,attempt,test_case='MAILMOD-T-118'):
 base=canonical(base);need(base.parent.parent==ROOT and re.fullmatch(r'runtime-r[1-9][0-9]*',base.parent.name) and base.name=='formal','formal-root')
 need(re.fullmatch(r'anas-mail-lab-[a-f0-9]{12}',c['vm_id']) and c['scope']=='/var/lib/anas-mail-go-test-'+c['vm_id'].removeprefix('anas-mail-lab-'),'scope')
 need(c['formal_root']==str(base) and re.fullmatch(r'r[1-9][0-9]{0,2}',attempt),'actual-context');labels(subcase,test_case)
 need(Path(sys.executable).resolve()==Path(PYTHON) and not any(os.environ.get(k) for k in ['NODE_OPTIONS','NODE_PATH','PYTHONPATH','PYTHONSTARTUP']),'fixed-interpreter-environment')
 return {'test_case':test_case,'formal_base':str(base),'vm_id':c['vm_id'],'scope':c['scope'],'subcase':subcase,'attempt':attempt,'hard_deadline_utc':c['hard_deadline_utc']}

def put(path,value):
 with path.open('x') as f:os.fchmod(f.fileno(),0o600);json.dump(value,f,sort_keys=True);f.write('\n');f.flush();os.fsync(f.fileno())

def private_json(path):
 path=canonical(path);before=path.lstat();need(stat.S_ISREG(before.st_mode) and before.st_nlink==1 and before.st_uid==os.getuid() and stat.S_IMODE(before.st_mode)==0o600 and before.st_size<=1024*1024,'private-receipt-type');data=path.read_bytes();after=path.lstat()
 fields=lambda st:(st.st_dev,st.st_ino,st.st_size,st.st_mtime_ns,st.st_ctime_ns,st.st_mode,st.st_uid,st.st_gid,st.st_nlink)
 need(fields(before)==fields(after),'private-receipt-changed');return json.loads(data)

def worker(request):
 request_digest=None
 try:
  request=canonical(request);request_bytes=request.read_bytes();request_digest=hashlib.sha256(request_bytes).hexdigest();q=json.loads(request_bytes);deadline=q['deadline_monotonic_ns']
  need(set(q)=={'schema','context','label','index','source','module','manifest','used_before_ns','began_monotonic_ns','deadline_monotonic_ns'},'request-keys')
  need(q['schema']=='anas.mail-browser-tool-read-request/v1' and type(q['used_before_ns']) is int and 0<=q['used_before_ns']<TOTAL_NS,'request-budget')
  need(deadline==q['began_monotonic_ns']+TOTAL_NS-q['used_before_ns'],'request-deadline');bounded(deadline)
  ctx=q['context'];base=canonical(ctx['formal_base']);need(set(ctx)=={'test_case','formal_base','vm_id','scope','subcase','attempt','hard_deadline_utc'},'context-keys');need(ctx==context(base,dict(formal_root=str(base),vm_id=ctx['vm_id'],scope=ctx['scope'],hard_deadline_utc=ctx['hard_deadline_utc']),ctx['subcase'],ctx['attempt'],ctx['test_case']),'fixed-worker-context');need(request.parent==evidence_folder(ctx),'request-path')
  need(type(q['index']) is int and 0<=q['index']<len(labels(ctx['subcase'],ctx['test_case'])) and q['label']==labels(ctx['subcase'],ctx['test_case'])[q['index']] and request.name=='gate-'+str(q['index'])+'-request.json','request-sequence')
  need(raw(request,deadline,private=True)==request_bytes,'request-drift')
  need(q['module']['path']==str(base/'frozen/mail-outbound-browser-tools.py'),'module-path');ref_check(q['module'],deadline)
  need(q['manifest']['path']==str(base/'frozen/T118-browser-tools-inputs.json') and q['manifest']['sha256']==TOOLS_SHA,'tool-manifest-binding');ref_check(q['manifest'],deadline)
  tools=json.loads(raw(q['manifest']['path'],deadline))
  need(tools['node']['path']==NODE and tools['chrome_executable']['path']==CHROME and tools['python_invoker']['resolved']['path']==PYTHON,'fixed-tool-paths')
  need(Path(sys.executable).resolve()==Path(PYTHON) and Path(tools['python_invoker']['requested_path']).resolve()==Path(PYTHON),'resolved-python')
  need(not any(os.environ.get(k) for k in ['NODE_OPTIONS','NODE_PATH','PYTHONPATH','PYTHONSTARTUP']),'tool-environment')
  for row in [tools['node'],tools['chrome_executable'],tools['python_invoker']['resolved']]:ref_check(row,deadline,tool=True)
  expected_roots={str(Path(CHROME).parents[2]),str(REPO/'node_modules/@playwright/test'),str(REPO/'node_modules/playwright'),str(REPO/'node_modules/playwright-core')}
  need(set(tools['trees'])==expected_roots,'exact-four-tool-trees')
  alias=tools['package_resolution_alias'];alias_before=resolution_alias(alias,deadline)
  for root,rows in tools['trees'].items():need(inventory(root,deadline)==sorted(rows,key=lambda row:row['path']),'full-tool-tree-drift')
  name,wanted=source_for(ctx,q['index'])
  need(q['source']['path']==str(base/'frozen'/name) and q['source']['sha256']==wanted,'fixed-browser-source');ref_check(q['source'],deadline)
  resolution(Path(q['source']['path']).parent,'@playwright/test',REPO/'node_modules/@playwright/test',deadline,alias)
  resolution(REPO/'node_modules/@playwright/test','playwright',REPO/'node_modules/playwright',deadline,alias)
  resolution(REPO/'node_modules/playwright','playwright-core',REPO/'node_modules/playwright-core',deadline,alias)
  need(resolution_alias(alias,deadline)==alias_before,'package-resolution-alias-changed')
  bounded(deadline)
  result={'schema':'anas.mail-browser-tool-read-result/v1','request_sha256':request_digest,'label':q['label'],'index':q['index'],'complete':True,'manifest_sha256':TOOLS_SHA,'module_sha256':q['module']['sha256'],'source_sha256':wanted,'finished_monotonic_ns':time.monotonic_ns(),'checked_utc':datetime.datetime.now(datetime.timezone.utc).isoformat()}
  bounded(deadline);print(json.dumps(result),flush=True);return 0
 except BaseException as error:
  print(json.dumps({'schema':'anas.mail-browser-tool-read-failure/v1','complete':False,'request_sha256':request_digest,'error_type':type(error).__name__ if type(error).__name__ in ['ToolGateError','OSError','FileNotFoundError','PermissionError','TimeoutError','ValueError'] else 'other'}),flush=True);return 1

class Budget:
 def __init__(self,base,ctx,transport,module_sha,prefix=None,preparation_began_ns=None):
  preparation_began=time.monotonic_ns() if preparation_began_ns is None else preparation_began_ns;need(type(preparation_began) is int and preparation_began<=time.monotonic_ns(),'actual-preparation-clock');self.base=canonical(base);self.ctx=ctx;self.transport=transport;self.module_sha=module_sha
  need(ctx==context(self.base,dict(formal_root=str(self.base),vm_id=ctx['vm_id'],scope=ctx['scope'],hard_deadline_utc=ctx['hard_deadline_utc']),ctx['subcase'],ctx['attempt'],ctx['test_case']),'budget-context');self.folder=evidence_folder(ctx);self.records=[];self.preparations=[];self.used=0;self.failed=False
  need(Path(__file__).resolve()==self.base/'frozen/mail-outbound-browser-tools.py' and hashlib.sha256(Path(__file__).read_bytes()).hexdigest()==module_sha,'loaded-tool-module')
  need(Path(sys.executable).resolve()==Path(PYTHON),'parent-resolved-python')
  if prefix is not None:
   validate_report(prefix,ctx,module_sha,transport,False)
   need(ctx['test_case']=='MAILMOD-T-118' and len(prefix['records'])==1 and prefix['records'][0]['label']=='initial-native','exact-initial-prefix')
   self.records=copy.deepcopy(prefix['records']);self.preparations=copy.deepcopy(prefix['preparations']);self.used=prefix['used_ns'];need(self.folder.is_dir(),'initial-tool-evidence-absent')
  else:
   canonical(self.base/'private');need(not list((self.base/'private').glob('t118-tool-gates-*')) and not list((self.base/'private').glob('t122-tool-gates-*')),'tool-budget-already-started');self.folder.mkdir(mode=0o700)
  marker={'schema':'anas.mail-browser-tool-budget-start/v1','context':self.ctx,'manifest_sha256':TOOLS_SHA,'module_sha256':self.module_sha,'total_ns':TOTAL_NS,'used_before_ns':self.used,'preparation_began_monotonic_ns':preparation_began,'inherited_report_sha256':hashlib.sha256(json.dumps(prefix,sort_keys=True,separators=(',',':')).encode()).hexdigest() if prefix is not None else None}
  put(self.folder/('budget-continue.json' if prefix is not None else 'budget-start.json'),marker)
  preparation_ended=time.monotonic_ns();elapsed=preparation_ended-preparation_began
  self.preparations.append({'before_gate_index':len(self.records),'began_monotonic_ns':preparation_began,'finished_monotonic_ns':preparation_ended,'elapsed_ns':elapsed,'used_before_ns':self.used,'used_after_ns':self.used+elapsed});self.used+=elapsed
  need(self.used<TOTAL_NS,'tool-preparation-budget-exhausted')
 def remaining_ns(self):return max(0,TOTAL_NS-self.used)
 def report(self):return {'schema':'anas.mail-browser-tools-budget/v1','context':self.ctx,'manifest_sha256':TOOLS_SHA,'module_sha256':self.module_sha,'total_ns':TOTAL_NS,'used_ns':self.used,'remaining_ns':self.remaining_ns(),'records':copy.deepcopy(self.records),'preparations':copy.deepcopy(self.preparations),'inspection_required':self.failed}
 def gate(self,label,source):
  need(not self.failed and self.used<TOTAL_NS and label==labels(self.ctx['subcase'],self.ctx['test_case'])[len(self.records)],'tool-budget-prefix-or-order')
  began=time.monotonic_ns();end=began+self.remaining_ns();index=len(self.records)
  row={'index':index,'label':label,'status':'UNKNOWN','known_terminal':False,'browser_dispatched_by_gate':False,'dispatch_attempted':False,'used_before_ns':self.used,'began_monotonic_ns':began,'deadline_monotonic_ns':end,'pid':None,'kernel_identity':None,'exit_code':None}
  child=None
  try:
   need(canonical(self.folder).is_dir(),'tool-evidence-root');bounded(end);name,wanted=source_for(self.ctx,index)
   source=canonical(source);need(source==self.base/'frozen'/name,'browser-source-path')
   request=self.folder/('gate-'+str(index)+'-request.json');out=self.folder/('gate-'+str(index)+'.stdout');err=self.folder/('gate-'+str(index)+'.stderr')
   module={'path':str(Path(__file__).resolve()),'sha256':self.module_sha,'bytes':Path(__file__).stat().st_size};manifest=self.base/'frozen/T118-browser-tools-inputs.json'
   q={'schema':'anas.mail-browser-tool-read-request/v1','context':self.ctx,'label':label,'index':index,'source':{'path':str(source),'sha256':wanted,'bytes':source.stat().st_size},'module':module,'manifest':{'path':str(manifest),'sha256':TOOLS_SHA,'bytes':manifest.stat().st_size},'used_before_ns':self.used,'began_monotonic_ns':began,'deadline_monotonic_ns':end}
   put(request,q);bounded(end);request_digest=hashlib.sha256(raw(request,end,private=True)).hexdigest();argv=[PYTHON,'-c',WORKER_CODE,module['path'],self.module_sha,str(request)];row.update(request_path=str(request),request_sha256=request_digest,stdout_path=str(out),stderr_path=str(err),argv=argv)
   with out.open('xb') as stdout,err.open('xb') as stderr:
    os.fchmod(stdout.fileno(),0o600);os.fchmod(stderr.fileno(),0o600)
    bounded(end);popen_requested=time.monotonic_ns();row['dispatch_attempted']=True;child=subprocess.Popen(argv,stdin=subprocess.DEVNULL,stdout=stdout,stderr=stderr,start_new_session=True);row['pid']=child.pid
    born=self.transport.birth(child.pid);need(born is not None and born['uid']==os.getuid() and born['parent']==os.getpid(),'tool-worker-birth');row['kernel_identity']=self.transport.identity(born)
    put(self.folder/('gate-'+str(index)+'-dispatch.json'),{'schema':'anas.mail-browser-tool-reader-dispatch/v1','context':self.ctx,'index':index,'label':label,'request_sha256':request_digest,'pid':child.pid,'kernel_identity':row['kernel_identity'],'popen_requested_monotonic_ns':popen_requested});bounded(end)
    child.wait(timeout=max(0,(end-time.monotonic_ns())/1e9));row['exit_code']=child.returncode
    current=self.transport.birth(child.pid);need(current is None or self.transport.identity(current)!=row['kernel_identity'],'tool-worker-not-gone');row['known_terminal']=True
    stdout.flush();stderr.flush();os.fsync(stdout.fileno());os.fsync(stderr.fileno())
   bounded(end);actual_raw=raw(out,end,private=True);actual=json.loads(actual_raw);error_raw=raw(err,end,private=True)
   request_digest=hashlib.sha256(raw(request,end,private=True)).hexdigest();row.update(request_sha256=request_digest,stdout_sha256=hashlib.sha256(actual_raw).hexdigest(),stderr_sha256=hashlib.sha256(error_raw).hexdigest())
   if child.returncode==1 and not error_raw and set(actual)=={'schema','complete','request_sha256','error_type'} and actual['schema']=='anas.mail-browser-tool-read-failure/v1' and actual['complete'] is False and actual['request_sha256']==request_digest and actual['error_type'] in ['ToolGateError','OSError','FileNotFoundError','PermissionError','TimeoutError','ValueError','other']:row['result_kind']='NEGATIVE'
   need(child.returncode==0 and not error_raw,'tool-worker-failed')
   need(set(actual)=={'schema','request_sha256','label','index','complete','manifest_sha256','module_sha256','source_sha256','finished_monotonic_ns','checked_utc'} and actual['schema']=='anas.mail-browser-tool-read-result/v1' and actual['complete'] is True,'tool-worker-incomplete')
   need(actual['request_sha256']==hashlib.sha256(raw(request,end,private=True)).hexdigest() and actual['label']==label and actual['index']==index and actual['manifest_sha256']==TOOLS_SHA and actual['module_sha256']==self.module_sha and actual['source_sha256']==wanted,'tool-worker-result-binding')
   need(began<=actual['finished_monotonic_ns']<end,'tool-worker-clock');bounded(end);row['result_kind']='POSITIVE';row['status']='VERIFIED'
  except BaseException as error:
   self.failed=True;row['failure_type']=type(error).__name__ if type(error).__name__ in ['ToolGateError','TimeoutExpired','OSError','FileNotFoundError','PermissionError','JSONDecodeError'] else 'other'
   if child is not None:
    row['exit_code']=child.poll()
    if row['exit_code'] is not None and row['kernel_identity'] is not None:
     current=self.transport.birth(child.pid);row['known_terminal']=current is None or self.transport.identity(current)!=row['kernel_identity']
   row['status']='FAILED' if row['known_terminal'] and (not row['dispatch_attempted'] or row.get('result_kind') in ['POSITIVE','NEGATIVE']) else 'UNKNOWN'
  finally:
   ended=time.monotonic_ns();row['finished_monotonic_ns']=ended;row['elapsed_ns']=ended-began;self.used+=row['elapsed_ns'];row['used_after_ns']=self.used
   if ended>=end or self.used>TOTAL_NS:self.failed=True;row['status']='FAILED' if row['known_terminal'] and (not row['dispatch_attempted'] or row.get('result_kind') in ['POSITIVE','NEGATIVE']) else 'UNKNOWN';row['budget_exhausted']=True
   self.records.append(row)
  need(not self.failed,'tool-gate-refused-no-browser-dispatch');return copy.deepcopy(row)

def validate_report(value,ctx,module_sha,transport,allow_failed):
 need(set(value)=={'schema','context','manifest_sha256','module_sha256','total_ns','used_ns','remaining_ns','records','preparations','inspection_required'},'tool-report-keys')
 need(value['schema']=='anas.mail-browser-tools-budget/v1' and value['context']==ctx and value['manifest_sha256']==TOOLS_SHA and value['module_sha256']==module_sha and value['total_ns']==TOTAL_NS,'tool-report-binding')
 need(all(type(value[k]) is int and value[k]>=0 for k in ['total_ns','used_ns','remaining_ns']) and type(value['inspection_required']) is bool,'tool-report-value-types')
 used=0;preps=value['preparations'];allowed_preps=[[0],[0,1]] if ctx['test_case']=='MAILMOD-T-118' else [[0]];need(type(preps) is list and [p['before_gate_index'] for p in preps] in allowed_preps,'tool-preparation-prefix');records=value['records'];need(type(records) is list and 1<=len(records)<=len(labels(ctx['subcase'],ctx['test_case'])),'tool-report-count')
 last_finished=0
 for i in range(len(records)+1):
  for prep in [p for p in preps if p['before_gate_index']==i]:
   need(set(prep)=={'before_gate_index','began_monotonic_ns','finished_monotonic_ns','elapsed_ns','used_before_ns','used_after_ns'} and type(prep['elapsed_ns']) is int and prep['elapsed_ns']>=0 and prep['finished_monotonic_ns']-prep['began_monotonic_ns']==prep['elapsed_ns'],'tool-preparation-clock')
   need(prep['used_before_ns']==used and prep['used_after_ns']==used+prep['elapsed_ns'] and last_finished<=prep['began_monotonic_ns'],'tool-preparation-account')
   inherited=None
   if i==1:
    first=copy.deepcopy(value);first.update(records=copy.deepcopy(records[:1]),preparations=copy.deepcopy(preps[:1]),used_ns=records[0]['used_after_ns'],remaining_ns=TOTAL_NS-records[0]['used_after_ns'],inspection_required=False);inherited=hashlib.sha256(json.dumps(first,sort_keys=True,separators=(',',':')).encode()).hexdigest()
   expected_start={'schema':'anas.mail-browser-tool-budget-start/v1','context':ctx,'manifest_sha256':TOOLS_SHA,'module_sha256':module_sha,'total_ns':TOTAL_NS,'used_before_ns':used,'preparation_began_monotonic_ns':prep['began_monotonic_ns'],'inherited_report_sha256':inherited}
   need(private_json(evidence_folder(ctx)/('budget-continue.json' if i==1 else 'budget-start.json'))==expected_start,'immutable-budget-start-binding');used=prep['used_after_ns'];last_finished=prep['finished_monotonic_ns']
  if i==len(records):break
  row=records[i];need(row['index']==i and row['label']==labels(ctx['subcase'],ctx['test_case'])[i] and row['used_before_ns']==used and last_finished<=row['began_monotonic_ns'],'tool-report-prefix')
  need(type(row['elapsed_ns']) is int and row['elapsed_ns']>=0 and row['finished_monotonic_ns']-row['began_monotonic_ns']==row['elapsed_ns'] and row['deadline_monotonic_ns']==row['began_monotonic_ns']+TOTAL_NS-used,'tool-report-clock')
  used+=row['elapsed_ns'];last_finished=row['finished_monotonic_ns'];need(row['used_after_ns']==used and row['browser_dispatched_by_gate'] is False,'tool-report-total')
  need(row['known_terminal'] is True and type(row['dispatch_attempted']) is bool,'tool-worker-terminal-required')
  if row['dispatch_attempted']:
   need(type(row['exit_code']) is int and row['exit_code'] in [0,1] and type(row['pid']) is int and row['pid']>1 and set(row['kernel_identity'])=={'pid','uid','start_seconds','start_microseconds'} and all(type(v) is int and v>=0 for v in row['kernel_identity'].values()) and row['kernel_identity']['pid']==row['pid'] and row['kernel_identity']['uid']==os.getuid(),'tool-worker-birth-required')
   need(row.get('result_kind') in ['POSITIVE','NEGATIVE'] and row['exit_code']==(0 if row['result_kind']=='POSITIVE' else 1) and all(re.fullmatch(r'[a-f0-9]{64}',row.get(k,'')) for k in ['request_sha256','stdout_sha256','stderr_sha256']),'actual-tool-receipt-required')
   folder=evidence_folder(ctx)
   actual_files={}
   for name,suffix in [('request','-request.json'),('stdout','.stdout'),('stderr','.stderr')]:
    path=canonical(row[name+'_path']);need(path==folder/('gate-'+str(i)+suffix),'exact-tool-evidence-path');st=path.stat()
    need(stat.S_ISREG(st.st_mode) and st.st_uid==os.getuid() and st.st_nlink==1 and stat.S_IMODE(st.st_mode)==0o600 and st.st_size<=1024*1024,'private-tool-evidence-type')
    data=path.read_bytes();after=path.stat();need((st.st_dev,st.st_ino,st.st_size,st.st_mtime_ns)==(after.st_dev,after.st_ino,after.st_size,after.st_mtime_ns) and hashlib.sha256(data).hexdigest()==row[name+'_sha256'],'tool-evidence-byte-binding');actual_files[name]=data
   request=json.loads(actual_files['request']);result=json.loads(actual_files['stdout']);need(not actual_files['stderr'],'tool-reader-stderr')
   dispatch=private_json(folder/('gate-'+str(i)+'-dispatch.json'));need(set(dispatch)=={'schema','context','index','label','request_sha256','pid','kernel_identity','popen_requested_monotonic_ns'} and dispatch['schema']=='anas.mail-browser-tool-reader-dispatch/v1','tool-dispatch-shape')
   need(dispatch['context']==ctx and dispatch['index']==i and dispatch['label']==row['label'] and dispatch['request_sha256']==row['request_sha256'] and dispatch['pid']==row['pid'] and dispatch['kernel_identity']==row['kernel_identity'] and row['began_monotonic_ns']<=dispatch['popen_requested_monotonic_ns']<row['deadline_monotonic_ns'],'actual-tool-dispatch-binding')
   need(set(request)=={'schema','context','label','index','source','module','manifest','used_before_ns','began_monotonic_ns','deadline_monotonic_ns'} and request['schema']=='anas.mail-browser-tool-read-request/v1','tool-request-shape')
   need(request['context']==ctx and request['index']==i and request['label']==row['label'] and request['used_before_ns']==row['used_before_ns'] and request['began_monotonic_ns']==row['began_monotonic_ns'] and request['deadline_monotonic_ns']==row['deadline_monotonic_ns'],'tool-request-ledger-binding')
   source_name,source_sha=source_for(ctx,i)
   for key,name,sha in [('source',source_name,source_sha),('module','mail-outbound-browser-tools.py',module_sha),('manifest','T118-browser-tools-inputs.json',TOOLS_SHA)]:
    file_ref=request[key];need(set(file_ref)=={'path','sha256','bytes'} and file_ref['path']==str(Path(ctx['formal_base'])/'frozen'/name) and file_ref['sha256']==sha and type(file_ref['bytes']) is int and file_ref['bytes']>0,'actual-request-fixed-input')
   need(result['request_sha256']==row['request_sha256'] and result['complete'] is (row['result_kind']=='POSITIVE'),'tool-result-ledger-binding')
   if row['result_kind']=='POSITIVE':
    need(set(result)=={'schema','request_sha256','label','index','complete','manifest_sha256','module_sha256','source_sha256','finished_monotonic_ns','checked_utc'} and result['schema']=='anas.mail-browser-tool-read-result/v1' and result['index']==i and result['label']==row['label'] and result['manifest_sha256']==TOOLS_SHA and result['module_sha256']==module_sha and result['source_sha256']==source_sha,'positive-tool-result-binding')
    need(type(result['finished_monotonic_ns']) is int and row['began_monotonic_ns']<=result['finished_monotonic_ns']<row['deadline_monotonic_ns'] and result['finished_monotonic_ns']<=row['finished_monotonic_ns'],'actual-result-fixed-clock')
   else:need(set(result)=={'schema','complete','request_sha256','error_type'} and result['schema']=='anas.mail-browser-tool-read-failure/v1' and result['error_type'] in ['ToolGateError','OSError','FileNotFoundError','PermissionError','TimeoutError','ValueError','other'],'negative-tool-result-binding')
   current=transport.birth(row['pid']);need(current is None or transport.identity(current)!=row['kernel_identity'],'tool-worker-birth-still-active')
  else:need(row['status']=='FAILED' and row['pid'] is row['kernel_identity'] is row['exit_code'] is None,'no-worker-dispatch-proof')
  if not allow_failed or i<len(records)-1:need(row['status']=='VERIFIED' and row['dispatch_attempted'] and row['exit_code']==0 and used<=TOTAL_NS,'verified-tool-prefix-required')
  else:need(row['status'] in ['VERIFIED','FAILED'],'unknown-tool-worker-cannot-close')
 need(value['used_ns']==used and value['remaining_ns']==max(0,TOTAL_NS-used),'tool-report-final-total')
 if any(row['status']!='VERIFIED' for row in records):need(value['inspection_required'] is True,'failed-tool-report-must-remain-inspection-required')
 if not allow_failed:need(value['inspection_required'] is False and used<TOTAL_NS,'tool-report-inspection')
 return used

def binding(prefix,module_sha):
 need(prefix['context']['test_case']=='MAILMOD-T-118' and prefix['schema']=='anas.mail-browser-tools-budget/v1' and prefix['module_sha256']==module_sha and prefix['manifest_sha256']==TOOLS_SHA and len(prefix['records'])==1 and prefix['records'][0]['status']=='VERIFIED' and prefix['inspection_required'] is False and 0<prefix['used_ns']<TOTAL_NS,'initial-budget-binding')
 return {'schema':'anas.mail-browser-tools-contract/v1','manifest_sha256':TOOLS_SHA,'helper_sha256':module_sha,'total_ns':TOTAL_NS,'initial_used_ns':prefix['used_ns'],'initial_budget_sha256':hashlib.sha256(json.dumps(prefix,sort_keys=True,separators=(',',':')).encode()).hexdigest()}

def response(budget,previous_used,label):
 value=budget.report();row=value['records'][-1]
 need(row['status']=='VERIFIED' and row['label']==label and type(previous_used) is int and 0<=previous_used<value['used_ns']<=TOTAL_NS,'response-tool-charge')
 return {'schema':'anas.mail-browser-tool-charge/v1','manifest_sha256':TOOLS_SHA,'helper_sha256':budget.module_sha,'total_ns':TOTAL_NS,'previous_used_ns':previous_used,'used_ns':value['used_ns'],'remaining_ns':value['remaining_ns'],'gate_index':row['index'],'gate_label':label,'complete':True}
