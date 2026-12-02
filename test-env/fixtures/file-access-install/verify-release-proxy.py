#!/usr/bin/env python3
# TEST_CASES: GPD-T-030
"""Start the newly built proxy's original entrypoint without any network peer.

This proves release entrypoint, certificate publication and TLS service, not
installation of the Traefik Module or an IAM/application routing combination.
"""
import hashlib
import json
import os
from pathlib import Path
import shutil
import subprocess
import tempfile
import time


def main():
    if (os.geteuid() != 0 or
            Path('/run/anas-fileaccess-install/marker').read_text() != 'ANAS_DISPOSABLE_FILEACCESS_INSTALL_V1\n' or
            not Path('/var/lib/cloud/data/instance-id').read_text().startswith('anas-fa-native-')):
        raise SystemExit('disposable release guest required')
    docker = ['docker', '--host', 'unix:///run/docker.sock']

    def run(*args, data=None, check=True, timeout=30):
        return subprocess.run(docker+list(args), input=data, capture_output=True, check=check, timeout=timeout)

    if run('info', '--format', '{{.DockerRootDir}}').stdout.decode().strip() != '/fixture/docker':
        raise SystemExit('wrong Docker root')
    expected = json.loads(Path('/fixture/artifacts/traefik-inspect.json').read_text())[0]
    image = expected['Id']
    actual = json.loads(run('image', 'inspect', image).stdout)[0]
    if actual != expected or actual['Config']['Entrypoint'] != ['/usr/local/bin/anas-entrypoint']:
        raise SystemExit('built proxy identity changed')
    root = Path(tempfile.mkdtemp(prefix='release-proxy-', dir='/fixture'))
    name = root.name
    certs, dynamic = root/'certs', root/'dynamic'
    certs.mkdir(); dynamic.mkdir()
    result = {'passed': False, 'image_id': image,
              'scope': 'newly built original proxy entrypoint, network=none, TLS certificate check; not formal Module/IAM installation'}
    created = False
    try:
        run('run', '--rm', '--network', 'none', '--entrypoint', 'openssl',
            '--mount', 'type=bind,src='+str(certs)+',dst=/work', image,
            'req', '-x509', '-newkey', 'rsa:2048', '-nodes', '-days', '1',
            '-keyout', '/work/key.pem', '-out', '/work/cert.pem',
            '-subj', '/CN=release-proxy.fixture.test', '-addext', 'subjectAltName=DNS:release-proxy.fixture.test')
        run('run', '-d', '--name', name, '--network', 'none', '--read-only',
            '--cap-drop', 'ALL', '--security-opt', 'no-new-privileges:true',
            '--memory', '134217728', '--pids-limit', '64',
            '--tmpfs', '/tmp:rw,nosuid,nodev,mode=1777,size=16777216',
            '--mount', 'type=bind,src='+str(certs)+',dst=/certs,readonly',
            '--mount', 'type=bind,src='+str(dynamic)+',dst=/run/anas',
            '--env', 'LEGO_CERT_NAME=cert.pem', '--env', 'LEGO_KEY_NAME=key.pem',
            image, '--entrypoints.https.address=:18447', '--providers.file.directory=/run/anas',
            '--providers.file.watch=true', '--ping=true', '--log.level=ERROR')
        created = True
        deadline = time.monotonic()+25
        while True:
            if run('exec', name, 'traefik', 'healthcheck', '--ping', check=False).returncode == 0:
                break
            if time.monotonic() >= deadline:
                raise RuntimeError('original proxy entrypoint did not become healthy')
            time.sleep(0.25)
        config = (dynamic/'cert.yml').read_text()
        if 'BEGIN CERTIFICATE' not in config or 'PRIVATE KEY' not in config:
            raise RuntimeError('original certificate publisher did not run')
        request = b'GET / HTTP/1.1\r\nHost: release-proxy.fixture.test\r\nConnection: close\r\n\r\n'
        response = run('exec', '-i', name, 'openssl', 's_client', '-connect', '127.0.0.1:18447',
                       '-servername', 'release-proxy.fixture.test', '-verify_hostname', 'release-proxy.fixture.test',
                       '-CAfile', '/certs/cert.pem', '-verify_return_error', '-quiet', data=request)
        if not response.stdout.startswith(b'HTTP/1.1 404'):
            raise RuntimeError('verified proxy did not serve the expected unrouted response')
        run('stop', '--timeout', '10', name)
        state = json.loads(run('inspect', name).stdout)[0]['State']
        if state['Running'] or state['Pid'] != 0 or state['ExitCode'] not in (0, 143):
            raise RuntimeError('proxy original supervisor did not stop normally')
        result.update(passed=True, health=True, exact_entrypoint=True, certificate_published=True,
                      verified_tls=True, stopped=True, exit_code=state['ExitCode'],
                      certificate_sha256=hashlib.sha256((certs/'cert.pem').read_bytes()).hexdigest())
    finally:
        if created:
            run('rm', '--force', name)
        shutil.rmtree(root)
        Path('/fixture/artifacts/proxy-entrypoint-result.json').write_text(json.dumps(result, indent=2)+'\n')
    print('RELEASE_PROXY_ENTRYPOINT_VERIFIED='+image)


if __name__ == '__main__':
    main()
