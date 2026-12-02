// TEST_CASES: MAILMOD-T-100
// Independent R061 observations of T100's actual source, combined in review
// with existing T102 evidence. This does not rerun T102 or alter T100 phases.
import assert from 'node:assert/strict';
import crypto from 'node:crypto';
import fs from 'node:fs/promises';
import https from 'node:https';
import path from 'node:path';
import tls from 'node:tls';
import {chromium} from '@playwright/test';

const [mode,inputFile,output]=process.argv.slice(2),started=Date.now(),deadline=started+30000;
const legacyObserverSHA='beb289dc13af05e94d3c33aeb0bb1810eb1c10dbaad910cf9594c494f3868b1c';
const codes={
 '':'None observed','source-authentication':'Source authentication failed','source-rate-limited':'Rate limited',
 'source-missing':'Source item not found','source-copy-expired':'Source copy expired',
 'source-content-changed':'Source content changed','source-identity-changed':'Source identity changed',
 'source-binding-unconfirmed':'Source binding unconfirmed','source-generation-changed':'Source generation changed',
 'source-unavailable':'Source unavailable','local-staging-unavailable':'Local staging unavailable',
 'local-cleanup-unconfirmed':'Local cleanup unconfirmed','ledger-unavailable':'Local task ledger unavailable',
 'native-unconfirmed':'DMS result unconfirmed','native-prepared':'DMS task prepared','native-submitting':'DMS submission in progress',
 'native-queued':'Queued in DMS','native-unknown':'DMS outcome unknown','native-retryable':'DMS temporary refusal',
 'native-rejected':'DMS permanent refusal','native-cleanup-unconfirmed':'DMS staging cleanup unconfirmed',
 'source-read-failed':'Source route read failed','source-state-unrecognized':'Source route state unrecognized',
 'source-write-unconfirmed':'Source route write unconfirmed','source-readback-failed':'Source route readback failed',
 'source-readback-unconfirmed':'Source route readback unconfirmed','unknown-error':'Unknown error category'
};
const result={schema:'anas.mail-source-status-r061-observation/v1',test_case:'MAILMOD-T-100',
 passed:null,requirement_passes:[],observation_completed:false,field_comparisons_passed:false,
 phase:null,mode:['saved','live'].includes(mode)?mode:'unknown',stage:'input',credential_values_or_hashes_emitted:false,
 draft_or_runtime_changed:false,new_IAM_login:false,
 boundary:'Independent read-only API to DOM observation. Existing T102 component evidence is reused, not rerun. No new fault, 429, poll trigger, source mutation or complete requirement pass.'};
const audit={preflight_GET_requests:0,browser_GET_requests:0,source_status_GET_requests:0,
 source_status_GET_responses:0,explicit_UI_refreshes:0,non_GET_attempts_blocked:0,
 external_attempts_blocked:0,poll_or_notification_attempts_blocked:0,
 cookie_in_URL_or_body:false,cookie_in_console:false};
