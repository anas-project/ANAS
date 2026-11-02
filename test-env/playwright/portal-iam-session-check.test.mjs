// TEST_CASES: PORTALSSO-T-002
import {after,before,test} from 'node:test';
import {readFile} from 'node:fs/promises';
import assert from 'node:assert/strict';
import {chromium,expect} from '@playwright/test';
let browser;
before(async()=>{browser=await chromium.launch({headless:true,...(process.env.PLAYWRIGHT_CHROMIUM_EXECUTABLE_PATH?{executablePath:process.env.PLAYWRIGHT_CHROMIUM_EXECUTABLE_PATH}:{})});});
after(async()=>{await browser?.close();});
const origin='https://portal.example.test',directory=new URL('../../modules/user_portal/portal/ui/',import.meta.url);
async function fixture(result='required',start='/',authenticated=false,options={}){
 const context=await browser.newContext(),page=await context.newPage();let checks=0,completions=0,expired=false,nonce='',actor='alice',releasePreferences;const preferencesGate=new Promise(resolve=>{releasePreferences=resolve;});const navigations=[];
 page.on('framenavigated',frame=>{if(frame===page.mainFrame())navigations.push(frame.url());});
 if(options.clock)await page.clock.install();
 await context.route('**/*',async route=>{
  const request=route.request(),url=new URL(request.url()),path=url.pathname;
  const json=(data,status=200)=>route.fulfill({status,contentType:'application/json',body:JSON.stringify(data)});
  if(path==='/'||path==='/signed-out')return route.fulfill({contentType:'text/html',body:await readFile(new URL('index.html',directory),'utf8')});
  if(path.startsWith('/static/'))return route.fulfill({contentType:path.endsWith('.js')?'text/javascript':path.endsWith('.svg')?'image/svg+xml':'text/css',body:await readFile(new URL(path.slice(8),directory),'utf8')});
  if(path==='/api/bootstrap')return json({language:'en',authenticated,csrf:'fixture'});
  if(path==='/login'){
   if(url.searchParams.get('check')!=='1')return route.fulfill({contentType:'text/html',body:'<h1>Native sign in</h1>'});
   assert.equal(request.frame().parentFrame(),page.mainFrame());nonce=url.searchParams.get('frame');assert.match(nonce,/^[A-Za-z0-9_-]{43}$/);checks++;
   if(result==='waiting')return route.fulfill({contentType:'text/html',headers:options.blocked?{'Content-Security-Policy':"frame-ancestors 'none'"}:{},body:'<!doctype html><title>Waiting</title>'});
   const status=result==='success'?'authorized':result;
   return route.fulfill({contentType:'text/html',body:`<!doctype html><script>parent.postMessage(${JSON.stringify({protocol:'anas.iam-check/v1',nonce,status})},${JSON.stringify(origin)});</script>`});
  }
  if(path==='/api/login-check/complete'){
   assert.equal(request.headers()['x-csrf-token'],'fixture');assert.equal(request.postDataJSON().nonce,nonce);completions++;
   if(options.reject)return json({error:'authentication_rejected'},401);
   if(!options.cookiesBlocked)authenticated=true;return json({authenticated:true});
  }
  if(path==='/api/me'&&expired){expired=false;return json({error:'authentication_required'},401);}
  if(path==='/api/me')return json({person:{anchor:actor,username:actor,display_name:actor,groups:[]},csrf:'fixture',actions:[],preferences:options.scopedApps?{theme:actor==='alice'?'system':'light',pinned:[]}: {}});
  if(path==='/api/me/preferences'){await preferencesGate;return json({preferences:{theme:'dark',pinned:['alice-private']}});}
  if(path==='/api/apps')return json({groups:options.scopedApps?[{kind:'user',display_name:'Applications',categories:[{id:'files',display_name:'Files',applications:[{name:actor==='alice'?'alice-private':'bob-files',display_name:actor==='alice'?'Alice private':'Bob files',summary:'Test app',url:'https://files.example.test/',icons:{}}]}]}]:[]});
  if(path==='/api/themes')return json({themes:[]});
  return route.fulfill({status:404,body:'{}'});
 });
 await page.goto(origin+start);return {context,page,checks:()=>checks,completions:()=>completions,navigations,nonce:()=>nonce,expire:()=>{authenticated=false;expired=true;},switchUser:(expireSession=true)=>{actor='bob';authenticated=!expireSession;expired=expireSession;},releasePreferences};
}
async function waiting(f){await expect(f.page.locator('iframe[title="IAM sign-in check"]')).toHaveCount(1);await expect.poll(f.checks).toBe(1);}
async function message(f,data,originOverride=origin,source='frame'){
 await f.page.evaluate(({data,originOverride,source})=>{
  const frame=document.querySelector('iframe[title="IAM sign-in check"]');
  window.dispatchEvent(new MessageEvent('message',{origin:originOverride,source:source==='frame'?frame.contentWindow:window,data}));
 },{data,originOverride,source});
}
test('anonymous entry checks IAM once inside an iframe without navigating the main document',async()=>{const f=await fixture();try{await expect.poll(f.checks).toBe(1);await expect(f.page.locator('iframe')).toHaveCount(0);await expect(f.page.getByRole('link',{name:'Sign in',exact:true})).toBeVisible();assert.equal(f.navigations.length,1);assert.equal(f.completions(),0);await expect(f.page).toHaveURL(origin+'/');}finally{await f.context.close();}});
test('successful IAM check confirms once and renders the portal in the original document',async()=>{const f=await fixture('success','/#/account/profile');try{await expect(f.page.locator('body[data-page=account-profile]')).toHaveCount(1);assert.equal(f.checks(),1);assert.equal(f.completions(),1);assert.equal(f.navigations.length,1);await expect(f.page).toHaveURL(origin+'/#/account/profile');}finally{await f.context.close();}});
test('failed IAM check stays on login and supports explicit retry without a reload',async()=>{const f=await fixture('failed');try{const retry=f.page.getByRole('button',{name:'Retry sign-in check'});await expect(retry).toBeVisible();assert.equal(f.checks(),1);await retry.click();await expect.poll(f.checks).toBe(2);await expect(retry).toBeVisible();assert.equal(f.navigations.length,1);}finally{await f.context.close();}});
for(const [start,authenticated]of [['/signed-out',false],['/#/recover',false],['/',true]])test(`no IAM check for ${start} authenticated=${authenticated}`,async()=>{const f=await fixture('required',start,authenticated);try{await expect(f.page.locator('body[data-page]')).toHaveCount(1);await f.page.waitForLoadState('networkidle');assert.equal(f.checks(),0);}finally{await f.context.close();}});
test('session lost during portal navigation checks IAM and preserves the requested route without reloading',async()=>{const f=await fixture('success','/',true);try{await expect(f.page.locator('body[data-page=home]')).toHaveCount(1);f.expire();await f.page.evaluate(()=>{location.hash='#/account/profile';});await expect(f.page.locator('body[data-page=account-profile]')).toHaveCount(1);assert.equal(f.checks(),1);assert.equal(f.completions(),1);assert.equal(f.navigations.length,2);assert.equal(new URL(f.navigations[1]).hash,'#/account/profile');}finally{await f.context.close();}});
test('messages with wrong origin, window, nonce, protocol or status cannot finish the check',async()=>{const f=await fixture('waiting');try{await waiting(f);const valid={protocol:'anas.iam-check/v1',nonce:f.nonce(),status:'authorized'};
 for(const [data,site,source]of [[valid,'https://evil.example','frame'],[valid,origin,'parent'],[{...valid,nonce:'wrong'},origin,'frame'],[{...valid,protocol:'wrong'},origin,'frame'],[{...valid,status:'unknown'},origin,'frame']])await message(f,data,site,source);
 assert.equal(f.completions(),0);await expect(f.page.locator('iframe')).toHaveCount(1);
 await message(f,{...valid,status:'required'});await expect(f.page.locator('iframe')).toHaveCount(0);assert.equal(f.completions(),0);assert.equal(f.navigations.length,1);
 }finally{await f.context.close();}});
