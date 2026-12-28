import 'dart:async';

import 'package:flutter_test/flutter_test.dart';
import 'package:material_ui/material_ui.dart';
import 'package:metar_community/core.dart';
import 'package:metar_community/creator.dart';
import 'package:metar_community/discover.dart';
import 'package:metar_community/hub.dart';
import 'package:metar_community/local.dart';
import 'package:metar_community/me.dart';
import 'package:shared_preferences/shared_preferences.dart';

class _Api implements Api {
  @override
  void Function()? onExpired;
  @override
  Future<Json> Function(String)? challenge;
  @override
  void dispose() {}

  @override
  Future<bool> pulseBound() async => true;

  @override
  Future<dynamic> dailySummary() async {
    reads.add(('daily', {}));
    return {
      'level': {'number': 3},
      'checkin_amount': 2,
      'checkin_preview': {'mode': 'normal', 'day': '2026-12-29', 'tickets': 0},
    };
  }

  final reads = <(String, Json)>[];
  final writes = <(String, Json, String?)>[];
  final replies = <String, FutureOr<dynamic> Function(Json)>{};
  FutureOr<dynamic> Function(Json)? command;

  _Api() {
    replies['/metar/marketplace/items'] = (_) => {'items': [], 'count': 0};
    replies['/metar/creators/profile'] = (_) => _author;
    replies['/metar/creators/activity'] = (_) => {'items': [], 'more': false};
  }

  @override
  Future<dynamic> get(String path, [Json query = const {}]) async {
    reads.add((path, query));
    final reply = replies[path];
    if (reply == null) throw StateError('Unexpected read: $path');
    return reply(query);
  }

  @override
  Future<dynamic> post(String path, Json data, {String? key}) async {
    writes.add((path, data, key));
    return command!(data);
  }

  @override
  dynamic noSuchMethod(Invocation invocation) => super.noSuchMethod(invocation);
}

class _Hub extends ChangeNotifier implements Hub {
  @override
  final _Api api = _Api();
  @override
  Json? user;
  @override
  bool get signedIn => user != null;
  @override
  String get userId => str(user?['id']);
  int logins = 0;
  (String, String?)? post;
  String? profile, web, image;

  @override
  Future<void> showImage(BuildContext context, String url) async {
    image = url;
  }

  void account(String? name) {
    user = name == null
        ? null
        : {
            'username': name,
            'id': name == 'mori' ? '17' : '41',
            'mail_status': 1,
          };
    notifyListeners();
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
    post = (id, answerId);
  }

  @override
  Future<void> openProfile(BuildContext context, String username) async {
    profile = username;
  }

  @override
  Future<void> openWeb(String path) async {
    web = path;
  }

  @override
  Future<bool> requireLogin(BuildContext context) async {
    logins++;
    return signedIn;
  }

  @override
  dynamic noSuchMethod(Invocation invocation) => super.noSuchMethod(invocation);
}

// Keep real local preferences and navigation, without starting a session.
class _MeHub extends AppHub {
  _MeHub(super.library, _Api client) : super(client: client);
  Json? viewer;
  void signIn() {
    viewer = {..._author, 'id': '17', 'question_count': 22, 'answer_count': 8};
    library.switchAccount(userId);
    notifyListeners();
  }

  @override
  Json? get user => viewer;
  @override
  String get userId => str(viewer?['id']);

  @override
  Future<bool> requireLogin(BuildContext context) async => signedIn;
}

const _author = {
  'username': 'mori',
  'display_name': '小森',
  'followers': 9,
  'signature': '写作与工具',
};
const _work = {
  'id': '701',
  'title': '阅读计时器',
  'author': _author,
  'status': 'published',
  'entry': {
    'kind': 'project',
    'summary': '记录阅读时间',
    'question_id': '9007199254740993',
    'topic': 'build',
    'work_type': 'tool',
  },
};
const _column = {
  'id': '139',
  'name': '入门笔记',
  'author': _author,
  'count': 1,
  'subscribers': 2,
};

