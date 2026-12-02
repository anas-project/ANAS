// TEST_CASES: MAILMOD-T-039
import test from 'node:test';
import assert from 'node:assert/strict';
import { createHmac, webcrypto } from 'node:crypto';
import { notificationConfiguration, sendNotification } from './notification.mjs';

if (!globalThis.crypto) globalThis.crypto = webcrypto;
const env = {
  NOTIFY_ORIGIN: 'https://MAIL.example.net:443',
  NOTIFY_TOKEN: 'c'.repeat(64), READER_TOKEN: 'a'.repeat(64), CONTROL_TOKEN: 'b'.repeat(64),
};
const notice = {
  source_id: '11111111-1111-4111-8111-111111111111',
  generation: '22222222-2222-4222-8222-222222222222',
  notification_id: '33333333-3333-4333-8333-333333333333',
  message_id: 'owned-canary-message',
  mailbox_id: '44444444-4444-4444-8444-444444444444',
};
const config = notificationConfiguration(env);
const endpoint = 'https://mail.example.net/api/ingress/notify';
const now = Date.now();
const ack = () => new Response(JSON.stringify({
  schema: 'anas.mail-notification/v1', source_id: notice.source_id,
  generation: notice.generation, notification_id: notice.notification_id, accepted: true,
}), { status: 202, headers: { 'Content-Type': 'application/json' } });

// Transport fixtures are local functions, never real requests or cloud facts.
test('NotificationV2 Worker signs exactly its actual HTTPS destination', async () => {
  const previous = globalThis.fetch;
  let calls = 0;
  globalThis.fetch = async (target, options) => {
    calls++;
    const body = JSON.parse(options.body);
    assert.equal(target, endpoint);
    assert.equal(body.endpoint, target);
    assert.equal(body.schema, 'anas.mail-notification/v2');
    assert.equal(options.redirect, 'manual');
    assert.equal(body.message_id, notice.message_id);
    const signature = createHmac('sha256', Buffer.from(env.NOTIFY_TOKEN, 'hex'))
      .update(options.headers['X-ANAS-Mail-Time'] + '.' + options.body).digest('hex');
    assert.equal(options.headers['X-ANAS-Mail-Signature'], signature);
    return ack();
  };
  try {
    const result = await sendNotification(config, notice, now);
    assert.equal(result.state, 'notified');
    assert.equal(calls, 1);
  } finally { globalThis.fetch = previous; }
});

test('NotificationV2 Worker never follows a cross-target redirect', async () => {
  const previous = globalThis.fetch;
  let calls = 0;
  globalThis.fetch = async (_target, options) => {
    calls++;
    assert.equal(options.redirect, 'manual');
    return new Response('', { status: 307, headers: { Location: 'https://foreign.example.net/api/ingress/notify' } });
  };
  try {
    const result = await sendNotification(config, notice, now);
    assert.equal(result.state, 'configuration-error');
    assert.equal(result.check, 'http-response');
    assert.equal(calls, 1);
  } finally { globalThis.fetch = previous; }
});

test('NotificationV2 Worker preserves failure result and rejects non-origin destinations', async () => {
  const previous = globalThis.fetch;
  let calls = 0;
  globalThis.fetch = async () => { calls++; throw new Error('controlled transport failure'); };
  try {
    const failed = await sendNotification(config, notice, now);
    assert.equal(failed.state, 'failed');
    assert.equal(failed.check, 'unreachable');
    for (const origin of ['http://mail.example.net', 'https://mail.example.net/other', 'https://mail.example.net?next=foreign']) {
      const result = await sendNotification({ ...config, origin }, notice, now);
      assert.equal(result.state, 'configuration-error');
      assert.equal(result.check, 'invalid-endpoint');
    }
    assert.equal(calls, 1);
  } finally { globalThis.fetch = previous; }
});
