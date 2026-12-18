// CONSOLEUX-R-004,014,017,018,021,023,026 and CONSOLE-R-115,122,131.
// The overview is read-only. Deployment writes are intercepted in the browser.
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
    await page.setViewportSize({width:390,height:844});
    await expect(page.locator('.sidebar')).toBeHidden();
    const menu=page.locator('.menu-button');
    await menu.press('Enter');
    await expect(page.locator('.sidebar-close')).toBeFocused();
    await page.keyboard.press('Tab');
    await expect(page.locator('.sidebar :focus')).toHaveCount(1);
    await page.keyboard.press('Escape');
    await expect(menu).toBeFocused();
    await menu.press('Enter');
    await page.setViewportSize({width:768,height:900});
    await expect(page.locator('.sidebar-scrim')).toHaveCount(0);
    await expect(page.locator('.workspace-area')).not.toHaveAttribute('inert');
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

async function deploymentPage(t, handle) {
  const browser=await chromium.launch({executablePath:process.env.PLAYWRIGHT_CHROMIUM_EXECUTABLE_PATH});
  t.after(()=>browser.close());
  const page=await browser.newPage({locale:'zh-CN',viewport:{width:390,height:844},colorScheme:'dark'});
  page.setDefaultTimeout(5000);
  await page.route('**/*',async route=>{
    const req=route.request(), url=new URL(req.url()), path=url.pathname;
    if(url.origin!==origin)return route.abort();
    if(path==='/'||path.startsWith('/assets/')){
      return route.fulfill({path:fileURLToPath(new URL('main/'+(path==='/'?'index.html':path.slice(1)),build))});
    }
    if(await handle(route,path,req))return;
    if(req.method()!=='GET')throw new Error('Unexpected write '+path);
    await route.fulfill({json:data[path]??{items:[]}});
  });
  await page.goto(origin+'/#/w/studio/deployment');
  return page;
}

test('rollback preview follows the latest target even if the previous response is slow',async t=>{
  const requests=[];
  let release;
  const held=new Promise(resolve=>{release=resolve;});
  const page=await deploymentPage(t,async(route,path,req)=>{
    if(path===root+'/deployments'){
      await route.fulfill({json:{items:['first','second'].map(id=>({...data[path].items[0],id}))}});
    }else if(path===root+'/actions/rollback'){
      const body=req.postDataJSON();
      requests.push(body);
      if(body.deployment_id==='first')await held;
      await route.fulfill({json:{workspace_id:workspace,preview:{
        active_deployment:'active',target_deployment:body.deployment_id,guarded_changes:['check-'+body.deployment_id],
      }}});
    }else return false;
    return true;
  });
  const buttons=page.locator('.history button');
  await buttons.first().click();
  await expect.poll(()=>requests.length).toBe(1);
  await buttons.last().click();
  release();
  await expect(page.locator('[data-rollback-preview]')).toContainText('check-second');
  expect(requests).toEqual([{deployment_id:'first'},{deployment_id:'second'}]);
});

