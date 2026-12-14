#!/usr/bin/env python3
# TEST_CASES: MAILMOD-T-128
"""MAILMOD-T-128: fault paths of the explicit source switch on a formal install.

Covers MAILMOD-R-062 beyond the normal path of MAILMOD-T-127. Runs as root inside a group VM
booted from a Mail baseline, with guest networking on. Steps:
  1. as in T-127: install and activate Worker/R2 source A, install source B with
     drain_ids=[A]; before B is activated a switch to B is refused (not-ready target)
  2. activate B on a new alias; mail to nan_mail_user@ and admin@ still arrives through A
  3. start one switch of both addresses; run all six steps for nan_mail_user@ only. During
     its target-public step (a Cloudflare write) Mail is killed and restarted, so the step's
     response is lost; the step is settled only by the explicit reconcile action (read
     back, never resent), then the remaining steps finish
  4. partial state: mail to nan_mail_user@ arrives through B while admin@, not yet stepped,
     still arrives through A (the draining source keeps receiving and fetching)
  5. finish admin@; the switch is complete; Cloudflare holds exactly one rule per address,
     pointing at B and none at A; owners, outbound and the non-direct receiving
     declaration are unchanged
Cloud resources created here are removed by the runner after the VM stops (groups.py).
Writes JSON evidence under argv[1]; reads Cloudflare tokens from argv[2] (removed afterwards).
"""
import json
import secrets
import subprocess
import sys
import urllib.request
import uuid
from pathlib import Path

import yaml

import install as host
import source_enable as se
import source_switch as sw
import transfer as t

DOMAIN = t.DOMAIN
GIB = sw.GIB


def new_op():
    return 'verify-' + secrets.token_hex(16)


def step_state(admin, op, address, step_op):
    view = sw.switch_read(admin, op)
    child = next(c for c in view['children'] if c['address'] == address)
    mine = [s for s in child['steps'] if s['operation_id'] == step_op]
    return view, child, (mine[0] if mine else None)


def run_step(admin, op, address, action, *, restart=False):
    """Run one step for one address; with restart, kill Mail right after the step is accepted."""
    view = sw.switch_read(admin, op)
    child = next(c for c in view['children'] if c['address'] == address)
    t.require(action in child['allowed_actions'], f'{address} {action} allowed: {child}')
    body = {'operation_id': op, 'version': view['version'], 'address': address, 'action': action,
            'step_operation_id': new_op()}
    se.call(admin, '/api/ingress/switch/step', body, expect=(202, 200), timeout=120)
    if restart:
        restarted = restart_mail()
        admin = se.fresh_admin()
        return admin, settle_after_restart(admin, op, address, action, body['step_operation_id'], restarted)

    def finished():
        _, _, s = step_state(admin, op, address, body['step_operation_id'])
        return s if s and s['state'] in ('observed', 'failed', 'unknown') else None
    step = t.wait(f'{address} {action}', finished, 900, 5)
    t.require(step['state'] == 'observed', f'{address} {action}: {step}')
    print('switch step', address, action, step['state'], flush=True)
    return admin, {'action': action, 'state': step['state']}


def restart_mail():
    # SIGKILL: no graceful shutdown, so an in-flight Cloudflare reply is lost.
    out = subprocess.run(['docker', 'restart', '-t', '0', 'acc_mail'], capture_output=True, text=True, timeout=120)
    t.require(out.returncode == 0, f'docker restart acc_mail: {out.stderr}')
    def answers():
        try:
            return se.call_ok(se.fresh_admin(), '/api/setup')
        except (t.Failed, OSError):
            return False
    t.wait('Mail answers after restart', answers, 300, 5)
    return out.stdout.strip()


def settle_after_restart(admin, op, address, action, step_op, restarted):
    """After the restart the step is observed, or unresolved and settled only by reconcile."""
    def settled():
        _, child, s = step_state(admin, op, address, step_op)
        if s is None:
            return None
        if s['state'] == 'observed':
            return ('observed', s, child)
        if s['state'] in ('issued', 'unknown') and child['allowed_actions'] == ['reconcile']:
            return ('unresolved', s, child)
        if s['state'] in ('prepared', 'failed') and child['allowed_actions']:
            return ('not-issued', s, child)
        return None
    kind, step, child = t.wait(f'{address} {action} after restart', settled, 900, 5)
    record = {'action': action, 'restarted': restarted, 'after_restart': step['state'], 'reason': step['reason']}
    if kind == 'unresolved':
        view = sw.switch_read(admin, op)
        body = {'operation_id': op, 'version': view['version'], 'address': address, 'action': 'reconcile',
                'step_operation_id': step_op}
        se.call(admin, '/api/ingress/switch/step', body, expect=(202, 200), timeout=120)

        def read_back():
            _, c, s = step_state(admin, op, address, step_op)
            done = [r for r in s.get('readbacks') or [] if r.get('state') not in ('reading', None)]
            return (s, c, done) if done and s['state'] not in ('issued', 'unknown') else None
        step, child, readbacks = t.wait(f'{address} {action} reconciled', read_back, 900, 5)
        record.update(reconciled=step['state'], readbacks=readbacks)
        t.require(step['state'] == 'observed', f'{action} settled by readback: {step}')
    elif kind == 'not-issued':
        # Killed before the provider call: nothing to settle; main re-verifies the
        # target and runs the same action again.
        t.require(action in child['allowed_actions'], f'{action} offered again: {child}')
        record['rerun'] = True
    print('switch step after restart', address, action, record, flush=True)
    return record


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


