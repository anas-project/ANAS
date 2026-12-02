#!/usr/bin/env python3
# TEST_CASES: MAILMOD-T-086 MAILMOD-T-087
"""Production Mail restore-fence probes in one explicitly owned Linux guest.

The runtime owner runs Core backup/restore and owns the VM. This helper only
acquires ordinary API credentials, reads exact matching persistent rows, probes
real TLS/protocol interfaces, and (only in restart-fence) restarts the two exact
existing PG/Mail containers. It never edits a token, TTL, clock, or product file.

capture waits for a mail-restore-replay.mjs private artifact on stdin after its
resource guard is ready. renew-handoff is useful after the owner has stopped a
slow DMS before a real cold backup. Every phase writes a new evidence directory.
metadata_queries(state) is also importable by the owner's isolated cold-PG
diagnostic clone; its queries contain private match hashes and MUST NOT be
printed or copied into public summaries.
"""
import argparse
import base64
import concurrent.futures
import datetime as dt
import hashlib
import http.client
import ipaddress
import json
import os
from pathlib import Path
import re
import select
import socket
import ssl
import stat
import subprocess
import sys
import time
import urllib.parse


class GateError(RuntimeError):
    pass


def require(condition, label):
    if not condition:
        raise GateError(label)


def digest(path):
    h = hashlib.sha256()
    with Path(path).open('rb') as source:
        for block in iter(lambda: source.read(1024 * 1024), b''):
            h.update(block)
    return h.hexdigest()


def private_json(path, value):
    with Path(path).open('x', encoding='utf-8') as target:
        os.fchmod(target.fileno(), 0o600)
        json.dump(value, target, separators=(',', ':'))


def no_symlinks(path):
    path = Path(path)
    require(path.is_absolute(), 'absolute fixture paths required')
    for part in [path, *path.parents]:
        require(not part.is_symlink(), 'fixture path contains a symlink')


def read_private(path):
    path = Path(path)
    no_symlinks(path)
    require(path.is_file() and path.stat().st_size < 1024 * 1024,
            'bounded private JSON file required')
    require(stat.S_IMODE(path.stat().st_mode) == 0o600 and
            stat.S_IMODE(path.parent.stat().st_mode) == 0o700,
            'private JSON permissions differ')
    return json.loads(path.read_text())


def moment(value):
    result = dt.datetime.fromisoformat(value.replace('Z', '+00:00'))
    require(result.tzinfo is not None, 'server timestamp lacks a timezone')
    return result


def hash_value(value):
    require(isinstance(value, str) and 0 < len(value) < 512 and
            not any(c in value for c in '\r\n\x00'), 'invalid private credential shape')
    return hashlib.sha256(value.encode()).hexdigest()


def uuid(value):
    require(isinstance(value, str) and re.fullmatch(r'[a-f0-9-]{36}', value),
            'invalid private identifier shape')
    return value


def browser_cookie(browser, kind, name):
    host = urllib.parse.urlsplit(browser['origins'][kind]).hostname
    cookies = [entry for entry in browser['cookies'] if
               entry['domain'] == host and entry['name'] == name]
    require(len(cookies) == 1, 'one exact private browser cookie required')
    return cookies[0]['value']


def validate_browser(browser, provider):
    require(browser.get('schema') == 'anas.mail-restore-private/v1' and
            browser.get('provider') == provider, 'actual browser artifact differs')
    for kind, label in {'mail': 'mail', 'webmail': 'webmail', 'portal': 'portal', 'iam': 'auth'}.items():
        require(browser['origins'][kind] == 'https://' + label + '.nan.hlong.wang:10000',
                'browser origin differs from authorized fixture')
    require(isinstance(browser['cookies'], list) and 2 <= len(browser['cookies']) <= 8,
            'private browser cookie collection invalid')
    for cookie in browser['cookies']:
        require(cookie.get('domain') in ['mail.nan.hlong.wang', 'webmail.nan.hlong.wang'] and
                cookie.get('secure') is True and cookie.get('httpOnly') is True and
                cookie.get('path') == '/', 'only original secure Mail/RC cookies permitted')
        hash_value(cookie['value'])
    browser_cookie(browser, 'mail', '__Host-anas-mail-session')
    browser_cookie(browser, 'webmail', '__Host-anas-webmail')
    uuid(browser['mailbox_id'])
    challenge = browser.get('challenge')
    require(isinstance(challenge, dict) and
            set(challenge) == {'mailbox_id', 'browser_state', 'issued_at', 'signature'} and
            challenge['mailbox_id'] == browser['mailbox_id'] and
            re.fullmatch(r'[A-Za-z0-9_-]{43}', challenge['browser_state']) and
            re.fullmatch(r'[0-9]{10}', challenge['issued_at']) and
            re.fullmatch(r'[a-f0-9]{64}', challenge['signature']),
            'production Roundcube challenge required')


