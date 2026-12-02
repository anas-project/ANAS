#!/usr/bin/env python3
# TEST_CASES: MAILMOD-T-090
"""Real protocol credential and outage probes in the one owned formal guest.

The runtime owner supplies an actual T087 capture and the frozen shared helper.
This runner never changes a token, expiry, database row, or service config. It
pauses only the exact existing Mail or PostgreSQL container for outage cases,
then unpauses it in finally. Native SMTP messages are synthetic and addressed
only to the same actual fixture mailbox. Raw evidence remains private.
"""
import argparse
import concurrent.futures
import datetime as dt
import hashlib
import importlib.util
import json
import os
from pathlib import Path
import re
import select
import signal
import stat
import subprocess
import time


class GateError(RuntimeError):
    pass


def require(value, message):
    if not value:
        raise GateError(message)


def no_symlinks(path):
    path=Path(path)
    require(path.is_absolute() and path.resolve()==path,'canonical absolute evidence path required')
    require(not any(p.is_symlink() for p in [path,*path.parents]),'symlink in guarded evidence path')


def private(path):
    no_symlinks(path);info=path.stat()
    require(stat.S_ISREG(info.st_mode) and info.st_uid==os.geteuid() and stat.S_IMODE(info.st_mode)==0o600
            and info.st_nlink==1 and info.st_size<=1048576,'private fixture file identity differs')
    return json.loads(path.read_text())


def put(path, value):
    with path.open('x') as target:
        os.fchmod(target.fileno(),0o600)
        json.dump(value,target,indent=2);target.write('\n')


