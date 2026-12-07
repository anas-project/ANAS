// TEST_CASES: LLNG-PWD-T-002, LLNG-PWD-T-003, AUTHUX-T-012
import { existsSync, readFileSync, writeFileSync } from 'node:fs';
import { randomBytes } from 'node:crypto';
import { expect, test } from '@playwright/test';

// Credentials belong to disposable users in an isolated Samba domain only.
// Never enable Playwright traces, screenshots or storage-state export here.
const domain = process.env.ANAS_TEST_DOMAIN || 'llngtest.invalid';
const port = process.env.ANAS_TEST_ENTRY_PORT || '18443';
const app = `https://tasks.${domain}:${port}`;
const portal = `https://portal.${domain}:${port}/`;
const mode = process.env.ANAS_TEST_PASSWORD_FLOW;
const languages = ['zh-CN', 'zh-TW', 'en', 'ja', 'ko', 'fr', 'de', 'es'];

function loadCredentials() {
  if (!['reset', 'expired'].includes(mode)) throw new Error('ANAS_TEST_PASSWORD_FLOW must be reset or expired');
  if (!process.env.ANAS_TEST_CREDENTIAL_FILE) throw new Error('isolated credential file is required');
  return JSON.parse(readFileSync(process.env.ANAS_TEST_CREDENTIAL_FILE, 'utf8'))[mode];
}

// AUTHUX-R-005: no password or token may travel in a URL. Every request URL
// (redirect hops included) and every frame URL of the page is recorded and
// checked against the secrets used and the token parameter names.
function watchUrls(page, urls) {
  page.on('request', request => urls.push(request.url()));
  page.on('framenavigated', frame => urls.push(frame.url()));
}

function assertNoSecretInUrls(urls, secrets) {
  const tokenNames = ['access_token', 'id_token', 'refresh_token', 'token', 'password', 'newpassword', 'oldpassword'];
  for (const raw of urls) {
    let decoded = raw;
    try { decoded = decodeURIComponent(raw.replace(/\+/g, ' ')); } catch { /* keep raw */ }
    for (const secret of secrets.filter(Boolean)) {
      expect(raw.includes(secret) || decoded.includes(secret), 'a URL carries a password or token').toBe(false);
    }
    const url = new URL(raw);
    const fragment = new URLSearchParams(url.hash.slice(1));
    for (const name of tokenNames) {
      expect(url.searchParams.has(name) || fragment.has(name), `a URL carries the ${name} parameter`).toBe(false);
    }
  }
}

async function submitLogin(page, user, password) {
  const field = page.locator('input[name="user"]').first();
  await field.fill(user);
  await page.locator('input[name="password"]').first().fill(password);
  await page.locator('form').filter({ has: field }).locator('button[type="submit"],input[type="submit"]').first().click();
}

async function applicationSession(page) {
  return page.evaluate(async () => {
    const token = localStorage.getItem('token');
    if (!token) return { status: 0, username: '' };
    const response = await fetch('/api/v1/user', { headers: { Authorization: `Bearer ${token}` } });
    const body = await response.json().catch(() => ({}));
    return { status: response.status, username: body.username || '' };
  });
}

async function assertNoSession(context) {
  expect((await context.cookies()).some(cookie => cookie.name === 'lemonldap')).toBe(false);
  const storage = await context.storageState();
  expect(storage.origins.some(origin => origin.localStorage.some(item => item.name === 'token'))).toBe(false);
}

// Host-side directory steps on a disposable stack whose browser runs in a container:
// the runner answers <ANAS_TEST_CONTROL_DIR>/<id>.req with <id>.done ("error..." on failure).
// "fixture llng-directory-fixture <action> <user>" locks/disables the run's own test user;
// "pause|unpause samba_dc" makes the directory unreachable for LLNG.
let seq = 0;
async function control(line) {
  const dir = process.env.ANAS_TEST_CONTROL_DIR;
  if (!dir) throw new Error('ANAS_TEST_CONTROL_DIR is required for directory faults');
  const id = `pwd-${Date.now()}-${++seq}`;
  writeFileSync(`${dir}/${id}.req`, line + '\n');
  for (const deadline = Date.now() + 600_000; Date.now() < deadline;) {
    if (existsSync(`${dir}/${id}.done`)) {
      const answer = readFileSync(`${dir}/${id}.done`, 'utf8').trim();
      if (answer.startsWith('error')) throw new Error(`${line.split(' ').slice(0, 3).join(' ')} failed`);
      return answer;
    }
    await new Promise(resolve => setTimeout(resolve, 500));
  }
  throw new Error(`${line.split(' ').slice(0, 3).join(' ')} timed out`);
}

