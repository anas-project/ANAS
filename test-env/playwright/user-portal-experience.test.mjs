// TEST_CASES: PORTALUX-T-003
// Production portal UI with isolated mock APIs: languages, themes, account
// preferences, pinned applications, quick search and page structure.
import {after, before, test} from 'node:test';
import {readFile} from 'node:fs/promises';
import vm from 'node:vm';
import {chromium, expect} from '@playwright/test';

let browser;
before(async()=>{browser=await chromium.launch({headless:true,...(process.env.PLAYWRIGHT_CHROMIUM_EXECUTABLE_PATH?{executablePath:process.env.PLAYWRIGHT_CHROMIUM_EXECUTABLE_PATH}:{})});});
after(async()=>{await browser?.close();});
const origin='https://portal.example.test';
const directory=new URL('../../modules/user_portal/portal/ui/',import.meta.url);
const app=(name,kind='user')=>({name,display_name:name.toUpperCase(),summary:name+' summary',description:name+' description',url:'https://'+name+'.example.test/start?x=1#frag',documentation_url:'https://docs.example.test/'+name,categories:['files'],icons:{}});
const groups=[{kind:'user',id:'user',display_name:'User applications',categories:[{id:'files',display_name:'Files',applications:['alpha','beta','gamma'].map(n=>app(n))}]},{kind:'admin',id:'admin',display_name:'Administration',categories:[{id:'identity',display_name:'Identity',applications:[app('console','admin')]}]}];

async function portal({admin=false,authenticated=true,scheme='light',preferences={language:'',theme:'system',show_categories:true,pinned:[]},width=1280,height=900,storage,stale=false,passkey=false,applications=groups}={}) {
  const context=await browser.newContext({colorScheme:scheme,viewport:{width,height}}),page=await context.newPage();
  const saved=[],reauth=[],writes=[];let prefs={...preferences},fresh=!stale;
  const person={anchor:'actor',username:'alice',display_name:'Alice Wang',email:'alice@example.test',groups:[],password_state_known:true};
  const me=()=>({person,csrf:'csrf',actions:admin?['users.read','user.create','password.reset','account.unlock','profile.update']:[],administration:admin,profile_editable:true,profile_version:'v1',mail_domain:'example.test',preferences:prefs,passkey_authenticated:passkey});
  await context.route('**/*',async route=>{
    const r=route.request(),u=new URL(r.url()),p=u.pathname,json=(d,s=200)=>route.fulfill({status:s,contentType:'application/json',body:JSON.stringify(d)});
    if(p==='/')return route.fulfill({contentType:'text/html',body:await readFile(new URL('index.html',directory),'utf8')});
    if(p.startsWith('/static/'))return route.fulfill({contentType:p.endsWith('.js')?'text/javascript':p.endsWith('.svg')?'image/svg+xml':'text/css',body:await readFile(new URL(p.slice(8),directory),'utf8')});
    if(p==='/login'&&u.searchParams.get('check')==='1')return route.fulfill({contentType:'text/html',body:'<script>parent.postMessage('+JSON.stringify({protocol:'anas.iam-check/v1',nonce:u.searchParams.get('frame'),status:'required'})+','+JSON.stringify(origin)+');</script>'});
    if(p==='/api/bootstrap')return json({language:u.searchParams.get('lang')||'en',authenticated,csrf:'csrf'});
    if(p==='/api/me')return authenticated?json(me()):json({error:'authentication_required'},401);
    if(p==='/api/apps')return json({groups:applications});
    if(p==='/api/me/preferences'){const body=r.postDataJSON();saved.push(body);prefs=body;return json({preferences:body});}
    if(p==='/api/users'&&r.method()==='POST')return json({directory:'saved',audit:'saved',request_id:'cid',target:'new-anchor',temporary_password:'Temp-Fixture-Only1!'});
    if(p==='/api/users')return json({users:[{...person,anchor:'bob',username:'bob',display_name:'Bob Lee'}],count:1});
    if(p==='/api/users/bob')return json({person:{...person,anchor:'bob',username:'bob',display_name:'Bob Lee'},actions:['profile.update','password.reset','account.unlock'],profile_version:'v1',requires_domain:false,administration:true});
    if(p==='/api/groups')return json({groups:[]});
    if(p==='/api/audit')return json({records:[]});
    if(p==='/api/me/profile')return json({directory:'saved',iam:'pending',external_sessions:'unverified',audit:'saved',request_id:'rid'});
    if(p==='/api/reauth/password'){const body=r.postDataJSON();reauth.push({csrf:r.headers()['x-csrf-token'],body});if(body.password!=='right-pass')return json({error:'authentication_rejected'},403);fresh=true;return json({recent_authentication:true});}
    if(p==='/api/administration/execute'&&!fresh)return json({error:'recent_authentication_required'},403);
    if(p==='/api/administration/execute'){writes.push(r.postDataJSON());return json({directory:'saved',audit:'saved',request_id:'rid',temporary_password:'Reset-Fixture-Only2!'});}
    return route.abort();
  });
  if(storage)await context.addInitScript(values=>{for(const [k,v] of Object.entries(values))localStorage.setItem(k,v);},storage);
  return {context,page,saved,reauth,writes};
}
const background=page=>page.evaluate(()=>getComputedStyle(document.body).backgroundColor);
const ready=async(page,name)=>{
  if(name==='login')await page.waitForLoadState('networkidle');
  await expect(page.locator('body[data-page='+name+']')).toHaveCount(1);
};

