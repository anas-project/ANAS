#!/usr/bin/env python3
"""MAILMOD-T-123: end-to-end address transfer on account-name conflict (MAILMOD-R-068).

Runs as root inside a group VM booted from a Mail baseline. Steps:
  1. seed an old owner and an admin in Samba; wait for the anchor worker and Mail projection
  2. admin signs in through Portal -> IAM (headless Chromium) and opens Mail
  3. admin gives the old owner an additional mailbox: X (to transfer) as alias, Y as default
  4. a message to X is accepted over SMTP before the transfer (native admission evidence)
  5. Portal prepares the new account named after X -> Mail review -> Portal authorize ->
     Mail confirm -> steps observe-replacement .. complete
  6. replaying the last step and `recover` change nothing; both histories are complete
  7. the pre-transfer message stays in the old mailbox only; new mail to X lands in the
     new mailbox; old owner still has Y; the new person (granted the app groups in the DC as setup) signs in
Writes JSON evidence under the directory given as argv[1].
"""
import glob
import http.client
import json
import secrets
import shlex
import ssl
import subprocess
import sys
import time
import urllib.parse
import uuid
from pathlib import Path

DOMAIN = 'nan.hlong.wang'
ENTRY_IP = '10.0.2.15'
PORT = 10000
PREFIX = 'acc_'
WORKSPACE = Path('/srv/anas-acc/workspace')
TRUST = WORKSPACE / 'data/lego/certs/certificates/anas-trust-bundle.crt'
ORIGIN = {k: f'https://{k}.{DOMAIN}:{PORT}' for k in ('portal', 'mail', 'auth', 'webmail')}
OUT = Path(sys.argv[1]) if len(sys.argv) > 1 else Path('/srv/anas-acc/t123')
CHECKS = []


class Failed(Exception):
    pass


def require(value, label):
    if not value:
        raise Failed(label)


def check(label, **detail):
    CHECKS.append({'check': label, **detail})
    print('PASS', label, flush=True)


def save(name, value):
    (OUT / name).write_text(json.dumps(value, indent=1, ensure_ascii=False, default=str))


def sh(argv, *, stdin=None, timeout=60):
    p = subprocess.run(argv, input=stdin, capture_output=True, timeout=timeout)
    if p.returncode:
        raise Failed(f'{argv[:3]} exit {p.returncode}: {p.stderr.decode()[-800:]}')
    return p.stdout.decode()


def wait(label, probe, timeout=180, interval=2):
    deadline = time.monotonic() + timeout
    last = None
    while time.monotonic() < deadline:
        try:
            last = probe()
            if last:
                return last
        except Failed as e:
            last = str(e)
        time.sleep(interval)
    raise Failed(f'timeout waiting for {label}: {str(last)[:500]}')


# -- deployment facts ------------------------------------------------------------
def module_env(module):
    # Latest deployment directory (names start with a UTC timestamp).
    paths = sorted(glob.glob(str(WORKSPACE / '.anas' / 'deployments' / '*' / 'modules' / module / '.env')))
    require(paths, f'rendered .env for {module}')
    out = {}
    for line in Path(paths[-1]).read_text().splitlines():
        if line and not line.lstrip().startswith('#') and '=' in line:
            k, v = line.split('=', 1)
            vals = shlex.split(v)
            out[k] = vals[0] if vals else ''
    return out


SAMBA = module_env('samba_dc')
MAILENV = module_env('mail')


def samba(script, value):
    return json.loads(sh(['docker', 'exec', '-i', PREFIX + 'samba_dc', 'python3', '-c', script],
                         stdin=json.dumps(value).encode(), timeout=120))


