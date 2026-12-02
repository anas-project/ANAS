#!/usr/bin/env python3
# TEST_CASES: MAILMOD-T-092
"""Owned formal Samba LDAP changes paired with the real Roundcube browser.

The owner invokes snapshot/change/primary/restore serially and always invokes
restore from its browser-coordinator finally block. Only one existing synthetic
person and two newly reserved groups may change. The production Mail consumer
reads its own read-only event mount and refreshes authoritative LDAPS normally.
"""
import argparse
import hashlib
import importlib.util
import json
import os
from pathlib import Path
import re
import stat
import time


def require(value, message):
    if not value:
        raise RuntimeError(message)


def private(path):
    require(path.is_absolute() and path.resolve()==path and not any(p.is_symlink() for p in [path,*path.parents]),'canonical private path required')
    info=path.stat()
    require(stat.S_ISREG(info.st_mode) and info.st_uid==os.geteuid() and stat.S_IMODE(info.st_mode)==0o600 and info.st_nlink==1 and info.st_size<=1048576,'private file identity differs')
    return json.loads(path.read_text())


def put(path,value):
    with path.open('x') as stream:
        os.fchmod(stream.fileno(),0o600)
        json.dump(value,stream,indent=2);stream.write('\n')


LDAP = r'''
import base64,json,os,re,sys,time,uuid
import ldb
from samba import gensec
from samba.credentials import Credentials,DONT_USE_KERBEROS
from samba.dcerpc import security
from samba.ndr import ndr_unpack
from samba.param import LoadParm
from samba.samdb import SamDB
def text(value):return bytes(value).decode('utf-8') if isinstance(value,(bytes,bytearray)) else str(value)
j=json.load(sys.stdin);suffix=j['suffix'];assert re.fullmatch(r'[a-f0-9]{12}',suffix)
assert os.environ['SAMBA_DC_REALM']=='NAN.HLONG.WANG'
base='DC=nan,DC=hlong,DC=wang';people='OU=People,'+base;groups='OU=Groups,'+base
lp=LoadParm();lp.load_default();creds=Credentials();creds.guess(lp)
creds.set_domain(lp.get('workgroup'));creds.set_realm(os.environ['SAMBA_DC_REALM'])
creds.set_username(os.environ['SAMBA_DC_ADMINISTRATOR_NAME']);creds.set_password(os.environ['SAMBA_DC_ADMINISTRATOR_PASSWORD'])
creds.set_kerberos_state(DONT_USE_KERBEROS);creds.set_gensec_features(creds.get_gensec_features()|gensec.FEATURE_SEAL)
db=SamDB(url='ldap://127.0.0.1',credentials=creds,lp=lp);assert str(db.domain_dn()).casefold()==base.casefold()
attrs=['objectGUID','objectSid','sAMAccountName','anasIdentityAnchor','displayName','department','telephoneNumber','primaryGroupID','memberOf','mail']
rows=db.search(base=people,expression='(&(objectClass=user)(sAMAccountName=nan_mail_peer))',attrs=attrs)
assert len(rows)==1;person=rows[0];dn=str(person.dn)
anchor=text(person['anasIdentityAnchor'][0]).lower();assert anchor==j['person_anchor']
names=['Mail Acceptance Child '+suffix,'Mail Acceptance Parent '+suffix]
group_dns=['CN='+name+','+groups for name in names];marker='ANAS owned directory acceptance '+suffix
def one(dn,attributes):
 try:rows=db.search(base=dn,scope=ldb.SCOPE_BASE,attrs=attributes)
 except ldb.LdbError as error:
  if error.args[0]==ldb.ERR_NO_SUCH_OBJECT:return None
  raise
 assert len(rows)==1;return rows[0]
def replace(dn,values):
 change=ldb.Message();change.dn=ldb.Dn(db,dn)
 for key,value in values.items():change[key]=ldb.MessageElement(value,ldb.FLAG_MOD_REPLACE,key)
 db.modify(change)
def group_info(dn):
 row=one(dn,['anasIdentityAnchor','objectSid','cn','description','member'])
 if row is None:return None
 assert text(row['description'][0])==marker
 anchors=row.get('anasIdentityAnchor',[])
 anchor=text(anchors[0]).lower() if len(anchors)==1 else None
 if anchor is not None:assert re.fullmatch(r'[a-f0-9]{8}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{12}',anchor)
 return {'id':anchor,'name':text(row['cn'][0]),
         'sid':str(ndr_unpack(security.dom_sid,bytes(row['objectSid'][0]))),'members':[text(value) for value in row.get('member',[])]}
def member(dn,value,add):
 row=one(dn,['member']);assert row is not None
 exists=any(text(item).casefold()==value.casefold() for item in row.get('member',[]))
 if exists==add:return
 change=ldb.Message();change.dn=ldb.Dn(db,dn);change['member']=ldb.MessageElement([value],ldb.FLAG_MOD_ADD if add else ldb.FLAG_MOD_DELETE,'member');db.modify(change)
phase=j['phase'];out={'schema':'anas.mail-directory-proof/v1','phase':phase,'applied':False,'person_anchor':anchor,'ldap_network_mutation':True}
if phase=='snapshot':
 assert all(one(group_dn,['cn']) is None for group_dn in group_dns)
 original={key:[base64.b64encode(bytes(value)).decode() for value in person.get(key,[])] for key in ['displayName','department','telephoneNumber','primaryGroupID']}
 sid=str(ndr_unpack(security.dom_sid,bytes(person['objectSid'][0]))).rsplit('-',1)[0]+'-'+text(person['primaryGroupID'][0])
 primary=db.search(base=base,expression='(&(objectClass=group)(objectSid='+sid+'))',attrs=['member']);assert len(primary)==1
 out.update(applied=True,before={'schema':out['schema'],'person_anchor':anchor,'person_dn':dn,'person_guid':str(uuid.UUID(bytes_le=bytes(person['objectGUID'][0]))),
             'attributes':original,'primary_group_dn':str(primary[0].dn),'primary_group_explicit_member':any(text(v).casefold()==dn.casefold() for v in primary[0].get('member',[]))})
else:
 before=j['before'];assert before['schema']==out['schema'] and before['person_anchor']==anchor and before['person_dn']==dn
 assert str(uuid.UUID(bytes_le=bytes(person['objectGUID'][0])))==before['person_guid']
 if phase=='change':
  assert all(one(group_dn,['cn']) is None for group_dn in group_dns)
  for index,group_dn in enumerate(group_dns):
   db.add({'dn':group_dn,'objectClass':['top','group'],'sAMAccountName':'mail_accept_'+str(index)+'_'+suffix,'groupType':'-2147483646','description':marker})
  member(group_dns[0],dn,True);member(group_dns[1],group_dns[0],True)
  display='Mail Acceptance Changed '+suffix
  replace(dn,{'displayName':[display],'department':['Mail Acceptance Department '+suffix],'telephoneNumber':['+1 555 010 0920']})
  actual=one(dn,['displayName','department','telephoneNumber']);assert text(actual['displayName'][0])==display
  deadline=time.monotonic()+25
  while True:
   actual_groups=[group_info(group_dn) for group_dn in group_dns]
   if all(group and group['id'] for group in actual_groups):break
   assert time.monotonic()<deadline,'production anchor worker did not assign both real group anchors'
   time.sleep(.25)
  out.update(applied=True,display_name=display,groups=[{key:group_info(group_dn)[key] for key in ['id','name']} for group_dn in group_dns])
 elif phase=='primary':
  child,parent=[group_info(group_dn) for group_dn in group_dns];assert child and parent
  member(group_dns[0],dn,True);rid=child['sid'].rsplit('-',1)[1]
  replace(dn,{'primaryGroupID':[rid]});member(group_dns[0],dn,False)
  actual=one(dn,['primaryGroupID']);assert text(actual['primaryGroupID'][0])==rid
  assert not any(value.casefold()==dn.casefold() for value in group_info(group_dns[0])['members'])
  out.update(applied=True,primary_group_changed=True,explicit_child_member_removed=True)
 elif phase=='restore':
  original={key:[base64.b64decode(value) for value in values] for key,values in before['attributes'].items()}
  current=one(dn,['primaryGroupID']);old=original['primaryGroupID'][0].decode()
  if text(current['primaryGroupID'][0])!=old:
   member(before['primary_group_dn'],dn,True);replace(dn,{'primaryGroupID':[old]})
  replace(dn,{key:value for key,value in original.items() if key!='primaryGroupID'})
  member(before['primary_group_dn'],dn,before['primary_group_explicit_member'])
  for group_dn in reversed(group_dns):
   if group_info(group_dn) is not None:db.delete(group_dn)
  actual=one(dn,list(original));assert all([bytes(v) for v in actual.get(key,[])]==values for key,values in original.items())
  assert all(one(group_dn,['cn']) is None for group_dn in group_dns)
  out.update(applied=True,original_attributes_restored=True,owned_groups_absent=True)
 else:raise AssertionError('unsupported phase')
print(json.dumps(out))
'''