test('expired plan, guarded replan and stream disconnect never replay an apply',async t=>{
  let plans=0, disconnected=false;
  const writes=[];
  const page=await deploymentPage(t,async(route,path,req)=>{
    const reply=json=>route.fulfill({json});
    if(path==='/api/v1/auth/step-up')await reply({proof:'test-proof'});
    else if(path===root+'/plans'){
      const id='plan-'+(++plans);
      await reply({workspace_id:workspace,job:{id},plan:{
        config_validator:'cfg',digest:id,modules:['mail'],iam:{},dynamic_dns:{},dns_credential_compatibility:[],
      },confirmation:{action:'deployment.apply',plan_job_id:id,config_validator:'cfg',plan_digest:id,
        token:'token-'+id,expires_at:new Date(Date.now()+60000).toISOString()}});
    }else if(path===root+'/actions/apply'){
      writes.push(req.postDataJSON());
      if(writes.length===1)await route.fulfill({status:409,json:{code:'confirmation_invalid'}});
      else await reply({job:{id:'apply-'+plans}});
    }else if(path==='/api/v1/jobs/apply-2'){
      await reply({job:{id:'apply-2',status:'failed',progress:100,error:{
        code:'guarded_changes',detail:{blocked:['global.base_domain']},
      }}});
    }else if(path==='/api/v1/jobs/apply-3/events'){
      disconnected=true;
      await route.abort();
    }else if(path==='/api/v1/jobs/apply-3'){
      await reply({job:{id:'apply-3',status:disconnected?'succeeded':'running',progress:disconnected?100:42}});
    }else return false;
    return true;
  });
  const panel=page.locator('[aria-labelledby=deployment-title]');
  const apply=panel.locator('[aria-labelledby=plan-diff-title] button.primary-button');
  async function plan(){
    await panel.locator('.page-actions button').click();
    await page.locator('input[type=password]:visible').fill('test-only');
    await page.locator('.auth-form button[type=submit]:visible').click();
    await expect(apply).toBeVisible();
  }
  async function confirm(){
    await apply.click();
    await expect(page.locator('[role=dialog]:visible .compact-list')).toContainText('mail');
    await page.locator('.modal-actions:visible button').last().click();
  }
  await plan();
  await confirm();
  await expect(panel.locator('.error-message')).toContainText('过期');
  await expect(apply).toHaveCount(0);
  await plan();
  await confirm();
  await expect(panel.locator('.risk-confirmation')).toContainText('global.base_domain');
  await expect(page.locator('.job-drawer')).toBeVisible();
  await page.keyboard.press('Escape');
  await expect(page.locator('.job-drawer')).toBeHidden();
  await plan();
  const word=page.locator('#risky-confirmation-word');
  await word.fill('Studio');
  await expect(apply).toBeDisabled();
  await word.fill(workspace);
  await apply.click();
  await page.keyboard.press('Escape');
  await expect(page.locator('.modal-actions:visible')).toHaveCount(0);
  expect(writes).toHaveLength(2);
  await confirm();
  await expect(panel.locator('.job-status')).toContainText('100%');
  expect(disconnected).toBe(true);
  expect(writes.map(w=>[w.plan_job_id,w.allow_risky])).toEqual([['plan-1',false],['plan-2',false],['plan-3',true]]);
  expect(writes.every(w=>w.confirmation_token==='token-'+w.plan_job_id && w.step_up_proof==='test-proof')).toBe(true);
});

// CONSOLE-R-113, CONSOLEUX-R-001,042. Keep the main script unavailable throughout.
test('emergency UI checks health independently when the main script returns 503', async t => {
  const browser = await chromium.launch({executablePath:process.env.PLAYWRIGHT_CHROMIUM_EXECUTABLE_PATH});
  t.after(() => browser.close());
  const page = await browser.newPage({locale:'zh-TW', viewport:{width:390,height:844}});
  const unexpected = [];
  let mainRequests = 0, healthRequests = 0;
  await page.route('**/*', route => {
    const request = route.request();
    const {origin:host,pathname} = new URL(request.url());
    if (host === origin && request.method() === 'GET') {
      if (pathname === '/assets/main.js') {
        mainRequests++;
        return route.fulfill({status:503,contentType:'text/javascript',body:''});
      }
      if (pathname === '/healthz') {
        healthRequests++;
        return healthRequests === 1
          ? route.fulfill({status:503,json:{status:'unavailable'}})
          : route.fulfill({json:{status:'ok'}});
      }
      const assets = {
        '/':'main/index.html', '/assets/main.css':'main/assets/main.css',
        '/emergency':'emergency/index.html', '/assets/emergency.js':'emergency/assets/emergency.js',
        '/assets/emergency.css':'emergency/assets/emergency.css',
      };
      if (Object.hasOwn(assets, pathname))
        return route.fulfill({path:fileURLToPath(new URL(assets[pathname],build))});
    }
    unexpected.push(request.method()+' '+request.url());
    return route.abort();
  });
  await page.goto(origin);
  expect(mainRequests).toBe(1);
  await page.goto(origin+'/emergency');
  await expect(page.locator('[data-emergency-ui]')).toBeVisible();
  await expect(page.locator('#language-select')).toHaveValue('zh-TW');
  for (const locale of ['zh-CN','zh-TW','en','ja','ko','fr','de','es']) {
    await page.selectOption('#language-select',locale);
    await expect(page.locator('html')).toHaveAttribute('lang',locale);
    for (const width of [320,390,767,768,1440]) {
      await page.setViewportSize({width,height:844});
      expect(await page.evaluate(() => document.documentElement.scrollWidth),locale+' '+width).toBeLessThanOrEqual(width);
    }
  }
  await page.selectOption('#theme-select','dark');
  await expect(page.locator('html')).toHaveAttribute('data-theme','dark');
  await page.locator('#health-check').click();
  await expect(page.locator('#health-result')).toContainText('503');
  await page.locator('#health-check').click();
  await expect(page.locator('#health-result')).toHaveAttribute('data-state','ok');
  expect(healthRequests).toBe(2);
  expect(mainRequests).toBe(1);
  expect(unexpected).toEqual([]);
});
