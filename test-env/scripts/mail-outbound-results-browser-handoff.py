#!/usr/bin/env python3
# TEST_CASES: MAILMOD-T-110
"""Fixed two-phase T110 browser handoff; only the sole owner may execute it.

An immutable runtime binding is passed by exact SHA after all source files are
frozen. This data binding avoids a controller/bridge source-hash cycle. Importing
this module performs no I/O. The reviewed candidate refuses runtime execution.
"""
import argparse
import base64
import datetime as dt
import hashlib
import importlib.util
import json
import os
from pathlib import Path
import re
import stat
import time
from urllib.parse import urlsplit

FINAL_INPUTS_FROZEN = True
TEST_CASE = 'MAILMOD-T-110'
ROOT = Path('/Users/whl/Documents/anas/test-env/reports/mail-acceptance-final-20261115-r1')
PHASES = ('before-original-restore', 'after-original-restore')
CAPTURE_SHA = '496d40d969feba268fb5741106ddd444c3432211edf22273c1c7122e898696ba'
OBSERVER_SHA = 'a572badbae3699d81e81a7d3ff7a8d860c2f6d92ffdc1cd1954a235bddf41243'
TRANSPORT_SHA = '675c669e9a02237e242b008d99a3ef3f6cc909e4c8e9fa7039ff05e79c1a7c5a'
PRODUCT_SHA = 'ceaa450b4aec39208da96a2ddb3e02cab3881f124a2cb90460eec20009c5db66'
PACK_SHA = 'f78a1c3a3d966ee6a1b3b016eaad27c0cc1d125c7909aeeee2ec0f0926213c1f'
CORE_SHA = '653faa3c42b2de7955249d4f14c96478753d6dfc1bfe89cbc986413fcdbb6ace'
MAIL_SHA = '75682fe341d8af55b3414c6bbed6b846a7349853702e6d57208356be01d2c545'
GUEST_REVIEWED_SHA = 'c8717b66e16d481759df21f7bba12779d96e3a1c6ddd6ee83b8b2e0e38b2f975'
CAPTURE_PROCESS_SECONDS = 140
OBSERVER_PROCESS_SECONDS = 45
CLEANUP_SECONDS = 30
TRANSFER_SECONDS = 20
CAPTURE_WINDOW = 190
OBSERVER_WINDOW = 95
CASE_SECONDS = 10990
CLOSE_SECONDS = 1945
POLL_SECONDS = 2
READ_SECONDS = 5
PUBLISH_SECONDS = 10
MAX_PRIVATE = 1024 * 1024
ADMISSION = {'case_seconds':10990, 'full_remaining_before_fresh_capture_seconds':13245,
             'initial_capture_seconds':310, 'normal_close_seconds':1945,
             'natural_observation_seconds':4800, 'post_release_seconds':450}
HANDOFF = {'phases':list(PHASES), 'normal_capture_seconds':190, 'actual_observer_seconds':95,
           'actual_observer_process_seconds':45, 'actual_observer_cleanup_seconds':30,
           'actual_observer_return_seconds':20, 'normal_capture_cleanup_seconds':30,
           'fixed_private_nonce_files_only':True}
DEPENDENCIES = {'core_primitives':'7085c32a9f374f2e18b46167643cafcea580e72a236abde695801ab7330fc117',
                'log_primitives':'77bb314c7e46dd125078a9589acc555aa046880ad6990efd8b97e2e90d4ea330',
                'oracle':'8dd86269abcc5507a17fa57cf002461ac784b023a82982fc2ac3ec9968be6f22',
                'peer':'e6679540afb1d6501f997510c0ae611aace4225810588124ade354448cc21c1e',
                'capture':CAPTURE_SHA, 'observer':OBSERVER_SHA,
                'protocol_helper':'b00863af49e51a818ceea5df2474528de3fed478143d265adcfd8f3536b8d425'}


class HandoffError(RuntimeError):
    """Only fixed local failure labels; never format a private input in errors."""


def require(value, label):
    if not value:
        raise HandoffError(label)


def unique_object(pairs):
    value = {}
    for key, item in pairs:
        require(key not in value, 'duplicate-json-key')
        value[key] = item
    return value


def json_value(raw):
    def reject_constant(_value):
        raise HandoffError('nonfinite-json-number')
    return json.loads(raw, object_pairs_hook=unique_object, parse_constant=reject_constant)


def timestamp(value):
    require(isinstance(value, str) and re.fullmatch(r'\d{4}-\d\d-\d\dT\d\d:\d\d:\d\d(?:\.\d{1,9})?(?:Z|[+-]\d\d:\d\d)', value), 'timestamp-shape')
    return dt.datetime.fromisoformat(value.replace('Z', '+00:00')).timestamp()


def canonical(path):
    path = Path(path)
    require(path.is_absolute() and '..' not in path.parts and path.resolve() == path and
            not any(item.is_symlink() for item in [path, *path.parents]), 'canonical-local-path')
    return path


