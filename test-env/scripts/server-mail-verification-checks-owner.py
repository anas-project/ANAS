#!/usr/bin/env python3
# TEST_CASES: MAILMOD-T-122
"""One isolated T122 guest and fixed Mac bridge; explicit normal close follows.

Default disabled. Only the sole runtime owner may bind a fresh normal39 scope.
No failed request, browser job or unknown guest operation is repeated.
"""
import argparse
import ast
import base64
import contextlib
import datetime as dt
import hashlib
import importlib.util
import json
import os
from pathlib import Path, PurePosixPath
import shutil
import stat
import subprocess
import sys
import tarfile
import time

FINAL_INPUTS_FROZEN = False
CASE_ID = 'MAILMOD-T-122'
CASE_SECONDS_PROPOSAL = 12590
STAGE_SECONDS = 180
STAGE_BOOKKEEPING = 5
GUEST_WORK_SECONDS = 10120
OWNER_FINAL_POLL_SECONDS = 20
COMPLETION_SECONDS = 15
PRIVATE_EXPORT_SECONDS = 300
EXPORT_BOOKKEEPING = 5
CLOSE_SECONDS = 1945
POST_SECONDS = 450

class OwnerError(RuntimeError):
    pass


def require(value, reason):
    if not value:
        raise OwnerError(reason)


def fixed_job(self,code,folder,label,job,absolute_end):
        """A timed-out observation leaves exact recorded processes for the owner."""
        timeout=absolute_end-time.monotonic();require(timeout>30,"fixed job window elapsed");self.admit(timeout+30);job=Path(job)
        require(job.is_relative_to(Path(self.context['scope'])) and '..' not in job.parts,'job escaped current scope')
        wrapper='''from pathlib import Path
import ctypes,os,sys,json,subprocess,hashlib,time
os.umask(0o077)
root=Path(sys.argv[1])
libc=ctypes.CDLL(None,use_errno=True)
rename=libc.renameat2
rename.argtypes=[ctypes.c_int,ctypes.c_char_p,ctypes.c_int,ctypes.c_char_p,ctypes.c_uint]
rename.restype=ctypes.c_int
def identity(pid):
 p=Path('/proc')/str(pid)
 return {'pid':pid,'starttime':(p/'stat').read_text().rsplit(')',1)[1].split()[19],'exe':os.readlink(p/'exe'),'argv_sha256':hashlib.sha256((p/'cmdline').read_bytes()).hexdigest()}
def put(name,value):
 target=root/name;temporary=root/(name+'.publishing')
 assert not target.exists() and not temporary.exists()
 with temporary.open('x') as f:
  os.fchmod(f.fileno(),0o600);json.dump(value,f);f.flush();os.fsync(f.fileno())
 if rename(-100,os.fsencode(temporary),-100,os.fsencode(target),1)!=0:
  raise OSError(ctypes.get_errno(),'exclusive atomic job result publication failed')
 descriptor=os.open(root,os.O_RDONLY|os.O_DIRECTORY|os.O_NOFOLLOW)
 try:os.fsync(descriptor)
 finally:os.close(descriptor)
put('driver-identity.json',identity(os.getpid()))
with (root/'stdout').open('xb') as out,(root/'stderr').open('xb') as err:
 child=subprocess.Popen(['/usr/bin/python3',str(root/'operation.py')],stdin=subprocess.DEVNULL,stdout=out,stderr=err,start_new_session=True)
 put('operation-identity.json',identity(child.pid));status=child.wait()
put('exit.json',{'exit_code':status,'finished_at':time.time()})
'''
        launch='import ctypes,subprocess\nassert hasattr(ctypes.CDLL(None),"renameat2"),"exclusive atomic publication unavailable"\nroot=Path('+repr(str(job))+');assert root.resolve()==root and not any(p.is_symlink() for p in [root,*root.parents]) and not root.exists()\nroot.mkdir(mode=0o700,parents=True)\n'
        launch+='(root/"operation.py").write_text('+repr(self.guard()+code)+');(root/"driver.py").write_text('+repr(wrapper)+')\n'
        launch+='with (root/"launch.stdout").open("xb") as out,(root/"launch.stderr").open("xb") as err:\n p=subprocess.Popen(["/usr/bin/python3",str(root/"driver.py"),str(root)],stdin=subprocess.DEVNULL,stdout=out,stderr=err,start_new_session=True)\n'
        launch+='print(json.dumps({"launch_requested":True,"control_directory":str(root)}))\n'
        self.indeterminate=True
        self.remote(launch,folder,label+'-launch',30)
        end=absolute_end
        while time.monotonic()<end:
            poll='root=Path('+repr(str(job))+');p=root/"exit.json"\n'
            poll+='if p.exists():\n j=json.loads(p.read_bytes());print(json.dumps({"done":True,"exit":j,"stdout":(root/"stdout").read_text(),"stderr_present":(root/"stderr").stat().st_size>0}))\nelse:print(json.dumps({"done":False}))\n'
            value=self.remote(poll,folder,label+'-poll',20)
            if value['done']:
                self.indeterminate=False
                require(value['exit']['exit_code']==0,'actual guest job failed; original evidence retained')
                return json.loads(value['stdout'])
            time.sleep(1)
        raise RuntimeError('guest operation outcome unconfirmed; inspect its recorded process without replaying or killing')


