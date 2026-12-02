'use strict';
// A preparation click and a separate send click are the only effect actions.
// History reads never resume preparation or submission. No browser storage.
const $ = id => document.getElementById(id);
const operationPattern = /^verify-[a-f0-9]{32}$/;
const uuidPattern = /^[a-f0-9]{8}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{12}$/;
let language = 'en', generation = 0, busy = false, closed = false, message = 'unavailable';
let setup = null, sources = [], senders = [], consent = null, run = null, canary = null, sendStarted = false;
const controllers = new Set();
const w = key => (setupCanaryWords[language] || setupCanaryWords.en)[key];
const integer = value => Number.isSafeInteger(value) && value > 0;
const time = value => typeof value === 'string' && Number.isFinite(Date.parse(value));
const element = (tag, text) => { const node = document.createElement(tag); node.textContent = text; return node; };
const operation = () => $('operation').value.trim();
function currentConsent() {
  return consent && setup && consent.revision === setup.revision && consent.draft === JSON.stringify(setup.draft) &&
    operation() === consent.operation_id && $('sender').value === consent.senderKey &&
    $('source').value === consent.source_id && $('recipient').value.trim() === consent.recipient && $('consent').checked;
}
function canSend() {
  return !closed && !busy && !sendStarted && currentConsent() && run && canary &&
    run.operation_id === consent.operation_id && canary.operation_id === consent.operation_id &&
    run.revision === consent.revision && run.version === canary.version && run.state === 'waiting-producers' &&
    canary.run_state === 'waiting-producers' && canary.state === 'planned' && Date.parse(run.expires_at) > Date.now();
}
function wipeAuthority() {
  consent = null; run = null; canary = null; senders = []; sources = []; setup = null;
  $('recipient').value = ''; $('consent').checked = false;
}
function validRun(value, expected) {
  return value && value.schema === 'anas.mail-verification-run/v1' && value.verification &&
    value.verification.operation_id === expected && integer(value.verification.version) && integer(value.verification.revision) &&
    value.verification.enabled === false && value.verification.can_enable === false &&
    typeof value.verification.state === 'string' && time(value.verification.created_at) && time(value.verification.expires_at) &&
    Array.isArray(value.verification.steps) && Array.isArray(value.verification.effects);
}
function validCanary(value, expected) {
  const c = value?.canary;
  return value?.schema === 'anas.mail-verification-canary/v1' && c && c.operation_id === expected && integer(c.version) &&
    uuidPattern.test(c.effect_id) && c.historical === true && c.enabled === false && c.can_enable === false &&
    ['planned','started','observed','failed','unknown','cancelled'].includes(c.state) && typeof c.run_state === 'string' &&
    time(c.created_at) && (c.started_at === null || time(c.started_at)) && (c.finished_at === null || time(c.finished_at)) &&
    (!c.smtp || ['accepted','rejected','not-submitted','unknown'].includes(c.smtp.state) && time(c.smtp.started_at) && time(c.smtp.finished_at));
}
function matchingHistory(verification, value) {
  const effects = verification.effects.filter(effect => effect?.kind === 'outbound-canary');
  if (effects.length !== 1 || effects[0].id !== value.effect_id ||
      verification.effects.filter(effect => effect?.id === value.effect_id).length !== 1 ||
      verification.state !== value.run_state) return false;
  // The canary view projects an expired started lease to unknown without
  // rewriting the historical effect row. This projection never enables send.
  return effects[0].state === value.state || effects[0].state === 'started' &&
    value.state === 'unknown' && value.reason === 'effect-outcome-unknown';
}
async function api(path, method = 'GET', body, seconds = 35) {
  const controller = new AbortController(); controllers.add(controller);
  const timer = setTimeout(() => controller.abort(), seconds * 1000);
  try {
    const response = await fetch(path, {method, credentials:'same-origin', cache:'no-store', signal:controller.signal,
      ...(body ? {headers:{'Content-Type':'application/json'}, body:JSON.stringify(body)} : {})});
    if (response.status === 401 || response.status === 403) throw Error('forbidden');
    if (response.status === 409) throw Error('changed');
    if (!response.ok) throw Error(method === 'POST' ? 'unknown' : 'unavailable');
    const raw = await response.text(); if (raw.length > 262144) throw Error('unavailable');
    return JSON.parse(raw);
  } finally { clearTimeout(timer); controllers.delete(controller); }
}
function selection() {
  const sender = senders.find(item => item.key === $('sender').value);
  const sourceID = setup?.draft?.inbound === 'direct' ? '' : $('source').value;
  const source = sources.find(item => item.id === sourceID);
  if (!setup || !integer(setup.revision) || setup.draft?.limits_confirmed !== true || !sender ||
      setup.draft.inbound !== 'direct' && !source || !$('recipient').value.trim() || !$('recipient').checkValidity() || !$('consent').checked) return null;
  return {revision:setup.revision, source_id:sourceID, mailbox_id:sender.mailbox_id, address:sender.address, recipient:$('recipient').value.trim(), senderKey:sender.key, draft:JSON.stringify(setup.draft)};
}
function options(select, rows, empty) {
  const selected = select.value; const first = element('option', empty); first.value = '';
  select.replaceChildren(first, ...rows.map(row => { const item = element('option', row.label); item.value = row.value; return item; }));
  select.value = selected;
}
function resultState() {
  if (!canary) return '';
  if (canary.state === 'observed' && canary.smtp?.state === 'accepted') return 'accepted';
  if (canary.state === 'planned' && canary.run_state === 'waiting-producers') return 'prepared';
  if (canary.state === 'unknown' || canary.smtp?.state === 'unknown' || canary.state === 'started') return 'unknown';
  if (['expired','invalidated','cancelled'].includes(canary.run_state) || canary.state === 'cancelled') return 'expired';
  return 'failed';
}
function render() {
  document.documentElement.lang = language; $('language').value = language; document.title = w('title') + ' · ANAS Mail';
  for (const [id,key] of Object.entries({'language-label':'language',title:'title',intro:'intro',boundary:'boundary',back:'back',load:'load','source-label':'source','sender-label':'sender','recipient-label':'recipient','consent-label':'consent',prepare:'prepare',send:'send',new:'new','history-title':'history','operation-label':'operation',read:'read','history-note':'historyNote',results:'results'})) $(id).textContent = w(key);
  $('back').href = '/setup?lang=' + encodeURIComponent(language) + '#step-verify';
  $('status').textContent = busy ? w('working') : w(message);
  $('draft').textContent = setup ? w('draft') + ' ' + setup.revision : w('saveFirst');
  options($('sender'), senders.map(item => ({value:item.key,label:item.address})), w('chooseSender'));
  options($('source'), setup?.draft?.inbound === 'direct' ? [] : sources.map(item => ({value:item.id,label:item.label})), setup?.draft?.inbound === 'direct' ? w('direct') : w('chooseSource'));
  const locked = closed || busy || !!consent;
  for (const id of ['sender','recipient','consent']) $(id).disabled = locked;
  $('source').disabled = locked || setup?.draft?.inbound === 'direct';
  $('prepare').disabled = closed || busy || !!consent || !selection();
  $('send').disabled = !canSend(); $('new').disabled = closed || busy; $('load').disabled = closed || busy || !!consent;
  $('read').disabled = closed || busy || !operationPattern.test(operation()); $('operation').disabled = closed || busy;
  $('target').textContent = consent ? consent.address + ' → ' + consent.recipient : '';
  $('result').replaceChildren();
  if (canary) {
    const row = (label,value) => $('result').append(element('dt',label),element('dd',value));
    row(w('state'),w(resultState()));
    for (const [key,label] of [['created_at','created'],['started_at','started'],['finished_at','finished']]) {
      row(w(label),time(canary[key]) ? new Date(canary[key]).toLocaleString(language) : w('notObserved'));
    }
    row(w('publicStatus'),w('unverified'));
  }
  $('results').hidden = !(consent && canary);
  if (consent) $('results').href = '/outbound-delivery?mailbox_id=' + encodeURIComponent(consent.mailbox_id) + '&lang=' + encodeURIComponent(language);
}
function fail(error) {
  run = null; canary = null;
  message = ['forbidden','changed'].includes(error.message) ? error.message : 'unknown';
  if (message === 'forbidden') wipeAuthority();
}
async function load() {
  if (closed || busy || consent) return;
  const current = ++generation; busy = true; message = 'unavailable'; wipeAuthority(); render();
  try {
    const values = await Promise.all([api('/api/setup'),api('/api/mailboxes'),api('/api/ingress')]);
    if (closed || current !== generation) return;
    const [settings,mailboxes,ingress] = values;
    if (!settings.state || !integer(settings.state.revision) || settings.enabled !== false || !Array.isArray(mailboxes.mailboxes) || !Array.isArray(ingress.sources)) throw Error('unavailable');
    setup = settings.state;
    if (!uiLanguageChosen && Object.hasOwn(setupCanaryWords,settings.language)) language = settings.language;
    for (const box of mailboxes.mailboxes) {
      if (box.status !== 'ready' || !uuidPattern.test(box.id) || !Array.isArray(box.addresses)) continue;
      for (const address of box.addresses) if (typeof address === 'string' && address.length <= 254 && !senders.some(item => item.mailbox_id === box.id && item.address === address)) senders.push({key:box.id+' '+address,mailbox_id:box.id,address});
    }
    sources = ingress.sources.filter(item => item.mode === 'active' && uuidPattern.test(item.id) && Array.isArray(item.domains)).map(item => ({id:item.id,label:item.domains.join(', ')+' · '+item.id}));
    message = 'ready';
  } catch (error) { if (!closed && current === generation) { wipeAuthority(); message = error.message === 'forbidden' ? 'forbidden' : 'unavailable'; } }
  finally { if (current === generation) { busy = false; render(); } }
}
async function readHistory(current, expected) {
  const encoded = encodeURIComponent(expected);
  const [r,c] = await Promise.all([api('/api/setup/verification?operation_id='+encoded),api('/api/setup/verification/canary?operation_id='+encoded)]);
  if (closed || current !== generation || operation() !== expected) return;
  if (!validRun(r,expected) || !validCanary(c,expected) || r.verification.version !== c.canary.version || !matchingHistory(r.verification,c.canary)) throw Error('unavailable');
  run = r.verification; canary = c.canary;
  if (consent && run.revision !== consent.revision) { consent = null; message = 'changed'; return; }
  message = resultState();
}
async function refreshHistory() {
  if (closed || busy || !operationPattern.test(operation())) return;
  const current = ++generation, expected = operation(); busy = true; run = null; canary = null; render();
  try { await readHistory(current,expected); } catch (error) { if (!closed && current === generation) fail(error); }
  finally { if (current === generation) { busy = false; render(); } }
}
async function prepare() {
  if (closed || busy || consent) return;
  const chosen = selection(); if (!chosen) return;
  const bytes = new Uint8Array(16); crypto.getRandomValues(bytes);
  const id = 'verify-' + Array.from(bytes,value=>value.toString(16).padStart(2,'0')).join(''); bytes.fill(0);
  consent = {...chosen,operation_id:id}; $('operation').value = id; sendStarted = false; run = null; canary = null;
  const current = ++generation; busy = true; render();
  try {
    const reply = await api('/api/setup/verification/canary','POST',{operation_id:id,revision:chosen.revision,source_id:chosen.source_id,mailbox_id:chosen.mailbox_id,address:chosen.address,recipient:chosen.recipient},150);
    if (closed || current !== generation) return;
    if (!validRun(reply,id) || reply.verification.revision !== chosen.revision) throw Error('changed');
    await readHistory(current,id);
  } catch (error) { if (!closed && current === generation) fail(error); }
  finally { if (current === generation) { busy = false; render(); } }
}
async function send() {
  if (!canSend()) { render(); return; }
  const expected = consent.operation_id, effectID = canary.effect_id, version = canary.version, current = ++generation;
  sendStarted = true; busy = true; run = null; canary = null; render();
  try {
    const reply = await api('/api/setup/verification/canary/send','POST',{operation_id:expected,version},150);
    if (closed || current !== generation) return;
    if (!validCanary(reply,expected) || reply.canary.effect_id !== effectID || reply.canary.version < version) throw Error('unknown');
    canary = reply.canary; message = resultState();
  } catch (error) { if (!closed && current === generation) fail(error); }
  finally { if (current === generation) { busy = false; render(); } }
}
function newConsent() {
  if (closed || busy) return;
  ++generation; consent = null; run = null; canary = null; sendStarted = false;
  $('operation').value = ''; $('recipient').value = ''; $('consent').checked = false; message = 'ready'; render();
}
let uiLanguageChosen = false;
const requested = new URLSearchParams(location.search).get('lang');
if (Object.hasOwn(setupCanaryWords,requested)) { language = requested; uiLanguageChosen = true; }
$('language').addEventListener('change',()=>{language=$('language').value;uiLanguageChosen=true;const url=new URL(location.href);url.searchParams.set('lang',language);window.history.replaceState(null,'',url.pathname+url.search);render();});
$('canary-form').addEventListener('submit',event=>event.preventDefault());
for (const id of ['source','sender','recipient','consent']) $(id).addEventListener('input',render);
$('operation').addEventListener('input',()=>{++generation;run=null;canary=null;if(consent&&operation()!==consent.operation_id){consent=null;sendStarted=true;$('recipient').value='';$('consent').checked=false;message='historyOnly';}render();});
$('load').addEventListener('click',load); $('prepare').addEventListener('click',prepare); $('send').addEventListener('click',send); $('read').addEventListener('click',refreshHistory); $('new').addEventListener('click',newConsent);
addEventListener('pagehide',()=>{closed=true;++generation;for(const controller of controllers)controller.abort();controllers.clear();wipeAuthority();$('operation').value='';busy=false;message='expired';render();},{once:true});
render(); void load();
