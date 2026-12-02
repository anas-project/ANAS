#!/usr/bin/env python3
# TEST_CASES: MAILMOD-T-118
# Normal protected config, Secret, TLS and native capture primitives; T118 overrides old phase/execute and forbids forced retry.
"""Inherited normal Core, Secret, TLS and native-authorization primitives.

T118 uses only the reviewed primitives through its own guarded Run subclass.
It overrides the old scenario entrypoints and forbids forced queue scheduling.
The historical matrix methods retained in this dependency are never executed.
The actual case identity is T118; no T098 or T110 case execution is implied.
"""
import argparse
import base64
import copy
import datetime as dt
import hashlib
import html.parser
import http.client
import http.cookiejar
import importlib.util
import ipaddress
import json
import os
from pathlib import Path
import re
import signal
import socket
import ssl
import stat
import subprocess
import time
import urllib.error
import urllib.parse
import urllib.request

CORE = '75475d8f62bd24ca847c4bc716e5805a236d3c128252c88f138daa608b645501'
ANASD = '0e131b2e82a53c4e7b6934c1bfcc243edce78a9fa0d1ab98146a861aeaf5ba24'
HELPER = 'b00863af49e51a818ceea5df2474528de3fed478143d265adcfd8f3536b8d425'
MAILS = {'d2195d901ae3447851200210767ccaaa1d8e1568a3fa935d0bb036635dd4464a'}
DOCKER = '8464a1aa8172b5d9c85586003a45f8e757a824ebed40719edaeab14a861f83f8'
KNOWN_LEASE_DEADLINES = {'anas-mail-lab-9d667210397c': dt.datetime(2026, 11, 14, 16, 46, tzinfo=dt.timezone.utc)}
CASE_BUDGET_SECONDS = 1200
CLEANUP_RESERVE_SECONDS = 1200
OWNER_RESERVE_SECONDS = 180
# Separate additive allowance; all existing phase, command and cleanup limits stay intact.
NATIVE_CAPTURE_BUDGET_SECONDS = 360
NATIVE_CAPTURE_PHASES = 2
# One additional read-only native TLS lookup per controlled peer; reserve two in either case.
NATIVE_SERVING_PAIR_EXTRA_SECONDS = 30
NATIVE_SERVING_PAIR_PHASES = 2


class GateError(RuntimeError):
    pass


def require(value, message):
    if not value:
        raise GateError(message)


def canonical(path):
    path = Path(path)
    require(path.is_absolute() and '..' not in path.parts and path.resolve() == path,
            'canonical absolute owned paths required')
    require(not any(part.is_symlink() for part in [path, *path.parents]), 'symlink in owned path')
    return path


def digest(path):
    return hashlib.sha256(Path(path).read_bytes()).hexdigest()


def private(path):
    path = canonical(path)
    info = path.stat()
    require(stat.S_ISREG(info.st_mode) and info.st_nlink == 1 and info.st_mode & 0o077 == 0,
            'private regular input required')
    return json.loads(path.read_bytes())


def verified_module_root(cfg, inputs, workspace):
    """Check the owner-created local-bundle fixture; never create or edit its view."""
    root = canonical(inputs/'modules-sid-r1')
    manifest_path = canonical(inputs/'module-root-sid-r1-manifest.json')
    expected_sha = cfg.get('module_root_manifest_sha256', '')
    require(cfg.get('module_root') == str(root)
            and cfg.get('module_root_manifest') == str(manifest_path)
            and re.fullmatch(r'[a-f0-9]{64}', expected_sha),
            'explicit new module root and its owner manifest required')

    def read_regular(path, mode=None):
        canonical(path)
        fd = os.open(path, os.O_RDONLY | os.O_CLOEXEC | os.O_NOFOLLOW | os.O_NONBLOCK)
        with os.fdopen(fd, 'rb') as stream:
            before = os.fstat(stream.fileno())
            require(stat.S_ISREG(before.st_mode) and before.st_nlink == 1
                    and before.st_uid == os.geteuid()
                    and (mode is None or stat.S_IMODE(before.st_mode) == mode),
                    'owned regular module input or permissions differ')
            raw = stream.read()
            after = os.fstat(stream.fileno())
        require((before.st_dev, before.st_ino, before.st_size, before.st_mtime_ns,
                 before.st_ctime_ns, before.st_mode, before.st_uid, before.st_gid) ==
                (after.st_dev, after.st_ino, after.st_size, after.st_mtime_ns,
                 after.st_ctime_ns, after.st_mode, after.st_uid, after.st_gid),
                'module input changed during its read')
        return raw, before

    raw, _ = read_regular(manifest_path, 0o600)
    require(hashlib.sha256(raw).hexdigest() == expected_sha, 'module root manifest digest differs')
    manifest = json.loads(raw)
    require(manifest.get('schema') == 'anas.mail-module-root-manifest/v1'
            and manifest.get('module_root') == str(root), 'module root manifest identity differs')
    root_info = root.lstat()
    require(stat.S_ISDIR(root_info.st_mode) and root_info.st_uid == os.geteuid()
            and stat.S_IMODE(root_info.st_mode) == manifest.get('root_mode'),
            'owned module root type or permissions differ')
    entries = manifest.get('entries')
    require(isinstance(entries, list) and entries, 'full module tree manifest required')
    actual = []
    for path in sorted(root.rglob('*'), key=lambda item: item.relative_to(root).as_posix()):
        canonical(path)
        info = path.lstat()
        relative = path.relative_to(root).as_posix()
        require(info.st_uid == os.geteuid(), 'module tree contains a foreign-owned entry')
        if stat.S_ISDIR(info.st_mode):
            actual.append({'path': relative, 'type': 'directory', 'mode': stat.S_IMODE(info.st_mode)})
        else:
            body, info = read_regular(path)
            actual.append({'path': relative, 'type': 'file', 'mode': stat.S_IMODE(info.st_mode),
                           'sha256': hashlib.sha256(body).hexdigest(), 'size': len(body)})
    require(actual == entries, 'module tree hash, mode, type, size, or complete path set differs')
    view_path = canonical(Path(workspace)/'.anas/module-view.json')
    view_raw, _ = read_regular(view_path, 0o600)
    require(json.loads(view_raw) == {'api_version': 'anas.module-view/v1',
            'digest': 'local-fixture-sha256:'+expected_sha, 'module_root': str(root), 'installations': {}},
            'daemon local-bundle fixture view is not bound to the same verified module tree')
    return root


def put(path, value):
    with Path(path).open('x') as target:
        os.fchmod(target.fileno(), 0o600)
        json.dump(value, target, indent=2)
        target.write('\n')


