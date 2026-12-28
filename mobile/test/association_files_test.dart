import 'dart:io';

import 'package:flutter_test/flutter_test.dart';

import '../tool/association_files.dart';

void main() {
  final fingerprint = List.filled(32, 'ab').join(':');
  test(
    'link declarations match both app targets and restrict iOS to posts',
    () {
      final files = associations('EXAMPLE123', fingerprint);
      final apple = files['apple-app-site-association'] as Map;
      final details = apple['applinks']['details'].single;
      final android = (files['assetlinks.json'] as List).single['target'];
      final app = android['package_name'];
      expect(details['appIDs'], ['EXAMPLE123.$app']);
      expect(details['components'].last, {'/': '/questions/*'});
      for (final editor in ['ask', 'add']) {
        expect(
          details['components'],
          contains(equals({'/': '/questions/$editor', 'exclude': true})),
        );
      }
      expect(android['sha256_cert_fingerprints'], [fingerprint.toUpperCase()]);
      expect(
        File('android/app/build.gradle.kts').readAsStringSync(),
        contains('applicationId = "$app"'),
      );
      expect(
        File('ios/Runner.xcodeproj/project.pbxproj').readAsStringSync(),
        contains('PRODUCT_BUNDLE_IDENTIFIER = $app;'),
      );
      expect(
        File('android/app/src/main/AndroidManifest.xml').readAsStringSync(),
        contains('android:pathPrefix="/questions/"'),
      );
    },
  );
  test('malformed association identifiers are rejected before writing', () {
    expect(
      () => associations('NOT.A.TEAM', fingerprint),
      throwsFormatException,
    );
    expect(
      () => associations('EXAMPLE123', '$fingerprint:00'),
      throwsFormatException,
    );
    expect(() => associations('EXAMPLE123', 'ab:cd:ef'), throwsFormatException);
  });
}
