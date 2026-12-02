#!/usr/bin/env python3
# TEST_CASES: MAILMOD-T-110
"""Private read-only/native evidence primitives for one real T110 case.

Importing this module performs no IO. All command strings are executed only by
an exact owned guest runner after its product/scope guards. No queue write,
collector claim, direct observer request or SQL mutation is provided.
"""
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


def time_ns(value):
    require(isinstance(value, str), 'timestamp-type')
    m = re.fullmatch(r'(\d{4}-\d\d-\d\d)[T ](\d\d:\d\d:\d\d)(?:\.(\d{1,9}))?(Z|[+-]\d\d:\d\d|[+-]\d\d)', value)
    require(m is not None, 'timestamp-layout')
    zone = m[4]
    offset = 0 if zone == 'Z' else (int(zone[1:3])*60+(int(zone[4:6]) if len(zone)>3 else 0))*60*(1 if zone[0]=='+' else -1)
    stamp = dt.datetime.strptime(m[1]+'T'+m[2], '%Y-%m-%dT%H:%M:%S')
    return (calendar.timegm(stamp.timetuple())-offset)*1_000_000_000+int((m[3] or '').ljust(9,'0'))


def utc(value):
    return dt.datetime.fromtimestamp(time_ns(value)/1_000_000_000, dt.timezone.utc)


def submission_cleanup_program(value):
    # Bind the native log identity to the same read-only postconf snapshot used
    # before the first submission. No prefix match or arbitrary syslog name.
    require(isinstance(value, dict) and isinstance(value.get('master_overrides'), dict),
            'native-submission-cleanup-config-missing')
    expected = {'submission/inet/cleanup_service_name': 'sender-cleanup',
                'submissions/inet/cleanup_service_name': 'sender-cleanup',
                'sender-cleanup/unix/syslog_name': 'postfix/sender-cleanup'}
    require(all(value['master_overrides'].get(key) == item for key, item in expected.items()),
            'native-submission-cleanup-config-differs')
    return 'postfix/sender-cleanup/cleanup'


TIMER_NAMES = ['minimal_backoff_time','maximal_backoff_time','queue_run_delay','maximal_queue_lifetime','bounce_queue_lifetime','smtp_destination_rate_delay','smtp_destination_concurrency_failed_cohort_limit']
READ_TIMERS = r"""
import json,subprocess
names=['minimal_backoff_time','maximal_backoff_time','queue_run_delay','maximal_queue_lifetime','bounce_queue_lifetime','smtp_destination_rate_delay','smtp_destination_concurrency_failed_cohort_limit']
rows=[]
for label,argv in [('values',['postconf','-x',*names]),('service',['postconf','-M','anas_starttls/unix']),('overrides',['postconf','-P'])]:
 r=subprocess.run(argv,capture_output=True,timeout=8)
 rows.append({'label':label,'argv':argv,'exit_code':r.returncode,'stdout':r.stdout.decode(),'stderr':r.stderr.decode()})
print(json.dumps({'reads':rows}))
"""


