#!/usr/bin/env python3
# TEST_CASES: MAILACCESS-T-034
"""Second synthetic installation and receiver inside the authorized test namespace."""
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
    assert value['State']['Running'] and value['State'].get('Health', {}).get('Status') == 'healthy'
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
state_path = root / 'private/secondary-installation.json'
receiver_config_path = root / 'private/secondary-receiver.json'
control_path = root / 'private/secondary-receiver-control.json'
stats_path = root / 'results/secondary-receiver-stats.json'
callback_states = root / 'private/secondary-callback-states.json'
parser = argparse.ArgumentParser(description=__doc__)
parser.add_argument('--phase', choices=['prepare', 'link', 'tls', 'redirect', 'rotate', 'ack', 'verify', 'revoke', 'signing-grace', 'stop'])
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


def provider_operation(operation, state, allow=True):
    path = root / 'private/secondary-provider.env'
    assert not path.exists()
    request = {k: state[k] for k in ['application_id', 'application_secret', 'declaration']}
    fd = os.open(path, os.O_WRONLY | os.O_CREAT | os.O_EXCL, 0o600)
    try:
        with os.fdopen(fd, 'w') as stream:stream.write('ANAS_MAIL_ACCESS_REQUEST=' + json.dumps(request, separators=(',', ':')) + '\n')
        result = subprocess.run(docker + ['exec', '--env-file', str(path), prefix + 'mail', '/anas-mail', 'mail-access-provider', operation], capture_output=True, timeout=45)
        assert (result.returncode == 0) == allow, 'secondary installation operation unexpected result'
        return json.loads(result.stdout) if allow else None
    finally:path.unlink(missing_ok=True)


def wait_for(label, operation, timeout=180):
    end = time.monotonic() + timeout
    while time.monotonic() < end:
        value = operation()
        if value:return value
        time.sleep(1)
    raise RuntimeError(label + ' did not complete')


def public(name, value):
    record = {'script_sha256': script_sha256, **value}
    put(root / 'results' / ('secondary-' + name + '.json'), record)
    print(json.dumps(record), flush=True)


