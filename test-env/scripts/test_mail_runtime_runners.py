# TEST_CASES: MAILMOD-T-007 MAILMOD-T-008 MAILMOD-T-014 MAILMOD-T-084
"""Run the real mail drivers against process fixtures; never access Docker."""
import json
import hashlib
import os
from pathlib import Path
import subprocess
import tempfile
import unittest


class RuntimeFailure(unittest.TestCase):
    def run_driver(self, mode, name="server-mail-dms-runtime-e2e.py"):
        with tempfile.TemporaryDirectory(prefix='anas-mail-runtime-test-') as directory:
            root = Path(directory)
            source = root / 'source/test-env/scripts'
            source.mkdir(parents=True)
            driver = source / name
            driver.write_bytes(Path(__file__).with_name(driver.name).read_bytes())
            docker = root / 'docker-fixture'
            docker.write_text('''#!/usr/bin/env python3
import json,os,sys
args=sys.argv[1:]
with open(os.environ['CALLS'],'a') as f:f.write(json.dumps(args)+'\\n')
if args[0]=='info':
 print('/wrong-root' if os.environ['MODE']=='empty-assertion' else os.environ['EXPECTED_ROOT'])
elif args[:2]==['image','inspect']:
 if args[-1]=='{{.Id}}':print('sha256:4b35cb5d547b3cb7e2de20ce5c0687f4f4bd3694665277dda319246be115b527' if os.environ['MODE']=='offline-config' else 'sha256:'+'a'*64)
 else:print(json.dumps([] if os.environ['MODE'] in ['offline-config','untrusted-archive'] else ['ghcr.io/docker-mailserver/docker-mailserver@sha256:'+('b'*64 if os.environ['MODE']=='wrong-digest' else 'd0fe7668defe157aad57ea31b1707ad1e2fb57d7a91bdf17cbdf876549946c86')]))
else:sys.exit(1)
''')
            docker.chmod(0o700)
            parent = root / 'anas-mail-runtime-test-fixture'
            if name != 'server-mail-store-runtime-e2e.py': parent.mkdir()
            env = {k: v for k, v in os.environ.items() if not k.startswith(('MAIL_', 'DOCKER_', 'ANAS_TEST_'))}
            env.update(MAIL_RUNTIME_TEST_ROOT=str(parent), DOCKER_CMD=str(docker), ANAS_TEST_DOCKER_ROOT='/tmp/anas-mail-go-test-fixture/docker', EXPECTED_ROOT='/tmp/anas-mail-go-test-fixture/docker', CALLS=str(root/'calls'), MODE=mode)
            if name == 'server-mail-store-runtime-e2e.py':
                artifacts = source.parents[1] / 'test-artifacts'
                artifacts.mkdir()
                for artifact in ['store.test','mail-service.test','mail-ingress.test','anas-mail']:
                    (artifacts/artifact).write_bytes(b'not executed')
                env['MAIL_STORE_TEST_BINARY'] = str(artifacts/'store.test')
            result = subprocess.run(['python3', str(driver)], capture_output=True, text=True, env=env, timeout=15,
                                    preexec_fn=lambda: os.umask(0o077))
            if name == 'server-mail-store-runtime-e2e.py':
                self.assertEqual((parent/'data').stat().st_mode & 0o777, 0o755)
            final = json.loads((parent/('evidence/final.json' if name == 'server-mail-store-runtime-e2e.py' else 'dms-fixture/evidence/final.json')).read_text())
            calls = [json.loads(row) for row in (root/'calls').read_text().splitlines()]
            return result, final, calls

    def test_empty_assertion_is_a_failed_run(self):
        result, final, _ = self.run_driver('empty-assertion')
        self.assertNotEqual(result.returncode, 0)
        self.assertEqual(final['failure'], 'AssertionError: ')

    def test_store_empty_assertion_is_a_failed_run(self):
        result, final, _ = self.run_driver('empty-assertion','server-mail-store-runtime-e2e.py')
        self.assertNotEqual(result.returncode, 0)
        self.assertEqual(final['failure'], 'AssertionError: ')
        self.assertTrue(final['runtime_credentials_removed'])

    def test_wrong_manifest_is_rejected(self):
        result, final, _ = self.run_driver('wrong-digest')
        self.assertNotEqual(result.returncode, 0)
        self.assertEqual(final['failure'], 'RuntimeError: fixed DMS repository digest mismatch')

    def test_classic_docker_config_id_uses_pinned_repository_digest(self):
        result, final, calls = self.run_driver('classic-docker')
        self.assertNotEqual(result.returncode, 0)
        # Exact repository digest passed; absent fixture ELF fails the next
        # assertion. No build, container, network or native command was issued.
        self.assertEqual(final['failure'], 'AssertionError: ')
        self.assertEqual(sum(row[:2] == ['image', 'inspect'] for row in calls), 2)
        self.assertFalse(any(row[0] in ['run', 'build', 'exec', 'rm'] for row in calls))

    def test_verified_offline_config_passes_without_repository_digest(self):
        result, final, calls = self.run_driver('offline-config')
        self.assertNotEqual(result.returncode, 0)
        self.assertEqual(final['failure'], 'AssertionError: ')
        self.assertFalse(any(row[0] in ['run', 'build', 'exec', 'rm'] for row in calls))

    def test_untrusted_archive_without_repository_digest_is_rejected(self):
        result, final, _ = self.run_driver('untrusted-archive')
        self.assertNotEqual(result.returncode, 0)
        self.assertEqual(final['failure'], 'RuntimeError: fixed DMS repository digest mismatch')


