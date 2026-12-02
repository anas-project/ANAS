#!/usr/bin/env python3
"""Three one-shot original Go jobs. Never native700, final ledger, stop, export or retry."""
# CASE_DRAFT: historical native compatibility preparation; not a case PASS.
import sys
sys.dont_write_bytecode=True
from pathlib import Path
import argparse,hashlib,json,os,re,subprocess,time
FINAL_INPUTS_FROZEN=False
OWNER_INPUTS_SHA={'reviewed':'90a48b3b95da9f30d887fecdf112547222a1599beb21ebb8832f4e63eae87bff','runtime':'UNBOUND_FINAL39_RUNTIME_OWNER_INPUTS_SHA'}
p=Path(__file__).resolve().with_name('owner_inputs.py')
assert p.is_file() and not p.is_symlink() and hashlib.sha256(p.read_bytes()).hexdigest()==OWNER_INPUTS_SHA['runtime' if FINAL_INPUTS_FROZEN else 'reviewed']
import owner_inputs as o
w,c,t=o.w,o.c,o.t
PHASES=['old37','migrate39','pre-native39']
TAILS={'old37':4995,'migrate39':4765,'pre-native39':4695}
BUDGETS={'old37':1030,'migrate39':230,'pre-native39':70}


def birth_script(phase):
    c.require(phase in PHASES,'fixed birthphase')
    if phase=='pre-native39':return w.PRE_NATIVE_BIRTH_SCRIPT
    # Only the exact input phase/path and private output schema differ.
    return w.PRE_NATIVE_BIRTH_SCRIPT.replace('pre-native39',phase).replace('pre-native-birth',phase+'-birth')


