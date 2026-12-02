// TEST_CASES: MAILMOD-T-097
// Real Tutorial pages and saved drafts. No installation, configuration apply,
// DNS change, SMTP probe or external service request is authorized by this test.
import assert from 'node:assert/strict';
import crypto from 'node:crypto';
import fs from 'node:fs/promises';
import https from 'node:https';
import path from 'node:path';
import tls from 'node:tls';
import {chromium} from '@playwright/test';

const [adminFile,ordinaryFile,output]=process.argv.slice(2);
assert.ok(adminFile&&ordinaryFile&&output&&process.argv.length===5);
async function privateJSON(file){
 assert.ok(path.isAbsolute(file));assert.equal(await fs.realpath(file),file);
 const stat=await fs.lstat(file),parent=await fs.lstat(path.dirname(file));
 assert.ok(stat.isFile()&&!stat.isSymbolicLink()&&stat.nlink===1&&stat.size<=1024*1024);
 assert.equal(stat.mode&0o777,0o600);assert.equal(parent.mode&0o777,0o700);
 return JSON.parse(await fs.readFile(file,'utf8'));
}
async function actualBrowser(file){
 const value=await privateJSON(file);
 assert.equal(value.schema,'anas.mail-restore-private/v1');
 const proof=await privateJSON(path.join(path.dirname(path.dirname(file)),'result.json'));
 assert.equal(proof.success,true);
 assert.ok(proof.checks.includes('fresh_Go_session_has_current_ready_mailbox'));
 assert.ok(proof.checks.includes('fresh_Roundcube_mailbox_opens_through_actual_passwordless_handoff'));
 assert.ok(Date.now()-Date.parse(value.captured_at)>=-1000&&Date.now()-Date.parse(value.captured_at)<240000);
 for(const [kind,host]of Object.entries({mail:'mail',webmail:'webmail',portal:'portal',iam:'auth'})){
  assert.equal(value.origins[kind],`https://${host}.nan.hlong.wang:10000`);
 }
 assert.ok(['casdoor','llng'].includes(value.provider));
 return value;
}
assert.ok(path.isAbsolute(output));assert.equal(await fs.realpath(path.dirname(output)),path.dirname(output));
await fs.mkdir(output,{mode:0o700});
const secret=path.join(output,'private');await fs.mkdir(secret,{mode:0o700});
const result={schema:'anas.mail-setup-options/v1',test_case:'MAILMOD-T-097',success:false,
 stage:'fixture',checks:[],matrix:[],requirement_failures:[],credential_values_or_hashes_emitted:false,
 script_sha256:crypto.createHash('sha256').update(await fs.readFile(new URL(import.meta.url))).digest('hex'),
 scope:{real_Tutorial_and_PG_drafts:true,actual_runtime_route_change:false,actual_domain_override_verification:false,
  managed_Secret_delivery:false,external_provider_or_public_delivery_verification:false}};
const record=name=>{result.checks.push(name);console.log(JSON.stringify({check:name}));};
const savePrivate=(name,value)=>fs.writeFile(path.join(secret,name),JSON.stringify(value,null,2),{mode:0o600,flag:'wx'});
const stepNames=['inbound','prerequisites','limits','deploy','outbound','verify'];
const canaries=new Set(),audit={outside_page_requests:0,forbidden_requests:0,canary_in_request:false,canary_in_console:false,canary_in_response:false};
const ordinaryDenied=new Set(['/api/setup/worker-install','/api/setup/relay-install','/api/setup/vps-install','/api/setup/outbound-apply']);
let browser,adminPage,ordinaryPage,baseline,lastState,initialState,runtimeStatus,changed=false,adminArtifact,ordinaryArtifact;

