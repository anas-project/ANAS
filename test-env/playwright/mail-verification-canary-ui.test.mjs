// TEST_CASES: MAILMOD-T-115
// Controlled-browser UI only; these fixtures are not native/provider receipts.
import {after,before,test} from 'node:test';
import {readFile} from 'node:fs/promises';
import {chromium,expect} from '@playwright/test';
import vm from 'node:vm';
let browser;
before(async()=>{browser=await chromium.launch({headless:true,executablePath:process.env.PLAYWRIGHT_CHROMIUM_EXECUTABLE_PATH});});
after(async()=>{await browser?.close();});
const origin='https://mail.example.test',root=new URL('../../modules/mail/service/ui/',import.meta.url);
const box='22222222-2222-4222-8222-222222222222',source='11111111-1111-4111-8111-111111111111',effect='33333333-3333-4333-8333-333333333333';
const sender='owner@example.test',recipient='recipient@external.test',historyID='verify-'+'7'.repeat(32);
const dictionary=vm.runInNewContext((await readFile(new URL('setup-canary-words.js',root),'utf8'))+'\nsetupCanaryWords');
async function fixture({language='en',path='/setup/canary',direct=false}={}){
 const context=await browser.newContext(),page=await context.newPage();const requests=[],posts=[];let operationID=historyID,version=3,state='planned',runState='waiting-producers',startMode='ok',sendMode='ok',readStatus=200,malformed='',mailboxAddress=sender;
 const now=new Date().toISOString(),expires=new Date(Date.now()+15*60*1000).toISOString();
 const run=()=>{const v={schema:'anas.mail-verification-run/v1',verification:{operation_id:operationID,revision:7,version,state:runState,created_at:now,expires_at:expires,enabled:false,can_enable:false,steps:[],effects:[{id:effect,kind:'outbound-canary',state}]}};
  if(malformed==='missing-outbound')v.verification.effects=[];
  if(malformed==='duplicate-outbound')v.verification.effects.push({id:'66666666-6666-4666-8666-666666666666',kind:'outbound-canary',state});
  if(malformed==='duplicate-effect-id')v.verification.effects.push({id:effect,kind:'notification-canary',state});
  if(malformed==='effect-state')v.verification.effects[0].state='observed';return v;};
 const canary=()=>{const v={schema:'anas.mail-verification-canary/v1',canary:{operation_id:operationID,version,effect_id:effect,state,run_state:runState,created_at:now,started_at:state==='planned'?null:now,finished_at:state==='observed'?now:null,historical:true,enabled:false,can_enable:false}};
  if(state==='observed')v.canary.smtp={state:'accepted',reason:'native-smtp-accepted',stage:'ack',smtp_code:250,started_at:now,finished_at:now,bytes:400};
  if(malformed==='enabled')v.canary.enabled=true;if(malformed==='version')v.canary.version++;if(malformed==='effect')v.canary.effect_id='not-an-effect';if(malformed==='time')v.canary.created_at='not-a-time';
  if(malformed==='valid-wrong-effect'||malformed==='send-wrong-effect'&&state==='observed')v.canary.effect_id='66666666-6666-4666-8666-666666666666';
  if(malformed==='run-state')v.canary.run_state='unknown';
  if(malformed==='expired-started'){v.canary.state='unknown';v.canary.reason='effect-outcome-unknown';}
  if(malformed==='send-old-version'&&state==='observed')v.canary.version=2;return v;};
 const reply=(route,value,status=200)=>route.fulfill({status,contentType:'application/json',body:JSON.stringify(value)});
 await context.route('**/*',async route=>{
  const req=route.request(),url=new URL(req.url());requests.push({method:req.method(),path:url.pathname});
  if(url.pathname==='/setup/canary'||url.pathname==='/setup')return route.fulfill({contentType:'text/html',body:await readFile(new URL(url.pathname==='/setup'?'setup.html':'setup-canary.html',root),'utf8')});
  if(url.pathname.startsWith('/assets/'))return route.fulfill({contentType:url.pathname.endsWith('.js')?'text/javascript':'text/css',body:await readFile(new URL(url.pathname.slice(8),root),'utf8')});
  if(url.pathname==='/api/setup')return reply(route,{language,enabled:false,state:{revision:7,draft:{inbound:direct?'direct':'worker-r2',domain:'example.test',source_url:direct?'':'https://source.example.test',limits_confirmed:true,limits:{additional_mailboxes:2,aliases:3,mailbox_bytes:2147483648,messages_per_minute:30,cloud_bytes:2147483648,delivered_days:7},outbound:{provider:'direct'}}},checks:{},outbound_status:'unverified'});
  if(url.pathname==='/api/mailboxes')return reply(route,{language,mailboxes:[{id:box,status:'ready',address:mailboxAddress,addresses:[mailboxAddress]},{id:'44444444-4444-4444-8444-444444444444',status:'disabled',address:'disabled@example.test',addresses:['disabled@example.test']}]});
  if(url.pathname==='/api/ingress')return reply(route,{sources:[{id:source,provider:'worker-r2',mode:'active',domains:['example.test']},{id:'55555555-5555-4555-8555-555555555555',mode:'draining',domains:['example.test']}],public_ready:false});
  if(req.method()==='POST'){
   const body=req.postDataJSON();posts.push({path:url.pathname,body});
   if(url.pathname==='/api/setup/verification/canary'){operationID=body.operation_id;version=3;state='planned';if(startMode==='lost')return route.abort('failed');if(startMode==='conflict')return reply(route,{error:'verification-changed'},409);return reply(route,run());}
   if(url.pathname==='/api/setup/verification/canary/send'){if(sendMode==='lost')return route.abort('failed');state='observed';version++;return reply(route,canary());}
   throw Error('Unexpected effect: '+url.pathname);
  }
  if(url.pathname==='/api/setup/verification'||url.pathname==='/api/setup/verification/canary'){
   if(readStatus!==200)return reply(route,{error:'administrator-required'},readStatus);
   expect(url.searchParams.get('operation_id')).toBe(operationID);return reply(route,url.pathname.endsWith('/canary')?canary():run());
  }
  throw Error('Unexpected request: '+url.pathname);
 });
 await page.goto(origin+path+'?lang='+language);if(path==='/setup/canary')await expect(page.locator('#load')).toBeEnabled();
 return {context,page,requests,posts,setStart:value=>{startMode=value;},setSend:value=>{sendMode=value;},setRead:value=>{readStatus=value;},setMalformed:value=>{malformed=value;},setAddress:value=>{mailboxAddress=value;},setState:value=>{state=value;},setRunState:value=>{runState=value;}};
}
async function choose(f,{direct=false}={}){
 await f.page.locator('#sender').selectOption(box+' '+sender);if(!direct)await f.page.locator('#source').selectOption(source);
 await f.page.locator('#recipient').fill(recipient);await expect(f.page.locator('#prepare')).toBeDisabled();await f.page.locator('#consent').check();await expect(f.page.locator('#prepare')).toBeEnabled();
}
async function prepared(f){await choose(f);await f.page.locator('#prepare').click();await expect(f.page.locator('#send')).toBeEnabled();}

