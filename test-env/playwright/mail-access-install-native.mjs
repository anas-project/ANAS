// TEST_CASES: MAILACCESS-T-010 MAILACCESS-T-017 MAILACCESS-T-024 MAILACCESS-T-026 MAILACCESS-T-027 MAILACCESS-T-030 MAILACCESS-T-034 MAILACCESS-T-035 MAILACCESS-T-037 MAILACCESS-T-038
// Native AD/Casdoor/configuration acceptance. No mail content is fabricated.
import assert from 'node:assert/strict';
import { readFile, writeFile, stat } from 'node:fs/promises';
import { createHash, randomBytes, X509Certificate } from 'node:crypto';
import { request as httpsRequest } from 'node:https';
import { checkServerIdentity, connect as tlsConnect } from 'node:tls';
import { chromium, expect as nativeExpect } from '@playwright/test';

const expect = nativeExpect.configure({ timeout: 45000 });
const scriptSha256 = createHash('sha256').update(await readFile(new URL(import.meta.url))).digest('hex');
const input = process.env.MAIL_ACCESS_NATIVE_CONFIG;
const output = process.env.MAIL_ACCESS_NATIVE_REPORT;
const phaseIndex = process.argv.indexOf('--phase');
const phase = phaseIndex < 0 ? process.env.MAIL_ACCESS_NATIVE_PHASE || 'all' : process.argv[phaseIndex + 1];
assert.ok(['all', 'resume-mismatch', 'content', 'content-restart', 'webmail', 'configure-again', 'multiple-mailboxes', 'session-lifecycle', 'revoke-selected', 'credential-boundary', 'secondary-configure', 'alias-setup', 'alias-narrow', 'alias-narrow-resume', 'alias-broaden', 'language-draft', 'webmail-send'].includes(phase));
assert.ok(input && output && process.env.MAIL_ACCESS_NATIVE_CA, 'explicit private fixture input/report/CA required');
assert.equal((await stat(input)).mode & 0o077, 0);
const cfg = JSON.parse(await readFile(input, 'utf8'));
assert.equal(cfg.users.length, 2);
const fixturePasswords = new Set(cfg.users.map(user => user.Password));
assert.ok(Number.isInteger(cfg.port) && cfg.port >= 1024 && cfg.port <= 65535);
const origin = host => `https://${cfg.hosts?.[host] || host}.mailaccess.test:${cfg.port}`;
const ca = await readFile(process.env.MAIL_ACCESS_NATIVE_CA);
// Core's bundle includes system roots as well as the isolated internal CA.
// Verify the actual endpoint with that bundle, then pin its leaf in Chrome;
// selecting the first certificate would accidentally pin an unrelated root.
const certificate = await new Promise((resolve, reject) => {
  const socket = tlsConnect({ host: '127.0.0.1', port: cfg.port,
    servername: new URL(origin('auth')).hostname, ca,
    checkServerIdentity: (_name, cert) => checkServerIdentity(new URL(origin('auth')).hostname, cert) }, () => {
    const certificate = new X509Certificate(socket.getPeerCertificate().raw);
    socket.end();
    resolve(certificate);
  });
  socket.once('error', reject);
  socket.setTimeout(15000, () => socket.destroy(new Error('verified fixture TLS connection timed out')));
});
const spki = createHash('sha256').update(certificate.publicKey.export({ type: 'spki', format: 'der' })).digest('base64');
let secondary;
let extraSpki = '';
if (phase === 'secondary-configure') {
  assert.ok(process.env.MAIL_ACCESS_NATIVE_SECONDARY);
  assert.equal((await stat(process.env.MAIL_ACCESS_NATIVE_SECONDARY)).mode & 0o077, 0);
  secondary = JSON.parse(await readFile(process.env.MAIL_ACCESS_NATIVE_SECONDARY, 'utf8'));
  assert.equal(secondary.receiver_origin, 'https://bookkeeping.mailaccess.test:29446');
  assert.equal(new URL(secondary.configuration_url).origin, origin('mail'));
  const cert = await new Promise((resolve, reject) => {
    const socket = tlsConnect({ host: '127.0.0.1', port: 29446, servername: 'bookkeeping.mailaccess.test', ca,
      checkServerIdentity: (_name, cert) => checkServerIdentity('bookkeeping.mailaccess.test', cert) }, () => {
      resolve(new X509Certificate(socket.getPeerCertificate().raw)); socket.end();
    });
    socket.once('error', reject); socket.setTimeout(15000, () => socket.destroy(new Error('secondary verified TLS timeout')));
  });
  extraSpki = ',' + createHash('sha256').update(cert.publicKey.export({ type: 'spki', format: 'der' })).digest('base64');
}
const report = { passed: false, phase, script_sha256: scriptSha256, scope: cfg.formal_core
  ? `Formal Core installation with native directory-created mailboxes and DMS; actual browser phase: ${phase}`
  : 'New isolated AD, native Casdoor, candidate Mail/bookkeeping; configured fixture mailbox projections; no DMS or content delivery acceptance', checks: [] };