NATIVE = r'''
import concurrent.futures,imaplib,json,re,smtplib,socket,ssl,sys,time
from email.message import EmailMessage
from email.policy import SMTP
j=json.loads(sys.stdin.readline());host=j['transport']['dms_host'];ca=j['transport']['ca_file']
assert host=='mailstore.nan.hlong.wang' and ca.startswith('/certs/') and '..' not in ca.split('/')
assert re.fullmatch(r'127\.90\.[0-9]{1,3}\.[0-9]{1,3}',j['source'])
context=ssl.create_default_context(cafile=ca)
def validate(c):
 assert re.fullmatch(r'mbx_[a-f0-9]{32}@mailboxes\.anas\.invalid',c['username'])
 assert re.fullmatch(r'sub_[a-f0-9]{32}@mailboxes\.anas\.invalid',c['smtp_username'])
 assert re.fullmatch(r'acc_[a-f0-9]{64}',c['access_token']) and re.fullmatch(r'smt_[a-f0-9]{64}',c['smtp_token'])
 assert re.fullmatch(r'[a-z0-9._+-]+@nan\.hlong\.wang',c['default_address'])
def payload(c,smtp=False):
 return 'user='+c['smtp_username' if smtp else 'username']+'\x01auth=Bearer '+c['smtp_token' if smtp else 'access_token']+'\x01\x01'
class IMAP(imaplib.IMAP4_SSL):
 def _create_socket(self,timeout):
  raw=socket.create_connection(('127.0.0.1',993),timeout,source_address=(j['source'],0))
  return self.ssl_context.wrap_socket(raw,server_hostname=host)
def imap(c):
 validate(c);client=IMAP(host,993,ssl_context=context,timeout=12)
 # The actual pinned Dovecot reports a 60s HTTP authentication request
 # timeout and one attempt. Observe its protocol reply before our deadline;
 # a client timeout still fails and is never an authentication denial.
 client.sock.settimeout(75)
 out={'connected':True,'tls_verified':True,'authenticated':False,'inbox_selected':False,'denial':None}
 try:
  try:
   out['authenticated']=client.authenticate('XOAUTH2',lambda challenge:payload(c).encode() if not challenge else b'')[0]=='OK'
   if out['authenticated']:out['inbox_selected']=client.select('INBOX',readonly=True)[0]=='OK'
  except imaplib.IMAP4.error as e:
   assert not isinstance(e,imaplib.IMAP4.abort),'transport abort is not an explicit authentication denial'
   out['denial']='authentication-rejected'
 finally:
  out['completed_monotonic_ns']=time.monotonic_ns()
  try:client.sock.settimeout(5);client.logout()
  except Exception:pass
 return out
def smtp_client(c):
 validate(c);client=smtplib.SMTP('127.0.0.1',587,timeout=12,source_address=(j['source'],0));client._host=host
 client.ehlo();client.starttls(context=context);client.ehlo()
 client.sock.settimeout(75)
 try:
  code,_=client.auth('XOAUTH2',lambda challenge=None:payload(c,True) if challenge is None else '',initial_response_ok=True)
  assert code==235
 except BaseException:
  client.close();raise
 return client
def smtp(c):
 out={'connected':True,'tls_verified':True,'authenticated':False,'denial':None,'smtp_code':None}
 try:
  client=smtp_client(c);out['authenticated']=True
  try:client.sock.settimeout(5);client.quit()
  except Exception:pass
 except smtplib.SMTPAuthenticationError as e:
  assert 400<=e.smtp_code<600
  out.update(denial='authentication-rejected',smtp_code=e.smtp_code)
 out['completed_monotonic_ns']=time.monotonic_ns();return out
def fresh(c):
 with concurrent.futures.ThreadPoolExecutor(max_workers=2) as pool:
  a=pool.submit(imap,c);b=pool.submit(smtp,c);return {'imap':a.result(),'smtp':b.result()}
def submit(client,c,nonce):
 validate(c);assert re.fullmatch(r'[a-f0-9]{16}',nonce)
 message=EmailMessage(policy=SMTP);message['From']=c['default_address'];message['To']=c['default_address']
 message['Subject']='ANAS native authorization fixture';message['Message-ID']='<t090-'+nonce+'@nan.hlong.wang>'
 message.set_content('Synthetic owned-fixture protocol authorization message.\n')
 result={'accepted':False,'stage':None,'smtp_code':None,'connection_closed':False}
 try:
  for stage,action in [('rset',lambda:client.rset()),('mail',lambda:client.mail(c['default_address'])),
                       ('rcpt',lambda:client.rcpt(c['default_address'])),('data',lambda:client.data(message.as_bytes()))]:
   result['stage']=stage
   try:code,_=action()
   except smtplib.SMTPResponseException as e:code=e.smtp_code
   result['smtp_code']=code
   if not 200<=code<300:
    assert 400<=code<600,'unexpected SMTP status';break
  else:result['accepted']=True
 except smtplib.SMTPServerDisconnected as e:
  assert 'timed out' not in str(e).lower(),'transport timeout is not an explicit submission rejection'
  result['connection_closed']=True
 result['completed_monotonic_ns']=time.monotonic_ns();return result
def emit(value):print(json.dumps(value),flush=True)
client=None
try:
 if j['mode']=='fresh':emit(fresh(j['credential']))
 else:
  assert j['mode']=='hold-smtp';client=smtp_client(j['credential'])
  emit({'held_smtp_authenticated':True,'connected_monotonic_ns':time.monotonic_ns()})
  for line in sys.stdin:
   command=json.loads(line)
   if command['operation']=='close':break
   assert command['operation']=='submit'
   emit(submit(client,j['credential'],command['nonce']))
finally:
 if client is not None:
  try:client.sock.settimeout(5);client.quit()
  except Exception:client.close()
'''