for(const blocked of [false,true])test(`timeout and blocked frames fall back without a reload, blocked=${blocked}`,async()=>{const f=await fixture('waiting','/',false,{clock:true,blocked});try{await waiting(f);await f.page.clock.runFor(21000);await expect(f.page.getByRole('button',{name:'Retry sign-in check'})).toBeVisible();await expect(f.page.locator('iframe')).toHaveCount(0);assert.equal(f.completions(),0);assert.equal(f.checks(),1);assert.equal(f.navigations.length,1);}finally{await f.context.close();}});
for(const options of [{reject:true},{cookiesBlocked:true}])test(`failed confirmation or blocked session cookies cannot enter the portal: ${JSON.stringify(options)}`,async()=>{const f=await fixture('success','/',false,options);try{await expect(f.page.getByRole('button',{name:'Retry sign-in check'})).toBeVisible();await expect(f.page.locator('body[data-page=login]')).toHaveCount(1);assert.equal(f.completions(),1);assert.equal(f.navigations.length,1);}finally{await f.context.close();}});
test('leaving for password recovery cancels a pending check and ignores a late result',async()=>{const f=await fixture('waiting');try{await waiting(f);await f.page.evaluate(()=>{window.__oldCheckFrame=document.querySelector('iframe').contentWindow;location.hash='#/recover';});await expect(f.page.locator('body[data-page=recover]')).toHaveCount(1);await expect(f.page.locator('iframe')).toHaveCount(0);await f.page.evaluate(nonce=>window.dispatchEvent(new MessageEvent('message',{origin:location.origin,source:window.__oldCheckFrame,data:{protocol:'anas.iam-check/v1',nonce,status:'authorized'}})),f.nonce());assert.equal(f.completions(),0);}finally{await f.context.close();}});
test('manual sign in cancels a pending hidden check',async()=>{const f=await fixture('waiting');try{await waiting(f);await f.page.getByRole('link',{name:'Sign in',exact:true}).click();await expect(f.page.getByRole('heading',{name:'Native sign in'})).toBeVisible();assert.equal(f.completions(),0);assert.equal(f.checks(),1);}finally{await f.context.close();}});
test('pagehide cancels a waiting check and leaves a retry instead of a stuck status',async()=>{const f=await fixture('waiting');try{await waiting(f);await f.page.evaluate(()=>window.dispatchEvent(new Event('pagehide')));await expect(f.page.locator('iframe')).toHaveCount(0);await expect(f.page.getByRole('button',{name:'Retry sign-in check'})).toBeVisible();assert.equal(f.completions(),0);}finally{await f.context.close();}});

for(const expireSession of [true,false])test(`a new IAM identity clears old applications, dialogs and late preference responses, expired=${expireSession}`,async()=>{
 const f=await fixture('success','/',true,{scopedApps:true});
 try{
  await expect(f.page.getByText('Alice private',{exact:true})).toBeVisible();
  const pending=f.page.waitForRequest(request=>new URL(request.url()).pathname==='/api/me/preferences');
  await f.page.getByRole('button',{name:/^Theme: /}).click();await pending;
  await f.page.keyboard.press('Control+k');await expect(f.page.locator('dialog.palette')).toBeVisible();
  f.switchUser(expireSession);await f.page.evaluate(()=>{location.hash='#/apps';});
  await expect(f.page.getByText('Bob files',{exact:true})).toBeVisible();await expect(f.page.getByText('Alice private',{exact:true})).toHaveCount(0);await expect(f.page.locator('dialog')).toHaveCount(0);
  f.releasePreferences();await f.page.waitForLoadState('networkidle');await expect(f.page.locator('html')).toHaveAttribute('data-theme','light');assert.equal(f.navigations.length,2);
 }finally{f.releasePreferences();await f.context.close();}
});
