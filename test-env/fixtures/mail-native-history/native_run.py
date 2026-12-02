#!/usr/bin/env python3
"""One actual native parent, with original 420/450/600/700 windows; local guest only."""
# CASE_DRAFT: MAILMOD-T-080 historical-source compatibility subset; not full T080
import sys
sys.dont_write_bytecode = True
from pathlib import Path
import argparse, hashlib, importlib.util, json, os, re, stat, time

FINAL_INPUTS_FROZEN = False
DEPENDENCIES = {'fixture_contract.py': {'reviewed': '43f397aaf8b311d13b887c06223ac6e9775c5ee3ab031c37103b687b59bfb657', 'runtime': '43f397aaf8b311d13b887c06223ac6e9775c5ee3ab031c37103b687b59bfb657', 'bytes': 27401}, 'foundation.py': {'reviewed': 'f1f69d10abd10140ba08c80f8805bced0325961330b37d8dfba9fe34df20e393', 'runtime': '2d7fe22f2d180455911a72dbdcf629c1b9b4fcbbc375a542080f38c07593326c', 'bytes': 32554}, 'teardown.py': {'reviewed': '20f3dc603ee61d5748190137f731f8584952fd4e42a95b280af8b66fe4ce2e8a', 'runtime': 'f35372e1ff2d4cedacbe518ea826cc6744cb3932d060c95997ea22cb2e7059d9', 'bytes': 32784}}
PROTOCOL_SHA = 'd87902919e1e9afb2524b42fcfbd8fcc40ce81daf12013e8c14f6b0ae19f8d09'
SELECTED_BOUNDARY_SHA = 'c72e0f4b7c81ea439fac885457f835ef50d18f2113120ecd53452574d075d154'
NATIVE_TESTS = [
 'TestRoundcubeNativeMailProtocol',
 'TestRoundcubeNativeMailProtocol/browser-main-and-additional-have-separate-users',
 'TestRoundcubeNativeMailProtocol/browser-main-and-additional-have-separate-users/roundcube-submit-confirmation-and-rejection',
 'TestRoundcubeNativeMailProtocol/native-ingress-keeps-two-targets-and-retries-only-cloud-receipt',
 'TestRoundcubeNativeMailProtocol/vps-smtp-webhook-and-real-native-inbox',
 'TestRoundcubeNativeMailProtocol/native-company-addressbook-and-autocomplete',
 'TestRoundcubeNativeMailProtocol/native-roundcube-logout-keeps-independent-login',
 'TestRoundcubeNativeMailProtocol/actual-oauth-imap-and-authorized-smtp',
 'TestRoundcubeNativeMailProtocol/refresh-serialized-and-unavailable-go-fails-closed',
 'TestRoundcubeNativeMailProtocol/person-revocation-closes-existing-imap-and-browser']
PRE_NATIVE_TERMINAL_FIELDS = {'schema','purpose','run_id','input_sha256','result_sha256','elf_sha256',
 'pid','start_ticks','exit_code','passed','skipped','process_absent','checked_at','command_receipt_ref','birth_check_ref'}

# Sole owner executes this fixed read once within the separate pre-native transport30.
# The native wrapper only consumes its original actual terminal/raw; it does NOT run it.
PRE_NATIVE_BIRTH_SCRIPT = r"""import datetime,hashlib,json,os,pathlib,re,stat
p=pathlib.Path('/native-history/private/pre-native39-result.json')
s=p.lstat()
assert stat.S_ISREG(s.st_mode) and s.st_uid==os.geteuid() and s.st_nlink==1 and stat.S_IMODE(s.st_mode)==0o600 and not p.is_symlink() and s.st_size<=8388608
fd=os.open(p,os.O_RDONLY|os.O_NOFOLLOW|os.O_CLOEXEC)
with os.fdopen(fd,'rb') as f:
 b=f.read(8388609);a=os.fstat(f.fileno())
assert len(b)==s.st_size and (s.st_dev,s.st_ino,s.st_size,s.st_mtime_ns,s.st_ctime_ns)==(a.st_dev,a.st_ino,a.st_size,a.st_mtime_ns,a.st_ctime_ns)
def pairs(xs):
 out={}
 for k,v in xs:
  assert k not in out;out[k]=v
 return out
v=json.loads(b,object_pairs_hook=pairs)
assert v['schema']=='anas.mail-native-history-phase-result/v1' and v['phase']=='pre-native39' and v['status']=='PASS' and v['database_closed'] is True
pid=v['pid'];old=v['start_ticks']
assert type(pid) is int and pid>1 and type(old) is str and re.fullmatch('[1-9][0-9]*',old)
try: current=pathlib.Path('/proc',str(pid),'stat').read_text().rsplit(')',1)[1].split()[19]
except FileNotFoundError: current='0'
assert current!=old
print(json.dumps({'schema':'anas.mail-native-history-pre-native-birth/v1','run_id':v['run_id'],'result_sha256':hashlib.sha256(b).hexdigest(),'pid':pid,'expected_start_ticks':old,'current_start_ticks':current,'checked_at':datetime.datetime.now(datetime.timezone.utc).isoformat().replace('+00:00','Z')}))
"""

