// TEST_CASES: MAILMOD-T-118
// Normal Mail-only owner, peer or administrator login for isolated T118 recipient-result observation.
// Authentication, TLS, source-request blocking and original140-second owner window are unchanged.
import assert from 'node:assert/strict';
import crypto from 'node:crypto';
import fs from 'node:fs/promises';
import https from 'node:https';
import path from 'node:path';
import tls from 'node:tls';
import {chromium} from '@playwright/test';

const [inputFile,output]=process.argv.slice(2),started=Date.now();
const result={schema:'anas.mail-outbound-delivery-role-capture/v1',test_case:'MAILMOD-T-118',
 success:false,stage:'input',checks:[],credential_values_or_hashes_emitted:false,
 native_or_Roundcube_capture:false,source_configuration_changed:false,
 boundary:'Normal Portal to LLNG to Mail login only; no mailbox-ready, native, Roundcube or source-recovery pass.'};
const audit={outside_attempts_blocked:0,non_authentication_write_attempts_blocked:0,
 personnel_password_posts_to_IAM:0,password_outside_IAM:false,password_in_console:false,
 source_status_requests:0,source_poll_or_notification_requests:0};
let input,browser,page,context,privateDir,outputCreated=false,loginPending=false;
const record=value=>result.checks.push(value);
const failureType=error=>['AssertionError','TimeoutError','SyntaxError','Error'].includes(error?.name)?error.name:'Error';
async function privateFile(file){
 assert.ok(path.isAbsolute(file));assert.equal(await fs.realpath(file),file);
 const stat=await fs.lstat(file),parent=await fs.lstat(path.dirname(file));
 assert.ok(stat.isFile()&&!stat.isSymbolicLink()&&stat.nlink===1&&stat.size<=1024*1024);
 assert.equal(stat.mode&0o777,0o600);assert.equal(parent.mode&0o777,0o700);
 return JSON.parse(await fs.readFile(file,'utf8'));
}
function hasPassword(value){
 if(!input?.password)return false;
 if(value.includes(input.password)||value.includes(encodeURIComponent(input.password)))return true;
 try{return [...new URLSearchParams(value).values()].includes(input.password);}catch{return false;}
}
function verifiedGet(origin,pathname){
 return new Promise((resolve,reject)=>{
  const host=new URL(origin),leaf=new crypto.X509Certificate(input.leaf_pem);
  const request=https.get({hostname:'127.0.0.1',port:10000,path:pathname,servername:host.hostname,
   ca:input.ca_pem,rejectUnauthorized:true,headers:{Host:host.host},
   checkServerIdentity:(_name,certificate)=>tls.checkServerIdentity(host.hostname,certificate)||
    (new crypto.X509Certificate(certificate.raw).fingerprint256===leaf.fingerprint256?undefined:new Error('TLS identity differs'))},
   response=>{response.resume();resolve(response.statusCode);});
  request.on('error',reject);request.setTimeout(10000,()=>request.destroy(new Error('TLS request elapsed')));
 });
}
async function closeBrowser(){
 if(!browser)return;
 let timer;
 try{await Promise.race([browser.close(),new Promise((_,reject)=>{timer=setTimeout(()=>reject(new Error('browser close elapsed')),5000);})]);}
 catch{result.success=false;result.browser_cleanup_failed=true;}
 finally{clearTimeout(timer);}
}
try{
 assert.ok(inputFile&&output&&process.argv.length===4);
 assert.ok(path.isAbsolute(output));assert.equal(await fs.realpath(path.dirname(output)),path.dirname(output));
 await fs.mkdir(output,{mode:0o700});outputCreated=true;
 privateDir=path.join(output,'private');await fs.mkdir(privateDir,{mode:0o700});
 result.script_sha256=crypto.createHash('sha256').update(await fs.readFile(new URL(import.meta.url))).digest('hex');
 input=await privateFile(inputFile);
 assert.equal(input.provider,'llng');assert.equal(input.domain||'nan.hlong.wang','nan.hlong.wang');
 assert.ok(['nan_mail_user','nan_mail_peer','nan_mail_admin'].includes(input.username));
  assert.ok(['owner','peer','admin'].includes(input.role));
  assert.equal(input.username,{owner:'nan_mail_user',peer:'nan_mail_peer',admin:'nan_mail_admin'}[input.role]);
 assert.ok(typeof input.password==='string'&&input.password.length>=8);
 const origins={portal:input.portal_origin,iam:input.iam_issuer,mail:input.mail_origin};
 assert.equal(origins.portal,'https://portal.nan.hlong.wang:10000');
 assert.ok(origins.iam==='https://auth.nan.hlong.wang:10000'||origins.iam==='https://auth.nan.hlong.wang:10000/');
 origins.iam='https://auth.nan.hlong.wang:10000';
 assert.equal(origins.mail,'https://mail.nan.hlong.wang:10000');
 const allowed=new Set(Object.values(origins)),leaf=new crypto.X509Certificate(input.leaf_pem);
 for(const origin of allowed)assert.ok(leaf.checkHost(new URL(origin).hostname));
 result.stage='TLS';
 assert.equal(await verifiedGet(origins.mail,'/healthz'),200);
 for(const origin of allowed)assert.ok([200,302,303,401].includes(await verifiedGet(origin,'/')));
 record('actual_CA_hostname_and_exact_leaf_verified');
 const pin=crypto.createHash('sha256').update(leaf.publicKey.export({type:'spki',format:'der'})).digest('base64');
 browser=await chromium.launch({headless:true,
  ...(process.env.MAIL_FORMAL_CHROME_EXECUTABLE?{executablePath:process.env.MAIL_FORMAL_CHROME_EXECUTABLE}:{}),
  args:['--no-proxy-server','--host-resolver-rules='+[...allowed].map(origin=>'MAP '+new URL(origin).hostname+' 127.0.0.1').join(', '),
   '--ignore-certificate-errors-spki-list='+pin]});
 context=await browser.newContext({serviceWorkers:'block'});
 context.setDefaultTimeout(30000);context.setDefaultNavigationTimeout(60000);
 await context.route('**/*',route=>{
  const request=route.request(),url=new URL(request.url()),body=request.postData()||'';
  if(!allowed.has(url.origin)||url.username||url.password){audit.outside_attempts_blocked++;return route.abort();}
  if(hasPassword(request.url())||hasPassword(body)&&!(request.method()==='POST'&&url.origin===origins.iam)){
   audit.password_outside_IAM=true;return route.abort();
  }
  if(url.origin===origins.mail&&url.pathname==='/api/ingress'){audit.source_status_requests++;return route.abort();}
  if(/\/(?:poll|claim|notifications?)(?:\/|$)/i.test(url.pathname)){
   audit.source_poll_or_notification_requests++;return route.abort();
  }
  if(request.method()==='GET')return route.continue();
  if(request.method()==='POST'&&url.origin===origins.iam&&loginPending){
   if(hasPassword(body))audit.personnel_password_posts_to_IAM++;
   return route.continue();
  }
  audit.non_authentication_write_attempts_blocked++;return route.abort();
 });
 context.on('console',message=>{if(hasPassword(message.text()))audit.password_in_console=true;});
 page=await context.newPage();
 result.stage='normal Portal and LLNG login';loginPending=true;
 await page.goto(origins.portal+'/login',{waitUntil:'domcontentloaded'});
 let user;
 for(let attempt=0;attempt<100&&!user;attempt++){
  const candidate=page.locator('input[name="user"]').first();
  if(await candidate.isVisible().catch(()=>false))user=candidate;
  else await page.waitForTimeout(300);
 }
 assert.ok(user);assert.equal(new URL(page.url()).origin,origins.iam);
 await user.fill(input.username);await page.locator('input[type="password"]').first().fill(input.password);
 await user.locator('xpath=ancestor::form[1]').locator('button[type="submit"],input[type="submit"]').first().click();
 await page.waitForURL(url=>url.origin===origins.portal,{waitUntil:'domcontentloaded',timeout:60000});
 await page.waitForFunction(async()=>{const response=await fetch('/api/me',{cache:'no-store'});return response.status===200;});
 assert.ok(audit.personnel_password_posts_to_IAM>=1&&!audit.password_outside_IAM);
 record('normal_directory_IAM_login_without_old_cookies');
 result.stage='normal Portal to Mail entry';
 await page.waitForFunction(()=>document.body.dataset.page==='home');
 await page.waitForFunction(mailOrigin=>[...document.querySelectorAll('a[href]')].some(link=>{
  try{const url=new URL(link.href);return url.origin===mailOrigin&&url.pathname==='/'&&!url.username&&!url.password&&!url.hash&&
   [...url.searchParams.keys()].every(key=>key==='lang')&&link.getClientRects().length>0;}catch{return false;}
 }),origins.mail,{timeout:30000});
 const links=page.locator('a[href]');let entry;
 for(let i=0;i<await links.count();i++){
  const link=links.nth(i),href=await link.getAttribute('href');let url;
  try{url=new URL(href,origins.portal);}catch{continue;}
  if(url.origin===origins.mail&&url.pathname==='/'&&!url.username&&!url.password&&!url.hash&&[...url.searchParams.keys()].every(key=>key==='lang')){entry=link;break;}
 }
 assert.ok(entry);await entry.waitFor({state:'visible'});
 if(await entry.getAttribute('target')==='_blank'){const opened=context.waitForEvent('page');await entry.click();page=await opened;}
 else await entry.click();
 await page.waitForURL(url=>url.origin===origins.mail&&url.pathname==='/',{waitUntil:'domcontentloaded',timeout:60000});
 await page.waitForFunction(async mailOrigin=>{
  if(location.origin!==mailOrigin)return false;
  const response=await fetch('/api/me',{cache:'no-store'});return response.status===200;
 },origins.mail,{timeout:60000});
 result.stage='actual Mail role and person session';
 const who=await page.evaluate(async()=>{
  const read=async endpoint=>{const response=await fetch(endpoint,{credentials:'same-origin',cache:'no-store',redirect:'error'});return {status:response.status,body:await response.json()};};
  return {identity:await read('/api/me'),view:await read('/api/mailboxes')};
 });
 assert.equal(who.identity.status,200);assert.equal(who.view.status,200);
 assert.equal(who.view.body.can_configure,input.role==='admin');
  assert.equal(who.identity.body.username,input.username);
  assert.match(who.identity.body.anchor,/^[a-f0-9]{8}-(?:[a-f0-9]{4}-){3}[a-f0-9]{12}$/);
  assert.ok(Array.isArray(who.view.body.mailboxes)&&who.view.body.mailboxes.length>=1);
  await fs.writeFile(path.join(privateDir,'actual-person-and-mailboxes.json'),JSON.stringify(who,null,2)+'\n',{mode:0o600,flag:'wx'});
 assert.ok(typeof who.identity.body.username==='string'&&who.identity.body.username.length>0);
 assert.equal(who.identity.body.username,who.view.body.username);
 loginPending=false;
 const mailHost=new URL(origins.mail).hostname;
 const cookies=(await context.cookies()).filter(cookie=>cookie.domain===mailHost&&cookie.name==='__Host-anas-mail-session');
 assert.equal(cookies.length,1);
 assert.ok(cookies[0].secure&&cookies[0].httpOnly&&cookies[0].path==='/'&&cookies[0].value);
 assert.equal(audit.outside_attempts_blocked,0);assert.equal(audit.non_authentication_write_attempts_blocked,0);
 assert.equal(audit.password_outside_IAM,false);assert.equal(audit.password_in_console,false);
 assert.equal(audit.source_status_requests,0);assert.equal(audit.source_poll_or_notification_requests,0);
 record('actual_Mail_session_and_role_capability_without_native_or_Roundcube');
 result.browser_environment=await page.evaluate(()=>({locale:'en',time_zone:Intl.DateTimeFormat('en').resolvedOptions().timeZone}));
 const artifact={schema:'anas.mail-outbound-delivery-role-private/v1',provider:'llng',origins,
  ca_pem:input.ca_pem,leaf_pem:input.leaf_pem,captured_at:new Date().toISOString(),cookies,
  browser_environment:result.browser_environment,role:input.role,identity:who};
 await fs.writeFile(path.join(privateDir,'browser.json'),JSON.stringify(artifact,null,2)+'\n',{mode:0o600,flag:'wx'});
 result.role=input.role;result.actual_role_and_current_person_verified=true;
  result.private_artifact='private/browser.json';result.only_actual_Mail_session_cookie_retained=true;
 result.success=true;result.stage='complete';
}catch(error){result.failure={stage:result.stage,type:failureType(error)};}
finally{
 loginPending=false;
 await closeBrowser();
 if(input)input.password='';
 if(audit.outside_attempts_blocked||audit.non_authentication_write_attempts_blocked||audit.password_outside_IAM||audit.password_in_console||audit.source_status_requests||audit.source_poll_or_notification_requests)result.success=false;
 result.audit=audit;result.elapsed_seconds=(Date.now()-started)/1000;
 if(outputCreated)try{await fs.writeFile(path.join(output,'result.json'),JSON.stringify(result,null,2)+'\n',{mode:0o600,flag:'wx'});}
 catch{result.success=false;result.result_write_failed=true;}
 console.log(JSON.stringify(result));
}
if(!result.success)process.exitCode=1;

