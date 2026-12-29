// TEST_CASES: LLNG-READY-T-006
import { readFileSync, statSync } from 'node:fs';
import { execFileSync } from 'node:child_process';
import { expect, request, test } from '@playwright/test';

const auth = 'https://auth.llngtest.invalid:18443';
const cloud = process.env.ANAS_TEST_NEXTCLOUD_ORIGIN || 'https://cloud.llngtest.invalid:18443';
const cloudURL = new URL(cloud);
if (cloudURL.protocol !== 'https:' || !cloudURL.hostname.endsWith('.llngtest.invalid') || cloudURL.port !== '18443' || cloudURL.origin !== cloud) throw new Error('explicit Nextcloud fake-domain origin required');
const credentials = JSON.parse(readFileSync(process.env.ANAS_TEST_CREDENTIAL_FILE, 'utf8')).portal;
const socket = process.env.ANAS_TEST_DOCKER_SOCKET || '/run/anas-llng-test-1023.sock';
const prefix = process.env.ANAS_TEST_CONTAINER_PREFIX || 'anas_llng_test_1023_';
const samba = process.env.ANAS_TEST_SAMBA_CONTAINER || prefix + 'samba';
const statusScript = process.env.ANAS_TEST_STATUS_SCRIPT || '/home/whl/anas-llng-ready-test-20261023/llng-event-status.py';
const directoryScript = process.env.ANAS_TEST_DIRECTORY_SCRIPT || '/fixture/llng-directory-fixture.py';
const entryIP = process.env.ANAS_TEST_ENTRY_IP || '127.0.0.1';
function ssh(args, input) {
  if (process.env.ANAS_TEST_SSH_HOST !== 'whl@finance.hlong.wang') throw new Error('explicit finance fixture required');
  if (!/^\/run\/anas[^/]*(test|e2e)[^/]*\.sock$/.test(socket) || !/^anas_[a-z0-9_]+_$/.test(prefix)) throw new Error('isolated fixture required');
  if (process.env.ANAS_TEST_LOCAL_FINANCE === '1') {
    const namespace = process.env.ANAS_UPGRADE_NETNS_PATH || '';
    if (process.platform !== 'linux' || process.getuid() !== 0 || !/^\/var\/run\/netns\/anas-.*test/.test(namespace)
      || statSync(namespace).ino !== statSync('/proc/self/ns/net').ino || process.env.DOCKER_HOST !== 'unix://' + socket) throw new Error('entered finance test namespace required');
    return execFileSync(args[0], args.slice(1), {timeout: 60_000, encoding: 'utf8', input, stdio: ['pipe', 'pipe', 'pipe']});
  }
  return execFileSync('ssh', [...(process.env.ANAS_TEST_SSH_CONTROL_PATH ? ['-S', process.env.ANAS_TEST_SSH_CONTROL_PATH] : []), '-o', 'BatchMode=yes', '-o', 'StrictHostKeyChecking=yes', '-o', 'ConnectTimeout=10',
    process.env.ANAS_TEST_SSH_HOST, ...args], {timeout: 60_000, encoding: 'utf8', input, stdio: ['pipe', 'pipe', 'pipe']});
}
function directory(action, name) {
  return JSON.parse(ssh(['sudo', 'docker', '-H', 'unix://' + socket, 'exec', samba,
    'python3', directoryScript, action, name]));
}
function eventStatus() {
  return JSON.parse(ssh(['sudo', 'python3', statusScript, '--sessions']));
}
async function directorySettled() {
  await expect.poll(() => {
    const s = eventStatus();
    return s.producer.ready && s.consumer.running && s.consumer.pending === 0
      && Number(s.cursor.cursor) >= Number(s.producer.last_published_seq);
  }, {timeout: 60_000, intervals: [2000]}).toBe(true);
}