def sql(query):
    cmd = ['docker', 'exec', '-i', PREFIX + 'postgres', 'sh', '-c',
           'IFS= read -r PGPASSWORD; export PGPASSWORD; exec psql -X -h 127.0.0.1 -U "$1" -d "$2" '
           '-v ON_ERROR_STOP=1 -At -c "$3"', 'acc', MAILENV['MAIL_DB_USERNAME'], MAILENV['MAIL_DB_NAME'], query]
    return sh(cmd, stdin=(MAILENV['MAIL_DB_PASSWORD'] + '\n').encode(), timeout=30).strip()


def sql_json(query):
    raw = sql(f'SELECT coalesce(json_agg(t), \'[]\') FROM ({query}) t')
    return json.loads(raw)


SEED = r"""import sys,json,ldb
from samba.samdb import SamDB
from samba.auth import system_session
from samba.param import LoadParm
j=json.load(sys.stdin);lp=LoadParm();lp.load_default()
sam=SamDB(url='/var/lib/samba/private/sam.ldb',session_info=system_session(),lp=lp)
for u in j['users']:
    sam.newuser(u['username'],u['password'],userou=j['userou'],givenname='T123',surname=u['username'])
    for g in ['APP_all','APP_mail']+(['Admins'] if u['admin'] else []):
        sam.add_remove_group_members(g,[u['username']],True)
print(json.dumps({'created':len(j['users'])}))
"""
GRANT = r"""import sys,json
from samba.samdb import SamDB
from samba.auth import system_session
from samba.param import LoadParm
j=json.load(sys.stdin);lp=LoadParm();lp.load_default()
sam=SamDB(url='/var/lib/samba/private/sam.ldb',session_info=system_session(),lp=lp)
sam.setpassword('(sAMAccountName='+j['username']+')',j['password'],force_change_at_next_login=False)
for g in ['APP_all','APP_mail']:
    sam.add_remove_group_members(g,[j['username']],True)
print(json.dumps({'granted':1}))
"""
PEOPLE = r"""import sys,json,ldb
from samba.samdb import SamDB
from samba.auth import system_session
from samba.param import LoadParm
j=json.load(sys.stdin);lp=LoadParm();lp.load_default()
sam=SamDB(url='/var/lib/samba/private/sam.ldb',session_info=system_session(),lp=lp);out={}
for name in j['names']:
    r=sam.search(base=j['base'],scope=ldb.SCOPE_SUBTREE,expression='(sAMAccountName='+ldb.binary_encode(name)+')',
                 attrs=['mail',j['anchor'],'objectGUID'])
    if len(r)!=1: out[name]=None; continue
    a=r[0].get(j['anchor'],[])
    out[name]={'mail':[str(x) for x in r[0].get('mail',[])],'anchor':str(a[0]) if len(a)==1 else None}
print(json.dumps(out))
"""


def people(names):
    return samba(PEOPLE, {'names': names, 'base': SAMBA['SAMBA_DC_BASE_DN'],
                          'anchor': SAMBA['SAMBA_DC_IDENTITY_ANCHOR_ATTRIBUTE']})


# -- HTTP with a browser session ------------------------------------------------------
class Session:
    def __init__(self, cookies):
        self.cookies = cookies
        self.csrf = None
        self.ctx = ssl.create_default_context(cafile=str(TRUST))
        self.calls = []

    def call(self, kind, path, body=None, expect=(200,)):
        host = f'{kind}.{DOMAIN}'
        conn = http.client.HTTPSConnection(host, PORT, context=self.ctx, timeout=120)
        headers = {'Accept': 'application/json', 'Cache-Control': 'no-store',
                   'Cookie': '; '.join(f"{c['name']}={c['value']}" for c in self.cookies
                                       if c['domain'].lstrip('.') == host)}
        payload = None
        method = 'GET'
        if body is not None:
            method = 'PUT' if (kind, path) == ('mail', '/api/setup') else 'POST'
            payload = json.dumps(body).encode()
            headers.update({'Origin': ORIGIN[kind], 'Content-Type': 'application/json'})
            if kind == 'portal' and self.csrf:
                headers['X-CSRF-Token'] = self.csrf
        conn.request(method, path, payload, headers)
        resp = conn.getresponse()
        raw = resp.read()
        conn.close()
        try:
            value = json.loads(raw) if raw.strip() else {}
        except ValueError:
            value = {'raw': raw[:500].decode(errors='replace')}
        self.calls.append({'kind': kind, 'method': method, 'path': path, 'body': body, 'status': resp.status,
                           'response': value})
        if resp.status not in expect:
            raise Failed(f'{method} {kind}{path}: HTTP {resp.status} {json.dumps(value)[:600]}')
        return value


