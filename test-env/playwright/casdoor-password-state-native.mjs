// TEST_CASES: AUTHUX-T-007
// Real user binds, recovery and session checks inside the disposable ln domain.
// Input stays on the test host; report only selected public outcomes.
import {readFile,writeFile} from 'node:fs/promises';
import assert from 'node:assert/strict';
import {chromium,expect as nativeExpect} from '@playwright/test';
const expect=nativeExpect.configure({timeout:60000});
const cfg=JSON.parse(await readFile(process.env.ANAS_AUTH_BROWSER_INPUT,'utf8'));
for(const key of ['issuer','portal']){const u=new URL(cfg[key]);assert.equal(u.protocol,'https:');assert.ok(u.hostname.endsWith('.mailschema.invalid'));}
const scenario=process.env.ANAS_PASSWORD_SCENARIO;assert.ok(['change_required','expired','wrong','disabled','locked','missing','forged','login_after'].includes(scenario));
const out=process.env.ANAS_AUTH_BROWSER_REPORT,report={passed:false,scenario,checks:[]};
const record=name=>{report.checks.push({name,passed:true});console.log('PASS '+name);};
const browser=await chromium.launch({headless:true,...(process.env.PLAYWRIGHT_CHROMIUM_EXECUTABLE_PATH?{executablePath:process.env.PLAYWRIGHT_CHROMIUM_EXECUTABLE_PATH}:{}),args:['--no-proxy-server']});
const context=await browser.newContext({ignoreHTTPSErrors:true});
await context.addInitScript(()=>{if(window.PublicKeyCredential)PublicKeyCredential.isConditionalMediationAvailable=async()=>false;});
const page=await context.newPage();page.setDefaultTimeout(60000);
// Capture selected fields before the production adapter immediately navigates.
// The request and response stay native; no route, mock or credential copy.
let latestLogin;
await page.exposeBinding('__anasNativeLoginResult',(_source,result)=>{latestLogin=result;});
await context.addInitScript(()=>{
 const native=window.fetch;
 window.fetch=async function(input,options){
  const response=await Reflect.apply(native,this,[input,options]);
  const url=new URL(input instanceof Request?input.url:String(input),location.href);
  const method=(options?.method||(input instanceof Request?input.method:'GET')).toUpperCase();
  if(url.origin===location.origin&&url.pathname==='/api/login'&&method==='POST'){
   const result=await response.clone().json();
   await window.__anasNativeLoginResult({status:result.status,data:result.data==null?null:'[present]',data3:result.data3==null?null:'[present]',data2:{protocol:result.data2?.protocol,reason:result.data2?.reason}});
  }
  return response;
 };
});
async function login(username,password){
 const field=page.locator('input[type=password]').filter({visible:true}).first();await expect(field).toBeVisible();
 await page.locator('input[name=user],input#input,input[name=username],input.login-username-input,.login-username-input input,input[type=text]').filter({visible:true}).first().fill(username);
 await field.fill(password);latestLogin=undefined;const done=page.waitForResponse(r=>new URL(r.url()).pathname==='/api/login'&&r.request().method()==='POST');
 await page.locator('form').filter({has:field}).first().locator('[type=submit]').first().click();const response=await done;await expect.poll(()=>Boolean(latestLogin)).toBe(true);
 assert.equal(response.status(),200);return latestLogin;
}
async function anonymous(){
 const response=await context.request.get(cfg.issuer+'/api/get-account');assert.notEqual((await response.json()).status,'ok');
 const local=await context.request.get(cfg.portal+'/api/me');assert.equal(local.status(),401);
 record('IAM and portal protected APIs remain anonymous');
}
async function recover(password,expected){
 const form=page.locator('form').filter({has:page.locator('input[name=old_password]')});
 await form.locator('[name=username]').fill(cfg.username);await form.locator('[name=old_password]').fill(password);
 await form.locator('[name=new_password]').fill(cfg.new_password);await form.locator('[name=confirm_password]').fill(cfg.new_password);
 const done=page.waitForResponse(r=>new URL(r.url()).pathname==='/api/password/recover'&&r.request().method()==='POST');
 await form.locator('[type=submit]').click();const response=await done;assert.equal(response.status(),expected);
 const result=await response.json();if(expected===200){assert.equal(result.directory,'saved');assert.equal(result.reauthenticate,true);}
 await expect.poll(()=>page.locator('input[type=password]').evaluateAll(f=>f.every(v=>v.value===''))).toBe(true);
}
try{
 if(['change_required','expired'].includes(scenario)){
  let protocolCallbacks=0;page.on('request',r=>{const u=new URL(r.url());if(u.pathname.includes('/oidc/callback')||u.searchParams.has('code')||u.searchParams.has('SAMLResponse'))protocolCallbacks++;});
  await page.goto(scenario==='expired'?cfg.portal+'/login?lang=fr':cfg.issuer+'/login/anas?ui_locales=fr&language=fr',{waitUntil:'domcontentloaded'});
  // Wrong credentials must not reveal a state even when this real AD account is flagged.
  const bad=await login(cfg.username,cfg.wrong_password);assert.equal(bad.status,'error');assert.notEqual(bad.data2?.protocol,'anas.ldap-password/v1');
  assert.equal(new URL(page.url()).origin,cfg.issuer);record('wrong password on flagged account retains ordinary login');
  const j=await login(cfg.username,cfg.password);assert.equal(j.status,'error');assert.equal(j.data2?.protocol,'anas.ldap-password/v1');assert.equal(j.data2?.reason,scenario);assert.equal(j.data,null);assert.equal(j.data3,null);
  record('real AD user bind produces the expected failed-login reason');
  await expect(page.locator('body[data-page=recover]')).toHaveCount(1);const u=new URL(page.url());assert.equal(u.origin,cfg.portal);assert.equal(u.hash,'#/recover');assert.deepEqual([...u.searchParams.keys()].sort(),['lang','reason','username']);assert.equal(u.searchParams.get('lang'),'fr');assert.equal(u.searchParams.get('reason'),scenario);assert.equal(u.searchParams.get('username'),cfg.username);await expect(page.locator('input[name=username]')).toHaveValue(cfg.username);
  await expect(page.locator('form [role=status]')).toContainText(scenario==='expired'?'expiré':'changement');assert.deepEqual(await page.locator('input[type=password]').evaluateAll(f=>f.map(v=>v.value)),['','','']);assert.equal(protocolCallbacks,0);record('fixed localized recovery URL carries only an editable username hint and no password or authorization result');
  await anonymous();await recover(cfg.wrong_password,409);record('recovery rejects an incorrect old password');
  await recover(cfg.password,200);record('actual old-password directory change succeeds without a reset privilege');await anonymous();
 }else if(scenario==='forged'){
  await page.goto(cfg.portal+'/?lang=en&reason=expired#/recover',{waitUntil:'domcontentloaded'});await expect(page.locator('body[data-page=recover]')).toHaveCount(1);await recover(cfg.password,409);record('forged URL reason cannot change a normal account password');await anonymous();
 }else if(scenario==='login_after'){
  await page.goto(cfg.portal+'/login?lang=en',{waitUntil:'domcontentloaded'});const j=await login(cfg.username,cfg.new_password);assert.equal(j.status,'ok');await expect(page.locator('body[data-page=home]')).toHaveCount(1);const response=await context.request.get(cfg.portal+'/api/me');assert.equal(response.status(),200);assert.equal((await response.json()).person?.username,cfg.username);record('new password establishes a real portal OAuth session after directory state clears');
 }else{
  await page.goto(cfg.issuer+'/login/anas?language=en',{waitUntil:'domcontentloaded'});const j=await login(scenario==='missing'?'fixture-missing-user':cfg.username,scenario==='wrong'?cfg.wrong_password:cfg.password);assert.equal(j.status,'error');assert.notEqual(j.data2?.protocol,'anas.ldap-password/v1');assert.equal(new URL(page.url()).origin,cfg.issuer);assert.ok(!new URL(page.url()).hash.includes('recover'));record(scenario+' retains ordinary login without a password-state redirect');await anonymous();
 }
 report.passed=true;
}catch(error){let message=String(error.message);for(const key of ['password','new_password','wrong_password','recovery_password'])if(cfg[key])message=message.replaceAll(cfg[key],'[redacted]');report.error=message.replace(/https?:\S+/g,'[URL]').slice(0,2500);try{const u=new URL(page.url());report.page={host:u.hostname,path:u.pathname,hash:u.hash};}catch{}}
finally{await context.close();await browser.close();await writeFile(out,JSON.stringify(report,null,2)+'\n');}
if(!report.passed){console.error(report.error);process.exitCode=1;}
