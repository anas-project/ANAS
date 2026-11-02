// TEST_CASES: AUTHUX-T-009
import {test} from 'node:test';
import assert from 'node:assert/strict';
import {readFile} from 'node:fs/promises';
import vm from 'node:vm';
const patch=await readFile(new URL('../../modules/casdoor/casdoor/patches/0014-portal-navigation-and-cards.patch',import.meta.url),'utf8');
const script=patch.replace(/^\+/gm,'').match(/const anasPortalNavigation = `([\s\S]*?)`/)[1];
function fixture(path='/account',frame=false){
 const origin='https://auth.example.test',events={},navigations=[],historyCalls=[];
 const location={origin,href:origin+path,pathname:new URL(origin+path).pathname,search:new URL(origin+path).search,assign:url=>navigations.push(['assign',url]),replace:url=>navigations.push(['replace',url]),reload:()=>navigations.push(['reload'])};
 const history=Object.fromEntries(['pushState','replaceState'].map(name=>[name,function(...args){historyCalls.push([name,...args]);}]));
 const window={addEventListener:(name,fn)=>events[name]=fn};window.self=window;window.top=frame?{}:window;
 const document={addEventListener:(name,fn)=>events[name]=fn};vm.runInNewContext(script,{window,document,location,history,URL,Set,Reflect});
 function click(href,extra={}){const link={href:new URL(href,location.href).href,target:'',hasAttribute:()=>false};const event={target:{closest:()=>link},button:0,preventDefault(){this.prevented=true;},stopImmediatePropagation(){this.stopped=true;},...extra};events.click?.(event);return event;}
 return{events,navigations,historyCalls,history,location,click};
}
for(const path of ['/','/apps','/login','/login/anas?lang=zh-CN&theme=dark'])test('native entry click becomes a same-origin document request: '+path,()=>{const f=fixture();const e=f.click(path);assert.equal(f.navigations.length,1);assert.equal(f.navigations[0][1],'https://auth.example.test'+path);assert.ok(e.prevented&&e.stopped);});
for(const method of ['pushState','replaceState'])test('React '+method+' cannot bypass the server policy',()=>{const f=fixture();f.history[method]({},'', '/apps');assert.deepEqual(f.historyCalls,[]);assert.deepEqual(f.navigations,[[method==='pushState'?'assign':'replace','https://auth.example.test/apps']]);});
test('ordinary route initialization and fragment changes preserve native history',()=>{const f=fixture('/apps');f.history.replaceState({},'', '/apps');f.history.pushState({},'', '#section');assert.equal(f.navigations.length,0);assert.equal(f.historyCalls.length,2);});
test('recovery, protocol, management and external destinations keep native navigation',()=>{for(const path of ['/login/built-in','/account','/applications','/login/oauth/authorize?client_id=test','/login?SAMLRequest=fixture','/login?service=https://app.example/','/?code=fixture&state=fixture','https://other.example/apps']){const f=fixture();const e=f.click(path);f.history.pushState({},'',path);assert.equal(f.navigations.length,0,path);assert.equal(f.historyCalls.length,1,path);assert.ok(!e.prevented,path);}});
test('modified clicks and links opening another tab remain browser-native',()=>{for(const extra of [{ctrlKey:true},{metaKey:true},{shiftKey:true},{altKey:true},{button:1},{defaultPrevented:true}]){const f=fixture();const e=f.click('/apps',extra);assert.equal(f.navigations.length,0);assert.ok(!e.prevented);}});
test('history back to an entry reloads the current URL once',()=>{const f=fixture();f.location.href='https://auth.example.test/apps';f.events.popstate();f.events.popstate();assert.deepEqual(f.navigations,[['reload']]);});
test('embedded authorization frames retain native history and navigation',()=>{const f=fixture('/account',true);f.history.pushState({},'', '/apps');assert.equal(f.historyCalls.length,1);assert.deepEqual(f.events,{});assert.deepEqual(f.navigations,[]);});
