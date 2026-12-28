import 'dart:async';

import 'package:flutter_test/flutter_test.dart';
import 'package:material_ui/material_ui.dart';
import 'package:metar_community/chat.dart';
import 'package:metar_community/core.dart';
import 'package:metar_community/inbox.dart';

const _me = '9007199254740997';
const _peer = {
  'id': '9007199254740998',
  'username': 'forest',
  'display_name': '小林',
};
const _messages = '/metar/chat/messages';
const _inbox = '/metar/chat/inbox';
const _notices = '/metar/chat/topic-notices';
const _notifications = '/notification/page';
const _input = ValueKey('chat-input');

Json _message(
  int seq,
  String body, {
  bool mine = false,
  String? question,
  bool removed = false,
}) => {
  'seq': seq,
  'version': seq,
  'sender': mine ? {'id': _me, 'username': 'river'} : _peer,
  'body': body,
  'removed': removed,
  'created_at': DateTime.now().millisecondsSinceEpoch ~/ 1000,
  if (question != null) ...{
    'question_id': question,
    'question_title': '关于一片森林',
  },
};

Json _history(
  List<Json> messages, {
  String id = 'lobby',
  int cursor = 8,
  int since = 1,
  bool more = false,
  String? question,
  bool watching = false,
  Json? room,
}) => {
  'room': {
    'id': id,
    'state': 'active',
    'since_seq': since,
    'read_seq': 0,
    'version': cursor,
    'kind': id == 'lobby' ? 'lobby' : 'direct',
    'seq': 100,
    if (id != 'lobby') 'peer': _peer,
    ...?room,
  },
  'messages': messages,
  'cursor': cursor,
  'has_more': more,
  if (question != null)
    'topic': {
      'id': question,
      'title': '关于一片森林',
      'count': 2,
      'speakers': 1,
      'watching': watching,
    },
};

class _Api implements Api {
  final reads = <(String, Json)>[];
  final commands = <(String?, Json)>[];
  final puts = <(String, Json)>[];
  final handlers = <String, FutureOr<dynamic> Function(Json)>{};
  FutureOr<Json> Function(Json)? onCommand;
  int uploads = 0;
  List<Json> queries(String path) => [
    for (final r in reads)
      if (r.$1 == path) r.$2,
  ];
  List<(String?, Json)> ops(String op) =>
      commands.where((r) => r.$2['op'] == op).toList();

  @override
  Future<dynamic> get(String path, [Json query = const {}]) async {
    reads.add((path, query));
    if (handlers.containsKey(path)) return handlers[path]!(query);
    return switch (path) {
      _messages => _history(
        [],
        id: query['room_id'],
        question: query['question_id'],
      ),
      _inbox => {'rooms': [], 'next': ''},
      _notifications => {'count': 0, 'list': []},
      _notices => {'count': 0, 'items': []},
      '/metar/chat/people' || '/metar/chat/blocks' => [_peer],
      _ => throw StateError('Unexpected GET $path'),
    };
  }

  @override
  Future<dynamic> post(String path, Json data, {String? key}) async {
    if (path != '/metar/chat/command')
      throw StateError('Unexpected POST $path');
    commands.add((key, data));
    if (onCommand != null) return onCommand!(data);
    return {'ok': true, 'room_id': '42', 'seq': 9};
  }

  @override
  Future<dynamic> put(String path, Json data) async {
    puts.add((path, data));
    return true;
  }

  @override
  Future<String?> pickAndUploadImage() async {
    uploads++;
    return '/uploads/post/green.jpeg';
  }

  @override
  dynamic noSuchMethod(Invocation invocation) => super.noSuchMethod(invocation);
}

class _Hub extends ChangeNotifier implements Hub {
  @override
  ({int chats, int notices}) unreadByTab = (chats: 0, notices: 0);

  void setUnread(int chats, int notices) {
    unreadByTab = (chats: chats, notices: notices);
    notifyListeners();
  }

  @override
  final _Api api = _Api();
  @override
  bool signedIn = true;
  @override
  String get userId => signedIn ? _me : '';
  @override
  Json? get user => signedIn ? {'id': _me, 'username': 'river'} : null;
  int refreshes = 0;
  final posts = <(String, String?, String?, int?)>[];
  final chats = <(String, String?)>[];
  final images = <String>[];

  void logout() {
    signedIn = false;
    notifyListeners();
  }

  @override
  Future<void> refreshUnread() async {
    refreshes++;
  }

  @override
  Future<void> openPost(
    BuildContext context,
    String id, {
    String? answerId,
    String? commentId,
    int? chatSeq,
    bool draftChat = false,
  }) async {
    posts.add((id, answerId, commentId, chatSeq));
  }

  @override
  Future<void> openChat(
    BuildContext context, {
    String roomId = 'lobby',
    String? questionId,
  }) async {
    chats.add((roomId, questionId));
  }

  @override
  Future<void> showImage(BuildContext context, String url) async {
    images.add(url);
  }

  @override
  dynamic noSuchMethod(Invocation invocation) => super.noSuchMethod(invocation);
}

