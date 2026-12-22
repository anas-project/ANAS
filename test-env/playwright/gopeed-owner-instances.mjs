// TEST_CASES: GPD-T-032
// Read-only unless the disposable --public-owner guest is selected. Run while both registrations exist in the isolated release
// guest. The owner supplies a loopback SOCKS tunnel and the guest SPKI.
import {chromium, expect} from '@playwright/test';
import {createHash, X509Certificate} from 'node:crypto';
import {readFileSync} from 'node:fs';
import assert from 'node:assert/strict';

const origin = 'https://127.0.0.1:18443';
const pin = process.env.ANAS_OWNER_TLS_SPKI;
assert.match(pin ?? '', /^[a-zA-Z0-9+/]{43}=$/);
assert.notEqual(pin, createHash('sha256').digest('base64'));
const port = Number(process.env.ANAS_OWNER_SOCKS_PORT);
assert(Number.isInteger(port) && port > 1024 && port < 65536);
const browser = await chromium.launch({
  channel: 'chrome',
  args: ['--ignore-certificate-errors-spki-list='+pin, '--proxy-server=socks5://127.0.0.1:'+port,
    '--proxy-bypass-list=<-loopback>'],
});
try {
  const page = await browser.newPage({locale:'zh-CN'});
  const dev = await page.context().newCDPSession(page);
  await dev.send('Network.enable');
  const response = await page.goto(origin+'/', {waitUntil:'domcontentloaded'});
  assert.equal(response.status(), 200);
  assert.equal(page.url(), origin+'/');
  const cert = (await dev.send('Network.getCertificate',{origin})).tableNames[0];
  const key = new X509Certificate(Buffer.from(cert,'base64')).publicKey;
  assert.equal(createHash('sha256').update(key.export({type:'spki',format:'der'})).digest('base64'), pin);
  const password = readFileSync('internal/runner/gopeed_http_linux_test.go','utf8')
    .match(/auth.SetOwnerPassword\(t.Context\(\), "([^"]+)"\)/)[1];
  const login = await page.evaluate(async password=>{
    const csrf = await (await fetch('/api/v1/auth/csrf')).json();
    return (await fetch('/api/v1/auth/login',{method:'POST',redirect:'error',
      headers:{'Content-Type':'application/json','X-CSRF-Token':csrf.csrf_token},
      body:JSON.stringify({password})})).status;
  }, password);
  assert.equal(login, 200);
  await page.goto(origin+'/#/w/main/modules');
  await page.reload({waitUntil:'domcontentloaded'});
  page.on('response', response=>{
    const path = new URL(response.url()).pathname;
    if (path.endsWith('/modules') || path.endsWith('/user-instances')) console.log(path, response.status());
  });
  const title = page.locator('summary').filter({hasText:/每用户实例|Per-user instances/});
  await title.waitFor({timeout:45000});
  const [reply] = await Promise.all([
    page.waitForResponse(r => r.url() === origin+'/api/v1/workspaces/main/user-instances', {timeout:90000}),
    title.click({timeout:15000}),
  ]);
  assert.equal(reply.status(), 200);
  assert.deepEqual(reply.request().postDataJSON(), {action:'list'});
  const rows = title.locator('..').locator('tbody tr');
  await expect(rows).toHaveCount(2);
  const owners = await rows.locator('td:nth-child(2) code').allTextContents();
  assert.equal(new Set(owners).size, 2);
  const result = await reply.json();
  assert.equal(result.instances.length, 2);
  for (const [i, row] of result.instances.entries()) {
    assert(row.owner && row.owner === owners[i] && row.module === 'gopeed');
    await expect(rows.nth(i).locator('td').first()).toHaveText('gopeed');
    await expect(rows.nth(i).locator('td')).toHaveCount(8);
  }
  console.log('ADMIN_REAL_LIST_VERIFIED distinct=2');
  if (process.env.ANAS_DISPOSABLE_OWNER_UI === 'public-owner-v1') {
    const alice = '11111111-1111-4111-8111-111111111111';
    const bob = '22222222-2222-4222-8222-222222222222';
    assert.deepEqual(owners, [alice, bob]);
    const [target, other] = result.instances;
    assert.equal(target.state, 'running');
    assert(!target.disabled && !target.default_only);
    assert.match(target.instance, /^u-[a-f0-9]{32}$/);
    const row = rows.filter({hasText:alice});
    const endpoint = origin+'/api/v1/workspaces/main/user-instances';
    const wait = action => page.waitForResponse(r => r.url() === endpoint &&
      r.request().postDataJSON().action === action, {timeout:65000});
    async function action(name, label, expected) {
      await row.getByRole('button',{name:label, exact:true}).click();
      const confirm = row.getByRole('button',{name:'确认 · '+label,exact:true});
      if (name === 'delete') {
        const input = row.locator('input');
        await expect(confirm).toBeDisabled();
        await input.fill(other.instance);
        await expect(confirm).toBeDisabled();
        await input.fill(target.instance);
      }
      await expect(confirm).toBeEnabled();
      const [change,list] = await Promise.all([wait(name),wait('list'),confirm.click()]);
      assert.equal(change.status(), 200);
      const command = change.request().postDataJSON();
      assert(command.module === 'gopeed' && command.instance === target.instance);
      if (name === 'delete') assert.equal(command.confirm_instance, target.instance);
      assert.equal(list.status(), 200);
      const entries = (await list.json()).instances;
      assert.deepEqual(entries.find(e=>e.owner===bob),other);
      if (name === 'delete') {
        assert.equal(entries.length, 1);
        await expect(row).toHaveCount(0);
      } else {
        assert.equal(entries.length, 2);
        const current = entries.find(e=>e.owner===alice);
        assert.equal(current.instance,target.instance);
        for(const [key,value] of Object.entries(expected)) assert.equal(current[key],value);
      }
      console.log('ADMIN_ACTION_VERIFIED',name);
    }
    await action('stop','停止',{state:'exited', manual_stop:true});
    await action('restrict','仅允许默认策略',{default_only:true});
    await action('unrestrict','允许用户选择策略',{default_only:false});
    await action('disable','禁用',{disabled:true,manual_stop:true});
    await action('enable','启用',{disabled:false,manual_stop:true});
    await action('disable','禁用',{disabled:true,manual_stop:true});
    await action('delete','删除实例');
    console.log('OWNER_BROWSER_PASSED');
  }
} finally {
  await browser.close();
}
