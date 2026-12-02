// TEST_CASES: MAILMOD-T-099
// Real Mail administrator UI -> normal anasd service grant -> managed Secret.
// This case saves one synthetic SMTP profile. It does not apply it or send mail.
import assert from 'node:assert/strict';
import crypto from 'node:crypto';
import fs from 'node:fs/promises';
import https from 'node:https';
import path from 'node:path';
import tls from 'node:tls';
import {chromium} from '@playwright/test';

const [adminFile,ordinaryFile,requestFile,output]=process.argv.slice(2);
assert.ok(adminFile&&ordinaryFile&&requestFile&&output&&process.argv.length===6);
async function privateJSON(file){
 assert.ok(path.isAbsolute(file));assert.equal(await fs.realpath(file),file);
 const st=await fs.lstat(file),parent=await fs.lstat(path.dirname(file));
 assert.ok(st.isFile()&&!st.isSymbolicLink()&&st.nlink===1&&st.size<=1024*1024);
 assert.equal(st.mode&0o777,0o600);assert.equal(parent.mode&0o777,0o700);
 return JSON.parse(await fs.readFile(file,'utf8'));
}
async function capture(file){
 const a=await privateJSON(file),proof=await privateJSON(path.join(path.dirname(path.dirname(file)),'result.json'));
 assert.equal(a.schema,'anas.mail-restore-private/v1');assert.equal(proof.success,true);
 for(const check of ['fresh_Go_session_has_current_ready_mailbox','fresh_Roundcube_mailbox_opens_through_actual_passwordless_handoff'])assert.ok(proof.checks.includes(check));
 assert.ok(Date.now()-Date.parse(a.captured_at)>=-1000&&Date.now()-Date.parse(a.captured_at)<240000);
 assert.ok(['casdoor','llng'].includes(a.provider));assert.equal(a.origins.mail,'https://mail.nan.hlong.wang:10000');return a;
}
assert.ok(path.isAbsolute(output));assert.equal(await fs.realpath(path.dirname(output)),path.dirname(output));
await fs.mkdir(output,{mode:0o700});const secret=path.join(output,'private');await fs.mkdir(secret,{mode:0o700});
const result={schema:'anas.mail-setup-secret-submit/v1',test_case:'MAILMOD-T-099',success:false,checks:[],
 script_sha256:crypto.createHash('sha256').update(await fs.readFile(new URL(import.meta.url))).digest('hex'),
 credential_values_or_hashes_emitted:false,configuration_applied:false,message_sent:false};
