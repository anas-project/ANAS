// TEST_CASES: MAILMOD-T-120
// Controlled real browser DOM/API only. No provider, PG, SMTP or deployed claim.
import {after,before,test} from 'node:test';
import assert from 'node:assert/strict';
import {readFile} from 'node:fs/promises';
import vm from 'node:vm';
import {chromium,expect} from '@playwright/test';

const ui=new URL('../../modules/mail/service/ui/',import.meta.url),origin='https://mail.example.test',base='/api/ingress/switch';
const uid=n=>String(n).padStart(8,'0')+'-1111-4111-8111-111111111111';
const from=uid(1),fromGeneration=uid(2),target=uid(3),targetGeneration=uid(4),owner=uid(5),mailbox=uid(6),actor=uid(7);
const oldID='verify-'+'a'.repeat(32),addresses=['alpha@example.test','beta@example.test'];
const actions=['target-local','destination','close-old-public','target-public','verify-public','close-old-local'];
const states=['target-local-confirmed','destination-confirmed','old-public-closed','target-public-confirmed','public-path-confirmed','complete'];
const words=vm.runInNewContext((await readFile(new URL('setup-source-switch-words.js',ui),'utf8'))+'\nsourceSwitchWords');
let browser;
before(async()=>{browser=await chromium.launch({headless:true,executablePath:process.env.PLAYWRIGHT_CHROMIUM_EXECUTABLE_PATH});});
after(async()=>{await browser?.close();});
const clone=v=>JSON.parse(JSON.stringify(v));

