#!/usr/bin/env python3
# TEST_CASES: MAILMOD-T-122
"""Only new T122 owner boundaries: mocked transport/processes and real tinyFS.

No actual subprocess, browser, tool worker, SSH, SQL, Docker or network is run.
The close tests execute the exact selected production admission block, not the
normal shutdown tail. Existing source-layer/shared-tool tests are not selected.
"""
import ast
import contextlib
import copy
import hashlib
import importlib.util
import io
import json
import os
from pathlib import Path
import stat
import subprocess
import sys
import tempfile
import types
import unittest
from unittest import mock

PACKET = Path(os.environ['T122_CONTROL_PACKET']).resolve()
ARTIFACTS = Path(os.environ['T122_CONTROL_ARTIFACTS']).resolve()
ARTIFACTS.mkdir(mode=0o700, parents=True, exist_ok=True)

def load(name, path):
    spec = importlib.util.spec_from_file_location(name, path)
    value = importlib.util.module_from_spec(spec)
    sys.modules[name] = value
    spec.loader.exec_module(value)
    return value

SOURCE = PACKET / 'source/test-env/scripts'
h = load('t122_control_bridge', SOURCE / 'mail-verification-checks-browser-handoff.py')
m = load('t122_control_owner', SOURCE / 'server-mail-verification-checks-owner.py')
c = load('t122_control_closer', PACKET / 'candidate/close-T122-runtime-template-r1.py')
KIND = 'Darwin kernel PID/UID/microsecond birth'
BIRTH = {'pid': 45678, 'uid': os.getuid(), 'start_seconds': 123456, 'start_microseconds': 123}

class Clock:
    def __init__(self):
        self.mono, self.wall = 1000.0, 100000.0
    def monotonic(self): return self.mono
    def time(self): return self.wall
    def advance(self, seconds): self.mono += seconds; self.wall += seconds

class StoppedTransport:
    @staticmethod
    def birth(pid): return None
    @staticmethod
    def identity(value): return dict(value)

class GateReached(Exception): pass


def directory(parent, name):
    p = parent / name
    p.mkdir(mode=0o700, parents=True, exist_ok=True)
    os.chmod(p, 0o700)
    return p


def ledger(folder, label, exit_code=0, *, omit=None, unknown=False):
    root = dict(BIRTH)
    result = {'exit_code': exit_code, 'timed_out': False, 'owned_descendants_stopped': not unknown,
        'identity_kind': KIND, 'argument_transition_processes': [],
        'reused_or_changed_birth_pids_ignored': [], 'observation_error': None,
        'cleanup_error': None, 'elapsed_seconds': 1.25}
    initial = {'identity_kind': KIND, 'root_pid': root['pid'], 'identities': [root], 'initial_observation_error': None}
    final = {'identity_kind': KIND, 'identities': [root], 'unresolved_user_changes': []}
    for suffix, data in [('-process-result.json', result), ('-owned-processes.json', initial),
                         ('-owned-processes-final.json', final), ('.stdout', b'{}\n'), ('.stderr', b'')]:
        if suffix == omit:
            continue
        h.write_private(folder / (label + suffix), data, raw=isinstance(data, bytes))
    return result


def fake_tools():
    return types.SimpleNamespace(context=lambda *a, **k: {}, validate_report=lambda *a, **k: None)


