#!/usr/bin/env python3
# TEST_CASES: GPD-T-031
"""Small input/guard tests; real release acceptance needs the marked VM."""
import importlib.util
from pathlib import Path
import unittest
from unittest.mock import patch


spec = importlib.util.spec_from_file_location('release_identity', Path(__file__).with_name('verify-release-identity.py'))
identity = importlib.util.module_from_spec(spec)
spec.loader.exec_module(identity)


class ReleaseIdentityFixtureTests(unittest.TestCase):
    def test_admission_groups_are_disjoint(self):
        text = Path(identity.__file__).read_text()
        self.assertIn("{'APP_gopeed': 'alice', 'APP_all': 'bob', 'Admins': 'o_brien'}", text)
        self.assertIn("authenticate('o_brien', http.cookiejar.CookieJar(), True)", text)
        self.assertIn("members.decode().splitlines() != [person]", text)
        self.assertNotIn('Domain Admins', text)

    def test_nonroot_refused_before_any_command(self):
        with patch.object(identity.os, 'geteuid', return_value=1000), patch.object(identity.subprocess, 'run') as run:
            with self.assertRaises(SystemExit):
                identity.main()
            run.assert_not_called()

    def test_native_form_keeps_hidden_challenge_and_exact_action(self):
        parser = identity.LoginForm()
        parser.feed('<form action="/oauth2/authorize?a=b&amp;c=d"><input type="hidden" name="token" value="opaque&amp;exact">'
                    '<input name="user"><input name="password" type="password"><input name="remember" type="checkbox">'
                    '<input name="lmAuth" type="radio" checked value="1_Password"></form>')
        self.assertEqual(parser.forms, [{'action': '/oauth2/authorize?a=b&c=d',
                                        'fields': {'token': 'opaque&exact', 'user': '', 'password': '', 'lmAuth': '1_Password'}}])

    def test_guards_precede_guest_mutations(self):
        text = Path(__file__).with_name('native-gopeed-identity-release-guest.sh').read_text()
        guards, boundary, _ = text.partition('mkdir -p /fixture/docker')
        self.assertTrue(boundary)
        for guard in ['test "$(id -u)" = 0', 'test "$(uname -m)" = x86_64',
                      'anas_fileaccess_fixture=1 /proc/cmdline', 'anas-fa-native-*',
                      'test ! -e /fixture', 'test ! -e /run/docker.sock', 'sha256sum -c --strict checksums.sha256']:
            self.assertIn(guard, guards)
        self.assertIn('--data-root=/fixture/docker', text)
        self.assertIn('release archive changed', text)
        self.assertIn('release image identity mismatch', text)
        self.assertNotIn('docker import', text)

    def test_directory_return_route_and_single_ca_input(self):
        # Source guard only. Installed acceptance separately checks actual
        # DC routes, IAM-side DNS/TCP and both strict TLS paths before login.
        text = Path(__file__).with_name('verify-release-identity.py').read_text()
        self.assertIn("run('network', 'create', '--subnet=172.28.201.0/24', ad_network)", text)
        self.assertNotIn("run('network', 'create', '--internal'", text)
        self.assertIn("(certs/'anas-internal-ca.crt').write_bytes((trust/'ca.crt').read_bytes())", text)
        self.assertIn("(certs/'trust.pem').write_bytes(combined)", text)
        self.assertIn("'directory_routes': json.loads(routes.stdout)", text)
        self.assertIn("verify=>'require'", text)


if __name__ == '__main__':
    unittest.main()