def check_job(plan,phase,bound,require_success=True):
    folder=plan.private/'go-commands'/phase;path=folder/'execution.json'
    e=c.read(path);c.exact_keys(e,t.EXEC_FIELDS);argv,seconds=c.go_argv(plan,phase,bound['dms']['id'])
    c.require(e['schema']=='anas.mail-native-history-go-execution/v1' and e['purpose']==c.PURPOSE and e['run_id']==plan.run_id and e['plan_sha256']==plan.sha256 and e['phase']==phase and e['argv']==argv and e['original_timeout_seconds']==seconds and e['runtime_unknown'] is False and type(e['rc']) is int and e['rc'] in (0,1),'original known Go job identity')
    c.require(type(e['pid']) is int and e['pid']>1 and re.fullmatch('[1-9][0-9]*',e['start_ticks']) and c.ticks(e['pid'])!=int(e['start_ticks']),'original DockerCLI birth unavailable or alive')
    c.require(e['input_sha256']==c.digest(c.file_bytes(plan.private/'input.json')),'original input changed')
    intent=c.decode(t.host_reference(plan,e['intent'],folder/'intent.json'));c.exact_keys(intent,t.EXEC_INTENT_FIELDS)
    c.require(intent['schema']=='anas.mail-native-history-go-command-intent/v1','original job intent schema')
    for key in t.EXEC_INTENT_FIELDS-{'schema'}:c.require(intent[key]==e[key],'original intent/execution mismatch')
    raw=t.host_reference(plan,e['stdout_stderr'],folder/'stdout-stderr.bin')
    result_path=plan.private/(phase+'-result.json');intent_path=plan.private/(phase+'-intent.json')
    c.require(result_path.exists() and intent_path.exists(),'known command lacks paired original Go phase; inspect before cleanup')
    value=c.read(result_path);c.exact_keys(value,t.RESULT_FIELDS);gi=c.read(intent_path)
    c.exact_keys(gi,{'schema','purpose','run_id','phase','input_sha256','elf_sha256','pid','start_ticks','started_at'})
    c.require(gi['schema']=='anas.mail-native-history-phase-intent/v1','original Go intent schema')
    for key in set(gi)-{'schema'}:c.require(gi[key]==value[key],'original Go phase pair differs')
    role=next(x[1] for x in c.GO_PHASES if x[0]==phase)
    c.require(value['schema']=='anas.mail-native-history-phase-result/v1' and value['purpose']==c.PURPOSE and value['run_id']==plan.run_id and value['phase']==phase and value['input_sha256']==e['input_sha256'] and value['elf_sha256']==plan.artifacts[role]['sha256'],'original Go result identity')
    if value['status']=='UNKNOWN' or value['database_closed'] is not True:raise c.Unknown('original Go lifecycle not closed')
    c.require(value['status']==('PASS' if e['rc']==0 else 'FAIL') and type(value['operations']) is list and type(value['evidence']) is dict,'original Go rc/status or evidence shape')
    c.require(type(value['pid']) is int and value['pid']>1 and re.fullmatch('[1-9][0-9]*',value['start_ticks']),'actual Go process identity')
    c.require(t.stamp(e['started_at'])<=t.stamp(value['started_at'])<=t.stamp(value['finished_at'])<=t.stamp(e['finished_at']),'original sameguest command/result time')
    stops=value['source_stops'];c.require(type(stops) is list,'stop records list');names=[]
    for row in stops:
        c.exact_keys(row,{'name','cancel_requested','join_observed','returned_error','finished_at'})
        if row['cancel_requested'] is not True or row['join_observed'] is not True:raise c.Unknown('actual source join not confirmed')
        c.require(row['name'] in t.EXPECTED_STOPS[phase] and row['name'] not in names and type(row['returned_error']) is bool,'original stop shape/order')
        c.require(t.stamp(value['started_at'])<=t.stamp(row['finished_at'])<=t.stamp(value['finished_at']),'actual source join time');names.append(row['name'])
    c.require(names==[x for x in t.EXPECTED_STOPS[phase] if x in names],'original stop order')
    selector=next(x[2][1:-1] for x in c.GO_PHASES if x[0]==phase)
    if e['rc']==0:
        c.require(names==t.EXPECTED_STOPS[phase] and all(x['returned_error'] is False for x in stops),'complete successful precursor sourcejoins')
        w.raw_success(raw,[selector])
    else:
        top=re.findall(rb'(?m)^--- (PASS|FAIL|SKIP): '+re.escape(selector.encode())+rb' \([0-9.]+s\)$',raw)
        c.require(top==[b'FAIL'],'actual failing selectedtop missing or skipped')
        if require_success:raise c.KnownFailure('predecessor not successful; do not continue')
    return {'result':value,'result_ref':c.ref(result_path),'execution':e,'execution_ref':c.ref(path)}


def validate_predecessors(plan,phase,bound):
    prefix=PHASES[:PHASES.index(phase)];root=plan.private/'go-commands'
    names={q.name for q in root.iterdir()} if root.exists() else set()
    c.require(names==set(prefix),'unexpected/missing prior dispatch; no replay')
    c.require(not (plan.private/'go-executions.json').exists() and not (plan.private/'go-pre-native-executions.json').exists(),'final/prefix already sealed')
    for name in [*PHASES[PHASES.index(phase):],'native39']:
        c.require(not (plan.private/(name+'-intent.json')).exists() and not (plan.private/(name+'-result.json')).exists(),'future/original Go phase exists; no replay')
    for name in prefix:
        record=check_job(plan,name,bound)
        outcome=c.read(plan.private/'owner-producers'/name/'outcome.json')
        c.require(outcome['schema']=='anas.mail-native-history-owner-producer-outcome/v1' and outcome['run_id']==plan.run_id and outcome['operation']==name and outcome['status']=='COMPLETE' and outcome['runtime_unknown'] is False,'prior producer not complete')
        t.host_reference(plan,outcome['outputs']['execution'],plan.private/'go-commands'/name/'execution.json')
        t.host_reference(plan,outcome['outputs']['Go_result'],plan.private/(name+'-result.json'))
        c.read_ref(outcome['clock_ref'])
        validate_birth(plan,name,bound,record)
    return prefix