def terminal_fixture(base, *, guest_pass=True, observer_exit=0):
    case = directory(base, 'owned-checks/t122-r1')
    private = directory(case, 'private')
    bridge_root = directory(base, 'owned-checks/t122-r1-browser-handoff')
    bp = directory(bridge_root, 'private')
    dispatch = directory(base, 'owned-checks/t122-r1-dispatch')
    dp = directory(dispatch, 'private')
    owner_context = base / 'owner-context.json'; h.write_private(owner_context, {})
    binding_path = base / 'binding.json'; h.write_private(binding_path, {'controlled': True})
    binding_sha = h.reference(binding_path)['sha256']
    binding = {'formal_base': str(base), 'vm_id': 'anas-mail-lab-123456789abc', 'attempt': 'r1',
        'guest_input': {'guest': {'sha256': '1' * 64}},
        'guest_runner': {'guest': {'sha256': '2' * 64}},
        'case_owner': {'path': str(SOURCE / 'server-mail-verification-checks-owner.py'), 'sha256': '3' * 64},
        'bridge': {'path': str(SOURCE / 'mail-verification-checks-browser-handoff.py'), 'sha256': '4' * 64},
        'common': {'sha256': '5' * 64}, 'owner_context': h.reference(owner_context),
        'tools': {'module': {'path': str(base / 'frozen/mail-outbound-browser-tools.py')}}}
    labels = [job[0] for job in h.JOBS]
    processes = {}
    for index, label in enumerate(labels):
        value = ledger(bp, label, observer_exit if index == 2 else 0)
        processes[label] = {key: value[key] for key in ['exit_code', 'timed_out', 'owned_descendants_stopped', 'elapsed_seconds']}
    bridge = {'schema': 'anas.mail-T122-browser-owner/v1', 'case_id': m.CASE_ID,
        'vm_id': binding['vm_id'], 'attempt': 'r1', 'input_sha256': '1' * 64,
        'bridge_completed': True, 'owner_inspection_required': False, 'publication_outcome_unknown': False,
        'known_terminal_jobs': labels, 'processes': processes, 'case_passed': observer_exit == 0}
    h.write_private(bridge_root / 'summary.json', bridge)
    h.write_private(bp / 'tool-budget-report.json', {'records': [{'label': x, 'status': 'VERIFIED'} for x in labels], 'inspection_required': False})
    actual = {'runner_exit_code': 0 if guest_pass else 1, 'exact_runner_identity': {'controlled': True},
        'exact_runner_process_ended': True, 'original_summary_present': True, 'actual': {
        'schema': 'anas.mail-T122-case-result/v1', 'case_id': m.CASE_ID, 'input_sha256': '1' * 64,
        'case_passed': guest_pass, 'case_status': 'PASS' if guest_pass else 'FAIL',
        'normal_configuration_restored': True, 'Full_daemon_stopped': True,
        'browser_known_clean_terminal': True, 'inspection_required': False,
        'scope_closed': False, 'normal_export_and_scope_close_pending': True}}
    owner = {'schema': 'anas.mail-T122-sole-owner-case/v1', 'test_case': m.CASE_ID, 'vm_id': binding['vm_id'],
        'attempt': 'r1', 'normal_close_ready': True, 'known_clean_terminal': True,
        'owner_inspection_required': False, 'remote_outcome_unconfirmed': False,
        'guest_job_launch_count': 1, 'bridge_start_count': 1, 'signals_sent_to_case_or_bridge': False,
        'Core_or_guest_job_replayed': False, 'owner_sha256': '3' * 64, 'common_sha256': '5' * 64,
        'input_sha256': '1' * 64, 'guest_runner_sha256': '2' * 64, 'actual': actual, 'passed': guest_pass,
        'private_export': {'host_ACK_known': True, 'complete_original_guest_members_verified': True},
        'bridge_summary_sha256': h.reference(bridge_root / 'summary.json')['sha256'],
        'bridge_exit_code': 0, 'exact_bridge_birth_gone': True}
    h.write_private(case / 'summary.json', owner)
    h.write_private(private / 'bridge-process-identity.json', {'source_sha256': '4' * 64, 'kernel_identity': BIRTH})
    argv = [sys.executable, binding['case_owner']['path'], '--worker', '--binding', str(binding_path),
        '--binding-sha256', binding_sha, '--bridge', binding['bridge']['path'], '--bridge-sha256', '4' * 64]
    h.write_private(dp / 'intent.json', {'schema': 'anas.mail-T122-Mac-owner-dispatch/v1', 'python': sys.executable,
        'argv': argv, 'source_sha256': '3' * 64, 'binding_path': str(binding_path), 'binding_sha256': binding_sha})
    output = {'case_id': m.CASE_ID, 'passed': guest_pass, 'normal_close_ready': True, 'owner_inspection_required': False,
        'summary': str(case / 'summary.json')}
    h.write_private(dp / 'worker.stdout', json.dumps(output).encode(), raw=True)
    h.write_private(dp / 'worker.stderr', b'', raw=True)
    h.write_private(dp / 'identity.json', {'kernel_identity': BIRTH, 'argv': argv})
    h.write_private(dp / 'result.json', {'schema': 'anas.mail-T122-Mac-owner-terminal/v1', 'known_terminal': True,
        'exit_code': 0 if guest_pass else 1, 'signals_sent': False, 'process_replayed': False,
        'stdout_sha256': h.reference(dp / 'worker.stdout')['sha256'], 'stderr_sha256': h.reference(dp / 'worker.stderr')['sha256'],
        'completion_aggregate_seconds': 2.0, 'kernel_identity': BIRTH})
    return types.SimpleNamespace(base=base, case=case, private=private, bridge_root=bridge_root, bp=bp,
        dispatch=dispatch, dp=dp, binding=binding, actual=actual, bridge=bridge, owner=owner)