if phase == 'prepare':
    build = json.loads((root / 'results/secondary-receiver-build.json').read_text())
    binary = root / 'bin/mail-access-receiver'
    assert build['build_exit'] == 0 and hashlib.sha256(binary.read_bytes()).hexdigest() == build['binary_sha256']
    domain = book_config['mail_access']['identity_domain']
    if state_path.exists():
        state = private(state_path)
        assert state['original_application_id'] == original_app and state['owner_anchor'] == owner
        assert not state.get('prepared'), 'secondary installation already prepared'
    else:
        application_id = str(uuid.uuid4())
        declaration = {'instance_key': 'anas/' + application_id, 'display_name': 'Mail Access acceptance receiver', 'identity_domain': domain, 'webhook_uri': 'https://bookkeeping.mailaccess.test:29446/api/mail/webhook', 'configuration_entry_uri': 'https://bookkeeping.mailaccess.test:29446/configured', 'event_version': 'anas.mail.event/v1', 'delivery_modes': ['notification'], 'required_delivery_mode': 'notification', 'interfaces': ['raw_mime'], 'required_interfaces': [], 'supports_history': False}
        state = {'application_id': application_id, 'application_secret': 'mwa_' + secrets.token_hex(32), 'declaration': declaration, 'owner_anchor': owner, 'mailbox_id': box, 'original_application_id': original_app}
        put(state_path, state)
    assert state['application_id'] != original_app
    installation = provider_operation('ensure', state)
    assert installation['application']['id'] == state['application_id']
    state['provider_id'] = installation['application']['provider_id']
    assert sql('SELECT count(*) AS n FROM mail.webhook_subscription WHERE application_id=' + quote(state['application_id']))[0]['n'] == 0
    current = sql('SELECT id FROM mail.webhook_subscription WHERE application_id=' + quote(original_app) + ' AND mailbox_id=' + quote(box) + ' AND revoked_at IS NULL')
    assert len(current) == 1
    assert request(state, 'GET', '/subscriptions/' + current[0]['id'] + '/messages')[0] == 403
    assert request(state, 'GET', '/subscriptions/' + str(uuid.uuid4()) + '/events/' + str(uuid.uuid4()) + '/raw')[0] == 403
    assert request(state, 'GET', '/application/signing-keys')[0] == 200
    certificate = mapped(containers['mail'], mail_config['Protocol']['CertFile']).resolve()
    key = mapped(containers['mail'], mail_config['Protocol']['KeyFile']).resolve()
    assert certificate.is_relative_to(root) and key.is_relative_to(root)
    checked = subprocess.run(['openssl', 'verify', '-CAfile', str(ca), '-verify_hostname', 'bookkeeping.mailaccess.test', str(certificate)], capture_output=True)
    assert checked.returncode == 0, 'fixture trusted certificate does not cover the fixed receiver hostname'
    bad_cert, bad_key = root / 'private/secondary-untrusted.crt', root / 'private/secondary-untrusted.key'
    if not bad_cert.exists():
        assert not bad_key.exists()
        result = subprocess.run(['openssl', 'req', '-x509', '-newkey', 'ed25519', '-nodes', '-keyout', str(bad_key), '-out', str(bad_cert), '-subj', '/CN=bookkeeping.mailaccess.test', '-addext', 'subjectAltName=DNS:bookkeeping.mailaccess.test', '-days', '1'], capture_output=True)
        assert result.returncode == 0, 'fixture negative certificate creation failed'
        bad_key.chmod(0o600)
    put(control_path, {'bad_tls': False, 'redirect': False, 'drop_ack': False})
    if not callback_states.exists():put(callback_states, {})
    receiver_config = {'root': str(root), 'listen': connect_ip + ':29446', 'capture_listen': connect_ip + ':29447', 'target': state['declaration']['webhook_uri'], 'provider': provider_url, 'connect_ip': connect_ip, 'application_id': state['application_id'], 'application_secret': state['application_secret'], 'provider_id': state['provider_id'], 'identity_domain': domain, 'owner_anchor': owner, 'mailbox_ids': [primary_box, box], 'ca_file': str(ca), 'cert_file': str(certificate), 'key_file': str(key), 'bad_cert_file': str(bad_cert), 'bad_key_file': str(bad_key), 'control_file': str(control_path), 'stats_file': str(stats_path), 'inbox_dir': str(root / 'private/secondary-inbox'), 'callback_states_file': str(callback_states)}
    put(receiver_config_path, receiver_config)
    process_path = root / 'results/secondary-receiver-process.json'
    assert not process_path.exists(), 'do not start a second receiver process'
    with (root / 'private/secondary-receiver-process.log').open('wb') as log:
        child = subprocess.Popen(['ip', 'netns', 'exec', namespace, str(binary), str(receiver_config_path)], stdout=log, stderr=subprocess.STDOUT, start_new_session=True)
    put(process_path, {'pid': child.pid, 'binary_sha256': build['binary_sha256'], 'namespace': namespace})
    def ready():
        if child.poll() is not None:raise RuntimeError('secondary receiver exited during setup')
        try:
            connection = socket.create_connection((connect_ip, 29446), timeout=1);connection.close();return True
        except OSError:return False
    wait_for('secondary receiver listener', ready, 30)
    state['prepared'] = True;put(state_path, state)
    public('prepared', {'passed': True, 'application_id': state['application_id'], 'provider_id': state['provider_id'], 'installation_created': installation.get('created', False), 'installation_grants_no_content': True, 'existing_application_subscription_denied': True, 'runtime_source': build['binary_sha256'], 'receiver_namespace': namespace})
    raise SystemExit(0)

