#!/usr/bin/env python3
# TEST_CASES: PORTAL-T-002, PORTAL-T-003, PORTAL-T-004, PORTAL-T-005
"""Run inside the selected Samba DC. Creates or removes one prefix-owned portal
acceptance fixture; stdin carries private input, stdout carries no credentials.

The fixture lives below the deployment's people and group bases, so the scoped
writers granted by modules/user_portal/tools/provision-directory.py apply as in
production. Only the editable fixture group receives an explicit group-writer
ACE, the same right provisioning grants to a registered catalog group.
"""
import json
import os
import re
import sys
import uuid
import ldb
from samba.auth import system_session
from samba.dcerpc import security, misc
from samba.ndr import ndr_pack, ndr_unpack
from samba.param import LoadParm
from samba.samdb import SamDB

f = json.load(sys.stdin)
action = os.environ['PORTAL_DIRECTORY_ACTION']
assert action in ['prepare', 'cleanup']
assert re.fullmatch(r'pud[0-9a-f]{8}', f['prefix'])
p = f['prefix']
lp = LoadParm(); lp.load('/etc/samba/smb.conf')
db = SamDB(url='/var/lib/samba/private/sam.ldb', session_info=system_session(), lp=lp)
base = str(db.domain_dn())
assert base.lower() == os.environ['SAMBA_DC_BASE_DN'].lower()
marker = 'ANAS portal directory acceptance ' + p
anchor_attr = os.environ['SAMBA_DC_IDENTITY_ANCHOR_ATTRIBUTE']
people = os.environ['SAMBA_DC_BASE_USERS_DN']
access = os.environ['SAMBA_DC_BASE_GROUPS_ACCESS_DN']
ou_a, ou_b = 'OU=%sa,%s' % (p, people), 'OU=%sb,%s' % (p, people)
pso = 'CN=%s,CN=Password Settings Container,CN=System,%s' % (p, base)

def owned():
    rows = db.search(base=base, expression='(description=' + ldb.binary_encode(marker) + ')', attrs=['description'])
    return sorted((str(r.dn) for r in rows), key=lambda dn: -dn.count(','))

if action == 'cleanup':
    # Remove only objects carrying this run's marker, deepest first.
    removed = 0
    for dn in owned():
        assert ldb.Dn(db, dn).is_child_of(ldb.Dn(db, base)) and p in dn
        db.delete(dn); removed += 1
    admin = os.environ['SAMBA_DC_ADMIN_GROUP_DN']
    print(json.dumps({'removed_fixture_objects': removed, 'owned_prefix': p, 'remaining': len(owned()), 'admin_members_with_prefix': sum(p in str(m) for m in db.search(base=admin, scope=ldb.SCOPE_BASE, attrs=['member'])[0].get('member', []))}))
    sys.exit(0)

def replace(dn, attr, values):
    m = ldb.Message(); m.dn = ldb.Dn(db, dn)
    m[attr] = ldb.MessageElement(values, ldb.FLAG_MOD_REPLACE, attr); db.modify(m)

def anchored(dn):
    raw = db.search(base=dn, scope=ldb.SCOPE_BASE, attrs=['objectGUID'])[0]['objectGUID'][0]
    replace(dn, 'mS-DS-ConsistencyGuid', [raw]); replace(dn, anchor_attr, [str(uuid.UUID(bytes_le=bytes(raw)))])
    return str(uuid.UUID(bytes_le=bytes(raw)))

def sid(name):
    row = db.search(base=base, expression='(sAMAccountName=' + ldb.binary_encode(name) + ')', attrs=['objectSid'])
    assert len(row) == 1
    return str(ndr_unpack(security.dom_sid, row[0]['objectSid'][0]))

def schema_guid(attr):
    row = db.search(base=str(db.get_schema_basedn()), expression='(lDAPDisplayName=' + attr + ')', attrs=['schemaIDGUID'])[0]
    return str(ndr_unpack(misc.GUID, row['schemaIDGUID'][0]))

def ace(dn, text):
    row = db.search(base=dn, scope=ldb.SCOPE_BASE, attrs=['nTSecurityDescriptor'], controls=['sd_flags:1:4'])[0]
    d = ndr_unpack(security.descriptor, row['nTSecurityDescriptor'][0])
    d.dacl_add(security.descriptor.from_sddl('D:' + text, security.dom_sid(db.get_domain_sid())).dacl.aces[0])
    m = ldb.Message(); m.dn = ldb.Dn(db, dn)
    m['nTSecurityDescriptor'] = ldb.MessageElement([ndr_pack(d)], ldb.FLAG_MOD_REPLACE, 'nTSecurityDescriptor')
    db.modify(m, controls=['sd_flags:1:4'])

