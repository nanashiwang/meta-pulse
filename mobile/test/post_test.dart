import 'dart:async';

import 'package:flutter_markdown_plus/flutter_markdown_plus.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:material_ui/material_ui.dart';
import 'package:metar_community/core.dart';
import 'package:metar_community/post.dart';

const _q = '10010000000000001';
const _a = '10020000000000001';
const _c = '10030000000000001';
const _member = {
  'id': '42',
  'username': 'mei',
  'display_name': '小梅',
  'mail_status': 1,
};
const _author = {'id': '99', 'username': 'qing', 'display_name': '阿青'};

Json _answer(String id, {int status = 1}) => {
  'id': id,
  'question_id': _q,
  'content': '正文 $id',
  'user_info': _author,
  'vote_count': 5,
  'status': status,
  'accepted': 1,
};

Json _comment(String parent, String id, String text) => {
  'comment_id': id,
  'object_id': parent,
  'original_text': text,
  'user_id': '99',
  'user_display_name': '阿青',
  'username': 'qing',
  'created_at': 1700000000,
  'vote_count': 3,
};

Json _line(int seq, {bool mine = true}) => {
  'seq': seq,
  'sender': mine ? _member : _author,
  'question_id': _q,
  'created_at': 1700000000,
  'body': '成员消息 $seq',
};

class _Api implements Api {
  Json question = {
    'id': _q,
    'title': '如何预览排版？',
    'status': 1,
    'show': 1,
    'pin': 1,
    'content': '这里有 **重点** 和 `代码`',
    'user_info': _author,
    'tags': [
      {'slug_name': 'tools', 'display_name': '工具'},
    ],
    'vote_count': 7,
    'answer_count': 1,
    'metar_kind': 'help',
  };
  List<Json> answers = [_answer(_a)];
  final comments = <String, List<Json>>{};
  final reads = <(String, Json)>[];
  final writes = <(String, Json, String?)>[];
  Json poll = {'exists': false};
  List<Json> messages = [];
  bool owner = false;
  FutureOr<dynamic> Function(String, Json)? read;
  FutureOr<dynamic> Function(String, Json)? write;

  Json chatPage(List<Json> lines, {bool more = false, int cursor = 7}) => {
    'room': {'kind': 'lobby'},
    'cursor': cursor,
    'has_more': more,
    'topic': {
      'id': _q,
      'owner': owner,
      'count': messages.length,
      'speakers': 1,
    },
    'messages': lines,
  };

  dynamic handle(String path, Json query) {
    switch (path) {
      case '/question/info':
        return question;
      case '/answer/page':
        return {'count': answers.length, 'list': answers};
      case '/comment':
        return comments.values
            .expand((lines) => lines)
            .where((line) => line['comment_id'] == query['id'])
            .firstOrNull;
      case '/comment/page':
        final list = comments[query['object_id']] ?? [];
        return {'count': list.length, 'list': list};
      case '/metar/polls':
      case '/metar/polls/mine':
        return poll;
      case '/metar/chat/messages':
        return chatPage(messages);
      case '/reasons':
        return [
          {'reason_type': 91, 'name': '其他问题', 'content_type': 'textarea'},
        ];
      default:
        throw StateError('Unexpected read $path');
    }
  }

  @override
  Future<dynamic> get(String path, [Json query = const {}]) async {
    reads.add((path, query));
    return read != null ? read!(path, query) : handle(path, query);
  }

  @override
  Future<dynamic> post(String path, Json body, {String? key}) async {
    writes.add((path, body, key));
    if (write != null) return write!(path, body);
    switch (path) {
      case '/vote/up':
        return body['is_cancel'] == true
            ? {'votes': 7, 'vote_status': ''}
            : {'votes': 8, 'vote_status': 'vote_up'};
      case '/vote/down':
        return {'votes': 6, 'vote_status': 'vote_down'};
      case '/collection/switch':
        return {'object_collection_count': 4};
      case '/follow':
        return {'is_followed': true, 'follows': 18};
      case '/comment':
        final parent = str(body['object_id']);
        final line = _comment(parent, '107', str(body['original_text']));
        (comments[parent] ??= []).insert(0, line);
        return line;
      case '/answer/acceptance':
      case '/report':
        return null;
      default:
        throw StateError('Unexpected write $path');
    }
  }

