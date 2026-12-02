#!/usr/bin/env python3
# TEST_CASES: MAILMOD-T-096
"""Read-only completion witness for the original T096 local queued message.

The previous whole run remains failed. This component never invokes Core,
changes configuration, submits SMTP DATA, releases a queue item, refreshes a
credential, or restarts a service. The owner supplies a new, normally issued
credential for the same real person and mailbox immediately before observing.
"""
import argparse
import base64
import datetime as dt
from email import policy
from email.parser import BytesParser
import hashlib
import importlib.util
import json
import os
from pathlib import Path
import re
import stat
import time


CORE = 'f8d760a470bd3b4a0e6eaebd07adad1fea317ff0e6088eb1e89853d3f9519474'
MAIL = 'bf11e47fca2b5235a5c14766aaf1357d45663782e3f951062b0dd80511abeaad'
HELPER = 'b00863af49e51a818ceea5df2474528de3fed478143d265adcfd8f3536b8d425'
QUEUE_RUNNER = '394d6bf36c37579275b2ebda99d15ba5b61c73aa33de3a0ab71c6f732ec056b3'
COMPOSE = '76b324fc4454eb1e686f3219bfe796111872954952c200b16207995237a4aa52'


class GateError(RuntimeError):
    pass


def require(value, message):
    if not value:
        raise GateError(message)


def canonical(value):
    p = Path(value)
    require(p.is_absolute() and '..' not in p.parts and p.resolve() == p
            and not any(q.is_symlink() for q in [p, *p.parents]), 'canonical exact owned path required')
    return p


def raw_private(value, limit=2*1024*1024):
    p = canonical(value); s = p.stat()
    require(stat.S_ISREG(s.st_mode) and s.st_uid == 0 and stat.S_IMODE(s.st_mode) == 0o600
            and s.st_nlink == 1 and s.st_size <= limit, 'original private evidence identity differs')
    return p.read_bytes()


def read_private(value):
    return json.loads(raw_private(value))


def put(path, value):
    with path.open('x') as out:
        os.fchmod(out.fileno(), 0o600); json.dump(value, out, indent=2); out.write('\n')


def moment(value):
    return dt.datetime.fromisoformat(value.replace('Z', '+00:00'))


FETCH = r'''
import base64,imaplib,json,re,socket,ssl,sys
from email import policy
from email.parser import BytesParser
j=json.load(sys.stdin); c=j['credential']; transport=j['transport']
assert transport['dms_host']=='mailstore.nan.hlong.wang'
assert transport['ca_file'].startswith('/certs/') and '..' not in transport['ca_file'].split('/')
assert re.fullmatch(r'127\.96\.[0-9]{1,3}\.[0-9]{1,3}',j['source'])
assert re.fullmatch(r'mbx_[a-f0-9]{32}@mailboxes\.anas\.invalid',c['username'])
assert re.fullmatch(r'acc_[a-f0-9]{64}',c['access_token'])
expected=BytesParser(policy=policy.default).parsebytes(base64.b64decode(j['original_message']))
message_id=str(expected['Message-ID'])
assert re.fullmatch(r'<t096-[a-f0-9]{24}@nan\.hlong\.wang>',message_id)
assert not expected.is_multipart() and expected.get_content_type()=='text/plain'
context=ssl.create_default_context(cafile=transport['ca_file'])
class IMAP(imaplib.IMAP4_SSL):
 def _create_socket(self,timeout):
  raw=socket.create_connection(('127.0.0.1',993),timeout,source_address=(j['source'],0))
  return self.ssl_context.wrap_socket(raw,server_hostname=transport['dms_host'])
def flags(client,uid):
 kind,rows=client.uid('FETCH',uid,'(FLAGS)');assert kind=='OK' and len(rows)==1 and isinstance(rows[0],bytes)
 return sorted(imaplib.ParseFlags(rows[0]))
def payload(message):
 value=message.get_payload(decode=True);assert isinstance(value,bytes)
 assert b'\r' not in value.replace(b'\r\n',b'\n')
 return value.replace(b'\r\n',b'\n')
client=IMAP(transport['dms_host'],993,ssl_context=context,timeout=12)
try:
 auth=('user='+c['username']+'\x01auth=Bearer '+c['access_token']+'\x01\x01').encode()
 assert client.authenticate('XOAUTH2',lambda challenge:auth if not challenge else b'')[0]=='OK'
 assert client.select('INBOX',readonly=True)[0]=='OK'
 kind,rows=client.uid('SEARCH',None,'HEADER','Message-ID',message_id);assert kind=='OK' and len(rows)==1
 identifiers=rows[0].split();assert len(identifiers)==1,'expected exactly one original local message'
 uid=identifiers[0]; before=flags(client,uid)
 kind,rows=client.uid('FETCH',uid,'(BODY.PEEK[])');assert kind=='OK'
 bodies=[part[1] for part in rows if isinstance(part,tuple)]
 assert len(bodies)==1 and len(bodies[0])<=2*1024*1024
 actual=BytesParser(policy=policy.default).parsebytes(bodies[0])
 assert not actual.is_multipart() and actual.get_content_type()==expected.get_content_type()
 for field in ['From','To','Subject','Message-ID']:
  assert len(actual.get_all(field,[]))==len(expected.get_all(field,[]))==1
  assert str(actual[field])==str(expected[field])
 assert payload(actual)==payload(expected),'original complete MIME body differs'
 after=flags(client,uid);assert after==before,'read-only observation changed native flags'
 print(json.dumps({'authenticated':True,'tls_verified':True,'readonly_INBOX':True,'BODY_PEEK':True,
  'exactly_one_original_message':True,'same_sender_recipient_subject_message_id':True,
  'entire_decoded_body_equal':True,'flags_unchanged':True,'uid':uid.decode(),
  'raw_message':base64.b64encode(bodies[0]).decode(),
  'flags_before':[v.decode() for v in before],'flags_after':[v.decode() for v in after]}),flush=True)
finally:
 try:client.logout()
 except Exception:pass
'''