def read_bytes(path, private=False, limit=MAX_PRIVATE):
    path = canonical(path)
    info = path.lstat()
    require(stat.S_ISREG(info.st_mode) and info.st_nlink == 1 and info.st_uid == os.getuid() and
            info.st_size <= limit, 'regular-owned-input')
    if private:
        require(stat.S_IMODE(info.st_mode) == 0o600 and stat.S_IMODE(path.parent.stat().st_mode) == 0o700,
                'private-input-permissions')
    descriptor = os.open(path, os.O_RDONLY | os.O_NOFOLLOW | os.O_NONBLOCK)
    with os.fdopen(descriptor, 'rb') as stream:
        before = os.fstat(stream.fileno())
        raw = stream.read(limit + 1)
        after = os.fstat(stream.fileno())
    current = path.lstat()
    fields = lambda row: (row.st_dev, row.st_ino, row.st_size, row.st_mtime_ns, row.st_ctime_ns,
                          row.st_mode, row.st_uid, row.st_gid, row.st_nlink)
    require(len(raw) <= limit and fields(info) == fields(before) == fields(after) == fields(current),
            'local-input-changed-during-read')
    return raw


def read_source(path, expected):
    require(re.fullmatch(r'[a-f0-9]{64}', expected or ''), 'explicit-source-pin')
    raw = read_bytes(path)
    require(hashlib.sha256(raw).hexdigest() == expected, 'source-pin-differs')
    return raw


def write_private(path, value, raw=False):
    path = canonical(path)
    require(stat.S_IMODE(path.parent.stat().st_mode) == 0o700, 'private-output-parent')
    data = value if raw else (json.dumps(value, ensure_ascii=False, indent=2) + '\n').encode()
    require(isinstance(data, bytes) and len(data) <= MAX_PRIVATE, 'private-output-bound')
    with path.open('xb') as stream:
        os.fchmod(stream.fileno(), 0o600)
        stream.write(data)
        stream.flush()
        os.fsync(stream.fileno())


def clean_process(ledger):
    require(set(ledger) == {'exit_code','timed_out','owned_descendants_stopped','identity_kind',
            'argument_transition_processes','reused_or_changed_birth_pids_ignored','observation_error',
            'cleanup_error','elapsed_seconds'} and type(ledger.get('exit_code')) is int and
            ledger.get('exit_code') == 0 and ledger.get('timed_out') is False and
            ledger.get('owned_descendants_stopped') is True and ledger.get('observation_error') is None and
            ledger.get('cleanup_error') is None and ledger.get('identity_kind') == 'Darwin kernel PID/UID/microsecond birth',
            'browser-process-not-clean-success')


def public_process(ledger):
    # Original unfiltered process evidence stays private. Only fixed primitive
    # fields are copied to the public bridge summary, including on failure.
    value = {}
    for key in ['exit_code','argument_transition_processes','reused_or_changed_birth_pids_ignored']:
        item = ledger.get(key)
        value[key] = item if type(item) is int else None
    for key in ['timed_out','owned_descendants_stopped']:
        item = ledger.get(key)
        value[key] = item if type(item) is bool else None
    for key in ['observation_error','cleanup_error']:
        item = ledger.get(key)
        value[key] = None if item is None else 'present'
    item = ledger.get('elapsed_seconds')
    value['elapsed_seconds'] = item if type(item) in [int,float] and 0 <= item <= 1000 else None
    return value


def safe_error(error):
    name = type(error).__name__
    return name if name in {'HandoffError', 'AssertionError', 'TimeoutExpired', 'JSONDecodeError',
                           'FileNotFoundError', 'PermissionError', 'OSError', 'RuntimeError'} else 'Error'


def common_request(request, phase, vm, expected):
    require(request.get('test_case') == TEST_CASE and request.get('phase') == phase and request.get('vm_id') == vm,
            'request-case-phase-identity')
    require(re.fullmatch(r'[a-f0-9]{32}', request.get('nonce', '')), 'request-nonce')
    timestamp(request.get('requested_at'))
    require(all(request.get(key) == expected[key] for key in expected), 'request-original-person-mailbox')


def validate_capture_request(request, phase, vm, expected, previous_nonces):
    require(set(request) == {'schema','test_case','phase','nonce','vm_id','requested_at','expected_username',
            'expected_mailbox_id','expected_default_address','capture_sha256','maximum_owner_seconds',
            'normal_browser_cleanup_seconds'}, 'capture-request-fields')
    common_request(request, phase, vm, expected)
    require(request['schema'] == 'anas.mail-T110-fixed-browser-capture-request/v1' and
            request['capture_sha256'] == CAPTURE_SHA and request['maximum_owner_seconds'] == CAPTURE_WINDOW and
            request['normal_browser_cleanup_seconds'] == CLEANUP_SECONDS, 'capture-request-contract')
    require(request['nonce'] not in previous_nonces, 'capture-nonce-reused')


