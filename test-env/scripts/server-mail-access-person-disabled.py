#!/usr/bin/env python3
# TEST_CASES: MAILACCESS-T-036
"""Native synthetic account disablement blocks consumer writes and cannot revive consent."""
from pathlib import Path
import argparse
import base64
import hashlib
import http.client
import ipaddress
import json
import os
import re
import secrets
import signal
import socket
import ssl
import subprocess
import time
import uuid
from urllib.parse import urlsplit

os.umask(0o077)
script_sha256 = hashlib.sha256(Path(__file__).read_bytes()).hexdigest()
root = Path(os.environ['MAIL_ACCESS_INSTALLED_ROOT']).resolve()
prefix = os.environ['MAIL_ACCESS_INSTALLED_PREFIX']
endpoint = os.environ['MAIL_ACCESS_INSTALLED_DOCKER']
assert re.fullmatch(r'anas-mail-matrix-[0-9]{8}-[a-f0-9]{6}', root.name)
assert re.fullmatch(r'ma_[a-f0-9]{6}_root_', prefix)
assert re.fullmatch(r'unix:///run/anas-mail-matrix-[a-f0-9]{6}\.sock', endpoint)
assert prefix[3:9] == endpoint.split('-')[-1].split('.')[0]
namespace = 'mm-' + prefix[3:9] + '-core'
docker = ['docker', '--host', endpoint]
assert subprocess.check_output(docker + ['info', '--format', '{{.DockerRootDir}}']).decode().strip() == str(root / 'core-docker')
containers = {}
for module in ['mail', 'mail_dms', 'bookkeeping', 'postgres', 'samba_dc']:
    value = json.loads(subprocess.check_output(docker + ['inspect', prefix + module]))[0]
    assert module == 'bookkeeping' or value['State']['Running'] and value['State'].get('Health', {}).get('Status') == 'healthy'
    assert all(m['Source'].startswith(str(root) + '/') for m in value['Mounts'] if m['Type'] == 'bind')
    containers[module] = value
assert containers['mail']['Image'] == 'sha256:5ec732896b12a15cc72a02d72a03f87c49d2cf4b680b65f538318438189c414a'


def private(path):
    assert path.is_relative_to(root) and path.is_file() and not path.is_symlink() and path.stat().st_mode & 0o077 == 0
    return json.loads(path.read_text())


def put(path, value):
    assert path.is_relative_to(root)
    temporary = path.with_name(path.name + '.tmp-' + uuid.uuid4().hex)
    fd = os.open(temporary, os.O_WRONLY | os.O_CREAT | os.O_EXCL, 0o600)
    try:
        with os.fdopen(fd, 'w') as stream:
            json.dump(value, stream, indent=2);stream.flush();os.fsync(stream.fileno())
        os.replace(temporary, path)
        fd = os.open(path.parent, os.O_RDONLY)
        try:os.fsync(fd)
        finally:os.close(fd)
    finally:
        temporary.unlink(missing_ok=True)


def mapped(container, inside):
    path = Path(inside)
    mount = next(m for m in container['Mounts'] if path == Path(m['Destination']) or path.is_relative_to(Path(m['Destination'])))
    source = Path(mount['Source']) / path.relative_to(mount['Destination'])
    assert source.is_relative_to(root)
    return source


book_config = private(mapped(containers['bookkeeping'], '/run/anas/bookkeeping/config.json'))
mail_env = dict(item.split('=', 1) for item in containers['mail']['Config']['Env'])
mail_config_file = mapped(containers['mail'], mail_env['MAIL_IDENTITY_CONFIG'])
mail_config = private(mail_config_file)
users = private(root / 'private/core-native-users.json')['users']
assert len(users) == 2 and users[0]['Name'] == 'ma_alice' and users[1]['Name'] == 'ma_bob'
owner = str(uuid.UUID(users[0]['Anchor']))
primary_box = str(uuid.UUID(users[0]['Mailbox']))
box = str(uuid.UUID(os.environ['MAIL_ACCESS_INSTALLED_MAILBOX']))
assert box != primary_box
original_app = str(uuid.UUID(book_config['mail_access']['application_id']))
provider_url = book_config['mail_access']['base_url']
assert provider_url == 'https://mail.mailaccess.test:29445/api/mail/v1'
ca = mapped(containers['bookkeeping'], book_config['ca_file'])
context = ssl.create_default_context(cafile=str(ca))
network = json.loads((root / 'core-daemon-env.json').read_text())
connect_ip = str(ipaddress.ip_interface(network['ANAS_TEST_NS_ADDR']).ip)
assert connect_ip == '10.254.94.2'
state_path = root / 'private/alias-narrow-state-v2.json'
receiver_config_path = root / 'private/secondary-receiver.json'
control_path = root / 'private/secondary-receiver-control.json'
stats_path = root / 'results/secondary-receiver-stats.json'
callback_states = root / 'private/secondary-callback-states.json'
parser = argparse.ArgumentParser(description=__doc__)
parser.add_argument('--phase', choices=['person-disabled'], default='person-disabled')
phase = parser.parse_args().phase

