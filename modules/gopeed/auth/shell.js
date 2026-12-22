'use strict';

// ANAS account menu for the official Gopeed UI and the ANAS pages. It adds a
// visible sign-out and seeding entry. Inside the official UI
// (data-anas-watch), an ended session or a revoked grant moves the whole page
// to ANAS sign-in or recovery; the official password form is disabled by ANAS.
// Known refusals (managed settings, save directory, capacity, space) show a
// short notice. No polling, stored credential, user selector or return URL.
(() => {
  const script = document.currentScript;
  const texts = {
    en: {menu: 'Account', open: 'Gopeed', seeding: 'Seeding controls', signOut: 'Sign out', failed: 'Sign-out failed. Try again.', close: 'Close',
      managed_setting: 'This setting is managed by ANAS and was not saved. Theme and language changes last only until the page reloads.',
      target_denied: 'This save directory is not allowed. Use /downloads (or an approved shared directory) or a folder up to 8 levels below it.',
      capacity_full: 'Download capacity is full. Your tasks are kept; try again after another service becomes idle.',
      space_low: 'Download space is low, so downloads are paused. Free some space or ask your administrator.',
      unavailable: 'Your download service is temporarily unavailable. Your files and tasks are kept; try again shortly.'},
    'zh-CN': {menu: '账户', open: 'Gopeed', seeding: '做种管理', signOut: '退出登录', failed: '退出失败，请重试。', close: '关闭',
      managed_setting: '此设置由 ANAS 统一管理，修改未保存。主题和语言的更改只在刷新页面前有效。',
      target_denied: '不能保存到这个目录。请使用 /downloads（或已授权的公共目录）或其下最多 8 层的子目录。',
      capacity_full: '下载容量已满。任务已保留，请在其他服务空闲后重试。',
      space_low: '下载空间不足，下载已暂停。请清理空间或联系管理员。',
      unavailable: '下载服务暂不可用。文件和任务均已保留，请稍后重试。'},
    'zh-TW': {menu: '帳戶', open: 'Gopeed', seeding: '做種管理', signOut: '登出', failed: '登出失敗，請重試。', close: '關閉',
      managed_setting: '此設定由 ANAS 統一管理，修改未儲存。主題和語言的變更只在重新載入頁面前有效。',
      target_denied: '不能儲存到這個目錄。請使用 /downloads（或已授權的公共目錄）或其下最多 8 層的子目錄。',
      capacity_full: '下載容量已滿。任務已保留，請在其他服務閒置後重試。',
      space_low: '下載空間不足，下載已暫停。請清理空間或聯絡管理員。',
      unavailable: '下載服務暫不可用。檔案和任務均已保留，請稍後重試。'},
  };
  const language = () => {
    for (const raw of navigator.languages || [navigator.language]) {
      const value = String(raw).toLowerCase();
      if (value.startsWith('zh')) return /-(tw|hk|mo|hant)\b/.test(value) ? 'zh-TW' : 'zh-CN';
      if (value.startsWith('en')) return 'en';
    }
    return 'en';
  };
  const text = texts[document.documentElement.lang] || texts[language()];
  const originalFetch = window.fetch.bind(window);
  let leaving = false;
  const leave = target => {
    if (leaving) return;
    leaving = true;
    location.replace(target);
  };
  const sameOrigin = url => {
    try { return new URL(url, location.href).origin === location.origin; } catch { return false; }
  };
  let notice = () => {};
  const observe = (status, state) => {
    if (status === 401) leave('/oidc/login');
    else if (status === 403 && state === 'resume_required') leave('/_anas/recovery');
    else if (status >= 400 && ['managed_setting', 'target_denied', 'capacity_full', 'space_low', 'unavailable'].includes(state)) notice(state);
  };

  if (script && script.hasAttribute('data-anas-watch')) {
    // The official UI uses XHR for its API (and would otherwise switch to its
    // own login route on 401) and fetch for assets.
    const targets = new WeakMap();
    const open = XMLHttpRequest.prototype.open;
    const send = XMLHttpRequest.prototype.send;
    XMLHttpRequest.prototype.open = function (method, url, ...rest) {
      targets.set(this, sameOrigin(url));
      return open.call(this, method, url, ...rest);
    };
    XMLHttpRequest.prototype.send = function (...args) {
      if (targets.get(this)) {
        this.addEventListener('readystatechange', () => {
          if (this.readyState === XMLHttpRequest.HEADERS_RECEIVED) observe(this.status, this.getResponseHeader('X-ANAS-Download-State'));
        });
      }
      return send.apply(this, args);
    };
    window.fetch = async (input, init) => {
      const response = await originalFetch(input, init);
      if (sameOrigin(input instanceof Request ? input.url : input)) observe(response.status, response.headers.get('X-ANAS-Download-State'));
      return response;
    };
  }

  async function signOut(button, status) {
    button.disabled = true;
    status.hidden = true;
    try {
      const options = {credentials: 'same-origin', cache: 'no-store', redirect: 'error', signal: AbortSignal.timeout(15000)};
      const session = await originalFetch('/_anas/session', options);
      if (session.status === 401) { leave('/oidc/login'); return; }
      if (!session.ok) throw Error('session');
      const token = (await session.json()).csrf_token;
      if (typeof token !== 'string' || !/^[A-Za-z0-9_-]{43}$/.test(token)) throw Error('session');
      const response = await originalFetch('/oidc/logout', {...options, method: 'POST', headers: {'X-CSRF-Token': token}});
      if (!response.ok) throw Error('logout');
      const target = new URL((await response.json()).logout_url);
      if (target.protocol !== 'https:') throw Error('logout');
      leaving = true;
      location.assign(target.href);
    } catch {
      status.hidden = false;
      button.disabled = false;
    }
  }

  function mount() {
    const host = document.createElement('div');
    host.setAttribute('data-anas-shell', '');
    const root = host.attachShadow({mode: 'closed'});
    const sheet = new CSSStyleSheet();
    sheet.replaceSync(`
      :host { all: initial; position: fixed; z-index: 2147483647; top: .5rem; left: 50%; transform: translateX(-50%); font: 13px/1.4 system-ui, sans-serif; color-scheme: light dark; }
      .toggle, .menu button, .menu a { font: inherit; color: CanvasText; background: Canvas; border: 1px solid GrayText; border-radius: 1rem; padding: .2rem .8rem; cursor: pointer; text-decoration: none; }
      .toggle { opacity: .8; }
      .toggle:hover, .toggle[aria-expanded="true"] { opacity: 1; }
      .menu { position: absolute; top: 2rem; left: 50%; transform: translateX(-50%); display: grid; gap: .35rem; min-width: 10rem; padding: .5rem; background: Canvas; border: 1px solid GrayText; border-radius: .6rem; box-shadow: 0 .3rem 1rem rgb(0 0 0 / .25); }
      .menu a, .menu button { display: block; text-align: center; border-radius: .4rem; }
      .menu button:disabled { opacity: .55; cursor: not-allowed; }
      .status { margin: 0; color: CanvasText; max-width: 12rem; }
      .notice { position: fixed; top: 2.5rem; left: 50%; transform: translateX(-50%); display: flex; gap: .6rem; align-items: start; width: min(32rem, calc(100vw - 2rem)); box-sizing: border-box; padding: .6rem .8rem; color: CanvasText; background: Canvas; border: 1px solid GrayText; border-inline-start: .25rem solid Highlight; border-radius: .5rem; box-shadow: 0 .3rem 1rem rgb(0 0 0 / .25); }
      .notice p { margin: 0; flex: 1; }
      .notice button { font: inherit; color: CanvasText; background: Canvas; border: 1px solid GrayText; border-radius: .4rem; padding: .1rem .6rem; cursor: pointer; }
      :focus-visible { outline: 2px solid Highlight; outline-offset: 2px; }
      [hidden] { display: none !important; }
    `);
    root.adoptedStyleSheets = [sheet];
    const toggle = document.createElement('button');
    toggle.className = 'toggle';
    toggle.type = 'button';
    toggle.textContent = text.menu;
    toggle.setAttribute('aria-haspopup', 'true');
    toggle.setAttribute('aria-expanded', 'false');
    const menu = document.createElement('div');
    menu.className = 'menu';
    menu.hidden = true;
    const link = (href, label) => { const a = document.createElement('a'); a.href = href; a.textContent = label; return a; };
    const out = document.createElement('button');
    out.type = 'button';
    out.textContent = text.signOut;
    const status = document.createElement('p');
    status.className = 'status';
    status.setAttribute('role', 'status');
    status.textContent = text.failed;
    status.hidden = true;
    menu.append(link('/', text.open), link('/_anas/account', ({en:'Download settings','zh-CN':'下载设置','zh-TW':'下載設定'})[language()]), link('/_anas/seeding', text.seeding), out, status);
    // One notice at a time; the same state is not repeated within 30 s, so
    // the official UI's own polling cannot flood the page.
    const box = document.createElement('div');
    box.className = 'notice';
    box.setAttribute('role', 'status');
    box.hidden = true;
    const words = document.createElement('p');
    const dismiss = document.createElement('button');
    dismiss.type = 'button';
    dismiss.textContent = text.close;
    dismiss.addEventListener('click', () => { box.hidden = true; });
    box.append(words, dismiss);
    const shown = new Map();
    let hide;
    notice = state => {
      const now = Date.now();
      if (now - (shown.get(state) || 0) < 30000) return;
      shown.set(state, now);
      words.textContent = text[state];
      box.hidden = false;
      clearTimeout(hide);
      hide = setTimeout(() => { box.hidden = true; }, 12000);
    };
    const show = visible => { menu.hidden = !visible; toggle.setAttribute('aria-expanded', String(visible)); };
    toggle.addEventListener('click', () => show(menu.hidden));
    out.addEventListener('click', () => signOut(out, status));
    document.addEventListener('keydown', event => { if (event.key === 'Escape') show(false); });
    document.addEventListener('pointerdown', event => { if (!event.composedPath().includes(host)) show(false); }, true);
    root.append(toggle, menu, box);
    document.body.append(host);
  }
  if (document.body) mount(); else document.addEventListener('DOMContentLoaded', mount, {once: true});
})();
