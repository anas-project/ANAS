// TEST_CASES: MAILMOD-T-107
// Controlled presentation tests for the actual setup DOM and synthetic bounded
// API responses. These do not establish native delivery, PostgreSQL or quota.
import {after,before,test} from 'node:test';
import {readFile} from 'node:fs/promises';
import vm from 'node:vm';
import {chromium,expect} from '@playwright/test';
let browser;
before(async()=>{browser=await chromium.launch({headless:true,...(process.env.PLAYWRIGHT_CHROMIUM_EXECUTABLE_PATH?{executablePath:process.env.PLAYWRIGHT_CHROMIUM_EXECUTABLE_PATH}:{})});});
after(async()=>{await browser?.close();});
const origin='https://mail.example.test',root=new URL('../../modules/mail/service/ui/',import.meta.url);
const stamp='2026-11-15T02:00:00Z',start='2026-11-15T01:00:00Z';
const observed=()=>({schema:'anas.mail-outbound-results/v1',account_quota:{state:'unknown',remaining:null,reset_at:null},observation:{
 checked_at:stamp,last_attempt:stamp,last_success:stamp,source_started_at:start,last_error:'',freshness:'fresh',coverage:{state:'continuous',from:start,through:stamp,gap_reason:'',retention_limited:false},has_more:false,
 counts:{native_result_records:7,upstream_accepted:3,temporary_failure:2,permanent_failure:1,unknown_outcome:1},error_counts:{'temporary-rejection':1,'rate-limit-reported':1,'permanent-rejection':1,'native-result-inconsistent':1},
 scope:'native-smtp-egress-attempt-events',retry_owner:'postfix',recipient_inbox_arrival:'unverified'}});
const field=(page,key)=>page.locator('#outbound-results [data-outbound-result-field="'+key+'"]');
async function fixture(){
 const context=await browser.newContext({locale:'en',timezoneId:'UTC'}),page=await context.newPage();
 let value=observed(),status=200;const reads=[],unexpected=[],errors=[];
 page.on('pageerror',()=>errors.push('page-error'));
 await context.route('**/*',async route=>{
  const request=route.request(),url=new URL(request.url());
  if(url.origin!==origin){unexpected.push('external');return route.abort();}
  if(url.pathname==='/api/setup/outbound-results'&&request.method()==='POST'){
   reads.push({method:request.method(),query:url.search,bodyBytes:request.postDataBuffer()?.length??0,origin:await request.headerValue('origin')});
   return route.fulfill({status,contentType:'application/json',body:JSON.stringify(status===200?value:{error:'untrusted-api-error-text'})});
  }
  if(request.method()!=='GET'){unexpected.push('write');return route.abort();}
  if(url.pathname==='/setup')return route.fulfill({contentType:'text/html',body:await readFile(new URL('setup.html',root),'utf8')});
  if(url.pathname.startsWith('/assets/'))return route.fulfill({contentType:url.pathname.endsWith('.js')?'text/javascript':'text/css',body:await readFile(new URL(url.pathname.slice(8),root),'utf8')});
  if(url.pathname==='/api/setup')return route.fulfill({contentType:'application/json',body:JSON.stringify({state:{revision:0,draft:{}},language:'en',enabled:false,outbound_status:'not-configured',checks:{}})});
  if(url.pathname==='/api/ingress')return route.fulfill({contentType:'application/json',body:JSON.stringify({public_ready:false,sources:[{id:'11111111-1111-4111-8111-111111111111',generation:'22222222-2222-4222-8222-222222222222',provider:'cloud-relay',mode:'active',domains:['example.test'],local_check:'observed',cloud_check:'authentication-failed',cloud:null,local:{notice_error_counts:{'source-missing':1},error_counts:{}},history_check:'observed',history_recording_check:'recorded',history:{episodes:2,recovery_observed:1,recovery_unobserved:1,pre_migration_history_unknown:true}}]})});
  unexpected.push('unexpected-get');return route.abort();
 });
 await page.goto(origin+'/setup');await expect(page.locator('#setup-form')).toBeVisible();
 await expect(page.locator('#runtime-sources article dt')).toHaveCount(18);
 await page.locator('#steps button').nth(4).click();await expect(page.locator('#outbound-results')).toBeVisible();
 return {context,page,reads,unexpected,errors,set:(next,code=200)=>{value=next;status=code;},read:()=>page.locator('#outbound-results-refresh').click()};
}

