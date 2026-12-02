#!/usr/bin/env python3
# TEST_CASES: MAILMOD-T-092
"""Observe real AD groups and reject their automatic group-name SMTP addresses.

The runtime owner executes this in the already owned formal fixture. Directory,
PG and Postfix observations are read only. A fresh real user checks authenticated
submission separately from incoming personal/group RCPT, with RSET and no DATA.
"""
import argparse
import hashlib
import importlib.util
import json
import os
from pathlib import Path
import re
import sys

AD = r'''
import json,re,sys,ldb
from samba.samdb import SamDB
from samba.auth import system_session
from samba.param import LoadParm
j=json.load(sys.stdin)
assert j['domain']=='nan.hlong.wang' and j['groups']==['APP_mail','APP_all']
assert re.fullmatch(r'[a-f0-9-]{36}',j['anchor'])
assert re.fullmatch(r'[a-z0-9_.+%-]+@nan\.hlong\.wang',j['personal'])
lp=LoadParm();lp.load('/etc/samba/smb.conf')
db=SamDB(url='/var/lib/samba/private/sam.ldb',session_info=system_session(),lp=lp,flags=ldb.FLG_RDONLY)
base=db.domain_dn();results=[]
for name in j['groups']:
 found=db.search(base=base,scope=ldb.SCOPE_SUBTREE,expression='(&(objectClass=group)(cn='+ldb.binary_encode(name)+'))',attrs=['cn','anasIdentityAnchor','mail','proxyAddresses'])
 assert len(found)==1 and bytes(found[0]['cn'][0]).decode()==name
 anchor=bytes(found[0]['anasIdentityAnchor'][0]).decode();assert re.fullmatch(r'[a-f0-9-]{36}',anchor)
 address=name.lower()+'@'+j['domain'];encoded=ldb.binary_encode(address)
 assert not found[0].get('mail',[]) and not found[0].get('proxyAddresses',[])
 claimed=db.search(base=base,scope=ldb.SCOPE_SUBTREE,expression='(&(objectClass=anasMailAddressClaim)(anasMailAddress='+encoded+'))',attrs=['anasMailboxID'])
 people=db.search(base=base,scope=ldb.SCOPE_SUBTREE,expression='(&(objectClass=user)(!(objectClass=computer))(|(mail='+encoded+')(proxyAddresses=smtp:'+encoded+')))',attrs=['objectGUID'])
 assert len(claimed)==0 and len(people)==0
 results.append({'name':name,'anchor':anchor,'address':address,'actual_group':True,'no_person_or_claim':True,'no_directory_mail_address':True})
person=db.search(base=base,scope=ldb.SCOPE_SUBTREE,expression='(&(objectClass=user)(!(objectClass=computer))(anasIdentityAnchor='+j['anchor']+'))',attrs=['mail'])
assert len(person)==1 and [bytes(x).decode() for x in person[0].get('mail',[])]==[j['personal']]
print(json.dumps({'groups':results,'actual_personal_mail_positive':True,'read_only':True}))
'''

POSTFIX = r'''
import json,re,subprocess,sys
j=json.load(sys.stdin);out={}
for address in [j['personal'],*j['groups']]:
 assert re.fullmatch(r'[a-z0-9_.+%-]+@nan\.hlong\.wang',address)
 r=subprocess.run(['/usr/sbin/postmap','-q',address,'texthash:/etc/postfix/virtual'],capture_output=True,timeout=5)
 assert r.returncode in (0,1)
 route=r.stdout.decode().strip();out[address]={'present':bool(route),'route':route}
assert out[j['personal']]['route']==j['native_login']
assert all(not out[address]['present'] for address in j['groups'])
print(json.dumps({'routes':out,'actual_personal_route_positive':True,'group_routes_absent':True}))
'''

