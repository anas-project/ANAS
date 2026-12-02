#!/usr/bin/env python3
# TEST_CASES: MAILMOD-T-122
"""New T122 controlled boundaries only: no HTTP/SSH/Docker/PG/browser or old case.

Synthetic clocks, response/child objects, and temporary private files exercise
actual candidate methods. They do not constitute a service or native acceptance.
"""
import contextlib
import copy
import datetime as dt
import hashlib
import importlib.util
import json
import os
from pathlib import Path
import signal
import subprocess
import sys
import tempfile
import types
import unittest
from unittest.mock import patch

ROOT = Path(__file__).resolve().parent
spec = importlib.util.spec_from_file_location('t122_main_under_test', ROOT / 'server-mail-verification-checks-e2e.py')
m = importlib.util.module_from_spec(spec)
sys.modules[spec.name] = m
spec.loader.exec_module(m)
a = m.a


class Clock:
    def __init__(self): self.value = 0.0
    def __call__(self): return self.value
    def advance(self, seconds): self.value += seconds


class Journal:
    def __init__(self, root, clock):
        self.root, self.clock = root, clock
        root.mkdir()
        self.items, self.hook = [], None
    def write(self, kind, value):
        if self.hook: self.hook(kind, value)
        p = self.root / ('%03d-%s.json' % (len(self.items), kind))
        a.durable(p, value)
        self.items.append((kind, copy.deepcopy(value)))
        return p


class Response:
    def __init__(self, clock, seconds=0, raw=b'{}', status=200, etag='"v1"'):
        self.clock, self.seconds, self.raw, self.status = clock, seconds, raw, status
        self.headers = {'ETag': etag}
    def __enter__(self): return self
    def __exit__(self, *_): pass
    def read(self, limit):
        self.clock.advance(self.seconds)
        return self.raw[:limit]


class Client:
    def __init__(self, response): self.response, self.calls = response, []
    def open(self, request, timeout):
        self.calls.append((request.method, request.full_url, timeout))
        return self.response


class Child:
    def __init__(self, *, rc=0, error=None, out=b'{"ok":true}'):
        self.pid, self.returncode, self.error, self.out = 731, None, error, out
        self.rc, self.communications, self.waits = rc, [], []
    def communicate(self, timeout):
        self.communications.append(timeout)
        if self.error: raise self.error
        self.returncode = self.rc
        return self.out, b''
    def poll(self): return self.returncode
    def wait(self, timeout):
        self.waits.append(timeout)
        if self.error: raise self.error
        self.returncode = -signal.SIGTERM
        return self.returncode


