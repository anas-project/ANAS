"use strict";
const words=window.ANAS_ADDRESS_WORDS;
let language=words[new URLSearchParams(location.search).get('lang')]?new URLSearchParams(location.search).get('lang'):'en';
let revision=0;
const t=(key,args={})=>{let text=(words[language]||words.en)[key]||key;for(const [name,value]of Object.entries(args))text=text.replaceAll('{'+name+'}',value);return text;};
function el(tag,text,attrs={}){const node=document.createElement(tag);if(text!=null)node.textContent=text;for(const [key,value]of Object.entries(attrs))node.setAttribute(key,value);return node;}
function button(text,run,style=''){const node=el('button',text,{type:'button',class:style});node.addEventListener('click',run);return node;}
function notice(text,bad=false){const node=document.getElementById('notice');node.textContent=text;node.className=bad?'notice error':'notice';}
const withLanguage=path=>{const url=new URL(path,location.origin);url.searchParams.set('lang',language);return url.pathname+url.search;};
async function api(path,data){
 let response;
 try{response=await fetch(path,{credentials:'same-origin',cache:'no-store',...(data?{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify(data)}:{})});}catch{throw Error(t('mail_management_unavailable'));}
 const result=await response.json().catch(()=>({}));
 if(!response.ok){
  if(response.status===401){location.assign('/addresses'+location.search);throw Error(t('authentication_required'));}
  if(result.error==='recent-authentication-required'){const link=document.getElementById('reauth');link.hidden=false;throw Error(t('recent_authentication_required'));}
  throw Error(t('mail_management_unavailable'));
 }
 if(result.audit==='unavailable')throw Error(t('auditFailure'));
 return result;
}
async function mailManagement(parent,owner,current) {
  const panel=el('section',null,{class:'card mail-management'});parent.append(panel);
  const path='/api/addresses'+(owner?'?owner='+encodeURIComponent(owner):'');
  const active=()=>revision===current&&panel.isConnected;
  let view=null,lastRequest=null,busy=false;
  const outcome=code=>t(({saved:'mailOutcomeSaved',denied:'access_denied',quota:'mailOutcomeQuota',protected:'mailOutcomeProtected',conflict:'mailOutcomeConflict',unknown:'mailOutcomeUnknown'})[code]||'mail_management_unavailable');
  async function submit(request) {
    if(busy||!active())return;busy=true;lastRequest=request;
    panel.querySelectorAll('button').forEach(node=>node.disabled=true);
    try {
      const result=await api(path,request);if(!active())return;
      notice(outcome(result.directory),result.directory!=='saved');
      if(result.directory==='saved')lastRequest=null;
    } catch(error) {if(active())notice(error.message,true);}
    finally {busy=false;if(active())await load();}
  }
  function request(action,mailbox_id,address) {
    return {operation_id:crypto.randomUUID(),version:view.version,action,...(mailbox_id?{mailbox_id}:{}),address};
  }
  function confirmOperation(action,box,address,title,body) {
    const dialog=el('dialog',null,{class:'operation-dialog'}),row=el('div',null,{class:'row dialog-actions'});
    let closed=false;
    function finish(confirmed) {if(closed)return;closed=true;dialog.close();dialog.remove();if(confirmed&&active())submit(request(action,box,address));}
    const cancel=button(t('cancel'),()=>finish(false)),confirm=button(t('confirmAction'),()=>finish(true),'primary');
    row.append(cancel,confirm);dialog.append(el('h2',t(title)),el('p',address,{class:'mono'}),el('p',t(body)),row);
    dialog.addEventListener('cancel',event=>{event.preventDefault();finish(false);});dialog.addEventListener('close',()=>finish(false));
    document.body.append(dialog);dialog.showModal();cancel.focus();
  }
  function addressForm(action,box) {
    const form=el('form',null,{class:'profile-form'}),label=el('label',t('email'));
    const input=el('input',null,{type:'email',name:'address',required:true,maxlength:254,placeholder:'name@'+(view.policy.domains?.[0]||'example.org')});
    input.disabled=!!view.pending;label.append(input);
    const save=el('button',t(action==='additional.create'?'mailNewBox':'mailNewAlias'),{type:'submit',class:'primary'});save.disabled=!!view.pending;
    form.append(label,save);form.addEventListener('submit',event=>{event.preventDefault();if(form.reportValidity())submit(request(action,box,input.value));});return form;
  }
  async function load() {
    try {view=(await api(path)).view;}catch(error){if(active())panel.replaceChildren(el('p',error.message,{class:'notice error'}));return;}
    if(!active())return;
    panel.replaceChildren(el('h2',t('mailCurrent')),el('p',t('mailDirectoryOnly'),{class:'muted'}),el('p',t('mailLimits',{boxes:view.policy.max_additional,aliases:view.policy.max_aliases}),{class:'muted'}));
    
    const pending=view.pending||lastRequest;
    if(pending){const row=el('div',null,{class:'notice warning'});row.append(el('span',t('mailPendingOperation')),button(t('mailRetry'),()=>submit(pending),'secondary'));panel.append(row);}
    for(const box of view.mailboxes) {
      const card=el('section',null,{class:'card'});card.append(el('p',t(box.kind==='primary'?'primaryAddress':'mailIndependent'),{class:box.kind==='primary'?'kind':'kind additional'}),el('h3',box.default_address));
      if(box.state!=='active')card.append(el('p',box.state==='pending'?t('mailPendingOperation'):t('disabled'),{class:'state','data-status':box.state==='pending'?'pending':'disabled'}));
      for(const address of view.addresses.filter(item=>item.mailbox_id===box.id)) {
        const row=el('div',null,{class:'mail-row'});row.append(el('span',address.address,{class:'mono'}));
        if(address.state==='retained')row.append(el('span',t('mailRetained'),{class:'badge'}));
        // An independent box may switch its default to one of its own active
        // aliases; the old default stays an alias. The primary address is read-only.
        if(box.kind==='additional'&&address.kind==='alias'&&address.state==='active'&&address.removable) {const promote=button(t('mailMakeDefault'),()=>confirmOperation('additional.default',box.id,address.address,'mailMakeDefault','mailMakeDefaultConfirm'),'ghost');promote.disabled=!!view.pending;row.append(promote);}
        if(address.removable) {const remove=button(t('mailRemoveAlias'),()=>confirmOperation('alias.remove',box.id,address.address,'mailRemoveAlias','mailRemoveConfirm'),'ghost');remove.disabled=!!view.pending;row.append(remove);}
        card.append(row);
      }
      if(['active','disabled'].includes(box.state))card.append(addressForm('alias.add',box.id));
      panel.append(card);
    }
    panel.append(addressForm('additional.create',''));
  }
  await load();
}

