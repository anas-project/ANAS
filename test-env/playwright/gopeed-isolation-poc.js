// TEST_CASES: GPPOC-T-003, GPPOC-T-004
const {chromium} = require('@playwright/test');
const fs = require('fs');
const crypto = require('crypto');
const root = process.env.GOPEED_POC_EVIDENCE;
if (!root) throw Error('GOPEED_POC_EVIDENCE must point to the private evidence directory');
const basePort = Number(process.env.GOPEED_POC_PORT_BASE || 19481);
(async () => {
  const creds = JSON.parse(fs.readFileSync(root+'/browser-secrets.json'));
  const cert = new crypto.X509Certificate(fs.readFileSync(root+'/fixture-ca.crt'));
  const pin = crypto.createHash('sha256').update(cert.publicKey.export({type:'spki',format:'der'})).digest('base64');
  const browser = await chromium.launch({...(process.env.GOPEED_POC_BROWSER ? {executablePath:process.env.GOPEED_POC_BROWSER} : {channel:'chrome'}),headless:true,args:['--ignore-certificate-errors-spki-list='+pin]});
  const results = {};
  try {
    for (const [who,port] of [['alice',basePort],['bob',basePort+1]]) {
      const origin='https://127.0.0.1:'+port;
      const context=await browser.newContext({httpCredentials:{username:who,password:creds[who].password,origin},viewport:{width:1280,height:900}});
      const page=await context.newPage();
      const response=await page.goto(origin,{waitUntil:'networkidle',timeout:60000});
      if(response.status()!==200)throw Error('UI entry rejected');
      await page.locator('flutter-view, flt-glass-pane').first().waitFor({timeout:45000});
      await page.waitForTimeout(2000);
      const data=await page.evaluate(async()=> (await fetch('/api/v1/tasks')).json());
      if(data.code!==0 || !Array.isArray(data.data))throw Error('UI-context task API failed');
      results[who]={title:await page.title(),taskNames:data.data.map(t=>t.name),taskIds:data.data.map(t=>t.id)};
      // The fixed 1280px fixture's completed tab is the right-hand header tab.
      await page.mouse.click(1000,30);
      await page.waitForTimeout(700);
      await page.screenshot({path:root+'/'+who+'-web.png'});
      await context.close();
    }
    if(results.alice.taskIds.some(id=>results.bob.taskIds.includes(id)))throw Error('task IDs shared');
    for(const [who,port] of [['alice',basePort+1],['bob',basePort]]){
      const origin='https://127.0.0.1:'+port;
      const ctx=await browser.newContext({httpCredentials:{username:who,password:creds[who].password,origin}});
      const r=await ctx.request.get(origin+'/api/v1/tasks',{ignoreHTTPSErrors:true});
      if(r.status()!==401)throw Error('cross-user entry allowed');
      results[who].crossEntryStatus=r.status();
      await ctx.close();
    }
    fs.writeFileSync(root+'/browser-result.json',JSON.stringify(results,null,2),{mode:0o600});
    console.log('PASS real Web rendering, per-context task access and cross-entry 401');
  } finally {await browser.close();}
})().catch(e=>{console.error(e.message.split('\n')[0]);process.exit(1)});
