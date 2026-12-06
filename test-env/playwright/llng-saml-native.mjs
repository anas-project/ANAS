// TEST_CASES: LLNG-READY-T-010
// Protocol-only SP: signed assertions are verified by the pinned crewjam fixture.
import assert from 'node:assert/strict';
import {controlFixture, controlled} from './fixture-control.mjs';
import {readFile, writeFile} from 'node:fs/promises';
import {execFileSync, spawnSync} from 'node:child_process';
import {chromium, request as httpRequest, expect as nativeExpect} from '@playwright/test';
const expect = nativeExpect.configure({timeout: 60000});
const cfg = JSON.parse(await readFile(process.env.ANAS_SAML_BROWSER_INPUT, 'utf8'));
assert.equal(new URL(cfg.issuer).hostname, 'auth.llngtest.invalid');
assert.equal(cfg.entity_id, 'urn:anas:e2e:llng:saml');
assert.equal(process.platform, 'linux');
// Directory modes come from test-env/scripts/llng-saml-fixture.py: run locally on the finance
// release host, or by the disposable stack's runner through its control channel.
if (!controlled()) assert.equal(process.env.DOCKER_HOST, 'unix:///run/anas-release-test-1102.sock');
const browser = process.env.ANAS_TEST_BROWSER_WS_ENDPOINT
  ? await chromium.connect(process.env.ANAS_TEST_BROWSER_WS_ENDPOINT)
  : await chromium.launch({headless: true, args: [`--host-resolver-rules=MAP *.llngtest.invalid ${process.env.ANAS_TEST_ENTRY_IP || '127.0.0.1'}`, '--no-proxy-server']});
const report = {passed: false, checks: []};
const contexts = [];
function fixture(...args) {
  if (controlled()) return controlFixture('llng-saml-fixture', ...args);
  return execFileSync('python3', [new URL('../scripts/llng-saml-fixture.py', import.meta.url).pathname, ...args], {stdio: ['ignore', 'pipe', 'pipe'], timeout: 600000});
}
const mode = name => fixture('mode', name);
if (cfg.register) fixture('register');
if (!cfg.metadata) {
  // IdP metadata as LLNG publishes it.
  const api = await httpRequest.newContext({ignoreHTTPSErrors: true});
  const r = await api.get(cfg.issuer + '/saml/metadata'); assert.equal(r.status(), 200);
  cfg.metadata = cfg.evidence_dir + '/idp-metadata.xml'; await writeFile(cfg.metadata, await r.body(), {mode: 0o600});
  await api.dispose();
}
async function assertion(name, allowed, username = cfg.username, role = 'user') {
  mode(name);
  const request = JSON.parse(execFileSync(cfg.verifier, ['request', '--metadata', cfg.metadata, '--entity-id', cfg.entity_id, '--acs-url', cfg.acs, '--sso-url', cfg.issuer + '/saml/singleSignOn'], {encoding: 'utf8'}));
  const context = await browser.newContext({ignoreHTTPSErrors: true}); contexts.push(context);
  const page = await context.newPage(); page.setDefaultNavigationTimeout(90000);
  let response;
  await context.route(cfg.acs, async route => {
    const form = new URLSearchParams(route.request().postData());
    response = form.get('SAMLResponse');
    await route.fulfill({contentType: 'text/html', body: '<!doctype html><title>SAML protocol fixture</title>Assertion received'});
  });
  const url = new URL(cfg.issuer + '/saml/singleSignOn'); url.searchParams.set('SAMLRequest', request.request); url.searchParams.set('RelayState', name);
  await page.goto(url.href, {waitUntil: 'domcontentloaded'});
  const user = page.locator('input[name=user]').first();
  await user.fill(username); await page.locator('input[name=password]').first().fill(cfg.password);
  await page.locator('form').filter({has: user}).locator('[type=submit]').first().click({noWaitAfter: true});
  if (allowed) {
    await expect.poll(() => Boolean(response)).toBe(true);
    const path = cfg.evidence_dir + '/' + name + '.response'; await writeFile(path, response, {mode: 0o600});
    const args = ['verify', '--metadata', cfg.metadata, '--entity-id', cfg.entity_id, '--acs-url', cfg.acs, '--response', path, '--request-id', request.id, '--name-id', cfg.anchor, '--name-id-format', 'urn:oasis:names:tc:SAML:2.0:nameid-format:persistent', '--attribute', 'anasIdentityAnchor=' + cfg.anchor, '--attribute', 'anasRole=' + role];
    const verified = JSON.parse(execFileSync(cfg.verifier, args, {encoding: 'utf8', stdio: ['ignore', 'pipe', 'pipe']}));
    assert.equal(verified.signed, true);
    if (name === 'direct') {
      const tampered = Buffer.from(response, 'base64').toString('utf8').replace(cfg.anchor, '00000000-0000-0000-0000-000000000000');
      assert.notEqual(tampered, Buffer.from(response, 'base64').toString('utf8'));
      const bad = cfg.evidence_dir + '/tampered.response'; await writeFile(bad, Buffer.from(tampered).toString('base64'), {mode: 0o600});
      const altered = [...args]; altered[altered.indexOf('--response') + 1] = bad;
      assert.notEqual(spawnSync(cfg.verifier, altered, {stdio: ['ignore', 'pipe', 'pipe']}).status, 0);
      report.checks.push({name: 'tampered signed assertion rejected', passed: true});
    }
  } else {
    const denial = page.locator(`[trmsg="${name === 'denied' ? 84 : 41}"]`).first();
    await expect.poll(async () => Boolean(response) || await denial.isVisible()).toBe(true);
    if (response) {
      const xml = Buffer.from(response, 'base64').toString('utf8');
      assert.doesNotMatch(xml, /<(?:(?:[A-Za-z0-9_]+):)?Assertion\b/);
      assert.doesNotMatch(xml, /Value=["']urn:oasis:names:tc:SAML:2\.0:status:Success["']/);
    }
  }
  report.checks.push({name, allowed, passed: true});
  await context.close();
}
try {
  await assertion('direct', true);
  await assertion('renamed', true, cfg.renamed_username);
  await assertion('nested', true);
  await assertion('all', true);
  await assertion('admin', true, cfg.username, 'admin');
  await assertion('denied', false);
  await assertion('missing-anchor', false);
  await mode('restore');
  report.passed = true;
} catch (error) {
  report.error_class = error.name;
  await writeFile(cfg.evidence_dir + '/browser-error.private.txt', String(error.stack), {mode: 0o600});
} finally {
  if (!report.passed) try { mode('restore'); } catch {}
  for (const context of contexts) await context.close();
  await browser.close();
  await writeFile(process.env.ANAS_SAML_BROWSER_REPORT, JSON.stringify(report, null, 2) + '\n', {mode: 0o600});
}
if (!report.passed) process.exitCode = 1;
