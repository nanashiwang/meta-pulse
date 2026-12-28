#!/usr/bin/env python3
"""Export a local IPA using the signed-in Mac's Xcode team. Never upload it."""
import argparse
import datetime as dt
import os
from pathlib import Path
import plistlib
import re
import shutil
import subprocess
import sys
import tempfile

ROOT = Path(__file__).resolve().parents[1]
BUNDLE = 'com.metarhub.community'
METHODS = {'testflight': 'app-store-connect', 'ad-hoc': 'release-testing'}


def require(condition, message):
    if not condition:
        raise ValueError(message)


def version(root):
    text = (root / 'pubspec.yaml').read_text(encoding='utf-8')
    match = re.search(r'^version:\s*([0-9]+\.[0-9]+\.[0-9]+)\+([1-9][0-9]*)\s*$', text, re.M)
    require(match, 'pubspec.yaml 需要完整版本号和构建号。')
    return match.groups()


def options(mode, team):
    require(mode in METHODS, '只允许 testflight 或 ad-hoc。')
    require(re.fullmatch(r'[A-Z0-9]{10}', team), '请填写十位 Apple Developer Team ID，不要输入账号或密码。')
    return {
        'method': METHODS[mode], 'destination': 'export', 'signingStyle': 'automatic',
        'teamID': team, 'manageAppVersionAndBuildNumber': False,
    }


def check_distribution(info, signed, profile, mode, team, release, number):
    """Check the exported app, not the pre-export development archive."""
    require(info.get('CFBundleIdentifier') == BUNDLE and 'iPhoneOS' in info.get('CFBundleSupportedPlatforms', []),
            '导出包不是预期的 iOS 真机应用。')
    require((info.get('CFBundleShortVersionString'), info.get('CFBundleVersion')) == (release, number),
            '导出版本或构建号不符。')
    allowed = profile.get('Entitlements', {})
    app_id = signed.get('application-identifier', '')
    require(team in profile.get('TeamIdentifier', []) and signed.get('com.apple.developer.team-identifier') == team,
            '签名团队不匹配。')
    # Older App ID prefixes can differ from the Team ID.
    require(app_id == allowed.get('application-identifier') and
            any(app_id == prefix + '.' + BUNDLE for prefix in profile.get('ApplicationIdentifierPrefix', [])),
            '签名的 App ID 与描述文件不匹配。')
    expires = profile.get('ExpirationDate')
    require(isinstance(expires, dt.datetime) and expires.replace(tzinfo=dt.timezone.utc) > dt.datetime.now(dt.timezone.utc),
            '描述文件缺失有效期或已过期。')
    require(not signed.get('get-task-allow') and not allowed.get('get-task-allow') and not profile.get('ProvisionsAllDevices'),
            '不能交付开发调试包或企业包。')
    require(signed.get('aps-environment') == 'production' and
            'applinks:metarhub.com' in signed.get('com.apple.developer.associated-domains', []) and
            app_id in signed.get('keychain-access-groups', []),
            '请在 Xcode 核对推送、关联域名和钥匙串权限。')
    if mode == 'ad-hoc':
        devices = profile.get('ProvisionedDevices')
        require(isinstance(devices, list) and devices, 'Ad Hoc 描述文件没有已登记设备。')
        return len(devices)  # Do not print or persist device identifiers.
    require('ProvisionedDevices' not in profile and allowed.get('beta-reports-active') is True,
            '不是 App Store Connect 分发描述文件。')
    return 0


def run(*args, capture=False):
    # Never echo a command line, a provisioning profile or entitlements.
    return subprocess.run(args, cwd=ROOT, check=True, stdout=subprocess.PIPE if capture else None).stdout


def verify(ipa, mode, team, release, number):
    with tempfile.TemporaryDirectory(prefix='metar-verify-') as tmp:
        run('ditto', '-x', '-k', ipa, tmp)
        apps = list((Path(tmp) / 'Payload').glob('*.app'))
        require(len(apps) == 1, 'IPA 内未找到唯一的应用。')
        app = apps[0]
        run('codesign', '--verify', '--deep', '--strict', app)
        info = plistlib.loads((app / 'Info.plist').read_bytes())
        signed = plistlib.loads(run('codesign', '--display', '--entitlements', '-', '--xml', app, capture=True))
        profile = plistlib.loads(run('security', 'cms', '-D', '-i', app / 'embedded.mobileprovision', capture=True))
        return check_distribution(info, signed, profile, mode, team, release, number)