  @override
  dynamic noSuchMethod(Invocation invocation) => super.noSuchMethod(invocation);
}

class _Hub extends ChangeNotifier implements Hub {
  @override
  final _Api api = _Api();
  @override
  Json? user = _member;
  @override
  bool get signedIn => user != null;
  @override
  String get userId => str(user?['id']);
  int login = 0;
  Json? historyItem, saved;
  String? shared, assistantText, composed, composedFor, openedChat;

  String? profile, searched, image;

  @override
  Future<void> showImage(BuildContext context, String url) async {
    image = url;
  }

  (String, String?, String?)? destination;

  @override
  Future<void> openPost(
    BuildContext context,
    String id, {
    String? answerId,
    String? commentId,
    int? chatSeq,
    bool draftChat = false,
  }) async {
    destination = (id, answerId, commentId);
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
    searched = tag;
  }

  void logout() {
    user = null;
    notifyListeners();
  }

  @override
  Future<bool> requireLogin(BuildContext context) async {
    login++;
    return signedIn;
  }

  @override
  Future<void> rememberPost(Json question) async {
    historyItem = question;
  }

  @override
  Future<void> saveOffline(Json question, List<Json> answers) async {
    saved = {'question': question, 'answers': answers};
  }

  @override
  Future<void> share(String path, {String? title}) async {
    shared = path;
  }

  @override
  Future<void> compose(
    BuildContext context, {
    String? questionId,
    String? initialText,
    String? kind,
  }) async {
    composedFor = questionId;
    composed = initialText;
  }

  @override
  Future<void> assistant(
    BuildContext context, {
    String? text,
    String? title,
  }) async {
    assistantText = text;
  }

  @override
  Future<void> openChat(
    BuildContext context, {
    String roomId = 'lobby',
    String? questionId,
  }) async {
    openedChat = questionId;
  }

  @override
  dynamic noSuchMethod(Invocation invocation) => super.noSuchMethod(invocation);
}

Future<void> _render(
  WidgetTester tester,
  _Hub hub, {
  Json? snapshot,
  String? answer,
  String? comment,
  int? seq,
  bool draft = false,
  double scale = 1,
  bool dark = false,
}) async {
  tester.view.devicePixelRatio = 1;
  tester.view.physicalSize = const Size(320, 690);
  addTearDown(tester.view.resetPhysicalSize);
  addTearDown(tester.view.resetDevicePixelRatio);
  await tester.pumpWidget(
    MaterialApp(
      theme: dark ? ThemeData.dark() : ThemeData.light(),
      home: MediaQuery(
        data: MediaQueryData(
          size: const Size(320, 690),
          textScaler: TextScaler.linear(scale),
        ),
        child: PostPage(
          hub: hub,
          id: _q,
          answerId: answer,
          commentId: comment,
          snapshot: snapshot,
          chatSeq: seq,
          draftChat: draft,
        ),
      ),
    ),
  );
  await tester.pumpAndSettle();
}

Future<void> _tap(WidgetTester tester, Finder finder) async {
  await tester.ensureVisible(finder);
  await tester.pumpAndSettle();
  await tester.tap(finder);
  await tester.pumpAndSettle();
}

Finder _md(String text) =>
    find.byWidgetPredicate((w) => w is MarkdownBody && w.data == text);

