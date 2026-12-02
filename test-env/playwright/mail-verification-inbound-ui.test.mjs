// TEST_CASES: MAILMOD-T-119
// Controlled real DOM/API fixtures only. No public provider, SMTP, PG or runtime evidence.
import {after,before,test} from 'node:test';
import assert from 'node:assert/strict';
import {readFile} from 'node:fs/promises';
import vm from 'node:vm';
import {chromium,expect} from '@playwright/test';

const ui=new URL('../../modules/mail/service/ui/',import.meta.url),origin='https://mail.example.test',api='/api/setup/verification/inbound';
const source='11111111-1111-4111-8111-111111111111',gen='22222222-2222-4222-8222-222222222222',box='33333333-3333-4333-8333-333333333333',child='44444444-4444-4444-8444-444444444444',effect='55555555-5555-4555-8555-555555555555';
const own='owner@example.test',historyID='verify-'+'b'.repeat(32),automatic='automatic-public-mx-once',manual='source-chain-external-eml';
const words=vm.runInNewContext((await readFile(new URL('setup-inbound-words.js',ui),'utf8'))+'\nsetupInboundWords');
let browser;
before(async()=>{browser=await chromium.launch({headless:true,executablePath:process.env.PLAYWRIGHT_CHROMIUM_EXECUTABLE_PATH});});
after(async()=>{await browser?.close();});
const clone=value=>JSON.parse(JSON.stringify(value));
async function fixture({language='en',path='/setup/inbound'}={}){
  const context=await browser.newContext({acceptDownloads:true}),page=await context.newPage();
  const requests=[],posts=[],errors=[],unexpected=[];let readStatus=200,historyHook=null,replyHook=null,startHook=null,lost='',hold=null,downloadCount=0,measured=[];
  const now=new Date().toISOString(),expires=new Date(Date.now()+15*60*1000).toISOString();
  const draft={inbound:'worker-r2',domain:'example.test',source_url:'https://source.example.test',ingress_secret_ref:'secrets.TEST_INGRESS',limits_confirmed:true,limits:{additional_mailboxes:2,aliases:3,mailbox_bytes:2147483648,messages_per_minute:30,cloud_bytes:2147483648,delivered_days:7},outbound:{provider:'direct'}};
  const saved={language,enabled:false,state:{revision:7,draft},checks:{},outbound_status:'unverified'};
  const state={operation_id:historyID,version:3,run_state:'waiting-producers',canary_id:'',mode:automatic,state:'awaiting-prepare',reason:'source-staged',source_id:source,generation:gen,gate_version:4,source_chain_verified:false,public_path_verified:false,native_state:'',created_at:now,expires_at:expires,checked_at:now,candidate_count:0,staged_count:0,source_outstanding:0,requires_revalidation:false,enabled:false,steps:[],permitted_actions:['prepare'],reconcilable_actions:[]};
  const observed=name=>{const at=new Date().toISOString();state.steps=state.steps.filter(s=>s.name!==name);state.steps.push({name,state:'observed',reason:'selected-external-readback-observed',started_at:at,finished_at:at});};
  function advance(name){
    state.version+=2;state.checked_at=new Date().toISOString();observed(name);
    if(name==='prepare'){state.canary_id=child;state.state='prepared';state.reason='canary-prepared';state.permitted_actions=['source-route','cancel',...(state.mode===manual?['download-message']:[])];}
    if(name==='source-route'){state.gate_version++;state.permitted_actions=['destination','cancel'];}
    if(name==='destination')state.permitted_actions=['public-rule','cancel'];
    if(name==='public-rule')state.permitted_actions=state.mode===automatic?['public-send','cancel']:['download-message','cancel'];
    if(name==='public-send'){state.state='source-chain-verified-public-pending';state.reason='public-mx-accepted';state.source_chain_verified=true;state.native_state='stored';state.candidate_count=1;state.staged_count=1;state.source_outstanding=1;state.permitted_actions=['activate','cancel'];}
    if(name==='activate'){state.state='activated';state.reason='source-public-path-activated';state.public_path_verified=true;state.permitted_actions=[];}
    if(name==='cancel'){state.state='cancelled';state.requires_revalidation=true;state.run_state='cancelled';state.permitted_actions=['close-public-rule'];}
  }
  const history=()=>{state.checked_at=new Date().toISOString();const value={schema:'anas.mail-verification-inbound/v1',inbound:clone(state)};if(historyHook)historyHook(value);return value;};
  // Start records the binding; the first prepare claim creates the effect row.
  const run=()=>({schema:'anas.mail-verification-run/v1',verification:{operation_id:state.operation_id,revision:7,version:state.version,state:'waiting-producers',created_at:now,expires_at:expires,enabled:false,can_enable:false,steps:[],effects:[]}});
  const reply=(route,value,status=200)=>route.fulfill({status,contentType:'application/json',body:JSON.stringify(value)});
  await page.addInitScript(()=>{
    globalThis.inboundTestTimeouts=[];const set=globalThis.setTimeout;
    globalThis.setTimeout=function(fn,ms,...args){globalThis.inboundTestTimeouts.push(ms);return set(fn,ms,...args);};
    globalThis.inboundTestBlobURLs=[];const create=URL.createObjectURL.bind(URL),revoke=URL.revokeObjectURL.bind(URL);
    URL.createObjectURL=blob=>{const url=create(blob);globalThis.inboundTestBlobURLs.push(url);return url;};
    URL.revokeObjectURL=url=>{globalThis.inboundTestBlobURLs=globalThis.inboundTestBlobURLs.filter(v=>v!==url);return revoke(url);};
  });
  page.on('pageerror',error=>errors.push(error.message));
  await context.route('**/*',async route=>{
    const req=route.request(),url=new URL(req.url());requests.push({path:url.pathname,method:req.method(),query:url.search});
    if(url.origin!==origin){unexpected.push('external origin');return route.abort('blockedbyclient');}
    if(url.pathname===path&&(path==='/setup'||path==='/setup/inbound'))return route.fulfill({contentType:'text/html',body:await readFile(new URL(path==='/setup'?'setup.html':'setup-inbound.html',ui),'utf8')});
    if(url.pathname.startsWith('/assets/'))return route.fulfill({contentType:url.pathname.endsWith('.js')?'text/javascript':'text/css',body:await readFile(new URL(url.pathname.slice(8),ui),'utf8')});
    if(url.pathname==='/api/setup')return reply(route,saved);
    if(url.pathname==='/api/mailboxes')return reply(route,{language,mailboxes:[{id:box,status:'ready',addresses:[own]},{id:effect,status:'disabled',addresses:['other@example.test']}]});
    if(url.pathname==='/api/ingress')return reply(route,{public_ready:false,sources:[{id:source,generation:gen,mode:'active',provider:'worker-r2',domains:['example.test']},{id:effect,generation:gen,mode:'draining',provider:'worker-r2',domains:['example.test']}]});
    if(url.pathname===api&&req.method()==='GET'){
      assert.equal(url.searchParams.get('operation_id'),state.operation_id);assert.deepEqual([...url.searchParams.keys()],['operation_id']);
      if(readStatus!==200)return reply(route,{error:'administrator-required'},readStatus);
      if(hold){const wait=hold;hold=null;await wait;}
      return reply(route,history());
    }
    if(url.pathname===api+'/message'){
      assert.equal(req.method(),'GET');assert.equal(url.searchParams.get('operation_id'),state.operation_id);assert.equal(state.mode,manual);downloadCount++;
      return route.fulfill({status:200,headers:{'Content-Type':'message/rfc822','Content-Disposition':'attachment; filename="anas-source-verification.eml"'},body:'From: <owner@example.test>\r\nTo: <owner@example.test>\r\nSubject: Controlled verification\r\n\r\nprivate-fixture-challenge\r\n'});
    }
    if(req.method()==='POST'&&url.pathname.startsWith(api)){
      assert.equal(url.search,'');assert.equal(req.headers()['content-type'],'application/json');const body=req.postDataJSON();posts.push({path:url.pathname,body});
      if(url.pathname===api){assert.deepEqual(Object.keys(body).sort(),['operation_id','revision','source_id','mailbox_id','address','stimulus_mode'].sort());state.operation_id=body.operation_id;state.mode=body.stimulus_mode;const value=run();if(startHook)startHook(value);if(lost==='start')return route.abort('failed');return reply(route,value);}
      const name=url.pathname.slice(api.length+1);assert.equal(body.operation_id,state.operation_id);
      if(name==='reconcile'){
        assert.deepEqual(Object.keys(body).sort(),['action','operation_id']);assert.ok(state.reconcilable_actions.includes(body.action));observed(body.action);state.reconcilable_actions=[];state.permitted_actions=['close-public-rule'];
        return reply(route,{schema:'anas.mail-ingress-reconciliation/v1',operation_id:state.operation_id,action:body.action,state:'historical-readback-observed',enabled:false});
      }
      assert.deepEqual(Object.keys(body).sort(),['gate_version','operation_id','stimulus_mode','version']);assert.equal(body.version,state.version);assert.equal(body.gate_version,state.gate_version);assert.equal(body.stimulus_mode,state.mode);assert.ok(state.permitted_actions.includes(name));
      if(name.startsWith('close-')){
        observed(name);state.gate_version++;state.permitted_actions=name==='close-public-rule'?['close-source-route']:[];if(name==='close-source-route')state.state='closed';
        return reply(route,{schema:'anas.mail-ingress-canary-closure/v1',operation_id:state.operation_id,action:name,state:'observed',original_rule_retained:name==='close-public-rule',enabled:false});
      }
      if(lost===name){state.steps.push({name,state:'unknown',reason:'external-outcome-unknown',started_at:new Date().toISOString(),finished_at:null});state.permitted_actions=[];state.reconcilable_actions=['source-route','destination','public-rule'].includes(name)?[name]:[];return route.abort('failed');}
      advance(name);const value=history();if(replyHook)replyHook(name,value);return reply(route,value);
    }
    unexpected.push(req.method()+' '+url.pathname);return route.abort('blockedbyclient');
  });
  await page.goto(origin+path+'?lang='+language);await expect(page.locator(path==='/setup'?'#setup-form':'#load')).toBeVisible();
  if(path!=='/setup')await expect(page.locator('#load')).toBeEnabled();
  return {context,page,requests,posts,errors,unexpected,state,saved,observed,advance,setLost:v=>{lost=v;},setReadStatus:v=>{readStatus=v;},setHistoryHook:v=>{historyHook=v;},setReplyHook:v=>{replyHook=v;},setStartHook:v=>{startHook=v;},setHold:p=>{hold=p;},downloads:()=>downloadCount,async close(){assert.deepEqual(errors,[]);assert.deepEqual(unexpected,[]);await context.close();}};
}
async function choose(f,mode=automatic){
  await f.page.locator('#source').selectOption(source);await f.page.locator('#target').selectOption(box+' '+own);await f.page.locator('#mode').selectOption(mode);
  await expect(f.page.locator('#start')).toBeDisabled();await f.page.locator('#start-consent').check();await expect(f.page.locator('#start')).toBeEnabled();
}
async function start(f,mode=automatic){await choose(f,mode);await f.page.locator('#start').click();await expect(f.page.locator('#read')).toBeEnabled();await expect(f.page.locator('#result')).not.toBeEmpty();}
async function perform(f,name){await expect(f.page.locator('#action-'+name)).toBeDisabled();await f.page.locator('#action-consent').check();await expect(f.page.locator('#action-'+name)).toBeEnabled();await f.page.locator('#action-'+name).click();await expect(f.page.locator('#read')).toBeEnabled();}
async function beforeSend(f){await start(f);for(const name of ['prepare','source-route','destination','public-rule'])await perform(f,name);}
async function read(f){await f.page.locator('#read').click();await expect(f.page.locator('#read')).toBeEnabled();}

