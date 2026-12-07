# TEST_CASES: LLNG-READY-T-006
# TEST_CASES: LLNG-READY-T-002
# TEST_CASES: LLNG-READY-T-001
# TEST_CASES: AUTHUX-T-012
"""Mutate only marked portal acceptance identities in the disposable LLNG AD.

Default (finance): runs inside the fixture Samba container with /fixture and the fixture JSON.
ANAS_LLNG_FIXTURE_HOST names a host JSON for an ANAS-managed disposable stack (prefix,
docker_host, samba, domain_dn, smb_conf, users_file, portal_fixture.groups mapping the
fixture group names to that stack's groups). The script then re-runs itself inside that
stack's Samba container, finds users and groups by name and writes through the local DC
as the module's admin account, so the change still goes through the real audit stream.
"""
import json
import os
import pathlib
import subprocess
import sys
import time
import uuid

NAMES = {'portalnormal', 'portalother', 'portalmanager', 'portaltarget'}
RUN_USER_ACTIONS = {'locked', 'unlocked', 'disable', 'enable', 'state'}
if os.environ.get('ANAS_LLNG_FIXTURE_HOST'):
    host = json.loads(pathlib.Path(os.environ['ANAS_LLNG_FIXTURE_HOST']).read_text())
    action, name = sys.argv[1:3]
    users = json.loads(pathlib.Path(host['users_file']).read_text())
    # A user the run itself created (AUTHUX-T-012 password flow) may only be locked, disabled or restored.
    run_user = name not in NAMES and name in users and action in RUN_USER_ACTIONS
    assert name in NAMES or run_user
    config = {'domain_dn': host['domain_dn'], 'smb_conf': host['smb_conf'], 'groups': host['portal_fixture']['groups'],
              'password': users[name]['password'] if action == 'restore_password' else '', 'run_user': run_user}
    result = subprocess.run(['docker', '-H', host['docker_host'], 'exec', '-i', '-e', 'ANAS_FIXTURE_CONFIG',
                             host['prefix'] + host.get('samba', 'samba_dc'), 'python3', '-', action, name],
                            input=pathlib.Path(__file__).read_bytes(), capture_output=True, timeout=120,
                            env={**os.environ, 'ANAS_FIXTURE_CONFIG': json.dumps(config)})
    sys.stderr.write(result.stderr.decode(errors='replace')[-2000:])
    sys.stdout.write(result.stdout.decode())
    sys.exit(result.returncode)
import ldb
from samba.auth import system_session
from samba.param import LoadParm
from samba.samdb import SamDB
from samba.credentials import Credentials, DONT_USE_KERBEROS

managed = json.loads(os.environ['ANAS_FIXTURE_CONFIG']) if os.environ.get('ANAS_FIXTURE_CONFIG') else None
lp = LoadParm()
lp.load(managed['smb_conf'] if managed else '/var/lib/samba/etc/smb.conf')
db = SamDB(url='/var/lib/samba/private/sam.ldb', session_info=system_session(), lp=lp)
assert str(db.domain_dn()).lower() == (managed['domain_dn'] if managed else 'dc=llngtest,dc=invalid')
action, name = sys.argv[1:3]
assert name in NAMES or (managed and managed.get('run_user') and action in RUN_USER_ACTIONS)
if managed:
    # Same shape as the finance fixture file, resolved by name in the stack's directory.
    def anchor_of(row):
        return str(uuid.UUID(bytes_le=bytes(row['objectGUID'][0])))
    person = db.search(base=db.domain_dn(), expression='(sAMAccountName=%s)' % ldb.binary_encode(name), attrs=['objectGUID'])
    assert len(person) == 1
    fixture = {'users': {name: {'anchor': anchor_of(person[0])}}, 'groups': {}}
    for label, group_name in managed['groups'].items():
        rows = db.search(base=db.domain_dn(), expression='(&(objectClass=group)(sAMAccountName=%s))' % ldb.binary_encode(group_name),
                         attrs=['anasIdentityAnchor'])
        assert len(rows) == 1
        fixture['groups'][label] = {'dn': str(rows[0].dn), 'anchor': str(rows[0].get('anasIdentityAnchor', [''])[0])}
else:
    fixture = json.loads(pathlib.Path('/var/lib/samba/llng-portal-fixture.json').read_text())
MARKER = None if managed else 'ANAS LLNG readiness 20261023'
assert action in {'disable', 'enable', 'remove_portal', 'add_portal', 'remove_a', 'add_a',
                  'add_admin', 'remove_admin',
                  'nest_portal', 'unnest_portal', 'remove_nested', 'add_nested',
                  'locked', 'unlocked', 'restore_profile', 'restore_password',
                  'force_change', 'password_current', 'short_password_age', 'normal_password_age', 'state'}