def metadata_queries(state):
    """Private read-only queries; no raw cookie/token or match hash is output."""
    browser, credential, handoff = state['browser'], state['credential'], state['handoff']
    go_hash = hash_value(browser_cookie(browser, 'mail', '__Host-anas-mail-session'))
    rc_hash = hash_value(browser_cookie(browser, 'webmail', '__Host-anas-webmail'))
    access_hash, smtp_hash, refresh_hash = (hash_value(credential[key]) for key in
                                           ['access_token', 'smtp_token', 'refresh_token'])
    handoff_hash, browser_hash = hash_value(handoff['code']), hash_value(handoff['browser_state'])
    session_id, mailbox_id = uuid(credential['session_id']), uuid(credential['mailbox_id'])
    require(handoff['session_id'] == session_id and handoff['mailbox_id'] == mailbox_id,
            'credential and handoff parent bindings differ')
    mail = f"""BEGIN READ ONLY;
SELECT json_build_object(
 'pg_now',clock_timestamp(),'pg_epoch',pg_postmaster_start_time(),
 'recorded_pg_epoch',(SELECT postgres_started_at FROM mail.runtime_start WHERE singleton),
 'session',(SELECT row_to_json(q) FROM (SELECT id,owner_anchor,created_at,expires_at,revoked_at
   FROM mail.web_session WHERE token_hash=decode('{go_hash}','hex') AND id='{session_id}') q),
 'credential',(SELECT row_to_json(q) FROM (SELECT c.id,c.session_id,c.mailbox_id,c.authorization_epoch,
   c.created_at,c.expires_at,c.refresh_expires_at,c.revoked_at,c.rotated_at,s.revoked_at AS session_revoked_at
   FROM mail.protocol_credential c JOIN mail.web_session s ON s.id=c.session_id
   WHERE c.access_hash=decode('{access_hash}','hex') AND c.smtp_hash=decode('{smtp_hash}','hex')
   AND c.refresh_hash=decode('{refresh_hash}','hex') AND c.session_id='{session_id}'
   AND c.mailbox_id='{mailbox_id}') q),
 'handoff',(SELECT row_to_json(q) FROM (SELECT session_id,mailbox_id,authorization_epoch,created_at,expires_at
   FROM mail.webmail_handoff WHERE code_hash=decode('{handoff_hash}','hex')
   AND browser_hash=decode('{browser_hash}','hex') AND session_id='{session_id}'
   AND mailbox_id='{mailbox_id}') q),
 'mailbox',(SELECT row_to_json(q) FROM (SELECT m.id,m.owner_anchor,m.state,m.authorization_epoch,
   x.revision,x.applied_revision,x.fingerprint FROM mail.mailbox m
   LEFT JOIN mail.mailbox_projection x ON x.mailbox_id=m.id WHERE m.id='{mailbox_id}') q));
ROLLBACK;
"""
    roundcube = f"""BEGIN READ ONLY;
SELECT json_build_object('pg_now',clock_timestamp(),
 'session',(SELECT row_to_json(q) FROM (SELECT expires_at
 FROM public.session WHERE encode(sha256(convert_to(sess_id,'UTF8')),'hex')='{rc_hash}') q));
ROLLBACK;
"""
    return {'mail': mail, 'roundcube': roundcube}


PHP_RPC = r'''
$in=json_decode(stream_get_contents(STDIN),true,16,JSON_THROW_ON_ERROR);
$paths=['redeem'=>'/internal/webmail/redeem','session'=>'/internal/webmail/session','refresh'=>'/internal/webmail/refresh'];
if(!isset($paths[$in['operation']])||!is_array($in['fields']))throw new RuntimeException('invalid operation');
$wanted=$in['operation']==='redeem'?['browser_state','code','mailbox_id','session_id']:['refresh_token'];
$keys=array_keys($in['fields']);sort($keys);if($keys!==$wanted)throw new RuntimeException('invalid fields');
foreach($in['fields'] as $value){if(!is_string($value)||$value===''||strlen($value)>256||preg_match('/[\x00\r\n]/',$value))throw new RuntimeException('invalid value');}
$file='/run/anas/mail-webmail/config.json';$st=lstat($file);
if(!$st||is_link($file)||!is_file($file)||($st['mode']&0077)!==0||$st['size']>32768)throw new RuntimeException('private binding unavailable');
$b=json_decode(file_get_contents($file),true,16,JSON_THROW_ON_ERROR);
if($b['go_origin']!=='https://mail.nan.hlong.wang:10000'||$b['public_origin']!=='https://webmail.nan.hlong.wang:10000'||$b['internal_url']!=='https://mail.nan.hlong.wang:8443'||$b['dms_host']!=='mailstore.nan.hlong.wang'||!preg_match('/^[a-f0-9]{64}$/D',$b['service_token'])||!str_starts_with($b['ca_file'],'/certs/'))throw new RuntimeException('binding differs');
$curl=curl_init($b['internal_url'].$paths[$in['operation']]);$body='';
curl_setopt_array($curl,[CURLOPT_POST=>true,CURLOPT_POSTFIELDS=>http_build_query($in['fields'],'','&',PHP_QUERY_RFC3986),
CURLOPT_HTTPHEADER=>['Authorization: Bearer '.$b['service_token'],'Accept: application/json'],CURLOPT_CONNECTTIMEOUT=>2,CURLOPT_TIMEOUT=>8,
CURLOPT_FOLLOWLOCATION=>false,CURLOPT_PROTOCOLS=>CURLPROTO_HTTPS,CURLOPT_SSL_VERIFYPEER=>true,CURLOPT_SSL_VERIFYHOST=>2,CURLOPT_CAINFO=>$b['ca_file'],
CURLOPT_WRITEFUNCTION=>function($c,$chunk)use(&$body){if(strlen($body)+strlen($chunk)>32768)return 0;$body.=$chunk;return strlen($chunk);}]);
$ok=curl_exec($curl);$status=curl_getinfo($curl,CURLINFO_HTTP_CODE);curl_close($curl);
if($ok===false)throw new RuntimeException('verified internal request failed');
echo json_encode(['status'=>$status,'body'=>json_decode($body,true,32,JSON_THROW_ON_ERROR),
'ca_file'=>$b['ca_file'],'dms_host'=>$b['dms_host']],JSON_THROW_ON_ERROR);
'''


