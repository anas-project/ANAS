// CONSOLEUX-R-004,014,021. Render the embedded build against a read-only fixture.
import { test } from 'node:test';
import { chromium, expect } from '@playwright/test';
import { fileURLToPath } from 'node:url';

const build = new URL('../../internal/webui/dist/', import.meta.url);
const origin = 'https://console.example.test';
const workspace = 'studio';
const root = '/api/v1/workspaces/' + workspace;
const system = {
  build: {version:'0.1.0'}, capabilities:{}, console_state:'full', listener:'direct',
  workspace_ids:[workspace], direct_recovery_urls:['https://console.example.test:9443'], backup_target_ids:[], certificate_issuer:'temporary',
};
const modules = ['mail','user_portal','gopeed'].map(name => ({
  name, configuration_state:'selected', applications:[], entry_points:[], dependencies:[], containers:1, runtime:'running', health:'healthy',
  deployed_release:'1', installed_release:name === 'mail' ? '2' : '1',
}));
const data = {
  '/api/v1/system':system,
  '/api/v1/auth/session':{state:'full',csrf_token:'fixture',expires_at:new Date(Date.now()+3600000).toISOString()},
  '/api/v1/jobs':{items:[{id:'sync',created_at:'2026-12-18T04:00:00Z',updated_at:'2026-12-18T04:01:00Z',kind:'backup',workspace_id:workspace,status:'failed'}]},
  [root+'/modules']:{workspace_id:workspace,modules},
  [root+'/deployments']:{items:[{id:'deploy-20261218-01',status:'succeeded',created_at:'2026-12-18T04:00:00Z'}]},
  [root+'/snapshots']:{snapshots:[]},
  [root+'/status']:{runtime_status:'running'},
};

test('overview links to real workspace actions and stays usable when a source fails', async () => {
  const browser=await chromium.launch({executablePath:process.env.PLAYWRIGHT_CHROMIUM_EXECUTABLE_PATH});
  try {
    const page=await browser.newPage({locale:'zh-CN'});
    const writes=[],errors=[];
    page.on('pageerror',error=>errors.push(error.message));
    let unavailable=false;
    await page.route('**/*',route=>{
      const req=route.request(), {pathname,origin:host}=new URL(req.url());
      if(host!==origin) return route.abort();
      if(req.method()!=='GET'){writes.push(pathname);return route.abort();}
      if(pathname==='/'||pathname.startsWith('/assets/')){
        const path=pathname==='/' ? 'index.html' : pathname.slice(1);
        return route.fulfill({path:fileURLToPath(new URL('main/'+path,build))});
      }
      if(unavailable && pathname===root+'/modules')return route.fulfill({status:503,json:{code:'unavailable'}});
      return route.fulfill({json:data[pathname]??{items:[]},headers:{ETag:'"test"'}});
    });
    await page.goto(origin);
    await expect(page.locator('.summary-card')).toHaveCount(5);
    await expect(page.locator('.attention-list a')).toHaveCount(3);
    await expect(page.locator('.attention-list a').first()).toHaveAttribute('href',/#\/w\/studio\/deployment/);
    for(const colorScheme of ['light','dark']){
      await page.emulateMedia({colorScheme});
      for(const width of [1440,768,767,390,320]){
        await page.setViewportSize({width,height:width===1440?960:844});
        const overflow = await page.evaluate(()=>[...document.querySelectorAll('html,.summary-card,.attention,.topbar')]
          .filter(el=>el.scrollWidth>el.clientWidth+1).map(el=>el.className||el.tagName));
        expect(overflow, String(width)).toEqual([]);
        if(process.env.ANAS_UI_REPORT && [390,1440].includes(width))
          await page.screenshot({path:process.env.ANAS_UI_REPORT+'/C1-'+width+'-'+colorScheme+'.png',fullPage:true,animations:'disabled'});
      }
    }
    unavailable=true;
    await page.locator('.overview .secondary-button').click();
    await expect(page.locator('.summary-figure').first()).toHaveText('未知');
    await expect(page.locator('.attention-list a')).toHaveCount(2);
    unavailable=false;
    // Force the unavailable path for unmodelled services instead of inventing
    // successful data. Read-only pages must still render without a write.
    await page.route('**/api/v1/**', route=>{
      const path=new URL(route.request().url()).pathname;
      if(path.endsWith('/modules')&&path!==root+'/modules')return route.fulfill({status:503,json:{code:'unavailable'}});
      if(path in data || route.request().method()!=='GET')return route.fallback();
      return route.fulfill({status:503,json:{code:'unavailable'}});
    });
    const pages=['modules','modules/mail','config','deployment','network','backups','host','jobs','audit','access'];
    const issues=[];
    for(const name of pages){
      await page.goto(origin+'/#/w/studio/'+name);
      await expect(page.locator('.console-menu a[aria-current=page]'),name).toHaveAttribute('href',new RegExp('/'+name.split('/')[0]));
      await expect(page.locator('main'),name).not.toBeEmpty();
      expect(errors,name).toEqual([]);
      if(name==='modules')await expect(page.locator('[data-module]')).toHaveCount(3);
      for(const width of [320,390,767,768,1440]){
        await page.setViewportSize({width,height:900});
        await page.emulateMedia({colorScheme:width===390||width===768?'dark':'light'});
        const bad=await page.evaluate(async()=>{
          await new Promise(resolve=>requestAnimationFrame(()=>requestAnimationFrame(resolve)));
          if(document.documentElement.scrollWidth<=innerWidth+1)return [];
          return ['page', ...[...document.querySelectorAll('body *')].filter(el=>el.getBoundingClientRect().right>innerWidth+1)
            .map(el=>el.className||el.tagName).slice(0,4)];
        });
        if(bad.length)issues.push({name,width,bad});
      }
    }
    expect(issues).toEqual([]);
    expect(writes).toEqual([]);
    expect(errors).toEqual([]);
  }finally{await browser.close();}
});