def browser_login(username, password, label):
    from selenium import webdriver
    from selenium.webdriver.common.by import By
    from selenium.webdriver.common.keys import Keys
    opts = webdriver.ChromeOptions()
    for arg in ('--headless=new', '--no-sandbox', '--disable-dev-shm-usage', '--no-proxy-server',
                '--ignore-certificate-errors', f'--user-data-dir=/tmp/t123-chrome-{label}'):
        opts.add_argument(arg)
    opts.binary_location = '/usr/bin/chromium'
    driver = webdriver.Chrome(options=opts, service=webdriver.ChromeService('/usr/bin/chromedriver'))
    driver.set_page_load_timeout(60)
    try:
        driver.get(ORIGIN['portal'] + '/login')

        def form():
            if urllib.parse.urlsplit(driver.current_url).hostname != f'auth.{DOMAIN}':
                return None
            pw = [e for e in driver.find_elements(By.CSS_SELECTOR, 'input[type=password]') if e.is_displayed()]
            users = [e for e in driver.find_elements(By.CSS_SELECTOR, 'input[type=text],input[type=email],input:not([type])')
                     if e.is_displayed()]
            return (users[0], pw[0]) if pw and users else None
        user_input, pw_input = wait('IAM login form', form, 60, 1)
        user_input.send_keys(username)
        pw_input.send_keys(password)
        pw_input.send_keys(Keys.ENTER)
        wait('Portal after login', lambda: urllib.parse.urlsplit(driver.current_url).hostname == f'portal.{DOMAIN}', 60, 1)
        driver.get(ORIGIN['mail'] + '/')
        wait('Mail after SSO', lambda: urllib.parse.urlsplit(driver.current_url).hostname == f'mail.{DOMAIN}'
             and driver.execute_script('return document.readyState') == 'complete', 60, 1)
        time.sleep(2)
        cookies = []
        for origin in (ORIGIN['portal'], ORIGIN['mail']):
            driver.get(origin + '/api/me')
            host = urllib.parse.urlsplit(origin).hostname
            cookies += [dict(c, domain=c.get('domain') or host) for c in driver.get_cookies()]
        session = Session(cookies)
        SESSIONS.append((label, session))
        return session
    finally:
        driver.quit()


# -- SMTP admission inside the DMS container -------------------------------------
SEND = r"""import json,smtplib,sys
from email.message import EmailMessage
j=json.load(sys.stdin);m=EmailMessage()
m['From']=j['from'];m['To']=j['to'];m['Subject']=j['subject'];m['Message-ID']=j['id'];m.set_content(j['body'])
try:
    with smtplib.SMTP('127.0.0.1',25,timeout=60) as s:
        s.ehlo('t123.local');r=s.send_message(m)
except smtplib.SMTPRecipientsRefused as e:
    r=e.recipients
print(json.dumps({'refused':{k:[v[0],v[1].decode(errors='replace')] for k,v in r.items()}}))
"""


def smtp_send(to, subject, refusal_ok=False):
    # The VM has no DNS: reject_unknown_sender_domain only skips domains Postfix hosts.
    mid = f'<t123-{secrets.token_hex(8)}@t123.local>'
    out = json.loads(sh(['docker', 'exec', '-i', PREFIX + 'mail_dms', 'python3', '-c', SEND],
                        stdin=json.dumps({'from': 't123-sender@' + DOMAIN, 'to': to, 'subject': subject, 'id': mid,
                                          'body': 'MAILMOD-T-123 ' + subject}).encode(), timeout=90))
    if refusal_ok and out['refused']:
        return None, out['refused']
    require(out['refused'] == {}, f'SMTP refused {to}: {out}')
    return (mid, {}) if refusal_ok else mid