def checked_timers(value):
    require(isinstance(value,dict) and len(value.get('reads',[]))==3,'timer-input')
    reads={x['label']:x for x in value['reads']}
    require(set(reads)=={'values','service','overrides'} and all(x['exit_code']==0 for x in reads.values()),'native-timer-read-failed')
    raw={}
    for line in reads['values']['stdout'].splitlines():
        m=re.fullmatch(r'([a-z][a-z0-9_]*) = (.+)',line)
        require(m and m[1] not in raw,'native-time-layout');raw[m[1]]=m[2]
    require(set(raw)==set(TIMER_NAMES),'native-time-fields')
    values={}
    for key in TIMER_NAMES[:-1]:
        m=re.fullmatch(r'(0|[1-9][0-9]{0,8})([smhdw]?)',raw[key])
        require(m is not None,'unexpanded-or-unsupported-native-time')
        values[key]=int(m[1])*{'':1,'s':1,'m':60,'h':3600,'d':86400,'w':604800}[m[2]]
    require(re.fullmatch(r'[0-9]+(?:\.[0-9]+)?',raw[TIMER_NAMES[-1]]) is not None,'native-cohort-layout')
    service=reads['service']['stdout'].split()
    require(len(service)>=8 and service[:2]==['anas_starttls','unix'] and service[7]=='smtp','actual-selected-transport-layout')
    overrides={}
    for line in reads['overrides']['stdout'].splitlines():
        m=re.fullmatch(r'((?:[A-Za-z0-9_.-]+/[A-Za-z0-9_.-]+|127\.0\.0\.1:2525/inet)/[A-Za-z0-9_]+)(?: = ?|=)(.*)',line)
        require(m and m[1] not in overrides,'native-master-override-layout');overrides[m[1]]=m[2]
        if m[1].startswith('anas_starttls/unix/') and m[1].split('/')[-1] in TIMER_NAMES:
            require(m[2]==raw[m[1].split('/')[-1]],'selected-transport-has-different-retry-override')
    require(0<values['minimal_backoff_time']<=values['maximal_backoff_time'] and values['queue_run_delay']>0,'native-backoff-invalid')
    require(min(values['maximal_queue_lifetime'],values['bounce_queue_lifetime'])>4800,'native-lifetime-does-not-fit')
    # A cached temporary deferral followed by the owned451 may need two native
    # defer cycles. Each retry is at least minimal_backoff_time apart; there is
    # no additional compulsory full queue_run_delay without actual scan phase.
    require(2*values['minimal_backoff_time']<4800,'known-two-cycle-minimal-backoff-exceeds-observation-window')
    return {'raw_values':raw,'seconds':values,'master_service':reads['service']['stdout'],'master_overrides':overrides,
            'full_observation_timeout_seconds':4800,'schedule_completion_guaranteed':False,
            'known_two_cycle_backoff_lower_bound_seconds':2*values['minimal_backoff_time'],
            'queue_scan_phase_known':False,'one_cycle_formula_is_not_a_two_cycle_upper_bound':True}


SUBMIT_ONCE = r"""
import base64,datetime as dt,json,re,smtplib,ssl,sys
from email.message import EmailMessage
from email.policy import SMTP
j=json.load(sys.stdin);c=j['credential'];m=j['canary']
assert j['transport']['dms_host']=='mailstore.nan.hlong.wang' and j['transport']['ca_file'].startswith('/certs/')
assert re.fullmatch(r'sub_[a-f0-9]{32}@mailboxes\.anas\.invalid',c['smtp_username']) and re.fullmatch(r'smt_[a-f0-9]{64}',c['smtp_token'])
assert re.fullmatch(r'[a-z0-9._+-]+@nan\.hlong\.wang',c['default_address'])
assert re.fullmatch(r't110-(connection|rate|quota|permanent)-[a-f0-9]{24}@controlled\.invalid',m['recipient'])
msg=EmailMessage(policy=SMTP);msg['From']=c['default_address'];msg['To']=m['recipient'];msg['Subject']=m['subject'];msg['Message-ID']=m['message_id'];msg.set_content(m['body'])
raw=msg.as_bytes();out={'started_at':dt.datetime.now(dt.timezone.utc).isoformat(),'initial_client_submissions':1,'actual_message_base64':base64.b64encode(raw).decode(),'data_started':False,'data_response_received':False}
client=None
try:
 context=ssl.create_default_context(cafile=j['transport']['ca_file']);client=smtplib.SMTP(j['transport']['dms_host'],587,timeout=15)
 client.ehlo();client.starttls(context=context);client.ehlo();out['verified_submission_TLS']=True
 code,reply=client.auth('XOAUTH2',lambda challenge=None:('user='+c['smtp_username']+'\x01auth=Bearer '+c['smtp_token']+'\x01\x01') if challenge is None else '',initial_response_ok=True)
 out['auth_code']=code;assert code==235
 code,reply=client.mail(c['default_address']);out['mail_code']=code;assert code==250
 code,reply=client.rcpt(m['recipient']);out['rcpt_code']=code;assert code==250
 out['data_started']=True;code,reply=client.data(raw)
 out.update(data_response_received=True,data_code=code,data_reply=reply.decode('utf-8','strict'))
 assert code==250;out['passed']=True
except BaseException as error:
 out.update(passed=False,error_type=type(error).__name__)
finally:
 out['completed_at']=dt.datetime.now(dt.timezone.utc).isoformat()
 if client is not None:
  try:client.quit()
  except Exception:client.close()
 print(json.dumps(out))
if not out.get('passed'):sys.exit(1)
"""