def production_close_gate():
    """Compile the exact unmodified case-admission block from closer.main.

    Binding/prelease validation and lifecycle tail are statically reviewed;
    they are not falsely claimed as exercised by this controlled block.
    """
    source = (PACKET / 'candidate/close-T122-runtime-template-r1.py').read_text()
    tree = ast.parse(source)
    main = next(x for x in tree.body if isinstance(x, ast.FunctionDef) and x.name == 'main')
    first = next(i for i, x in enumerate(main.body) if isinstance(x, ast.Assign) and any(isinstance(t, ast.Name) and t.id == 'case_root' for t in x.targets))
    last = next(i for i, x in enumerate(main.body) if isinstance(x, ast.Assign) and any(isinstance(t, ast.Name) and t.id == 'tunnel_path' for t in x.targets))
    selected = copy.deepcopy(main.body[first:last])
    selected.append(ast.Return(value=ast.Name(id='case_results', ctx=ast.Load())))
    fn = ast.FunctionDef(name='actual_gate', args=ast.arguments(posonlyargs=[], args=[], kwonlyargs=[], kw_defaults=[], defaults=[]), body=selected, decorator_list=[])
    compiled = ast.fix_missing_locations(ast.Module(body=[fn], type_ignores=[]))
    record = {'source_sha256': hashlib.sha256(source.encode()).hexdigest(), 'first_line': main.body[first].lineno,
        'last_line': main.body[last - 1].end_lineno, 'exact_source_AST_block': True, 'normal_tail_executed': False}
    (ARTIFACTS / 'close-gate-production-selection.json').write_text(json.dumps(record, indent=2) + '\n')
    return compile(compiled, str(PACKET / 'candidate/close-T122-runtime-template-r1.py'), 'exec')

