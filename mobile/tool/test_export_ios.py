"""Offline contract tests. No Apple services, signing material or macOS required."""
import contextlib
import datetime as dt
import io
import os
from pathlib import Path
import plistlib
import subprocess
import tempfile
import unittest
from unittest.mock import patch

import export_ios as ios

TEAM = 'EXAMPLE123'


class IOSExport(unittest.TestCase):
    def setUp(self):
        self.tmp = tempfile.TemporaryDirectory(prefix='ios export ')
        self.addCleanup(self.tmp.cleanup)
        self.root = Path(self.tmp.name)
        (self.root / 'pubspec.yaml').write_text('version: 1.2.3+9\n')
        # App ID prefix need not be the team ID.
        app_id = 'PREFIX1234.' + ios.BUNDLE
        self.info = {'CFBundleIdentifier': ios.BUNDLE, 'CFBundleSupportedPlatforms': ['iPhoneOS'],
                     'CFBundleShortVersionString': '1.2.3', 'CFBundleVersion': '9'}
        self.signed = {'application-identifier': app_id, 'com.apple.developer.team-identifier': TEAM,
                       'aps-environment': 'production', 'keychain-access-groups': [app_id],
                       'com.apple.developer.associated-domains': ['applinks:metarhub.com']}
        self.profile = {'ApplicationIdentifierPrefix': ['PREFIX1234'], 'TeamIdentifier': [TEAM],
                        'Entitlements': {'application-identifier': app_id, 'beta-reports-active': True},
                        'ExpirationDate': dt.datetime(2099, 1, 1)}
        self.commands = []
        self.new_files = 1
        self.output = io.StringIO()

    def run_fake(self, *args, capture=False):
        self.commands.append(args)
        if args[0] == 'xcodebuild' and '-version' in args:
            return b'Xcode 26.2\nBuild version fixture'
        if '-exportArchive' in args:
            self.options = plistlib.loads(args[args.index('-exportOptionsPlist') + 1].read_bytes())
            out = args[args.index('-exportPath') + 1]
            out.mkdir()
            for i in range(self.new_files):
                (out / f'fixture-{i}.ipa').write_bytes(b'fixture')
        if args[0] == 'ditto':
            app = Path(args[-1]) / 'Payload' / 'Runner.app'
            app.mkdir(parents=True)
            (app / 'Info.plist').write_bytes(plistlib.dumps(self.info))
        if args[0] == 'codesign' and '--display' in args:
            return plistlib.dumps(self.signed)
        if args[0] == 'security':
            return plistlib.dumps(self.profile)

    def simulate(self, mode, **kwargs):
        with patch.object(ios, 'ROOT', self.root), patch.object(ios.sys, 'platform', 'darwin'), \
                patch.object(ios.shutil, 'which', return_value='/mock/flutter'), \
                patch.object(ios, 'run', side_effect=self.run_fake), patch.dict(os.environ), \
                contextlib.redirect_stdout(self.output):
            return ios.export(mode, TEAM, **kwargs)

    def test_runner_bundle_matches(self):
        project = (ios.ROOT / 'ios/Runner.xcodeproj/project.pbxproj').read_text(encoding='utf-8')
        self.assertEqual(project.count('PRODUCT_BUNDLE_IDENTIFIER = ' + ios.BUNDLE + ';'), 3)
        self.assertRegex(ios.version(ios.ROOT)[1], r'^[1-9][0-9]*$')

    def test_invalid_inputs_do_not_start_a_build(self):
        with patch.object(ios, 'run') as run:
            for mode, team, number in [('enterprise', TEAM, '1'), ('testflight', 'invalid', '1'),
                                       ('testflight', TEAM, '0'), ('ad-hoc', TEAM, '-1')]:
                with self.assertRaises(ValueError):
                    ios.export(mode, team, number)
            run.assert_not_called()

    def test_unsupported_host_stops_before_apple_tools(self):
        with patch.object(ios.sys, 'platform', 'win32'), patch.object(ios, 'run') as run:
            with self.assertRaisesRegex(ValueError, 'Mac'):
                ios.export('testflight', TEAM)
            run.assert_not_called()

    def test_testflight_export_only(self):
        result = self.simulate('testflight')
        self.assertEqual(result.name, 'METAR-1.2.3-9-testflight.ipa')
        self.assertEqual(self.options['method'], 'app-store-connect')
        self.assertEqual(self.options['destination'], 'export')
        self.assertEqual(self.options['teamID'], TEAM)
        self.assertFalse(self.options['manageAppVersionAndBuildNumber'])
        self.assertTrue(all('-allowProvisioningUpdates' not in c for c in self.commands))
        self.assertTrue(any('--verify' in c and '--strict' in c for c in self.commands))
        self.assertEqual(list(self.root.rglob('*.ipa')), [result])
        self.assertEqual(list(self.root.rglob('*.plist')), [])

    def test_device_export_and_explicit_provisioning(self):
        self.profile['Entitlements'].pop('beta-reports-active')
        self.profile['ProvisionedDevices'] = ['device-one', 'device-two']
        self.info['CFBundleVersion'] = '12'
        result = self.simulate('ad-hoc', number='12', updates=True)
        self.assertEqual(result.name, 'METAR-1.2.3-12-ad-hoc.ipa')
        self.assertEqual(self.options['method'], 'release-testing')
        self.assertEqual(self.options['destination'], 'export')
        self.assertEqual(sum('-allowProvisioningUpdates' in c for c in self.commands), 2)
        self.assertTrue(any('--build-number=12' in c for c in self.commands))
        self.assertNotIn('device-one', self.output.getvalue())
        self.assertIn('2 台', self.output.getvalue())

    def test_no_stale_or_ambiguous_output(self):
        first = self.simulate('testflight')
        for self.new_files in (0, 2):
            with self.assertRaises(ValueError):
                self.simulate('testflight')
            self.assertEqual(list(self.root.rglob('*.ipa')), [first])

    def test_reject_cross_channel_profiles(self):
        with self.assertRaises(ValueError):
            self.simulate('ad-hoc')
        self.profile['ProvisionedDevices'] = ['fixture']
        with self.assertRaises(ValueError):
            self.simulate('testflight')
        self.assertEqual(list(self.root.rglob('*.ipa')), [])

    def test_reject_bad_signing_and_version(self):
        for target, change in [
            (self.signed, {'get-task-allow': True}), (self.signed, {'aps-environment': 'development'}),
            (self.signed, {'keychain-access-groups': []}), (self.signed, {'application-identifier': 'wrong'}),
            (self.signed, {'com.apple.developer.associated-domains': []}),
            (self.profile, {'TeamIdentifier': ['OTHER']}), (self.profile, {'ProvisionsAllDevices': True}),
            (self.profile, {'ExpirationDate': dt.datetime(2000, 1, 1)}),
            (self.info, {'CFBundleSupportedPlatforms': ['iPhoneSimulator']}), (self.info, {'CFBundleVersion': '8'}),
        ]:
            with self.subTest(field=list(change)), patch.dict(target, change), self.assertRaises(ValueError):
                self.simulate('testflight')
        self.assertEqual(list(self.root.rglob('*.ipa')), [])

    def test_failed_codesign_cannot_leave_a_delivery(self):
        run = self.run_fake

        def fail_verify(*args, **kwargs):
            if '--verify' in args:
                raise subprocess.CalledProcessError(1, args)
            return run(*args, **kwargs)

        self.run_fake = fail_verify
        with self.assertRaises(subprocess.CalledProcessError):
            self.simulate('testflight')
        self.assertEqual(list(self.root.rglob('*.ipa')), [])


if __name__ == '__main__':
    unittest.main()