READ_DSN = r"""
import base64,email,email.policy,imaplib,json,re,ssl,sys,time
j=json.load(sys.stdin);c=j['credential'];m=j['canary'];assert j['transport']['dms_host']=='mailstore.nan.hlong.wang' and j['transport']['ca_file'].startswith('/certs/')
assert re.fullmatch(r'mbx_[a-f0-9]{32}@mailboxes\.anas\.invalid',c['username']) and re.fullmatch(r'acc_[a-f0-9]{64}',c['access_token'])
ctx=ssl.create_default_context(cafile=j['transport']['ca_file']);client=imaplib.IMAP4_SSL(j['transport']['dms_host'],993,ssl_context=ctx,timeout=5)
out={'tls_verified':True,'authenticated':False,'read_only_inbox':False,'matched':False}
try:
 payload=('user='+c['username']+'\x01auth=Bearer '+c['access_token']+'\x01\x01').encode();assert client.authenticate('XOAUTH2',lambda challenge:payload if not challenge else b'')[0]=='OK';out['authenticated']=True
 assert client.select('INBOX',readonly=True)[0]=='OK';out['read_only_inbox']=True;deadline=time.monotonic()+25
 while True:
  kind,rows=client.uid('SEARCH',None,'TEXT',client._quote(m['message_id']));assert kind=='OK' and len(rows)==1
  ids=rows[0].split();assert len(ids)<=1
  if ids:
   kind,parts=client.uid('FETCH',ids[0],'(BODY.PEEK[])');assert kind=='OK'
   raw=[x[1] for x in parts if isinstance(x,tuple)];assert len(raw)==1 and 0<len(raw[0])<262144
   value=raw[0];msg=email.message_from_bytes(value,policy=email.policy.default)
   assert msg.get_content_type()=='multipart/report' and msg.get_param('report-type')=='delivery-status'
   reports=[part for part in msg.walk() if part.get_content_type()=='message/delivery-status'];assert len(reports)==1
   matched=[part for part in reports[0].get_payload() if part.get('Final-Recipient','').split(';',1)[-1].strip()==m['recipient']]
   assert len(matched)==1 and matched[0].get('Action')=='failed' and matched[0].get('Status')=='5.1.1' and '550 5.1.1 owned recipient rejected' in matched[0].get('Diagnostic-Code','')
   original=[part for part in msg.walk() if part.get('Message-ID')==m['message_id']]
   assert len(original)==1 and original[0]['From']==c['default_address'] and original[0]['To']==m['recipient'] and original[0]['Subject']==m['subject']
   out.update(matched=True,actual_DSN_base64=base64.b64encode(value).decode(),raw_bytes=len(value),matched_UID_count=1);break
  assert time.monotonic()<deadline;time.sleep(.5);client.noop()
finally:
 try:client.logout()
 except Exception:pass
 print(json.dumps(out))
"""

LISTENER_ABSENT = r"""
import ipaddress,json,socket,sys
j=json.load(sys.stdin);ip=str(ipaddress.ip_address(j['ip']));assert ipaddress.ip_address(ip).is_private
with socket.socket() as s:s.bind((ip,2587))
print(json.dumps({'exact_controlled_port_unbound':True,'listener_started':False}))
"""

READ_PEER_FILE = r"""
import base64,json,os,re,stat,sys
from pathlib import Path
j=json.load(sys.stdin);root=Path(j['root']);assert re.fullmatch(r'/run/anas-t098-[a-f0-9]{24}',str(root))
name=j['name'];assert name in ['ready.json','events.jsonl'] or re.fullmatch(r'data-(connection|rate|quota|permanent)-[1-9][0-9]{0,3}\.eml',name)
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
"""

