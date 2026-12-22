// TEST_CASES: GPD-T-037
// UINST-R-007, UINST-R-032, UINST-R-043. Disposable release-stack VM only.
import {chromium, expect} from '@playwright/test';
import {readFileSync, writeFileSync} from 'node:fs';
import {resolve} from 'node:path';

const root=resolve(process.env.ANAS_ORIGIN_UI_EVIDENCE || '');
const origin='https://hermes.fixture.test:18447';
const iam='https://auth.fixture.test:18447';
if(!/\/anas-gopeed-bandwidth-core-release-[a-zA-Z0-9]{8}-1$/.test(root)) throw Error('isolated browser scope required');
const ready=JSON.parse(readFileSync(root+'/ready.json'));
if(!ready.hermes || !ready.release_stack || ready.issuer!==iam+'/' || !/^[A-Za-z0-9+/]{43}=$/.test(ready.spki) ||
    ready.proxy!=='socks5://127.0.0.1:18449') throw Error('wrong guest transport');
const browser=await chromium.launch({channel:'chrome',headless:true,proxy:{server:ready.proxy},args:['--ignore-certificate-errors-spki-list='+ready.spki]});
const phase=process.env.ANAS_HERMES_PHASE;
if(!['source','restarted','disabled','restored'].includes(phase)) throw Error('unknown guest checkpoint');
const report={phase,passed:false,checks:{},routes:[]};
const owners=['11111111-1111-4111-8111-111111111111','22222222-2222-4222-8222-222222222222'];
const people=['alice','bob'];
let stage, current;
async function login(index, foreign) {
  const name=people[index], ctx=await browser.newContext();
  await ctx.route('**/*',route=>{
    const url=new URL(route.request().url());
    return [origin,iam].includes(url.origin) ? route.continue() : route.abort();
  });
  const page=await ctx.newPage();
  current=page;
  page.setDefaultNavigationTimeout(150000);
  const callbacks=new Set();
  page.on('response',response=>{
    const u=new URL(response.url());
    if(u.origin===origin && ['/','/oidc/login','/oidc/callback','/auth/login','/auth/callback','/api/auth/me','/api/config','/api/auth/ws-ticket'].includes(u.pathname)) {
      if(report.routes.length<100)report.routes.push([index,u.pathname,response.status()]);
      if(response.status()>=300 && response.status()<400)callbacks.add(u.pathname);
    }
  });
  stage=name+' gateway';
  await page.goto(origin+'/oidc/login?view=instance');
  expect(new URL(page.url()).origin).toBe(iam);
  await page.locator('input[name="user"]').fill(name);
  await page.locator('input[name="password"]').fill('Only-Disposable-Fixture-2026!');
  await page.locator('form').filter({has:page.locator('input[name="user"]')}).locator('[type="submit"]').first().click({timeout:150000});
  await page.waitForURL(u=>u.origin===origin && u.pathname==='/_anas/instance',{waitUntil:'domcontentloaded',timeout:150000});
  expect(callbacks.has('/oidc/callback')).toBe(true);
  if(ready.hermes_accounts && phase==='restored' && index===1) {
    stage='account reinstatement';
    const button=page.getByRole('button',{name:'确认恢复'});
    await expect(button).toBeVisible();
    const before=await page.evaluate(async()=>{
      const state=await (await fetch('/_anas/session')).json();
      const denied=await fetch('/api/auth/me');
      const wrong=await fetch('/_anas/resume',{method:'POST',headers:{'X-CSRF-Token':'wrong'}});
      return [state.resume_required,state.stop_pending,denied.status,wrong.status];
    });
    expect(before).toEqual([true,false,403,403]);
    const resumed=page.waitForResponse(r=>r.url()===origin+'/_anas/resume' && r.request().method()==='POST');
    await button.click();
    expect((await resumed).status()).toBe(204);
    await page.waitForURL(origin+'/',{waitUntil:'domcontentloaded'});
    report.checks.explicit_resume=true;
  }
  stage=name+' application';
  if(foreign) {
    stage='switch IAM account before application callback';
    const replacement=(await foreign.context().cookies(iam)).filter(c=>c.domain.endsWith('fixture.test'));
    expect(replacement.length).toBeGreaterThan(0);
    for(const c of replacement) await ctx.clearCookies({name:c.name,domain:c.domain,path:c.path});
    await ctx.addCookies(replacement);
    const denied=await page.goto(origin+'/auth/login?provider=self-hosted');
    expect(new URL(denied.url()).pathname).toBe('/auth/callback');
    expect(denied.status()).toBe(400);
    expect(await denied.text()).toContain('Wrong instance owner');
    await page.goto(origin+'/_anas/health');
    expect(await page.evaluate(async()=> (await fetch('/api/auth/me')).status)).toBe(401);
    report.checks.wrong_owner_denied=true;
    return;
  }
  const application=await page.goto(origin+'/auth/login?provider=self-hosted');
  if(application.status()>=400){
    const body=await application.text();
    const known=['Unavailable','Provider unreachable','OIDC discovery','CERTIFICATE_VERIFY_FAILED','unable to get local issuer certificate','Missing Authority Key Identifier','CA cert does not include key usage extension','self-signed certificate','Hostname mismatch','Name or service not known','Temporary failure in name resolution','timed out','Connection refused','Network is unreachable','Missing PKCE','Invalid code','issuer mismatch','OAuth state mismatch','Unknown provider','wrong_state'];
    report.failure_classes=known.filter(v=>body.includes(v));
    throw Error('application login failed');
  }
  await expect.poll(()=>callbacks.has('/auth/callback'),{timeout:12000}).toBe(true);
  await page.goto(origin+'/_anas/health');
  const identity=await page.evaluate(async()=>{
    const res=await fetch('/api/auth/me');
    if(res.status!==200)return {status:res.status};
    const {user_id,provider}=await res.json();
    return {user_id,provider};
  });
  expect(identity).toEqual({user_id:owners[index],provider:'self-hosted'});
  expect((await ctx.cookies(origin)).some(c=>c.name.startsWith('__Host-hermes_session_'))).toBe(false);
  expect(await page.evaluate(async()=> (await fetch('/api/auth/ws-ticket',{method:'POST'})).status)).toBe(200);
  report.checks[name+'_double_login']=true;
  return page;
}
const read=(page,index)=>page.evaluate(async other=>{
  const r=await fetch('/api/config?include_defaults=false',{headers:{'X-ANAS-Anchor':other}});
  return (await r.json()).display?.language;
},owners[1-index]);
try {
  const pages=[];
  for(const i of [0,1]) {
    const page=await login(i);pages.push(page);
    if(phase!=='source')continue;
    stage=people[i]+' write preferences';
    const language=['ja','de'][i];
    const status=await page.evaluate(async language=>(await fetch('/api/config',{method:'PUT',headers:{'Content-Type':'application/json'},body:JSON.stringify({config:{display:{language}}})})).status,language);
    expect(status).toBe(200);
  }
  stage='owner isolation';
  for(const i of [0,1])expect(await read(pages[i],i)).toBe(['ja','de'][i]);
  report.checks.settings_isolated=true;
  if(phase==='source') {
    await login(0,pages[1]);
    stage='application logout';
    const statuses=await pages[1].evaluate(async()=>{
      const logout=await fetch('/auth/logout',{method:'POST',redirect:'manual'});
      return [logout.type,(await fetch('/_anas/session')).status,(await fetch('/api/auth/me')).status];
    });
    expect(statuses).toEqual(['opaqueredirect',401,401]);
    report.checks.application_logout=true;
  }
  if(phase==='restarted') {
    stage='IAM backchannel logout';
    const statuses=page=>page.evaluate(()=>Promise.all(['/_anas/session','/api/auth/me'].map(async path=>(await fetch(path)).status)));
    expect(await statuses(pages[0])).toEqual([200,200]);
    const native=await pages[0].context().newPage();
    await native.goto(iam+'/?logout=1');
    const confirm=native.locator('form.confirm button.positive[type="submit"]');
    if(await confirm.isVisible())await confirm.click();
    await expect.poll(()=>statuses(pages[0]),{timeout:20000}).toEqual([401,401]);
    expect(await statuses(pages[1])).toEqual([200,200]);
    report.checks.iam_logout=true;
  }
  if((phase==='restored'||phase==='disabled') && ready.hermes_revocation) {
    const owner=ready.hermes_accounts?1:0,peer=1-owner;
    const checkpoint=ready.hermes_accounts && phase==='restored'?'reenrolled':'enrolled';
    stage='directory revocation';
    const statuses=page=>page.evaluate(()=>Promise.all(['/_anas/session','/api/auth/me'].map(async path=>(await fetch(path)).status)));
    for(const page of pages) expect(await statuses(page)).toEqual([200,200]);
    // Signal the guest only after both sessions have authenticated. Keep
    // these same browser contexts alive until the directory change lands.
    writeFileSync(root+'/hermes-'+checkpoint+'.json',JSON.stringify({...report,phase:checkpoint,passed:true}),{flag:'wx',mode:0o600});
    await expect.poll(()=>statuses(pages[owner]),{timeout:300000,intervals:[1000,2000]}).toEqual([401,401]);
    expect(await statuses(pages[peer])).toEqual([200,200]);
    expect(await read(pages[peer],peer)).toBe(['ja','de'][peer]);
    report.checks.revoked_session_denied=true;
  }
  report.passed=true;
} catch(e) {
  report.error=stage+' '+e.name;
  if(current) report.active_origin=new URL(current.url()).origin;
} finally {
  await browser.close();
  writeFileSync(root+'/hermes-'+phase+'.json',JSON.stringify(report,null,2),{flag:'wx',mode:0o600});
}
if(!report.passed)process.exitCode=1;
