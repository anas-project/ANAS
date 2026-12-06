# TEST_CASES: LLNG-READY-T-008
"""Actual 2.23.2 Module baseline -> current candidate on separate fixture data.

Only the disposable daemon is addressed. The existing candidate containers and
their restored database are stopped and retained, then restarted by restore.
Defaults are the 2026-10-23 finance stack. ANAS_LLNG_FIXTURE_HOST names a JSON
file for another disposable ANAS stack (prefix, docker_host, root, database,
samba, smb_conf, domain_dn, user, user_marker, label=null, conf_source); there
the fixture container clones the stopped candidate's networks, Traefik labels and
read-only mounts, with only its configuration directory and database separated.
"""
import json
import os
import pathlib
import subprocess
import sys
import time

host = json.loads(pathlib.Path(os.environ['ANAS_LLNG_FIXTURE_HOST']).read_text()) if os.environ.get('ANAS_LLNG_FIXTURE_HOST') else {}
root = pathlib.Path(host.get('root', '/home/whl/anas-llng-ready-test-20261023'))
work = root / 'upgrade-baseline'
docker = ['docker', '-H', host.get('docker_host', 'unix:///run/anas-llng-test-1023.sock')]
prefix = host.get('prefix', 'anas_llng_test_1023_')
name = prefix + 'upgrade'
main = prefix + 'llng'
watch = prefix + 'llng_dirwatch'
pg = prefix + 'postgres'
samba = prefix + host.get('samba', 'samba')
database = host.get('database', 'llng_upgrade_v2_20261023')
label = host.get('label', 'llng-ready-20261023')
clone = bool(host)
action = sys.argv[1]
assert action in {'start-old', 'promote', 'restore', 'inventory'}
os.umask(0o077)
for target in [main, watch]:
    info = json.loads(subprocess.check_output(docker + ['inspect', target]))[0]
    assert label is None or info['Config']['Labels']['anas.test.run'] == label
    assert any(m['Source'] == host.get('conf_source', str(root / 'data/llng/conf')) for m in info['Mounts'])
candidate = json.loads(subprocess.check_output(docker + ['inspect', main]))[0]

def psql(*args):
    # Peer/trust on the finance stack; password authentication elsewhere.
    return ['exec', pg, 'sh', '-c', 'PGPASSWORD="$POSTGRES_PASSWORD" exec psql -U "${POSTGRES_USER:-postgres}" "$@"', 'psql', *args]

def run(args, **kwargs):
    result = subprocess.run(docker + args, capture_output=True, **kwargs)
    if result.returncode:
        raise RuntimeError('isolated upgrade operation failed; private baseline retained')
    return result.stdout

def ready(target):
    for _ in range(90):
        if subprocess.run(docker + ['exec', target, 'test', '-f', '/run/llng-configured'],
                          stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL).returncode == 0:
            return
        time.sleep(2)
    raise RuntimeError('isolated upgrade readiness timed out; inspect private container logs')

def inventory():
    result = {}
    for table in ['sessions', 'psessions', 'oidcsessions', 'samlsessions']:
        query = "SELECT count(*), coalesce(md5(string_agg(id || a_session::text, '' ORDER BY id)), '') FROM " + table
        row = run(psql('-d', database, '-Atc', query)).decode().strip()
        count, digest = row.split('|')
        result[table] = {'count': int(count), 'content_digest': digest}
    return result