def sql(expression):
    query = 'SELECT row_to_json(x) FROM (' + expression + ') x;'
    args = docker + ['exec', '-i', prefix + 'postgres', '/bin/sh', '-c', 'PGPASSWORD="$POSTGRES_PASSWORD" exec psql -X -w -v ON_ERROR_STOP=1 -h 127.0.0.1 -U "$POSTGRES_USER" -d mail -At']
    result = subprocess.run(args, input=query.encode(), capture_output=True)
    if result.returncode:
        (root / 'results/secondary-sql-private.log').write_bytes(result.stderr)
        raise RuntimeError('isolated secondary query failed')
    return [json.loads(line) for line in result.stdout.decode().splitlines() if line.startswith('{')]


def quote(value):
    return "'" + value.replace("'", "''") + "'"


def request(credentials, method, path, body=None, stream=False):
    target = urlsplit(provider_url)
    connection = http.client.HTTPSConnection(target.hostname, target.port, context=context, timeout=20)
    connection.sock = context.wrap_socket(socket.create_connection((connect_ip, target.port), timeout=20), server_hostname=target.hostname)
    header = 'Basic ' + base64.b64encode((credentials['application_id'] + ':' + credentials['application_secret']).encode()).decode()
    data = json.dumps(body).encode() if body is not None else None
    connection.request(method, target.path + path, body=data, headers={'Authorization': header, **({'Content-Type': 'application/json'} if data is not None else {})})
    response = connection.getresponse();status = response.status
    if stream:
        digest = hashlib.sha256();size = 0
        while True:
            chunk = response.read(65536)
            if not chunk:break
            digest.update(chunk);size += len(chunk)
        value = {'size': size, 'sha256': digest.hexdigest()}
    else:
        raw = response.read(1 << 20)
        value = json.loads(raw)
    connection.close()
    return status, value


def wait_for(label, operation, timeout=180):
    end = time.monotonic() + timeout
    while time.monotonic() < end:
        value = operation()
        if value:return value
        time.sleep(1)
    raise RuntimeError(label + ' did not complete')


def public(name, value):
    record = {'script_sha256': script_sha256, **value}
    put(root / 'results' / ('alias-' + name + '.json'), record)
    print(json.dumps(record), flush=True)

mailbox = sql("SELECT b.protocol_login,b.storage_ref,a.address FROM mail.mailbox b JOIN mail.address a ON a.mailbox_id=b.id AND a.is_default AND a.state='active' WHERE b.id=" + quote(box))[0]
user = mailbox['protocol_login'] + '@mailboxes.anas.invalid'
assert re.fullmatch(r'mbx_[a-f0-9]{32}@mailboxes.anas.invalid', user)
def smtp(raw):
    program = "import sys,json,smtplib\nx=json.load(sys.stdin)\nraw=x['raw'].replace(chr(13)+chr(10),chr(10)).replace(chr(10),chr(13)+chr(10)).encode()\nwith smtplib.SMTP('127.0.0.1',25,timeout=30) as client:\n client.ehlo('content.mailaccess.test');assert not client.sendmail('',[x['to']],raw)\n"
    result = subprocess.run(docker + ['exec', '-i', prefix + 'mail_dms', 'python3', '-c', program], input=json.dumps({'to': mailbox['address'], 'raw': raw.decode()}).encode(), capture_output=True)
    if result.returncode:
        (root / 'results/core-content-smtp-private.log').write_bytes(result.stderr)
        raise RuntimeError('local synthetic SMTP delivery failed')


