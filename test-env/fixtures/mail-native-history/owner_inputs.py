#!/usr/bin/env python3
"""Private plan/input producer. No discovery, network, launcher or default product fallback."""
# CASE_DRAFT: historical native compatibility preparation; not a case PASS.
import sys
sys.dont_write_bytecode=True
from pathlib import Path
import argparse,hashlib,json,os,re,time
FINAL_INPUTS_FROZEN=False
EXPECTED_FINAL_INPUTS_SHA256='UNBOUND_ROOT_REVIEWED_FINAL39_INPUTS'
WRAPPER_SHA={'reviewed':'b7054cb96ce83623e1cb3fba860469d137bccb11033a2445e393ce6d18f68632','runtime':'658b0f0e000ce3bd2e8bc92f2c6a850f9c0c9e8e31a512db3c45f261885c7d6e'}
p=Path(__file__).resolve().with_name('native_run.py')
assert p.is_file() and not p.is_symlink() and hashlib.sha256(p.read_bytes()).hexdigest()==WRAPPER_SHA['runtime' if FINAL_INPUTS_FROZEN else 'reviewed']
import native_run as w
c,f,t=w.c,w.f,w.t
OLD_BUILD={'source_manifest':{'sha256':'2963651d25422bc22fbae1450057817fe4623ed9d634bcbb4859eda56ec51bd3','bytes':283332},
 'selected_manifest':{'sha256':'2ffb6d2add6414448eb40edf382c05289355cc444ea9383ba1a7d096035ce45a','bytes':676154},
 'elf':{'sha256':'c917c4fae8f0c65c2bea68203afd8c40176ab6d1aafcbd9105f03a20f651f896','bytes':35526653}}
SCOPE_BASE=Path('/var/lib')
OPERATIONS={'plan':'stage180','input':'stage180','old37':'bookkeeping100','migrate39':'bookkeeping100','pre-native39':'bookkeeping100'}
LIMITS={'stage180':180,'bookkeeping100':100}

def clock_domain():
    value=Path('/proc/sys/kernel/random/boot_id').read_text().strip()
    c.uuid_value(value);return value

def exact_ref(value):
    c.exact_keys(value,{'path','sha256','bytes'})
    c.require(type(value['sha256']) is str and re.fullmatch('[a-f0-9]{64}',value['sha256']) and type(value['bytes']) is int and value['bytes']>=0,'strict artifact digest/size')
    return value

def private_json(value,private):
    exact_ref(value);path=c.canonical(value['path'])
    c.require(path.is_relative_to(private),'raw parent proof outside actual private scope')
    return c.decode(c.read_ref(value,limit=32<<20))

