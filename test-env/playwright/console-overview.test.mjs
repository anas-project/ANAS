// CONSOLEUX-R-004,014,017,018,021,023,026 and CONSOLE-R-115,122,131.
// The overview is read-only. Deployment writes are intercepted in the browser.
import { test } from 'node:test';
import { chromium, expect } from '@playwright/test';
import { fileURLToPath } from 'node:url';

const build = new URL('../../internal/webui/dist/', import.meta.url);
const origin = 'https://console.example.test';
const enrollmentOrigin = 'https://anas.home.example.test:18080';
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

async function deploymentPage(t, handle, start = 'deployment') {
  const browser=await chromium.launch({executablePath:process.env.PLAYWRIGHT_CHROMIUM_EXECUTABLE_PATH});
  t.after(()=>browser.close());
  const page=await browser.newPage({locale:'zh-CN',viewport:{width:390,height:844},colorScheme:'dark'});
  page.setDefaultTimeout(5000);
  await page.route('**/*',async route=>{
    const req=route.request(), url=new URL(req.url()), path=url.pathname;
    if(url.origin!==origin && url.href!==enrollmentOrigin+'/api/v1/auth/enrollment/exchange')return route.abort();
    if(path==='/'||path.startsWith('/assets/')){
      return route.fulfill({path:fileURLToPath(new URL('main/'+(path==='/'?'index.html':path.slice(1)),build))});
    }
    if(await handle(route,path,req))return;
    if(req.method()!=='GET')throw new Error('Unexpected write '+path);
    await route.fulfill({json:data[path]??{items:[]}});
  });
  await page.goto(origin+'/#/w/studio/'+start);
  return page;
}

test('jobs distinguish running work from success in both themes',async t=>{
  const jobs=['running','succeeded'].map((status,i)=>({...data['/api/v1/jobs'].items[0],id:'j'+i,status,progress:i?100:28}));
  const page=await deploymentPage(t,async(route,path)=>{
    if(path==='/api/v1/jobs')await route.fulfill({json:{items:jobs}});
    else if(path==='/api/v1/jobs/j0')await route.fulfill({json:{job:jobs[0]}});
    else if(path.endsWith('/events'))await route.abort();
    else return false;
    return true;
  },'jobs');
  for(const colorScheme of ['dark','light']){
    await page.emulateMedia({colorScheme});
    const running=page.locator('[data-job=j0] .job-running').first();
    const succeeded=page.locator('[data-job=j1] .tone-ok').first();
    await expect(running).toContainText('运行中');
    await expect(succeeded).toContainText('成功');
    const colors=await Promise.all([running,succeeded].map(el=>el.evaluate(node=>getComputedStyle(node).color)));
    expect(colors[0]).not.toBe(colors[1]);
    const [red,green,blue]=colors[0].match(/\d+/g).map(Number);
    expect(red>green && green>blue).toBe(true);
  }
});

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

