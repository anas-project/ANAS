// TEST_CASES: MAILMOD-T-122
// Actual CUI pages and real HTTP responses only. No route.fulfill, injected
// proof, fetch replacement, synthetic capability, SMTP, or provider mutation.
import assert from 'node:assert/strict';
import crypto from 'node:crypto';
import fs from 'node:fs/promises';
import https from 'node:https';
import tls from 'node:tls';
import path from 'node:path';
import {fileURLToPath,pathToFileURL} from 'node:url';
import {performance} from 'node:perf_hooks';

export const FINAL_INPUTS_FROZEN=false;
export const CASE_ID='MAILMOD-T-122';
export const OBSERVER_SECONDS=1775;
export const ACTIVE_STEPS=[['start',55],['checks-one',220],['import',75],['confirm-original',15],
  ['recheck',115],['stale-checks',60],['checks-two',220],['cancel',105]];
const CONTROL=15000,GET=30000;
const CHECK_NAMES=['policy','source-access','source-status','source-route','provider-route',
  'native-projection','dns','dependencies','authorization','notification'];
const BROWSER_TABLE={launch:60,tls:20,contexts:30,denials:120,identity:60,
  origin:30,draft:90,pages:120,startControls:45,active:900,history:105,back:75,restore:90,cleanup:30};
assert.equal(Object.values(BROWSER_TABLE).reduce((x,y)=>x+y,0),OBSERVER_SECONDS);
assert.equal(ACTIVE_STEPS.reduce((x,y)=>x+y[1],0)+35,900);
const PUBLIC_CUI_JS_SHA='9c61415f8c4705027d742057aee41aee4f0742e8bef073d1282051c97783a4ec';
const opPattern=/^verify-[a-f0-9]{32}$/;
const iso=()=>new Date().toISOString();
const object=v=>v!==null&&typeof v==='object'&&!Array.isArray(v);
const hash=raw=>crypto.createHash('sha256').update(raw).digest('hex');

export function exactKeys(value,keys){assert.ok(object(value));assert.deepEqual(Object.keys(value).sort(),[...keys].sort());}
export function activeAdmission(index,run,caseRemaining,unusedBookkeeping,now=Date.now()){
  assert.ok(Number.isInteger(index)&&index>=0&&index<ACTIVE_STEPS.length);
  assert.ok(Number.isFinite(caseRemaining)&&unusedBookkeeping>=0&&unusedBookkeeping<=35);
  const suffix=ACTIVE_STEPS.slice(index).reduce((n,row)=>n+row[1],0);
  if(index===0){assert.equal(run,null);assert.ok(caseRemaining>=900);assert.equal(unusedBookkeeping,35);}
  else{assert.ok(run&&opPattern.test(run.operation_id));assert.ok(Date.parse(run.expires_at)-now>=(suffix+unusedBookkeeping)*1000);}
  return {step:ACTIVE_STEPS[index][0],checked_at:new Date(now).toISOString(),
    original_expires_at:run?.expires_at??null,full_suffix_seconds:suffix,
    unused_bookkeeping_seconds:unusedBookkeeping,case_window_remaining_seconds:caseRemaining,
    known_before_dispatch:true};
}
export function fixedView(payload,expected,checks=false){
  assert.equal(payload.schema,checks?'anas.mail-verification-checks/v1':'anas.mail-verification-run/v1');
  const v=payload.verification;assert.ok(object(v));assert.match(v.operation_id,opPattern);
  if(expected!==null)assert.equal(v.operation_id,expected);
  assert.equal(v.enabled,false);assert.equal(v.can_enable,false);
  assert.ok(Number.isSafeInteger(v.version)&&v.version>0&&Number.isSafeInteger(v.revision)&&v.revision>0);
  assert.ok(Array.isArray(v.steps)&&v.steps.length===15&&new Set(v.steps.map(x=>x.name)).size===15);
  assert.deepEqual(v.effects,[]);
  for(const k of ['created_at','updated_at','expires_at','checked_at'])assert.ok(Number.isFinite(Date.parse(v[k])));
  assert.ok(Date.parse(v.expires_at)>Date.parse(v.created_at)&&Date.parse(v.expires_at)-Date.parse(v.created_at)<=900000);
  if(checks){
    assert.equal(v.state,'waiting-producers');assert.equal(v.persisted_state,'waiting-producers');
    const c=v.observed_checks;assert.ok(c&&c.state==='recorded'&&c.historical===true);
    assert.equal(c.checks.length,10);assert.deepEqual([...c.checks.map(x=>x.name)].sort(),[...CHECK_NAMES].sort());
    assert.deepEqual(payload.checks,c.checks);assert.equal(c.version+1,v.version);
  }
  return v;
}