PHP_SESSION_AUTHORIZATION = r'''
$in=json_decode(stream_get_contents(STDIN),true,8,JSON_THROW_ON_ERROR);
if(!is_string($in['vars']??null)||strlen($in['vars'])>1048576||session_status()!==PHP_SESSION_NONE)throw new RuntimeException('invalid read-only session input');
$raw=base64_decode($in['vars'],true);
if($raw===false)throw new RuntimeException('invalid stored session encoding');
// This exact production class has a public static decoder. Loading the class
// does not instantiate a storage driver or start a PHP session.
require '/var/www/html/program/lib/Roundcube/rcube_session.php';
$values=rcube_session::unserialize($raw);
if(!is_array($values)||session_status()!==PHP_SESSION_NONE)throw new RuntimeException('read-only production decoder failed');
$keys=array_keys($values);sort($keys);
foreach($keys as $key)if(!is_string($key)||!preg_match('/^[A-Za-z0-9_.-]{1,128}$/D',$key))throw new RuntimeException('unexpected session key');
$out=['production_decoder'=>'rcube_session::unserialize','session_writes_enabled'=>false,'keys'=>$keys];
foreach(['user_id','username','anas_mail','anas_handoff'] as $key)$out['has_'.$key]=!empty($values[$key]);
echo json_encode($out,JSON_THROW_ON_ERROR);
'''


NATIVE_PROBE = r'''
import concurrent.futures,imaplib,json,re,smtplib,ssl,sys,time
j=json.load(sys.stdin);c=j['credential']
assert j['host']=='mailstore.nan.hlong.wang' and j['ca_file'].startswith('/certs/')
assert re.fullmatch(r'mbx_[a-f0-9]{32}@mailboxes\.anas\.invalid',c['username'])
assert re.fullmatch(r'sub_[a-f0-9]{32}@mailboxes\.anas\.invalid',c['smtp_username'])
assert re.fullmatch(r'acc_[a-f0-9]{64}',c['access_token']) and re.fullmatch(r'smt_[a-f0-9]{64}',c['smtp_token'])
def imap():
 context=ssl.create_default_context(cafile=j['ca_file']); client=imaplib.IMAP4_SSL(j['host'],993,ssl_context=context,timeout=5)
 result={'tls_verified':True,'connected':True,'authenticated':False,'inbox_selected':False,'denial':None}
 try:
  payload=('user='+c['username']+'\x01auth=Bearer '+c['access_token']+'\x01\x01').encode()
  try:
   kind,_=client.authenticate('XOAUTH2',lambda challenge:payload if not challenge else b'')
   result['authenticated']=kind=='OK'
   if result['authenticated']:result['inbox_selected']=client.select('INBOX',readonly=True)[0]=='OK'
  except imaplib.IMAP4.error as error:
   text=str(error).upper()
   result['denial']='authentication-failed' if 'AUTHENTICATIONFAILED' in text or 'AUTHENTICATION FAILED' in text else 'other-imap-denial'
 finally:
  result['completed_monotonic_ns']=time.monotonic_ns()
  try:client.logout()
  except Exception:pass
 return result
def smtp():
 context=ssl.create_default_context(cafile=j['ca_file']); client=smtplib.SMTP(j['host'],587,timeout=5)
 client.ehlo();client.starttls(context=context);client.ehlo()
 result={'tls_verified':True,'connected':True,'authenticated':False,'denial':None}
 try:
  try:
   code,_=client.auth('XOAUTH2',lambda challenge=None:('user='+c['smtp_username']+'\x01auth=Bearer '+c['smtp_token']+'\x01\x01') if challenge is None else '',initial_response_ok=True)
   result['authenticated']=code==235
  except smtplib.SMTPAuthenticationError as error:
   result['denial']='authentication-failed' if error.smtp_code==535 else 'other-smtp-denial'
 finally:
  result['completed_monotonic_ns']=time.monotonic_ns()
  try:client.quit()
  except Exception:pass
 return result
with concurrent.futures.ThreadPoolExecutor(max_workers=2) as pool:
 a=pool.submit(imap);b=pool.submit(smtp);out={'imap':a.result(),'smtp':b.result(),'actual_message_sent':False}
print(json.dumps(out))
'''


