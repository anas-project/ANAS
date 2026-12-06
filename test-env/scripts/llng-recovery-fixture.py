# TEST_CASES: LLNG-READY-T-005
"""Backup/empty-store recovery restricted to the disposable finance LLNG fixture.

Passwords, keys, database dumps and persistent sessions stay in a private directory.
Only counts, artifact hashes and non-secret database names are printed.
"""
import calendar
import hashlib
import json
import os
import pathlib
import shutil
import subprocess
import sys
import time

# Defaults: the 2026-10-23 finance stack, whose LLNG container is recreated from llng-env.json.
# ANAS_LLNG_FIXTURE_HOST names a JSON file for an ANAS-managed disposable stack (prefix,
# docker_host, root, conf_source, data_source, label=null). There the module's container keeps
# its rendered environment: the original database is renamed aside and the backup is restored into
# a newly created empty database of the same name, so start/stop is the only container change.
host = json.loads(pathlib.Path(os.environ['ANAS_LLNG_FIXTURE_HOST']).read_text()) if os.environ.get('ANAS_LLNG_FIXTURE_HOST') else {}
root = pathlib.Path(host.get('root', '/home/whl/anas-llng-ready-test-20261023'))
docker = ['docker', '-H', host.get('docker_host', 'unix:///run/anas-llng-test-1023.sock')]
prefix = host.get('prefix', 'anas_llng_test_1023_')
main, consumer, postgres = [prefix + name for name in ['llng', 'llng_dirwatch', 'postgres']]
backup = root / 'recovery-backup'
data = pathlib.Path(host.get('data_source', str(root / 'data')))
conf = pathlib.Path(host.get('conf_source', str(data / 'llng/conf')))
state = data / ('llng/dirwatch' if host else 'dirwatch')
label = host.get('label', 'llng-ready-20261023')
restored_db = 'llng_restore_20261023'
os.umask(0o077)
action = sys.argv[1]
assert action in {'backup', 'restore', 'rollback', 'inventory', 'failed-restore'}
for name in [main, consumer]:
    info = json.loads(subprocess.check_output(docker + ['inspect', name]))[0]
    assert label is None or info['Config']['Labels']['anas.test.run'] == label
    assert any(m['Source'] == str(conf) for m in info['Mounts'])
    if name == main and host:
        rendered = dict(e.split('=', 1) for e in info['Config']['Env'])

def run(args, **kw):
    return subprocess.run(args, check=True, **kw)

def pg(tool, *args, interactive=False):
    # Peer/trust on the finance stack; password authentication elsewhere.
    return docker + ['exec', *(['-i'] if interactive else []), postgres, 'sh', '-c',
                     'PGPASSWORD="$POSTGRES_PASSWORD" exec "$0" -U "${POSTGRES_USER:-postgres}" "$@"', tool, *args]

def control(verb, name):
    run(docker + [verb, name], stdout=subprocess.DEVNULL)

def inventory(database):
    result = {}
    for table in ['sessions', 'psessions', 'oidcsessions', 'samlsessions']:
        query = 'SELECT count(*), coalesce(md5(string_agg(id || a_session::text, \'\' ORDER BY id)), \'\') FROM ' + table
        text = subprocess.check_output(pg('psql', '-d', database, '-Atc', query), text=True).strip()
        count, digest = text.split('|')
        result[table] = {'count': int(count), 'content_digest': digest}
    return result

def checked_dump(path, expected):
    data = path.read_bytes()
    if hashlib.sha256(data).hexdigest() != expected:
        raise ValueError('backup checksum mismatch; original store retained')
    return data

def require_empty_target(database):
    assert database in {'llng_restore_20261023', 'llng_failed_restore_20261023', env['LLNG_DB_NAME'], aside}
    count = subprocess.check_output(pg('psql', '-d', 'postgres', '-Atc',
        "SELECT count(*) FROM pg_database WHERE datname='" + database + "'"), text=True).strip()
    if count != '0':
        raise ValueError('recovery target already exists; refusing to overwrite it')

