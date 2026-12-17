// TEST_CASES: MAILMOD-T-073
import {after,before,test} from 'node:test';
import assert from 'node:assert/strict';
import {readFile} from 'node:fs/promises';
import {chromium,expect} from '@playwright/test';
async function goToStep(page,name){
 const index=['inbound','prerequisites','limits','deploy','outbound','verify'].indexOf(name);
 assert.notEqual(index,-1);await page.locator('#steps button').nth(index).click();
 await expect(page.locator(`section[data-step="${name}"]`)).toBeVisible();
}
async function saveVPSDraft(page){
 await goToStep(page,'prerequisites');
 await page.locator('#domain').fill('example.test');await page.locator('#source_url').fill('https://relay.example.test');
 await goToStep(page,'limits');
 for(const [id,value] of Object.entries({additional_mailboxes:2,aliases:10,mailbox_bytes:2147483648,messages_per_minute:30,cloud_bytes:2147483648,delivered_days:7}))await page.locator('#'+id).fill(String(value));
 await page.locator('#limits_confirmed').check();await page.locator('#save').click();
 await goToStep(page,'deploy');await expect(page.locator('#vps-publish')).toBeEnabled();
}
async function checkSecretValues(page,values){
 for(const [id,value] of Object.entries(values))await expect(page.locator('#'+id)).toHaveValue(value);
}
let browser;
before(async()=>{browser=await chromium.launch({headless:true,...(process.env.PLAYWRIGHT_CHROMIUM_EXECUTABLE_PATH?{executablePath:process.env.PLAYWRIGHT_CHROMIUM_EXECUTABLE_PATH}:{})});});
after(async()=>{await browser?.close();});
test('VPS four steps bind the saved draft and do not persist private keys',async()=>{
 const context=await browser.newContext(),page=await context.newPage(),root=new URL('../../modules/mail/service/ui/',import.meta.url),installs=[],drafts=[],verifications=[];
 let state={revision:0,draft:{}};
 try {
  await context.route('**/*',async route=>{const req=route.request(),path=new URL(req.url()).pathname;
   if(path==='/setup')return route.fulfill({contentType:'text/html',body:await readFile(new URL('setup.html',root),'utf8')});
   if(path.startsWith('/assets/'))return route.fulfill({contentType:path.endsWith('.js')?'text/javascript':'text/css',body:await readFile(new URL(path.slice(8),root),'utf8')});
   if(path==='/api/ingress')return route.fulfill({contentType:'application/json',body:'{"sources":[],"public_ready":false}'});
   if(path==='/api/setup/vps-install'){const body=req.postDataJSON();installs.push(body);return route.fulfill({contentType:'application/json',body:JSON.stringify({state:{publish:'published',activate:'activated',prepare:'prepared',commit:'configured'}[body.action],source_id:'11111111-1111-4111-8111-111111111111',enabled:false})});}
   if(path==='/api/setup/verify'){
    verifications.push({method:req.method(),body:req.postDataJSON()});
    const checked_at=new Date().toISOString();
    return route.fulfill({json:{revision:state.revision,checked_at,enabled:false,can_enable:false,inbound_enabled:false,outbound_verified:false,checks:[
     {id:'draft',state:'passed',layer:'draft',required:true,reason:'draft-complete',action:'none',checked_at},
     {id:'local_delivery',state:'unknown',layer:'end-to-end',required:true,reason:'local-delivery-unverified',action:'complete-delivery-verification',checked_at}
    ]}});
   }
   if(path==='/api/setup'){if(req.method()==='PUT'){const body=req.postDataJSON();drafts.push(body);state={revision:state.revision+1,draft:body.draft};}return route.fulfill({contentType:'application/json',body:JSON.stringify({state,language:'zh-CN',enabled:false,checks:{},vps_install_available:true})});}
   throw Error('Unexpected request '+path);
  });
  await page.goto('https://mail.example.test/setup');await expect(page.locator('#setup-form')).toBeVisible();await page.locator('#inbound').selectOption('vps-direct');await goToStep(page,'deploy');await expect(page.locator('#vps-installer')).toBeVisible();await expect(page.locator('#vps-publish')).toBeDisabled();
  await saveVPSDraft(page);
  for(const [id,value] of Object.entries({'vps-host':'relay.example.test','vps-user':'installer','vps-hostkey':'synthetic-host-key','vps-cert':'synthetic-certificate','vps-smtp':'relay.example.test'}))await page.locator('#'+id).fill(value);
  const operation=await page.locator('#vps-operation').inputValue();
  assert.match(operation,/^cfg-[0-9a-f]{32}$/);await expect(page.locator('#vps-operation')).toHaveAttribute('type','hidden');
  // Keys are entered once for all four steps, then removed after final commit.
  const directSecrets={'vps-sshkey':'synthetic-ssh-private','vps-tlskey':'synthetic-tls-private'};
  for(const [id,value] of Object.entries(directSecrets))await page.locator('#'+id).fill(value);
  for(const action of ['publish','activate','prepare','commit']){await page.locator('#vps-'+action).click();await expect(page.locator('#vps-result')).toContainText('此步骤已确认');await checkSecretValues(page,Object.fromEntries(Object.entries(directSecrets).map(([id,value])=>[id,action==='commit'?'':value])));}
  if(installs.length!==4||installs.some((r,i)=>r.operation_id!==operation||r.action!==['publish','activate','prepare','commit'][i]||r.ssh_private_key!=='synthetic-ssh-private'||r.tls_private_key!=='synthetic-tls-private'))throw Error('incorrect installation requests');
  await goToStep(page,'inbound');await page.locator('#inbound').selectOption('cloud-relay');await goToStep(page,'deploy');await expect(page.locator('#vps-forward-fields')).toBeVisible();await expect(page.locator('#vps-publish')).toBeDisabled();await page.locator('#save').click();await expect(page.locator('#vps-publish')).toBeEnabled();
  // A different receiving installation starts a new page visit and operation binding.
  await page.reload();await expect(page.locator('#setup-form')).toBeVisible();await goToStep(page,'deploy');
  const forwardingOperation=await page.locator('#vps-operation').inputValue();assert.match(forwardingOperation,/^cfg-[0-9a-f]{32}$/);assert.notEqual(forwardingOperation,operation);
  for(const [id,value] of Object.entries({'vps-host':'relay.example.test','vps-user':'installer','vps-hostkey':'synthetic-host-key','vps-cert':'synthetic-certificate','vps-smtp':'relay.example.test'}))await page.locator('#'+id).fill(value);
  for(const [id,value] of Object.entries({'vps-account':'1'.repeat(32),'vps-zone':'2'.repeat(32),'vps-domain':'example.test'}))await page.locator('#'+id).fill(value);
  const forwardSecrets={...directSecrets,'vps-routing':'r'.repeat(40),'vps-destination':'d'.repeat(40)};
  for(const [id,value] of Object.entries(forwardSecrets))await page.locator('#'+id).fill(value);
  let rejectedDomain;
  await context.route('https://mail.example.test/api/setup/vps-install',route=>{
   rejectedDomain=route.request().postDataJSON().forward_domain;
   return route.fulfill({status:400,json:{error:'forwarding-loop'}});
  },{times:1});
  await page.locator('#vps-publish').click();
  await expect(page.locator('#vps-result')).toContainText('转发域不能与收件域相同');
  assert.equal(rejectedDomain,state.draft.domain);
  await checkSecretValues(page,forwardSecrets);
  await page.locator('#vps-domain').fill('delivery.example.test');
  await expect(page.locator('#vps-result')).toBeEmpty();
  for(const action of ['publish','activate','prepare','commit']){await page.locator('#vps-'+action).click();await expect(page.locator('#vps-result')).toContainText('此步骤已确认');await checkSecretValues(page,Object.fromEntries(Object.entries(forwardSecrets).map(([id,value])=>[id,action==='commit'?'':value])));}
  if(installs.length!==8||installs.slice(4).some((r,i)=>r.operation_id!==forwardingOperation||r.action!==['publish','activate','prepare','commit'][i]||r.account_id!=='1'.repeat(32)||r.zone_id!=='2'.repeat(32)||r.forward_domain!=='delivery.example.test'||r.routing_token!=='r'.repeat(40)||r.destination_token!=='d'.repeat(40)||r.ssh_private_key!==directSecrets['vps-sshkey']||r.tls_private_key!==directSecrets['vps-tlskey']))throw Error('forwarding inputs not passed to every step');
  if(JSON.stringify(drafts).includes('synthetic-')||await page.evaluate(()=>JSON.stringify({...localStorage,...sessionStorage}))!=='{}')throw Error('secret persisted');
  if(JSON.stringify(drafts).includes('r'.repeat(40))||JSON.stringify(drafts).includes('d'.repeat(40)))throw Error('forward tokens persisted in draft');
  await goToStep(page,'verify');await expect(page.locator('#enable')).toHaveCount(0);await expect(page.locator('#verify')).toBeEnabled();
  await page.locator('#verify').click();await expect(page.locator('#verification-checks [data-check="local_delivery"][data-status="unknown"]')).toBeVisible();
  await expect(page.locator('section[data-step="verify"] .step-status')).toHaveAttribute('data-status','unknown');
  assert.deepEqual(verifications,[{method:'POST',body:{revision:state.revision}}]);await expect(page.locator('#enable')).toHaveCount(0);
  await goToStep(page,'prerequisites');await page.locator('#domain').fill('changed.test');await goToStep(page,'verify');
  await expect(page.locator('#verify')).toBeDisabled();await expect(page.locator('#verification-checks [data-check]')).toHaveCount(0);
  await goToStep(page,'deploy');await expect(page.locator('#vps-publish')).toBeDisabled();assert.equal(installs.length,8,'unsaved draft installed');assert.equal(verifications.length,1);
 } finally {await context.close();}
});