async function fixture({language='en',path='/setup/source-switch'}={}){
  const context=await browser.newContext(),page=await context.newPage(),requests=[],posts=[],errors=[],unexpected=[];
  let seq=Date.now(),id=100,lost='',hold=null,readHook=null,replyHook=null,sourceHook=null,stepMode='observed',readbackMode='history-only';
  const statuses=new Map(),tick=()=>new Date(++seq).toISOString(),created=tick();
  const state={operation_id:oldID,version:1,from_source_id:from,from_generation:fromGeneration,target_source_id:target,target_generation:targetGeneration,original_actor:owner,state:'pending',reason:'explicit-switch-pending',requires_revalidation:true,created_at:created,updated_at:created,checked_at:created,children:addresses.map((address,n)=>({address,mailbox_id:uid(10+n),state:'pending',reason:'target-local-pending',updated_at:created,completed_at:null,allowed_actions:['target-local'],steps:[]}))};
  const sources=[{id:from,generation:fromGeneration,provider:'worker-r2',mode:'draining',domains:['example.test']},{id:target,generation:targetGeneration,provider:'cloud-relay',mode:'active',domains:['example.test']}];
  const reply=(route,value,status=200)=>route.fulfill({status,contentType:'application/json',body:JSON.stringify(value)});
  const current=()=>{state.checked_at=tick();return{schema:'anas.mail-source-switch/v1',switch:clone(state)};};
  const update=()=>{state.version++;state.updated_at=tick();state.checked_at=tick();};
  function observe(c,action){const n=actions.indexOf(action);c.state=states[n];c.reason=n===5?'switch-complete':states[n];c.allowed_actions=n===5?[]:[actions[n+1]];c.updated_at=tick();if(n===5)c.completed_at=tick();if(state.children.every(v=>v.state==='complete')){state.state='complete';state.reason='switch-complete';state.requires_revalidation=false;}update();}
  const addOriginal=(c,action,clientID,status)=>{const s={operation_id:clientID,step_id:uid(++id),action,actor,state:status,reason:status==='observed'?'step-observed':status==='unknown'?'original-outcome-unknown':'external-outcome-pending',started_at:tick(),finished_at:status==='observed'?tick():null,readbacks:[]};c.steps.push(s);if(status==='observed')observe(c,action);else{c.allowed_actions=status==='prepared'?[]:['reconcile'];update();}return s;};
  await page.addInitScript(()=>{globalThis.switchTestTimers=[];const set=globalThis.setTimeout;globalThis.setTimeout=function(fn,ms,...args){globalThis.switchTestTimers.push(ms);return set(fn,ms,...args);};});
  page.on('pageerror',e=>errors.push(e.message));
  await context.route('**/*',async route=>{
    const request=route.request(),url=new URL(request.url()),method=request.method();requests.push({path:url.pathname,query:url.search,method});
    if(url.origin!==origin){unexpected.push('external');return route.abort('blockedbyclient');}
    if(url.pathname===path)return route.fulfill({contentType:'text/html',body:await readFile(new URL(path==='/setup'?'setup.html':'setup-source-switch.html',ui),'utf8')});
    if(url.pathname.startsWith('/assets/'))return route.fulfill({contentType:url.pathname.endsWith('.js')?'text/javascript':'text/css',body:await readFile(new URL(url.pathname.slice(8),ui),'utf8')});
    const status=statuses.get(method+':'+url.pathname);
    if(status)return reply(route,{error:status===401?'session-unavailable':'administrator-required'},status);
    if(url.pathname==='/api/ingress'){assert.equal(method,'GET');const value={sources:clone(sources),public_ready:false};if(sourceHook)sourceHook(value);return reply(route,value);}
    if(url.pathname==='/api/setup')return reply(route,{language,enabled:false,state:{revision:7,draft:{inbound:'direct',domain:'example.test',limits_confirmed:true,limits:{additional_mailboxes:2,aliases:3,mailbox_bytes:2147483648,messages_per_minute:30,cloud_bytes:2147483648,delivered_days:7},outbound:{provider:'direct'}}},checks:{},outbound_status:'unverified'});
    if(path==='/setup'&&url.pathname.startsWith('/api/'))return reply(route,{error:'not-observed'},503);
    if(url.pathname==='/api/ingress/switches'){assert.equal(method,'GET');assert.equal(url.search,'');return reply(route,{schema:'anas.mail-source-switch-history/v1',switches:[current().switch]});}
    if(url.pathname===base&&method==='GET'){
      assert.deepEqual([...url.searchParams.keys()],['operation_id']);assert.equal(url.searchParams.get('operation_id'),state.operation_id);
      const value=current();if(readHook)readHook(value);
      if(hold){const pending=hold;hold=null;await pending;}
      try{return await reply(route,value);}catch(error){if(context.pages().includes(page)&&!page.isClosed())return;throw error;}
    }
    if(method==='POST'&&(url.pathname===base||url.pathname===base+'/step')){
      assert.equal(url.search,'');assert.equal(request.headers()['content-type'],'application/json');const input=request.postDataJSON();posts.push({path:url.pathname,input:clone(input)});
      if(url.pathname===base){
        assert.deepEqual(Object.keys(input).sort(),['operation_id','from_source_id','from_generation','target_source_id','target_generation','addresses'].sort());
        assert.match(input.operation_id,/^verify-[a-f0-9]{32}$/);assert.equal(input.from_source_id,from);assert.equal(input.from_generation,fromGeneration);assert.equal(input.target_source_id,target);assert.equal(input.target_generation,targetGeneration);assert.deepEqual(input.addresses,addresses);
        state.operation_id=input.operation_id;update();
        if(lost==='start'){lost='';return route.abort('failed');}
      }else{
        assert.deepEqual(Object.keys(input).sort(),['operation_id','version','address','action','step_operation_id'].sort());assert.equal(input.operation_id,state.operation_id);assert.equal(input.version,state.version);
        const c=state.children.find(v=>v.address===input.address);assert.ok(c);assert.ok(c.allowed_actions.includes(input.action));
        if(input.action==='reconcile'){
          const original=c.steps.find(v=>v.operation_id===input.step_operation_id);assert.ok(original);assert.notEqual(input.step_operation_id,original.step_id);assert.ok(['issued','unknown'].includes(original.state));
          const readback={readback_id:uid(++id),request_version:input.version,actor,state:readbackMode,reason:readbackMode==='history-only'?'history-only':readbackMode==='reading'?'readback-pending':'original-outcome-observed',started_at:tick(),finished_at:readbackMode==='reading'?null:tick(),advanced_child:readbackMode==='observed'};
          original.readbacks.push(readback);update();if(readbackMode==='observed'){original.state='observed';original.finished_at=tick();observe(c,original.action);}
          if(lost==='reconcile'){lost='';return route.abort('failed');}
        }else{
          assert.match(input.step_operation_id,/^verify-[a-f0-9]{32}$/);assert.ok(!state.children.flatMap(v=>v.steps).some(v=>v.operation_id===input.step_operation_id));
          addOriginal(c,input.action,input.step_operation_id,lost==='step'?'unknown':stepMode);
          if(lost==='step'){lost='';return route.abort('failed');}
        }
      }
      const value=current();if(replyHook)replyHook(value);return reply(route,value,202);
    }
    unexpected.push(method+' '+url.pathname);return route.abort('blockedbyclient');
  });
  await page.goto(origin+path+'?lang='+language);await expect(page.locator('#title')).toHaveText(path==='/setup'?/.+/:words[language].title);
  return{context,page,state,sources,requests,posts,errors,unexpected,update,addOriginal,close:async()=>{await context.close();assert.deepEqual(errors,[]);assert.deepEqual(unexpected,[]);},setStatus:(method,path,status)=>status?statuses.set(method+':'+path,status):statuses.delete(method+':'+path),setLost:v=>{lost=v;},setReadHook:f=>{readHook=f;},setReplyHook:f=>{replyHook=f;},setSourceHook:f=>{sourceHook=f;},setStepMode:v=>{stepMode=v;},setReadbackMode:v=>{readbackMode=v;},holdRead:()=>{let release;hold=new Promise(r=>{release=r;});return release;}};
}
async function select(f){await f.page.locator('#load-sources').click();await expect(f.page.locator('#status')).toHaveText(words.en.sourcesLoaded);await f.page.locator('#from-source').selectOption(from);await f.page.locator('#target-source').selectOption(target);await f.page.locator('#addresses').fill(addresses.join('\n'));await f.page.locator('#start-consent').check();await expect(f.page.locator('#start')).toBeEnabled();}
async function read(f){await f.page.locator('#operation').fill(f.state.operation_id);await f.page.locator('#read').click();await expect(f.page.locator('#status')).toHaveText(words.en.historyObserved);}
async function confirmStep(f,action){await f.page.locator('#step-consent').check();await f.page.locator('#action-'+action).click();await expect(f.page.locator('#status')).toHaveText(words.en.accepted);}

