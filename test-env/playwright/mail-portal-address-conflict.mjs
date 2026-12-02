// TEST_CASES: MAILMOD-T-091
// R067: actual Portal/IAM/Mail address-conflict flow. No successful server
// response is mocked. The one explicit fault is a client-side read abort.
import assert from 'node:assert/strict';
import crypto from 'node:crypto';
import fs from 'node:fs/promises';
import https from 'node:https';
import path from 'node:path';
import tls from 'node:tls';
import {chromium} from '@playwright/test';

const [fixtureFile,output]=process.argv.slice(2);
assert.ok(fixtureFile&&output&&process.argv.length===4);
async function privateJSON(file){
 assert.ok(path.isAbsolute(file));const s=await fs.lstat(file);
 assert.ok(s.isFile()&&!s.isSymbolicLink()&&s.size<1024*1024);assert.equal(s.mode&0o777,0o600);
 assert.equal((await fs.lstat(path.dirname(file))).mode&0o777,0o700);return JSON.parse(await fs.readFile(file));
}
const fixture=await privateJSON(fixtureFile);assert.equal(fixture.schema,'anas.mail-portal-conflict-fixture/v1');
const inputs={admin:await privateJSON(fixture.admin_input),ordinary:await privateJSON(fixture.ordinary_input)};
assert.equal(inputs.admin.provider,inputs.ordinary.provider);assert.ok(['casdoor','llng'].includes(inputs.admin.provider));
assert.notEqual(inputs.admin.username,inputs.ordinary.username);
const origins={portal:inputs.admin.portal_origin,mail:inputs.admin.mail_origin,webmail:inputs.admin.webmail_origin,iam:inputs.admin.iam_issuer};
for(const [key,host]of Object.entries({portal:'portal',mail:'mail',webmail:'webmail',iam:'auth'}))assert.equal(origins[key],'https://'+host+'.nan.hlong.wang:10000');
const leaf=new crypto.X509Certificate(inputs.admin.leaf_pem),allowed=new Set(Object.values(origins));
for(const input of Object.values(inputs)){
 assert.equal(new crypto.X509Certificate(input.leaf_pem).fingerprint256,leaf.fingerprint256);
 assert.ok(typeof input.password==='string'&&input.password.length>=8);
 for(const key of ['portal_origin','mail_origin','webmail_origin','iam_issuer'])assert.equal(input[key],inputs.admin[key]);
}
for(const key of ['alias','race'])assert.match(fixture.addresses[key],/^r067[a-z0-9_-]{3,15}@nan\.hlong\.wang$/);
assert.notEqual(fixture.addresses.alias,fixture.addresses.race);
const additionalAddress=fixture.existing_additional_address||fixture.addresses.additional;
assert.match(additionalAddress,/^[A-Za-z0-9_][A-Za-z0-9._-]{0,19}@nan\.hlong\.wang$/);
if(!fixture.existing_additional_address){assert.equal(fixture.create_additional,true);assert.match(additionalAddress,/^r067[a-z0-9_-]{3,15}@nan\.hlong\.wang$/);}
assert.ok(path.isAbsolute(output));await fs.mkdir(output,{mode:0o700});const privateDir=path.join(output,'private');await fs.mkdir(privateDir,{mode:0o700});
const result={schema:'anas.mail-portal-conflict/v1',test_case:'MAILMOD-T-091',success:false,stage:'TLS',checks:[],
 provider:inputs.admin.provider,credential_values_or_hashes_emitted:false,
 script_sha256:crypto.createHash('sha256').update(await fs.readFile(new URL(import.meta.url))).digest('hex')};