const browser = await chromium.launch({ headless: true, args: ['--no-proxy-server', '--host-resolver-rules=MAP *.mailaccess.test 127.0.0.1', `--ignore-certificate-errors-spki-list=${spki}${extraSpki}`], ...(process.env.MAIL_ACCESS_NATIVE_BROWSER ? { executablePath: process.env.MAIL_ACCESS_NATIVE_BROWSER } : {}) });
report.browser = browser.version();
report.test_trust_bundle_sha256 = createHash('sha256').update(ca).digest('hex');
report.server_certificate_sha256 = createHash('sha256').update(certificate.raw).digest('hex');
const contexts = [];
const record = name => { report.checks.push({ name, passed: true }); console.log('PASS ' + name); };
const stage = name => { report.stage = name; console.log('STAGE ' + name); };
async function fresh() {
  const context = await browser.newContext({ locale: 'en-US' });
  contexts.push(context);
  await context.route('**/*', route => {
    const url = new URL(route.request().url());
    return url.protocol === 'https:' && url.hostname.endsWith('.mailaccess.test') && (url.port === String(cfg.port) || (secondary && url.origin === secondary.receiver_origin)) ? route.continue() : route.abort();
  });
  await context.addInitScript(() => { if (window.PublicKeyCredential) PublicKeyCredential.isConditionalMediationAvailable = async () => false; });
  const page = await context.newPage();
  page.setDefaultTimeout(45000);
  page.setDefaultNavigationTimeout(120000);
  page.on('requestfailed', request => {
    const u = new URL(request.url());
    (report.networkFailures ||= []).push({ host: u.hostname, path: u.pathname, error: request.failure()?.errorText });
  });
  page.on('request', request => {
    const u = new URL(request.url());
    if (u.pathname === '/settings/mail/connect' && request.method() === 'POST') {
      (report.configurationPosts ||= []).push({ origin: request.headers().origin, fields: [...new URLSearchParams(request.postData()).keys()] });
    }
  });
  page.on('response', response => {
    if (response.request().isNavigationRequest() && response.frame() === page.mainFrame()) {
      const u = new URL(response.url());
      (report.documents ||= []).push({ host: u.hostname, path: u.pathname, status: response.status() });
    }
  });
  page.on('console', message => {
    if (message.type() === 'error') {
      let text = message.text();
      for (const password of fixturePasswords) text = text.replaceAll(password, '[redacted]');
      (report.consoleErrors ||= []).push(text.replace(/https?:\S+/g, '[URL]').slice(0, 800));
    }
  });
  return { context, page };
}
async function login(page, user, host, path) {
  await page.goto(origin(host) + path, { waitUntil: 'domcontentloaded' });
  const password = page.locator('input[type=password]').filter({ visible: true }).first();
  await expect(password).toBeVisible();
  await page.locator('input[name=user],input#input,input[name=username],input.login-username-input,.login-username-input input,input[type=text]').filter({ visible: true }).first().fill(user.Name);
  await password.fill(user.Password);
  const result = page.waitForResponse(r => new URL(r.url()).pathname === '/api/login' && r.request().method() === 'POST');
  await page.locator('form').filter({ has: password }).first().locator('[type=submit]').first().click();
  // Casdoor may navigate immediately after receiving its response. Assert the
  // resulting RP session instead of racing Chromium's response-body eviction.
  const loginResponse = await result;
  assert.equal(loginResponse.status(), 200, 'native IAM login request must succeed');
  try {
    const payload = await loginResponse.json();
    let message = String(payload.msg || '');
    for (const password of fixturePasswords) message = message.replaceAll(password, '[redacted]');
    (report.iamLoginResults ||= []).push({ status: payload.status, message: message.slice(0, 300), dataType: typeof payload.data });
    assert.equal(payload.status, 'ok', 'native IAM returned a login failure');
  } catch (error) {
    if (error.code === 'ERR_ASSERTION') throw error;
    // A completed cross-origin redirect can evict the response body. The RP
    // session and stable anchor are still verified by each calling phase.
  }
  const finalPath = host === 'books' ? '/' : path;
  await page.waitForURL(url => url.origin === origin(host) && url.pathname === finalPath && !url.search, { timeout: 60000, waitUntil: 'domcontentloaded' });
}
async function api(page, path, method = 'GET', body) {
  // Bookkeeping intentionally serves static pages with connect-src disabled.
  // Probe its API using the actual browser session, verified TLS and a fixed
  // loopback route; do not weaken the application's CSP for a test helper.
  const url = new URL(path, page.url());
  assert.ok(url.hostname.endsWith('.mailaccess.test') && url.port === String(cfg.port));
  const cookies = await page.context().cookies(url.origin);
  return new Promise((resolve, reject) => {
    const req = httpsRequest({ hostname: '127.0.0.1', port: cfg.port, path: url.pathname + url.search, method,
      servername: url.hostname, ca, checkServerIdentity: (_name, cert) => checkServerIdentity(url.hostname, cert),
      headers: { Host: url.host, Cookie: cookies.map(c => `${c.name}=${c.value}`).join('; '), ...(method === 'POST' ? { Origin: url.origin } : {}), ...(body ? { 'Content-Type': 'application/json' } : {}) },
    }, response => {
      let text = '';
      response.setEncoding('utf8');
      response.on('data', chunk => { text += chunk; if (text.length > 1 << 20) req.destroy(new Error('fixture response exceeded limit')); });
      response.on('end', () => { try { resolve({ status: response.statusCode, body: JSON.parse(text) }); } catch (error) { reject(error); } });
    });
    req.on('error', reject);
    req.setTimeout(15000, () => req.destroy(new Error('fixture API timeout')));
    req.end(body ? JSON.stringify(body) : undefined);
  });
}

async function savedOriginal(page, path) {
  const url = new URL(path, origin('books'));
  assert.equal(url.origin, origin('books'));
  const cookies = await page.context().cookies(url.origin);
  return new Promise((resolve, reject) => {
    const digest = createHash('sha256');
    let size = 0;
    const req = httpsRequest({ hostname: '127.0.0.1', port: cfg.port, path: url.pathname,
      servername: url.hostname, ca, checkServerIdentity: (_name, cert) => checkServerIdentity(url.hostname, cert),
      headers: { Host: url.host, Cookie: cookies.map(c => `${c.name}=${c.value}`).join('; ') } }, response => {
      response.on('data', chunk => { size += chunk.length; digest.update(chunk); if (size > 64 << 20) req.destroy(new Error('synthetic original exceeded fixture limit')); });
      response.on('end', () => resolve({ status: response.statusCode, size, sha256: digest.digest('hex') }));
      response.on('error', reject);
    });
    req.on('error', reject);
    req.setTimeout(30000, () => req.destroy(new Error('saved original test timeout')));
    req.end();
  });
}
async function verifyContent() {
  assert.ok(cfg.formal_core && process.env.MAIL_ACCESS_NATIVE_CONTENT, 'installed Core content baseline required');
  const content = JSON.parse(await readFile(process.env.MAIL_ACCESS_NATIVE_CONTENT, 'utf8'));
  assert.equal(content.passed, true);
  assert.equal(content.cases.length, 5);
  assert.equal(content.ack_retains_snapshot_and_expired_missing_source_is_explicit, true);
  assert.equal(content.move_uid_reset_and_expired_snapshot_source_fallback, true);
  const alice = await fresh();
  await login(alice.page, cfg.users[0], 'books', '/login');
  assert.equal((await api(alice.page, '/api/me')).body.session.subject, cfg.users[0].Anchor);
  await alice.page.goto(origin('books') + '/settings/mail');
  await expect(alice.page.locator('body')).toContainText('原文已保存');
  for (const item of content.cases) {
    assert.equal(item.owner_anchor, cfg.users[0].Anchor);
    const value = await savedOriginal(alice.page, `/api/mail/received/${item.provider_id}/${item.message_id}/raw`);
    assert.deepEqual(value, { status: 200, size: item.size, sha256: item.sha256 });
  }
  record('the real owner downloads every complete saved original, including more than 20 MiB and the source-deleted original');
  const bob = await fresh();
  await login(bob.page, cfg.users[1], 'books', '/login');
  const bobSession = await api(bob.page, '/api/me');
  assert.equal(bobSession.status, 200);
  assert.equal(bobSession.body.session.subject, cfg.users[1].Anchor);
  const sample = content.cases[0];
  const refused = await savedOriginal(bob.page, `/api/mail/received/${sample.provider_id}/${sample.message_id}/raw`);
  assert.ok([401, 404].includes(refused.status));
  const absent = await savedOriginal(bob.page, `/api/mail/received/${sample.provider_id}/99999999-9999-4999-8999-999999999999/raw`);
  assert.equal(refused.status, absent.status, 'cross-ledger and nonexistent originals must not be distinguishable');
  await bob.page.goto(origin('books') + '/settings/mail');
  await expect(bob.page.locator('body')).toContainText('尚未配置订阅');
  record('a second real IAM account has no implicit subscription and cannot read another ledger original');
  const web = await alice.context.newPage();
  await web.goto(origin('mail') + '/');
  await web.locator('#language').selectOption('en');
  await expect(web.locator('#mailboxes .mailbox').filter({ hasText: cfg.users[0].Address }).getByRole('button', { name: 'Open mailbox', exact: true })).toBeEnabled();
  await web.locator('#mailboxes .mailbox').filter({ hasText: cfg.users[0].Address }).getByRole('button', { name: 'Open mailbox', exact: true }).click();
  const webmailHost = `${cfg.hosts?.webmail || 'webmail'}.mailaccess.test`;
  await web.waitForURL(u => u.hostname === webmailHost && u.pathname === '/', { timeout: 60000 });
  await expect(web.locator('#messagelist')).toBeVisible();
  record('normal Webmail opens through the actual Mail handoff');
  await alice.page.goto(origin('mail') + '/mail-access/settings');
  const source = content.cases.find(c => c.name === 'large-original');
  const query = new URLSearchParams({ subscription: source.subscription_id, event: source.event_id });
  const before = await api(alice.page, '/mail-access/original?' + query);
  if (phase === 'content-restart') {
    assert.equal(before.status, 403);
    await alice.page.locator('#language').selectOption('en');
    await expect(alice.page.getByRole('button', { name: 'Revoke', exact: true })).toHaveCount(0);
    record('formal process restart preserves revocation and saved originals without an implicit new subscription');
    return;
  }
  assert.equal(before.status, 501);
  assert.equal(before.body.error, 'source-navigation-unsupported');
  record('unsupported exact original navigation is explicit rather than a guessed Webmail location');
  await alice.page.locator('#language').selectOption('en');
  const revoked = alice.page.waitForResponse(r => new URL(r.url()).pathname === '/api/mail/v1/subscriptions/revoke' && r.request().method() === 'POST');
  await alice.page.getByRole('button', { name: 'Revoke', exact: true }).click();
  await alice.page.getByRole('dialog').getByRole('button', { name: 'Revoke', exact: true }).click();
  assert.ok([200, 202].includes((await revoked).status()));
  await expect(alice.page.getByRole('button', { name: 'Revoke', exact: true })).toHaveCount(0);
  assert.equal((await api(alice.page, '/mail-access/original?' + query)).status, 403);
  await web.reload();
  await expect(web.locator('#messagelist')).toBeVisible();
  record('revoking one subscription denies the human source entry while the existing normal Webmail session survives');
  await alice.page.goto(origin('books') + '/settings/mail');
  const value = await savedOriginal(alice.page, `/api/mail/received/${sample.provider_id}/${sample.message_id}/raw`);
  assert.deepEqual(value, { status: 200, size: sample.size, sha256: sample.sha256 });
  record('a saved business original remains readable by its owner after Provider revocation');
}

