// TEST_CASES: AUTHUX-T-006
import {after,before,test} from 'node:test';
import {readFile} from 'node:fs/promises';
import assert from 'node:assert/strict';
import {chromium,expect} from '@playwright/test';
const iam='https://auth.example.test',portal='https://portal.example.test';
const source=await readFile(new URL('../../modules/casdoor/hook/portal-entry.js',import.meta.url),'utf8');
const ui=new URL('../../modules/user_portal/portal/ui/',import.meta.url);
let browser;before(async()=>{browser=await chromium.launch({headless:true,...(process.env.PLAYWRIGHT_CHROMIUM_EXECUTABLE_PATH?{executablePath:process.env.PLAYWRIGHT_CHROMIUM_EXECUTABLE_PATH}:{})});});after(async()=>{await browser?.close();});
const hint=reason=>({status:'error',data:null,data3:null,data2:{protocol:'anas.ldap-password/v1',reason}});
async function fixture(path,result,options={}){
 const context=await browser.newContext(),page=await context.newPage();let calls=0,release;
 const gate=new Promise(r=>release=r);
 await context.addInitScript(()=>localStorage.setItem('language','fr'));
 await context.route('**/*',async route=>{
  const u=new URL(route.request().url()),json=j=>route.fulfill({contentType:'application/json',body:JSON.stringify(j)});
  if(u.origin===iam&&u.pathname==='/api/get-account')return json({status:'error'});
  if(u.origin===iam&&u.pathname==='/api/login'){calls++;if(options.delay)await gate;return route.fulfill({status:options.http||200,contentType:'application/json',body:JSON.stringify(result)});}
  if(u.origin===iam){const script=source.replace('__ANAS_PORTAL_URL__',JSON.stringify(portal+'/')).replace('__ANAS_PORTAL_REDIRECT__','false');return route.fulfill({contentType:'text/html; charset=utf-8',body:'<main><input type=password value="FixtureOnlyPassword"><button onclick="fetch(\'/api/login\',{method:\'POST\',body:JSON.stringify({username:\'fixture\',password:\'FixtureOnlyPassword\'})}).then(r=>r.json()).then(j=>window.lastResult=j)">Submit</button></main><script>'+script+'</script>'});}
  if(u.pathname==='/')return route.fulfill({contentType:'text/html; charset=utf-8',body:await readFile(new URL('index.html',ui),'utf8')});
  if(u.pathname.startsWith('/static/'))return route.fulfill({contentType:u.pathname.endsWith('.js')?'text/javascript':u.pathname.endsWith('.svg')?'image/svg+xml':'text/css',body:await readFile(new URL(u.pathname.slice(8),ui),'utf8')});
  if(u.pathname==='/api/bootstrap')return json({authenticated:false,csrf:'fixture',language:u.searchParams.get('lang')||'en'});
  return route.abort();
 });
 await page.goto(iam+path);return{context,page,calls:()=>calls,release};
}
for(const path of ['/login/anas','/login/oauth/authorize','/login/saml/authorize/admin/app-test'])for(const reason of ['expired','change_required'])test(path+': '+reason+' goes to the fixed localized recovery page with only a username hint',async()=>{
 const f=await fixture(path,{...hint(reason),data2:{...hint(reason).data2,redirect_url:'https://invalid.example/'}});try{
  await f.page.getByRole('button',{name:'Submit'}).click();await expect(f.page.locator('body[data-page=recover]')).toHaveCount(1);const u=new URL(f.page.url());assert.equal(u.origin,portal);assert.equal(u.hash,'#/recover');assert.deepEqual([...u.searchParams.keys()].sort(),['lang','reason','username']);assert.equal(u.searchParams.get('lang'),'fr');assert.equal(u.searchParams.get('reason'),reason);assert.equal(f.calls(),1);await expect(f.page.locator('input[name=username]')).toHaveValue('fixture');await f.page.locator('input[name=username]').fill('another-user');await expect(f.page.locator('input[name=username]')).toHaveValue('another-user');await expect(f.page.locator('form [role=status]')).toContainText(reason==='expired'?'expiré':'changement');assert.deepEqual(await f.page.locator('input[type=password]').evaluateAll(fields=>fields.map(f=>f.value)),['','','']);
 }finally{await f.context.close();}
});
for(const [name,result,http] of [['wrong password',{status:'error',msg:'password or code is incorrect'},200],['locked',hint('locked'),200],['wrong protocol',{...hint('expired'),data2:{protocol:'other',reason:'expired'}},200],['login success',{...hint('expired'),status:'ok'},200],['unexpected authenticated data',{...hint('expired'),data:'token-like-fixture'},200],['server failure',hint('expired'),503]])test(name+' never triggers password recovery',async()=>{
 const f=await fixture('/login/anas',result,{http});try{await f.page.getByRole('button',{name:'Submit'}).click();await expect.poll(()=>f.page.evaluate(()=>window.lastResult?.status)).toBe(result.status);assert.equal(new URL(f.page.url()).origin,iam);assert.equal(f.calls(),1);}finally{await f.context.close();}
});
test('explicit recovery administrator remains on its native page',async()=>{
 const f=await fixture('/login/built-in',hint('change_required'));try{assert.equal(await f.page.evaluate(()=>window.fetch.anasLdapPassword===true),false);await f.page.getByRole('button',{name:'Submit'}).click();await expect.poll(f.calls).toBe(1);assert.equal(new URL(f.page.url()).origin,iam);}finally{await f.context.close();}
});
test('a late login result cannot redirect a different IAM route',async()=>{
 const f=await fixture('/login/anas',hint('expired'),{delay:true});try{await f.page.getByRole('button',{name:'Submit'}).click();await expect.poll(f.calls).toBe(1);await f.page.evaluate(()=>{history.pushState(null,'','/account');document.querySelector('main').append('route changed');});f.release();await expect.poll(()=>f.page.evaluate(()=>window.lastResult?.status)).toBe('error');assert.equal(new URL(f.page.url()).pathname,'/account');}finally{f.release();await f.context.close();}
});

