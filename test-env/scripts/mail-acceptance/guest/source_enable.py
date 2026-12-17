#!/usr/bin/env python3
# TEST_CASES: MAILMOD-T-124, MAILMOD-T-127, MAILMOD-T-128, MAILMOD-T-129, MAILMOD-T-130, MAILMOD-T-131, MAILMOD-T-132
"""MAILMOD-T-124: Worker/R2 inbound source install, verification and enable on a formal install.

Covers the positive inbound clauses of MAILMOD-R-039, R-065 and R-070. Runs as root inside a
group VM booted from a Mail baseline, with guest networking on. Steps:
  1. seed `nan_mail_user` as an administrator (the confirmed public test recipient); wait for
     the anchor worker and Mail projection; sign in through Portal -> IAM -> Mail
  2. save a worker-r2 draft for the test domain with confirmed limits; before any source,
     /api/setup/verify reports can_enable=false and inbound_enabled=false
  3. the administrator turns the baseline's direct-receipt declaration (native_inbound
     receiving_mode=direct) into plain native admission with `anas config set`, because direct
     receipt and cloud sources are exclusive; Mail installs a new Worker and R2 bucket through
     the Core service API (prepare, then commit)
  4. commit only saves the desired configuration, so the administrator applies it with
     `anas apply`; the committed source then becomes active in Mail, which shows its address;
     the administrator saves that address in the draft
  5. inbound verification on the admin's own mailbox in automatic-public-mx-once mode: Mail
     submits one message to the public Cloudflare MX; the Worker stores it in R2; Mail pulls it
     and delivers it to the mailbox; activate records the proofs
  6. /api/setup/verify now reports every inbound check passed and inbound_enabled=true, while
     outbound stays unverified (no outbound provider is configured), so enabled stays false
Cloud resources created here are removed by the runner after the VM stops (groups.py).
Writes JSON evidence under argv[1]; reads Cloudflare tokens from argv[2] (removed afterwards).
"""
import http.client
import json
import secrets
import ssl
import subprocess
import sys
import time
import uuid
from pathlib import Path

import yaml

import install as host
import transfer as t

DOMAIN = t.DOMAIN
CF = Path(sys.argv[2]) if len(sys.argv) > 2 else Path('/root/cf')
ACCOUNT = 'aa7aa9753a4fffabb1d6536bcf62fb95'
ZONE = 'cb14d4de75d3286765c7864476f9f4fb'
USERNAME = 'nan_mail_user'
STEP_ORDER = ['prepare', 'source-route', 'destination', 'public-rule', 'public-send', 'activate']
RESULT = {}


def call(session, path, body=None, *, method=None, expect=(200,), timeout=120):
    """Mail API call with a per-call timeout (inbound steps run up to 340 s)."""
    host = f'mail.{DOMAIN}'
    origin = t.ORIGIN['mail']
    if hasattr(session, 'local_mail'):
        conn, origin = session.local_mail(timeout)
    else:
        conn = http.client.HTTPSConnection(host, t.PORT, context=session.ctx, timeout=timeout)
    headers = {'Accept': 'application/json', 'Cache-Control': 'no-store',
               'Cookie': '; '.join(f"{c['name']}={c['value']}" for c in session.cookies
                                   if c['domain'].lstrip('.') == host)}
    headers['Host'] = origin.removeprefix('https://')
    payload = None
    method = method or ('GET' if body is None else 'POST')
    if body is not None:
        payload = json.dumps(body).encode()
        headers.update({'Origin': origin, 'Content-Type': 'application/json'})
    conn.request(method, path, payload, headers)
    resp = conn.getresponse()
    raw = resp.read()
    conn.close()
    try:
        value = json.loads(raw) if raw.strip() else {}
    except ValueError:
        value = {'raw': raw[:500].decode(errors='replace')}
    logged = body
    if isinstance(body, dict) and any(k.endswith(('_token', '_private_key')) for k in body):
        logged = {k: ('<redacted>' if k.endswith(('_token', '_private_key')) else v) for k, v in body.items()}
    session.calls.append({'kind': 'mail', 'method': method, 'path': path, 'body': logged,
                          'status': resp.status, 'response': value})
    if resp.status not in expect:
        raise t.Failed(f'{method} mail{path}: HTTP {resp.status} {json.dumps(value)[:800]}')
    return value


