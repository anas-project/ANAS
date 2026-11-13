#!/usr/bin/env python3
# TEST_CASES: MAILACCESS-T-017 MAILACCESS-T-020 MAILACCESS-T-025 MAILACCESS-T-027 MAILACCESS-T-028 MAILACCESS-T-029 MAILACCESS-T-031 MAILACCESS-T-032 MAILACCESS-T-033
"""Content acceptance against an explicitly isolated, formally installed Core.

Requires an already authorized test root/daemon and the native browser-created
subscription. It never creates directory projections or writes consent rows.
Content uses synthetic messages and one selected scheduler fault.
The explicit directory-loss phase removes and restores only the checked
synthetic user membership; it never seeds projections or consent rows.
"""
from pathlib import Path
import argparse
import ipaddress
import base64
import hashlib
import http.client
import json
import os
import re
import socket
import ssl
import subprocess
import time
import uuid
from datetime import datetime, timezone

script_sha256 = hashlib.sha256(Path(__file__).read_bytes()).hexdigest()
root = Path(os.environ['MAIL_ACCESS_INSTALLED_ROOT']).resolve()
prefix = os.environ['MAIL_ACCESS_INSTALLED_PREFIX']
endpoint = os.environ['MAIL_ACCESS_INSTALLED_DOCKER']
assert root.is_absolute() and re.fullmatch(r'anas-mail-(?:delivery-test|matrix)-[0-9]{8}-[a-f0-9]{6}', root.name)
assert re.fullmatch(r'ma_[a-f0-9]+_root_', prefix)
assert re.fullmatch(r'unix:///run/anas-mail-(?:test|matrix)-[a-f0-9]{6}\.sock', endpoint)
docker = ['docker', '--host', endpoint, '--config', str(root / 'docker-client')]
assert subprocess.check_output(docker + ['info', '--format', '{{.DockerRootDir}}']).decode().strip() == str(root / 'core-docker')
for module in ['samba_dc', 'postgres', 'mail', 'mail_dms', 'bookkeeping', 'mail_webmail']:
    item = json.loads(subprocess.check_output(docker + ['inspect', prefix + module]))[0]
    assert item['State']['Running'] and item['State'].get('Health', {}).get('Status') == 'healthy', module
    assert all(m['Source'].startswith(str(root) + '/') for m in item['Mounts'] if m['Type'] == 'bind'), module
fixture_path = root / 'private/core-native-users.json'
assert fixture_path.stat().st_mode & 0o077 == 0
fixture = json.loads(fixture_path.read_text())
owner = str(uuid.UUID(fixture['users'][0]['Anchor']))
box = str(uuid.UUID(os.environ.get('MAIL_ACCESS_INSTALLED_MAILBOX', fixture['users'][0]['Mailbox'])))
inspect = json.loads(subprocess.check_output(docker + ['inspect', prefix + 'bookkeeping']))[0]
config_path = Path(next(m['Source'] for m in inspect['Mounts'] if m['Destination'] == '/run/anas/bookkeeping')) / 'config.json'
assert config_path.is_relative_to(root) and config_path.stat().st_mode & 0o077 == 0
config = json.loads(config_path.read_text())
app = str(uuid.UUID(config['mail_access']['application_id']))
ca = next(m['Source'] for m in inspect['Mounts'] if m['Destination'] == config['ca_file'])
assert Path(ca).is_relative_to(root)
context = ssl.create_default_context(cafile=ca)
network = json.loads((root / 'core-daemon-env.json').read_text())
source_address = ipaddress.ip_interface(network['ANAS_TEST_NS_ADDR'])
assert source_address.version == 4 and source_address.ip.is_private
assert source_address.network == ipaddress.ip_network(network['ANAS_TEST_NS_SUBNET'])
connect_ip = str(source_address.ip)
parser = argparse.ArgumentParser(description=__doc__)
phases = ['content', 'after-revoke', 'directory-loss', 'directory-outage', 'mailbox-disabled', 'mailbox-retained', 'mailbox-reassigned', 'history-prepare', 'history-watch', 'html-boundaries', 'cold-prepare', 'cold-mutate', 'cold-verify', 'installation-boundaries', 'signed-receiver-boundaries', 'dms-outage', 'dms-pending-recovery']
parser.add_argument('--phase', choices=phases, default=os.environ.get('MAIL_ACCESS_INSTALLED_PHASE', 'content'))
phase = parser.parse_args().phase
assert phase in phases
base = config['mail_access']['base_url']
from urllib.parse import urlsplit
url = urlsplit(base)
assert url.scheme == 'https' and url.hostname == 'mail.mailaccess.test' and url.port == 29445 and url.path == '/api/mail/v1'
header = 'Basic ' + base64.b64encode((app + ':' + config['mail_access']['application_secret']).encode()).decode()


def sql(database, query):
    assert database in ['mail', 'bookkeeping']
    args = docker + ['exec', '-i', prefix + 'postgres', '/bin/sh', '-c',
                     'PGPASSWORD="$POSTGRES_PASSWORD" exec psql -X -w -v ON_ERROR_STOP=1 -h 127.0.0.1 -U "$POSTGRES_USER" -d "$1" -At', '--', database]
    result = subprocess.run(args, input=query.encode(), capture_output=True)
    if result.returncode:
        (root / 'results/core-content-sql-private.log').write_bytes(result.stderr)
        raise RuntimeError('synthetic content query failed; private diagnostic preserved')
    return [json.loads(line) for line in result.stdout.decode().splitlines() if line.startswith(('{', '['))]


def quote(value):
    return "'" + value.replace("'", "''") + "'"


def rows(database, expression):
    return sql(database, 'SELECT row_to_json(x) FROM (' + expression + ') x;')


condition = ' AND revoked_at IS NULL' if phase != 'after-revoke' else ' AND id=' + quote(json.loads((root / 'results/core-content-baseline.json').read_text())['cases'][0]['subscription_id'])
sub_rows = rows('mail', 'SELECT id,version,configuration,revoked_at,cleanup_state FROM mail.webhook_subscription WHERE application_id=' + quote(app) + ' AND owner_anchor=' + quote(owner) + ' AND mailbox_id=' + quote(box) + condition)
if phase.startswith('history-'):
    assert not sub_rows, 'history setup must precede a new explicit consent'
    subscription, sub = None, None
elif phase == 'installation-boundaries' and not sub_rows:
    subscription, sub = None, None
else:
    assert len(sub_rows) == 1
    subscription = sub_rows[0]
    assert subscription['configuration']['history'] in (['none', 'since', 'all'] if phase in ['html-boundaries', 'installation-boundaries', 'signed-receiver-boundaries', 'dms-outage', 'dms-pending-recovery'] or phase.startswith('cold-') else ['none'])
    if phase == 'content':
        assert subscription['configuration']['address_scope'] == 'mailbox'
    assert subscription['configuration']['delivery_mode'] == 'body'
    sub = str(uuid.UUID(subscription['id']))
mailbox = rows('mail', 'SELECT b.protocol_login,b.storage_ref,a.address FROM mail.mailbox b JOIN mail.address a ON a.mailbox_id=b.id AND a.is_default AND a.state=\'active\' WHERE b.id=' + quote(box))[0]
assert mailbox['address'].endswith('@ad.mailaccess.test')
user = mailbox['protocol_login'] + '@mailboxes.anas.invalid'
assert re.fullmatch(r'mbx_[a-f0-9]{32}@mailboxes\.anas\.invalid', user)
assert re.fullmatch(r'store_[a-f0-9]{32}', mailbox['storage_ref'])


class TestHTTPS(http.client.HTTPSConnection):
    def connect(self):
        self.sock = context.wrap_socket(socket.create_connection((connect_ip, url.port), timeout=20), server_hostname=url.hostname)


def get(path, keep=False, method='GET'):
    connection = TestHTTPS(url.hostname, url.port, context=context, timeout=20)
    connection.request(method, path, headers={'Authorization': header})
    response = connection.getresponse()
    digest, count, pieces = hashlib.sha256(), 0, []
    while True:
        chunk = response.read(65536)
        if not chunk:
            break
        count += len(chunk)
        digest.update(chunk)
        if keep:
            assert count <= 4 << 20
            pieces.append(chunk)
    status = response.status
    connection.close()
    return {'status': status, 'size': count, 'sha256': digest.hexdigest()}, b''.join(pieces)


def wait_for(label, operation, timeout=120):
    end = time.monotonic() + timeout
    while time.monotonic() < end:
        value = operation()
        if value:
            return value
        time.sleep(1)
    raise RuntimeError(label + ' did not complete')


def native(raw):
    result = subprocess.run(docker + ['exec', '-i', prefix + 'mail_dms', '/usr/bin/doveadm', 'save', '-u', user, '-m', 'INBOX'], input=raw, capture_output=True)
    if result.returncode:
        (root / 'results/core-content-native-private.log').write_bytes(result.stderr)
        raise RuntimeError('native synthetic append failed')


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


def event(guid):
    found = rows('mail', 'SELECT e.id,e.message_id,e.sequence,e.attempts,e.acknowledged_at,e.last_error,e.lease_until,x.size_bytes,x.sha256 FROM mail.access_event e JOIN mail.access_message m ON m.id=e.message_id LEFT JOIN mail.access_snapshot x ON x.message_id=m.id AND x.application_id=' + quote(app) + ' WHERE e.subscription_id=' + quote(sub) + ' AND m.backend_guid=' + quote(guid))
    assert len(found) <= 1
    return found[0] if found else None


def saved(message):
    found = rows('bookkeeping', "SELECT i.status,i.payload->>'mode' AS mode,i.owner_anchor,i.application_id,i.subscription_id,i.sequence,s.size_bytes,s.sha256 FROM bk_mail_inbox i JOIN bk_mail_source s ON s.ledger_id=i.ledger_id AND s.provider_id=i.provider_id AND s.message_id=i.message_id WHERE i.message_id=" + quote(message) + ' AND i.owner_anchor=' + quote(owner))
    assert len(found) <= 1
    return found[0] if found and found[0]['status'] == 'saved' else None