def validate_binding(path):
    path=c.canonical(path);v=c.read(path)
    c.exact_keys(v,{'schema','purpose','run_id','scope','case_root','fixture_parent','source_root','docker','history','hard_deadline_unix','approved_inputs','ready','owner_context','bootstrap','design_ref'})
    c.require(v['schema']=='anas.mail-native-history-owner-binding/v1' and v['purpose']==c.PURPOSE and re.fullmatch('[a-f0-9]{32}',v['run_id']),'binding identity')
    c.exact_keys(v['scope'],{'id','vm_id','guest_root'});sid=v['scope']['id']
    c.require(re.fullmatch('[a-f0-9]{12}',sid) and v['scope']['vm_id']=='anas-mail-lab-'+sid,'real scope VM identity')
    guest=c.directory(v['scope']['guest_root']);case=c.directory(v['case_root']);private=c.directory(case/'private')
    c.require(guest==SCOPE_BASE/('anas-mail-go-test-'+sid) and case==guest/'native-history/r1' and path==private/'owner-binding.json','actual fixed scope paths')
    c.require(c.canonical(v['fixture_parent'])==case/('anas-mail-runtime-test-'+sid),'fixture parent identity')
    c.require(type(v['hard_deadline_unix']) in (int,float) and 0<v['hard_deadline_unix']-time.time()<=14400,'actual independent scope deadline')
    c.require(re.fullmatch('[a-f0-9]{64}',EXPECTED_FINAL_INPUTS_SHA256 or '') and v['approved_inputs']['sha256']==EXPECTED_FINAL_INPUTS_SHA256,'no final39 root-approved input pin; refuse')
    approved=private_json(v['approved_inputs'],private)
    c.exact_keys(approved,{'schema','purpose','normal_schema_version','normal_product_hashes','normal_products_manifest','normal_build_review','public_files','builds','DMS_test'})
    c.require(approved['schema']=='anas.mail-native-history-final-inputs/v1' and approved['purpose']==c.PURPOSE and type(approved['normal_schema_version']) is int and approved['normal_schema_version']==39,'final normal schema39 required')
    hashes=approved['normal_product_hashes'];c.exact_keys(hashes,{'core','mail','dms','anasd','cloudrelay','bundle'})
    c.require(all(type(x) is str and re.fullmatch('[a-f0-9]{64}',x) for x in hashes.values()),'complete normal product pins')
    for key in ['normal_products_manifest','normal_build_review']:
        c.require(type(private_json(approved[key],private)) is dict,'original reviewed normal build input required')
    c.exact_keys(approved['builds'],{'old37','current39'})
    for name,build in approved['builds'].items():
        c.exact_keys(build,{'source_manifest','selected_manifest','elf'})
        for row in build.values():
            c.exact_keys(row,{'sha256','bytes'});c.require(re.fullmatch('[a-f0-9]{64}',row['sha256']) and type(row['bytes']) is int and row['bytes']>0,'build digest/size')
    c.require(approved['builds']['old37']==OLD_BUILD,'immutable genuine37 build cannot drift')
    c.exact_keys(approved['DMS_test'],{'sha256','bytes'})
    ready=private_json(v['ready'],private);ctx=private_json(v['owner_context'],private);boot=private_json(v['bootstrap'],private)
    c.require(ready['phase']=='ready' and ready['lab']['identity']==v['scope']['vm_id'] and ready['hold_until_unix']==v['hard_deadline_unix'],'actual owner ready mismatch')
    c.require(ctx['schema']=='anas.mail-runtime-owner-context/v1' and ctx['vm_id']==v['scope']['vm_id'] and ctx['scope']==str(guest) and ctx['hard_deadline_unix']==v['hard_deadline_unix'],'same actual runtime context')
    for role,key in [('core','core_sha256'),('mail','mail_sha256'),('dms','dms_sha256'),('anasd','anasd_sha256'),('cloudrelay','cloudrelay_sha256')]:
        c.require(ctx[key]==hashes[role],'bootstrap normal products differ from final39')
    c.require(boot['schema']=='anas.mail-fresh-LLNG-bootstrap/v1' and boot['passed'] is True and boot['vm_id']==v['scope']['vm_id'] and boot['fresh_private_runtime'] is True and boot['old_private_state_reused'] is False and boot['normal_Core_bootstrap'] is True and boot['actual_DMS_ELF_verified'] is True and boot['actual_Mail_ELF_verified'] is True and boot['remote_outcome_unconfirmed'] is False,'known original normal bootstrap required')
    c.require(v['design_ref']['sha256']==c.DESIGN_BUDGET_SHA,'canonical budget pin');private_json(v['design_ref'],private)
    c.exact_keys(v['history'],{'owner_anchor','prefix_source_id','vps_source_id'})
    for x in v['history'].values():c.uuid_value(x)
    c.require(v['history']['prefix_source_id']!=v['history']['vps_source_id'],'distinct original source identity')
    return v,approved,case,private

