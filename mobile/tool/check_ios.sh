#!/usr/bin/env bash
# Unsigned preflight only. Never selects an Apple team, signs or uploads an archive.
set -euo pipefail
cd "$(dirname "$0")/.."
case "${1:-device}" in
  device) args=(--release --no-codesign) ;;
  simulator) args=(--debug --simulator) ;;
  *) echo 'usage: bash tool/check_ios.sh [device|simulator]' >&2; exit 64 ;;
esac
if [[ $(uname -s) != Darwin ]]; then
  echo 'This check needs a Mac with Xcode and the iOS SDK.' >&2
  exit 1
fi
xcodebuild -version
xcrun --sdk iphoneos --show-sdk-version
flutter --version
plutil -lint ios/Runner/{Info.plist,PrivacyInfo.xcprivacy,Runner.entitlements} ios/Flutter/AppFrameworkInfo.plist
# Use the source in the checked-in lock on a local Mac. Hosted CI normalizes
# the source to pub.dev in its disposable checkout before resolving packages.
export PUB_HOSTED_URL="${PUB_HOSTED_URL:-https://pub.flutter-io.cn}"
flutter pub get --enforce-lockfile
dart format --output=none --set-exit-if-changed lib test tool
flutter analyze --no-pub
flutter test --no-pub --concurrency=2 -r expanded
flutter build ios --no-pub "${args[@]}"
