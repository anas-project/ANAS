// TEST_CASES: MAILMOD-T-122
// Pure admission/response contracts plus one opt-in local HTTPS/Chromium CSP regression.
// The local fixture never connects to ANAS or admits an actual acceptance case.
import test from 'node:test';
import assert from 'node:assert/strict';
import {FINAL_INPUTS_FROZEN,OBSERVER_SECONDS,ACTIVE_STEPS,activeAdmission,fixedView,runActual,navigationGET}
  from './mail-verification-checks-actual-observe.mjs';
const now=Date.parse('2026-11-16T00:00:00Z');
const op='verify-'+'1'.repeat(32);
const run={operation_id:op,created_at:new Date(now).toISOString(),expires_at:new Date(now+900000).toISOString()};

test('T122 original run admission never manufactures or renews expiry',async t=>{
  await t.test('Start is actual page generated and only future window is known',()=>{
    const x=activeAdmission(0,null,900,35,now);assert.equal(x.original_expires_at,null);assert.equal(x.full_suffix_seconds,865);
    assert.equal(ACTIVE_STEPS.reduce((x,y)=>x+y[1],0),865);assert.equal(OBSERVER_SECONDS,1775);
  });
  await t.test('Start rejects fabricated server expiry',()=>assert.throws(()=>activeAdmission(0,run,900,35,now)));
  await t.test('Start rejects missing full900 or its35 tail',()=>{
    assert.throws(()=>activeAdmission(0,null,899.9,35,now));assert.throws(()=>activeAdmission(0,null,900,34,now));
  });
  await t.test('known original expiry rejects full future suffix short by one millisecond',()=>{
    const minimum=ACTIVE_STEPS.slice(1).reduce((x,y)=>x+y[1],0)+35;
    assert.equal(activeAdmission(1,run,1000,35,now+900000-minimum*1000).original_expires_at,run.expires_at);
    assert.throws(()=>activeAdmission(1,run,1000,35,now+900000-minimum*1000+1));
  });
});

function publicView(){return {...run,operation_id:op,revision:1,version:5,state:'waiting-producers',persisted_state:'waiting-producers',
  updated_at:new Date(now+1000).toISOString(),checked_at:new Date(now+1000).toISOString(),enabled:false,can_enable:false,effects:[],
  steps:Array.from({length:15},(_,i)=>({name:'controlled-'+i})),observed_checks:{state:'recorded',historical:true,version:4,
    checks:['policy','source-access','source-status','source-route','provider-route','native-projection','dns','dependencies','authorization','notification'].map(name=>({name}))}};}
test('T122 only actual same-operation recorded check payload is accepted',async t=>{
  const good=()=>{const v=publicView();return {schema:'anas.mail-verification-checks/v1',verification:v,checks:structuredClone(v.observed_checks.checks)};};
  await t.test('proper B and C typed envelopes',()=>{
    assert.equal(fixedView(good(),op,true).version,5);assert.equal(fixedView({schema:'anas.mail-verification-run/v1',verification:publicView()},op).operation_id,op);
  });
  for(const [name,change]of [
    ['wrong operation',x=>x.verification.operation_id='verify-'+'2'.repeat(32)],
    ['uncommitted array',x=>x.checks[0].name='different'],
    ['missing one actual check',x=>{x.checks.pop();x.verification.observed_checks.checks.pop();}],
    ['uncommitted attempt',x=>x.verification.observed_checks.state='unknown'],
    ['wrong attempt version',x=>x.verification.observed_checks.version=3],
    ['enabled inferred',x=>x.verification.can_enable=true],
    ['effects appeared',x=>x.verification.effects=[{kind:'outbound-canary'}]],
    ['expiry renewed',x=>x.verification.expires_at=new Date(now+900001).toISOString()],
  ])await t.test(name,()=>{const x=good();change(x);assert.throws(()=>fixedView(x,op,true));});
});

