import {chromium, expect} from '@playwright/test';
import {readFileSync, writeFileSync, renameSync, existsSync} from 'node:fs';
import {resolve} from 'node:path';
import {createHash} from 'node:crypto';
import {fileURLToPath} from 'node:url';

const root = process.env.ANAS_BANDWIDTH_EVIDENCE;
if (!root || !resolve(root).includes('anas-gopeed-bandwidth-')) throw Error('new bandwidth scope required');
const ready = JSON.parse(readFileSync(root+'/ready.json','utf8'));
const schema='anas-isolated-ad-recovery/v1', origin='https://127.0.0.1:18445', issuer='https://127.0.0.1:18444/';
if (ready.schema!==schema || ready.phase!=='bandwidth-files' || ready.origin!==origin || ready.issuer!==issuer || !/^[A-Za-z0-9+/]{43}=$/.test(ready.spki)) throw Error('unexpected bandwidth authority');
if(!Array.isArray(ready.files)||ready.files.length!==2||ready.files.some((v,i)=>v.person!==['alice','bob'][i]||v.name!==['bw-http-a.bin','bw-http-b.bin'][i]||typeof v.id!=='string'||!/^[A-Za-z0-9_-]{1,128}$/.test(v.id))||ready.files[0].id===ready.files[1].id)throw Error('unexpected native file tasks');
const filePath=file=>'/fs/tasks/'+encodeURIComponent(file.id)+'/'+encodeURIComponent(file.name);
const result={schema,phase:'bandwidth-complete',passed:false,checks:{},script_sha256:createHash('sha256').update(readFileSync(fileURLToPath(import.meta.url))).digest('hex')};
const publish=(name,value)=>{writeFileSync(root+'/'+name+'.pending',JSON.stringify(value,null,2),{mode:0o600});renameSync(root+'/'+name+'.pending',root+'/'+name+'.json');};
const browser=await chromium.launch({channel:'chrome',headless:true,args:['--ignore-certificate-errors-spki-list='+ready.spki]});
const users=[];
let stage='native-logins';
try {
  for(const [index,person] of ['alice','bob'].entries()) {
    stage='native-login-'+person;
    const context=await browser.newContext({locale:'en-US'});
    await context.route('**/*',route=>[origin,issuer.slice(0,-1)].includes(new URL(route.request().url()).origin)?route.continue():route.abort());
    const page=await context.newPage();page.setDefaultTimeout(45000);page.setDefaultNavigationTimeout(90000);
    await page.goto(origin+'/_anas/seeding',{waitUntil:'domcontentloaded'});
    await expect(page.locator('input[name="user"]')).toBeVisible();
    if(!page.url().startsWith(issuer))throw Error('not native IAM');
    await page.locator('input[name="user"]').fill(person);
    await page.locator('input[name="password"]').fill('Only-Disposable-Fixture-2026!');
    await page.locator('form').filter({has:page.locator('input[name="user"]')}).locator('[type="submit"]').first().click();
    await page.waitForURL(url=>url.origin===origin&&url.pathname==='/_anas/seeding');
    stage='original-task-'+person;
    const own=ready.files[index],other=ready.files[1-index];
    result.task_diagnostics??=[];
    // A test-admin restart changed the engine generation outside the gateway.
    // Its first guarded GET may refuse the stale generation and invalidate it.
    // Retry only that explicit unavailable read, never a mutation or denial.
    let ownTask;
    for(let attempt=0;attempt<2;attempt++) {
      ownTask=await page.evaluate(async id=>{
        const response=await fetch('/api/v1/tasks/'+encodeURIComponent(id));
        if(response.status!==200){await response.body?.cancel();return {status:response.status};}
        const value=await response.json();
        return {status:response.status,code:value.code,id:value.data?.id,state:value.data?.status};
      },own.id);
      result.task_diagnostics.push({person,attempt,status:ownTask.status,code:ownTask.code,id_matches:ownTask.id===own.id,state:ownTask.state});
      if(ownTask.status!==503)break;
      if(attempt===0)await new Promise(r=>setTimeout(r,250));
    }
    if(ownTask.status!==200||ownTask.code!==0||ownTask.id!==own.id||ownTask.state!=='done')throw Error('original own task unavailable');
    stage='foreign-range-'+person;
    const denial=await page.evaluate(async path=>(await fetch(path,{headers:{Range:'bytes=13-1048575'}})).status,filePath(other));
    result.task_diagnostics.at(-1).foreign_status=denial;
    if(![403,404].includes(denial))throw Error('foreign file boundary unconfirmed');
    users.push({context,page,person,name:own.name,path:filePath(own)});
  }
  stage='parallel-file-bodies';
  for(const user of users) {
    await user.page.evaluate(async ({name,path})=>{
      const state={bytes:0,failed:false,ended:0,range:false,statuses:[],streams:[],cancel:new AbortController(),promises:[]};
      window.__bandwidthProbe=state;
      const salt=new Uint8Array(await crypto.subtle.digest('SHA-1',new TextEncoder().encode(name)));
      for(const from of [0,13]) {
        const stream={from,bytes:0,status:0};state.streams.push(stream);
        const promise=(async()=>{
          const headers=from?{Range:'bytes=13-8388607'}:{};
          const response=await fetch(path,{headers,signal:state.cancel.signal,cache:'no-store'});
          state.statuses.push(response.status);
          stream.status=response.status;
          if(response.status!==(from?206:200)||!response.body||(from&&response.headers.get('content-range')!=='bytes 13-8388607/8388608'))throw Error('invalid Range response');
          if(from)state.range=true;
          const reader=response.body.getReader();let offset=from;
          for(;;) {
            const {value,done}=await reader.read();
            if(done){state.ended++;break;}
            for(let i=0;i<value.length;i++) {
              const at=offset+i;
              if(value[i]!==(((at*31+Math.floor(at/997))&255)^salt[at%salt.length]))throw Error('corrupt response body');
            }
            offset+=value.length;state.bytes+=value.length;stream.bytes+=value.length;
          }
        })().catch(()=>{if(!state.cancel.signal.aborted)state.failed=true;});
        state.promises.push(promise);
      }
    },{name:user.name,path:user.path});
  }
  for(const {page} of users)await expect.poll(()=>page.evaluate(()=>{
    const s=window.__bandwidthProbe;return s.bytes>65536&&s.streams.length===2&&s.streams.every(v=>v.bytes>0);
  }),{timeout:30000}).toBe(true);
  await new Promise(r=>setTimeout(r,3000));
  const snapshot=()=>Promise.all(users.map(({page})=>page.evaluate(()=>{
    const s=window.__bandwidthProbe;return {bytes:s.bytes,failed:s.failed,ended:s.ended,range:s.range,streams:s.streams,at:performance.now()};
  })));
  const before=await snapshot();
  if(before.some(v=>v.failed||v.ended||!v.range))throw Error('streams not saturated');
  publish('bandwidth-started',{schema,phase:'bandwidth-running',passed:true});
  stage='overlapping-kernel-window';
  const deadline=Date.now()+120000;
  while(!existsSync(root+'/bandwidth-observed.json')) {
    if(Date.now()>deadline)throw Error('kernel observation missing');
    await new Promise(r=>setTimeout(r,200));
  }
  const observed=JSON.parse(readFileSync(root+'/bandwidth-observed.json','utf8'));
  if(observed.schema!==schema||observed.phase!=='bandwidth-window')throw Error('untrusted checkpoint');
  const after=await snapshot();
  if(after.some(v=>v.failed||v.ended||!v.range))throw Error('body stopped during sample');
  const samples=after.map((v,i)=>({person:users[i].person,bytes:v.bytes-before[i].bytes,seconds:(v.at-before[i].at)/1000,cap:[128*1024,96*1024][i]}));
  for(const v of samples) {
    if(v.seconds<20||v.seconds>90||v.bytes<32768||v.bytes>v.cap*v.seconds*1.08+32768)throw Error('personal response limit');
    v.bytes_per_second=v.bytes/v.seconds;
  }
  const total=samples.reduce((v,x)=>v+x.bytes,0), seconds=Math.max(...samples.map(x=>x.seconds)), cap=192*1024;
  if(total>cap*seconds*1.08+32768||total<cap*seconds*0.70)throw Error('shared response limit or insufficient supply');
  result.windows={users:samples,global:{bytes:total,seconds,cap,bytes_per_second:total/seconds}};
  result.stream_evidence=users.map((u,i)=>({person:u.person,before:before[i].streams,after:after[i].streams}));
  // Each ordinary and Range response supplied verified payload before the
  // shared window. No per-stream fairness or independent quota is assumed.
  for(const v of result.stream_evidence){
    if(v.before.length!==2||v.after.length!==2||v.before.some((x,i)=>x.from!==[0,13][i]||x.status!==[200,206][i]||x.bytes<=0||v.after[i].bytes<x.bytes))throw Error('missing ordinary or Range payload witness');
  }
  result.checks={native_logins:true,two_users:true,foreign_range_denied:true,range_payload:true,personal_limits:true,global_limit:true,kernel_upload_overlap:true};
  result.passed=true;
} catch(error) {
  result.error=stage+': '+(error.name==='TimeoutError'?'timeout':'assertion failed');
  // Only fixed counters/statuses: no response bodies, URLs, cookies or tokens.
  result.stream_diagnostics=[];
  for(const {page,person} of users){
    try{result.stream_diagnostics.push({person,...await page.evaluate(()=>{const s=window.__bandwidthProbe;return s?{bytes:s.bytes,failed:s.failed,ended:s.ended,range:s.range,statuses:s.statuses,streams:s.streams}:{};})});}catch{}
  }
} finally {
  for(const {page,context} of users) {
    try{await page.evaluate(async()=>{const s=window.__bandwidthProbe;if(s){s.cancel.abort();await Promise.all(s.promises);}});}catch{}
    await context.close();
  }
  await browser.close();
  publish('bandwidth-result',result);
}
console.log(JSON.stringify({passed:result.passed,checks:result.checks,windows:result.windows,error:result.error}));
if(!result.passed)process.exitCode=1;