def main():
    os.umask(0o077)
    parser=argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--phase',choices=['snapshot','change','primary','restore'],required=True)
    for name in ['fixture','replay-helper','output']:parser.add_argument('--'+name,type=Path,required=True)
    parser.add_argument('--replay-helper-sha256',required=True)
    parser.add_argument('--person-anchor',required=True)
    args=parser.parse_args();config=private(args.fixture)
    require(re.fullmatch(r'anas-mail-lab-[a-f0-9]{12}',config.get('vm_id','')),'owned VM required')
    suffix=config['vm_id'].removeprefix('anas-mail-lab-');scope=Path('/var/lib/anas-mail-go-test-'+suffix)
    require(config.get('workspace')==str(scope/'formal-r1/casdoor/workspace') and config.get('prefix')=='mfc'+suffix[:6]+'_','exact formal source workspace required')
    require(args.fixture.is_relative_to(scope) and args.output.is_relative_to(scope/'r092'),'owned paths required')
    require(args.replay_helper.is_absolute() and args.replay_helper.resolve()==args.replay_helper and not args.replay_helper.is_symlink(),'canonical frozen helper required')
    require(args.replay_helper.is_relative_to(scope) or args.replay_helper.is_relative_to(Path('/opt/anas-mail-formal-'+suffix)),'helper outside owned inputs')
    require(re.fullmatch(r'[a-f0-9]{64}',args.replay_helper_sha256) and hashlib.sha256(args.replay_helper.read_bytes()).hexdigest()==args.replay_helper_sha256,'shared helper changed')
    require(re.fullmatch(r'[a-f0-9]{8}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{12}',args.person_anchor),'exact actual person anchor required')
    args.output.mkdir(mode=0o700,parents=True,exist_ok=True)
    require(args.output.resolve()==args.output and not any(p.is_symlink() for p in [args.output,*args.output.parents]),'canonical output scope required')
    require(stat.S_IMODE(args.output.stat().st_mode)==0o700,'private output directory required')
    spec=importlib.util.spec_from_file_location('mail_directory_shared',args.replay_helper);helper=importlib.util.module_from_spec(spec);spec.loader.exec_module(helper)
    attempt=args.output/(args.phase+'-'+str(time.monotonic_ns()));fixture=helper.Fixture(config,attempt)
    samba=fixture.inspect('samba_dc');require(samba['State']['Running'] and not samba['State'].get('Paused'),'real Samba must be running')
    mail=fixture.inspect('mail');mounts=[m for m in mail['Mounts'] if m['Destination']=='/run/anas/directory-events']
    require(len(mounts)==1 and mounts[0]['Type']=='bind' and mounts[0]['RW'] is False,'Mail journal must be a read-only persistent bind mount')
    journal=Path(mounts[0]['Source'])/'events.jsonl';require(journal.resolve()==journal and journal.is_relative_to(fixture.workspace/'data'),'journal outside exact saved data')
    def cursor():return fixture.sql(config['mail_db'],"SELECT json_build_object('consumer',consumer,'sequence',sequence,'updated_at',updated_at) FROM mail.directory_cursor WHERE consumer='samba-mail-v1';")
    old_cursor=cursor();before_file=args.output/'before.json'
    data={'phase':args.phase,'suffix':suffix,'person_anchor':args.person_anchor}
    if args.phase!='snapshot':data['before']=private(before_file)
    raw=fixture.command(['exec','-i',samba['Id'],'python3','-c',LDAP],stdin=json.dumps(data).encode(),timeout=45)
    observation=json.loads(raw);put(attempt/'private/ldap-result.json',observation)
    if args.phase=='snapshot':put(before_file,observation['before'])
    result={key:value for key,value in observation.items() if key not in ['before','person_anchor']}
    result.update(test_case='MAILMOD-T-092',read_only_persistent_event_mount=True,cursor_before=old_cursor,
                  core_sha256=config['core_sha256'],mail_sha256=config['mail_sha256'])
    if args.phase!='snapshot':
        deadline=time.monotonic()+45
        while time.monotonic()<deadline:
            current=cursor()
            if current['sequence']>old_cursor['sequence']:break
            time.sleep(.5)
        else:raise RuntimeError('actual Mail durable cursor did not advance after LDAP mutation')
        result['cursor_after']=current
        lines=journal.read_text().splitlines();events=[]
        for line in lines:
            try:event=json.loads(line)
            except ValueError:continue
            if old_cursor['sequence']<event.get('seq',0)<=current['sequence'] and (event.get('dn','').casefold()==data['before']['person_dn'].casefold() or ('Mail Acceptance ' in event.get('dn','') and suffix in event['dn'])):events.append(event)
        require(events,'cursor advance did not cover actual owned person/group LDAP events')
        put(attempt/'private/owned-directory-events.json',events)
        result['owned_actual_event_count']=len(events)
    put(attempt/'summary.json',result);print(json.dumps({'passed':True,'result':str(attempt/'summary.json')}))


if __name__=='__main__':
    main()
