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

final _authors = find.byKey(const ValueKey('feed-authors'));
Finder _inAuthors(Finder finder) =>
    find.descendant(of: _authors, matching: finder);

void main() {
  testWidgets(
    'home uses distinct public authors, not editors or extra profile reads',
    (tester) async {
      final hub = _Hub();
      hub.api.handlers['/question/page'] = (_) => _page([
        _post('1'),
        _post('2'),
        {
          ..._post('3'),
          'user_info': {'username': 'hidden', 'display_name': '不可见作者'},
          'show': 2,
        },
        {
          ..._post('4'),
          'operation_type': 'modified',
          'user_info': null,
          'operator': {'username': 'editor', 'display_name': '最后编辑者'},
        },
        {
          ..._post('5'),
          'user_info': {'display_name': '缺少用户名'},
        },
        {
          ..._post('6'),
          'operation_type': 'asked',
          'user_info': null,
          'operator': {'username': 'other', 'display_name': '原作者'},
        },
      ]);
      await _mount(tester, HomePage(hub: hub));
      expect(find.text('metar'), findsOneWidget);
      final logo = tester.widget<Image>(find.byType(Image));
      expect(logo.image, const AssetImage('assets/brand.png'));
      expect((logo.width, logo.height), (30, 30));
      // Same nickname, two different accounts. Repeated posts add no circles.
      final avatars = _inAuthors(find.byType(Avatar));
      expect(avatars, findsNWidgets(2));
      expect(_inAuthors(find.text('原作者')), findsNWidgets(2));
      await tester.tap(avatars.first);
      expect(hub.profile, 'writer');
      await tester.tap(avatars.last);
      expect(hub.profile, 'other');
      expect(hub.post, isNull);
      expect(
        hub.api.calls.map((c) => c.$1),
        unorderedEquals(['/tags/page', '/question/page']),
      );
    },
  );

  testWidgets(
    'appending a page leaves the author strip alone; refresh and login replace it',
    (tester) async {
      final hub = _Hub();
      var refreshed = false;
      hub.api.handlers['/question/page'] = (query) {
        if (!refreshed && query['page'] == 1) return _page([_post('1')], 51);
        final name = hub.signedIn
            ? '已换号'
            : refreshed
            ? '刷新后'
            : '下一页';
        return _page([
          {
            ..._post('51'),
            'user_info': {'username': 'second', 'display_name': name},
          },
        ], 51);
      };
      await _mount(tester, HomePage(hub: hub));
      await _tap(tester, '加载更多');
      expect(find.text('帖子 51'), findsOneWidget);
      expect(_inAuthors(find.text('原作者')), findsOneWidget);
      expect(_inAuthors(find.text('下一页')), findsNothing);
      refreshed = true;
      await tester.drag(find.byType(ListView), const Offset(0, 380));
      await tester.pumpAndSettle();
      expect(_inAuthors(find.text('刷新后')), findsOneWidget);
      expect(find.text('原作者'), findsNothing);
      hub.signIn(true);
      await tester.pumpAndSettle();
      expect(find.text('刷新后'), findsNothing);
      expect(_inAuthors(find.text('已换号')), findsOneWidget);
    },
  );

  testWidgets(
    'local upload fills the story width and compact mode removes rich content without a refetch',
    (tester) async {
      tester.view.physicalSize = const Size(390, 844);
      tester.view.devicePixelRatio = 1;
      addTearDown(tester.view.resetPhysicalSize);
      addTearDown(tester.view.resetDevicePixelRatio);
      const path = '/uploads/post/sample-cover.webp';
      // Satisfy the actual image provider from memory; no request to a server.
      final provider = ResizeImage(
        NetworkImage(imageUrl(path)!),
        width: 358,
        height: 1440,
        policy: ResizeImagePolicy.fit,
      );
      final key = await provider.obtainKey(ImageConfiguration.empty);
      final frame = await tester.runAsync(
        () => createTestImage(width: 20, height: 10),
      );
      imageCache.putIfAbsent(
        key,
        () => OneFrameImageStreamCompleter(
          Future.value(ImageInfo(image: frame!)),
        ),
      );
      addTearDown(() => imageCache.evict(key));
      final hub = _Hub();
      hub.api.handlers['/question/page'] = (_) => _page([
        {
          ..._post('1'),
          'metar_kind': 'project',
          'metar_thumbnail': path,
          'description': '项目说明',
          'comments': {'count': 1, 'text': '评论内容'},
        },
      ]);
      await _mount(tester, HomePage(hub: hub));
      final cover = find.descendant(
        of: find.image(provider),
        matching: find.byType(RawImage),
      );
      final size = tester.getSize(cover);
      expect(size.width, tester.getSize(find.text('帖子 1')).width);
      expect(size.width / size.height, closeTo(1.96, .01));
      expect(
        tester.getBottomLeft(find.text('项目说明')).dy,
        lessThan(tester.getTopLeft(cover).dy),
      );
      expect(
        tester.getBottomLeft(cover).dy,
        lessThan(tester.getTopLeft(find.textContaining('评论内容')).dy),
      );
      await tester.tap(cover);
      expect(hub.post, ('1', null, null));
      await tester.tap(find.byTooltip('切换到紧凑模式'));
      await tester.pumpAndSettle();
      expect(_authors, findsNothing);
      expect(cover, findsNothing);
      expect(find.text('项目说明'), findsNothing);
      expect(find.textContaining('评论内容'), findsNothing);
      expect(find.text('项目'), findsOneWidget);
      expect(find.text('1 评论'), findsOneWidget);
      await tester.tap(find.byTooltip('切换到丰富模式'));
      await tester.pumpAndSettle();
      expect(_authors, findsOneWidget);
      expect(cover, findsOneWidget);
      expect(hub.api.forPath('/question/page'), hasLength(1));
    },
  );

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
      await tester.tap(find.text('原作者').last);
      expect(hub.profile, 'writer');
      await _tap(tester, '7 评论');
      expect(hub.post, (id, answer, '9007199254740999'));
      await _tap(tester, '帖子 $id');
      expect(hub.post, (id, null, null));
      await _tap(tester, '小青：试试这个方法');
      expect(hub.post, (id, answer, '9007199254740999'));
      await _tap(tester, '聊聊 3');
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
      // A lazy list with a shorter filter header only estimates its extent.
      await tester.dragUntilVisible(
        find.text('重试加载'),
        find.byType(ListView),
        const Offset(0, -420),
      );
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
      hub.api.handlers['/question/page'] = (_) => _page([_post('9')]);
      await _mount(tester, SearchPage(hub: hub, tag: 'flutter'));
      expect(find.text('帖子 9'), findsOneWidget);
      expect(_authors, findsNothing);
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
      expect(_authors, findsNothing);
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
      final hub = _Hub()..signIn(true);
      hub.api.handlers['/question/page'] = (_) => _page([
        {
          ..._post('a', tag: '特别长的标签' * 15),
          'metar_kind': 'tutorial',
          'title': '这是一条长标题' * 20,
          'user_info': {'username': 'reader', 'display_name': '读者' * 40},
          'contains_ai_generated': true,
          'comments': {'count': 123456789, 'text': '文字' * 50},
          'answer_count': 12345678,
        },
        for (var i = 1; i < 8; i++)
          {
            ..._post('$i'),
            'user_info': {'username': 'reader$i', 'display_name': '作者$i'},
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
      expect(find.byTooltip('消息通知'), findsOneWidget);
      expect(find.byTooltip('搜索帖子和回答'), findsOneWidget);
      expect(find.text('含 AI 生成内容'), findsOneWidget);
      expect(find.text('教程'), findsOneWidget);
      final wordmark = tester.widget<Text>(find.text('metar'));
      final colors = Theme.of(tester.element(find.text('metar'))).colorScheme;
      expect(wordmark.style!.color, colors.onSurface);
      expect(
        tester.getSize(find.image(const AssetImage('assets/brand.png'))),
        const Size.square(30),
      );
      await tester.drag(_authors, const Offset(-300, 0));
      await tester.pumpAndSettle();
      await tester.tap(_inAuthors(find.text('作者7')));
      expect(hub.profile, 'reader7');
      await tester.tap(find.byTooltip('切换到紧凑模式'));
      await tester.pumpAndSettle();
      expect(_authors, findsNothing);
      expect(find.text('12345678 回答'), findsOneWidget);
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
      expect(_authors, findsNothing);
      expect(
        tester.widget<Image>(find.byType(Image)).image,
        const AssetImage('assets/brand.png'),
      );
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
      expect(find.text('聊聊 7'), findsNothing);
      expect(find.text('帖子 11'), findsOneWidget);
      expect(hub.api.forPath('/metar/chat/topics'), hasLength(2));
    },
  );
}
