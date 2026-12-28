import 'dart:async';
import 'dart:convert';

import 'package:flutter_markdown_plus/flutter_markdown_plus.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:material_ui/material_ui.dart';
import 'package:metar_community/compose.dart';
import 'package:metar_community/core.dart';

const _tag = {'slug_name': 'dev', 'display_name': '开发'};
const _question = '9123456789012345678';

class _Api implements Api {
  final reads = <(String, Json)>[];
  final writes = <(String, Json, String?)>[];
  FutureOr<dynamic> Function(String path, Json data)? respond;
  Json settings = {
    'min_tags': 1,
    'min_content': 6,
    'required_tag': true,
    'recommend_tags': [_tag],
  };
  Json question = {'id': _question, 'title': '如何排查这个问题？', 'status': 1};
  int uploads = 0;
  String? image;

  @override
  Future<dynamic> get(String path, [Json query = const {}]) async {
    reads.add((path, query));
    return switch (path) {
      '/siteinfo' => {'site_write': settings},
      '/question/info' => question,
      '/question/tags' => [
        {..._tag, 'tag_id': '55', 'recommend': true},
        {'slug_name': 'dart', 'display_name': 'Dart', 'reserved': false},
      ],
      _ => throw StateError('Unexpected read: $path'),
    };
  }

  @override
  Future<dynamic> post(String path, Json data, {String? key}) async {
    writes.add((path, data, key));
    if (respond != null) return respond!(path, data);
    return switch (path) {
      '/question' => {'id': _question, 'status': 1},
      '/answer' => {
        'info': {'id': 'aB12', 'question_id': _question, 'status': 1},
        'question': question,
      },
      '/metar/polls/command' => {'ok': true},
      _ => throw StateError('Unexpected write: $path'),
    };
  }

  @override
  Future<String?> pickAndUploadImage() async {
    uploads++;
    return image;
  }

  @override
  dynamic noSuchMethod(Invocation invocation) => super.noSuchMethod(invocation);
}

class _Hub extends ChangeNotifier implements Hub {
  @override
  final _Api api = _Api();
  @override
  Json? user = {'id': '42', 'display_name': '小林'};
  @override
  bool get signedIn => user != null;
  @override
  String get userId => str(user?['id']);

  final drafts = <String, String>{};
  final saves = <(String, String?)>[];
  bool readError = false;
  bool saveError = false;
  Completer<void>? slowSave;

  void logout() {
    user = null;
    notifyListeners();
  }

  @override
  Future<String?> readDraft(String key) async {
    if (readError) throw StateError('read failed');
    return drafts[key];
  }

  @override
  Future<void> writeDraft(String key, String? text) async {
    saves.add((key, text));
    if (saveError) throw StateError('save failed');
    if (slowSave != null) await slowSave!.future;
    if (text == null) {
      drafts.remove(key);
    } else {
      drafts[key] = text;
    }
  }

  @override
  dynamic noSuchMethod(Invocation invocation) => super.noSuchMethod(invocation);
}

Future<void> _open(
  WidgetTester tester,
  _Hub hub, {
  String? questionId,
  String? initialText,
  String? kind,
  double scale = 1,
  bool dark = false,
}) async {
  await tester.pumpWidget(
    MaterialApp(
      key: UniqueKey(),
      theme: ThemeData(
        brightness: dark ? Brightness.dark : Brightness.light,
        colorSchemeSeed: const Color(0xff2052e7),
        inputDecorationTheme: const InputDecorationThemeData(
          focusedBorder: OutlineInputBorder(),
        ),
      ),
      home: MediaQuery(
        data: MediaQueryData.fromView(tester.view)
            .copyWith(textScaler: TextScaler.linear(scale)),
        child: ComposePage(
          hub: hub,
          questionId: questionId,
          initialText: initialText,
          kind: kind,
        ),
      ),
    ),
  );
  await tester.pumpAndSettle();
}

Finder get _body => find.byWidgetPredicate(
  (widget) =>
      widget is TextField &&
      widget.keyboardType == TextInputType.multiline &&
      widget.minLines != null,
);
String _content(WidgetTester tester) =>
    tester.widget<TextField>(_body).controller!.text;

Future<void> _tap(WidgetTester tester, String label) async {
  final target = find.text(label);
  await tester.ensureVisible(target);
  await tester.pumpAndSettle();
  await tester.tap(target);
  await tester.pumpAndSettle();
}