def load_bridge(path, expected):
    path = Path(path)
    require(path.is_absolute() and path.resolve() == path and not any(p.is_symlink() for p in [path, *path.parents]), 'canonical-bridge-library')
    require(hashlib.sha256(path.read_bytes()).hexdigest() == expected, 'bound-bridge-library-differs')
    spec = importlib.util.spec_from_file_location('t122_owner_bridge_library', path)
    value = importlib.util.module_from_spec(spec)
    sys.modules[spec.name] = value; spec.loader.exec_module(value)
    require(value.FINAL_INPUTS_FROZEN is True, 'bound-bridge-not-enabled')
    return value


def safe_archive_members(archive_path, destination, expected=None, end=None):
    names, rows = set(), []
    with tarfile.open(archive_path, 'r:gz') as archive:
        for member in archive:
            if end is not None:
                require(time.monotonic() < end, 'export-verification-window')
            rel = PurePosixPath(member.name)
            require(member.name not in names and not rel.is_absolute() and '..' not in rel.parts
                    and member.name == rel.as_posix() and (member.isdir() or member.isfile()), 'unsafe-or-duplicate-archive-member')
            names.add(member.name)
            path = destination / rel
            if member.isdir():
                path.mkdir(mode=0o700, parents=True, exist_ok=True)
                continue
            require(member.size <= 128 * 1024 * 1024, 'private-member-bound')
            path.parent.mkdir(mode=0o700, parents=True, exist_ok=True)
            digest, size = hashlib.sha256(), 0
            with archive.extractfile(member) as stream, path.open('xb') as output:
                os.fchmod(output.fileno(), 0o600)
                while True:
                    if end is not None:
                        require(time.monotonic() < end, 'export-member-deadline')
                    chunk = stream.read(1024 * 1024)
                    if not chunk:
                        break
                    size += len(chunk); digest.update(chunk); output.write(chunk)
                output.flush(); os.fsync(output.fileno())
            require(size == member.size, 'archive-member-size')
            rows.append({'path': member.name, 'bytes': size, 'sha256': digest.hexdigest()})
    if expected is not None:
        require(sorted(rows, key=lambda row: row['path']) == sorted(expected, key=lambda row: row['path']), 'full-archive-inventory-differs')
    return sorted(rows, key=lambda row: row['path'])


def known_case(actual, binding):
    require(isinstance(actual, dict) and set(actual) == {'runner_exit_code', 'actual', 'exact_runner_identity',
        'exact_runner_process_ended', 'original_summary_present'}, 'actual-job-result-fields')
    require(actual['runner_exit_code'] in (0, 1) and type(actual['runner_exit_code']) is int
            and actual['exact_runner_process_ended'] is True and actual['original_summary_present'] is True, 'actual-runner-not-terminal')
    value = actual['actual']
    require(isinstance(value, dict) and value['schema'] == 'anas.mail-T122-case-result/v1'
            and value['case_id'] == CASE_ID and value['input_sha256'] == binding['guest_input']['guest']['sha256']
            and type(value['case_passed']) is bool and value['case_passed'] == (actual['runner_exit_code'] == 0)
            and value['case_status'] == ('PASS' if value['case_passed'] else 'FAIL'), 'actual-case-outcome-mismatch')
    require(value['normal_configuration_restored'] is True and value['Full_daemon_stopped'] is True
            and value['browser_known_clean_terminal'] is True and value['inspection_required'] is False
            and value['scope_closed'] is False and value['normal_export_and_scope_close_pending'] is True, 'actual-restoration-or-browser-unknown')
    return value


def browser_terminal(h, binding, transport, summary, directory):
    require(summary['schema'] == 'anas.mail-T122-browser-owner/v1' and summary['case_id'] == CASE_ID
            and summary['vm_id'] == binding['vm_id'] and summary['attempt'] == 'r1'
            and summary['input_sha256'] == binding['guest_input']['guest']['sha256']
            and summary['bridge_completed'] is True and summary['owner_inspection_required'] is False
            and summary['publication_outcome_unknown'] is False, 'bridge-return-protocol-incomplete')
    labels = [job[0] for job in h.JOBS]
    require(summary['known_terminal_jobs'] == labels and set(summary['processes']) == set(labels), 'all-three-actual-jobs-required')
    results = []
    for index, (label, _, _, seconds) in enumerate(h.JOBS):
        _, result = h.transport_evidence(directory, label, h.CAPTURE_SHA if index < 2 else h.OBSERVER_SHA,
                                        seconds, require_success=index < 2)
        require(result['exit_code'] in (0, 1) and summary['processes'][label]['exit_code'] == result['exit_code'], 'bridge-original-ledger-differs')
        results.append(result)
    require((results[2]['exit_code'] == 0) == summary['case_passed'], 'observer-original-exit-mismatch')
    tools = h.module(binding['tools']['module']['path'], 't122_owner_tools_validation', h.TOOLS_SHA)
    context = tools.context(Path(binding['formal_base']), h.json_value(h.checked_ref(binding['owner_context'])),
                            'checks', 'r1', test_case=CASE_ID)
    report = h.json_value(h.read_bytes(directory / 'tool-budget-report.json', private=True))
    tools.validate_report(report, context, h.TOOLS_SHA, transport, False)
    require([row['label'] for row in report['records']] == labels
            and all(row['status'] == 'VERIFIED' for row in report['records'])
            and report['inspection_required'] is False, 'full-three-tool-gate-ledger-required')
    return results


