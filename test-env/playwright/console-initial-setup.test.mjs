// SETUP-R-001–006. Use the built Vue app with controlled jobs only.
import {test, before, after} from 'node:test';
import {chromium, expect} from '@playwright/test';

const root = new URL('../../internal/webui/dist/main/', import.meta.url);
const account = {uid:1000, gid:1000, name:'lin', docker_access:true};
let browser;
before(async () => {
  browser = await chromium.launch({executablePath:process.env.PLAYWRIGHT_CHROMIUM_EXECUTABLE_PATH});
});
after(async () => browser?.close());

async function fixture(locale, reason, repairEffective = true, origin = 'https://console.example.test') {
  const page = await browser.newPage({locale,viewport:{width:390,height:844}});
  let installed = false;
  const writes = [], jobs = new Map();
  page.setDefaultTimeout(6000);
  await page.route('**/*', async route => {
    const url = new URL(route.request().url());
    if (url.origin !== origin) return route.abort();
    if (['/','/assets/main.css','/assets/main.js'].includes(url.pathname)) {
      return route.fulfill({path:new URL(url.pathname === '/' ? 'index.html' : url.pathname.slice(1), root).pathname});
    }
    const json = body => route.fulfill({json:body});
    const path = url.pathname.replace('/api/v1/', '');
    if (path === 'system') return json({console_state:'bootstrap',workspace_ids:[],listener:'direct',build:{version:'0.1.0'},capabilities:{}});
    if (path === 'auth/session') return json({state:'bootstrap',csrf_token:'fixture',expires_at:new Date(Date.now()+3600000).toISOString()});
    if (path === 'setup') return json({available:!reason,reason});
    if (path.startsWith('jobs/')) return json({job:jobs.get(path.slice(5))});
    if (path.endsWith('/log')) return json({log:'Completed'});
    if (route.request().method() !== 'POST') return route.abort();
    const body = route.request().postDataJSON();
    writes.push(path);
    const enqueue = result => {
      const id = 'job-'+jobs.size;
      jobs.set(id,{id,status:'succeeded',result});
      return json({job:{id}});
    };
    if (path === 'setup/check') return enqueue({
      accounts:[account], mounts:[{mount:'/',type:'btrfs',free_bytes:1e11,btrfs:true}],
      apt_supported:true, missing:installed ? [] : ['docker'],
      checks:[
        {id:'os',summary:'Debian GNU/Linux 12 · x86_64',level:'ok'},
        installed ? {id:'docker',summary:'Docker Engine',level:'ok'} :
          {id:'docker',summary:'Docker Engine / Compose v2',level:'error',install:'docker'},
        {id:'storage',summary:'/srv/anas · Btrfs',level:'ok'},
      ],
      path:body.path && {path:body.path,exists:false,btrfs:true},
    });
    if (path === 'setup/packages/plan') return enqueue({plan:{
      packages:['docker.io'],files:['/etc/'+ 'a'.repeat(110)],commands:[['apt-get','install','docker.io']],
    }});
    if (path === 'setup/workspace/plan') return enqueue({plan:{...body,owner:account,create_directory:true,extra_write_paths:[],console_config:'/etc/anas/anasd.yml'}});
    if (path.endsWith('/confirm')) return json({token:'test-only'});
    if (path === 'setup/packages/apply') { installed=repairEffective; return enqueue({checks:[]}); }
    if (path === 'setup/workspace/apply') return enqueue({registered:true});
    return route.abort();
  });
  await page.goto(origin);
  return {page,writes};
}

async function fits(page,width) {
  await page.setViewportSize({width,height:width===1440 ? 960 : 844});
  const overflow = await page.evaluate(() => [...document.querySelectorAll('html,.setup-section,.setup-checks li,.setup-command-list,button.el-button')]
    .filter(el=>el.scrollWidth>el.clientWidth+2).map(el=>el.className || el.tagName));
  expect(overflow, 'width '+width).toEqual([]);
}

