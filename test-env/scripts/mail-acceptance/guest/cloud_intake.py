#!/usr/bin/env python3
# TEST_CASES: MAILMOD-T-129, MAILMOD-T-130, MAILMOD-T-131, MAILMOD-T-132
"""MAILMOD-T-129: Worker/R2 public rules, envelope binding, offline retention and final receipts.

Covers the Worker/R2 half of MAILMOD-R-039, R-040, R-041, R-057, R-059 and R-060 on a formal install.
Runs as root inside a group VM booted from a Mail baseline, with guest networking on. Steps:
  1. as in T-124: seed the administrator `nan_mail_user`, replace the direct-receipt
     declaration, install Worker/R2 source A, save its address and activate it; record every
     Cloudflare rule this source does not manage
  2. alias.add and additional.create: Mail creates one managed rule per new address
  3. envelope binding: a message whose envelope goes to the additional address but whose
     To/Cc/Received/Delivered-To name other addresses lands only in the additional box; a
     message to the alias carried as a Bcc (header To: names the additional address) lands
     only in the own box. The Worker records the envelope recipient as accepted_address
  4. alias.remove: the managed rule is deleted and the Worker binding closed. A leftover rule
     for the removed alias, made by the test as if cleanup had failed, is not touched by Mail,
     and a public message to the alias is refused at SMTP; the primary address still receives
  5. alias.add again: report the unmanaged conflict. Remove the test rule, then verify recovery
  6. add an alias and immediately restart Mail. Add another alias while publication is paused.
     Reverify the primary on the new runtime, then check each alias has one rule to the same Worker
  7. with Mail stopped, the Worker retains two messages and rules stay unchanged. Exclude
     the first target from its local binding, then start Mail. The primary still receives.
     Verify isolation and the administrator's error history, restore the binding and verify
     one delivery to the original additional box. Restart again and check for duplicates
  8. the final receipt is idempotent at the Worker: the same receipt again is accepted, a
     receipt with a different digest is refused (409)
  9. rules this source does not manage are unchanged at the end
Cloud resources created here are removed by the runner after the VM stops (groups.py).
Writes JSON evidence under argv[1]; reads Cloudflare tokens from argv[2] (removed afterwards).
"""
import hashlib
import json
import re
import secrets
import smtplib
import ssl
import subprocess
import sys
import time
import traceback
import urllib.error
import urllib.request
import uuid
from pathlib import Path

import source_enable as se
import source_switch as sw
import transfer as t

DOMAIN = t.DOMAIN
USERNAME = se.USERNAME
GIB = 1024 ** 3


# -- Cloudflare ------------------------------------------------------------------
def cf(method, path, body=None):
    token = (se.CF / 'cf-routing-token').read_text().strip()
    req = urllib.request.Request(f'https://api.cloudflare.com/client/v4/zones/{se.ZONE}/email/routing/rules{path}',
                                 method=method, data=None if body is None else json.dumps(body).encode(),
                                 headers={'Authorization': f'Bearer {token}', 'Content-Type': 'application/json'})
    try:
        with urllib.request.urlopen(req, timeout=30) as r:
            return r.status, json.load(r)
    except urllib.error.HTTPError as e:
        return e.code, json.loads(e.read() or b'{}')


def managed_prefix(source):
    return f'ANAS Mail {source["id"]}/'


def rule_view(r):
    return {'id': r['id'], 'name': r.get('name'), 'enabled': r.get('enabled'), 'priority': r.get('priority'),
            'matchers': r.get('matchers'), 'actions': r.get('actions')}


def foreign_rules(source):
    """Every rule this source does not manage, comparable across reads."""
    return sorted((rule_view(r) for r in sw.cf_rules('routing') if not str(r.get('name', '')).startswith(managed_prefix(source))),
                  key=lambda r: r['id'])


def managed_rules(source, address):
    return [rule_view(r) for r in sw.cf_rules('routing')
            if str(r.get('name', '')).startswith(managed_prefix(source))
            and any(m.get('value') == address for m in r.get('matchers', []))]


def one_rule(source, address, label):
    seen = {}

    def probe():
        found = seen['last'] = managed_rules(source, address)
        return found if len(found) == 1 and found[0]['enabled'] else None
    try:
        found = t.wait(f'one managed rule for {address} ({label})', probe, 600, 10)
    except t.Failed as e:
        raise t.Failed(f'{e}; managed rules seen last: {seen.get("last")}; operations: {rule_operations(address)}')
    return found[0]


