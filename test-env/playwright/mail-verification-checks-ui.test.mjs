// TEST_CASES: MAILMOD-T-113
// Controlled Chromium + actual static page. API/LDAP/PG/provider facts below
// are synthetic fixtures, not runtime acceptance or public-delivery evidence.
import {after,before,test} from 'node:test';
import {readFile} from 'node:fs/promises';
import {chromium,expect} from '@playwright/test';
import vm from 'node:vm';
let browser;
before(async()=>{browser=await chromium.launch({headless:true,executablePath:process.env.PLAYWRIGHT_CHROMIUM_EXECUTABLE_PATH});});
after(async()=>{await browser?.close();});
const origin='https://mail.example.test',root=new URL('../../modules/mail/service/ui/',import.meta.url);
const source='11111111-1111-4111-8111-111111111111',generation='aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa';
const mailbox='22222222-2222-4222-8222-222222222222',projection='33333333-3333-4333-8333-333333333333',address='owner@example.test';
const historical='verify-'+'7'.repeat(32),different='verify-'+'8'.repeat(32);
const dictionary=vm.runInNewContext((await readFile(new URL('setup-checks-words.js',root),'utf8'))+'\nsetupChecksWords');
const stepLayers={'draft':'draft','runtime-binding':'configuration','policy':'configuration','inbound-route':'source','source-access':'authorization','cloud-storage':'source','local-processing':'native','local-storage':'native','outbound-acceptance':'native','upstream-acceptance':'upstream','final-delivery':'destination','dns':'dns','dependencies':'dependencies','authorization':'authorization','notification':'notification'};
const checkRows=[
 ['policy','configuration','passed','policy-observed'],
 ['source-access','authorization','passed','source-access-observed'],
 ['source-status','source','failed','source-storage-pressure'],
 ['source-route','source','passed','source-route-observed'],
 ['provider-route','source','unknown','provider-authentication'],
 ['native-projection','native','passed','native-projection-observed'],
 ['dns','dns','unknown','dns-expected-target-unknown'],
 ['dependencies','dependencies','unknown','dependency-observation-stale'],
 ['authorization','authorization','passed','authorization-observed'],
 ['notification','notification','not-applicable','notification-not-selected']
];
const clone=value=>JSON.parse(JSON.stringify(value));
async function fixture({language='en',path='/setup/checks',direct=false,clock=false}={}){
 const context=await browser.newContext(),page=await context.newPage();
 if(clock)await page.clock.install();
 const posts=[],requests=[],failures=[],pageErrors=[];
 page.on('pageerror',error=>pageErrors.push(error.name+': '+error.message));
 let operation=historical,version=3,state='waiting-producers',persisted='waiting-producers',reason='binding-recorded',attempt=null;
 const created=new Date(Date.now()-1000).toISOString(),now=new Date().toISOString(),expires=new Date(Date.now()+15*60*1000).toISOString();
 let expiry=expires,binding=true,hasEffects=false,readStatus=200,malformed='',postMode='',targetAddress=address,onRead=null,hold=null,bindingReason='bound';
 const observed=()=>checkRows.map(([name,layer,s,r])=>({name,layer,state:s,reason:r,started_at:now,checked_at:now,
  ...(name==='source-status'?{source_id:source,generation,capacity_bytes:1024,used_bytes:1000,route_revision:7}:{}),
  ...(name==='native-projection'?{projection_revision:projection}:{}),
  ...(name==='dependencies'?{observed_at:new Date(Date.parse(now)-180000).toISOString()}:{}),
 }));
 const makeAttempt=(attemptState='recorded',withChecks=true)=>({attempt:(attempt?.attempt||0)+1,version:version-1,state:attemptState,reason:attemptState==='recorded'?'checks-recorded':'authorization-changed',historical:true,started_at:now,finished_at:attemptState==='observing'?null:now,checks:withChecks?observed():[]});
 const view=()=>{
  const value={operation_id:operation,revision:7,version,state,persisted_state:persisted,reason,created_at:created,updated_at:now,expires_at:expiry,checked_at:now,
   binding_observed_at:binding?now:null,requires_revalidation:!['failed','unknown','expired','invalidated','cancelled'].includes(state),
   enabled:false,can_enable:false,steps:Object.entries(stepLayers).map(([name,layer])=>({name,layer,state:['draft','runtime-binding'].includes(name)?'passed':'unknown',reason:name==='draft'?'saved-draft':name==='runtime-binding'?bindingReason:'producer-unavailable',version:1,checked_at:now})),
   effects:hasEffects?[{id:projection,kind:'outbound-canary',state:'planned'}]:[],observed_checks:clone(attempt)};
  if(binding)value.observed_binding={desired_config_version:7,private_unexpected:'SECRET_NOT_FOR_DOM'};
  if(malformed==='different-operation')value.operation_id=different;
  if(malformed==='enabled')value.enabled=true;
  if(malformed==='bad-time')value.checked_at='not-a-time';
  if(malformed==='extended-expiry')value.expires_at=new Date(Date.parse(expires)+1000).toISOString();
  if(malformed==='missing-stage')value.steps.pop();
  if(malformed==='duplicate-stage')value.steps[1]=clone(value.steps[0]);
  if(malformed==='future-attempt'&&value.observed_checks)value.observed_checks.version=version+1;
  if(malformed==='duplicate-check'&&value.observed_checks)value.observed_checks.checks[1]=clone(value.observed_checks.checks[0]);
  if(malformed==='passed-notification'&&value.observed_checks){value.observed_checks.checks[9].state='passed';value.observed_checks.checks[9].reason='authorization-observed';}
  if(malformed==='wrong-layer'&&value.observed_checks)value.observed_checks.checks[2].layer='native';
  if(['host-reason-as-check','bound-as-check'].includes(malformed)&&value.observed_checks){value.observed_checks.checks[0].state='unknown';value.observed_checks.checks[0].reason=malformed==='host-reason-as-check'?'desired_not_applied':'bound';}
  if(malformed==='private-reason'){value.reason='PRIVATE_COOKIE_VALUE';value.steps[0].reason='<img src=x onerror="globalThis.injected=true">';}
  if(malformed==='cross-attempt-time'&&value.observed_checks)value.observed_checks.checks[0].checked_at=new Date(Date.parse(now)+60000).toISOString();
  return value;
 };
 const payload=()=>({schema:'anas.mail-verification-run/v1',verification:view()});
 const reply=(route,value,status=200)=>route.fulfill({status,contentType:'application/json',body:JSON.stringify(value)});
 await context.route('**/*',async route=>{
  const req=route.request(),url=new URL(req.url());
  if(url.origin!==origin){failures.push('unexpected origin');return route.abort('failed');}
  requests.push({method:req.method(),path:url.pathname,query:url.search});
  if(url.pathname==='/setup/checks'||url.pathname==='/setup')return route.fulfill({contentType:'text/html',body:await readFile(new URL(url.pathname==='/setup'?'setup.html':'setup-checks.html',root),'utf8')});
  if(url.pathname.startsWith('/assets/'))return route.fulfill({contentType:url.pathname.endsWith('.js')?'text/javascript':'text/css',body:await readFile(new URL(url.pathname.slice(8),root),'utf8')});
  if(url.pathname==='/api/setup')return reply(route,{language,enabled:false,state:{revision:7,draft:{inbound:direct?'direct':'worker-r2',domain:'example.test',source_url:direct?'':'https://source.example.test',limits_confirmed:true,limits:{additional_mailboxes:2,aliases:3,mailbox_bytes:2147483648,messages_per_minute:30,cloud_bytes:2147483648,delivered_days:7},outbound:{provider:'direct'}}},checks:{},outbound_status:'unverified'});
  if(url.pathname==='/api/ingress')return reply(route,{sources:[{id:source,generation,provider:'worker-r2',mode:'active',domains:['example.test']}],public_ready:false});
  if(url.pathname==='/api/mailboxes')return reply(route,{language,mailboxes:[{id:mailbox,status:'ready',address:targetAddress,addresses:[targetAddress]},{id:projection,status:'disabled',address:'disabled@example.test',addresses:['disabled@example.test']}]});
  if(req.method()==='GET'&&url.pathname==='/api/setup/verification'){
   expect(url.search).toBe('?operation_id='+operation);
   if(onRead){const fn=onRead;onRead=null;fn();}
   if(readStatus!==200)return reply(route,{error:'PRIVATE_COOKIE_VALUE'},readStatus);
   return reply(route,payload());
  }
  if(req.method()==='POST'){
   const body=req.postDataJSON();posts.push({path:url.pathname,body,origin:req.headers().origin});
   if(url.search!==''){failures.push('query on action');return route.abort('failed');}
   if(postMode==='denied')return reply(route,{error:'PRIVATE_COOKIE_VALUE'},403);
   if(postMode==='conflict')return reply(route,{error:'verification-changed'},409);
   if(url.pathname==='/api/setup/verification'){
    expect(Object.keys(body).sort()).toEqual(['address','mailbox_id','operation_id','revision','source_id']);
    operation=body.operation_id;version=3;state=persisted='waiting-producers';reason='binding-recorded';attempt=null;
   }else if(['/api/setup/verification/recheck','/api/setup/verification/checks','/api/setup/verification/cancel'].includes(url.pathname)){
    expect(Object.keys(body).sort()).toEqual(['operation_id','version']);expect(body.operation_id).toBe(operation);expect(body.version).toBe(version);
    if(url.pathname.endsWith('/cancel')){version++;state=persisted='cancelled';reason='cancelled';}
    else{version+=2;if(url.pathname.endsWith('/checks'))attempt=makeAttempt();else binding=true;}
   }else{failures.push('unexpected POST '+url.pathname);return route.abort('failed');}
   let result=payload();
   if(url.pathname.endsWith('/checks')){
    result.schema='anas.mail-verification-checks/v1';result.checks=clone(attempt.checks);
    if(malformed==='reply-array-mismatch')result.checks[0].state='unknown';
    if(malformed==='reply-version')result.verification.version++;
    if(malformed==='reply-attempt')result.verification.observed_checks.attempt++;
    if(malformed==='uncommitted-terminal'){result.verification.state='invalidated';result.verification.persisted_state='invalidated';result.verification.requires_revalidation=false;}
   }
   if(postMode==='lost')return route.abort('failed');
   if(postMode==='hold'){
    await new Promise(resolve=>{hold=resolve;});
    try{return await reply(route,result);}catch{return;}
   }
   return reply(route,result);
  }
  failures.push('unexpected '+req.method()+' '+url.pathname);return route.abort('failed');
 });
 await page.goto(origin+path+'?lang='+language);
 if(path==='/setup/checks')await expect(page.locator('#start-consent')).toBeEnabled();
 return {context,page,posts,requests,failures,pageErrors,now,created,expires,view,
  setMode:value=>{postMode=value;},setReadStatus:value=>{readStatus=value;},setMalformed:value=>{malformed=value;},
  setAddress:value=>{targetAddress=value;},setBinding:value=>{binding=value;},setEffects:value=>{hasEffects=value;},
  setReason:value=>{reason=bindingReason=value;state=persisted='unknown';binding=false;},
  setState:value=>{state=value;},setExpiry:value=>{expiry=value;},setVersion:value=>{version=value;},
  seedAttempt:(attemptState='recorded',withChecks=true)=>{version=5;attempt=makeAttempt(attemptState,withChecks);},
  setReadHook:value=>{onRead=value;},bump:()=>{version++;},release:()=>{hold?.();hold=null;},
  close:async()=>{hold?.();await context.close();expect(failures).toEqual([]);expect(pageErrors).toEqual([]);}
 };
}
async function started(f){
 await f.page.locator('#source').selectOption(source);await f.page.locator('#mailbox').selectOption(mailbox+' '+address);
 await expect(f.page.locator('#start')).toBeDisabled();await f.page.locator('#start-consent').check();await f.page.locator('#start').click();
 await expect(f.page.locator('#run')).toContainText(f.posts[0].body.operation_id);
 await expect(f.page.locator('#confirm')).toBeEnabled();
}
async function confirm(f){await f.page.locator('#confirm').check();}
async function importHistory(f){
 await f.page.locator('#operation').fill(historical);await f.page.locator('#read').click();await expect(f.page.locator('#run')).toContainText(historical);
}
test('checks UI uses exact bodies, separate once-only clicks and actual ten-layer projections',async()=>{
 const f=await fixture();try{
  expect(f.posts).toEqual([]);await started(f);const id=f.posts[0].body.operation_id;
  expect(f.posts[0]).toEqual({path:'/api/setup/verification',body:{operation_id:id,revision:7,source_id:source,mailbox_id:mailbox,address},origin});
  await expect(f.page.locator('#checks')).toBeDisabled();await confirm(f);
  await f.page.locator('#checks').click({clickCount:2});await expect(f.page.locator('#observations article')).toHaveCount(10);
  expect(f.posts).toHaveLength(2);expect(f.posts[1]).toEqual({path:'/api/setup/verification/checks',body:{operation_id:id,version:3},origin});
  await expect(f.page.locator('#stages article')).toHaveCount(15);await expect(f.page.locator('#confirm')).not.toBeChecked();
  await expect(f.page.locator('[data-check-name="source-status"]')).toContainText('source-storage-pressure');
  await expect(f.page.locator('[data-check-name="provider-route"]')).toContainText('provider-authentication');
  await expect(f.page.locator('[data-check-name="notification"]')).toContainText(dictionary.en.states['not-applicable']);
  await expect(f.page.locator('[data-check-name="dependencies"]')).toContainText(new Date(Date.parse(f.now)-180000).toISOString());
  await expect(f.page.locator('[data-check-name="native-projection"]')).toContainText(dictionary.en.text.passBoundary);
  await expect(f.page.locator('#enable')).toHaveCount(0);expect(f.requests.some(x=>/send|activate|prepare|poll|ack/.test(x.path))).toBe(false);
  const before=f.requests.length;await f.page.locator('#read').click();await expect(f.page.locator('#read')).toBeEnabled();
  expect(f.requests.slice(before).map(x=>x.path)).toEqual(['/api/setup/verification']);expect(f.posts).toHaveLength(2);
  expect(await f.page.evaluate(()=>Object.keys({...localStorage,...sessionStorage}))).toEqual([]);
 }finally{await f.close();}
});
test('imported history supports new confirmation of the original target and separate recheck/checks/cancel',async()=>{
 const f=await fixture();try{
  await f.page.locator('#source').selectOption(source);await importHistory(f);expect(f.posts).toEqual([]);
  await expect(f.page.locator('#start-form')).toBeHidden();await expect(f.page.locator('#recheck')).toBeDisabled();
  await expect(f.page.locator('#confirmation')).toContainText(historical);await expect(f.page.locator('#confirmation')).toContainText('revision 7');await expect(f.page.locator('#confirmation')).toContainText('version 3');
  await confirm(f);await f.page.locator('#recheck').click();await expect(f.page.locator('#status')).toHaveText(dictionary.en.text.recorded);
  expect(f.posts).toEqual([{path:'/api/setup/verification/recheck',body:{operation_id:historical,version:3},origin}]);
  await expect(f.page.locator('#checks')).toBeDisabled();await confirm(f);await f.page.locator('#checks').click();await expect(f.page.locator('#observations article')).toHaveCount(10);
  await confirm(f);await f.page.locator('#cancel').click();await expect(f.page.locator('#revalidation')).toHaveText(dictionary.en.text.terminal);
  expect(f.posts.map(x=>x.body.version)).toEqual([3,5,7]);await expect(f.page.locator('#checks')).toBeDisabled();
  await f.page.locator('#new').click();await expect(f.page.locator('#operation')).toHaveValue('');await expect(f.page.locator('#start-form')).toBeVisible();await expect(f.page.locator('#start-consent')).not.toBeChecked();
  await f.page.locator('#start-consent').check();await f.page.locator('#start').click();await expect(f.page.locator('#confirm')).toBeEnabled();
  expect(f.posts.at(-1).body.operation_id).not.toBe(historical);expect(f.posts.at(-1).body.revision).toBe(7);
 }finally{await f.close();}
});
test('history distinguishes stale attempt versions, unknown retained facts and pending observations',async t=>{
 for(const [state,hasChecks]of [['recorded',true],['unknown',true],['unknown',false],['observing',false]])await t.test(state+'/'+hasChecks,async()=>{
  const f=await fixture();try{
   f.seedAttempt(state,hasChecks);f.setVersion(11);if(state==='unknown')f.setState('unknown');if(state==='observing')f.setState('observing');
   await importHistory(f);await expect(f.page.locator('#observations article')).toHaveCount(hasChecks?10:0);
   await expect(f.page.locator('#attempt')).toContainText(dictionary.en.states[state]);await expect(f.page.locator('#attempt')).toContainText('4');
   await expect(f.page.locator('#run')).toContainText('11');expect(f.posts).toEqual([]);
   if(state==='unknown'){await expect(f.page.locator('#confirm')).toBeDisabled();await expect(f.page.locator('#attempt-note')).toHaveText(dictionary.en.text.attemptHistory);}
   if(state==='observing'){await confirm(f);await expect(f.page.locator('#checks')).toBeDisabled();await expect(f.page.locator('#cancel')).toBeEnabled();}
  }finally{await f.close();}
 });
 for(const state of ['failed','expired','invalidated','cancelled'])await t.test(state,async()=>{
  const f=await fixture();try{f.setState(state);await importHistory(f);await expect(f.page.locator('#confirm')).toBeDisabled();await expect(f.page.locator('#recheck')).toBeDisabled();expect(f.posts).toEqual([]);}finally{await f.close();}
 });
 await t.test('effect-bearing history never exposes C mutation controls',async()=>{const f=await fixture();try{f.setEffects(true);await importHistory(f);await expect(f.page.locator('#revalidation')).toHaveText(dictionary.en.text.historyOnly);await expect(f.page.locator('#confirm')).toBeDisabled();expect(f.posts).toEqual([]);}finally{await f.close();}});
});
test('new confirmation is invalidated by a newer record and uncertain POSTs are read without automatic replay',async t=>{
 await t.test('changed pre-action GET sends no POST',async()=>{
  const f=await fixture();try{await importHistory(f);await confirm(f);f.setReadHook(f.bump);await f.page.locator('#checks').click();await expect(f.page.locator('#status')).toHaveText(dictionary.en.text.changed);expect(f.posts).toEqual([]);await expect(f.page.locator('#confirm')).not.toBeChecked();await confirm(f);await f.page.locator('#checks').click();await expect(f.page.locator('#observations article')).toHaveCount(10);expect(f.posts[0].body.version).toBe(4);}finally{await f.close();}
 });
 for(const kind of ['start','checks','recheck','cancel'])await t.test('lost '+kind,async()=>{
  const f=await fixture();try{
   if(kind==='start'){
    await f.page.locator('#start-consent').check();f.setMode('lost');await f.page.locator('#start').click();
   }else{await importHistory(f);await confirm(f);f.setMode('lost');await f.page.locator('#'+kind).click();}
   await expect(f.page.locator('#status')).toHaveText(dictionary.en.text.unknown);expect(f.posts).toHaveLength(1);await expect(f.page.locator('#checks')).toBeDisabled();await expect(f.page.locator('#start')).toBeDisabled();
   f.setMode('');await f.page.locator('#read').click();await expect(f.page.locator('#run')).not.toBeEmpty();expect(f.posts).toHaveLength(1);await expect(f.page.locator('#confirm')).not.toBeChecked();
   await f.page.reload();await expect(f.page.locator('#start-consent')).toBeEnabled();await expect(f.page.locator('#operation')).toHaveValue('');expect(f.posts).toHaveLength(1);
  }finally{await f.close();}
 });
});
test('checks UI rejects uncommitted, mismatched or malformed observations without retaining positives',async t=>{
 for(const malformed of ['different-operation','enabled','bad-time','missing-stage','duplicate-stage','future-attempt','duplicate-check','passed-notification','wrong-layer','cross-attempt-time'])await t.test(malformed,async()=>{
  const f=await fixture();try{f.seedAttempt();f.setMalformed(malformed);await f.page.locator('#operation').fill(historical);await f.page.locator('#read').click();await expect(f.page.locator('#status')).toHaveText(dictionary.en.text.invalid);await expect(f.page.locator('#run')).toBeEmpty();await expect(f.page.locator('#observations')).toBeEmpty();await expect(f.page.locator('#checks')).toBeDisabled();expect(f.posts).toEqual([]);}finally{await f.close();}
 });
 for(const malformed of ['reply-array-mismatch','reply-version','reply-attempt','uncommitted-terminal'])await t.test(malformed,async()=>{
  const f=await fixture();try{await importHistory(f);await confirm(f);f.setMalformed(malformed);await f.page.locator('#checks').click();await expect(f.page.locator('#status')).toHaveText(dictionary.en.text.invalid);await expect(f.page.locator('#observations')).toBeEmpty();await expect(f.page.locator('#confirm')).not.toBeChecked();expect(f.posts).toHaveLength(1);}finally{await f.close();}
 });
 await t.test('the same operation cannot extend its expiry',async()=>{
  const f=await fixture();try{await importHistory(f);f.setMalformed('extended-expiry');await f.page.locator('#read').click();await expect(f.page.locator('#status')).toHaveText(dictionary.en.text.invalid);expect(f.posts).toEqual([]);}finally{await f.close();}
 });
});
test('authority loss and leaving the page clear confirmation and cannot be undone by late responses',async t=>{
 for(const code of [401,403])await t.test(String(code),async()=>{
  const f=await fixture();try{
   await importHistory(f);await confirm(f);f.setReadStatus(code);
   const responseEvent=f.page.waitForResponse(response=>response.url().includes('/api/setup/verification?'));
   await f.page.locator('#read').click();const response=await responseEvent;expect(await response.text()).toContain('PRIVATE_COOKIE_VALUE');
   await expect(f.page.locator('#status')).toHaveText(dictionary.en.text.forbidden);await expect(f.page.locator('#operation')).toHaveValue('');await expect(f.page.locator('#run')).toBeEmpty();await expect(f.page.locator('#confirm')).not.toBeChecked();
   expect(await f.page.locator('body').textContent()).not.toContain('PRIVATE_COOKIE_VALUE');expect(f.posts).toEqual([]);
  }finally{await f.close();}
 });
 await t.test('delayed POST after pagehide cannot restore a view',async()=>{
  const f=await fixture();try{
   await importHistory(f);await confirm(f);f.setMode('hold');await f.page.locator('#checks').click();await expect.poll(()=>f.posts.length).toBe(1);
   await f.page.evaluate(()=>dispatchEvent(new PageTransitionEvent('pagehide')));f.release();
   await expect(f.page.locator('#operation')).toHaveValue('');await expect(f.page.locator('#run')).toBeEmpty();await expect(f.page.locator('#observations')).toBeEmpty();await expect(f.page.locator('#read')).toBeDisabled();await expect(f.page.locator('#confirm')).not.toBeChecked();
   expect(f.posts).toHaveLength(1);expect(await f.page.evaluate(()=>Object.keys({...localStorage,...sessionStorage}))).toEqual([]);
  }finally{await f.close();}
 });
});
test('checks UI preserves all eight languages, source text safety and the existing setup entry',async t=>{
 await t.test('eight complete dictionaries and text-only public fields',async()=>{
  const languages=['de','en','es','fr','ja','ko','zh-CN','zh-TW'];expect(Object.keys(dictionary).sort()).toEqual(languages);
  for(const group of Object.keys(dictionary.en))for(const value of Object.values(dictionary)){
   expect(Object.keys(value[group]).sort()).toEqual(Object.keys(dictionary.en[group]).sort());for(const label of Object.values(value[group]))expect(typeof label==='string'&&label.length>0).toBe(true);
  }
  const f=await fixture();try{
   for(const lang of languages){await f.page.locator('#language').selectOption(lang);await expect(f.page.locator('#title')).toHaveText(dictionary[lang].text.title);await expect(f.page.locator('[data-word="boundary"]')).toHaveText(dictionary[lang].text.boundary);}
   await f.page.locator('#language').selectOption('en');f.setAddress('<img/src=x/onerror=globalThis.injected=true>@example.test');await f.page.locator('#load').click();await expect(f.page.locator('#load')).toBeEnabled();
   expect(await f.page.locator('#mailbox').textContent()).toContain('<img/');await expect(f.page.locator('img')).toHaveCount(0);
   f.setMalformed('private-reason');await importHistory(f);expect(await f.page.evaluate(()=>globalThis.injected)).toBeUndefined();
   const body=await f.page.locator('body').textContent();expect(body).not.toContain('PRIVATE_COOKIE_VALUE');expect(body).not.toContain('SECRET_NOT_FOR_DOM');expect(body).toContain(dictionary.en.reasons.unclassified);
  }finally{await f.close();}
 });
 await t.test('real old verify step has a separate checks link',async()=>{
  const f=await fixture({path:'/setup',language:'zh-CN'});try{await f.page.locator('#steps button').last().click();await expect(f.page.locator('#checks-link')).toHaveText(dictionary['zh-CN'].text.title);await expect(f.page.locator('#checks-link')).toHaveAttribute('href','/setup/checks?lang=zh-CN');await expect(f.page.locator('#verify')).toHaveCount(1);expect(f.posts).toEqual([]);}finally{await f.close();}
 });
 await t.test('direct source binding stays empty and unavailable metadata does not manufacture a target',async()=>{
  const f=await fixture({direct:true});try{await expect(f.page.locator('#source')).toBeDisabled();await f.page.locator('#start-consent').check();await f.page.locator('#start').click();await expect(f.page.locator('#confirm')).toBeEnabled();expect(f.posts[0].body).toMatchObject({source_id:'',mailbox_id:'',address:''});}finally{await f.close();}
 });
});
test('each explicit action retains its own browser window with no retry after abort',async t=>{
 // Synthetic browser clock exercises only page cancellation. It does not
 // shorten real handler, lease or source deadlines and is not runtime timing.
 for(const [kind,window]of [['recheck',40000],['checks',145000],['cancel',30000]])await t.test(kind,async()=>{
  const f=await fixture({clock:true});try{
   await importHistory(f);await confirm(f);await f.page.clock.pauseAt(new Date(Date.now()+1000));f.setMode('hold');await f.page.locator('#'+kind).click();await expect.poll(()=>f.posts.length).toBe(1);
   await f.page.clock.runFor(window-1);await expect(f.page.locator('#status')).toHaveText(dictionary.en.text.waiting);
   await f.page.clock.runFor(1);await expect(f.page.locator('#status')).toHaveText(dictionary.en.text.unknown);expect(f.posts).toHaveLength(1);await expect(f.page.locator('#confirm')).not.toBeChecked();
  }finally{await f.close();}
 });
});

