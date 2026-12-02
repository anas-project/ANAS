#!/usr/bin/env python3
# TEST_CASES: MAILMOD-T-096
"""Actual local Postfix queue protection during an explicit Core route change.

Prepare an explicit, unconfigured public routing baseline before capturing a
fresh actual T087 session. The test sends one synthetic message only to that
same mailbox, briefly defers LMTP, holds its exact native queue ID, and restores
the temporary native setting before invoking Core. Only that queue ID can ever
be released. No external provider or quota behavior is claimed by this test.
"""
import argparse
import base64
import datetime as dt
import hashlib
import importlib.util
import json
import os
from pathlib import Path
import re
import signal
import stat
import subprocess
import time


CORE = 'f8d760a470bd3b4a0e6eaebd07adad1fea317ff0e6088eb1e89853d3f9519474'
MAIL = 'bf11e47fca2b5235a5c14766aaf1357d45663782e3f951062b0dd80511abeaad'
HELPER = 'b00863af49e51a818ceea5df2474528de3fed478143d265adcfd8f3536b8d425'
COMPOSE = '76b324fc4454eb1e686f3219bfe796111872954952c200b16207995237a4aa52'
CORE_TIMEOUT_SECONDS = 1800
CLEANUP_RESERVE_SECONDS = 1800
OWNER_RESERVE_SECONDS = 180
COMMAND_SLACK_SECONDS = 45
KNOWN_LEASE_DEADLINES = {'anas-mail-lab-9d667210397c': '2026-11-14T16:46:00+00:00'}


class GateError(RuntimeError):pass
def require(value,message):
    if not value:raise GateError(message)
def canonical(path):
    path=Path(path);require(path.is_absolute() and path.resolve()==path
        and not any(p.is_symlink() for p in [path,*path.parents]),'canonical owned path required')
def private(path):
    canonical(path);info=path.stat()
    require(stat.S_ISREG(info.st_mode) and info.st_uid==0 and stat.S_IMODE(info.st_mode)==0o600
            and info.st_nlink==1 and info.st_size<=1048576,'private input identity differs')
    return json.loads(path.read_text())
def put(path,value):
    with path.open('x') as out:os.fchmod(out.fileno(),0o600);json.dump(value,out,indent=2);out.write('\n')
def save(path,raw):
    with path.open('xb') as out:os.fchmod(out.fileno(),0o600);out.write(raw)
def process_identity(pid):
    root=Path('/proc')/str(pid)
    return {'pid':pid,'process_group':pid,'starttime':(root/'stat').read_text().rsplit(')',1)[1].split()[19],
            'exe':os.readlink(root/'exe'),'cmdline_sha256':hashlib.sha256((root/'cmdline').read_bytes()).hexdigest()}


NATIVE=r'''
import imaplib,json,re,smtplib,socket,ssl,sys,time
from email.message import EmailMessage
from email.policy import SMTP
j=json.load(sys.stdin);c=j['credential'];host=j['transport']['dms_host'];ca=j['transport']['ca_file']
assert host=='mailstore.nan.hlong.wang' and ca.startswith('/certs/') and '..' not in ca.split('/')
assert re.fullmatch(r'127\.96\.[0-9]{1,3}\.[0-9]{1,3}',j['source'])
assert re.fullmatch(r'[a-z0-9._+-]+@nan\.hlong\.wang',c['default_address'])
assert re.fullmatch(r'[a-f0-9]{24}',j['marker'])
assert re.fullmatch(r'mbx_[a-f0-9]{32}@mailboxes\.anas\.invalid',c['username'])
assert re.fullmatch(r'sub_[a-f0-9]{32}@mailboxes\.anas\.invalid',c['smtp_username'])
assert re.fullmatch(r'acc_[a-f0-9]{64}',c['access_token']) and re.fullmatch(r'smt_[a-f0-9]{64}',c['smtp_token'])
context=ssl.create_default_context(cafile=ca);message_id='<t096-'+j['marker']+'@nan.hlong.wang>'
def payload(smtp):return 'user='+c['smtp_username' if smtp else 'username']+'\x01auth=Bearer '+c['smtp_token' if smtp else 'access_token']+'\x01\x01'
if j['operation']=='submit':
 client=smtplib.SMTP('127.0.0.1',587,timeout=12,source_address=(j['source'],0));client._host=host
 try:
  client.ehlo();client.starttls(context=context);client.ehlo()
  code,_=client.auth('XOAUTH2',lambda challenge=None:payload(True) if challenge is None else '',initial_response_ok=True);assert code==235
  message=EmailMessage(policy=SMTP);message['From']=c['default_address'];message['To']=c['default_address']
  message['Subject']='ANAS local queue route-change fixture';message['Message-ID']=message_id
  message.set_content('Synthetic owned-mailbox queue witness '+j['marker']+'\n')
  assert 200<=client.mail(c['default_address'])[0]<300 and 200<=client.rcpt(c['default_address'])[0]<300
  code,reply=client.data(message.as_bytes());assert code==250
  found=re.search(rb'\bqueued as ([A-Za-z0-9]{5,40})\b',reply);assert found,'actual accepted SMTP reply has no queue ID'
  print(json.dumps({'authenticated':True,'tls_verified':True,'smtp_code':code,'queue_id':found[1].decode()}),flush=True)
 finally:
  try:client.quit()
  except Exception:client.close()
elif j['operation']=='fetch':
 class IMAP(imaplib.IMAP4_SSL):
  def _create_socket(self,timeout):
   raw=socket.create_connection(('127.0.0.1',993),timeout,source_address=(j['source'],0))
   return self.ssl_context.wrap_socket(raw,server_hostname=host)
 client=IMAP(host,993,ssl_context=context,timeout=12)
 try:
  assert client.authenticate('XOAUTH2',lambda challenge:payload(False).encode() if not challenge else b'')[0]=='OK'
  assert client.select('INBOX',readonly=True)[0]=='OK'
  kind,rows=client.uid('SEARCH',None,'HEADER','Message-ID',message_id);assert kind=='OK'
  identifiers=rows[0].split();assert len(identifiers)==1,'expected exactly one actual local delivery'
  kind,body=client.uid('FETCH',identifiers[0],'(BODY.PEEK[])');assert kind=='OK'
  parts=[part[1] for part in body if isinstance(part,tuple)];assert len(parts)==1 and j['marker'].encode() in parts[0]
  print(json.dumps({'authenticated':True,'tls_verified':True,'exactly_one_message':True,'actual_body_read':True}),flush=True)
 finally:
  try:client.logout()
  except Exception:pass
else:raise RuntimeError('unsupported native operation')
'''


