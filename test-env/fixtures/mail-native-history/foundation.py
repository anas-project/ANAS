#!/usr/bin/env python3
"""Prepare and hold actual native fixtures. This candidate never starts a lease."""
# CASE_DRAFT: MAILMOD-T-080 historical-source compatibility subset only
import sys
sys.dont_write_bytecode = True
from pathlib import Path
import argparse, json, os, re, secrets, ssl, time
from fixture_contract import (Plan, Phase, Refused, Incomplete, KnownFailure, Unknown, PURPOSE, FILE_PATHS,
    require, exact_keys, mkdir, ensure_directory, directory, canonical, file_bytes, read, put, write, ref,
    read_ref, decode, digest, prior, now)

FINAL_INPUTS_FROZEN = False
DMS_BASE = 'ghcr.io/docker-mailserver/docker-mailserver:16.0.1'
DMS_DIGEST = 'sha256:d0fe7668defe157aad57ea31b1707ad1e2fb57d7a91bdf17cbdf876549946c86'
DMS_CONFIG = 'sha256:4b35cb5d547b3cb7e2de20ce5c0687f4f4bd3694665277dda319246be115b527'
IMAGES = {'sha256:9dde9de534a1962ecc0a66bb46ba8ca8727eccbe42ab846d2c7c2ffecd43c244': ('sha256:339c4dd98a38d35ef9ad4c9164231c9905c4cbd046287813fb8170f5f3ddd362', 'sha256:9dde9de534a1962ecc0a66bb46ba8ca8727eccbe42ab846d2c7c2ffecd43c244'),
          'roundcube/roundcubemail:1.7.5-apache': ('sha256:ebf5271ff6f15fd5939c66b31525ba1bfaefdeae8bc2b69f631e10890b1ad15f', 'sha256:0fe4fa023dcd7d3d4bd0e31f331b3c052a62689681b7fc519cdb32444e0c2a4c')}
GENERATION = '10000000-0000-4000-8000-000000000001'

# These real bootstrap reads never expose role passwords.
INVENTORY_SQL = """SELECT json_build_object(
 'databases',(SELECT json_agg(row_to_json(x) ORDER BY x.oid) FROM (SELECT oid,datname,datdba,encoding,datcollate,datctype,datistemplate,datallowconn,datconnlimit FROM pg_database ORDER BY oid) x),
 'roles',(SELECT json_agg(row_to_json(x) ORDER BY x.oid) FROM (SELECT oid,rolname,rolsuper,rolinherit,rolcreaterole,rolcreatedb,rolcanlogin,rolreplication,rolbypassrls,rolconnlimit FROM pg_roles ORDER BY oid) x));"""
IDENTITY_SQL = """SELECT json_build_object('database',current_database(),'role','anas_mail_model',
 'database_oid',(SELECT oid::bigint FROM pg_database WHERE datname=current_database()),
 'role_oid',(SELECT oid::bigint FROM pg_roles WHERE rolname='anas_mail_model'),
 'postmaster_started_at',to_char(pg_postmaster_start_time() AT TIME ZONE 'UTC','YYYY-MM-DD"T"HH24:MI:SS.US"Z"'),
 'system_identifier',(SELECT system_identifier::text FROM pg_control_system()),
 'database_owner',(SELECT pg_get_userbyid(datdba) FROM pg_database WHERE datname=current_database()),
 'fresh_empty',NOT EXISTS(SELECT 1 FROM pg_class c JOIN pg_namespace n ON n.oid=c.relnamespace WHERE n.nspname NOT IN ('pg_catalog','information_schema') AND n.nspname NOT LIKE 'pg_toast%') AND NOT EXISTS(SELECT 1 FROM pg_namespace WHERE nspname='mail'),
 'model_role_nonprivileged',(SELECT rolcanlogin AND NOT rolsuper AND NOT rolcreatedb AND NOT rolcreaterole AND NOT rolreplication AND NOT rolbypassrls FROM pg_roles WHERE rolname='anas_mail_model'));"""


def private(path, value, parent_mode=0o700):
    if not isinstance(value, (str, bytes)): value = json.dumps(value, ensure_ascii=False, allow_nan=False)
    write(path, value, parent_mode=parent_mode)


def selected_caps(plan, role):
    text = plan.source_bytes('modules/mail/docker-compose.yml').decode()
    if role == 'dms': block = text.split('  anas_mail_dms:\n', 1)[1].split('  anas_mail_webmail:\n', 1)[0]
    else: block = text.split('  anas_mail_webmail:\n', 1)[1]
    match = re.search(r'^    cap_add: \[([A-Z_, ]+)\]$', block, re.M)
    require(match and '    cap_drop: [ALL]' in block, 'original compose capability block required')
    caps = [x.strip() for x in match[1].split(',')]
    require(caps and len(caps) == len(set(caps)) and all(re.fullmatch(r'[A-Z_]+', x) for x in caps), 'capability shape')
    return caps


