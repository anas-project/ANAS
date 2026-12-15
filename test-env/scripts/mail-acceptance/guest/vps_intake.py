#!/usr/bin/env python3
# TEST_CASES: MAILMOD-T-130
"""MAILMOD-T-130: self-managed VPS direct receipt, envelope binding, offline retention and final receipts.

Covers MAILMOD-R-075 and the VPS half of R-041, R-057, R-059 and R-060 on a formal install whose
mail domain's public MX points at a test VPS (no Cloudflare on the mail path). The VPS root
already published the relay bootstrap program and installed the restricted `anasmaildeploy`
SSH account for the test key (operator steps, see the case cleanup). Runs as root inside a group
VM booted from a baseline for that domain, with guest networking on. Steps:
  1. seed the administrator `nan_mail_user`; save a vps-direct draft whose source address is the
     VPS HTTPS origin; replace the direct-receipt declaration; Mail installs the relay over the
     restricted SSH account (publish, activate, prepare, commit); the administrator applies it.
     The AD DNS zone is the mail domain and does not forward missing names, so the administrator
     first adds the VPS host to that internal zone (samba-tool)
     before verification, readiness names each missing proof
  2. inbound verification on the admin's own mailbox in automatic-public-mx-once mode: Mail
     submits one message to the domain's public MX (the VPS port 25); the VPS stores it; Mail
     pulls it and delivers it to DMS; inbound becomes enableable. With the VPS HTTPS origin
     blocked from the NAS, source access is no longer passed and shows its reason; it recovers
  3. alias.add and additional.create; envelope binding: a message to the additional address whose
     To/Cc/Received/Delivered-To name other addresses lands only in the additional box; a Bcc to
     the alias (header To: names the additional address) lands only in the own box; the VPS
     records the envelope recipient as accepted_address
  4. an address Mail never bound is refused at SMTP; alias.remove closes the binding and the VPS
     then refuses the alias; the primary address still receives
  5. Mail stopped (NAS offline): the VPS accepts and keeps a public message with its target and
     imports nothing; after Mail starts it is pulled, stored and acknowledged, and the VPS holds
     the final receipt. Another restart and two poll periods do not import it again
  6. the final receipt is idempotent at the VPS: the same receipt is accepted again, a receipt
     with another digest is refused (409), the delivery record is unchanged
Writes JSON evidence under argv[1]; reads the VPS inputs from argv[2] (removed afterwards).
"""
import json
import secrets
import subprocess
import sys
import time
import traceback
from pathlib import Path

import cloud_intake as ci
import source_enable as se
import transfer as t

DOMAIN = t.DOMAIN
USERNAME = se.USERNAME
GIB = 1024 ** 3
INPUTS = Path(sys.argv[2]) if len(sys.argv) > 2 else Path('/root/vps')
VPS = json.loads((INPUTS / 'vps.json').read_text()) if (INPUTS / 'vps.json').is_file() else {}


def vps_draft():
    return {**se.worker_draft(GIB), 'inbound': 'vps-direct', 'source_url': VPS['origin']}


def internal_dns_record():
    """The AD DNS zone is the mail domain and does not forward names it lacks, so Mail cannot
    resolve the VPS host under it; the administrator adds the host to the internal zone."""
    host = VPS['ssh_host']
    t.require(host.endswith('.' + DOMAIN), f'VPS host {host} is under the AD zone {DOMAIN}')
    name = host[:-len(DOMAIN) - 1]
    out = subprocess.run(['docker', 'exec', t.PREFIX + 'samba_dc', 'samba-tool', 'dns', 'add', '127.0.0.1', DOMAIN,
                          name, 'A', VPS['ip'], '-P'], capture_output=True, text=True, timeout=60)
    t.require(out.returncode == 0, f'internal DNS record: {out.stdout[-300:]} {out.stderr[-300:]}')
    t.check('administrator added the VPS host to the internal AD DNS zone', host=host, address=VPS['ip'])


