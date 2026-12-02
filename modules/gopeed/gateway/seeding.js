'use strict';
// No timer, engine URL, persistent client-side config, cookie export or user
// selector. Every native operation is a visible, same-origin user action.
(() => {
  const byId = id => document.getElementById(id);
  const text = id => byId('m-' + id).textContent;
  const status = byId('status'), fields = byId('settings'), tasks = byId('tasks');
  let busy = false;
  const message = key => { status.textContent = text(key); };
  async function request(path, options = {}) {
    const response = await fetch(path, {credentials: 'same-origin', cache: 'no-store', redirect: 'error', signal: AbortSignal.timeout(45000), ...options});
    if (!response.ok) {
      const state = response.headers.get('X-ANAS-Download-State');
      if (response.status === 401) throw Error('expired');
      if (response.status === 403) throw Error(state === 'resume_required' ? 'resume' : 'failed');
      throw Error(state === 'capacity_full' ? 'capacity' : state === 'space_low' ? 'space' : 'failed');
    }
    return response.status === 204 ? null : response.json();
  }
  function valid(v) {
    return v && typeof v.keep === 'boolean' && typeof v.ratio === 'number' && Number.isFinite(v.ratio) && v.ratio >= 0 &&
      Number.isSafeInteger(v.seconds) && v.seconds >= 0 && (v.keep || v.ratio > 0 || v.seconds > 0);
  }
  async function session() {
    const value = await request('/_anas/session');
    if (value.resume_required || value.stop_pending) throw Error('resume');
    if (!/^[A-Za-z0-9_-]{43}$/.test(value.csrf_token)) throw Error('failed');
    return value.csrf_token;
  }
  function clear() { fields.disabled = true; tasks.replaceChildren(); }
  function render(value) {
    if (!valid(value.settings) || !Array.isArray(value.tasks)) throw Error('failed');
    const fragment = document.createDocumentFragment();
    const seen = new Set();
    for (const task of value.tasks) {
      if (!task || typeof task.id !== 'string' || !/^[A-Za-z0-9_-]{1,128}$/.test(task.id) || seen.has(task.id) || typeof task.name !== 'string' || typeof task.uploading !== 'boolean') throw Error('failed');
      seen.add(task.id);
      const row = document.createElement('article'); row.dataset.taskId = task.id;
      const title = document.createElement('h3'); title.textContent = task.name;
      const reason = document.createElement('p'); reason.textContent = text(task.uploading ? 'reason' : 'stopped');
      row.append(title, reason);
      if (task.uploading) {
        const button = document.createElement('button'); button.type = 'button'; button.textContent = text('stop');
        button.addEventListener('click', () => { if (!busy && window.confirm(text('confirm'))) act('stop', task.id); });
        row.append(button);
      }
      fragment.append(row);
    }
    if (!value.tasks.length) { const p = document.createElement('p'); p.textContent = text('empty'); fragment.append(p); }
    byId('keep').checked = value.settings.keep; byId('ratio').value = value.settings.ratio; byId('seconds').value = value.settings.seconds;
    tasks.replaceChildren(fragment); fields.disabled = false;
  }
  async function act(action, id) {
    if (busy) return;
    let settings;
    if (action === 'save') {
      settings = {keep: byId('keep').checked, ratio: byId('ratio').valueAsNumber, seconds: byId('seconds').valueAsNumber};
      if (!valid(settings)) { message('invalid'); return; }
    }
    busy = true; byId('load').disabled = true; clear(); message('loading');
    try {
      const csrf = await session();
      if (action === 'save' || action === 'stop') {
        await request(action === 'save' ? '/_anas/seeding/settings' : '/_anas/seeding/stop', {
          method: action === 'save' ? 'PUT' : 'POST', headers: {'Content-Type': 'application/json', 'X-CSRF-Token': csrf},
          body: JSON.stringify(action === 'save' ? settings : {task_id: id})
        });
      }
      render(await request('/_anas/seeding/state'));
      message(action === 'save' ? 'saved' : 'ready');
    } catch (error) {
      clear(); message(['expired', 'resume', 'capacity', 'space'].includes(error.message) ? error.message : 'failed');
    } finally { busy = false; byId('load').disabled = false; }
  }
  byId('load').addEventListener('click', () => act('load'));
  byId('save').addEventListener('click', () => act('save'));
})();