class RoundcubeImageIdentity(unittest.TestCase):
    def run_driver(self, trusted):
        with tempfile.TemporaryDirectory(prefix='anas-mail-runtime-test-') as directory:
            root = Path(directory)
            parent = root / 'dms-fixture'
            parent.mkdir()
            driver = root / 'server-mail-roundcube-runtime-e2e.py'
            driver.write_bytes(Path(__file__).with_name(driver.name).read_bytes())
            docker = root / 'docker-fixture'
            docker.write_text('''#!/usr/bin/env python3
import json,os,sys
a=sys.argv[1:]
with open(os.environ['CALLS'],'a') as f:f.write(json.dumps(a)+'\\n')
if a[:2]==['image','inspect']:
 if a[-1]!='{{.Id}}':print('[]')
 elif a[2].startswith('ghcr.io/anas-project/anas-postgres:'):print('sha256:9dde9de534a1962ecc0a66bb46ba8ca8727eccbe42ab846d2c7c2ffecd43c244')
 else:print('sha256:0fe4fa023dcd7d3d4bd0e31f331b3c052a62689681b7fc519cdb32444e0c2a4c' if os.environ['TRUSTED']=='1' else 'sha256:'+'a'*64)
elif a[0]=='inspect' and a[-1]=='fixture-dms':print(os.environ['MAIL_DMS_FIXTURE_ROOT'])
else:sys.exit(1)
''')
            docker.chmod(0o700)
            env = {k: v for k, v in os.environ.items() if not k.startswith(('MAIL_', 'DOCKER_', 'ANAS_TEST_'))}
            env.update(MAIL_DMS_FIXTURE_ROOT=str(parent), MAIL_DMS_FIXTURE_CONTAINER='fixture-dms',
                       MAIL_DMS_FIXTURE_NETWORK='fixture-network', DOCKER_CMD=str(docker),
                       TRUSTED='1' if trusted else '0', CALLS=str(root/'calls'))
            result = subprocess.run(['python3', str(driver)], capture_output=True, env=env, timeout=15,
                                    preexec_fn=lambda: os.umask(0o077))
            self.assertEqual((parent/'roundcube-fixture/pgdata').stat().st_mode & 0o777, 0o755)
            self.assertEqual((parent/'roundcube-fixture').stat().st_mode & 0o777, 0o700)
            final = json.loads((parent/'roundcube-fixture/evidence/final.json').read_text())
            calls = [json.loads(row) for row in (root/'calls').read_text().splitlines()]
            return result, final, calls

    def test_verified_offline_configs_reach_build(self):
        result, final, calls = self.run_driver(True)
        self.assertNotEqual(result.returncode, 0)
        self.assertEqual(final['failure'], 'RuntimeError: native Roundcube fixture command failed; private log preserved')
        self.assertEqual(sum(row[0]=='build' for row in calls), 1)
        self.assertFalse(any(row[0] in ['run', 'exec', 'rm'] for row in calls))

    def test_unknown_roundcube_config_is_rejected_before_build(self):
        result, final, calls = self.run_driver(False)
        self.assertNotEqual(result.returncode, 0)
        self.assertEqual(final['failure'], 'RuntimeError: fixed native dependency repository digest mismatch')
        self.assertFalse(any(row[0] in ['build', 'run', 'exec', 'rm'] for row in calls))