class Fixture:
    def __init__(self, config, output):
        self.config, self.output = config, Path(output)
        require(config.get('schema') == 'anas.mail-restore-fixture/v1', 'fixture schema differs')
        require(sys.platform == 'linux' and os.geteuid() == 0, 'root inside owned Linux guest required')
        require(Path('/sys/firmware/qemu_fw_cfg').exists() and
                Path('/var/lib/cloud/data/instance-id').read_text().strip() == config['vm_id'],
                'exact QEMU guest required')
        self.scope, self.workspace = Path(config['scope']), Path(config['workspace'])
        self.prefix, self.docker = config['prefix'], Path(config['docker'])
        require(re.fullmatch(r'[a-z][a-z0-9_]{5,47}_', self.prefix), 'exact test prefix required')
        require(config['provider'] in ['casdoor', 'llng'] and config['domain'] == 'nan.hlong.wang',
                'authorized fixture identity differs')
        for item in [self.scope, self.workspace, self.docker, config['core'], config['docker_root'], self.output]:
            no_symlinks(item)
        require(self.workspace.is_relative_to(self.scope) and self.output.is_relative_to(self.scope),
                'all test writes must remain in owned guest scope')
        require(self.workspace.is_dir() and not self.output.exists(), 'existing workspace and unused evidence path required')
        self.output.mkdir(parents=True, mode=0o700)
        self.private = self.output / 'private'; self.private.mkdir(mode=0o700)
        endpoint = config['docker_host']
        require(endpoint.startswith('unix:///run/anas-mail-test-') and
                Path(endpoint[7:]).is_socket(), 'dedicated exact Unix Docker endpoint required')
        require(digest(self.docker) == config['docker_sha256'] and digest(config['core']) == config['core_sha256'],
                'frozen tool identity differs')
        require(re.fullmatch(r'[a-f0-9]{64}', config['mail_sha256']), 'frozen Mail identity required')
        for key in ['mail_db', 'roundcube_db']:
            require(re.fullmatch(r'[a-z][a-z0-9_]{0,62}', config[key]), 'exact database name required')
        require(ipaddress.ip_address(config['entry_ip']).is_private or
                ipaddress.ip_address(config['entry_ip']).is_loopback, 'fixture entry IP must be private')
        self.env = {key: value for key, value in os.environ.items() if
                    not key.startswith(('ANAS_', 'MAIL_', 'DOCKER_')) and
                    key.lower() not in ('http_proxy', 'https_proxy', 'all_proxy')}
        self.env.update(DOCKER_HOST=endpoint, DOCKER_CONFIG=str(self.scope / 'r037-docker-client'),
                        PATH=str(self.docker.parent) + ':/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin')
        require(self.command(['info', '--format', '{{.DockerRootDir}}']).decode().strip() == config['docker_root'],
                'Docker data root differs')
        self.boot_id = Path('/proc/sys/kernel/random/boot_id').read_text().strip()
        self.guard()

    def command(self, args, stdin=None, timeout=20):
        completed = subprocess.run([str(self.docker), *map(str, args)], env=self.env,
                                   input=stdin, capture_output=True, timeout=timeout, check=False)
        if completed.returncode != 0:
            # Failed command output may contain a private SQL match value.
            name = self.private / ('command-failure-' + str(time.monotonic_ns()) + '.json')
            private_json(name, {'returncode': completed.returncode,
                               'stdout': completed.stdout.decode(errors='replace')[:65536],
                               'stderr': completed.stderr.decode(errors='replace')[:65536]})
            raise GateError('private fixture command failed')
        return completed.stdout

    def inspect(self, suffix):
        require(re.fullmatch(r'[a-z0-9_]+', suffix), 'invalid exact container suffix')
        values = json.loads(self.command(['inspect', self.prefix + suffix]))
        require(len(values) == 1, 'one owned container required')
        value = values[0]
        require(value.get('Name') == '/' + self.prefix + suffix, 'exact owned container name differs')
        label = (value.get('Config', {}).get('Labels') or {}).get('com.docker.compose.project.working_dir', '')
        directory = Path(label)
        require(directory.is_absolute() and '..' not in directory.parts and
                directory.is_relative_to(self.workspace / '.anas' / 'deployments'),
                'container Compose directory is outside exact active workspace')
        no_symlinks(directory)
        return value

    def guard(self):
        names = self.command(['ps', '--format', '{{.Names}}']).decode().splitlines()
        require(names and all(name.startswith(self.prefix) for name in names),
                'selected test stack must be the only running stack in this daemon')
        require({'mail', 'postgres', 'mail_dms', 'mail_webmail'}.issubset(self.config['images']),
                'frozen production image set incomplete')
        for suffix, image in self.config['images'].items():
            require(re.fullmatch(r'sha256:[a-f0-9]{64}', image), 'exact immutable image ID required')
            require(self.inspect(suffix)['Image'] == image, 'production image differs')
        pg = self.inspect('postgres')
        require(any(mount.get('Type') == 'bind' and Path(mount['Source']).is_relative_to(self.workspace / 'data')
                    for mount in pg['Mounts']), 'PostgreSQL data does not belong to exact workspace')
        # The production image is FROM scratch. Read the unchanged deployed ELF
        # with Docker cp and hash on the owned guest, without injecting utilities.
        mail = self.inspect('mail')
        binary = self.private / ('actual-mail-' + str(time.monotonic_ns()) + '.elf')
        self.command(['cp', self.prefix + 'mail:/anas-mail', binary])
        require(binary.is_file() and not binary.is_symlink(), 'deployed Mail ELF copy absent')
        binary.chmod(0o600)
        require(digest(binary) == self.config['mail_sha256'], 'running Mail ELF differs')
        current = self.inspect('mail')
        require(current['Id'] == mail['Id'] and current['Image'] == mail['Image'],
                'Mail container changed while reading the deployed ELF')

    def healthy_dependencies(self):
        expected = self.config['dependency_suffixes']
        require({'mail_dms', 'mail_webmail', 'samba_dc', self.config['provider']}.issubset(expected),
                'real protocol, directory, and IAM health gates required')
        require(not {'mail', 'postgres'}.intersection(expected),
                'restart targets are separate from unchanged dependencies')
        output = {}
        for suffix in expected:
            item = self.inspect(suffix)
            require(item['State'].get('Running') is True and
                    item['State'].get('Health', {}).get('Status') == 'healthy',
                    'a real dependency is unhealthy')
            output[suffix] = {'id': item['Id'], 'started_at': item['State']['StartedAt'], 'healthy': True}
        return output

    def sql(self, database, query):
        require(database in [self.config['mail_db'], self.config['roundcube_db']], 'database outside exact scope')
        raw = self.command(['exec', '-i', self.prefix + 'postgres', '/bin/sh', '-c',
                            'PGPASSWORD="$POSTGRES_PASSWORD" exec psql -X -qAt -w -v ON_ERROR_STOP=1 '
                            '-h 127.0.0.1 -U "$POSTGRES_USER" -d "$1"', 'private-r037-read', database],
                           stdin=query.encode(), timeout=8)
        return json.loads(raw)

    def metadata(self, state):
        queries = metadata_queries(state)
        started = time.monotonic_ns()
        wall_before = dt.datetime.now(dt.timezone.utc)
        mail = self.sql(self.config['mail_db'], queries['mail'])
        rc = self.sql(self.config['roundcube_db'], queries['roundcube'])
        wall_after = dt.datetime.now(dt.timezone.utc)
        require(wall_before - dt.timedelta(seconds=1) <= moment(mail['pg_now']) <= wall_after + dt.timedelta(seconds=1),
                'actual PG and owned guest clock mapping differs')
        return {'mail': mail, 'roundcube': rc, 'request_started_monotonic_ns': started,
                'reply_received_monotonic_ns': time.monotonic_ns(), 'boot_id': self.boot_id,
                'guest_wall_before': wall_before.isoformat(), 'guest_wall_after': wall_after.isoformat()}

    def rpc(self, operation, fields):
        raw = self.command(['exec', '-i', '--user', '33:33', self.prefix + 'mail_webmail', 'php', '-r', PHP_RPC],
                           stdin=json.dumps({'operation': operation, 'fields': fields}).encode(), timeout=12)
        result = json.loads(raw)
        result['completed_monotonic_ns'] = time.monotonic_ns()
        return result

    def roundcube_authorization(self, state):
        """Read the exact old Cookie row; return only authorization booleans.

        Expired Roundcube sessions can be replaced by anonymous data under the
        same Cookie ID. A renewed SQL expiry alone cannot prove authorization.
        The actual deployed Roundcube static decoder is used without creating
        a session or registering a writable store.
        """
        rc_hash = hash_value(browser_cookie(state['browser'], 'webmail', '__Host-anas-webmail'))
        value = self.sql(self.config['roundcube_db'], f"""BEGIN READ ONLY;
SELECT json_build_object('pg_now',clock_timestamp(),
 'session',(SELECT json_build_object('expires_at',expires_at,'vars',vars)
 FROM public.session WHERE encode(sha256(convert_to(sess_id,'UTF8')),'hex')='{rc_hash}'));
ROLLBACK;""")
        row = value['session']
        if row is None:
            return {'row_present': False, 'authorization_absent': True}
        decoded = json.loads(self.command(['exec', '-i', self.prefix + 'mail_webmail', 'php', '-r',
                                          PHP_SESSION_AUTHORIZATION],
                                         stdin=json.dumps({'vars': row['vars']}).encode(), timeout=8))
        require(decoded.get('production_decoder') == 'rcube_session::unserialize' and
                decoded.get('session_writes_enabled') is False and
                all(type(decoded.get('has_' + key)) is bool for key in
                    ['user_id', 'username', 'anas_mail', 'anas_handoff']),
                'actual Roundcube authorization decoder did not return a bounded observation')
        return {'row_present': True, 'expires_at': row['expires_at'], 'pg_now': value['pg_now'],
                'authorization_absent': not any(decoded['has_' + key] for key in
                                               ['user_id', 'username', 'anas_mail', 'anas_handoff']),
                **decoded}

    def native(self, credential, transport):
        data = {'host': transport['dms_host'], 'ca_file': transport['ca_file'],
                'credential': {key: credential[key] for key in ['username', 'smtp_username', 'access_token', 'smtp_token']}}
        return json.loads(self.command(['exec', '-i', '--user', '65532:65532', self.prefix + 'mail_dms',
                                        'python3', '-c', NATIVE_PROBE], stdin=json.dumps(data).encode(), timeout=16))

    def public(self, browser, kind, pathname, fields=None):
        origin = urllib.parse.urlsplit(browser['origins'][kind])
        context = ssl.create_default_context(cadata=browser['ca_pem'])
        raw = socket.create_connection((self.config['entry_ip'], origin.port), timeout=5)
        tls_socket = context.wrap_socket(raw, server_hostname=origin.hostname)
        expected = ssl.PEM_cert_to_DER_cert(browser['leaf_pem'])
        require(tls_socket.getpeercert(binary_form=True) == expected, 'fixture TLS leaf changed')
        connection = http.client.HTTPSConnection(origin.hostname, origin.port, timeout=5, context=context)
        connection.sock = tls_socket
        cookies = [entry['name'] + '=' + entry['value'] for entry in browser['cookies'] if entry['domain'] == origin.hostname]
        headers = {'Host': origin.netloc, 'Cookie': '; '.join(cookies), 'Cache-Control': 'no-store'}
        payload = None
        if fields is not None:
            headers.update(Origin=browser['origins'][kind], **{'Content-Type': 'application/x-www-form-urlencoded'})
            payload = urllib.parse.urlencode(fields)
        try:
            connection.request('POST' if fields is not None else 'GET', pathname, body=payload, headers=headers)
            response = connection.getresponse(); body = response.read(1024 * 1024)
            result = {'status': response.status, 'location': response.getheader('Location'),
                      'body': body.decode(errors='replace'), 'completed_monotonic_ns': time.monotonic_ns()}
            if 'application/json' in (response.getheader('Content-Type') or ''):
                result['body'] = json.loads(body)
            return result
        finally:
            connection.close()

    def issue_handoff(self, browser):
        response = self.public(browser, 'mail', '/api/webmail/handoff', browser['challenge'])
        require(response['status'] == 200 and isinstance(response['body'], dict),
                'production handoff issuance failed')
        handoff = response['body']
        require(handoff['mailbox_id'] == browser['mailbox_id'] and
                re.fullmatch(r'handoff_[a-f0-9]{64}', handoff['code']), 'actual handoff binding differs')
        return {key: handoff[key] for key in ['code', 'session_id', 'mailbox_id', 'expires_at']} | {
            'browser_state': browser['challenge']['browser_state']}