def validate_birth(plan,phase,bound,record):
    folder=plan.private/'go-commands'/phase/'birth';terminal,raw=t.command_terminal(plan,folder/'terminal.json')
    c.require(terminal['argv']==[str(plan.docker),'exec','-i',bound['dms']['id'],'python3','-'] and terminal['phase']==phase and terminal['kind']=='read' and terminal['rc']==0 and terminal['original_timeout_seconds']==15 and c.file_bytes(folder/'stdin.bin')==birth_script(phase).encode(),'exact readonly birth producer')
    value=c.decode(raw);result=record['result'];expected='anas.mail-native-history-'+('pre-native' if phase=='pre-native39' else phase)+'-birth/v1'
    c.exact_keys(value,{'schema','run_id','result_sha256','pid','expected_start_ticks','current_start_ticks','checked_at'})
    c.require(value['schema']==expected and value['run_id']==plan.run_id and value['result_sha256']==record['result_ref']['sha256'] and value['pid']==result['pid'] and value['expected_start_ticks']==result['start_ticks'] and re.fullmatch('[0-9]+',value['current_start_ticks']) and value['current_start_ticks']!=value['expected_start_ticks'],'actual old process birth remains or differs')
    c.require(t.stamp(result['finished_at'])<=t.stamp(value['checked_at'])<=t.stamp(terminal['finished_at'])<=time.time(),'actual birth wallclock order')
    return c.ref(folder/'terminal.json')

