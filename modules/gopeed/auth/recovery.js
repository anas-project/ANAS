'use strict';

// Same-origin authorization requests only. No engine request, automatic
// resume, timer, credential storage, user selector or external return URL.
(() => {
  const resume = document.getElementById('resume');
  const check = document.getElementById('check');
  const open = document.getElementById('open');
  const login = document.getElementById('login');
  const status = document.getElementById('status');
  // While recovery is outstanding the seeding page would only show this page
  // again, so its link appears once access is ready.
  const seeding = document.getElementById('seeding');
  let csrf = null;
  let busy = false;

  const message = key => { status.textContent = document.getElementById('message-' + key).textContent; };
  const reset = () => {
    csrf = null;
    resume.disabled = true;
    resume.hidden = false;
    open.hidden = true;
    seeding.hidden = true;
    login.hidden = true;
  };
  async function session() {
    reset();
    const response = await fetch('/_anas/session', {credentials: 'same-origin', cache: 'no-store', redirect: 'error', signal: AbortSignal.timeout(15000)});
    if (response.status === 401) { login.hidden = false; message('expired'); return; }
    if (!response.ok) throw Error('unavailable');
    const value = await response.json();
    if (typeof value.stop_pending !== 'boolean' || typeof value.resume_required !== 'boolean' ||
        typeof value.csrf_token !== 'string' || !/^[A-Za-z0-9_-]{43}$/.test(value.csrf_token)) throw Error('invalid state');
    if (value.stop_pending) { message('pending'); return; }
    if (value.resume_required) { csrf = value.csrf_token; resume.disabled = false; message('consent'); return; }
    resume.hidden = true;
    open.hidden = false;
    seeding.hidden = false;
    message('ready');
  }
  async function act(confirm) {
    if (busy || (confirm && !csrf)) return;
    busy = true;
    resume.disabled = true;
    check.disabled = true;
    message('loading');
    try {
      if (confirm) {
        const token = csrf;
        reset();
        const response = await fetch('/_anas/resume', {method: 'POST', credentials: 'same-origin', cache: 'no-store', redirect: 'error',
          headers: {'X-CSRF-Token': token}, signal: AbortSignal.timeout(15000)});
        if (response.status === 401) { login.hidden = false; message('expired'); return; }
        if (response.status !== 204) throw Error('not confirmed');
      }
      // Recheck after success: a new revocation must not be presented as ready.
      await session();
    } catch {
      reset();
      message('unavailable');
    } finally {
      check.disabled = false;
      busy = false;
    }
  }
  resume.addEventListener('click', () => act(true));
  check.addEventListener('click', () => act(false));
  act(false);
})();