def assert_live_metadata(state, observed):
    mail, rc = observed['mail'], observed['roundcube']
    session, credential, handoff = mail['session'], mail['credential'], mail['handoff']
    require(session and credential and handoff and rc['session'], 'exact source persistent rows are absent')
    require(moment(mail['pg_epoch']) == moment(mail['recorded_pg_epoch']), 'source runtime epoch not stable')
    require(session['revoked_at'] is None and credential['revoked_at'] is None and
            credential['session_revoked_at'] is None and credential['rotated_at'] is None,
            'source credential is already revoked or rotated')
    require(session['id'] == state['credential']['session_id'] and
            credential['mailbox_id'] == state['browser']['mailbox_id'], 'source parent identifiers differ')
    now = moment(mail['pg_now'])
    for value in [session['expires_at'], credential['expires_at'], credential['refresh_expires_at'], handoff['expires_at']]:
        require(moment(value) > now, 'source credential expired before capture')
    require(moment(rc['session']['expires_at']) > moment(rc['pg_now']), 'source Roundcube session expired')
    require(0 < (moment(handoff['expires_at']) - moment(handoff['created_at'])).total_seconds() <= 30 and
            0 < (moment(credential['expires_at']) - moment(credential['created_at'])).total_seconds() <= 90 and
            0 < (moment(credential['refresh_expires_at']) - moment(credential['created_at'])).total_seconds() <= 900,
            'production fixed credential lifetime differs')
    require(mail['mailbox']['state'] == 'active' and
            mail['mailbox']['revision'] == mail['mailbox']['applied_revision'], 'source mailbox projection not applied')


