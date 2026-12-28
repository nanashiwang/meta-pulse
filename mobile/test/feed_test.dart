import 'dart:async';

import 'package:material_ui/material_ui.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:metar_community/core.dart';
import 'package:metar_community/feed.dart';

class _Api implements Api {
  final calls = <(String, Json)>[];
  final handlers = <String, FutureOr<dynamic> Function(Json)>{};

  @override
  Future<dynamic> get(String path, [Json query = const {}]) async {
    calls.add((path, query));
    if (handlers.containsKey(path)) return handlers[path]!(query);
    return switch (path) {
      '/tags/page' => {
        'count': 1,
        'list': [_tag],
      },
      '/tags/following' => <Json>[],
      '/metar/chat/topics' => <String, int>{},
      '/question/page' || '/search' => _page([]),
      _ => throw StateError('Unexpected read: $path'),
    };
  }

  List<Json> forPath(String path) => [
    for (final c in calls)
      if (c.$1 == path) c.$2,
  ];

  @override
  dynamic noSuchMethod(Invocation invocation) => super.noSuchMethod(invocation);
}

class _Hub extends ChangeNotifier implements Hub {
  @override
  ({int chats, int notices}) get unreadByTab => (chats: 0, notices: 0);
  @override
  final _Api api = _Api();
  @override
  bool compact = false;
  @override
  List<String> interests = [];
  @override
  List<Json> history = [];
  @override
  Json? user;
  @override
  bool get signedIn => user != null;
  @override
  String get userId => str(user?['id']);
  int logins = 0;
  String? profile;
  (String, String?, String?)? post;
  (String, String?)? chat;
  (String, String)? search;

  void signIn(bool value) {
    user = value ? {'id': '42', 'mail_status': 1} : null;
    notifyListeners();
  }

  @override
  Future<bool> requireLogin(BuildContext context) async {
    logins++;
    return signedIn;
  }

  @override
  Future<void> openChat(
    BuildContext context, {
    String roomId = 'lobby',
    String? questionId,
  }) async {
    chat = (roomId, questionId);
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
    post = (id, answerId, commentId);
  }

  @override
  Future<void> openProfile(BuildContext context, String username) async {
    profile = username;
  }

  @override
  Future<void> openSearch(
    BuildContext context, {
    String query = '',
    String tag = '',
  }) async {
    search = (query, tag);
  }

  @override
  Future<void> setCompact(bool value) async {
    compact = value;
    notifyListeners();
  }

  @override
  Future<void> setInterests(List<String> tags) async {
    interests = tags;
    notifyListeners();
  }

  @override
  dynamic noSuchMethod(Invocation invocation) => super.noSuchMethod(invocation);
}

const _tag = {'slug_name': 'flutter', 'display_name': '移动开发'};
Json _page(List<Json> list, [int? count]) => {
  'count': count ?? list.length,
  'list': list,
};
Json _post(String id, {String? tag}) => {
  'id': id,
  'title': '帖子 $id',
  'user_info': {'username': 'writer', 'display_name': '原作者'},
  'created_at': 1700000000,
  'show': 1,
  'status': 1,
  'accepted_answer_id': '0',
  'answer_count': 2,
  'comments': {'count': 0},
  'tags': [
    if (tag != null) {'slug_name': tag},
  ],
};

Future<void> _mount(WidgetTester tester, Widget page) async {
  await tester.pumpWidget(MaterialApp(home: page));
  await tester.pumpAndSettle();
}

Future<void> _tap(WidgetTester tester, String text) async {
  final target = find.text(text).first;
  await tester.ensureVisible(target);
  await tester.pumpAndSettle();
  await tester.tap(target);
  await tester.pumpAndSettle();
}

