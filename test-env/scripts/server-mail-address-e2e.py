#!/usr/bin/env python3
# TEST_CASES: MAILMOD-T-091
"""Read actual AD/PG/Postfix/Dovecot/Roundcube state around address UI tests.

All mutations for the first phases are ordinary HTTP/UI operations in the
companion browser runner. The runtime owner runs this helper in its exact VM.
No controlled API response or direct directory/database write can satisfy it.
"""
import argparse
import base64
import importlib.util
import json
import os
from pathlib import Path
import re
import sys
import time


AD_READ = r'''
import base64,json,re,sys,ldb
from samba.samdb import SamDB
from samba.auth import system_session
from samba.param import LoadParm
j=json.load(sys.stdin);assert len(j['anchors'])==3 and all(re.fullmatch(r'[a-f0-9-]{36}',v) for v in j['anchors'])
lp=LoadParm();lp.load('/etc/samba/smb.conf')
db=SamDB(url='/var/lib/samba/private/sam.ldb',session_info=system_session(),lp=lp,flags=ldb.FLG_RDONLY)
base=db.domain_dn()
attrs=['objectGUID','objectSid','mS-DS-ConsistencyGuid','anasIdentityAnchor','sAMAccountName','mail','proxyAddresses',
       'displayName','description','employeeID','employeeType','userAccountControl','memberOf']
binary={'objectGUID','objectSid','mS-DS-ConsistencyGuid'}
def row(item,wanted):
 out={}
 for key in wanted:
  out[key]=sorted([base64.b64encode(bytes(v)).decode() if key in binary else bytes(v).decode() for v in item.get(key,[])])
 return out
people={}
for anchor in j['anchors']:
 found=db.search(base=base,scope=ldb.SCOPE_SUBTREE,expression='(anasIdentityAnchor='+anchor+')',attrs=attrs)
 assert len(found)==1;people[anchor]=row(found[0],attrs)
claim_attrs=['anasMailboxID','anasMailOwnerAnchor','anasMailConfigVersion','anasMailAddress','anasMailAddressKind','anasMailState','anasMailOperationID','anasMailOperationState']
claims=[row(v,claim_attrs) for v in db.search(base=base,scope=ldb.SCOPE_SUBTREE,expression='(objectClass=anasMailAddressClaim)',attrs=claim_attrs)]
box_attrs=['anasMailboxID','anasMailOwnerAnchor','anasMailboxKind','anasMailDefaultAddress','anasMailState','anasMailConfigVersion']
boxes=[row(v,box_attrs) for v in db.search(base=base,scope=ldb.SCOPE_SUBTREE,expression='(objectClass=anasMailbox)',attrs=box_attrs)]
count=len(db.search(base=base,scope=ldb.SCOPE_SUBTREE,expression='(&(objectClass=user)(!(objectClass=computer)))',attrs=['objectGUID']))
print(json.dumps({'people':people,'claims':claims,'mailboxes':boxes,'actual_directory_user_count':count}))
'''


