// TEST_CASES: MAILMOD-T-110
// Actual same-origin DB-only result POST and20 exact DOM rows. No mock responses.
import assert from 'node:assert/strict';
import fs from 'node:fs/promises';
import path from 'node:path';
import crypto from 'node:crypto';
import https from 'node:https';
import tls from 'node:tls';
import {chromium} from 'playwright';

const FINAL_SETUP_JS_SHA256='3682b7220b6e2a9a10788dadf50ee22c18168dc4ba8554527c21aa0025bfa4b6';
const started=Date.now(),deadline=started+30000;
const [inputFile,output]=process.argv.slice(2);
const result={schema:'anas.mail-outbound-results-actual-observer/v1',test_case:'MAILMOD-T-110',passed:false,stage:'input'};
const audit={preflight_GETs:0,actual_result_POSTs:0,explicit_button_clicks:0,source_status_GETs:0,external_attempts_blocked:0,unexpected_API_blocked:0,other_writes_blocked:0,source_poll_or_notification_requests:0,cookie_in_URL_or_body:false,cookie_in_console:false};
const words={fresh:'Fresh',stale:'Stale or incomplete',unknown:'Unknown',continuous:'Continuous in this window',partial:'Partial',none:'None recorded',yes:'Yes',no:'No',temporary:'Native temporary-failure records',permanent:'Native permanent-failure records',connection:'Native connection failure',rate:'Rate limit reported by upstream',quota:'Account quota exhaustion reported by upstream',inconsistent:'Inconsistent native result',observerStarted:'Observation began here',observerRestarted:'Observation restarted',sourceChanged:'Observation source changed',logReplaced:'Native log replaced',logTruncated:'Native log truncated',logRewritten:'Native log rewritten',segmentUnavailable:'Previous log segment unavailable',layoutUnsupported:'Native log layout unsupported',multipleGaps:'Multiple coverage gaps',retentionLimited:'Retained history limit reached',readUnavailable:'Native observation read unavailable',responseInvalid:'Native observation response invalid',conflict:'Saved observation conflicts',storeUnavailable:'Observation storage unavailable'};
const categories={'temporary-rejection':'temporary','permanent-rejection':'permanent','connection-failed':'connection','rate-limit-reported':'rate','account-quota-exhausted-reported':'quota','native-result-inconsistent':'inconsistent'};
const gaps={'observer-started':'observerStarted','observer-restarted':'observerRestarted','observer-source-changed':'sourceChanged','native-log-replaced':'logReplaced','native-log-truncated':'logTruncated','native-log-rewritten':'logRewritten','cursor-segment-unavailable':'segmentUnavailable','native-layout-unsupported':'layoutUnsupported','multiple-gaps':'multipleGaps','retained-history-limit':'retentionLimited'};
const errors={'native-read-unavailable':'readUnavailable','native-response-invalid':'responseInvalid','observation-conflict':'conflict','observation-store-unavailable':'storeUnavailable','unknown-error':'unknown'};
const labels={freshness:'Observation freshness',checked_at:'Results read at',last_attempt:'Last observation attempt',last_success:'Last successful observation',source_started_at:'Current observation source started',coverage:'History coverage',from:'Window starts',through:'Observed through',gap:'Coverage gap',retention_limited:'Retained history limit reached',has_more:'More observations pending',native_result_records:'Native SMTP result records',upstream_accepted:'Upstream acceptance records',temporary_failure:'Native temporary-failure records',permanent_failure:'Native permanent-failure records',unknown_outcome:'Records with unknown outcome',error_counts:'Observed failure categories',last_error:'Last observation error',quota_remaining:'Account quota remaining',quota_reset_at:'Account quota reset time'};
const countKeys=['native_result_records','upstream_accepted','temporary_failure','permanent_failure','unknown_outcome'];
const observationKeys=['checked_at','last_attempt','last_success','source_started_at','last_error','freshness','coverage','has_more','counts','error_counts','scope','retry_owner','recipient_inbox_arrival'].sort();
const timeValue=x=>typeof x==='string'&&/^\d{4}-\d\d-\d\dT\d\d:\d\d:\d\d(?:\.\d{1,9})?(?:Z|[+-]\d\d:\d\d)$/.test(x)&&Number.isFinite(Date.parse(x));
let input,cookie,browser,context,page,privateDir,outputCreated=false;
const budget=()=>{assert.ok(Date.now()<deadline,'observation elapsed');return deadline-Date.now();};
async function readPrivate(file){assert.ok(path.isAbsolute(file));assert.equal(await fs.realpath(file),file);const s=await fs.lstat(file),parent=await fs.lstat(path.dirname(file));assert.ok(s.isFile()&&!s.isSymbolicLink()&&s.nlink===1&&s.size<1024*1024);assert.equal(s.mode&0o777,0o600);assert.equal(parent.mode&0o777,0o700);return JSON.parse(await fs.readFile(file,'utf8'));}
async function save(name,value){assert.match(name,/^[a-z0-9-]+$/);await fs.writeFile(path.join(privateDir,name+'.json'),JSON.stringify(value,null,2)+'\n',{mode:0o600,flag:'wx'});}
function validateAPI(data){
 assert.deepEqual(Object.keys(data).sort(),['account_quota','observation','schema']);assert.equal(data.schema,'anas.mail-outbound-results/v1');
 const o=data.observation;assert.deepEqual(Object.keys(o).sort(),observationKeys);
 assert.deepEqual(data.account_quota,{state:'unknown',remaining:null,reset_at:null});
 assert.equal(o.scope,'native-smtp-egress-attempt-events');assert.equal(o.retry_owner,'postfix');assert.equal(o.recipient_inbox_arrival,'unverified');
 assert.equal(o.freshness,'fresh');assert.equal(o.has_more,false);assert.equal(o.last_error,'');
 for(const k of ['checked_at','last_attempt','last_success','source_started_at'])assert.ok(timeValue(o[k]));
 assert.deepEqual(Object.keys(o.coverage).sort(),['from','gap_reason','retention_limited','state','through']);
 assert.ok(['continuous','partial'].includes(o.coverage.state));assert.ok(timeValue(o.coverage.from)&&timeValue(o.coverage.through));
 assert.ok(Date.parse(o.coverage.from)<=Date.parse(o.coverage.through)&&Date.parse(o.coverage.through)<=Date.parse(o.checked_at));
 assert.equal(o.coverage.retention_limited,false);assert.ok(o.coverage.gap_reason===''||Object.hasOwn(gaps,o.coverage.gap_reason));
 if(input.phase==='after-original-restore')assert.ok(['observer-restarted','multiple-gaps'].includes(o.coverage.gap_reason));
 assert.deepEqual(Object.keys(o.counts).sort(),[...countKeys].sort());
 for(const k of countKeys)assert.ok(Number.isSafeInteger(o.counts[k])&&o.counts[k]>=0&&o.counts[k]<=100000);
 assert.equal(o.counts.native_result_records,countKeys.slice(1).reduce((n,k)=>n+o.counts[k],0));
 assert.ok(o.counts.upstream_accepted>=3&&o.counts.temporary_failure>=3&&o.counts.permanent_failure>=1);assert.equal(o.counts.unknown_outcome,0);
 assert.ok(o.error_counts&&typeof o.error_counts==='object'&&!Array.isArray(o.error_counts));let total=0;
 for(const [k,n]of Object.entries(o.error_counts)){assert.ok(Object.hasOwn(categories,k));assert.ok(Number.isSafeInteger(n)&&n>=0&&n<=100000);total+=n;}
 assert.equal(total,o.counts.temporary_failure+o.counts.permanent_failure+o.counts.unknown_outcome);
 for(const k of ['connection-failed','rate-limit-reported','account-quota-exhausted-reported','permanent-rejection'])assert.ok(o.error_counts[k]>=1);
 return data;
}
function expectedRows(data,timeZone){
 const o=data.observation,tm=x=>x===null?'Unknown':new Date(x).toLocaleString('en',{timeZone});
 const v={freshness:words[o.freshness],checked_at:tm(o.checked_at),last_attempt:tm(o.last_attempt),last_success:tm(o.last_success),source_started_at:tm(o.source_started_at),coverage:words[o.coverage.state],from:tm(o.coverage.from),through:tm(o.coverage.through),gap:o.coverage.gap_reason===''?words.none:words[gaps[o.coverage.gap_reason]],retention_limited:o.coverage.retention_limited?words.yes:words.no,has_more:o.has_more?words.yes:words.no};
 for(const k of countKeys)v[k]=String(o.counts[k]);
 v.error_counts=Object.entries(o.error_counts).filter(([,n])=>n>0).map(([k,n])=>words[categories[k]]+': '+n).join('; ')||words.none;
 v.last_error=o.last_error===''?words.none:words[errors[o.last_error]];v.quota_remaining='Unknown';v.quota_reset_at='Unknown';
 return Object.entries(labels).map(([field,label])=>({field,label,value:v[field]}));
}
async function adminGET(endpoint){
 audit.preflight_GETs++;const a=input.browser,host=new URL(a.origins.mail),leaf=new crypto.X509Certificate(a.leaf_pem);
 return new Promise((resolve,reject)=>{const chunks=[];let bytes=0,timer;
  const req=https.get({hostname:'127.0.0.1',port:10000,path:endpoint,servername:host.hostname,ca:a.ca_pem,rejectUnauthorized:true,
   headers:{Host:host.host,Cookie:cookie.name+'='+cookie.value,Accept:'application/json'},checkServerIdentity:(_name,cert)=>tls.checkServerIdentity(host.hostname,cert)||(new crypto.X509Certificate(cert.raw).fingerprint256===leaf.fingerprint256?undefined:new Error('TLS identity differs'))},res=>{
    res.on('data',chunk=>{bytes+=chunk.length;if(bytes>1024*1024)req.destroy(new Error('response bound'));else chunks.push(chunk);});
    res.on('error',error=>{clearTimeout(timer);reject(error);});res.on('end',()=>{clearTimeout(timer);resolve({status:res.statusCode,raw:Buffer.concat(chunks).toString('utf8')});});});
  timer=setTimeout(()=>req.destroy(new Error('verified request elapsed')),budget());req.on('error',error=>{clearTimeout(timer);reject(error);});});
}
try{
 assert.match(FINAL_SETUP_JS_SHA256,/^[a-f0-9]{64}$/,'final product setup identity not frozen');
 assert.ok(inputFile&&output&&process.argv.length===4);assert.ok(path.isAbsolute(output));assert.equal(await fs.realpath(path.dirname(output)),path.dirname(output));
 await fs.mkdir(output,{mode:0o700});outputCreated=true;privateDir=path.join(output,'private');await fs.mkdir(privateDir,{mode:0o700});
 result.script_sha256=crypto.createHash('sha256').update(await fs.readFile(new URL(import.meta.url))).digest('hex');
 input=await readPrivate(inputFile);assert.equal(input.schema,'anas.mail-outbound-results-observer-input/v1');
 assert.ok(['before-original-restore','after-original-restore'].includes(input.phase));assert.match(input.nonce,/^[a-f0-9]{32}$/);assert.match(input.vm_id,/^anas-mail-lab-[a-f0-9]{12}$/);
 assert.ok(timeValue(input.requested_at));assert.ok(typeof input.expected_username==='string'&&input.expected_username.length>0);assert.match(input.expected_mailbox_id,/^[a-f0-9-]{36}$/);
 result.phase=input.phase;result.nonce=input.nonce;result.vm_id=input.vm_id;
 const a=input.browser;assert.equal(a.schema,'anas.mail-outbound-results-admin-private/v1');assert.equal(a.provider,'llng');assert.equal(a.origins.mail,'https://mail.nan.hlong.wang:10000');
 assert.ok(timeValue(a.captured_at)&&Date.parse(a.captured_at)>=Date.parse(input.requested_at)&&Date.parse(a.captured_at)<=Date.now());assert.ok(Date.now()-Date.parse(a.captured_at)<=210000);
 assert.equal(a.cookies.length,1);cookie=a.cookies[0];assert.equal(cookie.name,'__Host-anas-mail-session');assert.equal(cookie.domain,'mail.nan.hlong.wang');
 assert.ok(cookie.secure&&cookie.httpOnly&&cookie.path==='/'&&typeof cookie.value==='string'&&cookie.value.length>0&&cookie.value.length<512&&!/[\r\n;]/.test(cookie.value));
 result.stage='actual administrator preflight';const identity=await adminGET('/api/me'),view=await adminGET('/api/mailboxes');await save('actual-admin-preflight',{identity,view});
 assert.equal(identity.status,200);assert.equal(view.status,200);assert.ok(!identity.raw.includes(cookie.value)&&!view.raw.includes(cookie.value));
 const who=JSON.parse(identity.raw),boxes=JSON.parse(view.raw);assert.equal(who.username,input.expected_username);assert.equal(boxes.username,input.expected_username);assert.equal(boxes.can_configure,true);
 assert.ok(boxes.mailboxes.some(x=>x.id===input.expected_mailbox_id&&x.address===input.expected_default_address&&x.status==='ready'));
 const leaf=new crypto.X509Certificate(a.leaf_pem);assert.ok(leaf.checkHost('mail.nan.hlong.wang'));const pin=crypto.createHash('sha256').update(leaf.publicKey.export({type:'spki',format:'der'})).digest('base64');
 browser=await chromium.launch({headless:true,timeout:budget(),...(process.env.MAIL_FORMAL_CHROME_EXECUTABLE?{executablePath:process.env.MAIL_FORMAL_CHROME_EXECUTABLE}:{}),args:['--no-proxy-server','--host-resolver-rules=MAP mail.nan.hlong.wang 127.0.0.1','--ignore-certificate-errors-spki-list='+pin]});
 context=await browser.newContext({serviceWorkers:'block'});await context.addCookies([cookie]);
 await context.route('**/*',route=>{const req=route.request(),url=new URL(req.url());
  if(url.origin!==a.origins.mail||url.username||url.password){audit.external_attempts_blocked++;return route.abort();}
  if(req.url().includes(cookie.value)||(req.postData()||'').includes(cookie.value)){audit.cookie_in_URL_or_body=true;return route.abort();}
  if(/\/(?:poll|claim|notifications?)(?:\/|$)/i.test(url.pathname)){audit.source_poll_or_notification_requests++;return route.abort();}
  if(req.method()==='POST'&&url.pathname==='/api/setup/outbound-results'&&!url.search&&(req.postDataBuffer()===null||req.postDataBuffer().length===0)&&req.headers().origin===a.origins.mail){audit.actual_result_POSTs++;if(audit.actual_result_POSTs!==1){audit.other_writes_blocked++;return route.abort();}return route.continue();}
  if(req.method()!=='GET'){audit.other_writes_blocked++;return route.abort();}
  if(url.pathname.startsWith('/api/')&&!['/api/setup','/api/ingress'].includes(url.pathname)){audit.unexpected_API_blocked++;return route.abort();}
  if(url.pathname==='/api/ingress')audit.source_status_GETs++;
  return route.continue();});
 context.on('console',message=>{if(message.text().includes(cookie.value))audit.cookie_in_console=true;});
 const assets=[];context.on('response',response=>{if(response.request().method()==='GET'&&new URL(response.url()).pathname.endsWith('/setup.js'))assets.push(response);});
 page=await context.newPage();page.setDefaultTimeout(budget());result.stage='normal embedded setup';
 await page.goto(a.origins.mail+'/setup?lang=en',{waitUntil:'domcontentloaded',timeout:budget()});await page.locator('#setup-form').waitFor({state:'visible',timeout:budget()});
 await page.locator('#steps button').nth(4).click({timeout:budget()});await page.locator('#outbound-results-refresh').waitFor({state:'visible',timeout:budget()});
 assert.equal(assets.length,1);assert.equal(assets[0].status(),200);const asset=await assets[0].body();assert.equal(crypto.createHash('sha256').update(asset).digest('hex'),FINAL_SETUP_JS_SHA256);
 result.stage='explicit actual DB-only results';const waiting=page.waitForResponse(r=>r.request().method()==='POST'&&r.url()===a.origins.mail+'/api/setup/outbound-results',{timeout:budget()});
 audit.explicit_button_clicks++;await page.locator('#outbound-results-refresh').click({timeout:budget()});const response=await waiting;const raw=await response.text();
 await save('actual-render-response',{status:response.status(),url:response.url(),raw});assert.ok(Buffer.byteLength(raw)<=1024*1024);assert.ok(!raw.includes(cookie.value));assert.equal(response.status(),200);
 const data=validateAPI(JSON.parse(raw)),environment=await page.evaluate(()=>({locale:'en',time_zone:Intl.DateTimeFormat('en').resolvedOptions().timeZone}));
 const expected=expectedRows(data,environment.time_zone);await page.waitForFunction(()=>!document.getElementById('outbound-results-refresh').disabled&&document.getElementById('outbound-results-status').textContent==='',null,{timeout:budget()});
 const actual=await page.locator('#outbound-results dd[data-outbound-result-field]').evaluateAll(nodes=>nodes.map(x=>({field:x.dataset.outboundResultField,label:x.previousElementSibling?.textContent,value:x.textContent})));
 await save('actual-results-dom',actual);await save('expected-results-dom',expected);await save('browser-environment',environment);assert.deepEqual(actual,expected);assert.equal(actual.length,20);
 assert.equal(await page.locator('#outbound-results h3').textContent(),'Observed sending results');
 const notes=await page.locator('#outbound-results > p').allTextContents();assert.ok(notes.includes('These counts are native SMTP result records in the displayed time window, not unique messages or recipients. Retries and rereading a different log segment can count a result again.'));
 assert.ok(notes.includes('Upstream acceptance does not prove recipient inbox delivery. Native failures do not always include a remote SMTP refusal. Rate or quota reports do not reveal an account balance or reset time. Refresh reads saved observations; retries remain managed by Postfix.'));
 assert.equal(audit.actual_result_POSTs,1);assert.equal(audit.explicit_button_clicks,1);for(const k of ['external_attempts_blocked','unexpected_API_blocked','other_writes_blocked','source_poll_or_notification_requests'])assert.equal(audit[k],0);
 assert.equal(audit.cookie_in_URL_or_body,false);assert.equal(audit.cookie_in_console,false);
 result.same_response_exact20_DOM_rows=true;result.true_admin_and_expected_mailbox=true;result.fresh_normal_capture=true;result.quota_balance_and_reset_unknown=true;result.retry_owner_postfix=true;result.native_record_unit_only=true;result.actual_setup_asset_matches_final_source=true;result.browser_environment=environment;result.passed=true;result.stage='complete';
}catch(error){result.failure={stage:result.stage,type:['AssertionError','TimeoutError','SyntaxError','Error'].includes(error?.name)?error.name:'Error'};}
finally{
 if(browser){let timer;try{await Promise.race([browser.close(),new Promise((_,reject)=>{timer=setTimeout(()=>reject(new Error('browser close elapsed')),5000);})]);}catch{result.passed=false;result.browser_cleanup_failed=true;}finally{clearTimeout(timer);}}
 result.audit=audit;result.elapsed_seconds=(Date.now()-started)/1000;
 if(outputCreated)try{await fs.writeFile(path.join(output,'result.json'),JSON.stringify(result,null,2)+'\n',{mode:0o600,flag:'wx'});}catch{result.passed=false;result.result_write_failed=true;}
 console.log(JSON.stringify(result));
}
if(!result.passed)process.exitCode=1;
