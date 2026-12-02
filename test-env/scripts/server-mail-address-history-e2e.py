#!/usr/bin/env python3
# TEST_CASES: MAILMOD-T-091
"""Actual native history and alias permission transitions on a delegated box.

Use only after the T091 real administrator UI created the selected independent
mailbox. Each phase needs fresh ordinary IAM-derived T087 credentials. The
runtime owner executes seed -> add -> default -> remove -> verify serially.
The only writes are normal Mail HTTP management, native IMAP, and SMTP between
the exact synthetic people. No account, mailbox, token, or message is inserted
directly into a database or Maildir.
"""
import argparse
import copy
import datetime as dt
import hashlib
import http.client
import importlib.util
import json
import os
from pathlib import Path
import re
import secrets
import socket
import ssl
import sys
import time
import urllib.parse
import uuid


NATIVE = r'''
import datetime,email,email.policy,hashlib,imaplib,json,re,smtplib,ssl,sys,time
from email.message import EmailMessage
j=json.load(sys.stdin); credentials=j['credentials']; clients={}
assert j['host']=='mailstore.nan.hlong.wang' and j['ca_file'].startswith('/certs/')
context=ssl.create_default_context(cafile=j['ca_file']);assert context.check_hostname and context.verify_mode==ssl.CERT_REQUIRED
def now():return datetime.datetime.now(datetime.timezone.utc)
def live():
 for c in credentials.values():assert datetime.datetime.fromisoformat(c['expires_at'].replace('Z','+00:00'))>now(),'native credential expired; no permission conclusion'
def imap(role):
 c=credentials[role];assert re.fullmatch(r'mbx_[a-f0-9]{32}@mailboxes\.anas\.invalid',c['username'])
 client=imaplib.IMAP4_SSL(j['host'],993,ssl_context=context,timeout=6)
 payload=('user='+c['username']+'\x01auth=Bearer '+c['access_token']+'\x01\x01').encode()
 assert client.authenticate('XOAUTH2',lambda challenge:payload if not challenge else b'')[0]=='OK'
 clients[role]=client;return client
def ensure(client,folder):
 status,_=client.select(folder)
 if status!='OK':assert client.create(folder)[0]=='OK';assert client.select(folder)[0]=='OK'
def message(message_id,source,target,label,attachment=False):
 m=EmailMessage();m['From']=source;m['To']=target;m['Subject']='Synthetic T091 '+label;m['Message-ID']=message_id
 m['Date']='Sat, 14 Nov 2026 12:00:00 +0000';m.set_content('Synthetic address acceptance. '+label+'\n')
 if attachment:m.add_attachment(bytes(range(256))*4,maintype='application',subtype='octet-stream',filename='retained-proof.bin')
 return m.as_bytes(policy=email.policy.SMTP)
def snapshot(role,folder,message_id,wait=0):
 client=clients[role];ensure(client,folder);until=time.monotonic()+wait
 while True:
  status,data=client.uid('SEARCH',None,'HEADER','Message-ID',message_id);assert status=='OK'
  ids=data[0].split()
  if ids or time.monotonic()>=until:break
  time.sleep(0.2);client.noop()
 assert len(ids)==1,'expected exactly one synthetic historical message'
 validity=client.response('UIDVALIDITY')[1]
 if not validity or validity[0] is None:
  status,value=client.status(folder,'(UIDVALIDITY)');assert status=='OK'
  validity=[re.search(rb'UIDVALIDITY (\d+)',value[0]).group(1)]
 status,data=client.uid('FETCH',ids[0],'(UID FLAGS BODY.PEEK[])');assert status=='OK'
 parts=[value for value in data if isinstance(value,tuple)];assert len(parts)==1
 metadata,raw=parts[0];flags=re.search(rb'FLAGS \(([^)]*)\)',metadata)
 flags=sorted(value.decode() for value in flags.group(1).split() if value!=b'\\Recent') if flags else []
 parsed=email.message_from_bytes(raw,policy=email.policy.default)
 attachments=[{'name':p.get_filename(),'bytes':len(p.get_payload(decode=True) or b''),'sha256':hashlib.sha256(p.get_payload(decode=True) or b'').hexdigest()} for p in parsed.iter_attachments()]
 return {'role':role,'folder':folder,'message_id':message_id,'uid':ids[0].decode(),'uidvalidity':validity[0].decode(),
         'sha256':hashlib.sha256(raw).hexdigest(),'bytes':len(raw),'flags':flags,'attachments':attachments,
         'from':str(parsed['From']),'to':str(parsed['To'])}
def smtp(role):
 c=credentials[role];client=smtplib.SMTP(j['host'],587,timeout=8);client.ehlo();client.starttls(context=context);client.ehlo()
 code,_=client.auth('XOAUTH2',lambda challenge=None:('user='+c['smtp_username']+'\x01auth=Bearer '+c['smtp_token']+'\x01\x01') if challenge is None else '',initial_response_ok=True)
 assert code==235;return client
def submit(role,source,target,raw):
 client=smtp(role)
 try:assert not client.sendmail(source,[target],raw)
 finally:
  try:client.quit()
  except Exception:pass
def compare(rows):
 for old in rows:assert snapshot(old['role'],old['folder'],old['message_id'])==old,'historical message/UID/flags/attachment changed'
out={'tls_hostname_and_chain_verified':True,'actual_native_credentials_accepted':True,'records':[]}
try:
 live()
 for role in ['primary','extra','peer']:imap(role)
 if j['action']=='seed':
  for role in ['primary','extra']:
   for folder in ['INBOX','Sent','Drafts']:
    client=clients[role];ensure(client,folder);mid='<r091-'+j['run_id']+'-'+role+'-'+folder.lower()+'@nan.hlong.wang>'
    raw=message(mid,credentials[role]['default_address'],credentials[role]['default_address'],role+' '+folder,True)
    flags='(\\Draft)' if folder=='Drafts' else '(\\Flagged)' if folder=='INBOX' else '(\\Seen)'
    assert client.append(folder,flags,None,raw)[0]=='OK';out['records'].append(snapshot(role,folder,mid))
  out['separate_inbox_sent_drafts_seeded']=True
 else:
  compare(j['records']);out['original_history_unchanged']=True
  for role,other in [('primary','extra'),('extra','primary')]:
   client=clients[role];ensure(client,'INBOX')
   for item in j['records']:
    if item['role']==other and item['folder']=='INBOX':assert not client.uid('SEARCH',None,'HEADER','Message-ID',item['message_id'])[1][0].split(),'independent mailbox exposed another mailbox message'
  out['independent_history_not_cross_visible']=True
  if j['action']=='roundtrip':
   address=j['address'];assert re.fullmatch(r'r091[-a-z0-9_]+@nan\.hlong\.wang',address)
   for sender,recipient,from_address,to_address,label in [
       ('extra','peer',address,credentials['peer']['default_address'],'from-alias'),
       ('peer','extra',credentials['peer']['default_address'],address,'to-alias')]:
    mid='<r091-'+j['run_id']+'-'+j['label']+'-'+label+'@nan.hlong.wang>'
    raw=message(mid,from_address,to_address,label,True);submit(sender,from_address,to_address,raw)
    out['records'].append(snapshot(recipient,'INBOX',mid,wait=20))
    ensure(clients[sender],'Sent');assert clients[sender].append('Sent','(\\Seen)',None,raw)[0]=='OK'
    out['records'].append(snapshot(sender,'Sent',mid))
   out['actual_alias_SMTP_send_and_delivery']=True
  elif j['action']=='deny':
   address=j['address'];assert re.fullmatch(r'r091[-a-z0-9_]+@nan\.hlong\.wang',address)
   client=smtp('extra');denied=False;mid='<r091-'+j['run_id']+'-removed-sender@nan.hlong.wang>'
   try:
    code,reply=client.mail(address);stage='MAIL';out['removed_sender_MAIL_status']=code
    if code==250:
     assert client.rcpt(credentials['peer']['default_address'])[0]==250;stage='DATA'
     try:code,reply=client.data(message(mid,address,credentials['peer']['default_address'],'must-deny'))
     except smtplib.SMTPDataError as error:code,reply=error.smtp_code,error.smtp_error
    text=reply.decode(errors='replace').strip()
    out['removed_sender_response']={'stage':stage,'status':code,'reply':text}
    denied=code in (550,553,554) and text=='5.7.1 Sender address not authorized for this mailbox'
   finally:
    try:client.quit()
    except Exception:pass
   assert denied,'removed sender lacks the exact production authorization rejection'
   client=smtp('peer')
   try:
    assert client.mail(credentials['peer']['default_address'])[0]==250
    assert client.rcpt(credentials['peer']['default_address'])[0]==250
    code,reply=client.rcpt(address);out['removed_recipient_authenticated_submission']={'status':code,'reply':reply.decode(errors='replace')}
    assert code in (250,550,553,554),'unexpected authenticated relay recipient outcome'
    assert client.rset()[0]==250
   finally:
    try:client.quit()
    except Exception:pass
   # An authenticated MSA can relay unknown recipients without creating a local
   # mailbox. Check actual incoming permission on its separate SMTP listener.
   client=smtplib.SMTP(j['host'],25,timeout=8)
   try:
    assert client.ehlo()[0]==250;assert client.starttls(context=context)[0]==220;assert client.ehlo()[0]==250
    assert client.mail(credentials['peer']['default_address'])[0]==250
    assert client.rcpt(credentials['peer']['default_address'])[0]==250
    code,reply=client.rcpt(address);text=reply.decode(errors='replace')
    known=('Relay access denied' in text or 'User unknown' in text) and bool(re.search(r'5\.(?:1\.[01]|7\.1)\b',text))
    out['removed_recipient_inbound']={'status':code,'reply':text,'known_routing_denial':known,'same_connection_personal_positive':True}
    assert code in (550,553,554) and known,'removed recipient lacks a precise incoming routing denial'
    assert client.rset()[0]==250
   finally:
    try:client.quit()
    except Exception:pass
   ensure(clients['peer'],'INBOX');assert not clients['peer'].uid('SEARCH',None,'HEADER','Message-ID',mid)[1][0].split()
   out.update(removed_sender_rejected=True,removed_recipient_rejected=True,no_removed_sender_message_received=True)
 live();out['natural_expiry_excluded']=True;print(json.dumps(out))
except BaseException as error:
 out['failure_type']=type(error).__name__;print(json.dumps(out),flush=True);raise
finally:
 for client in clients.values():
  try:client.logout()
  except Exception:pass
'''


