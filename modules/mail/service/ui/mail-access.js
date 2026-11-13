'use strict';
const $ = id => document.getElementById(id);
let language='en', data, boxes=[], editing, busy=false, chosen=false;
const word = key => mailAccessWords[language]?.[key] || mailAccessWords.en[key] || key;
const node = (tag,text,className) => {const n=document.createElement(tag);if(text!==undefined)n.textContent=text;if(className)n.className=className;return n;};
const delivering = () => data?.delivery_status==='available';
function translate(){
 document.documentElement.lang=language;$('language').value=language;
 document.querySelectorAll('[data-word]').forEach(n=>{n.textContent=word(n.dataset.word);});
 $('back').href='/?lang='+encodeURIComponent(language);
 $('delivery-notice').hidden=!data;$('delivery-notice').textContent=word(delivering()?'deliveryAvailable':'pending');$('delivery-notice').classList.toggle('ok',delivering());
}
function setStatus(key,bad=false){$('status').textContent=key?word(key):'';$('status').className=bad?'error':'';}
async function request(url,body){
 let response;
 try{response=await fetch(url,{credentials:'same-origin',cache:'no-store',...(body===undefined?{}:{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify(body)})});}catch{throw new Error('error');}
 if(response.status===401){location.assign('/mail-access/settings');throw new Error('session');}
 if(!response.ok)throw new Error(response.status===403&&url.endsWith('/configuration')?'bindingError':'error');
 return response.json();
}
const api=(path,body)=>request('/api/mail/v1/'+path,body);
function options(select,items,value){select.replaceChildren(...items.map(([v,label])=>{const o=node('option',label);o.value=v;return o;}));if(items.some(([v])=>v===value))select.value=value;}
function app(){return data?.applications.find(a=>a.id===$('application').value);}
function checks(container,items,selected,required=[]){container.replaceChildren(...items.map(([value,label])=>{const wrapper=node('label',undefined,'confirmation');const input=node('input');input.type='checkbox';input.value=value;input.checked=selected.includes(value)||required.includes(value);input.disabled=required.includes(value);wrapper.append(input,node('span',label));return wrapper;}));}
function selection(container){return [...container.querySelectorAll('input:checked')].map(n=>n.value);}
function configure(config){const a=app();if(!a)return;const d=a.declaration;
 options($('mode'),d.delivery_modes.filter(m=>!d.required_delivery_mode||d.required_delivery_mode===m).map(m=>[m,word(m)]),config?.delivery_mode);
 checks($('interfaces'),d.interfaces.map(i=>[i,word(i)]),config?.interfaces||[],d.required_interfaces);
 $('scope').value=config?.address_scope||'mailbox';$('history').value=d.supports_history?config?.history||'none':'none';$('history').disabled=!d.supports_history;
 $('since').value=config?.history_since?localDate(config.history_since):'';
 const bound=a.bound||a.id===data.linked_application_id;$('binding-notice').hidden=bound;$('module-entry').href=d.configuration_entry_uri;$('save').disabled=!bound||!boxes.length||busy;
 addressOptions(config?.addresses||[]);visibility();}