def capture(fixture, browser):
    validate_browser(browser, fixture.config['provider'])
    dependencies = fixture.healthy_dependencies()
    require(fixture.public(browser, 'mail', '/api/me')['status'] == 200, 'actual old Go cookie is not valid')
    handoff = fixture.issue_handoff(browser)
    redeemed = fixture.rpc('redeem', {key: handoff[key] for key in ['code', 'session_id', 'mailbox_id', 'browser_state']})
    require(redeemed['status'] == 200, 'ordinary service handoff redemption failed')
    credential = redeemed['body']
    for key, prefix in [('access_token', 'acc_'), ('smtp_token', 'smt_'), ('refresh_token', 'ref_')]:
        require(re.fullmatch(prefix + r'[a-f0-9]{64}', credential[key]), 'production credential shape differs')
    require(credential['session_id'] == handoff['session_id'] and credential['mailbox_id'] == browser['mailbox_id'],
            'actual protocol credentials differ from selected handoff')
    transport = {key: redeemed[key] for key in ['ca_file', 'dms_host']}
    active = fixture.rpc('session', {'refresh_token': credential['refresh_token']})
    require(active['status'] == 200 and active['body'].get('active') is True and
            active['body']['session_id'] == credential['session_id'], 'real refresh session positive control failed')
    native = fixture.native(credential, transport)
    require(native['imap']['authenticated'] and native['imap']['inbox_selected'] and native['smtp']['authenticated'],
            'actual source IMAP/SMTP credential positive controls failed')
    # Issue last, after controls. This separate code has never been redeemed.
    unused = fixture.issue_handoff(browser)
    state = {'schema': 'anas.mail-restore-state/v1', 'provider': fixture.config['provider'],
             'browser': browser, 'credential': credential, 'handoff': unused, 'transport': transport,
             'source_workspace': str(fixture.workspace), 'source_prefix': fixture.prefix,
             'mail_sha256': fixture.config['mail_sha256'], 'core_sha256': fixture.config['core_sha256'],
             'dependencies': dependencies, 'native_source_control': native}
    state['before'] = fixture.metadata(state); assert_live_metadata(state, state['before'])
    return state


def fence_assessment(state, observed, require_unexpired):
    """Separate persistent revocation from expiry; never upgrade an expired probe."""
    before, after = state['before']['mail'], observed['mail']
    old, current = before['session'], after['session']
    credential = after['credential']
    require(old and current and current['id'] == old['id'] and current['created_at'] == old['created_at'],
            'same persisted old Go session was not restored')
    require(current['revoked_at'] is not None and
            moment(after['pg_epoch']) != moment(before['pg_epoch']) and
            moment(after['recorded_pg_epoch']) == moment(after['pg_epoch']) and
            moment(current['revoked_at']) >= moment(after['pg_epoch']), 'production PG-epoch fence was not observed')
    require(credential and credential['id'] == before['credential']['id'] and
            (credential['revoked_at'] is not None or credential['session_revoked_at'] is not None),
            'same actual protocol grant did not lose its parent authorization')
    require(after['handoff'] is None, 'actual unused handoff row survived the production fence')
    require(after['mailbox'] == before['mailbox'], 'mailbox authorization or projection changed independently')
    require(state['before']['boot_id'] == observed['boot_id'], 'guest reboot invalidates monotonic comparison')
    elapsed = (observed['request_started_monotonic_ns'] - state['before']['reply_received_monotonic_ns']) / 1e9
    actual_elapsed = (moment(after['pg_now']) - moment(before['pg_now'])).total_seconds()
    require(elapsed >= 0 and actual_elapsed >= elapsed - 1 and actual_elapsed < elapsed + 15,
            'server clock and guest monotonic elapsed are inconsistent')
    expiry = {'go': before['session']['expires_at'], 'access': before['credential']['expires_at'],
              'smtp': before['credential']['expires_at'], 'refresh': before['credential']['refresh_expires_at'],
              'handoff': before['handoff']['expires_at'], 'roundcube': state['before']['roundcube']['session']['expires_at']}
    remaining = {key: (moment(value) - moment(after['pg_now'] if key != 'roundcube' else observed['roundcube']['pg_now'])).total_seconds()
                 for key, value in expiry.items()}
    if require_unexpired:
        require(all(value > 0 for value in remaining.values()), 'a credential naturally expired before all replay observations completed')
    return {'same_original_Go_and_protocol_rows_preserved': True, 'new_PG_epoch_fence_observed': True,
            'old_session_explicitly_revoked': True, 'unused_handoff_deleted': True,
            'old_protocol_parent_authorization_revoked': True, 'mailbox_projection_unchanged': True,
            'old_Roundcube_row_absent_after_replay': observed['roundcube']['session'] is None,
            'remaining_seconds_after_all_probes': remaining,
            'all_credentials_still_unexpired': all(value > 0 for value in remaining.values())}