AD_PROXY = r'''
import json,re,sys,ldb
from samba.samdb import SamDB
from samba.auth import system_session
from samba.param import LoadParm
j=json.load(sys.stdin);assert re.fullmatch(r'[a-f0-9-]{36}',j['anchor'])
lp=LoadParm();lp.load('/etc/samba/smb.conf');db=SamDB(url='/var/lib/samba/private/sam.ldb',session_info=system_session(),lp=lp,flags=ldb.FLG_RDONLY)
rows=db.search(base=db.domain_dn(),scope=ldb.SCOPE_SUBTREE,expression='(anasIdentityAnchor='+j['anchor']+')',attrs=['mail','proxyAddresses','sAMAccountName','displayName'])
assert len(rows)==1;print(json.dumps({key:sorted(bytes(v).decode() for v in rows[0].get(key,[])) for key in ['mail','proxyAddresses','sAMAccountName','displayName']}))
'''

RETAINED_ROUTE = r'''
import json,re,subprocess,sys
j=json.load(sys.stdin);routes={}
for address in [j['removed'],j['active']]:
 assert re.fullmatch(r'[a-z0-9_.+%-]+@nan\.hlong\.wang',address)
 r=subprocess.run(['/usr/sbin/postmap','-q',address,'texthash:/etc/postfix/virtual'],capture_output=True,timeout=5)
 assert r.returncode in (0,1);routes[address]=r.stdout.decode().strip()
assert routes[j['removed']]=='' and routes[j['active']]==j['login']
print(json.dumps({'removed_route_absent':True,'active_route_matches_same_mailbox':True}))
'''