class Run:
    def __init__(self, a):
        self.a = a; self.started = time.monotonic(); self.f = None
        self.summary = {'schema':'anas.mail-outbound-receipt-component/v1','test_case':'MAILMOD-T-096',
            'passed':False,'requirement_passes':[],'original_whole_run_remains_failed':True,
            'core_sha256':CORE,'mail_sha256':MAIL,'prior_runner_sha256':QUEUE_RUNNER,
            'read_only_component':True,'SMTP_submission':False,'queue_release':False,
            'Core_invoked':False,'credential_refresh':False,'service_restart':False,'checks':{}}
        self.vm = a.expected_vm_id
        require(re.fullmatch(r'anas-mail-lab-[a-f0-9]{12}',self.vm),'explicit owned VM required')
        suffix = self.vm.removeprefix('anas-mail-lab-')
        self.scope = Path('/var/lib/anas-mail-go-test-'+suffix)
        self.inputs = Path('/opt/anas-mail-formal-'+suffix)
        self.workspace = self.scope/'formal-r1/casdoor/workspace'
        self.deadline = moment(a.hard_deadline_utc)
        require(self.deadline.tzinfo is not None and self.deadline.utcoffset()==dt.timedelta(0),
                'explicit UTC lease required')
        self.admit()
        for p in [a.fixture,a.prior_output,a.state,a.output,a.helper,a.queue_runner]:canonical(p)
        require(a.fixture.is_relative_to(self.scope) and a.state.is_relative_to(self.scope),
                'actual fixture and fresh state must belong to this scope')
        require(a.prior_output.parent==self.scope/'r096' and re.fullmatch(r't096-queue-r[1-9][0-9]{0,2}',a.prior_output.name),
                'exact prior queue attempt required')
        require(a.output.parent==self.scope/'r096' and re.fullmatch(r't096-receipt-observe-r[1-9][0-9]{0,2}',a.output.name)
                and not a.output.exists(),'fresh bounded read-only evidence directory required')
        require(a.helper.is_relative_to(self.inputs) and hashlib.sha256(a.helper.read_bytes()).hexdigest()==HELPER,
                'frozen shared native guard differs')
        require(a.queue_runner.is_relative_to(self.inputs) and hashlib.sha256(a.queue_runner.read_bytes()).hexdigest()==QUEUE_RUNNER,
                'actual original queue runner baseline differs')
        require(re.fullmatch(r'[a-f0-9]{64}',a.fixture_sha256) and
                hashlib.sha256(raw_private(a.fixture)).hexdigest()==a.fixture_sha256,'exact fixture bytes differ')
        cfg=read_private(a.fixture)
        expected={'vm_id':self.vm,'scope':str(self.scope),'workspace':str(self.workspace),'provider':'casdoor',
            'prefix':'mfc'+suffix[:6]+'_','domain':'nan.hlong.wang','core_sha256':CORE,'mail_sha256':MAIL,
            'docker':'/opt/anas-mail-go-test-'+suffix+'/bin/docker',
            'docker_host':'unix:///run/anas-mail-test-'+suffix+'.sock','docker_root':str(self.scope/'docker'),
            'core':str(self.inputs/'bin/anas')}
        require(all(cfg.get(k)==v for k,v in expected.items()),'current formal source identity differs')
        require(hashlib.sha256((self.inputs/'modules/mail/docker-compose.yml').read_bytes()).hexdigest()==COMPOSE,
                'actual module health dependency differs')
        prior_raw=raw_private(a.prior_output/'summary.json')
        require(re.fullmatch(r'[a-f0-9]{64}',a.prior_summary_sha256) and
                hashlib.sha256(prior_raw).hexdigest()==a.prior_summary_sha256,'actual original summary bytes differ')
        self.prior=json.loads(prior_raw);p=self.prior
        require(p.get('schema')=='anas.mail-outbound-queue/v1' and p.get('test_case')=='MAILMOD-T-096'
                and p.get('passed') is False and p.get('vm_id')==self.vm
                and p.get('core_sha256')==CORE and p.get('mail_sha256')==MAIL
                and p.get('recovery_failure')=='actual source session could not refresh its native credential'
                and not p.get('failure') and not p.get('lifecycle_indeterminate')
                and not p.get('transaction_cleanup_deferred_to_owner'), 'exact completed queue failure boundary differs')
        for key in ['actual_candidate_queue_guard_observed','actual_self_SMTP_accepted','only_exact_native_queue_id_held',
                    'original_route_and_native_queue_preserved','actual_Core_apply_rejected','actual_DMS_pending_queue_guard',
                    'no_implicit_direct_fallback','original_public_parameter_and_route_restored_healthy']:
            require(p['checks'].get(key) is True,'prior completed guard/restoration proof absent')
        require(p['checks'].get('actual_route_apply_exit_code')==1 and p['checks'].get('actual_route_apply_ok') is False,
                'actual original apply did not reject')
        phases={x['phase']:x for x in p['commands']}
        require(phases['explicit-direct-request-apply']['error_code']=='start_failed'
                and phases['restore-original-public-routing-apply']['exit_code']==0
                and phases['restore-original-public-routing-apply']['ok'] is True,
                'original Core phase evidence differs')
        self.original_private=a.prior_output/'private'
        originals=list(self.original_private.glob('actual-refreshed-state-*.json'))
        require(len(originals)==1,'one original successfully refreshed state required')
        self.old=read_private(originals[0]);self.fresh=read_private(a.state)
        for state in [self.old,self.fresh]:
            require(state['schema']=='anas.mail-restore-state/v1' and state['source_workspace']==str(self.workspace)
                    and state['source_prefix']==cfg['prefix'] and state['core_sha256']==CORE and state['mail_sha256']==MAIL,
                    'old and fresh native states must share the actual source baseline')
        # issueCredentials creates a new smtp_login for each credential. Only
        # the mailbox's IMAP login and public identity persist across sessions.
        for state in [self.old,self.fresh]:
            require(re.fullmatch(r'sub_[a-f0-9]{32}@mailboxes\.anas\.invalid',state['credential']['smtp_username']),
                    'actual credential-scoped SMTP login format differs')
        for key in ['mailbox_id','username','default_address','roundcube_key']:
            require(self.old['credential'][key]==self.fresh['credential'][key],'fresh actual native mailbox identity differs')
        require(self.old['credential']['session_id']!=self.fresh['credential']['session_id'],
                'normal new real session required; do not reuse the fenced parent')
        require(self.old['transport']==self.fresh['transport'],'actual native TLS transport differs')
        spec=importlib.util.spec_from_file_location('readonly_queue_receipt_guard',a.helper)
        self.h=importlib.util.module_from_spec(spec);spec.loader.exec_module(self.h)
        self.h.validate_browser(self.fresh['browser'],'casdoor')
        self.f=self.h.Fixture(cfg,a.output);self.private=self.f.private
        self.summary.update(vm_id=self.vm,prior_summary_sha256=a.prior_summary_sha256,
                            prior_output=str(a.prior_output),fixture_sha256=a.fixture_sha256)

    def admit(self):
        require((self.deadline-dt.datetime.now(dt.timezone.utc)).total_seconds()>300,
                'read-only observation and owner reserve do not fit the existing lease')

    def healthy(self):
        self.admit();self.f.guard();self.f.healthy_dependencies()
        for suffix in ['mail','postgres','mail_dms']:
            row=self.f.inspect(suffix)
            require(row['Image']==self.f.config['images'][suffix] and row['State']['Running']
                    and not row['State'].get('Paused') and row['State'].get('Health',{}).get('Status')=='healthy',
                    'actual unchanged authorization/native service not healthy')
        dms=self.f.inspect('mail_dms')
        binds=[x for x in dms['Mounts'] if x['Destination']=='/var/mail-state']
        require(len(binds)==1 and binds[0]['Type']=='bind' and binds[0]['RW']
                and canonical(binds[0]['Source'])==self.workspace/'data/mail/mailstate',
                'native persistent queue mount differs')
        return dms

    def execute(self):
        try:
            dms=self.healthy();self.summary['checks']['actual_all_services_healthy_before']=True
            old=self.f.metadata(self.old);fresh=self.f.metadata(self.fresh)
            put(self.private/'actual-old-metadata.json',old);put(self.private/'actual-fresh-metadata.json',fresh)
            old_mail,fresh_mail=old['mail'],fresh['mail']
            for meta in [old_mail,fresh_mail]:
                require(meta['session'] and meta['mailbox'] and
                        meta['session']['owner_anchor']==meta['mailbox']['owner_anchor'],
                        'actual parent and mailbox owner mismatch')
            require(old_mail['mailbox']['id']==fresh_mail['mailbox']['id']==self.fresh['credential']['mailbox_id']
                    and old_mail['session']['owner_anchor']==fresh_mail['session']['owner_anchor'],
                    'fresh actual person/mailbox differs from original sender')
            current=fresh_mail['credential']
            require(current and not current['revoked_at'] and not current['session_revoked_at']
                    and not fresh_mail['session']['revoked_at']
                    and (moment(current['expires_at'])-moment(fresh_mail['pg_now'])).total_seconds()>30,
                    'normally issued fresh access must remain valid for this observation')
            old_epoch=self.old['before']['mail']['pg_epoch']
            self.summary['credential_fence_observation']={
                'original_pg_epoch':old_epoch,'current_pg_epoch':old_mail['pg_epoch'],
                'pg_epoch_changed':moment(old_epoch)!=moment(old_mail['pg_epoch']),
                'recorded_epoch_matches_current':moment(old_mail['pg_epoch'])==moment(old_mail['recorded_pg_epoch']),
                'original_parent_revoked_now':bool(old_mail['session']['revoked_at']),
                'original_protocol_parent_revoked_now':bool((old_mail['credential'] or {}).get('session_revoked_at')),
                'original_failed_refresh_response_was_not_saved':True,
                'boundary':'Current read-only facts explain the production epoch fence; no original refresh response code is reconstructed.'}
            require(self.f.public(self.fresh['browser'],'mail','/api/me')['status']==200,
                    'fresh actual browser session not authorized')
            self.summary['checks']['fresh_same_person_and_mailbox_independently_verified']=True
            original=self.original_private
            submission=read_private(original/'actual-submission.json');qid=submission['queue_id']
            require(submission.get('authenticated') is True and submission.get('tls_verified') is True
                    and submission.get('smtp_code')==250 and re.fullmatch(r'[A-Za-z0-9]{5,40}',qid),
                    'original accepted synthetic SMTP queue identity differs')
            releases=list(original.glob('*-release-only-original-self-queue.execution.json'))
            require(len(releases)==1,'exactly one original release observation required')
            release=read_private(releases[0])
            require(release['exit_code']==0 and not release['timed_out'],'original release did not complete')
            release_index=int(releases[0].name.split('-',1)[0])
            queues=sorted(original.glob('*-actual-native-queue.stdout'),key=lambda p:int(p.name.split('-',1)[0]))
            require(queues and int(queues[-1].name.split('-',1)[0])>release_index,
                    'original post-release queue observation absent')
            previous_rows=[json.loads(line) for line in raw_private(queues[-1]).splitlines() if line.strip()]
            require(all(row['queue_id']!=qid for row in previous_rows),'original queue did not leave after release')
            current_queue=self.f.command(['exec',dms['Id'],'postqueue','-j'],timeout=15)
            require(len(current_queue)<=1048576,'bounded native queue observation required')
            rows=[json.loads(line) for line in current_queue.splitlines() if line.strip()]
            put(self.private/'actual-current-native-queue.json',rows)
            require(all(row['queue_id']!=qid for row in rows),'original queue has unexpectedly reappeared')
            route=canonical(self.workspace/'data/mail/mailstate/anas-outbound/public.json')
            info=route.stat();require(stat.S_ISREG(info.st_mode) and info.st_nlink==1 and info.st_size<=16384,
                                      'actual public native route identity differs')
            value=json.loads(route.read_bytes())
            require(value.get('default')=='' and value.get('profiles') in [None,[]] and value.get('domains')=={},
                    'native route no longer matches original explicit empty baseline')
            put(self.private/'actual-original-public-route.json',value)
            expected=raw_private(original/'original-held-body');parsed=BytesParser(policy=policy.default).parsebytes(expected)
            mid=str(parsed['Message-ID']);match=re.fullmatch(r'<t096-([a-f0-9]{24})@nan\.hlong\.wang>',mid)
            address=self.old['credential']['default_address']
            require(match and re.fullmatch(r'[a-z0-9._+-]+@nan\.hlong\.wang',address)
                    and str(parsed['From'])==str(parsed['To'])==address
                    and str(parsed['Subject'])=='ANAS local queue route-change fixture'
                    and not parsed.is_multipart() and parsed.get_content_type()=='text/plain',
                    'original complete message is not the owned synthetic self witness')
            marker=match[1]
            require(parsed.get_payload(decode=True).replace(b'\r\n',b'\n')==
                    ('Synthetic owned-mailbox queue witness '+marker+'\n').encode(),
                    'original full decoded synthetic body differs')
            raw=raw_private(original/'original-held-native-queue')
            metadata={}
            for label in ['before-route-change','after-rejected-route-change','after-route-recovery']:
                require(raw_private(original/(label+'-physical-bytes'))==raw,
                        'retained original/rejected/recovered native queue bytes differ')
                metadata[label]=read_private(original/(label+'-physical-metadata.json'))
            put(self.private/'original-native-metadata-comparison.json',metadata)
            self.summary['native_metadata_differences']={label:[key for key in ['path','uid','gid','mode']
                if row[key]!=metadata['before-route-change'][key]] for label,row in metadata.items()
                if label!='before-route-change'}
            self.summary['checks'].update(original_release_already_completed=True,
                original_qid_absent_after_release_and_now=True,original_route_still_active=True,
                original_native_message_bytes_unchanged=True)
            # No token renewal here. Observe with the freshly supplied credential
            # while the actual PG deadline still has the complete fetch budget.
            current=self.f.metadata(self.fresh);put(self.private/'actual-before-read-metadata.json',current)
            require((moment(current['mail']['credential']['expires_at'])-moment(current['mail']['pg_now'])).total_seconds()>30
                    and not current['mail']['session']['revoked_at'],'fresh access elapsed before read-only fetch')
            a,b=bytes.fromhex(marker[:4]);payload={'credential':self.fresh['credential'],
                'transport':self.fresh['transport'],'source':f'127.96.{a}.{b}',
                'original_message':base64.b64encode(expected).decode()}
            native=json.loads(self.f.command(['exec','-i','--user','65532:65532',dms['Id'],'python3','-c',FETCH],
                                            stdin=json.dumps(payload).encode(),timeout=40))
            put(self.private/'actual-readonly-native-message.json',native)
            for key in ['authenticated','tls_verified','readonly_INBOX','BODY_PEEK','exactly_one_original_message',
                        'same_sender_recipient_subject_message_id','entire_decoded_body_equal','flags_unchanged']:
                require(native.get(key) is True,'actual read-only native message witness incomplete')
            self.summary['checks'].update({key:native[key] for key in ['exactly_one_original_message',
                'same_sender_recipient_subject_message_id','entire_decoded_body_equal','flags_unchanged']})
            final_dms=self.healthy();require(final_dms['Id']==dms['Id'],'native service changed during read-only observation')
            self.summary['checks']['actual_all_services_healthy_after']=True
            self.summary['passed']=True
        except BaseException as error:
            self.summary['failure']=str(error) if isinstance(error,(GateError,self.h.GateError)) else type(error).__name__
        self.summary['elapsed_seconds']=round(time.monotonic()-self.started,3)
        put(self.a.output/'summary.json',self.summary);print(json.dumps(self.summary),flush=True)
        return 0 if self.summary['passed'] else 1


def main():
    os.umask(0o077);p=argparse.ArgumentParser(description=__doc__)
    for name in ['fixture','prior-output','state','output','helper','queue-runner']:
        p.add_argument('--'+name,type=Path,required=True)
    for name in ['fixture-sha256','prior-summary-sha256','expected-vm-id','hard-deadline-utc']:
        p.add_argument('--'+name,required=True)
    args=p.parse_args()
    try:return Run(args).execute()
    except BaseException as error:
        print(json.dumps({'passed':False,'phase':'read-only-component-guard','error_type':type(error).__name__,
                          'original_whole_run_remains_failed':True,'no_runtime_mutation':True}),flush=True)
        return 1


if __name__=='__main__':
    raise SystemExit(main())
