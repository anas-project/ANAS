# TEST_CASES: LLNG-READY-T-010
"""Directory modes and test SP registration for the LLNG SAML protocol check.

Runs on the host of a disposable stack and addresses only that stack's daemon.
Actions:
  register        register the protocol-only SP urn:anas:e2e:llng:saml through the
                  module's own client-registration script, with the test groups
  mode <name>     put the test user in one directory state before a sign-in:
                  direct, renamed, nested, all, admin, denied, missing-anchor, restore
Defaults are the 2026-11-02 finance release stack. ANAS_LLNG_FIXTURE_HOST names a
JSON file for another disposable stack (prefix, docker_host, root, smb_conf,
domain_dn, saml_user, saml_renamed_user). The anchor sidecar is paused while the
anchor is removed and resumed by every later mode, so it cannot repair the state
under test.
"""
import json
import os
import pathlib
import subprocess
import sys

host = json.loads(pathlib.Path(os.environ['ANAS_LLNG_FIXTURE_HOST']).read_text()) if os.environ.get('ANAS_LLNG_FIXTURE_HOST') else {}
prefix = host.get('prefix', 'anas_release_llng_1102f_')
docker = ['docker', '-H', host.get('docker_host', 'unix:///run/anas-release-test-1102.sock')]
samba, anchor_sidecar, llng = prefix + 'samba_dc', prefix + 'samba_dc_anchor', prefix + 'llng'
state = pathlib.Path(host.get('root', '/tmp/anas-release-saml')) / 'saml'
entity = 'urn:anas:e2e:llng:saml'
group, nested = 'APP_saml_e2e', 'saml_e2e_nested'
modes = {'direct', 'renamed', 'nested', 'all', 'admin', 'denied', 'missing-anchor', 'restore'}
os.umask(0o077)


def run(args, data=None):
    result = subprocess.run(docker + args, input=data, capture_output=True)
    if result.returncode:
        raise RuntimeError('isolated SAML fixture operation failed: ' + args[0] + '\n' + result.stderr.decode(errors='replace')[-800:])
    return result.stdout


# Executed inside the Samba container. The base state has the user in none of the
# admission groups, with its original name and anchor.
directory = r'''
import json, sys, ldb
from samba.auth import system_session
from samba.param import LoadParm
from samba.samdb import SamDB
c = json.load(sys.stdin)
lp = LoadParm(); lp.load(c['smb_conf'])
db = SamDB(url='/var/lib/samba/private/sam.ldb', session_info=system_session(), lp=lp)
assert str(db.domain_dn()).lower() == c['domain_dn']
def find(name, attrs=()):
    rows = db.search(base=db.domain_dn(), expression='(sAMAccountName=%s)' % ldb.binary_encode(name), attrs=list(attrs))
    return rows[0] if rows else None
def members(name):
    row = find(name, ['member'])
    return [str(v).lower() for v in row.get('member', [])] if row else []
# An ldb.Message without the requested attributes is falsy, so test for None explicitly.
user = find(c['user'], ['anasIdentityAnchor'])
if user is None:
    user = find(c['renamed'], ['anasIdentityAnchor'])
assert user is not None
if c['mode'] == 'register':
    for g in (c['group'], c['nested']):
        if find(g) is None:
            db.newgroup(g, groupou='OU=Groups')
    if str(find(c['nested']).dn).lower() not in members(c['group']):
        db.add_remove_group_members(c['group'], [c['nested']], add_members_operation=True)
    print(json.dumps({'anchor': str(user['anasIdentityAnchor'][0])}))
    sys.exit(0)
name = str(db.search(base=user.dn, scope=ldb.SCOPE_BASE, attrs=['sAMAccountName'])[0]['sAMAccountName'][0])
for g in (c['group'], c['nested'], 'APP_all', c['admin_group']):
    if str(user.dn).lower() in members(g):
        db.add_remove_group_members(g, [name], add_members_operation=False)
change = ldb.Message(); change.dn = user.dn
change['sAMAccountName'] = ldb.MessageElement(c['user'], ldb.FLAG_MOD_REPLACE, 'sAMAccountName')
change['anasIdentityAnchor'] = ldb.MessageElement(c['anchor'], ldb.FLAG_MOD_REPLACE, 'anasIdentityAnchor')
db.modify(change)
add = {'direct': c['group'], 'renamed': c['group'], 'missing-anchor': c['group'], 'nested': c['nested'],
       'all': 'APP_all', 'admin': c['admin_group']}.get(c['mode'])
if add:
    db.add_remove_group_members(add, [c['user']], add_members_operation=True)
change = ldb.Message(); change.dn = user.dn
if c['mode'] == 'renamed':
    change['sAMAccountName'] = ldb.MessageElement(c['renamed'], ldb.FLAG_MOD_REPLACE, 'sAMAccountName')
    db.modify(change)
elif c['mode'] == 'missing-anchor':
    change['anasIdentityAnchor'] = ldb.MessageElement([], ldb.FLAG_MOD_DELETE, 'anasIdentityAnchor')
    db.modify(change)
print(json.dumps({'mode': c['mode']}))
'''