// Enabling fixture accounts also publishes real events. Finish processing the
// preceding test's cleanup before creating sessions for the next test.
test.beforeEach(async () => {await directorySettled();});
async function current(context, cookie) {
  const headers = {Host: cloudURL.host, 'OCS-APIRequest': 'true'};
  headers.Cookie = cookie || (await context.cookies(cloud)).map(c => c.name + '=' + c.value).join('; ');
  // Keep every API observation separate from the browser's cookie jar. PHP can
  // emit anonymous/rotated cookies even for authentication probes; importing
  // those into the browser can replace its native OIDC session or logout flow.
  const api = await request.newContext({ignoreHTTPSErrors: true});
  try {
    const r = await api.get(`https://${entryIP}:18443/ocs/v2.php/cloud/user?format=json`, {headers, maxRedirects: 0});
    expect([200, 401], 'user API must explicitly authenticate or reject the session').toContain(r.status());
    const data = await r.json().catch(() => ({}));
    if (r.status() === 401) {
      expect(data?.ocs?.data?.id).toBeFalsy();
      return '';
    }
    const anchor = data?.ocs?.data?.id;
    expect(anchor, 'successful user API response must identify the directory subject').toMatch(/^[0-9a-f-]{36}$/);
    return anchor;
  } finally {await api.dispose();}
}
async function login(browser, name) {
  const started = Date.now();
  const context = await browser.newContext({ignoreHTTPSErrors: true});
  let page, stage = 'new-page', landingStatus;
  try {
    await context.addInitScript(() => {PublicKeyCredential.isConditionalMediationAvailable = async () => false;});
    page = await context.newPage(); page.setDefaultTimeout(30_000); page.setDefaultNavigationTimeout(90_000);
    stage = 'login-start';
    const landing = await page.goto(cloud + '/apps/user_oidc/login/1', {waitUntil: 'domcontentloaded'});
    landingStatus = landing?.status();
    stage = 'directory-password-form';
    const user = page.locator('input[name=user]').first();
    await user.fill(credentials[name].username);
    await page.locator('input[name=password]').first().fill(credentials[name].password);
    await page.locator('form').filter({has: user}).locator('[type=submit]').first().click({noWaitAfter: true});
    stage = 'callback-origin';
    await expect.poll(() => new URL(page.url()).origin, {timeout: 60_000}).toBe(cloud);
    stage = 'native-user-api';
    await expect.poll(() => current(context), {timeout: 60_000}).toMatch(/^[0-9a-f-]{36}$/);
    const anchor = await current(context);
    stage = 'native-application-page';
    await page.waitForFunction(() => Boolean(window.OC?.generateUrl));
    const cookie = (await context.cookies(cloud)).map(c => c.name + '=' + c.value).join('; ');
    const iamCookies = await context.cookies(auth);
    expect(iamCookies.some(c => c.name === 'lemonldap')).toBe(true);
    console.log('Actual Nextcloud login and user API completed in ' + (Date.now() - started) + ' ms');
    return {page, context, cookie, anchor, iamCookies};
  } catch (error) {
    const url = new URL(page?.url() || 'about:blank');
    const codes = page ? await Promise.race([
      page.locator('[trspan^="PE_"]').evaluateAll(nodes => nodes.map(node => node.getAttribute('trspan')).filter(value => /^PE_\d+$/.test(value))).catch(() => []),
      new Promise(resolve => setTimeout(() => resolve([]), 1000)),
    ]) : [];
    await context.close().catch(() => {});
    const reason = String(error.message).split('\n')[0].replace(/https?:\S+/g, '[URL]').slice(0, 150);
    throw new Error(`Native Nextcloud login failed: stage=${stage}, http=${landingStatus || 'none'}, host=${url.hostname}, path=${url.pathname}, error_codes=${codes.join(',') || 'none'}, reason=${reason}`);
  }
}

