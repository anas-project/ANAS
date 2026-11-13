#!/usr/bin/env python3
# TEST_CASES: MAILACCESS-T-030
"""Scan only isolated service logs and public evidence without emitting secrets."""
from pathlib import Path
import base64
import json
import os
import re
import subprocess
from urllib.parse import unquote_to_bytes

os.umask(0o077)
root = Path(os.environ['MAIL_ACCESS_INSTALLED_ROOT']).resolve()
endpoint = os.environ['MAIL_ACCESS_INSTALLED_DOCKER']
prefix = os.environ['MAIL_ACCESS_INSTALLED_PREFIX']
assert re.fullmatch(r'anas-mail-matrix-[0-9]{8}-[a-f0-9]{6}', root.name)
assert re.fullmatch(r'unix:///run/anas-mail-matrix-[a-f0-9]{6}\.sock', endpoint)
assert re.fullmatch(r'ma_[a-f0-9]{6}_root_', prefix)
docker = ['docker', '--host', endpoint]
assert subprocess.check_output(docker + ['info', '--format', '{{.DockerRootDir}}']).decode().strip() == str(root / 'core-docker')
names = subprocess.check_output(docker + ['ps', '-a', '--format', '{{.Names}}']).decode().splitlines()
assert all(n.startswith(prefix) for n in names)
assert all(prefix + name in names for name in ['samba_dc', 'mail', 'mail_dms', 'mail_webmail', 'bookkeeping', 'casdoor', 'postgres', 'traefik', 'user_portal'])
containers = json.loads(subprocess.check_output(docker + ['inspect', *names]))
assert all(m['Source'].startswith(str(root) + '/') or (c['Name'] == '/' + prefix + 'traefik' and m['Source'] == endpoint.removeprefix('unix://') and m['Destination'] == '/var/run/docker.sock' and not m['RW']) for c in containers for m in c['Mounts'] if m['Type'] == 'bind')
book = next(c for c in containers if c['Name'] == '/' + prefix + 'bookkeeping')
binding = Path(next(m['Source'] for m in book['Mounts'] if m['Destination'] == '/run/anas/bookkeeping')) / 'config.json'
assert binding.is_relative_to(root) and binding.stat().st_mode & 0o077 == 0
cfg = json.loads(binding.read_text())
secrets = {'application-secret': [cfg['mail_access']['application_secret'].encode()]}
mail = next(c for c in containers if c['Name'] == '/' + prefix + 'mail')
env = dict(item.split('=', 1) for item in mail['Config']['Env'])
config_inside = Path(env['MAIL_IDENTITY_CONFIG'])
mount = next(m for m in mail['Mounts'] if config_inside == Path(m['Destination']) or config_inside.is_relative_to(Path(m['Destination'])))
config_file = Path(mount['Source']) / config_inside.relative_to(mount['Destination'])
assert config_file.is_relative_to(root) and config_file.stat().st_mode & 0o077 == 0
mailcfg = json.loads(config_file.read_text())
secrets['internal-service-credential'] = [mailcfg['Webmail']['ServiceToken'].encode(), mailcfg['Protocol']['DovecotToken'].encode(), mailcfg['Protocol']['SenderToken'].encode(), mailcfg['DMS']['ServiceToken'].encode()]
fixture = json.loads((root / 'private/core-native-users.json').read_text())
secrets['synthetic-login-password'] = [u['Password'].encode() for u in fixture['users']]
app = cfg['mail_access']['application_id']
secrets['encoded-application-auth'] = [base64.b64encode((app + ':' + cfg['mail_access']['application_secret']).encode())]
for name in ['secondary-installation.json', 'secondary-old-credential.json']:
    path = root / 'private' / name
    if path.exists():
        assert path.stat().st_mode & 0o077 == 0 and not path.is_symlink()
        value = json.loads(path.read_text())
        secrets['application-secret'].append(value['application_secret'].encode())
        secrets['encoded-application-auth'].append(base64.b64encode((value['application_id'] + ':' + value['application_secret']).encode()))
pattern = re.compile(rb'(?:mwa|map|mat|acc|smt|ref)_[a-f0-9]{64}')
base64_pattern = re.compile(rb'[A-Za-z0-9+/]{64,4096}={0,2}')
report = {'passed': False, 'scope': 'own isolated service stdout/stderr, own mounted mail logs, public result JSON; excludes private installation ABI output and private configs', 'services_scanned': 0, 'mail_log_files_scanned': 0, 'public_json_scanned': 0, 'bytes_scanned': 0, 'matching_categories': []}
matches = set()

def scan(data):
    report['bytes_scanned'] += len(data)
    variants = [data, unquote_to_bytes(data)]
    for candidate in base64_pattern.findall(data):
        try:
            variants.append(base64.b64decode(candidate, validate=True))
        except ValueError:
            pass
    for variant in variants:
        if pattern.search(variant):
            matches.add('mail-credential-format')
        for category, values in secrets.items():
            if any(value in variant for value in values):
                matches.add(category)

for name in names:
    result = subprocess.run(docker + ['logs', name], capture_output=True)
    assert result.returncode == 0
    scan(result.stdout + result.stderr)
    report['services_scanned'] += 1
for c in containers:
    if c['Name'] != '/' + prefix + 'mail_dms':
        continue
    for mount in c['Mounts']:
        if mount['Type'] != 'bind' or 'log' not in mount['Destination'].lower():
            continue
        directory = Path(mount['Source'])
        assert directory.is_relative_to(root) and not directory.is_symlink()
        for parent, dirs, files in os.walk(directory, followlinks=False):
            dirs[:] = [d for d in dirs if not (Path(parent) / d).is_symlink()]
            for name in files:
                path = Path(parent) / name
                if path.is_file() and not path.is_symlink():
                    scan(path.read_bytes())
                    report['mail_log_files_scanned'] += 1
for path in (root / 'results').glob('*.json'):
    if 'private' not in path.name and not path.is_symlink():
        scan(path.read_bytes())
        report['public_json_scanned'] += 1
report['matching_categories'] = sorted(matches)
report['passed'] = not matches
attempt = os.environ.get('MAIL_ACCESS_AUDIT_ATTEMPT', '')
assert not attempt or re.fullmatch(r'[a-z0-9]+', attempt)
report['script_sha256'] = __import__('hashlib').sha256(Path(__file__).read_bytes()).hexdigest()
report_path = root / 'results' / ('core-secret-audit' + ('-' + attempt if attempt else '') + '.json')
assert not report_path.exists(), 'keep earlier audit results unchanged'
report_path.write_text(json.dumps(report, indent=2))
print(json.dumps(report))
raise SystemExit(0 if report['passed'] else 1)