test('R062 source switch: all eight languages and zero automatic requests',async t=>{
  const keys=Object.keys(words.en).sort();assert.equal(keys.length,117);
  for(const language of ['en','zh-CN','zh-TW','de','es','fr','ja','ko'])await t.test(language,async()=>{assert.deepEqual(Object.keys(words[language]).sort(),keys);assert.ok(Object.values(words[language]).every(v=>typeof v==='string'&&v));const f=await fixture({language});try{await expect(f.page.locator('#reconcile-note')).toHaveText(words[language].reconcileNote);await expect(f.page.locator('#start')).toBeDisabled();assert.equal(f.requests.filter(v=>v.path.startsWith('/api/')).length,0);}finally{await f.close();}});
});

test('R062 source switch: exact start and no implicit step',async()=>{const f=await fixture();try{await select(f);await f.page.locator('#start').click();await expect(f.page.locator('#status')).toHaveText(words.en.accepted);assert.equal(f.posts.length,1);assert.match(f.posts[0].input.operation_id,/^verify-[a-f0-9]{32}$/);assert.equal(f.posts[0].input.addresses.length,2);await expect(f.page.locator('#operation-result')).toContainText(f.posts[0].input.operation_id);await expect(f.page.locator('#action-target-local')).toBeDisabled();assert.equal(f.requests.filter(v=>v.path==='/api/ingress').length,2);await expect(f.page.locator('#start')).toBeDisabled();}finally{await f.close();}});