test('checks page back link returns to the original verify step in the selected language',async()=>{
 const f=await fixture({language:'zh-CN'});try{
  await f.page.locator('#back').click();
  await expect(f.page).toHaveURL(origin+'/setup?lang=zh-CN#step-verify');
  await expect(f.page.locator('section[data-step="verify"]')).toBeVisible();
  await expect(f.page.locator('section[data-step="inbound"]')).toBeHidden();
  expect(f.posts).toEqual([]);
 }finally{await f.close();}
});
test('checks history retains the closed host-binding reasons without expanding C check reasons',async t=>{
 const hostReasons=["bound","workspace_unavailable","workspace_busy","configuration_transaction","runtime_transition","credential_rotation","managed_configuration_unavailable","frozen_artifact_unavailable","desired_not_applied","secret_not_applied","runtime_binding_unavailable","policy_not_applied","runtime_not_observed","runtime_ambiguous","runtime_not_healthy","runtime_binding_mismatch","configuration_changed","secret_changed","deployment_changed","artifact_changed","policy_changed","runtime_binding_changed","runtime_changed","receipt_unknown","receipt_expired","receipt_scope_mismatch","receipt_capacity","observation_unavailable","authorization_changed"];
 for(const code of hostReasons)await t.test(code,async()=>{
  const f=await fixture();try{
   f.setReason(code);await importHistory(f);
   expect(await f.page.locator('#run').textContent()).toContain('('+code+')');
   expect(await f.page.locator('[data-step-name="runtime-binding"]').textContent()).toContain('('+code+')');
   await expect(f.page.locator('#confirm')).toBeDisabled();expect(f.posts).toEqual([]);
  }finally{await f.close();}
 });
 await t.test('arbitrary private host text is still not displayed',async()=>{
  const f=await fixture();try{
   f.setReason('PRIVATE_HOST_SECRET_<img/src=x/onerror=globalThis.injected=true>');await importHistory(f);
   expect(await f.page.locator('body').textContent()).not.toContain('PRIVATE_HOST_SECRET');
   await expect(f.page.locator('#run')).toContainText(dictionary.en.reasons.unclassified);
   await expect(f.page.locator('img')).toHaveCount(0);expect(await f.page.evaluate(()=>globalThis.injected)).toBeUndefined();expect(f.posts).toEqual([]);
  }finally{await f.close();}
 });
 for(const malformed of ['host-reason-as-check','bound-as-check'])await t.test(malformed,async()=>{
  const f=await fixture();try{
   f.seedAttempt();f.setMalformed(malformed);await f.page.locator('#operation').fill(historical);await f.page.locator('#read').click();
   await expect(f.page.locator('#read')).toBeEnabled();expect(await f.page.locator('#status').textContent()).toBe(dictionary.en.text.invalid);
   await expect(f.page.locator('#observations')).toBeEmpty();expect(f.posts).toEqual([]);
  }finally{await f.close();}
 });
});