test('saved outbound results require one explicit empty-body same-origin POST and remain distinct from current source observations',async()=>{
 const f=await fixture();
 try{
  expect(f.reads).toEqual([]);await expect(field(f.page,'native_result_records')).toHaveText('Unknown');
  const current=await f.page.locator('#runtime-sources').textContent(),history=await f.page.locator('#source-history-current').textContent(),provider=await f.page.locator('#provider').inputValue();
  await f.read();await expect(field(f.page,'native_result_records')).toHaveText('7');
  for(const [key,count]of Object.entries({upstream_accepted:3,temporary_failure:2,permanent_failure:1,unknown_outcome:1}))await expect(field(f.page,key)).toHaveText(String(count));
  await expect(field(f.page,'freshness')).toHaveText('Fresh');await expect(field(f.page,'coverage')).toHaveText('Continuous in this window');
  await expect(field(f.page,'quota_remaining')).toHaveText('Unknown');await expect(field(f.page,'quota_reset_at')).toHaveText('Unknown');
  await expect(f.page.locator('#outbound-results')).toContainText('not unique messages or recipients');
  await expect(f.page.locator('#outbound-results')).toContainText('rereading a different log segment');
  await expect(f.page.locator('#outbound-results')).toContainText('does not prove recipient inbox delivery');
  await expect(f.page.locator('#outbound-results')).toContainText('Native failures do not always include a remote SMTP refusal');
  expect(f.reads).toEqual([{method:'POST',query:'',bodyBytes:0,origin}]);
  expect(await f.page.locator('#runtime-sources').textContent()).toBe(current);expect(await f.page.locator('#source-history-current').textContent()).toBe(history);expect(await f.page.locator('#provider').inputValue()).toBe(provider);
  expect(await f.page.evaluate(()=>JSON.stringify({...localStorage,...sessionStorage}))).toBe('{}');expect(f.unexpected).toEqual([]);expect(f.errors).toEqual([]);
 }finally{await f.context.close();}
});

test('partial stale missing and unfinished observations stay bounded while quota and unknown classifications never become account facts',async()=>{
 const f=await fixture();
 try{
  let value=observed();Object.assign(value.observation,{freshness:'unknown',counts:null,error_counts:null,last_attempt:null,last_success:null,source_started_at:null});Object.assign(value.observation.coverage,{state:'unknown',from:null,through:null});
  f.set(value);await f.read();await expect(field(f.page,'freshness')).toHaveText('Unknown');await expect(field(f.page,'native_result_records')).toHaveText('Unknown');
  value=observed();Object.assign(value.observation,{freshness:'stale',last_error:'untrusted-internal-error'});Object.assign(value.observation.coverage,{state:'partial',gap_reason:'retained-history-limit',retention_limited:true});value.observation.error_counts={'rate-limit-reported':1,'account-quota-exhausted-reported':1,'untrusted-classification':2};
  f.set(value);await f.read();await expect(field(f.page,'native_result_records')).toHaveText('7');await expect(field(f.page,'freshness')).toHaveText('Stale or incomplete');await expect(field(f.page,'coverage')).toHaveText('Partial');await expect(field(f.page,'retention_limited')).toHaveText('Yes');
  await expect(field(f.page,'error_counts')).toContainText('reported by upstream');await expect(field(f.page,'error_counts')).toContainText('Unknown: 2');
  await expect(f.page.locator('#outbound-results')).not.toContainText('untrusted-');await expect(field(f.page,'last_error')).toHaveText('Unknown');
  await expect(field(f.page,'quota_remaining')).toHaveText('Unknown');await expect(field(f.page,'quota_reset_at')).toHaveText('Unknown');
  value=observed();Object.assign(value.observation,{freshness:'stale',has_more:true});f.set(value);await f.read();await expect(field(f.page,'has_more')).toHaveText('Yes');await expect(field(f.page,'native_result_records')).toHaveText('Unknown');
  value=observed();value.observation.coverage.state='partial';value.observation.counts={native_result_records:0,upstream_accepted:0,temporary_failure:0,permanent_failure:0,unknown_outcome:0};value.observation.error_counts={};f.set(value);await f.read();await expect(field(f.page,'native_result_records')).toHaveText('Unknown');
  value.observation.coverage.state='continuous';f.set(value);await f.read();await expect(field(f.page,'native_result_records')).toHaveText('0');
  expect(f.reads).toHaveLength(5);expect(f.unexpected).toEqual([]);expect(f.errors).toEqual([]);
 }finally{await f.context.close();}
});