class CaseOwner:
    def __init__(self, bridge_library, binding_path, binding_sha):
        self.h = bridge_library
        h = self.h
        self.binding_path = h.canonical(binding_path)
        self.binding, self.binding_raw, self.input, self.products = h.load_binding(binding_path, binding_sha)
        self.binding_sha = binding_sha
        require(h.canonical(__file__) == Path(self.binding['case_owner']['path']), 'actual-case-owner-path')
        self.base = Path(self.binding['formal_base'])
        self.owner = h.make_owner(self.binding, self.products)
        self.local = self.base / 'owned-checks/t122-r1'
        self.local.parent.mkdir(mode=0o700, exist_ok=True); self.local.mkdir(mode=0o700)
        self.private = self.local / 'private'; self.private.mkdir(mode=0o700)
        self.bridge_root = self.base / 'owned-checks/t122-r1-browser-handoff'
        self.stage = Path(self.binding['inputs']) / 't122-runner-r1'
        require(self.binding['guest_input']['guest']['path'] == str(self.stage / 'input.json') and self.binding['guest_runner']['guest']['path'] == str(self.stage / 'server-mail-verification-checks-e2e.py'), 'fixed-guest-input-runner-basenames')
        self.job = Path(self.binding['guest_job_directory'])
        self.output = Path(self.binding['scope']) / 'cui/r1'
        require(all(Path(pair['guest']['path']).parent == self.stage for pair in self.binding['staged_files']), 'fixed-flat-private-stage-only')
        self.began_wall = self.input['stage_started_unix']
        self.began = time.monotonic() - (time.time() - self.began_wall)
        require(0 <= time.monotonic() - self.began < STAGE_SECONDS + STAGE_BOOKKEEPING, 'actual-stage-start-not-current')
        self.stage_end = self.began + STAGE_SECONDS + STAGE_BOOKKEEPING
        self.work_end = self.stage_end + GUEST_WORK_SECONDS
        self.deadline = self.input['hard_deadline_unix']
        require(self.deadline - self.began_wall > CASE_SECONDS_PROPOSAL, 'original-full-case-budget-not-admitted')
        self.bridge = self.bridge_birth = None
        self.bridge_streams = []
        self.summary = {'schema': 'anas.mail-T122-sole-owner-case/v1', 'test_case': CASE_ID,
            'vm_id': self.binding['vm_id'], 'attempt': 'r1', 'input_sha256': self.binding['guest_input']['guest']['sha256'],
            'product_manifest_sha256': self.binding['product_manifest']['sha256'],
            'owner_sha256': self.binding['case_owner']['sha256'], 'bridge_sha256': self.binding['bridge']['sha256'],
            'common_sha256': self.binding['common']['sha256'], 'guest_runner_sha256': self.binding['guest_runner']['guest']['sha256'],
            'guest_job_directory': str(self.job), 'guest_output': str(self.output),
            'passed': False, 'known_clean_terminal': False, 'normal_close_ready': False,
            'owner_inspection_required': False, 'remote_outcome_unconfirmed': False,
            'guest_job_launch_count': 0, 'bridge_start_count': 0,
            'signals_sent_to_case_or_bridge': False, 'Core_or_guest_job_replayed': False,
            'case_seconds_proposal': CASE_SECONDS_PROPOSAL, 'normal_close_seconds': CLOSE_SECONDS,
            'post_release_seconds': POST_SECONDS, 'normal_close_not_executed_here': True}

    def stage_inputs(self):
        h = self.h
        require(self.stage_end - time.monotonic() > 120 + 5 + 30, 'full-stage-upload-ready-launch-unavailable')
        data = []
        for pair in self.binding['staged_files']:
            raw = h.checked_ref(pair['local'], parent=self.base, maximum=16 * 1024 * 1024)
            data.append({'name': Path(pair['guest']['path']).name, 'sha256': pair['guest']['sha256'],
                         'bytes': pair['guest']['bytes'], 'body': base64.b64encode(raw).decode()})
        require(len({row['name'] for row in data}) == 18, 'staged-basename-collision')
        h.write_private(self.private / 'case-intent.json', {'schema': 'anas.mail-T122-owner-intent/v1',
            'binding_sha256': self.binding_sha, 'source_sha256': self.binding['case_owner']['sha256'],
            'stage_started_unix': self.began_wall, 'fixed_stage_seconds': 180, 'stage_bookkeeping_seconds': 5,
            'actual_remaining_seconds': self.deadline - time.time(), 'whole_case_seconds': CASE_SECONDS_PROPOSAL,
            'one_original_job': str(self.job), 'no_replay': True})
        code = 'import base64,stat\nroot=Path(' + repr(str(self.stage)) + ');assert root.resolve()==root and not any(x.is_symlink() for x in [root,*root.parents]) and not root.exists()\nroot.mkdir(mode=0o700)\n'
        code += 'for row in ' + repr(data) + ':\n p=root/row["name"];data=base64.b64decode(row["body"],validate=True);assert len(data)==row["bytes"] and hashlib.sha256(data).hexdigest()==row["sha256"]\n with p.open("xb") as f:os.fchmod(f.fileno(),0o600);f.write(data);f.flush();os.fsync(f.fileno())\n assert hashlib.sha256(p.read_bytes()).hexdigest()==row["sha256"]\n'
        code += 'fd=os.open(root,os.O_RDONLY|os.O_DIRECTORY|os.O_NOFOLLOW)\ntry:os.fsync(fd)\nfinally:os.close(fd)\n'
        binary_pins = {self.binding['inputs'] + '/bin/' + name: row['sha256'] for name, row in self.products['binaries'].items()}
        require(set(self.products['binaries']) == {'anas', 'anasd', 'anas-mail', 'anas-mail-dms', 'cloudrelay'}, 'normal-five-ELF-set')
        code += 'for name,wanted in ' + repr(binary_pins) + '.items():\n p=Path(name);assert p.resolve()==p and not any(x.is_symlink() for x in [p,*p.parents]) and p.is_file() and os.access(p,os.X_OK) and hashlib.sha256(p.read_bytes()).hexdigest()==wanted\n'
        code += 'assert not Path(' + repr(str(self.job)) + ').exists() and not Path(' + repr(str(self.output)) + ').exists()\nprint(json.dumps({"staged":True,"files":' + repr([{k: row[k] for k in ('name', 'sha256', 'bytes')} for row in data]) + '}))\n'
        self.owner.indeterminate = True
        observed = self.owner.remote(code, self.private, 'stage-exact-private-inputs', 120)
        require(observed == {'staged': True, 'files': [{k: row[k] for k in ('name', 'sha256', 'bytes')} for row in data]}, 'actual-staging-readback-differs')
        self.owner.indeterminate = False
        h.write_private(self.private / 'stage-result.json', {'actual': observed,
            'elapsed_seconds_from_original_stage_start': time.monotonic() - self.began})
        require(self.stage_end - time.monotonic() > 5 + 30, 'stage-ready-launch-window-no-longer-fits')

    def start_bridge(self):
        h = self.h
        require(not self.bridge_root.exists() and self.bridge is None, 'bridge-already-started')
        argv = [sys.executable, self.binding['bridge']['path'], '--binding', str(self.binding_path), '--binding-sha256', self.binding_sha]
        h.write_private(self.private / 'bridge-start-intent.json', {'argv': argv,
            'source_sha256': self.binding['bridge']['sha256'], 'one_attempt': True, 'guest_job_not_yet_started': True})
        require(self.stage_end - time.monotonic() > 5 + 30, 'bridge-full-stage-suffix')
        for filename in ('bridge.stdout', 'bridge.stderr'):
            stream = (self.private / filename).open('xb'); os.fchmod(stream.fileno(), 0o600); self.bridge_streams.append(stream)
        self.summary['bridge_start_count'] = 1
        self.bridge = subprocess.Popen(argv, stdin=subprocess.DEVNULL, stdout=self.bridge_streams[0],
            stderr=self.bridge_streams[1], start_new_session=True)
        born = self.owner.browser.birth(self.bridge.pid)
        require(born is not None, 'bridge-actual-birth-unavailable')
        self.bridge_birth = self.owner.browser.identity(born)
        h.write_private(self.private / 'bridge-process-identity.json', {'kernel_identity': self.bridge_birth,
            'argv': argv, 'source_sha256': self.binding['bridge']['sha256']})
        end = time.monotonic() + 5
        while not (self.bridge_root / 'ready.json').exists():
            require(self.bridge.poll() is None and time.monotonic() < end, 'bridge-ready-not-confirmed')
            time.sleep(.02)
        ready = h.json_value(h.read_bytes(self.bridge_root / 'ready.json', private=True))
        require(ready == {'schema': 'anas.mail-T122-bridge-ready/v1', 'case_id': CASE_ID,
            'vm_id': self.binding['vm_id'], 'attempt': 'r1', 'binding_sha256': self.binding_sha,
            'guest_case_must_start_after_ready': True}, 'actual-ready-binding')
        h.write_private(self.private / 'observed-bridge-ready.json', ready)
        require(self.stage_end - time.monotonic() > 30, 'original-job-launch30-no-longer-fits')

    def run_guest(self):
        h = self.h
        argv = ['/usr/bin/python3', self.binding['guest_runner']['guest']['path'], '--input', self.binding['guest_input']['guest']['path']]
        code = 'import subprocess,time\njob=Path(' + repr(str(self.job)) + ');out=job/"runner.stdout";err=job/"runner.stderr"\n'
        code += 'assert time.time()-' + repr(self.began_wall) + '<185\n'
        code += 'with out.open("xb") as stdout,err.open("xb") as stderr:\n child=subprocess.Popen(' + repr(argv) + ',stdin=subprocess.DEVNULL,stdout=stdout,stderr=stderr,start_new_session=True)\n p=Path("/proc")/str(child.pid);identity={"pid":child.pid,"starttime":(p/"stat").read_text().rsplit(")",1)[1].split()[19],"exe":os.readlink(p/"exe"),"argv_sha256":hashlib.sha256((p/"cmdline").read_bytes()).hexdigest()}\n with (job/"runner-identity.json").open("x") as f:os.fchmod(f.fileno(),0o600);json.dump(identity,f);f.flush();os.fsync(f.fileno())\n status=child.wait()\n'
        code += 'summary_path=Path(' + repr(str(self.output / 'summary.json')) + ');actual=json.loads(summary_path.read_bytes()) if summary_path.is_file() else None\np=Path("/proc")/str(identity["pid"])/"stat"\ntry:\n row=p.read_text().rsplit(")",1)[1].split();gone=row[19]!=identity["starttime"] or row[0]=="Z"\nexcept FileNotFoundError:gone=True\n'
        code += 'print(json.dumps({"runner_exit_code":status,"actual":actual,"exact_runner_identity":identity,"exact_runner_process_ended":gone,"original_summary_present":summary_path.is_file()}))\n'
        require(self.stage_end - time.monotonic() > 30, 'original-launch-window-exhausted')
        self.summary['guest_job_launch_count'] = 1
        began = time.monotonic()
        actual = fixed_job(self.owner, code, self.private, 'actual-T122', str(self.job), self.work_end)
        finished = time.monotonic()
        self.summary['actual'] = actual
        # The final original20 poll may straddle the guest's terminal. Its
        # response/body parsing and this actual return timestamp are included.
        require(finished <= self.work_end + OWNER_FINAL_POLL_SECONDS, 'owner-final-poll-return-late')
        h.write_private(self.private / 'job-return-timing.json', {'began_monotonic': began,
            'fixed_work_end_monotonic': self.work_end, 'returned_monotonic': finished,
            'final_poll_seconds': OWNER_FINAL_POLL_SECONDS, 'original_poll_seconds': 20,
            'known_original_job_terminal': True, 'remaining_before_export_close_seconds': self.deadline - time.time()})
        return actual

    def confirm_terminal(self, actual):
        h = self.h
        began = time.monotonic()
        status = self.bridge.wait(timeout=5)  # First5 of original completion15.
        require(status in (0, 1), 'bridge-exit-not-known-terminal')
        born = self.owner.browser.birth(self.bridge.pid)
        require(born is None or self.owner.browser.identity(born) != self.bridge_birth, 'bridge-original-birth-still-live')
        path = self.bridge_root / 'summary.json'
        bridge = h.json_value(h.read_bytes(path, private=True))
        self.summary.update(bridge_exit_code=status, exact_bridge_birth_gone=True,
            bridge_summary_sha256=h.reference(path)['sha256'], bridge_result=bridge)
        value = known_case(actual, self.binding)
        browser_terminal(h, self.binding, self.owner.browser, bridge, self.bridge_root / 'private')
        require(status == 0 and (not value['case_passed'] or bridge['case_passed']), 'actual-guest-and-bridge-outcome-differ')
        require(h.read_bytes(self.binding_path, private=True) == self.binding_raw, 'owner-binding-drift')
        self.summary.update(passed=value['case_passed'], known_clean_terminal=True,
            original_guest_failure_preserved=not value['case_passed'])
        h.write_private(self.private / 'known-terminal.json', {'schema': 'anas.mail-T122-owner-terminal/v1',
            'actual': actual, 'bridge_summary': h.reference(path), 'exact_bridge_birth_gone': True,
            'original_three_jobs_verified': True, 'normal_close_not_yet_permitted': True})
        require(time.monotonic() - began <= COMPLETION_SECONDS, 'completion15-join-and-local-proof-late')
        self.summary['completion_first_seconds'] = time.monotonic() - began
        return value

    def export(self):
        h = self.h
        require(self.summary['known_clean_terminal'] is True and self.deadline - time.time() > PRIVATE_EXPORT_SECONDS + EXPORT_BOOKKEEPING + CLOSE_SECONDS, 'full-original-export-and-close-unavailable')
        began = time.monotonic(); end = began + PRIVATE_EXPORT_SECONDS
        export = self.base / 'private/T122-case-export-r1'; export.mkdir(mode=0o700)
        guest_proof = Path(self.binding['inputs']) / 't122-case-export-r1'
        roots = [str(self.output), str(self.job), str(self.stage)]
        code = self.owner.guard() + 'import stat,tarfile,sys,time\nproof=Path(' + repr(str(guest_proof)) + ');assert not proof.exists();proof.mkdir(mode=0o700)\n'
        code += 'roots=' + repr(roots) + '\n'
        # Full deliberately delivers this one read-only credential to the Mail
        # service UID. Every other exported file remains root-owned and private.
        code += 'service_token=Path(' + repr(str(self.output / 'private/full/credentials/mail-cui/token')) + ')\n'
        code += '''
def exact_file(p):
 assert p.resolve()==p and not any(q.is_symlink() for q in [p,*p.parents])
 s=p.lstat();assert stat.S_ISREG(s.st_mode) and s.st_nlink==1 and s.st_mode&0o077==0
 if p==service_token:assert s.st_uid==s.st_gid==65532 and stat.S_IMODE(s.st_mode)==0o400
 else:assert s.st_uid==0
 with p.open('rb') as f:digest=hashlib.file_digest(f,'sha256').hexdigest()
 z=p.lstat();assert (s.st_dev,s.st_ino,s.st_size,s.st_mtime_ns,s.st_uid,s.st_gid,s.st_mode,s.st_nlink)==(z.st_dev,z.st_ino,z.st_size,z.st_mtime_ns,z.st_uid,z.st_gid,z.st_mode,z.st_nlink)
 return {'path':p.relative_to('/').as_posix(),'bytes':s.st_size,'sha256':digest}
rows=[];members=[];seen=set()
for root in roots:
 top=Path(root);assert top.exists() and top.is_dir() and top.resolve()==top
 for p in [top,*sorted(top.rglob('*'))]:
  assert not p.is_symlink() and p.resolve()==p
  s=p.lstat();assert stat.S_ISREG(s.st_mode) or stat.S_ISDIR(s.st_mode)
  name=p.relative_to('/').as_posix();assert name not in seen;seen.add(name);members.append(p)
  if p.is_file():rows.append(exact_file(p))
inventory={'schema':'anas.mail-T122-export-inventory/v1','roots':roots,'files':sorted(rows,key=lambda x:x['path'])}
with (proof/'inventory.json').open('x') as f:os.fchmod(f.fileno(),0o600);json.dump(inventory,f,sort_keys=True);f.flush();os.fsync(f.fileno())
with tarfile.open(fileobj=sys.stdout.buffer,mode='w|gz') as archive:
 for p in members+[proof/'inventory.json']:archive.add(p,arcname=p.relative_to('/').as_posix(),recursive=False)
'''
        h.write_private(export / 'export-intent.json', {'schema': 'anas.mail-T122-private-export-intent/v1',
            'roots': roots, 'input_sha256': self.binding['guest_input']['guest']['sha256'],
            'window_seconds': PRIVATE_EXPORT_SECONDS, 'no_retry': True})
        remaining = end - time.monotonic() - 5
        require(remaining > 0, 'full-export-before-ACK-window')
        self.owner.indeterminate = True
        code_path = export / 'guest-code.py'
        h.write_private(code_path, code.encode(), raw=True)
        h.write_private(export / 'transport-intent.json', {'argv': self.owner.ssh,
            'stdin': h.reference(code_path), 'absolute_end_monotonic': end,
            'reserved_ACK_seconds': 5, 'no_replay': True, 'signals_permitted': False})
        with code_path.open('rb') as source, (export / 'guest.tar.gz').open('xb') as out, (export / 'guest.stderr').open('xb') as err:
            os.fchmod(out.fileno(), 0o600); os.fchmod(err.fileno(), 0o600)
            require(end - time.monotonic() > 5, 'export-transport-before-original-ACK')
            child = subprocess.Popen(self.owner.ssh, stdin=source, stdout=out, stderr=err, start_new_session=True)
            born = self.owner.browser.birth(child.pid)
            require(born is not None, 'export-transport-actual-birth-unavailable')
            identity = self.owner.browser.identity(born)
            h.write_private(export / 'transport-identity.json', {'kernel_identity': identity,
                'argv': self.owner.ssh, 'stdin_sha256': hashlib.sha256(code.encode()).hexdigest()})
            remaining = end - time.monotonic() - 5
            require(remaining > 0, 'export-identity-record-used-original-window')
            try:
                status = child.wait(timeout=remaining)
            except subprocess.TimeoutExpired:
                h.write_private(export / 'transport-unknown.json', {'kernel_identity': identity,
                    'actual_exit_code_if_observed': child.poll(), 'timeout_seconds': remaining,
                    'elapsed_seconds': time.monotonic() - began, 'signals_sent': False, 'no_replay': True})
                raise
            out.flush(); err.flush(); os.fsync(out.fileno()); os.fsync(err.fileno())
        now = self.owner.browser.birth(child.pid)
        require(now is None or self.owner.browser.identity(now) != identity, 'export-transport-original-birth-remains')
        h.write_private(export / 'transport-result.json', {'exit_code': status,
            'kernel_identity': identity, 'elapsed_seconds': time.monotonic() - began,
            'signals_sent': False, 'no_replay': True})
        require(status == 0, 'original-export-transport-unknown')
        destination = export / 'guest-extracted'; destination.mkdir(mode=0o700)
        rows = safe_archive_members(export / 'guest.tar.gz', destination, end=end - 5)
        manifest_relative = (guest_proof / 'inventory.json').relative_to('/').as_posix()
        inventory = h.json_value(h.read_bytes(destination / manifest_relative, private=True, limit=16 * 1024 * 1024))
        require(inventory['schema'] == 'anas.mail-T122-export-inventory/v1' and inventory['roots'] == roots
                and [row for row in rows if row['path'] != manifest_relative] == inventory['files'], 'all-private-guest-members-not-equal')
        require(sum(row['path'] == manifest_relative for row in rows) == 1, 'one-original-export-inventory')
        manifest_sha = next(row['sha256'] for row in rows if row['path'] == manifest_relative)
        h.write_private(export / 'guest-sealed-members.json', rows)
        # Complete local evidence, including original Chrome profiles and tool
        # reader raw files, is sealed by the normal closer's original pre300.
        require(end - time.monotonic() >= 5, 'original-export-ACK-window-exhausted')
        ackcode = 'p=Path(' + repr(str(guest_proof / 'inventory.json')) + ');assert p.resolve()==p and hashlib.sha256(p.read_bytes()).hexdigest()==' + repr(manifest_sha) + '\na=p.parent/"host-ACK.json"\nwith a.open("x") as f:os.fchmod(f.fileno(),0o600);json.dump({"inventory_sha256":' + repr(manifest_sha) + ',"complete_member_comparison":True},f);f.flush();os.fsync(f.fileno())\nprint(json.dumps({"acknowledged":True,"inventory_sha256":' + repr(manifest_sha) + '}))\n'
        ack = self.owner.remote(ackcode, export, 'single-export-ACK', 5)
        require(ack == {'acknowledged': True, 'inventory_sha256': manifest_sha}, 'original-export-ACK-unknown')
        require(time.monotonic() <= end, 'whole-export300-late')
        self.owner.indeterminate = False
        self.summary['private_export'] = {'inventory_sha256': manifest_sha, 'members': len(rows),
            'complete_original_guest_members_verified': True, 'host_ACK_known': True,
            'elapsed_seconds': time.monotonic() - began}
        h.write_private(export / 'summary.json', self.summary['private_export'])
        require(time.monotonic() <= end + EXPORT_BOOKKEEPING, 'export-original-bookkeeping5-late')
        require(self.deadline - time.time() > CLOSE_SECONDS, 'complete-original-close-no-longer-fits')

    def execute(self):
        h = self.h
        try:
            self.stage_inputs()
            self.start_bridge()
            actual = self.run_guest()
            self.confirm_terminal(actual)
            self.export()
            self.summary['normal_close_ready'] = True
        except BaseException as error:
            self.summary.update(normal_close_ready=False, owner_inspection_required=True,
                failure_type=h.safe_error(error), remote_outcome_unconfirmed=self.owner.indeterminate)
            # Keep known nonzero terminal evidence, including any original
            # bridge summary. Do not manufacture missing jobs or empty ledgers.
            if self.bridge is not None:
                status = self.bridge.poll()
                self.summary['bridge_observed_exit_code'] = status
                if status is not None:
                    path = self.bridge_root / 'summary.json'
                    if path.exists():
                        try:
                            self.summary['bridge_observed_failure'] = h.json_value(h.read_bytes(path, private=True))
                        except BaseException:
                            self.summary['bridge_failure_read_unknown'] = True
            try:
                h.write_private(self.private / 'owner-failure.json', {'error_type': h.safe_error(error),
                    'remote_outcome_unconfirmed': self.owner.indeterminate, 'no_replay': True,
                    'signals_sent_to_case_or_bridge': False})
            except BaseException:
                self.summary['failure_record_unknown'] = True
        finally:
            self.summary['finalization_began_monotonic'] = time.monotonic()
            for stream in self.bridge_streams:
                stream.close()
            self.summary['actual_elapsed_seconds_from_stage_start'] = time.monotonic() - self.began
            try:
                h.write_private(self.local / 'summary.json', self.summary)
                require(self.summary.get('completion_first_seconds', 0) + time.monotonic() - self.summary['finalization_began_monotonic'] <= COMPLETION_SECONDS, 'shared-completion15-final-record-late')
            except BaseException:
                self.summary.update(normal_close_ready=False, owner_inspection_required=True, summary_write_unknown=True)
        return self.summary



