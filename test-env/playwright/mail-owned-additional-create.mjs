// TEST_CASES: MAILMOD-T-090
// Exact disposable-person preparation for one representative dual-box revoke.
// All mutation is the normal visible Mail form. No directory/DB write or mock.
import assert from 'node:assert/strict';
import crypto from 'node:crypto';
import fs from 'node:fs/promises';
import https from 'node:https';
import path from 'node:path';
import tls from 'node:tls';
import {chromium} from '@playwright/test';

const [artifactFile,output]=process.argv.slice(2);
assert.ok(artifactFile&&output&&process.argv.length===4&&path.isAbsolute(artifactFile)&&path.isAbsolute(output));
async function privateJSON(file){
 const stat=await fs.lstat(file);assert.ok(stat.isFile()&&!stat.isSymbolicLink()&&stat.size<1024*1024);
 assert.equal(stat.mode&0o777,0o600);assert.equal((await fs.lstat(path.dirname(file))).mode&0o777,0o700);
 return JSON.parse(await fs.readFile(file));
}
const artifact=await privateJSON(artifactFile),source=await privateJSON(path.join(path.dirname(path.dirname(artifactFile)),'result.json'));
assert.equal(source.success,true);assert.ok(source.checks.includes('fresh_directory_IAM_login_succeeds_without_old_IAM_cookies'));
assert.equal(artifact.schema,'anas.mail-restore-private/v1');assert.equal(artifact.provider,'casdoor');
const age=Date.now()-Date.parse(artifact.captured_at);assert.ok(age>=-1000&&age<240000);
for(const [key,host]of Object.entries({mail:'mail',webmail:'webmail',portal:'portal',iam:'auth'}))assert.equal(artifact.origins[key],'https://'+host+'.nan.hlong.wang:10000');
const address='r090-9d6672-extra@nan.hlong.wang',allowed=new Set(Object.values(artifact.origins));
const leaf=new crypto.X509Certificate(artifact.leaf_pem),mailHost=new URL(artifact.origins.mail).hostname;
const cookies=artifact.cookies.filter(cookie=>cookie.domain===mailHost&&cookie.name==='__Host-anas-mail-session');assert.equal(cookies.length,1);
assert.ok(cookies[0].secure&&cookies[0].httpOnly);
await fs.mkdir(output,{mode:0o700});const privateDir=path.join(output,'private');await fs.mkdir(privateDir,{mode:0o700});
const result={schema:'anas.mail-owned-additional-create/v1',test_case:'MAILMOD-T-090',success:false,stage:'exact TLS',checks:[],
 script_sha256:crypto.createHash('sha256').update(await fs.readFile(new URL(import.meta.url))).digest('hex'),credential_values_or_hashes_emitted:false};