def load_dependencies():
    root=Path(__file__).resolve().parent
    loaded={}
    for name in ['fixture_contract.py','foundation.py','teardown.py']:
        path=root/name
        s=path.lstat()
        if path.is_symlink() or not stat.S_ISREG(s.st_mode) or s.st_nlink!=1 or s.st_size>2<<20:
            raise RuntimeError('native-dependency-file-refused')
        raw=path.read_bytes();expected=DEPENDENCIES[name]['runtime' if FINAL_INPUTS_FROZEN else 'reviewed']
        if hashlib.sha256(raw).hexdigest()!=expected:raise RuntimeError('native-dependency-pin-mismatch')
        module_name=name[:-3]
        if module_name in sys.modules:
            raise RuntimeError('native-dependency-import-already-present')
        spec=importlib.util.spec_from_file_location(module_name,path)
        module=importlib.util.module_from_spec(spec);sys.modules[module_name]=module;spec.loader.exec_module(module)
        loaded[module_name]=module
    return loaded['fixture_contract'],loaded['foundation'],loaded['teardown']

c,f,t=load_dependencies()


class NativeWindow(c.Phase):
    def __init__(self,plan,entry):
        self.combined_end=entry+600
        self.combined_open=True
        super().__init__(plan,'native-window',entry)
    def admit(self,seconds):
        super().admit(seconds)
        if self.combined_open and self.combined_end-time.monotonic()<seconds:
            raise c.Incomplete('full original call does not fit original combined600; not started')
    def close_combined(self):
        c.require(self.combined_open and time.monotonic()<=self.combined_end,
                  'original combined600 incomplete; do not enter DMS final stage')
        self.combined_open=False


def raw_success(raw,expected):
    c.require(type(raw) is bytes and len(raw)<=256<<20,'bounded actual Go output required')
    nodes=re.findall(rb'(?m)^[ \t]*--- (PASS|FAIL|SKIP): ([^\r\n]+?) \([0-9]+(?:\.[0-9]+)?s\)\r?$',raw)
    runs=re.findall(rb'(?m)^=== RUN[ \t]+([^\r\n]+)\r?$',raw)
    observed=[name.decode('utf-8','strict') for status,name in nodes]
    c.require(len(nodes)==len(expected) and set(observed)==set(expected) and len(set(observed))==len(observed)
              and all(status==b'PASS' for status,name in nodes),'exact native Go PASS nodes required; no missing/skip/failure')
    c.require(len(runs)==len(expected) and {x.decode('utf-8','strict').strip() for x in runs}==set(expected),
              'actual selected RUN nodes missing/duplicated')
    c.require(raw.rstrip().splitlines()[-1:]==[b'PASS'],'complete successful compiled-Go ending required')
    return {'top_count':sum('/' not in x for x in expected),'subtest_count':sum('/' in x for x in expected),
            'PASS':len(expected),'FAIL':0,'SKIP':0,'raw_sha256':c.digest(raw),'raw_bytes':len(raw)}


def absent(path):
    c.canonical(path);c.require(not path.exists(),'native one-shot output already exists; do not replay')