test('system theme, narrow plans and explicit confirmation through registration',async()=>{
  const {page,writes}=await fixture('zh-CN');
  try {
    const control = key => page.locator('[data-setup-'+key+']');
    await expect(control('plan-fix')).toBeEnabled();
    await expect(control('next')).toBeDisabled();
    const colors=[];
    for (const colorScheme of ['light','dark']) {
      await page.emulateMedia({colorScheme});
      colors.push(await page.locator('body').evaluate(el=>getComputedStyle(el).backgroundColor));
      for (const width of [320,390,767,768,1440]) {
        await fits(page,width);
        if (process.env.G2_PREVIEWS && [320,390,1440].includes(width))
          await page.screenshot({animations:'disabled',path:process.env.G2_PREVIEWS+'/'+width+'-'+colorScheme+'.png',fullPage:true});
      }
    }
    expect(colors[0]).not.toBe(colors[1]);
    await fits(page,390);
    const menu=page.locator('.menu-button');
    await menu.press('Enter');
    await expect(page.locator('.sidebar-close')).toBeFocused();
    await page.keyboard.press('Escape');
    await expect(menu).toBeFocused();
    await page.locator('.topbar-preference').last().click();
    await page.locator('.el-select-dropdown__item:visible').nth(1).click();
    await expect(page.locator('.el-select-dropdown__item:visible')).toHaveCount(0);
    await expect(page.locator('html')).toHaveAttribute('data-theme','light');
    expect(await page.locator('body').evaluate(el=>getComputedStyle(el).backgroundColor)).toBe(colors[0]);
    await control('plan-fix').click();
    await expect(control('fix-plan')).toContainText('apt-get install docker.io');
    await fits(page,320);
    expect(writes).toEqual(['setup/check','setup/check','setup/packages/plan']);
    await control('apply-fix').click();
    await expect(control('fixed')).toBeVisible();
    expect(writes.slice(-3)).toEqual(['setup/packages/confirm','setup/packages/apply','setup/check']);
    await control('next').click();
    await expect(page.locator('#setup-title')).toBeFocused();
    await expect(control('check-hint')).toBeVisible();
    await expect(control('plan-workspace')).toBeDisabled();
    await expect(control('check-path')).toHaveClass(/el-button--primary/);
    await fits(page,320);
    await control('check-path').click();
    await expect(control('check-hint')).toHaveCount(0);
    await expect(control('report')).toBeVisible();
    await fits(page,320);
    await expect(control('plan-workspace')).toBeEnabled();
    await page.locator('input[data-setup-path], [data-setup-path] input').fill('/srv/anas-new');
    await expect(control('check-hint')).toBeVisible();
    await expect(control('plan-workspace')).toBeDisabled();
    await control('check-path').click();
    await expect(control('report')).toContainText('/srv/anas-new');
    await control('plan-workspace').click();
    await expect(control('workspace-plan')).toBeVisible();
    expect(writes.at(-1)).toBe('setup/workspace/plan');
    await control('create').click();
    await expect(control('restart')).toBeVisible();
    expect(writes.slice(-2)).toEqual(['setup/workspace/confirm','setup/workspace/apply']);
    await fits(page,320);
  } finally { await page.close(); }
});

test('translated check results and terminal fallback fit narrow screens',async()=>{
  for(const lang of ['de','en','fr','es','ko','ja','zh-TW']){
    const {page}=await fixture(lang);
    try {
      await expect(page.locator('[data-setup-plan-fix]')).toBeEnabled();
      await fits(page,320);
    } finally { await page.close(); }
  }
  for(const reason of ['setup_disabled','runtime_identity']){
    const {page,writes}=await fixture('en',reason);
    try {
      await expect(page.locator('.workspace-setup')).toBeVisible();
      await fits(page,320);
      expect(writes).toEqual([]);
    } finally { await page.close(); }
  }
});

test('failed installation keeps the job log open and allows a new plan',async()=>{
  const {page,writes}=await fixture('en',undefined,false);
  try {
    await page.locator('[data-setup-plan-fix]').click();
    await expect(page.locator('[data-setup-apply-fix]')).toBeEnabled();
    let polls=0;
    await page.route('**/api/v1/jobs/*',route=>route.fulfill({json:{job:{
      status:++polls===1?'running':'failed',error:{message:'Software installation failed'},
    }}}));
    await page.route('**/api/v1/setup/jobs/*/log',route=>route.fulfill({json:{log:'Package error '+ 'x'.repeat(160)}}));
    await page.locator('[data-setup-apply-fix]').click();
    await expect(page.locator('.setup-running-status')).toBeVisible();
    await expect(page.locator('[data-setup-log]')).toBeVisible();
    await expect(page.locator('[data-setup-plan-fix]')).toBeEnabled();
    await fits(page,320);
    await page.unroute('**/api/v1/jobs/*');
    await page.reload();
    await expect(page.locator('[data-setup-plan-fix]')).toBeEnabled();
    expect(writes.at(-1)).toBe('setup/check');
    await expect(page.locator('[data-setup-next]')).toBeDisabled();
    await page.locator('[data-setup-plan-fix]').click();
    await expect(page.locator('[data-setup-apply-fix]')).toBeEnabled();
    expect(writes.filter(p=>p==='setup/packages/plan')).toHaveLength(2);
    expect(writes.filter(p=>p.endsWith('/apply'))).toHaveLength(1);
  } finally { await page.close(); }
});

test('a successful install job still needs a passing environment check', async()=>{
  const {page,writes}=await fixture('en',undefined,false,'http://console.example.test');
  try {
    const warning = page.locator('[data-lan-risk-banner]');
    for (const colorScheme of ['light','dark']) {
      await page.emulateMedia({colorScheme});
      await expect(warning.locator('.el-alert__description')).toHaveCSS('color',
        await warning.evaluate(el => getComputedStyle(el).color));
    }
    await page.locator('[data-setup-plan-fix]').click();
    await page.locator('[data-setup-apply-fix]').click();
    await expect(page.locator('[data-setup-plan-fix]')).toBeEnabled();
    expect(writes.at(-1)).toBe('setup/check');
    await expect(page.locator('[data-setup-fixed]')).toHaveCount(0);
    await expect(page.locator('[data-setup-next]')).toBeDisabled();
  } finally { await page.close(); }
});