async function startAddresses(){
 const params=new URLSearchParams(location.search),owner=params.get('owner')||'';
 const response=await api('/api/addresses'+(owner?'?owner='+encodeURIComponent(owner):''));
 if(!params.has('lang')&&words[response.language])language=response.language;
 document.documentElement.lang=language;
 document.getElementById('title').textContent=t('mailManageTitle');
 document.getElementById('person').textContent=[response.display_name,response.username].filter(Boolean).join(' · ');
 document.getElementById('reauth').href='/reauth'+(owner?'?owner='+encodeURIComponent(owner):'');
 if(response.can_manage_others){document.getElementById('content').before(el('a',({"en":"Transfer an address","zh-CN":"移交邮件地址","zh-TW":"移交郵件地址","de":"Adresse übertragen","es":"Transferir una dirección","fr":"Transférer une adresse","ja":"メールアドレスを移管","ko":"메일 주소 이전"})[language]||'Transfer an address',{href:'/address-transfer?lang='+encodeURIComponent(language)}));}
 if(response.can_manage_others){const form=document.getElementById('people-search');form.hidden=false;form.querySelector('label span').textContent=t('peopleLabel');form.querySelector('input').placeholder=t('peoplePlaceholder');form.querySelector('button').textContent=t('peopleSearch');form.onsubmit=async event=>{event.preventDefault();const list=document.getElementById('people'),submitButton=form.querySelector('button');submitButton.disabled=true;try{const result=await api('/api/addresses/people?q='+encodeURIComponent(form.querySelector('input').value));list.replaceChildren();for(const person of result.people)list.append(el('a',person.display_name||person.username,{href:'/addresses?owner='+encodeURIComponent(person.anchor)+'&lang='+encodeURIComponent(language)}));if(!result.people.length)list.append(el('p',t('noPeople'),{class:'muted'}));}catch(error){notice(error.message,true);}finally{submitButton.disabled=false;}};}
 const home=document.getElementById('home');home.textContent=t('mailOpenService');home.href=withLanguage('/');
 document.getElementById('reauth').textContent=t('login');
 const select=document.getElementById('language');select.value=language;
 select.onchange=()=>{const url=new URL(location.href);url.searchParams.set('lang',select.value);location.assign(url.pathname+url.search);};
 await mailManagement(document.getElementById('content'),owner,++revision);
}
startAddresses().catch(error=>notice(error.message,true));
