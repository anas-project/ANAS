// TEST_CASES: MAILMOD-T-094
// Materialize an actual unsent Roundcube upload, allow the runtime owner to
// inspect its bound persistent file, then remove it through the normal UI.
import assert from 'node:assert/strict';
import crypto from 'node:crypto';
import fs from 'node:fs/promises';
import https from 'node:https';
import path from 'node:path';
import tls from 'node:tls';
import {chromium} from '@playwright/test';

const [browserFile,output]=process.argv.slice(2);
assert.ok(browserFile&&output&&process.argv.length===4);
async function privateJSON(file){assert.ok(path.isAbsolute(file));const s=await fs.lstat(file);
 assert.ok(s.isFile()&&!s.isSymbolicLink()&&s.size<1024*1024);assert.equal(s.mode&0o777,0o600);
 assert.equal((await fs.lstat(path.dirname(file))).mode&0o777,0o700);return JSON.parse(await fs.readFile(file));}
const artifact=await privateJSON(browserFile);
assert.equal(artifact.schema,'anas.mail-restore-private/v1');
const source=await privateJSON(path.join(path.dirname(path.dirname(browserFile)),'result.json'));
assert.equal(source.success,true);assert.ok(source.checks.includes('fresh_Roundcube_mailbox_opens_through_actual_passwordless_handoff'));
assert.ok(Date.now()-Date.parse(artifact.captured_at)>=-1000&&Date.now()-Date.parse(artifact.captured_at)<240000);
const origins=artifact.origins,allowed=new Set(Object.values(origins)),leaf=new crypto.X509Certificate(artifact.leaf_pem);
for(const [key,host]of Object.entries({portal:'portal',mail:'mail',webmail:'webmail',iam:'auth'}))assert.equal(origins[key],'https://'+host+'.nan.hlong.wang:10000');
assert.ok(path.isAbsolute(output));await fs.mkdir(output,{mode:0o700});const secret=path.join(output,'private');await fs.mkdir(secret,{mode:0o700});
const result={schema:'anas.mail-temp-attachment-browser/v1',test_case:'MAILMOD-T-094',success:false,stage:'TLS',checks:[],
 credential_values_or_hashes_emitted:false,script_sha256:crypto.createHash('sha256').update(await fs.readFile(new URL(import.meta.url))).digest('hex')};