test('inbound UI normal automatic flow requires a separate confirmation for every server-listed action',async()=>{
  const f=await fixture({language:'zh-CN'});try{
    assert.equal(f.posts.length,0);await expect(f.page.locator('#source option')).toHaveCount(2);await expect(f.page.locator('#target option')).toHaveCount(2);
    await beforeSend(f);assert.match(f.posts[0].body.operation_id,/^verify-[a-f0-9]{32}$/);assert.deepEqual(f.posts[0].body,{operation_id:f.state.operation_id,revision:7,source_id:source,mailbox_id:box,address:own,stimulus_mode:automatic});
    await perform(f,'public-send');assert.equal(f.posts.filter(p=>p.path.endsWith('/public-send')).length,1);await expect(f.page.locator('#result')).toContainText(words['zh-CN'].reasonAccepted);await expect(f.page.locator('#result')).toContainText(words['zh-CN'].unverified);
    await perform(f,'activate');await expect(f.page.locator('#result')).toContainText(words['zh-CN'].activated);
    for(const name of ['activate','public-send','cancel','close-public-rule','close-source-route']){await expect(f.page.locator('#action-'+name)).toBeDisabled();await f.page.locator('#action-'+name).evaluate(n=>n.dispatchEvent(new MouseEvent('click',{bubbles:true})));}
    assert.deepEqual(f.posts.map(p=>p.path.slice(api.length)),['','/prepare','/source-route','/destination','/public-rule','/public-send','/activate']);
    assert.deepEqual(await f.page.evaluate(()=>Object.keys({...localStorage,...sessionStorage})),[]);assert.equal(f.requests.some(r=>r.path.endsWith('/message')),false);
    const timers=await f.page.evaluate(()=>inboundTestTimeouts);for(const ms of [35000,100000,145000,270000,340000,205000])assert.ok(timers.includes(ms));
  }finally{await f.close();}
});

