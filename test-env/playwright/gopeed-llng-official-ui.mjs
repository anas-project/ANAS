// TEST_CASES: GPD-T-010, GPD-T-011, GPD-T-012, GPD-T-015, GPD-T-016, GPD-T-017, GPD-T-019
import { chromium, expect } from '@playwright/test';
import { createHash } from 'node:crypto';
import { readFileSync, writeFileSync } from 'node:fs';
import { resolve } from 'node:path';
import { fileURLToPath } from 'node:url';
const SHELL_TAG = '<script src="/_anas/shell.js" data-anas-watch defer></script>';

// Only the owner-created localhost forwards for a new disposable guest are
// accepted. Never take arbitrary application endpoints or real user secrets.
const root = process.env.ANAS_IAM_UI_EVIDENCE;
if (!root || !['anas-gopeed-iam-ui-', 'anas-gopeed-ad-', 'anas-gopeed-recovery-ui-', 'anas-gopeed-bt-recovery-', 'anas-gopeed-seeding-', 'anas-gopeed-bandwidth-'].some(prefix => resolve(root).includes(prefix))) throw Error('explicit new evidence scope required');
const ready = JSON.parse(readFileSync(root + '/ready.json', 'utf8'));
const origin = 'https://127.0.0.1:18445';
const issuer = 'https://127.0.0.1:18444/';
if (ready.schema !== 'anas-isolated-llng-ui/v1' || ready.origin !== origin || ready.issuer !== issuer || !/^[A-Za-z0-9+/]{43}=$/.test(ready.spki)) throw Error('unexpected fixture authority');
const directory = ready.directory === 'isolated-ad';
const people = directory ? ['alice', 'bob'] : ['dwho', 'rtyler'];
if (JSON.stringify(ready.people) !== JSON.stringify(people)) throw Error('unexpected fixture people');

const result = {schema: ready.schema, passed: false, checks: {}, script_sha256: createHash('sha256').update(readFileSync(fileURLToPath(import.meta.url))).digest('hex'), scope: directory
  ? 'fresh isolated AD passwords through native LLNG/current plugins; pinned official Gopeed UI; real gateway/engine; not full release image/apply acceptance'
  : 'native LLNG 2.23.4 Demo accounts; pinned official Gopeed UI; real gateway/engine; not AD or full Provider image acceptance'};