def core(*args, timeout=1200):
    """Administrator CLI action on the formal workspace; failures become test failures."""
    try:
        return host.core(*args, timeout=timeout)
    except SystemExit as e:
        raise t.Failed(str(e)) from None


def call_ok(session, path):
    try:
        call(session, path, timeout=20)
        return True
    except (t.Failed, OSError):
        return False


def verify(session, revision):
    return call(session, '/api/setup/verify', {'revision': revision}, timeout=60)


def summary(v):
    return {'enabled': v.get('enabled'), 'can_enable': v.get('can_enable'), 'inbound_enabled': v.get('inbound_enabled'),
            'outbound_verified': v.get('outbound_verified'),
            'checks': {c['id']: c['state'] for c in v.get('checks', [])}}



def _dump_inbound_failure(views):
    """Keep what a stalled inbound verification needs for diagnosis; logs roll."""
    (t.OUT / 'inbound-views.json').write_text(json.dumps(views, indent=1))
    rows = {}
    for name, query in [
            ('canary', 'SELECT * FROM mail.setup_verification_inbound'),
            ('public_send', 'SELECT state,reason,started_at,finished_at FROM mail.setup_verification_public_ingress'),
            ('messages', 'SELECT id,message_id,phase,native_state,attempts,next_attempt,last_error,created_at,updated_at FROM mail.ingress_message'),
            ('admission', 'SELECT * FROM mail.ingress_admission'),
            ('poll', 'SELECT * FROM mail.ingress_poll'),
            ('steps', 'SELECT * FROM mail.ingress_activation_step')]:
        try:
            rows[name] = t.sql_json(query)
        except Exception as e:
            rows[name] = f'unavailable: {e}'
    (t.OUT / 'inbound-rows.json').write_text(json.dumps(rows, indent=1, default=str))
    for name, cmd in [('mail-log.txt', ['docker', 'logs', '--tail', '1500', t.PREFIX + 'mail']),
                      ('dms-log.txt', ['docker', 'logs', '--tail', '3000', t.PREFIX + 'mail_dms']),
                      ('rspamd-log.txt', ['docker', 'exec', t.PREFIX + 'mail_dms', 'tail', '-n', '400', '/var/log/mail/rspamd.log'])]:
        r = subprocess.run(cmd, capture_output=True, text=True, timeout=60)
        lines = [l for l in (r.stdout + r.stderr).splitlines()
                 if not any(x in l for x in ('postscreen', 'lost connection after RSET', 'removed (canceled)', 'connect from localhost', 'client=localhost'))]
        (t.OUT / name).write_text('\n'.join(lines[-1500:]) + '\n')


def _dump_readiness_failure(full):
    """Keep the verify reply, activation/publication rows and the Mail log; the
    coordinator records only a generic dependency error."""
    (t.OUT / 'readiness-verify.json').write_text(json.dumps(full, indent=1))
    rows = {}
    for name, query in [
            ('activation', 'SELECT source_id,generation,policy,publication_state,publication_reason,gate_version,'
                           'publication_probe_version,activated_postgres_at,pg_postmaster_start_time() AS pg_started '
                           'FROM mail.ingress_source_activation'),
            ('activation_all', 'SELECT * FROM mail.ingress_source_activation')]:
        try:
            rows[name] = t.sql_json(query)
        except Exception as e:
            rows[name] = f'unavailable: {e}'
    (t.OUT / 'readiness-rows.json').write_text(json.dumps(rows, indent=1, default=str))
    r = subprocess.run(['docker', 'logs', '--tail', '1500', t.PREFIX + 'mail'], capture_output=True, text=True, timeout=60)
    (t.OUT / 'mail-log.txt').write_text(r.stdout + r.stderr)


