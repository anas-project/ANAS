#!/usr/bin/env python3
# TEST_CASES: MAILMOD-T-131, MAILMOD-T-132
"""Build Mail acceptance products for one Git commit and upload them to nans.

Usage (on the Mac, from the repository):
  test-env/scripts/mail-acceptance/prepare.py [--commit SHA] [--host nan@nans.lan] [--arch arm64]

Produces, from a clean `git worktree` of the commit:
  bin/anas, bin/anasd        linux/<arch> Core binaries (release build flags; amd64 by default)
  bundles/<module>.tar.gz    official bundles from cmd/package-module
  source.tar.gz              `git archive` of the commit, for image builds on nans
  products.json              commit, file sizes and SHA-256
and copies them to <host>:anas-mail-acceptance/commits/<sha>/ (<sha>-arm64/ for arm64). Images are built
on nans afterwards with `run.py images --commit SHA`.
"""
import argparse
import datetime
import difflib
import hashlib
import json
import os
import shutil
import subprocess
import sys
import tempfile
from pathlib import Path

MODULES = ['lego', 'samba_dc', 'postgres', 'traefik', 'llng', 'bookkeeping', 'mail', 'user_portal']
REPO = Path(__file__).resolve().parents[3]
REMOTE_ROOT = 'anas-mail-acceptance'


def sha256(path):
    return hashlib.sha256(Path(path).read_bytes()).hexdigest()


def sh(argv, **kw):
    print('+', ' '.join(map(str, argv)), flush=True)
    return subprocess.run(argv, check=True, **kw)


def notification_hook(tree, out):
    """Give only the disposable Mail bundle a tunnel hostname, keeping the service images unchanged."""
    name = 'modules/mail/hook/deployment.go'
    path = tree / name
    original = path.read_text()
    before = '\ts.env["MAIL_DOMAIN"], s.env["MAIL_URL"] = host, origin(host)'
    after = '\ts.env["ANAS_IAM_CLIENT__MAIL__REAUTHENTICATION_REDIRECT_URI"] = s.env["MAIL_URL"] + "/oidc/reauth-callback"'
    if original.count(before) != 1 or original.count(after) != 1:
        raise SystemExit('Mail Hook changed; review the notification fixture before building')
    source = original.replace(before, '''\t// TEST_CASES: MAILMOD-T-131, MAILMOD-T-132. Disposable VM only.
\t// Use the private Mail hostname until the cloud source is installed.
\ttunnel := strings.TrimPrefix(e["MAIL_DOMAIN_PREFIX"], "acc-")
\tif tunnel != e["MAIL_DOMAIN_PREFIX"] && (base == "nan.hlong.wang" || base == "vps.nan.hlong.wang") {
\t\thost = "mail." + base
\t} else {
\t\ttunnel = ""
\t}
''' + before).replace(after, after + '''
\tif tunnel != "" && len(s.sources) > 0 {
\t\ts.env["MAIL_DOMAIN"] = tunnel + ".trycloudflare.com"
\t\ts.env["MAIL_URL"] = "https://" + s.env["MAIL_DOMAIN"]
\t}''')
    patch = difflib.unified_diff(original.splitlines(True), source.splitlines(True), 'a/' + name, 'b/' + name)
    (out / 'notification-origin.patch').write_text(''.join(patch))
    path.write_text(source)