const audit={outside_requests:0,forbidden_requests:0,secret_outside_authorized_POST:false,secret_in_response:false,secret_in_console:false,authorized_secret_posts:0};
const responses=[];let browser,page,other,artifact,input,baseline,last,actualOperation,changed=false,submitStarted=false;
const record=check=>{result.checks.push(check);console.log(JSON.stringify({check}));};
const save=(file,value)=>fs.writeFile(path.join(secret,file),JSON.stringify(value,null,2),{mode:0o600,flag:'wx'});
// Diagnostics contain only fixed enums, an integer status and contract booleans.
const outboundResponseErrors=new Set(['invalid-host','invalid-origin','session-required','session-unavailable','authentication-unavailable','admission-denied','directory-unavailable','revocation-unavailable','administrator-required','invalid-draft','setup-unavailable','invalid-outbound','draft-changed','outbound-unavailable','outbound-service-forbidden','outbound-conflict','outbound-unknown','not-found']);
async function observeSubmissionResponse(response){
 const observed=result.submission_diagnostics,status=response.status();observed.http_status=Number.isInteger(status)?status:null;
 try{
  const body=await response.json();observed.json_parse='parsed';
  if(body&&typeof body==='object'&&!Array.isArray(body)){
   observed.error_code=typeof body.error==='string'&&outboundResponseErrors.has(body.error)?body.error:'not-allowlisted';
   observed.state_is_configured=body.state==='configured';observed.enabled_is_false=body.enabled===false;
  }
 }catch{observed.json_parse='invalid-or-unavailable-json';}
}
function verified(a){return new Promise((resolve,reject)=>{
 const host=new URL(a.origins.mail),leaf=new crypto.X509Certificate(a.leaf_pem);
 const request=https.get({hostname:'127.0.0.1',port:10000,path:'/healthz',servername:host.hostname,
  headers:{Host:host.host},ca:a.ca_pem,rejectUnauthorized:true,
  checkServerIdentity:(_name,cert)=>tls.checkServerIdentity(host.hostname,cert)||(new crypto.X509Certificate(cert.raw).fingerprint256===leaf.fingerprint256?undefined:new Error('fixture leaf changed'))},r=>{r.resume();resolve(r.statusCode);});
 request.on('error',reject);request.setTimeout(10000,()=>request.destroy(new Error('verified health timeout')));
});}
async function context(a,admin){
 const c=await browser.newContext({serviceWorkers:'block'}),host=new URL(a.origins.mail).hostname;
 const cookies=a.cookies.filter(x=>x.name==='__Host-anas-mail-session'&&x.domain===host);assert.equal(cookies.length,1);
 assert.ok(cookies[0].secure&&cookies[0].httpOnly&&cookies[0].path==='/');await c.addCookies(cookies);
 await c.route('**/*',route=>{
  const q=route.request(),u=new URL(q.url());
  if(u.origin!==a.origins.mail||u.username||u.password){audit.outside_requests++;return route.abort();}
  let allowed=q.method()==='GET'||q.method()==='PUT'&&u.pathname==='/api/setup';
  if(q.method()==='POST'&&u.pathname==='/api/setup/outbound-apply'){
   const b=q.postDataJSON();allowed=admin?submitStarted&&b.operation_id===actualOperation&&b.password===input.password&&b.revision===last.revision:Object.keys(b).length===0;
  }
  if(!allowed){audit.forbidden_requests++;return route.abort();}return route.continue();
 });
 c.on('request',q=>{
  const has=(q.postData()||'').includes(input.password),u=new URL(q.url());
  if(q.url().includes(input.password))audit.secret_outside_authorized_POST=true;
  if(has){if(admin&&q.method()==='POST'&&u.pathname==='/api/setup/outbound-apply')audit.authorized_secret_posts++;else audit.secret_outside_authorized_POST=true;}
 });
 c.on('console',m=>{if(m.text().includes(input.password))audit.secret_in_console=true;});
 c.on('response',r=>{if(r.url().startsWith(a.origins.mail+'/api/'))responses.push((async()=>{try{if((await r.text()).includes(input.password))audit.secret_in_response=true;}catch{}})());});
 return c;
}
async function api(p,method,url,body){return p.evaluate(async({method,url,body})=>{
 const r=await fetch(url,{method,cache:'no-store',credentials:'same-origin',redirect:'error',signal:AbortSignal.timeout(15000),
  ...(body===undefined?{}:{headers:{'Content-Type':'application/json'},body:JSON.stringify(body)})});return {status:r.status,body:await r.json()};
},{method,url,body});}
async function step(name){const i=['inbound','prerequisites','limits','deploy','outbound','verify'].indexOf(name);assert.ok(i>=0);await page.locator('#steps button').nth(i).click();await page.locator(`.wizard-step[data-step="${name}"]`).waitFor({state:'visible'});}
async function inspectSecrets(){
 const values=await page.evaluate(()=>{const copy=document.body.cloneNode(true);copy.querySelectorAll('input,textarea,select').forEach(x=>x.remove());return [location.href,JSON.stringify({...localStorage}),JSON.stringify({...sessionStorage}),copy.textContent];});
 assert.ok(values.every(x=>!x.includes(input.password)));await Promise.all(responses);assert.equal(audit.secret_in_response,false);assert.equal(audit.secret_in_console,false);assert.equal(audit.secret_outside_authorized_POST,false);
}
async function restoreDraft(){
 if(!changed)return;const now=await api(page,'GET','/api/setup');assert.equal(now.status,200);assert.deepEqual(now.body.state,last,'unknown concurrent draft change');
 const restored=await api(page,'PUT','/api/setup',{revision:last.revision,draft:baseline.draft});assert.equal(restored.status,200);assert.deepEqual(restored.body.state.draft,baseline.draft);assert.equal(restored.body.enabled,false);last=restored.body.state;changed=false;
 result.original_draft_content_restored=true;
}
try{
 [artifact,input]=await Promise.all([capture(adminFile),privateJSON(requestFile)]);const ordinary=await capture(ordinaryFile);
 assert.equal(input.schema,'anas.mail-setup-secret-request/v1');assert.match(input.request_id,/^cfg-[a-f0-9]{32}$/);assert.match(input.password,/^T099-[a-f0-9]{48}$/);
 assert.deepEqual(input.profile,{provider:'smtp',host:'mailstore.nan.hlong.wang',port:2587,tls:'starttls',username:'t099-synthetic'});
 assert.equal(ordinary.provider,artifact.provider);assert.deepEqual(ordinary.origins,artifact.origins);
 const leaf=new crypto.X509Certificate(artifact.leaf_pem);assert.equal(new crypto.X509Certificate(ordinary.leaf_pem).fingerprint256,leaf.fingerprint256);
 assert.equal(await verified(artifact),200);assert.equal(await verified(ordinary),200);
 const pin=crypto.createHash('sha256').update(leaf.publicKey.export({type:'spki',format:'der'})).digest('base64');
 browser=await chromium.launch({headless:true,...(process.env.MAIL_FORMAL_CHROME_EXECUTABLE?{executablePath:process.env.MAIL_FORMAL_CHROME_EXECUTABLE}:{}),args:['--no-proxy-server','--host-resolver-rules=MAP mail.nan.hlong.wang 127.0.0.1','--ignore-certificate-errors-spki-list='+pin]});
 page=await(await context(artifact,true)).newPage();other=await(await context(ordinary,false)).newPage();for(const p of [page,other])p.setDefaultTimeout(15000);
 await page.goto(artifact.origins.mail+'/setup?lang=en',{waitUntil:'domcontentloaded'});await other.goto(ordinary.origins.mail+'/',{waitUntil:'domcontentloaded'});
 await page.locator('#setup-form').waitFor({state:'visible'});await page.locator('#language').selectOption('en');
 const view=await api(page,'GET','/api/mailboxes'),ordinaryView=await api(other,'GET','/api/mailboxes');assert.equal(view.body.can_configure,true);assert.equal(ordinaryView.body.can_configure,false);assert.notEqual(view.body.username,ordinaryView.body.username);
 const denied=await api(other,'POST','/api/setup/outbound-apply',{});assert.equal(denied.status,403);
 const initial=await api(page,'GET','/api/setup');assert.equal(initial.status,200);assert.equal(initial.body.enabled,false);assert.equal(initial.body.outbound_configure_available,true);
 baseline=structuredClone(initial.body.state);last=structuredClone(baseline);assert.ok(last.revision>0,'owner runs the normal twelve-option matrix first to establish the explicit baseline');await save('original-draft.json',baseline);
 record('actual_admin_and_ordinary_permission_and_host_capability_verified');
 const draft={inbound:'direct',domain:'nan.hlong.wang',source_url:'',ingress_secret_ref:'',notification_url:'',notification_secret_ref:'',outbound:{...input.profile,secret_ref:'secrets.MAIL_OUTBOUND_PASSWORDS'},limits:{additional_mailboxes:2,aliases:10,mailbox_bytes:2147483648,messages_per_minute:30,cloud_bytes:0,delivered_days:0},limits_confirmed:true};
 await step('inbound');await page.locator('#inbound').selectOption('direct');await step('prerequisites');await page.locator('#domain').fill('nan.hlong.wang');
 await step('limits');for(const id of ['additional_mailboxes','aliases','mailbox_bytes','messages_per_minute'])await page.locator('#'+id).fill(String(draft.limits[id]));await page.locator('#limits_confirmed').check();
 await step('outbound');await page.locator('#provider').selectOption('smtp');for(const id of ['host','port','username','secret_ref'])await page.locator('#'+id).fill(String(draft.outbound[id]));await page.locator('#tls').selectOption('starttls');
 assert.equal(await page.locator('#outbound-password').isVisible(),true);assert.equal(await page.locator('#setup-form').evaluate(f=>f.checkValidity()),true);
 let pending=page.waitForResponse(r=>r.request().method()==='PUT'&&r.url()===artifact.origins.mail+'/api/setup');await page.locator('#save').click();let response=await pending;assert.equal(response.status(),200);let saved=await response.json();last=saved.state;changed=true;assert.deepEqual(last.draft,draft);assert.equal(saved.enabled,false);
 await page.waitForFunction(()=>document.getElementById('status').textContent.includes('Draft saved'));actualOperation=await page.locator('#outbound-operation').inputValue();assert.match(actualOperation,/^cfg-[a-f0-9]{32}$/);await page.locator('#outbound-password').fill(input.password);await inspectSecrets();
 assert.equal(await page.locator('#outbound-apply').isEnabled(),true);submitStarted=true;
 result.submission_diagnostics={http_status:null,error_code:'not-allowlisted',json_parse:'not-observed',state_is_configured:false,enabled_is_false:false,assertion_stage:'await-post-response'};
 pending=page.waitForResponse(r=>r.request().method()==='POST'&&r.url()===artifact.origins.mail+'/api/setup/outbound-apply');await page.locator('#outbound-apply').click();response=await pending;
 result.submission_diagnostics.assertion_stage='response-diagnostics';await observeSubmissionResponse(response);
 result.submission_diagnostics.assertion_stage='http-200';assert.equal(response.status(),200);
 result.submission_diagnostics.assertion_stage='response-json';const committed=await response.json();
 result.submission_diagnostics.assertion_stage='state-configured';assert.equal(committed.state,'configured');
 result.submission_diagnostics.assertion_stage='enabled-false';assert.equal(committed.enabled,false);
 result.submission_diagnostics.assertion_stage='ui-saved-password-cleared-button-disabled';
 await page.waitForFunction(()=>document.getElementById('outbound-apply-result').textContent.includes('Configuration saved'));assert.equal(await page.locator('#outbound-password').inputValue(),'');assert.equal(await page.locator('#outbound-apply').isDisabled(),true);
 result.submission_diagnostics.assertion_stage='post-submit-secret-audit-and-single-post';
 await inspectSecrets();assert.equal(audit.authorized_secret_posts,1);record('real_visible_secret_submitted_once_via_Mail_and_configured_without_enable_or_apply');
 result.submission_diagnostics.assertion_stage='saved-draft-readback';
 const after=await api(page,'GET','/api/setup');assert.deepEqual(after.body.state,last);assert.equal(after.body.enabled,false);assert.ok(!JSON.stringify(after.body).includes(input.password));
 result.submission_diagnostics.assertion_stage='original-draft-restore-and-reentry';
 await restoreDraft();await page.goto(artifact.origins.mail+'/',{waitUntil:'domcontentloaded'});await page.goto(artifact.origins.mail+'/setup?lang=en',{waitUntil:'domcontentloaded'});await page.locator('#setup-form').waitFor({state:'visible'});
 result.submission_diagnostics.assertion_stage='reentry-password-and-secret-audit';
 assert.equal(await page.locator('#outbound-password').inputValue(),'');await inspectSecrets();assert.equal(audit.outside_requests,0);assert.equal(audit.forbidden_requests,0);record('Secret_absent_from_responses_URL_preview_storage_console_and_reentry');
 result.submission_diagnostics.assertion_stage='complete';
 result.success=true;result.provider=artifact.provider;result.request_id=input.request_id;result.operation_id=actualOperation;result.host_readback_required=true;
}catch(error){result.failure=error?.code||error?.name||'Error';result.stage=submitStarted?'actual submission or verification':'preparation';try{if(page){const file=path.join(secret,'failure.png');await page.screenshot({path:file,fullPage:true,mask:[page.locator('input,textarea')]});await fs.chmod(file,0o600);}}catch{} }
finally{
 if(page)try{await restoreDraft();}catch{result.success=false;result.draft_restore_failed=true;}
 await Promise.all(responses);result.audit=audit;
 if(browser)try{await browser.close();}catch{result.success=false;result.browser_cleanup_failed=true;}
 await fs.writeFile(path.join(output,'result.json'),JSON.stringify(result,null,2)+'\n',{mode:0o600,flag:'wx'});
 console.log(JSON.stringify(result));
}
if(!result.success)process.exitCode=1;