class SambaImageIdentity(unittest.TestCase):
    manifest = 'sha256:1d110032df763dd0ba7d1dbe233f4b4f40468322eb49f779677bbfa89a62333e'
    config = 'sha256:c89323fcdfd63312bf2429a973e990b7eb780278740f28abb75d2ccad371077f'

    def run_driver(self, name, image_id):
        with tempfile.TemporaryDirectory(prefix='anas-mail-runtime-test-') as directory:
            root = Path(directory)
            source = root/'source/test-env/scripts'
            source.mkdir(parents=True)
            for filename in [name, 'server-require-isolated-docker.sh']:
                (source/filename).write_bytes(Path(__file__).with_name(filename).read_bytes())
            docker = root/'docker-fixture'
            docker.write_text('''#!/usr/bin/env python3
import json,os,sys
a=sys.argv[1:]
with open(os.environ['CALLS'],'a') as f:f.write(json.dumps(a)+'\\n')
if a[0]=='info':print('/tmp/anas-mail-go-test-fixture/docker')
elif a[:2]==['image','inspect']:print(os.environ['IMAGE_ID'])
else:sys.exit(1)
''')
            docker.chmod(0o700)
            binary = root/'portal-primary.test'
            binary.write_bytes(b'not executed')
            bootstrap = name.endswith('.py')
            parent = root/('anas-mail-bootstrap-test-fixture' if bootstrap else 'anas-mail-schema-test-fixture')
            env = {k: v for k, v in os.environ.items() if not k.startswith(('MAIL_', 'DOCKER_', 'ANAS_TEST_', 'ANAS_MAIL_', 'ANAS_SAMBA_'))}
            env.update(DOCKER_HOST='unix:///tmp/anas-mail-test-fixture.sock', DOCKER_CMD=str(docker),
                       CALLS=str(root/'calls'), IMAGE_ID=image_id,
                       MAIL_BOOTSTRAP_TEST_ROOT=str(parent), MAIL_SCHEMA_TEST_ROOT=str(parent),
                       MAIL_PRIMARY_TEST_BINARY=str(binary), BASHPID=str(os.getpid()))
            command = ['python3', str(source/name)] if bootstrap else ['bash', str(source/name), 'addresses']
            result = subprocess.run(command, capture_output=True, text=True, env=env, timeout=15)
            calls = [json.loads(row) for row in (root/'calls').read_text().splitlines()]
            final = json.loads((parent/'evidence/final.json').read_text()) if bootstrap else None
            evidence = (parent/'evidence/image-id').read_text().strip() if (parent/'evidence/image-id').exists() else None
            self.assertFalse((parent/'input/secrets.json').exists())
            self.assertFalse(any(row[0] in ['run', 'build', 'create', 'exec'] for row in calls))
            return result, final, evidence, calls

    def test_verified_manifest_and_config_reach_missing_source_boundary(self):
        for name in ['server-mail-bootstrap-runtime-e2e.py', 'server-mail-directory-schema-e2e.sh']:
            for image_id in [self.manifest, self.config]:
                with self.subTest(driver=name, image_id=image_id):
                    result, final, evidence, calls = self.run_driver(name, image_id)
                    self.assertNotEqual(result.returncode, 0)
                    self.assertEqual(sum(row[:2] == ['image', 'inspect'] for row in calls), 1)
                    if final is not None:
                        self.assertIn('No such file or directory', final['failure'])
                        self.assertIn('modules/samba_dc/samba_dc/root', final['failure'])
                        self.assertTrue(final['runtime_credentials_removed'])
                    else:
                        self.assertEqual(evidence, image_id)
                        self.assertIn('install-mail-schema.py', result.stderr)
                    # The fixture deliberately omits candidate source. Getting
                    # here proves only image identity acceptance, never E2E pass.

    def test_wrong_current_tag_arbitrary_and_invalid_ids_are_rejected(self):
        wrong_ids = ['sha256:6943acddb36f80277da543863876d4d29e3cd02e8449cc782474ea3feb730678',
                     'sha256:'+'a'*64, '', 'ghcr.io/anas-project/anas-samba-dc:4.23.6-r13']
        for name in ['server-mail-bootstrap-runtime-e2e.py', 'server-mail-directory-schema-e2e.sh']:
            for image_id in wrong_ids:
                with self.subTest(driver=name, image_id=image_id):
                    result, final, evidence, calls = self.run_driver(name, image_id)
                    self.assertNotEqual(result.returncode, 0)
                    self.assertEqual([row[0] for row in calls], ['info', 'image'])
                    self.assertIsNone(evidence)
                    if final is not None:
                        self.assertEqual(final['failure'], 'fixed Samba image identity mismatch')
                        self.assertTrue(final['runtime_credentials_removed'])
                    else:
                        self.assertIn('fixed Samba image identity mismatch', result.stderr)


