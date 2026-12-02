#!/usr/bin/env python3
# TEST_CASES: MAILMOD-T-122
"""One local regression for the selected generated T122 pre-stop helper.

Only the real helper's regular/sha definitions and original inventory loop are
evaluated. No helper top level, guest operation, subprocess, archive or secret
is opened. All file data is synthetic and ownership is represented by lstat.
"""
from pathlib import Path
import argparse
import ast
import hashlib
import stat
import tempfile
import types
import unittest
from unittest import mock

HELPER_SOURCE = None
HELPER_SHA256 = None


class GeneratedPrestopServiceTokenContract(unittest.TestCase):
    def test_exact_inventory_service_token_and_stable_private_reads(self):
        source = HELPER_SOURCE.read_bytes()
        self.assertEqual(hashlib.sha256(source).hexdigest(), HELPER_SHA256)
        tree = ast.parse(source, filename=str(HELPER_SOURCE))
        functions = [n for n in tree.body
                     if isinstance(n, ast.FunctionDef) and n.name in {'regular', 'sha'}]
        self.assertEqual({n.name for n in functions}, {'regular', 'sha'})
        inventory_loops = [n for n in ast.walk(tree) if isinstance(n, ast.For)
                           and isinstance(n.iter, ast.Subscript)
                           and isinstance(n.iter.value, ast.Name)
                           and n.iter.value.id == 'inventory'
                           and isinstance(n.iter.slice, ast.Constant)
                           and n.iter.slice.value == 'files']
        self.assertEqual(len(inventory_loops), 1)
        wrapper = ast.parse('def verify_original_inventory():\n    pass\n').body[0]
        wrapper.body = [inventory_loops[0]]
        module = ast.fix_missing_locations(ast.Module(body=functions + [wrapper],
                                                      type_ignores=[]))
        with tempfile.TemporaryDirectory(prefix='anas-prestop-token-contract-') as temporary:
            scope = Path(temporary).resolve() / 'guest'
            case = scope / 'cui/r1'
            token = case / 'private/full/credentials/mail-cui/token'
            ordinary = case / 'private/ordinary.json'
            adjacent = case / 'private/other/credentials/mail-cui/token'
            token.parent.mkdir(mode=0o700, parents=True)
            adjacent.parent.mkdir(mode=0o700, parents=True)
            payload = b'synthetic private pre-stop contract fixture\n'
            for path in [token, ordinary, adjacent]:
                path.write_bytes(payload)
                path.chmod(0o600)
            namespace = {'Path': Path, 'stat': stat, 'hashlib': hashlib,
                         'scope': scope, 'case': case, 'job': scope / 't122-owner-r1',
                         'stage': scope / 'inputs/t122-runner-r1', 'inventory': None}
            exec(compile(module, str(HELPER_SOURCE) + '#original-inventory-contract',
                         'exec'), namespace)
            original_lstat = Path.lstat
            original_read = Path.read_bytes
            fields = ('st_dev', 'st_ino', 'st_size', 'st_mtime_ns', 'st_ctime_ns',
                      'st_uid', 'st_gid', 'st_mode', 'st_nlink')

            def check(path, uid, gid, mode, nlink=1, accepted=False,
                      direct_opt_in=None, mutate_after_read=None, kind=stat.S_IFREG):
                after = False

                def metadata(current, *args, **kwargs):
                    value = original_lstat(current, *args, **kwargs)
                    if current != path:
                        return value
                    actual = {key: getattr(value, key) for key in fields}
                    actual.update(st_uid=uid, st_gid=gid, st_mode=kind | mode,
                                  st_nlink=nlink)
                    if after and mutate_after_read:
                        actual.update(mutate_after_read)
                    return types.SimpleNamespace(**actual)

                def content(current, *args, **kwargs):
                    nonlocal after
                    data = original_read(current, *args, **kwargs)
                    if current == path:
                        after = True
                    return data

                namespace['inventory'] = {'files': [{
                    'path': path.relative_to('/').as_posix(), 'bytes': len(payload),
                    'sha256': hashlib.sha256(payload).hexdigest()}]}

                def operation():
                    if direct_opt_in is None:
                        return namespace['verify_original_inventory']()
                    return namespace['regular'](path, allow_service_token=direct_opt_in)

                with mock.patch.object(Path, 'lstat', metadata), \
                     mock.patch.object(Path, 'read_bytes', content):
                    if accepted:
                        result = operation()
                        if direct_opt_in is not None:
                            self.assertEqual(result, payload)
                    else:
                        with self.assertRaises(AssertionError):
                            operation()

            cases = [
                ('exact-service-token', token, 65532, 65532, 0o400, 1, True),
                ('ordinary-root-private', ordinary, 0, 0, 0o600, 1, True),
                ('root-owned-service-token', token, 0, 0, 0o600, 1, False),
                ('wrong-service-uid', token, 0, 65532, 0o400, 1, False),
                ('wrong-service-gid', token, 65532, 0, 0o400, 1, False),
                ('writable-service-token', token, 65532, 65532, 0o600, 1, False),
                ('group-readable-service-token', token, 65532, 65532, 0o440, 1, False),
                ('linked-service-token', token, 65532, 65532, 0o400, 2, False),
                ('adjacent-service-owned-file', adjacent, 65532, 65532, 0o400, 1, False),
                ('ordinary-service-owned-file', ordinary, 65532, 65532, 0o400, 1, False),
                ('ordinary-root-wrong-private-mode', ordinary, 0, 0, 0o400, 1, False),
            ]
            for label, path, uid, gid, mode, nlink, accepted in cases:
                with self.subTest(case=label):
                    check(path, uid, gid, mode, nlink, accepted)
            with self.subTest(case='default-reader-does-not-opt-in'):
                check(token, 65532, 65532, 0o400, direct_opt_in=False)
            with self.subTest(case='opt-in-cannot-select-another-path'):
                check(adjacent, 65532, 65532, 0o400, direct_opt_in=True)
            with self.subTest(case='directory-is-not-a-token'):
                check(token, 65532, 65532, 0o400, kind=stat.S_IFDIR)
            link = token.with_name('token-link')
            link.symlink_to(token)
            with self.subTest(case='symlink-is-not-a-token'):
                check(link, 65532, 65532, 0o400)
            before = original_lstat(token)
            mutations = {
                'st_dev': before.st_dev + 1, 'st_ino': before.st_ino + 1,
                'st_size': before.st_size + 1, 'st_mtime_ns': before.st_mtime_ns + 1,
                'st_ctime_ns': before.st_ctime_ns + 1,
                'st_uid': 0, 'st_gid': 0, 'st_mode': stat.S_IFREG | 0o600, 'st_nlink': 2,
            }
            for field, changed in mutations.items():
                with self.subTest(case='changed-during-read-' + field):
                    check(token, 65532, 65532, 0o400,
                          mutate_after_read={field: changed})


def main():
    global HELPER_SOURCE, HELPER_SHA256
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--helper-source', type=Path, required=True)
    parser.add_argument('--sha256', required=True)
    args = parser.parse_args()
    HELPER_SOURCE = args.helper_source
    HELPER_SHA256 = args.sha256
    assert HELPER_SOURCE.is_absolute() and HELPER_SOURCE.resolve() == HELPER_SOURCE
    assert HELPER_SOURCE.is_file() and not HELPER_SOURCE.is_symlink()
    assert len(HELPER_SHA256) == 64 and set(HELPER_SHA256) <= set('0123456789abcdef')
    suite = unittest.TestSuite([GeneratedPrestopServiceTokenContract(
        'test_exact_inventory_service_token_and_stable_private_reads')])
    return 0 if unittest.TextTestRunner(verbosity=2).run(suite).wasSuccessful() else 1


if __name__ == '__main__':
    raise SystemExit(main())