state = private(state_path)
assert state.get('prepared') and state['original_application_id'] == original_app and state['owner_anchor'] == owner
if phase == 'link':
    nonce = secrets.token_urlsafe(32)
    status, link = request(state, 'POST', '/link-requests', {'identity_domain': state['declaration']['identity_domain'], 'owner_anchor': owner, 'state': nonce})
    assert status == 201 and link['application_id'] == state['application_id']
    pending = private(callback_states);pending[hashlib.sha256(nonce.encode()).hexdigest()] = int(time.time()) + 300;put(callback_states, pending)
    value = {'configuration_url': link['configuration_url'], 'application_id': state['application_id'], 'mailbox_id': str(uuid.UUID(os.environ.get('MAIL_ACCESS_SECONDARY_MAILBOX', box))), 'display_name': state['declaration']['display_name'], 'receiver_origin': 'https://bookkeeping.mailaccess.test:29446', 'callback_path': '/configured'}
    assert value['mailbox_id'] in [primary_box, box]
    target = root / 'browser-input/secondary-link.json';put(target, value);os.chown(target, 1000, 1000)
    public('link-created', {'passed': True, 'application_id': state['application_id'], 'mailbox_id': box, 'one_time_context_only': True})
    raise SystemExit(0)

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


def subscriptions(application):
    return sql('SELECT id,application_id,mailbox_id,version,configuration,revoked_at,cleanup_state FROM mail.webhook_subscription WHERE application_id=' + quote(application) + ' ORDER BY id')


def selected():
    found = [s for s in subscriptions(state['application_id']) if s['mailbox_id'] == box and s['revoked_at'] is None]
    assert len(found) == 1
    return found[0]


def event(guid):
    found = sql('SELECT e.id,e.message_id,e.sequence,e.attempts,e.acknowledged_at,e.last_error,e.lease_until FROM mail.access_event e JOIN mail.access_message m ON m.id=e.message_id WHERE e.subscription_id=' + quote(selected()['id']) + ' AND m.backend_guid=' + quote(guid))
    assert len(found) <= 1
    return found[0] if found else None


def stats():
    return private(stats_path)


def controller(**changes):
    current = private(control_path);current.update(changes);put(control_path, current)


def fixture_request(port):
    connection = http.client.HTTPSConnection('bookkeeping.mailaccess.test', port, context=context, timeout=20)
    connection.sock = context.wrap_socket(socket.create_connection((connect_ip, port), timeout=20), server_hostname='bookkeeping.mailaccess.test')
    connection.request('POST', '/capture', body=b'positive reachability control')
    response = connection.getresponse();status = response.status;response.read();connection.close();return status



def private_rotation(allow):
    operation = root / 'private' / ('secondary-rotate-' + uuid.uuid4().hex);operation.mkdir(mode=0o700)
    put(operation / 'request.json', {'application_id': state['application_id']})
    env = operation / 'command.env'
    allowed = {k: v for k, v in mail_env.items() if k.startswith('MAIL_DB_') or k == 'MAIL_IDENTITY_CONFIG'}
    assert len([k for k in allowed if k.startswith('MAIL_DB_')]) == 5
    assert all('\n' not in v for v in allowed.values())
    env.write_text(''.join(k + '=' + v + '\n' for k, v in allowed.items()));env.chmod(0o600)
    name = prefix + 'secondary_rotate_once';args = docker + ['run', '--rm', '--name', name, '--label', 'anas.mail-matrix-test=ma-matrix-b7c4e1', '--read-only', '--cap-drop', 'ALL', '--user', '0', '--network', next(n for n in containers['mail']['NetworkSettings']['Networks'] if n in containers['postgres']['NetworkSettings']['Networks']), '--env-file', str(env)]
    for mount in containers['mail']['Mounts']:
        if mount['Type'] == 'bind':args += ['--mount', 'type=bind,src=' + mount['Source'] + ',dst=' + mount['Destination'] + ',readonly']
    args += ['--mount', 'type=bind,src=' + str(operation) + ',dst=/operation', containers['mail']['Image'], 'mail-access-rotate', '/operation/request.json', '/operation/result.json']
    with (operation / 'execution.log').open('wb') as log:result = subprocess.run(args, stdout=log, stderr=subprocess.STDOUT, timeout=60)
    env.unlink(missing_ok=True)
    assert (result.returncode == 0) == allow, 'trusted rotation result differs; private diagnostic retained'
    return private(operation / 'result.json') if allow else None


