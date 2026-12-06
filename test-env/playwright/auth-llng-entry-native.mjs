// TEST_CASES: AUTHUX-T-011, PORTALUX-T-007
// LLNG takes over the directory login entry and portal language (AUTHUX-R-001/002/004) and the login-page
// change-password entry (PORTALUX-R-033). Runs against a disposable fake directory on the test server only.
import {readFile,writeFile} from 'node:fs/promises';
import {writeFileSync} from 'node:fs';
import assert from 'node:assert/strict';
import {chromium,expect as nativeExpect} from '@playwright/test';
const expect=nativeExpect.configure({timeout:60000});
const cfg=JSON.parse(await readFile(process.env.ANAS_AUTH_BROWSER_INPUT,'utf8'));
const portal=new URL(cfg.portal),iam=new URL(cfg.iam),manager=new URL(cfg.manager);
const fixtureDomain='llngtest.invalid';
for(const u of [portal,iam,manager])assert.ok(u.hostname.endsWith('.'+fixtureDomain),'only the fake test domain is allowed');
const languages=['zh-CN','zh-TW','en','ja','ko','fr','de','es'];
const out=process.env.ANAS_AUTH_BROWSER_REPORT,report={passed:false,checks:[]};
const contexts=[];
const flush=()=>writeFileSync(out,JSON.stringify(report,null,2)+'\n',{mode:0o600});
const record=name=>{report.checks.push({name,passed:true});flush();};
const browser=await chromium.launch({headless:true,executablePath:process.env.PLAYWRIGHT_CHROMIUM_EXECUTABLE_PATH||undefined,args:[`--host-resolver-rules=MAP *.${fixtureDomain} ${process.env.ANAS_TEST_ENTRY_IP||'127.0.0.1'}`,'--no-proxy-server']});
async function context(){const c=await browser.newContext({ignoreHTTPSErrors:true});contexts.push(c);const page=await c.newPage();page.setDefaultNavigationTimeout(90000);return{c,page};}
async function signIn(page){
 const user=page.locator('input[name=user]').filter({visible:true}).first();await user.fill(cfg.username);
 const password=page.locator('input[type=password]').filter({visible:true}).first();await password.fill(cfg.password);
 await page.locator('form').filter({has:password}).first().locator('[type=submit]').first().click();
}
const authorizeRequests=page=>{const seen=[];page.on('request',r=>{const u=new URL(r.url());if(u.hostname===iam.hostname&&u.pathname.endsWith('/oauth2/authorize'))seen.push(u);});return seen;};
const noTokens=u=>!/(access_token|id_token|refresh_token|code=)/.test(u.search+u.hash);
try{
 // R-001/R-002: opening the LLNG entry directly signs in with the directory and lands on the portal home.
 {const {page}=await context();await page.goto(iam.href,{waitUntil:'domcontentloaded'});
  await expect(page.locator('input[type=password]').filter({visible:true})).toHaveCount(1);record('anonymous LLNG entry shows the directory sign-in form');
  await signIn(page);await expect(page.locator('body[data-page=home]')).toHaveCount(1);
  const landed=new URL(page.url());assert.equal(landed.hostname,portal.hostname);assert.ok(noTokens(landed));
  assert.equal(await page.evaluate(async()=> (await fetch('/api/me',{cache:'no-store'})).status),200);record('direct LLNG sign-in lands on the portal home without tokens in the URL');
  await page.goto(iam.href,{waitUntil:'domcontentloaded'});await expect(page.locator('body[data-page=home]')).toHaveCount(1);assert.equal(new URL(page.url()).hostname,portal.hostname);record('existing LLNG session opening the entry returns to the portal home');
  const managerStatus=await page.evaluate(async url=>{try{const r=await fetch(url,{credentials:'include',redirect:'manual'});return r.type==='opaqueredirect'?302:r.status;}catch{return 0;}},manager.href);
  assert.notEqual(managerStatus,200,'a directory account without the admin group must not open the LLNG Manager');record('the login entry grants no LLNG Manager access to an ordinary directory account');}
 // R-002 negative: an arbitrary redirect target in the request is ignored.
 {const {page}=await context();const evil=Buffer.from('https://evil.example.org/').toString('base64');
  await page.goto(iam.href+'?url='+encodeURIComponent(evil),{waitUntil:'domcontentloaded'});await signIn(page);
  await expect.poll(()=>new URL(page.url()).hostname).not.toBe('evil.example.org');assert.ok([portal.hostname,iam.hostname].includes(new URL(page.url()).hostname));record('an untrusted url parameter is not used as the post-login target');}
 // R-004: the portal language reaches LLNG through ui_locales, and the change-password entry carries it back.
 for(const code of languages){
  const {page}=await context();const seen=authorizeRequests(page);
  await page.goto(portal.href+'?lang='+encodeURIComponent(code),{waitUntil:'domcontentloaded'});await expect(page.locator('html')).toHaveAttribute('lang',code);
  await expect.poll(()=>seen.filter(u=>u.searchParams.get('prompt')==='none').length).toBeGreaterThan(0);
  assert.ok(seen.filter(u=>u.searchParams.get('prompt')==='none').every(u=>u.searchParams.get('ui_locales')===code));record(code+': silent check sends ui_locales to LLNG');
  await page.locator('a.button[href="/login"]').click();await expect(page.locator('input[type=password]').filter({visible:true})).toHaveCount(1);
  const login=seen.filter(u=>u.searchParams.get('prompt')!=='none').at(-1);assert.equal(login?.searchParams.get('ui_locales'),code);
  // Fixed fallback: zh-TW -> zh_TW or zh; languages LLNG does not ship -> en.
  const available=await page.evaluate(()=>window.availableLanguages||[]);
  const want=(code==='zh-CN'?['zh']:code==='zh-TW'?['zh_TW','zh']:[code]).find(l=>available.includes(l))||'en';
  await nativeExpect.poll(()=>page.evaluate(()=>window.currentLanguage||'')).toBe(want);
  const shown=await page.evaluate(()=>window.currentLanguage||'');
  const blank=await page.locator('[trspan]').filter({visible:true}).evaluateAll(nodes=>nodes.filter(n=>!n.textContent.trim()).length);assert.equal(blank,0);
  report.checks.push({name:code+': LLNG language shown',value:shown,passed:true});record(code+': sign-in sends ui_locales and LLNG renders without untranslated labels');
  const entry=page.locator(`a[href^="${portal.origin}"]`).filter({visible:true}).filter({hasText:/./}).first();await expect(entry).toBeVisible();
  await entry.click();await expect(page.locator('body[data-page=recover]')).toHaveCount(1);
  assert.equal(new URL(page.url()).hostname,portal.hostname);await expect(page.locator('html')).toHaveAttribute('lang',code);record(code+': LLNG change-password entry opens the portal recovery page in the same language');
 }
 report.passed=true;
}catch(error){let message=String(error.message);if(cfg.password)message=message.replaceAll(cfg.password,'[redacted]');report.error=message.replace(/https?:\S+/g,'[URL]').slice(0,2000);}
finally{for(const c of contexts)await c.close();await browser.close();await writeFile(out,JSON.stringify(report,null,2)+'\n',{mode:0o600});}
if(!report.passed)process.exitCode=1;