def validate_dispatch(h, binding, transport, root, owner):
    require(not (root / 'private/inspection.json').exists(), 'owner-dispatch-inspection-required')
    intent = h.json_value(h.read_bytes(root / 'private/intent.json', private=True))
    result = h.json_value(h.read_bytes(root / 'private/result.json', private=True))
    stdout = h.read_bytes(root / 'private/worker.stdout', private=True)
    stderr = h.read_bytes(root / 'private/worker.stderr', private=True)
    expected = [intent['python'], binding['case_owner']['path'], '--worker', '--binding', intent['binding_path'],
        '--binding-sha256', intent['binding_sha256'], '--bridge', binding['bridge']['path'], '--bridge-sha256', binding['bridge']['sha256']]
    require(intent['schema'] == 'anas.mail-T122-Mac-owner-dispatch/v1' and intent['argv'] == expected
            and intent['source_sha256'] == binding['case_owner']['sha256']
            and intent['binding_sha256'] == hashlib.sha256(h.read_bytes(intent['binding_path'], private=True)).hexdigest(), 'original-owner-dispatch-binding')
    require(result['schema'] == 'anas.mail-T122-Mac-owner-terminal/v1' and result['known_terminal'] is True
            and result['exit_code'] == (0 if owner['passed'] else 1)
            and result['signals_sent'] is False and result['process_replayed'] is False
            and result['stdout_sha256'] == hashlib.sha256(stdout).hexdigest()
            and result['stderr_sha256'] == hashlib.sha256(stderr).hexdigest()
            and result['completion_aggregate_seconds'] <= COMPLETION_SECONDS, 'original-owner-dispatch-not-confirmed')
    output = h.json_value(stdout)
    require(output == {'case_id': CASE_ID, 'passed': owner['passed'], 'normal_close_ready': True,
        'owner_inspection_required': False, 'summary': str(Path(binding['formal_base']) / 'owned-checks/t122-r1/summary.json')}, 'actual-owner-stdout-not-clean')
    birth = h.json_value(h.read_bytes(root / 'private/identity.json', private=True))
    require(result['kernel_identity'] == birth['kernel_identity'] and birth['argv'] == expected, 'owner-actual-kernel-birth')
    now = transport.birth(birth['kernel_identity']['pid'])
    require(now is None or transport.identity(now) != birth['kernel_identity'], 'owner-worker-birth-still-live')
    return result


