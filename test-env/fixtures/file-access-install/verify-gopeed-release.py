#!/usr/bin/env python3
# TEST_CASES: GPD-T-030
"""Validate exact release outputs inside the disposable build VM, not the host."""
import hashlib
import json
import os
from pathlib import Path
import subprocess


def main():
    if (os.geteuid() != 0 or
            Path('/run/anas-fileaccess-install/marker').read_text() != 'ANAS_DISPOSABLE_FILEACCESS_INSTALL_V1\n' or
            not Path('/var/lib/cloud/data/instance-id').read_text().startswith('anas-fa-native-')):
        raise SystemExit('disposable release scope required')
    docker = ['docker', '--host', 'unix:///run/docker.sock']

    def run(*args):
        return subprocess.check_output(docker + list(args), stderr=subprocess.PIPE, timeout=60)

    if run('info', '--format', '{{.DockerRootDir}}').decode().strip() != '/fixture/docker':
        raise SystemExit('wrong Docker root')
    root = Path('/fixture/artifacts')
    expected = {
        'gopeed': ('ghcr.io/anas-project/anas-gopeed:0.1.0-r2', ['/anas-gopeed']),
        'llng': ('ghcr.io/anas-project/anas-llng:2.23.4-r20', ['dumb-init', '--', '/usr/local/bin/anas-entrypoint.sh']),
        'traefik': ('ghcr.io/anas-project/anas-traefik:3.7.10-r8', ['/usr/local/bin/anas-entrypoint']),
    }
    images = {}
    for name, (tag, entrypoint) in expected.items():
        image = json.loads(run('image', 'inspect', tag))[0]
        if image['Architecture'] != 'amd64' or image['Os'] != 'linux' or image['Config']['Entrypoint'] != entrypoint:
            raise SystemExit('release image metadata mismatch: '+name)
        with (root/(name+'.tar')).open('rb') as f:
            sha = hashlib.file_digest(f, 'sha256').hexdigest()
        images[name] = {'image_id': image['Id'], 'archive_sha256': sha, 'entrypoint': entrypoint, 'size': image['Size']}
    config = json.loads(run('image', 'inspect', expected['gopeed'][0]))[0]['Config']
    if config['User'] != '65532:65532' or config['Cmd'] != ['/run/anas/gopeed/controller/config.json']:
        raise SystemExit('Gopeed privilege/command metadata changed')
    # A stopped container provides extraction only; no build-time hooks or
    # startup process are run to synthesize the release executable files.
    name = 'anas-release-output-extraction'
    run('create', '--name', name, '--network', 'none', expected['gopeed'][0])
    try:
        for binary in ['anas-gopeed', 'engine-guard', 'file-access-prepare', 'file-access-guard', 'gopeed']:
            run('cp', name+':/'+binary, str(root/binary))
            body = (root/binary).read_bytes()
            if not body.startswith(b'\x7fELF'):
                raise SystemExit('non-ELF release program')
            if binary == 'gopeed':
                dependency = b'dep\tgithub.com/anacrolix/torrent\tv1.66.2\th1:kBTHyb/XAU6V6Irdr3SD1Xul4j1p4cOsjYXTmqBotWg=\n'
                if dependency not in body or body.count(dependency) != body.count(b'dep\tgithub.com/anacrolix/torrent\t'):
                    raise SystemExit('release engine lacks the pinned upstream torrent dependency')
            images['gopeed'][binary+'_sha256'] = hashlib.sha256(body).hexdigest()
        run('cp', name+':/licenses/gopeed', str(root/'gopeed-license'))
        for original in Path('/inputs/source/modules/gopeed/engine/patches').iterdir():
            if original.is_file() and original.read_bytes() != (root/'gopeed-license/patches'/original.name).read_bytes():
                raise SystemExit('release patch provenance mismatch')
    finally:
        run('rm', name)
    versions = {}
    versions['traefik'] = run('run', '--rm', '--network', 'none', '--entrypoint', '/usr/local/bin/traefik', expected['traefik'][0], 'version').decode()
    versions['llng'] = run('run', '--rm', '--network', 'none', '--entrypoint', '/bin/sh', expected['llng'][0], '-ec',
                          "test \"$(dpkg-query -W -f='${Version}' liblemonldap-ng-portal-perl)\" = 2.23.4-1; "
                          "test -x /usr/local/bin/anas-entrypoint.sh; test -x /opt/anas/directory-watch.pl; "
                          "test -f /opt/anas/runtime-seed/etc-lemonldap-ng/lemonldap-ng.ini; "
                          "perl -MLemonldap::NG::Portal -e 'print $Lemonldap::NG::Portal::VERSION'").decode()
    if '3.7.10' not in versions['traefik'] or versions['llng'] != '2.23.4':
        raise SystemExit('release dependency version mismatch')
    result = {'passed': True, 'scope': 'original Dockerfiles; native linux/amd64; image/provenance checks, not full Module installation', 'images': images, 'versions': versions}
    (root/'release-result.json').write_text(json.dumps(result, indent=2)+'\n')
    print('RELEASE_IMAGES_VERIFIED='+json.dumps({k:v['image_id'] for k,v in images.items()}))


if __name__ == '__main__':
    main()