async function privateBytes(file,max=4*1024*1024){
  assert.ok(path.isAbsolute(file));assert.equal(await fs.realpath(file),file);
  const st=await fs.lstat(file);assert.ok(st.isFile()&&!st.isSymbolicLink()&&st.nlink===1&&st.size<=max);
  assert.equal(st.mode&0o777,0o600);assert.equal(st.uid,process.getuid());
  return fs.readFile(file);
}
async function privateJSON(file){return JSON.parse(await privateBytes(file));}
async function refJSON(ref){
  exactKeys(ref,['path','sha256','bytes']);const raw=await privateBytes(ref.path);
  assert.equal(raw.length,ref.bytes);assert.equal(hash(raw),ref.sha256);return JSON.parse(raw);
}
async function save(file,value){
  const fd=await fs.open(file,'wx',0o600);
  try{await fd.writeFile(JSON.stringify(value,null,2)+'\n');await fd.sync();}finally{await fd.close();}
  const parent=await fs.open(path.dirname(file),'r');try{await parent.sync();}finally{await parent.close();}
}
function timed(ms,callback,reason){
  assert.ok(Number.isFinite(ms)&&ms>0);let timer;
  return Promise.race([Promise.resolve().then(callback),new Promise((_,reject)=>{
    timer=setTimeout(()=>reject(new Error(reason)),ms);
  })]).finally(()=>clearTimeout(timer));
}
export async function navigationGET(page,url,expected,noSecrets,rejectRedirect=false){
  // Read the real navigation response; denial-document CSP remains in force.
  // Attachment, response/body and teardown share the original single GET30.
  const target=new URL(url);assert.equal(target.protocol,'https:');assert.equal(target.username+target.password+target.hash,'');
  const deadline=performance.now()+GET;
  const remaining=()=>{const left=deadline-performance.now();assert.ok(left>0,'actual-navigation-window');return left;};
  const within=work=>timed(remaining(),work,'actual-navigation-window');
  let session,onPaused,closing=false,readComplete=false,gatePassed=false;
  const pausedTasks=[];let rejectGate;
  const gateFailure=new Promise((_,reject)=>{rejectGate=reject;});gateFailure.catch(()=>{});
  try{
    if(rejectRedirect){
      session=await within(async()=>{
        const attached=await page.context().newCDPSession(page);
        if(closing){await attached.detach();throw new Error('late-navigation-CDP-attachment');}
        return attached;
      });
      const {frameTree}=await within(()=>session.send('Page.getFrameTree'));
      onPaused=event=>{
        const task=Promise.resolve().then(async()=>{
          let released=false;
          try{
            assert.equal(pausedTasks.length,1);assert.equal(event.request.url,target.href);
            assert.equal(event.request.method,'GET');assert.equal(event.resourceType,'Document');
            assert.equal(event.frameId,frameTree.frame.id);assert.equal(event.redirectedRequestId,undefined);
            assert.equal(event.responseErrorReason,undefined);assert.ok(Number.isInteger(event.responseStatusCode));
            if(event.responseStatusCode>=300&&event.responseStatusCode<400){
              await session.send('Fetch.failRequest',{requestId:event.requestId,errorReason:'Aborted'});released=true;
              throw new Error('navigation-redirect-refused');
            }
            await session.send('Fetch.continueResponse',{requestId:event.requestId});released=true;gatePassed=true;
          }catch(error){
            if(!released)await session.send('Fetch.failRequest',{requestId:event.requestId,errorReason:'Aborted'}).catch(()=>{});
            throw error;
          }
        });
        pausedTasks.push(task);task.catch(rejectGate);
      };
      session.on('Fetch.requestPaused',onPaused);
      // This independent response-stage session must coexist with the unchanged
      // context.route request-stage guard. No status, header or body is replaced.
      await within(()=>session.send('Fetch.enable',{patterns:[{urlPattern:target.href.replace(/[?*\\]/g,'\\$&'),
        resourceType:'Document',requestStage:'Response'}]}));
    }
    return await within(()=>Promise.race([(async()=>{
      const response=await page.goto(target.href,{waitUntil:'domcontentloaded',timeout:remaining()});assert.ok(response);
      const request=response.request();assert.equal(request.method(),'GET');assert.equal(request.url(),target.href);
      assert.equal(response.url(),target.href);assert.equal(request.isNavigationRequest(),true);assert.equal(request.frame(),page.mainFrame());
      if(rejectRedirect){assert.equal(request.redirectedFrom(),null);await Promise.all(pausedTasks);assert.equal(pausedTasks.length,1);assert.equal(gatePassed,true);}
      const text=await response.text();assert.equal(await response.finished(),null);remaining();
      noSecrets(text);assert.ok(text.length<=4*1024*1024);
      assert.ok(request.__t122);Object.assign(request.__t122,{response_complete:true,status:response.status(),finished_at:iso()});
      assert.equal(response.status(),expected);readComplete=true;return {status:response.status(),text};
    })(),gateFailure]));
  }finally{
    closing=true;
    if(session){
      const teardown=(async()=>{
        try{if(!readComplete)await session.send('Page.stopLoading');await session.send('Fetch.disable');}
        finally{if(onPaused)session.off('Fetch.requestPaused',onPaused);await session.detach();}
      })();
      teardown.catch(()=>{});await within(()=>teardown);
    }
  }
}
export async function captured(ref,role,expectedSHA,now=Date.now()){
  const v=await refJSON(ref),proof=await privateJSON(path.join(path.dirname(path.dirname(ref.path)),'result.json'));
  assert.equal(v.schema,'anas.mail-outbound-delivery-role-private/v1');assert.equal(v.provider,'llng');
  assert.equal(v.role,role);assert.equal(proof.schema,'anas.mail-outbound-delivery-role-capture/v1');
  assert.equal(proof.role,role);assert.equal(proof.script_sha256,expectedSHA);
  assert.equal(proof.success,true);assert.equal(proof.actual_role_and_current_person_verified,true);
  assert.equal(proof.only_actual_Mail_session_cookie_retained,true);assert.equal(proof.native_or_Roundcube_capture,false);
  assert.ok(proof.checks.includes('actual_Mail_session_and_role_capability_without_native_or_Roundcube'));
  assert.ok(now-Date.parse(v.captured_at)>=-1000&&now-Date.parse(v.captured_at)<240000);
  exactKeys(v.origins,['mail','portal','iam']);
  for(const [kind,host]of Object.entries({mail:'mail',portal:'portal',iam:'auth'}))
    assert.equal(v.origins[kind],`https://${host}.nan.hlong.wang:10000`);
  return v;
}
function verifiedHealth(artifact){
  return new Promise((resolve,reject)=>{
    let timer,ended=false;
    const finish=(error,status)=>{if(ended)return;ended=true;clearTimeout(timer);error?reject(error):resolve(status);};
    const origin=new URL(artifact.origins.mail),leaf=new crypto.X509Certificate(artifact.leaf_pem);
    const request=https.get({hostname:'127.0.0.1',port:10000,path:'/healthz',servername:origin.hostname,
      headers:{Host:origin.host},ca:artifact.ca_pem,rejectUnauthorized:true,
      checkServerIdentity:(_name,cert)=>{const e=tls.checkServerIdentity(origin.hostname,cert);if(e)return e;
        if(new crypto.X509Certificate(cert.raw).fingerprint256!==leaf.fingerprint256)return new Error('TLS-identity-mismatch');}},response=>{
      response.on('error',error=>finish(error));response.resume();response.on('end',()=>finish(null,response.statusCode));
    });
    request.on('error',error=>finish(error));
    request.setTimeout(10000,()=>request.destroy(new Error('TLS-socket-timeout')));
    timer=setTimeout(()=>request.destroy(new Error('TLS-absolute-window')),10000);
  });
}