def supervise(h, args):
    binding, _, value, products = h.load_binding(args.binding, args.binding_sha256)
    require(binding['bridge']['path'] == args.bridge and binding['bridge']['sha256'] == args.bridge_sha256
            and h.canonical(__file__) == Path(binding['case_owner']['path']), 'exact-supervised-owner-binding')
    transport_owner = h.make_owner(binding, products)
    base = Path(binding['formal_base'])
    root = base / 'owned-checks/t122-r1-dispatch'
    root.parent.mkdir(mode=0o700, exist_ok=True); root.mkdir(mode=0o700)
    private = root / 'private'; private.mkdir(mode=0o700)
    stage_elapsed = time.time() - value['stage_started_unix']
    require(0 <= stage_elapsed < STAGE_SECONDS + STAGE_BOOKKEEPING - 155, 'supervisor-original-stage-window')
    began = time.monotonic() - stage_elapsed
    end = began + CASE_SECONDS_PROPOSAL - CLOSE_SECONDS
    argv = [sys.executable, str(Path(__file__)), '--worker', '--binding', args.binding,
            '--binding-sha256', args.binding_sha256, '--bridge', args.bridge, '--bridge-sha256', args.bridge_sha256]
    h.write_private(private / 'intent.json', {'schema': 'anas.mail-T122-Mac-owner-dispatch/v1',
        'python': sys.executable, 'argv': argv, 'source_sha256': binding['case_owner']['sha256'],
        'binding_path': args.binding, 'binding_sha256': args.binding_sha256, 'no_replay': True})
    child = None
    try:
        with (private / 'worker.stdout').open('xb') as out, (private / 'worker.stderr').open('xb') as err:
            os.fchmod(out.fileno(), 0o600); os.fchmod(err.fileno(), 0o600)
            child = subprocess.Popen(argv, stdin=subprocess.DEVNULL, stdout=out, stderr=err, start_new_session=True)
            born = transport_owner.browser.birth(child.pid); require(born is not None, 'actual-owner-worker-birth-unavailable')
            identity = transport_owner.browser.identity(born)
            h.write_private(private / 'identity.json', {'kernel_identity': identity, 'argv': argv})
            remaining = end - time.monotonic(); require(remaining > 0, 'owner-complete-work-window')
            status = child.wait(timeout=remaining)  # Timeout does not kill the worker.
            returned = time.monotonic()
            out.flush(); err.flush(); os.fsync(out.fileno()); os.fsync(err.fileno())
        require(status in (0, 1) and returned <= end, 'owner-original-terminal-or-window-unknown')
        now = transport_owner.browser.birth(child.pid)
        require(now is None or transport_owner.browser.identity(now) != identity, 'owner-worker-original-birth-remains')
        result = h.json_value(h.read_bytes(base / 'owned-checks/t122-r1/summary.json', private=True))
        require(result['normal_close_ready'] is True and result['owner_inspection_required'] is False, 'owner-worker-requires-inspection')
        output = h.json_value(h.read_bytes(private / 'worker.stdout', private=True))
        require(output == {'case_id': CASE_ID, 'passed': result['passed'], 'normal_close_ready': True,
            'owner_inspection_required': False, 'summary': str(base / 'owned-checks/t122-r1/summary.json')}
            and status == (0 if result['passed'] else 1), 'worker-terminal-output-differs')
        # Shared15: the worker's first join/proof segment plus the interval from
        # its final record through this same actual OS wait, hashes and receipt.
        completion = result['completion_first_seconds'] + time.monotonic() - result['finalization_began_monotonic']
        require(0 <= completion <= COMPLETION_SECONDS, 'shared-completion15-exhausted')
        record = {'schema': 'anas.mail-T122-Mac-owner-terminal/v1', 'known_terminal': True,
            'exit_code': status, 'kernel_identity': identity, 'signals_sent': False, 'process_replayed': False,
            'stdout_sha256': h.reference(private / 'worker.stdout')['sha256'],
            'stderr_sha256': h.reference(private / 'worker.stderr')['sha256'],
            'returned_monotonic': returned, 'fixed_work_end_monotonic': end,
            'completion_aggregate_seconds': completion}
        h.write_private(private / 'result.json', record)
        require(result['completion_first_seconds'] + time.monotonic() - result['finalization_began_monotonic'] <= COMPLETION_SECONDS,
                'shared-completion15-receipt-fsync-late')
        validate_dispatch(h, binding, transport_owner.browser, root, result)
        require(result['completion_first_seconds'] + time.monotonic() - result['finalization_began_monotonic'] <= COMPLETION_SECONDS, 'shared-completion15-final-validation-late')
        print(json.dumps({'case_id': CASE_ID, 'actual_case_passed': result['passed'],
            'normal_close_ready': True, 'worker_exit_code': status, 'original_case_result_not_rewritten': True}), flush=True)
        return status
    except BaseException as error:
        # An exit1 is retained as actual1. It does not become UNKNOWN merely
        # because the complete three-job return protocol was not reached.
        observed = child.poll() if child is not None else None
        h.write_private(private / 'inspection.json', {'error_type': h.safe_error(error),
            'actual_worker_exit_code': observed, 'actual_worker_terminal': observed is not None,
            'complete_return_protocol_confirmed': False, 'signals_sent': False, 'no_replay': True})
        raise


