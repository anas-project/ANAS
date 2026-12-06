// LOGOUT-R-021 / LOGOUT-R-022: LLNG × Forgejo OIDC logout in both directions on a disposable test stack.
// R-021: /user/logout ends the Forgejo session first, then RP-initiated logout ends the LLNG session with a
// one-time state; the old cookies cannot silently come back; an independent session stays; an IAM outage
// still signs out locally without a completion page.
// R-022: an LLNG-ended session stays rejected across a Forgejo restart; losing the directory admin group
// ends the existing session and the next sign-in is no longer a site admin.
// Input (0600 JSON, ANAS_FORGEJO_LOGOUT_INPUT): {git, iam, user:{username,password}, admin:{username,password},
// admin_group}. Control requests go through ANAS_TEST_CONTROL_DIR (pause/unpause/restart <container>,
// removemembers <group> <user>). Reports carry no cookies, tokens, codes or state values.
import {readFile, writeFile} from 'node:fs/promises';
import {existsSync, readFileSync, writeFileSync} from 'node:fs';
import assert from 'node:assert/strict';
import {chromium, request as httpRequest} from '@playwright/test';

const cfg = JSON.parse(await readFile(process.env.ANAS_FORGEJO_LOGOUT_INPUT, 'utf8'));
const git = new URL(cfg.git), iam = new URL(cfg.iam);
const domain = process.env.ANAS_TEST_DOMAIN || 'llngtest.invalid';
for (const u of [git, iam]) assert.ok(u.hostname.endsWith('.' + domain), 'only the fake test domain is allowed');
const out = process.env.ANAS_FORGEJO_LOGOUT_REPORT, control = process.env.ANAS_TEST_CONTROL_DIR;
const only = new Set((process.env.ANAS_FORGEJO_LOGOUT_ONLY || 'rp,outage,restart,admin').split(','));
const report = {passed: false, checks: [], observed: {}};
const secrets = [cfg.user.password, cfg.admin?.password].filter(Boolean);
const flush = () => writeFileSync(out, JSON.stringify(report, null, 2) + '\n', {mode: 0o600});
const record = (name, value) => { report.checks.push(value === undefined ? {name, passed: true} : {name, value, passed: true}); flush(); };
const browser = await chromium.launch({headless: true, args: [`--host-resolver-rules=MAP *.${domain} ${process.env.ANAS_TEST_ENTRY_IP || '127.0.0.1'}`, '--no-proxy-server']});
const contexts = [];
let seq = 0;

async function ctl(line, timeout = 360000) {
  const id = `${Date.now()}-${++seq}`;
  writeFileSync(`${control}/${id}.req`, line + '\n');
  const deadline = Date.now() + timeout;
  while (Date.now() < deadline) {
    if (existsSync(`${control}/${id}.done`)) {
      const answer = readFileSync(`${control}/${id}.done`, 'utf8');
      assert.ok(!answer.startsWith('error'), `control ${line.split(' ')[0]} failed: ${answer}`);
      return answer;
    }
    await new Promise(r => setTimeout(r, 500));
  }
  throw new Error('control timeout: ' + line.split(' ')[0]);
}

async function context() {
  const c = await browser.newContext({ignoreHTTPSErrors: true}); contexts.push(c);
  const page = await c.newPage(); page.setDefaultNavigationTimeout(90000); page.setDefaultTimeout(60000);
  return {c, page};
}

async function signIn(page, who) {
  await page.goto(git.origin + '/user/oauth2/anas', {waitUntil: 'domcontentloaded'});
  await page.waitForURL(u => u.hostname === iam.hostname || u.hostname === git.hostname);
  if (new URL(page.url()).hostname === iam.hostname) {
    const user = page.locator('input[name=user]').filter({visible: true}).first();
    await user.fill(who.username);
    const password = page.locator('input[type=password]').filter({visible: true}).first();
    await password.fill(who.password);
    await page.locator('form').filter({has: password}).first().locator('[type=submit]').first().click();
  }
  await page.waitForURL(u => u.hostname === git.hostname && !u.pathname.includes('/user/oauth2/'), {timeout: 90000})
    .catch(e => { const u = new URL(page.url()); throw new Error(`sign-in stopped at ${u.hostname.split('.')[0]}${u.pathname}: ${e.message.split('\n')[0]}`); });
  assert.equal(await settingsStatus(page.context()), 200, 'Forgejo session after sign-in');
}

// 200 when the cookies hold a signed-in Forgejo session; otherwise the redirect target class.
async function settingsStatus(source, cookies) {
  const api = await httpRequest.newContext({ignoreHTTPSErrors: true, storageState: {cookies: cookies || (await source.cookies(git.origin)), origins: []}});
  try {
    const r = await api.get(git.origin + '/user/settings', {maxRedirects: 0, headers: {Accept: 'text/html'}});
    if (r.status() === 200) return 200;
    const loc = r.headers()['location'] || '';
    return loc.includes('/user/login') ? 'login' : r.status();
  } finally { await api.dispose(); }
}

