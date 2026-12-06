// TEST_CASES: PORTAL-T-002, PORTAL-T-003, PORTAL-T-004
// Real portal acceptance on a disposable LLNG release stack. The browser runs in the
// runner container; /out/private/browser.private.json is the private input written by the
// runner, and host-side fixture steps go through the runner control channel
// (fixture-control.mjs). PORTAL_TEST_MODE selects browser (default), faults or boundary.
import fs from 'node:fs';
import path from 'node:path';
import crypto from 'node:crypto';
import {controlFixture} from './fixture-control.mjs';
const {chromium}=await import(process.env.PORTAL_PLAYWRIGHT_MODULE||'@playwright/test');

const root=process.env.PORTAL_E2E_ROOT;
if(root!=='/out'||!process.env.ANAS_TEST_CONTROL_DIR)throw new Error('disposable stack runner required');
const f=JSON.parse(fs.readFileSync(path.join(root,'private/browser.private.json'),'utf8'));
if(!/^pud[0-9a-f]{8}$/.test(f.prefix))throw new Error('owned directory fixture required');
const mode=process.env.PORTAL_TEST_MODE||'browser';
const portalHost=new URL(f.origin).hostname,iamHost=portalHost.replace(/^portal\./,'auth.'),siteDomain=portalHost.replace(/^portal\./,'');
const a=f.anchors,u=alias=>f.prefix+alias;
const secrets=[f.old,f.new,f.wrong];
const report={mode,baseline:f.baseline,stage:'start',checks:[],browser:'',started_at:new Date().toISOString()};
const browser=await chromium.launch({headless:true,args:['--no-sandbox','--no-proxy-server','--host-resolver-rules=MAP *.'+siteDomain+' '+f.entry_ip+',EXCLUDE localhost']});
report.browser=browser.version();
const contexts=[];
function check(ids,name,pass,detail={}){report.checks.push({requirements:ids.map(n=>'PORTAL-R-'+String(n).padStart(3,'0')),name,pass:!!pass,...detail});fs.writeFileSync(path.join(root,'evidence/portal-'+mode+'-progress.json'),JSON.stringify({stage:report.stage,checks:report.checks.length,last:name,pass:!!pass}));if(!pass)throw new Error(name);}
const remoteAction=action=>controlFixture('user-portal-fixture-control',action);
const fault=action=>controlFixture('user-portal-runtime-fault',action);
async function context(locale='en'){const c=await browser.newContext({ignoreHTTPSErrors:true,locale});contexts.push(c);await c.route('**/*',r=>[portalHost,iamHost].includes(new URL(r.request().url()).hostname)?r.continue():r.abort());return c;}
async function api(p,url,body,extra={}){report.last_request=url;return p.evaluate(async x=>{const boot=await fetch('/api/bootstrap',{cache:'no-store'}).then(r=>r.json());const r=await fetch(x.url,{method:x.body===undefined?'GET':'POST',cache:'no-store',headers:x.body===undefined?{}:{'Content-Type':'application/json','X-CSRF-Token':boot.csrf,...x.extra},body:x.body===undefined?undefined:JSON.stringify(x.body)});let data={};try{data=await r.json();}catch{}return {status:r.status,data};},{url,body,extra});}
async function signIn(p,alias,password){const user=p.locator('input[name=user]').first();await user.fill(u(alias),{timeout:45000});await p.locator('input[name=password]').first().fill(password);await p.locator('form').filter({has:user}).locator('[type=submit]').first().click({noWaitAfter:true});}
async function login(c,alias,password=f.old){const p=await c.newPage();await p.goto(f.origin,{waitUntil:'domcontentloaded',timeout:45000});await p.getByRole('link',{name:'Sign in',exact:true}).press('Enter');await signIn(p,alias,password);await p.waitForURL(x=>x.hostname===portalHost&&x.pathname==='/',{timeout:45000,waitUntil:'domcontentloaded'});await p.locator('body[data-page=home]').waitFor({state:'attached'});return p;}
async function reauth(p,alias='operator',password=f.old){await p.evaluate(async()=>{const b=await fetch('/api/bootstrap').then(r=>r.json());const form=document.createElement('form');form.method='post';form.action='/api/reauth';const i=document.createElement('input');i.name='csrf';i.value=b.csrf;form.append(i);document.body.append(form);form.submit();});await p.waitForURL(x=>x.hostname===iamHost,{timeout:45000});await p.locator('input[type=password]').waitFor({state:'visible',timeout:45000});await signIn(p,alias,password);await p.waitForURL(x=>x.hostname===portalHost&&x.pathname==='/',{timeout:45000,waitUntil:'domcontentloaded'});}
const cards=v=>v.groups.flatMap(g=>g.categories.flatMap(c=>c.applications));
async function admin(p,url,body){await reauth(p);return api(p,url,body);}
async function ready(){for(let i=0;i<60;i++){try{const c=await browser.newContext({ignoreHTTPSErrors:true});const p=await c.newPage();const r=await p.goto(f.origin+'/health',{timeout:5000});await c.close();if(r.status()===200)return;}catch{}await new Promise(r=>setTimeout(r,1000));}throw new Error('portal not ready');}
const groupRow=async(p,target,group)=>(await api(p,'/api/groups?target='+target)).data.groups.find(g=>g.group.anchor===group);