test('R062 source switch: six separate confirmations preserve each address boundary',async()=>{const f=await fixture();try{await read(f);for(const action of actions){const before=f.posts.length;await confirmStep(f,action);assert.equal(f.posts.length,before+1);assert.equal(f.posts.at(-1).input.address,addresses[0]);await expect(f.page.locator('#step-consent')).not.toBeChecked();}await expect(f.page.locator('#child-result')).toContainText(words.en['child-complete']);assert.equal(f.state.children[1].state,'pending');assert.equal(f.state.state,'pending');assert.equal(new Set(f.posts.map(v=>v.input.step_operation_id)).size,6);await f.page.locator('#child-address').selectOption(addresses[1]);await expect(f.page.locator('#action-target-local')).toBeDisabled();assert.equal(f.posts.length,6);}finally{await f.close();}});

test('R062 source switch: accepted pending is not completion or automatic replay',async()=>{const f=await fixture();try{f.setStepMode('issued');await read(f);await confirmStep(f,'target-local');await expect(f.page.locator('#steps')).toContainText(words.en['step-issued']);await expect(f.page.locator('#child-result')).toContainText(words.en['child-pending']);await expect(f.page.locator('#reconcile')).toBeEnabled();await expect(f.page.locator('#action-destination')).toBeHidden();assert.equal(f.posts.length,1);await f.page.locator('#load-history').click();await expect(f.page.locator('#status')).toHaveText(words.en.historyLoaded);assert.equal(f.posts.length,1);}finally{await f.close();}});

test('R062 source switch: lost step reply permits original-ID readback only',async()=>{const f=await fixture();try{await read(f);f.setLost('step');await f.page.locator('#step-consent').check();await f.page.locator('#action-target-local').click();await expect(f.page.locator('#status')).toHaveText(words.en.unknown);const original=f.posts[0].input.step_operation_id;await expect(f.page.locator('#pending-record')).toContainText(original);assert.equal(f.posts.length,1);await f.page.locator('#read').click();await expect(f.page.locator('#status')).toHaveText(words.en.historyObserved);await expect(f.page.locator('#reconcile')).toBeEnabled();await f.page.locator('#reconcile').click();await expect(f.page.locator('#status')).toHaveText(words.en.reconcileObserved);assert.equal(f.posts.length,2);assert.deepEqual([f.posts[1].input.action,f.posts[1].input.step_operation_id],['reconcile',original]);assert.equal(f.state.children[0].state,'pending');await expect(f.page.locator('#steps')).toContainText(words.en['readback-history-only']);await expect(f.page.locator('#steps')).toContainText(words.en.no);assert.equal(f.state.children[0].steps.length,1);}finally{await f.close();}});

test('R062 source switch: lost start retains original ID and prevents another start',async()=>{const f=await fixture();try{await select(f);f.setLost('start');await f.page.locator('#start').click();await expect(f.page.locator('#status')).toHaveText(words.en.unknown);const id=f.posts[0].input.operation_id;await expect(f.page.locator('#operation')).toHaveValue(id);await f.page.locator('#new-selection').click();await expect(f.page.locator('#pending-record')).toContainText(id);await f.page.locator('#addresses').fill(addresses.join('\n'));await f.page.locator('#start-consent').check();await expect(f.page.locator('#start')).toBeDisabled();assert.equal(f.posts.length,1);}finally{await f.close();}});

