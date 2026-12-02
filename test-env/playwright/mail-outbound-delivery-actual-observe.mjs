// TEST_CASES: MAILMOD-T-118
// Real owner/foreign/disabled GET and DOM observation; no mocked responses or writes.
import assert from 'node:assert/strict';
import crypto from 'node:crypto';
import fs from 'node:fs/promises';
import https from 'node:https';
import path from 'node:path';
import tls from 'node:tls';
import {chromium} from '@playwright/test';

const [inputFile,output]=process.argv.slice(2),began=Date.now();
const UUID=/^[a-f0-9]{8}-(?:[a-f0-9]{4}-){3}[a-f0-9]{12}$/;
const states={unknown:'Unknown',queued:'Local queue accepted',retrying:'Native retry pending','upstream-accepted':'Next SMTP server accepted','local-server-accepted':'Local delivery server accepted','permanent-failure':'Native permanent failure'};
const reasons={
 'native-birth-bound':'Sending was authorized; native queue acceptance is not proven','native-birth-unobserved':'Sending was authorized; native queue acceptance is not proven','native-acceptance-unobserved':'Sending was authorized; native queue acceptance is not proven','native-already-queued':'Sending was authorized; native queue acceptance is not proven',
 'native-queue-reused':'Queue identity could not be uniquely linked','native-auth-mismatch':'Queue identity could not be uniquely linked','native-binding-conflict':'Native observations conflict','native-lifecycle-conflict':'Native observations conflict','native-result-conflict':'Native observations conflict',
 'native-source-changed':'A gap or restart prevents a complete result','native-event-gap':'A gap or restart prevents a complete result','native-tracking-limit':'A gap or restart prevents a complete result','native-log-backlog':'A gap or restart prevents a complete result','native-recipient-count-mismatch':'A gap or restart prevents a complete result',
 'native-read-unavailable':'Observation unavailable','native-log-unavailable':'Observation unavailable','native-response-invalid':'Observation unavailable','observation-conflict':'Native observations conflict','store-unavailable':'Observation unavailable',
 'recipient-expansion-unconfirmed':'Recipient expansion cannot be uniquely attributed','recipient-unmapped':'Recipient expansion cannot be uniquely attributed','duplicate-envelope-recipient':'Repeated envelope recipient has no unique result','queue-removed-without-result':'Queue removal was observed without a final recipient result',
 'native-queue-accepted':'Local queue accepted','native-queue-removed':'Removed from the local queue','native-bounce-created':'Native non-delivery notice created','upstream-accepted':states['upstream-accepted'],'local-server-accepted':states['local-server-accepted'],'temporary-rejection':states.retrying,'connection-failed':states.retrying,'permanent-rejection':states['permanent-failure'],
 'rate-limit-reported':'Reported by the SMTP peer; account balance and reset time remain unknown','account-quota-exhausted-reported':'Reported by the SMTP peer; account balance and reset time remain unknown','native-result-inconsistent':'Unknown'};