test('canary UI requires exact consent and a separate once-only send; native acceptance stays distinct',async()=>{
 const f=await fixture({language:'zh-CN'});try{
  await expect(f.page.locator('#sender option')).toHaveCount(2);await expect(f.page.locator('#source option')).toHaveCount(2);expect(f.posts).toEqual([]);
  await prepared(f);expect(f.posts.length).toBe(1);const request=f.posts[0];expect(request.path).toBe('/api/setup/verification/canary');expect(request.body).toMatchObject({revision:7,source_id:source,mailbox_id:box,address:sender,recipient});expect(request.body.operation_id).toMatch(/^verify-[a-f0-9]{32}$/);
  await expect(f.page.locator('#target')).toHaveText(sender+' → '+recipient);await expect(f.page.locator('#recipient')).toBeDisabled();
  await f.page.locator('#send').click({clickCount:2});await expect(f.page.locator('#status')).toHaveText(dictionary['zh-CN'].accepted);
  expect(f.posts.filter(x=>x.path.endsWith('/send'))).toEqual([{path:'/api/setup/verification/canary/send',body:{operation_id:request.body.operation_id,version:3}}]);
  await expect(f.page.locator('#send')).toBeDisabled();await expect(f.page.locator('#result')).toContainText(dictionary['zh-CN'].unverified);await expect(f.page.locator('#enable')).toHaveCount(0);
  expect(f.requests.some(x=>x.path.includes('/activate'))).toBe(false);expect(await f.page.evaluate(()=>Object.keys({...localStorage,...sessionStorage}))).toEqual([]);
 }finally{await f.context.close();}
});
test('canary UI preserves unknown send and never replays it from history or a page reload',async()=>{
 const f=await fixture();try{
  await prepared(f);const id=f.posts[0].body.operation_id;f.setSend('lost');await f.page.locator('#send').click();await expect(f.page.locator('#status')).toHaveText(dictionary.en.unknown);
  await f.page.locator('#read').click();await expect(f.page.locator('#status')).toHaveText(dictionary.en.prepared);await expect(f.page.locator('#send')).toBeDisabled();expect(f.posts.filter(x=>x.path.endsWith('/send')).length).toBe(1);
  await f.page.reload();await expect(f.page.locator('#load')).toBeEnabled();await f.page.locator('#operation').fill(id);await f.page.locator('#read').click();await expect(f.page.locator('#result')).toContainText(dictionary.en.prepared);await expect(f.page.locator('#send')).toBeDisabled();expect(f.posts.length).toBe(2);
 }finally{await f.context.close();}
});
test('canary UI lost preparation recovers by read only and still requires an explicit send',async()=>{
 const f=await fixture();try{
  await choose(f);f.setStart('lost');await f.page.locator('#prepare').click();await expect(f.page.locator('#status')).toHaveText(dictionary.en.unknown);expect(f.posts.length).toBe(1);
  await f.page.locator('#read').click();await expect(f.page.locator('#send')).toBeEnabled();expect(f.posts.length).toBe(1);await f.page.locator('#send').click();await expect(f.page.locator('#status')).toHaveText(dictionary.en.accepted);expect(f.posts.length).toBe(2);
 }finally{await f.context.close();}
});
test('canary UI refuses changed local consent and mismatched or enabled historical responses',async t=>{
 await t.test('changed recipient cannot use prepared consent',async()=>{const f=await fixture();try{await prepared(f);await f.page.locator('#recipient').evaluate(e=>{e.value='different@external.test';e.dispatchEvent(new Event('input',{bubbles:true}));});await expect(f.page.locator('#send')).toBeDisabled();await f.page.locator('#send').evaluate(e=>e.dispatchEvent(new MouseEvent('click',{bubbles:true})));expect(f.posts.length).toBe(1);}finally{await f.context.close();}});
 for(const type of ['enabled','version','effect','time'])await t.test(type,async()=>{const f=await fixture();try{await prepared(f);f.setMalformed(type);await f.page.locator('#read').click();await expect(f.page.locator('#status')).toHaveText(dictionary.en.unknown);await expect(f.page.locator('#result')).toBeEmpty();await expect(f.page.locator('#send')).toBeDisabled();expect(f.posts.length).toBe(1);}finally{await f.context.close();}});
});
test('canary UI clears prior authority on denial and clears page memory on leave',async()=>{
 const f=await fixture();try{
  await prepared(f);f.setRead(403);await f.page.locator('#read').click();await expect(f.page.locator('#status')).toHaveText(dictionary.en.forbidden);await expect(f.page.locator('#recipient')).toHaveValue('');await expect(f.page.locator('#result')).toBeEmpty();await expect(f.page.locator('#send')).toBeDisabled();
  await f.page.evaluate(()=>dispatchEvent(new PageTransitionEvent('pagehide')));await expect(f.page.locator('#operation')).toHaveValue('');await expect(f.page.locator('#load')).toBeDisabled();expect(f.posts.length).toBe(1);expect(await f.page.evaluate(()=>Object.keys({...localStorage,...sessionStorage}))).toEqual([]);
 }finally{await f.context.close();}
});
test('canary UI direct receiving sends an empty source binding and a conflict stays unverified',async()=>{
 const f=await fixture({direct:true});try{
  await choose(f,{direct:true});f.setStart('conflict');await f.page.locator('#prepare').click();await expect(f.page.locator('#status')).toHaveText(dictionary.en.changed);expect(f.posts[0].body.source_id).toBe('');await expect(f.page.locator('#send')).toBeDisabled();await expect(f.page.locator('#enable')).toHaveCount(0);
 }finally{await f.context.close();}
});
test('canary UI eight languages and hostile source text remain text with no stored consent',async()=>{
 const languages=['de','en','es','fr','ja','ko','zh-CN','zh-TW'];expect(Object.keys(dictionary).sort()).toEqual(languages);const keys=Object.keys(dictionary.en).sort();
 for(const words of Object.values(dictionary)){expect(Object.keys(words).sort()).toEqual(keys);for(const value of Object.values(words))expect(typeof value==='string'&&value.length>0).toBe(true);}
 const f=await fixture();try{
  for(const language of languages){await f.page.locator('#language').selectOption(language);await expect(f.page.locator('#title')).toHaveText(dictionary[language].title);await expect(f.page.locator('#boundary')).toHaveText(dictionary[language].boundary);}
  f.setAddress('<img src=x onerror="globalThis.canaryInjected=true">@example.test');await f.page.locator('#load').click();await expect(f.page.locator('#sender option')).toHaveCount(2);expect(await f.page.evaluate(()=>globalThis.canaryInjected)).toBeUndefined();await expect(f.page.locator('img')).toHaveCount(0);expect(f.posts).toEqual([]);
 }finally{await f.context.close();}
});
test('canary UI is reachable from the real final tutorial step in the chosen language',async()=>{
 const f=await fixture({language:'zh-CN',path:'/setup'});try{
  await f.page.locator('#steps button').last().click();await expect(f.page.locator('#canary-link')).toHaveText(dictionary['zh-CN'].link);await expect(f.page.locator('#canary-link')).toHaveAttribute('href','/setup/canary?lang=zh-CN');expect(f.posts).toEqual([]);
 }finally{await f.context.close();}
});