def validate_capture_result(actual, browser, request, expected_browser):
    require(actual.get('schema') == 'anas.mail-outbound-results-admin-capture/v1' and
            actual.get('test_case') == TEST_CASE and actual.get('script_sha256') == CAPTURE_SHA and
            actual.get('success') is True and actual.get('only_actual_Mail_session_cookie_retained') is True and
            actual.get('private_artifact') == 'private/browser.json', 'normal-capture-result')
    require(actual.get('native_or_Roundcube_capture') is False and actual.get('source_configuration_changed') is False and
            not any(actual.get(k) for k in ['failure','browser_cleanup_failed','result_write_failed']), 'normal-capture-boundary')
    audit = actual.get('audit', {})
    require(all(audit.get(k) == 0 for k in ['outside_attempts_blocked','non_authentication_write_attempts_blocked',
            'source_status_requests','source_poll_or_notification_requests']) and audit.get('password_outside_IAM') is False and
            audit.get('password_in_console') is False and type(audit.get('personnel_password_posts_to_IAM')) is int and
            audit['personnel_password_posts_to_IAM'] >= 1, 'normal-capture-request-audit')
    require(set(browser) == {'schema','provider','origins','ca_pem','leaf_pem','captured_at','cookies','browser_environment'} and
            browser['schema'] == 'anas.mail-outbound-results-admin-private/v1' and browser['provider'] == 'llng', 'normal-private-browser-shape')
    require(all(browser[key] == expected_browser[key] for key in ['origins','ca_pem','leaf_pem']), 'normal-browser-TLS-origin')
    require(timestamp(browser['captured_at']) >= timestamp(request['requested_at']) and
            timestamp(browser['captured_at']) <= time.time(), 'normal-browser-not-fresh')
    require(browser['browser_environment'] == actual['browser_environment'] and
            browser['browser_environment']['locale'] == 'en', 'actual-browser-environment')
    cookies = browser['cookies']
    require(isinstance(cookies, list) and len(cookies) == 1, 'single-real-Mail-cookie')
    cookie = cookies[0]
    require(cookie.get('name') == '__Host-anas-mail-session' and cookie.get('domain') == 'mail.nan.hlong.wang' and
            cookie.get('secure') is True and cookie.get('httpOnly') is True and cookie.get('path') == '/' and
            isinstance(cookie.get('value'), str) and 0 < len(cookie['value']) < 512 and
            not any(char in cookie['value'] for char in '\r\n;'), 'real-Mail-cookie-boundary')


def validate_observer_request(request, captured_request, browser):
    require(set(request) == {'schema','phase','nonce','vm_id','observer_sha256','maximum_owner_seconds','input'}, 'observer-request-fields')
    require(request['schema'] == 'anas.mail-T110-fixed-DOM-request/v1' and request['observer_sha256'] == OBSERVER_SHA and
            request['maximum_owner_seconds'] == OBSERVER_WINDOW and
            all(request[k] == captured_request[k] for k in ['phase','nonce','vm_id']), 'observer-request-contract')
    expected = {k:captured_request[k] for k in ['test_case','phase','nonce','vm_id','requested_at',
                'expected_username','expected_mailbox_id','expected_default_address']}
    expected.update(schema='anas.mail-outbound-results-observer-input/v1', browser=browser)
    require(request['input'] == expected, 'observer-must-use-same-fresh-capture')


def validate_observer_result(files, request):
    result = files['result']
    require(result.get('schema') == 'anas.mail-outbound-results-actual-observer/v1' and result.get('test_case') == TEST_CASE and
            result.get('script_sha256') == OBSERVER_SHA and all(result.get(k) == request[k] for k in ['phase','nonce','vm_id']),
            'actual-observer-result-binding')
    require(all(result.get(k) is True for k in ['passed','same_response_exact20_DOM_rows','true_admin_and_expected_mailbox',
            'actual_setup_asset_matches_final_source']) and not any(result.get(k) for k in ['failure','browser_cleanup_failed','result_write_failed']),
            'actual-observer-not-successful')
    audit = result.get('audit', {})
    require(audit.get('actual_result_POSTs') == audit.get('explicit_button_clicks') == 1 and
            all(audit.get(k) == 0 for k in ['external_attempts_blocked','unexpected_API_blocked','other_writes_blocked','source_poll_or_notification_requests']) and
            audit.get('cookie_in_URL_or_body') is False and audit.get('cookie_in_console') is False, 'actual-observer-request-audit')
    actual = files['actual_response']
    require(actual.get('status') == 200 and actual.get('url') == 'https://mail.nan.hlong.wang:10000/api/setup/outbound-results' and
            isinstance(actual.get('raw'), str), 'actual-response-identity')
    require(files['actual_dom'] == files['expected_dom'] and len(files['actual_dom']) == 20 and
            len({row['field'] for row in files['actual_dom']}) == 20, 'actual-exact20-DOM')
    require(files['browser_environment'] == result['browser_environment'], 'actual-observer-timezone')
    preflight = files['actual_admin_preflight']
    require(set(preflight) == {'identity','view'} and preflight['identity']['status'] == preflight['view']['status'] == 200,
            'actual-admin-preflight-status')
    who, boxes = json_value(preflight['identity']['raw']), json_value(preflight['view']['raw'])
    wanted = request['input']
    require(who['username'] == boxes['username'] == wanted['expected_username'] and boxes.get('can_configure') is True and
            any(row.get('id') == wanted['expected_mailbox_id'] and row.get('address') == wanted['expected_default_address'] and
                row.get('status') == 'ready' for row in boxes['mailboxes']), 'actual-admin-person-mailbox')
    cookie = wanted['browser']['cookies'][0]['value']
    require(cookie not in actual['raw'] and cookie not in preflight['identity']['raw'] and cookie not in preflight['view']['raw'],
            'cookie-in-actual-response')