report = {'passed': False, 'script_sha256': script_sha256, 'scope': 'formally installed Core, native AD-created mailbox, DMS and actual Mail/bookkeeping services', 'cases': []}
report_path = root / 'results/core-content-baseline.json'
nonce = uuid.uuid4().hex
stopped = set()
delayed = set()


def stop(module):
    subprocess.run(docker + ['stop', prefix + module], check=True, stdout=subprocess.DEVNULL)
    stopped.add(module)


def start(module):
    subprocess.run(docker + ['start', prefix + module], check=True, stdout=subprocess.DEVNULL)
    stopped.discard(module)


def native_command(*args):
    result = subprocess.run(docker + ['exec', prefix + 'mail_dms', '/usr/bin/doveadm', *args], capture_output=True)
    if result.returncode:
        (root / 'results/core-content-command-private.log').write_bytes(result.stderr)
        raise RuntimeError('native synthetic content operation failed')


def expire(message):
    sql('mail', "UPDATE mail.access_snapshot SET expires_at=clock_timestamp()-interval '1 second' WHERE application_id=" + quote(app) + ' AND message_id=' + quote(message) + ';')
    wait_for('snapshot expiration cleanup', lambda: rows('mail', 'SELECT content_oid IS NULL AS gone FROM mail.access_snapshot WHERE application_id=' + quote(app) + ' AND message_id=' + quote(message))[0]['gone'])


def history_inventory():
    result = subprocess.run(docker + ['exec', prefix + 'mail_dms', '/usr/bin/doveadm', '-f', 'json', 'fetch', '-u', user, 'guid date.received.unixtime', 'all'], capture_output=True, check=True)
    found = json.loads(result.stdout)
    assert len({item['guid'] for item in found}) == len(found)
    return {item['guid']: int(item['date.received.unixtime']) for item in found}


def history_saved_ids():
    return {item['message_id'] for item in rows('bookkeeping', 'SELECT DISTINCT s.message_id FROM bk_mail_source s JOIN bk_mail_inbox i ON i.ledger_id=s.ledger_id AND i.provider_id=s.provider_id AND i.message_id=s.message_id WHERE i.owner_anchor=' + quote(owner))}


if phase.startswith('history-'):
    history = os.environ['MAIL_ACCESS_INSTALLED_HISTORY']
    assert history in ['since', 'all'] and box != fixture['users'][0]['Mailbox'] and mailbox['address'] == 'ma_access_extra@ad.mailaccess.test'
    prepared_path = root / 'results' / ('core-history-' + history + '-prepared.json')
    if phase == 'history-prepare':
        assert not prepared_path.exists(), 'do not overwrite a prepared history baseline'
        before = history_inventory()
        cutoff = int(time.time()) // 60 * 60
        assert any(stamp < cutoff for stamp in before.values()), 'an actual earlier native message is required'
        baseline = json.loads((root / 'results/core-content-additional.json').read_text())
        old = next(item for item in baseline['cases'] if item['name'] == 'large-original')
        assert old['guid'] in before and before[old['guid']] < cutoff
        prepared = {'history': history, 'mailbox_id': box, 'cutoff': datetime.fromtimestamp(cutoff, timezone.utc).isoformat().replace('+00:00', 'Z'), 'cutoff_unix': cutoff, 'before_inventory': before, 'saved_ids_before': sorted(history_saved_ids()), 'old_message': old, 'bulk_subject_prefix': 'ma-history-' + nonce + '-'}
        count = 205 if history == 'since' else 1
        program = """import sys,json,subprocess
x=json.load(sys.stdin)
for i in range(x['count']):
 subject=x['prefix']+str(i).zfill(3)
 raw=('From: fixture@ad.mailaccess.test\\nTo: '+x['address']+'\\nSubject: '+subject+'\\nMessage-ID: <'+subject+'@mailaccess.test>\\n\\nactual historical message '+str(i)+'\\n').encode()
 p=subprocess.run(['/usr/bin/doveadm','save','-u',x['user'],'-m','INBOX'],input=raw,capture_output=True)
 if p.returncode:raise RuntimeError('native history append failed')
print(json.dumps({'saved':x['count']}))
"""
        result = subprocess.run(docker + ['exec', '-i', prefix + 'mail_dms', 'python3', '-c', program], input=json.dumps({'count': count, 'prefix': prepared['bulk_subject_prefix'], 'address': mailbox['address'], 'user': user}).encode(), capture_output=True, check=True)
        assert json.loads(result.stdout)['saved'] == count
        prepared['prepared_inventory'] = history_inventory()
        assert len(prepared['prepared_inventory']) == len(before) + count
        prepared['script_sha256'] = script_sha256
        prepared_path.write_text(json.dumps(prepared, indent=2))
        export = root / 'browser-input' / ('core-history-' + history + '-prepared.json')
        export.write_text(json.dumps({'history': history, 'mailbox_id': box, 'cutoff': prepared['cutoff']}));export.chmod(0o600);os.chown(export,1000,1000)
        print('PASS native history preparation; real earlier message and ' + str(count) + ' appended messages, no active subscription', flush=True)
        raise SystemExit(0)
    prepared = json.loads(prepared_path.read_text())
    lock = None
    if history == 'since':
        # Hold event insertion until the real browser callback has completed.
        # This is a scheduler fault in the isolated database, never an inserted
        # consent/projection. It also makes an empty-but-scanning page observable.
        lock = subprocess.Popen(docker + ['exec', '-i', prefix + 'postgres', '/bin/sh', '-c', 'PGPASSWORD="$POSTGRES_PASSWORD" exec psql -X -qAt -w -v ON_ERROR_STOP=1 -h 127.0.0.1 -U "$POSTGRES_USER" -d mail'], stdin=subprocess.PIPE, stdout=subprocess.PIPE, stderr=subprocess.PIPE)
        lock.stdin.write(b"BEGIN; LOCK TABLE mail.access_event IN SHARE MODE; SELECT 'history-event-lock-acquired';\n");lock.stdin.flush()
        assert lock.stdout.readline().strip() == b'history-event-lock-acquired'
    print('READY waiting for new explicit ' + history + ' consent', flush=True)
    def active_history():
        found = rows('mail', 'SELECT id,version,configuration,scan_status FROM mail.webhook_subscription WHERE application_id=' + quote(app) + ' AND owner_anchor=' + quote(owner) + ' AND mailbox_id=' + quote(box) + ' AND revoked_at IS NULL')
        assert len(found) <= 1
        return found[0] if found else None
    try:
        subscription = wait_for('actual history consent', active_history, 300)
        if lock:
            marker = root / 'browser-input/history-since-browser-finished.json'
            def browser_finished():
                if not marker.exists():return False
                value = json.loads(marker.read_text())
                assert value['passed'] and value['phase'] == 'configure-again' and value['history'] == history
                assert value['subscription_id'] == subscription['id'] and value['mailbox_id'] == box
                return value
            # The first page below is observed while insertions remain blocked;
            # permit the browser to finish its real callback before any kill.
            wait_for('completed real history configuration callback', browser_finished, 300)
            sub = str(uuid.UUID(subscription['id']))
            meta, empty_raw = get(url.path + '/subscriptions/' + sub + '/messages?limit=1', True)
            empty = json.loads(empty_raw)
            assert meta['status'] == 200 and empty['items'] == [] and empty['backfill_status'] == 'scanning'
            (root / 'results/core-history-since-empty-scanning.json').write_text(json.dumps({'subscription_id': sub, 'items': [], 'backfill_status': empty['backfill_status'], 'window_complete': empty['complete']}, indent=2))
    finally:
        if lock:
            try:
                lock.stdin.write(b'COMMIT;\n');lock.stdin.flush();lock.stdin.close()
                lock.wait(timeout=15)
            finally:
                if lock.poll() is None:lock.kill();lock.wait()
    sub = str(uuid.UUID(subscription['id']))
    assert subscription['configuration']['history'] == history
    if history == 'since':
        assert int(datetime.fromisoformat(subscription['configuration']['history_since'].replace('Z', '+00:00')).timestamp()) == prepared['cutoff_unix']
    assert subscription['configuration']['address_scope'] == 'mailbox'
    path = url.path + '/subscriptions/' + sub + '/messages'
    meta, raw_page = get(path + '?limit=1', True)
    assert meta['status'] == 200
    initial = json.loads(raw_page)
    outcome = {'passed': False, 'history': history, 'subscription_id': sub, 'script_sha256': script_sha256, 'initial_items': len(initial['items']), 'initial_backfill_status': initial['backfill_status'], 'initial_window_complete': initial['complete']}
    outcome_path = root / 'results' / ('core-history-' + history + '-verified.json')
    outcome_path.write_text(json.dumps(outcome, indent=2))
    if history == 'since':
        def incomplete_history_page():
            row = rows('mail', 'SELECT scan_status,(SELECT count(*) FROM mail.access_event e WHERE e.subscription_id=s.id) AS events FROM mail.webhook_subscription s WHERE s.id=' + quote(sub))[0]
            return row if row['scan_status'] == 'scanning' and row['events'] >= 2 else None
        wait_for('incomplete committed historical page', incomplete_history_page)
        _, raw_page = get(path + '?limit=1', True)
        first = json.loads(raw_page)
        assert first['backfill_status'] == 'scanning' and first['next_cursor']
        outcome['scanning_page'] = {'through_sequence': first['through_sequence'], 'backfill_status': first['backfill_status'], 'complete': first['complete']}
        committed_before = rows('mail', 'SELECT e.id,e.message_id,e.sequence,m.backend_guid FROM mail.access_event e JOIN mail.access_message m ON m.id=e.message_id WHERE e.subscription_id=' + quote(sub))
        outcome_path.write_text(json.dumps(outcome, indent=2))
        subprocess.run(docker + ['kill', '--signal', 'KILL', prefix + 'mail'], check=True, stdout=subprocess.DEVNULL)
        # Fence any restart-policy race before the SMTP control, and always
        # restore this one owned service even if the synthetic delivery fails.
        try:
            stop('mail')
            live_subject = 'ma-history-live-' + nonce
            smtp(('From: fixture@ad.mailaccess.test\nTo: ' + mailbox['address'] + '\nSubject: ' + live_subject + '\nMessage-ID: <' + live_subject + '@mailaccess.test>\n\nreal message during historical restart\n').encode())
            live = wait_for('native live history delivery', lambda: observe(live_subject))
        finally:
            start('mail')
        wait_for('Mail restart health', lambda: json.loads(subprocess.check_output(docker + ['inspect', prefix + 'mail']))[0]['State'].get('Health', {}).get('Status') == 'healthy')
        from urllib.parse import quote as urlquote
        meta, _ = get(path + '?limit=200&cursor=' + urlquote(first['next_cursor']))
        assert meta['status'] == 200, 'committed history cursor must survive actual process death'
        outcome['actual_sigkill_and_live_handoff'] = True
        outcome['live_guid'] = live['guid']
    wait_for('history scan completion', lambda: (lambda x: x if x and x['scan_status'] == 'complete' else None)(active_history()), 360)
    inventory = history_inventory()
    expected = {guid for guid, stamp in inventory.items() if history == 'all' or stamp >= prepared['cutoff_unix']}
    if history == 'since':assert len(expected) > 200
    delivered = rows('mail', 'SELECT e.id,e.message_id,e.sequence,m.backend_guid FROM mail.access_event e JOIN mail.access_message m ON m.id=e.message_id WHERE e.subscription_id=' + quote(sub))
    assert {item['backend_guid'] for item in delivered} == expected
    assert len({item['id'] for item in delivered}) == len(delivered) == len({item['message_id'] for item in delivered})
    if history == 'since':
        current = {item['backend_guid']: item for item in delivered}
        assert all(current[item['backend_guid']] == item for item in committed_before)
        outcome['committed_events_survived'] = len(committed_before)
    old = [item for item in delivered if item['backend_guid'] == prepared['old_message']['guid']]
    assert bool(old) == (history == 'all')
    if old:assert old[0]['message_id'] == prepared['old_message']['message_id']
    paged = []
    next_path = path + '?limit=50'
    while next_path:
        meta, data = get(next_path, True);assert meta['status'] == 200
        page = json.loads(data);assert page['backfill_status'] == 'complete'
        assert page['subscription_id'] == sub and page['owner_anchor'] == owner and page['application_id'] == app
        paged.extend(item['event_id'] for item in page['items'])
        from urllib.parse import quote as urlquote
        next_path = path + '?limit=50&cursor=' + urlquote(page['next_cursor']) if page['next_cursor'] else None
    assert set(paged) == {item['id'] for item in delivered} and len(paged) == len(delivered)
    wait_for('history consumer material completion', lambda: rows('bookkeeping', "SELECT count(*) AS saved FROM bk_mail_inbox WHERE subscription_id=" + quote(sub) + ' AND owner_anchor=' + quote(owner) + " AND status='saved'")[0]['saved'] == len(delivered), 360)
    expected_new = {item['message_id'] for item in delivered} - set(prepared['saved_ids_before'])
    assert len(history_saved_ids()) == len(prepared['saved_ids_before']) + len(expected_new)
    probe_subject = prepared['bulk_subject_prefix'] + '000'
    probe = observe(probe_subject);assert probe
    probe_event = next(item for item in delivered if item['backend_guid'] == probe['guid'])
    receipt = saved(probe_event['message_id']);assert receipt['sha256'] == probe['sha256'] and receipt['size_bytes'] == probe['size']
    outcome.update({'passed': True, 'native_source_count': len(inventory), 'event_count': len(delivered), 'old_message_selected': bool(old), 'stable_old_message_id': not old or old[0]['message_id'] == prepared['old_message']['message_id'], 'page_event_ids_exact': True, 'saved_new_materials': len(expected_new), 'business_sources_not_duplicated': True})
    outcome_path.write_text(json.dumps(outcome, indent=2))
    print('PASS actual ' + history + ' history, complete paging and consumer deduplication', flush=True)
    raise SystemExit(0)