class T122AdapterContracts(unittest.TestCase):
    def setUp(self):
        self.temp = tempfile.TemporaryDirectory(prefix='t122-controlled-')
        self.root = Path(self.temp.name).resolve()
        self.clock = Clock()
        self.journal = Journal(self.root / 'journal', self.clock)
        self.budget = a.Budget(10000, self.journal, clock=self.clock, wall=self.clock)
        self.budget.active = {'name': 'controlled', 'deadline': 2000, 'following': 1945}
        self.alarms = []
        @contextlib.contextmanager
        def alarm(seconds):
            self.alarms.append(seconds)
            yield
        self.fixture = types.SimpleNamespace(workspace=self.root / 'workspace', env={},
                                             config={'entry_ip': '10.253.0.2'})
        self.adapter = a.FullAdapter(fixture=self.fixture, core=self.root / 'anas',
            anasd=self.root / 'anasd', modules=self.root / 'modules', module_guard=lambda: None,
            root=self.root / 'private', journal=self.journal, budget=self.budget,
            env={}, alarm=alarm, clock=self.clock,
            popen=lambda *args, **kwargs: self.fail('uncontrolled process dispatch'))
        self.birth = {'pid': 731, 'starttime': '200', 'exe': str(self.adapter.anasd), 'cmdline_sha256': 'a' * 64}
        # Same inert fields support the exact historical HTTP-method negative
        # overlay. They do not run the T099 constructor or old scenario.
        self.adapter.verify_modules = self.adapter.module_guard
        self.adapter.counter = 0
        self.adapter.secret = self.adapter.root
        self.adapter.smtp_password = 'controlled-synthetic-unused'
        self.adapter.indeterminate = False
        self.adapter.summary = {}
        a.put = a.durable
    def tearDown(self): self.temp.cleanup()
    def client(self, response):
        client = Client(response)
        self.adapter.client = self.adapter.http_client = client
        return client
    def managed(self, config):
        return {'managed': True, 'config': config, 'fields': [
            {'path': 'mail.outbound_passwords', 'editable': True, 'sensitive': True,
             'store_input': True, 'sensitive_state': 'unset'}]}

    def test_runtime_entry_ip_comes_from_fixture_for_core_commands(self):
        for inherited in ({'PATH': '/controlled/bin'},
                          {'PATH': '/controlled/bin', 'ANAS_RUNTIME_ENTRY_IP': '10.253.0.99'}):
            with self.subTest(inherited_entry='ANAS_RUNTIME_ENTRY_IP' in inherited), \
                    tempfile.TemporaryDirectory(dir=self.root) as scratch:
                original = dict(inherited)
                child = Child()
                launched = []
                adapter = a.FullAdapter(fixture=self.fixture, core=self.root / 'anas',
                    anasd=self.root / 'anasd', modules=self.root / 'modules', module_guard=lambda: None,
                    root=Path(scratch) / 'private', journal=self.journal, budget=self.budget,
                    env=inherited, alarm=contextlib.nullcontext, clock=self.clock,
                    popen=lambda *args, **kwargs: launched.append((args, kwargs)) or child)
                with patch.object(a, 'process_identity', return_value=self.birth):
                    self.assertEqual(adapter.core('entry-env', 'apply', '--module-root', adapter.modules,
                                                  mutation=True), {'ok': True})
                self.assertEqual(len(launched), 1)
                self.assertEqual(launched[0][1]['env'],
                                 {'PATH': '/controlled/bin', 'ANAS_RUNTIME_ENTRY_IP': '10.253.0.2'})
                self.assertIs(launched[0][1]['env'], adapter.env)
                self.assertEqual(inherited, original)

    def test_absolute_exchange_includes_actual_body(self):
        # The original socket20 can return from a sequence of reads after H120.
        # Exact old HostRun.http overlaid into this class must actually FAIL this
        # assertion by returning, not fail import or signature/fixture setup.
        client = self.client(Response(self.clock, seconds=121, raw=b'{"config":{}}'))
        with self.assertRaises(a.GateError):
            self.adapter.http('PUT', a.CONFIG_PATH, {'config': {}}, '"v0"')
        self.assertEqual(len(client.calls), 1)
        self.assertEqual(client.calls[0][2], 20)
        self.assertEqual(self.alarms, [120])
        self.assertTrue(self.adapter.unknown)
        with self.assertRaises(a.GateError):
            self.adapter.http('PUT', a.CONFIG_PATH, {'config': {}}, '"v0"')
        self.assertEqual(len(client.calls), 1)

    def test_management_dispatch_and_result_boundaries(self):
        cases = ['valid', 'intent-too-late', 'write-body-invalid', 'write-result-fsync', 'readonly-timeout']
        for case in cases:
            with self.subTest(case=case), tempfile.TemporaryDirectory(dir=self.root) as scratch:
                clock = Clock(); journal = Journal(Path(scratch) / 'j', clock)
                budget = a.Budget(10000, journal, clock=clock, wall=clock)
                budget.active = {'name': 'controlled', 'deadline': 500, 'following': 1945}
                adapter = a.FullAdapter(fixture=self.fixture, core=self.root/'anas', anasd=self.root/'anasd',
                    modules=self.root/'modules', module_guard=lambda: None, root=Path(scratch)/'p',
                    journal=journal, budget=budget, env={}, alarm=contextlib.nullcontext, clock=clock)
                raw = b'not-json' if case == 'write-body-invalid' else b'{"config":{}}'
                client = Client(Response(clock, raw=raw)); adapter.client = client
                if case == 'intent-too-late':
                    journal.hook = lambda kind, _: clock.advance(101) if kind == 'http-intent' else None
                if case == 'write-result-fsync':
                    def fail_result(kind, _):
                        if kind == 'http-result': raise OSError('controlled-fsync-failure')
                    journal.hook = fail_result
                if case == 'readonly-timeout':
                    def fail_read(*args): raise TimeoutError('controlled-read')
                    adapter.exchange_io = fail_read
                method = 'GET' if case == 'readonly-timeout' else 'PUT'
                call = lambda: adapter.http(method, a.CONFIG_PATH, None if method == 'GET' else {'config': {}}, None if method == 'GET' else '"v0"')
                if case == 'valid':
                    self.assertEqual(call(), ({'config': {}}, '"v1"'))
                    self.assertFalse(adapter.unknown)
                else:
                    with self.assertRaises((a.GateError, ValueError, OSError)): call()
                    self.assertEqual(adapter.unknown, case in ('write-body-invalid', 'write-result-fsync'))
                self.assertEqual(len(client.calls), 0 if case in ('intent-too-late', 'readonly-timeout') else 1)

    def test_config_cas_readback_before_restore(self):
        for case in ['confirmed', 'changed-preimage', 'readback-lost', 'wrong-returned-etag']:
            with self.subTest(case=case):
                adapter = self.adapter
                adapter.unknown = adapter.config_pending = adapter.changed = False
                adapter.original = {'modules': {'mail': {'config': {}}}}
                adapter.last_config = copy.deepcopy(adapter.original); adapter.last_etag = '"v1"'
                wanted = copy.deepcopy(adapter.original); wanted['modules']['mail']['config']['service_api_workspace'] = 'main'
                calls = []
                def io(method, pathname, value, etag, form):
                    calls.append((method, pathname, copy.deepcopy(value), etag))
                    if len(calls) == 1:
                        cfg = {'different': True} if case == 'changed-preimage' else adapter.original
                        return 200, '"v1"', None, json.dumps(self.managed(cfg)).encode()
                    if len(calls) == 2:
                        self.assertEqual(value, {'config': wanted, 'sensitive': {'mail.outbound_passwords': {'operation': 'unset'}}})
                        return 200, '"v2"', None, json.dumps({'config': wanted}).encode()
                    if case == 'readback-lost': raise TimeoutError('controlled-readback-loss')
                    return 200, '"other"' if case == 'wrong-returned-etag' else '"v2"', None, json.dumps(self.managed(wanted)).encode()
                adapter.exchange_io = io
                if case == 'confirmed':
                    adapter.save_config(wanted)
                    self.assertEqual(adapter.last_config, wanted); self.assertEqual(adapter.last_etag, '"v2"')
                    self.assertFalse(adapter.config_pending); self.assertFalse(adapter.unknown)
                else:
                    with self.assertRaises((a.GateError, TimeoutError)): adapter.save_config(wanted)
                    self.assertEqual(adapter.last_config, adapter.original)
                    self.assertEqual(adapter.last_etag, '"v1"')
                    self.assertEqual(adapter.unknown, case != 'changed-preimage')
                self.assertEqual([x[0] for x in calls], ['GET'] if case == 'changed-preimage' else ['GET','PUT','GET'])
                if adapter.unknown:
                    before = len(calls)
                    with self.assertRaises(a.GateError): adapter.restore()
                    self.assertEqual(len(calls), before)

    def test_lifecycle_terminal_and_record_are_both_required(self):
        for case in ['normal', 'timeout', 'invalid-json', 'invalid-object', 'record-fsync']:
            with self.subTest(case=case), tempfile.TemporaryDirectory(dir=self.root) as scratch:
                adapter = copy.copy(self.adapter); adapter.root = Path(scratch)
                adapter.unknown = False; adapter.unknown_reasons = []; adapter.orphan_commands = []
                child = Child(error=subprocess.TimeoutExpired('controlled', 180) if case == 'timeout' else None,
                    out={'invalid-json': b'{', 'invalid-object': b'[]'}.get(case, b'{"ok":true}'))
                launched = []
                adapter.popen = lambda *args, **kw: launched.append((args, kw)) or child
                if case == 'record-fsync':
                    def fail(kind, _):
                        if kind == 'command-result': raise OSError('controlled-durable-result')
                    self.journal.hook = fail
                else: self.journal.hook = None
                with patch.object(a, 'process_identity', return_value=self.birth), patch.object(a.os, 'killpg', side_effect=AssertionError('must not signal')):
                    if case == 'normal': self.assertEqual(adapter.core('controlled-'+case, 'apply', '--module-root', adapter.modules, timeout=180, mutation=True), {'ok': True})
                    else:
                        with self.assertRaises((a.GateError, ValueError, OSError, subprocess.TimeoutExpired)):
                            adapter.core('controlled-'+case, 'apply', '--module-root', adapter.modules, timeout=180, mutation=True)
                        self.assertTrue(adapter.unknown)
                        with self.assertRaises(a.GateError): adapter.apply('no-replay')
                self.assertEqual(len(launched), 1); self.assertEqual(child.communications, [180])
                self.assertEqual(child.waits, [])
        self.journal.hook = None

    def test_full_provisional_identity_uses_original35(self):
        empty = dict(self.birth, cmdline_sha256=hashlib.sha256(b'').hexdigest())
        for case in ['locks-before35', 'birth-changed', 'wrong-argv', 'late35']:
            with self.subTest(case=case):
                self.clock.value = 0; self.adapter.daemon = Child(); self.adapter.daemon_identity = None
                next_row = dict(self.birth)
                if case == 'birth-changed': next_row['starttime'] = '201'
                if case == 'wrong-argv': next_row['cmdline_sha256'] = 'b' * 64
                def advance(_): self.clock.advance(35 if case == 'late35' else 34)
                with patch.object(a, 'process_identity', return_value=next_row), patch.object(a.time, 'sleep', side_effect=advance):
                    if case == 'locks-before35':
                        self.adapter._locked_identity(empty, self.birth['cmdline_sha256'], 35)
                        self.assertEqual(self.adapter.daemon_identity, self.birth)
                        self.assertEqual(self.clock.value, 34)
                    else:
                        with self.assertRaises(a.GateError): self.adapter._locked_identity(empty, self.birth['cmdline_sha256'], 35)
                        self.assertIsNone(self.adapter.daemon_identity)

    def test_normal_stop_one_signal_and_full_grace_after_intent(self):
        for case in ['normal', 'intent-consumes-grace', 'identity-changed', 'already-unknown']:
            with self.subTest(case=case):
                self.clock.value = 0; self.budget.active['deadline'] = 20
                self.adapter.daemon = Child(); self.adapter.daemon_identity = self.birth
                self.adapter.unknown = case == 'already-unknown'; self.adapter.daemon_stopped = False
                signals = []
                self.journal.hook = lambda kind, _: self.clock.advance(6) if case == 'intent-consumes-grace' and kind == 'full-stop-intent' else None
                observed = dict(self.birth, starttime='201') if case == 'identity-changed' else self.birth
                with patch.object(a, 'process_identity', return_value=observed), patch.object(a.os, 'getpgid', return_value=731), patch.object(a.os, 'killpg', side_effect=lambda *x: signals.append(x)):
                    if case == 'normal': self.adapter.stop_full()
                    else:
                        with self.assertRaises(a.GateError): self.adapter.stop_full()
                self.assertEqual(signals, [(731, signal.SIGTERM)] if case == 'normal' else [])
                self.assertEqual(self.adapter.daemon.waits, [15] if case == 'normal' else [])
                self.assertEqual(self.adapter.daemon_stopped, case == 'normal')
        self.journal.hook = None

    def test_restore_new_login_unknown_never_reuses_old_authority_or_CAS(self):
        # Actual restore() -> normal csrf/login -> actual original Config CAS.
        # Only native/CLI observations are inert controlled objects; no network.
        self.assertEqual(sum(seconds for _, seconds in m.PHASES) + m.STAGE_SECONDS + m.NORMAL_CLOSE_SECONDS + m.PRIVATE_EXPORT_SECONDS + sum(m.BOOKKEEPING_SECONDS.values()) + m.OWNER_FINAL_POLL_SECONDS,12590)
        for case in ['normal', 'unknown-already', 'login-body-lost', 'wrong-Full-state', 'login-fsync', 'config-changed-after-login']:
            with self.subTest(case=case):
                adapter=self.adapter;adapter.unknown=case=='unknown-already';adapter.config_pending=False
                adapter.original={'modules':{'mail':{'config':{}}}};attached={'modules':{'mail':{'config':{'service_api_workspace':'main'}}}}
                adapter.last_config=copy.deepcopy(attached);adapter.last_etag='"owned"'
                adapter.changed=True;adapter.config_restored=False;adapter.csrf='controlled-old-session'
                calls=[];events=[];config_reads=0;self.journal.hook=None
                adapter.queue_empty=lambda label:events.append(label)
                adapter.apply=lambda label:events.append(label)
                adapter.healthy=lambda:events.append('healthy')
                def io(method,pathname,value,etag,form):
                    nonlocal config_reads
                    calls.append((method,pathname,copy.deepcopy(value),etag))
                    if pathname=='/api/v1/auth/csrf':return 200,None,None,b'{"csrf_token":"controlled-preauth"}'
                    if pathname=='/api/v1/auth/login':
                        self.assertEqual(value,{'password':adapter.owner_password});self.assertEqual(adapter.csrf,'controlled-preauth')
                        # Login state is unrelated to managed Config CAS identity.
                        self.assertEqual(adapter.last_etag,'"owned"');self.assertEqual(adapter.last_config,attached)
                        if case=='login-body-lost':raise TimeoutError('controlled-login-ack-loss')
                        return 200,None,None,json.dumps({'state':'enrollment' if case=='wrong-Full-state' else 'full','csrf_token':'controlled-new'}).encode()
                    self.assertEqual(pathname,a.CONFIG_PATH);self.assertEqual(adapter.csrf,'controlled-new')
                    if method=='PUT':
                        self.assertEqual(etag,'"owned"');self.assertEqual(value,{'config':adapter.original,'sensitive':{'mail.outbound_passwords':{'operation':'unset'}}})
                        return 200,'"v2"',None,json.dumps({'config':adapter.original}).encode()
                    self.assertEqual(method,'GET');config_reads+=1
                    if case=='config-changed-after-login':return 200,'"different"',None,json.dumps(self.managed({'changed':True})).encode()
                    return 200,'"owned"' if config_reads==1 else '"v2"',None,json.dumps(self.managed(attached if config_reads==1 else adapter.original)).encode()
                adapter.exchange_io=io
                if case=='login-fsync':
                    def fail(kind,_):
                        if kind=='restore-fresh-normal-login':raise OSError('controlled-login-record')
                    self.journal.hook=fail
                if case=='normal':
                    adapter.restore();self.assertEqual(adapter.csrf,'controlled-new');self.assertFalse(adapter.unknown)
                    self.assertEqual(adapter.last_config,adapter.original);self.assertEqual(adapter.last_etag,'"v2"');self.assertTrue(adapter.config_restored)
                    self.assertEqual(events,['before-restore-queue','restore-original-CUI-config','healthy','after-restore-queue'])
                else:
                    with self.assertRaises((a.GateError,TimeoutError,OSError)):adapter.restore()
                    self.assertEqual(adapter.last_config,attached);self.assertEqual(adapter.last_etag,'"owned"');self.assertFalse(adapter.config_restored)
                    self.assertEqual(adapter.unknown,case!='config-changed-after-login')
                    if adapter.unknown:
                        count=len(calls)
                        with self.assertRaises(a.GateError):adapter.restore()
                        self.assertEqual(len(calls),count)
                expected=[] if case=='unknown-already' else [('GET','/api/v1/auth/csrf'),('POST','/api/v1/auth/login')]
                if case=='normal':expected += [('GET',a.CONFIG_PATH),('PUT',a.CONFIG_PATH),('GET',a.CONFIG_PATH),('GET',a.CONFIG_PATH)]
                elif case=='config-changed-after-login':expected += [('GET',a.CONFIG_PATH)]
                self.assertEqual([x[:2] for x in calls],expected)
                if case!='normal':self.assertFalse(any(x[0]=='PUT' for x in calls));self.assertNotIn('restore-original-CUI-config',events)
        self.journal.hook=None

    def test_phase_result_fsync_is_real_elapsed_not_free_tail(self):
        self.budget.active = None
        self.journal.hook = lambda kind, _: self.clock.advance(6) if kind == 'phase-result' else None
        with self.assertRaisesRegex(a.GateError, 'phase-record-completed-late'):
            with self.budget.phase('controlled', 5, 0): pass
        record = self.budget.records[-1]
        self.assertTrue(record['work_terminal_within_window'])
        self.assertTrue(record['phase_record_sealed'])
        self.assertFalse(record['terminal_within_window'])
        self.assertEqual(record['elapsed_seconds'], 6)
        self.journal.hook = None

    def test_disabled_candidate_before_any_external_action(self):
        with patch.object(a.subprocess, 'Popen', side_effect=AssertionError('external')), patch.object(a, 'read_private', side_effect=AssertionError('input read')):
            with self.assertRaisesRegex(a.GateError, 'UNFROZEN'): m.main([])
            with self.assertRaisesRegex(a.GateError, 'UNFROZEN'): m.gate_final_input('/not-read')
        self.assertEqual(sum(seconds for _, seconds in m.PHASES) + m.STAGE_SECONDS + m.NORMAL_CLOSE_SECONDS + m.PRIVATE_EXPORT_SECONDS + sum(m.BOOKKEEPING_SECONDS.values()) + m.OWNER_FINAL_POLL_SECONDS, 12590)
        self.assertEqual(m.POST_RELEASE_SECONDS, 450)