test('canary UI binds both historical views and send replies to the exact outbound effect',async t=>{
 for(const type of ['valid-wrong-effect','missing-outbound','duplicate-outbound','duplicate-effect-id','effect-state','run-state'])await t.test(type,async()=>{
  const f=await fixture();try{await prepared(f);f.setMalformed(type);await f.page.locator('#read').click();await expect(f.page.locator('#read')).toBeEnabled();
   expect(await f.page.locator('#send').isEnabled()).toBe(false);expect(await f.page.locator('#result').textContent()).toBe('');expect(await f.page.locator('#status').textContent()).toBe(dictionary.en.unknown);expect(f.posts.length).toBe(1);
   f.setMalformed('');await f.page.locator('#read').click();await expect(f.page.locator('#send')).toBeEnabled();expect(f.posts.length).toBe(1);
  }finally{await f.context.close();}
 });
 await t.test('actual expired started effect projection remains unknown and unsendable',async()=>{const f=await fixture();try{await prepared(f);f.setState('started');f.setRunState('unknown');f.setMalformed('expired-started');await f.page.locator('#read').click();await expect(f.page.locator('#read')).toBeEnabled();expect(await f.page.locator('#send').isEnabled()).toBe(false);expect(await f.page.locator('#result').textContent()).toContain(dictionary.en.unknown);expect(f.posts.length).toBe(1);}finally{await f.context.close();}});
 for(const type of ['send-wrong-effect','send-old-version'])await t.test(type,async()=>{const f=await fixture();try{await prepared(f);f.setMalformed(type);await f.page.locator('#send').click();await expect(f.page.locator('#read')).toBeEnabled();expect(await f.page.locator('#send').isEnabled()).toBe(false);expect(await f.page.locator('#result').textContent()).toBe('');expect(await f.page.locator('#status').textContent()).toBe(dictionary.en.unknown);expect(f.posts.length).toBe(2);f.setMalformed('');await f.page.locator('#read').click();await expect(f.page.locator('#read')).toBeEnabled();expect(await f.page.locator('#result').textContent()).toContain(dictionary.en.accepted);expect(await f.page.locator('#send').isEnabled()).toBe(false);expect(f.posts.length).toBe(2);}finally{await f.context.close();}});
});