async function openCurrentWebmail(user = cfg.users[0]) {
  assert.ok(cfg.formal_core);
  const alice = await fresh();
  await login(alice.page, user, 'mail', '/');
  await alice.page.locator('#language').selectOption('en');
  await expect(alice.page.locator('#mailboxes .mailbox').filter({ hasText: user.Address }).getByRole('button', { name: 'Open mailbox', exact: true })).toBeEnabled();
  await alice.page.locator('#mailboxes .mailbox').filter({ hasText: user.Address }).getByRole('button', { name: 'Open mailbox', exact: true }).click();
  await alice.page.waitForURL(u => u.hostname === `${cfg.hosts?.webmail || 'webmail'}.mailaccess.test` && u.pathname === '/', { timeout: 60000 });
  await expect(alice.page.locator('#messagelist')).toBeAttached();
  await expect(alice.page.locator('#taskmenu a.compose')).toBeVisible();
  record('a fresh normal Webmail login supplies the live protocol control for credential-type rejection');
  return alice;
}

async function verifyCredentialBoundary() {
  assert.ok(cfg.formal_core);
  const pattern = /(?:mwa|map|mat|acc|smt|ref)_[a-f0-9]{64}/;
  const findings = [];
  const pending = [];
  const alice = await fresh();
  alice.context.on('request', request => {
    if (pattern.test(request.url()) || pattern.test(request.postData() || '')) findings.push('request-url-or-plugin-input');
  });
  alice.context.on('response', response => {
    const type = response.headers()['content-type'] || '';
    if (/json|html/.test(type)) pending.push(response.text().then(text => { if (pattern.test(text)) findings.push('browser-response'); }).catch(() => {}));
  });
  async function storage(page, label) {
    const observed = await page.evaluate(async () => {
      const pattern = /(?:mwa|map|mat|acc|smt|ref)_[a-f0-9]{64}/;
      const values = [...Object.entries(localStorage), ...Object.entries(sessionStorage)];
      let databases = 0;
      for (const info of await indexedDB.databases()) {
        if (!info.name) continue;
        const db = await new Promise((resolve, reject) => { const r = indexedDB.open(info.name); r.onsuccess = () => resolve(r.result); r.onerror = () => reject(new Error('existing IndexedDB unreadable')); });
        databases++;
        try {
          for (const name of db.objectStoreNames) {
            const result = await new Promise((resolve, reject) => { const tx = db.transaction(name, 'readonly'); const r = tx.objectStore(name).getAll(); r.onsuccess = () => resolve(r.result); r.onerror = () => reject(new Error('existing IndexedDB store unreadable')); });
            values.push(...result);
          }
        } finally { db.close(); }
      }
      return { credentialFound: pattern.test(JSON.stringify(values)), databases, storageEntries: values.length,
        inputCredentialFound: [...document.querySelectorAll('input,textarea')].some(input => pattern.test(input.value)) };
    });
    assert.equal(observed.credentialFound, false);
    assert.equal(observed.inputCredentialFound, false);
    report.storageChecks ||= [];
    report.storageChecks.push({ origin: label, ...observed });
  }
  await login(alice.page, cfg.users[0], 'books', '/login');
  await alice.page.goto(origin('books') + '/settings/mail');
  await storage(alice.page, 'bookkeeping');
  await alice.page.goto(origin('mail') + '/mail-access/settings');
  const configuration = await api(alice.page, '/api/mail/v1/configuration', 'POST', {});
  assert.equal(configuration.status, 200);
  assert.equal(pattern.test(JSON.stringify(configuration.body)), false);
  await storage(alice.page, 'mail');
  await alice.page.goto(origin('mail') + '/');
  await alice.page.locator('#language').selectOption('en');
  await alice.page.locator('#mailboxes .mailbox').filter({ hasText: cfg.users[0].Address }).getByRole('button', { name: 'Open mailbox', exact: true }).click();
  await alice.page.waitForURL(u => u.hostname === `${cfg.hosts?.webmail || 'webmail'}.mailaccess.test` && u.pathname === '/', { timeout: 60000 });
  await expect(alice.page.locator('#messagelist')).toBeVisible();
  await storage(alice.page, 'webmail');
  await Promise.all(pending);
  report.inspectedResponses = pending.length;
  assert.ok(pending.length > 0);
  assert.deepEqual(findings, []);
  record('actual Bookkeeping, Mail and Webmail expose no Mail application or protocol credentials in storage, inputs, URLs or inspected browser responses');
}