async function adminStatus(c) {
  const api = await httpRequest.newContext({ignoreHTTPSErrors: true, storageState: {cookies: await c.cookies(git.origin), origins: []}});
  try { return (await api.get(git.origin + '/admin', {maxRedirects: 0})).status(); } finally { await api.dispose(); }
}

async function iamSignedIn(cookies) {
  const c = await browser.newContext({ignoreHTTPSErrors: true}); contexts.push(c);
  if (cookies.length) await c.addCookies(cookies);
  const page = await c.newPage();
  await page.goto(iam.origin + '/', {waitUntil: 'domcontentloaded'});
  const form = await page.locator('input[type=password]').filter({visible: true}).count();
  await c.close();
  return form === 0;
}

const llngCookies = async c => (await c.cookies(iam.origin)).filter(x => x.name === 'lemonldap');

// Forgejo's own sign-out control, as a user triggers it.
async function clickSignOut(page) {
  await page.goto(git.origin + '/', {waitUntil: 'domcontentloaded'});
  // Forgejo 17: the user menu's button submits the hidden POST form #logout-user-action.
  const item = page.locator('button[form="logout-user-action"], [data-url$="/user/logout"], a[href$="/user/logout"]').first();
  await item.waitFor({state: 'attached'});
  await item.evaluate(el => el.click());
}

