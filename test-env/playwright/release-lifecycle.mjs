// Release lifecycle under LLNG on a disposable test stack: Immich (IMMI-R-011/012 persistence) and Nextcloud
// (repeat apply, restart, backup/restore), then LOGOUT-R-016 admin session delete without a user browser.
// Needs a stack where immich-llng-identity.mjs already ran (ANAS_IMMICH_STATE, 0600). Input (ANAS_LIFECYCLE_INPUT,
// 0600 JSON): {photos, nc, iam, immich:{username,password,anchor}, cloud:{username,password}}.
// Control verbs (ANAS_TEST_CONTROL_DIR): lifecycle reapply|backup|restore <id>|snap|valkey-set|valkey-get,
// restart <container>, sql <db> <query>, llngdel <session id>. Reports carry no tokens, cookies or passwords.
import {readFileSync, writeFileSync, existsSync} from 'node:fs';
import {createHash, randomBytes} from 'node:crypto';
import assert from 'node:assert/strict';
import {chromium, request as httpRequest} from '@playwright/test';

const cfg = JSON.parse(readFileSync(process.env.ANAS_LIFECYCLE_INPUT, 'utf8'));
const state = JSON.parse(readFileSync(process.env.ANAS_IMMICH_STATE, 'utf8'));
const photos = new URL(cfg.photos), nc = new URL(cfg.nc), iam = new URL(cfg.iam);
const domain = process.env.ANAS_TEST_DOMAIN || 'llngtest.invalid';
for (const u of [photos, nc, iam]) assert.ok(u.hostname.endsWith('.' + domain), 'only the fake test domain is allowed');
const only = new Set((process.env.ANAS_LIFECYCLE_ONLY || 'reapply,restart,backup,r016').split(','));
const out = process.env.ANAS_LIFECYCLE_REPORT, control = process.env.ANAS_TEST_CONTROL_DIR;
const report = {passed: false, checks: [], observed: {}};
const flush = () => writeFileSync(out, JSON.stringify(report, null, 2) + '\n', {mode: 0o600});
const record = (name, value) => { report.checks.push(value === undefined ? {name, passed: true} : {name, value, passed: true}); flush(); };
const sha = b => createHash('sha256').update(b).digest('hex');
const browser = await chromium.launch({headless: true, args: [`--host-resolver-rules=MAP *.${domain} ${process.env.ANAS_TEST_ENTRY_IP || '127.0.0.1'}`, '--no-proxy-server']});
const contexts = [];
let seq = 0;

async function ctl(line, timeout = 3_600_000) {
  const id = `${Date.now()}-${++seq}`;
  writeFileSync(`${control}/${id}.req`, line + '\n');
  const deadline = Date.now() + timeout;
  while (Date.now() < deadline) {
    if (existsSync(`${control}/${id}.done`)) {
      const answer = readFileSync(`${control}/${id}.done`, 'utf8');
      assert.ok(!answer.startsWith('error'), `control ${line.split(' ').slice(0, 2).join(' ')} failed: ${answer}`);
      return answer.trim();
    }
    await new Promise(r => setTimeout(r, 500));
  }
  throw new Error('control timeout: ' + line.split(' ')[0]);
}

async function context() {
  const c = await browser.newContext({ignoreHTTPSErrors: true}); contexts.push(c);
  await c.addInitScript(() => { if (window.PublicKeyCredential) PublicKeyCredential.isConditionalMediationAvailable = async () => false; });
  const page = await c.newPage(); page.setDefaultNavigationTimeout(90000); page.setDefaultTimeout(60000);
  return {c, page};
}

async function llngForm(page, who) {
  await page.waitForURL(u => u.hostname === iam.hostname, {timeout: 60000});
  const user = page.locator('input[name=user]').filter({visible: true}).first();
  await user.fill(who.username);
  const password = page.locator('input[type=password]').filter({visible: true}).first();
  await password.fill(who.password);
  await page.locator('form').filter({has: password}).first().locator('[type=submit]').first().click({noWaitAfter: true});
}

// Native Immich OIDC sign-in; returns the /api/oauth/callback body.
async function immichSignIn() {
  const {page} = await context();
  const done = page.waitForResponse(r => new URL(r.url()).pathname === '/api/oauth/callback', {timeout: 120000});
  await page.goto(photos.origin + '/auth/login', {waitUntil: 'domcontentloaded'});
  await llngForm(page, cfg.immich);
  const r = await done;
  assert.ok([200, 201].includes(r.status()), 'Immich OIDC callback ' + r.status());
  return r.json();
}