class Preparation:
    def __init__(self,binding,private,account_ref,operation,start_ns,started_at):
        c.require(operation in OPERATIONS,'producer operation')
        self.binding=binding;self.private=private;self.operation=operation;self.start=start_ns;self.started_at=started_at
        self.domain=clock_domain();self.account_ref=exact_ref(account_ref);self.account=private_json(account_ref,private)
        a=self.account;c.exact_keys(a,{'schema','purpose','run_id','clock_domain','allocation','limit_seconds','used_seconds','receipts'})
        self.allocation=OPERATIONS[operation];self.limit=LIMITS[self.allocation]
        c.require(a['schema']=='anas.mail-native-history-preparation-account/v1' and a['purpose']==c.PURPOSE and a['run_id']==binding['run_id'] and a['clock_domain']==self.domain and a['allocation']==self.allocation and a['limit_seconds']==self.limit,'same guest original preparation allocation')
        c.require(type(a['receipts']) is list and len(a['receipts'])<=1000 and type(a['used_seconds']) in (int,float),'account shape')
        total=0.0;last=0;seen=set()
        for index,rr in enumerate(a['receipts']):
            record=private_json(rr,private);key=rr['sha256'];c.require(key not in seen,'duplicate accounting receipt');seen.add(key)
            c.require(record['schema']=='anas.mail-native-history-preparation-receipt/v1' and record['purpose']==c.PURPOSE and record['run_id']==binding['run_id'] and record['clock_domain']==self.domain and record['allocation']==self.allocation,'account receipt identity')
            first,final=record['start_monotonic_ns'],record['end_monotonic_ns']
            c.require(type(first) is int and type(final) is int and last<=first<=final<=self.start,'original same-clock accounting order')
            elapsed=(final-first)/1e9;c.require(abs(elapsed-record['elapsed_seconds'])<1e-8,'account elapsed mismatch')
            c.require(abs(record['used_before_seconds']-total)<1e-8 and abs(record['used_after_seconds']-(total+elapsed))<1e-8 and record['within_original_allocation'] is True,'original cumulative preparation receipt differs')
            upstream=private_json(record['upstream_account'],private)
            c.exact_keys(upstream,set(a))
            for field in ['schema','purpose','run_id','clock_domain','allocation','limit_seconds']:c.require(upstream[field]==a[field],'upstream preparation allocation differs')
            c.require(upstream['receipts']==a['receipts'][:index] and abs(upstream['used_seconds']-total)<1e-8,'account omitted or replaced original prefix')
            total+=elapsed;last=final
        for prior,allocation in OPERATIONS.items():
            folder=private/'owner-producers'/prior
            if allocation==self.allocation and folder.exists():
                directory=c.directory(folder);receipt=directory/'preparation.json'
                c.require(receipt.exists() and c.ref(receipt) in a['receipts'],'previous producer preparation omitted or unclosed; no reset')
        c.require(abs(total-a['used_seconds'])<1e-8 and 0<=total<self.limit,'account cannot reset or exceed original window')
        self.used=total;self.folder=c.mkdir(c.ensure_directory(private/'owner-producers')/operation);self.sealed=None
        c.put(self.folder/'preparation-intent.json',{'schema':'anas.mail-native-history-preparation-intent/v1','purpose':c.PURPOSE,'run_id':binding['run_id'],'operation':operation,'clock_domain':self.domain,'allocation':self.allocation,'start_monotonic_ns':self.start,'started_at':self.started_at,'upstream_account':account_ref})
    def check(self):
        c.require(clock_domain()==self.domain,'guest monotonic clock domain changed')
        if self.used+(time.monotonic_ns()-self.start)/1e9>self.limit:raise c.Incomplete('original stage/bookkeeping exhausted; no new action')
    def finish(self):
        if self.sealed is not None:return self.sealed
        end=time.monotonic_ns();elapsed=(end-self.start)/1e9
        value={'schema':'anas.mail-native-history-preparation-receipt/v1','purpose':c.PURPOSE,'run_id':self.binding['run_id'],'operation':self.operation,'clock_domain':self.domain,'allocation':self.allocation,'start_monotonic_ns':self.start,'end_monotonic_ns':end,'elapsed_seconds':elapsed,'started_at':self.started_at,'finished_at':c.now(),'upstream_account':self.account_ref,'used_before_seconds':self.used,'used_after_seconds':self.used+elapsed,'within_original_allocation':self.used+elapsed<=self.limit}
        c.put(self.folder/'preparation.json',value);self.sealed=c.ref(self.folder/'preparation.json');return self.sealed
    def outcome(self,status,outputs=None,clock_ref=None,error_type=''):
        prep=self.finish()
        if c.decode(c.read_ref(prep))['within_original_allocation'] is not True and status=='COMPLETE':status='INCOMPLETE'
        value={'schema':'anas.mail-native-history-owner-producer-outcome/v1','purpose':c.PURPOSE,'run_id':self.binding['run_id'],'operation':self.operation,'status':status,'runtime_unknown':status=='UNKNOWN','owner_inspection_required':status!='COMPLETE','outputs':outputs or {},'preparation':prep,'clock_ref':clock_ref,'error_type':error_type}
        c.put(self.folder/'outcome.json',value);return value

def start(binding_path,account_ref,operation):
    mono=time.monotonic_ns();wall=c.now();binding,approved,case,private=validate_binding(binding_path)
    return binding,approved,case,private,Preparation(binding,private,account_ref,operation,mono,wall)