RC_PUBLIC_ID = r'''
$j=json_decode(stream_get_contents(STDIN),true,8,JSON_THROW_ON_ERROR);
if(hash_file('sha256','/var/www/html/program/lib/Roundcube/rcube_user.php')!=='6e1645af34fe4e2503ebc652d16584be7269c7d7debc2e112545f87238e97ac3')throw new RuntimeException('production user source differs');
if(!is_string($j['preferences'])||strlen($j['preferences'])>262144||!is_string($j['public_id'])||strlen($j['public_id'])<1||strlen($j['public_id'])>128)throw new RuntimeException('invalid observation');
$prefs=unserialize($j['preferences'],['allowed_classes'=>false]);
if(!is_array($prefs)||!isset($prefs['client_hash'])||!is_string($prefs['client_hash'])||$prefs['client_hash']==='')throw new RuntimeException('actual persisted public identity missing');
// get_hash() returns this existing preference. Calling it could write if it
// were absent, so this observer only decodes the actual stored value.
echo json_encode(['persisted'=>true,'matches'=>hash_equals($prefs['client_hash'],$j['public_id']),'production_user_source_verified'=>true],JSON_THROW_ON_ERROR);
'''

def actual_roundcube_identity(fixture, helper, key, public_id):
    helper.require(re.fullmatch(r'webmail_[a-f0-9]{32}',key),'actual mailbox RC key required')
    row=fixture.sql(fixture.config['roundcube_db'],f"""BEGIN READ ONLY;
SELECT row_to_json(q) FROM (SELECT user_id,username,preferences FROM public.users WHERE username='{key}') q;
ROLLBACK;""")
    helper.require(row and row['username']==key and isinstance(row['user_id'],int) and row['user_id']>0,'actual unique RC user missing')
    proof=json.loads(fixture.command(['exec','-i',fixture.prefix+'mail_webmail','php','-r',RC_PUBLIC_ID],
        stdin=json.dumps({'preferences':row['preferences'],'public_id':public_id}).encode(),timeout=10))
    helper.require(proof=={'persisted':True,'matches':True,'production_user_source_verified':True},'actual browser public identity does not match this mailbox RC user')
    return row['user_id'],proof