OBSERVER_SQL = """BEGIN TRANSACTION ISOLATION LEVEL REPEATABLE READ READ ONLY;
SELECT json_build_object(
 'pg_now',clock_timestamp(),
 'schema',(SELECT json_build_object('count',count(*),'maximum',max(version)) FROM mail.schema_migration),
 'state',(SELECT to_jsonb(s) FROM mail.outbound_observer_state s WHERE singleton),
 'event_count',(SELECT count(*) FROM mail.outbound_observation),
 'events',(SELECT COALESCE(json_agg(to_jsonb(e) ORDER BY source_id,segment_id,byte_offset),'[]'::json) FROM
  (SELECT * FROM mail.outbound_observation ORDER BY source_id,segment_id,byte_offset LIMIT 1001) e));
ROLLBACK;"""


def validate_snapshot(v):
    require(isinstance(v,dict) and v.get('schema')=={'count':32,'maximum':32},'actual-schema32-required')
    require(isinstance(v.get('state'),dict) and v['state'].get('singleton') is True,'observer-state-missing')
    require(type(v.get('event_count')) is int and 0<=v['event_count']<=1000 and isinstance(v.get('events'),list) and len(v['events'])==v['event_count'],'oracle-row-cap-or-missing-data')
    keys=[]
    for row in v['events']:
        keys.append((row['source_id'],row['segment_id'],row['byte_offset']))
        require(row['semantic_version']==1 and row['payload']['offset']==row['byte_offset'],'observer-payload-binding')
        require(abs(time_ns(row['native_at'])-time_ns(row['payload']['native_at']))<1000,'observer-native-time-precision')
    require(len(set(keys))==len(keys),'duplicate-observer-keys')
    return v


HEADER=re.compile(rb'^(\S+) ([^\s]+) ([A-Za-z0-9_/-]+)(?:\[[0-9]+\])?: (.*)$')
RESULT=re.compile(rb'^([A-Za-z0-9]{5,32}): to=<([^>\r\n]*)>, (?:orig_to=<[^>\r\n]*>, )?relay=[^,\r\n]+, delay=[0-9]+(?:\.[0-9]+)?, delays=[0-9]+(?:\.[0-9]+)?/[0-9]+(?:\.[0-9]+)?/[0-9]+(?:\.[0-9]+)?/[0-9]+(?:\.[0-9]+)?, dsn=([245]\.[0-9]{1,3}\.[0-9]{1,3}), status=(sent|deferred|bounced) \((.*)\)$')