def _disable_dnsbl():
    """Acceptance-VM only: the nans router forges plain-DNS answers, so every
    DNSBL lookup looks "listed" and Rspamd rejects the inbound canary as spam.
    T-124 verifies the ingress chain, not spam scoring; production keeps RBLs."""
    conf = host.WORKSPACE / 'data/mail/dms-config/rspamd/custom-commands.conf'
    conf.parent.mkdir(parents=True, exist_ok=True)
    conf.write_text('disable-module rbl\n')
    conf.parent.chmod(0o755)
    conf.chmod(0o644)
    subprocess.run(['docker', 'restart', t.PREFIX + 'mail_dms'], check=True, capture_output=True, timeout=180)
    def disabled():
        r = subprocess.run(['docker', 'exec', t.PREFIX + 'mail_dms', 'rspamadm', 'configdump', 'rbl'],
                           capture_output=True, text=True, timeout=60)
        return r.returncode == 0 and 'enabled = false' in r.stdout
    t.wait('Rspamd DNSBL module disabled', disabled, 300, 5)
    t.check('acceptance VM DMS runs without DNSBL lookups', file=str(conf))

CLOUD = {'account': ACCOUNT, 'zone': ZONE, 'resources': []}


def read_tokens():
    return {n: (CF / f'cf-{n}-token').read_text().strip() for n in ('mgmt', 'routing', 'observe')}


ADMIN_PASSWORD = ['']


def fresh_admin():
    """Sign in again: Mail address changes need a sign-in from the last five minutes."""
    return t.browser_login(USERNAME, ADMIN_PASSWORD[0], 'admin-' + secrets.token_hex(2))


def seed_admin():
    """Seed `nan_mail_user` as an administrator, wait for the Mail projection, sign in."""
    password = 'Ma1!' + secrets.token_urlsafe(24)
    users_dn, base_dn = t.SAMBA['SAMBA_DC_BASE_USERS_DN'], t.SAMBA['SAMBA_DC_BASE_DN']
    if t.people([USERNAME])[USERNAME] is None:
        t.samba(t.SEED, {'users': [{'username': USERNAME, 'password': password, 'admin': True}],
                         'userou': users_dn[:-(len(base_dn) + 1)]})
    else:  # a rerun in a kept VM: only reset the password
        t.samba(t.GRANT, {'username': USERNAME, 'password': password})
    ids = t.wait('anchor worker', lambda: (lambda p: p if p[USERNAME] and p[USERNAME]['anchor']
                                           and p[USERNAME]['mail'] == [f'{USERNAME}@{DOMAIN}'] else None)(
        t.people([USERNAME])), 240)
    anchor = ids[USERNAME]['anchor']
    t.wait('Mail projection', lambda: int(t.sql(
        "SELECT count(*) FROM mail.mailbox m JOIN mail.mailbox_projection p ON p.mailbox_id=m.id "
        f"WHERE m.owner_anchor='{anchor}' AND p.applied_revision=p.revision")) >= 1, 240)
    ADMIN_PASSWORD[0] = password
    admin = t.browser_login(USERNAME, password, 'admin')
    require_me = call(admin, '/api/me')
    t.require(require_me.get('anchor') == anchor, 'same person in Mail')
    t.check('test recipient seeded as administrator and signed in', anchor=anchor)
    return admin, anchor


def save_draft(admin, revision, draft):
    return call(admin, '/api/setup', {'revision': revision, 'draft': draft}, method='PUT')['state']['revision']


