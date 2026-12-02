// TEST_CASES: MAILMOD-T-108
// Isolated actual API/DOM observer. No API fulfillment, source writes, extra polling,
// fake status, credentials or grant restoration. Final input freeze is still pending.
import assert from 'node:assert/strict';
import crypto from 'node:crypto';
import fs from 'node:fs/promises';
import https from 'node:https';
import path from 'node:path';
import tls from 'node:tls';
import {chromium} from '@playwright/test';

const [inputFile,output]=process.argv.slice(2),began=Date.now(),deadline=began+30000;
const result={schema:'anas.mail-source-history-actual-observe/v1',test_case:'MAILMOD-T-108',
 passed:false,stage:'input',same_response_DOM_equal:false,only_expected_read_requests:false,
 credential_values_or_hashes_emitted:false,source_configuration_changed:false,
 original_T100_scenario_executed:false,public_delivery_verified:false};
const audit={external_attempts_blocked:0,non_GET_attempts_blocked:0,unexpected_API_blocked:0,
 cookie_in_URL_or_body:false,cookie_in_console:false,source_status_GETs:0,history_GETs:0,
 preflight_GETs:0,explicit_history_button_clicks:0,source_poll_or_notification_requests:0};
const categories={"source-authentication":"Source authentication failed","source-rate-limited":"Rate limited","source-missing":"Source item not found","source-copy-expired":"Source copy expired","source-content-changed":"Source content changed","source-identity-changed":"Source identity changed","source-binding-unconfirmed":"Source binding unconfirmed","source-generation-changed":"Source generation changed","source-unavailable":"Source unavailable","local-staging-unavailable":"Local staging unavailable","local-cleanup-unconfirmed":"Local cleanup unconfirmed","ledger-unavailable":"Local task ledger unavailable","native-unconfirmed":"DMS result unconfirmed","native-prepared":"DMS task prepared","native-submitting":"DMS submission in progress","native-queued":"Queued in DMS","native-unknown":"DMS outcome unknown","native-retryable":"DMS temporary refusal","native-rejected":"DMS permanent refusal","native-cleanup-unconfirmed":"DMS staging cleanup unconfirmed","source-read-failed":"Source route read failed","source-state-unrecognized":"Source route state unrecognized","source-write-unconfirmed":"Source route write unconfirmed","source-readback-failed":"Source route readback failed","source-readback-unconfirmed":"Source route readback unconfirmed","unknown-error":"Unknown error category"};
const labels=['Source ID','Source generation','Operation','Verified source removal reason','Source decision time',
 'First observed','Last observed','Last operation started','Largest observed retry deadline','Recorded observations','Recovery observed at'];