def validated_artifacts(binding,approved,private):
    source=c.directory(binding['source_root']);case=private.parent
    c.require(source.is_relative_to(c.canonical(binding['scope']['guest_root'])) and not source.is_relative_to(case),'public staged source scope')
    rows=approved['public_files'];c.require(type(rows) is list and 0<len(rows)<=10000,'complete public source list')
    expected={}
    for r in rows:
        c.exact_keys(r,{'path','sha256','bytes','mode'});rel=Path(r['path']);c.require(not rel.is_absolute() and '..' not in rel.parts and rel.as_posix()==r['path'] and r['path'] not in expected,'public relative unique path')
        c.require(r['mode'] in (0o600,0o644,0o700,0o755),'public mode')
        raw=c.file_bytes(source/rel,r['mode'],256<<20);c.require(c.digest(raw)==r['sha256'] and len(raw)==r['bytes'],'actual staged public byte differs');expected[r['path']]=r
    actual=set()
    for q in source.rglob('*'):
        c.require(not q.is_symlink(),'source symlink')
        if q.is_file():actual.add(q.relative_to(source).as_posix())
        else:c.require(q.is_dir(),'source nonregular')
    c.require(actual==set(expected),'complete public input set')
    result=[]
    for name,which in [('old','old37'),('current','current39')]:
        for key in ['source_manifest','selected_manifest','elf']:
            role=name+'_'+key;path=case/c.BUILD_PATHS[role];want=approved['builds'][which][key]
            raw=c.file_bytes(path,0o700 if key=='elf' else 0o600,256<<20)
            c.require(c.digest(raw)==want['sha256'] and len(raw)==want['bytes'],'exact build input differs')
            result.append({'role':role,**c.ref(path,0o700 if key=='elf' else 0o600,256<<20)})
    for role,name in [('dms_elf','anas-mail-dms'),('dms_test_elf','mail-dms.test')]:
        path=source/'test-artifacts'/name;row=expected['test-artifacts/'+name]
        c.require(row['sha256']==(approved['normal_product_hashes']['dms'] if role=='dms_elf' else approved['DMS_test']['sha256']),'DMS finalnormal/test binding')
        if role=='dms_test_elf':c.require(row['bytes']==approved['DMS_test']['bytes'],'DMS test size')
        result.append({'role':role,**c.ref(path,0o700,256<<20)})
    return source,rows,result

def create_plan(binding_path,preparation_account_ref):
    b,a,case,private,prep=start(binding_path,preparation_account_ref,'plan')
    try:
        source,rows,artifacts=validated_artifacts(b,a,private);prep.check()
        inventory=case/c.BUILD_PATHS['source_inventory'];c.put(inventory,{'schema':'anas.mail-native-history-public-source-inventory/v1','source_root':str(source),'files':rows})
        artifacts.append({'role':'source_inventory',**c.ref(inventory,limit=16<<20)})
        value={k:b[k] for k in ['purpose','run_id','scope','case_root','fixture_parent','source_root','docker','history','design_ref','hard_deadline_unix']}
        value.update(schema='anas.mail-native-history-foundation-plan/v1',artifacts=artifacts);prep.check()
        path=private/'foundation-plan.json';c.put(path,value);c.Plan(path);prep.check()
        return prep.outcome('COMPLETE',{'plan':c.ref(path),'public_source_inventory':c.ref(inventory,limit=16<<20)})
    except BaseException as e:return prep.outcome('INCOMPLETE' if isinstance(e,c.Incomplete) else 'FAIL',error_type=type(e).__name__)

def validate_plan_binding(plan,binding,approved):
    for key in ['purpose','run_id','scope','case_root','fixture_parent','source_root','docker','history','design_ref','hard_deadline_unix']:
        c.require(plan.value[key]==binding[key],'original plan/binding field drift')
    inventory=c.decode(c.read_ref(plan.artifacts['source_inventory'],limit=16<<20))
    c.require(inventory['files']==approved['public_files'],'original root-approved public input set differs')
    for name,which in [('old','old37'),('current','current39')]:
        for key in ['source_manifest','selected_manifest','elf']:
            actual=plan.artifacts[name+'_'+key];want=approved['builds'][which][key]
            c.require(actual['sha256']==want['sha256'] and actual['bytes']==want['bytes'],'plan original build pin differs')
    c.require(plan.artifacts['dms_elf']['sha256']==approved['normal_product_hashes']['dms'] and plan.artifacts['dms_test_elf']['sha256']==approved['DMS_test']['sha256'] and plan.artifacts['dms_test_elf']['bytes']==approved['DMS_test']['bytes'],'plan finalDMS/test differs')

