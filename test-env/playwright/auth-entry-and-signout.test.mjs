// TEST_CASES: AUTHUX-T-002
import {after,before,test} from 'node:test';
import {readFile} from 'node:fs/promises';
import assert from 'node:assert/strict';
import {chromium,expect} from '@playwright/test';
const iam='https://auth.example.test',portal='https://portal.example.test',photos='https://photos.example.test';
const script=(await readFile(new URL('../../modules/casdoor/hook/portal-entry.js',import.meta.url),'utf8')).replace('__ANAS_PORTAL_URL__',JSON.stringify(portal+'/')).replace('__ANAS_PORTAL_REDIRECT__','true');
const ui=new URL('../../modules/user_portal/portal/ui/',import.meta.url);
let browser;
before(async()=>{browser=await chromium.launch({headless:true,...(process.env.PLAYWRIGHT_CHROMIUM_EXECUTABLE_PATH?{executablePath:process.env.PLAYWRIGHT_CHROMIUM_EXECUTABLE_PATH}:{})});});
after(async()=>{await browser?.close();});
for(const path of ['/login/built-in','/login/oauth/authorize','/login/saml/authorize/admin/app-test','/account','/apps'])test(path+': recovery extension does not replace native routing or poll account',async()=>{
 const context=await browser.newContext(),page=await context.newPage();let calls=0;
 await context.route('**/*',async route=>{if(new URL(route.request().url()).pathname==='/api/get-account')calls++;await route.fulfill({contentType:'text/html',body:'<main>Native Casdoor</main><script>'+script+'</script>'});});
 try{await page.goto(iam+path);await expect(page.locator('main')).toHaveText('Native Casdoor');assert.equal(page.url(),iam+path);assert.equal(calls,0);}finally{await context.close();}
});
function gate(){let release;const promise=new Promise(r=>release=r);return{promise,release};}
async function fixture(options={}){
 const context=await browser.newContext(),page=await context.newPage();
 const state={authenticated:true,suppressed:false,moduleActive:true,local:0,iam:0,module:0,checks:0,documents:0,failModule:!!options.failModule};
 const nonce='n'.repeat(43),target={id:'immich',name:{en:'Immich'},origin:photos,url:photos+'/.well-known/anas/browser-logout?ticket=fixture',nonce};
 await context.route('**/*',async route=>{
  const request=route.request(),u=new URL(request.url()),p=u.pathname,json=j=>route.fulfill({contentType:'application/json',body:JSON.stringify(j)});
  if(u.origin===photos){
   if(p==='/.well-known/anas/browser-logout')return route.fulfill({contentType:'text/html',body:'<script>const config='+JSON.stringify({parent:portal,nonce,adapter:'immich'})+';'+await readFile(new URL('logout-bridge.js',ui),'utf8')+'</script>'});
   if(p==='/api/users/me')return route.fulfill({status:state.moduleActive?200:401,contentType:'application/json',body:JSON.stringify(state.moduleActive?{id:'fixture-user'}:{})});
   if(p==='/api/auth/logout'){state.module++;if(options.moduleGate)await options.moduleGate.promise;if(state.failModule)return route.abort();state.moduleActive=false;return json({successful:true});}
  }
  if(u.origin===iam){
   if(p==='/api/logout'){state.iam++;if(options.iamGate)await options.iamGate.promise;return json({status:'ok'});}
   if(p==='/api/get-account')return json({status:'error',msg:'Please login first'});
  }
  if(p==='/'||p==='/signed-out'){if(request.isNavigationRequest()&&request.frame()===page.mainFrame())state.documents++;return route.fulfill({contentType:'text/html',body:await readFile(new URL('index.html',ui),'utf8')});}
  if(p.startsWith('/static/'))return route.fulfill({contentType:p.endsWith('.js')?'text/javascript':p.endsWith('.svg')?'image/svg+xml':'text/css',body:await readFile(new URL(p.slice(8),ui),'utf8')});
  if(p==='/api/bootstrap')return json({authenticated:state.authenticated,silent_login_allowed:!state.suppressed,csrf:'fixture',language:options.language||'en'});
  if(p==='/api/me')return json({person:{anchor:'fixture',username:'alice',display_name:'Alice'},csrf:'fixture',actions:[]});
  if(p==='/api/apps')return json({groups:[]});
  if(p==='/api/logout/complete'){state.local++;if(options.localGate)await options.localGate.promise;state.authenticated=false;state.suppressed=true;return json({local:'logged_out',iam_endpoint:iam+'/api/logout',targets:[target]});}
  if(p==='/login'){state.checks++;return route.fulfill({contentType:'text/html',body:'<h1>Explicit login</h1>'});}
  return route.fulfill({status:404,contentType:'application/json',body:'{}'});
 });
 await page.goto(portal+'/');await expect(page.locator('#logout')).toBeVisible();return{context,page,state};
}
test('logout immediately shows stable home; one named card follows local, IAM and module confirmation',async()=>{
 const localGate=gate(),iamGate=gate(),moduleGate=gate(),f=await fixture({localGate,iamGate,moduleGate});
 try{
  await f.page.locator('#logout').click();await expect.poll(()=>f.state.local).toBe(1);
  assert.equal(f.page.url(),portal+'/');await expect(f.page.locator('body')).toHaveAttribute('data-page','login');
  await expect(f.page.getByText('Alice',{exact:true})).toHaveCount(0);await expect(f.page.locator('#logout-feedback')).toBeVisible();
  const signin=f.page.locator('.hero a[href^="/login"]');const position=await signin.boundingBox();
  await expect(f.page.locator('.logout-results')).toBeHidden();await expect(f.page.locator('#notice')).toBeHidden();
  localGate.release();await expect.poll(()=>f.state.iam).toBe(1);
  iamGate.release();await expect.poll(()=>f.state.module).toBe(1);
  await f.page.locator('#logout-feedback summary').click();await expect(f.page.locator('.logout-results')).toContainText('Immich');
  assert.equal(await f.page.locator('#logout-feedback').textContent().then(s=>s.includes('photos.example.test')),false);
  assert.deepEqual(await signin.boundingBox(),position);
  moduleGate.release();await expect(f.page.locator('.operation-summary')).toHaveText('This browser has signed out of IAM and the connected applications.');
  assert.equal(f.state.documents,1);assert.equal(f.state.checks,0);assert.equal(f.state.moduleActive,false);
  const receipt=await f.page.evaluate(()=>sessionStorage.getItem('anas.portal.logout'));assert.doesNotMatch(receipt,/https:|nonce|ticket|Alice|fixture-user/);
 }finally{localGate.release();iamGate.release();moduleGate.release();await f.context.close();}
});
test('dismissing feedback keeps cleanup alive and refresh never silently signs in',async()=>{
 const moduleGate=gate(),f=await fixture({moduleGate});try{
  await f.page.locator('#logout').click();await expect.poll(()=>f.state.module).toBe(1);
  await f.page.getByRole('button',{name:'Dismiss',exact:true}).click();await expect(f.page.locator('#logout-feedback')).toHaveCount(0);
  moduleGate.release();await expect.poll(()=>f.state.moduleActive).toBe(false);
  await f.page.reload();await expect(f.page.locator('body')).toHaveAttribute('data-page','login');assert.equal(f.state.checks,0);
  await f.page.locator('.hero a[href^="/login"]').click();await expect(f.page.getByRole('heading',{name:'Explicit login'})).toBeVisible();assert.equal(f.state.checks,1);
 }finally{moduleGate.release();await f.context.close();}
});
test('uncertain module response stays unknown; retry skips confirmed IAM',async()=>{
 const f=await fixture({failModule:true});try{
  await f.page.locator('#logout').click();await expect(f.page.locator('#iam-retry')).toBeVisible();
  await f.page.locator('#logout-feedback summary').click();await expect(f.page.locator('.logout-results [data-status=unknown]')).toHaveCount(1);
  f.state.failModule=false;await f.page.locator('#iam-retry').click();await expect(f.page.locator('.operation-summary')).toHaveText('This browser has signed out of IAM and the connected applications.');
  assert.equal(f.state.iam,1);assert.equal(f.state.module,2);assert.equal(f.state.local,2);
 }finally{await f.context.close();}
});
test('same-browser tabs clear private content before local sign-out returns',async()=>{
 const localGate=gate(),f=await fixture({localGate}),other=await f.context.newPage();try{
  await other.goto(portal+'/');await expect(other.locator('#logout')).toBeVisible();
  await f.page.locator('#logout').click();await expect(other.locator('body')).toHaveAttribute('data-page','login');
  await expect(other.getByText('Alice',{exact:true})).toHaveCount(0);
  await other.reload();await expect(other.locator('body')).toHaveAttribute('data-page','login');assert.equal(f.state.checks,0);
  localGate.release();await expect(f.page.locator('.operation-summary')).toContainText('has signed out');
 }finally{localGate.release();await f.context.close();}
});
test('interrupted receipts restore unknown without exposing stored arbitrary fields',async()=>{
 const f=await fixture();try{
  f.state.authenticated=false;f.state.suppressed=true;
  await f.page.evaluate(()=>sessionStorage.setItem('anas.portal.logout',JSON.stringify({id:'old',expires:Date.now()+60000,results:[{id:'iam',name:{en:'SSO'},status:'working',url:'secret'}]})));
  await f.page.reload();await expect(f.page.locator('#iam-retry')).toBeVisible();await f.page.locator('#logout-feedback summary').click();await expect(f.page.locator('[data-status=unknown]')).toHaveCount(1);
  assert.doesNotMatch(await f.page.evaluate(()=>sessionStorage.getItem('anas.portal.logout')),/secret/);assert.equal(f.state.checks,0);
 }finally{await f.context.close();}
});

