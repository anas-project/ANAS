#!/usr/bin/env python3
# TEST_CASES: MAILMOD-T-090
"""Four actual LDAP admission losses with held IMAP/SMTP and a live peer.

Only nan_mail_delete in the exact owned formal guest may be changed. LDAP uses
the container's existing administrator credential with SASL sealing over its
loopback LDAP endpoint; this is an actual server operation and audit/event path,
not a local sam.ldb mutation. Go continues to use its production LDAPS reader.
Delete runs last. Other cases restore admission in finally. Nested preparation
creates one marked, guest-specific test group and later removes that group.
An optional second owned mailbox witnesses person-wide revocation during disable.
"""
import argparse
import concurrent.futures
import hashlib
import importlib.util
import json
import os
from pathlib import Path
import re
import select
import signal
import subprocess
import time
import urllib.parse


DIRECTORY=r'''
import json,os,re,sys,time,ldb
from samba.samdb import SamDB
from samba.credentials import Credentials,DONT_USE_KERBEROS
from samba.param import LoadParm
from samba import gensec
j=json.load(sys.stdin);assert j['username']=='nan_mail_delete' and j['allow_group']=='APP_mail'
assert j['domain_dn']=='DC=nan,DC=hlong,DC=wang' and re.fullmatch(r'anas-mail-lab-[a-f0-9]{12}',j['vm_id'])
for key in ['owner_anchor','allow_group_anchor']:assert re.fullmatch(r'[a-f0-9-]{36}',j[key])
lp=LoadParm();lp.load('/etc/samba/smb.conf');assert lp.get('realm').upper()=='NAN.HLONG.WANG'
c=Credentials();c.guess(lp);c.set_username(os.environ['SAMBA_DC_ADMINISTRATOR_NAME'])
c.set_password(os.environ['SAMBA_DC_ADMINISTRATOR_PASSWORD']);c.set_realm('NAN.HLONG.WANG')
c.set_domain(lp.get('workgroup'));c.set_kerberos_state(DONT_USE_KERBEROS)
c.set_gensec_features(c.get_gensec_features()|gensec.FEATURE_SEAL)
db=SamDB(url='ldap://127.0.0.1',credentials=c,lp=lp)
assert str(db.domain_dn()).lower()==j['domain_dn'].lower()
base=j['domain_dn'];people='OU=People,'+base;groups='OU=Groups,'+base
nested='mail_t090_nested_'+j['vm_id'][-12:-6];description='ANAS isolated T090 '+j['vm_id'];nested_dn='CN='+nested+','+groups
def text(value):return bytes(value).decode('utf-8') if isinstance(value,(bytes,bytearray)) else str(value)
def lookup(base,expression,attrs):return db.search(base=base,scope=ldb.SCOPE_SUBTREE,expression=expression,attrs=attrs)
def person(optional=False):
 rows=lookup(people,'(&(objectClass=user)(sAMAccountName=nan_mail_delete)(anasIdentityAnchor='+j['owner_anchor']+'))',
             ['userAccountControl','anasIdentityAnchor','memberOf'])
 assert len(rows)==1 or optional and len(rows)==0
 return rows[0] if rows else None
def group():
 rows=lookup(groups,'(&(objectClass=group)(sAMAccountName=APP_mail)(anasIdentityAnchor='+j['allow_group_anchor']+'))',['member'])
 assert len(rows)==1;return rows[0]
def own_group(optional=False):
 rows=lookup(groups,'(&(objectClass=group)(sAMAccountName='+nested+'))',['member','description'])
 assert len(rows)==1 or optional and len(rows)==0
 if rows:assert str(rows[0].dn).lower()==nested_dn.lower() and [text(v) for v in rows[0].get('description',[])]==[description]
 return rows[0] if rows else None
def members(row):return {text(v).lower() for v in row.get('member',[])}
def relation(dn,member,add):
 row=db.search(base=dn,scope=ldb.SCOPE_BASE,attrs=['member'])[0]
 if (member.lower() in members(row))==add:return
 m=ldb.Message();m.dn=ldb.Dn(db,str(dn));m['member']=ldb.MessageElement(member,ldb.FLAG_MOD_ADD if add else ldb.FLAG_MOD_DELETE,'member');db.modify(m)
def admitted(row):
 if row is None or int(text(row['userAccountControl'][0]))&2:return False
 return bool(db.search(base=group().dn,scope=ldb.SCOPE_BASE,
    expression='(member:1.2.840.113556.1.4.1941:='+ldb.binary_encode(str(row.dn))+')',attrs=[]))
def view(optional=False):
 row=person(optional);allowed=group();own=own_group(True)
 if row is None:return {'person_exists':False,'admitted':False,'nested_group_exists':own is not None}
 other=lookup(groups,'(&(objectClass=group)(|(sAMAccountName=APP_all)(sAMAccountName=Admins))'
    '(member:1.2.840.113556.1.4.1941:='+ldb.binary_encode(str(row.dn))+'))',['sAMAccountName'])
 assert not other,'the disposable person has another admission path'
 return {'person_exists':True,'flags':int(text(row['userAccountControl'][0])),
         'direct_member':str(row.dn).lower() in members(allowed),'admitted':admitted(row),
         'nested_group_exists':own is not None,'nested_in_allow':nested_dn.lower() in members(allowed),
         'person_in_nested':own is not None and str(row.dn).lower() in members(own)}
op=j['operation'];before=view(optional=op in ['read','restore','normalize'])
if op=='prepare-nested':
 row=person();assert before['admitted'] and before['direct_member']
 own=own_group(True)
 if own is None:
  db.add({'dn':nested_dn,'objectClass':['top','group'],'cn':nested,'sAMAccountName':nested,
          'groupType':'-2147483646','description':description})
 relation(nested_dn,str(row.dn),True);relation(group().dn,nested_dn,True);relation(group().dn,str(row.dn),False)
elif op=='withdraw':
 row=person();assert before['admitted']
 if j['case']=='disable':
  assert before['flags']==j['original_flags'] and before['flags']&2==0
  m=ldb.Message();m.dn=row.dn;m['userAccountControl']=ldb.MessageElement(str(before['flags']|2),ldb.FLAG_MOD_REPLACE,'userAccountControl');db.modify(m)
 elif j['case']=='direct':
  assert before['direct_member'] and not before['nested_in_allow'];relation(group().dn,str(row.dn),False)
 elif j['case']=='nested':
  assert not before['direct_member'] and before['nested_in_allow'] and before['person_in_nested'];relation(group().dn,nested_dn,False)
 elif j['case']=='delete':
  assert before['direct_member'] and not before['nested_in_allow'];db.delete(row.dn)
 else:raise RuntimeError('unsupported directory case')
elif op=='restore':
 row=person()
 if j['case']=='disable':
  assert before['flags'] in [j['original_flags'],j['original_flags']|2]
  if before['flags']!=j['original_flags']:
   m=ldb.Message();m.dn=row.dn;m['userAccountControl']=ldb.MessageElement(str(j['original_flags']),ldb.FLAG_MOD_REPLACE,'userAccountControl');db.modify(m)
 elif j['case']=='direct':relation(group().dn,str(row.dn),True)
 elif j['case']=='nested':own_group();relation(group().dn,nested_dn,True)
 else:raise RuntimeError('deleted real identity is never recreated by this runner')
elif op=='normalize':
 row=person();own=own_group(True)
 # Establish the original direct path before removing the owned nested path.
 relation(group().dn,str(row.dn),True)
 if own is not None:
  assert members(own).issubset({str(row.dn).lower()})
  relation(group().dn,nested_dn,False);relation(nested_dn,str(row.dn),False);db.delete(own.dn)
elif op!='read':raise RuntimeError('unsupported directory operation')
committed=time.monotonic_ns();after=view(optional=j['case']=='delete')
if op=='withdraw':assert not after['admitted']
if op in ['restore','normalize','prepare-nested']:assert after['admitted']
if op=='prepare-nested':assert not after['direct_member'] and after['nested_in_allow'] and after['person_in_nested']
if op=='normalize':assert after['direct_member'] and not after['nested_group_exists']
print(json.dumps({'before':before,'after':after,'committed_monotonic_ns':committed}))
'''