const failures = [];
const apiFailures = [];
const assetChecks = new Set();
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
const browser = await chromium.launch({channel: 'chrome', headless: true, args: ['--ignore-certificate-errors-spki-list=' + ready.spki]});
const contexts = [];
let current;
let stage = 'native-login';
try {
  const users = [];
  for (const [index, username] of people.entries()) {
    const context = await browser.newContext({locale: 'en-US', viewport: {width: 1280, height: 900}});
    contexts.push(context);
    await context.route('**/*', route => {
      const url = new URL(route.request().url());
      if (![origin, issuer.slice(0, -1)].includes(url.origin)) return route.abort();
      return route.continue();
    });
    const page = await context.newPage(); current = page;
    page.setDefaultTimeout(35_000); page.setDefaultNavigationTimeout(90_000);
    context.on('request', request => {
      if (new URL(request.url()).origin !== origin) return;
      const data = JSON.stringify(request.headers()) + (request.postData() ?? '');
      observeCredentials(request.url() + ' ' + data);
      if (data.includes('a'.repeat(64)) || data.includes('b'.repeat(64))) failures.push('browser received a backend credential');
    });
    context.on('response', async response => {
      try {
        const url = new URL(response.url());
        if (url.origin !== origin) return;
        const apiPath = url.pathname.startsWith('/api/');
        const boundedPath = url.pathname.split('/').slice(0, 4).join('/');
        if (response.status() !== 200) {
          if (apiPath && apiFailures.length < 12) apiFailures.push({path: boundedPath, status: response.status()});
          return;
        }
        const name = url.pathname === '/' ? 'index.html' : decodeURIComponent(url.pathname.slice(1));
        if (name in ready.ui) {
          // The gateway adds exactly one ANAS account-menu tag to the index;
          // every other byte must still match the official asset.
          let body = await response.body();
          if (name === 'index.html') {
            const text = body.toString('utf8');
            if (text.split(SHELL_TAG).length !== 2) failures.push('index without exactly one ANAS shell tag');
            body = Buffer.from(text.replace(SHELL_TAG, ''), 'utf8');
          }
          const hash = createHash('sha256').update(body).digest('hex');
          if (hash !== ready.ui[name]) failures.push('UI asset content mismatch');
          else assetChecks.add(name);
        }
        if (url.pathname.startsWith('/api/')) {
          const body = await response.text();
          observeCredentials(body);
          if (body.includes('a'.repeat(64)) || body.includes('b'.repeat(64))) failures.push('backend credential exposed');
          const value = JSON.parse(body);
          if (Number.isInteger(value.code) && value.code !== 0 && apiFailures.length < 12) apiFailures.push({path: boundedPath, status: 200, code: value.code});
        }
      } catch { /* A canceled response is checked by its owning scenario. */ }
    });
    await page.goto(origin + '/', {waitUntil: 'domcontentloaded'});
    await expect(page.locator('input[name="user"]')).toBeVisible();
    if (!page.url().startsWith(issuer)) throw Error('not the actual native IAM login page');
    await page.locator('input[name="user"]').fill(username);
    await page.locator('input[name="password"]').fill(directory ? 'Only-Disposable-Fixture-2026!' : username);
    await page.locator('form').filter({has: page.locator('input[name="user"]')}).locator('[type="submit"]').first().click();
    await page.waitForURL(url => url.origin === origin && !url.pathname.startsWith('/oidc/'));
    stage = 'official-ui';
    // A cold engine first shows the ANAS starting page, which wakes it and
    // reloads into the official UI.
    await expect(page).toHaveTitle('Gopeed', {timeout: 90_000});
    await page.locator('flutter-view, flt-glass-pane').first().waitFor({timeout: 70_000});
    await page.waitForFunction(async () => {try {return (await (await fetch('/api/v1/info')).json()).code === 0;} catch {return false;}}, null, {timeout: 70_000});
    const cookies = await context.cookies(origin);
    const session = cookies.find(c => c.name === '__Host-gopeed-session');
    if (!session?.httpOnly || !session.secure) throw Error('missing bound application session');
    result.checks.native_login = true;
    const semantics = page.locator('flt-semantics-placeholder');
    if (await semantics.count()) await semantics.evaluate(element => element.click());
    // Navigate the genuine application's own hash route and use its controls,
    // not a synthetic task-creation page or a direct POST shortcut.
    await page.goto(origin + '/#/create', {waitUntil: 'domcontentloaded'});
    const placeholder = page.locator('flt-semantics-placeholder');
    if (await placeholder.count()) await placeholder.evaluate(element => element.click());
    const filename = index === 0 ? 'admission.bin' : 'bob-ui.bin';
    stage = 'task-link-input';
    await enterDownloadLink(page, 'http://11.254.91.2:18080/' + filename);
    await page.screenshot({path: root + '/' + username + '-link.png'});
    stage = 'task-resolve-confirm';
    await page.getByRole('button', {name: 'Confirm', exact: true}).click();
    stage = 'task-create-download';
    await page.getByRole('button', {name: 'Create', exact: true}).click();
    stage = 'task-completion';
    let tasks;
    await expect.poll(async () => {
      tasks = await page.evaluate(async () => (await (await fetch('/api/v1/tasks')).json()).data);
      return Array.isArray(tasks) && tasks.some(task => task.status === 'done' && (task.name === filename || task.meta?.opts?.name === filename));
    }, {timeout: 70_000, intervals: [300, 700, 1500]}).toBe(true);
    const task = tasks.find(task => task.status === 'done');
    if (!task?.id) throw Error('completed UI task missing identity');
    await page.screenshot({path: root + '/' + username + '-official-ui.png'});
    users.push({page, context, task: task.id, filename});
  }
  result.checks.two_users = users.length === 2;
  // Opaque task witnesses let the separate recovery phase prove that it
  // resumes the original tasks rather than creating replacement downloads.
  result.tasks = users.map((user, index) => ({person: people[index], id: user.task, name: user.filename}));
  stage = 'private-task-boundary';
  result.checks.download = true;
  for (let index = 0; index < 2; index++) {
    const own = users[index], other = users[1 - index];
    const check = await own.page.evaluate(async ({foreignTask, foreignName}) => {
      const result = await (await fetch('/api/v1/tasks/' + foreignTask)).json();
      const file = await fetch('/fs/tasks/' + foreignTask + '/' + foreignName);
      const anonymousSetting = await fetch('/api/v1/config', {method: 'PUT', body: '{}'});
      return {foreignCode: result.code, fileStatus: file.status, settingStatus: anonymousSetting.status};
    }, {foreignTask: other.task, foreignName: other.filename});
    if (check.foreignCode === 0 || check.fileStatus === 200 || check.settingStatus !== 403) throw Error('cross-user or managed-setting boundary failed');
  }
  result.checks.private_tasks = true;
  const [alice, bob] = users;
  current = alice.page;
  if (ready.partial_downloads === true) {
    stage = 'partial-task-preparation';
    result.partial_tasks = [];
    // The official UI creation flow above remains the independent UI oracle.
    // These precisely selected transfer probes use authenticated public API
    // requests (not a backend token) to control one connection and one pause.
    for (const name of ['partial-active.bin', 'partial-paused.bin']) {
      const task = await alice.page.evaluate(async name => {
        const response = await fetch('/api/v1/tasks', {method: 'POST', headers: {'Content-Type': 'application/json'},
          body: JSON.stringify({req: {url: 'http://11.254.91.2:18080/' + name}, opts: {name, extra: {connections: 1}}})});
        const value = await response.json();
        if (response.status !== 200 || value.code !== 0 || typeof value.data !== 'string') return null;
        return value.data;
      }, name);
      if (!task) throw Error('partial task creation failed');
      let state;
      await expect.poll(async () => {
        state = await alice.page.evaluate(async id => (await (await fetch('/api/v1/tasks/' + id)).json()).data, task);
        return state?.status === 'running' && state.progress.downloaded >= 65536 && state.progress.downloaded < 2097152;
      }, {timeout: 45000, intervals: [300, 700]}).toBe(true);
      if (name === 'partial-paused.bin') {
        const pause = await alice.page.evaluate(async id => (await (await fetch('/api/v1/tasks/' + id + '/pause', {method: 'PUT'})).json()).code, task);
        if (pause !== 0) throw Error('explicit manual pause failed');
        await expect.poll(async () => (await alice.page.evaluate(async id => (await (await fetch('/api/v1/tasks/' + id)).json()).data, task))?.status).toBe('pause');
        state = await alice.page.evaluate(async id => (await (await fetch('/api/v1/tasks/' + id)).json()).data, task);
      }
      result.partial_tasks.push({id: task, name, downloaded: state.progress.downloaded, status: state.status});
    }
    result.checks.partial_downloads_created = true;
  }
  if (ready.bt_downloads !== undefined) {
    stage = 'bt-task-preparation';
    if (!Array.isArray(ready.bt_downloads) || ready.bt_downloads.length !== 2 || ready.partial_downloads !== false) throw Error('invalid BT fixture declaration');
    result.bt_tasks = [];
    if (ready.bt_seeding === true) {
      stage = 'personal-seeding-page';
      const before = await alice.page.evaluate(async () => (await (await fetch('/api/v1/config')).json()).data);
      // Observe the other engine independently before any personal change.
      // Defaults may be normalized by the native version: compare the whole
      // original configuration, not a second hand-written default mapping.
      const otherBefore = await bob.page.evaluate(async () => (await (await fetch('/api/v1/config')).json()).data);
      if (!otherBefore?.protocolConfig?.bt || !before?.protocolConfig?.bt) throw Error('missing initial native settings');
      await alice.page.goto(origin + '/_anas/seeding', {waitUntil: 'domcontentloaded'});
      await expect(alice.page.getByRole('heading', {name: 'Seeding controls', exact: true})).toBeVisible();
      await expect(alice.page.locator('#keep')).toBeDisabled();
      stage = 'personal-seeding-load';
      await alice.page.getByRole('button', {name: 'Load my service', exact: true}).click();
      await expect(alice.page.locator('#save')).toBeEnabled();
      await expect(alice.page.locator('#keep')).not.toBeChecked();
      await alice.page.locator('#ratio').fill('0');
      await alice.page.locator('#seconds').fill('5');
      stage = 'personal-seeding-save';
      await alice.page.getByRole('button', {name: 'Save settings', exact: true}).click();
      await expect(alice.page.locator('#status')).toContainText('Settings saved and read back');
      stage = 'personal-seeding-readback';
      const after = await alice.page.evaluate(async () => (await (await fetch('/api/v1/config')).json()).data);
      if (!after?.protocolConfig?.bt) throw Error('missing seeding settings readback');
      stage = 'personal-seeding-compare';
      const preserved = structuredClone(after);
      for (const key of ['seedKeep', 'seedRatio', 'seedTime']) preserved.protocolConfig.bt[key] = before.protocolConfig.bt[key];
      const canonical = value => Array.isArray(value) ? value.map(canonical) : value && typeof value === 'object'
        ? Object.fromEntries(Object.keys(value).sort().map(key => [key, canonical(value[key])])) : value;
      const bt = after.protocolConfig.bt;
      result.seed_readback = {
        keep: bt.seedKeep === false, ratio: bt.seedRatio === 0, time: bt.seedTime === 5,
        unchanged: JSON.stringify(canonical(preserved)) === JSON.stringify(canonical(before)),
      };
      if (!result.seed_readback.unchanged) {
        // Only report schema labels. Never persist config values or arbitrary keys.
        const known = new Set(['protocolConfig','downloadDir','maxRunning','githubMirror','extra','proxy','webhook','script','autoTorrent','archive','categories','autoCategorize','api','autoStartTasks','autoDeleteMissingFileTasks','downloadSpeedLimit','uploadSpeedLimit']);
        result.seed_changed = [...new Set([...Object.keys(before),...Object.keys(preserved)])]
          .filter(k => JSON.stringify(canonical(before[k])) !== JSON.stringify(canonical(preserved[k])))
          .map(k => known.has(k) ? k : 'other');
        result.seed_protocol_changes = ['bt','http','ed2k'].filter(k =>
          JSON.stringify(canonical(before.protocolConfig[k])) !== JSON.stringify(canonical(preserved.protocolConfig[k])));
        result.seed_tracker_state_changed = JSON.stringify(canonical(before.protocolConfig.bt.state)) !== JSON.stringify(canonical(bt.state));
      }
      if (!Object.values(result.seed_readback).every(Boolean)) throw Error('seeding edit changed managed configuration');
      stage = 'personal-seeding-negative-authority';
      const negatives = await alice.page.evaluate(async () => {
        const session = await (await fetch('/_anas/session')).json();
        const payload = {keep:true,ratio:1,seconds:60};
        const call = (path, body, token) => fetch(path, {method:'PUT',headers:{'Content-Type':'application/json','X-CSRF-Token':token},body:JSON.stringify(body)}).then(r=>r.status);
        return [await call('/_anas/seeding/settings',payload,'wrong'),await call('/_anas/seeding/settings',{...payload,maxRunning:99},session.csrf_token),await call('/api/v1/config',{maxRunning:99},session.csrf_token)];
      });
      result.seeding_negative_statuses = negatives;
      if (JSON.stringify(negatives)!=='[403,400,403]') throw Error('new settings bypassed request or managed-field protection');
      stage = 'personal-seeding-other-user';
      const second = await bob.page.evaluate(async () => (await (await fetch('/api/v1/config')).json()).data);
      if (JSON.stringify(canonical(second)) !== JSON.stringify(canonical(otherBefore))) throw Error('personal settings changed another user');
      result.checks.personal_settings_isolated = true;
      // This independent task proves an enabled native time condition, not
      // merely a checkbox or config echo. It never calls Pause to end upload.
      stage = 'bounded-native-seeding-condition';
      const spec = ready.bt_downloads[1];
      if (spec.name!=='bt-paused.bin' || spec.kind!=='magnet') throw Error('unexpected bounded seed fixture');
      const magnet = new URL(spec.url);
      if (magnet.protocol!=='magnet:' || magnet.searchParams.get('tr')!=='http://11.254.91.2:18080/bt/announce' || magnet.searchParams.get('x.pe')!=='11.254.91.2:16881') throw Error('external bounded peer');
      const task = await alice.page.evaluate(async spec => {
        const value=await (await fetch('/api/v1/tasks',{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify({req:{url:spec.url},opts:{name:spec.name}})})).json();
        return value.code===0?value.data:null;
      },spec);
      if (typeof task!=='string') throw Error('bounded task creation');
      const observe = () => alice.page.evaluate(async id => (await (await fetch('/api/v1/tasks/'+id)).json()).data,task);
      await expect.poll(async()=>{const v=await observe();return v?.status==='done' && v.uploading===true && v.progress.downloaded===2097152;},{timeout:45000,intervals:[250]}).toBe(true);
      await expect.poll(async()=>{const v=await observe();return v?.id===task && v.status==='done' && v.uploading===false;},{timeout:20000,intervals:[250]}).toBe(true);
      result.seed_condition_task={id:task,name:spec.name};result.checks.bounded_seed_condition=true;
      // The actual person, not the initial fixture config, selects keep-seeding.
      await alice.page.getByRole('button',{name:'Load my service',exact:true}).click();
      await expect(alice.page.locator('#save')).toBeEnabled();
      await alice.page.locator('#keep').check();
      await alice.page.getByRole('button',{name:'Save settings',exact:true}).click();
      await expect(alice.page.locator('#status')).toContainText('Settings saved and read back');
      await expect(alice.page.locator('#keep')).toBeChecked();
      result.checks.seeding_settings_controls=true;
    }
    for (const [index, spec] of (ready.bt_seeding === true ? ready.bt_downloads.slice(0, 1) : ready.bt_downloads).entries()) {
      if (spec.name !== ['bt-active.bin', 'bt-paused.bin'][index] || spec.kind !== ['torrent', 'magnet'][index] || typeof spec.url !== 'string' || spec.url.length > 32768) throw Error('unexpected BT source');
      if (index === 0) {
        if (!/^data:application\/x-bittorrent;base64,[A-Za-z0-9+/=]+$/.test(spec.url)) throw Error('not a fixed torrent data URI');
      } else {
        const magnet = new URL(spec.url);
        if (magnet.protocol !== 'magnet:' || magnet.searchParams.get('tr') !== 'http://11.254.91.2:18080/bt/announce' || magnet.searchParams.get('x.pe') !== '11.254.91.2:16881' || !/^urn:btih:[a-f0-9]{40}$/.test(magnet.searchParams.get('xt'))) throw Error('external magnet peer');
      }
      const task = await alice.page.evaluate(async spec => {
        const response = await fetch('/api/v1/tasks', {method: 'POST', headers: {'Content-Type': 'application/json'},
          body: JSON.stringify({req: {url: spec.url}, opts: {name: spec.name}})});
        const value = await response.json();
        return response.status === 200 && value.code === 0 && typeof value.data === 'string' ? value.data : null;
      }, spec);
      if (!task) throw Error('BT task creation rejected');
      let state;
      await expect.poll(async () => {
        state = await alice.page.evaluate(async id => (await (await fetch('/api/v1/tasks/' + id)).json()).data, task);
        return ready.bt_seeding === true
          ? state?.protocol === 'bt' && state.status === 'done' && state.uploading === true && state.progress.downloaded === 2097152
          : state?.protocol === 'bt' && state.status === 'running' && state.progress.downloaded === 524288;
      }, {timeout: 75000, intervals: [400, 800]}).toBe(true);
      if (index === 1) {
        const code = await alice.page.evaluate(async id => (await (await fetch('/api/v1/tasks/' + id + '/pause', {method: 'PUT'})).json()).code, task);
        if (code !== 0) throw Error('magnet manual pause rejected');
        await expect.poll(async () => (await alice.page.evaluate(async id => (await (await fetch('/api/v1/tasks/' + id)).json()).data, task))?.status).toBe('pause');
        state = await alice.page.evaluate(async id => (await (await fetch('/api/v1/tasks/' + id)).json()).data, task);
      }
      result.bt_tasks.push({id: task, name: spec.name, kind: spec.kind, downloaded: state.progress.downloaded, status: state.status});
    }
    result.checks[ready.bt_seeding === true ? 'bt_seed_complete' : 'bt_partial_pieces_received'] = true;
    if (ready.bt_seeding === true) {
      await alice.page.getByRole('button',{name:'Load my service',exact:true}).click();
      await expect(alice.page.locator('article').filter({hasText:'bt-active.bin'})).toContainText('stays running even without peers');
    }
  }
  stage = 'logout-request';
  await alice.page.goto(origin+'/_anas/health');
  const logout = await alice.page.evaluate(async () => {
    const session = await (await fetch('/_anas/session')).json();
    const response = await fetch('/oidc/logout', {method: 'POST', headers: {'X-CSRF-Token': session.csrf_token}});
    return {status: response.status, body: await response.json()};
  });
  if (logout.status !== 200 || !logout.body.logout_url.startsWith(issuer)) throw Error('native RP logout not issued');
  // Keep the running UI's 401 handler from navigating the logout tab.
  const logoutPage = await alice.context.newPage();
  current = logoutPage;
  stage = 'native-logout';
  await logoutPage.goto(logout.body.logout_url, {waitUntil: 'domcontentloaded'});
  // LLNG 2.23.4 deliberately requires its own confirmation without an ID
  // token hint. Complete the native form; never put an ID/access token into
  // browser URLs or disable the provider's confirmation to satisfy a test.
  if (new URL(logoutPage.url()).origin === issuer.slice(0, -1)) {
    await expect(logoutPage.locator('form.confirm')).toBeVisible();
    await logoutPage.locator('form.confirm button.positive[type="submit"]').click();
    result.checks.native_logout_confirmation = true;
  }
  await logoutPage.waitForURL(url => url.origin === origin && url.pathname === '/oidc/logout-callback');
  await expect(logoutPage.locator('h1')).toHaveText('Signed out');
  stage = 'post-logout-denial';
  const denied = await logoutPage.evaluate(async () => (await fetch('/api/v1/tasks')).status);
  if (denied !== 401) throw Error('logged-out browser retained access');
  const bobTasks = await users[1].page.evaluate(async () => (await (await fetch('/api/v1/tasks')).json()).data);
  if (!bobTasks.some(task => task.id === users[1].task)) throw Error('logout changed another user');
  // A fresh OIDC request must now require real IAM interaction, rather than
  // silently rebuilding the application session from a surviving IAM cookie.
  await logoutPage.goto(origin + '/oidc/login', {waitUntil: 'domcontentloaded'});
  await expect(logoutPage.locator('input[name="user"]')).toBeVisible();
  if (!logoutPage.url().startsWith(issuer)) throw Error('native IAM session was not removed');
  result.checks.ordinary_logout = true;
  if (!['index.html','main.dart.js','flutter_bootstrap.js'].every(name => assetChecks.has(name))) throw Error('official UI assets not all observed');
  result.checks.official_ui = true;
  result.checks.credential_boundary = failures.length === 0;
  if (failures.length) throw Error(failures[0]);
  result.passed = true;
} catch (error) {
  // Only bounded messages and origin/path diagnostics, never redirect queries,
  // authorization codes, cookies, JWTs, credentials or full browser traces.
  result.boundary_failures = [...new Set(failures)];
  result.api_failures = apiFailures;
  result.error = stage + ': ' + (error.name === 'TimeoutError' ? 'timeout' : 'assertion failed');
  if (current) {
    const url = new URL(current.url()); result.last_page = url.origin + url.pathname;
    result.page_diagnostic = await current.evaluate(() => ({
      title: document.title,
      unavailable: document.body?.textContent?.includes('unavailable'),
      unauthorized: document.body?.textContent?.includes('Unauthorized'),
      forbidden: document.body?.textContent?.includes('Forbidden'),
      flutter: Boolean(document.querySelector('flutter-view,flt-glass-pane'))
    })).catch(() => null);
    await current.screenshot({path: root + '/failure.png'}).catch(() => {});
    if (url.pathname === '/_anas/seeding') {
      result.seeding_control_state = await current.evaluate(() => ({
        status: document.getElementById('status')?.textContent?.slice(0, 300),
        keep_disabled: document.getElementById('keep')?.matches(':disabled'),
        save_disabled: document.getElementById('save')?.matches(':disabled'),
        keep_checked: document.getElementById('keep')?.checked,
        ratio: document.getElementById('ratio')?.value,
        seconds: document.getElementById('seconds')?.value
      })).catch(() => null);
    }
    result.visible_controls = await current.locator('input,textarea,button,[role="button"],[role="textbox"]').evaluateAll(elements => elements.map(e => ({tag:e.tagName,role:e.getAttribute('role'),name:e.getAttribute('name'),label:e.getAttribute('aria-label'),text:(e.tagName === 'BUTTON' || e.getAttribute('role') === 'button') ? e.textContent?.slice(0,60) : undefined}))).catch(() => []);
  }
} finally {
  for (const context of contexts) await context.close();
  await browser.close();
  result.credential_digests = [...credentialDigests];
  writeFileSync(root + '/browser-result.json', JSON.stringify(result, null, 2), {mode: 0o600});
}
console.log(JSON.stringify({passed:result.passed, checks:result.checks, error:result.error}));
if (!result.passed) process.exitCode=1;