const stages={status:'Source status check',list:'Source polling'};
const units={checks:'checks',attempts:'attempts'};
const apiKeys='id source_id generation subject_kind stage category reason source_reason_at first_observed_at last_observed_at last_started_at retry_until observations count_unit recovered_at recovery_stage'.split(' ').sort();
const uuid=value=>typeof value==='string'&&/^[a-f0-9]{8}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{12}$/.test(value);
const decimal=value=>typeof value==='string'&&/^[1-9][0-9]{0,18}$/.test(value)&&BigInt(value)<=9223372036854775807n;
const knownTime=value=>typeof value==='string'&&Number.isFinite(Date.parse(value));
let input,browser,context,page,cookie,privateDir,outputCreated=false;
const budget=()=>{assert.ok(Date.now()<deadline,'bounded observation elapsed');return deadline-Date.now();};
const failType=error=>['AssertionError','TimeoutError','SyntaxError','Error'].includes(error?.name)?error.name:'Error';
async function privateJSON(file){
 assert.ok(path.isAbsolute(file));assert.equal(await fs.realpath(file),file);
 const st=await fs.lstat(file),parent=await fs.lstat(path.dirname(file));
 assert.ok(st.isFile()&&!st.isSymbolicLink()&&st.nlink===1&&st.size<=1024*1024);
 assert.equal(st.mode&0o777,0o600);assert.equal(parent.mode&0o777,0o700);
 return JSON.parse(await fs.readFile(file,'utf8'));
}
async function save(name,value){
 assert.match(name,/^[a-z0-9-]+$/);
 await fs.writeFile(path.join(privateDir,name+'.json'),JSON.stringify(value,null,2)+'\n',{mode:0o600,flag:'wx'});
}
function validateHistory(value){
 assert.deepEqual(Object.keys(value).sort(),['entries','next_before','pre_migration_history_unknown']);
 assert.equal(value.pre_migration_history_unknown,true);assert.ok(Array.isArray(value.entries)&&value.entries.length>0&&value.entries.length<=25);
 assert.equal(value.next_before,'');let previous=9223372036854775808n;
 for(const item of value.entries){
  assert.deepEqual(Object.keys(item).sort(),apiKeys);assert.ok(decimal(item.id));assert.ok(BigInt(item.id)<previous);previous=BigInt(item.id);
  assert.equal(item.source_id,input.source_id);assert.equal(item.generation,input.generation);
  assert.ok(['status','poll'].includes(item.subject_kind));assert.ok(Object.hasOwn(stages,item.stage));
  assert.equal(item.stage,item.subject_kind==='status'?'status':'list');
  assert.ok(Object.hasOwn(categories,item.category));assert.equal(item.reason,'unknown');assert.equal(item.source_reason_at,null);
  assert.equal(item.retry_until,null);assert.ok(knownTime(item.first_observed_at)&&knownTime(item.last_observed_at));
  assert.ok(Date.parse(item.last_observed_at)>=Date.parse(item.first_observed_at));
  assert.ok(item.last_started_at===null||knownTime(item.last_started_at));
  assert.ok(Number.isSafeInteger(item.observations)&&item.observations>0);
  assert.equal(item.count_unit,item.subject_kind==='status'?'checks':'attempts');
  if(item.recovered_at===null)assert.equal(item.recovery_stage,'');
  else{assert.ok(knownTime(item.recovered_at));assert.equal(item.recovery_stage,item.stage);assert.ok(Date.parse(item.recovered_at)>=Date.parse(item.last_observed_at));}
 }
 const wanted=value.entries.find(row=>row.id===input.unresolved_history_id);assert.ok(wanted);assert.equal(wanted.subject_kind,'status');assert.equal(wanted.category,'source-authentication');
 assert.ok(value.entries.some(row=>row.id!==wanted.id&&row.recovered_at!==null&&row.category==='source-authentication'));
 assert.equal(wanted.recovered_at===null,input.phase==='fault');
 if(input.phase==='recovered')assert.ok(value.entries.every(row=>row.recovered_at!==null));
 return value;
}
function expectedCards(data,timeZone){
 const display=value=>value===null?'Unknown':new Date(value).toLocaleString('en',{timeZone});
 return data.entries.map(item=>({id:item.id,title:categories[item.category]+' · '+(item.recovered_at===null?'Later recovery not observed':'Recovery observed for this operation'),
  rows:labels.map((label,i)=>({label,value:[item.source_id,item.generation,stages[item.stage],'Unknown','Unknown',display(item.first_observed_at),display(item.last_observed_at),display(item.last_started_at),'Unknown',item.observations.toLocaleString('en')+' · '+units[item.count_unit],display(item.recovered_at)][i]}))}));
}
async function actualAdminGET(){
 audit.preflight_GETs++;
 const a=input.browser,host=new URL(a.origins.mail),leaf=new crypto.X509Certificate(a.leaf_pem);
 return new Promise((resolve,reject)=>{
  const chunks=[];let bytes=0,timer;
  const req=https.get({hostname:'127.0.0.1',port:10000,path:'/api/mailboxes',servername:host.hostname,
   ca:a.ca_pem,rejectUnauthorized:true,headers:{Host:host.host,Cookie:cookie.name+'='+cookie.value,Accept:'application/json'},
   checkServerIdentity:(_name,cert)=>tls.checkServerIdentity(host.hostname,cert)||
    (new crypto.X509Certificate(cert.raw).fingerprint256===leaf.fingerprint256?undefined:new Error('TLS identity differs'))},res=>{
     res.on('data',chunk=>{bytes+=chunk.length;if(bytes>1024*1024)req.destroy(new Error('response bound'));else chunks.push(chunk);});
     res.on('error',error=>{clearTimeout(timer);reject(error);});
     res.on('end',()=>{clearTimeout(timer);resolve({status:res.statusCode,raw:Buffer.concat(chunks).toString('utf8')});});
   });
  timer=setTimeout(()=>req.destroy(new Error('verified request elapsed')),budget());
  req.on('error',error=>{clearTimeout(timer);reject(error);});
 });
}
async function capturedResponse(response,label){
 const raw=await response.text();
 await save(label,{status:response.status(),url:response.url(),raw});
 assert.ok(Buffer.byteLength(raw)<=1024*1024);assert.ok(!raw.includes(cookie.value));
 assert.equal(response.status(),200);return JSON.parse(raw);
}
try{
 assert.ok(inputFile&&output&&process.argv.length===4);
 assert.ok(path.isAbsolute(output));assert.equal(await fs.realpath(path.dirname(output)),path.dirname(output));
 await fs.mkdir(output,{mode:0o700});outputCreated=true;privateDir=path.join(output,'private');await fs.mkdir(privateDir,{mode:0o700});
 result.script_sha256=crypto.createHash('sha256').update(await fs.readFile(new URL(import.meta.url))).digest('hex');
 input=await privateJSON(inputFile);
 assert.equal(input.schema,'anas.mail-source-history-observer-input/v1');assert.ok(['fault','recovered'].includes(input.phase));
 assert.ok(uuid(input.source_id)&&uuid(input.generation)&&decimal(input.unresolved_history_id));
 result.phase=input.phase;result.source_id=input.source_id;result.generation=input.generation;
 const a=input.browser;assert.equal(a.schema,'anas.mail-source-history-admin-private/v1');assert.equal(a.provider,'llng');
 assert.equal(a.origins.mail,'https://mail.nan.hlong.wang:10000');assert.ok(Array.isArray(a.cookies)&&a.cookies.length===1);
 cookie=a.cookies[0];assert.equal(cookie.name,'__Host-anas-mail-session');assert.equal(cookie.domain,'mail.nan.hlong.wang');
 assert.ok(cookie.secure&&cookie.httpOnly&&cookie.path==='/'&&typeof cookie.value==='string'&&cookie.value.length>0&&cookie.value.length<512&&!/[\r\n;]/.test(cookie.value));
 result.stage='normal administrator TLS preflight';
 const admin=await actualAdminGET();await save('actual-admin-preflight',admin);
 assert.equal(admin.status,200);assert.ok(!admin.raw.includes(cookie.value));assert.equal(JSON.parse(admin.raw).can_configure,true);
 const leaf=new crypto.X509Certificate(a.leaf_pem);assert.ok(leaf.checkHost('mail.nan.hlong.wang'));
 const pin=crypto.createHash('sha256').update(leaf.publicKey.export({type:'spki',format:'der'})).digest('base64');
 browser=await chromium.launch({headless:true,timeout:budget(),...(process.env.MAIL_FORMAL_CHROME_EXECUTABLE?{executablePath:process.env.MAIL_FORMAL_CHROME_EXECUTABLE}:{}),
  args:['--no-proxy-server','--host-resolver-rules=MAP mail.nan.hlong.wang 127.0.0.1','--ignore-certificate-errors-spki-list='+pin]});
 context=await browser.newContext({serviceWorkers:'block'});await context.addCookies([cookie]);
 await context.route('**/*',route=>{
  const request=route.request(),url=new URL(request.url());
  if(url.origin!==a.origins.mail||url.username||url.password){audit.external_attempts_blocked++;return route.abort();}
  if(request.url().includes(cookie.value)||(request.postData()||'').includes(cookie.value)){audit.cookie_in_URL_or_body=true;return route.abort();}
  if(request.method()!=='GET'){audit.non_GET_attempts_blocked++;return route.abort();}
  if(/\/(?:poll|claim|notifications?)(?:\/|$)/i.test(url.pathname)){audit.source_poll_or_notification_requests++;return route.abort();}
  if(url.pathname.startsWith('/api/')&&!['/api/setup','/api/ingress','/api/ingress/history'].includes(url.pathname)){audit.unexpected_API_blocked++;return route.abort();}
  if(url.pathname==='/api/ingress'){audit.source_status_GETs++;if(url.search){audit.unexpected_API_blocked++;return route.abort();}}
  if(url.pathname==='/api/ingress/history'){audit.history_GETs++;if(url.search!=='?limit=25'){audit.unexpected_API_blocked++;return route.abort();}}
  return route.continue();
 });
 context.on('console',message=>{if(message.text().includes(cookie.value))audit.cookie_in_console=true;});
 const runtimeResponses=[];
 context.on('response',response=>{if(response.request().method()==='GET'&&response.url()===a.origins.mail+'/api/ingress')runtimeResponses.push(response);});
 page=await context.newPage();page.setDefaultTimeout(budget());
 result.stage='intentional normal setup status observation';
 await page.goto(a.origins.mail+'/setup?lang=en',{waitUntil:'domcontentloaded',timeout:budget()});
 await page.locator('#setup-form').waitFor({state:'visible',timeout:budget()});
 await page.locator('#steps button').nth(5).click({timeout:budget()});
 await page.locator('.wizard-step[data-step="verify"]').waitFor({state:'visible',timeout:budget()});
 await page.waitForFunction(()=>!document.getElementById('runtime-refresh').disabled,null,{timeout:budget()});
 assert.equal(runtimeResponses.length,1);
 const runtime=await capturedResponse(runtimeResponses[0],'actual-render-source-response');
 assert.equal(runtime.public_ready,false);assert.ok(Array.isArray(runtime.sources)&&runtime.sources.length===1);
 const source=runtime.sources[0];assert.equal(source.id,input.source_id);assert.equal(source.generation,input.generation);
 assert.equal(source.cloud_check,input.phase==='fault'?'authentication-failed':'observed');
 assert.equal(source.local_check,'observed');assert.equal(source.history_check,'observed');assert.equal(source.history_recording_check,'recorded');
 assert.deepEqual(source.local.notice_error_counts,{});assert.equal(source.history.pre_migration_history_unknown,true);
 for(const key of ['episodes','recovery_observed','recovery_unobserved'])assert.ok(Number.isSafeInteger(source.history[key])&&source.history[key]>=0);
 assert.ok(source.history.episodes>0&&source.history.recovery_observed>0);
 assert.equal(source.history.recovery_observed+source.history.recovery_unobserved,source.history.episodes);
 if(input.phase==='fault')assert.ok(source.history.recovery_unobserved>0);else assert.equal(source.history.recovery_unobserved,0);
 const current=await page.locator('#source-history-current article').evaluateAll(nodes=>nodes.map(node=>({title:node.querySelector('h4')?.textContent,paragraphs:[...node.querySelectorAll('p')].map(x=>x.textContent)})));
 await save('actual-current-history-dom',current);
 const h=source.history,n=value=>value.toLocaleString('en');
 assert.deepEqual(current,[{title:'Source ID: '+input.source_id,paragraphs:['Source generation: '+input.generation,
  'Notification metadata errors: None observed',
  'Saved fault episodes: '+n(h.episodes)+' · Recovery observed for this operation: '+n(h.recovery_observed)+' · Later recovery not observed: '+n(h.recovery_unobserved),
  'This source check was recorded.']}]);
 result.stage='explicit DB-only history read';
 const waiting=page.waitForResponse(response=>response.request().method()==='GET'&&response.url()===a.origins.mail+'/api/ingress/history?limit=25',{timeout:budget()});
 audit.explicit_history_button_clicks++;await page.locator('#source-history-read').click({timeout:budget()});
 const response=await waiting;const history=validateHistory(await capturedResponse(response,'actual-render-history-response'));
 const environment=await page.evaluate(()=>({locale:'en',time_zone:Intl.DateTimeFormat('en').resolvedOptions().timeZone}));
 const expected=expectedCards(history,environment.time_zone);
 await page.waitForFunction(({ids})=>!document.getElementById('source-history-read').disabled&&
  JSON.stringify([...document.querySelectorAll('#source-history-entries article')].map(x=>x.dataset.historyId))===JSON.stringify(ids),
  {ids:expected.map(x=>x.id)},{timeout:budget()});
 const actual=await page.locator('#source-history-entries article').evaluateAll(nodes=>nodes.map(node=>({id:node.dataset.historyId,title:node.querySelector('h4')?.textContent,
  rows:[...node.querySelectorAll('dt')].map(item=>({label:item.textContent,value:item.nextElementSibling?.textContent}))})));
 await save('actual-history-dom',actual);await save('expected-history-fields',expected);
 assert.deepEqual(actual,expected);assert.equal(await page.locator('#source-history-more').isDisabled(),true);
 assert.equal(await page.locator('#source-history-status').textContent(),'');
 assert.equal(audit.source_status_GETs,1);assert.equal(audit.history_GETs,1);assert.equal(audit.explicit_history_button_clicks,1);
 assert.equal(audit.external_attempts_blocked,0);assert.equal(audit.non_GET_attempts_blocked,0);assert.equal(audit.unexpected_API_blocked,0);
 assert.equal(audit.source_poll_or_notification_requests,0);assert.equal(audit.cookie_in_URL_or_body,false);assert.equal(audit.cookie_in_console,false);
 result.history_ids=history.entries.map(item=>item.id);result.browser_environment=environment;
 result.actual_history_entries=history.entries.length;result.same_response_DOM_equal=true;result.only_expected_read_requests=true;
 result.actual_status_was_intentional=true;result.history_read_was_DB_only=true;result.passed=true;result.stage='complete';
}catch(error){result.failure={stage:result.stage,type:failType(error)};}
finally{
 if(browser){let timer;try{await Promise.race([browser.close(),new Promise((_,reject)=>{timer=setTimeout(()=>reject(new Error('browser close elapsed')),5000);})]);}
  catch{result.passed=false;result.browser_cleanup_failed=true;}finally{clearTimeout(timer);}}
 result.audit=audit;result.elapsed_seconds=(Date.now()-began)/1000;
 if(outputCreated)try{await fs.writeFile(path.join(output,'result.json'),JSON.stringify(result,null,2)+'\n',{mode:0o600,flag:'wx'});}catch{result.passed=false;result.result_write_failed=true;}
 console.log(JSON.stringify(result));
}
if(!result.passed)process.exitCode=1;
