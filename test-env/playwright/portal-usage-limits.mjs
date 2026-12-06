// TEST_CASES: FILEACCESS-T-036
// Portal usage limits against a real installed workspace: Core (anasd + hostd),
// samba_dc, samba_fs on Btrfs, LLNG and the user portal, driven through the
// real LLNG sign-in. Runs only inside the disposable portal VM; the host
// checks (Btrfs qgroups, SMB writes) go through the helper given in
// PORTAL_QUOTA_HOST, which runs fixed commands as root in that VM.
//
//   PORTAL_QUOTA_FIXTURE=<private json> node portal-usage-limits.mjs
//
// The fixture file (0600) holds the portal origin, the two accounts and their
// passwords, and the evidence directory. Nothing secret is written to the report.
import { chromium } from 'playwright-core';
import { execFileSync } from 'node:child_process';
import { readFileSync, statSync, writeFileSync } from 'node:fs';

const fixturePath = process.env.PORTAL_QUOTA_FIXTURE;
if (!fixturePath || (statSync(fixturePath).mode & 0o077) !== 0) throw new Error('private fixture required');
const fixture = JSON.parse(readFileSync(fixturePath, 'utf8'));
const { portal, admin, user, evidence, resolve, spki } = fixture;
const report = { case: 'FILEACCESS-T-036', checks: [], stage: 'start' };
const GiB = 2 ** 30;
// The portal shows sizes in 1024 units with one decimal, e.g. "160 MB".
function shownMiB(text) {
  const m = /^([0-9.,]+) (KB|MB|GB)$/.exec(text);
  return m ? Number(m[1].replace(',', '')) * { KB: 1 / 1024, MB: 1, GB: 1024 }[m[2]] : NaN;
}

function check(requirement, name, ok, detail) {
  report.checks.push({ requirement, name, ok: Boolean(ok), ...(detail === undefined ? {} : { detail }) });
  if (!ok) throw new Error(`check failed: ${name}${detail === undefined ? '' : ' ' + JSON.stringify(detail)}`);
}
// Fixed host operations in the VM: no shell text comes from the page.
function host(...args) {
  return execFileSync(fixture.host, args, { encoding: 'utf8', timeout: 120000 }).trim();
}
function hostJSON(...args) { return JSON.parse(host(...args)); }

async function api(page, path, body) {
  return page.evaluate(async ([path, body]) => {
    const init = { headers: { accept: 'application/json' } };
    if (body !== undefined) {
      const me = await fetch('/api/me').then(r => r.json());
      init.method = 'POST';
      init.headers['content-type'] = 'application/json';
      init.headers['x-csrf-token'] = me.csrf;
      init.body = JSON.stringify(body);
    }
    const r = await fetch(path, init);
    let data = null;
    try { data = await r.json(); } catch {}
    return { status: r.status, data };
  }, [path, body]);
}

async function login(browser, who) {
  const context = await browser.newContext({ locale: 'en-US' });
  const page = await context.newPage();
  await page.goto(portal, { waitUntil: 'domcontentloaded', timeout: 60000 });
  await page.getByRole('link', { name: 'Sign in', exact: true }).click();
  const name = page.locator('input[name="user"]').first();
  await name.fill(who.username, { timeout: 60000 });
  await page.locator('input[name="password"]').first().fill(who.password);
  await page.locator('form').filter({ has: name }).locator('[type="submit"]').first().click({ noWaitAfter: true });
  await page.waitForURL(u => u.origin === new URL(portal).origin && u.pathname === '/', { waitUntil: 'domcontentloaded', timeout: 60000 });
  const me = await api(page, '/api/me');
  if (me.status !== 200) throw new Error('portal login failed for ' + who.username);
  return { context, page, me: me.data };
}

// The storage card whose heading is exactly title.
function card(page, title) {
  return page.locator('section.card').filter({ has: page.getByRole('heading', { name: title, exact: true }) });
}
async function stat(section, label) {
  const x = section.locator('.stat').filter({ has: section.page().getByText(label, { exact: true }) });
  return (await x.locator('strong').textContent()).trim();
}
async function waitStat(section, label, expected, timeout = 30000) {
  await section.locator('.stat').filter({ has: section.page().getByText(label, { exact: true }) }).locator('strong').filter({ hasText: expected }).waitFor({ timeout });
}

