// TEST_CASES: MAILMOD-T-001 MAILMOD-T-002 MAILMOD-T-003 MAILMOD-T-004 MAILMOD-T-005 MAILMOD-T-088 MAILMOD-T-089 MAILMOD-T-092 MAILMOD-T-095
import {chromium} from '@playwright/test';
import fs from 'node:fs/promises';
import path from 'node:path';
import https from 'node:https';
import crypto from 'node:crypto';
import assert from 'node:assert/strict';
// Run against the formally applied isolated stack, never a production directory.
const file=process.env.MAIL_FORMAL_BROWSER_INPUT,root=process.env.MAIL_FORMAL_BROWSER_OUTPUT;
assert.ok(file&&root,'explicit private fixture and output paths required');
assert.ok(path.isAbsolute(file)&&path.isAbsolute(root));
assert.equal((await fs.lstat(path.dirname(file))).mode&0o777,0o700);
await fs.mkdir(root,{recursive:true,mode:0o700});
assert.equal((await fs.lstat(root)).mode&0o777,0o700);
const stat=await fs.lstat(file);assert.ok(stat.isFile()&&!stat.isSymbolicLink());assert.ok(stat.size<=1024*1024);assert.equal(stat.mode&0o777,0o600);
const input=JSON.parse(await fs.readFile(file,'utf8'));
assert.ok(['casdoor','llng'].includes(input.provider));
assert.ok(typeof input.password==='string'&&input.password.length>=8);
assert.ok(typeof input.username==='string'&&input.username.length>0);
for(const key of ['mail_origin','portal_origin','webmail_origin','iam_issuer']){
 const u=new URL(input[key]);assert.equal(u.protocol,'https:');assert.equal(u.port,'10000');assert.ok(u.hostname.endsWith('.mail-lab.test'));
}
assert.ok(process.argv.length<=3&&process.argv.slice(2).every(value=>['--central-logout','--company-directory','--revocation-fault','--setup','--iam-logout','--iam-outage','--management','--management-resume','--directory-evolution','--user-status'].includes(value)));
const scenario=process.argv[2]?.slice(2)||(process.env.MAIL_FORMAL_BROWSER_SCENARIO||'sso');
assert.ok(['sso','central-logout','company-directory','revocation-fault','setup','iam-logout','iam-outage','management','management-resume','directory-evolution','user-status'].includes(scenario));
const result={success:false,provider:input.provider,test_case:{sso:'MAILMOD-T-001','central-logout':'MAILMOD-T-002','company-directory':'MAILMOD-T-003','revocation-fault':'MAILMOD-T-004',setup:'MAILMOD-T-005','iam-logout':'MAILMOD-T-088','iam-outage':'MAILMOD-T-088',management:'MAILMOD-T-089','management-resume':'MAILMOD-T-089','directory-evolution':'MAILMOD-T-092','user-status':'MAILMOD-T-095'}[scenario],checks:[],stage:'TLS',password_posts:0};
const record=name=>{result.checks.push(name);console.log(JSON.stringify({check:name}));};
const redact=value=>String(value).replaceAll(input.password,'[redacted]').replaceAll(encodeURIComponent(input.password),'[redacted]').replace(/https?:\/\/[^\s"')]+/g,'[url]');
function verifiedGet(url){return new Promise((resolve,reject)=>{
 const request=https.get(url,{ca:input.ca_pem,lookup:(name,options,callback)=>options.all?callback(null,[{address:'127.0.0.1',family:4}]):callback(null,'127.0.0.1',4)},response=>{response.resume();resolve(response.statusCode);});
 request.on('error',reject);request.setTimeout(10000,()=>request.destroy(new Error('TLS probe timeout')));
});}
function verifiedRequest(url,{method='GET',headers={},body=''}={}){return new Promise((resolve,reject)=>{
 assert.ok(['mail_origin','portal_origin','webmail_origin','iam_issuer'].some(key=>new URL(input[key]).origin===new URL(url).origin));
 const request=https.request(url,{method,ca:input.ca_pem,headers,lookup:(name,options,callback)=>options.all?callback(null,[{address:'127.0.0.1',family:4}]):callback(null,'127.0.0.1',4)},response=>{
  const chunks=[];let size=0;response.on('data',chunk=>{size+=chunk.length;if(size>1024*1024){response.destroy(new Error('response exceeded fixture bound'));return;}chunks.push(chunk);});
  response.on('end',()=>resolve({status:response.statusCode,location:response.headers.location||'',body:Buffer.concat(chunks).toString('utf8')}));response.on('error',reject);
 });request.on('error',reject);request.setTimeout(10000,()=>request.destroy(new Error('verified request timeout')));request.end(body);
});}
async function waitControl(name,seconds){
 for(let attempt=0;attempt<seconds;attempt++){
  try{const p=path.join(root,name),stat=await fs.lstat(p);assert.ok(stat.isFile()&&!stat.isSymbolicLink()&&stat.size<=65536&&(stat.mode&0o077)===0);return JSON.parse(await fs.readFile(p,'utf8'));}
  catch(error){if(error.code!=='ENOENT')throw error;}await new Promise(resolve=>setTimeout(resolve,1000));
 }throw new Error('owned fixture coordinator timeout: '+name);
}
let browser,page,selectedAddress;
try{
 assert.equal(await verifiedGet(input.mail_origin+'/healthz'),200);record('actual_certificate_chain_and_hostname_verified');
 const pin=crypto.createHash('sha256').update(new crypto.X509Certificate(input.leaf_pem).publicKey.export({type:'spki',format:'der'})).digest('base64');
 browser=await chromium.launch({...(process.env.MAIL_FORMAL_CHROME_EXECUTABLE?{executablePath:process.env.MAIL_FORMAL_CHROME_EXECUTABLE}:{}),headless:true,args:['--no-proxy-server','--host-resolver-rules=MAP *.mail-lab.test 127.0.0.1','--ignore-certificate-errors-spki-list='+pin]});
 const context=await browser.newContext({serviceWorkers:'block'});page=await context.newPage();
 page.setDefaultTimeout(30000);page.setDefaultNavigationTimeout(45000);
 const iamHost=new URL(input.iam_issuer).hostname;let leak=false,codeInWebmailURL=false,badHandoffOrigin=false;let handoffPosts=0;
 context.on('request',request=>{
  const u=new URL(request.url()),body=request.postData()||'';if(request.method()==='POST'&&((u.origin===input.webmail_origin&&u.searchParams.get('_action')?.startsWith('plugin.anas_'))||(u.origin===input.mail_origin&&u.pathname==='/webmail/continue'))){const h=request.headers(),expected=u.origin===input.mail_origin?input.webmail_origin:input.mail_origin;handoffPosts++;if(h.origin!==expected||h.referer!==expected+'/')badHandoffOrigin=true;}
  if(body.includes(input.password)||[...new URLSearchParams(body).values()].includes(input.password)){result.password_posts++;if(u.hostname!==iamHost)leak=true;}
  if(u.origin===input.webmail_origin&&['code','access_token','refresh_token','signature','session_id','mailbox_id','browser_state','start_nonce','nonce'].some(k=>u.searchParams.has(k)))codeInWebmailURL=true;
 });
 result.stage='portal IAM login';
 await page.goto(input.portal_origin+'/login',{waitUntil:'domcontentloaded'});
 const selectors=input.provider==='llng'?['input[name="user"]']:['.login-username-input input','input.login-username-input','form#normal_login input#input','input[name="username"]','input[type="text"]'];
 let user;
 for(let attempt=0;attempt<100&&!user;attempt++){
  for(const selector of selectors){const candidate=page.locator(selector).first();if(await candidate.isVisible().catch(()=>false)){user=candidate;break;}}
  if(!user)await page.waitForTimeout(300);
 }
 assert.ok(user,'Actual IAM login form did not appear');assert.equal(new URL(page.url()).hostname,iamHost);
 await user.fill(input.username);await page.locator('input[type="password"]').first().fill(input.password);
 const loginForm=user.locator('xpath=ancestor::form[1]');
 const submit=loginForm.locator('button[type="submit"],input[type="submit"]').first();await submit.click();
 await page.waitForURL(url=>url.origin===input.portal_origin,{timeout:60000,waitUntil:'domcontentloaded'});
 await page.waitForFunction(async()=>{const r=await fetch('/api/me',{cache:'no-store'});return r.status===200;},undefined,{timeout:30000});
 record('actual_portal_and_directory_IAM_login');const before=result.password_posts;
 result.stage='Go mail SSO';
 await page.waitForFunction(()=>document.body.dataset.page==='home',undefined,{timeout:30000});
 const entry=page.locator('a[href="'+input.mail_origin+'"],a[href="'+input.mail_origin+'/"]').first();
 await entry.waitFor({state:'visible'});
 if(await entry.getAttribute('target')==='_blank') {
  const opened=context.waitForEvent('page');await entry.click();page=await opened;
  page.setDefaultTimeout(30000);page.setDefaultNavigationTimeout(45000);
 } else await entry.click();
 record('actual_portal_application_entry_opens_mail');

 await page.locator('.mailbox').first().waitFor({state:'visible',timeout:60000});
 const view=await page.evaluate(async()=>{const r=await fetch('/api/mailboxes',{cache:'no-store'});return {status:r.status,data:await r.json()};});
 assert.equal(view.status,200);assert.ok(view.data.mailboxes.length>=1);assert.ok(view.data.mailboxes.some(b=>b.status==='ready'));
 assert.equal(result.password_posts,before,'Go required another personnel-password submission');record('existing_IAM_session_opens_Go_without_password');
 if(scenario==='directory-evolution')selectedAddress=view.data.mailboxes.find(box=>box.kind==='primary'&&box.status==='ready')?.address;
 if(scenario==='directory-evolution')assert.ok(selectedAddress,'actual ready primary mailbox is required');
 if(scenario==='management') {
  result.stage='actual protected surfaces and own address management';
  const primary=view.data.mailboxes.find(box=>box.kind==='primary');assert.ok(primary&&primary.status==='ready');assert.equal(primary.address,view.data.mail);
  assert.equal(view.data.username,input.username);assert.ok(view.data.display_name);assert.equal(view.data.public_delivery_status,'unverified');
  assert.equal(await page.locator('#delivery-notice').isVisible(),true);const portalLink=new URL(await page.locator('#portal').getAttribute('href'));assert.equal(portalLink.origin,input.portal_origin);assert.equal(portalLink.hash,'#/account/profile');
  for(const endpoint of ['/api/me','/api/mailboxes','/api/addresses','/api/setup']){const anonymous=await verifiedRequest(input.mail_origin+endpoint);assert.equal(anonymous.status,401,'anonymous protected API was not denied');}
  for(const endpoint of ['/','/addresses']){const anonymous=await verifiedRequest(input.mail_origin+endpoint);assert.equal(anonymous.status,303);assert.equal(anonymous.location,'/login');}
  record('actual_owner_profile_primary_address_and_unverified_public_status_with_anonymous_API_and_page_denial');
  await page.locator('#addresses').click();await page.locator('.mail-management > form.profile-form').waitFor({state:'visible'});
  const getAddresses=()=>page.evaluate(async()=>{const r=await fetch('/api/addresses',{cache:'no-store'});return {status:r.status,data:await r.json()};});
  const initial=await getAddresses();assert.equal(initial.status,200);assert.ok(initial.data.view.pending==null);
  const primaryState=initial.data.view.mailboxes.find(box=>box.kind==='primary');assert.ok(primaryState);
  const negative=await page.evaluate(async({version,box,address})=>{
   const send=async fields=>{const r=await fetch('/api/addresses',{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify(fields)});return {status:r.status,data:await r.json()};};
   return {change:await send({operation_id:crypto.randomUUID(),version,action:'primary.change',mailbox_id:box,address}),extraOwner:await send({operation_id:crypto.randomUUID(),version,action:'alias.add',mailbox_id:box,address,owner:'forged'})};
  },{version:initial.data.view.version,box:primaryState.id,address:primary.address});
  assert.equal(negative.change.status,400);assert.equal(negative.extraOwner.status,400);
  record('actual_address_API_rejects_independent_primary_rewrite_and_browser_owner_field');
  const domain=primary.address.split('@')[1],suffix=crypto.randomBytes(5).toString('hex');
  const alias='acceptance-alias-'+suffix+'@'+domain;selectedAddress='acceptance-box-'+suffix+'@'+domain;
  const primaryCard=page.locator('.mail-management > section.card').filter({has:page.getByRole('heading',{level:3,name:primary.address,exact:true})});
  const primaryRow=primaryCard.locator('.mail-row').filter({hasText:primary.address});assert.equal(await primaryRow.locator('button').count(),0);
  let responsePromise=page.waitForResponse(response=>response.request().method()==='POST'&&new URL(response.url()).pathname==='/api/addresses');
  await primaryCard.locator('form input[name="address"]').fill(alias);await primaryCard.locator('form button[type="submit"]').click();
  let response=await responsePromise;assert.equal(response.status(),200);assert.equal((await response.json()).directory,'saved');
  await page.locator('.mail-management > section.card').filter({has:page.getByRole('heading',{level:3,name:primary.address,exact:true})}).getByText(alias,{exact:true}).waitFor({state:'visible'});
  record('actual_own_alias_created_through_visible_management_form_primary_remains_readonly');
  responsePromise=page.waitForResponse(response=>response.request().method()==='POST'&&new URL(response.url()).pathname==='/api/addresses');
  const form=page.locator('.mail-management > form.profile-form');await form.locator('input[name="address"]').fill(selectedAddress);await form.locator('button[type="submit"]').click();
  response=await responsePromise;assert.equal(response.status(),200);assert.equal((await response.json()).directory,'saved');
  await page.getByRole('heading',{level:3,name:selectedAddress,exact:true}).waitFor({state:'visible'});
  await page.locator('#home').click();await page.locator('.mailbox').first().waitFor({state:'visible'});
  await page.waitForFunction(async address=>{const r=await fetch('/api/mailboxes',{cache:'no-store'});if(r.status!==200)return false;const d=await r.json();return d.mailboxes.some(box=>box.kind==='additional'&&box.address===address&&box.status==='ready');},selectedAddress,{timeout:90000});
  view.data=await page.evaluate(async()=>await (await fetch('/api/mailboxes',{cache:'no-store'})).json());
  assert.equal(view.data.mailboxes.find(box=>box.kind==='primary').id,primary.id);assert.equal(view.data.mail,primary.address);
  const added=view.data.mailboxes.find(box=>box.address===selectedAddress);assert.ok(added&&added.kind==='additional');
  await fs.writeFile(path.join(root,'management-fixture.json'),JSON.stringify({owner:initial.data.owner,primary_mailbox:primary.id,additional_mailbox:added.id,additional_address:selectedAddress,alias}),{mode:0o600,flag:'wx'});
  await page.reload({waitUntil:'domcontentloaded'});await page.locator('.mailbox').filter({hasText:selectedAddress}).waitFor({state:'visible'});
  record('actual_additional_mailbox_created_and_AD_to_PG_DMS_projection_ready_without_replacing_primary');
 }
 if(scenario==='management-resume') {
  result.stage='actual existing additional mailbox pending recovery';
  const fixture=input.management_existing;assert.ok(fixture&&/^[a-f0-9-]{36}$/.test(fixture.additional_mailbox));
  const primary=view.data.mailboxes.find(box=>box.kind==='primary'),additional=view.data.mailboxes.find(box=>box.id===fixture.additional_mailbox);
  assert.ok(primary&&primary.id===fixture.primary_mailbox);assert.ok(additional&&additional.kind==='additional'&&additional.address===fixture.additional_address);
  selectedAddress=additional.address;
  await fs.writeFile(path.join(root,'dms-pause-request.json'),JSON.stringify({provider:input.provider}),{mode:0o600,flag:'wx'});
  const paused=await waitControl('dms-paused.json',180);assert.equal(paused.provider,input.provider);assert.equal(paused.paused,true);
  // Establish a new authoritative version while the actual downstream is
  // paused, so a transient older projection cannot satisfy the recovery test.
  await page.locator('#addresses').click();await page.locator('.mail-management > form.profile-form').waitFor({state:'visible'});
  const additionalCard=page.locator('.mail-management > section.card').filter({has:page.getByRole('heading',{level:3,name:selectedAddress,exact:true})});
  const recoveryAlias='acceptance-recovery-'+crypto.randomBytes(5).toString('hex')+'@nan.hlong.wang';
  const changed=page.waitForResponse(response=>response.request().method()==='POST'&&new URL(response.url()).pathname==='/api/addresses');
  await additionalCard.locator('form input[name="address"]').fill(recoveryAlias);await additionalCard.locator('form button[type="submit"]').click();
  const changedReply=await changed;assert.equal(changedReply.status(),200);assert.equal((await changedReply.json()).directory,'saved');
  await fs.writeFile(path.join(root,'recovery-address-fixture.json'),JSON.stringify({mailbox_id:additional.id,alias:recoveryAlias}),{mode:0o600,flag:'wx'});
  await page.locator('#home').click();
  await page.waitForFunction(async id=>{const response=await fetch('/api/mailboxes',{cache:'no-store'});if(response.status!==200)return false;return (await response.json()).mailboxes.some(box=>box.id===id&&box.status==='pending');},additional.id,{timeout:90000});
  await page.reload({waitUntil:'domcontentloaded'});const card=page.locator('.mailbox').filter({hasText:selectedAddress});
  await card.locator('.state[data-status="pending"]').waitFor({state:'visible'});assert.equal(await card.getByRole('button').isDisabled(),true);
  await fs.writeFile(path.join(root,'pending-page-private.json'),JSON.stringify(await page.evaluate(async()=>({response:await(await fetch('/api/mailboxes',{cache:'no-store'})).json(),cards:[...document.querySelectorAll('.mailbox')].map(card=>({text:card.textContent,disabled:card.querySelector('button').disabled}))}))),{mode:0o600,flag:'wx'});
  record('actual_DMS_unavailability_renders_existing_additional_mailbox_pending_and_closed');
  await fs.writeFile(path.join(root,'dms-resume-request.json'),JSON.stringify({provider:input.provider}),{mode:0o600,flag:'wx'});
  const restored=await waitControl('dms-restored.json',180);assert.equal(restored.provider,input.provider);assert.equal(restored.healthy,true);
  await card.locator('.state[data-status="ready"]').waitFor({state:'visible',timeout:90000});assert.equal(await card.getByRole('button').isEnabled(),true);
  record('actual_pending_mailbox_recovers_and_enables_in_same_page_without_reload_or_forced_click');
 }
 if(scenario==='setup') {
  result.stage='actual administrator Tutorial draft';assert.equal(view.data.can_configure,true);
  const initial=await page.evaluate(async()=>{const r=await fetch('/api/setup',{cache:'no-store'});return {status:r.status,data:await r.json()};});assert.equal(initial.status,200);assert.equal(initial.data.enabled,false);
  await page.locator('#setup').click();await page.locator('#setup-form').waitFor({state:'visible'});await page.locator('#language').selectOption('zh-CN');
  const setupStep=async name=>{const index=['inbound','prerequisites','limits','deploy','outbound','verify'].indexOf(name);assert.ok(index>=0);await page.locator('#steps button').nth(index).click();await page.locator('.wizard-step[data-step="'+name+'"]').waitFor({state:'visible'});assert.equal(await page.locator('.wizard-step:visible').count(),1);};
  await setupStep('inbound');await page.locator('#inbound').selectOption('worker-r2');
  await setupStep('prerequisites');await page.locator('#domain').fill(view.data.mailboxes[0].address.split('@')[1]);await page.locator('#source_url').fill('https://source.mail-lab.test');await page.locator('#ingress_secret_ref').fill('secrets.MAIL_INGRESS');
  await setupStep('limits');
  for(const [id,value]of Object.entries({additional_mailboxes:2,aliases:10,mailbox_bytes:2147483648,messages_per_minute:30,cloud_bytes:2147483648,delivered_days:7}))await page.locator('#'+id).fill(String(value));await page.locator('#limits_confirmed').check();
  await setupStep('outbound');await page.locator('#provider').selectOption('direct');
  await page.locator('#save').click();await page.waitForFunction(()=>document.getElementById('status').textContent.includes('草稿已保存'));
  const saved=await page.evaluate(async()=>{const r=await fetch('/api/setup',{cache:'no-store'});return {status:r.status,data:await r.json()};});assert.equal(saved.status,200);assert.equal(saved.data.state.revision,initial.data.state.revision+1);assert.equal(saved.data.enabled,false);assert.equal(saved.data.checks.local_delivery,'unknown');assert.equal(saved.data.checks.account_quota,'unknown');
  assert.equal(await page.locator('#enable').count(),0);record('actual_PG_draft_saved_without_claiming_cloud_enablement');
  result.stage='actual administrator saved-draft verification';
  await setupStep('verify');
  const observed=page.waitForResponse(response=>response.request().method()==='POST'&&response.url()===input.mail_origin+'/api/setup/verify');
  await page.locator('#verify').click();const observedReply=await observed;assert.equal(observedReply.status(),200);
  const verification=await observedReply.json();assert.equal(verification.revision,saved.data.state.revision);assert.equal(verification.enabled,false);assert.equal(verification.can_enable,false);assert.ok(Number.isFinite(Date.parse(verification.checked_at)));
  assert.ok(verification.checks.some(check=>check.id==='draft'&&check.state==='passed'));
  assert.ok(verification.checks.some(check=>check.id==='inbound_configuration'&&check.reason==='source-not-configured'));
  assert.ok(verification.checks.some(check=>check.id==='outbound_configuration'&&check.reason==='outbound-not-configured'));
  assert.ok(verification.checks.some(check=>check.layer==='end-to-end'&&check.required&&check.state!=='passed'));
  assert.ok(verification.checks.every(check=>check.reason&&check.action&&Number.isFinite(Date.parse(check.checked_at))));
  await page.waitForFunction(()=>document.getElementById('verification-status').textContent.includes('启用仍被阻塞'));
  assert.ok((await page.locator('#verification-checks').innerText()).includes('没有与草稿匹配的有效来源'));
  const unchanged=await page.evaluate(async()=>{const response=await fetch('/api/setup',{cache:'no-store'});return (await response.json()).state;});assert.deepEqual(unchanged,saved.data.state);
  record('actual_saved_revision_runtime_and_DNS_verification_leaves_draft_unchanged_and_enablement_blocked');
  // Advance the actual saved revision through the ordinary administrator API
  // without changing its values, then verify that the prior positive revision
  // is refused. Revision zero denotes an unsaved draft and is not this case.
  const revised=await page.evaluate(async state=>{const response=await fetch('/api/setup',{method:'PUT',headers:{'Content-Type':'application/json'},body:JSON.stringify({revision:state.revision,draft:state.draft})});return {status:response.status,data:await response.json()};},saved.data.state);assert.equal(revised.status,200);assert.equal(revised.data.state.revision,saved.data.state.revision+1);assert.deepEqual(revised.data.state.draft,saved.data.state.draft);
  const staleVerification=await page.evaluate(async revision=>{const response=await fetch('/api/setup/verify',{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify({revision})});return {status:response.status,body:await response.json()};},saved.data.state.revision);
  assert.equal(staleVerification.status,409);assert.equal(staleVerification.body.error,'draft-changed');
  // The ordinary browser cannot forge Origin. Use the same verified CA/SNI
  // transport as the TLS probe with the actual private browser session held
  // only in memory; never relax certificate verification for this negative.
  const cookie=(await context.cookies(input.mail_origin)).map(value=>value.name+'='+value.value).join('; ');
  const wrongOrigin=await new Promise((resolve,reject)=>{
   const payload=JSON.stringify({revision:revised.data.state.revision});
   const request=https.request(input.mail_origin+'/api/setup/verify',{method:'POST',ca:input.ca_pem,headers:{Cookie:cookie,Origin:'https://foreign.invalid','Content-Type':'application/json','Content-Length':Buffer.byteLength(payload)},lookup:(name,options,callback)=>options.all?callback(null,[{address:'127.0.0.1',family:4}]):callback(null,'127.0.0.1',4)},response=>{response.resume();resolve(response.statusCode);});
   request.on('error',reject);request.setTimeout(10000,()=>request.destroy(new Error('verified Origin guard timeout')));request.end(payload);
  });assert.equal(wrongOrigin,403);record('actual_verification_rejects_stale_revision_and_foreign_origin');
  await page.screenshot({path:path.join(root,'setup-verification.png'),fullPage:true});
  await setupStep('prerequisites');await page.locator('#domain').fill('unsaved-change.example.test');
  assert.equal(await page.locator('#verification-checks article').count(),0);assert.equal(await page.locator('#verify').isEnabled(),false);record('editing_draft_discards_verified_observations');
  await page.reload({waitUntil:'domcontentloaded'});await page.locator('#setup-form').waitFor({state:'visible'});assert.equal(await page.locator('#ingress_secret_ref').inputValue(),'secrets.MAIL_INGRESS');assert.equal(await page.locator('#aliases').inputValue(),'10');
  assert.equal(await page.locator('#domain').inputValue(),saved.data.state.draft.domain);assert.equal(await page.locator('#verification-checks article').count(),0);record('reload_restores_draft_without_restoring_verification_approval');
  const checks=await page.evaluate(async({state})=>{const send=async body=>{const r=await fetch('/api/setup',{method:'PUT',headers:{'Content-Type':'application/json'},body:JSON.stringify(body)});return {status:r.status,text:await r.text()};};return {stale:await send({revision:state.revision-1,draft:state.draft}),secret:await send({revision:state.revision,draft:{...state.draft,password:'not-a-real-secret'}}),storage:JSON.stringify({...localStorage,...sessionStorage})};},{state:revised.data.state});
  assert.equal(checks.stale.status,409);assert.equal(checks.secret.status,400);assert.ok(!checks.secret.text.includes('not-a-real-secret'));assert.equal(checks.storage,'{}');record('reentered_draft_stale_version_and_secret_fields_rejected');
  await page.screenshot({path:path.join(root,'setup-draft.png'),fullPage:true});
  await page.goto(input.mail_origin+'/',{waitUntil:'domcontentloaded'});await page.locator('.mailbox').first().waitFor({state:'visible'});
 }
 const ready=selectedAddress?page.locator('.mailbox').filter({hasText:selectedAddress}):page.locator('.mailbox').filter({has:page.locator('button:not(:disabled)')}).first();await ready.getByRole('button').click();
 result.stage='Roundcube handoff';await page.locator('#messagelist, #messagelist-content').first().waitFor({state:'visible',timeout:45000});
 assert.equal(new URL(page.url()).origin,input.webmail_origin);assert.equal(result.password_posts,before);assert.ok(!leak);assert.ok(!codeInWebmailURL);assert.equal(handoffPosts,3);assert.ok(!badHandoffOrigin,'cross-origin handoff lost its trusted Origin or disclosed a referrer path');assert.equal(result.password_posts,1);
 record('actual_Roundcube_handoff_without_personnel_password');record('handoff_codes_not_in_webmail_URL');record('three_navigation_POSTs_preserve_trusted_origin_without_referrer_path');
 await page.screenshot({path:path.join(root,'sso-mailbox.png'),fullPage:true});
 if(scenario==='management'||scenario==='management-resume') {
  const back=page.locator('a[href="'+input.mail_origin+'/"]').filter({hasText:selectedAddress}).first();await back.waitFor({state:'visible'});await back.click();
  await page.locator('.mailbox').filter({hasText:selectedAddress}).waitFor({state:'visible'});
  record('actual_new_independent_mailbox_opens_Roundcube_and_visible_management_return_works');
 }
 if(scenario==='user-status') {
  result.stage='ordinary user actual delivery status and dependency failure';assert.equal(view.data.can_configure,false);assert.equal(view.data.public_delivery_status,'unverified');
  const forbidden=input.privacy_forbidden_addresses;assert.ok(Array.isArray(forbidden)&&forbidden.length>=2&&forbidden.every(value=>/^[a-z0-9._+-]+@nan\.hlong\.wang$/.test(value)));
  const privateAbsent=value=>{const text=JSON.stringify(value);for(const address of forbidden)assert.ok(!text.includes(address),'ordinary user saw another person mailbox');for(const field of ['mailstore.nan.hlong.wang','postgres://','pgsql://','bind_password','ServiceToken','MAIL_DB_PASSWORD','install.sock'])assert.ok(!text.includes(field),'ordinary state exposed an internal binding');};
  await page.locator('.anas-mail-status').waitFor({state:'visible'});privateAbsent(await page.locator('.anas-mail-status').innerText());
  assert.equal(await page.locator('.anas-mail-status a').getAttribute('href'),input.mail_origin+'/');
  record('actual_ordinary_Roundcube_inbox_shows_coarse_delivery_notice_and_management_link');
  await page.goto(input.mail_origin+'/',{waitUntil:'domcontentloaded'});await page.locator('.mailbox').first().waitFor({state:'visible'});await page.locator('#language').selectOption('zh-CN');
  assert.equal(await page.locator('#setup').isVisible(),false);assert.ok((await page.locator('#delivery-notice').innerText()).includes('请联系管理员'));
  const setup=await page.evaluate(async()=>{const response=await fetch('/api/setup',{cache:'no-store'});return {status:response.status,body:await response.text()};});assert.equal(setup.status,403);privateAbsent(setup.body);
  privateAbsent(view.data);assert.equal(view.data.outbound_status,'not-configured');record('actual_ordinary_user_sees_local_and_unverified_public_state_without_administrator_controls_or_private_bindings');
  await fs.writeFile(path.join(root,'dms-pause-request.json'),JSON.stringify({provider:input.provider}),{mode:0o600,flag:'wx'});
  const paused=await waitControl('dms-paused.json',180);assert.equal(paused.provider,input.provider);assert.equal(paused.paused,true);
  await page.reload({waitUntil:'domcontentloaded'});await page.waitForFunction(()=>document.getElementById('delivery-notice').textContent.includes('无法读取发信服务状态'),undefined,{timeout:60000});
  const unknown=await page.evaluate(async()=>{const response=await fetch('/api/mailboxes',{cache:'no-store'});return {status:response.status,body:await response.json()};});assert.equal(unknown.status,200);assert.equal(unknown.body.outbound_status,'unknown');assert.equal(unknown.body.public_delivery_status,'unverified');privateAbsent(unknown.body);
  assert.ok((await page.locator('#delivery-notice').innerText()).includes('请联系管理员'));record('actual_DMS_failure_shows_unknown_to_ordinary_user_and_never_claims_public_delivery_ready');
  await fs.writeFile(path.join(root,'dms-resume-request.json'),JSON.stringify({provider:input.provider}),{mode:0o600,flag:'wx'});
  const restored=await waitControl('dms-restored.json',180);assert.equal(restored.provider,input.provider);assert.equal(restored.healthy,true);
  await page.reload({waitUntil:'domcontentloaded'});await page.waitForFunction(()=>document.getElementById('delivery-notice').textContent.includes('外部发信服务未配置'),undefined,{timeout:60000});
  const after=await page.evaluate(async()=>await(await fetch('/api/mailboxes',{cache:'no-store'})).json());assert.equal(after.outbound_status,'not-configured');assert.equal(after.public_delivery_status,'unverified');privateAbsent(after);
  record('actual_dependency_recovery_returns_to_unconfigured_status_without_inventing_public_delivery_proof');
 }
 if(scenario==='iam-logout'||scenario==='iam-outage') {
  result.stage='independent IAM logout or actual IAM outage';
  const authenticatedRC=body=>{
   const match=body.match(/"user_id"\s*:\s*("[^"\\]{1,256}"|[1-9][0-9]*)/);if(!match)return false;
   const user=JSON.parse(match[1]);return (typeof user==='string'&&user.length>0&&user!=='0'||Number.isSafeInteger(user)&&user>0)
    && /"task"\s*:\s*"mail"/.test(body)&&/\bid=["'](?:messagelist|messagelist-content)["']/.test(body);
  };
  const goCookies=await context.cookies(input.mail_origin),rcCookies=await context.cookies(input.webmail_origin);
  assert.ok(goCookies.some(cookie=>cookie.name==='__Host-anas-mail-session'));assert.ok(rcCookies.some(cookie=>cookie.name==='__Host-anas-webmail'));
  const goCookie=goCookies.map(cookie=>cookie.name+'='+cookie.value).join('; '),rcCookie=rcCookies.map(cookie=>cookie.name+'='+cookie.value).join('; ');
  const originalMe=await verifiedRequest(input.mail_origin+'/api/me',{headers:{Cookie:goCookie}});assert.equal(originalMe.status,200);
  const rcControl=await verifiedRequest(input.webmail_origin+'/?_task=mail',{headers:{Cookie:rcCookie}});
  await fs.writeFile(path.join(root,'private-prelogout-response.json'),JSON.stringify(rcControl),{mode:0o600,flag:'wx'});
  assert.equal(rcControl.status,200);assert.ok(authenticatedRC(rcControl.body),'old Roundcube Cookie was not authenticated before logout');
  // A fresh browser context performs another real IAM login for the same
  // person. No Cookie, IAM grant or Roundcube state is copied between them.
  const independent=await browser.newContext({serviceWorkers:'block'}),independentPage=await independent.newPage();
  independentPage.setDefaultTimeout(30000);independentPage.setDefaultNavigationTimeout(45000);
  let independentPasswordPosts=0,independentPasswordLeak=false;
  independent.on('request',request=>{const body=request.postData()||'';if(body.includes(input.password)||[...new URLSearchParams(body).values()].includes(input.password)){independentPasswordPosts++;if(new URL(request.url()).hostname!==iamHost)independentPasswordLeak=true;}});
  await independentPage.goto(input.mail_origin+'/login',{waitUntil:'domcontentloaded'});
  let independentUser;
  for(let attempt=0;attempt<100&&!independentUser;attempt++){
   for(const selector of selectors){const candidate=independentPage.locator(selector).first();if(await candidate.isVisible().catch(()=>false)){independentUser=candidate;break;}}
   if(!independentUser)await independentPage.waitForTimeout(300);
  }
  assert.ok(independentUser,'independent context did not require actual IAM authentication');assert.equal(new URL(independentPage.url()).hostname,iamHost);
  await independentUser.fill(input.username);await independentPage.locator('input[type="password"]').first().fill(input.password);
  await independentUser.locator('xpath=ancestor::form[1]').locator('button[type="submit"],input[type="submit"]').first().click();
  await independentPage.waitForURL(url=>url.origin===input.mail_origin,{timeout:60000,waitUntil:'domcontentloaded'});
  await independentPage.locator('.mailbox').first().waitFor({state:'visible',timeout:60000});
  await independentPage.locator('.mailbox').filter({hasText:view.data.mailboxes.find(box=>box.kind==='primary').address}).locator('button').first().click();
  await independentPage.waitForURL(url=>url.origin===input.webmail_origin,{timeout:45000,waitUntil:'domcontentloaded'});
  await independentPage.waitForFunction(()=>!!window.rcmail?.env?.user_id&&!window.rcmail.busy,undefined,{timeout:30000});
  assert.equal(independentPasswordPosts,1);assert.ok(!independentPasswordLeak,'independent login exposed a personnel password outside IAM');
  const independentGoCookies=await independent.cookies(input.mail_origin),independentRCCookies=await independent.cookies(input.webmail_origin);
  const independentGoSecret=independentGoCookies.find(cookie=>cookie.name==='__Host-anas-mail-session');assert.ok(independentGoSecret);
  assert.ok(independentGoSecret.value!==goCookies.find(cookie=>cookie.name==='__Host-anas-mail-session').value,'independent login reused original Go session');
  assert.ok(independentRCCookies.some(cookie=>cookie.name==='__Host-anas-webmail'));
  const independentGoCookie=independentGoCookies.map(cookie=>cookie.name+'='+cookie.value).join('; '),independentRCCookie=independentRCCookies.map(cookie=>cookie.name+'='+cookie.value).join('; ');
  const checkIndependent=async()=>{
   const me=await verifiedRequest(input.mail_origin+'/api/me',{headers:{Cookie:independentGoCookie}});assert.equal(me.status,200,'unaffected independent Go login lost access');
   assert.ok(JSON.parse(me.body).anchor===JSON.parse(originalMe.body).anchor,'independent login belongs to a different person');
   const rc=await verifiedRequest(input.webmail_origin+'/?_task=mail',{headers:{Cookie:independentRCCookie}});assert.equal(rc.status,200,'unaffected independent Roundcube login lost access');
   assert.ok(authenticatedRC(rc.body),'independent Roundcube cookie was not authenticated');
  };
  await checkIndependent();record('same_person_independent_real_IAM_and_Roundcube_login_has_distinct_Go_session');
  let moduleLogoutRequests=0;
  const observe=request=>{const u=new URL(request.url());if(u.origin===input.mail_origin&&['/api/session/logout','/api/session/revoke','/webmail/logout-continue'].includes(u.pathname))moduleLogoutRequests++;};context.on('request',observe);
  if(scenario==='iam-logout') {
   const native=new URL(input.iam_issuer).origin+(input.provider==='llng'?'/?logout=1':'/api/logout');
   await page.goto(native,{waitUntil:'domcontentloaded'});assert.equal(moduleLogoutRequests,0,'IAM-originated case called a Mail logout endpoint');
   record('native_IAM_logout_requested_without_any_Mail_logout_request');
  } else {
   await fs.writeFile(path.join(root,'iam-pause-request.json'),JSON.stringify({provider:input.provider}),{mode:0o600,flag:'wx'});
   const paused=await waitControl('iam-paused.json',180);assert.equal(paused.provider,input.provider);assert.equal(paused.paused,true);
   // The real IAM service is paused by the isolated owner, not intercepted in
   // the browser. The authenticated Mail action must still commit locally.
   const out=await verifiedRequest(input.mail_origin+'/api/session/logout',{method:'POST',headers:{Cookie:goCookie,Origin:input.mail_origin}});
   assert.equal(out.status,200);assert.equal(JSON.parse(out.body).local,'revoked');
   record('actual_Mail_logout_commits_while_real_IAM_service_is_unavailable');
  }
  let denied=false;
  for(let attempt=0;attempt<60;attempt++){const old=await verifiedRequest(input.mail_origin+'/api/me',{headers:{Cookie:goCookie}});if(old.status===401){denied=true;break;}assert.equal(old.status,200,'authorization dependency failed instead of proving logout');await page.waitForTimeout(500);}
  assert.ok(denied,'old Go cookie survived actual IAM logout');
  let rcDenied=false;
  for(let attempt=0;attempt<60;attempt++){
   const old=await verifiedRequest(input.webmail_origin+'/?_task=mail',{headers:{Cookie:rcCookie}});
   if(old.status===401){rcDenied=true;break;}
   if([302,303].includes(old.status)&&old.location){const to=new URL(old.location,input.webmail_origin);if([input.mail_origin,new URL(input.iam_issuer).origin].includes(to.origin)){rcDenied=true;break;}}
   assert.ok([200,302,303].includes(old.status),'Roundcube dependency failed instead of proving logout');await page.waitForTimeout(500);
  }
  assert.ok(rcDenied,'old Roundcube cookie still opens protected mail');
   record('old_Go_and_Roundcube_cookies_denied_by_actual_logout_with_healthy_Mail_dependencies');
   await checkIndependent();record('same_person_other_independent_Go_and_Roundcube_login_remains_authenticated');
  context.off('request',observe);
  if(scenario==='iam-outage') {
   await fs.writeFile(path.join(root,'iam-resume-request.json'),JSON.stringify({provider:input.provider}),{mode:0o600,flag:'wx'});
   const restored=await waitControl('iam-restored.json',180);assert.equal(restored.provider,input.provider);assert.equal(restored.healthy,true);
    assert.equal((await verifiedRequest(input.mail_origin+'/api/me',{headers:{Cookie:goCookie}})).status,401);
    await checkIndependent();
   record('old_local_login_does_not_revive_when_IAM_recovers');
  } else {
   await page.goto(input.mail_origin+'/login',{waitUntil:'domcontentloaded'});await page.locator('input[type="password"]').first().waitFor({state:'visible'});assert.equal(new URL(page.url()).hostname,iamHost);
    record('new_Mail_login_requires_fresh_IAM_authentication_after_IAM_originated_logout');
   }
   await independent.close();
 }
 if(scenario==='company-directory') {
  result.stage='Roundcube company directory';
  await page.goto(input.webmail_origin+'/?_task=addressbook',{waitUntil:'domcontentloaded'});
  await page.waitForFunction(()=>!!window.rcmail?.env?.address_sources&&!window.rcmail.busy);
  const sources=await page.evaluate(()=>Object.fromEntries(Object.entries(window.rcmail.env.address_sources).map(([id,s])=>[id,{readonly:s.readonly,autocomplete:s.autocomplete}])));
  assert.ok(sources.anas_company?.readonly);assert.ok(sources.anas_company.autocomplete);
  assert.ok(Object.entries(sources).some(([id,s])=>id!=='anas_company'&&!s.readonly));
  record('company_source_is_readonly_and_private_source_remains_separate');
  const companyReply=page.waitForResponse(response=>{const u=new URL(response.url());return u.origin===input.webmail_origin&&u.searchParams.get('_action')==='list'&&u.searchParams.get('_source')==='anas_company';});
  const [companyResponse]=await Promise.all([companyReply,page.locator('#directorylist a[rel="anas_company"]').click()]);assert.equal(companyResponse.status(),200);
  await page.waitForFunction(()=>window.rcmail?.env?.source==='anas_company'&&!window.rcmail.busy);
  await page.waitForFunction(()=>document.querySelectorAll('#contacts-table tbody tr').length>0);
  result.company_contacts=await page.locator('#contacts-table tbody tr').count();
  record('actual_AD_company_contacts_visible_in_Roundcube');
  const mailGroup=page.locator('#directorylist a[rel^="anas_company:"]').filter({hasText:'APP_mail'}).first();
  const groupID=(await mailGroup.getAttribute('rel')).slice('anas_company:'.length);
  assert.match(groupID,/^[a-f0-9-]{36}$/);
  const groupReply=page.waitForResponse(response=>{
   const request=response.request(),u=new URL(response.url());
   return u.origin===input.webmail_origin&&['xhr','fetch'].includes(request.resourceType())&&[...u.searchParams.values(),...new URLSearchParams(request.postData()||'').values()].includes(groupID);
  });
  const [groupResponse]=await Promise.all([groupReply,mailGroup.click()]);assert.equal(groupResponse.status(),200);
  await page.waitForFunction(()=>window.rcmail&&!window.rcmail.busy);
  await page.waitForFunction(()=>document.querySelectorAll('#contacts-table tbody tr').length>0);
  record('actual_AD_mail_group_contacts_visible_in_Roundcube');
  await page.screenshot({path:path.join(root,'company-directory.png'),fullPage:true});
 }
 if(scenario==='directory-evolution') {
  result.stage='formal company directory privacy and authoritative changes';
  const proof=input.directory_proof;assert.ok(proof&&proof.schema==='anas.mail-directory-proof/v1');
  assert.ok(Array.isArray(proof.public_emails)&&proof.public_emails.length>=3&&proof.public_emails.every(value=>/^[a-z0-9._+-]+@nan\.hlong\.wang$/.test(value)));
  assert.ok(Array.isArray(proof.private_addresses)&&proof.private_addresses.length>=2);assert.ok(proof.private_addresses.every(value=>/^[a-z0-9._+-]+@nan\.hlong\.wang$/.test(value)));
  assert.match(proof.other_anchor,/^[a-f0-9-]{36}$/);assert.ok(proof.public_emails.includes(proof.changed_person_email));
  const additional=view.data.mailboxes.find(box=>box.kind==='additional'&&box.status==='ready');assert.ok(additional,'actual independently created additional mailbox is required');
  const publicSet=[...proof.public_emails].sort();
  const emails=body=>[...new Set((body.match(/[a-zA-Z0-9._%+-]+@[a-zA-Z0-9.-]+\.[a-zA-Z]{2,}/g)||[]).map(value=>value.toLowerCase()))].sort();
  const assertPrivateAbsent=body=>{for(const address of proof.private_addresses)assert.ok(!body.toLowerCase().includes(address.toLowerCase()),'company response disclosed a private alias or independent mailbox');assert.ok(!body.includes('mailboxes.anas.invalid'),'company response disclosed an internal login');};
  const openCompany=async()=>{
   await page.goto(input.webmail_origin+'/?_task=addressbook&_source=anas_company',{waitUntil:'domcontentloaded'});
   await page.waitForFunction(()=>!!window.rcmail?.env?.request_token&&!!window.rcmail?.env?.address_sources?.anas_company&&!window.rcmail.busy);
   const sources=await page.evaluate(()=>Object.fromEntries(Object.entries(window.rcmail.env.address_sources).map(([id,value])=>[id,{readonly:value.readonly,autocomplete:value.autocomplete}])));
   assert.ok(sources.anas_company.readonly&&sources.anas_company.autocomplete);assert.ok(Object.entries(sources).some(([id,value])=>id!=='anas_company'&&!value.readonly));
  };
   const rcQuery=async fields=>{
    const response=await page.evaluate(async fields=>{const token=window.rcmail.env.request_token;const query=new URLSearchParams({...fields,_remote:'1',_token:token});const response=await fetch('/?'+query,{cache:'no-store',headers:{'X-Requested-With':'XMLHttpRequest','X-Roundcube-Request':token}});return {status:response.status,body:await response.text()};},fields);
    if(response.status!==200)result.directory_http_non_success={task:fields._task,action:fields._action,source:fields._source||null,group_argument:fields._gid||null,status:response.status};
    return response;
   };
   const companyList=()=>rcQuery({_task:'addressbook',_action:'list',_source:'anas_company',_gid:''});
  await openCompany();const primaryList=await companyList();assert.equal(primaryList.status,200);assertPrivateAbsent(primaryList.body);assert.deepEqual(emails(primaryList.body),publicSet);
  const autocompleteSet=publicSet.filter(address=>address.startsWith('nan_mail_'));assert.equal(autocompleteSet.length,3,'three independently verified synthetic public addresses are required');
  const autocomplete=await rcQuery({_task:'mail',_action:'autocomplete',_search:'nan_mail_'});assert.equal(autocomplete.status,200);assertPrivateAbsent(autocomplete.body);assert.deepEqual(emails(autocomplete.body),autocompleteSet);
  record('actual_company_list_and_recipient_autocomplete_expose_only_independently_verified_public_primary_addresses');
   for(const fields of [{_owner:proof.other_anchor,owner:proof.other_anchor},{_group:'Admins',group:'Admins'},{_mailbox_id:additional.id,mailbox_id:additional.id}]){
    result.stage='company directory rejects authority expansion through '+Object.keys(fields).sort().join(',');
    const response=await rcQuery({_task:'addressbook',_action:'list',_source:'anas_company',...fields});assert.equal(response.status,200);assertPrivateAbsent(response.body);assert.deepEqual(emails(response.body),publicSet);
   }
   record('actual_forged_owner_mailbox_and_group_names_leave_company_scope_unchanged');
   result.stage='company directory rejects a group name as a stable group identifier';
   const unavailable=await page.evaluate(()=>window.rcmail.get_label('anas_mail.unavailable'));assert.ok(unavailable&&unavailable!=='anas_mail.unavailable');
   const invalidGroup=await rcQuery({_task:'addressbook',_action:'list',_source:'anas_company',_gid:'Admins'});assert.equal(invalidGroup.status,503);assert.equal(invalidGroup.body.trim(),unavailable);assertPrivateAbsent(invalidGroup.body);assert.equal(emails(invalidGroup.body).length,0);
   const validAfterRejectedGroup=await companyList();assert.equal(validAfterRejectedGroup.status,200);assertPrivateAbsent(validAfterRejectedGroup.body);assert.deepEqual(emails(validAfterRejectedGroup.body),publicSet);
   result.invalid_named_group={status:503,fixed_unavailable_text:true,no_addresses:true,immediate_valid_query_passed:true};
   record('actual_Roundcube_forged_owner_mailbox_and_group_names_do_not_expand_company_access');
  await page.goto(input.mail_origin+'/',{waitUntil:'domcontentloaded'});await page.locator('.mailbox').filter({hasText:additional.address}).getByRole('button').click();
  await page.locator('#messagelist, #messagelist-content').first().waitFor({state:'visible'});await openCompany();
  const switched=await companyList();assert.equal(switched.status,200);assertPrivateAbsent(switched.body);assert.deepEqual(emails(switched.body),publicSet);
  record('actual_switch_to_own_additional_mailbox_preserves_same_public_directory_scope');
  const coordinate=async phase=>{
   await fs.writeFile(path.join(root,'directory-'+phase+'-request.json'),JSON.stringify({schema:proof.schema,phase}),{mode:0o600,flag:'wx'});
   const reply=await waitControl('directory-'+phase+'-done.json',180);assert.equal(reply.schema,proof.schema);assert.equal(reply.phase,phase);assert.equal(reply.applied,true);return reply;
  };
  const changeBegan=performance.now();const changed=await coordinate('change');assert.ok(typeof changed.display_name==='string'&&changed.display_name.startsWith('Mail Acceptance '));
  assert.ok(Array.isArray(changed.groups)&&changed.groups.length===2&&changed.groups.every(group=>/^[a-f0-9-]{36}$/.test(group.id)&&/^Mail Acceptance /.test(group.name)));
  const waitGroups=async()=>{
   for(let attempt=0;attempt<90;attempt++){
    const responses=await Promise.all(changed.groups.map(group=>rcQuery({_task:'addressbook',_action:'list',_source:'anas_company',_gid:group.id})));
    if(responses.every(response=>response.status===200&&response.body.includes(changed.display_name)&&JSON.stringify(emails(response.body))===JSON.stringify([proof.changed_person_email]))){for(const response of responses)assertPrivateAbsent(response.body);return;}
    await page.waitForTimeout(500);
   }throw new Error('actual authoritative directory profile and nested group did not converge in Roundcube');
  };
  await waitGroups();result.directory_convergence_upper_seconds={profile_and_nested:(performance.now()-changeBegan)/1000};assert.ok(result.directory_convergence_upper_seconds.profile_and_nested<60,'directory change exceeded the healthy-dependency 60-second upper bound');await openCompany();
  for(const group of changed.groups)await page.locator('#directorylist a[rel="anas_company:'+group.id+'"]').filter({hasText:group.name}).waitFor({state:'visible'});
  record('actual_AD_profile_direct_and_nested_group_changes_reach_native_Roundcube_lists');
  const primaryBegan=performance.now();const primaryGroup=await coordinate('primary');assert.equal(primaryGroup.primary_group_changed,true);assert.equal(primaryGroup.explicit_child_member_removed,true);
  await waitGroups();result.directory_convergence_upper_seconds.primary_group=(performance.now()-primaryBegan)/1000;assert.ok(result.directory_convergence_upper_seconds.primary_group<60,'primary-group change exceeded the healthy-dependency 60-second upper bound');record('actual_AD_primary_group_without_explicit_member_preserves_child_and_parent_company_membership');
  await coordinate('restore');
  for(let attempt=0;attempt<90;attempt++){
   const response=await companyList();assert.equal(response.status,200);
   if(!response.body.includes(changed.display_name)&&JSON.stringify(emails(response.body))===JSON.stringify(publicSet)){record('actual_directory_attributes_and_group_fixture_restored_and_public_directory_converged');break;}
   if(attempt===89)throw new Error('restored authoritative company directory did not converge');await page.waitForTimeout(500);
  }
  await openCompany();await page.screenshot({path:path.join(root,'company-directory-restored.png'),fullPage:true});
 }
 if(scenario==='central-logout') {
  result.stage='Roundcube and IAM logout';
  const priorCookies=await context.cookies([input.mail_origin,input.webmail_origin]);
  await page.waitForFunction(()=>window.rcmail?.env?.request_token&&!window.rcmail.busy,undefined,{timeout:30000});
  const callback=page.waitForResponse(response=>{const u=new URL(response.url());return u.origin===input.mail_origin&&u.pathname==='/oidc/logout-callback';},{timeout:60000});
  const complete=async()=>{
   await page.locator('a.logout').click();
   await page.waitForURL(u=>u.origin===input.mail_origin&&u.pathname==='/oidc/logout-callback'||u.origin===new URL(input.iam_issuer).origin,{timeout:45000,waitUntil:'domcontentloaded'});
   if(new URL(page.url()).origin===new URL(input.iam_issuer).origin) {
    // A native IdP confirmation is an intentional part of RP logout.
    assert.equal(input.provider,'llng');assert.equal(new URL(page.url()).pathname,'/oauth2/logout');
    await page.locator('form.confirm button.positive[type="submit"]').click();
    record('native_IAM_logout_confirmation_accepted');
   }
  };
  const [callbackResponse]=await Promise.all([callback,complete()]);
  assert.equal(callbackResponse.status(),200);
  await page.waitForURL(u=>u.origin===input.mail_origin&&u.pathname==='/oidc/logout-callback',{timeout:45000,waitUntil:'domcontentloaded'});
  assert.equal(await page.locator('main h1').count(),1);
  assert.equal(await page.locator('main a[href="/login"]').count(),1);
  record('actual_Roundcube_logout_reaches_bound_IAM_return');
  const replay=await browser.newContext({serviceWorkers:'block'});
  try {
   await replay.addCookies(priorCookies);const old=await replay.newPage();
   result.stage='old Go Cookie replay';
   assert.equal((await old.goto(input.mail_origin+'/api/me',{waitUntil:'domcontentloaded'})).status(),401,'old Go session remained usable');
   result.stage='old Roundcube Cookie replay';
   const oldResponse=await old.goto(input.webmail_origin+'/?_task=mail',{waitUntil:'domcontentloaded'});
   result.replayed_webmail={status:oldResponse.status(),...await old.evaluate(()=>({task:window.rcmail?.env?.task||null,authenticated_user:!!window.rcmail?.env?.user_id,message_lists:document.querySelectorAll('#messagelist, #messagelist-content').length,login_forms:document.querySelectorAll('#login-form').length}))};
   if(oldResponse.status()!==401) {
    // Core deletes the RC session during logout. A later anonymous request
    // follows the plugin's fixed Go redirect to a fresh IAM sign-in page.
    assert.equal(oldResponse.status(),200);
    assert.equal(new URL(old.url()).origin,new URL(input.iam_issuer).origin,'old Roundcube session reached a protected application');
    await old.locator('input[type="password"]').first().waitFor({state:'visible'});
    assert.equal(result.replayed_webmail.authenticated_user,false);
    assert.equal(result.replayed_webmail.message_lists,0);
    result.replayed_webmail.fresh_IAM_form=true;
   }
  } finally { await replay.close(); }
  record('old_Go_and_Roundcube_sessions_stay_denied_after_central_logout');
  await page.goto(input.mail_origin+'/login',{waitUntil:'domcontentloaded'});
  await page.locator('input[type="password"]').first().waitFor({state:'visible',timeout:45000});
  assert.equal(new URL(page.url()).hostname,iamHost);
  assert.equal(result.password_posts,1);
  record('new_mail_login_requires_fresh_IAM_authentication_after_central_logout');
  await page.screenshot({path:path.join(root,'fresh-IAM-required.png'),mask:[page.locator('input')]});
 }
 if(scenario==='revocation-fault') {
 result.stage='persistent withdrawal fault coordination';
 const priorCookies=await context.cookies([input.mail_origin,input.webmail_origin]);
 const cookie=priorCookies.find(c=>c.name==='__Host-anas-mail-session');assert.ok(cookie);
 await fs.writeFile(path.join(root,'r034-browser.json'),JSON.stringify({token_hash:crypto.createHash('sha256').update(cookie.value).digest('hex')}),{mode:0o600,flag:'wx'});
 record('actual_browser_session_ready_for_isolated_fault');
 async function waitFile(name,seconds){for(let attempt=0;attempt<seconds;attempt++){try{return await fs.readFile(path.join(root,name),'utf8');}catch(error){if(error.code!=='ENOENT')throw error;}await page.waitForTimeout(1000);}throw new Error('fault coordinator timeout: '+name);}
 await waitFile('dms-paused',180);
 await page.goto(input.mail_origin+'/healthz',{waitUntil:'domcontentloaded'});
 const response=await page.evaluate(async()=>{const r=await fetch('/api/session/revoke',{method:'POST'});return {status:r.status,data:await r.json()};});
 assert.equal(response.status,200);assert.equal(response.data.status,'local-session-revoked');
 await fs.writeFile(path.join(root,'browser-revoked'),JSON.stringify({status:200}),{mode:0o600,flag:'wx'});
 record('actual_browser_revocation_committed_while_DMS_paused');
 const fault=JSON.parse(await waitFile('fault-result.json',600));assert.equal(fault.failure,null);assert.deepEqual(fault.cleanup_errors,[]);assert.ok(fault.business_unchanged);assert.ok(fault.target_unavailable_task_retained);assert.ok(fault.Go_restart_with_AD_stopped);assert.ok(fault.durable_withdrawal_completed_while_AD_stopped);
 record('server_confirms_pending_task_survived_Go_restart_and_completed_without_AD');
 for(let attempt=0;attempt<60;attempt++){if(await verifiedGet(input.mail_origin+'/healthz')===200)break;if(attempt===59)throw new Error('public Go route did not recover');await page.waitForTimeout(1000);}
 const replay=await browser.newContext({serviceWorkers:'block'});
 try{await replay.addCookies(priorCookies);const old=await replay.newPage();assert.equal((await old.goto(input.mail_origin+'/api/me',{waitUntil:'domcontentloaded'})).status(),401);assert.equal((await old.goto(input.webmail_origin+'/?_task=mail',{waitUntil:'domcontentloaded'})).status(),401);}finally{await replay.close();}
 record('old_Go_and_RC_cookies_remain_denied_after_fault_recovery');
 }
 result.mailboxes=view.data.mailboxes.length;result.success=true;result.stage='passed';
} catch(error) {
 result.failure=redact(error.message).slice(0,1800);
 if(page) {
  // Failure evidence must not replace the original error or print raw URLs.
  try {
   result.current_path=new URL(page.url()).pathname;
   result.current_surface=Object.keys(input).find(key=>['mail_origin','portal_origin','webmail_origin','iam_issuer'].includes(key)&&new URL(input[key]).origin===new URL(page.url()).origin)||'other';
   const body=await page.locator('body').innerText({timeout:3000});
   await fs.writeFile(path.join(root,'failure.txt'),redact(body).slice(0,12000),{mode:0o600});
   await page.screenshot({path:path.join(root,'failure.png'),mask:[page.locator('input')],timeout:5000});
  } catch { result.failure_evidence_incomplete=true; }
 }
}
finally{
 await browser?.close();await fs.writeFile(path.join(root,'result.json'),JSON.stringify(result,null,2),{mode:0o600});console.log(JSON.stringify(result));
}
if(!result.success)process.exitCode=1;