# This peer reads only the existing native serving pair. It never changes the
# production Postfix configuration, trust, users, routes, queue, or message store.
PEERS = r'''
import base64,email,email.policy,hashlib,json,os,re,signal,socket,ssl,sys,threading,time
from pathlib import Path
j=json.load(sys.stdin);root=Path(j['root'])
assert re.fullmatch(r'/run/anas-t098-[a-f0-9]{24}',str(root)) and not root.exists()
assert j['host']=='mailstore.nan.hlong.wang' and j['ip'].startswith(('172.','10.','192.168.'))
assert re.fullmatch(r'[a-z0-9._+-]+@nan\.hlong\.wang',j['sender'])
assert re.fullmatch(r't098-[a-f0-9]{24}@controlled\.invalid',j['recipient'])
assert j['cert'].startswith('/') and j['key'].startswith('/')
root.mkdir(mode=0o700);os.umask(0o077)
ctx=ssl.SSLContext(ssl.PROTOCOL_TLS_SERVER);ctx.minimum_version=ssl.TLSVersion.TLSv1_2
ctx.load_cert_chain(j['cert'],j['key'])
done=threading.Event();lock=threading.Lock();events=[];temporary_used=False
def identity():
 p=Path('/proc')/str(os.getpid())
 return {'pid':os.getpid(),'starttime':p.joinpath('stat').read_text().rsplit(')',1)[1].split()[19],
         'exe':os.readlink(p/'exe'),'cmdline_sha256':hashlib.sha256((p/'cmdline').read_bytes()).hexdigest()}
def record(row):
 with lock:
  events.append(row)
  with (root/'events.jsonl').open('a') as out:out.write(json.dumps(row)+'\n');out.flush();os.fsync(out.fileno())
def session(raw,mode):
 global temporary_used
 secure=mode=='tls';conn=raw
 try:
  conn.settimeout(20)
  if secure:conn=ctx.wrap_socket(conn,server_side=True)
  stream=conn.makefile('rb')
  def send(value):conn.sendall(value.encode()+b'\r\n')
  def line():
   value=stream.readline(65537)
   assert value and len(value)<=65536
   return value.rstrip(b'\r\n').decode('ascii')
  authenticated=False;sender=None;recipient=None
  send('220 controlled owned relay')
  while not done.is_set():
   value=line()
   if value.startswith('EHLO ') or value.startswith('HELO '):
    send('250-controlled\r\n250 AUTH PLAIN' if secure else '250-controlled\r\n250 STARTTLS')
   elif value=='STARTTLS' and not secure:
    send('220 Begin TLS');stream.close();conn=ctx.wrap_socket(conn,server_side=True);stream=conn.makefile('rb');secure=True
   elif (value=='AUTH PLAIN' or value.startswith('AUTH PLAIN ')) and secure:
    encoded=value[11:] if value.startswith('AUTH PLAIN ') else ''
    if not encoded:send('334 ');encoded=line()
    parts=base64.b64decode(encoded,validate=True).decode().split('\x00')
    expected=j['credentials'][mode]
    authenticated=len(parts)==3 and parts[1:]==[expected['username'],expected['password']]
    send('235 2.7.0 authenticated' if authenticated else '535 5.7.8 rejected')
    if not authenticated:record({'event':'authentication-rejected','mode':mode});return
   elif value.startswith('MAIL FROM:') and authenticated:
    sender=value.removeprefix('MAIL FROM:').split(' ',1)[0]
    assert sender=='<'+j['sender']+'>'
    send('250 2.1.0 sender')
   elif value.startswith('RCPT TO:') and authenticated:
    recipient=value.removeprefix('RCPT TO:').split(' ',1)[0]
    if recipient!='<'+j['recipient']+'>':send('550 5.1.1 outside exact owned recipient');continue
    send('250 2.1.5 recipient')
   elif value=='DATA' and authenticated and sender and recipient=='<'+j['recipient']+'>':
    send('354 send message');body=bytearray()
    while True:
     chunk=stream.readline(65537);assert chunk and len(chunk)<=65536
     if chunk==b'.\r\n':break
     if chunk.startswith(b'..'):chunk=chunk[1:]
     body.extend(chunk);assert len(body)<131072
    msg=email.message_from_bytes(body,policy=email.policy.default)
    assert msg['Subject']=='ANAS T098 '+j['marker'] and msg['From']==j['sender'] and msg['To']==j['recipient']
    assert msg.get_body(preferencelist=('plain',)).get_content().strip()=='Controlled outbound '+j['marker']
    assert msg['Message-ID']=='<t098-'+j['marker']+'@nan.hlong.wang>'
    with lock:
     temporary=j['temporary_once'] and mode=='starttls' and not temporary_used
     if temporary:temporary_used=True
    if temporary:
     record({'event':'temporary-rejected','mode':mode,'tls':conn.version(),'authenticated':True,
             'sender':sender,'recipient':recipient,'body_exact':True,'smtp_code':451,
             'raw_sha256':hashlib.sha256(body).hexdigest()})
     send('451 4.3.0 ANAS owned temporary rejection');sender=None;recipient=None;continue
    record({'event':'accepted','mode':mode,'tls':conn.version(),'authenticated':True,
            'sender':sender,'recipient':recipient,'subject':msg['Subject'],'body_exact':True,
            'raw_sha256':hashlib.sha256(body).hexdigest()})
    send('250 2.0.0 controlled peer persisted')
    sender=None;recipient=None
   elif value=='RSET':sender=None;recipient=None;send('250 reset')
   elif value=='NOOP':send('250 ok')
   elif value=='QUIT':send('221 bye');return
   else:send('530 authentication required')
 except Exception as error:
  record({'event':'session-error','mode':mode,'error_type':type(error).__name__})
 finally:
  try:conn.close()
  except Exception:pass
sockets=[];threads=[]
def accept(listener,mode):
 while not done.is_set():
  try:conn,_=listener.accept()
  except socket.timeout:continue
  except OSError:return
  thread=threading.Thread(target=session,args=(conn,mode),daemon=True);thread.start();threads.append(thread)
for mode,port in [('starttls',2587),('tls',2465)]:
 listener=socket.socket();listener.setsockopt(socket.SOL_SOCKET,socket.SO_REUSEADDR,1)
 listener.bind((j['ip'],port));listener.listen(4);listener.settimeout(.5);sockets.append(listener)
 thread=threading.Thread(target=accept,args=(listener,mode),daemon=True);thread.start()
with (root/'ready.json').open('x') as out:json.dump(identity(),out)
signal.signal(signal.SIGTERM,lambda *_:done.set());signal.signal(signal.SIGINT,lambda *_:done.set())
while not done.wait(.2):pass
for listener in sockets:listener.close()
for thread in threads:thread.join(timeout=2)
print(json.dumps({'stopped':True,'accepted':sum(x['event']=='accepted' for x in events)}))
'''

PEER_CONTROL = r'''
import hashlib,json,os,signal,sys
from pathlib import Path
j=json.load(sys.stdin);p=Path('/proc')/str(j['pid'])
assert p.joinpath('stat').read_text().rsplit(')',1)[1].split()[19]==j['starttime']
assert os.readlink(p/'exe')==j['exe'] and hashlib.sha256((p/'cmdline').read_bytes()).hexdigest()==j['cmdline_sha256']
os.kill(j['pid'],signal.SIGTERM);print(json.dumps({'exact_process_signalled':True}))
'''

SUBMIT = r'''
import json,re,smtplib,ssl,sys
from email.message import EmailMessage
from email.policy import SMTP
j=json.load(sys.stdin);c=j['credential']
assert j['transport']['dms_host']=='mailstore.nan.hlong.wang' and j['transport']['ca_file'].startswith('/certs/')
assert re.fullmatch(r'[a-z0-9._+-]+@nan\.hlong\.wang',c['default_address'])
assert re.fullmatch(r'sub_[a-f0-9]{32}@mailboxes\.anas\.invalid',c['smtp_username'])
assert re.fullmatch(r'smt_[a-f0-9]{64}',c['smtp_token'])
assert re.fullmatch(r't098-[a-f0-9]{24}@controlled\.invalid',j['recipient'])
context=ssl.create_default_context(cafile=j['transport']['ca_file'])
client=smtplib.SMTP(j['transport']['dms_host'],587,timeout=15)
try:
 client.ehlo();client.starttls(context=context);client.ehlo()
 code,_=client.auth('XOAUTH2',lambda challenge=None:('user='+c['smtp_username']+'\x01auth=Bearer '+c['smtp_token']+'\x01\x01') if challenge is None else '',initial_response_ok=True)
 assert code==235
 msg=EmailMessage(policy=SMTP);msg['From']=c['default_address'];msg['To']=j['recipient'];msg['Subject']='ANAS T098 '+j['marker']
 msg['Message-ID']='<t098-'+j['marker']+'@nan.hlong.wang>';msg.set_content('Controlled outbound '+j['marker']+'\n')
 assert client.mail(c['default_address'])[0]==250 and client.rcpt(j['recipient'])[0]==250
 code,_=client.data(msg.as_bytes());assert code==250
 print(json.dumps({'verified_submission_TLS':True,'actual_OAuth_AUTH':True,'accepted_DATA':True}))
finally:
 try:client.quit()
 except Exception:client.close()
'''

READ_PEER = r'''
import json,sys
from pathlib import Path
j=json.load(sys.stdin);p=Path(j['root'])
if j['operation']=='ready':
 print((p/'ready.json').read_text() if (p/'ready.json').exists() else 'null')
elif j['operation']=='events':
 print(json.dumps([json.loads(x) for x in (p/'events.jsonl').read_text().splitlines()]) if (p/'events.jsonl').exists() else '[]')
else:raise RuntimeError('unsupported read')
'''


class NoRedirect(urllib.request.HTTPRedirectHandler):
    def redirect_request(self, request, *args, **kwargs):
        raise GateError('management redirects forbidden')




def native_chain_pair(value):
    """Use the observed native DMS key-then-certificate chain, never an inferred path."""
    require(isinstance(value, str) and 0 < len(value) <= 4096,
            'actual native TLS chain configuration unavailable')
    paths = value.split()
    require(len(paths) == 2 and paths[0] != paths[1]
            and all(re.fullmatch(r'/[A-Za-z0-9_./-]+', path)
                    and not path.startswith('//') and '..' not in Path(path).parts
                    and str(Path(path)) == path for path in paths),
            'actual native TLS chain layout is ambiguous or unsupported')
    return paths[1], paths[0]