class Job:
    def __init__(self,plan,phase,bound,prep):
        self.plan=plan;self.phase=phase;self.bound=bound;self.prep=prep;self.seconds=BUDGETS[phase];self.tail=TAILS[phase]
        self.folder=c.mkdir(c.ensure_directory(plan.private/'go-commands')/phase);self.child=None;self.dispatch=None;self.command=None;self.transport_start=None;self.transport_end=None;self.reads=[];self.execution=None
        argv,timeout=c.go_argv(plan,phase,bound['dms']['id']);c.require(timeout==self.seconds,'unchanged original command timeout')
        self.argv=argv;self.intent={'schema':'anas.mail-native-history-go-command-intent/v1','purpose':c.PURPOSE,'run_id':plan.run_id,'plan_sha256':plan.sha256,'phase':phase,'input_sha256':c.digest(c.file_bytes(plan.private/'input.json')),'argv':argv,'original_timeout_seconds':timeout,'started_at':c.now()}
        c.put(self.folder/'intent.json',self.intent)
    def execute(self):
        self.prep.check();self.prep.finish()
        remaining=self.plan.deadline-time.time()
        if remaining<=self.seconds+self.tail:raise c.Incomplete('full original Go command+tail unavailable; intent preserved, no dispatch')
        c.require(o.clock_domain()==self.prep.domain,'same guest clock domain required')
        self.dispatch={'monotonic_ns':time.monotonic_ns(),'wall_at':c.now(),'phase_seconds':self.seconds,'remaining_scope_seconds':remaining,'tail_seconds':self.tail}
        self.end=self.dispatch['monotonic_ns']+self.seconds*1000000000
        self.dispatch['deadline_monotonic_ns']=self.end;c.put(self.folder/'dispatch.json',self.dispatch)
        raw_path=self.folder/'stdout-stderr.bin';fd=os.open(raw_path,os.O_WRONLY|os.O_CREAT|os.O_EXCL|os.O_NOFOLLOW,0o600)
        with os.fdopen(fd,'wb') as out:
            os.fchmod(out.fileno(),0o600)
            self.child=subprocess.Popen(self.argv,stdin=subprocess.DEVNULL,stdout=out,stderr=subprocess.STDOUT,cwd=self.plan.source,env={'PATH':'/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin','LANG':'C.UTF-8','TZ':'UTC'})
            pid=self.child.pid;birth=c.ticks(pid)
            c.put(self.folder/'started.json',{'pid':pid,'start_ticks':birth or 0,'birth_observed':birth is not None,'observed_at':c.now(),'monotonic_ns':time.monotonic_ns()})
            try:self.child.communicate(timeout=self.seconds)
            except subprocess.TimeoutExpired:
                c.put(self.folder/'unknown.json',{'status':'UNKNOWN','reason':'original-command-timeout','pid':pid,'start_ticks':birth or 0,'no_signal_or_replay':True,'observed_at':c.now()});raise c.Unknown('original Go command has no known terminal; no kill/replay')
            out.flush();os.fsync(out.fileno())
        ended=time.monotonic_ns();finished=c.now();rc=self.child.returncode;self.child=None
        self.command={'start_monotonic_ns':self.dispatch['monotonic_ns'],'end_monotonic_ns':ended,'elapsed_seconds':(ended-self.dispatch['monotonic_ns'])/1e9,'started_at':self.dispatch['wall_at'],'finished_at':finished,'rc':rc,'runtime_unknown':False,'pid':pid,'start_ticks':birth or 0}
        e={'schema':'anas.mail-native-history-go-execution/v1',**{k:v for k,v in self.intent.items() if k!='schema'},'finished_at':finished,'pid':pid,'start_ticks':str(birth or 0),'rc':rc,'runtime_unknown':False,'stdout_stderr':self.plan.private_ref(raw_path,limit=256<<20),'intent':c.ref(self.folder/'intent.json')}
        c.put(self.folder/'execution.json',e);self.execution=c.ref(self.folder/'execution.json')
        self.transport_start=ended;self.transport_end=min(self.end,ended+30000000000)
        if ended>self.end:raise c.Incomplete('known original command ended beyond phase; no extra transport')
        return rc
    def admit_tail(self,seconds):
        c.require(self.transport_start is not None and o.clock_domain()==self.prep.domain,'same original transport clock')
        if self.transport_end-time.monotonic_ns()<seconds*1000000000 or self.plan.deadline-time.time()<seconds+self.tail:raise c.Incomplete('full original readonly tail/seal does not fit remaining transport30; not started')
    def read(self,label,argv,stdin,timeout):
        c.require(label in ('birth','pg') and timeout==({'birth':15,'pg':10}[label]),'fixed readonly command')
        self.admit_tail(timeout);folder=c.mkdir(self.folder/label);sequence=len(self.reads)+1
        intent={'schema':'anas.mail-native-history-command-intent/v1','run_id':self.plan.run_id,'plan_sha256':self.plan.sha256,'phase':self.phase,'sequence':sequence,'argv':argv,'kind':'read','original_timeout_seconds':timeout,'started_at':c.now(),'stdin_present':True}
        c.put(folder/'intent.json',intent);c.write(folder/'stdin.bin',stdin.encode())
        output=folder/'stdout-stderr.bin';fd=os.open(output,os.O_WRONLY|os.O_CREAT|os.O_EXCL|os.O_NOFOLLOW,0o600)
        began=time.monotonic_ns()
        with os.fdopen(fd,'wb') as out:
            os.fchmod(out.fileno(),0o600);self.admit_tail(timeout);self.child=subprocess.Popen(argv,stdin=subprocess.PIPE,stdout=out,stderr=subprocess.STDOUT,cwd=self.plan.source,env={'PATH':'/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin','LANG':'C.UTF-8','TZ':'UTC'})
            pid=self.child.pid;birth=c.ticks(pid);c.put(folder/'started.json',{'pid':pid,'start_ticks':birth or 0,'observed_at':c.now()})
            try:self.child.communicate(input=stdin.encode(),timeout=timeout)
            except subprocess.TimeoutExpired:
                c.put(folder/'unknown.json',{'status':'UNKNOWN','reason':'original-read-timeout','pid':pid,'start_ticks':birth or 0,'no_signal_or_replay':True});raise c.Unknown('original readonly terminal unavailable; preserve child')
            out.flush();os.fsync(out.fileno())
        rc=self.child.returncode;self.child=None;ended=time.monotonic_ns()
        terminal={'schema':'anas.mail-native-history-command-terminal/v1','run_id':self.plan.run_id,'plan_sha256':self.plan.sha256,'phase':self.phase,'sequence':sequence,'argv':argv,'kind':'read','rc':rc,'pid':pid,'start_ticks':birth or 0,'finished_at':c.now(),'stdout_stderr':self.plan.private_ref(output),'original_timeout_seconds':timeout,'runtime_unknown':False}
        c.put(folder/'terminal.json',terminal);r=c.ref(folder/'terminal.json');self.reads.append({'label':label,'terminal':r,'start_monotonic_ns':began,'end_monotonic_ns':ended,'elapsed_seconds':(ended-began)/1e9})
        if ended>self.transport_end:raise c.Incomplete('known readonly ended after unchanged transport window')
        if rc:raise c.KnownFailure('original readonly command failed; no terminal claim')
        return r,c.file_bytes(output)
    def seal_clock(self,status):
        now_ns=time.monotonic_ns()
        transport=None if self.transport_start is None else {'started_monotonic_ns':self.transport_start,'deadline_monotonic_ns':self.transport_end,'aggregate_limit_seconds':30,'elapsed_seconds':(now_ns-self.transport_start)/1e9,'remaining_seconds':max(0,(self.transport_end-now_ns)/1e9),'original_phase_remaining_seconds':max(0,(self.end-now_ns)/1e9)}
        value={'schema':'anas.mail-native-history-Go-job-clock/v1','purpose':c.PURPOSE,'run_id':self.plan.run_id,'phase':self.phase,'clock_domain':self.prep.domain,'preparation':self.prep.finish(),'dispatch':self.dispatch,'actual_command':self.command,'readonly_commands':self.reads,'transport':transport,'status':status,'finished_at':c.now(),'monotonic_finished_ns':now_ns,'fixed60_not_renewed':True}
        c.put(self.prep.folder/'clock.json',value);return c.ref(self.prep.folder/'clock.json')