def prefix_records(plan,bound):
    """Independent pre-native3 ledger; final4 ledger does not exist yet."""
    path=plan.private/'go-pre-native-executions.json';ledger=c.read(path)
    c.exact_keys(ledger,{'schema','purpose','run_id','plan_sha256','executions'})
    c.require(ledger['schema']=='anas.mail-native-history-go-executions/v1' and ledger['purpose']==c.PURPOSE
              and ledger['run_id']==plan.run_id and ledger['plan_sha256']==plan.sha256
              and type(ledger['executions']) is list and len(ledger['executions'])==3,'original exact3 pre-native ledger required')
    root=plan.private/'go-commands'
    c.require(root.is_dir() and {x.name for x in root.iterdir()}=={'old37','migrate39','pre-native39'},
              'extra or missing Go dispatch before native')
    input_sha=c.digest(c.file_bytes(plan.private/'input.json'))
    records={}
    for phase,row in zip(['old37','migrate39','pre-native39'],ledger['executions']):
        command_path=root/phase/'execution.json'
        e=c.decode(t.host_reference(plan,row,command_path));c.exact_keys(e,t.EXEC_FIELDS)
        argv,timeout=c.go_argv(plan,phase,bound['dms']['id'])
        c.require(e['schema']=='anas.mail-native-history-go-execution/v1' and e['purpose']==c.PURPOSE
                  and e['run_id']==plan.run_id and e['plan_sha256']==plan.sha256 and e['phase']==phase
                  and e['input_sha256']==input_sha and e['argv']==argv and e['original_timeout_seconds']==timeout
                  and e['runtime_unknown'] is False and type(e['rc']) is int and e['rc']==0
                  and type(e['pid']) is int and e['pid']>1 and type(e['start_ticks']) is str
                  and re.fullmatch(r'[1-9][0-9]*',e['start_ticks'])
                  and c.ticks(e['pid'])!=int(e['start_ticks']),'original pre-native command not known successful terminal')
        intent=c.decode(t.host_reference(plan,e['intent'],root/phase/'intent.json'))
        c.exact_keys(intent,t.EXEC_INTENT_FIELDS)
        c.require(intent['schema']=='anas.mail-native-history-go-command-intent/v1','original Go command intent schema')
        for key in t.EXEC_INTENT_FIELDS-{'schema'}:c.require(intent[key]==e[key],'original Go command intent differs')
        raw=t.host_reference(plan,e['stdout_stderr'],root/phase/'stdout-stderr.bin')
        selected=next(x for x in c.GO_PHASES if x[0]==phase)
        raw_success(raw,[selected[2][1:-1]])
        result_path=plan.private/(phase+'-result.json')
        result=c.read(result_path);c.exact_keys(result,t.RESULT_FIELDS)
        go_intent=c.read(plan.private/(phase+'-intent.json'))
        c.exact_keys(go_intent,{'schema','purpose','run_id','phase','input_sha256','elf_sha256','pid','start_ticks','started_at'})
        c.require(go_intent['schema']=='anas.mail-native-history-phase-intent/v1','phase intent schema')
        for key in set(go_intent)-{'schema'}:c.require(go_intent[key]==result[key],'phase intent/result differs')
        c.require(result['schema']=='anas.mail-native-history-phase-result/v1' and result['purpose']==c.PURPOSE
                  and result['run_id']==plan.run_id and result['phase']==phase and result['status']=='PASS'
                  and result['input_sha256']==input_sha and result['elf_sha256']==plan.artifacts[selected[1]]['sha256']
                  and result['database_closed'] is True and type(result['pid']) is int and result['pid']>1
                  and type(result['start_ticks']) is str and re.fullmatch(r'[1-9][0-9]*',result['start_ticks'])
                  and type(result['operations']) is list and type(result['evidence']) is dict,
                  'original pre-native phase not successful and closed')
        c.require(t.stamp(e['started_at'])<=t.stamp(result['started_at'])<=t.stamp(result['finished_at'])<=t.stamp(e['finished_at']),
                  'original phase time outside command')
        c.require(type(result['source_stops']) is list and [x['name'] for x in result['source_stops']]==t.EXPECTED_STOPS[phase],
                  'pre-native source stop set/order')
        for stop in result['source_stops']:
            c.exact_keys(stop,{'name','cancel_requested','join_observed','returned_error','finished_at'})
            c.require(stop['cancel_requested'] is True and stop['join_observed'] is True and stop['returned_error'] is False
                      and t.stamp(result['started_at'])<=t.stamp(stop['finished_at'])<=t.stamp(result['finished_at']),
                      'pre-native source not normally closed')
        records[phase]={'result':result,'result_ref':c.ref(result_path),'execution':e,'execution_ref':c.ref(command_path)}
    return ledger,records,c.ref(path)