test('unavailable permission and invalid saved-result responses clear only the result card without echoing raw details',async()=>{
 const f=await fixture();
 try{
  const current=await f.page.locator('#runtime-sources').textContent();
  for(const mode of ['403','503','count-overflow','count-mismatch','category-mismatch','quota-claim','invalid-time']){
   f.set(observed());await f.read();await expect(field(f.page,'native_result_records')).toHaveText('7');
   const value=observed();let status=200;
   if(mode==='403'||mode==='503')status=Number(mode);
   if(mode==='count-overflow')value.observation.counts.native_result_records=100001;
   if(mode==='count-mismatch')value.observation.counts.upstream_accepted=4;
   if(mode==='category-mismatch')value.observation.error_counts={};
   if(mode==='quota-claim')value.account_quota={state:'observed',remaining:5,reset_at:stamp};
   if(mode==='invalid-time')value.observation.coverage.through='untrusted-time';
   f.set(value,status);await f.read();await expect(field(f.page,'native_result_records')).toHaveText('Unknown');
   await expect(f.page.locator('#outbound-results-status')).toContainText('Saved results are unavailable');await expect(f.page.locator('#outbound-results')).not.toContainText('untrusted-');
   await expect(field(f.page,'quota_remaining')).toHaveText('Unknown');expect(await f.page.locator('#runtime-sources').textContent()).toBe(current);
  }
  expect(f.unexpected).toEqual([]);expect(f.errors).toEqual([]);
 }finally{await f.context.close();}
});

test('outbound result labels render in all eight named languages without rereading data',async()=>{
 const text=await readFile(new URL('setup.js',root),'utf8'),match=text.match(/const outboundResultWords=([\s\S]*?);\nconst outboundResultWord=/);
 expect(Boolean(match)).toBe(true);const words=vm.runInNewContext('('+match[1]+')'),languages=['de','en','es','fr','ja','ko','zh-CN','zh-TW'];
 for(const row of Object.values(words)){expect(Object.keys(row).sort()).toEqual(languages);for(const value of Object.values(row))expect(typeof value==='string'&&value.length>0).toBe(true);}
 const f=await fixture();
 try{
  await f.read();await expect(field(f.page,'native_result_records')).toHaveText('7');
  for(const language of languages){await f.page.locator('#language').selectOption(language);await expect(f.page.locator('#outbound-results h3')).toHaveText(words.title[language]);await expect(field(f.page,'freshness')).toHaveText(words.fresh[language]);await expect(field(f.page,'native_result_records')).toHaveText('7');}
  expect(f.reads).toHaveLength(1);expect(f.unexpected).toEqual([]);expect(f.errors).toEqual([]);
 }finally{await f.context.close();}
});
