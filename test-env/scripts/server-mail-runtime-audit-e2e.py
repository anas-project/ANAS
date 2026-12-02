#!/usr/bin/env python3
# TEST_CASES: MAILMOD-T-094
"""Read the actual isolated Mail/Portal bindings, process roles and saved mounts.

Secrets are compared only in memory. The LDAP counterexamples replace one
existing synthetic person's displayName with the same value; all three narrow
roles must be denied. No arbitrary command or real user data is requested.
"""
import argparse
import hashlib
import importlib.util
import json
import os
from pathlib import Path
import re
import stat
import urllib.parse


def require(value,message):
    if not value:raise RuntimeError(message)


def read_private(path):
    require(path.is_absolute() and path.resolve()==path and not any(p.is_symlink() for p in [path,*path.parents]),'canonical private input required')
    info=path.stat();require(stat.S_ISREG(info.st_mode) and info.st_uid==os.geteuid() and stat.S_IMODE(info.st_mode)==0o600 and info.st_size<=1048576,'private fixture identity differs')
    return json.loads(path.read_text())


def save(path,value):
    with path.open('x') as stream:
        os.fchmod(stream.fileno(),0o600);json.dump(value,stream,indent=2);stream.write('\n')


ROLE_PROBE=r'''
import json,os,sys
import ldb
from samba import gensec
from samba.credentials import Credentials,DONT_USE_KERBEROS
from samba.param import LoadParm
from samba.samdb import SamDB
def text(value):return bytes(value).decode('utf-8') if isinstance(value,(bytes,bytearray)) else str(value)
j=json.load(sys.stdin);lp=LoadParm();lp.load('/etc/samba/smb.conf');assert lp.get('realm').upper()=='NAN.HLONG.WANG'
def connect(user,password):
 c=Credentials();c.guess(lp);c.set_username(user);c.set_password(password);c.set_domain(lp.get('workgroup'));c.set_realm(lp.get('realm'));c.set_kerberos_state(DONT_USE_KERBEROS);c.set_gensec_features(c.get_gensec_features()|gensec.FEATURE_SEAL)
 return SamDB(url='ldap://127.0.0.1',credentials=c,lp=lp)
admin=connect(os.environ['SAMBA_DC_ADMINISTRATOR_NAME'],os.environ['SAMBA_DC_ADMINISTRATOR_PASSWORD'])
base='DC=nan,DC=hlong,DC=wang';rows=admin.search(base='OU=People,'+base,expression='(&(objectClass=user)(sAMAccountName=nan_mail_peer))',attrs=['displayName','anasIdentityAnchor'])
assert len(rows)==1;person=rows[0];expected=[bytes(v) for v in person['displayName']];results=[]
for role in j['roles']:
 identity=admin.search(base=role['dn'],scope=ldb.SCOPE_BASE,attrs=['sAMAccountName']);assert len(identity)==1
 privileged=admin.search(base=base,expression='(&(objectClass=group)(|(sAMAccountName=Domain Admins)(sAMAccountName=Enterprise Admins)(sAMAccountName=Schema Admins)(sAMAccountName=Administrators)(sAMAccountName=Admins))(member:1.2.840.113556.1.4.1941:='+ldb.binary_encode(role['dn'])+'))',attrs=['sAMAccountName'])
 assert not privileged,'narrow role is a member of a privileged group'
 db=connect(text(identity[0]['sAMAccountName'][0]),role['password']);actual=db.search(base=person.dn,scope=ldb.SCOPE_BASE,attrs=['displayName']);assert len(actual)==1
 message=ldb.Message();message.dn=person.dn;message['displayName']=ldb.MessageElement(expected,ldb.FLAG_MOD_REPLACE,'displayName')
 denied=False
 try:db.modify(message)
 except ldb.LdbError as error:
  assert error.args[0]==ldb.ERR_INSUFFICIENT_ACCESS_RIGHTS,'write failed for a reason other than narrow ACL';denied=True
 assert denied,'narrow role unexpectedly wrote an existing personnel profile'
 reread=admin.search(base=person.dn,scope=ldb.SCOPE_BASE,attrs=['displayName']);assert [bytes(v) for v in reread[0]['displayName']]==expected
 results.append({'role':role['role'],'actual_LDAP_read_passed':True,'unrelated_existing_attribute_write_denied':True,'no_privileged_group_membership':True})
print(json.dumps(results))
'''


