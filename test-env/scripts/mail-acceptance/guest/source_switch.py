#!/usr/bin/env python3
# TEST_CASES: MAILMOD-T-127, MAILMOD-T-128, MAILMOD-T-129
"""MAILMOD-T-127: explicit per-address switch between two Worker/R2 sources on a formal install.

Covers MAILMOD-R-062. Runs as root inside a group VM booted from a Mail baseline, with guest
networking on. Steps:
  1. as in T-124: seed the administrator `nan_mail_user`, replace the direct-receipt
     declaration, install Worker/R2 source A, save its address and activate it by inbound
     verification on nan_mail_user@
  2. install source B with drain_ids=[A] and apply: A turns draining, B active but not
     activated; nothing is switched implicitly (A still routes nan_mail_user@)
  3. the administrator adds an alias to the own mailbox; B is activated by inbound
     verification on that alias (A never routed it)
  4. a real message to nan_mail_user@ through the public MX still arrives through A
  5. the administrator starts a switch of nan_mail_user@ from A to B: an unchanged replay is
     idempotent, a changed request under the same operation ID is refused
  6. the six steps run one by one (target-local, destination, target-public, close-old-public,
     verify-public, close-old-local); a replayed step operation ID returns the recorded step,
     a stale version is refused; every step is read back. The public rule is handed over in
     place: right after target-public Cloudflare holds one enabled rule for the address, A's
     rule ID now pointing at B, so it never falls through to the zone catch-all;
     close-old-public keeps that same rule
  7. a real message to nan_mail_user@ now arrives through B; admin@ still routes through A
     (no implicit switch); mailbox owners, the outbound draft and the non-direct receiving
     declaration are unchanged; A stays listed as draining
Cloud resources created here are removed by the runner after the VM stops (groups.py).
Writes JSON evidence under argv[1]; reads Cloudflare tokens from argv[2] (removed afterwards).
"""
import json
import secrets
import smtplib
import ssl
import sys
import time
import urllib.request
import uuid
from pathlib import Path

import yaml

import install as host
import source_enable as se
import transfer as t

DOMAIN = t.DOMAIN
USERNAME = se.USERNAME
ACTIONS = ['target-local', 'destination', 'target-public', 'close-old-public', 'verify-public', 'close-old-local']
GIB = 1024 ** 3


def cf_rules(token_name):
    token = (se.CF / f'cf-{token_name}-token').read_text().strip()
    req = urllib.request.Request(f'https://api.cloudflare.com/client/v4/zones/{se.ZONE}/email/routing/rules?per_page=50',
                                 headers={'Authorization': f'Bearer {token}'})
    with urllib.request.urlopen(req, timeout=30) as r:
        return json.load(r).get('result') or []


def rules_for(address, rules):
    out = []
    for r in rules:
        if any(m.get('value') == address for m in r.get('matchers', [])):
            workers = [v for a in r.get('actions', []) if a.get('type') == 'worker' for v in a.get('value') or []]
            out.append({'id': r['id'], 'enabled': r.get('enabled'), 'workers': workers})
    return out


def public_rule_workers(address, workers):
    """Require exactly one enabled Cloudflare rule per given Worker for the address."""
    found = rules_for(address, cf_rules('routing-b'))
    got = sorted(w for r in found if r['enabled'] for w in r['workers'])
    t.require(len(found) == len(workers) and got == sorted(workers), f'{address} public rules {found}, want {workers}')
    return found


def handed_rule(address, before, worker):
    """After target-public: still one rule for the address, the same ID as A's, now at B."""
    found = public_rule_workers(address, [worker])
    t.require(found[0]['id'] == before[0]['id'], f'{address} rule handed over in place: {before} -> {found}')
    return found


def public_mx():
    """Public MX hosts and IPv4 addresses through DoH, like the product's public observer."""
    def doh(name, kind):
        req = urllib.request.Request(f'https://cloudflare-dns.com/dns-query?name={name}&type={kind}',
                                     headers={'Accept': 'application/dns-json'})
        with urllib.request.urlopen(req, timeout=20) as r:
            return json.loads(r.read()).get('Answer') or []
    hosts = sorted((int(a['data'].split()[0]), a['data'].split()[1].rstrip('.'))
                   for a in doh(DOMAIN, 'MX') if a.get('type') == 15)
    t.require(hosts, f'public MX for {DOMAIN}')
    return [(h, [a['data'] for a in doh(h, 'A') if a.get('type') == 1]) for _, h in hosts]


