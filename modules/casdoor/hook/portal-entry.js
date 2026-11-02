// Loaded through Casdoor's native pageHtml field. Protocol pages and recovery
// administrators keep their own routing. Ordinary entry routing is server-side.
(()=>{
  'use strict';
  if(window.top!==window.self)return;
  const destination=__ANAS_PORTAL_URL__,redirect=__ANAS_PORTAL_REDIRECT__;
  const target=new URL(destination);
  if(target.protocol!=='https:'||target.origin===location.origin)return;
  // Native Casdoor remembers the organization even after a failed login.
  // An ordinary root visit must not reuse the former Built-in selection;
  // an explicit recovery URL remains untouched.
  const navigation=performance.getEntriesByType('navigation')[0];
  const original=new URL(navigation?.name||location.href);
  const labels={
    'zh-CN':'首次／到期改密','zh-TW':'首次／到期變更密碼',
    en:'Set a first or expired password',ja:'初回・期限切れのパスワードを変更',
    ko:'최초 또는 만료된 비밀번호 변경',fr:'Définir un premier mot de passe ou le renouveler',
    de:'Erstes oder abgelaufenes Passwort ändern',es:'Establecer una contraseña inicial o renovar una caducada'
  };
  const nativeLanguage=code=>code==='zh-CN'||code==='zh-TW'?'zh':code==='ko'?'en':code;
  const requested=original.searchParams.get('ui_locales');
  const language=()=>{
    let native='';try{native=localStorage.getItem('language')||'';}catch{}
    if(Object.hasOwn(labels,requested)&&(!native||nativeLanguage(requested)===native))return requested;
    if(!native){
      let config={};
      try{const cookie=document.cookie.split(';').map(v=>v.trim()).find(v=>v.startsWith('jsonWebConfig='));if(cookie)config=JSON.parse(decodeURIComponent(cookie.slice(14)));}catch{}
      const base=navigator.language.split('-')[0];
      // Match the fixed upstream i18n initialization when no language was saved.
      const supported=['en','zh','es','fr','de','id','ja','ko','ru','vi','pt','it','ms','tr','ar','he','nl','pl','fi','sv','uk','kk','fa','cs','sk','az'];
      native=config.forceLanguage||(supported.includes(base)?base:config.defaultLanguage)||'en';
    }
    if(native==='zh')return 'zh-CN';
    return Object.hasOwn(labels,native)?native:'en';
  };
  const recovery=()=>{
    const selected=language();
    for(const link of document.querySelectorAll('a[href]')){
      let url=new URL(link.href);
      const native=redirect&&['/','/login','/login/anas'].includes(location.pathname)&&link.classList.contains('login-link')&&url.origin===location.origin&&url.pathname==='/forget'&&!url.search&&!url.hash;
      if(native){url=new URL(destination);url.hash='/recover';link.dataset.anasNativeRecovery='1';}
      else if(url.origin!==target.origin||url.pathname!==target.pathname||url.hash!=='#/recover')continue;
      // Preserve React's text-node reference when its language changes.
      const text=document.createTreeWalker(link,NodeFilter.SHOW_TEXT).nextNode();
      if(text&&text.data!==labels[selected])text.data=labels[selected];
      url.searchParams.set('lang',selected);
      if(link.href!==url.href)link.href=url.href;
    }
  };
  if(navigation&&new URL(navigation.name).pathname==='/login/built-in')return;
  let previous='',generation=0,stopped=false;
  // The native frontend submits JSON to /api/login. Keep only the submitted
  // username for recovery; never retain or forward its password.
  const nativeFetch=window.fetch;
  if(!nativeFetch.anasLdapPassword){
    const loginPath=path=>['/login','/login/anas','/login/oauth/authorize'].includes(path)||path.startsWith('/login/saml/authorize/');
    const wrapped=async function(input,options){
      const path=location.pathname,epoch=generation;
      let username='';
      try{
        const url=new URL(input instanceof Request?input.url:String(input),location.href);
        const method=(options?.method||(input instanceof Request?input.method:'GET')).toUpperCase();
        if(loginPath(path)&&method==='POST'&&url.origin===location.origin&&url.pathname==='/api/login'&&typeof options?.body==='string'){
          const value=JSON.parse(options.body)?.username;
          if(typeof value==='string'&&value.length<=64&&!/[\u0000-\u001f\u007f]/.test(value))username=value;
        }
      }catch{} // Unrecognized input must not interfere with native login.
      const response=await Reflect.apply(nativeFetch,this,[input,options]);
      try{
        const url=new URL(input instanceof Request?input.url:String(input),location.href);
        const method=(options?.method||(input instanceof Request?input.method:'GET')).toUpperCase();
        if(stopped||generation!==epoch||location.pathname!==path||!loginPath(path)||method!=='POST'||url.origin!==location.origin||url.pathname!=='/api/login'||!response.ok)return response;
        if(response.url&&new URL(response.url).origin!==location.origin)return response;
        const result=await response.clone().json(),state=result.data2;
        if(stopped||generation!==epoch||location.pathname!==path||result.status!=='error'||result.data!=null||result.data3!=null||state?.protocol!=='anas.ldap-password/v1'||!['expired','change_required'].includes(state.reason))return response;
        const portal=new URL(destination);portal.hash='/recover';portal.searchParams.set('lang',language());portal.searchParams.set('reason',state.reason);
        if(username)portal.searchParams.set('username',username);
        for(const field of document.querySelectorAll('input[type=password]'))field.value='';
        location.replace(portal.href);
      }catch{} // A blocked or unrelated response keeps the native login usable.
      return response;
    };
    wrapped.anasLdapPassword=true;window.fetch=wrapped;
  }

  const followRecovery=event=>{
    const link=event.target.closest('a[data-anas-native-recovery]');
    if(!link||event.button!==0||event.ctrlKey||event.metaKey||event.shiftKey||event.altKey)return;
    const url=new URL(link.href);
    if(url.origin!==target.origin||url.pathname!==target.pathname||url.hash!=='#/recover')return;
    // React Router retains its original /forget target after href changes.
    event.preventDefault();event.stopPropagation();
    const portal=new URL(destination);portal.hash='/recover';portal.searchParams.set('lang',language());location.assign(portal.href);
  };
  const update=()=>{if(previous!==location.pathname){previous=location.pathname;++generation;}recovery();};
  const observer=new MutationObserver(update);
  observer.observe(document.documentElement,{childList:true,subtree:true,characterData:true});
  window.addEventListener('popstate',update);
  document.addEventListener('click',followRecovery,true);
  window.addEventListener('pagehide',()=>{stopped=true;++generation;observer.disconnect();window.removeEventListener('popstate',update);document.removeEventListener('click',followRecovery,true);},{once:true});
  window.addEventListener('pageshow',event=>{if(event.persisted){stopped=false;previous='';observer.observe(document.documentElement,{childList:true,subtree:true,characterData:true});update();}});
  update();
})();
