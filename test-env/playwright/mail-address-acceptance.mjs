// TEST_CASES: MAILMOD-T-091
// Actual Mail address management with previously proven fresh IAM sessions.
// This is never a mocked UI: all reads/writes reach the owned nan fixture.
import assert from 'node:assert/strict';
import crypto from 'node:crypto';
import fs from 'node:fs/promises';
import https from 'node:https';
import path from 'node:path';
import tls from 'node:tls';
import {chromium} from '@playwright/test';

const [mode,fixtureFile,output]=process.argv.slice(2);
assert.ok(['permissions','race','recovery'].includes(mode)&&fixtureFile&&output&&process.argv.length===5);
async function privateJSON(file){
 assert.ok(path.isAbsolute(file));const stat=await fs.lstat(file);
 assert.ok(stat.isFile()&&!stat.isSymbolicLink()&&stat.size<1024*1024);assert.equal(stat.mode&0o777,0o600);
 assert.equal((await fs.lstat(path.dirname(file))).mode&0o777,0o700);return JSON.parse(await fs.readFile(file));
}
const fixture=await privateJSON(fixtureFile);
assert.equal(fixture.schema,'anas.mail-address-browser-fixture/v1');
assert.ok(['casdoor','llng'].includes(fixture.provider));
assert.deepEqual(Object.keys(fixture.subjects).sort(),['admin','owner','peer']);
for(const key of ['additional','alias','race'])assert.match(fixture.addresses[key],/^r091[-a-z0-9_]+@nan\.hlong\.wang$/);
assert.equal(new Set(Object.values(fixture.addresses)).size,Object.values(fixture.addresses).length);
assert.ok(path.isAbsolute(output));await fs.mkdir(output,{mode:0o700});const secretDir=path.join(output,'private');await fs.mkdir(secretDir,{mode:0o700});
const result={schema:'anas.mail-address-browser/v1',test_case:'MAILMOD-T-091',success:false,mode,provider:fixture.provider,
 checks:[],stage:'fixture',credential_values_or_hashes_emitted:false,
 script_sha256:crypto.createHash('sha256').update(await fs.readFile(new URL(import.meta.url))).digest('hex')};
