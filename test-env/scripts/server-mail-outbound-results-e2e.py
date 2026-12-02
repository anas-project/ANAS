#!/usr/bin/env python3
# TEST_CASES: MAILMOD-T-110
"""Four actual native outcomes through the production schema32 observation pipeline.

This is one new case. It imports frozen normal config/Secret/Core/native-login
primitives, never the old T098 execute/phase/forced-queue workflow. Only the final
owner/runtime-input admission remains unfrozen. No remote action occurs at import.
"""
import argparse
import base64
import copy
import datetime as dt
import email
import email.policy
import hashlib
import http.cookiejar
import importlib.util
import ipaddress
import json
import os
from pathlib import Path
import re
import signal
import stat
import subprocess
import sys
import time

TEST_CASE = 'MAILMOD-T-110'
PRODUCT_MANIFEST_SHA256 = 'ceaa450b4aec39208da96a2ddb3e02cab3881f124a2cb90460eec20009c5db66'
PUBLIC_PACK_SHA256 = 'f78a1c3a3d966ee6a1b3b016eaad27c0cc1d125c7909aeeee2ec0f0926213c1f'
# Root freezes the complete case/sole-owner contract after the code review.
FINAL_INPUTS_FROZEN = True
CORE_PRIMITIVES_SHA256 = '7085c32a9f374f2e18b46167643cafcea580e72a236abde695801ab7330fc117'
LOG_PRIMITIVES_SHA256 = '77bb314c7e46dd125078a9589acc555aa046880ad6990efd8b97e2e90d4ea330'
ORACLE_SHA256 = '8dd86269abcc5507a17fa57cf002461ac784b023a82982fc2ac3ec9968be6f22'
PEER_SHA256 = 'e6679540afb1d6501f997510c0ae611aace4225810588124ade354448cc21c1e'
CAPTURE_SHA256 = '496d40d969feba268fb5741106ddd444c3432211edf22273c1c7122e898696ba'
DOM_OBSERVER_SHA256 = 'a572badbae3699d81e81a7d3ff7a8d860c2f6d92ffdc1cd1954a235bddf41243'
CASE_SECONDS = 10990
FULL_REMAINING_SECONDS = 13245
OWNER_CLOSE_SECONDS = 1945
NATURAL_WINDOW_SECONDS = 4800
COLLECTOR_WINDOW_SECONDS = 180
MAX_OBSERVER_FILE = 1024*1024


class CaseFailure(RuntimeError):
    pass


def require(value, reason):
    if not value:
        raise CaseFailure(reason)


def stamp():
    return dt.datetime.now(dt.timezone.utc).isoformat()


def unique_object(pairs):
    value = {}
    for key, item in pairs:
        require(key not in value, 'duplicate-private-JSON-key')
        value[key] = item
    return value


