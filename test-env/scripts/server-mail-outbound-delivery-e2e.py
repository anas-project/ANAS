#!/usr/bin/env python3
# TEST_CASES: MAILMOD-T-118
"""Three separately admitted real native-delivery scenarios, never an old case replay.

Every product/runtime input is frozen before sole-owner execution. This candidate
is deliberately non-executable until exact schema35 products and owner contracts
are reviewed. Import performs no IO. No postqueue scheduling, SQL mutation, direct
collector calls, fabricated credentials, response interception or native log write.
"""
import argparse,base64,copy,datetime as dt,email,email.policy,hashlib,http.cookiejar
import importlib.util,ipaddress,json,os,re,signal,stat,subprocess,sys,time
from pathlib import Path

TEST_CASE='MAILMOD-T-118'
FINAL_INPUTS_FROZEN = False
PRODUCT_MANIFEST_SHA256='d46a97123670ddfb76eefff52f8b02497304df3336f17cd15f28ab00ac116566'
PUBLIC_PACK_SHA256='fd65b99066ff2f507258595703bc106f16b8e466a212be5b7f784ffb75774743'
DMS_SHA256='58b516107dcb31fcc9f3b5256b63c59c8ca11669ae1f14af52f5bde59ed24d63'
CORE_PRIMITIVES_SHA256='a7f8958c86ea588eae1169f2e722ed6cbf2b0e75770e9f3e568a5722838e0d9b'
NATIVE_READ_PRIMITIVES_SHA256='09bde9e86d828e4d1f9bd983d2a974b04159c5c09f6fefb2101a364c5bdb07b9'
LOG_PRIMITIVES_SHA256='77bb314c7e46dd125078a9589acc555aa046880ad6990efd8b97e2e90d4ea330'
ORACLE_SHA256='85c58236883caf3703e592cd50b676f79a1f25a52443b0d9a11ceb5857cbee98'
PEER_SHA256='3f746dbd8afd3ca6f272e872ed29a99ed60a3aae900a60b3899b9b1e0f57181d'
CAPTURE_SHA256='fcd9a30cefb915319e4f44602887cc053f50771b6f719e55ecfb084ff4857f07'
DOM_OBSERVER_SHA256='bdddb60dc71c6f28ffb66ef5dfa4807e7ccb3757f80539115a0da3156657f19c'
ASSET_SHA256={'outbound-delivery.js':'f5adfb6767af56fdf5c2ce113bd105781dabd5f59f034e6117780bb2eca480fd','outbound-delivery-words.js':'3ea2d12c9f50d6b40a17b7a6ad228ceae6c8fd9fd4c663bb8fcb2cfffa015a30'}
PROTOCOL_HELPER_SHA256='b00863af49e51a818ceea5df2474528de3fed478143d265adcfd8f3536b8d425'
BROWSER_TOOLS_SHA256='ed304e3d41dea4c852f0717017ad4d67f7821376bd3b699fca530bfe10779abe'
BROWSER_TOOLS_MANIFEST_SHA256='b0c24b9c4c520a7c04400b8d8f8ae5524c4bb4d0b5c65f0fe315f6d4b1e94d92'
BROWSER_TOOL_TOTAL_NS=30_000_000_000
OWNER_CLOSE_SECONDS=1945
NATURAL_WINDOW_SECONDS=4800
COLLECTOR_WINDOW_SECONDS=180
MAX_OBSERVER_FILE=1024*1024
BUDGETS={
 'native-facts-and-access':{'case':11410,'full':13665,'extra':1960},
 'restart-unknown':{'case':11405,'full':13660,'extra':1955},
 'unread-after-restart':{'case':10835,'full':13090,'extra':1385},
}
PHASES={
 'native-facts-and-access':[('owner-final','owner','allowed',True),('peer-denied','peer','foreign-denied',True),('admin-denied','admin','foreign-denied',True),('owner-disabled','owner','disabled-denied',False)],
 'restart-unknown':[('owner-pending','owner','allowed',True),('owner-after-restart','owner','allowed',True),('owner-final','owner','allowed',True)],
 'unread-after-restart':[('owner-final','owner','allowed',True)],
}

class CaseFailure(RuntimeError):pass
def require(value,reason):
 if not value:raise CaseFailure(reason)
def stamp():return dt.datetime.now(dt.timezone.utc).isoformat()
def unique_object(pairs):
 value={}
 for k,v in pairs:require(k not in value,'duplicate-JSON-key');value[k]=v
 return value