test('inbound UI fresh Start rejects preexisting or malformed effect history',async t=>{
  for(const [name,effects] of Object.entries({existing:[{id:effect,kind:'inbound-canary',state:'planned'}],missing:undefined,null:null}))await t.test(name,async()=>{
    const f=await fixture();try{
      await choose(f);f.setStartHook(reply=>{reply.verification.effects=effects;});await f.page.locator('#start').click();await expect(f.page.locator('#read')).toBeEnabled();
      await expect(f.page.locator('#result')).toBeEmpty();await expect(f.page.locator('#action-consent')).toBeDisabled();await expect(f.page.locator('#action-prepare')).toBeDisabled();
      assert.equal(f.posts.length,1);assert.equal(f.requests.some(r=>r.path===api&&r.method==='GET'),false);
    }finally{await f.close();}
  });
});

test('inbound UI an unknown public send converges only from its exact durable observation and a new explicit activation',async()=>{
  const f=await fixture();try{
    await beforeSend(f);f.setLost('public-send');await perform(f,'public-send');await expect(f.page.locator('#status')).toHaveText(words.en.unknown);assert.equal(f.posts.filter(p=>p.path.endsWith('/public-send')).length,1);
    await read(f);await expect(f.page.locator('#action-activate')).toBeDisabled();await expect(f.page.locator('#action-public-send')).toBeDisabled();
    f.setLost('');f.advance('public-send');f.state.permitted_actions.push('public-send');await read(f);
    await expect(f.page.locator('#action-consent')).not.toBeChecked();await expect(f.page.locator('#action-activate')).toBeDisabled();
    await f.page.locator('#action-consent').check();await expect(f.page.locator('#action-public-send')).toBeDisabled();await expect(f.page.locator('#action-activate')).toBeEnabled();
    await f.page.locator('#action-activate').click({clickCount:2});await expect(f.page.locator('#read')).toBeEnabled();assert.equal(f.posts.filter(p=>p.path.endsWith('/public-send')).length,1);assert.equal(f.posts.filter(p=>p.path.endsWith('/activate')).length,1);
  }finally{await f.close();}
});