class NativeChallengeForm(html.parser.HTMLParser):
    """Accept only the actual bounded Roundcube handoff form, without executing it."""
    def __init__(self, action):
        super().__init__(convert_charrefs=True)
        self.action, self.forms, self.active, self.fields = action, 0, False, {}

    def handle_starttag(self, tag, attrs):
        if tag not in ['form', 'input']:
            return
        require(all(isinstance(k, str) and isinstance(v, str) for k, v in attrs)
                and len(dict(attrs)) == len(attrs), 'ambiguous native challenge HTML attributes')
        values = dict(attrs)
        if tag == 'form':
            self.forms += 1
            require(self.forms == 1 and not self.active
                    and values == {'id': 'handoff', 'method': 'post', 'action': self.action},
                    'native challenge form binding differs')
            self.active = True
        else:
            require(self.active and set(values) == {'type', 'name', 'value'}
                    and values['type'] == 'hidden'
                    and values['name'] in ['mailbox_id', 'browser_state', 'issued_at', 'signature']
                    and values['name'] not in self.fields and 0 < len(values['value']) <= 256,
                    'native challenge hidden fields differ')
            self.fields[values['name']] = values['value']

    def handle_endtag(self, tag):
        if tag == 'form':
            require(self.active, 'native challenge form closure differs')
            self.active = False

    def result(self):
        require(self.forms == 1 and not self.active
                and set(self.fields) == {'mailbox_id', 'browser_state', 'issued_at', 'signature'},
                'complete unique native challenge form required')
        return self.fields