SMTP = r'''
import datetime,json,re,smtplib,ssl,sys
j=json.load(sys.stdin);c=j['credential']
assert j['host']=='mailstore.nan.hlong.wang' and j['ca_file'].startswith('/certs/')
assert re.fullmatch(r'sub_[a-f0-9]{32}@mailboxes\.anas\.invalid',c['smtp_username'])
assert j['personal']==c['default_address']
def live():
 assert datetime.datetime.fromisoformat(c['expires_at'].replace('Z','+00:00'))>datetime.datetime.now(datetime.timezone.utc),'credential expired, no authorization conclusion'
live();context=ssl.create_default_context(cafile=j['ca_file'])
assert context.check_hostname and context.verify_mode==ssl.CERT_REQUIRED
client=smtplib.SMTP(j['host'],587,timeout=10);out={'actual_message_submitted':False,'tls_chain_and_hostname_verified':True,'authenticated_group_results':[],'group_results':[]}
try:
 assert client.ehlo()[0]==250;assert client.starttls(context=context)[0]==220;assert client.ehlo()[0]==250
 code,_=client.auth('XOAUTH2',lambda challenge=None:('user='+c['smtp_username']+'\x01auth=Bearer '+c['smtp_token']+'\x01\x01') if challenge is None else '',initial_response_ok=True)
 assert code==235;out['actual_AUTH_accepted']=True
 assert client.mail(j['personal'])[0]==250;assert client.rcpt(j['personal'])[0]==250
 out['same_connection_personal_RCPT_accepted']=True
 for address in j['groups']:
  assert re.fullmatch(r'app_(mail|all)@nan\.hlong\.wang',address)
  code,reply=client.rcpt(address)
  out['authenticated_group_results'].append({'address':address,'status':code,'reply':reply.decode(errors='replace')})
  assert code in (250,550,553,554),'unexpected authenticated relay recipient outcome'
 assert client.rset()[0]==250;out['RSET_succeeded_without_DATA']=True
 # Authenticated submission may legitimately relay an address without a local
 # mailbox. It is not proof that an AD group became a local mailing list.
 client.quit();client=smtplib.SMTP(j['host'],25,timeout=10)
 assert client.ehlo()[0]==250;assert client.starttls(context=context)[0]==220;assert client.ehlo()[0]==250
 assert client.mail(j['personal'])[0]==250;assert client.rcpt(j['personal'])[0]==250
 out['same_inbound_connection_personal_RCPT_accepted']=True
 for address in j['groups']:
  code,reply=client.rcpt(address);text=reply.decode(errors='replace')
  known_reason=('Relay access denied' in text or 'User unknown' in text) and bool(re.search(r'5\.(?:1\.[01]|7\.1)\b',text))
  out['group_results'].append({'address':address,'status':code,'reply':text,'known_routing_denial':known_reason})
  assert code in (550,553,554) and known_reason,'actual inbound group recipient lacks a precise terminal routing denial'
 assert client.rset()[0]==250;out['inbound_RSET_succeeded_without_DATA']=True
 live();out['natural_expiry_excluded']=True
except BaseException as error:
 out['failure_type']=type(error).__name__;print(json.dumps(out),flush=True);raise
finally:
 try:client.quit()
 except Exception:pass
print(json.dumps(out))
'''