const result={schema:'anas.mail-outbound-delivery-actual-observer/v1',test_case:'MAILMOD-T-118',passed:false,stage:'input',credential_values_or_hashes_emitted:false,real_response_replaced:false,source_or_collector_triggered:false};
const audit={outside_attempts_blocked:0,writes_blocked:0,unexpected_API_blocked:0,source_requests_blocked:0,delivery_GETs:0,me_GETs:0,mailbox_GETs:0};
let input,browser,page,apiPage,context,privateDir,created=false,renderResponse,renderPromise,actualDOM,expectedDOM;
const sha=value=>crypto.createHash('sha256').update(value).digest('hex');
async function save(name,value){await fs.writeFile(path.join(privateDir,name),typeof value==='string'?value:JSON.stringify(value,null,2)+'\n',{mode:0o600,flag:'wx'});}
async function privateInput(file){assert.ok(path.isAbsolute(file));assert.equal(await fs.realpath(file),file);const stat=await fs.lstat(file),parent=await fs.lstat(path.dirname(file));assert.ok(stat.isFile()&&!stat.isSymbolicLink()&&stat.nlink===1&&stat.size<=1024*1024);assert.equal(stat.mode&0o777,0o600);assert.equal(parent.mode&0o777,0o700);return JSON.parse(await fs.readFile(file,'utf8'));}
function verifiedGet(origin,pathname){return new Promise((resolve,reject)=>{const host=new URL(origin),leaf=new crypto.X509Certificate(input.browser.leaf_pem);const request=https.get({hostname:'127.0.0.1',port:10000,path:pathname,servername:host.hostname,ca:input.browser.ca_pem,rejectUnauthorized:true,headers:{Host:host.host},checkServerIdentity:(_name,cert)=>tls.checkServerIdentity(host.hostname,cert)||(new crypto.X509Certificate(cert.raw).fingerprint256===leaf.fingerprint256?undefined:new Error('TLS identity differs'))},response=>{response.resume();resolve(response.statusCode);});request.on('error',reject);request.setTimeout(10000,()=>request.destroy(new Error('TLS request elapsed')));});}
function shape(value){
 assert.deepEqual(Object.keys(value).sort(),['has_more','last_success','next','observation','reason','records','schema'].sort());assert.equal(value.schema,'anas.mail-outbound-delivery/v1');assert.ok(Array.isArray(value.records)&&value.records.length<=10);assert.equal(value.next,'');
 for(const record of value.records){assert.deepEqual(Object.keys(record).sort(),['id','envelope_from','authorized_at','native_accepted_at','native_removed_at','bounce_created_at','coverage','reason','recipients'].sort());assert.match(record.id,UUID);assert.ok(Array.isArray(record.recipients)&&record.recipients.length>=1&&record.recipients.length<=1000);
  for(const recipient of record.recipients){assert.deepEqual(Object.keys(recipient).sort(),['ordinal','address','state','reason','smtp_code','enhanced_status','classification','native_at'].sort());assert.ok(Object.hasOwn(states,recipient.state));assert.ok(Number.isInteger(recipient.ordinal));}}
}
function noPrivateFields(value){
 const forbidden=new Set(['request_id','queue_id','smtp_login','credential_id','session_id','owner_anchor','mailbox_id','authorization_epoch','binding','source_id','occurrence_id','cursor','lease_token','payload']);
 function walk(v){if(Array.isArray(v))v.forEach(walk);else if(v&&typeof v==='object')for(const [key,item]of Object.entries(v)){assert.ok(!forbidden.has(key));walk(item);}}
 walk(value);const text=JSON.stringify(value);assert.ok(!/(?:smt|acc|ref)_[a-f0-9]{64}|__Host-anas-mail-session|Authorization|Bearer /u.test(text));
 for(const q of input.private_queue_ids)assert.ok(!text.includes(q));
}
function noForeignValues(raw){for(const value of input.foreign_protected_values)assert.ok(!raw.includes(value));assert.ok(!/(?:smt|acc|ref)_[a-f0-9]{64}|__Host-anas-mail-session|Bearer /u.test(raw));}
function disabledStep(operation){
 if(input?.expect!=='disabled-denied'||!result.diagnostic)return;
 const classify=target=>{
  if(!target)return {state:'not-created'};
  try{
   const url=new URL(target.url());
   return {state:target.isClosed()?'closed':'open',
    scheme:({'https:':'https','http:':'http','about:':'about','chrome-error:':'chrome-error'})[url.protocol]??'other',
    origin:url.origin===input.browser.origins.mail?'expected':url.origin==='null'?'opaque':'other',
    path_class:({'/outbound-delivery':'protected-page','/healthz':'health-check','/api/me':'identity-api','/api/outbound-delivery':'delivery-api'})[url.pathname]??'other'};
  }catch{return {state:'unavailable'};}
 };
 result.diagnostic.disabled_access={operation:operation??result.diagnostic.disabled_access?.operation??'before-disabled-observation',
  protected_page:classify(page),api_page:classify(apiPage)};
}
async function disabledFetch(target,label){
 assert.equal(input.expect,'disabled-denied');
 // A denied request can clear this cookie. Present the same captured credential
 // for each check so rejection is proven for the disabled session itself.
 disabledStep(label+'-original-cookie-restore');
 await context.addCookies(input.browser.cookies);
 disabledStep(label+'-request-waiter');
 const pending=apiPage.waitForRequest(request=>request.url()===target&&request.method()==='GET');pending.catch(()=>{});
 disabledStep(label+'-fetch-and-body');
 const observed=await apiPage.evaluate(async url=>{
  const response=await fetch(url,{credentials:'same-origin',cache:'no-store',redirect:'error'});
  return {status:response.status,url:response.url,raw:await response.text()};
 },target);
 disabledStep(label+'-request-and-cookie');
 const request=await pending;assert.equal(request.url(),target);assert.equal(request.method(),'GET');assert.equal(request.redirectedFrom(),null);
 const headers=await request.allHeaders(),cookie=input.browser.cookies[0];
 const credentialPresent=typeof headers.cookie==='string'&&headers.cookie.split(';').some(part=>part.trim()===cookie.name+'='+cookie.value);
 result.diagnostic.disabled_cookie_present??={};result.diagnostic.disabled_cookie_present[label]=credentialPresent;assert.ok(credentialPresent);
 disabledStep(label+'-response-url');assert.equal(observed.url,target);
 return observed;
}
try{
 assert.ok(inputFile&&output&&process.argv.length===4);assert.ok(path.isAbsolute(output));assert.equal(await fs.realpath(path.dirname(output)),path.dirname(output));await fs.mkdir(output,{mode:0o700});created=true;privateDir=path.join(output,'private');await fs.mkdir(privateDir,{mode:0o700});
  input=await privateInput(inputFile);assert.equal(input.schema,'anas.mail-T118-DOM-input/v1');assert.equal(input.test_case,'MAILMOD-T-118');assert.ok(['native-facts-and-access','restart-unknown','unread-after-restart'].includes(input.subcase));assert.ok(['allowed','foreign-denied','disabled-denied'].includes(input.expect));assert.match(input.nonce,/^[a-f0-9]{32}$/);assert.match(input.vm_id,/^anas-mail-lab-[a-f0-9]{12}$/);assert.match(input.target_mailbox_id,UUID);assert.match(input.expected_owner_anchor,UUID);
  assert.equal(input.browser.schema,'anas.mail-outbound-delivery-role-private/v1');assert.equal(input.browser.provider,'llng');assert.equal(input.browser.role,input.role);assert.ok(['owner','peer','admin'].includes(input.role));assert.equal(input.expected_username,{owner:'nan_mail_user',peer:'nan_mail_peer',admin:'nan_mail_admin'}[input.role]);assert.equal(input.role==='owner',input.expect!=='foreign-denied');
 assert.ok(Array.isArray(input.private_queue_ids)&&input.private_queue_ids.every(x=>/^[A-Za-z0-9]{5,64}$/.test(x)));assert.ok(Array.isArray(input.foreign_protected_values)&&input.foreign_protected_values.every(x=>typeof x==='string'&&x.length>=8&&x.length<400));
 const origin=input.browser.origins.mail;assert.equal(origin,'https://mail.nan.hlong.wang:10000');const apiPath='/api/outbound-delivery?'+new URLSearchParams({mailbox_id:input.target_mailbox_id});
 const expectedAssets=input.asset_sha256;assert.deepEqual(Object.keys(expectedAssets).sort(),['outbound-delivery.js','outbound-delivery-words.js'].sort());assert.ok(Object.values(expectedAssets).every(x=>/^[a-f0-9]{64}$/.test(x)));
 result.script_sha256=sha(await fs.readFile(new URL(import.meta.url)));for(const key of ['subcase','phase','nonce','vm_id','role','expect'])result[key]=input[key];
 assert.equal(await verifiedGet(origin,'/healthz'),200);const leaf=new crypto.X509Certificate(input.browser.leaf_pem);assert.ok(leaf.checkHost(new URL(origin).hostname));
 const spki=crypto.createHash('sha256').update(leaf.publicKey.export({type:'spki',format:'der'})).digest('base64');
 browser=await chromium.launch({headless:true,...(process.env.MAIL_FORMAL_CHROME_EXECUTABLE?{executablePath:process.env.MAIL_FORMAL_CHROME_EXECUTABLE}:{}),args:['--no-proxy-server','--host-resolver-rules=MAP mail.nan.hlong.wang 127.0.0.1','--ignore-certificate-errors-spki-list='+spki]});
 context=await browser.newContext({serviceWorkers:'block'});context.setDefaultTimeout(30000);context.setDefaultNavigationTimeout(30000);
 const cookies=input.browser.cookies;assert.equal(cookies.length,1);assert.equal(cookies[0].name,'__Host-anas-mail-session');assert.equal(cookies[0].domain,'mail.nan.hlong.wang');assert.ok(cookies[0].secure&&cookies[0].httpOnly&&cookies[0].path==='/'&&cookies[0].value);await context.addCookies(cookies);
 const assets=new Map();const responseTasks=[];
 await context.route('**/*',route=>{const request=route.request(),url=new URL(request.url());
  if(url.origin!==origin||url.username||url.password){audit.outside_attempts_blocked++;return route.abort();}
  if(request.method()!=='GET'){audit.writes_blocked++;return route.abort();}
  if(url.pathname==='/api/ingress'||/\/(?:poll|claim|notifications?)(?:\/|$)/i.test(url.pathname)){audit.source_requests_blocked++;return route.abort();}
  if(url.pathname.startsWith('/api/')){
   if(url.pathname==='/api/me'&&!url.search)audit.me_GETs++;
   else if(url.pathname==='/api/mailboxes'&&!url.search)audit.mailbox_GETs++;
   else if(url.pathname+url.search===apiPath)audit.delivery_GETs++;
   else{audit.unexpected_API_blocked++;return route.abort();}}
  return route.continue();});
 page=await context.newPage();
  result.diagnostic={events:[],response_headers_seen:false,response_body_started:false,response_body_completed:false};
  const note=(event,fields={})=>result.diagnostic.events.push({event,elapsed_ms:Date.now()-began,...fields});
  page.on('requestfailed',request=>{if(request.url()===origin+apiPath&&request.method()==='GET'){const code=request.failure()?.errorText;note('delivery-request-failed',{code:['net::ERR_ABORTED','net::ERR_FAILED','net::ERR_CONNECTION_CLOSED','net::ERR_EMPTY_RESPONSE','net::ERR_TIMED_OUT'].includes(code)?code:'other'});}});
  page.on('requestfinished',request=>{if(request.url()===origin+apiPath&&request.method()==='GET')note('delivery-request-finished');});
  page.on('response',response=>{if(response.url()===origin+apiPath&&response.request().method()==='GET')note('delivery-response-headers',{status:response.status()});});
  page.on('response',response=>{const url=new URL(response.url());if(url.origin!==origin)return;
   if(url.pathname.startsWith('/assets/')&&Object.hasOwn(expectedAssets,url.pathname.slice(8))){const task=response.body().then(raw=>{assert.equal(response.status(),200);assert.equal(sha(raw),expectedAssets[url.pathname.slice(8)]);assets.set(url.pathname.slice(8),true);});task.catch(()=>{});responseTasks.push(task);}});
 result.stage='actual role preflight';
 if(input.expect!=='disabled-denied'){
   renderPromise=page.waitForResponse(response=>response.url()===origin+apiPath&&response.request().method()==='GET');renderPromise.catch(()=>{});
  await page.goto(origin+'/outbound-delivery?'+new URLSearchParams({mailbox_id:input.target_mailbox_id,lang:'en'}),{waitUntil:'commit'});
  // The actual page's one normal GET supplies the render response below. Preflight is separate and read-only.
 }else{
  disabledStep('protected-navigation');
  const navigation=await page.goto(origin+'/outbound-delivery?'+new URLSearchParams({mailbox_id:input.target_mailbox_id,lang:'en'}),{waitUntil:'domcontentloaded'});
  disabledStep('protected-navigation-status');assert.equal(navigation.status(),401);
  disabledStep('protected-navigation-body');const raw=await navigation.text();
  disabledStep('protected-navigation-save');await save('actual-disabled-navigation.json',{status:navigation.status(),raw});
  disabledStep('protected-navigation-disclosure');noForeignValues(raw);
 }
 let identity;
 if(input.expect==='disabled-denied'){
  disabledStep('api-health-page-create');apiPage=await context.newPage();
  disabledStep('api-health-navigation');const health=await apiPage.goto(origin+'/healthz',{waitUntil:'domcontentloaded'});
  disabledStep('api-health-response');assert.ok(health);assert.equal(health.status(),200);assert.equal(health.url(),origin+'/healthz');assert.equal(health.request().redirectedFrom(),null);
  assert.equal(health.request().method(),'GET');assert.equal(health.request().isNavigationRequest(),true);assert.equal(health.request().resourceType(),'document');
  disabledStep('api-health-origin');const sameOrigin=await apiPage.evaluate(expected=>location.origin===expected,origin);assert.ok(sameOrigin);
  result.diagnostic.disabled_healthz={status:health.status(),exact_url:health.url()===origin+'/healthz',no_redirect:health.request().redirectedFrom()===null,expected_origin:sameOrigin};
  const observed=await disabledFetch(origin+'/api/me','identity');identity={status:observed.status,raw:observed.raw};
 }else{
  identity=await page.evaluate(async()=>{const response=await fetch('/api/me',{credentials:'same-origin',cache:'no-store',redirect:'error'});const raw=await response.text();return {status:response.status,raw};});
 }
 if(input.expect==='disabled-denied'){
   disabledStep('identity-status');assert.equal(identity.status,401);
   disabledStep('identity-disclosure');noForeignValues(identity.raw);
   disabledStep('identity-save');await save('actual-role-preflight.json',{identity,boxes:null});
 }else{
  assert.equal(identity.status,200);const who=JSON.parse(identity.raw);assert.equal(who.username,input.expected_username);assert.equal(who.anchor,input.browser.identity.identity.body.anchor);
  if(input.expect==='allowed')assert.equal(who.anchor,input.expected_owner_anchor);else assert.notEqual(who.anchor,input.expected_owner_anchor);
  const boxes=await page.evaluate(async()=>{const response=await fetch('/api/mailboxes',{credentials:'same-origin',cache:'no-store',redirect:'error'});return {status:response.status,body:await response.json()};});assert.equal(boxes.status,200);assert.equal(boxes.body.username,input.expected_username);assert.equal(boxes.body.can_configure,input.role==='admin');
  if(input.expect==='allowed')assert.ok(boxes.body.mailboxes.some(x=>x.id===input.target_mailbox_id));else assert.ok(!boxes.body.mailboxes.some(x=>x.id===input.target_mailbox_id));
  await save('actual-role-preflight.json',{identity,boxes});
 }
 result.stage='actual delivery response';
 if(input.expect==='disabled-denied'){
  renderResponse=await disabledFetch(origin+apiPath,'delivery');
  result.diagnostic.response_headers_seen=true;result.diagnostic.status=renderResponse.status;result.diagnostic.response_body_started=true;
  result.diagnostic.response_body_completed=true;result.diagnostic.body_bytes=Buffer.byteLength(renderResponse.raw);
 }else{
  const response=await renderPromise;result.diagnostic.response_headers_seen=true;result.diagnostic.status=response.status();result.diagnostic.response_body_started=true;const raw=await response.text();result.diagnostic.response_body_completed=true;result.diagnostic.body_bytes=Buffer.byteLength(raw);assert.ok(Buffer.byteLength(raw)<=1024*1024);
  renderResponse={status:response.status(),url:response.url(),raw};
 }
 disabledStep('delivery-response-save-url-json');
 await save('actual-render-response.json',renderResponse);assert.equal(renderResponse.url,origin+apiPath);const api=JSON.parse(renderResponse.raw);
 if(input.expect==='allowed'){
  assert.equal(renderResponse.status,200);shape(api);noPrivateFields(api);
  await page.waitForFunction(()=>document.querySelector('#refresh')?.disabled===false&&document.querySelector('#status')?.textContent==='');
  expectedDOM=await page.evaluate(({api,states,reasons})=>{
   const date=v=>v===null?'Unknown':new Date(v).toLocaleString('en'),reason=v=>reasons[v]||'Unknown';
   const observation=[['Observed result',{fresh:'Recent observation',stale:'Older observation',unknown:'Unknown'}[api.observation]||'Unknown'],['Last observation',date(api.last_success)]];
   const extra=[];if(api.reason)extra.push(reason(api.reason));if(api.has_more)extra.push('Some native records have not yet been collected.');
   const cards=api.records.map(m=>({facts:[['Envelope sender',m.envelope_from],['Sending authorization recorded',date(m.authorized_at)],['Accepted into the local queue',date(m.native_accepted_at)],['Removed from the local queue',date(m.native_removed_at)],['Native non-delivery notice created',date(m.bounce_created_at)]],coverage:m.coverage==='continuous'?null:reason(m.reason),recipients:m.recipients.map(r=>({facts:[['Envelope recipient',r.address],['Observed result',states[r.state]||'Unknown'],['Native observation time',date(r.native_at)],['SMTP / enhanced status',(r.smtp_code===null?'Unknown':String(r.smtp_code))+' / '+(r.enhanced_status===null?'Unknown':r.enhanced_status)],['Classification',r.classification==='upstream-reported'?'Reported by the SMTP peer; account balance and reset time remain unknown':r.classification==='native-result'?'Native result; no separate remote reply is proven':'Unknown']],reason:reason(r.reason)}))}));return {observation,extra,cards};
  },{api,states,reasons});
  actualDOM=await page.evaluate(()=>{
   const facts=dl=>{const children=[...dl.children];const pairs=[];for(let i=0;i<children.length;){if(children[i].tagName!=='DT')break;if(children[i+1]?.tagName!=='DD')throw new Error('DOM fact shape');pairs.push([children[i].textContent,children[i+1].textContent]);i+=2;}return pairs;};
   const observation=document.querySelector('#observation');const pairs=facts(observation);const extra=[...observation.children].slice(pairs.length*2).map(x=>x.textContent);
   return {observation:pairs,extra,cards:[...document.querySelectorAll('#records>article.mailbox')].map(card=>({facts:facts(card.querySelector(':scope>dl')),coverage:card.querySelector(':scope>p')?.textContent??null,recipients:[...card.querySelectorAll(':scope>ol>li')].map(item=>({facts:facts(item.querySelector(':scope>dl')),reason:item.querySelector(':scope>p').textContent}))}))};
  });assert.deepEqual(actualDOM,expectedDOM);await save('actual-delivery-dom.json',actualDOM);await save('expected-delivery-dom.json',expectedDOM);
  assert.equal(await page.locator('#description').innerText(),'Each recipient has its own observed result. Local queue acceptance and acceptance by another mail server do not prove arrival in an inbox or that a person read the message. Unknown results do not trigger another send.');
  assert.equal(await page.locator('#scope').innerText(),'Only submissions recorded with the new native observation are shown. Earlier authorization records and the Sent folder are not delivery evidence.');
  result.same_response_exact_labels_values=true;result.actual_record_count=api.records.length;result.actual_recipient_count=api.records.reduce((n,x)=>n+x.recipients.length,0);
 }else{
 disabledStep('denied-response-status-shape-code-disclosure');
  assert.equal(renderResponse.status,input.expect==='foreign-denied'?403:401);assert.deepEqual(Object.keys(api),['error']);assert.ok((input.expect==='foreign-denied'?['mailbox-access-denied']:['session-required','session-unavailable','admission-denied']).includes(api.error));noForeignValues(renderResponse.raw);
  if(input.expect==='foreign-denied'){await page.waitForFunction(()=>document.querySelector('#refresh')?.disabled===false);assert.equal(await page.locator('#records').innerText(),'');assert.equal(await page.locator('#status').innerText(),'Observations are unavailable. Your mailbox permission may have changed.');}
 disabledStep('protected-denied-DOM');
  const text=await page.locator('body').innerText();noForeignValues(text);await save('actual-denied-dom.json',{body:text,record_cards:await page.locator('#records>article').count()});assert.equal(await page.locator('#records>article').count(),0);result.no_foreign_recipient_queue_or_message_disclosed=true;result.denied_error=api.error;
 }
 disabledStep('response-tasks-and-audit');
 await Promise.all(responseTasks);if(input.expect!=='disabled-denied')assert.equal(assets.size,2);
 assert.equal(audit.delivery_GETs,1);assert.equal(audit.outside_attempts_blocked,0);assert.equal(audit.writes_blocked,0);assert.equal(audit.unexpected_API_blocked,0);assert.equal(audit.source_requests_blocked,0);
 disabledStep('protected-browser-environment');
 result.browser_environment=await page.evaluate(()=>({language:'en',time_zone:Intl.DateTimeFormat('en').resolvedOptions().timeZone}));await save('browser-environment.json',result.browser_environment);result.actual_asset_bytes_match=input.expect!=='disabled-denied';result.passed=true;result.stage='complete';
}catch(error){disabledStep();if(result.diagnostic){const message=typeof error?.message==='string'?error.message:'';result.diagnostic.error_flags={response_text:message.includes('response.text'),aborted:message.includes('ERR_ABORTED')||message.includes('aborted'),no_resource:message.includes('No resource with given identifier')||message.includes('No data found for resource'),protocol_error:message.includes('Protocol error'),closed:message.includes('closed'),timeout:message.includes('Timeout')};}result.failure={stage:result.stage,type:['AssertionError','TimeoutError','Error','SyntaxError'].includes(error?.name)?error.name:'Error'};}
finally{
 if(browser){
  let timer;const closeBegan=performance.now(),closeDeadlineError=new Error('close elapsed');
  result.diagnostic??={events:[],response_headers_seen:false,response_body_started:false,response_body_completed:false};
  const closeDiagnostic=result.diagnostic.browser_close={outcome:'pending',timer_fired:false,error_type:null,elapsed_ms:null};
  try{
   await Promise.race([browser.close(),new Promise((_,reject)=>{timer=setTimeout(()=>{closeDiagnostic.timer_fired=true;reject(closeDeadlineError);},5000);})]);
   closeDiagnostic.outcome='close-completed';
  }catch(error){
   closeDiagnostic.outcome=error===closeDeadlineError?'timer-won':'close-rejected';
   if(error!==closeDeadlineError)closeDiagnostic.error_type=['Error','TimeoutError','TargetClosedError','ProtocolError'].includes(error?.name)?error.name:'other';
   result.passed=false;result.browser_cleanup_failed=true;
  }finally{clearTimeout(timer);closeDiagnostic.elapsed_ms=Math.round(performance.now()-closeBegan);}
 }
 result.audit=audit;result.elapsed_seconds=(Date.now()-began)/1000;if(created)try{await fs.writeFile(path.join(output,'result.json'),JSON.stringify(result,null,2)+'\n',{mode:0o600,flag:'wx'});}catch{result.passed=false;}
 console.log(JSON.stringify(result));
}
if(!result.passed)process.exitCode=1;
