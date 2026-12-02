#!/usr/bin/env python3
# TEST_CASES: MAILMOD-T-118
"""Independent private oracles for actual native R074 facts. Import has no IO.

SQL is read-only. Native queue reads, genuine SMTP and exact test-directory
operations are fixed command strings invoked only by the guarded guest runner.
Headers and Message-ID locate this test's MIME; neither establishes ownership.
"""
import base64
import calendar
import datetime as dt
import email
import email.policy
import json
import re


class EvidenceError(RuntimeError):
    pass


def require(value, code):
    if not value:
        raise EvidenceError(code)


UUID = re.compile(r'[a-f0-9]{8}-(?:[a-f0-9]{4}-){3}[a-f0-9]{12}')
ADDRESS = re.compile(r't118-[a-z-]+-[a-f0-9]{24}@controlled\.invalid')
PRIVATE_KEYS = {'request_id', 'queue_id', 'smtp_login', 'credential_id', 'session_id',
                'owner_anchor', 'mailbox_id', 'authorization_epoch', 'binding',
                'source_id', 'occurrence_id', 'cursor', 'lease_token', 'payload'}
PUBLIC_PAGE = {'schema', 'records', 'next', 'last_success', 'observation', 'reason', 'has_more'}
PUBLIC_MESSAGE = {'id', 'envelope_from', 'authorized_at', 'native_accepted_at',
                  'native_removed_at', 'bounce_created_at', 'coverage', 'reason', 'recipients'}
PUBLIC_RECIPIENT = {'ordinal', 'address', 'state', 'reason', 'smtp_code',
                    'enhanced_status', 'classification', 'native_at'}


def time_ns(value):
    require(isinstance(value, str), 'timestamp-type')
    m = re.fullmatch(r'(\d{4}-\d\d-\d\d)[T ](\d\d:\d\d:\d\d)(?:\.(\d{1,9}))?(Z|[+-]\d\d:\d\d|[+-]\d\d)', value)
    require(m is not None, 'timestamp-layout')
    zone = m[4]
    offset = 0 if zone == 'Z' else (int(zone[1:3])*60+(int(zone[4:6]) if len(zone)>3 else 0))*60*(1 if zone[0]=='+' else -1)
    instant = dt.datetime.strptime(m[1]+'T'+m[2], '%Y-%m-%dT%H:%M:%S')
    return (calendar.timegm(instant.timetuple())-offset)*10**9+int((m[3] or '').ljust(9, '0'))


def same_time(a, b):
    return a is b if a is None or b is None else abs(time_ns(a)-time_ns(b)) < 1000


SNAPSHOT_SQL = """BEGIN TRANSACTION ISOLATION LEVEL REPEATABLE READ READ ONLY;
SELECT json_build_object(
 'pg_now',clock_timestamp(),'pg_started_at',pg_postmaster_start_time(),
 'schema',(SELECT json_build_object('count',count(*),'maximum',max(version)) FROM mail.schema_migration),
 'state',(SELECT to_jsonb(s) FROM mail.outbound_delivery_state s WHERE singleton),
 'message_count',(SELECT count(*) FROM mail.outbound_delivery_message),
 'recipient_count',(SELECT count(*) FROM mail.outbound_delivery_recipient),
 'event_count',(SELECT count(*) FROM mail.outbound_delivery_event),
 'messages',(SELECT COALESCE(json_agg(to_jsonb(m) ORDER BY authorized_at,id),'[]'::json) FROM
   (SELECT * FROM mail.outbound_delivery_message ORDER BY authorized_at,id LIMIT 101) m),
 'recipients',(SELECT COALESCE(json_agg(to_jsonb(r) ORDER BY message_id,ordinal),'[]'::json) FROM
   (SELECT * FROM mail.outbound_delivery_recipient ORDER BY message_id,ordinal LIMIT 1001) r),
 'events',(SELECT COALESCE(json_agg(to_jsonb(e) ORDER BY source_id,sequence),'[]'::json) FROM
   (SELECT * FROM mail.outbound_delivery_event ORDER BY source_id,sequence LIMIT 4001) e));
ROLLBACK;"""


