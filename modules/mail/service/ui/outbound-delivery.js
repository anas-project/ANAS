'use strict';
const deliveryElement = id => document.getElementById(id);
const deliveryQuery = new URLSearchParams(location.search);
const deliveryBox = deliveryQuery.get('mailbox_id') || '';
let deliveryLanguage = Object.hasOwn(outboundDeliveryWords, deliveryQuery.get('lang')) ? deliveryQuery.get('lang') : 'en';
let deliveryData = null, deliveryBusy = false, deliveryError = false, deliveryGeneration = 0, deliveryRequest;
const deliveryText = key => outboundDeliveryWords[deliveryLanguage][key] || outboundDeliveryWords[deliveryLanguage].unknown;
function deliveryNode(tag, value) { const e = document.createElement(tag); if (value !== undefined) e.textContent = value; return e; }
function deliveryDate(value) { return typeof value === 'string' && value.length < 64 && Number.isFinite(Date.parse(value)) ? new Date(value).toLocaleString(deliveryLanguage) : deliveryText('unknown'); }
function deliveryFact(list, key, value) { list.append(deliveryNode('dt', deliveryText(key)), deliveryNode('dd', value)); }
const deliveryStates = Object.freeze({unknown:'unknown',queued:'queued',retrying:'retrying','upstream-accepted':'upstream','local-server-accepted':'local','permanent-failure':'permanent'});
const deliveryReasons = Object.freeze({
  'native-birth-bound':'unboundReason','native-birth-unobserved':'unboundReason','native-acceptance-unobserved':'unboundReason','native-already-queued':'unboundReason',
  'native-queue-reused':'reusedReason','native-auth-mismatch':'reusedReason','native-binding-conflict':'conflictReason','native-lifecycle-conflict':'conflictReason','native-result-conflict':'conflictReason',
  'native-source-changed':'gapReason','native-event-gap':'gapReason','native-tracking-limit':'gapReason','native-log-backlog':'gapReason','native-recipient-count-mismatch':'gapReason',
  'native-read-unavailable':'unavailableReason','native-log-unavailable':'unavailableReason','native-response-invalid':'unavailableReason','observation-conflict':'conflictReason','store-unavailable':'unavailableReason',
  'recipient-expansion-unconfirmed':'expandedReason','recipient-unmapped':'expandedReason','duplicate-envelope-recipient':'duplicateReason','queue-removed-without-result':'removedReason',
  'native-queue-accepted':'queued','native-queue-removed':'removed','native-bounce-created':'bounce','upstream-accepted':'upstream','local-server-accepted':'local',
  'temporary-rejection':'retrying','connection-failed':'retrying','permanent-rejection':'permanent','rate-limit-reported':'upstreamReported','account-quota-exhausted-reported':'upstreamReported','native-result-inconsistent':'unknown'
});
function deliveryReason(value) { return deliveryText(Object.hasOwn(deliveryReasons, value) ? deliveryReasons[value] : 'unknown'); }
function safeDeliveryText(value, limit) { return typeof value === 'string' && value.length <= limit && !/[\u0000-\u001f\u007f]/u.test(value) ? value : deliveryText('unknown'); }
function deliveryResponse(value) {
  if (!value || value.schema !== 'anas.mail-outbound-delivery/v1' || !Array.isArray(value.records) || value.records.length > 10 || typeof value.next !== 'string' || (value.next && !/^[a-f0-9-]{36}$/.test(value.next))) throw new Error('unavailable');
  for (const record of value.records) if (!record || !Array.isArray(record.recipients) || record.recipients.length < 1 || record.recipients.length > 1000) throw new Error('unavailable');
  return value;
}
function renderOutboundDelivery() {
  document.documentElement.lang = deliveryLanguage; document.title = deliveryText('title');
  for (const [id,key] of [['title','title'],['description','intro'],['scope','scope'],['home','home'],['refresh','refresh'],['more','more']]) deliveryElement(id).textContent = deliveryText(key);
  deliveryElement('home').href = '/?lang=' + encodeURIComponent(deliveryLanguage);
  deliveryElement('language').value = deliveryLanguage; deliveryElement('refresh').disabled = deliveryBusy;
  deliveryElement('status').textContent = deliveryBusy ? deliveryText('loading') : deliveryError ? deliveryText('unavailable') : '';
  deliveryElement('observation').replaceChildren(); deliveryElement('records').replaceChildren();
  deliveryElement('more').hidden = !deliveryData?.next; deliveryElement('more').disabled = deliveryBusy;
  if (!deliveryData) return;
  const observation = ['fresh','stale','unknown'].includes(deliveryData.observation) ? deliveryData.observation : 'unknown';
  deliveryFact(deliveryElement('observation'), 'status', deliveryText(observation));
  deliveryFact(deliveryElement('observation'), 'lastObserved', deliveryDate(deliveryData.last_success));
  if (deliveryData.reason) deliveryElement('observation').append(deliveryNode('dd', deliveryReason(deliveryData.reason)));
  if (deliveryData.has_more === true) deliveryElement('observation').append(deliveryNode('dd', deliveryText('backlog')));
  if (!deliveryData.records.length) deliveryElement('records').append(deliveryNode('p', deliveryText('empty')));
  for (const record of deliveryData.records) {
    const card = deliveryNode('article'); card.className = 'mailbox';
    const facts = deliveryNode('dl');
    deliveryFact(facts, 'from', safeDeliveryText(record.envelope_from,320));
    deliveryFact(facts, 'authorized', deliveryDate(record.authorized_at));
    deliveryFact(facts, 'localAccepted', deliveryDate(record.native_accepted_at));
    deliveryFact(facts, 'removed', deliveryDate(record.native_removed_at));
    deliveryFact(facts, 'bounce', deliveryDate(record.bounce_created_at));
    card.append(facts);
    if (record.coverage !== 'continuous') card.append(deliveryNode('p', deliveryReason(record.reason)));
    const list = deliveryNode('ol');
    for (const recipient of record.recipients) {
      const item = deliveryNode('li'), details = deliveryNode('dl');
      deliveryFact(details,'recipient',safeDeliveryText(recipient.address,320));
      deliveryFact(details,'status',deliveryText(Object.hasOwn(deliveryStates,recipient.state) ? deliveryStates[recipient.state] : 'unknown'));
      deliveryFact(details,'observedAt',deliveryDate(recipient.native_at));
      const code = Number.isInteger(recipient.smtp_code) && [2,4,5].includes(Math.floor(recipient.smtp_code/100)) && recipient.smtp_code <= 599 ? String(recipient.smtp_code) : deliveryText('unknown');
      const enhanced = typeof recipient.enhanced_status === 'string' && /^[245]\.[0-9]{1,3}\.[0-9]{1,3}$/.test(recipient.enhanced_status) ? recipient.enhanced_status : deliveryText('unknown');
      deliveryFact(details,'reply',code + ' / ' + enhanced);
      deliveryFact(details,'category',recipient.classification === 'upstream-reported' ? deliveryText('upstreamReported') : recipient.classification === 'native-result' ? deliveryText('nativeOnly') : deliveryText('unknown'));
      item.append(details,deliveryNode('p',deliveryReason(recipient.reason)));list.append(item);
    }
    card.append(list);deliveryElement('records').append(card);
  }
}
async function loadOutboundDelivery(before = '') {
  if (deliveryBusy) return;
  deliveryBusy = true; deliveryError = false; deliveryData = null;
  const generation = ++deliveryGeneration; deliveryRequest = new AbortController(); renderOutboundDelivery();
  try {
    if (!/^[a-f0-9-]{36}$/.test(deliveryBox)) throw new Error('unavailable');
    const query = new URLSearchParams({mailbox_id:deliveryBox}); if (before) query.set('before',before);
    const response = await fetch('/api/outbound-delivery?' + query, {method:'GET',credentials:'same-origin',cache:'no-store',signal:AbortSignal.any([deliveryRequest.signal,AbortSignal.timeout(25000)])});
    if (!response.ok) { await response.text(); throw new Error('unavailable'); }
    const value = deliveryResponse(await response.json()); if (generation !== deliveryGeneration) return; deliveryData = value;
  } catch { if (generation === deliveryGeneration) { deliveryData = null; deliveryError = true; } }
  finally { if (generation === deliveryGeneration) {deliveryBusy = false;deliveryRequest = null;renderOutboundDelivery();} }
}
deliveryElement('refresh').addEventListener('click', () => loadOutboundDelivery());
deliveryElement('more').addEventListener('click', () => { const next=deliveryData?.next; if(next) loadOutboundDelivery(next); });
deliveryElement('language').addEventListener('change', () => {const value=deliveryElement('language').value;if(Object.hasOwn(outboundDeliveryWords,value)){deliveryLanguage=value;const url=new URL(location.href);url.searchParams.set('lang',value);history.replaceState(null,'',url.pathname+url.search);renderOutboundDelivery();}});
window.addEventListener('pagehide', () => {++deliveryGeneration;deliveryRequest?.abort();deliveryData=null;deliveryBusy=false;renderOutboundDelivery();});
renderOutboundDelivery();loadOutboundDelivery();