def cold_assessment(state, cold, captured_at):
    """Assess actual cold-clone SQL against the owner's recorded capture instant.

    captured_at must be the real immutable source data snapshot's capture time
    (for example Btrfs subvolume creation time), not backup transfer completion
    or a timestamp supplied merely to make a short-lived ticket appear valid.
    The owner separately proves source snapshot -> backup -> empty target bytes.
    """
    before, saved = state['before']['mail'], cold['mail']
    capture_time = moment(captured_at)
    require(moment(before['pg_now']) <= capture_time, 'cold capture predates actual credential observation')
    require(moment(saved['recorded_pg_epoch']) == moment(before['recorded_pg_epoch']),
            'cold image contains a later startup fence')
    for field in ['session', 'credential', 'handoff', 'mailbox']:
        require(saved[field] == before[field], 'cold persistent credential or mailbox row differs')
    require(cold['roundcube']['session'] == state['before']['roundcube']['session'],
            'cold Roundcube session row differs')
    expiry = {'go': saved['session']['expires_at'], 'access': saved['credential']['expires_at'],
              'smtp': saved['credential']['expires_at'], 'refresh': saved['credential']['refresh_expires_at'],
              'handoff': saved['handoff']['expires_at'], 'roundcube': cold['roundcube']['session']['expires_at']}
    remaining = {key: (moment(value) - capture_time).total_seconds() for key, value in expiry.items()}
    require(all(value > 0 for value in remaining.values()), 'an old credential was not valid at actual cold capture')
    return {'same_original_cold_rows': True, 'unused_handoff_persisted_in_cold_capture': True,
            'source_startup_epoch_retained_before_target_Migrate': True,
            'all_credentials_valid_at_cold_capture': True, 'capture_instant': captured_at,
            'remaining_seconds_at_capture': remaining,
            'boundary': 'cold row and lifetime proof; actual Core backup/empty-restore byte chain and post-restore API probes are separate required evidence'}


def roundcube_denial(response, browser, authorization, require_unexpired):
    """A fixed unauthenticated redirect is not an unexpired fence proof.

    This classifies only an already-observed real HTTP reply and a read-only
    production-decoder observation. The caller must separately prove the
    restored persistent Go/protocol fence, all other rejections, and health.
    """
    require(authorization.get('authorization_absent') is True,
            'old Roundcube Cookie row still contains authorization')
    if authorization.get('row_present'):
        require(authorization.get('production_decoder') == 'rcube_session::unserialize' and
                authorization.get('session_writes_enabled') is False and
                all(authorization.get('has_' + key) is False for key in
                    ['user_id', 'username', 'anas_mail', 'anas_handoff']),
                'Roundcube row was not confirmed anonymous by its production decoder')
    if response['status'] == 401:
        return {'status': 401, 'mode': 'explicit-authorization-denial'}
    require(not require_unexpired, 'unexpired narrow fence proof requires explicit Roundcube 401')
    require(response['status'] in [302, 303] and
            response.get('location') in [browser['origins']['mail'] + '/', browser['origins']['mail'] + '/login'] and
            isinstance(response.get('body'), str) and response['body'].strip() == '',
            'Roundcube did not return its fixed empty unauthenticated redirect')
    return {'status': response['status'], 'mode': 'fixed-Go-redirect-with-no-Roundcube-authorization',
            'expiry_alone_is_not_counted_as_revocation': True}


def replay(fixture, state, require_unexpired=False, dependencies_before=None):
    browser, credential, handoff = state['browser'], state['credential'], state['handoff']
    # A syntactically valid impossible token distinguishes authenticated lookup
    # denial from a broken internal service credential or TLS dependency failure.
    gate = fixture.rpc('session', {'refresh_token': 'ref_' + '0' * 64})
    require(gate['status'] == 401 and gate['body'] == {'error': 'credential-denied'},
            'actual internal service authentication gate did not pass')
    queries = {
        'go': lambda: fixture.public(browser, 'mail', '/api/me'),
        'roundcube': lambda: fixture.public(browser, 'webmail', '/?_task=mail'),
        'session': lambda: fixture.rpc('session', {'refresh_token': credential['refresh_token']}),
        'refresh': lambda: fixture.rpc('refresh', {'refresh_token': credential['refresh_token']}),
        'handoff': lambda: fixture.rpc('redeem', {key: handoff[key] for key in ['code', 'session_id', 'mailbox_id', 'browser_state']}),
        'native': lambda: fixture.native(credential, state['transport'])}
    with concurrent.futures.ThreadPoolExecutor(max_workers=len(queries)) as pool:
        pending = {key: pool.submit(call) for key, call in queries.items()}
        responses = {key: future.result() for key, future in pending.items()}
    private_json(fixture.private / 'replay-responses.json', responses)
    require(responses['go']['status'] == 401, 'old Go cookie still authorizes a protected request')
    for key in ['session', 'refresh']:
        require(responses[key]['status'] == 401 and responses[key]['body'] == {'error': 'credential-denied'},
                'old refresh credential was not explicitly denied')
    require(responses['handoff']['status'] == 401 and responses['handoff']['body'] == {'error': 'handoff-denied'},
            'old unused handoff was not explicitly denied')
    native = responses['native']
    for protocol in ['imap', 'smtp']:
        require(native[protocol]['tls_verified'] and native[protocol]['connected'] and
                not native[protocol]['authenticated'] and native[protocol]['denial'] == 'authentication-failed',
                'old native protocol credential was not explicitly rejected')
    roundcube_authorization = fixture.roundcube_authorization(state)
    private_json(fixture.private / 'roundcube-authorization.json', roundcube_authorization)
    observed = fixture.metadata(state)
    private_json(fixture.private / 'after-metadata.json', observed)
    assessment = fence_assessment(state, observed, require_unexpired)
    rc_denial = roundcube_denial(responses['roundcube'], browser, roundcube_authorization, require_unexpired)
    dependencies_after = fixture.healthy_dependencies()
    if dependencies_before is not None:
        require(dependencies_after == dependencies_before, 'an authorization dependency restarted during the narrow fence proof')
    fixture.guard()
    return assessment | {'authenticated_service_denial': True, 'go_status': 401, 'roundcube_status': rc_denial['status'],
                         'roundcube_denial': rc_denial, 'old_Roundcube_authorization_absent': True,
                         'roundcube_authorization_observation': roundcube_authorization,
                         'handoff_status': 401, 'refresh_status': 401, 'session_status': 401,
                         'native_IMAP_denied': True, 'native_SMTP_denied': True,
                         'real_dependencies_healthy': True, 'actual_message_sent': False}