Future<void> _show(
  WidgetTester tester,
  Widget page, {
  bool enabled = true,
  ThemeData? theme,
  double? textScale,
}) async {
  await tester.pumpWidget(
    MaterialApp(
      theme: theme,
      builder: textScale == null
          ? null
          : (context, child) => MediaQuery(
              data: MediaQuery.of(context)
                  .copyWith(textScaler: TextScaler.linear(textScale)),
              child: child!,
            ),
      home: TickerMode(enabled: enabled, child: page),
    ),
  );
  await tester.pump();
  await tester.pump(const Duration(milliseconds: 30));
}

Future<void> _tap(WidgetTester tester, Finder finder) async {
  await tester.pump();
  await tester.tap(finder);
  await tester.pumpAndSettle();
}

void main() {
  late _Hub hub;
  late _Api api;
  setUp(() {
    hub = _Hub();
    api = hub.api;
  });

  for (final brightness in Brightness.values) {
    testWidgets(
      'directional bubbles, avatar rail and semantic ink in $brightness',
      (t) async {
        final theme = ThemeData(brightness: brightness);
        final colors = theme.colorScheme;
        api.handlers[_messages] = (_) =>
            _history([_message(7, '别人的发言'), _message(8, '我的发言', mine: true)]);
        await _show(t, ChatPage(hub: hub), theme: theme);
        Material bubble(String body) => t.widget<Material>(
          find
              .ancestor(of: find.text(body), matching: find.byType(Material))
              .first,
        );
        double avatarX(int seq) => t
            .getCenter(
              find.descendant(
                of: find.byKey(ValueKey(seq)),
                matching: find.byType(Avatar),
              ),
            )
            .dx;
        final mine = bubble('我的发言'), other = bubble('别人的发言');
        expect(mine.color, colors.primary);
        expect(
          other.color,
          brightness == Brightness.dark
              ? colors.surfaceContainerHigh
              : colors.surface,
        );
        expect(
          t.widget<Text>(find.text('我的发言')).style!.color,
          colors.onPrimary,
        );
        expect(
          t.widget<Text>(find.text('别人的发言')).style!.color,
          colors.onSurface,
        );
        final right = mine.borderRadius!.resolve(TextDirection.ltr);
        final left = other.borderRadius!.resolve(TextDirection.ltr);
        expect(right.topRight.x, lessThan(right.topLeft.x));
        expect(left.topLeft.x, lessThan(left.topRight.x));
        expect(avatarX(8), greaterThan(t.getTopRight(find.text('我的发言')).dx));
        expect(avatarX(7), lessThan(t.getTopLeft(find.text('别人的发言')).dx));
        expect(find.text('小林'), findsOneWidget);
        expect(find.text('刚刚'), findsNWidgets(2));
        final send = find.byIcon(Icons.send_rounded);
        expect(t.widget<Icon>(send).color, colors.onPrimaryContainer);
        await _tap(t, find.byTooltip('发送'));
        await t.enterText(find.byKey(_input), '继续加油');
        await t.pump();
        expect(t.widget<Icon>(send).color, colors.onPrimary);
        expect(api.commands, isEmpty);
      },
    );
  }

  testWidgets('a recalled parent also disappears from the visible quote', (
    t,
  ) async {
    api.handlers[_messages] = (q) => q.containsKey('version')
        ? _history([_message(7, '', removed: true)], cursor: 9)
        : _history([
            _message(7, '一棵树', question: 'Q1'),
            _message(8, '另一棵树', question: 'Q1', mine: true)..['reply_to'] = 7,
          ]);
    await _show(t, ChatPage(hub: hub));
    expect(find.text('小林：一棵树'), findsOneWidget);
    await t.pump(const Duration(seconds: 3));
    await t.pump();
    expect(find.text('一棵树'), findsNothing);
    expect(find.text('小林：一棵树'), findsNothing);
    expect(find.text('回复了一条消息'), findsOneWidget);
    expect(find.text('另一棵树'), findsOneWidget);
    expect(api.commands, isEmpty);
  });

  testWidgets(
    'unauthenticated and offstage pages do not poll; logout destroys chat data',
    (t) async {
      api.handlers[_messages] = (_) => _history([_message(8, '在森林里')]);
      final page = ChatPage(hub: hub);
      await _show(t, page, enabled: false);
      await t.pump(const Duration(seconds: 12));
      expect(api.reads, isEmpty);
      await _show(t, page);
      expect(find.text('在森林里'), findsOneWidget);
      expect(api.commands, isEmpty);
      await t.enterText(find.byKey(_input), '未发出的文字');
      final count = api.reads.length;
      t.binding.handleAppLifecycleStateChanged(AppLifecycleState.inactive);
      t.binding.handleAppLifecycleStateChanged(AppLifecycleState.hidden);
      t.binding.handleAppLifecycleStateChanged(AppLifecycleState.paused);
      await t.pump(const Duration(seconds: 15));
      expect(api.reads.length, count);
      t.binding.handleAppLifecycleStateChanged(AppLifecycleState.hidden);
      t.binding.handleAppLifecycleStateChanged(AppLifecycleState.inactive);
      t.binding.handleAppLifecycleStateChanged(AppLifecycleState.resumed);
      await t.pump(const Duration(milliseconds: 5));
      expect(api.queries(_messages).last, {'room_id': 'lobby', 'version': 8});
      hub.logout();
      await t.pumpAndSettle();
      expect(find.text('在森林里'), findsNothing);
      expect(find.text('未发出的文字'), findsNothing);
      expect(find.text('登录后查看消息'), findsOneWidget);
      final after = api.reads.length;
      await _show(t, MessagesPage(hub: hub, notifications: true));
      await t.pump(const Duration(minutes: 1));
      expect(api.reads.length, after);
    },
  );

  testWidgets(
    'lost reply response replays original idempotency key and exact linked body',
    (t) async {
      api.handlers[_messages] = (_) =>
          _history([_message(8, '一棵树', question: 'aB1')]);
      var failed = false;
      api.onCommand = (body) {
        if (body['op'] == 'send' && !failed) {
          failed = true;
          throw const ApiFailure(0, 'timeout', '响应超时');
        }
        return {'ok': true, 'seq': 9, 'room_id': 'lobby'};
      };
      await _show(t, ChatPage(hub: hub));
      await _tap(t, find.text('一棵树'));
      await _tap(t, find.text('回复'));
      await t.enterText(find.byKey(_input), '  另一棵树 🌱  ');
      await _tap(t, find.byTooltip('发送'));
      expect(t.widget<TextField>(find.byKey(_input)).readOnly, isTrue);
      await _tap(t, find.text('重试'));
      final sent = api.ops('send');
      expect(sent, hasLength(2));
      expect(sent.first.$1, matches(RegExp(r'^[A-Za-z0-9_-]{8,96}$')));
      expect(sent.last.$1, sent.first.$1);
      expect(sent.first.$2, {
        'op': 'send',
        'room_id': 'lobby',
        'question_id': 'aB1',
        'reply_to': 8,
        'body': '另一棵树 🌱',
      });
      expect(sent.last.$2, sent.first.$2);
      expect(t.widget<TextField>(find.byKey(_input)).controller!.text, isEmpty);
      await t.enterText(find.byKey(_input), '再次发言');
      await _tap(t, find.byTooltip('发送'));
      expect(api.ops('send').last.$1, isNot(sent.first.$1));
      expect(api.ops('send').last.$2, {
        'op': 'send',
        'room_id': 'lobby',
        'body': '再次发言',
      });
    },
  );

  testWidgets(
    'direct messages use only visible seq, no topic arguments or public image uploads',
    (t) async {
      api.handlers[_messages] = (_) =>
          _history([_message(5, '这是私聊')], id: '42');
      await _show(
        t,
        ChatPage(hub: hub, roomId: '42', questionId: 'shouldNotSend'),
      );
      expect(api.queries(_messages).first, {'room_id': '42'});
      expect(api.ops('read').single.$2, {
        'op': 'read',
        'room_id': '42',
        'seq': 5,
      });
      expect(hub.refreshes, 1);
      expect(find.byTooltip('分享公开图片'), findsNothing);
      await _tap(t, find.text('这是私聊'));
      await _tap(t, find.text('回复'));
      final text = t.widget<TextField>(find.byKey(_input)).controller!.text;
      expect(text, '@forest ');
      await t.enterText(find.byKey(_input), '${text}你好');
      await _tap(t, find.byTooltip('发送'));
      expect(api.ops('send').single.$2, {
        'op': 'send',
        'room_id': '42',
        'body': '@forest 你好',
      });
      expect(api.uploads, 0);
      expect(api.ops('read'), hasLength(1));
    },
  );

  testWidgets(
    'history uses before, incremental recall uses version, membership loss clears content',
    (t) async {
      bool deny = false;
      api.handlers[_messages] = (q) {
        if (deny) throw const ApiFailure(403, 'forbidden', '不再是成员');
        if (q['before'] == 8)
          return _history([_message(7, '稍早内容')], id: '42', cursor: 44);
        if (q['version'] == 8)
          return _history(
            [_message(7, '', removed: true)],
            id: '42',
            cursor: 9,
          );
        return _history([_message(8, '最新内容')], id: '42', more: true);
      };
      await _show(t, ChatPage(hub: hub, roomId: '42'));
      await _tap(t, find.text('加载更早消息'));
      expect(find.text('稍早内容'), findsOneWidget);
      expect(api.queries(_messages).last, {'room_id': '42', 'before': 8});
      await t.pump(const Duration(seconds: 3));
      await t.pump();
      expect(api.queries(_messages).last, {'room_id': '42', 'version': 8});
      expect(find.text('稍早内容'), findsNothing);
      expect(find.text('消息已撤回或移除'), findsOneWidget);
      deny = true;
      await t.pump(const Duration(seconds: 3));
      await t.pump();
      expect(find.text('最新内容'), findsNothing);
      expect(find.text('不再是成员'), findsOneWidget);
    },
  );

  testWidgets(
    'topic read and subscribe scoped to one post, non-public URLs never open as images',
    (t) async {
      api.handlers[_messages] = (q) => _history(
        [
          _message(
            4,
            'https://elsewhere.invalid/uploads/post/wrong.png',
            question: 'Q1',
          ),
          _message(6, '/uploads/post/ok.jpg', question: 'Q1'),
        ],
        question: 'Q1',
        watching: api.ops('watch').isNotEmpty,
      );
      await _show(t, ChatPage(hub: hub, questionId: 'Q1'));
      expect(api.queries(_messages).first, {
        'room_id': 'lobby',
        'question_id': 'Q1',
      });
      expect(api.ops('read_topic').single.$2, {
        'op': 'read_topic',
        'seq': 6,
        'room_id': 'lobby',
        'question_id': 'Q1',
      });
      expect(find.text('查看图片'), findsOneWidget);
      await _tap(t, find.text('查看图片'));
      expect(hub.images, [imageUrl('/uploads/post/ok.jpg')]);
      await _tap(t, find.text('订阅'));
      expect(api.ops('watch').single.$2, {
        'op': 'watch',
        'room_id': 'lobby',
        'question_id': 'Q1',
      });
      expect(find.text('取消订阅'), findsOneWidget);
      await _tap(t, find.byTooltip('分享公开图片'));
      expect(api.uploads, 0);
      await _tap(t, find.text('取消'));
      expect(api.uploads, 0);
      await _tap(t, find.byTooltip('分享公开图片'));
      await _tap(t, find.text('选择并公开上传'));
      expect(api.uploads, 1);
      expect(api.ops('send'), isEmpty);
      await _tap(t, find.byTooltip('发送'));
      expect(
        api.ops('send').single.$2['body'],
        imageUrl('/uploads/post/green.jpeg'),
      );
    },
  );

  testWidgets('create group with a selected member and open returned room', (
    t,
  ) async {
    await _show(t, MessagesPage(hub: hub));
    await _tap(t, find.byTooltip('新建会话'));
    await _tap(t, find.text('创建群聊'));
    await t.enterText(find.byType(TextField).last, '森林读书会');
    await _tap(t, find.textContaining('邀请成员 ·'));
    await t.enterText(find.byType(TextField).last, 'fo');
    await t.pump(const Duration(milliseconds: 400));
    await t.pumpAndSettle();
    expect(api.queries('/metar/chat/people').single, {'q': 'fo'});
    await _tap(t, find.text('@forest'));
    await _tap(t, find.widgetWithText(FilledButton, '创建群聊'));
    expect(api.ops('group').single.$2, {
      'op': 'group',
      'title': '森林读书会',
      'members': [_peer['id']],
    });
    expect(hub.chats.single, ('42', null));
  });

  testWidgets(
    'page through inbox by room id; invitation opens only after acceptance',
    (t) async {
      api.handlers[_inbox] = (q) => q.isEmpty
          ? {
              'rooms': [
                {
                  'id': '81',
                  'kind': 'direct',
                  'peer': _peer,
                  'state': 'active',
                  'unread': 3,
                },
              ],
              'next': '81',
            }
          : {
              'rooms': [
                {
                  'id': '42',
                  'title': '森林读书会',
                  'kind': 'group',
                  'state': 'invited',
                },
              ],
              'next': '',
            };
      await _show(t, MessagesPage(hub: hub));
      expect(api.queries(_inbox).last, {'before': '81'});
      await _tap(t, find.text('森林读书会'));
      expect(hub.chats, isEmpty);
      await _tap(t, find.text('接受'));
      expect(api.commands, isEmpty);
      await _tap(t, find.text('加入'));
      expect(api.ops('accept').single.$2, {'op': 'accept', 'room_id': '42'});
      expect(hub.chats.single, ('42', null));
    },
  );

  const notice = {
    'id': '904',
    'notification_action': '回复了你',
    'is_read': false,
    'user_info': _peer,
    'object_info': {
      'object_type': 'comment',
      'object_id': '1234',
      'title': '第一篇帖子',
      'object_map': {
        'comment': '1234',
        'question': 'Q27',
        'answer': 'A35',
        'comment_preview': '<div>继续加油</div>',
      },
    },
    'update_time': 50,
  };
  const chat = {
    'question_id': 'Q5',
    'seq': 12,
    'through_seq': 18,
    'sender': '小叶',
    'kind': 'reply',
    'created_at': 55,
    'title': '另一篇帖子',
  };

  testWidgets(
    'narrow inbox keeps separate live counts without changing tabs or marking read',
    (t) async {
      t.view.devicePixelRatio = 1;
      t.view.physicalSize = const Size(320, 640);
      addTearDown(t.view.resetDevicePixelRatio);
      addTearDown(t.view.resetPhysicalSize);
      hub.setUnread(0, 7);
      api.handlers[_notifications] = (_) => {
        'count': 1,
        'list': [notice],
      };
      api.handlers[_notices] = (_) => {
        'count': 1,
        'items': [chat],
      };
      api.handlers[_inbox] = (_) => {
        'rooms': [
          {
            'id': '81',
            'kind': 'direct',
            'peer': _peer,
            'state': 'active',
            'unread': 3,
            'updated_at': 55,
          },
          {
            'id': '42',
            'kind': 'group',
            'title': '森林读书会' * 12,
            'state': 'invited',
          },
        ],
      };
      await _show(
        t,
        MessagesPage(hub: hub),
        theme: ThemeData.dark(),
        textScale: 1.6,
      );
      expect(find.text('回复我的'), findsOneWidget);
      expect(find.text('小叶'), findsOneWidget);
      expect(find.text('在聊天中回复了你'), findsOneWidget);
      expect(api.queries(_inbox), isEmpty);
      hub.setUnread(104, 7);
      await t.pumpAndSettle();
      final tabs = find.byType(SegmentedButton<bool>);
      expect(
        find.descendant(of: tabs, matching: find.text('99+')),
        findsOneWidget,
      );
      expect(
        find.descendant(of: tabs, matching: find.text('7')),
        findsOneWidget,
      );
      expect(api.queries(_inbox), isEmpty);
      await _tap(t, find.text('会话'));
      expect(find.text('接受'), findsOneWidget);
      expect(find.text('3'), findsOneWidget);
      hub.setUnread(0, 11);
      await t.pumpAndSettle();
      expect(find.text('99+'), findsNothing);
      expect(find.text('11'), findsOneWidget);
      expect(find.text('社区大厅'), findsOneWidget);
      await t.enterText(find.byType(TextField), 'forest');
      await t.pump();
      expect(find.text('接受'), findsNothing);
      expect(find.text('小林'), findsOneWidget);
      expect(api.queries(_inbox), [<String, dynamic>{}]);
      expect(api.queries(_notices), hasLength(1));
      expect(api.queries(_notifications), hasLength(1));
      expect(api.puts, isEmpty);
      expect(api.commands, isEmpty);
      expect(t.takeException(), isNull);
    },
  );

  testWidgets(
    'notification sources have separate read commands and correct comment / chat anchors',
    (t) async {
      api.handlers[_notifications] = (_) => {
        'count': 1,
        'list': [notice],
      };
      api.handlers[_notices] = (_) => {
        'count': 1,
        'items': [chat],
      };
      await _show(t, MessagesPage(hub: hub, notifications: true));
      expect(api.queries(_notifications).single, {
        'page': 1,
        'page_size': 20,
        'type': 'inbox',
        'inbox_type': 'all',
      });
      expect(api.puts, isEmpty);
      expect(api.commands, isEmpty);
      await _tap(t, find.text('另一篇帖子'));
      expect(hub.posts.single, ('Q5', null, null, 12));
      expect(api.ops('read_topic').single.$2, {
        'op': 'read_topic',
        'room_id': 'lobby',
        'seq': 18,
        'question_id': 'Q5',
      });
      await _tap(t, find.text('继续加油'));
      expect(hub.posts.last, ('Q27', 'A35', '1234', null));
      expect(api.puts.single.$1, '/notification/read/state');
      expect(api.puts.single.$2, {'id': '904'});
      await _tap(t, find.text('点赞'));
      expect(api.queries(_notifications).last['inbox_type'], 'likes');
      expect(api.queries(_notices), hasLength(1));
    },
  );

  testWidgets(
    'partial failure keeps Answer inbox usable; bulk read does not clear chats blindly',
    (t) async {
      api.handlers[_notifications] = (_) => {
        'count': 1,
        'list': [notice],
      };
      api.handlers[_notices] = (_) =>
          throw const ApiFailure(503, 'offline', '暂不可用');
      await _show(t, MessagesPage(hub: hub, notifications: true));
      expect(find.text('聊天提醒暂不可用'), findsOneWidget);
      expect(find.text('继续加油'), findsOneWidget);
      await _tap(t, find.text('全部已读'));
      await _tap(t, find.text('全部已读').last);
      expect(api.puts.single.$1, '/notification/read/state/all');
      expect(api.puts.single.$2, {'type': 'inbox'});
      expect(api.commands, isEmpty);
      expect(hub.refreshes, 1);
    },
  );

  testWidgets(
    'reading history does not acknowledge new arrivals or an unseen server tail',
    (t) async {
      api.handlers[_messages] = (q) => q['version'] == null
          ? _history(
              [for (var i = 1; i <= 20; i++) _message(i, '历史消息 $i')],
              id: '42',
              cursor: 20,
            )
          : _history([_message(21, '等你回来')], id: '42', cursor: 21);
      await _show(t, ChatPage(hub: hub, roomId: '42'));
      expect(api.ops('read').single.$2['seq'], 20);
      await t.drag(find.byType(ListView), const Offset(0, 460));
      await t.pumpAndSettle();
      await t.pump(const Duration(seconds: 3));
      await t.pump();
      expect(find.text('新消息'), findsOneWidget);
      expect(api.ops('read'), hasLength(1));
      await _tap(t, find.text('新消息'));
      expect(find.text('等你回来'), findsOneWidget);
      expect(api.ops('read').last.$2['seq'], 21);
    },
  );

  testWidgets(
    'rejoining group clears prior history, draft and reply selection; no private upload',
    (t) async {
      var rejoined = false;
      api.handlers[_messages] = (q) => _history(
        [if (!rejoined) _message(17, '旧分组') else _message(25, '新分组')],
        id: '43',
        cursor: rejoined ? 25 : 17,
        since: rejoined ? 20 : 3,
        room: {
          'kind': 'group',
          'title': '群组',
          'owner_id': _me,
          'members': [_peer],
        },
      );
      await _show(t, ChatPage(hub: hub, roomId: '43'));
      await t.enterText(find.byKey(_input), '不应保留的草稿');
      expect(find.byTooltip('分享公开图片'), findsNothing);
      rejoined = true;
      await t.pump(const Duration(seconds: 3));
      await t.pump(const Duration(milliseconds: 20));
      expect(find.text('旧分组'), findsNothing);
      expect(find.text('新分组'), findsOneWidget);
      expect(t.widget<TextField>(find.byKey(_input)).controller!.text, isEmpty);
      expect(api.queries(_messages).last, {'room_id': '43'});
      expect(api.uploads, 0);
    },
  );

  testWidgets('open existing DM by username; room IDs remain strings', (
    t,
  ) async {
    await _show(t, MessagesPage(hub: hub));
    await _tap(t, find.byTooltip('新建会话'));
    await _tap(t, find.text('发起私聊'));
    await t.enterText(find.byType(TextField).last, '@fo');
    await t.pump(const Duration(milliseconds: 400));
    await t.pumpAndSettle();
    await _tap(t, find.text('@forest'));
    expect(api.ops('direct'), isEmpty);
    await _tap(t, find.text('进入私聊'));
    expect(api.ops('direct').single.$2, {
      'op': 'direct',
      'target': _peer['id'],
    });
    expect(hub.chats.single, ('42', null));
  });

  testWidgets(
    'recall, report and block do not send the message body or an unrelated room',
    (t) async {
      api.handlers[_messages] = (q) => _history([
        _message(7, '别人的发言'),
        _message(8, '我的发言', mine: true, removed: api.ops('recall').isNotEmpty),
      ]);
      await _show(t, ChatPage(hub: hub));
      await _tap(t, find.text('我的发言'));
      await _tap(t, find.text('撤回消息'));
      await _tap(t, find.text('撤回'));
      expect(api.ops('recall').single.$2, {
        'op': 'recall',
        'room_id': 'lobby',
        'seq': 8,
      });
      expect(find.text('我的发言'), findsNothing);
      await t.pump(const Duration(seconds: 5));
      await t.pumpAndSettle();
      await _tap(t, find.text('别人的发言'));
      await _tap(t, find.text('举报消息'));
      await t.enterText(find.byType(TextFormField), '垃圾信息');
      await _tap(t, find.text('确定'));
      expect(api.ops('report').single.$2, {
        'op': 'report',
        'room_id': 'lobby',
        'seq': 7,
        'reason': '垃圾信息',
      });
      await t.pump(const Duration(seconds: 5));
      await t.pumpAndSettle();
      await _tap(t, find.text('别人的发言'));
      await _tap(t, find.text('屏蔽成员'));
      await _tap(t, find.text('屏蔽'));
      expect(api.ops('block').single.$2, {
        'op': 'block',
        'target': _peer['id'],
      });
      expect(api.commands.map((c) => c.$1).toSet(), hasLength(3));
    },
  );

  testWidgets(
    'dark narrow phone with large text, keyboard and long topic / draft',
    (t) async {
      t.view.devicePixelRatio = 1;
      t.view.physicalSize = const Size(320, 640);
      addTearDown(t.view.resetDevicePixelRatio);
      addTearDown(t.view.resetPhysicalSize);
      addTearDown(t.view.resetViewInsets);
      api.handlers[_messages] = (_) => _history([
        _message(3, '这是原始内容' * 30, question: 'Q27'),
      ], question: 'Q27')..['topic'] = {'id': 'Q27', 'title': '这是一个很长的标题' * 10};
      await t.pumpWidget(
        MaterialApp(
          theme: ThemeData.dark(),
          builder: (context, child) => MediaQuery(
            data: MediaQuery.of(context)
                .copyWith(textScaler: const TextScaler.linear(1.6)),
            child: child!,
          ),
          home: ChatPage(hub: hub, questionId: 'Q27'),
        ),
      );
      await t.pump(const Duration(milliseconds: 30));
      await t.pump();
      await t.enterText(find.byKey(_input), '第一行\n第二行\n第三行\n第四行');
      t.view.viewInsets = const FakeViewPadding(bottom: 280);
      await t.pumpAndSettle();
      expect(t.takeException(), isNull);
      expect(t.getBottomRight(find.byKey(_input)).dy, lessThanOrEqualTo(360));
    },
  );

  testWidgets(
    'topic selector shows counts for actual news posts, emoji inserts without sending',
    (t) async {
      api.handlers['/question/page'] = (q) => {
        'count': 1,
        'list': [
          {'id': 'Q94', 'title': q['tag'] == 'news' ? '科技新闻' : '最新讨论'},
        ],
      };
      api.handlers['/metar/chat/topics'] = (q) => {'Q94': 12};
      await _show(t, ChatPage(hub: hub));
      await _tap(t, find.byTooltip('表情'));
      await _tap(t, find.text('🌱'));
      expect(t.widget<TextField>(find.byKey(_input)).controller!.text, '🌱');
      expect(api.commands, isEmpty);
      await _tap(t, find.byTooltip('按帖聊聊'));
      await _tap(t, find.text('科技动态'));
      expect(api.queries('/question/page').last['tag'], 'news');
      expect(api.queries('/metar/chat/topics').last, {'ids': 'Q94'});
      expect(find.textContaining('12 条聊天'), findsOneWidget);
      await _tap(t, find.text('科技新闻'));
      expect(hub.chats.single, ('lobby', 'Q94'));
    },
  );

  testWidgets(
    'bulk topic read uses maximum seen through_seq, not a future or per-post cursor',
    (t) async {
      api.handlers[_notifications] = (_) => {
        'count': 1,
        'list': [notice],
      };
      api.handlers[_notices] = (_) => {
        'count': 2,
        'items': [
          chat,
          {...chat, 'question_id': 'Q6', 'through_seq': 30},
        ],
      };
      await _show(t, MessagesPage(hub: hub, notifications: true));
      await _tap(t, find.text('全部已读'));
      await _tap(t, find.widgetWithText(FilledButton, '全部已读'));
      expect(api.puts.single.$2, {'type': 'inbox'});
      expect(api.ops('read_topic').single.$2, {
        'op': 'read_topic',
        'room_id': 'lobby',
        'seq': 30,
      });
      expect(hub.refreshes, 1);
    },
  );

  testWidgets(
    'topic loading has no dependency on an unavailable Answer inbox',
    (t) async {
      api.handlers[_notifications] = (_) =>
          throw const ApiFailure(503, 'offline', '暂不可用');
      api.handlers[_notices] = (_) => {
        'count': 1,
        'items': [chat],
      };
      await _show(t, MessagesPage(hub: hub, notifications: true));
      expect(find.text('社区通知暂不可用'), findsOneWidget);
      expect(find.text('另一篇帖子'), findsOneWidget);
      await _tap(t, find.text('另一篇帖子'));
      expect(hub.posts.single, ('Q5', null, null, 12));
      expect(api.puts, isEmpty);
    },
  );

  testWidgets(
    'reading a chat notice while Answer is slow preserves the eventual notification',
    (t) async {
      final pending = Completer<Json>();
      api.handlers[_notifications] = (_) => pending.future;
      api.handlers[_notices] = (_) => {
        'count': 1,
        'items': [chat],
      };
      await _show(t, MessagesPage(hub: hub, notifications: true));
      await t.tap(find.text('另一篇帖子'));
      await t.pump();
      pending.complete({
        'count': 1,
        'list': [notice],
      });
      await t.pumpAndSettle();
      expect(find.text('继续加油'), findsOneWidget);
      expect(find.text('另一篇帖子'), findsNothing);
      expect(api.ops('read_topic'), hasLength(1));
    },
  );

  testWidgets(
    'search never sends private keywords; reply leaves search and focuses composer',
    (t) async {
      api.handlers[_messages] = (_) =>
          _history([_message(2, '一个私密关键词'), _message(5, '其他内容')], id: '42');
      await _show(t, ChatPage(hub: hub, roomId: '42'));
      await _tap(t, find.byTooltip('聊天选项'));
      await _tap(t, find.text('搜索聊天记录'));
      await t.enterText(find.byType(TextField), '私密关键词');
      await t.pump();
      expect(find.text('其他内容'), findsNothing);
      expect(find.text('一个私密关键词'), findsOneWidget);
      await _tap(t, find.text('一个私密关键词'));
      await _tap(t, find.text('回复'));
      expect(
        t.widget<TextField>(find.byKey(_input)).controller!.text,
        '@forest ',
      );
      expect(
        api.reads.every((r) => r.$1 == _messages && !r.$2.containsKey('q')),
        isTrue,
      );
      expect(api.ops('send'), isEmpty);
    },
  );

  testWidgets(
    'new activity on a covered route is never marked read until it returns',
    (t) async {
      final pending = Completer<Json>();
      api.handlers[_messages] = (q) => q.containsKey('version')
          ? pending.future
          : _history([_message(2, '第一条')], id: '42', cursor: 2);
      await _show(t, ChatPage(hub: hub, roomId: '42'));
      await t.pump(const Duration(seconds: 3));
      await _tap(t, find.byTooltip('聊天选项'));
      pending.complete(_history([_message(3, '第二条')], id: '42', cursor: 3));
      await t.pump(const Duration(seconds: 10));
      expect(api.queries(_messages), hasLength(2));
      expect(api.ops('read'), hasLength(1));
      await t.tapAt(const Offset(10, 10));
      await t.pumpAndSettle();
      expect(api.ops('read').last.$2['seq'], 3);
    },
  );

  group('bounded local history search', () {
    Future<void> search(WidgetTester t, {bool topic = false}) async {
      await _show(
        t,
        topic
            ? ChatPage(hub: hub, questionId: 'Q7')
            : ChatPage(hub: hub, roomId: '42'),
      );
      await _tap(t, find.byTooltip('聊天选项'));
      await _tap(t, find.text('搜索聊天记录'));
      await t.enterText(find.byType(TextField), '私密关键词');
      await t.pump();
      expect(find.text('再搜 5 页'), findsOneWidget);
    }

    List<Json> pages() =>
        api.queries(_messages).where((q) => q.containsKey('before')).toList();

    testWidgets(
      'five pages per tap; subsequent batch stops at history end; read and version cursors stay independent',
      (t) async {
        var arrived = false;
        api.handlers[_messages] = (q) {
          if (q.containsKey('version')) {
            return _history(
              arrived ? [_message(31, '新到消息')] : [],
              id: '42',
              cursor: arrived ? 91 : 90,
            );
          }
          if (!q.containsKey('before'))
            return _history(
              [_message(30, '最近一条')],
              id: '42',
              more: true,
              cursor: 90,
            );
          final seq = numOf(q['before']) - 1;
          return _history(
            [_message(seq, seq == 26 ? '私密关键词在这里' : '旧消息 $seq')],
            id: '42',
            more: seq > 23,
            cursor: 300,
          );
        };
        await search(t);
        final writes = api.commands.length;
        await _tap(t, find.text('再搜 5 页'));
        expect(pages(), [
          for (var seq = 30; seq >= 26; seq--) {'room_id': '42', 'before': seq},
        ]);
        expect(find.text('私密关键词在这里'), findsOneWidget);
        expect(find.text('再搜 5 页'), findsOneWidget);
        arrived = true;
        await t.pump(const Duration(seconds: 3));
        await t.pump();
        expect(api.queries(_messages).last, {'room_id': '42', 'version': 90});
        await _tap(t, find.text('再搜 5 页'));
        expect(pages().skip(5), [
          {'room_id': '42', 'before': 25},
          {'room_id': '42', 'before': 24},
        ]);
        expect(find.text('已搜索全部可见记录'), findsOneWidget);
        expect(find.text('再搜 5 页'), findsNothing);
        expect(api.commands, hasLength(writes));
        expect(api.puts, isEmpty);
        expect(
          api.reads.every(
            (r) => r.$1 == _messages && !r.$2.toString().contains('私密关键词'),
          ),
          isTrue,
        );
      },
    );

    testWidgets(
      'cancel and edit drop late pages without consuming a topic cursor',
      (t) async {
        final first = Completer<Json>();
        final second = Completer<Json>();
        api.handlers[_messages] = (q) {
          if (q.containsKey('before'))
            return pages().length == 1 ? first.future : second.future;
          return _history(
            [_message(9, '最近一条', question: 'Q7')],
            question: 'Q7',
            more: true,
          );
        };
        await search(t, topic: true);
        final writes = api.commands.length;
        await _tap(t, find.text('再搜 5 页'));
        await _tap(t, find.text('停止搜索'));
        first.complete(
          _history(
            [_message(8, '私密关键词已取消', question: 'Q7')],
            question: 'Q7',
            more: true,
          ),
        );
        await t.pumpAndSettle();
        expect(find.text('私密关键词已取消'), findsNothing);
        await _tap(t, find.text('再搜 5 页'));
        await t.enterText(find.byType(TextField), '另一个词');
        await t.pump();
        second.complete(
          _history(
            [_message(8, '另一个词不应显示', question: 'Q7')],
            question: 'Q7',
            more: true,
          ),
        );
        await t.pumpAndSettle();
        expect(find.text('另一个词不应显示'), findsNothing);
        expect(
          pages(),
          List.filled(2, {
            'room_id': 'lobby',
            'question_id': 'Q7',
            'before': 9,
          }),
        );
        expect(api.commands, hasLength(writes));
      },
    );

    testWidgets(
      'repeated history cursor stops the batch and does not replace existing messages',
      (t) async {
        api.handlers[_messages] = (q) => _history(
          [_message(9, q.containsKey('before') ? '私密关键词错误' : '私密关键词原文')],
          id: '42',
          more: true,
        );
        await search(t);
        await _tap(t, find.text('再搜 5 页'));
        expect(pages(), hasLength(1));
        expect(find.text('私密关键词原文'), findsOneWidget);
        expect(find.text('私密关键词错误'), findsNothing);
        expect(find.text('停止搜索'), findsNothing);
        await _tap(t, find.text('再搜 5 页'));
        expect(pages().last, {'room_id': '42', 'before': 9});
      },
    );

    testWidgets('a late access denial clears results even after cancellation', (
      t,
    ) async {
      final pending = Completer<Json>();
      api.handlers[_messages] = (q) => q.containsKey('before')
          ? pending.future
          : _history([_message(11, '私密关键词原文')], id: '42', more: true);
      await search(t);
      await _tap(t, find.text('再搜 5 页'));
      await _tap(t, find.text('停止搜索'));
      pending.completeError(const ApiFailure(403, 'forbidden', '无权访问'));
      await t.pumpAndSettle();
      expect(find.text('私密关键词原文'), findsNothing);
      expect(find.text('无权访问'), findsOneWidget);
      expect(find.byType(TextField), findsNothing);
      expect(pages(), hasLength(1));
    });
    testWidgets(
      'new membership while searching drops prior text and does not read the new tail',
      (t) async {
        var joined = false;
        api.handlers[_messages] = (q) {
          if (q.containsKey('before')) joined = true;
          return joined
              ? _history(
                  [_message(20, '新成员记录')],
                  id: '42',
                  since: 20,
                  cursor: 20,
                )
              : _history([_message(11, '私密关键词原文')], id: '42', more: true);
        };
        await search(t);
        final writes = api.commands.length;
        await _tap(t, find.text('再搜 5 页'));
        expect(pages(), hasLength(1));
        expect(find.text('私密关键词原文'), findsNothing);
        expect(find.text('私密关键词'), findsNothing);
        expect(find.text('新成员记录'), findsOneWidget);
        expect(find.byTooltip('结束搜索'), findsOneWidget);
        expect(api.commands, hasLength(writes));
      },
    );

    testWidgets(
      'covering the room stops the batch even when a page returns after resuming',
      (t) async {
        final pending = Completer<Json>();
        api.handlers[_messages] = (q) => q.containsKey('before')
            ? pending.future
            : _history([_message(11, '最近一条')], id: '42', more: true);
        await search(t);
        await _tap(t, find.text('再搜 5 页'));
        await _tap(t, find.byTooltip('聊天选项'));
        await t.tapAt(const Offset(10, 10));
        await t.pumpAndSettle();
        pending.complete(
          _history([_message(9, '私密关键词过期')], id: '42', more: true),
        );
        await t.pumpAndSettle();
        expect(pages(), hasLength(1));
        expect(find.text('私密关键词过期'), findsNothing);
        expect(find.text('再搜 5 页'), findsOneWidget);
      },
    );
  });
}