POSTFIX_CONFIG=r'''
import base64,json,os,re,stat,subprocess,sys,tempfile,time
from pathlib import Path
j=json.load(sys.stdin);p=Path('/etc/postfix/main.cf')
assert not any(x.is_symlink() for x in [p,*p.parents]);info=p.stat()
assert stat.S_ISREG(info.st_mode) and info.st_nlink==1 and info.st_size<1048576
raw=p.read_bytes()
def command(args):
 r=subprocess.run(args,capture_output=True,timeout=20);assert r.returncode==0,'native Postfix command failed';return r.stdout
def queue_managers():
 rows=set()
 for proc in Path('/proc').iterdir():
  if not proc.name.isdigit():continue
  try:
   if (proc/'comm').read_text().strip()=='qmgr':
    fields=(proc/'stat').read_text().rsplit(')',1)[1].split()
    if fields[0]!='Z':rows.add((int(proc.name),fields[19]))
  except FileNotFoundError:pass
 return rows
def reload_native():
 before=queue_managers();assert len(before)==1,'one actual Postfix queue manager required'
 command(['postfix','reload']);deadline=time.monotonic()+20
 while time.monotonic()<deadline:
  current=queue_managers()
  if len(current)==1 and not current.intersection(before):return
  time.sleep(.1)
 raise RuntimeError('actual queue manager did not reload its setting')
def witness():
 i=p.stat();return {'raw':base64.b64encode(p.read_bytes()).decode(),'mode':stat.S_IMODE(i.st_mode),'uid':i.st_uid,'gid':i.st_gid,
   'value':command(['postconf','-h','defer_transports']).decode().rstrip('\n')}
def without_defer(value):
 lines=value.splitlines(keepends=True);out=[];skip=False
 for line in lines:
  if re.match(rb'^defer_transports\s*=',line):skip=True;continue
  if skip and line[:1] in [b' ',b'\t']:continue
  skip=False;out.append(line)
 return b''.join(out).rstrip(b'\n')+b'\n'
if j['operation']=='read':print(json.dumps(witness()))
elif j['operation']=='defer':
 old=j['before'];assert raw==base64.b64decode(old['raw']) and witness()['value']==old['value']
 command(['postconf','-e','defer_transports = lmtp'])
 assert without_defer(p.read_bytes())==without_defer(raw)
 reload_native();assert witness()['value']=='lmtp';print(json.dumps({'deferred':True,'actual_queue_manager_reloaded':True}))
elif j['operation']=='restore':
 old=j['before'];original=base64.b64decode(old['raw'])
 assert without_defer(raw)==without_defer(original),'unrelated native configuration changed during the short queue preparation'
 assert witness()['value'] in ['lmtp',old['value']]
 fd,tmp=tempfile.mkstemp(prefix='.anas-t096-',dir=p.parent)
 try:
  with os.fdopen(fd,'wb') as stream:
   os.fchown(stream.fileno(),old['uid'],old['gid']);os.fchmod(stream.fileno(),old['mode'])
   stream.write(original);stream.flush();os.fsync(stream.fileno())
  os.replace(tmp,p)
  fd=os.open(p.parent,os.O_RDONLY|os.O_DIRECTORY)
  try:os.fsync(fd)
  finally:os.close(fd)
 finally:
  if os.path.exists(tmp):os.unlink(tmp)
 reload_native();after=witness()
 assert after==old;print(json.dumps({'original_native_config_bytes_owner_mode_and_value_restored':True}))
else:raise RuntimeError('unsupported native configuration operation')
'''


