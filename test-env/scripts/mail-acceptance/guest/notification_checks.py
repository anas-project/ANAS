# TEST_CASES: MAILMOD-T-131, MAILMOD-T-132
"""Exercise signed notifications, polling and independent delivery receipts on both real sources."""
import hashlib
import re
import secrets
import subprocess
import time
import uuid
from datetime import datetime
from pathlib import Path

import cloud_intake as ci
import transfer as t


def run(source, primary, box_id, bridge):
    instance = Path('/var/lib/cloud/data/instance-id').read_text().strip()
    t.require(t.PREFIX == 'acc_' and re.fullmatch(r'anas-mail-acc-[a-f0-9]{8}', instance),
              'offline notification test requires a disposable acceptance VM')
    scope = f"source_id='{uuid.UUID(source['id'])}' AND generation='{uuid.UUID(source['generation'])}'"
    endpoint = bridge.origin + '/api/ingress/notify'
    known = {m['metadata']['message_id'] for m in ci.worker_messages(source)}
    total = ci.all_rows()
    tag = secrets.token_hex(6)

    def recent_poll():
        # Start just after a successful scan, with nearly the full idle minute left.
        return t.wait('recent successful idle poll', lambda: t.sql(
            f"SELECT extract(epoch FROM last_success) FROM mail.ingress_poll WHERE {scope} "
            "AND lease_token IS NULL AND last_error='' AND last_success > clock_timestamp()-interval '4 seconds'"),
            240, 1)

    def send(mode):
        bridge.mode = mode
        before = ci.box_rows(box_id)
        marker = f'notify-{mode}-{tag}'
        sent = ci.send_ok(primary, marker)
        event = t.wait(f'signed {mode} notification', lambda: next((
            e for e in bridge.events if e['mode'] == mode and e['message_id'] not in known and e['status']), None),
            180, 1)
        mid = event['message_id']
        t.require(event['status'] == (503 if mode == 'hold' else 202)
                  and (mode != 'pass' or event['recorded'])
                  and re.fullmatch(r'[A-Za-z0-9][A-Za-z0-9._:-]{0,127}', mid)
                  and event['schema'] == 'anas.mail-notification/v2' and event['endpoint'] == endpoint
                  and event['source_id'] == source['id'] and event['generation'] == source['generation']
                  and event['mailbox_id'] == box_id, f'unexpected signed notification: {event}')
        known.add(mid)
        t.check(f'signed v2 notification for {mode}', sent=sent, event=event)
        return mid, marker, before

    def source_result(mid, attempt):
        def observed():
            message = ci.worker_message(source, mid, box_id)
            n = message.get('notification') or {}
            if n.get('attempts') == attempt and n['state'] not in ('sending', 'pending'):
                return message
        return t.wait(f'persisted result of attempt {attempt}', observed, 45, 2)

    def notices(mid):
        return t.sql_json("SELECT notification_id, mailbox_id, state, endpoint, endpoint_signed_at, "
                          "body_sha256, received_at, completed_at, last_error FROM mail.ingress_notice "
                          f"WHERE {scope} AND message_id='{mid}'")

    def accepted(mid):
        rows = t.wait('durable notification accepted', lambda: [n for n in notices(mid)
                      if n['state'] == 'accepted'], 180, 2)
        n = rows[0]
        event = next(e for e in bridge.events if e['message_id'] == mid)
        t.require(notices(mid) == [n] and n['notification_id'] == event['notification_id']
                  and n['body_sha256'] == event['body_sha256']
                  and n['mailbox_id'] == box_id and n['endpoint'] == endpoint and n['endpoint_signed_at']
                  and n['completed_at'] and not n['last_error'], f'notification ledger: {rows}')
        return n

    def original(mid, marker):
        code, raw = ci.worker(source, 'GET', f'/v1/messages/{mid}/raw?target={box_id}', raw_body=True)
        t.require(code == 200 and marker.encode() in raw, f'retained original {mid}: HTTP {code}')
        return hashlib.sha256(raw).hexdigest()

    def delivered(mid, marker, before):
        row = ci.new_row(box_id, before, f'{marker} pulled', timeout=600)
        t.require(row['message_id'] == mid and row['address'] == primary, f'wrong target: {row}')
        done = ci.completed(row['id'], f'{marker} complete')
        message = ci.worker_message(source, mid, box_id)
        receipt = message.get('delivery') or {}
        t.require(done['acked'] and done['native_state'] in ('stored', 'processed')
                  and receipt.get('receipt_id') == done['id'] and receipt['state'] == done['native_state']
                  and receipt['acknowledged_at'] and receipt['sha256'] == done['sha256'] == original(mid, marker),
                  f'final receipt {receipt} for {done}')
        t.check(f'{marker} delivered and original retained', nas=done, receipt=receipt)
        return receipt

    def copies(marker):
        return t.sh(['docker', 'exec', t.PREFIX + 'mail_dms', 'find', '/var/mail', '-type', 'f',
                     '(', '-path', '*/cur/*', '-o', '-path', '*/new/*', ')',
                     '-exec', 'grep', '-lF', '--', marker, '{}', ';']).splitlines()

    # A signed notice must wake a new poll and start work before the idle timer could fire.
    baseline = recent_poll()
    fast, fast_marker, before = send('pass')
    notice = accepted(fast)
    wake = t.wait('wake after durable notice', lambda: t.sql_json(
        "SELECT p.last_attempt, m.created_at, extract(epoch FROM p.last_attempt) - "
        f"{baseline} AS poll_seconds, extract(epoch FROM m.created_at) - {baseline} AS task_seconds "
        "FROM mail.ingress_poll p JOIN mail.ingress_message m USING (source_id,generation) "
        "JOIN mail.ingress_notice n USING (source_id,generation,message_id,mailbox_id) "
        f"WHERE p.source_id='{source['id']}' AND p.generation='{source['generation']}' AND m.message_id='{fast}' "
        "AND p.last_attempt>=n.received_at AND m.created_at>=n.received_at"), 60, 1)
    t.require(len(wake) == 1 and 0 < wake[0]['poll_seconds'] < 60 and 0 < wake[0]['task_seconds'] < 60,
              f'notification must advance the poll and task: {wake}')
    first = delivered(fast, fast_marker, before)
    notified = source_result(fast, 1)['notification']
    t.require(notified['state'] == 'notified' and notified['http_status'] == 202 and notified['notified_at'],
              f'notification receipt: {notified}')
    t.check('authenticated notice advanced the idle poll and task', notice=notice, wake=wake[0], source=notified)

    # Withhold the real callback. Polling must complete delivery before either replay.
    baseline = recent_poll()
    late, late_marker, before = send('hold')
    failed = source_result(late, 1)['notification']
    t.require(failed['state'] == 'failed' and failed.get('http_status') == 503, f'withheld notice: {failed}')
    kept = original(late, late_marker)
    t.require(not ci.worker_message(source, late, box_id).get('delivery') and not notices(late),
              'original and target readable before polling and delivery')
    second = delivered(late, late_marker, before)
    t.require(second['sha256'] == kept, 'polling delivered the same retained original')
    interval = float(t.sql("SELECT extract(epoch FROM created_at) - "
                           f"{baseline} FROM mail.ingress_message WHERE {scope} AND message_id='{late}'"))
    t.require(interval >= 59 and not notices(late), f'polling without a notification: {interval}s')
    t.require(bridge.replay(late, tamper=True) == 401 and not notices(late), 'bad signature rejected before insert')
    t.require(bridge.replay(late) == 202, 'original signed late notice accepted')
    history = accepted(late)
    t.require(ci.worker_message(source, late, box_id)['delivery'] == second, 'late notice preserved delivery')
    t.check('polling delivered before replay, invalid signature rejected, late notice accepted once',
            poll_seconds=interval, source=failed, notice=history, receipt=second)

    # Preserve each durable result before the next try, including a timeout after 202 headers.
    subprocess.run(['docker', 'stop', '-t', '30', t.PREFIX + 'mail'], check=True, timeout=120)
    try:
        retry, retry_marker, before = send('retry')
        digest = original(retry, retry_marker)
        def attempts():
            return [e for e in bridge.events if e['message_id'] == retry]

        delays, due = [], []
        for attempt, status in enumerate((202, 429, 503), 1):
            t.wait(f'notification attempt {attempt}', lambda: len(attempts()) >= attempt
                   and attempts()[attempt - 1]['status'], 600, 2)
            events = attempts()
            event = events[attempt - 1]
            t.require(event['notification_id'] == events[0]['notification_id'] and event['status'] == status
                      and event['mode'] == 'retry' and event['mailbox_id'] == box_id and event['endpoint'] == endpoint,
                      f'notification attempts: {events}')
            delays.append(round(event['at'] - events[0]['at'], 3))
            message = source_result(retry, attempt)
            n = message['notification']
            t.require(not message.get('delivery') and n['state'] == ('failed' if attempt < 3 else 'exhausted')
                      and n.get('check') == ('timeout' if attempt == 1 else 'http-response')
                      and n.get('http_status') == status and not n.get('notified_at'), f'notification result: {n}')
            if attempt < 3:
                due.append(datetime.fromisoformat(n['next_attempt_at'].replace('Z', '+00:00')).timestamp())
            t.check(f'offline notification attempt {attempt}', event=event, elapsed=delays[-1], source=n)
        # Worker scans on a minute cron. Its requests can arrive later than the persisted deadlines.
        t.require(due[1] - due[0] == 240 and delays[1] >= 55 and delays[2] >= 295
                  and not n.get('next_attempt_at'), f'retry deadlines {due}, observed delays {delays}')
        time.sleep(75)
        current = ci.worker_message(source, retry, box_id)
        t.require(len(attempts()) == 3
                  and current['notification'] == n and not current.get('delivery') and digest == original(retry, retry_marker)
                  and not notices(retry) and ci.all_rows() == total + 2 and not copies(retry_marker),
                  'three attempts only, original retained without import, notification success or delivery')
        t.check('notification retries exhausted while offline, original intact', elapsed=delays, sha256=digest)
    finally:
        bridge.mode = 'pass'
        subprocess.run(['docker', 'start', t.PREFIX + 'mail'], check=True, timeout=120)

    third = delivered(retry, retry_marker, before)
    t.require(third['sha256'] == digest and not notices(retry)
              and ci.worker_message(source, retry, box_id)['notification'] == n,
              'recovery by polling leaves the exhausted notification separate')
    store = t.old_store_of(box_id)
    for mid, marker, receipt in ((fast, fast_marker, first), (late, late_marker, second), (retry, retry_marker, third)):
        paths = copies(marker)
        t.require(len(paths) == 1 and store in Path(paths[0]).parts
                  and ci.worker_message(source, mid, box_id)['delivery'] == receipt, f'one DMS copy and receipt: {mid}')
    t.require(ci.all_rows() == total + 3 and notices(fast) == [notice] and notices(late) == [history],
              'one durable task per message, no duplicated or rewritten notices')
    t.check('recovery preserves three distinct DMS deliveries, previous notices and final receipts')