def main():
    os.umask(0o077);p=argparse.ArgumentParser(description=__doc__)
    for name in ['fixture','helper','state','output']:p.add_argument('--'+name,type=Path,required=True)
    p.add_argument('--helper-sha256',required=True);a=p.parse_args()
    assert not a.helper.is_symlink() and hashlib.sha256(a.helper.read_bytes()).hexdigest()==a.helper_sha256
    spec=importlib.util.spec_from_file_location('owned_mail_helpers',a.helper);h=importlib.util.module_from_spec(spec);spec.loader.exec_module(h)
    result={'schema':'anas.mail-company-group-routing/v1','test_case':'MAILMOD-T-092','success':False,'stage':'owned fixture guard',
            'script_sha256':hashlib.sha256(Path(__file__).read_bytes()).hexdigest(),'helper_sha256':a.helper_sha256,
            'directory_or_database_writes':False,'SMTP_DATA_sent':False,'credential_values_or_hashes_emitted':False};f=None
    try:
        cfg=h.read_private(a.fixture);f=h.Fixture(cfg,a.output);before=f.healthy_dependencies();state=h.read_private(a.state)
        h.require(state['schema']=='anas.mail-restore-state/v1' and state['source_workspace']==str(f.workspace) and state['source_prefix']==f.prefix,'fresh state belongs to another fixture')
        h.require(state['mail_sha256']==cfg['mail_sha256'] and state['core_sha256']==cfg['core_sha256'],'production implementation differs')
        person=f.public(state['browser'],'mail','/api/me');h.require(person['status']==200,'fresh actual user is unavailable')
        anchor=h.uuid(person['body']['anchor']);box=h.uuid(state['browser']['mailbox_id']);credential=state['credential'];personal=credential['default_address']
        h.require(credential['mailbox_id']==box and person['body']['mail']==personal and re.fullmatch(r'[a-z0-9_.+%-]+@nan\.hlong\.wang',personal),'personal primary binding differs')
        result['stage']='actual AD groups and absence of person claims'
        directory=json.loads(f.command(['exec','-i',f.prefix+'samba_dc','python3','-c',AD],stdin=json.dumps({'domain':cfg['domain'],'groups':['APP_mail','APP_all'],'anchor':anchor,'personal':personal}).encode(),timeout=15))
        addresses=[x['address'] for x in directory['groups']];h.private_json(f.private/'directory.json',directory)
        result['stage']='actual PG and Postfix route comparison'
        quoted=','.join("'"+x+"'" for x in addresses)
        rows=f.sql(cfg['mail_db'],f"""BEGIN READ ONLY;
SELECT json_build_object('group_address_count',(SELECT count(*) FROM mail.address WHERE address IN ({quoted})),
 'primary',(SELECT row_to_json(q) FROM (SELECT m.id,m.owner_anchor,m.kind,m.protocol_login,a.address FROM mail.mailbox m JOIN mail.address a ON a.mailbox_id=m.id WHERE m.id='{box}' AND a.address='{personal}' AND a.state='active') q));
ROLLBACK;""")
        primary=rows['primary'];h.require(rows['group_address_count']==0 and primary and primary['id']==box and primary['owner_anchor']==anchor and primary['kind']=='primary','group address was projected or primary binding differs')
        login=primary['protocol_login']+'@mailboxes.anas.invalid';h.require(credential['username']==login,'fresh protocol identity differs')
        routes=json.loads(f.command(['exec','-i',f.prefix+'mail_dms','python3','-c',POSTFIX],stdin=json.dumps({'personal':personal,'groups':addresses,'native_login':login}).encode(),timeout=20))
        h.private_json(f.private/'routes.json',{'postgres':rows,'postfix':routes})
        result['stage']='one real authenticated SMTP connection without DATA'
        native=json.loads(f.command(['exec','-i','--user','65532:65532',f.prefix+'mail_dms','python3','-c',SMTP],stdin=json.dumps({'host':state['transport']['dms_host'],'ca_file':state['transport']['ca_file'],'credential':credential,'personal':personal,'groups':addresses}).encode(),timeout=40))
        h.private_json(f.private/'native.json',native);h.require(f.healthy_dependencies()==before,'dependencies changed while checking group routing')
        result.update(success=True,actual_directory_groups=2,no_person_claim_or_mail_projection=True,actual_group_routes_absent=True,
                      actual_personal_route_and_same_connection_RCPT_positive=True,actual_group_RCPT_denials=[x['status'] for x in native['group_results']],
                      actual_SMTP_AUTH=True,authenticated_submission_group_RCPT_statuses=[x['status'] for x in native['authenticated_group_results']],
                      authenticated_relay_acceptance_is_not_local_group_delivery=True,actual_inbound_personal_positive_and_precise_group_routing_denial=True,
                      RSET_without_DATA=True,natural_expiry_excluded=True,healthy_dependencies_unchanged=True)
    except BaseException as e:
        result['failure']={'type':type(e).__name__,'stage':result['stage']}
        if f:h.private_json(f.private/'failure.json',{'type':type(e).__name__,'reason':str(e)})
    if f:h.private_json(f.output/'result.json',result)
    print(json.dumps(result),flush=True);return 0 if result['success'] else 1
if __name__=='__main__':raise SystemExit(main())