probe_path = root / 'results/secondary-native-probe.json'
if phase == 'tls':
    assert not probe_path.exists(), 'do not duplicate the native probe'
    sub = selected();assert sub['configuration']['interfaces'] == ['raw_mime'] and sub['configuration']['history'] == 'none'
    # Set the untrusted certificate before any sender connection to this origin.
    before = stats();controller(bad_tls=True)
    subject = 'secondary-boundaries-' + uuid.uuid4().hex
    smtp(('From: Synthetic <sender@example.invalid>\r\nTo: Untrusted header <forged@example.invalid>\r\nSubject: ' + subject + '\r\nMessage-ID: <' + uuid.uuid4().hex + '@example.invalid>\r\nContent-Type: text/plain; charset=utf-8\r\n\r\nNotification must not include this private synthetic subject or body.\r\n').encode())
    source = wait_for('native secondary source', lambda: observe(subject));put(probe_path, {'subject': subject, **source})
    current = wait_for('failed TLS delivery', lambda: (lambda e: e if e and e['attempts'] >= 1 and e['lease_until'] is None and e['last_error'] == 'transport_failed' else None)(event(source['guid'])))
    after = stats();assert after['handshakes'] > before['handshakes'] and after['requests'] == before['requests'] and current['acknowledged_at'] is None
    assert subscriptions(state['application_id']) == [sub]
    public('tls', {'passed': True, 'subscription_id': sub['id'], 'event_id': current['id'], 'message_id': current['message_id'], 'sender_error': current['last_error'], 'untrusted_tls_has_no_http_request': True, 'native_sha256': source['sha256'], 'native_size': source['size']})
    raise SystemExit(0)

if phase == 'redirect':
    source = private(probe_path);assert event(source['guid'])['acknowledged_at'] is None
    controller(bad_tls=False, redirect=True)
    assert fixture_request(29447) == 202
    before = stats();assert before['captures'] >= 1
    # Prove the redirect destination from the actual sender's network, too.
    assert set(containers['mail']['NetworkSettings']['Networks']) & set(containers['mail_dms']['NetworkSettings']['Networks'])
    program = "import json,sys,ssl,http.client,socket; x=json.load(sys.stdin); c=ssl.create_default_context(cadata=x['ca']); h=http.client.HTTPSConnection('bookkeeping.mailaccess.test',29447,context=c,timeout=15); h.sock=c.wrap_socket(socket.create_connection((x['ip'],29447),timeout=15),server_hostname='bookkeeping.mailaccess.test'); h.request('POST','/capture',body=b'positive-control'); r=h.getresponse(); assert r.status==202; r.read(); h.close()"
    result = subprocess.run(docker + ['exec', '-i', prefix + 'mail_dms', 'python3', '-c', program], input=json.dumps({'ca': ca.read_text(), 'ip': connect_ip}).encode(), capture_output=True, timeout=25)
    assert result.returncode == 0, 'redirect capture must be reachable from the real sender network'
    before = stats()
    current = wait_for('actual redirect response', lambda: (lambda e: e if e and stats()['redirects'] > before['redirects'] and e['lease_until'] is None and e['last_error'] == 'receiver_failed' else None)(event(source['guid'])), 180)
    after = stats();assert after['captures'] == before['captures'] and current['acknowledged_at'] is None
    public('redirect', {'passed': True, 'event_id': current['id'], 'actual_redirect_responses': after['redirects'] - before['redirects'], 'capture_positive_control': True, 'redirect_target_receives_no_sender_request': True, 'sender_error': current['last_error']})
    raise SystemExit(0)