def start_clone(image):
    # Same networks, aliases and Traefik router as the stopped candidate, so the
    # real application reaches this container exactly as it reaches LLNG.
    nets = candidate['NetworkSettings']['Networks']
    first = sorted(nets)[0]
    aliases = lambda net, flag='--network-alias': sum([[flag, a] for a in nets[net].get('Aliases') or [] if a != main], [])
    args = ['create', '--name', name, '--network', first, *aliases(first), '--memory', '512m']
    for key, value in candidate['Config']['Labels'].items():
        if key.startswith(('traefik.', 'anas.traefik.', 'anas.client-ip.')):
            args += ['--label', key + '=' + value]
    for path, options in (candidate['HostConfig'].get('Tmpfs') or {}).items():
        args += ['--tmpfs', path + ':' + options]
    for server in candidate['HostConfig'].get('Dns') or []:
        args += ['--dns', server]
    (work / 'dirwatch').mkdir(mode=0o700, exist_ok=True)
    separate = {'/var/lib/lemonldap-ng/conf': work / 'conf', '/var/lib/anas-dirwatch': work / 'dirwatch'}
    for m in candidate['Mounts']:
        target = m['Destination'].rstrip('/')
        source = separate.get(target)
        args += ['-v', '%s:%s%s' % (source or m['Source'], target, '' if source else ':ro')]
    args += ['-v', str(work) + ':/fixture/upgrade-baseline:ro', '--entrypoint', '/usr/bin/perl', image,
             '/fixture/upgrade-baseline/launch.pl']
    run(args)
    for net in sorted(nets)[1:]:
        run(['network', 'connect', *aliases(net, '--alias'), net, name])
    run(['start', name])

def start(image):
    if clone:
        start_clone(image)
    else:
        start_finance(image)
    ready(name)
    version = run(['exec', name, 'perl', '-MLemonldap::NG::Portal', '-e', 'print $Lemonldap::NG::Portal::VERSION']).decode()
    image_id = run(['inspect', '--format', '{{.Image}}', name]).decode().strip()
    return {'version': version, 'image': image_id}

def start_finance(image):
    run(['run', '-d', '--name', name, '--network', 'host', '--memory', '512m',
         '--label', 'anas.test.run=llng-ready-20261023',
         '--add-host', 'dc.llngtest.invalid:10.253.26.2', '--add-host', 'auth.llngtest.invalid:10.253.26.2',
         '--add-host', 'cloud.llngtest.invalid:10.253.26.2', '--add-host', 'portal.llngtest.invalid:10.253.26.2',
         '-e', 'PERL_LWP_SSL_CA_FILE=/certs/trust-bundle.crt',
         '--tmpfs', '/etc/lemonldap-ng', '--tmpfs', '/etc/nginx/sites-enabled',
         '--tmpfs', '/var/lib/lemonldap-ng/psessions', '--tmpfs', '/var/lib/lemonldap-ng/sessions',
         '-v', str(work / 'conf') + ':/var/lib/lemonldap-ng/conf', '-v', str(root / 'certs') + ':/certs:ro',
         '-v', str(root) + ':/fixture:ro',
         '-v', str(root / 'application-list.json') + ':/opt/anas/application-list.json:ro',
         '-v', str(root / 'account-policies.json') + ':/opt/anas/account-policies.json:ro',
         '--entrypoint', '/usr/bin/perl', image, '/fixture/upgrade-baseline/launch.pl'])