def finish_successful_phase(job,record):
    plan,phase,bound=job.plan,job.phase,job.bound
    br,_=job.read('birth',[str(plan.docker),'exec','-i',bound['dms']['id'],'python3','-'],birth_script(phase),15)
    validate_birth(plan,phase,bound,record)
    result=record['result'];outputs={'execution':record['execution_ref'],'Go_result':record['result_ref'],'birth':br}
    if phase=='old37':
        argv=[str(plan.docker),'exec','-i',bound['postgres']['id'],'sh','-c','export PGPASSWORD="$POSTGRES_PASSWORD"; exec psql -X -h 127.0.0.1 -U fixture_bootstrap -d postgres -v ON_ERROR_STOP=1 -qAt']
        pg,raw=job.read('pg',argv,c.PG_FENCE_SQL,10);value=c.decode(raw)
        c.exact_keys(value,{'database','role','active_clients','postmaster_started_at'})
        proof=c.read(plan.private/'foundation-proof.json')
        c.require(value['database']=='anas_mail_cold_1025' and value['role']=='anas_mail_model' and type(value['active_clients']) is int and value['active_clients']==0 and value['postmaster_started_at']==proof['database']['postmaster_started_at'],'actual samePG zero oldwriter clients required')
        outputs['PG_activity']=pg
    if phase in ('old37','pre-native39'):
        terminal={'schema':'anas.mail-native-history-'+('old' if phase=='old37' else 'pre-native')+'-terminal/v1','purpose':c.PURPOSE,'run_id':plan.run_id,'input_sha256':result['input_sha256'],'result_sha256':record['result_ref']['sha256'],'elf_sha256':result['elf_sha256'],'pid':result['pid'],'start_ticks':result['start_ticks'],'exit_code':0,'passed':1,'skipped':0,'process_absent':True,'checked_at':c.now(),'command_receipt_ref':plan.private_ref(plan.private/'go-commands'/phase/'execution.json'),'birth_check_ref':plan.private_ref(plan.private/'go-commands'/phase/'birth/terminal.json')}
        if phase=='old37':terminal.update(pg_clients_zero=True,pg_activity_ref=plan.private_ref(plan.private/'go-commands/old37/pg/terminal.json'))
        job.admit_tail(0);path=plan.private/(phase+'-terminal.json');c.put(path,terminal);outputs['terminal']=c.ref(path)
    if phase=='pre-native39':
        w.check_fresh(result)
        entries=[check_job(plan,p,bound)['execution_ref'] for p in PHASES]
        job.admit_tail(0);path=plan.private/'go-pre-native-executions.json';c.put(path,{'schema':'anas.mail-native-history-go-executions/v1','purpose':c.PURPOSE,'run_id':plan.run_id,'plan_sha256':plan.sha256,'executions':entries});outputs['prefix']=c.ref(path)
        # Validate the exact newly produced handoff using frozen wrapper checks; no remote read.
        _,records,_=w.prefix_records(plan,bound);w.pre_native_terminal(plan,bound,records)
    job.admit_tail(0);return outputs