async function boundary(){
 report.stage='boundary';const p=await login(await context(),'operator');
 const forged=await p.evaluate(async()=>(await fetch('/oidc/callback?state=forged&code=forged')).status);check([2],'unbound OIDC callback refused',forged===401,{status:forged});
 for(const target of [a.protected,a.scopeb])check([14],'protected or outside member target denied',(await admin(p,'/api/groups/'+a.allowed+'/member',{target,add:true,expected_direct:false})).status===403);
 for(const group of [a.privileged,a.scope])check([15],'privileged ancestry and boundary group denied',(await admin(p,'/api/groups/'+group+'/member',{target:a.scopea,add:true,expected_direct:false})).status===403);
 remoteAction('recreate-editable-group');const reused=await admin(p,'/api/groups/'+a.allowed+'/member',{target:a.scopea,add:true,expected_direct:false});
 check([30],'same name and DN group reuse cannot accept old group reference',reused.status===403&&remoteAction('editable-group-empty').empty,{status:reused.status});
 const observer=await login(await context(),'observer');remoteAction('recreate-observer');check([3,30],'same name and DN reuse does not replace original session',(await api(observer,'/api/me')).status===401);
}

async function faults(){
 report.stage='expired-and-current-state';const op=await login(await context(),'operator');remoteAction('expire-target');await op.waitForTimeout(2000);
 check([20],'directory confirms expired target',(await api(op,'/api/users/'+a.expired)).data.person?.password_expired);
 const recover=await (await context()).newPage();await recover.goto(f.origin,{waitUntil:'domcontentloaded'});let v=await api(recover,'/api/password/recover',{username:u('expired'),old_password:f.old,new_password:f.new,confirm_password:f.new});
 check([20],'expired original password change before SSO succeeds',v.data.directory==='saved'&&(await api(recover,'/api/me')).status===401,{status:v.status});remoteAction('restore-expiry');
 remoteAction('lock-operator');check([7],'locked current actor loses old portal session',(await api(op,'/api/me')).status===401);remoteAction('restore-operator-lock');
 report.stage='rate-limit';const rate=await (await context()).newPage();await rate.goto(f.origin,{waitUntil:'domcontentloaded'});const nobody='rate-'+crypto.randomBytes(4).toString('hex');
 for(let i=0;i<5;i++)check([38,39],'uniform public rejected attempt '+i,(await api(rate,'/api/password/recover',{username:nobody,old_password:f.wrong,new_password:f.new,confirm_password:f.new})).status===409);
 check([38],'sixth account attempt refused',(await api(rate,'/api/password/recover',{username:nobody,old_password:f.wrong,new_password:f.new,confirm_password:f.new})).status===429);
 report.stage='unknown-write';fault('proxy-start');fault('proxy-enable');await ready();const self=await login(await context(),'normal',f.new);fault('proxy-arm');const next='Aa1!'+crypto.randomBytes(24).toString('hex');secrets.push(next);
 v=await api(self,'/api/password/change',{old_password:f.new,new_password:next,confirm_password:next});const wire=fault('proxy-result');check([26],'saved LDAP write with lost reply is unknown exactly once',v.data.directory==='unknown'&&wire.ldap_code===0&&wire.modify_requests===1&&wire.saved_dropped===1,{directory:v.data.directory,wire});
 await self.waitForTimeout(1200);check([26],'no automatic LDAP retry after unknown result',fault('proxy-result').modify_requests===1);fault('proxy-disable');fault('proxy-stop');await ready();const verified=await login(await context(),'normal',next);check([26],'manual verification observes applied password',!!verified);
 report.stage='intent-audit-failure';const operator=await login(await context(),'operator');fault('audit-intent-failure');v=await admin(operator,'/api/groups/'+a.allowed+'/member',{target:a.scopea,add:true,expected_direct:false});
 check([35],'intent persistence failure prevents directory request',v.status===503&&v.data.directory==='not_attempted',{status:v.status});fault('audit-unlink-failure');await ready();const op2=await login(await context(),'operator');check([35],'failed intent leaves direct membership unchanged',!(await groupRow(op2,a.scopea,a.allowed)).direct);
 report.stage='result-audit-failure';fault('audit-arm');v=await admin(op2,'/api/groups/'+a.allowed+'/member',{target:a.scopea,add:true,expected_direct:false});const pendingID=v.data.request_id;
 check([37],'directory success and audit failure remain distinct',v.data.directory==='saved'&&v.data.audit==='unavailable',{status:v.status,directory:v.data.directory,audit:v.data.audit});v=await api(op2,'/api/groups/'+a.allowed+'/member',{target:a.scopea,add:false,expected_direct:true});check([37],'result persistence failure closes subsequent writes',v.status===503&&v.data.directory==='not_attempted',{status:v.status});
 fault('audit-restore');await ready();check([36],'restart invalidates old session',(await api(op2,'/api/me')).status===401);const op3=await login(await context(),'operator');const records=(await api(op3,'/api/audit?limit=100')).data.records;
 check([36],'durable pending intent becomes unknown without replay',records.some(r=>r.id===pendingID&&r.directory==='unknown')&&(await groupRow(op3,a.scopea,a.allowed)).direct);
 await op3.waitForTimeout(1200);check([36],'service restart does not replay pending member write',(await groupRow(op3,a.scopea,a.allowed)).direct);
 report.stage='review-regressions';const alias=remoteAction('recovery-alias');
 check([38,39],'recovery aliases refer to the same actual directory identity',alias.anchor===a.scopeb&&alias.username===u('scopeb')&&alias.upn===u('scopeb')+'@'+f.upn_suffix);
 const publicPage=await (await context()).newPage();await publicPage.goto(f.origin,{waitUntil:'domcontentloaded'});
 const recoverBody=username=>({username,old_password:f.wrong,new_password:f.new,confirm_password:f.new});
 for(let i=0;i<5;i++)check([38,39],'stable identity rejected attempt '+i,(await api(publicPage,'/api/password/recover',recoverBody(alias.username))).status===409);
 const limited=await api(publicPage,'/api/password/recover',recoverBody(alias.upn));const absent=await api(publicPage,'/api/password/recover',recoverBody('review-'+crypto.randomBytes(4).toString('hex')));
 check([39],'identity-limited known alias and absent account have identical public response',limited.status===409&&absent.status===409&&JSON.stringify(limited.data)===JSON.stringify(absent.data));
 check([38],'submitted label still refuses its sixth attempt',(await api(publicPage,'/api/password/recover',recoverBody(alias.username))).status===429);
 const invalid=await api(op3,'/api/groups/'+a.allowed+'/member',{unexpected:true});const audit=(await api(op3,'/api/audit?limit=100')).data.records;
 check([32,34],'invalid member request records the bound actor',invalid.status===400&&audit.some(r=>r.action==='groups.member'&&r.actor===a.operator&&r.directory==='denied'));
}