def case_events(raw, canaries, submissions, peer_ip, sender, *, cleanup_program='postfix/cleanup'):
    require(cleanup_program in ('postfix/cleanup', 'postfix/sender-cleanup/cleanup'), 'unsupported-native-cleanup-program')
    by_id={v['queue_id']:key for key,v in submissions.items()};events=[];cleanup={};removed={};envelopes={};offset=0
    for line in raw.splitlines(keepends=True):
        position=offset;offset+=len(line)
        if not line.endswith(b'\n'):continue
        h=HEADER.fullmatch(line[:-1])
        if h is None:continue
        stamp,program,message=h[1].decode(),h[3].decode(),h[4]
        q=message.split(b':',1)[0].decode(errors='replace');key=by_id.get(q)
        if key is None:continue
        item=canaries[key]
        if program==cleanup_program and message==q.encode()+b': message-id='+item['message_id'].encode():
            cleanup.setdefault(key,[]).append({'offset':position,'native_at':stamp})
        if program=='postfix/qmgr':
            if message==q.encode()+b': removed':removed.setdefault(key,[]).append({'offset':position,'native_at':stamp})
            m=re.fullmatch(re.escape(q.encode())+rb': from=<([^>]*)>, size=([0-9]+), nrcpt=([0-9]+) \((?:queue active|queue active, [^)]*)\)',message)
            if m:
                require(m[1].decode()==sender and m[3]==b'1','native-qmgr-envelope-differs');envelopes.setdefault(key,[]).append(position)
        if program!='postfix/smtp':continue
        m=RESULT.fullmatch(message)
        if m is None:continue
        require(m[2].decode()==item['recipient'],'native-result-recipient-differs')
        dsn,status,detail=m[3].decode(),m[4].decode(),m[5].decode()
        require('>, relay=' not in detail,'ambiguous-native-recipient-boundary')
        expected={'offset':position,'native_at':stamp,'kind':'','category':'','smtp_code':None,'enhanced_status':dsn,'classification_source':'native-result'}
        if status=='sent':
            require(key!='permanent' and dsn.startswith('2.') and detail=='250 2.0.0 controlled peer persisted','actual-upstream-sent-result-differs')
            expected.update(kind='upstream-accepted',category='upstream-accepted',smtp_code=250)
        elif status=='bounced':
            require(key=='permanent' and dsn=='5.1.1' and re.fullmatch(r'host mailstore\.nan\.hlong\.wang\['+re.escape(peer_ip)+r'\] said: 550 5\.1\.1 owned recipient rejected \(in reply to RCPT TO command\)',detail),'actual-permanent-result-differs')
            expected.update(kind='permanent-failure',category='permanent-rejection',smtp_code=550)
        else:
            require(dsn.startswith('4.'),'actual-temporary-DSN-differs')
            connection='connect to mailstore.nan.hlong.wang['+peer_ip+']:2587: Connection refused'
            reported={name:r'host mailstore\.nan\.hlong\.wang\['+re.escape(peer_ip)+r'\] said: 451 4\.7\.0 '+re.escape(text)+r' \(in reply to (?:end of DATA|DATA) command\)' for name,text in {'rate':'Rate limit exceeded','quota':'Account quota exceeded'}.items()}
            if detail==connection:
                expected.update(kind='temporary-failure',category='connection-failed')
            elif detail.startswith('delivery temporarily suspended: '):
                cached=detail.removeprefix('delivery temporarily suspended: ')
                require(cached==connection or any(re.fullmatch(pattern,cached) for pattern in reported.values()),'actual-cached-failure-layout-differs')
                expected.update(kind='temporary-failure',category='temporary-rejection')
            else:
                require(key in reported and dsn=='4.7.0' and re.fullmatch(reported[key],detail),'actual-reported-failure-differs')
                expected.update(kind='temporary-failure',category='rate-limit-reported' if key=='rate' else 'account-quota-exhausted-reported',smtp_code=451,classification_source='upstream-reported')
        events.append({'key':key,'queue_id':q,'payload':expected})
    return {'events':events,'cleanup':cleanup,'removed':removed,'envelopes':envelopes}


def check_incarnations(trace, submissions, terminal=False):
    for key,item in submissions.items():
        c=trace['cleanup'].get(key,[]);require(len(c)==1,'actual-unique-native-acceptance-missing')
        require(time_ns(item['started_at'])-5_000_000_000<=time_ns(c[0]['native_at'])<=time_ns(item['completed_at'])+5_000_000_000,'acceptance-incarnation-time-differs')
        require(trace['envelopes'].get(key),'actual-native-envelope-witness-missing')
        final=trace['removed'].get(key,[]);require(len(final)<=1,'native-queue-incarnation-reused')
        ev=[x['payload'] for x in trace['events'] if x['key']==key]
        if terminal:
            require(len(final)==1 and ev,'original-native-item-not-terminal')
            accepted=[x for x in ev if x['kind']=='upstream-accepted'];permanent=[x for x in ev if x['kind']=='permanent-failure']
            if key=='permanent':require(len(permanent)==1 and not accepted,'permanent-item-outcome-differs')
            else:
                require(len(accepted)==1 and not permanent,'temporary-item-terminal-acceptance-differs')
                failures=[x for x in ev if x['kind']=='temporary-failure'];require(failures,'natural-retry-initial-failure-missing')
                require(all(x['offset']<accepted[0]['offset'] for x in failures),'native-result-order-differs')
                if key in ['rate','quota']:require(sum(x['classification_source']=='upstream-reported' for x in failures)==1,'reported-refusal-count-differs')
                if key=='connection':require(any(x['category']=='connection-failed' for x in failures),'actual-connection-failure-missing')
            require(c[0]['offset']<min(x['offset'] for x in ev)<final[0]['offset'],'native-queue-incarnation-order-differs')