def inspect_container(plan, job, role, identifier, expected, timeout):
    result = job.docker('inspect', identifier, timeout=timeout)
    value = decode(result.stdout)
    require(type(value) is list and len(value) == 1, 'single actual container inspect required')
    c = value[0]
    require(c['Id'] == identifier and c['Name'] == '/' + plan.names[role], 'container identity/name changed')
    require(c['Config']['Labels'].get('anas.mail-runtime-test') == expected['label'], 'container ownership mismatch')
    require(c['State']['Running'] is True and c['State']['Status'] == 'running', 'held container not running')
    require(c['HostConfig']['Privileged'] is False and c['HostConfig']['RestartPolicy']['Name'] in ('', 'no'), 'unowned restart/privilege')
    require(not c['HostConfig'].get('PortBindings') and all(not x for x in c['NetworkSettings'].get('Ports', {}).values()), 'public host publishing refused')
    require(c['HostConfig']['NetworkMode'] == expected['network'], 'container network mismatch')
    require(c['Config']['Image'] == expected['image'], 'container image selection changed')
    require(re.fullmatch(r'sha256:[0-9a-f]{64}', c['Image']), 'actual image ID required')
    if expected.get('caps') is not None:
        norm = lambda values: [x.removeprefix('CAP_') for x in (values or [])]
        require(norm(c['HostConfig']['CapDrop']) == ['ALL'] and sorted(norm(c['HostConfig']['CapAdd'])) == sorted(expected['caps']), 'actual capabilities differ')
    mounts = {x['Destination']: x for x in c['Mounts']}
    for target, source, rw in expected['mounts']:
        m = mounts.get(target)
        require(m is not None and m['Type'] == 'bind' and m['Source'] == source and m['RW'] is rw, 'actual bind mount mismatch')
    require({x['Destination'] for x in c['Mounts'] if x['Type'] == 'bind'} == {x[0] for x in expected['mounts']}, 'unexpected host bind')
    observed = {'id': identifier, 'image': c['Image'], 'created': c['Created'], 'started_at': c['State']['StartedAt']}
    require(all(type(x) is str and x for x in observed.values()) and not observed['started_at'].startswith('0001-'), 'actual birth missing')
    record = {'schema': 'anas.mail-native-history-container-observation/v1', 'run_id': plan.run_id,
              'plan_sha256': plan.sha256, 'role': role, 'expected': expected, 'container': observed,
              'raw_terminal': result.evidence,
              'mounts': [{'source': x['Source'], 'target': x['Destination'], 'rw': x['RW']} for x in c['Mounts'] if x['Type'] == 'bind']}
    put(job.folder / (role + '-container.json'), record)
    return record


def check_image(job, image, expected, config, timeout):
    runtime_id = job.docker('image', 'inspect', image, '--format', '{{.Id}}', timeout=timeout).stdout.decode().strip()
    digests = decode(job.docker('image', 'inspect', image, '--format', '{{json .RepoDigests}}', timeout=timeout).stdout)
    require(runtime_id in (expected, config) or image.rsplit(':', 1)[0] + '@' + expected in (digests or []),
            'fixed native dependency repository digest mismatch')
    return runtime_id