def main():
    p = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    p.add_argument('--commit', default='HEAD')
    p.add_argument('--host', default='nan@nans.lan')
    p.add_argument('--keep', action='store_true', help='keep the local build directory')
    p.add_argument('--arch', choices=('amd64', 'arm64'), default='amd64')
    p.add_argument('--notification', action='store_true', help='build a separate Quick Tunnel test baseline for T-131/T-132')
    args = p.parse_args()

    commit = subprocess.check_output(['git', '-C', str(REPO), 'rev-parse', args.commit + '^{commit}'], text=True).strip()
    work = Path(tempfile.mkdtemp(prefix=f'anas-mail-acc-{commit[:10]}-'))
    tree = work / 'src'
    out = work / 'out'
    (out / 'bin').mkdir(parents=True)
    (out / 'bundles').mkdir()
    try:
        sh(['git', '-C', str(REPO), 'worktree', 'add', '--detach', str(tree), commit])
        env = dict(os.environ, CGO_ENABLED='0', GOOS='linux', GOARCH=args.arch)
        date = datetime.datetime.now(datetime.timezone.utc).strftime('%Y-%m-%dT%H:%M:%SZ')
        ldflags = ('-s -w -X github.com/anas-project/ANAS/internal/buildinfo.Version=0.0.0-mailacc.' + commit[:10]
                   + ' -X github.com/anas-project/ANAS/internal/buildinfo.Commit=' + commit
                   + ' -X github.com/anas-project/ANAS/internal/buildinfo.Date=' + date)
        for name in ('anas', 'anasd'):
            sh(['go', 'build', '-trimpath', '-ldflags', ldflags, '-o', str(out / 'bin' / name), './cmd/' + name],
               cwd=tree, env=env)
        catalog = ['--catalog', '.github/modules.json']
        if args.arch != 'amd64':
            # Test-only: llng is published for amd64 alone, but its Dockerfile builds natively per
            # architecture. Add the target platform in a scratch catalog; the repository's stays unchanged.
            data = json.loads((tree / '.github/modules.json').read_text())
            for entry in data['modules'] if isinstance(data, dict) else data:
                if entry['module'] in MODULES and 'linux/' + args.arch not in entry['platforms']:
                    entry['platforms'].append('linux/' + args.arch)
            (tree / '.github/modules.acceptance.json').write_text(json.dumps(data, indent=1))
            catalog = ['--catalog', '.github/modules.acceptance.json']
        if args.notification:
            notification_hook(tree, out)
        for module in MODULES:
            sh(['go', 'run', './cmd/package-module', '--module', module, '--platform', 'linux/' + args.arch,
                *catalog, '--output', str(out / 'bundles' / f'{module}.tar.gz')], cwd=tree)
        sh(['git', '-C', str(REPO), 'archive', '--format=tar.gz', '-o', str(out / 'source.tar.gz'), commit])
        files = {str(f.relative_to(out)): {'bytes': f.stat().st_size, 'sha256': sha256(f)}
                 for f in sorted(out.rglob('*')) if f.is_file()}
        (out / 'products.json').write_text(json.dumps({'commit': commit, 'arch': args.arch, 'built': date, 'modules': MODULES,
                                                       'files': files}, indent=1))
        name = commit if args.arch == 'amd64' else f'{commit}-{args.arch}'
        if args.notification:
            name += '-notify' + files['notification-origin.patch']['sha256'][:8]
        remote = f'{REMOTE_ROOT}/commits/{name}'
        sh(['ssh', args.host, f'rm -rf {remote}.part && mkdir -p {remote}.part'])
        sh(['scp', '-q', '-r', *[str(x) for x in sorted(out.iterdir())], f'{args.host}:{remote}.part/'])
        verify = ('cd ' + remote + '.part && python3 -c "import json,hashlib,sys;'
                  'd=json.load(open(\'products.json\'));'
                  'bad=[k for k,v in d[\'files\'].items() if hashlib.sha256(open(k,\'rb\').read()).hexdigest()!=v[\'sha256\']];'
                  'sys.exit(\'mismatch: \'+\' \'.join(bad) if bad else 0)"'
                  f' && rm -rf ../{name} && mv ../{name}.part ../{name}')
        sh(['ssh', args.host, verify])
        # The runner itself is synced from the working tree; run.json records its file hashes.
        sh(['rsync', '-a', '--delete', '--exclude', '__pycache__', str(Path(__file__).resolve().parent) + '/',
            f'{args.host}:{REMOTE_ROOT}/runner/'])
        print(json.dumps({'commit': commit, 'remote': f'{args.host}:{remote}', 'files': len(files)}))
    finally:
        subprocess.run(['git', '-C', str(REPO), 'worktree', 'remove', '--force', str(tree)], check=False)
        if not args.keep:
            shutil.rmtree(work, ignore_errors=True)


if __name__ == '__main__':
    sys.exit(main())