def mapped_events(snapshot, trace):
    state=snapshot['state'];wanted=[x['payload'] for x in trace['events']]
    actual={(x['source_id'],x['segment_id'],x['byte_offset']):x for x in snapshot['events']}
    for expected in wanted:
        row=actual.get((state['source_id'],state['segment_id'],expected['offset']))
        if row is None:return False
        require(set(row['payload'])==set(expected),'committed-safe-payload-shape-differs')
        for field,value in expected.items():
            if field=='native_at':require(time_ns(row['payload'][field])==time_ns(value),'committed-native-timestamp-differs')
            else:require(row['payload'][field]==value,'committed-native-safe-field-differs')
    return bool(wanted)


def compare_api(api, before, after):
    require(before['state']==after['state'] and before['events']==after['events'],'actual-API-crossed-collector-version-window')
    state=before['state'];o=api['observation'];require(api['schema']=='anas.mail-outbound-results/v1' and api['account_quota']=={'state':'unknown','remaining':None,'reset_at':None},'actual-public-envelope-differs')
    checked=time_ns(o['checked_at']);require(time_ns(before['pg_now'])<=checked<=time_ns(after['pg_now']),'actual-API-check-time-outside-PG-window')
    require(o['scope']=='native-smtp-egress-attempt-events' and o['retry_owner']=='postfix' and o['recipient_inbox_arrival']=='unverified','actual-public-scope-differs')
    for key in ['last_attempt','last_success']:
        require(o[key] is not None and time_ns(o[key])==time_ns(state[key]),'actual-public-time-not-current-PG')
    require(time_ns(o['source_started_at'])==time_ns(state['source_started_key']),'actual-public-source-time-differs')
    require(o['last_error']==state['last_error']=='' and o['has_more']==state['has_more']==False,'actual-public-collector-status-differs')
    coverage=o['coverage'];require(time_ns(coverage['through'])==time_ns(state['caught_up_through']),'actual-public-coverage-through-differs')
    expected_from=max(time_ns(state['source_started_key']),checked-7*86400*1_000_000_000)
    require(time_ns(coverage['from'])==expected_from,'actual-public-window-start-differs')
    require(coverage['gap_reason']==state['gap_reason'] and coverage['retention_limited']==state['retention_limited'],'actual-public-coverage-gap-differs')
    require(coverage['state']==('partial' if state['gap_reason'] or state['retention_limited'] else 'continuous'),'actual-public-coverage-class-differs')
    require(o['freshness']=='fresh' and checked-time_ns(state['caught_up_through'])<=180*1_000_000_000,'actual-public-freshness-differs')
    rows=[x for x in before['events'] if x['source_id']==state['source_id'] and expected_from<=time_ns(x['native_at'])<=time_ns(coverage['through'])]
    counts={'native_result_records':len(rows),'upstream_accepted':0,'temporary_failure':0,'permanent_failure':0,'unknown_outcome':0};errors={}
    for row in rows:
        counts[{'upstream-accepted':'upstream_accepted','temporary-failure':'temporary_failure','permanent-failure':'permanent_failure','unknown-outcome':'unknown_outcome'}[row['kind']]]+=1
        if row['kind']!='upstream-accepted':errors[row['category']]=errors.get(row['category'],0)+1
    require(o['counts']==counts and o['error_counts']==errors,'actual-public-counts-do-not-match-private-PG-records')
    require(counts['upstream_accepted']>=3 and counts['temporary_failure']>=3 and counts['permanent_failure']>=1 and counts['unknown_outcome']==0,'required-actual-pipeline-results-missing')
    return counts
