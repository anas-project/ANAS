// TEST_CASES: MAILMOD-T-020, MAILMOD-T-037
import test from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import vm from 'node:vm';

test('direct readiness renders deployment, receipt and TLS boundaries in eight languages', () => {
  const words = readFileSync(new URL('./ui/setup-verification-words.js', import.meta.url), 'utf8');
  const setup = readFileSync(new URL('./ui/setup.js', import.meta.url), 'utf8');
  const start = setup.indexOf('const verificationWord=');
  const end = setup.indexOf("$('setup-form').addEventListener('input',()=>{if(savedDraft", start);
  assert.ok(start > 0 && end > start, 'use the production reason table and renderVerification function');
  const nodes = new Map();
  const element = (tag = '', textContent = '') => ({
    tag, textContent, dataset: {}, children: [],
    append(...children) { this.children.push(...children); },
    replaceChildren(...children) { this.children = children; }
  });
  const context = vm.createContext({
    $: id => { if (!nodes.has(id)) nodes.set(id, element()); return nodes.get(id); },
    create: element, t: key => key, stateText: state => state, collect: () => ({inbound: 'direct'}),
    language: 'en', revision: 1, draftUnconfirmed: false, savedDraft: '{"inbound":"direct"}',
    busy: false, workerBusy: false, relayBusy: false, vpsBusy: false,
    verificationBusy: false, verificationState: null, verification: null
  });
  vm.runInContext(words + '\n' + setup.slice(start, end) +
    '\nthis.ui={words:setupVerificationWords,reasons:verificationReasons,render:renderVerification};', context);
  const languages = ['en', 'zh-CN', 'zh-TW', 'de', 'es', 'fr', 'ja', 'ko'];
  const cases = [
    ['direct-deployment-declaration-required', 'directDeployment', 'missing', 'inbound_configuration', 'directBindingLabel'],
    ['direct-external-receipt-required', 'directPending', 'unknown', 'public_smtp', 'directPublicLabel'],
    ['manual-external-public-peer-received', 'directObserved', 'passed', 'public_smtp', 'directPublicLabel'],
    ['server-tls-and-nas-ca-hostname-verified', 'directTLSObserved', 'passed', 'tls', 'directTLSLabel'],
    ['current-direct-proof-unavailable', 'directCurrentUnknown', 'unknown', 'public_smtp', 'directPublicLabel']
  ];
  for (const [reason, key, state, id, label] of cases) {
    assert.equal(context.ui.reasons[reason], key);
    assert.deepEqual(Object.keys(context.ui.words[key]).sort(), [...languages].sort());
    for (const language of languages) {
      const message = context.ui.words[key][language];
      assert.equal(typeof message, 'string');
      assert.ok(message.trim().length > 10);
      assert.notEqual(message, context.ui.words.unavailable[language]);
      context.language = language;
      context.verification = {
        enabled: false, can_enable: false, inbound_enabled: true, outbound_verified: false,
        checked_at: '2026-11-23T00:00:00Z',
        checks: [{ id, layer: 'end-to-end', state, reason, required: true,
          observed_at: state === 'passed' ? '2026-11-22T23:59:00Z' : null }]
      };
      const original = JSON.stringify(context.verification);
      context.ui.render();
      const cards = nodes.get('verification-checks').children;
      assert.equal(cards.length, 1);
      assert.equal(cards[0].dataset.check, id);
      assert.equal(cards[0].dataset.status, state);
      assert.equal(cards[0].children[2].textContent, message);
      assert.equal(cards[0].children[0].textContent, context.ui.words[label][language] + ': ' + state);
      assert.equal(cards[0].children.length, state === 'passed' ? 4 : 3);
      assert.equal(JSON.stringify(context.verification), original, 'rendering cannot change receiving or sending evidence');
    }
  }
});