def build_runner(base, log, oracle, peer_source):
    class Run(base.Run):
        def __init__(self, args):
            super().__init__(args)
            require(self.f.config['provider'] == 'llng', 'T110-needs-owned-LLNG-fixture')
            require(re.fullmatch(r't110-r[1-9][0-9]*', self.a.output.name), 'T110-output-name-differs')
            self.submissions = {}
            self.canaries = {}
            self.peer_history = []
            self.normal_management = []
            self.trace = None
            self.native = None
            self.runtime_identity = None
            self.original_native = None
            self.collector_baseline = None
            self.native_sequence = 0
            self.snapshot_sequence = 0
            self.peer_read_sequence = 0
            self.handoff_sequence = 0
            self.submission_indeterminate = False
            self.restore_started = False
            self.management_stop_indeterminate = False
            self.restored = False
            self.initial_credential = copy.deepcopy(self.state['credential'])
            self.summary.update(schema='anas.mail-native-outbound-results-acceptance/v1',
                test_case=TEST_CASE, requirements=['MAILMOD-R-045'],
                phase_budget_seconds=1200, cleanup_reserve_seconds=1200,
                natural_observation_timeout_seconds=NATURAL_WINDOW_SECONDS,
                natural_window_is_schedule_completion_guarantee=False,
                complete_case_admission_seconds=CASE_SECONDS,
                complete_owner_admission_seconds=FULL_REMAINING_SECONDS,
                product_manifest_sha256=PRODUCT_MANIFEST_SHA256,
                public_pack_sha256=PUBLIC_PACK_SHA256,
                four_distinct_canaries=True, intended_initial_client_submissions=4,
                original_T098_or_T105_case_executed=False,
                boundary='Actual controlled native result records through production reader, PostgreSQL, normal administrator API and DOM. Upstream250 is not inbox delivery; rate/quota are reported categories and account remaining/reset remain unknown. Postfix alone schedules retries. No R074 recipient ledger, external provider, or cold restore is claimed.',
                inherited_primitive_phase_labels='T098 labels denote preserved helper primitives only, not another T098 execution')
            self.summary.pop('observation_extra_budget_seconds', None)

        def admit(self, seconds):
            # Preserve every parent's reserve and also protect the independent owner's normal close.
            base.Run.admit(self, seconds+OWNER_CLOSE_SECONDS)

        def phase(self, *args, **kwargs):
            raise CaseFailure('old-T098-matrix-workflow-forbidden')

        def retry_exact_deferred(self, *args, **kwargs):
            raise CaseFailure('forced-queue-operation-forbidden')

        def private_json(self, name, value):
            require(re.fullmatch(r'[a-z0-9-]+', name), 'private-evidence-name')
            base.put(self.secret/(name+'.json'), value)

        def read_private_result(self, path, limit=MAX_OBSERVER_FILE):
            raw, meta = log.read_regular(path, limit=limit)
            require(meta['mode'] == 0o600, 'private-result-mode')
            value = json.loads(raw, object_pairs_hook=unique_object)
            return value

        def pg(self, label):
            self.snapshot_sequence += 1
            name = f'postgres-{self.snapshot_sequence:03d}-'+label
            database = self.f.config['mail_db']
            require(re.fullmatch(r'[a-z][a-z0-9_]{0,62}', database), 'exact-mail-database-name')
            _, raw = self.command(name, [self.f.docker,'exec','-i',self.f.prefix+'postgres',
                '/bin/sh','-c','PGPASSWORD="$POSTGRES_PASSWORD" exec psql -X -qAt -w -v ON_ERROR_STOP=1 -h127.0.0.1 -U"$POSTGRES_USER" -d"$1"',
                'private-t110-read',database], oracle.OBSERVER_SQL.encode(), timeout=8)
            value = oracle.validate_snapshot(json.loads(raw, object_pairs_hook=unique_object))
            self.private_json(name, value)
            return value

        def observer_metadata(self, label):
            row = self.dms()
            path = self.f.workspace/'data/mail/mailstate/anas-control/outbound-observation/state.json'
            raw, meta = log.read_regular(path, limit=8192)
            # The signing key and its value/hash are never emitted in the public summary.
            log.write_bytes(self.secret/(label+'-private-observer-state.bin'), raw)
            self.private_json(label+'-private-observer-file', meta)
            require(meta['mode'] == 0o600, 'private-observer-state-mode')
            value = json.loads(raw, object_pairs_hook=unique_object)
            require(set(value) == {'schema','source_id','started_at','signing_key','segment_id','file_id','size','prefix_bytes','prefix_sha256'}, 'private-observer-state-shape')
            require(value['schema'] == 'anas.mail-native-outbound-state/v1', 'private-observer-schema')
            for key in ['source_id','segment_id']:
                require(re.fullmatch(r'[a-f0-9]{8}-(?:[a-f0-9]{4}-){3}[a-f0-9]{12}', value[key]), 'private-observer-UUID')
            for key in ['signing_key','prefix_sha256']:
                require(re.fullmatch(r'[a-f0-9]{64}', value[key]), 'private-observer-key-or-prefix-shape')
            require(type(value['prefix_bytes']) is int and type(value['size']) is int and 0 <= value['prefix_bytes'] <= value['size'], 'private-observer-prefix-range')
            self.native = self.read_native(label+'-metadata-boundary',self.native)
            require(value['prefix_bytes'] <= len(self.native['raw']), 'private-observer-prefix-ahead-of-read')
            require(hashlib.sha256(self.native['raw'][:value['prefix_bytes']]).hexdigest() == value['prefix_sha256'], 'private-observer-prefix-not-actual-native-log')
            require(self.native_identity(row)['native_log_bind'] == self.runtime_identity['native_log_bind'], 'observer-native-bind-changed')
            return value

        def native_identity(self, row=None):
            row = row or self.dms()
            mounts = [m for m in row['Mounts'] if m['Destination'] == '/var/log/mail']
            require(len(mounts) == 1 and mounts[0]['Type'] == 'bind' and mounts[0]['RW']
                and Path(mounts[0]['Source']) == self.f.workspace/'data/mail/maillogs', 'exact-native-log-bind-required')
            value = {key:row[key] for key in ['Id','Image','Name','Created','RestartCount']}
            value['StartedAt'] = row['State']['StartedAt']
            value['native_log_bind'] = {key:mounts[0][key] for key in ['Type','Source','Destination','RW']}
            return value

        def read_native(self, label, previous=None):
            self.native_sequence += 1
            name = f'native-{self.native_sequence:04d}-'+label
            retained = False
            def retain(raw, meta):
                nonlocal retained
                # Save the same read before the strict continuity predicate, including failures.
                log.write_bytes(self.secret/(name+'.bin'), raw)
                self.private_json(name+'-metadata', dict(meta, observed_at=stamp()))
                retained = True
            try:
                if previous is None:
                    raw, meta = log.read_regular(self.native_path);retain(raw, meta)
                else:
                    raw, meta = log.continued_file(self.native_path, previous, retain=retain)
            except BaseException as error:
                self.private_json(name+'-read-result', {'passed':False,'raw_and_metadata_retained':retained,'error_class':type(error).__name__})
                raise
            return {'raw':raw,'meta':meta}

        def prepare_native(self):
            self.native_path = base.canonical(self.f.workspace/'data/mail/maillogs/mail.log')
            previous = self.native_identity()
            self.original_native = self.read_native('pre-apply')
            self.native_window_start = stamp()
            self.private_json('native-pre-apply-identity', previous)
            self.pre_apply_identity = previous

        def begin_native(self):
            current = self.native_identity()
            value = self.read_native('after-startup')
            checks = log.native_startup_checks(self.original_native, value, self.pre_apply_identity, current, self.native_window_start)
            self.private_json('native-startup-boundary', checks)
            require(all(checks.values()), 'native-startup-continuity-differs')
            self.native = value;self.runtime_identity = current
            self.private_json('native-running-identity', current)
            self.summary['checks']['pre_apply_startup_log_prefix_retained'] = True

        def observe_native(self, label):
            require(self.native_identity() == self.runtime_identity, 'native-runtime-incarnation-changed')
            self.native = self.read_native(label, self.native)
            self.trace = oracle.case_events(self.native['raw'], self.canaries, self.submissions,
                                            self.peer_ip, self.initial_credential['default_address'],
                                            cleanup_program=self.native_timers['submission_cleanup_program'])
            self.private_json(f'native-trace-{self.native_sequence:04d}', self.trace)
            return self.trace

        def timers(self, label):
            raw = self.docker(label, 'exec','-i',self.dms()['Id'],'python3','-c',oracle.READ_TIMERS, timeout=30)
            value = oracle.checked_timers(json.loads(raw, object_pairs_hook=unique_object))
            value['submission_cleanup_program'] = oracle.submission_cleanup_program(value)
            self.private_json(label+'-parsed', value)
            return value

        def start_management(self, label):
            require(label in ['before-send','before-restore'], 'management-stage')
            require(self.daemon is None, 'previous-management-daemon-still-owned')
            directory = self.secret/('management-'+label)
            directory.mkdir(mode=0o700);os.chmod(directory,0o700)
            previous = self.secret
            self.jar = http.cookiejar.CookieJar();self.csrf = None
            try:
                self.secret = directory
                # Unchanged normal30-minute console TLS, bootstrap, CSRF and loopback session.
                base.Run.start_daemon(self)
            finally:
                self.secret = previous
            self.normal_management.append(label)
            self.summary['checks']['management_sessions_created_normally'] = list(self.normal_management)

        def close_management(self):
            if self.daemon is None:
                return
            require(not self.management_stop_indeterminate,'management-stop-unknown-no-replay')
            try:
                base.Run.stop_daemon(self)
            except BaseException:
                self.management_stop_indeterminate = True
                self.summary.update(owner_inspection_required=True,management_stop_indeterminate=True)
                raise
            self.daemon = None
            self.csrf = None;self.jar = http.cookiejar.CookieJar()

        def snapshot_original(self):
            self.original, etag = self.read_config()
            field = next(x for x in self.original['fields'] if x['path']=='mail.outbound_passwords')
            self.original_secret_state = field['sensitive_state']
            if self.original_secret_state == 'set':
                self.original_secret = self.core('read-original-managed-input','config','secret','get','MAIL_OUTBOUND_PASSWORDS','-w',self.f.workspace,'--json')['value']
            self.last_owned_config = copy.deepcopy(self.original['config']);self.last_owned_etag = etag
            self.last_owned_secret_state = self.original_secret_state;self.last_owned_secret_value = self.original_secret
            self.private_json('original-config', self.original)

        def configure(self):
            routing = {'default':'relay_a','profiles':[{'id':'relay_a','provider':'smtp','host':'mailstore.nan.hlong.wang','port':2587,'tls':'starttls','username':'t098-relay_a'}],'domains':{}}
            self.private_json('requested-public-routing', routing)
            document = copy.deepcopy(self.original['config'])
            document.setdefault('modules',{}).setdefault('mail',{}).setdefault('config',{})['outbound_routing'] = json.dumps(routing,separators=(',',':'))
            self.save_config(document, {'operation':'set','value':json.dumps({'relay_a':self.passwords['relay_a']},separators=(',',':'))})
            self.apply('T110-controlled-starttls')
            self.native_readback(routing)
            self.refresh()
            return routing

        def serving_pair(self):
            row = self.dms()
            wanted = [v['IPAddress'] for v in row['NetworkSettings']['Networks'].values() if 'mailstore.nan.hlong.wang' in (v.get('Aliases') or []) and v.get('IPAddress')]
            require(len(wanted)==1 and ipaddress.ip_address(wanted[0]).version==4 and ipaddress.ip_address(wanted[0]).is_private, 'exact-private-native-relay-alias')
            ip = wanted[0]
            addresses = self.docker('controlled-relay-DNS','exec',row['Id'],'getent','ahostsv4','mailstore.nan.hlong.wang').decode().splitlines()
            require(addresses and {line.split()[0] for line in addresses}=={ip}, 'controlled-relay-resolves-outside-exact-container')
            cert = self.docker('native-serving-certificate','exec',row['Id'],'postconf','-h','smtpd_tls_cert_file').decode().strip()
            key = self.docker('native-serving-key','exec',row['Id'],'postconf','-h','smtpd_tls_key_file').decode().strip()
            chain = self.docker('native-serving-chain','exec',row['Id'],'postconf','-h','smtpd_tls_chain_files').decode().strip()
            if chain:
                cert,key = base.native_chain_pair(chain)
            require(cert.startswith('/') and key.startswith('/') and '..' not in Path(cert).parts and '..' not in Path(key).parts, 'actual-native-serving-pair-unavailable')
            self.docker('native-system-CA-hostname-verification','exec',row['Id'],'openssl','verify','-CAfile','/etc/ssl/certs/ca-certificates.crt','-verify_hostname','mailstore.nan.hlong.wang',cert)
            if hasattr(self,'peer_ip'):
                require(ip==self.peer_ip, 'controlled-relay-IP-changed')
            self.peer_ip = ip
            return row,cert,key

        def start_controlled_peer(self, stage):
            require(stage in ['permanent-only','natural-retries'] and self.peer is None, 'peer-stage-or-active-instance')
            row,cert,key = self.serving_pair()
            marker = os.urandom(12).hex();root = '/run/anas-t098-'+marker
            data = {'root':root,'host':'mailstore.nan.hlong.wang','ip':self.peer_ip,'cert':cert,'key':key,
                'sender':self.initial_credential['default_address'],'canaries':self.canaries,
                'credentials':{'username':'t098-relay_a','password':self.passwords['relay_a']}}
            self.private_json('peer-'+stage+'-input', data)
            out = (self.secret/('peer-'+stage+'.stdout')).open('xb')
            err = (self.secret/('peer-'+stage+'.stderr')).open('xb')
            for target in [out,err]:os.fchmod(target.fileno(),0o600)
            process = subprocess.Popen([str(self.f.docker),'exec','-i',row['Id'],'python3','-u','-c',peer_source],
                stdin=subprocess.PIPE,stdout=out,stderr=err,env=self.env,start_new_session=True)
            self.peer = {'process':process,'container':row,'root':root,'out':out,'err':err,
                         'identity':None,'stage':stage,'events':[],'raws':{}}
            self.peer_history.append(self.peer)
            process.stdin.write(json.dumps(data).encode());process.stdin.close()
            end = time.monotonic()+15
            while True:
                require(process.poll() is None, 'controlled-peer-exited-before-readiness')
                value = self.peer_file('ready.json')
                if value is not None:
                    identity = json.loads(value,object_pairs_hook=unique_object)
                    require(set(identity)=={'pid','starttime','exe','cmdline_sha256'} and type(identity['pid']) is int and identity['pid']>1, 'peer-identity-shape')
                    self.peer['identity'] = identity
                    self.private_json('peer-'+stage+'-identity', {'container_id':row['Id'],'image':row['Image'],'root':root,'identity':identity})
                    break
                require(time.monotonic()<end, 'controlled-peer-readiness-timeout')
                time.sleep(.2)

        def peer_file(self, name, peer=None):
            peer = peer or self.peer
            require(peer is not None and self.dms()['Id']==peer['container']['Id'], 'peer-exact-container-differs')
            self.peer_read_sequence += 1
            raw = self.docker('peer-read-'+str(self.peer_read_sequence),'exec','-i',peer['container']['Id'],'python3','-c',oracle.READ_PEER_FILE,
                stdin=json.dumps({'root':peer['root'],'name':name}).encode(),timeout=8)
            value = json.loads(raw,object_pairs_hook=unique_object)
            if value.get('exists') is False:return None
            require(value.get('exists') is True and value.get('mode')==0o600, 'peer-private-read-layout')
            blob = base64.b64decode(value['base64'],validate=True)
            require(len(blob)==value['read_bytes'], 'peer-private-byte-count')
            return blob

        def peer_records(self, peer=None, terminal=False):
            peer = peer or self.peer
            raw = self.peer_file('events.jsonl',peer)
            if raw is None:
                require(not terminal, 'peer-events-missing')
                return []
            require(raw.endswith(b'\n'), 'peer-incomplete-event-record')
            events = [json.loads(line,object_pairs_hook=unique_object) for line in raw.splitlines()]
            require(events[:len(peer['events'])]==peer['events'], 'peer-event-history-changed')
            for number,event in enumerate(events,1):
                require(event.get('sequence')==number and event.get('event') in ['permanent-rejected','temporary-rejected','accepted'], 'unexpected-peer-protocol-auth-or-sequence-event')
                require(event['kind'] in self.canaries and event.get('authenticated') is True and event.get('mode')=='starttls' and event.get('tls') in ['TLSv1.2','TLSv1.3'], 'peer-authentication-or-TLS-differs')
                item = self.canaries[event['kind']]
                require(event['sender']=='<'+self.initial_credential['default_address']+'>' and event['recipient']=='<'+item['recipient']+'>', 'peer-original-envelope-differs')
                if peer['stage']=='permanent-only':require(event['kind']=='permanent', 'unexpected-kind-in-first-peer')
                else:require(event['kind']!='permanent', 'permanent-item-repeated-after-terminal')
                if event['kind']=='permanent':
                    require(event['event']=='permanent-rejected' and event['attempt']==1 and event['smtp_code']==550 and event['DATA_received'] is False, 'permanent-peer-contract-differs')
                    require(event['reply']=='550 5.1.1 owned recipient rejected' and event['enhanced_status']=='5.1.1', 'permanent-peer-reply-differs')
                else:
                    kind = event['kind'];attempt = event['attempt']
                    require(type(attempt) is int and attempt in [1,2], 'unexpected-peer-DATA-attempt')
                    expected = 'temporary-rejected' if kind in ['rate','quota'] and attempt==1 else 'accepted'
                    require(event['event']==expected and event['body_exact'] is True and event['saved_before_reply'] is True, 'peer-DATA-result-differs')
                    wanted_code = 451 if expected=='temporary-rejected' else 250
                    wanted_reply = ('451 4.7.0 '+('Rate limit exceeded' if kind=='rate' else 'Account quota exceeded')) if wanted_code==451 else '250 2.0.0 controlled peer persisted'
                    require(event['smtp_code']==wanted_code and event['reply']==wanted_reply and event['enhanced_status']==('4.7.0' if wanted_code==451 else '2.0.0'), 'peer-DATA-code-differs')
                    name = event['raw_file']
                    require(name=='data-'+kind+'-'+str(attempt)+'.eml', 'peer-DATA-file-binding')
                    if name not in peer['raws']:
                        blob = self.peer_file(name,peer)
                        require(blob is not None and len(blob)==event['raw_bytes'] and hashlib.sha256(blob).hexdigest()==event['raw_sha256'], 'actual-received-MIME-event-binding')
                        self.check_message(blob,kind)
                        log.write_bytes(self.secret/('peer-'+peer['stage']+'-'+name),blob)
                        peer['raws'][name] = blob
                    else:
                        require(len(peer['raws'][name])==event['raw_bytes'] and hashlib.sha256(peer['raws'][name]).hexdigest()==event['raw_sha256'], 'peer-MIME-event-rewritten')
            peer['events'] = events
            self.private_json('peer-'+peer['stage']+'-events-'+str(self.peer_read_sequence), events)
            if terminal:
                if peer['stage']=='permanent-only':require(len(events)==1, 'first-peer-accepted-more-than-one-canary')
                else:
                    require(len(events)==5, 'second-peer-exact-DATA-result-count')
                    for kind in ['connection','rate','quota']:
                        rows = [x for x in events if x['kind']==kind]
                        expected_count = 1 if kind=='connection' else 2
                        require(len(rows)==expected_count and [x['attempt'] for x in rows]==list(range(1,expected_count+1)), 'peer-kind-attempt-count')
                        if kind in ['rate','quota']:
                            require(peer['raws']['data-'+kind+'-1.eml']==peer['raws']['data-'+kind+'-2.eml'], 'same-native-queue-retry-MIME-changed')
            return events

        def check_message(self, raw, kind):
            require(0<len(raw)<131072, 'actual-MIME-bound')
            message = email.message_from_bytes(raw,policy=email.policy.default)
            item = self.canaries[kind]
            for header,value in {'From':self.initial_credential['default_address'],'To':item['recipient'],'Subject':item['subject'],'Message-ID':item['message_id']}.items():
                require(message.get_all(header)==[value], 'actual-MIME-header-differs')
            plain = message.get_body(preferencelist=('plain',))
            require(plain is not None and plain.get_content().replace('\r\n','\n')==item['body'], 'actual-MIME-body-differs')

        def stop_peers(self):
            if self.peer is None:return
            peer = self.peer;process = peer['process']
            try:
                if process.poll() is None:
                    row = self.dms()
                    require(row['Id']==peer['container']['Id'] and row['Image']==peer['container']['Image'], 'peer-stop-container-identity')
                    require(peer['identity'] is not None, 'peer-stop-identity-unavailable')
                    # One exact SIGTERM only. The original15s command and15s process wait total30.
                    self.docker('exact-controlled-peer-normal-stop','exec','-i',row['Id'],'python3','-c',base.PEER_CONTROL,
                        stdin=json.dumps(peer['identity']).encode(),timeout=15)
                    process.wait(timeout=15)
                require(process.returncode==0, 'controlled-peer-normal-stop-failed')
                self.peer_records(peer,terminal=peer.get('terminal_expected',False))
                peer['out'].close();peer['err'].close()
                final = json.loads((self.secret/('peer-'+peer['stage']+'.stdout')).read_bytes(),object_pairs_hook=unique_object)
                require(final.get('stopped') is True and not (self.secret/('peer-'+peer['stage']+'.stderr')).read_bytes(), 'peer-stop-output-or-stderr-differs')
                self.private_json('peer-'+peer['stage']+'-normal-stop',{'exit_code':process.returncode,'identity':peer['identity'],'final':final})
                self.summary['checks'].setdefault('controlled_peer_normal_stops',[]).append({'stage':peer['stage'],'normal_exit':True,'threads_and_connections_closed':True})
                self.peer = None
            except BaseException:
                self.summary.update(owner_inspection_required=True,peer_stop_outcome_unknown=True)
                # A timed-out Docker exec does not prove that its container process stopped.
                # Keep the exact identity and active reference; never signal by name or replay.
                raise

        def submit(self, kind):
            require(kind not in self.submissions, 'second-initial-submit-forbidden')
            self.refresh()
            item = self.canaries[kind]
            self.private_json('submit-'+kind+'-input',{'credential':self.state['credential'],'transport':self.state['transport'],'canary':item})
            self.submission_indeterminate = True
            self.summary.update(native_submission_indeterminate=True,owner_inspection_required=True)
            code,raw = self.command('one-native-OAuth-submit-'+kind,[self.f.docker,'exec','-i','--user','65532:65532',self.dms()['Id'],'python3','-c',oracle.SUBMIT_ONCE],
                stdin=json.dumps({'credential':self.state['credential'],'transport':self.state['transport'],'canary':item}).encode(),timeout=45,check=False)
            value = json.loads(raw,object_pairs_hook=unique_object)
            self.private_json('submit-'+kind+'-actual-response',value)
            require(value.get('initial_client_submissions')==1, 'native-single-submit-contract')
            if not value.get('data_started') or value.get('data_response_received') is True:
                self.submission_indeterminate = False
                self.summary['native_submission_indeterminate'] = False
                self.summary['owner_inspection_required'] = False
            require(code==0 and value.get('passed') is True and value.get('data_code')==250 and value.get('auth_code')==235 and value.get('verified_submission_TLS') is True, 'actual-native-submit-did-not-succeed')
            q = re.fullmatch(r'2\.0\.0 Ok: queued as ([A-Za-z0-9]{5,32})',value['data_reply'])
            if q is None:
                self.submission_indeterminate = True
                self.summary.update(native_submission_indeterminate=True,owner_inspection_required=True)
            require(q is not None, 'native-accepted-queue-identity-unavailable')
            require(q[1] not in [x['queue_id'] for x in self.submissions.values()], 'native-queue-incarnation-reused')
            blob = base64.b64decode(value['actual_message_base64'],validate=True);self.check_message(blob,kind)
            log.write_bytes(self.secret/('submitted-'+kind+'.eml'),blob)
            self.submissions[kind] = {'queue_id':q[1],'started_at':value['started_at'],'completed_at':value['completed_at'],'initial_submissions':1}
            self.private_json('original-native-submissions-'+str(len(self.submissions)),self.submissions)
            self.summary['checks']['actual_initial_native_submissions'] = len(self.submissions)

        def wait_native(self, kind, category, seconds):
            deadline = time.monotonic()+seconds
            while True:
                trace = self.observe_native('wait-'+kind)
                if any(x['key']==kind and x['payload']['category']==category for x in trace['events']):
                    oracle.check_incarnations(trace,self.submissions)
                    return trace
                require(time.monotonic()<deadline, 'required-actual-native-result-not-observed')
                time.sleep(1)

        def read_permanent_DSN(self):
            self.refresh()
            code,raw = self.command('actual-permanent-DSN-read',[self.f.docker,'exec','-i','--user','65532:65532',self.dms()['Id'],'python3','-c',oracle.READ_DSN],
                stdin=json.dumps({'credential':self.state['credential'],'transport':self.state['transport'],'canary':self.canaries['permanent']}).encode(),timeout=45,check=False)
            value = json.loads(raw,object_pairs_hook=unique_object)
            self.private_json('actual-permanent-dsn',value)
            require(code==0 and value.get('matched') is True and value.get('tls_verified') is True and value.get('authenticated') is True and value.get('read_only_inbox') is True, 'matching-permanent-DSN-not-observed')
            blob = base64.b64decode(value['actual_DSN_base64'],validate=True)
            require(len(blob)==value['raw_bytes'], 'actual-DSN-byte-count')
            log.write_bytes(self.secret/'actual-permanent-DSN.eml',blob)
            self.summary['checks']['actual_permanent550_and_matching_readonly_DSN'] = True

        def queue_snapshot(self, label):
            raw = self.docker(label,'exec',self.dms()['Id'],'postqueue','-j')
            rows = [json.loads(line,object_pairs_hook=unique_object) for line in raw.splitlines() if line.strip()]
            qids = {x['queue_id'] for x in self.submissions.values()}
            require(all(x.get('queue_id') in qids for x in rows), 'unrelated-native-queue-item-no-mutation-allowed')
            for row in rows:
                key = next(k for k,v in self.submissions.items() if v['queue_id']==row['queue_id'])
                require(row.get('sender')==self.initial_credential['default_address'] and len(row.get('recipients',[]))==1 and row['recipients'][0]['address']==self.canaries[key]['recipient'], 'native-queued-envelope-differs')
            return rows

        def read_deferred_original(self):
            rows = self.queue_snapshot('connection-initial-deferred-queue')
            matches = [x for x in rows if x['queue_id']==self.submissions['connection']['queue_id']]
            require(len(matches)==1 and matches[0].get('queue_name')=='deferred', 'connection-original-item-not-deferred')
            qid = self.submissions['connection']['queue_id']
            raw = self.docker('connection-original-queued-MIME','exec',self.dms()['Id'],'postcat','-q','-bh',qid)
            # postcat's raw diagnostic framing stays private; MIME is compared from its actual headers onward.
            lines = raw.splitlines(keepends=True)
            header_start = next((i for i,x in enumerate(lines) if re.match(rb'(?:Received|From|Return-Path):',x)),None)
            require(header_start is not None, 'native-postcat-MIME-start-unavailable')
            end = next((i for i in range(header_start,len(lines)) if lines[i].startswith(b'***')),len(lines))
            content = b''.join(lines[header_start:end])
            self.check_message(content,'connection')
            log.write_bytes(self.secret/'connection-actual-deferred-MIME.eml',content)
            self.summary['checks']['connection_original_deferred_queue_and_body'] = True

        def wait_production_collector(self, label, not_before=None, mapped=False, young=False):
            self.admit(COLLECTOR_WINDOW_SECONDS)
            end = time.monotonic()+COLLECTOR_WINDOW_SECONDS
            previous_version = None
            while True:
                value = self.pg(label)
                state = value['state'];now = oracle.time_ns(value['pg_now'])
                if previous_version is not None:
                    require(state['version']>=previous_version, 'collector-version-went-backwards')
                previous_version = state['version']
                usable = state['source_id'] is not None and state['last_success'] is not None and state['caught_up_through'] is not None
                usable = usable and not state['last_error'] and not state['has_more'] and state['lease_token'] is None and not state['retention_limited']
                if usable:
                    usable = 0 <= now-oracle.time_ns(state['caught_up_through']) <= 180*1_000_000_000
                if usable and not_before is not None:
                    usable = oracle.time_ns(state['last_success']) >= oracle.time_ns(not_before)
                if usable and young:
                    usable = state['last_attempt'] is not None and 0 <= now-oracle.time_ns(state['last_attempt']) <= 10*1_000_000_000
                if usable and mapped:
                    usable = oracle.mapped_events(value,self.trace)
                if usable:
                    self.private_json(label+'-successful-private-snapshot',value)
                    return value
                require(time.monotonic()<end, 'production-collector-window-not-observed')
                time.sleep(1)

        def make_canaries(self):
            for kind in ['permanent','connection','rate','quota']:
                marker = os.urandom(12).hex()
                self.canaries[kind] = {'marker':marker,'recipient':'t110-'+kind+'-'+marker+'@controlled.invalid',
                    'message_id':'<t110-'+kind+'-'+marker+'@nan.hlong.wang>',
                    'subject':'ANAS T110 '+kind+' '+marker,'body':'Controlled outbound results '+kind+' '+marker+'\n'}
            self.private_json('four-owned-canaries',self.canaries)

        def first_effects(self):
            self.admit(base.CASE_BUDGET_SECONDS)
            began = time.monotonic()
            self.healthy();self.queue_empty()
            native_before = self.dms()
            binary = self.secret/'actual-native-observer.elf'
            self.docker('actual-native-observer-ELF','cp',native_before['Id']+':/usr/local/bin/anas-mail-dms',binary,timeout=30)
            binary.chmod(0o600)
            require(base.digest(binary)=='3a8a6bc0f8eb8cb3bb6959b7d1883bbcdc84c181bb75ca3d868125b4a05da5ab' and self.dms()['Id']==native_before['Id'],'actual-schema32-native-observer-ELF-differs')
            self.summary['checks']['actual_schema32_DMS_ELF'] = True
            who = self.f.public(self.state['browser'],'mail','/api/me')
            self.private_json('initial-authorized-person',who)
            require(who.get('status')==200 and isinstance(who.get('body'),dict) and isinstance(who['body'].get('username'),str) and who['body']['username'], 'initial-real-administrator-identity-unavailable')
            self.expected_username = who['body']['username']
            self.collector_baseline = self.wait_production_collector('initial-production-collector')
            self.start_management('before-send');self.snapshot_original()
            self.prepare_native();self.configure();self.begin_native()
            self.make_canaries()
            # Read the actual selected transport's expanded timers. No postconf write exists here.
            self.native_timers = self.timers('native-retry-parameters-before-send')
            self.summary['checks']['actual_native_retry_policy'] = {
                'unchanged_read_only_parameters':True,'full_observation_timeout_seconds':4800,
                'guaranteed_completion_by_timeout':False,
                'cached_temporary_records_are_not_reported_rate_or_quota':True}
            self.start_controlled_peer('permanent-only')
            self.submit('permanent');self.wait_native('permanent','permanent-rejection',60)
            self.read_permanent_DSN();self.queue_empty(wait=15)
            self.peer_records(terminal=True);self.peer['terminal_expected']=True;self.stop_peers()
            raw = self.docker('controlled-listener-normally-absent','exec','-i',self.dms()['Id'],'python3','-c',oracle.LISTENER_ABSENT,
                stdin=json.dumps({'ip':self.peer_ip}).encode(),timeout=8)
            require(json.loads(raw)=={'exact_controlled_port_unbound':True,'listener_started':False}, 'controlled-listener-absence-not-proved')
            self.submit('connection');self.wait_native('connection','connection-failed',60);self.read_deferred_original()
            self.start_controlled_peer('natural-retries')
            self.submit('rate');self.submit('quota')
            self.close_management()
            require(len(self.submissions)==4 and all(x['initial_submissions']==1 for x in self.submissions.values()), 'four-independent-native-initial-submissions-required')
            self.summary['checks']['four_canaries_each_once'] = True
            self.summary['first_effects_elapsed_seconds'] = round(time.monotonic()-began,3)

        def natural_results(self):
            self.admit(NATURAL_WINDOW_SECONDS)
            began = time.monotonic();end = began+NATURAL_WINDOW_SECONDS
            self.private_json('natural-observation-window',{'started_at':stamp(),'timeout_seconds':4800,
                'native_timer_values':self.native_timers,'schedule_completion_guarantee':False,
                'no_forced_queue_operation':True,'initial_submissions':self.submissions})
            while True:
                trace = self.observe_native('natural-retry')
                events = self.peer_records()
                terminal = len(trace['removed'])==4 and all(len(trace['removed'].get(k,[]))==1 for k in self.canaries)
                if terminal:
                    oracle.check_incarnations(trace,self.submissions,terminal=True)
                    self.peer_records(terminal=True)
                    require(not self.queue_snapshot('natural-terminal-native-queue'), 'owned-native-items-still-queued')
                    self.peer['terminal_expected']=True
                    break
                if time.monotonic()>=end:
                    self.queue_snapshot('natural-observation-timeout-native-queue')
                    self.summary.update(natural_observation_timed_out=True,
                        pending_native_result_is_not_proof_of_loss=True,owner_inspection_required=True)
                    raise CaseFailure('natural-observation-timeout-uncompleted-results')
                time.sleep(min(10,max(0,end-time.monotonic())))
            require(time.monotonic()-began<=NATURAL_WINDOW_SECONDS, 'natural-observation-window-overrun')
            require(self.timers('native-retry-parameters-after-natural')==self.native_timers, 'native-retry-policy-changed')
            self.private_json('actual-original-native-result-trace',trace)
            self.private_json('actual-natural-result-observation',{'elapsed_seconds':round(time.monotonic()-began,3),
                'each_original_queue_id_preserved':True,'exactly_four_initial_submissions':True,
                'forced_queue_operations':0,'client_resubmissions':0,
                'all_three_temporary_items_native_sent_and_removed':True,'permanent_item_native_bounced_and_removed':True})
            self.summary['checks']['natural_native_retry_and_terminal_results'] = {
                'elapsed_seconds':round(time.monotonic()-began,3),'same_original_qids':True,
                'three_final_native_upstream_acceptances':True,'one_permanent_rejection_and_DSN':True,
                'each_reported451_once':True,'same_received_bytes_on_reported_retry':True,
                'extra_actual_cached_temporary_records_retained':True,'postfix_only_retry_owner':True}
            self.events_finished_at = stamp()
            self.before_restore_metadata = self.observer_metadata('before-restore')

        def publish_request(self, directory, name, value):
            target = directory/(name+'.json')
            raw = (json.dumps(value,ensure_ascii=False,indent=2)+'\n').encode()
            log.write_bytes(target,raw)
            return target

        def wait_response(self, directory, name, seconds):
            self.admit(seconds)
            target = directory/(name+'.json');end = time.monotonic()+seconds
            while not target.exists():
                require(time.monotonic()<end, 'fixed-browser-handoff-timeout')
                time.sleep(.25)
            require(time.monotonic()<=end, 'fixed-browser-handoff-timeout')
            return self.read_private_result(target)

        def actual_UI(self, phase, restored=False):
            require(phase in ['before-original-restore','after-original-restore'], 'fixed-browser-phase')
            directory = self.secret/('browser-'+phase);directory.mkdir(mode=0o700);os.chmod(directory,0o700)
            nonce = os.urandom(16).hex();requested_at = stamp()
            common = {'test_case':TEST_CASE,'phase':phase,'nonce':nonce,'vm_id':self.a.expected_vm_id,
                'requested_at':requested_at,'expected_username':self.expected_username,
                'expected_mailbox_id':self.initial_credential['mailbox_id'],
                'expected_default_address':self.initial_credential['default_address']}
            self.publish_request(directory,'capture-request',dict(common,
                schema='anas.mail-T110-fixed-browser-capture-request/v1',capture_sha256=CAPTURE_SHA256,
                maximum_owner_seconds=190,normal_browser_cleanup_seconds=30))
            response = self.wait_response(directory,'capture-response',190)
            require(set(response)=={'schema','phase','nonce','vm_id','capture_sha256','result','browser'}, 'capture-response-shape')
            require(response['schema']=='anas.mail-T110-fixed-browser-capture-response/v1' and all(response[k]==common[k] for k in ['phase','nonce','vm_id']) and response['capture_sha256']==CAPTURE_SHA256, 'capture-response-binding')
            result = response['result'];browser = response['browser']
            require(result.get('schema')=='anas.mail-outbound-results-admin-capture/v1' and result.get('test_case')==TEST_CASE and result.get('success') is True and result.get('only_actual_Mail_session_cookie_retained') is True, 'normal-fresh-capture-failed')
            require(result.get('native_or_Roundcube_capture') is False and result.get('source_configuration_changed') is False, 'capture-scope-differs')
            audit = result.get('audit',{})
            require(all(audit.get(k)==0 for k in ['outside_attempts_blocked','non_authentication_write_attempts_blocked','source_status_requests','source_poll_or_notification_requests']) and audit.get('password_outside_IAM') is False and audit.get('password_in_console') is False, 'normal-login-audit-failed')
            require(browser.get('schema')=='anas.mail-outbound-results-admin-private/v1' and browser.get('provider')=='llng', 'fresh-browser-private-schema')
            require(oracle.time_ns(browser['captured_at'])>=oracle.time_ns(requested_at), 'pre-wait-browser-reuse-forbidden')
            require(browser['origins']=={k:self.state['browser']['origins'][k] for k in ['portal','iam','mail']} and browser['ca_pem']==self.state['browser']['ca_pem'] and browser['leaf_pem']==self.state['browser']['leaf_pem'], 'fresh-browser-real-TLS-or-origin-differs')
            require(len(browser['cookies'])==1 and browser['cookies'][0]['name']=='__Host-anas-mail-session', 'fresh-Mail-only-cookie-required')
            # A normal tick, never a direct DMS observer or collector notification, opens a young stable PG window.
            before = self.wait_production_collector('collector-'+phase,not_before=browser['captured_at'],mapped=True,young=True)
            if restored:
                self.assert_restored_pipeline(before)
            request = dict(common,schema='anas.mail-outbound-results-observer-input/v1',browser=browser)
            self.publish_request(directory,'observer-request',{'schema':'anas.mail-T110-fixed-DOM-request/v1',
                'phase':phase,'nonce':nonce,'vm_id':self.a.expected_vm_id,'observer_sha256':DOM_OBSERVER_SHA256,
                'maximum_owner_seconds':95,'input':request})
            response = self.wait_response(directory,'observer-response',95)
            after = self.pg('after-'+phase+'-actual-dom')
            require(set(response)=={'schema','phase','nonce','vm_id','observer_sha256','result','actual_response','actual_dom','expected_dom','browser_environment','actual_admin_preflight'}, 'actual-DOM-response-shape')
            require(response['schema']=='anas.mail-T110-fixed-DOM-response/v1' and all(response[k]==common[k] for k in ['phase','nonce','vm_id']) and response['observer_sha256']==DOM_OBSERVER_SHA256, 'actual-DOM-response-binding')
            result = response['result']
            require(result.get('schema')=='anas.mail-outbound-results-actual-observer/v1' and result.get('test_case')==TEST_CASE and result.get('script_sha256')==DOM_OBSERVER_SHA256 and all(result.get(k)==common[k] for k in ['phase','nonce','vm_id']), 'actual-DOM-script-and-stage-binding')
            require(result.get('passed') is True and result.get('same_response_exact20_DOM_rows') is True and result.get('true_admin_and_expected_mailbox') is True and result.get('actual_setup_asset_matches_final_source') is True, 'actual-API-DOM-observer-failed')
            actual = response['actual_response']
            require(actual['status']==200 and actual['url']=='https://mail.nan.hlong.wang:10000/api/setup/outbound-results' and isinstance(actual['raw'],str), 'actual-API-response-identity')
            api = json.loads(actual['raw'],object_pairs_hook=unique_object)
            counts = oracle.compare_api(api,before,after)
            require(response['actual_dom']==response['expected_dom'] and len(response['actual_dom'])==20, 'same-response-exact20-DOM-rows')
            rows = {x['field']:x for x in response['actual_dom']}
            require(len(rows)==20 and all(rows[k]['value']==str(v) for k,v in counts.items()), 'actual-DOM-record-counts')
            require(rows['quota_remaining']['value']==rows['quota_reset_at']['value']=='Unknown', 'actual-DOM-account-quota-must-be-unknown')
            require(response['browser_environment']==result['browser_environment'], 'actual-browser-timezone-evidence')
            audit = result['audit']
            require(audit['actual_result_POSTs']==audit['explicit_button_clicks']==1 and all(audit[k]==0 for k in ['external_attempts_blocked','unexpected_API_blocked','other_writes_blocked','source_poll_or_notification_requests']), 'actual-DOM-request-scope')
            require(oracle.mapped_events(before,self.trace) and oracle.mapped_events(after,self.trace), 'actual-native-records-not-in-API-window')
            self.summary['checks'].setdefault('actual_API_DOM_private_PG_windows',[]).append({
                'phase':phase,'fresh_normal_admin_capture':True,'exact20_labels_and_values':True,
                'same_render_response':True,'same_private_PG_version_before_after':True,
                'current_native_records_independently_mapped':True,'quota_balance_reset_unknown':True,
                'actual_result_POSTs':1,'record_counts':counts})
            if not restored:
                self.before_restore_pg = after
                self.before_restore_metadata = self.observer_metadata('before-final-restore')

        def restore_original(self):
            if self.restored:return
            require(not self.indeterminate and not self.submission_indeterminate and not self.management_stop_indeterminate and not self.summary.get('peer_stop_outcome_unknown'), 'unknown-effect-needs-owner-inspection-before-restore')
            self.queue_empty(wait=15);self.stop_peers()
            self.restore_started = True
            self.cleaning = True
            began = time.monotonic()
            self.close_management();self.start_management('before-restore')
            # Never reuse the pre4800s temporary TLS certificate or its session.
            mutation = {'operation':'unset'} if self.original_secret_state=='unset' else {'operation':'set','value':self.original_secret}
            self.save_config(self.original['config'],mutation);self.apply('T110-restore-original')
            after,_ = self.read_config()
            require(after['config']==self.original['config'], 'original-public-config-representation-not-restored')
            field = next(x for x in after['fields'] if x['path']=='mail.outbound_passwords')
            require(field['sensitive_state']==self.original_secret_state, 'original-managed-Secret-state-not-restored')
            if self.original_secret_state=='set':
                secret = self.core('check-restored-managed-input','config','secret','get','MAIL_OUTBOUND_PASSWORDS','-w',self.f.workspace,'--json')
                require(secret['value']==self.original_secret, 'original-managed-Secret-bytes-differ')
            self.queue_empty();self.healthy();self.restored = True
            self.restore_finished_at = stamp()
            self.summary['checks']['exact_original_public_and_Secret_state_restored'] = True
            self.summary['checks']['healthy_after'] = True
            self.summary['restore_effects_elapsed_seconds'] = round(time.monotonic()-began,3)
            self.close_management()

        def assert_restored_pipeline(self, current):
            require(self.restored, 'pipeline-check-before-normal-restore')
            before = self.before_restore_pg
            for key in ['source_id','segment_id','source_started_key']:
                require(current['state'][key]==before['state'][key], 'observer-persistent-identity-changed-on-normal-restore')
            require(current['state']['gap_reason'] in ['observer-restarted','multiple-gaps'], 'normal-restart-gap-not-reported')
            require(current['state']['version']>before['state']['version'], 'production-collector-did-not-advance-after-restore')
            nowrows = {(x['source_id'],x['segment_id'],x['byte_offset']):x for x in current['events']}
            for row in before['events']:
                key = (row['source_id'],row['segment_id'],row['byte_offset'])
                require(nowrows.get(key)==row, 'stored-native-event-rewritten-or-lost-across-normal-restore')
            require(len(nowrows)==len(current['events']), 'native-events-duplicated-on-normal-restore')
            self.summary['checks']['normal_restore_persistent_events_and_identity'] = {
                'same_source_segment_and_start':True,'old_safe_event_rows_exactly_preserved':True,
                'old_unique_keys_not_counted_twice':True,'explicit_restart_gap':True,
                'normal_collector_new_version':True,'cold_restore_not_claimed':True}

        def post_restore_log(self):
            current = self.native_identity()
            require(current['Id']!=self.runtime_identity['Id'] and current['Image']==self.runtime_identity['Image'] and current['native_log_bind']==self.runtime_identity['native_log_bind'], 'normal-restore-native-incarnation-or-bind-differs')
            # No mode exception during runtime or the restore boundary: previous startup already established0640.
            self.native = self.read_native('after-normal-restore',self.native)
            self.runtime_identity = current
            metadata = self.observer_metadata('after-normal-restore')
            for key in ['source_id','segment_id','started_at','signing_key','file_id']:
                require(metadata[key]==self.before_restore_metadata[key], 'private-observer-identity-or-key-changed-on-normal-restore')
            self.summary['checks']['private_native_reader_identity_survived_normal_restore'] = True

        def execute(self):
            failure = None;began = time.monotonic()
            try:
                # Caller has already admitted initial310 + complete case10890 + normal close1945.
                self.admit(CASE_SECONDS-base.CLEANUP_RESERVE_SECONDS-base.OWNER_RESERVE_SECONDS)
                self.first_effects()
                self.natural_results()
                self.actual_UI('before-original-restore')
                self.restore_original()
                self.post_restore_log()
                self.actual_UI('after-original-restore',restored=True)
                self.summary['checks']['pipeline_complete'] = True
            except BaseException as error:
                failure = error
                safe = (CaseFailure,base.GateError,self.h.GateError,log.ObservationError,oracle.EvidenceError)
                self.summary['failure'] = str(error) if isinstance(error,safe) else type(error).__name__
            finally:
                self.cleaning = True
                cleanup_started = time.monotonic()
                try:
                    unknown = self.indeterminate or self.submission_indeterminate or self.management_stop_indeterminate or self.summary.get('peer_stop_outcome_unknown')
                    if unknown:
                        self.summary.update(owner_inspection_required=True,transaction_cleanup_deferred_to_owner=True)
                    elif self.changed and self.original and not self.restored:
                        if self.restore_started:
                            self.summary.update(owner_inspection_required=True,failed_restore_not_replayed=True)
                        else:
                            # The same original empty-queue guard applies even when observation timed out.
                            # A nonempty queue remains under its current route; no flush/delete/route switch.
                            self.queue_empty(wait=15)
                            self.restore_original()
                    if not unknown and self.restored:
                        self.queue_empty();self.healthy()
                        self.summary['checks']['healthy_after'] = True
                    if not unknown:
                        self.queue_empty(wait=15);self.stop_peers()
                except BaseException as error:
                    failure = failure or error
                    self.summary.update(owner_inspection_required=True)
                    self.summary['cleanup_failure'] = str(error) if isinstance(error,(CaseFailure,base.GateError,self.h.GateError,log.ObservationError,oracle.EvidenceError)) else type(error).__name__
                try:
                    self.close_management()
                except BaseException as error:
                    failure = failure or error
                    self.summary.update(owner_inspection_required=True,daemon_cleanup_failure=type(error).__name__)
                if not failure and (self.summary.get('owner_inspection_required') or not self.restored or self.peer is not None):
                    failure = CaseFailure('case-final-ownership-or-restore-incomplete')
                self.summary['cleanup_elapsed_seconds'] = round(time.monotonic()-cleanup_started,3)
                self.summary['elapsed_seconds'] = round(time.monotonic()-began,3)
                self.summary['credential_values_or_hashes_emitted'] = False
                self.summary['new_tests_or_scenarios_replayed'] = False
                self.summary['passed'] = failure is None
                self.summary.setdefault('owner_inspection_required',False)
                self.private_json('current-state',self.state)
                self.private_json('original-native-submission-identities-final',self.submissions)
                base.put(self.a.output/'summary.json',self.summary)
            print(json.dumps(self.summary),flush=True)
            return 0 if self.summary['passed'] else 1
    return Run


