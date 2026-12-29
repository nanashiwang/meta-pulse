import 'dart:convert';

import 'package:flutter_test/flutter_test.dart';
import 'package:http/http.dart' as http;
import 'package:http/testing.dart';
import 'package:metar_community/connect.dart';
import 'package:metar_community/core.dart';

void main() {
  test(
    'Connect is explicit, anonymous and opens only validated forum IDs',
    () async {
      int calls = 0;
      final lookup = CommunityLookup(
        client: MockClient((req) async {
          calls++;
          expect(req.url, siteUri.resolve('/connect/api/tool'));
          expect(req.followRedirects, isFalse);
          expect(req.headers.containsKey('Authorization'), isFalse);
          expect(req.headers.containsKey('Cookie'), isFalse);
          expect(req.headers['Origin'], site);
          expect(
            jsonDecode(utf8.decode(req.bodyBytes))['name'],
            'search_solved',
          );
          return http.Response(
            jsonEncode({
              'result': {
                'items': [
                  {'title': 'Example', 'question_id': '123', 'solved': true},
                  {
                    'title': 'Ignore',
                    'question_id': '//external',
                    'solved': true,
                  },
                  {
                    'title': 'Unconfirmed',
                    'question_id': '456',
                    'solved': false,
                  },
                ],
              },
            }),
            200,
          );
        }),
      );
      addTearDown(lookup.close);
      await expectLater(
        lookup.search('person@example.org', solved: true),
        throwsA(isA<ApiFailure>()),
      );
      expect(calls, 0);
      final results = await lookup.search('上下文', solved: true);
      expect(calls, 1);
      expect(results.single['question_id'], '123');
    },
  );
}