class Controls(unittest.TestCase):
    def fresh(self, label):
        return Path(tempfile.mkdtemp(prefix=label + '-', dir=ARTIFACTS)).resolve()

    def test_fixed_three_job_dispatch(self):
        for mode in ['candidate-disabled', 'complete-order', 'tool-unknown', 'capture-known-1', 'missing-final-ledger', 'cleanup-unknown']:
            with self.subTest(mode=mode):
                if mode == 'candidate-disabled':
                    with mock.patch.object(m.subprocess, 'Popen', side_effect=AssertionError('unexpected child')) as popen:
                        with self.assertRaises(m.OwnerError): m.main([])
                        with self.assertRaises(h.HandoffError): h.main([])
                        with self.assertRaises(AssertionError): c.main()
                        popen.assert_not_called()
                    tree = ast.parse((SOURCE / 'server-mail-verification-checks-e2e.py').read_text())
                    values = {x.targets[0].id: ast.literal_eval(x.value) for x in tree.body if isinstance(x, ast.Assign) and isinstance(x.targets[0], ast.Name) and x.targets[0].id in ['PHASES', 'STAGE_SECONDS', 'NORMAL_CLOSE_SECONDS', 'PRIVATE_EXPORT_SECONDS', 'BOOKKEEPING_SECONDS', 'OWNER_FINAL_POLL_SECONDS', 'CASE_SECONDS_PROPOSAL']}
                    self.assertEqual(sum(x[1] for x in values['PHASES']) + values['STAGE_SECONDS'] + values['NORMAL_CLOSE_SECONDS'] + values['PRIVATE_EXPORT_SECONDS'] + sum(values['BOOKKEEPING_SECONDS'].values()) + values['OWNER_FINAL_POLL_SECONDS'], 12590)
                    self.assertEqual(values['CASE_SECONDS_PROPOSAL'], 12590)
                    continue
                base = self.fresh(mode); private = directory(base, 'private'); calls=[]; gates=[]
                obj = h.Bridge.__new__(h.Bridge); obj.base=base; obj.private=private; obj.node='/controlled/fixed-node'
                obj.jobs=[]; obj.summary={'known_terminal_jobs': [], 'processes': {}}; obj.lease=lambda seconds: None
                def gate(label, script):
                    gates.append((label, str(script)))
                    if mode == 'tool-unknown': raise RuntimeError('controlled unknown')
                obj.tool_budget = types.SimpleNamespace(report=lambda:{'remaining_ns':30_000_000_000}, gate=gate)
                def invoke(argv, folder, label, seconds):
                    calls.append((list(argv), label, seconds))
                    exit_code = 1 if mode == 'capture-known-1' or label == 'actual-checks' else 0
                    ledger(folder, label, exit_code, omit='-owned-processes-final.json' if mode == 'missing-final-ledger' else None, unknown=mode == 'cleanup-unknown')
                    if exit_code: raise RuntimeError('controlled675 known nonzero after all ledgers')
                obj.owner=types.SimpleNamespace(invoke=invoke)
                indexes=[0,1,2] if mode == 'complete-order' else [0]
                with mock.patch.object(h, 'read_source', return_value=b'controlled fixed input'):
                    if mode == 'complete-order':
                        for index in indexes:
                            script=base/'frozen'/('mail-outbound-delivery-role-capture.mjs' if index<2 else 'mail-verification-checks-actual-observe.mjs')
                            obj.invoke(index, script, private/'input.json', base/'output')
                        self.assertEqual([x[1] for x in calls], [x[0] for x in h.JOBS])
                        self.assertEqual([x[2] for x in calls], [140,140,1775])
                        self.assertEqual([len(x[0]) for x in calls], [4,4,3])
                        self.assertEqual(obj.summary['processes']['actual-checks']['exit_code'],1)
                        self.assertEqual(len(gates),3)
                    else:
                        with self.assertRaises((h.HandoffError, RuntimeError, FileNotFoundError)):
                            obj.invoke(0, base/'frozen/mail-outbound-delivery-role-capture.mjs', private/'input.json', base/'output')
                        self.assertEqual(len(calls),0 if mode=='tool-unknown' else 1)
                        self.assertEqual(obj.summary['known_terminal_jobs'], ['ordinary-capture'] if mode=='capture-known-1' else [])
                        if mode=='capture-known-1':
                            self.assertEqual(obj.summary['processes']['ordinary-capture']['exit_code'],1)
                            self.assertTrue(obj.summary['processes']['ordinary-capture']['owned_descendants_stopped'])

    def test_owner_terminal_complete_return(self):
        for mode in ['pass', 'known-fail', 'guest-fail-observer-pass', 'missing-job', 'missing-restore', 'unknown-ACK']:
            with self.subTest(mode=mode):
                f=terminal_fixture(self.fresh(mode), guest_pass=mode=='pass', observer_exit=1 if mode=='known-fail' else 0)
                if mode=='missing-job': (f.bp/'administrator-capture-owned-processes-final.json').unlink()
                if mode=='missing-restore': f.actual['actual']['normal_configuration_restored']=False
                if mode=='unknown-ACK':
                    f.bridge['publication_outcome_unknown']=True
                    (f.bridge_root/'summary.json').write_text(json.dumps(f.bridge))
                obj=m.CaseOwner.__new__(m.CaseOwner); obj.h=h; obj.binding=f.binding
                obj.binding_path=f.base/'binding.json'; obj.binding_raw=obj.binding_path.read_bytes()
                obj.bridge_root=f.bridge_root; obj.private=f.private; obj.summary={}
                obj.bridge=types.SimpleNamespace(pid=BIRTH['pid'],wait=lambda timeout:0)
                obj.bridge_birth=BIRTH; obj.owner=types.SimpleNamespace(browser=StoppedTransport())
                with mock.patch.object(h,'module',return_value=fake_tools()):
                    if mode in ['pass','known-fail','guest-fail-observer-pass']:
                        result=obj.confirm_terminal(f.actual)
                        self.assertEqual(result['case_passed'], mode=='pass')
                        self.assertTrue(obj.summary['known_clean_terminal'])
                        self.assertEqual(obj.summary['original_guest_failure_preserved'], mode!='pass')
                    else:
                        with self.assertRaises((m.OwnerError,h.HandoffError,FileNotFoundError)):obj.confirm_terminal(f.actual)
                        self.assertFalse(obj.summary.get('known_clean_terminal',False))

    def test_export_accepts_only_exact_owned_service_token(self):
        base=self.fresh('export-service-owner');directory(base,'private');clock=Clock()
        obj=m.CaseOwner.__new__(m.CaseOwner);obj.h=h;obj.base=base
        obj.output=base/'guest/cui/r1';obj.job=base/'guest/t122-owner-r1';obj.stage=base/'inputs/t122-runner-r1'
        obj.binding={'inputs':str(base/'inputs'),'guest_input':{'guest':{'sha256':'a'*64}}}
        obj.deadline=clock.wall+10000;obj.summary={'known_clean_terminal':True}
        obj.owner=types.SimpleNamespace(guard=lambda:'',ssh=['controlled-ssh'],indeterminate=False)
        with mock.patch.object(m,'time',clock),mock.patch.object(m.subprocess,'Popen',side_effect=GateReached) as popen:
            with self.assertRaises(GateReached):obj.export()
        popen.assert_called_once()
        generated=ast.parse((base/'private/T122-case-export-r1/guest-code.py').read_text())
        selected=[node for node in generated.body if
            isinstance(node,ast.FunctionDef) and node.name=='exact_file' or
            isinstance(node,ast.Assign) and any(isinstance(t,ast.Name) and t.id=='service_token' for t in node.targets)]
        self.assertEqual(len(selected),2)
        namespace={'Path':Path,'stat':stat,'hashlib':hashlib}
        exec(compile(ast.Module(body=selected,type_ignores=[]),'<actual-generated-export-policy>','exec'),namespace)
        token=namespace['service_token'];self.assertEqual(token,obj.output/'private/full/credentials/mail-cui/token')
        token.parent.mkdir(mode=0o700,parents=True)
        ordinary=obj.output/'private/ordinary.json'
        for path in (token,ordinary):path.write_bytes(b'synthetic local export fixture\n');path.chmod(0o400)
        original_lstat=Path.lstat
        cases=[('service',token,65532,65532,0o400,1,True),
               ('root',ordinary,0,0,0o600,1,True),
               ('wrong-service-uid',token,0,65532,0o400,1,False),
               ('wrong-service-gid',token,65532,0,0o400,1,False),
               ('writable-service',token,65532,65532,0o600,1,False),
               ('group-readable-service',token,65532,65532,0o440,1,False),
               ('other-nonroot-file',ordinary,65532,65532,0o400,1,False),
               ('linked-service',token,65532,65532,0o400,2,False)]
        for label,path,uid,gid,mode,nlink,accepted in cases:
            with self.subTest(case=label):
                def remote_lstat(current,*args,**kwargs):
                    value=original_lstat(current,*args,**kwargs)
                    if current!=path:return value
                    fields={key:getattr(value,key) for key in ('st_dev','st_ino','st_size','st_mtime_ns','st_uid','st_gid','st_mode','st_nlink')}
                    fields.update(st_uid=uid,st_gid=gid,st_mode=stat.S_IFREG|mode,st_nlink=nlink)
                    return types.SimpleNamespace(**fields)
                with mock.patch.object(Path,'lstat',remote_lstat):
                    if accepted:
                        result=namespace['exact_file'](path)
                        self.assertEqual(result,{'path':path.relative_to('/').as_posix(),'bytes':path.stat().st_size,'sha256':hashlib.sha256(path.read_bytes()).hexdigest()})
                    else:
                        with self.assertRaises(AssertionError):namespace['exact_file'](path)

    def test_supervisor_worker_receipt(self):
        modes=['pass','known-fail','early-known-1','missing-summary','stdout-mismatch','wait-unknown','late-receipt','receipt-write-unknown','export-wait-unknown']
        for mode in modes:
            with self.subTest(mode=mode):
                base=self.fresh(mode); clock=Clock(); signals=[]; calls=[]
                if mode=='export-wait-unknown':
                    directory(base,'private')
                    child=types.SimpleNamespace(pid=BIRTH['pid'],wait=lambda timeout:(_ for _ in ()).throw(subprocess.TimeoutExpired(['controlled-ssh'],timeout)),poll=lambda:None,
                        kill=lambda:signals.append('kill'),terminate=lambda:signals.append('terminate'))
                    obj=m.CaseOwner.__new__(m.CaseOwner);obj.h=h;obj.base=base;obj.output=Path('/controlled/cui/r1');obj.job=Path('/controlled/t122-owner-r1');obj.stage=Path('/controlled/inputs/t122-runner-r1')
                    obj.binding={'inputs':'/controlled/inputs','guest_input':{'guest':{'sha256':'a'*64}}};obj.deadline=clock.wall+10000;obj.summary={'known_clean_terminal':True}
                    obj.owner=types.SimpleNamespace(guard=lambda:'',ssh=['controlled-ssh'],indeterminate=False,
                        browser=types.SimpleNamespace(birth=lambda pid:dict(BIRTH),identity=lambda x:dict(x)),remote=mock.Mock(side_effect=AssertionError('ACK must not run')))
                    with mock.patch.object(m,'time',clock),mock.patch.object(m.subprocess,'Popen',return_value=child) as popen,mock.patch.object(m.subprocess,'run',side_effect=AssertionError('automatic-kill run forbidden')):
                        with self.assertRaises(subprocess.TimeoutExpired):obj.export()
                    self.assertEqual(popen.call_count,1);self.assertEqual(signals,[]);self.assertTrue(obj.owner.indeterminate)
                    saved=h.json_value(h.read_bytes(base/'private/T122-case-export-r1/transport-identity.json',private=True))
                    self.assertEqual(saved['kernel_identity'],BIRTH)
                    unknown=h.json_value(h.read_bytes(base/'private/T122-case-export-r1/transport-unknown.json',private=True))
                    self.assertIsNone(unknown['actual_exit_code_if_observed']);self.assertFalse(unknown['signals_sent'])
                    obj.owner.remote.assert_not_called();continue
                directory(base,'owned-checks')
                binding_path=base/'binding.json';h.write_private(binding_path,{'controlled':True});binding_sha=h.reference(binding_path)['sha256']
                binding={'formal_base':str(base),'case_owner':{'path':str(Path(m.__file__)),'sha256':'a'*64},
                    'bridge':{'path':str(Path(h.__file__)),'sha256':'b'*64}}
                args=types.SimpleNamespace(binding=str(binding_path),binding_sha256=binding_sha,bridge=binding['bridge']['path'],bridge_sha256='b'*64)
                value={'stage_started_unix':clock.wall-1}; birth_calls=[]
                def birth(pid):
                    birth_calls.append(pid)
                    return dict(BIRTH) if len(birth_calls)==1 or mode=='wait-unknown' else None
                transport=types.SimpleNamespace(birth=birth,identity=lambda x:dict(x))
                transport_owner=types.SimpleNamespace(browser=transport)
                passed=mode not in ['known-fail','early-known-1']
                status=0 if passed else 1
                class FakeChild:
                    pid=BIRTH['pid']
                    def __init__(self,argv,**kw):self.out=kw['stdout'];calls.append(list(argv))
                    def wait(self,timeout):
                        if mode=='wait-unknown':raise subprocess.TimeoutExpired(calls[0],timeout)
                        case=directory(base,'owned-checks/t122-r1')
                        result={'passed':passed,'normal_close_ready':mode!='early-known-1','owner_inspection_required':mode=='early-known-1',
                            'completion_first_seconds':1.0,'finalization_began_monotonic':clock.mono}
                        if mode!='missing-summary':h.write_private(case/'summary.json',result)
                        output={'case_id':m.CASE_ID,'passed':passed,'normal_close_ready':result['normal_close_ready'],'owner_inspection_required':result['owner_inspection_required'],'summary':str(case/'summary.json')}
                        if mode=='stdout-mismatch':output['normal_close_ready']=False
                        self.out.write(json.dumps(output).encode());self.out.flush()
                        return status
                    def poll(self):return None if mode=='wait-unknown' else status
                    def kill(self):signals.append('kill')
                    def terminate(self):signals.append('terminate')
                real_write=h.write_private
                def write(path,data,**kw):
                    real_write(path,data,**kw)
                    if path.name=='result.json' and mode=='receipt-write-unknown':raise OSError('controlled fsync result unknown')
                    if path.name=='result.json' and mode=='late-receipt':clock.advance(16)
                with mock.patch.object(h,'load_binding',return_value=(binding,b'',value,{})),mock.patch.object(h,'make_owner',return_value=transport_owner),mock.patch.object(h,'write_private',side_effect=write),mock.patch.object(m,'time',clock),mock.patch.object(m.subprocess,'Popen',side_effect=FakeChild):
                    if mode in ['pass','known-fail']:
                        with contextlib.redirect_stdout(io.StringIO()) as out:code=m.supervise(h,args)
                        self.assertEqual(code,status);self.assertTrue(json.loads(out.getvalue())['normal_close_ready'])
                        self.assertEqual(json.loads(out.getvalue())['worker_exit_code'],status)
                    else:
                        with self.assertRaises((m.OwnerError,FileNotFoundError,OSError,subprocess.TimeoutExpired)):m.supervise(h,args)
                        inspection=h.json_value(h.read_bytes(base/'owned-checks/t122-r1-dispatch/private/inspection.json',private=True))
                        self.assertEqual(inspection['actual_worker_exit_code'],None if mode=='wait-unknown' else status)
                        self.assertFalse(inspection['complete_return_protocol_confirmed'])
                        if mode in ['late-receipt','receipt-write-unknown']:
                            with self.assertRaises(m.OwnerError):m.validate_dispatch(h,binding,transport,base/'owned-checks/t122-r1-dispatch',{'passed':passed})
                self.assertEqual(len(calls),1);self.assertEqual(signals,[])

    def test_normal_close_gate(self):
        compiled=production_close_gate()
        for mode in ['never-dispatched','known-fail','missing-job','unknown-owner','zero-with-intent','zero-with-tool-reader']:
            with self.subTest(mode=mode):
                base=self.fresh(mode);started=mode in ['known-fail','missing-job','unknown-owner']
                if started:
                    f=terminal_fixture(base,guest_pass=False,observer_exit=1);binding=f.binding
                    if mode=='missing-job':(f.bp/'ordinary-capture-owned-processes-final.json').unlink()
                    if mode=='unknown-owner':
                        f.owner['owner_inspection_required']=True;(f.case/'summary.json').write_text(json.dumps(f.owner))
                else:
                    binding={'formal_base':str(base),'case_owner':{'path':str(base/'owner.py')},'bridge':{'path':str(base/'bridge.py')},'tools':{'module':{'path':str(base/'frozen/mail-outbound-browser-tools.py')}}}
                    if mode=='zero-with-intent':directory(base,'owned-checks/t122-r1-dispatch/private')
                stdout=('123 00:00:00 python '+binding['tools']['module']['path']) if mode=='zero-with-tool-reader' else ''
                fake_subprocess=types.SimpleNamespace(run=mock.Mock(return_value=types.SimpleNamespace(returncode=0,stdout=stdout)))
                ns={'B':base,'binding':binding,'c':{'vm_id':binding.get('vm_id','anas-mail-lab-123456789abc')},'started':started,
                    'owner_module':m,'h':h,'browser':StoppedTransport(),'read':c.read,'sha':c.sha,'subprocess':fake_subprocess,'os':os}
                exec(compiled,ns)
                with mock.patch.object(h,'module',return_value=fake_tools()):
                    if mode in ['never-dispatched','known-fail']:
                        result=ns['actual_gate']()
                        if started:
                            self.assertFalse(result[0]['passed']);self.assertTrue(result[0]['original_guest_failure_preserved'])
                        else:
                            self.assertEqual(result[0]['execution'],'NOT_EXECUTED');self.assertIsNone(result[0]['passed'])
                    else:
                        with self.assertRaises((AssertionError,m.OwnerError,h.HandoffError,FileNotFoundError)):ns['actual_gate']()
                self.assertLessEqual(fake_subprocess.run.call_count,1)

    def test_fixed_job_parent_context_scope(self):
        for mode in ['normal-context', 'escaped-job']:
            with self.subTest(mode=mode):
                clock=Clock();calls=[];admissions=[]
                obj=types.SimpleNamespace(context={'scope':'/var/lib/anas-mail-go-test-123456789abc'},
                    guard=lambda:'# controlled original guard\n',indeterminate=False,admit=lambda seconds:admissions.append(seconds))
                self.assertFalse(hasattr(obj,'S'))
                def remote(code,folder,label,timeout):
                    calls.append({'label':label,'timeout':timeout,'code':code});clock.advance(.25)
                    if label.endswith('-launch'):return {'launch_requested':True}
                    return {'done':True,'exit':{'exit_code':0},'stdout':'{"controlled_actual":true}'}
                obj.remote=remote
                target='/var/lib/anas-mail-go-test-123456789abc/t122-owner-r1' if mode=='normal-context' else '/var/lib/other/t122-owner-r1'
                base=self.fresh('parent-context');error=None;result=None;end=clock.mono+100
                with mock.patch.object(m,'time',clock):
                    try:result=m.fixed_job(obj,'# controlled operation\n',base,'fixed-parent',target,end)
                    except Exception as caught:error=type(caught).__name__
                h.write_private(base/'actual-controlled-calls.json',{'calls':calls,'error_type':error,'admissions':admissions,'fixed_end':end,'returned_monotonic':clock.mono})
                if mode=='normal-context':
                    self.assertIsNone(error,'validated original parent context must reach the single launch/poll')
                    self.assertEqual(result,{'controlled_actual':True})
                    self.assertEqual([x['timeout'] for x in calls],[30,20])
                    self.assertEqual([x['label'] for x in calls],['fixed-parent-launch','fixed-parent-poll'])
                    self.assertFalse(obj.indeterminate)
                    self.assertEqual(admissions,[130.0])
                else:
                    self.assertEqual(error,'OwnerError')
                    self.assertEqual(calls,[])
                    self.assertFalse(obj.indeterminate)