def add_member(group, dn):
    m = ldb.Message(); m.dn = ldb.Dn(db, group)
    m['member'] = ldb.MessageElement([dn], ldb.FLAG_MOD_ADD, 'member'); db.modify(m)

def named_group(name):
    rows = db.search(base=base, expression='(&(objectClass=group)(cn=' + ldb.binary_encode(name) + '))', attrs=['cn'])
    assert len(rows) == 1
    return str(rows[0].dn)

assert not owned(), 'fixture prefix already used'
ou_admin = 'OU=%s,%s' % (p, os.environ['SAMBA_DC_BASE_ADMINS_DN'])
for dn in [ou_a, ou_b, ou_admin]:
    db.create_ou(dn); replace(dn, 'description', [marker])
users, anchors = {}, {}
upn = os.environ.get('SAMBA_DC_USER_PRINCIPAL_NAME_BASE_DOMAIN') or os.environ['SAMBA_DC_DOMAIN']
# "outside" sits below the administrators' OU, outside the people base (native ACL boundary).
for alias in ['normal', 'first', 'expired', 'scopea', 'scopeb', 'protected', 'operator', 'observer', 'outside']:
    parent = {'scopeb': ou_b, 'outside': ou_admin}.get(alias, ou_a)
    name = p + alias
    db.newuser(name, f['old'], userou=parent[:-(len(base) + 1)], description=marker)
    dn = 'CN=%s,%s' % (name, parent)
    replace(dn, 'userPrincipalName', [name + '@' + upn])
    replace(dn, 'givenName', ['Portal']); replace(dn, 'sn', ['Fixture'])
    users[alias] = dn; anchors[alias] = anchored(dn)
groups = {}
for alias in ['allowed', 'other', 'operators', 'scope', 'nested', 'privileged']:
    name = p + alias
    db.newgroup(name, groupou=access[:-(len(base) + 1)], description=marker)
    groups[alias] = named_group(name); anchors[alias] = anchored(groups[alias])
writer = sid('svc_portal_group'); reset = sid('svc_portal_reset')
# The editable group gets the group writer's member right, as provisioning grants
# a registered catalog group; "other" deliberately lacks it (directory ACL counterexample).
ace(groups['allowed'], '(OA;;WP;' + schema_guid('member') + ';;' + writer + ')')
# A protected person is denied password writes, as provisioning denies privileged people.
for right in ['CR;00299570-246d-11d0-a768-00aa006e0529'] + ['WP;' + schema_guid(a) for a in ['pwdLastSet', 'lockoutTime']]:
    ace(users['protected'], '(OD;;' + right + ';;' + reset + ')')
add_member(groups['operators'], users['operator'])
for alias in ['normal', 'first', 'expired', 'scopea', 'protected', 'observer']:
    add_member(groups['scope'], users[alias])
add_member(groups['nested'], users['scopea'])
add_member(groups['allowed'], groups['nested'])
# Privileged ancestry: the empty fixture group sits inside the administrator group.
add_member(os.environ['SAMBA_DC_ADMIN_GROUP_DN'], groups['privileged'])
# Application access through a registered catalog group.
for alias in ['normal', 'observer', 'scopea']:
    add_member(named_group('APP_nextcloud'), users[alias])
replace(users['first'], 'pwdLastSet', ['0'])
# Per-user policy lets the suite change a password immediately without touching
# domain policy; history and complexity stay on.
db.add({'dn': pso, 'objectClass': ['top', 'msDS-PasswordSettings'], 'description': marker,
        'msDS-PasswordSettingsPrecedence': '2', 'msDS-PasswordReversibleEncryptionEnabled': 'FALSE',
        'msDS-PasswordHistoryLength': '5', 'msDS-PasswordComplexityEnabled': 'TRUE', 'msDS-MinimumPasswordLength': '8',
        'msDS-MinimumPasswordAge': '0', 'msDS-MaximumPasswordAge': '-36288000000000', 'msDS-LockoutThreshold': '0',
        'msDS-LockoutObservationWindow': '-18000000000', 'msDS-LockoutDuration': '-18000000000',
        'msDS-PSOAppliesTo': list(users.values())})
print(json.dumps({'prefix': p, 'base': base, 'users': users, 'groups': groups, 'anchors': anchors, 'pso': pso,
                  'upn_suffix': upn, 'anchor_attribute': anchor_attr, 'ldap_host': os.environ.get('SAMBA_DC_DC_DOMAIN', '')}))
