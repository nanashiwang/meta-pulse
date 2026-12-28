import 'package:flutter/services.dart';

import 'dart:async';
import 'dart:convert';

import 'package:flutter_secure_storage/flutter_secure_storage.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:http/http.dart' as http;
import 'package:http/testing.dart';
import 'package:material_ui/material_ui.dart';
import 'package:metar_community/assistant.dart';
import 'package:metar_community/core.dart';
import 'package:metar_community/hub.dart';
import 'package:metar_community/local.dart';
import 'package:metar_community/main.dart';
import 'package:shared_preferences/shared_preferences.dart';

const member = {
  'id': '31',
  'username': 'lin',
  'display_name': '林舟',
  'mail_status': 1,
  'status': 'normal',
  'rank': 12,
  'question_count': 4,
  'answer_count': 8,
};
const question = {
  'id': 'Q6z',
  'status': 1,
  'show': 1,
  'title': '协作笔记',
  'content': '整理测试步骤和结论。',
  'user_info': member,
  'tags': [
    {'slug_name': 'guide', 'display_name': '经验分享'},
  ],
};
http.Response ok(dynamic data) =>
    http.Response.bytes(utf8.encode(jsonEncode({'data': data})), 200);
Future<Library> library() async {
  SharedPreferences.setMockInitialValues({});
  FlutterSecureStorage.setMockInitialValues({});
  return Library(await SharedPreferences.getInstance());
}

http.Response reply(http.Request req) {
  final path = req.url.path.replaceFirst('/answer/api/v1', '');
  return ok(switch (path) {
    '/user/info' => member,
    '/user/action/record' => {'verify': false},
    '/user/login/email' => {...member, 'access_token': 'test-session'},
    '/question/page' => {
      'list': [question],
      'count': 1,
    },
    '/question/info' => question,
    '/notification/status' => {'inbox': 2},
    '/metar/chat/summary' => {'unread': 3, 'invites': 1},
    '/metar/chat/topics' => {'Q6z': 5},
    '/metar/chat/topic-notices' => {'count': 1, 'items': []},
    '/metar/experience/profile' => {
      'level': {'number': 4},
    },
    '/metar/chat/inbox' => {'rooms': []},
    '/tags/following' => <Json>[],
    '/tags/page' => {'list': question['tags'], 'count': 1},
    _ => {'list': [], 'count': 0, 'items': []},
  });
}