def install_vps(admin, revision):
    """Install the relay on the VPS through Mail and Core, apply it, return the active source."""
    body = {'revision': revision, 'operation_id': 'cfg-' + secrets.token_hex(16), 'capacity_bytes': GIB, 'drain_ids': [],
            'ssh_host': VPS['ssh_host'], 'ssh_port': VPS['ssh_port'], 'ssh_user': VPS['ssh_user'],
            'ssh_host_key': VPS['ssh_host_key'], 'ssh_private_key': (INPUTS / 'vps-deploy').read_text(),
            'tls_certificate': (INPUTS / 'vps-cert.crt').read_text(), 'tls_private_key': (INPUTS / 'vps-cert.key').read_text(),
            'smtp_hostname': VPS['smtp_hostname'], 'ipv4_only': True}
    states = {}
    for action, want in (('publish', 'published'), ('activate', 'activated'), ('prepare', 'prepared'), ('commit', 'configured')):
        for attempt in range(1, 7):
            value = se.call(admin, '/api/setup/vps-install', {**body, 'action': action}, expect=(200, 503), timeout=600)
            if admin.calls[-1]['status'] == 200:
                break
            t.require(attempt < 6, f'vps-install {action}: still unknown after {attempt} attempts')
            time.sleep(30)
        t.require(value.get('state') == want and value.get('enabled') is False, f'vps-install {action}: {value}')
        states[action] = {'state': value['state'], 'source_id': value.get('source_id'), 'attempts': attempt}
    source_id = states['commit']['source_id']
    t.check('Mail installed the relay on the VPS over the restricted SSH account', states=states,
            ssh={k: VPS[k] for k in ('ssh_host', 'ssh_port', 'ssh_user')})
    applied = se.core('apply', '-w', se.host.WORKSPACE, '--allow-risky', '-y', '--json', timeout=1800)
    t.check('administrator applied the committed configuration', active_deployment=applied.get('active_deployment'))
    source = t.wait('active VPS source in Mail', lambda: se.source_mode(admin, source_id, 'active'), 600, 5)
    t.require(source.get('origin') == VPS['origin'], f'source address {source.get("origin")}')
    return source


def reasons(admin, revision):
    return {c['id']: (c['state'], c['reason']) for c in se.verify(admin, revision).get('checks', [])}


def block_vps(on):
    """Reject the Mail container's connections to the VPS HTTPS origin (DOCKER-USER chain)."""
    rule = ['DOCKER-USER', '-d', VPS['ip'], '-p', 'tcp', '--dport', str(VPS['https_port']), '-j', 'REJECT']
    if on:
        subprocess.run(['iptables', '-I', *rule], check=True, timeout=30)
    else:
        while subprocess.run(['iptables', '-D', *rule], capture_output=True, timeout=30).returncode == 0:
            pass


def refused(rcpt, subject, label):
    """A public message to rcpt is refused at SMTP; retried while a binding change propagates."""
    deadline = time.monotonic() + 300
    while True:
        outcome, detail = ci.submit(rcpt, ci.message(rcpt, subject, []))
        if outcome == 'refused':
            return detail
        t.require(time.monotonic() < deadline, f'{label}: {outcome} {detail}')
        time.sleep(20)


