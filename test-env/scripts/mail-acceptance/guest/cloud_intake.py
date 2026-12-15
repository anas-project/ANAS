#!/usr/bin/env python3
# TEST_CASES: MAILMOD-T-129, MAILMOD-T-130
"""MAILMOD-T-129: Worker/R2 public rules, envelope binding, offline retention and final receipts.

Covers the Worker/R2 half of MAILMOD-R-040, R-041, R-057, R-059 and R-060 on a formal install.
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
  5. alias.add again: a new managed rule, and mail to the alias arrives again
  6. alias.add immediately followed by a Mail restart: exactly one managed rule afterwards
  7. Mail stopped (NAS offline): a public message is accepted and kept in R2 with its target;
     the Cloudflare rules stay unchanged. After Mail starts, it is pulled, stored in DMS and
     acknowledged: the Worker records the final receipt; NAS records acknowledged/complete.
     Another restart and two poll periods do not import it again
  8. the final receipt is idempotent at the Worker: the same receipt again is accepted, a
     receipt with a different digest is refused (409)
  9. rules this source does not manage are unchanged at the end
Cloud resources created here are removed by the runner after the VM stops (groups.py).
Writes JSON evidence under argv[1]; reads Cloudflare tokens from argv[2] (removed afterwards).
"""
import json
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


def worker(source, method, path, body=None):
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
                        ('rule_operations', 'SELECT * FROM mail.cloudflare_rule_operation ORDER BY created_at'),
                        ('bindings', 'SELECT * FROM mail.ingress_binding'),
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
    cf('DELETE', '/' + leftover['id'])
    sent_primary = send_ok(primary, f'primary-after-remove-{tag}')
    got_primary = new_row(box['id'], own_before, 'primary still receives after the alias removal')
    t.check('removed alias: managed rule deleted, binding closed, refused at SMTP despite a leftover rule; '
            'Mail did not touch the leftover; the primary address still receives',
            operations=rule_operations(alias), closed=closed, refusal=refusal, primary=sent_primary, row=got_primary)

    # 5. Re-adding the alias gives it a new rule and mail arrives again.
    address_write(anchor, 'alias.add', alias, box['id'])
    readded = one_rule(a, alias, 'alias added again')
    t.require(readded['id'] != rules['alias']['id'], 'a new rule, not the deleted one')
    own_before = box_rows(box['id'])
    send_ok(alias, f'readded-{tag}')
    got_readded = new_row(box['id'], own_before, 'mail to the re-added alias')
    t.check('re-added alias routes again through a new managed rule', rule=readded, row=got_readded)

    # 6. Restart while a rule is due: exactly one rule afterwards.
    alias2 = f'restart-{tag}@{DOMAIN}'
    address_write(anchor, 'alias.add', alias2, box['id'])
    subprocess.run(['docker', 'restart', '-t', '30', t.PREFIX + 'mail'], check=True, timeout=180)
    t.wait('Mail healthy after restart', lambda: se.call_ok(admin, '/healthz'), 600, 5)
    restarted = one_rule(a, alias2, 'after restart')
    time.sleep(60)
    t.require(len(managed_rules(a, alias2)) == 1, 'still one rule a minute later')
    t.check('rule written across a Mail restart converges to exactly one', rule=restarted,
            operations=rule_operations(alias2))

    # 7. NAS offline: Worker keeps the message; rules unchanged; pulled once after restart.
    rules_before = sorted((rule_view(r) for r in sw.cf_rules('routing')), key=lambda r: r['id'])
    worker_before = {m['metadata']['message_id'] for m in worker_messages(a)}
    own_before = box_rows(box['id'])
    subprocess.run(['docker', 'stop', '-t', '30', t.PREFIX + 'mail'], check=True, timeout=120)
    try:
        sent_offline = send_ok(primary, f'offline-{tag}')
        kept = t.wait('message kept in R2 while Mail is offline', lambda: [
            m for m in worker_messages(a) if m['metadata']['message_id'] not in worker_before
            and m['metadata']['accepted_address'] == primary], 300, 10)
        t.require(len(kept) == 1 and 'delivery' not in kept[0] and kept[0]['bytes'] > 0, f'kept {kept}')
        time.sleep(180)
        rules_offline = sorted((rule_view(r) for r in sw.cf_rules('routing')), key=lambda r: r['id'])
        t.require(rules_offline == rules_before, 'Cloudflare rules unchanged while NAS is offline')
        t.require(t.sql(f"SELECT count(*) FROM mail.ingress_message WHERE message_id='{kept[0]['metadata']['message_id']}'") == '0',
                  'not imported while offline')
    finally:
        subprocess.run(['docker', 'start', t.PREFIX + 'mail'], check=True, timeout=120)
    t.check('Mail offline: the Worker accepted the message and kept original and target in R2; routes unchanged',
            sent=sent_offline, kept=kept[0], rules=len(rules_offline))
    got_offline = new_row(box['id'], own_before, 'offline message pulled after Mail started', timeout=900)
    done = completed(got_offline['id'], 'offline message acknowledged and complete')
    t.require(done['acked'] and done['native_state'] in ('stored', 'processed'), f'NAS state {done}')
    record = worker_message(a, done['message_id'], box['id'])
    t.require(record.get('delivery', {}).get('receipt_id') == done['id'] and record['delivery']['sha256'] == done['sha256'],
              f'Worker final receipt {record.get("delivery")} for {done}')
    subprocess.run(['docker', 'restart', '-t', '30', t.PREFIX + 'mail'], check=True, timeout=180)
    time.sleep(150)
    t.require(t.sql(f"SELECT count(*) FROM mail.ingress_message WHERE message_id='{done['message_id']}'") == '1'
              and len(box_rows(box['id'])) == len(own_before) + 1, 'not imported again after a restart')
    t.check('after Mail started: pulled, stored in DMS, NAS acknowledged/complete, Worker holds the final receipt; '
            'another restart and two poll periods import nothing again', nas=done, worker=record['delivery'])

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
    result = {'case': 'MAILMOD-T-129', 'requirements': ['MAILMOD-R-040', 'MAILMOD-R-041', 'MAILMOD-R-057',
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