Future<void> _review(WidgetTester tester) async {
  await _tap(tester, '预览');
  await _tap(tester, '发布');
  expect(find.text('确认发布'), findsOneWidget);
}

Future<void> _fillPost(WidgetTester tester) async {
  await tester.enterText(find.byKey(const ValueKey('post-title')), '一份完整的开发记录');
  await tester.enterText(_body, '这里是 **正文** 和代码。');
  await _tap(tester, '添加标签');
  await tester.tap(find.widgetWithText(FilterChip, '开发'));
  await tester.pumpAndSettle();
  await _tap(tester, '完成');
}

void main() {
  testWidgets(
    'reviewed selection appends once; no send until preview and confirmation',
    (tester) async {
      final hub = _Hub();
      const key = 'answer:$_question';
      hub.drafts[key] = jsonEncode({
        'content': '已有的 **草稿**',
        'contains_ai_generated': true,
      });
      hub.drafts['answer:other'] = '另一条草稿';
      const incoming = '已审阅的摘录\n\n[来源](/questions/42)';
      await _open(tester, hub, questionId: _question, initialText: incoming);
      const merged = '已有的 **草稿**\n\n$incoming';
      expect(_content(tester), merged);
      expect(jsonDecode(hub.drafts[key]!)['content'], merged);
      expect(
        hub.api.reads.where((call) => call.$1 == '/question/info').single.$2,
        {'id': _question},
      );
      await _open(tester, hub, questionId: _question, initialText: incoming);
      expect(_content(tester), merged);
      expect(find.text('添加标签'), findsNothing);
      await _review(tester);
      expect(
        tester.widget<MarkdownBody>(find.byType(MarkdownBody)).data,
        merged,
      );
      expect(find.text('含 AI 生成内容'), findsOneWidget);
      await _tap(tester, '再看看');
      expect(hub.api.writes, isEmpty);
      await _tap(tester, '发布');
      await _tap(tester, '确认发布');
      final write = hub.api.writes.single;
      expect(write.$1, '/answer');
      expect(write.$2, {
        'question_id': _question,
        'content': merged,
        'contains_ai_generated': true,
      });
      expect(hub.drafts, {'answer:other': '另一条草稿'});
      expect(find.text('回答已发布'), findsOneWidget);
    },
  );

  testWidgets(
    'post uses canonical tags, intent, Markdown and AI disclosure; serializes saves and blocks repeat taps',
    (tester) async {
      final hub = _Hub();
      final result = Completer<Json>();
      hub.api.respond = (_, _) => result.future;
      await _open(tester, hub, kind: 'tutorial');
      expect(find.text('教程'), findsOneWidget);
      await _fillPost(tester);
      hub.slowSave = Completer<void>();
      await _tap(tester, '包含 AI 生成内容');
      await tester.pump(const Duration(milliseconds: 450));
      await _review(tester);
      expect(hub.api.writes, isEmpty);
      await tester.tap(find.text('确认发布'));
      await tester.pump();
      await tester.pump(const Duration(milliseconds: 500));
      expect(
        hub.api.writes,
        isEmpty,
        reason: 'must flush pending local saves first',
      );
      hub.slowSave!.complete();
      await tester.pump();
      await tester.pump();
      final write = hub.api.writes.single;
      expect(write.$1, '/question');
      expect(write.$2, {
        'title': '一份完整的开发记录',
        'metar_kind': 'tutorial',
        'content': '这里是 **正文** 和代码。',
        'tags': [_tag],
        'contains_ai_generated': true,
      });
      expect(
        tester.widget<FilledButton>(find.byType(FilledButton)).onPressed,
        isNull,
      );
      result.complete({'id': _question, 'status': 11});
      await tester.pumpAndSettle();
      expect(find.text('提交成功，等待审核'), findsOneWidget);
      expect(hub.api.writes, hasLength(1));
      expect(hub.saves.last.$2, isNull);
      expect(hub.drafts, isEmpty);
      await tester.pump(const Duration(seconds: 1));
      expect(hub.drafts, isEmpty);
      await _tap(tester, '再写一篇');
      expect(_content(tester), isEmpty);
      expect(find.text('# 开发'), findsNothing);
      expect(hub.api.writes, hasLength(1));
    },
  );

  testWidgets(
    'a missing Answer receipt retains the draft and never auto-retries',
    (tester) async {
      final hub = _Hub();
      hub.api.respond = (_, _) => {'question': hub.api.question};
      await _open(tester, hub, questionId: _question);
      await tester.enterText(_body, '这段内容不能丢失。');
      await _review(tester);
      await _tap(tester, '确认发布');
      expect(hub.api.writes, hasLength(1));
      expect(hub.drafts, hasLength(1));
      await _open(tester, hub, questionId: _question);
      expect(find.textContaining('上次提交结果未确认'), findsOneWidget);
      expect(_content(tester), '这段内容不能丢失。');
      expect(hub.api.writes, hasLength(1));
    },
  );

  testWidgets(
    'poll form validates choices, then retries only the saved command after restart',
    (tester) async {
      final hub = _Hub();
      hub.api.respond = (path, data) {
        if (path == '/question') return {'id': _question};
        throw TimeoutException('poll');
      };
      await _open(tester, hub, kind: 'poll');
      await _fillPost(tester);
      final fields = find.byType(TextFormField);
      await tester.enterText(fields.at(1), '你希望先做哪个版本？');
      await tester.enterText(fields.at(2), 'A');
      await tester.enterText(fields.at(3), ' a ');
      await _tap(tester, '预览');
      expect(find.text('投票选项不能重复'), findsOneWidget);
      expect(hub.api.writes, isEmpty);
      await _tap(tester, '继续编辑');
      await tester.enterText(fields.at(3), '  B ');
      await _review(tester);
      await _tap(tester, '确认发布');
      expect(hub.api.writes.map((w) => w.$1), [
        '/question',
        '/metar/polls/command',
      ]);
      final first = hub.api.writes.last;
      expect(first.$3, matches(RegExp(r'^[a-zA-Z0-9_-]{16,80}$')));
      expect(first.$2, {
        'op': 'create',
        'question_id': _question,
        'config': {
          'title': '你希望先做哪个版本？',
          'options': ['A', 'B'],
          'days': 7,
          'max_choices': 1,
        },
        'version': 0,
      });
      expect(hub.api.writes.first.$2['metar_kind'], 'poll');
      expect(hub.api.writes.first.$2.containsKey('poll'), isFalse);
      hub.api.respond = null;
      await _open(tester, hub, kind: 'poll');
      expect(find.text('恢复投票'), findsOneWidget);
      expect(find.byType(TextField), findsNothing);
      expect(hub.api.writes, hasLength(2));
      await _tap(tester, '清除本机恢复记录');
      await _tap(tester, '取消');
      expect(hub.drafts, isNotEmpty);
      await _tap(tester, '重试保存投票');
      expect(hub.api.writes, hasLength(2));
      await _tap(tester, '确认重试');
      expect(hub.api.writes, hasLength(3));
      final retry = hub.api.writes.last;
      expect(retry.$1, first.$1);
      expect(retry.$2, first.$2);
      expect(retry.$3, first.$3);
      expect(hub.drafts, isEmpty);
    },
  );

  testWidgets(
    'cancelling image selection keeps text; confirmed image goes into the draft, not a post',
    (tester) async {
      final hub = _Hub();
      await _open(tester, hub, questionId: _question);
      await tester.enterText(_body, '这是原先的内容');
      await tester.tap(find.byTooltip('插入图片'));
      await tester.pumpAndSettle();
      expect(hub.api.uploads, 0);
      await _tap(tester, '选择并上传');
      expect(_content(tester), '这是原先的内容');
      hub.api.image = 'https://metarhub.com/uploads/post/example.png';
      await tester.tap(find.byTooltip('插入图片'));
      await tester.pumpAndSettle();
      await _tap(tester, '选择并上传');
      await tester.pump(const Duration(milliseconds: 500));
      expect(hub.api.uploads, 2);
      expect(_content(tester), '这是原先的内容![图片](${hub.api.image})\n');
      expect(hub.api.writes, isEmpty);
    },
  );

  testWidgets(
    'failed draft read cannot overwrite; logout cancels a pending edit',
    (tester) async {
      final hub = _Hub()..readError = true;
      hub.drafts['answer:$_question'] = '之前的本机草稿';
      await _open(tester, hub, questionId: _question, initialText: '审阅过的文字');
      expect(find.byType(TextField), findsNothing);
      expect(hub.saves, isEmpty);
      hub.readError = false;
      await _open(tester, hub, questionId: _question);
      expect(_content(tester), '之前的本机草稿');
      await tester.enterText(_body, '修改中的内容');
      hub.logout();
      await tester.pumpAndSettle();
      await tester.pump(const Duration(seconds: 1));
      expect(find.text('登录后继续创作'), findsOneWidget);
      expect(find.byType(TextField), findsNothing);
      expect(hub.saves, isEmpty);
      expect(hub.api.writes, isEmpty);
    },
  );

  testWidgets(
    'site write rules, search and preview work on narrow screens at large type',
    (tester) async {
      tester.view.physicalSize = const Size(320, 640);
      tester.view.devicePixelRatio = 1;
      addTearDown(tester.view.resetPhysicalSize);
      addTearDown(tester.view.resetDevicePixelRatio);
      final hub = _Hub();
      await _open(tester, hub, kind: 'help', scale: 1.5);
      await tester.enterText(
        find.byKey(const ValueKey('post-title')),
        '小屏幕上的新问题',
      );
      await tester.enterText(_body, '正文');
      await _tap(tester, '添加标签');
      await tester.enterText(find.byType(TextField).last, 'dart');
      await tester.pump(const Duration(milliseconds: 380));
      await tester.pumpAndSettle();
      expect(hub.api.reads.last.$1, '/question/tags');
      expect(hub.api.reads.last.$2, {'tag': 'dart'});
      await _tap(tester, 'Dart');
      await _tap(tester, '完成');
      await _tap(tester, '预览');
      expect(find.text('请至少选择一个推荐标签'), findsOneWidget);
      await _tap(tester, '发布');
      expect(find.text('确认发布'), findsNothing);
      expect(hub.api.writes, isEmpty);
      expect(tester.takeException(), isNull);
    },
  );

  testWidgets(
    'narrow dark editor keeps selected Markdown and draft state across types and preview',
    (t) async {
      t.view.physicalSize = const Size(320, 690);
      t.view.devicePixelRatio = 1;
      t.view.viewInsets = const FakeViewPadding(bottom: 272);
      addTearDown(t.view.resetViewInsets);
      addTearDown(t.view.resetPhysicalSize);
      addTearDown(t.view.resetDevicePixelRatio);
      final h = _Hub();
      await _open(t, h, scale: 1.5, dark: true);
      final bold = find.byTooltip('加粗');
      final position = t.getCenter(bold);
      expect(position.dy, lessThan(690 - 272));
      await _tap(t, '项目');
      await t.enterText(find.byKey(const ValueKey('post-title')), '我的第一份作品');
      await t.enterText(_body, '🌱项目进度');
      final field = t.widget<TextField>(_body);
      expect(field.decoration?.focusedBorder, InputBorder.none);
      field.controller!.selection = const TextSelection(
        baseOffset: 2,
        extentOffset: 4,
      );
      expect(t.getCenter(bold), position);
      await t.tap(bold);
      await t.pumpAndSettle();
      expect(_content(t), '🌱**项目**进度');
      field.controller!.selection = const TextSelection.collapsed(offset: 0);
      await t.tap(find.byTooltip('更多格式'));
      await t.pumpAndSettle();
      await _tap(t, '引用');
      expect(_content(t), '> 🌱**项目**进度');
      await _tap(t, '投票');
      expect(find.text('投票题目'), findsOneWidget);
      await _tap(t, '项目');
      expect(find.text('投票题目'), findsNothing);
      await _tap(t, '预览');
      expect(
        t.getTopLeft(find.byType(Avatar)).dy,
        lessThan(t.getTopLeft(find.text('我的第一份作品')).dy),
      );
      expect(
        t.widget<MarkdownBody>(find.byType(MarkdownBody)).data,
        '> 🌱**项目**进度',
      );
      expect(find.byTooltip('插入图片'), findsNothing);
      await _tap(t, '继续编辑');
      expect(_content(t), '> 🌱**项目**进度');
      await t.pump(const Duration(milliseconds: 500));
      expect(jsonDecode(h.drafts['question']!)['metar_kind'], 'project');
      expect(h.api.writes, isEmpty);
      expect(t.takeException(), isNull);
    },
  );

  testWidgets(
    'unpublished links stay inert and remote or local-file images are not loaded',
    (t) async {
      final h = _Hub();
      await _open(t, h, questionId: _question, dark: true);
      const content =
          '[链接](https://example.org/)\n\n![外部](https://example.org/a.png)\n\n![文件](file:///sample.png)';
      await t.enterText(_body, content);
      await _tap(t, '预览');
      expect(find.text('〔外部图片，预览时不加载〕'), findsNWidgets(2));
      expect(find.byType(Image), findsNothing);
      expect(
        t.widget<MarkdownBody>(find.byType(MarkdownBody)).onTapLink,
        isNull,
      );
      await _tap(t, '继续编辑');
      expect(_content(t), content);
      expect(h.api.uploads, 0);
      expect(h.api.writes, isEmpty);
    },
  );

  testWidgets(
    'failed local save blocks publishing and a rejected request keeps every editable field',
    (tester) async {
      final hub = _Hub()..saveError = true;
      await _open(tester, hub, kind: 'resource');
      await _fillPost(tester);
      await _tap(tester, '包含 AI 生成内容');
      await _review(tester);
      await _tap(tester, '确认发布');
      expect(hub.api.writes, isEmpty);
      expect(find.text('草稿未能存到本机'), findsOneWidget);
      hub.saveError = false;
      await _tap(tester, '重试');
      hub.api.respond = (_, _) =>
          throw const ApiFailure(403, 'forbidden', '暂无权限');
      await _tap(tester, '发布');
      await _tap(tester, '确认发布');
      expect(hub.api.writes, hasLength(1));
      expect(find.text('暂无权限'), findsOneWidget);
      await _open(tester, hub, kind: 'resource');
      expect(find.text('资源'), findsOneWidget);
      expect(find.text('一份完整的开发记录'), findsOneWidget);
      expect(find.text('# 开发'), findsOneWidget);
      expect(tester.widget<Checkbox>(find.byType(Checkbox)).value, isTrue);
      expect(_content(tester), '这里是 **正文** 和代码。');
      expect(find.textContaining('上次提交结果未确认'), findsNothing);
    },
  );

  testWidgets(
    'answer minimum and restricted repeat answers cannot reach confirmation',
    (tester) async {
      final hub = _Hub();
      await _open(tester, hub, questionId: _question);
      await tester.enterText(_body, '😃😃😃');
      await _tap(tester, '预览');
      expect(find.text('回答至少需要 6 个字符'), findsOneWidget);
      await _tap(tester, '发布');
      expect(find.text('确认发布'), findsNothing);
      hub.api.question['answered'] = true;
      hub.api.settings['restrict_answer'] = true;
      await _open(tester, hub, questionId: _question);
      await tester.enterText(_body, '这是完整的回答');
      await _tap(tester, '预览');
      expect(find.textContaining('请到原帖编辑已有回答'), findsOneWidget);
      await _tap(tester, '发布');
      expect(find.text('确认发布'), findsNothing);
      expect(hub.api.writes, isEmpty);
    },
  );

  testWidgets(
    'back exits preview, flushes the latest edit and success returns to the caller exactly once',
    (tester) async {
      final hub = _Hub();
      var returned = 0;
      await tester.pumpWidget(
        MaterialApp(
          theme: ThemeData.dark(),
          home: Builder(
            builder: (context) => Scaffold(
              body: TextButton(
                onPressed: () async {
                  await Navigator.push<void>(
                    context,
                    MaterialPageRoute(
                      builder: (_) =>
                          ComposePage(hub: hub, questionId: _question),
                    ),
                  );
                  returned++;
                },
                child: const Text('打开编辑器'),
              ),
            ),
          ),
        ),
      );
      await _tap(tester, '打开编辑器');
      await tester.enterText(_body, '一个还在编辑的回答');
      await _tap(tester, '预览');
      await tester.binding.handlePopRoute();
      await tester.pumpAndSettle();
      expect(_content(tester), '一个还在编辑的回答');
      await tester.enterText(_body, '刚刚改好的最后一句');
      await tester.pump();
      await tester.binding.handlePopRoute();
      await tester.pumpAndSettle();
      expect(returned, 1);
      expect(hub.api.writes, isEmpty);
      await _tap(tester, '打开编辑器');
      expect(_content(tester), '刚刚改好的最后一句');
      await _review(tester);
      await _tap(tester, '确认发布');
      expect(find.text('打开编辑器'), findsOneWidget);
      expect(returned, 2);
      expect(hub.api.writes, hasLength(1));
      expect(hub.drafts, isEmpty);
    },
  );
}