function verifiedGet(artifact,pathname){
 return new Promise((resolve,reject)=>{
  const origin=new URL(artifact.origins.mail),leaf=new crypto.X509Certificate(artifact.leaf_pem);
  const request=https.get({hostname:'127.0.0.1',port:10000,path:pathname,servername:origin.hostname,
   headers:{Host:origin.host},ca:artifact.ca_pem,rejectUnauthorized:true,
   checkServerIdentity:(_name,cert)=>{const error=tls.checkServerIdentity(origin.hostname,cert);if(error)return error;
    if(new crypto.X509Certificate(cert.raw).fingerprint256!==leaf.fingerprint256)return new Error('actual fixture TLS identity changed');}},response=>{
   response.resume();resolve(response.statusCode);
  });
  request.on('error',reject);request.setTimeout(10000,()=>request.destroy(new Error('bounded TLS probe timeout')));
 });
}
async function contextFor(artifact,role){
 const context=await browser.newContext({serviceWorkers:'block'});
 const host=new URL(artifact.origins.mail).hostname;
 const cookies=artifact.cookies.filter(value=>value.name==='__Host-anas-mail-session'&&value.domain===host);
 assert.equal(cookies.length,1);assert.ok(cookies[0].secure&&cookies[0].httpOnly&&cookies[0].path==='/');
 await context.addCookies(cookies);
 await context.route('**/*',route=>{
  const request=route.request(),url=new URL(request.url());
  if(url.origin!==artifact.origins.mail||url.username||url.password){audit.outside_page_requests++;return route.abort();}
  const permitted=request.method()==='GET'||request.method()==='PUT'&&url.pathname==='/api/setup'
   ||role==='ordinary'&&request.method()==='POST'&&ordinaryDenied.has(url.pathname);
  if(!permitted){audit.forbidden_requests++;return route.abort();}
  return route.continue();
 });
 context.on('request',request=>{
  const observed=request.url()+'\n'+(request.postData()||'');
  if([...canaries].some(value=>observed.includes(value)))audit.canary_in_request=true;
 });
 context.on('console',message=>{if([...canaries].some(value=>message.text().includes(value)))audit.canary_in_console=true;});
 return context;
}
async function api(page,method,pathname,body){
 const response=await page.evaluate(async({method,pathname,body})=>{
  const reply=await fetch(pathname,{method,cache:'no-store',credentials:'same-origin',redirect:'error',
   signal:AbortSignal.timeout(15000),...(body===undefined?{}:{headers:{'Content-Type':'application/json'},body:JSON.stringify(body)})});
  return {status:reply.status,text:await reply.text()};
 },{method,pathname,body});
 if([...canaries].some(value=>response.text.includes(value)))audit.canary_in_response=true;
 return {status:response.status,body:JSON.parse(response.text)};
}
async function step(name){
 const index=stepNames.indexOf(name);assert.ok(index>=0);
 await adminPage.locator('#steps button').nth(index).click();
 await adminPage.locator(`.wizard-step[data-step="${name}"]`).waitFor({state:'visible'});
 assert.equal(await adminPage.locator('.wizard-step:visible').count(),1);
}
async function openSetup(){
 await adminPage.goto(adminArtifact.origins.mail+'/setup?lang=en',{waitUntil:'domcontentloaded'});
 await adminPage.locator('#setup-form').waitFor({state:'visible'});
 await adminPage.locator('#language').selectOption('en');
 assert.equal(await adminPage.locator('#steps button').count(),6);
 assert.equal(await adminPage.locator('#enable').count(),0);
}
async function assertUnchangedState(){
 const observed=await api(adminPage,'GET','/api/setup');assert.equal(observed.status,200);
 assert.deepEqual(observed.body.state,lastState,'another writer changed the draft during this exclusive test');
 assert.equal(observed.body.enabled,false);assert.equal(observed.body.outbound_status,runtimeStatus);
 return observed.body;
}
async function saveVisible(expected){
 await assertUnchangedState();
 assert.equal(await adminPage.locator('#setup-form').evaluate(form=>form.checkValidity()),true,'visible draft fails ordinary form validation');
 const pending=adminPage.waitForResponse(reply=>reply.request().method()==='PUT'&&reply.url()===adminArtifact.origins.mail+'/api/setup');
 await adminPage.locator('#save').click();
 const response=await pending;assert.equal(response.status(),200);
 const value=await response.json();
 if([...canaries].some(item=>JSON.stringify(value).includes(item)))audit.canary_in_response=true;
 assert.equal(value.state.revision,lastState.revision+1);
 lastState=value.state;changed=true;
 assert.deepEqual(lastState.draft,expected);assert.equal(value.enabled,false);assert.equal(value.outbound_status,runtimeStatus);
 await adminPage.waitForFunction(()=>document.getElementById('status').textContent.includes('Draft saved'));
 return value;
}
function draftFor(inbound,provider){
 const cloud=inbound!=='direct';
 return {inbound,domain:'nan.hlong.wang',source_url:cloud?'https://source.mail-lab.test':'',
  ingress_secret_ref:cloud?'secrets.MAIL_INGRESS':'',notification_url:'',notification_secret_ref:'',
  outbound:provider==='direct'?{provider,host:'',port:0,tls:'',username:'',secret_ref:''}:
   provider==='resend'?{provider,host:'smtp.resend.com',port:587,tls:'starttls',username:'resend',secret_ref:'secrets.MAIL_OUTBOUND_PASSWORDS'}:
   {provider,host:'smtp.mail-lab.test',port:465,tls:'tls',username:'synthetic-smtp-user',secret_ref:'secrets.MAIL_OUTBOUND_PASSWORDS'},
  limits:{additional_mailboxes:2,aliases:10,mailbox_bytes:2147483648,messages_per_minute:30,
   cloud_bytes:cloud?2147483648:0,delivered_days:cloud?7:0},limits_confirmed:true};
}
async function fillDraft(draft){
 await step('inbound');await adminPage.locator('#inbound').selectOption(draft.inbound);
 const inboundGuide=await adminPage.locator('#inbound-guide').innerText();
 const links=await adminPage.locator('#inbound-guide a').evaluateAll(items=>items.map(item=>item.href));
 if(draft.inbound==='worker-r2'){
  for(const text of ['Cloudflare','Worker','R2','subscription','billed','60 seconds'])assert.ok(inboundGuide.includes(text));
  assert.ok(links.includes('https://developers.cloudflare.com/r2/pricing/'));
  assert.ok(links.includes('https://developers.cloudflare.com/r2/get-started/'));
 }else if(draft.inbound==='cloud-relay'){
  for(const text of ['Cloudflare','VPS','25','TLS','persistent disk','charges'])assert.ok(inboundGuide.includes(text));
 }else if(draft.inbound==='vps-direct'){
  for(const text of ['VPS','public IP','25','persistent disk','TLS','backup','recipient authorization','authenticated HTTPS'])assert.ok(inboundGuide.includes(text));
  assert.equal(links.length,0);assert.ok(inboundGuide.includes('depend on your provider'));
 }else{
  for(const text of ['25','MX','TLS','offline','limited time','not guaranteed'])assert.ok(inboundGuide.includes(text));
 }
 if(['worker-r2','cloud-relay'].includes(draft.inbound))assert.ok(links.includes('https://developers.cloudflare.com/email-service/platform/limits/'));
 await step('prerequisites');await adminPage.locator('#domain').fill(draft.domain);
 assert.equal(await adminPage.locator('#cloud-fields').isVisible(),draft.inbound!=='direct');
 if(draft.inbound!=='direct'){
  await adminPage.locator('#source_url').fill(draft.source_url);await adminPage.locator('#ingress_secret_ref').fill(draft.ingress_secret_ref);
 }
 await step('limits');
 for(const name of ['additional_mailboxes','aliases','mailbox_bytes','messages_per_minute'])await adminPage.locator('#'+name).fill(String(draft.limits[name]));
 if(draft.inbound!=='direct'){
  for(const name of ['cloud_bytes','delivered_days'])await adminPage.locator('#'+name).fill(String(draft.limits[name]));
  await adminPage.locator('#notification_url').fill('');await adminPage.locator('#notification_secret_ref').fill('');
  const retention=await adminPage.locator('#retention-guide').innerText();
  for(const text of ['Undelivered','oldest delivered','reject new mail','unlimited offline'])assert.ok(retention.includes(text));
 }else{
  assert.equal(await adminPage.locator('#cloud-limits').isVisible(),false);
  assert.equal(await adminPage.locator('#notification-section').isVisible(),false);
 }
 await adminPage.locator('#limits_confirmed').check();
 return {inbound_guide:inboundGuide,inbound_official_links:links};
}
async function fillCanary(id,stepName,filled){
 const field=adminPage.locator('#'+id);
 if(!await field.isVisible())return;
 const value='anas-t097-'+crypto.randomBytes(20).toString('hex');canaries.add(value);
 await field.fill(value);filled.push({id,step:stepName,value});
}
async function inspectBrowserSecrets(){
 const observed=await adminPage.evaluate(()=>{
  const preview=document.body.cloneNode(true);preview.querySelectorAll('input,textarea,select').forEach(node=>node.remove());
  return {local:JSON.stringify({...localStorage}),session:JSON.stringify({...sessionStorage}),url:location.href,text:preview.textContent};
 });
 for(const value of canaries)assert.ok(!Object.values(observed).some(item=>item.includes(value)),'transient secret entered a persisted or visible surface');
 assert.equal(audit.canary_in_request,false);assert.equal(audit.canary_in_response,false);assert.equal(audit.canary_in_console,false);
}
async function restoreBaseline(){
 if(!baseline||!lastState||!changed)return;
 const current=await assertUnchangedState();
 const restored=await api(adminPage,'PUT','/api/setup',{revision:current.state.revision,draft:baseline.draft});
 assert.equal(restored.status,200);assert.equal(restored.body.state.revision,current.state.revision+1);
 lastState=restored.body.state;assert.deepEqual(lastState.draft,baseline.draft);
 assert.equal(restored.body.enabled,false);assert.equal(restored.body.outbound_status,runtimeStatus);
 changed=false;
}

