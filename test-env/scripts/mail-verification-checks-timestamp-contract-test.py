#!/usr/bin/env python3
# TEST_CASES: MAILMOD-T-122
"""Only the RFC3339 harness repair: no old cases, fixtures, or network."""
import importlib.util
import json
from fractions import Fraction
from pathlib import Path
import sys
import unittest

sys.dont_write_bytecode = True
ROOT = Path(__file__).resolve().parent
spec = importlib.util.spec_from_file_location(
    't122_timestamp_under_test', ROOT / 'server-mail-verification-checks-e2e.py')
m = importlib.util.module_from_spec(spec)
sys.modules[spec.name] = m
spec.loader.exec_module(m)


class T122TimestampContract(unittest.TestCase):
    def test_explicit_offsets_preserve_the_same_instant_and_nanoseconds(self):
        # Exact original R87 API values; their source evidence stays immutable.
        pairs = [
            ('2026-11-21T00:40:35.547245+08:00', '2026-11-20T16:40:35.547245Z'),
            ('2026-11-21T00:55:35.547245+08:00', '2026-11-20T16:55:35.547245Z'),
            ('2026-11-20T09:40:35.547245-07:00', '2026-11-20T16:40:35.547245Z'),
            ('2026-11-20T22:10:35.547245+05:30', '2026-11-20T16:40:35.547245Z'),
            ('2026-11-20T13:10:35.547245-03:30', '2026-11-20T16:40:35.547245Z'),
            ('2026-11-20T16:40:35+00:00', '2026-11-20T16:40:35Z'),
            ('2026-11-20T16:40:35-00:00', '2026-11-20T16:40:35Z'),
            ('2026-11-21T00:40:35.123456789+08:00', '2026-11-20T16:40:35.123456789Z'),
            ('2026-11-20T16:40:35.1Z', '2026-11-20T16:40:35.100000000Z'),
            ('2026-11-21T16:39:35+23:59', '2026-11-20T16:40:35Z'),
            ('2026-11-19T16:41:35-23:59', '2026-11-20T16:40:35Z'),
        ]
        for value, utc in pairs:
            with self.subTest(value=value):
                self.assertEqual(m.timestamp(value), m.timestamp(utc))
        with self.subTest(boundary='original-900-second-run'):
            self.assertEqual(m.timestamp(pairs[1][0]) - m.timestamp(pairs[0][0]), 900)
        with self.subTest(boundary='one-nanosecond-remains-distinct'):
            self.assertEqual(m.timestamp('2026-11-20T16:40:35.123456790Z') -
                             m.timestamp('2026-11-21T00:40:35.123456789+08:00'),
                             Fraction(1, 1000000000))

    def test_naive_malformed_nonfinite_and_invalid_calendar_values_are_refused(self):
        invalid = [None, True, 0, 1.5, float('inf'), float('nan'), [], {}, '',
            '2026-11-20T16:40:35', '2026-11-20', '2026-11-20 16:40:35Z',
            '2026-11-20t16:40:35z', '2026-11-20T16:40:35z',
            ' 2026-11-20T16:40:35Z', '2026-11-20T16:40:35Z\n',
            '2026-11-20T16:40:35Zjunk', '2026-11-20T16:40:35+0800',
            '2026-11-20T16:40:35+8:00', '2026-11-20T16:40:35+24:00',
            '2026-11-20T16:40:35-24:00', '2026-11-20T16:40:35+08:60',
            '2026-11-20T16:40:35-08:60', '2026-11-20T16:40:35+08:00:01',
            '2026-11-20T16:40:35.Z', '2026-11-20T16:40:35,1Z',
            '2026-11-20T16:40:35.1234567890Z', '2026-11-20T16:40:35.NaNZ',
            '2026-11-20T16:40:35.InfinityZ', '2026-11-20T24:00:00Z',
            '2026-11-20T16:60:35Z', '2026-11-20T16:40:60Z',
            '2026-02-29T16:40:35Z', '2026-13-20T16:40:35Z',
            '0000-11-20T16:40:35Z', '10000-11-20T16:40:35Z',
            '\uff12\uff10\uff12\uff16-11-20T16:40:35Z']
        for index, value in enumerate(invalid):
            with self.subTest(index=index):
                with self.assertRaises(m.a.GateError):
                    m.timestamp(value)

    def test_original_active_response_window_remains_exact(self):
        view = {'operation_id': 'verify-' + '1' * 32, 'version': 1,
                'enabled': False, 'can_enable': False}
        for finish, allowed in [
            ('2026-11-20T16:40:35.123456789Z', True),
            ('2026-11-20T16:41:05.123456789Z', True),
            ('2026-11-20T16:41:05.123456790Z', False),
            ('2026-11-20T16:40:35.123456788Z', False)]:
            with self.subTest(finish=finish):
                row = {'step': 'import', 'method': 'GET', 'path': '/api/setup/verification',
                    'status': 200, 'request': None,
                    'response': {'schema': 'anas.mail-verification-run/v1', 'verification': view},
                    'started_at': '2026-11-21T00:40:35.123456789+08:00',
                    'finished_at': finish, 'budget_seconds': 30}
                if allowed:
                    self.assertIs(m.view_from_response(row, view['operation_id']), view)
                else:
                    with self.assertRaisesRegex(m.a.GateError,
                                               'actual-request-completed-outside-original-window'):
                        m.view_from_response(row, view['operation_id'])


class CountedResult(unittest.TextTestResult):
    subcases_run = 0
    def addSubTest(self, test, subtest, error):
        self.subcases_run += 1
        super().addSubTest(test, subtest, error)


if __name__ == '__main__':
    runner = unittest.TextTestRunner(verbosity=2, resultclass=CountedResult)
    result = runner.run(unittest.defaultTestLoader.loadTestsFromTestCase(T122TimestampContract))
    print(json.dumps({'tests_run': result.testsRun, 'subcases_run': result.subcases_run,
        'failures': len(result.failures), 'errors': len(result.errors), 'skipped': len(result.skipped),
        'real_network_operations': 0, 'old_case_replayed': False, 'whole_T122_passed': False}))
    raise SystemExit(0 if result.wasSuccessful() else 1)