test('inbound UI never regains original Start consent through reload or imported history',async()=>{
  const f=await fixture();try{
    await beforeSend(f);f.advance('public-send');const id=f.state.operation_id;await f.page.reload();await expect(f.page.locator('#load')).toBeEnabled();await f.page.locator('#operation').fill(id);await read(f);
    await expect(f.page.locator('#status')).toHaveText(words.en.historyOnly);await expect(f.page.locator('#action-activate')).toBeDisabled();await expect(f.page.locator('#action-public-send')).toBeDisabled();
    const before=f.posts.length;await f.page.locator('#action-activate').evaluate(n=>n.dispatchEvent(new MouseEvent('click',{bubbles:true})));assert.equal(f.posts.length,before);
    assert.deepEqual(await f.page.evaluate(()=>Object.keys({...localStorage,...sessionStorage})),[]);
  }finally{await f.close();}
});

test('inbound UI detects a run or gate change between confirmation and the actual POST',async t=>{
  for(const key of ['version','gate_version'])await t.test(key,async()=>{
    const f=await fixture();try{await start(f);await f.page.locator('#action-consent').check();f.state[key]++;await f.page.locator('#action-prepare').click();await expect(f.page.locator('#read')).toBeEnabled();await expect(f.page.locator('#status')).toHaveText(words.en.changed);assert.equal(f.posts.length,1);await expect(f.page.locator('#action-consent')).not.toBeChecked();
      await perform(f,'prepare');assert.equal(f.posts.length,2);assert.equal(f.posts[1].body[key],key==='version'?4:5);
    }finally{await f.close();}
  });
  await t.test('saved draft changes before Start',async()=>{const f=await fixture();try{await choose(f);f.saved.state.revision=8;await f.page.locator('#start').click();await expect(f.page.locator('#read')).toBeEnabled();await expect(f.page.locator('#status')).toHaveText(words.en.changed);assert.equal(f.posts.length,0);}finally{await f.close();}});
});