for (const origin of ['application', 'provider']) {
  test(`real Nextcloud OIDC ${origin} logout ends the correct application and LLNG session`, async ({browser}) => {
    const first = await login(browser, 'portalnormal');
    const peer = await login(browser, 'portalother');
    const sameUser = await login(browser, 'portalnormal');
    try {
      const nativeSession = () => JSON.parse(ssh(['sudo', 'python3', statusScript, '--session-client'],
        JSON.stringify({cookie: first.iamCookies.find(c => c.name === 'lemonldap').value})));
      console.log('Native client registration before logout: ' + JSON.stringify(nativeSession()));
      expect(nativeSession().clients).toContain('nextcloud');
      let logoutStatePresent = false, expectedLogoutState, callbackStatus;
      first.page.on('request', request => {
        const url = new URL(request.url());
        if (url.origin === auth && url.searchParams.has('post_logout_redirect_uri')) {
          expectedLogoutState = url.searchParams.get('state');
          logoutStatePresent = Boolean(expectedLogoutState);
        }
      });
      first.page.on('response', response => {
        const url = new URL(response.url());
        if (url.origin === cloud && url.pathname.endsWith('/anas_oidc_logout/complete')
          && url.searchParams.get('state') === expectedLogoutState) callbackStatus = response.status();
      });
      await peer.page.goto('about:blank'); await sameUser.page.goto('about:blank');
      if (origin === 'application') {
        await first.page.waitForFunction(() => window.OC?.generateUrl);
        const path = await first.page.evaluate(() => window.OC?.generateUrl('/apps/user_oidc/sls'));
        expect(path).toBeTruthy(); await first.page.goto(new URL(path, cloud).href);
      } else await first.page.goto(auth + '/?logout=1');
      if (origin === 'application') {
        expect(logoutStatePresent, 'managed extension binds the callback state').toBe(true);
        await expect.poll(() => callbackStatus, {timeout: 30_000}).not.toBeUndefined();
        expect([302, 303], 'valid native logout state must be accepted').toContain(callbackStatus);
      }
      await expect.poll(() => current(first.context, first.cookie), {timeout: 30_000}).toBe('');
      expect(await current(peer.context, peer.cookie)).toBe(peer.anchor);
      expect(await current(sameUser.context, sameUser.cookie)).toBe(first.anchor);
      // Replay the original IAM cookie, rather than only observing its removal
      // in the browser. The old central session must no longer authenticate.
      await first.context.addCookies(first.iamCookies);
      await first.page.goto(auth + '/?lmAuth=1_Password');
      await expect(first.page.locator('input[name=user]').first()).toBeVisible();
      console.log('Real OIDC ' + origin + ' logout revoked the old cookie while another session and user remained authenticated');
    } finally {await first.context.close(); await peer.context.close(); await sameUser.context.close();}
  });
}

test('Samba event sends real Nextcloud OIDC background logout and preserves another user', async ({browser}) => {
  directory('enable', 'portalnormal');
  await directorySettled();
  const affected = await login(browser, 'portalnormal');
  const peer = await login(browser, 'portalother');
  try {
    await affected.page.goto('about:blank'); await peer.page.goto('about:blank');
    const before = Number(eventStatus().producer.last_published_seq);
    directory('disable', 'portalnormal');
    const disabledAt = Date.now();
    await expect.poll(() => {
      const s = eventStatus();
      console.log('Directory observation: ' + JSON.stringify({elapsed_ms: Date.now() - disabledAt,
        published: s.producer.last_published_seq, cursor: s.cursor.cursor,
        pending: s.consumer.pending, sessions: s.sso_counts.portalnormal,
        nextcloud_notifications: s.notifications.nextcloud?.portalnormal || 0}));
      // Native grants must disappear, and this specific receiver must have
      // acknowledged its callback. Other pending clients cannot hide this result.
      return s.producer.last_published_seq > before && s.sso_counts.portalnormal === 0
        && (s.notifications.nextcloud?.portalnormal || 0) === 0;
    }, {timeout: 60_000, intervals: [2000]}).toBe(true);
    expect(Date.now() - disabledAt, 'directory acknowledgement must stay within the declared propagation bound').toBeLessThanOrEqual(60_000);
    directory('enable', 'portalnormal');
    expect(await current(affected.context, affected.cookie)).toBe('');
    expect(await current(peer.context, peer.cookie)).toBe(peer.anchor);
    console.log('Actual Nextcloud old cookie revoked by native background notification; unaffected peer preserved');
  } finally {directory('enable', 'portalnormal'); await affected.context.close(); await peer.context.close();}
});