def snapshot(value):
    require(isinstance(value, dict) and value.get('schema') == {'count': 35, 'maximum': 35}, 'actual-schema35-required')
    require(isinstance(value.get('state'), dict) and value['state'].get('singleton') is True, 'actual-delivery-state-required')
    for name, limit in [('message', 100), ('recipient', 1000), ('event', 4000)]:
        rows = value.get(name+'s'); count = value.get(name+'_count')
        require(type(count) is int and 0 <= count <= limit and isinstance(rows, list) and len(rows) == count, 'private-snapshot-incomplete-or-over-bound')
    require(len({x['id'] for x in value['messages']}) == value['message_count'], 'duplicate-message-id')
    require(len({(x['message_id'], x['ordinal']) for x in value['recipients']}) == value['recipient_count'], 'duplicate-recipient-ordinal')
    require(len({(x['source_id'], x['sequence']) for x in value['events']}) == value['event_count'], 'duplicate-native-sequence')
    time_ns(value['pg_now']); time_ns(value['pg_started_at'])
    return value


def current_collector(value, after=None):
    s = value['state']
    return (s['last_success'] is not None and s['last_error'] == '' and s['has_more'] is False
            and time_ns(s['last_success']) >= time_ns(value['pg_started_at'])
            and 0 <= time_ns(value['pg_now'])-time_ns(s['last_success']) < 180*10**9
            and (after is None or time_ns(s['last_success']) >= time_ns(after)))


def own_rows(value, person, mailbox):
    rows = [m for m in value['messages'] if m['owner_anchor'] == person and m['mailbox_id'] == mailbox]
    return sorted(rows, key=lambda m: (time_ns(m['authorized_at']), m['id']), reverse=True)


def project(value, person, mailbox):
    rows = own_rows(value, person, mailbox)
    require(len(rows) <= 10, 'case-needs-unimplemented-pagination')
    out = []
    for row in rows:
        item = {key: row[key] for key in PUBLIC_MESSAGE-{'envelope_from', 'recipients'}}
        item['envelope_from'] = row['envelope']
        item['recipients'] = [{key: r[key] for key in PUBLIC_RECIPIENT}
                              for r in sorted(value['recipients'], key=lambda r: r['ordinal']) if r['message_id'] == row['id']]
        require(item['recipients'], 'private-recipient-row-missing')
        out.append(item)
    return out