void main() {
  TestWidgetsFlutterBinding.ensureInitialized();
  test('only canonical post links can enter the native router', () {
    expect(
      parsePostLink(
        Uri.parse('$site/questions/P21/A3?commentId=999999999999999999'),
      ),
      (post: 'P21', answer: 'A3', comment: '999999999999999999'),
    );
    for (final raw in [
      'http://metarhub.com/questions/P1',
      'https://metarhub.com.other.com/questions/Q',
      'https://u@metarhub.com/questions/Q',
      '$site/questions/add',
      '$site/questions/ask',
      '$site/questions/a%2Fb',
      '$site/questions/3/w/3/4',
    ]) {
      expect(parsePostLink(Uri.parse(raw)), isNull);
    }
    for (final path in [
      '//other.net',
      '/../console',
      '/auth?url=https://other.net',
      'https://other.net',
    ]) {
      expect(() => Api.endpoint(path, {}), throwsA(isA<ApiFailure>()));
    }
    expect(
      imageUrl({'type': 'custom', 'custom': '/uploads/a.jpg'}),
      '$site/uploads/a.jpg',
    );
    expect(imageUrl('https://untrusted.invalid/a.jpg'), isNull);
    expect(plain('<script>secret</script><p>hello</p> world'), 'hello world');
  });
  test('requests are origin-bound, not replayed and have an explicit identity lifetime', () async {
    final requests = <http.Request>[];
    final replyLater = Completer<http.Response>();
    final api = Api(
      client: MockClient((r) async {
        requests.add(r);
        if (r.url.path.endsWith('messages')) return replyLater.future;
        return ok({'ok': true});
      }),
    );
    api.setSession('mock-member');
    await api.post('/metar/chat/command', {'op': 'send'}, key: 'attempt-1');
    expect(requests.single.headers['Authorization'], 'mock-member');
    expect(requests.single.headers['Origin'], site);
    expect(requests.single.headers['Idempotency-Key'], 'attempt-1');
    expect(requests.single.followRedirects, isFalse);
    final old = api.get('/metar/chat/messages');
    api.setSession('');
    replyLater.complete(ok({'body': 'private'}));
    await expectLater(old, throwsA(isA<ApiFailure>()));
    expect(requests.length, 2);
    api.dispose();
  });
  test('public snapshots omit secrets, moderation state, hidden posts, and foreign replies', () async {
    final db = await library();
    db.switchAccount('31');
    await db.remember({
      ...question,
      'content': 'not in history',
      'user_info': {...member, 'e_mail': 'redacted'},
    });
    await db.save(
      {
        ...question,
        'debug': 'sensitive',
        'access_token': 'not included',
        'related_chat': [
          {'text': 'private'},
        ],
      },
      [
        {'id': 'A1', 'status': 1, 'question_id': 'Q6z', 'content': 'an answer'},
        {
          'id': 'A2',
          'status': 10,
          'question_id': 'Q6z',
          'content': 'invisible',
        },
        {
          'id': 'A3',
          'status': 1,
          'question_id': 'Q7',
          'content': 'different question',
        },
      ],
    );
    expect(rows(db.offline.single['answers']), hasLength(1));
    expect(jsonEncode(db.offline), isNot(contains('private')));
    expect(jsonEncode(db.offline), isNot(contains('access_token')));
    expect(jsonEncode(db.history), isNot(contains('content')));
    expect(jsonEncode(db.history), isNot(contains('e_mail')));
    await expectLater(
      db.save({...question, 'show': 2}, []),
      throwsA(isA<ApiFailure>()),
    );
    await db.writeDraft('answer:Q6z', 'private draft');
    db.switchAccount('22');
    expect(db.history, isEmpty);
    expect(db.offline, isEmpty);
    expect(await db.drafts(), isEmpty);
    db.switchAccount('31');
    expect(await db.readDraft('answer:Q6z'), 'private draft');
    expect(await db.drafts(), ['answer:Q6z']);
    expect(db.offline, hasLength(1));
    await db.removeOffline('Q6z');
    expect(db.offline, isEmpty);
  });
  test('reading assistant extracts original statements, not code blocks or outbound links', () {
    const text =
        '问题：大文件加载太慢。建议先检查本地缓存。\n```\nprivate example\n```\n最后确认本地运行结果。';
    final result = keySentences(text);
    expect(result.length, 3);
    expect(result.join(), isNot(contains('private')));
    expect(result.first, startsWith('问题'));
  });
  testWidgets(
    'guest, consent, native login, badges, tab retention, account exit',
    (t) async {
      t.view.devicePixelRatio = 1;
      t.view.physicalSize = const Size(375, 812);
      addTearDown(t.view.resetPhysicalSize);
      addTearDown(t.view.resetDevicePixelRatio);
      final calls = <http.Request>[];
      final db = await library();
      final hub = AppHub(
        db,
        client: Api(
          client: MockClient((r) async {
            calls.add(r);
            return reply(r);
          }),
        ),
      );
      await t.pumpWidget(MetarApp(hub: hub));
      await t.pumpAndSettle();
      expect(find.text('metar'), findsOneWidget);
      expect(calls.where((r) => r.url.path.contains('/chat/')), isEmpty);
      await t.tap(find.text('我的').last);
      await t.pumpAndSettle();
      await t.tap(find.text('登录 / 注册'));
      await t.pumpAndSettle();
      await t.enterText(find.byType(TextField).first, 'demo@example.invalid');
      await t.enterText(find.byType(TextField).last, 'not-a-real-password');
      await t.tap(find.text('登录'));
      await t.pumpAndSettle();
      expect(calls.where((r) => r.method == 'POST'), isEmpty);
      await t.tap(find.byType(Checkbox));
      await t.tap(find.text('登录'));
      await t.pumpAndSettle();
      expect(hub.signedIn, isTrue);
      expect(hub.user!.containsKey('access_token'), isFalse);
      expect(hub.unread, 7);
      expect(await db.vault.read(key: Library.session), 'test-session');
      await t.tap(find.text('发现').last);
      await t.pumpAndSettle();
      await t.tap(find.text('消息').last);
      await t.pumpAndSettle();
      expect(find.text('会话'), findsOneWidget);
      await t.tap(find.byTooltip('发布'));
      await t.pumpAndSettle();
      expect(find.text('写帖子'), findsOneWidget);
      await t.binding.handlePopRoute();
      await t.pumpAndSettle();
      expect(find.text('会话'), findsOneWidget);
      await t.tap(find.text('我的').last);
      await t.pumpAndSettle();
      expect(find.text('林舟'), findsOneWidget);
      await hub.logout();
      await t.pumpAndSettle();
      expect(hub.signedIn, isFalse);
      expect(hub.unread, 0);
      expect(await db.vault.read(key: Library.session), isNull);
      expect(t.takeException(), isNull);
      await t.pumpWidget(const SizedBox.shrink());
      await t.pump();
    },
  );
  testWidgets(
    'a local device model is never invoked before explicit consent and has an offline fallback',
    (t) async {
      final db = await library();
      final hub = AppHub(
        db,
        client: Api(
          client: MockClient(
            (_) async => throw StateError('no cloud request allowed'),
          ),
        ),
      );
      const local = MethodChannel('com.metarhub.community/local');
      var calls = 0;
      final channel =
          TestDefaultBinaryMessengerBinding.instance.defaultBinaryMessenger;
      channel.setMockMethodCallHandler(local, (method) async {
        calls++;
        expect(method.method, 'summarize');
        return calls == 1 ? '设备模型的本地摘要' : null;
      });
      addTearDown(() => channel.setMockMethodCallHandler(local, null));
      await t.pumpWidget(
        MaterialApp(
          home: AssistantPage(hub: hub, text: '问题是长文加载过慢。建议先检查本地缓存。'),
        ),
      );
      await t.pumpAndSettle();
      expect(calls, 0);
      await t.tap(find.text('端侧 AI 总结'));
      await t.pumpAndSettle();
      expect(calls, 1);
      expect(find.text('AI 摘要 · 请核实'), findsOneWidget);
      await t.tap(find.text('端侧 AI 总结'));
      await t.pumpAndSettle();
      expect(calls, 2);
      expect(find.text('关键原句'), findsOneWidget);
      await t.pumpWidget(const SizedBox.shrink());
      hub.dispose();
    },
  );
  testWidgets(
    'disconnect does not restore private identity or expose a stored draft',
    (t) async {
      final db = await library();
      db.switchAccount('31');
      await db.save(question, []);
      await db.writeDraft('question', 'private');
      await db.vault.write(key: Library.session, value: 'mock-session');
      await db.vault.write(key: 'metar.snapshot.owner', value: '31');
      final hub = AppHub(
        db,
        client: Api(
          client: MockClient(
            (_) async => throw http.ClientException('offline'),
          ),
        ),
      );
      await hub.initialize();
      expect(hub.signedIn, isFalse);
      expect(hub.offline, hasLength(1));
      expect(await hub.readDraft('question'), isNull);
      hub.dispose();
    },
  );
  testWidgets(
    'account closure must be deliberately chosen; cancel does not send a request',
    (t) async {
      final db = await library();
      await db.vault.write(key: Library.session, value: 'mock-session');
      final writes = <http.Request>[];
      final hub = AppHub(
        db,
        client: Api(
          client: MockClient((r) async {
            if (r.method != 'GET') writes.add(r);
            return reply(r);
          }),
        ),
      );
      await t.pumpWidget(MetarApp(hub: hub));
      await t.pumpAndSettle();
      await t.tap(find.text('我的').last);
      await t.pumpAndSettle();
      await t.tap(find.byTooltip('设置'));
      await t.pumpAndSettle();
      final action = find.text('申请注销社区账号');
      await t.scrollUntilVisible(
        action,
        220,
        scrollable: find.byType(Scrollable).first,
      );
      await t.pumpAndSettle();
      await t.tap(action);
      await t.pumpAndSettle();
      final submit = find.widgetWithText(FilledButton, '提交注销申请');
      expect(t.widget<FilledButton>(submit).onPressed, isNull);
      await t.tap(find.text('匿名保留公开内容'));
      await t.pumpAndSettle();
      expect(t.widget<FilledButton>(submit).onPressed, isNull);
      await t.tap(find.text('取消'));
      await t.pumpAndSettle();
      expect(writes, isEmpty);
      await t.pumpWidget(const SizedBox.shrink());
      await t.pump();
    },
  );
  testWidgets(
    'a topic alert survives a simultaneous chat read and leads to notifications',
    (t) async {
      final db = await library();
      await db.vault.write(key: Library.session, value: 'mock-session');
      int privateMessages = 1, topics = 0;
      final hub = AppHub(
        db,
        client: Api(
          client: MockClient((r) async {
            if (r.url.path.endsWith('/chat/summary'))
              return ok({'unread': privateMessages});
            if (r.url.path.endsWith('/notification/status'))
              return ok({'inbox': 0});
            if (r.url.path.endsWith('/chat/topic-notices'))
              return ok({'count': topics, 'items': []});
            return reply(r);
          }),
        ),
      );
      await t.pumpWidget(MetarApp(hub: hub));
      await t.pumpAndSettle();
      expect(hub.unreadByTab, (chats: 1, notices: 0));
      expect(find.byType(SnackBar), findsNothing);
      privateMessages = 0;
      topics = 1;
      await hub.refreshUnread();
      await t.pumpAndSettle();
      expect(hub.unread, 1);
      expect(hub.unreadByTab, (chats: 0, notices: 1));
      expect(find.text('相关聊天有新消息'), findsOneWidget);
      expect(
        find.descendant(of: find.byTooltip('消息通知'), matching: find.text('1')),
        findsOneWidget,
      );
      await t.tap(find.text('查看'));
      await t.pumpAndSettle();
      expect(find.text('回复我的'), findsOneWidget);
      expect(
        find.descendant(
          of: find.byType(SegmentedButton<bool>),
          matching: find.text('1'),
        ),
        findsOneWidget,
      );
      await t.binding.handlePopRoute();
      await t.pumpAndSettle();
      await t.tap(find.text('消息').last);
      await t.pumpAndSettle();
      expect(find.text('回复我的'), findsOneWidget);
      await t.tap(find.text('会话'));
      await t.pumpAndSettle();
      topics = 2;
      await db.prefs.setBool('${db.scope}.toasts', false);
      await hub.refreshUnread();
      await t.pumpAndSettle();
      expect(find.text('相关聊天有新消息'), findsNothing);
      expect(find.text('回复我的'), findsNothing);
      expect(
        find.descendant(
          of: find.byType(SegmentedButton<bool>),
          matching: find.text('2'),
        ),
        findsOneWidget,
      );
      expect(t.takeException(), isNull);
      await t.pumpWidget(const SizedBox.shrink());
      await t.pump();
    },
  );
  testWidgets(
    'an unavailable count retains its badge; likes stay quiet and replies prompt',
    (t) async {
      final db = await library();
      await db.vault.write(key: Library.session, value: 'mock-session');
      var inbox = 1;
      var action = 'up_voted';
      final hub = AppHub(
        db,
        client: Api(
          client: MockClient((r) async {
            if (r.url.path.endsWith('/notification/status')) {
              if (inbox < 0) return http.Response('', 503);
              return ok({'inbox': inbox});
            }
            if (r.url.path.endsWith('/notification/page'))
              return ok({
                'list': [
                  {
                    'notification_kind': 'notification.action.$action',
                    'is_read': false,
                  },
                ],
              });
            return reply(r);
          }),
        ),
      );
      await t.pumpWidget(MetarApp(hub: hub));
      await t.pumpAndSettle();
      expect(hub.unreadByTab, (chats: 4, notices: 2));
      inbox = -1;
      await hub.refreshUnread();
      await t.pumpAndSettle();
      expect(hub.unreadByTab, (chats: 4, notices: 2));
      inbox = 2;
      await hub.refreshUnread();
      await t.pumpAndSettle();
      expect(hub.unreadByTab, (chats: 4, notices: 3));
      expect(find.byType(SnackBar), findsNothing);
      action = 'comment_question';
      inbox = 3;
      await hub.refreshUnread();
      await t.pumpAndSettle();
      expect(find.text('有人回复或提及了你'), findsOneWidget);
      expect(hub.unreadByTab, (chats: 4, notices: 4));
      await t.pumpWidget(const SizedBox.shrink());
      await t.pump();
    },
  );
}