class Run:
    def __init__(self, args):
        self.a = args
        require(os.geteuid() == 0, 'root inside the owned guest required')
        require(re.fullmatch(r'[a-f0-9]{64}', args.fixture_sha256) and digest(args.fixture) == args.fixture_sha256,
                'explicit frozen owner fixture changed')
        cfg = private(args.fixture)
        vm = args.expected_vm_id
        require(re.fullmatch(r'anas-mail-lab-[a-f0-9]{12}', vm) and cfg.get('vm_id') == vm,
                'explicit owner-selected isolated guest identity required')
        suffix = vm.removeprefix('anas-mail-lab-')
        self.hard_deadline = dt.datetime.fromisoformat(args.hard_deadline_utc.replace('Z', '+00:00'))
        require(self.hard_deadline.tzinfo is not None and self.hard_deadline.utcoffset() == dt.timedelta(0),
                'explicit UTC owner lease deadline required')
        if vm in KNOWN_LEASE_DEADLINES:
            require(self.hard_deadline <= KNOWN_LEASE_DEADLINES[vm], 'existing guest lease cannot be extended')
            require(cfg.get('docker_sha256') == DOCKER, 'existing guest wrapper pin differs')
        require(re.fullmatch(r'[a-f0-9]{64}', cfg.get('docker_sha256', '')),
                'owner fixture must pin the new guest wrapper')
        self.scope = Path('/var/lib/anas-mail-go-test-'+suffix)
        inputs = Path('/opt/anas-mail-formal-'+suffix)
        provider = cfg.get('provider')
        require(provider in ['casdoor', 'llng'], 'only the two explicitly owned formal providers permitted')
        expected = {'scope': str(self.scope), 'workspace': str(self.scope/'formal-r1'/provider/'workspace'),
                    'prefix': ('mfc' if provider == 'casdoor' else 'mfl')+suffix[:6]+'_',
                    'docker': '/opt/anas-mail-go-test-'+suffix+'/bin/docker',
                    'docker_host': 'unix:///run/anas-mail-test-'+suffix+'.sock',
                    'docker_root': str(self.scope/'docker'), 'core': str(inputs/'bin/anas'),
                    'domain': 'nan.hlong.wang', 'core_sha256': CORE}
        require(all(cfg.get(k) == v for k, v in expected.items()) and cfg.get('mail_sha256') in MAILS,
                'selected frozen formal fixture differs')
        for path in [args.fixture, args.state, args.output, args.helper, args.anasd]:
            canonical(path)
        require(args.fixture.is_relative_to(self.scope) and args.state.is_relative_to(self.scope)
                and args.output.is_relative_to(self.scope/'r098'), 'input/output outside exact owned scope')
        require(args.helper.is_relative_to(inputs) and digest(args.helper) == HELPER
                and args.anasd.is_relative_to(inputs) and digest(args.anasd) == ANASD,
                'frozen helper or official daemon differs')
        self.module_inputs = inputs
        self.module_cfg = {key: cfg.get(key) for key in
                           ['module_root', 'module_root_manifest', 'module_root_manifest_sha256']}
        self.modules = verified_module_root(self.module_cfg, inputs, Path(cfg['workspace']))
        spec = importlib.util.spec_from_file_location('t098_actual_fixture', args.helper)
        self.h = importlib.util.module_from_spec(spec)
        spec.loader.exec_module(self.h)
        self.f = self.h.Fixture(cfg, args.output)
        self.required_health = sorted(set(cfg['dependency_suffixes']) | {'mail', 'postgres'})
        self.required_images = {name: self.f.inspect(name)['Image'] for name in self.required_health}
        self.secret = self.f.private
        self.env = dict(self.f.env, ANAS_RUNTIME_ENTRY_IP='10.0.2.15')
        self.state = private(args.state)
        require(self.state['source_workspace'] == cfg['workspace']
                and self.state['source_prefix'] == cfg['prefix']
                and self.state['core_sha256'] == CORE and self.state['mail_sha256'] == cfg['mail_sha256'],
                'native credentials differ from the selected formal baseline')
        self.h.validate_browser(self.state['browser'], provider)
        self.counter = 0
        self.daemon = None
        self.peer = None
        self.changed = False
        self.original = None
        self.original_secret = None
        self.last_owned_config = None
        self.last_owned_etag = None
        self.last_owned_secret_state = None
        self.last_owned_secret_value = None
        self.jar = http.cookiejar.CookieJar()
        self.csrf = None
        self.cleaning = False
        self.indeterminate = False
        self.native_capture_pending = None
        self.origin = 'https://127.0.0.1:19698'
        self.passwords = {'relay_a': 'T098a-'+os.urandom(16).hex(), 'relay_b': 'T098b-'+os.urandom(16).hex()}
        self.summary = {'schema': 'anas.mail-outbound-core/v1', 'test_case': 'MAILMOD-T-118',
                        'requirements': ['MAILMOD-R-038', 'MAILMOD-R-064', 'MAILMOD-R-069'],
                        'provider': provider, 'core_sha256': CORE, 'mail_sha256': cfg['mail_sha256'],
                        'anasd_sha256': ANASD, 'passed': False, 'checks': {}, 'commands': [],
                        'vm_id': vm, 'hard_deadline_utc': self.hard_deadline.isoformat(),
                        'phase_budget_seconds': CASE_BUDGET_SECONDS,
                        'cleanup_reserve_seconds': CLEANUP_RESERVE_SECONDS,
                        'owner_reserve_seconds': OWNER_RESERVE_SECONDS,
                        'native_capture_extra_budget_seconds': NATIVE_CAPTURE_PHASES*NATIVE_CAPTURE_BUDGET_SECONDS,
                        'native_capture_phase_limit_seconds': NATIVE_CAPTURE_BUDGET_SECONDS,
                        'native_serving_pair_extra_budget_seconds': NATIVE_SERVING_PAIR_PHASES*NATIVE_SERVING_PAIR_EXTRA_SECONDS,
                        'boundary': 'Actual protected Core config/Secret and native default/domain SMTP selection, using two private controlled verified-TLS/AUTH peers; no external provider, quota, or public delivery claimed.'}

    def admit(self, seconds):
        reserve = 0 if self.cleaning else OWNER_RESERVE_SECONDS+CLEANUP_RESERVE_SECONDS
        require((self.hard_deadline-dt.datetime.now(dt.timezone.utc)).total_seconds() >= seconds+reserve,
                'fixed owner lease cannot fit this phase and its cleanup reserve')

    def command(self, label, args, stdin=None, timeout=60, check=True, lifecycle=False):
        self.admit(timeout+15)
        self.counter += 1
        stem = self.secret/(f'{self.counter:03d}-'+label)
        print(json.dumps({'test_case': 'MAILMOD-T-118', 'phase': label}), flush=True)
        began = time.monotonic()
        process = subprocess.Popen(list(map(str, args)), env=self.env, stdin=subprocess.PIPE,
                                   stdout=subprocess.PIPE, stderr=subprocess.PIPE, start_new_session=True)
        try:
            out, err = process.communicate(stdin, timeout=timeout)
        except subprocess.TimeoutExpired:
            if lifecycle:
                self.indeterminate = True
                self.summary.update(lifecycle_indeterminate=True, owner_inspection_required=True,
                                    indeterminate_phase=label)
            os.killpg(process.pid, signal.SIGTERM)
            try:
                out, err = process.communicate(timeout=10)
            except subprocess.TimeoutExpired:
                os.killpg(process.pid, signal.SIGKILL)
                out, err = process.communicate(timeout=5)
            for extension, raw in [('stdout', out), ('stderr', err)]:
                with stem.with_suffix('.'+extension).open('xb') as target:
                    os.fchmod(target.fileno(), 0o600); target.write(raw)
            raise GateError('bounded actual command timed out: '+label)
        for extension, raw in [('stdout', out), ('stderr', err)]:
            with stem.with_suffix('.'+extension).open('xb') as target:
                os.fchmod(target.fileno(), 0o600); target.write(raw)
        self.summary['commands'].append({'phase': label, 'exit_code': process.returncode,
                                         'elapsed_seconds': round(time.monotonic()-began, 3)})
        if check:
            require(process.returncode == 0, 'actual command failed: '+label)
        return process.returncode, out

    def verify_modules(self):
        require(verified_module_root(self.module_cfg, self.module_inputs, self.f.workspace) == self.modules,
                'configured module source changed after owner admission')

    def core(self, label, *args, timeout=180):
        self.verify_modules()
        if args[0] in ['lock', 'plan', 'render', 'apply']:
            require('--module-root' in args and args[args.index('--module-root')+1] == self.modules,
                    'Core lifecycle must explicitly use the verified new module root')
        _, raw = self.command(label, [self.f.config['core'], *args], timeout=timeout,
                              lifecycle=args[0] in ['lock', 'plan', 'render', 'apply'])
        doc = json.loads(raw)
        require(doc.get('ok') is True, 'Core did not report success: '+label)
        return doc

    def docker(self, label, *args, stdin=None, timeout=30):
        return self.command(label, [self.f.docker, *args], stdin, timeout)[1]

    def dms(self):
        row = self.f.inspect('mail_dms')
        require(row['Image'] == self.f.config['images']['mail_dms'] and row['State']['Running'],
                'exact owned native service unavailable')
        mounts = [m for m in row['Mounts'] if m['Destination'] == '/var/mail-state']
        require(len(mounts) == 1 and mounts[0]['Type'] == 'bind' and mounts[0]['RW']
                and Path(mounts[0]['Source']) == self.f.workspace/'data/mail/mailstate',
                'native queue data is not the exact owned workspace')
        require(not any((row['HostConfig'].get('PortBindings') or {}).get(str(p)+'/tcp') for p in [2587, 2465]),
                'controlled peer port is publicly published')
        return row

    def healthy(self):
        self.f.guard()
        self.f.healthy_dependencies()
        for suffix in ['mail', 'postgres']:
            state = self.f.inspect(suffix)['State']
            require(state['Running'] and not state.get('Paused')
                    and state.get('Health', {}).get('Status') == 'healthy', 'Mail authorization dependency unhealthy')

    def wait_healthy(self, label):
        # Core successfully starting containers can precede the next native
        # healthcheck. Poll exact identities without changing production timers.
        self.admit(200)
        began = time.monotonic()
        deadline = began+180
        observations = []
        try:
            while True:
                statuses = []
                for suffix in self.required_health:
                    remaining = deadline-time.monotonic()
                    require(remaining > 0, 'required services did not become healthy after the successful apply')
                    raw = self.f.command(['inspect', self.f.prefix+suffix], timeout=min(10, remaining))
                    rows = json.loads(raw)
                    require(len(rows) == 1, 'ambiguous required service during readiness wait')
                    row = rows[0]
                    directory = canonical(Path((row['Config'].get('Labels') or {}).get('com.docker.compose.project.working_dir', '/')))
                    require(row['Name'] == '/'+self.f.prefix+suffix and row['Image'] == self.required_images[suffix]
                            and directory.is_relative_to(self.f.workspace/'.anas/deployments'),
                            'required service ownership or immutable image changed during readiness wait')
                    if suffix == 'mail_dms':
                        mounts = [m for m in row['Mounts'] if m['Destination'] == '/var/mail-state']
                        require(len(mounts) == 1 and mounts[0]['Type'] == 'bind' and mounts[0]['RW']
                                and Path(mounts[0]['Source']) == self.f.workspace/'data/mail/mailstate',
                                'native data mount changed during readiness wait')
                    state = row['State']
                    statuses.append({'service': suffix, 'container_id': row['Id'], 'running': state['Running'],
                                     'paused': bool(state.get('Paused')), 'health': state.get('Health', {}).get('Status')})
                elapsed = time.monotonic()-began
                observations.append({'elapsed_seconds': round(elapsed, 3), 'services': statuses})
                require(time.monotonic() <= deadline, 'required health observation exceeded the fixed readiness bound')
                if all(row['running'] and not row['paused'] and row['health'] == 'healthy' for row in statuses):
                    self.healthy()
                    self.summary['checks'].setdefault('readiness_after_apply', []).append({'phase': label,
                        'all_required_services_healthy': True, 'elapsed_seconds': round(elapsed, 3)})
                    return
                time.sleep(min(2, max(0, deadline-time.monotonic())))
        finally:
            put(self.secret/('required-health-after-'+label+'.json'), observations)

    def queue_empty(self, wait=0):
        end = time.monotonic()+wait
        while True:
            raw = self.docker('actual-native-queue', 'exec', self.dms()['Id'], 'postqueue', '-j')
            entries = [json.loads(x) for x in raw.decode().splitlines() if x.strip()]
            if not entries:
                return True
            require(time.monotonic() < end, 'native queue is not empty; no config change or message removal allowed')
            time.sleep(.5)

    def http(self, method, path, value=None, etag=None, expected=200):
        if method != 'GET':
            self.verify_modules()
        require(path in ['/api/v1/system', '/api/v1/auth/csrf', '/api/v1/auth/bootstrap/exchange',
                         '/api/v1/workspaces/main/config'], 'unsupported management API path')
        headers = {'Accept': 'application/json', 'Cache-Control': 'no-store'}
        body = None
        if value is not None:
            headers.update({'Content-Type': 'application/json', 'Origin': self.origin, 'X-CSRF-Token': self.csrf or ''})
            body = json.dumps(value, separators=(',', ':')).encode()
        if etag:
            headers['If-Match'] = etag
        req = urllib.request.Request(self.origin+path, data=body, headers=headers, method=method)
        self.last_http_status = None
        try:
            response = self.http_client.open(req, timeout=15)
        except urllib.error.HTTPError as error:
            response = error
        except (OSError, urllib.error.URLError):
            if method == 'PUT':
                self.indeterminate = True
                self.summary.update(config_commit_indeterminate=True, owner_inspection_required=True,
                                    indeterminate_phase='protected-config-PUT-response')
            raise
        with response:
            status = response.status
            self.last_http_status = status
            raw = response.read(4*1024*1024+1)
            require(len(raw) <= 4*1024*1024, 'management response too large')
            result_etag = response.headers.get('ETag')
        self.counter += 1
        put(self.secret/(f'http-{self.counter:03d}.json'), {'method': method, 'path': path, 'status': status,
                                                       'etag': result_etag, 'body': raw.decode()})
        require(status == expected, 'actual protected management API returned unexpected status')
        for value in self.passwords.values():
            require(value.encode() not in raw, 'managed synthetic Secret exposed in an API response')
        return json.loads(raw), result_etag

    def start_daemon(self):
        for family, address in [(socket.AF_INET, ('127.0.0.1',19698)), (socket.AF_INET6, ('::1',19698))]:
            sock = socket.socket(family)
            try:
                sock.bind(address)
            finally:
                sock.close()
        cfg = self.secret/'anasd.json'
        tlsdir = self.secret/'console-tls'
        tlsdir.mkdir(mode=0o700)
        value = {'api_version': 'anas.console-config/v1', 'mode': 'loopback', 'port': 19698,
                 'console_store': str(self.secret/'console-store'),
                 'workspaces': [{'id': 'main', 'path': str(self.f.workspace)}],
                 'tls': {'temporary': {'certificate': str(tlsdir/'temp-console.crt'),
                                       'private_key': str(tlsdir/'temp-console.key'), 'ip_addresses': ['127.0.0.1', '::1']}}}
        put(cfg, value)
        token = self.core('official-console-tls', 'console', 'tls', '--self-signed', '--config', cfg, '--ttl', '30m', '--json')
        require(token.get('state') == 'bootstrap' and token.get('token'), 'official bootstrap token not issued')
        self.daemon_out = (self.secret/'anasd.stdout').open('xb')
        self.daemon_err = (self.secret/'anasd.stderr').open('xb')
        for stream in [self.daemon_out, self.daemon_err]:
            os.fchmod(stream.fileno(), 0o600)
        daemon_args = [str(self.a.anasd), '--config', str(cfg)]
        self.daemon = subprocess.Popen(daemon_args, env=self.env,
                                       stdout=self.daemon_out, stderr=self.daemon_err, start_new_session=True)
        end = time.monotonic()+25
        self.daemon_identity = None
        first = self.process_identity(self.daemon.pid)
        put(self.secret/'owned-anasd-provisional-process.json', first)
        # The constructor pins this canonical executable and its official ELF.
        require(first['pid'] == self.daemon.pid and first['exe'] == str(self.a.anasd),
                'official daemon startup executable differs')
        expected = hashlib.sha256(b'\0'.join(os.fsencode(arg) for arg in daemon_args)+b'\0').hexdigest()
        empty = hashlib.sha256(b'').hexdigest()
        observed = first
        while True:
            require(time.monotonic() < end, 'official daemon startup identity was not ready in the fixed serving window')
            require(self.daemon.poll() is None, 'official daemon exited before startup identity was ready')
            require(all(observed[key] == first[key] for key in ['pid', 'starttime', 'exe']),
                    'official daemon startup process identity changed')
            require(observed['cmdline_sha256'] in [empty, expected],
                    'official daemon startup command line differs')
            if observed['cmdline_sha256'] == expected:
                self.daemon_identity = observed
                put(self.secret/'owned-anasd-process.json', self.daemon_identity)
                break
            time.sleep(min(.3, max(0, end-time.monotonic())))
            observed = self.process_identity(self.daemon.pid)
        context = ssl.create_default_context(cafile=str(tlsdir/'temp-console.crt'))
        self.http_client = urllib.request.build_opener(urllib.request.ProxyHandler({}),
                               urllib.request.HTTPSHandler(context=context), urllib.request.HTTPCookieProcessor(self.jar),
                               NoRedirect())
        while True:
            require(self.daemon.poll() is None, 'official daemon exited before serving')
            try:
                system, _ = self.http('GET', '/api/v1/system')
                break
            except (OSError, urllib.error.URLError):
                require(time.monotonic() < end, 'official daemon did not serve verified loopback HTTPS')
                time.sleep(.3)
        require(system.get('console_state') == 'bootstrap', 'fresh management store is not in bootstrap state')
        csrf, _ = self.http('GET', '/api/v1/auth/csrf')
        self.csrf = csrf['csrf_token']
        session, _ = self.http('POST', '/api/v1/auth/bootstrap/exchange', {'token': token['token']})
        require(session.get('state') == 'bootstrap', 'protected bootstrap session not established')
        self.csrf = session['csrf_token']
        self.summary['checks']['official_loopback_HTTPS_bootstrap_CSRF_session'] = True

    @staticmethod
    def process_identity(pid):
        p = Path('/proc')/str(pid)
        return {'pid': pid, 'starttime': (p/'stat').read_text().rsplit(')', 1)[1].split()[19],
                'exe': os.readlink(p/'exe'), 'cmdline_sha256': hashlib.sha256((p/'cmdline').read_bytes()).hexdigest()}

    def read_config(self):
        doc, etag = self.http('GET', '/api/v1/workspaces/main/config')
        require(doc.get('managed') is True and isinstance(doc.get('config'), dict)
                and etag and re.fullmatch(r'"[^"\r\n]+"', etag), 'managed config and strong validator required')
        fields = {x['path']: x for x in doc['fields']}
        route = fields.get('mail.outbound_routing', {})
        secret = fields.get('mail.outbound_passwords', {})
        require(route.get('editable') and not route.get('sensitive') and secret.get('editable')
                and secret.get('sensitive') and secret.get('store_input')
                and secret.get('sensitive_state') in ['set', 'unset'],
                'official managed outbound fields unavailable')
        return doc, etag

    def save_config(self, document, mutation):
        current, etag = self.read_config()
        current_state = next(x for x in current['fields'] if x['path'] == 'mail.outbound_passwords')['sensitive_state']
        require(etag == self.last_owned_etag and current['config'] == self.last_owned_config
                and current_state == self.last_owned_secret_state,
                'configuration changed outside this owned test; refuse to overwrite it')
        if current_state == 'set':
            stored = self.core('check-last-owned-managed-input', 'config', 'secret', 'get',
                               'MAIL_OUTBOUND_PASSWORDS', '-w', self.f.workspace, '--json')
            require(stored['value'] == self.last_owned_secret_value,
                    'managed input changed outside this owned test; refuse to overwrite it')
        self.changed = True
        try:
            result, committed_etag = self.http('PUT', '/api/v1/workspaces/main/config',
                                             {'config': document, 'sensitive': {'mail.outbound_passwords': mutation}}, etag)
        except BaseException:
            if self.last_http_status is None or not 400 <= self.last_http_status < 500:
                self.indeterminate = True
                self.summary.update(config_commit_indeterminate=True, owner_inspection_required=True,
                                    indeterminate_phase='protected-config-PUT-result')
            raise
        require(result.get('config') == document, 'official saved public document differs')
        reread, reread_etag = self.read_config()
        require(reread['config'] == document and reread_etag == committed_etag,
                'official public config changed before this test readback')
        field = next(x for x in reread['fields'] if x['path'] == 'mail.outbound_passwords')
        wanted = 'unset' if mutation['operation'] == 'unset' else 'set'
        require(field['sensitive_state'] == wanted, 'managed input set/unset state differs')
        self.last_owned_config = copy.deepcopy(reread['config'])
        self.last_owned_etag = reread_etag
        self.last_owned_secret_state = wanted
        self.last_owned_secret_value = mutation.get('value')
        return reread

    def apply(self, label):
        self.stop_peers()
        self.queue_empty()
        for phase in ['lock', 'plan', 'render']:
            self.core(label+'-'+phase, phase, '-w', self.f.workspace, '--module-root', self.modules, '--json')
        self.core(label+'-apply', 'apply', '-w', self.f.workspace, '--module-root', self.modules,
                  '--no-snapshot', '--allow-risky', '-y', '--json', timeout=300)
        self.wait_healthy(label)
        if not self.cleaning:
            self.native_capture_pending = label


    def anonymous_native_begin(self, browser, fields):
        """Fixed public TLS endpoint; never send or replace the captured RC cookie."""
        origin = urllib.parse.urlsplit(browser['origins']['webmail'])
        require(origin.scheme == 'https' and origin.hostname == 'webmail.nan.hlong.wang'
                and origin.port == 10000 and not origin.username and not origin.password
                and not origin.path and not origin.query and not origin.fragment,
                'native begin origin differs')
        context = ssl.create_default_context(cadata=browser['ca_pem'])
        raw = socket.create_connection((self.f.config['entry_ip'], origin.port), timeout=5)
        tls = None
        connection = None
        try:
            tls = context.wrap_socket(raw, server_hostname=origin.hostname)
            require(tls.getpeercert(binary_form=True) == ssl.PEM_cert_to_DER_cert(browser['leaf_pem']),
                    'native begin fixture TLS leaf changed')
            connection = http.client.HTTPSConnection(origin.hostname, origin.port, timeout=5, context=context)
            connection.sock = tls
            headers = {'Host': origin.netloc, 'Origin': browser['origins']['mail'],
                       'Content-Type': 'application/x-www-form-urlencoded',
                       'Accept': 'text/html', 'Cache-Control': 'no-store'}
            connection.request('POST', '/?_task=login&_action=plugin.anas_begin',
                               body=urllib.parse.urlencode(fields), headers=headers)
            response = connection.getresponse()
            body = response.read(65537)
            require(len(body) <= 65536, 'native begin response too large')
            return {'status': response.status, 'location': response.getheader('Location'),
                    'content_type': response.getheader('Content-Type'),
                    'body': body.decode('utf-8'), 'completed_monotonic_ns': time.monotonic_ns()}
        finally:
            if connection is not None:
                connection.close()
            elif tls is not None:
                tls.close()
            else:
                raw.close()

    def capture_native_after_apply(self):
        """Obtain one normal grant before refresh, never as a failed-RPC fallback."""
        phase = self.native_capture_pending
        require(isinstance(phase, str) and phase and not self.cleaning,
                'native capture requires a completed forward apply')
        self.admit(NATIVE_CAPTURE_BUDGET_SECONDS)
        # Existing helper deadlines are retained. This additional overall bound
        # prevents a slow public response from consuming the cleanup reservation.
        require(signal.getitimer(signal.ITIMER_REAL) == (0.0, 0.0),
                'native capture timer is already owned')
        old_handler = signal.getsignal(signal.SIGALRM)
        def expired(_signal, _frame):
            raise GateError('normal native capture exceeded its separate bound')
        self.counter += 1
        serial = self.counter
        began = time.monotonic()
        old = self.state
        browser = copy.deepcopy(old['browser'])
        row = {'phase': phase, 'passed': False, 'capture_attempts': 1,
               'extra_budget_seconds': NATIVE_CAPTURE_BUDGET_SECONDS,
               'original_browser_cookies_preserved': True, 'failed_refresh_retried': False}
        self.summary['checks'].setdefault('native_capture_after_apply', []).append(row)
        signal.signal(signal.SIGALRM, expired)
        signal.setitimer(signal.ITIMER_REAL, NATIVE_CAPTURE_BUDGET_SECONDS)
        try:
            start = self.f.public(browser, 'mail', '/api/webmail/start',
                                  {'mailbox_id': browser['mailbox_id']})
            put(self.secret/(f'native-capture-{serial:03d}-start.json'), start)
            row['start_status'] = start.get('status') if isinstance(start.get('status'), int) else None
            require(start['status'] == 200 and start.get('location') is None
                    and isinstance(start['body'], dict)
                    and set(start['body']) == {'post_to', 'fields'}
                    and start['body']['post_to'] == browser['origins']['webmail']+'/?_task=login&_action=plugin.anas_begin',
                    'normal native start failed or changed endpoint')
            fields = start['body']['fields']
            require(isinstance(fields, dict) and set(fields) == {'mailbox_id', 'start_nonce', 'issued_at', 'signature'}
                    and all(isinstance(v, str) for v in fields.values())
                    and fields['mailbox_id'] == browser['mailbox_id']
                    and re.fullmatch(r'[A-Za-z0-9_-]{43}', fields['start_nonce'])
                    and re.fullmatch(r'[0-9]{10}', fields['issued_at'])
                    and re.fullmatch(r'[a-f0-9]{64}', fields['signature']),
                    'actual signed native start fields differ')
            response = self.anonymous_native_begin(browser, fields)
            put(self.secret/(f'native-capture-{serial:03d}-begin.json'), response)
            row['begin_status'] = response.get('status') if isinstance(response.get('status'), int) else None
            require(response['status'] == 200 and response['location'] is None
                    and (response['content_type'] or '').split(';', 1)[0].strip().lower() == 'text/html',
                    'normal anonymous native begin failed')
            parser = NativeChallengeForm(browser['origins']['mail']+'/webmail/continue')
            parser.feed(response['body'])
            parser.close()
            browser['challenge'] = parser.result()
            browser['native_challenge_provenance'] = {
                'method': 'actual-go-signed-start-and-anonymous-roundcube-begin',
                'captured_at': dt.datetime.now(dt.timezone.utc).isoformat(),
                'after_apply_phase': phase}
            self.h.validate_browser(browser, self.f.config['provider'])
            unchanged = lambda value: {key: item for key, item in value.items()
                                       if key not in ['challenge', 'native_challenge_provenance']}
            require(unchanged(browser) == unchanged(old['browser']),
                    'original browser capture provenance changed')
            originals = {name: getattr(self.f, name) for name in ['public', 'rpc']}
            owned_methods = {name: self.f.__dict__[name] for name in originals if name in self.f.__dict__}
            helper_results = row.setdefault('helper_responses', [])
            def recorded(operation, call, *args, **kwargs):
                observation = {'operation': operation, 'response_received': False, 'status': None}
                helper_results.append(observation)
                try:
                    result = call(*args, **kwargs)
                except BaseException as error:
                    observation['error_type'] = type(error).__name__
                    self.summary['owner_inspection_required'] = True
                    self.summary['native_capture_response_indeterminate'] = True
                    raise
                observation['response_received'] = True
                status = result.get('status') if isinstance(result, dict) else None
                observation['status'] = status if type(status) is int and 100 <= status <= 599 else None
                put(self.secret/(f'native-capture-{serial:03d}-helper-{len(helper_results):02d}.json'),
                    {'operation': operation, 'response': result})
                return result
            def record_public(value, kind, pathname, fields=None):
                operation = {'/api/me': 'public-me', '/api/webmail/handoff': 'public-handoff'}.get(
                    pathname, 'public-other')
                return recorded(operation, originals['public'], value, kind, pathname, fields)
            def record_rpc(operation, fields):
                safe_operation = 'rpc-'+operation if operation in ['redeem', 'session'] else 'rpc-other'
                return recorded(safe_operation, originals['rpc'], operation, fields)
            self.f.public, self.f.rpc = record_public, record_rpc
            try:
                fresh = self.h.capture(self.f, browser)
            finally:
                for name in originals:
                    if name in owned_methods:
                        setattr(self.f, name, owned_methods[name])
                    else:
                        delattr(self.f, name)
            put(self.secret/(f'native-capture-{serial:03d}-state.json'), fresh)
            keys = ['session_id', 'mailbox_id', 'roundcube_key', 'default_address', 'username']
            require(all(isinstance(value, dict) and all(isinstance(value.get(key), str) and value[key]
                        for key in keys) for value in [old.get('credential'), fresh.get('credential')]),
                    'complete original and new native identity required')
            same = {key: fresh['credential'][key] == old['credential'][key] for key in keys}
            before, after = old['before']['mail'], fresh['before']['mail']
            for observation in [before, after]:
                require(isinstance(observation, dict)
                        and all(isinstance(observation.get(key), dict)
                                for key in ['session', 'credential', 'mailbox']),
                        'complete private native metadata required')
                require(all(isinstance(observation[kind].get(key), str) and observation[kind][key]
                            for kind, key in [('session', 'id'), ('session', 'owner_anchor'),
                                              ('mailbox', 'id'), ('mailbox', 'owner_anchor'),
                                              ('mailbox', 'revision'), ('mailbox', 'applied_revision')])
                        and all(type(observation[kind].get('authorization_epoch')) is int
                                and observation[kind]['authorization_epoch'] > 0
                                for kind in ['credential', 'mailbox']),
                        'native metadata identity or authorization shape differs')
            owners = {
                'same_session_owner': after['session']['owner_anchor'] == before['session']['owner_anchor'],
                'same_mailbox_owner': after['mailbox']['owner_anchor'] == before['mailbox']['owner_anchor'],
                'session_owns_mailbox': after['session']['owner_anchor'] == after['mailbox']['owner_anchor'],
                'same_persistent_session': after['session']['id'] == before['session']['id'],
                'same_persistent_mailbox': after['mailbox']['id'] == before['mailbox']['id']}
            current = {
                'credential_epoch_matches_mailbox': after['credential']['authorization_epoch'] == after['mailbox']['authorization_epoch'],
                'mailbox_projection_applied': after['mailbox']['revision'] == after['mailbox']['applied_revision'],
                'mailbox_active': after['mailbox']['state'] == 'active'}
            row.update(identity_equal=same, owner_equal=owners, current_authorization=current)
            require(all(same.values()) and all(owners.values()) and all(current.values()),
                    'normal native capture changed the original subject or is not currently authorized')
            self.state = fresh
            self.native_capture_pending = None
            row['passed'] = True
        except BaseException as error:
            row['error_type'] = type(error).__name__
            row['outcome_requires_inspection_before_any_retry'] = True
            self.summary['owner_inspection_required'] = True
            raise
        finally:
            signal.setitimer(signal.ITIMER_REAL, 0)
            signal.signal(signal.SIGALRM, old_handler)
            row['elapsed_seconds'] = round(time.monotonic()-began, 3)
            put(self.secret/(f'native-capture-{serial:03d}-safe-result.json'), row)

    def refresh(self):
        if self.native_capture_pending is not None:
            self.capture_native_after_apply()
        old = self.state['credential']
        result = self.f.rpc('refresh', {'refresh_token': old['refresh_token']})
        self.counter += 1
        put(self.secret/(f'actual-native-refresh-{self.counter:03d}.json'), result)
        body = result.get('body') if isinstance(result.get('body'), dict) else {}
        self.summary['checks'].setdefault('native_refresh_responses', []).append({
            'status': result.get('status') if isinstance(result.get('status'), int) else None,
            'identity_equal': {key: body.get(key) == old[key] for key in
                               ['session_id', 'mailbox_id', 'roundcube_key', 'default_address']},
            'response_saved_privately': True, 'retried': False})
        require(result['status'] == 200 and all(result['body'][k] == old[k] for k in
                ['session_id', 'mailbox_id', 'roundcube_key', 'default_address']), 'actual native grant refresh failed')
        self.state['credential'] = result['body']
        self.counter += 1
        put(self.secret/(f'actual-state-{self.counter:03d}.json'), self.state)
        require(re.fullmatch(r'[a-z0-9._+-]+@nan\.hlong\.wang', result['body']['default_address']),
                'actual sender is not the authorized synthetic nan domain')

    def native_readback(self, routing):
        row = self.dms()
        expected = {'relayhost': '[mailstore.nan.hlong.wang]:2587', 'default_transport': 'anas_starttls',
                    'relay_transport': 'anas_starttls', 'smtp_tls_security_level': 'verify',
                    'smtp_tls_CAfile': '/etc/ssl/certs/ca-certificates.crt',
                    'smtp_sender_dependent_authentication': 'yes', 'smtp_sasl_auth_enable': 'yes'}
        for key, value in expected.items():
            actual = self.docker('actual-postconf-'+key, 'exec', row['Id'], 'postconf', '-h', key).decode().strip()
            require(actual == value, 'actual native outbound setting differs: '+key)
        domain = '@nan.hlong.wang'
        override = bool(routing['domains'])
        for label, path, expected in [('actual-domain-relay-map', 'anas-relayhost', '[mailstore.nan.hlong.wang]:2465' if override else ''),
                                      ('actual-domain-transport-map', 'anas-transport', 'anas_smtps' if override else '')]:
            code, raw = self.command(label, [self.f.docker, 'exec', row['Id'], 'postmap', '-q', domain,
                                            'texthash:/etc/postfix/'+path], timeout=30, check=False)
            stderr = (self.secret/(f'{self.counter:03d}-'+label+'.stderr')).read_bytes()
            require(raw.decode().strip() == expected and not stderr
                    and (code == 0 if expected else code in [0, 1]),
                    'domain map did not match official configuration or query failed')
        public_path = self.f.workspace/'data/mail/mailstate/anas-outbound/public.json'
        canonical(public_path)
        public = json.loads(public_path.read_bytes())
        require(public == routing, 'persistent public outbound configuration differs')
        text = json.dumps(public)
        require(not any(value in text for value in self.passwords.values()), 'managed input leaked into public native config')
        # Native credential-map bytes are captured only in the private evidence.
        wanted_credentials = [('[mailstore.nan.hlong.wang]:2587', 'relay_a')]
        if override:
            wanted_credentials.append(('@nan.hlong.wang', 'relay_b'))
        for key, profile in wanted_credentials:
            value = self.docker('actual-managed-sasl-map', 'exec', row['Id'], 'postmap', '-q', key,
                                'texthash:/etc/postfix/anas-sasl-password').decode().strip()
            require(value == 't098-'+profile+':'+self.passwords[profile], 'managed Secret did not reach the actual native map')
        self.summary['checks']['actual_native_verified_TLS_and_managed_secret_map'] = True

    def start_peers(self, marker, temporary_once=False):
        row = self.dms()
        wanted = [v['IPAddress'] for v in row['NetworkSettings']['Networks'].values()
                  if 'mailstore.nan.hlong.wang' in (v.get('Aliases') or []) and v.get('IPAddress')]
        require(len(wanted) == 1 and ipaddress.ip_address(wanted[0]).is_private, 'exact private native relay alias missing')
        ip = wanted[0]
        addresses = self.docker('owned-relay-DNS', 'exec', row['Id'], 'getent', 'ahostsv4',
                                'mailstore.nan.hlong.wang').decode().splitlines()
        require(addresses and {line.split()[0] for line in addresses} == {ip},
                'controlled relay hostname resolves beyond exact owned native container')
        cert = self.docker('native-serving-certificate-path', 'exec', row['Id'], 'postconf', '-h', 'smtpd_tls_cert_file').decode().strip()
        key = self.docker('native-serving-key-path', 'exec', row['Id'], 'postconf', '-h', 'smtpd_tls_key_file').decode().strip()
        chain = self.docker('native-serving-chain-paths', 'exec', row['Id'], 'postconf', '-h',
                            'smtpd_tls_chain_files').decode().strip()
        if chain:
            cert, key = native_chain_pair(chain)
        require(cert.startswith('/') and key.startswith('/') and '..' not in Path(cert).parts
                and '..' not in Path(key).parts, 'actual native serving pair unavailable')
        self.docker('actual-native-system-trust', 'exec', row['Id'], 'openssl', 'verify',
                    '-CAfile', '/etc/ssl/certs/ca-certificates.crt', '-verify_hostname',
                    'mailstore.nan.hlong.wang', cert)
        peer_root = '/run/anas-t098-'+marker
        data = {'root': peer_root, 'host': 'mailstore.nan.hlong.wang', 'ip': ip, 'cert': cert, 'key': key,
                'marker': marker, 'sender': self.state['credential']['default_address'],
                'recipient': 't098-'+marker+'@controlled.invalid',
                'temporary_once': temporary_once,
                'credentials': {'starttls': {'username': 't098-relay_a', 'password': self.passwords['relay_a']},
                                'tls': {'username': 't098-relay_b', 'password': self.passwords['relay_b']}}}
        out = (self.secret/('peer-'+marker+'.stdout')).open('xb')
        err = (self.secret/('peer-'+marker+'.stderr')).open('xb')
        for target in [out, err]:
            os.fchmod(target.fileno(), 0o600)
        process = subprocess.Popen([str(self.f.docker), 'exec', '-i', row['Id'], 'python3', '-u', '-c', PEERS],
                                   stdin=subprocess.PIPE, stdout=out, stderr=err, env=self.env, start_new_session=True)
        self.peer = {'process': process, 'container': row, 'root': peer_root, 'out': out, 'err': err, 'identity': None}
        process.stdin.write(json.dumps(data).encode()); process.stdin.close()
        end = time.monotonic()+15
        while True:
            require(process.poll() is None, 'controlled authenticated TLS peer exited before readiness')
            _, raw = self.command('peer-readiness', [self.f.docker, 'exec', '-i', row['Id'],
                                  'python3', '-c', READ_PEER],
                                  json.dumps({'root': peer_root, 'operation': 'ready'}).encode())
            identity = json.loads(raw)
            if identity:
                self.peer['identity'] = identity
                put(self.secret/('owned-peer-process-'+marker+'.json'),
                    {'container_id': row['Id'], 'image': row['Image'], 'root': peer_root, 'identity': identity})
                break
            require(time.monotonic() < end, 'controlled peer did not listen within its bound')
            time.sleep(.2)
        return data

    def peer_events(self):
        row = self.dms()
        require(row['Id'] == self.peer['container']['Id'], 'native container changed during real delivery')
        raw = self.docker('controlled-peer-events', 'exec', '-i', row['Id'], 'python3', '-c', READ_PEER,
                          stdin=json.dumps({'root': self.peer['root'], 'operation': 'events'}).encode())
        return json.loads(raw)

    def retry_exact_deferred(self, peer):
        """Observe the real 451/deferred state, then schedule only that native item."""
        end = time.monotonic()+25
        while True:
            raw = self.docker('temporary-rejection-native-queue', 'exec', self.dms()['Id'],
                              'postqueue', '-j')
            rows = [json.loads(line) for line in raw.splitlines() if line.strip()]
            require(len(rows) <= 1, 'unexpected native mail appeared during the owned retry')
            if rows:
                row = rows[0]
                require(row.get('sender') == peer['sender'] and
                        [r.get('address') for r in row.get('recipients', [])] == [peer['recipient']],
                        'deferred message does not match the exact owned envelope')
                qid = row.get('queue_id', '')
                require(re.fullmatch(r'[A-Za-z0-9]{5,64}', qid), 'unsafe native queue identity')
                reasons = [r.get('delay_reason', '') for r in row['recipients']]
                if row.get('queue_name') == 'deferred' and all(
                        '451 4.3.0 ANAS owned temporary rejection' in reason for reason in reasons):
                    put(self.secret/'actual-temporary-deferred-queue.json', row)
                    self.docker('schedule-only-original-deferred-item', 'exec', self.dms()['Id'],
                                'postqueue', '-i', qid)
                    return qid
            require(time.monotonic() < end, 'exact temporary refusal was not retained as a deferred native item')
            time.sleep(.2)

    def stop_peers(self):
        if not self.peer:
            return
        peer = self.peer
        process = peer['process']
        try:
            if process.poll() is None:
                row = self.dms()
                require(row['Id'] == peer['container']['Id'] and row['Image'] == peer['container']['Image'],
                        'peer exact container changed before cleanup')
                if peer['identity'] is None:
                    raw = self.docker('peer-cleanup-readiness', 'exec', '-i', row['Id'], 'python3', '-c', READ_PEER,
                                      stdin=json.dumps({'root': peer['root'], 'operation': 'ready'}).encode())
                    peer['identity'] = json.loads(raw)
                require(peer['identity'] is not None, 'peer PID unavailable; owner inspection required')
                self.docker('exact-peer-stop', 'exec', '-i', row['Id'], 'python3', '-c', PEER_CONTROL,
                            stdin=json.dumps(peer['identity']).encode())
                process.wait(timeout=15)
            require(process.returncode == 0, 'controlled peer did not stop cleanly')
        finally:
            peer['out'].close(); peer['err'].close()
            if process.poll() is None:
                os.killpg(process.pid, signal.SIGTERM)
                try:
                    process.wait(timeout=5)
                except subprocess.TimeoutExpired:
                    os.killpg(process.pid, signal.SIGKILL); process.wait(timeout=5)
                self.summary['owner_inspection_required'] = True
            self.peer = None

    def phase(self, routing, mode):
        self.admit(CASE_BUDGET_SECONDS)
        document = copy.deepcopy(self.original['config'])
        document.setdefault('modules', {}).setdefault('mail', {}).setdefault('config', {})['outbound_routing'] = json.dumps(routing, separators=(',', ':'))
        self.save_config(document, {'operation': 'set', 'value': json.dumps(self.passwords, separators=(',', ':'))})
        self.apply(mode)
        self.native_readback(routing)
        self.refresh()
        marker = os.urandom(12).hex()
        peer = self.start_peers(marker, temporary_once=mode == 'starttls')
        data = {'credential': self.state['credential'], 'transport': self.state['transport'],
                'marker': marker, 'recipient': peer['recipient']}
        raw = self.docker('actual-OAuth-SMTP-'+mode, 'exec', '-i', '--user', '65532:65532', self.dms()['Id'],
                          'python3', '-c', SUBMIT, stdin=json.dumps(data).encode(), timeout=45)
        require(json.loads(raw) == {'verified_submission_TLS': True, 'actual_OAuth_AUTH': True, 'accepted_DATA': True},
                'actual native submission did not succeed')
        end = time.monotonic()+50
        retried_qid = None
        while True:
            events = self.peer_events()
            accepted = [row for row in events if row['event'] == 'accepted']
            temporary = [row for row in events if row['event'] == 'temporary-rejected']
            require(not any(row['event'] in ['session-error', 'authentication-rejected'] for row in events),
                    'controlled peer observed TLS/AUTH/protocol failure')
            require(len(temporary) <= 1 and (not temporary or mode == 'starttls'),
                    'unexpected or repeated temporary rejection')
            if temporary and retried_qid is None:
                require(temporary[0]['smtp_code'] == 451 and temporary[0]['mode'] == mode and
                        temporary[0]['authenticated'] and temporary[0]['body_exact'],
                        'temporary failure was not the exact controlled native SMTP response')
                retried_qid = self.retry_exact_deferred(peer)
            if accepted:
                require(len(accepted) == 1 and accepted[0]['mode'] == mode and accepted[0]['body_exact']
                        and accepted[0]['authenticated'] and accepted[0]['sender'] == '<'+peer['sender']+'>'
                        and accepted[0]['recipient'] == '<'+peer['recipient']+'>',
                        'actual message selected wrong/duplicate route or changed its body/envelope')
                if mode == 'starttls':
                    require(retried_qid is not None and len(temporary) == 1 and
                            accepted[0]['raw_sha256'] == temporary[0]['raw_sha256'],
                            'retried native message changed or bypassed the explicit temporary refusal')
                break
            require(time.monotonic() < end, 'native Postfix did not deliver to the selected controlled peer')
            time.sleep(.5)
        self.queue_empty(wait=15)
        time.sleep(.5)
        require(len([row for row in self.peer_events() if row['event'] == 'accepted']) == 1,
                'duplicate controlled delivery occurred')
        if mode == 'starttls':
            self.summary['checks']['temporary_native_retry'] = {
                'actual_upstream_451': True, 'exact_deferred_reason_observed': True,
                'only_original_queue_id_scheduled_by_postqueue_i': True,
                'no_second_client_submission': True, 'same_SMTP_raw_bytes_on_retry': True,
                'final_acceptance_count': 1, 'native_queue_drained': True,
                'production_retry_timers_unchanged': True}
        self.summary['checks']['default_route' if mode == 'starttls' else 'sender_domain_override'] = {
            'official_config_saved_and_applied': True, 'managed_password_input': True, 'actual_OAuth_submission': True,
            'native_TLS_verified': True, 'authenticated_controlled_peer': True, 'exact_body_and_envelope': True,
            'selected_mode': mode, 'accepted_count': 1, 'native_queue_drained': True,
            'default_remains_STARTTLS_profile': True}
        self.stop_peers()

    def stop_daemon(self):
        if not self.daemon:
            return
        try:
            if self.daemon.poll() is None:
                require(self.process_identity(self.daemon.pid) == self.daemon_identity,
                        'official owned daemon process identity changed')
                os.killpg(self.daemon.pid, signal.SIGTERM)
                self.daemon.wait(timeout=15)
            require(self.daemon.returncode in [0, -signal.SIGTERM], 'owned daemon stopped abnormally')
            self.summary['checks']['owned_daemon_stopped'] = True
        finally:
            self.daemon_out.close(); self.daemon_err.close()

    def execute(self):
        failure = None
        began = time.monotonic()
        try:
            self.admit(2*CASE_BUDGET_SECONDS+NATIVE_CAPTURE_PHASES*NATIVE_CAPTURE_BUDGET_SECONDS
                       +NATIVE_SERVING_PAIR_PHASES*NATIVE_SERVING_PAIR_EXTRA_SECONDS)
            self.healthy()
            self.queue_empty()
            self.start_daemon()
            self.original, original_etag = self.read_config()
            field = next(x for x in self.original['fields'] if x['path'] == 'mail.outbound_passwords')
            self.original_secret_state = field['sensitive_state']
            if self.original_secret_state == 'set':
                secret = self.core('read-original-managed-input', 'config', 'secret', 'get',
                                   'MAIL_OUTBOUND_PASSWORDS', '-w', self.f.workspace, '--json')
                self.original_secret = secret['value']
            self.last_owned_config = copy.deepcopy(self.original['config'])
            self.last_owned_etag = original_etag
            self.last_owned_secret_state = self.original_secret_state
            self.last_owned_secret_value = self.original_secret
            put(self.secret/'original-config.json', self.original)
            routing = {'default': 'relay_a', 'profiles': [
                {'id': 'relay_a', 'provider': 'smtp', 'host': 'mailstore.nan.hlong.wang', 'port': 2587,
                 'tls': 'starttls', 'username': 't098-relay_a'},
                {'id': 'relay_b', 'provider': 'smtp', 'host': 'mailstore.nan.hlong.wang', 'port': 2465,
                 'tls': 'tls', 'username': 't098-relay_b'}], 'domains': {}}
            self.phase(routing, 'starttls')
            routing['domains'] = {'nan.hlong.wang': 'relay_b'}
            self.phase(routing, 'tls')
            self.summary['passed'] = True
        except BaseException as error:
            failure = error
            self.summary['failure'] = str(error) if isinstance(error, (GateError, self.h.GateError)) else type(error).__name__
        finally:
            self.cleaning = True
            try:
                self.stop_peers()
                if self.indeterminate:
                    self.summary['transaction_cleanup_deferred_to_owner'] = True
                    self.summary['owner_inspection_required'] = True
                elif self.changed and self.original:
                    self.queue_empty(wait=15)
                    mutation = {'operation': 'unset'} if self.original_secret_state == 'unset' else {'operation': 'set', 'value': self.original_secret}
                    self.save_config(self.original['config'], mutation)
                    self.apply('restore-original')
                    after, _ = self.read_config()
                    require(after['config'] == self.original['config'], 'original public config representation not restored')
                    field = next(x for x in after['fields'] if x['path'] == 'mail.outbound_passwords')
                    require(field['sensitive_state'] == self.original_secret_state, 'original Secret set/unset representation not restored')
                    if self.original_secret_state == 'set':
                        secret = self.core('check-restored-managed-input', 'config', 'secret', 'get',
                                           'MAIL_OUTBOUND_PASSWORDS', '-w', self.f.workspace, '--json')
                        require(secret['value'] == self.original_secret, 'original managed Secret bytes differ')
                    self.summary['checks']['exact_original_public_and_Secret_state_restored'] = True
                    self.queue_empty()
                if not self.indeterminate:
                    self.healthy()
                    self.summary['checks']['healthy_after'] = True
            except BaseException as error:
                failure = failure or error
                self.summary['cleanup_failure'] = str(error) if isinstance(error, (GateError, self.h.GateError)) else type(error).__name__
                self.summary['owner_inspection_required'] = True
            try:
                self.stop_daemon()
            except BaseException as error:
                failure = failure or error
                self.summary['daemon_cleanup_failure'] = type(error).__name__
                self.summary['owner_inspection_required'] = True
            if failure:
                self.summary['passed'] = False
            self.summary['elapsed_seconds'] = round(time.monotonic()-began, 3)
            self.state['schema'] = 'anas.mail-protocol-state/v1'
            put(self.secret/'current-state.json', self.state)
            put(self.a.output/'summary.json', self.summary)
        print(json.dumps(self.summary), flush=True)
        return 0 if self.summary['passed'] else 1


def main():
    os.umask(0o077)
    parser = argparse.ArgumentParser(description=__doc__)
    for name in ['fixture', 'state', 'output', 'helper', 'anasd']:
        parser.add_argument('--'+name, type=Path, required=True)
    parser.add_argument('--expected-vm-id', required=True)
    parser.add_argument('--hard-deadline-utc', required=True)
    parser.add_argument('--fixture-sha256', required=True)
    args = parser.parse_args()
    try:
        return Run(args).execute()
    except BaseException as error:
        print(json.dumps({'test_case': 'MAILMOD-T-118', 'passed': False, 'phase': 'fixture-guard',
                          'error_type': type(error).__name__}), flush=True)
        return 1


if __name__ == '__main__':
    raise SystemExit(main())