class EventResult(unittest.TextTestResult):
    def event(self,action,test,**fields):
        path=Path(os.environ['T122_CONTROL_EVENTS'])
        with path.open('a') as stream:
            stream.write(json.dumps({'action':action,'test':test.id(),**fields},sort_keys=True)+'\n');stream.flush()
    def startTest(self,test):super().startTest(test);self.event('run',test)
    def addSuccess(self,test):super().addSuccess(test);self.event('pass',test)
    def addFailure(self,test,err):super().addFailure(test,err);self.event('fail',test,error_type=err[0].__name__)
    def addError(self,test,err):super().addError(test,err);self.event('error',test,error_type=err[0].__name__)
    def addSubTest(self,test,subtest,err):
        super().addSubTest(test,subtest,err)
        self.event('sub-pass' if err is None else ('sub-fail' if issubclass(err[0],AssertionError) else 'sub-error'),subtest)

if __name__=='__main__':
    os.umask(0o077)
    program=unittest.main(testRunner=unittest.TextTestRunner(verbosity=2,resultclass=EventResult), exit=False)
    selected=[]
    for name,value in sorted(sys.modules.items()):
        filename=getattr(value,'__file__',None)
        if not filename:continue
        path=Path(filename).resolve()
        if path.is_file():
            data=path.read_bytes();selected.append({'module':name,'path':str(path),'sha256':hashlib.sha256(data).hexdigest(),'bytes':len(data)})
    (ARTIFACTS.parent/'actual-selected-modules.json').write_text(json.dumps(selected,indent=2)+'\n')
    raise SystemExit(0 if program.result.wasSuccessful() else 1)