// TEST_CASES: PORTALUX-T-001
test('every interface key exists in all eight languages and every referenced key is defined',async()=>{
  const sandbox={window:{}};vm.runInNewContext(await readFile(new URL('i18n.js',directory),'utf8'),sandbox);
  const {languages,words}=sandbox.window.ANAS_I18N;
  if(JSON.stringify(languages.map(l=>l.code))!==JSON.stringify(['zh-CN','zh-TW','en','ja','ko','fr','de','es']))throw Error('language list changed');
  const keys=Object.keys(words.en);
  for(const {code} of languages)for(const key of keys)if(typeof words[code][key]!=='string'||!words[code][key].trim())throw Error(code+' lacks '+key);
  for(const {code} of languages)if(Object.keys(words[code]).length!==keys.length)throw Error(code+' has extra keys');
  const source=await readFile(new URL('app.js',directory),'utf8');
  for(const [,key] of source.matchAll(/\bt\('([A-Za-z_.]+)'/g))if(!(key in words.en))throw Error('undefined key '+key);
});

test('system theme follows the operating system live and fixed themes ignore it',async()=>{
  const {context,page}=await portal({authenticated:false,scheme:'dark'});
  try{
    await page.goto(origin);await ready(page,'login');
    if(await page.evaluate(()=>document.documentElement.dataset.theme)!=='system')throw Error('default theme');
    const dark=await background(page);await page.emulateMedia({colorScheme:'light'});
    await expect.poll(()=>background(page)).not.toBe(dark);
    await page.getByRole('button',{name:/^Theme: /}).click();await page.getByRole('button',{name:/^Theme: /}).click();
    if(await page.evaluate(()=>document.documentElement.dataset.theme)!=='dark')throw Error('theme did not cycle to dark');
    const fixed=await background(page);await page.emulateMedia({colorScheme:'light'});
    if(await background(page)!==fixed)throw Error('fixed dark followed the system');
  }finally{await context.close();}
});

test('anonymous pages apply the cached theme before first paint and recovery uses it',async()=>{
  const {context,page}=await portal({authenticated:false,scheme:'light',storage:{'anas.portal.theme':'dark'}});
  try{
    await page.addInitScript(()=>document.addEventListener('DOMContentLoaded',()=>{window.__firstTheme=document.documentElement.dataset.theme;window.__firstBackground=getComputedStyle(document.documentElement).backgroundColor;}));
    await page.goto(origin+'/#/recover');await ready(page,'recover');
    if(await page.evaluate(()=>window.__firstTheme)!=='dark')throw Error('cached theme applied late');
    if(await page.evaluate(()=>window.__firstBackground)!=='rgb(14, 23, 36)')throw Error('first paint was not dark');
  }finally{await context.close();}
});

test('account preference wins after sign-in and is cached for this browser',async()=>{
  const {context,page}=await portal({storage:{'anas.portal.theme':'light','anas.portal.language':'en'},preferences:{language:'ja',theme:'dark',show_categories:false,pinned:[]}});
  try{
    await page.goto(origin);await ready(page,'home');
    if(await page.evaluate(()=>document.documentElement.dataset.theme)!=='dark')throw Error('account theme ignored');
    await expect(page.locator('#language')).toHaveValue('ja');await expect(page.locator('html')).toHaveAttribute('lang','ja');
    await expect(page.getByLabel('カテゴリを表示',{exact:true})).not.toBeChecked();
    if(JSON.stringify(await page.evaluate(()=>[localStorage.getItem('anas.portal.theme'),localStorage.getItem('anas.portal.language')]))!=='["dark","ja"]')throw Error('browser cache not updated');
  }finally{await context.close();}
});

test('preferences are saved to the account with the whole whitelisted object',async()=>{
  const {context,page,saved}=await portal();
  try{
    await page.goto(origin+'/#/account/profile');await ready(page,'account-profile');
    await page.getByRole('radio',{name:'Dark',exact:true}).check();
    await expect.poll(()=>saved.length).toBe(1);
    if(JSON.stringify(Object.keys(saved[0]).sort())!=='["language","pinned","show_categories","theme"]'||saved[0].theme!=='dark')throw Error('unexpected preference body '+JSON.stringify(saved[0]));
    await page.getByLabel('Language',{exact:true}).last().selectOption('de');
    await expect.poll(()=>saved.at(-1)?.language).toBe('de');
    await expect(page.locator('html')).toHaveAttribute('lang','de');
  }finally{await context.close();}
});

test('both themes keep body and secondary text at 4.5:1 or better',async()=>{
  for(const theme of ['light','dark']){
    const {context,page}=await portal({preferences:{language:'',theme,show_categories:true,pinned:['alpha']}});
    try{
      await page.goto(origin);await ready(page,'home');
      const ratios=await page.evaluate(()=>{
        const css=getComputedStyle(document.documentElement),rgb=v=>{const n=document.createElement('i');n.style.color=v;document.body.append(n);const c=getComputedStyle(n).color.match(/\d+/g).map(Number);n.remove();return c;};
        const lum=c=>{const [r,g,b]=c.map(x=>{x/=255;return x<=.03928?x/12.92:((x+.055)/1.055)**2.4;});return .2126*r+.7152*g+.0722*b;};
        const ratio=(a,b)=>{const [x,y]=[lum(rgb(css.getPropertyValue(a))),lum(rgb(css.getPropertyValue(b)))].sort((p,q)=>q-p);return (x+.05)/(y+.05);};
        return [ratio('--text','--bg'),ratio('--text-2','--surface'),ratio('--text-3','--bg'),ratio('--text-3','--surface'),ratio('--accent-text','--accent-soft'),ratio('--on-primary','--primary'),ratio('--warn','--warn-bg'),ratio('--danger','--danger-bg'),ratio('--ok','--ok-bg')];
      });
      if(ratios.some(r=>r<4.5))throw Error(theme+' contrast '+ratios.map(r=>r.toFixed(2)).join(','));
    }finally{await context.close();}
  }
});

test('applications can be pinned, reordered by keyboard buttons and by drag, and unpinned',async()=>{
  const {context,page,saved}=await portal();
  try{
    await page.goto(origin);await ready(page,'home');
    for(const name of ['ALPHA','BETA','GAMMA'])await page.getByRole('button',{name:'Pin: '+name,exact:true}).click();
    await expect.poll(()=>JSON.stringify(saved.at(-1)?.pinned)).toBe('["alpha","beta","gamma"]');
    await page.getByRole('button',{name:'Edit',exact:true}).click();
    await page.getByRole('button',{name:'Move later: ALPHA',exact:true}).click();
    await expect.poll(()=>JSON.stringify(saved.at(-1).pinned)).toBe('["beta","alpha","gamma"]');
    await page.getByRole('button',{name:'Done',exact:true}).click();
    await page.locator('.pin-tile').nth(2).dragTo(page.locator('.pin-tile').nth(0));
    await expect.poll(()=>JSON.stringify(saved.at(-1).pinned)).toBe('["gamma","beta","alpha"]');
    await page.getByRole('button',{name:'Unpin: BETA',exact:true}).first().click();
    await expect.poll(()=>JSON.stringify(saved.at(-1).pinned)).toBe('["gamma","alpha"]');
    await expect(page.locator('.pin-tile')).toHaveCount(2);
  }finally{await context.close();}
});

test('quick search opens with the keyboard, selects applications and pages, and Esc leaves the page unchanged',async()=>{
  const {context,page}=await portal();
  try{
    await page.goto(origin);await ready(page,'home');
    await page.evaluate(()=>{window.__opened=[];window.open=(url,...rest)=>{window.__opened.push([url,...rest]);return null;};});
    await page.keyboard.press('Control+k');
    const dialog=page.getByRole('dialog',{name:'Quick search'});await expect(dialog).toBeVisible();
    await page.keyboard.type('gam');await page.keyboard.press('Enter');
    await expect(dialog).toHaveCount(0);
    const opened=await page.evaluate(()=>window.__opened);
    if(opened.length!==1||opened[0][0]!=='https://gamma.example.test/start?x=1#frag'||opened[0][1]!=='_blank')throw Error('application not opened as declared '+JSON.stringify(opened));
    await page.keyboard.press('Meta+k');await page.keyboard.type('change password');
    await expect(page.getByRole('option',{name:'Change password'})).toBeVisible();
    await page.keyboard.press('Escape');await expect(page.getByRole('dialog')).toHaveCount(0);
    if(new URL(page.url()).hash!=='')throw Error('Esc changed the page');
    await page.keyboard.press('Control+k');await page.keyboard.type('Change password');await page.keyboard.press('ArrowDown');await page.keyboard.press('ArrowUp');await page.keyboard.press('Enter');
    await ready(page,'account-security');
  }finally{await context.close();}
});

test('people appear in quick search only for users who can query people',async()=>{
  for(const admin of [false,true]){
    const {context,page}=await portal({admin});
    try{
      await page.goto(origin);await ready(page,'home');
      await page.keyboard.press('Control+k');await page.keyboard.type('bob');
      if(admin){await expect(page.getByRole('option',{name:/Bob Lee/})).toBeVisible();await page.keyboard.press('Enter');await ready(page,'admin-user');}
      else{await page.waitForTimeout(500);await expect(page.locator('.palette-group',{hasText:'People'})).toHaveCount(0);await expect(page.getByRole('option',{name:/Bob Lee/})).toHaveCount(0);}
    }finally{await context.close();}
  }
});

test('every page has its own address that survives reload, back and forward; unknown addresses go home',async()=>{
  const {context,page}=await portal({admin:true});
  try{
    await page.goto(origin+'/#/account/security');await ready(page,'account-security');
    await page.reload();await ready(page,'account-security');
    await page.goto(origin+'/#/admin/users/bob');await ready(page,'admin-user');
    await page.goBack();await ready(page,'account-security');
    await page.goForward();await ready(page,'admin-user');
    await page.goto(origin+'/#/does/not/exist');await ready(page,'home');
    if(new URL(page.url()).hash!=='#/apps')throw Error('unknown route not replaced');
  }finally{await context.close();}
});

test('manage mode is offered only with personnel rights and its sidebar lists no applications',async()=>{
  for(const admin of [false,true]){
    const {context,page}=await portal({admin});
    try{
      await page.goto(origin);await ready(page,'home');
      await expect(page.getByRole('link',{name:'Manage',exact:true})).toHaveCount(admin?1:0);
      await page.goto(origin+'/#/admin/users');
      if(!admin){await ready(page,'home');continue;}
      await ready(page,'admin-users');
      await expect(page.locator('.admin-sidebar').getByRole('link',{name:/CONSOLE/})).toHaveCount(0);
      if(await page.locator('.admin-sidebar a[target=_blank]').count())throw Error('manage sidebar lists an external application');
    }finally{await context.close();}
  }
});

test('the whole card opens the declared entry and the info button opens page-internal details',async()=>{
  const {context,page}=await portal();
  try{
    await page.goto(origin);await ready(page,'home');
    const card=page.locator('.app-card').first(),main=card.locator('a.app-main');
    await expect(main).toHaveAttribute('href','https://alpha.example.test/start?x=1#frag');await expect(main).toHaveAttribute('target','_blank');
    await expect(main).toHaveAttribute('rel','noopener noreferrer');
    if(await card.locator('details').count())throw Error('card still expands details inline');
    await card.getByRole('button',{name:'About ALPHA',exact:true}).click();
    const info=page.getByRole('dialog',{name:'ALPHA'});await expect(info).toBeVisible();
    await expect(info).toContainText('alpha description');await expect(info).toContainText('Files');
    await expect(info.getByRole('link',{name:'Documentation',exact:true})).toHaveAttribute('href','https://docs.example.test/alpha');
    await expect(info.getByRole('link',{name:'Open',exact:true})).toHaveAttribute('href','https://alpha.example.test/start?x=1#frag');
    if(await card.locator('a.app-main a').count())throw Error('documentation nested in the entry link');
    await page.keyboard.press('Escape');await expect(page.getByRole('dialog')).toHaveCount(0);
    await card.getByRole('button',{name:'About ALPHA',exact:true}).click();await expect(info).toBeVisible();
    await page.mouse.click(5,5);await expect(page.getByRole('dialog')).toHaveCount(0);
  }finally{await context.close();}
});

test('write results show only the confirmed operation outcome',async()=>{
  const {context,page}=await portal();
  try{
    await page.goto(origin+'/#/account/profile');await ready(page,'account-profile');
    await page.getByRole('button',{name:'Save',exact:true}).click();
    await expect(page.locator('.form-result')).toContainText('Saved.');
    await expect(page.locator('.form-result .steps')).toHaveCount(0);
    await expect(page.locator('.form-result')).not.toContainText('IAM');
    await expect(page.locator('.form-result')).not.toContainText('Application sessions');
  }finally{await context.close();}
});

test('reset and unlock live in the danger zone and still require page confirmation',async()=>{
  const {context,page}=await portal({admin:true});
  try{
    await page.goto(origin+'/#/admin/users/bob');await ready(page,'admin-user');
    const zone=page.locator('section.danger-zone');
    await expect(zone.getByRole('heading',{name:'Danger zone'})).toBeVisible();
    await expect(zone.getByRole('button',{name:'Reset password',exact:true})).toBeVisible();
    await expect(zone.getByRole('button',{name:'Unlock account',exact:true})).toBeVisible();
    await zone.getByRole('button',{name:'Reset password',exact:true}).click();
    const dialog=page.getByRole('dialog');await expect(dialog).toContainText('Reset password');
    await dialog.getByRole('button',{name:'Cancel',exact:true}).click();await expect(page.getByRole('dialog')).toHaveCount(0);
  }finally{await context.close();}
});

test('pages fit narrow screens and mobile navigation sits at the bottom',async()=>{
  for(const language of ['zh-CN','en','de','ja']){
    const {context,page}=await portal({admin:true,width:390,height:844,preferences:{language,theme:'system',show_categories:true,pinned:['alpha']}});
    try{
      for(const width of [320,390,768]){
        await page.setViewportSize({width,height:844});
        for(const [hash,name] of [['#/apps','home'],['#/account/profile','account-profile'],['#/account/security','account-security'],['#/account/groups','account-groups'],['#/account/log','account-log'],['#/admin/users/new','admin-new-user'],['#/admin/users','admin-users'],['#/admin/users/bob','admin-user']]){
          await page.goto(origin+'/'+hash);await ready(page,name);
          if(await page.evaluate(()=>document.documentElement.scrollWidth>innerWidth))throw Error(language+' '+width+' '+hash+' scrolls horizontally: '+await page.evaluate(()=>[...document.querySelectorAll('body *')].filter(e=>e.getBoundingClientRect().right>innerWidth+1).map(e=>e.className||e.tagName).join(', ')));
          const nav=await page.locator('.bottom-nav').boundingBox();
          if(width<=720&&(!nav||Math.abs(nav.y+nav.height-844)>1))throw Error('bottom navigation not at the bottom on '+hash);
        }
      }
    }finally{await context.close();}
  }
});

async function captureClipboard(page){await page.evaluate(()=>{window.__copied=[];navigator.clipboard.writeText=async text=>{window.__copied.push(text);};});}
test('new user result copies the password and all details, and details open in a new tab',async()=>{
  const {context,page}=await portal({admin:true});
  try{
    await page.goto(origin+'/#/admin/users/new');await ready(page,'admin-new-user');await captureClipboard(page);
    const form=page.locator('form').filter({has:page.locator('input[name=username]')});
    await form.getByLabel('Username',{exact:true}).fill('new.person');await form.getByLabel('Display name',{exact:true}).fill('New Person');
    await form.getByRole('button',{name:'New user',exact:true}).click();await page.getByRole('dialog').getByRole('button',{name:'Confirm operation',exact:true}).click();
    const result=form.locator('.form-result');
    await result.getByRole('button',{name:'Copy password',exact:true}).click();
    await expect(result.getByRole('button',{name:'Copied',exact:true})).toBeVisible();
    await expect(result).toContainText('Before the first sign-in, open the password change address');
    await result.getByRole('button',{name:'Copy all details',exact:true}).click();
    const copied=await page.evaluate(()=>window.__copied);
    if(copied[0]!=='Temp-Fixture-Only1!')throw Error('password copy '+copied[0]);
    for(const part of ['Username: new.person','Display name: New Person','Email: new.person@example.test','Temporary password: Temp-Fixture-Only1!','Sign-in address: '+origin+'/','Password change address: '+origin+'/#/recover','Before the first sign-in'])
      if(!copied[1].includes(part))throw Error('copy-all lacks '+part+'\n'+copied[1]);
    const details=result.getByRole('link',{name:'Details (opens in a new tab)',exact:true});
    await expect(details).toHaveAttribute('target','_blank');await expect(details).toHaveAttribute('href','/#/admin/users/new-anchor');
    const [opened]=await Promise.all([context.waitForEvent('page'),details.click()]);
    await opened.waitForLoadState('domcontentloaded');
    if(!opened.url().endsWith('#/admin/users/new-anchor'))throw Error('details did not open in a new page');
    await expect(result.locator('input[readonly]')).toHaveValue('Temp-Fixture-Only1!');
  }finally{await context.close();}
});

test('reset result copies the password and all details with the first sign-in instruction',async()=>{
  const {context,page}=await portal({admin:true});
  try{
    await page.goto(origin+'/#/admin/users/bob');await ready(page,'admin-user');await captureClipboard(page);
    const zone=page.locator('section.danger-zone');
    await zone.getByRole('button',{name:'Reset password',exact:true}).click();await page.getByRole('dialog').getByRole('button',{name:'Confirm operation',exact:true}).click();
    const result=zone.locator('.form-result');
    await expect(result.locator('input[readonly]')).toHaveValue('Reset-Fixture-Only2!');
    await expect(result).toContainText('Before the first sign-in, open the password change address');
    await result.getByRole('button',{name:'Copy password',exact:true}).click();await result.getByRole('button',{name:'Copy all details',exact:true}).click();
    const copied=await page.evaluate(()=>window.__copied);
    if(copied[0]!=='Reset-Fixture-Only2!'||!copied[1].includes('Username: bob')||!copied[1].includes('Password change address: '+origin+'/#/recover'))throw Error('reset copy '+JSON.stringify(copied));
    await zone.getByLabel('Require password change at next sign-in',{exact:true}).uncheck();
    await zone.getByRole('button',{name:'Reset password',exact:true}).click();await page.getByRole('dialog').getByRole('button',{name:'Confirm operation',exact:true}).click();
    await expect(result).not.toContainText('Before the first sign-in');
    await result.getByRole('button',{name:'Copy all details',exact:true}).click();
    if((await page.evaluate(()=>window.__copied)).at(-1).includes('#/recover'))throw Error('change address copied without a required change');
  }finally{await context.close();}
});

test('an expired recent authentication opens a password dialog and retries the operation once',async()=>{
  const {context,page,reauth,writes}=await portal({admin:true,stale:true});
  try{
    await page.goto(origin+'/#/admin/users/bob');await ready(page,'admin-user');
    const zone=page.locator('section.danger-zone');
    const unlock=async()=>{await zone.getByRole('button',{name:'Unlock account',exact:true}).click();await page.getByRole('dialog').getByRole('button',{name:'Confirm operation',exact:true}).click();};
    await unlock();
    let dialog=page.getByRole('dialog',{name:'Confirm your identity'});await expect(dialog).toBeVisible();await expect(dialog).toContainText('alice');
    await dialog.getByRole('button',{name:'Cancel',exact:true}).click();await expect(dialog).toHaveCount(0);
    if(writes.length||reauth.length)throw Error('cancel performed a write');
    await unlock();await expect(dialog).toBeVisible();
    await dialog.getByLabel('Current password',{exact:true}).fill('wrong-pass');await dialog.getByRole('button',{name:'Confirm operation',exact:true}).click();
    await expect(dialog.getByRole('alert')).toBeVisible();await expect(dialog).toBeVisible();
    if(writes.length)throw Error('a rejected password retried the write');
    await dialog.getByLabel('Current password',{exact:true}).fill('right-pass');await dialog.getByRole('button',{name:'Confirm operation',exact:true}).click();
    await expect(page.getByRole('dialog')).toHaveCount(0);
    await expect.poll(()=>writes.length).toBe(1);
    if(reauth.length!==2||reauth.some(x=>x.csrf!=='csrf'||Object.keys(x.body).join()!=='password'))throw Error('reauth requests '+JSON.stringify(reauth.map(x=>x.csrf)));
    await expect(zone.locator('.form-result')).toContainText('Saved.');
  }finally{await context.close();}
});

// TEST_CASES: PORTALUX-T-003
test('Passkey sessions use native recent authentication without replaying a pending write',async()=>{
  const {context,page,reauth,writes}=await portal({admin:true,stale:true,passkey:true,scheme:'dark'});
  try{
    await page.goto(origin+'/#/admin/users/bob');await ready(page,'admin-user');
    const unlock=async()=>{await page.locator('section.danger-zone').getByRole('button',{name:'Unlock account',exact:true}).click();await page.getByRole('dialog').getByRole('button',{name:'Confirm operation',exact:true}).click();};
    await unlock();
    const dialog=page.getByRole('dialog',{name:'Confirm your identity'});
    await expect(dialog).toContainText('submit the operation again');
    await expect(dialog.locator('input[type=password]')).toHaveCount(0);
    await dialog.getByRole('button',{name:'Cancel',exact:true}).click();
    if(writes.length||reauth.length)throw Error('cancel performed authentication or write');
    let handoff;
    await page.route('**/api/reauth?theme=dark&lang=en',route=>{handoff=route.request();return route.fulfill({contentType:'text/html',body:'native authentication'});});
    await unlock();await dialog.getByRole('button',{name:'Verify with passkey',exact:true}).click();
    await expect(page).toHaveURL(origin+'/api/reauth?theme=dark&lang=en');
    if(handoff.method()!=='POST'||handoff.postData()!=='csrf=csrf'||writes.length||reauth.length)throw Error('native authentication lost CSRF or replayed a write');
  }finally{await context.close();}
});

// TEST_CASES: APPTHEME-T-007
test('sign-in passes the current resolved color mode to the native IAM page',async()=>{
 for(const [stored,scheme,want] of [['system','dark','dark'],['system','light','default'],['dark','light','dark'],['light','dark','default']]){
  const {context,page}=await portal({authenticated:false,scheme,storage:{'anas.portal.theme':stored}});
  try{
   await page.goto(origin);await ready(page,'login');
   await page.route('**/login?theme=*',route=>route.fulfill({contentType:'text/html',body:'native login handoff'}));
   await page.getByRole('link',{name:'Sign in',exact:true}).click();
   await expect(page).toHaveURL(origin+'/login?theme='+want+'&lang=en');
  }finally{await context.close();}
 }
});

test('password success removes unobserved status rows and keeps a sign-in action',async()=>{
 const {context,page}=await portal({authenticated:false});
 try{
  await page.route('**/api/password/recover*',route=>route.fulfill({contentType:'application/json',body:JSON.stringify({directory:'saved',iam:'pending',external_sessions:'unverified',audit:'saved',reauthenticate:true})}));
  await page.goto(origin+'/#/recover');await ready(page,'recover');
  await page.locator('[name=username]').fill('alice');await page.locator('[name=old_password]').fill('Old-test-123!');await page.locator('[name=new_password]').fill('New-test-456!');await page.locator('[name=confirm_password]').fill('New-test-456!');
  await page.locator('form button[type=submit]').click();
  await expect(page.locator('.form-result')).toContainText('Password changed.');
  await expect(page.locator('.form-result .steps')).toHaveCount(0);
  await expect(page.locator('.form-result')).not.toContainText('IAM');
  await expect(page.locator('.form-result a')).toHaveAttribute('href','/login');
 }finally{await context.close();}
});

// Regression: corner controls used to reserve most of a narrow card's text width.
test('application names, full summaries and details remain readable across screen sizes',async()=>{
  const applications=[{...groups[0],categories:[{...groups[0].categories[0],applications:[
    {...app('nextcloud'),display_name:'Nextcloud',summary:'文件共享与协作。完整介绍应换行显示，不因窄屏被截断。'.repeat(4),description:'详细使用说明。'.repeat(100)},
    {...app('mail'),display_name:'ANAS 邮件',summary:'管理邮箱和邮件地址'},
    {...app('credentials'),display_name:'AdministrationWithAnUnusuallyLongName',summary:'Long description with important information. '.repeat(5),credentials_available:true}
  ]}]}];
  for(const language of ['zh-CN','zh-TW','en','ja','ko','fr','de','es']){
    const {context,page}=await portal({admin:true,applications,preferences:{language,theme:'dark',show_categories:true,pinned:[]}});
    try{
      await page.goto(origin+'/#/apps');await ready(page,'home');
      await expect(page.locator('.app-card')).toHaveCount(3);
      for(const width of [320,360,390,600,720,768,980,1280]){
        await page.setViewportSize({width,height:844});
        const problems=await page.evaluate(()=>{
          const failures=[];
          if(document.documentElement.scrollWidth>innerWidth)failures.push('page overflow');
          for(const card of document.querySelectorAll('.app-card')){
            const summary=card.querySelector('.app-summary'),name=card.querySelector('.app-name');
            const box=card.getBoundingClientRect(),actions=card.querySelector('.app-actions').getBoundingClientRect();
            const pin=card.querySelector('.pin').getBoundingClientRect(),icon=card.querySelector('.app-icon').getBoundingClientRect();
            const title=name.getBoundingClientRect();
            if(title.left<icon.right||title.right>pin.left+1)failures.push('title overlaps icon or pin');
            if(summary.getBoundingClientRect().bottom>actions.top+1)failures.push('actions overlap summary');
            if(summary.clientWidth<140||summary.scrollHeight>summary.clientHeight+1)failures.push('summary squeezed or clipped');
            if(name.scrollHeight>name.clientHeight+1||card.scrollWidth>card.clientWidth+1)failures.push('content clipped');
            if(name.textContent==='Nextcloud'&&title.width>=80&&title.height>parseFloat(getComputedStyle(name).lineHeight)+1)failures.push('Nextcloud split');
            for(const button of card.querySelectorAll('button')){
              const r=button.getBoundingClientRect();
              if(r.width<44||r.height<44||r.right>box.right||r.bottom>box.bottom)failures.push('action outside card or too small');
            }
          }
          return failures;
        });
        if(problems.length)throw Error(language+' '+width+': '+problems.join(', '));
      }
      await page.setViewportSize({width:320,height:568});
      await page.locator('.app-card .info').first().click();
      const dialog=page.locator('.app-info');await expect(dialog).toBeVisible();
      if(await dialog.evaluate(d=>d.scrollWidth>d.clientWidth||d.getBoundingClientRect().bottom>innerHeight))throw Error(language+' detail overflow');
      await dialog.locator('.app-info-actions .primary').scrollIntoViewIfNeeded();
      await expect(dialog.locator('.app-info-actions .primary')).toBeVisible();
      await page.keyboard.press('Escape');await expect(dialog).toHaveCount(0);
      if(language==='zh-CN'){
        await page.setViewportSize({width:640,height:844});
        await page.evaluate(()=>window.scrollTo(0,0));
        await page.screenshot({path:'/tmp/anas-portal-responsive-600.png',fullPage:true});
      }
    }finally{await context.close();}
  }
});

test('pinning updates only favorites and star buttons, preserving filters, focus and page nodes',async()=>{
  const {context,page}=await portal();
  try{
    let documents=0,appRequests=0;
    page.on('request',r=>{if(r.isNavigationRequest()&&r.frame()===page.mainFrame())documents++;if(new URL(r.url()).pathname==='/api/apps')appRequests++;});
    await page.goto(origin);await ready(page,'home');await expect(page.locator('.app-card')).toHaveCount(4);
    // Use the actual interface input rather than relying on translated wording.
    const input=page.locator('.controls input[type=search]');
    await Promise.all([page.waitForResponse(r=>new URL(r.url()).pathname==='/api/apps'&&new URL(r.url()).searchParams.get('q')==='alpha'),input.fill('alpha')]);
    await Promise.all([page.waitForResponse(r=>new URL(r.url()).pathname==='/api/apps'&&new URL(r.url()).searchParams.get('category')==='files'),page.getByRole('button',{name:'Files',exact:true}).click()]);
    await page.evaluate(()=>new Promise(resolve=>requestAnimationFrame(()=>requestAnimationFrame(resolve))));
    await expect(page.getByRole('button',{name:'Files',exact:true})).toHaveAttribute('aria-pressed','true');
    await page.evaluate(()=>{window.__pinNodes={search:document.querySelector('.controls input[type=search]'),card:document.querySelector('.app-card'),header:document.querySelector('.topbar')};});
    const requests=appRequests;
    const pin=page.getByRole('button',{name:'Pin: ALPHA',exact:true});await pin.click();
    await expect(page.getByRole('button',{name:'Unpin: ALPHA',exact:true})).toHaveAttribute('aria-pressed','true');
    await expect(page.locator('.pin-tile')).toHaveCount(1);
    await expect(input).toHaveValue('alpha');await expect(page.getByRole('button',{name:'Files',exact:true})).toHaveAttribute('aria-pressed','true');
    if(documents!==1||appRequests!==requests)throw Error('pinning reloaded the document or application catalog');
    const same=await page.evaluate(()=>window.__pinNodes.search===document.querySelector('.controls input[type=search]')&&window.__pinNodes.card===document.querySelector('.app-card')&&window.__pinNodes.header===document.querySelector('.topbar')&&document.activeElement===document.querySelector('.app-card .pin'));
    if(!same)throw Error('pinning replaced page nodes or lost focus');
    await page.getByRole('button',{name:'Unpin: ALPHA',exact:true}).click();await expect(page.locator('.pin-tile')).toHaveCount(0);
    await expect(page.getByRole('button',{name:'Pin: ALPHA',exact:true})).toHaveAttribute('aria-pressed','false');
  }finally{await context.close();}
});

test('a rejected pin save keeps the existing page and restores the star state',async()=>{
 const {context,page}=await portal();
 try{
  await page.goto(origin);await ready(page,'home');await expect(page.locator('.app-card')).toHaveCount(4);
  await page.route('**/api/me/preferences*',route=>route.fulfill({status:503,contentType:'application/json',body:JSON.stringify({error:'request_failed'})}));
  await page.getByRole('button',{name:'Pin: ALPHA',exact:true}).click();
  await expect(page.locator('#notice')).toBeVisible();await expect(page.getByRole('button',{name:'Pin: ALPHA',exact:true})).toHaveAttribute('aria-pressed','false');await expect(page.locator('.pin-tile')).toHaveCount(0);
 }finally{await context.close();}
});

test('workbench uses a responsive shortcut grid and independent controls over a full-card link',async()=>{
  const {context,page}=await portal({preferences:{language:'zh-CN',theme:'system',show_categories:false,pinned:['alpha','beta','gamma']}});
  try{
    await page.goto(origin);await ready(page,'home');
    await expect(page.locator('.app-card')).toHaveCount(4);
    for(const [width,columns,shortcuts] of [[1440,4,6],[768,2,4],[390,2,3],[320,1,3]]){
      await page.setViewportSize({width,height:980});
      const tracks=grid=>grid.evaluate(e=>getComputedStyle(e).gridTemplateColumns.split(' ').length);
      expect(await tracks(page.locator('.cards').first())).toBe(columns);
      expect(await tracks(page.locator('.pinned-grid'))).toBe(shortcuts);
      const card=page.locator('.app-card').first();
      await card.scrollIntoViewIfNeeded();
      const hits=await card.evaluate(article=>['.app-icon','.app-summary','.app-open','.pin','.info'].map(selector=>{
        const r=article.querySelector(selector).getBoundingClientRect();
        return document.elementFromPoint(r.x+r.width/2,r.y+r.height/2)?.closest('a,button')?.matches(
          selector==='.pin'||selector==='.info'?selector:'.app-main');
      }));
      expect(hits).toEqual([true,true,true,true,true]);
    }
    const last=page.locator('.app-card .info').last();
    await last.focus();
    const nav=await page.locator('.bottom-nav').boundingBox(),target=await last.boundingBox();
    expect(target.y+target.height).toBeLessThanOrEqual(nav.y);
    await page.emulateMedia({colorScheme:'dark'});
    await expect(page.locator('body')).toHaveCSS('background-color','rgb(14, 23, 36)');
    await page.emulateMedia({colorScheme:'light'});
    await expect(page.locator('body')).toHaveCSS('background-color','rgb(246, 244, 239)');
  }finally{await context.close();}
});

test('workbench keeps the validated base for partial themes and restores defaults on a mode change',async()=>{
  const {context,page}=await portal({scheme:'dark',width:390});
  try{
    await page.route('**/api/themes*',route=>route.fulfill({json:{
      default:'custom',themes:[{id:'custom',colors:{dark:{bg:'#111822'}}}]
    }}));
    await page.goto(origin);await ready(page,'home');
    await expect(page.locator('body')).toHaveCSS('background-color','rgb(17, 24, 34)');
    await expect(page.locator('.app-card').first()).toHaveCSS('background-color','rgb(23, 26, 32)');
    await page.emulateMedia({colorScheme:'light'});
    await expect(page.locator('body')).toHaveCSS('background-color','rgb(246, 244, 239)');
    const category=page.getByRole('button',{name:'Files',exact:true});
    await category.focus();await page.keyboard.press('Enter');
    await expect(category).toHaveAttribute('aria-pressed','true');
    await expect(category).toBeFocused();
  }finally{await context.close();}
});
