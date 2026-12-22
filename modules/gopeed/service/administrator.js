'use strict';
const message = document.querySelector('#message');
const main = document.querySelector('#owners');
async function request(path, options) {
  const response = await fetch('/_anas/' + path, options);
  if (response.status === 401 || response.status === 403) main.replaceChildren();
  if (!response.ok) throw Error(response.status === 403 ? '没有管理权限或登录已失效。' :
    response.status === 409 ? '实例未运行，未执行暂停。' : '操作未能确认，请刷新后重试。');
  return response.status === 204 ? null : response.json();
}
async function change(action, owner, limit) {
  try {
    const session = await request('session');
    await request('admin/' + action, {method: 'POST', headers: {
      'X-CSRF-Token': session.csrf_token, 'Content-Type': 'application/json'
    }, body: JSON.stringify({owner, limit})});
    await load(action === 'pause' ? '已请求暂停，用户可自行继续。' : '个人限额已保存，运行中的引擎会在下一次调速时更新。');
  } catch (e) { message.textContent = e.message; }
}
function rates(value) { return value ? '下载 ' + value.download + '，上传 ' + value.upload : '暂无数据'; }
async function load(status = '') {
  main.replaceChildren();
  message.textContent = '正在核验权限并读取状态…';
  try {
    for (const row of await request('admin/state')) {
      const section = document.createElement('section');
      const add = (tag, title) => {
        const el = document.createElement(tag);
        el.textContent = title;
        section.append(el);
        return el;
      };
      add('h2', '用户 ' + row.owner.slice(0, 8));
      add('code', row.owner);
      add('p', row.running ? '运行中' : '未运行或尚未确认就绪').className = 'brand';
      if (row.running) {
        add('div', '当前速度　' + rates(row.current));
        add('div', '生效限额　' + rates(row.effective));
      }
      const usage = add('p', 'Home 用量和上限尚未查询');
      const inspect = add('button', '查看 Home 用量');
      inspect.className = 'secondary';
      inspect.onclick = async () => {
        inspect.disabled = true;
        usage.textContent = '正在读取 Home 用量…';
        try {
          const u = await request('admin/usage?owner=' + encodeURIComponent(row.owner));
          usage.textContent = u.known ? 'Home 已用 ' + u.used_bytes.toLocaleString() + ' 字节，上限 ' + (u.has_limit ? u.limit_bytes.toLocaleString() + ' 字节' : '不限') : 'Home 用量和上限不可用';
        } catch (e) { usage.textContent = e.message; }
        finally { inspect.disabled = false; }
      };
      const controls = add('div', '');
      controls.className = 'actions';
      const field = (title, value) => {
        const label = add('label', title);
        controls.append(label);
        const input = document.createElement('input');
        Object.assign(input, {type: 'number', min: '0', step: '1', required: true, value});
        label.append(input);
        return input;
      };
      const down = field('下载上限 ', row.limit.download);
      const up = field('上传上限 ', row.limit.upload);
      const save = add('button', '保存限额');
      save.onclick = () => {
        if (down.reportValidity() && up.reportValidity())
          change('limit', row.owner, {download: down.valueAsNumber, upload: up.valueAsNumber});
      };
      const pause = add('button', '暂停全部下载');
      pause.className = 'secondary';
      controls.append(save, pause);
      pause.disabled = !row.running;
      pause.onclick = () => change('pause', row.owner);
      main.append(section);
    }
    message.textContent = status || (main.children.length ? '' : '暂无已登记的实例。');
  } catch (e) { message.textContent = e.message; }
}
document.querySelector('#reload').onclick = () => load();
load();