def run_go_phase(plan_path,binding_path,phase,preparation_account_ref):
    c.require(phase in PHASES,'no native phase or arbitrary job')
    b,a,case,private,prep=o.start(binding_path,preparation_account_ref,phase);job=None;outputs={}
    try:
        plan=c.Plan(plan_path);o.validate_plan_binding(plan,b,a)
        states=t.foundation_states(plan);c.require([x['phase'] for x in states]==['dms','postgres-roundcube','historical-certificates'] and all(x['status']=='HELD' for x in states),'complete actual foundation prior toGo')
        bound=t.resources(plan,states);c.require(set(bound)=={'dms','postgres','roundcube','network'},'actual owned resources')
        outcome=c.read(private/'owner-producers/input/outcome.json');c.require(outcome['status']=='COMPLETE' and outcome['run_id']==plan.run_id,'original input not fully sealed');t.host_reference(plan,outcome['outputs']['input'],private/'input.json')
        validate_predecessors(plan,phase,bound);prep.check();job=Job(plan,phase,bound,prep)
        rc=job.execute();outputs['execution']=job.execution
        record=check_job(plan,phase,bound,require_success=False);outputs['Go_result']=record['result_ref']
        if rc:raise c.KnownFailure('original Go precursor failed; no successful prefix')
        outputs=finish_successful_phase(job,record);clock=job.seal_clock('COMPLETE')
        return prep.outcome('COMPLETE',outputs,clock)
    except BaseException as e:
        status='UNKNOWN' if isinstance(e,c.Unknown) or (job is not None and job.child is not None and job.child.poll() is None) else 'INCOMPLETE' if isinstance(e,c.Incomplete) else 'FAIL'
        if job is not None and job.execution is not None:outputs['execution']=job.execution
        clock=job.seal_clock(status) if job is not None else None
        return prep.outcome(status,outputs,clock,type(e).__name__)


def main():
    os.umask(0o077);p=argparse.ArgumentParser(description=__doc__);p.add_argument('--plan',type=Path,required=True);p.add_argument('--binding',type=Path,required=True);p.add_argument('--account',type=Path,required=True);p.add_argument('--phase',choices=PHASES,required=True);args=p.parse_args()
    c.require(FINAL_INPUTS_FROZEN is True and sys.platform=='linux','unfrozen/nonLinux Go producer refused')
    result=run_go_phase(args.plan,args.binding,args.phase,c.ref(args.account));print(json.dumps({'operation':result['operation'],'status':result['status'],'runtime_unknown':result['runtime_unknown']}));raise SystemExit(0 if result['status']=='COMPLETE' else 2 if result['runtime_unknown'] else 1)
if __name__=='__main__':main()