if phase in ['directory-outage', 'dms-outage', 'dms-pending-recovery'] or phase.startswith('mailbox-'):
    assert fixture['users'][0]['Name'] == 'ma_alice' and fixture['users'][1]['Name'] == 'ma_bob'
    events = rows('mail', 'SELECT e.id FROM mail.access_event e JOIN mail.access_snapshot x ON x.message_id=e.message_id AND x.application_id=' + quote(app) + ' WHERE e.subscription_id=' + quote(sub) + ' ORDER BY x.size_bytes DESC LIMIT 1')
    seeded_probe = False
    if not events:
        subject = 'ma-lifecycle-' + nonce
        raw = ('From: fixture@ad.mailaccess.test\nTo: ' + mailbox['address'] + '\nSubject: ' + subject + '\nMessage-ID: <' + subject + '@mailaccess.test>\n\nactual lifecycle delivery\n').encode()
        smtp(raw)
        observed = wait_for('native lifecycle delivery', lambda: observe(subject))
        delivered = wait_for('lifecycle event', lambda: event(observed['guid']))
        receipt = wait_for('lifecycle consumer original', lambda: saved(delivered['message_id']))
        assert receipt['sha256'] == observed['sha256'] and receipt['size_bytes'] == observed['size']
        events = [{'id': delivered['id']}]
        seeded_probe = True
    assert len(events) == 1, 'an actually delivered event is required'
    raw_path = url.path + '/subscriptions/' + sub + '/events/' + events[0]['id'] + '/raw'
    assert get(raw_path)[0]['status'] == 200
    before = rows('mail', 'SELECT version,revoked_at FROM mail.webhook_subscription WHERE id=' + quote(sub))[0]
    outcome = {'passed': False, 'phase': phase, 'script_sha256': script_sha256, 'subscription_id': sub, 'mailbox_id': box, 'actual_probe_created': seeded_probe}
    outcome_path = root / 'results' / ('core-native-' + phase + '.json')
    if phase == 'dms-pending-recovery':
        outcome_path.write_text(json.dumps(outcome, indent=2))
        gate_schema = 'ma_dms_' + nonce
        gate_key = int(nonce[:15], 16)
        gate = None
        gate_created = False
        try:
            stop('bookkeeping')
            # Only delay this subscription's actual receipt claims. Inserts and
            # signed receiver ACKs remain real; no receipt or consent is seeded.
            gate_created = True
            sql('bookkeeping', 'CREATE SCHEMA ' + gate_schema + '; CREATE FUNCTION ' + gate_schema + ".hold_claim() RETURNS trigger LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $$ BEGIN IF NEW.subscription_id=" + quote(sub) + ' AND NEW.attempts>OLD.attempts THEN PERFORM pg_catalog.pg_advisory_xact_lock(' + str(gate_key) + '); END IF; RETURN NEW; END $$; CREATE TRIGGER ' + gate_schema + ' BEFORE UPDATE ON bk_mail_inbox FOR EACH ROW EXECUTE FUNCTION ' + gate_schema + '.hold_claim();')
            gate = subprocess.Popen(docker + ['exec', '-i', prefix + 'postgres', '/bin/sh', '-c', 'PGPASSWORD="$POSTGRES_PASSWORD" exec psql -X -qAt -w -v ON_ERROR_STOP=1 -h 127.0.0.1 -U "$POSTGRES_USER" -d bookkeeping'], stdin=subprocess.PIPE, stdout=subprocess.PIPE, stderr=subprocess.PIPE)
            gate.stdin.write(('BEGIN; SET LOCAL statement_timeout=5000; DO $$ BEGIN PERFORM pg_advisory_xact_lock(' + str(gate_key) + " ); END $$; SELECT 'claim-gate-ready';\n").encode());gate.stdin.flush()
            assert gate.stdout.readline().strip() == b'claim-gate-ready'
            subject = 'ma-dms-pending-' + nonce
            smtp(('From: fixture@ad.mailaccess.test\nTo: ' + mailbox['address'] + '\nSubject: ' + subject + '\n\noriginal must recover after durable receipt and DMS outage\n').encode())
            observed = wait_for('native pending-recovery probe', lambda: observe(subject))
            current = wait_for('pending-recovery event', lambda: event(observed['guid']))
            start('bookkeeping')
            def pending_receipt():
                found = rows('bookkeeping', 'SELECT status,saved_at FROM bk_mail_inbox WHERE event_id=' + quote(current['id']))
                return found[0] if found and found[0]['saved_at'] is None else None
            wait_for('actual durable receipt held before original fetch', pending_receipt)
            assert saved(current['message_id']) is None
            stop('mail_dms')
            wait_for('DMS pending-recovery projection withdrawn', lambda: rows('mail', 'SELECT applied_revision FROM mail.mailbox_projection WHERE mailbox_id=' + quote(box))[0]['applied_revision'] is None)
            assert get(url.path + '/subscriptions/' + sub + '/events/' + current['id'] + '/raw')[0]['status'] == 503
            assert rows('mail', 'SELECT version,revoked_at FROM mail.webhook_subscription WHERE id=' + quote(sub))[0] == before
            gate.stdin.write(b'COMMIT;\n');gate.stdin.flush();gate.stdin.close();assert gate.wait(timeout=15) == 0;gate = None
            def retried():
                found = rows('bookkeeping', 'SELECT status,last_error FROM bk_mail_inbox WHERE event_id=' + quote(current['id']))
                return found[0] if found and found[0]['status'] in ['retry', 'blocked'] else None
            pending = wait_for('temporary retrieval failure is retryable', retried)
            assert pending['status'] == 'retry', 'temporary DMS outage permanently blocked the consumer receipt'
            outcome.update({'durable_receipt_precedes_original': True, 'temporary_content_status': 503, 'consumer_status_while_dms_down': pending['status'], 'same_subscription_preserved': True, 'probe_event_id': current['id'], 'probe_message_id': current['message_id']})
        finally:
            if gate is not None:
                try:
                    gate.stdin.write(b'ROLLBACK;\n');gate.stdin.flush();gate.stdin.close();gate.wait(timeout=15)
                finally:
                    if gate.poll() is None:gate.kill();gate.wait()
            if gate_created:
                sql('bookkeeping', 'DROP TRIGGER IF EXISTS ' + gate_schema + ' ON bk_mail_inbox; DROP SCHEMA IF EXISTS ' + gate_schema + ' CASCADE;')
            for module in ['mail_dms', 'bookkeeping']:
                if module in stopped:start(module)
            outcome_path.write_text(json.dumps(outcome, indent=2))
        wait_for('DMS health after pending receipt outage', lambda: json.loads(subprocess.check_output(docker + ['inspect', prefix + 'mail_dms']))[0]['State'].get('Health', {}).get('Status') == 'healthy')
        receipt = wait_for('automatic original recovery from retry', lambda: saved(current['message_id']), timeout=180)
        assert receipt['sha256'] == observed['sha256'] and receipt['size_bytes'] == observed['size']
        assert rows('mail', 'SELECT version,revoked_at FROM mail.webhook_subscription WHERE id=' + quote(sub))[0] == before
        outcome['automatic_complete_original_recovered'] = True
    elif phase == 'dms-outage':
        outcome_path.write_text(json.dumps(outcome, indent=2))
        try:
            stop('mail_dms')
            wait_for('downstream projection readiness withdrawal', lambda: rows('mail', 'SELECT applied_revision FROM mail.mailbox_projection WHERE mailbox_id=' + quote(box))[0]['applied_revision'] is None)
            assert get(raw_path)[0]['status'] in [403, 503]
            assert rows('mail', 'SELECT version,revoked_at FROM mail.webhook_subscription WHERE id=' + quote(sub))[0] == before
            outcome['dms_outage_denied_without_revoking'] = True
        finally:
            start('mail_dms')
            outcome_path.write_text(json.dumps(outcome, indent=2))
        wait_for('restored native DMS health', lambda: json.loads(subprocess.check_output(docker + ['inspect', prefix + 'mail_dms']))[0]['State'].get('Health', {}).get('Status') == 'healthy')
        wait_for('same-subscription raw after DMS recovery', lambda: get(raw_path)[0]['status'] == 200)
        assert rows('mail', 'SELECT version,revoked_at FROM mail.webhook_subscription WHERE id=' + quote(sub))[0] == before
        outcome['same_subscription_restored'] = True
    elif phase == 'directory-outage':
        try:
            stop('samba_dc')
            assert get(raw_path)[0]['status'] == 503, 'directory outage must deny rather than serve cached authorization'
            time.sleep(15)
            assert rows('mail', 'SELECT revoked_at FROM mail.webhook_subscription WHERE id=' + quote(sub))[0]['revoked_at'] is None
            outcome['outage_denied_without_revoking'] = True
        finally:
            start('samba_dc')
        wait_for('restored native directory health', lambda: json.loads(subprocess.check_output(docker + ['inspect', prefix + 'samba_dc']))[0]['State'].get('Health', {}).get('Status') == 'healthy')
        assert get(raw_path)[0]['status'] == 200
        assert rows('mail', 'SELECT version,revoked_at FROM mail.webhook_subscription WHERE id=' + quote(sub))[0] == before
        outcome['same_subscription_restored'] = True
    else:
        assert box != fixture['users'][0]['Mailbox'], 'state mutations are restricted to the synthetic additional mailbox'
        program = """import sys,json,uuid,ldb
from samba.samdb import SamDB
from samba.auth import system_session
from samba.param import LoadParm
x=json.load(sys.stdin);lp=LoadParm();lp.load('/etc/samba/smb.conf')
db=SamDB(url='/var/lib/samba/private/sam.ldb',session_info=system_session(),lp=lp)
assert str(db.domain_dn()).lower()=='dc=ad,dc=mailaccess,dc=test'
boxes=db.search(base='OU=Mail,'+str(db.domain_dn()),expression='(&(objectClass=anasMailbox)(anasMailboxID='+x['box']+'))',attrs=['anasMailboxKind','anasMailOwnerAnchor','anasMailState','anasMailDefaultAddress'])
assert len(boxes)==1 and str(boxes[0]['anasMailboxKind'][0])=='additional'
assert str(boxes[0]['anasMailOwnerAnchor'][0]) in [x['owner'],x['other']]
claims=db.search(base='OU=Mail,'+str(db.domain_dn()),expression='(&(objectClass=anasMailAddressClaim)(anasMailboxID='+x['box']+'))',attrs=['anasMailOwnerAnchor'])
assert claims
def replace(entry,attrs):
 m=ldb.Message();m.dn=entry.dn
 for key,value in attrs.items():m[key]=ldb.MessageElement(value,ldb.FLAG_MOD_REPLACE,key)
 db.modify(m)
db.transaction_start()
try:
 owner=x['other'] if x['mode']=='reassigned' else x['owner']
 state=x['mode'] if x['mode'] in ['disabled','retained'] else 'active'
 replace(boxes[0],{'anasMailOwnerAnchor':owner,'anasMailState':state,'anasMailConfigVersion':str(uuid.uuid4())})
 if x['mode'] in ['reassigned','restore']:
  for claim in claims:replace(claim,{'anasMailOwnerAnchor':owner,'anasMailConfigVersion':str(uuid.uuid4())})
  address=str(boxes[0]['anasMailDefaultAddress'][0]);assert address=='ma_access_extra@ad.mailaccess.test'
  for anchor in [x['owner'],x['other']]:
   people=db.search(base='OU=People,'+str(db.domain_dn()),expression='(anasIdentityAnchor='+anchor+')',attrs=['proxyAddresses'])
   assert len(people)==1
   proxies=[str(v) for v in people[0].get('proxyAddresses',[]) if str(v).lower()!='smtp:'+address]
   if anchor==owner:proxies.append('smtp:'+address)
   replace(people[0],{'proxyAddresses':proxies})
 db.transaction_commit()
except BaseException:
 db.transaction_cancel();raise
"""

        def native_state(mode):
            payload = {'box': box, 'owner': owner, 'other': str(uuid.UUID(fixture['users'][1]['Anchor'])), 'mode': mode}
            result = subprocess.run(docker + ['exec', '-i', prefix + 'samba_dc', '/usr/bin/python3', '-c', program], input=json.dumps(payload).encode(), capture_output=True)
            if result.returncode:
                (root / 'results' / ('core-native-' + phase + '-private.log')).write_bytes(result.stderr)
                raise RuntimeError('native synthetic mailbox mutation failed')

        try:
            native_state(phase.removeprefix('mailbox-'))
            # Local native SamDB administration need not emit an LDAP audit
            # notification. Allow the configured five-minute full directory
            # reconciliation to observe ownership, then require terminal denial.
            wait_for('native mailbox read denial', lambda: get(raw_path)[0]['status'] == 403, 420)
            wait_for('native mailbox revocation', lambda: rows('mail', 'SELECT revoked_at FROM mail.webhook_subscription WHERE id=' + quote(sub))[0]['revoked_at'] is not None)
            wait_for('native mailbox cleanup', lambda: rows('mail', 'SELECT cleanup_state FROM mail.webhook_subscription WHERE id=' + quote(sub))[0]['cleanup_state'] == 'complete')
            outcome['native_change_revoked_and_cleaned'] = True
        finally:
            native_state('restore')
        time.sleep(5)
        assert get(raw_path)[0]['status'] == 403
        assert rows('mail', 'SELECT revoked_at IS NOT NULL AS revoked FROM mail.webhook_subscription WHERE id=' + quote(sub))[0]['revoked']
        outcome['old_subscription_did_not_revive'] = True
    assert get(url.path + '/application/signing-keys')[0]['status'] == 200
    outcome['passed'] = True
    outcome_path.write_text(json.dumps(outcome, indent=2))
    print('PASS native ' + phase, flush=True)
    raise SystemExit(0)


