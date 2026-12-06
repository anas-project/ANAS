// TEST_CASES: AUTHUX-T-004
import {test,before,after} from 'node:test';
import {readFile} from 'node:fs/promises';
import assert from 'node:assert/strict';
import {chromium,expect} from '@playwright/test';
const portal='https://portal.example.test',directory=new URL('../../modules/user_portal/portal/ui/',import.meta.url);
const languages=['zh-CN','zh-TW','en','ja','ko','fr','de','es'];
let browser;before(async()=>{browser=await chromium.launch({headless:true,...(process.env.PLAYWRIGHT_CHROMIUM_EXECUTABLE_PATH?{executablePath:process.env.PLAYWRIGHT_CHROMIUM_EXECUTABLE_PATH}:{})});});after(async()=>{await browser?.close();});
async function fixture(){
 const context=await browser.newContext({locale:'en-US'}),page=await context.newPage();
 await context.route('**/*',async route=>{
  const u=new URL(route.request().url()),json=j=>route.fulfill({contentType:'application/json',body:JSON.stringify(j)});
  if(u.origin!==portal)return route.abort();
  if(u.pathname==='/'||u.pathname==='/signed-out')return route.fulfill({contentType:'text/html; charset=utf-8',body:await readFile(new URL('index.html',directory),'utf8')});
  if(u.pathname.startsWith('/static/'))return route.fulfill({contentType:u.pathname.endsWith('.js')?'text/javascript':u.pathname.endsWith('.svg')?'image/svg+xml':'text/css',body:await readFile(new URL(u.pathname.slice(8),directory),'utf8')});
  if(u.pathname==='/api/bootstrap')return json({authenticated:false,csrf:'fixture',language:u.searchParams.get('lang')||'en'});
  if(u.pathname==='/login')return route.fulfill({contentType:'text/html; charset=utf-8',body:'<h1>Native handoff</h1>'});
  return route.abort();
 });
 return{context,page};
}
for(const code of languages)test(code+': portal sign-in and silent checks carry the selected language',async()=>{
 const f=await fixture();try{
  await f.page.goto(portal+'/?lang='+code);await expect(f.page.locator('html')).toHaveAttribute('lang',code);await expect.poll(()=>f.page.locator('iframe[title="IAM sign-in check"]').getAttribute('src')).toContain('lang='+encodeURIComponent(code));await f.page.locator('a.button[href="/login"]').click();const url=new URL(f.page.url());assert.equal(url.pathname,'/login');assert.equal(url.searchParams.get('lang'),code);
 }finally{await f.context.close();}
});