def dms(plan, job):
    require(not plan.fixture.exists(), 'fixture already exists; do not replay')
    mkdir(plan.fixture); root = mkdir(plan.dms)
    for child in ['build', 'input', 'evidence', 'mail', 'state', 'logs', 'config']: mkdir(root / child)
    require(job.docker('info', '--format', '{{.DockerRootDir}}').stdout.decode().strip() == str(plan.data_root), 'wrong Docker root')
    base_runtime = check_image(job, DMS_BASE, DMS_DIGEST, DMS_CONFIG, 120)
    for role, target, mode in [('dms_elf', 'build/anas-mail-dms', 0o755), ('dms_test_elf', 'input/dms.test', 0o700)]:
        write(root / target, read_ref(plan.artifacts[role], 0o700, 256 << 20), mode)
    write(root / 'build/supervisor.conf', plan.source_bytes('modules/mail/dms/supervisor.conf'))
    write(root / 'build/entrypoint.sh', plan.source_bytes('modules/mail/dms/entrypoint.sh'), 0o755)
    source_docker = plan.source_bytes('modules/mail/dms/Dockerfile').decode()
    require(source_docker.count('FROM ' + DMS_BASE + '\n') == 1, 'fixed Dockerfile base required')
    runtime = source_docker.split('FROM ' + DMS_BASE + '\n', 1)[1]
    for old, new in [('COPY --from=build --chmod=0755 /out/anas-mail-dms', 'COPY anas-mail-dms'),
                     ('COPY dms/supervisor.conf', 'COPY supervisor.conf'),
                     ('COPY --chmod=0755 dms/entrypoint.sh', 'COPY --chmod=0755 entrypoint.sh')]:
        require(runtime.count(old) == 1, 'original image assembly clause changed'); runtime = runtime.replace(old, new)
    write(root / 'build/Dockerfile', 'FROM ' + DMS_BASE + '\n' + runtime)
    built = job.docker('build', '--network', 'none', '--label', 'anas.mail-runtime-test=' + str(root),
                       '-t', plan.images['dms'], str(root / 'build'), check=False, timeout=180, kind='create')
    write(root / 'evidence/build.log', built.stdout)
    if built.returncode: raise KnownFailure('isolated DMS runtime assembly failed')
    token, dovecot, sender = [secrets.token_hex(32) for _ in range(3)]
    cfg = {'Host': 'mail.mailtest.invalid:9443', 'Token': token, 'CertFile': '/input/cert.pem',
           'KeyFile': '/input/key.pem', 'CapacityBytes': 2 << 30,
           'Runtime': {'GoURL': 'https://manage.mailtest.invalid:8443', 'DovecotToken': dovecot,
                       'SenderToken': sender, 'CAFile': '/input/cert.pem'}}
    private(root / 'input/dms.json', cfg)
    private(root / 'input/native.json', {'Token': token, 'CAFile': '/input/cert.pem', 'Outbound': False,
                                        'OutboundConfigured': False, 'IntakeQuota': False})
    job.run(['openssl', 'req', '-x509', '-newkey', 'rsa:2048', '-nodes', '-days', '2', '-subj', '/CN=mail.mailtest.invalid',
             '-addext', 'subjectAltName=DNS:mail.mailtest.invalid,DNS:manage.mailtest.invalid,DNS:webmail.mailtest.invalid',
             '-keyout', str(root / 'input/key.pem'), '-out', str(root / 'input/cert.pem')], kind='write')
    # Generated original certificate/private key files stay within the original input mount.
    os.chmod(root / 'input/key.pem', 0o600); os.chmod(root / 'input/cert.pem', 0o600)
    file_bytes(root / 'input/key.pem'); file_bytes(root / 'input/cert.pem')
    settings = {'MAIL_DMS_CONFIG': '/input/dms.json', 'ENABLE_CLAMAV': '0', 'ENABLE_AMAVIS': '0',
        'ENABLE_SPAMASSASSIN': '0', 'ENABLE_FAIL2BAN': '0', 'ENABLE_RSPAMD': '1', 'ENABLE_RSPAMD_REDIS': '0',
        'ENABLE_OPENDKIM': '0', 'ENABLE_OPENDMARC': '0', 'ENABLE_POLICYD_SPF': '0', 'ENABLE_QUOTAS': '1',
        'ENABLE_UPDATE_CHECK': '0', 'PERMIT_DOCKER': 'none', 'SPOOF_PROTECTION': '0', 'SSL_TYPE': 'manual',
        'SSL_CERT_PATH': '/input/cert.pem', 'SSL_KEY_PATH': '/input/key.pem', 'ENABLE_OAUTH2': '1',
        'OAUTH2_INTROSPECTION_URL': 'https://manage.mailtest.invalid:8443/internal/protocol/introspect',
        'POSTMASTER_ADDRESS': 'bootstrap@mailboxes.anas.invalid', 'LOG_LEVEL': 'warn'}
    write(root / 'input/dms.env', '\n'.join(k + '=' + v for k, v in settings.items()) + '\n')
    network_created = job.docker('network', 'create', '--internal', '--label', 'anas.mail-runtime-test=' + str(root),
                                 plan.names['network'], kind='create')
    network_id = job.resource('network', network_created, {'label': str(root), 'internal': True})
    caps = selected_caps(plan, 'dms')
    expected_mounts = [('/var/mail', str(root / 'mail'), True), ('/var/mail-state', str(root / 'state'), True),
        ('/var/log/mail', str(root / 'logs'), True), ('/tmp/docker-mailserver', str(root / 'config'), True),
        ('/input', str(root / 'input'), False), ('/native-history', str(plan.case), True),
        ('/native-history/' + plan.fixture.name, str(plan.fixture), False)]
    args = ['run', '-d', '--name', plan.names['dms'], '--hostname', 'mail.mailtest.invalid',
            '--add-host', 'mail.mailtest.invalid:127.0.0.1', '--add-host', 'manage.mailtest.invalid:127.0.0.1',
            '--add-host', 'webmail.mailtest.invalid:127.0.0.1', '--label', 'anas.mail-runtime-test=' + str(root),
            '--network', plan.names['network'], '--network-alias', 'mail.mailtest.invalid', '--network-alias', 'manage.mailtest.invalid',
            '--network-alias', 'direct.mailtest.invalid', '--memory', '512m', '--env-file', str(root / 'input/dms.env'), '--cap-drop', 'ALL']
    for c in caps: args += ['--cap-add', c]
    for target, source, rw in expected_mounts: args += ['-v', source + ':' + target + ('' if rw else ':ro')]
    args.append(plan.images['dms'])
    expected = {'label': str(root), 'network': plan.names['network'], 'image': plan.images['dms'], 'caps': caps, 'mounts': expected_mounts}
    identifier = job.resource('dms', job.docker(*args, kind='create'), expected)
    adapter_probe = """import http.client,json,ssl
cfg=json.load(open('/input/native.json'))
connection=http.client.HTTPSConnection('mail.mailtest.invalid',9443,timeout=2,context=ssl.create_default_context(cafile=cfg['CAFile']))
connection.request('GET','/v1/startup-probe',headers={'Authorization':'Bearer '+cfg['Token']})
assert connection.getresponse().status==404
connection.close()
"""
    for _ in range(120):
        if job.docker('exec', identifier, 'python3', '-c', adapter_probe, check=False).returncode == 0: break
        require(job.docker('inspect', '--format', '{{.State.Running}}', identifier, check=False).stdout.decode().strip() == 'true', 'DMS exited before readiness')
        job.pause()
    else: raise KnownFailure('DMS empty-account adapter startup timeout')
    startup = job.docker('exec', '-e', 'MAIL_DMS_NATIVE_CONFIG=/input/native.json', identifier, '/input/dms.test',
                         '-test.v', '-test.run', '^TestDMSNativeReadback$', '-test.timeout', '180s', timeout=210, check=False, kind='test')
    write(root / 'evidence/cold-start.log', startup.stdout)
    if startup.returncode: raise KnownFailure('DMS native cold-start readback failed')
    result = job.docker('exec', '-e', 'MAIL_DMS_NATIVE_CONFIG=/input/native.json', identifier, '/input/dms.test',
                        '-test.v', '-test.run', '^TestDMSNative(Outbound|Intake)$', '-test.timeout', '360s', timeout=390, check=False, kind='test')
    write(root / 'evidence/native.log', result.stdout)
    if result.returncode:
        diagnostic = """import json,smtplib,time
out={};start=time.monotonic()
try:
 s=smtplib.SMTP('127.0.0.1',25,timeout=15)
 out['greeting_seconds']=round(time.monotonic()-start,3)
 for label,action in [('helo',lambda:s.ehlo('localhost.localdomain')),('mail',lambda:s.mail('')),('rcpt',lambda:s.rcpt('alice@example.test'))]:
  before=time.monotonic();code,message=action();out[label]={'code':code,'message':message.decode(errors='replace'),'seconds':round(time.monotonic()-before,3)}
 s.rset();s.quit()
except Exception as exc:out['error']=str(exc)
print(json.dumps(out))
"""
        probe = job.docker('exec', '-i', identifier, 'python3', '-', data=diagnostic.encode(), check=False, timeout=25)
        write(root / 'evidence/smtp-diagnostic.json', probe.stdout)
        raise KnownFailure('DMS native readback tests failed')
    actual = inspect_container(plan, job, 'dms', identifier, expected, 120)
    net = decode(job.docker('network', 'inspect', network_id).stdout)
    require(type(net) is list and len(net) == 1 and net[0]['Id'] == network_id and net[0]['Internal'] is True
            and net[0]['Labels'].get('anas.mail-runtime-test') == str(root), 'owned internal network mismatch')
    put(job.folder / 'network.json', {'id': network_id, 'name': plan.names['network'], 'label': str(root), 'internal': True})
    return {'dms': actual, 'network': {'id': network_id, 'name': plan.names['network']}, 'base_runtime_id': base_runtime,
            'selected_suites': ['^TestDMSNativeReadback$', '^TestDMSNative(Outbound|Intake)$'],
            'original_branch_flags_unchanged': True, 'whole_native_case_executed': False}


