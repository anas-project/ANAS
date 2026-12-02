// TEST_CASES: MAILMOD-T-114
// Controlled API responses render the actual product DOM. No real mail/PG or
// authorization success is claimed by these presentation-only cases.
import {after,before,test} from 'node:test';
import {readFile} from 'node:fs/promises';
import {chromium,expect} from '@playwright/test';
let browser;
before(async()=>{browser=await chromium.launch({headless:true,...(process.env.PLAYWRIGHT_CHROMIUM_EXECUTABLE_PATH?{executablePath:process.env.PLAYWRIGHT_CHROMIUM_EXECUTABLE_PATH}:{})});});
after(async()=>{await browser?.close();});
const root=new URL('../../modules/mail/service/ui/',import.meta.url),origin='https://mail.example.test',box='11111111-1111-4111-8111-111111111111',recordID='22222222-2222-4222-8222-222222222222';
const at='2026-11-15T05:06:07Z';
const recipient=(ordinal,address,state)=>({ordinal,address,state,reason:state==='upstream-accepted'?'upstream-accepted':state==='retrying'?'temporary-rejection':'native-acceptance-unobserved',smtp_code:state==='upstream-accepted'?250:null,enhanced_status:state==='upstream-accepted'?'2.0.0':null,classification:'native-result',native_at:state==='unknown'?null:at});
const initial=()=>({schema:'anas.mail-outbound-delivery/v1',records:[{id:recordID,envelope_from:'owner@example.test',authorized_at:at,native_accepted_at:at,native_removed_at:null,bounce_created_at:null,coverage:'continuous',reason:'native-queue-accepted',recipients:[recipient(0,'accepted@example.test','upstream-accepted'),recipient(1,'retry@example.test','retrying'),recipient(2,'unknown@example.test','unknown')]}],next:'',last_success:at,observation:'fresh',reason:'',has_more:false});
async function fixture(language='en'){
 const context=await browser.newContext(),page=await context.newPage();let result=initial(),status=200;const requests=[];
 await context.route('**/*',async route=>{const r=route.request(),u=new URL(r.url());requests.push({path:u.pathname,query:u.search,method:r.method()});
  if(u.pathname==='/outbound-delivery')return route.fulfill({contentType:'text/html',body:await readFile(new URL('outbound-delivery.html',root),'utf8')});
  if(u.pathname.startsWith('/assets/'))return route.fulfill({contentType:u.pathname.endsWith('.js')?'text/javascript':'text/css',body:await readFile(new URL(u.pathname.slice(8),root),'utf8')});
  if(u.pathname==='/api/outbound-delivery')return route.fulfill({status,contentType:'application/json',body:JSON.stringify(status===200?result:{error:'private-response-detail'})});
  if(u.pathname==='/left')return route.fulfill({contentType:'text/html',body:'<!doctype html><title>Left</title>'});
  throw Error('Unexpected request: '+u.pathname);
 });await page.goto(origin+'/outbound-delivery?mailbox_id='+box+'&lang='+language);await expect(page.locator('#refresh')).toBeEnabled();
 return {page,context,requests,set(value,code=200){result=value;status=code;}};
}
const rows=locator=>locator.evaluate(element=>Object.fromEntries([...element.querySelectorAll(':scope>dt')].map(label=>[label.textContent,label.nextElementSibling.textContent])));

test('R074 per-recipient results preserve distinct acceptance and unknown facts with GET-only refresh',async()=>{
 const f=await fixture();try{
  await expect(f.page.locator('#records article')).toHaveCount(1);await expect(f.page.locator('#records li')).toHaveCount(3);
  const first=await rows(f.page.locator('#records li dl').nth(0)),third=await rows(f.page.locator('#records li dl').nth(2));expect(first['Observed result']).toBe('Next SMTP server accepted');expect(first['SMTP / enhanced status']).toBe('250 / 2.0.0');expect(third['Observed result']).toBe('Unknown');expect(third['Native observation time']).toBe('Unknown');
  const facts=await rows(f.page.locator('#records article>dl'));expect(facts['Removed from the local queue']).toBe('Unknown');expect(facts['Native non-delivery notice created']).toBe('Unknown');
  await expect(f.page.locator('#description')).toContainText('do not prove arrival in an inbox');await expect(f.page.locator('#description')).toContainText('do not trigger another send');await expect(f.page.locator('button')).toHaveCount(2);
  expect(f.requests.filter(r=>r.path==='/api/outbound-delivery')).toEqual([{path:'/api/outbound-delivery',query:'?mailbox_id='+box,method:'GET'}]);expect(f.requests.every(r=>r.method==='GET')).toBe(true);
 }finally{await f.context.close();}
});