def no_rule(source, address, label):
    t.wait(f'no managed rule for {address} ({label})', lambda: managed_rules(source, address) == [], 600, 10)


# -- Worker reader API -----------------------------------------------------------
def credentials(source_id):
    """The source's reader token as Mail got it; never written to evidence."""
    # The Mail image has no shell tools: read the bind mount's host side.
    mounts = json.loads(subprocess.run(['docker', 'inspect', '--format', '{{json .Mounts}}', t.PREFIX + 'mail'],
                                       capture_output=True, check=True, timeout=30).stdout)
    host_dir = next(m['Source'] for m in mounts if m['Destination'] == '/run/anas/mail-identity')
    out = (Path(host_dir) / 'config.json').read_bytes()
    return next(s['credentials'] for s in json.loads(out)['Sources'] if s['id'] == source_id)


def worker(source, method, path, body=None, *, raw_body=False):
    token = credentials(source['id'])['reader']
    req = urllib.request.Request(source['origin'] + path, method=method,
                                 data=None if body is None else json.dumps(body).encode(),
                                 headers={'Authorization': f'Bearer {token}', 'Content-Type': 'application/json',
                                          # Cloudflare refuses the default Python-urllib agent (error 1010).
                                          'User-Agent': 'anas-mail-acceptance/1'})
    try:
        with urllib.request.urlopen(req, timeout=30) as r:
            status, raw = r.status, r.read()
    except urllib.error.HTTPError as e:
        status, raw = e.code, e.read()
    if raw_body:
        return status, raw
    try:
        return status, json.loads(raw or b'{}')
    except ValueError:
        return status, {'non_json': raw[:300].decode(errors='replace')}


def worker_messages(source):
    out, cursor = [], None
    while True:
        status, page = worker(source, 'GET', '/v1/messages?limit=20' + (f'&cursor={urllib.request.quote(cursor)}' if cursor else ''))
        t.require(status == 200, f'worker list {status}: {page}')
        out += page['messages']
        cursor = page.get('cursor')
        if not cursor:
            return out


def worker_message(source, message_id, mailbox_id):
    status, value = worker(source, 'GET', f'/v1/messages/{message_id}?target={mailbox_id}')
    t.require(status == 200, f'worker message {status}: {value}')
    return value['message']


# -- SMTP to the public MX -------------------------------------------------------
def message(envelope_to, subject, headers):
    head = ''.join(f'{k}: {v}\r\n' for k, v in headers)
    return (f'From: <{envelope_to}>\r\n{head}Subject: {subject}\r\n'
            f'Message-ID: <{uuid.uuid4()}@acceptance.invalid>\r\n'
            f'Date: {time.strftime("%a, %d %b %Y %H:%M:%S +0000", time.gmtime())}\r\n'
            f'MIME-Version: 1.0\r\nContent-Type: text/plain; charset=utf-8\r\n\r\nANAS T-129 {subject}\r\n').encode()


def submit(rcpt, raw):
    """One SMTP transaction to the public MX: ('accepted'|'refused', detail)."""
    last = None
    for mx, addresses in sw.public_mx():
        for ip in addresses:
            try:
                smtp = smtplib.SMTP(timeout=60, local_hostname=f'mailstore.{DOMAIN}')
                smtp.connect(ip, 25)
                smtp._host = mx
                smtp.starttls(context=ssl.create_default_context())
                smtp.ehlo()
                smtp.sendmail(rcpt, [rcpt], raw)
                smtp.quit()
                return 'accepted', {'mx': mx, 'ip': ip}
            except smtplib.SMTPRecipientsRefused as e:
                return 'refused', {'stage': 'rcpt', 'reply': str(list(e.recipients.values())[0])}
            except smtplib.SMTPDataError as e:
                if 500 <= e.smtp_code < 600:
                    return 'refused', {'stage': 'data', 'code': e.smtp_code, 'reply': e.smtp_error.decode(errors='replace')}
                last = repr(e)
            except (OSError, smtplib.SMTPException) as e:
                last = repr(e)
    return 'error', {'last': last}


def send_ok(rcpt, subject, headers=()):
    deadline = time.monotonic() + 300
    while True:
        outcome, detail = submit(rcpt, message(rcpt, subject, headers))
        if outcome == 'accepted':
            return {'rcpt': rcpt, 'subject': subject, **detail}
        # 550 before a new rule propagates; a transient error: retry
        t.require(time.monotonic() < deadline, f'public send to {rcpt}: {outcome} {detail}')
        time.sleep(20)