def normalize_times(value):
    if isinstance(value, list):
        return [normalize_times(x) for x in value]
    if isinstance(value, dict):
        return {k: (time_ns(v)//1000 if k.endswith('_at') and v is not None else normalize_times(v)) for k, v in value.items()}
    return value


def public_shape(api):
    require(isinstance(api, dict) and set(api) == PUBLIC_PAGE and api['schema'] == 'anas.mail-outbound-delivery/v1', 'public-page-shape')
    require(isinstance(api['records'], list) and len(api['records']) <= 10, 'public-record-bound')
    for message in api['records']:
        require(set(message) == PUBLIC_MESSAGE and UUID.fullmatch(message['id']), 'public-message-shape')
        require(isinstance(message['recipients'], list) and 1 <= len(message['recipients']) <= 1000, 'public-recipient-bound')
        for recipient in message['recipients']:
            require(set(recipient) == PUBLIC_RECIPIENT and type(recipient['ordinal']) is int, 'public-recipient-shape')
    require(api['next'] == '', 'unexpected-public-pagination')


def compare_api(api, before, after, person, mailbox):
    public_shape(api)
    a, b = project(before, person, mailbox), project(after, person, mailbox)
    # Normal 15-second collector ticks may update last_success during the GET.
    # Actual message facts must be stable across the read, not an old PG version.
    require(normalize_times(a) == normalize_times(b) == normalize_times(api['records']), 'actual-owner-page-does-not-match-stable-private-facts')
    require(current_collector(before) and current_collector(after), 'actual-collector-not-current')
    require(api['observation'] == 'fresh' and api['has_more'] is False, 'public-freshness-or-backlog-differs')
    require(time_ns(before['state']['last_success']) <= time_ns(api['last_success']) <= time_ns(after['state']['last_success']), 'API-observation-time-outside-real-PG-window')
    observed_reasons = {}
    for observed in (before, after):
        state = observed['state']
        observed_at = time_ns(state['last_success'])
        reason = state['last_error'] or (state['gap_reason'] if state['coverage'] == 'gap' else '')
        if observed_at in observed_reasons:
            require(observed_reasons[observed_at] == reason, 'API-reason-ambiguous-at-observed-timestamp')
        observed_reasons[observed_at] = reason
    api_observed_at = time_ns(api['last_success'])
    require(api_observed_at in observed_reasons, 'API-observation-time-not-at-real-PG-endpoint')
    require(api['reason'] == observed_reasons[api_observed_at], 'API-reason-changed-during-window')
    return {'records': len(api['records']), 'recipients': sum(len(x['recipients']) for x in api['records'])}


HEADER = re.compile(rb'^(\S+) ([^\s]+) ([A-Za-z0-9_/-]+)(?:\[[0-9]+\])?: (.*)$')


def native_trace(raw, submissions, *, cleanup_program='postfix/cleanup'):
    require(cleanup_program in ('postfix/cleanup', 'postfix/sender-cleanup/cleanup'), 'unsupported-native-cleanup-program')
    wanted = {x['queue_id']: key for key, x in submissions.items() if x.get('queue_id')}
    require(len(wanted) == sum(bool(x.get('queue_id')) for x in submissions.values()), 'unexpected-native-queue-reuse-in-this-case')
    trace = {key: {'birth': [], 'queued': [], 'removed': [], 'results': [], 'bounce': [], 'cleanup': []} for key in submissions}
    position = 0
    for line in raw.splitlines(keepends=True):
        offset = position; position += len(line)
        if not line.endswith(b'\n'):
            continue
        header = HEADER.fullmatch(line[:-1])
        if header is None:
            continue
        program, message = header[3].decode(), header[4].decode('utf-8', 'strict')
        queue = message.split(':', 1)[0]; key = wanted.get(queue)
        if key is None:
            continue
        sub = submissions[key]; out = trace[key]
        row = {'offset': offset, 'native_at': header[1].decode(), 'program': program}
        time_ns(row['native_at'])
        if program in ['postfix/submission/smtpd', 'postfix/submissions/smtpd'] and 'client=' in message:
            m = re.fullmatch(re.escape(queue)+r': client=[^,]+, sasl_method=(XOAUTH2|OAUTHBEARER), sasl_username=(sub_[a-f0-9]{32})@mailboxes\.anas\.invalid', message)
            require(m is not None and m[2] == sub['identity']['smtp_login'], 'native-SASL-birth-is-not-the-real-authorized-credential')
            out['birth'].append(row)
        elif program.endswith('/smtpd') and 'client=' in message:
            raise EvidenceError('an-unowned-birth-collides-with-this-native-queue')
        elif program == 'postfix/qmgr':
            if message == queue+': removed':
                out['removed'].append(row)
            else:
                m = re.fullmatch(re.escape(queue)+r': from=<([^>]*)>, size=([0-9]+), nrcpt=([0-9]+) \(queue active\)', message)
                if m:
                    require(m[1] == sub['sender'] and 1 <= int(m[3]) <= len(set(sub['recipients'])), 'native-active-envelope-or-count-differs')
                    out['queued'].append(dict(row, recipient_count=int(m[3])))
        elif program == cleanup_program and message.startswith(queue+': message-id='):
            # MIME association is secondary; owner is established above and by PG credential binding.
            require(message == queue+': message-id='+sub['message_id'], 'native-actual-MIME-association-differs')
            out['cleanup'].append(row)
        elif program == 'postfix/bounce' and re.fullmatch(re.escape(queue)+r': sender non-delivery notification: [A-Za-z0-9]{5,64}', message):
            out['bounce'].append(row)
        elif program in ['postfix/smtp', 'postfix/lmtp'] and ', status=' in message:
            m = re.fullmatch(re.escape(queue)+r': to=<([^>]*)>, (?:orig_to=<([^>]*)>, )?relay=([^,]+), delay=[0-9.]+, delays=[0-9./]+, dsn=([245]\.[0-9]{1,3}\.[0-9]{1,3}), status=(sent|deferred|bounced) \((.*)\)', message)
            require(m is not None and '>, relay=' not in m[6], 'native-result-layout-ambiguous')
            require(m[1] in sub['recipients'] and (not m[2] or m[2] == m[1]), 'unexpected-native-recipient-expansion')
            out['results'].append(dict(row, recipient=m[1], original_recipient=m[2] or '', relay=m[3], enhanced_status=m[4], status=m[5], detail=m[6]))
    return trace


def bind_submission(snapshot_value, submission):
    identity = submission['identity']
    rows = [m for m in snapshot_value['messages'] if m['credential_id'] == identity['credential_id']
            and m['recipients'] == submission['recipients'] and m['envelope'] == submission['sender']
            and time_ns(m['authorized_at']) >= time_ns(submission['started_at'])-5*10**9]
    require(len(rows) <= 1, 'one-client-submit-has-ambiguous-authorization-rows')
    if not rows:
        return None
    row = rows[0]
    for key in ['owner_anchor', 'mailbox_id', 'session_id', 'authorization_epoch', 'credential_id', 'smtp_login']:
        require(row[key] == identity[key], 'actual-immutable-authorization-binding-differs')
    require(row['envelope'] == row['visible_from'] == submission['sender'], 'actual-original-sender-differs')
    if submission.get('queue_id'):
        require(row['queue_id'] == submission['queue_id'], 'client-accepted-queue-is-not-recorded-queue')
    binding = row['binding']
    require(row['binding_state'] == 'bound' and row['occurrence_id'] is not None, 'real-native-birth-was-not-uniquely-bound')
    require(binding['schema'] == 'anas.mail-native-delivery-binding/v1'
            and binding['state'] == 'bound' and binding['reason'] == 'native-birth-bound' and binding['request_id'] == row['request_id']
            and binding['occurrence_id'] == row['occurrence_id'] and binding['source_id'] == row['source_id']
            and binding['queue_id'] == row['queue_id'] and binding['smtp_login'] == identity['smtp_login']
            and binding['envelope'] == submission['sender'] and binding['recipients'] == submission['recipients']
            and UUID.fullmatch(row['source_id']) and UUID.fullmatch(row['occurrence_id']), 'real-native-binding-payload-differs')
    return row


def mapped_facts(value, submissions, trace, final=False, restart_old=None):
    checked = {}
    for key, submission in submissions.items():
        row = bind_submission(value, submission)
        if row is None:
            return None
        birth = trace[key]['birth']; active = trace[key]['queued']; removed = trace[key]['removed']
        require(len(birth) <= 1 and len(trace[key]['cleanup']) <= 1 and len(removed) <= 1, 'native-queue-incarnation-not-unique')
        if not birth or not active:
            return None
        require(birth[0]['offset'] < active[0]['offset'] and active[0]['recipient_count'] == len(set(submission['recipients'])), 'first-qmgr-acceptance-not-full-envelope')
        require(same_time(row['binding']['native_born_at'], birth[0]['native_at']), 'binding-native-birth-time-differs')
        events = [e for e in value['events'] if e['source_id'] == row['source_id'] and e['occurrence_id'] == row['occurrence_id']]
        for event in events:
            payload = event['payload']
            require(payload['sequence'] == event['sequence'] and payload['occurrence_id'] == row['occurrence_id']
                    and payload['kind'] == event['kind'] and same_time(payload['native_at'], event['native_at']),
                    'persisted-native-event-payload-identity-differs')
        kinds = {e['kind'] for e in events}
        if not {'native-born', 'queued'}.issubset(kinds):
            return None
        born = [e for e in events if e['kind'] == 'native-born']
        require(len(born) == 1 and same_time(born[0]['native_at'], birth[0]['native_at'])
                and born[0]['payload']['category'] == 'native-birth-observed'
                and born[0]['payload']['classification'] == 'native-lifecycle', 'actual-native-birth-event-differs')
        first_queued = [e for e in events if e['kind'] == 'queued' and same_time(e['native_at'], active[0]['native_at'])]
        require(len(first_queued) == 1 and first_queued[0]['payload']['recipient_count'] == active[0]['recipient_count']
                and first_queued[0]['payload']['category'] == 'native-queue-accepted'
                and first_queued[0]['payload']['classification'] == 'native-lifecycle', 'actual-first-native-qmgr-event-differs')
        require(row['native_accepted_at'] is not None and same_time(row['native_accepted_at'], active[0]['native_at']), 'private-local-acceptance-is-not-native-qmgr')
        recipients = [r for r in value['recipients'] if r['message_id'] == row['id']]
        require([r['address'] for r in sorted(recipients, key=lambda x:x['ordinal'])] == submission['recipients'], 'recorded-envelope-ordinals-differ')
        for recipient in recipients:
            address = recipient['address']
            native = [e for e in trace[key]['results'] if e['recipient'] == address]
            if restart_old is not None and row['source_id'] == restart_old and address in submission.get('restart_pending_recipients', []):
                if recipient['state'] != 'unknown' or recipient['reason'] != 'native-source-changed':
                    return None
                continue
            if not native:
                if final:
                    return None
                continue
            last = native[-1]
            expected = {'sent':'upstream-accepted' if last['program']=='postfix/smtp' else 'local-server-accepted', 'deferred':'retrying', 'bounced':'permanent-failure'}[last['status']]
            if recipient['state'] != expected or not same_time(recipient['native_at'], last['native_at']):
                return None
            matches = [e for e in events if e['payload'].get('recipient') == address and same_time(e['native_at'], last['native_at'])]
            if not matches:
                return None
            require(len(matches) == 1 and last['program'] == 'postfix/smtp', 'recipient-fact-association-differs')
            kind, category, code, enhanced, reply = {
                'sent': ('upstream-accepted', 'upstream-accepted', 250, '2.0.0', '250 2.0.0 controlled peer persisted'),
                'deferred': ('temporary-failure', 'temporary-rejection', 451, '4.7.0', '451 4.7.0 owned native retry observation'),
                'bounced': ('permanent-failure', 'permanent-rejection', 550, '5.1.1', '550 5.1.1 owned recipient rejected'),
            }[last['status']]
            event = matches[0]; payload = event['payload']
            require(reply in last['detail'] and last['enhanced_status'] == enhanced
                    and event['kind'] == kind and payload['category'] == category
                    and payload['original_recipient'] == last['original_recipient']
                    and payload['smtp_code'] == recipient['smtp_code'] == code
                    and payload['enhanced_status'] == recipient['enhanced_status'] == enhanced
                    and payload['classification'] == recipient['classification'] == 'native-result'
                    and recipient['reason'] == category, 'actual-recipient-native-event-or-public-classification-differs')
            if final and expected not in ['upstream-accepted', 'local-server-accepted', 'permanent-failure']:
                # A genuine current 451 is incomplete evidence during the full
                # natural retry window, not permission to pass or retry SMTP.
                return None
        if final and not removed:
            return None
        if final and not (restart_old is not None and row['source_id'] == restart_old):
            if row['native_removed_at'] is None:
                return None
            require(same_time(row['native_removed_at'], removed[0]['native_at']), 'native-removal-time-differs')
        checked[key] = row
    return checked


def unchanged_history(before, after):
    old = {(x['source_id'], x['sequence']): x for x in before['events']}
    new = {(x['source_id'], x['sequence']): x for x in after['events']}
    require(all(new.get(k) == v for k,v in old.items()), 'committed-native-history-rewritten-or-lost')
    require(len(new) == len(after['events']), 'native-event-replayed-twice')
    return True


SUBMIT_ONCE = r'''
import base64,datetime as dt,json,re,smtplib,ssl,sys
from email.message import EmailMessage
from email.policy import SMTP
j=json.load(sys.stdin);c=j['credential'];m=j['message']
assert j['transport']['dms_host']=='mailstore.nan.hlong.wang' and j['transport']['ca_file'].startswith('/certs/')
assert re.fullmatch(r'sub_[a-f0-9]{32}@mailboxes\.anas\.invalid',c['smtp_username']) and re.fullmatch(r'smt_[a-f0-9]{64}',c['smtp_token'])
assert re.fullmatch(r'[a-z0-9._+-]+@nan\.hlong\.wang',c['default_address'])
assert 1<=len(m['recipients'])<=3 and all(re.fullmatch(r't118-[a-z-]+-[a-f0-9]{24}@controlled\.invalid',x) for x in m['recipients'])
assert type(j['leave_DATA_response_unread']) is bool
msg=EmailMessage(policy=SMTP);msg['From']=c['default_address'];msg['To']=', '.join(m['recipients']);msg['Subject']=m['subject'];msg['Message-ID']=m['message_id'];msg.set_content(m['body'])
raw=msg.as_bytes();out={'started_at':dt.datetime.now(dt.timezone.utc).isoformat(),'initial_client_submissions':1,'actual_message_base64':base64.b64encode(raw).decode(),'data_started':False,'data_response_received':False,'deliberate_DATA_response_unread':j['leave_DATA_response_unread'],'commit_reply_loss_injected':False};client=None
try:
 ctx=ssl.create_default_context(cafile=j['transport']['ca_file']);client=smtplib.SMTP(j['transport']['dms_host'],587,timeout=15)
 client.ehlo();client.starttls(context=ctx);client.ehlo();out['verified_submission_TLS']=True
 code,reply=client.auth('XOAUTH2',lambda challenge=None:('user='+c['smtp_username']+'\x01auth=Bearer '+c['smtp_token']+'\x01\x01') if challenge is None else '',initial_response_ok=True)
 out['auth_code']=code;assert code==235
 code,reply=client.mail(c['default_address']);out['mail_code']=code;assert code==250
 out['rcpt_codes']=[]
 for recipient in m['recipients']:
  code,reply=client.rcpt(recipient);out['rcpt_codes'].append(code);assert code==250
 out['data_started']=True
 if j['leave_DATA_response_unread']:
  code,reply=client.docmd('DATA');assert code==354
  wire=smtplib._quote_periods(raw)
  if not wire.endswith(b'\r\n'):wire+=b'\r\n'
  client.send(wire+b'.\r\n');out['DATA_bytes_sent']=True
  # Close without recv/QUIT. This is a known client-side non-observation, not a database-commit fault.
  client.close();client=None;out['client_boundary_completed']=True;out['native_acceptance']= 'unknown'
 else:
  code,reply=client.data(raw);out.update(data_response_received=True,data_code=code,data_reply=reply.decode('utf-8','strict'));assert code==250
 out['passed']=True
except BaseException as error:out.update(passed=False,error_type=type(error).__name__)
finally:
 out['completed_at']=dt.datetime.now(dt.timezone.utc).isoformat()
 if client is not None:
  try:client.quit()
  except Exception:client.close()
 print(json.dumps(out))
if not out.get('passed'):sys.exit(1)
'''


READ_PEER_FILE = r'''
import base64,json,os,re,stat,sys
from pathlib import Path
j=json.load(sys.stdin);root=Path(j['root']);assert re.fullmatch(r'/run/anas-t118-[a-f0-9]{24}',str(root))
name=j['name'];assert name in ['ready.json','events.jsonl'] or re.fullmatch(r'data-[1-9][0-9]{0,4}\.eml',name)
try:root.lstat()
except FileNotFoundError:
 if name!='ready.json':raise
 print(json.dumps({'exists':False}));sys.exit(0)
assert root.is_dir() and not root.is_symlink()
p=root/name
if not p.exists():print(json.dumps({'exists':False}));sys.exit(0)
fd=os.open(p,os.O_RDONLY|os.O_NOFOLLOW|os.O_CLOEXEC|os.O_NONBLOCK)
with os.fdopen(fd,'rb') as f:
 a=os.fstat(f.fileno());assert stat.S_ISREG(a.st_mode) and a.st_nlink==1 and stat.S_IMODE(a.st_mode)==0o600 and a.st_size<=2097152
 raw=f.read(2097153);z=os.fstat(f.fileno());assert len(raw)<=2097152 and (a.st_dev,a.st_ino,a.st_mode)==(z.st_dev,z.st_ino,z.st_mode) and z.st_size>=a.st_size
 if name!='events.jsonl':assert a.st_size==z.st_size==len(raw) and a.st_mtime_ns==z.st_mtime_ns
print(json.dumps({'exists':True,'base64':base64.b64encode(raw).decode(),'read_bytes':len(raw),'mode':stat.S_IMODE(a.st_mode)}))
'''


DIRECTORY_PERSON = r'''
import sys,json,re,os,ldb
from samba.samdb import SamDB
from samba.auth import system_session
from samba.param import LoadParm
j=json.load(sys.stdin);assert j['username']=='nan_mail_user' and re.fullmatch(r'[a-f0-9]{8}-(?:[a-f0-9]{4}-){3}[a-f0-9]{12}',j['anchor'])
lp=LoadParm();lp.load('/etc/samba/smb.conf');db=SamDB(url='/var/lib/samba/private/sam.ldb',session_info=system_session(),lp=lp)
domain=str(db.domain_dn());assert domain.lower()==j['expected_domain_dn'].lower()=='dc=nan,dc=hlong,dc=wang' and os.environ['SAMBA_DC_REALM']=='NAN.HLONG.WANG'
operation=j['operation'];assert operation in ['read','disable','restore']
mutating=operation!='read'
if mutating:db.transaction_start()
try:
 rows=db.search(base='OU=People,'+domain,expression='(&(sAMAccountName=nan_mail_user)(anasIdentityAnchor='+j['anchor']+'))',attrs=['userAccountControl','anasIdentityAnchor','objectGUID','sAMAccountName'])
 assert len(rows)==1 and str(rows[0]['anasIdentityAnchor'][0])==j['anchor'] and str(rows[0]['sAMAccountName'][0])==j['username']
 guid=bytes(rows[0]['objectGUID'][0]).hex();flags=int(str(rows[0]['userAccountControl'][0]))
 if operation=='read':assert flags&2==0
 else:
  assert guid==j['object_guid'] and j['original_flags']&2==0
  expected=j['original_flags'] if operation=='disable' else j['original_flags']|2
  wanted=j['original_flags']|2 if operation=='disable' else j['original_flags']
  assert flags==expected,'directory CAS changed outside this case'
  m=ldb.Message();m.dn=rows[0].dn;m['userAccountControl']=ldb.MessageElement(str(wanted),ldb.FLAG_MOD_REPLACE,'userAccountControl');db.modify(m)
  flags=int(str(db.search(base=rows[0].dn,scope=ldb.SCOPE_BASE,attrs=['userAccountControl'])[0]['userAccountControl'][0]));assert flags==wanted
  db.transaction_commit()
except BaseException:
 if mutating:
  try:db.transaction_cancel()
  except Exception:pass
 raise
print(json.dumps({'operation':operation,'flags':flags,'object_guid':guid,'anchor':j['anchor'],'domain_dn':domain,'exact_person_verified':True}))
'''


READ_PERMANENT_DSN = r'''
import base64,email,email.policy,imaplib,json,re,ssl,sys,time
j=json.load(sys.stdin);c=j['credential'];m=j['message'];recipient=j['permanent_recipient']
assert j['transport']['dms_host']=='mailstore.nan.hlong.wang' and j['transport']['ca_file'].startswith('/certs/')
assert re.fullmatch(r'mbx_[a-f0-9]{32}@mailboxes\.anas\.invalid',c['username']) and re.fullmatch(r'acc_[a-f0-9]{64}',c['access_token'])
assert recipient in m['recipients']
client=imaplib.IMAP4_SSL(j['transport']['dms_host'],993,ssl_context=ssl.create_default_context(cafile=j['transport']['ca_file']),timeout=5)
out={'TLS_verified':True,'IMAP_readonly':False,'matched':False}
try:
 payload=('user='+c['username']+'\x01auth=Bearer '+c['access_token']+'\x01\x01').encode();assert client.authenticate('XOAUTH2',lambda challenge:payload if not challenge else b'')[0]=='OK'
 assert client.select('INBOX',readonly=True)[0]=='OK';out['IMAP_readonly']=True;end=time.monotonic()+25
 while True:
  kind,rows=client.uid('SEARCH',None,'TEXT',client._quote(m['message_id']));assert kind=='OK' and len(rows)==1
  ids=rows[0].split();assert len(ids)<=1
  if ids:
   kind,parts=client.uid('FETCH',ids[0],'(BODY.PEEK[])');assert kind=='OK';raw=[x[1] for x in parts if isinstance(x,tuple)];assert len(raw)==1 and 0<len(raw[0])<262144
   msg=email.message_from_bytes(raw[0],policy=email.policy.default);assert msg.get_content_type()=='multipart/report' and msg.get_param('report-type')=='delivery-status'
   reports=[p for p in msg.walk() if p.get_content_type()=='message/delivery-status'];assert len(reports)==1
   matched=[p for p in reports[0].get_payload() if p.get('Final-Recipient','').split(';',1)[-1].strip()==recipient]
   assert len(matched)==1 and matched[0].get('Action')=='failed' and matched[0].get('Status')=='5.1.1' and '550 5.1.1 owned recipient rejected' in matched[0].get('Diagnostic-Code','')
   originals=[p for p in msg.walk() if p.get('Message-ID')==m['message_id']];assert len(originals)==1
   original=originals[0];assert original['From']==c['default_address'] and original['To']==', '.join(m['recipients']) and original['Subject']==m['subject']
   out.update(matched=True,actual_DSN_base64=base64.b64encode(raw[0]).decode(),uid=ids[0].decode(),final_recipient=recipient);break
  assert time.monotonic()<end;time.sleep(.5);client.noop()
finally:
 try:client.logout()
 except Exception:pass
 print(json.dumps(out))
'''


FORGED_DSN_ONCE = r'''
import base64,datetime as dt,email,email.policy,json,re,smtplib,ssl,sys
from email.message import EmailMessage
from email.policy import SMTP
j=json.load(sys.stdin);c=j['credential'];m=j['original'];marker=j['marker'];assert re.fullmatch(r'[a-f0-9]{24}',marker)
assert j['transport']['dms_host']=='mailstore.nan.hlong.wang' and j['transport']['ca_file'].startswith('/certs/')
recipient=j['permanent_recipient'];assert recipient in m['recipients']
msg=EmailMessage(policy=SMTP);msg['From']='MAILER-DAEMON@nan.hlong.wang';msg['To']=c['default_address'];msg['Subject']='ANAS T118 untrusted delivery report '+marker;msg['Message-ID']='<t118-forged-'+marker+'@controlled.invalid>';msg.set_type('multipart/report');msg.set_param('report-type','delivery-status')
text=EmailMessage(policy=SMTP);text.set_content('This is an intentionally untrusted controlled report. It is not native delivery evidence.\n');msg.attach(text)
report=EmailMessage(policy=SMTP);report.set_type('message/delivery-status')
head=EmailMessage(policy=SMTP);head['Reporting-MTA']='dns; controlled.invalid'
fake=EmailMessage(policy=SMTP);fake['Final-Recipient']='rfc822; '+recipient;fake['Action']='delivered';fake['Status']='2.0.0';fake['Diagnostic-Code']='smtp; 250 forged claim, not native result'
report.set_payload([head,fake]);msg.attach(report)
original=EmailMessage(policy=SMTP);original['From']=c['default_address'];original['To']=', '.join(m['recipients']);original['Message-ID']=m['message_id'];original['Subject']=m['subject'];original.set_content(m['body'])
attached=EmailMessage(policy=SMTP);attached.set_type('message/rfc822');attached.set_payload([original]);msg.attach(attached)
raw=msg.as_bytes();out={'initial_client_submissions':1,'started_at':dt.datetime.now(dt.timezone.utc).isoformat(),'authenticated_submission':False,'native_result_forged':False,'untrusted_DSN_content_intentionally_false':True,'data_started':False,'data_response_received':False,'actual_message_base64':base64.b64encode(raw).decode(),'message_id':str(msg['Message-ID'])};client=None
try:
 client=smtplib.SMTP(j['transport']['dms_host'],25,timeout=15);client.ehlo();client.starttls(context=ssl.create_default_context(cafile=j['transport']['ca_file']));client.ehlo();out['TLS_verified']=True
 assert client.mail('')[0]==250 and client.rcpt(c['default_address'])[0]==250
 out['data_started']=True;code,reply=client.data(raw);out.update(data_response_received=True,data_code=code,data_reply=reply.decode('utf-8','strict'));assert code==250;out['passed']=True
except BaseException as error:out.update(passed=False,error_type=type(error).__name__)
finally:
 out['completed_at']=dt.datetime.now(dt.timezone.utc).isoformat()
 if client is not None:
  try:client.quit()
  except Exception:client.close()
 print(json.dumps(out))
if not out.get('passed'):sys.exit(1)
'''


READ_FORGED_DSN = r'''
import base64,email,email.policy,imaplib,json,ssl,sys,time
j=json.load(sys.stdin);c=j['credential'];assert j['transport']['dms_host']=='mailstore.nan.hlong.wang' and j['transport']['ca_file'].startswith('/certs/')
client=imaplib.IMAP4_SSL(j['transport']['dms_host'],993,ssl_context=ssl.create_default_context(cafile=j['transport']['ca_file']),timeout=5)
out={'matched':False,'readonly':False}
try:
 payload=('user='+c['username']+'\x01auth=Bearer '+c['access_token']+'\x01\x01').encode();assert client.authenticate('XOAUTH2',lambda challenge:payload if not challenge else b'')[0]=='OK'
 assert client.select('INBOX',readonly=True)[0]=='OK';out['readonly']=True;end=time.monotonic()+25
 while True:
  kind,rows=client.uid('SEARCH',None,'HEADER','Message-ID',client._quote(j['message_id']));assert kind=='OK' and len(rows)==1 and len(rows[0].split())<=1
  if rows[0]:
   kind,parts=client.uid('FETCH',rows[0].split()[0],'(BODY.PEEK[])');assert kind=='OK';raw=[x[1] for x in parts if isinstance(x,tuple)];assert len(raw)==1
   msg=email.message_from_bytes(raw[0],policy=email.policy.default);assert msg['Message-ID']==j['message_id'] and msg.get_content_type()=='multipart/report'
   reports=[p for p in msg.walk() if p.get_content_type()=='message/delivery-status'];assert len(reports)==1
   values=[p for p in reports[0].get_payload() if p.get('Final-Recipient','').split(';',1)[-1].strip()==j['permanent_recipient']];assert len(values)==1 and values[0].get('Action')=='delivered' and values[0].get('Status')=='2.0.0'
   out.update(matched=True,raw_base64=base64.b64encode(raw[0]).decode(),uid=rows[0].decode());break
  assert time.monotonic()<end;time.sleep(.5);client.noop()
finally:
 try:client.logout()
 except Exception:pass
 print(json.dumps(out))
'''