function localDate(value){const d=new Date(value);return new Date(d.getTime()-d.getTimezoneOffset()*60000).toISOString().slice(0,16);}
function addressOptions(selected=[]){const b=boxes.find(b=>b.id===$('mailbox').value);checks($('address-options'),(b?.addresses||[]).map(a=>[a,a]),selected);}
function formValues(){return {delivery_mode:$('mode').value,interfaces:selection($('interfaces')),address_scope:$('scope').value,addresses:selection($('address-options')),history:$('history').value};}
function changeLanguage(){
 const application=$('application').value,mailbox=$('mailbox').value,config=formValues(),since=$('since').value,status=$('status').textContent;
 language=$('language').value;chosen=true;
 const url=new URL(location.href);url.searchParams.set('lang',language);history.replaceState(null,'',url.pathname+url.search+url.hash);
 render();
 if(!data)return;
 $('application').value=application;$('mailbox').value=mailbox;configure(config);$('since').value=since;if(!status)setStatus('');
}
function visibility(){$('addresses').hidden=$('scope').value!=='addresses';$('since-field').hidden=$('history').value!=='since';$('since').required=$('history').value==='since';}
function historyLabel(c){return word(c.history==='none'?'none':c.history==='all'?'allHistory':'since')+(c.history==='since'&&c.history_since?' '+new Date(c.history_since).toLocaleString(language):'');}
function confirmRevoke(sub,label){
 const dialog=node('dialog',undefined,'operation-dialog'),actions=node('div',undefined,'dialog-actions');let closed=false;
 const finish=confirmed=>{if(closed)return;closed=true;dialog.close();dialog.remove();if(confirmed)run(async()=>{await api('subscriptions/revoke',{id:sub.id,version:sub.version});await load();setStatus('revoked');});};
 const keep=node('button',word('keep'));keep.type='button';keep.onclick=()=>finish(false);
 const revoke=node('button',word('revoke'),'danger');revoke.type='button';revoke.onclick=()=>finish(true);
 actions.append(keep,revoke);dialog.append(node('h2',word('revokeTitle')),node('p',label,'mono'),node('p',word('revokeConfirm')),actions);
 dialog.addEventListener('cancel',event=>{event.preventDefault();finish(false);});dialog.addEventListener('close',()=>finish(false));
 document.body.append(dialog);dialog.showModal();keep.focus();
}
function card(sub){
 const a=data.applications.find(a=>a.id===sub.application_id),b=boxes.find(b=>b.id===sub.mailbox_id),c=sub.configuration,label=`${a?.declaration.display_name||sub.application_id} · ${b?.address||sub.mailbox_id}`;
 const article=node('article',undefined,sub.revoked?'mailbox revoked':'mailbox');
 article.append(node('h3',label),node('p',`${word(c.delivery_mode)} · ${historyLabel(c)}`),node('p',c.address_scope==='mailbox'?word('allAddresses'):c.addresses.join(', ')));
 if(c.interfaces?.length)article.append(node('p',c.interfaces.map(i=>word(i)).join(' · ')));
 if(delivering()&&!sub.revoked)article.append(node('p',`${word(sub.backfill_status||'needs_boundary')} · ${word('pendingEvents')}: ${sub.pending_events||0} · ${word('stoppedEvents')}: ${sub.stopped_events||0}`));
 if(c.address_scope==='addresses'&&!sub.revoked)article.append(node('p',word('addressProofPending')));
 if(sub.backfill_error||sub.delivery_error)article.append(node('p',[sub.backfill_error,sub.delivery_error].filter(Boolean).join(' · '),'error-text'));
 if(sub.cleanup_status&&sub.cleanup_status!=='complete')article.append(node('p',word('cleanup')+': '+sub.cleanup_status));
 const actions=node('div',undefined,'actions');
 if(sub.revoked)actions.append(node('span',word('revoked'),'badge'));
 else{
  if(sub.pending_events||sub.stopped_events||sub.delivery_error==='capacity_exceeded'){const retry=node('button',word('retryDelivery'));retry.type='button';retry.disabled=busy;retry.onclick=()=>run(async()=>{await api('subscriptions/retry',{id:sub.id,version:sub.version});await load();});actions.append(retry);}
  const edit=node('button',word('edit'));edit.type='button';edit.disabled=busy||!a||!b||!!data.linked_application_id;edit.onclick=()=>{editing=sub;setStatus('');render();$('subscription-form').scrollIntoView({block:'start'});};
  const revoke=node('button',word('revoke'),'ghost');revoke.type='button';revoke.disabled=busy;revoke.onclick=()=>confirmRevoke(sub,label);
  actions.append(edit,revoke);
 }
 article.append(actions);return article;
}
function render(){translate();$('subscription-form').hidden=!data?.applications.length;$('discard').hidden=!data?.linked_application_id;$('subscriptions').replaceChildren();if(!data)return;
 options($('application'),data.applications.map(a=>[a.id,a.declaration.display_name]),editing?.application_id||data.linked_application_id);
 options($('mailbox'),boxes.map(b=>[b.id,b.address]),editing?.mailbox_id);$('application').disabled=!!editing||!!data.linked_application_id;$('mailbox').disabled=!!editing;$('cancel').hidden=!editing;configure(editing?.configuration);
 if(!data.subscriptions.length)$('subscriptions').append(node('p',word('empty')));
 // Active subscriptions first; revoked ones stay visible as history.
 for(const sub of [...data.subscriptions].sort((x,y)=>Number(!!x.revoked)-Number(!!y.revoked)))$('subscriptions').append(card(sub));}
async function load(discard=false){
 const result=await api('configuration',discard?{discard_link:true}:{}),view=await request('/api/mailboxes');
 data=result;boxes=view.mailboxes.filter(b=>b.status==='ready');$('person').textContent=view.display_name||view.username;
 if(!chosen&&mailAccessWords[data.language])language=data.language;
 editing=undefined;render();}
async function run(action){if(busy)return;busy=true;$('save').disabled=true;setStatus('');try{await action();}catch(error){setStatus(error.message,true);if(error.message==='bindingError'){$('discard').hidden=false;$('subscription-form').hidden=true;}}finally{busy=false;if(data&&$('status').textContent!==word('bindingError'))render();}}
$('language').onchange=changeLanguage;$('application').onchange=()=>configure();$('mailbox').onchange=()=>addressOptions();$('scope').onchange=visibility;$('history').onchange=visibility;$('retry').onclick=()=>run(()=>load());$('discard').onclick=()=>run(()=>load(true));$('cancel').onclick=()=>{editing=undefined;setStatus('');render();};
$('subscription-form').onsubmit=event=>{event.preventDefault();const config=formValues();
 if(config.address_scope==='addresses'&&!config.addresses.length){setStatus('addressRequired',true);return;}
 run(async()=>{if(config.address_scope!=='addresses')config.addresses=[];if(config.history==='since')config.history_since=new Date($('since').value).toISOString();const result=await api('subscriptions',{...(editing?{id:editing.id}:{}),version:editing?.version||0,application_id:$('application').value,mailbox_id:$('mailbox').value,configuration:config});await load();setStatus(delivering()?'savedAvailable':'saved');$('return').hidden=!result.return_url;if(result.return_url)$('return').href=result.return_url;});};
{const requested=new URLSearchParams(location.search).get('lang'),browser=[navigator.language,...(navigator.languages||[])].find(l=>Object.hasOwn(mailAccessWords,l));
 if(Object.hasOwn(mailAccessWords,requested||'')){language=requested;chosen=true;}else if(browser)language=browser;}
translate();run(()=>load());