def box_rows(mailbox_id):
    return t.sql_json("SELECT m.id, m.message_id, m.mailbox_id::text, b.address, m.phase, m.native_state, m.sha256, "
                      "m.acknowledged_at IS NOT NULL AS acked, m.completed_at IS NOT NULL AS completed "
                      "FROM mail.ingress_message m JOIN mail.ingress_binding b ON b.id=m.binding_id "
                      f"WHERE m.mailbox_id='{mailbox_id}' ORDER BY m.created_at")


def all_rows():
    return int(t.sql('SELECT count(*) FROM mail.ingress_message'))


def new_row(mailbox_id, before, label, timeout=600):
    rows = t.wait(label, lambda: (lambda r: r if len(r) > len(before) else None)(box_rows(mailbox_id)), timeout, 10)
    known = {r['id'] for r in before}
    fresh = [r for r in rows if r['id'] not in known]
    t.require(len(fresh) == 1, f'{label}: exactly one new row {fresh}')
    return fresh[0]


def completed(row_id, label):
    return t.wait(label, lambda: (lambda r: r[0] if r and r[0]['completed'] else None)(t.sql_json(
        "SELECT id, message_id, mailbox_id::text, phase, native_state, sha256, acknowledged_at IS NOT NULL AS acked, "
        f"completed_at IS NOT NULL AS completed FROM mail.ingress_message WHERE id='{row_id}'")), 600, 10)


# -- Offline reception and unconfirmed targets (both providers) ------------------
def poll_report(source, episode=None):
    """Verify what the administrator sees, including recovery of the same episode."""
    admin = se.fresh_admin()
    sid, generation = source['id'], source['generation']
    current = next(s for s in se.call(admin, '/api/ingress')['sources']
                   if s['id'] == sid and s['generation'] == generation)
    code = 'source-binding-unconfirmed'
    error = current['local']['poll_error']
    t.require(error == (code if episode is None else ''), f'poll error: {error}')
    page = se.call(admin, f'/api/ingress/history?source_id={sid}&generation={generation}&limit=100')
    entries = [e for e in page['entries'] if e['source_id'] == sid and e['generation'] == generation
               and e['subject_kind'] == 'poll' and e['stage'] == 'list' and e['category'] == code
               and (e['recovered_at'] is None if episode is None else e['id'] == episode)]
    t.require(len(entries) == 1 and entries[0]['observations'] >= 1, f'poll history: {entries}')
    if episode is not None:
        t.require(entries[0]['recovered_at'] and entries[0]['recovery_stage'] == 'list', f'not recovered: {entries}')
    return entries[0]


def wait_failure(revision, check, reason):
    admin = se.fresh_admin()

    def probe():
        result = se.verify(admin, revision)
        item = next(c for c in result['checks'] if c['id'] == check)
        if item['state'] == 'failed' and item['reason'] == reason:
            t.require(result['inbound_enabled'] is False, f'{reason} must prevent inbound readiness')
            return item
    return t.wait(f'{check} reports {reason}', probe, 300, 10)


def wait_mail_http(label):
    # Background polling may complete before the reverse proxy routes browser logins.
    session = t.Session([])
    t.SESSIONS.append((label, session))
    t.wait('Mail HTTP route after restart', lambda: se.call_ok(session, '/healthz'), 300, 5)
    t.require(session.calls[-1]['response'].get('status') == 'foundation-running', 'Mail health response')