test('R074 gaps, duplicate recipients and unknown enum values never create a positive or raw error',async()=>{
 const f=await fixture('zh-CN');try{
  const v=initial();v.observation='stale';v.has_more=true;v.reason='native-source-changed';v.records[0].coverage='gap';v.records[0].reason='native-event-gap';v.records[0].recipients=[recipient(0,'same@example.test','unknown'),recipient(1,'same@example.test','unknown')];for(const r of v.records[0].recipients)r.reason='duplicate-envelope-recipient';v.records[0].recipients[1].state='private-state-marker';v.records[0].recipients[1].classification='private-class-marker';v.records[0].recipients[1].reason='private-reason-marker';
  f.set(v);await f.page.locator('#refresh').click();await expect(f.page.locator('#records li')).toHaveCount(2);await expect(f.page.locator('#records')).toContainText('重复信封收件人没有唯一结果');await expect(f.page.locator('#observation')).toContainText('部分原生记录尚未收集');
  const second=await rows(f.page.locator('#records li dl').nth(1));expect(second['观察结果']).toBe('未知');expect(second['分类']).toBe('未知');await expect(f.page.locator('body')).not.toContainText('private-');await expect(f.page.locator('#records')).not.toContainText('下一跳 SMTP 服务器已接受');
  expect(await f.page.evaluate(()=>JSON.stringify({...localStorage,...sessionStorage}))).toBe('{}');
 }finally{await f.context.close();}
});

test('R074 permission failure clears prior mailbox records and pagination preserves exact mailbox scope',async()=>{
 const f=await fixture();try{
  const v=initial();v.next=recordID;f.set(v);await f.page.locator('#refresh').click();await expect(f.page.locator('#more')).toBeVisible();f.set({...initial(),records:[],next:''});await f.page.locator('#more').click();await expect(f.page.locator('#records article')).toHaveCount(0);expect(f.requests.at(-1)).toEqual({path:'/api/outbound-delivery',query:'?mailbox_id='+box+'&before='+recordID,method:'GET'});
  f.set(initial());await f.page.locator('#refresh').click();await expect(f.page.locator('#records article')).toHaveCount(1);f.set(null,403);await f.page.locator('#refresh').click();await expect(f.page.locator('#records article')).toHaveCount(0);await expect(f.page.locator('#status')).toContainText('permission may have changed');await expect(f.page.locator('body')).not.toContainText('private-response-detail');expect(f.requests.every(r=>r.method==='GET')).toBe(true);
 }finally{await f.context.close();}
});

test('R074 language keys are complete and recipient text cannot become markup',async()=>{
 const source=await readFile(new URL('outbound-delivery-words.js',root),'utf8');const words=JSON.parse(source.split('const outboundDeliveryWords = ')[1].trim().replace(/;$/,''));expect(Object.keys(words).sort()).toEqual(['de','en','es','fr','ja','ko','zh-CN','zh-TW']);for(const language of Object.keys(words)){expect(Object.keys(words[language]).sort()).toEqual(Object.keys(words.en).sort());for(const value of Object.values(words[language]))expect(typeof value==='string'&&value.length>0).toBe(true);}
 const f=await fixture();try{const v=initial();v.records[0].recipients[0].address='<img src=x onerror=alert(1)>@example.test';f.set(v);await f.page.locator('#refresh').click();await expect(f.page.locator('#records img')).toHaveCount(0);await expect(f.page.locator('#records')).toContainText('<img src=x onerror=alert(1)>@example.test');await f.page.locator('#language').selectOption('ja');await expect(f.page.locator('#title')).toHaveText(words.ja.title);await expect(f.page.locator('html')).toHaveAttribute('lang','ja');expect(await f.page.evaluate(()=>JSON.stringify({...localStorage,...sessionStorage}))).toBe('{}');}finally{await f.context.close();}
});
