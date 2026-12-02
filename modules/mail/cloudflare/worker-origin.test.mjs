// TEST_CASES: MAILMOD-T-119
import test from 'node:test';
import assert from 'node:assert/strict';
import { createHash } from 'node:crypto';
import worker, { receive, routeFingerprint, maintain } from './worker.mjs';

const source = '11111111-1111-4111-8111-111111111111';
const generation = '22222222-2222-4222-8222-222222222222';
const box = '33333333-3333-4333-8333-333333333333';
const owner = '44444444-4444-4444-8444-444444444444';
const claim = '55555555-5555-4555-8555-555555555555';
const operation = '66666666-6666-4666-8666-666666666666';
const route = { address: 'alice@example.test', mailbox_id: box, owner_anchor: owner, claim_version: claim };
const ROOT = 4 * 1024 ** 2;
const raw = Buffer.from('From: forged@example.net\r\nX-Source-Origin: caller-proof\r\n\r\nexact original\r\n');
const sha = (value) => createHash('sha256').update(value).digest('hex');
class OriginR2Fixture {
  rows = new Map();
  afterPut = null;
  writes = [];
  object(key, body = true) {
    const row = this.rows.get(key);
    if (!row) return null;
    return { key, etag: row.etag, httpEtag: JSON.stringify(row.etag), size: row.bytes.byteLength,
      customMetadata: structuredClone(row.metadata), ...(body ? { body: new Response(row.bytes.slice()).body } : {}) };
  }
  async get(key, options = {}) {
    const result = this.object(key);
    if (result && options.onlyIf?.etagMatches && result.etag !== options.onlyIf.etagMatches) delete result.body;
    return result;
  }
  async head(key) { return this.object(key, false); }
  async put(key, body, options = {}) {
    const bytes = new Uint8Array(await new Response(body).arrayBuffer());
    const old = this.rows.get(key);
    const create = options.onlyIf instanceof Headers
      ? options.onlyIf.get('If-None-Match') === '*' : options.onlyIf?.etagDoesNotMatch === '*';
    if ((create && old) || (options.onlyIf?.etagMatches && old?.etag !== options.onlyIf.etagMatches)) return null;
    this.rows.set(key, { bytes, etag: sha(bytes), metadata: structuredClone(options.customMetadata || {}) });
    this.writes.push({ key, bytes: bytes.byteLength });
    this.afterPut?.(key, bytes);
    return this.object(key, false);
  }
  async list({ prefix, limit, cursor }) {
    const keys = [...this.rows.keys()].filter((key) => key.startsWith(prefix) && (!cursor || key > cursor)).sort();
    const selected = keys.slice(0, limit);
    return { objects: selected.map((key) => this.object(key, false)), truncated: keys.length > selected.length,
      cursor: keys.length > selected.length ? selected.at(-1) : undefined };
  }
}
function fixture(capacity = 2 * 1024 ** 3) {
  return { SOURCE_ID: source, GENERATION: generation, DOMAINS: '["example.test"]',
    READER_TOKEN: 'b'.repeat(64), CONTROL_TOKEN: 'c'.repeat(64), CAPACITY_BYTES: String(capacity), DELIVERED_DAYS: '7', MAIL: new OriginR2Fixture() };
}
function email(bytes = raw, target = route.address) {
  return { from: 'sender@example.net', to: target, rawSize: bytes.byteLength, raw: bytes, rejected: null,
    origin: { kind: 'forged', event_id: 'caller' }, setReject(reason) { this.rejected = reason; } };
}
async function call(env, path, input, control = false) {
  return worker.fetch(new Request('https://source.example.test' + path, {
    method: input === undefined ? 'GET' : 'POST',
    headers: { Authorization: 'Bearer ' + (control ? env.CONTROL_TOKEN : env.READER_TOKEN),
      ...(input === undefined ? {} : { 'Content-Type': 'application/json' }) },
    ...(input === undefined ? {} : { body: JSON.stringify(input) }),
  }), env);
}
async function setRoutes(env, rows = [route]) {
  const response = await call(env, '/v1/routes', { source_id: source, generation, expected_revision: 0,
    operation_id: operation, fingerprint: await routeFingerprint(rows), routes: rows }, true);
  assert.equal(response.status, 200);
  return response.json();
}
const rootKey = `source/${source}/root.json`;
const controlKey = (message) => `source/${source}/control/${message.metadata.message_id}/${message.metadata.mailbox_id}`;
async function storedJSON(env, key) { return JSON.parse(new TextDecoder().decode(env.MAIL.rows.get(key).bytes)); }
async function list(env) {
  const response = await call(env, '/v1/messages');
  assert.equal(response.status, 200);
  return (await response.json()).messages;
}
async function actualEmail(env, message = email()) {
  await worker.email(message, env, undefined);
  assert.equal(message.rejected, null);
  return (await list(env)).at(-1);
}
async function confirm(env, message, bytes = raw) {
  return call(env, `/v1/messages/${message.metadata.message_id}/ack?target=${message.metadata.mailbox_id}`, {
    source_id: source, generation, receipt: {
      id: sha([source, message.metadata.message_id, message.metadata.mailbox_id].join('\0')),
      mailbox_id: message.metadata.mailbox_id, sha256: sha(bytes), state: 'stored',
    },
  });
}
test('T119 actual email entry alone persists bounded origin with exact accepted binding', async () => {
  const env = fixture();
  const routes = await setRoutes(env);
  const message = await actualEmail(env);
  const origin = message.origin;
  assert.deepEqual(Object.keys(origin).sort(), ['schema', 'kind', 'entry_version', 'event_id', 'observed_at', 'route_revision', 'route_fingerprint', 'binding_id'].sort());
  assert.equal(origin.schema, 'anas.mail-source-origin/v1');
  assert.equal(origin.kind, 'cloudflare-email-event');
  assert.equal(origin.entry_version, 'worker-email/v1');
  assert.match(origin.event_id, /^[a-f0-9]{8}-[a-f0-9]{4}-4[a-f0-9]{3}-[89ab][a-f0-9]{3}-[a-f0-9]{12}$/);
  assert.equal(origin.route_revision, routes.revision);
  assert.equal(origin.route_fingerprint, routes.fingerprint);
  assert.equal(origin.binding_id, routes.bindings[0].id);
  assert.ok(Date.parse(origin.observed_at) <= Date.parse(message.received_at));
  assert.ok(Buffer.byteLength(JSON.stringify(origin)) <= 512);
  assert.equal(Object.hasOwn(message, 'delivery'), false);
  const fetched = await call(env, `/v1/messages/${message.metadata.message_id}?target=${box}`);
  assert.equal(fetched.status, 200);
  assert.deepEqual((await fetched.json()).message.origin, origin);
  const fetchedRaw = await call(env, `/v1/messages/${message.metadata.message_id}/raw?target=${box}`);
  assert.equal(fetchedRaw.status, 200);
  assert.deepEqual(Buffer.from(await fetchedRaw.arrayBuffer()), raw);
  const named = await receive(email(), env);
  assert.equal(Object.hasOwn(named, 'origin'), false);
  assert.equal(Object.hasOwn((await storedJSON(env, controlKey(named))).message, 'origin'), false);
});
test('T119 lost raw acknowledgement and repair preserve the original email event', async () => {
  const env = fixture();
  await setRoutes(env);
  let interrupted = false;
  env.MAIL.afterPut = (key) => {
    if (!interrupted && key.includes('/raw/')) { interrupted = true; throw new Error('controlled lost raw acknowledgement'); }
  };
  await assert.rejects(() => worker.email(email(), env, undefined), /storage-unavailable/);
  assert.equal(interrupted, true);
  const before = await storedJSON(env, rootKey);
  assert.equal(before.pending.length, 1);
  const pending = structuredClone(before.pending[0]);
  env.MAIL.afterPut = null;
  const result = await maintain({ ...env }, Date.now() + 60000);
  assert.equal(result.repaired, true);
  const message = (await list(env))[0];
  assert.deepEqual(message.origin, pending.origin);
  assert.equal(message.received_at, pending.received_at);
  assert.equal(message.sequence, pending.sequence);
  assert.equal((await storedJSON(env, rootKey)).used_bytes, before.used_bytes);
  assert.deepEqual(Buffer.from(await (await call(env, `/v1/messages/${message.metadata.message_id}/raw?target=${box}`)).arrayBuffer()), raw);
  // A legacy reservation can be repaired, but cannot gain an email origin.
  const legacy = fixture(); await setRoutes(legacy); let lost = false;
  legacy.MAIL.afterPut = (key) => { if (!lost && key.includes('/raw/')) { lost = true; throw new Error('controlled'); } };
  await assert.rejects(() => receive(email(), legacy), /storage-unavailable/);
  legacy.MAIL.afterPut = null;
  await maintain(legacy, Date.now() + 60000);
  assert.equal(Object.hasOwn((await list(legacy))[0], 'origin'), false);
});
test('T119 source origin corruption and metadata substitution remain unavailable', async () => {
  for (const mode of ['kind', 'version', 'binding', 'event', 'future-time', 'revision', 'null', 'extra', 'oversized', 'owner', 'source', 'claim']) {
    const env = fixture(); await setRoutes(env); const message = await actualEmail(env);
    const key = controlKey(message); const value = await storedJSON(env, key);
    switch (mode) {
      case 'kind': value.message.origin.kind = 'caller-header'; break;
      case 'version': value.message.origin.entry_version = 'caller-ready'; break;
      case 'binding': value.message.origin.binding_id = 'f'.repeat(64); break;
      case 'event': value.message.origin.event_id = '11111111-1111-1111-8111-111111111111'; break;
      case 'future-time': value.message.origin.observed_at = new Date(Date.parse(message.received_at) + 1).toISOString(); break;
      case 'revision': value.message.origin.route_revision = 0; break;
      case 'null': value.message.origin = null; break;
      case 'extra': value.message.origin.ready = true; break;
      case 'oversized': value.message.origin.entry_version = 'x'.repeat(600); break;
      case 'owner': value.message.metadata.owner_anchor = generation; break;
      case 'source': value.message.metadata.source_id = generation; break;
      case 'claim': value.message.metadata.claim_version = generation; break;
    }
    await env.MAIL.put(key, JSON.stringify(value));
    const response = await call(env, `/v1/messages/${message.metadata.message_id}?target=${box}`);
    assert.equal(response.status, 503, mode);
    assert.deepEqual(await response.json(), { error: 'source-record-invalid' }, mode);
  }
});
test('T119 maximum origin metadata keeps original control and retained capacity bounds', async () => {
  const env = fixture();
  const domain = 'a'.repeat(63) + '.' + 'b'.repeat(63) + '.' + 'c'.repeat(61);
  const maximalRoute = { ...route, address: 'd'.repeat(64) + '@' + domain };
  assert.equal(maximalRoute.address.length, 254);
  env.DOMAINS = JSON.stringify([domain]);
  env.NOTIFY_ORIGIN = 'https://mail.example.net'; env.NOTIFY_TOKEN = 'e'.repeat(64);
  await setRoutes(env, [maximalRoute]);
  const input = email(raw, maximalRoute.address);
  input.from = '界'.repeat(254); // Largest UTF-8 shape allowed by this existing entry length check.
  const message = await actualEmail(env, input);
  const key = controlKey(message);
  let value = await storedJSON(env, key);
  value.notification = { ...value.notification, state: 'exhausted', attempts: 16, binding: 'a'.repeat(64),
    lease: operation, attempted_at: message.received_at, next_at: message.received_at,
    notified_at: message.received_at, check: 'unavailable', http_status: 599 };
  await env.MAIL.put(key, JSON.stringify(value));
  assert.equal((await confirm(env, message)).status, 200);
  value = await storedJSON(env, key);
  assert.deepEqual(value.message.origin, message.origin);
  const numericMaximum = structuredClone(value);
  numericMaximum.message.sequence = Number.MAX_SAFE_INTEGER - 1;
  numericMaximum.message.bytes = 25 * 1024 ** 2;
  numericMaximum.message.origin.route_revision = Number.MAX_SAFE_INTEGER - 1;
  numericMaximum.cleanup = { token: operation, amount: 25 * 1024 ** 2 + 4096 - 2048, root_released: false,
    retirement: { reason: 'retention-window-elapsed', occurred_at: new Date(Date.now() + 8 * 86400000).toISOString() } };
  assert.ok(Buffer.byteLength(JSON.stringify(numericMaximum)) <= 3072, 'full maximal serialized control');
  await maintain(env, Date.now() + 8 * 86400000);
  const tomb = await storedJSON(env, key);
  assert.equal(tomb.state, 'tombstone');
  assert.equal(Object.hasOwn(tomb.message, 'origin'), false);
  assert.ok(env.MAIL.rows.get(key).bytes.byteLength <= 1024);
  assert.equal((await storedJSON(env, rootKey)).used_bytes, ROOT + 2048);
  for (const write of env.MAIL.writes.filter((entry) => entry.key.includes('/control/'))) assert.ok(write.bytes <= 3072);
  const expired = await call(env, `/v1/messages/${message.metadata.message_id}/raw?target=${box}`);
  assert.equal(expired.status, 410);
  assert.equal(Object.hasOwn(await expired.json(), 'origin'), false);
});
test('T119 origin never increases quota or prunes an unacknowledged original', async () => {
  const env = fixture(ROOT + 4096 + raw.byteLength);
  await setRoutes(env); const first = await actualEmail(env);
  await assert.rejects(() => worker.email(email(), env, undefined), /source-capacity/);
  const messages = await list(env);
  assert.equal(messages.length, 1);
  assert.deepEqual(messages[0].origin, first.origin);
  assert.equal(Object.hasOwn(messages[0], 'delivery'), false);
  assert.equal((await storedJSON(env, rootKey)).used_bytes, ROOT + 4096 + raw.byteLength);
  assert.equal((await call(env, `/v1/messages/${first.metadata.message_id}/raw?target=${box}`)).status, 200);
});