def offline_recovery(source, primary, own_box, extra, extra_box, tag, *, check_rules=False):
    """Temporarily exclude one real sequence from the disposable NAS's local binding."""
    instance = Path('/var/lib/cloud/data/instance-id').read_text().strip()
    t.require(t.PREFIX == 'acc_' and re.fullmatch(r'anas-mail-acc-[a-f0-9]{8}', instance),
              'binding fault requires a disposable Mail acceptance VM')
    t.require(re.fullmatch(r'extra-[a-f0-9]{6}@[a-z0-9.-]+', extra) and extra_box != own_box,
              'dedicated additional test address')
    scope = f"source_id='{uuid.UUID(source['id'])}' AND generation='{uuid.UUID(source['generation'])}'"
    rules_before = sorted((rule_view(r) for r in sw.cf_rules('routing')), key=lambda r: r['id']) if check_rules else []
    known = {m['metadata']['message_id'] for m in worker_messages(source)}
    own_before, extra_before, total = box_rows(own_box), box_rows(extra_box), all_rows()
    marker = f'unconfirmed-{tag}'

    def send_offline(address, mailbox, subject, headers=()):
        sent = send_ok(address, subject, headers)
        kept = t.wait(f'{address} kept while Mail is offline', lambda: [
            m for m in worker_messages(source) if m['metadata']['message_id'] not in known
            and m['metadata']['accepted_address'] == address], 300, 10)
        t.require(len(kept) == 1 and not kept[0].get('delivery') and kept[0]['bytes'] > 0
                  and kept[0]['metadata']['mailbox_id'] == mailbox, f'kept {kept}')
        t.check('source retained the offline message and target', sent=sent, kept=kept[0])
        return kept[0]

    def delivered(message, mailbox, before):
        meta = message['metadata']
        row = new_row(mailbox, before, f'{meta["accepted_address"]} pulled after Mail started', timeout=1100)
        t.require(row['message_id'] == meta['message_id'] and row['address'] == meta['accepted_address'],
                  f'expected envelope recipient and message: {row}')
        done = completed(row['id'], 'offline message acknowledged and complete')
        t.require(done['acked'] and done['native_state'] in ('stored', 'processed')
                  and (not meta['sha256'] or done['sha256'] == meta['sha256']), f'NAS state {done}')
        record = worker_message(source, done['message_id'], mailbox)
        receipt = record.get('delivery') or {}
        t.require(receipt.get('receipt_id') == done['id'] and receipt['sha256'] == done['sha256'],
                  f'final receipt {receipt} for {done}')
        return done, record

    def maildir_copies():
        return t.sh(['docker', 'exec', t.PREFIX + 'mail_dms', 'find', '/var/mail', '-type', 'f',
                     '(', '-path', '*/cur/*', '-o', '-path', '*/new/*', ')',
                     '-exec', 'grep', '-lF', '--', marker, '{}', ';']).splitlines()

    restore = None
    subprocess.run(['docker', 'stop', '-t', '30', t.PREFIX + 'mail'], check=True, timeout=120)
    try:
        try:
            held = send_offline(extra, extra_box, marker, [('To', f'<{primary}>')])
            valid = send_offline(primary, own_box, f'offline-{tag}')
            seq, meta = held['sequence'], held['metadata']
            t.require(0 < seq < valid['sequence'], 'unconfirmed target precedes the valid one')
            time.sleep(180)
            if check_rules:
                rules = sorted((rule_view(r) for r in sw.cf_rules('routing')), key=lambda r: r['id'])
                t.require(rules == rules_before, 'Cloudflare rules unchanged while NAS is offline')
                t.check('Cloudflare rules unchanged while NAS is offline', rules=len(rules))
            t.require(all_rows() == total, 'neither message imported while offline')
            cursor = t.sql(f"SELECT 'saved-' || cursor FROM mail.ingress_poll WHERE {scope}")
            t.require(cursor, 'durable poll cursor before injection')
            binding = t.sql(f"SELECT id FROM mail.ingress_binding WHERE {scope} AND address='{extra}' "
                            f"AND mailbox_id='{uuid.UUID(extra_box)}' AND claim_version='{uuid.UUID(meta['claim_version'])}' "
                            f"AND closed_sequence IS NULL AND first_sequence<={int(seq)}")
            t.require(re.fullmatch('[a-f0-9]{64}', binding), 'one matching open binding')
            update = f"UPDATE mail.ingress_binding SET closed_sequence={{}} WHERE id='{binding}' AND closed_sequence {{}}"
            t.require(t.sql(update.format(int(seq) - 1, 'IS NULL')) == 'UPDATE 1', 'exclude only the held sequence')
            restore = update.format('NULL', f'= {int(seq) - 1}')
        finally:
            subprocess.run(['docker', 'start', t.PREFIX + 'mail'], check=True, timeout=120)

        done, record = delivered(valid, own_box, own_before)
        t.wait('poll reports the unconfirmed target', lambda: t.sql(
            f"SELECT last_error FROM mail.ingress_poll WHERE {scope}") == 'source-binding-unconfirmed', 180, 5)
        t.require(t.sql(f"SELECT 'saved-' || cursor FROM mail.ingress_poll WHERE {scope}") == cursor,
                  'poll cursor held')
        wait_mail_http('offline-restart')
        episode = poll_report(source)
        original = worker_message(source, meta['message_id'], extra_box)
        status, raw = worker(source, 'GET', f'/v1/messages/{meta["message_id"]}/raw?target={extra_box}', raw_body=True)
        t.require(not original.get('delivery') and original['metadata'] == meta and status == 200
                  and len(raw) == held['bytes'] and marker.encode() in raw,
                  'unacknowledged original and target remain readable at source')
        t.require(all_rows() == total + 1 and len(box_rows(extra_box)) == len(extra_before) and not maildir_copies(),
                  'unconfirmed message neither queued nor delivered, including to the header To mailbox')
        t.check('unconfirmed target held without ACK or delivery, later valid message delivered, cursor held',
                sequence=seq, original_bytes=len(raw), original_sha256=hashlib.sha256(raw).hexdigest(),
                history=episode, valid=done, receipt=record['delivery'])
    finally:
        if restore:
            t.require(t.sql(restore) == 'UPDATE 1', 'restore the exact binding and sequence boundary')

    recovered, final = delivered(held, extra_box, extra_before)
    t.require(recovered['sha256'] == hashlib.sha256(raw).hexdigest(), 'delivered the retained original intact')
    t.wait('successful poll after restoring the binding', lambda: t.sql(
        f"SELECT last_error='' FROM mail.ingress_poll WHERE {scope}") == 't', 180, 5)
    history = poll_report(source, episode['id'])
    subprocess.run(['docker', 'restart', '-t', '30', t.PREFIX + 'mail'], check=True, timeout=180)
    # Count two actual successes after restart, even if retries delayed the next poll.
    since = t.sql('SELECT clock_timestamp()')
    polls = []
    for _ in range(2):
        since = t.wait('successful poll after restart', lambda: t.sql(
            f"SELECT last_success FROM mail.ingress_poll WHERE {scope} "
            f"AND last_error='' AND last_success>'{since}'::timestamptz"), 300, 5)
        polls.append(since)
    copies = maildir_copies()
    t.require(len(copies) == 1 and t.old_store_of(extra_box) in Path(copies[0]).parts,
              'one DMS copy in the additional box')
    t.require(all_rows() == total + 2 and len(box_rows(own_box)) == len(own_before) + 1
              and len(box_rows(extra_box)) == len(extra_before) + 1, 'neither message imported again after restart')
    t.check('restored envelope target delivered once, error cleared, no reimport after restart and two polls',
            recovered=recovered, receipt=final['delivery'], history=history, dms_copies=len(copies), successful_polls=polls)
    return done, record