def send_public(recipient, subject):
    """Submit one message to the public MX (sender = recipient, as the product canary does).
    A 550 before a new routing rule propagates is retried; any other refusal fails the test."""
    raw = (f'From: <{recipient}>\r\nTo: <{recipient}>\r\nSubject: {subject}\r\n'
           f'Message-ID: <{uuid.uuid4()}@acceptance.invalid>\r\nDate: {time.strftime("%a, %d %b %Y %H:%M:%S +0000", time.gmtime())}\r\n'
           f'MIME-Version: 1.0\r\nContent-Type: text/plain; charset=utf-8\r\n\r\nANAS source switch acceptance {subject}\r\n')
    deadline, last = time.monotonic() + 240, None
    while time.monotonic() < deadline:
        for mx, addresses in public_mx():
            for ip in addresses:
                try:
                    smtp = smtplib.SMTP(timeout=30, local_hostname=f'mailstore.{DOMAIN}')
                    smtp.connect(ip, 25)
                    smtp._host = mx  # certificate name for STARTTLS
                    smtp.starttls(context=ssl.create_default_context())
                    smtp.ehlo()
                    smtp.sendmail(recipient, [recipient], raw.encode())
                    smtp.quit()
                    return {'mx': mx, 'ip': ip, 'subject': subject}
                except smtplib.SMTPRecipientsRefused as e:
                    code = list(e.recipients.values())[0][0]
                    t.require(code == 550, f'public MX refused {recipient}: {e.recipients}')
                    last = e.recipients  # rule not yet propagated: try another MX, then wait
                except (OSError, smtplib.SMTPException) as e:
                    last = repr(e)
        time.sleep(15)
    raise t.Failed(f'public send to {recipient} not accepted: {last}')


def stored_count(source_id, mailbox_id):
    return int(t.sql(f"SELECT count(*) FROM mail.ingress_message WHERE source_id='{source_id}' "
                     f"AND mailbox_id='{mailbox_id}' AND native_state IN ('stored','processed')"))


def arrives(source_id, mailbox_id, before, label):
    t.wait(f'{label} stored through source {source_id}', lambda: stored_count(source_id, mailbox_id) > before, 600, 10)


def switch_read(admin, op):
    return se.call(admin, '/api/ingress/switch?operation_id=' + op)['switch']


