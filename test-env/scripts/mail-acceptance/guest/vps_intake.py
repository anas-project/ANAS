#!/usr/bin/env python3
# TEST_CASES: MAILMOD-T-130, MAILMOD-T-131, MAILMOD-T-132
"""MAILMOD-T-130: self-managed VPS direct receipt, envelope binding, offline retention and final receipts.

Covers MAILMOD-R-039, R-075 and the VPS half of R-041, R-057, R-059 and R-060 on a formal install whose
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
  5. with Mail stopped, the VPS retains two messages. Exclude the first target from its
     local binding, then start Mail. The primary still receives. Verify isolation and the
     administrator's error history, restore the binding and verify one delivery to the original
     additional box. Restart again and check for duplicates
  6. the final receipt is idempotent at the VPS: the same receipt is accepted again, a receipt
     with another digest is refused (409), the delivery record is unchanged
  7. capacity (the relay is installed with 5 MiB, of which 4 MiB is the fixed control reserve):
     with Mail stopped, three 300 KiB messages fit but a 192 KiB message gets 451 at DATA; the
     accepted ones stay on the VPS. The VPS status and Mail verification both report pressure. After Mail starts and pulls them,
     resending the refused message is accepted (delivered originals give way), delivered once,
     and enough space remains for another message of that size, so the alert clears
Writes JSON evidence under argv[1]; reads the VPS inputs from argv[2] (removed afterwards).
"""
import hashlib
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
CAPACITY = 5 * 1024 ** 2
FILL = 300 * 1024
RETRY = 192 * 1024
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


def reject_forward_loop(admin, revision):
    # This must stop at input validation, before any SSH or Cloudflare call.
    revision = se.save_draft(admin, revision, {**vps_draft(), 'inbound': 'cloud-relay'})
    body = {'revision': revision, 'operation_id': 'cfg-' + secrets.token_hex(16), 'action': 'publish',
            'capacity_bytes': CAPACITY, 'drain_ids': [], 'ssh_host': 'test.invalid', 'ssh_port': 2222,
            'ssh_user': 'test', 'ssh_host_key': 'unused', 'ssh_private_key': 'unused',
            'tls_certificate': 'unused', 'tls_private_key': 'unused', 'smtp_hostname': 'test.invalid',
            'account_id': '1' * 32, 'zone_id': '2' * 32, 'routing_token': 'r' * 40, 'destination_token': 'd' * 40,
            'forward_domain': DOMAIN}
    result = se.call(admin, '/api/setup/vps-install', body, expect=(400,))
    t.require(result == {'error': 'forwarding-loop'}, f'same-domain forwarding: {result}')
    t.check('same-domain forwarding rejected before installation', reason=result['error'])
    return revision