def read_public_file(path, bound=1024*1024):
    path = Path(path)
    require(path.is_absolute() and path.resolve()==path and not any(x.is_symlink() for x in [path,*path.parents]), 'canonical-frozen-input-required')
    fd = os.open(path,os.O_RDONLY|os.O_NOFOLLOW|os.O_CLOEXEC|os.O_NONBLOCK)
    with os.fdopen(fd,'rb') as source:
        before=os.fstat(source.fileno());require(stat.S_ISREG(before.st_mode) and before.st_nlink==1 and before.st_size<=bound,'frozen-input-file-layout')
        raw=source.read(bound+1);after=os.fstat(source.fileno())
    require(len(raw)<=bound and (before.st_dev,before.st_ino,before.st_size,before.st_mtime_ns)==(after.st_dev,after.st_ino,after.st_size,after.st_mtime_ns),'frozen-input-changed')
    return raw


def load_module(path, label):
    spec=importlib.util.spec_from_file_location(label,path)
    value=importlib.util.module_from_spec(spec);sys.modules[label]=value;spec.loader.exec_module(value)
    return value


def main():
    os.umask(0o077)
    parser=argparse.ArgumentParser(description=__doc__)
    for name in ['fixture','state','output','helper','anasd','core-primitives','log-primitives','oracle','observation-peer','admin-capture','dom-observer','product-manifest','owner-contract']:
        parser.add_argument('--'+name,type=Path,required=True)
    for name in ['fixture-sha256','expected-vm-id','hard-deadline-utc','owner-contract-sha256']:
        parser.add_argument('--'+name,required=True)
    args=parser.parse_args()
    try:
        require(FINAL_INPUTS_FROZEN,'T110-final-owner-inputs-not-frozen')
        require(re.fullmatch(r'anas-mail-lab-[a-f0-9]{12}',args.expected_vm_id),'explicit-isolated-VM-required')
        inputs=Path('/opt/anas-mail-formal-'+args.expected_vm_id.removeprefix('anas-mail-lab-'))
        deps={'core_primitives':(args.core_primitives,CORE_PRIMITIVES_SHA256),
            'log_primitives':(args.log_primitives,LOG_PRIMITIVES_SHA256),'oracle':(args.oracle,ORACLE_SHA256),
            'peer':(args.observation_peer,PEER_SHA256),'capture':(args.admin_capture,CAPTURE_SHA256),
            'observer':(args.dom_observer,DOM_OBSERVER_SHA256),
            'protocol_helper':(args.helper,'b00863af49e51a818ceea5df2474528de3fed478143d265adcfd8f3536b8d425')}
        sources={}
        for key,(path,wanted) in deps.items():
            require(path.is_relative_to(inputs),'source-outside-owned-formal-inputs')
            raw=read_public_file(path);require(hashlib.sha256(raw).hexdigest()==wanted,'frozen-source-pin-differs')
            sources[key]=raw
        require(args.product_manifest.is_relative_to(inputs),'product-manifest-outside-formal-inputs')
        raw=read_public_file(args.product_manifest)
        require(hashlib.sha256(raw).hexdigest()==PRODUCT_MANIFEST_SHA256,'schema32-product-manifest-differs')
        products=json.loads(raw,object_pairs_hook=unique_object)
        require(products.get('schema_version')==32,'schema32-products-required')
        require(re.fullmatch(r'[a-f0-9]{64}',args.owner_contract_sha256),'frozen-owner-contract-pin-required')
        require(args.owner_contract.is_relative_to(inputs),'owner-contract-outside-formal-inputs')
        raw=read_public_file(args.owner_contract)
        require(hashlib.sha256(raw).hexdigest()==args.owner_contract_sha256,'owner-contract-changed')
        contract=json.loads(raw,object_pairs_hook=unique_object)
        require(set(contract)=={'schema','test_case','vm_id','hard_deadline_utc','fixture_sha256','runner_sha256','product_manifest_sha256','public_pack_sha256','dependencies','admission','handoff'},'owner-contract-fields')
        require(contract['schema']=='anas.mail-T110-owner-inputs/v1' and contract['test_case']==TEST_CASE,'owner-contract-schema')
        require(contract['vm_id']==args.expected_vm_id and contract['hard_deadline_utc']==args.hard_deadline_utc and contract['fixture_sha256']==args.fixture_sha256,'owner-contract-identity-or-deadline')
        require(contract['runner_sha256']==hashlib.sha256(read_public_file(Path(__file__).resolve())).hexdigest(),'owner-runner-pin')
        require(contract['product_manifest_sha256']==PRODUCT_MANIFEST_SHA256 and contract['public_pack_sha256']==PUBLIC_PACK_SHA256,'owner-product-inputs')
        require(contract['dependencies']=={key:sha for key,(_,sha) in deps.items()},'owner-dependency-pins')
        require(contract['admission']=={'case_seconds':10990,'full_remaining_before_fresh_capture_seconds':13245,'initial_capture_seconds':310,'normal_close_seconds':1945,'natural_observation_seconds':4800,'post_release_seconds':450},'owner-full-admission-contract')
        require(contract['handoff']=={'phases':['before-original-restore','after-original-restore'],'normal_capture_seconds':190,'actual_observer_seconds':95,'actual_observer_process_seconds':45,'actual_observer_cleanup_seconds':30,'actual_observer_return_seconds':20,'normal_capture_cleanup_seconds':30,'fixed_private_nonce_files_only':True},'owner-fixed-browser-contract')
        base=load_module(args.core_primitives,'t110_frozen_core_primitives')
        log=load_module(args.log_primitives,'t110_frozen_log_primitives')
        oracle=load_module(args.oracle,'t110_actual_native_oracle')
        return build_runner(base,log,oracle,sources['peer'].decode())(args).execute()
    except BaseException as error:
        print(json.dumps({'test_case':TEST_CASE,'passed':False,'phase':'input-or-owned-runner-construction','error_type':type(error).__name__}),flush=True)
        return 1


if __name__=='__main__':
    sys.exit(main())