async function verifyMultipleMailboxes() {
  assert.ok(cfg.formal_core && process.env.MAIL_ACCESS_NATIVE_CONTENT);
  const content = JSON.parse(await readFile(process.env.MAIL_ACCESS_NATIVE_CONTENT, 'utf8'));
  assert.equal(content.passed, true);
  const alice = await fresh();
  await login(alice.page, cfg.users[0], 'mail', '/addresses');
  await alice.page.goto(origin('mail') + '/addresses?lang=en');
  const extraAddress = 'ma_access_extra@ad.mailaccess.test';
  let inventory = await api(alice.page, '/api/addresses');
  assert.equal(inventory.status, 200);
  let extra = inventory.body.view.mailboxes.find(b => b.default_address === extraAddress);
  if (!extra) {
    const form = alice.page.locator('form').filter({ has: alice.page.getByRole('button', { name: 'Create mailbox', exact: true }) });
    await form.locator('input[name=address]').fill(extraAddress);
    const created = alice.page.waitForResponse(r => new URL(r.url()).pathname === '/api/addresses' && r.request().method() === 'POST');
    await form.getByRole('button', { name: 'Create mailbox', exact: true }).click();
    const response = await created;
    assert.equal(response.status(), 200);
    assert.equal((await response.json()).directory, 'saved');
    inventory = await api(alice.page, '/api/addresses');
    extra = inventory.body.view.mailboxes.find(b => b.default_address === extraAddress);
  }
  assert.ok(extra && extra.kind === 'additional' && extra.state === 'active');
  report.additional_mailbox_id = extra.id;
  await expect.poll(async () => {
    const result = await api(alice.page, '/api/mailboxes');
    return result.status === 200 && result.body.mailboxes.some(b => b.id === extra.id && b.status === 'ready');
  }, { timeout: 120000 }).toBe(true);
  await alice.page.goto(origin('mail') + '/mail-access/settings');
  let configuration = await api(alice.page, '/api/mail/v1/configuration', 'POST', {});
  assert.equal(configuration.status, 200);
  const primary = configuration.body.subscriptions.find(s => s.mailbox_id === cfg.users[0].Mailbox && !s.revoked);
  assert.ok(primary, 'the previously tested primary subscription must still be active');
  assert.ok(!configuration.body.subscriptions.some(s => s.mailbox_id === extra.id && !s.revoked), 'a new mailbox must not inherit consent');
  report.primary_subscription_id = primary.id;
  record('creating an additional mailbox through the real address UI does not authorize it or revoke the primary subscription');
  await alice.page.locator('#language').selectOption('en');
  await alice.page.locator('#mailbox').selectOption(extra.id);
  await expect(alice.page.locator('#history')).toHaveValue('none');
  await alice.page.locator('#save').click();
  await expect(alice.page.locator('#status')).not.toBeEmpty();
  configuration = await api(alice.page, '/api/mail/v1/configuration', 'POST', {});
  assert.equal(configuration.status, 200);
  const additional = configuration.body.subscriptions.find(s => s.mailbox_id === extra.id && !s.revoked);
  assert.ok(additional && additional.id !== primary.id);
  report.additional_subscription_id = additional.id;
  record('an explicit save creates a separate additional-mailbox subscription with history off');
  const web = await alice.context.newPage();
  await web.goto(origin('mail') + '/');
  await web.locator('#language').selectOption('en');
  await web.locator('#mailboxes .mailbox').filter({ hasText: cfg.users[0].Address }).getByRole('button', { name: 'Open mailbox', exact: true }).click();
  await web.waitForURL(u => u.hostname === `${cfg.hosts?.webmail || 'webmail'}.mailaccess.test` && u.pathname === '/', { timeout: 60000 });
  await expect(web.locator('#messagelist')).toBeVisible();
  await alice.page.reload();
  await alice.page.locator('#language').selectOption('en');
  const card = alice.page.locator('#subscriptions article').filter({ hasText: cfg.users[0].Address });
  const revoked = alice.page.waitForResponse(r => new URL(r.url()).pathname === '/api/mail/v1/subscriptions/revoke' && r.request().method() === 'POST');
  await card.getByRole('button', { name: 'Revoke', exact: true }).click();
  await alice.page.getByRole('dialog').getByRole('button', { name: 'Revoke', exact: true }).click();
  assert.ok([200, 202].includes((await revoked).status()));
  configuration = await api(alice.page, '/api/mail/v1/configuration', 'POST', {});
  assert.equal(configuration.status, 200);
  assert.equal(configuration.body.subscriptions.find(s => s.id === primary.id).revoked, true);
  const preserved = configuration.body.subscriptions.find(s => s.id === additional.id);
  assert.equal(preserved.revoked, false);
  assert.equal(preserved.version, additional.version);
  await web.reload();
  await expect(web.locator('#messagelist')).toBeVisible();
  record('revoking the primary subscription preserves the additional subscription and the existing normal Webmail session');
}

