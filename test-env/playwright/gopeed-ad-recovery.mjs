// TEST_CASES: GPD-T-012, GPD-T-015, GPD-T-016
import { chromium, expect } from '@playwright/test';
import { createHash } from 'node:crypto';
import { readFileSync, writeFileSync, renameSync, existsSync } from 'node:fs';
import { resolve } from 'node:path';
import { fileURLToPath } from 'node:url';

// These fixed files are transported by the owner of one disposable guest.
// There is no test HTTP control endpoint, credential export or arbitrary URL.
const root = process.env.ANAS_AD_RECOVERY_EVIDENCE;
if (!root || !['anas-gopeed-ad-recovery-', 'anas-gopeed-recovery-ui-', 'anas-gopeed-bt-recovery-'].some(prefix => resolve(root).includes(prefix))) throw Error('explicit recovery fixture required');
const ready = JSON.parse(readFileSync(root + '/ready.json', 'utf8'));
const schema = 'anas-isolated-ad-recovery/v1';
const origin = 'https://127.0.0.1:18445', issuer = 'https://127.0.0.1:18444/';
if (ready.schema !== schema || ready.phase !== 'ready' || ready.origin !== origin || ready.issuer !== issuer ||
    !/^[A-Za-z0-9+/]{43}=$/.test(ready.spki) || JSON.stringify(ready.people) !== '["alice","bob"]' ||
    !Array.isArray(ready.tasks) || ready.tasks.length !== 2) throw Error('invalid recovery authority');
