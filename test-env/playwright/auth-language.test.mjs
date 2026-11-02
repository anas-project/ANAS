// TEST_CASES: AUTHUX-T-004
import {test,before,after} from 'node:test';
import {readFile} from 'node:fs/promises';
import assert from 'node:assert/strict';
import {chromium,expect} from '@playwright/test';
const iam='https://auth.example.test',portal='https://portal.example.test',directory=new URL('../../modules/user_portal/portal/ui/',import.meta.url);
const source=await readFile(new URL('../../modules/casdoor/hook/portal-entry.js',import.meta.url),'utf8');
const labels={'zh-CN':'首次／到期改密','zh-TW':'首次／到期變更密碼',en:'Set a first or expired password',ja:'初回・期限切れのパスワードを変更',ko:'최초 또는 만료된 비밀번호 변경',fr:'Définir un premier mot de passe ou le renouveler',de:'Erstes oder abgelaufenes Passwort ändern',es:'Establecer una contraseña inicial o renovar una caducada'};
const native=code=>code.startsWith('zh-')?'zh':code==='ko'?'en':code;
let browser;before(async()=>{browser=await chromium.launch({headless:true,...(process.env.PLAYWRIGHT_CHROMIUM_EXECUTABLE_PATH?{executablePath:process.env.PLAYWRIGHT_CHROMIUM_EXECUTABLE_PATH}:{})});});after(async()=>{await browser?.close();});
async function fixture(code,redirect=false,options={}){
 const context=await browser.newContext({locale:options.locale||'en-US'}),page=await context.newPage();let account=false;
 if(options.saved!==false)await context.addInitScript(value=>localStorage.setItem('language',value),native(code));
 if(options.config)await context.addCookies([{name:'jsonWebConfig',value:JSON.stringify(options.config),url:iam}]);
 await context.route('**/*',async route=>{
  const u=new URL(route.request().url()),json=j=>route.fulfill({contentType:'application/json',body:JSON.stringify(j)});
  if(u.origin===iam){
   if(u.pathname==='/api/get-account')return json(account?{status:'ok',data:{owner:'anas'}}:{status:'error'});
   const script=source.replace('__ANAS_PORTAL_URL__',JSON.stringify(portal+'/')).replace('__ANAS_PORTAL_REDIRECT__',String(redirect));
   return route.fulfill({contentType:'text/html; charset=utf-8',body:'<main><a id=recovery class=login-link href="'+(options.nativeForget?iam+'/forget':portal+'/#/recover')+'">Set new password</a><a id=external href="https://unrelated.example/#/recover">Other</a></main><script>window.initialRecoveryText=document.querySelector("#recovery").firstChild;document.querySelector("#recovery").addEventListener("click",e=>{if(document.querySelector("#recovery").dataset.anasNativeRecovery){e.preventDefault();history.pushState(null,"","/forget");}});</script><script>'+script+'</script>'});
  }
  if(u.pathname==='/'||u.pathname==='/signed-out')return route.fulfill({contentType:'text/html; charset=utf-8',body:await readFile(new URL('index.html',directory),'utf8')});
  if(u.pathname.startsWith('/static/'))return route.fulfill({contentType:u.pathname.endsWith('.js')?'text/javascript':u.pathname.endsWith('.svg')?'image/svg+xml':'text/css',body:await readFile(new URL(u.pathname.slice(8),directory),'utf8')});
  if(u.pathname==='/api/bootstrap')return json({authenticated:false,csrf:'fixture',language:u.searchParams.get('lang')||'en'});
  if(u.pathname==='/login')return route.fulfill({contentType:'text/html; charset=utf-8',body:'<h1>Native handoff</h1>'});
  return route.abort();
 });
 return{context,page,account:()=>{account=true;}};
}
for(const code of Object.keys(labels))test(code+': localized recovery label carries the portal language without redirecting an OAuth page',async()=>{
 const f=await fixture(code);try{
  await f.page.goto(iam+'/login/oauth/authorize?ui_locales='+code);await expect(f.page.locator('#recovery')).toHaveText(labels[code]);assert.equal(await f.page.evaluate(()=>window.initialRecoveryText===document.querySelector('#recovery').firstChild),true);const u=new URL(await f.page.locator('#recovery').getAttribute('href'));assert.equal(u.origin,portal);assert.equal(u.searchParams.get('lang'),code);assert.equal(u.hash,'#/recover');assert.equal(await f.page.locator('#external').textContent(),'Other');
  await f.page.locator('#recovery').click();await expect(f.page.locator('body[data-page=recover]')).toHaveCount(1);await expect(f.page.locator('html')).toHaveAttribute('lang',code);
 }finally{await f.context.close();}
});
for(const code of Object.keys(labels))test(code+': portal sign-in and silent checks carry the selected language',async()=>{
 const f=await fixture(code);try{
  await f.page.goto(portal+'/?lang='+code);await expect(f.page.locator('html')).toHaveAttribute('lang',code);await expect.poll(()=>f.page.locator('iframe[title="IAM sign-in check"]').getAttribute('src')).toContain('lang='+encodeURIComponent(code));await f.page.locator('a.button[href="/login"]').click();const url=new URL(f.page.url());assert.equal(url.pathname,'/login');assert.equal(url.searchParams.get('lang'),code);
 }finally{await f.context.close();}
});
test('changing the native language updates the label and recovery link after the original portal hint',async()=>{
 const f=await fixture('zh-TW');try{await f.page.goto(iam+'/login/anas?ui_locales=zh-TW');await expect(f.page.locator('#recovery')).toHaveText(labels['zh-TW']);await f.page.evaluate(()=>{localStorage.setItem('language','fr');document.querySelector('#external').firstChild.data='Autre';});await expect(f.page.locator('#recovery')).toHaveText(labels.fr);assert.equal(new URL(await f.page.locator('#recovery').getAttribute('href')).searchParams.get('lang'),'fr');}finally{await f.context.close();}
});

for(const [locale,config,want] of [['zh-CN',{},'zh-CN'],['en-US',{forceLanguage:'de'},'de'],['eo',{defaultLanguage:'fr'},'fr']])test('unsaved native language follows browser and public native configuration: '+locale,async()=>{
 const f=await fixture(want,false,{saved:false,locale,config});try{await f.page.goto(iam+'/login/anas');await expect(f.page.locator('#recovery')).toHaveText(labels[want]);}finally{await f.context.close();}
});

test('the default directory application routes its native /forget link to the fixed localized portal despite React Router',async()=>{
 const f=await fixture('fr',true,{nativeForget:true});try{await f.page.goto(iam+'/login/anas?ui_locales=fr');await expect(f.page.locator('#recovery')).toHaveText(labels.fr);await f.page.locator('#recovery').click();await expect(f.page.locator('body[data-page=recover]')).toHaveCount(1);assert.equal(f.page.url(),portal+'/?lang=fr#/recover');}finally{await f.context.close();}
});
test('a native recovery-administrator /forget link stays unchanged',async()=>{
 const f=await fixture('fr',true,{nativeForget:true});try{await f.page.goto(iam+'/login/built-in');await expect(f.page.locator('#recovery')).toHaveAttribute('href',iam+'/forget');assert.equal(await f.page.locator('#recovery').textContent(),'Set new password');}finally{await f.context.close();}
});