def main():
    os.umask(0o077);parser=argparse.ArgumentParser(description=__doc__)
    for name in ['fixture','replay-helper','output']:parser.add_argument('--'+name,type=Path,required=True)
    parser.add_argument('--replay-helper-sha256',required=True);args=parser.parse_args();config=read_private(args.fixture)
    require(re.fullmatch(r'anas-mail-lab-[a-f0-9]{12}',config.get('vm_id','')),'exact owned VM required')
    suffix=config['vm_id'].removeprefix('anas-mail-lab-');scope=Path('/var/lib/anas-mail-go-test-'+suffix)
    require(config.get('workspace')==str(scope/'formal-r1'/config['provider']/'workspace'),'exact formal workspace required')
    require(args.fixture.is_relative_to(scope) and args.output.is_relative_to(scope/'r094'),'owned audit paths required')
    helper=args.replay_helper;require(helper.is_absolute() and helper.resolve()==helper and not helper.is_symlink() and (helper.is_relative_to(scope) or helper.is_relative_to(Path('/opt/anas-mail-formal-'+suffix))),'frozen helper outside owned inputs')
    require(re.fullmatch(r'[a-f0-9]{64}',args.replay_helper_sha256) and hashlib.sha256(helper.read_bytes()).hexdigest()==args.replay_helper_sha256,'frozen helper changed')
    spec=importlib.util.spec_from_file_location('mail_audit_shared',helper);shared=importlib.util.module_from_spec(spec);spec.loader.exec_module(shared)
    fixture=shared.Fixture(config,args.output)
    records={name:fixture.inspect(name) for name in ['mail','mail_dms','mail_webmail','user_portal','samba_dc','postgres']}
    def env(name):return dict(value.split('=',1) for value in records[name]['Config']['Env'] if '=' in value)
    def binding(name,destination):
        mounts=[m for m in records[name]['Mounts'] if m['Destination']==destination]
        require(len(mounts)==1 and mounts[0]['Type']=='bind' and mounts[0]['RW'] is False,'runtime binding is not one read-only bind')
        path=Path(mounts[0]['Source'])/'config.json'
        require(path.resolve()==path and not path.is_symlink() and path.is_relative_to(fixture.workspace/'.anas'),'runtime binding outside exact workspace state')
        require(path.is_file() and path.stat().st_size<=1048576,'runtime binding file unavailable')
        return json.loads(path.read_text())
    identity=binding('mail','/run/anas/mail-identity');dms=binding('mail_dms','/run/anas/mail-dms')
    webmail=binding('mail_webmail','/run/anas/mail-webmail-input');portal=binding('user_portal','/run/anas/mail-management-input')
    samba=env('samba_dc');portal_env=env('user_portal')
    roles=[{'role':'directory-reader','dn':identity['Directory']['BindDN'],'password':identity['Directory']['BindPassword']},
           {'role':'mail-address-writer','dn':identity['Addresses']['bind_dn'],'password':identity['Addresses']['bind_password']},
           {'role':'portal-account-creator','dn':portal_env['USER_PORTAL_CREATE_BIND_DN'],'password':portal_env['USER_PORTAL_CREATE_BIND_PASSWORD']}]
    require(len({role['dn'].casefold() for role in roles})==3 and len({role['password'] for role in roles})==3 and all(role['password'] for role in roles),'runtime roles are shared or incomplete')
    for role,key in zip(roles,['SAMBA_DC_LDAP_BIND','SAMBA_DC_MAIL_ADDRESS_BIND','SAMBA_DC_MAIL_CREATOR_BIND']):
        require(role['dn']==samba[key+'_DN'] and role['password']==samba[key+'_PASSWORD'],'runtime role differs from actual Samba provisioning')
    require(identity['Directory']['URL'].startswith('ldaps://') and identity['DirectoryEvents'] is True,'production directory reader is not LDAPS with durable events')
    require(not portal.get('bind_dn') and not portal.get('bind_password'),'Portal received mail address-maintenance binding')
    forbidden=[roles[1]['password'],samba['SAMBA_DC_ADMIN_PASSWORD'],samba['SAMBA_DC_ADMINISTRATOR_PASSWORD']]
    portal_values=json.dumps(portal_env)+json.dumps(portal)
    require(not any(value in portal_values for value in forbidden),'Portal received a mail writer or domain administrator secret')
    for name,value in [('dms',dms),('webmail',webmail)]:
        raw=json.dumps(value);require(not any(role['password'] in raw for role in roles),'downstream received an LDAP role secret')
    tokens=[identity['Webmail']['ServiceToken'],identity['Protocol']['DovecotToken'],identity['Protocol']['SenderToken'],identity['DMS']['ServiceToken'],webmail['encryption_key']]
    require(all(tokens) and len(set(tokens))==5,'downstream service credentials are shared')
    require(webmail['service_token']==tokens[0] and dms['Runtime']['DovecotToken']==tokens[1] and dms['Runtime']['SenderToken']==tokens[2] and dms['Token']==tokens[3],'actual narrow service bindings disagree')
    rc_database=urllib.parse.urlsplit(webmail['db_dsnw']);go_environment=env('mail')
    require(go_environment['MAIL_DB_NAME']!=env('mail_webmail')['ROUNDCUBEMAIL_DB_NAME']
            and go_environment['MAIL_DB_USERNAME']!=urllib.parse.unquote(rc_database.username or '')
            and go_environment['MAIL_DB_PASSWORD']!=urllib.parse.unquote(rc_database.password or ''),'Go and Roundcube database roles are shared')
    services=[]
    for name in ['mail','mail_dms','mail_webmail','user_portal']:
        row=records[name];require(not row['HostConfig']['Privileged'],'application container is privileged')
        require(row['HostConfig'].get('PidMode')!='host' and row['HostConfig'].get('NetworkMode')!='host','application uses a host namespace')
        for mount in row['Mounts']:
            require(not any(part in (mount.get('Source','')+' '+mount['Destination']).lower() for part in ['docker.sock','containerd.sock','/run/docker','/var/run/docker']),'application has a Docker or containerd control mount')
        services.append({'service':name,'privileged':False,'host_namespaces':False,'docker_or_containerd_socket':False,'read_only_root':bool(row['HostConfig'].get('ReadonlyRootfs'))})
    actual_roles=json.loads(fixture.command(['exec','-i',records['samba_dc']['Id'],'python3','-c',ROLE_PROBE],stdin=json.dumps({'roles':roles}).encode(),timeout=35))
    require(len(actual_roles)==3,'actual role ACL probes incomplete')
    save(fixture.private/'runtime-inspect.json',records)
    expected={('mail','/var/lib/anas-mail-ingress'):'mail/ingress',('mail_dms','/var/mail'):'mail/maildata',
              ('mail_dms','/var/mail-state'):'mail/mailstate',('mail_dms','/var/log/mail'):'mail/maillogs',
              ('mail_dms','/tmp/docker-mailserver'):'mail/dms-config',('mail_webmail','/tmp/roundcube-temp'):'mail/webmail-temp'}
    saved=[]
    for (name,destination),relative in expected.items():
        mounts=[m for m in records[name]['Mounts'] if m['Destination']==destination]
        require(len(mounts)==1 and mounts[0]['Type']=='bind' and mounts[0]['RW'] is True,'named Mail saved path is not a writable persistent bind')
        source=Path(mounts[0]['Source']);require(source.resolve()==source and source==fixture.workspace/'data'/relative,'named Mail state path escapes the formal DATA_PATH')
        saved.append({'service':name,'container_path':destination,'saved_relative_path':relative,'bind':True})
    for name in ['mail','mail_dms','mail_webmail']:
        require(not any(m['Type']=='volume' for m in records[name]['Mounts']),'Mail has an untracked anonymous or named Docker volume')
        raw=fixture.command(['diff',records[name]['Id']],timeout=20).decode();(fixture.private/(name+'-writable-layer.txt')).write_text(raw)
        suspected=[line for line in raw.splitlines() if re.search(r'/(?:cur|new)/|\.eml$|/var/lib/anas-mail-ingress/.+|/tmp/roundcube-temp/.+',line)]
        require(not suspected,'message-like persistent state appeared in a container writable layer')
    pg=records['postgres'];pgdata=env('postgres').get('PGDATA','');require(pgdata.startswith('/'),'explicit actual PGDATA required')
    mounts=[m for m in pg['Mounts'] if m['Type']=='bind' and Path(pgdata).is_relative_to(Path(m['Destination']))]
    require(mounts and all(Path(m['Source']).is_relative_to(fixture.workspace/'data') for m in mounts),'shared PostgreSQL state outside saved data')
    summary={'schema':'anas.mail-runtime-audit/v1','test_case':'MAILMOD-T-094','passed':True,
             'core_sha256':config['core_sha256'],'mail_sha256':config['mail_sha256'],
             'runtime_role_separation':True,'role_bindings_match_actual_Samba':True,'production_reader_uses_LDAPS':True,
             'Portal_has_no_address_writer_or_domain_admin_secret':True,'downstream_has_no_LDAP_role_secrets':True,
             'five_actual_service_secrets_distinct':True,'actual_role_ACL_checks':actual_roles,'services':services,
             'named_Mail_saved_mounts':saved,'shared_PostgreSQL_saved':True,'no_Docker_volumes':True,
             'no_message_files_in_observed_writable_layers':True,
             'limits':'Writable-layer names and exact mount bindings do not create missing data categories; combine with actual Inbox/Sent/Drafts/attachment/queue/quarantine materialization evidence.'}
    save(args.output/'summary.json',summary);print(json.dumps(summary))


if __name__=='__main__':
    main()