// Native Nextcloud OIDC sign-in; returns {c, page, uid}.
async function cloudSignIn() {
  const {c, page} = await context();
  await page.goto(nc.origin + '/apps/user_oidc/login/1', {waitUntil: 'domcontentloaded'});
  await llngForm(page, cfg.cloud);
  await page.waitForURL(u => u.origin === nc.origin, {timeout: 90000});
  await page.waitForFunction(() => Boolean(window.OC?.requestToken && window.OC?.getCurrentUser?.()?.uid), null, {timeout: 90000});
  return {c, page, uid: await page.evaluate(() => OC.getCurrentUser().uid)};
}

const dav = (page, method, uid, body) => page.evaluate(async ([method, uid, body]) => {
  const r = await fetch(`/remote.php/dav/files/${encodeURIComponent(uid)}/anas-release-lifecycle.txt`,
    {method, body, credentials: 'include', headers: {requesttoken: OC.requestToken}});
  return {status: r.status, text: method === 'GET' ? await r.text() : ''};
}, [method, uid, body]);

async function immichKey(path, method = 'GET', data) {
  const ctx = await httpRequest.newContext({ignoreHTTPSErrors: true, extraHTTPHeaders: {'x-api-key': state.api_key}});
  try {
    const r = await ctx.fetch(photos.origin + path, {method, data, maxRedirects: 0});
    return {status: r.status(), body: r.headers()['content-type']?.includes('json') ? await r.json() : await r.body()};
  } finally { await ctx.dispose(); }
}

// Seeded business state that every lifecycle step must keep.
const marker = 'release-' + randomBytes(8).toString('hex');
const content = 'anas release lifecycle ' + marker + '\n';
let cloudUid;
// Other Consumers on the shared PostgreSQL (IMMI-R-012): row counts that must survive restore.
// ANAS_LIFECYCLE_PEERS limits the check to the Consumers the stack actually runs (default: all three).
const peerQueries = {forgejo: 'SELECT count(*) FROM "user"', vikunja: 'SELECT count(*) FROM users', nextcloud: 'SELECT count(*) FROM oc_accounts'};
const peerNames = (process.env.ANAS_LIFECYCLE_PEERS || 'forgejo,vikunja,nextcloud').split(',');
const peers = async () => { const r = {}; for (const n of peerNames) r[n] = await ctl(`sql ${n} ${peerQueries[n]}`); return r; };

async function verify(step) {
  const me = await immichKey('/api/users/me');
  assert.equal(me.status, 200, `${step}: Immich API key still valid`); assert.equal(me.body.id, state.user_id);
  for (const [id, h] of Object.entries(state.hashes)) {
    const o = await immichKey(`/api/assets/${id}/original`);
    assert.equal(o.status, 200); assert.equal(sha(o.body), h, `${step}: original bytes unchanged`);
    const t = await immichKey(`/api/assets/${id}/thumbnail?size=thumbnail`);
    assert.equal(t.status, 200, `${step}: thumbnail present`);
  }
  const album = await immichKey(`/api/albums/${state.album_id}`);
  assert.equal(album.status, 200); assert.equal(album.body.albumName, state.album_name);
  assert.equal(album.body.assetCount ?? album.body.assets?.length, 2, `${step}: album keeps both assets`);
  const sso = await immichSignIn();
  assert.equal(sso.userId, state.user_id, `${step}: SSO keeps the same Immich user`);
  const cloud = await cloudSignIn();
  assert.equal(cloud.uid, cloudUid, `${step}: Nextcloud SSO keeps the same user`);
  const f = await dav(cloud.page, 'GET', cloud.uid);
  assert.equal(f.status, 200, `${step}: Nextcloud file present`); assert.equal(sha(f.text), sha(content));
  assert.equal(await ctl('lifecycle valkey-get'), marker, `${step}: Immich Valkey key kept`);
  for (const c of contexts.splice(0)) await c.close().catch(() => {});
}