// CONSOLEUX-R-038,040,053,057,066. Never issue a real deployment.
test('bootstrap saves the domain before updating Modules and waits for a successful lock', async t => {
  const validator='cfgv-'+'a'.repeat(64);
  const fields=['base_domain','virtual_domain'].map((parameter,i)=>({
    parameter, path:'global.'+parameter, module:'global', document_path:['global',parameter],
    editable:true, group:'access', type:i?'bool':'string', effect:i?'reconcile':'immutable',
    input_required:!i, allowed_values:[], constraints:{}, default_source:'none',
  }));
  fields[0].constraints={format:'dns_name'};
  fields.push({...fields[0],type:'int',constraints:{minimum:1},module:'demo',path:'demo.limit',parameter:'limit',document_path:['modules','demo','config','limit']});
  fields.push({...fields[0],type:'int',effect:'container_recreate',constraints:{minimum:1},module:'gopeed',path:'gopeed.max_users',parameter:'max_users',document_path:['modules','gopeed','config','max_users']});
  fields.push({...fields[0],path:'global.email',parameter:'email',document_path:['global','email'],constraints:{}});
  for (const parameter of ['runtime_memory_budget_bytes','controller_memory_limit_bytes','min_free_bytes','global_file_serve_bps']) {
    fields.push({...fields[0],module:'gopeed',type:'int',parameter,path:'gopeed.'+parameter,document_path:['modules','gopeed','config',parameter],
      constraints:{minimum:1},effect:'container_recreate',format_hint:'size',units:['M','G']});
  }
  fields.push({...fields[0],module:'gopeed',parameter:'service_api_credentials_dir',path:'gopeed.service_api_credentials_dir',
    document_path:['modules','gopeed','config','service_api_credentials_dir'],effect:'container_recreate',constraints:{},setup_value:'/managed/gopeed'});
  fields.push({...fields[0],module:'samba_dc',path:'samba_dc.domain',parameter:'domain',document_path:['modules','samba_dc','config','domain'],default_source:'inherited',input_required:false});
  fields.push({...fields[0],module:'gopeed',parameter:'file_access_interface',path:'gopeed.file_access_interface',
    document_path:['modules','gopeed','config','file_access_interface'],type:'enum',allowed_values:['local_posix'],
    default:'local_posix',has_default:true,input_required:false,label:'File interface',constraints:{}});
  let config={global:{base_domain:'example.test',email:'admin@example.test'},modules:{samba_dc:{config:{domain:'example.test'}}}};
  const names=['demo','gopeed','samba_dc','llng'];
  const writes=[];
  let updates=0, reconnects=0, applied=false, polls=0;
  const page=await deploymentPage(t,async(route,path,req)=>{
    const reply=json=>route.fulfill({json,headers:{etag:'"'+validator+'"'}});
    if(req.method()!=='GET')writes.push(path.startsWith(root)?path.slice(root.length):path);
    if(path==='/api/v1/system')await reply({...system,console_state:applied && ++polls>1?'enrollment':'bootstrap'});
    else if(path===root+'/actions/apply'){
      const body=req.postDataJSON();
      expect(body.plan_job_id).toBe('plan');
      expect(body.confirmation_token).toBe('test');
      expect(body.allow_risky).toBe(false);
      await reply({job:{id:'initial'}});
    }else if(path==='/api/v1/jobs/initial'){
      applied=true;
      await reply({job:{id:'initial',kind:'deployment.apply',status:'succeeded',progress:100}});
    }else if(path==='/api/v1/auth/enrollment/handoffs'){
      await reply({target_origin:enrollmentOrigin,form_action:enrollmentOrigin+'/api/v1/auth/enrollment/exchange',handoff:'one-time'});
    }else if(path==='/api/v1/auth/enrollment/exchange'){
      expect(req.url()).toBe(enrollmentOrigin+'/api/v1/auth/enrollment/exchange');
      expect(req.method()).toBe('POST');
      expect(req.postData()).toBe('handoff=one-time');
      await route.fulfill({contentType:'text/html',body:'HTTPS registration'});
    }
    else if(path==='/api/v1/auth/session')await reply({...data[path],state:applied?'enrollment':'bootstrap',enrollment_origin:applied?enrollmentOrigin:undefined});
    else if(path===root+'/modules')await reply({capabilities:[],modules:names.map(name=>({
      ...modules[0],name,category:name==='gopeed'?'storage':'app',configuration_state:'available',requires:name==='demo'?['gopeed']:[],
      provides:name==='llng'?['iam']:[],required_capabilities:name==='demo'?['iam']:[],contracts:[],provides_contracts:[],
    }))});
    else if(path===root+'/config/validate'){
      const candidate=req.postDataJSON().config;
      expect(candidate.modules.gopeed.config.service_api_credentials_dir).toBeUndefined();
      candidate.modules.gopeed.config.service_api_credentials_dir='/managed/gopeed';
      await reply({config:candidate,
      base_validator:validator,changes:[{path:'modules.demo',apply:'update-modules-then-apply'}]});
    }else if(path===root+'/config'){
      const saving=req.method()==='PUT';
      if(saving)config=req.postDataJSON().config;
      else if(config.modules.gopeed && ++reconnects===1){await route.abort();return true;}
      await reply({managed:true,config,fields,available_modules:names,
        gopeed_setup:saving?'restarting':config.modules.gopeed?'ready':'available'});
    }else if(path===root+'/actions/update-modules')await reply({job:{id:'update-'+(++updates)}});
    else if(path.startsWith('/api/v1/jobs/update-'))await reply({job:{
      id:path.split('/').pop(),kind:'module.update',status:updates===1?'failed':'succeeded',progress:100,
    }});
    else if(path===root+'/plans')await reply({workspace_id:workspace,job:{id:'plan'},plan:{
      config_validator:validator,digest:'digest',modules:['demo'],iam:{},dynamic_dns:{},dns_credential_compatibility:[],
    },confirmation:{action:'deployment.apply',plan_job_id:'plan',config_validator:validator,plan_digest:'digest',
      token:'test',expires_at:new Date(Date.now()+60000).toISOString()}});
    else return false;
    return true;
  },'modules');
  await page.locator('[data-module-card="demo"]').click();
  const proceed=page.locator('[data-selection-bar] .primary-button');
  await expect(proceed).toBeDisabled();
  await expect(page.locator('[data-missing-capability]')).toBeVisible();
  await page.locator('[data-module-components] summary').click();
  await page.reload();
  await expect(page.locator('[data-module-card="demo"]')).toHaveAttribute('aria-pressed','true');
  await expect(proceed).toBeDisabled();
  await page.locator('[data-module-components] summary').click();
  await page.locator('[data-module-card="llng"]').click();
  await proceed.click();
  await expect(page.locator('[id="setting-global.base_domain"]')).toHaveValue('');
  await page.reload();
  await expect(proceed).toBeEnabled();
  await proceed.click();
  const email=page.locator('[id="setting-global.email"]');
  await expect(email).toHaveValue('');
  await email.fill('owner@home.example.test');
  await page.locator('[id="setting-global.base_domain"]').fill('invalid..name');
  await page.locator('.save-bar .primary-button').click();
  await expect(page.locator('.inline-error')).toBeVisible();
  await page.locator('[id="setting-global.base_domain"]').fill('home.example.test');
  await page.getByRole('radio',{name:/内部域名/}).click();
  await page.locator('.save-bar .primary-button').click();
  await expect(page.locator('[id="setting-demo.limit"]')).toBeVisible();
  await page.locator('.save-bar .primary-button').click();
  const finishTabs=async()=>{
    const users=page.locator('[id="setting-gopeed.max_users"]');
    await expect(page.locator('[data-settings-advanced] summary')).toBeVisible();
    await expect(users).toBeHidden();
    await page.locator('[data-settings-advanced] summary').click();
    await expect(page.getByText('File interface')).toHaveCount(0);
    await expect(page.locator('[id*="gopeed.service_api_"]')).toHaveCount(0);
    await expect(users).toHaveAttribute('placeholder','8');
    await expect(page.locator('.badge-required')).toHaveCount(0);
    for (const [key,n,unit] of [['runtime_memory_budget_bytes','1280','M'],['controller_memory_limit_bytes','256','M'],['min_free_bytes','2','G'],['global_file_serve_bps','8','M']]) {
      const input=page.locator('[id="setting-gopeed.'+key+'"]');
      await expect(input).toHaveValue(n);
      await expect(input.locator('..').locator('select')).toHaveValue(unit);
    }
    await expect(page.locator('.setting-source').filter({hasText:'8 MiB/s'})).toHaveCount(1);
    await page.locator('.save-bar .primary-button').click();
    await expect(page.locator('.setting-source').first()).toContainText('home.example.test');
    await page.locator('.save-bar .primary-button').click();
    await expect(page.locator('[data-bootstrap-review]')).toContainText('home.example.test');
  };
  await finishTabs();
  const confirm=page.getByRole('button',{name:/确认配置并部署/});
  await expect(confirm).toBeDisabled();
  await expect(page.locator('[data-bootstrap-review]')).toContainText('demo.limit');
  await page.locator('[data-bootstrap-review] a').filter({hasText:/^demo$/}).click();
  await page.locator('[id="setting-demo.limit"]').fill('0');
  await page.locator('.save-bar .primary-button').click();
  await expect(page.locator('.inline-error')).toContainText('≥ 1');
  await page.locator('[id="setting-demo.limit"]').fill('5');
  await page.locator('.save-bar .primary-button').click();
  await finishTabs();
  await expect(confirm).toBeEnabled();
  expect(writes).toEqual([]);
  await confirm.click();
  await expect(page.locator('.error-message').first()).toBeVisible();
  expect(reconnects).toBeGreaterThanOrEqual(2);
  expect(config.global.virtual_domain).toBe(true);
  expect(config.modules.demo.config.limit).toBe(5);
  expect(config.modules.samba_dc).toEqual({});
  expect(await page.evaluate(()=>localStorage.getItem('anas.bootstrap.modules.studio'))).toBeNull();
  expect(config.global.email).toBe('owner@home.example.test');
  expect(config.modules.gopeed.config.runtime_memory_budget_bytes).toBe(1342177280);
  expect(config.modules.gopeed.config.service_api_credentials_dir).toBe('/managed/gopeed');
  expect(writes).toEqual(['/config/validate','/config','/actions/update-modules']);
  await confirm.click();
  const dns=page.locator('[data-enrollment-ready-banner]');
  await expect(dns.locator('.dns-target')).toHaveAttribute('href',enrollmentOrigin,{timeout:10000});
  await expect(dns.locator('.dns-records code')).toHaveText(['anas.home.example.test','*.anas.home.example.test']);
  await expect(dns).toContainText('hosts 不支持通配符');
  await expect(dns).toContainText('路由器');
  await expect(dns).toContainText('等待 DNS 缓存失效');
  await expect(page.locator('.notice.success').last()).toHaveText('任务已完成');
  expect(writes.slice(2)).toEqual(['/actions/update-modules','/actions/update-modules','/plans','/actions/apply']);
  await page.reload();
  await expect(dns.locator('[data-confirm-dns]')).toBeEnabled();
  expect(writes.at(-1)).toBe('/actions/apply');
  expect(await page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth)).toBe(true);
  await dns.locator('[data-confirm-dns]').click();
  await expect(page.getByText('HTTPS registration')).toBeVisible({timeout:10000});
  expect(writes.slice(2)).toEqual(['/actions/update-modules','/actions/update-modules','/plans','/actions/apply',
    '/api/v1/auth/enrollment/handoffs','/api/v1/auth/enrollment/exchange']);
});