test('R062 source switch: current selection and version must survive the fresh read',async t=>{
  await t.test('source generation changed',async()=>{const f=await fixture();try{await select(f);f.setSourceHook(v=>{v.sources[1].generation=uid(91);});await f.page.locator('#start').click();await expect(f.page.locator('#status')).toHaveText(words.en.changed);assert.equal(f.posts.length,0);}finally{await f.close();}});
  await t.test('version advanced',async()=>{const f=await fixture();try{await read(f);f.update();await f.page.locator('#step-consent').check();await f.page.locator('#action-target-local').click();await expect(f.page.locator('#status')).toHaveText(words.en.changed);assert.equal(f.posts.length,0);await expect(f.page.locator('#step-consent')).not.toBeChecked();}finally{await f.close();}});
  await t.test('immutable tuple changed',async()=>{const f=await fixture();try{await read(f);f.setReadHook(v=>{v.switch.target_generation=uid(91);});await f.page.locator('#read').click();await expect(f.page.locator('#status')).toHaveText(words.en.changed);assert.equal(f.posts.length,0);await expect(f.page.locator('#operation-result')).toBeEmpty();}finally{await f.close();}});
  await t.test('regression survives a previous read failure',async()=>{const f=await fixture();try{f.state.version=8;await read(f);f.setStatus('GET',base,503);await f.page.locator('#read').click();await expect(f.page.locator('#status')).toHaveText(words.en.unavailable);f.setStatus('GET',base,0);f.state.version=7;await f.page.locator('#read').click();await expect(f.page.locator('#status')).toHaveText(words.en.changed);assert.equal(f.posts.length,0);}finally{await f.close();}});
});

test('R062 source switch: administrator denial clears permission without dispatch',async t=>{
  for(const status of [401,403])await t.test(String(status),async()=>{const f=await fixture();try{await read(f);f.setStatus('GET',base,status);await f.page.locator('#step-consent').check();await f.page.locator('#action-target-local').click();await expect(f.page.locator('#status')).toHaveText(words.en.forbidden);await expect(f.page.locator('#operation')).toHaveValue('');await expect(f.page.locator('#operation-result')).toBeEmpty();await expect(f.page.locator('#step-consent')).toBeDisabled();assert.equal(f.posts.length,0);}finally{await f.close();}});
});

test('R062 source switch: invalid or private DTOs never grant an action',async t=>{
  const variants={privateField:v=>{v.switch.provider_response='secret-fixture-never-render';},duplicateAddress:v=>{v.switch.children.push(clone(v.switch.children[0]));},unknownAction:v=>{v.switch.children[0].allowed_actions=['force-enable'];},missingReadbacks:v=>{delete v.switch.children[0].steps[0].readbacks;},historyOnlyCannotAdvance:v=>{v.switch.children[0].steps[0].readbacks=[{readback_id:uid(99),request_version:1,actor,state:'history-only',reason:'history-only',started_at:v.switch.checked_at,finished_at:v.switch.checked_at,advanced_child:true}];},unknownReason:v=>{v.switch.reason='<img src=x onerror=alert(1)>secret-fixture-never-render';}};
  for(const[name,mutate]of Object.entries(variants))await t.test(name,async()=>{const f=await fixture();try{f.addOriginal(f.state.children[0],'target-local','verify-'+'b'.repeat(32),'unknown');f.setReadHook(mutate);await f.page.locator('#operation').fill(oldID);await f.page.locator('#read').click();await expect(f.page.locator('#status')).not.toHaveText(words.en.working);await expect(f.page.locator('#reconcile')).toBeDisabled();await expect(f.page.locator('body')).not.toContainText('secret-fixture-never-render');await expect(f.page.locator('img')).toHaveCount(0);assert.equal(f.posts.length,0);}finally{await f.close();}});
});