// Start the real Vikunja OIDC request and stop on the LLNG login form.
async function startApplicationLogin(page, seen) {
  page.on('request', request => {
    const url = new URL(request.url());
    if (url.hostname === `auth.${domain}` && url.pathname === '/oauth2/authorize' && !seen.originalState) {
      seen.originalState = url.searchParams.get('state');
    }
    if (url.hostname === `tasks.${domain}` && url.pathname === '/auth/openid/anas' && url.searchParams.has('code')) {
      seen.callbackState = url.searchParams.get('state');
      seen.callbackCount++;
    }
  });
  await page.goto(app);
  const provider = page.locator('a[href*="openid/anas"],a:has-text("ANAS"),button:has-text("ANAS")').first();
  // With a single provider and local login disabled, Vikunja redirects itself.
  await expect.poll(async () => new URL(page.url()).hostname === `auth.${domain}` || await provider.isVisible()).toBe(true);
  if (new URL(page.url()).hostname !== `auth.${domain}`) await provider.click();
  await page.waitForURL(url => url.hostname === `auth.${domain}`);
  await expect(page.locator('input[name="user"]').first()).toBeVisible();
  expect(Boolean(seen.originalState)).toBe(true);
}

test('LLNG password-change form follows the language passed by the portal', async ({ browser }) => {
  test.setTimeout(300_000);
  const credentials = loadCredentials();
  const urls = [];
  const messages = {};
  for (const code of languages) {
    const context = await browser.newContext({ ignoreHTTPSErrors: true });
    try {
      const page = await context.newPage();
      watchUrls(page, urls);
      const authorize = [];
      page.on('request', request => {
        const url = new URL(request.url());
        if (url.hostname === `auth.${domain}` && url.pathname === '/oauth2/authorize') authorize.push(url);
      });
      await page.goto(portal + '?lang=' + encodeURIComponent(code), { waitUntil: 'domcontentloaded' });
      await expect(page.locator('html')).toHaveAttribute('lang', code);
      await page.locator('a.button[href="/login"]').click();
      await expect(page.locator('input[name="password"]').filter({ visible: true })).toHaveCount(1);
      expect(authorize.filter(url => url.searchParams.get('prompt') !== 'none').at(-1)?.searchParams.get('ui_locales')).toBe(code);
      await submitLogin(page, credentials.username, credentials.old);
      await expect(page.locator('input[name="newpassword"]')).toBeVisible();
      const message = page.locator(`[trmsg="${mode === 'reset' ? '25' : '22'}"]`);
      await expect(message).toBeVisible();
      // Same fallback as AUTHUX-T-011: zh-TW -> zh_TW or zh; languages LLNG does not ship -> en.
      const available = await page.evaluate(() => window.availableLanguages || []);
      const want = (code === 'zh-CN' ? ['zh'] : code === 'zh-TW' ? ['zh_TW', 'zh'] : [code]).find(l => available.includes(l)) || 'en';
      await expect.poll(() => page.evaluate(() => window.currentLanguage || '')).toBe(want);
      const blank = await page.locator('[trspan],[trmsg]').filter({ visible: true })
        .evaluateAll(nodes => nodes.filter(node => !node.textContent.trim()).length);
      expect(blank).toBe(0);
      messages[code] = { want, text: (await message.textContent()).trim() };
      // Showing the form gives no session; nothing is changed here.
      await assertNoSession(context);
    } finally {
      await context.close();
    }
  }
  for (const [code, { want, text }] of Object.entries(messages)) {
    if (want !== 'en') expect(text, `${code} form message is not the English text`).not.toBe(messages.en.text);
  }
  const shownLanguages = Object.entries(messages).map(([c, m]) => `${c}->${m.want}`).join(',');
  test.info().annotations.push({ type: 'languages', description: shownLanguages });
  console.log(`languages ${shownLanguages}`);
  assertNoSecretInUrls(urls, [credentials.old, credentials.new]);
});