# -- address writes --------------------------------------------------------------
def address_write(anchor, action, address, mailbox_id=None):
    admin = se.fresh_admin()
    view = se.call(admin, '/api/addresses?owner=' + anchor)['view']
    body = {'operation_id': str(uuid.uuid4()), 'version': view['version'], 'action': action, 'address': address}
    if mailbox_id:
        body['mailbox_id'] = mailbox_id
    value = se.call(admin, '/api/addresses?owner=' + anchor, body)
    t.require(value.get('directory') == 'saved', f'{action} {address}: {value}')
    return admin, value


def rule_operations(address):
    return t.sql_json("SELECT action, state, last_error FROM mail.cloudflare_rule_operation "
                      f"WHERE address='{address}' ORDER BY created_at")


def dump_failure():
    """Rule rows, ingress rows and the Mail log for diagnosis; logs roll."""
    rows = {}
    for name, query in [('rules', 'SELECT * FROM mail.cloudflare_rule'),
                        ('publication', 'SELECT source_id, policy, publication_state, publication_reason, '
                                        'publication_expires_at FROM mail.ingress_source_activation'),
                        ('rule_operations', 'SELECT * FROM mail.cloudflare_rule_operation ORDER BY created_at'),
                        ('bindings', 'SELECT * FROM mail.ingress_binding'),
                        ('poll', 'SELECT source_id,generation,last_success,last_error FROM mail.ingress_poll'),
                        ('poll_history', "SELECT id,stage,category,observations,recovered_at,recovery_stage "
                                         "FROM mail.ingress_observation WHERE subject_kind='poll'"),
                        ('messages', 'SELECT id,message_id,mailbox_id,phase,native_state,attempts,last_error,created_at '
                                     'FROM mail.ingress_message')]:
        try:
            rows[name] = t.sql_json(query)
        except Exception as e:
            rows[name] = f'unavailable: {e}'
    (t.OUT / 'failure-rows.json').write_text(json.dumps(rows, indent=1, default=str))
    r = subprocess.run(['docker', 'logs', '--tail', '3000', t.PREFIX + 'mail'], capture_output=True, text=True, timeout=60)
    (t.OUT / 'mail-log.txt').write_text(r.stdout + r.stderr)


