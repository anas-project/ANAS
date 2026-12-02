// TEST_CASES: MAILMOD-T-106
// Presentation contracts for actual setup DOM and bounded synthetic history API
// responses. This is not an actual-source, PostgreSQL or public-delivery pass.
import {after,before,test} from 'node:test';
import {readFile} from 'node:fs/promises';
import {chromium,expect} from '@playwright/test';
let browser;
before(async()=>{browser=await chromium.launch({headless:true,...(process.env.PLAYWRIGHT_CHROMIUM_EXECUTABLE_PATH?{executablePath:process.env.PLAYWRIGHT_CHROMIUM_EXECUTABLE_PATH}:{})});});
after(async()=>{await browser?.close();});
const origin='https://mail.example.test',root=new URL('../../modules/mail/service/ui/',import.meta.url);
const source='11111111-1111-4111-8111-111111111111',generation='22222222-2222-4222-8222-222222222222',older='33333333-3333-4333-8333-333333333333';
const stamp='2026-11-15T00:00:00Z';
const entry=(id,extra={})=>({id,source_id:source,generation,subject_kind:'status',stage:'status',category:'source-authentication',reason:'unknown',source_reason_at:null,first_observed_at:stamp,last_observed_at:stamp,last_started_at:stamp,retry_until:null,observations:1,count_unit:'checks',recovered_at:null,recovery_stage:'',...extra});
async function fixture(){
 const context=await browser.newContext({locale:'en',timezoneId:'UTC'}),page=await context.newPage();
 const calls=[],writes=[],errors=[];let response={entries:[],next_before:'',pre_migration_history_unknown:true},status=200;
 page.on('pageerror',()=>errors.push('page-error'));
 await context.route('**/*',async route=>{
  const request=route.request(),url=new URL(request.url());
  if(request.method()!=='GET'){writes.push(url.pathname);return route.abort();}
  if(url.origin!==origin)throw Error('Unexpected external history request');
  if(url.pathname==='/setup')return route.fulfill({contentType:'text/html',body:await readFile(new URL('setup.html',root),'utf8')});
  if(url.pathname.startsWith('/assets/'))return route.fulfill({contentType:url.pathname.endsWith('.js')?'text/javascript':'text/css',body:await readFile(new URL(url.pathname.slice(8),root),'utf8')});
  if(url.pathname==='/api/setup')return route.fulfill({contentType:'application/json',body:JSON.stringify({state:{revision:0,draft:{}},language:'en',enabled:false,outbound_status:'not-configured',checks:{}})});
  if(url.pathname==='/api/ingress')return route.fulfill({contentType:'application/json',body:JSON.stringify({public_ready:false,sources:[{id:source,generation,provider:'cloud-relay',mode:'active',domains:['example.test'],local_check:'observed',cloud_check:'authentication-failed',cloud:null,local:{notice_error_counts:{'source-missing':1},error_counts:{}},history_check:'observed',history_recording_check:'recorded',history:{episodes:2,recovery_observed:1,recovery_unobserved:1,pre_migration_history_unknown:true}}]})});
  if(url.pathname==='/api/ingress/history'){calls.push(url.search);return route.fulfill({status,contentType:'application/json',body:JSON.stringify(status===200?response:{error:'history-unavailable'})});}
  throw Error('Unexpected history fixture request');
 });
 await page.goto(origin+'/setup');await expect(page.locator('#setup-form')).toBeVisible();await page.locator('#steps button').nth(5).click();
 return {context,page,calls,writes,errors,setResponse:(value,code=200)=>{response=value;status=code;}};
}

