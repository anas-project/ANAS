"""Build the container images for one commit on nans, from the repository Dockerfiles.

Images are written as `docker save`-format tar files under commits/<sha>/images/
using the host's default builder: base images come from the host cache, and
the built images are exported as files, not tagged in the host daemon. Tags match the module Compose files (ghcr.io/anas-project/<image>:<tag>).
"""
import json
import os
import re
import subprocess
import tarfile
import time
from pathlib import Path

# Docker < 27's default (docker driver) cannot export tarballs; such hosts use a docker-container builder.
BUILDER = os.environ.get('ANAS_ACC_BUILDER', 'default')
REGISTRY = 'ghcr.io/anas-project'

# image -> (context, dockerfile, needs shared context). Mirrors use FROM-only builds.
BUILDS = {
    'anas-lego': ('modules/lego/lego', 'modules/lego/lego/Dockerfile', False),
    'anas-samba-dc': ('modules/samba_dc', 'modules/samba_dc/samba_dc/Dockerfile', False),
    'anas-samba-dc-anchor': ('modules/samba_dc/anchor_worker', 'modules/samba_dc/anchor_worker/Dockerfile', False),
    'anas-postgres': ('modules/postgres/postgres', 'modules/postgres/postgres/Dockerfile', False),
    'anas-traefik': ('modules/traefik/traefik', 'modules/traefik/traefik/Dockerfile', False),
    'anas-llng': ('modules/llng/llng', 'modules/llng/llng/Dockerfile', False),
    'anas-bookkeeping': ('modules/bookkeeping', 'modules/bookkeeping/service/Dockerfile', True),
    'anas-mail': ('modules/mail', 'modules/mail/service/Dockerfile', True),
    'anas-mail-dms': ('modules/mail', 'modules/mail/dms/Dockerfile', True),
    'anas-mail-webmail': ('modules/mail', 'modules/mail/roundcube/Dockerfile', False),
    'anas-user-portal': ('modules/user_portal/portal', 'modules/user_portal/portal/Dockerfile', True),
}
MIRRORS = ('anas-mirror-ubuntu', 'anas-mirror-adminer')
# '|' falls back on any error, not only 404 (goproxy.cn drops some large zips).
GOPROXY = 'https://goproxy.cn|https://mirrors.aliyun.com/goproxy/|direct'
# The repository's chinese_build_speedup mirrors (internal/config chineseBuildSpeedupDefaults).
# Base-image registries stay default so the host image cache is used.
BUILD_ARGS = {'CHINESE_BUILD_SPEEDUP': 'true', 'APT_MIRROR_URL': 'https://mirrors.tuna.tsinghua.edu.cn',
              'APK_MIRROR_URL': 'https://mirrors.tuna.tsinghua.edu.cn', 'NPM_REGISTRY_URL': 'https://registry.npmmirror.com',
              'GOPROXY_URL': GOPROXY, 'GO_MODULE_PROXY': GOPROXY,
              'BUILD_GITHUB_DOWNLOAD_PROXY_PREFIX': 'https://files.m.daocloud.io/'}
COMPOSE_MODULES = ('lego', 'samba_dc', 'postgres', 'traefik', 'llng', 'bookkeeping', 'mail', 'user_portal')


def compose_tags(src):
    tags = {}
    for module in COMPOSE_MODULES:
        text = (src / 'modules' / module / 'docker-compose.yml').read_text()
        for name, tag in re.findall(r'image: \$\{ANAS_IMAGE_REGISTRY:-ghcr\.io/anas-project\}/([a-z0-9-]+):([A-Za-z0-9._-]+)', text):
            tags[name] = tag
    return tags


PROVIDER_IMAGES = {'llng': 'anas-llng'}


def build_all(commit_dir, log, provider, arch='amd64'):
    src = commit_dir / 'src'
    if not src.is_dir():
        src.mkdir()
        with tarfile.open(commit_dir / 'source.tar.gz') as tar:
            try:
                tar.extractall(src, filter='data')
            except TypeError:  # Python < 3.8.17 (mm2) has no extraction filters; the archive is our own git archive
                tar.extractall(src)
    out = commit_dir / 'images'
    out.mkdir(exist_ok=True)
    tags = compose_tags(src)
    missing = (set(BUILDS) | set(MIRRORS)) - set(tags)
    if missing:
        raise RuntimeError(f'no Compose tag for {sorted(missing)}')
    manifest = {}
    index = out / 'images.json'
    previous = {v['file'][:-4]: v for v in json.loads(index.read_text()).values()} if index.is_file() else {}
    skip = {v for k, v in PROVIDER_IMAGES.items() if k != provider}
    for name in [n for n in [*BUILDS, *MIRRORS] if n not in skip]:
        ref = f'{REGISTRY}/{name}:{tags[name]}'
        dest = out / f'{name}.tar'
        if dest.is_file() and name in previous:
            manifest[ref] = previous[name]
            continue
        started = time.monotonic()
        argv = ['docker', 'buildx', 'build', '--builder', BUILDER, '--platform', 'linux/' + arch,
                '--progress', 'plain', '-t', ref, '--output', f'type=docker,dest={dest}']
        if name in BUILDS:
            context, dockerfile, shared = BUILDS[name]
            argv += ['-f', str(src / dockerfile)]
            # Hosts outside mainland China (mm2) build from upstream: ANAS_ACC_BUILD_SPEEDUP=false.
            for key, value in (BUILD_ARGS if os.environ.get('ANAS_ACC_BUILD_SPEEDUP') != 'false' else {}).items():
                argv += ['--build-arg', f'{key}={value}']
            if shared:
                argv += ['--build-context', f'shared={src}']
            argv.append(str(src / context))
        else:
            mirror = out / f'{name}.Dockerfile'
            mirror.write_text(f'FROM {ref}\n')
            argv += ['-f', str(mirror), str(out)]
        log.write(f'\n### {ref}\n'.encode())
        log.flush()
        dest.unlink(missing_ok=True)
        # One retry: mirror downloads (goproxy, apt) sometimes drop mid-build.
        if subprocess.run(argv, stdout=log, stderr=subprocess.STDOUT, timeout=3600).returncode:
            log.write(f'\n### retry {ref}\n'.encode())
            log.flush()
            subprocess.run(argv, check=True, stdout=log, stderr=subprocess.STDOUT, timeout=3600)
        manifest[ref] = {'file': dest.name, 'bytes': dest.stat().st_size, 'seconds': round(time.monotonic() - started)}
        index.write_text(json.dumps(manifest, indent=1))
    (out / f'complete-{provider}').write_text('')
    return manifest
