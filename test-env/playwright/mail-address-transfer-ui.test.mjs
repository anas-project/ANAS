// TEST_CASES: MAILMOD-T-116
// Controlled DOM only. These fixtures do not establish real personnel authority,
// directory effects, source closure, PostgreSQL durability or public delivery.
import {before,after,test} from 'node:test';
import assert from 'node:assert/strict';
import {readFile} from 'node:fs/promises';
import vm from 'node:vm';
import {chromium,expect} from '@playwright/test';
let browser;
before(async()=>{browser=await chromium.launch({headless:true,...(process.env.PLAYWRIGHT_CHROMIUM_EXECUTABLE_PATH?{executablePath:process.env.PLAYWRIGHT_CHROMIUM_EXECUTABLE_PATH}:{})});});
after(async()=>{await browser?.close();});
const root=new URL('../../',import.meta.url),mail='https://mail.example.test',portal='https://portal.example.test';
const op='11111111-1111-4111-8111-111111111111',prep='22222222-2222-4222-8222-222222222222';
const preparation=()=>({id:prep,username:'new-user',display_name:'<img src=x onerror=alert(1)>',to_owner:'33333333-3333-4333-8333-333333333333',to_mailbox:'44444444-4444-4444-8444-444444444444'});
const review=()=>({operation_id:op,from_owner:'55555555-5555-4555-8555-555555555555',from_mailbox:'66666666-6666-4666-8666-666666666666',from_kind:'alias',address:'former@example.test',remaining_default:'old@example.test',preparation:preparation()});
const mailState=()=>({operation_id:op,version:7,phase:'confirmed',review:review(),effects:[]});
const portalState=()=>({schema:'anas.mail-address-transfer-result/v1',preparation_id:prep,revision:4,phase:'prepared',preparation:preparation(),review:review()});
async function fixture(kind,initial,mutate){
 const context=await browser.newContext(),page=await context.newPage(),posts=[],gets=[],origin=kind==='mail'?mail:portal;
 let state=structuredClone(initial),alerted=false;
 page.on('dialog',async d=>{alerted=true;await d.dismiss();});
 const directory=kind==='mail'?'modules/mail/service/ui/':'modules/user_portal/portal/ui/';
 await context.route('**/*',async route=>{
  const req=route.request(),u=new URL(req.url());
  if(u.origin!==origin){return route.abort();}
  if(u.pathname===(kind==='mail'?'/address-transfer':'/mail-transfer')){const file=kind==='mail'?'address-transfer.html':'mail-transfer.html';return route.fulfill({contentType:'text/html',body:(await readFile(new URL(directory+file,root),'utf8')).replace('__TRANSFER_PEER__',kind==='mail'?portal:mail)});}
  if(u.pathname.startsWith(kind==='mail'?'/assets/':'/static/')){const name=u.pathname.split('/').at(-1);if(!name.endsWith('.js'))return route.fulfill({contentType:'text/css',body:''});return route.fulfill({contentType:'text/javascript',body:await readFile(new URL(directory+name,root),'utf8')});}
  if(u.pathname==='/api/bootstrap'){gets.push(u.pathname);return route.fulfill({contentType:'application/json',body:JSON.stringify({authenticated:true,csrf:'component-only-csrf'})});}
  if(!u.pathname.startsWith(kind==='mail'?'/api/address-transfers':'/api/mail-transfers'))return route.abort();
  if(req.method()==='GET'){gets.push(u.pathname);return route.fulfill({contentType:'application/json',body:JSON.stringify(kind==='mail'?{schema:'anas.mail-address-transfer-operation/v1',operation:state}:state)});}
  const data=req.postDataJSON();posts.push({path:u.pathname,data,headers:req.headers()});
  const change=mutate?.(posts.length,data,state);
  if(change?.abort)return route.abort();if(change?.status)return route.fulfill({status:change.status,contentType:'application/json',body:JSON.stringify({error:change.error})});if(change?.state)state=change.state;
  if(change?.body)return route.fulfill({contentType:'application/json',body:JSON.stringify(change.body)});
  return route.fulfill({contentType:'application/json',body:JSON.stringify(kind==='mail'?{schema:'anas.mail-address-transfer-operation/v1',operation:state}:state)});
 });
 await page.goto(origin+(kind==='mail'?'/address-transfer?operation_id='+op:'/mail-transfer?preparation_id='+prep)+'&peer=https://foreign.invalid');
 await expect(page.locator('#state')).toContainText(kind==='mail'?op:prep);
 await expect(page.locator('#state button').first()).toBeEnabled();
 return {context,page,posts,gets,alerted:()=>alerted,setState:v=>{state=v;}};
}
test('R068 Mail uses the saved tuple and an explicit versioned action',async()=>{
 const f=await fixture('mail',mailState());try{
  await expect(f.page.locator('#state')).toContainText('former@example.test');await expect(f.page.locator('#state')).toContainText('old@example.test');
  await expect(f.page.locator('#state')).toContainText('<img src=x onerror=alert(1)>');assert.equal(await f.page.locator('#state img').count(),0);assert.equal(f.alerted(),false);
  const link=new URL(await f.page.locator('#peer').getAttribute('href'));assert.equal(link.origin,portal);assert.equal(link.searchParams.get('preparation_id'),prep);
  await f.page.getByRole('button',{name:'Withdraw previous address',exact:true}).click();assert.equal(f.posts.length,0);
  await f.page.locator('#state input[type=checkbox]').check();await f.page.getByRole('button',{name:'Withdraw previous address',exact:true}).click();
  await expect.poll(()=>f.posts.length).toBe(1);assert.deepEqual(f.posts[0].data,{operation_id:op,version:7,action:'withdraw'});
  assert.equal(f.posts[0].path,'/api/address-transfers/step');assert.equal(Object.hasOwn(f.posts[0].data,'proof'),false);
 }finally{await f.context.close();}
});
test('R068 Mail keeps an invalid write response unknown until an explicit read',async()=>{
 const f=await fixture('mail',mailState(),()=>({body:{schema:'wrong',operation:mailState()}}));try{
  await f.page.locator('#state input[type=checkbox]').check();await f.page.getByRole('button',{name:'Withdraw previous address',exact:true}).click();
  await expect(f.page.locator('#notice')).toContainText('Outcome unknown');assert.equal(f.posts.length,1);assert.equal(await f.page.getByRole('button',{name:'Withdraw previous address',exact:true}).count(),0);
  await f.page.locator('#state input[type=checkbox]').check();await f.page.getByRole('button',{name:'Confirm this version',exact:true}).click();assert.equal(f.posts.length,1);
  const actual=mailState();actual.version=8;actual.phase='withdraw-started';actual.effects=[{step:'withdraw',state:'unknown',reason:'not-confirmed'}];f.setState(actual);
  await f.page.locator('#state').getByRole('button',{name:'Read current state',exact:true}).click();
  await expect(f.page.getByRole('button',{name:'Read back uncertain effect',exact:true})).toBeVisible();assert.equal(f.posts.length,1);
  assert.equal(await f.page.getByRole('button',{name:'Withdraw previous address',exact:true}).count(),0);
 }finally{await f.context.close();}
});
test('R068 Portal confirms only the actual stored revision with its own CSRF',async()=>{
 const f=await fixture('portal',portalState());try{
  await f.page.getByRole('button',{name:'Confirm this version',exact:true}).click();assert.equal(f.posts.length,0);
  await f.page.locator('#state input[type=checkbox]').check();await f.page.getByRole('button',{name:'Confirm this version',exact:true}).click();
  await expect.poll(()=>f.posts.length).toBe(1);assert.deepEqual(f.posts[0].data,{version:4,confirmed:true});assert.equal(f.posts[0].headers['x-csrf-token'],'component-only-csrf');
  assert.equal(f.posts[0].path,'/api/mail-transfers/'+prep+'/authorize');
  const link=new URL(await f.page.locator('#peer').getAttribute('href'));assert.equal(link.origin,mail);assert.equal(link.searchParams.get('operation_id'),op);
  assert.equal(f.posts.some(v=>/commit|effect|step/.test(v.path)),false);assert.equal(await f.page.locator('#state img').count(),0);
 }finally{await f.context.close();}
});
test('R068 Portal never repeats an authorization after an ambiguous response',async()=>{
 const f=await fixture('portal',portalState(),()=>({body:{schema:'wrong',preparation_id:prep,revision:5}}));try{
  await f.page.locator('#state input[type=checkbox]').check();await f.page.getByRole('button',{name:'Confirm this version',exact:true}).click();await expect(f.page.locator('#notice')).toContainText('Outcome unknown');
  await expect(f.page.getByRole('button',{name:'Confirm this version',exact:true})).toBeEnabled();await f.page.getByRole('button',{name:'Confirm this version',exact:true}).click();assert.equal(f.posts.length,1);
  await f.page.locator('#state').getByRole('button',{name:'Read current state',exact:true}).click();await expect(f.page.locator('#notice')).toContainText('Not yet confirmed');assert.equal(f.posts.length,1);
 }finally{await f.context.close();}
});
test('R068 Portal renews before review and confirms only after reading the bound tuple',async()=>{
 const initial=portalState();initial.revision=3;initial.review=null;
 const f=await fixture('portal',initial);try{
  assert.equal(await f.page.locator('#state input[type=checkbox]').count(),0);
  assert.equal(await f.page.getByRole('button',{name:'Confirm this version',exact:true}).count(),0);
  await expect(f.page.locator('#state')).toContainText('Continuing authorization is not confirmation');
  await f.page.getByRole('button',{name:'Continue authorization',exact:true}).click();
  await expect.poll(()=>f.posts.length).toBe(1);assert.deepEqual(f.posts[0].data,{version:3,confirmed:false});
  const bound=portalState();Object.assign(bound.review,{from_claim_version:'claim-version-value',from_mailbox_version:'box-version-value',from_management_version:'management-version-value',replacement_claim_version:'replacement-version-value',mail_config_version:'mail-config-value'});
  Object.assign(bound.review.preparation,{version:3,to_mailbox_version:'new-box-version-value',to_creation_operation:'creation-value',portal_config_version:'portal-config-value'});
  f.setState(bound);await f.page.locator('#state').getByRole('button',{name:'Read current state',exact:true}).click();
  const confirm=f.page.getByRole('button',{name:'Confirm this version',exact:true});await expect(confirm).toBeEnabled();
  assert.equal(await f.page.getByRole('button',{name:'Continue authorization',exact:true}).count(),0);
  for(const value of ['Alias','claim-version-value','box-version-value','management-version-value','replacement-version-value','mail-config-value','new-box-version-value','creation-value','portal-config-value'])await expect(f.page.locator('#state')).toContainText(value);
  await confirm.click();assert.equal(f.posts.length,1);
  await f.page.locator('#state input[type=checkbox]').check();await confirm.click();
  await expect.poll(()=>f.posts.length).toBe(2);assert.deepEqual(f.posts[1].data,{version:4,confirmed:true});
 }finally{await f.context.close();}
});
test('R068 Portal requires a new read and consent after a stale version',async()=>{
 const f=await fixture('portal',portalState(),n=>n===1?{status:409,error:'operation_conflict'}:undefined);try{
  const confirm=f.page.getByRole('button',{name:'Confirm this version',exact:true}),box=f.page.locator('#state input[type=checkbox]');
  await box.check();await confirm.click();await expect(f.page.locator('#notice')).toContainText('Outcome unknown');
  await expect(confirm).toBeEnabled();await confirm.click();assert.equal(f.posts.length,1);
  const next=portalState();next.revision=5;f.setState(next);
  await f.page.locator('#state').getByRole('button',{name:'Read current state',exact:true}).click();
  await expect(confirm).toBeEnabled();await expect(box).not.toBeChecked();await confirm.click();assert.equal(f.posts.length,1);
  await box.check();await confirm.click();await expect.poll(()=>f.posts.length).toBe(2);assert.deepEqual(f.posts[1].data,{version:5,confirmed:true});
 }finally{await f.context.close();}
});
test('R068 Mail retries an unbound review from the saved operation without repeating confirmation',async()=>{
 const initial=mailState();initial.phase='review';initial.version=1;
 const f=await fixture('mail',initial,n=>n===1?{status:409,error:'transfer-portal-review-required'}:undefined);try{
  await f.page.locator('#state input[type=checkbox]').check();await f.page.getByRole('button',{name:'Confirm this version',exact:true}).click();
  await expect(f.page.locator('#notice')).toContainText('Portal has not saved this review');assert.equal(f.posts.length,1);
  await f.page.getByRole('button',{name:'Retry saving review to Portal',exact:true}).click();
  await expect.poll(()=>f.posts.length).toBe(2);assert.equal(f.posts[1].path,'/api/address-transfers/review');
  const saved=review();assert.deepEqual(f.posts[1].data,{operation_id:op,preparation_id:prep,from_owner:saved.from_owner,address:saved.address,replacement_default:saved.remaining_default});
 }finally{await f.context.close();}
});
test('R068 Mail can retry a step that waits for the old mailbox without calling it unknown',async()=>{
 const initial=mailState();initial.phase='claim-transferred';
 const f=await fixture('mail',initial,n=>n===1?{status:409,error:'transfer-mailbox-update-pending'}:undefined);try{
  const create=f.page.getByRole('button',{name:'Create new account',exact:true});
  await f.page.locator('#state input[type=checkbox]').check();await create.click();
  await expect(f.page.locator('#notice')).toContainText('Nothing was started');await expect(f.page.locator('#notice')).not.toContainText('Outcome unknown');
  await expect(create).toBeEnabled();await create.click();assert.equal(f.posts.length,1);
  await f.page.locator('#state input[type=checkbox]').check();await create.click();
  await expect.poll(()=>f.posts.length).toBe(2);assert.deepEqual(f.posts[1].data,{operation_id:op,version:7,action:'create'});
 }finally{await f.context.close();}
});
test('R068 both pages define all eight complete localized confirmation contracts',async()=>{
 const expected=['en','zh-CN','zh-TW','de','es','fr','ja','ko'];let previous=null;const mailOnly=['needsSync','receivingDomains','receivingReview','receivingServices','preparationInvalid','addressProtected','replacementInvalid'];
 for(const path of ['modules/mail/service/ui/address-transfer-words.js','modules/user_portal/portal/ui/mail-transfer-words.js']){
  const context={window:{}};vm.runInNewContext(await readFile(new URL(path,root),'utf8'),context);const words=context.window.ANAS_TRANSFER_WORDS;assert.deepEqual(Object.keys(words),expected);const keys=Object.keys(words.en).sort();assert.ok(keys.length>0);
  for(const lang of expected){assert.deepEqual(Object.keys(words[lang]).sort(),keys);for(const key of keys)assert.equal(typeof words[lang][key]==='string'&&words[lang][key].trim().length>0,true);}
  const shared=structuredClone(words);const pageOnly=path.includes('/mail/')?mailOnly:['usernameUnavailable'];for(const lang of expected)for(const key of pageOnly){assert.equal(typeof shared[lang][key],'string');delete shared[lang][key];}
  assert.equal(Object.keys(shared.en).length,59);
  const sorted=Object.fromEntries(expected.map(lang=>[lang,Object.fromEntries(Object.entries(shared[lang]).sort(([a],[b])=>a<b?-1:1))])),canonical=JSON.stringify(sorted);if(previous!==null)assert.equal(canonical,previous);previous=canonical;
 }
});