def seal_input(plan_path,binding_path,preparation_account_ref):
    b,a,case,private,prep=start(binding_path,preparation_account_ref,'input')
    try:
        plan=c.Plan(plan_path);validate_plan_binding(plan,b,a)
        states=t.foundation_states(plan);c.require([x['phase'] for x in states]==['dms','postgres-roundcube','historical-certificates'] and all(x['status']=='HELD' for x in states),'actual three HELD foundation phases')
        resources=t.resources(plan,states);c.require(set(resources)=={'dms','postgres','roundcube','network'},'complete confirmed actual resources')
        proof_path=private/'foundation-proof.json';proof_raw=t.host_reference(plan,states[-1]['data']['foundation_proof'],proof_path);proof=c.decode(proof_raw)
        c.require(proof['schema']=='anas.mail-native-history-foundation-proof/v1' and proof['purpose']==c.PURPOSE and proof['run_id']==plan.run_id and proof['plan_sha256']==plan.sha256,'actual foundation proof')
        for role in ['dms','postgres','roundcube']:c.require(proof['containers'][role]['id']==resources[role]['id'],'actual resource proof mismatch')
        c.require(proof['database']['database']=='anas_mail_cold_1025' and proof['database']['role']=='anas_mail_model' and proof['database']['fresh_empty'] is True and proof['database']['model_role_nonprivileged'] is True,'actual fresh PG proof')
        required={'store_config':'/input/roundcube-store.json','native_config':'/input/roundcube-native.json','dms_config':'/input/dms.json','dms_native_config':'/input/native.json','dms_certificate':'/input/cert.pem','dms_key':'/input/key.pem','prefix_runtime':'/native-history/private/prefix-runtime.json','vps_runtime':'/native-history/private/vps-runtime.json','source_certificate':'/native-history/private/source-tls/cert.pem','source_key':'/native-history/private/source-tls/key.pem','notify_certificate':'/native-history/private/notify-tls/cert.pem','notify_key':'/native-history/private/notify-tls/key.pem'}
        files=proof['files'];c.require(type(files) is list and len(files)==12,'exact12actual refs');seen=set()
        for row in files:
            c.exact_keys(row,{'role','path','sha256','bytes'});role=row['role'];c.require(role in required and role not in seen and row['path']==required[role],'original privatefile role/path');seen.add(role)
            t.host_reference(plan,{k:row[k] for k in ['path','sha256','bytes']},plan.host_path(row['path']))
        # The Go input preserves original references, not a copy of credential values.
        builds={}
        for prefix in ['old','current']:
            builds[prefix]={key:plan.private_ref(case/c.BUILD_PATHS[prefix+'_'+key],0o700 if key=='elf' else 0o600,256<<20) for key in ['source_manifest','selected_manifest','elf']}
        value={'schema':'anas.mail-native-history-input/v1','purpose':c.PURPOSE,'run_id':plan.run_id,'scope_id':b['scope']['id'],'vm_id':b['scope']['vm_id'],'guest_case_root':str(case),'hard_deadline_unix':plan.deadline,**b['history'],'foundation':plan.private_ref(proof_path),'old_build':builds['old'],'current_build':builds['current'],'files':files}
        prep.check();path=private/'input.json';c.put(path,value);return prep.outcome('COMPLETE',{'input':c.ref(path)})
    except BaseException as e:return prep.outcome('UNKNOWN' if isinstance(e,c.Unknown) else 'INCOMPLETE' if isinstance(e,c.Incomplete) else 'FAIL',error_type=type(e).__name__)

def main():
    os.umask(0o077);p=argparse.ArgumentParser(description=__doc__);p.add_argument('--binding',type=Path,required=True);p.add_argument('--account',type=Path,required=True);p.add_argument('--action',choices=['plan','input'],required=True);p.add_argument('--plan',type=Path)
    args=p.parse_args();c.require(FINAL_INPUTS_FROZEN is True and sys.platform=='linux','unfrozen/nonLinux inputproducer refused')
    account=c.ref(args.account);result=create_plan(args.binding,account) if args.action=='plan' else seal_input(args.plan,args.binding,account)
    print(json.dumps({'operation':result['operation'],'status':result['status'],'runtime_unknown':result['runtime_unknown']}));raise SystemExit(0 if result['status']=='COMPLETE' else 2 if result['runtime_unknown'] else 1)
if __name__=='__main__':main()