if phase == 'directory-loss':
    name = fixture['users'][0]['Name']
    assert name == 'ma_alice', 'only the explicitly synthetic fixture user is permitted'
    event_rows = rows('mail', 'SELECT id FROM mail.access_event WHERE subscription_id=' + quote(sub) + ' LIMIT 1')
    if not event_rows:
        subject = 'ma-admission-' + nonce
        raw = ('From: fixture@ad.mailaccess.test\nTo: ' + mailbox['address'] + '\nSubject: ' + subject + '\nMessage-ID: <' + subject + '@mailaccess.test>\n\nactual admission lifecycle delivery\n').encode()
        smtp(raw)
        observed = wait_for('native admission delivery', lambda: observe(subject))
        delivered = wait_for('admission event', lambda: event(observed['guid']))
        receipt = wait_for('admission consumer original', lambda: saved(delivered['message_id']))
        assert receipt['sha256'] == observed['sha256'] and receipt['size_bytes'] == observed['size']
        event_rows = [{'id': delivered['id']}]
    assert len(event_rows) == 1, 'an actually delivered event is required'
    program = """import sys,json
from samba.samdb import SamDB
from samba.auth import system_session
from samba.param import LoadParm
x=json.load(sys.stdin);assert x['name']=='ma_alice'
lp=LoadParm();lp.load('/etc/samba/smb.conf')
db=SamDB(url='/var/lib/samba/private/sam.ldb',session_info=system_session(),lp=lp)
assert str(db.domain_dn()).lower()=='dc=ad,dc=mailaccess,dc=test'
if x['add'] is None:
    group=db.search(base=str(db.domain_dn()),expression='(sAMAccountName=APP_mail)',attrs=['member'])
    user=db.search(base='OU=People,'+str(db.domain_dn()),expression='(sAMAccountName='+x['name']+')',attrs=[])
    assert len(group)==1 and len(user)==1
    assert str(user[0].dn).lower() in [(v.decode() if isinstance(v,bytes) else str(v)).lower() for v in group[0].get('member',[])]
else:
    db.add_remove_group_members('APP_mail',[x['name']],add_members_operation=x['add'])
"""

    def membership(add):
        result = subprocess.run(docker + ['exec', '-i', prefix + 'samba_dc', '/usr/bin/python3', '-c', program], input=json.dumps({'name': name, 'add': add}).encode(), capture_output=True)
        if result.returncode:
            (root / 'results/core-native-directory-loss-private.log').write_bytes(result.stderr)
            raise RuntimeError('native synthetic membership operation failed')

    assert get(url.path + '/application/signing-keys')[0]['status'] == 200
    membership(None)
    # Once the removal has been attempted, always try to restore membership;
    # even a lost Docker response must not leave a successful removal behind.
    try:
        membership(False)
        assert get(url.path + '/subscriptions/' + sub + '/events/' + event_rows[0]['id'] + '/raw')[0]['status'] == 403
        wait_for('native directory loss revocation', lambda: rows('mail', 'SELECT revoked_at FROM mail.webhook_subscription WHERE id=' + quote(sub))[0]['revoked_at'] is not None)
        wait_for('native directory loss cleanup', lambda: rows('mail', 'SELECT cleanup_state FROM mail.webhook_subscription WHERE id=' + quote(sub))[0]['cleanup_state'] == 'complete')
        for target in ['/subscriptions/' + sub + '/messages', '/subscriptions/' + sub + '/events/' + event_rows[0]['id'] + '/raw']:
            assert get(url.path + target)[0]['status'] == 403
        assert get(url.path + '/application/signing-keys')[0]['status'] == 200
    finally:
        membership(True)
    time.sleep(5)
    assert rows('mail', 'SELECT revoked_at IS NOT NULL AS revoked FROM mail.webhook_subscription WHERE id=' + quote(sub))[0]['revoked']
    assert get(url.path + '/subscriptions/' + sub + '/messages')[0]['status'] == 403
    outcome = {'passed': True, 'script_sha256': script_sha256, 'subscription_id': sub, 'native_group_removed_and_restored': True, 'revoked_cleanup_complete': True, 'application_still_active': True, 'old_subscription_did_not_revive': True}
    (root / 'results/core-native-directory-loss.json').write_text(json.dumps(outcome, indent=2))
    print('PASS native directory admission loss, cleanup and no automatic revival', flush=True)
    raise SystemExit(0)