# This code only reads exact owner-job ledgers/process identities and fixed case
# files. It is sent through the existing pinned common transport, never a shell.
REMOTE_HELPERS = r'''
import base64,stat,time,ctypes
class UnstableRead(RuntimeError):pass
def needed(value):
 if not value:raise RuntimeError('fixed-handoff-guard')
def exact_path(value):
 p=Path(value);needed(p.is_absolute() and '..' not in p.parts and p.resolve()==p and not any(q.is_symlink() for q in [p,*p.parents]));return p
def private_raw(p,limit=1048576):
 p=exact_path(p);a=p.lstat();needed(stat.S_ISREG(a.st_mode) and a.st_uid==0 and a.st_nlink==1 and stat.S_IMODE(a.st_mode)==0o600 and a.st_size<=limit)
 fd=os.open(p,os.O_RDONLY|os.O_NOFOLLOW)
 try:
  b=os.fstat(fd);raw=b''
  while len(raw)<=limit:
   chunk=os.read(fd,min(65536,limit+1-len(raw)))
   if not chunk:break
   raw+=chunk
  c=os.fstat(fd)
 finally:os.close(fd)
 d=p.lstat();shape=lambda x:(x.st_dev,x.st_ino,x.st_size,x.st_mtime_ns,x.st_ctime_ns,x.st_mode,x.st_uid,x.st_gid,x.st_nlink)
 if shape(a)!=shape(b) or shape(b)!=shape(c) or shape(c)!=shape(d):raise UnstableRead('private-read-changed')
 needed(len(raw)<=limit);return raw,d
def object_pairs(pairs):
 out={}
 for key,value in pairs:needed(key not in out);out[key]=value
 return out
def load_private(p):return json.loads(private_raw(p)[0],object_pairs_hook=object_pairs)
def job_status(job):
 job=exact_path(job)
 if not job.exists():return {'started':False,'done':False}
 needed(job.is_dir() and job.stat().st_uid==0 and stat.S_IMODE(job.stat().st_mode)==0o700)
 end=job/'exit.json'
 if end.exists():
  value=load_private(end);needed(set(value)=={'exit_code','finished_at'} and type(value['exit_code']) is int);return {'started':True,'done':True,'exit_code':value['exit_code']}
 for label,name,tail in [('driver','driver.py',[str(job)]),('operation','operation.py',[])]:
  identity=job/(label+'-identity.json')
  if not identity.exists():return {'started':False,'done':False}
  row=load_private(identity);needed(set(row)=={'pid','starttime','exe','argv_sha256'} and type(row['pid']) is int and row['pid']>1)
  proc=Path('/proc')/str(row['pid']);start=(proc/'stat').read_text().rsplit(')',1)[1].split()[19];argv=(proc/'cmdline').read_bytes()
  needed(start==row['starttime'] and os.readlink(proc/'exe')==row['exe'] and hashlib.sha256(argv).hexdigest()==row['argv_sha256'])
  needed(argv.split(b'\0')[:-1]==[b'/usr/bin/python3',os.fsencode(job/name),*[os.fsencode(x) for x in tail]])
 return {'started':True,'done':False}
'''