def main():
    t.OUT.mkdir(parents=True, exist_ok=True, mode=0o700)
    t.require(DOMAIN == VPS.get('domain'), f'baseline domain {DOMAIN} is the VPS test domain {VPS.get("domain")}')
    se._disable_dnsbl()
    admin, anchor = se.seed_admin()
    tag = secrets.token_hex(3)
    primary = f'{USERNAME}@{DOMAIN}'

    # 1. vps-direct draft, install, apply.
    revision = se.call(admin, '/api/setup')['state']['revision']
    revision = se.save_draft(admin, revision, vps_draft())
    se.drop_direct_receipt(admin)
    internal_dns_record()
    source = install_vps(admin, revision)

    # Installed but not verified: the missing proofs are named.
    before = reasons(admin, revision)
    want = {'cloud_storage': 'storage-roundtrip-unverified', 'routing': 'recipient-routing-unverified',
            'local_delivery': 'local-delivery-unverified', 'activation': 'current-activation-proof-required'}
    t.require(all(before.get(k, ('', ''))[1] == r and before[k][0] != 'passed' for k, r in want.items()),
              f'unverified reasons: {before}')
    t.check('installed VPS source without verification: each missing proof shown with its reason', checks=before)

    # 2. Public MX -> VPS -> Mail -> DMS.
    box = se.own_box(admin, primary)
    se.inbound_verify(admin, revision, source['id'], box['id'], primary)
    after = se.wait_inbound_enabled(admin, revision)
    t.check('inbound enabled from the VPS proofs', verify=after)

    # VPS unreachable from the NAS: source access is no longer passed and says why; recovers.
    block_vps(True)
    try:
        blocked = t.wait('source access no longer passed while the VPS is unreachable', lambda: (
            lambda r: r if r['source_access'][0] != 'passed' else None)(reasons(admin, revision)), 600, 15)
    finally:
        block_vps(False)
    t.wait('source access passed again after the VPS is reachable', lambda: (
        lambda r: r if r['source_access'][0] == 'passed' else None)(reasons(admin, revision)), 600, 15)
    t.check('VPS unreachable: source access not passed with its reason; passes again when reachable',
            source_access=blocked['source_access'], inbound=se.summary(se.verify(admin, revision))['inbound_enabled'])

    # 3. Envelope binding.
    alias, extra = f'intake-{tag}@{DOMAIN}', f'extra-{tag}@{DOMAIN}'
    ci.address_write(anchor, 'alias.add', alias, box['id'])
    _, created = ci.address_write(anchor, 'additional.create', extra)
    extra_box = created['mail']['mailbox_id']
    t.wait('additional box ready', lambda: se.find_box(se.fresh_admin(), extra), 300, 5)
    own_before, extra_before, total = ci.box_rows(box['id']), ci.box_rows(extra_box), ci.all_rows()
    forged = [('To', f'<{alias}>'), ('Cc', f'<admin@{DOMAIN}>'), ('Delivered-To', f'admin@{DOMAIN}'),
              ('Received', f'from forged.invalid by mx.{DOMAIN} for <admin@{DOMAIN}>; '
                           f'{time.strftime("%a, %d %b %Y %H:%M:%S +0000", time.gmtime())}')]
    sent_forged = ci.send_ok(extra, f'forged-{tag}', forged)
    got = ci.new_row(extra_box, extra_before, 'forged-header message in the additional box')
    meta = ci.worker_message(source, got['message_id'], extra_box)['metadata']
    t.require(meta['accepted_address'] == extra and meta['mailbox_id'] == extra_box, f'VPS metadata {meta}')
    t.require(ci.box_rows(box['id']) == own_before, 'forged headers put nothing in the own box')
    sent_bcc = ci.send_ok(alias, f'bcc-{tag}', [('To', f'<{extra}>')])
    got_bcc = ci.new_row(box['id'], own_before, 'Bcc message in the own box')
    meta_bcc = ci.worker_message(source, got_bcc['message_id'], box['id'])['metadata']
    t.require(meta_bcc['accepted_address'] == alias, f'VPS metadata {meta_bcc}')
    time.sleep(90)  # two poll periods: nothing else may appear
    t.require(len(ci.box_rows(extra_box)) == len(extra_before) + 1 and ci.all_rows() == total + 2,
              f'only the envelope targets got the two messages: {ci.all_rows()} rows, was {total}')
    t.check('mailbox chosen by the envelope recipient; forged To/Cc/Received/Delivered-To and Bcc change nothing',
            forged=sent_forged, forged_row=got, forged_vps=meta, bcc=sent_bcc, bcc_row=got_bcc, bcc_vps=meta_bcc)

    # 4. Unknown and removed addresses are refused at SMTP.
    unknown = refused(f'nobody-{tag}@{DOMAIN}', f'unknown-{tag}', 'address never bound')
    ci.address_write(anchor, 'alias.remove', alias, box['id'])
    closed = t.wait('VPS binding closed for the removed alias', lambda: t.sql_json(
        f"SELECT closed_sequence FROM mail.ingress_binding WHERE address='{alias}' AND closed_sequence IS NOT NULL"), 300, 10)
    own_before = ci.box_rows(box['id'])
    removed = refused(alias, f'removed-{tag}', 'removed alias')
    sent_primary = ci.send_ok(primary, f'primary-after-remove-{tag}')
    got_primary = ci.new_row(box['id'], own_before, 'primary still receives after the alias removal')
    t.require(len(ci.box_rows(box['id'])) == len(own_before) + 1, 'nothing delivered for the removed alias')
    t.check('unbound and removed addresses refused at SMTP by the VPS; the primary still receives',
            unknown=unknown, closed=closed, removed=removed, primary=sent_primary, row=got_primary)

    # 5. NAS offline: the VPS keeps the message; pulled once after Mail starts.
    vps_before = {m['metadata']['message_id'] for m in ci.worker_messages(source)}
    own_before = ci.box_rows(box['id'])
    subprocess.run(['docker', 'stop', '-t', '30', t.PREFIX + 'mail'], check=True, timeout=120)
    try:
        sent_offline = ci.send_ok(primary, f'offline-{tag}')
        kept = t.wait('message kept on the VPS while Mail is offline', lambda: [
            m for m in ci.worker_messages(source) if m['metadata']['message_id'] not in vps_before
            and m['metadata']['accepted_address'] == primary], 300, 10)
        t.require(len(kept) == 1 and not kept[0].get('delivery') and kept[0]['bytes'] > 0, f'kept {kept}')
        time.sleep(180)
        t.require(t.sql(f"SELECT count(*) FROM mail.ingress_message WHERE message_id='{kept[0]['metadata']['message_id']}'") == '0',
                  'not imported while offline')
    finally:
        subprocess.run(['docker', 'start', t.PREFIX + 'mail'], check=True, timeout=120)
    t.check('Mail offline: the VPS accepted the message and kept original and target', sent=sent_offline, kept=kept[0])
    got_offline = ci.new_row(box['id'], own_before, 'offline message pulled after Mail started', timeout=900)
    done = ci.completed(got_offline['id'], 'offline message acknowledged and complete')
    t.require(done['acked'] and done['native_state'] in ('stored', 'processed'), f'NAS state {done}')
    record = ci.worker_message(source, done['message_id'], box['id'])
    t.require((record.get('delivery') or {}).get('receipt_id') == done['id'] and record['delivery']['sha256'] == done['sha256'],
              f'VPS final receipt {record.get("delivery")} for {done}')
    subprocess.run(['docker', 'restart', '-t', '30', t.PREFIX + 'mail'], check=True, timeout=180)
    time.sleep(150)
    t.require(t.sql(f"SELECT count(*) FROM mail.ingress_message WHERE message_id='{done['message_id']}'") == '1'
              and len(ci.box_rows(box['id'])) == len(own_before) + 1, 'not imported again after a restart')
    t.check('after Mail started: pulled, stored in DMS, NAS acknowledged/complete, VPS holds the final receipt; '
            'another restart and two poll periods import nothing again', nas=done, vps=record['delivery'])

    # 6. Final receipt idempotent at the VPS.
    receipt = {'id': done['id'], 'mailbox_id': box['id'], 'sha256': done['sha256'], 'state': record['delivery']['state']}
    body = {'source_id': source['id'], 'generation': source['generation'], 'receipt': receipt}
    path = f'/v1/messages/{done["message_id"]}/ack?target={box["id"]}'
    again = ci.worker(source, 'POST', path, body)
    other = ci.worker(source, 'POST', path, {**body, 'receipt': {**receipt, 'sha256': '0' * 64}})
    t.require(again[0] == 200 and other[0] == 409, f'receipt replay {again}, conflicting receipt {other}')
    unchanged = ci.worker_message(source, done['message_id'], box['id'])['delivery']
    t.require(unchanged == record['delivery'], f'delivery record unchanged: {unchanged}')
    t.check('same final receipt accepted again; a conflicting receipt refused; delivery record unchanged',
            replay=again[0], conflict=other)


if __name__ == '__main__':
    result = {'case': 'MAILMOD-T-130', 'requirements': ['MAILMOD-R-041', 'MAILMOD-R-057', 'MAILMOD-R-059',
                                                         'MAILMOD-R-060', 'MAILMOD-R-075'], 'passed': False}
    try:
        main()
        result['passed'] = True
    except Exception as e:
        result['error'] = f'{type(e).__name__}: {e}'
        result['traceback'] = traceback.format_exc()
        ci.dump_failure()
    finally:
        for n in ('vps-deploy', 'vps-cert.key', 'vps-cert.crt', 'vps.json'):
            (INPUTS / n).unlink(missing_ok=True)
    result['checks'] = t.CHECKS
    t.OUT.mkdir(parents=True, exist_ok=True, mode=0o700)
    t.save('api-calls.json', {label: s.calls for label, s in t.SESSIONS})
    t.save('result.json', result)
    print(json.dumps({k: result[k] for k in ('passed', 'error') if k in result}))
    sys.exit(0 if result['passed'] else 1)
