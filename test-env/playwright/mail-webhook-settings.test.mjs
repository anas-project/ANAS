// TEST_CASES: MAILACCESS-T-006
import test from 'node:test';
import assert from 'node:assert/strict';
import { readFile } from 'node:fs/promises';
import vm from 'node:vm';
import { chromium } from '@playwright/test';

const origin='https://mail.example.test';
const source=new URL('../../modules/mail/service/ui/',import.meta.url);
const executable=process.env.MAIL_UI_BROWSER||'/Applications/Google Chrome.app/Contents/MacOS/Google Chrome';
const id='11111111-1111-1111-1111-111111111111', box='22222222-2222-2222-2222-222222222222';
async function fixture(t,{bound=true,linked=false,mismatch=false,required=false,delivery,language,path='/mail-access/settings'}={}){
 const browser=await chromium.launch({headless:true,executablePath:executable});t.after(()=>browser.close());
 const context=await browser.newContext({locale:'zh-CN'}),page=await context.newPage();
 const application={id,bound,declaration:{display_name:'Receiver <script>',configuration_entry_uri:'https://receiver.example.test/settings/mail',delivery_modes:['notification','body'],required_delivery_mode:required?'body':'',interfaces:['message_content','attachments','raw_mime','pagination'],required_interfaces:required?['raw_mime']:[],supports_history:true}};
 let subs=[],pending=mismatch;const saves=[],revokes=[];
 await page.route(origin+'/**',async route=>{
  const request=route.request(),u=new URL(request.url());let result;
  if(u.pathname==='/mail-access/settings')return route.fulfill({contentType:'text/html',body:await readFile(new URL('mail-access.html',source),'utf8')});
  if(u.pathname.startsWith('/assets/'))return route.fulfill({contentType:u.pathname.endsWith('.css')?'text/css':'application/javascript',body:await readFile(new URL(u.pathname.slice(8),source),'utf8')});
  const body=request.postDataJSON();
  switch(u.pathname){
   case '/api/mailboxes':result={display_name:'Alice',mailboxes:[{id:box,status:'ready',address:'alice@example.test',addresses:['alice@example.test','alias@example.test']}]};break;
   case '/api/mail/v1/configuration':if(body.discard_link)pending=false;if(pending)return route.fulfill({status:403,contentType:'application/json',body:'{"error":"mail-api-denied"}'});result={applications:[application],linked_application_id:linked?id:'',subscriptions:subs,...(delivery?{delivery_status:delivery}:{}),...(language?{language}:{})};break;
   case '/api/mail/v1/subscriptions':saves.push(body);subs=[{id:'subscription',application_id:id,mailbox_id:box,version:(body.version||0)+1,configuration:body.configuration,revoked:false}];linked=false;application.bound=true;result={subscription:subs[0],return_url:'https://receiver.example.test/settings/mail?state=fixed'};break;
   case '/api/mail/v1/subscriptions/revoke':revokes.push(body);subs[0].revoked=true;subs[0].version++;result={status:'revoked'};break;
   default:throw Error('Unexpected request '+u.pathname);
  }
  return route.fulfill({contentType:'application/json',body:JSON.stringify(result)});
 });
 await page.goto(origin+path);return {page,saves,revokes};
}
test('save chooses scope and history explicitly; update and revoke use the current version',async t=>{
 const {page,saves,revokes}=await fixture(t,{bound:false,linked:true});
 await page.locator('#subscription-form').waitFor({state:'visible'});
 assert.equal(await page.locator('#history').inputValue(),'none');assert.equal(await page.locator('#application').isDisabled(),true);
 await page.selectOption('#mode','body');await page.selectOption('#scope','addresses');await page.locator('#address-options input[value="alias@example.test"]').check();await page.locator('#interfaces input[value="attachments"]').check();await page.locator('#interfaces input[value="raw_mime"]').check();await page.selectOption('#history','all');await page.click('#save');await page.getByText('已保存，邮件投递尚不可用。',{exact:true}).waitFor();
 assert.deepEqual(saves[0],{version:0,application_id:id,mailbox_id:box,configuration:{delivery_mode:'body',interfaces:['attachments','raw_mime'],address_scope:'addresses',addresses:['alias@example.test'],history:'all'}});
 assert.equal(await page.locator('#return').getAttribute('href'),'https://receiver.example.test/settings/mail?state=fixed');
 await page.getByRole('button',{name:'编辑',exact:true}).click();assert.equal(await page.locator('#mailbox').isDisabled(),true);await page.selectOption('#history','none');await page.click('#save');await page.waitForFunction(()=>document.querySelector('#subscriptions').textContent.includes('仅新邮件'));
 assert.equal(saves[1].version,1);assert.equal(saves[1].id,'subscription');
 await page.locator('#subscriptions').getByRole('button',{name:'撤销',exact:true}).click();await page.getByRole('dialog').getByRole('button',{name:'保留订阅',exact:true}).click();assert.equal(revokes.length,0);
 await page.locator('#subscriptions').getByRole('button',{name:'撤销',exact:true}).click();await page.getByRole('dialog').getByRole('button',{name:'撤销',exact:true}).click();await page.locator('#subscriptions').getByText('已撤销',{exact:true}).waitFor();assert.deepEqual(revokes,[{id:'subscription',version:2}]);
 assert.equal(await page.locator('script:not([src])').count(),0);
});
test('unbound module requires its fixed entry; required mode and permissions cannot be dropped',async t=>{
 const {page}=await fixture(t,{bound:false,required:true});await page.locator('#subscription-form').waitFor({state:'visible'});assert.equal(await page.locator('#save').isDisabled(),true);assert.equal(await page.locator('#module-entry').getAttribute('href'),'https://receiver.example.test/settings/mail');assert.equal(await page.locator('#mode').inputValue(),'body');assert.equal(await page.locator('#mode option').count(),1);assert.equal(await page.locator('#interfaces input[value="raw_mime"]').isChecked(),true);assert.equal(await page.locator('#interfaces input[value="raw_mime"]').isDisabled(),true);
});
test('wrong-account link blocks configuration until the user discards it',async t=>{
 const {page,saves}=await fixture(t,{mismatch:true});await page.getByText('绑定已过期、已使用或属于另一账号。请返回模块重新发起，并确保两端登录同一账号。',{exact:true}).waitFor();assert.equal(await page.locator('#subscription-form').isHidden(),true);assert.equal(saves.length,0);await page.click('#discard');await page.locator('#subscription-form').waitFor({state:'visible'});assert.equal(saves.length,0);
});
test('every control has complete text in all eight languages',async()=>{
 const text=await readFile(new URL('mail-access-words.js',source),'utf8');const words=vm.runInNewContext(text+';mailAccessWords');assert.equal(Object.keys(words).length,8);for(const [language,entries]of Object.entries(words))for(const [key,value]of Object.entries(entries))assert.ok(typeof value==='string'&&value.length>0,language+':'+key);
});
test('selected-address scope needs an address; delivery status and language follow the service',async t=>{
 const {page,saves}=await fixture(t,{delivery:'available',language:'en'});await page.locator('#subscription-form').waitFor({state:'visible'});
 await page.getByText('Delivery is available.',{exact:false}).waitFor();
 await page.selectOption('#scope','addresses');await page.click('#save');
 await page.getByText('Select at least one address, or choose all addresses in this mailbox.',{exact:true}).waitFor();assert.equal(saves.length,0);
 await page.locator('#address-options input[value="alias@example.test"]').check();await page.click('#save');await page.getByText('Subscription saved.',{exact:true}).waitFor();assert.equal(saves.length,1);
});
test('lang in the address overrides the service default',async t=>{
 const {page}=await fixture(t,{language:'en',path:'/mail-access/settings?lang=fr'});await page.locator('#subscription-form').waitFor({state:'visible'});
 assert.equal(await page.locator('h1').textContent(),'Webhooks mail');assert.equal(await page.locator('#back').getAttribute('href'),'/?lang=fr');
});
