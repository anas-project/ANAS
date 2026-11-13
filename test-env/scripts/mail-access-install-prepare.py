#!/usr/bin/env python3
# TEST_CASES: MAILACCESS-T-010
"""Prepare a NEW disposable native AD/Casdoor/Mail/bookkeeping configuration fixture.

Requires explicitly authorized Linux Docker host, cached fixed images and the
cross-compiled candidate binaries in ROOT/bin. No production config is read.
"""
import argparse
import hashlib
import json
import os
from pathlib import Path
import re
import secrets
import shutil
import subprocess
import uuid


def write(root, name, value, mode=0o600):
    p = root / name
    p.parent.mkdir(parents=True, exist_ok=True)
    p.write_text(value if isinstance(value, str) else json.dumps(value, indent=2))
    p.chmod(mode)


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('root', type=Path)
    parser.add_argument('project')
    parser.add_argument('--port', type=int, default=19445)
    args = parser.parse_args()
    root = args.root.resolve()
    if not args.root.is_absolute() or not re.fullmatch(r'anas-mail-access-test-[a-z0-9-]+', root.name) or not re.fullmatch(r'ma[a-z0-9-]+', args.project) or not 1024 <= args.port <= 65535:
        raise SystemExit('explicit new Mail Access test root/project/port required')
    if (root / 'compose.json').exists() or (root / 'private').exists():
        raise SystemExit('refusing to replace an existing fixture')
    for name in ('bookkeeping', 'mail', 'bookkeeping-hook', 'casdoor-hook', 'fixture'):
        if not (root / 'bin' / name).is_file():
            raise SystemExit('missing candidate binary: ' + name)
    root.mkdir(parents=True, exist_ok=True, mode=0o700)
    os.umask(0o077)
    base = 'DC=mailaccess,DC=test'
    domain = 'ldap-dn:dc=mailaccess,dc=test'
    origin = lambda host: f'https://{host}.mailaccess.test:{args.port}'
    creds = {k: secrets.token_hex(24) + 'aA1!' for k in ('admin', 'alice', 'bob', 'database', 'recovery')}
    users = [{'Name': u, 'Anchor': str(uuid.uuid4()), 'Mailbox': str(uuid.uuid4()), 'Version': str(uuid.uuid4()), 'Address': u + '@mailaccess.test'} for u in ('alice', 'bob')]
    groups = {g: str(uuid.uuid4()) for g in ('APP_mail', 'APP_bookkeeping', 'APP_all', 'Admins')}
    write(root, 'private/secrets.json', {**creds, 'users': users, 'groups': groups})
    write(root, 'private/recovery', creds['recovery'])
    write(root, 'tls/openssl.cnf', '''[req]
distinguished_name=dn
x509_extensions=ext
prompt=no
[dn]
CN=ANAS Mail Access Test
[ext]
basicConstraints=critical,CA:TRUE
keyUsage=critical,digitalSignature,keyEncipherment,keyCertSign
subjectAltName=DNS:auth.mailaccess.test,DNS:mail.mailaccess.test,DNS:books.mailaccess.test,DNS:dc.mailaccess.test,DNS:webmail.mailaccess.test
''')
    subprocess.run(['openssl', 'req', '-x509', '-newkey', 'rsa:2048', '-nodes', '-days', '3', '-config', str(root/'tls/openssl.cnf'), '-keyout', str(root/'tls/key.pem'), '-out', str(root/'tls/cert.pem')], check=True, stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL)
    (root/'tls/key.pem').chmod(0o600)
    (root/'tls/cert.pem').chmod(0o644)
    # The Samba image's own fixed schema installers run only against a fresh
    # synthetic domain. Native records below are fixture input, not a new API.
    write(root, 'fixture/samba-start.sh', '''#!/bin/bash
set -euo pipefail
test ! -e /var/lib/samba/private/sam.ldb
password=$(python3 -c 'import json;print(json.load(open("/input/secrets.json"))["admin"])')
samba-tool domain provision --realm=MAILACCESS.TEST --domain=MAILACCESS --server-role=dc --dns-backend=SAMBA_INTERNAL --adminpass="$password" --use-rfc2307 --option='posix:eadb=/var/lib/samba/eadb.tdb' >/var/lib/samba/provision.log 2>&1
unset password
SAMBA_DC_BASE_DN=DC=mailaccess,DC=test bash /usr/local/bin/install-identity-schema.sh
python3 /usr/local/bin/install-mail-schema.py --install
python3 /fixture/samba-users.py
cp /certs/key.pem /var/lib/samba/private/test-key.pem
chmod 600 /var/lib/samba/private/test-key.pem
cat >>/etc/samba/smb.conf <<'CONF'
[global]
  tls enabled = yes
  tls keyfile = /var/lib/samba/private/test-key.pem
  tls certfile = /certs/cert.pem
  tls cafile = /certs/cert.pem
CONF
exec samba -i --no-process-group
''', 0o755)
    write(root, 'fixture/samba-users.py', '''import hashlib,json,uuid
from samba.samdb import SamDB
from samba.auth import system_session
from samba.param import LoadParm
import ldb
lp=LoadParm();lp.load('/etc/samba/smb.conf')
db=SamDB(url='/var/lib/samba/private/sam.ldb',session_info=system_session(),lp=lp)
s=json.load(open('/input/secrets.json'));base='DC=mailaccess,DC=test'
for ou in ('OU=People,','OU=Groups,','OU=Mail,','OU=Mailboxes,OU=Mail,','OU=Addresses,OU=Mail,'):
 db.add({'dn':ou+base,'objectClass':'organizationalUnit'})
for name,anchor in s['groups'].items():
 db.newgroup(name,groupou='OU=Groups')
 m=ldb.Message();m.dn=ldb.Dn(db,'CN='+name+',OU=Groups,'+base);m['anasIdentityAnchor']=ldb.MessageElement(anchor,ldb.FLAG_MOD_REPLACE,'anasIdentityAnchor');db.modify(m)
for u in s['users']:
 name=u['Name'];db.newuser(name,s[name],userou='OU=People',givenname=name.title(),surname='Test',mailaddress=u['Address'])
 row=db.search(base='OU=People,'+base,expression='(sAMAccountName='+name+')',attrs=['objectGUID'])[0]
 m=ldb.Message();m.dn=row.dn;m['anasIdentityAnchor']=ldb.MessageElement(u['Anchor'],ldb.FLAG_MOD_REPLACE,'anasIdentityAnchor');m['mS-DS-ConsistencyGuid']=ldb.MessageElement(uuid.UUID(u['Anchor']).bytes_le,ldb.FLAG_MOD_REPLACE,'mS-DS-ConsistencyGuid');db.modify(m)
 for group in ('APP_mail','APP_bookkeeping'): db.add_remove_group_members(group,[name],add_members_operation=True)
 common={'anasMailboxID':u['Mailbox'],'anasMailOwnerAnchor':u['Anchor'],'anasMailState':'active','anasMailConfigVersion':u['Version'],'anasMailOperationID':u['Version'],'anasMailOperationState':'complete'}
 key=hashlib.sha256(('anas-primary-mailbox'+chr(10)+u['Anchor']).encode()).hexdigest()
 db.add({'dn':'CN='+key+',OU=Mailboxes,OU=Mail,'+base,'objectClass':'anasMailbox','anasMailboxKind':'primary','anasMailDefaultAddress':u['Address'],**common})
 key=hashlib.sha256(u['Address'].encode()).hexdigest()
 db.add({'dn':'CN='+key+',OU=Addresses,OU=Mail,'+base,'objectClass':'anasMailAddressClaim','anasMailAddress':u['Address'],'anasMailAddressKind':'primary',**common})
''', 0o644)
    app_id, app_secret = str(uuid.uuid4()), 'mwa_' + secrets.token_hex(32)
    env = {'BOOKKEEPING_DB_TYPE':'postgres','BOOKKEEPING_IAM_PROTOCOL':'oidc','BOOKKEEPING_MAIL_INTERFACE':'webhook','BOOKKEEPING_DOMAIN_PREFIX':'books','BASE_DOMAIN':'mailaccess.test','TRAEFIK_BASE_PORT':str(args.port),'BOOKKEEPING_MAX_ORIGINAL_BYTES':'20971520','SAMBA_DC_APP_FILTER':'true','SAMBA_DC_ADMIN_GROUP_NAME':'Admins','BOOKKEEPING_DB_HOST':'database','BOOKKEEPING_DB_PORT':'5432','BOOKKEEPING_DB_NAME':'bookkeeping_test_native','BOOKKEEPING_DB_USERNAME':'fixture','BOOKKEEPING_DB_PASSWORD':creds['database'],'ANAS_IAM_BINDING__BOOKKEEPING__INTERFACE':'oidc','ANAS_IAM_BINDING__BOOKKEEPING__OIDC_ISSUER_URL':origin('auth'),'ANAS_TLS_CERTS_DIR':str(root/'tls'),'ANAS_TLS_TRUST_BUNDLE_NAME':'cert.pem'}
    p = 'ANAS_MAIL_ACCESS_RESOURCE__BOOKKEEPING__MAIL__'
    env.update({p+k:v for k,v in {'INTERFACE':'webhook','BASE_URL':origin('mail')+'/api/mail/v1','IDENTITY_DOMAIN':domain,'APPLICATION_ID':app_id,'APPLICATION_SECRET':app_secret}.items()})
    def hook(binary, phase, values, secret_values=None):
        req = {'abi':'anas.module-hook/v1','module':binary.removesuffix('-hook'),'phase':phase,'env':values,'secrets':secret_values or {}}
        result = subprocess.run([str(root/'bin'/binary)], input=json.dumps(req), text=True, capture_output=True)
        if result.returncode:
            write(root,'results/'+binary+'-'+phase+'.log',result.stderr)
            raise RuntimeError(binary+' '+phase+' failed; private log retained')
        return json.loads(result.stdout)
    book = hook('bookkeeping-hook','render_env',env)
    for name, content in book['runtime_files'].items(): write(root,'bookkeeping-runtime/'+name,content)
    e = {'CASDOOR_DOMAIN_PREFIX':'auth','BASE_DOMAIN':'mailaccess.test','TRAEFIK_BASE_PORT':str(args.port),'CASDOOR_DB_TYPE':'postgres','CASDOOR_DB_HOST':'database','CASDOOR_DB_PORT':'5432','CASDOOR_DB_USERNAME':'fixture','CASDOOR_DB_PASSWORD':creds['database'],'CASDOOR_DB_NAME':'casdoor','CASDOOR_LDAP_AUTO_SYNC_MINUTES':'1','CASDOOR_LOCAL_ADMIN__BREAK_GLASS_USERNAME':'test_recovery','DEFAULT_LANGUAGE':'en','SAMBA_DC_LDAPS_SERVER_URL':'ldaps://dc.mailaccess.test/','SAMBA_DC_LDAPS_PORT':'636','SAMBA_DC_LDAP_BIND_DN':'CN=Administrator,CN=Users,'+base,'SAMBA_DC_LDAP_BIND_PASSWORD':creds['admin'],'SAMBA_DC_BASE_USERS_DN':'OU=People,'+base,'SAMBA_DC_BASE_GROUPS_DN':'OU=Groups,'+base,'SAMBA_DC_IDENTITY_ANCHOR_ATTRIBUTE':'anasIdentityAnchor','SAMBA_DC_GROUP_CLASS_FILTER':'(objectClass=group)','SAMBA_DC_USER_CLASS_FILTER':'(objectClass=user)','SAMBA_DC_USER_ENABLED_FILTER':'(!(userAccountControl:1.2.840.113556.1.4.803:=2))','SAMBA_DC_ADMIN_GROUP_NAME':'Admins','ANAS_IDENTITY_OIDC_CLIENTS':'bookkeeping,mail','ANAS_IDENTITY_SAML_CLIENTS':'','DATA_PATH':str(root/'data')}
    e.update(book['env'])
    for client in ('BOOKKEEPING','MAIL'):
        e['ANAS_IAM_BINDING__'+client+'__INTERFACE']='oidc'
    for key,value in {'INTERFACE':'oidc','CLIENT_ID':'anas-mail','PUBLIC_CLIENT':'true','REDIRECT_URIS':origin('mail')+'/oidc/callback','POST_LOGOUT_REDIRECT_URIS':origin('mail')+'/oidc/logout-callback','SCOPES':'openid,profile,email','ATTRIBUTES':'sub:anasIdentityAnchor:1,preferred_username:sAMAccountName:1,email:mail:1','ALLOW_GROUPS':'APP_mail,APP_all,Admins','DOMAIN':'mail.mailaccess.test','OIDC_LOGOUT_URI':origin('mail')+'/oidc/backchannel-logout','OIDC_LOGOUT_METHODS':'backchannel','OIDC_LOGOUT_SESSION_REQUIRED':'false'}.items(): e['ANAS_IAM_CLIENT__MAIL__'+key]=value
    calculated=hook('casdoor-hook','calculate',e);e.update(calculated.get('env',{}))
    rendered=hook('casdoor-hook','render_env',e,calculated.get('secrets',{}));e.update(rendered.get('env',{}))
    for name,content in rendered['files'].items(): write(root,'casdoor/'+name,content)
    write(root,'private/casdoor-env.json',e)
    config={'URL':origin('mail'),'OIDC':{'Issuer':origin('auth'),'ClientID':'anas-mail','Callback':origin('mail')+'/oidc/callback'},'CAFile':'/certs/cert.pem','Language':'en','Directory':{'URL':'ldaps://dc.mailaccess.test:636','BindDN':'CN=Administrator,CN=Users,'+base,'BindPassword':creds['admin'],'BaseDN':base,'UsersDN':'OU=People,'+base,'GroupsDN':'OU=Groups,'+base,'MailDomain':'mailaccess.test','AllowGroups':[{'DN':'CN=APP_mail,OU=Groups,'+base,'Anchor':groups['APP_mail']}]},'Webmail':{'URL':origin('webmail'),'ServiceToken':secrets.token_hex(32)},'Protocol':{'InternalURL':'https://mail.mailaccess.test:8443','CertFile':'/certs/cert.pem','KeyFile':'/certs/key.pem','DovecotToken':secrets.token_hex(32),'SenderToken':secrets.token_hex(32),'SendPerMinute':30}}
    write(root,'mail-runtime/config.json',config)
    declaration={'instance_key':'anas/'+app_id,'display_name':'ANAS Bookkeeping','identity_domain':domain,'webhook_uri':origin('books')+'/api/mail/webhook','configuration_entry_uri':origin('books')+'/settings/mail','event_version':'anas.mail.event/v1','delivery_modes':['body'],'required_delivery_mode':'body','interfaces':['message_content','attachments','raw_mime','pagination'],'required_interfaces':['message_content','attachments','raw_mime','pagination'],'supports_history':True}
    write(root,'private/registration.json',{'application_id':app_id,'application_secret':app_secret,'declaration':declaration})
    write(root,'private/seed.json',{'dsn':f'postgres://fixture:{creds["database"]}@database:5432/anas_mail_model_1025?sslmode=disable','users':users})
    # Upstream PostgreSQL init executes only inside this new fixture data root.
    write(root,'fixture/init.sql','CREATE DATABASE casdoor;\nCREATE DATABASE bookkeeping_test_native;\nCREATE DATABASE anas_mail_model_1025;\n',0o644)
    for binary in ('bookkeeping','mail','fixture'):
        write(root,'build-'+binary+'/Dockerfile','FROM scratch\nCOPY '+binary+' /'+binary+'\nENTRYPOINT ["/'+binary+'"]\n')
        shutil.copy2(root/'bin'/binary, root/('build-'+binary)/binary)
    write(root,'fixture/nginx.conf',f'''events {{}}
http {{
  access_log off;
  resolver 127.0.0.11 valid=5s;
  server {{ listen {args.port} ssl; server_name auth.mailaccess.test; ssl_certificate /certs/cert.pem; ssl_certificate_key /certs/key.pem;
    location / {{ set $backend iam:8000; proxy_pass http://$backend; proxy_set_header Host $http_host; proxy_set_header X-Forwarded-Proto https; }} }}
  server {{ listen {args.port} ssl; server_name mail.mailaccess.test; ssl_certificate /certs/cert.pem; ssl_certificate_key /certs/key.pem;
    location / {{ set $backend mail:8080; proxy_pass http://$backend; proxy_set_header Host $http_host; proxy_set_header X-Forwarded-Proto https; }} }}
  server {{ listen {args.port} ssl; server_name books.mailaccess.test; ssl_certificate /certs/cert.pem; ssl_certificate_key /certs/key.pem;
    location / {{ set $backend bookkeeping:8080; proxy_pass http://$backend; proxy_set_header Host $http_host; proxy_set_header X-Forwarded-Proto https; }} }}
}}
''',0o644)
    common={'restart':'no','labels':{'anas.mail-access-test':args.project},'networks':['private']}
    def svc(image,**kw): return {**common,'image':image,**kw}
    database_env={'POSTGRES_USER':'fixture','POSTGRES_PASSWORD':creds['database'],'POSTGRES_DB':'postgres'}
    mail_env={f'MAIL_DB_{k}':v for k,v in {'HOST':'database','PORT':'5432','NAME':'anas_mail_model_1025','USERNAME':'fixture','PASSWORD':creds['database']}.items()}
    mail_env['MAIL_IDENTITY_CONFIG']='/run/mail/config.json'
    services={
      'directory':svc('ghcr.io/anas-project/anas-samba-dc:4.23.6-r13',hostname='dc',entrypoint=['/bin/bash','/fixture/samba-start.sh'],volumes=['./data/samba:/var/lib/samba','./data/samba-etc:/etc/samba','./tls:/certs:ro','./private/secrets.json:/input/secrets.json:ro','./fixture:/fixture:ro'],networks={'private':{'aliases':['dc.mailaccess.test']}}),
      'database':svc('ghcr.io/anas-project/anas-postgres:18.4.0-r5',user='0:0',environment=database_env,volumes=['./data/postgres:/var/lib/postgresql','./fixture/init.sql:/docker-entrypoint-initdb.d/test.sql:ro']),
      'iam':svc('ghcr.io/anas-project/anas-casdoor:3.143.0-r13',environment={**e,'SSL_CERT_FILE':'/certs/cert.pem','CASDOOR_SIGNING_MATERIAL':calculated.get('secrets',{}).get('CASDOOR_SIGNING_MATERIAL',e.get('CASDOOR_SIGNING_MATERIAL',''))},volumes=['./casdoor/conf:/opt/anas/conf:ro','./private/recovery:/run/secrets/casdoor-break-glass-password:ro','./tls:/certs:ro','./data/casdoor:/data/anas-dirwatch'],networks={'private':{'aliases':['anas_casdoor']}}),
      'iam_directory':svc('ghcr.io/anas-project/anas-casdoor:3.143.0-r13',user='1000:1000',entrypoint=['/opt/anas/bin/casdoor-helper','directory-watch'],environment={**e,'SSL_CERT_FILE':'/certs/cert.pem'},volumes=['./directory-events:/var/lib/anas-directory-events:ro','./data/casdoor:/data/anas-dirwatch','./tls:/certs:ro']),
      'mail':svc('anas-test/'+args.project+':mail',environment=mail_env,volumes=['./mail-runtime:/run/mail:ro','./tls:/certs:ro']),
      'bookkeeping':svc('anas-test/'+args.project+':bookkeeping',command=['/run/config/config.json'],user=book['env']['BOOKKEEPING_RUNTIME_UID']+':'+book['env']['BOOKKEEPING_RUNTIME_GID'],read_only=True,cap_drop=['ALL'],security_opt=['no-new-privileges:true'],volumes=['./bookkeeping-runtime/config:/run/config:ro','./tls:/certs:ro']),
      'proxy':svc('nginx:alpine',volumes=['./fixture/nginx.conf:/etc/nginx/nginx.conf:ro','./tls:/certs:ro'],ports=[f'127.0.0.1:{args.port}:{args.port}'],networks={'private':{'aliases':['auth.mailaccess.test','mail.mailaccess.test','books.mailaccess.test']},'front':{}}),
      'seed':svc('anas-test/'+args.project+':fixture',profiles=['tools'],command=['/private/seed.json'],volumes=['./private:/private:ro']),
      'provision':svc('anas-test/'+args.project+':mail',profiles=['tools'],command=['mail-access-provider','ensure'],environment={**mail_env,'ANAS_MAIL_ACCESS_REQUEST':json.dumps({'application_id':app_id,'application_secret':app_secret,'declaration':declaration})},volumes=['./mail-runtime:/run/mail:ro']),
    }
    for name in ('samba','samba-etc','postgres','casdoor'): (root/'data'/name).mkdir(parents=True,exist_ok=True)
    # PostgreSQL drops to its own UID; its mount root must remain traversable.
    # The enclosing test root is still 0700, and PGDATA itself becomes 0700.
    (root/'data/postgres').chmod(0o755)
    write(root,'directory-events/events.jsonl','')
    write(root,'compose.json',{'name':args.project,'services':services,'networks':{'private':{'name':args.project+'-private','internal':True},'front':{'name':args.project+'-front'}}})
    write(root,'private/browser.json',{'port':args.port,'users':[{**u,'Password':creds[u['Name']]} for u in users],'application_id':app_id})
    print('new isolated native configuration fixture prepared; secrets were not printed')


if __name__ == '__main__':
    main()