if phase == 'after-revoke':
    baseline = json.loads(report_path.read_text())
    assert baseline['passed'] and subscription['revoked_at'] is not None
    sample = baseline['cases'][0]
    path = url.path + '/subscriptions/' + sub + '/events/' + sample['event_id']
    for target in [path + '/raw', path + '/body', path + '/status', url.path + '/subscriptions/' + sub + '/messages']:
        assert get(target)[0]['status'] == 403, 'revoked subscription still reads'
    assert get(url.path + '/application/signing-keys')[0]['status'] == 200, 'application credential itself must remain active'
    wait_for('durable revocation cleanup', lambda: rows('mail', 'SELECT cleanup_state FROM mail.webhook_subscription WHERE id=' + quote(sub))[0]['cleanup_state'] == 'complete', 35)
    valid_submission = rows('mail', 'SELECT c.smtp_login FROM mail.protocol_credential c JOIN mail.web_session s ON s.id=c.session_id WHERE c.mailbox_id=' + quote(box) + ' AND s.owner_anchor=' + quote(owner) + ' AND c.revoked_at IS NULL AND c.rotated_at IS NULL AND c.expires_at>clock_timestamp() AND s.revoked_at IS NULL ORDER BY c.created_at DESC LIMIT 1')
    assert len(valid_submission) == 1, 'normal Webmail must have a current protocol credential'
    smtp_user = valid_submission[0]['smtp_login'] + '@mailboxes.anas.invalid'
    assert re.fullmatch(r'sub_[a-f0-9]{32}@mailboxes\.anas\.invalid', smtp_user)
    # These are authenticated protocol attempts. TLS/network errors fail the
    # fixture and are never counted as credential rejection.
    program = """import sys,json,ssl,imaplib,smtplib,socket
x=json.load(sys.stdin);context=ssl.create_default_context(cafile=x['ca'])
denied={}
mechanisms=['XOAUTH2','OAUTHBEARER']
def payload(mechanism,port):
 username=x['imap_user'] if port==993 else x['smtp_user']
 if mechanism=='XOAUTH2':return 'user='+username+chr(1)+'auth=Bearer '+x['secret']+chr(1)+chr(1)
 return 'n,a='+username+','+chr(1)+'host='+x['host']+chr(1)+'port='+str(port)+chr(1)+'auth=Bearer '+x['secret']+chr(1)+chr(1)
# Use distinct loopback source addresses inside this dedicated container.
# Repeated negative authentication from one IP can trigger Dovecot's 15-second
# penalty, longer than Postfix's 10-second SASL timeout; that would measure a
# rate-limit timeout instead of whether this credential type is rejected.
class BoundIMAP(imaplib.IMAP4_SSL):
 def _create_socket(self,timeout):
  raw=socket.create_connection((self.host,self.port),timeout,source_address=(self.source,0))
  return self.ssl_context.wrap_socket(raw,server_hostname=self.host)
for index,mechanism in enumerate(mechanisms):
 BoundIMAP.source='127.0.0.'+str(21+index)
 with BoundIMAP(x['host'],993,ssl_context=context,timeout=20) as client:
  try:client.authenticate(mechanism,lambda challenge: payload(mechanism,993).encode() if not challenge else (bytes([1]) if mechanism=='OAUTHBEARER' else b''));raise RuntimeError('application credential accepted by IMAP')
  except imaplib.IMAP4.error as error:assert 'auth' in str(error).lower()
denied['imap_auth_denied']=True
for index,mechanism in enumerate(mechanisms):
 with smtplib.SMTP(x['host'],587,timeout=20,source_address=('127.0.0.'+str(31+index),0)) as client:
  client.ehlo();client.starttls(context=context);client.ehlo()
  try:client.auth(mechanism,lambda challenge=None: payload(mechanism,587) if challenge is None else chr(1));raise RuntimeError('application credential accepted by SMTP')
  except smtplib.SMTPAuthenticationError as error:
   if error.smtp_code not in [534,535]:raise RuntimeError('SMTP '+mechanism+' rejection code '+str(error.smtp_code)) from None
denied['smtp_auth_denied']=True
print(json.dumps(denied))
"""
    result = subprocess.run(docker + ['exec', '-i', prefix + 'mail_dms', 'python3', '-c', program], input=json.dumps({'ca': config['ca_file'], 'host': 'mailstore.mailaccess.test', 'imap_user': user, 'smtp_user': smtp_user, 'secret': config['mail_access']['application_secret']}).encode(), capture_output=True)
    if result.returncode:
        (root / 'results/core-content-protocol-denial-private.log').write_bytes(result.stderr)
        raise RuntimeError('real protocol credential rejection did not pass')
    outcome = json.loads(result.stdout)
    assert outcome == {'imap_auth_denied': True, 'smtp_auth_denied': True}
    outcome.update({'passed': True, 'script_sha256': script_sha256, 'revoked_api_denied': True, 'cleanup_complete': True, 'subscription_id': sub})
    (root / 'results/core-content-after-revoke.json').write_text(json.dumps(outcome, indent=2))
    print('PASS actual protocol rejection and current revocation cleanup', flush=True)
    raise SystemExit(0)