test('inbound UI unknown external create only uses listed reconciliation and rereads after compact responses',async()=>{
  const f=await fixture();try{
    await start(f);await perform(f,'prepare');f.setLost('source-route');await perform(f,'source-route');await expect(f.page.locator('#status')).toHaveText(words.en.unknown);
    await read(f);await f.page.locator('#reconcile-action').selectOption('source-route');await f.page.locator('#action-consent').check();const before=f.requests.length;await f.page.locator('#reconcile').click();await expect(f.page.locator('#read')).toBeEnabled();
    assert.deepEqual(f.posts.at(-1),{path:api+'/reconcile',body:{operation_id:f.state.operation_id,action:'source-route'}});assert.ok(f.requests.slice(before).filter(r=>r.path===api&&r.method==='GET').length>=2);await expect(f.page.locator('#action-consent')).not.toBeChecked();
    await perform(f,'close-public-rule');await expect(f.page.locator('#status')).toHaveText(words.en.retained);await perform(f,'close-source-route');await expect(f.page.locator('#result')).toContainText(words.en.closed);
    assert.equal(f.posts.filter(p=>p.path.endsWith('/source-route')).length,1);assert.equal(f.posts.filter(p=>p.path.endsWith('/close-public-rule')).length,1);assert.equal(f.posts.some(p=>p.path.endsWith('/public-send')),false);
  }finally{await f.close();}
});