class HeldSMTP:
    def __init__(self, run):
        self.run=run
        self.error=(run.secret/'held-smtp.stderr').open('xb');os.fchmod(self.error.fileno(),0o600)
        self.process=subprocess.Popen([str(run.fixture.docker),'exec','-i','--user','65532:65532',
              run.fixture.prefix+'mail_dms','python3','-u','-c',NATIVE],env=run.fixture.env,
              stdin=subprocess.PIPE,stdout=subprocess.PIPE,stderr=self.error,start_new_session=True)
        try:
            self.write(run.native_input('hold-smtp'))
            require(self.read(25).get('held_smtp_authenticated') is True,'original SMTP connection was not authenticated')
        except BaseException:
            self.close();raise

    def write(self,value):
        self.process.stdin.write((json.dumps(value)+'\n').encode());self.process.stdin.flush()

    def read(self,seconds):
        require(select.select([self.process.stdout],[],[],seconds)[0],'native command outer timeout')
        raw=self.process.stdout.readline(65537)
        require(raw and len(raw)<=65536,'native command ended without a bounded protocol result')
        return json.loads(raw)

    def submit(self):
        self.write({'operation':'submit','nonce':os.urandom(8).hex()})
        return self.read(90)

    def close(self):
        try:
            if self.process.poll() is None:
                try:self.write({'operation':'close'})
                except (BrokenPipeError,OSError):pass
                self.process.stdin.close()
                try:self.process.wait(timeout=20)
                except subprocess.TimeoutExpired:
                    os.killpg(self.process.pid,signal.SIGTERM)
                    try:self.process.wait(timeout=5)
                    except subprocess.TimeoutExpired:os.killpg(self.process.pid,signal.SIGKILL);self.process.wait(timeout=5)
        finally:self.error.close()