try {
  // Seed Nextcloud file and Valkey marker; record config/Secret digests and images.
  const cloud = await cloudSignIn(); cloudUid = cloud.uid;
  assert.ok([201, 204].includes((await dav(cloud.page, 'PUT', cloud.uid, content)).status), 'WebDAV upload');
  assert.equal(await ctl(`lifecycle valkey-set ${marker}`), 'OK');
  const snap = JSON.parse(await ctl('lifecycle snap'));
  await verify('seed');
  record('seed: Immich assets/album/API key, Nextcloud file and Valkey key readable through SSO');

  if (only.has('reapply')) {
    await ctl('lifecycle reapply');
    await verify('reapply');
    assert.deepEqual(JSON.parse(await ctl('lifecycle snap')), snap, 'repeat apply keeps config, Secrets and images');
    record('repeat apply keeps identity, data, Valkey state, config/Secret digests and images');
  }
  if (only.has('restart')) {
    for (const c of ['immich', 'immich_valkey', 'nextcloud', 'llng']) await ctl(`restart ${c}`);
    await verify('restart');
    record('restarting Immich, its Valkey, Nextcloud and LLNG keeps identity and data');
  }
  if (only.has('backup')) {
    const peerRows = await peers(); report.observed.peers = peerRows;
    const b = JSON.parse(await ctl('lifecycle backup'));
    assert.ok(b.backup_id, 'backup id');
    report.observed.backup = b; flush();
    // Mutate after the backup: drop the album, add an asset, delete the file, change Valkey.
    assert.equal((await immichKey(`/api/albums/${state.album_id}`, 'DELETE')).status, 204);
    const c2 = await cloudSignIn();
    assert.equal((await dav(c2.page, 'DELETE', c2.uid)).status, 204);
    await ctl('lifecycle valkey-set changed');
    for (const c of contexts.splice(0)) await c.close().catch(() => {});
    assert.equal((await immichKey(`/api/albums/${state.album_id}`)).status >= 400, true);
    await ctl(`lifecycle restore ${b.backup_id}`);
    await verify('restore');
    assert.deepEqual(JSON.parse(await ctl('lifecycle snap')), snap, 'restore keeps config/Secret digests and the matching images');
    assert.deepEqual(await peers(), peerRows, 'shared PostgreSQL Consumers keep their rows');
    record('backup then restore returns the album, Nextcloud file and Valkey key with the same SSO identities', b.mode);
  }
  if (only.has('r016')) {
    // Two independent LLNG sessions of the same user, each with its own Nextcloud session.
    const a = await cloudSignIn(), b = await cloudSignIn();
    const sid = (await a.c.cookies(iam.origin)).find(c => c.name === 'lemonldap')?.value;
    assert.ok(sid, 'LLNG session cookie');
    const probe = async x => {
      const ctx = await httpRequest.newContext({ignoreHTTPSErrors: true, storageState: {cookies: await x.c.cookies(nc.origin), origins: []}});
      try { return (await ctx.get(nc.origin + '/ocs/v2.php/cloud/user?format=json', {headers: {'OCS-APIRequest': 'true'}, maxRedirects: 0})).status(); }
      finally { await ctx.dispose(); }
    };
    assert.deepEqual([await probe(a), await probe(b)], [200, 200]);
    await a.page.close(); await b.page.close();
    const t0 = Date.now();
    report.observed.r016_delete = await ctl(`llngdel ${sid}`);
    let s;
    for (let i = 0; i < 24; i++) { s = [await probe(a), await probe(b)]; if (s[0] !== 200) break; await new Promise(r => setTimeout(r, 5000)); }
    report.observed.r016 = {deleted_session_nextcloud: s[0], other_session_nextcloud: s[1], seconds: Math.round((Date.now() - t0) / 1000)};
    const iamProbe = await httpRequest.newContext({ignoreHTTPSErrors: true, storageState: {cookies: await a.c.cookies(iam.origin), origins: []}});
    report.observed.r016.deleted_session_llng = (await iamProbe.get(iam.origin + '/', {maxRedirects: 0, headers: {Accept: 'text/html'}})).status();
    await iamProbe.dispose();
    flush();
    record('LOGOUT-R-016 admin deletes one LLNG session without the user browser (real result recorded)', report.observed.r016);
  }
  report.passed = true;
} catch (error) {
  let message = String(error?.stack || error);
  for (const p of [cfg.immich, cfg.cloud]) if (p?.password) message = message.split(p.password).join('[redacted]');
  if (state.api_key) message = message.split(state.api_key).join('[redacted]');
  report.error = message.replace(/^.*\b(?:cookie|set-cookie|authorization|x-api-key|requesttoken):.*$/gim, '[header redacted]')
    .replace(/([?&](?:code|state|key)=)[^&\s]+/g, '$1[redacted]').replace(/llngdel \S+/g, 'llngdel [redacted]').slice(0, 3000);
} finally {
  for (const c of contexts) await c.close().catch(() => {});
  await browser.close();
  flush();
}
if (!report.passed) process.exitCode = 1;