def pre_native_terminal(plan,bound,records):
    record=records['pre-native39'];result=record['result']
    path=plan.private/'pre-native39-terminal.json';value=c.read(path);c.exact_keys(value,PRE_NATIVE_TERMINAL_FIELDS)
    c.require(value['schema']=='anas.mail-native-history-pre-native-terminal/v1' and value['purpose']==c.PURPOSE
              and value['run_id']==plan.run_id and value['input_sha256']==result['input_sha256']
              and value['result_sha256']==record['result_ref']['sha256']
              and value['elf_sha256']==plan.artifacts['current_elf']['sha256']
              and value['pid']==result['pid'] and value['start_ticks']==result['start_ticks']
              and type(value['exit_code']) is int and value['exit_code']==0
              and type(value['passed']) is int and value['passed']==1
              and type(value['skipped']) is int and value['skipped']==0 and value['process_absent'] is True,
              'pre-native exact original terminal required')
    c.require(t.host_reference(plan,value['command_receipt_ref'],plan.private/'go-commands/pre-native39/execution.json')
              ==t.host_reference(plan,record['execution_ref']),'pre-native command reference differs')
    birth_path=plan.private/'go-commands/pre-native39/birth/terminal.json'
    t.host_reference(plan,value['birth_check_ref'],birth_path)
    terminal,raw=t.command_terminal(plan,birth_path)
    c.require(terminal['argv']==[str(plan.docker),'exec','-i',bound['dms']['id'],'python3','-']
              and terminal['phase']=='pre-native39' and terminal['kind']=='read' and terminal['rc']==0
              and terminal['original_timeout_seconds']==15
              and c.file_bytes(birth_path.parent/'stdin.bin')==PRE_NATIVE_BIRTH_SCRIPT.encode(),
              'actual fixed pre-native birth producer required')
    birth=c.decode(raw)
    c.exact_keys(birth,{'schema','run_id','result_sha256','pid','expected_start_ticks','current_start_ticks','checked_at'})
    c.require(birth['schema']=='anas.mail-native-history-pre-native-birth/v1' and birth['run_id']==plan.run_id
              and birth['result_sha256']==record['result_ref']['sha256'] and birth['pid']==result['pid']
              and birth['expected_start_ticks']==result['start_ticks']
              and type(birth['current_start_ticks']) is str and re.fullmatch(r'[0-9]+',birth['current_start_ticks'])
              and birth['current_start_ticks']!=birth['expected_start_ticks'],'actual pre-native birth is not gone')
    c.require(t.stamp(result['finished_at'])<=t.stamp(birth['checked_at'])<=t.stamp(terminal['finished_at'])
              <=t.stamp(value['checked_at'])<=time.time(),'pre-native actual time/proof reversed')
    check_fresh(result)
    return c.ref(path)


def check_fresh(pre_result):
    elapsed=time.time()-t.stamp(pre_result['finished_at'])
    c.require(0<=elapsed<=60,'fixed original pre-native60s expired; no renewal or retry')


def preflight(plan):
    for path in [plan.private/'foundation/native-window',plan.private/'go-executions.json',
                 plan.private/'go-commands/native39',plan.private/'native39-intent.json',
                 plan.private/'native39-result.json',plan.private/'native-window-postconditions.json']:
        absent(path)
    states=t.foundation_states(plan)
    c.require([x['phase'] for x in states]==['dms','postgres-roundcube','historical-certificates']
              and all(x['status']=='HELD' for x in states),'exact three held native foundation phases required')
    bound=t.resources(plan,states)
    c.require(set(bound)=={'dms','postgres','roundcube','network'},'complete actual native resources required')
    ledger,records,ledger_ref=prefix_records(plan,bound)
    terminal_ref=pre_native_terminal(plan,bound,records)
    return {'states':states,'bound':bound,'prefix':ledger,'records':records,
            'prefix_ref':ledger_ref,'pre_terminal_ref':terminal_ref}


def seal_final_ledger(plan,prefix,execution_ref=None):
    # Never replace the exact pre-native3 ledger; final index is created once.
    executions=list(prefix['executions'])
    if execution_ref is not None:executions.append(execution_ref)
    c.require(len(executions) in (3,4),'only exact observed prefix')
    path=plan.private/'go-executions.json'
    c.put(path,{**prefix,'executions':executions})
    return c.ref(path)


