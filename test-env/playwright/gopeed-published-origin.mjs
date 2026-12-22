// TEST_CASES: GPD-T-029, GPD-T-032, GPD-T-036, GPD-T-037, GPD-T-039
import {chromium, expect} from '@playwright/test';
import {createHash} from 'node:crypto';
import {existsSync, readFileSync, writeFileSync} from 'node:fs';
import {resolve} from 'node:path';
import {fileURLToPath} from 'node:url';
const SHELL_TAG='<script src="/_anas/shell.js" data-anas-watch defer></script>';

// The SOCKS transport is the owner-held SSH tunnel into this new guest. It
// preserves URLs, Host, certificate identity and redirects; no OIDC responses
// or application content are rewritten by the browser fixture.
const root = process.env.ANAS_ORIGIN_UI_EVIDENCE;
if (!root || !['anas-gopeed-bandwidth-origin-','anas-gopeed-bandwidth-core-release-'].some(v=>resolve(root).includes(v))) throw Error('new origin evidence required');
const ready = JSON.parse(readFileSync(root+'/ready.json', 'utf8'));
const origin = 'https://gopeed.fixture.test:18447';
const issuer = ready.release_stack === true ? 'https://auth.fixture.test:18447/' : 'https://172.30.250.1:18446/';
if (ready.schema !== 'anas-gopeed-published-origin/v1' || ready.origin !== origin || ready.issuer !== issuer || !/^[A-Za-z0-9+/]{43}=$/.test(ready.spki) || ready.proxy !== 'socks5://127.0.0.1:18449') throw Error('unexpected published authority');
// Separate follow-up run after both ordinary logout checks. Credentials
// stay in the browser. Only readiness and denial markers cross the tunnel.
async function openSessionProbes() {
  const probes = [];
  for(const name of ['alice','bob']) {
    stage='directory-login-'+name;
    const context=await browser.newContext();contexts.push(context);
    const page=await context.newPage();current=page;
    await page.goto(origin+'/');
    await expect(page.locator('input[name="user"]')).toBeVisible();
    if(!page.url().startsWith(issuer))throw Error('not native published IAM');
    await page.locator('input[name="user"]').fill(name);
    await page.locator('input[name="password"]').fill('Only-Disposable-Fixture-2026!');
    await page.locator('form').filter({has:page.locator('input[name="user"]')}).locator('[type="submit"]').first().click();
    stage='native-callback-'+name;
    await page.waitForURL(u=>u.origin===origin&&!u.pathname.startsWith('/oidc/'));
    await page.goto(origin+'/_anas/health');
    const statuses=()=>page.evaluate(()=>Promise.all(['/_anas/session','/api/v1/tasks'].map(async p=>(await fetch(p)).status)));
    await expect.poll(statuses,{timeout:30000}).toEqual([200,200]);
    statuses.page=page;
    probes.push(statuses);
  }
  return probes;
}

async function verifyRevocation() {
  const probes=await openSessionProbes();
  for (const [i, person] of ['alice','bob'].entries()) {
    stage='directory-stop-'+person;
    writeFileSync(root+'/ready-'+person, 'ready',{flag:'wx',mode:0o600});
    await expect.poll(probes[i],{timeout:300000,intervals:[500,1000]}).toEqual([401,401]);
    if(i===0)expect(await probes[1]()).toEqual([200,200]);
    expect(await probes[0]()).toEqual([401,401]);
    result.checks[person+'_revoked']=true;
  }
}