def await_ready():
    # The marker survives a stop/start until the entrypoint removes it, so accept only one
    # written after this start, and only once the container's own health check passes.
    started = json.loads(subprocess.check_output(docker + ['inspect', main]))[0]['State']['StartedAt']
    started = calendar.timegm(time.strptime(started[:19], '%Y-%m-%dT%H:%M:%S'))
    deadline = time.monotonic() + 360
    while time.monotonic() < deadline:
        marker = subprocess.run(docker + ['exec', main, 'stat', '-c', '%Y', '/run/llng-configured'], capture_output=True, text=True)
        # The entry proxy routes only to a healthy container.
        health = json.loads(subprocess.check_output(docker + ['inspect', main]))[0]['State'].get('Health')
        if marker.returncode == 0 and int(marker.stdout) >= int(started) and (health is None or health['Status'] == 'healthy'):
            return
        time.sleep(2)
    raise RuntimeError('restored LLNG configuration did not finish; private backup retained')

def start_from_config():
    if host:
        control('start', main)
        await_ready()
        control('start', consumer)
        return
    run(['python3', str(root / 'recreate-llng-passkey.py')], stdout=subprocess.DEVNULL)
    await_ready()
    control('rm', consumer)
    run(['python3', str(root / 'start-directory-consumer.py')], stdout=subprocess.DEVNULL)

def sql(statement):
    run(pg('psql', '-v', 'ON_ERROR_STOP=1', '-d', 'postgres', '-Atc', statement), stdout=subprocess.DEVNULL)

def create(database):
    sql('CREATE DATABASE "%s"%s' % (database, ' OWNER "%s"' % env['DB_USER'] if host else ''))

def import_dump(database, source, **kw):
    owner = ['--role=' + env['DB_USER']] if host else []
    return subprocess.run(pg('pg_restore', *owner, '--no-owner', '--no-privileges', '--exit-on-error', '-d', database,
                             interactive=True), stdin=source, **kw)