def install_vps(admin, revision):
    """Install the relay on the VPS through Mail and Core, apply it, return the active source."""
    body = {'revision': revision, 'operation_id': 'cfg-' + secrets.token_hex(16), 'capacity_bytes': CAPACITY, 'drain_ids': [],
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


def big_message(rcpt, subject, size):
    line = 'ANAS T-130 capacity filler ' + 'x' * 47 + '\r\n'
    return ci.message(rcpt, subject, []) + (line * (size // len(line))).encode()


def submit_raw(rcpt, raw):
    """One SMTP transaction to the VPS: (code, reply); 250 when accepted."""
    smtp = ci.smtplib.SMTP(timeout=120, local_hostname=f'mailstore.{DOMAIN}')
    try:
        smtp.connect(VPS['ip'], 25)
        smtp._host = VPS['smtp_hostname']
        smtp.starttls(context=ci.ssl.create_default_context())
        smtp.ehlo()
        smtp.sendmail(rcpt, [rcpt], raw)
        return 250, ''
    except ci.smtplib.SMTPDataError as e:
        return e.smtp_code, e.smtp_error.decode(errors='replace')
    finally:
        try:
            smtp.quit()
        except Exception:
            pass


def capacity(source, box, primary, tag, revision):
    # 1 MiB available for originals. After 3 x 300 KiB, about 124 KiB remains.
    # Once delivered, one 300 KiB original can give way to the 192 KiB resend,
    # leaving about 232 KiB. An equal-sized resend would leave the alert active.
    accepted = [big_message(primary, f'capacity-{tag}-{i}', FILL) for i in range(3)]
    retry = big_message(primary, f'capacity-{tag}-retry', RETRY)
    expected = {hashlib.sha256(raw).hexdigest() for raw in accepted}
    refusal_digest = hashlib.sha256(retry).hexdigest()
    vps_before = {m['metadata']['message_id'] for m in ci.worker_messages(source)}
    own_before = {r['id'] for r in ci.box_rows(box['id'])}

    def delivered(digests):
        rows = [r for r in ci.box_rows(box['id']) if r['id'] not in own_before]
        if len(rows) != len(digests) or {r['sha256'] for r in rows} != digests:
            return None
        return rows if all(r['completed'] and r['acked'] and r['native_state'] in ('stored', 'processed')
                           and r['address'] == primary for r in rows) else None

    subprocess.run(['docker', 'stop', '-t', '30', t.PREFIX + 'mail'], check=True, timeout=120)
    try:
        for raw in accepted:
            code, reply = submit_raw(primary, raw)
            t.require(code == 250, f'capacity filler accepted: {code} {reply}')
        code, reply = submit_raw(primary, retry)
        t.require(code == 451, f'capacity refusal at DATA is temporary: {code} {reply}')
        kept = [m for m in ci.worker_messages(source) if m['metadata']['message_id'] not in vps_before]
        t.require(len(kept) == len(accepted) and {m['metadata']['sha256'] for m in kept} == expected
                  and all(not m.get('delivery') and m['metadata']['mailbox_id'] == box['id'] for m in kept),
                  f'accepted originals kept on VPS: {kept}')
        code_status, status = ci.worker(source, 'GET', '/v1/status')
        t.require(code_status == 200 and status['capacity_bytes'] == CAPACITY
                  and 0 <= CAPACITY - status['used_bytes'] < len(retry)
                  and (status.get('alert') or {}).get('code') == 'capacity-or-admission-limit',
                  f'VPS status alert {status}')
    finally:
        subprocess.run(['docker', 'start', t.PREFIX + 'mail'], check=True, timeout=120)
    t.check('VPS full: 451 at DATA, accepted mail retained and capacity alert present',
            accepted=sorted(expected), refused=refusal_digest, code=code, reply=reply, used=status['used_bytes'],
            capacity=CAPACITY, required=len(retry))

    t.wait('accepted mail pulled, stored and acknowledged', lambda: delivered(expected), 900, 15)
    ci.wait_mail_http('capacity-restart')
    blocked = ci.wait_failure(revision, 'cloud_storage', 'source-storage-pressure')
    t.check('Mail reports the capacity alert and does not advertise inbound readiness', storage=blocked)
    code, reply = submit_raw(primary, retry)
    t.require(code == 250, f'resent message accepted after the NAS pulled: {code} {reply}')
    rows = t.wait('resent message delivered once', lambda: delivered(expected | {refusal_digest}), 900, 15)
    code_status, status = ci.worker(source, 'GET', '/v1/status')
    t.require(code_status == 200 and status['capacity_bytes'] == CAPACITY
              and CAPACITY - status['used_bytes'] >= len(retry) and status.get('alert') is None,
              f'VPS has space for another message and clears alert: {status}')
    storage = reasons(se.fresh_admin(), revision)['cloud_storage']
    t.require(storage in [('unknown', 'storage-roundtrip-unverified'), ('passed', 'original-source-raw-roundtrip-proved')],
              f'capacity recovered without inventing new proof: {storage}')
    t.check('originals and resend delivered once, space recovered and alert cleared', storage=storage,
            delivered=rows, used=status['used_bytes'], free=CAPACITY - status['used_bytes'], required=len(retry))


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
    revision = reject_forward_loop(admin, revision)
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
        blocked = ci.wait_failure(revision, 'source_access', 'source-unreachable')
    finally:
        block_vps(False)
    restored = se.wait_inbound_enabled(se.fresh_admin(), revision)
    t.check('VPS connection failure distinguished from an unknown read, readiness restored after reconnecting',
            source_access=blocked, inbound=restored['inbound_enabled'])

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

    # 5. Offline retention, isolation, recovery and restart.
    done, record = ci.offline_recovery(source, primary, box['id'], extra, extra_box, tag)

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

    # 7. Capacity.
    capacity(source, box, primary, tag, revision)


if __name__ == '__main__':
    result = {'case': 'MAILMOD-T-130', 'requirements': ['MAILMOD-R-039', 'MAILMOD-R-041', 'MAILMOD-R-057', 'MAILMOD-R-059',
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