def directory_call(mode, anchor=''):
    config = {'mode': mode, 'smb_conf': host.get('smb_conf', '/var/lib/samba/etc/smb.conf'),
              'domain_dn': host.get('domain_dn', 'dc=llngtest,dc=invalid'),
              'user': host.get('saml_user', 'samluser'), 'renamed': host.get('saml_renamed_user', 'samlrenamed'),
              'group': group, 'nested': nested, 'admin_group': host.get('admin_group', 'Admins'), 'anchor': anchor}
    return json.loads(run(['exec', '-i', samba, 'python3', '-c', directory], json.dumps(config).encode()))


def paused():
    return json.loads(run(['inspect', anchor_sidecar]))[0]['State']['Paused']


action = sys.argv[1]
if action == 'register':
    state.mkdir(mode=0o700, parents=True, exist_ok=True)
    (state / 'anchor.json').write_text(json.dumps(directory_call('register')))
    env = {key: value for key, value in (e.split('=', 1) for e in json.loads(run(['inspect', llng]))[0]['Config']['Env'])}
    acs = env['LLNG_DOMAIN_FULL'].replace('://' + env['LLNG_DOMAIN'], '://saml-sp.' + env['BASE_DOMAIN'], 1) + '/saml/acs'
    metadata = ('<md:EntityDescriptor xmlns:md="urn:oasis:names:tc:SAML:2.0:metadata" entityID="%s">'
                '<md:SPSSODescriptor protocolSupportEnumeration="urn:oasis:names:tc:SAML:2.0:protocol">'
                '<md:NameIDFormat>urn:oasis:names:tc:SAML:2.0:nameid-format:persistent</md:NameIDFormat>'
                '<md:AssertionConsumerService Binding="urn:oasis:names:tc:SAML:2.0:bindings:HTTP-POST" Location="%s" index="0"/>'
                '</md:SPSSODescriptor></md:EntityDescriptor>') % (entity, acs)
    path = '/usr/share/lemonldap-ng/portal/htdocs/static/anas/e2e-saml-sp.xml'
    run(['exec', '-i', llng, 'sh', '-c', 'cat > ' + path + ' && chmod 0644 ' + path], metadata.encode())
    # The module's own registration loop, run as on a container start with one extra SP.
    sp = {'SAML_SP_APPS': 'e2e', 'SAML_SP__E2E__METADATA_URL': 'http://' + env['LLNG_DOMAIN'] + '/static/anas/e2e-saml-sp.xml',
          'SAML_SP__E2E__DOMAIN': 'saml-sp.' + env['BASE_DOMAIN'],
          'SAML_SP__E2E__NAMEID_FORMAT': 'urn:oasis:names:tc:SAML:2.0:nameid-format:persistent',
          # The same admission list ANAS core renders for every IAM client: app group, APP_all, admins.
          'SAML_SP__E2E__ALLOW_GROUPS': ','.join([group, 'APP_all', host.get('admin_group', 'Admins')]),
          'SAML_SP__E2E__ATTR01': 'anasIdentityAnchor,anasIdentityAnchor,1',
          'SAML_SP__E2E__ATTR02': 'anasRole,anasRole,1'}
    run(['exec', *sum([['-e', k + '=' + v] for k, v in sp.items()], []), llng, '/usr/local/bin/anas-configure-clients.sh'])
    print(json.dumps({'registered': entity, 'acs': acs}))
elif action == 'mode':
    mode = sys.argv[2]
    assert mode in modes
    anchor = json.loads((state / 'anchor.json').read_text())['anchor']
    if mode == 'missing-anchor' and not paused():
        run(['pause', anchor_sidecar])
    result = directory_call('denied' if mode == 'restore' else mode, anchor)
    if mode != 'missing-anchor' and paused():
        run(['unpause', anchor_sidecar])
    print(json.dumps(result))
else:
    raise SystemExit('unknown action')