test('R062 source switch: input defects never submit',async t=>{
  for(const[name,value]of [['duplicate',addresses[0]+'\n'+addresses[0]],['foreign','person@outside.test'],['uppercase','ALPHA@example.test'],['injection','<img>@example.test'],['empty','']])await t.test(name,async()=>{const f=await fixture();try{await select(f);await f.page.locator('#addresses').fill(value);await f.page.locator('#start-consent').check();await expect(f.page.locator('#start')).toBeDisabled();assert.equal(f.posts.length,0);}finally{await f.close();}});
});

test('R062 source switch: readback history is distinct from current child progress',async t=>{
  for(const mode of ['reading','history-only','observed'])await t.test(mode,async()=>{const f=await fixture();try{f.addOriginal(f.state.children[0],'target-local','verify-'+'c'.repeat(32),'unknown');f.setReadbackMode(mode);await read(f);await f.page.locator('#reconcile').click();await expect(f.page.locator('#status')).toHaveText(words.en.reconcileObserved);await expect(f.page.locator('#steps')).toContainText(words.en['readback-'+mode]);assert.equal(f.posts.length,1);assert.equal(f.posts[0].input.step_operation_id,'verify-'+'c'.repeat(32));assert.equal(f.state.children[0].state,mode==='observed'?'target-local-confirmed':'pending');if(mode==='reading')await expect(f.page.locator('#reconcile')).toBeDisabled();if(mode==='observed')await expect(f.page.locator('#action-destination')).toBeDisabled();}finally{await f.close();}});
});

test('R062 source switch: late reads cannot restore a changed or departed page',async t=>{
  await t.test('address changed during authority refresh',async()=>{const f=await fixture();let release;try{await read(f);release=f.holdRead();await f.page.locator('#step-consent').check();await f.page.locator('#action-target-local').click();await expect(f.page.locator('#status')).toHaveText(words.en.working);await f.page.evaluate(()=>{const select=document.getElementById('child-address');select.value='beta@example.test';select.dispatchEvent(new Event('change',{bubbles:true}));});release();await expect(f.page.locator('#step-consent')).not.toBeChecked();assert.equal(f.posts.length,0);}finally{release?.();await f.close();}});
  await t.test('pagehide clears data and ignores late response',async()=>{const f=await fixture();let release;try{release=f.holdRead();await f.page.locator('#operation').fill(oldID);await f.page.locator('#read').click();await expect(f.page.locator('#status')).toHaveText(words.en.working);await f.page.evaluate(()=>dispatchEvent(new PageTransitionEvent('pagehide')));release();await expect(f.page.locator('#status')).toHaveText(words.en.left);await expect(f.page.locator('#operation')).toHaveValue('');await expect(f.page.locator('#operation-result')).toBeEmpty();await expect(f.page.locator('#read')).toBeDisabled();assert.deepEqual(await f.page.evaluate(()=>[localStorage.length,sessionStorage.length]),[0,0]);assert.equal(f.posts.length,0);}finally{release?.();await f.close();}});
});

test('R062 source switch: original HTTP waiting windows and setup entry',async t=>{
  await t.test('GET35 POST90; no 180-second HTTP substitution',async()=>{const f=await fixture();try{await select(f);await f.page.locator('#start').click();await expect(f.page.locator('#status')).toHaveText(words.en.accepted);const timers=await f.page.evaluate(()=>switchTestTimers);assert.ok(timers.includes(35000));assert.ok(timers.includes(90000));assert.ok(!timers.includes(180000));}finally{await f.close();}});
  await t.test('existing setup renders the new Chinese link without touching E',async()=>{const f=await fixture({language:'zh-CN',path:'/setup'});try{await expect(f.page.locator('#source-switch-link')).toHaveText(words['zh-CN'].link);await expect(f.page.locator('#source-switch-link')).toHaveAttribute('href','/setup/source-switch?lang=zh-CN');await expect(f.page.locator('#inbound-verification-link')).toHaveAttribute('href','/setup/inbound?lang=zh-CN');assert.equal(f.posts.length,0);}finally{await f.close();}});
});