DMS_READ = r'''
import json,re,subprocess,sys
j=json.load(sys.stdin);out={'mailboxes':{},'addresses':{}}
for box in j['mailboxes']:
 assert re.fullmatch(r'mbx_[a-f0-9]{32}',box['protocol_login'])
 assert re.fullmatch(r'store_[a-f0-9]{32}',box['storage_ref'])
 user=box['protocol_login']+'@mailboxes.anas.invalid'
 r=subprocess.run(['/usr/bin/doveadm','user',user],capture_output=True,timeout=8)
 assert r.returncode==0
 fields={}
 for line in r.stdout.decode().splitlines():
  parts=line.split()
  if len(parts)==2:fields[parts[0]]=parts[1]
 assert fields.get('mail_path')=='/var/mail/'+box['storage_ref']
 out['mailboxes'][box['id']]={'protocol_login':user,'storage_ref':box['storage_ref'],'actual_userdb_storage_matched':True}
for address in j['addresses']:
 value=address['address'];assert re.fullmatch(r'[a-z0-9_.+%-]+@nan\.hlong\.wang',value)
 r=subprocess.run(['/usr/sbin/postmap','-q',value,'texthash:/etc/postfix/virtual'],capture_output=True,timeout=5)
 assert r.returncode in [0,1]
 route=r.stdout.decode().strip();out['addresses'][value]={'route':route,'status':r.returncode}
print(json.dumps(out))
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
    os.umask(0o077)
    parser=argparse.ArgumentParser(description=__doc__)
    parser.add_argument('phase',choices=['baseline','verify-permissions','verify-race'])
    parser.add_argument('--fixture',type=Path,required=True)
    parser.add_argument('--subjects',type=Path,required=True,help='private role -> actual T087 state path mapping')
    parser.add_argument('--helper',type=Path,required=True)
    parser.add_argument('--helper-sha256',required=True)
    parser.add_argument('--output',type=Path,required=True)
    parser.add_argument('--baseline',type=Path)
    parser.add_argument('--browser-state',type=Path)
    args=parser.parse_args()
    import hashlib
    def sha(path):return hashlib.sha256(Path(path).read_bytes()).hexdigest()
    assert args.helper.is_absolute() and not args.helper.is_symlink() and sha(args.helper)==args.helper_sha256
    spec=importlib.util.spec_from_file_location('owned_restore_helpers',args.helper)
    helper=importlib.util.module_from_spec(spec);spec.loader.exec_module(helper)
    result={'schema':'anas.mail-address-state-proof/v1','test_case':'MAILMOD-T-091','phase':args.phase,'success':False,
            'script_sha256':sha(__file__),'helper_sha256':args.helper_sha256,'stage':'owned resource guard',
            'direct_directory_or_database_writes':False,'credential_values_or_hashes_emitted':False}
    fixture=None
    try:
        config=helper.read_private(args.fixture);fixture=helper.Fixture(config,args.output)
        subject_files=helper.read_private(args.subjects)
        helper.require(set(subject_files)=={'admin','owner','peer'},'three exact subject roles required')
        source={role:helper.read_private(file) for role,file in subject_files.items()}
        subjects={}
        for role,state in source.items():
            helper.require(state.get('schema')=='anas.mail-restore-state/v1' and state['provider']==config['provider'],
                           'actual IAM private state differs')
            response=fixture.public(state['browser'],'mail','/api/me')
            helper.require(response['status']==200 and isinstance(response['body'],dict),'actual Go session is unavailable')
            person=response['body'];helper.uuid(person['anchor'])
            subjects[role]={'me':person,'source_mailbox_id':state['browser']['mailbox_id']}
        anchors=[subjects[role]['me']['anchor'] for role in ['admin','owner','peer']]
        helper.require(len(set(anchors))==3,'three distinct actual people required')
        result['stage']='actual directory and storage observation'
        directory=json.loads(fixture.command(['exec','-i',fixture.prefix+'samba_dc','python3','-c',AD_READ],
                            stdin=json.dumps({'anchors':anchors}).encode(),timeout=20))
        literals=','.join("'"+value+"'" for value in anchors)
        mail=fixture.sql(config['mail_db'],f"""BEGIN READ ONLY;
SELECT json_build_object('pg_now',clock_timestamp(),
 'mailboxes',COALESCE((SELECT json_agg(row_to_json(q) ORDER BY q.id) FROM
  (SELECT id,owner_anchor,kind,protocol_login,storage_ref,roundcube_key,state,created_at,authorization_epoch
   FROM mail.mailbox WHERE owner_anchor IN ({literals})) q),'[]'::json),
 'addresses',COALESCE((SELECT json_agg(row_to_json(q) ORDER BY q.address) FROM
  (SELECT a.address,a.mailbox_id,a.kind,a.state,a.is_default,a.created_at FROM mail.address a
   JOIN mail.mailbox m ON m.id=a.mailbox_id WHERE m.owner_anchor IN ({literals})) q),'[]'::json),
 'projections',COALESCE((SELECT json_agg(row_to_json(q) ORDER BY q.mailbox_id) FROM
  (SELECT x.mailbox_id,x.revision,x.applied_revision,x.fingerprint,x.last_error FROM mail.mailbox_projection x
   JOIN mail.mailbox m ON m.id=x.mailbox_id WHERE m.owner_anchor IN ({literals})) q),'[]'::json));
ROLLBACK;""")
        for box in mail['mailboxes']:
            helper.require(re.fullmatch(r'webmail_[a-f0-9]{32}',box['roundcube_key']),'private RC key differs')
        helper.require(len(mail['mailboxes'])>=3,'actual mailbox baseline is incomplete')
        keys=','.join("'"+box['roundcube_key']+"'" for box in mail['mailboxes'])
        roundcube=fixture.sql(config['roundcube_db'],f"""BEGIN READ ONLY;
SELECT json_build_object('users',COALESCE((SELECT json_agg(row_to_json(q) ORDER BY q.user_id) FROM
 (SELECT user_id,username,mail_host,created,language FROM public.users WHERE username IN ({keys})) q),'[]'::json),
 'identities',COALESCE((SELECT json_agg(row_to_json(q) ORDER BY q.user_id,q.email) FROM
 (SELECT i.user_id,i.email,i.standard,i.del FROM public.identities i JOIN public.users u ON u.user_id=i.user_id
  WHERE u.username IN ({keys})) q),'[]'::json));
ROLLBACK;""")
        dms=json.loads(fixture.command(['exec','-i',fixture.prefix+'mail_dms','python3','-c',DMS_READ],
                                      stdin=json.dumps(mail).encode(),timeout=45))
        snapshot={'schema':'anas.mail-address-observation/v1','provider':config['provider'],
                  'subjects':subjects,'directory':directory,'mail':mail,'roundcube':roundcube,'dms':dms,
                  'mail_sha256':config['mail_sha256'],'core_sha256':config['core_sha256']}
        helper.private_json(fixture.private/'snapshot.json',snapshot)
        if args.phase!='baseline':
            helper.require(args.baseline is not None and args.browser_state is not None,'original baseline and actual browser state required')
            before=helper.read_private(args.baseline);browser=helper.read_private(args.browser_state)
            helper.require(before['schema']==snapshot['schema'] and browser['schema']=='anas.mail-address-state/v1',
                           'address evidence schema differs')
            helper.require(before['mail_sha256']==snapshot['mail_sha256'] and before['subjects']==snapshot['subjects'],
                           'production implementation or people changed during address operations')
            helper.require(directory['actual_directory_user_count']==before['directory']['actual_directory_user_count'],
                           'address operation created or deleted an AD login user')
            for anchor in anchors:
                a,b=before['directory']['people'][anchor],directory['people'][anchor]
                helper.require({key:value for key,value in a.items() if key!='proxyAddresses'}==
                               {key:value for key,value in b.items() if key!='proxyAddresses'},
                               'address operation changed unrelated personnel attributes')
            old_boxes={box['id']:box for box in before['mail']['mailboxes']}
            new_boxes={box['id']:box for box in mail['mailboxes']}
            stable=['id','owner_anchor','kind','protocol_login','storage_ref','roundcube_key','created_at']
            for box_id,box in old_boxes.items():
                helper.require(box_id in new_boxes and all(new_boxes[box_id][key]==box[key] for key in stable),
                               'existing mailbox identity or storage was recreated')
            for address in mail['addresses']:
                route=dms['addresses'][address['address']]['route']
                expected=new_boxes[address['mailbox_id']]['protocol_login']+'@mailboxes.anas.invalid' if address['state']=='active' else ''
                helper.require(route==expected,'actual Postfix route differs from current PG ownership')
                found=[claim for claim in directory['claims'] if claim['anasMailAddress']==[address['address']]]
                helper.require(len(found)==1 and found[0]['anasMailboxID']==[address['mailbox_id']] and
                               found[0]['anasMailOwnerAnchor']==[new_boxes[address['mailbox_id']]['owner_anchor']] and
                               found[0]['anasMailState']==[address['state']], 'actual AD address claim differs from PG/DMS')
            for projection in mail['projections']:
                helper.require(projection['revision']==projection['applied_revision'] and not projection['last_error'],
                               'actual DMS projection not confirmed')
            operations=browser['operations'];ids=sorted({helper.uuid(item['request']['operation_id']) for item in operations})
            op_literals=','.join("'"+value+"'" for value in ids)
            audits=fixture.sql(config['mail_db'],f"""BEGIN READ ONLY;
SELECT COALESCE(json_agg(row_to_json(q) ORDER BY q.id),'[]'::json) FROM
(SELECT id,actor_anchor,owner_anchor,operation_id,request,outcome,finished_at FROM mail.address_audit
 WHERE operation_id IN ({op_literals})) q;
ROLLBACK;""")
            helper.private_json(fixture.private/'operation-audit.json',audits)
            expected=[item for item in operations if item['response']['status']==200]
            helper.require(len(audits)==len(expected),'actual address audit count differs from authenticated operation attempts')
            expected_keys={'operation_id','version','action','address','mailbox_id'}
            for row in audits:
                matches=[item for item in expected if item['request']==row['request'] and
                         item['actor']==row['actor_anchor'] and item['owner']==row['owner_anchor']]
                helper.require(matches and set(row['request']).issubset(expected_keys) and row['finished_at'] is not None and
                               any(item['response']['body']['directory']==row['outcome'] for item in matches),
                               'actual operation audit binding or outcome differs')
            raw=json.dumps(audits)
            for state in source.values():
                for cookie in state['browser']['cookies']:
                    helper.require(cookie['value'] not in raw,'audit contains a private session credential')
                for key in ['access_token','smtp_token','refresh_token']:
                    helper.require(state['credential'][key] not in raw,'audit contains a native credential')
            if args.phase=='verify-permissions':
                helper.require(browser['mode']=='permissions','wrong browser phase')
                added=set(new_boxes)-set(old_boxes);box_id=browser['delegated_mailbox_id']
                helper.require(added=={box_id} and new_boxes[box_id]['owner_anchor']==subjects['owner']['me']['anchor'],
                               'administrator delegation did not create exactly one target-owned mailbox')
                owner=subjects['owner']['me']['anchor'];wanted={browser['addresses']['additional'],browser['addresses']['alias']}
                for anchor in anchors:
                    prior=set(before['directory']['people'][anchor]['proxyAddresses'])
                    current=set(directory['people'][anchor]['proxyAddresses'])
                    delta={'smtp:'+value for value in wanted} if anchor==owner else set()
                    helper.require(current==prior|delta,'managed proxyAddresses delta is not exact')
                additional=new_boxes[box_id];rc=[row for row in roundcube['users'] if row['username']==additional['roundcube_key']]
                actual_user,public_id_proof=actual_roundcube_identity(fixture,helper,additional['roundcube_key'],browser['delegated_roundcube_user_id'])
                helper.require(len(rc)==1 and rc[0]['user_id']==actual_user,
                               'actual browser RC user is not the independent mailbox user')
                helper.private_json(fixture.private/'roundcube-identity.json',{'schema':'anas.mail-actual-roundcube-identity/v1',
                    'mailbox_id':box_id,'roundcube_key':additional['roundcube_key'],'roundcube_user_id':actual_user,
                    'public_id_matched_actual_persisted_preferences':True,'read_only':True})
                primary=next(box for box in mail['mailboxes'] if box['owner_anchor']==owner and box['kind']=='primary')
                main=[row for row in roundcube['users'] if row['username']==primary['roundcube_key']]
                helper.require(len(main)==1 and main[0]['user_id']!=rc[0]['user_id'],'independent mailbox reused primary Roundcube user')
                identities={row['email'] for row in roundcube['identities'] if row['user_id']==rc[0]['user_id'] and row['del']==0}
                helper.require(identities==wanted,'current independent mailbox exposes another mailbox sender identity')
                result.update(exact_delegated_mailbox_and_alias=True,actual_AD_proxy_readback=True,
                              no_AD_login_user_created=True,unrelated_person_attributes_unchanged=True,
                              separate_Roundcube_user_and_sender_identities=True,actual_browser_public_identity_matches_persisted_Roundcube_user=True)
            else:
                helper.require(browser['mode']=='race','wrong browser phase')
                address=browser['addresses']['race'];winner=browser['race']['winner'];owner=subjects[winner]['me']['anchor']
                active=[entry for entry in mail['addresses'] if entry['address']==address and entry['state']=='active']
                helper.require(len(active)==1 and new_boxes[active[0]['mailbox_id']]['owner_anchor']==owner,
                               'concurrent address has more than one effective owner')
                helper.require(set(new_boxes)==set(old_boxes),'alias race created or deleted a mailbox')
                for anchor in anchors:
                    prior=set(before['directory']['people'][anchor]['proxyAddresses']);current=set(directory['people'][anchor]['proxyAddresses'])
                    helper.require(current==prior|({'smtp:'+address} if anchor==owner else set()),
                                   'race changed more than the winning personal proxy value')
                result.update(actual_AD_PG_Postfix_single_owner=True,request_replay_preserves_mailbox_count=True)
            result.update(actual_PG_audits_bound_and_secret_free=True,stable_mailbox_protocol_storage_and_RC_keys=True,
                          actual_Dovecot_storage_and_Postfix_routes_match=True)
        result['success']=True
    except BaseException as error:
        result['failure']={'stage':result['stage'],'type':type(error).__name__}
        if isinstance(error,helper.GateError):result['failure']['reason']=str(error)
    finally:
        if fixture is not None:helper.private_json(fixture.output/'result.json',result)
        print(json.dumps(result))
    return 0 if result['success'] else 1


if __name__=='__main__':
    raise SystemExit(main())
