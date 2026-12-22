#!/usr/bin/env python3
# TEST_CASES: GPD-T-030
"""Exercise the newly built engine and embedded UI in a networkless container.

This is release-binary validation, not a replacement for Core/hostd/Samba
authorization or the authenticated application gateway acceptance tests.
"""
import hashlib
import http.client
import json
import os
from pathlib import Path
import secrets
import shutil
import socket
import subprocess
import tempfile
import time


def main():
    if (os.geteuid() != 0 or
            Path('/run/anas-fileaccess-install/marker').read_text() != 'ANAS_DISPOSABLE_FILEACCESS_INSTALL_V1\n' or
            not Path('/var/lib/cloud/data/instance-id').read_text().startswith('anas-fa-native-')):
        raise SystemExit('disposable release guest required')
    docker = ['docker', '--host', 'unix:///run/docker.sock']

    def run(*args, check=True):
        return subprocess.run(docker+list(args), capture_output=True, check=check, timeout=40)

    if run('info', '--format', '{{.DockerRootDir}}').stdout.decode().strip() != '/fixture/docker':
        raise SystemExit('wrong Docker root')
    expected = json.loads(Path('/fixture/artifacts/gopeed-inspect.json').read_text())[0]
    image = expected['Id']
    if json.loads(run('image', 'inspect', image).stdout)[0] != expected:
        raise SystemExit('built engine image identity changed')
    root = Path(tempfile.mkdtemp(prefix='release-engine-', dir='/fixture'))
    name = root.name
    token = secrets.token_hex(32)
    for part in ['state', 'downloads', 'ipc', 'config']:
        path = root/part
        path.mkdir(mode=0o700); os.chown(path, 65532, 65532)
    config = root/'config/config.json'
    config.write_text(json.dumps({'storageDir': '/state', 'whiteDownloadDirs': ['/downloads'],
                                 'apiToken': token, 'downloadConfig': {'maxRunning': 1, 'downloadDir': '/downloads'}}))
    config.chmod(0o400); os.chown(config, 65532, 65532)

    class HTTPUnix(http.client.HTTPConnection):
        def connect(self):
            self.sock = socket.socket(socket.AF_UNIX, socket.SOCK_STREAM)
            self.sock.settimeout(3)
            self.sock.connect(str(root/'ipc/api.sock'))

    def get(path, authenticated=True):
        client = HTTPUnix('release.invalid', timeout=3)
        try:
            client.request('GET', path, headers={'X-Api-Token': token if authenticated else 'invalid'})
            response = client.getresponse()
            body = response.read((32 << 20)+1)
            if len(body) > 32 << 20:
                raise RuntimeError('oversize release response')
            return response.status, response.getheader('Content-Type'), body
        finally:
            client.close()

    def ready():
        deadline = time.monotonic()+30
        while time.monotonic() < deadline:
            try:
                status, _, raw = get('/api/v1/info')
                info = json.loads(raw)
                if status == 200 and info['code'] == 0 and info['data']['version'] == '2.0.0-beta.4':
                    return
            except (OSError, ValueError, KeyError, http.client.HTTPException):
                pass
            time.sleep(0.2)
        raise RuntimeError('built engine version/API did not become ready')

    def stopped():
        run('stop', '--timeout', '10', name)
        state = json.loads(run('inspect', name).stdout)[0]['State']
        if state['Running'] or state['Pid'] != 0 or state['ExitCode'] != 0:
            raise RuntimeError('built engine did not stop normally')

    result = {'passed': False, 'image_id': image,
              'scope': 'newly built Gopeed binary/UI over private Unix socket, network=none; not Core/hostd/Samba or gateway acceptance'}
    created = False
    try:
        args = ['run', '-d', '--name', name, '--network', 'none', '--read-only',
                '--user', '65532:65532', '--cap-drop', 'ALL', '--security-opt', 'no-new-privileges:true',
                '--memory', '268435456', '--pids-limit', '128',
                '--tmpfs', '/tmp:rw,nosuid,nodev,mode=1777,size=16777216', '--entrypoint', '/gopeed']
        for part, target, readonly in [('state', '/state', False), ('downloads', '/downloads', False),
                                       ('ipc', '/run/gopeed', False), ('config', '/run/config', True)]:
            args += ['--mount', 'type=bind,src='+str(root/part)+',dst='+target+(',readonly' if readonly else '')]
        run(*args, image, '-c', '/run/config/config.json')
        created = True
        ready()
        status, _, raw = get('/api/v1/info', authenticated=False)
        if status == 200 and json.loads(raw).get('code') == 0:
            raise RuntimeError('wrong native API credential admitted')
        ui = {}
        for path in ['/', '/main.dart.js', '/flutter_bootstrap.js']:
            status, content_type, body = get(path)
            if status != 200 or not body or path == '/' and b'<title>Gopeed</title>' not in body:
                raise RuntimeError('missing compiled official Web UI resource')
            if path == '/main.dart.js' and ('javascript' not in (content_type or '') or len(body) < 10000):
                raise RuntimeError('compiled Flutter program is absent')
            ui['index.html' if path == '/' else path[1:]] = hashlib.sha256(body).hexdigest()
        before = json.loads(run('inspect', name).stdout)[0]
        stopped()
        run('start', name)
        ready()
        after = json.loads(run('inspect', name).stdout)[0]
        if after['Id'] != before['Id'] or after['State']['StartedAt'] == before['State']['StartedAt']:
            raise RuntimeError('original release container was not restarted')
        stopped()
        result.update(passed=True, api_version='2.0.0-beta.4', wrong_token_refused=True,
                      official_ui_sha256=ui, restarted_original_container=True, normal_exit=True)
    finally:
        if created:
            run('rm', '--force', name)
        shutil.rmtree(root)
        Path('/fixture/artifacts/engine-runtime-result.json').write_text(json.dumps(result, indent=2)+'\n')
    print('RELEASE_ENGINE_RUNTIME_VERIFIED='+image)


if __name__ == '__main__':
    main()