def build_runner(base,log,native_read,oracle,peer_source):
    class Run(base.Run):
        def __init__(self,args):
            super().__init__(args)
            require(self.f.config['provider']=='llng','normal-owned-LLNG-required')
            require(args.subcase in BUDGETS and re.fullmatch(r't118-[abc]-r[1-9][0-9]*',args.output.name),'fixed-T118-subcase-output')
            require(args.output.name.split('-')[1]=={'native-facts-and-access':'a','restart-unknown':'b','unread-after-restart':'c'}[args.subcase],'subcase-output-disagrees')
            self.subcase=args.subcase;self.budget=BUDGETS[args.subcase]
            self.browser_tools=args.browser_tools;self.tool_initial_used_ns=self.browser_tools['initial_used_ns'];self.tool_used_ns=self.tool_initial_used_ns;self.tool_gate_index=1
            self.submissions={};self.messages={};self.peer_history=[];self.normal_management=[]
            self.normal_capture_count=0;self.runtime_identity=None;self.original_native=None;self.native=None
            self.native_sequence=0;self.snapshot_sequence=0;self.peer_read_sequence=0;self.handoff_sequence=0
            self.submission_indeterminate=False;self.management_stop_indeterminate=False;self.restore_started=False;self.restored=False
            self.initial_credential=copy.deepcopy(self.state['credential']);self.browsers={};self.directory_original=None;self.directory_disabled=False;self.directory_unknown=False
            self.case_nonce=os.urandom(12).hex();self.owner_anchor=self.state['before']['mail']['session']['owner_anchor']
            self.expected_username='nan_mail_user';self.target_mailbox=self.initial_credential['mailbox_id']
            require(oracle.UUID.fullmatch(self.owner_anchor) and oracle.UUID.fullmatch(self.target_mailbox),'actual-native-person-or-mailbox-missing')
            require(self.state['before']['mail']['mailbox']['owner_anchor']==self.owner_anchor,'native-owner-anchor-differs')
            self.summary.update(schema='anas.mail-native-outbound-delivery-acceptance/v1',test_case=TEST_CASE,requirements=['MAILMOD-R-074'],subcase=self.subcase,
                complete_case_admission_seconds=self.budget['case'],complete_owner_admission_seconds=self.budget['full'],schema_version=35,
                product_manifest_sha256=PRODUCT_MANIFEST_SHA256,public_pack_sha256=PUBLIC_PACK_SHA256,natural_observation_timeout_seconds=4800,
                natural_window_is_completion_guarantee=False,whole_T118_passed=None,whole_R074_passed=None,
                boundary='Only this named actual native/API/UI subcase. All three independent fresh-scope subcases must complete before T118 PASS. Upstream acceptance is not inbox arrival. No public Cloudflare delivery, schema36 canary, true transfer, controlled qid reuse, commit-response-loss injection or cold recovery is claimed.',
                not_executed_conditions=['real-reassignment-awaits-normal-R068-producer','native-qid-reuse-not-forced','actual-database-commit-response-loss-not-injected','arbitrary-native-log-gap-not-injected','schema35-cold-restore-not-in-this-case'],
                old_T098_T105_T110_case_executed=False)

        def admit(self,seconds):
            base.Run.admit(self,seconds+OWNER_CLOSE_SECONDS)

        def phase(self,*a,**k):raise CaseFailure('old-matrix-workflow-forbidden')
        def retry_exact_deferred(self,*a,**k):raise CaseFailure('queue-scheduling-forbidden')

        def private_json(self, name, value):
            require(re.fullmatch(r'[a-z0-9-]+', name), 'private-evidence-name')
            base.put(self.secret/(name+'.json'), value)

        def read_private_result(self, path, limit=MAX_OBSERVER_FILE):
            raw, meta = log.read_regular(path, limit=limit)
            require(meta['mode'] == 0o600, 'private-result-mode')
            value = json.loads(raw, object_pairs_hook=unique_object)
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
            self.apply('T118-controlled-starttls')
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
            self.save_config(self.original['config'],mutation);self.apply('T118-restore-original')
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


        def capture_native_after_apply(self):
            require(self.normal_capture_count < 2, 'normal-native-capture-count-exceeded')
            self.normal_capture_count += 1
            # The inherited producer performs signed Go start, anonymous RC begin,
            # actual handoff/redeem, IMAP/SMTP and the original identity assertions.
            # This is proactive stage setup, never recovery from a failed refresh.
            return base.Run.capture_native_after_apply(self)

        def proactive_native_capture(self, label):
            require(label in ['before-DSN-probes','after-official-native-restart']
                    and self.native_capture_pending is None and not self.cleaning,
                    'normal-native-capture-stage')
            self.native_capture_pending = label
            self.refresh()

        def pg(self, label):
            self.snapshot_sequence += 1
            name = f'postgres-{self.snapshot_sequence:04d}-'+label
            database = self.f.config['mail_db']
            require(re.fullmatch(r'[a-z][a-z0-9_]{0,62}',database), 'exact-Mail-database-name')
            row = self.f.inspect('postgres')
            identity = {k:row[k] for k in ['Id','Image','Created']}
            identity['StartedAt'] = row['State']['StartedAt']
            if hasattr(self,'pg_identity'):
                require(identity == self.pg_identity, 'actual-PG-instance-changed')
            else:
                require(row['Image']==self.required_images['postgres'], 'actual-PG-image-differs')
                self.pg_identity = identity
                self.private_json('actual-postgres-instance',identity)
            _,raw = self.command(name,[self.f.docker,'exec','-i',row['Id'],
                '/bin/sh','-c','PGPASSWORD="$POSTGRES_PASSWORD" exec psql -X -qAt -w -v ON_ERROR_STOP=1 -h127.0.0.1 -U"$POSTGRES_USER" -d"$1"',
                'private-t118-read',database],oracle.SNAPSHOT_SQL.encode(),timeout=8)
            value = oracle.snapshot(json.loads(raw,object_pairs_hook=unique_object))
            if hasattr(self,'pg_started_at'):
                require(value['pg_started_at']==self.pg_started_at, 'actual-PG-start-time-changed')
            else:self.pg_started_at=value['pg_started_at']
            self.private_json(name,value)
            return value

        def wait_collector(self, label, predicate=None, not_before=None):
            self.admit(COLLECTOR_WINDOW_SECONDS)
            end=time.monotonic()+COLLECTOR_WINDOW_SECONDS
            previous=None
            while True:
                value=self.pg(label)
                if previous is not None:
                    require(value['state']['version']>=previous['state']['version'], 'delivery-cursor-version-went-backwards')
                    oracle.unchanged_history(previous,value)
                previous=value
                if oracle.current_collector(value,not_before) and (predicate is None or predicate(value)):
                    require(time.monotonic()<=end,'collector-observation-window-overrun')
                    self.private_json(label+'-observed',value)
                    return value
                require(time.monotonic()<end,'required-production-collector-window-not-observed')
                time.sleep(min(1,max(0,end-time.monotonic())))

        def timers(self,label):
            raw=self.docker(label,'exec','-i',self.dms()['Id'],'python3','-c',native_read.READ_TIMERS,timeout=30)
            value=native_read.checked_timers(json.loads(raw,object_pairs_hook=unique_object))
            value['submission_cleanup_program']=native_read.submission_cleanup_program(value)
            self.private_json(label+'-parsed',value)
            return value

        def make_messages(self):
            definitions={'native-facts-and-access':{'multi':['accepted','temporary','permanent']},
                'restart-unknown':{'before':['accepted','held']},'unread-after-restart':{'unread':['unread']}}[self.subcase]
            self.policies={}
            for kind,recipient_kinds in definitions.items():
                marker=os.urandom(12).hex()
                recipients=['t118-'+name+'-'+marker+'@controlled.invalid' for name in recipient_kinds]
                self.messages[kind]={'message_id':'<t118-'+kind+'-'+marker+'@nan.hlong.wang>',
                    'subject':'ANAS T118 '+kind+' '+marker,
                    'body':'Owned native recipient observation '+kind+' '+marker+'\n',
                    'recipients':recipients,'marker':marker}
                for name,address in zip(recipient_kinds,recipients):
                    self.policies[address]={'temporary':'temporary-once','permanent':'permanent','held':'temporary-until-restart'}.get(name,'accept')
            self.private_json('controlled-message-definitions',self.messages)
            self.private_json('declared-private-peer-policies',self.policies)

        def start_controlled_peer(self,stage):
            require(stage in ['facts','before-restart','after-restart'] and self.peer is None, 'peer-stage-or-active-instance')
            row,cert,key=self.serving_pair()
            root='/run/anas-t118-'+os.urandom(12).hex()
            policies=copy.deepcopy(self.policies)
            if stage=='after-restart':
                policies={address:('accept' if policy=='temporary-until-restart' else policy) for address,policy in policies.items()}
            data={'root':root,'host':'mailstore.nan.hlong.wang','ip':self.peer_ip,'cert':cert,'key':key,
                'sender':self.initial_credential['default_address'],'messages':self.messages,'policies':policies,
                'credentials':{'username':'t098-relay_a','password':self.passwords['relay_a']},'phase':stage}
            self.private_json('peer-'+stage+'-input',data)
            out=(self.secret/('peer-'+stage+'.stdout')).open('xb');err=(self.secret/('peer-'+stage+'.stderr')).open('xb')
            for target in [out,err]:os.fchmod(target.fileno(),0o600)
            process=subprocess.Popen([str(self.f.docker),'exec','-i',row['Id'],'python3','-u','-c',peer_source],
                stdin=subprocess.PIPE,stdout=out,stderr=err,env=self.env,start_new_session=True)
            self.peer={'process':process,'container':row,'root':root,'out':out,'err':err,
                'identity':None,'stage':stage,'events':[],'raws':{},'policies':policies}
            self.peer_history.append(self.peer)
            process.stdin.write(json.dumps(data).encode());process.stdin.close()
            end=time.monotonic()+15
            while True:
                require(process.poll() is None,'controlled-peer-exited-before-readiness')
                raw=self.peer_file('ready.json')
                if raw is not None:
                    identity=json.loads(raw,object_pairs_hook=unique_object)
                    require(set(identity)=={'pid','starttime','exe','cmdline_sha256'} and type(identity['pid']) is int and identity['pid']>1,'peer-birth-identity-shape')
                    self.peer['identity']=identity
                    self.private_json('peer-'+stage+'-identity',{'container_id':row['Id'],'image':row['Image'],'root':root,'identity':identity})
                    break
                require(time.monotonic()<end,'controlled-peer-readiness-timeout');time.sleep(.2)

        def peer_file(self,name,peer=None):
            peer=peer or self.peer
            require(peer is not None and self.dms()['Id']==peer['container']['Id'],'peer-exact-container-differs')
            self.peer_read_sequence+=1
            raw=self.docker('peer-read-'+str(self.peer_read_sequence),'exec','-i',peer['container']['Id'],'python3','-c',oracle.READ_PEER_FILE,
                stdin=json.dumps({'root':peer['root'],'name':name}).encode(),timeout=8)
            value=json.loads(raw,object_pairs_hook=unique_object)
            if value.get('exists') is False:return None
            require(value.get('exists') is True and value.get('mode')==0o600,'peer-private-read-layout')
            blob=base64.b64decode(value['base64'],validate=True)
            require(len(blob)==value['read_bytes'],'peer-private-byte-count')
            return blob

        def check_message(self,blob,kind):
            require(0<len(blob)<131072,'actual-MIME-bound')
            message=email.message_from_bytes(blob,policy=email.policy.default);item=self.messages[kind]
            for header,value in {'From':self.initial_credential['default_address'],'To':', '.join(item['recipients']),
                                 'Subject':item['subject'],'Message-ID':item['message_id']}.items():
                require(message.get_all(header)==[value],'actual-MIME-header-differs')
            plain=message.get_body(preferencelist=('plain',))
            require(plain is not None and plain.get_content().replace('\r\n','\n')==item['body'],'actual-MIME-body-differs')

        def peer_records(self,peer=None):
            peer=peer or self.peer
            raw=self.peer_file('events.jsonl',peer)
            if raw is None:return []
            require(raw.endswith(b'\n'),'peer-incomplete-event-record')
            events=[json.loads(line,object_pairs_hook=unique_object) for line in raw.splitlines()]
            require(events[:len(peer['events'])]==peer['events'],'peer-event-history-changed')
            attempts={address:0 for address in peer['policies']}
            accepted={address:0 for address in peer['policies']}
            for number,event in enumerate(events,1):
                require(event.get('sequence')==number and event.get('phase')==peer['stage']
                    and event.get('event') in ['recipient-response','data-accepted'],'peer-protocol-auth-or-sequence-error')
                require(event.get('authenticated') is True and event.get('mode')=='starttls' and event.get('tls') in ['TLSv1.2','TLSv1.3']
                    and event['sender']=='<'+self.initial_credential['default_address']+'>','peer-verified-TLS-AUTH-envelope-differs')
                if event['event']=='recipient-response':
                    address=event['recipient'];require(address in attempts,'unexpected-peer-recipient')
                    attempts[address]+=1;require(event['attempt']==attempts[address],'peer-recipient-attempt-sequence')
                    policy=peer['policies'][address]
                    expected=550 if policy=='permanent' else 451 if policy=='temporary-until-restart' or policy=='temporary-once' and attempts[address]==1 else 250
                    require(event['smtp_code']==expected and event['enhanced_status']=={550:'5.1.1',451:'4.7.0',250:'2.1.5'}[expected]
                        and event['reply']=={550:'550 5.1.1 owned recipient rejected',451:'451 4.7.0 owned native retry observation',250:'250 2.1.5 recipient'}[expected]
                        and event['DATA_received'] is False,'actual-peer-RCPT-result-differs')
                else:
                    kind=event['kind'];require(kind in self.messages and event['body_exact'] is True and event['saved_before_reply'] is True,'peer-MIME-binding-shape')
                    require(event['smtp_code']==250 and event['enhanced_status']=='2.0.0' and event['reply']=='250 2.0.0 controlled peer persisted','peer-DATA-result-differs')
                    require(event['recipients'] and len(set(event['recipients']))==len(event['recipients'])
                        and set(event['recipients']).issubset(self.messages[kind]['recipients']),'peer-DATA-envelope-differs')
                    for address in event['recipients']:
                        accepted[address]+=1;require(accepted[address]==1 and attempts[address]>=1,'duplicate-or-unrequested-recipient-delivery')
                    name=event['raw_file'];require(re.fullmatch(r'data-[1-9][0-9]{0,4}\.eml',name),'peer-DATA-file-shape')
                    if name not in peer['raws']:
                        blob=self.peer_file(name,peer)
                        require(blob is not None and len(blob)==event['raw_bytes'] and hashlib.sha256(blob).hexdigest()==event['raw_sha256'],'actual-received-MIME-event-binding')
                        self.check_message(blob,kind);log.write_bytes(self.secret/('peer-'+peer['stage']+'-'+name),blob);peer['raws'][name]=blob
                    else:require(len(peer['raws'][name])==event['raw_bytes'] and hashlib.sha256(peer['raws'][name]).hexdigest()==event['raw_sha256'],'peer-MIME-event-rewritten')
            peer['events']=events
            self.private_json('peer-'+peer['stage']+'-events-'+str(self.peer_read_sequence),events)
            return events

        def stop_peers(self):
            if self.peer is None:return
            peer=self.peer;process=peer['process']
            try:
                if process.poll() is None:
                    row=self.dms()
                    require(row['Id']==peer['container']['Id'] and row['Image']==peer['container']['Image'],'peer-stop-container-identity')
                    require(peer['identity'] is not None,'peer-stop-identity-unavailable')
                    self.docker('exact-controlled-peer-normal-stop','exec','-i',row['Id'],'python3','-c',base.PEER_CONTROL,
                        stdin=json.dumps(peer['identity']).encode(),timeout=15)
                    process.wait(timeout=15)
                require(process.returncode==0,'controlled-peer-normal-stop-failed')
                self.peer_records(peer)
                peer['out'].close();peer['err'].close()
                final=json.loads((self.secret/('peer-'+peer['stage']+'.stdout')).read_bytes(),object_pairs_hook=unique_object)
                require(final.get('stopped') is True and final.get('native_retry_scheduling_changed') is False
                    and not (self.secret/('peer-'+peer['stage']+'.stderr')).read_bytes(),'peer-stop-output-or-stderr-differs')
                self.private_json('peer-'+peer['stage']+'-normal-stop',{'exit_code':process.returncode,'identity':peer['identity'],'final':final})
                self.summary['checks'].setdefault('controlled_peer_normal_stops',[]).append({'stage':peer['stage'],'normal_exit':True,'threads_and_connections_closed':True})
                self.peer=None
            except BaseException:
                self.summary.update(owner_inspection_required=True,peer_stop_outcome_unknown=True)
                raise

        def actual_submission_identity(self):
            current=self.f.metadata(self.state)['mail'];credential=current['credential'];mailbox=current['mailbox'];session=current['session']
            require(session['owner_anchor']==mailbox['owner_anchor']==self.owner_anchor and mailbox['id']==self.target_mailbox
                and credential['session_id']==session['id'] and credential['mailbox_id']==mailbox['id']
                and credential['authorization_epoch']==mailbox['authorization_epoch'] and mailbox['state']=='active'
                and mailbox['revision']==mailbox['applied_revision'] and credential['revoked_at'] is None
                and credential['rotated_at'] is None and credential['session_revoked_at'] is None,'actual-current-native-authorization-differs')
            login=self.state['credential']['smtp_username']
            require(re.fullmatch(r'sub_[a-f0-9]{32}@mailboxes\.anas\.invalid',login),'actual-native-SASL-identity-shape')
            return {'owner_anchor':self.owner_anchor,'mailbox_id':self.target_mailbox,'session_id':session['id'],
                'authorization_epoch':mailbox['authorization_epoch'],'credential_id':credential['id'],'smtp_login':login.split('@')[0]}

        def submit(self,kind,unread=False):
            require(kind in self.messages and kind not in self.submissions,'second-initial-submit-forbidden')
            require(unread==(kind=='unread'),'declared-DATA-response-boundary')
            self.refresh();identity=self.actual_submission_identity();item=self.messages[kind]
            request={'credential':self.state['credential'],'transport':self.state['transport'],'message':item,'leave_DATA_response_unread':unread}
            self.private_json('submit-'+kind+'-input',request)
            self.submission_indeterminate=True
            self.summary.update(native_submission_indeterminate=True,owner_inspection_required=True)
            code,raw=self.command('one-native-OAuth-submit-'+kind,[self.f.docker,'exec','-i','--user','65532:65532',self.dms()['Id'],'python3','-c',oracle.SUBMIT_ONCE],
                stdin=json.dumps(request).encode(),timeout=45,check=False)
            value=json.loads(raw,object_pairs_hook=unique_object);self.private_json('submit-'+kind+'-actual-response',value)
            require(value.get('initial_client_submissions')==1 and value.get('commit_reply_loss_injected') is False,'native-single-submit-contract')
            if not value.get('data_started') or value.get('data_response_received') is True:
                self.submission_indeterminate=False;self.summary['native_submission_indeterminate']=False
            require(code==0 and value.get('passed') is True and value.get('auth_code')==235 and value.get('verified_submission_TLS') is True,'actual-native-submit-did-not-succeed')
            queue=None
            if unread:
                require(value.get('deliberate_DATA_response_unread') is True and value.get('DATA_bytes_sent') is True
                    and value.get('client_boundary_completed') is True and value.get('data_response_received') is False
                    and value.get('native_acceptance')=='unknown','actual-unread-DATA-boundary-not-established')
            else:
                require(value.get('data_code')==250 and value.get('data_response_received') is True,'native-DATA-acceptance-unavailable')
                match=re.fullmatch(r'2\.0\.0 Ok: queued as ([A-Za-z0-9]{5,64})',value['data_reply'])
                if match is None:self.submission_indeterminate=True
                require(match is not None,'native-accepted-queue-identity-unavailable');queue=match[1]
            require(queue is None or queue not in [x['queue_id'] for x in self.submissions.values()],'native-queue-incarnation-reused')
            blob=base64.b64decode(value['actual_message_base64'],validate=True);self.check_message(blob,kind)
            log.write_bytes(self.secret/('submitted-'+kind+'.eml'),blob)
            self.submissions[kind]=dict(item,queue_id=queue,identity=identity,sender=self.initial_credential['default_address'],
                started_at=value['started_at'],completed_at=value['completed_at'],initial_submissions=1,DATA_response_read=not unread)
            if not unread:self.summary['owner_inspection_required']=False
            self.private_json('original-native-submissions-'+str(len(self.submissions)),self.submissions)
            self.summary['checks']['actual_initial_native_submissions']=len(self.submissions)

        def observe_native(self,label):
            require(self.native_identity()==self.runtime_identity,'native-instance-changed-outside-declared-boundary')
            self.native=self.read_native(label,self.native)
            self.trace=oracle.native_trace(self.native['raw'][len(self.original_native['raw']):],self.submissions,
                                           cleanup_program=self.native_timers['submission_cleanup_program'])
            return self.trace

        def resolve_unread(self,value):
            if 'unread' not in self.submissions:return
            item=self.submissions['unread']
            if item['queue_id'] is None:
                row=oracle.bind_submission(value,item)
                if row is None:return
                require(row['queue_id'] not in [x['queue_id'] for k,x in self.submissions.items() if k!='unread'],'unread-native-queue-not-unique')
                item['queue_id']=row['queue_id']
            trace=self.observe_native('unread-proof')
            proof=oracle.mapped_facts(value,{'unread':item},{'unread':trace['unread']})
            if proof:
                self.submission_indeterminate=False;self.summary['native_submission_indeterminate']=False
                self.summary['owner_inspection_required']=False
                self.summary['checks']['DATA_reply_unread_resolved_only_by_actual_credential_birth_and_qmgr']={
                    'client_DATA_response_received':False,'database_commit_reply_loss_injected':False,
                    'actual_authorization_credential_and_native_occurrence':True,'actual_qmgr_local_acceptance':True,
                    'client_submission_count':1,'header_or_Message_ID_used_for_ownership':False,'resubmitted':False}
                self.private_json(f'unread-private-native-proof-{self.snapshot_sequence:04d}',proof)

        def initial_pending(self,value):
            self.observe_native('initial-recipient-facts')
            mapped=oracle.mapped_facts(value,self.submissions,self.trace)
            if not mapped:return False
            row=mapped['multi' if self.subcase=='native-facts-and-access' else 'before']
            recipients=sorted([x for x in value['recipients'] if x['message_id']==row['id']],key=lambda x:x['ordinal'])
            expected=['upstream-accepted','retrying','permanent-failure'] if self.subcase=='native-facts-and-access' else ['upstream-accepted','retrying']
            if [x['state'] for x in recipients]!=expected:return False
            if self.subcase=='native-facts-and-access':
                if row['bounce_created_at'] is None or len(self.trace['multi']['bounce'])!=1:return False
                require(oracle.same_time(row['bounce_created_at'],self.trace['multi']['bounce'][0]['native_at']),'permanent-native-bounce-time-differs')
            self.initial_fact_rows=copy.deepcopy(mapped)
            return True

        def actual_DSN(self,kind):
            self.refresh()
            recipient=self.messages[kind]['recipients'][-1]
            request={'credential':self.state['credential'],'transport':self.state['transport'],'message':self.messages[kind],'permanent_recipient':recipient}
            raw=self.docker('actual-permanent-DSN-readonly-PEEK','exec','-i','--user','65532:65532',self.dms()['Id'],'python3','-c',oracle.READ_PERMANENT_DSN,
                stdin=json.dumps(request).encode(),timeout=45)
            value=json.loads(raw,object_pairs_hook=unique_object);self.private_json('actual-permanent-dsn-readonly',value)
            require(value.get('TLS_verified') is True and value.get('IMAP_readonly') is True and value.get('matched') is True,'actual-permanent-DSN-not-observed')
            blob=base64.b64decode(value['actual_DSN_base64'],validate=True);log.write_bytes(self.secret/'actual-native-permanent-DSN.eml',blob)
            self.summary['checks']['actual_permanent_DSN_matches_550_recipient_and_original_MIME']=True

        def forged_DSN(self):
            self.refresh();item=self.messages['multi'];recipient=item['recipients'][-1]
            before=self.pg('before-untrusted-dsn')
            request={'credential':self.state['credential'],'transport':self.state['transport'],'original':item,
                'permanent_recipient':recipient,'marker':os.urandom(12).hex()}
            self.submission_indeterminate=True;self.summary.update(owner_inspection_required=True,native_submission_indeterminate=True)
            code,raw=self.command('one-untrusted-incoming-DSN',[self.f.docker,'exec','-i','--user','65532:65532',self.dms()['Id'],'python3','-c',oracle.FORGED_DSN_ONCE],
                stdin=json.dumps(request).encode(),timeout=45,check=False)
            value=json.loads(raw,object_pairs_hook=unique_object);self.private_json('untrusted-incoming-dsn-actual-response',value)
            if not value.get('data_started') or value.get('data_response_received') is True:
                self.submission_indeterminate=False;self.summary['native_submission_indeterminate']=False
            require(code==0 and value.get('passed') is True and value.get('data_code')==250 and value.get('TLS_verified') is True
                and value.get('authenticated_submission') is False and value.get('initial_client_submissions')==1,'untrusted-incoming-DSN-not-submitted-once')
            self.summary['owner_inspection_required']=False
            log.write_bytes(self.secret/'submitted-untrusted-DSN.eml',base64.b64decode(value['actual_message_base64'],validate=True))
            request={'credential':self.state['credential'],'transport':self.state['transport'],'message_id':value['message_id'],'permanent_recipient':recipient}
            raw=self.docker('actual-untrusted-DSN-inbox-PEEK','exec','-i','--user','65532:65532',self.dms()['Id'],'python3','-c',oracle.READ_FORGED_DSN,
                stdin=json.dumps(request).encode(),timeout=45)
            observed=json.loads(raw,object_pairs_hook=unique_object);self.private_json('untrusted-dsn-actual-inbox',observed)
            require(observed.get('matched') is True and observed.get('readonly') is True,'untrusted-DSN-not-actually-in-owned-inbox')
            log.write_bytes(self.secret/'received-untrusted-DSN.eml',base64.b64decode(observed['raw_base64'],validate=True))
            self.forged_before=before;self.forged_completed_at=stamp()
            self.summary['checks']['untrusted_DSN_is_actual_incoming_message_not_native_result']=True

        def all_peer_evidence(self,final=False):
            if self.peer is not None:self.peer_records()
            accepted={address:0 for item in self.messages.values() for address in item['recipients']}
            rcpt={address:[] for address in accepted}
            for peer in self.peer_history:
                for event in peer['events']:
                    if event['event']=='recipient-response':rcpt[event['recipient']].append(event['smtp_code'])
                    else:
                        for address in event['recipients']:accepted[address]+=1
            require(all(count<=1 for count in accepted.values()),'a-recipient-was-delivered-more-than-once')
            if final:
                for address,policy in self.policies.items():
                    require(accepted[address]==(0 if policy=='permanent' else 1),'declared-recipient-final-acceptance-count')
                    require(rcpt[address],'actual-peer-recipient-response-missing')
                    if policy=='permanent':require(rcpt[address]==[550],'native-permanent-recipient-retried')
                    if policy=='temporary-once':require(rcpt[address]==[451,250],'native-temporary-recipient-original-then-retry')
                    if policy=='temporary-until-restart':require(rcpt[address][-1]==250 and 451 in rcpt[address] and all(x==451 for x in rcpt[address][:-1]),'held-recipient-native-retry-boundary')
                    if policy=='accept':require(rcpt[address]==[250],'accepted-recipient-retried')
            return accepted

        def first_effects(self):
            self.admit(base.CASE_BUDGET_SECONDS)
            self.healthy();self.queue_empty()
            row=self.dms();binary=self.secret/'actual-native-delivery.elf'
            self.docker('actual-native-delivery-ELF','cp',row['Id']+':/usr/local/bin/anas-mail-dms',binary,timeout=30);binary.chmod(0o600)
            require(base.digest(binary)==DMS_SHA256 and self.dms()['Id']==row['Id'],'actual-schema35-DMS-ELF-differs')
            who=self.f.public(self.state['browser'],'mail','/api/me');self.private_json('initial-actual-owner',who)
            require(who.get('status')==200 and who['body'].get('username')==self.expected_username and who['body'].get('anchor')==self.owner_anchor,'initial-native-owner-is-not-owned-fixture-person')
            # C has no pre-restart submission: its first full180s collector
            # window proves the newly applied, empty runtime below. The early
            # PG read only proves that this independent owner has no old rows.
            self.collector_baseline=(self.pg('initial-empty-owner') if self.subcase=='unread-after-restart'
                else self.wait_collector('initial-production-collector'))
            require(not oracle.own_rows(self.collector_baseline,self.owner_anchor,self.target_mailbox),'fresh-scope-already-has-owner-delivery-records')
            self.start_management('before-send');self.snapshot_original();self.prepare_native();self.configure();self.begin_native();self.make_messages()
            self.native_timers=self.timers('actual-native-timers-before-send')
            if self.subcase=='unread-after-restart':
                self.refresh()
                self.queue_empty()
                self.initial_facts=self.wait_collector('actual-empty-applied-runtime',
                    lambda value: value['state']['source_id']!=self.collector_baseline['state']['source_id']
                        and not oracle.own_rows(value,self.owner_anchor,self.target_mailbox),not_before=self.native_window_start)
            else:
                self.start_controlled_peer('facts' if self.subcase=='native-facts-and-access' else 'before-restart')
                self.submit('multi' if self.subcase=='native-facts-and-access' else 'before')
                self.initial_facts=self.wait_collector('actual-first-recipient-facts',self.initial_pending)
            self.initial_source=self.initial_facts['state']['source_id']
            require(oracle.UUID.fullmatch(self.initial_source),'actual-native-source-missing')
            if self.subcase!='unread-after-restart':self.summary['checks']['native_SASL_authorization_occurrence_and_recipient_states_proved']=True
            self.close_management()

        def natural_results(self):
            self.admit(NATURAL_WINDOW_SECONDS)
            began=time.monotonic();end=began+NATURAL_WINDOW_SECONDS
            self.private_json('natural-observation-window',{'started_at':stamp(),'timeout_seconds':4800,'native_timer_values':self.native_timers,
                'schedule_completion_guarantee':False,'no_forced_queue_operation':True,'initial_submissions':self.submissions})
            while True:
                value=self.pg('natural-result-window')
                self.resolve_unread(value)
                self.observe_native('natural-native-result');self.all_peer_evidence()
                proof=oracle.mapped_facts(value,self.submissions,self.trace,final=True,
                    restart_old=self.initial_source if self.subcase=='restart-unknown' else None)
                if proof and oracle.current_collector(value):
                    self.queue_empty();self.all_peer_evidence(final=True)
                    require(not self.submission_indeterminate,'unread-native-acceptance-remains-unknown')
                    break
                if time.monotonic()>=end:
                    self.summary.update(natural_observation_timed_out=True,pending_native_result_is_not_proof_of_loss=True,owner_inspection_required=True)
                    raise CaseFailure('natural-window-uncompleted-native-results')
                time.sleep(min(10,max(0,end-time.monotonic())))
            require(time.monotonic()-began<=NATURAL_WINDOW_SECONDS,'natural-observation-window-overrun')
            require(self.timers('actual-native-timers-after-natural')==self.native_timers,'native-retry-policy-changed')
            require(len(self.submissions)==1 and all(x['initial_submissions']==1 for x in self.submissions.values()),'exactly-one-native-client-submission-per-subcase-required')
            oracle.unchanged_history(self.initial_facts,value)
            if hasattr(self,'forged_before'):
                require(oracle.time_ns(value['state']['last_success'])>=oracle.time_ns(self.forged_completed_at),'collector-has-not-observed-after-untrusted-DSN')
                prior={x['id'] for x in self.forged_before['messages']};after={x['id'] for x in value['messages']}
                require(prior==after,'untrusted-DSN-created-a-submission-record')
                multi=proof['multi'];permanent=self.messages['multi']['recipients'][-1]
                row=next(x for x in value['recipients'] if x['message_id']==multi['id'] and x['address']==permanent)
                require(row['state']=='permanent-failure' and row['smtp_code']==550 and row['enhanced_status']=='5.1.1','untrusted-DSN-overwrote-real-permanent-failure')
                self.summary['checks']['actual_untrusted_DSN_cannot_overwrite_recipient_or_create_authorization']=True
            self.final_native_pg=value;self.final_native_trace=copy.deepcopy(self.trace)
            self.summary['checks']['native_SASL_authorization_occurrence_and_recipient_states_proved']=True
            self.private_json('actual-final-native-trace',self.trace);self.private_json('actual-final-native-ledger',value)
            self.summary['checks']['natural_native_results']={'observed_elapsed_seconds':round(time.monotonic()-began,3),
                'full_window_seconds':4800,'exact_initial_submissions':1,'client_resubmissions':0,'forced_queue_operations':0,
                'actual_recipient_acceptance_once':True,'original_queue_id_retained':True,'native_queue_empty':True}

        def restart_native(self):
            require(self.subcase=='restart-unknown','restart-is-only-the-named-B-scenario')
            before=self.pg('before-declared-native-restart');self.observe_native('before-declared-restart');self.all_peer_evidence()
            self.restart_before=before;old_runtime=self.runtime_identity
            pending=self.messages['before']['recipients'][1]
            self.submissions['before']['restart_pending_recipients']=[pending]
            self.stop_peers()
            self.verify_modules();self.admit(1200)
            _,raw=self.command('official-normal-Mail-restart',[self.f.config['core'],'restart','mail','-w',self.f.workspace,'--json'],timeout=300,lifecycle=True)
            value=json.loads(raw,object_pairs_hook=unique_object);require(value.get('ok') is True,'official-Mail-restart-did-not-succeed')
            self.wait_healthy('T118-normal-restart')
            current=self.native_identity()
            require(current['Image']==old_runtime['Image'] and current['native_log_bind']==old_runtime['native_log_bind']
                and oracle.time_ns(current['StartedAt'])>oracle.time_ns(old_runtime['StartedAt']),'normal-restart-did-not-produce-new-native-start')
            self.native=self.read_native('after-normal-restart',self.native);self.runtime_identity=current
            self.private_json('declared-native-restart-boundary',{'before':old_runtime,'after':current,'Core_ok':True,'queue_was_not_deleted_or_forced':True})
            def restarted(value):
                oracle.unchanged_history(before,value)
                if value['state']['source_id']==self.initial_source:return False
                if not oracle.UUID.fullmatch(value['state']['source_id'] or ''):return False
                old=oracle.bind_submission(value,self.submissions['before'])
                if old is None or old['coverage']!='gap' or old['reason']!='native-source-changed':return False
                rows=[x for x in value['recipients'] if x['message_id']==old['id']]
                by={x['address']:x for x in rows}
                return by[pending]['state']=='unknown' and by[pending]['reason']=='native-source-changed' and by[self.messages['before']['recipients'][0]]['state']=='upstream-accepted'
            self.restart_gap_pg=self.wait_collector('actual-native-restart-gap',restarted)
            self.summary['checks']['normal_restart_preserves_terminal_facts_and_marks_unconfirmed_recipient_unknown']=True
            # A normal restart may acquire a different private IP. Verify the new
            # alias and serving pair afresh; never rewrite DNS or a running page.
            del self.peer_ip
            self.start_controlled_peer('after-restart')
            self.proactive_native_capture('after-official-native-restart')

        def restart_empty_native_then_unread(self):
            require(self.subcase=='unread-after-restart' and not self.submissions and self.peer is None,'C-independent-empty-runtime-required')
            self.queue_empty();before=self.pg('before-empty-native-restart');old_runtime=self.runtime_identity
            require(not oracle.own_rows(before,self.owner_anchor,self.target_mailbox),'C-inherited-delivery-record-forbidden')
            self.verify_modules();self.admit(1200)
            _,raw=self.command('official-normal-empty-Mail-restart',[self.f.config['core'],'restart','mail','-w',self.f.workspace,'--json'],timeout=300,lifecycle=True)
            value=json.loads(raw,object_pairs_hook=unique_object);require(value.get('ok') is True,'official-empty-Mail-restart-did-not-succeed')
            self.wait_healthy('T118-empty-normal-restart');self.queue_empty()
            current=self.native_identity()
            require(current['Image']==old_runtime['Image'] and current['native_log_bind']==old_runtime['native_log_bind']
                and oracle.time_ns(current['StartedAt'])>oracle.time_ns(old_runtime['StartedAt']),'empty-restart-did-not-produce-new-native-start')
            self.native=self.read_native('after-empty-normal-restart',self.native);self.runtime_identity=current
            self.private_json('declared-empty-native-restart-boundary',{'before':old_runtime,'after':current,'core_ok':True,'queue_was_empty_before_and_after':True})
            def new_source(value):
                oracle.unchanged_history(before,value)
                require(not oracle.own_rows(value,self.owner_anchor,self.target_mailbox),'empty-restart-created-delivery-history')
                return oracle.UUID.fullmatch(value['state']['source_id'] or '') and value['state']['source_id']!=before['state']['source_id']
            self.new_native_pg=self.wait_collector('actual-empty-restarted-native-source',new_source,not_before=current['StartedAt'])
            self.start_controlled_peer('after-restart');self.proactive_native_capture('after-official-native-restart')
            self.submit('unread',unread=True)
            # This is one independent submission on C's own new runtime. Its
            # unknown client reply is never retried or borrowed from A or B.
            self.unread_resolution=self.wait_collector('actual-event-and-unread-proof',
                lambda value:(self.resolve_unread(value) is None and not self.submission_indeterminate))
            bound=oracle.bind_submission(self.unread_resolution,self.submissions['unread'])
            require(bound is not None and bound['source_id']==self.new_native_pg['state']['source_id'],'unread-submission-not-bound-to-actual-new-source')
            self.summary['checks']['actual_new_native_source_accepts_single_unread_submission']=True

        def post_restore_collector(self):
            current=self.native_identity()
            require(current['Image']==self.runtime_identity['Image'] and current['native_log_bind']==self.runtime_identity['native_log_bind']
                and oracle.time_ns(current['StartedAt'])>oracle.time_ns(self.runtime_identity['StartedAt']),'normal-restore-native-start-or-bind-differs')
            self.native=self.read_native('after-normal-config-restore',self.native);self.runtime_identity=current
            before=self.final_native_pg
            def preserved(value):
                oracle.unchanged_history(before,value)
                for old in before['messages']:
                    new=next((x for x in value['messages'] if x['id']==old['id']),None)
                    require(new is not None,'normal-restart-lost-committed-message')
                    for key in set(old)-{'coverage','reason'}:require(new[key]==old[key],'normal-restart-rewrote-committed-message-fact')
                require(value['recipients']==before['recipients'],'normal-restart-rewrote-final-recipient-facts')
                return oracle.current_collector(value,self.restore_finished_at)
            self.restored_pg=self.wait_collector('actual-post-restore-collector',preserved,not_before=self.restore_finished_at)
            self.summary['checks']['normal_restore_preserves_committed_original_owner_and_recipient_facts']=True

        def verify_role_browser(self,result,browser,role,requested_at):
            require(result.get('schema')=='anas.mail-outbound-delivery-role-capture/v1' and result.get('test_case')==TEST_CASE
                and result.get('success') is True and result.get('role')==role and result.get('only_actual_Mail_session_cookie_retained') is True,
                'normal-fresh-role-capture-failed')
            require(result.get('native_or_Roundcube_capture') is False and result.get('source_configuration_changed') is False,'normal-role-capture-scope-differs')
            audit=result.get('audit',{})
            require(all(audit.get(k)==0 for k in ['outside_attempts_blocked','non_authentication_write_attempts_blocked','source_status_requests','source_poll_or_notification_requests'])
                and audit.get('password_outside_IAM') is False and audit.get('password_in_console') is False,'normal-role-login-audit-failed')
            require(browser.get('schema')=='anas.mail-outbound-delivery-role-private/v1' and browser.get('provider')=='llng' and browser.get('role')==role,'fresh-role-browser-private-schema')
            require(oracle.time_ns(browser['captured_at'])>=oracle.time_ns(requested_at),'pre-wait-browser-reuse-forbidden')
            require(browser['origins']=={k:self.state['browser']['origins'][k] for k in ['portal','iam','mail']}
                and browser['ca_pem']==self.state['browser']['ca_pem'] and browser['leaf_pem']==self.state['browser']['leaf_pem'],'fresh-browser-real-TLS-or-origin-differs')
            require(len(browser['cookies'])==1 and browser['cookies'][0]['name']=='__Host-anas-mail-session','fresh-Mail-only-cookie-required')
            identity=browser['identity'];who=identity['identity'];view=identity['view']
            wanted={'owner':'nan_mail_user','peer':'nan_mail_peer','admin':'nan_mail_admin'}[role]
            require(who.get('status')==view.get('status')==200 and who['body'].get('username')==view['body'].get('username')==wanted
                and view['body'].get('can_configure')==(role=='admin') and oracle.UUID.fullmatch(who['body'].get('anchor','')),'actual-role-person-or-capability-differs')
            target=[x for x in view['body']['mailboxes'] if x['id']==self.target_mailbox]
            if role=='owner':require(who['body']['anchor']==self.owner_anchor and len(target)==1,'actual-owner-mailbox-not-owned')
            else:require(who['body']['anchor']!=self.owner_anchor and not target,'foreign-person-or-independent-admin-owns-target')
            anchors=[x['identity']['identity']['body']['anchor'] for name,x in self.browsers.items() if name in ['owner-final','peer-denied','admin-denied']]
            if role!='owner':require(who['body']['anchor'] not in anchors,'two-role-fixtures-are-the-same-real-person')

        def tool_remaining_seconds(self):
            return (BROWSER_TOOL_TOTAL_NS-self.tool_used_ns)/1e9

        def accept_tool_charge(self,charge,label):
            require(set(charge)=={'schema','manifest_sha256','helper_sha256','total_ns','previous_used_ns','used_ns','remaining_ns','gate_index','gate_label','complete'},'fixed-tool-charge-shape')
            require(charge['schema']=='anas.mail-browser-tool-charge/v1' and charge['manifest_sha256']==BROWSER_TOOLS_MANIFEST_SHA256 and charge['helper_sha256']==BROWSER_TOOLS_SHA256 and charge['total_ns']==BROWSER_TOOL_TOTAL_NS and charge['complete'] is True,'fixed-tool-charge-binding')
            require(type(charge['used_ns']) is int and charge['previous_used_ns']==self.tool_used_ns and self.tool_used_ns<charge['used_ns']<=BROWSER_TOOL_TOTAL_NS and charge['remaining_ns']==BROWSER_TOOL_TOTAL_NS-charge['used_ns'],'one-cumulative-tool-charge')
            require(charge['gate_index']==self.tool_gate_index and charge['gate_label']==label,'tool-gate-sequence')
            self.tool_used_ns=charge['used_ns'];self.tool_gate_index+=1

        def actual_UI(self,phase):
            definitions=PHASES[self.subcase]
            require(self.handoff_sequence<len(definitions) and definitions[self.handoff_sequence][0]==phase,'fixed-browser-order')
            _,role,expect,fresh=definitions[self.handoff_sequence]
            self.handoff_sequence+=1
            directory=self.secret/('browser-'+phase);directory.mkdir(mode=0o700);os.chmod(directory,0o700)
            nonce=os.urandom(16).hex();requested_at=stamp()
            common={'test_case':TEST_CASE,'subcase':self.subcase,'phase':phase,'nonce':nonce,'vm_id':self.a.expected_vm_id,
                'requested_at':requested_at,'role':role,'expect':expect,
                'expected_username':{'owner':'nan_mail_user','peer':'nan_mail_peer','admin':'nan_mail_admin'}[role],
                'expected_owner_anchor':self.owner_anchor,'target_mailbox_id':self.target_mailbox}
            if fresh:
                self.publish_request(directory,'capture-request',dict(common,schema='anas.mail-T118-fixed-browser-capture-request/v1',
                    capture_sha256=CAPTURE_SHA256,maximum_owner_seconds=190,normal_browser_cleanup_seconds=30,tools_used_ns=self.tool_used_ns))
                tool_used_before=self.tool_used_ns;handoff_wait_began=time.monotonic()
                response=self.wait_response(directory,'capture-response',190+self.tool_remaining_seconds());handoff_wait_elapsed=time.monotonic()-handoff_wait_began
                require(set(response)=={'schema','subcase','phase','nonce','vm_id','capture_sha256','result','browser','tool_charge'},'capture-response-shape')
                require(response['schema']=='anas.mail-T118-fixed-browser-capture-response/v1' and all(response[k]==common[k] for k in ['subcase','phase','nonce','vm_id'])
                    and response['capture_sha256']==CAPTURE_SHA256,'capture-response-binding')
                self.accept_tool_charge(response['tool_charge'],phase+'-capture')
                require(handoff_wait_elapsed<=190+(self.tool_used_ns-tool_used_before)/1e9,'capture-unused-tools-do-not-extend-wait')
                browser=response['browser'];self.verify_role_browser(response['result'],browser,role,requested_at)
                self.browsers[phase]=copy.deepcopy(browser)
            else:
                require(phase=='owner-disabled' and self.directory_disabled and not self.directory_unknown,'disabled-session-observation-precondition')
                browser=copy.deepcopy(self.browsers['owner-final'])
            before=self.pg('before-'+phase+'-actual-dom')
            if expect=='allowed':
                require(oracle.current_collector(before),'actual-UI-collector-not-current')
                rows=oracle.project(before,self.owner_anchor,self.target_mailbox)
                require(rows,'actual-owner-page-has-no-records')
                if phase=='owner-pending':require(any(r['state']=='retrying' for m in rows for r in m['recipients']),'actual-pending-UI-state-not-present')
                if phase=='owner-after-restart':require(any(r['state']=='unknown' and r['reason']=='native-source-changed' for m in rows for r in m['recipients']),'actual-restart-unknown-UI-state-not-present')
            protected=[self.owner_anchor,self.target_mailbox,self.initial_credential['default_address']]
            protected += [m['id'] for m in before['messages'] if m['owner_anchor']==self.owner_anchor]
            protected += [x for m in self.messages.values() for x in m['recipients']]
            queues=[x['queue_id'] for x in self.submissions.values() if x['queue_id']]
            protected += queues
            request=dict(common,schema='anas.mail-T118-DOM-input/v1',browser=browser,asset_sha256=ASSET_SHA256,
                private_queue_ids=queues,foreign_protected_values=list(dict.fromkeys(protected)))
            self.publish_request(directory,'observer-request',{'schema':'anas.mail-T118-fixed-DOM-request/v1',
                'subcase':self.subcase,'phase':phase,'nonce':nonce,'vm_id':self.a.expected_vm_id,
                'observer_sha256':DOM_OBSERVER_SHA256,'maximum_owner_seconds':95,'tools_used_ns':self.tool_used_ns,'input':request})
            tool_used_before=self.tool_used_ns;handoff_wait_began=time.monotonic()
            response=self.wait_response(directory,'observer-response',95+self.tool_remaining_seconds());handoff_wait_elapsed=time.monotonic()-handoff_wait_began
            after=self.pg('after-'+phase+'-actual-dom')
            require(set(response)=={'schema','subcase','phase','nonce','vm_id','observer_sha256','result','actual_response',
                'actual_dom','expected_dom','browser_environment','actual_role_preflight','actual_disabled_navigation','actual_denied_dom','tool_charge'},'actual-DOM-response-shape')
            require(response['schema']=='anas.mail-T118-fixed-DOM-response/v1' and all(response[k]==common[k] for k in ['subcase','phase','nonce','vm_id'])
                and response['observer_sha256']==DOM_OBSERVER_SHA256,'actual-DOM-response-binding')
            self.accept_tool_charge(response['tool_charge'],phase+'-observer')
            require(handoff_wait_elapsed<=95+(self.tool_used_ns-tool_used_before)/1e9,'observer-unused-tools-do-not-extend-wait')
            result=response['result']
            require(result.get('schema')=='anas.mail-outbound-delivery-actual-observer/v1' and result.get('test_case')==TEST_CASE
                and result.get('script_sha256')==DOM_OBSERVER_SHA256 and result.get('passed') is True
                and all(result.get(k)==common[k] for k in ['subcase','phase','nonce','vm_id','role','expect']),'actual-DOM-script-or-stage-binding')
            audit=result['audit']
            require(audit['delivery_GETs']==1 and all(audit[k]==0 for k in ['outside_attempts_blocked','writes_blocked','unexpected_API_blocked','source_requests_blocked']),
                'actual-DOM-request-scope')
            actual=response['actual_response']
            require(actual['url']==browser['origins']['mail']+'/api/outbound-delivery?mailbox_id='+self.target_mailbox
                and isinstance(actual['raw'],str),'actual-API-response-identity')
            api=json.loads(actual['raw'],object_pairs_hook=unique_object)
            if expect=='allowed':
                require(actual['status']==200 and result.get('same_response_exact_labels_values') is True
                    and result.get('actual_asset_bytes_match') is True,'actual-owner-API-DOM-failed')
                counts=oracle.compare_api(api,before,after,self.owner_anchor,self.target_mailbox)
                require(response['actual_dom']==response['expected_dom'] and len(response['actual_dom']['cards'])==counts['records'],'same-response-DOM-cards-differ')
                require(result['actual_record_count']==counts['records'] and result['actual_recipient_count']==counts['recipients'],'actual-DOM-recipient-count-differs')
            else:
                require(actual['status']==(403 if expect=='foreign-denied' else 401) and set(api)=={'error'}
                    and result.get('no_foreign_recipient_queue_or_message_disclosed') is True,'actual-denied-API-or-private-disclosure')
                require(response['actual_denied_dom']['record_cards']==0,'denied-page-has-record-cards')
                if expect=='disabled-denied':
                    require(response['actual_disabled_navigation']['status']==401 and response['actual_role_preflight']['identity']['status']==401,'disabled-session-is-not-currently-revoked')
                counts={'records':0,'recipients':0}
            oracle.unchanged_history(before,after)
            require(response['browser_environment']==result['browser_environment'],'actual-browser-timezone-evidence')
            self.summary['checks'].setdefault('actual_private_PG_API_DOM_windows',[]).append({'phase':phase,'role':role,'expected_access':expect,
                'fresh_normal_role_capture':fresh,'actual_HTTP_status':actual['status'],'same_render_response':True,
                'one_normal_delivery_GET':True,'exact_labels_values_or_no_private_records':True,'counts':counts})

        def directory_person(self,operation):
            require(self.subcase=='native-facts-and-access' and operation in ['read','disable','restore'],'exact-owned-person-directory-operation')
            row=self.f.inspect('samba_dc')
            require(row['Image']==self.required_images['samba_dc'] and row['State']['Running'],'exact-owned-directory-unavailable')
            identity={k:row[k] for k in ['Id','Image','Created']}
            if hasattr(self,'directory_identity'):require(identity==self.directory_identity,'directory-instance-changed')
            else:self.directory_identity=identity;self.private_json('exact-owned-directory-identity',identity)
            request={'operation':operation,'username':'nan_mail_user','anchor':self.owner_anchor,'expected_domain_dn':'DC=nan,DC=hlong,DC=wang'}
            if operation!='read':
                require(self.directory_original is not None and not self.directory_unknown,'directory-original-or-known-outcome-missing')
                request.update(object_guid=self.directory_original['object_guid'],original_flags=self.directory_original['flags'])
                self.directory_unknown=True
            code,raw=self.command('exact-owned-directory-'+operation,[self.f.docker,'exec','-i',row['Id'],'python3','-c',oracle.DIRECTORY_PERSON],
                stdin=json.dumps(request).encode(),timeout=30,check=False)
            value=json.loads(raw,object_pairs_hook=unique_object);self.private_json('exact-owned-directory-'+operation,value)
            require(code==0 and value.get('operation')==operation and value.get('exact_person_verified') is True
                and value.get('anchor')==self.owner_anchor and value.get('domain_dn','').casefold()==request['expected_domain_dn'].casefold(),'normal-directory-CAS-failed')
            if operation=='read':
                require(type(value['flags']) is int and value['flags']&2==0 and re.fullmatch(r'[a-f0-9]{32}',value['object_guid']),'original-owned-directory-person-shape')
                self.directory_original=value
            else:
                require(value['object_guid']==self.directory_original['object_guid'] and value['flags']==(self.directory_original['flags']|2 if operation=='disable' else self.directory_original['flags']),
                    'normal-directory-CAS-readback-differs')
                self.directory_disabled=operation=='disable';self.directory_unknown=False
            return value

        def execute(self):
            failure=None;began=time.monotonic()
            try:
                # Initial real native capture310 was separately admitted by the owner.
                # Retain every inherited phase/capture/restore timeout and all close1945.
                self.admit(self.budget['case']-base.CLEANUP_RESERVE_SECONDS-base.OWNER_RESERVE_SECONDS+self.tool_remaining_seconds())
                self.first_effects()
                if self.subcase=='native-facts-and-access':
                    self.proactive_native_capture('before-DSN-probes')
                    self.actual_DSN('multi')
                    self.forged_DSN()
                    self.natural_results();self.restore_original();self.post_restore_collector()
                    for phase in ['owner-final','peer-denied','admin-denied']:self.actual_UI(phase)
                    self.directory_person('read');self.directory_person('disable');self.actual_UI('owner-disabled')
                    self.directory_person('restore')
                    self.summary['checks']['exact_owned_directory_flags_restored']=True
                    self.summary['checks']['post_restore_old_cookie_behavior_checked']=False
                elif self.subcase=='restart-unknown':
                    self.actual_UI('owner-pending');self.restart_native();self.actual_UI('owner-after-restart')
                    self.natural_results();self.restore_original();self.post_restore_collector();self.actual_UI('owner-final')
                else:
                    self.restart_empty_native_then_unread();self.natural_results();self.restore_original();self.post_restore_collector();self.actual_UI('owner-final')
                require(self.normal_capture_count==2 and self.handoff_sequence==len(PHASES[self.subcase]),'declared-normal-capture-or-DOM-phases-incomplete')
                self.summary['checks']['named_subcase_pipeline_complete']=True
            except BaseException as error:
                failure=error
                safe=(CaseFailure,base.GateError,self.h.GateError,log.ObservationError,oracle.EvidenceError,native_read.EvidenceError)
                self.summary['failure']=str(error) if isinstance(error,safe) else type(error).__name__
            finally:
                self.cleaning=True;cleanup_started=time.monotonic()
                try:
                    if self.directory_disabled and not self.directory_unknown:self.directory_person('restore')
                    unknown=self.indeterminate or self.submission_indeterminate or self.management_stop_indeterminate or self.directory_unknown or self.summary.get('peer_stop_outcome_unknown')
                    if unknown:self.summary.update(owner_inspection_required=True,transaction_cleanup_deferred_to_owner=True)
                    elif self.changed and self.original and not self.restored:
                        if self.restore_started:self.summary.update(owner_inspection_required=True,failed_restore_not_replayed=True)
                        else:
                            self.queue_empty(wait=15);self.restore_original()
                    if not unknown:
                        self.queue_empty(wait=15);self.stop_peers()
                        if self.restored:self.healthy();self.summary['checks']['healthy_after']=True
                except BaseException as error:
                    failure=failure or error;self.summary.update(owner_inspection_required=True)
                    self.summary['cleanup_failure']=str(error) if isinstance(error,(CaseFailure,base.GateError,self.h.GateError,log.ObservationError,oracle.EvidenceError)) else type(error).__name__
                try:self.close_management()
                except BaseException as error:
                    failure=failure or error;self.summary.update(owner_inspection_required=True,daemon_cleanup_failure=type(error).__name__)
                if not failure and (self.summary.get('owner_inspection_required') or not self.restored or self.peer is not None or self.directory_disabled or self.directory_unknown):
                    failure=CaseFailure('subcase-final-ownership-or-restore-incomplete')
                self.summary['cleanup_elapsed_seconds']=round(time.monotonic()-cleanup_started,3)
                self.summary['elapsed_seconds']=round(time.monotonic()-began,3)
                self.summary['browser_tools']={'contract':self.browser_tools,'initial_used_ns':self.tool_initial_used_ns,'used_ns':self.tool_used_ns,'case_charged_ns':self.tool_used_ns-self.tool_initial_used_ns,'next_gate_index':self.tool_gate_index}
                if not failure and self.summary['elapsed_seconds']>self.budget['case']-90+(self.tool_used_ns-self.tool_initial_used_ns)/1e9:failure=CaseFailure('case-window-overrun')
                self.summary.update(passed=failure is None,named_subcase_passed=failure is None,whole_T118_passed=None,whole_R074_passed=None,
                    credential_values_or_hashes_emitted=False,old_cases_replayed=False,real_case_automatically_retried=False)
                self.summary.setdefault('owner_inspection_required',False)
                self.private_json('current-state',self.state)
                self.private_json('original-native-submission-identities-final',self.submissions)
                base.put(self.a.output/'summary.json',self.summary)
            print(json.dumps(self.summary),flush=True)
            return 0 if self.summary['passed'] else 1
    return Run

