// TEST_CASES: MAILMOD-T-087
// Real IAM/Go/Roundcube acquisition for restore fencing. No credential is minted
// by this test, and only the production Roundcube creates the signed challenge.
import assert from 'node:assert/strict';
import crypto from 'node:crypto';
import fs from 'node:fs/promises';
import https from 'node:https';
import path from 'node:path';
import tls from 'node:tls';
import {chromium} from '@playwright/test';

const [mode,inputFile,output]=process.argv.slice(2);
assert.ok(['capture','login'].includes(mode)&&inputFile&&output&&process.argv.length===5);
async function privateFile(file){
 assert.ok(path.isAbsolute(file));
 const stat=await fs.lstat(file),parent=await fs.lstat(path.dirname(file));
 assert.ok(stat.isFile()&&!stat.isSymbolicLink()&&stat.size<1024*1024);
 assert.equal(stat.mode&0o777,0o600);assert.equal(parent.mode&0o777,0o700);
 return JSON.parse(await fs.readFile(file,'utf8'));
}
const input=await privateFile(inputFile);
assert.ok(['casdoor','llng'].includes(input.provider));
assert.ok(typeof input.password==='string'&&input.password.length>=8);
assert.ok(typeof input.username==='string'&&input.username.length>0);
const domain=input.domain||'nan.hlong.wang';
assert.equal(domain,'nan.hlong.wang','this acceptance runner is limited to the authorized domain');
const origins={mail:input.mail_origin,webmail:input.webmail_origin,portal:input.portal_origin,iam:input.iam_issuer};
for(const [kind,host] of Object.entries({mail:'mail',webmail:'webmail',portal:'portal',iam:'auth'})){
 assert.equal(origins[kind],`https://${host}.${domain}:10000`);
}
if(input.mailbox_id)assert.match(input.mailbox_id,/^[a-f0-9-]{36}$/);
assert.ok(path.isAbsolute(output));await fs.mkdir(output,{mode:0o700});
assert.equal((await fs.lstat(output)).mode&0o777,0o700);
const secretDir=path.join(output,'private');await fs.mkdir(secretDir,{mode:0o700});
const allowed=new Set(Object.values(origins)),leaf=new crypto.X509Certificate(input.leaf_pem);
for(const origin of allowed)assert.ok(leaf.checkHost(new URL(origin).hostname));
const result={schema:'anas.mail-restore-browser/v1',success:false,mode,provider:input.provider,
 test_case:'MAILMOD-T-087',stage:'TLS',checks:[],credential_values_or_hashes_emitted:false,
 script_sha256:crypto.createHash('sha256').update(await fs.readFile(new URL(import.meta.url))).digest('hex')};
