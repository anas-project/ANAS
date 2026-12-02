#!/usr/bin/env python3
# TEST_CASES: MAILMOD-T-091
"""Owned DMS interruption and actual address-operation retry observation.

The owner executes baseline -> pause -> browser recovery (waits) -> resume ->
browser immutable retry -> verify. Only pause/resume mutate the two explicitly
guarded containers; directory/PG observations are read-only throughout.
"""
import argparse
import hashlib
import importlib.util
import json
import os
from pathlib import Path
import re
import time


DIRECTORY = r'''
import json,re,sys,ldb
from samba.samdb import SamDB
from samba.auth import system_session
from samba.param import LoadParm
j=json.load(sys.stdin);assert re.fullmatch(r'[a-f0-9-]{36}',j['owner']) and re.fullmatch(r'[a-f0-9-]{36}',j['mailbox'])
assert re.fullmatch(r'r091[-a-z0-9_]+@nan\.hlong\.wang',j['address'])
lp=LoadParm();lp.load('/etc/samba/smb.conf');db=SamDB(url='/var/lib/samba/private/sam.ldb',session_info=system_session(),lp=lp,flags=ldb.FLG_RDONLY)
base=db.domain_dn()
def rows(expression,attrs):
 return [{key:sorted(bytes(v).decode() for v in row.get(key,[])) for key in attrs} for row in db.search(base=base,scope=ldb.SCOPE_SUBTREE,expression=expression,attrs=attrs)]
person=rows('(anasIdentityAnchor='+j['owner']+')',['anasIdentityAnchor','sAMAccountName','mail','proxyAddresses','displayName','userAccountControl'])
boxes=rows('(&(objectClass=anasMailbox)(anasMailOwnerAnchor='+j['owner']+'))',['anasMailboxID','anasMailOwnerAnchor','anasMailConfigVersion','anasMailState','anasMailDefaultAddress','anasMailQuotaState'])
claims=rows('(&(objectClass=anasMailAddressClaim)(anasMailAddress='+j['address']+'))',['anasMailboxID','anasMailOwnerAnchor','anasMailConfigVersion','anasMailState','anasMailOperationID','anasMailOperationState'])
assert len(person)==1
print(json.dumps({'person':person[0],'boxes':boxes,'claims':claims}))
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
    parser.add_argument('phase',choices=['baseline','pause','resume','verify'])
    for name in ['fixture','helper','owner-state','output']:
        parser.add_argument('--'+name,type=Path,required=True)
    parser.add_argument('--helper-sha256',required=True)
    parser.add_argument('--address',required=True)
    parser.add_argument('--baseline',type=Path)
    parser.add_argument('--browser-state',type=Path)
    args=parser.parse_args()
    assert args.helper.is_absolute() and not args.helper.is_symlink()
    assert hashlib.sha256(args.helper.read_bytes()).hexdigest()==args.helper_sha256
    spec=importlib.util.spec_from_file_location('owned_recovery_helpers',args.helper)
    h=importlib.util.module_from_spec(spec);spec.loader.exec_module(h)
    result={'schema':'anas.mail-address-recovery/v1','test_case':'MAILMOD-T-091','phase':args.phase,'success':False,
            'script_sha256':hashlib.sha256(Path(__file__).read_bytes()).hexdigest(),'helper_sha256':args.helper_sha256,
            'stage':'owned fixture','credential_values_or_hashes_emitted':False,'direct_directory_or_PG_writes':False}
    fixture=None
    try:
        config=h.read_private(args.fixture);fixture=h.Fixture(config,args.output);source=h.read_private(args.owner_state)
        h.require(source.get('schema')=='anas.mail-restore-state/v1' and source['provider']==config['provider'],'actual native person state required')
        h.require(re.fullmatch(r'r091[-a-z0-9_]+@nan\.hlong\.wang',args.address),'owned synthetic new address required')
        owner=h.uuid(source['before']['mail']['session']['owner_anchor']);box=h.uuid(source['credential']['mailbox_id'])
        def sql():
            return fixture.sql(config['mail_db'],f"""BEGIN READ ONLY;
SELECT json_build_object('pg_epoch',pg_postmaster_start_time(),
 'recorded_epoch',(SELECT postgres_started_at FROM mail.runtime_start WHERE singleton),
 'mailboxes',(SELECT json_agg(row_to_json(q) ORDER BY q.id) FROM
  (SELECT id,owner_anchor,protocol_login,storage_ref,roundcube_key,created_at FROM mail.mailbox WHERE owner_anchor='{owner}') q),
 'projection',(SELECT row_to_json(q) FROM (SELECT mailbox_id,revision,applied_revision,directory_version,fingerprint,last_error
  FROM mail.mailbox_projection WHERE mailbox_id='{box}') q),
 'address',(SELECT row_to_json(q) FROM (SELECT address,mailbox_id,kind,state FROM mail.address WHERE address='{args.address}') q));
ROLLBACK;""")
        def directory():
            return json.loads(fixture.command(['exec','-i',fixture.prefix+'samba_dc','python3','-c',DIRECTORY],
                                              stdin=json.dumps({'owner':owner,'mailbox':box,'address':args.address}).encode(),timeout=15))
        def container(suffix):
            data=fixture.inspect(suffix)
            return {'id':data['Id'],'image':data['Image'],'started_at':data['State']['StartedAt'],
                    'running':data['State']['Running'],'health':data['State'].get('Health',{}).get('Status')}
        if args.phase=='baseline':
            h.require(args.baseline is None and args.browser_state is None,'baseline must be new')
            fixture.healthy_dependencies();before={'schema':'anas.mail-address-recovery-baseline/v1',
                'provider':config['provider'],'owner':owner,'mailbox':box,'address':args.address,
                'mail_sha256':config['mail_sha256'],'sql':sql(),'directory':directory(),
                'mail':container('mail'),'dms':container('mail_dms')}
            h.require(before['sql']['address'] is None and not before['directory']['claims'],'recovery address already exists')
            h.private_json(fixture.private/'baseline.json',before);result['actual_healthy_baseline_saved']=True
        else:
            h.require(args.baseline is not None,'real baseline required');before=h.read_private(args.baseline)
            h.require(before['schema']=='anas.mail-address-recovery-baseline/v1' and before['owner']==owner and
                      before['mailbox']==box and before['address']==args.address and before['mail_sha256']==config['mail_sha256'],
                      'recovery baseline identity differs')
            for suffix,key in [('mail','mail'),('mail_dms','dms')]:
                current=container(suffix);h.require(current['id']==before[key]['id'] and current['image']==before[key]['image'],
                                                  'an owned container was replaced independently')
            h.require(sql()['pg_epoch']==before['sql']['pg_epoch'],'PostgreSQL restarted during address recovery')
            if args.phase=='pause':
                fixture.healthy_dependencies()
                fixture.command(['stop','--time','5',fixture.prefix+'mail_dms'],timeout=15)
                h.require(container('mail_dms')['running'] is False and container('mail')['running'] is True,
                          'only the intended owned DMS did not stop')
                h.require(fixture.public(source['browser'],'mail','/api/me')['status']==200,
                          'actual person/session admission stopped with DMS')
                result['only_owned_DMS_stopped_for_downstream_fault']=True
            else:
                h.require(args.browser_state is not None,'actual browser pending/final state required')
                browser=h.read_private(args.browser_state)
                h.require(browser.get('schema')=='anas.mail-address-state/v1' and browser.get('mode')=='recovery' and
                          browser['recovery']['mailbox_id']==box and browser['recovery']['address']==args.address,
                          'browser recovery binding differs')
                request=browser['recovery']['request'];operation=h.uuid(request['operation_id'])
                h.require(request['action']=='alias.add' and request['mailbox_id']==box and request['address']==args.address,
                          'actual request changed')
                ad=directory();database=sql()
                h.require(len(ad['claims'])==1 and ad['claims'][0]['anasMailboxID']==[box] and
                          ad['claims'][0]['anasMailOwnerAnchor']==[owner] and ad['claims'][0]['anasMailState']==['active'] and
                          ad['claims'][0]['anasMailOperationID']==[operation], 'actual AD write did not bind the pending operation')
                h.require(database['mailboxes']==before['sql']['mailboxes'],'address retry rebuilt mailbox identity or storage')
                h.require({k:v for k,v in ad['person'].items() if k!='proxyAddresses'}==
                          {k:v for k,v in before['directory']['person'].items() if k!='proxyAddresses'},
                          'address recovery changed unrelated personnel attributes')
                h.require(set(ad['person']['proxyAddresses'])==set(before['directory']['person']['proxyAddresses'])|{'smtp:'+args.address},
                          'actual proxyAddresses delta is not one managed alias')
                h.require(len(ad['boxes'])==len(before['directory']['boxes']),'retry duplicated an AD mailbox resource')
                if args.phase=='resume':
                    result['stage']='actual durable pending operation before restart'
                    h.require(container('mail_dms')['running'] is False,'downstream outage was not present')
                    h.require(browser['recovery']['pending_status']=='pending' and browser['recovery']['credential_issuance']==
                              {'status':401,'body':{'error':'credential-denied'}},'actual pending state did not deny issuance')
                    target=[entry for entry in ad['boxes'] if entry['anasMailboxID']==[box]]
                    h.require(len(target)==1,'one actual target AD mailbox required')
                    projection=database['projection']
                    h.require(projection['revision']!=projection['applied_revision'] or bool(projection['last_error']) or
                              target[0]['anasMailConfigVersion']!=[projection['directory_version']],
                              'actual downstream projection does not show a pending/current-version mismatch')
                    h.private_json(fixture.private/'actual-pending.json',{'directory':ad,'database':database,'request':request})
                    # Same PostgreSQL: this is durable address recovery, not the
                    # separate startup epoch revocation tested by T087.
                    fixture.command(['restart','--time','5',fixture.prefix+'mail'],timeout=15)
                    fixture.command(['start',fixture.prefix+'mail_dms'],timeout=15)
                    until=time.monotonic()+70
                    while True:
                        dms=container('mail_dms')
                        try:go=fixture.public(source['browser'],'mail','/api/me')['status']==200
                        except (OSError,ValueError):go=False
                        if dms['running'] and dms['health']=='healthy' and go:break
                        h.require(time.monotonic()<until,'owned DMS/Mail did not recover normally');time.sleep(0.3)
                    h.require(container('mail')['started_at']!=before['mail']['started_at'] and
                              container('mail_dms')['started_at']!=before['dms']['started_at'], 'actual owned services did not restart')
                    h.require(sql()['pg_epoch']==before['sql']['pg_epoch'],'PG restart confounded address recovery')
                    h.private_json(fixture.private/'resume.json',{'action':'resume-complete','operation_id':operation})
                    result.update(actual_AD_operation_persisted=True,unready_current_projection_observed=True,
                                  actual_same_PG_Mail_restart_and_DMS_resume=True,actual_person_session_remained_valid=True)
                else:
                    result['stage']='actual replay convergence and independent readback'
                    fixture.healthy_dependencies();h.require(len(browser['operations'])==2,'exact one lost reply and one immutable retry required')
                    h.require(all(item['request']==request and item['response']['body']['directory']=='saved' for item in browser['operations']),
                              'actual retry request or result changed')
                    projection=database['projection'];h.require(projection['revision']==projection['applied_revision'] and not projection['last_error'],
                                                                'actual downstream application not confirmed')
                    h.require(database['address'] and database['address']['state']=='active' and database['address']['mailbox_id']==box,
                              'actual PG address did not converge to its original target')
                    target=next(entry for entry in database['mailboxes'] if entry['id']==box)
                    actual_rc_user,rc_public_proof=actual_roundcube_identity(fixture,h,target['roundcube_key'],browser['recovery']['roundcube_user_id'])
                    h.private_json(fixture.private/'roundcube-identity.json',{'mailbox_id':box,'roundcube_user_id':actual_rc_user,'public_id_matches_actual_persisted_preferences':True,'read_only':True})
                    route=fixture.command(['exec',fixture.prefix+'mail_dms','/usr/sbin/postmap','-q',args.address,
                                           'texthash:/etc/postfix/virtual']).decode().strip()
                    h.require(route==target['protocol_login']+'@mailboxes.anas.invalid','actual Postfix address route differs')
                    audits=fixture.sql(config['mail_db'],f"""BEGIN READ ONLY;
SELECT COALESCE(json_agg(row_to_json(q) ORDER BY q.id),'[]'::json) FROM
(SELECT id,actor_anchor,owner_anchor,operation_id,request,outcome,finished_at FROM mail.address_audit
 WHERE operation_id='{operation}') q;ROLLBACK;""")
                    h.require(len(audits)==2 and all(row['actor_anchor']==owner and row['owner_anchor']==owner and row['request']==request and
                              row['outcome']=='saved' and row['finished_at'] is not None for row in audits),
                              'actual durable audit did not record the same two attempts')
                    raw=json.dumps(audits)
                    for cookie in source['browser']['cookies']:h.require(cookie['value'] not in raw,'audit contains private cookie')
                    h.private_json(fixture.private/'actual-converged.json',{'directory':ad,'database':database,'audits':audits})
                    result.update(one_original_mailbox_and_one_alias=True,actual_AD_PG_DMS_converged=True,
                                  same_operation_replayed_without_extra_resource=True,actual_secret_free_audit_confirmed=True,
                                  actual_Roundcube_opened_after_recovery=True)
        result['success']=True
    except BaseException as error:
        result['failure']={'stage':result['stage'],'type':type(error).__name__}
        if isinstance(error,h.GateError):result['failure']['reason']=str(error)
    finally:
        if fixture is not None:h.private_json(fixture.output/'result.json',result)
        print(json.dumps(result))
    return 0 if result['success'] else 1


if __name__=='__main__':
    raise SystemExit(main())