test('inbound UI expired imported history permits only explicit current-admin shrinking, never activated cancel',async()=>{
  const f=await fixture();try{
    f.state.canary_id=child;f.state.created_at=new Date(Date.now()-20*60*1000).toISOString();f.state.expires_at=new Date(Date.now()-1).toISOString();f.state.state='historical-revalidation-required';f.state.requires_revalidation=true;f.state.run_state='expired';f.state.permitted_actions=['cancel','close-public-rule'];f.observed('prepare');
    await f.page.locator('#operation').fill(historyID);await read(f);await expect(f.page.locator('#action-prepare')).toBeDisabled();await perform(f,'cancel');await perform(f,'close-public-rule');await perform(f,'close-source-route');
    assert.deepEqual(f.posts.map(p=>p.path),[api+'/cancel',api+'/close-public-rule',api+'/close-source-route']);
    const timers=await f.page.evaluate(()=>inboundTestTimeouts);assert.ok(timers.includes(45000));
  }finally{await f.close();}
});

test('inbound UI manual attachment is explicit, private and cannot establish public readiness',async()=>{
  const f=await fixture();try{
    await start(f,manual);await perform(f,'prepare');assert.equal(f.downloads(),0);await expect(f.page.locator('#action-public-send')).toBeDisabled();await expect(f.page.locator('#action-activate')).toBeDisabled();
    await f.page.locator('#action-consent').check();const pending=f.page.waitForEvent('download');await f.page.locator('#action-download-message').click();const download=await pending;assert.equal(download.suggestedFilename(),'anas-source-verification.eml');await expect(f.page.locator('#read')).toBeEnabled();assert.equal(f.downloads(),1);
    assert.equal((await f.page.locator('body').textContent()).includes('private-fixture-challenge'),false);assert.equal(f.posts.some(p=>p.path.endsWith('/public-send')),false);await expect(f.page.locator('#result')).toContainText(words.en.notObserved);
    await f.page.evaluate(()=>dispatchEvent(new PageTransitionEvent('pagehide')));assert.deepEqual(await f.page.evaluate(()=>inboundTestBlobURLs),[]);await expect(f.page.locator('#operation')).toHaveValue('');assert.deepEqual(await f.page.evaluate(()=>Object.keys({...localStorage,...sessionStorage})),[]);
  }finally{await f.close();}
});

test('inbound UI rejects identity, version, proof and action-shape drift without exposing unknown detail',async t=>{
  const variants={
    'wrong operation':v=>v.operation_id='verify-'+'c'.repeat(32),
    'different source':v=>v.source_id=effect,
    'different generation':v=>v.generation=effect,
    'different child':v=>v.canary_id=effect,
    'missing child':v=>v.canary_id='',
    'changed mode':v=>v.mode=manual,
    'version rollback':v=>v.version--,
    'gate rollback':v=>v.gate_version--,
    'extended expiry':v=>v.expires_at=new Date(Date.parse(v.expires_at)+1000).toISOString(),
    'unknown action':v=>v.permitted_actions.push('send-again'),
    'duplicate action':v=>v.permitted_actions.push(v.permitted_actions[0]),
    'unknown reconcile':v=>v.reconcilable_actions=['activate'],
    'global enabled':v=>v.enabled=true,
    'missing required field':v=>delete v.gate_version,
    'private receipt':v=>v.receipt='private-fixture-should-never-display',
    'invalid proof':v=>v.public_path_verified=true,
    'automatic raw access':v=>v.permitted_actions.push('download-message'),
    'candidate overflow':v=>v.candidate_count=33,
    'step duplicate':v=>v.steps.push(clone(v.steps[0]))
  };
  for(const [name,change]of Object.entries(variants))await t.test(name,async()=>{
    const f=await fixture();try{await start(f);await perform(f,'prepare');f.setHistoryHook(reply=>change(reply.inbound));await read(f);await expect(f.page.locator('#result')).toBeEmpty();await expect(f.page.locator('#action-consent')).toBeDisabled();assert.equal(f.posts.length,2);assert.equal((await f.page.locator('body').textContent()).includes('private-fixture-should-never-display'),false);}finally{await f.close();}
  });
  await t.test('unknown reason is local generic text',async()=>{const f=await fixture();try{await start(f);f.setHistoryHook(reply=>{reply.inbound.reason='<img src=x onerror=alert(1)>';});await read(f);await expect(f.page.locator('#result')).toContainText(words.en.reasonUnavailable);assert.equal((await f.page.locator('body').textContent()).includes('onerror'),false);await expect(f.page.locator('img')).toHaveCount(0);}finally{await f.close();}});
});

