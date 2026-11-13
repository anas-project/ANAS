#!/usr/bin/env python3
# TEST_CASES: MAILACCESS-T-035
"""Actual native aliases and queued-consent narrowing in the authorized namespace."""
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
assert containers['mail']['Image'] == 'sha256:11e72e89cab22e02e9ddae9e258f43a83ad9ba9d6a1eccacb225c2b307c02c85'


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
parser.add_argument('--phase', choices=['prepare','verify'])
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
    raw = ('From: Synthetic <sender@example.invalid>\r\nTo: ' + header_address + '\r\nCc: ' + header_address + '\r\nSubject: ' + subject + '\r\n\r\nSynthetic trusted delivery test.\r\n').encode()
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


if phase == 'prepare':
    assert not state_path.exists()
    assert containers['bookkeeping']['State']['Running'] and containers['bookkeeping']['State']['Health']['Status'] == 'healthy'
    current = subscription();assert current['configuration']['address_scope'] == 'mailbox'
    assert sorted(r['address'] for r in sql("SELECT address FROM mail.address WHERE mailbox_id=" + quote(box) + " AND state='active' AND address IN (" + quote(alias_a) + ',' + quote(alias_b) + ')')) == [alias_a, alias_b]
    status, page = request(credentials, 'GET', '/subscriptions/' + current['id'] + '/messages?limit=1')
    assert status == 200 and page.get('next_cursor')
    leave_stopped = False
    try:
        subprocess.run(docker + ['stop', '--time', '20', prefix + 'bookkeeping'], stdout=subprocess.DEVNULL, check=True)
        source = delivery(alias_b, alias_a)
        queued = wait_for('real queued alias-B event', lambda: (lambda e: e if e and e['attempts'] >= 1 and e['lease_until'] is None and not e['acknowledged_at'] else None)(event(source['guid'], current['id'])))
        facts = sql('SELECT facts FROM mail.access_message WHERE id=' + quote(queued['message_id']))[0]['facts']
        assert facts['address_facts_known'] and facts['addresses'] == [alias_b]
        assert saved(queued['message_id']) is None
        assert request(credentials, 'GET', '/subscriptions/' + current['id'] + '/events/' + queued['id'] + '/raw', stream=True) == (200, {'size':source['size'], 'sha256':source['sha256']})
        put(state_path, {'subscription': current, 'probe': source, 'event': queued, 'cursor': page['next_cursor'], 'consumer_stopped': True})
        public('prepared', {'passed': True, 'subscription_id': current['id'], 'version': current['version'], 'queued_event_id': queued['id'], 'message_id': queued['message_id'], 'actual_failed_push': True, 'no_consumer_material': True, 'consumer_temporarily_stopped': True})
        leave_stopped = True
    finally:
        if not leave_stopped:start_consumer()
    raise SystemExit(0)

state = private(state_path)
try:
    current = subscription();old = state['subscription'];queued = state['event']
    assert current['id'] == old['id'] and current['version'] == old['version'] + 1
    assert current['configuration']['address_scope'] == 'addresses' and current['configuration']['addresses'] == [alias_a]
    base = '/subscriptions/' + current['id']
    assert request(credentials, 'GET', base + '/events/' + queued['id'] + '/raw')[0] == 403
    assert request(credentials, 'GET', base + '/messages?cursor=' + state['cursor'])[0] == 409
    start_consumer()
    observations = root / 'private/alias-narrow-native-v3.json'
    pair = private(observations) if observations.exists() else {}
    if 'allowed' not in pair:
        prior = sql("SELECT facts FROM mail.access_message WHERE mailbox_id=" + quote(box) + " AND facts->>'address_facts_known'='true' AND facts->'addresses' @> " + quote(json.dumps([alias_a])) + "::jsonb ORDER BY received_at DESC LIMIT 1")
        if prior:
            guid = prior[0]['facts']['guid']
            found = json.loads(subprocess.check_output(docker + ['exec', prefix + 'mail_dms', '/usr/bin/doveadm','-f','json','fetch','-u',user,'guid hdr.subject','GUID',guid]))
            assert len(found) == 1 and found[0]['guid'] == guid
            subject = found[0]['hdr.subject'];assert re.fullmatch(r'alias-filter-[a-f0-9]{32}', subject)
            pair['allowed'] = {'subject':subject, **observe(subject)}
        else:pair['allowed'] = delivery(alias_a, alias_b)
        put(observations, pair)
    if 'excluded' not in pair:
        pair['excluded'] = delivery(alias_b, alias_a);put(observations, pair)
    allowed, excluded = pair['allowed'], pair['excluded']
    # Native proof can complete just after the UID scanner passes. The existing
    # five-minute sweep revisits that durable gap without SQL cursor changes.
    accepted = wait_for('alias A matching event after automatic proof sweep', lambda: event(allowed['guid'], current['id']), 420)
    original = wait_for('actual consumer saves permitted A', lambda: saved(accepted['message_id']))
    assert original == {'size_bytes':allowed['size'], 'sha256':allowed['sha256']}
    def excluded_facts():
        found = sql('SELECT facts FROM mail.access_message WHERE backend_guid=' + quote(excluded['guid']) + ' AND mailbox_id=' + quote(box))
        return found[0]['facts'] if found and found[0]['facts']['address_facts_known'] else None
    facts = wait_for('B proof automatically reobserved', excluded_facts, 420)
    assert event(excluded['guid'], current['id']) is None
    assert facts['address_facts_known'] and facts['addresses'] == [alias_b]
    assert event(state['probe']['guid'], current['id'])['acknowledged_at'] is None
    assert saved(queued['message_id']) is None
    cursor = '';seen_cursors = set();items = [];page_count = 0;empty_pages = 0
    while True:
        path = base + '/messages?limit=200' + ('&cursor=' + cursor if cursor else '')
        status, page = request(credentials, 'GET', path);assert status == 200
        assert page['application_id'] == original_app and page['subscription_id'] == current['id'] and page['owner_anchor'] == owner and page['authorization_version'] == current['version']
        items.extend(page['items']);page_count += 1;empty_pages += not page['items']
        assert page['backfill_status'] == 'gap' and page['backfill_error'] == 'address_facts_unavailable'
        cursor = page['next_cursor']
        if not cursor:
            assert page['complete'];break
        assert not page['complete'] and cursor not in seen_cursors and page_count < 100
        seen_cursors.add(cursor)
    assert all(e['message_id'] != queued['message_id'] for e in items)
    assert accepted['id'] in [e['event_id'] for e in items]
    public('verified', {'passed': True, 'subscription_id':current['id'], 'version':current['version'], 'queued_event_id':queued['id'], 'queued_message_not_delivered_or_saved':True, 'queued_raw_denied':True, 'old_cursor_requires_restart':True, 'forged_headers_do_not_grant_or_remove_scope':True, 'alias_A_saved_sha256':original['sha256'],'allowed_message_id':accepted['message_id'],'allowed_event_id':accepted['id'],'allowed_guid':allowed['guid'],'trusted_private_intake_and_native_SMTP':True,'unknown_ordinary_SMTP_remains_visible_gap':True,'automatic_proof_resweep':True, 'alias_B_unmatched':True, 'current_pages_exclude_B':True,'page_count':page_count,'empty_filtered_pages':empty_pages})
finally:
    start_consumer()