def observe(subject):
    program = """import sys,json,re,subprocess,os,hashlib,stat
x=json.load(sys.stdin);assert re.fullmatch(r'store_[a-f0-9]{32}',x['storage'])
rows=json.loads(subprocess.check_output(['/usr/bin/doveadm','-f','json','fetch','-u',x['user'],'guid storageid flags','HEADER','Subject',x['subject']]))
if not rows:print('{}');sys.exit()
assert len(rows)==1;row=rows[0];storage=row['storageid'];assert '/' not in storage and chr(92) not in storage
found=[]
for parent,dirs,files in os.walk('/var/mail/'+x['storage'],followlinks=False):
 dirs[:]=[d for d in dirs if d not in ['tmp','home'] and not os.path.islink(os.path.join(parent,d))]
 if os.path.basename(parent) not in ['new','cur']:continue
 for name in files:
  path=os.path.join(parent,name)
  if name.split(':2,')[0]==storage and stat.S_ISREG(os.lstat(path).st_mode):found.append(path)
assert len(found)==1
h=hashlib.sha256();size=0
with open(found[0],'rb') as stream:
 while True:
  chunk=stream.read(65536)
  if not chunk:break
  h.update(chunk);size+=len(chunk)
print(json.dumps({'guid':row['guid'],'flags':row['flags'],'size':size,'sha256':h.hexdigest()}))
"""
    result = subprocess.run(docker + ['exec', '-i', prefix + 'mail_dms', 'python3', '-c', program], input=json.dumps({'user': user, 'storage': mailbox['storage_ref'], 'subject': subject}).encode(), capture_output=True)
    if result.returncode:
        (root / 'results/core-content-observe-private.log').write_bytes(result.stderr)
        raise RuntimeError('synthetic native content observation failed')
    return json.loads(result.stdout) or None

credentials = {'application_id': original_app, 'application_secret': book_config['mail_access']['application_secret']}
alias_a, alias_b = 'ma_filter_a@ad.mailaccess.test', 'ma_filter_b@ad.mailaccess.test'


def subscription():
    found = sql('SELECT id,version,configuration,revoked_at FROM mail.webhook_subscription WHERE application_id=' + quote(original_app) + ' AND mailbox_id=' + quote(box) + ' AND revoked_at IS NULL')
    assert len(found) == 1
    return found[0]


def event(guid, sub):
    found = sql('SELECT e.id,e.message_id,e.sequence,e.attempts,e.acknowledged_at,e.last_error,e.lease_until FROM mail.access_event e JOIN mail.access_message m ON m.id=e.message_id WHERE e.subscription_id=' + quote(sub) + ' AND m.backend_guid=' + quote(guid))
    assert len(found) <= 1
    return found[0] if found else None


def bookkeeping(expression):
    query = 'SELECT row_to_json(x) FROM (' + expression + ') x;'
    args = docker + ['exec', '-i', prefix + 'postgres', '/bin/sh', '-c', 'PGPASSWORD="$POSTGRES_PASSWORD" exec psql -X -w -v ON_ERROR_STOP=1 -h 127.0.0.1 -U "$POSTGRES_USER" -d bookkeeping -At']
    result = subprocess.run(args, input=query.encode(), capture_output=True, check=True)
    return [json.loads(line) for line in result.stdout.decode().splitlines() if line.startswith('{')]


def saved(message):
    found = bookkeeping('SELECT s.size_bytes,s.sha256 FROM bk_mail_source s WHERE message_id=' + quote(message))
    assert len(found) <= 1
    return found[0] if found else None