if phase == 'rotate':
    before = subscriptions(state['application_id']);peers = subscriptions(original_app)
    old_keys = request(state, 'GET', '/application/signing-keys');assert old_keys[0] == 200
    rotated = private_rotation(True);old_state = dict(state)
    assert rotated['application']['id'] == state['application_id'] and rotated['application_secret'] != state['application_secret']
    put(root / 'private/secondary-old-credential.json', old_state)
    state['application_secret'] = rotated['application_secret'];state['rotated_at'] = int(time.time());state['old_key_ids'] = sorted(old_keys[1]['keys']);put(state_path, state)
    config = private(receiver_config_path);config['application_secret'] = state['application_secret'];put(receiver_config_path, config)
    assert request(old_state, 'GET', '/application/signing-keys')[0] == 403
    new_keys = request(state, 'GET', '/application/signing-keys');assert new_keys[0] == 200 and len(new_keys[1]['keys']) == len(old_keys[1]['keys']) + 1
    assert all(k in new_keys[1]['keys'] for k in old_keys[1]['keys'])
    source = private(probe_path);current = event(source['guid'])
    assert request(state, 'GET', '/subscriptions/' + selected()['id'] + '/events/' + current['id'] + '/raw', stream=True) == (200, {'size': source['size'], 'sha256': source['sha256']})
    assert subscriptions(state['application_id']) == before and subscriptions(original_app) == peers
    public('rotate', {'passed': True, 'application_id': state['application_id'], 'all_consents_unchanged': True, 'other_application_unchanged': True, 'old_secret_denied': True, 'new_secret_full_raw_verified': True, 'previous_signing_key_in_grace': True, 'rotated_at': state['rotated_at']})
    raise SystemExit(0)

if phase == 'ack':
    attempt = os.environ.get('MAIL_ACCESS_SECONDARY_ACK_ATTEMPT', 'first');assert re.fullmatch(r'[a-z0-9]+', attempt)
    ack_probe_path = root / 'results' / ('secondary-ack-probe-' + attempt + '.json')
    assert not ack_probe_path.exists(), 'preserve any previous ACK probe instead of duplicating it'
    before = stats();controller(bad_tls=False, redirect=False, drop_ack=True)
    subject = 'secondary-durable-ack-' + uuid.uuid4().hex
    smtp(('From: Synthetic <sender@example.invalid>\r\nTo: forged@example.invalid\r\nSubject: ' + subject + '\r\n\r\nSynthetic ACK recovery original.\r\n').encode())
    source = wait_for('native ACK probe', lambda: observe(subject));put(ack_probe_path, {'subject': subject, **source})
    current = wait_for('new ACK event', lambda: event(source['guid']));assert current['acknowledged_at'] is None
    wait_for('durable receive then discard ACK', lambda: (root / 'private/secondary-inbox' / (current['id'] + '.ack-discarded')).is_file(), 300)
    dropped = event(source['guid']);assert dropped['acknowledged_at'] is None
    assert (root / 'private/secondary-inbox' / (current['id'] + '.json')).is_file()
    current_after = wait_for('same event successfully acknowledged on retry', lambda: (lambda e: e if e['acknowledged_at'] else None)(event(source['guid'])), 300)
    after = stats();assert current_after['id'] == current['id'] and current_after['message_id'] == current['message_id']
    assert len([p for p in (root / 'private/secondary-inbox').glob(current['id'] + '.json')]) == 1
    assert current_after['attempts'] == 2 and after['valid_attempts'] >= before['valid_attempts'] + 2
    assert after['last_mode'] == 'notification' and not after['last_body_present'] and after['last_attachment_count'] == 0
    source_after = observe(subject);assert source_after == {k:source[k] for k in ['guid','flags','size','sha256']}
    public('ack', {'passed': True, 'event_id': current['id'], 'message_id': current['message_id'], 'durable_receipt_before_dropped_ack': True, 'sender_retry_same_event': True, 'unique_receipt_count': 1, 'valid_attempts_delta': after['valid_attempts'] - before['valid_attempts'], 'notification_has_no_body_or_attachments': True, 'unread_and_source_unchanged': True})
    raise SystemExit(0)

