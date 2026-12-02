// TEST_CASES: MAILMOD-T-100
// Read-only observations of a real, nonempty production source. Exit zero
// means collection completed; this helper never declares R054/R061 or T100 passed.
import assert from 'node:assert/strict';
import crypto from 'node:crypto';
import fs from 'node:fs/promises';
import https from 'node:https';
import path from 'node:path';
import tls from 'node:tls';
import {chromium} from '@playwright/test';

const [inputFile,output]=process.argv.slice(2);
assert.ok(inputFile&&output&&process.argv.length===4);
const started=Date.now(),deadline=started+30000;
function budget(){
 const remaining=deadline-Date.now()-5000;
 assert.ok(remaining>0,'read-only observation window elapsed');
 return Math.min(8000,remaining);
}
async function privateJSON(file){
 assert.ok(path.isAbsolute(file));assert.equal(await fs.realpath(file),file);
 const info=await fs.lstat(file),parent=await fs.lstat(path.dirname(file));
 assert.ok(info.isFile()&&!info.isSymbolicLink()&&info.nlink===1&&info.size<=1024*1024);
 assert.equal(info.mode&0o777,0o600);assert.equal(parent.mode&0o777,0o700);
 return JSON.parse(await fs.readFile(file,'utf8'));
}
assert.ok(path.isAbsolute(output));assert.equal(await fs.realpath(path.dirname(output)),path.dirname(output));
await fs.mkdir(output,{mode:0o700});const secret=path.join(output,'private');await fs.mkdir(secret,{mode:0o700});
const save=(name,value)=>fs.writeFile(path.join(secret,name),JSON.stringify(value,null,2)+'\n',{mode:0o600,flag:'wx'});
const result={schema:'anas.mail-source-status-observation/v1',test_case:'MAILMOD-T-100',
 passed:null,requirement_passes:[],observation_completed:false,source_card_observed:false,
 draft_or_runtime_changed:false,new_IAM_login:false,credential_values_or_hashes_emitted:false,
 script_sha256:crypto.createHash('sha256').update(await fs.readFile(new URL(import.meta.url))).digest('hex'),
 boundary:'Existing real admin session only. Reads actual source API and Tutorial card; missing required indicators remain gaps. No rate-limit injection, adaptive-backoff proof, or complete requirement pass.'};
const audit={non_GET_attempts:0,external_attempts_blocked:0,external_requests_sent:0,cookie_in_console:false};
let browser,page,input,cookie;

function actualGET(endpoint){
 assert.ok(['/api/ingress','/healthz'].includes(endpoint));
 const a=input.browser,url=new URL(a.origins.mail),leaf=new crypto.X509Certificate(a.leaf_pem),limit=budget();
 return new Promise((resolve,reject)=>{
  let bytes=0;const chunks=[];
  const request=https.get({hostname:'127.0.0.1',port:10000,path:endpoint,servername:url.hostname,
   headers:{Host:url.host,Cookie:cookie.name+'='+cookie.value,Accept:'application/json'},
   ca:a.ca_pem,rejectUnauthorized:true,
   checkServerIdentity:(_name,certificate)=>tls.checkServerIdentity(url.hostname,certificate)||
    (new crypto.X509Certificate(certificate.raw).fingerprint256===leaf.fingerprint256?undefined:new Error('actual fixture leaf differs'))},response=>{
    response.on('data',chunk=>{bytes+=chunk.length;if(bytes>1024*1024)request.destroy(new Error('bounded source response exceeded'));else chunks.push(chunk);});
    response.on('error',error=>{clearTimeout(timer);reject(error);});
    response.on('end',()=>{clearTimeout(timer);try{
      const raw=Buffer.concat(chunks).toString('utf8');assert.ok(!raw.includes(cookie.value));
      resolve({status:response.statusCode,body:JSON.parse(raw)});
     }catch(error){reject(error);}});
   });
  const timer=setTimeout(()=>request.destroy(new Error('verified source request elapsed')),limit);
  request.on('error',error=>{clearTimeout(timer);reject(error);});
 });
}

function actualSource(body){
 assert.equal(body.public_ready,false);assert.ok(Array.isArray(body.sources));assert.equal(body.sources.length,1);
 const source=body.sources[0],wanted=input.source;
 assert.equal(source.id,wanted.id);assert.equal(source.provider,'cloud-relay');assert.equal(source.mode,wanted.mode);
 assert.deepEqual(source.domains,['nan.hlong.wang']);assert.equal(source.local_check,'observed');assert.equal(source.cloud_check,'observed');
 assert.equal(source.cloud.source_id,wanted.id);assert.equal(source.cloud.generation,wanted.generation);
 assert.equal(source.cloud.capacity_bytes,wanted.capacity_bytes);assert.equal(source.cloud.delivered_days,wanted.delivered_days);
 assert.equal(source.cloud.account_quota,'unknown');
 assert.ok(Date.parse(source.local.last_poll)>=Date.parse(input.expected.last_poll));
 assert.ok(source.local.backlog>=input.expected.minimum_backlog&&source.local.task_errors>=input.expected.minimum_task_errors);
 assert.ok(source.local.next_attempt&&Number.isFinite(Date.parse(source.local.next_attempt)),'actual unfinished task retry timestamp required');
 assert.ok(!JSON.stringify(body).includes(cookie.value));
 return source;
}

