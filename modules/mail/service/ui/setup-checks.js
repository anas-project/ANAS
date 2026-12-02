(() => {
'use strict';
const $ = id => document.getElementById(id);
const operationPattern = /^verify-[a-f0-9]{32}$/;
const uuidPattern = /^(?!00000000-0000-0000-0000-000000000000$)[a-f0-9]{8}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{12}$/;
const terminalStates = new Set(['failed','unknown','expired','invalidated','cancelled']);
const runStates = new Set(['pending','observing','waiting-producers',...terminalStates]);
const checkStates = new Set(['passed','failed','unknown','not-applicable']);
const checkLayers = {'policy':'configuration','source-access':'authorization','source-status':'source','source-route':'source','provider-route':'source','native-projection':'native','dns':'dns','dependencies':'dependencies','authorization':'authorization','notification':'notification'};
const stepLayers = {'draft':'draft','runtime-binding':'configuration','policy':'configuration','inbound-route':'source','source-access':'authorization','cloud-storage':'source','local-processing':'native','local-storage':'native','outbound-acceptance':'native','upstream-acceptance':'upstream','final-delivery':'destination','dns':'dns','dependencies':'dependencies','authorization':'authorization','notification':'notification'};
const passedReasons = {'policy':'policy-observed','source-access':'source-access-observed','source-status':'source-status-observed','source-route':'source-route-observed','provider-route':'provider-route-observed','native-projection':'native-projection-observed','dns':'dns-observed','dependencies':'dependencies-recently-observed','authorization':'authorization-observed'};
const reasonGroups = {
 observed:['saved-draft','bound','binding-recorded','checks-recorded',...Object.values(passedReasons)],
 pending:['observation-pending','checks-pending','provider-destination-pending'],
 unavailable:['producer-unavailable','observation_unavailable','binding-unavailable','checks-unavailable','source-unavailable','provider-route-unavailable','native-projection-unavailable','dns-unavailable','dependencies-unavailable','dependencies-not-observed','observation-capacity','checks-capacity'],
 mismatch:['policy-mismatch','limits-unconfirmed','source-config-mismatch','source-draining','source-response-invalid','source-route-mismatch','provider-route-conflict','provider-response-invalid','native-projection-mismatch','dns-mismatch','binding-response-invalid','checks-response-invalid'],
 notSelected:['source-not-selected','provider-route-not-selected','target-not-selected','notification-not-selected'],
 authentication:['source-authentication','provider-authentication','authorization-changed','session-changed','administrator-changed'],
 rateLimited:['source-rate-limited','provider-rate-limited'],
 missing:['source-missing','source-route-missing','provider-route-unrecorded','provider-route-missing','dns-not-found'],
 pressure:['source-storage-pressure'],
 unverified:['notification-delivery-unverified','local-delivery-unverified','cloud-storage-unverified','dns-expected-target-unknown'],
 stale:['dependency-observation-stale'],
 changed:['checks-input-changed','draft-changed','target-changed','postgres-restarted'],
 expired:['verification-expired','lease-expired','effect-outcome-unknown'],
 cancelled:['cancelled'], direct:['direct-no-cloud-source']
};
// B host reasons are fixed public codes; arbitrary host errors stay hidden.
const hostReasonGroups = {"pending":["workspace_busy","configuration_transaction","runtime_transition","credential_rotation"],"unavailable":["workspace_unavailable","managed_configuration_unavailable","frozen_artifact_unavailable","runtime_binding_unavailable","runtime_not_observed","receipt_unknown","receipt_capacity"],"mismatch":["desired_not_applied","secret_not_applied","policy_not_applied","runtime_ambiguous","runtime_not_healthy","runtime_binding_mismatch","receipt_scope_mismatch"],"changed":["configuration_changed","secret_changed","deployment_changed","artifact_changed","policy_changed","runtime_binding_changed","runtime_changed"],"expired":["receipt_expired"],"authentication":["authorization_changed"]};
const reasonKeys = new Map([...Object.entries(reasonGroups),...Object.entries(hostReasonGroups)].flatMap(([key,codes])=>codes.map(code=>[code,key])));
// C row reasons keep the exact Store verificationCheckReason closed set.
const requiredCheckReasons = new Set(["checks-pending","checks-recorded","checks-unavailable","checks-input-changed","checks-response-invalid","checks-capacity","policy-observed","policy-mismatch","limits-unconfirmed","source-not-selected","source-config-mismatch","source-draining","source-authentication","source-rate-limited","source-missing","source-response-invalid","source-unavailable","source-access-observed","source-status-observed","source-storage-pressure","source-route-observed","source-route-missing","source-route-mismatch","provider-route-observed","provider-route-unrecorded","provider-route-missing","provider-route-conflict","provider-route-unavailable","provider-route-not-selected","provider-authentication","provider-rate-limited","provider-destination-pending","provider-response-invalid","native-projection-observed","native-projection-mismatch","native-projection-unavailable","target-not-selected","dns-observed","dns-not-found","dns-mismatch","dns-unavailable","dns-expected-target-unknown","dependencies-recently-observed","dependencies-unavailable","dependencies-not-observed","dependency-observation-stale","authorization-observed","notification-delivery-unverified","local-delivery-unverified","cloud-storage-unverified","direct-no-cloud-source","notification-not-selected"]);
let language = 'en', busy = false, closed = false, denied = false, generation = 0, status = null;
let metadata = null, sources = [], targets = [], run = null, identity = null, intended = null;
let confirmed = null, startConfirmed = null, mustRead = false, lastVersion = 0, lastAttempt = 0, expiryTimer;
const controllers = new Set();
const object = v => v !== null && typeof v === 'object' && !Array.isArray(v);
const integer = v => Number.isSafeInteger(v) && v >= 1 && v < Number.MAX_SAFE_INTEGER;
const timestamp = v => typeof v === 'string' && /^\d{4}-\d\d-\d\dT\d\d:\d\d:\d\d(?:\.\d+)?(?:Z|[+-]\d\d:\d\d)$/.test(v) && Number.isFinite(Date.parse(v));
const validID = v => typeof v === 'string' && uuidPattern.test(v);
const w = key => setupChecksWords[language].text[key];
const format = (key,values={}) => w(key).replace(/\{([a-zA-Z]+)\}/g,(_,name)=>String(values[name] ?? ''));
const words = group => setupChecksWords[language][group];
function invalid(){ throw new Error('invalid-response'); }
function knownReason(value){ return typeof value === 'string' && reasonKeys.has(value) ? value : ''; }
function reasonText(value){
 const key = reasonKeys.get(value);
 return key ? words('reasons')[key]+' ('+value+')' : words('reasons').unclassified;
}
function parseCheck(value,attempt){
 if(!object(value) || checkLayers[value.name] !== value.layer || !checkStates.has(value.state) ||
    !requiredCheckReasons.has(value.reason) || !timestamp(value.started_at) || !timestamp(value.checked_at) ||
    Date.parse(value.checked_at)<Date.parse(value.started_at) || Date.parse(value.started_at)<Date.parse(attempt.started_at)-5000 ||
    Date.parse(value.checked_at)>Date.parse(attempt.finished_at)+5000 ||
    value.state==='passed' && passedReasons[value.name]!==value.reason) invalid();
 const out = {name:value.name,layer:value.layer,state:value.state,reason:value.reason,started_at:value.started_at,checked_at:value.checked_at};
 if(value.observed_at != null){
  if(!timestamp(value.observed_at)||Date.parse(value.observed_at)>Date.parse(value.checked_at)) invalid();
  out.observed_at=value.observed_at;
 }
 if((value.source_id || '')!=='' || (value.generation || '')!==''){
  if(!validID(value.source_id)||!validID(value.generation)) invalid();
  out.source_id=value.source_id;out.generation=value.generation;
 }
 if(value.route_revision != null){
  if(!out.source_id||!Number.isSafeInteger(value.route_revision)||value.route_revision<0||value.route_revision>=Number.MAX_SAFE_INTEGER) invalid();
  out.route_revision=value.route_revision;
 }
 if(value.projection_revision){
  if(!validID(value.projection_revision)) invalid();
  out.projection_revision=value.projection_revision;
 }
 if(value.capacity_bytes != null){
  if(!Number.isSafeInteger(value.capacity_bytes)||value.capacity_bytes<1) invalid();
  out.capacity_bytes=value.capacity_bytes;
 }
 if(value.used_bytes != null){
  if(!out.capacity_bytes||!Number.isSafeInteger(value.used_bytes)||value.used_bytes<0||value.used_bytes>out.capacity_bytes) invalid();
  out.used_bytes=value.used_bytes;
 }
 return out;
}
function parseAttempt(value,version){
 if(value===null) return null;
 if(!object(value)||!integer(value.attempt)||value.attempt>128||!integer(value.version)||value.version>version||
    !['observing','recorded','unknown'].includes(value.state)||value.historical!==true||!timestamp(value.started_at)||
    !Array.isArray(value.checks)) invalid();
 if(value.state==='observing'){
  if(value.finished_at!==null||value.checks.length!==0) invalid();
 } else if(!timestamp(value.finished_at)||Date.parse(value.finished_at)<Date.parse(value.started_at)) invalid();
 if(value.state==='recorded'&&value.checks.length!==10 || value.checks.length!==0&&value.checks.length!==10) invalid();
 const out={attempt:value.attempt,version:value.version,state:value.state,reason:knownReason(value.reason),historical:true,started_at:value.started_at,finished_at:value.finished_at,checks:[]};
 out.checks=value.checks.map(check=>parseCheck(check,out));
 if(new Set(out.checks.map(check=>check.name)).size!==out.checks.length) invalid();
 return out;
}
function parseView(payload,expected,checksResponse=false){
 if(!object(payload)||payload.schema!==(checksResponse?'anas.mail-verification-checks/v1':'anas.mail-verification-run/v1')) invalid();
 const value=payload.verification;
 if(!object(value)||value.operation_id!==expected||!operationPattern.test(value.operation_id)||
    !integer(value.revision)||!integer(value.version)||!runStates.has(value.state)||!runStates.has(value.persisted_state)||
    value.enabled!==false||value.can_enable!==false||typeof value.requires_revalidation!=='boolean'||
    !['created_at','updated_at','expires_at','checked_at'].every(key=>timestamp(value[key]))||
    Date.parse(value.expires_at)<=Date.parse(value.created_at)||!Array.isArray(value.steps)||value.steps.length!==15||
    !Array.isArray(value.effects)||value.effects.length>3) invalid();
 const steps=value.steps.map(step=>{
  if(!object(step)||stepLayers[step.name]!==step.layer||!new Set(['pending',...checkStates]).has(step.state)||
     !integer(step.version)||step.version>value.version||!timestamp(step.checked_at)) invalid();
  return {name:step.name,layer:step.layer,state:step.state,reason:knownReason(step.reason),version:step.version,checked_at:step.checked_at};
 });
 if(new Set(steps.map(step=>step.name)).size!==15) invalid();
 if(value.binding_observed_at!==null&&!timestamp(value.binding_observed_at)) invalid();
 if(value.observed_binding != null && !object(value.observed_binding)) invalid();
 const observed=parseAttempt(value.observed_checks,value.version);
 const out={operation_id:value.operation_id,revision:value.revision,version:value.version,state:value.state,persisted_state:value.persisted_state,
  reason:knownReason(value.reason),created_at:value.created_at,updated_at:value.updated_at,expires_at:value.expires_at,checked_at:value.checked_at,
  binding_observed_at:value.binding_observed_at,hasBinding:object(value.observed_binding)&&value.binding_observed_at!==null,
  requires_revalidation:value.requires_revalidation,hasEffects:value.effects.length>0,steps,observed_checks:observed};
 if(checksResponse){
  if(!observed||observed.state!=='recorded'||out.state!=='waiting-producers'||out.persisted_state!=='waiting-producers'||
     !Array.isArray(payload.checks)||payload.checks.length!==10||
     JSON.stringify(payload.checks.map(check=>parseCheck(check,observed)))!==JSON.stringify(observed.checks)) invalid();
 }
 return out;
}
function pinView(value){
 if(identity&&(value.operation_id!==identity.operation_id||value.revision!==identity.revision||
    value.created_at!==identity.created_at||value.expires_at!==identity.expires_at)) invalid();
 if(intended&&(value.operation_id!==intended.operation_id||value.revision!==intended.revision)) invalid();
 if(value.version<lastVersion||value.observed_checks&&value.observed_checks.attempt<lastAttempt) invalid();
 identity={operation_id:value.operation_id,revision:value.revision,created_at:value.created_at,expires_at:value.expires_at};
 lastVersion=value.version;lastAttempt=Math.max(lastAttempt,value.observed_checks?.attempt||0);
 run=value;mustRead=false;clearConfirmation();
 clearTimeout(expiryTimer);
 expiryTimer=setTimeout(()=>render(),Math.max(0,Math.min(2147483647,Date.parse(value.expires_at)-Date.now()+1)));
}
function clearConfirmation(){ confirmed=null;$('confirm').checked=false; }
function clearStart(){ startConfirmed=null;$('start-consent').checked=false; }
function runKey(value=run){ return value?JSON.stringify([value.operation_id,value.revision,value.version,value.state,value.expires_at,value.binding_observed_at,value.hasEffects]):''; }
function live(value=run){ return !!value&&!value.hasEffects&&!terminalStates.has(value.state)&&value.requires_revalidation&&Date.parse(value.expires_at)>Date.now(); }
function canAction(kind,value=run){
 if(!live(value)) return false;
 if(kind==='cancel') return true;
 if(value.state==='observing') return false;
 return kind==='recheck'||kind==='checks'&&value.state==='waiting-producers'&&value.hasBinding;
}
function startSelection(){
 if(!metadata||!integer(metadata.revision)) return null;
 const source=$('source').value, target=$('mailbox').value;
 if(source!==''&&!sources.some(x=>x.id===source)||metadata.direct&&source!=='') return null;
 const chosen=target===''?{mailbox_id:'',address:''}:targets.find(x=>x.key===target);
 return chosen?{revision:metadata.revision,source_id:source,mailbox_id:chosen.mailbox_id,address:chosen.address}:null;
}
function resetRun(){
 run=null;identity=null;intended=null;lastVersion=0;lastAttempt=0;mustRead=false;
 clearTimeout(expiryTimer);clearConfirmation();clearStart();
}
function clearAll(){
 resetRun();metadata=null;sources=[];targets=[];$('operation').value='';$('source').replaceChildren();$('mailbox').replaceChildren();
}
function fail(error,seq){
 if(seq!==generation||closed)return;
 clearConfirmation();
 if(error?.status===401||error?.status===403){
  denied=true;generation++;controllers.forEach(c=>c.abort());clearAll();status='forbidden';
 }else{
  run=null;mustRead=operationPattern.test($('operation').value);
  status=error?.status===409?'changed':error?.message==='invalid-response'?'invalid':mustRead?'unknown':'unavailable';
 }
}
async function request(path,body,timeout,seq){
 const controller=new AbortController();controllers.add(controller);
 const timer=setTimeout(()=>controller.abort(),timeout);
 try{
  const response=await fetch(path,{method:body===undefined?'GET':'POST',credentials:'same-origin',cache:'no-store',
   headers:body===undefined?{Accept:'application/json'}:{Accept:'application/json','Content-Type':'application/json'},
   body:body===undefined?undefined:JSON.stringify(body),signal:controller.signal});
  // Consume the real error body within the same request window too. Never put
  // its contents, arbitrary error strings, credentials or query URLs in the UI.
  const raw=await response.text();
  if(seq!==generation||closed)throw new Error('stale-page');
  if(!response.ok){const error=new Error('request-rejected');error.status=response.status;throw error;}
  if(raw.length>262144)invalid();
  let result;try{result=JSON.parse(raw);}catch{invalid();}return result;
 }finally{clearTimeout(timer);controllers.delete(controller);}
}
async function job(callback){
 if(busy||closed||denied)return;
 busy=true;const seq=generation;render();
 try{await callback(seq);}catch(error){fail(error,seq);}finally{busy=false;if(!closed)render();}
}
function option(select,value,text){const item=document.createElement('option');item.value=value;item.textContent=text;select.append(item);}
function refreshChoices(){
 const source=$('source').value,target=$('mailbox').value;
 $('source').replaceChildren();$('mailbox').replaceChildren();
 option($('source'),'',metadata?.direct?w('direct'):w('none'));option($('mailbox'),'',w('none'));
 if(!metadata?.direct)for(const value of sources)option($('source'),value.id,value.id+' · '+value.domains+' · '+words('states')[value.mode]);
 for(const value of targets)option($('mailbox'),value.key,value.address);
 if(sources.some(x=>x.id===source)&&!metadata?.direct)$('source').value=source;
 if(targets.some(x=>x.key===target))$('mailbox').value=target;
}
function parseMetadata(setup,ingress,mailboxes){
 if(!object(setup)||!object(setup.state)||!integer(setup.state.revision)||!object(setup.state.draft)||
    !['worker-r2','cloud-relay','vps-direct','direct'].includes(setup.state.draft.inbound)||
    !object(ingress)||!Array.isArray(ingress.sources)||ingress.sources.length>8||
    !object(mailboxes)||!Array.isArray(mailboxes.mailboxes)||mailboxes.mailboxes.length>1000)invalid();
 const nextSources=[],nextTargets=[];
 for(const source of ingress.sources){
  if(!object(source)||!validID(source.id)||!['active','draining'].includes(source.mode)||!Array.isArray(source.domains)||source.domains.length>64)invalid();
  if(source.domains.some(x=>typeof x!=='string'||x.length>253)||nextSources.some(x=>x.id===source.id))invalid();
  nextSources.push({id:source.id,domains:source.domains.join(', '),mode:source.mode});
 }
 for(const box of mailboxes.mailboxes){
  if(!object(box)||!validID(box.id)||!Array.isArray(box.addresses)||box.addresses.length>1000)invalid();
  if(box.status!=='ready')continue;
  for(const address of box.addresses){
   if(typeof address!=='string'||address.length<3||address.length>254||/[\x00-\x20\x7f]/.test(address)||!address.includes('@'))continue;
   const key=box.id+' '+address;if(nextTargets.some(x=>x.key===key))invalid();
   nextTargets.push({key,mailbox_id:box.id,address});
  }
 }
 return {metadata:{revision:setup.state.revision,direct:setup.state.draft.inbound==='direct'},sources:nextSources,targets:nextTargets};
}
async function load(){
 await job(async seq=>{
  clearStart();status='loading';render();
  // A source status observation is intentionally separate from history reads.
  const values=await Promise.all([request('/api/setup',undefined,30000,seq),request('/api/ingress',undefined,30000,seq),request('/api/mailboxes',undefined,30000,seq)]);
  const result=parseMetadata(...values);metadata=result.metadata;sources=result.sources;targets=result.targets;refreshChoices();status='loaded';
 });
}
async function history(){
 const id=$('operation').value;if(!operationPattern.test(id))return;
 await job(async seq=>{
  clearConfirmation();status='reading';render();
  const value=parseView(await request('/api/setup/verification?operation_id='+id,undefined,30000,seq),id);
  pinView(value);status='runOnly';
 });
}
async function start(){
 const chosen=startSelection();
 if(!chosen||run||intended||mustRead||!$('start-consent').checked||JSON.stringify(chosen)!==startConfirmed)return;
 await job(async seq=>{
  const bytes=crypto.getRandomValues(new Uint8Array(16));
  const id='verify-'+Array.from(bytes,x=>x.toString(16).padStart(2,'0')).join('');
  intended={operation_id:id,...chosen};$('operation').value=id;clearStart();status='waiting';render();
  const value=parseView(await request('/api/setup/verification',intended,40000,seq),id);
  pinView(value);status='recorded';
 });
}
async function action(kind){
 if(!confirmed||confirmed!==runKey()||!$('confirm').checked||mustRead||!canAction(kind))return;
 const before=run,confirmation=confirmed;
 await job(async seq=>{
  clearConfirmation();status='reading';render();
  const current=parseView(await request('/api/setup/verification?operation_id='+before.operation_id,undefined,30000,seq),before.operation_id);
  pinView(current);
  if(confirmation!==runKey()||!canAction(kind)){status='changed';return;}
  status='waiting';render();
  const payload=await request('/api/setup/verification/'+kind,{operation_id:current.operation_id,version:current.version},kind==='checks'?145000:kind==='recheck'?40000:30000,seq);
  const next=parseView(payload,current.operation_id,kind==='checks');
  if(kind==='checks'&&(next.version!==current.version+2||next.observed_checks.version!==current.version+1||
     next.observed_checks.attempt!==(current.observed_checks?.attempt||0)+1))invalid();
  if(kind!=='checks'&&next.version<current.version)invalid();
  pinView(next);status='recorded';
 });
}
function field(parent,label,value){
 const dt=document.createElement('dt'),dd=document.createElement('dd');dt.textContent=label;dd.textContent=value===null||value===undefined?w('notRecorded'):String(value);parent.append(dt,dd);
}
function resultArticle(value,check=false){
 const article=document.createElement('article');article.dataset[check?'checkName':'stepName']=value.name;
 const h=document.createElement('h3');h.textContent=words('names')[value.name];article.append(h);
 const dl=document.createElement('dl');field(dl,w('state'),words('states')[value.state]);field(dl,w('reason'),reasonText(value.reason));field(dl,w('layer'),words('layers')[value.layer]);
 if(check){
  field(dl,w('started'),value.started_at);field(dl,w('checked'),value.checked_at);
  for(const [key,label]of Object.entries({observed_at:'observed',source_id:'sourceID',generation:'generation',route_revision:'routeRevision',projection_revision:'projectionRevision',capacity_bytes:'capacity',used_bytes:'used'}))
   if(value[key]!==undefined)field(dl,w(label),value[key]);
 }else{field(dl,w('version'),value.version);field(dl,w('checked'),value.checked_at);}
 article.append(dl);
 if(value.state==='passed'){const note=document.createElement('p');note.textContent=w('passBoundary');article.append(note);}
 return article;
}
function render(){
 const text=setupChecksWords[language].text;document.documentElement.lang=language;$('language').value=language;
 $('title').textContent=text.title;
 for(const element of document.querySelectorAll('[data-word]'))element.textContent=text[element.dataset.word];
 for(const [id,path]of [['back','/setup'],['canary-link','/setup/canary'],['inbound-link','/setup/inbound']])$(id).href=path+'?lang='+encodeURIComponent(language)+(id==='back'?'#step-verify':'');
 $('status').textContent=status?text[status]:'';$('draft').textContent=metadata?format('draftSummary',{revision:metadata.revision}):'';
 const locked=busy||closed||denied;
 $('load').disabled=locked;$('new').disabled=locked;
 $('start-form').hidden=!!run||!!intended||mustRead;
 $('source').disabled=locked||!!metadata?.direct;$('mailbox').disabled=locked;
 $('start-consent').disabled=locked||!metadata;
 $('start').disabled=locked||!!run||!!intended||mustRead||!startConfirmed||startConfirmed!==JSON.stringify(startSelection())||!$('start-consent').checked;
 $('operation').disabled=locked;$('read').disabled=locked||!operationPattern.test($('operation').value);
 $('confirm').disabled=locked||!live()||mustRead;
 $('confirmation').textContent=run?format('confirmation',{operation:run.operation_id,revision:run.revision,version:run.version}):'';
 for(const kind of ['recheck','checks','cancel'])$(kind).disabled=locked||mustRead||!canAction(kind)||confirmed!==runKey()||!$('confirm').checked;
 $('run').replaceChildren();$('attempt').replaceChildren();$('observations').replaceChildren();$('stages').replaceChildren();
 $('target-note').textContent=run?text.originalTarget:'';$('revalidation').textContent=run?(run.hasEffects?text.historyOnly:!live()?text.terminal:text.requiresRevalidation):'';
 $('attempt-note').textContent=run?.observed_checks?text.attemptHistory:run?text.noAttempt:'';
 if(!run)return;
 for(const [key,label]of Object.entries({operation_id:'operation',revision:'revision',version:'version',state:'state',persisted_state:'persistedState',reason:'reason',created_at:'created',updated_at:'updated',expires_at:'expires',checked_at:'checked',binding_observed_at:'bindingTime'}))
  field($('run'),text[label],key==='state'||key==='persisted_state'?words('states')[run[key]]:key==='reason'?reasonText(run[key]):run[key]);
 for(const name of Object.keys(stepLayers))$('stages').append(resultArticle(run.steps.find(x=>x.name===name)));
 const attempt=run.observed_checks;
 if(attempt){
  for(const [key,label]of Object.entries({attempt:'attempt',version:'attemptVersion',state:'state',reason:'reason',started_at:'started',finished_at:'finished'}))
   field($('attempt'),text[label],key==='state'?words('states')[attempt[key]]:key==='reason'?reasonText(attempt[key]):attempt[key]);
  for(const name of Object.keys(checkLayers)){const check=attempt.checks.find(x=>x.name===name);if(check)$('observations').append(resultArticle(check,true));}
 }
}
$('start-form').addEventListener('submit',event=>event.preventDefault());
for(const id of ['source','mailbox'])$(id).addEventListener('change',()=>{clearStart();render();});
$('start-consent').addEventListener('change',()=>{startConfirmed=$('start-consent').checked?JSON.stringify(startSelection()):null;render();});
$('confirm').addEventListener('change',()=>{confirmed=$('confirm').checked&&live()?runKey():null;render();});
$('operation').addEventListener('input',()=>{resetRun();status=null;render();});
$('language').addEventListener('change',()=>{if(Object.hasOwn(setupChecksWords,$('language').value)){language=$('language').value;refreshChoices();render();}});
$('load').addEventListener('click',load);$('read').addEventListener('click',history);$('start').addEventListener('click',start);
$('new').addEventListener('click',()=>{if(busy||closed||denied)return;resetRun();$('operation').value='';status=null;render();});
for(const kind of ['recheck','checks','cancel'])$(kind).addEventListener('click',()=>action(kind));
addEventListener('pagehide',()=>{closed=true;generation++;controllers.forEach(c=>c.abort());clearAll();busy=false;status=null;render();});
const requested=new URLSearchParams(location.search).get('lang');
if(Object.hasOwn(setupChecksWords,requested))language=requested;
refreshChoices();render();load();
})();