def begin_native(plan,job,context):
    job.admit(450);check_fresh(context['records']['pre-native39']['result'])
    folder=c.mkdir(plan.private/'go-commands/native39')
    argv,timeout=c.go_argv(plan,'native39',context['bound']['dms']['id'])
    c.require(timeout==450 and argv[-1]=='420s','original native timeout/selector required')
    intent={'schema':'anas.mail-native-history-go-command-intent/v1','purpose':c.PURPOSE,
            'run_id':plan.run_id,'plan_sha256':plan.sha256,'phase':'native39',
            'input_sha256':context['records']['pre-native39']['result']['input_sha256'],
            'argv':argv,'original_timeout_seconds':450,'started_at':c.now()}
    c.put(folder/'intent.json',intent);context['native_command_intent']=True
    # This second guard is intentionally not shortened. If local sealing used the
    # last allowance, dispatch is refused; the intent is retained for inspection.
    check_fresh(context['records']['pre-native39']['result'])
    actual=job.run(argv,timeout=450,check=False,kind='test')
    context['native_actual_terminal']=actual.evidence;context['native_known_exit']=actual.returncode
    original=c.decode(c.read_ref(actual.evidence))
    raw=actual.stdout;c.write(folder/'stdout-stderr.bin',raw)
    execution={'schema':'anas.mail-native-history-go-execution/v1',**{k:v for k,v in intent.items() if k!='schema'},
        'finished_at':original['finished_at'],'pid':original['pid'],'start_ticks':str(original['start_ticks']),
        'rc':actual.returncode,'runtime_unknown':False,'stdout_stderr':plan.private_ref(folder/'stdout-stderr.bin'),
        'intent':c.ref(folder/'intent.json')}
    c.put(folder/'execution.json',execution)
    execution_ref=c.ref(folder/'execution.json');context['native_execution_ref']=execution_ref
    context['final_ledger']=seal_final_ledger(plan,context['prefix'],execution_ref)
    # A known native guard exit1 still has4 actual executions. It is NOT an
    # unexecuted phase; no fourth Go intent/result is manufactured.
    go_intent=plan.private/'native39-intent.json';go_result=plan.private/'native39-result.json'
    if not go_intent.exists() and not go_result.exists() and actual.returncode==1:
        context['requires_specific_readonly_recovery']=True
        context['known_failure_kind']='actual-native-exit1-before-Go-phase-evidence'
        raise c.KnownFailure('actual native dispatch failed before phase evidence; automatic teardown unsupported')
    if not go_intent.exists() or not go_result.exists():
        raise c.Unknown('actual native phase evidence incomplete; no automatic teardown')
    value=c.read(go_result)
    if value.get('status')=='UNKNOWN' or value.get('database_closed') is not True:
        raise c.Unknown('Go lifecycle not confirmed; no automatic teardown')
    if any(x.get('join_observed') is not True for x in value.get('source_stops',[])):
        raise c.Unknown('Go source/consumer join missing; no automatic teardown')
    records,_=t.validate_go_records(plan,context['bound'])
    context['go_result_ref']=records['native39']['result_ref']
    if actual.returncode!=0:
        context['known_failure_kind']='actual-native-FAIL-with-real-closed-Go-result'
        raise c.KnownFailure('native selected test failed; preserve full actual4 ledger')
    outcome=raw_success(raw,NATIVE_TESTS)
    return outcome