if action == 'start-old':
    work.mkdir(mode=0o700)
    (work / 'conf').mkdir(mode=0o755)
    # Historical group parsing expects single-word names such as APP_<module>.
    # Give this upgrade-only client an isolated group instead of changing the
    # normal candidate's existing groups or silently bypassing admission.
    group_program = r'''
import json, pathlib, uuid, ldb
from samba.auth import system_session
from samba.param import LoadParm
from samba.samdb import SamDB
lp=LoadParm();lp.load(SMB_CONF)
db=SamDB(url='/var/lib/samba/private/sam.ldb',session_info=system_session(),lp=lp)
assert str(db.domain_dn()).lower()==DOMAIN_DN
name='APP_llng_upgrade'; marker='ANAS LLNG upgrade 20261023'
rows=db.search(base=db.domain_dn(),expression='(sAMAccountName='+name+')',attrs=['description','objectGUID','member'])
if not rows:
    db.newgroup(name,groupou='OU=Groups')
    rows=db.search(base=db.domain_dn(),expression='(sAMAccountName='+name+')',attrs=['objectGUID','member'])
else:
    assert str(rows[0].get('description',[''])[0])==marker
row=rows[0];raw=bytes(row['objectGUID'][0]); change=ldb.Message();change.dn=row.dn
for key,value in {'description':marker,'anasIdentityAnchor':str(uuid.UUID(bytes_le=raw)),'mS-DS-ConsistencyGuid':raw}.items():
    change[key]=ldb.MessageElement(value,ldb.FLAG_MOD_REPLACE,key)
db.modify(change)
user=db.search(base=db.domain_dn(),expression='(sAMAccountName='+USER+')',attrs=['description'])[0]
assert USER_MARKER is None or str(user.get('description',[''])[0])==USER_MARKER
if str(user.dn).lower() not in [str(v).lower() for v in row.get('member',[])]:
    db.add_remove_group_members(name,[USER],add_members_operation=True)
'''
    constants = {'SMB_CONF': host.get('smb_conf', '/var/lib/samba/etc/smb.conf'),
                 'DOMAIN_DN': host.get('domain_dn', 'dc=llngtest,dc=invalid'), 'USER': host.get('user', 'portalnormal'),
                 'USER_MARKER': host.get('user_marker', 'ANAS LLNG readiness 20261023')}
    group_program = ''.join('%s=%r\n' % item for item in constants.items()) + group_program
    run(['exec', samba, 'python3', '-c', group_program])
    if clone:
        skip = {'PATH', 'HOME', 'HOSTNAME'}
        env = dict(e.split('=', 1) for e in candidate['Config']['Env'] if e.split('=', 1)[0] not in skip)
    else:
        env = json.loads((root / 'llng-env.json').read_text())
    env.update(LLNG_DB_NAME=database, LOGLEVEL='warn', LLNG_LOG_LEVEL='warn', NPROC='2', LLNG_WORKERS='2')
    env.update(OIDC_RP_APPS='vikunja', OIDC_RP__VIKUNJA__ALLOW_GROUPS='APP_llng_upgrade',
               OIDC_RP__VIKUNJA__RULE='(defined($anasIdentityAnchor) and $anasIdentityAnchor ne "") and inGroup("APP_llng_upgrade")',
               LLNG_REAUTH_CLIENT_IDS='', LLNG_ACCOUNT_CLIENT_IDS='', LLNG_REAUTH_PARENT_CLIENTS='{}',
               LLNG_POLICY_CLIENT_IDS='')
    (work / 'env.json').write_text(json.dumps(env))
    (work / 'launch.pl').write_text("use strict;use warnings;use JSON;open my $f,'<','/fixture/upgrade-baseline/env.json' or die $!;local $/;my $e=decode_json(<$f>);@ENV{keys %$e}=values %$e;exec '/usr/local/bin/anas-entrypoint.sh';")
    count = run(psql('-Atc', "SELECT count(*) FROM pg_database WHERE datname='" + database + "'")).decode().strip()
    assert count == '0', 'upgrade target must be a new database'
    if clone:  # The module's database role cannot create databases.
        run(psql('-c', 'CREATE DATABASE "%s" OWNER "%s"' % (database, env['DB_USER'])))
    run(['stop', watch, main])
    print(json.dumps(start(host.get('old_image', 'anas-llng-old-baseline:20261023'))))
elif action == 'promote':
    assert work.is_dir()
    before = inventory()
    (work / 'old-inventory.json').write_text(json.dumps(before))
    run(['stop', name])
    # Keep the exact old config snapshot before the new entrypoint updates it.
    import shutil
    shutil.copytree(work / 'conf', work / 'old-conf')
    run(['rm', name])
    result = start(candidate['Config']['Image'] if clone else 'anas-llng-passkey-test:20261023')
    result['tables_preserved'] = inventory() == before
    assert result['tables_preserved'], 'startup must not discard existing native state'
    print(json.dumps(result))
elif action == 'inventory':
    print(json.dumps(inventory()))
else:
    # Exact fixture name; never remove a production or normal candidate container.
    exists = subprocess.run(docker + ['inspect', name], stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL).returncode == 0
    if exists:
        info = json.loads(run(['inspect', name]))[0]
        assert label is None or info['Config']['Labels']['anas.test.run'] == label
        logs = subprocess.run(docker + ['logs', name], capture_output=True)
        (work / 'container-private.log').write_bytes(logs.stdout + logs.stderr)
        run(['rm', '-f', name])
    run(['start', main]); ready(main)
    run(['start', watch])
    print(json.dumps({'candidate_restored': True, 'old_baseline_retained': True}))