for (const [index, task] of ready.tasks.entries()) {
  if (task.person !== ready.people[index] || typeof task.id !== 'string' || !/^[A-Za-z0-9_-]{1,128}$/.test(task.id) ||
      task.name !== ['admission.bin', 'bob-ui.bin'][index]) throw Error('invalid original task witness');
}
if (!Array.isArray(ready.partial_tasks) || ready.partial_tasks.length !== 2) throw Error('partial task witnesses absent');
const bt = ready.transfer_kind === 'bt';
for (const [index, task] of ready.partial_tasks.entries()) {
  if (!/^[A-Za-z0-9_-]{1,128}$/.test(task.id) || task.name !== (bt ? ['bt-active.bin', 'bt-paused.bin'] : ['partial-active.bin', 'partial-paused.bin'])[index] ||
      !Number.isSafeInteger(task.downloaded) || task.downloaded < 65536 || task.downloaded >= 2097152 ||
      task.status !== ['running', 'pause'][index]) throw Error('not an original incomplete task');
  if (bt && (task.downloaded !== 524288 || task.kind !== ['torrent', 'magnet'][index])) throw Error('not verified partial BT tasks');
}
const checks = {};
let reply = 'ad-recovery-resumed', phase = 'resumed', stage = 'fresh-login';
const contexts = [];
const failures = [];
const scriptHash = createHash('sha256').update(readFileSync(fileURLToPath(import.meta.url))).digest('hex');
const publish = (name, value) => {
  const path = root + '/' + name;
  writeFileSync(path + '.pending', JSON.stringify(value, null, 2), {mode: 0o600});
  renameSync(path + '.pending', path + '.json');
};
const checkpoint = () => publish(reply, {schema, phase, passed: true, checks, script_sha256: scriptHash});
async function signal(name, wanted) {
  const deadline = Date.now() + 180_000;
  while (!existsSync(root + '/' + name + '.json')) {
    if (Date.now() > deadline) throw Error('owner checkpoint deadline');
    await new Promise(resolve => setTimeout(resolve, 150));
  }
  const value = JSON.parse(readFileSync(root + '/' + name + '.json', 'utf8'));
  if (value.schema !== schema || value.phase !== wanted) throw Error('wrong owner checkpoint');
}
const browser = await chromium.launch({channel: 'chrome', headless: true, args: ['--ignore-certificate-errors-spki-list=' + ready.spki]});
let current;
async function login(person) {
  const context = await browser.newContext({locale: 'en-US', viewport: {width: 1280, height: 900}});
  contexts.push(context);
  await context.route('**/*', route => {
    const url = new URL(route.request().url());
    return [origin, issuer.slice(0, -1)].includes(url.origin) ? route.continue() : route.abort();
  });
  const page = await context.newPage(); current = page;
  page.setDefaultTimeout(35_000); page.setDefaultNavigationTimeout(90_000);
  page.on('request', request => {
    if (new URL(request.url()).origin !== origin) return;
    const text = JSON.stringify(request.headers()) + (request.postData() ?? '');
    if (text.includes('a'.repeat(64)) || text.includes('b'.repeat(64))) failures.push('backend credential');
  });
  await page.goto(origin + '/oidc/login?reauth=1', {waitUntil: 'domcontentloaded'});
  await expect(page.locator('input[name="user"]')).toBeVisible();
  if (!page.url().startsWith(issuer)) throw Error('not the real directory login');
  await page.locator('input[name="user"]').fill(person);
  await page.locator('input[name="password"]').fill('Only-Disposable-Fixture-2026!');
  await page.locator('form').filter({has: page.locator('input[name="user"]')}).locator('[type="submit"]').first().click();
  await page.waitForURL(url => url.origin === origin && url.pathname === '/');
  return page;
}
async function ownTask(page, index) {
  const value = await page.evaluate(async () => {
    const response = await fetch('/api/v1/tasks');
    return {status: response.status, body: await response.json()};
  });
  const wanted = ready.tasks[index];
  if (value.status !== 200 || value.body.code !== 0 || !Array.isArray(value.body.data) ||
      !value.body.data.some(task => task.id === wanted.id && task.status === 'done')) throw Error('original task not restored');
}
try {
  const users = [];
  for (const person of ready.people) {
    const page = await login(person);
    stage = 'explicit-resume';
    await expect(page.getByRole('heading', {name: 'Resume your downloads', exact: true})).toBeVisible();
    await expect(page.getByRole('button', {name: 'Confirm recovery', exact: true})).toBeEnabled();
    await expect(page.getByRole('link', {name: 'Open Gopeed', exact: true})).toBeHidden();
    await page.getByRole('button', {name: 'Check again', exact: true}).click();
    const outcome = await page.evaluate(async () => {
      const session = await (await fetch('/_anas/session')).json();
      const denied = await fetch('/api/v1/tasks');
      const wrong = await fetch('/_anas/resume', {method: 'POST', headers: {'X-CSRF-Token': 'wrong'}});
      const still = await (await fetch('/_anas/session')).json();
      return {required: session.resume_required, pending: session.stop_pending, denied: denied.status,
        wrong: wrong.status, still: still.resume_required};
    });
    if (!outcome.required || outcome.pending || outcome.denied !== 403 || outcome.wrong !== 403 || !outcome.still) throw Error('explicit recovery boundary');
    const confirmation = page.waitForResponse(response => response.url() === origin + '/_anas/resume' && response.request().method() === 'POST');
    await page.getByRole('button', {name: 'Confirm recovery', exact: true}).click();
    if ((await confirmation).status() !== 204) throw Error('visible confirmation not accepted');
    await expect(page.getByRole('link', {name: 'Open Gopeed', exact: true})).toBeVisible();
    if ((await page.evaluate(async () => (await (await fetch('/_anas/session')).json()))).resume_required) throw Error('resume not confirmed');
    await page.screenshot({path: root + '/' + person + '-recovery-confirmed.png'});
    users.push(page);
  }
  checks.fresh_directory_login = true; checks.explicit_resume = true; checks.csrf_enforced = true; checks.visible_recovery_page = true;
  // Do not fetch an engine API until the guest independently observes both
  // containers still stopped after login and the explicit resume POST.
  checkpoint();
  stage = 'wake-after-resume'; reply = 'ad-recovery-woke'; phase = 'woke';
  await signal('ad-recovery-wake', 'wake');
  for (let i = 0; i < users.length; i++) {
    await users[i].getByRole('link', {name: 'Open Gopeed', exact: true}).click();
    await users[i].locator('flutter-view, flt-glass-pane').first().waitFor({timeout: 70000});
    await ownTask(users[i], i);
  }
  stage = bt ? 'unfinished-bt-recovery' : 'unfinished-http-recovery';
  const taskState = id => users[0].evaluate(async id => (await (await fetch('/api/v1/tasks/' + id)).json()).data, id);
  const active = ready.partial_tasks[0], paused = ready.partial_tasks[1];
  const activeBefore = await taskState(active.id), pausedBefore = await taskState(paused.id);
  if (!activeBefore || !pausedBefore || activeBefore.status !== 'pause' || pausedBefore.status !== 'pause' ||
      activeBefore.progress.downloaded < active.downloaded || pausedBefore.progress.downloaded !== paused.downloaded) throw Error('partial task state or manual pause lost');
  // Fixed upstream restores interrupted tasks as paused. Explicitly continue
  // only the formerly active task through the existing authenticated API.
  const continued = await users[0].evaluate(async id => (await (await fetch('/api/v1/tasks/' + id + '/continue', {method: 'PUT'})).json()).code, active.id);
  if (continued !== 0) throw Error('partial continuation rejected');
  await expect.poll(async () => (await taskState(active.id))?.status, {timeout: 65000, intervals: [300, 700, 1500]}).toBe('done');
  const pausedAfter = await taskState(paused.id);
  if (pausedAfter?.status !== 'pause' || pausedAfter.progress.downloaded !== pausedBefore.progress.downloaded) throw Error('manual pause resumed without user action');
  checks.original_partial_task_completed = true; checks.manual_pause_preserved = true;
  if (bt) checks.torrent_task_completed = true;
  checks.original_tasks_restored = true; checkpoint();

  if (bt) {
    // Do not continue the magnet until the guest independently verifies the
    // paused file's original inode and unchanged bytes after the first wake.
    reply = 'bt-recovery-paused-result'; phase = 'bt-paused-complete'; stage = 'explicit-magnet-continue';
    await signal('bt-recovery-continue-paused', 'bt-continue-paused');
    const stillPaused = await taskState(paused.id);
    if (stillPaused?.status !== 'pause' || stillPaused.progress.downloaded !== paused.downloaded) throw Error('manual pause silently resumed');
    const response = await users[0].evaluate(async id => (await (await fetch('/api/v1/tasks/' + id + '/continue', {method: 'PUT'})).json()).code, paused.id);
    if (response !== 0) throw Error('explicit magnet continuation rejected');
    await expect.poll(async () => (await taskState(paused.id))?.status, {timeout: 65000, intervals: [300, 700, 1500]}).toBe('done');
    checks.magnet_completed_after_explicit_continue = true; checkpoint();
  }

  // The guest has now captured a real failed notification and restarted the
  // native listener. Reauthenticate in a NEW context, retaining the previous
  // Alice cookie in users[0] to check its later invalidation independently.
  stage = 'new-authentication-during-retry'; reply = 'ad-recovery-reauthenticated'; phase = 'reauthenticated';
  await signal('ad-recovery-reauth', 'reauth');
  const renewed = await login('alice');
  // Keep the original cookie away from the shell's automatic 401 sign-in.
  // Check it before releasing the delayed notification and again afterwards.
  stage = 'original-session-before-delivery';
  const original = await users[0].goto(origin + '/_anas/session', {waitUntil: 'domcontentloaded'});
  if (original?.status() !== 200 || original.url() !== origin + '/_anas/session') throw Error('original session unavailable');
  await ownTask(users[0], 0);
  await renewed.goto(origin + '/_anas/session', {waitUntil: 'domcontentloaded'});
  const currentState = await renewed.evaluate(async () => (await (await fetch('/_anas/session')).json()));
  if (currentState.resume_required || currentState.stop_pending) throw Error('unexpected fresh-session latch');
  await ownTask(renewed, 0);
  checks.new_authorization_during_outage = true; checkpoint();

  stage = 'delayed-native-notification'; reply = 'ad-recovery-result'; phase = 'complete';
  await signal('ad-recovery-delivered', 'delivered');
  stage = 'old-session-denial';
  const previousDenied = await users[0].evaluate(async () => (await fetch('/api/v1/tasks')).status);
  if (previousDenied !== 401) throw Error('old session survived its policy boundary');
  stage = 'renewed-session-task';
  await ownTask(renewed, 0);
  stage = 'other-session-task';
  await ownTask(users[1], 1);
  stage = 'renewed-session-state';
  const finalState = await renewed.evaluate(async () => (await (await fetch('/_anas/session')).json()));
  if (finalState.resume_required || finalState.stop_pending || failures.length) throw Error('late notification affected new authority');
  checks.old_session_denied = true; checks.new_session_and_other_user_preserved = true; checks.credential_boundary = true;
  checkpoint();
  console.log(JSON.stringify({passed: true, checks}));
} catch (error) {
  const failure = {schema, phase, passed: false, checks, script_sha256: scriptHash,
    error: stage + ': ' + (error.name === 'TimeoutError' ? 'timeout' : 'assertion failed')};
  if (current) {
    const url = new URL(current.url()); failure.last_page = url.origin + url.pathname;
    await current.screenshot({path: root + '/recovery-failure.png'}).catch(() => {});
  }
  publish(reply, failure);
  console.log(JSON.stringify({passed: false, checks, error: failure.error}));
  process.exitCode = 1;
} finally {
  for (const context of contexts) await context.close();
  await browser.close();
}