try {
  if (only.has('rp')) {
    // A1 and A2 are separate browsers: separate LLNG and Forgejo sessions for the same user.
    const a1 = await context(), a2 = await context();
    await signIn(a1.page, cfg.user); await signIn(a2.page, cfg.user);
    record('two independent browser sessions signed in to Forgejo through LLNG');
    const oldForgejo = await a1.c.cookies(git.origin), oldLlng = await llngCookies(a1.c);
    assert.ok(oldLlng.length === 1, 'LLNG session cookie present');
    let endSession = null, localFirst = null, callback = null, confirmPage = false;
    // Hold Forgejo's own sign-out response: before the browser can reach the IAM, the old
    // Forgejo session must already be gone. (Redirect hops themselves cannot be intercepted.)
    await a1.page.route(u => u.hostname === git.hostname && u.pathname === '/user/logout', async route => {
      const response = await route.fetch({maxRedirects: 0});
      const location = response.headers()['location'] || '';
      if (!endSession && location) {
        endSession = new URL(location, git.origin);
        localFirst = await settingsStatus(null, oldForgejo);
      }
      await route.fulfill({response});
    });
    a1.page.on('response', r => {
      const u = new URL(r.url());
      if (u.hostname === git.hostname && u.pathname === '/user/oauth2/anas/logout-callback') callback = {status: r.status(), location: r.headers()['location'] || '', state: u.searchParams.get('state')};
    });
    await clickSignOut(a1.page);
    // LLNG may ask to confirm the sign-out; accept it as a user would. Without a
    // confirmation page the whole chain returns to Forgejo at once.
    for (let i = 0; i < 60 && !callback; i++) {
      if (new URL(a1.page.url()).hostname === iam.hostname) {
        const confirm = a1.page.locator('form [type=submit], #confirm, button.positive').filter({visible: true}).first();
        if (await confirm.count().catch(() => 0)) { confirmPage = true; await confirm.click().catch(() => {}); }
      }
      await a1.page.waitForTimeout(500);
    }
    await a1.page.waitForLoadState('domcontentloaded');
    assert.ok(endSession && endSession.hostname === iam.hostname, 'Forgejo sent the browser to the LLNG end-session endpoint');
    for (const p of ['id_token_hint', 'client_id', 'post_logout_redirect_uri', 'state']) assert.ok(endSession.searchParams.get(p), 'end-session carries ' + p);
    const postLogout = new URL(endSession.searchParams.get('post_logout_redirect_uri'));
    report.observed.post_logout_redirect_uri = postLogout.origin.replace(git.hostname, 'git.<domain>') + postLogout.pathname;
    report.observed.confirm_page = confirmPage;
    assert.equal(localFirst, 'login', 'Forgejo session already ended when the IAM request starts');
    record('Forgejo ends its own session before redirecting to LLNG end-session with id_token_hint, client_id, post_logout_redirect_uri and state');
    assert.ok(callback, 'LLNG returned to the Forgejo logout callback');
    assert.equal(callback.status, 303); assert.equal(callback.state, endSession.searchParams.get('state'));
    assert.equal(new URL(a1.page.url()).origin, git.origin);
    assert.equal((await a1.c.cookies(git.origin)).filter(x => x.name === 'anas_oidc_logout_state').length, 0);
    record('LLNG returns once to the registered callback with the same state; Forgejo accepts it and drops the state cookie');
    assert.equal(await iamSignedIn(oldLlng), false, 'old LLNG cookie no longer opens a session');
    assert.equal(await settingsStatus(null, oldForgejo), 'login');
    record('central LLNG session ended and the old Forgejo cookie is rejected');
    await a1.page.goto(git.origin + '/user/oauth2/anas', {waitUntil: 'domcontentloaded'});
    await a1.page.waitForURL(u => u.hostname === iam.hostname);
    assert.equal(await a1.page.locator('input[type=password]').filter({visible: true}).count(), 1);
    record('starting Forgejo sign-in again asks for credentials instead of silently restoring the session');
    for (const [name, cookieState] of [['replayed', callback.state], ['forged', 'x'.repeat(43)]]) {
      const r = await a1.page.request.get(git.origin + '/user/oauth2/anas/logout-callback?state=' + encodeURIComponent(cookieState), {maxRedirects: 0});
      assert.equal(r.status(), 400, name + ' state');
    }
    record('a replayed or forged logout state is refused with 400');
    assert.equal(await settingsStatus(a2.c), 200); assert.equal(await iamSignedIn(await llngCookies(a2.c)), true);
    record('the independent browser keeps both its Forgejo and LLNG sessions');
  }

  if (only.has('outage')) {
    const b = await context();
    await signIn(b.page, cfg.user);
    const old = await b.c.cookies(git.origin);
    let reachedCallback = false;
    b.page.on('request', r => { if (new URL(r.url()).pathname.endsWith('/logout-callback')) reachedCallback = true; });
    await ctl('pause llng');
    try {
      await clickSignOut(b.page).catch(() => {});
      // The browser either goes home (no endpoint) or waits on the paused IAM; neither may report completion.
      await b.page.waitForTimeout(15000);
      assert.equal(await settingsStatus(null, old), 'login', 'local sign-out with IAM down');
      assert.equal(reachedCallback, false);
      report.observed.outage_url_host = new URL(b.page.url()).hostname === iam.hostname ? 'iam' : 'git';
    } finally { await ctl('unpause llng'); }
    record('with LLNG paused, /user/logout still ends the Forgejo session and no completion callback is reached');
  }

  if (only.has('restart')) {
    const r1 = await context(), r2 = await context();
    await signIn(r1.page, cfg.user); await signIn(r2.page, cfg.user);
    const old = await r1.c.cookies(git.origin);
    // LLNG-side sign-out: the back-channel notice ends only this browser's Forgejo session.
    await r1.page.goto(iam.origin + '/?logout=1', {waitUntil: 'domcontentloaded'});
    const confirm = r1.page.locator('form [type=submit]').filter({visible: true}).first();
    if (await confirm.count() && new URL(r1.page.url()).searchParams.has('logout')) await confirm.click().catch(() => {});
    let status;
    for (let i = 0; i < 30 && (status = await settingsStatus(null, old)) === 200; i++) await r1.page.waitForTimeout(1000);
    assert.equal(status, 'login', 'back-channel ended the Forgejo session');
    assert.equal(await settingsStatus(r2.c), 200);
    record('LLNG logout ends the matching Forgejo session by sid and keeps the other session');
    await ctl('restart forgejo', 600000);
    assert.equal(await settingsStatus(null, old), 'login');
    assert.equal(await settingsStatus(r2.c), 200);
    record('after a Forgejo restart the ended session stays rejected and the other session still works');
  }

  if (only.has('admin')) {
    const m = await context();
    await signIn(m.page, cfg.admin);
    assert.equal(await adminStatus(m.c), 200, 'directory admin is a Forgejo site admin');
    const old = await m.c.cookies(git.origin);
    await ctl(`removemembers ${cfg.admin_group} ${cfg.admin.username}`);
    let status, waited = 0;
    for (; waited < 420 && (status = await settingsStatus(null, old)) === 200; waited += 5) await m.page.waitForTimeout(5000);
    assert.equal(status, 'login', 'admin-role loss ends the existing Forgejo session');
    report.observed.admin_loss_seconds = waited;
    record('removing the directory admin group ends the existing Forgejo session', waited);
    const n = await context();
    await signIn(n.page, cfg.admin);
    assert.notEqual(await adminStatus(n.c), 200, 'site admin removed on next sign-in');
    record('the next sign-in is no longer a Forgejo site admin');
  }
  report.passed = true;
} catch (error) {
  let message = String(error?.stack || error);
  for (const s of secrets) message = message.split(s).join('[redacted]');
  report.error = message.replace(/^.*\b(?:cookie|set-cookie|authorization|x-api-key):.*$/gim, '[header redacted]').replace(/([?&](?:code|state|id_token_hint|token)=)[^&\s]+/g, '$1[redacted]').slice(0, 3000);
} finally {
  for (const c of contexts) await c.close().catch(() => {});
  await browser.close();
  await writeFile(out, JSON.stringify(report, null, 2) + '\n', {mode: 0o600});
}
if (!report.passed) process.exitCode = 1;