def main():
    os.umask(0o077);parser=argparse.ArgumentParser(description=__doc__)
    parser.add_argument('phase',choices=['seed','add','default','remove','verify'])
    for name in ['fixture','helper','output','management-state','primary-state','owner-state','peer-state']:
        parser.add_argument('--'+name,type=Path,required=True)
    parser.add_argument('--helper-sha256',required=True);parser.add_argument('--previous',type=Path)
    parser.add_argument('--resume-removal',type=Path,help='original failed remove output: observe its committed operation without replay')
    parser.add_argument('--new-address',required=True)
    args=parser.parse_args()
    require=lambda value,label: None if value else (_ for _ in ()).throw(RuntimeError(label))
    require(args.helper.is_absolute() and not args.helper.is_symlink() and
            hashlib.sha256(args.helper.read_bytes()).hexdigest()==args.helper_sha256,'reviewed helper differs')
    spec=importlib.util.spec_from_file_location('history_fixture',args.helper);h=importlib.util.module_from_spec(spec);spec.loader.exec_module(h)
    result={'schema':'anas.mail-address-history/v1','test_case':'MAILMOD-T-091','phase':args.phase,'success':False,
            'script_sha256':hashlib.sha256(Path(__file__).read_bytes()).hexdigest(),'helper_sha256':args.helper_sha256,
            'stage':'owned fixture','credential_values_or_hashes_emitted':False,'direct_DB_or_Maildir_writes':False}
    fixture=None
    try:
        config=h.read_private(args.fixture);fixture=h.Fixture(config,args.output)
        require=h.require;require(re.fullmatch(r'r091[-a-z0-9_]+@nan\.hlong\.wang',args.new_address),'unique owned test address required')
        management=h.read_private(args.management_state)
        require(management['schema']=='anas.mail-address-state/v1' and management['mode']=='permissions','actual administrator delegation evidence required')
        source={'primary':h.read_private(args.primary_state),'extra':h.read_private(args.owner_state),'peer':h.read_private(args.peer_state)}
        extra_id=management['delegated_mailbox_id'];h.uuid(extra_id)
        owner=management['subjects']['owner']['me']['anchor'];peer=management['subjects']['peer']['me']['anchor']
        require(source['extra']['credential']['mailbox_id']==extra_id and
                source['extra']['before']['mail']['session']['owner_anchor']==owner and
                source['primary']['before']['mail']['session']['owner_anchor']==owner and
                source['peer']['before']['mail']['session']['owner_anchor']==peer and owner!=peer,
                'actual native IAM/box subjects differ')
        for state in source.values():
            require(state.get('schema')=='anas.mail-restore-state/v1' and state['provider']==config['provider'],'actual native source differs')
            require(fixture.public(state['browser'],'mail','/api/me')['status']==200,'actual person session unavailable')
        browser=source['extra']['browser'];origin=urllib.parse.urlsplit(browser['origins']['mail'])
        def api(path,body=None,actor=source['extra']):
            if body is None:return fixture.public(actor['browser'],'mail',path)
            context=ssl.create_default_context(cadata=actor['browser']['ca_pem'])
            raw=socket.create_connection((config['entry_ip'],origin.port),timeout=5);tls=context.wrap_socket(raw,server_hostname=origin.hostname)
            require(tls.getpeercert(binary_form=True)==ssl.PEM_cert_to_DER_cert(actor['browser']['leaf_pem']),'actual TLS leaf differs')
            connection=http.client.HTTPSConnection(origin.hostname,origin.port,context=context,timeout=20);connection.sock=tls
            cookies=[v['name']+'='+v['value'] for v in actor['browser']['cookies'] if v['domain']==origin.hostname]
            try:
                connection.request('POST',path,json.dumps(body),{'Host':origin.netloc,'Cookie':'; '.join(cookies),
                                   'Origin':origin.geturl(),'Content-Type':'application/json'})
                response=connection.getresponse();return {'status':response.status,'body':json.loads(response.read(65536))}
            finally:connection.close()
        def view(actor=source['extra']):
            response=api('/api/addresses',actor=actor);require(response['status']==200,'current management view unavailable');return response['body']['view']
        def person_proxy():
            return json.loads(fixture.command(['exec','-i',fixture.prefix+'samba_dc','python3','-c',AD_PROXY],
                                              stdin=json.dumps({'anchor':owner}).encode(),timeout=10))
        def storage():
            ids=[h.uuid(source[role]['credential']['mailbox_id']) for role in ['primary','extra','peer']]
            require(len(set(ids))==3,'independent mailbox IDs differ incorrectly')
            sql_ids=','.join("'"+value+"'" for value in ids)
            return fixture.sql(config['mail_db'],f"""BEGIN READ ONLY;
SELECT json_build_object('mailboxes',(SELECT json_agg(row_to_json(q) ORDER BY q.id) FROM
 (SELECT id,owner_anchor,protocol_login,storage_ref,roundcube_key,created_at FROM mail.mailbox WHERE id IN ({sql_ids})) q),
 'addresses',(SELECT json_agg(row_to_json(q) ORDER BY q.address) FROM
 (SELECT address,mailbox_id,kind,is_default,state,created_at FROM mail.address WHERE mailbox_id IN ({sql_ids})) q));
ROLLBACK;""")
        current=view();box=next(box for box in current['mailboxes'] if box['id']==extra_id)
        rc_key=next(row['roundcube_key'] for row in storage()['mailboxes'] if row['id']==extra_id)
        actual_rc_user,rc_public_proof=actual_roundcube_identity(fixture,h,rc_key,management['delegated_roundcube_user_id'])
        h.private_json(fixture.private/'roundcube-identity.json',{'roundcube_user_id':actual_rc_user,'mailbox_id':extra_id,'public_id_matches_actual_persisted_preferences':True,'read_only':True})
        result['stage']='actual managed address transition'
        if args.phase=='seed':
            require(args.previous is None and not any(value['address']==args.new_address for value in current['addresses']),
                    'seed requires absent new alias and no prior run')
            state={'schema':'anas.mail-address-history-state/v1','provider':config['provider'],'run_id':secrets.token_hex(10),
                   'mailbox_id':extra_id,'new_address':args.new_address,'old_address':box['default_address'],
                   'storage_before':storage(),'person_before':person_proxy(),'records':[], 'operations':[],
                   'roundcube_user_id':actual_rc_user,'completed':[]}
        else:
            require(args.previous is not None,'previous real history state required');state=h.read_private(args.previous)
            require(state['schema']=='anas.mail-address-history-state/v1' and state['mailbox_id']==extra_id and
                    state['new_address']==args.new_address,'history state binding differs')
            expected={'add':'seed','default':'add','remove':'default','verify':'remove'}[args.phase]
            require(state['completed'][-1]==expected,'history phases must run once in order')
            require(state['roundcube_user_id']==actual_rc_user,'actual stable Roundcube user changed between history phases')
        require(args.resume_removal is None or args.phase=='remove','only the committed remove phase can be resumed')
        if args.phase in ['add','default','remove']:
            action={'add':'alias.add','default':'additional.default','remove':'alias.remove'}[args.phase]
            address=state['old_address'] if args.phase=='remove' else state['new_address']
            if args.resume_removal is not None:
                original=args.resume_removal;h.no_symlinks(original)
                require(original.is_relative_to(fixture.scope/'r091') and original!=fixture.output,'original failed output must be within this owned evidence scope')
                failed=h.read_private(original/'result.json')
                require(failed['schema']==result['schema'] and failed['phase']=='remove' and failed['success'] is False and
                        failed['stage']=='actual native folders and SMTP permission' and
                        failed['script_sha256']=='db099bd89506eaf54e6aacb55396e98c0192cf2262fbeb29252ecd56871c2dd6','original failed remove observer differs')
                actual=h.read_private(original/'private/actual-management-response.json');request,response=actual['request'],actual['response']
                require(request['action']==action and request['mailbox_id']==extra_id and request['address']==address and
                        set(request)=={'operation_id','version','action','mailbox_id','address'},'original committed removal binding differs')
                operation=h.uuid(request['operation_id'])
                audit=fixture.sql(config['mail_db'],f"""BEGIN READ ONLY;
SELECT row_to_json(q) FROM (SELECT actor_anchor,owner_anchor,operation_id,request,outcome,finished_at FROM mail.address_audit WHERE operation_id='{operation}') q;
ROLLBACK;""")
                require(audit and audit['actor_anchor']==owner and audit['owner_anchor']==owner and audit['request']==request and
                        audit['outcome']=='saved' and audit['finished_at'] is not None,'original removal lacks its completed real audit')
                # The old observer reached its native stage only after the
                # peer-conflict response check. Read that actual persisted audit
                # within the original operation window instead of repeating it.
                issued=original/'private/native-credentials.json';h.read_private(issued)
                peer_box=next(b for b in view(source['peer'])['mailboxes'] if b['kind']=='primary');h.uuid(peer_box['id'])
                end=issued.stat().st_mtime+2
                conflicts=fixture.sql(config['mail_db'],f"""BEGIN READ ONLY;
SELECT COALESCE(json_agg(row_to_json(q)),'[]'::json) FROM
(SELECT actor_anchor,owner_anchor,operation_id,request,outcome,finished_at FROM mail.address_audit
 WHERE actor_anchor='{peer}' AND owner_anchor='{peer}' AND outcome='conflict'
 AND request->>'action'='alias.add' AND request->>'address'='{address}' AND request->>'mailbox_id'='{peer_box['id']}'
 AND finished_at>=(SELECT finished_at FROM mail.address_audit WHERE operation_id='{operation}') AND finished_at<=to_timestamp({end})) q;
ROLLBACK;""")
                require(len(conflicts)==1,'original retained-address peer conflict audit is not unique')
                h.private_json(fixture.private/'original-committed-removal-proof.json',{'original_output':str(original),'operation':actual,'actual_audit':audit,'actual_peer_conflict_audit':conflicts})
                result['previous_committed_removal_and_conflict_observed_without_replay']=True
            else:
                request={'operation_id':str(uuid.uuid4()),'version':current['version'],'action':action,'mailbox_id':extra_id,'address':address}
                response=api('/api/addresses',request)
            h.private_json(fixture.private/'actual-management-response.json',{'request':request,'response':response})
            require(response['status']==200 and response['body']['directory']=='saved' and response['body']['audit']=='saved',
                    'actual managed address operation failed')
            state['operations'].append({'request':request,'response':response})
            until=time.monotonic()+60
            while True:
                response=api('/api/mailboxes');require(response['status']==200,'actual mailbox readiness observation failed')
                selected=[b for b in response['body']['mailboxes'] if b['id']==extra_id]
                if selected and selected[0]['status']=='ready':break
                require(time.monotonic()<until,'actual downstream address projection did not converge');time.sleep(0.3)
            current=view();box=next(box for box in current['mailboxes'] if box['id']==extra_id)
        require(storage()['mailboxes']==state['storage_before']['mailboxes'],'address transition rebuilt stable mailbox identity or storage')
        proxy=person_proxy();before=state['person_before']
        require({k:v for k,v in proxy.items() if k!='proxyAddresses'}=={k:v for k,v in before.items() if k!='proxyAddresses'},
                'address transition changed primary mail, login name, or personnel display name')
        expected_proxy=set(before['proxyAddresses'])
        if args.phase!='seed':expected_proxy.add('smtp:'+state['new_address'])
        if args.phase in ['remove','verify']:expected_proxy={v for v in expected_proxy if v.lower()!='smtp:'+state['old_address']}
        require(set(proxy['proxyAddresses'])==expected_proxy,'actual AD managed proxy readback differs')
        if args.phase in ['default','remove','verify']:
            require(box['default_address']==state['new_address'],'actual independent default did not change')
        if args.phase in ['remove','verify']:
            retained=[a for a in current['addresses'] if a['address']==state['old_address']]
            require(len(retained)==1 and retained[0]['state']=='retained' and retained[0]['mailbox_id']==extra_id and
                    retained[0]['removable'] is False,'ordinary alias removal did not retain its original occupancy')
            active_box=next(b for b in storage()['mailboxes'] if b['id']==extra_id)
            route_proof=json.loads(fixture.command(['exec','-i',fixture.prefix+'mail_dms','python3','-c',RETAINED_ROUTE],
                stdin=json.dumps({'removed':state['old_address'],'active':state['new_address'],'login':active_box['protocol_login']+'@mailboxes.anas.invalid'}).encode(),timeout=12))
            h.private_json(fixture.private/'actual-retained-route.json',route_proof)
            result['actual_removed_route_absent_and_current_same_mailbox_route_positive']=True
            if args.phase=='remove' and args.resume_removal is None:
                peer_view=view(source['peer']);peer_box=next(b for b in peer_view['mailboxes'] if b['kind']=='primary')
                request={'operation_id':str(uuid.uuid4()),'version':peer_view['version'],'action':'alias.add',
                         'mailbox_id':peer_box['id'],'address':state['old_address']}
                response=api('/api/addresses',request,source['peer']);require(response['status']==200 and response['body']['directory']=='conflict',
                    'removed alias was automatically transferred to another person')
                state['operations'].append({'request':request,'response':response,'actor':'peer'})
        result['stage']='fresh normal credential issuance after current projection'
        for old in source.values():
            until=time.monotonic()+60
            while True:
                ready=api('/api/mailboxes',actor=old)
                require(ready['status']==200,'actual source mailbox readiness observation failed')
                selected=[b for b in ready['body']['mailboxes'] if b['id']==old['credential']['mailbox_id']]
                if selected and selected[0]['status']=='ready':break
                require(time.monotonic()<until,'a real source mailbox did not become ready after the managed operation')
                time.sleep(0.2)
        credentials={}
        for role,old in source.items():
            # A signed challenge is issued by the real Roundcube, never HMACed
            # by the test. Its normal 60-second bound is not extended here.
            handoff=fixture.issue_handoff(old['browser'])
            reply=fixture.rpc('redeem',{key:handoff[key] for key in ['code','session_id','mailbox_id','browser_state']})
            require(reply['status']==200 and reply['body']['mailbox_id']==old['credential']['mailbox_id'],
                    'fresh ordinary handoff issuance failed; reacquire real browser challenge')
            credentials[role]=reply['body']
        h.private_json(fixture.private/'native-credentials.json',credentials)
        action={'seed':'seed','add':'roundtrip','default':'roundtrip','remove':'deny','verify':'compare'}[args.phase]
        address=state['new_address'] if args.phase=='add' else state['old_address']
        data={'action':action,'label':args.phase,'run_id':state['run_id'],'records':state['records'],
              'address':address,'credentials':credentials,**source['extra']['transport']}
        data['host']=data.pop('dms_host')
        result['stage']='actual native folders and SMTP permission'
        observed=json.loads(fixture.command(['exec','-i','--user','65532:65532',fixture.prefix+'mail_dms','python3','-c',NATIVE],
                                           stdin=json.dumps(data).encode(),timeout=65))
        h.private_json(fixture.private/'native-observation.json',observed)
        state['records'].extend(observed['records'])
        result.update({key:value for key,value in observed.items() if key!='records'})
        if args.phase in ['remove','verify']:
            result['retained_occupancy_cannot_transfer']=True
        if args.phase=='verify':
            key=next(b['roundcube_key'] for b in state['storage_before']['mailboxes'] if b['id']==extra_id)
            require(re.fullmatch(r'webmail_[a-f0-9]{32}',key),'RC stable key shape differs')
            rc=fixture.sql(config['roundcube_db'],f"""BEGIN READ ONLY;
SELECT json_build_object('users',(SELECT json_agg(user_id) FROM public.users WHERE username='{key}'),
 'identities',(SELECT json_agg(i.email ORDER BY i.email) FROM public.identities i JOIN public.users u ON u.user_id=i.user_id
 WHERE u.username='{key}' AND i.del=0));ROLLBACK;""")
            require(rc['users']==[int(state['roundcube_user_id'])],'address changes recreated the Roundcube user')
            wanted=sorted(a['address'] for a in current['addresses'] if a['mailbox_id']==extra_id and a['state']=='active')
            require(rc['identities']==wanted and state['old_address'] not in rc['identities'],
                    'fresh actual Roundcube login did not synchronize current permitted sender identities')
            result['same_Roundcube_user_with_current_permitted_From_addresses']=True
        state['completed'].append(args.phase);h.private_json(fixture.private/'state.json',state)
        result.update(stable_mailbox_protocol_storage_and_RC_key=True,actual_AD_proxy_readback=True,
                      primary_mail_and_personnel_attributes_unchanged=True,success=True)
    except BaseException as error:
        result['failure']={'stage':result['stage'],'type':type(error).__name__}
        if isinstance(error,h.GateError):result['failure']['reason']=str(error)
    finally:
        if fixture is not None:h.private_json(fixture.output/'result.json',result)
        print(json.dumps(result))
    return 0 if result['success'] else 1


if __name__=='__main__':
    raise SystemExit(main())