def read_public_file(path,bound=1024*1024):
    path=Path(path)
    require(path.is_absolute() and path.resolve()==path and not any(x.is_symlink() for x in [path,*path.parents]),'canonical-frozen-input-required')
    fd=os.open(path,os.O_RDONLY|os.O_NOFOLLOW|os.O_CLOEXEC|os.O_NONBLOCK)
    with os.fdopen(fd,'rb') as source:
        before=os.fstat(source.fileno());require(stat.S_ISREG(before.st_mode) and before.st_nlink==1 and before.st_size<=bound,'frozen-input-file-layout')
        raw=source.read(bound+1);after=os.fstat(source.fileno())
    require(len(raw)<=bound and (before.st_dev,before.st_ino,before.st_size,before.st_mtime_ns)==(after.st_dev,after.st_ino,after.st_size,after.st_mtime_ns),'frozen-input-changed')
    return raw


def load_module(path,label):
    spec=importlib.util.spec_from_file_location(label,path)
    value=importlib.util.module_from_spec(spec);sys.modules[label]=value;spec.loader.exec_module(value)
    return value


def main():
    os.umask(0o077);parser=argparse.ArgumentParser(description=__doc__)
    for name in ['fixture','state','output','helper','anasd','core-primitives','native-read-primitives','log-primitives','oracle','observation-peer','role-capture','dom-observer','product-manifest','owner-contract']:
        parser.add_argument('--'+name,type=Path,required=True)
    for name in ['fixture-sha256','expected-vm-id','hard-deadline-utc','owner-contract-sha256','subcase']:
        parser.add_argument('--'+name,required=True)
    args=parser.parse_args()
    try:
        require(FINAL_INPUTS_FROZEN,'T118-final-owner-products-not-frozen')
        require(args.subcase in BUDGETS,'named-fresh-scope-subcase-required')
        require(re.fullmatch(r'anas-mail-lab-[a-f0-9]{12}',args.expected_vm_id),'explicit-isolated-VM-required')
        inputs=Path('/opt/anas-mail-formal-'+args.expected_vm_id.removeprefix('anas-mail-lab-'))
        dependencies={'core_primitives':(args.core_primitives,CORE_PRIMITIVES_SHA256),'native_read_primitives':(args.native_read_primitives,NATIVE_READ_PRIMITIVES_SHA256),
            'log_primitives':(args.log_primitives,LOG_PRIMITIVES_SHA256),'oracle':(args.oracle,ORACLE_SHA256),'peer':(args.observation_peer,PEER_SHA256),
            'capture':(args.role_capture,CAPTURE_SHA256),'observer':(args.dom_observer,DOM_OBSERVER_SHA256),'protocol_helper':(args.helper,PROTOCOL_HELPER_SHA256)}
        sources={}
        for key,(path,wanted) in dependencies.items():
            require(path.is_relative_to(inputs) and re.fullmatch(r'[a-f0-9]{64}',wanted),'frozen-dependency-path-or-pin')
            raw=read_public_file(path);require(hashlib.sha256(raw).hexdigest()==wanted,'frozen-dependency-bytes-differ');sources[key]=raw
        require(args.product_manifest.is_relative_to(inputs),'product-manifest-outside-formal-inputs')
        raw=read_public_file(args.product_manifest);require(hashlib.sha256(raw).hexdigest()==PRODUCT_MANIFEST_SHA256,'schema35-product-manifest-differs')
        products=json.loads(raw,object_pairs_hook=unique_object)
        require(products.get('schema_version')==35,'schema35-products-required')
        require(args.owner_contract.is_relative_to(inputs) and re.fullmatch(r'[a-f0-9]{64}',args.owner_contract_sha256),'owner-contract-path-or-pin')
        raw=read_public_file(args.owner_contract);require(hashlib.sha256(raw).hexdigest()==args.owner_contract_sha256,'owner-contract-changed')
        contract=json.loads(raw,object_pairs_hook=unique_object);budget=BUDGETS[args.subcase]
        require(set(contract)=={'schema','test_case','subcase','vm_id','hard_deadline_utc','fixture_sha256','runner_sha256','product_manifest_sha256','public_pack_sha256','dependencies','asset_sha256','admission','handoff','browser_tools'},'owner-contract-fields')
        require(contract['schema']=='anas.mail-T118-owner-inputs/v1' and contract['test_case']==TEST_CASE and contract['subcase']==args.subcase,'owner-contract-schema')
        require(contract['vm_id']==args.expected_vm_id and contract['hard_deadline_utc']==args.hard_deadline_utc and contract['fixture_sha256']==args.fixture_sha256,'owner-contract-identity-or-deadline')
        require(contract['runner_sha256']==hashlib.sha256(read_public_file(Path(__file__).resolve())).hexdigest(),'owner-runner-pin')
        require(contract['product_manifest_sha256']==PRODUCT_MANIFEST_SHA256 and contract['public_pack_sha256']==PUBLIC_PACK_SHA256,'owner-product-inputs')
        require(contract['dependencies']=={key:sha for key,(_,sha) in dependencies.items()} and contract['asset_sha256']==ASSET_SHA256,'owner-dependency-or-asset-pins')
        require(contract['admission']=={'case_seconds':budget['case'],'full_remaining_before_fresh_capture_seconds':budget['full'],
            'initial_capture_seconds':310,'normal_close_seconds':1945,'natural_observation_seconds':4800,'post_release_seconds':450},'owner-full-admission-contract')
        require(contract['handoff']=={'phases':[{'phase':p,'role':r,'expect':e,'fresh_capture':f} for p,r,e,f in PHASES[args.subcase]],
            'normal_capture_seconds':190,'normal_capture_process_seconds':140,'normal_capture_cleanup_seconds':30,'normal_capture_return_seconds':20,
            'actual_observer_seconds':95,'actual_observer_process_seconds':45,'actual_observer_cleanup_seconds':30,'actual_observer_return_seconds':20,
            'fixed_private_nonce_files_only':True},'owner-fixed-browser-contract')
        tools=contract['browser_tools'];require(set(tools)=={'schema','manifest_sha256','helper_sha256','total_ns','initial_used_ns','initial_budget_sha256'},'browser-tools-contract-fields')
        require(tools['schema']=='anas.mail-browser-tools-contract/v1' and tools['manifest_sha256']==BROWSER_TOOLS_MANIFEST_SHA256 and tools['helper_sha256']==BROWSER_TOOLS_SHA256 and tools['total_ns']==BROWSER_TOOL_TOTAL_NS and type(tools['initial_used_ns']) is int and 0<tools['initial_used_ns']<BROWSER_TOOL_TOTAL_NS and re.fullmatch(r'[a-f0-9]{64}',tools['initial_budget_sha256']),'browser-tools-contract-binding')
        args.browser_tools=tools
        base=load_module(args.core_primitives,'t118_frozen_core_primitives');log=load_module(args.log_primitives,'t118_frozen_log_primitives')
        native=load_module(args.native_read_primitives,'t118_native_read_primitives');oracle=load_module(args.oracle,'t118_actual_native_delivery_oracle')
        return build_runner(base,log,native,oracle,sources['peer'].decode())(args).execute()
    except BaseException as error:
        print(json.dumps({'test_case':TEST_CASE,'passed':False,'phase':'input-or-owned-runner-construction','error_type':type(error).__name__}),flush=True)
        return 1


if __name__=='__main__':raise SystemExit(main())