def stored_in(message_id):
    """Storage refs whose maildir holds the message (read-only grep in DMS)."""
    script = ('grep -rlF -- "$1" /var/mail 2>/dev/null | grep -o "store_[a-f0-9]\\{32\\}" | sort -u; true')
    return set(sh(['docker', 'exec', PREFIX + 'mail_dms', 'sh', '-c', script, 'x', 'Message-ID: ' + message_id],
                  timeout=60).split())


# -- main flow ------------------------------------------------------------------
SESSIONS = []


def main():
    OUT.mkdir(parents=True, exist_ok=True, mode=0o700)
    tag = secrets.token_hex(3)
    old_name, admin_name, new_name = f't123old{tag}', f't123adm{tag}', f't123new{tag}'
    address, remaining = f'{new_name}@{DOMAIN}', f't123keep{tag}@{DOMAIN}'
    users = [{'username': old_name, 'password': 'Ma1!' + secrets.token_urlsafe(24), 'admin': False},
             {'username': admin_name, 'password': 'Ma1!' + secrets.token_urlsafe(24), 'admin': True}]
    users_dn, base_dn = SAMBA['SAMBA_DC_BASE_USERS_DN'], SAMBA['SAMBA_DC_BASE_DN']
    samba(SEED, {'users': users, 'userou': users_dn[:-(len(base_dn) + 1)]})
    ids = wait('anchor worker', lambda: (lambda p: p if all(v and v['anchor'] and v['mail'] == [n + '@' + DOMAIN]
                                                            for n, v in p.items()) else None)(
        people([old_name, admin_name])), 240)
    old_owner = ids[old_name]['anchor']
    wait('Mail projection of seeded people', lambda: int(sql(
        "SELECT count(*) FROM mail.mailbox m JOIN mail.mailbox_projection p ON p.mailbox_id=m.id "
        f"WHERE m.owner_anchor IN ('{old_owner}','{ids[admin_name]['anchor']}') AND p.applied_revision=p.revision")) >= 2, 240)
    check('seeded people projected', people=ids)

    admin = browser_login(admin_name, users[1]['password'], 'admin')
    me = admin.call('portal', '/api/me')
    admin.csrf = me.get('csrf')
    require(me.get('administration') is True, 'admin Portal authority')
    require(admin.call('mail', '/api/me').get('anchor') == ids[admin_name]['anchor'], 'same admin in Mail')
    check('admin signed in through Portal, IAM and Mail')

    def address_write(action, addr, box=None):
        view = admin.call('mail', '/api/addresses?owner=' + old_owner)['view']
        body = {'operation_id': str(uuid.uuid4()), 'version': view['version'], 'action': action, 'address': addr}
        if box:
            body['mailbox_id'] = box
        value = admin.call('mail', '/api/addresses?owner=' + old_owner, body)
        require(value.get('directory') == 'saved' and value.get('audit') == 'saved', f'{action} saved')
        return value['mail']['mailbox_id']
    old_box = address_write('additional.create', address)
    address_write('alias.add', remaining, old_box)
    address_write('additional.default', remaining, old_box)
    wait('old additional box projected', lambda: sql(
        f"SELECT applied_revision=revision FROM mail.mailbox_projection WHERE mailbox_id='{old_box}'") == 't', 180)
    check('old additional mailbox has X as alias and Y as default', mailbox=old_box, address=address,
          remaining=remaining)

    before_id = smtp_send(address, 'before transfer')
    old_store = sql(f"SELECT storage_ref FROM mail.mailbox WHERE id='{old_box}'")
    wait('pre-transfer delivery to old box', lambda: old_store in stored_in(before_id), 120)
    check('message to X accepted and stored in old mailbox before transfer', message_id=before_id)

    preparation = str(uuid.uuid4())
    account = {'username': new_name, 'profile': {'given_name': 'T123', 'surname': 'New', 'display_name': 'T123 ' + tag},
               'force_change': True}
    prepared = admin.call('portal', '/api/mail-transfers', {'operation_id': preparation, 'account': account})
    require(prepared['phase'] == 'prepared' and prepared['preparation']['address'] == address
            and not prepared.get('person_guid'), 'Portal prepared without creating a person')
    new_owner, new_box = prepared['preparation']['to_owner'], prepared['preparation']['to_mailbox']
    require(people([new_name])[new_name] is None, 'new person absent before transfer')
    check('Portal detected the conflict and prepared the new account', preparation=preparation)

    operation = str(uuid.uuid4())
    review_body = {'operation_id': operation, 'preparation_id': preparation, 'from_owner': old_owner,
                   'address': address, 'replacement_default': remaining}
    view = admin.call('mail', '/api/address-transfers/review', review_body)['operation']
    review = view['review']
    require(review['from_owner'] == old_owner and review['from_mailbox'] == old_box and review['address'] == address
            and review['remaining_default'] == remaining and review['preparation']['to_owner'] == new_owner,
            'review binds old/new person, mailbox and address')
    replay = admin.call('mail', '/api/address-transfers/review', review_body)['operation']
    require(replay['review'] == review, 'review replay returns the same operation')
    current = admin.call('portal', f'/api/mail-transfers/{preparation}')
    require(current.get('review') == review, 'Portal holds the Mail review')
    admin.call('portal', f'/api/mail-transfers/{preparation}/authorize', {'version': current['revision'], 'confirmed': True})
    view = admin.call('mail', '/api/address-transfers/confirm', {
        'operation_id': operation, 'version': view['version'], 'confirmed': True,
        'receiving_configuration_version': view['receiving_configuration']['configuration_version']})['operation']
    check('Mail review, Portal authorization and Mail confirmation bound to one tuple', operation=operation)

    in_flight, in_flight_refused = None, None
    for action, phase in (('observe-replacement', None), ('withdraw', 'withdrawn'), ('record-proof', 'proof-recorded'),
                          ('transfer-claim', 'claim-transferred'), ('create', 'person-observed'),
                          ('confirm', 'account-created'), ('complete', 'complete')):
        if action == 'record-proof':
            # Applied is not enough: the projection must carry the directory version the withdraw step observed.
            wait('withdrawal projection', lambda: sql(
                f"SELECT p.applied_revision=p.revision AND p.directory_version::text=o.current_fact->'mailbox'->>'version' "
                f"FROM mail.mailbox_projection p, mail.address_transfer_operation o "
                f"WHERE p.mailbox_id='{old_box}' AND o.id='{operation}'") == 't', 120, 1)
        if action == 'create':
            # Sent after the old grant was withdrawn but before the new owner exists.
            # R-068 allows refusing it; if accepted it must never reach the new owner.
            in_flight, in_flight_refused = smtp_send(address, 'during transfer', refusal_ok=True)
        before = view['version']
        view = admin.call('mail', '/api/address-transfers/step',
                          {'operation_id': operation, 'version': before, 'action': action})['operation']
        require(view['version'] > before and (phase is None or view['phase'] == phase), f'{action} -> {view.get("phase")}')
        if action == 'transfer-claim':
            require(people([new_name])[new_name] is None, 'no new person before create')
    check('transfer steps completed in order', phases=view['phase'])

    admin.call('mail', '/api/address-transfers/step',
               {'operation_id': operation, 'version': before, 'action': 'complete'}, expect=(200, 409))
    stale = admin.calls[-1]['status']
    admin.call('mail', '/api/address-transfers/step',
               {'operation_id': operation, 'version': view['version'], 'action': 'recover'}, expect=(200, 409))
    recovered = admin.calls[-1]['status']
    history = admin.call('mail', f'/api/address-transfers?operation_id={operation}')['operation']
    require(history['phase'] == 'complete' and history['version'] == view['version'], 'replay/recover changed nothing')
    portal = admin.call('portal', f'/api/mail-transfers/{preparation}')
    require(portal['phase'] == 'complete' and portal.get('person_guid'), 'Portal history complete')
    new = people([new_name])[new_name]
    require(new and new['anchor'] == new_owner, 'exactly one new person with the prepared anchor')
    check('replay and recover are idempotent; both histories complete', stale=stale, recover=recovered)

    wait('new mailbox projected', lambda: sql(
        f"SELECT p.applied_revision=p.revision FROM mail.mailbox_projection p WHERE p.mailbox_id='{new_box}'") == 't', 180)
    rows = sql_json("SELECT a.address,a.kind,a.state,a.is_default,m.id::text mailbox,m.owner_anchor,m.storage_ref "
                    f"FROM mail.address a JOIN mail.mailbox m ON m.id=a.mailbox_id WHERE a.address IN ('{address}','{remaining}')")
    owner = {r['address']: r for r in rows if r['state'] == 'active'}
    require(owner[address]['owner_anchor'] == new_owner and owner[address]['mailbox'] == new_box, 'X now owned by new person')
    require(owner[remaining]['owner_anchor'] == old_owner and owner[remaining]['mailbox'] == old_box
            and owner[remaining]['is_default'], 'old owner keeps Y as default')
    new_store = owner[address]['storage_ref']
    require(new_store != old_store, 'separate storage')
    check('ownership moved exactly once', rows=rows)

    after_id = smtp_send(address, 'after transfer')
    wait('post-transfer delivery to new box', lambda: new_store in stored_in(after_id), 120)
    require(stored_in(after_id) == {new_store}, 'post-transfer mail only in new box')
    require(stored_in(before_id) == {old_store}, 'pre-transfer mail stays in old box only')
    during = sorted(stored_in(in_flight)) if in_flight else None
    require(in_flight is None or new_store not in during, 'mail accepted during transfer not delivered to new owner')
    check('content isolation', before=before_id, during=during, during_refused=in_flight_refused, after=after_id)

    # Portal group and password writes need optional delegated bind accounts that
    # this install leaves unset; they are outside R-068. Grant the seeded app
    # groups and set a password directly in the DC as test setup only.
    new_password = 'T123-' + secrets.token_urlsafe(18)
    samba(GRANT, {'username': new_name, 'password': new_password})
    new_session = browser_login(new_name, new_password, 'new')
    require(new_session.call('mail', '/api/me').get('anchor') == new_owner, 'new person signs in to Mail')
    boxes = new_session.call('mail', '/api/mailboxes')['mailboxes']
    require(any(b['id'] == new_box for b in boxes) and all(b['id'] != old_box for b in boxes), 'new person sees only own box')
    old_session = browser_login(old_name, users[0]['password'], 'old')
    boxes = old_session.call('mail', '/api/mailboxes')['mailboxes']
    require(any(b['id'] == old_box for b in boxes), 'old person still opens the old mailbox')
    check('new person signs in and sees only the new box; old person keeps the old mailbox')


if __name__ == '__main__':
    result = {'case': 'MAILMOD-T-123', 'requirement': 'MAILMOD-R-068', 'passed': False}
    try:
        main()
        result['passed'] = True
    except Exception as e:  # report the failing assertion with the evidence so far
        result['error'] = f'{type(e).__name__}: {e}'
    result['checks'] = CHECKS
    save('api-calls.json', {label: s.calls for label, s in SESSIONS})
    OUT.mkdir(parents=True, exist_ok=True, mode=0o700)
    save('result.json', result)
    print(json.dumps({k: result[k] for k in ('passed', 'error') if k in result}))
    sys.exit(0 if result['passed'] else 1)
