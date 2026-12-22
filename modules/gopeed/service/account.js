'use strict';
const byID = id => document.getElementById(id);
const form = document.querySelector('form');
const msg = byID('status');
const fields = form.elements;
const cap = n => n === 0 ? '不限' : String(n);
const summary = p => '下载 ' + cap(p.rate.download) + '，上传 ' + cap(p.rate.upload) + '，并发 ' + p.tasks;
async function request(path, options = {}) {
  const response = await fetch('/_anas/' + path, {cache:'no-store', redirect:'error', ...options});
  if (!response.ok) throw Error(response.status === 400 ? '设置超出上限，请刷新后重新填写。' :
    response.status === 403 ? '请重新登录并确认访问权限。' : '暂时无法确认设置，请刷新。');
  if (response.status !== 204) return response.json();
}
async function load(saved = false) {
  form.hidden = true;
  byID('speed').textContent = '';
  byID('usage').textContent = '';
  try {
    const s = await request('account/state');
    msg.textContent = (saved ? '设置已保存。' : '') + (s.running ? '运行中，当前生效设置为 ' + summary(s.effective) : '实例尚未就绪，查看和修改设置不会启动下载。');
    byID('speed').textContent = s.current ? '当前下载 ' + s.current.download + ' B/s，上传 ' + s.current.upload + ' B/s，正在下载 ' + s.active + ' 个任务' : '当前速度不可用';
    byID('usage').textContent = s.usage?.known ? 'Home 已用 ' + s.usage.used_bytes.toLocaleString() + ' 字节，上限 ' + (s.usage.has_limit ? s.usage.limit_bytes.toLocaleString() + ' 字节' : '不限') : 'Home 用量和上限不可用';
    byID('ceiling').textContent = '管理员上限　' + summary(s.ceiling);
    for (const k of ['download','upload']) {
      fields[k].value = s.selected.rate[k];
      fields[k].max = s.ceiling.rate[k] || 2**50;
    }
    fields.tasks.value = s.selected.tasks;
    fields.tasks.max = s.ceiling.tasks;
    form.hidden = false;
  } catch (e) { msg.textContent = e.message; }
}
form.onsubmit = async e => {
  e.preventDefault();
  const value = {rate:{download:fields.download.valueAsNumber,upload:fields.upload.valueAsNumber},tasks:fields.tasks.valueAsNumber};
  try {
    const session = await request('session');
    await request('account/limit',{method:'POST', headers:{'X-CSRF-Token':session.csrf_token,'Content-Type':'application/json'},body:JSON.stringify(value)});
    await load(true);
  } catch (e) { msg.textContent = e.message; }
};
byID('refresh').onclick = () => load();
load();
