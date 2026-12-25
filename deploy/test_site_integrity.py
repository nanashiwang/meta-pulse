"""Exercise the updater with synthetic inputs only; no running Docker required."""
import copy
import hashlib
from pathlib import Path
import subprocess
import sys
import tempfile
import unittest
from unittest.mock import patch

import site_integrity as guard


class IntegrityTest(unittest.TestCase):
    def setUp(self):
        temporary = tempfile.TemporaryDirectory()
        self.addCleanup(temporary.cleanup)
        self.root = Path(temporary.name)
        self.rev = 'a'*40
        self.model = {'name': 'fixture', 'services': {}, 'secrets': {}, 'volumes': {'files': {'name': 'saved'}}}
        self.pins = {}
        for name in guard.COMPONENTS:
            source = self.root / name
            source.write_bytes(('opaque-'+name).encode())
            self.pins[name] = hashlib.sha256(source.read_bytes()).hexdigest()
            self.model['secrets'][name] = {'file': str(source)}
            self.model['services'][name] = {
                'image': name+':local', 'pull_policy': 'never',
                'build': {'args': {'SITE_PATCH_SHA256': self.pins[name]},
                          'secrets': [{'source': name, 'target': 'site_patch'}]}}
        self.file = self.root / 'gateway.conf'
        self.file.write_text('fixture')
        self.model['services']['gateway'] = {'volumes': [
            {'type': 'bind', 'source': str(self.file), 'target': '/extra', 'read_only': True}]}
        self.model['services']['forum']['volumes'] = [{'source':'files', 'target':'/data', 'type':'volume'}]
        self.live = [('forum', self.pins['forum'], self.rev, [
            {'Type': 'volume', 'Destination': '/data', 'Name': 'saved', 'RW': True}]),
            ('pulse-api', self.pins['pulse-api'], self.rev, []),
            ('gateway', '', '', [{'Type':'bind', 'Destination':'/extra', 'Source':str(self.file), 'RW':False}])]

    def verify(self, phase='candidate', model=None, skip=False, live=None, labels=None):
        def inspect(*args):
            self.assertEqual(args[:2], ('image', 'inspect'))
            return labels or self.pins[args[-1].split(':')[0]]+' '+self.rev
        with patch.object(guard, 'containers', return_value=self.live if live is None else live), \
                patch.object(guard, 'docker', side_effect=inspect):
            guard.verify(model or self.model, phase, self.rev, skip)

    def test_ordinary_and_extended_updates(self):
        plain = {'name':'fixture','services':{'forum':{},'pulse-api':{}}}
        for phase in ('inputs', 'candidate', 'installed'):
            self.verify(phase)
            self.verify(phase, plain, live=[], skip=True)
        with self.assertRaises(guard.Incomplete):
            self.verify(skip=True)

    def test_missing_overlay_or_half_configured_extension(self):
        for name in guard.COMPONENTS:
            for key in ('build','image','pull_policy'):
                model = copy.deepcopy(self.model)
                del model['services'][name][key]
                with self.subTest(name=name,key=key), self.assertRaises(guard.Incomplete):
                    self.verify('inputs', model)
        self.model['services']['forum']['image'] = 'pulse-api:local'
        with self.assertRaises(guard.Incomplete):
            self.verify()

    def test_missing_or_replaced_input_fails_even_on_a_build_cache_hit(self):
        source = self.root/'forum'
        source.write_text('changed')
        with self.assertRaises(guard.Incomplete):
            self.verify('inputs')
        source.unlink()
        with self.assertRaises(guard.Incomplete):
            self.verify()

    def test_missing_gateway_or_changed_mount_or_attachment_volume(self):
        for change in ('gateway','target','source','access','volume'):
            model = copy.deepcopy(self.model)
            mount = model['services']['gateway']['volumes'][0]
            if change == 'gateway': del model['services']['gateway']
            if change == 'target': mount['target'] = '/elsewhere'
            if change == 'source': mount['source'] = str(self.root/'forum')
            if change == 'access': mount['read_only'] = False
            if change == 'volume': model['volumes']['files']['name'] = 'empty'
            with self.subTest(change=change), self.assertRaises(guard.Incomplete):
                self.verify('inputs', model)
        self.file.write_bytes(b'')
        with self.assertRaises(guard.Incomplete):
            self.verify('inputs')

    def test_plain_stale_or_wrong_candidate_and_partial_rollout(self):
        for data in ('unlabelled', self.pins['forum']+' old', self.pins['pulse-api']+' '+self.rev):
            with self.assertRaises(guard.Incomplete):
                self.verify(labels=data)
        with self.assertRaises(guard.Incomplete):
            self.verify('installed',live=self.live[1:])
        for change in [('forum', '', self.rev, self.live[0][3]),
                       ('forum', self.pins['forum'], 'old', self.live[0][3]),
                       ('forum', self.pins['forum'], self.rev, [])]:
            with self.assertRaises(guard.Incomplete):
                self.verify('installed',live=[change,*self.live[1:]])
        with self.assertRaises(guard.Incomplete):
            self.verify('installed',live=self.live[:2])
        with self.assertRaises(guard.Incomplete):
            self.verify('installed',live=[*self.live[:2],('gateway','','',[])])

    def test_stopped_containers_are_checked_but_one_off_jobs_are_not(self):
        rows = 'a1\tforum\tFalse\nb2\tforum\tTrue\nc3\tmysql\tFalse\n'
        with patch.object(guard,'docker',side_effect=[rows, '\told\t[]']) as docker:
            self.assertEqual(list(guard.containers('fixture')), [('forum','','old',[])])
            self.assertIn('-a', docker.call_args_list[0].args)

    def test_malformed_model_fails_without_echoing_configuration(self):
        r = subprocess.run([sys.executable, guard.__file__, 'candidate', self.rev, '0'],
                           input='{"services": {"unrelated": "DO_NOT_PRINT"}}', capture_output=True, text=True)
        self.assertNotEqual(r.returncode, 0)
        self.assertNotIn('DO_NOT_PRINT',r.stdout+r.stderr)
        self.assertNotIn('Traceback',r.stderr)


if __name__ == '__main__':
    unittest.main()