test('Nextcloud signs out locally during IAM failure and validates signed browser state', async ({browser}) => {
  const first = await login(browser, 'portalnormal');
  const peer = await login(browser, 'portalother');
  let paused = false;
  const foreign = await browser.newContext({ignoreHTTPSErrors: true});
  try {
    // Stop the initial files application's client navigation before deliberately
    // navigating to SLS; a competing navigation can make goto return null.
    await first.page.goto('about:blank'); await peer.page.goto('about:blank');
    // The status helper independently checks this fixture's daemon/workspace.
    expect(eventStatus().configured).toBe(true);
    ssh(['sudo', 'docker', '-H', 'unix://' + socket, 'pause', prefix + 'llng']); paused = true;
    const php = `<?php define('OC_CONSOLE', true); require '/var/www/html/lib/base.php';
      \\OC::$server->get(\\OCP\\ICacheFactory::class)->createDistributed('user_oidc')
      ->remove('discovery-2-' . getenv('NEXTCLOUD_OIDC_DISCOVERY_URL'));
      echo "discovery cache cleared\\n";`;
    ssh(['sudo', 'docker', '-H', 'unix://' + socket, 'exec', '--user', 'www-data', '-i', prefix + 'nextcloud', 'php'], php);
    const response = await first.page.goto(cloud + '/apps/user_oidc/sls');
    expect(response, 'SLS must return a real HTTP response').not.toBeNull();
    expect(response.status()).toBe(200);
    await expect(first.page.locator('h1')).toContainText('Nextcloud signed out');
    expect(await current(first.context, first.cookie)).toBe('');
    expect(await current(peer.context, peer.cookie)).toBe(peer.anchor);
    const retry = await first.page.locator('a').getAttribute('href');
    const state = new URL(retry).searchParams.get('state');
    expect(state).toMatch(/^[A-Za-z0-9]{64}$/);
    const callback = new URL('/apps/anas_oidc_logout/complete', cloud); callback.searchParams.set('state', state);
    const cookies = await first.context.cookies(cloud);
    const flow = cookies.find(c => c.name === '__Host-anas_oidc_logout');
    expect(flow).toBeTruthy(); expect(flow.secure).toBe(true); expect(flow.httpOnly).toBe(true);
    expect(flow.sameSite).toBe('Lax'); expect(flow.path).toBe('/'); expect(flow.domain).toBe(cloudURL.hostname);
    expect(flow.expires).toBeGreaterThan(Date.now() / 1000);
    expect(flow.expires).toBeLessThanOrEqual(Date.now() / 1000 + 300);
    const invalid = new URL(callback); invalid.searchParams.set('state', 'A'.repeat(64));
    expect((await first.page.goto(invalid.href)).status()).toBe(403);
    const foreignPage = await foreign.newPage();
    expect((await foreignPage.goto(callback.href)).status()).toBe(403);
    await first.context.addCookies([{...flow, value: flow.value.slice(0, -1) + (flow.value.endsWith('a') ? 'b' : 'a')}]);
    expect((await first.page.goto(callback.href)).status()).toBe(403);
    await first.context.addCookies([flow]);
    ssh(['sudo', 'docker', '-H', 'unix://' + socket, 'unpause', prefix + 'llng']); paused = false;
    let returnedStatus;
    const captureReturn = response => {
      const url = new URL(response.url());
      if (url.origin === cloud && url.pathname.endsWith('/anas_oidc_logout/complete') && url.searchParams.get('state') === state) returnedStatus = response.status();
    };
    // Capture from before navigation, but wait only after the native confirmation.
    // A background 30-second response waiter can expire while that page loads.
    first.page.on('response', captureReturn);
    try {
      await first.page.goto(retry, {waitUntil: 'domcontentloaded'});
      if (new URL(first.page.url()).origin === auth) {
        await first.page.locator('form.confirm button.positive').click();
      }
      await expect.poll(() => returnedStatus, {timeout: 30_000}).not.toBeUndefined();
      expect([302, 303]).toContain(returnedStatus);
    } finally {first.page.off('response', captureReturn);}
    expect((await first.context.cookies(cloud)).some(c => c.name === flow.name)).toBe(false);
    // r13 has no server-side nonce. A copied, unexpired signed cookie can
    // complete the redirect again, even in a different browser, but cannot log in.
    const replay = await foreign.request.get(callback.href.replace(cloud, `https://${entryIP}:18443`), {
      headers: {Host: cloudURL.host, Cookie: flow.name + '=' + flow.value}, maxRedirects: 0,
    });
    expect(replay.status()).toBe(303);
    expect(await current(foreign)).toBe('');
    expect(await current(first.context, first.cookie)).toBe('');
    expect(await current(peer.context, peer.cookie)).toBe(peer.anchor);
    console.log('Real local revocation, IAM outage/retry, cookie attributes, wrong state, cross-browser, HMAC and replay checks passed');
  } finally {
    if (paused) ssh(['sudo', 'docker', '-H', 'unix://' + socket, 'unpause', prefix + 'llng']);
    await first.context.close(); await peer.context.close(); await foreign.close();
  }
});