test('T122 candidate refuses before input or Playwright import',async()=>{
  assert.equal(FINAL_INPUTS_FROZEN,false);
  await assert.rejects(runActual('/nonexistent-should-not-be-read'),/candidate is not executable/);
});

test('T122 CSP denial navigation keeps browser GET completion and no redirects',
  {skip:!process.env.T122_CSP_CHROME_EXECUTABLE,timeout:120000},async t=>{
  const {chromium}=await import('@playwright/test');
  const fs=await import('node:fs/promises'),os=await import('node:os'),path=await import('node:path');
  const https=await import('node:https'),crypto=await import('node:crypto');
  const {execFile}=await import('node:child_process'),{promisify}=await import('node:util');
  const scratch=await fs.mkdtemp(path.join(os.tmpdir(),'t122-csp-local-'));await fs.chmod(scratch,0o700);
  let browser,server;const serverRequests=[],routeRequests=[],requestRows=[];
  t.after(async()=>{
    try{if(browser)await browser.close();}
    finally{if(server){server.closeAllConnections();await new Promise(resolve=>server.close(resolve));}await fs.rm(scratch,{recursive:true,force:true});}
  });
  const keyPath=path.join(scratch,'key.pem'),certPath=path.join(scratch,'cert.pem'),configPath=path.join(scratch,'openssl.cnf');
  await fs.writeFile(configPath,'[req]\nprompt=no\ndistinguished_name=dn\nx509_extensions=v3\n[dn]\nCN=localhost\n[v3]\nsubjectAltName=DNS:localhost,IP:127.0.0.1\n',{mode:0o600});
  await promisify(execFile)('openssl',['req','-x509','-newkey','rsa:2048','-nodes','-days','1','-config',configPath,
    '-keyout',keyPath,'-out',certPath],{timeout:5000,maxBuffer:1024*1024});await fs.chmod(keyPath,0o600);
  const key=await fs.readFile(keyPath),cert=await fs.readFile(certPath),fixtureCookie=crypto.randomBytes(24).toString('hex');
  let slowStarted,finishSlow;const slowHeaders=new Promise(resolve=>{slowStarted=resolve;});
  server=https.createServer({key,cert},(request,response)=>{
    const u=new URL(request.url,'https://127.0.0.1'),ordinary=(request.headers.cookie||'').includes(fixtureCookie);
    serverRequests.push({method:request.method,path:u.pathname+u.search,ordinary});
    response.setHeader('Content-Type','application/json');response.setHeader('Cache-Control','no-store');
    response.setHeader('Content-Security-Policy',"default-src 'none'; frame-ancestors 'none'");
    if(u.searchParams.has('redirect')){response.writeHead(302,{Location:'/api/mailboxes?unexpected-second=1'});response.end();return;}
    if(u.searchParams.has('slow')){
      response.writeHead(200);response.write('{"can_configure":');
      finishSlow=()=>response.end('false,"username":"ordinary"}');slowStarted();return;
    }
    if(u.pathname==='/api/mailboxes'){response.writeHead(200);response.end(JSON.stringify({can_configure:false,username:'ordinary'}));return;}
    if(u.pathname==='/setup/checks'||u.pathname==='/api/setup/verification'){
      response.writeHead(ordinary?403:401);response.end(JSON.stringify({error:ordinary?'forbidden':'unauthorized'}));return;
    }
    response.writeHead(404);response.end('{}');
  });
  await new Promise((resolve,reject)=>{server.once('error',reject);server.listen(0,'127.0.0.1',resolve);});
  const origin='https://127.0.0.1:'+server.address().port;
  const leaf=new crypto.X509Certificate(cert),pin=crypto.createHash('sha256').update(leaf.publicKey.export({type:'spki',format:'der'})).digest('base64');
  browser=await chromium.launch({headless:true,executablePath:process.env.T122_CSP_CHROME_EXECUTABLE,timeout:15000,
    args:['--no-proxy-server','--ignore-certificate-errors-spki-list='+pin]});
  const pages={};
  for(const role of ['ordinary','anonymous']){
    const context=await browser.newContext({serviceWorkers:'block'});
    if(role==='ordinary')await context.addCookies([{name:'__Host-t122-local-session',value:fixtureCookie,domain:'127.0.0.1',path:'/',httpOnly:true,secure:true,sameSite:'Lax'}]);
    // Keep request-stage routing active while the helper attaches its independent
    // response-stage gate. Only these local fixture GETs may reach the server.
    await context.route('**/*',async route=>{
      const request=route.request(),u=new URL(request.url());routeRequests.push({role,method:request.method(),path:u.pathname+u.search});
      if(u.origin!==origin||request.method()!=='GET'||!['/setup/checks','/api/setup/verification','/api/mailboxes'].includes(u.pathname))return route.abort();
      return route.continue();
    });
    context.on('request',request=>{
      const u=new URL(request.url()),row={role,method:request.method(),path:u.pathname+u.search,response_complete:false,status:null};
      requestRows.push(row);request.__t122=row;
    });
    pages[role]=await context.newPage();
  }
  const noSecrets=text=>assert.equal(text.includes(fixtureCookie),false,'local-session-value-in-response');
  await t.test('CSP denial documents retain the same browser roles and exactly five GETs',async()=>{
    for(const [role,status]of [['ordinary',403],['anonymous',401]]){
      const page=pages[role],denial=await navigationGET(page,origin+'/setup/checks?lang=en',status,noSecrets);
      assert.equal(denial.status,status);assert.equal(await page.locator('#start').count(),0);
      await assert.rejects(page.evaluate(async()=>fetch('/api/setup/verification?fixture=csp')));
      const history=await navigationGET(page,origin+'/api/setup/verification?operation_id='+op,status,noSecrets,true);
      assert.equal(history.status,status);assert.equal(JSON.parse(history.text).error,role==='ordinary'?'forbidden':'unauthorized');
    }
    const mailbox=await navigationGET(pages.ordinary,origin+'/api/mailboxes',200,noSecrets,true);
    assert.deepEqual(JSON.parse(mailbox.text),{can_configure:false,username:'ordinary'});
    assert.equal(serverRequests.length,5);assert.equal(routeRequests.length,5);assert.equal(requestRows.length,5);
    assert.deepEqual(serverRequests.map(x=>x.ordinary),[true,true,false,false,true]);
    assert.ok(requestRows.every(x=>x.method==='GET'&&x.response_complete===true&&Number.isFinite(Date.parse(x.finished_at))));
    assert.deepEqual(requestRows.map(x=>x.status),[403,403,401,401,200]);
  });
  await t.test('response headers do not manufacture body completion',async()=>{
    const pending=navigationGET(pages.ordinary,origin+'/api/mailboxes?slow=1',200,noSecrets,true);pending.catch(()=>{});
    await slowHeaders;const row=requestRows.at(-1);assert.equal(row.path,'/api/mailboxes?slow=1');assert.equal(row.response_complete,false);assert.equal(row.status,null);
    finishSlow();const value=await pending;assert.equal(JSON.parse(value.text).can_configure,false);assert.equal(row.response_complete,true);assert.equal(row.status,200);
  });
  await t.test('redirect second hop is never sent and the original route remains active',async()=>{
    const before=serverRequests.length;
    await assert.rejects(navigationGET(pages.ordinary,origin+'/api/mailboxes?redirect=1',200,noSecrets,true));
    assert.equal(serverRequests.length,before+1);assert.equal(serverRequests.at(-1).path,'/api/mailboxes?redirect=1');
    assert.equal(routeRequests.filter(x=>x.path.includes('unexpected-second')).length,0);
    assert.equal(requestRows.filter(x=>x.path.includes('unexpected-second')).length,0);assert.equal(requestRows.at(-1).response_complete,false);
    await assert.rejects(pages.ordinary.goto(origin+'/not-allowed',{waitUntil:'domcontentloaded',timeout:30000}));
    assert.equal(routeRequests.at(-1).path,'/not-allowed');assert.equal(serverRequests.length,before+1);
  });
});
