# TEST_CASES: LLNG-READY-T-016
import pathlib,json,os,sys,uuid,ldb
from samba.auth import system_session
from samba.param import LoadParm
from samba.samdb import SamDB
from samba.credentials import Credentials,DONT_USE_KERBEROS
lp=LoadParm();lp.load('/etc/samba/smb.conf');db=SamDB(url='/var/lib/samba/private/sam.ldb',session_info=system_session(),lp=lp)
assert str(db.domain_dn()).lower()=='dc=llngtest,dc=invalid' and os.environ['CONTAINER_PREFIX']=='anas_release_llng_1102f_'
f=json.loads(pathlib.Path('/var/lib/samba/llng-portal-fixture.json').read_text());assert f['marker']=='ANAS release acceptance 20261102'
action=sys.argv[1];assert action in {'setup','restore'}
users=[]
for name in ['portalnormal','portalother']:
 identity=f['users'][name];row=db.search(base=db.domain_dn(),expression='(objectGUID='+ldb.binary_encode(uuid.UUID(identity['guid']).bytes_le)+')',attrs=['description','anasIdentityAnchor'])[0]
 assert str(row['description'][0])==f['marker'] and str(row['anasIdentityAnchor'][0])==identity['anchor'];users.append(str(row.dn))
g=db.search(base=db.domain_dn(),expression='(sAMAccountName=APP_meshcentral)',attrs=['member','anasIdentityAnchor'])[0];assert g.get('anasIdentityAnchor')
b=pathlib.Path('/var/lib/samba/llng-mesh-fixture-backup.json');current=[str(v) for v in g.get('member',[])]
if action=='setup':
 assert not b.exists();b.write_text(json.dumps({'members':current,'group_anchor':str(g['anasIdentityAnchor'][0]),'user_dns':users}));b.chmod(0o600);members=current+[v for v in users if v.lower() not in {x.lower() for x in current}]
else:
 old=json.loads(b.read_text());assert old['group_anchor']==str(g['anasIdentityAnchor'][0]) and old['user_dns']==users;members=old['members']
c=Credentials();c.guess(lp);c.set_username('Administrator');c.set_password(os.environ['SAMBA_DC_ADMINISTRATOR_PASSWORD']);c.set_kerberos_state(DONT_USE_KERBEROS)
lp.set('tls verify peer','ca_and_name');host=os.environ['SAMBA_DC_DC_DOMAIN'];hosts=pathlib.Path('/etc/hosts')
if host not in hosts.read_text():
 with hosts.open('a') as out:out.write('\n127.0.0.1 '+host+'\n')
remote=SamDB(url='ldaps://'+host+':636',credentials=c,lp=lp);change=ldb.Message();change.dn=g.dn;change['member']=ldb.MessageElement(members,ldb.FLAG_MOD_REPLACE,'member');remote.modify(change)
actual=[str(v) for v in remote.search(base=g.dn,scope=ldb.SCOPE_BASE,attrs=['member'])[0].get('member',[])];assert sorted(v.lower() for v in actual)==sorted(v.lower() for v in members)
if action=='restore':b.unlink()
print(json.dumps({'passed':True,'action':action}))
