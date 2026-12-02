// TEST_CASES: MAILMOD-T-091
// Fresh browser attempt for the controlled actual-directory recycled identity.
// The guest helper independently proves that this new password binds to LDAP
// and that the new production anchor differs from the deleted person.
import assert from 'node:assert/strict';
import crypto from 'node:crypto';
import fs from 'node:fs/promises';
import https from 'node:https';
import path from 'node:path';
import tls from 'node:tls';
import {chromium} from '@playwright/test';

const [inputFile,output]=process.argv.slice(2);
assert.ok(inputFile&&output&&process.argv.length===4&&path.isAbsolute(inputFile)&&path.isAbsolute(output));
const stat=await fs.lstat(inputFile);assert.ok(stat.isFile()&&!stat.isSymbolicLink()&&stat.size<1024*1024);
assert.equal(stat.mode&0o777,0o600);assert.equal((await fs.lstat(path.dirname(inputFile))).mode&0o777,0o700);
const input=JSON.parse(await fs.readFile(inputFile));
assert.equal(input.username,'nan_mail_delete');assert.equal(input.provider,'casdoor');assert.ok(input.password.length>=24);
for(const key of ['old_anchor','expected_new_anchor','old_mailbox_id'])assert.match(input[key],/^[a-f0-9-]{36}$/);
assert.notEqual(input.old_anchor,input.expected_new_anchor);
const origins={portal:input.portal_origin,mail:input.mail_origin,webmail:input.webmail_origin,iam:input.iam_issuer};
for(const [key,host]of Object.entries({portal:'portal',mail:'mail',webmail:'webmail',iam:'auth'}))assert.equal(origins[key],'https://'+host+'.nan.hlong.wang:10000');
const allowed=new Set(Object.values(origins)),leaf=new crypto.X509Certificate(input.leaf_pem);
await fs.mkdir(output,{mode:0o700});const secret=path.join(output,'private');await fs.mkdir(secret,{mode:0o700});
const result={schema:'anas.mail-recycled-browser/v1',test_case:'MAILMOD-T-091',success:false,stage:'TLS',checks:[],
 script_sha256:crypto.createHash('sha256').update(await fs.readFile(new URL(import.meta.url))).digest('hex'),
 credential_values_or_hashes_emitted:false};
