#!/usr/bin/env python3
# TEST_CASES: MAILACCESS-T-029
"""Cold snapshot rollback of the explicitly authorized isolated Mail installation."""
from pathlib import Path
import os,sys,subprocess,json,hashlib,time,re
os.umask(0o077)
r=Path(os.environ['MAIL_ACCESS_INSTALLED_ROOT']).resolve();ws=r/'core-root-workspace';profile=r/'root-profile'
assert re.fullmatch(r'anas-mail-matrix-[0-9]{8}-[a-f0-9]{6}',r.name)
endpoint=os.environ['MAIL_ACCESS_INSTALLED_DOCKER'];prefix=os.environ['MAIL_ACCESS_INSTALLED_PREFIX'];ns=os.environ['MAIL_ACCESS_INSTALLED_NETNS']
assert re.fullmatch(r'unix:///run/anas-mail-matrix-[a-f0-9]{6}\.sock',endpoint)
assert re.fullmatch(r'ma_[a-f0-9]{6}_root_',prefix) and re.fullmatch(r'mm-[a-f0-9]{6}-core',ns)
docker=['docker','--host',endpoint,'--config',str(profile/'docker-client')]
assert subprocess.check_output(docker+['info','--format','{{.DockerRootDir}}']).decode().strip()==str(r/'core-docker')
assert hashlib.sha256((r/'bin/anas-base').read_bytes()).hexdigest()=='ff0f4731f6f6f9425b1a5628a68ebe76d51cb595a2497f63eb5c83110cfc5ade'
script=r/'bin/server-mail-access-installed-content.py';expected=sys.argv[1];assert len(expected)==64 and hashlib.sha256(script.read_bytes()).hexdigest()==expected
base=['ip','netns','exec',ns,'env','HOME='+str(profile),'XDG_CACHE_HOME='+str(profile/'cache'),'XDG_CONFIG_HOME='+str(profile/'config'),'TMPDIR='+str(profile/'tmp'),'DOCKER_HOST='+endpoint,'DOCKER_CONFIG='+str(profile/'docker-client'),str(r/'bin/anas-base')]
env={**os.environ,'MAIL_ACCESS_INSTALLED_ROOT':str(r),'MAIL_ACCESS_INSTALLED_PREFIX':prefix,'MAIL_ACCESS_INSTALLED_DOCKER':endpoint,'MAIL_ACCESS_INSTALLED_MAILBOX':os.environ['MAIL_ACCESS_INSTALLED_MAILBOX']}
attempt=os.environ.get('MAIL_ACCESS_COLD_ATTEMPT','');assert not attempt or re.fullmatch(r'[a-z0-9-]{1,12}',attempt)
stem='core-cold'+('-'+attempt if attempt else '')
report=r/'results'/(stem+'-execution.json');resume=os.environ.get('MAIL_ACCESS_COLD_RESUME')=='1'
if resume:
 record=json.loads(report.read_text());assert not record['passed'] and record['script_sha256']==expected and record.get('snapshot_id')
 assert record['steps'][-1]['step']=='start-after-snapshot' and record['steps'][-1]['exit']==0
 assert not (r/'results'/(stem+'-post-snapshot-probe.json')).exists()
else:
 assert not report.exists()
 record={'passed':False,'core_sha256':'ff0f4731f6f6f9425b1a5628a68ebe76d51cb595a2497f63eb5c83110cfc5ade','script_sha256':expected,'steps':[]}
stopped=False

def save():report.write_text(json.dumps(record,indent=2))
def say(x):
 try:print(json.dumps(x),flush=True)
 except BrokenPipeError:pass

def run(name,args,core=False):
 path=r/'results'/(stem+'-'+name+'-private.log');assert not path.exists()
 began=time.monotonic()
 with path.open('wb') as stream:
  child=subprocess.Popen((base+args if core else ['python3',str(script),'--phase',args]),stdout=stream,stderr=subprocess.STDOUT,env=env)
  while child.poll() is None:
   try:child.wait(timeout=20)
   except subprocess.TimeoutExpired:say({'step':name,'state':'running','elapsed_seconds':round(time.monotonic()-began)})
 step={'step':name,'exit':child.returncode,'elapsed_seconds':round(time.monotonic()-began)};record['steps'].append(step);save();say(step);assert child.returncode==0,name+' failed'
 if not core:return None
 raw=path.read_text();dec=json.JSONDecoder();values=[]
 for i,ch in enumerate(raw):
  if ch=='{':
   try:
    value,_=dec.raw_decode(raw,i)
    if isinstance(value,dict) and 'ok' in value:values.append(value)
   except ValueError:pass
 assert len(values)==1 and values[0]['ok'] is True
 return values[0]

def health(name):
 adapter_sha=os.environ.get('MAIL_ACCESS_COLD_HAIRPIN_ADAPTER_SHA256')
 if adapter_sha:
  adapter=r/'adjust-cold-hairpin.py';assert attempt=='second' and hashlib.sha256(adapter.read_bytes()).hexdigest()==adapter_sha
  label='after-second-snapshot' if name=='after-snapshot-health' else 'after-second-restore'
  subprocess.run(['python3',str(adapter),label],check=True)
 deadline=time.monotonic()+420
 while time.monotonic()<deadline:
  p=subprocess.run(docker+['ps','-a','--format','{{.Names}}'],capture_output=True,check=True)
  names=p.stdout.decode().splitlines();assert all(n.startswith(prefix) for n in names)
  expected_services=['samba_dc','samba_dc_anchor','mail','mail_dms','mail_webmail','bookkeeping','casdoor','casdoor_dirwatch','postgres','traefik','user_portal']
  expected_names=[prefix+n for n in expected_services]
  assert set(expected_names).issubset(names)
  states=json.loads(subprocess.check_output(docker+['inspect',*expected_names]))
  if all(s['State']['Running'] and s['State'].get('Health',{}).get('Status')=='healthy' for s in states):
   record['steps'].append({'step':name,'services':len(expected_names),'all_healthy':True});save();say(record['steps'][-1]);return
  time.sleep(5)
 raise RuntimeError(name+' timed out')

save()
try:
 if not resume:
  run('baseline','cold-prepare')
  run('stop-before-snapshot',['stop','-w',str(ws),'--json'],True);stopped=True
  created=run('snapshot-create',['snapshot','create','--label','mail-matrix-full-cold','--reason','manual','--include-userdata','-w',str(ws),'--json'],True)
  snap=created['snapshot'];assert snap['complete'] and all(c['captured'] for c in snap['coverage']);record['snapshot_id']=snap['id'];record['coverage']=snap['coverage'];save()
  verified=run('snapshot-verify',['snapshot','verify',snap['id'],'-w',str(ws),'--json'],True);assert verified['checked']==1 and not verified['problems']
  run('start-after-snapshot',['start','-w',str(ws),'--json'],True);stopped=False
 else:
  snap={'id':record['snapshot_id']}
 health('after-snapshot-health')
 run('actual-post-snapshot-change','cold-mutate')
 run('stop-before-restore',['stop','-w',str(ws),'--json'],True);stopped=True
 run('snapshot-restore',['snapshot','restore',snap['id'],'-w',str(ws),'--restore-userdata','-y','--json'],True)
 run('start-after-restore',['start','-w',str(ws),'--json'],True);stopped=False;health('after-restore-health')
 run('verify-identity-and-content','cold-verify');record['passed']=True;save()
finally:
 if stopped:
  try:run('failure-recovery-start',['start','-w',str(ws),'--json'],True);health('failure-recovery-health')
  except Exception:record['recovery_failed']=True
 save()
