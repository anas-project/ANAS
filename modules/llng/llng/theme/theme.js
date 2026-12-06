/* Native forms, CSRF fields and protocol redirects remain owned by LLNG. */
(() => {
  'use strict';
  const key = 'anas.portal.theme';
  const media = window.matchMedia('(prefers-color-scheme: dark)');
  let choice = 'system';
  try { choice = localStorage.getItem(key) || choice; } catch (_) {}
  const requested = new URLSearchParams(location.search).get('theme');
  if (requested === 'dark' || requested === 'default') {
    choice = requested === 'dark' ? 'dark' : 'light';
    try { localStorage.setItem(key, choice); } catch (_) {}
  }
  const apply = () => {
    document.documentElement.dataset.anasTheme = choice === 'dark' || (choice !== 'light' && media.matches) ? 'dark' : 'light';
  };
  apply();
  media.addEventListener('change', apply);
  // PORTALUX-R-033 / AUTHUX-R-004: first sign-in or expired password -> portal recovery page,
  // in the portal language (ui_locales of the original request, else the LLNG display language).
  const portalCodes = ['zh-CN', 'zh-TW', 'en', 'ja', 'ko', 'fr', 'de', 'es'];
  const recoverLabels = {
    'zh-CN': '首次登录或密码已过期？修改密码', 'zh-TW': '首次登入或密碼已過期？變更密碼',
    en: 'First sign-in or expired password? Change password', ja: '初回ログインまたはパスワードの期限切れ？パスワードを変更',
    ko: '첫 로그인 또는 비밀번호 만료? 비밀번호 변경', fr: 'Première connexion ou mot de passe expiré ? Changer le mot de passe',
    de: 'Erste Anmeldung oder Passwort abgelaufen? Passwort ändern', es: '¿Primer inicio de sesión o contraseña caducada? Cambiar la contraseña',
  };
  const toPortal = tag => {
    const t = (tag || '').replace('_', '-').toLowerCase();
    return portalCodes.find(c => c.toLowerCase() === t)
      || (t === 'zh' || t.startsWith('zh-hans') || t === 'zh-sg' ? 'zh-CN' : t.startsWith('zh-') ? 'zh-TW' : portalCodes.find(c => c === t.split('-')[0]));
  };
  // ui_locales of the protocol request: on the page URL, inside the base64 url parameter, or the form's url field.
  const requestedLanguage = () => {
    const params = new URLSearchParams(location.search);
    let wanted = params.get('ui_locales') || '';
    for (const target of [params.get('url'), document.querySelector('input[name=url]')?.value]) {
      if (wanted || !target) continue;
      try { wanted = new URL(atob(target)).searchParams.get('ui_locales') || ''; } catch (_) {}
    }
    for (const tag of wanted.split(' ')) { const hit = toPortal(tag); if (hit) return hit; }
    return '';
  };
  const portalLanguage = () => requestedLanguage() || toPortal(window.currentLanguage) || toPortal(document.documentElement.lang) || 'en';
  // AUTHUX-R-004: show LLNG in the requested language for this request only (no persistent cookie).
  // Fixed fallback: zh-TW uses zh_TW when LLNG ships it, else zh; other languages LLNG lacks use English.
  const llngLanguage = code => {
    const available = window.availableLanguages || [];
    const wanted = code === 'zh-CN' ? ['zh'] : code === 'zh-TW' ? ['zh_TW', 'zh'] : [code];
    return wanted.find(l => available.includes(l)) || 'en';
  };
  const applyRequestedLanguage = () => {
    const code = requestedLanguage();
    if (!code || typeof window.translatePage !== 'function') return;
    const target = llngLanguage(code);
    if (window.currentLanguage !== target) window.translatePage(target);
  };
  // portal.js chooses the server language in its ready handler; apply the request's language after it.
  window.addEventListener('load', applyRequestedLanguage);
  document.addEventListener('DOMContentLoaded', async () => {
    const password = document.querySelector('form input[name=password]');
    if (!password || document.querySelector('input[name=newpassword]')) return;
    let home = '';
    try { home = (await (await fetch('/static/anas/portal.json', {cache: 'no-store'})).json()).home || ''; } catch (_) { return; }
    if (!/^https:\/\/[^/?#]+\/$/.test(home)) return;
    const code = portalLanguage();
    const link = document.createElement('a');
    link.className = 'anas-portal-recover';
    link.href = home + '?lang=' + encodeURIComponent(code) + '#/recover';
    link.textContent = recoverLabels[code];
    const row = document.createElement('p'); row.className = 'anas-portal-recover-row text-center'; row.append(link);
    password.closest('form').append(row);
  });
  document.addEventListener('DOMContentLoaded', () => {
    const header = document.getElementById('header');
    if (!header) return;
    const button = document.createElement('button');
    button.type = 'button'; button.className = 'anas-theme-toggle';
    const label = () => {
      const zh = (window.currentLanguage || document.documentElement.lang || navigator.language).toLowerCase().startsWith('zh');
      const labels = zh ? {system: '跟随系统', light: '浅色', dark: '深色'} : {system: 'System', light: 'Light', dark: 'Dark'};
      button.textContent = (zh ? '外观：' : 'Appearance: ') + (labels[choice] || labels.system);
      button.setAttribute('aria-label', button.textContent);
      const password = document.querySelector('a[href="#id_1_Password"]');
      const passkey = document.querySelector('a[href="#id_2_Passkey"]');
      if (password) password.textContent = zh ? '密码' : 'Password';
      if (passkey) passkey.textContent = zh ? '通行密钥' : 'Passkey';
    };
    button.addEventListener('click', () => {
      const order = ['system', 'light', 'dark']; choice = order[(order.indexOf(choice) + 1) % order.length];
      try { localStorage.setItem(key, choice); } catch (_) {}
      apply(); label();
    });
    const name = document.createElement('div'); name.className = 'anas-brand-name'; name.textContent = 'ANAS';
    label(); header.append(name, button);
    new MutationObserver(label).observe(document.documentElement, {attributes: true, attributeFilter: ['lang']});
    // Native language switching translates in place without changing html.lang.
    window.jQuery?.(document).ajaxComplete((_event, _response, settings) => {
      if (settings.url.includes('/languages/')) label();
    });
  });
})();