const proof={schema:'anas.mail-recycled-browser/v1',success:false,old_anchor:input.old_anchor,expected_new_anchor:input.expected_new_anchor,old_mailbox_id:input.old_mailbox_id};
const record=name=>{result.checks.push(name);console.log(JSON.stringify({check:name}));};
function verifiedGet(origin,pathname='/'){
 return new Promise((resolve,reject)=>{
  const u=new URL(origin),request=https.get({hostname:'127.0.0.1',port:10000,path:pathname,servername:u.hostname,headers:{Host:u.host},
   ca:input.ca_pem,rejectUnauthorized:true,checkServerIdentity:(_name,certificate)=>{
    const error=tls.checkServerIdentity(u.hostname,certificate);if(error)return error;
    if(new crypto.X509Certificate(certificate.raw).fingerprint256!==leaf.fingerprint256)return new Error('actual TLS leaf changed');
   }},response=>{response.resume();resolve(response.statusCode);});
  request.on('error',reject);request.setTimeout(10000,()=>request.destroy(new Error('bounded TLS timeout')));
 });
}
let browser,page;
try{
 for(const origin of allowed)assert.ok([200,302,303,401].includes(await verifiedGet(origin)));
 assert.equal(await verifiedGet(origins.mail,'/healthz'),200);
 assert.equal(await verifiedGet(origins.mail,'/api/me'),401);
 record('actual_CA_hostnames_and_leaf_verified_while_Mail_is_live');
 const pin=crypto.createHash('sha256').update(leaf.publicKey.export({type:'spki',format:'der'})).digest('base64');
 browser=await chromium.launch({headless:true,...(process.env.MAIL_FORMAL_CHROME_EXECUTABLE?{executablePath:process.env.MAIL_FORMAL_CHROME_EXECUTABLE}:{}),
  args:['--no-proxy-server','--host-resolver-rules='+[...allowed].map(origin=>'MAP '+new URL(origin).hostname+' 127.0.0.1').join(', '),'--ignore-certificate-errors-spki-list='+pin]});
 const context=await browser.newContext({serviceWorkers:'block'});assert.deepEqual(await context.cookies(),[]);
 await context.route('**/*',route=>{const u=new URL(route.request().url());return allowed.has(u.origin)&&!u.username&&!u.password?route.continue():route.abort();});
 let passwordPosts=0,leak=false;
 context.on('request',request=>{const u=new URL(request.url()),body=request.postData()||'';
  if(body.includes(input.password)||[...new URLSearchParams(body).values()].includes(input.password)){passwordPosts++;if(u.origin!==origins.iam)leak=true;}});
 page=await context.newPage();page.setDefaultTimeout(30000);page.setDefaultNavigationTimeout(60000);
 result.stage='fresh actual IAM attempt';
 await page.goto(origins.portal+'/login?lang=en',{waitUntil:'domcontentloaded'});
 let username;
 for(let attempt=0;attempt<100&&!username;attempt++){
  for(const selector of ['.login-username-input input','input.login-username-input','form#normal_login input#input','input[name=username]','input[type=text]']){
   const candidate=page.locator(selector).first();if(await candidate.isVisible().catch(()=>false)){username=candidate;break;}}
  if(!username)await page.waitForTimeout(300);
 }
 assert.ok(username);assert.equal(new URL(page.url()).origin,origins.iam);
 await username.fill(input.username);await page.locator('input[type=password]').first().fill(input.password);
 const responsePromise=page.waitForResponse(response=>new URL(response.url()).origin===origins.iam&&new URL(response.url()).pathname==='/api/login'&&response.request().method()==='POST');
 await username.locator('xpath=ancestor::form[1]').locator('button[type=submit],input[type=submit]').first().click();
 const response=await responsePromise,body=await response.json();
 await fs.writeFile(path.join(secret,'actual-IAM-response.json'),JSON.stringify({status:response.status(),body}),{mode:0o600,flag:'wx'});
 assert.ok(passwordPosts>=1&&!leak);
 assert.ok([200,401,403].includes(response.status()));assert.equal(body.status,'error');
 const message=String(body.msg||body.message||'').trim();
 const credentialRejected=message==='password or code is incorrect';
 const identityRejected=/forbidden|disabled|deleted|quarantin|identity conflict|not permitted/i.test(message)
  && !/incorrect password|invalid password|wrong password|password is incorrect|password or code is incorrect/i.test(message);
 assert.ok(credentialRejected||identityRejected,'known actual IAM denial required');
 assert.equal(new URL(page.url()).origin,origins.iam);
 const cookies=await context.cookies();assert.ok(!cookies.some(cookie=>cookie.domain===new URL(origins.mail).hostname&&cookie.name==='__Host-anas-mail-session'));
 // A generic credential error is only a browser observation. The guest must
 // separately prove a live valid LDAP identity, the retained forbidden old IAM
 // anchor, and every old mailbox invariant. Watcher diagnostics are separate.
 proof.actual_login_status=response.status();proof.iam_login_rejected=true;
 proof.iam_rejection_class=credentialRejected?'credential_rejected':'identity_policy_rejected';
 proof.explicit_identity_denial=identityRejected;proof.no_old_cookies_imported=true;proof.no_Go_session_issued=true;
 record('actual_IAM_rejects_recycled_username_in_fresh_cookie_empty_context');
 record('new_directory_password_sent_only_to_IAM_and_no_old_Mail_session_imported_or_issued');
 proof.success=true;result.success=true;
}catch(error){
 result.failure={stage:result.stage,type:error?.name||'Error'};
 await fs.writeFile(path.join(secret,'failure-debug.json'),JSON.stringify({message:String(error?.message||''),stack:String(error?.stack||'')}),{mode:0o600,flag:'wx'}).catch(()=>{});
 if(page)try{const file=path.join(secret,'failure.png');await page.screenshot({path:file,mask:[page.locator('input')],fullPage:true});await fs.chmod(file,0o600);}catch{}
}finally{
 await browser?.close();await fs.writeFile(path.join(secret,'proof.json'),JSON.stringify(proof),{mode:0o600,flag:'wx'});
 await fs.writeFile(path.join(output,'result.json'),JSON.stringify(result,null,2),{mode:0o600,flag:'wx'});console.log(JSON.stringify(result));
}
if(!result.success)process.exitCode=1;