test('history stays separate from current18rows and reads bounded older generations only on request',async()=>{
 const f=await fixture();
 try{
  await expect(f.page.locator('#source-history')).toBeVisible();expect(f.calls).toEqual([]);
  await expect(f.page.locator('#runtime-sources article dt')).toHaveCount(18);
  await expect(f.page.locator('#source-history-current')).toContainText('Notification metadata errors: Source item not found: 1');
  f.setResponse({entries:[entry('30'),entry('20',{generation:older,subject_kind:'notice',stage:'message',category:'source-missing',recovered_at:'2026-11-15T00:01:00Z',recovery_stage:'message'})],next_before:'20',pre_migration_history_unknown:true});
  await f.page.locator('#source-history-read').click();await expect(f.page.locator('#source-history-entries article')).toHaveCount(2);
  await expect(f.page.locator('#source-history-entries')).toContainText(older);await expect(f.page.locator('#source-history-entries')).toContainText('Recovery observed for this operation');
  f.setResponse({entries:[entry('10',{stage:'download',subject_kind:'task',category:'source-copy-expired',reason:'retention-window-elapsed',source_reason_at:stamp,count_unit:'attempts'})],next_before:'',pre_migration_history_unknown:true});
  await f.page.locator('#source-history-more').click();await expect(f.page.locator('#source-history-entries article')).toHaveCount(1);
  await expect(f.page.locator('#source-history-entries')).toContainText('Delivered-copy retention window elapsed');
  await expect(f.page.locator('#source-history-entries [data-history-id="30"]')).toHaveCount(0);
  expect(f.calls).toEqual(['?limit=25','?limit=25&before=20']);expect(f.writes).toEqual([]);expect(f.errors).toEqual([]);
  expect(await f.page.evaluate(()=>JSON.stringify({...localStorage,...sessionStorage}))).toBe('{}');
 }finally{await f.context.close();}
});

test('untrusted reason and category text and missing observations stay unknown without raw echo',async()=>{
 const f=await fixture();
 try{
  f.setResponse({entries:[entry('10',{category:'private-untrusted-category',stage:'private-untrusted-stage',reason:'private-untrusted-reason',source_reason_at:stamp,first_observed_at:null,observations:null,count_unit:'private-untrusted-unit'})],next_before:'',pre_migration_history_unknown:true});
  await f.page.locator('#source-history-read').click();await expect(f.page.locator('#source-history-entries article')).toHaveCount(1);
  await expect(f.page.locator('#source-history-entries')).not.toContainText('private-untrusted');await expect(f.page.locator('#source-history-entries')).toContainText('Unknown');
  await expect(f.page.locator('#source-history')).toContainText('Earlier events and events outside this database snapshot are unknown.');
  f.setResponse({entries:[entry('9',{category:'source-copy-expired',reason:'capacity-pressure',source_reason_at:null})],next_before:'',pre_migration_history_unknown:true});
  await f.page.locator('#source-history-read').click();await expect(f.page.locator('#source-history-entries')).not.toContainText('Delivered copy removed under capacity pressure');
  f.setResponse({entries:[entry('8',{category:'source-authentication',reason:'capacity-pressure',source_reason_at:stamp})],next_before:'',pre_migration_history_unknown:true});
  await f.page.locator('#source-history-read').click();await expect(f.page.locator('#source-history-entries')).not.toContainText('Delivered copy removed under capacity pressure');
  expect(f.writes).toEqual([]);expect(f.errors).toEqual([]);
 }finally{await f.context.close();}
});

test('history permission loss and unavailable or invalid pages clear history without erasing current source observations',async()=>{
 const f=await fixture();
 try{
  for(const mode of ['403','503','duplicate-id','invalid-cursor','unsupported-history-coverage']){
   f.setResponse({entries:[entry('10')],next_before:'',pre_migration_history_unknown:true});await f.page.locator('#source-history-read').click();await expect(f.page.locator('#source-history-entries article')).toHaveCount(1);
   const value={entries:[entry('10')],next_before:'',pre_migration_history_unknown:true};let code=200;
   if(mode==='403'||mode==='503')code=Number(mode);
   if(mode==='duplicate-id')value.entries.push(entry('10'));
   if(mode==='invalid-cursor')value.next_before='invalid';
   if(mode==='unsupported-history-coverage')value.pre_migration_history_unknown=false;
   f.setResponse(value,code);await f.page.locator('#source-history-read').click();await expect(f.page.locator('#source-history-entries article')).toHaveCount(0);
   await expect(f.page.locator('#source-history-status')).toContainText('Unable to load or save. Retry.');await expect(f.page.locator('#runtime-sources article')).toHaveCount(1);
  }
  expect(f.writes).toEqual([]);expect(f.errors).toEqual([]);
 }finally{await f.context.close();}
});

test('source history has named messages in all8interface languages',async()=>{
 const source=await readFile(new URL('setup.js',root),'utf8');
 const match=source.match(/const sourceHistoryWords=([\s\S]*?);\nconst historyWord=/);expect(Boolean(match)).toBe(true);
 const words=JSON.parse(match[1]),languages=['de','en','es','fr','ja','ko','zh-CN','zh-TW'];
 for(const value of Object.values(words)){expect(Object.keys(value).sort()).toEqual(languages);for(const text of Object.values(value))expect(typeof text==='string'&&text.length>0).toBe(true);}
});