def postconditions(plan,job,context,outcome):
    bound=context['bound']
    execution=c.decode(c.read_ref(context['native_execution_ref']))
    raw=t.host_reference(plan,execution['stdout_stderr'],plan.private/'go-commands/native39/stdout-stderr.bin')
    c.write(plan.rc/'evidence/native.log',raw)
    isolation=job.docker('exec',bound['roundcube']['id'],'php','-r',
        '$s=@fsockopen("mail.mailtest.invalid",25,$e,$m,3); if(!$s) exit(1); fclose($s); $s=@fsockopen("mail.mailtest.invalid",2525,$e,$m,3); if($s){fclose($s);exit(2);} echo "public SMTP reachable; cloud intake loopback private\\n";',
        timeout=90)
    c.write(plan.rc/'evidence/private-listener.log',isolation.stdout)
    rc_image=job.docker('image','inspect',plan.images['roundcube'],'--format','{{.Id}}',timeout=90)
    c.require(re.fullmatch(rb'sha256:[a-f0-9]{64}\n?',rc_image.stdout),'actual RC runtime image ID missing')
    proof=c.read(plan.private/'foundation-proof.json')
    c.require(rc_image.stdout.decode().strip()==proof['containers']['roundcube']['image'],'RC image changed')
    # All RC postconditions must have finished in the SAME original combined600.
    job.close_combined()
    dms_image=job.docker('image','inspect',plan.images['dms'],'--format','{{.Id}}',timeout=120)
    c.require(re.fullmatch(rb'sha256:[a-f0-9]{64}\n?',dms_image.stdout)
              and dms_image.stdout.decode().strip()==proof['containers']['dms']['image'],'DMS final runtime image changed')
    data={'schema':'anas.mail-native-history-original-native-postconditions/v1','purpose':c.PURPOSE,
        'run_id':plan.run_id,'plan_sha256':plan.sha256,'native_execution':context['native_execution_ref'],
        'actual_native_command_terminal':context['native_actual_terminal'],'final_execution_ledger':context['final_ledger'],
        'pre_native_terminal':context['pre_terminal_ref'],'outcome':outcome,
        'postcondition_commands':[isolation.evidence,rc_image.evidence,dms_image.evidence],
        'native_readback_executed':True,'native_intake_executed':True,
        'native_outbound_enabled':False,'native_intake_quota_enabled':False,'native_transfer_reject_executed':False,
        'combined_roundcube_parent_executed':True,'native_proof_crash':False,'native_proof_enospc':False,
        'native_filter_edits':False,'milter_observation_only':False,'bound_copy_experiment':False,
        'base_image_id':context['states'][0]['data']['base_runtime_id'],'base_repository_digest':f.DMS_DIGEST,
        'runtime_image_id':dms_image.stdout.decode().strip(),'roundcube_runtime_image_id':rc_image.stdout.decode().strip(),
        'binary_sha256':plan.artifacts['dms_elf']['sha256'],'test_binary_sha256':plan.artifacts['dms_test_elf']['sha256'],
        'service_test_sha256':plan.artifacts['current_elf']['sha256'],'original_windows_seconds':{'Go':420,'exec':450,'RC':600,'outer':700},
        'original_all_in_one700_executed':False,'original_nested600_setup_wrapper_executed':False,'whole_T080_passed':False}
    c.put(plan.private/'native-window-postconditions.json',data)
    return {'native_postconditions':plan.private_ref(plan.private/'native-window-postconditions.json'),
            'actual_native_test_completed':True,'whole_T080_passed':False}


def safe_failure_data(context):
    keys=['native_known_exit','native_actual_terminal','native_execution_ref','final_ledger',
          'go_result_ref','requires_specific_readonly_recovery','known_failure_kind']
    return {k:context[k] for k in keys if k in context}


def execute(plan,job,context):
    try:
        outcome=begin_native(plan,job,context)
        data=postconditions(plan,job,context,outcome)
    except BaseException as exc:
        if not context.get('native_command_intent') and not (plan.private/'go-executions.json').exists():
            # Actual native dispatch never started: final3 retains the already
            # completed original preconditions. No case pass or fake native row.
            context['final_ledger']=seal_final_ledger(plan,context['prefix'])
        status='UNKNOWN' if isinstance(exc,c.Unknown) or (job.started_child is not None and job.started_child.poll() is None) else 'INCOMPLETE' if isinstance(exc,c.Incomplete) else 'FAIL'
        job.finish(status,safe_failure_data(context),type(exc).__name__)
        return 2 if status=='UNKNOWN' else 1
    final=job.finish('HELD',data)
    return 0 if final['status']=='HELD' else 1


def main():
    entry=time.monotonic();os.umask(0o077)
    parser=argparse.ArgumentParser(description=__doc__);parser.add_argument('--plan',type=Path,required=True)
    args=parser.parse_args()
    c.require(FINAL_INPUTS_FROZEN is True and sys.platform=='linux','unfrozen/non-Linux native wrapper refused')
    plan=c.Plan(args.plan);context=preflight(plan)
    # No external preparation or certificate phase is hidden inside these windows.
    job=NativeWindow(plan,entry)
    raise SystemExit(execute(plan,job,context))


if __name__=='__main__':main()