const state={schema:'anas.mail-owned-additional-created/v1',username:'nan_mail_delete',address};
const record=name=>{result.checks.push(name);console.log(JSON.stringify({check:name}));};
function verifiedGet(origin,pathname){
 return new Promise((resolve,reject)=>{
  const u=new URL(origin),r=https.get({hostname:'127.0.0.1',port:10000,path:pathname,servername:u.hostname,headers:{Host:u.host},
   ca:artifact.ca_pem,rejectUnauthorized:true,checkServerIdentity:(_name,certificate)=>{
    const error=tls.checkServerIdentity(u.hostname,certificate);if(error)return error;
    if(new crypto.X509Certificate(certificate.raw).fingerprint256!==leaf.fingerprint256)return new Error('actual TLS leaf changed');
   }},response=>{response.resume();resolve(response.statusCode);});
  r.on('error',reject);r.setTimeout(10000,()=>r.destroy(new Error('bounded actual TLS timeout')));
 });
}
let browser,page;
try{
 assert.equal(await verifiedGet(artifact.origins.mail,'/healthz'),200);
 const pin=crypto.createHash('sha256').update(leaf.publicKey.export({type:'spki',format:'der'})).digest('base64');
 browser=await chromium.launch({headless:true,...(process.env.MAIL_FORMAL_CHROME_EXECUTABLE?{executablePath:process.env.MAIL_FORMAL_CHROME_EXECUTABLE}:{}),
  args:['--no-proxy-server','--host-resolver-rules='+[...allowed].map(origin=>'MAP '+new URL(origin).hostname+' 127.0.0.1').join(', '),'--ignore-certificate-errors-spki-list='+pin]});
 const context=await browser.newContext({serviceWorkers:'block'});
 await context.route('**/*',route=>{const u=new URL(route.request().url());return allowed.has(u.origin)&&!u.username&&!u.password?route.continue():route.abort();});
 await context.addCookies(cookies);page=await context.newPage();page.setDefaultTimeout(30000);page.setDefaultNavigationTimeout(45000);
 const get=pathname=>page.evaluate(async pathname=>{const r=await fetch(pathname,{cache:'no-store'});return {status:r.status,body:await r.json()};},pathname);
 result.stage='exact ordinary disposable person';await page.goto(artifact.origins.mail+'/addresses?lang=en',{waitUntil:'domcontentloaded'});
 await page.locator('.mail-management > form.profile-form').waitFor({state:'visible'});
 const me=await get('/api/me'),initial=await get('/api/addresses');assert.equal(me.status,200);assert.equal(initial.status,200);
 assert.equal(me.body.username,'nan_mail_delete');assert.equal(initial.body.owner,me.body.anchor);assert.equal(initial.body.can_manage_others,false);
 assert.equal(await page.locator('#people-search').isVisible(),false);
 const primary=initial.body.view.mailboxes.find(box=>box.kind==='primary');assert.ok(primary);
 assert.equal(primary.id,artifact.mailbox_id);assert.equal(initial.body.view.mailboxes.filter(box=>box.kind==='additional').length,0);
 assert.ok(initial.body.view.policy.max_additional>=1);assert.ok(!initial.body.view.addresses.some(item=>item.address===address));
 state.before=initial.body;state.owner_anchor=me.body.anchor;state.primary_mailbox=primary.id;
 record('exact_APP_mail_only_disposable_person_has_one_primary_and_no_existing_additional');
 result.stage='normal visible additional mailbox form';
 const promise=page.waitForResponse(response=>response.request().method()==='POST'&&new URL(response.url()).pathname==='/api/addresses');
 const form=page.locator('.mail-management > form.profile-form');await form.locator('input[name=address]').fill(address);await form.locator('button[type=submit]').click();
 const response=await promise,body=await response.json();assert.equal(response.status(),200);assert.equal(body.directory,'saved');assert.equal(body.audit,'saved');
 const request=response.request().postDataJSON();assert.equal(request.action,'additional.create');assert.equal(request.address,address);assert.ok(!Object.hasOwn(request,'owner'));
 assert.match(body.mail.mailbox_id,/^[a-f0-9-]{36}$/);state.additional_mailbox=body.mail.mailbox_id;state.operation={request,response:{status:response.status(),body}};
 await fs.writeFile(path.join(privateDir,'created-operation.json'),JSON.stringify(state),{mode:0o600,flag:'wx'});
 await page.getByRole('heading',{level:3,name:address,exact:true}).waitFor({state:'visible'});
 record('one_additional_mailbox_created_through_normal_visible_form');
 result.stage='actual downstream ready and stable primary';const until=Date.now()+90000;let list;
 while(Date.now()<until){
  const current=await get('/api/mailboxes');assert.equal(current.status,200);list=current.body;
  if(list.mailboxes.some(box=>box.id===state.additional_mailbox&&box.kind==='additional'&&box.status==='ready'))break;
  await new Promise(resolve=>setTimeout(resolve,300));
 }
 assert.ok(list.mailboxes.some(box=>box.id===state.additional_mailbox&&box.status==='ready'));
 assert.equal(list.mailboxes.find(box=>box.kind==='primary').id,primary.id);assert.equal(list.mail,primary.default_address);
 const after=await get('/api/addresses');assert.equal(after.status,200);assert.equal(after.body.owner,state.owner_anchor);
 assert.equal(after.body.view.mailboxes.length,initial.body.view.mailboxes.length+1);
 assert.equal(after.body.view.mailboxes.filter(box=>box.kind==='additional').length,1);
 state.after=after.body;state.selection={primary:{id:primary.id,kind:'primary'},additional:{id:state.additional_mailbox,kind:'additional'}};
 await fs.writeFile(path.join(privateDir,'selection.json'),JSON.stringify(state),{mode:0o600,flag:'wx'});
 record('actual_AD_to_PG_DMS_ready_and_original_primary_unchanged');
 result.success=true;
}catch(error){
 result.failure={stage:result.stage,type:error?.name||'Error'};
 await fs.writeFile(path.join(privateDir,'failure-debug.json'),JSON.stringify({message:String(error?.message||''),stack:String(error?.stack||'')}),{mode:0o600,flag:'wx'}).catch(()=>{});
 await page?.screenshot({path:path.join(privateDir,'failure.png'),fullPage:true}).catch(()=>{});
}finally{
 await browser?.close();await fs.writeFile(path.join(output,'result.json'),JSON.stringify(result,null,2),{mode:0o600,flag:'wx'});console.log(JSON.stringify(result));
}
if(!result.success)process.exitCode=1;