class Run:
    def __init__(self,args):
        self.a=args
        require(os.geteuid()==0,'root inside the isolated formal guest required')
        config=private(args.fixture)
        require(re.fullmatch(r'anas-mail-lab-[a-f0-9]{12}',config.get('vm_id','')),'explicit owned guest identity required')
        suffix=config['vm_id'].removeprefix('anas-mail-lab-')
        self.scope=Path('/var/lib/anas-mail-go-test-'+suffix)
        expected={'scope':str(self.scope),'workspace':str(self.scope/'formal-r1/casdoor/workspace'),
                  'prefix':'mfc'+suffix[:6]+'_','docker_host':'unix:///run/anas-mail-test-'+suffix+'.sock',
                  'docker_root':str(self.scope/'docker'),'provider':'casdoor','domain':'nan.hlong.wang',
                  'docker':'/opt/anas-mail-go-test-'+suffix+'/bin/docker','core':'/opt/anas-mail-formal-'+suffix+'/bin/anas'}
        require(all(config.get(k)==v for k,v in expected.items()),'formal fixture ownership differs')
        for path in [args.fixture,args.state,args.output,args.replay_helper]:no_symlinks(path)
        require(args.fixture.is_relative_to(self.scope) and args.state.is_relative_to(self.scope)
                and args.output.is_relative_to(self.scope/'r090'),'private inputs or output outside owned scope')
        require(args.replay_helper.is_relative_to(self.scope) or args.replay_helper.is_relative_to(Path('/opt/anas-mail-formal-'+suffix)),
                'shared helper outside frozen owned guest inputs')
        require(re.fullmatch(r'[a-f0-9]{64}',args.replay_helper_sha256)
                and hashlib.sha256(args.replay_helper.read_bytes()).hexdigest()==args.replay_helper_sha256,'shared protocol helper changed')
        spec=importlib.util.spec_from_file_location('mail_native_shared',args.replay_helper)
        require(spec and spec.loader,'shared protocol helper unavailable')
        self.helper=importlib.util.module_from_spec(spec);spec.loader.exec_module(self.helper)
        self.fixture=self.helper.Fixture(config,args.output)
        self.secret=self.fixture.private;self.counter=0
        self.state=private(args.state)
        require(self.state.get('schema') in ['anas.mail-restore-state/v1','anas.mail-protocol-state/v1']
                and self.state.get('source_workspace')==config['workspace'] and self.state.get('source_prefix')==config['prefix']
                and self.state.get('core_sha256')==config['core_sha256'] and self.state.get('mail_sha256')==config['mail_sha256'],
                'actual production credential capture does not bind this formal baseline')
        self.helper.validate_browser(self.state['browser'],config['provider'])
        self.summary={'schema':'anas.mail-native-authorization/v1','case':args.case,'test_case':'MAILMOD-T-090',
                      'core_sha256':config['core_sha256'],'mail_sha256':config['mail_sha256'],
                      'helper_sha256':args.replay_helper_sha256,'passed':False,'checks':{}}
        self.paused=None;self.held=None

    def native_input(self,mode,credential=None):
        address=os.urandom(2)
        return {'mode':mode,'transport':self.state['transport'],'credential':credential or self.state['credential'],
                'source':'127.90.'+str(address[0])+'.'+str(address[1])}

    def native(self,credential=None):
        data=self.native_input('fresh',credential)
        raw=self.fixture.command(['exec','-i','--user','65532:65532',self.fixture.prefix+'mail_dms','python3','-c',NATIVE],
                                 stdin=(json.dumps(data)+'\n').encode(),timeout=100)
        result=json.loads(raw);self.counter+=1;put(self.secret/(f'native-{self.counter:02d}.json'),result)
        return result

    def positive(self,result):
        require(result['imap']['connected'] and result['imap']['tls_verified'] and result['imap']['authenticated']
                and result['imap']['inbox_selected'] and result['smtp']['connected'] and result['smtp']['tls_verified']
                and result['smtp']['authenticated'],'real native protocol positive control failed')

    def denied(self,result):
        require(all(result[p]['connected'] and result[p]['tls_verified'] and not result[p]['authenticated']
                    and result[p]['denial']=='authentication-rejected' for p in ['imap','smtp']),
                'fresh native AUTH did not explicitly reject the credential')

    def metadata(self,credential=None):
        state=dict(self.state)
        if credential is not None:state['credential']=credential
        result=self.fixture.metadata(state)
        self.counter+=1;put(self.secret/(f'metadata-{self.counter:02d}.json'),result)
        return result

    def refresh(self):
        old=self.state['credential'];response=self.fixture.rpc('refresh',{'refresh_token':old['refresh_token']})
        require(response['status']==200 and isinstance(response['body'],dict),'ordinary authorized refresh failed')
        new=response['body']
        require(all(new[k]==old[k] for k in ['session_id','mailbox_id','roundcube_key','default_address'])
                and all(new[k]!=old[k] for k in ['access_token','smtp_token','refresh_token']),
                'refresh did not rotate one current authorized mailbox credential')
        for field,prefix in [('access_token','acc_'),('smtp_token','smt_'),('refresh_token','ref_')]:
            require(re.fullmatch(prefix+r'[a-f0-9]{64}',new[field]),'production credential shape differs')
        self.state['credential']=new
        return old,new

    def baseline(self):
        self.fixture.healthy_dependencies()
        for name in ['mail','postgres']:
            state=self.fixture.inspect(name)['State']
            require(state['Running'] and not state.get('Paused') and state.get('Health',{}).get('Status')=='healthy',
                    'formal authorization dependency is not healthy before the probe')
        require(self.fixture.public(self.state['browser'],'mail','/api/me')['status']==200,'actual Go session unavailable')
        observed=self.metadata();credential=observed['mail']['credential'];session=observed['mail']['session']
        require(credential and session and not session['revoked_at'] and not credential['revoked_at'] and not credential['rotated_at'],
                'supplied native credential is revoked, rotated or absent')
        require(self.helper.moment(credential['refresh_expires_at'])>self.helper.moment(observed['mail']['pg_now']),
                'supplied refresh credential expired')

    def rotation(self):
        self.refresh();self.positive(self.native())
        old,new=self.refresh();self.positive(self.native(new));self.denied(self.native(old))
        now=self.metadata(old)['mail']
        require(now['credential'] and now['credential']['rotated_at'] is not None and now['session']['revoked_at'] is None,
                'actual old credential rotation or independent session preservation missing')
        remaining=(self.helper.moment(old['expires_at'])-self.helper.moment(now['pg_now'])).total_seconds()
        require(remaining>0,'old credential naturally expired before the rotation denial')
        replay=self.fixture.rpc('refresh',{'refresh_token':old['refresh_token']})
        require(replay['status']==401 and replay['body']=={'error':'credential-denied'},'old refresh credential was reusable')
        self.summary['checks']={'new_actual_imap_smtp_auth':True,'old_actual_imap_smtp_auth_rejected':True,
            'old_refresh_replay_rejected':True,'persisted_rotation_observed':True,'parent_session_preserved':True,
            'old_access_remaining_seconds_at_denial':remaining,'current_mailbox_binding_preserved':True}

    def expiry(self):
        self.refresh();self.positive(self.native());old=dict(self.state['credential'])
        before=self.metadata()['mail'];row=before['credential']
        lifetime=(self.helper.moment(row['expires_at'])-self.helper.moment(row['created_at'])).total_seconds()
        require(89<=lifetime<=90,'actual production ninety-second access lifetime differs')
        remaining=(self.helper.moment(row['expires_at'])-self.helper.moment(before['pg_now'])).total_seconds()
        require(0<remaining<=90,'actual credential was not initially live')
        deadline=time.monotonic()+remaining+1.0;announced=0
        while time.monotonic()<deadline:
            if time.monotonic()>=announced:
                print(json.dumps({'case':self.a.case,'phase':'waiting-for-natural-production-expiry',
                                  'remaining_seconds':round(deadline-time.monotonic(),1)}),flush=True);announced=time.monotonic()+10
            time.sleep(min(1,max(0,deadline-time.monotonic())))
        self.denied(self.native(old));after=self.metadata(old)['mail']
        require(self.helper.moment(after['pg_now'])>=self.helper.moment(row['expires_at'])
                and after['session']['revoked_at'] is None,'expiry rejection was confounded by parent-session revocation')
        self.refresh();self.positive(self.native())
        self.summary['checks']={'production_lifetime_seconds':lifetime,'natural_expiry_wait_seconds':round(remaining+1,3),
            'expired_actual_imap_smtp_auth_rejected':True,'still_authorized_refresh_rotated_successfully':True,
            'new_actual_imap_smtp_auth':True,'no_clock_TTL_or_database_mutation':True}

    def outage(self):
        # Request only these public numeric settings: a full doveconf dump
        # would include the private introspection URL and service credential.
        timeout_value=self.fixture.command(['exec',self.fixture.prefix+'mail_dms','doveconf','-h','http_client_request_timeout']).decode().strip()
        attempts_value=self.fixture.command(['exec',self.fixture.prefix+'mail_dms','doveconf','-h','http_client_request_max_attempts']).decode().strip()
        require(timeout_value=='1 mins' and attempts_value=='1','actual Dovecot timeout differs from the observed 60s single-attempt baseline')
        self.refresh();self.positive(self.native())
        self.held=HeldSMTP(self);positive=self.held.submit();put(self.secret/'held-positive.json',positive)
        require(positive['accepted'],'held SMTP connection could not submit its own address before the fault')
        clock_read_started=time.monotonic_ns();before=self.metadata()['mail']
        remaining_before=(self.helper.moment(self.state['credential']['expires_at'])-self.helper.moment(before['pg_now'])).total_seconds()
        require(0<remaining_before<=90,'actual native credential is not live before the outage')
        # Use the start of the PG observation, so query latency cannot extend
        # the actual token lifetime represented by this monotonic deadline.
        denial_deadline=clock_read_started+int(remaining_before*1e9)
        target='mail' if self.a.case=='go-unavailable' else 'postgres'
        original=self.fixture.inspect(target);put(self.secret/'paused-container-before.json',original)
        self.paused=(target,original['Id'])
        self.fixture.command(['pause',original['Id']],timeout=15)
        require(self.fixture.inspect(target)['State']['Paused'],'owned dependency did not enter the selected fault')
        began=time.monotonic_ns()
        with concurrent.futures.ThreadPoolExecutor(max_workers=2) as pool:
            fresh=pool.submit(self.native);submission=pool.submit(self.held.submit)
            auth=fresh.result();held=submission.result()
        put(self.secret/'held-during-outage.json',held)
        self.denied(auth)
        require(not held['accepted'] and (held['connection_closed'] or 400<=held['smtp_code']<600),
                'original authenticated SMTP connection accepted a new submission during authorization outage')
        completed={key:auth[key]['completed_monotonic_ns'] for key in ['imap','smtp']}
        completed['held_smtp_submission']=held['completed_monotonic_ns']
        require(all(began<=value<denial_deadline for value in completed.values()),
                'a protocol denial did not finish within the actual PG-observed credential lifetime')
        remaining=(self.helper.moment(self.state['credential']['expires_at'])-dt.datetime.now(dt.timezone.utc)).total_seconds()
        require(remaining>0,'outage rejection occurred after natural native credential expiry')
        self.summary['checks']={'fault':target+'-paused','fresh_imap_and_smtp_AUTH_rejected':True,
            'original_smtp_connection_new_submission_rejected':True,'submission_stage':held['stage'],
            'submission_code':held['smtp_code'],'original_smtp_connection_closed':held['connection_closed'],
            'explicit_protocol_denial_without_TLS_or_transport_timeout':True,
            'actual_Dovecot_HTTP_request_timeout_seconds':60,'observer_AUTH_response_timeout_seconds':75,
            'fresh_AUTH_and_held_submission_observed_concurrently':True,
            'each_denial_seconds_after_fault':{key:round((value-began)/1e9,3) for key,value in completed.items()},
            'each_denial_before_PG_based_monotonic_expiry':True,
            'credential_remaining_seconds_after_denials':remaining,
            'fault_probe_seconds':round((time.monotonic_ns()-began)/1e9,3)}
        self.recover()
        self.refresh();self.positive(self.native())
        self.summary['checks']['actual_native_recovery_control']=True

    def recover(self):
        if self.paused is None:return
        suffix,container=self.paused
        require(self.fixture.inspect(suffix)['Id']==container,'faulted container identity changed')
        if self.fixture.inspect(suffix)['State'].get('Paused'):self.fixture.command(['unpause',container],timeout=15)
        deadline=time.monotonic()+120
        while time.monotonic()<deadline:
            row=self.fixture.inspect(suffix)
            require(row['Id']==container and row['State']['Running'],'faulted container changed or stopped during recovery')
            if not row['State'].get('Paused') and row['State'].get('Health',{}).get('Status')=='healthy':break
            time.sleep(1)
        else:raise GateError('owned dependency did not recover healthy')
        self.paused=None;self.summary['fault_dependency_recovered']=True

    def execute(self):
        failure=None
        try:
            self.baseline()
            if self.a.case=='rotation':self.rotation()
            elif self.a.case=='expiry':self.expiry()
            else:self.outage()
            self.summary['passed']=True
        except BaseException as error:
            failure=error
            self.summary['failure']=str(error) if isinstance(error,(GateError,self.helper.GateError)) else type(error).__name__
        finally:
            try:self.recover()
            except BaseException as error:
                failure=failure or error;self.summary['cleanup_failure']=str(error) if isinstance(error,GateError) else type(error).__name__
            if self.held is not None:
                try:self.held.close()
                except BaseException as error:
                    failure=failure or error;self.summary['native_cleanup_failure']=type(error).__name__
            if failure:self.summary['passed']=False
            self.state['schema']='anas.mail-protocol-state/v1'
            put(self.secret/'current-state.json',self.state)
            put(self.a.output/'summary.json',self.summary)
        print(json.dumps(self.summary),flush=True)
        return 1 if failure else 0


def main():
    os.umask(0o077)
    parser=argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--case',choices=['rotation','expiry','go-unavailable','database-unavailable'],required=True)
    for name in ['fixture','state','output','replay-helper']:parser.add_argument('--'+name,type=Path,required=True)
    parser.add_argument('--replay-helper-sha256',required=True)
    args=parser.parse_args()
    try:return Run(args).execute()
    except BaseException as error:
        print(json.dumps({'passed':False,'phase':'fixture-guard','error_type':type(error).__name__}),flush=True)
        return 1


if __name__=='__main__':
    raise SystemExit(main())
