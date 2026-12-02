// TEST_CASES: GPD-T-017, GPD-T-019, GPD-T-020
import {chromium, expect} from '@playwright/test';
import {readFileSync, writeFileSync, renameSync} from 'node:fs';
import {createHash} from 'node:crypto';
import {resolve} from 'node:path';
import {fileURLToPath} from 'node:url';

const root=process.env.ANAS_BT_SEEDING_EVIDENCE;
if (!root || !resolve(root).includes('anas-gopeed-seeding-')) throw Error('explicit isolated seed scope required');
const ready=JSON.parse(readFileSync(root+'/ready.json','utf8'));
const schema='anas-isolated-ad-recovery/v1', origin='https://127.0.0.1:18445', issuer='https://127.0.0.1:18444/';
if(ready.schema!==schema || ready.phase!=='seed-stop' || ready.origin!==origin || ready.issuer!==issuer ||
  !/^[A-Za-z0-9+/]{43}=$/.test(ready.spki) || !/^[A-Za-z0-9_-]{1,128}$/.test(ready.task)) throw Error('invalid seed authority');
const result={schema,phase:'seed-stopped',passed:false,checks:{},script_sha256:createHash('sha256').update(readFileSync(fileURLToPath(import.meta.url))).digest('hex')};
const browser=await chromium.launch({channel:'chrome',headless:true,args:['--ignore-certificate-errors-spki-list='+ready.spki]});
const context=await browser.newContext({locale:'en-US'});
await context.route('**/*',route=>[origin,issuer.slice(0,-1)].includes(new URL(route.request().url()).origin)?route.continue():route.abort());
const page=await context.newPage();page.setDefaultTimeout(45000);page.setDefaultNavigationTimeout(90000);
let stage='new-directory-login';
try {
  await page.goto(origin+'/_anas/seeding',{waitUntil:'domcontentloaded'});
  await expect(page.locator('input[name="user"]')).toBeVisible();
  if(!page.url().startsWith(issuer)) throw Error('not native IAM');
  await page.locator('input[name="user"]').fill('alice');
  await page.locator('input[name="password"]').fill('Only-Disposable-Fixture-2026!');
  await page.locator('form').filter({has:page.locator('input[name="user"]')}).locator('[type="submit"]').first().click();
  await page.waitForURL(url=>url.origin===origin&&url.pathname==='/_anas/seeding');
  await expect(page.getByRole('heading',{name:'Seeding controls',exact:true})).toBeVisible();
  await expect(page.locator('#keep')).toBeDisabled();
  await page.getByRole('button',{name:'Load my service',exact:true}).click();
  await expect(page.locator('#save')).toBeEnabled();
  await expect(page.locator('#keep')).toBeChecked();
  // Saving future defaults must not stop an already configured active seed.
  await page.locator('#keep').uncheck();
  // The following native restart/peer probe must use only the uploaded-
  // bytes ratio. Disabling time prevents a timer from masquerading as proof.
  await page.locator('#ratio').fill('0.25');
  await page.locator('#seconds').fill('0');
  await page.getByRole('button',{name:'Save settings',exact:true}).click();
  await expect(page.locator('#status')).toContainText('Settings saved and read back');
  await expect(page.locator('#ratio')).toHaveValue('0.25');
  await expect(page.locator('#seconds')).toHaveValue('0');
  stage='manual-completed-seed-pause';
  const row=page.locator('article').filter({hasText:'bt-active.bin'});
  await expect(row).toHaveAttribute('data-task-id',ready.task);
  await expect(row).toContainText('stays running even without peers');
  page.once('dialog',dialog=>dialog.accept());
  await row.getByRole('button',{name:'Stop seeding',exact:true}).click();
  await expect(row).toContainText('Seeding stopped; task and file retained');
  await expect.poll(async()=>page.evaluate(async id=>{
    const response=await (await fetch('/api/v1/tasks/'+id)).json();
    return response.code===0 && response.data.id===id && response.data.status==='done' && response.data.uploading===false;
  },ready.task),{timeout:15000}).toBe(true);
  result.checks.new_directory_login=true;result.checks.explicit_pause_of_original_seed=true;result.checks.completed_task_retained=true;
  result.checks.visible_settings_saved=true;result.checks.current_seed_not_reconfigured=true;result.checks.visible_stop_confirmation=true;
  result.settings={keep:false,ratio:0.25,seconds:0};result.passed=true;
} catch(error) {
  result.error=stage+': '+(error.name==='TimeoutError'?'timeout':'assertion failed');
  result.last_page=new URL(page.url()).origin+new URL(page.url()).pathname;
} finally {
  await context.close();await browser.close();
  writeFileSync(root+'/bt-seeding-result.pending',JSON.stringify(result,null,2),{mode:0o600});
  renameSync(root+'/bt-seeding-result.pending',root+'/bt-seeding-result.json');
}
console.log(JSON.stringify({passed:result.passed,checks:result.checks,error:result.error}));
if(!result.passed)process.exitCode=1;