// Click a switch button and return the portal's answer, so a refusal is
// reported with its code instead of as a timeout.
async function toggle(page, section, name) {
  const answer = page.waitForResponse(r => r.request().method() === 'POST' && new URL(r.url()).pathname === '/api/storage/quota', { timeout: 120000 });
  await section.getByRole('button', { name }).click();
  const r = await answer;
  return { status: r.status(), body: (await r.text()).slice(0, 200) };
}
// Changing only the hash does not reload the page, so reload to read fresh values.
async function openUser(page, anchor) {
  await page.goto(portal + '/#/admin/users/' + encodeURIComponent(anchor), { waitUntil: 'domcontentloaded' });
  await page.reload({ waitUntil: 'domcontentloaded' });
  const section = card(page, 'Storage');
  await section.locator('.stat').first().waitFor({ timeout: 30000 });
  return section;
}
async function openUsers(page) {
  await page.goto(portal + '/#/admin/users', { waitUntil: 'domcontentloaded' });
  await page.reload({ waitUntil: 'domcontentloaded' });
  const quota = card(page, 'Disk usage limits');
  await quota.locator('.stat').first().waitFor({ timeout: 30000 });
  return quota;
}
async function quotaUntil(page, state, timeout = 180000) {
  const end = Date.now() + timeout;
  while (Date.now() < end) {
    const quota = await openUsers(page);
    if (await stat(quota, 'Status') === state) return quota;
    await page.waitForTimeout(3000);
  }
  throw new Error('quota state never became ' + state);
}

