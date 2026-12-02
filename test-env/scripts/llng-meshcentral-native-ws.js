// TEST_CASES: LLNG-READY-T-016
'use strict';
const fs=require('node:fs'),crypto=require('node:crypto'),readline=require('node:readline');
const WS=require('/home/whl/anas-release-test-20261102/mesh-tools/ws');
const connections=new Map();let ca;
const origin='https://mesh.llngtest.invalid:18443';
const sleep=ms=>new Promise(r=>setTimeout(r,ms));
function open(path,cookie) {
 const ws=new WS(origin.replace('https:','wss:')+path,{ca,origin,headers:cookie?{Cookie:cookie}:{},lookup:(host,opt,cb)=>{if(host!=='mesh.llngtest.invalid')return cb(Error('host guard'));if(opt?.all)cb(null,[{address:'10.253.42.2',family:4}]);else cb(null,'10.253.42.2',4);},handshakeTimeout:15000});
 const item={ws,messages:[],closed:false,error:false,close_frame:false};
 ws.once('open',()=>ws._receiver.once('conclude',()=>item.close_frame=true));
 ws.on('message',data=>{try{item.messages.push(JSON.parse(data.toString()))}catch{item.messages.push({raw:data.toString()})}});
 ws.on('close',()=>item.closed=true);ws.on('error',error=>{item.error=true;item.error_code=error.code||error.constructor.name;});
 return item;
}
async function until(fn,timeout=30000){const start=Date.now();while(!fn()){if(Date.now()-start>timeout)throw Error('native transport deadline');await sleep(50);}}
async function control(cookie,auth) {
 const item=open('/control.ashx'+(auth?'?auth='+encodeURIComponent(auth):''),cookie);
 await until(()=>item.messages.some(x=>x.action==='userinfo'||x.action==='close')||item.close_frame||item.closed||item.error);
 item.authenticated=item.messages.some(x=>x.action==='userinfo');
 if(item.authenticated){item.ws.send(JSON.stringify({action:'authcookie'}));await until(()=>item.messages.some(x=>x.action==='authcookie')||item.closed);item.credentials=item.messages.find(x=>x.action==='authcookie');}
 return item;
}
async function execute(c){
 if(c.action==='init'){ca=fs.readFileSync(c.ca);return {passed:true};}
 if(c.action==='connect'){
  if(connections.has(c.id))throw Error('duplicate fixture id');const item=await control(c.cookie);connections.set(c.id,item);
  return {authenticated:item.authenticated,userinfo:item.messages.find(x=>x.action==='userinfo')?.userinfo,credentials:!!item.credentials,transport_error:item.error_code,close_causes:item.messages.filter(x=>x.action==='close').map(x=>({cause:x.cause,msg:x.msg}))};
 }
 if(c.action==='relay'){
  const item=connections.get(c.id);if(!item?.credentials?.rcookie)throw Error('native credential absent');
  const id='anas-release-1103-'+crypto.randomBytes(24).toString('hex'),query='/meshrelay.ashx?id='+id+'&p=1&rauth='+encodeURIComponent(item.credentials.rcookie);
  const a=open(query+'&auth='+encodeURIComponent(item.credentials.cookie)),b=open(query);item.relays=[a,b];await until(()=>a.messages.some(m=>m.raw==='c')&&b.messages.some(m=>m.raw==='c')||a.closed||b.closed);
  const payload='anas-native-relay-'+crypto.randomBytes(24).toString('hex');a.ws.send(payload);await until(()=>b.messages.some(m=>m.raw===payload)||a.closed||b.closed);
  return {paired:a.messages.some(m=>m.raw==='c')&&b.messages.some(m=>m.raw==='c'),transferred:b.messages.some(m=>m.raw===payload)};
 }
 if(c.action==='status'){let states={};for(const [id,item] of connections)states[id]={control_open:!item.closed,relay_open:(item.relays||[]).map(x=>!x.closed)};return states;}
 if(c.action==='probe'){
  const old=connections.get(c.id);const cookie=await control(c.cookie),token=await control(null,old.credentials.cookie);const relay=open('/meshrelay.ashx?id=anas-release-rejected-'+crypto.randomBytes(24).toString('hex')+'&p=1&rauth='+encodeURIComponent(old.credentials.rcookie));await sleep(1500);
  const denied=item=>item.close_frame||item.messages.some(x=>x.action==='close'&&['noauth','expired','banned','notools','emailvalidation'].includes(x.cause));
  const result={cookie_authenticated:cookie.authenticated,token_authenticated:token.authenticated,relay_open:relay.ws.readyState===WS.OPEN,cookie_rejected:denied(cookie),token_rejected:denied(token),relay_rejected:denied(relay)};for(const s of [cookie,token,relay])s.ws.terminate();return result;
 }
 if(c.action==='reconnect-token'){
  const old=connections.get(c.id);const fresh=await control(null,old.credentials.cookie);
  const result={authenticated:fresh.authenticated,rejected:fresh.close_frame||fresh.messages.some(x=>x.action==='close'&&x.cause==='noauth')};fresh.ws.terminate();return result;
 }
 if(c.action==='close'){for(const item of connections.values())for(const s of [item,...(item.relays||[])])s.ws.terminate();connections.clear();return {passed:true};}
 throw Error('unknown fixture command');
}
(async()=>{for await(const line of readline.createInterface({input:process.stdin})){try{process.stdout.write(JSON.stringify({ok:true,result:await execute(JSON.parse(line))})+'\n')}catch(error){process.stdout.write(JSON.stringify({ok:false,error_class:error.constructor.name,error_code:error.message==='native transport deadline'?'native_deadline':'other'})+'\n')}}})().catch(()=>process.exitCode=1);
