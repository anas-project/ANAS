// IMMI-R-001..005, IMMI-R-007, IMMI-R-010 (trusted admin role loss) under LLNG on a disposable test stack.
// Must start on an empty Immich database. Input (0600 JSON, ANAS_IMMICH_INPUT): {app, iam, admin_group,
// people:{admin, admin2, user, user2, user3: {username,password,anchor}}}. Control verbs (ANAS_TEST_CONTROL_DIR):
// sql <db> <query>, setmail/getmail, pause/unpause, removemembers. Writes ANAS_IMMICH_STATE (0600) with the
// seeded asset ids/hashes and a user API key for the lifecycle checks. Reports carry no tokens or codes.
import {readFile, writeFile} from 'node:fs/promises';
import {existsSync, readFileSync, writeFileSync} from 'node:fs';
import {createHash} from 'node:crypto';
import assert from 'node:assert/strict';
import {chromium, request as httpRequest} from '@playwright/test';

const cfg = JSON.parse(await readFile(process.env.ANAS_IMMICH_INPUT, 'utf8'));
const app = new URL(cfg.app), iam = new URL(cfg.iam), P = cfg.people;
const domain = process.env.ANAS_TEST_DOMAIN || 'llngtest.invalid';
for (const u of [app, iam]) assert.ok(u.hostname.endsWith('.' + domain), 'only the fake test domain is allowed');
const out = process.env.ANAS_IMMICH_REPORT, control = process.env.ANAS_TEST_CONTROL_DIR;
const only = new Set((process.env.ANAS_IMMICH_ONLY || 'r001,r002,r003,r004,r005,r007,r010').split(','));
const report = {passed: false, checks: [], observed: {}};
const state = {};
const flush = () => writeFileSync(out, JSON.stringify(report, null, 2) + '\n', {mode: 0o600});
const record = (name, value) => { report.checks.push(value === undefined ? {name, passed: true} : {name, value, passed: true}); flush(); };
const browser = await chromium.launch({headless: true, args: [`--host-resolver-rules=MAP *.${domain} ${process.env.ANAS_TEST_ENTRY_IP || '127.0.0.1'}`, '--no-proxy-server']});
const contexts = [];
let seq = 0;
const sha = b => createHash('sha256').update(b).digest('hex');
const q = s => s.replace(/'/g, "''");

async function ctl(line, timeout = 360000) {
  const id = `${Date.now()}-${++seq}`;
  writeFileSync(`${control}/${id}.req`, line + '\n');
  const deadline = Date.now() + timeout;
  while (Date.now() < deadline) {
    if (existsSync(`${control}/${id}.done`)) {
      const answer = readFileSync(`${control}/${id}.done`, 'utf8');
      assert.ok(!answer.startsWith('error'), `control ${line.split(' ')[0]} failed: ${answer}`);
      return answer.trim();
    }
    await new Promise(r => setTimeout(r, 300));
  }
  throw new Error('control timeout: ' + line.split(' ')[0]);
}
const sql = query => ctl(`sql immich ${query}`);

async function context() {
  const c = await browser.newContext({ignoreHTTPSErrors: true}); contexts.push(c);
  const page = await c.newPage(); page.setDefaultNavigationTimeout(90000); page.setDefaultTimeout(60000);
  return {c, page};
}

// Native Immich OIDC sign-in (autoLaunch). Returns the /api/oauth/callback result: {status, body}.
// gate: optional promise the callback request waits on (concurrent first sign-in).
async function signIn(page, who, gate) {
  let result = null;
  if (gate) await page.route('**/api/oauth/callback', async route => { await gate; await route.continue(); });
  const done = page.waitForResponse(r => new URL(r.url()).pathname === '/api/oauth/callback', {timeout: 120000})
    .then(async r => { result = {status: r.status(), body: await r.json().catch(() => ({}))}; });
  await page.goto(app.origin + '/auth/login', {waitUntil: 'domcontentloaded'});
  await page.waitForURL(u => u.hostname === iam.hostname, {timeout: 60000});
  const user = page.locator('input[name=user]').filter({visible: true}).first();
  await user.fill(who.username);
  const password = page.locator('input[type=password]').filter({visible: true}).first();
  await password.fill(who.password);
  await page.locator('form').filter({has: password}).first().locator('[type=submit]').first().click();
  await done;
  return result;
}

async function api(page, method, path, body, headers = {}) {
  return page.evaluate(async ([method, path, body, headers]) => {
    const init = {method, headers: {...headers}, credentials: 'include'};
    if (body !== undefined) { init.headers['Content-Type'] = 'application/json'; init.body = JSON.stringify(body); }
    const r = await fetch(path, init);
    let json = null; try { json = await r.json(); } catch {}
    return {status: r.status, body: json};
  }, [method, path, body, headers]);
}

// Synthetic media made in the browser: a JPEG photo and a short WebM video.
async function media(page, tag) {
  return page.evaluate(async tag => {
    const c = document.createElement('canvas'); c.width = 320; c.height = 240;
    const g = c.getContext('2d');
    g.fillStyle = '#' + (Math.random() * 0xffffff | 0).toString(16).padStart(6, '0'); g.fillRect(0, 0, 320, 240);
    g.fillStyle = '#fff'; g.font = '28px sans-serif'; g.fillText(tag + ' ' + Date.now(), 10, 120);
    const jpeg = await new Promise(r => c.toBlob(r, 'image/jpeg', 0.9));
    const stream = c.captureStream(10), rec = new MediaRecorder(stream, {mimeType: 'video/webm'}), parts = [];
    rec.ondataavailable = e => parts.push(e.data);
    const stopped = new Promise(r => rec.onstop = r);
    rec.start();
    for (let i = 0; i < 15; i++) { g.fillStyle = `hsl(${i * 24},70%,50%)`; g.fillRect(i * 20, 0, 20, 240); await new Promise(r => setTimeout(r, 100)); }
    rec.stop(); await stopped;
    const webm = new Blob(parts, {type: 'video/webm'});
    const b64 = async b => btoa(String.fromCharCode(...new Uint8Array(await b.arrayBuffer())));
    return {jpeg: await b64(jpeg), webm: await b64(webm)};
  }, tag);
}

async function upload(page, name, b64, mime) {
  return page.evaluate(async ([name, b64, mime]) => {
    const bytes = Uint8Array.from(atob(b64), ch => ch.charCodeAt(0));
    const f = new FormData();
    for (const [k, v] of Object.entries({deviceAssetId: name, deviceId: 'anas-release-e2e', fileCreatedAt: new Date().toISOString(), fileModifiedAt: new Date().toISOString()})) f.append(k, v);
    f.append('assetData', new Blob([bytes], {type: mime}), name);
    const r = await fetch('/api/assets', {method: 'POST', body: f, credentials: 'include'});
    return {status: r.status, body: await r.json().catch(() => null)};
  }, [name, b64, mime]);
}

async function bytes(page, path, headers = {}) {
  return page.evaluate(async ([path, headers]) => {
    const r = await fetch(path, {credentials: 'include', headers});
    const b = new Uint8Array(await r.arrayBuffer());
    let s = ''; for (const x of b) s += String.fromCharCode(x);
    return {status: r.status, b64: btoa(s)};
  }, [path, headers]);
}

const users = async where => JSON.parse(await sql(`SELECT coalesce(json_agg(json_build_object('id',id,'oauthId',"oauthId",'email',email,'isAdmin',"isAdmin",'deletedAt',"deletedAt") ORDER BY "createdAt"),'[]')::text FROM "user" ${where || ''}`));

try {
  const adm = await context();
  if (only.has('r001')) {
    assert.equal((await users()).length, 0, 'R-001 needs an empty Immich database');
    const visitor = await context();
    const first = await signIn(visitor.page, P.user);
    assert.ok(first.status >= 400 && !first.body?.accessToken, 'ordinary first visitor refused');
    assert.equal((await users()).length, 0);
    record('on an empty database an ordinary OIDC visitor is refused and no account is created', first.status);
    const created = await signIn(adm.page, P.admin);
    assert.ok([200, 201].includes(created.status) && created.body.isAdmin === true, 'trusted admin role creates the first admin');
    const rows = await users();
    assert.equal(rows.length, 1); assert.equal(rows[0].oauthId, P.admin.anchor); assert.equal(rows[0].isAdmin, true);
    state.admin_id = rows[0].id;
    record('the LLNG trusted admin role natively creates the first Immich admin bound to the directory anchor');
  } else {
    await signIn(adm.page, P.admin);
  }

  const usr = await context();
  if (only.has('r002')) {
    const r = await signIn(usr.page, P.user);
    assert.ok([200, 201].includes(r.status) && r.body.isAdmin === false);
    const row = (await users(`WHERE "oauthId"='${q(P.user.anchor)}'`))[0];
    assert.equal(row.id, r.body.userId); assert.equal(row.oauthId, P.user.anchor);
    state.user_id = row.id;
    record('JIT user: Immich oauthId equals the directory anchor (LLNG sub)');
    // Same sub, new directory email: the anchor sidecar would restore the derived address, so pause it briefly.
    const oldMail = await ctl(`getmail ${P.user.username}`), oldMail2 = await ctl(`getmail ${P.user2.username}`);
    const newMail = `changed-${Date.now()}@${domain}`;
    await ctl('pause samba_dc_anchor');
    try {
      await ctl(`setmail ${P.user.username} ${newMail}`);
      const again = await context();
      const r2 = await signIn(again.page, P.user);
      assert.ok([200, 201].includes(r2.status)); assert.equal(r2.body.userId, row.id);
      assert.equal((await users(`WHERE "oauthId"='${q(P.user.anchor)}'`)).length, 1);
      report.observed.email_after_change = (await users(`WHERE id='${row.id}'`))[0].email === newMail ? 'updated' : 'kept';
      record('after a directory email change the same sub signs in to the same internal user id');

      if (only.has('r003')) {
        // A different sub presents the email the bound Immich user currently holds.
        const bound = (await users(`WHERE id='${row.id}'`))[0].email;
        await ctl(`setmail ${P.user2.username} ${bound}`);
        const other = await context();
        const r3 = await signIn(other.page, P.user2);
        assert.ok(r3.status >= 400 && !r3.body?.accessToken, 'email collision from another sub refused');
        assert.equal((await users(`WHERE "oauthId"='${q(P.user2.anchor)}'`)).length, 0);
        const kept = (await users(`WHERE id='${row.id}'`))[0];
        assert.equal(kept.oauthId, P.user.anchor);
        record('a different sub using an already bound email is refused and the original binding is unchanged', r3.status);
      }
    } finally {
      await ctl(`setmail ${P.user.username} ${oldMail}`).catch(() => {});
      await ctl(`setmail ${P.user2.username} ${oldMail2}`).catch(() => {});
      await ctl('unpause samba_dc_anchor');
    }
  }

  if (only.has('r004')) {
    const me = await api(usr.page, 'GET', '/api/users/me');
    assert.equal(me.status, 200);
    const binding = `WHERE id IN ('${state.admin_id}','${state.user_id}')`;
    const before = JSON.stringify(await users(binding));
    const sentinel = `local-denied-${Date.now()}@${domain}`, password = 'Xx9!' + Date.now();
    const local = {email: sentinel, password, name: 'Denied local fixture'};
    const cases = [
      [usr, 'POST', '/api/auth/admin-sign-up', local], [adm, 'POST', '/api/admin/users', local],
      [usr, 'POST', '/api/oauth/unlink', {}], [adm, 'POST', '/api/admin/auth/unlink-all', {}],
      [usr, 'POST', '/api/auth/change-password', {password: 'x', newPassword: password}],
      [usr, 'POST', '/api/oauth/link', {url: app.origin + '/auth/login?code=forbidden&state=forbidden'}],
      [usr, 'PUT', '/api/users/me', {password}], [adm, 'PUT', `/api/admin/users/${state.user_id}`, {password}],
      [usr, 'POST', '/api/auth/login', {email: sentinel, password}],
    ];
    const statuses = [];
    for (const [who, method, path, body] of cases) {
      const r = await api(who.page, method, path, body);
      statuses.push({method, path: path.replace(state.user_id, ':id'), status: r.status});
      assert.ok([400, 401, 403].includes(r.status), `${method} ${path} refused`);
    }
    assert.equal(JSON.stringify(await users(binding)), before);
    assert.equal(await sql(`SELECT count(*) FROM "user" WHERE email='${q(sentinel)}' OR "oauthId" IS NULL OR btrim("oauthId")='' OR (password IS NOT NULL AND password<>'')`), '0');
    report.observed.entry_statuses = statuses;
    record('local/setup/password/link/unlink/global-unlink/password-login entries are refused without changing bindings', statuses.length);
  }

  if (only.has('r005')) {
    // Concurrent first sign-in of one sub: hold every callback, then release together.
    let release; const gate = new Promise(r => release = r);
    const many = await Promise.all([0, 1, 2, 3].map(() => context()));
    const pending = many.map(m => signIn(m.page, P.user3, gate));
    // Wait until all four browsers have reached the held callback.
    await Promise.all(many.map(m => m.page.waitForURL(u => u.hostname === app.hostname, {timeout: 120000})));
    await new Promise(r => setTimeout(r, 1500));
    release();
    const results = await Promise.all(pending);
    const ok = results.filter(r => [200, 201].includes(r.status));
    assert.ok(ok.length >= 1, 'at least one concurrent first sign-in succeeds');
    assert.ok(results.filter(r => !ok.includes(r)).every(r => !r.body?.accessToken));
    const rows = await users(`WHERE "oauthId"='${q(P.user3.anchor)}'`);
    assert.equal(rows.length, 1); assert.ok(ok.every(r => r.body.userId === rows[0].id));
    report.observed.concurrent_statuses = results.map(r => r.status);
    record('four concurrent first sign-ins of one sub leave exactly one binding', results.map(r => r.status).join(','));
    // Soft delete, then the same sub signs in again: no new binding, no takeover.
    const asset = await upload(many[0].page, 'user3-owned.jpg', (await media(many[0].page, 'u3')).jpeg, 'image/jpeg');
    assert.ok([200, 201].includes(asset.status));
    const del = await api(adm.page, 'DELETE', `/api/admin/users/${rows[0].id}`, {force: false});
    assert.ok([200, 204].includes(del.status), 'admin soft delete');
    const back = await context();
    const r = await signIn(back.page, P.user3);
    assert.ok(!([200, 201].includes(r.status) && r.body.userId !== rows[0].id), 'no new account after soft delete');
    const after = await users(`WHERE "oauthId"='${q(P.user3.anchor)}'`);
    assert.equal(after.length, 1); assert.equal(after[0].id, rows[0].id); assert.ok(after[0].deletedAt, 'still soft-deleted');
    assert.equal(await sql(`SELECT "ownerId" FROM asset WHERE id='${asset.body.id}'`), rows[0].id);
    report.observed.soft_deleted_signin_status = r.status;
    record('after soft delete the same sub gets no new binding and the old assets keep their owner', r.status);
  }

  if (only.has('r007')) {
    const m = await media(usr.page, 'user');
    const photo = await upload(usr.page, 'release-photo.jpg', m.jpeg, 'image/jpeg');
    const video = await upload(usr.page, 'release-video.webm', m.webm, 'video/webm');
    assert.ok([200, 201].includes(photo.status) && [200, 201].includes(video.status), 'photo and video upload');
    const hashes = {[photo.body.id]: sha(Buffer.from(m.jpeg, 'base64')), [video.body.id]: sha(Buffer.from(m.webm, 'base64'))};
    for (const [id, h] of Object.entries(hashes)) {
      const o = await bytes(usr.page, `/api/assets/${id}/original`);
      assert.equal(o.status, 200); assert.equal(sha(Buffer.from(o.b64, 'base64')), h);
    }
    record('Web API uploads a photo and a video and reads back identical originals');
    let thumbs;
    for (let i = 0; i < 60; i++) {
      thumbs = await Promise.all(Object.keys(hashes).map(id => bytes(usr.page, `/api/assets/${id}/thumbnail?size=thumbnail`)));
      if (thumbs.every(t => t.status === 200 && t.b64.length > 100)) break;
      await usr.page.waitForTimeout(5000);
    }
    assert.ok(thumbs.every(t => t.status === 200), 'thumbnails generated for photo and video');
    record('photo and video thumbnails are generated');
    const album = await api(usr.page, 'POST', '/api/albums', {albumName: 'release album', assetIds: [photo.body.id]});
    assert.ok([200, 201].includes(album.status));
    const add = await api(usr.page, 'PUT', `/api/albums/${album.body.id}/assets`, {ids: [video.body.id]});
    assert.equal(add.status, 200);
    const ren = await api(usr.page, 'PATCH', `/api/albums/${album.body.id}`, {albumName: 'release album renamed'});
    assert.equal(ren.status, 200);
    const got = await api(usr.page, 'GET', `/api/albums/${album.body.id}`);
    assert.equal(got.body.albumName, 'release album renamed'); assert.equal(got.body.assetCount ?? got.body.assets?.length, 2);
    record('album create, add asset and rename work');
    const key = await api(usr.page, 'POST', '/api/api-keys', {name: 'release-lifecycle', permissions: ['all']});
    assert.ok([200, 201].includes(key.status));
    Object.assign(state, {user_id: state.user_id, hashes, album_id: album.body.id, album_name: 'release album renamed', api_key: key.body.secret, user_anchor: P.user.anchor});
  }

  if (only.has('r010')) {
    // admin2 is a second directory admin; the first admin keeps its role.
    const a2 = await context();
    const r = await signIn(a2.page, P.admin2);
    assert.ok([200, 201].includes(r.status) && r.body.isAdmin === true);
    const before = (await users(`WHERE "oauthId"='${q(P.admin2.anchor)}'`))[0];
    const asset = await upload(a2.page, 'admin2.jpg', (await media(a2.page, 'a2')).jpeg, 'image/jpeg');
    const key = await api(a2.page, 'POST', '/api/api-keys', {name: 'admin2', permissions: ['all']});
    const share = await api(a2.page, 'POST', '/api/shared-links', {type: 'INDIVIDUAL', assetIds: [asset.body.id]});
    assert.ok([200, 201].includes(key.status) && [200, 201].includes(share.status));
    // Probe only the credentials issued before the role loss. The open Immich page may silently sign in
    // again through the still valid LLNG session; that new session must not count as the old one.
    const oldCookies = await a2.c.cookies(app.origin);
    await a2.page.close();
    const probe = async (cookies, headers, path) => {
      const ctx = await httpRequest.newContext({ignoreHTTPSErrors: true, storageState: {cookies, origins: []}});
      try { return (await ctx.get(app.origin + path, {headers, maxRedirects: 0})).status(); } finally { await ctx.dispose(); }
    };
    const status = async () => ({
      session: await probe(oldCookies, {}, '/api/users/me'),
      api_key: await probe([], {'x-api-key': key.body.secret}, '/api/users/me'),
      share: await probe([], {}, '/api/shared-links/me?key=' + encodeURIComponent(share.body.key)),
    });
    assert.deepEqual(await status(), {session: 200, api_key: 200, share: 200});
    const t0 = Date.now();
    await ctl(`removemembers ${cfg.admin_group} ${P.admin2.username}`);
    let s;
    for (let i = 0; i < 84; i++) { s = await status(); if (s.session !== 200 && s.api_key !== 200 && s.share !== 200) break; await new Promise(r => setTimeout(r, 5000)); }
    assert.ok(s.session !== 200 && s.api_key !== 200 && s.share !== 200, 'old session, API key and share revoked: ' + JSON.stringify(s));
    report.observed.admin_loss = {...s, seconds: Math.round((Date.now() - t0) / 1000)};
    const after = (await users(`WHERE "oauthId"='${q(P.admin2.anchor)}'`))[0];
    assert.equal(after.id, before.id); assert.equal(after.oauthId, before.oauthId);
    assert.equal(await sql(`SELECT count(*) FROM asset WHERE id='${asset.body.id}' AND "deletedAt" IS NULL`), '1');
    record('losing the trusted admin role revokes the earlier session, API key and share without deleting media or rebinding', report.observed.admin_loss.seconds);
    const again = await context();
    const r2 = await signIn(again.page, P.admin2);
    assert.ok([200, 201].includes(r2.status)); assert.equal(r2.body.userId, before.id); assert.equal(r2.body.isAdmin, false);
    record('the next sign-in keeps the same Immich user and is no longer admin');
  }
  report.passed = true;
} catch (error) {
  let message = String(error?.stack || error);
  for (const p of Object.values(P)) if (p.password) message = message.split(p.password).join('[redacted]');
  report.error = message.replace(/^.*\b(?:cookie|set-cookie|authorization|x-api-key):.*$/gim, '[header redacted]').replace(/([?&](?:code|state|key)=)[^&\s]+/g, '$1[redacted]').slice(0, 3000);
} finally {
  for (const c of contexts) await c.close().catch(() => {});
  await browser.close();
  if (process.env.ANAS_IMMICH_STATE) writeFileSync(process.env.ANAS_IMMICH_STATE, JSON.stringify(state), {mode: 0o600});
  await writeFile(out, JSON.stringify(report, null, 2) + '\n', {mode: 0o600});
}
if (!report.passed) process.exitCode = 1;