def main():
    t.OUT.mkdir(parents=True, exist_ok=True, mode=0o700)
    se._disable_dnsbl()
    tokens = se.read_tokens()
    for n in ('routing-b', 'observe-b'):
        t.require((se.CF / f'cf-{n}-token').is_file(), f'second source token cf-{n}-token provided')
    admin, anchor = se.seed_admin()
    tag = secrets.token_hex(3)
    address = f'{USERNAME}@{DOMAIN}'

    # 1. Source A installed and activated as in T-124 (two 1 GiB sources share 2 GiB).
    revision = se.call(admin, '/api/setup')['state']['revision']
    draft = se.worker_draft(2 * GIB)
    revision = se.save_draft(admin, revision, draft)
    native = se.drop_direct_receipt(admin)
    a = se.install_worker(admin, revision, tokens, f'anas-acc-{tag}-a', GIB)
    revision, draft = se.save_source_address(admin, revision, draft, a)
    box = se.own_box(admin, address)
    se.inbound_verify(admin, revision, a['id'], box['id'], address)
    se.wait_inbound_enabled(admin, revision)
    owners_before = t.sql_json("SELECT mailbox_id::text, snapshot->'resource'->>'OwnerAnchor' AS owner "
                               "FROM mail.mailbox_projection ORDER BY 1")

    # 2. Source B drains A. Installing B switches nothing by itself.
    # A source's routing and observation tokens may not be shared with another source.
    tokens_b = {'mgmt': tokens['mgmt'], 'routing': (se.CF / 'cf-routing-b-token').read_text().strip(),
                'observe': (se.CF / 'cf-observe-b-token').read_text().strip()}
    b = se.install_worker(admin, revision, tokens_b, f'anas-acc-{tag}-b', GIB, drain_ids=[a['id']])
    drained = t.wait('A draining in Mail', lambda: se.source_mode(admin, a['id'], 'draining'), 300, 5)
    t.check('installing B turns A draining; B active but not yet activated', a=drained, b=b)
    revision, draft = se.save_source_address(admin, revision, draft, b)

    # 3. B is activated through an alias A never routed.
    alias = f'switch-{tag}@{DOMAIN}'
    admin = se.fresh_admin()
    view = se.call(admin, '/api/addresses?owner=' + anchor)['view']
    added = se.call(admin, '/api/addresses?owner=' + anchor, {
        'operation_id': str(uuid.uuid4()), 'version': view['version'], 'action': 'alias.add',
        'address': alias, 'mailbox_id': box['id']})
    t.require(added.get('directory') == 'saved', f'alias added: {added}')
    t.wait('alias projected', lambda: se.find_box(admin, alias), 300, 5)
    se.inbound_verify(admin, revision, b['id'], box['id'], alias)
    # While a draining source and its paired target coexist, normal sync reports the
    # explicit switch as pending, so dependencies (and inbound_enabled) wait while any
    # address on the shared domain is still bound to the draining source.
    after_b = se.summary(se.verify(admin, revision))
    inbound_checks = ['activation', 'source_access', 'cloud_storage', 'routing', 'local_delivery', 'dns', 'limits']
    t.require(all(after_b['checks'].get(c) in ('passed', 'not-applicable') for c in inbound_checks),
              f'B source checks: {after_b}')
    t.check('B activated by verification on a new alias', alias=alias, verify=after_b)

    # 4. Before the switch the old source still receives nan_mail_user@.
    a_before = stored_count(a['id'], box['id'])
    sent = send_public(address, f'before-switch-{tag}')
    arrives(a['id'], box['id'], a_before, 'pre-switch message')
    t.check('before the switch mail to the address still arrives through A', sent=sent)

    # 5. Explicit switch request: idempotent replay, changed replay refused.
    op = 'verify-' + secrets.token_hex(16)
    start = {'operation_id': op, 'from_source_id': a['id'], 'from_generation': a['generation'],
             'target_source_id': b['id'], 'target_generation': b['generation'], 'addresses': [address]}
    first = se.call(admin, '/api/ingress/switch', start, expect=(202,))['switch']
    replay = se.call(admin, '/api/ingress/switch', start, expect=(200,))['switch']
    t.require(replay['version'] == first['version'] and replay['operation_id'] == op, f'replay {replay}')
    changed = se.call(admin, '/api/ingress/switch', {**start, 'addresses': [f'admin@{DOMAIN}']}, expect=(409,))
    t.check('switch started by the administrator; replay idempotent, changed request refused',
            state=first['state'], children=[(c['address'], c['state'], c['allowed_actions']) for c in first['children']],
            changed=changed)

    # 6. Six explicit steps, each read back before the next.
    steps = []
    for index, action in enumerate(ACTIONS):
        current = switch_read(admin, op)
        child = current['children'][0]
        t.require(action in child['allowed_actions'], f'{action} allowed: {child}')
        body = {'operation_id': op, 'version': current['version'], 'address': address, 'action': action,
                'step_operation_id': 'verify-' + secrets.token_hex(16)}
        if action == 'target-public':
            rule_a = public_rule_workers(address, [f'anas-acc-{tag}-a'])
        se.call(admin, '/api/ingress/switch/step', body, expect=(202, 200), timeout=120)
        if index == 0:
            stale = se.call(admin, '/api/ingress/switch/step', {**body, 'step_operation_id': 'verify-' + secrets.token_hex(16)},
                            expect=(409,))
            t.check('a second step on the read version is refused', response=stale)

        def finished():
            v = switch_read(admin, op)
            mine = [s for s in v['children'][0]['steps'] if s['operation_id'] == body['step_operation_id']]
            return v if mine and mine[0]['state'] in ('observed', 'failed', 'unknown') else None
        done = t.wait(f'step {action}', finished, 900, 5)
        step = next(s for s in done['children'][0]['steps'] if s['operation_id'] == body['step_operation_id'])
        t.require(step['state'] == 'observed', f'{action}: {step}')
        replayed = se.call(admin, '/api/ingress/switch/step', body, expect=(200,))['switch']
        again = [s for s in replayed['children'][0]['steps'] if s['operation_id'] == body['step_operation_id']]
        t.require(len(again) == 1 and again[0]['step_id'] == step['step_id'], f'{action} replay: {again}')
        record = {'action': action, 'state': step['state'], 'reason': step['reason'],
                  'child': done['children'][0]['state'], 'readbacks': len(step.get('readbacks') or [])}
        if action == 'target-public':
            record['rules'] = handed_rule(address, rule_a, f'anas-acc-{tag}-b')
        elif action == 'close-old-public':
            record['rules'] = handed_rule(address, rule_a, f'anas-acc-{tag}-b')
        steps.append(record)
        print('switch step', action, step['state'], done['children'][0]['state'], flush=True)
    final = switch_read(admin, op)
    t.require(final['state'] == 'complete' and final['children'][0]['state'] == 'complete', f'switch final {final}')
    (t.OUT / 'switch-view.json').write_text(json.dumps(final, indent=1))
    t.check('six explicit steps observed and read back; target rule created before the old one closed; '
            'switch complete', steps=steps)

    # 7. After the switch: new mail arrives through B; nothing else changed.
    b_before = stored_count(b['id'], box['id'])
    sent = send_public(address, f'after-switch-{tag}')
    arrives(b['id'], box['id'], b_before, 'post-switch message')
    t.check('after the switch mail to the address arrives through B', sent=sent)
    # admin@ stays on draining A by design, so the pair is still an open switch and
    # dependencies keep reporting it pending; only the source checks must hold.
    after_switch = se.summary(se.verify(admin, revision))
    t.require(all(after_switch['checks'].get(c) in ('passed', 'not-applicable') for c in inbound_checks),
              f'source checks after the switch: {after_switch}')
    bound = t.sql_json(f"SELECT source_id::text FROM mail.ingress_binding WHERE address='admin@{DOMAIN}'")
    t.require([r['source_id'] for r in bound] == [a['id']], f'admin@ still bound only to A: {bound}')
    t.check('source checks hold after the switch; admin@ still bound only to A', verify=after_switch, admin_bindings=bound)
    owners_after = t.sql_json("SELECT mailbox_id::text, snapshot->'resource'->>'OwnerAnchor' AS owner "
                              "FROM mail.mailbox_projection ORDER BY 1")
    t.require(owners_after == owners_before, f'mailbox owners unchanged: {owners_before} -> {owners_after}')
    saved = se.call(admin, '/api/setup')['state']['draft']
    t.require(saved['outbound'] == draft['outbound'], f'outbound draft unchanged: {saved["outbound"]}')
    native_now = json.loads(yaml.safe_load(Path(host.WORKSPACE / 'config.yml').read_text())
                            ['modules']['mail']['config']['native_inbound'])
    t.require(native_now == native and native_now.get('receiving_mode') != 'direct', f'no implicit direct receipt: {native_now}')
    t.require(se.source_mode(admin, a['id'], 'draining'), 'A still listed as draining')
    rules = t.sql_json("SELECT address, source_id::text, action, state FROM mail.cloudflare_rule_operation ORDER BY created_at")
    t.require(not [r for r in rules if r['address'] == f'admin@{DOMAIN}' and r['source_id'] == b['id']],
              f'admin@ not switched implicitly: {rules}')
    t.check('owners, outbound and receiving declaration unchanged; A still draining', owners=owners_after,
            rule_operations=rules)


if __name__ == '__main__':
    result = {'case': 'MAILMOD-T-127', 'requirements': ['MAILMOD-R-062'], 'passed': False}
    try:
        main()
        result['passed'] = True
    except Exception as e:
        result['error'] = f'{type(e).__name__}: {e}'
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