def synthetic_evidence():
    base = dt.datetime(2026, 11, 16, tzinfo=dt.timezone.utc)
    def stamp(n): return (base + dt.timedelta(seconds=n)).isoformat().replace('+00:00','Z')
    op='verify-'+'1'*32; mailbox='11111111-1111-1111-1111-111111111111'
    original={'revision':1,'draft':{'synthetic_original':True}}
    saved={'revision':2,'draft':{'synthetic_saved':True}}; final={'revision':3,'draft':original['draft']}
    start_body={'operation_id':op,'revision':2,'source_id':'','mailbox_id':mailbox,'address':'fixture@example.invalid'}
    checks=lambda n:[{'name':name,'layer':layer,'state':'unknown','reason':'checks-unavailable',
        'started_at':stamp(n),'checked_at':stamp(n+1)} for name,layer in m.CHECK_LAYERS.items()]
    first={'attempt':1,'version':4,'state':'recorded','reason':'checks-recorded','historical':True,'started_at':stamp(21),'finished_at':stamp(22),'checks':checks(21)}
    second={'attempt':2,'version':8,'state':'recorded','reason':'checks-recorded','historical':True,'started_at':stamp(81),'finished_at':stamp(82),'checks':checks(81)}
    spec=[('start','POST','/api/setup/verification',40,3,None),('checks-one-pre','GET','/api/setup/verification',30,3,None),
      ('checks-one','POST','/api/setup/verification/checks',145,5,first),('import','GET','/api/setup/verification',30,5,first),
      ('recheck-pre','GET','/api/setup/verification',30,5,first),('recheck','POST','/api/setup/verification/recheck',40,7,first),
      ('stale-checks','GET','/api/setup/verification',30,7,first),('checks-two-pre','GET','/api/setup/verification',30,7,first),
      ('checks-two','POST','/api/setup/verification/checks',145,9,second),('cancel-pre','GET','/api/setup/verification',30,9,second),
      ('cancel','POST','/api/setup/verification/cancel',30,10,second)]
    rows=[]
    for i,(step,method,path,window,version,attempt) in enumerate(spec):
        state='cancelled' if step=='cancel' else 'waiting-producers'
        v={'operation_id':op,'revision':2,'version':version,'state':state,'persisted_state':state,'reason':'cancelled' if step=='cancel' else 'binding-recorded',
          'enabled':False,'can_enable':False,'requires_revalidation':step!='cancel','created_at':stamp(0),'updated_at':stamp(i*10+2),'expires_at':stamp(900),'checked_at':stamp(i*10+2),
          'observed_binding':{'synthetic_public_only':True},'binding_observed_at':stamp(1),'observed_checks':copy.deepcopy(attempt),'effects':[],
          'steps':[{'name':'controlled-'+str(k),'layer':'configuration','state':'unknown','reason':'producer-unavailable','version':version,'checked_at':stamp(i*10+2)} for k in range(15)]}
        req=None if method=='GET' else start_body if step=='start' else {'operation_id':op,'version':version-(1 if step=='cancel' else 2)}
        response={'schema':'anas.mail-verification-checks/v1' if path.endswith('/checks') else 'anas.mail-verification-run/v1','verification':v}
        if path.endswith('/checks'):response['checks']=copy.deepcopy(attempt['checks'])
        rows.append({'step':step,'method':method,'path':path,'status':200,'request':copy.deepcopy(req),'response':response,'started_at':stamp(i*10+1),'finished_at':stamp(i*10+2),'budget_seconds':window})
    views={x['step']:x['response']['verification'] for x in rows}
    dom={}
    for name in ['checks-one','import','recheck','stale-checks','checks-two','cancel','reload']:
        v=views['cancel' if name=='reload' else name]
        dom[name]={'operation_id':op,'version':v['version'],'observed_checks':copy.deepcopy(v['observed_checks']),'row_count':10,'enabled':False,'confirmation_checked':False,'enabled_actions':[] if name=='reload' else ['checks','recheck','cancel']}
    return {'schema':'anas.mail-T122-actual-browser-evidence/v1','operation_id':op,'outcome':'PASS','unknown_write':False,'active':rows,
      'active_admissions':[{'step':row[0],'checked_at':stamp([0,20,30,35,50,60,80,100][i]),'original_expires_at':None if i==0 else stamp(900),
        'full_suffix_seconds':sum(x[4] for x in m.ACTIVE_STEPS[i:]),'unused_bookkeeping_seconds':35,'case_window_remaining_seconds':1200,'known_before_dispatch':True} for i,row in enumerate(m.ACTIVE_STEPS)],
      'dom':dom,'draft':{'state':'restored','writes_dispatched':2,'original':original,'saved':saved,'save_request':{'revision':1,'draft':saved['draft']},'save_reply':saved,
        'restore_request':{'revision':2,'draft':original['draft']},'restore_reply':final,'final':final},
      'denials':[{'role':role,'surface':surface,'status':403 if role=='ordinary' else 401} for role in ['ordinary','anonymous'] for surface in ['page','history']],
      'mailboxes':{'administrator':{'can_configure':True,'username':'admin'},'ordinary':{'can_configure':False,'username':'ordinary'}},'ingress':{'sources':[]},
      'terminal_history':copy.deepcopy(rows[-1]['response']),'back_navigation':{'path':'/setup','language':'en','fragment':'#step-verify','visible_step':'verify'},'failure_stage':None}