HOLD_BOTH=r'''
import concurrent.futures,imaplib,json,re,smtplib,socket,ssl,sys,time
from email.message import EmailMessage
from email.policy import SMTP
j=json.loads(sys.stdin.readline());c=j['credential'];host=j['transport']['dms_host'];ca=j['transport']['ca_file']
assert host=='mailstore.nan.hlong.wang' and ca.startswith('/certs/') and '..' not in ca.split('/')
assert re.fullmatch(r'mbx_[a-f0-9]{32}@mailboxes\.anas\.invalid',c['username'])
assert re.fullmatch(r'sub_[a-f0-9]{32}@mailboxes\.anas\.invalid',c['smtp_username'])
assert re.fullmatch(r'acc_[a-f0-9]{64}',c['access_token']) and re.fullmatch(r'smt_[a-f0-9]{64}',c['smtp_token'])
assert re.fullmatch(r'[a-z0-9._+-]+@nan\.hlong\.wang',c['default_address'])
assert re.fullmatch(r'127\.90\.[0-9]{1,3}\.[0-9]{1,3}',j['source'])
context=ssl.create_default_context(cafile=ca);imap=None;smtp=None;closed_imap=False;closed_smtp=False
def payload(smtp=False):return 'user='+c['smtp_username' if smtp else 'username']+'\x01auth=Bearer '+c['smtp_token' if smtp else 'access_token']+'\x01\x01'
class IMAP(imaplib.IMAP4_SSL):
 def _create_socket(self,timeout):
  raw=socket.create_connection(('127.0.0.1',993),timeout,source_address=(j['source'],0))
  return self.ssl_context.wrap_socket(raw,server_hostname=host)
def message(tag):
 msg=EmailMessage(policy=SMTP);msg['From']=c['default_address'];msg['To']=c['default_address']
 msg['Subject']='ANAS directory revocation fixture';msg['Message-ID']='<t090-'+tag+'@nan.hlong.wang>'
 msg.set_content('Actual held IMAP read marker '+j['marker']+'\n');return msg.as_bytes()
def read():
 global closed_imap
 out={'read_succeeded':False,'explicit_denial':closed_imap,'connection_closed':closed_imap}
 if not closed_imap:
  try:
   kind,data=imap.uid('FETCH',uid,'(BODY.PEEK[])')
   if kind=='OK':
    parts=[part[1] for part in data if isinstance(part,tuple)]
    assert len(parts)==1 and j['marker'].encode() in parts[0],'existing test message did not return actual bytes'
    out['read_succeeded']=True
   else:
    assert kind in ['NO','BAD'];out['explicit_denial']=True
  except imaplib.IMAP4.abort as e:
   assert 'timed out' not in str(e).lower(),'IMAP timeout is not revocation proof'
   closed_imap=True;out.update(explicit_denial=True,connection_closed=True)
 out['completed_monotonic_ns']=time.monotonic_ns();return out
def submit(tag):
 global closed_smtp
 out={'accepted':False,'explicit_denial':closed_smtp,'connection_closed':closed_smtp,'stage':None,'smtp_code':None}
 if not closed_smtp:
  try:
   for stage,operation in [('rset',lambda:smtp.rset()),('mail',lambda:smtp.mail(c['default_address'])),
                           ('rcpt',lambda:smtp.rcpt(c['default_address'])),('data',lambda:smtp.data(message(tag)))]:
    out['stage']=stage
    try:code,_=operation()
    except smtplib.SMTPResponseException as error:code=error.smtp_code
    out['smtp_code']=code
    if not 200<=code<300:
     assert 400<=code<600;out['explicit_denial']=500<=code<600;break
   else:out['accepted']=True
  except smtplib.SMTPServerDisconnected as e:
   assert 'timed out' not in str(e).lower(),'SMTP timeout is not revocation proof'
   closed_smtp=True;out.update(explicit_denial=True,connection_closed=True)
 out['completed_monotonic_ns']=time.monotonic_ns();return out
def emit(value):print(json.dumps(value),flush=True)
try:
 imap=IMAP(host,993,ssl_context=context,timeout=8)
 assert imap.authenticate('XOAUTH2',lambda challenge:payload().encode() if not challenge else b'')[0]=='OK'
 assert imap.append('INBOX',None,None,message(j['marker']))[0]=='OK'
 assert imap.select('INBOX',readonly=True)[0]=='OK'
 kind,data=imap.uid('SEARCH',None,'HEADER','Message-ID','"<t090-'+j['marker']+'@nan.hlong.wang>"')
 assert kind=='OK' and len(data[0].split())==1;uid=data[0].split()[0]
 assert read()['read_succeeded']
 smtp=smtplib.SMTP('127.0.0.1',587,timeout=8,source_address=(j['source'],0));smtp._host=host
 smtp.ehlo();smtp.starttls(context=context);smtp.ehlo()
 assert smtp.auth('XOAUTH2',lambda challenge=None:payload(True) if challenge is None else '',initial_response_ok=True)[0]==235
 emit({'original_imap_authenticated_and_actual_bytes_read':True,'original_smtp_authenticated':True})
 for line in sys.stdin:
  command=json.loads(line)
  if command['operation']=='close':break
  assert command['operation']=='check' and re.fullmatch(r'[a-f0-9]{16}',command['nonce'])
  with concurrent.futures.ThreadPoolExecutor(max_workers=2) as pool:
   a=pool.submit(read);b=pool.submit(submit,command['nonce']);emit({'imap':a.result(),'smtp':b.result()})
finally:
 if imap is not None:
  try:imap.logout()
  except Exception:
   try:imap.shutdown()
   except Exception:pass
 if smtp is not None:
  try:smtp.quit()
  except Exception:smtp.close()
'''


