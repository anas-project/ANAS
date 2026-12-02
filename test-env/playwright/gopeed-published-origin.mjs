// TEST_CASES: GPD-T-029, GPD-T-032, GPD-T-036, GPD-T-037
import {chromium, expect} from '@playwright/test';
import {createHash} from 'node:crypto';
import {readFileSync, writeFileSync} from 'node:fs';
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
const result = {schema:ready.schema, passed:false, checks:{}, tasks:[], script_sha256:createHash('sha256').update(readFileSync(fileURLToPath(import.meta.url))).digest('hex')};
const browser = await chromium.launch({channel:'chrome', headless:true, proxy:{server:ready.proxy}, args:['--ignore-certificate-errors-spki-list='+ready.spki]});
const contexts=[], assets=new Set(), leaks=[];
const expected=Buffer.from('Gopeed real Core job hostd admission\n'.repeat(4096));
let current, stage='anonymous-boundaries';
try {
  const anonymous=await browser.newContext();contexts.push(anonymous);
  const anon=await anonymous.newPage();current=anon;
  // Stay on an unauthenticated application-origin document. This uses the
  // browser's exact certificate trust, not a second HTTP client's TLS bypass.
  await anon.goto(origin+'/main.dart.js');
  const statuses=await anon.evaluate(async()=>Promise.all(
    ['/api/v1/tasks','/fs/tasks/absent/file.bin','/main.dart.js'].map(p=>fetch(p).then(r=>r.status))));
  if(statuses.some(status=>status!==401))throw Error('anonymous protected resource admitted');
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
    page.on('request',r=> {
      const u=new URL(r.url());if(u.origin!==origin)return;
      if([JSON.stringify(r.headers()),r.postData()??''].some(s=>s.includes('a'.repeat(64))||s.includes('b'.repeat(64))))leaks.push('backend credential');
    });
    page.on('response',async r=> {
      try {
        const u=new URL(r.url());if(u.origin!==origin||r.status()!==200)return;
        const name=u.pathname==='/'?'index.html':decodeURIComponent(u.pathname.slice(1));
        if(name in ready.ui) {
          let body=await r.body();
          if(name==='index.html'){const t=body.toString('utf8');if(t.split(SHELL_TAG).length!==2)leaks.push('index without exactly one ANAS shell tag');body=Buffer.from(t.replace(SHELL_TAG,''),'utf8');}
          if(createHash('sha256').update(body).digest('hex')!==ready.ui[name])leaks.push('modified official asset');else assets.add(name);
        }
        if(u.pathname.startsWith('/api/')) {const s=await r.text();if(s.includes('a'.repeat(64))||s.includes('b'.repeat(64)))leaks.push('backend credential');}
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
    const link=page.getByRole('textbox',{name:/Download Link/i});
    await link.fill('http://11.254.92.2:18080/'+filename);await link.press('Tab');
    await page.getByRole('button',{name:'Confirm',exact:true}).click();
    await page.getByRole('button',{name:'Download',exact:true}).click();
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
  stage='cross-user-boundaries';
  for(let i=0;i<2;i++) {
    const v=await users[i].page.evaluate(async other=> {
      const task=await(await fetch('/api/v1/tasks/'+other.task)).json();
      const file=await fetch('/fs/tasks/'+other.task+'/'+other.name);
      const denied=await fetch('/api/v1/config',{method:'PUT',body:'{}'});
      return {task:task.code,file:file.status,config:denied.status};
    },{task:users[1-i].task,name:users[1-i].name});
    if(v.task===0||v.file===200||v.config!==403)throw Error('published isolation failed');
  }
  result.checks.private_tasks=true;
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
    const link=alice.page.getByRole('textbox',{name:/Download Link/i});
    await link.fill('http://11.254.92.2:18080/'+filename);await link.press('Tab');
    await alice.page.getByRole('textbox',{name:'Download Directory',exact:true}).fill('/shared-downloads');
    await alice.page.getByRole('button',{name:'Confirm',exact:true}).click();
    await alice.page.getByRole('button',{name:'Download',exact:true}).click();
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
  stage='native-IAM-backchannel';current=bob.page;
  // Keep the original application page/session alive. Only the native IAM
  // session is logged out; there is no application logout or local revoke.
  const native=await bob.context.newPage();await native.goto(issuer+'?logout=1');
  if(await native.locator('form.confirm button.positive[type="submit"]').isVisible())await native.locator('form.confirm button.positive[type="submit"]').click();
  await expect.poll(()=>bob.page.evaluate(async()=> (await fetch('/api/v1/tasks')).status),{timeout:20000,intervals:[300,700]}).toBe(401);
  const other=await alice.page.evaluate(async()=> (await(await fetch('/api/v1/tasks')).json()).data);
  if(!other?.some(t=>t.id===alice.task))throw Error('IAM logout affected another user');
  result.checks.iam_backchannel_logout=true;
  stage='application-and-IAM-logout';current=alice.page;
  const logout=await alice.page.evaluate(async()=> {
    const s=await(await fetch('/_anas/session')).json();
    const r=await fetch('/oidc/logout',{method:'POST',headers:{'X-CSRF-Token':s.csrf_token}});return {status:r.status,body:await r.json()};
  });
  if(logout.status!==200||!logout.body.logout_url.startsWith(issuer))throw Error('native logout missing');
  await alice.page.goto(logout.body.logout_url);
  if(new URL(alice.page.url()).origin===issuer.slice(0,-1))await alice.page.locator('form.confirm button.positive[type="submit"]').click();
  await alice.page.waitForURL(u=>u.origin===origin&&u.pathname==='/oidc/logout-callback');
  await expect(alice.page.locator('h1')).toHaveText('Signed out');
  if(await alice.page.evaluate(async()=> (await fetch('/api/v1/tasks')).status)!==401)throw Error('local session survived logout');
  await alice.page.goto(origin+'/oidc/login');await expect(alice.page.locator('input[name="user"]')).toBeVisible();
  result.checks.ordinary_logout=true;
  if(!['index.html','main.dart.js','flutter_bootstrap.js'].every(n=>assets.has(n))||leaks.length)throw Error('asset or credential boundary');
  result.checks.official_ui=true;result.checks.credential_boundary=true;result.passed=true;
} catch(e) {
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
  writeFileSync(root+'/browser-result.json',JSON.stringify(result,null,2),{mode:0o600});
}
console.log(JSON.stringify({passed:result.passed,checks:result.checks,error:result.error}));
if(!result.passed)process.exitCode=1;