def main():
    t.OUT.mkdir(parents=True, exist_ok=True, mode=0o700)
    se._disable_dnsbl()
    tokens = se.read_tokens()
    admin, anchor = se.seed_admin()
    tag = secrets.token_hex(3)
    primary = f'{USERNAME}@{DOMAIN}'

    # 1. Source A as in T-124.
    revision = se.call(admin, '/api/setup')['state']['revision']
    draft = se.worker_draft(GIB)
    revision = se.save_draft(admin, revision, draft)
    se.drop_direct_receipt(admin)
    a = se.install_worker(admin, revision, tokens, f'anas-acc-{tag}-a', GIB)
    revision, draft = se.save_source_address(admin, revision, draft, a)
    box = se.own_box(admin, primary)
    se.inbound_verify(admin, revision, a['id'], box['id'], primary)
    se.wait_inbound_enabled(admin, revision)
    foreign_before = foreign_rules(a)
    t.check('rules this source does not manage recorded', count=len(foreign_before))

    # 2. New addresses get one managed rule each.
    alias, extra = f'intake-{tag}@{DOMAIN}', f'extra-{tag}@{DOMAIN}'
    address_write(anchor, 'alias.add', alias, box['id'])
    admin, created = address_write(anchor, 'additional.create', extra)
    extra_box = created['mail']['mailbox_id']
    t.wait('additional box ready', lambda: se.find_box(se.fresh_admin(), extra), 300, 5)
    rules = {'alias': one_rule(a, alias, 'alias added'), 'additional': one_rule(a, extra, 'additional created')}
    t.require(all(r['actions'] == [{'type': 'worker', 'value': [f'anas-acc-{tag}-a']}] for r in rules.values()),
              f'rules point at the Worker: {rules}')
    t.check('alias.add and additional.create each got one managed rule to the Worker', rules=rules,
            operations={alias: rule_operations(alias), extra: rule_operations(extra)})

    # 3. The envelope recipient decides the mailbox, not the headers.
    own_before, extra_before, total = box_rows(box['id']), box_rows(extra_box), all_rows()
    forged = [('To', f'<{alias}>'), ('Cc', f'<admin@{DOMAIN}>'), ('Delivered-To', f'admin@{DOMAIN}'),
              ('Received', f'from forged.invalid by mx.{DOMAIN} for <admin@{DOMAIN}>; '
                           f'{time.strftime("%a, %d %b %Y %H:%M:%S +0000", time.gmtime())}')]
    sent_forged = send_ok(extra, f'forged-{tag}', forged)
    got = new_row(extra_box, extra_before, 'forged-header message in the additional box')
    meta = worker_message(a, got['message_id'], extra_box)['metadata']
    t.require(meta['accepted_address'] == extra and meta['mailbox_id'] == extra_box, f'worker metadata {meta}')
    t.require(box_rows(box['id']) == own_before, 'forged headers put nothing in the own box')
    sent_bcc = send_ok(alias, f'bcc-{tag}', [('To', f'<{extra}>')])
    got_bcc = new_row(box['id'], own_before, 'Bcc message in the own box')
    meta_bcc = worker_message(a, got_bcc['message_id'], box['id'])['metadata']
    t.require(meta_bcc['accepted_address'] == alias, f'worker metadata {meta_bcc}')
    time.sleep(90)  # two poll periods: nothing else may appear
    t.require(len(box_rows(extra_box)) == len(extra_before) + 1 and all_rows() == total + 2,
              f'only the envelope targets got the two messages: {all_rows()} rows, was {total}')
    t.check('mailbox chosen by the envelope recipient; forged To/Cc/Received/Delivered-To and Bcc change nothing',
            forged=sent_forged, forged_row=got, forged_worker=meta, bcc=sent_bcc, bcc_row=got_bcc, bcc_worker=meta_bcc)

    # 4. alias.remove: rule deleted, binding closed; a leftover rule cannot bring mail in.
    address_write(anchor, 'alias.remove', alias, box['id'])
    no_rule(a, alias, 'alias removed')
    closed = t.wait('Worker binding closed for the removed alias', lambda: t.sql_json(
        f"SELECT closed_sequence FROM mail.ingress_binding WHERE address='{alias}' AND closed_sequence IS NOT NULL"), 300, 10)
    status, made = cf('POST', '', {'name': f'acceptance leftover {tag}', 'enabled': True,
                                   'matchers': [{'type': 'literal', 'field': 'to', 'value': alias}],
                                   'actions': [{'type': 'worker', 'value': [f'anas-acc-{tag}-a']}]})
    t.require(status == 200, f'leftover rule created by the test: {status} {made}')
    leftover = rule_view(made['result'])
    own_before = box_rows(box['id'])
    deadline, refusal = time.monotonic() + 420, None
    while refusal is None:
        outcome, detail = submit(alias, message(alias, f'removed-{tag}', []))
        if outcome == 'refused':
            refusal = detail
        else:  # the zone catch-all may answer until the leftover rule propagates
            t.require(time.monotonic() < deadline, f'mail to the removed alias never refused: {outcome} {detail}')
            time.sleep(30)
    time.sleep(90)
    t.require(box_rows(box['id']) == own_before, 'nothing delivered for the removed alias')
    still = [rule_view(r) for r in sw.cf_rules('routing') if r['id'] == leftover['id']]
    t.require(still == [leftover], f'Mail left the unmanaged leftover rule alone: {still}')
    sent_primary = send_ok(primary, f'primary-after-remove-{tag}')
    got_primary = new_row(box['id'], own_before, 'primary still receives after the alias removal')
    t.check('removed alias: managed rule deleted, binding closed, refused at SMTP despite a leftover rule; '
            'Mail did not touch the leftover; the primary address still receives',
            operations=rule_operations(alias), closed=closed, refusal=refusal, primary=sent_primary, row=got_primary)

    # 5. Re-adding the alias gives it a new rule and mail arrives again.
    try:
        address_write(anchor, 'alias.add', alias, box['id'])
        conflict = wait_failure(revision, 'routing', 'cloudflare-rule-conflict')
        still = [rule_view(r) for r in sw.cf_rules('routing') if r['id'] == leftover['id']]
        t.require(still == [leftover] and not managed_rules(a, alias), 'conflicting rule not adopted or duplicated')
        t.check('unmanaged recipient conflict shown, inbound not ready and rule unchanged', routing=conflict)
    finally:
        status, _ = cf('DELETE', '/' + leftover['id'])
        t.require(status == 200, f'remove only the conflicting test rule: {status}')
    readded = one_rule(a, alias, 'alias added again')
    t.require(readded['id'] != rules['alias']['id'], 'a new rule, not the deleted one')
    # Re-adding an alias changes the primary mailbox projection. A successful
    # rule sync alone must not renew the original delivery proof.
    admin = se.fresh_admin()
    changed = t.sql("SELECT c.projection_revision<>p.revision AND p.applied_revision=p.revision "
                    "FROM mail.ingress_source_activation g JOIN mail.setup_verification_inbound c "
                    "ON c.run_id=g.activated_run_id JOIN mail.mailbox_projection p USING(mailbox_id) "
                    f"WHERE g.source_id='{a['id']}' AND c.mailbox_id='{box['id']}'")
    current = se.verify(admin, revision)
    reasons = {c['id']: c['reason'] for c in current['checks']}
    t.require(changed == 't' and current['inbound_enabled'] is False
              and reasons['routing'] == 'recipient-routing-unverified'
              and reasons['activation'] == 'current-activation-proof-required',
              f'conflict resolved but old projection cannot prove readiness: {changed} {reasons}')
    t.check('conflict cleared, previous delivery proof invalid after mailbox projection changed')
    se.inbound_verify(admin, revision, a['id'], box['id'], primary)
    se.wait_inbound_enabled(admin, revision)
    own_before = box_rows(box['id'])
    send_ok(alias, f'readded-{tag}')
    got_readded = new_row(box['id'], own_before, 'mail to the re-added alias')
    t.check('re-added alias routes again through a new managed rule', rule=readded, row=got_readded)

    # 6. Restart while a rule is due. A new runtime needs its own publication
    # proof. Verify the primary, so only the coordinator can publish alias2.
    alias2 = f'restart-{tag}@{DOMAIN}'
    address_write(anchor, 'alias.add', alias2, box['id'])
    subprocess.run(['docker', 'restart', '-t', '30', t.PREFIX + 'mail'], check=True, timeout=180)
    t.wait('Mail healthy after restart', lambda: se.call_ok(admin, '/healthz'), 600, 5)
    paused = t.wait('old publication no longer valid', lambda: t.sql_json(
        "SELECT publication_state, publication_reason, publication_expires_at FROM mail.ingress_source_activation "
        f"WHERE source_id='{a['id']}' AND policy='activated' AND "
        "(publication_state <> 'observed' OR publication_expires_at <= clock_timestamp())"), 120, 5)
    before_verify = managed_rules(a, alias2)
    t.require(len(before_verify) <= 1, f'duplicate rule at restart: {before_verify}')
    t.check('old publication paused after restart', publication=paused, rules=before_verify,
            operations=rule_operations(alias2))
    # The first alias may have reached Cloudflare before the restart. Ensure
    # there is also a locally projected alias with no rule for the next sync.
    pending = f'paused-{tag}@{DOMAIN}'
    address_write(anchor, 'alias.add', pending, box['id'])
    t.wait('alias projected during publication pause', lambda: t.sql(
        "SELECT p.applied_revision=p.revision FROM mail.mailbox_projection p "
        "JOIN mail.address a ON a.mailbox_id=p.mailbox_id "
        f"WHERE a.address='{pending}' AND p.mailbox_id='{box['id']}'") == 't', 180)
    t.require(not managed_rules(a, pending) and not rule_operations(pending),
              'no publication for the new alias before re-verification')
    t.check('alias projected but not published during pause', address=pending)
    admin = se.fresh_admin()
    se.inbound_verify(admin, revision, a['id'], box['id'], primary)
    se.wait_inbound_enabled(admin, revision)
    restarted = one_rule(a, alias2, 'after restart and re-verification')
    added = one_rule(a, pending, 'new alias after re-verification')
    t.require(added['id'] != restarted['id'] and added['actions'] == restarted['actions'] == rules['alias']['actions'],
              f'distinct rules to the same Worker: {restarted} {added}')
    t.require(not before_verify or before_verify[0]['id'] == restarted['id'], 'existing rule retained')
    time.sleep(60)
    t.require(managed_rules(a, alias2) == [restarted] and managed_rules(a, pending) == [added],
              'same single enabled rule for each alias a minute later')
    t.check('rule written across a Mail restart converges to exactly one', rule=restarted,
            operations=rule_operations(alias2))
    t.check('pending alias published once after re-verification', rule=added, operations=rule_operations(pending))

    # 7. Offline retention, isolation, recovery and restart.
    done, record = offline_recovery(a, primary, box['id'], extra, extra_box, tag, check_rules=True)

    # 8. Final receipt idempotent at the Worker.
    receipt = {'id': done['id'], 'mailbox_id': box['id'], 'sha256': done['sha256'], 'state': record['delivery']['state']}
    body = {'source_id': a['id'], 'generation': a['generation'], 'receipt': receipt}
    again = worker(a, 'POST', f'/v1/messages/{done["message_id"]}/ack?target={box["id"]}', body)
    other = worker(a, 'POST', f'/v1/messages/{done["message_id"]}/ack?target={box["id"]}',
                   {**body, 'receipt': {**receipt, 'sha256': '0' * 64}})
    t.require(again[0] == 200 and other[0] == 409, f'receipt replay {again}, conflicting receipt {other}')
    after = worker_message(a, done['message_id'], box['id'])['delivery']
    t.require(after == record['delivery'], f'delivery record unchanged: {after}')
    t.check('same final receipt accepted again; a conflicting receipt refused; delivery record unchanged',
            replay=again[0], conflict=other)

    # 9. Rules this source does not manage are unchanged.
    foreign_after = foreign_rules(a)
    t.require(foreign_after == foreign_before, f'foreign rules changed: {foreign_before} -> {foreign_after}')
    t.check('rules this source does not manage unchanged', count=len(foreign_after))


if __name__ == '__main__':
    result = {'case': 'MAILMOD-T-129', 'requirements': ['MAILMOD-R-039', 'MAILMOD-R-040', 'MAILMOD-R-041', 'MAILMOD-R-057',
                                                         'MAILMOD-R-059', 'MAILMOD-R-060'], 'passed': False}
    try:
        main()
        result['passed'] = True
    except Exception as e:
        result['error'] = f'{type(e).__name__}: {e}'
        result['traceback'] = traceback.format_exc()
        dump_failure()
    finally:
        for n in ('mgmt', 'routing', 'observe', 'routing-b', 'observe-b'):
            (se.CF / f'cf-{n}-token').unlink(missing_ok=True)
    result['checks'] = t.CHECKS
    result.update(se.RESULT)
    t.OUT.mkdir(parents=True, exist_ok=True, mode=0o700)
    t.save('api-calls.json', {label: s.calls for label, s in t.SESSIONS})
    t.save('result.json', result)
    print(json.dumps({k: result[k] for k in ('passed', 'error') if k in result}))
    sys.exit(0 if result['passed'] else 1)
