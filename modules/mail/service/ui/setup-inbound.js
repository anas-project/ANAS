'use strict';
// No storage, automatic effect chain or retry. The server's current action list
// is necessary for a request; it is never a substitute for server authorization.
const $ = id => document.getElementById(id);
const base = '/api/setup/verification/inbound';
const operationPattern = /^verify-[a-f0-9]{32}$/;
const uuidPattern = /^[a-f0-9]{8}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{12}$/;
const modes = ['automatic-public-mx-once','source-chain-external-eml'];
const actionSeconds = Object.freeze({prepare:145,'source-route':270,destination:270,'public-rule':340,'public-send':340,activate:205,cancel:45,'close-public-rule':270,'close-source-route':270,'download-message':35});
const reconcileNames = ['source-route','destination','public-rule','close-source-route','close-public-rule'];
const shrinkNames = ['cancel','close-public-rule','close-source-route'];
const stepNames = Object.keys(actionSeconds).filter(name=>name!=='download-message');
const runStates = ['pending','observing','waiting-producers','failed','unknown','expired','invalidated','cancelled'];
const states = ['awaiting-prepare','prepared','route-pending','waiting','chosen','source-verified','processed','closed','cancelled','unknown','expired','activated','historical-revalidation-required','source-chain-verified-public-pending'];
const stepStates = ['prepared','issued','observed','failed','unknown','cancelled'];
const viewKeys = 'operation_id version run_state canary_id mode state reason source_id generation gate_version source_chain_verified public_path_verified native_state created_at expires_at checked_at candidate_count staged_count source_outstanding requires_revalidation enabled steps permitted_actions reconcilable_actions'.split(' ');
const reasonGroups = Object.freeze({
  reasonAuthority:['original-verification-terminal','authorization-changed','authority-unavailable','host-binding-unavailable','inbound-step-expired'],
  reasonSource:['source-authentication','source-rate-limited','source-missing','source-route-conflict','source-unavailable','source-state-unrecognized','source-write-unconfirmed','source-readback-unconfirmed'],
  reasonPublic:['public-unconfigured','public-dns-unconfirmed','public-address-unavailable','public-peer-changed','provider-rate-limited','provider-missing','provider-unconfirmed','provider-conflict','worker-artifact-unconfirmed','provider-forbidden','provider-unavailable','public-proof-unconfigured','public-dns-unavailable','public-tls-unverified'],
  reasonUnknown:['external-outcome-unknown','provider-outcome-unknown','public-smtp-outcome-unknown','external-outcome-pending','public-smtp-outcome-pending'],
  reasonAccepted:['public-mx-accepted-awaiting-source','public-mx-accepted'],
  reasonRejected:['public-smtp-rejected','public-smtp-not-submitted'],
  reasonRetained:['canary-permission-closed-original-rule-retained'],
  reasonClosed:['owned-canary-withdrawal-observed','historical-owned-withdrawal-observed','canary-route-withdrawn','canary-closing','canary-cancelled','canary-cancelled-cleanup-required'],
  reasonPending:['source-staged','legacy-provenance-unverified','canary-prepared','step-prepared','inbound-step-pending','source-chain-verified-public-pending','source-copy-retained','canary-challenge-matched','canary-challenge-not-matched','canary-candidate','source-not-activated','original-task-complete','source-activated-original-target','awaiting-source-copy'],
  reasonObserved:['selected-external-readback-observed','historical-external-readback-observed','source-public-path-activated','native-processed-not-stored']
});
let language = 'en', languageChosen = false, generation = 0, busy = false, closed = false, message = 'unavailable';
let settings = null, sources = [], targets = [], consent = null, view = null, anchor = null, observedAt = 0, expiryNotified = false;
const controllers = new Set(), objectURLs = new Set(), attempted = new Set(), uncertain = new Map();
const w = key => (setupInboundWords[language] || setupInboundWords.en)[key];
const positive = v => Number.isSafeInteger(v) && v > 0;
const count = (v,max) => Number.isSafeInteger(v) && v >= 0 && v <= max;
const time = v => typeof v === 'string' && /^\d{4}-\d\d-\d\dT\d\d:\d\d:\d\d(?:\.\d{1,9})?(?:Z|[+-]\d\d:\d\d)$/.test(v) && Number.isFinite(Date.parse(v));
const record = v => !!v && typeof v === 'object' && !Array.isArray(v);
const exactKeys = (v,keys) => record(v) && Object.keys(v).length === keys.length && keys.every(k=>Object.hasOwn(v,k));
const text = (tag,value) => { const node=document.createElement(tag);node.textContent=value;return node; };
const currentOperation = () => $('operation').value.trim();
const safeList = (list,allowed,max) => Array.isArray(list) && list.length<=max && new Set(list).size===list.length && list.every(v=>typeof v==='string'&&allowed.includes(v));
const reasonLabel = value => w(Object.entries(reasonGroups).find(([,values])=>values.includes(value))?.[0] || 'reasonUnavailable');
const stamp = value => time(value) ? new Date(value).toLocaleString(language) : w('notObserved');
function remaining() { return view ? Date.parse(view.expires_at)-Date.parse(view.checked_at)-(performance.now()-observedAt) : 0; }
function sameTuple() {
  return consent && !consent.invalidated && settings && consent.revision===settings.revision && consent.draft===JSON.stringify(settings.draft) &&
    currentOperation()===consent.operation_id && $('source').value===consent.source_id && $('target').value===consent.target_key && $('mode').value===consent.mode && $('start-consent').checked;
}
function selection() {
  const target=targets.find(item=>item.key===$('target').value),source=sources.find(item=>item.id===$('source').value),mode=$('mode').value;
  if(!settings||!positive(settings.revision)||settings.draft?.limits_confirmed!==true||!target||!source||!modes.includes(mode)||!$('start-consent').checked) return null;
  if(!source.domains.includes(target.address.slice(target.address.lastIndexOf('@')+1))) return null;
  return {revision:settings.revision,draft:JSON.stringify(settings.draft),source_id:source.id,generation:source.generation,mailbox_id:target.mailbox_id,address:target.address,target_key:target.key,mode};
}
function validView(reply,operation) {
  const v=reply?.inbound;
  if(!exactKeys(reply,['schema','inbound'])||reply.schema!=='anas.mail-verification-inbound/v1'||!exactKeys(v,viewKeys)||
    v.operation_id!==operation||!operationPattern.test(v.operation_id)||!positive(v.version)||!runStates.includes(v.run_state)||!modes.includes(v.mode)||!states.includes(v.state)||
    !uuidPattern.test(v.source_id)||!(v.generation===''||uuidPattern.test(v.generation))||!(v.canary_id===''||uuidPattern.test(v.canary_id))||
    !count(v.gate_version,Number.MAX_SAFE_INTEGER)||typeof v.reason!=='string'||v.reason.length>80||v.enabled!==false||
    typeof v.source_chain_verified!=='boolean'||typeof v.public_path_verified!=='boolean'||typeof v.requires_revalidation!=='boolean'||
    !['','stored','processed'].includes(v.native_state)||!time(v.created_at)||!time(v.expires_at)||!time(v.checked_at)||
    Date.parse(v.expires_at)<=Date.parse(v.created_at)||!count(v.candidate_count,32)||!count(v.staged_count,4096)||!count(v.source_outstanding,4096)||
    !safeList(v.permitted_actions,Object.keys(actionSeconds),10)||!safeList(v.reconcilable_actions,reconcileNames,5)||!Array.isArray(v.steps)||v.steps.length>16) return false;
  if(new Set(v.steps.map(s=>s?.name)).size!==v.steps.length||!v.steps.every(s=>exactKeys(s,['name','state','reason','started_at','finished_at'])&&stepNames.includes(s.name)&&stepStates.includes(s.state)&&typeof s.reason==='string'&&s.reason.length<=80&&time(s.started_at)&&(s.finished_at===null||time(s.finished_at)&&Date.parse(s.finished_at)>=Date.parse(s.started_at)))) return false;
  if((v.gate_version===0||!v.generation)&&(v.permitted_actions.length||v.reconcilable_actions.length)) return false;
  if(!v.canary_id&&(v.steps.length||v.permitted_actions.some(a=>a!=='prepare')||v.reconcilable_actions.length||v.source_chain_verified||v.public_path_verified||v.native_state)) return false;
  if((v.state==='closed'||v.state==='activated'||v.public_path_verified)&&v.permitted_actions.length) return false;
  if(v.mode==='automatic-public-mx-once'&&v.permitted_actions.includes('download-message')||v.mode==='source-chain-external-eml'&&v.permitted_actions.some(a=>a==='public-send'||a==='activate')) return false;
  if(v.source_chain_verified!==!!v.native_state||v.public_path_verified&&!v.source_chain_verified) return false;
  return true;
}
function acceptView(reply,expected,{afterAction=null,previousVersion=null}={}) {
  if(!validView(reply,expected)) throw Error('invalid');
  const v=reply.inbound;
  if(consent&&(v.mode!==consent.mode||v.source_id!==consent.source_id||v.generation&&v.generation!==consent.generation)) throw Error('changed');
  if(consent?.start_version&&(v.version<consent.start_version||Date.parse(v.expires_at)>Date.parse(consent.start_expires_at))) throw Error('changed');
  if(anchor&&(v.operation_id!==anchor.operation_id||v.source_id!==anchor.source_id||v.mode!==anchor.mode||anchor.generation&&v.generation!==anchor.generation||anchor.canary_id&&v.canary_id!==anchor.canary_id||
    v.version<anchor.version||v.gate_version<anchor.gate_version||Date.parse(v.checked_at)<Date.parse(anchor.checked_at)||Date.parse(v.expires_at)>Date.parse(anchor.expires_at))) throw Error('changed');
  if(previousVersion!==null&&(v.version<previousVersion||afterAction!=='cancel'&&v.version===previousVersion)) throw Error('invalid');
  anchor={operation_id:v.operation_id,source_id:v.source_id,mode:v.mode,generation:v.generation,canary_id:v.canary_id,version:v.version,gate_version:v.gate_version,checked_at:v.checked_at,expires_at:v.expires_at};
  const knownReason=value=>Object.values(reasonGroups).some(values=>values.includes(value))?value:'observation-unavailable';
  view={...v,reason:knownReason(v.reason),steps:v.steps.map(step=>({...step,reason:knownReason(step.reason)}))};
  observedAt=performance.now();expiryNotified=remaining()<=0;$('action-consent').checked=false;
  if(v.requires_revalidation&&consent) consent.invalidated=true;
  // This same-page convergence consumes no new send permission. An unknown
  // public-send may only stop being unresolved after its exact durable step is
  // observed. The attempt set permanently prevents another public-send POST.
  const pending=uncertain.get(expected);
  if(pending==='public-send'&&sameTuple()&&v.canary_id&&v.canary_id===consent.canary_id&&v.steps.some(s=>s.name==='public-send'&&s.state==='observed')) uncertain.delete(expected);
  if(consent&&!consent.canary_id&&v.canary_id) consent.canary_id=v.canary_id;
}
function eligible(action) {
  if(closed||busy||!view||view.operation_id!==currentOperation()||!view.permitted_actions.includes(action)||attempted.has(view.operation_id+'/'+action)||uncertain.has(view.operation_id)) return false;
  if(view.state==='closed'||view.state==='activated'||view.public_path_verified) return false;
  if(shrinkNames.includes(action)) return !!view.canary_id;
  if(!sameTuple()||view.requires_revalidation||remaining()<=0) return false;
  if(action==='download-message') return view.mode==='source-chain-external-eml';
  if(action==='activate'&&(!view.source_chain_verified||!view.steps.some(s=>s.name==='public-send'&&s.state==='observed'))) return false;
  return true;
}
function reconcileEligible(action) { return !closed&&!busy&&view&&view.operation_id===currentOperation()&&view.reconcilable_actions.includes(action); }
function options(select,items,empty) {
  const selected=select.value,first=text('option',empty);first.value='';
  select.replaceChildren(first,...items.map(item=>{const node=text('option',item.label);node.value=item.value;return node;}));select.value=selected;
}
function render() {
  document.documentElement.lang=language;$('language').value=language;document.title=w('title')+' · ANAS Mail';
  const labels={'language-label':'language',title:'title',intro:'intro',boundary:'boundary',back:'back','selection-title':'selectionTitle',load:'load','source-label':'source','target-label':'target','mode-label':'mode','start-consent-label':'startConsent',start:'start',new:'new','history-title':'historyTitle','operation-label':'operation',read:'read','history-note':'historyNote','steps-title':'stepsTitle','actions-title':'actionsTitle','actions-note':'actionsNote','action-consent-label':'actionConsent','cleanup-note':'cleanupNote','reconcile-label':'reconcileLabel',reconcile:'reconcile','download-note':'downloadNote'};
  for(const [id,key] of Object.entries(labels)) $(id).textContent=w(key);
  $('back').href='/setup?lang='+encodeURIComponent(language)+'#step-verify';
  $('status').textContent=busy?w('working'):w(message);
  $('draft').textContent=settings?w('draft')+' '+settings.revision:w('saveFirst');
  options($('source'),sources.map(s=>({value:s.id,label:s.domains.join(', ')+' · '+s.id})),w('chooseSource'));
  options($('target'),targets.map(t=>({value:t.key,label:t.address})),w('chooseTarget'));
  const mode=$('mode').value;options($('mode'),modes.map(m=>({value:m,label:w(m)})),w('chooseMode'));$('mode').value=mode;
  $('mode-note').textContent=modes.includes(mode)?w(mode==='automatic-public-mx-once'?'automaticNote':'manualNote'):'';
  $('selected-target').textContent=consent?consent.address+' · '+w(consent.mode):'';
  const locked=closed||busy||!!consent;
  for(const id of ['source','target','mode','start-consent']) $(id).disabled=locked;
  $('load').disabled=closed||busy||!!consent;$('new').disabled=closed||busy;$('start').disabled=closed||busy||!!consent||!selection();
  $('operation').disabled=closed||busy;$('read').disabled=closed||busy||!operationPattern.test(currentOperation());
  options($('reconcile-action'),(view?.reconcilable_actions||[]).map(a=>({value:a,label:w(a)})),w('chooseAction'));
  $('reconcile-action').disabled=closed||busy||!view?.reconcilable_actions.length;
  const any=Object.keys(actionSeconds).some(eligible)||reconcileNames.some(reconcileEligible);
  $('action-consent').disabled=!any;if(!any)$('action-consent').checked=false;
  for(const name of Object.keys(actionSeconds)){const node=$('action-'+name);node.textContent=w(name);node.disabled=!$('action-consent').checked||!eligible(name);}
  $('reconcile').disabled=!$('action-consent').checked||!reconcileEligible($('reconcile-action').value);
  $('result').replaceChildren();$('observed-steps').replaceChildren();
  if(view){
    const row=(key,value)=>$('result').append(text('dt',w(key)),text('dd',value));
    row('state',w(view.state));row('mode',w(view.mode));row('sourceProof',w(view.source_chain_verified?'historicallyObserved':'notObserved'));row('publicProof',w(view.public_path_verified?'historicallyObserved':'notObserved'));
    row('native',w(view.native_state==='stored'?'nativeStored':view.native_state==='processed'?'nativeProcessed':'notObserved'));
    row('reason',reasonLabel(view.reason));row('created',stamp(view.created_at));row('expires',stamp(view.expires_at));row('checked',stamp(view.checked_at));
    row('candidateCount',String(view.candidate_count));row('stagedCount',String(view.staged_count));row('sourceOutstanding',String(view.source_outstanding));row('globalState',w('unverified'));
    for(const step of view.steps){const li=text('li',w(step.name)+' · '+w('step-'+step.state)+' · '+reasonLabel(step.reason)+' · '+stamp(step.finished_at||step.started_at));$('observed-steps').append(li);}
  }
}
function abortRequests(){for(const controller of controllers)controller.abort();controllers.clear();}
function wipeAuthority(){consent=null;view=null;anchor=null;settings=null;sources=[];targets=[];$('start-consent').checked=false;$('action-consent').checked=false;}
function fail(error,expected,action){
  view=null;$('action-consent').checked=false;
  message=['forbidden','changed'].includes(error.message)?error.message:action?'unknown':'unavailable';
  if(action&&expected)uncertain.set(expected,action);
  if(error.message==='changed'&&consent)consent.invalidated=true;
  if(error.message==='forbidden'){wipeAuthority();$('operation').value='';abortRequests();}
}
async function request(path,method='GET',body,seconds=35,download=false){
  const controller=new AbortController();controllers.add(controller);const timer=setTimeout(()=>controller.abort(),seconds*1000);
  try{
    const response=await fetch(path,{method,credentials:'same-origin',cache:'no-store',redirect:'error',signal:controller.signal,...(body?{headers:{'Content-Type':'application/json'},body:JSON.stringify(body)}:{})});
    if(response.status===401||response.status===403)throw Error('forbidden');
    if(response.status===409)throw Error('changed');
    if(!response.ok)throw Error('unavailable');
    if(download){
      if(response.headers.get('Content-Type')?.split(';')[0].trim()!=='message/rfc822'||response.headers.get('Content-Disposition')!=='attachment; filename="anas-source-verification.eml"')throw Error('invalid');
      const bytes=await response.arrayBuffer();if(!bytes.byteLength||bytes.byteLength>4096)throw Error('invalid');return new Blob([bytes],{type:'message/rfc822'});
    }
    if(response.headers.get('Content-Type')?.split(';')[0].trim()!=='application/json')throw Error('invalid');
    const raw=await response.text();if(raw.length>262144)throw Error('invalid');return JSON.parse(raw);
  }finally{clearTimeout(timer);controllers.delete(controller);}
}
async function load(){
  if(closed||busy||consent)return;const current=++generation;busy=true;wipeAuthority();render();
  try{
    const [saved,boxes,ingress]=await Promise.all([request('/api/setup'),request('/api/mailboxes'),request('/api/ingress')]);
    if(closed||current!==generation)return;
    if(saved.enabled!==false||!record(saved.state)||!positive(saved.state.revision)||!record(saved.state.draft)||!Array.isArray(boxes.mailboxes)||!Array.isArray(ingress.sources))throw Error('invalid');
    settings={revision:saved.state.revision,draft:saved.state.draft};
    if(!languageChosen&&Object.hasOwn(setupInboundWords,saved.language))language=saved.language;
    for(const box of boxes.mailboxes){if(box.status!=='ready'||!uuidPattern.test(box.id)||!Array.isArray(box.addresses))continue;
      for(const address of box.addresses)if(typeof address==='string'&&address.length<=254&&/^[^\s@]+@[^\s@]+$/.test(address)&&!targets.some(t=>t.mailbox_id===box.id&&t.address===address))targets.push({key:box.id+' '+address,mailbox_id:box.id,address});}
    sources=ingress.sources.filter(s=>s.mode==='active'&&uuidPattern.test(s.id)&&uuidPattern.test(s.generation)&&Array.isArray(s.domains)&&s.domains.length>0&&s.domains.every(d=>typeof d==='string'&&d.length<=253)).map(s=>({id:s.id,generation:s.generation,domains:s.domains.slice()}));
    if(new Set(sources.map(s=>s.id)).size!==sources.length)throw Error('invalid');
    message='ready';
  }catch(error){if(!closed&&current===generation){wipeAuthority();message=error.message==='forbidden'?'forbidden':'unavailable';}}
  finally{if(current===generation){busy=false;render();}}
}
async function historyFor(current,expected){
  const reply=await request(base+'?operation_id='+encodeURIComponent(expected));
  if(closed||current!==generation||currentOperation()!==expected)return false;
  acceptView(reply,expected);message=consent?'historyObserved':'historyOnly';return true;
}
async function readHistory(){
  if(closed||busy||!operationPattern.test(currentOperation()))return;
  const current=++generation,expected=currentOperation();busy=true;$('action-consent').checked=false;render();
  try{await historyFor(current,expected);}catch(error){if(!closed&&current===generation)fail(error,expected);}
  finally{if(current===generation){busy=false;render();}}
}
function validStart(reply,chosen,expected){
  const v=reply?.verification;
  // This page starts a fresh operation. Prepare creates its effect; history
  // from an existing operation cannot supply fresh Start consent.
  return reply?.schema==='anas.mail-verification-run/v1'&&v&&v.operation_id===expected&&v.revision===chosen.revision&&positive(v.version)&&runStates.includes(v.state)&&v.enabled===false&&v.can_enable===false&&time(v.created_at)&&time(v.expires_at)&&Array.isArray(v.effects)&&v.effects.length===0;
}
async function start(){
  if(closed||busy||consent)return;const chosen=selection();if(!chosen)return;
  const bytes=new Uint8Array(16);crypto.getRandomValues(bytes);const expected='verify-'+Array.from(bytes,v=>v.toString(16).padStart(2,'0')).join('');bytes.fill(0);
  consent={...chosen,operation_id:expected,invalidated:false,canary_id:''};$('operation').value=expected;view=null;anchor=null;
  const current=++generation;busy=true;render();attempted.add(expected+'/start');
  try{
    // Read the current saved draft once more before creating this new operation.
    const saved=await request('/api/setup');if(closed||current!==generation)return;
    if(saved.enabled!==false||saved.state?.revision!==chosen.revision||JSON.stringify(saved.state?.draft)!==chosen.draft)throw Error('changed');
    const reply=await request(base,'POST',{operation_id:expected,revision:chosen.revision,source_id:chosen.source_id,mailbox_id:chosen.mailbox_id,address:chosen.address,stimulus_mode:chosen.mode},100);
    if(closed||current!==generation)return;
    if(!validStart(reply,chosen,expected))throw Error('invalid');
    consent.start_version=reply.verification.version;consent.start_expires_at=reply.verification.expires_at;
    await historyFor(current,expected);
  }catch(error){if(!closed&&current===generation)fail(error,expected,'start');}
  finally{if(current===generation){busy=false;render();}}
}
async function action(name){
  if(!$('action-consent').checked||!eligible(name))return;
  const expected=view.operation_id,version=view.version,gate=view.gate_version,current=++generation;
  busy=true;$('action-consent').checked=false;render();let submitted=false;
  try{
    if(!await historyFor(current,expected))return;
    // Do not silently apply a confirmation to another version, gate or action.
    if(view.version!==version||view.gate_version!==gate){message='changed';return;}
    busy=false;const allowed=eligible(name);busy=true;if(!allowed){message='changed';return;}
    if(name==='download-message'){
      const blob=await request(base+'/message?operation_id='+encodeURIComponent(expected),'GET',undefined,35,true);
      if(closed||current!==generation||currentOperation()!==expected)return;
      const url=URL.createObjectURL(blob);objectURLs.add(url);const link=document.createElement('a');link.href=url;link.download='anas-source-verification.eml';link.rel='noopener';link.hidden=true;document.body.append(link);link.click();link.remove();
      setTimeout(()=>{URL.revokeObjectURL(url);objectURLs.delete(url);},1000);message='downloaded';return;
    }
    attempted.add(expected+'/'+name);submitted=true;
    const reply=await request(base+'/'+name,'POST',{operation_id:expected,version,gate_version:gate,stimulus_mode:view.mode},actionSeconds[name]);
    if(closed||current!==generation||currentOperation()!==expected)return;
    if(name.startsWith('close-')){
      if(!exactKeys(reply,['schema','operation_id','action','state','original_rule_retained','enabled'])||reply.schema!=='anas.mail-ingress-canary-closure/v1'||reply.operation_id!==expected||reply.action!==name||reply.state!=='observed'||typeof reply.original_rule_retained!=='boolean'||reply.enabled!==false)throw Error('invalid');
      view=null;if(await historyFor(current,expected))message=reply.original_rule_retained?'retained':'closedObserved';
    }else{acceptView(reply,expected,{afterAction:name,previousVersion:version});message='historyObserved';}
  }catch(error){if(!closed&&current===generation)fail(error,expected,submitted?name:null);}
  finally{if(current===generation){busy=false;render();}}
}
async function reconcile(){
  const name=$('reconcile-action').value;if(!$('action-consent').checked||!reconcileEligible(name))return;
  const expected=view.operation_id,version=view.version,gate=view.gate_version,current=++generation;busy=true;$('action-consent').checked=false;render();
  try{
    if(!await historyFor(current,expected))return;
    if(view.version!==version||view.gate_version!==gate||!view.reconcilable_actions.includes(name)){message='changed';return;}
    const reply=await request(base+'/reconcile','POST',{operation_id:expected,action:name},270);
    if(closed||current!==generation||currentOperation()!==expected)return;
    if(!exactKeys(reply,['schema','operation_id','action','state','enabled'])||reply.schema!=='anas.mail-ingress-reconciliation/v1'||reply.operation_id!==expected||reply.action!==name||reply.state!=='historical-readback-observed'||reply.enabled!==false)throw Error('invalid');
    view=null;if(!await historyFor(current,expected))return;
    if(uncertain.get(expected)===name&&view.steps.some(s=>s.name===name&&s.state==='observed'))uncertain.delete(expected);
    message='reconciled';
  }catch(error){if(!closed&&current===generation)fail(error,expected);}
  finally{if(current===generation){busy=false;render();}}
}
function newSelection(){
  if(closed||busy)return;++generation;consent=null;view=null;anchor=null;$('operation').value='';$('start-consent').checked=false;$('action-consent').checked=false;message='newSelection';render();
}
const requested=new URLSearchParams(location.search).get('lang');if(Object.hasOwn(setupInboundWords,requested)){language=requested;languageChosen=true;}
$('language').addEventListener('change',()=>{if(!Object.hasOwn(setupInboundWords,$('language').value))return;language=$('language').value;languageChosen=true;const url=new URL(location.href);url.searchParams.set('lang',language);history.replaceState(null,'',url.pathname+url.search);render();});
$('inbound-form').addEventListener('submit',event=>event.preventDefault());
for(const id of ['source','target','mode','start-consent'])$(id).addEventListener('input',()=>{if(consent&&!sameTuple()){++generation;abortRequests();consent.invalidated=true;view=null;busy=false;$('action-consent').checked=false;message='changed';}render();});
$('operation').addEventListener('input',()=>{++generation;abortRequests();busy=false;view=null;anchor=null;consent=null;$('start-consent').checked=false;$('action-consent').checked=false;message='historyOnly';render();});
$('action-consent').addEventListener('input',render);$('reconcile-action').addEventListener('change',()=>{$('action-consent').checked=false;render();});
$('load').addEventListener('click',load);$('start').addEventListener('click',start);$('new').addEventListener('click',newSelection);$('read').addEventListener('click',readHistory);$('reconcile').addEventListener('click',reconcile);
for(const name of Object.keys(actionSeconds))$('action-'+name).addEventListener('click',()=>void action(name));
const expiryTimer=setInterval(()=>{if(!closed&&view&&!busy&&!expiryNotified&&remaining()<=0){expiryNotified=true;$('action-consent').checked=false;render();}},1000);
addEventListener('pagehide',()=>{closed=true;++generation;abortRequests();clearInterval(expiryTimer);for(const url of objectURLs)URL.revokeObjectURL(url);objectURLs.clear();wipeAuthority();attempted.clear();uncertain.clear();$('operation').value='';busy=false;message='left';render();},{once:true});
render();void load();