def export(mode, team, number=None, updates=False):
    config = options(mode, team)
    release, default_number = version(ROOT)
    number = default_number if number is None else number
    require(re.fullmatch(r'[1-9][0-9]*', number), '构建号必须是正整数。')
    require(sys.platform == 'darwin', '需要安装 Xcode 26+、iOS SDK 和 Flutter 的 Mac。没有生成 IPA。')
    require(shutil.which('flutter'), '未找到 Flutter，请先配置 PATH。')
    xcode = run('xcodebuild', '-version', capture=True)
    major = re.search(rb'Xcode (\d+)', xcode)
    require(major and int(major[1]) >= 26, '请先选择 Xcode 26 或更高版本。')
    run('xcrun', '--sdk', 'iphoneos', '--show-sdk-version')
    # Match the project's locked hosted source on a fresh Mac. Do not rewrite
    # a user's configuration or fall back to an unlocked dependency resolution.
    os.environ.setdefault('PUB_HOSTED_URL', 'https://pub.flutter-io.cn')
    run('flutter', 'pub', 'get', '--enforce-lockfile')
    run('flutter', 'analyze', '--no-pub')
    run('flutter', 'test', '--no-pub')
    # Prepare Swift packages and Flutter's generated settings; Xcode signs below.
    run('flutter', 'build', 'ios', '--config-only', '--release', '--no-pub', '--no-codesign',
        '--build-name=' + release, '--build-number=' + number)
    out = ROOT / 'build' / 'ios-testing'
    out.mkdir(parents=True, exist_ok=True)
    # Never pick a previous IPA if an archive succeeds but the export fails.
    batch = Path(tempfile.mkdtemp(prefix=mode + '-', dir=out))
    archive = batch / 'Runner.xcarchive'
    allow = ['-allowProvisioningUpdates'] if updates else []
    run('xcodebuild', '-quiet', '-workspace', 'ios/Runner.xcworkspace', '-scheme', 'Runner',
        '-configuration', 'Release', '-destination', 'generic/platform=iOS', '-archivePath', archive,
        *allow, 'DEVELOPMENT_TEAM=' + team, 'CODE_SIGN_STYLE=Automatic', 'archive')
    with tempfile.TemporaryDirectory(dir=batch) as stage:
        plist = Path(stage) / 'ExportOptions.plist'
        plist.write_bytes(plistlib.dumps(config))
        folder = Path(stage) / 'export'
        run('xcodebuild', '-quiet', '-exportArchive', '-archivePath', archive, '-exportPath', folder,
            '-exportOptionsPlist', plist, *allow)
        packages = list(folder.glob('*.ipa'))
        require(len(packages) == 1, '本次导出未生成唯一的 IPA，不能交付。')
        count = verify(packages[0], mode, team, release, number)
        final = batch / f'METAR-{release}-{number}-{mode}.ipa'
        packages[0].rename(final)
    print(f'签名及分发类型检查通过：{final}')
    if mode == 'ad-hoc':
        print(f'仅供描述文件内的 {count} 台设备安装。分发前请核对测试手机已登记。')
    else:
        print('这是供上传的 IPA，不能直接安装。请用 Transporter 上传后在 TestFlight 邀请测试者。')
    return final


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('mode', choices=METHODS)
    parser.add_argument('--team', required=True, help='Apple Developer Team ID')
    parser.add_argument('--build-number', help='Override the positive build number from pubspec.yaml')
    parser.add_argument('--allow-provisioning-updates', action='store_true',
                        help='Allow Xcode to contact Apple to manage signing assets for this build')
    args = parser.parse_args()
    try:
        export(args.mode, args.team, args.build_number, args.allow_provisioning_updates)
    except subprocess.CalledProcessError as error:
        print(f'{error.cmd[0]} 失败，未交付新包。请检查上方本机诊断。', file=sys.stderr)
        return 1
    except (OSError, ValueError, plistlib.InvalidFileException) as error:
        print(f'未交付新包：{error}', file=sys.stderr)
        return 1
    return 0


if __name__ == '__main__':
    sys.exit(main())