void main() {
  testWidgets(
    'offline renders only public Markdown, with no requests or member actions',
    (t) async {
      final h = _Hub();
      final question = {
        ...h.api.question,
        'content': '# 标题\n\n> 说明\n\n```dart\nprint(1);\n```\n\n![图](/uploads/photo.png)',
        'user_info': {..._author, 'avatar': '/uploads/head.png'},
      };
      await _render(
        t,
        h,
        snapshot: {
          'question': question,
          'answers': [
            {..._answer(_a), 'accepted': 2},
            _answer('hidden', status: 11),
            {..._answer('other'), 'question_id': 'wrong'},
          ],
        },
        dark: true,
        scale: 1.6,
      );
      expect(find.text('离线副本'), findsOneWidget);
      expect(find.text('已采纳'), findsOneWidget);
      expect(_md('正文 $_a'), findsOneWidget);
      expect(find.byType(MarkdownBody), findsNWidgets(2));
      expect(find.byType(Image), findsNothing);
      expect(find.text('写回答'), findsNothing);
      expect(find.text('相关聊天'), findsNothing);
      expect(h.api.reads, isEmpty);
      expect(h.historyItem, isNull);
      expect(t.takeException(), isNull);
    },
  );

  testWidgets(
    'article illustration uses the reading width and only opens the allowed image',
    (t) async {
      const path = '/uploads/post/illustration.png';
      final provider = NetworkImage(imageUrl(path)!);
      final frame = await t.runAsync(
        () => createTestImage(width: 20, height: 10),
      );
      imageCache.putIfAbsent(
        provider,
        () => OneFrameImageStreamCompleter(
          Future.value(ImageInfo(image: frame!)),
        ),
      );
      addTearDown(() => imageCache.evict(provider));
      final h = _Hub();
      h.api.question['content'] =
          '![插图]($path)\n\n![外部](https://example.org/a.png)';
      await _render(t, h);
      final art = find.image(provider);
      final size = t.getSize(art);
      expect(size.width, t.getSize(find.text('如何预览排版？')).width);
      expect(size.aspectRatio, closeTo(2, .01));
      expect(find.text('〔外部〕'), findsOneWidget);
      expect(h.image, isNull);
      await _tap(t, art);
      expect(h.image, imageUrl(path));
      expect(h.api.writes, isEmpty);
    },
  );

  testWidgets('hidden detail does not fetch children or enter history', (
    t,
  ) async {
    final h = _Hub();
    h.api.question['show'] = 2;
    await _render(t, h);
    expect(find.text('帖子不存在或已不可见'), findsOneWidget);
    expect(h.api.reads.single.$1, '/question/info');
    expect(h.api.reads.single.$2, {'id': _q});
    expect(h.historyItem, isNull);
    expect(find.text('如何预览排版？'), findsNothing);
  });

  testWidgets(
    'guest reads public threads but must log in before writes and chat',
    (t) async {
      final h = _Hub()..user = null;
      h.api.comments[_q] = [_comment(_q, _c, '有个问题')];
      await _render(t, h, scale: 1.4);
      expect(_md('有个问题'), findsOneWidget);
      expect(
        h.api.reads.map((r) => r.$1),
        isNot(contains('/metar/chat/messages')),
      );
      expect(h.api.reads.map((r) => r.$1), contains('/metar/polls'));
      await _tap(t, find.text('赞同 7'));
      await _tap(t, find.text('评论帖子').last);
      await _tap(t, find.text('写回答'));
      await _tap(t, find.byTooltip('相关聊天'));
      expect(h.openedChat, isNull);
      expect(h.login, 4);
      expect(h.api.writes, isEmpty);
      expect(h.composedFor, isNull);
    },
  );

  testWidgets(
    'narrow dock keeps the original post in scope and restores comment drafts',
    (t) async {
      final h = _Hub();
      h.api.question.addAll({
        'created_at': '2026-01-10T00:00:00Z',
        'content': '较长的帖子正文。' * 30,
        'user_info': {..._author, 'display_name': '一个很长的社区昵称' * 3},
      });
      h.api.comments[_q] = [_comment(_q, _c, '原帖评论')];
      await _render(t, h, dark: true, scale: 1.8);
      expect(
        t.getTopLeft(find.byType(Avatar).first).dy,
        lessThan(t.getTopLeft(find.text('如何预览排版？')).dy),
      );
      expect(find.text(ago(h.api.question['created_at'])), findsOneWidget);
      expect(find.widgetWithText(Badge, '1'), findsOneWidget);
      await _tap(t, find.byTooltip('跳到回答'));
      expect(t.getTopLeft(find.text('1 条回答')).dy, inInclusiveRange(0, 620));
      await _tap(t, find.byTooltip('相关聊天'));
      expect(h.openedChat, _q);
      await _tap(t, find.byTooltip('收藏帖子'));
      expect(h.api.writes.single.$2['object_id'], _q);
      expect(find.byTooltip('取消收藏帖子'), findsOneWidget);
      await _tap(t, find.byTooltip('评论帖子'));
      await t.enterText(find.byType(TextField), '先存一下');
      await _tap(t, find.text('包含 AI 生成内容'));
      await _tap(t, find.byTooltip('关闭'));
      await _tap(t, find.byTooltip('评论帖子'));
      expect(find.text('先存一下'), findsOneWidget);
      expect(t.widget<Checkbox>(find.byType(Checkbox)).value, isTrue);
      await _tap(t, find.text('发表评论'));
      expect(h.api.writes.last.$2['object_id'], _q);
      expect(h.api.writes.last.$2['contains_ai_generated'], isTrue);
      expect(find.widgetWithText(Badge, '2'), findsOneWidget);
      expect(t.takeException(), isNull);
    },
  );

  testWidgets(
    'operation restrictions and inactive members do not expose draft or chat data',
    (t) async {
      final h = _Hub()..user = {..._member, 'mail_status': 2};
      h.api.question['operation'] = {'type': 'restricted'};
      h.api.messages = [_line(7)];
      await _render(t, h, seq: 7, draft: true);
      expect(find.text('写回答'), findsNothing);
      expect(find.text('成员消息 7'), findsNothing);
      expect(find.byType(Checkbox), findsNothing);
      expect(find.byType(TextField), findsNothing);
      expect(
        h.api.reads.map((r) => r.$1),
        isNot(contains('/metar/chat/messages')),
      );
      expect(h.api.writes, isEmpty);
      expect(h.composedFor, isNull);
    },
  );

  testWidgets(
    'comment-only deep link resolves an off-page answer, shares and replies to that comment',
    (t) async {
      final h = _Hub();
      h.api.answers = [_answer('different')];
      h.api.comments[_a] = [_comment(_a, _c, '精确定位')];
      h.api.read = (path, query) => path == '/answer/info'
          ? {'info': _answer(_a), 'question': h.api.question}
          : h.api.handle(path, query);
      await _render(t, h, comment: _c);
      expect(h.api.reads.where((r) => r.$1 == '/answer/info').single.$2, {
        'id': _a,
      });
      expect(
        h.api.reads
            .singleWhere(
              (r) => r.$1 == '/comment/page' && r.$2['comment_id'] == _c,
            )
            .$2['object_id'],
        _a,
      );
      expect(_md('精确定位'), findsOneWidget);
      expect(t.getTopLeft(_md('精确定位')).dy, inInclusiveRange(0, 630));
      await _tap(t, find.byTooltip('评论操作'));
      await _tap(t, find.text('分享评论'));
      expect(h.shared, '/questions/$_q/$_a?commentId=$_c');
      await _tap(t, find.text('回复'));
      expect(find.text('回复 阿青'), findsOneWidget);
      await t.enterText(find.byType(TextField), '请看 @qing 示例');
      await _tap(t, find.text('包含 AI 生成内容'));
      await _tap(t, find.text('发送回复'));
      expect(h.api.writes.single.$1, '/comment');
      expect(h.api.writes.single.$2, {
        'object_id': _a,
        'reply_comment_id': _c,
        'original_text': '请看 [@qing](/users/qing) 示例',
        'contains_ai_generated': true,
      });
      expect(h.api.reads.last.$2['comment_id'], '107');
      expect(_md('请看 [@qing](/users/qing) 示例'), findsOneWidget);
    },
  );

  testWidgets(
    'answer and question comments stay distinct, server failure preserves text',
    (t) async {
      final h = _Hub();
      await _render(t, h);
      await _tap(t, find.text('评论此回答'));
      h.api.write = (_, _) => throw const ApiFailure(403, 'forbidden', '权限不足');
      await t.enterText(find.byType(TextField), '有');
      await _tap(t, find.text('发表评论'));
      expect(h.api.writes, isEmpty);
      await t.enterText(find.byType(TextField), '有个建议');
      await _tap(t, find.text('发表评论'));
      expect(find.text('权限不足'), findsOneWidget);
      expect(find.text('有个建议'), findsOneWidget);
      h.api.write = null;
      await _tap(t, find.text('发表评论'));
      expect(h.api.writes.last.$2, {
        'object_id': _a,
        'original_text': '有个建议',
        'contains_ai_generated': false,
      });
      await _tap(t, find.text('评论帖子').last);
      await t.enterText(find.byType(TextField), '评论原帖');
      await _tap(t, find.text('发表评论'));
      expect(h.api.writes.last.$2['object_id'], _q);
      expect(h.api.writes.last.$2.containsKey('reply_comment_id'), isFalse);
      expect(_md('有个建议'), findsOneWidget);
      expect(_md('评论原帖'), findsOneWidget);
    },
  );

  testWidgets('vote toggle, bookmark, follow and server-defined reporting', (
    t,
  ) async {
    final h = _Hub();
    await _render(t, h);
    await _tap(t, find.text('赞同 7'));
    await _tap(t, find.text('已赞 8'));
    expect(h.api.writes.first.$2, {'object_id': _q, 'is_cancel': false});
    expect(h.api.writes.last.$2, {'object_id': _q, 'is_cancel': true});
    await _tap(t, find.byTooltip('反对').first);
    expect(h.api.writes.last.$1, '/vote/down');
    await _tap(t, find.byTooltip('收藏').last);
    expect(h.api.writes.last.$2, {
      'object_id': _a,
      'group_id': '0',
      'bookmark': true,
    });
    await _tap(t, find.text('关注帖子'));
    expect(h.api.writes.last.$1, '/follow');
    expect(find.text('已关注'), findsOneWidget);
    await _tap(t, find.byTooltip('举报回答'));
    expect(h.api.reads.last.$2, {'object_type': 'answer', 'action': 'flag'});
    await _tap(t, find.text('其他问题'));
    await t.enterText(find.byType(TextField), '需要核对');
    await _tap(t, find.text('提交举报'));
    expect(h.api.writes.last.$1, '/report');
    expect(h.api.writes.last.$2, {
      'object_id': _a,
      'report_type': 91,
      'content': '需要核对',
    });
  });

  testWidgets(
    'private aggregation is hidden and failed ballot retries with same version/key',
    (t) async {
      final h = _Hub();
      h.api.poll = {
        'question_id': _q,
        'exists': true,
        'title': '更喜欢哪一个？',
        'max_choices': 2,
        'options': ['铅笔', '钢笔', '毛笔'],
        'can_vote': true,
        'version': 2,
        'selected': [],
        'results_visible': false,
        'total': 38,
        'counts': [2, 0, 36],
      };
      h.api.write = (path, _) {
        if (h.api.writes.length == 1)
          throw const ApiFailure(0, 'timeout', '超时');
        h.api.poll.addAll({
          'results_visible': true,
          'selected': [0, 2],
          'version': 3,
        });
        return {'ok': true};
      };
      await _render(t, h);
      expect(find.textContaining('38 人参与'), findsNothing);
      await _tap(t, find.text('毛笔'));
      await _tap(t, find.text('铅笔'));
      await _tap(t, find.text('钢笔'));
      await _tap(t, find.text('提交投票'));
      await _tap(t, find.text('重试原投票'));
      final ballot = h.api.writes.first;
      expect(ballot.$1, '/metar/polls/command');
      expect(ballot.$2, {
        'op': 'vote',
        'question_id': _q,
        'choices': [0, 2],
        'version': 2,
      });
      expect(ballot.$3, isNotEmpty);
      expect(h.api.writes.last.$3, ballot.$3);
      expect(h.api.writes.last.$2, ballot.$2);
      expect(find.textContaining('38 人参与'), findsOneWidget);
      expect(find.text('修改选择'), findsOneWidget);
    },
  );

  testWidgets(
    'preview is member only, expand and logout clear chat; public hooks exclude chat',
    (t) async {
      final h = _Hub();
      h.api.messages = [for (int i = 1; i <= 4; i++) _line(i, mine: false)];
      h.api.answers.add(_answer('hidden', status: 11));
      await _render(t, h);
      expect(find.text('成员消息 1'), findsNothing);
      expect(find.text('成员消息 4'), findsOneWidget);
      await _tap(t, find.text('展开聊天（4）'));
      expect(find.text('成员消息 1'), findsOneWidget);
      expect(find.byType(Checkbox), findsNothing);
      await _tap(t, find.byTooltip('问小衡'));
      expect(h.assistantText, h.api.question['content']);
      await _tap(t, find.byTooltip('更多操作'));
      await _tap(t, find.text('保存离线副本'));
      expect(h.saved?['answers'], [_answer(_a)]);
      expect(h.saved.toString(), isNot(contains('成员消息')));
      expect(h.historyItem, h.api.question);
      h.logout();
      await t.pumpAndSettle();
      expect(find.textContaining('成员消息'), findsNothing);
      expect(find.text('登录后查看'), findsOneWidget);
    },
  );

  testWidgets(
    'distant chat target needs explicit review; only edited escaped text is passed to composer',
    (t) async {
      final h = _Hub();
      h.api.messages = [_line(30)];
      h.api.read = (path, q) {
        if (path != '/metar/chat/messages') return h.api.handle(path, q);
        if (q['before'] == 6) return h.api.chatPage([_line(4), _line(5)]);
        if (q.containsKey('version')) return h.api.chatPage([]);
        return h.api.chatPage(h.api.messages, more: true);
      };
      await _render(t, h, seq: 5, draft: true);
      expect(find.text('成员消息 4'), findsNothing);
      expect(
        t.widget<TextField>(find.byType(TextField)).controller!.text,
        '成员消息 5',
      );
      expect(h.composedFor, isNull);
      expect(h.api.writes, isEmpty);
      await t.enterText(find.byType(TextField), '结论 @mei [链接]');
      await _tap(t, find.text('确认，加入回答草稿'));
      expect(h.composedFor, _q);
      expect(
        h.composed,
        '结论 \\@mei \\[链接\\]\n\n[整理自相关聊天 · 查看讨论过程](/latest?chatPost=$_q)',
      );
      expect(h.api.writes, isEmpty);
      await t.pumpWidget(const SizedBox.shrink());
    },
  );

  testWidgets(
    'redaction during review invalidates selection and never invokes composer',
    (t) async {
      final h = _Hub();
      h.api.messages = [_line(8, mine: false)];
      h.api.owner = true;
      h.api.read = (path, q) => q['version'] == 7
          ? h.api.chatPage([
              {'seq': 8, 'removed': true},
            ], cursor: 8)
          : h.api.handle(path, q);
      await _render(t, h, seq: 8, draft: true);
      await _tap(t, find.text('确认，加入回答草稿'));
      expect(h.composedFor, isNull);
      expect(find.text('成员消息 8'), findsNothing);
      expect(find.byType(TextField), findsNothing);
      await t.pumpWidget(const SizedBox.shrink());
    },
  );

  testWidgets(
    'pagination counts the server page, not the appended anchor; aliases retain wire IDs',
    (t) async {
      final h = _Hub();
      // Answer pkg/uid encoding of 10020000000000001.
      const shortAnswer = 'E1D1';
      h.api.answers = [_answer(shortAnswer)];
      final first = [for (var i = 1; i <= 5; i++) _comment(_a, '$i', '评论$i')];
      final target = _comment(_a, _c, '额外定位评论');
      h.api.read = (path, q) {
        if (path == '/comment/page' && q['object_id'] == shortAnswer) {
          return {
            'count': 7,
            'list': q['page'] == 1
                ? [...first, target]
                : [_comment(_a, '6', '评论6'), target],
          };
        }
        return h.api.handle(path, q);
      };
      await _render(t, h, answer: _a, comment: _c);
      expect(_md('额外定位评论'), findsOneWidget);
      await _tap(t, find.text('更多评论'));
      expect(h.api.reads.last.$2, {
        'object_id': shortAnswer,
        'page': 2,
        'page_size': 5,
        'query_cond': 'created_at',
      });
      expect(_md('评论6'), findsOneWidget);
      expect(_md('额外定位评论'), findsOneWidget);
      expect(find.text('更多评论'), findsNothing);
      await _tap(t, find.text('回复').at(5));
      await t.enterText(find.byType(TextField), '仅供当前账号');
      h.logout();
      await t.pumpAndSettle();
      expect(find.byType(TextField), findsNothing);
      expect(find.text('仅供当前账号'), findsNothing);
      expect(h.api.writes, isEmpty);
    },
  );

  testWidgets(
    'mismatched parent never opens the foreign thread or caches its content',
    (t) async {
      final h = _Hub();
      h.api.answers = [];
      h.api.comments[_a] = [_comment(_a, _c, '别处的内容')];
      h.api.read = (path, q) => path == '/answer/info'
          ? {
              'info': {..._answer(_a), 'question_id': 'other'},
            }
          : h.api.handle(path, q);
      await _render(t, h, answer: _a, comment: _c);
      expect(_md('正文 $_a'), findsNothing);
      expect(_md('别处的内容'), findsNothing);
      expect(find.text('目标内容不在当前可见范围内'), findsOneWidget);
      expect(
        h.api.reads
            .where((r) => r.$1 == '/comment/page')
            .single
            .$2['object_id'],
        _q,
      );
    },
  );

  testWidgets(
    'failure retry, additional answer page, sorting and author acceptance',
    (t) async {
      final h = _Hub();
      h.api.question.addAll({'answer_count': 11, 'user_info': _member});
      var unavailable = true;
      h.api.read = (path, q) {
        if (path == '/answer/page') {
          if (unavailable) throw const ApiFailure(503, 'error', '稍后再试');
          return {
            'count': 11,
            'list': q['page'] == 1
                ? [_answer(_a)]
                : [_answer(_a), _answer('later')],
          };
        }
        return h.api.handle(path, q);
      };
      await _render(t, h);
      expect(find.text('如何预览排版？'), findsOneWidget);
      unavailable = false;
      await _tap(t, find.text('回答加载失败，重试'));
      await _tap(t, find.text('加载更多回答'));
      expect(_md('正文 $_a'), findsOneWidget);
      expect(_md('正文 later'), findsOneWidget);
      await _tap(t, find.byTooltip('回答排序'));
      await _tap(t, find.text('最新回答'));
      expect(h.api.reads.last.$2['order'], 'updated');
      expect(_md('正文 later'), findsNothing);
      await _tap(t, find.text('采纳'));
      expect(h.api.writes.last.$1, '/answer/acceptance');
      expect(h.api.writes.last.$2, {'question_id': _q, 'answer_id': _a});
      await _tap(t, find.text('取消采纳'));
      expect(h.api.writes.last.$2['answer_id'], '0');
    },
  );

  testWidgets('a late member response cannot render on the guest page', (
    t,
  ) async {
    final h = _Hub();
    final pending = Completer<Json>();
    h.api.read = (path, q) =>
        path == '/metar/chat/messages' ? pending.future : h.api.handle(path, q);
    await t.pumpWidget(
      MaterialApp(
        home: PostPage(hub: h, id: _q),
      ),
    );
    await t.pump();
    expect(h.api.reads.lastWhere((r) => r.$1 == '/metar/chat/messages').$2, {
      'question_id': _q,
      'room_id': 'lobby',
    });
    h.logout();
    await t.pumpAndSettle();
    pending.complete(h.api.chatPage([_line(8)]));
    await t.pumpAndSettle();
    expect(find.text('登录后查看'), findsOneWidget);
    expect(find.text('成员消息 8'), findsNothing);
    expect(t.takeException(), isNull);
  });

  testWidgets(
    'public navigation and Markdown stay native and retain deep link targets',
    (t) async {
      final h = _Hub();
      h.api.question['content'] =
          '[相关帖子](/questions/sample/title/reply?commentId=message)';
      await _render(t, h, dark: true, scale: 1.8);
      await _tap(t, find.text('阿青').first);
      expect(h.profile, 'qing');
      await _tap(t, find.text('工具'));
      expect(h.searched, 'tools');
      final markdown = t.widget<MarkdownBody>(find.byType(MarkdownBody).first);
      markdown.onTapLink!(
        '相关帖子',
        '/questions/sample/title/reply?commentId=message',
        '',
      );
      await t.pumpAndSettle();
      expect(h.destination, ('sample', 'reply', 'message'));
      await _tap(t, find.text('继续聊聊'));
      expect(h.openedChat, _q);
      await _tap(t, find.byTooltip('分享帖子'));
      expect(h.shared, '/questions/$_q');
      await _tap(t, find.text('写回答'));
      expect(h.composedFor, _q);
      expect(h.composed, isNull);
      expect(t.takeException(), isNull);
    },
  );

  testWidgets(
    'public question retry, closed topic and failed auxiliary services',
    (t) async {
      final h = _Hub();
      h.api.question['status'] = 2;
      var failure = true;
      h.api.read = (path, q) {
        if (failure || path.startsWith('/metar/'))
          throw const ApiFailure(503, 'down', '稍后再试');
        return h.api.handle(path, q);
      };
      await _render(t, h);
      expect(find.text('帖子加载失败'), findsOneWidget);
      failure = false;
      await _tap(t, find.text('重新加载'));
      expect(find.text('已关闭'), findsOneWidget);
      expect(find.text('写回答'), findsNothing);
      expect(_md('正文 $_a'), findsOneWidget);
      expect(find.text('相关聊天加载失败，重试'), findsOneWidget);
      expect(h.api.writes, isEmpty);
    },
  );
}