def shared(args):
    path=args.native_runner
    if not path.is_absolute() or path.resolve()!=path or any(p.is_symlink() for p in [path,*path.parents]):raise RuntimeError('canonical native runner required')
    guest=Path('/var/lib/cloud/data/instance-id').read_text().strip()
    if not re.fullmatch(r'anas-mail-lab-[a-f0-9]{12}',guest):raise RuntimeError('owned formal guest required')
    suffix=guest.removeprefix('anas-mail-lab-')
    if not(path.is_relative_to(Path('/var/lib/anas-mail-go-test-'+suffix)) or path.is_relative_to(Path('/opt/anas-mail-formal-'+suffix))):raise RuntimeError('native helper outside owned scope')
    if not re.fullmatch(r'[a-f0-9]{64}',args.native_runner_sha256) or hashlib.sha256(path.read_bytes()).hexdigest()!=args.native_runner_sha256:raise RuntimeError('frozen native helper changed')
    spec=importlib.util.spec_from_file_location('directory_native_shared',path);module=importlib.util.module_from_spec(spec);spec.loader.exec_module(module);return module


PHP_SESSION_AUTHORIZATION = r'''
$in=json_decode(stream_get_contents(STDIN),true,8,JSON_THROW_ON_ERROR);
if(!is_string($in['vars']??null)||strlen($in['vars'])>1048576||session_status()!==PHP_SESSION_NONE)throw new RuntimeException('invalid read-only session input');
$raw=base64_decode($in['vars'],true);
if($raw===false)throw new RuntimeException('invalid stored session encoding');
// This exact production class has a public static decoder. Loading the class
// does not instantiate a storage driver or start a PHP session.
require '/var/www/html/program/lib/Roundcube/rcube_session.php';
$values=rcube_session::unserialize($raw);
if(!is_array($values)||session_status()!==PHP_SESSION_NONE)throw new RuntimeException('read-only production decoder failed');
$keys=array_keys($values);sort($keys);
foreach($keys as $key)if(!is_string($key)||!preg_match('/^[A-Za-z0-9_.-]{1,128}$/D',$key))throw new RuntimeException('unexpected session key');
$out=['production_decoder'=>'rcube_session::unserialize','session_writes_enabled'=>false,'keys'=>$keys];
foreach(['user_id','username','anas_mail','anas_handoff'] as $key)$out['has_'.$key]=!empty($values[$key]);
echo json_encode($out,JSON_THROW_ON_ERROR);
'''