void main() {
  testWidgets(
    'real order and tag filters; only the help view requests unsolved help',
    (tester) async {
      final hub = _Hub();
      await _mount(tester, HomePage(hub: hub));
      Json last() => hub.api.forPath('/question/page').last;
      expect(last(), {'page': 1, 'page_size': 50, 'order': 'active'});
      expect(hub.api.forPath('/tags/following'), isEmpty);
      await _tap(tester, '移动开发');
      await _tap(tester, '求助');
      expect(last(), {
        'page': 1,
        'page_size': 50,
        'order': 'newest',
        'tag': 'flutter',
        'metar_kind': 'help',
        'unsolved': '1',
      });
      await tester.tap(find.byTooltip('搜索帖子和回答'));
      expect(hub.search, ('', 'flutter'));
      for (final choice in {
        '最近活跃': 'recent',
        '最新发布': 'newest',
        '热门': 'hot',
        '高赞': 'score',
        '待回答': 'unanswered',
      }.entries) {
        await _tap(tester, choice.key);
        expect(last(), {
          'page': 1,
          'page_size': 50,
          'order': choice.value,
          'tag': 'flutter',
        });
      }
      await _tap(tester, '精选');
      expect(last(), {
        'page': 1,
        'page_size': 50,
        'order': 'score',
        'tag': 'feeds',
      });
    },
  );

  testWidgets(
    'counts, comment anchor, author, member lobby and compact preference',
    (tester) async {
      const id = '1001000000000000001';
      const answer = '1002000000000000002';
      final hub = _Hub()..signIn(true);
      hub.api.handlers['/question/page'] = (_) => _page([
        {
          ..._post(id),
          'description': '详细的正文摘要',
          'operation_type': 'answered',
          'operator': {'username': 'editor', 'display_name': '编辑者'},
          'metar_kind': 'help',
          'accepted_answer_id': answer,
          'comments': {
            'count': 7,
            'comment_id': '9007199254740999',
            'answer_id': answer,
            'name': '小青',
            'text': '试试这个方法',
          },
        },
      ]);
      hub.api.handlers['/metar/chat/topics'] = (_) => {id: 3};
      await _mount(tester, HomePage(hub: hub));
      expect(hub.api.forPath('/metar/chat/topics'), [
        {'ids': id},
      ]);
      expect(find.text('已解决'), findsOneWidget);
      expect(find.text('编辑者'), findsNothing);
      expect(find.text('2 回答'), findsOneWidget);
      await _tap(tester, '原作者');
      expect(hub.profile, 'writer');
      await _tap(tester, '7 评论');
      expect(hub.post, (id, answer, '9007199254740999'));
      await _tap(tester, '帖子 $id');
      expect(hub.post, (id, null, null));
      await _tap(tester, '小青：试试这个方法');
      expect(hub.post, (id, answer, '9007199254740999'));
      await _tap(tester, '3 相关聊天');
      expect(hub.chat, ('lobby', id));
      await _tap(tester, '公共聊天室');
      expect(hub.chat, ('lobby', null));
      await tester.tap(find.byTooltip('切换到紧凑模式'));
      await tester.pumpAndSettle();
      expect(hub.compact, isTrue);
      expect(find.text('详细的正文摘要'), findsNothing);
      expect(find.text('小青：试试这个方法'), findsNothing);
      expect(find.text('7 评论'), findsOneWidget);
      expect(hub.api.forPath('/question/page'), hasLength(1));
    },
  );

  testWidgets(
    'guest never asks for member counts or feed; member timeline keeps post and answer events',
    (tester) async {
      final hub = _Hub();
      hub.api.handlers['/question/page'] = (_) => _page([_post('aB9')]);
      hub.api.handlers['/metar/creators/feed'] = (q) => {
        'items': [
          {
            'id': '41',
            'title': '关注的帖子',
            'username': 'abc',
            'created': 1700000000,
          },
          {
            'id': '41',
            'title': '关注的回答',
            'username': 'def',
            'answer_id': '95',
            'created': 1699999000,
          },
        ],
        'more': false,
      };
      await _mount(tester, HomePage(hub: hub));
      await _tap(tester, '聊聊');
      expect(hub.logins, 1);
      expect(hub.chat, isNull);
      await _tap(tester, '关注');
      expect(find.text('去登录'), findsOneWidget);
      expect(hub.api.forPath('/metar/creators/feed'), isEmpty);
      expect(hub.api.forPath('/metar/chat/topics'), isEmpty);
      hub.signIn(true);
      await tester.pumpAndSettle();
      await _tap(tester, '关注');
      expect(hub.api.forPath('/metar/creators/feed'), [
        {'page': 1},
      ]);
      expect(find.text('关注的帖子'), findsOneWidget);
      await _tap(tester, '关注的回答');
      expect(hub.post, ('41', '95', null));
      hub.signIn(false);
      await tester.pumpAndSettle();
      expect(find.text('关注的回答'), findsNothing);
      expect(find.text('帖子 aB9'), findsOneWidget);
    },
  );

  testWidgets(
    'ranks locally by selected interests then history, without user signals in queries',
    (tester) async {
      final hub = _Hub()
        ..compact = true
        ..history = [_post('54', tag: 'recent')]
        ..interests = ['flutter'];
      hub.api.handlers['/question/page'] = (_) => _page([
        _post('1', tag: 'recent'),
        _post('2', tag: 'flutter'),
        _post('3'),
        {..._post('4', tag: 'flutter'), 'show': 2},
      ]);
      await _mount(tester, HomePage(hub: hub));
      double y(String id) => tester.getTopLeft(find.text('帖子 $id')).dy;
      expect(y('1'), lessThan(y('2')));
      await _tap(tester, '推荐');
      expect(y('2'), lessThan(y('1')));
      expect(y('1'), lessThan(y('3')));
      expect(find.text('帖子 4'), findsNothing);
      await _tap(tester, '选兴趣');
      await _tap(tester, '移动开发');
      await _tap(tester, '保存兴趣');
      expect(hub.interests, isEmpty);
      expect(y('1'), lessThan(y('2')));
      for (final request in hub.api.forPath('/question/page')) {
        expect(request, {'page': 1, 'page_size': 50, 'order': 'active'});
      }
    },
  );

  testWidgets(
    'slow tag directory and a late page cannot replace a new filter',
    (tester) async {
      final hub = _Hub();
      final oldPage = Completer<Json>();
      final tags = Completer<Json>();
      hub.api.handlers['/tags/page'] = (_) => tags.future;
      hub.api.handlers['/question/page'] = (q) =>
          q['order'] == 'active' ? oldPage.future : _page([_post('2')]);
      await tester.pumpWidget(MaterialApp(home: HomePage(hub: hub)));
      await tester.pump();
      await tester.tap(find.text('最新发布'));
      await tester.pump();
      await tester.pump();
      expect(find.text('帖子 2'), findsOneWidget);
      tags.completeError(StateError('offline'));
      oldPage.complete(_page([_post('1')]));
      await tester.pumpAndSettle();
      expect(find.text('重试标签'), findsOneWidget);
      expect(find.text('帖子 1'), findsNothing);
      expect(find.text('帖子 2'), findsOneWidget);
    },
  );

  testWidgets(
    'load more retries the same offset and keeps the help filter; pull refresh starts over',
    (tester) async {
      final hub = _Hub()..compact = true;
      var fail = true;
      hub.api.handlers['/question/page'] = (q) {
        if (q['unsolved'] != '1') return _page([]);
        if (q['page'] == 1)
          return _page(List.generate(50, (i) => _post('${i + 1}')), 52);
        if (fail) {
          fail = false;
          throw StateError('offline');
        }
        return _page([_post('50'), _post('51')], 52);
      };
      await _mount(tester, HomePage(hub: hub));
      await _tap(tester, '求助');
      final scroll = tester.widget<ListView>(find.byType(ListView)).controller!;
      scroll.jumpTo(scroll.position.maxScrollExtent);
      await tester.pumpAndSettle();
      await _tap(tester, '重试加载');
      scroll.jumpTo(scroll.position.maxScrollExtent);
      await tester.pumpAndSettle();
      expect(find.text('帖子 50'), findsOneWidget);
      expect(find.text('帖子 51'), findsOneWidget);
      final calls = hub.api.forPath('/question/page');
      expect(calls.last, {
        'order': 'newest',
        'metar_kind': 'help',
        'unsolved': '1',
        'page_size': 10,
        'page': 6,
      });
      expect(calls[calls.length - 2], calls.last);
      scroll.jumpTo(0);
      await tester.pumpAndSettle();
      await tester.drag(find.byType(ListView), const Offset(0, 380));
      await tester.pumpAndSettle();
      expect(hub.api.forPath('/question/page').last['page'], 1);
    },
  );

  testWidgets(
    'bare tag uses a question page; keyword and filters use Answer search, including answer links',
    (tester) async {
      final hub = _Hub();
      hub.api.handlers['/search'] = (_) => _page([
        {
          'object_type': 'answer',
          'object': {
            'question_id': 'Q42',
            'id': 'a97',
            'title': '新版 API 的讨论',
            'accepted': true,
            'excerpt': '匹配的回答',
            'created_at': 1700000000,
            'user_info': {'username': 'name', 'display_name': '答主'},
          },
        },
      ]);
      await _mount(tester, SearchPage(hub: hub, tag: 'flutter'));
      expect(hub.api.forPath('/question/page').single['tag'], 'flutter');
      expect(hub.api.forPath('/search'), isEmpty);
      await tester.enterText(find.byType(TextField), ' API ');
      await tester.testTextInput.receiveAction(TextInputAction.search);
      await tester.pumpAndSettle();
      expect(hub.api.forPath('/search').single, {
        'q': 'API',
        'tag': 'flutter',
        'size': 30,
        'order': 'relevance',
        'page': 1,
      });
      await _tap(tester, '筛选');
      await _tap(tester, '仅标题');
      await _tap(tester, '高赞');
      await _tap(tester, '近 30 天');
      final fields = find.descendant(
        of: find.byType(BottomSheet),
        matching: find.byType(TextField),
      );
      await tester.enterText(fields.first, ' @name ');
      await tester.enterText(fields.last, '#dart');
      await _tap(tester, '应用筛选');
      expect(hub.api.forPath('/search').last, {
        'q': 'API',
        'tag': 'dart',
        'author': 'name',
        'days': 30,
        'scope': 'title',
        'size': 30,
        'order': 'score',
        'page': 1,
      });
      expect(find.text('已采纳'), findsOneWidget);
      await _tap(tester, '新版 API 的讨论');
      expect(hub.post, ('Q42', 'a97', null));
      await _tap(tester, '答主');
      expect(hub.profile, 'name');
      await _tap(tester, '筛选');
      await _tap(tester, '重置');
      await _tap(tester, '应用筛选');
      expect(hub.api.forPath('/search').last, {
        'q': 'API',
        'size': 30,
        'order': 'relevance',
        'page': 1,
      });
    },
  );

  testWidgets(
    'search validates Unicode length, retries failure, then keeps the submitted query while paging',
    (tester) async {
      final hub = _Hub();
      var fail = true;
      hub.api.handlers['/search'] = (q) {
        if (fail) {
          fail = false;
          throw StateError('offline');
        }
        final offset = ((q['page'] as int) - 1) * 30;
        return _page(
          List.generate(
            offset < 60 ? 30 : 4,
            (i) => {
              'object_type': 'question',
              'object': _post('${i + offset + 1}'),
            },
          ),
          64,
        );
      };
      await _mount(tester, SearchPage(hub: hub, query: '🚀' * 61));
      expect(hub.api.forPath('/search'), isEmpty);
      await tester.enterText(find.byType(TextField), '模型');
      await _tap(tester, '搜索');
      expect(find.byType(FailureView), findsOneWidget);
      tester.widget<FailureView>(find.byType(FailureView)).retry();
      await tester.pumpAndSettle();
      expect(find.text('找到 64 条结果'), findsOneWidget);
      await tester.enterText(find.byType(TextField), '正在输入');
      final scroll = tester.widget<ListView>(find.byType(ListView)).controller!;
      for (var i = 0; i < 4; i++) {
        scroll.jumpTo(scroll.position.maxScrollExtent);
        await tester.pumpAndSettle();
      }
      expect(find.text('帖子 64'), findsOneWidget);
      final calls = hub.api.forPath('/search');
      expect(calls.map((q) => q['page']), [1, 1, 2, 3]);
      expect(calls.every((q) => q['q'] == '模型' && q['size'] == 30), isTrue);
    },
  );

  testWidgets(
    'narrow dark layout handles long names, labels and large counts',
    (tester) async {
      tester.view.physicalSize = const Size(320, 640);
      tester.view.devicePixelRatio = 1;
      addTearDown(tester.view.resetPhysicalSize);
      addTearDown(tester.view.resetDevicePixelRatio);
      final hub = _Hub();
      hub.api.handlers['/question/page'] = (_) => _page([
        {
          ..._post('a', tag: '特别长的标签' * 15),
          'title': '这是一条长标题' * 20,
          'user_info': {'username': 'reader', 'display_name': '读者' * 40},
          'contains_ai_generated': true,
          'comments': {'count': 123456789, 'text': '文字' * 50},
          'answer_count': 12345678,
        },
      ]);
      await tester.pumpWidget(
        MaterialApp(
          theme: ThemeData.dark(),
          builder: (context, child) => MediaQuery(
            data: MediaQuery.of(context)
                .copyWith(textScaler: const TextScaler.linear(1.6)),
            child: child!,
          ),
          home: HomePage(hub: hub),
        ),
      );
      await tester.pumpAndSettle();
      expect(find.byTooltip('公共聊天室'), findsOneWidget);
      expect(find.text('含 AI 生成内容'), findsOneWidget);
      expect(tester.takeException(), isNull);
    },
  );

  testWidgets(
    'followed tags are independent of creator activity and optional chat failures',
    (tester) async {
      final hub = _Hub()..signIn(true);
      hub.api.handlers['/tags/following'] = (_) => [
        {'slug_name': 'rust', 'display_name': '系统编程'},
        _tag,
      ];
      hub.api.handlers['/metar/chat/topics'] = (_) =>
          throw StateError('offline');
      hub.api.handlers['/question/page'] = (_) => _page([
        {
          ..._post('482'),
          'user_info': null,
          'operation_type': 'modified',
          'operator': {'username': 'editor', 'display_name': '编辑者'},
          'comments': null,
          'accepted_answer_id': '0',
          'metar_thumbnail': '/uploads/post/../../private.png',
        },
      ]);
      await _mount(tester, HomePage(hub: hub));
      expect(find.text('移动开发'), findsOneWidget);
      expect(find.text('编辑者'), findsNothing);
      expect(find.text('已采纳'), findsNothing);
      expect(find.text('0 评论'), findsNothing);
      expect(find.byType(Image), findsNothing);
      await _tap(tester, '系统编程');
      expect(hub.api.forPath('/question/page').last['tag'], 'rust');
      expect(hub.api.forPath('/metar/creators/feed'), isEmpty);
      expect(find.text('帖子 482'), findsOneWidget);
      await _tap(tester, '聊聊');
      expect(hub.chat, ('lobby', '482'));
      hub.signIn(false);
      await tester.pumpAndSettle();
      expect(find.text('系统编程'), findsNothing);
    },
  );

  testWidgets(
    'member chat counts are batched before ranking and discarded on logout',
    (tester) async {
      final hub = _Hub()
        ..signIn(true)
        ..interests = ['flutter'];
      final counts = Completer<Json>();
      hub.api.handlers['/question/page'] = (_) =>
          _page([_post('11'), _post('12', tag: 'flutter'), _post('11')]);
      hub.api.handlers['/metar/chat/topics'] = (_) => counts.future;
      await _mount(tester, HomePage(hub: hub));
      await _tap(tester, '推荐');
      expect(hub.api.forPath('/metar/chat/topics').last, {'ids': '11,12'});
      hub.signIn(false);
      await tester.pumpAndSettle();
      counts.complete({'12': 7});
      await tester.pumpAndSettle();
      expect(find.text('7 相关聊天'), findsNothing);
      expect(find.text('帖子 11'), findsOneWidget);
      expect(hub.api.forPath('/metar/chat/topics'), hasLength(2));
    },
  );
}