test('narrow feedback remains within the viewport without moving the sign-in control',async()=>{
 const moduleGate=gate(),f=await fixture({moduleGate});try{
  await f.page.setViewportSize({width:320,height:640});await f.page.locator('.bottom-nav a[href="#/account/profile"]').click();await f.page.getByRole('button',{name:'Sign out',exact:true}).filter({visible:true}).click();await expect.poll(()=>f.state.module).toBe(1);
  const before=await f.page.locator('.hero a[href^="/login"]').boundingBox();await f.page.locator('#logout-feedback summary').click();
  assert.deepEqual(await f.page.locator('.hero a[href^="/login"]').boundingBox(),before);
  assert.ok(await f.page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth));
  if(process.env.AUTHUX_SCREENSHOT_DIR)await f.page.screenshot({path:process.env.AUTHUX_SCREENSHOT_DIR+'/logout-working-320.png'});
 }finally{moduleGate.release();await f.context.close();}
});

for(const language of ['zh-CN','zh-TW','en','ja','ko','fr','de','es'])for(const width of [320,390,1280])test(`logout text uses available space without overlapping controls: ${language}, ${width}px`,async()=>{
 const f=await fixture({language});try{
  await f.page.setViewportSize({width,height:width===1280?800:740});f.state.authenticated=false;f.state.suppressed=true;
  for(const status of ['unknown','signed_out']){
   await f.page.evaluate(status=>sessionStorage.setItem('anas.portal.logout',JSON.stringify({id:'layout-'+status,expires:Date.now()+60000,results:['portal','iam','nextcloud','immich'].map(id=>({id,name:{},status:id==='portal'?'signed_out':status}))})),status);
   await f.page.reload();const card=f.page.locator('#logout-feedback');await expect(card).toBeVisible();
   const signin=f.page.locator('.hero a[href^="/login"]'),before=await signin.boundingBox();
   const geometry=await card.evaluate(card=>{
    const summary=card.querySelector('.operation-summary'),close=card.querySelector('.operation-close'),range=document.createRange();range.selectNodeContents(summary);
    return{card:card.getBoundingClientRect().toJSON(),summary:summary.getBoundingClientRect().toJSON(),close:close.getBoundingClientRect().toJSON(),text:range.getBoundingClientRect().toJSON(),viewport:innerWidth,overflow:document.documentElement.scrollWidth>innerWidth};
   });
   assert.ok(geometry.text.width>=geometry.summary.width*.7,'summary should use the available line width instead of a narrow definition-list column: '+JSON.stringify(geometry));
   assert.ok(geometry.summary.right<=geometry.close.left,'dismiss must have its own space');
   assert.ok(geometry.close.right<=geometry.card.right&&geometry.card.right<=geometry.viewport&&!geometry.overflow);
   await card.locator('summary').click();await expect(card.locator('.logout-results li')).toHaveCount(4);
   assert.deepEqual(await signin.boundingBox(),before,'expansion must not move Sign in');
   const rows=await card.locator('.logout-results li').evaluateAll(rows=>rows.map(row=>{const [name,status]=[...row.children].map(node=>node.getBoundingClientRect());return{nameRight:name.right,statusLeft:status.left,overflow:row.scrollWidth>row.clientWidth};}));
   assert.ok(rows.every(row=>row.nameRight<=row.statusLeft&&!row.overflow),'application names and statuses must remain separate');
   await expect(card.locator('#iam-retry')).toBeVisible({visible:status==='unknown'});
   if(process.env.AUTHUX_SCREENSHOT_DIR)await f.page.screenshot({path:`${process.env.AUTHUX_SCREENSHOT_DIR}/logout-${language}-${width}-${status}.png`});
  }
 }finally{await f.context.close();}
});
