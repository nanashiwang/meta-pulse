import 'dart:convert';
import 'dart:io';

// Public identifiers only. This tool has no network or deployment step.
const _app = 'com.metarhub.community';

Map<String, Object> associations(String prefix, String sha256) {
  if (!RegExp(r'^[A-Z0-9]{10}$').hasMatch(prefix) ||
      !RegExp(r'^([0-9a-fA-F]{2}:){31}[0-9a-fA-F]{2}$').hasMatch(sha256)) {
    throw const FormatException(
      'Expected the App ID prefix and a colon-separated SHA-256 certificate fingerprint.',
    );
  }
  return {
    'apple-app-site-association': {
      'applinks': {
        'details': [
          {
            'appIDs': ['$prefix.$_app'],
            'components': [
              for (final path in ['ask', 'add']) ...[
                {'/': '/questions/$path', 'exclude': true},
                {'/': '/questions/$path/*', 'exclude': true},
              ],
              {'/': '/questions/*'},
            ],
          },
        ],
      },
    },
    'assetlinks.json': [
      {
        'relation': ['delegate_permission/common.handle_all_urls'],
        'target': {
          'namespace': 'android_app',
          'package_name': _app,
          'sha256_cert_fingerprints': [sha256.toUpperCase()],
        },
      },
    ],
  };
}

void main(List<String> args) {
  if (args.length != 2) {
    stderr.writeln(
      'usage: dart tool/association_files.dart APP_ID_PREFIX RELEASE_CERT_SHA256',
    );
    exitCode = 64;
    return;
  }
  try {
    final files = associations(args.first, args.last);
    final build = Directory('build')..createSync();
    final output = build.createTempSync('associations-');
    for (final entry in files.entries) {
      final json = const JsonEncoder.withIndent('  ').convert(entry.value);
      File('${output.path}/${entry.key}').writeAsStringSync('$json\n');
    }
    stdout.writeln('Local candidates only: ${output.path}');
  } on FormatException catch (error) {
    stderr.writeln(error.message);
    exitCode = 64;
  }
}