for(const field of ['vps-operation','vps-host','vps-domain'])test(`VPS in-flight ${field} ${field==='vps-operation'?'DOM tamper':'edit'} cannot claim success`,async()=>{
 const context=await browser.newContext(),page=await context.newPage(),root=new URL('../../modules/mail/service/ui/',import.meta.url);let state={revision:0,draft:{}},release;
 try{
  await context.route('**/*',async route=>{const req=route.request(),path=new URL(req.url()).pathname;
   if(path==='/setup')return route.fulfill({contentType:'text/html',body:await readFile(new URL('setup.html',root),'utf8')});
   if(path.startsWith('/assets/'))return route.fulfill({contentType:path.endsWith('.js')?'text/javascript':'text/css',body:await readFile(new URL(path.slice(8),root),'utf8')});
   if(path==='/api/ingress')return route.fulfill({contentType:'application/json',body:'{"sources":[],"public_ready":false}'});
   if(path==='/api/setup/vps-install'){await new Promise(resolve=>{release=resolve;});return route.fulfill({contentType:'application/json',body:JSON.stringify({state:'published',source_id:'11111111-1111-4111-8111-111111111111',enabled:false})});}
   if(path==='/api/setup'){if(req.method()==='PUT')state={revision:state.revision+1,draft:req.postDataJSON().draft};return route.fulfill({contentType:'application/json',body:JSON.stringify({state,language:'zh-CN',checks:{},vps_install_available:true})});}throw Error('unexpected');
  });
  await page.goto('https://mail.example.test/setup');await page.locator('#inbound').selectOption('cloud-relay');
  await saveVPSDraft(page);
  for(const [id,v]of Object.entries({'vps-host':'relay.example.test','vps-user':'installer','vps-hostkey':'test-host-key','vps-cert':'test-certificate','vps-smtp':'relay.example.test','vps-account':'1'.repeat(32),'vps-zone':'2'.repeat(32),'vps-domain':'delivery.example.test','vps-routing':'r'.repeat(40),'vps-destination':'d'.repeat(40),'vps-sshkey':'private-ssh','vps-tlskey':'private-tls'}))await page.locator('#'+id).fill(v);
  const originalOperation=await page.locator('#vps-operation').inputValue();await page.locator('#vps-publish').click();await expect.poll(()=>typeof release).toBe('function');
  if(field==='vps-operation'){
   // Adversarial identity mutation only: the generated operation is not a user input.
   await expect(page.locator('#vps-operation')).toHaveAttribute('type','hidden');
   await page.locator('#vps-operation').evaluate(input=>{input.value='cfg-99999999999999999999999999999999';input.dispatchEvent(new Event('input',{bubbles:true}));});
  }else await page.locator('#'+field).fill('changed.example.test');
  release();await expect(page.locator('#vps-result')).toContainText('结果未知');await expect(page.locator('#vps-result')).toContainText(originalOperation);
  const secrets={'vps-sshkey':'private-ssh','vps-tlskey':'private-tls','vps-routing':'r'.repeat(40),'vps-destination':'d'.repeat(40)};
  await checkSecretValues(page,secrets);
  if(Object.values(secrets).some(secret=>JSON.stringify(state).includes(secret))||await page.evaluate(()=>JSON.stringify({...localStorage,...sessionStorage}))!=='{}')throw Error('credential persisted after uncertain result');
  await page.locator('#clear-secrets').click();await checkSecretValues(page,Object.fromEntries(Object.keys(secrets).map(id=>[id,''])));await expect(page.locator('#vps-result')).toContainText(originalOperation);
 }finally{await context.close();}
});