def worker_draft(cloud_bytes):
    return {'inbound': 'worker-r2', 'domain': DOMAIN, 'source_url': '', 'ingress_secret_ref': '',
            'notification_url': '', 'notification_secret_ref': '',
            'outbound': {'provider': '', 'host': '', 'port': 0, 'tls': '', 'username': '', 'secret_ref': ''},
            'limits': {'additional_mailboxes': 2, 'aliases': 10, 'mailbox_bytes': 2147483648,
                       'messages_per_minute': 30, 'cloud_bytes': cloud_bytes, 'delivered_days': 7},
            'limits_confirmed': True}


def drop_direct_receipt(admin):
    """Direct receipt and cloud sources are exclusive: switch to plain native admission."""
    native = json.loads(yaml.safe_load(Path(host.WORKSPACE / 'config.yml').read_text())
                        ['modules']['mail']['config']['native_inbound'])
    if native.get('receiving_mode') == 'direct':
        native.pop('receiving_mode')
        native['generation'] = str(uuid.uuid4())
        core('config', 'set', '-w', host.WORKSPACE, '--json', 'mail.native_inbound',
             json.dumps(native, separators=(',', ':')))
        t.wait('Mail healthy after native_inbound change', lambda: call_ok(admin, '/healthz'), 600, 5)
    t.check('direct receipt declaration replaced before the cloud source install', native_inbound=native)
    return native


def worker_install_stages(operation):
    """Keep only the phase names for this test operation, never the journal contents."""
    path = host.CONSOLE / 'mail-installations' / 'main' / operation / 'journal.jsonl'
    allowed = {'prepared', 'worker-issued', 'worker-created', 'worker-conflict', 'bucket-issued',
               'bucket-conflict', 'reserved', 'version-issued', 'version-created', 'version-verified',
               'schedule-issued', 'schedule-verified', 'endpoint-issued', 'endpoint-configured', 'endpoint-verified'}
    try:
        phases = [json.loads(line)['stage'] for line in path.read_text().splitlines()]
        return [phase if phase in allowed else 'unknown' for phase in phases]
    except (OSError, ValueError, TypeError, KeyError):
        return ['unavailable']


def install_worker(admin, revision, tokens, name, capacity, drain_ids=()):
    """Install a Worker/R2 source through Mail and Core, apply it, return the active source."""
    CLOUD['resources'].append({'worker': name, 'bucket': name})
    RESULT['cloud'] = CLOUD
    (t.OUT / 'cloud-resources.json').write_text(json.dumps(CLOUD))
    install = {'revision': revision, 'operation_id': 'cfg-' + secrets.token_hex(16), 'account_id': ACCOUNT,
               'zone_id': ZONE, 'worker': name, 'bucket': name, 'capacity_bytes': capacity,
               'drain_ids': list(drain_ids), 'routing_token': tokens['routing'], 'observation_token': tokens['observe']}

    def install_step(body):
        # A new workers.dev endpoint becomes reachable a little later; the product
        # answers 503 install-unknown and the UI asks to retry the same operation ID.
        for attempt in range(1, 11):
            value = call(admin, '/api/setup/worker-install', body, expect=(200, 503), timeout=240)
            if admin.calls[-1]['status'] == 200:
                RESULT.setdefault('install_attempts', {})[f"{name}:{body['action']}"] = attempt
                return value
            time.sleep(30)
        raise t.Failed(f"worker-install {body['action']}: still unknown after 10 attempts")

    try:
        prepared = install_step({**install, 'action': 'prepare', 'deployment_token': tokens['mgmt']})
    except t.Failed:
        RESULT.setdefault('install_failure_stages', {})[name] = worker_install_stages(install['operation_id'])
        raise
    t.require(prepared.get('state') == 'prepared' and prepared.get('enabled') is False, f'prepare: {prepared}')
    committed = install_step({**install, 'action': 'commit'})
    t.require(committed.get('state') == 'configured' and committed.get('enabled') is False, f'commit: {committed}')
    source_id = committed.get('source_id')
    t.check(f'Mail installed the Worker and R2 source {name} through Core', prepared=prepared, committed=committed,
            drain_ids=list(drain_ids))
    applied = core('apply', '-w', host.WORKSPACE, '--allow-risky', '-y', '--json', timeout=1800)
    t.check('administrator applied the committed configuration', active_deployment=applied.get('active_deployment'))
    return t.wait('active source in Mail', lambda: source_mode(admin, source_id, 'active'), 600, 5)