def main():
    t.OUT.mkdir(parents=True, exist_ok=True, mode=0o700)
    se._disable_dnsbl()
    tokens = se.read_tokens()
    for n in ('routing-b', 'observe-b'):
        t.require((se.CF / f'cf-{n}-token').is_file(), f'second source token cf-{n}-token provided')
    admin, anchor = se.seed_admin()
    tag = secrets.token_hex(3)
    user = f'{se.USERNAME}@{DOMAIN}'
    other = f'admin@{DOMAIN}'

    # 1. A installed and activated; B installed with drain_ids=[A] but not activated.
    revision = se.call(admin, '/api/setup')['state']['revision']
    draft = se.worker_draft(2 * GIB)
    revision = se.save_draft(admin, revision, draft)
    native = se.drop_direct_receipt(admin)
    a = se.install_worker(admin, revision, tokens, f'anas-acc-{tag}-a', GIB)
    revision, draft = se.save_source_address(admin, revision, draft, a)
    box = se.own_box(admin, user)
    se.inbound_verify(admin, revision, a['id'], box['id'], user)
    se.wait_inbound_enabled(admin, revision)
    owners_before = t.sql_json("SELECT mailbox_id::text, snapshot->'resource'->>'OwnerAnchor' AS owner "
                               "FROM mail.mailbox_projection ORDER BY 1")
    tokens_b = {'mgmt': tokens['mgmt'], 'routing': (se.CF / 'cf-routing-b-token').read_text().strip(),
                'observe': (se.CF / 'cf-observe-b-token').read_text().strip()}
    b = se.install_worker(admin, revision, tokens_b, f'anas-acc-{tag}-b', GIB, drain_ids=[a['id']])
    t.wait('A draining in Mail', lambda: se.source_mode(admin, a['id'], 'draining'), 300, 5)
    revision, draft = se.save_source_address(admin, revision, draft, b)
    start = {'operation_id': new_op(), 'from_source_id': a['id'], 'from_generation': a['generation'],
             'target_source_id': b['id'], 'target_generation': b['generation'], 'addresses': [user]}
    early = se.call(admin, '/api/ingress/switch', start, expect=(409, 503))
    t.check('a switch to a source not yet activated is refused', response=early)

    # 2. B activated on a new alias; both switched addresses still arrive through A.
    alias = f'switch-{tag}@{DOMAIN}'
    admin = se.fresh_admin()
    view = se.call(admin, '/api/addresses?owner=' + anchor)['view']
    added = se.call(admin, '/api/addresses?owner=' + anchor, {
        'operation_id': str(uuid.uuid4()), 'version': view['version'], 'action': 'alias.add',
        'address': alias, 'mailbox_id': box['id']})
    t.require(added.get('directory') == 'saved', f'alias added: {added}')
    t.wait('alias projected', lambda: se.find_box(admin, alias), 300, 5)
    se.inbound_verify(admin, revision, b['id'], box['id'], alias)
    # /api/mailboxes lists only the signed-in administrator's own mailboxes; admin@ belongs
    # to another person, so its mailbox comes from its binding on A.
    bound = t.sql_json(f"SELECT mailbox_id::text AS id FROM mail.ingress_binding WHERE address='{other}' "
                       f"AND source_id='{a['id']}'")
    t.require(len(bound) == 1, f'{other} bound to A: {bound}')
    other_box = {'id': bound[0]['id']}
    for address, mailbox in ((user, box['id']), (other, other_box['id'])):
        before = sw.stored_count(a['id'], mailbox)
        sw.send_public(address, f'before-{tag}')
        sw.arrives(a['id'], mailbox, before, f'{address} pre-switch message')
    t.check('B activated; before the switch both addresses arrive through A', alias=alias)

    # 3. One switch for both; nan_mail_user@ stepped through, with Mail killed mid-write.
    op = new_op()
    start = {**start, 'operation_id': op, 'addresses': [user, other]}
    first = se.call(admin, '/api/ingress/switch', start, expect=(202,))['switch']
    t.require(len(first['children']) == 2, f'two children: {first}')
    steps = []
    for action in sw.ACTIONS:
        if action != 'target-public':
            admin, record = run_step(admin, op, user, action)
            steps.append(record)
            continue
        admin, restarted = run_step(admin, op, user, action, restart=True)
        # A Mail restart ends B's publication binding (Core binds the exact container
        # start). The switch cannot continue on it: the next step is refused until the
        # administrator re-verifies B, then the same switch rebinds and continues.
        view = sw.switch_read(admin, op)
        child = next(c for c in view['children'] if c['address'] == user)
        if child['allowed_actions']:
            refused = se.call(admin, '/api/ingress/switch/step', {
                'operation_id': op, 'version': view['version'], 'address': user,
                'action': child['allowed_actions'][0], 'step_operation_id': new_op()}, expect=(409, 503))
            restarted['before_reverify'] = refused
        admin = se.fresh_admin()
        se.inbound_verify(admin, revision, b['id'], box['id'], alias)
        restarted['reverified'] = True
        if restarted.get('rerun'):
            admin, again = run_step(admin, op, user, action)
            restarted['rerun'] = again
        steps.append(restarted)
    t.check('Mail killed during a Cloudflare write: the step was not resent; after re-verifying B the same switch '
            'rebound to the new binding and continued', step=restarted)
    partial = sw.switch_read(admin, op)
    states = {c['address']: c['state'] for c in partial['children']}
    t.require(states[user] == 'complete' and states[other] != 'complete' and partial['state'] != 'complete',
              f'partial switch: {states} {partial["state"]}')

    # 4. Partial state: the switched address uses B, the other still uses A.
    before = sw.stored_count(b['id'], box['id'])
    sw.send_public(user, f'partial-user-{tag}')
    sw.arrives(b['id'], box['id'], before, f'{user} after its switch')
    before = sw.stored_count(a['id'], other_box['id'])
    sw.send_public(other, f'partial-other-{tag}')
    sw.arrives(a['id'], other_box['id'], before, f'{other} before its switch')
    t.check('partial switch: the switched address arrives through B, the other still through draining A',
            children=states)

    # 5. Finish the other address; exactly one rule per address, at B.
    for action in sw.ACTIONS:
        admin, record = run_step(admin, op, other, action)
        steps.append(record)
    final = sw.switch_read(admin, op)
    t.require(final['state'] == 'complete' and all(c['state'] == 'complete' for c in final['children']),
              f'switch final {final}')
    (t.OUT / 'switch-view.json').write_text(json.dumps(final, indent=1))
    rules = cf_rules('routing-b')
    worker_a, worker_b = f'anas-acc-{tag}-a', f'anas-acc-{tag}-b'
    seen = {address: rules_for(address, rules) for address in (user, other)}
    for address, found in seen.items():
        t.require(len(found) == 1 and found[0]['workers'] == [worker_b] and found[0]['enabled'],
                  f'{address}: one enabled rule at B, none at A: {found}')
    before = sw.stored_count(b['id'], other_box['id'])
    sw.send_public(other, f'after-other-{tag}')
    sw.arrives(b['id'], other_box['id'], before, f'{other} after its switch')
    t.check('switch complete; Cloudflare holds one rule per address at B, none at A, no duplicate from the lost reply',
            rules=seen, workers={'a': worker_a, 'b': worker_b})
    owners_after = t.sql_json("SELECT mailbox_id::text, snapshot->'resource'->>'OwnerAnchor' AS owner "
                              "FROM mail.mailbox_projection ORDER BY 1")
    t.require(owners_after == owners_before, f'mailbox owners unchanged: {owners_before} -> {owners_after}')
    saved = se.call(admin, '/api/setup')['state']['draft']
    t.require(saved['outbound'] == draft['outbound'], f'outbound draft unchanged: {saved["outbound"]}')
    native_now = json.loads(yaml.safe_load(Path(host.WORKSPACE / 'config.yml').read_text())
                            ['modules']['mail']['config']['native_inbound'])
    t.require(native_now == native and native_now.get('receiving_mode') != 'direct', f'no implicit direct receipt: {native_now}')
    t.check('owners, outbound and receiving declaration unchanged after the faults', owners=owners_after, steps=steps)


if __name__ == '__main__':
    result = {'case': 'MAILMOD-T-128', 'requirements': ['MAILMOD-R-062'], 'passed': False}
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