test('recovery treats the username as editable text and ignores password URL parameters',async()=>{
 const f=await fixture('/login/anas',hint('expired'));
 try{
  for(const username of ['alice+tag@example.test','<img src=x onerror=alert(1)>','a'.repeat(65),'alice\nbob','']){
   const u=new URL(portal+'/');u.hash='/recover';u.searchParams.set('username',username);u.searchParams.set('password','MustNotPrefill');u.searchParams.set('old_password','MustNotPrefill');
   await f.page.goto(u.href);await expect(f.page.locator('body[data-page=recover]')).toHaveCount(1);
   await expect(f.page.locator('input[name=username]')).toHaveValue(username.length<=64&&!/[\u0000-\u001f\u007f]/.test(username)?username:'');
   assert.deepEqual(await f.page.locator('input[type=password]').evaluateAll(fields=>fields.map(f=>f.value)),['','','']);
   assert.equal(await f.page.locator('form img').count(),0);
  }
 }finally{await f.context.close();}
});
test('delayed response uses the submitted username rather than an edited login field',async()=>{
 const f=await fixture('/login/anas',hint('change_required'),{delay:true});
 try{
  await f.page.getByRole('button',{name:'Submit'}).click();await expect.poll(f.calls).toBe(1);
  await f.page.evaluate(()=>{const input=document.createElement('input');input.name='username';input.value='different';document.querySelector('main').append(input);});
  f.release();await expect(f.page.locator('input[name=username]')).toHaveValue('fixture');
  assert.deepEqual(await f.page.locator('input[type=password]').evaluateAll(fields=>fields.map(f=>f.value)),['','','']);
 }finally{f.release();await f.context.close();}
});
