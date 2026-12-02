// TEST_CASES: AUTHUX-T-003
// Real LLNG native logout, using only a disposable fake directory.
import {readFile,writeFile,access} from 'node:fs/promises';
import {writeFileSync} from 'node:fs';
import assert from 'node:assert/strict';
import {chromium,expect as nativeExpect} from '@playwright/test';
const expect=nativeExpect.configure({timeout:60000});
const cfg=JSON.parse(await readFile(process.env.ANAS_AUTH_BROWSER_INPUT,'utf8'));
const fixtureDomain = new URL(cfg.portal).hostname.endsWith('.llngtest.invalid') ? 'llngtest.invalid' : 'mailschema.invalid';
assert.ok(new URL(cfg.portal).hostname.endsWith('.' + fixtureDomain));
const out=process.env.ANAS_AUTH_BROWSER_REPORT,report={passed:false,checks:[]};
const contexts=[];
const flush=()=>writeFileSync(out,JSON.stringify(report,null,2)+'\n',{mode:0o600});
const record=name=>{report.checks.push({name,passed:true});flush();};
const phase=name=>{report.phase=name;flush();};
phase('connecting-browser');
const browser=process.env.ANAS_TEST_BROWSER_WS_ENDPOINT
 ? await chromium.connect(process.env.ANAS_TEST_BROWSER_WS_ENDPOINT,{timeout:60000})
 : await chromium.launch({headless:true,executablePath:process.env.PLAYWRIGHT_CHROMIUM_EXECUTABLE_PATH||undefined,args:[`--host-resolver-rules=MAP *.${fixtureDomain} ${process.env.ANAS_TEST_ENTRY_IP||'127.0.0.1'}`,'--no-proxy-server']});
async function fresh(username=cfg.username,passwordValue=cfg.password){
 const context=await browser.newContext({ignoreHTTPSErrors:true});contexts.push(context);
 await context.addInitScript(()=>{if(globalThis.PublicKeyCredential)PublicKeyCredential.isConditionalMediationAvailable=async()=>false;});
 const page=await context.newPage();page.setDefaultNavigationTimeout(90000);
 phase('opening-portal-login');
 await page.goto(cfg.portal+'/login',{waitUntil:'domcontentloaded'});
 phase('entering-directory-password');
 const user=page.locator('input[name=user],input#input,input[name=username],input[type=text]').filter({visible:true}).first();
 await user.fill(username);
 const password=page.locator('input[type=password]').filter({visible:true}).first();
 await password.fill(passwordValue);
 await page.locator('form').filter({has:password}).first().locator('[type=submit]').first().click();
 await expect(page.locator('body[data-page=home]')).toHaveCount(1);
 phase('portal-authenticated');
 return{context,page};
}
try{
 const a=await fresh(),b=await fresh();assert.equal(await a.page.evaluate(async()=> (await fetch('/api/me',{cache:'no-store'})).status),200);assert.equal(await b.page.evaluate(async()=> (await fetch('/api/me',{cache:'no-store'})).status),200);record('two real LLNG portal sessions established');
 let callbacks=0,checks=0;a.page.on('request',r=>{const u=new URL(r.url());if(u.pathname==='/oidc/logout-callback')callbacks++;if(u.pathname==='/login'&&u.searchParams.get('check')==='1')checks++;});
 await a.page.locator('#logout').click();await expect(a.page.locator('.operation-summary')).toHaveText('This browser has signed out of IAM and the connected applications.');await expect(a.page.locator('body[data-page=login]')).toHaveCount(1);assert.equal(new URL(a.page.url()).pathname,'/');assert.equal(callbacks,1);record('standard LLNG top-level logout returns to anonymous home and confirms the receipt');
 assert.equal(await a.page.evaluate(async()=> (await fetch('/api/me',{cache:'no-store'})).status),401);assert.equal(await b.page.evaluate(async()=> (await fetch('/api/me',{cache:'no-store'})).status),200);record('local session ends while the independent browser remains authenticated');
 await a.page.reload();await expect(a.page.locator('body[data-page=login]')).toHaveCount(1);assert.equal(checks,0);record('home reload suppresses silent login after LLNG logout');
 const c=await fresh();
 await c.page.evaluate(async()=>{const b=await(await fetch('/api/bootstrap')).json(),form=document.createElement('form');form.method='POST';form.action='/api/reauth';const csrf=document.createElement('input');csrf.name='csrf';csrf.value=b.csrf;form.append(csrf);document.body.append(form);form.submit();});
 const user=c.page.locator('input[name=user]').filter({visible:true}).first();await user.fill(cfg.username);await c.page.locator('input[type=password]').filter({visible:true}).first().fill(cfg.password);await c.page.locator('form').filter({has:user}).locator('[type=submit]').first().click();await expect(c.page.locator('body[data-page=home]')).toHaveCount(1);
 assert.equal(await c.page.evaluate(async()=> (await fetch('/api/me')).status),200);assert.equal(await b.page.evaluate(async()=> (await fetch('/api/me')).status),200);record('real fresh OIDC reauthentication preserves the parent session and independent browser');
 const bob=await fresh(cfg.peer_username||'bob',cfg.bob_password);
 await writeFile(process.env.ANAS_LLNG_DIRECTORY_READY,'ready');
 await expect.poll(async()=>{try{await access(process.env.ANAS_LLNG_DIRECTORY_DONE);return true;}catch{return false;}},{timeout:120000}).toBe(true);
 assert.equal(await c.page.evaluate(async()=> (await fetch('/api/me')).status),401);assert.equal(await b.page.evaluate(async()=> (await fetch('/api/me')).status),401);assert.equal(await bob.page.evaluate(async()=> (await fetch('/api/me')).status),200);record('real directory disable revokes both target portal sessions including reauthentication; another user stays authenticated');
 report.passed=true;
}catch(error){let message=String(error.message);for(const value of [cfg.password,cfg.bob_password])if(value)message=message.replaceAll(value,'[redacted]');const pages=contexts.flatMap(c=>c.pages());report.pages=pages.map(p=>({host:new URL(p.url()).hostname,path:new URL(p.url()).pathname,closed:p.isClosed()}));report.logout_statuses=await Promise.all(pages.map(p=>Promise.race([p.locator('#logout-feedback .logout-results li').evaluateAll(rows=>rows.map(row=>({name:row.firstElementChild?.textContent,status:row.querySelector('[data-status]')?.dataset.status}))).catch(()=>[]),new Promise(resolve=>setTimeout(()=>resolve([]),1000))])));report.error=message.replace(/https?:\S+/g,'[URL]').slice(0,2000);}
finally{for(const c of contexts)await c.close();await browser.close();await writeFile(out,JSON.stringify(report,null,2)+'\n');}
if(!report.passed)process.exitCode=1;