const record=name=>{result.checks.push(name);console.log(JSON.stringify({check:name}));};
const subjects={};let browser;
const privateState={schema:'anas.mail-address-state/v1',mode,provider:fixture.provider,addresses:fixture.addresses,subjects:{},operations:[]};
function httpsRequest(subject,method,pathname,body,origin){
 return new Promise((resolve,reject)=>{
  const base=new URL(subject.artifact.origins.mail),payload=body===undefined?undefined:typeof body==='string'?body:JSON.stringify(body);
  const headers={Host:base.host,Cookie:subject.cookie,'Cache-Control':'no-store'};
  if(payload!==undefined)Object.assign(headers,{'Content-Type':'application/json','Content-Length':Buffer.byteLength(payload),Origin:origin===undefined?base.origin:origin});
  const request=https.request({hostname:'127.0.0.1',port:10000,path:pathname,method,servername:base.hostname,
   ca:subject.artifact.ca_pem,rejectUnauthorized:true,headers,
   checkServerIdentity:(_name,certificate)=>{const error=tls.checkServerIdentity(base.hostname,certificate);if(error)return error;
    if(new crypto.X509Certificate(certificate.raw).fingerprint256!==subject.leaf.fingerprint256)return new Error('actual TLS leaf changed');}},response=>{
   let value='';response.setEncoding('utf8');response.on('data',chunk=>{value+=chunk;if(value.length>1024*1024)response.destroy();});
   response.on('end',()=>{try{resolve({status:response.statusCode,body:JSON.parse(value)});}catch(error){reject(error);}});
  });request.on('error',reject);request.setTimeout(20000,()=>request.destroy(new Error('bounded actual request timeout')));request.end(payload);
 });
}
const get=async(subject,pathname)=>{const response=await httpsRequest(subject,'GET',pathname);assert.equal(response.status,200);return response.body;};
async function view(subject,owner){return get(subject,'/api/addresses'+(owner?'?owner='+encodeURIComponent(owner):''));}
function operation(current,action,mailbox_id,address){return {operation_id:crypto.randomUUID(),version:current.view.version,action,...(mailbox_id?{mailbox_id}:{}),address};}
async function post(subject,request,owner,origin){
 const pathname='/api/addresses'+(owner?'?owner='+encodeURIComponent(owner):'');
 const response=await httpsRequest(subject,'POST',pathname,request,origin);
 privateState.operations.push({actor:subject.me.anchor,owner:owner||subject.me.anchor,request,response});return response;
}
async function stableMailbox(subject,id){
 const until=Date.now()+60000;
 while(Date.now()<until){const value=await get(subject,'/api/mailboxes');const box=value.mailboxes.find(box=>box.id===id);
  if(box?.status==='ready')return box;await new Promise(resolve=>setTimeout(resolve,300));}
 throw new Error('actual mailbox projection did not become ready');
}
function saved(response){assert.equal(response.status,200);assert.equal(response.body.directory,'saved');assert.equal(response.body.audit,'saved');}
try{
 for(const role of ['admin','owner','peer']){
  const artifact=await privateJSON(fixture.subjects[role].browser_file);
  assert.equal(artifact.schema,'anas.mail-restore-private/v1');assert.equal(artifact.provider,fixture.provider);
  const sourceResult=await privateJSON(path.join(path.dirname(path.dirname(fixture.subjects[role].browser_file)),'result.json'));
  assert.equal(sourceResult.success,true);assert.ok(sourceResult.checks.includes('fresh_directory_IAM_login_succeeds_without_old_IAM_cookies'));
  for(const [key,host] of Object.entries({mail:'mail',webmail:'webmail',portal:'portal',iam:'auth'}))assert.equal(artifact.origins[key],`https://${host}.nan.hlong.wang:10000`);
  // Recent authentication is also enforced by the real server. This early
  // bound prevents wasting a mutation matrix on deliberately stale fixtures.
  const age=Date.now()-Date.parse(artifact.captured_at);assert.ok(age>=-1000&&age<240000);
  const host=new URL(artifact.origins.mail).hostname,cookies=artifact.cookies.filter(cookie=>cookie.domain===host&&cookie.name==='__Host-anas-mail-session');
  assert.equal(cookies.length,1);assert.ok(cookies[0].httpOnly&&cookies[0].secure);
  subjects[role]={artifact,cookies,cookie:cookies.map(cookie=>cookie.name+'='+cookie.value).join('; '),leaf:new crypto.X509Certificate(artifact.leaf_pem)};
  subjects[role].me=await get(subjects[role],'/api/me');subjects[role].initial=await view(subjects[role]);
  assert.equal(subjects[role].initial.owner,subjects[role].me.anchor);
  assert.equal(subjects[role].initial.can_manage_others,role==='admin');
  subjects[role].primary=subjects[role].initial.view.mailboxes.find(box=>box.kind==='primary');assert.ok(subjects[role].primary);
  privateState.subjects[role]={artifact,me:subjects[role].me,before:subjects[role].initial};
 }
 assert.equal(new Set(Object.values(subjects).map(subject=>subject.me.anchor)).size,3);
 assert.equal(new Set(Object.values(subjects).map(subject=>subject.primary.id)).size,3);
 const admin=subjects.admin,owner=subjects.owner,peer=subjects.peer;
 const pin=crypto.createHash('sha256').update(admin.leaf.publicKey.export({type:'spki',format:'der'})).digest('base64');
 for(const subject of Object.values(subjects))assert.equal(subject.leaf.fingerprint256,admin.leaf.fingerprint256);
 browser=await chromium.launch({headless:true,...(process.env.MAIL_FORMAL_CHROME_EXECUTABLE?{executablePath:process.env.MAIL_FORMAL_CHROME_EXECUTABLE}:{}),
  args:['--no-proxy-server','--host-resolver-rules='+Object.values(admin.artifact.origins).map(origin=>'MAP '+new URL(origin).hostname+' 127.0.0.1').join(', '),'--ignore-certificate-errors-spki-list='+pin]});
 for(const subject of Object.values(subjects)){
  subject.context=await browser.newContext({serviceWorkers:'block'});const allowed=new Set(Object.values(subject.artifact.origins));
  await subject.context.route('**/*',route=>{const u=new URL(route.request().url());return allowed.has(u.origin)&&!u.username&&!u.password?route.continue():route.abort();});
  // Preserve the original authenticated primary RC cookie in its private
  // artifact. The management browser uses only its actual Go cookie.
  await subject.context.addCookies(subject.cookies);subject.page=await subject.context.newPage();
  subject.page.setDefaultTimeout(30000);subject.page.setDefaultNavigationTimeout(45000);
  await subject.page.goto(subject.artifact.origins.mail+'/addresses?lang=en',{waitUntil:'domcontentloaded'});
  await subject.page.locator('.mail-management').waitFor({state:'visible'});
 }
 record('three_distinct_real_IAM_principals_and_exact_roles_confirmed');
 if(mode==='permissions'){
  result.stage='ordinary authorization boundaries';
  assert.equal(await owner.page.locator('#people-search').isVisible(),false);assert.equal(await peer.page.locator('#people-search').isVisible(),false);
  for(const actor of [owner,peer]){
   const other=actor===owner?peer:owner;
   assert.equal((await httpsRequest(actor,'GET','/api/addresses?owner='+other.me.anchor)).status,403);
   const current=await view(actor),cross=operation(current,'additional.create','',fixture.addresses.additional);
   assert.equal((await post(actor,cross,other.me.anchor)).status,403);
   const forged={...operation(current,'alias.add',actor.primary.id,fixture.addresses.alias),owner:other.me.anchor};
   assert.equal((await post(actor,forged)).status,400);
   const foreignBefore={actor:await view(actor),other:await view(other)};
   const foreign=await post(actor,operation(current,'alias.add',other.primary.id,fixture.addresses.alias));
   // A mailbox outside this owner's authoritative inventory is an exact
   // directory conflict. It cannot produce a mailbox result or mutate either
   // person's resources; an arbitrary non-success status is not sufficient.
   assert.equal(foreign.status,200);assert.equal(foreign.body.directory,'conflict');assert.equal(foreign.body.audit,'saved');
   assert.deepEqual(foreign.body.mail,{mailbox_id:'',version:'',mail_ready:false});
   assert.deepEqual((await view(actor)).view,foreignBefore.actor.view);
   assert.deepEqual((await view(other)).view,foreignBefore.other.view);
   const csrf=await post(actor,operation(await view(actor),'alias.add',actor.primary.id,fixture.addresses.alias),undefined,'https://foreign.invalid');
   assert.equal(csrf.status,403);assert.equal(csrf.body.error,'invalid-origin');
   const domain=await post(actor,operation(await view(actor),'alias.add',actor.primary.id,'r091-outside@example.invalid'));
   assert.equal(domain.status,200);assert.ok(['denied','protected'].includes(domain.body.directory));
   const remove=await post(actor,operation(await view(actor),'alias.remove',actor.primary.id,actor.primary.default_address));
   assert.equal(remove.status,200);assert.ok(['protected','denied'].includes(remove.body.directory));
   const unchanged=await view(actor);assert.equal(unchanged.view.mailboxes.length,actor.initial.view.mailboxes.length);
   assert.deepEqual(unchanged.view.addresses,actor.initial.view.addresses);
  }
  record('ordinary_cross_person_cross_box_forged_owner_domain_CSRF_and_primary_removal_denied');
  result.stage='administrator actual personnel selection';
  await admin.page.locator('#people-search input').fill(owner.me.username);await admin.page.locator('#people-search button').click();
  const link=admin.page.locator('#people a').filter({hasText:owner.me.display_name||owner.me.username}).first();await link.waitFor({state:'visible'});
  const selected=new URL(await link.getAttribute('href'),admin.artifact.origins.mail);assert.equal(selected.searchParams.get('owner'),owner.me.anchor);
  await link.click();await admin.page.locator('.mail-management').waitFor({state:'visible'});
  assert.ok((await admin.page.locator('#person').innerText()).includes(owner.me.username));
  const fresh=await view(admin,owner.me.anchor);assert.ok(fresh.view.policy.max_additional>fresh.view.mailboxes.filter(box=>box.kind==='additional').length);
  const form=admin.page.locator('.mail-management > form.profile-form');assert.equal(await form.count(),1);
  const createdPromise=admin.page.waitForResponse(response=>response.request().method()==='POST'&&new URL(response.url()).pathname==='/api/addresses');
  await form.locator('input[name=address]').fill(fixture.addresses.additional);await form.locator('button[type=submit]').click();
  const created=await createdPromise,createdBody=await created.json();saved({status:created.status(),body:createdBody});
  privateState.operations.push({actor:admin.me.anchor,owner:owner.me.anchor,request:created.request().postDataJSON(),response:{status:created.status(),body:createdBody},actual_UI:true});
  const additional=createdBody.mail.mailbox_id;assert.match(additional,/^[a-f0-9-]{36}$/);
  const delegatedCard=admin.page.locator('.mail-management > section.card').filter({has:admin.page.getByRole('heading',{level:3,name:fixture.addresses.additional,exact:true})});
  await delegatedCard.waitFor({state:'visible'});const aliasPromise=admin.page.waitForResponse(response=>response.request().method()==='POST'&&new URL(response.url()).pathname==='/api/addresses');
  await delegatedCard.locator('form input[name=address]').fill(fixture.addresses.alias);await delegatedCard.locator('form button[type=submit]').click();
  const aliasResponse=await aliasPromise,aliasBody=await aliasResponse.json();saved({status:aliasResponse.status(),body:aliasBody});
  privateState.operations.push({actor:admin.me.anchor,owner:owner.me.anchor,request:aliasResponse.request().postDataJSON(),response:{status:aliasResponse.status(),body:aliasBody},actual_UI:true});
  await stableMailbox(owner,additional);privateState.delegated_mailbox_id=additional;
  record('administrator_searches_actual_person_and_creates_additional_mailbox_and_alias_through_UI');
  result.stage='delegated mailbox same-person login';
  await owner.page.goto(owner.artifact.origins.mail+'/',{waitUntil:'domcontentloaded'});await owner.page.locator('.mailbox').first().waitFor({state:'visible'});
  const ownerBoxes=await get(owner,'/api/mailboxes'),index=ownerBoxes.mailboxes.findIndex(box=>box.id===additional);assert.ok(index>=0);
  await owner.page.locator('.mailbox').nth(index).locator('button').click();await owner.page.locator('#messagelist,#messagelist-content').first().waitFor({state:'visible',timeout:45000});
  assert.equal(new URL(owner.page.url()).origin,owner.artifact.origins.webmail);
  const rc=await owner.page.evaluate(()=>({user_id:window.rcmail?.env?.user_id,task:window.rcmail?.env?.task}));assert.equal(rc.task,'mail');assert.ok(rc.user_id);
  privateState.delegated_roundcube_user_id=String(rc.user_id);
  assert.equal((await get(owner,'/api/me')).anchor,owner.me.anchor);
  const peerBoxes=await get(peer,'/api/mailboxes');assert.ok(!peerBoxes.mailboxes.some(box=>box.id===additional));
  record('delegated_independent_mailbox_uses_same_person_IAM_and_is_absent_for_other_person');
  await admin.page.screenshot({path:path.join(output,'administrator-delegation.png'),fullPage:true});
 }else if(mode==='race'){
  assert.ok(owner.initial.view.addresses.some(address=>address.address===fixture.addresses.additional&&address.state==='active'),
   'permissions phase must establish the delegated independent address before racing');
  assert.ok(![owner,peer].some(subject=>subject.initial.view.addresses.some(address=>address.address===fixture.addresses.race)),
   'race address must be unused in both current management views');
  result.stage='actual concurrent address occupancy';
  const requests={owner:operation(await view(owner),'alias.add',owner.primary.id,fixture.addresses.race),peer:operation(await view(peer),'alias.add',peer.primary.id,fixture.addresses.race)};
  const responses=await Promise.all([post(owner,requests.owner),post(peer,requests.peer)]);
  for(const response of responses){assert.equal(response.status,200);assert.equal(response.body.audit,'saved');}
  assert.deepEqual(responses.map(response=>response.body.directory).sort(),['conflict','saved']);
  const winner=responses[0].body.directory==='saved'?'owner':'peer',loser=winner==='owner'?'peer':'owner';
  saved(await post(subjects[winner],requests[winner]));
  const replayConflict=await post(subjects[loser],requests[loser]);assert.equal(replayConflict.status,200);assert.equal(replayConflict.body.directory,'conflict');
  const visible=await Promise.all([view(owner),view(peer)]);
  const active=visible.flatMap(value=>value.view.addresses.filter(address=>address.address===fixture.addresses.race&&address.state==='active'));
  assert.equal(active.length,1);assert.equal(active[0].mailbox_id,subjects[winner].primary.id);
  await stableMailbox(subjects[winner],subjects[winner].primary.id);
  privateState.race={winner,loser,requests};record('two_actual_people_compete_for_one_address_and_exact_replay_preserves_one_owner');
  result.stage='existing primary and independent claim conflicts';
  for(const address of [subjects[winner].primary.default_address,fixture.addresses.additional]){
   const denied=await post(subjects[loser],operation(await view(subjects[loser]),'alias.add',subjects[loser].primary.id,address));
   assert.equal(denied.status,200);assert.equal(denied.body.directory,'conflict');
  }
  const altered=await post(subjects[winner],{...requests[winner],address:fixture.addresses.alias});
  assert.equal(altered.status,200);assert.ok(['conflict','denied'].includes(altered.body.directory));
  record('existing_primary_independent_address_and_changed_operation_replay_cannot_change_ownership');
 }else{
  result.stage='actual committed address response loss';
  assert.match(fixture.recovery.mailbox_id,/^[a-f0-9-]{36}$/);
  assert.match(fixture.recovery.address,/^r091[-a-z0-9_]+@nan\.hlong\.wang$/);
  const selected=owner.initial.view.mailboxes.find(box=>box.id===fixture.recovery.mailbox_id);assert.ok(selected);
  assert.ok(!owner.initial.view.addresses.some(address=>address.address===fixture.recovery.address));
  let captured,replays=0;
  let captureResolve,captureReject;const captureDone=new Promise((resolve,reject)=>{captureResolve=resolve;captureReject=reject;});
  await owner.context.route(owner.artifact.origins.mail+'/api/addresses',async route=>{
   if(route.request().method()!=='POST')return route.continue();
   try{
    const request=route.request().postDataJSON();
    if(!captured){
     assert.equal(request.action,'alias.add');assert.equal(request.mailbox_id,selected.id);assert.equal(request.address,fixture.recovery.address);
      // Playwright's Node-side route.fetch does not use Chromium's exact
      // fixture hostname mapping. Forward this one original UI request through
      // the same fixed-IP, CA/hostname/leaf-verified helper as other API probes.
      const actualURL=new URL(route.request().url()),headers=await route.request().allHeaders();
      assert.equal(actualURL.origin,owner.artifact.origins.mail);assert.equal(actualURL.pathname,'/api/addresses');assert.equal(actualURL.search,'');
      assert.equal(headers.cookie,owner.cookie);assert.equal(headers.origin,owner.artifact.origins.mail);
      const response=await httpsRequest(owner,'POST','/api/addresses',route.request().postData(),headers.origin);saved(response);captured=request;
      privateState.operations.push({actor:owner.me.anchor,owner:owner.me.anchor,request,response,actual_UI:true,response_lost_after_actual_commit:true});
     // The backend result is observed, never substituted. Only its delivery
     // to this browser is interrupted, leaving a real durable directory write.
     await route.abort('failed');captureResolve();
    }else{
     assert.deepEqual(request,captured);replays++;await route.continue();
    }
   }catch(error){await route.abort().catch(()=>{});captureReject(error);}
  });
  const card=owner.page.locator('.mail-management > section.card').filter({has:owner.page.getByRole('heading',{level:3,name:selected.default_address,exact:true})});
  await card.locator('form input[name=address]').fill(fixture.recovery.address);await card.locator('form button[type=submit]').click();
  let captureTimer;try{await Promise.race([captureDone,new Promise((_,reject)=>{captureTimer=setTimeout(()=>reject(new Error('actual committed response was not observed')),30000);})]);}finally{clearTimeout(captureTimer);}
  await owner.page.locator('.mail-management').getByRole('button',{name:'Retry request',exact:true}).waitFor({state:'visible'});
  assert.ok((await owner.page.locator('#notice').getAttribute('class')).includes('error'));
  const pendingUntil=Date.now()+30000;let pending;
  while(Date.now()<pendingUntil){const list=await get(owner,'/api/mailboxes');pending=list.mailboxes.find(box=>box.id===selected.id);if(pending?.status==='pending')break;await new Promise(resolve=>setTimeout(resolve,200));}
  assert.equal(pending?.status,'pending');
  const startDenied=await owner.page.evaluate(async id=>{const r=await fetch('/api/webmail/start',{method:'POST',headers:{'Content-Type':'application/x-www-form-urlencoded'},body:new URLSearchParams({mailbox_id:id})});return {status:r.status,body:await r.json()};},selected.id);
  assert.equal(startDenied.status,401);assert.equal(startDenied.body.error,'credential-denied');
  privateState.recovery={mailbox_id:selected.id,address:fixture.recovery.address,request:captured,pending_status:pending.status,credential_issuance:startDenied};
  await fs.writeFile(path.join(secretDir,'pending.json'),JSON.stringify(privateState),{mode:0o600,flag:'wx'});
  record('actual_AD_commit_with_lost_reply_is_retryable_and_unready_mailbox_cannot_issue_new_access');
  result.stage='awaiting owned runtime recovery';
  await fs.writeFile(path.join(output,'waiting-for-runtime.json'),JSON.stringify({waiting:true,private_state:'private/pending.json'}),{mode:0o600,flag:'wx'});
  console.log(JSON.stringify({waiting_for_owned_DMS_resume_and_same_PG_Mail_restart:true}));
  const remainingRecent=240000-(Date.now()-Date.parse(owner.artifact.captured_at));assert.ok(remainingRecent>30000);
  const until=Date.now()+Math.min(180000,remainingRecent);let resumed=false;
  while(Date.now()<until){
   try{const signal=await privateJSON(path.join(output,'resume.json'));assert.equal(signal.action,'resume-complete');assert.equal(signal.operation_id,captured.operation_id);resumed=true;break;}
   catch(error){if(error.code!=='ENOENT')throw error;}
   await new Promise(resolve=>setTimeout(resolve,250));
  }
  assert.equal(resumed,true,'owned runtime recovery did not finish in its bounded window');
  result.stage='actual immutable retry and downstream convergence';
  const responsePromise=owner.page.waitForResponse(response=>response.request().method()==='POST'&&new URL(response.url()).pathname==='/api/addresses');
  await owner.page.locator('.mail-management').getByRole('button',{name:'Retry request',exact:true}).click();
  const response=await responsePromise,body=await response.json();saved({status:response.status(),body});assert.equal(replays,1);
  privateState.operations.push({actor:owner.me.anchor,owner:owner.me.anchor,request:response.request().postDataJSON(),response:{status:response.status(),body},actual_UI:true});
  await stableMailbox(owner,selected.id);
  const after=await view(owner);assert.equal(after.view.mailboxes.length,owner.initial.view.mailboxes.length);
  assert.equal(after.view.addresses.filter(address=>address.address===fixture.recovery.address&&address.state==='active').length,1);
  await owner.page.goto(owner.artifact.origins.mail+'/',{waitUntil:'domcontentloaded'});
  await owner.page.locator('.mailbox').first().waitFor({state:'visible'});
  const list=await get(owner,'/api/mailboxes'),index=list.mailboxes.findIndex(box=>box.id===selected.id);assert.ok(index>=0);
  await owner.page.locator('.mailbox').nth(index).locator('button').click();await owner.page.locator('#messagelist,#messagelist-content').first().waitFor({state:'visible',timeout:45000});
  assert.equal(new URL(owner.page.url()).origin,owner.artifact.origins.webmail);
  const publicUserID=await owner.page.evaluate(()=>window.rcmail?.env?.user_id);
  assert.equal(typeof publicUserID,'string');assert.ok(publicUserID.length>0&&publicUserID.length<=128);
  privateState.recovery.roundcube_user_id=publicUserID;
  record('same_operation_replay_after_real_runtime_restart_converges_once_and_opens_actual_Roundcube');
 }
 for(const [role,subject] of Object.entries(subjects))privateState.subjects[role].after=await view(subject);
 await fs.writeFile(path.join(secretDir,'state.json'),JSON.stringify(privateState),{mode:0o600,flag:'wx'});
 result.private_state='private/state.json';result.success=true;
}catch(error){result.failure={stage:result.stage,type:error?.name||'Error'};
 // Keep failing operation context privately; never emit raw cookies or bodies.
 await fs.writeFile(path.join(secretDir,'failure-state.json'),JSON.stringify(privateState),{mode:0o600,flag:'wx'}).catch(()=>{});
 await fs.writeFile(path.join(secretDir,'failure-debug.json'),JSON.stringify({stage:result.stage,message:String(error?.message||''),stack:String(error?.stack||'')}),{mode:0o600,flag:'wx'}).catch(()=>{});
}finally{
 await browser?.close();await fs.writeFile(path.join(output,'result.json'),JSON.stringify(result,null,2),{mode:0o600,flag:'wx'});console.log(JSON.stringify(result));
}
if(!result.success)process.exitCode=1;
