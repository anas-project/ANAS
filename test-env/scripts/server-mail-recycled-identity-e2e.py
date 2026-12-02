#!/usr/bin/env python3
# TEST_CASES: MAILMOD-T-091
"""R002 same username/new anchor after the actual T090 deletion.

The runtime owner alone runs this in the owned guest. Only the already-deleted
synthetic nan_mail_delete may be recreated through the real LDAP server. Its
anchor is assigned by the production directory service, never by this test.
"""
import argparse
import hashlib
import importlib.util
import json
import os
from pathlib import Path
import re
import secrets
import time

DIRECTORY = r'''
import base64,json,os,re,sys,uuid,ldb
from samba.samdb import SamDB
from samba.credentials import Credentials,DONT_USE_KERBEROS
from samba.param import LoadParm
from samba import gensec
j=json.load(sys.stdin)
text=lambda value: bytes(value).decode('utf-8') if isinstance(value,(bytes,bytearray)) else str(value)
assert j['username']=='nan_mail_delete' and j['address']=='nan_mail_delete@nan.hlong.wang'
assert j['domain_dn']=='DC=nan,DC=hlong,DC=wang' and re.fullmatch(r'anas-mail-lab-[a-f0-9]{12}',j['vm_id'])
assert re.fullmatch(r'[a-f0-9-]{36}',j['old_anchor'])
lp=LoadParm();lp.load('/etc/samba/smb.conf');assert lp.get('realm').upper()=='NAN.HLONG.WANG'
def credentials(username,password):
 c=Credentials();c.guess(lp);c.set_username(username);c.set_password(password)
 c.set_realm('NAN.HLONG.WANG');c.set_domain(lp.get('workgroup'));c.set_kerberos_state(DONT_USE_KERBEROS)
 c.set_gensec_features(c.get_gensec_features()|gensec.FEATURE_SEAL);return c
db=SamDB(url='ldap://127.0.0.1',credentials=credentials(os.environ['SAMBA_DC_ADMINISTRATOR_NAME'],os.environ['SAMBA_DC_ADMINISTRATOR_PASSWORD']),lp=lp)
base=j['domain_dn'];assert str(db.domain_dn()).lower()==base.lower()
dn='CN=nan_mail_delete,OU=People,'+base;marker='ANAS isolated T091 recycled identity '+j['vm_id']
attrs=['anasIdentityAnchor','objectGUID','objectSid','sAMAccountName','mail','proxyAddresses','description','userAccountControl','memberOf']
def person():
 rows=db.search(base='OU=People,'+base,scope=ldb.SCOPE_SUBTREE,expression='(&(objectClass=user)(sAMAccountName=nan_mail_delete))',attrs=attrs)
 assert len(rows)<=1
 if not rows:return None
 row=rows[0];assert str(row.dn).lower()==dn.lower()
 out={k:[bytes(v).decode() for v in row.get(k,[])] for k in attrs if k not in ['objectGUID','objectSid']}
 out['objectGUID']=str(uuid.UUID(bytes_le=bytes(row['objectGUID'][0])))
 out['objectSid']=base64.b64encode(bytes(row['objectSid'][0])).decode()
 return out
def claim():
 attrs=['anasMailOwnerAnchor','anasMailboxID','anasMailAddress','anasMailState','anasMailAddressKind']
 rows=db.search(base=base,scope=ldb.SCOPE_SUBTREE,expression='(&(objectClass=anasMailAddressClaim)(anasMailAddress=nan_mail_delete@nan.hlong.wang))',attrs=attrs)
 assert len(rows)==1;out={k:[bytes(v).decode() for v in rows[0].get(k,[])] for k in attrs}
 assert out['anasMailOwnerAnchor']==[j['old_anchor']] and out['anasMailAddressKind']==['primary']
 return out
def all_claims():
 attrs=['anasMailOwnerAnchor','anasMailboxID','anasMailAddress','anasMailState','anasMailAddressKind']
 rows=db.search(base=base,scope=ldb.SCOPE_SUBTREE,expression='(&(objectClass=anasMailAddressClaim)(anasMailOwnerAnchor='+j['old_anchor']+'))',attrs=attrs)
 result=[{k:[bytes(v).decode() for v in row.get(k,[])] for k in attrs} for row in rows]
 assert result and all(row['anasMailOwnerAnchor']==[j['old_anchor']] for row in result)
 return sorted(result,key=lambda row:row['anasMailAddress'])
before=person();before_claim=claim();before_claims=all_claims();operation=j['operation']
groups=db.search(base='OU=Groups,'+base,scope=ldb.SCOPE_SUBTREE,expression='(&(objectClass=group)(sAMAccountName=APP_mail))',attrs=['anasIdentityAnchor','member'])
assert len(groups)==1 and [bytes(v).decode() for v in groups[0].get('anasIdentityAnchor',[])]==[j['allow_group_anchor']]
if operation=='create':
 assert before is None and isinstance(j['new_password'],str) and len(j['new_password'])>=24
 db.newuser(j['username'],j['new_password'],userou='OU=People',givenname='Recycled',surname='T091',mailaddress=j['address'],description=marker)
 m=ldb.Message();m.dn=groups[0].dn;m['member']=ldb.MessageElement(dn,ldb.FLAG_MOD_ADD,'member');db.modify(m)
elif operation=='delete':
 assert before and before['anasIdentityAnchor']==[j['new_anchor']] and before['description']==[marker]
 assert before['objectGUID']==j['new_guid'] and j['new_anchor']!=j['old_anchor'];db.delete(ldb.Dn(db,dn))
elif operation not in ['read','bind']:raise RuntimeError('unsupported owned directory action')
after=person();after_claim=claim();after_claims=all_claims();assert before_claim==after_claim and before_claims==after_claims
password_valid=False;admitted=False
if after:
 admitted=bool(db.search(base=groups[0].dn,scope=ldb.SCOPE_BASE,expression='(member:1.2.840.113556.1.4.1941:='+ldb.binary_encode(dn)+')',attrs=[]))
 if operation=='bind':
  assert after['anasIdentityAnchor']==[j['new_anchor']] and after['description']==[marker]
  assert int(after['userAccountControl'][0])&2==0 and admitted
  actual=SamDB(url='ldap://127.0.0.1',credentials=credentials(j['username'],j['new_password']),lp=lp)
  own=actual.search(base=dn,scope=ldb.SCOPE_BASE,attrs=['anasIdentityAnchor'])
  assert len(own)==1 and text(own[0]['anasIdentityAnchor'][0])==j['new_anchor'];password_valid=True
print(json.dumps({'before':before,'after':after,'claim':after_claim,'all_old_owner_claims':after_claims,'actual_APP_mail_admitted':admitted,'actual_password_bind_succeeded':password_valid}))
'''

