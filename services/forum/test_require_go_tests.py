import json
import subprocess
import unittest
from unittest.mock import patch

from require_go_tests import CONTENT, SUITES, check


def event(action, package, test=None, **fields):
    row = dict(Action=action, Package=package, **fields)
    if test is not None:
        row['Test'] = test
    return json.dumps(row).encode() + b'\n'


def success(suite):
    package, names = SUITES[suite]
    data = event('start', package)
    for name in names:
        data += event('run', package, name) + event('pass', package, name)
    if suite == 'search':
        data += event('start', CONTENT[0]) + event('skip', *CONTENT)
    return data + event('pass', package)


class IntegrationGate(unittest.TestCase):
    def run_gate(self, suite, data, status=0):
        args = ['-count=1', '-race', './pkg', '-run', '^TestMySQL', '-timeout', '5m']
        result = subprocess.CompletedProcess([], status, data)
        with patch('require_go_tests.subprocess.run', return_value=result) as go:
            error = check(suite, args)
        self.assertEqual(go.call_args.args[0], ['go', 'test', '-json', *args])
        self.assertEqual(go.call_args.kwargs['stderr'], subprocess.DEVNULL)
        return error

    def test_all_required_and_no_matches(self):
        for suite, (package, names) in SUITES.items():
            with self.subTest(suite=suite):
                data = success(suite)
                self.assertIsNone(self.run_gate(suite, data))
                self.assertTrue(self.run_gate(suite, event('pass', package)))
                self.assertTrue(self.run_gate(suite, data.replace(event('pass', package), b'')))
                for name in names:
                    absent = data.replace(event('run', package, name) + event('pass', package, name), b'')
                    self.assertIn(name, self.run_gate(suite, absent))
                    skipped = data.replace(event('pass', package, name), event('skip', package, name))
                    self.assertTrue(self.run_gate(suite, skipped))

    def test_search_requires_mysql_in_the_right_package(self):
        package, _ = SUITES['search']
        name = 'TestMetarSearchMySQL'
        data = success('search').replace(event('run', package, name) + event('pass', package, name), b'')
        data += event('pass', CONTENT[0], name) + event('pass', package, name + 'Other')
        data += event('output', package, Output=f'--- PASS: {name} (0.01s)')
        self.assertIn(name, self.run_gate('search', data))
        self.assertTrue(self.run_gate('search', success('search') + event('skip', CONTENT[0], name)))

    def test_extra_child_skip_failure_and_incomplete_output(self):
        package, _ = SUITES['creators']
        data = success('creators')
        for action in ('skip', 'fail', 'run'):
            child = event(action, package, 'TestCreatorsMySQL/child')
            self.assertTrue(self.run_gate('creators', child + data))
        self.assertTrue(self.run_gate('creators', data + event('build-fail', package)))
        self.assertTrue(self.run_gate('creators', data, status=1))
        self.assertTrue(self.run_gate('creators', b''))
        error = self.run_gate('creators', data + b'not-json-private-detail')
        self.assertTrue(error)
        self.assertNotIn('private-detail', error)


if __name__ == '__main__':
    unittest.main()