def source_mode(admin, source_id, mode):
    for s in call(admin, '/api/ingress').get('sources', []):
        if s.get('id') == source_id and s.get('mode') == mode and DOMAIN in (s.get('domains') or []):
            return s
    return None


def save_source_address(admin, revision, draft, source):
    """The administrator saves the installed source address shown by Mail into the draft;
    readiness binds activation proofs only to the source the saved draft names."""
    t.require(str(source.get('origin', '')).startswith('https://') and source['origin'].endswith('.workers.dev'),
              f'installed source address shown: {source.get("origin")}')
    draft = {**draft, 'source_url': source['origin']}
    revision = save_draft(admin, revision, draft)
    t.check('installed source address saved in the draft', source_url=source['origin'], revision=revision)
    return revision, draft


def inbound_verify(admin, revision, source_id, box_id, address):
    """Automatic public-MX inbound verification on one of the admin's addresses, through activate."""
    op = 'verify-' + secrets.token_hex(16)
    started = call(admin, '/api/setup/verification/inbound', {
        'operation_id': op, 'revision': revision, 'source_id': source_id, 'mailbox_id': box_id,
        'address': address, 'stimulus_mode': 'automatic-public-mx-once'}, timeout=100)
    views = [started]
    view = call(admin, '/api/setup/verification/inbound?operation_id=' + op)['inbound']
    try:
        deadline = time.monotonic() + 1800
        while view['state'] != 'activated':
            t.require(time.monotonic() < deadline, 'inbound verification did not finish')
            actions = [a for a in STEP_ORDER if a in view['permitted_actions']]
            if not actions:
                # e.g. waiting for the puller; read again
                time.sleep(10)
                view = call(admin, '/api/setup/verification/inbound?operation_id=' + op)['inbound']
                views.append(view)
                t.require(view['run_state'] not in ('failed', 'unknown', 'expired', 'invalidated', 'cancelled'),
                          f'inbound run {view["run_state"]}: {view["reason"]}')
                continue
            name_ = actions[0]
            reply = call(admin, f'/api/setup/verification/inbound/{name_}', {
                'operation_id': op, 'version': view['version'], 'gate_version': view['gate_version'],
                'stimulus_mode': view['mode']}, timeout=360)
            view = reply['inbound']
            views.append({'action': name_, **view})
            print('step', name_, view['state'], view['reason'], flush=True)
    except BaseException:
        _dump_inbound_failure(views)
        raise
    t.require(view['source_chain_verified'] and view['public_path_verified'] and view['native_state'] == 'stored',
              f'activated view proofs: {view}')
    (t.OUT / f'inbound-views-{source_id}-{op}.json').write_text(json.dumps(views, indent=1))
    t.check('public MX -> configured source -> Mail -> DMS stored and activated', source=source_id, state=view['state'],
            steps=[(s['name'], s['state']) for s in view['steps']])
    # The canary landed in the target mailbox and nowhere else.
    stored = t.sql_json("SELECT state,mailbox_id::text,address,native_started_at IS NOT NULL AS native "
                        f"FROM mail.setup_verification_inbound WHERE id='{view['canary_id']}'")
    t.require(len(stored) == 1 and stored[0]['mailbox_id'] == box_id, f'canary row {stored}')
    t.check('verification message bound to the selected mailbox', canary=stored[0])
    return view