test('completed jobs replay named activation events after reload', async t => {
  const job = {...data['/api/v1/jobs'].items[0],status:'succeeded',progress:100,kind:'deployment.apply',warnings:[]};
  const event = {api_version:'anas.dev/api/v1',id:1,job_id:job.id,timestamp:job.created_at,kind:'progress',
    data:{phase:'activate-modules',current:1,total:2,item:'gopeed',unit:'modules'}};
  const page=await deploymentPage(t,async(route,path)=>{
    if(path==='/api/v1/jobs')await route.fulfill({json:{items:[job]}});
    else if(path==='/api/v1/jobs/sync')await route.fulfill({json:{job}});
    else if(path==='/api/v1/jobs/sync/events')await route.fulfill({contentType:'text/event-stream',body:'event: job\nid: 1\ndata: '+JSON.stringify(event)+'\n\n'});
    else return false;
    return true;
  },'jobs');
  const expectLog=()=>expect(page.locator('.job-event-text')).toHaveText('启动模块 1/2 · gopeed');
  await expectLog();
  await page.reload();
  await expectLog();
});

test('module list and detail explain abnormal service status', async t => {
  const mail={...modules[0],runtime:'degraded',container_events:[
    {service:'mail_init',state:'completed',exit_code:0},
    {service:'mail_worker',state:'restarting',exit_code:137,oom_killed:true,restarts:3,started_at:'2026-12-18T04:01:00Z'},
  ]};
  const page=await deploymentPage(t,async(route,path)=>{
    if(path==='/api/v1/catalog/modules')await route.fulfill({status:503,json:{code:'unavailable'}});
    else if(path===root+'/status')await route.fulfill({json:{module_runtime:[{module:'mail',...mail}]}});
    else if(path===root+'/modules')await route.fulfill({headers:{ETag:'"modules"'},json:{workspace_id:workspace,modules:[mail]}});
    else return false;
    return true;
  },'modules');
  await expect(page.locator('.container-entry')).toContainText('mail_worker');
  await expect(page.locator('.container-entry')).toContainText('退出码 137');
  await page.locator('a.row-title').first().click();
  await expect(page.getByText('容器运行日志')).toBeVisible();
  await expect(page.locator('.container-entry').last()).toContainText('内存不足');
  await expect(page.locator('.container-entry').first()).toContainText('已完成');
});