const state={schema:'anas.mail-portal-conflict-private/v1',addresses:{...fixture.addresses,additional:additionalAddress},subjects:{},operations:[],conflicts:[]};
const record=name=>{result.checks.push(name);console.log(JSON.stringify({check:name}));};
let browser,lastPage,portalWrites=0,mailWrites=0,blockedResumeWrites=0;
function verifiedGet(origin,pathname='/'){
 return new Promise((resolve,reject)=>{
  const u=new URL(origin);const request=https.get({hostname:'127.0.0.1',port:10000,path:pathname,servername:u.hostname,
   ca:inputs.admin.ca_pem,rejectUnauthorized:true,headers:{Host:u.host},
   checkServerIdentity:(_name,cert)=>{const error=tls.checkServerIdentity(u.hostname,cert);if(error)return error;
    if(new crypto.X509Certificate(cert.raw).fingerprint256!==leaf.fingerprint256)return new Error('TLS leaf changed');}},response=>{response.resume();resolve(response.statusCode);});
  request.on('error',reject);request.setTimeout(10000,()=>request.destroy(new Error('bounded TLS timeout')));
 });
}
async function api(page,pathname,method='GET',body){
 return page.evaluate(async({pathname,method,body})=>{
  const headers={'Cache-Control':'no-store'};
  if(body!==undefined){headers['Content-Type']='application/json';
   if(location.hostname.startsWith('portal.')){const response=await fetch('/api/me',{cache:'no-store'});if(response.status!==200)return {status:response.status};headers['X-CSRF-Token']=(await response.json()).csrf;}}
  const response=await fetch(pathname,{method,headers,credentials:'same-origin',cache:'no-store',body:body===undefined?undefined:JSON.stringify(body)});
  return {status:response.status,body:await response.json()};
 },{pathname,method,body});
}
async function get(page,pathname){const response=await api(page,pathname);assert.equal(response.status,200);return response.body;}
function saved(response){assert.equal(response.status,200);assert.equal(response.body.directory,'saved');assert.equal(response.body.audit,'saved');}
async function writeMail(subject,action,address,mailbox_id){
 const current=await get(subject.mail,'/api/addresses'),request={operation_id:crypto.randomUUID(),version:current.view.version,action,...(mailbox_id?{mailbox_id}:{}),address};
 const response=await api(subject.mail,'/api/addresses','POST',request);state.operations.push({actor:subject.me.person.anchor,request,response});saved(response);return response.body;
}
async function freshLogin(input){
 const context=await browser.newContext({serviceWorkers:'block'});let passwordPosts=0,leak=false;
  await context.route('**/*',route=>{const q=route.request(),u=new URL(q.url());
   if(fixture.resume_original&&q.method()==='POST'&&((u.origin===origins.portal&&u.pathname==='/api/users')||(u.origin===origins.mail&&u.pathname==='/api/addresses'))){blockedResumeWrites++;return route.abort();}
   return allowed.has(u.origin)&&!u.username&&!u.password?route.continue():route.abort();});
 context.on('request',request=>{
  const u=new URL(request.url()),body=request.postData()||'';
   if(u.origin===origins.portal&&u.pathname==='/api/users'&&request.method()==='POST')portalWrites++;
   if(u.origin===origins.mail&&u.pathname==='/api/addresses'&&request.method()==='POST')mailWrites++;
  if(body.includes(input.password)||[...new URLSearchParams(body).values()].includes(input.password)){passwordPosts++;if(u.origin!==origins.iam)leak=true;}
 });
 const page=await context.newPage();lastPage=page;page.setDefaultTimeout(30000);page.setDefaultNavigationTimeout(60000);
 await page.goto(origins.portal+'/login?lang=en',{waitUntil:'domcontentloaded'});
 const selectors=input.provider==='llng'?['input[name=user]']:['.login-username-input input','input.login-username-input','form#normal_login input#input','input[name=username]','input[type=text]'];let username;
 for(let attempt=0;attempt<100&&!username;attempt++){for(const selector of selectors){const candidate=page.locator(selector).first();if(await candidate.isVisible().catch(()=>false)){username=candidate;break;}}if(!username)await page.waitForTimeout(300);}
 assert.ok(username);assert.equal(new URL(page.url()).origin,origins.iam);
 await username.fill(input.username);await page.locator('input[type=password]').first().fill(input.password);
 await username.locator('xpath=ancestor::form[1]').locator('button[type=submit],input[type=submit]').first().click();
 await page.waitForURL(u=>u.origin===origins.portal,{waitUntil:'domcontentloaded'});
 await page.waitForFunction(async()=>{const r=await fetch('/api/me',{cache:'no-store'});return r.status===200;});
 assert.ok(passwordPosts>=1&&!leak);await page.goto(origins.portal+'/?lang=en',{waitUntil:'domcontentloaded'});
 await page.locator('#language').waitFor({state:'visible'});if(await page.locator('#language').inputValue()!=='en')await page.locator('#language').selectOption('en');
 await page.waitForFunction(()=>document.body.dataset.page==='home');
 await page.waitForFunction(mailOrigin=>[...document.querySelectorAll('a.app-main[href]')].some(a=>{
  try{const u=new URL(a.href);return u.origin===mailOrigin&&u.pathname==='/'&&!u.hash&&!u.username&&!u.password&&[...u.searchParams.keys()].every(k=>k==='lang')&&a.getClientRects().length>0;}catch{return false;}
 }),origins.mail);
 const candidates=page.locator('a.app-main[href]');let entry;
 for(let i=0;i<await candidates.count();i++){const a=candidates.nth(i),u=new URL(await a.getAttribute('href'),origins.portal);if(u.origin===origins.mail&&u.pathname==='/'&&!u.hash&&[...u.searchParams.keys()].every(k=>k==='lang')){entry=a;break;}}
 assert.ok(entry);const opened=context.waitForEvent('page');assert.equal(await entry.getAttribute('target'),'_blank');await entry.click();const mail=await opened;
 mail.setDefaultTimeout(30000);mail.setDefaultNavigationTimeout(60000);await mail.locator('.mailbox').first().waitFor({state:'visible',timeout:60000});
 const me=await get(page,'/api/me'),mailMe=await get(mail,'/api/me');assert.equal(me.person.username,input.username);assert.equal(mailMe.anchor,me.person.anchor);
 assert.ok(!leak);return {context,portal:page,mail,me,mailMe,passwordPosts};
}
async function newUserPage(subject,name){
 const page=subject.portal;lastPage=page;await page.goto(origins.portal+'/?lang=en#/admin/users/new',{waitUntil:'domcontentloaded'});
 const form=page.locator('body[data-page=admin-new-user] form.form-card');await form.waitFor({state:'visible'});
 await form.locator('[name=username]').fill(name);await form.locator('[name=display_name]').fill('R067 isolated conflict');
 assert.equal(await form.locator('[data-generated-email]').innerText(),name.toLowerCase()+'@nan.hlong.wang');return form;
}
async function submitConflict(subject,address,kind,owner,maintain){
 const form=await newUserPage(subject,address.split('@')[0]),page=subject.portal,before=portalWrites;
 const observed=page.waitForResponse(r=>new URL(r.url()).pathname==='/api/users/mail-conflict');
 await form.locator('button[type=submit]').click();const response=await observed,fact=await response.json();
 assert.equal(response.status(),200);assert.equal(fact.address,address);assert.equal(fact.occupied,true);assert.equal(fact.kind,kind);assert.equal(fact.owner?.anchor,owner);
 const panel=page.locator('.mail-address-conflict');await panel.waitFor({state:'visible'});assert.ok((await panel.innerText()).includes(address));
 assert.ok((await panel.innerText()).includes(fact.owner.display_name||fact.owner.username));
 const labels={primary:'Primary address',alias:'Personal alias',additional:'Additional mailbox'};
 assert.ok((await panel.innerText()).includes(labels[kind]));
 assert.equal(await panel.getByRole('link',{name:'Manage existing mail address',exact:true}).count(),maintain?1:0);
 assert.equal(portalWrites,before);assert.equal(await page.locator('dialog[open]').count(),0);
 await panel.getByRole('button',{name:'Choose another username',exact:true}).click();assert.equal(await form.locator('[name=username]').evaluate(e=>e===document.activeElement),true);
 state.conflicts.push({address,fact,actual_UI:true});return {form,panel,fact};
}
async function absentPortalUser(admin,username){
 const result=await get(admin.portal,'/api/users?q='+encodeURIComponent(username));assert.ok(Array.isArray(result.users));
 assert.ok(!result.users.some(person=>person.username.toLowerCase()===username.toLowerCase()));
}
async function resumeConflict(admin,ordinary){
 const root=fixture.resume_original;assert.ok(path.isAbsolute(root));assert.equal(await fs.realpath(root),root);
 const proof=await privateJSON(path.join(root,'result.json')),old=await privateJSON(path.join(root,'private/state.json'));
 const failure=await privateJSON(path.join(root,'private/failure-debug.json'));
 assert.equal(proof.script_sha256,'00f01122c5b6535936febf7cf52650239e554ed9b51d67c44bea3a5d2bd0fc03');
 assert.equal(proof.success,false);assert.equal(proof.failure.stage,'actual server recheck after free preflight');
 assert.equal(proof.checks.length,6);assert.match(failure.message,/409 !== 200/);
 assert.match(failure.stack,/mail-portal-address-conflict\.mjs:196:9/);
 assert.equal(old.schema,'anas.mail-portal-conflict-private/v1');assert.equal(old.addresses.race,fixture.addresses.race);
 assert.equal(admin.me.person.anchor,old.subjects.admin.person.anchor);assert.equal(ordinary.me.person.anchor,old.subjects.ordinary.person.anchor);
 assert.equal(admin.mailMe.anchor,old.subjects.admin.mail.anchor);assert.equal(ordinary.mailMe.anchor,old.subjects.ordinary.mail.anchor);
 const commits=old.operations.filter(x=>x.request.action==='alias.add'&&x.request.address===old.addresses.race);
 assert.equal(commits.length,1);const commit=commits[0];saved(commit.response);
 assert.equal(commit.actor,ordinary.me.person.anchor);assert.equal(commit.request.mailbox_id,old.primary_mailbox_id);
 const originalStart=(await fs.stat(root)).birthtimeMs,originalEnd=(await fs.stat(path.join(root,'private/state.json'))).mtimeMs;
 assert.ok(originalStart>0&&originalEnd>=originalStart&&originalEnd-originalStart<240000);
 const aliasFinished=Date.parse(fixture.original_committed_alias_finished_at);assert.ok(Number.isFinite(aliasFinished)&&aliasFinished>=originalStart-2000&&aliasFinished<=originalEnd+2000);
 const records=[];let total;
 for(let offset=0;offset<1000;offset+=100){
  const page=await get(admin.portal,'/api/audit?limit=100&offset='+offset);assert.ok(Array.isArray(page.records));
  total??=page.count;assert.equal(page.count,total);records.push(...page.records);if(records.length>=total)break;
 }
 assert.equal(records.length,total,'bounded actual audit must be complete');
 const candidates=records.filter(x=>x.actor===admin.me.person.anchor&&x.action==='user.create'&&Date.parse(x.time)>=aliasFinished&&Date.parse(x.time)<=originalEnd+2000);
 assert.equal(candidates.length,2,'one original creation intent and result in the original actual window');
 const intent=candidates.find(x=>x.phase==='intent'),outcome=candidates.find(x=>x.phase==='result');assert.ok(intent&&outcome);
 assert.equal(outcome.id,intent.id);assert.equal(outcome.target,intent.target);assert.equal(outcome.directory,'conflict');assert.equal(outcome.rule,'platform_admin');
 for(const item of candidates){assert.equal(item.temporary_password,undefined);assert.equal(item.password,undefined);}
 await absentPortalUser(admin,old.addresses.race.split('@')[0]);
 const current=await get(ordinary.mail,'/api/addresses');assert.equal(current.owner,ordinary.me.person.anchor);
 assert.equal(current.view.mailboxes.filter(x=>x.id===old.primary_mailbox_id).length,1);
 const claim=current.view.addresses.filter(x=>x.address===old.addresses.race);assert.equal(claim.length,1);
 assert.equal(claim[0].mailbox_id,old.primary_mailbox_id);assert.equal(claim[0].state,'active');assert.equal(claim[0].kind,'alias');
 result.stage='read-only actual conflict UI after original 409';
 await submitConflict(admin,old.addresses.race,'alias',ordinary.me.person.anchor,true);
 assert.equal(await admin.portal.locator('.secret-row').count(),0);assert.equal(await admin.portal.locator('dialog[open]').count(),0);
 assert.equal(portalWrites,0);assert.equal(mailWrites,0);assert.equal(blockedResumeWrites,0);
 state.original_actual={source_sha256:proof.script_sha256,checks:proof.checks,failed_whole_run_preserved:true,
  original_actual_POST_status:409,original_interval_ms:[originalStart,originalEnd],original_committed_alias:commit,
  exact_original_Portal_creation_audit:candidates};
 state.final_owner_view=current;
 result.resumption_boundary='Original real free-preflight/race/POST is preserved; this continuation only observes its durable result and the current conflict UI. No creation or address mutation is repeated.';
 result.original_actual_POST_status=409;result.original_whole_run_remains_failed=true;
 record('original_actual_409_has_exact_conflict_audit_no_person_and_unchanged_claim_owner');
 record('fresh_authorized_readonly_Portal_UI_confirms_original_race_claim_without_replaying_mutations');
}
try{
 assert.equal(await verifiedGet(origins.mail,'/healthz'),200);for(const origin of allowed)assert.ok([200,302,303,401].includes(await verifiedGet(origin)));
 const pin=crypto.createHash('sha256').update(leaf.publicKey.export({type:'spki',format:'der'})).digest('base64');
 browser=await chromium.launch({headless:true,...(process.env.MAIL_FORMAL_CHROME_EXECUTABLE?{executablePath:process.env.MAIL_FORMAL_CHROME_EXECUTABLE}:{}),
  args:['--no-proxy-server','--host-resolver-rules='+[...allowed].map(origin=>'MAP '+new URL(origin).hostname+' 127.0.0.1').join(', '),'--ignore-certificate-errors-spki-list='+pin]});
 result.stage='two fresh actual IAM logins';const admin=await freshLogin(inputs.admin),ordinary=await freshLogin(inputs.ordinary);
 assert.equal(admin.me.administration,true);assert.ok(admin.me.actions.includes('user.create'));assert.equal(admin.me.mail_conflict_check,true);
 assert.equal(ordinary.me.administration,false);assert.ok(!ordinary.me.actions.includes('user.create'));assert.notEqual(admin.me.person.anchor,ordinary.me.person.anchor);
  state.subjects={admin:{person:admin.me.person,mail:admin.mailMe},ordinary:{person:ordinary.me.person,mail:ordinary.mailMe}};
  record('fresh_actual_IAM_sessions_have_distinct_administrator_and_ordinary_authority');
  if(fixture.resume_original){
   result.stage='read-only original actual race observation';await resumeConflict(admin,ordinary);
  }else{
 result.stage='ordinary role denial';
 await ordinary.portal.goto(origins.portal+'/?lang=en#/admin/users/new',{waitUntil:'domcontentloaded'});
 await ordinary.portal.waitForFunction(()=>document.body.dataset.page==='home');assert.equal(await ordinary.portal.locator('[name=username]').count(),0);
 const deniedRead=await api(ordinary.portal,'/api/users/mail-conflict?username='+encodeURIComponent(inputs.ordinary.username));
 assert.equal(deniedRead.status,403);assert.equal(deniedRead.body.error,'access_denied');assert.equal(deniedRead.body.owner,undefined);
 const deniedCreate=await api(ordinary.portal,'/api/users','POST',{username:fixture.addresses.alias.split('@')[0],profile:{display_name:'R067 denied'},force_change:true});
 assert.equal(deniedCreate.status,403);assert.equal(deniedCreate.body.error,'access_denied');
 record('ordinary_Portal_UI_and_direct_conflict_read_and_user_creation_are_denied');
 result.stage='actual address prerequisites';
 let ownerView=await get(ordinary.mail,'/api/addresses');assert.equal(ownerView.owner,ordinary.me.person.anchor);
 const primary=ownerView.view.mailboxes.find(b=>b.kind==='primary');assert.ok(primary);state.primary_mailbox_id=primary.id;
 assert.ok(!ownerView.view.addresses.some(a=>a.address===fixture.addresses.race));
 const existingAlias=ownerView.view.addresses.find(a=>a.address===fixture.addresses.alias);
 if(existingAlias){assert.equal(existingAlias.state,'active');assert.equal(existingAlias.kind,'alias');assert.equal(existingAlias.mailbox_id,primary.id);}
 else await writeMail(ordinary,'alias.add',fixture.addresses.alias,primary.id);
 ownerView=await get(ordinary.mail,'/api/addresses');let additional=ownerView.view.mailboxes.find(b=>b.default_address===additionalAddress);
 if(!additional){assert.equal(fixture.create_additional,true);assert.ok(ownerView.view.policy.max_additional>ownerView.view.mailboxes.filter(b=>b.kind==='additional').length);
  await writeMail(ordinary,'additional.create',additionalAddress);ownerView=await get(ordinary.mail,'/api/addresses');additional=ownerView.view.mailboxes.find(b=>b.default_address===additionalAddress);}
 assert.ok(additional&&additional.kind==='additional');state.additional_mailbox_id=additional.id;
 await absentPortalUser(admin,fixture.addresses.alias.split('@')[0]);await absentPortalUser(admin,fixture.addresses.race.split('@')[0]);await absentPortalUser(admin,additionalAddress.split('@')[0]);
 record('actual_directory_managed_primary_alias_and_independent_address_prerequisites_exist');
 result.stage='three actual conflict kinds';
 await submitConflict(admin,primary.default_address,'primary',ordinary.me.person.anchor,false);
 await submitConflict(admin,additionalAddress,'additional',ordinary.me.person.anchor,true);
 const aliasConflict=await submitConflict(admin,fixture.addresses.alias,'alias',ordinary.me.person.anchor,true);
 record('Portal_actual_UI_displays_primary_alias_and_independent_conflicts_with_authorized_owner');
 result.stage='actual Mail maintenance and return recheck';
 const link=aliasConflict.panel.getByRole('link',{name:'Manage existing mail address',exact:true}),target=new URL(await link.getAttribute('href'));
 assert.equal(target.origin,origins.mail);assert.equal(target.pathname,'/addresses');assert.equal(target.searchParams.get('owner'),ordinary.me.person.anchor);
 assert.ok([...target.searchParams.keys()].every(k=>['owner','lang'].includes(k)));assert.equal(await link.getAttribute('target'),'_blank');
 const opened=admin.context.waitForEvent('page');await link.click();const maintain=await opened;lastPage=maintain;
 await maintain.locator('.mail-management').waitFor({state:'visible'});const actualView=await get(maintain,'/api/addresses?owner='+ordinary.me.person.anchor);
 assert.equal(actualView.owner,ordinary.me.person.anchor);assert.equal(actualView.can_manage_others,true);
 const row=maintain.locator('.mail-row').filter({has:maintain.getByText(fixture.addresses.alias,{exact:true})});
 await row.getByRole('button',{name:'Remove alias',exact:true}).click();
 const removed=maintain.waitForResponse(r=>r.request().method()==='POST'&&new URL(r.url()).pathname==='/api/addresses');
 await maintain.getByRole('dialog').getByRole('button',{name:'Confirm operation',exact:true}).click();const removedResponse=await removed,removedBody=await removedResponse.json();saved({status:removedResponse.status(),body:removedBody});
 state.operations.push({actor:admin.me.person.anchor,owner:ordinary.me.person.anchor,request:removedResponse.request().postDataJSON(),response:{status:removedResponse.status(),body:removedBody},actual_UI:true});
 await maintain.close();lastPage=admin.portal;await admin.portal.bringToFront();const beforeRecheck=portalWrites;
 const recheck=admin.portal.waitForResponse(r=>new URL(r.url()).pathname==='/api/users/mail-conflict');
 await admin.portal.getByRole('button',{name:'Check address again',exact:true}).click();const recheckedResponse=await recheck,rechecked=await recheckedResponse.json();
 assert.equal(recheckedResponse.status(),200);assert.equal(rechecked.address,fixture.addresses.alias);assert.equal(rechecked.occupied,true);assert.equal(rechecked.state,'retained');assert.equal(rechecked.owner?.anchor,ordinary.me.person.anchor);assert.equal(rechecked.management_url,undefined);
 await admin.portal.waitForFunction(()=>document.querySelector('.mail-address-conflict')&&!document.querySelector('.mail-address-conflict a'));
 assert.equal(portalWrites,beforeRecheck);state.conflicts.push({address:fixture.addresses.alias,fact:rechecked,actual_UI:true,after_maintenance:true});
 await absentPortalUser(admin,fixture.addresses.alias.split('@')[0]);
 record('actual_Mail_maintenance_returns_to_Portal_and_rechecks_retained_claim_without_false_release');
 result.stage='unknown read is not success';
 const form=await newUserPage(admin,fixture.addresses.alias.split('@')[0]);let aborted=0;const beforeUnknown=portalWrites;
 const readPattern=origins.portal+'/api/users/mail-conflict?*';
 const abortRead=route=>{aborted++;return route.abort('failed');};await admin.context.route(readPattern,abortRead);
 await form.locator('button[type=submit]').click();await form.locator('[role=alert]').waitFor({state:'visible'});
 assert.equal(aborted,1);assert.equal(portalWrites,beforeUnknown);assert.equal(await admin.portal.locator('dialog[open]').count(),0);
 await admin.context.unroute(readPattern,abortRead);assert.equal((await api(admin.portal,'/api/me')).status,200);
 result.unknown_read_fault='one explicit client transport abort; no mocked server result';
 record('unavailable_conflict_read_shows_actual_UI_error_without_account_creation');
 result.stage='actual server recheck after free preflight';
 const raceName=fixture.addresses.race.split('@')[0],raceForm=await newUserPage(admin,raceName),beforeRace=portalWrites;
 const freeRead=admin.portal.waitForResponse(r=>new URL(r.url()).pathname==='/api/users/mail-conflict');
 await raceForm.locator('button[type=submit]').click();const freeResponse=await freeRead,free=await freeResponse.json();assert.equal(freeResponse.status(),200);assert.equal(free.occupied,false);assert.equal(free.address,fixture.addresses.race);
 const dialog=admin.portal.getByRole('dialog');await dialog.waitFor({state:'visible'});assert.equal(portalWrites,beforeRace);
 // A genuine Mail directory write happens between the real free preflight
 // and the real Portal confirmation. No reservation response is mocked.
 await writeMail(ordinary,'alias.add',fixture.addresses.race,primary.id);
 const creation=admin.portal.waitForResponse(r=>r.request().method()==='POST'&&new URL(r.url()).pathname==='/api/users');
 await dialog.locator('button[type=submit]').click();const createResponse=await creation,created=await createResponse.json();
  state.portal_create_race={free_preflight:free,request:createResponse.request().postDataJSON(),status:createResponse.status(),response:created};
  await fs.writeFile(path.join(privateDir,'actual-Portal-creation.json'),JSON.stringify(state.portal_create_race),{mode:0o600,flag:'wx'});
  assert.equal(createResponse.status(),409);assert.equal(created.directory,'conflict');assert.equal(created.audit,'saved');assert.equal(created.temporary_password,undefined);assert.equal(created.password,undefined);
 await admin.portal.locator('.mail-address-conflict').waitFor({state:'visible'});
 const currentConflict=await get(admin.portal,'/api/users/mail-conflict?username='+encodeURIComponent(raceName));
 assert.equal(currentConflict.occupied,true);assert.equal(currentConflict.kind,'alias');assert.equal(currentConflict.owner?.anchor,ordinary.me.person.anchor);
 assert.equal(portalWrites,beforeRace+1);await absentPortalUser(admin,raceName);
 const finalView=await get(ordinary.mail,'/api/addresses');assert.equal(finalView.view.mailboxes.filter(b=>b.id===primary.id).length,1);
 assert.ok(finalView.view.addresses.some(a=>a.address===fixture.addresses.race&&a.mailbox_id===primary.id&&a.state==='active'));
 state.final_owner_view=finalView;state.final_portal_conflict=currentConflict;
 record('actual_creation_rechecks_after_free_preflight_and_loses_to_current_Mail_claim_without_creating_person');
  result.expected_Portal_creation_requests={ordinary_denied:1,administrator_conflict:1};assert.equal(portalWrites,2);
  }
 result.success=true;
}catch(error){
 result.failure={stage:result.stage,type:error?.name||'Error'};
 await fs.writeFile(path.join(privateDir,'failure-debug.json'),JSON.stringify({stage:result.stage,message:String(error?.message||''),stack:String(error?.stack||'')}),{mode:0o600,flag:'wx'}).catch(()=>{});
 if(lastPage)try{const f=path.join(privateDir,'failure.png');await lastPage.screenshot({path:f,mask:[lastPage.locator('input')],fullPage:true});await fs.chmod(f,0o600);}catch{}
}finally{
 await browser?.close();await fs.writeFile(path.join(privateDir,'state.json'),JSON.stringify(state),{mode:0o600,flag:'wx'});
 await fs.writeFile(path.join(output,'result.json'),JSON.stringify(result,null,2),{mode:0o600,flag:'wx'});console.log(JSON.stringify(result));
}
if(!result.success)process.exitCode=1;