test('locked, disabled, unknown accounts and a directory outage get no form, session, code or token', async ({ browser }) => {
  test.skip(mode !== 'reset', 'refusal cases use the must-change user with its valid temporary password');
  test.setTimeout(600_000);
  const credentials = loadCredentials();
  const unknown = { username: 'nouser' + randomBytes(6).toString('hex'), password: 'U9!r' + randomBytes(18).toString('base64url') };
  const urls = [];
  const outcomes = [];
  // Each case submits a password that would otherwise open the change form
  // (the must-change user's valid temporary password), so only the refusal differs.
  const cases = [
    { name: 'locked', user: credentials.username, password: credentials.old,
      before: async () => expect(JSON.parse(await control(`fixture llng-directory-fixture locked ${credentials.username}`)).flags & 0x10).toBe(0x10),
      after: () => control(`fixture llng-directory-fixture unlocked ${credentials.username}`) },
    { name: 'disabled', user: credentials.username, password: credentials.old,
      before: () => control(`fixture llng-directory-fixture disable ${credentials.username}`),
      after: () => control(`fixture llng-directory-fixture enable ${credentials.username}`) },
    { name: 'nonexistent', user: unknown.username, password: unknown.password },
    { name: 'directory-unreachable', user: credentials.username, password: credentials.old,
      before: () => control('pause samba_dc'), after: () => control('unpause samba_dc') },
  ];
  for (const item of cases) {
    const context = await browser.newContext({ ignoreHTTPSErrors: true });
    const seen = { originalState: null, callbackState: null, callbackCount: 0 };
    let restored = !item.after;
    try {
      const page = await context.newPage();
      watchUrls(page, urls);
      await startApplicationLogin(page, seen);
      if (item.before) await item.before();
      await submitLogin(page, item.user, item.password);
      await page.waitForLoadState('domcontentloaded', { timeout: 180_000 });
      // LLNG answers on its own page; the error and login form stay, no change form appears.
      await expect.poll(() => new URL(page.url()).hostname, { timeout: 180_000 }).toBe(`auth.${domain}`);
      await expect(page.locator('[trmsg]').filter({ visible: true }).first()).toBeVisible({ timeout: 180_000 });
      const shown = await page.locator('[trmsg]').filter({ visible: true }).first().getAttribute('trmsg');
      if (item.after) { await item.after(); restored = true; }
      // Let any late redirect happen before the checks. Soft assertions report every case.
      await page.waitForTimeout(2_000);
      const form = await page.locator('input[name="newpassword"]').count();
      expect.soft(form, `${item.name}: no password-change form`).toBe(0);
      expect.soft(seen.callbackCount, `${item.name}: no authorization code`).toBe(0);
      expect.soft((await context.cookies()).some(cookie => cookie.name === 'lemonldap'), `${item.name}: no SSO session`).toBe(false);
      const storage = await context.storageState();
      expect.soft(storage.origins.some(origin => origin.localStorage.some(entry => entry.name === 'token')), `${item.name}: no application token`).toBe(false);
      outcomes.push(`${item.name}:trmsg=${shown}:form=${form}`);
    } finally {
      if (!restored) await item.after();
      await context.close();
    }
  }
  test.info().annotations.push({ type: 'refusals', description: outcomes.join(',') });
  console.log(`refusals ${outcomes.join(',')}`);
  assertNoSecretInUrls(urls, [credentials.old, credentials.new, unknown.password]);
});

test('Samba password change preserves the original Vikunja OIDC transaction', async ({ page, context }) => {
  const credentials = loadCredentials();
  const urls = [];
  watchUrls(page, urls);
  const seen = { originalState: null, callbackState: null, callbackCount: 0 };
  await startApplicationLogin(page, seen);

  // An incorrect current password must not open the password-change form.
  await submitLogin(page, credentials.username, credentials.old + '-incorrect');
  await expect(page.locator('[trmsg="5"]')).toBeVisible();
  await expect(page.locator('input[name="password"]')).toBeVisible();
  await expect(page.locator('input[name="newpassword"]')).toHaveCount(0);
  await assertNoSession(context);

  await submitLogin(page, credentials.username, credentials.old);
  await expect(page.locator('input[name="newpassword"]')).toBeVisible();
  await expect(page.locator(`[trmsg="${mode === 'reset' ? '25' : '22'}"]`)).toBeVisible();
  await assertNoSession(context);
  const newPassword = page.locator('input[name="newpassword"]');
  await newPassword.fill(credentials.new);
  await page.locator('input[name="confirmpassword"]').fill(credentials.new);
  await page.locator('form').filter({ has: newPassword }).locator('button[type="submit"],input[type="submit"]').first().click();
  await expect(page.locator('[trmsg="35"]')).toBeVisible();
  await assertNoSession(context);

  // Upstream deliberately requires a new authentication after changing a
  // password. Continue the displayed form, without restarting app login.
  await submitLogin(page, credentials.username, credentials.new);
  await page.waitForURL(url => url.hostname === `tasks.${domain}`);
  await expect.poll(() => applicationSession(page)).toEqual({ status: 200, username: credentials.username });
  expect(seen.callbackCount).toBe(1);
  expect(seen.callbackState === seen.originalState).toBe(true);
  const token = await page.evaluate(() => localStorage.getItem('token'));
  assertNoSecretInUrls(urls, [credentials.old, credentials.old + '-incorrect', credentials.new, token]);
});