const args = [];
if (resolve) args.push('--host-resolver-rules=' + resolve);
if (spki) args.push('--ignore-certificate-errors-spki-list=' + spki);
const browser = await chromium.launch({ args, executablePath: fixture.chromium || undefined });
try {
  // Audit counts are compared with this run's start, not the file's history.
  const auditStart = hostJSON('audit');
  report.stage = 'sign-in';
  const a = await login(browser, admin);
  check(['FILEACCESS-R-032'], 'administrator session has administration', a.me.administration === true);
  const u = await login(browser, user);
  check(['FILEACCESS-R-032'], 'ordinary user has no administration', u.me.administration === false);
  const alice = u.me.person.anchor;
  // A Home exists only after the first SMB sign-in, the way a person first uses it.
  host('smb-put', user.username, '1');

  report.stage = 'quota-off-initially';
  let quota = await openUsers(a.page);
  check(['FILEACCESS-R-038'], 'fresh Btrfs install shows limits off', await stat(quota, 'Status') === 'Off');
  check(['FILEACCESS-R-038'], 'host quota is really disabled', hostJSON('quota').enabled === false);
  let home = await openUser(a.page, alice);
  check(['FILEACCESS-R-034'], 'quota off shows Not available, never No limit', await stat(home, 'Limit') === 'Not available');
  check(['FILEACCESS-R-034', 'FILEACCESS-R-038'], 'quota off explains how to turn it on', await home.getByText('Disk usage limits are off; an administrator can turn them on on the Users page.').isVisible());
  check(['FILEACCESS-R-032'], 'no limit form while unsupported', await home.getByRole('button', { name: 'Save limit' }).count() === 0);
  const refusedOff = await api(a.page, '/api/users/' + encodeURIComponent(alice) + '/storage', { limit_bytes: GiB });
  check(['FILEACCESS-R-032'], 'setting a limit with quota off is refused', refusedOff.status === 409 && refusedOff.data?.error === 'usage_limit_unsupported', refusedOff);

  report.stage = 'quota-on';
  quota = await openUsers(a.page);
  let switched = await toggle(a.page, quota, 'Turn on usage limits');
  check(['FILEACCESS-R-038'], 'portal accepts turning limits on', switched.status === 200, switched);
  quota = await quotaUntil(a.page, 'On');
  check(['FILEACCESS-R-038'], 'turning on enables Btrfs quotas on the host', hostJSON('quota').enabled === true);

  report.stage = 'home-limit';
  home = await openUser(a.page, alice);
  check(['FILEACCESS-R-034'], 'Home shows No limit before one is set', await stat(home, 'Limit') === 'No limit');
  await home.getByLabel('Limit (GB)').fill('0.2');
  await home.getByRole('button', { name: 'Save limit' }).click();
  await waitStat(home, 'Limit', '204.8 MB');
  const limitBytes = Math.round(0.2 * GiB);
  let kernel = hostJSON('home', user.username);
  check(['FILEACCESS-R-032'], 'Home limit is enforced by the kernel qgroup', kernel.max_rfer === limitBytes, kernel);
  const fits = hostJSON('smb-fill', user.username, '160');
  check(['FILEACCESS-R-033'], 'SMB write under the limit succeeds', fits.disk_full === false && fits.existing_intact === true, fits);
  // Btrfs counts new data at the next transaction commit; wait for it.
  for (let i = 0; i < 20 && hostJSON('home', user.username).rfer < 150 * 2 ** 20; i++) await a.page.waitForTimeout(3000);
  kernel = hostJSON('home', user.username);
  home = await openUser(a.page, alice);
  const used = await stat(home, 'Used');
  check(['FILEACCESS-R-034'], 'administrator sees the Home usage the kernel counts', Math.abs(shownMiB(used) - kernel.rfer / 2 ** 20) < 1, { used, kernel: kernel.rfer });

  report.stage = 'below-usage';
  await home.getByLabel('Limit (GB)').fill('0.1');
  await home.getByRole('button', { name: 'Save limit' }).click();
  await home.getByRole('alert').filter({ hasText: 'The limit is below current usage.' }).waitFor({ timeout: 30000 });
  check(['FILEACCESS-R-032'], 'limit below usage is refused in the page', true);
  check(['FILEACCESS-R-032'], 'refused limit leaves the kernel limit unchanged', hostJSON('home', user.username).max_rfer === limitBytes);
  home = await openUser(a.page, alice);
  check(['FILEACCESS-R-032'], 'refused limit leaves the shown limit unchanged', await stat(home, 'Limit') === '204.8 MB');
  const full = hostJSON('smb-fill', user.username, '300');
  check(['FILEACCESS-R-033'], 'SMB write over the portal-set limit is refused', full.disk_full === true && full.existing_intact === true, full);

  report.stage = 'share-limit';
  await openUsers(a.page);
  let share = card(a.page, 'Shared directory storage');
  await share.locator('.stat').first().waitFor();
  await share.getByLabel('Limit (GB)').fill('0.2');
  await share.getByRole('button', { name: 'Save limit' }).click();
  await waitStat(share, 'Limit', '204.8 MB');
  kernel = hostJSON('share');
  check(['FILEACCESS-R-032'], 'Share limit is enforced by the kernel qgroup', kernel.max_rfer === Math.round(0.2 * GiB), kernel);

  report.stage = 'user-view';
  // The person's own usage is on the Account page.
  await u.page.goto(portal + '/#/account/profile', { waitUntil: 'domcontentloaded' });
  await u.page.reload({ waitUntil: 'domcontentloaded' });
  const mine = card(u.page, 'Storage');
  await mine.locator('.stat').first().waitFor({ timeout: 30000 });
  check(['FILEACCESS-R-034'], 'user sees own Home limit', await stat(mine, 'Limit') === '204.8 MB');
  const mineUsed = await stat(mine, 'Used');
  check(['FILEACCESS-R-034'], 'user sees own Home usage', Math.abs(shownMiB(mineUsed) - hostJSON('home', user.username).rfer / 2 ** 20) < 1, mineUsed);
  check(['FILEACCESS-R-032'], 'user has no limit form', await mine.getByRole('button', { name: 'Save limit' }).count() === 0);
  for (const [path, body] of [['/api/users/' + encodeURIComponent(alice) + '/storage', { limit_bytes: GiB }], ['/api/storage/share', { limit_bytes: GiB }], ['/api/storage/quota', { enabled: false }]]) {
    const r = await api(u.page, path, body);
    check(['FILEACCESS-R-032', 'FILEACCESS-R-038'], 'user cannot write ' + path, r.status === 403, r.status);
  }
  for (const path of ['/api/users/' + encodeURIComponent(alice) + '/storage', '/api/storage/share', '/api/storage/quota']) {
    const r = await api(u.page, path);
    check(['FILEACCESS-R-034'], 'user cannot read ' + path, r.status === 403, r.status);
  }
  check(['FILEACCESS-R-032'], 'user attempts changed nothing', hostJSON('home', user.username).max_rfer === limitBytes && hostJSON('quota').enabled === true);

  report.stage = 'quota-off';
  quota = await openUsers(a.page);
  await quota.getByRole('button', { name: 'Turn off usage limits' }).click();
  const dialog = a.page.getByRole('dialog');
  await dialog.getByText('Every usage limit stops at once and the disk could fill up. Turn usage limits off?').waitFor();
  await dialog.getByRole('button', { name: 'Cancel' }).click();
  check(['FILEACCESS-R-038'], 'cancelled confirmation keeps limits on', hostJSON('quota').enabled === true);
  await quota.getByRole('button', { name: 'Turn off usage limits' }).click();
  await a.page.getByRole('dialog').locator('button[type=submit]').click();
  await waitStat(quota, 'Status', 'Off');
  check(['FILEACCESS-R-038'], 'turning off is btrfs quota disable', hostJSON('quota').enabled === false);
  await u.page.reload({ waitUntil: 'domcontentloaded' });
  const mineOff = card(u.page, 'Storage');
  await mineOff.locator('.stat').first().waitFor({ timeout: 30000 });
  check(['FILEACCESS-R-034', 'FILEACCESS-R-038'], 'user sees Not available while off', await stat(mineOff, 'Limit') === 'Not available');
  const wrote = hostJSON('smb-fill', user.username, '300');
  check(['FILEACCESS-R-038'], 'with limits off the old limit no longer applies', wrote.disk_full === false, wrote);
  host('smb-clean', user.username);

  report.stage = 'quota-on-again';
  quota = await openUsers(a.page);
  switched = await toggle(a.page, quota, 'Turn on usage limits');
  check(['FILEACCESS-R-038'], 'portal accepts turning limits on again', switched.status === 200, switched);
  await quotaUntil(a.page, 'On');
  home = await openUser(a.page, alice);
  check(['FILEACCESS-R-038'], 'recorded Home limit comes back', await stat(home, 'Limit') === '204.8 MB');
  check(['FILEACCESS-R-038'], 'kernel Home limit comes back', hostJSON('home', user.username).max_rfer === limitBytes);
  check(['FILEACCESS-R-038'], 'kernel Share limit comes back', hostJSON('share').max_rfer === Math.round(0.2 * GiB));
  const again = hostJSON('smb-fill', user.username, '300');
  check(['FILEACCESS-R-033', 'FILEACCESS-R-038'], 'restored limit is enforced again', again.disk_full === true && again.existing_intact === true, again);

  report.stage = 'audit';
  const end = hostJSON('audit');
  const audit = Object.fromEntries(Object.keys(end).map(k => [k, end[k] - auditStart[k]]));
  // Limits: refused while off, Home 0.2, refused below usage, Share 0.2. Switch: on, off, on.
  check(['FILEACCESS-R-032'], 'limit changes are audited with intent and result', audit.limit_intent === 4 && audit.limit_result === 4 && audit.limit_refused === 2, audit);
  check(['FILEACCESS-R-038'], 'switch changes are audited', audit.quota_result === 3, audit);
  report.stage = 'passed';
  report.passed = true;
} catch (error) {
  report.passed = false;
  report.error = String(error.message || error).slice(0, 500);
} finally {
  await browser.close();
  writeFileSync(evidence + '/portal-usage-limits.json', JSON.stringify(report, null, 2) + '\n');
  console.log(report.passed ? 'PORTAL_USAGE_LIMITS_PASSED' : 'PORTAL_USAGE_LIMITS_FAILED stage=' + report.stage + ' ' + (report.error || ''));
  process.exitCode = report.passed ? 0 : 1;
}