const record=name=>{result.checks.push(name);console.log(JSON.stringify({check:name}));};
const nonce=crypto.randomBytes(12).toString('hex'),filename='anas-r028-temp-'+nonce+'.txt';
const payload=Buffer.from('ANAS actual unsent Roundcube attachment '+nonce+'\n'+('attachment payload\n'.repeat(40)));
const expected=crypto.createHash('sha256').update(payload).digest('hex');
let browser,page,sendRequests=0;
function verifiedGet(origin,pathname){
 return new Promise((resolve,reject)=>{const u=new URL(origin);
  const request=https.get({hostname:'127.0.0.1',port:10000,path:pathname,servername:u.hostname,headers:{Host:u.host},ca:artifact.ca_pem,rejectUnauthorized:true,
   checkServerIdentity:(_name,cert)=>{const error=tls.checkServerIdentity(u.hostname,cert);if(error)return error;
    if(new crypto.X509Certificate(cert.raw).fingerprint256!==leaf.fingerprint256)return new Error('actual TLS identity changed');}},response=>{response.resume();resolve(response.statusCode);});
  request.on('error',reject);request.setTimeout(10000,()=>request.destroy(new Error('bounded TLS timeout')));});
}
try{
 assert.equal(await verifiedGet(origins.mail,'/healthz'),200);assert.ok([200,302,303,401].includes(await verifiedGet(origins.webmail,'/')));
 const pin=crypto.createHash('sha256').update(leaf.publicKey.export({type:'spki',format:'der'})).digest('base64');
 browser=await chromium.launch({headless:true,...(process.env.MAIL_FORMAL_CHROME_EXECUTABLE?{executablePath:process.env.MAIL_FORMAL_CHROME_EXECUTABLE}:{}),
  args:['--no-proxy-server','--host-resolver-rules='+[...allowed].map(origin=>'MAP '+new URL(origin).hostname+' 127.0.0.1').join(', '),'--ignore-certificate-errors-spki-list='+pin]});
 const context=await browser.newContext({serviceWorkers:'block'});
 await context.route('**/*',route=>{const u=new URL(route.request().url());return allowed.has(u.origin)&&!u.username&&!u.password?route.continue():route.abort();});
 await context.addCookies(artifact.cookies);
 context.on('request',request=>{const u=new URL(request.url());if(u.origin===origins.webmail&&request.method()==='POST'&&u.searchParams.get('_action')==='send')sendRequests++;});
 page=await context.newPage();page.setDefaultTimeout(30000);page.setDefaultNavigationTimeout(60000);
 page.on('dialog',async dialog=>{if(dialog.type()==='beforeunload'||/discard|leave|unsaved|changes/i.test(dialog.message()))await dialog.accept();else await dialog.dismiss();});
 result.stage='actual authenticated Roundcube compose';
 await page.goto(origins.webmail+'/?_task=mail',{waitUntil:'domcontentloaded'});
 await page.locator('#messagelist,#messagelist-content').first().waitFor({state:'visible'});
 const before=await page.evaluate(()=>({user:window.rcmail?.env?.user_id,task:window.rcmail?.env?.task}));assert.ok(before.user);assert.equal(before.task,'mail');
 // Opening the real compose URL is ordinary browser navigation; subsequent
 // upload and removal use Roundcube's own file control and commands.
 await page.goto(origins.webmail+'/?_task=mail&_action=compose',{waitUntil:'domcontentloaded'});
 await page.locator('#composebody').waitFor({state:'attached'});
 const compose=await page.evaluate(()=>({user:window.rcmail?.env?.user_id,id:window.rcmail?.env?.compose_id}));
 assert.equal(String(compose.user),String(before.user));assert.ok(compose.id);
 record('actual_current_Roundcube_user_opens_real_compose_without_new_credentials');
 result.stage='actual browser multipart attachment upload';
 let input=page.locator('input[type=file][name="_attachments[]"]').first();
 if(await input.count()===0){await page.locator('a[onclick*="add-attachment"]:visible,button[onclick*="add-attachment"]:visible').first().click();await input.waitFor({state:'attached'});}
 const uploaded=page.waitForResponse(response=>new URL(response.url()).origin===origins.webmail&&new URL(response.url()).searchParams.get('_action')==='upload'&&response.request().method()==='POST');
 await input.setInputFiles({name:filename,mimeType:'text/plain',buffer:payload});
 const response=await uploaded,body=await response.text();assert.equal(response.status(),200);assert.ok(body.includes('add2attachment_list')&&body.includes(filename));
 const attachment=page.locator('#attachment-list li').filter({hasText:filename});await attachment.waitFor({state:'visible'});
 assert.equal(sendRequests,0);
 await fs.writeFile(path.join(secret,'actual-upload-response.txt'),body,{mode:0o600,flag:'wx'});
 const upload={schema:'anas.mail-temp-upload-private/v1',actual_browser_upload_succeeded:true,filename,payload_base64:payload.toString('base64'),
  payload_sha256:expected,payload_bytes:payload.length,mailbox_id:artifact.mailbox_id,roundcube_user_id:String(compose.user),compose_id:String(compose.id),
  upload_status:response.status(),observed_at:new Date().toISOString(),source_script_sha256:result.script_sha256,webmail_origin:origins.webmail};
 await fs.writeFile(path.join(secret,'upload.json'),JSON.stringify(upload),{mode:0o600,flag:'wx'});
 await fs.writeFile(path.join(output,'waiting-for-runtime.json'),JSON.stringify({phase:'actual unsent attachment uploaded; inspect bound temp bytes',upload:'private/upload.json'}),{mode:0o600,flag:'wx'});
 record('normal_file_input_uploaded_synthetic_bytes_and_actual_attachment_is_visible_unsent');
 result.stage='waiting for actual bound file observation';
 const deadline=Date.now()+90000,resumePath=path.join(output,'resume.json');let resumed=false,lastNotice=0;
 while(Date.now()<deadline){
  try{const resume=await privateJSON(resumePath);assert.equal(resume.schema,'anas.mail-temp-observed/v1');assert.equal(resume.payload_sha256,expected);assert.equal(resume.actual_bound_bytes_observed,true);resumed=true;break;}
  catch(error){if(error.code!=='ENOENT')throw error;}
  if(Date.now()>lastNotice){console.log(JSON.stringify({phase:'waiting-for-owned-temp-file-observation'}));lastNotice=Date.now()+10000;}
  await new Promise(resolve=>setTimeout(resolve,250));
 }
 assert.equal(resumed,true,'runtime did not observe actual upload in its bound persistent path');assert.equal(sendRequests,0);
 record('runtime_owner_observed_exact_uploaded_bytes_in_actual_persistent_temp_bind');
 result.stage='normal attachment removal and compose cancellation';
 const remove=attachment.locator('a.delete,button.delete,a[onclick*="remove-attachment"],button[onclick*="remove-attachment"]').first();
 await remove.click();await attachment.waitFor({state:'detached'});
 const links=page.locator('a[href]:visible');let mailLink;
 for(let i=0;i<await links.count();i++){const a=links.nth(i);let u;try{u=new URL(await a.getAttribute('href'),origins.webmail);}catch{continue;}
  if(u.origin===origins.webmail&&u.searchParams.get('_task')==='mail'&&!u.searchParams.has('_action')){mailLink=a;break;}}
 assert.ok(mailLink,'visible ordinary Mail navigation is required to cancel compose');await mailLink.click();
 await page.locator('#messagelist,#messagelist-content').first().waitFor({state:'visible'});assert.equal(sendRequests,0);
 record('normal_Roundcube_UI_removed_attachment_and_returned_to_mail_without_submission');
 result.actual_message_sent=false;result.success=true;
}catch(error){
 result.failure={stage:result.stage,type:error?.name||'Error'};
 await fs.writeFile(path.join(secret,'failure-debug.json'),JSON.stringify({message:String(error?.message||''),stack:String(error?.stack||'')}),{mode:0o600,flag:'wx'}).catch(()=>{});
 if(page)try{const f=path.join(secret,'failure.png');await page.screenshot({path:f,mask:[page.locator('input')],fullPage:true});await fs.chmod(f,0o600);}catch{}
}finally{
 await browser?.close();await fs.writeFile(path.join(output,'result.json'),JSON.stringify(result,null,2),{mode:0o600,flag:'wx'});console.log(JSON.stringify(result));
}
if(!result.success)process.exitCode=1;