async function verifySessionLifecycle() {
  assert.ok(cfg.formal_core && process.env.MAIL_ACCESS_NATIVE_MAILBOX);
  const mailbox = process.env.MAIL_ACCESS_NATIVE_MAILBOX;
  async function currentSubscription(page) {
    const result = await api(page, origin('mail') + '/api/mail/v1/configuration', 'POST', {});
    assert.equal(result.status, 200);
    const sub = result.body.subscriptions.find(s => s.mailbox_id === mailbox && !s.revoked);
    assert.ok(sub, 'an existing explicit subscription is required');
    return { id: sub.id, version: sub.version, revoked: sub.revoked };
  }
  const original = await fresh();
  await login(original.page, cfg.users[0], 'mail', '/');
  const before = await currentSubscription(original.page);
  const loggedOut = original.page.waitForResponse(r => new URL(r.url()).pathname === '/api/session/logout' && r.request().method() === 'POST');
  await original.page.locator('#logout').click();
  assert.equal((await loggedOut).status(), 200);
  await expect.poll(async () => (await api(original.page, origin('mail') + '/api/me')).status, { timeout: 120000 }).toBe(401);
  const again = await fresh();
  await login(again.page, cfg.users[0], 'mail', '/');
  assert.deepEqual(await currentSubscription(again.page), before);
  record('ordinary real Mail logout ends the login session while the same explicit long subscription survives a new login');
  await expect(again.page.locator('#portal')).toBeVisible();
  const portalURL = new URL(await again.page.locator('#portal').getAttribute('href'), origin('mail'));
  assert.ok(portalURL.protocol === 'https:' && portalURL.hostname.endsWith('.mailaccess.test') && portalURL.port === String(cfg.port));
  const portal = await again.context.newPage();
  stage('portal real session and account security navigation');
  await portal.goto(portalURL.origin + '/');
  await expect.poll(async () => (await api(portal, portalURL.origin + '/api/me')).status, { timeout: 60000 }).toBe(200);
  await expect(portal.locator('.account-chip')).toBeVisible();
  await portal.locator('.account-chip').click();
  await expect(portal.locator('body')).toHaveAttribute('data-page', 'account-profile');
  await portal.locator('a[href="#/account/security"]').click();
  const form = portal.locator('form').filter({ has: portal.locator('input[name=old_password]') });
  await expect(form).toBeVisible();
  const nextPassword = 'Aa9!' + randomBytes(24).toString('hex');
  fixturePasswords.add(nextPassword);
  await form.locator('input[name=old_password]').fill(cfg.users[0].Password);
  await form.locator('input[name=new_password]').fill(nextPassword);
  await form.locator('input[name=confirm_password]').fill(nextPassword);
  stage('actual self-service password change');
  const changed = portal.waitForResponse(r => new URL(r.url()).pathname === '/api/password/change' && r.request().method() === 'POST');
  await form.locator('[type=submit]').click();
  const response = await changed;
  const changeResult = await response.json();
  report.password_change = { status: response.status(), directory: changeResult.directory, audit: changeResult.audit };
  assert.equal(response.status(), 200);
  assert.equal(changeResult.directory, 'saved');
  // Persist the new synthetic login input immediately, even if a later
  // assertion fails. Neither the report nor a URL receives the password.
  cfg.users[0].Password = nextPassword;
  await writeFile(input, JSON.stringify(cfg), { mode: 0o600 });
  stage('old Mail session denial after password change');
  const changedAt = Date.now();
  await expect.poll(async () => (await api(again.page, origin('mail') + '/api/me')).status, { timeout: 420000 }).toBe(401);
  report.password_session_revoked_after_ms = Date.now() - changedAt;
  const after = await fresh();
  await login(after.page, cfg.users[0], 'mail', '/');
  assert.deepEqual(await currentSubscription(after.page), before);
  report.subscription_id = before.id;
  record('a real self-service directory password change ends the old Mail session and preserves the same subscription without new consent');
}

async function revokeSelected() {
  const mailbox = process.env.MAIL_ACCESS_NATIVE_MAILBOX;
  assert.ok(cfg.formal_core && mailbox);
  const alice = await fresh();
  await login(alice.page, cfg.users[0], 'mail', '/mail-access/settings');
  let configuration = await api(alice.page, '/api/mail/v1/configuration', 'POST', {});
  assert.equal(configuration.status, 200);
  const selected = configuration.body.subscriptions.find(s => s.mailbox_id === mailbox && !s.revoked);
  assert.ok(selected);
  const peers = configuration.body.subscriptions.filter(s => !s.revoked && s.id !== selected.id).map(s => ({ id: s.id, version: s.version }));
  const inventory = await api(alice.page, '/api/mailboxes');
  assert.equal(inventory.status, 200);
  const address = inventory.body.mailboxes.find(b => b.id === mailbox)?.address;
  assert.ok(address);
  await alice.page.locator('#language').selectOption('en');
  const card = alice.page.locator('#subscriptions article').filter({ hasText: address }).filter({ has: alice.page.getByRole('button', { name: 'Revoke', exact: true }) });
  await expect(card).toHaveCount(1);
  const revoked = alice.page.waitForResponse(r => new URL(r.url()).pathname === '/api/mail/v1/subscriptions/revoke' && r.request().method() === 'POST');
  await card.getByRole('button', { name: 'Revoke', exact: true }).click();
  await alice.page.getByRole('dialog').getByRole('button', { name: 'Revoke', exact: true }).click();
  assert.ok([200, 202].includes((await revoked).status()));
  configuration = await api(alice.page, '/api/mail/v1/configuration', 'POST', {});
  assert.equal(configuration.status, 200);
  assert.equal(configuration.body.subscriptions.find(s => s.id === selected.id).revoked, true);
  for (const peer of peers) assert.ok(configuration.body.subscriptions.some(s => s.id === peer.id && s.version === peer.version && !s.revoked));
  report.subscription_id = selected.id;
  record('the real user revokes only the selected subscription before a different explicit history consent');
}