identity = fixture['users'][name]
rows = db.search(base=db.domain_dn(), expression='(objectGUID=' + ldb.binary_encode(uuid.UUID(identity['anchor']).bytes_le) + ')', attrs=['description', 'userAccountControl'])
assert len(rows) == 1 and (MARKER is None or str(rows[0].get('description', [''])[0]) == MARKER)
user = rows[0]
change = ldb.Message()
if action in {'restore_password', 'state'}:
    pass
elif action in {'short_password_age', 'normal_password_age'}:
    change.dn = ldb.Dn(db, db.domain_dn())
    change['maxPwdAge'] = ldb.MessageElement('-600000000' if action == 'short_password_age' else '-36288000000000', ldb.FLAG_MOD_REPLACE, 'maxPwdAge')
elif action in {'force_change', 'password_current'}:
    change.dn = user.dn
    change['pwdLastSet'] = ldb.MessageElement('0' if action == 'force_change' else '-1', ldb.FLAG_MOD_REPLACE, 'pwdLastSet')
elif action == 'restore_profile':
    change.dn = user.dn
    for attr, values in {'givenName': [], 'sn': [], 'displayName': [name]}.items():
        change[attr] = ldb.MessageElement(values, ldb.FLAG_MOD_REPLACE, attr)
elif action in {'locked', 'unlocked'}:
    change.dn = user.dn
    value = str(int((time.time() + 11644473600) * 10000000)) if action == 'locked' else '0'
    change['lockoutTime'] = ldb.MessageElement(value, ldb.FLAG_MOD_REPLACE, 'lockoutTime')
elif action in {'disable', 'enable'}:
    change.dn = user.dn
    flags = int(str(user['userAccountControl'][0]))
    flags = flags | 2 if action == 'disable' else flags & ~2
    change['userAccountControl'] = ldb.MessageElement([str(flags)], ldb.FLAG_MOD_REPLACE, 'userAccountControl')
else:
    group_name = ('Admins' if action.endswith('admin') else 'LLNG Portal' if action.endswith('portal')
                  else 'LLNG Nested' if action.endswith('nested') else 'LLNG App A')
    group = fixture['groups'][group_name]
    target = db.search(base=group['dn'], scope=ldb.SCOPE_BASE, attrs=['anasIdentityAnchor', 'description', 'member'])[0]
    assert str(target['anasIdentityAnchor'][0]) == group['anchor']
    assert MARKER is None or str(target.get('description', [''])[0]) == MARKER
    members = [str(value) for value in target.get('member', []) if str(value).lower() != str(user.dn).lower()]
    if action in {'nest_portal', 'unnest_portal'}:
        nested = fixture['groups']['LLNG Nested']['dn']
        members = [value for value in members if value.lower() != nested.lower()]
        members.append(nested if action == 'nest_portal' else str(user.dn))
    elif action.startswith('add_'):
        members.append(str(user.dn))
    change.dn = target.dn
    change['member'] = ldb.MessageElement(members, ldb.FLAG_MOD_REPLACE, 'member')
# A local sam.ldb write bypasses the running DC's audit stream. Apply through
# authenticated LDAPS so acceptance covers the real producer, not a forged event.
credentials = Credentials()
credentials.guess(lp)
credentials.set_username(os.environ['SAMBA_DC_ADMIN_NAME'] if managed else 'Administrator')
credentials.set_password(os.environ['SAMBA_DC_ADMIN_PASSWORD'] if managed else json.loads(pathlib.Path('/fixture/secrets.json').read_text())['admin'])
credentials.set_kerberos_state(DONT_USE_KERBEROS)
if managed:
    # The module's own DC: authenticated, signed and sealed LDAP on loopback, like samba-tool.
    remote = SamDB(url='ldap://127.0.0.1', credentials=credentials, lp=lp)
else:
    # The disposable CA has no CRL. Retain CA, lifetime and hostname validation.
    lp.set('tls verify peer', 'ca_and_name')
    # Docker regenerates this disposable host-network container's hosts file on
    # restart. Resolve the test DC locally while still verifying its DNS identity.
    hosts = pathlib.Path('/etc/hosts')
    if 'dc.llngtest.invalid' not in hosts.read_text():
        with hosts.open('a') as handle:
            handle.write('\n127.0.0.1 dc.llngtest.invalid\n')
    remote = SamDB(url='ldaps://dc.llngtest.invalid:636', credentials=credentials, lp=lp)
if action == 'restore_password':
    remote.setpassword('(objectGUID=' + ldb.binary_encode(uuid.UUID(identity['anchor']).bytes_le) + ')',
                       managed['password'] if managed else json.loads(pathlib.Path('/fixture/secrets.json').read_text())['old'])
elif action != 'state':
    remote.modify(change)
state = remote.search(base=user.dn, scope=ldb.SCOPE_BASE, attrs=['msDS-User-Account-Control-Computed', 'pwdLastSet'])[0]
print(json.dumps({'action': action, 'fixture_user': name, 'flags': int(str(state['msDS-User-Account-Control-Computed'][0])), 'password_reset': str(state['pwdLastSet'][0]) == '0'}))