class Run:
    def __init__(self,args):
        self.a=args;self.indeterminate=False;self.cleaning=False
        require(os.geteuid()==0,'root in the owned guest required');canonical(args.fixture)
        require(re.fullmatch(r'[a-f0-9]{64}',args.fixture_sha256 or '')
                and hashlib.sha256(args.fixture.read_bytes()).hexdigest()==args.fixture_sha256,
                'explicit frozen owner fixture changed')
        cfg=private(args.fixture);vm=args.expected_vm_id
        require(re.fullmatch(r'anas-mail-lab-[a-f0-9]{12}',vm or '') and cfg.get('vm_id')==vm,
                'explicit owned guest identity required')
        require(Path('/var/lib/cloud/data/instance-id').read_text().strip()==vm
                and Path('/sys/firmware/qemu_fw_cfg').is_dir(),'actual isolated guest identity differs')
        self.deadline=dt.datetime.fromisoformat(args.hard_deadline_utc.replace('Z','+00:00'))
        require(self.deadline.tzinfo is not None and self.deadline.utcoffset()==dt.timedelta(0),
                'explicit UTC owner deadline required')
        if vm in KNOWN_LEASE_DEADLINES:
            require(self.deadline<=dt.datetime.fromisoformat(KNOWN_LEASE_DEADLINES[vm]),
                    'existing guest lease cannot be extended')
        self.admit(CORE_TIMEOUT_SECONDS+COMMAND_SLACK_SECONDS)
        suffix=vm.removeprefix('anas-mail-lab-');self.scope=Path('/var/lib/anas-mail-go-test-'+suffix)
        self.modules=Path('/opt/anas-mail-formal-'+suffix+'/modules')
        expected={'scope':str(self.scope),'workspace':str(self.scope/'formal-r1/casdoor/workspace'),
          'prefix':'mfc'+suffix[:6]+'_','docker':'/opt/anas-mail-go-test-'+suffix+'/bin/docker',
          'docker_host':'unix:///run/anas-mail-test-'+suffix+'.sock','docker_root':str(self.scope/'docker'),
          'core':'/opt/anas-mail-formal-'+suffix+'/bin/anas','provider':'casdoor','domain':'nan.hlong.wang',
          'core_sha256':CORE,'mail_sha256':MAIL}
        require(all(cfg.get(k)==v for k,v in expected.items()),'formal source ownership differs')
        for p in [args.fixture,args.output,args.helper,self.modules]:canonical(p)
        require(hashlib.sha256((self.modules/'mail/docker-compose.yml').read_bytes()).hexdigest()==COMPOSE,
                'actual candidate module health dependency differs')
        require(args.fixture.is_relative_to(self.scope) and args.output.is_relative_to(self.scope/'r096'),'input/output outside owned scope')
        require(args.helper.is_relative_to(self.scope) or args.helper.is_relative_to(self.modules.parent),'helper outside frozen guest inputs')
        require(args.helper_sha256==HELPER
                and hashlib.sha256(args.helper.read_bytes()).hexdigest()==args.helper_sha256,'shared helper changed')
        spec=importlib.util.spec_from_file_location('outbound_queue_shared',args.helper);self.helper=importlib.util.module_from_spec(spec);spec.loader.exec_module(self.helper)
        self.fixture=self.helper.Fixture(cfg,args.output);self.secret=self.fixture.private;self.counter=0
        self.env=dict(self.fixture.env,PATH=str(Path(cfg['docker']).parent)+':/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin',
                      ANAS_RUNTIME_ENTRY_IP='10.0.2.15')
        self.state=None;self.baseline=None
        if not args.prepare_baseline:
            for p in [args.state,args.baseline]:
                require(p is not None,'fresh actual state and explicit routing baseline required');canonical(p)
                require(p.is_relative_to(self.scope),'private input outside owned scope')
            self.state=private(args.state);self.baseline=private(args.baseline)
            require(self.state['source_workspace']==cfg['workspace'] and self.state['core_sha256']==cfg['core_sha256']
                    and self.state['mail_sha256']==cfg['mail_sha256'],'actual credential baseline differs')
            self.helper.validate_browser(self.state['browser'],'casdoor')
            require(self.baseline.get('schema')=='anas.mail-outbound-queue-baseline/v1'
                    and self.baseline['workspace']==cfg['workspace'] and self.baseline['core_sha256']==cfg['core_sha256']
                    and self.baseline['mail_sha256']==cfg['mail_sha256'],'explicit routing baseline differs')
        self.original_dms=self.fixture.inspect('mail_dms')
        binds=[m for m in self.original_dms['Mounts'] if m['Destination']=='/var/mail-state']
        require(len(binds)==1 and binds[0]['Type']=='bind' and binds[0]['RW'],'actual persistent native queue bind absent')
        self.mailstate=Path(binds[0]['Source']);canonical(self.mailstate)
        require(self.mailstate==self.fixture.workspace/'data/mail/mailstate','persistent queue outside exact formal source')
        self.public_path=self.mailstate/'anas-outbound/public.json';canonical(self.public_path)
        self.marker=os.urandom(12).hex();self.qid=None;self.before_queue=None;self.before_route=None;self.delivery_recipient=None
        self.submit_attempted=False;self.held=False;self.before_message=None
        self.native_before=None;self.defer_attempted=False;self.routing_attempted=False;self.released=False
        self.original_entry=None;self.original_parameters=None;self.log_seen={};self.queue_guard_seen=False;self.watch_since=None
        self.summary={'schema':'anas.mail-outbound-queue/v1','test_case':'MAILMOD-T-096','requirement':'MAILMOD-R-047',
          'mode':'prepare-baseline' if args.prepare_baseline else 'actual-local-queue-switch','passed':False,
          'core_sha256':cfg['core_sha256'],'mail_sha256':cfg['mail_sha256'],
          'vm_id':vm,'hard_deadline_utc':self.deadline.isoformat(),'core_command_timeout_seconds':CORE_TIMEOUT_SECONDS,
          'cleanup_reserve_seconds':CLEANUP_RESERVE_SECONDS,'owner_reserve_seconds':OWNER_RESERVE_SECONDS,
          'boundary':'Only explicit local native queue-change protection; external quota, unknown-provider results, and two-provider switching are not covered.',
          'checks':{},'commands':[]}

    def admit(self,seconds):
        reserve=OWNER_RESERVE_SECONDS+(0 if self.cleaning else CLEANUP_RESERVE_SECONDS)
        require((self.deadline-dt.datetime.now(dt.timezone.utc)).total_seconds()>=seconds+reserve,
                'owner lease cannot fit the unchanged command bound and cleanup reserve')

    def command(self,label,args,stdin=None,timeout=60,watch=False,lifecycle=False):
        self.admit(timeout+COMMAND_SLACK_SECONDS)
        self.counter+=1;stem=self.secret/(f'{self.counter:03d}-'+label)
        print(json.dumps({'test_case':'MAILMOD-T-096','phase':label}),flush=True)
        began=time.monotonic();timed_out=False;observer_error=None
        with stem.with_suffix('.stdout').open('xb') as out,stem.with_suffix('.stderr').open('xb') as err:
            os.fchmod(out.fileno(),0o600);os.fchmod(err.fileno(),0o600)
            process=subprocess.Popen(list(map(str,args)),stdin=subprocess.PIPE,stdout=out,stderr=err,env=self.env,start_new_session=True)
            identity=None
            try:identity=process_identity(process.pid)
            except FileNotFoundError:pass
            try:
                if stdin is not None:process.stdin.write(stdin)
                process.stdin.close()
                while process.poll() is None:
                    if time.monotonic()-began>=timeout:timed_out=True;break
                    if watch:
                        try:self.observe_dms_logs()
                        except BaseException as error:observer_error=error;break
                    time.sleep(.4)
            finally:
                if lifecycle and (process.poll() is None or timed_out or observer_error is not None):
                    # Do not infer transaction completion from the observer or
                    # its deadline. The exact Core child keeps its private file
                    # descriptors; only the owner may resolve this boundary.
                    self.indeterminate=True
                    self.summary.update(lifecycle_indeterminate=True,owner_inspection_required=True,
                                        transaction_cleanup_deferred_to_owner=True,indeterminate_phase=label)
                    put(stem.with_suffix('.process.json'),{'identity':identity,'pid':process.pid,
                        'running':process.poll() is None,'exit_code':process.returncode,'phase':label})
                elif process.poll() is None:
                    os.killpg(process.pid,signal.SIGTERM)
                    try:process.wait(timeout=10)
                    except subprocess.TimeoutExpired:os.killpg(process.pid,signal.SIGKILL);process.wait(timeout=10)
        if watch and not timed_out and observer_error is None:
            try:self.observe_dms_logs()
            except BaseException as error:
                observer_error=error
                if lifecycle:
                    self.indeterminate=True
                    self.summary.update(lifecycle_indeterminate=True,owner_inspection_required=True,
                                        transaction_cleanup_deferred_to_owner=True,indeterminate_phase=label)
                    put(stem.with_suffix('.process.json'),{'identity':identity,'pid':process.pid,
                        'running':False,'exit_code':process.returncode,'phase':label})
        elapsed=round(time.monotonic()-began,3)
        put(stem.with_suffix('.execution.json'),{'exit_code':process.returncode,'elapsed_seconds':elapsed,'timed_out':timed_out,
            'lifecycle':lifecycle,'lifecycle_indeterminate':lifecycle and self.indeterminate,
            'observer_failed':observer_error is not None})
        if observer_error:raise observer_error
        require(not timed_out,'outer command timeout is not a route-guard result: '+label)
        return process.returncode,stem.with_suffix('.stdout').read_bytes(),elapsed

    def docker(self,label,*args,stdin=None,check=True,timeout=30):
        code,raw,_=self.command(label,[self.fixture.docker,*args],stdin=stdin,timeout=timeout)
        if check:require(code==0,'actual isolated native command failed: '+label)
        return code,raw

    def dms(self):
        item=self.fixture.inspect('mail_dms')
        require(item['Image']==self.fixture.config['images']['mail_dms'],'actual native image differs')
        bindings=[m for m in item['Mounts'] if m['Destination']=='/var/mail-state']
        require(len(bindings)==1 and bindings[0]['Type']=='bind' and bindings[0]['RW']
                and Path(bindings[0]['Source'])==self.mailstate,'native queue bind changed')
        return item

    def native_config(self,operation):
        item=self.dms()
        require(item['Id']==self.original_dms['Id'] and item['State']['Running'],'temporary Postfix setting owner changed')
        fields={'operation':operation}
        if self.native_before is not None:fields['before']=self.native_before
        _,raw=self.docker('native-config-'+operation,'exec','-i',item['Id'],'python3','-c',POSTFIX_CONFIG,
                          stdin=json.dumps(fields).encode(),timeout=45)
        value=json.loads(raw)
        if operation=='read':self.native_before=value;put(self.secret/'original-postfix-main.json',value)
        return value

    def restore_defer(self):
        if self.defer_attempted:
            self.native_config('restore');self.defer_attempted=False
            self.summary['checks']['temporary_native_defer_restored_before_route_apply']=True

    def core(self,label,*args,check=True,watch=False):
        if watch:self.watch_since=dt.datetime.now(dt.timezone.utc).isoformat()
        code,raw,elapsed=self.command(label,[self.fixture.config['core'],*args],timeout=CORE_TIMEOUT_SECONDS,watch=watch,lifecycle=True)
        doc=json.loads(raw);require(isinstance(doc,dict),'Core returned no structured result')
        error_code=(doc.get('error') or {}).get('code')
        require(error_code is None or re.fullmatch(r'[a-z0-9_-]{1,80}',error_code),'Core error code is not bounded public metadata')
        self.summary['commands'].append({'phase':label,'exit_code':code,'ok':doc.get('ok'),'error_code':error_code,'elapsed_seconds':elapsed})
        if check:require(code==0 and doc.get('ok') is True,'actual Core operation failed: '+label)
        return code,doc

    def parameters(self,label):
        _,doc=self.core(label,'config','list','mail','-w',self.fixture.workspace,'--root',self.modules,'--json')
        require(isinstance(doc.get('parameters'),list),'actual Core config inventory absent')
        rows=[row for row in doc['parameters'] if row.get('path')=='mail.outbound_routing']
        require(len(rows)==1 and rows[0].get('sensitive') is not True,'public outbound parameter is not uniquely available')
        row=rows[0]
        require(isinstance(row.get('set'),bool) and isinstance(row.get('default'),str)
                and (not row['set'] or isinstance(row.get('value'),str)),'actual public routing value is hidden or invalid')
        return row,doc['parameters']

    def set_routing(self,label,value):
        require(isinstance(value,str) and len(value)<=32768,'bounded public routing value required')
        return self.core(label,'config','set','-w',self.fixture.workspace,'--root',self.modules,'--defer',
                         'mail.outbound_routing',value,'--json')

    def apply(self,label,check=True,watch=False):
        for phase in ['lock','plan','render']:
            self.core(label+'-'+phase,phase,'-w',self.fixture.workspace,'--module-root',self.modules,'--json')
        return self.core(label+'-apply','apply','-w',self.fixture.workspace,'--module-root',self.modules,
                         '--no-snapshot','--allow-risky','-y','--json',check=check,watch=watch)

    def observe_dms_logs(self):
        # A rejected candidate can be removed during Core compensation. Read
        # each actual identity while it exists, without altering its lifecycle.
        process=subprocess.run([str(self.fixture.docker),'inspect',self.fixture.prefix+'mail_dms'],
                               env=self.env,capture_output=True,timeout=8)
        if process.returncode!=0:return
        rows=json.loads(process.stdout);require(len(rows)==1,'ambiguous native service during actual apply')
        item=rows[0];directory=Path((item['Config'].get('Labels') or {}).get('com.docker.compose.project.working_dir','/'))
        canonical(directory)
        require(item['Name']=='/'+self.fixture.prefix+'mail_dms' and item['Image']==self.fixture.config['images']['mail_dms']
                and directory.is_relative_to(self.fixture.workspace/'.anas/deployments'),'foreign native candidate observed')
        result=subprocess.run([str(self.fixture.docker),'logs','--since',self.watch_since,item['Id']],
                              env=self.env,capture_output=True,timeout=8)
        if result.returncode!=0:return
        raw=result.stdout+b'\n'+result.stderr;key=(item['Id'],hashlib.sha256(raw).digest())
        if key not in self.log_seen:
            self.log_seen[key]=True;self.counter+=1;stem=self.secret/(f'candidate-dms-{self.counter:03d}')
            put(stem.with_suffix('.inspect.json'),item);save(stem.with_suffix('.log'),raw)
        if b'outbound SMTP change requires the previous queue to finish' in raw:self.queue_guard_seen=True

    def healthy(self):
        deadline=time.monotonic()+180
        names=list(dict.fromkeys(['mail','postgres',*self.fixture.config['dependency_suffixes']]))
        while True:
            rows=[self.fixture.inspect(name) for name in names]
            require(all(row['Image']==self.fixture.config['images'][name] for row,name in zip(rows,names)),'frozen service image changed')
            if all(row['State']['Running'] and not row['State'].get('Paused')
                   and row['State'].get('Health',{}).get('Status')=='healthy' for row in rows):break
            require(time.monotonic()<deadline,'actual formal services did not become healthy');time.sleep(1)
        self.fixture.guard();self.dms()

    def public_route(self):
        canonical(self.public_path);info=self.public_path.stat()
        require(stat.S_ISREG(info.st_mode) and info.st_nlink==1 and info.st_size<=16384,'native public route witness invalid')
        return self.public_path.read_bytes()

    def queues(self):
        item=self.dms();require(item['State']['Running'],'native queue observation requires the actual running service')
        _,raw=self.docker('actual-native-queue','exec',item['Id'],'postqueue','-j')
        require(len(raw)<=1048576,'native queue exceeds the bounded isolated fixture')
        values=[json.loads(line) for line in raw.splitlines() if line.strip()]
        for value in values:require(re.fullmatch(r'[A-Za-z0-9]{5,40}',value['queue_id']),'invalid actual native queue ID')
        return values

    def native(self,operation):
        item=self.dms();source=list(bytes.fromhex(self.marker[:4]))
        payload={'operation':operation,'credential':self.state['credential'],'transport':self.state['transport'],
                 'source':'127.96.'+str(source[0])+'.'+str(source[1]),'marker':self.marker}
        _,raw=self.docker('actual-native-'+operation,'exec','-i','--user','65532:65532',item['Id'],'python3','-c',NATIVE,
                          stdin=json.dumps(payload).encode(),timeout=45)
        return json.loads(raw)

    def refresh(self):
        old=self.state['credential'];result=self.fixture.rpc('refresh',{'refresh_token':old['refresh_token']})
        require(result['status']==200 and isinstance(result['body'],dict),'actual source session could not refresh its native credential')
        new=result['body']
        require(all(new[k]==old[k] for k in ['session_id','mailbox_id','roundcube_key','default_address']),'refreshed mailbox identity differs')
        self.state['credential']=new;self.counter+=1;put(self.secret/(f'actual-refreshed-state-{self.counter:03d}.json'),self.state)

    def recipient_route(self):
        address=self.state['credential']['default_address']
        require(re.fullmatch(r'[a-z0-9._+-]+@nan\.hlong\.wang',address),'only the actual synthetic mailbox address is permitted')
        _,raw=self.docker('actual-public-address-expansion','exec',self.dms()['Id'],'postmap','-q',address,'texthash:/etc/postfix/virtual')
        target=raw.decode().strip()
        require(re.fullmatch(r'mbx_[a-f0-9]{32}@mailboxes\.anas\.invalid',target)
                and target==self.state['credential']['username'],'actual address expansion differs from the authorized native mailbox')
        return target

    def envelope_fields(self,raw):
        fields={'sender':[],'original_recipient':[],'recipient':[]}
        for line in raw.decode().splitlines():
            name,sep,value=line.strip().partition(': ')
            if sep and name in fields:fields[name].append(value)
        address=self.state['credential']['default_address']
        require(fields=={'sender':[address],'original_recipient':[address],'recipient':[self.delivery_recipient]},
                'actual original public and expanded delivery envelopes differ from the one authorized mailbox')
        return fields

    def hold_submitted(self):
        deadline=time.monotonic()+10
        while True:
            rows=self.queues();selected=[row for row in rows if self.qid is None or row['queue_id']==self.qid]
            if selected:break
            if time.monotonic()>=deadline:
                require(self.qid is None,'accepted native queue ID did not appear before hold')
                return
            time.sleep(.2)
        address=self.state['credential']['default_address'];matches=[]
        for row in selected:
            if row.get('sender')!=address or [r['address'] for r in row.get('recipients',[])]!=[self.delivery_recipient]:continue
            _,body=self.docker('owned-submission-identity','exec',self.dms()['Id'],'postcat','-q','-bh',row['queue_id'])
            if self.marker.encode() in body:matches.append(row)
        require(len(matches)==1,'actual synthetic submission queue identity could not be recovered uniquely')
        self.qid=matches[0]['queue_id']
        if matches[0]['queue_name']!='hold':
            self.docker('hold-only-original-queue-id','exec',self.dms()['Id'],'postsuper','-h',self.qid)
        self.queue_record();self.held=True

    def queue_record(self):
        values=self.queues();selected=[v for v in values if v['queue_id']==self.qid]
        require(len(selected)==1 and len(values)==1,'expected only the one actual synthetic native queue item')
        row=selected[0];address=self.state['credential']['default_address']
        require(row['queue_name']=='hold' and row['sender']==address
                and [v['address'] for v in row['recipients']]==[self.delivery_recipient],'held native envelope differs from its one owned mailbox')
        item=self.dms()
        _,body=self.docker('actual-postcat-body','exec',item['Id'],'postcat','-q','-bh',self.qid)
        _,envelope=self.docker('actual-postcat-envelope','exec',item['Id'],'postcat','-q','-e',self.qid)
        require(self.marker.encode() in body,'actual native body witness absent')
        fields=self.envelope_fields(envelope)
        return {'row':row,'body':body,'envelope':envelope,'fields':fields}

    def physical_queue(self):
        root=self.mailstate/'spool-postfix/hold';canonical(root);require(root.is_dir(),'actual persistent hold queue absent')
        files=[]
        for directory,subdirs,names in os.walk(root,followlinks=False):
            require(len(subdirs)+len(names)<=4096,'unbounded native hold directory')
            for name in subdirs:
                require(not (Path(directory)/name).is_symlink(),'symlink in native hold directory')
            if self.qid in names:files.append(Path(directory)/self.qid)
        require(len(files)==1,'exact persistent native held item absent or ambiguous');path=files[0];canonical(path);info=path.stat()
        require(stat.S_ISREG(info.st_mode) and info.st_nlink==1 and info.st_size<1048576,'held fixture queue file identity invalid')
        return {'path':str(path),'raw':path.read_bytes(),'uid':info.st_uid,'gid':info.st_gid,'mode':stat.S_IMODE(info.st_mode)}

    def record_physical_queue(self,label,value):
        put(self.secret/(label+'-physical-metadata.json'),{key:item for key,item in value.items() if key!='raw'})
        save(self.secret/(label+'-physical-bytes'),value['raw'])

    def unchanged_queued_message(self,label):
        current=self.physical_queue();self.record_physical_queue(label,current)
        require(current['raw']==self.before_queue['raw'],'original held native queue message bytes changed')
        differences=[key for key in ['path','uid','gid','mode'] if current[key]!=self.before_queue[key]]
        self.summary['checks'][label+'_native_metadata_differences']=differences
        return current

    def prepare(self):
        self.healthy();row,_=self.parameters('baseline-config-before');value=row['value'] if row['set'] else row['default']
        require(value=='','this minimal local queue test requires the explicit unconfigured routing baseline')
        self.summary['original_parameter_was_set']=row['set']
        if not row['set']:
            self.set_routing('prepare-explicit-empty-routing',value);self.apply('prepare-explicit-empty-routing');self.healthy()
        current,parameters=self.parameters('baseline-config-after')
        require(current['set'] and current['value']==value,'explicit baseline preparation changed the effective public routing')
        baseline={'schema':'anas.mail-outbound-queue-baseline/v1','workspace':str(self.fixture.workspace),
                  'core_sha256':self.fixture.config['core_sha256'],'mail_sha256':self.fixture.config['mail_sha256'],
                  'parameter':current,'parameters':parameters,'normalized_from_unset':not row['set']}
        put(self.secret/'baseline.json',baseline)
        self.summary.update(prepared=True,passed=None,effective_public_routing_unchanged=True,
          boundary='Preparation may establish an explicit empty override using the official Core CLI. The test restores this recorded explicit baseline; it does not claim to restore an earlier unset representation.')

    def exercise(self):
        self.healthy();row,parameters=self.parameters('original-public-routing')
        require(row==self.baseline['parameter'] and parameters==self.baseline['parameters']
                and row['set'] and row['value']=='','actual explicit test baseline changed')
        self.original_entry=row;self.original_parameters=parameters;self.before_route=self.public_route()
        active=json.loads(self.before_route)
        require(active.get('default')=='' and active.get('profiles') in [None,[]] and active.get('domains')=={},
                'actual deployed public route differs from the explicit unconfigured baseline')
        require(not self.queues(),'initial isolated native queue must be empty')
        require(self.fixture.public(self.state['browser'],'mail','/api/me')['status']==200,'fresh actual owner session unavailable')
        self.refresh();control=self.fixture.native(self.state['credential'],self.state['transport'])
        require(control['imap']['authenticated'] and control['imap']['inbox_selected'] and control['smtp']['authenticated'],
                'real native positive control failed')
        self.delivery_recipient=self.recipient_route()
        self.native_config('read');require(self.native_before['value']=='','initial native defer setting must be empty')
        self.defer_attempted=True;self.native_config('defer')
        self.submit_attempted=True
        accepted=self.native('submit');self.qid=accepted['queue_id'];put(self.secret/'actual-submission.json',accepted)
        self.hold_submitted()
        self.restore_defer()
        before=self.queue_record();self.before_queue=self.physical_queue()
        self.record_physical_queue('before-route-change',self.before_queue)
        save(self.secret/'original-held-body',before['body']);save(self.secret/'original-held-envelope',before['envelope'])
        save(self.secret/'original-held-native-queue',self.before_queue['raw'])
        self.before_message=before
        requested=json.dumps({'default':'t096_direct','profiles':[{'id':'t096_direct','provider':'direct',
                             'host':'','port':0,'tls':'','username':''}],'domains':{}},separators=(',',':'))
        self.routing_attempted=True;self.set_routing('explicit-direct-request',requested)
        configured,_=self.parameters('requested-routing-confirmed');require(configured['value']==requested,'Core did not store the explicit requested route')
        code,doc=self.apply('explicit-direct-request',check=False,watch=True)
        self.summary['checks'].update(actual_route_apply_exit_code=code,actual_route_apply_ok=doc.get('ok'),
                                      actual_candidate_queue_guard_observed=self.queue_guard_seen)
        require(code!=0 and doc.get('ok') is not True,'actual apply incorrectly reported success for a changed route with a pending native queue')
        require(self.queue_guard_seen,'actual candidate DMS did not report its pending-queue route guard')
        require(self.public_route()==self.before_route,'rejected route change replaced the original persistent public route')
        self.unchanged_queued_message('after-rejected-route-change')
        self.summary['checks'].update(actual_self_SMTP_accepted=True,only_exact_native_queue_id_held=True,
           original_route_and_native_queue_preserved=True,actual_Core_apply_rejected=True,
           actual_DMS_pending_queue_guard=True,no_implicit_direct_fallback=True)
        self.summary['passed']=True

    def recover(self):
        # The short native defer is always undone before any Core recreation.
        preparation_error=None
        if self.defer_attempted and self.submit_attempted and not self.held:
            try:self.hold_submitted()
            except BaseException as error:preparation_error=error
        # A missing queue identity must never prevent undoing the temporary
        # native setting. The original failure and cleanup failure stay visible.
        self.restore_defer()
        if self.routing_attempted:
            self.set_routing('restore-original-public-routing',self.original_entry['value'])
            self.apply('restore-original-public-routing');self.healthy()
            row,parameters=self.parameters('restored-public-routing')
            require(row==self.original_entry and parameters==self.original_parameters,'official recovery did not restore the exact recorded public parameter baseline')
            require(self.public_route()==self.before_route,'original native route did not recover')
            require(self.recipient_route()==self.delivery_recipient,'restored authoritative delivery route changed')
            after=self.queue_record()
            self.unchanged_queued_message('after-route-recovery')
            require(after['body']==self.before_message['body'] and after['envelope']==self.before_message['envelope']
                    and after['fields']==self.before_message['fields'],'recovered native body/envelope differs before release')
            self.summary['checks']['original_public_parameter_and_route_restored_healthy']=True
        if self.qid is not None and self.held and not self.released:
            self.healthy();self.docker('release-only-original-self-queue','exec',self.dms()['Id'],'postsuper','-H',self.qid)
            self.released=True
            self.docker('schedule-only-original-self-queue','exec',self.dms()['Id'],'postqueue','-i',self.qid,check=False)
            deadline=time.monotonic()+60
            while any(row['queue_id']==self.qid for row in self.queues()):
                require(time.monotonic()<deadline,'released self message did not leave the native queue');time.sleep(1)
            self.refresh();delivered=self.native('fetch');put(self.secret/'actual-local-delivery.json',delivered)
            self.summary['checks']['only_original_self_queue_released_after_original_route_healthy']=True
            self.summary['checks']['exactly_one_actual_local_IMAP_body_read_after_release']=True
        if preparation_error:raise preparation_error

    def execute(self):
        failure=None
        try:
            if self.a.prepare_baseline:self.prepare()
            else:self.exercise()
        except BaseException as error:
            failure=error;self.summary['passed']=False
            self.summary['failure']=str(error) if isinstance(error,(GateError,self.helper.GateError)) else type(error).__name__
        finally:
            self.cleaning=True
            if self.indeterminate:
                self.summary.update(transaction_cleanup_deferred_to_owner=True,owner_inspection_required=True)
            elif self.a.prepare_baseline and failure:
                try:
                    actual,_=self.parameters('failed-preparation-actual-public-state')
                    self.summary['failed_preparation_actual_parameter']={k:actual[k] for k in ['set','value','default','has_default'] if k in actual}
                    self.summary['failed_preparation_owner_cleanup_required']=True
                except BaseException as error:
                    self.summary['failed_preparation_state_observation_error']=type(error).__name__
            if not self.a.prepare_baseline and not self.indeterminate:
                try:self.recover()
                except BaseException as error:
                    failure=failure or error;self.summary['passed']=False
                    self.summary['recovery_failure']=str(error) if isinstance(error,(GateError,self.helper.GateError)) else type(error).__name__
                    self.summary['owner_inspection_required']=True
            if failure:self.summary['passed']=False
            put(self.a.output/'summary.json',self.summary)
        print(json.dumps(self.summary),flush=True);return 1 if failure else 0


def main():
    os.umask(0o077);parser=argparse.ArgumentParser(description=__doc__)
    for name in ['fixture','output','helper']:parser.add_argument('--'+name,type=Path,required=True)
    parser.add_argument('--helper-sha256',required=True);parser.add_argument('--prepare-baseline',action='store_true')
    parser.add_argument('--fixture-sha256',required=True);parser.add_argument('--expected-vm-id',required=True)
    parser.add_argument('--hard-deadline-utc',required=True)
    parser.add_argument('--state',type=Path);parser.add_argument('--baseline',type=Path);args=parser.parse_args()
    try:return Run(args).execute()
    except BaseException as error:
        print(json.dumps({'passed':False,'phase':'fixture-guard','error_type':type(error).__name__}),flush=True);return 1


if __name__=='__main__':raise SystemExit(main())