test('inbound UI clears permission on denial, changed local choice, page leave and late responses',async t=>{
  for(const status of [401,403])await t.test(String(status),async()=>{const f=await fixture();try{await start(f);f.setReadStatus(status);await f.page.locator('#read').click();await expect(f.page.locator('#status')).toHaveText(words.en.forbidden);await expect(f.page.locator('#operation')).toHaveValue('');await expect(f.page.locator('#read')).toBeDisabled();await expect(f.page.locator('#result')).toBeEmpty();assert.equal(f.posts.length,1);}finally{await f.close();}});
  await t.test('local tuple changed',async()=>{const f=await fixture();try{await start(f);await f.page.locator('#mode').evaluate(n=>{n.value='source-chain-external-eml';n.dispatchEvent(new Event('input',{bubbles:true}));});await expect(f.page.locator('#action-consent')).toBeDisabled();await expect(f.page.locator('#status')).toHaveText(words.en.changed);assert.equal(f.posts.length,1);}finally{await f.close();}});
  await t.test('late history cannot repopulate after pagehide',async()=>{const f=await fixture();let release;try{await start(f);f.setHold(new Promise(resolve=>{release=resolve;}));await f.page.locator('#read').click();await expect(f.page.locator('#status')).toHaveText(words.en.working);await f.page.evaluate(()=>dispatchEvent(new PageTransitionEvent('pagehide')));release();await expect(f.page.locator('#operation')).toHaveValue('');await expect(f.page.locator('#result')).toBeEmpty();await expect(f.page.locator('#load')).toBeDisabled();assert.equal(f.posts.length,1);}finally{release?.();await f.close();}});
});

test('inbound UI exposes all eight named dictionaries and the actual tutorial entry without extra effects',async()=>{
  const languages=['de','en','es','fr','ja','ko','zh-CN','zh-TW'];assert.deepEqual(Object.keys(words).sort(),languages);const keys=Object.keys(words.en).sort();
  for(const dictionary of Object.values(words)){assert.deepEqual(Object.keys(dictionary).sort(),keys);for(const value of Object.values(dictionary))assert.ok(typeof value==='string'&&value.length>0);}
  const f=await fixture();try{for(const lang of languages){await f.page.locator('#language').selectOption(lang);await expect(f.page.locator('#title')).toHaveText(words[lang].title);await expect(f.page.locator('#boundary')).toHaveText(words[lang].boundary);await expect(f.page.locator('#action-public-send')).toHaveText(words[lang]['public-send']);}assert.equal(f.posts.length,0);}finally{await f.close();}
  const entry=await fixture({path:'/setup',language:'zh-CN'});try{await expect(entry.page.locator('#inbound-verification-link')).toHaveText(words['zh-CN'].link);await expect(entry.page.locator('#inbound-verification-link')).toHaveAttribute('href','/setup/inbound?lang=zh-CN');assert.equal(entry.posts.length,0);}finally{await entry.close();}
});

test('inbound UI initial history cannot extend or predate the same Start binding',async t=>{
  for(const variant of ['expiry','version'])await t.test(variant,async()=>{
    const f=await fixture();try{
      await choose(f);f.setHistoryHook(reply=>{if(variant==='expiry')reply.inbound.expires_at=new Date(Date.parse(reply.inbound.expires_at)+1000).toISOString();else reply.inbound.version--;});
      await f.page.locator('#start').click();await expect(f.page.locator('#read')).toBeEnabled();await expect(f.page.locator('#status')).toHaveText(words.en.changed);await expect(f.page.locator('#result')).toBeEmpty();await expect(f.page.locator('#action-consent')).toBeDisabled();
      assert.equal(f.posts.length,1);assert.equal(f.posts.some(p=>p.path.endsWith('/prepare')),false);
    }finally{await f.close();}
  });
});