const result = {schema:ready.schema, passed:false, checks:{}, tasks:[], script_sha256:createHash('sha256').update(readFileSync(fileURLToPath(import.meta.url))).digest('hex')};
// Match the randomly provisioned credentials inside the guest. No token
// or response body leaves the browser in the evidence file.
const credentialDigests = new Set();
function observeCredentials(text) {
  for (const [candidate] of text.matchAll(/[0-9a-f]{64}/g)) {
    credentialDigests.add(createHash('sha256').update(candidate).digest('hex'));
  }
}
// Flutter may replace its editing node while opening the dialog. Retry
// only editing, before submitting anything, and require the complete URL.
async function enterDownloadLink(page, url) {
  const link = page.locator('textarea');
  await expect(async () => {
    await link.click({timeout: 3000});
    await expect(link).toBeFocused({timeout: 1500});
    await link.selectText();
    await link.pressSequentially(url, {delay: 25});
    await expect(link).toHaveValue(url, {timeout: 1000});
  }).toPass({timeout: 18000, intervals: [300, 600]});
}
const browser = await chromium.launch({channel:'chrome', headless:true, proxy:{server:ready.proxy}, args:['--ignore-certificate-errors-spki-list='+ready.spki]});
const contexts=[], assets=new Set(), leaks=[];
const expected=Buffer.from('Gopeed real Core job hostd admission\n'.repeat(4096));
let current, stage='anonymous-boundaries';
try {
  const anonymous=await browser.newContext();contexts.push(anonymous);
  const anon=await anonymous.newPage();current=anon;
  // Top-level protected navigations redirect to IAM. Fetch subresources
  // from a public document on the application origin, using the pinned TLS.
  const health=await anon.goto(origin+'/_anas/health');
  if(health?.status()!==200 || new URL(anon.url()).origin!==origin)throw Error('application origin unavailable');
  const statuses=await anon.evaluate(async()=>Promise.all(
    ['/api/v1/tasks','/fs/tasks/absent/file.bin','/main.dart.js'].map(p=>fetch(p).then(r=>r.status))));
  result.anonymous_statuses=statuses;
  if(statuses.some(status=>status!==401))throw Error('anonymous protected resource admitted');
  await anon.goto(origin+'/main.dart.js');
  if(!anon.url().startsWith(issuer))throw Error('protected navigation did not reach IAM');
  result.checks.unauthenticated_denied=true;
  const users=[];
  for(const name of ['alice','bob']) {
    stage='native-login-'+name;
    const context=await browser.newContext({locale:'en-US',viewport:{width:1280,height:900}});contexts.push(context);
    await context.route('**/*',route=> {
      const u=new URL(route.request().url());
      return [origin,issuer.slice(0,-1)].includes(u.origin)?route.continue():route.abort();
    });
    const page=await context.newPage();current=page;page.setDefaultTimeout(35000);page.setDefaultNavigationTimeout(70000);
    context.on('request',r=> {
      const u=new URL(r.url());if(u.origin!==origin)return;
      observeCredentials(r.url() + ' ' + JSON.stringify(r.headers()) + ' ' + (r.postData() ?? ''));
      if([JSON.stringify(r.headers()),r.postData()??''].some(s=>s.includes('a'.repeat(64))||s.includes('b'.repeat(64))))leaks.push('backend credential');
    });
    context.on('response',async r=> {
      try {
        const u=new URL(r.url());if(u.origin!==origin||r.status()!==200)return;
        const name=u.pathname==='/'?'index.html':decodeURIComponent(u.pathname.slice(1));
        if(name in ready.ui) {
          let body=await r.body();
          if(name==='index.html'){const t=body.toString('utf8');if(t.split(SHELL_TAG).length!==2)leaks.push('index without exactly one ANAS shell tag');body=Buffer.from(t.replace(SHELL_TAG,''),'utf8');}
          if(createHash('sha256').update(body).digest('hex')!==ready.ui[name])leaks.push('modified official asset');else assets.add(name);
        }
        if(u.pathname.startsWith('/api/')) {const s=await r.text();observeCredentials(s);if(s.includes('a'.repeat(64))||s.includes('b'.repeat(64)))leaks.push('backend credential');}
      } catch { /* Owned operations separately check canceled responses. */ }
    });
    await page.goto(origin+'/');
    stage='native-form-'+name;
    await expect(page.locator('input[name="user"]')).toBeVisible();
    if(!page.url().startsWith(issuer))throw Error('not native published IAM');
    await page.locator('input[name="user"]').fill(name);
    await page.locator('input[name="password"]').fill('Only-Disposable-Fixture-2026!');
    await page.locator('form').filter({has:page.locator('input[name="user"]')}).locator('[type="submit"]').first().click();
    stage='native-callback-'+name;
    await page.waitForURL(u=>u.origin===origin&&!u.pathname.startsWith('/oidc/'));
    stage='published-ui-title-'+name;
    await expect(page).toHaveTitle('Gopeed',{timeout:90000});
    stage='published-flutter-'+name;
    await page.locator('flutter-view, flt-glass-pane').first().waitFor({timeout:70000});
    stage='published-engine-ready-'+name;
    await page.waitForFunction(async()=>{try{return(await(await fetch('/api/v1/info')).json()).code===0;}catch{return false;}},null,{timeout:70000});
    stage='published-session-'+name;
    const session=(await context.cookies(origin)).find(c=>c.name==='__Host-gopeed-session');
    if(!session?.httpOnly||!session.secure)throw Error('invalid application session');
    stage='official-ui-download-'+name;
    await page.goto(origin+'/#/create');
    const placeholder=page.locator('flt-semantics-placeholder');if(await placeholder.count())await placeholder.evaluate(e=>e.click());
    const filename='origin-'+name+'.bin';
    await enterDownloadLink(page, 'http://11.254.92.2:18080/'+filename);
    await page.getByRole('button',{name:'Confirm',exact:true}).click();
    await page.getByRole('button',{name:'Create',exact:true}).click();
    let task;
    await expect.poll(async()=> {
      const all=await page.evaluate(async()=> (await(await fetch('/api/v1/tasks')).json()).data);
      task=all?.find(t=>t.status==='done'&&(t.name===filename||t.meta?.opts?.name===filename));return Boolean(task?.id);
    },{timeout:70000,intervals:[300,700]}).toBe(true);
    const received=await page.evaluate(async({id,name})=> {
      const r=await fetch('/fs/tasks/'+encodeURIComponent(id)+'/'+encodeURIComponent(name));
      const b=new Uint8Array(await r.arrayBuffer());return {status:r.status,bytes:Array.from(b)};
    },{id:task.id,name:filename});
    if(received.status!==200||!Buffer.from(received.bytes).equals(expected))throw Error('file-response content mismatch');
    users.push({page,context,task:task.id,name:filename});result.tasks.push({person:name,id:task.id,name:filename});
    await page.screenshot({path:root+'/'+name+'-published.png'});
  }
  result.checks.real_oidc_login=true;result.checks.two_users=true;result.checks.verified_file_response=true;
  if(ready.https_source===true){
    stage='trusted-https-create';
    const page=users[0].page;
    const id=await page.evaluate(async()=>{
      const r=await fetch('/api/v1/tasks',{method:'POST',headers:{'Content-Type':'application/json'},
        body:JSON.stringify({req:{url:'https://raw.githubusercontent.com:19443/golang/go/go1.22.0/LICENSE'},opts:{name:'trusted-license.txt'}})});
      const v=await r.json();
      return r.status===200&&v.code===0?v.data:null;
    });
    expect(typeof id).toBe('string');
    stage='trusted-https-completion';
    await expect.poll(async()=>{
      result.https_status=await page.evaluate(async id=>(await(await fetch('/api/v1/tasks/'+encodeURIComponent(id))).json()).data?.status,id);
      return result.https_status;
    },{timeout:60000,intervals:[500,1500]}).toBe('done');
    stage='trusted-https-file';
    const data=await page.evaluate(async id=>{
      const r=await fetch('/fs/tasks/'+encodeURIComponent(id)+'/trusted-license.txt');
      return r.status===200?Array.from(new Uint8Array(await r.arrayBuffer())):[];
    },id);
    expect(data.length).toBe(1479);
    result.https_sha256=createHash('sha256').update(Buffer.from(data)).digest('hex');
    expect(result.https_sha256).toBe('2d36597f7117c38b006835ae7f537487207d8ec407aa9d9980794b2030cbc067');
    result.checks.trusted_https_download=true;
  }
  stage='cross-user-boundaries';
  for(let i=0;i<2;i++) {
    const v=await users[i].page.evaluate(async other=> {
      const task=await(await fetch('/api/v1/tasks/'+other.task)).json();
      const file=await fetch('/fs/tasks/'+other.task+'/'+other.name);
      const denied=await fetch('/api/v1/config',{method:'PUT',body:'{}'});
      return {task:task.code,file:file.status,config:denied.status,state:denied.headers.get("X-ANAS-Download-State")};
    },{task:users[1-i].task,name:users[1-i].name});
    if(v.task===0||v.file===200||v.config!==403||v.state!=='managed_setting')throw Error('published isolation failed');
  }
  result.checks.private_tasks=true;result.checks.managed_setting=true;
  const [alice,bob]=users;
  if(ready.public_targets===true) {
    stage='public-target-authorization';current=alice.page;
    for(const [user,access] of [[alice,'read_write'],[bob,'read_only']]) {
      const observed=await user.page.evaluate(async()=> {
        const t=await fetch('/_anas/targets');
        const c=await(await fetch('/api/v1/config')).json();
        const edit=await fetch('/_anas/targets',{method:'PUT',headers:{'Content-Type':'application/json'},body:JSON.stringify({shared_downloads:'read_write'})});
        return {status:t.status,targets:(await t.json()).targets,defaultPath:c.data?.downloadDir,edit:edit.status};
      });
      if(observed.status!==200||observed.edit!==403||observed.defaultPath!=='/downloads'||observed.targets?.length!==2||
         !observed.targets.some(t=>t.scope==='personal'&&t.path==='/downloads'&&t.access==='read_write')||
         !observed.targets.some(t=>t.scope==='shared'&&t.path==='/shared-downloads'&&t.access===access))throw Error('public target authorization mismatch');
    }
    result.checks.public_target_listing=true;
    stage='readonly-public-create';current=bob.page;
    const denied=await bob.page.evaluate(async()=> {
      const before=(await(await fetch('/api/v1/tasks')).json()).data.map(t=>t.id).sort();
      const payload={req:{url:'http://11.254.92.2:18080/forbidden-public.bin'},opts:{path:'/shared-downloads',name:'forbidden-public.bin'}};
      const statuses=[];
      for(const endpoint of ['/api/v1/resolve','/api/v1/tasks']) {
        const r=await fetch(endpoint,{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify(payload)});statuses.push(r.status);
      }
      const after=(await(await fetch('/api/v1/tasks')).json()).data.map(t=>t.id).sort();
      return {statuses,same:JSON.stringify(before)===JSON.stringify(after)};
    });
    if(!denied.same||denied.statuses.some(s=>s!==403))throw Error('read-only public write was admitted');
    result.checks.readonly_public_create_denied=true;
    stage='official-public-target-download';current=alice.page;
    await alice.page.goto(origin+'/#/create');
    const placeholder=alice.page.locator('flt-semantics-placeholder');if(await placeholder.count())await placeholder.evaluate(e=>e.click());
    const filename='browser-public-alice.bin';
    await enterDownloadLink(alice.page, 'http://11.254.92.2:18080/'+filename);
    // This Flutter build creates the native text field on focus. Click in
    // the Directory row of the fixed 1280x900 English dialog, then check
    // the actual focused value before making any edit.
    stage='official-public-directory';
    const directory=alice.page.locator('input:focus,textarea:focus');
    await alice.page.mouse.click(510,463);
    await expect(directory).toHaveValue('/downloads');
    stage='official-public-directory-edit';
    await alice.page.keyboard.press('ControlOrMeta+a');
    await alice.page.keyboard.type('/shared-downloads',{delay:25});
    await expect(directory).toHaveValue('/shared-downloads');
    stage='official-public-target-download';
    await alice.page.getByRole('button',{name:'Confirm',exact:true}).click();
    await alice.page.getByRole('button',{name:'Create',exact:true}).click();
    let task;
    await expect.poll(async()=> {
      const all=await alice.page.evaluate(async()=> (await(await fetch('/api/v1/tasks')).json()).data);
      task=all?.find(t=>t.status==='done'&&(t.name===filename||t.meta?.opts?.name===filename));return Boolean(task?.id);
    },{timeout:70000,intervals:[300,700]}).toBe(true);
    if(task.meta?.opts?.path!=='/shared-downloads')throw Error('official UI did not select public root');
    const received=await alice.page.evaluate(async({id,name})=> {
      const r=await fetch('/fs/tasks/'+encodeURIComponent(id)+'/'+encodeURIComponent(name));return {status:r.status,bytes:Array.from(new Uint8Array(await r.arrayBuffer()))};
    },{id:task.id,name:filename});
    if(received.status!==200||!Buffer.from(received.bytes).equals(expected))throw Error('public authenticated file body differs');
    result.public_task={person:'alice',id:task.id,name:filename,target:'/shared-downloads'};
    result.checks.official_public_target_download=true;
    const foreign=await bob.page.evaluate(async({id,name})=> {
      const task=await(await fetch('/api/v1/tasks/'+id)).json();const file=await fetch('/fs/tasks/'+id+'/'+name);return {task:task.code,file:file.status};
    },{id:task.id,name:filename});
    if(foreign.task===0||foreign.file===200)throw Error('public files exposed another user task through private API');
    result.checks.public_task_isolation=true;
    await alice.page.screenshot({path:root+'/alice-public-target.png'});
  }
  if (ready.verify_management === true) {
    if (!ready.release_stack || !ready.public_targets) throw Error('published copy fixture required');
    stage='management-authorization';
    const owner=await alice.context.newPage(), admin=await bob.context.newPage();
    current=admin;
    expect(await alice.page.evaluate(async()=> (await fetch('/_anas/admin/state')).status)).toBe(403);
    stage='management-write-denials';
    const deniedWrites=await alice.page.evaluate(async ({mine,other})=>{
      const session=await (await fetch('/_anas/session')).json();
      if(!session.csrf_token)throw Error('missing session');
      const post=async(path,csrf,body)=>(await fetch('/_anas/'+path,{method:'POST',
        headers:{'Content-Type':'application/json','X-CSRF-Token':csrf},body:JSON.stringify(body)})).status;
      const peer='22222222-2222-4222-8222-222222222222';
      const tasks=await (await fetch('/api/v1/tasks',{headers:{'X-ANAS-Anchor':peer,'X-ANAS-Instance':peer}})).json();
      return [
        tasks.data?.some(t=>t.id===mine),tasks.data?.some(t=>t.id===other),
        await post('account/limit','wrong',{rate:{download:2097152,upload:0},tasks:1}),
        await post('admin/limit',session.csrf_token,{owner:peer,limit:{download:2097152,upload:0}}),
      ];
    },{mine:alice.task,other:bob.task});
    expect(deniedWrites).toEqual([true,false,403,403]);
    result.checks.management_write_denials=true;
    stage='administrator-state';
    admin.on('response',r=>{
      const path=new URL(r.url()).pathname;
      if(/^\/_anas\/admin(?:\.js|\/(?:state|usage|limit|pause))?$/.test(path))
        (result.admin_responses??=[]).push([path,r.status()]);
    });
    await admin.goto(origin+'/_anas/admin');
    await expect(admin.locator('section')).toHaveCount(2,{timeout:45000});
    const rows=await admin.evaluate(async()=> (await fetch('/_anas/admin/state')).json());
    if (rows.length!==2 || rows.some(row=>!row.running || !row.current || !row.effective ||
        Object.keys(row).some(k=>!['owner','running','limit','current','effective','usage'].includes(k))) ||
        JSON.stringify(rows).includes('.bin')) throw Error('management data boundary');
    const aliceRow=admin.locator('section').filter({hasText:'11111111-1111-4111-8111-111111111111'});
    // Downloads may commit between the two views. Check the exact response
    // rendered in each view. Core is compared with qgroups after quiescing.
    async function usageText(page,response,personal) {
      expect(response.status()).toBe(200);
      const body=await response.json();
      const u=personal ? body.usage : body;
      if(!ready.home_usage) {
        expect(u.known).toBe(false);
        return 'Home 用量和上限不可用';
      }
      expect(u.known && u.has_limit).toBe(true);
      expect(u.limit_bytes).toBe(ready.home_usage.limit_bytes);
      expect(Number.isSafeInteger(u.used_bytes) && u.used_bytes>0).toBe(true);
      return page.evaluate(v=>'Home 已用 '+v.used_bytes.toLocaleString()+
        ' 字节，上限 '+v.limit_bytes.toLocaleString()+' 字节',u);
    }
    stage='administrator-usage';
    const [administratorUsage]=await Promise.all([
      admin.waitForResponse(r=>r.url().startsWith(origin+'/_anas/admin/usage?owner=11111111-1111-4111-8111-111111111111')),
      aliceRow.getByText('查看 Home 用量').click()
    ]);
    await expect(aliceRow).toContainText(await usageText(admin,administratorUsage,false),{timeout:30000});
    stage='administrator-limit';
    await aliceRow.getByLabel('下载上限').fill('4194304');
    await aliceRow.getByText('保存限额').click();
    await expect(admin.locator('#message')).toContainText('个人限额已保存',{timeout:45000});
    result.checks.admin_private_limits=true;
    stage='owner-limits';current=owner;
    const [personalUsage]=await Promise.all([
      owner.waitForResponse(origin+'/_anas/account/state'),
      owner.goto(origin+'/_anas/account')
    ]);
    await expect(owner.locator('form')).toBeVisible();
    await expect(owner.getByLabel('下载限速')).toHaveAttribute('max','4194304');
    await expect(owner.locator('#usage')).toHaveText(await usageText(owner,personalUsage,true),{timeout:30000});
    result.checks[ready.home_usage ? 'home_usage_verified' : 'home_usage_unavailable']=true;
    stage='owner-limit-denials';
    const statuses=await owner.evaluate(async()=>{
      const session=await(await fetch('/_anas/session')).json();
      const post=async body=>(await fetch('/_anas/account/limit',{method:'POST',headers:{'Content-Type':'application/json','X-CSRF-Token':session.csrf_token},body:JSON.stringify(body)})).status;
      return [await post({rate:{download:4194305,upload:0},tasks:1}),await post({owner:'22222222-2222-4222-8222-222222222222',rate:{download:1,upload:1},tasks:1})];
    });
    result.owner_limit_denials=statuses;
    expect(statuses).toEqual([400,400]);
    stage='owner-limit-save';
    await owner.getByLabel('下载限速').fill('2097152');
    await owner.getByLabel('并发任务数').fill('1');
    owner.on('response',r=>{
      if(r.url()===origin+'/_anas/account/state') (result.owner_state_statuses??=[]).push(r.status());
    });
    const [saved]=await Promise.all([
      owner.waitForResponse(r=>r.request().method()==='POST'&&r.url()===origin+'/_anas/account/limit',{timeout:45000}),
      owner.getByText('保存设置').click()
    ]);
    result.owner_limit_status=saved.status();
    expect(saved.status()).toBe(204);
    stage='owner-limit-confirmation';
    await expect(owner.locator('#status')).toContainText('设置已保存',{timeout:30000});
    stage='owner-limit-effective';
    await expect.poll(()=>owner.evaluate(async()=>{
      const {effective}=await(await fetch('/_anas/account/state')).json();
      return [effective?.rate.download,effective?.tasks];
    }),{timeout:15000}).toEqual([2097152,1]);
    stage='owner-limit-refresh';
    const [refreshed]=await Promise.all([
      owner.waitForResponse(origin+'/_anas/account/state',{timeout:30000}),
      owner.getByText('刷新').click()
    ]);
    expect(refreshed.status()).toBe(200);
    await expect(owner.locator('#status')).not.toContainText('设置已保存');
    await expect(owner.locator('#status')).toContainText('2097152');
    await owner.screenshot({path:root+'/download-settings.png'});
    await admin.screenshot({path:root+'/download-management.png'});
    result.checks.self_limit_and_concurrency=true;
    if (ready.verify_restore_sessions) {
      stage='official-concurrency-control';
      const settings=await alice.context.newPage();
      current=settings;
      await settings.goto(origin+'/#/settings/downloads');
      await settings.locator('flutter-view,flt-glass-pane').first().waitFor();
      await settings.locator('flt-semantics-placeholder').first().waitFor({state:'attached',timeout:15000});
      const placeholder=settings.locator('flt-semantics-placeholder');
      if (await placeholder.count()) await placeholder.evaluate(e=>e.click());
      const readConcurrency=()=>settings.evaluate(async()=> (await (await fetch('/api/v1/config')).json()).data.maxRunning);
      await expect.poll(readConcurrency).toBe(1);
      // Flutter exposes the first editable rows (directory, concurrency)
      // as full-width semantic inputs. The stepper is drawn on the canvas.
      const rows=settings.locator('input, textarea, [role=textbox]');
      await expect(rows.nth(1)).toBeInViewport();
      const box=await rows.nth(1).boundingBox();
      if (!box || box.width<500 || box.height<30 || box.y<550 || box.y>700) throw Error('unexpected settings layout');
      stage='official-concurrency-write';
      const [denied]=await Promise.all([
        settings.waitForResponse(r=>r.url()===origin+'/api/v1/config' && r.request().method()==='PUT',{timeout:12000}),
        settings.mouse.click(box.x+box.width-25,box.y+box.height*0.30)
      ]);
      expect(denied.request().postDataJSON().maxRunning).toBe(2);
      expect(denied.status()).toBe(403);
      expect(denied.headers()['x-anas-download-state']).toBe('managed_setting');
      const ax=await alice.context.newCDPSession(settings);
      await expect.poll(async()=> (await ax.send('Accessibility.getFullAXTree')).nodes.some(n=>n.name?.value?.includes('This setting is managed by ANAS')),{timeout:4000}).toBe(true);
      await settings.screenshot({path:root+'/managed-setting.png'});
      expect(await readConcurrency()).toBe(1);
      await settings.close();
      result.checks.official_managed_concurrency=true;
    }
    stage='administrator-pause';current=admin;
    const probeID=await owner.evaluate(async()=>{
      const body={req:{url:'http://11.254.92.2:18080/selective-live.bin?observer=1'},opts:{name:'owner-continue.bin',path:'/downloads'}};
      const response=await fetch('/api/v1/tasks',{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify(body)});
      return (await response.json()).data;
    });
    if(typeof probeID!=='string'||!probeID)throw Error('owner task creation failed');
    const task=()=>owner.evaluate(async id=>{
      const {data}=await(await fetch('/api/v1/tasks/'+encodeURIComponent(id))).json();
      return [data?.status,data?.progress?.downloaded];
    },probeID);
    await expect.poll(async()=>{const [s,n]=await task();return s==='running' && n>0;},{timeout:25000}).toBe(true);
    await aliceRow.getByText('暂停全部下载').click();
    await expect(admin.locator('#message')).toContainText('已请求暂停',{timeout:45000});
    await expect.poll(async()=>(await task())[0],{timeout:12000}).toBe('pause');
    const paused=(await task())[1];
    stage='owner-continue';current=owner;
    const action=op=>owner.evaluate(async({id,op})=>(await(await fetch('/api/v1/tasks/'+encodeURIComponent(id)+'/'+op,{method:'PUT'})).json()).code,{id:probeID,op});
    expect(await action('continue')).toBe(0);
    await expect.poll(async()=>(await task())[1],{timeout:25000}).toBeGreaterThan(paused);
    expect(await action('pause')).toBe(0);
    result.checks.admin_pause_owner_continue=true;
    stage='administrator-stopped-instance';current=owner;
    await owner.goto(origin+'/_anas/instance');
    await owner.locator('button[value=stop]').click();
    await expect(owner.locator('button[value=start]')).toBeVisible({timeout:45000});
    await admin.locator('#reload').click();
    await expect(aliceRow.getByText('暂停全部下载')).toBeDisabled({timeout:30000});
    const stoppedStatus=await admin.evaluate(async()=>{
      const session=await(await fetch('/_anas/session')).json();
      return (await fetch('/_anas/admin/pause',{method:'POST',headers:{
        'X-CSRF-Token':session.csrf_token,'Content-Type':'application/json'
      },body:JSON.stringify({owner:'11111111-1111-4111-8111-111111111111'})})).status;
    });
    expect(stoppedStatus).toBe(409);
    await owner.reload();
    await expect(owner.locator('button[value=start]')).toBeVisible();
    stage='owner-manual-start';
    const started=Date.now();
    // Playwright's click includes the redirect and the following status GET.
    // Check the POST separately, using the same 45s window for the whole action.
    const [startResponse]=await Promise.all([
      owner.waitForResponse(r=>r.request().method()==='POST'&&r.url()===origin+'/_anas/instance',{timeout:45000}),
      owner.locator('button[value=start]').click({timeout:45000})
    ]);
    expect(startResponse.status()).toBe(303);
    await expect(owner.locator('button[value=stop]')).toBeVisible({timeout:Math.max(1,45000-(Date.now()-started))});
    result.manual_start_ms=Date.now()-started;
    stage='owner-manual-start-task';
    await owner.goto(origin+'/_anas/health');
    expect((await task())[0]).toBe('pause');
    result.checks.admin_pause_stopped_no_wake=true;
    await owner.close();await admin.close();
  }
  if (ready.verify_stream===true) {
    if (!ready.release_stack) throw Error('disposable release stack required');
    // Each browser requests four overlapping ranges. Check all returned
    // bytes, including Content-Range, before counting the response body.
    const length=128*1024;
    result.file_streams=[];
    for (const clients of [[alice],[alice,bob]]) {
      stage='file-stream-'+clients.length;
      const start=performance.now();
      const bodies=await Promise.all(clients.map(user=>user.page.evaluate(async ({id,name,length})=>{
        const url='/fs/tasks/'+encodeURIComponent(id)+'/'+encodeURIComponent(name);
        return Promise.all([0,1024,2048,3072].map(async offset=>{
          const end=offset+length-1;
          const r=await fetch(url,{cache:'no-store',headers:{Range:'bytes='+offset+'-'+end}});
          if(r.status!==206)throw Error('Range status '+r.status);
          const hash=await crypto.subtle.digest('SHA-256',await r.arrayBuffer());
          return {offset,end,range:r.headers.get('Content-Range'),hash:Array.from(new Uint8Array(hash))};
        }));
      },{id:user.task,name:user.name,length})));
      const seconds=(performance.now()-start)/1000;
      for(const {offset,end,range,hash} of bodies.flat()) {
        const digest=createHash('sha256').update(expected.subarray(offset,end+1)).digest();
        if(range!=='bytes '+offset+'-'+end+'/'+expected.length||!digest.equals(Buffer.from(hash)))throw Error('Range content mismatch');
      }
      const bytes=bodies.flat().length*length;
      const rate=clients.length===1?65536:98304;
      result.file_streams.push({clients:clients.length,bytes,seconds,rate});
      // Allow the gateway's single initial 32 KiB burst. Insufficient
      // throughput cannot prove that the intended limit was saturated.
      if(bytes>rate*seconds+32768||bytes<rate*seconds*0.75)throw Error('Range throughput outside limits');
    }
    result.checks.file_stream_limits=true;
  }
  if (ready.verify_policy===true) {
    if(!ready.release_stack)throw Error('disposable release stack required');
    for(const user of [alice,bob]){
      stage='instance-policy-'+user.name;
      current=user.page;
      const page=user.page;
      await page.goto(origin+'/_anas/instance');
      const submit=async selector=>{
        const response=page.waitForResponse(r=>r.request().method()==='POST'&&r.url()===origin+'/_anas/instance');
        await page.locator(selector).click();
        if((await response).status()!==303)throw Error('instance action rejected');
        await page.waitForLoadState('domcontentloaded');
      };
      await page.locator('input[value=always]').check();
      await submit('fieldset button');
      await page.reload();
      await expect(page.locator('input[value=always]')).toBeChecked();
      if(user===alice) {
        stage='instance-restart';
        await submit('button[value=restart]');
      } else {
        stage='instance-stop';
        await submit('button[value=stop]');
        await expect(page.locator('button[value=start]')).toBeVisible();
        await page.reload();
        stage='instance-start';
        await submit('button[value=start]');
      }
      await expect(page.locator('button[value=stop]')).toBeVisible();
      await expect(page.locator('input[value=always]')).toBeChecked();
      // The console deliberately forbids connect-src. Use the same
      // authenticated application origin as the logout probe below.
      stage='instance-task-'+user.name;
      await page.goto(origin+'/_anas/health');
      const tasks=await page.evaluate(async()=> (await(await fetch('/api/v1/tasks')).json()).data);
      if(!tasks?.some(t=>t.id===user.task))throw Error('instance action lost original task');
    }
    result.checks.instance_console=true;
  }
  stage='native-IAM-baseline';current=bob.page;
  // Keep the original application page/session alive. Only the native IAM
  // session is logged out; there is no application logout or local revoke.
  // The UI automatically navigates to IAM on a 401. Observe the same cookie
  // in a sibling tab so a redirect cannot change the origin being tested.
  const probe=await bob.context.newPage();
  await probe.goto(origin+'/_anas/health');
  const taskStatus=async()=>{
    const status=await probe.evaluate(async()=> (await fetch('/api/v1/tasks')).status);
    (result.iam_task_statuses??=[]).push(status);
    return status;
  };
  if(await taskStatus()!==200)throw Error('missing authenticated baseline');
  const native=await bob.context.newPage();
  if (ready.verify_stream === true) {
    stage='file-stream-before-logout';
    // Observe real bytes in the sibling tab. Do not cancel, navigate or
    // close these requests from the client. The IAM tab alone signs out.
    await probe.evaluate(({id,name})=>{
      const path='/fs/tasks/'+encodeURIComponent(id)+'/'+encodeURIComponent(name);
      window.transfers=[0,1,2,3].map(offset=>{
        const state={bytes:0,status:0,finished:false,interrupted:false};
        (async()=>{
          try {
            const response=await fetch(path,{cache:'no-store',headers:{Range:'bytes='+offset+'-'+(offset+131071)}});
            state.status=response.status;
            const reader=response.body.getReader();
            for (;;) {
              const {done,value}=await reader.read();
              if (done) break;
              state.bytes+=value.byteLength;
            }
          } catch {state.interrupted=true;}
          finally {state.finished=true;}
        })();
        return state;
      });
    },{id:bob.task,name:bob.name});
    await expect.poll(()=>probe.evaluate(()=>window.transfers.filter(t=>t.status===206 && t.bytes>0 && !t.finished).length),
      {timeout:5500,intervals:[100]}).toBeGreaterThan(0);
  }
  stage='native-IAM-logout';current=native;
  await native.goto(issuer+'?logout=1');
  if(await native.locator('form.confirm button.positive[type="submit"]').isVisible())await native.locator('form.confirm button.positive[type="submit"]').click();
  stage='native-IAM-backchannel';current=probe;
  await expect.poll(taskStatus,{timeout:20000,intervals:[300,700]}).toBe(401);
  if (ready.verify_stream === true) {
    stage='file-stream-after-logout';
    await expect.poll(()=>probe.evaluate(()=>window.transfers.every(t=>t.finished)),{timeout:8000}).toBe(true);
    const transfers=await probe.evaluate(()=>window.transfers);
    result.logout_transfers=transfers;
    if (!transfers.some(t=>t.status===206 && t.bytes>0 && t.bytes<131072 && t.interrupted))
      throw Error('no in-flight authenticated response was interrupted');
    const retry=await probe.evaluate(async({id,name})=>(await fetch('/fs/tasks/'+encodeURIComponent(id)+'/'+encodeURIComponent(name),
      {cache:'no-store',headers:{Range:'bytes=0-1023'}})).status,{id:bob.task,name:bob.name});
    if (retry!==401) throw Error('old file session survived logout');
    result.checks.iam_stream_revoked=true;
  }
  stage='native-IAM-peer';current=alice.page;
  const peer=await alice.page.evaluate(async id=>{
    const response=await fetch('/api/v1/tasks');
    return {status:response.status,retained:response.ok && (await response.json()).data?.some(t=>t.id===id)};
  },alice.task);
  result.iam_peer_status=peer.status;
  if(peer.status!==200 || !peer.retained)throw Error('IAM logout affected another user');
  result.checks.iam_backchannel_logout=true;
  stage='application-and-IAM-logout';current=alice.page;
  let logoutPage=alice.page;
  if(ready.verify_policy) {
    stage='official-account-menu';
    await logoutPage.goto(origin+'/');
    await expect(logoutPage).toHaveTitle('Gopeed',{timeout:30000});
    // The account menu uses a closed shadow root. Locate the actual button
    // by its accessible name and click its rendered box without injecting JS.
    await logoutPage.locator('[data-anas-shell]').click();
    const ax=await alice.context.newCDPSession(logoutPage);
    const {nodes}=await ax.send('Accessibility.getFullAXTree');
    const out=nodes.filter(n=>n.role?.value==='button' && ['Sign out','退出登录','登出'].includes(n.name?.value));
    expect(out).toHaveLength(1);
    const {model}=await ax.send('DOM.getBoxModel',{backendNodeId:out[0].backendDOMNodeId});
    const box=model.border;
    stage='official-sign-out';
    const sent=logoutPage.waitForResponse(r=>r.url()===origin+'/oidc/logout' && r.request().method()==='POST');
    await logoutPage.mouse.click((box[0]+box[4])/2,(box[1]+box[5])/2);
    expect((await sent).status()).toBe(200);
    await logoutPage.waitForURL(u=>u.origin===issuer.slice(0,-1) || (u.origin===origin && u.pathname==='/oidc/logout-callback'));
    result.checks.official_sign_out=true;
  } else {
    await alice.page.goto(origin+'/_anas/health');
    const logout=await alice.page.evaluate(async()=> {
      const s=await(await fetch('/_anas/session')).json();
      const r=await fetch('/oidc/logout',{method:'POST',headers:{'X-CSRF-Token':s.csrf_token}});return {status:r.status,body:await r.json()};
    });
    if(logout.status!==200||!logout.body.logout_url.startsWith(issuer))throw Error('native logout missing');
    logoutPage=await alice.context.newPage();
    current=logoutPage;
    stage="iam-redirect";
    await logoutPage.goto(logout.body.logout_url);
  }
  if(new URL(logoutPage.url()).origin===issuer.slice(0,-1))await logoutPage.locator('form.confirm button.positive[type="submit"]').click();
  stage="logout-callback";
  await logoutPage.waitForURL(u=>u.origin===origin&&u.pathname==='/oidc/logout-callback');
  await expect(logoutPage.locator('h1')).toHaveText('Signed out');
  stage="logout-session";
  result.post_logout_status=await logoutPage.evaluate(async()=> (await fetch('/api/v1/tasks')).status);
  if(result.post_logout_status!==401)throw Error('local session survived logout');
  stage="login-after-logout";
  await logoutPage.goto(origin+'/oidc/login');await expect(logoutPage.locator('input[name="user"]')).toBeVisible();
  result.checks.ordinary_logout=true;
  if(!['index.html','main.dart.js','flutter_bootstrap.js'].every(n=>assets.has(n))||leaks.length)throw Error('asset or credential boundary');
  result.checks.official_ui=true;result.checks.credential_boundary=true;
  if(ready.verify_removal===true){
    if(!ready.release_stack||!ready.public_targets||ready.verify_restore_sessions)throw Error('unexpected removal fixture');
    const probes=await openSessionProbes();
    const page=probes[0].page;
    stage='module-stream-start';
    await page.evaluate(({id,name})=>{
      const path='/fs/tasks/'+encodeURIComponent(id)+'/'+encodeURIComponent(name);
      window.moduleTransfers=[];
      async function observe(){
        for(let i=0;i<40;i++){
          const state={bytes:0,status:0,finished:false};
          window.moduleTransfers.push(state);
          try{
            const response=await fetch(path,{cache:'no-store'});
            state.status=response.status;
            if(response.status!==200)return;
            const reader=response.body.getReader();
            for(;;){
              const {done,value}=await reader.read();
              if(done)break;
              state.bytes+=value.byteLength;
            }
            if(state.bytes!==151552)return;
          }catch{return;}
          finally{state.finished=true;}
        }
      }
      void observe();
      void observe();
    },{id:alice.task,name:alice.name});
    await expect.poll(()=>page.evaluate(()=>window.moduleTransfers.some(v=>v.status===200&&v.bytes>0&&!v.finished)),{timeout:12000}).toBe(true);
    result.checks.sessions_before_stop=true;
    writeFileSync(root+'/ordinary.json',JSON.stringify({...result,passed:true,credential_digests:[...credentialDigests]}),{flag:'wx',mode:0o600});
    stage='module-removal';
    await expect.poll(()=>existsSync(root+'/removed-ready'),{timeout:300000}).toBe(true);
    stage='module-stream-check';
    const streams=await page.evaluate(()=>window.moduleTransfers);
    result.removal_interrupted_bytes=streams.filter(v=>v.finished&&v.status===200&&v.bytes>0&&v.bytes<151552).map(v=>v.bytes);
    expect(result.removal_interrupted_bytes.length).toBeGreaterThan(0);
    result.checks.module_stream_interrupted=true;
    stage='module-session-denials';
    result.removal_statuses=[];
    for(const probe of probes){
      const statuses=await probe();
      result.removal_statuses.push(statuses);
      expect(statuses).toHaveLength(2);
      for(const status of statuses)expect([401,403,404,410,502,503]).toContain(status);
    }
    result.checks.removed_sessions_denied=true;
  }
  if (ready.verify_restore_sessions===true) {
    if (!ready.release_stack || !ready.home_usage || ready.verify_revocation) throw Error('unexpected restore fixture');
    const probes=await openSessionProbes();
    result.checks.sessions_before_backup=true;
    writeFileSync(root+'/ordinary.json',JSON.stringify({...result,passed:true,credential_digests:[...credentialDigests]}),{flag:'wx',mode:0o600});
    stage='restored-gateway-ready';
    await expect.poll(()=>existsSync(root+'/restored-ready'),{timeout:280000}).toBe(true);
    for (const [i,probe] of probes.entries()) {
      stage='restored-session-'+i;
      // Traefik can take a few seconds to publish the restored route. Never
      // accept an authorized response, even during this transition.
      await expect.poll(async()=>{
        const status=await probe().catch(()=>[]);
        if(status.includes(200)) throw Error('old session accepted');
        return status;
      },{timeout:30000}).toEqual([401,401]);
    }
    result.checks.restored_sessions_denied=true;
  }
  if (ready.verify_revocation===true) {
    if(!ready.release_stack)throw Error('disposable release stack required');
    writeFileSync(root+'/ordinary.json',JSON.stringify({...result,passed:true,credential_digests:[...credentialDigests]}),{flag:'wx',mode:0o600});
    await verifyRevocation();
  }
  result.passed=true;
} catch(e) {
  result.boundary_failures=[...new Set(leaks)];
  result.error=stage+': '+(e.name==='TimeoutError'?'timeout':'assertion failed');
  if(current){const u=new URL(current.url());result.last_page=u.origin+u.pathname;
    result.page_diagnostic=await current.evaluate(()=>({title:document.title,
      unavailable:document.body?.textContent?.includes('unavailable'),
      unauthorized:document.body?.textContent?.includes('Unauthorized'),
      forbidden:document.body?.textContent?.includes('Forbidden'),
      login_form:Boolean(document.querySelector('input[name="user"]')),
      flutter:Boolean(document.querySelector('flutter-view,flt-glass-pane'))})).catch(()=>null);
    await current.screenshot({path:root+'/failure.png'}).catch(()=>{});}
} finally {
  for(const context of contexts)await context.close();await browser.close();
  result.credential_digests = [...credentialDigests];
  writeFileSync(root+'/browser-result.json',JSON.stringify(result,null,2),{mode:0o600});
}
console.log(JSON.stringify({passed:result.passed,checks:result.checks,error:result.error}));
if(!result.passed)process.exitCode=1;