def wait_inbound_enabled(admin, revision):
    """Until activation every coordinator cycle reports activation-required, so the
    dependency check is failed; it passes after the next complete cycle (15 s
    period plus the route rules written for the newly activated source)."""
    full = verify(admin, revision)
    deadline = time.monotonic() + 180
    while summary(full)['inbound_enabled'] is not True and time.monotonic() < deadline:
        time.sleep(10)
        full = verify(admin, revision)
    after = summary(full)
    if after['inbound_enabled'] is not True:
        _dump_readiness_failure(full)
    inbound_checks = ['activation', 'source_access', 'cloud_storage', 'routing', 'local_delivery', 'dns', 'limits']
    t.require(after['inbound_enabled'] is True, f'inbound enabled: {after}')
    t.require(all(after['checks'].get(c) in ('passed', 'not-applicable') for c in inbound_checks), f'inbound checks: {after}')
    return after


def find_box(admin, address):
    """The ready mailbox holding the address, or None while it is absent or pending."""
    return next((b for b in call(admin, '/api/mailboxes')['mailboxes']
                 if address in (b.get('addresses') or []) and b.get('status') == 'ready'), None)


def own_box(admin, address):
    box = find_box(admin, address)
    t.require(box is not None, f'ready mailbox holds {address}')
    return box


def main():
    t.OUT.mkdir(parents=True, exist_ok=True, mode=0o700)
    _disable_dnsbl()
    tokens = read_tokens()
    admin, _ = seed_admin()

    # 2-3. Save a worker-r2 draft; before any source exists it cannot be enabled.
    revision = call(admin, '/api/setup')['state']['revision']
    draft = worker_draft(2147483648)
    revision = save_draft(admin, revision, draft)
    before = summary(verify(admin, revision))
    t.require(before['can_enable'] is False and before['inbound_enabled'] is False and before['enabled'] is False,
              f'no source: cannot enable {before}')
    t.check('without a source setup cannot be enabled', verify=before)
    drop_direct_receipt(admin)

    # 3-4. Install, apply; the committed source is active in the running Mail service.
    source = install_worker(admin, revision, tokens, f'anas-acc-{secrets.token_hex(3)}', 2147483648)
    revision, draft = save_source_address(admin, revision, draft, source)
    mid = verify(admin, revision)
    t.require(mid['inbound_enabled'] is False and mid['can_enable'] is False, f'installed but unverified: {summary(mid)}')
    t.check('installed source is active but not yet enableable', source=source, verify=summary(mid))

    # 5. Inbound verification on the admin's own mailbox.
    address = f'{USERNAME}@{DOMAIN}'
    inbound_verify(admin, revision, source['id'], own_box(admin, address)['id'], address)

    # 6. Inbound is enableable; overall stays off without outbound proof.
    after = wait_inbound_enabled(admin, revision)
    t.require(after['enabled'] is False and after['outbound_verified'] is False, f'outbound still unverified: {after}')
    ready = call(admin, '/readyz', expect=(200, 503))
    t.check('inbound enabled from actual proofs; outbound remains unverified', verify=after,
            readyz={'status': admin.calls[-1]['status'],
                    'checks': {c['id']: c['state'] for c in ready.get('checks', [])}})

if __name__ == '__main__':
    result = {'case': 'MAILMOD-T-124', 'requirements': ['MAILMOD-R-039', 'MAILMOD-R-065', 'MAILMOD-R-070'],
              'passed': False}
    try:
        main()
        result['passed'] = True
    except Exception as e:
        result['error'] = f'{type(e).__name__}: {e}'
    finally:
        for n in ('mgmt', 'routing', 'observe'):
            (CF / f'cf-{n}-token').unlink(missing_ok=True)
    result['checks'] = t.CHECKS
    result.update(RESULT)
    t.OUT.mkdir(parents=True, exist_ok=True, mode=0o700)
    t.save('api-calls.json', {label: s.calls for label, s in t.SESSIONS})
    t.save('result.json', result)
    print(json.dumps({k: result[k] for k in ('passed', 'error') if k in result}))
    sys.exit(0 if result['passed'] else 1)