class Bridge:
    def __init__(self, binding_path, binding_sha):
        os.umask(0o077)
        require(FINAL_INPUTS_FROZEN, 'candidate-not-frozen')
        self.binding_raw = read_bytes(binding_path, private=True)
        require(re.fullmatch(r'[a-f0-9]{64}', binding_sha or '') and hashlib.sha256(self.binding_raw).hexdigest() == binding_sha,
                'explicit-runtime-binding-pin')
        self.binding_path = canonical(binding_path)
        self.binding = binding = json_value(self.binding_raw)
        require(set(binding) == {'schema','test_case','final_inputs_frozen','formal_base','vm_id','scope','inputs','hard_deadline_utc',
                'attempt','guest_job_directory','common','case_owner','bridge','guest_runner','guest_owner_contract','product_manifest',
                'owner_context','native_state','admission','handoff'}, 'runtime-binding-fields')
        require(binding['schema'] == 'anas.mail-T110-Mac-handoff-binding/v1' and binding['test_case'] == TEST_CASE and
                binding['final_inputs_frozen'] is True and binding['admission'] == ADMISSION and binding['handoff'] == HANDOFF,
                'runtime-binding-contract')
        self.base = canonical(binding['formal_base'])
        require(self.base.parent.parent == ROOT and re.fullmatch(r'runtime-r[1-9][0-9]*', self.base.parent.name) and
                self.base.name == 'formal' and self.binding_path.is_relative_to(self.base), 'current-formal-base')
        require(re.fullmatch(r'anas-mail-lab-[a-f0-9]{12}', binding['vm_id']) and re.fullmatch(r'r[1-9][0-9]{0,2}', binding['attempt']),
                'new-VM-attempt-shape')
        suffix = binding['vm_id'].removeprefix('anas-mail-lab-')
        require(binding['scope'] == '/var/lib/anas-mail-go-test-'+suffix and binding['inputs'] == '/opt/anas-mail-formal-'+suffix,
                'VM-derived-owned-roots')
        self.case = Path(binding['scope'])/'r098'/('t110-'+binding['attempt'])
        self.job = Path(binding['guest_job_directory'])
        require(self.job.is_absolute() and self.job.is_relative_to(Path(binding['scope'])) and '..' not in self.job.parts and
                self.job != self.case and not self.job.is_relative_to(self.case), 'independent-exact-job-directory')
        self.deadline = timestamp(binding['hard_deadline_utc'])
        require(binding['common']['path'] == str(self.base/'mail-owner-common-r2.py') and
                Path(binding['case_owner']['path']).parent == self.base and
                Path(binding['bridge']['path']) == canonical(__file__), 'bound-local-controller-paths')
        for key in ['common','case_owner','bridge']:
            require(set(binding[key]) == {'path','sha256'}, 'local-controller-binding-shape')
            read_source(binding[key]['path'], binding[key]['sha256'])
        self.capture = self.base/'frozen/mail-outbound-results-admin-capture.mjs'
        self.observer = self.base/'frozen/mail-outbound-results-actual-observe.mjs'
        read_source(self.capture, CAPTURE_SHA);read_source(self.observer, OBSERVER_SHA)
        require(set(binding['guest_runner']) == {'local_path','guest_path','sha256'} and
                Path(binding['guest_runner']['local_path']).is_relative_to(self.base/'frozen') and
                Path(binding['guest_runner']['guest_path']).is_relative_to(Path(binding['inputs'])), 'guest-runner-paths')
        guest_raw = read_source(binding['guest_runner']['local_path'], binding['guest_runner']['sha256'])
        require(guest_raw.count(b'FINAL_INPUTS_FROZEN = True') == 1 and
                hashlib.sha256(guest_raw.replace(b'FINAL_INPUTS_FROZEN = True',b'FINAL_INPUTS_FROZEN = False')).hexdigest() == GUEST_REVIEWED_SHA,
                'guest-final-freeze-only')
        require(set(binding['product_manifest']) == {'path','sha256'} and binding['product_manifest']['sha256'] == PRODUCT_SHA,
                'schema32-product-binding')
        products = json_value(read_source(binding['product_manifest']['path'], PRODUCT_SHA))
        require(products['schema_version'] == 32 and products['pack']['sha256'] == PACK_SHA and
                products['binaries']['anas']['sha256'] == CORE_SHA and products['binaries']['anas-mail']['sha256'] == MAIL_SHA,
                'exact-schema32-products')
        require(set(binding['guest_owner_contract']) == {'local_path','guest_path','sha256'} and
                Path(binding['guest_owner_contract']['local_path']).is_relative_to(self.base/'frozen') and
                Path(binding['guest_owner_contract']['guest_path']).is_relative_to(Path(binding['inputs'])), 'guest-contract-paths')
        contract = json_value(read_source(binding['guest_owner_contract']['local_path'], binding['guest_owner_contract']['sha256']))
        require(set(contract) == {'schema','test_case','vm_id','hard_deadline_utc','fixture_sha256','runner_sha256',
                'product_manifest_sha256','public_pack_sha256','dependencies','admission','handoff'} and
                contract['schema'] == 'anas.mail-T110-owner-inputs/v1' and contract['test_case'] == TEST_CASE and
                contract['vm_id'] == binding['vm_id'] and contract['hard_deadline_utc'] == binding['hard_deadline_utc'] and
                contract['runner_sha256'] == binding['guest_runner']['sha256'] and contract['product_manifest_sha256'] == PRODUCT_SHA and
                contract['public_pack_sha256'] == PACK_SHA and contract['dependencies'] == DEPENDENCIES and
                contract['admission'] == ADMISSION and contract['handoff'] == HANDOFF, 'exact-guest-owner-contract')
        spec = importlib.util.spec_from_file_location('t110_current_pinned_common', binding['common']['path'])
        common = importlib.util.module_from_spec(spec);spec.loader.exec_module(common)
        require(common.B == self.base and common.ROOT == ROOT and common.VM == binding['vm_id'] and common.S == binding['scope'] and
                common.V == binding['inputs'] and common.CORE == CORE_SHA and common.MAIL == MAIL_SHA and common.BROWSER_OWNER_SHA == TRANSPORT_SHA,
                'actual-common-scope-and-products')
        read_source(common.BROWSER_OWNER, TRANSPORT_SHA)
        class ScopedOwner(common.Owner):
            def guard(self):
                # Same exact LLNG guard used by the existing case owner. No
                # module import, service call, repair, or state mutation here.
                value = {'vm':binding['vm_id'],'scope':binding['scope'],'inputs':binding['inputs'],
                         'fixture':self.FIXTURE,'fixture_sha':self.context['formal_fixture_sha256'],
                         'workspace':binding['scope']+'/formal-r1/llng/workspace','prefix':'mfl'+suffix[:6]+'_'}
                return ('from pathlib import Path\nimport os,json,hashlib\nos.umask(0o077)\nv='+repr(value)+'\n'
                    +'assert os.geteuid()==0 and Path("/var/lib/cloud/data/instance-id").read_text().strip()==v["vm"] and Path("/sys/firmware/qemu_fw_cfg").is_dir()\n'
                    +'p=Path(v["fixture"]);assert p.resolve()==p and not any(q.is_symlink() for q in [p,*p.parents]) and hashlib.sha256(p.read_bytes()).hexdigest()==v["fixture_sha"]\n'
                    +'cfg=json.loads(p.read_bytes());assert cfg["vm_id"]==v["vm"] and cfg["scope"]==v["scope"] and cfg["workspace"]==v["workspace"] and cfg["prefix"]==v["prefix"] and cfg["provider"]=="llng"\n'
                    +'assert cfg["core_sha256"]=='+repr(CORE_SHA)+' and cfg["mail_sha256"]=='+repr(MAIL_SHA)+'\n'
                    +'assert cfg["module_root"]==v["inputs"]+"/modules-sid-r1" and cfg["module_root_manifest"]==v["inputs"]+"/module-root-sid-r1-manifest.json"\n'
                    +'p=Path(cfg["module_root_manifest"]);assert p.resolve()==p and not any(q.is_symlink() for q in [p,*p.parents]) and hashlib.sha256(p.read_bytes()).hexdigest()==cfg["module_root_manifest_sha256"]\n'
                    +'assert cfg["core"]==v["inputs"]+"/bin/anas" and hashlib.sha256(Path(cfg["core"]).read_bytes()).hexdigest()=='+repr(CORE_SHA)+'\n')
        require(Path(binding['owner_context']).is_relative_to(self.base) and Path(binding['native_state']).is_relative_to(self.base),
                'owned-private-seed-paths')
        self.owner = ScopedOwner(binding['owner_context'])
        require(timestamp(self.owner.context['hard_deadline_utc']) == self.deadline and
                self.owner.context['formal_fixture_sha256'] == contract['fixture_sha256'], 'same-fixture-fixed-deadline')
        self.seed_raw = read_bytes(binding['native_state'], private=True)
        seed = json_value(self.seed_raw)
        require(seed['schema'] == 'anas.mail-restore-state/v1' and seed['provider'] == 'llng' and
                seed['source_workspace'] == binding['scope']+'/formal-r1/llng/workspace' and
                seed['source_prefix'] == 'mfl'+suffix[:6]+'_' and seed['mail_sha256'] == MAIL_SHA and seed['core_sha256'] == CORE_SHA,
                'actual-initial-native-seed-scope')
        self.admin_input = self.base/'private/browser-inputs/llng/nan_mail_admin/input.json'
        self.admin_raw = read_bytes(self.admin_input, private=True)
        admin = json_value(self.admin_raw)
        require(admin['provider'] == 'llng' and admin['username'] == 'nan_mail_admin' and admin['formal_core'] is True and
                admin['workspace'] == seed['source_workspace'], 'normal-private-admin-input')
        self.expected_browser = {key:seed['browser'][key] for key in ['ca_pem','leaf_pem']}
        self.expected_browser['origins'] = {key:seed['browser']['origins'][key] for key in ['portal','iam','mail']}
        expected_iam = self.expected_browser['origins']['iam']
        parsed_iam = urlsplit(expected_iam)
        require(parsed_iam.scheme == 'https' and bool(parsed_iam.netloc) and parsed_iam.username is None and
                parsed_iam.password is None and parsed_iam.path == '' and parsed_iam.query == '' and parsed_iam.fragment == '' and
                expected_iam == parsed_iam.scheme+'://'+parsed_iam.netloc and
                admin['iam_issuer'] in (expected_iam, expected_iam+'/'), 'normal-admin-exact-root-issuer')
        require(admin['ca_pem'] == self.expected_browser['ca_pem'] and admin['leaf_pem'] == self.expected_browser['leaf_pem'] and
                {'portal':admin['portal_origin'],'iam':expected_iam,'mail':admin['mail_origin']} == self.expected_browser['origins'],
                'normal-admin-same-TLS-and-origins')
        self.expected = {'expected_username':admin['username'],'expected_mailbox_id':seed['credential']['mailbox_id'],
                         'expected_default_address':seed['credential']['default_address']}
        self.local = self.base/'owned-outbound'/('t110-'+binding['attempt']+'-browser-handoff')
        canonical(self.local.parent);self.local.mkdir(mode=0o700)
        self.private = self.local/'private';self.private.mkdir(mode=0o700)
        self.began = time.monotonic()
        self.limit = min(self.began+CASE_SECONDS, self.began+self.deadline-time.time()-CLOSE_SECONDS)
        self.nonces = set()
        self.summary = {'schema':'anas.mail-T110-fixed-browser-owner/v1','test_case':TEST_CASE,'bridge_completed':False,
                        'case_passed':None,'requirement_passes':[],'vm_id':binding['vm_id'],'attempt':binding['attempt'],
                        'hard_deadline_utc':binding['hard_deadline_utc'],'processes':{},'completed_phases':[],
                        'remote_lifecycle_controlled':False,'guest_request_or_case_replayed':False,
                        'credential_values_or_hashes_emitted':False,'owner_inspection_required':False}
        # The case owner waits for this real local readiness record before
        # launching its common.job. Bridge waiting is inside the case clock.
        write_private(self.local/'ready.json', {'schema':'anas.mail-T110-browser-handoff-ready/v1',
                      'vm_id':binding['vm_id'],'attempt':binding['attempt'],'case_seconds':CASE_SECONDS,
                      'case_job_must_start_after_this_record':True})

    def lease(self, seconds):
        require(time.monotonic()+seconds < self.limit and time.time()+seconds+CLOSE_SECONDS < self.deadline,
                'complete-operation-and-normal-close-budget')

    def remote_prelude(self):
        code = REMOTE_HELPERS
        for row in [self.binding['guest_runner'], self.binding['guest_owner_contract']]:
            code += '\np=exact_path('+repr(row['guest_path'])+');needed(hashlib.sha256(private_raw(p)[0]).hexdigest()=='+repr(row['sha256'])+')\n'
        code += '\njob=Path('+repr(str(self.job))+');case=Path('+repr(str(self.case))+')\n'
        return code

    def wait_request(self, phase, kind):
        name = kind+'-request.json'
        require(phase in PHASES and kind in ['capture','observer'], 'fixed-request-selection')
        while True:
            self.lease(READ_SECONDS)
            code = self.remote_prelude()+'''\nstate=job_status(job)
if state['done']:
 print(json.dumps({'case_finished':True,'exit_code':state['exit_code']}))
else:
 directory=case/'private'/PHASE_DIR
 request=directory/REQUEST_NAME
 if not state['started'] or not request.exists():print(json.dumps({'pending':True}))
 else:
  directory=exact_path(directory);needed(directory.is_dir() and directory.stat().st_uid==0 and stat.S_IMODE(directory.stat().st_mode)==0o700)
  try:
   raw,meta=private_raw(request);json.loads(raw,object_pairs_hook=object_pairs)
  except (json.JSONDecodeError,UnstableRead):print(json.dumps({'pending':True,'request_json_not_yet_stable':True}))
  else:print(json.dumps({'pending':False,'guest_now':time.time(),'mtime_ns':meta.st_mtime_ns,'raw':base64.b64encode(raw).decode()}))
'''.replace('PHASE_DIR',repr('browser-'+phase)).replace('REQUEST_NAME',repr(name))
            poll_started = time.monotonic()
            packet = self.owner.remote(code, self.private, phase+'-'+kind+'-poll', READ_SECONDS)
            require(not packet.get('case_finished'), 'guest-case-ended-before-handoff-completed')
            if not packet['pending']:
                raw = base64.b64decode(packet['raw'], validate=True)
                require(len(raw) <= MAX_PRIVATE, 'guest-request-size')
                request = json_value(raw)
                write_private(self.private/(phase+'-'+kind+'-request.bin'), raw, raw=True)
                write_private(self.private/(phase+'-'+kind+'-request.json'), request)
                origin = timestamp(request['requested_at']) if kind == 'capture' else packet['mtime_ns']/1e9
                age = packet['guest_now']-origin
                window = CAPTURE_WINDOW if kind == 'capture' else OBSERVER_WINDOW
                require(0 <= age <= TRANSFER_SECONDS and type(packet['mtime_ns']) is int, 'request-age-and-clock')
                # Count the whole read round-trip conservatively; a late
                # observation cannot reset the guest's response deadline.
                return request, raw, poll_started+window-age
            self.lease(POLL_SECONDS)
            time.sleep(POLL_SECONDS)

    def invoke(self, label, script, input_path, output, seconds):
        self.lease(seconds+CLEANUP_SECONDS+PUBLISH_SECONDS)
        require(script in [self.capture,self.observer], 'only-two-fixed-browser-programs')
        read_source(script, CAPTURE_SHA if script == self.capture else OBSERVER_SHA)
        read_source(self.owner.browser.__file__, TRANSPORT_SHA)
        for key in ['common','case_owner','bridge']:
            read_source(self.binding[key]['path'], self.binding[key]['sha256'])
        write_private(self.private/(label+'-intent.json'), {'schema':'anas.mail-T110-single-browser-intent/v1',
                      'label':label,'process_timeout_seconds':seconds,'no_retry':True})
        try:
            child = self.owner.invoke(['node',str(script),str(input_path),str(output)], self.private, label, seconds)
            ledger = child.ownership
        except BaseException:
            ledger_path = self.private/(label+'-process-result.json')
            if ledger_path.exists():
                try:
                    self.summary['processes'][label] = public_process(json_value(read_bytes(ledger_path, private=True)))
                except BaseException:
                    self.summary['processes'][label] = {'private_process_ledger_unreadable':True}
            raise
        self.summary['processes'][label] = public_process(ledger)
        clean_process(ledger)
        require(child.returncode == ledger['exit_code'], 'browser-return-and-ledger-differ')

    def publish(self, phase, kind, request_raw, response, phase_end):
        require(time.monotonic()+PUBLISH_SECONDS < phase_end, 'complete-response-window-exhausted')
        self.lease(PUBLISH_SECONDS)
        raw = (json.dumps(response,ensure_ascii=False,indent=2)+'\n').encode()
        require(len(raw) <= MAX_PRIVATE, 'guest-response-size')
        write_private(self.private/(phase+'-'+kind+'-response.json'), raw, raw=True)
        # A timeout after this intent is unknown publication, never a reason to
        # send the same response again. The sole owner inspects exact files.
        write_private(self.private/(phase+'-'+kind+'-publish-intent.json'), {'publication_requested_once':True})
        self.summary['publication_outcome_unconfirmed'] = True
        code = self.remote_prelude()+'''\nstate=job_status(job);needed(state['started'] and not state['done'])
directory=exact_path(case/'private'/PHASE_DIR);needed(directory.is_dir() and directory.stat().st_uid==0 and stat.S_IMODE(directory.stat().st_mode)==0o700)
request=directory/REQUEST_NAME
actual,meta=private_raw(request);needed(actual==base64.b64decode(REQUEST_RAW))
origin=ORIGIN;needed(time.time()<origin+WINDOW)
target=directory/RESPONSE_NAME;temporary=directory/(RESPONSE_NAME+'.publishing')
needed(not target.exists() and not temporary.exists())
payload=base64.b64decode(RESPONSE_RAW);needed(len(payload)<=1048576)
with temporary.open('xb') as out:os.fchmod(out.fileno(),0o600);out.write(payload);out.flush();os.fsync(out.fileno())
libc=ctypes.CDLL(None,use_errno=True);rename=libc.renameat2;rename.argtypes=[ctypes.c_int,ctypes.c_char_p,ctypes.c_int,ctypes.c_char_p,ctypes.c_uint];rename.restype=ctypes.c_int
needed(rename(-100,os.fsencode(temporary),-100,os.fsencode(target),1)==0)
fd=os.open(directory,os.O_RDONLY|os.O_DIRECTORY|os.O_NOFOLLOW)
try:os.fsync(fd)
finally:os.close(fd)
needed(private_raw(target)[0]==payload)
print(json.dumps({'publication_confirmed':True,'single_atomic_no_replace':True}))
'''
        original = json_value(request_raw)
        origin = repr(timestamp(original['requested_at'])) if kind == 'capture' else 'meta.st_mtime_ns/1e9'
        for before, after in {'PHASE_DIR':repr('browser-'+phase),'REQUEST_NAME':repr(kind+'-request.json'),
                'RESPONSE_NAME':repr(kind+'-response.json'),'REQUEST_RAW':repr(base64.b64encode(request_raw).decode()),
                'RESPONSE_RAW':repr(base64.b64encode(raw).decode()),'ORIGIN':origin,
                'WINDOW':repr(CAPTURE_WINDOW if kind == 'capture' else OBSERVER_WINDOW)}.items():
            code = code.replace(before, after)
        ack = self.owner.remote(code, self.private, phase+'-'+kind+'-publish', PUBLISH_SECONDS)
        require(ack == {'publication_confirmed':True,'single_atomic_no_replace':True}, 'response-publication-not-confirmed')
        self.summary['publication_outcome_unconfirmed'] = False

    def phase(self, phase):
        request, request_raw, end = self.wait_request(phase, 'capture')
        validate_capture_request(request, phase, self.binding['vm_id'], self.expected, self.nonces)
        self.nonces.add(request['nonce'])
        require(time.monotonic()+CAPTURE_PROCESS_SECONDS+CLEANUP_SECONDS+PUBLISH_SECONDS < end,
                'full-capture-process-cleanup-return-cannot-fit')
        require(read_bytes(self.admin_input, private=True) == self.admin_raw, 'normal-admin-input-changed')
        output = self.local/(phase+'-normal-login')
        self.invoke(phase+'-capture', self.capture, self.admin_input, output, CAPTURE_PROCESS_SECONDS)
        actual = json_value(read_bytes(output/'result.json', private=True))
        browser = json_value(read_bytes(output/'private/browser.json', private=True))
        validate_capture_result(actual, browser, request, self.expected_browser)
        response = {'schema':'anas.mail-T110-fixed-browser-capture-response/v1','phase':phase,'nonce':request['nonce'],
                    'vm_id':self.binding['vm_id'],'capture_sha256':CAPTURE_SHA,'result':actual,'browser':browser}
        self.publish(phase, 'capture', request_raw, response, end)
        observed, observed_raw, end = self.wait_request(phase, 'observer')
        validate_observer_request(observed, request, browser)
        require(time.monotonic()+OBSERVER_PROCESS_SECONDS+CLEANUP_SECONDS+PUBLISH_SECONDS < end,
                'full-observer-process-cleanup-return-cannot-fit')
        input_path = self.private/(phase+'-observer-input.json')
        write_private(input_path, observed['input'])
        output = self.local/(phase+'-actual-observer')
        self.invoke(phase+'-observer', self.observer, input_path, output, OBSERVER_PROCESS_SECONDS)
        names = {'result':'result.json','actual_response':'private/actual-render-response.json',
                 'actual_dom':'private/actual-results-dom.json','expected_dom':'private/expected-results-dom.json',
                 'browser_environment':'private/browser-environment.json','actual_admin_preflight':'private/actual-admin-preflight.json'}
        files = {key:json_value(read_bytes(output/name, private=True)) for key,name in names.items()}
        validate_observer_result(files, observed)
        response = {'schema':'anas.mail-T110-fixed-DOM-response/v1','phase':phase,'nonce':request['nonce'],
                    'vm_id':self.binding['vm_id'],'observer_sha256':OBSERVER_SHA,**files}
        self.publish(phase, 'observer', observed_raw, response, end)
        self.summary['completed_phases'].append(phase)

    def execute(self):
        try:
            for phase in PHASES:
                self.phase(phase)
            require(read_bytes(self.binding_path, private=True) == self.binding_raw and
                    read_bytes(self.binding['native_state'], private=True) == self.seed_raw and
                    read_bytes(self.admin_input, private=True) == self.admin_raw, 'private-owner-input-drift')
            self.summary['bridge_completed'] = True
        except BaseException as error:
            self.summary.update(failure_type=safe_error(error), owner_inspection_required=True)
            try:
                write_private(self.private/'failure.json', {'type':safe_error(error),'no_replay':True,
                              'publication_outcome_unconfirmed':self.summary.get('publication_outcome_unconfirmed',False)})
            except BaseException:
                self.summary['private_failure_write_failed'] = True
        finally:
            self.summary['elapsed_seconds'] = round(time.monotonic()-self.began,3)
            try:
                write_private(self.local/'summary.json', self.summary)
            except BaseException:
                self.summary.update(bridge_completed=False, owner_inspection_required=True, summary_write_failed=True)
        return self.summary


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--binding', type=Path, required=True)
    parser.add_argument('--binding-sha256', required=True)
    args = parser.parse_args()
    try:
        result = Bridge(args.binding, args.binding_sha256).execute()
    except BaseException as error:
        result = {'schema':'anas.mail-T110-fixed-browser-owner/v1','test_case':TEST_CASE,'bridge_completed':False,
                  'case_passed':None,'requirement_passes':[],'failure_type':safe_error(error),'stage':'binding-or-construction',
                  'owner_inspection_required':True,'guest_request_or_case_replayed':False}
    print(json.dumps(result), flush=True)
    return 0 if result['bridge_completed'] else 1


if __name__ == '__main__':
    raise SystemExit(main())