def delivery(address, header_address):
    subject = 'alias-filter-' + uuid.uuid4().hex
    raw = ('From: Synthetic <sender@example.invalid>\r\nTo: ' + header_address + '\r\nCc: ' + header_address + '\r\nSubject: ' + subject + '\r\n\r\nSynthetic trusted delivery test.\r\n' + ('X' * 76 + '\r\n') * (((21 << 20) + 77) // 78) + '\r\n').encode()
    # Exercise the installed authenticated source-consumer intake contract. The
    # loopback SMTP listener then traverses the real Milter/LMTP/private receipt
    # chain; ordinary public SMTP has no such address authority.
    metadata = {'source_id':str(uuid.uuid4()),'message_id':uuid.uuid4().hex,'mailbox_id':box,'owner_anchor':owner,'accepted_address':address,'claim_version':str(uuid.uuid4()),'envelope_from':'sender@example.invalid','sha256':hashlib.sha256(raw).hexdigest()}
    key = hashlib.sha256((metadata['source_id']+'\0'+metadata['message_id']+'\0'+box).encode()).hexdigest()
    target = urlsplit(mail_config['DMS']['URL']);assert target.scheme == 'https' and target.port == 9443
    network_name = next(n for n in containers['mail_dms']['NetworkSettings']['Networks'] if n in containers['mail']['NetworkSettings']['Networks'])
    target_ip = containers['mail_dms']['NetworkSettings']['Networks'][network_name]['IPAddress']
    program = """import sys,json,http.client,ssl,socket,time
x=json.load(sys.stdin);c=ssl.create_default_context(cadata=x['ca'])
def request(method,body=None):
 h=http.client.HTTPSConnection(x['hostname'],9443,context=c,timeout=30);h.sock=c.wrap_socket(socket.create_connection((x['ip'],9443),timeout=30),server_hostname=x['hostname'])
 headers={'Authorization':'Bearer '+x['token']}
 if body is not None:headers.update({'Content-Type':'message/rfc822','X-ANAS-Intake':json.dumps(x['metadata'],separators=(',',':'))})
 h.request(method,'/v1/intake/'+x['key'],body=body,headers=headers);r=h.getresponse();status=r.status;v=json.loads(r.read());h.close();return status,v
status,v=request('POST',x['raw'].encode());print(json.dumps({'http_status':status,'error_code':v.get('error','')}),flush=True);assert status in [200,503]
for _ in range(120):
 if v.get('state')=='stored':print(json.dumps({'id':v['id'],'state':v['state']}));break
 time.sleep(.5);status,v=request('GET');assert status in [200,503]
else:raise RuntimeError('private native intake did not finish')
"""
    data = {'metadata':metadata,'key':key,'raw':raw.decode(),'hostname':target.hostname,'ip':target_ip,'token':mail_config['DMS']['ServiceToken'],'ca':ca.read_text()}
    result = subprocess.run(['ip','netns','exec',namespace,'python3','-c',program], input=json.dumps(data).encode(), capture_output=True, timeout=150)
    if result.returncode:
        (root/'private'/('alias-intake-'+key+'-private.log')).write_bytes(result.stdout+result.stderr)
        raise RuntimeError('native private intake failed; private diagnostics retained')
    source = wait_for('native alias delivery', lambda: observe(subject))
    return {'subject': subject, 'intake_id':key, **source}


def start_consumer():
    subprocess.run(docker + ['start', prefix + 'bookkeeping'], stdout=subprocess.DEVNULL, check=True)
    def ready():
        value = json.loads(subprocess.check_output(docker + ['inspect', prefix + 'bookkeeping']))[0]
        return value['State']['Running'] and value['State'].get('Health', {}).get('Status') == 'healthy'
    wait_for('own consumer healthy', ready, 120)



def service(name, running):
    assert name in ['mail','bookkeeping']
    subprocess.run(docker + ['start' if running else 'stop', *([] if running else ['--time','20']), prefix+name], stdout=subprocess.DEVNULL, check=True)
    if running:
        def healthy():
            current = json.loads(subprocess.check_output(docker+['inspect',prefix+name]))[0]
            return current['State']['Running'] and current['State'].get('Health',{}).get('Status')=='healthy'
        wait_for('own '+name+' healthy',healthy,120)


program = """import sys,json,ldb
from samba.samdb import SamDB
from samba.auth import system_session
from samba.param import LoadParm
x=json.load(sys.stdin);assert x['name']=='ma_alice'
lp=LoadParm();lp.load('/etc/samba/smb.conf');db=SamDB(url='/var/lib/samba/private/sam.ldb',session_info=system_session(),lp=lp)
assert str(db.domain_dn()).lower()=='dc=ad,dc=mailaccess,dc=test'
rows=db.search(base='OU=People,'+str(db.domain_dn()),expression='(&(sAMAccountName=ma_alice)(anasIdentityAnchor='+x['owner']+'))',attrs=['userAccountControl','anasIdentityAnchor'])
assert len(rows)==1 and str(rows[0]['anasIdentityAnchor'][0])==x['owner']
flags=int(str(rows[0]['userAccountControl'][0]));op=x['operation']
if op=='read':assert flags&2==0
else:
 original=x['original'];assert original&2==0 and flags in [original,original|2]
 wanted=original|2 if op=='disable' else original
 if flags!=wanted:
  m=ldb.Message();m.dn=rows[0].dn;m['userAccountControl']=ldb.MessageElement(str(wanted),ldb.FLAG_MOD_REPLACE,'userAccountControl');db.modify(m)
 flags=int(str(db.search(base=rows[0].dn,scope=ldb.SCOPE_BASE,attrs=['userAccountControl'])[0]['userAccountControl'][0]));assert flags==wanted
print(json.dumps({'flags':flags,'operation':op}))
"""


def native_person(operation, original=None):
    payload={'name':'ma_alice','owner':owner,'operation':operation,'original':original}
    result=subprocess.run(docker+['exec','-i',prefix+'samba_dc','/usr/bin/python3','-c',program],input=json.dumps(payload).encode(),capture_output=True,timeout=30)
    if result.returncode:
        (root/'private'/('person-'+operation+'-private.log')).write_bytes(result.stderr)
        raise RuntimeError('synthetic account operation failed; private diagnostic retained')
    return json.loads(result.stdout)


def counts():
    return bookkeeping('SELECT l.subject,count(m.id) AS n FROM bk_ledger l LEFT JOIN bk_material m ON m.ledger_id=l.id GROUP BY l.subject ORDER BY l.subject')


current=subscription();assert current['configuration']['addresses']==[alias_a]
assert private(root/'results/alias-verified.json')['passed']
original=native_person('read')['flags']
original_path=root/'private/person-disabled-original.json'
if original_path.exists():
    assert private(original_path)=={'flags':original,'owner':owner}
else:put(original_path,{'flags':original,'owner':owner})
fault_schema='ma_person_'+uuid.uuid4().hex
fault_created=False
stream=None;connection=None

def mutate(statement):
    result=subprocess.run(docker+['exec','-i',prefix+'postgres','/bin/sh','-c','PGPASSWORD="$POSTGRES_PASSWORD" exec psql -X -w -v ON_ERROR_STOP=1 -h 127.0.0.1 -U "$POSTGRES_USER" -d mail -At'],input=statement.encode(),capture_output=True)
    if result.returncode:
        (root/'private/person-cleanup-sql-private.log').write_bytes(result.stderr)
        raise RuntimeError('own cleanup-fault operation failed; private diagnostic retained')


def create_fault():
    mutate('CREATE SCHEMA '+fault_schema+'; CREATE FUNCTION '+fault_schema+".fail_cleanup() RETURNS trigger LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $$ BEGIN IF NEW.id="+quote(current['id'])+"::uuid AND NEW.cleanup_state='complete' THEN RAISE EXCEPTION 'synthetic cleanup unavailable'; END IF; RETURN NEW; END $$; CREATE TRIGGER "+fault_schema+' BEFORE UPDATE OF cleanup_state ON mail.webhook_subscription FOR EACH ROW EXECUTE FUNCTION '+fault_schema+'.fail_cleanup();')


def drop_fault():
    mutate('DROP TRIGGER IF EXISTS '+fault_schema+' ON mail.webhook_subscription; DROP SCHEMA IF EXISTS '+fault_schema+' CASCADE;')


probe=None;queued=None;before=None;outcome={'passed':False,'subscription_id':current['id'],'version_before':current['version'],'original_account_flags':original}
try:
    print('STAGE pause only own consumer and scanner',flush=True)
    service('bookkeeping',False);service('mail',False)
    try:
        print('STAGE native valid-line 21MiB intake',flush=True)
        probe=delivery(alias_a,alias_b)
        put(root/'private'/('person-probe-'+uuid.uuid4().hex+'.json'),probe)
        print('STAGE final native original stored',flush=True)
    finally:service('mail',True)
    print('STAGE own Mail healthy',flush=True)
    assert probe['size']>20<<20
    queued=wait_for('real queued event before account disable',lambda:event(probe['guid'],current['id']),120)
    assert saved(queued['message_id']) is None
    raw='/subscriptions/'+current['id']+'/events/'+queued['id']+'/raw'
    wait_for('current positive raw before disable',lambda:request(credentials,'GET',raw,stream=True)==(200,{'size':probe['size'],'sha256':probe['sha256']}),90)
    print('STAGE complete positive raw verified',flush=True)
    before=counts()
    # Keep an actual HTTPS original response in flight with a small TCP receive
    # window. No fake operation map or synthetic consent is used.
    target=urlsplit(provider_url)
    transport=socket.create_connection((connect_ip,target.port),timeout=15)
    transport.setsockopt(socket.SOL_SOCKET,socket.SO_RCVBUF,1024)
    connection=http.client.HTTPSConnection(target.hostname,target.port,context=context,timeout=15)
    connection.sock=context.wrap_socket(transport,server_hostname=target.hostname)
    auth='Basic '+base64.b64encode((credentials['application_id']+':'+credentials['application_secret']).encode()).decode()
    connection.request('GET',target.path+raw,headers={'Authorization':auth})
    stream=connection.getresponse();assert stream.status==200
    received=len(stream.read(1024));assert received==1024
    fault_started=__import__('datetime').datetime.now(__import__('datetime').timezone.utc).isoformat()
    fault_created=True;create_fault()
    print('STAGE real stream open and cleanup fault installed',flush=True)
    native_person('disable',original)
    print('STAGE synthetic native account disabled',flush=True)
    assert request(credentials,'GET',raw)[0]==403
    def state():return sql('SELECT version,revoked_at,cleanup_state FROM mail.webhook_subscription WHERE id='+quote(current['id']))[0]
    revoked=wait_for('disabled person consent persists pending cleanup',lambda:(lambda v:v if v['revoked_at'] is not None and v['cleanup_state']=='pending' else None)(state()),120)
    print('STAGE revocation durable with pending cleanup',flush=True)
    def cleanup_attempted_after_cancel():
        log=subprocess.run(docker+['logs','--since',fault_started,prefix+'postgres'],capture_output=True,check=True)
        data=log.stdout+log.stderr
        return b'synthetic cleanup unavailable' in data and fault_schema.encode() in data
    wait_for('cleanup fault reached after in-flight cancellation',cleanup_attempted_after_cancel,90)
    outcome['cleanup_attempt_after_operations_canceled']=True
    # Keep the small window until cancellation has finished, then drain only
    # already-buffered bytes promptly; do not confuse local timeout with EOF.
    connection.sock.setsockopt(socket.SOL_SOCKET,socket.SO_RCVBUF,1<<20)
    connection.sock.settimeout(60)
    try:
        while True:
            block=stream.read(65536)
            if not block:break
            received+=len(block)
    except http.client.IncompleteRead as error:received+=len(error.partial)
    except (TimeoutError,socket.timeout):raise RuntimeError('stream did not terminate after revocation; a local timeout is not cancellation evidence')
    except (ConnectionResetError,ssl.SSLEOFError):pass
    finally:stream.close();stream=None;connection.close();connection=None
    assert 1024<=received<probe['size'],'in-flight original completed after persistent revocation'
    print('STAGE incomplete stream terminated by peer',flush=True)
    outcome['in_flight_original_canceled']=True
    outcome['received_bytes_before_cutoff']=received
    outcome['native_original_size']=probe['size']
    # The actual SQL fault survives a Mail process restart. It must not erase
    # durable revocation or report the pending cleanup as complete.
    service('mail',False);service('mail',True)
    assert state()['revoked_at'] is not None and state()['cleanup_state']=='pending'
    assert request(credentials,'GET',raw)[0]==403
    outcome['pending_cleanup_survives_restart']=True
    print('STAGE pending cleanup preserved across restart',flush=True)
    drop_fault();fault_created=False
    wait_for('cleanup resumes after dependency recovers',lambda:state()['cleanup_state']=='complete',120)
    service('bookkeeping',True)
    time.sleep(20)
    assert saved(queued['message_id']) is None and counts()==before
    assert event(probe['guid'],current['id'])['acknowledged_at'] is None
    assert request(credentials,'GET','/application/signing-keys')[0]==200
    outcome.update({'native_account_disabled_denies_content':True,'new_probe_message_id':queued['message_id'],'new_probe_event_id':queued['id'],'no_business_write_for_disabled_or_other_user':True,'application_registration_remains_valid':True,'cleanup_fault_not_reported_complete':True,'cleanup_complete_after_recovery':True})
finally:
    if stream is not None:stream.close()
    if connection is not None:connection.close()
    if fault_created:drop_fault()
    restored=native_person('restore',original);assert restored['flags']==original
    service('mail',True);service('bookkeeping',True)
    outcome['original_account_flags_restored']=True
    if queued is not None:
        assert sql('SELECT revoked_at IS NOT NULL AS revoked FROM mail.webhook_subscription WHERE id='+quote(current['id']))[0]['revoked']
        assert request(credentials,'GET','/subscriptions/'+current['id']+'/events/'+queued['id']+'/raw')[0]==403
        outcome['re_enable_does_not_revive_old_consent']=True
    public('person-disabled',outcome)
assert all(outcome.get(k) for k in ['native_account_disabled_denies_content','no_business_write_for_disabled_or_other_user','original_account_flags_restored','re_enable_does_not_revive_old_consent','in_flight_original_canceled','pending_cleanup_survives_restart','cleanup_complete_after_recovery'])
outcome['passed']=True;public('person-disabled-verified',outcome)