def main(argv=None):
    require(FINAL_INPUTS_FROZEN, 'T122-owner-candidate-UNFROZEN')
    os.umask(0o077)
    parser = argparse.ArgumentParser()
    parser.add_argument('--worker', action='store_true')
    parser.add_argument('--binding', required=True)
    parser.add_argument('--binding-sha256', required=True)
    parser.add_argument('--bridge', required=True)
    parser.add_argument('--bridge-sha256', required=True)
    args = parser.parse_args(argv)
    h = load_bridge(args.bridge, args.bridge_sha256)
    if not args.worker:
        return supervise(h, args)
    case = CaseOwner(h, args.binding, args.binding_sha256)
    require(case.binding['bridge']['path'] == args.bridge and case.binding['bridge']['sha256'] == args.bridge_sha256, 'same-bridge-binding')
    result = case.execute()
    print(json.dumps({'case_id': CASE_ID, 'passed': result['passed'], 'normal_close_ready': result['normal_close_ready'],
        'owner_inspection_required': result['owner_inspection_required'], 'summary': str(case.local / 'summary.json')}), flush=True)
    return 0 if result['passed'] and result['normal_close_ready'] else 1


if __name__ == '__main__':
    try:
        raise SystemExit(main())
    except Exception as error:
        print(json.dumps({'case_id': CASE_ID, 'status': 'REFUSED_OR_UNKNOWN', 'error_type': type(error).__name__, 'no_replay': True}), flush=True)
        raise SystemExit(1)
