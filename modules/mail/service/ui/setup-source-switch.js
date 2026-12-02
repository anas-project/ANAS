'use strict';
// Rendering a recorded action is not authority. Every new request is explicit,
// checks the original view again, and is reauthorized by the server.
const $=id=>document.getElementById(id),base='/api/ingress/switch';
const operationPattern=/^verify-[a-f0-9]{32}$/,uuidPattern=/^[a-f0-9]{8}(?:-[a-f0-9]{4}){3}-[a-f0-9]{12}$/;
const actions=['target-local','destination','close-old-public','target-public','verify-public','close-old-local'];
const viewKeys='operation_id version from_source_id from_generation target_source_id target_generation original_actor state reason requires_revalidation created_at updated_at checked_at children'.split(' ');
const childKeys='address mailbox_id state reason updated_at completed_at allowed_actions steps'.split(' ');
const stepKeys='operation_id step_id action actor state reason started_at finished_at readbacks'.split(' ');
const readbackKeys='readback_id request_version actor state reason started_at finished_at advanced_child'.split(' ');
const operationStates=['pending','complete','blocked'];
const childStates=['pending','target-local-confirmed','destination-confirmed','old-public-closed','target-public-confirmed','public-path-confirmed','complete','conflict'];
const stepStates=['prepared','issued','observed','failed','unknown'];
const reasonGroups={
  reasonPending:['explicit-switch-pending','target-local-pending','destination-pending','old-public-close-pending','target-public-pending','public-path-pending','old-local-close-pending','step-prepared','external-outcome-pending','readback-pending'],
  reasonObserved:['target-local-confirmed','destination-confirmed','old-public-closed','target-public-confirmed','public-path-confirmed','switch-complete','step-observed','original-outcome-observed'],
  reasonSource:['source-changed'],reasonClaim:['claim-changed'],reasonConfig:['configuration-changed'],reasonProof:['publication-unavailable','legacy-provenance-unverified'],reasonAuthority:['authorization-changed'],reasonRestart:['postgres-restarted'],reasonExpired:['step-expired','readback-expired'],reasonConflict:['external-conflict'],reasonUnavailable:['external-unavailable','observation-unavailable',''],reasonUnknown:['original-outcome-unknown'],reasonHistory:['history-only']
};
const safeReasons=new Set(Object.values(reasonGroups).flat());
let language='en',generation=0,busy=false,closed=false,message='unavailable';
let sources=[],history=[],view=null,viewAnchor=null,lastStep='',lastPending=null;
const controllers=new Set(),sent=new Map(),startedTuples=new Map(),seenViews=new Map();
const record=x=>!!x&&typeof x==='object'&&!Array.isArray(x);
const exact=(x,keys)=>record(x)&&Object.keys(x).length===keys.length&&keys.every(k=>Object.hasOwn(x,k));
const positive=x=>Number.isSafeInteger(x)&&x>0&&x<Number.MAX_SAFE_INTEGER;
const date=x=>typeof x==='string'&&/^\d{4}-\d\d-\d\dT\d\d:\d\d:\d\d(?:\.\d{1,9})?(?:Z|[+-]\d\d:\d\d)$/.test(x)&&Number.isFinite(Date.parse(x));
const address=x=>typeof x==='string'&&x.length>=3&&x.length<=254&&x===x.toLowerCase()&&/^[^\s@<>\u0000]+@[^\s@<>\u0000]+$/.test(x);
const text=(tag,value)=>{const element=document.createElement(tag);element.textContent=value;return element;};
const w=(key,args={})=>{let value=(sourceSwitchWords[language]||sourceSwitchWords.en)[key]||sourceSwitchWords.en[key]||sourceSwitchWords.en.unavailable;for(const[k,v]of Object.entries(args))value=value.replaceAll('{'+k+'}',String(v));return value;};
const stamp=value=>date(value)?new Date(value).toLocaleString(language):w('notObserved');
const reason=value=>w(Object.entries(reasonGroups).find(([,values])=>values.includes(value))?.[0]||'reasonUnavailable');
const operation=()=>$('operation').value.trim();
const child=()=>view?.children.find(row=>row.address===$('child-address').value)||null;
const pairKey=s=>JSON.stringify([s.from_source_id,s.from_generation,s.target_source_id,s.target_generation,s.addresses]);
const anchor=v=>JSON.stringify([v.operation_id,v.from_source_id,v.from_generation,v.target_source_id,v.target_generation,v.original_actor,v.created_at,v.children.map(c=>[c.address,c.mailbox_id]).sort((a,b)=>a[0].localeCompare(b[0]))]);
const normalized=v=>JSON.stringify({...v,checked_at:null,children:v.children.map(c=>({...c,steps:c.steps.map(s=>({...s})).sort((a,b)=>a.step_id.localeCompare(b.step_id))})).sort((a,b)=>a.address.localeCompare(b.address))});
function newID(){const bytes=new Uint8Array(16);crypto.getRandomValues(bytes);const result='verify-'+Array.from(bytes,x=>x.toString(16).padStart(2,'0')).join('');bytes.fill(0);return result;}
function sourceRows(reply){
  if(!record(reply)||!Array.isArray(reply.sources)||reply.sources.length>8)throw Error('invalid');
  const output=[],ids=new Set();
  for(const row of reply.sources){
    if(!record(row)||!uuidPattern.test(row.id)||!uuidPattern.test(row.generation)||ids.has(row.id)||!['worker-r2','cloud-relay'].includes(row.provider)||!['active','draining'].includes(row.mode)||!Array.isArray(row.domains)||!row.domains.length||row.domains.length>100||new Set(row.domains).size!==row.domains.length||row.domains.some(d=>typeof d!=='string'||d.length>253||d!==d.toLowerCase()||!/^[a-z0-9](?:[a-z0-9.-]*[a-z0-9])?$/.test(d)))throw Error('invalid');
    ids.add(row.id);output.push({id:row.id,generation:row.generation,provider:row.provider,mode:row.mode,domains:row.domains.slice().sort()});
  }
  return output;
}
function selection(){
  const from=sources.find(s=>s.id===$('from-source').value&&s.mode==='draining'),target=sources.find(s=>s.id===$('target-source').value&&s.mode==='active');
  const input=$('addresses').value.trim(),addresses=input?input.split(/\r?\n/).map(s=>s.trim()):[];
  if(!from||!target||from.id===target.id||!addresses.length||addresses.length>5000||new Set(addresses).size!==addresses.length||addresses.some(a=>!address(a)||!from.domains.includes(a.split('@')[1])||!target.domains.includes(a.split('@')[1])))return null;
  return {from_source_id:from.id,from_generation:from.generation,target_source_id:target.id,target_generation:target.generation,addresses:addresses.slice().sort()};
}
function validView(v,expected){
  if(!exact(v,viewKeys)||v.operation_id!==expected||!operationPattern.test(v.operation_id)||!positive(v.version)||!['from_source_id','from_generation','target_source_id','target_generation','original_actor'].every(k=>uuidPattern.test(v[k]))||v.from_source_id===v.target_source_id||!operationStates.includes(v.state)||typeof v.requires_revalidation!=='boolean'||typeof v.reason!=='string'||v.reason.length>80||!['created_at','updated_at','checked_at'].every(k=>date(v[k]))||Date.parse(v.created_at)>Date.parse(v.updated_at)||Date.parse(v.updated_at)>Date.parse(v.checked_at)||!Array.isArray(v.children)||!v.children.length||v.children.length>5000)return false;
  const addresses=new Set(),stepIDs=new Set(),operationIDs=new Set();let total=0;
  for(const c of v.children){
    if(!exact(c,childKeys)||!address(c.address)||addresses.has(c.address)||!uuidPattern.test(c.mailbox_id)||!childStates.includes(c.state)||typeof c.reason!=='string'||c.reason.length>80||!date(c.updated_at)||Date.parse(c.updated_at)>Date.parse(v.checked_at)||!(c.completed_at===null||date(c.completed_at))||(c.state==='complete')!==(c.completed_at!==null)||!Array.isArray(c.allowed_actions)||c.allowed_actions.length>1||c.allowed_actions.some(a=>![...actions,'reconcile'].includes(a))||!Array.isArray(c.steps)||c.steps.length>1000)return false;
    addresses.add(c.address);let unresolved=0;
    for(const s of c.steps){
      if(++total>20000||!exact(s,stepKeys)||!operationPattern.test(s.operation_id)||operationIDs.has(s.operation_id)||!uuidPattern.test(s.step_id)||stepIDs.has(s.step_id)||!uuidPattern.test(s.actor)||!actions.includes(s.action)||!stepStates.includes(s.state)||typeof s.reason!=='string'||s.reason.length>80||!date(s.started_at)||!(s.finished_at===null||date(s.finished_at))||s.finished_at&&Date.parse(s.finished_at)<Date.parse(s.started_at)||!Array.isArray(s.readbacks)||s.readbacks.length>1000)return false;
      const readbackIDs=new Set();
      for(const r of s.readbacks){
        if(++total>20000||!exact(r,readbackKeys)||!uuidPattern.test(r.readback_id)||readbackIDs.has(r.readback_id)||!positive(r.request_version)||r.request_version>v.version||!uuidPattern.test(r.actor)||!['reading','observed','history-only','failed'].includes(r.state)||typeof r.reason!=='string'||r.reason.length>80||typeof r.advanced_child!=='boolean'||r.advanced_child&&r.state!=='observed'||!date(r.started_at)||!(r.finished_at===null||date(r.finished_at))||r.finished_at&&Date.parse(r.finished_at)<Date.parse(r.started_at))return false;
        readbackIDs.add(r.readback_id);
      }
      if(['issued','unknown'].includes(s.state))unresolved++;stepIDs.add(s.step_id);operationIDs.add(s.operation_id);
    }
    if(unresolved>1||unresolved&&c.allowed_actions.some(a=>a!=='reconcile')||c.allowed_actions.includes('reconcile')&&unresolved!==1||c.state==='complete'&&c.allowed_actions.length||v.state==='complete'&&c.allowed_actions.length)return false;
  }
  return v.state!=='complete'||v.children.every(c=>c.state==='complete');
}
function parseView(reply,expected){if(!exact(reply,['schema','switch'])||reply.schema!=='anas.mail-source-switch/v1'||!validView(reply.switch,expected))throw Error('invalid');return reply.switch;}
function accept(v){
  const key=anchor(v),previousView=seenViews.get(v.operation_id);
  if(previousView&&(key!==previousView.anchor||v.version<previousView.version||Date.parse(v.checked_at)<previousView.checked))throw Error('changed');
  seenViews.set(v.operation_id,{anchor:key,version:v.version,checked:Date.parse(v.checked_at)});
  const previous=$('child-address').value;view=v;viewAnchor=key;$('step-consent').checked=false;
  for(const item of sent.values())if(item.operation===v.operation_id){const found=v.children.flatMap(c=>c.steps).find(s=>s.operation_id===item.id);if(found&&['observed','failed'].includes(found.state))item.resolved=true;}
  $('child-address').replaceChildren();for(const c of v.children){const option=text('option',c.address);option.value=c.address;$('child-address').append(option);}
  if(v.children.some(c=>c.address===previous))$('child-address').value=previous;
}
function original(c){const items=c?.steps.filter(s=>['issued','unknown'].includes(s.state))||[];return items.length===1?items[0]:null;}
function unresolvedLocal(action,c){return [...sent.values()].some(s=>s.operation===operation()&&s.address===c?.address&&s.action===action&&!s.resolved);}
function allowed(c){
  if(!view||view.operation_id!==operation()||!c||!safeReasons.has(view.reason)||!safeReasons.has(c.reason)||c.steps.some(s=>!safeReasons.has(s.reason)||s.readbacks.some(r=>!safeReasons.has(r.reason))))return [];
  return c.allowed_actions.filter(a=>a==='reconcile'?!!original(c)&&!original(c).readbacks.some(r=>r.state==='reading'):view.state==='pending'&&!unresolvedLocal(a,c));
}
function optionList(id,rows,mode){const selected=$(id).value;$(id).replaceChildren(text('option',w('choose')));$(id).firstChild.value='';for(const s of rows.filter(s=>s.mode===mode)){const option=text('option',s.provider+' · '+s.id);option.value=s.id;$(id).append(option);}if(rows.some(s=>s.id===selected&&s.mode===mode))$(id).value=selected;}
function render(){
  document.documentElement.lang=language;document.title=w('title')+' · ANAS Mail';$('language').value=language;
  for(const[id,key]of Object.entries({'title':'title','intro':'intro','boundary':'boundary','back':'back','language-label':'language','selection-title':'selectionTitle','load-sources':'loadSources','source-note':'sourceNote','from-label':'from','target-label':'target','addresses-label':'addresses','address-note':'addressNote','start-consent-label':'startConsent','start':'start','new-selection':'newSelection','history-title':'historyTitle','load-history':'loadHistory','history-label':'historyLabel','operation-label':'operation','read':'read','history-note':'historyNote','child-title':'childTitle','child-label':'childAddress','action-note':'actionNote','step-consent-label':'stepConsent','reconcile-note':'reconcileNote','reconcile':'reconcile','steps-title':'stepsTitle'}))$(id).textContent=w(key);
  $('back').href='/setup?lang='+encodeURIComponent(language);$('status').textContent=w(closed?'left':busy?'working':message);
  const selected=selection(),tuple=selected&&pairKey(selected),c=child(),permitted=allowed(c);
  for(const[id,mode]of [['from-source','draining'],['target-source','active']]){
    const s=sources.find(s=>s.id===$(id).value);$(id==='from-source'?'from-detail':'target-detail').textContent=s?w('sourceDetail',{generation:s.generation,domains:s.domains.join(', '),mode:w('mode-'+mode)}):'';
  }
  $('selection-summary').textContent=selected?w('selectionSummary',{count:selected.addresses.length,from:selected.from_source_id,target:selected.target_source_id}):w('selectionInvalid');
  $('start').disabled=closed||busy||!selected||!$('start-consent').checked||startedTuples.has(tuple);
  for(const id of ['load-sources','load-history','new-selection','from-source','target-source','addresses','start-consent','history','operation','child-address'])$(id).disabled=closed||busy;
  $('read').disabled=closed||busy||!operationPattern.test(operation());
  $('step-consent').disabled=closed||busy||!permitted.some(a=>a!=='reconcile');
  $('operation-result').replaceChildren();$('child-result').replaceChildren();$('steps').replaceChildren();
  const row=(id,key,value)=>$(id).append(text('dt',w(key)),text('dd',value));
  if(view){
    for(const[key,value]of [['operation',view.operation_id],['version',String(view.version)],['from',view.from_source_id],['fromGeneration',view.from_generation],['target',view.target_source_id],['targetGeneration',view.target_generation],['actor',view.original_actor],['state',w('operation-'+view.state)],['reason',reason(view.reason)],['created',stamp(view.created_at)],['updated',stamp(view.updated_at)],['checked',stamp(view.checked_at)],['addressCount',String(view.children.length)],['authority',w(view.requires_revalidation?'revalidation':'historicalComplete')]])row('operation-result',key,value);
  }
  if(c){
    for(const[key,value]of [['childAddress',c.address],['mailbox',c.mailbox_id],['state',w('child-'+c.state)],['reason',reason(c.reason)],['updated',stamp(c.updated_at)],['completed',stamp(c.completed_at)]])row('child-result',key,value);
    for(const s of c.steps){const li=document.createElement('li'),dl=document.createElement('dl');li.append(text('strong',w('action-'+s.action)),dl);for(const[key,value]of [['stepID',s.operation_id],['recordID',s.step_id],['actor',s.actor],['state',w('step-'+s.state)],['reason',reason(s.reason)],['started',stamp(s.started_at)],['finished',stamp(s.finished_at)]])dl.append(text('dt',w(key)),text('dd',value));
      if(s.readbacks.length){li.append(text('h4',w('readbacks')));const list=document.createElement('ol');for(const r of s.readbacks){const item=document.createElement('li'),details=document.createElement('dl');for(const[key,value]of [['readbackID',r.readback_id],['version',String(r.request_version)],['actor',r.actor],['state',w('readback-'+r.state)],['reason',reason(r.reason)],['started',stamp(r.started_at)],['finished',stamp(r.finished_at)],['advanced',w(r.advanced_child?'yes':'no')]])details.append(text('dt',w(key)),text('dd',value));item.append(details);list.append(item);}li.append(list);}$('steps').append(li);}
  }
  const next=permitted.find(a=>a!=='reconcile');$('action-summary').textContent=c&&next?w('actionSummary',{action:w('action-'+next),address:c.address,version:view.version}):w('noAction');
  for(const a of actions){$('action-'+a).textContent=w('action-'+a);$('action-'+a).hidden=!permitted.includes(a);$('action-'+a).disabled=closed||busy||!permitted.includes(a)||!$('step-consent').checked;}
  $('reconcile').disabled=closed||busy||!permitted.includes('reconcile');$('last-step').textContent=lastStep?w('originalStep',{id:lastStep}):'';
  $('pending-record').textContent=lastPending?w('operation')+': '+lastPending.operation+(lastPending.id?' · '+w('stepID')+': '+lastPending.id:''):'';
}
function abortAll(){for(const controller of controllers)controller.abort();controllers.clear();}
function forgetView(){view=null;viewAnchor=null;$('step-consent').checked=false;$('child-address').replaceChildren();}
function denied(){abortAll();sources=[];history=[];forgetView();seenViews.clear();$('addresses').value='';$('operation').value='';$('start-consent').checked=false;$('history').replaceChildren();$('from-source').replaceChildren();$('target-source').replaceChildren();lastStep='';lastPending=null;message='forbidden';}
function fail(error,wasPost=false){$('step-consent').checked=false;forgetView();if(error.message==='forbidden'){denied();return;}message=error.message==='changed'?'changed':wasPost?'unknown':'unavailable';}
async function request(path,method='GET',body){
  const controller=new AbortController();controllers.add(controller);const timer=setTimeout(()=>controller.abort(),(method==='POST'?90:35)*1000);
  try{
    const response=await fetch(path,{method,credentials:'same-origin',cache:'no-store',redirect:'error',signal:controller.signal,...(body?{headers:{'Content-Type':'application/json'},body:JSON.stringify(body)}:{})});
    if([401,403].includes(response.status))throw Error('forbidden');
    if(response.status===409)throw Error('changed');
    if(![200,202].includes(response.status)||method==='GET'&&response.status!==200||response.headers.get('Content-Type')?.split(';')[0].trim()!=='application/json')throw Error('unavailable');
    const raw=await response.text();if(raw.length>16*1024*1024)throw Error('invalid');return JSON.parse(raw);
  }finally{clearTimeout(timer);controllers.delete(controller);}
}
async function loadSources(){
  if(closed||busy)return;const current=++generation;busy=true;$('start-consent').checked=false;render();
  try{const fresh=sourceRows(await request('/api/ingress'));if(closed||current!==generation)return;sources=fresh;optionList('from-source',sources,'draining');optionList('target-source',sources,'active');message=sources.some(s=>s.mode==='draining')&&sources.some(s=>s.mode==='active')?'sourcesLoaded':'sourcesMissing';}
  catch(error){if(!closed&&current===generation){sources=[];optionList('from-source',[],'draining');optionList('target-source',[],'active');fail(error);}}
  finally{if(current===generation){busy=false;render();}}
}
async function loadHistory(){
  if(closed||busy)return;const current=++generation;busy=true;$('step-consent').checked=false;render();
  try{const reply=await request('/api/ingress/switches');if(closed||current!==generation)return;if(!exact(reply,['schema','switches'])||reply.schema!=='anas.mail-source-switch-history/v1'||!Array.isArray(reply.switches)||reply.switches.length>100||new Set(reply.switches.map(v=>v?.operation_id)).size!==reply.switches.length||reply.switches.some(v=>!validView(v,v.operation_id)))throw Error('invalid');history=reply.switches.map(v=>({id:v.operation_id,state:v.state,created:v.created_at}));$('history').replaceChildren(text('option',w('choose')));$('history').firstChild.value='';for(const row of history){const option=text('option',row.id+' · '+w('operation-'+row.state)+' · '+stamp(row.created));option.value=row.id;$('history').append(option);}message=history.length?'historyLoaded':'historyEmpty';}
  catch(error){if(!closed&&current===generation)fail(error);}
  finally{if(current===generation){busy=false;render();}}
}
async function readHistory(){
  if(closed||busy||!operationPattern.test(operation()))return;const current=++generation,expected=operation();busy=true;$('step-consent').checked=false;render();
  try{const v=parseView(await request(base+'?operation_id='+encodeURIComponent(expected)),expected);if(closed||current!==generation||operation()!==expected)return;accept(v);message='historyObserved';}
  catch(error){if(!closed&&current===generation)fail(error);}
  finally{if(current===generation){busy=false;render();}}
}
async function start(){
  const chosen=selection();if(closed||busy||!chosen||!$('start-consent').checked||startedTuples.has(pairKey(chosen)))return;
  const current=++generation,key=pairKey(chosen),old=sources.filter(s=>[chosen.from_source_id,chosen.target_source_id].includes(s.id));busy=true;let posted=false;render();
  try{
    const fresh=sourceRows(await request('/api/ingress'));if(closed||current!==generation)return;
    if(!$('start-consent').checked||!selection()||pairKey(selection())!==key||JSON.stringify(fresh.filter(s=>[chosen.from_source_id,chosen.target_source_id].includes(s.id)).sort((a,b)=>a.id.localeCompare(b.id)))!==JSON.stringify(old.sort((a,b)=>a.id.localeCompare(b.id))))throw Error('changed');
    const expected=newID();$('operation').value=expected;forgetView();startedTuples.set(key,expected);lastPending={operation:expected,kind:'start'};posted=true;
    const v=parseView(await request(base,'POST',{operation_id:expected,...chosen}),expected);
    if(closed||current!==generation||operation()!==expected)return;
    if(v.from_source_id!==chosen.from_source_id||v.from_generation!==chosen.from_generation||v.target_source_id!==chosen.target_source_id||v.target_generation!==chosen.target_generation||JSON.stringify(v.children.map(c=>c.address).sort())!==JSON.stringify(chosen.addresses))throw Error('changed');
    accept(v);lastPending=null;message='accepted';$('start-consent').checked=false;
  }catch(error){if(!closed&&current===generation)fail(error,posted);}
  finally{if(current===generation){busy=false;render();}}
}
async function step(action){
  const c=child();if(closed||busy||!c||!allowed(c).includes(action)||action!=='reconcile'&&!$('step-consent').checked)return;
  const originalStep=action==='reconcile'?original(c):null;
  if(action==='reconcile'&&!originalStep)return;
  const expected=operation(),chosen=c.address,version=view.version,before=normalized(view),current=++generation;busy=true;$('step-consent').checked=false;let posted=false;render();
  try{
    const fresh=parseView(await request(base+'?operation_id='+encodeURIComponent(expected)),expected);
    if(closed||current!==generation||operation()!==expected||$('child-address').value!==chosen)return;
    if(fresh.version!==version||normalized(fresh)!==before){accept(fresh);message='changed';return;}
    accept(fresh);$('child-address').value=chosen;const selected=child();if(!allowed(selected).includes(action))throw Error('changed');
    const id=action==='reconcile'?originalStep.operation_id:newID();lastStep=id;lastPending={operation:expected,kind:action,id};posted=true;
    if(action!=='reconcile')sent.set(id,{operation:expected,address:chosen,action,id,resolved:false});
    const result=parseView(await request(base+'/step','POST',{operation_id:expected,version,address:chosen,action,step_operation_id:id}),expected);
    if(closed||current!==generation||operation()!==expected)return;
    accept(result);$('child-address').value=chosen;lastPending=null;message=action==='reconcile'?'reconcileObserved':'accepted';
  }catch(error){if(!closed&&current===generation)fail(error,posted);}
  finally{if(current===generation){busy=false;render();}}
}
function selectionChanged(){if(closed)return;++generation;abortAll();busy=false;$('start-consent').checked=false;$('step-consent').checked=false;message=lastPending?'unknown':'selectionChanged';render();}
function operationChanged(){if(closed)return;++generation;abortAll();busy=false;forgetView();lastStep='';message=lastPending?'unknown':'historyOnly';render();}
for(const id of ['from-source','target-source','addresses'])$(id).addEventListener('input',selectionChanged);
function confirmationChanged(){if(closed)return;if(busy){++generation;abortAll();busy=false;message=lastPending?'unknown':'changed';}render();}
$('start-consent').addEventListener('input',confirmationChanged);$('step-consent').addEventListener('input',confirmationChanged);
$('child-address').addEventListener('change',()=>{if(closed)return;++generation;abortAll();busy=false;$('step-consent').checked=false;render();});
$('operation').addEventListener('input',operationChanged);$('history').addEventListener('change',()=>{$('operation').value=$('history').value;operationChanged();});
$('load-sources').addEventListener('click',loadSources);$('load-history').addEventListener('click',loadHistory);$('read').addEventListener('click',readHistory);$('start').addEventListener('click',start);$('reconcile').addEventListener('click',()=>void step('reconcile'));
for(const a of actions)$('action-'+a).addEventListener('click',()=>void step(a));
$('new-selection').addEventListener('click',()=>{if(closed||busy)return;++generation;abortAll();forgetView();$('operation').value='';$('addresses').value='';$('start-consent').checked=false;lastStep='';message=lastPending?'unknown':'selectionChanged';render();});
$('switch-form').addEventListener('submit',event=>event.preventDefault());
$('language').addEventListener('change',()=>{if(Object.hasOwn(sourceSwitchWords,$('language').value)){language=$('language').value;optionList('from-source',sources,'draining');optionList('target-source',sources,'active');render();}});
const initialLanguage=new URLSearchParams(location.search).get('lang');if(Object.hasOwn(sourceSwitchWords,initialLanguage))language=initialLanguage;
addEventListener('pagehide',()=>{closed=true;++generation;abortAll();sources=[];history=[];view=null;viewAnchor=null;lastStep='';lastPending=null;sent.clear();startedTuples.clear();seenViews.clear();$('addresses').value='';$('operation').value='';$('start-consent').checked=false;$('step-consent').checked=false;$('from-source').replaceChildren();$('target-source').replaceChildren();$('history').replaceChildren();$('child-address').replaceChildren();busy=false;render();},{once:true});
render();
