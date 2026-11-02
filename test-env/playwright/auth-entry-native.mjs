// TEST_CASES: AUTHUX-T-003
// Real native IAM and portal requests; only freshly provisioned mailschema.invalid users.
import {readFile,writeFile} from 'node:fs/promises';
import assert from 'node:assert/strict';
import {chromium,expect} from '@playwright/test';
const cfg=JSON.parse(await readFile(process.env.ANAS_AUTH_BROWSER_INPUT,'utf8'));
for(const key of ['issuer','portal']){const u=new URL(cfg[key]);assert.equal(u.protocol,'https:');assert.ok(u.hostname.endsWith('.mailschema.invalid'));}
const mode=process.env.ANAS_AUTH_NATIVE_SCENARIOS||'all';assert.ok(['all','logout'].includes(mode));
const out=process.env.ANAS_AUTH_BROWSER_REPORT,report={passed:false,mode,checks:[],scope:'Fresh isolated Casdoor/Samba; real directory and recovery login, native OIDC, central logout and independent browser. Module bridge mechanics also use the production UI regression suite.'};
const check=name=>{report.checks.push({name,passed:true});console.log('PASS '+name);};
const browser=await chromium.launch({headless:true,...(process.env.PLAYWRIGHT_CHROMIUM_EXECUTABLE_PATH?{executablePath:process.env.PLAYWRIGHT_CHROMIUM_EXECUTABLE_PATH}:{}),args:['--host-resolver-rules=MAP *.mailschema.invalid 127.0.0.1','--no-proxy-server']});
const contexts=[];
async function fresh(rememberBuiltin=false){
 const context=await browser.newContext({ignoreHTTPSErrors:true});contexts.push(context);
 await context.addInitScript(remember=>{if(window.PublicKeyCredential)PublicKeyCredential.isConditionalMediationAvailable=async()=>false;if(remember&&location.origin.includes('cas.mailschema.invalid'))localStorage.setItem('lastLoginOrg','built-in');},rememberBuiltin);
 const page=await context.newPage();page.entryDocuments=[];page.silentChecks=0;page.on('response',response=>{const request=response.request(),u=new URL(response.url());if(request.isNavigationRequest()&&request.frame()===page.mainFrame()&&u.origin===new URL(cfg.issuer).origin&&['/','/login','/login/anas','/apps'].includes(u.pathname))page.entryDocuments.push({path:u.pathname,status:response.status()});});page.on('request',request=>{const u=new URL(request.url());if(u.pathname==='/login'&&u.searchParams.get('check')==='1')page.silentChecks++;});page.setDefaultTimeout(45000);page.setDefaultNavigationTimeout(60000);return{context,page};
}
async function api(page,path){return page.evaluate(async path=>{const r=await fetch(path,{cache:'no-store'}),body=await r.json();return{status:r.status,authenticated:body.authenticated,username:body.person?.username,iamAuthenticated:body.status==='ok',owner:body.data?.owner,isAdmin:body.data?.isAdmin};},path);}
async function iam(context){const p=await context.newPage();try{await p.goto(cfg.issuer+'/api/health',{waitUntil:'domcontentloaded'});return await api(p,'/api/get-account');}finally{await p.close();}}
async function login(page,username,password,refusal=false){
 const user=page.locator('input[name=user],input#input,input[name=username],input.login-username-input,.login-username-input input,input[type=text]').filter({visible:true}).first();await expect(user).toBeVisible({timeout:60000});await user.fill(username);
 const field=page.locator('input[type=password]').filter({visible:true}).first();await field.fill(password);
 const done=page.waitForResponse(r=>new URL(r.url()).pathname==='/api/login'&&r.request().method()==='POST');await page.locator('form').filter({has:field}).first().locator('[type=submit]').first().click();const response=await done,request=response.request().postDataJSON(),body=refusal?await response.json():{};
 const result={httpStatus:response.status(),status:body.status,organization:request.organization,application:request.application,type:request.type};
 if(refusal&&body.status!=='ok'){let message=String(body.msg||'');for(const key of ['password','recovery_password'])message=message.replaceAll(cfg[key]||'___unused___','[redacted]');result.message=message.slice(0,500);}
 (report.loginResults||=[]).push(result);return result;
}
function directEntry(f){assert.equal(f.page.silentChecks,0);assert.ok(f.page.entryDocuments.every(d=>d.status===303));}
async function home(f){await expect(f.page.locator('body[data-page=home]')).toHaveCount(1,{timeout:60000});const a=await api(f.page,'/api/me');assert.equal(a.status,200);assert.equal(a.username,cfg.username);assert.equal(new URL(f.page.url()).origin,new URL(cfg.portal).origin);assert.ok([...new URL(f.page.url()).searchParams.keys()].every(k=>k==='lang'));}
try{
 let a,b;
 if(mode==='all'){
 const bad=await fresh();await bad.page.goto(cfg.issuer+'/login/built-in',{waitUntil:'domcontentloaded'});const refused=await login(bad.page,cfg.username,cfg.password,true);assert.equal(refused.organization,'built-in');assert.notEqual(refused.status,'ok');assert.equal((await iam(bad.context)).iamAuthenticated,false);check('the explicit recovery realm rejects the ordinary directory identity');await bad.context.close();
 a=await fresh(true);await a.page.goto(cfg.issuer+'/',{waitUntil:'domcontentloaded'});const rootLogin=await login(a.page,cfg.username,cfg.password);assert.equal(rootLogin.httpStatus,200);assert.equal(rootLogin.organization,'anas');assert.equal(rootLogin.application,'app-anas-user-portal');assert.equal(rootLogin.type,'code');await home(a);directEntry(a);check('ordinary IAM root discards a remembered Built-in selection and directory login reaches the portal');
 b=await fresh();await b.page.goto(cfg.issuer+'/login/anas?returnUrl='+encodeURIComponent('https://invalid.example/'),{waitUntil:'domcontentloaded'});const directoryLogin=await login(b.page,cfg.username,cfg.password);assert.equal(directoryLogin.organization,'anas');await home(b);directEntry(b);check('standalone /login/anas uses the fixed portal destination and carries no token or arbitrary return URL');
 const ordinary=await fresh();await ordinary.page.goto(cfg.issuer+'/login',{waitUntil:'domcontentloaded'});const plain=await login(ordinary.page,cfg.username,cfg.password);assert.equal(plain.organization,'anas');await home(ordinary);directEntry(ordinary);check('plain /login now accepts directory credentials and reaches the portal');await ordinary.context.close();
 const recovery=await fresh();await recovery.page.goto(cfg.issuer+'/login/built-in',{waitUntil:'domcontentloaded'});const admin=await login(recovery.page,cfg.recovery_username,cfg.recovery_password);assert.equal(admin.httpStatus,200);assert.equal(admin.organization,'built-in');await expect.poll(()=>new URL(recovery.page.url()).pathname).toBe('/');const account=await iam(recovery.context);assert.equal(account.iamAuthenticated,true);assert.equal(account.owner,'built-in');assert.equal(account.isAdmin,true);assert.equal(new URL(recovery.page.url()).origin,new URL(cfg.issuer).origin);check('recovery administrator logs in through /login/built-in and retains IAM management access');await recovery.context.close();
 const protocol=await fresh();await protocol.page.goto(cfg.portal+'/login',{waitUntil:'domcontentloaded'});const oauth=await login(protocol.page,cfg.username,cfg.password);assert.equal(oauth.type,'code');assert.notEqual(oauth.application,'app-anas-directory');await home(protocol);check('normal portal OAuth authorization keeps its own application and callback');await protocol.context.close();
 }else{
  a=await fresh();await a.page.goto(cfg.portal+'/login',{waitUntil:'domcontentloaded'});assert.equal((await login(a.page,cfg.username,cfg.password)).httpStatus,200);await home(a);
  b=await fresh();await b.page.goto(cfg.portal+'/login',{waitUntil:'domcontentloaded'});assert.equal((await login(b.page,cfg.username,cfg.password)).httpStatus,200);await home(b);
  check('both isolated browsers establish real portal OAuth sessions before logout');
 }
 if(mode==='all'){
  await a.page.goto(cfg.issuer+'/account');await expect(a.page.locator('script[data-anas-portal-navigation]')).toHaveCount(1);
  await expect(a.page.locator('a[href="/"]').filter({visible:true}).first()).toBeVisible();
  const cards=await a.page.evaluate(async()=>{const r=await fetch('/api/get-organization-applications?owner=admin&organization=anas');const j=await r.json();return{status:j.status,names:(j.data||[]).map(x=>x.name)};});
  assert.equal(cards.status,'ok');assert.equal(cards.names.filter(x=>x==='app-anas-mail').length,1);assert.equal(cards.names.filter(x=>x==='app-anas-user-portal').length,1);assert.ok(!cards.names.some(x=>x.startsWith('app-anas-')&&x.endsWith('-reauth')));
  const reauth=await a.page.evaluate(async()=>{const j=await(await fetch('/api/get-application?id=admin/app-anas-user-portal-reauth')).json();return{status:j.status,name:j.data?.name};});assert.deepEqual(reauth,{status:'ok',name:'app-anas-user-portal-reauth'});check('native cards omit internal reauthentication clients while protocol registration remains available');
  await a.page.locator('a[href="/"]').filter({visible:true}).first().click();await home(a);directEntry(a);check('native Casdoor account Home link reaches the portal through the server entry policy');
  await a.page.goto(cfg.issuer+'/account');await expect(a.page.locator('script[data-anas-portal-navigation]')).toHaveCount(1);await a.page.evaluate(()=>history.pushState({},'', '/apps'));await home(a);directEntry(a);check('native React history navigation to apps cannot bypass portal entry');
 }
 if(mode==='all'){
  let authorizations=0;const count=request=>{if(new URL(request.url()).pathname==='/login/oauth/authorize')authorizations++;};a.page.on('request',count);
  await a.page.goto(cfg.issuer+'/',{waitUntil:'domcontentloaded'});await home(a);directEntry(a);assert.equal(authorizations,0);check('existing portal session enters home without authorization or IAM management HTML');
  await a.context.clearCookies({name:'__Host-anas_portal'});await a.page.goto(cfg.issuer+'/',{waitUntil:'domcontentloaded'});await home(a);directEntry(a);assert.equal(authorizations,1);a.page.off('request',count);check('IAM-only session completes one native code flow without a second silent check');
 }
 const sibling=await a.context.newPage();await sibling.goto(cfg.portal+'/');await expect(sibling.locator('body[data-page=home]')).toHaveCount(1);
 const cached=await a.context.newPage();await cached.goto(cfg.portal+'/');await expect(cached.locator('body[data-page=home]')).toHaveCount(1);await cached.goto(cfg.portal+'/health');
 const secondIAM=await iam(b.context);assert.equal(secondIAM.iamAuthenticated,true);assert.equal((await api(b.page,'/api/me')).status,200);check('an independent browser is authenticated before the other browser signs out');
 let documents=0,checks=0,completionCalls=0,iamWrites=0;
 a.page.on('request',r=>{const u=new URL(r.url());if(r.isNavigationRequest()&&r.frame()===a.page.mainFrame())documents++;if(u.pathname==='/login'&&u.searchParams.get('check')==='1')checks++;if(u.pathname==='/api/logout/complete'&&r.method()==='POST')completionCalls++;if(u.origin===new URL(cfg.issuer).origin&&u.pathname==='/api/logout'&&r.method()==='POST')iamWrites++;});
 await a.page.locator('#logout').click();await expect(a.page.locator('body[data-page=login]')).toHaveCount(1);assert.equal(new URL(a.page.url()).pathname,'/');
 await expect(sibling.locator('body[data-page=login]')).toHaveCount(1);await expect(sibling.locator('#logout')).toHaveCount(0);
 await expect(a.page.locator('.operation-summary')).toHaveText('This browser has signed out of IAM and the connected applications.',{timeout:60000});assert.equal(documents,0);assert.equal(checks,0);assert.equal(completionCalls,1);assert.equal(iamWrites,1);await expect(a.page.locator('.logout-results')).toBeHidden();
 await a.page.locator('#logout-feedback summary').click();await expect(a.page.locator('.logout-results')).toContainText('Single sign-on');check('real logout shows anonymous home and named transient results without document navigation; sibling tab clears private content');
 assert.equal((await api(a.page,'/api/me')).status,401);assert.equal((await iam(a.context)).iamAuthenticated,false);check('native protected APIs confirm both local portal and IAM logout');
 assert.equal((await api(b.page,'/api/me')).status,200);assert.equal((await iam(b.context)).iamAuthenticated,true);check('the same user remains authenticated in the independent browser');
 await a.page.reload({waitUntil:'domcontentloaded'});await expect(a.page.locator('body[data-page=login]')).toHaveCount(1);assert.equal(checks,0);assert.equal(new URL(a.page.url()).pathname,'/');check('anonymous home reload retains explicit logout suppression');
 await sibling.reload();await expect(sibling.locator('body[data-page=login]')).toHaveCount(1);check('sibling reload does not silently reauthenticate');
 await cached.goBack();await expect(cached.locator('body[data-page=login]')).toHaveCount(1);assert.equal((await api(cached,'/api/me')).status,401);check('browser back from a cached personal page restores anonymous home after logout');
 await a.page.goto(cfg.issuer+'/',{waitUntil:'domcontentloaded'});await login(a.page,cfg.username,cfg.password);await home(a);check('an explicit IAM entry can log in again after logout');
 await a.page.screenshot({path:out+'.png'});report.passed=true;
}catch(error){let message=String(error.message);for(const key of ['password','bob_password','recovery_password'])if(cfg[key])message=message.replaceAll(cfg[key],'[redacted]');report.error=message.replace(/https?:\S+/g,'[URL]').slice(0,2500);report.pages=contexts.flatMap(c=>c.pages().map(p=>{try{const u=new URL(p.url());return{host:u.hostname,path:u.pathname};}catch{return{path:'closed'};}}));}
finally{for(const c of contexts)await c.close().catch(()=>{});await browser.close();await writeFile(out,JSON.stringify(report,null,2)+'\n');}
if(!report.passed){console.error(report.error);process.exitCode=1;}