if phase == 'signed-receiver-boundaries':
    outcome = {'passed': False, 'script_sha256': script_sha256, 'checks': []}
    outcome_path = root / 'results/core-signed-receiver-boundaries.json'
    original = json.loads((root / 'results/core-html-boundaries.json').read_text())
    current_event = event(original['guid'])
    assert current_event and current_event['message_id'] == original['message_id']
    original = {**original, 'event_id': current_event['id']}
    path = url.path + '/subscriptions/' + sub + '/events/' + original['event_id']
    info, data = get(path, True); assert info['status'] == 200
    envelope = json.loads(data)
    before = rows('bookkeeping', 'SELECT count(*) AS n FROM bk_mail_source')[0]['n']
    seed = rows('mail', "SELECT encode(signing_seed,'hex') AS seed FROM mail.webhook_application WHERE id=" + quote(app))[0]['seed']
    key_path = root / 'private' / ('signature-boundary-' + nonce + '.der')
    input_path = root / 'private' / ('signature-input-' + nonce)
    assert not key_path.exists() and not input_path.exists()
    target = config['url'] + '/api/mail/webhook'
    target_url = urlsplit(target)
    assert target_url.scheme == 'https' and target_url.hostname in ['books.mailaccess.test', 'bookkeeping.mailaccess.test'] and target_url.port == 29445
    fd = os.open(key_path, os.O_WRONLY | os.O_CREAT | os.O_EXCL, 0o600)
    with os.fdopen(fd, 'wb') as stream:
        stream.write(bytes.fromhex('302e020100300506032b657004220420' + seed))
    class ReceiverHTTPS(TestHTTPS):
        def connect(self):
            self.sock = context.wrap_socket(socket.create_connection((connect_ip, target_url.port), timeout=20), server_hostname=target_url.hostname)
    try:
        result = subprocess.run(['openssl', 'pkey', '-inform', 'DER', '-in', str(key_path), '-pubout', '-outform', 'DER'], capture_output=True, check=True)
        public_der = result.stdout
        assert public_der.startswith(bytes.fromhex('302a300506032b6570032100')) and len(public_der) == 44
        key_id = hashlib.sha256(public_der[-32:]).hexdigest()
        def signed(raw, target_override=target, seconds=None, attempt=None):
            stamp = str(int(time.time()) if seconds is None else seconds)
            attempt = str(uuid.uuid4()) if attempt is None else attempt
            message = ('anas.mail.signature/v1\n' + target_override + '\n' + stamp + '\n' + attempt + '\n' + hashlib.sha256(raw).hexdigest()).encode()
            input_path.write_bytes(message);input_path.chmod(0o600)
            result = subprocess.run(['openssl', 'pkeyutl', '-sign', '-rawin', '-keyform', 'DER', '-inkey', str(key_path), '-in', str(input_path)], capture_output=True, check=True)
            return {'Content-Type': 'application/json', 'X-ANAS-Mail-Key': key_id, 'X-ANAS-Mail-Time': stamp, 'X-ANAS-Mail-Attempt': attempt, 'X-ANAS-Mail-Signature': base64.urlsafe_b64encode(result.stdout).decode().rstrip('=')}
        def post(name, raw, headers, expected):
            connection = ReceiverHTTPS(target_url.hostname, target_url.port, context=context, timeout=20)
            connection.request('POST', target_url.path, body=raw, headers=headers)
            response = connection.getresponse();status = response.status;response.read(65536);connection.close()
            outcome['checks'].append({'name': name, 'status': status, 'passed': status in expected})
            outcome_path.write_text(json.dumps(outcome, indent=2))
            assert status in expected, name + ' status=' + str(status)
        raw = json.dumps(envelope, separators=(',', ':')).encode()
        headers = signed(raw)
        post('valid-current-signature', raw, headers, [202])
        post('same-signed-attempt-replay-is-idempotent', raw, headers, [202])
        post('new-signed-attempt-same-event-is-idempotent', raw, signed(raw), [202])
        marker = datetime.fromtimestamp(int(time.time()) + 3600, timezone.utc).isoformat().replace('+00:00', 'Z')
        marked = json.dumps({**envelope, 'expires_at': marker}, separators=(',', ':')).encode()
        marked_headers = signed(marked)
        connection = ReceiverHTTPS(target_url.hostname, target_url.port, context=context, timeout=20)
        connection.request('POST', target_url.path, body=marked, headers=marked_headers)
        try:
            wait_for('receipt committed before unread ACK is discarded', lambda: rows('bookkeeping', "SELECT payload->>'expires_at' AS marker FROM bk_mail_inbox WHERE event_id=" + quote(original['event_id']))[0]['marker'] == marker, timeout=10)
        finally:
            connection.close()  # Deliberately do not read the receiver's ACK.
        post('retry-after-committed-receipt-and-unread-ACK', marked, marked_headers, [202])
        outcome['receipt_committed_before_ignored_ack'] = True
        post('expired-signature', raw, signed(raw, seconds=int(time.time()) - 360), [401])
        post('future-signature', raw, signed(raw, seconds=int(time.time()) + 120), [401])
        post('signature-for-another-target', raw, signed(raw, target_override=target + '-other'), [401])
        tampered = raw.replace(b'123.45', b'123.46');assert tampered != raw
        post('tampered-content-with-old-signature', tampered, headers, [401])
        post('unknown-signing-key', raw, {**signed(raw), 'X-ANAS-Mail-Key': '0' * 64}, [401])
        post('invalid-attempt-id', raw, signed(raw, attempt='not-an-id'), [401])
        for field in ['provider_id', 'application_id', 'subscription_id', 'owner_anchor', 'mailbox_id', 'message_id', 'event_id']:
            wrong = json.dumps({**envelope, field: str(uuid.uuid4())}, separators=(',', ':')).encode()
            post('signed-wrong-' + field, wrong, signed(wrong), [401, 403])
        for field in ['authorization_version', 'sequence']:
            wrong = json.dumps({**envelope, field: envelope[field] + 1}, separators=(',', ':')).encode()
            post('signed-wrong-' + field, wrong, signed(wrong), [401, 403])
        wrong = json.dumps({**envelope, 'identity_domain': 'ldap-dn:dc=untrusted,dc=test'}, separators=(',', ':')).encode()
        post('signed-wrong-identity-domain', wrong, signed(wrong), [401])
        wrong = json.dumps({**envelope, 'version': 'anas.mail.event/v99'}, separators=(',', ':')).encode()
        post('signed-incompatible-version', wrong, signed(wrong), [400])
        assert rows('bookkeeping', 'SELECT count(*) AS n FROM bk_mail_source')[0]['n'] == before
        assert rows('bookkeeping', 'SELECT count(*) AS n FROM bk_mail_source WHERE message_id=' + quote(original['message_id']))[0]['n'] == 1
        outcome.update({'passed': True, 'provider_id': envelope['provider_id'], 'application_id': app, 'subscription_id': sub, 'event_id': original['event_id'], 'business_material_count_unchanged': True})
        outcome_path.write_text(json.dumps(outcome, indent=2))
    finally:
        key_path.unlink(missing_ok=True);input_path.unlink(missing_ok=True)
    print('PASS real signed receiver, ignored ACK retry, duplicate business idempotency and adversarial identity/target/time cases', flush=True)
    raise SystemExit(0)


if phase == 'installation-boundaries':
    application = rows('mail', 'SELECT id,instance_key,declaration,revoked_at FROM mail.webhook_application WHERE id=' + quote(app))[0]
    baseline = rows('mail', 'SELECT id,version,configuration,revoked_at FROM mail.webhook_subscription ORDER BY id')
    application_count = rows('mail', 'SELECT count(*) AS n FROM mail.webhook_application')[0]['n']
    request_path = root / 'private' / ('installation-boundary-' + nonce + '.env')
    assert not request_path.exists()
    outcome = {'passed': False, 'script_sha256': script_sha256, 'application_id': app, 'checks': []}
    outcome_path = root / 'results/core-installation-boundaries.json'
    base_request = {'application_id': app, 'application_secret': config['mail_access']['application_secret'], 'declaration': application['declaration']}
    def invoke(name, operation, request, allowed=False):
        request_path.write_text('ANAS_MAIL_ACCESS_REQUEST=' + json.dumps(request, separators=(',', ':')) + '\n')
        request_path.chmod(0o600)
        result = subprocess.run(docker + ['exec', '--env-file', str(request_path), prefix + 'mail', '/anas-mail', 'mail-access-provider', operation], capture_output=True, timeout=45)
        assert (result.returncode == 0) == allowed, name + ' unexpected installation result'
        if allowed:
            value = json.loads(result.stdout)
            assert value['application']['id'] == app and not value['created']
            assert 'application_secret' not in value
        outcome['checks'].append({'name': name, 'passed': True, 'exit': result.returncode})
        outcome_path.write_text(json.dumps(outcome, indent=2))
    try:
        invoke('current-instance-inspect', 'inspect', base_request, True)
        for i in range(2):
            invoke('same-instance-ensure-' + str(i + 1), 'ensure', base_request, True)
        for operation in ['ensure', 'inspect', 'revoke']:
            request = {**base_request, 'application_secret': 'mwa_' + '0' * 64}
            invoke('wrong-instance-secret-' + operation, operation, request)
        for operation in ['inspect', 'revoke']:
            other = str(uuid.uuid4())
            request = {**base_request, 'application_id': other, 'declaration': {**base_request['declaration'], 'instance_key': 'anas/' + other}}
            invoke('other-instance-id-' + operation, operation, request)
        for field, value in [('instance_key', 'anas/' + str(uuid.uuid4())), ('identity_domain', 'ldap-dn:dc=untrusted,dc=test'), ('webhook_uri', 'https://books.mailaccess.test:29445/api/mail/other-webhook'), ('configuration_entry_uri', 'https://books.mailaccess.test:29445/other-entry')]:
            request = {**base_request, 'declaration': {**base_request['declaration'], field: value}}
            invoke('cannot-change-' + field, 'ensure', request)
        invoke('cannot-add-self-reported-owner', 'ensure', {**base_request, 'owner_anchor': owner})
        assert rows('mail', 'SELECT id,version,configuration,revoked_at FROM mail.webhook_subscription ORDER BY id') == baseline
        assert rows('mail', 'SELECT count(*) AS n FROM mail.webhook_application')[0]['n'] == application_count
        assert rows('mail', 'SELECT id,instance_key,declaration,revoked_at FROM mail.webhook_application WHERE id=' + quote(app))[0] == application
        assert get(url.path + '/application/signing-keys')[0]['status'] == 200
        outcome.update({'passed': True, 'application_identity_and_declaration_unchanged': True, 'all_subscriptions_and_versions_unchanged': True, 'application_count': application_count})
        outcome_path.write_text(json.dumps(outcome, indent=2))
    finally:
        request_path.unlink(missing_ok=True)
    print('PASS current-instance idempotency and ' + str(len(outcome['checks']) - 3) + ' private installation identity/declaration negative cases', flush=True)
    raise SystemExit(0)