HISTORY = r'''
import email,hashlib,json,os,re,stat,sys
j=json.load(sys.stdin);assert re.fullmatch(r'store_[a-f0-9]{32}',j['storage_ref'])
root='/var/mail/'+j['storage_ref'];assert os.path.isdir(root) and not os.path.islink(root)
rows=[]
for directory,dirs,files in os.walk(root,followlinks=False):
 assert not any(os.path.islink(os.path.join(directory,d)) for d in dirs)
 if os.path.basename(directory) not in ['cur','new']:continue
 for name in sorted(files):
  full=os.path.join(directory,name);mode=os.lstat(full).st_mode
  assert stat.S_ISREG(mode) and not stat.S_ISLNK(mode)
  raw=open(full,'rb').read();assert len(raw)<32*1024*1024
  message=email.message_from_bytes(raw)
  rows.append({'relative':os.path.relpath(full,root),'bytes':len(raw),'sha256':hashlib.sha256(raw).hexdigest(),'message_id':message.get('Message-ID','')})
  assert len(rows)<5000
if j['require_t090']:assert rows and any(r['message_id'].startswith('<t090-') for r in rows)
print(json.dumps({'storage_ref':j['storage_ref'],'messages':sorted(rows,key=lambda r:r['relative'])}))
'''

def main():
    os.umask(0o077)
    p=argparse.ArgumentParser(description=__doc__)
    p.add_argument('phase',choices=['baseline','recreate','verify','cleanup'])
    for name in ['fixture','helper','delete-output','directory-input','output']:
        p.add_argument('--'+name,type=Path,required=True)
    p.add_argument('--helper-sha256',required=True)
    p.add_argument('--baseline',type=Path)
    p.add_argument('--created',type=Path)
    p.add_argument('--browser-input',type=Path)
    p.add_argument('--browser-result',type=Path)
    a=p.parse_args()
    assert a.helper.is_absolute() and not a.helper.is_symlink() and hashlib.sha256(a.helper.read_bytes()).hexdigest()==a.helper_sha256
    spec=importlib.util.spec_from_file_location('r002_owned_replay',a.helper)
    h=importlib.util.module_from_spec(spec);spec.loader.exec_module(h)
    result={'schema':'anas.mail-recycled-identity/v1','test_case':'MAILMOD-T-091','phase':a.phase,'success':False,
            'checks':[],'credential_values_or_hashes_emitted':False,'script_sha256':hashlib.sha256(Path(__file__).read_bytes()).hexdigest(),
            'helper_sha256':a.helper_sha256}
    f=None
    try:
        config=h.read_private(a.fixture);h.require(config['provider']=='casdoor','this actual quarantine case is Casdoor')
        f=h.Fixture(config,a.output)
        for file in [value for value in [a.delete_output,a.directory_input,a.helper,a.baseline,a.created,a.browser_input,a.browser_result] if value is not None]:
            h.no_symlinks(file);h.require(file.is_relative_to(f.scope) or file.is_relative_to(Path('/opt/anas-mail-formal-'+config['vm_id'][-12:])),'input outside owned fixture')
        prior=h.read_private(a.delete_output/'summary.json');old=h.read_private(a.delete_output/'private/affected-state.json')
        identity=h.read_private(a.directory_input)
        h.require(prior['passed'] is True and prior['case']=='delete' and prior['checks']['actual_person_deleted_without_recreating_old_identity'] is True,'real T090 deletion was not completed')
        h.require(prior['mail_sha256']==config['mail_sha256'] and old['source_workspace']==str(f.workspace),'deleted source is another baseline')
        h.require(identity['username']=='nan_mail_delete' and identity['domain_dn']=='DC=nan,DC=hlong,DC=wang','exact disposable person required')
        old_anchor=identity['owner_anchor'];h.uuid(old_anchor);old_box=old['credential']['mailbox_id'];h.uuid(old_box)
        request={k:identity[k] for k in ['username','domain_dn','allow_group_anchor']}
        request.update(old_anchor=old_anchor,vm_id=config['vm_id'],address='nan_mail_delete@nan.hlong.wang')
        def directory(operation,**extra):
            raw=f.command(['exec','-i',f.prefix+'samba_dc','/usr/bin/python3','-c',DIRECTORY],
                          stdin=json.dumps({**request,'operation':operation,**extra}).encode(),timeout=20)
            return json.loads(raw)
        def storage(new_anchor=None):
            if new_anchor:h.uuid(new_anchor)
            owners="'"+old_anchor+"'"+(", '"+new_anchor+"'" if new_anchor else '')
            mail=f.sql(config['mail_db'],f"""BEGIN READ ONLY;
SELECT json_build_object('mailboxes',COALESCE((SELECT json_agg(row_to_json(x) ORDER BY x.id) FROM
 (SELECT id,owner_anchor,kind,protocol_login,storage_ref,roundcube_key,created_at,state FROM mail.mailbox
  WHERE owner_anchor IN ({owners}) OR id='{old_box}') x),'[]'::json),
 'address',(SELECT row_to_json(x) FROM (SELECT address,mailbox_id,kind,state,is_default,created_at
  FROM mail.address WHERE address='nan_mail_delete@nan.hlong.wang') x),
 'addresses',COALESCE((SELECT json_agg(row_to_json(x) ORDER BY x.address) FROM
  (SELECT a.address,a.mailbox_id,a.kind,a.state,a.is_default,a.created_at FROM mail.address a JOIN mail.mailbox m ON m.id=a.mailbox_id
   WHERE m.owner_anchor IN ({owners}) OR m.id='{old_box}') x),'[]'::json));
ROLLBACK;""")
            boxes=[b for b in mail['mailboxes'] if b['id']==old_box]
            h.require(len(boxes)==1 and boxes[0]['owner_anchor']==old_anchor,'old mailbox ownership was transferred')
            old_boxes=[b for b in mail['mailboxes'] if b['owner_anchor']==old_anchor]
            h.require(1<=len(old_boxes)<=16 and sum(b['kind']=='primary' for b in old_boxes)==1,'bounded old person mailbox inventory required')
            for box in old_boxes:h.require(re.fullmatch(r'webmail_[a-f0-9]{32}',box['roundcube_key']),'old RC stable key differs')
            keys=','.join("'"+b['roundcube_key']+"'" for b in old_boxes)
            rc=f.sql(config['roundcube_db'],f"""BEGIN READ ONLY;
SELECT json_build_object('users',COALESCE((SELECT json_agg(row_to_json(x) ORDER BY x.username) FROM
 (SELECT user_id,username,mail_host,created,language,preferences FROM public.users WHERE username IN ({keys})) x),'[]'::json),
 'identities',COALESCE((SELECT json_agg(row_to_json(x) ORDER BY x.user_id,x.identity_id) FROM
 (SELECT i.user_id,i.identity_id,i.name,i.email,i.standard,i.del FROM public.identities i JOIN public.users u ON u.user_id=i.user_id WHERE u.username IN ({keys})) x),'[]'::json));
ROLLBACK;""")
            h.require(len(rc['users'])==len(old_boxes) and {v['username'] for v in rc['users']}=={b['roundcube_key'] for b in old_boxes},'an old real Roundcube identity is absent or duplicated')
            histories={}
            for box in old_boxes:
                histories[box['id']]=json.loads(f.command(['exec','-i',f.prefix+'mail_dms','python3','-c',HISTORY],
                    stdin=json.dumps({**box,'require_t090':box['id']==old_box}).encode(),timeout=15))
            h.require(mail['address'] and mail['address']['mailbox_id']==old_box,'old primary occupancy was transferred or removed')
            return {'mail':mail,'roundcube':rc,'history':histories[old_box],'histories':histories}
        def casdoor():
            item=f.inspect('casdoor_dirwatch');env=dict(v.split('=',1) for v in item['Config']['Env'] if '=' in v)
            database=env.get('CASDOOR_DB_NAME','');h.require(re.fullmatch(r'[a-z][a-z0-9_]{0,62}',database),'exact Casdoor database binding missing')
            query="""BEGIN READ ONLY;
SELECT COALESCE(json_agg(row_to_json(x)),'[]'::json) FROM
 (SELECT owner,name,id,external_id,is_forbidden,is_deleted FROM public."user" WHERE owner='anas' AND name='nan_mail_delete') x;
ROLLBACK;"""
            raw=f.command(['exec','-i',f.prefix+'postgres','/bin/sh','-c',
                           'PGPASSWORD="$POSTGRES_PASSWORD" exec psql -X -qAt -w -v ON_ERROR_STOP=1 -h 127.0.0.1 -U "$POSTGRES_USER" -d "$1"',
                           'private-r002-read',database],stdin=query.encode(),timeout=8)
            rows=json.loads(raw);h.require(len(rows)==1 and rows[0]['external_id']==old_anchor,'old IAM identity binding was changed')
            return rows[0]
        if a.phase=='baseline':
            observed=directory('read');h.require(observed['after'] is None,'T090 disposable username was not actually deleted')
            deadline=time.monotonic()+90;provider=casdoor()
            while not provider['is_forbidden'] and time.monotonic()<deadline:
                print(json.dumps({'phase':'waiting-for-actual-deleted-IAM-revocation'}),flush=True);time.sleep(2);provider=casdoor()
            value={'schema':'anas.mail-recycled-baseline/v1','old_anchor':old_anchor,'old_mailbox_id':old_box,
                   'workspace':str(f.workspace),'mail_sha256':config['mail_sha256'],'core_sha256':config['core_sha256'],
                   'directory':observed,'storage':storage(),'casdoor':provider}
            h.require(value['casdoor']['is_forbidden'],'deleted old IAM identity is not forbidden')
            h.private_json(f.private/'baseline.json',value)
            result['old_owner_mailbox_count']=len(value['storage']['histories'])
            result['checks']=['actual_T090_delete_confirmed','all_old_owner_mailboxes_RC_identities_and_existing_message_bytes_observed','old_primary_actual_T090_message_bytes_preserved','old_IAM_external_anchor_retained_and_forbidden']
        else:
            h.require(a.baseline is not None,'immutable deleted-person baseline required')
            baseline=h.read_private(a.baseline)
            h.require(baseline['schema']=='anas.mail-recycled-baseline/v1' and baseline['old_anchor']==old_anchor
                      and baseline['workspace']==str(f.workspace) and baseline['mail_sha256']==config['mail_sha256'],'baseline mismatch')
            if a.phase=='recreate':
                h.require(a.browser_input is not None,'original private disposable login input required')
                password='Aa1!'+secrets.token_urlsafe(32);created={'schema':'anas.mail-recycled-created/v1','old_anchor':old_anchor,
                     'old_mailbox_id':old_box,'workspace':str(f.workspace),'mail_sha256':config['mail_sha256'],'new_password':password}
                # Keep the exact owned creation input even if a later observation fails.
                h.private_json(f.private/'creation-intent.json',created)
                mutation=directory('create',new_password=password);h.private_json(f.private/'actual-directory-create.json',mutation)
                deadline=time.monotonic()+90;observed=None
                while time.monotonic()<deadline:
                    observed=directory('read');person=observed['after']
                    if person and len(person.get('anasIdentityAnchor',[]))==1:break
                    print(json.dumps({'phase':'waiting-for-production-anchor'}),flush=True);time.sleep(2)
                h.require(observed and observed['after'] and len(observed['after'].get('anasIdentityAnchor',[]))==1,'production directory anchor was not assigned')
                person=observed['after'];new_anchor=person['anasIdentityAnchor'][0];h.uuid(new_anchor);h.require(new_anchor!=old_anchor,'recreated person reused old anchor')
                h.require(person['mail']==[request['address']] and observed['actual_APP_mail_admitted'],'new real directory identity lacks intended address/admission')
                binding=directory('bind',new_password=password,new_anchor=new_anchor);h.require(binding['actual_password_bind_succeeded'],'real new password did not bind')
                created.update(new_anchor=new_anchor,new_guid=person['objectGUID'],directory=binding)
                h.private_json(f.private/'created.json',created)
                browser=h.read_private(a.browser_input)
                h.require(browser['username']=='nan_mail_delete' and browser['provider']=='casdoor','exact disposable browser input required')
                browser.update(password=password,expected_new_anchor=new_anchor,old_anchor=old_anchor,old_mailbox_id=old_box)
                h.private_json(f.private/'new-browser-input.json',browser)
                result['checks']=['new_person_created_through_actual_LDAP_server','same_username_received_distinct_production_anchor',
                                  'new_password_validated_by_actual_LDAP_bind','new_person_has_actual_APP_mail_admission','old_primary_claim_was_not_modified']
            else:
                h.require(a.created is not None,'actual recreated-person evidence required');created=h.read_private(a.created)
                h.require(created['schema']=='anas.mail-recycled-created/v1' and created['old_anchor']==old_anchor
                          and created['workspace']==str(f.workspace),'created identity provenance differs')
                new_anchor=created['new_anchor'];h.uuid(new_anchor);h.require(new_anchor!=old_anchor,'same anchor cannot satisfy recycled identity')
                if a.phase=='cleanup':
                    removed=directory('delete',new_anchor=new_anchor,new_guid=created['new_guid'])
                    h.require(removed['after'] is None,'only recreated synthetic person cleanup failed')
                    result['checks']=['only_exact_new_anchor_and_GUID_deleted_through_actual_LDAP','old_mail_claim_unchanged']
                else:
                    h.require(a.browser_result is not None,'fresh actual IAM/browser evidence required')
                    browser=h.read_private(a.browser_result)
                    h.require(browser['schema']=='anas.mail-recycled-browser/v1' and browser['success'] is True
                              and browser['old_anchor']==old_anchor and browser['expected_new_anchor']==new_anchor
                              and browser.get('iam_login_rejected') is True
                              and browser.get('iam_rejection_class') in ['credential_rejected','identity_policy_rejected']
                              and browser.get('actual_login_status') in [200,401,403]
                              and browser.get('no_old_cookies_imported') is True
                              and browser.get('no_Go_session_issued') is True,'fresh browser proof mismatched')
                    h.require(browser.get('explicit_identity_denial') is (browser['iam_rejection_class']=='identity_policy_rejected'),
                              'IAM response classification does not match the actual browser observation')
                    binding=directory('bind',new_password=created['new_password'],new_anchor=new_anchor)
                    h.require(binding['actual_password_bind_succeeded'],'new directory credentials are not independently valid')
                    now=storage(new_anchor);before=baseline['storage']
                    stable=['id','owner_anchor','kind','protocol_login','storage_ref','roundcube_key','created_at']
                    old_before={b['id']:b for b in before['mail']['mailboxes'] if b['owner_anchor']==old_anchor}
                    old_now={b['id']:b for b in now['mail']['mailboxes'] if b['owner_anchor']==old_anchor}
                    h.require(set(old_before)==set(old_now)==set(before['histories'])==set(now['histories']),'old owner mailbox inventory changed')
                    for box_id,old_box_row in old_before.items():
                        h.require({k:old_box_row[k] for k in stable}=={k:old_now[box_id][k] for k in stable},'an old stable mail identity changed')
                        existing={message['relative']:message for message in now['histories'][box_id]['messages']}
                        h.require(all(existing.get(message['relative'])==message for message in before['histories'][box_id]['messages']),
                                  'an old mailbox message was modified or removed')
                    old_addresses=[v for v in before['mail']['addresses'] if v['mailbox_id'] in old_before]
                    now_addresses=[v for v in now['mail']['addresses'] if v['mailbox_id'] in old_before]
                    h.require(old_addresses==now_addresses and binding['all_old_owner_claims']==baseline['directory']['all_old_owner_claims'],
                              'an old address or retained claim changed')
                    h.require(now['roundcube']==before['roundcube'],'an original RC user or sender identity was inherited or modified')
                    stores={b['storage_ref'] for b in old_before.values()};rc_keys={b['roundcube_key'] for b in old_before.values()}
                    h.require(all(b['storage_ref'] not in stores and b['roundcube_key'] not in rc_keys
                                  for b in now['mail']['mailboxes'] if b['owner_anchor']==new_anchor),'new anchor shares an old private storage or RC identity')
                    provider=casdoor();h.require(provider['id']==baseline['casdoor']['id'] and provider['is_forbidden'],'IAM replaced or revived old identity')
                    # These live observations establish the original R002
                    # invariants independently of which IAM diagnostic path is
                    # exposed. Persist them before waiting for that diagnostic.
                    h.private_json(f.private/'after.json',{'directory':binding,'storage':now,'casdoor':provider,'browser':browser})
                    # Read the production watcher diagnostic from its actual bound
                    # volume without exec tools or changing its health status.
                    # R002 does not require one particular global health branch.
                    item=f.inspect('casdoor_dirwatch');mounts=[m for m in item['Mounts'] if m.get('Destination')=='/data/anas-dirwatch']
                    h.require(len(mounts)==1 and mounts[0]['Type']=='bind','exact dirwatch persistent binding required')
                    root=Path(mounts[0]['Source']);h.no_symlinks(root);h.require(root.is_relative_to(f.workspace/'data'),'dirwatch state outside owned workspace')
                    deadline=time.monotonic()+90;health=json.loads((root/'health.json').read_text())
                    observations=[{'observed_at_unix_seconds':time.time(),'health':health}]
                    while time.monotonic()<deadline and not(health.get('ready') is False and 'directory identity conflict' in health.get('last_error','')
                                                            and 'nan_mail_delete' in health.get('last_error','')):
                        print(json.dumps({'phase':'waiting-for-actual-IAM-recycled-identity-quarantine'}),flush=True);time.sleep(2)
                        health=json.loads((root/'health.json').read_text())
                        observations.append({'observed_at_unix_seconds':time.time(),'health':health})
                    conflict_observed=health.get('ready') is False and 'directory identity conflict' in health.get('last_error','') and 'nan_mail_delete' in health.get('last_error','')
                    h.private_json(f.private/'dirwatch-diagnostic.json',{'observation_window_seconds':90,
                        'identity_conflict_branch_observed':conflict_observed,'observations':observations})
                    result['dirwatch_diagnostic']={'identity_conflict_branch_observed':conflict_observed,
                        'last_ready':health.get('ready'),'observation_count':len(observations),
                        'last_error_present':bool(health.get('last_error')),'not_an_R002_requirement_gate':True}
                    result['old_owner_mailbox_count']=len(old_before)
                    result['iam_rejection_class']=browser['iam_rejection_class']
                    result['generic_credential_rejection_is_not_standalone_identity_proof']=True
                    result['checks']=['fresh_actual_IAM_attempt_used_new_valid_directory_password_without_old_cookies',
                                      'actual_IAM_kept_old_external_identity_forbidden',
                                      'all_old_owner_mailbox_storage_RC_users_identities_and_existing_message_bytes_unchanged',
                                      'new_production_anchor_never_received_any_old_mailbox_or_private_storage','all_old_owner_address_claims_unchanged']
        result['success']=True
    except BaseException as error:
        result['failure']={'type':type(error).__name__}
        if f is not None:h.private_json(f.private/'failure.json',{'message':str(error)})
    finally:
        if f is not None:h.private_json(f.output/'result.json',result)
        print(json.dumps(result),flush=True)
    return 0 if result['success'] else 1

if __name__=='__main__':raise SystemExit(main())