def roundcube_authorization(fixture, shared, state):
    # Read the exact original Cookie row with no session start/storage writer.
    rc_hash=shared.hash_value(shared.browser_cookie(state['browser'],'webmail','__Host-anas-webmail'))
    value=fixture.sql(fixture.config['roundcube_db'],f"""BEGIN READ ONLY;
SELECT json_build_object('pg_now',clock_timestamp(),
 'session',(SELECT json_build_object('expires_at',expires_at,'vars',vars)
 FROM public.session WHERE encode(sha256(convert_to(sess_id,'UTF8')),'hex')='{rc_hash}'));
ROLLBACK;""")
    row=value['session']
    if row is None:return {'row_present':False,'authorization_absent':True}
    decoded=json.loads(fixture.command(['exec','-i',fixture.prefix+'mail_webmail','php','-r',PHP_SESSION_AUTHORIZATION],
                                      stdin=json.dumps({'vars':row['vars']}).encode(),timeout=8))
    shared.require(decoded.get('production_decoder')=='rcube_session::unserialize'
                   and decoded.get('session_writes_enabled') is False
                   and all(type(decoded.get('has_'+key)) is bool for key in ['user_id','username','anas_mail','anas_handoff']),
                   'production Roundcube decoder observation invalid')
    return {'row_present':True,'expires_at':row['expires_at'],'pg_now':value['pg_now'],
            'authorization_absent':not any(decoded['has_'+key] for key in ['user_id','username','anas_mail','anas_handoff']),**decoded}

class Held:
    def __init__(self,run,state,label):
        self.run=run;self.error=(run.secret/(label+'-held.stderr')).open('xb');os.fchmod(self.error.fileno(),0o600)
        self.process=subprocess.Popen([str(run.fixture.docker),'exec','-i','--user','65532:65532',run.fixture.prefix+'mail_dms',
             'python3','-u','-c',HOLD_BOTH],env=run.fixture.env,stdin=subprocess.PIPE,stdout=subprocess.PIPE,stderr=self.error,start_new_session=True)
        try:
            data=run.native_input('unused',state['credential']);data['transport']=state['transport'];data['marker']=os.urandom(8).hex()
            self.write(data);result=self.read(30)
            run.native_module.require(result.get('original_imap_authenticated_and_actual_bytes_read') and result.get('original_smtp_authenticated'),
                                      'held actual protocol connections failed their initial controls')
        except BaseException:self.close();raise

    def write(self,value):self.process.stdin.write((json.dumps(value)+'\n').encode());self.process.stdin.flush()
    def read(self,seconds):
        self.run.native_module.require(select.select([self.process.stdout],[],[],seconds)[0],'held protocol outer timeout')
        raw=self.process.stdout.readline(65537);self.run.native_module.require(raw and len(raw)<=65536,'held protocol ended without a bounded result');return json.loads(raw)
    def check(self):self.write({'operation':'check','nonce':os.urandom(8).hex()});return self.read(20)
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