async function browserMode(){
 report.stage='anonymous-and-login';const anon=await (await context()).newPage();await anon.goto(f.origin,{waitUntil:'domcontentloaded'});
 check([4,40],'anonymous endpoints expose no account or catalog',(await api(anon,'/api/me')).status===401&&(await api(anon,'/api/apps')).status===401&&(await api(anon,'/api/assets/nextcloud/48')).status===401);
 const normalContext=await context();const normal=await login(normalContext,'normal');let me=(await api(normal,'/api/me')).data;
 check([2,3,8,13],'native PKCE binds actual AD identity and default closes delegation',me.person.anchor===a.normal&&me.person.username===u('normal')&&me.actions.length===0&&!me.administration);
 const cookie=(await normalContext.cookies(f.origin)).find(c=>c.name==='__Host-anas_portal');check([4],'session uses host protected HttpOnly Secure Lax cookie',cookie?.secure&&cookie?.httpOnly&&cookie?.sameSite==='Lax'&&cookie?.path==='/');
 const apps=(await api(normal,'/api/apps?lang=en')).data;const list=cards(apps);const names=list.map(x=>x.name);report.normal_apps=names;
 check([1,7],'ordinary user receives only applications its groups allow',names.includes('nextcloud')&&!names.includes('immich')&&apps.groups.every(g=>g.kind==='user'),{names});
 const nc=list.find(x=>x.name==='nextcloud');
 check([1],'name search preserves permission set',cards((await api(normal,'/api/apps?q=Nextcloud')).data).map(x=>x.name).includes('nextcloud')&&cards((await api(normal,'/api/apps?q=Immich')).data).length===0);
 const fallback=(await api(normal,'/api/apps?lang=x-unsupported')).data.language;check([1],'unsupported language falls back to the default catalog language',fallback===apps.language,{fallback});
 const zh=cards((await api(normal,'/api/apps?lang=zh-CN')).data).find(x=>x.name==='nextcloud');check([1],'Chinese catalog keeps the same raw application URL',zh&&zh.url===nc.url&&new URL(nc.url).hostname!==portalHost,{zh:zh&&zh.display_name});
 const sizes=Object.keys(nc.icons||{}).sort();check([4],'authorized icon sizes served',sizes.length>0,{sizes});for(const size of sizes){const code=await normal.evaluate(async p=>(await fetch(p)).status,nc.icons[size].path);check([4],'icon '+size+' readable only after authorization',code===200);}
 check([4,25],'public DTO excludes IAM and LDAP secrets',!JSON.stringify(me).match(/accessToken|access_token|id_token|bind_password|ldap_bind|objectGUID|objectSid|"dn"/));
 check([5,9,40],'write CSRF and arbitrary attributes are refused',(await api(normal,'/api/password/change',{old_password:f.old,new_password:f.new,confirm_password:f.new},{'X-CSRF-Token':'forged'})).status===403&&(await api(normal,'/api/password/change',{mail:'evil@example.net'})).status===400&&(await api(normal,'/api/me',{displayName:'overwrite'})).status===405);
 await normal.goto(f.origin+'/#/account/profile',{waitUntil:'domcontentloaded'});await normal.locator('#language').waitFor({timeout:30000});
 await normal.selectOption('#language','zh-CN');await normal.locator('html[lang=zh-CN]').waitFor({state:'attached',timeout:30000});check([8,10],'account language switches without replacing identity',(await api(normal,'/api/me')).data.person.anchor===a.normal);
 await normal.selectOption('#language','en');await normal.locator('html[lang=en]').waitFor({state:'attached',timeout:30000});await normal.screenshot({path:path.join(root,'evidence/portal-account-en.png'),fullPage:true});

 report.stage='delegated-scope';const op=await login(await context(),'operator');me=(await api(op,'/api/me')).data;check([7,11],'delegated operator receives declared actions',me.actions.includes('password.reset')&&me.actions.includes('users.read')&&!me.administration);
 const users=(await api(op,'/api/users?limit=2')).data;check([11],'filtering precedes pagination and count',users.count===6&&users.users.length===2,{count:users.count});
 check([11],'outside scope detail and search remain closed',(await api(op,'/api/users/'+a.scopeb)).status===403&&(await api(op,'/api/users?q='+u('scopeb'))).data.count===0);
 const target=(await api(op,'/api/users/'+a.scopea)).data.person;const inherited=target.groups.find(g=>g.anchor===a.allowed);check([10,29],'nested membership provides a verifiable source',inherited&&!inherited.direct&&inherited.sources.includes(a.nested));
 const groups=(await api(op,'/api/groups?target='+a.scopea)).data.groups;const allowed=groups.find(g=>g.group.anchor===a.allowed);check([15,29],'inherited and protected groups cannot be removed',allowed&&allowed.inherited&&!allowed.can_remove&&!groups.some(g=>[a.privileged,a.scope].includes(g.group.anchor)&&(g.can_add||g.can_remove)));
 check([14],'protected and outside scope reset refused',(await api(op,'/api/users/'+a.protected+'/reset',{force_change:true})).status===403&&(await api(op,'/api/users/'+a.scopeb+'/reset',{force_change:true})).status===403);
 await op.waitForTimeout(f.recent_window_seconds*1000+1500);let outcome=await api(op,'/api/users/'+a.scopea+'/unlock',{});check([6],'expired signed authentication prevents administration',outcome.status===403&&outcome.data.error==='recent_authentication_required');
 outcome=await admin(op,'/api/groups/'+a.allowed+'/member',{target:a.scopea,add:true,expected_direct:false});check([6,28,31],'one direct member added with separate IAM pending result',outcome.data.directory==='saved'&&outcome.data.iam==='pending'&&outcome.data.external_sessions==='unverified',{status:outcome.status,directory:outcome.data.directory,error:outcome.data.error});
 outcome=await admin(op,'/api/groups/'+a.allowed+'/member',{target:a.scopea,add:true,expected_direct:false});check([30],'stale membership expectation conflicts without overwrite',outcome.status===409&&outcome.data.directory==='conflict');
 outcome=await admin(op,'/api/groups/'+a.allowed+'/member',{target:a.scopea,add:false,expected_direct:true});check([28,29],'removing direct membership retains nested grant',outcome.data.directory==='saved'&&(await api(op,'/api/users/'+a.scopea)).data.person.groups.some(g=>g.anchor===a.allowed&&!g.direct),{status:outcome.status,directory:outcome.data.directory});
 outcome=await admin(op,'/api/groups/'+a.other+'/member',{target:a.scopea,add:true,expected_direct:false});check([17],'directory ACL rejects group outside the group writer grant',outcome.status===409&&outcome.data.directory==='denied',{status:outcome.status,directory:outcome.data.directory});
 check([21],'reset request shape is strict',(await admin(op,'/api/users/'+a.scopea+'/reset',{force_change:true,reason:'retired field'})).status===400);
 outcome=await admin(op,'/api/users/'+a.scopea+'/reset',{force_change:true});const temporary=outcome.data.temporary_password;if(temporary)secrets.push(temporary);
 check([21,22,23],'native atomic reset returns password once and forces change',outcome.data.directory==='saved'&&typeof temporary==='string'&&(await api(op,'/api/users/'+a.scopea)).data.person.must_change_password);
 const auditText=JSON.stringify((await api(op,'/api/audit?limit=100')).data);check([22,25,32,33,34],'scoped audit contains actual outcomes and no credentials',!auditText.includes(temporary)&&(await api(op,'/api/audit?limit=100')).data.records.some(r=>r.action==='password.reset'&&r.rule===f.rule_id&&r.target===a.scopea&&r.phase==='result'&&r.directory==='saved'));
 const recover=await (await context()).newPage();await recover.goto(f.origin,{waitUntil:'domcontentloaded'});const scopeaNext='Aa1!'+crypto.randomBytes(24).toString('hex');secrets.push(scopeaNext);outcome=await api(recover,'/api/password/recover',{username:u('scopea'),old_password:temporary,new_password:scopeaNext,confirm_password:scopeaNext});check([20,23],'forced change completes with original temporary password before SSO',outcome.data.directory==='saved'&&(await api(recover,'/api/me')).status===401,{status:outcome.status,directory:outcome.data.directory,error:outcome.data.error});
 remoteAction('lock-target');const beforeLock=remoteAction('snapshot');check([24],'fixture target actually locked',beforeLock.scopea.lockoutTime!=='0');outcome=await admin(op,'/api/users/'+a.scopea+'/unlock',{});const afterLock=remoteAction('snapshot');
 check([24],'unlock changes only lock state',outcome.data.directory==='saved'&&afterLock.scopea.lockoutTime==='0'&&beforeLock.scopea.pwdLastSet===afterLock.scopea.pwdLastSet&&beforeLock.scopea.userAccountControl===afterLock.scopea.userAccountControl);
 outcome=await api(normal,'/api/password/change',{old_password:f.wrong,new_password:f.new,confirm_password:f.new});check([18],'incorrect old password never becomes reset',outcome.data.directory==='credentials_rejected',{status:outcome.status,directory:outcome.data.directory,error:outcome.data.error});
 outcome=await api(normal,'/api/password/change',{old_password:f.old,new_password:'short',confirm_password:'short'});check([19],'actual directory rejects weak password',outcome.data.directory==='password_policy_rejected',{status:outcome.status,directory:outcome.data.directory,error:outcome.data.error});
 outcome=await api(normal,'/api/password/change',{old_password:f.old,new_password:f.new,confirm_password:f.new});check([18,27],'self change persists and invalidates portal session',outcome.data.directory==='saved'&&outcome.data.reauthenticate&&(await api(normal,'/api/me')).status===401);
 const normal2=await login(await context(),'normal',f.new);check([18],'new password actually authenticates',!!normal2);
 const first=await (await context()).newPage();await first.goto(f.origin,{waitUntil:'domcontentloaded'});outcome=await api(first,'/api/password/recover',{username:u('first'),old_password:f.old,new_password:f.new,confirm_password:f.new});check([20],'first password change creates no normal session',outcome.data.directory==='saved'&&(await api(first,'/api/me')).status===401);
 const fail1=await api(first,'/api/password/recover',{username:'absent-'+crypto.randomBytes(4).toString('hex'),old_password:f.wrong,new_password:f.new,confirm_password:f.new});const fail2=await api(first,'/api/password/recover',{username:u('protected'),old_password:f.wrong,new_password:f.new,confirm_password:f.new});
 check([39],'public failure shape hides account existence',fail1.status===fail2.status&&JSON.stringify(fail1.data)===JSON.stringify(fail2.data));
 report.stage='live-revocation';const observer=await login(await context(),'observer');remoteAction('remove-app');const after=cards((await api(observer,'/api/apps')).data).map(x=>x.name);
 check([7],'current AD removal denies old IAM claims',!after.includes('nextcloud')&&(await api(observer,'/api/assets/nextcloud/48')).status===404,{after});remoteAction('restore-app');
 remoteAction('rename-observer');me=(await api(observer,'/api/me')).data;check([3,8],'rename preserves anchor and returns real directory fields',me.person.anchor===a.observer&&me.person.username===u('renamed')&&me.person.display_name==='Renamed fixture');
 remoteAction('disable-observer');check([7],'disabled current person loses existing portal session',(await api(observer,'/api/me')).status===401);remoteAction('restore-observer');
 remoteAction('remove-operator');check([7],'old page cannot retain removed delegation',(await api(op,'/api/me')).data.actions.length===0&&(await api(op,'/api/users/'+a.scopea+'/reset',{force_change:true})).status===403);remoteAction('restore-operator');
 check([33],'ordinary account audit is limited to itself',(await api(normal2,'/api/audit')).data.records.every(r=>r.target===a.normal));
 report.stage='joint-logout';await normal2.getByRole('button',{name:'Sign out',exact:true}).click();await normal2.locator('#logout-feedback').waitFor({timeout:120000});
 await normal2.locator('.logout-results li').filter({hasText:'Single sign-on'}).locator('[data-status=signed_out]').waitFor({state:'attached',timeout:120000});report.logout_results=await normal2.locator('.logout-results li').allTextContents();
 check([41],'logout clears local portal session',(await api(normal2,'/api/me')).status===401);
 await normal2.goto(f.origin+'/login',{waitUntil:'domcontentloaded',timeout:120000});await normal2.locator('input[type=password]').waitFor({state:'visible',timeout:45000});check([41],'the same IAM browser cookie no longer signs in silently',new URL(normal2.url()).hostname===iamHost);
}

try{
 if(mode==='boundary')await boundary();else if(mode==='faults')await faults();else await browserMode();
 report.stage='complete';
}catch(error){report.error=secrets.reduce((t,s)=>s?t.replaceAll(s,'[secret]'):t,error.message.split('\n')[0]);}
finally{
 for(const c of contexts)await c.close();await browser.close();
 report.finished_at=new Date().toISOString();const json=JSON.stringify(report,null,2);for(const s of secrets)if(s&&json.includes(s))throw new Error('secret in portal report');
 fs.writeFileSync(path.join(root,'evidence/portal-'+mode+'.json'),json+'\n');
 console.log(JSON.stringify({mode,stage:report.stage,passed:report.checks.filter(c=>c.pass).length,failed:report.checks.filter(c=>!c.pass).map(c=>c.name),error:report.error}));
 if(report.stage!=='complete')process.exitCode=1;
}