if phase == 'verify':
    source = private(probe_path);current = event(source['guid']);sub = selected();path = '/subscriptions/' + sub['id'] + '/events/' + current['id']
    assert request(state, 'GET', '/subscriptions/' + sub['id'] + '/messages')[0] == 403
    status, envelope = request(state, 'GET', path)
    assert status == 200 and envelope['mode'] == 'notification' and not envelope.get('body') and not envelope.get('attachments')
    assert source['subject'] not in json.dumps(envelope) and 'private synthetic' not in json.dumps(envelope)
    for suffix in ['/attachments', '/body']:
        assert request(state, 'GET', path + suffix)[0] == 403
    assert request(state, 'GET', path + '/raw', stream=True) == (200, {'size': source['size'], 'sha256': source['sha256']})
    app1 = {'application_id': original_app, 'application_secret': book_config['mail_access']['application_secret']}
    assert request(app1, 'GET', path + '/raw')[0] == 403
    peers = [s for s in subscriptions(original_app) if s['mailbox_id'] == box and s['revoked_at'] is None];assert len(peers) == 1
    old_event = sql('SELECT id,message_id FROM mail.access_event WHERE subscription_id=' + quote(peers[0]['id']) + ' AND message_id=' + quote(current['message_id']))
    assert len(old_event) == 1
    assert request(state, 'GET', '/subscriptions/' + peers[0]['id'] + '/events/' + old_event[0]['id'] + '/raw')[0] == 403
    peer_raw = '/subscriptions/' + peers[0]['id'] + '/events/' + old_event[0]['id'] + '/raw'
    if peers[0]['configuration']['address_scope'] == 'mailbox':
        assert request(app1, 'GET', peer_raw, stream=True) == (200, {'size': source['size'], 'sha256': source['sha256']})
    else:
        assert peers[0]['configuration']['addresses'] == ['ma_filter_a@ad.mailaccess.test']
        assert request(app1, 'GET', peer_raw)[0] == 403
    public('scope', {'passed': True, 'application_id': state['application_id'], 'event_id': current['id'], 'message_id': current['message_id'], 'pagination_and_body_ungranted': True, 'cross_application_both_directions_denied': True, 'same_native_instance_same_message_id': True, 'only_explicit_raw_allowed': True})
    raise SystemExit(0)

if phase == 'revoke':
    before = [s for s in subscriptions(state['application_id']) if s['revoked_at'] is None];assert len(before) == 2
    peers = subscriptions(original_app);source = private(probe_path);selected_id = selected()['id'];current = event(source['guid'])
    assert provider_operation('revoke', state)['application']['revoked']
    after = wait_for('all secondary subscriptions durably terminated', lambda: (lambda found: found if len(found) >= 2 and all(s['revoked_at'] is not None and s['cleanup_state'] == 'complete' for s in found) else None)(subscriptions(state['application_id'])))
    assert request(state, 'GET', '/subscriptions/' + selected_id + '/events/' + current['id'] + '/raw')[0] == 403
    provider_operation('ensure', state, allow=False)
    assert request(state, 'GET', '/application/signing-keys')[0] == 403
    private_rotation(False)
    assert subscriptions(original_app) == peers
    public('revoked', {'passed': True, 'application_id': state['application_id'], 'terminated_subscription_count': len(after), 'cleanup_complete': True, 'reinstall_does_not_revive': True, 'rotation_after_revocation_denied': True, 'other_application_unchanged': True})
    raise SystemExit(0)

if phase == 'signing-grace':
    assert time.time() >= state['rotated_at'] + 301, 'rotation grace is still active; do other independent work first'
    status, current = request(state, 'GET', '/application/signing-keys');assert status == 200
    assert len(current['keys']) == 1 and all(k not in current['keys'] for k in state['old_key_ids'])
    public('signing-grace', {'passed': True, 'old_keys_expired': True, 'current_key_count': 1, 'elapsed_seconds': int(time.time()) - state['rotated_at']})
    raise SystemExit(0)

if phase == 'stop':
    process = private(root / 'results/secondary-receiver-process.json');pid = process['pid']
    command = Path('/proc/' + str(pid) + '/cmdline').read_bytes().split(b'\0')
    binary = Path(process.get('binary_path', str(root / 'bin/mail-access-receiver')))
    assert binary.parent == root / 'bin' and hashlib.sha256(binary.read_bytes()).hexdigest() == process['binary_sha256']
    assert command[:2] == [str(binary).encode(), str(receiver_config_path).encode()]
    os.kill(pid, signal.SIGTERM)
    wait_for('own fixture stopped', lambda: not Path('/proc/' + str(pid)).exists(), 30)
    public('stopped', {'passed': True, 'pid': pid, 'only_own_fixture': True})
    raise SystemExit(0)

raise RuntimeError('unknown secondary phase')