def run_case(args,native):
    run=native.Run(args);run.native_module=native;f=run.fixture;require=native.require
    require(args.directory_input.is_relative_to(run.scope),'directory input outside owned fixture')
    identity=native.private(args.directory_input)
    require(identity.get('schema')=='anas.mail-directory-revocation/v1' and identity.get('username')=='nan_mail_delete'
            and identity.get('allow_group')=='APP_mail' and identity.get('domain_dn')=='DC=nan,DC=hlong,DC=wang',
            'disposable real directory fixture differs')
    for key in ['owner_anchor','allow_group_anchor']:run.helper.uuid(identity[key])
    affected=None;control=None;additional=None;additional_held=None;changed=False;normalized=False;original_flags=None;failure=None
    require(args.additional_state is None or args.case=='disable' and not args.prepare_nested and not args.verify_recovery and not args.verify_revoked_component,
            'the optional second mailbox is only a representative disable witness')
    def directory(operation):
        nonlocal original_flags
        payload={k:identity[k] for k in ['username','owner_anchor','allow_group','allow_group_anchor','domain_dn']}
        payload.update(operation=operation,case=args.case,vm_id=f.config['vm_id'],original_flags=original_flags)
        began=time.monotonic_ns()
        response=json.loads(f.command(['exec','-i',f.prefix+'samba_dc','/usr/bin/python3','-c',DIRECTORY],stdin=json.dumps(payload).encode(),timeout=15))
        require(began<=response['committed_monotonic_ns']<=time.monotonic_ns(),'container and guest monotonic clocks differ')
        run.counter+=1;native.put(run.secret/(f'directory-{run.counter:02d}-'+operation+'.json'),response)
        if original_flags is None and response['before']['person_exists']:original_flags=response['before']['flags']
        return response
    def go(state):return f.public(state['browser'],'mail','/api/me')
    def rc(state):return f.public(state['browser'],'webmail','/?_task=mail')
    def rc_positive(response):
        if response['status']!=200 or not isinstance(response['body'],str):return False
        body=response['body'];match=re.search(r'"user_id"\s*:\s*("[^"\\]{1,256}"|[1-9][0-9]*)',body)
        return bool(match and json.loads(match[1]) and re.search(r'"task"\s*:\s*"mail"',body)
                    and re.search(r'''\bid=["'](?:messagelist|messagelist-content)["']''',body))
    def rc_denied(response):
        if response['status']==401:return True
        if response['status'] in [302,303] and response['location']:
            target=urllib.parse.urlsplit(urllib.parse.urljoin(run.state['browser']['origins']['webmail'],response['location']))
            return target.scheme+'://'+target.netloc in [run.state['browser']['origins']['mail'],run.state['browser']['origins']['iam']]
        return False
    def healthy():
        rows=f.healthy_dependencies()
        for suffix in ['mail','postgres']:
            item=f.inspect(suffix);require(item['State']['Running'] and not item['State'].get('Paused')
                and item['State'].get('Health',{}).get('Status')=='healthy','authorization dependency became unhealthy')
            rows[suffix]={'id':item['Id'],'started_at':item['State']['StartedAt'],'healthy':True}
        return rows
    def old_replay(old):
        old_go=go(old);old_rc=rc(old)
        require(old_go['status']==401 and rc_denied(old_rc),'old protected Cookie revived after authoritative admission restoration')
        run.denied(run.native(old['credential']))
        handoff=f.rpc('redeem',{k:old['handoff'][k] for k in ['code','session_id','mailbox_id','browser_state']})
        require(handoff['status']==401 and handoff['body']=={'error':'handoff-denied'},'old unused handoff became redeemable')
        observed=f.metadata(old);native.put(run.secret/('old-replay-metadata-'+str(time.monotonic_ns())+'.json'),observed)
        session=observed['mail']['session'];credential=observed['mail']['credential']
        require(session and session['revoked_at'] and credential and (credential['revoked_at'] or credential['session_revoked_at'])
                and observed['mail']['handoff'] is None,'persistent old authorization was not revoked or was recreated')
        authorization=roundcube_authorization(f,run.helper,old)
        native.put(run.secret/('old-Roundcube-authorization-'+str(time.monotonic_ns())+'.json'),authorization)
        require(authorization['authorization_absent'],'original Roundcube Cookie still contains authorization')
        if old_rc['status']!=401:
            require(old_rc['status'] in [302,303] and old_rc.get('location')==old['browser']['origins']['mail']+'/'
                    and isinstance(old_rc.get('body'),str) and old_rc['body'].strip()=='',
                    'old Roundcube Cookie did not reach its fixed empty unauthenticated Mail root')
        return {'old_Go_cookie_denied':True,'old_Roundcube_cookie_denied':True,'old_actual_IMAP_SMTP_AUTH_denied':True,
                'old_Roundcube_HTTP_status':old_rc['status'],'old_Roundcube_original_row_absent':observed['roundcube']['session'] is None,
                'old_Roundcube_authorization_absent':True,'old_Roundcube_authorization_observation':authorization,
                'old_handoff_denied_and_row_absent':True,'old_session_and_protocol_parent_persistently_revoked':True}
    try:
        if args.verify_revoked_component:
            require(args.case=='disable' and args.prior_output is not None and args.prior_output.is_relative_to(run.scope/'r090'),
                    'exact earlier disable evidence required for this read-only component')
            native.no_symlinks(args.prior_output);prior=native.private(args.prior_output/'summary.json')
            old=native.private(args.prior_output/'private/affected-state.json');checks=prior.get('checks',{})
            require(prior.get('passed') is False and prior.get('case')=='disable'
                    and prior.get('failure')=='a Roundcube redirect alone does not prove the original protected session was invalidated'
                    and prior.get('authority_admission_restored') is True
                    and prior['core_sha256']==f.config['core_sha256'] and prior['mail_sha256']==f.config['mail_sha256']
                    and checks.get('old_authorization_persistently_revoked') is True
                    and checks.get('access_remaining_seconds_after_denials',0)>0
                    and len(checks.get('denial_seconds',{}))==6
                    and all(0<=value<=60 for value in checks['denial_seconds'].values()),
                    'earlier actual six-channel revocation evidence does not match the narrow observation failure')
            require(old['credential']==run.state['credential'],'component input must be the exact earlier affected grant')
            healthy();require(directory('read')['after']['admitted'],'original authority admission is not restored')
            run.summary['checks']={**old_replay(old),'read_only_component':True,
                'original_six_channel_timing_evidence_preserved':True,
                'original_failure_preserved':True,'timing_or_expiry_not_reexecuted_or_reinterpreted':True}
            run.summary['authority_admission_restored']=True;run.summary['passed']=True
        elif args.verify_recovery:
            require(args.case!='delete' and args.prior_output is not None and args.prior_output.is_relative_to(run.scope/'r090'),
                    'matching reversible prior case required')
            native.no_symlinks(args.prior_output)
            prior=native.private(args.prior_output/'summary.json');old=native.private(args.prior_output/'private/affected-state.json')
            require(prior['passed'] is True and prior['case']==args.case and prior['core_sha256']==f.config['core_sha256']
                    and prior['mail_sha256']==f.config['mail_sha256'] and prior.get('authority_admission_restored') is True,
                    'prior actual revocation did not finish on this baseline')
            run.baseline();run.refresh();run.positive(run.native())
            require(go(run.state)['body'].get('anchor')==identity['owner_anchor'] and rc_positive(rc(run.state))
                    and run.state['credential']['session_id']!=old['credential']['session_id'],
                    'fresh actual login after restoring admission was not independently usable')
            require(directory('read')['after']['admitted'],'authoritative admission is not restored')
            run.summary['checks']={**old_replay(old),'new_actual_Go_Roundcube_and_native_login_passed':True,
                                   'new_real_session_id_distinct':True,'prior_case_passed':True}
            run.summary['passed']=True
        elif args.prepare_nested:
            require(args.case=='nested','only the owned nested group needs preparation')
            before=directory('read');require(before['after']['admitted'] and before['after']['direct_member'],'disposable person lacks the initial direct path')
            changed=True;directory('prepare-nested');changed=False
            run.summary['checks']={'actual_LDAP_nested_path_established':True,'direct_path_removed':True,'other_admission_paths_absent':True}
            run.summary['passed']=None
            run.summary['next']='Capture a fresh real disposable-person login on this nested-only path, then run nested without --prepare-nested.'
        else:
            require(args.peer_state is not None and args.peer_state.is_relative_to(run.scope),'real unaffected peer capture required')
            peer=native.private(args.peer_state);run.helper.validate_browser(peer['browser'],f.config['provider'])
            require(peer['source_workspace']==str(f.workspace) and peer['core_sha256']==f.config['core_sha256']
                    and peer['mail_sha256']==f.config['mail_sha256'],'peer capture is not this formal baseline')
            run.baseline();run.refresh();run.positive(run.native())
            actor=go(run.state);peer_go=go(peer)
            require(actor['status']==200 and actor['body'].get('anchor')==identity['owner_anchor'] and actor['body'].get('username')=='nan_mail_delete'
                    and peer_go['status']==200 and peer_go['body'].get('anchor')!=identity['owner_anchor'],
                    'affected and unaffected real persons not established')
            require(rc_positive(rc(run.state)) and rc_positive(rc(peer)),'original protected Roundcube Cookies not authenticated')
            renewed=f.rpc('refresh',{'refresh_token':peer['credential']['refresh_token']})
            require(renewed['status']==200 and renewed['body']['session_id']==peer['credential']['session_id'],'unaffected peer normal refresh failed')
            peer['credential']=renewed['body']
            if args.additional_state is not None:
                require(args.additional_state.is_relative_to(run.scope),'second mailbox capture outside owned fixture')
                native.no_symlinks(args.additional_state);additional=native.private(args.additional_state)
                run.helper.validate_browser(additional['browser'],f.config['provider'])
                require(additional.get('schema') in ['anas.mail-restore-state/v1','anas.mail-protocol-state/v1']
                        and additional['source_workspace']==str(f.workspace) and additional['source_prefix']==f.prefix
                        and additional['core_sha256']==f.config['core_sha256'] and additional['mail_sha256']==f.config['mail_sha256']
                        and additional['transport']==run.state['transport'],'second mailbox capture is not this formal baseline')
                require(additional['credential']['mailbox_id']!=run.state['credential']['mailbox_id']
                        and additional['credential']['session_id']!=run.state['credential']['session_id']
                        and additional['browser']['mailbox_id']==additional['credential']['mailbox_id'],
                        'two distinct real mailbox captures and sessions required')
                other_go=go(additional);boxes=f.public(additional['browser'],'mail','/api/mailboxes')
                require(other_go['status']==200 and other_go['body'].get('anchor')==identity['owner_anchor']
                        and rc_positive(rc(additional)) and boxes['status']==200,'second mailbox is not the same admitted real person')
                visible={box['id']:box for box in boxes['body']['mailboxes']}
                require(visible.get(run.state['credential']['mailbox_id'],{}).get('kind')=='primary'
                        and visible.get(additional['credential']['mailbox_id'],{}).get('kind')=='additional'
                        and all(visible.get(mid,{}).get('status')=='ready' for mid in
                                [run.state['credential']['mailbox_id'],additional['credential']['mailbox_id']]),
                        'actual protected listing does not confirm the same owner primary and additional mailboxes')
                # Refresh before opening any held connection; a refresh rotates
                # access credentials and must not invalidate a measurement's control.
                run.refresh()
                renewed=f.rpc('refresh',{'refresh_token':additional['credential']['refresh_token']})
                require(renewed['status']==200 and renewed['body']['session_id']==additional['credential']['session_id']
                        and renewed['body']['mailbox_id']==additional['credential']['mailbox_id'],
                        'second mailbox normal refresh failed')
                additional['credential']=renewed['body'];run.positive(run.native(additional['credential']))
            before=directory('read')['after'];require(before['admitted'] and before['flags']&2==0,'real disposable person not admitted before mutation')
            if args.case=='nested':require(not before['direct_member'] and before['nested_in_allow'] and before['person_in_nested'],'nested-only authority path not established')
            else:require(before['direct_member'] and not before['nested_in_allow'],'direct-only authority path required for this case')
            health_before=healthy()
            affected=Held(run,run.state,'affected');control=Held(run,peer,'control')
            if additional is not None:
                additional_held=Held(run,additional,'additional')
                with concurrent.futures.ThreadPoolExecutor(max_workers=3) as pool:
                    initial=[job.result() for job in [pool.submit(connection.check) for connection in [affected,control,additional_held]]]
            else:initial=[affected.check(),control.check()]
            require(all(x['imap']['read_succeeded'] and x['smtp']['accepted'] for x in initial),
                    'held actual IMAP bytes or SMTP submission positive controls failed')
            pre=run.metadata()['mail'];native.put(run.secret/'affected-state.json',run.state);native.put(run.secret/'peer-state.json',peer)
            require(pre['session']['revoked_at'] is None and pre['credential']['revoked_at'] is None
                    and (run.helper.moment(pre['credential']['expires_at'])-run.helper.moment(pre['pg_now'])).total_seconds()>60,
                    'actual access grant is not live for the whole sixty-second measurement')
            captured_handoff=run.state.get('before',{}).get('mail',{}).get('handoff')
            require(captured_handoff is not None,'actual unused source handoff was not captured')
            if additional is not None:
                extra_before=f.metadata(additional);native.put(run.secret/'additional-before.json',extra_before)
                native.put(run.secret/'additional-state.json',additional);extra=extra_before['mail']
                require(extra['session']['revoked_at'] is None and extra['credential']['revoked_at'] is None
                        and (run.helper.moment(extra['credential']['expires_at'])-run.helper.moment(extra['pg_now'])).total_seconds()>60
                        and additional.get('before',{}).get('mail',{}).get('handoff') is not None,
                        'second mailbox actual grant is not live for the sixty-second measurement')
            changed=True;mutation=directory('withdraw');start=mutation['committed_monotonic_ns'];deadline=start+60_000_000_000
            observed={};rounds=[];rc_denial_status=None;additional_observed={};additional_rc_status=None
            with concurrent.futures.ThreadPoolExecutor(max_workers=10 if additional is not None else 6) as pool:
                while time.monotonic_ns()<=deadline and (len(observed)<6 or additional is not None and len(additional_observed)<6):
                    jobs={'go':pool.submit(go,run.state),'roundcube':pool.submit(rc,run.state),
                          'held':pool.submit(affected.check),'fresh':pool.submit(run.native),
                          'peer-held':pool.submit(control.check),'peer-go':pool.submit(go,peer)}
                    if additional is not None:
                        jobs.update({'additional-go':pool.submit(go,additional),'additional-roundcube':pool.submit(rc,additional),
                                     'additional-held':pool.submit(additional_held.check),'additional-fresh':pool.submit(run.native,additional['credential'])})
                    values={};errors={}
                    for key,value in jobs.items():
                        try:values[key]=value.result()
                        except BaseException as error:errors[key]=type(error).__name__
                    native.put(run.secret/('withdrawal-round-'+str(len(rounds)+1)+'.json'),{'results':values,'errors':errors})
                    require(not errors,'an actual withdrawal probe failed; retain its private protocol evidence')
                    peer_rc=rc(peer)
                    require(values['peer-go']['status']==200 and rc_positive(peer_rc)
                            and values['peer-held']['imap']['read_succeeded'] and values['peer-held']['smtp']['accepted'],
                            'unaffected real peer lost protected or already-held protocol access')
                    require(healthy()==health_before,'a dependency restarted or became unhealthy during the directory-only case')
                    if values['go']['status']==401:observed.setdefault('old-go',values['go']['completed_monotonic_ns'])
                    if rc_denied(values['roundcube']):
                        observed.setdefault('old-roundcube',values['roundcube']['completed_monotonic_ns'])
                        if rc_denial_status is None:rc_denial_status=values['roundcube']['status']
                    held=values['held']
                    if held['imap']['explicit_denial'] and not held['imap']['read_succeeded']:observed.setdefault('old-imap-read',held['imap']['completed_monotonic_ns'])
                    if held['smtp']['explicit_denial'] and not held['smtp']['accepted']:observed.setdefault('old-smtp-new-submission',held['smtp']['completed_monotonic_ns'])
                    for protocol in ['imap','smtp']:
                        value=values['fresh'][protocol]
                        if value['connected'] and value['tls_verified'] and not value['authenticated'] and value['denial']=='authentication-rejected':
                            observed.setdefault('fresh-'+protocol+'-AUTH',value['completed_monotonic_ns'])
                    if additional is not None:
                        if values['additional-go']['status']==401:additional_observed.setdefault('old-go',values['additional-go']['completed_monotonic_ns'])
                        if rc_denied(values['additional-roundcube']):
                            additional_observed.setdefault('old-roundcube',values['additional-roundcube']['completed_monotonic_ns'])
                            if additional_rc_status is None:additional_rc_status=values['additional-roundcube']['status']
                        extra_held=values['additional-held']
                        if extra_held['imap']['explicit_denial'] and not extra_held['imap']['read_succeeded']:
                            additional_observed.setdefault('old-imap-read',extra_held['imap']['completed_monotonic_ns'])
                        if extra_held['smtp']['explicit_denial'] and not extra_held['smtp']['accepted']:
                            additional_observed.setdefault('old-smtp-new-submission',extra_held['smtp']['completed_monotonic_ns'])
                        for protocol in ['imap','smtp']:
                            value=values['additional-fresh'][protocol]
                            if value['connected'] and value['tls_verified'] and not value['authenticated'] and value['denial']=='authentication-rejected':
                                additional_observed.setdefault('fresh-'+protocol+'-AUTH',value['completed_monotonic_ns'])
                    rounds.append({'elapsed_seconds':round((time.monotonic_ns()-start)/1e9,3),'observed':dict(observed),
                                   'held':held,'fresh':values['fresh'],'peer_held':values['peer-held'],
                                   'go_status':values['go']['status'],'roundcube_status':values['roundcube']['status']})
                    if additional is not None:
                        rounds[-1].update(additional_observed=dict(additional_observed),additional_held=values['additional-held'],
                                          additional_fresh=values['additional-fresh'],additional_go_status=values['additional-go']['status'],
                                          additional_roundcube_status=values['additional-roundcube']['status'])
                        native.put(run.secret/('actual-withdrawal-rounds-'+str(len(rounds))+'.json'),rounds)
                    if len(observed)<6 or additional is not None and len(additional_observed)<6:time.sleep(min(2,max(0,(deadline-time.monotonic_ns())/1e9)))
            native.put(run.secret/'actual-withdrawal-rounds.json',rounds)
            require(len(observed)==6 and all(0<=(value-start)<=60_000_000_000 for value in observed.values()),
                    'actual protected or existing native access exceeded the sixty-second directory withdrawal bound')
            metadata_after=run.metadata();after=metadata_after['mail']
            require(rc_denial_status==401 or metadata_after['roundcube']['session'] is None,
                    'Roundcube redirect lacks invalidated original-session evidence')
            remaining=(run.helper.moment(run.state['credential']['expires_at'])-run.helper.moment(after['pg_now'])).total_seconds()
            require(remaining>0 and after['session']['revoked_at'] is not None and after['credential'] is not None
                    and (after['credential']['revoked_at'] is not None or after['credential']['session_revoked_at'] is not None),
                    'native denial was natural expiry or lacked persistent revocation')
            run.summary['checks']={'actual_LDAP_commit':True,'healthy_same_dependency_containers':True,
                'denial_seconds':{key:round((value-start)/1e9,3) for key,value in observed.items()},
                'old_IMAP_connection_read_actual_bytes_before_then_denied':True,'old_SMTP_connection_submitted_before_then_denied':True,
                'fresh_AUTH_measured_separately':True,'unaffected_person_Cookies_and_held_IMAP_SMTP_remained_usable':True,
                'old_Roundcube_first_denial_status':rc_denial_status,'old_Roundcube_original_row_absent':metadata_after['roundcube']['session'] is None,
                'access_remaining_seconds_after_denials':remaining,'old_authorization_persistently_revoked':True,
                'unused_handoff_was_captured_from_actual_service':True,'handoff_row_present_at_withdrawal':pre['handoff'] is not None,
                'handoff_remaining_seconds_after_denials':(run.helper.moment(captured_handoff['expires_at'])-run.helper.moment(after['pg_now'])).total_seconds(),
                'handoff_causality':'Old parent session remains explicitly revoked after admission restoration; expired handoff denial alone is not counted as revocation evidence.'}
            if additional is not None:
                require(len(additional_observed)==6 and all(0<=(value-start)<=60_000_000_000 for value in additional_observed.values()),
                        'second owned mailbox retained access beyond the same sixty-second withdrawal bound')
                extra_after=f.metadata(additional);native.put(run.secret/'additional-after.json',extra_after);extra=extra_after['mail']
                extra_remaining=(run.helper.moment(additional['credential']['expires_at'])-run.helper.moment(extra['pg_now'])).total_seconds()
                require(extra_remaining>0 and extra['session']['revoked_at'] is not None and extra['credential'] is not None
                        and (extra['credential']['revoked_at'] is not None or extra['credential']['session_revoked_at'] is not None)
                        and (additional_rc_status==401 or extra_after['roundcube']['session'] is None),
                        'second mailbox denial lacks live-credential and persistent protected-session revocation evidence')
                run.summary['checks']['same_person_additional_mailbox']={'actual_primary_and_additional_ready':True,
                    'distinct_actual_sessions':True,'same_LDAP_commit':True,
                    'denial_seconds':{key:round((value-start)/1e9,3) for key,value in additional_observed.items()},
                    'access_remaining_seconds_after_denials':extra_remaining,'old_actual_IMAP_bytes_then_denied':True,
                    'old_actual_SMTP_submission_then_denied':True,'fresh_AUTH_separately_denied':True,
                    'parent_session_persistently_revoked':True,'Roundcube_original_row_absent':extra_after['roundcube']['session'] is None}
            if args.case!='delete':
                directory('restore');changed=False;run.summary['authority_admission_restored']=True
                run.summary['checks'].update(old_replay(run.state))
                if additional is not None:run.summary['checks']['same_person_additional_mailbox']['after_readmission_old_grants']=old_replay(additional)
                run.summary['next']='Capture a new actual login for the restored same person, then --verify-recovery with this --prior-output to prove new admission works while every old grant stays rejected.'
            else:
                changed=False;run.summary['checks']['actual_person_deleted_without_recreating_old_identity']=True
            if args.case=='nested':directory('normalize');normalized=True
            run.summary['passed']=True
    except BaseException as error:
        failure=error;run.summary['passed']=False
        run.summary['failure']=str(error) if isinstance(error,(native.GateError,run.helper.GateError)) else type(error).__name__
    finally:
        if changed and args.case!='delete':
            try:
                directory('normalize' if args.prepare_nested else 'restore')
                run.summary['authority_admission_restored']=True
            except BaseException as error:
                failure=failure or error;run.summary['directory_cleanup_failure']=type(error).__name__;run.summary['passed']=False
        if args.case=='nested' and not args.prepare_nested and not args.verify_recovery and not normalized:
            try:directory('normalize')
            except BaseException as error:
                failure=failure or error;run.summary['nested_cleanup_failure']=type(error).__name__;run.summary['passed']=False
        for connection in [affected,control,additional_held]:
            if connection is not None:
                try:connection.close()
                except BaseException as error:
                    failure=failure or error;run.summary['native_cleanup_failure']=type(error).__name__;run.summary['passed']=False
        native.put(args.output/'summary.json',run.summary)
    print(json.dumps(run.summary),flush=True)
    return 1 if failure else 0


def main():
    os.umask(0o077);parser=argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--case',choices=['disable','direct','nested','delete'],required=True)
    for name in ['fixture','state','output','replay-helper','native-runner','directory-input']:parser.add_argument('--'+name,type=Path,required=True)
    parser.add_argument('--replay-helper-sha256',required=True);parser.add_argument('--native-runner-sha256',required=True)
    parser.add_argument('--peer-state',type=Path);parser.add_argument('--prior-output',type=Path)
    parser.add_argument('--additional-state',type=Path)
    mode=parser.add_mutually_exclusive_group();mode.add_argument('--prepare-nested',action='store_true');mode.add_argument('--verify-recovery',action='store_true');mode.add_argument('--verify-revoked-component',action='store_true')
    args=parser.parse_args()
    try:return run_case(args,shared(args))
    except BaseException as error:
        print(json.dumps({'passed':False,'phase':'fixture-guard','error_type':type(error).__name__}),flush=True);return 1


if __name__=='__main__':raise SystemExit(main())