async function readDraft(){
 return page.evaluate(async timeout=>{
  const response=await fetch('/api/setup',{credentials:'same-origin',cache:'no-store',redirect:'error',signal:AbortSignal.timeout(timeout)});
  return {status:response.status,body:await response.json()};
 },budget());
}

async function observe(){
 input=await privateJSON(inputFile);
 assert.equal(input.schema,'anas.mail-source-status-observer-input/v1');
 assert.deepEqual(Object.keys(input).sort(),['browser','expected','schema','source']);
 const a=input.browser,wanted=input.source;
 // The UI-only login has its own truthful schema; it is never labelled as a
 // native/Roundcube capture. Both inputs contain an actual authorized cookie.
 assert.ok(['anas.mail-restore-private/v1','anas.mail-source-status-admin-private/v1'].includes(a.schema));
 if(a.schema==='anas.mail-source-status-admin-private/v1'){
  assert.equal(a.provider,'llng');assert.deepEqual(Object.keys(a.origins).sort(),['iam','mail','portal']);
  assert.equal(a.cookies.length,1);
 }
 assert.ok(['casdoor','llng'].includes(a.provider));
 assert.equal(a.origins.mail,'https://mail.nan.hlong.wang:10000');
 assert.match(wanted.id,/^[a-f0-9]{8}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{12}$/);
 assert.match(wanted.generation,/^[a-f0-9]{8}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{12}$/);
 assert.ok(['active','draining'].includes(wanted.mode));
 assert.ok(Number.isSafeInteger(wanted.capacity_bytes)&&wanted.capacity_bytes>0);
 assert.ok(Number.isSafeInteger(wanted.delivered_days)&&wanted.delivered_days>0);
 assert.ok(Number.isFinite(Date.parse(input.expected.last_poll)));
 assert.ok(Number.isSafeInteger(input.expected.minimum_backlog)&&input.expected.minimum_backlog>=1);
 assert.ok(Number.isSafeInteger(input.expected.minimum_task_errors)&&input.expected.minimum_task_errors>=1);
 const cookies=a.cookies.filter(value=>value.name==='__Host-anas-mail-session'&&value.domain==='mail.nan.hlong.wang');
 assert.equal(cookies.length,1);cookie=cookies[0];
 assert.ok(cookie.secure&&cookie.httpOnly&&cookie.path==='/'&&cookie.value&&!/[\r\n;]/.test(cookie.value));
 const preflight=await actualGET('/api/ingress');await save('actual-source-preflight.json',preflight);
 if(preflight.status===401){
  result.observation_completed=true;result.reason='existing_real_admin_session_no_longer_authorized';
  result.not_observed=true;return;
 }
 assert.equal(preflight.status,200);actualSource(preflight.body);
 const leaf=new crypto.X509Certificate(a.leaf_pem),pin=crypto.createHash('sha256')
  .update(leaf.publicKey.export({type:'spki',format:'der'})).digest('base64');
 browser=await chromium.launch({headless:true,timeout:budget(),
  ...(process.env.MAIL_FORMAL_CHROME_EXECUTABLE?{executablePath:process.env.MAIL_FORMAL_CHROME_EXECUTABLE}:{}),
  args:['--no-proxy-server','--host-resolver-rules=MAP mail.nan.hlong.wang 127.0.0.1','--ignore-certificate-errors-spki-list='+pin]});
 const context=await browser.newContext({serviceWorkers:'block'});await context.addCookies(cookies);
 await context.route('**/*',route=>{
  const request=route.request(),url=new URL(request.url());
  if(url.origin!==a.origins.mail||url.username||url.password){audit.external_attempts_blocked++;return route.abort();}
  if(request.method()!=='GET'){audit.non_GET_attempts++;return route.abort();}
  return route.continue();
 });
 context.on('console',message=>{if(message.text().includes(cookie.value))audit.cookie_in_console=true;});
 page=await context.newPage();page.setDefaultTimeout(budget());
 await page.goto(a.origins.mail+'/setup?lang=en',{waitUntil:'domcontentloaded',timeout:budget()});
 await page.locator('#setup-form').waitFor({state:'visible',timeout:budget()});
 await page.locator('#language').selectOption('en',{timeout:budget()});
 const before=await readDraft();assert.equal(before.status,200);assert.equal(before.body.enabled,false);
 await save('actual-draft-before.json',before.body.state);
 await page.locator('#steps button').nth(5).click({timeout:budget()});
 await page.locator('.wizard-step[data-step="verify"]').waitFor({state:'visible',timeout:budget()});
 await page.locator('#runtime-refresh').waitFor({state:'visible',timeout:budget()});
 await page.waitForFunction(()=>!document.getElementById('runtime-refresh').disabled,null,{timeout:budget()});
 const waiting=page.waitForResponse(response=>response.request().method()==='GET'&&response.url()===a.origins.mail+'/api/ingress',{timeout:budget()});
 await page.locator('#runtime-refresh').click({timeout:budget()});
 const response=await waiting;
 if(response.status()===401){
  result.observation_completed=true;result.not_observed=true;result.reason='existing_real_session_revoked_during_observation';return;
 }
 assert.equal(response.status(),200);const body=await response.json(),source=actualSource(body);
 await save('actual-source-render-response.json',body);
 const expected=await page.evaluate(value=>({
  'Source ID':value.id,
  'Last successful retrieval':new Date(value.local.last_poll).toLocaleString('en'),
  'Local pending / errors':`${value.local.backlog} / ${value.local.task_errors}${value.local.poll_error?' · '+value.local.poll_error:''}`,
  'Cloud used / capacity (bytes)':`${value.cloud.used_bytes.toLocaleString('en')} / ${value.cloud.capacity_bytes.toLocaleString('en')}${value.cloud.alert?' · Capacity or admission limit':''}`,
  'Provider account quota':'Unknown'
 }),source);
 await page.waitForFunction(({id,expected})=>{
  const cards=[...document.querySelectorAll('#runtime-sources article')].filter(card=>card.textContent.includes(id));
  if(cards.length!==1)return false;
  const rows=Object.fromEntries([...cards[0].querySelectorAll('dt')].map(item=>[item.textContent,item.nextElementSibling?.textContent]));
  return Object.entries(expected).every(([key,value])=>rows[key]===value);
 },{id:wanted.id,expected},{timeout:budget()});
 const card=page.locator('#runtime-sources article').filter({hasText:wanted.id});assert.equal(await card.count(),1);
 const observed=await card.evaluate(element=>({title:element.querySelector('h3')?.textContent,
  rows:[...element.querySelectorAll('dt')].map(item=>({label:item.textContent,value:item.nextElementSibling?.textContent}))}));
 assert.equal(observed.title,'VPS · '+(wanted.mode==='active'?'Active':'Draining'));
 await save('actual-source-card.json',observed);
 const labels=observed.rows.map(row=>row.label);
 const retentionShown=labels.some(label=>/retention|delivered.*days/i.test(label));
 const nextAttemptShown=labels.some(label=>/next.*(attempt|retrieval)|backoff|retry.*(at|after|delay)/i.test(label));
 const after=await readDraft();assert.equal(after.status,200);assert.deepEqual(after.body.state,before.body.state);
 assert.equal(after.body.enabled,false);assert.equal(await page.locator('#enable').count(),0);
 assert.ok(!JSON.stringify(observed).includes(cookie.value));assert.equal(audit.cookie_in_console,false);
 assert.equal(audit.non_GET_attempts,0);assert.equal(audit.external_attempts_blocked,0);
 result.observation_completed=true;result.source_card_observed=true;result.provider=a.provider;
 result.checks={actual_API_and_Tutorial_same_source:true,actual_nonempty_backlog_and_error_counts_rendered:true,
  actual_successful_poll_time_rendered:true,actual_used_capacity_rendered:true,
  actual_unknown_provider_quota_kept_unknown:true,original_draft_and_disabled_state_unchanged:true};
 result.actual={mode:source.mode,backlog:source.local.backlog,task_errors:source.local.task_errors,
  capacity_bytes:source.cloud.capacity_bytes,delivered_days:source.cloud.delivered_days,
  retry_timestamp_present_in_API:true};
 result.required_UI_indicators={actual_source_retention_days_displayed:retentionShown,
  actual_next_task_attempt_displayed:nextAttemptShown};
 result.observed_UI_gaps=[...(!retentionShown?['actual_source_retention_days_not_displayed']:[]),
  ...(!nextAttemptShown?['actual_next_task_attempt_not_displayed']:[])];
 result.all_required_UI_indicators_displayed=retentionShown&&nextAttemptShown;
}

try{await observe();}
catch(error){
 result.failure=error?.code||error?.name||'Error';result.observation_completed=false;
 await save('failure.json',{type:error?.name||'Error',message:String(error?.message||error),stack:error?.stack||''});
}
finally{
 if(browser){
  let timer;
  try{await Promise.race([browser.close(),new Promise((_,reject)=>{timer=setTimeout(()=>reject(new Error('owned browser close elapsed')),5000);})]);}
  catch{result.observation_completed=false;result.browser_cleanup_failed=true;result.owner_inspection_required=true;}
  finally{clearTimeout(timer);}
 }
 result.audit=audit;result.elapsed_seconds=(Date.now()-started)/1000;
 await fs.writeFile(path.join(output,'result.json'),JSON.stringify(result,null,2)+'\n',{mode:0o600,flag:'wx'});
 console.log(JSON.stringify(result));
}
if(!result.observation_completed)process.exitCode=1;