let input,browser,page,cookie,privateDir,outputCreated=false;
const failureType=error=>['AssertionError','TimeoutError','SyntaxError','Error'].includes(error?.name)?error.name:'Error';
function budget(){const remaining=deadline-Date.now()-5000;assert.ok(remaining>0,'observation window elapsed');return Math.min(8000,remaining);}
async function privateJSON(file){
 assert.ok(path.isAbsolute(file));assert.equal(await fs.realpath(file),file);
 const info=await fs.lstat(file),parent=await fs.lstat(path.dirname(file));
 assert.ok(info.isFile()&&!info.isSymbolicLink()&&info.nlink===1&&info.size<=1024*1024);
 assert.equal(info.mode&0o777,0o600);assert.equal(parent.mode&0o777,0o700);
 return JSON.parse(await fs.readFile(file,'utf8'));
}
const save=(name,value)=>fs.writeFile(path.join(privateDir,name),JSON.stringify(value,null,2)+'\n',{mode:0o600,flag:'wx'});
function object(value){assert.ok(value&&typeof value==='object'&&!Array.isArray(value));}
function integer(value,min=0){assert.ok(Number.isSafeInteger(value)&&value>=min);return value;}
function timestamp(value,nullable=true){
 if(value===null){assert.ok(nullable);return null;}
 assert.ok(typeof value==='string'&&value.length<=40&&/^\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}(?:\.\d{1,9})?(?:Z|[+-]\d{2}:\d{2})$/.test(value)&&Number.isFinite(Date.parse(value)));
 return value;
}
function interval(value){assert.ok(value===null||typeof value==='number'&&Number.isFinite(value)&&value>=0&&value<=Number.MAX_SAFE_INTEGER);return value;}
function uuid(value){assert.ok(typeof value==='string'&&/^[a-f0-9]{8}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{12}$/.test(value));return value;}
function errorCode(value){assert.ok(typeof value==='string'&&Object.hasOwn(codes,value));return value;}
function validateInput(value){
 object(value);assert.equal(value.schema,'anas.mail-source-status-r061-observer-input/v1');
 assert.ok(['prepare','drain','restored-auth'].includes(value.phase));
 assert.ok(mode==='saved'?['prepare','drain'].includes(value.phase):value.phase==='restored-auth');
 object(value.source);const wanted=value.source;
 uuid(wanted.id);uuid(wanted.generation);assert.equal(wanted.provider,'cloud-relay');
 assert.equal(wanted.mode,value.phase==='prepare'?'active':'draining');
 assert.deepEqual(wanted.domains,['nan.hlong.wang']);
 integer(wanted.capacity_bytes,1);integer(wanted.delivered_days,1);
 object(value.expected);const floor=value.expected;
 uuid(floor.poll_generation);assert.equal(floor.poll_generation,wanted.generation);
 timestamp(floor.snapshot_time,false);timestamp(floor.last_success,false);
 timestamp(floor.last_attempt);integer(floor.failure_count);interval(floor.last_interval_seconds);
 if(value.phase==='restored-auth'){assert.ok(floor.failure_count>=1);timestamp(floor.last_attempt,false);}
}
function safeSource(body){
 object(body);assert.equal(body.public_ready,false);
 assert.ok(Array.isArray(body.sources)&&body.sources.length===1);
 const value=body.sources[0],wanted=input.source;object(value);
 assert.equal(value.id,wanted.id);assert.equal(value.provider,'cloud-relay');assert.equal(value.mode,wanted.mode);
 assert.deepEqual(value.domains,wanted.domains);assert.equal(value.local_check,'observed');
 assert.equal(value.cloud_check,input.phase==='restored-auth'?'authentication-failed':'observed');
 assert.equal(value.rule_read,'not-configured');
 const local=value.local;object(local);
 const safeLocal={};
 for(const key of ['last_poll','last_attempt','next_poll','retry_after','next_attempt','route_observed_at'])safeLocal[key]=timestamp(local[key]);
 for(const key of ['failure_count','backlog','complete','task_errors','pending_notices','expired_notices','route_revision'])safeLocal[key]=integer(local[key]);
 safeLocal.last_interval_seconds=interval(local.last_interval_seconds);
 safeLocal.poll_error=errorCode(local.poll_error);safeLocal.route_error=errorCode(local.route_error);
 object(local.error_counts);safeLocal.error_counts={};
 let total=0;
 for(const [key,count]of Object.entries(local.error_counts)){
  assert.ok(key!==''&&Object.hasOwn(codes,key));integer(count);total+=count;integer(total);
  safeLocal.error_counts[key]=count;
 }
 assert.equal(total,local.task_errors);assert.ok(local.task_errors<=local.backlog);
 assert.ok(local.backlog>=1&&local.task_errors>=1);
 const floor=input.expected;
 assert.ok(Date.parse(local.last_poll)>=Date.parse(floor.last_success));
 if(floor.last_attempt!==null)assert.ok(local.last_attempt!==null&&Date.parse(local.last_attempt)>=Date.parse(floor.last_attempt));
 if(input.phase==='restored-auth'){
  assert.equal(local.poll_error,'source-authentication');
  assert.ok(local.failure_count>=floor.failure_count&&local.failure_count>=1);
  assert.equal(Date.parse(local.last_poll),Date.parse(floor.last_success));
  assert.equal(local.retry_after,null);
  if(floor.last_interval_seconds!==null)assert.notEqual(local.last_interval_seconds,null);
  // A later normal polling attempt may change interval, deadlines and counts.
  // Only identical attempt/count observations can share the exact interval.
  if(Date.parse(local.last_attempt)===Date.parse(floor.last_attempt)&&local.failure_count===floor.failure_count)
   assert.equal(local.last_interval_seconds,floor.last_interval_seconds);
 }
 let cloud=null;
 if(value.cloud!==null){
 object(value.cloud);const original=value.cloud;
  assert.equal(original.schema,'anas.mail-source/v1');
  assert.equal(original.source_id,wanted.id);assert.equal(original.generation,wanted.generation);
  assert.equal(original.capacity_bytes,wanted.capacity_bytes);assert.equal(original.delivered_days,wanted.delivered_days);
  integer(original.used_bytes);assert.ok(original.used_bytes<=original.capacity_bytes);
  assert.equal(original.account_quota,'unknown');
  assert.ok(['configured','unconfigured','configuration-error'].includes(original.notifications));
  integer(original.pending_reservations);assert.ok(original.pending_reservations<=64);
  assert.equal(typeof original.pressure_scan,'boolean');timestamp(original.pressure_checked_at);
  assert.equal(original.forward_domain,undefined);
  let alert=null;
  if(original.alert!==null){object(original.alert);assert.equal(original.alert.code,'capacity-or-admission-limit');timestamp(original.alert.at,false);alert={code:'capacity-or-admission-limit',at:original.alert.at};}
  cloud={schema:'anas.mail-source/v1',source_id:original.source_id,generation:original.generation,capacity_bytes:original.capacity_bytes,
   used_bytes:original.used_bytes,delivered_days:original.delivered_days,
   pending_reservations:original.pending_reservations,pressure_scan:original.pressure_scan,pressure_checked_at:original.pressure_checked_at,
   notifications:original.notifications,account_quota:'unknown',alert};
 }
 if(input.phase==='restored-auth')assert.equal(cloud,null);else assert.ok(cloud);
 const checkedAt=timestamp(value.checked_at,false);
 assert.ok(Date.parse(checkedAt)>=Date.parse(floor.snapshot_time));
 return {id:value.id,provider:'cloud-relay',mode:value.mode,domains:[...value.domains],
  local_check:'observed',cloud_check:value.cloud_check,rule_read:value.rule_read,checked_at:checkedAt,
  local:safeLocal,cloud};
}
// Self-contained so live formatting uses the actual page's Intl environment.
// This function reads no application variable and changes no DOM or response.
function expectedRows({source,codes,timeZone}){
 const options=timeZone?{timeZone}:undefined;
 const time=value=>value===null?'Unknown':new Date(value).toLocaleString('en',options);
 const count=value=>value===null?'Unknown':value.toLocaleString('en');
 const local=source.local,cloud=source.cloud;
 const errors=Object.entries(local.error_counts).filter(([,count])=>count>0)
  .map(([code,count])=>codes[code]+': '+count.toLocaleString('en')).join(' · ')||'None observed';
 const cloudStates={observed:'Observed','authentication-failed':'Authentication failed'};
 const notifications={configured:'Configured; receipt checked separately',unconfigured:'Not configured','configuration-error':'Configuration error'};
 return {
  'Source ID':source.id,
  'Cloud source':cloudStates[source.cloud_check],
  'Last successful retrieval':time(local.last_poll),
  'Last polling attempt':time(local.last_attempt),
  'Observed polling interval (seconds)':local.last_interval_seconds===null?'Unknown':local.last_interval_seconds.toLocaleString('en',{maximumFractionDigits:3}),
  'Next polling attempt':time(local.next_poll),
  'Rate limit retry deadline':time(local.retry_after),
  'Consecutive polling failures':count(local.failure_count),
  'Polling error':codes[local.poll_error],
  'Local pending / errors':count(local.backlog)+' / '+count(local.task_errors),
  'Next mail task retry':time(local.next_attempt),
  'Unfinished mail tasks by error category':errors,
  'Cloud used / capacity (bytes)':cloud?count(cloud.used_bytes)+' / '+count(cloud.capacity_bytes)+(cloud.alert?' · Capacity or admission limit':''):'Unknown',
  'Delivered copy retention (days)':cloud?count(cloud.delivered_days):'Unknown',
  'Route revision / error':local.route_observed_at?count(local.route_revision)+(local.route_error?' · '+codes[local.route_error]:''):'Unknown',
  'Notifications':cloud?notifications[cloud.notifications]:'Unknown',
  'Expired notifications':count(local.expired_notices),
  'Provider account quota':'Unknown'
 };
}
function compareCard(card,source,expected){
 object(card);assert.equal(card.title,'VPS · '+(source.mode==='active'?'Active':'Draining'));
 assert.ok(Array.isArray(card.rows));assert.equal(card.rows.length,Object.keys(expected).length);
 const seen=new Set(),checks=[];
 for(const row of card.rows){
  object(row);assert.deepEqual(Object.keys(row).sort(),['label','value']);
  assert.ok(typeof row.label==='string'&&Object.hasOwn(expected,row.label)&&!seen.has(row.label));seen.add(row.label);
  const matches=typeof row.value==='string'&&row.value===expected[row.label];
  checks.push({label:row.label,matched:matches});
 }
 result.field_checks=checks;result.mismatch_fields=checks.filter(row=>!row.matched).map(row=>row.label);
 assert.ok(checks.every(row=>row.matched),'actual source card value differs');
 return card;
}
function recordObservation(source){
 result.observation_completed=true;result.field_comparisons_passed=true;
 result.fields_checked=result.field_checks.length;
 result.observed={local_information_retained:source.local_check==='observed',
  cloud_check:source.cloud_check,cloud_generation_observed:source.cloud!==null,
  actual_source_retention_observed:source.cloud!==null,
  last_poll_observed:source.local.last_poll!==null,last_attempt_observed:source.local.last_attempt!==null,
  polling_interval_observed:source.local.last_interval_seconds!==null,
  future_poll_backoff_observed:source.local.next_poll!==null&&Date.parse(source.local.next_poll)>Date.parse(source.checked_at),
  retry_after_observed:source.local.retry_after!==null,
  next_task_attempt_observed:source.local.next_attempt!==null,
  safe_error_counts_observed:true,source_authentication_failure_observed:source.local.poll_error==='source-authentication'};
 result.observation_gaps=[];
 if(!result.observed.future_poll_backoff_observed&&input.phase==='restored-auth')result.observation_gaps.push('future_poll_backoff_not_observed_in_this_response');
 if(source.local.last_interval_seconds===null)result.observation_gaps.push('two_polling_starts_interval_not_observed');
 if(source.local.next_attempt===null)result.observation_gaps.push('next_mail_task_attempt_not_observed');
 result.no_429_observation_claim=true;
 result.polling_interval_is_not_delivery_delay=true;
}
async function observeSaved(){
 object(input.saved);
 const api=input.saved.api_file,cardFile=input.saved.card_file;
 assert.equal(path.basename(api),'actual-source-render-response.json');assert.equal(path.basename(cardFile),'actual-source-card.json');
 assert.equal(path.dirname(api),path.dirname(cardFile));assert.equal(path.basename(path.dirname(api)),'private');
 const legacyResultFile=path.join(path.dirname(path.dirname(api)),'result.json');
 const legacy=await privateJSON(legacyResultFile);
 assert.equal(legacy.script_sha256,legacyObserverSHA);
 assert.equal(legacy.observation_completed,true);assert.equal(legacy.source_card_observed,true);
 assert.equal(legacy.passed,null);assert.deepEqual(legacy.requirement_passes,[]);assert.equal(legacy.draft_or_runtime_changed,false);
 assert.equal(legacy.audit.non_GET_attempts,0);assert.equal(legacy.audit.external_attempts_blocked,0);assert.equal(legacy.audit.cookie_in_console,false);
 result.stage='saved actual source response';
 const source=safeSource(await privateJSON(api)),card=await privateJSON(cardFile);
 assert.ok(typeof input.saved.time_zone==='string'&&input.saved.time_zone.length<=64);
 const environment={locale:'en',time_zone:new Intl.DateTimeFormat('en',{timeZone:input.saved.time_zone}).resolvedOptions().timeZone};
 const expected=expectedRows({source,codes,timeZone:environment.time_zone});
 result.stage='saved locale and time-zone agreement';
 assert.equal(card.rows.find(row=>row.label==='Last successful retrieval')?.value,expected['Last successful retrieval']);
 result.stage='saved exact source card comparison';
 compareCard(card,source,expected);
 await save('safe-source-response.json',{public_ready:false,sources:[source]});
 await save('actual-source-card.json',card);
 result.browser_environment=environment;
 result.saved_evidence={api_file:api,card_file:cardFile,legacy_result:legacyResultFile};
 result.original_observer_unchanged_and_not_reexecuted=true;result.original_draft_unchanged=true;
 recordObservation(source);
}
function actualAdminGET(){
 audit.preflight_GET_requests++;
 const a=input.browser,host=new URL(a.origins.mail),leaf=new crypto.X509Certificate(a.leaf_pem),limit=budget();
 return new Promise((resolve,reject)=>{
  const chunks=[];let bytes=0,timer;
  const request=https.get({hostname:'127.0.0.1',port:10000,path:'/api/mailboxes',servername:host.hostname,
   ca:a.ca_pem,rejectUnauthorized:true,headers:{Host:host.host,Cookie:cookie.name+'='+cookie.value,Accept:'application/json'},
   checkServerIdentity:(_name,certificate)=>tls.checkServerIdentity(host.hostname,certificate)||
    (new crypto.X509Certificate(certificate.raw).fingerprint256===leaf.fingerprint256?undefined:new Error('TLS identity differs'))},
   response=>{
    response.on('data',chunk=>{bytes+=chunk.length;if(bytes>1024*1024)request.destroy(new Error('bounded response exceeded'));else chunks.push(chunk);});
    response.on('error',error=>{clearTimeout(timer);reject(error);});
    response.on('end',()=>{clearTimeout(timer);try{const raw=Buffer.concat(chunks).toString('utf8');assert.ok(!raw.includes(cookie.value));resolve({status:response.statusCode,body:JSON.parse(raw)});}catch(error){reject(error);}});
   });
  timer=setTimeout(()=>request.destroy(new Error('verified request elapsed')),limit);
  request.on('error',error=>{clearTimeout(timer);reject(error);});
 });
}
async function readDraft(){
 return page.evaluate(async timeout=>{
  const response=await fetch('/api/setup',{credentials:'same-origin',cache:'no-store',redirect:'error',signal:AbortSignal.timeout(timeout)});
  return {status:response.status,body:await response.json()};
 },budget());
}
function unavailableSession(){
 result.requires_fresh_admin_session=true;result.not_observed=true;
 result.reason='actual_administrator_session_unavailable';
}
async function observeLive(){
 object(input.browser);const a=input.browser;
 assert.ok(['anas.mail-restore-private/v1','anas.mail-source-status-admin-private/v1'].includes(a.schema));
 assert.equal(a.provider,'llng');assert.equal(a.origins.mail,'https://mail.nan.hlong.wang:10000');
 const candidates=a.cookies.filter(value=>value.name==='__Host-anas-mail-session'&&value.domain==='mail.nan.hlong.wang');
 assert.equal(candidates.length,1);cookie=candidates[0];
 assert.ok(cookie.secure&&cookie.httpOnly&&cookie.path==='/'&&cookie.value&&!/[\r\n;]/.test(cookie.value));
 result.stage='actual administrator preflight';
 const admin=await actualAdminGET();result.administrator_HTTP_status=admin.status;
 if(admin.status===401){unavailableSession();return;}
 assert.equal(admin.status,200);assert.equal(admin.body.can_configure,true);
 const leaf=new crypto.X509Certificate(a.leaf_pem),pin=crypto.createHash('sha256').update(leaf.publicKey.export({type:'spki',format:'der'})).digest('base64');
 browser=await chromium.launch({headless:true,timeout:budget(),
  ...(process.env.MAIL_FORMAL_CHROME_EXECUTABLE?{executablePath:process.env.MAIL_FORMAL_CHROME_EXECUTABLE}:{}),
  args:['--no-proxy-server','--host-resolver-rules=MAP mail.nan.hlong.wang 127.0.0.1','--ignore-certificate-errors-spki-list='+pin]});
 const context=await browser.newContext({serviceWorkers:'block'});await context.addCookies([cookie]);
 await context.route('**/*',route=>{
  const request=route.request(),url=new URL(request.url());
  if(url.origin!==a.origins.mail||url.username||url.password){audit.external_attempts_blocked++;return route.abort();}
  if(request.url().includes(cookie.value)||(request.postData()||'').includes(cookie.value)){audit.cookie_in_URL_or_body=true;return route.abort();}
  if(request.method()!=='GET'){audit.non_GET_attempts_blocked++;return route.abort();}
  if(/\/(?:poll|claim|notifications?)(?:\/|$)/i.test(url.pathname)){audit.poll_or_notification_attempts_blocked++;return route.abort();}
  audit.browser_GET_requests++;if(url.pathname==='/api/ingress')audit.source_status_GET_requests++;
  return route.continue();
 });
 context.on('response',response=>{if(response.request().method()==='GET'&&response.url()===a.origins.mail+'/api/ingress')audit.source_status_GET_responses++;});
 context.on('console',message=>{if(message.text().includes(cookie.value))audit.cookie_in_console=true;});
 page=await context.newPage();page.setDefaultTimeout(budget());
 result.stage='actual setup page';
 await page.goto(a.origins.mail+'/setup?lang=en',{waitUntil:'domcontentloaded',timeout:budget()});
 await page.locator('#setup-form').waitFor({state:'visible',timeout:budget()});
 const before=await readDraft();assert.equal(before.status,200);assert.equal(before.body.enabled,false);
 await page.locator('#steps button').nth(5).click({timeout:budget()});
 await page.locator('.wizard-step[data-step="verify"]').waitFor({state:'visible',timeout:budget()});
 await page.locator('#runtime-refresh').waitFor({state:'visible',timeout:budget()});
 await page.waitForFunction(()=>!document.getElementById('runtime-refresh').disabled,null,{timeout:budget()});
 result.stage='actual UI render response';
 const waiting=page.waitForResponse(response=>response.request().method()==='GET'&&response.url()===a.origins.mail+'/api/ingress',{timeout:budget()});
 audit.explicit_UI_refreshes++;await page.locator('#runtime-refresh').click({timeout:budget()});
 const response=await waiting;result.source_HTTP_status=response.status();
 if(response.status()===401){unavailableSession();return;}
 assert.equal(response.status(),200);const raw=await response.text();assert.ok(raw.length<=1024*1024&&!raw.includes(cookie.value));
 const source=safeSource(JSON.parse(raw));
 const expected=await page.evaluate(expectedRows,{source,codes});
 result.browser_environment=await page.evaluate(()=>({locale:'en',time_zone:Intl.DateTimeFormat('en').resolvedOptions().timeZone}));
 await save('safe-source-response.json',{public_ready:false,sources:[source]});
 result.stage='actual same-response card comparison';
 await page.waitForFunction(({id,expected})=>{
  const cards=[...document.querySelectorAll('#runtime-sources article')].filter(card=>[...card.querySelectorAll('dt')].some(item=>item.textContent==='Source ID'&&item.nextElementSibling?.textContent===id));
  if(cards.length!==1)return false;
  const rows=Object.fromEntries([...cards[0].querySelectorAll('dt')].map(item=>[item.textContent,item.nextElementSibling?.textContent]));
  return Object.entries(expected).every(([key,value])=>rows[key]===value);
 },{id:source.id,expected},{timeout:budget()});
 const card=await page.locator('#runtime-sources article').filter({hasText:source.id}).evaluate(element=>({
  title:element.querySelector('h3')?.textContent,
  rows:[...element.querySelectorAll('dt')].map(item=>({label:item.textContent,value:item.nextElementSibling?.textContent}))
 }));
 compareCard(card,source,expected);
 await save('actual-source-card.json',card);
 result.stage='unchanged draft and read-only audit';
 const after=await readDraft();assert.equal(after.status,200);assert.deepEqual(after.body.state,before.body.state);
 assert.equal(after.body.enabled,false);assert.equal(await page.locator('#enable').count(),0);
 assert.equal(audit.non_GET_attempts_blocked,0);assert.equal(audit.external_attempts_blocked,0);
 assert.equal(audit.poll_or_notification_attempts_blocked,0);assert.equal(audit.cookie_in_URL_or_body,false);assert.equal(audit.cookie_in_console,false);
 assert.equal(audit.explicit_UI_refreshes,1);
 result.original_draft_unchanged=true;result.same_render_response_used_for_all_fields=true;
 recordObservation(source);
}
try{
 assert.ok(['saved','live'].includes(mode)&&inputFile&&output&&process.argv.length===5);
 assert.ok(path.isAbsolute(output));assert.equal(await fs.realpath(path.dirname(output)),path.dirname(output));
 await fs.mkdir(output,{mode:0o700});outputCreated=true;privateDir=path.join(output,'private');await fs.mkdir(privateDir,{mode:0o700});
 result.script_sha256=crypto.createHash('sha256').update(await fs.readFile(new URL(import.meta.url))).digest('hex');
 input=await privateJSON(inputFile);validateInput(input);result.phase=input.phase;
 if(mode==='saved')await observeSaved();else await observeLive();
 if(result.observation_completed)result.stage='complete';
}catch(error){result.failure={stage:result.stage,type:failureType(error)};result.observation_completed=false;result.field_comparisons_passed=false;}
finally{
 if(browser){
  let timer;
  try{await Promise.race([browser.close(),new Promise((_,reject)=>{timer=setTimeout(()=>reject(new Error('browser close elapsed')),5000);})]);}
  catch{result.observation_completed=false;result.field_comparisons_passed=false;result.browser_cleanup_failed=true;}
  finally{clearTimeout(timer);}
 }
 if(audit.non_GET_attempts_blocked||audit.external_attempts_blocked||audit.poll_or_notification_attempts_blocked||audit.cookie_in_URL_or_body||audit.cookie_in_console){result.observation_completed=false;result.field_comparisons_passed=false;}
 result.audit=audit;result.elapsed_seconds=(Date.now()-started)/1000;
 if(outputCreated)try{await fs.writeFile(path.join(output,'result.json'),JSON.stringify(result,null,2)+'\n',{mode:0o600,flag:'wx'});}
 catch{result.observation_completed=false;result.result_write_failed=true;}
 console.log(JSON.stringify(result));
}
if(!result.observation_completed)process.exitCode=result.requires_fresh_admin_session?2:1;