def restart_fence(fixture, state):
    require(str(fixture.workspace) == state['source_workspace'] and fixture.prefix == state['source_prefix'],
            'restart fence must use the exact still-running source stack')
    require(fixture.config['mail_sha256'] == state['mail_sha256'], 'Mail fence implementation changed')
    dependencies = fixture.healthy_dependencies()
    live = fixture.metadata(state); assert_live_metadata(state, live)
    require((moment(live['mail']['handoff']['expires_at']) - moment(live['mail']['pg_now'])).total_seconds() > 20,
            'insufficient production handoff time remains for restart proof')
    old_pg, old_mail = fixture.inspect('postgres'), fixture.inspect('mail')
    started = time.monotonic_ns()
    fixture.command(['restart', '--time', '5', fixture.prefix + 'postgres'], timeout=12)
    deadline = time.monotonic() + 8
    while True:
        try:
            ready = fixture.sql(fixture.config['mail_db'], 'BEGIN READ ONLY; SELECT json_build_object(\'ok\',true); ROLLBACK;')
            if ready.get('ok') is True:
                break
        except (GateError, subprocess.TimeoutExpired):
            require(time.monotonic() < deadline, 'actual restarted PostgreSQL did not become ready')
            time.sleep(0.1)
    fixture.command(['restart', '--time', '5', fixture.prefix + 'mail'], timeout=12)
    deadline = time.monotonic() + 10
    while True:
        try:
            gate = fixture.rpc('session', {'refresh_token': 'ref_' + '0' * 64})
            if gate['status'] == 401 and gate['body'] == {'error': 'credential-denied'}:
                break
        except (GateError, subprocess.TimeoutExpired):
            pass
        require(time.monotonic() < deadline, 'actual Mail authorization endpoint did not initialize in time')
        time.sleep(0.1)
    result = replay(fixture, state, require_unexpired=True, dependencies_before=dependencies)
    new_pg, new_mail = fixture.inspect('postgres'), fixture.inspect('mail')
    require(old_pg['Id'] == new_pg['Id'] and old_mail['Id'] == new_mail['Id'] and
            old_pg['State']['StartedAt'] != new_pg['State']['StartedAt'] and
            old_mail['State']['StartedAt'] != new_mail['State']['StartedAt'],
            'exact real PG and Mail containers were not restarted')
    return result | {'seconds': (time.monotonic_ns() - started) / 1e9,
                     'boundary': 'actual PG restart then same production Mail Migrate fence; Core restore is a separate required evidence chain',
                     'same_production_ELF': True, 'TTL_or_clock_modified': False}


def main():
    os.umask(0o077)
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('phase', choices=['capture', 'renew-handoff', 'metadata', 'replay', 'restart-fence', 'export-queries'])
    parser.add_argument('--fixture', type=Path, required=True)
    parser.add_argument('--output', type=Path, required=True)
    parser.add_argument('--state', type=Path)
    parser.add_argument('--require-unexpired', action='store_true')
    args = parser.parse_args()
    config = read_private(args.fixture)
    result = {'schema': 'anas.mail-restore-replay/v1', 'test_case': 'MAILMOD-T-087', 'phase': args.phase,
              'success': False, 'credential_values_or_hashes_emitted': False,
              'script_sha256': digest(__file__), 'stage': 'owned resource guard'}
    fixture = None
    try:
        fixture = Fixture(config, args.output)
        result.update(provider=config['provider'], mail_sha256=config['mail_sha256'], core_sha256=config['core_sha256'])
        result['stage'] = args.phase
        if args.phase == 'capture':
            require(args.state is None, 'capture cannot reuse a previous private state')
            print(json.dumps({'ready_for_private_browser_stdin': True, 'phase': 'capture'}), flush=True)
            require(select.select([sys.stdin], [], [], 180)[0], 'bounded browser artifact wait expired')
            raw = sys.stdin.buffer.read(1024 * 1024 + 1)
            require(len(raw) <= 1024 * 1024, 'browser artifact exceeds bound')
            state = capture(fixture, json.loads(raw))
            private_json(fixture.private / 'state.json', state)
            result.update(actual_native_source_controls=True, actual_refresh_session_control=True,
                          production_unused_handoff_captured=True, production_fixed_TTL_verified=True)
        else:
            require(args.state is not None, 'private original state required')
            state = read_private(args.state)
            require(state.get('schema') == 'anas.mail-restore-state/v1' and
                    state.get('provider') == config['provider'], 'original private state differs')
            validate_browser(state['browser'], config['provider'])
            require(state['mail_sha256'] == config['mail_sha256'], 'production Mail implementation changed')
            if args.phase == 'renew-handoff':
                require(str(fixture.workspace) == state['source_workspace'], 'renewal must use original source')
                state['handoff'] = fixture.issue_handoff(state['browser'])
                state['before'] = fixture.metadata(state); assert_live_metadata(state, state['before'])
                private_json(fixture.private / 'state.json', state)
                result['new_unused_handoff_captured'] = True
            elif args.phase == 'metadata':
                metadata = fixture.metadata(state)
                private_json(fixture.private / 'metadata.json', metadata)
                result['actual_matching_rows_observed_privately'] = True
            elif args.phase == 'export-queries':
                private_json(fixture.private / 'cold-queries.json', metadata_queries(state))
                result['private_read_only_cold_queries_exported'] = True
            elif args.phase == 'replay':
                result.update(replay(fixture, state, args.require_unexpired))
            else:
                result.update(restart_fence(fixture, state))
        result['success'] = True
    except BaseException as error:
        # Never serialize exception messages, request values, process arguments,
        # raw database rows, or credential-derived digests to public output.
        result['failure'] = {'stage': result['stage'], 'type': type(error).__name__}
        if isinstance(error, GateError):
            result['failure']['reason'] = str(error)
    finally:
        if fixture is not None:
            private_json(fixture.output / 'result.json', result)
        print(json.dumps(result), flush=True)
    return 0 if result['success'] else 1


if __name__ == '__main__':
    raise SystemExit(main())