class T122EvidenceContracts(unittest.TestCase):
    def test_five_posts_actual_versions_and_history_are_required(self):
        good=synthetic_evidence();self.assertTrue(m.validate_browser_case(good)['passed'])
        changes={
          'sixth-post':lambda x:x['active'].append(copy.deepcopy(x['active'][-1])),
          'stale-post':lambda x:x['active'][8]['request'].update(version=5),
          'attempt-history-replaced':lambda x:x['active'][5]['response']['verification']['observed_checks'].update(attempt=2),
          'expired-suffix':lambda x:x['active_admissions'][1].update(checked_at='2026-11-16T00:02:00Z'),
          'invented-Start-expiry':lambda x:x['active_admissions'][0].update(original_expires_at='2026-11-16T00:15:00Z'),
          'private-target-swap':lambda x:x['active'][0]['request'].update(operation_id='verify-'+'2'*32),
          'DOM-confirmation-revived':lambda x:x['dom']['reload'].update(confirmation_checked=True),
          'missing-row':lambda x:x['dom']['checks-two'].update(row_count=9),
          'wrong-denied-person':lambda x:x['denials'][0].update(status=401),
          'missing-draft-ACK':lambda x:x['draft'].update(restore_reply=None),
          'public-enabled':lambda x:x['active'][2]['response']['verification'].update(can_enable=True),
        }
        for name,change in changes.items():
            with self.subTest(case=name):
                bad=copy.deepcopy(good);change(bad)
                with self.assertRaises((a.GateError, KeyError)):m.validate_browser_case(bad)

    def test_known_fail_needs_confirmed_draft_and_no_unknown(self):
        base=synthetic_evidence();base.update(outcome='FAIL',failure_stage='checks-two')
        self.assertFalse(m.validate_browser_case(base)['passed'])
        for case in ['unknown-write','draft-unknown','invented-unchanged','bad-restore-revision']:
            with self.subTest(case=case):
                x=copy.deepcopy(base)
                if case=='unknown-write':x['unknown_write']=True
                elif case=='draft-unknown':x['draft']['state']='unknown'
                elif case=='invented-unchanged':x['draft']['state']='unchanged'
                else:x['draft']['final']['revision']=2
                with self.assertRaises(a.GateError):m.validate_browser_case(x)

    def test_readonly_sql_scope_rejects_injection_and_private_receipt(self):
        for operation in [None,'verify-'+'1'*32]:
            query=m.snapshot_query(operation)
            self.assertIn('REPEATABLE READ READ ONLY',query);self.assertIn("statement_timeout='8s'",query)
            self.assertNotIn('binding_receipt,',query);self.assertIn('binding_receipt IS NOT NULL AS receipt_present',query)
            self.assertNotIn('UPDATE ',query);self.assertNotIn('INSERT ',query);self.assertNotIn('DELETE ',query)
        self.assertIn('WHERE false',m.snapshot_query(None))
        for value in ["'; SELECT 1; --",'verify-'+'A'*32,'verify-'+'1'*31,42]:
            with self.subTest(value=str(value)):
                with self.assertRaises(a.GateError):m.snapshot_query(value)

    def test_readonly_PG_matches_same_attempt_epoch_and_original_target(self):
        evidence=synthetic_evidence();browser=m.validate_browser_case(evidence)
        op=evidence['operation_id'];view=browser['last_view'];request=browser['request']
        before={'run':[],'checks':[],'steps':[],'effects':[],'target':[],
          'pg_started':'controlled-pg-start','epoch':'controlled-pg-start','migrations':[{'version':39,'checksum':'1'*64}],'operations':[]}
        run={'id':'run-row','operation_id':op,'owner_anchor':'owner','version':view['version'],'state':'cancelled','reason':view['reason'],
          'draft_revision':request['revision'],'receipt_present':False,'lease_present':False,
          'request':dict(request,effects=[]),'target':{'source_id':'','mailbox_id':request['mailbox_id'],'address':request['address'],'authorization_epoch':4,'projection_revision':6}}
        target={'run_id':'run-row','mailbox_id':request['mailbox_id'],'owner_anchor':'owner','session_owner':'owner',
          'authorization_epoch':4,'projection_epoch':4,'projection_revision':6,'session_revoked':None}
        checks=[{'attempt':x['attempt'],'version':x['version'],'state':'recorded','reason':x['reason'],'results':copy.deepcopy(x['checks']),
          'started_at':x['started_at'],'finished_at':x['finished_at'],'host_before_at':x['started_at'],'host_after_at':x['finished_at']} for x in browser['attempts']]
        after=dict(before,run=[run],target=[target],checks=checks,steps=copy.deepcopy(view['steps']),effects=[],operations=[op])
        m.compare_sql(before,after,browser,op)
        changes={'projection-epoch-stale':lambda x:x['target'][0].update(projection_epoch=3),
          'different-session-owner':lambda x:x['target'][0].update(session_owner='other'),
          'receipt-not-invalidated':lambda x:x['run'][0].update(receipt_present=True),
          'one-extra-operation':lambda x:x['operations'].append('verify-'+'3'*32),
          'lost-committed-check':lambda x:x['checks'][1]['results'].pop(),
          'false-check-time':lambda x:x['steps'][0].update(checked_at='2026-11-16T00:00:00Z')}
        for name,change in changes.items():
            with self.subTest(case=name):
                bad=copy.deepcopy(after);change(bad)
                with self.assertRaises(a.GateError):m.compare_sql(before,bad,browser,op)

    def test_original_transport_terminal_and_cleanup_are_not_a_pass_bool(self):
        with tempfile.TemporaryDirectory(prefix='t122-transport-') as tmp:
            root=Path(tmp).resolve();counter=0
            def ref(value):
                nonlocal counter;counter+=1;p=root/(str(counter)+'.json');a.durable(p,value);return m.file_reference(p)
            identity='Darwin kernel PID/UID/microsecond birth'
            initial={'root_pid':99,'identity_kind':identity,'identities':[{'pid':99}],'initial_observation_error':None}
            final={'identity_kind':identity,'identities':[{'pid':99}],'unresolved_user_changes':[]}
            result={'exit_code':1,'timed_out':False,'owned_descendants_stopped':True,'identity_kind':identity,
              'argument_transition_processes':[],'reused_or_changed_birth_pids_ignored':[],'observation_error':None,'cleanup_error':None,'elapsed_seconds':100}
            def bundle(v):return {'label':'actual-checks','source_sha256':'1'*64,'process_result':ref(v),'owned_initial':ref(initial),'owned_final':ref(final),'stdout':ref({}),'stderr':ref({})}
            self.assertEqual(m.validate_transport(root,bundle(result),1775,success=False)['exit_code'],1)
            with self.assertRaises(a.GateError):m.validate_transport(root,bundle(result),1775,success=True)
            for field,value in [('timed_out',True),('owned_descendants_stopped',False),('cleanup_error','controlled'),('elapsed_seconds',1806),('exit_code',None)]:
                with self.subTest(field=field):
                    bad=dict(result);bad[field]=value
                    with self.assertRaises(a.GateError):m.validate_transport(root,bundle(bad),1775,success=False)


if __name__ == '__main__':
    unittest.main()