if phase.startswith('cold-'):
    attempt = os.environ.get('MAIL_ACCESS_COLD_ATTEMPT', '')
    assert not attempt or re.fullmatch(r'[a-z0-9-]{1,12}', attempt)
    cold_stem = 'core-cold' + ('-' + attempt if attempt else '')
    baseline_path = root / 'results' / (cold_stem + '-baseline.json')
    mutation_path = root / 'results' / (cold_stem + '-post-snapshot-probe.json')
    sentinel = root / 'core-root-workspace/userdata' / ('ma-cold-' + (attempt + '-' if attempt else '') + 'post-snapshot.txt')
    assert sentinel.parent.is_dir() and not sentinel.is_symlink()
    def cold_state():
        return {
            'providers': rows('mail', 'SELECT id FROM mail.webhook_provider ORDER BY id'),
            'applications': rows('mail', 'SELECT id,revoked_at FROM mail.webhook_application ORDER BY id'),
            'subscriptions': rows('mail', 'SELECT id,application_id,owner_anchor,mailbox_id,version,configuration,revoked_at,cleanup_state FROM mail.webhook_subscription ORDER BY id'),
            'messages': rows('mail', 'SELECT id,mailbox_id,backend_guid FROM mail.access_message ORDER BY id'),
            'events': rows('mail', 'SELECT id,subscription_id,message_id,sequence FROM mail.access_event ORDER BY id'),
            'bindings': rows('mail', 'SELECT application_id,identity_domain,owner_anchor FROM mail.webhook_binding ORDER BY application_id,owner_anchor'),
            'book_sources': rows('bookkeeping', 'SELECT ledger_id,provider_id,message_id,material_id,size_bytes,sha256 FROM bk_mail_source ORDER BY ledger_id,provider_id,message_id'),
            'native': history_inventory(),
        }
    if phase == 'cold-prepare':
        assert not baseline_path.exists() and not mutation_path.exists() and not sentinel.exists()
        wait_for('pre-snapshot historical scan complete', lambda: rows('mail', 'SELECT scan_status FROM mail.webhook_subscription WHERE id=' + quote(sub))[0]['scan_status'] == 'complete', timeout=360)
        wait_for('all pre-snapshot event acknowledgements', lambda: rows('mail', 'SELECT count(*) AS n FROM mail.access_event WHERE subscription_id=' + quote(sub) + ' AND acknowledged_at IS NULL')[0]['n'] == 0)
        wait_for('all pre-snapshot originals saved', lambda: rows('bookkeeping', 'SELECT count(*) AS n FROM bk_mail_inbox WHERE subscription_id=' + quote(sub) + " AND status<>'saved'")[0]['n'] == 0)
        wait_for('pre-snapshot revocation cleanup complete', lambda: rows('mail', "SELECT count(*) AS n FROM mail.webhook_subscription WHERE revoked_at IS NOT NULL AND cleanup_state<>'complete'")[0]['n'] == 0)
        baseline = cold_state()
        assert len(baseline['native']) >= 215 and len(baseline['book_sources']) >= 215
        assert any(s['revoked_at'] is not None for s in baseline['subscriptions'])
        probe = json.loads((root / 'results/core-content-additional.json').read_text())
        large = next(c for c in probe['cases'] if c['name'] == 'large-original')
        current = event(large['guid']); assert current['message_id'] == large['message_id']
        path = url.path + '/subscriptions/' + sub + '/events/' + current['id'] + '/raw'
        assert get(path)[0] == {'status': 200, 'size': large['size'], 'sha256': large['sha256']}
        key_info, keys = get(url.path + '/application/signing-keys', True); assert key_info['status'] == 200
        baseline.update({'script_sha256': script_sha256, 'subscription_id': sub, 'large': {**large, 'active_event_id': current['id']}, 'signing_keys_sha256': hashlib.sha256(keys).hexdigest()})
        baseline_path.write_text(json.dumps(baseline, indent=2))
        print('PASS frozen pre-snapshot state, active consent and revoked tombstones', flush=True)
        raise SystemExit(0)
    baseline = json.loads(baseline_path.read_text())
    assert baseline['subscription_id'] == sub
    if phase == 'cold-mutate':
        assert not mutation_path.exists() and not sentinel.exists()
        subject = 'ma-post-snapshot-' + nonce
        smtp(('From: fixture@ad.mailaccess.test\nTo: ' + mailbox['address'] + '\nSubject: ' + subject + '\n\nactual post-snapshot delivery\n').encode())
        observed = wait_for('post-snapshot native probe', lambda: observe(subject))
        current = wait_for('post-snapshot event', lambda: event(observed['guid']))
        receipt = wait_for('post-snapshot saved material', lambda: saved(current['message_id']))
        assert receipt['sha256'] == observed['sha256'] and observed['guid'] not in baseline['native']
        sentinel.write_text('synthetic userdata written after frozen cold snapshot\n')
        mutation_path.write_text(json.dumps({'script_sha256': script_sha256, 'subject': subject, 'guid': observed['guid'], 'message_id': current['message_id'], 'event_id': current['id'], 'saved_sha256': receipt['sha256'], 'sentinel_written': True}, indent=2))
        print('PASS actual post-snapshot SMTP, saved business material and userdata mutation', flush=True)
        raise SystemExit(0)
    mutation = json.loads(mutation_path.read_text())
    after = cold_state()
    for key in after:
        assert after[key] == baseline[key], 'cold restore changed ' + key
    assert mutation['guid'] not in after['native'] and observe(mutation['subject']) is None
    assert saved(mutation['message_id']) is None and not sentinel.exists()
    large = baseline['large']
    path = url.path + '/subscriptions/' + sub + '/events/' + large['active_event_id'] + '/raw'
    assert get(path)[0] == {'status': 200, 'size': large['size'], 'sha256': large['sha256']}
    info, keys = get(url.path + '/application/signing-keys', True)
    assert info['status'] == 200 and hashlib.sha256(keys).hexdigest() == baseline['signing_keys_sha256']
    for tombstone in baseline['subscriptions']:
        if tombstone['revoked_at'] is not None:
            assert get(url.path + '/subscriptions/' + tombstone['id'] + '/messages')[0]['status'] == 403
    outcome = {'passed': True, 'script_sha256': script_sha256, 'subscription_id': sub, 'state_sections_exact': sorted(after), 'native_count': len(after['native']), 'message_id_count': len(after['messages']), 'event_id_count': len(after['events']), 'book_source_count': len(after['book_sources']), 'post_snapshot_native_and_database_and_business_material_removed': True, 'userdata_restored': True, 'large_raw_hash_preserved': True, 'signing_keys_preserved': True, 'revoked_tombstones_still_denied': True}
    (root / 'results' / (cold_stem + '-verified.json')).write_text(json.dumps(outcome, indent=2))
    print('PASS full cold restore exact identity, content, consent, business copies and tombstones', flush=True)
    raise SystemExit(0)


if phase == 'html-boundaries':
    outcome_path = root / 'results/core-html-boundaries.json'
    outcome = {'passed': False, 'script_sha256': script_sha256, 'subscription_id': sub, 'checks': []}
    outcome_path.write_text(json.dumps(outcome, indent=2))
    subject = 'ma-html-' + nonce
    text = '完整文本：金额 ¥123.45 & 原样保留\n'
    html = '<!doctype html><html><body><p>完整 HTML：金额 <b>¥123.45</b> &amp; 引号&quot;</p>\n</body></html>\n'
    raw = ('From: fixture@ad.mailaccess.test\nTo: ' + mailbox['address'] + '\nSubject: ' + subject + '\nMessage-ID: <' + subject + '@mailaccess.test>\nMIME-Version: 1.0\nContent-Type: multipart/alternative; boundary=ma-html\n\n--ma-html\nContent-Type: text/plain; charset=utf-8\n\n' + text + '\n--ma-html\nContent-Type: text/html; charset=utf-8\n\n' + html + '\n--ma-html--\n').encode()
    # Observe the real receiver transaction before a later pagination refresh
    # can legitimately replace its body payload with notification metadata.
    # This test-only schema never writes identities, consents or deliveries.
    audit_schema = 'ma_html_' + nonce
    sql('bookkeeping', 'CREATE SCHEMA ' + audit_schema + '; CREATE TABLE ' + audit_schema + ".observed(event_id text,body jsonb); CREATE FUNCTION " + audit_schema + ".capture() RETURNS trigger LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $$ BEGIN IF NEW.payload->>'mode'='body' AND NEW.subscription_id=" + quote(sub) + ' THEN INSERT INTO ' + audit_schema + ".observed VALUES(NEW.event_id,NEW.payload->'body'); END IF; RETURN NEW; END $$; CREATE TRIGGER " + audit_schema + ' AFTER INSERT OR UPDATE ON bk_mail_inbox FOR EACH ROW EXECUTE FUNCTION ' + audit_schema + '.capture();')
    try:
        # Native append retains the exact LF/UTF-8 body for independent equality.
        native(raw)
        observed = wait_for('native HTML', lambda: observe(subject))
        current = wait_for('HTML event', lambda: event(observed['guid']))
        path = url.path + '/subscriptions/' + sub + '/events/' + current['id']
        receipt = wait_for('saved HTML original', lambda: saved(current['message_id']))
        wait_for('signed HTML ACK', lambda: event(observed['guid'])['acknowledged_at'])
        assert receipt['sha256'] == observed['sha256'] and receipt['size_bytes'] == observed['size']
        info, data = get(path, True)
        envelope = json.loads(data)
        assert info['status'] == 200 and envelope['mode'] == 'body' and envelope['body'] == {'text': text, 'html': html}
        info, data = get(path + '/body', True)
        assert info['status'] == 200 and json.loads(data) == {'text': text, 'html': html}
        payload = rows('bookkeeping', 'SELECT body FROM ' + audit_schema + '.observed WHERE event_id=' + quote(current['id']))
        assert payload and all(p['body'] == {'text': text, 'html': html} for p in payload)
        assert get(path + '/raw')[0] == {'status': 200, 'size': observed['size'], 'sha256': observed['sha256']}
        assert '\\Seen' not in observe(subject)['flags']
        outcome['checks'].append({'name': 'complete-text-html-signed-saved-unread', 'passed': True})
        def denied(name, target, expected, method='GET', auth=header, extra=None, data=None):
            connection = TestHTTPS(url.hostname, url.port, context=context, timeout=20)
            headers = {} if auth is None else {'Authorization': auth}
            headers.update(extra or {})
            connection.request(method, target, body=data, headers=headers)
            response = connection.getresponse()
            status = response.status
            response.read(65536)
            connection.close()
            outcome['checks'].append({'name': name, 'status': status, 'expected': expected, 'passed': status in expected})
            outcome_path.write_text(json.dumps(outcome, indent=2))
            assert status in expected, name + ' status=' + str(status)
        for method in ['POST', 'PUT', 'PATCH', 'DELETE']:
            denied('read-only-' + method, path + '/raw', [401], method=method)
        for suffix in ['', '/raw', '/body', '/status', '/attachments/1']:
            denied('unknown-event' + suffix, url.path + '/subscriptions/' + sub + '/events/' + str(uuid.uuid4()) + suffix, [403])
        denied('unknown-subscription', url.path + '/subscriptions/' + str(uuid.uuid4()) + '/messages', [403])
        primary = json.loads((root / 'results/core-content-primary.json').read_text())['cases'][0]
        denied('other-mailbox-event-in-active-subscription', url.path + '/subscriptions/' + sub + '/events/' + primary['event_id'] + '/raw', [403])
        denied('revoked-primary-subscription', url.path + '/subscriptions/' + primary['subscription_id'] + '/events/' + primary['event_id'] + '/raw', [403])
        forged = 'Basic ' + base64.b64encode((str(uuid.uuid4()) + ':' + config['mail_access']['application_secret']).encode()).decode()
        denied('another-application-id-with-real-secret', path + '/raw', [401, 403], auth=forged)
        denied('wrong-application-secret', path + '/raw', [401, 403], auth='Basic ' + base64.b64encode((app + ':invalid-secret').encode()).decode())
        denied('missing-application-credential', path + '/raw', [401], auth=None)
        denied('browser-origin-on-content', path + '/raw', [401], extra={'Origin': 'https://mail.mailaccess.test:29445'})
        denied('browser-cookie-on-content', path + '/raw', [401], extra={'Cookie': 'fixture=not-a-session'})
        denied('owner-override-query', path + '/raw?owner_anchor=' + fixture['users'][1]['Anchor'], [404])
        denied('mailbox-override-query', url.path + '/subscriptions/' + sub + '/messages?mailbox_id=' + fixture['users'][1]['Mailbox'], [400])
        denied('page-size-over-max', url.path + '/subscriptions/' + sub + '/messages?limit=201', [400])
        denied('application-cannot-post-user-consent', url.path + '/subscriptions', [401, 403], method='POST', extra={'Content-Type': 'application/json'}, data=json.dumps({'owner_anchor': owner, 'mailbox_id': box, 'application_id': app}))
        denied('runtime-cannot-register-application', url.path + '/applications', [404], method='POST', extra={'Content-Type': 'application/json'}, data='{}')
        outcome.update({'passed': True, 'mailbox_id': box, 'message_id': current['message_id'], 'event_id': current['id'], 'guid': observed['guid'], 'sha256': observed['sha256'], 'size': observed['size']})
        outcome_path.write_text(json.dumps(outcome, indent=2))
        print('PASS complete HTML and ' + str(len(outcome['checks']) - 1) + ' installed API boundaries', flush=True)
        raise SystemExit(0)
    finally:
        sql('bookkeeping', 'DROP TRIGGER IF EXISTS ' + audit_schema + ' ON bk_mail_inbox; DROP SCHEMA ' + audit_schema + ' CASCADE;')