class StoreNativeBinaryHandoff(unittest.TestCase):
    def run_driver(self, remove_handoff=False):
        with tempfile.TemporaryDirectory(prefix='anas-mail-runtime-test-') as directory:
            root = Path(directory)
            source = root/'source'
            scripts = source/'test-env/scripts'
            scripts.mkdir(parents=True)
            driver = scripts/'server-mail-store-runtime-e2e.py'
            content = Path(__file__).with_name(driver.name).read_text()
            if remove_handoff:
                handoff = "'-e', 'MAIL_API_TEST_BINARY=/input/anas-mail', "
                self.assertEqual(content.count(handoff), 1)
                content = content.replace(handoff, '')
            driver.write_text(content)
            artifacts = source/'test-artifacts'
            artifacts.mkdir()
            for filename in ['store.test', 'mail-service.test', 'mail-ingress.test', 'anas-mail']:
                (artifacts/filename).write_bytes(('fixture artifact: '+filename).encode())
            sql = source/'modules/mail/store'
            sql.mkdir(parents=True)
            for path in Path(__file__).resolve().parents[2].joinpath('modules/mail/store').glob('*.sql'):
                (sql/path.name).write_bytes(path.read_bytes())
            docker = root/'docker-fixture'
            docker.write_text('''#!/usr/bin/env python3
import json,os,sys
from pathlib import Path
a=sys.argv[1:]
with open(os.environ['CALLS'],'a') as f:f.write(json.dumps(a)+'\\n')
if a[0]=='info':print('/tmp/anas-mail-go-test-fixture/docker')
elif a[:2]==['image','inspect']:
 print('sha256:9dde9de534a1962ecc0a66bb46ba8ca8727eccbe42ab846d2c7c2ffecd43c244' if a[-1]=='{{.Id}}' else '[]')
elif a[0]=='exec':
 if '-i' in a:sys.stdin.buffer.read()
 if '/input/service.test' in a:
  binary=Path(os.environ['MAIL_RUNTIME_TEST_ROOT'])/'input/anas-mail'
  if 'MAIL_API_TEST_BINARY=/input/anas-mail' not in a or not binary.is_file() or binary.stat().st_mode & 0o777 != 0o700:
   print('native mail binary required by the service test');sys.exit(61)
 if '-test.run' in a:print('--- PASS: '+a[a.index('-test.run')+1].removeprefix('^').removesuffix('$')+' (0.00s)')
elif a[0] not in ['run','restart','logs','rm']:sys.exit(62)
''')
            docker.chmod(0o700)
            parent = root/'anas-mail-runtime-test-fixture'
            env = {k: v for k, v in os.environ.items() if not k.startswith(('MAIL_', 'DOCKER_', 'ANAS_TEST_', 'ANAS_MAIL_'))}
            env.update(MAIL_RUNTIME_TEST_ROOT=str(parent), DOCKER_CMD=str(docker),
                       ANAS_TEST_DOCKER_ROOT='/tmp/anas-mail-go-test-fixture/docker',
                       MAIL_STORE_TEST_BINARY=str(artifacts/'store.test'), CALLS=str(root/'calls'))
            result = subprocess.run(['python3', str(driver)], capture_output=True, text=True, env=env, timeout=30)
            final = json.loads((parent/'evidence/final.json').read_text())
            summary = json.loads((parent/'evidence/results.json').read_text()) if (parent/'evidence/results.json').exists() else None
            self.assertEqual((parent/'input/anas-mail').read_bytes(), (artifacts/'anas-mail').read_bytes())
            self.assertEqual((parent/'input/anas-mail').stat().st_mode & 0o777, 0o700)
            return result, final, summary, hashlib.sha256((artifacts/'anas-mail').read_bytes()).hexdigest()

    def test_native_binary_is_copied_and_passed_to_service_tests(self):
        result, final, summary, digest = self.run_driver()
        self.assertEqual(result.returncode, 0, result.stderr)
        self.assertIsNone(final['failure'])
        self.assertTrue(final['runtime_credentials_removed'])
        self.assertEqual(summary['native_mail_binary_sha256'], digest)
        # This is a process-fixture contract, not a PostgreSQL/Webhook result.

    def test_missing_binary_environment_is_detected_at_service_execution(self):
        result, final, summary, _ = self.run_driver(remove_handoff=True)
        self.assertNotEqual(result.returncode, 0)
        self.assertEqual(final['failure'], 'RuntimeError: HTTP PostgreSQL tests failed')
        self.assertIsNone(summary)


if __name__ == '__main__':
    unittest.main()