Future<void> _show(
  WidgetTester t,
  Widget page, {
  double scale = 1,
  double width = 390,
  Brightness brightness = Brightness.dark,
  GlobalKey<NavigatorState>? navigatorKey,
}) async {
  t.view.devicePixelRatio = 1;
  t.view.physicalSize = Size(width, 850);
  addTearDown(t.view.resetPhysicalSize);
  addTearDown(t.view.resetDevicePixelRatio);
  await t.pumpWidget(
    MaterialApp(
      navigatorKey: navigatorKey,
      theme: ThemeData(brightness: brightness),
      builder: (context, child) => MediaQuery(
        data: MediaQuery.of(context)
            .copyWith(textScaler: TextScaler.linear(scale)),
        child: child!,
      ),
      home: page,
    ),
  );
  await t.pumpAndSettle();
}

Future<void> _tap(WidgetTester t, String text) async {
  final target = find.text(text).first;
  await t.ensureVisible(target);
  await t.pumpAndSettle();
  await t.tap(target);
  await t.pumpAndSettle();
}

void main() {
  testWidgets(
    'work byline opens the creator, wide cover opens the work and detail preview',
    (t) async {
      final hub = _Hub();
      const path = '/uploads/cover.webp';
      final work = {
        ..._work,
        'entry': {...obj(_work['entry']), 'cover_url': path},
        'featured': true,
        'view_count': 124,
      };
      hub.api.replies['/metar/marketplace/items'] = (_) => {
        'count': 1,
        'items': [work],
      };
      hub.api.replies['/metar/marketplace/items/701'] = (_) => {'item': work};
      // The feed has 16px side insets, the detail 18px. Serve both from memory.
      for (final width in [288, 284]) {
        final provider = ResizeImage(
          NetworkImage(imageUrl(path)!),
          width: width,
        );
        final key = await provider.obtainKey(ImageConfiguration.empty);
        final image = await t.runAsync(
          () => createTestImage(width: 20, height: 10),
        );
        imageCache.putIfAbsent(
          key,
          () => OneFrameImageStreamCompleter(
            Future.value(ImageInfo(image: image!)),
          ),
        );
        addTearDown(() => imageCache.evict(key));
      }
      await _show(
        t,
        DiscoverPage(hub: hub),
        width: 320,
        scale: 1.35,
        brightness: Brightness.light,
      );
      final cover = find.byType(RawImage);
      final title = find.text('阅读计时器');
      expect(
        t.getTopLeft(find.text('小森')).dy,
        lessThan(t.getTopLeft(title).dy),
      );
      expect(t.getSize(cover).width, t.getSize(title).width);
      expect(t.getSize(cover).aspectRatio, closeTo(1.96, .01));
      await _tap(t, '小森');
      expect(hub.profile, 'mori');
      expect(hub.api.reads, hasLength(1));
      await t.ensureVisible(cover);
      await t.pumpAndSettle();
      await t.tap(cover);
      await t.pumpAndSettle();
      expect(find.text('集市详情'), findsOneWidget);
      await t.tap(find.bySemanticsLabel('查看作品封面'));
      await t.pumpAndSettle();
      expect(hub.image, imageUrl(path));
      expect(hub.api.writes, isEmpty);
    },
  );

  testWidgets(
    'hidden milestones stay private and invalid covers do not block profile tabs',
    (t) async {
      final hub = _Hub();
      hub.api.replies['/metar/creators/profile'] = (_) => {
        ..._author,
        'display_name': '一个很长很长的公开昵称用来测试文字换行',
        'background': 'photo',
        'cover': 'not-base64!',
        'avatar_frame': 'tide',
        'badge_mode': 'hidden',
        'milestones': {'accepted': 88},
        'featured': [
          {'title': '置顶文章', 'id': '81'},
        ],
        'columns': [_column],
      };
      await _show(
        t,
        CreatorPage(hub: hub, username: 'mori'),
        width: 320,
        scale: 1.5,
      );
      expect(find.textContaining('回答被采纳', findRichText: true), findsNothing);
      expect(find.text('创作数据'), findsNothing);
      await _tap(t, '置顶文章');
      expect(hub.post, ('81', null));
      await _tap(t, '专栏');
      expect(find.text('入门笔记'), findsOneWidget);
      expect(hub.api.writes, isEmpty);
    },
  );

  testWidgets(
    'my library loads favorites only on demand, local settings and version stay reachable',
    (t) async {
      SharedPreferences.setMockInitialValues({});
      final prefs = await SharedPreferences.getInstance();
      final api = _Api();
      final hub = _MeHub(Library(prefs), api);
      addTearDown(hub.dispose);
      api.replies['/metar/experience/profile'] = (_) => {
        'level': {'number': 3},
      };
      api.replies['/personal/collection/page'] = (_) => {
        'count': 1,
        'list': [
          {
            'question': {'id': '101', 'title': '只在列表展示的收藏'},
          },
        ],
      };
      await _show(
        t,
        ListenableBuilder(
          listenable: hub,
          builder: (_, _) => MePage(hub: hub),
        ),
        width: 320,
        scale: 1.4,
        brightness: Brightness.light,
        navigatorKey: hub.nav,
      );
      await _tap(t, '我的收藏');
      expect(find.text('登录 / 注册'), findsOneWidget);
      expect(api.reads, isEmpty);
      hub.signIn();
      await t.pumpAndSettle();
      expect(find.text('Lv.3'), findsOneWidget);
      expect(find.text('写帖子'), findsOneWidget);
      expect(api.reads.single.$1, 'daily');
      await _tap(t, '我的收藏');
      expect(find.text('只在列表展示的收藏'), findsOneWidget);
      expect(api.reads.last.$2['username'], 'mori');
      await t.pageBack();
      await t.pumpAndSettle();
      await t.tap(find.byTooltip('设置'));
      await t.pumpAndSettle();
      await _tap(t, '深色');
      expect(hub.theme, ThemeMode.dark);
      await _tap(t, '记录阅读历史');
      expect(prefs.getBool('member.17.noHistory'), isTrue);
      await _tap(t, '消息与免打扰');
      await _tap(t, '站内新消息提示');
      expect(hub.showingToasts, isFalse);
      await t.pageBack();
      await t.pumpAndSettle();
      final version = find.text('METAR 社区 · 1.1.1 内测版');
      await t.scrollUntilVisible(
        version,
        230,
        scrollable: find.byType(Scrollable).first,
      );
      await t.pumpAndSettle();
      expect(version, findsOneWidget);
      expect(find.text('申请注销社区账号'), findsOneWidget);
      expect(api.writes, isEmpty);
    },
  );

  testWidgets('guest sees public work, follows native links and cannot write', (
    t,
  ) async {
    final hub = _Hub();
    hub.api.replies['/metar/marketplace/items'] = (_) => {
      'count': 1,
      'items': [_work],
    };
    hub.api.replies['/metar/marketplace/items/701'] = (_) => {
      'item': _work,
      'discussion': {'id': '998', 'title': '改进建议'},
      'counts': {'useful': 6},
    };
    await _show(t, DiscoverPage(hub: hub), width: 320, scale: 1.35);
    expect(hub.api.reads.single.$2, {
      'kind': 'project',
      'order': 'featured',
      'page': 1,
    });
    await _tap(t, '阅读计时器');
    await _tap(t, '查看原帖与回答');
    expect(hub.post, ('9007199254740993', null));
    await _tap(t, '关联讨论 · 改进建议');
    expect(hub.post, ('998', null));
    await _tap(t, '登录后关注或反馈');
    expect(hub.logins, 1);
    expect(hub.web, isNull);
    expect(hub.api.reads, hasLength(2));
    expect(hub.api.writes, isEmpty);
    expect(t.takeException(), isNull);
  });
  testWidgets(
    'market filters reset pagination and ideas never send work-only filters',
    (t) async {
      final hub = _Hub();
      hub.api.replies['/metar/marketplace/items'] = (q) => {
        'count': 2,
        'items': [
          if (q['page'] == 1)
            _work
          else
            {..._work, 'id': '702', 'title': '第二件作品'},
        ],
      };
      await _show(t, DiscoverPage(hub: hub));
      await _tap(t, '加载更多');
      expect(hub.api.reads.last.$2['page'], 2);
      expect(find.text('第二件作品'), findsOneWidget);
      await t.tap(find.byTooltip('搜索与筛选'));
      await t.pumpAndSettle();
      await t.enterText(find.byType(TextFormField), '  时间  ');
      await _tap(t, '游戏');
      await _tap(t, '互动娱乐');
      await _tap(t, '查看结果');
      expect(hub.api.reads.last.$2, {
        'kind': 'project',
        'order': 'featured',
        'page': 1,
        'q': '时间',
        'work_type': 'game',
        'topic': 'play',
      });
      await _tap(t, '想法');
      expect(hub.api.reads.last.$2, {
        'kind': 'idea',
        'order': 'featured',
        'page': 1,
        'q': '时间',
      });
      await _tap(t, '已关注');
      expect(hub.logins, 1);
      expect(hub.api.reads.last.$1, '/metar/marketplace/items');
    },
  );

  testWidgets(
    'relationship uses canonical creator, same request after timeout and readback',
    (t) async {
      final hub = _Hub()..account('reader');
      var following = false;
      hub.api.replies['/metar/creators/state'] = (_) => {
        'self': false,
        'following': following,
      };
      hub.api.replies['/metar/creators/activity'] = (_) => {
        'more': false,
        'items': [
          {'id': '820', 'answer_id': '445', 'title': '社区问答', 'created': 12345},
        ],
      };
      hub.api.command = (cmd) {
        if (hub.api.writes.length == 1) throw TimeoutException('interrupted');
        following = cmd['op'] == 'follow';
        return {'ok': true};
      };
      await _show(
        t,
        CreatorPage(hub: hub, username: 'Mori'),
        width: 320,
        scale: 1.3,
      );
      expect(find.text('创作数据'), findsNothing);
      await _tap(t, '社区问答');
      expect(hub.post, ('820', '445'));
      await _tap(t, '关注作者');
      await _tap(t, '结果未确认，重试原操作');
      final calls = hub.api.writes;
      expect(calls, hasLength(2));
      expect(calls.first.$1, '/metar/creators/command');
      expect(calls.first.$2, {'op': 'follow', 'creator': 'mori'});
      expect(calls.first.$3, isNotEmpty);
      expect(calls.last.$3, calls.first.$3);
      await _tap(t, '取消关注');
      expect(calls.last.$2, {'op': 'unfollow', 'creator': 'mori'});
      expect(calls.last.$3, isNot(calls.first.$3));
      await _tap(t, '作品');
      expect(
        hub.api.reads.any(
          (c) =>
              c.$1 == '/metar/marketplace/items' && c.$2['creator'] == 'mori',
        ),
        isTrue,
      );
      expect(hub.api.reads.any((c) => c.$1 == '/question/page'), isFalse);
    },
  );

  testWidgets(
    'public column reads chapters in service order and subscribes by column ID',
    (t) async {
      final hub = _Hub()..account('reader');
      var subscribed = false;
      hub.api.replies['/metar/creators/library'] = (_) => {
        'items': [_column],
        'more': false,
      };
      hub.api.replies['/metar/creators/column'] = (_) => {
        ..._column,
        'posts': [
          {'id': '89', 'title': '第一篇'},
        ],
      };
      hub.api.replies['/metar/creators/state'] = (_) => {
        'self': false,
        'following': subscribed,
      };
      hub.api.command = (body) {
        subscribed = true;
        return {'ok': true};
      };
      await _show(t, DiscoverPage(hub: hub));
      await _tap(t, '作者专栏');
      await _tap(t, '入门笔记');
      expect(hub.api.reads.last.$2, {'column': '139'});
      await _tap(t, '关注专栏');
      expect(hub.api.writes.single.$2, {'op': 'subscribe', 'column': '139'});
      expect(find.text('取消关注'), findsOneWidget);
      await _tap(t, '第一篇');
      expect(hub.post, ('89', null));
    },
  );
  testWidgets(
    'only verified owner sees bounded public samples, not hidden rows or missing counters as zeros',
    (t) async {
      final hub = _Hub()..account('mori');
      hub.api.replies['/metar/creators/state'] = (_) => {
        'self': true,
        'following': false,
      };
      final sample = {
        'id': 'qa1',
        'title': '样本甲',
        'user_info': _author,
        'show': 1,
        'status': 1,
        'view_count': 110,
        'answer_count': 6,
        'vote_count': -2,
        'created_at': DateTime.now().millisecondsSinceEpoch ~/ 1000,
      };
      hub.api.replies['/question/page'] = (_) => {
        'count': 400,
        'list': [
          sample,
          {
            ...sample,
            'id': 'qa2',
            'title': '样本乙',
            'status': 2,
            'view_count': 12,
            'collection_count': 3,
          },
          {...sample, 'id': 'qa3', 'title': '隐藏', 'show': 2},
          {
            ...sample,
            'id': 'qa4',
            'title': '其他作者',
            'user_info': {'username': 'reader'},
          },
          {...sample, 'id': 'qa5', 'title': '待审', 'status': 11},
          sample,
        ],
      };
      await _show(t, CreatorPage(hub: hub, username: 'mori'));
      await _tap(t, '创作数据');
      expect(hub.api.reads.last.$1, '/question/page');
      expect(hub.api.reads.last.$2, {
        'page': 1,
        'page_size': 30,
        'order': 'newest',
        'username': 'mori',
        'in_days': 30,
      });
      expect(find.text('样本 · 2 篇公开帖'), findsOneWidget);
      expect(find.text('122'), findsOneWidget);
      expect(find.text('-4'), findsOneWidget);
      expect(find.text('—'), findsOneWidget);
      expect(find.text('隐藏'), findsNothing);
      expect(find.text('其他作者'), findsNothing);
      expect(find.text('待审'), findsNothing);
      await _tap(t, '不限日期');
      expect(hub.api.reads.last.$2.containsKey('in_days'), isFalse);
      await _tap(t, '样本甲');
      expect(hub.post, ('qa1', null));
      hub.account('reader');
      await t.pumpAndSettle();
      expect(find.text('样本甲'), findsNothing);
      expect(find.text('请使用原账号查看'), findsOneWidget);
      expect(
        hub.api.reads.where((c) => c.$1 == '/question/page'),
        hasLength(2),
      );
      expect(
        hub.api.reads.every((c) => hub.api.replies.containsKey(c.$1)),
        isTrue,
      );
    },
  );

  testWidgets(
    'free event signup is confirmed, reread and cancellable; topic is not the body',
    (t) async {
      final hub = _Hub()..account('reader');
      final now = DateTime.now().millisecondsSinceEpoch ~/ 1000;
      var joined = false;
      hub.api.replies['/metar/events/mine'] = (_) => {
        'more': false,
        'items': [
          {
            'title': '开发日',
            'id': '81',
            'version': 6,
            'body': '[metar-marketplace-topic:build]\r\n欢迎参加',
            'capacity': 2,
            'registered_count': joined ? 2 : 1,
            'deadline': now + 3000,
            'starts_at': now + 3500,
            'ends_at': now + 4000,
            'joined': joined,
            'status': 'published',
          },
        ],
      };
      hub.api.command = (cmd) {
        joined = cmd['op'] == 'join';
        return {'id': '81', 'version': 6};
      };
      await _show(t, DiscoverPage(hub: hub));
      await _tap(t, '近期活动');
      expect(find.text('欢迎参加'), findsOneWidget);
      expect(find.text('集市专题 · 开发实战'), findsOneWidget);
      await _tap(t, '报名参加');
      expect(hub.api.writes, isEmpty);
      await _tap(t, '确认');
      expect(hub.api.writes.single.$1, '/metar/events/command');
      expect(hub.api.writes.single.$2, {
        'op': 'join',
        'event': {'id': '81', 'version': 6},
      });
      await _tap(t, '已报名 · 取消报名');
      await _tap(t, '确认');
      expect(hub.api.writes.last.$2['op'], 'leave');
      await _tap(t, '往期活动');
      expect(hub.api.reads.last.$2, {'page': 1, 'past': '1'});
      expect(find.text('报名参加'), findsNothing);
    },
  );

  testWidgets(
    'category order, scoped knowledge, failure and retry stay native',
    (t) async {
      final hub = _Hub();
      var first = true;
      hub.api.replies['/siteinfo'] = (_) => {
        'site_write': {
          'recommend_tags': [
            {'slug_name': 'books', 'display_name': '读书'},
            {'slug_name': 'design', 'display_name': '设计'},
          ],
        },
      };
      hub.api.replies['/metar/taxonomy/order'] = (_) => {
        'categories': ['retired', 'design', 'books'],
      };
      hub.api.replies['/question/page'] = (_) {
        if (first) {
          first = false;
          throw const FormatException();
        }
        return {
          'count': 1,
          'list': [
            {
              'title': '图标指南',
              'id': 'Qabc',
              'user_info': _author,
              'description': '<b>摘要</b>',
              'status': 1,
              'show': 1,
            },
          ],
        };
      };
      await _show(t, DiscoverPage(hub: hub));
      await _tap(t, '类别与标签');
      expect(
        t.getTopLeft(find.text('设计')).dy,
        lessThan(t.getTopLeft(find.text('读书')).dy),
      );
      expect(find.text('retired'), findsNothing);
      await _tap(t, '设计');
      await _tap(t, '重新加载');
      await _tap(t, '教程');
      expect(hub.api.reads.last.$2, {
        'page': 1,
        'page_size': 20,
        'order': 'newest',
        'metar_kind': 'tutorial',
        'tag': 'design',
      });
      expect(find.text('摘要'), findsOneWidget);
      await _tap(t, '图标指南');
      expect(hub.post, ('Qabc', null));
      expect(hub.web, isNull);
    },
  );

  testWidgets(
    'boards exclude staff, preserve large counts and route to the author',
    (t) async {
      final hub = _Hub();
      hub.api.replies['/user/ranking'] = (_) => {
        'staffs': [
          {'username': 'team'},
        ],
        'users_with_the_most_reputation': [
          {'username': 'team', 'rank': 1000},
          {..._author, 'rank': 91},
        ],
      };
      hub.api.replies['/metar/ranking'] = (q) => {
        'kind': q['kind'],
        'users': [
          {..._author, 'value': '9007199254740993', 'level': 8},
        ],
      };
      await _show(t, DiscoverPage(hub: hub));
      await _tap(t, '排行榜');
      expect(find.text('team'), findsNothing);
      expect(find.text('+91'), findsOneWidget);
      await _tap(t, '等级榜');
      expect(hub.api.reads.last.$2, {'kind': 'level'});
      expect(find.text('Lv.8 · 9007199254740993 EXP'), findsOneWidget);
      await _tap(t, '回答榜');
      expect(hub.api.reads.last.$2, {'kind': 'answers'});
      await _tap(t, '小森');
      expect(hub.profile, 'mori');
      expect(hub.web, isNull);
    },
  );

  testWidgets(
    'work feedback reads viewer state separately, rechecks counts on write, and clears on logout',
    (t) async {
      final hub = _Hub()..account('reader');
      var feedback = '';
      hub.api.replies['/metar/marketplace/items'] = (_) => {
        'count': 1,
        'items': [_work],
      };
      hub.api.replies['/metar/marketplace/items/701'] = (_) => {
        'item': _work,
        'counts': {'useful': feedback == '' ? 2 : 3},
      };
      hub.api.replies['/metar/marketplace/mine'] = (_) => {
        'following': false,
        'feedback': feedback,
        'can_feedback': true,
      };
      hub.api.command = (body) {
        feedback = body['feedback'] as String;
        return {'following': false, 'feedback': feedback, 'can_feedback': true};
      };
      await _show(t, DiscoverPage(hub: hub));
      await _tap(t, '阅读计时器');
      expect(hub.api.reads.last.$2, {'view': 'activity', 'id': '701'});
      await _tap(t, '有帮助');
      expect(hub.api.writes.single.$1, '/metar/marketplace/command');
      expect(hub.api.writes.single.$2, {
        'op': 'feedback',
        'id': '701',
        'feedback': 'useful',
      });
      expect(find.text('有帮助 3'), findsOneWidget);
      await _tap(t, '有帮助');
      expect(hub.api.writes.last.$2['feedback'], '');
      hub.account(null);
      await t.pumpAndSettle();
      expect(find.text('有帮助'), findsNothing);
      expect(find.text('登录后关注或反馈'), findsOneWidget);
    },
  );

  testWidgets(
    'slow initial work list cannot overwrite ideas, and failed board loads leave navigation usable',
    (t) async {
      final hub = _Hub();
      final projects = Completer<Json>();
      hub.api.replies['/metar/marketplace/items'] = (query) =>
          query['kind'] == 'project'
          ? projects.future
          : {
              'count': 1,
              'items': [
                {
                  'id': '10',
                  'author': _author,
                  'title': '字体想法',
                  'entry': {'kind': 'idea', 'idea_stage': 'building'},
                },
              ],
            };
      hub.api.replies['/user/ranking'] = (_) => throw const FormatException();
      await t.pumpWidget(MaterialApp(home: DiscoverPage(hub: hub)));
      await t.tap(find.text('想法'));
      await t.pumpAndSettle();
      projects.complete({
        'count': 1,
        'items': [_work],
      });
      await t.pumpAndSettle();
      expect(find.text('字体想法'), findsOneWidget);
      expect(find.text('阅读计时器'), findsNothing);
      await _tap(t, '排行榜');
      expect(find.text('重新加载'), findsOneWidget);
      await t.pageBack();
      await t.pumpAndSettle();
      await _tap(t, '工具箱');
      await _tap(t, '查找创作者');
      await t.enterText(find.byType(TextField), ' mori ');
      await _tap(t, '查看主页');
      expect(hub.profile, 'mori');
      expect(hub.web, isNull);
    },
  );

  testWidgets(
    'unconfirmed owner is not enough to read analytics; session change drops private controls',
    (t) async {
      final hub = _Hub()..account('mori');
      hub.api.replies['/metar/creators/state'] = (_) =>
          throw const FormatException();
      await _show(t, CreatorPage(hub: hub, username: 'mori'));
      expect(find.text('状态读取失败，重试'), findsOneWidget);
      expect(find.text('写作与工具'), findsOneWidget);
      expect(find.text('创作数据'), findsNothing);
      hub.account(null);
      await t.pumpAndSettle();
      await _tap(t, '登录后关注作者');
      expect(hub.logins, 1);
      expect(hub.api.reads.any((pair) => pair.$1 == '/question/page'), isFalse);
      expect(hub.api.writes, isEmpty);
    },
  );
}