def build(name, body, attachment=None):
    subject = 'ma-content-' + nonce + '-' + name
    head = ('From: fixture@ad.mailaccess.test\nTo: ' + mailbox['address'] + '\nSubject: ' + subject + '\nMessage-ID: <' + subject + '@mailaccess.test>\nMIME-Version: 1.0\n').encode()
    if attachment is None:
        raw = head + b'Content-Type: text/plain; charset=utf-8\n\n' + body
    else:
        raw = head + b'Content-Type: multipart/mixed; boundary=ma-content\n\n--ma-content\nContent-Type: text/plain; charset=utf-8\n\n' + body + b'\n--ma-content\nContent-Type: application/octet-stream\nContent-Disposition: attachment; filename=large.bin\nContent-Transfer-Encoding: binary\n\n' + attachment + b'\n--ma-content--\n'
    return subject, raw


try:
    attachment = b'0123456789abcdef' * ((21 << 20) // 16)
    fixtures = [('smtp-small', b'normal synthetic SMTP body\n', None, 'smtp'), ('large-original', b'full native attachment\n', attachment, 'native'), ('large-body', b'complete body\n' + b'x' * (2 << 20) + b'\n', None, 'native'), ('provider-offline', b'accepted while Mail process is down\n', None, 'provider-offline'), ('receiver-offline', b'pagination restores a missed webhook\n', None, 'receiver-offline')]
    for name, body, part, transport in fixtures:
        subject, raw = build(name, body, part)
        if transport == 'provider-offline':
            stop('mail')
        elif transport == 'receiver-offline':
            stop('bookkeeping')
        (smtp if transport in ['smtp', 'provider-offline'] else native)(raw)
        observed = wait_for('native delivery', lambda: observe(subject))
        assert '\\Seen' not in observed['flags']
        if transport == 'provider-offline':
            assert event(observed['guid']) is None, 'an event existed while Provider was stopped'
            start('mail')
        current = wait_for('Provider event rebuild', lambda: event(observed['guid']))
        path = url.path + '/subscriptions/' + sub + '/events/' + current['id']
        def api_ready():
            try:
                return get(path + '/status')[0]['status'] == 200
            except (OSError, http.client.HTTPException):
                return False
        # Scan workers may commit the recovery event just before the restarted
        # public listener becomes reachable. A transient 503 is not a write ACK.
        wait_for('current event API readiness', api_ready)
        assert get(path + '/raw', method='POST')[0]['status'] == 401, 'ready read endpoint did not explicitly reject a write operation'
        if transport == 'receiver-offline':
            wait_for('failed push', lambda: (lambda e: e if e['attempts'] >= 1 and not e['acknowledged_at'] and e['lease_until'] is None else None)(event(observed['guid'])))
            # Delay only this synthetic push so successful recovery can only be
            # from pagination. Restore the due time after the consumer saves.
            sql('mail', "UPDATE mail.access_event SET next_attempt_at=clock_timestamp()+interval '1 hour' WHERE id=" + quote(current['id']) + ' AND acknowledged_at IS NULL;')
            delayed.add(current['id'])
            start('bookkeeping')
        receipt = wait_for('consumer full original', lambda: saved(current['message_id']))
        if transport == 'receiver-offline':
            assert event(observed['guid'])['acknowledged_at'] is None, 'push was not isolated from paging'
            sql('mail', 'UPDATE mail.access_event SET next_attempt_at=clock_timestamp() WHERE id=' + quote(current['id']) + ';')
            delayed.discard(current['id'])
        current = wait_for('verified signed receipt ACK', lambda: (lambda e: e if e['acknowledged_at'] else None)(event(observed['guid'])))
        assert receipt['sha256'] == observed['sha256'] and receipt['size_bytes'] == observed['size']
        assert receipt['owner_anchor'] == owner and receipt['application_id'] == app and receipt['subscription_id'] == sub and receipt['sequence'] == current['sequence']
        actual, _ = get(path + '/raw')
        assert actual == {'status': 200, 'size': observed['size'], 'sha256': observed['sha256']}
        if part is not None:
            info, data = get(path, True)
            assert info['status'] == 200
            envelope = json.loads(data)
            assert envelope['mode'] == 'body' and len(envelope['attachments']) == 1
            download, _ = get(urlsplit(envelope['attachments'][0]['url']).path)
            assert download == {'status': 200, 'size': len(part), 'sha256': hashlib.sha256(part).hexdigest()}
        if name == 'large-body':
            assert receipt['mode'] == 'notification'
            info, data = get(path + '/body', True)
            assert info['status'] == 200 and json.loads(data)['text'].encode() == body
        assert '\\Seen' not in observe(subject)['flags']
        report['cases'].append({'name': name, 'transport': transport, 'guid': observed['guid'], 'subject': subject, 'event_id': current['id'], 'message_id': current['message_id'], 'sequence': current['sequence'], 'subscription_id': sub, 'provider_id': rows('mail', 'SELECT id FROM mail.webhook_provider')[0]['id'], 'owner_anchor': owner, 'mailbox_id': box, 'size': observed['size'], 'sha256': observed['sha256'], 'mode': receipt['mode'], 'signed_ack': True, 'saved': True, 'unread_preserved': True, 'paging_while_push_delayed': transport == 'receiver-offline'})
        report_path.write_text(json.dumps(report, indent=2))
        print('PASS', name, flush=True)
    large = next(c for c in report['cases'] if c['name'] == 'large-original')
    folder = 'ma-moved-' + nonce
    native_command('mailbox', 'create', '-u', user, folder)
    native_command('move', '-u', user, folder, 'MAILBOX', '*', 'GUID', large['guid'])
    native_command('mailbox', 'update', '-u', user, '--uid-validity', '1900000010', folder)
    assert observe(large['subject'])['guid'] == large['guid']
    expire(large['message_id'])
    current = event(large['guid'])
    assert current['message_id'] == large['message_id'] and current['id'] == large['event_id']
    actual, _ = get(url.path + '/subscriptions/' + sub + '/events/' + large['event_id'] + '/raw')
    assert actual == {'status': 200, 'size': large['size'], 'sha256': large['sha256']}
    report['move_uid_reset_and_expired_snapshot_source_fallback'] = True
    first = report['cases'][0]
    native_command('expunge', '-u', user, 'MAILBOX', '*', 'GUID', first['guid'])
    assert observe(first['subject']) is None
    path = url.path + '/subscriptions/' + sub + '/events/' + first['event_id'] + '/raw'
    actual, _ = get(path)
    assert actual == {'status': 200, 'size': first['size'], 'sha256': first['sha256']}
    expire(first['message_id'])
    actual, data = get(path, True)
    assert actual['status'] == 410 and json.loads(data)['error'] == 'content-expired-source-unavailable'
    report['ack_retains_snapshot_and_expired_missing_source_is_explicit'] = True
    report['passed'] = True
finally:
    for event_id in delayed:
        sql('mail', 'UPDATE mail.access_event SET next_attempt_at=clock_timestamp() WHERE id=' + quote(event_id) + ' AND subscription_id=' + quote(sub) + ';')
    for module in list(stopped):
        start(module)
    report_path.write_text(json.dumps(report, indent=2))
if not report['passed']:
    raise SystemExit(1)