test('an earlier Nextcloud logout callback cannot end a new login', async ({browser}) => {
  const first = await login(browser, 'portalnormal');
  try {
    const sls = await first.page.evaluate(() => window.OC.generateUrl('/apps/user_oidc/sls'));
    expect(new URL(sls, cloud).origin).toBe(cloud);
    let callback;
    await first.page.route(new URL(sls, cloud).href, async route => {
      // page.route does not intercept later redirect hops. Execute the real
      // native SLS without following its IAM redirect, retaining its cookies.
      let response;
      try {
        // The Node HTTP client does not use Chrome's host-resolver rules.
        const path = new URL(route.request().url()).pathname;
        response = await route.fetch({url: `https://${entryIP}:18443${path}`,
          headers: {...route.request().headers(), host: cloudURL.host},
          maxRedirects: 0, timeout: 90_000});
      } catch {
        await route.abort();
        // Playwright's raw HTTP exception includes request Cookie headers.
        throw new Error('Native SLS transport failed before the IAM redirect');
      }
      expect([302, 303]).toContain(response.status());
      const endpoint = new URL(response.headers().location);
      expect(endpoint.origin).toBe(auth);
      callback = new URL(endpoint.searchParams.get('post_logout_redirect_uri'));
      expect(callback.origin).toBe(cloud);
      expect(callback.pathname).toMatch(/\/anas_oidc_logout\/complete$/);
      const state = endpoint.searchParams.get('state');
      expect(state).toMatch(/^[A-Za-z0-9]{64}$/);
      callback.searchParams.set('state', state);
      await route.fulfill({response, status: 200, contentType: 'text/html', body: 'Isolated IAM redirect withheld'});
    });
    expect(await current(first.context, first.cookie)).toBe(first.anchor);
    // Use the application's own generated route from its same-site page,
    // matching the real application-initiated logout tested above.
    const start = await first.page.goto(new URL(sls, cloud).href);
    if (!callback) {
      const url = new URL(first.page.url());
      const fallback = await first.page.locator('h1').filter({hasText: 'Nextcloud signed out'}).count();
      console.log('Late-callback setup: ' + JSON.stringify({http: start?.status() || null,
        host: url.hostname, path: url.pathname, local_outage_page: Boolean(fallback),
        flow_cookie_present: (await first.context.cookies(cloud)).some(c => c.name === '__Host-anas_oidc_logout')}));
    }
    expect(callback).toBeTruthy(); expect(await current(first.context, first.cookie)).toBe('');
    // The central cookie is still valid because the fixture withheld logout.
    await first.page.goto(cloud + '/apps/user_oidc/login/1');
    await expect.poll(() => current(first.context), {timeout: 60_000}).toBe(first.anchor);
    const response = await first.page.goto(callback.href);
    expect([403, 409]).toContain(response.status());
    expect(await current(first.context)).toBe(first.anchor);
  } finally {await first.context.close();}
});