def psql(job, pg_id, sql, database='postgres', check=True):
    require(database in {'postgres', 'anas_mail_cold_1025', 'anas_mail_roundcube_1026'}, 'fixed fixture database only')
    return job.docker('exec', '-i', pg_id, 'sh', '-c',
        'export PGPASSWORD="$POSTGRES_PASSWORD"; exec psql -X -h 127.0.0.1 -U fixture_bootstrap -d ' + database + ' -v ON_ERROR_STOP=1 -qAt',
        data=sql.encode(), timeout=90, check=check, kind='read' if sql.lstrip().startswith('SELECT') else 'write')


def postgres_roundcube(plan, job):
    previous = prior(plan, 'dms'); dms_id = previous['data']['dms']['container']['id']; network = previous['data']['network']['name']
    root = mkdir(plan.rc)
    for name in ['input', 'evidence', 'pgdata', 'temp']: mkdir(root / name, 0o755 if name == 'pgdata' else 0o700)
    for image, (expected, config) in IMAGES.items(): check_image(job, image, expected, config, 90)
    require(job.docker('inspect', '--format', '{{index .Config.Labels "anas.mail-runtime-test"}}', dms_id, timeout=90).stdout.decode().strip() == str(plan.dms), 'DMS ownership changed')
    job.docker('build', '--network', 'none', '-t', plan.images['roundcube'], '-f', str(plan.source / 'modules/mail/roundcube/Dockerfile'),
               str(plan.source / 'modules/mail'), timeout=120, kind='create')
    readability = job.docker('run', '--rm', '--name', 'anas_mail_history_probe_' + plan.sid + '_readability', '--label', 'anas.mail-runtime-test=' + str(root), '--network', 'none', '--user', '33:33', '--entrypoint', 'php', plan.images['roundcube'], '-r',
        '$paths=["/var/roundcube/config/anas-mail.php", "/usr/src/roundcubemail/plugins/anas_mail/anas_mail.php", "/usr/src/roundcubemail/plugins/anas_mail/directory.php", "/usr/src/roundcubemail/plugins/anas_mail/localization/en_US.inc"]; foreach($paths as $p) { if(!is_readable($p)) {fwrite(STDERR,"web source unreadable\\n"); exit(1);} } echo "web sources readable\\n";', timeout=90, kind='test')
    write(root / 'evidence/web-source-readability.log', readability.stdout)
    for path in ['plugins/anas_mail/anas_mail.php', 'config/anas-mail.php']:
        absolute = '/usr/src/roundcubemail/' + path if path.startswith('plugins') else '/var/roundcube/' + path
        lint = job.docker('run', '--rm', '--name', 'anas_mail_history_probe_' + plan.sid + '_lint_' + str(['plugins/anas_mail/anas_mail.php', 'config/anas-mail.php'].index(path)), '--label', 'anas.mail-runtime-test=' + str(root), '--network', 'none', '--entrypoint', 'php', plan.images['roundcube'], '-l', absolute, timeout=90, kind='test')
        write(root / ('evidence/lint-' + Path(path).name + '.log'), lint.stdout)
    status_test = plan.source / 'modules/mail/roundcube/tests/status.php'
    render = job.docker('run', '--rm', '--name', 'anas_mail_history_probe_' + plan.sid + '_status', '--label', 'anas.mail-runtime-test=' + str(root), '--network', 'none', '-v', str(status_test) + ':/tmp/anas-status-test.php:ro',
        '--entrypoint', 'php', plan.images['roundcube'], '/tmp/anas-status-test.php', '/usr/src/roundcubemail/plugins/anas_mail/anas_mail.php', timeout=90, kind='test')
    write(root / 'evidence/status-render.log', render.stdout)
    password, role_password, rc_password, service, encryption = [secrets.token_hex(32) for _ in range(5)]
    write(root / 'input/pg.env', 'POSTGRES_USER=fixture_bootstrap\nPOSTGRES_DB=postgres\nPOSTGRES_PASSWORD=' + password + '\n')
    pg_image = 'sha256:9dde9de534a1962ecc0a66bb46ba8ca8727eccbe42ab846d2c7c2ffecd43c244'
    pg_expected = {'label': str(root), 'network': 'container:' + dms_id, 'image': pg_image, 'caps': None,
                   'mounts': [('/var/lib/postgresql', str(root / 'pgdata'), True)]}
    pg_created = job.docker('run', '-d', '--name', plan.names['postgres'], '--label', 'anas.mail-runtime-test=' + str(root),
        '--network', 'container:' + dms_id, '--memory', '256m', '--user', '0:0', '--env-file', str(root / 'input/pg.env'),
        '-v', str(root / 'pgdata') + ':/var/lib/postgresql', pg_image, timeout=90, kind='create')
    pg_id = job.resource('postgres', pg_created, pg_expected)
    for _ in range(90):
        if job.docker('exec', pg_id, 'pg_isready', '-t', '2', '-h', '127.0.0.1', '-U', 'fixture_bootstrap', check=False, timeout=10).returncode == 0: break
        require(job.docker('inspect', '--format', '{{.State.Running}}', pg_id, timeout=90).stdout.decode().strip() == 'true', 'combined native PG exited before readiness')
        job.pause()
    else: raise KnownFailure('combined native PG startup timeout')
    before_result = psql(job, pg_id, INVENTORY_SQL); before = decode(before_result.stdout)
    require(not any(x['datname'] in {'anas_mail_cold_1025', 'anas_mail_roundcube_1026'} for x in before['databases'])
            and not any(x['rolname'] in {'anas_mail_model', 'anas_webmail_model'} for x in before['roles']), 'fresh fixture database/roles already exist')
    sql = "CREATE ROLE anas_mail_model LOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE PASSWORD '" + role_password + "';\nCREATE DATABASE anas_mail_cold_1025 OWNER anas_mail_model;\nCREATE ROLE anas_webmail_model LOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE PASSWORD '" + rc_password + "';\nCREATE DATABASE anas_mail_roundcube_1026 OWNER anas_webmail_model;\n"
    psql(job, pg_id, sql)
    after_result = psql(job, pg_id, INVENTORY_SQL); after = decode(after_result.stdout)
    require([x for x in after['databases'] if x['datname'] not in {'anas_mail_cold_1025', 'anas_mail_roundcube_1026'}] == before['databases']
            and [x for x in after['roles'] if x['rolname'] not in {'anas_mail_model', 'anas_webmail_model'}] == before['roles']
            and len(after['databases']) == len(before['databases']) + 2 and len(after['roles']) == len(before['roles']) + 2,
            'fresh fixture changed an unrelated database/role')
    identity_result = psql(job, pg_id, IDENTITY_SQL, 'anas_mail_cold_1025'); identity = decode(identity_result.stdout)
    exact_keys(identity, {'database', 'role', 'database_oid', 'role_oid', 'postmaster_started_at', 'system_identifier', 'database_owner', 'fresh_empty', 'model_role_nonprivileged'})
    require(identity['database'] == 'anas_mail_cold_1025' and identity['role'] == identity['database_owner'] == 'anas_mail_model'
            and type(identity['database_oid']) is int and identity['database_oid'] > 0 and type(identity['role_oid']) is int and identity['role_oid'] > 0
            and identity['fresh_empty'] is True and identity['model_role_nonprivileged'] is True
            and re.fullmatch(r'[0-9]+', identity['system_identifier']), 'actual fresh PG identity refused')
    inventory = {'schema': 'anas.mail-native-history-fresh-pg-inventory/v1', 'run_id': plan.run_id, 'plan_sha256': plan.sha256,
                 'before': before, 'after': after, 'database': identity,
                 'before_terminal': before_result.evidence, 'after_terminal': after_result.evidence, 'identity_terminal': identity_result.evidence}
    put(plan.private / 'fresh-pg-inventory.json', inventory)
    cfg = read(plan.dms / 'input/dms.json'); rc_dsn = 'pgsql://anas_webmail_model:' + rc_password + '@mail.mailtest.invalid:5432/anas_mail_roundcube_1026'
    rc = {'go_origin': 'https://manage.mailtest.invalid:8444', 'public_origin': 'https://webmail.mailtest.invalid:8444',
          'internal_url': 'https://manage.mailtest.invalid:8443', 'service_token': service, 'ca_file': '/run/anas/mail-webmail-input/cert.pem',
          'dms_host': 'mail.mailtest.invalid', 'encryption_key': encryption, 'db_dsnw': rc_dsn, 'language': 'en', 'company_directory': True}
    rc_input = mkdir(root / 'rc-input', 0o755)
    private(rc_input / 'config.json', rc, parent_mode=0o755)
    write(rc_input / 'cert.pem', file_bytes(plan.dms / 'input/cert.pem'), 0o644, parent_mode=0o755)
    caps = selected_caps(plan, 'roundcube')
    rc_expected = {'label': str(root), 'network': network, 'image': plan.images['roundcube'], 'caps': caps,
                   'mounts': [('/run/anas/mail-webmail-input', str(rc_input), False), ('/tmp/roundcube-temp', str(root / 'temp'), True)]}
    args = ['run', '-d', '--name', plan.names['roundcube'], '--hostname', 'webmail.mailtest.invalid', '--label', 'anas.mail-runtime-test=' + str(root),
        '--network', network, '--network-alias', 'anas-webmail-native', '--memory', '256m', '--cap-drop', 'ALL']
    for c in caps: args += ['--cap-add', c]
    args += ['-e', 'ROUNDCUBEMAIL_DB_TYPE=pgsql', '-e', 'ROUNDCUBEMAIL_DB_HOST=mail.mailtest.invalid', '-e', 'ROUNDCUBEMAIL_DB_USER=anas_webmail_model',
        '-e', 'ROUNDCUBEMAIL_DB_NAME=anas_mail_roundcube_1026', '--tmpfs', '/run/anas/mail-webmail:rw,noexec,nosuid,size=1m,mode=755',
        '-v', str(rc_input) + ':/run/anas/mail-webmail-input:ro', '-v', str(root / 'temp') + ':/tmp/roundcube-temp', plan.images['roundcube']]
    rc_id = job.resource('roundcube', job.docker(*args, timeout=90, kind='create'), rc_expected)
    for _ in range(60):
        ready = job.docker('exec', rc_id, 'php', '-r', '$s=@fsockopen("127.0.0.1",80);exit($s?0:1);', check=False, timeout=90)
        if ready.returncode == 0: break
        require(job.docker('inspect', '--format', '{{.State.Running}}', rc_id, timeout=90).stdout.decode().strip() == 'true', 'native Roundcube exited before ready')
        job.pause()
    else: raise KnownFailure('native Roundcube startup timeout')
    psql(job, pg_id, 'SELECT count(*) FROM session; SELECT count(*) FROM users; SELECT count(*) FROM identities; SELECT count(*) FROM contacts;', 'anas_mail_roundcube_1026')
    require(job.docker('exec', rc_id, 'stat', '-c', '%u:%a', '/run/anas/mail-webmail/config.json', timeout=90).stdout.decode().strip() == '33:600', 'original web UID/private mode assertion')
    job.docker('exec', rc_id, 'php', '-r', 'require "/var/www/html/program/include/iniset.php"; require "/var/www/html/plugins/anas_mail/directory.php"; $b=new anas_company_directory(null); if(!$b->readonly || !$b->groups) exit(1);', timeout=90)
    private(plan.dms / 'input/roundcube-store.json', {'dsn': 'postgres://anas_mail_model:' + role_password + '@127.0.0.1:5432/anas_mail_cold_1025?sslmode=disable'})
    private(plan.dms / 'input/roundcube-native.json', {'DMS': cfg['Token'], 'Dovecot': cfg['Runtime']['DovecotToken'], 'Sender': cfg['Runtime']['SenderToken'],
        'Roundcube': service, 'CAFile': '/input/cert.pem', 'CertFile': '/input/cert.pem', 'KeyFile': '/input/key.pem',
        'RoundcubeDSN': rc_dsn.replace('pgsql://', 'postgres://') + '?sslmode=disable'})
    current = read_ref(plan.artifacts['current_elf'], 0o700, 256 << 20)
    require(digest(plan.source_bytes('test-artifacts/mail-service.test')) == digest(current), 'current native ELF/source pack mismatch')
    write(plan.dms / 'input/service.test', current, 0o700)
    pg_observed = inspect_container(plan, job, 'postgres', pg_id, pg_expected, 90)
    rc_observed = inspect_container(plan, job, 'roundcube', rc_id, rc_expected, 90)
    return {'dms': previous['data']['dms'], 'postgres': pg_observed, 'roundcube': rc_observed,
            'network': previous['data']['network'], 'database': identity,
            'fresh_inventory_ref': plan.private_ref(plan.private / 'fresh-pg-inventory.json'),
            'native_parent_not_executed': True, 'old37_not_executed': True}