const record=name=>{result.checks.push(name);console.log(JSON.stringify({check:name}));};
function verifiedGet(origin,pathname='/'){
 return new Promise((resolve,reject)=>{
  const u=new URL(origin);const request=https.get({hostname:'127.0.0.1',port:10000,path:pathname,
   servername:u.hostname,ca:input.ca_pem,rejectUnauthorized:true,
   checkServerIdentity:(_name,cert)=>{const error=tls.checkServerIdentity(u.hostname,cert);if(error)return error;
    if(new crypto.X509Certificate(cert.raw).fingerprint256!==leaf.fingerprint256)return new Error('fixture TLS identity changed');},
   headers:{Host:u.host}},response=>{response.resume();resolve(response.statusCode);});
  request.on('error',reject);request.setTimeout(10000,()=>request.destroy(new Error('TLS timeout')));
 });
}
let browser,page,context;
try{
 assert.equal(await verifiedGet(origins.mail,'/healthz'),200);
 for(const origin of allowed)assert.ok([200,302,303,401].includes(await verifiedGet(origin)));
 record('actual_CA_hostname_and_exact_leaf_verified');
 const pin=crypto.createHash('sha256').update(leaf.publicKey.export({type:'spki',format:'der'})).digest('base64');
 browser=await chromium.launch({headless:true,
  ...(process.env.MAIL_FORMAL_CHROME_EXECUTABLE?{executablePath:process.env.MAIL_FORMAL_CHROME_EXECUTABLE}:{}),
  args:['--no-proxy-server','--host-resolver-rules='+[...allowed].map(origin=>'MAP '+new URL(origin).hostname+' 127.0.0.1').join(', '),
   '--ignore-certificate-errors-spki-list='+pin]});
 async function newContext(){
  const c=await browser.newContext({serviceWorkers:'block'});
  await c.route('**/*',route=>{const u=new URL(route.request().url());
   return allowed.has(u.origin)&&!u.username&&!u.password?route.continue():route.abort();});
  return c;
 }
 context=await newContext();page=await context.newPage();
 page.setDefaultTimeout(30000);page.setDefaultNavigationTimeout(60000);
 let passwordPosts=0,leak=false;
 context.on('request',request=>{
  const body=request.postData()||'',u=new URL(request.url());
  if(body.includes(input.password)||[...new URLSearchParams(body).values()].includes(input.password)){
   passwordPosts++;if(u.origin!==origins.iam)leak=true;
  }
 });
 result.stage='fresh actual IAM login';
 await page.goto(origins.portal+'/login',{waitUntil:'domcontentloaded'});
 const selectors=input.provider==='llng'?['input[name="user"]']:['.login-username-input input','input.login-username-input','form#normal_login input#input','input[name="username"]','input[type="text"]'];
 let user;
 for(let attempt=0;attempt<100&&!user;attempt++){
  for(const selector of selectors){const candidate=page.locator(selector).first();if(await candidate.isVisible().catch(()=>false)){user=candidate;break;}}
  if(!user)await page.waitForTimeout(300);
 }
 assert.ok(user);assert.equal(new URL(page.url()).origin,origins.iam);
 await user.fill(input.username);await page.locator('input[type="password"]').first().fill(input.password);
 await user.locator('xpath=ancestor::form[1]').locator('button[type="submit"],input[type="submit"]').first().click();
 await page.waitForURL(url=>url.origin===origins.portal,{waitUntil:'domcontentloaded',timeout:60000});
 await page.waitForFunction(async()=>{const response=await fetch('/api/me',{cache:'no-store'});return response.status===200;});
 assert.ok(passwordPosts>=1&&!leak);record('fresh_directory_IAM_login_succeeds_without_old_IAM_cookies');
 result.stage='actual Portal to Go';
 await page.waitForFunction(()=>document.body.dataset.page==='home');
 await page.waitForFunction(mailOrigin=>Array.from(document.querySelectorAll('a[href]')).some(link=>{
  try{const u=new URL(link.href);return u.origin===mailOrigin&&u.pathname==='/'&&!u.username&&!u.password&&!u.hash&&
   [...u.searchParams.keys()].every(key=>key==='lang')&&link.getClientRects().length>0;}catch{return false;}
 }),origins.mail,{timeout:30000});
 const links=page.locator('a[href]');let entry;
 for(let index=0;index<await links.count();index++){
  const link=links.nth(index),href=await link.getAttribute('href');let u;try{u=new URL(href,origins.portal);}catch{continue;}
  if(u.origin===origins.mail&&u.pathname==='/'&&!u.username&&!u.password&&!u.hash&&[...u.searchParams.keys()].every(key=>key==='lang')){entry=link;break;}
 }
 assert.ok(entry);await entry.waitFor({state:'visible'});
 if(await entry.getAttribute('target')==='_blank'){const opened=context.waitForEvent('page');await entry.click();page=await opened;}
 else await entry.click();
 await page.locator('.mailbox').first().waitFor({state:'visible',timeout:60000});
 const view=await page.evaluate(async()=>{const response=await fetch('/api/mailboxes',{cache:'no-store'});return {status:response.status,body:await response.json()};});
 assert.equal(view.status,200);assert.ok(Array.isArray(view.body.mailboxes));
 const index=view.body.mailboxes.findIndex(box=>box.status==='ready'&&(!input.mailbox_id||box.id===input.mailbox_id));
 assert.ok(index>=0,'selected mailbox is not ready');const box=view.body.mailboxes[index];
 assert.match(box.id,/^[a-f0-9-]{36}$/);record('fresh_Go_session_has_current_ready_mailbox');
 const before=passwordPosts;
 result.stage='actual Roundcube login';
 await page.locator('.mailbox').nth(index).locator('button').click();
 await page.locator('#messagelist,#messagelist-content').first().waitFor({state:'visible',timeout:45000});
 assert.equal(new URL(page.url()).origin,origins.webmail);
 const rc=await page.evaluate(()=>({task:window.rcmail?.env?.task,user:!!window.rcmail?.env?.user_id}));
 assert.equal(rc.task,'mail');assert.equal(rc.user,true);assert.equal(passwordPosts,before);assert.equal(leak,false);
 record('fresh_Roundcube_mailbox_opens_through_actual_passwordless_handoff');
 const mailHost=new URL(origins.mail).hostname,rcHost=new URL(origins.webmail).hostname;
 const cookies=(await context.cookies()).filter(cookie=>
  cookie.domain===mailHost&&cookie.name==='__Host-anas-mail-session'||
  cookie.domain===rcHost&&['__Host-anas-webmail','__Host-anas-webmail-auth'].includes(cookie.name));
 const go=cookies.filter(cookie=>cookie.domain===mailHost&&cookie.name==='__Host-anas-mail-session');
 assert.equal(go.length,1);assert.ok(go[0].secure&&go[0].httpOnly&&go[0].path==='/');
 assert.ok(cookies.some(cookie=>cookie.domain===rcHost&&cookie.name==='__Host-anas-webmail'));
 assert.ok(cookies.every(cookie=>cookie.secure&&cookie.httpOnly));
 let challenge=null;
 if(mode==='capture'){
  result.stage='separate real Roundcube challenge';
  // plugin.anas_begin kills its current RC session. A second independent
  // browser context protects the previously authenticated RC cookie oracle.
  const challengeContext=await newContext();await challengeContext.addCookies(go);
  const challengePage=await challengeContext.newPage();
  challengePage.setDefaultTimeout(30000);challengePage.setDefaultNavigationTimeout(45000);
  let resolveChallenge,rejectChallenge;
  const captured=new Promise((resolve,reject)=>{resolveChallenge=resolve;rejectChallenge=reject;});
  const timer=setTimeout(()=>rejectChallenge(new Error('actual challenge did not arrive')),45000);
  await challengeContext.route(origins.mail+'/webmail/continue',async route=>{
   try{
    const request=route.request();assert.equal(request.method(),'POST');
    const headers=request.headers();assert.equal(headers.origin,origins.webmail);assert.equal(headers.referer,origins.webmail+'/');
    const pairs=[...new URLSearchParams(request.postData()||'').entries()];assert.equal(pairs.length,4);
    const fields=Object.fromEntries(pairs);assert.deepEqual(Object.keys(fields).sort(),['browser_state','issued_at','mailbox_id','signature']);
    assert.equal(fields.mailbox_id,box.id);assert.match(fields.browser_state,/^[A-Za-z0-9_-]{43}$/);
    assert.match(fields.issued_at,/^[0-9]{10}$/);assert.match(fields.signature,/^[a-f0-9]{64}$/);
    await route.fulfill({status:200,contentType:'text/plain',body:'Private test challenge captured.'});resolveChallenge(fields);
   }catch(error){await route.abort().catch(()=>{});rejectChallenge(error);}
  });
  await challengePage.goto(origins.mail+'/',{waitUntil:'domcontentloaded'});
  await challengePage.locator('.mailbox').nth(index).locator('button').click();
  challenge=await captured;clearTimeout(timer);await challengeContext.close();
  record('unmodified_Roundcube_signed_challenge_captured_before_Go_issuance');
 }
 const privateArtifact={schema:'anas.mail-restore-private/v1',provider:input.provider,origins,
  ca_pem:input.ca_pem,leaf_pem:input.leaf_pem,captured_at:new Date().toISOString(),cookies,
  mailbox_id:box.id,challenge};
 await fs.writeFile(path.join(secretDir,'browser.json'),JSON.stringify(privateArtifact),{mode:0o600,flag:'wx'});
 result.private_artifact='private/browser.json';result.only_Go_and_Roundcube_cookies_retained=true;
 result.actual_personnel_password_submissions=passwordPosts;result.success=true;
}catch(error){
 // Assertion messages and browser URLs can contain private fields. Keep the
 // public failure bounded to the stage and class; never serialize exceptions.
 result.failure={stage:result.stage,type:error?.name||'Error'};
 await fs.writeFile(path.join(secretDir,'failure-debug.json'),JSON.stringify({stage:result.stage,
  message:String(error?.message||''),stack:String(error?.stack||'')}),{mode:0o600,flag:'wx'}).catch(()=>{});
 if(page){try{const file=path.join(secretDir,'failure.png');await page.screenshot({path:file,mask:[page.locator('input')],fullPage:true});await fs.chmod(file,0o600);}catch{}}
}finally{
 await browser?.close();await fs.writeFile(path.join(output,'result.json'),JSON.stringify(result,null,2),{mode:0o600,flag:'wx'});
 console.log(JSON.stringify(result));
}
if(!result.success)process.exitCode=1;