env = rendered if host else json.loads((root / 'llng-env.json').read_text())
aside = env['LLNG_DB_NAME'] + '_before_recovery'
if action == 'failed-restore':
    work = root / 'recovery-failure'
    work.mkdir(mode=0o700)
    manifest = json.loads((backup / 'manifest.json').read_text())
    data = checked_dump(backup / 'database.dump', manifest['dump_sha256'])
    broken = work / 'truncated.dump'
    broken.write_bytes(data[:len(data) // 2])
    rejected = False
    try:
        checked_dump(broken, manifest['dump_sha256'])
    except ValueError:
        rejected = True
    assert rejected, 'the same restore checksum guard must reject a damaged archive'
    failed_db = 'llng_failed_restore_20261023'
    require_empty_target(failed_db)
    original_env = b'' if host else (root / 'llng-env.json').read_bytes()
    original_conf = {p.name: hashlib.sha256(p.read_bytes()).hexdigest() for p in conf.glob('lmConf-*.json')}
    control('stop', consumer)
    control('stop', main)
    try:
        before = inventory(env['LLNG_DB_NAME'])
        create(failed_db)
        existing_rejected = False
        try:
            require_empty_target(failed_db)
        except ValueError:
            existing_rejected = True
        assert existing_rejected
        # Deliberately bypass the checked importer to exercise native partial
        # import failure in an empty target as a second, independent boundary.
        with broken.open('rb') as source:
            result = import_dump(failed_db, source, capture_output=True)
        (work / 'private-import.log').write_bytes(result.stdout + result.stderr)
        assert result.returncode != 0, 'native importer must reject a truncated archive'
        assert inventory(env['LLNG_DB_NAME']) == before
        assert host or (root / 'llng-env.json').read_bytes() == original_env
        assert {p.name: hashlib.sha256(p.read_bytes()).hexdigest() for p in conf.glob('lmConf-*.json')} == original_conf
        report = {'checksum_rejected': True, 'native_import_rejected': True, 'existing_target_rejected': True,
                  'original_tables_preserved': True, 'original_configuration_preserved': True,
                  'failed_database_retained': failed_db}
        (work / 'manifest.json').write_text(json.dumps(report))
    finally:
        control('start', main)
        await_ready()
        control('start', consumer)
    print(json.dumps(report))
elif action == 'inventory':
    print(json.dumps({'database': env['LLNG_DB_NAME'], 'tables': inventory(env['LLNG_DB_NAME'])}))
elif action == 'backup':
    assert not backup.exists(), 'retain the previous backup rather than overwrite it'
    backup.mkdir(mode=0o700)
    control('stop', consumer)
    control('stop', main)
    try:
        shutil.copytree(conf, backup / 'conf')
        shutil.copytree(state, backup / 'dirwatch')
        if host:  # Signing keys live in the native configuration copied above.
            latest = max(conf.glob('lmConf-*.json'), key=lambda p: int(p.stem.split('-')[1]))
            (backup / 'oidc.pub').write_text(json.loads(latest.read_text())['oidcServicePublicKeySig'])
        else:
            for name in ['llng-env.json', 'oidc.key', 'oidc.pub']:
                shutil.copy2(root / name, backup / name)
        with (backup / 'database.dump').open('wb') as output:
            run(pg('pg_dump', '--no-owner', '--no-privileges', '-Fc', env['LLNG_DB_NAME']), stdout=output)
        report = {'database': env['LLNG_DB_NAME'], 'tables': inventory(env['LLNG_DB_NAME']),
                  'dump_sha256': hashlib.sha256((backup / 'database.dump').read_bytes()).hexdigest(),
                  'public_key_sha256': hashlib.sha256((backup / 'oidc.pub').read_bytes()).hexdigest(),
                  'pending_sha256': hashlib.sha256((backup / 'dirwatch/pending.json').read_bytes()).hexdigest(),
                  'pending_count': len(json.loads((backup / 'dirwatch/pending.json').read_text())['pending'])}
        (backup / 'manifest.json').write_text(json.dumps(report))
        print(json.dumps(report))
    finally:
        control('start', main)
        await_ready()
        control('start', consumer)
elif action == 'restore':
    manifest = json.loads((backup / 'manifest.json').read_text())
    assert env['LLNG_DB_NAME'] == manifest['database']
    checked_dump(backup / 'database.dump', manifest['dump_sha256'])
    assert not (conf.parent / 'conf-before-recovery').exists()
    if host:
        restored_db = env['LLNG_DB_NAME']
        require_empty_target(aside)
    else:
        require_empty_target(restored_db)
    control('stop', consumer)
    control('stop', main)
    if host:
        sql('ALTER DATABASE "%s" RENAME TO "%s"' % (restored_db, aside))
    create(restored_db)
    with (backup / 'database.dump').open('rb') as source:
        assert import_dump(restored_db, source).returncode == 0, 'checked archive import failed'
    actual = inventory(restored_db)
    assert actual == manifest['tables'], 'restore must preserve every session and persistent credential row'
    conf.rename(conf.parent / 'conf-before-recovery')
    shutil.copytree(backup / 'conf', conf)
    for path in conf.glob('lmConf-*.json'):
        value = json.loads(path.read_text())
        for section in ['globalStorageOptions', 'persistentStorageOptions', 'oidcStorageOptions', 'samlStorageOptions', 'casStorageOptions', 'notificationStorageOptions']:
            for key in ['DataSource', 'dbiChain']:
                if key in value.get(section, {}):
                    value[section][key] = value[section][key].replace('database=' + manifest['database'] + ';', 'database=' + restored_db + ';')
        path.write_text(json.dumps(value))
    state.rename(state.parent / 'dirwatch-before-recovery')
    shutil.copytree(backup / 'dirwatch', state)
    assert hashlib.sha256((state / 'pending.json').read_bytes()).hexdigest() == manifest['pending_sha256']
    for path in [state, *state.rglob('*')]: os.chown(path, 33, 33)
    if not host:
        env['LLNG_DB_NAME'] = restored_db
        (root / 'llng-env.json').write_text(json.dumps(env))
    start_from_config()
    print(json.dumps({'restored_database': restored_db, 'empty_target': True, 'tables_match': True, 'original_retained': True, 'pending_preserved': manifest['pending_count']}))
else:
    assert (conf.parent / 'conf-before-recovery').is_dir()
    control('stop', consumer)
    control('stop', main)
    # Preserve the failed recovery for diagnosis, including new credential counters.
    conf.rename(conf.parent / 'conf-recovery-at-rollback')
    (conf.parent / 'conf-before-recovery').rename(conf)
    state.rename(state.parent / 'dirwatch-recovery-at-rollback')
    (state.parent / 'dirwatch-before-recovery').rename(state)
    if host:
        sql('ALTER DATABASE "%s" RENAME TO "%s"' % (env['LLNG_DB_NAME'], env['LLNG_DB_NAME'] + '_recovery_at_rollback'))
        sql('ALTER DATABASE "%s" RENAME TO "%s"' % (aside, env['LLNG_DB_NAME']))
    else:
        shutil.copy2(backup / 'llng-env.json', root / 'llng-env.json')
    start_from_config()
    print(json.dumps({'rolled_back': True, 'recovery_artifacts_retained': True}))