export async function runActual(inputPath){
  assert.equal(FINAL_INPUTS_FROZEN,true,'T122 candidate is not executable');
  const processBegan=performance.now(),input=await privateJSON(inputPath);
  exactKeys(input,['schema','case_id','request','administrator_capture','ordinary_capture',
    'observer_sha256','output','chrome_executable']);
  assert.equal(input.schema,'anas.mail-T122-observer-input/v1');assert.equal(input.case_id,CASE_ID);
  assert.equal(input.observer_sha256,hash(await fs.readFile(fileURLToPath(import.meta.url))));
  const handoff=await refJSON(input.request);
  assert.equal(handoff.schema,'anas.mail-T122-browser-handoff/v1');assert.equal(handoff.case_id,CASE_ID);
  assert.equal(handoff.operation_id_source,'actual-page-Start-response');
  assert.equal(handoff.fixed_observer_seconds,OBSERVER_SECONDS);assert.equal(handoff.original_run_seconds,900);
  assert.equal(handoff.observer_transport_cleanup_seconds,30);assert.equal(handoff.observer_handoff_seconds,20);
  assert.ok(path.isAbsolute(input.output));assert.equal(await fs.realpath(path.dirname(input.output)),path.dirname(input.output));
  await fs.mkdir(input.output,{mode:0o700});const secret=path.join(input.output,'private');await fs.mkdir(secret,{mode:0o700});
  const end=processBegan+OBSERVER_SECONDS*1000,groupUsed={};
  let browser,admin,ordinary,anonymous,A,B,ordinaryPage,anonymousPage;
  let operation=null,firstView=null,lastView=null,lastState=null,original=null,changed=false;
  let unknown=false,active=false,activeIndex=-1,activeBook=0,serverAnchor=null,phase='input';
  let mutationIntent=null,requestSerial=0,allPending=new Set(),unknownErrors=[],requests=[],assets=[];
  let responseFailureSerial=0;const responseFailures=[];
  const evidence={schema:'anas.mail-T122-actual-browser-evidence/v1',operation_id:null,outcome:'FAIL',unknown_write:false,
    active:[],active_admissions:[],dom:{},draft:{state:'unchanged',writes_dispatched:0,original:null,saved:null,
      save_request:null,save_reply:null,restore_request:null,restore_reply:null,final:null},denials:[],
    mailboxes:{},ingress:null,terminal_history:null,back_navigation:null,failure_stage:null};
  const audit={outside:0,forbidden:0,verification_posts:0,draft_puts:0,raw_requests:requests};
  const checkRemaining=(seconds,reserve=120)=>assert.ok((end-performance.now())/1000>=seconds+reserve,'whole-observer-next-call-window');
  const group=async(name,work,reserve=120)=>{
    const limit=BROWSER_TABLE[name]*1000,used=groupUsed[name]||0;
    assert.ok(limit>used);checkRemaining((limit-used)/1000,reserve);
    const began=performance.now();try{return await timed(limit-used,work,'fixed-'+name+'-window');}
    finally{groupUsed[name]=used+performance.now()-began;assert.ok(groupUsed[name]<=limit,'late-'+name+'-result');}
  };
  const book=async(name,value)=>{
    const began=performance.now();await save(path.join(secret,name+'.json'),value);
    if(active){activeBook+=(performance.now()-began)/1000;assert.ok(activeBook<=35,'active35-bookkeeping-exhausted');}
  };
  function serverNow(){return Math.max(Date.now(),serverAnchor?serverAnchor.unix+(performance.now()-serverAnchor.monotonic):0);}
  function pin(v,requestBegan){
    if(firstView){for(const k of ['operation_id','revision','created_at','expires_at'])assert.equal(v[k],firstView[k]);assert.ok(v.version>=lastView.version);}
    else{firstView=v;operation=v.operation_id;evidence.operation_id=operation;}
    lastView=v;serverAnchor={unix:Date.parse(v.checked_at),monotonic:requestBegan};
  }
  const cookieValues=[];
  function noSecrets(value){const raw=typeof value==='string'?value:JSON.stringify(value);for(const v of cookieValues)assert.ok(!raw.includes(v),'session-value-in-response-or-console');}
  function normalized(url){const u=new URL(url);return u.pathname;}
  function allowRequest(request,role){
    const u=new URL(request.url()),method=request.method();
    if(u.origin!=='https://mail.nan.hlong.wang:10000'||u.username||u.password){audit.outside++;return false;}
    const gets=new Set(['/','/favicon.ico','/healthz','/setup','/setup/checks','/api/me','/api/mailboxes','/api/setup','/api/ingress','/api/setup/verification']);
    if(method==='GET'&&(gets.has(u.pathname)||/^\/assets\/[a-z0-9.-]+$/.test(u.pathname)))return true;
    if(role!=='administrator'||!mutationIntent||method!==mutationIntent.method||u.pathname!==mutationIntent.path){audit.forbidden++;return false;}
    const body=JSON.parse(request.postData()||'null');
    if(u.pathname==='/api/setup/verification'){
      exactKeys(body,['operation_id','revision','source_id','mailbox_id','address']);assert.match(body.operation_id,opPattern);
      assert.equal(body.source_id,'');assert.equal(body.revision,lastState.revision);
      assert.equal(body.mailbox_id,mutationIntent.target.mailbox_id);assert.equal(body.address,mutationIntent.target.address);
    }else if(u.pathname==='/api/setup')assert.deepEqual(body,mutationIntent.body);
    else assert.deepEqual(body,{operation_id:operation,version:mutationIntent.version});
    assert.equal(mutationIntent.used,false,'duplicate-write-attempt');mutationIntent.used=true;
    if(active&&u.pathname!=='/api/setup/verification'){
      const later=ACTIVE_STEPS.slice(activeIndex+1).reduce((n,x)=>n+x[1],0);
      assert.ok(Date.parse(firstView.expires_at)-serverNow()>=(mutationIntent.window/1000+15+later+35-activeBook)*1000,
        'full-post-and-following-window-unavailable');
    }
    if(method==='PUT')audit.draft_puts++;else audit.verification_posts++;
    return true;
  }
  async function contextFor(artifact,role){
    const ctx=await browser.newContext({serviceWorkers:'block'});
    if(artifact){
      const host=new URL(artifact.origins.mail).hostname;
      const cookies=artifact.cookies.filter(x=>x.name==='__Host-anas-mail-session'&&x.domain===host);
      assert.equal(cookies.length,1);assert.ok(cookies[0].httpOnly&&cookies[0].secure&&cookies[0].path==='/');
      cookieValues.push(cookies[0].value);await ctx.addCookies(cookies);
    }
    await ctx.route('**/*',async route=>{
      try{if(!allowRequest(route.request(),role))return await route.abort();return await route.continue();}
      catch{audit.forbidden++;return route.abort();}
    });
    ctx.on('request',request=>{
      const item={id:++requestSerial,role,method:request.method(),path:normalized(request.url()),
        started_at:iso(),started_monotonic:performance.now(),response_complete:false,status:null};
      requests.push(item);request.__t122=item;
      if(item.method!=='GET')allPending.add(request);
    });
    ctx.on('requestfailed',request=>{if(request.method()!=='GET'){unknown=true;unknownErrors.push('requestfailed-after-write');}});
    ctx.on('console',message=>{try{noSecrets(message.text());}catch{unknown=true;unknownErrors.push('private-console-boundary');}});
    ctx.on('response',response=>{
      const pathname=normalized(response.url());
      if(pathname==='/assets/setup-checks.js'){
        const task=timed(GET,()=>response.body(),'actual-CUI-asset-read').then(raw=>assert.equal(hash(raw),PUBLIC_CUI_JS_SHA));
        assets.push(task);task.catch(()=>{});
      }
    });
    return ctx;
  }
  async function api(page,method,pathname,body,expected=200){
    checkRemaining(30);
    if(method==='PUT'){mutationIntent={method,path:pathname,body,used:false,window:GET};}
    const started=performance.now();let dispatched=false;
    try{
      const raw=await timed(GET,()=>page.evaluate(async({method,pathname,body})=>{
        const controller=new AbortController(),timer=setTimeout(()=>controller.abort(),30000);
        try{const response=await fetch(pathname,{method,cache:'no-store',credentials:'same-origin',redirect:'error',
          signal:controller.signal,...(body===undefined?{}:{headers:{'Content-Type':'application/json'},body:JSON.stringify(body)})});
          const text=await response.text();return {status:response.status,text};}
        finally{clearTimeout(timer);}
      },{method,pathname,body}),'actual-API-window');
      dispatched=!!mutationIntent?.used;noSecrets(raw.text);assert.ok(raw.text.length<=4*1024*1024);
      const value=JSON.parse(raw.text);assert.equal(raw.status,expected);
      const requestPath=new URL(pathname,'https://mail.nan.hlong.wang:10000').pathname;
      const request=[...allPending].find(x=>x.method()===method&&normalized(x.url())===requestPath);
      if(request)allPending.delete(request);
      for(let i=requests.length-1;i>=0;i--)if(requests[i].path===requestPath&&requests[i].method===method&&!requests[i].response_complete){
        Object.assign(requests[i],{response_complete:true,status:raw.status,finished_at:iso()});break;}
      assert.ok(performance.now()-started<=GET);return {status:raw.status,body:value};
    }catch(error){if(method!=='GET'&&(mutationIntent?.used||dispatched)){unknown=true;unknownErrors.push('write-API-no-confirmed-body');}throw error;}
    finally{if(method==='PUT')mutationIntent=null;}
  }
  async function navigationAPI(page,pathname,expected=200){
    checkRemaining(30);
    assert.ok(pathname==='/api/mailboxes'||pathname==='/api/setup/verification?operation_id=verify-'+'0'.repeat(32));
    const raw=await navigationGET(page,new URL(pathname,'https://mail.nan.hlong.wang:10000').href,expected,noSecrets,true);
    return {status:raw.status,body:JSON.parse(raw.text)};
  }
  async function captureFailedResponse(observed,text,deadline,isClosed){
    // Diagnostics never admit a write. Only the original window and active35
    // may cover this failure-only save; an OS/filesystem completion can be late.
    if(!observed.body_complete){observed.body_capture_omitted='body-incomplete';return;}
    if(!observed.no_secrets_passed){observed.body_capture_omitted='no-secrets-rejected';return;}
    if(!observed.body_character_limit_passed){observed.body_capture_omitted='character-size-limit';return;}
    if(isClosed()||performance.now()>=deadline){observed.body_capture_omitted='window-expired';return;}
    if(active&&activeBook>=35){observed.body_capture_omitted='active35-exhausted';return;}
    const began=performance.now(),wasActive=active;let savedRef=null;
    try{
      const receipt={schema:'anas.mail-T122-failed-response-receipt/v1',step:observed.step,
        method:observed.method,path:observed.path,status:observed.status,body_complete:true,
        body_representation:'Playwright.Response.text() decoded text, JSON string',
        text_utf16_code_units:text.length,text_utf8_bytes:Buffer.byteLength(text,'utf8'),body_text:text};
      const raw=Buffer.from(JSON.stringify(receipt,null,2)+'\n','utf8');
      observed.receipt_json_bytes=raw.length;
      // The existing character check is not a byte bound. Escaping must still
      // fit the unchanged private JSON reader's actual 4 MiB byte limit.
      if(raw.length>4*1024*1024){observed.body_capture_omitted='serialized-size-limit';return;}
      if(isClosed()||performance.now()>=deadline){observed.body_capture_omitted='window-expired';return;}
      if(wasActive&&activeBook+(performance.now()-began)/1000>=35){observed.body_capture_omitted='active35-exhausted';return;}
      const file=path.join(secret,'failed-response-'+String(++responseFailureSerial).padStart(2,'0')+'.json');
      observed.receipt_state='saving';await save(file,receipt);
      if(isClosed()||performance.now()>=deadline){observed.receipt_state='not-completed-within-window';observed.body_capture_omitted='save-not-completed-within-window';return;}
      savedRef={path:file,sha256:hash(raw),bytes:raw.length};
    }catch{observed.receipt_state='save-failed';observed.body_capture_omitted='storage-failed';}
    finally{if(wasActive)activeBook+=(performance.now()-began)/1000;}
    if(savedRef){
      if(isClosed()||performance.now()>=deadline){observed.receipt_state='not-completed-within-window';observed.body_capture_omitted='save-not-completed-within-window';return;}
      if(wasActive&&activeBook>35){observed.receipt_state='not-admitted';observed.body_capture_omitted='active35-exhausted';return;}
      observed.response_ref=Object.freeze(savedRef);observed.receipt_state='saved-within-window';observed.body_capture_omitted=null;
    }
  }
  function watch(page,step,method,pathname,window,dispatchWindow){
    let resolve,reject,timer,requestSeen=false;const promise=new Promise((yes,no)=>{resolve=yes;reject=no;});promise.catch(()=>{});
    const remove=()=>{page.off('request',onRequest);clearTimeout(timer);};
    const onRequest=request=>{
      if(request.method()!==method||normalized(request.url())!==pathname)return;
      if(requestSeen){reject(new Error('duplicate-actual-request'));return;}requestSeen=true;clearTimeout(timer);
      const began=performance.now(),started=iso(),body=request.postData()?JSON.parse(request.postData()):null;
      const deadline=began+window;let closed=false,responseText=null;
      const observed={step,method,path:pathname,stage:'response-headers',status:null,headers_received:false,
        body_complete:false,no_secrets_passed:false,body_character_limit_passed:false,
        receipt_state:'not-saved',body_capture_omitted:'not-attempted',receipt_json_bytes:null,response_ref:null};
      timed(window,async()=>{
        try{
          const response=await request.response();assert.ok(response);
          observed.status=response.status();observed.headers_received=true;observed.stage='response-body';
          const text=await response.text();responseText=text;observed.body_complete=true;observed.stage='no-secrets';
          noSecrets(text);observed.no_secrets_passed=true;observed.stage='body-character-limit';
          assert.ok(text.length<=4*1024*1024);observed.body_character_limit_passed=true;observed.stage='json-parse';
          const payload=JSON.parse(text);observed.stage='http-status';assert.equal(response.status(),200);
          observed.stage='fixed-view';
          const v=fixedView(payload,operation===null&&method==='POST'?body?.operation_id:operation,pathname.endsWith('/checks'));
          observed.stage='post-validation';
          if(method==='POST')allPending.delete(request);
          if(request.__t122)Object.assign(request.__t122,{response_complete:true,status:response.status(),finished_at:iso()});
          const record={step,method,path:pathname,status:response.status(),request:body,response:payload,
            started_at:started,finished_at:iso(),budget_seconds:window/1000};
          assert.ok(performance.now()-began<=window);return {record,view:v,began};
        }catch(error){
          try{await captureFailedResponse(observed,responseText,deadline,()=>closed);}
          catch{observed.receipt_state='save-failed';observed.body_capture_omitted='diagnostic-failure';}
          throw error;
        }
      },'actual-response-body-window').then(value=>{closed=true;remove();resolve(value);},error=>{
        closed=true;
        const snapshot={...observed};
        if(snapshot.receipt_state==='saving'){
          snapshot.receipt_state='not-completed-within-window';snapshot.body_capture_omitted='save-not-completed-within-window';
        }
        if(snapshot.receipt_state!=='saved-within-window')snapshot.response_ref=null;
        // Freeze a value snapshot now. A late filesystem completion must never
        // add a reference or upgrade this already reported failure.
        responseFailures.push(Object.freeze(snapshot));
        if(method==='POST'){unknown=true;unknownErrors.push('POST-body-or-ack-unknown');}remove();reject(error);
      });
    };
    page.on('request',onRequest);timer=setTimeout(()=>{remove();reject(new Error('expected-request-not-dispatched'));},dispatchWindow);
    return promise;
  }
  async function recorded(item){
    evidence.active.push(item.record);pin(item.view,item.began);
    await book('response-'+String(evidence.active.length).padStart(2,'0')+'-'+item.record.step,item.record);
    return item.view;
  }
  async function dom(page,v,name){
    // The original15 covers both the actual readiness observation and DOM read.
    const raw=await timed(CONTROL,async()=>{
    await page.waitForFunction(({operation,version})=>{
      const text=document.getElementById('run')?.textContent||'';
      return text.includes(operation)&&[...document.querySelectorAll('#run dd')].some(x=>x.textContent===String(version))
        &&document.querySelectorAll('#observations article').length===10;
    },{operation:v.operation_id,version:v.version},{timeout:CONTROL});
    return page.evaluate(()=>{
      const fields=node=>Object.fromEntries([...node.querySelectorAll(':scope > dt')].map(x=>[x.textContent,x.nextElementSibling?.textContent??'']));
      const words=setupChecksWords.en;
      return {words,run:fields(document.getElementById('run')),attempt:fields(document.getElementById('attempt')),
        rows:[...document.querySelectorAll('#observations article')].map(x=>({name:x.dataset.checkName,title:x.querySelector('h3').textContent,
          fields:fields(x.querySelector('dl'))})),stage_count:document.querySelectorAll('#stages article').length,
        confirm:document.getElementById('confirm').checked,actions:['recheck','checks','cancel'].filter(x=>!document.getElementById(x).disabled),
        unexpected_enable:document.querySelectorAll('#enable').length};
    });
    },'actual-DOM-complete-window');
    noSecrets(raw);const w=raw.words.text;
    assert.equal(raw.run[w.operation],v.operation_id);assert.equal(raw.run[w.version],String(v.version));
    assert.equal(raw.run[w.revision],String(v.revision));assert.equal(raw.stage_count,15);assert.equal(raw.unexpected_enable,0);
    assert.equal(raw.rows.length,10);assert.equal(raw.attempt[w.attempt],String(v.observed_checks.attempt));
    assert.equal(raw.attempt[w.started],v.observed_checks.started_at);assert.equal(raw.attempt[w.finished],v.observed_checks.finished_at);
    for(const check of v.observed_checks.checks){
      const row=raw.rows.find(x=>x.name===check.name);assert.ok(row);assert.equal(row.title,raw.words.names[check.name]);
      assert.equal(row.fields[w.state],raw.words.states[check.state]);assert.equal(row.fields[w.layer],raw.words.layers[check.layer]);
      assert.ok(row.fields[w.reason].endsWith(' ('+check.reason+')'));
      assert.equal(row.fields[w.started],check.started_at);assert.equal(row.fields[w.checked],check.checked_at);
      for(const [key,label]of Object.entries({observed_at:'observed',source_id:'sourceID',generation:'generation',route_revision:'routeRevision',
        projection_revision:'projectionRevision',capacity_bytes:'capacity',used_bytes:'used'}))
        if(check[key]!==undefined)assert.equal(row.fields[w[label]],String(check[key]));
    }
    await book('actual-dom-'+name,raw);
    evidence.dom[name]={operation_id:v.operation_id,version:v.version,observed_checks:v.observed_checks,row_count:raw.rows.length,
      enabled:false,confirmation_checked:raw.confirm,enabled_actions:raw.actions};
  }
  function admitStep(index){
    activeIndex=index;const value=activeAdmission(index,index===0?null:firstView,
      (end-performance.now())/1000-300,35-activeBook,serverNow());
    evidence.active_admissions.push(value);return value;
  }
  async function action(page,kind,step,index,seconds){
    admitStep(index);phase=step;await page.locator('#confirm').check({timeout:CONTROL});
    const oldVersion=lastView.version;
    const pre=watch(page,step+'-pre','GET','/api/setup/verification',GET,CONTROL);
    const post=watch(page,step,'POST','/api/setup/verification/'+kind,seconds*1000,CONTROL+GET);
    mutationIntent={method:'POST',path:'/api/setup/verification/'+kind,version:oldVersion,used:false,window:seconds*1000};
    await page.locator('#'+kind).click({timeout:CONTROL});
    let committed=false;
    try{const before=await pre;assert.equal(before.view.version,oldVersion);await recorded(before);
      const after=await post;assert.equal(after.view.version,oldVersion+(kind==='cancel'?1:2));await recorded(after);
      committed=true;await dom(page,after.view,step);return after.view;
    }catch(error){
      if(mutationIntent?.used&&!committed){unknown=true;unknownErrors.push('POST-identity-or-record-unknown');}
      throw error;
    }finally{mutationIntent=null;}
  }
  async function restoreDraft(){
    if(!changed)return;
    assert.equal(unknown,false);assert.equal(allPending.size,0);
    const current=await api(A,'GET','/api/setup');assert.deepEqual(current.body.state,lastState);
    const intended={revision:lastState.revision,draft:original.draft};evidence.draft.restore_request=intended;
    const restored=await api(A,'PUT','/api/setup',intended);assert.equal(restored.body.state.revision,lastState.revision+1);
    assert.deepEqual(restored.body.state.draft,original.draft);evidence.draft.restore_reply=restored.body.state;
    const final=await api(A,'GET','/api/setup');assert.deepEqual(final.body.state,restored.body.state);
    evidence.draft.final=final.body.state;evidence.draft.state='restored';lastState=final.body.state;changed=false;
  }
  try{
    let adminArtifact,ordinaryArtifact;
    await group('contexts',async()=>{adminArtifact=await captured(input.administrator_capture,'admin',handoff.capture_source_sha256);ordinaryArtifact=await captured(input.ordinary_capture,'owner',handoff.capture_source_sha256);
      assert.deepEqual(adminArtifact.origins,ordinaryArtifact.origins);assert.equal(new crypto.X509Certificate(adminArtifact.leaf_pem).fingerprint256,
        new crypto.X509Certificate(ordinaryArtifact.leaf_pem).fingerprint256);});
    await group('tls',async()=>{assert.equal(await verifiedHealth(adminArtifact),200);assert.equal(await verifiedHealth(ordinaryArtifact),200);});
    await group('launch',async()=>{
      const {chromium}=await import('@playwright/test');
      const leaf=new crypto.X509Certificate(adminArtifact.leaf_pem),pin=crypto.createHash('sha256').update(leaf.publicKey.export({type:'spki',format:'der'})).digest('base64');
      assert.ok(path.isAbsolute(input.chrome_executable));assert.equal(await fs.realpath(input.chrome_executable),input.chrome_executable);
      browser=await chromium.launch({headless:true,timeout:60000,executablePath:input.chrome_executable,
        args:['--no-proxy-server','--host-resolver-rules=MAP mail.nan.hlong.wang 127.0.0.1','--ignore-certificate-errors-spki-list='+pin]});
    });
    await group('contexts',async()=>{
      admin=await contextFor(adminArtifact,'administrator');ordinary=await contextFor(ordinaryArtifact,'ordinary');anonymous=await contextFor(null,'anonymous');
      A=await admin.newPage();B=await admin.newPage();ordinaryPage=await ordinary.newPage();anonymousPage=await anonymous.newPage();
      for(const page of [A,B,ordinaryPage,anonymousPage]){page.setDefaultTimeout(CONTROL);page.setDefaultNavigationTimeout(GET);}
    });
    phase='role-denial';
    await group('denials',async()=>{
      for(const [role,page,status]of [['ordinary',ordinaryPage,403],['anonymous',anonymousPage,401]]){
        checkRemaining(30);
        const pageReply=await navigationGET(page,'https://mail.nan.hlong.wang:10000/setup/checks?lang=en',status,noSecrets);
        assert.equal(pageReply.status,status);assert.equal(await page.locator('#start').count(),0);evidence.denials.push({role,surface:'page',status});
        const denied=await navigationAPI(page,'/api/setup/verification?operation_id=verify-'+'0'.repeat(32),status);
        evidence.denials.push({role,surface:'history',status:denied.status});
      }
    });
    await group('origin',()=>A.goto('https://mail.nan.hlong.wang:10000/healthz',{waitUntil:'domcontentloaded',timeout:GET}));
    await group('identity',async()=>{
      const x=await api(A,'GET','/api/mailboxes'),y=await navigationAPI(ordinaryPage,'/api/mailboxes');
      assert.equal(x.body.can_configure,true);assert.equal(y.body.can_configure,false);assert.notEqual(x.body.username,y.body.username);
      assert.equal(x.body.username,adminArtifact.identity.identity.body.username);
      assert.equal(y.body.username,ordinaryArtifact.identity.identity.body.username);
      evidence.mailboxes={administrator:x.body,ordinary:y.body};
    });
    phase='draft';
    await group('draft',async()=>{
      const current=await api(A,'GET','/api/setup');assert.equal(current.body.enabled,false);
      original=structuredClone(current.body.state);lastState=structuredClone(original);evidence.draft.original=original;
      const planned={inbound:'direct',domain:'nan.hlong.wang',source_url:'',ingress_secret_ref:'',notification_url:'',notification_secret_ref:'',
        outbound:{provider:'direct',host:'',port:0,tls:'',username:'',secret_ref:''},
        limits:{additional_mailboxes:2,aliases:10,mailbox_bytes:2147483648,messages_per_minute:30,cloud_bytes:0,delivered_days:0},limits_confirmed:true};
      const intended={revision:lastState.revision,draft:planned};evidence.draft.save_request=intended;
      changed=true;const saved=await api(A,'PUT','/api/setup',intended);assert.equal(saved.body.enabled,false);
      assert.equal(saved.body.state.revision,original.revision+1);assert.deepEqual(saved.body.state.draft,planned);
      lastState=saved.body.state;evidence.draft.save_reply=lastState;
      const final=await api(A,'GET','/api/setup');assert.deepEqual(final.body.state,lastState);evidence.draft.saved=final.body.state;
    });
    phase='pages';
    await group('pages',async()=>{
      for(const page of [A,B]){
        const seen=page.waitForResponse(r=>normalized(r.url())==='/api/ingress'&&r.request().method()==='GET',{timeout:60000});seen.catch(()=>{});
        await page.goto('https://mail.nan.hlong.wang:10000/setup/checks?lang=en',{waitUntil:'domcontentloaded',timeout:GET});
        const [body]=await timed(GET,()=>Promise.all([
          seen.then(response=>response.json()),
          page.waitForFunction(()=>!document.getElementById('start-consent').disabled&&document.querySelectorAll('#mailbox option').length>1,null,{timeout:GET})
        ]),'metadata-body-and-DOM-window');
        assert.deepEqual(body.sources,[]);evidence.ingress=body;
      }
      await Promise.all(assets);
    });
    const target=evidence.mailboxes.administrator.mailboxes.find(x=>x.status==='ready'&&x.addresses?.some(a=>typeof a==='string'&&a.endsWith('@nan.hlong.wang')));
    assert.ok(target);const address=target.addresses.find(a=>a.endsWith('@nan.hlong.wang'));
    // The three original15 controls are charged before the original run900.
    await group('startControls',async()=>{
      await A.locator('#mailbox').selectOption(target.id+' '+address,{timeout:CONTROL});
      await A.locator('#start-consent').check({timeout:CONTROL});
      checkRemaining(900,300);admitStep(0);phase='start';
      const start=watch(A,'start','POST','/api/setup/verification',40000,CONTROL);
      mutationIntent={method:'POST',path:'/api/setup/verification',used:false,window:40000,target:{mailbox_id:target.id,address}};
      await A.locator('#start').click({timeout:CONTROL});
      // Store the promise, not a manufactured response; network/body remains in
      // the original Start40 active portion and is awaited immediately below.
      mutationIntent.startPromise=start;
    },1200);
    active=true;
    await group('active',async()=>{
      const first=await mutationIntent.startPromise;mutationIntent=null;await recorded(first);
      assert.equal(first.view.state,'waiting-producers');assert.equal(first.view.persisted_state,'waiting-producers');
      assert.ok(first.view.observed_binding&&first.view.binding_observed_at);
      await A.waitForFunction(()=>document.getElementById('run').textContent.includes(document.getElementById('operation').value)&&!document.getElementById('confirm').disabled,null,{timeout:CONTROL});
      const one=await action(A,'checks','checks-one',1,145);
      admitStep(2);phase='import';await B.locator('#operation').fill(operation,{timeout:CONTROL});
      const imported=watch(B,'import','GET','/api/setup/verification',GET,CONTROL);await B.locator('#read').click({timeout:CONTROL});
      const imp=await imported;await recorded(imp);assert.deepEqual(imp.view.observed_checks,one.observed_checks);await dom(B,imp.view,'import');
      assert.equal(await B.locator('#confirm').isChecked(),false);
      admitStep(3);phase='confirm-original';await B.locator('#confirm').check({timeout:CONTROL});
      assert.ok((await B.evaluate(()=>document.getElementById('confirmation').textContent)).includes(operation));
      const rechecked=await action(A,'recheck','recheck',4,40);assert.deepEqual(rechecked.observed_checks,one.observed_checks);
      admitStep(5);phase='stale-checks';const oldCount=audit.verification_posts;
      const stale=watch(B,'stale-checks','GET','/api/setup/verification',GET,CONTROL);await B.locator('#checks').click({timeout:CONTROL});
      const staleValue=await stale;await recorded(staleValue);await dom(B,staleValue.view,'stale-checks');
      assert.equal(audit.verification_posts,oldCount);assert.equal(await B.locator('#confirm').isChecked(),false);
      const two=await action(B,'checks','checks-two',6,145);assert.equal(two.observed_checks.attempt,2);
      const cancelled=await action(B,'cancel','cancel',7,30);assert.equal(cancelled.state,'cancelled');assert.equal(cancelled.persisted_state,'cancelled');
      assert.equal(cancelled.requires_revalidation,false);assert.deepEqual(cancelled.observed_checks,two.observed_checks);
      assert.ok(serverNow()<=Date.parse(firstView.expires_at));assert.equal(audit.verification_posts,5);
    },300);
    active=false;phase='history';
    await group('history',async()=>{
      await B.reload({waitUntil:'domcontentloaded',timeout:GET});
      await B.locator('#operation').fill(operation,{timeout:CONTROL});
      const response=watch(B,'terminal-reload','GET','/api/setup/verification',GET,CONTROL);
      await B.locator('#read').click({timeout:CONTROL});const actual=await response;
      assert.equal(actual.view.version,lastView.version);assert.equal(actual.view.state,'cancelled');
      assert.deepEqual(actual.view.observed_checks,lastView.observed_checks);evidence.terminal_history=actual.record.response;
      await dom(B,actual.view,'reload');assert.equal(await B.locator('#confirm').isChecked(),false);
      for(const id of ['checks','cancel','recheck'])assert.equal(await B.locator('#'+id).isEnabled(),false);
    });
    phase='back-navigation';
    await group('back',async()=>{
      const reads=['/api/setup','/api/ingress'].map(p=>{
        const seen=B.waitForResponse(r=>normalized(r.url())===p&&r.request().method()==='GET',{timeout:75000});
        const body=seen.then(async response=>{assert.equal(response.status(),200);return response.json();});body.catch(()=>{});return body;
      });
      const navigation=B.waitForURL(url=>url.pathname==='/setup'&&url.hash==='#step-verify',{waitUntil:'domcontentloaded',timeout:GET});
      await B.locator('#back').click({timeout:CONTROL});await navigation;
      await B.locator('.wizard-step[data-step="verify"]').waitFor({state:'visible',timeout:CONTROL});
      const [loaded,runtime]=await timed(CONTROL,()=>Promise.all(reads),'original-setup-Back-read-bodies');
      assert.deepEqual(loaded.state,lastState);assert.deepEqual(runtime.sources,[]);
      assert.equal(await B.locator('.wizard-step:visible').count(),1);const u=new URL(B.url());
      assert.equal(u.search,'?lang=en');assert.equal(u.hash,'#step-verify');
      evidence.back_navigation={path:u.pathname,language:'en',fragment:u.hash,visible_step:'verify'};
    });
    assert.equal(audit.outside,0);assert.equal(audit.forbidden,0);assert.equal(allPending.size,0);
    evidence.outcome='PASS';
  }catch(error){
    evidence.outcome='FAIL';evidence.failure_stage=phase;
    if(allPending.size){unknown=true;unknownErrors.push('pending-write-at-failure');}
    if(changed&&evidence.draft.saved===null){unknown=true;unknownErrors.push('draft-save-readback-unconfirmed');}
    await save(path.join(secret,'failure.json'),{stage:phase,type:['AssertionError','Error','TimeoutError','SyntaxError'].includes(error?.name)?error.name:'Error',
      pending_write_count:allPending.size,response_failures:responseFailures}).catch(()=>{});
  }finally{
    active=false;
    if(changed&&!unknown&&allPending.size===0){try{await group('restore',restoreDraft,30);}catch{unknown=true;unknownErrors.push('draft-restore-unconfirmed');evidence.outcome='FAIL';}}
    evidence.draft.writes_dispatched=audit.draft_puts;
    if(changed)evidence.draft.state='unknown';
    evidence.unknown_write=unknown||allPending.size>0;
    try{if(browser)await group('cleanup',()=>browser.close(),0);}catch{evidence.outcome='FAIL';evidence.failure_stage='browser-cleanup';unknownErrors.push('browser-cleanup-unconfirmed');}
    if(audit.outside||audit.forbidden)evidence.outcome='FAIL';
    await save(path.join(secret,'request-audit.json'),audit);
    await save(path.join(secret,'time-ledger.json'),{group_used_ms:groupUsed,browser_table_seconds:BROWSER_TABLE,
      actual_process_elapsed_ms:performance.now()-processBegan,active_bookkeeping_seconds:activeBook,
      fixed_process_seconds:OBSERVER_SECONDS,scope_admission:false});
    await save(path.join(input.output,'evidence.json'),evidence);
    const summary={schema:'anas.mail-T122-observer-result/v1',case_id:CASE_ID,success:evidence.outcome==='PASS'&&!evidence.unknown_write,
      actual_case_admission:false,request_sha256:input.request.sha256,nonce:handoff.nonce,
      verification_POSTs:audit.verification_posts,draft_PUTs:audit.draft_puts,unknown_write:evidence.unknown_write,
      error_classes:unknownErrors,credential_values_or_hashes_emitted:false};
    await save(path.join(input.output,'result.json'),summary);console.log(JSON.stringify(summary));
    return summary.success?0:1;
  }
}

async function entry(){
  assert.equal(FINAL_INPUTS_FROZEN,true,'T122 candidate is not executable');
  assert.equal(process.argv.length,3);return runActual(process.argv[2]);
}
if(process.argv[1]&&import.meta.url===pathToFileURL(path.resolve(process.argv[1])).href){
  entry().then(code=>{process.exitCode=code;},error=>{
    console.log(JSON.stringify({case_id:CASE_ID,status:'REFUSED_OR_UNKNOWN',error_type:error?.name||'Error'}));process.exitCode=1;
  });
}