try{
 adminArtifact=await actualBrowser(adminFile);ordinaryArtifact=await actualBrowser(ordinaryFile);
 assert.equal(adminArtifact.provider,ordinaryArtifact.provider);assert.deepEqual(adminArtifact.origins,ordinaryArtifact.origins);
 const leaf=new crypto.X509Certificate(adminArtifact.leaf_pem);
 assert.equal(new crypto.X509Certificate(ordinaryArtifact.leaf_pem).fingerprint256,leaf.fingerprint256);
 assert.equal(await verifiedGet(adminArtifact,'/healthz'),200);assert.equal(await verifiedGet(ordinaryArtifact,'/healthz'),200);
 result.provider=adminArtifact.provider;record('actual_CA_hostname_leaf_and_fresh_IAM_capture_verified');
 const pin=crypto.createHash('sha256').update(leaf.publicKey.export({type:'spki',format:'der'})).digest('base64');
 browser=await chromium.launch({headless:true,...(process.env.MAIL_FORMAL_CHROME_EXECUTABLE?{executablePath:process.env.MAIL_FORMAL_CHROME_EXECUTABLE}:{}),
  args:['--no-proxy-server','--host-resolver-rules=MAP mail.nan.hlong.wang 127.0.0.1','--ignore-certificate-errors-spki-list='+pin]});
 const adminContext=await contextFor(adminArtifact,'administrator'),ordinaryContext=await contextFor(ordinaryArtifact,'ordinary');
 adminPage=await adminContext.newPage();ordinaryPage=await ordinaryContext.newPage();
 for(const page of [adminPage,ordinaryPage]){page.setDefaultTimeout(15000);page.setDefaultNavigationTimeout(30000);}
 await adminPage.goto(adminArtifact.origins.mail+'/',{waitUntil:'domcontentloaded'});
 await ordinaryPage.goto(ordinaryArtifact.origins.mail+'/',{waitUntil:'domcontentloaded'});
 const adminView=await api(adminPage,'GET','/api/mailboxes'),ordinaryView=await api(ordinaryPage,'GET','/api/mailboxes');
 assert.equal(adminView.status,200);assert.equal(ordinaryView.status,200);
 assert.equal(adminView.body.can_configure,true);assert.equal(ordinaryView.body.can_configure,false);
 assert.notEqual(adminView.body.username,ordinaryView.body.username);
 const ingress=await api(adminPage,'GET','/api/ingress');assert.equal(ingress.status,200);assert.deepEqual(ingress.body.sources,[],'this no-external-request test requires no deployed cloud source');
 const initial=await api(adminPage,'GET','/api/setup');assert.equal(initial.status,200);assert.equal(initial.body.enabled,false);
 initialState=initial.body.state;lastState=initialState;runtimeStatus=initial.body.outbound_status;
 assert.ok(['not-configured','unverified','unknown'].includes(runtimeStatus));
 await savePrivate('initial-setup.json',initial.body);
 baseline=structuredClone(initialState);
 record('two_actual_people_have_distinct_administrator_and_ordinary_permissions');

 result.stage='ordinary configuration denial';
 const denied=[];
 for(const [method,endpoint,body]of [['GET','/api/setup'],['PUT','/api/setup',{revision:initialState.revision,draft:initialState.draft}],
  ...[...ordinaryDenied].map(endpoint=>['POST',endpoint,{}])]){
  const reply=await api(ordinaryPage,method,endpoint,body);assert.equal(reply.status,403);assert.deepEqual(reply.body,{error:'administrator-required'});
  denied.push({method,path:endpoint,status:reply.status});
 }
 const ordinarySetup=await ordinaryPage.goto(ordinaryArtifact.origins.mail+'/setup',{waitUntil:'domcontentloaded'});
 assert.equal(ordinarySetup.status(),403);assert.equal(await ordinaryPage.locator('#setup-form').count(),0);
 await assertUnchangedState();result.ordinary_denials=denied;
 record('ordinary_person_cannot_read_or_change_drafts_credentials_targets_or_configuration_actions');

 result.stage='explicit reversible draft baseline';
 await openSetup();
 assert.deepEqual(await adminPage.locator('#inbound option').evaluateAll(items=>items.map(item=>item.value)),['','direct','worker-r2','cloud-relay','vps-direct']);
 assert.deepEqual(await adminPage.locator('#provider option').evaluateAll(items=>items.map(item=>item.value)),['','direct','resend','smtp']);
 if(initialState.revision===0){
  let expected=initialState.draft;
  if(!await adminPage.locator('#setup-form').evaluate(form=>form.checkValidity())){
   expected=draftFor('direct','direct');await fillDraft(expected);await step('outbound');await adminPage.locator('#provider').selectOption('direct');
  }
  await saveVisible(expected);baseline=structuredClone(lastState);changed=false;
  result.baseline_established_from_revision_zero=true;
  result.initial_draft_values_changed_for_explicit_baseline=JSON.stringify(initialState.draft)!==JSON.stringify(baseline.draft);
 }else{baseline=structuredClone(initialState);result.baseline_established_from_revision_zero=false;}
 await savePrivate('baseline.json',baseline);
 record('baseline_uses_normal_saved_draft_values_without_resetting_revision_or_database_rows');

 result.stage='draft parser boundary';
 const invalidSecret=structuredClone(baseline.draft);invalidSecret.outbound.password='not-a-provider-credential';
 const invalidOverride=structuredClone(baseline.draft);invalidOverride.outbound.by_domain={'nan.hlong.wang':'primary'};
 for(const draft of [invalidSecret,invalidOverride]){
  const reply=await api(adminPage,'PUT','/api/setup',{revision:lastState.revision,draft});
  assert.equal(reply.status,400);assert.deepEqual(reply.body,{error:'invalid-draft'});await assertUnchangedState();
 }
 record('actual_draft_API_rejects_password_and_unsupported_domain_override_fields_without_saving');

 for(const inbound of ['direct','worker-r2','cloud-relay','vps-direct'])for(const provider of ['direct','resend','smtp']){
  result.stage='actual Tutorial '+inbound+' / '+provider;
  await openSetup();await assertUnchangedState();
  const draft=draftFor(inbound,provider),guide=await fillDraft(draft),filled=[];
  await step('deploy');
  const deploymentFields=inbound==='worker-r2'?['worker-deploy-token','worker-routing-token']:
   inbound==='cloud-relay'?['vps-sshkey','vps-tlskey','vps-routing','vps-destination']:
   inbound==='vps-direct'?['vps-sshkey','vps-tlskey','relay-reader','relay-control','relay-notification']:[];
  for(const id of deploymentFields)await fillCanary(id,'deploy',filled);
  if(await adminPage.locator('#worker-installer').isVisible()){
   const note=await adminPage.locator('#worker-note').innerText();assert.ok(note.includes('separate deployment and routing tokens'));
  }
  if(await adminPage.locator('#vps-installer').isVisible()){
   const note=await adminPage.locator('#vps-note').innerText();assert.ok(note.includes('host key independently'));assert.ok(note.includes('restricted bootstrap'));
  }
  await step('outbound');await adminPage.locator('#provider').selectOption(provider);
  if(provider!=='direct'){
   for(const id of ['host','port','username','secret_ref'])await adminPage.locator('#'+id).fill(String(draft.outbound[id]));
   await adminPage.locator('#tls').selectOption(draft.outbound.tls);
   const note=await adminPage.locator('#secret-guide').innerText();
   assert.ok(note.includes('existing ANAS Secret manager'));assert.ok(note.includes('Deployment credentials and daily retrieval credentials must be separate'));
   await fillCanary('outbound-password','outbound',filled);
  }else assert.equal(await adminPage.locator('#smtp-fields').isVisible(),false);
  const outboundGuide=await adminPage.locator('#outbound-guide').innerText();
  const outboundLinks=await adminPage.locator('#outbound-guide a').evaluateAll(items=>items.map(item=>item.href));
  if(provider==='resend'){
   assert.ok(outboundGuide.includes('domain-limited'));assert.ok(outboundGuide.includes('STARTTLS'));
   assert.ok(outboundLinks.includes('https://resend.com/docs/send-with-smtp'));
   assert.ok(outboundLinks.includes('https://resend.com/docs/knowledge-base/account-quotas-and-limits'));
  }else if(provider==='smtp'){
   assert.ok(outboundGuide.includes('Other SMTP plans and limits remain unknown'));
   assert.ok(outboundLinks.includes('https://eusend.dev/docs/smtp'));assert.ok(outboundLinks.includes('https://eusend.dev/pricing'));
  }else for(const text of ['TCP 25','reverse DNS','SPF','DKIM','DMARC','unencrypted','without mandatory certificate verification'])assert.ok(outboundGuide.includes(text));
  assert.ok(outboundGuide.includes('cannot guarantee inbox placement'));
  const defaultOnlyVisible=await adminPage.locator('#outbound-apply-note').isVisible();
  if(defaultOnlyVisible)assert.ok((await adminPage.locator('#outbound-apply-note').innerText()).includes('only saves the default route; existing domain overrides stay unchanged'));
  await inspectBrowserSecrets();const saved=await saveVisible(draft);await inspectBrowserSecrets();
  for(const item of filled)assert.equal(await adminPage.locator('#'+item.id).inputValue(),item.value,'current-page transient input changed unexpectedly');
  await step('verify');
  const quotaText=await adminPage.locator('#quota-guide').innerText();
  const date=quotaText.match(/\b20\d{2}-\d{2}-\d{2}\b/);assert.ok(date);assert.ok(Date.parse(date[0])<=Date.now());
  for(const text of ['shared by the provider account','actual quota and remaining usage are unknown','costs are separate'])assert.ok(quotaText.includes(text));
  const checkText=await adminPage.locator('#checks').innerText();
  const expectedQuota=inbound==='direct'&&provider==='direct'?'not-applicable':'unknown';
  if(saved.checks.account_quota!==expectedQuota){
   result.requirement_failures.push({requirement:'MAILMOD-R-066',inbound,provider,
    observed_account_quota:saved.checks.account_quota,required_account_quota:expectedQuota,
    visible_check_text:checkText.split('\n').find(line=>line.startsWith('Actual account quota:'))||'',
    reason:'Selected external sending account has no observed quota; direct receiving must not mark its account quota inapplicable.'});
  }
  assert.equal(saved.checks.cloud_storage,inbound==='direct'?'not-applicable':'unknown');
  assert.equal(saved.checks.local_delivery,'unknown');assert.equal(saved.enabled,false);
  assert.equal(await adminPage.locator('#enable').count(),0);assert.equal(await adminPage.locator('#verify').isEnabled(),true);
  const stepStates=await adminPage.locator('#steps .state').evaluateAll(items=>items.map(item=>item.dataset.status));
  assert.equal(stepStates.length,6);assert.ok(stepStates.every(value=>['missing','pending','unknown','not-configured','not-applicable'].includes(value)));
  assert.ok((await adminPage.locator('.wizard-step:visible .step-status').innerText()).includes('Status read at'));
  await step('deploy');let clearObserved=false;
  if(filled.length&&await adminPage.locator('#clear-secrets').isVisible()){
   await adminPage.locator('#clear-secrets').click();
   for(const item of filled)assert.equal(await adminPage.locator('#'+item.id).inputValue(),'');
   clearObserved=true;
   for(const item of filled){await step(item.step);await adminPage.locator('#'+item.id).fill(item.value);}
  }
  await inspectBrowserSecrets();
  await adminPage.locator('#back').click();await adminPage.locator('.mailbox').first().waitFor({state:'visible'});
  await adminPage.goBack({waitUntil:'domcontentloaded'});await adminPage.locator('#setup-form').waitFor({state:'visible'});
  for(const item of filled)assert.equal(await adminPage.locator('#'+item.id).inputValue(),'','secret survived actual page leave and re-entry');
  await inspectBrowserSecrets();const reentered=await assertUnchangedState();assert.deepEqual(reentered.state.draft,draft);
  await step('inbound');assert.equal(await adminPage.locator('#inbound').inputValue(),inbound);
  await step('outbound');assert.equal(await adminPage.locator('#provider').inputValue(),provider);
  const matrix={inbound,provider,saved_revision:saved.state.revision,reentered_revision:reentered.state.revision,
   draft_roundtrip:true,enabled:false,actual_runtime_status_unchanged:true,actual_account_quota:saved.checks.account_quota,
   cloud_storage:saved.checks.cloud_storage,source_materials_visible:true,
   official_links:[...guide.inbound_official_links,...outboundLinks],displayed_plan_check_date:date[0],
   actual_provider_quota_not_queried:true,displayed_plan_numbers_not_revalidated:true,
    transient_secret_fields_observed:filled.map(item=>item.id),transient_secret_observed_count:filled.length,
    transient_secret_observation_status:filled.length?'observed':'not_executed',
    explicit_clear_observed:filled.length?clearObserved:null,
    actual_page_leave_clears_observed_fields:filled.length?true:null,
    runtime_action_availability:{worker_install:!!saved.worker_install_available,relay_install:!!saved.relay_install_available,
     vps_install:!!saved.vps_install_available,outbound_configure:!!saved.outbound_configure_available},
    default_only_configuration_note_visible:defaultOnlyVisible};
  result.matrix.push(matrix);await savePrivate('matrix-'+String(result.matrix.length).padStart(2,'0')+'.json',{...matrix,api:saved});
  await restoreBaseline();await savePrivate('restored-baseline-'+String(result.matrix.length).padStart(2,'0')+'.json',lastState);
  record('actual_draft_roundtrip_'+inbound+'_'+provider);
 }
 result.stage='final baseline and request audit';
 await assertUnchangedState();assert.deepEqual(lastState.draft,baseline.draft);
 assert.equal(audit.outside_page_requests,0);assert.equal(audit.forbidden_requests,0);
 await inspectBrowserSecrets();
 result.completed_matrix_count=result.matrix.length;assert.equal(result.completed_matrix_count,12);
 result.request_audit=audit;result.final_revision=lastState.revision;
 result.safety_and_draft_matrix_passed=true;
 result.success=result.requirement_failures.length===0;
 record('all_twelve_drafts_restore_baseline_without_runtime_configuration_or_external_requests');
}catch(error){
 result.failure={stage:result.stage,type:error?.name||'Error'};
 await savePrivate('failure-debug.json',{stage:result.stage,message:String(error?.message||''),stack:String(error?.stack||'')}).catch(()=>{});
 if(adminPage)try{const file=path.join(secret,'failure.png');await adminPage.screenshot({path:file,fullPage:true,mask:[adminPage.locator('input,textarea')]});await fs.chmod(file,0o600);}catch{}
}finally{
 if(baseline&&adminPage){
  try{await restoreBaseline();const current=await assertUnchangedState();assert.deepEqual(current.state.draft,baseline.draft);
   result.baseline_content_restored=true;result.final_revision=current.state.revision;result.revision_not_reset=true;
  }catch(error){result.success=false;result.cleanup_failure={type:error?.name||'Error'};
   await savePrivate('restore-failure.json',{message:String(error?.message||''),stack:String(error?.stack||'')}).catch(()=>{});}
 }
 result.request_audit=audit;
 if(audit.outside_page_requests||audit.forbidden_requests||audit.canary_in_request||audit.canary_in_console||audit.canary_in_response)result.success=false;
 await savePrivate('synthetic-canaries.json',[...canaries]).catch(()=>{});
 await browser?.close();
 await fs.writeFile(path.join(output,'result.json'),JSON.stringify(result,null,2),{mode:0o600,flag:'wx'});
 console.log(JSON.stringify(result));
}
if(!result.success)process.exitCode=1;