def historical_certificates(plan, job):
    dms_previous = prior(plan, 'dms'); previous = prior(plan, 'postgres-roundcube')
    require(not (plan.private / 'input.json').exists() and not (plan.private / 'old37-intent.json').exists(), 'history has already started')
    for kind, subject, san, expected in [('source', '/CN=relay.example.test', 'DNS:relay.example.test,IP:127.0.0.1', {('DNS', 'relay.example.test'), ('IP Address', '127.0.0.1')}),
        ('notify', '/CN=127.0.0.1', 'IP:127.0.0.1', {('IP Address', '127.0.0.1')})]:
        folder = mkdir(plan.private / (kind + '-tls'))
        job.run(['openssl', 'req', '-x509', '-newkey', 'rsa:2048', '-nodes', '-days', '2', '-subj', subject,
                 '-addext', 'subjectAltName=' + san, '-keyout', str(folder / 'key.pem'), '-out', str(folder / 'cert.pem')], timeout=120, kind='write')
        for name in ['cert.pem', 'key.pem']: os.chmod(folder / name, 0o600); file_bytes(folder / name)
        context = ssl.SSLContext(ssl.PROTOCOL_TLS_SERVER); context.load_cert_chain(str(folder / 'cert.pem'), str(folder / 'key.pem'))
        observed = ssl._ssl._test_decode_cert(str(folder / 'cert.pem'))
        require(set(observed.get('subjectAltName', [])) == expected, 'exact source/notify SAN mismatch')
    job.admit(10)
    ensure_directory(plan.case / 'sources')
    source_cert = file_bytes(plan.private / 'source-tls/cert.pem').decode(); source_key = file_bytes(plan.private / 'source-tls/key.pem').decode()
    notify_cert = file_bytes(plan.private / 'notify-tls/cert.pem').decode()
    for key, port in [('prefix', 8445), ('vps', 8446)]:
        require(not (plan.case / 'sources' / key).exists(), 'only old production Initialize may create source state')
        reader, control = secrets.token_hex(32), secrets.token_hex(32)
        require(reader != control, 'source credentials must be distinct')
        config = {'schema': 'anas.mail-vps-runtime/v1', 'directory': '/native-history/sources/' + key,
            'source_id': plan.value['history'][key + '_source_id'], 'generation': GENERATION, 'domains': ['example.test'],
            'capacity_bytes': 8 << 20, 'delivered_days': 7, 'listen': '127.0.0.1:' + str(port), 'certificate_host': '127.0.0.1',
            'reader': reader, 'control': control, 'tls_certificate': source_cert, 'tls_private_key': source_key,
            'notification_origin': 'https://127.0.0.1:8447' if key == 'vps' else '', 'notification_secret': secrets.token_hex(32) if key == 'vps' else '',
            'notification_ca': notify_cert if key == 'vps' else '', 'smtp_listen': '127.0.0.1:2526' if key == 'vps' else '',
            'smtp_hostname': 'relay.example.test' if key == 'vps' else ''}
        private(plan.private / (key + '-runtime.json'), config)
    files = []
    for role, path in FILE_PATHS.items():
        r = plan.private_ref(plan.host_path(path)); require(r['path'] == path, 'fixed private file mapping'); files.append({'role': role, **r})
    ledger = {'schema': 'anas.mail-native-history-foundation-command-ledger/v1', 'purpose': PURPOSE,
        'run_id': plan.run_id, 'plan_sha256': plan.sha256, 'phases': [
            {'phase': name, 'commands': [plan.private_ref(Path(x['path'])) for x in commands]}
            for name, commands in [('dms', dms_previous['commands']), ('postgres-roundcube', previous['commands']), ('historical-certificates', job.commands)]]}
    put(plan.private / 'foundation-ledger.json', ledger)
    observed_mounts = dms_previous['data']['dms']['mounts']
    targets = {'/input', '/native-history', '/native-history/' + plan.fixture.name}
    mounts = [x for x in observed_mounts if x['target'] in targets]
    require(len(mounts) == 3 and {x['target'] for x in mounts} == targets, 'all actual original input and readonly aliases required')
    proof = {'schema': 'anas.mail-native-history-foundation-proof/v1', 'purpose': PURPOSE, 'run_id': plan.run_id,
        'plan_sha256': plan.sha256, 'database': previous['data']['database'],
        'containers': {role: previous['data'][role]['container'] for role in ['dms', 'postgres', 'roundcube']},
        'mounts': mounts, 'fresh_inventory_ref': previous['data']['fresh_inventory_ref'],
        'command_ledger_ref': plan.private_ref(plan.private / 'foundation-ledger.json'), 'files': files}
    put(plan.private / 'foundation-proof.json', proof)
    return {'foundation_proof': plan.private_ref(plan.private / 'foundation-proof.json'), 'source_ids_unchanged': True,
            'old37_or_migration_or_native_not_executed': True}



def main():
    entry_monotonic = time.monotonic()
    os.umask(0o077)
    parser = argparse.ArgumentParser(description=__doc__); parser.add_argument('--plan', type=Path, required=True)
    parser.add_argument('--phase', choices=['dms', 'postgres-roundcube', 'historical-certificates'], required=True)
    args = parser.parse_args()
    require(FINAL_INPUTS_FROZEN is True and sys.platform == 'linux', 'unfrozen or non-Linux foundation refused')
    plan = Plan(args.plan); job = Phase(plan, args.phase, entry_monotonic)
    try:
        result = {'dms': dms, 'postgres-roundcube': postgres_roundcube, 'historical-certificates': historical_certificates}[args.phase](plan, job)
        job.finish('HELD', result)
    except BaseException as exc:
        status = 'UNKNOWN' if isinstance(exc, Unknown) or (job.started_child is not None and job.started_child.poll() is None) else 'INCOMPLETE' if isinstance(exc, Incomplete) else 'FAIL'
        job.finish(status, error_type=type(exc).__name__)
        raise SystemExit(2 if status == 'UNKNOWN' else 1)

if __name__ == '__main__': main()
