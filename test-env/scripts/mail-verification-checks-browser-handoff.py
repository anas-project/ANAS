#!/usr/bin/env python3
# TEST_CASES: MAILMOD-T-122
"""Fixed T122 Mac handoff. Disabled until a new normal39 scope is reviewed.

Exactly two normal role captures and one actual checks observer use the original
675c ownership transport. Unknown jobs and publications are never replayed.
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
import sys
import time

FINAL_INPUTS_FROZEN = False
TEST_CASE = 'MAILMOD-T-122'
ROOT = Path('/Users/whl/Documents/anas/test-env/reports/mail-acceptance-final-20261115-r1')
CAPTURE_SHA = 'fcd9a30cefb915319e4f44602887cc053f50771b6f719e55ecfb084ff4857f07'
OBSERVER_SHA = 'cb5798c16bd5e8eb2c10063f3ff505148bef50ba8f1759202843adfef78a1e95'
TRANSPORT_SHA = '739b81e34e30679f568113783f42e602441335309a44c76b7a54162a849b9f32'
TOOLS_SHA = '523a0c517e5f8633add14d271a595780a7722de0ad434620bd34024ebf6412a2'
TOOLS_MANIFEST_SHA = 'b0c24b9c4c520a7c04400b8d8f8ae5524c4bb4d0b5c65f0fe315f6d4b1e94d92'
CASE_SECONDS_PROPOSAL = 12590
BROWSER_SECONDS = 2235
CLOSE_SECONDS = 1945
POST_SECONDS = 450
TOOL_SECONDS = 30
CLEANUP_SECONDS = 30
PUBLISH_SECONDS = 10
READ_SECONDS = 5
POLL_SECONDS = 2
MAX_PRIVATE = 1024 * 1024
MAX_TRANSFER = 64 * 1024 * 1024
JOBS = (('ordinary-capture', 'ordinary', 'owner', 140),
        ('administrator-capture', 'administrator', 'admin', 140),
        ('actual-checks', None, None, 1775))
SOURCE_NAMES = ('adapter', 'fixture_helper', 'module_helper', 'capture', 'observer',
                'browser_transport', 'browser_owner', 'scope_owner', 'scope_closer')

class HandoffError(RuntimeError):
    pass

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

def safe_error(error):
    name = type(error).__name__
    return name if name in {'HandoffError', 'AssertionError', 'TimeoutExpired', 'JSONDecodeError',
                           'FileNotFoundError', 'PermissionError', 'OSError', 'RuntimeError'} else 'Error'

REMOTE_HELPERS = "\nimport base64,stat,time,ctypes\nclass UnstableRead(RuntimeError):pass\ndef needed(value):\n if not value:raise RuntimeError('fixed-handoff-guard')\ndef exact_path(value):\n p=Path(value);needed(p.is_absolute() and '..' not in p.parts and p.resolve()==p and not any(q.is_symlink() for q in [p,*p.parents]));return p\ndef private_raw(p,limit=1048576):\n p=exact_path(p);a=p.lstat();needed(stat.S_ISREG(a.st_mode) and a.st_uid==0 and a.st_nlink==1 and stat.S_IMODE(a.st_mode)==0o600 and a.st_size<=limit)\n fd=os.open(p,os.O_RDONLY|os.O_NOFOLLOW)\n try:\n  b=os.fstat(fd);raw=b''\n  while len(raw)<=limit:\n   chunk=os.read(fd,min(65536,limit+1-len(raw)))\n   if not chunk:break\n   raw+=chunk\n  c=os.fstat(fd)\n finally:os.close(fd)\n d=p.lstat();shape=lambda x:(x.st_dev,x.st_ino,x.st_size,x.st_mtime_ns,x.st_ctime_ns,x.st_mode,x.st_uid,x.st_gid,x.st_nlink)\n if shape(a)!=shape(b) or shape(b)!=shape(c) or shape(c)!=shape(d):raise UnstableRead('private-read-changed')\n needed(len(raw)<=limit);return raw,d\ndef object_pairs(pairs):\n out={}\n for key,value in pairs:needed(key not in out);out[key]=value\n return out\ndef load_private(p):return json.loads(private_raw(p)[0],object_pairs_hook=object_pairs)\ndef job_status(job):\n job=exact_path(job)\n if not job.exists():return {'started':False,'done':False}\n needed(job.is_dir() and job.stat().st_uid==0 and stat.S_IMODE(job.stat().st_mode)==0o700)\n end=job/'exit.json'\n if end.exists():\n  value=load_private(end);needed(set(value)=={'exit_code','finished_at'} and type(value['exit_code']) is int);return {'started':True,'done':True,'exit_code':value['exit_code']}\n for label,name,tail in [('driver','driver.py',[str(job)]),('operation','operation.py',[])]:\n  identity=job/(label+'-identity.json')\n  if not identity.exists():return {'started':False,'done':False}\n  row=load_private(identity);needed(set(row)=={'pid','starttime','exe','argv_sha256'} and type(row['pid']) is int and row['pid']>1)\n  proc=Path('/proc')/str(row['pid']);start=(proc/'stat').read_text().rsplit(')',1)[1].split()[19];argv=(proc/'cmdline').read_bytes()\n  needed(start==row['starttime'] and os.readlink(proc/'exe')==row['exe'] and hashlib.sha256(argv).hexdigest()==row['argv_sha256'])\n  needed(argv.split(b'\\0')[:-1]==[b'/usr/bin/python3',os.fsencode(job/name),*[os.fsencode(x) for x in tail]])\n return {'started':True,'done':False}\n"


def exact(value, keys, reason):
    require(isinstance(value, dict) and set(value) == set(keys), reason)


def sync_directory(path):
    fd = os.open(canonical(path), os.O_RDONLY | os.O_DIRECTORY | os.O_NOFOLLOW)
    try:
        os.fsync(fd)
    finally:
        os.close(fd)


def write_private(path, value, *, raw=False, maximum=MAX_TRANSFER):
    path = canonical(path)
    require(stat.S_IMODE(path.parent.stat().st_mode) == 0o700, 'private-output-parent')
    data = value if raw else (json.dumps(value, ensure_ascii=False, indent=2) + '\n').encode()
    require(isinstance(data, bytes) and len(data) <= maximum, 'private-output-bound')
    with path.open('xb') as stream:
        os.fchmod(stream.fileno(), 0o600)
        stream.write(data)
        stream.flush()
        os.fsync(stream.fileno())
    sync_directory(path.parent)


def reference(path, *, private=True, maximum=MAX_PRIVATE):
    path = canonical(path)
    data = read_bytes(path, private=private, limit=maximum)
    return {'path': str(path), 'sha256': hashlib.sha256(data).hexdigest(), 'bytes': len(data)}


def checked_ref(value, *, private=True, parent=None, maximum=MAX_PRIVATE):
    exact(value, ('path', 'sha256', 'bytes'), 'file-reference-fields')
    require(type(value['bytes']) is int and 0 <= value['bytes'] <= maximum
            and re.fullmatch(r'[a-f0-9]{64}', value['sha256'] or ''), 'file-reference-shape')
    path = canonical(value['path'])
    if parent is not None:
        require(path.is_relative_to(canonical(parent)), 'file-reference-outside-parent')
    data = read_bytes(path, private=private, limit=maximum)
    require(len(data) == value['bytes'] and hashlib.sha256(data).hexdigest() == value['sha256'], 'file-reference-drift')
    return data


def module(path, name, expected):
    read_source(path, expected)
    spec = importlib.util.spec_from_file_location(name, path)
    value = importlib.util.module_from_spec(spec)
    sys.modules[name] = value
    spec.loader.exec_module(value)
    return value


def guest_path(value, parent):
    path = Path(value)
    require(path.is_absolute() and '..' not in path.parts and path.is_relative_to(Path(parent)), 'guest-path-outside-scope')
    return path


def load_binding(path, expected, *, for_bridge=False):
    require(FINAL_INPUTS_FROZEN, 'T122-owner-candidate-UNFROZEN')
    raw = read_source(path, expected)
    require(read_bytes(path, private=True) == raw, 'private-binding')
    value = json_value(raw)
    exact(value, ('schema', 'test_case', 'final_inputs_frozen', 'formal_base', 'vm_id', 'scope',
        'inputs', 'workspace', 'hard_deadline_utc', 'attempt', 'guest_job_directory',
        'owner_context', 'common', 'case_owner', 'bridge', 'scope_closer', 'guest_runner',
        'guest_input', 'staged_files', 'roles', 'product_manifest', 'normal_build_review',
        'prelease_review', 'actual_binding_review', 'tools', 'transport', 'admission'), 'owner-binding-fields')
    require(value['schema'] == 'anas.mail-T122-owner-binding/v1' and value['test_case'] == TEST_CASE
            and value['final_inputs_frozen'] is True and value['attempt'] == 'r1', 'one-fixed-T122-attempt')
    base = canonical(value['formal_base'])
    require(base.parent.parent == ROOT and re.fullmatch(r'runtime-r[1-9][0-9]*', base.parent.name)
            and base.name == 'formal' and canonical(path).is_relative_to(base), 'new-formal-root')
    require(re.fullmatch(r'anas-mail-lab-[a-f0-9]{12}', value['vm_id']), 'VM-shape')
    suffix = value['vm_id'].removeprefix('anas-mail-lab-')
    require(value['scope'] == '/var/lib/anas-mail-go-test-' + suffix
            and value['inputs'] == '/opt/anas-mail-formal-' + suffix
            and value['workspace'] == value['scope'] + '/formal-r1/llng/workspace'
            and value['guest_job_directory'] == value['scope'] + '/t122-owner-r1', 'VM-derived-paths')
    require(value['admission'] == {'whole_case_seconds': CASE_SECONDS_PROPOSAL,
        'post_release_seconds': POST_SECONDS, 'stage_seconds': 180, 'browser_seconds': BROWSER_SECONDS,
        'tool_aggregate_seconds': TOOL_SECONDS, 'final_owner_poll_seconds': 20,
        'normal_close_seconds': CLOSE_SECONDS, 'private_export_seconds': 300,
        'completion_seconds': 15}, 'complete-new-case-admission')
    deadline = timestamp(value['hard_deadline_utc'])
    for key in ('common', 'case_owner', 'bridge', 'scope_closer', 'owner_context',
                'product_manifest', 'normal_build_review', 'prelease_review', 'actual_binding_review'):
        checked_ref(value[key], private=key not in ('common', 'case_owner', 'bridge', 'scope_closer'), parent=base)
    require(value['common']['path'] == str(base / 'mail-owner-common-r2.py')
            and value['bridge']['path'] == str(base / 'mail-verification-checks-browser-handoff.py')
            and value['case_owner']['path'] == str(base / 'run-T122-owner-r1.py')
            and value['scope_closer']['path'] == str(base / 'close-T122-runtime-r1.py'), 'fixed-controller-paths')
    if for_bridge:
        require(canonical(__file__) == Path(value['bridge']['path']), 'actual-bridge-source-path')
    checked_ref(value['transport'], private=False, parent=base / 'frozen')
    require(value['transport']['sha256'] == TRANSPORT_SHA
            and value['transport']['path'] == str(base / 'frozen/owned-browser-transport-r2.py'), 'original675-transport')
    exact(value['tools'], ('module', 'manifest'), 'fixed-tool-inputs')
    # Only the shared30 gate reads the full tool tree. Module/manifest reads
    # happen later, inside its preparation clock, rather than here.
    for key, name, digest in (('module', 'mail-outbound-browser-tools.py', TOOLS_SHA),
                             ('manifest', 'T118-browser-tools-inputs.json', TOOLS_MANIFEST_SHA)):
        exact(value['tools'][key], ('path', 'sha256', 'bytes'), 'tool-reference-fields')
        require(value['tools'][key]['path'] == str(base / 'frozen' / name)
                and value['tools'][key]['sha256'] == digest, 'fixed-tool-input-pin')
    for key in ('guest_input', 'guest_runner'):
        exact(value[key], ('local', 'guest'), 'local-guest-reference-pair')
        checked_ref(value[key]['local'], private=key == 'guest_input', parent=base)
        exact(value[key]['guest'], ('path', 'sha256', 'bytes'), 'guest-reference-fields')
        require(all(value[key]['local'][field] == value[key]['guest'][field] for field in ('sha256', 'bytes')), 'local-guest-bytes-differ')
        guest_path(value[key]['guest']['path'], value['inputs'])
    v = json_value(checked_ref(value['guest_input']['local'], parent=base))
    require(v['schema'] == 'anas.mail-T122-private-input/v1' and v['case_id'] == TEST_CASE
            and all(v[k] == value[k] for k in ('vm_id', 'scope', 'inputs', 'workspace'))
            and abs(v['hard_deadline_unix'] - deadline) < .001, 'same-private-guest-input')
    exact(v['sources'], SOURCE_NAMES, 'guest-nine-source-inputs')
    for name, key in (('browser_owner', 'bridge'), ('scope_owner', 'case_owner'), ('scope_closer', 'scope_closer')):
        require(v['sources'][name]['sha256'] == value[key]['sha256'], 'same-controller-in-guest-input')
    require(v['sources']['capture']['sha256'] == CAPTURE_SHA
            and v['sources']['observer']['sha256'] == OBSERVER_SHA
            and v['sources']['browser_transport']['sha256'] == TRANSPORT_SHA, 'guest-fixed-browser-programs')
    exact(value['roles'], ('administrator', 'ordinary'), 'exact-normal-role-files')
    for role in value['roles']:
        checked_ref(value['roles'][role], parent=base)
        require(value['roles'][role]['sha256'] == v['roles'][role]['sha256'], 'guest-role-bytes-differ')
    products = json_value(checked_ref(value['product_manifest'], parent=base))
    require(products['schema'] == 'anas.mail-fresh-runtime-products/v1' and products['schema_version'] == 39
            and products['all_five_ELFs_normally_rebuilt'] is True
            and products['runtime_images_must_be_rebuilt'] is True
            and products['fresh_fixture_required'] is True, 'actual-normal39-products-required')
    approval = json_value(checked_ref(value['actual_binding_review'], parent=base))
    require(approval['schema'] == 'anas.mail-T122-actual-input-approval/v1'
            and approval['runtime_admitted'] is True and approval['main_sha256'] == value['guest_runner']['guest']['sha256']
            and approval['source_sha256'] == {k: item['sha256'] for k, item in v['sources'].items()}
            and approval['stage_started_unix'] == v['stage_started_unix'], 'actual-source-admission-not-bound')
    for key, guest_name in (('product_manifest', 'products'), ('normal_build_review', 'normal_build_review'),
                            ('prelease_review', 'prelease_review'), ('actual_binding_review', 'actual_binding_review')):
        require(value[key]['sha256'] == v[guest_name]['sha256'], 'same-normal-review-input')
    require(isinstance(value['staged_files'], list) and len(value['staged_files']) == 18, 'complete18-staging-files')
    wanted = {item['path']: item for item in [*v['sources'].values(), *v['roles'].values(),
        *(v[name] for name in ('fixture', 'products', 'normal_build_review', 'prelease_review', 'actual_binding_review')),
        value['guest_input']['guest'], value['guest_runner']['guest']]}
    require(len(wanted) == 18, 'unique-staged-reference-set')
    observed = {}
    for item in value['staged_files']:
        exact(item, ('local', 'guest'), 'staged-file-pair')
        data = checked_ref(item['local'], private=True, parent=base, maximum=16 * 1024 * 1024)
        exact(item['guest'], ('path', 'sha256', 'bytes'), 'staged-guest-reference')
        target = guest_path(item['guest']['path'], value['inputs'])
        require(str(target) in wanted and item['guest'] == wanted[str(target)]
                and item['guest']['sha256'] == hashlib.sha256(data).hexdigest()
                and item['guest']['bytes'] == len(data) and str(target) not in observed, 'unlisted-or-different-staged-file')
        observed[str(target)] = item['guest']
    require(observed == wanted, 'staging-incomplete')
    return value, raw, v, products


def make_owner(binding, products):
    common = module(binding['common']['path'], 't122_bound_common', binding['common']['sha256'])
    base = Path(binding['formal_base'])
    require(common.B == base and common.ROOT == ROOT and common.VM == binding['vm_id']
            and common.S == binding['scope'] and common.V == binding['inputs']
            and common.CORE == products['binaries']['anas']['sha256']
            and common.MAIL == products['binaries']['anas-mail']['sha256']
            and common.BROWSER_OWNER_SHA == TRANSPORT_SHA, 'normal-common-exact-scope-products')
    require(Path(common.BROWSER_OWNER) == Path(binding['transport']['path']), 'same-675c-path')
    class ScopedOwner(common.Owner):
        def guard(self):
            value = {'vm': binding['vm_id'], 'scope': binding['scope'], 'inputs': binding['inputs'],
                'fixture': self.FIXTURE, 'fixture_sha': self.context['formal_fixture_sha256'],
                'workspace': binding['workspace'], 'prefix': 'mfl' + binding['vm_id'].split('-')[-1][:6] + '_',
                'core': products['binaries']['anas']['sha256'], 'mail': products['binaries']['anas-mail']['sha256']}
            return ('from pathlib import Path\nimport os,json,hashlib\nos.umask(0o077)\nv=' + repr(value) + '\n'
                + 'assert os.geteuid()==0 and Path("/var/lib/cloud/data/instance-id").read_text().strip()==v["vm"] and Path("/sys/firmware/qemu_fw_cfg").is_dir()\n'
                + 'p=Path(v["fixture"]);assert p.resolve()==p and not any(q.is_symlink() for q in [p,*p.parents]) and hashlib.sha256(p.read_bytes()).hexdigest()==v["fixture_sha"]\n'
                + 'cfg=json.loads(p.read_bytes());assert cfg["vm_id"]==v["vm"] and cfg["scope"]==v["scope"] and cfg["workspace"]==v["workspace"] and cfg["prefix"]==v["prefix"] and cfg["provider"]=="llng"\n'
                + 'assert cfg["core_sha256"]==v["core"] and cfg["mail_sha256"]==v["mail"]\n'
                + 'assert cfg["module_root"]==v["inputs"]+"/modules-sid-r1" and cfg["module_root_manifest"]==v["inputs"]+"/module-root-sid-r1-manifest.json"\n'
                + 'p=Path(cfg["module_root_manifest"]);assert p.resolve()==p and not any(q.is_symlink() for q in [p,*p.parents]) and hashlib.sha256(p.read_bytes()).hexdigest()==cfg["module_root_manifest_sha256"]\n'
                + 'assert cfg["core"]==v["inputs"]+"/bin/anas" and hashlib.sha256(Path(cfg["core"]).read_bytes()).hexdigest()==v["core"]\n')
    owner = ScopedOwner(binding['owner_context']['path'])
    require(timestamp(owner.context['hard_deadline_utc']) == timestamp(binding['hard_deadline_utc'])
            and owner.context['core_sha256'] == products['binaries']['anas']['sha256'], 'current-owner-context')
    return owner


def transport_evidence(folder, label, source, seconds, *, require_success):
    folder = canonical(folder)
    names = {'process_result': label + '-process-result.json',
        'owned_initial': label + '-owned-processes.json', 'owned_final': label + '-owned-processes-final.json',
        'stdout': label + '.stdout', 'stderr': label + '.stderr'}
    refs = {key: reference(folder / name, maximum=8 * 1024 * 1024) for key, name in names.items()}
    result, initial, final = [json_value(checked_ref(refs[key], maximum=8 * 1024 * 1024))
                               for key in ('process_result', 'owned_initial', 'owned_final')]
    exact(result, ('exit_code', 'timed_out', 'owned_descendants_stopped', 'identity_kind',
        'argument_transition_processes', 'reused_or_changed_birth_pids_ignored', 'observation_error',
        'cleanup_error', 'elapsed_seconds'), 'original675-result-fields')
    require(type(result['exit_code']) is int and result['exit_code'] >= 0
            and result['timed_out'] is False and result['owned_descendants_stopped'] is True
            and result['observation_error'] is None and result['cleanup_error'] is None
            and type(result['elapsed_seconds']) in (int, float) and 0 <= result['elapsed_seconds'] <= seconds + 30,
            'browser-terminal-or-cleanup-unknown')
    require(result['identity_kind'] == initial.get('identity_kind') == final.get('identity_kind')
            == 'Darwin kernel PID/UID/microsecond birth'
            and type(initial.get('root_pid')) is int and initial['root_pid'] > 1
            and isinstance(initial.get('identities'), list) and isinstance(final.get('identities'), list)
            and final['identities'] and initial.get('initial_observation_error') is None
            and final.get('unresolved_user_changes') == [], 'actual675-birth-ledgers-required')
    roots = [item for item in final['identities'] if item.get('pid') == initial['root_pid']]
    require(len(roots) == 1 and roots[0].get('uid') == os.getuid()
            and all(type(roots[0].get(k)) is int for k in ('start_seconds', 'start_microseconds')), 'actual-started-root-birth')
    if require_success:
        require(result['exit_code'] == 0, 'known-browser-terminal-failure')
    return {'label': label, 'source_sha256': source, **refs}, result


def request_valid(request, binding, value, raw_sha):
    exact(request, ('schema', 'case_id', 'vm_id', 'input_sha256', 'nonce', 'operation_id_source',
        'browser_copy', 'capture_source_sha256', 'observer_source_sha256', 'transport_source_sha256',
        'owner_source_sha256', 'roles', 'fixed_capture_seconds_each', 'fixed_observer_seconds',
        'observer_transport_cleanup_seconds', 'observer_handoff_seconds', 'original_run_seconds',
        'active_step_seconds', 'active_bookkeeping_seconds', 'hard_deadline_unix'), 'one-fixed-browser-request')
    require(request['schema'] == 'anas.mail-T122-browser-handoff/v1' and request['case_id'] == TEST_CASE
            and request['vm_id'] == binding['vm_id'] and request['input_sha256'] == raw_sha
            and re.fullmatch(r'[a-f0-9]{64}', request['nonce'])
            and request['operation_id_source'] == 'actual-page-Start-response'
            and request['browser_copy'] == binding['scope'] + '/cui/r1/private/browser-copy'
            and request['roles'] == value['roles'], 'request-original-scope-and-roles')
    require(request['capture_source_sha256'] == CAPTURE_SHA and request['observer_source_sha256'] == OBSERVER_SHA
            and request['transport_source_sha256'] == TRANSPORT_SHA
            and request['owner_source_sha256'] == binding['bridge']['sha256'], 'request-exact-fixed-source-pins')
    require(request['fixed_capture_seconds_each'] == 190 and request['fixed_observer_seconds'] == 1775
            and request['observer_transport_cleanup_seconds'] == 30 and request['observer_handoff_seconds'] == 20
            and request['original_run_seconds'] == 900 and request['active_bookkeeping_seconds'] == 35
            and request['active_step_seconds'] == [55, 220, 75, 15, 115, 60, 220, 105]
            and request['hard_deadline_unix'] == value['hard_deadline_unix'], 'request-original-windows')


class Bridge:
    def __init__(self, binding_path, binding_sha):
        os.umask(0o077)
        self.binding_path = canonical(binding_path)
        self.binding, self.binding_raw, self.value, products = load_binding(binding_path, binding_sha, for_bridge=True)
        self.base = Path(self.binding['formal_base'])
        self.owner = make_owner(self.binding, products)
        self.local = self.base / 'owned-checks/t122-r1-browser-handoff'
        self.local.parent.mkdir(mode=0o700, exist_ok=True)
        self.local.mkdir(mode=0o700)
        self.private = self.local / 'private'; self.private.mkdir(mode=0o700)
        self.job = Path(self.binding['guest_job_directory'])
        self.case = Path(self.binding['scope']) / 'cui/r1'
        self.deadline = timestamp(self.binding['hard_deadline_utc'])
        self.began = time.monotonic()
        self.phase_end = None
        self.tools = self.tool_budget = None
        self.jobs = []
        self.summary = {'schema': 'anas.mail-T122-browser-owner/v1', 'case_id': TEST_CASE,
            'vm_id': self.binding['vm_id'], 'attempt': 'r1', 'input_sha256': self.binding['guest_input']['guest']['sha256'],
            'bridge_completed': False, 'case_passed': None, 'owner_inspection_required': False,
            'publication_outcome_unknown': False, 'known_terminal_jobs': [], 'processes': {},
            'no_replay': True, 'remote_lifecycle_controlled': False}
        write_private(self.local / 'ready.json', {'schema': 'anas.mail-T122-bridge-ready/v1',
            'case_id': TEST_CASE, 'vm_id': self.binding['vm_id'], 'attempt': 'r1',
            'binding_sha256': binding_sha, 'guest_case_must_start_after_ready': True})

    def lease(self, seconds):
        require(time.time() + seconds + CLOSE_SECONDS < self.deadline, 'complete-normal-close-reserve')
        if self.phase_end is not None:
            require(time.monotonic() + seconds < self.phase_end, 'original-browser-phase-exhausted')

    def prelude(self):
        text = REMOTE_HELPERS
        for pair in (self.binding['guest_runner'], self.binding['guest_input']):
            row = pair['guest']
            text += '\np=exact_path(' + repr(row['path']) + ');needed(hashlib.sha256(private_raw(p)[0]).hexdigest()==' + repr(row['sha256']) + ')\n'
        return text + '\njob=Path(' + repr(str(self.job)) + ');case=Path(' + repr(str(self.case)) + ')\n'

    def wait_request(self):
        while True:
            self.lease(READ_SECONDS)
            code = self.prelude() + '''
state=job_status(job)
if state['done']:print(json.dumps({'case_finished':True,'exit_code':state['exit_code']}))
else:
 p=case/'browser-request.json'
 if not state['started'] or not p.exists():print(json.dumps({'pending':True}))
 else:
  try:raw,meta=private_raw(p);json.loads(raw,object_pairs_hook=object_pairs)
  except (json.JSONDecodeError,UnstableRead):print(json.dumps({'pending':True,'unstable_original_request':True}))
  else:print(json.dumps({'pending':False,'guest_now':time.time(),'mtime_ns':meta.st_mtime_ns,'raw':base64.b64encode(raw).decode()}))
'''
            poll_began = time.monotonic()
            packet = self.owner.remote(code, self.private, 'request-poll', READ_SECONDS)
            require(not packet.get('case_finished'), 'guest-case-ended-before-any-browser-request')
            if not packet['pending']:
                raw = base64.b64decode(packet['raw'], validate=True)
                require(len(raw) <= MAX_PRIVATE and type(packet['mtime_ns']) is int, 'request-read-bounds')
                age = packet['guest_now'] - packet['mtime_ns'] / 1e9
                require(0 <= age <= 20, 'request-old-or-clock-unknown')
                # Whole read RTT is charged; never start a new2235 after read.
                self.phase_end = poll_began + BROWSER_SECONDS - age
                request = json_value(raw)
                request_valid(request, self.binding, self.value, self.binding['guest_input']['guest']['sha256'])
                write_private(self.private / 'browser-request.json', raw, raw=True)
                self.request, self.request_raw = request, raw
                self.summary['request_sha256'] = hashlib.sha256(raw).hexdigest()
                return
            self.lease(POLL_SECONDS)
            time.sleep(POLL_SECONDS)

    def prepare_tools(self):
        began_ns = time.monotonic_ns()  # Before import and all manifest reads.
        tools = self.binding['tools']
        self.tools = module(tools['module']['path'], 't122_fixed_browser_tools', TOOLS_SHA)
        manifest = json_value(checked_ref(tools['manifest'], private=False, parent=self.base / 'frozen'))
        self.node, self.chrome = manifest['node']['path'], manifest['chrome_executable']['path']
        self.tool_context = self.tools.context(self.base, self.owner.context, 'checks', 'r1', test_case=TEST_CASE)
        self.tool_budget = self.tools.Budget(self.base, self.tool_context, self.owner.browser,
            TOOLS_SHA, prefix=None, preparation_began_ns=began_ns)

    def invoke(self, index, script, input_path, output):
        label, role_name, role, seconds = JOBS[index]
        source = CAPTURE_SHA if index < 2 else OBSERVER_SHA
        remaining_jobs = sum(item[3] + CLEANUP_SECONDS + 20 for item in JOBS[index + 1:])
        unused_tools = self.tool_budget.report()['remaining_ns'] / 1e9
        # Current return has20 total;10 is reserved for the final transfer.
        # Preceding polls/serialization use that same existing allowance.
        self.lease(seconds + CLEANUP_SECONDS + remaining_jobs + PUBLISH_SECONDS + unused_tools)
        require(script == self.base / 'frozen' / ('mail-outbound-delivery-role-capture.mjs'
            if index < 2 else 'mail-verification-checks-actual-observe.mjs'), 'fixed-script-path')
        self.tool_budget.gate(label, script)
        self.lease(seconds + CLEANUP_SECONDS + remaining_jobs + PUBLISH_SECONDS)
        read_source(script, source)
        argv = [self.node, str(script), str(input_path)]
        if index < 2:
            argv.append(str(output))
        write_private(self.private / (label + '-intent.json'), {'schema': 'anas.mail-T122-browser-job-intent/v1',
            'label': label, 'source_sha256': source, 'argv': argv, 'process_seconds': seconds,
            'cleanup_seconds': CLEANUP_SECONDS, 'no_retry': True})
        invocation_error = None
        try:
            self.owner.invoke(argv, self.private, label, seconds)
        except Exception as error:
            invocation_error = safe_error(error)
        #675c raises after a clean nonzero exit. Preserve that real terminal.
        # Missing or unclean ledgers remain UNKNOWN and cannot pass this read.
        bundle, ledger = transport_evidence(self.private, label, source, seconds, require_success=False)
        self.summary['known_terminal_jobs'].append(label)
        self.summary['processes'][label] = {key: ledger[key] for key in ('exit_code', 'timed_out',
            'owned_descendants_stopped', 'elapsed_seconds')}
        self.jobs.append(bundle)
        if invocation_error is not None:
            self.summary['processes'][label]['transport_raised'] = invocation_error
        if index < 2:
            require(ledger['exit_code'] == 0, 'known-capture-exit-failure-inspection-required')
        else:
            require(ledger['exit_code'] in (0, 1), 'observer-exit-outside-known-result-protocol')
        return ledger

    def capture(self, index):
        label, name, role, seconds = JOBS[index]
        value = json_value(checked_ref(self.binding['roles'][name], parent=self.base))
        require(value['provider'] == 'llng' and value['formal_core'] is True
                and value['workspace'] == self.binding['workspace']
                and value['username'] == {'ordinary': 'nan_mail_user', 'administrator': 'nan_mail_admin'}[name], 'normal-personnel-input')
        require(value['portal_origin'] == 'https://portal.nan.hlong.wang:10000'
                and value['mail_origin'] == 'https://mail.nan.hlong.wang:10000'
                and value['iam_issuer'] in ('https://auth.nan.hlong.wang:10000', 'https://auth.nan.hlong.wang:10000/'), 'normal-fixed-origins')
        require('role' not in value or value['role'] == role, 'normal-role-conflict')
        value['role'] = role
        inp = self.private / (label + '-input.json'); write_private(inp, value)
        output = self.local / (label + '-output')
        self.invoke(index, self.base / 'frozen/mail-outbound-delivery-role-capture.mjs', inp, output)
        result = json_value(read_bytes(output / 'result.json', private=True))
        browser = json_value(read_bytes(output / 'private/browser.json', private=True))
        require(result.get('schema') == 'anas.mail-outbound-delivery-role-capture/v1'
                and result.get('script_sha256') == CAPTURE_SHA and result.get('role') == role
                and result.get('success') is True and result.get('actual_role_and_current_person_verified') is True
                and result.get('only_actual_Mail_session_cookie_retained') is True
                and result.get('native_or_Roundcube_capture') is False, 'actual-role-capture-failed')
        require(browser.get('schema') == 'anas.mail-outbound-delivery-role-private/v1'
                and browser.get('role') == role and browser.get('provider') == 'llng'
                and browser['ca_pem'] == value['ca_pem'] and browser['leaf_pem'] == value['leaf_pem']
                and browser['origins'] == {'portal': value['portal_origin'], 'mail': value['mail_origin'], 'iam': 'https://auth.nan.hlong.wang:10000'}
                and 0 <= time.time() - timestamp(browser['captured_at']) < 240, 'actual-capture-TLS-and-freshness')
        return output, reference(output / 'private/browser.json')

    def files_for_return(self, roots):
        rows, total, selected = [], 0, []
        # Every capture/observer result artifact is copied. Chrome profiles stay
        # in the complete later Mac archive and are not promoted into API proof.
        for output in roots:
            for path in sorted(output.rglob('*')):
                require(not path.is_symlink(), 'result-tree-symlink')
                if path.is_file():
                    selected.append(path)
                else:
                    require(path.is_dir(), 'result-tree-special-file')
        for bundle in self.jobs:
            selected.extend(Path(bundle[k]['path']) for k in ('process_result', 'owned_initial', 'owned_final', 'stdout', 'stderr'))
        mapping = {}
        for path in sorted(set(selected)):
            data = read_bytes(path, private=True, limit=8 * 1024 * 1024)
            relative = path.relative_to(self.local).as_posix()
            require(re.fullmatch(r'[A-Za-z0-9._/-]+', relative) and '..' not in Path(relative).parts, 'safe-result-relative-name')
            total += len(data); require(total <= MAX_TRANSFER and len(rows) < 512, 'complete-result-transfer-bound')
            target = str(Path(self.request['browser_copy']) / relative)
            row = {'path': target, 'sha256': hashlib.sha256(data).hexdigest(), 'bytes': len(data)}
            mapping[str(path)] = row
            rows.append({'relative': relative, 'sha256': row['sha256'], 'bytes': row['bytes'], 'base64': base64.b64encode(data).decode()})
        return rows, mapping

    def publish(self, roots, evidence_path):
        rows, mapping = self.files_for_return(roots)
        jobs = [{key: mapping[value['path']] if key in ('process_result', 'owned_initial', 'owned_final', 'stdout', 'stderr')
                 else value for key, value in bundle.items()} for bundle in self.jobs]
        response = {'schema': 'anas.mail-T122-browser-return/v1', 'case_id': TEST_CASE,
            'vm_id': self.binding['vm_id'], 'input_sha256': self.binding['guest_input']['guest']['sha256'],
            'nonce': self.request['nonce'], 'request_sha256': self.summary['request_sha256'],
            'jobs': jobs, 'evidence': mapping[str(evidence_path)]}
        raw = (json.dumps(response, ensure_ascii=False, indent=2) + '\n').encode()
        write_private(self.private / 'browser-response.json', raw, raw=True)
        write_private(self.private / 'single-publication-intent.json', {'schema': 'anas.mail-T122-publication-intent/v1',
            'request_sha256': self.summary['request_sha256'], 'response_sha256': hashlib.sha256(raw).hexdigest(),
            'file_inventory': [{k: row[k] for k in ('relative', 'sha256', 'bytes')} for row in rows], 'no_retry': True})
        self.lease(PUBLISH_SECONDS)
        self.summary['publication_outcome_unknown'] = True
        code = self.prelude() + '\nrows=' + repr(rows) + '\nresponse=' + repr(base64.b64encode(raw).decode()) + '\nrequest_raw=' + repr(base64.b64encode(self.request_raw).decode()) + '\n'
        code += '''
state=job_status(job);needed(state['started'] and not state['done'])
original,meta=private_raw(case/'browser-request.json');needed(original==base64.b64decode(request_raw))
needed(time.time()<meta.st_mtime_ns/1e9+2235)
root=exact_path(case/'private/browser-copy');needed(root.is_dir() and root.stat().st_uid==0 and stat.S_IMODE(root.stat().st_mode)==0o700)
needed(list(root.iterdir())==[])
for row in rows:
 rel=Path(row['relative']);needed(not rel.is_absolute() and '..' not in rel.parts)
 target=exact_path(root/rel);target.parent.mkdir(mode=0o700,parents=True,exist_ok=True)
 payload=base64.b64decode(row['base64'],validate=True);needed(len(payload)==row['bytes'] and hashlib.sha256(payload).hexdigest()==row['sha256'])
 with target.open('xb') as out:os.fchmod(out.fileno(),0o600);out.write(payload);out.flush();os.fsync(out.fileno())
 needed(private_raw(target,8388608)[0]==payload)
for directory in sorted([root,*[p for p in root.rglob('*') if p.is_dir()]],reverse=True):
 fd=os.open(directory,os.O_RDONLY|os.O_DIRECTORY|os.O_NOFOLLOW)
 try:os.fsync(fd)
 finally:os.close(fd)
needed(time.time()<meta.st_mtime_ns/1e9+2235)
target=case/'browser-response.json';temporary=case/'browser-response.json.publishing'
needed(not target.exists() and not temporary.exists());payload=base64.b64decode(response,validate=True)
with temporary.open('xb') as out:os.fchmod(out.fileno(),0o600);out.write(payload);out.flush();os.fsync(out.fileno())
libc=ctypes.CDLL(None,use_errno=True);rename=libc.renameat2;rename.argtypes=[ctypes.c_int,ctypes.c_char_p,ctypes.c_int,ctypes.c_char_p,ctypes.c_uint];rename.restype=ctypes.c_int
needed(rename(-100,os.fsencode(temporary),-100,os.fsencode(target),1)==0)
fd=os.open(case,os.O_RDONLY|os.O_DIRECTORY|os.O_NOFOLLOW)
try:os.fsync(fd)
finally:os.close(fd)
needed(private_raw(target)[0]==payload and time.time()<meta.st_mtime_ns/1e9+2235)
print(json.dumps({'publication_confirmed':True,'single_atomic_no_replace':True,'files':len(rows)}))
'''
        ack = self.owner.remote(code, self.private, 'single-response-publish', PUBLISH_SECONDS)
        require(ack == {'publication_confirmed': True, 'single_atomic_no_replace': True, 'files': len(rows)}, 'original-response-acknowledgement-unknown')
        self.lease(0)
        self.summary['publication_outcome_unknown'] = False
        self.summary['response_sha256'] = hashlib.sha256(raw).hexdigest()

    def execute(self):
        try:
            self.wait_request()
            self.prepare_tools()
            ordinary_dir, ordinary = self.capture(0)
            administrator_dir, administrator = self.capture(1)
            observer_dir = self.local / 'actual-checks-output'
            inp = self.private / 'actual-checks-input.json'
            write_private(inp, {'schema': 'anas.mail-T122-observer-input/v1', 'case_id': TEST_CASE,
                'request': reference(self.private / 'browser-request.json'),
                'administrator_capture': administrator, 'ordinary_capture': ordinary,
                'observer_sha256': OBSERVER_SHA, 'output': str(observer_dir), 'chrome_executable': self.chrome})
            ledger = self.invoke(2, self.base / 'frozen/mail-verification-checks-actual-observe.mjs', inp, observer_dir)
            evidence_path = observer_dir / 'evidence.json'
            evidence = json_value(read_bytes(evidence_path, private=True, limit=8 * 1024 * 1024))
            require(evidence.get('schema') == 'anas.mail-T122-actual-browser-evidence/v1'
                    and evidence.get('outcome') in ('PASS', 'FAIL') and evidence.get('unknown_write') is False
                    and evidence['draft']['state'] in ('unchanged', 'restored')
                    and ((ledger['exit_code'] == 0) == (evidence['outcome'] == 'PASS')), 'observer-outcome-known-and-consistent')
            report = self.tool_budget.report()
            self.tools.validate_report(report, self.tool_context, TOOLS_SHA, self.owner.browser, False)
            require([row['label'] for row in report['records']] == [item[0] for item in JOBS]
                    and all(row['status'] == 'VERIFIED' for row in report['records']), 'all-three-tool-gates-required')
            write_private(self.private / 'tool-budget-report.json', report)
            self.publish([ordinary_dir, administrator_dir, observer_dir], evidence_path)
            require(read_bytes(self.binding_path, private=True) == self.binding_raw, 'binding-drift')
            self.summary.update(bridge_completed=True, case_passed=evidence['outcome'] == 'PASS')
        except BaseException as error:
            self.summary.update(bridge_completed=False, owner_inspection_required=True, failure_type=safe_error(error))
            try:
                write_private(self.private / 'failure.json', {'error_type': safe_error(error),
                    'known_terminal_jobs': self.summary['known_terminal_jobs'],
                    'publication_outcome_unknown': self.summary['publication_outcome_unknown'], 'no_replay': True})
            except BaseException:
                self.summary['failure_record_unknown'] = True
        finally:
            if self.tool_budget is not None and not (self.private / 'tool-budget-report.json').exists():
                try:
                    write_private(self.private / 'tool-budget-report.json', self.tool_budget.report())
                except BaseException:
                    self.summary.update(bridge_completed=False, owner_inspection_required=True, tool_report_unknown=True)
            self.summary['elapsed_seconds'] = time.monotonic() - self.began
            try:
                write_private(self.local / 'summary.json', self.summary)
            except BaseException:
                self.summary.update(bridge_completed=False, owner_inspection_required=True, summary_write_unknown=True)
        return self.summary


def main(argv=None):
    require(FINAL_INPUTS_FROZEN, 'T122-owner-candidate-UNFROZEN')
    parser = argparse.ArgumentParser()
    parser.add_argument('--binding', required=True)
    parser.add_argument('--binding-sha256', required=True)
    args = parser.parse_args(argv)
    result = Bridge(args.binding, args.binding_sha256).execute()
    print(json.dumps(result), flush=True)
    return 0 if result['bridge_completed'] else 1


if __name__ == '__main__':
    try:
        raise SystemExit(main())
    except Exception as error:
        print(json.dumps({'case_id': TEST_CASE, 'stage': 'binding-or-construction',
            'status': 'REFUSED_OR_UNKNOWN', 'error_type': safe_error(error), 'no_replay': True}), flush=True)
        raise SystemExit(1)