try {
  if (phase === 'webmail-send') {
    assert.equal(cfg.users[1].Name, 'ma_bob');
    const bob = await openCurrentWebmail(cfg.users[1]);
    report.compose_controls = await bob.page.locator('#taskmenu a.compose').evaluateAll(nodes => nodes.map(n => ({tag:n.tagName, class:n.className, href:n.getAttribute('href'), disabled:n.getAttribute('aria-disabled'), onclick:n.getAttribute('onclick')})));
    const composeURL = new URL(report.compose_controls[0].href, bob.page.url());
    assert.equal(composeURL.origin, origin('webmail'));
    assert.equal(composeURL.searchParams.get('_action'), 'compose');
    await bob.page.goto(composeURL.href);
    const compose = bob.page;
    await compose.waitForLoadState('domcontentloaded');
    report.compose_window_count = bob.context.pages().length;
    report.compose_fields = await compose.locator('input,textarea,iframe').evaluateAll(nodes => nodes.map(n => ({ tag:n.tagName, name:n.name, id:n.id, type:n.type, visible:!!n.getClientRects().length })).filter(n => n.type !== 'hidden' && n.type !== 'password'));
    if (process.env.MAIL_ACCESS_NATIVE_INSPECT_COMPOSE === '1') {
      report.inspection_only = true;
      record('the other synthetic user opens the normal compose page; this inspection sends no message');
      report.passed = true;
    } else {
      await expect(compose.locator('#compose-subject')).toBeVisible();
      assert.equal(cfg.users[1].Address, 'ma_bob@ad.mailaccess.test');
      const marker = 'mail-access-normal-' + randomBytes(8).toString('hex');
      const body = 'Synthetic local self-delivery ' + marker;
      await compose.locator('textarea[name=_to]').fill(cfg.users[1].Address);
      await compose.locator('textarea[name=_to]').press('Tab');
      await compose.locator('#compose-subject').fill(marker);
      await compose.locator('#composebody').fill(body);
      const sent = compose.waitForResponse(r => r.request().method() === 'POST' &&
        (new URL(r.url()).searchParams.get('_action') === 'send' || new URLSearchParams(r.request().postData() || '').get('_action') === 'send'));
      await compose.locator('a.send, button.send, a[data-command=send]').filter({visible:true}).first().click();
      assert.ok([200, 302, 303].includes((await sent).status()));
      // A separate native login and IMAP view supplies the delivery oracle;
      // SMTP acceptance alone is insufficient.
      const inbox = await openCurrentWebmail(cfg.users[1]);
      await expect.poll(async () => {
        await inbox.page.goto(origin('webmail') + '/?_task=mail&_mbox=INBOX');
        await inbox.page.locator('#messagelist tr').filter({hasText:marker}).waitFor({state:'visible', timeout:5000}).catch(() => {});
        return inbox.page.locator('#messagelist tr').filter({hasText:marker}).count();
      }, {timeout:90000, intervals:[2000,5000]}).toBe(1);
      await inbox.page.locator('#messagelist tr').filter({hasText:marker}).dblclick();
      await expect.poll(async () => {
        for (const frame of inbox.page.frames()) {
          if (await frame.locator('body').innerText().catch(() => '').then(text => text.includes(body))) return true;
        }
        return false;
      }, {timeout:45000}).toBe(true);
      report.local_self_delivery = {address:cfg.users[1].Address, subject:marker, body_sha256:createHash('sha256').update(body).digest('hex')};
      record('normal Roundcube SMTP sends to the synthetic user itself and a separate native IMAP session receives the exact subject and body');
      report.passed = true;
    }
  } else if (phase === 'language-draft') {
    const alice = await fresh();
    await login(alice.page, cfg.users[0], 'books', '/login');
    await alice.page.goto(origin('books') + '/settings/mail');
    await alice.page.getByRole('button', { name: '前往 Mail 配置' }).click();
    await alice.page.waitForURL(origin('mail') + '/mail-access/settings');
    await expect(alice.page.locator('#save')).toBeEnabled();
    const box = process.env.MAIL_ACCESS_NATIVE_MAILBOX;assert.ok(box && box !== cfg.users[0].Mailbox);
    await alice.page.locator('#mailbox').selectOption(box);
    await alice.page.locator('#scope').selectOption('addresses');
    await alice.page.locator('#address-options input[value="ma_filter_a@ad.mailaccess.test"]').check();
    await alice.page.locator('#history').selectOption('since');
    await alice.page.locator('#since').fill('2026-11-01T10:15');
    const draft = () => alice.page.evaluate(() => {
      const value = id => document.getElementById(id).value;
      const checked = id => [...document.querySelectorAll('#' + id + ' input:checked')].map(x => x.value).sort();
      return { application: value('application'), mailbox: value('mailbox'), mode: value('mode'), scope: value('scope'), history: value('history'), since: value('since'), interfaces: checked('interfaces'), addresses: checked('address-options') };
    });
    const before = await draft();report.draft_before = before;
    const prior = await api(alice.page, '/api/mail/v1/configuration', 'POST', {});assert.equal(prior.status, 200);
    const grants = view => view.subscriptions.map(s => ({ id:s.id, version:s.version, revoked:s.revoked, configuration:s.configuration })).sort((a,b) => a.id.localeCompare(b.id));
    for (const language of ['zh-CN','en']) {
      await alice.page.locator('#language').selectOption(language);
      await expect(alice.page.locator('html')).toHaveAttribute('lang', language);
      const after = await draft();report.draft_after = after;
      assert.deepEqual(after, before, 'language switch changed the unsaved consent target or scope');
    }
    const later = await api(alice.page, '/api/mail/v1/configuration', 'POST', {});assert.equal(later.status, 200);
    assert.deepEqual(grants(later.body), grants(prior.body));
    record('switching both languages translates labels and preserves the complete unsaved consent draft without saving a subscription');
    report.passed = true;
  } else if (['alias-setup', 'alias-narrow', 'alias-narrow-resume', 'alias-broaden', 'language-draft', 'webmail-send'].includes(phase)) {
    const alice = await fresh();
    await login(alice.page, cfg.users[0], 'mail', '/mail-access/settings');
    const chosenMailbox = process.env.MAIL_ACCESS_NATIVE_MAILBOX;
    assert.ok(chosenMailbox && chosenMailbox !== cfg.users[0].Mailbox);
    const addressA = 'ma_filter_a@ad.mailaccess.test';
    const addressB = 'ma_filter_b@ad.mailaccess.test';
    if (phase === 'alias-setup') {
      await alice.page.goto(origin('mail') + '/addresses?lang=en');
      let management = await api(alice.page, '/api/addresses');
      assert.equal(management.status, 200);
      assert.ok(management.body.view.policy.max_aliases >= 2);
      for (const address of [addressA, addressB]) {
        if (management.body.view.addresses.some(a => a.address === address && a.mailbox_id === chosenMailbox && a.state === 'active')) continue;
        const box = management.body.view.mailboxes.find(b => b.id === chosenMailbox);assert.ok(box);
        const card = alice.page.locator('#content section.card section.card').filter({ has: alice.page.getByRole('heading', { name: box.default_address, exact: true }) });
        await expect(card).toHaveCount(1);
        await card.locator('input[name=address]').fill(address);
        const response = alice.page.waitForResponse(r => new URL(r.url()).pathname === '/api/addresses' && r.request().method() === 'POST');
        await card.locator('form button[type=submit]').click();
        assert.equal((await response).status(), 200);
        await expect(card.locator('.mail-row').filter({ hasText: address })).toBeVisible();
        management = await api(alice.page, '/api/addresses');
        assert.ok(management.body.view.addresses.some(a => a.address === address && a.mailbox_id === chosenMailbox && a.state === 'active'));
      }
      report.aliases = [addressA, addressB];report.mailbox_id = chosenMailbox;
      record('the actual native user adds two aliases to the selected additional mailbox through Mail management');
    } else {
      const current = await api(alice.page, '/api/mail/v1/configuration', 'POST', {});assert.equal(current.status, 200);
      const chosenSub = process.env.MAIL_ACCESS_NATIVE_SUBSCRIPTION;
      const sub = current.body.subscriptions.find(s => s.id === chosenSub && s.mailbox_id === chosenMailbox && !s.revoked);assert.ok(sub);
      const application = current.body.applications.find(a => a.id === sub.application_id);assert.ok(application);
      const peers = current.body.subscriptions.filter(s => s.id !== chosenSub);
      await alice.page.locator('#language').selectOption('en');
      const card = alice.page.locator('#subscriptions article').filter({ hasText: application.declaration.display_name }).filter({ hasText: 'ma_access_extra@ad.mailaccess.test' }).filter({ has: alice.page.getByRole('button', { name: 'Edit', exact: true }) });
      await expect(card).toHaveCount(1);await card.getByRole('button', { name: 'Edit', exact: true }).click();
      await expect(alice.page.locator('#application')).toBeDisabled();await expect(alice.page.locator('#mailbox')).toBeDisabled();
      if (phase === 'alias-narrow-resume') {
        assert.equal(sub.version, Number(process.env.MAIL_ACCESS_NATIVE_EXPECT_VERSION));
        assert.equal(sub.configuration.address_scope, 'addresses');
        assert.deepEqual(sub.configuration.addresses, [addressA]);
        await expect(alice.page.locator('#scope')).toHaveValue('addresses');
        await expect(alice.page.locator('#address-options input:checked')).toHaveCount(1);
        await expect(alice.page.locator('#address-options input[value="' + addressA + '"]')).toBeChecked();
        report.subscription_id = chosenSub;report.version = sub.version;report.mailbox_id = chosenMailbox;report.aliases = [addressA, addressB];
        record('the original real-page save persisted alias A and the expected version; no second consent update is applied');
      } else {
      await alice.page.locator('#scope').selectOption(phase === 'alias-broaden' ? 'mailbox' : 'addresses');
      if (phase !== 'alias-broaden') {
        for (const checkbox of await alice.page.locator('#address-options input').all()) await checkbox.uncheck();
        await alice.page.locator('#address-options input[value="' + addressA + '"]').check();
      }
      await alice.page.locator('#save').click();
      await expect(alice.page.locator('#status')).toContainText(/saved/i);
      const after = await api(alice.page, '/api/mail/v1/configuration', 'POST', {});assert.equal(after.status, 200);
      const updated = after.body.subscriptions.find(s => s.id === chosenSub);assert.ok(updated && updated.version === sub.version + 1);
      assert.equal(updated.configuration.address_scope, phase === 'alias-broaden' ? 'mailbox' : 'addresses');
      assert.deepEqual(updated.configuration.addresses, phase === 'alias-broaden' ? [] : [addressA]);
      for (const peer of peers) {
        const actual = after.body.subscriptions.find(s => s.id === peer.id);
        assert.ok(actual && actual.version === peer.version && actual.revoked === peer.revoked && JSON.stringify(actual.configuration) === JSON.stringify(peer.configuration));
      }
      }
      report.subscription_id = chosenSub;report.version ||= sub.version + 1;report.mailbox_id = chosenMailbox;report.aliases = [addressA, addressB];
      if (phase === 'alias-narrow-resume') record('the persisted alias-A configuration is visible through the real user page');
      else record('the real user explicitly saves the selected address scope; all other grants keep their configuration and version');
    }
    report.passed = true;
  } else if (phase === 'secondary-configure') {
    const alice = await fresh();
    stage('second application explicit native consent');
    await login(alice.page, cfg.users[0], 'mail', '/mail-access/settings');
    const before = await api(alice.page, '/api/mail/v1/configuration', 'POST', {});
    assert.equal(before.status, 200);
    const peers = before.body.subscriptions.filter(s => s.application_id !== secondary.application_id);
    await alice.page.goto(secondary.configuration_url);
    await alice.page.waitForURL(origin('mail') + '/mail-access/settings');
    await expect(alice.page.locator('#save')).toBeEnabled();
    await expect(alice.page.locator('#application')).toHaveValue(secondary.application_id);
    await alice.page.locator('#mailbox').selectOption(secondary.mailbox_id);
    await expect(alice.page.locator('#mode')).toHaveValue('notification');
    await expect(alice.page.locator('#history')).toHaveValue('none');
    await expect(alice.page.locator('#interfaces input:checked')).toHaveCount(0);
    await alice.page.locator('#interfaces input[value=raw_mime]').check();
    assert.equal(new URL(alice.page.url()).search, '');
    record('second application is fixed by its one-time context and requests notification plus original only');
    await alice.page.locator('#save').click();
    await expect(alice.page.locator('#return')).toBeVisible();
    const after = await api(alice.page, '/api/mail/v1/configuration', 'POST', {});
    assert.equal(after.status, 200);
    const sub = after.body.subscriptions.find(s => s.application_id === secondary.application_id && s.mailbox_id === secondary.mailbox_id && !s.revoked);
    assert.ok(sub);
    assert.equal(sub.configuration.delivery_mode, 'notification');
    assert.equal(sub.configuration.history, 'none');
    assert.deepEqual(sub.configuration.interfaces, ['raw_mime']);
    for (const peer of peers) assert.deepEqual(after.body.subscriptions.find(s => s.id === peer.id), peer);
    report.application_id = secondary.application_id; report.subscription_id = sub.id; report.mailbox_id = secondary.mailbox_id;
    record('explicit consent creates only the selected application and mailbox grant; existing grants remain identical');
    const callback = await alice.page.locator('#return').getAttribute('href');
    const target = new URL(callback);
    assert.equal(target.origin + target.pathname, secondary.receiver_origin + secondary.callback_path);
    assert.deepEqual([...target.searchParams.keys()].sort(), ['state', 'subscription_id']);
    await alice.page.locator('#return').click();
    await expect(alice.page.locator('body')).toContainText('配置已保存');
    record('fixed second application callback checks nonce and current provider subscription');
    assert.equal((await alice.page.goto(callback)).status(), 401);
    record('second application callback replay is denied');
    report.passed = true;
  } else if (phase === 'credential-boundary') {
    await verifyCredentialBoundary();
    report.passed = true;
  } else if (phase === 'revoke-selected') {
    await revokeSelected();
    report.passed = true;
  } else if (phase === 'session-lifecycle') {
    await verifySessionLifecycle();
    report.passed = true;
  } else if (phase === 'multiple-mailboxes') {
    await verifyMultipleMailboxes();
    report.passed = true;
  } else if (phase === 'webmail') {
    await openCurrentWebmail();
    report.passed = true;
  } else if (['content', 'content-restart'].includes(phase)) {
    await verifyContent();
    report.passed = true;
  } else {
  stage('Alice native login');
  const alice = await fresh();
  await login(alice.page, cfg.users[0], 'books', '/login');
  const me = await api(alice.page, '/api/me');
  assert.equal(me.status, 200);
  assert.equal(me.body.session.subject, cfg.users[0].Anchor);
  record('native AD login issues the stable anchor to the bookkeeping session');
  await alice.page.goto(origin('books') + '/settings/mail');
  await expect(alice.page.getByRole('button', { name: '前往 Mail 配置' })).toBeVisible();
  if (phase === 'all' || phase === 'configure-again') {
  if (phase === 'all') {
    await expect(alice.page.locator('body')).toContainText('尚未配置订阅');
    record('installation registration and ordinary login create no mailbox subscription');
  } else {
    await expect(alice.page.locator('body')).toContainText('已撤销');
    record('previously revoked subscriptions remain revoked before a new explicit configuration');
  }
  await alice.page.getByRole('button', { name: '前往 Mail 配置' }).click();
  await alice.page.waitForURL(origin('mail') + '/mail-access/settings', { timeout: 60000 });
  await expect(alice.page.locator('#save')).toBeEnabled();
  await expect(alice.page.locator('#person')).toContainText(/alice/i);
  if (phase === 'all') await expect(alice.page.locator('#mailbox option')).toHaveCount(1);
  const chosenMailbox = process.env.MAIL_ACCESS_NATIVE_MAILBOX || cfg.users[0].Mailbox;
  await alice.page.locator('#mailbox').selectOption(chosenMailbox);
  await expect(alice.page.locator('#mailbox')).toHaveValue(chosenMailbox);
  await expect(alice.page.locator('#history')).toHaveValue('none');
  await expect(alice.page.locator('#mode')).toHaveValue('body');
  await expect(alice.page.locator('#interfaces input:checked')).toHaveCount(4);
  assert.equal(new URL(alice.page.url()).search, '');
  record('Mail reuses native IAM identity, shows only the owner mailbox and defaults history off');
  const chosenHistory = process.env.MAIL_ACCESS_NATIVE_HISTORY || 'none';
  assert.ok(['none', 'since', 'all'].includes(chosenHistory));
  if (chosenHistory !== 'none') {
    assert.equal(phase, 'configure-again');
    await alice.page.locator('#history').selectOption(chosenHistory);
    if (chosenHistory === 'since') {
      const since = new Date(process.env.MAIL_ACCESS_NATIVE_HISTORY_SINCE);
      assert.ok(Number.isFinite(since.getTime()) && since.getUTCSeconds() === 0);
      const local = new Date(since.getTime() - since.getTimezoneOffset() * 60000).toISOString().slice(0, 16);
      await alice.page.locator('#since').fill(local);
    }
    report.history = chosenHistory;
    record('the user explicitly selects ' + chosenHistory + ' history through the real Mail form');
  }
  if (phase === 'configure-again' && process.env.MAIL_ACCESS_NATIVE_ADDRESS_SCOPE === 'addresses') {
    await alice.page.locator('#language').selectOption('en');
    await alice.page.locator('#scope').selectOption('addresses');
    if (process.env.MAIL_ACCESS_NATIVE_ADDRESS) await alice.page.locator('#address-options input[value="' + process.env.MAIL_ACCESS_NATIVE_ADDRESS + '"]').check();
    else await alice.page.locator('#address-options input').first().check();
    await expect(alice.page.locator('#address-proof')).toContainText(/verified.*delivery|delivery.*verified/i);
    record('a fresh explicit address scope explains verified delivery and recoverable unknown records');
  }

  await alice.page.locator('#save').click();
  await expect(alice.page.locator('#return')).toBeVisible();
  if (chosenHistory !== 'none') {
    const result = await api(alice.page, '/api/mail/v1/configuration', 'POST', {});
    assert.equal(result.status, 200);
    const sub = result.body.subscriptions.find(s => s.mailbox_id === chosenMailbox && !s.revoked);
    assert.ok(sub && sub.configuration.history === chosenHistory);
    report.subscription_id = sub.id;
    report.mailbox_id = chosenMailbox;
  }
  const callback = await alice.page.locator('#return').getAttribute('href');
  const target = new URL(callback);
  assert.equal(target.origin + target.pathname, origin('books') + '/settings/mail');
  assert.deepEqual([...target.searchParams.keys()].sort(), ['state', 'subscription_id']);
  await alice.page.locator('#return').click();
  await alice.page.waitForURL(origin('books') + '/settings/mail');
  await expect(alice.page.locator('body')).toContainText(cfg.content_backend ? '接收后先持久记录待补取任务' : 'Provider 内容能力尚未就绪');
  assert.equal((await api(alice.page, '/api/me')).body.session.subject, cfg.users[0].Anchor);
  record('saving in Mail completes the fixed callback and persists the correct consumer identity');
  const replay = await alice.page.goto(callback);
  assert.equal(replay.status(), 401);
  record('a consumed configuration callback cannot be replayed');
  } else {
    // A failed run may already have saved the positive configuration. Resume
    // only its negative phase on the same isolated fixture; retain the original
    // positive-run log instead of resetting or weakening the initial assertion.
    await expect(alice.page.locator('body')).toContainText(cfg.content_backend ? '接收后先持久记录待补取任务' : 'Provider 内容能力尚未就绪');
    record('resumed fixture retains the previously verified Alice subscription');
  }
  if (phase !== 'configure-again') {
  stage('Bob native login');
  const bob = await fresh();
  await login(bob.page, cfg.users[1], 'mail', '/mail-access/settings');
  await expect(bob.page.locator('#binding-notice')).toBeVisible();
  await expect(bob.page.locator('#save')).toBeDisabled();
  await expect(bob.page.locator('#subscriptions article')).toHaveCount(0);
  record('a second real directory user remains unbound and cannot save directly from Mail');
  // Replace only Mail's real session cookies, leaving Alice's bookkeeping
  // session intact. This reproduces two applications signed into different
  // accounts without inventing tokens or bypassing either login handler.
  const mailCookies = (await bob.context.cookies(origin('mail'))).filter(c => c.domain === new URL(origin('mail')).hostname);
  assert.ok(mailCookies.length > 0);
  stage('replace only Mail session cookies');
  await alice.context.addCookies(mailCookies);
  stage('Alice bookkeeping configuration');
  await alice.page.goto(origin('books') + '/settings/mail');
  stage('submit cross-account configuration form');
  const mismatch = alice.page.waitForResponse(r => new URL(r.url()).origin === origin('mail') && new URL(r.url()).pathname === '/api/mail/v1/configuration' && r.request().method() === 'POST');
  await alice.page.getByRole('button', { name: '前往 Mail 配置' }).click();
  await alice.page.waitForURL(origin('mail') + '/mail-access/settings');
  stage('read cross-account refusal');
  const refused = await mismatch;
  assert.equal(refused.status(), 403);
  await expect(alice.page.locator('#status')).toContainText('The link is expired, already used, or belongs to another account');
  await expect(alice.page.locator('#subscription-form')).toBeHidden();
  record('Alice bookkeeping plus Bob Mail is rejected instead of silently binding or receiving content');
  await bob.page.goto(origin('mail') + '/mail-access/settings');
  await expect(bob.page.locator('#subscriptions article')).toHaveCount(0);
  record('the rejected cross-account flow creates no subscription for the other user');
  await alice.page.goto(origin('books') + '/settings/mail');
  assert.equal((await api(alice.page, '/api/mail/webhook', 'POST', {})).status, 503);
  record('the receiver rejects browser-session requests without acknowledging an unverified event');
  assert.ok(report.configurationPosts.length >= (phase === 'all' ? 2 : 1));
  for (const post of report.configurationPosts) {
    assert.equal(post.origin, origin('books'));
    assert.deepEqual(post.fields, ['csrf']);
  }
  }
  report.passed = true;
  }
} catch (error) {
  let message = String(error.message);
  for (const password of fixturePasswords) message = message.replaceAll(password, '[redacted]');
  report.error = message.replace(/https?:\S+/g, '[URL]').slice(0, 2500);
  console.error(report.error);
  report.pages = [];
  for (const context of contexts) for (const page of context.pages()) {
    const u = new URL(page.url());
    let text = (await page.locator('body').innerText({ timeout: 5000 }).catch(() => '')).slice(0, 800);
    for (const password of fixturePasswords) text = text.replaceAll(password, '[redacted]');
    report.pages.push({ host: u.hostname, path: u.pathname, text: text.replace(/https?:\S+/g, '[URL]') });
  }
} finally {
  for (const context of contexts) await context.close();
  await browser.close();
  await writeFile(output, JSON.stringify(report, null, 2) + '\n', { mode: 0o600 });
}
if (!report.passed) { console.error(report.error); process.exitCode = 1; }
