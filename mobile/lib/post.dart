import 'dart:async';

import 'package:material_ui/material_ui.dart';
import 'package:flutter_markdown_plus/flutter_markdown_plus.dart';
import 'package:markdown/markdown.dart' as md;
import 'package:url_launcher/url_launcher.dart';

import 'core.dart';

class PostPage extends StatelessWidget {
  const PostPage({
    required this.hub,
    required this.id,
    this.answerId,
    this.commentId,
    this.chatSeq,
    this.draftChat = false,
    this.snapshot,
    super.key,
  });

  final Hub hub;
  final String id;
  final String? answerId;
  final String? commentId;
  final int? chatSeq;
  final bool draftChat;
  final Json? snapshot;

  @override
  Widget build(BuildContext context) => ListenableBuilder(
    listenable: hub,
    builder: (_, _) => _Detail(
      key: ValueKey((
        hub,
        hub.userId,
        hub.signedIn,
        id,
        answerId,
        commentId,
        chatSeq,
        draftChat,
        snapshot,
      )),
      page: this,
    ),
  );
}

String _id(dynamic value) => validId(value) ? str(value) : '';

// Answer returns numeric object_id on comments even when question and answer
// URLs use pkg/uid's short IDs. Compare aliases; keep the wire IDs untouched.
String _alias(String id) {
  if (!RegExp(r'^1\d{16}$').hasMatch(id)) return id;
  String part(String digits) {
    const chars =
        '0123456789abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ';
    var value = int.parse(digits) + 100;
    var out = '';
    while (value > 0) {
      out += chars[value % 62];
      value ~/= 62;
    }
    return out;
  }

  return part(id.substring(1, 4)) + part(id.substring(4));
}

bool _same(dynamic value, String id) =>
    id.isNotEmpty && _alias(_id(value)) == _alias(id);

String _body(Json item) {
  final markdown = str(item['content'], str(item['original_text']));
  if (markdown.isNotEmpty) return markdown;
  return plain(item['html'] ?? item['parsed_text'] ?? item['description']);
}

String _path(String id, {String? answer, String? comment}) => Uri(
  path: '/questions/$id${_id(answer).isEmpty ? '' : '/$answer'}',
  queryParameters: _id(comment).isEmpty ? null : {'commentId': comment!},
).toString();

bool _public(Json item, {required bool question, bool offline = false}) {
  if (_id(item['id']).isEmpty) return false;
  final status = numOf(item['status'] ?? (offline ? 1 : 0));
  if (!question) return status == 1;
  return (status == 1 || status == 2) &&
      numOf(item['show'] ?? (offline ? 1 : 0)) == 1;
}

Json _author(Json item) => item.containsKey('comment_id')
    ? {
        'id': item['user_id'],
        'username': item['username'],
        'display_name': item['user_display_name'],
        'avatar': item['user_avatar'],
      }
    : obj(item['user_info']);

bool _mine(Hub hub, Json user) {
  if (!hub.signedIn) return false;
  if (_id(user['id']).isNotEmpty) return hub.userId == str(user['id']);
  final name = str(user['username']);
  return name.isNotEmpty && name == str(hub.user?['username']);
}

void _reveal(GlobalKey key) {
  WidgetsBinding.instance.addPostFrameCallback((_) {
    final ctx = key.currentContext;
    if (ctx == null || !ctx.mounted) return;
    Scrollable.ensureVisible(
      ctx,
      alignment: .12,
      duration: const Duration(milliseconds: 280),
      curve: Curves.easeOutCubic,
    );
  });
}

class _Detail extends StatefulWidget {
  const _Detail({required this.page, super.key});
  final PostPage page;

  @override
  State<_Detail> createState() => _DetailState();
}

class _DetailState extends State<_Detail> {
  PostPage get page => widget.page;
  Hub get hub => page.hub;
  bool get offline => page.snapshot != null;
  bool get closed => numOf(question['status']) == 2;
  String get qid => _id(question['id']);
  String get title => str(question['title'], '帖子详情');
  String get commentId => _id(page.commentId);
  late GlobalKey _answerKey;
  final _listKey = GlobalKey();
  final _commentCount = ValueNotifier<int?>(null);
  late GlobalKey<_RelatedState> _related;
  late GlobalKey<_CommentsState> _questionComments;
  final _busy = <String>{};
  Json question = {};
  List<Json> answers = [];
  String answerId = '';
  String _order = 'default';
  int _epoch = 0, _page = 0;
  bool _loading = true, _failed = false, _unavailable = false;
  bool _loadingAnswers = false, _answerError = false, _hasMore = false;
  bool _missingAnchor = false;
  bool _draftOpened = false;
  static const _size = 10;

  @override
  void initState() {
    super.initState();
    _load();
  }

  @override
  void dispose() {
    _commentCount.dispose();
    super.dispose();
  }

  bool _current(int epoch) => mounted && epoch == _epoch;

  List<Json> _visibleAnswers(dynamic data) => [
    for (final item in rows(data))
      if (_public(item, question: false, offline: offline) &&
          _same(item['question_id'] ?? qid, qid))
        Json.of(item),
  ];

  Future<void> _remember(Json item) async {
    try {
      await hub.rememberPost(item);
    } catch (_) {
      // A local history failure must not turn a public post into an error page.
    }
  }

  Future<void> _load() async {
    final epoch = ++_epoch;
    _commentCount.value = null;
    _questionComments = GlobalKey<_CommentsState>();
    _related = GlobalKey<_RelatedState>();
    _answerKey = GlobalKey();
    if (!_loading) setState(() => _loading = true);
    _failed = _unavailable = _missingAnchor = false;
    _page = 0;
    answers = [];
    answerId = _id(page.answerId);
    try {
      final id = _id(page.id);
      final raw = id.isEmpty
          ? null
          : offline
          ? page.snapshot!['question']
          : await hub.api.get('/question/info', {'id': id});
      if (!_current(epoch)) return;
      final item = obj(raw);
      if (!_public(item, question: true, offline: offline) ||
          !_same(item['id'], id)) {
        setState(() {
          _loading = false;
          _unavailable = true;
        });
        return;
      }
      question = Json.of(item);
      if (offline) {
        answers = _visibleAnswers(page.snapshot!['answers']);
        _missingAnchor =
            commentId.isNotEmpty ||
            (answerId.isNotEmpty &&
                !answers.any((a) => _same(a['id'], answerId)));
        setState(() => _loading = false);
        if (answerId.isNotEmpty) _reveal(_answerKey);
        return;
      }
      unawaited(_remember(Json.of(question)));
      // A notification can omit answerId. Use the comment only to resolve its
      // parent. Never display its text before checking the public parent chain.
      if (commentId.isNotEmpty && answerId.isEmpty) {
        try {
          final c = obj(await hub.api.get('/comment', {'id': commentId}));
          if (!_current(epoch)) return;
          final parent = _id(c['object_id']);
          if (_same(c['comment_id'], commentId) && !_same(parent, qid)) {
            answerId = parent;
          }
        } catch (_) {
          if (!_current(epoch)) return;
          // The scoped page below can still find a question comment.
        }
      }
      setState(() => _loading = false);
      await _answers(reset: true);
    } catch (error) {
      if (!_current(epoch)) return;
      setState(() {
        _loading = false;
        _unavailable =
            error is ApiFailure && [403, 404, 410].contains(error.status);
        _failed = !_unavailable;
      });
    }
  }

  Future<void> _answers({bool reset = false}) async {
    final epoch = _epoch;
    if (reset) {
      _missingAnchor = false;
      _page = 0;
      answers = [];
    }
    final next = _page + 1;
    setState(() {
      _loadingAnswers = true;
      _answerError = false;
    });
    try {
      final result = await hub.api.get('/answer/page', {
        'question_id': qid,
        'order': _order,
        'page': next,
        'page_size': _size,
      });
      if (!_current(epoch)) return;
      final items = _visibleAnswers(result);
      // Do not walk an entire popular thread just to open one notification.
      if (next == 1 &&
          answerId.isNotEmpty &&
          !items.any((a) => _same(a['id'], answerId))) {
        try {
          final detail = obj(
            await hub.api.get('/answer/info', {'id': answerId}),
          );
          if (!_current(epoch)) return;
          final info = obj(detail['info']);
          if (_same(info['id'], answerId) &&
              _same(info['question_id'], qid) &&
              _public(info, question: false)) {
            items.insert(0, Json.of(info));
          } else {
            _missingAnchor = true;
          }
        } catch (_) {
          if (!_current(epoch)) return;
          _missingAnchor = true;
        }
      }
      setState(() {
        final ids = answers.map((a) => _alias(_id(a['id']))).toSet();
        answers.addAll(items.where((a) => ids.add(_alias(_id(a['id'])))));
        _page = next;
        final count = obj(result)['count'];
        _hasMore =
            rows(result).isNotEmpty &&
            (count == null
                ? rows(result).length >= _size
                : next * _size < numOf(count));
      });
      if (next == 1 && _missingAnchor) {
        _reveal(_listKey);
      } else if (next == 1 && answerId.isNotEmpty && commentId.isEmpty) {
        _reveal(_answerKey);
      }
    } catch (_) {
      if (_current(epoch)) {
        setState(() => _answerError = true);
        if (answerId.isNotEmpty && next == 1) _reveal(_listKey);
      }
    } finally {
      if (_current(epoch)) setState(() => _loadingAnswers = false);
    }
  }

  Future<void> _run(
    String key,
    Future<void> Function() action, {
    bool login = true,
  }) async {
    if (!_busy.add(key)) return;
    final epoch = _epoch;
    try {
      if (login && !await hub.requireLogin(context)) return;
      if (!_current(epoch)) return;
      await action();
    } catch (e) {
      if (mounted && epoch == _epoch) showFailure(context, e);
    } finally {
      _busy.remove(key);
    }
  }

  Future<void> _compose([String? initialText]) => _run('compose', () async {
    await hub.compose(context, questionId: qid, initialText: initialText);
    if (mounted) await _load();
  });

  Future<void> _share({String? answer, String? comment}) => _run(
    'share',
    () => hub.share(
      _path(qid, answer: answer, comment: comment),
      title: title,
    ),
    login: false,
  );

  Future<void> _save() => _run('save', () async {
    final snapshot = <Json>[
      for (final answer in answers) {...answer, 'question_id': qid},
    ];
    await hub.saveOffline(Json.of(question), snapshot);
    if (mounted) toast(context, '已保存帖子和 ${snapshot.length} 条已加载的回答');
  }, login: false);

  void _vote(Json item, {bool down = false}) {
    final comment = item.containsKey('comment_id');
    final id = _id(item['comment_id'] ?? item['id']);
    _run('vote:$id', () async {
      if (_mine(hub, _author(item))) {
        toast(context, '不能给自己的内容投票');
        return;
      }
      final direction = down ? 'down' : 'up';
      final cancel = comment
          ? item['is_vote'] == true
          : item['vote_status'] == 'vote_$direction';
      final response = obj(
        await hub.api.post('/vote/$direction', {
          'object_id': id,
          'is_cancel': cancel,
        }),
      );
      if (!mounted) return;
      setState(() {
        item['vote_count'] = numOf(
          response['votes'] ?? (numOf(item['vote_count']) + (cancel ? -1 : 1)),
        );
        if (comment) {
          item['is_vote'] = !cancel;
        } else {
          item['vote_status'] = str(response['vote_status']);
        }
      });
    });
  }

  void _bookmark(Json item) {
    final id = _id(item['id']);
    _run('bookmark:$id', () async {
      final save = item['collected'] != true;
      final response = obj(
        await hub.api.post('/collection/switch', {
          'object_id': id,
          'group_id': '0',
          'bookmark': save,
        }),
      );
      if (!mounted) return;
      setState(() {
        item['collected'] = save;
        item['collection_count'] = response['object_collection_count'];
      });
      toast(context, save ? '已加入收藏' : '已取消收藏');
    });
  }

  void _follow() => _run('follow', () async {
    final item = question;
    final result = obj(
      await hub.api.post('/follow', {
        'object_id': qid,
        'is_cancel': item['is_followed'] == true,
      }),
    );
    if (!mounted) return;
    setState(() {
      item['is_followed'] = result['is_followed'];
      item['follow_count'] = result['follows'];
    });
  });

  void _report(String type, String id) => _run('report', () async {
    final reasons = rows(
      await hub.api.get('/reasons', {'object_type': type, 'action': 'flag'}),
    ).where((r) => numOf(r['reason_type']) > 0).toList();
    if (!mounted) return;
    if (reasons.isEmpty) {
      toast(context, '暂时没有可选的举报原因');
      return;
    }
    final sent = await showDialog<bool>(
      context: context,
      builder: _memberModal(
        hub,
        _Report(hub: hub, type: type, id: id, reasons: reasons),
      ),
    );
    if (mounted && sent == true) toast(context, '举报已提交');
  });

  void _accept(Json answer) => _run('accept', () async {
    final undo = numOf(answer['accepted']) == 2;
    final id = _id(answer['id']);
    final current = _id(question['accepted_answer_id']);
    if (!undo && current.isNotEmpty && !_same(current, id)) {
      final ok = await showDialog<bool>(
        context: context,
        builder: (ctx) => AlertDialog(
          title: const Text('更换采纳的回答？'),
          actions: [
            TextButton(
              onPressed: () => Navigator.pop(ctx),
              child: const Text('取消'),
            ),
            FilledButton(
              onPressed: () => Navigator.pop(ctx, true),
              child: const Text('更换'),
            ),
          ],
        ),
      );
      if (!mounted || ok != true) return;
    }
    await hub.api.post('/answer/acceptance', {
      'question_id': qid,
      'answer_id': undo ? '0' : id,
    });
    if (!mounted) return;
    setState(() {
      question['accepted_answer_id'] = undo ? '0' : id;
      for (final item in answers) {
        item['accepted'] = !undo && _same(item['id'], id) ? 2 : 1;
      }
    });
    toast(context, undo ? '已取消采纳' : '已采纳回答');
  });

  Widget _bookmarkButton(Json item, {bool inDock = false}) {
    final saved = item['collected'] == true;
    return IconButton(
      tooltip: '${saved ? '取消收藏' : '收藏'}${inDock ? '帖子' : ''}',
      onPressed: () => _bookmark(item),
      isSelected: saved,
      color: saved ? Theme.of(context).colorScheme.primary : null,
      icon: Icon(
        saved ? Icons.bookmark_rounded : Icons.bookmark_border_rounded,
      ),
    );
  }

  Widget _actions(Json item, {bool answer = false}) {
    final id = _id(item['id']);
    final up = item['vote_status'] == 'vote_up';
    final down = item['vote_status'] == 'vote_down';
    final accepted = numOf(item['accepted']) == 2;
    final followed = item['is_followed'] == true;
    final colors = Theme.of(context).colorScheme;
    return IconTheme.merge(
      data: IconThemeData(size: 20, color: colors.onSurfaceVariant),
      child: Wrap(
        alignment: WrapAlignment.spaceBetween,
        crossAxisAlignment: WrapCrossAlignment.center,
        children: [
          TextButton.icon(
            style: TextButton.styleFrom(
              foregroundColor: up ? colors.onPrimary : colors.primary,
              backgroundColor: up ? colors.primary : colors.primaryContainer,
              padding: const EdgeInsets.symmetric(horizontal: 12),
              minimumSize: const Size(0, 36),
            ),
            onPressed: () => _vote(item),
            icon: Icon(
              up ? Icons.thumb_up_rounded : Icons.thumb_up_alt_outlined,
              size: 17,
            ),
            label: Text('${up ? '已赞' : '赞同'} ${numOf(item['vote_count'])}'),
          ),
          IconButton(
            tooltip: down ? '取消反对' : '反对',
            onPressed: () => _vote(item, down: true),
            isSelected: down,
            color: down ? colors.primary : null,
            icon: Icon(
              down ? Icons.thumb_down_rounded : Icons.thumb_down_alt_outlined,
              size: 18,
            ),
          ),
          if (answer) ...[
            _bookmarkButton(item),
            IconButton(
              tooltip: '分享回答',
              icon: const Icon(Icons.ios_share_rounded, size: 19),
              onPressed: () => _share(answer: id),
            ),
            if (hub.signedIn &&
                (_mine(hub, _author(question)) ||
                    const {2, 3}.contains(numOf(hub.user?['role_id']))))
              TextButton(
                style: TextButton.styleFrom(
                  padding: const EdgeInsets.symmetric(horizontal: 6),
                  minimumSize: const Size(44, 36),
                ),
                onPressed: () => _accept(item),
                child: Text(accepted ? '取消采纳' : '采纳'),
              ),
          ] else
            TextButton.icon(
              style: TextButton.styleFrom(
                padding: const EdgeInsets.symmetric(horizontal: 6),
                foregroundColor: followed
                    ? colors.onSurfaceVariant
                    : colors.primary,
              ),
              onPressed: _follow,
              icon: Icon(
                followed ? Icons.check_rounded : Icons.add_rounded,
                size: 18,
              ),
              label: Text(followed ? '已关注' : '关注帖子'),
            ),
          IconButton(
            tooltip: '举报${answer ? '回答' : '帖子'}',
            onPressed: () => _report(answer ? 'answer' : 'question', id),
            icon: const Icon(Icons.outlined_flag_rounded, size: 19),
          ),
        ],
      ),
    );
  }

  Widget _byline(Json item, {String? kind, bool comment = false}) {
    final user = _author(item);
    final name = str(user['username']);
    final time = ago(item['created_at'] ?? item['create_time']);
    return InkWell(
      onTap: offline || name.isEmpty
          ? null
          : () => hub.openProfile(context, name),
      borderRadius: BorderRadius.circular(14),
      child: PostByline(
        // Offline copies must never trigger an avatar request.
        user: offline
            ? {'display_name': displayName(user), 'id': user['id']}
            : user,
        size: comment
            ? 30
            : item == question
            ? 42
            : 36,
        kind: kind,
        accepted: numOf(item['accepted']) == 2,
        ai: item['contains_ai_generated'] == true,
        meta: [
          if (time.isNotEmpty) time,
          if (item == question && !offline) ...[
            if (item['view_count'] != null) '${numOf(item['view_count'])} 浏览',
            if (item['follow_count'] != null)
              '${numOf(item['follow_count'])} 关注',
          ],
        ].join(' · '),
      ),
    );
  }

  Widget _section(
    List<Widget> children, {
    Key? key,
    bool focus = false,
    bool answer = false,
  }) {
    final colors = Theme.of(context).colorScheme;
    return Container(
      key: key,
      margin: EdgeInsets.only(bottom: answer ? 0 : 8),
      padding: const EdgeInsets.fromLTRB(18, 16, 18, 12),
      decoration: BoxDecoration(
        color: focus
            ? Color.alphaBlend(
                colors.primary.withValues(alpha: .05),
                colors.surface,
              )
            : colors.surface,
        border: Border(
          top: answer
              ? BorderSide(
                  color: colors.outlineVariant.withValues(alpha: .55),
                  width: .75,
                )
              : BorderSide.none,
          left: focus
              ? BorderSide(color: colors.primary, width: 3)
              : BorderSide.none,
        ),
      ),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: children,
      ),
    );
  }

  Widget _question() {
    const kinds = {
      'help': '求助',
      'discussion': '讨论',
      'tutorial': '教程',
      'resource': '资源',
      'project': '项目',
      'poll': '投票',
    };
    final kind = kinds[question['metar_kind']];
    final tags = rows(question['tags']);
    final colors = Theme.of(context).colorScheme;
    return _section([
      _byline(question, kind: kind),
      if (offline || closed || numOf(question['pin']) == 2)
        Padding(
          padding: const EdgeInsets.only(top: 12),
          child: Wrap(
            spacing: 6,
            runSpacing: 4,
            children: [
              if (offline) const _Label('离线副本'),
              if (numOf(question['pin']) == 2) const _Label('置顶'),
              if (closed) const _Label('已关闭'),
            ],
          ),
        ),
      const SizedBox(height: 14),
      Semantics(
        header: true,
        child: Text(title, style: postTitleStyle(context)),
      ),
      const SizedBox(height: 14),
      PostMarkdown(hub: hub, data: _body(question), offline: offline),
      if (tags.isNotEmpty)
        Padding(
          padding: const EdgeInsets.only(top: 12),
          child: Wrap(
            spacing: 8,
            children: [
              for (final tag in tags)
                TextButton.icon(
                  style: TextButton.styleFrom(
                    foregroundColor: colors.primary,
                    disabledForegroundColor: colors.onSurfaceVariant,
                    backgroundColor: colors.surfaceContainerLow,
                    minimumSize: const Size(0, 32),
                    padding: const EdgeInsets.symmetric(horizontal: 10),
                    shape: RoundedRectangleBorder(
                      borderRadius: BorderRadius.circular(10),
                    ),
                  ),
                  icon: const Icon(Icons.tag_rounded, size: 15),
                  label: Text(
                    str(tag['display_name'], str(tag['slug_name'])),
                    maxLines: 1,
                    overflow: TextOverflow.ellipsis,
                  ),
                  onPressed: offline || str(tag['slug_name']).isEmpty
                      ? null
                      : () =>
                            hub.openSearch(context, tag: str(tag['slug_name'])),
                ),
            ],
          ),
        ),
      if (!offline) ...[
        _Poll(hub: hub, id: qid, expected: kind == '投票'),
        const SizedBox(height: 6),
        _actions(question),
        _Related(key: _related, post: this),
        const SizedBox(height: 12),
        _Comments(
          key: _questionComments,
          post: this,
          parent: question,
          target: answerId.isEmpty ? commentId : '',
        ),
      ],
    ]);
  }

  Widget _answer(Json item) {
    final focus = _same(item['id'], answerId);
    return _section(
      key: focus ? _answerKey : ValueKey(item['id']),
      focus: focus,
      answer: true,
      [
        _byline(item),
        const SizedBox(height: 14),
        PostMarkdown(hub: hub, data: _body(item), offline: offline),
        if (!offline) ...[
          const SizedBox(height: 8),
          _actions(item, answer: true),
          _Comments(post: this, parent: item, target: focus ? commentId : ''),
        ],
      ],
    );
  }

  Widget _heading() {
    final count = offline
        ? answers.length
        : numOf(question['answer_count'] ?? answers.length);
    final theme = Theme.of(context);
    return Material(
      key: _listKey,
      color: Theme.of(context).colorScheme.surface,
      child: Padding(
        padding: const EdgeInsets.symmetric(horizontal: 18, vertical: 6),
        child: Row(
          children: [
            Container(
              height: 16,
              width: 4,
              decoration: BoxDecoration(
                color: theme.colorScheme.primary,
                borderRadius: BorderRadius.circular(4),
              ),
            ),
            const SizedBox(width: 8),
            Expanded(
              child: Text(
                '$count 条回答',
                style: theme.textTheme.titleMedium?.copyWith(
                  fontWeight: FontWeight.w700,
                ),
              ),
            ),
            if (!offline && count > 1)
              Flexible(
                child: PopupMenuButton<String>(
                  tooltip: '回答排序',
                  enabled: !_loadingAnswers,
                  initialValue: _order,
                  onSelected: (value) {
                    if (_order == value) return;
                    _order = value;
                    _answers(reset: true);
                  },
                  itemBuilder: (_) => [
                    for (final e in _orders.entries)
                      PopupMenuItem(value: e.key, child: Text(e.value)),
                  ],
                  child: Padding(
                    padding: const EdgeInsets.symmetric(vertical: 12),
                    child: Row(
                      mainAxisSize: MainAxisSize.min,
                      children: [
                        Flexible(
                          child: Text(
                            _orders[_order]!,
                            style: theme.textTheme.labelMedium?.copyWith(
                              color: theme.colorScheme.onSurfaceVariant,
                            ),
                          ),
                        ),
                        Icon(
                          Icons.keyboard_arrow_down_rounded,
                          size: 18,
                          color: theme.colorScheme.onSurfaceVariant,
                        ),
                      ],
                    ),
                  ),
                ),
              ),
          ],
        ),
      ),
    );
  }

  static const _orders = {
    'default': '默认排序',
    'updated': '最新回答',
    'created': '最早回答',
    'vote': '赞同最多',
  };

  Widget _bar() {
    final colors = Theme.of(context).colorScheme;
    return Material(
      color: colors.surface,
      shape: Border(top: BorderSide(color: colors.outlineVariant, width: .75)),
      child: SafeArea(
        top: false,
        minimum: const EdgeInsets.symmetric(horizontal: 12, vertical: 8),
        child: Center(
          heightFactor: 1,
          child: ConstrainedBox(
            constraints: const BoxConstraints(maxWidth: 728),
            child: offline
                ? TextButton.icon(
                    onPressed: () => hub.openPost(
                      context,
                      qid,
                      answerId: page.answerId,
                      commentId: page.commentId,
                    ),
                    icon: const Icon(Icons.refresh_rounded),
                    label: const Text('查看在线版本'),
                  )
                : LayoutBuilder(builder: _dock),
          ),
        ),
      ),
    );
  }

  Widget _dock(BuildContext context, BoxConstraints constraints) {
    final colors = Theme.of(context).colorScheme;
    final canAnswer =
        !closed && str(obj(question['operation'])['type']).isEmpty;
    final scale = MediaQuery.textScalerOf(context).scale(14);
    final compact = constraints.maxWidth < 336 || scale > 18;
    final showPen =
        constraints.maxWidth - (canAnswer ? 4 : 3) * 48 >
        (canAnswer ? 3 : 4) * scale + 44;
    void comment() => _questionComments.currentState?.write();
    void chat() => _related.currentState?._openChat();
    return IconButtonTheme(
      data: IconButtonThemeData(
        style: IconButton.styleFrom(
          foregroundColor: colors.onSurfaceVariant,
          iconSize: 22,
        ),
      ),
      child: Row(
        children: [
          Expanded(
            child: TextButton.icon(
              style: TextButton.styleFrom(
                alignment: showPen ? Alignment.centerLeft : Alignment.center,
                backgroundColor: colors.surfaceContainerLow,
                foregroundColor: colors.onSurfaceVariant,
                minimumSize: const Size(0, 44),
                padding: EdgeInsets.symmetric(horizontal: compact ? 8 : 14),
                shape: const StadiumBorder(),
              ),
              onPressed: canAnswer ? () => _compose() : comment,
              icon: showPen
                  ? Icon(
                      canAnswer
                          ? Icons.edit_outlined
                          : Icons.mode_comment_outlined,
                      size: 18,
                    )
                  : null,
              label: Text(
                canAnswer ? '写回答' : '评论帖子',
                maxLines: 1,
                overflow: TextOverflow.ellipsis,
              ),
            ),
          ),
          if (canAnswer)
            IconButton(
              tooltip: '评论帖子',
              onPressed: comment,
              icon: ValueListenableBuilder<int?>(
                valueListenable: _commentCount,
                builder: (context, count, icon) => (count ?? 0) > 0
                    ? Badge(
                        backgroundColor: colors.primaryContainer,
                        textColor: colors.onPrimaryContainer,
                        textStyle: Theme.of(context).textTheme.labelSmall
                            ?.copyWith(
                              fontSize: 10,
                              fontWeight: FontWeight.w700,
                            ),
                        label: Text(count! > 99 ? '99+' : '$count'),
                        child: icon,
                      )
                    : icon!,
                child: const Icon(Icons.mode_comment_outlined),
              ),
            ),
          IconButton(
            tooltip: '跳到回答',
            icon: const Icon(Icons.keyboard_double_arrow_down_rounded),
            onPressed: () => _reveal(_listKey),
          ),
          if (compact)
            IconButton(
              tooltip: '相关聊天',
              color: colors.primary,
              icon: const Icon(Icons.forum_rounded),
              onPressed: chat,
            )
          else
            TextButton.icon(
              style: TextButton.styleFrom(
                padding: const EdgeInsets.symmetric(horizontal: 6),
              ),
              onPressed: chat,
              icon: const Icon(Icons.forum_rounded, size: 20),
              label: const Text('聊聊'),
            ),
          _bookmarkButton(question, inDock: true),
        ],
      ),
    );
  }

  Widget _content() {
    if (_loading) return const Center(child: CircularProgressIndicator());
    if (_failed || _unavailable)
      return FailureView(
        retry: _load,
        message: _failed ? '帖子加载失败' : '帖子不存在或已不可见',
      );
    final view = SingleChildScrollView(
      key: ValueKey(_epoch),
      physics: const AlwaysScrollableScrollPhysics(),
      child: Center(
        child: ConstrainedBox(
          constraints: const BoxConstraints(maxWidth: 760),
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.stretch,
            children: [
              _question(),
              _heading(),
              if (_missingAnchor) const _Hint('目标内容不在当前可见范围内'),
              for (final item in answers) _answer(item),
              if (_loadingAnswers)
                const LinearProgressIndicator()
              else if (_answerError)
                _Retry('回答加载失败', () => _answers())
              else if (_hasMore)
                TextButton(
                  onPressed: () => _answers(),
                  child: const Text('加载更多回答'),
                )
              else if (answers.isEmpty)
                _Hint(offline ? '此副本未保存回答' : '还没有公开回答'),
              if (offline) const _Hint('离线阅读不包含图片、评论、投票和成员聊天'),
              const SizedBox(height: 36),
            ],
          ),
        ),
      ),
    );
    return offline ? view : RefreshIndicator(onRefresh: _load, child: view);
  }

  @override
  Widget build(BuildContext context) {
    final ready = !_loading && !_failed && !_unavailable;
    return Scaffold(
      backgroundColor: Theme.of(context).colorScheme.surfaceContainerLow,
      appBar: AppBar(
        scrolledUnderElevation: 0,
        backgroundColor: Theme.of(context).colorScheme.surface,
        titleSpacing: Navigator.canPop(context) ? 0 : 18,
        leading: Navigator.canPop(context)
            ? IconButton(
                tooltip: MaterialLocalizations.of(context).backButtonTooltip,
                icon: const Icon(Icons.arrow_back_ios_new_rounded, size: 20),
                onPressed: () => Navigator.maybePop(context),
              )
            : null,
        title: FittedBox(
          fit: BoxFit.scaleDown,
          child: Text(
            offline ? '离线阅读' : '帖子详情',
            style: Theme.of(context).textTheme.titleMedium
                ?.copyWith(fontWeight: FontWeight.w700),
          ),
        ),
        actions: ready
            ? [
                IconButton(
                  tooltip: '问小衡',
                  icon: const Icon(Icons.auto_awesome_outlined),
                  onPressed: () => hub.assistant(
                    context,
                    title: title,
                    text: _body(question),
                  ),
                ),
                IconButton(
                  tooltip: '分享帖子',
                  icon: const Icon(Icons.ios_share_rounded, size: 21),
                  onPressed: () => _share(),
                ),
                if (!offline)
                  PopupMenuButton<String>(
                    tooltip: '更多操作',
                    icon: const Icon(Icons.more_horiz_rounded),
                    itemBuilder: (_) => const [
                      PopupMenuItem(value: 'save', child: Text('保存离线副本')),
                      PopupMenuItem(value: 'web', child: Text('打开网页版')),
                      PopupMenuItem(value: 'reload', child: Text('刷新帖子')),
                    ],
                    onSelected: (action) {
                      if (action == 'save') _save();
                      if (action == 'reload') _load();
                      if (action == 'web')
                        _run(
                          'web',
                          () => hub.openWeb(
                            _path(qid, answer: answerId, comment: commentId),
                          ),
                          login: false,
                        );
                    },
                  ),
              ]
            : null,
      ),
      body: SafeArea(top: false, bottom: !ready, child: _content()),
      bottomNavigationBar: ready ? _bar() : null,
    );
  }
}

// Published posts and local previews share the same reading layout.
TextStyle? postTitleStyle(BuildContext context) => Theme.of(context)
    .textTheme
    .headlineSmall
    ?.copyWith(
      fontSize: 23,
      height: 1.42,
      fontWeight: FontWeight.w800,
      letterSpacing: -.3,
    );

class PostByline extends StatelessWidget {
  const PostByline({
    required this.user,
    required this.meta,
    this.size = 42,
    this.kind,
    this.accepted = false,
    this.ai = false,
    super.key,
  });
  final Json user;
  final String meta;
  final double size;
  final String? kind;
  final bool accepted, ai;

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final colors = theme.colorScheme;
    return Row(
      children: [
        Avatar(user, size: size),
        const SizedBox(width: 10),
        Expanded(
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              Wrap(
                spacing: 6,
                runSpacing: 4,
                crossAxisAlignment: WrapCrossAlignment.center,
                children: [
                  Text(
                    displayName(user),
                    maxLines: 2,
                    overflow: TextOverflow.ellipsis,
                    style: theme.textTheme.titleSmall?.copyWith(
                      color: colors.onSurface,
                      fontSize: size >= 40 ? 16 : 14,
                      fontWeight: FontWeight.w700,
                    ),
                  ),
                  if (accepted) const _Label('已采纳'),
                  if (ai) const _Label('含 AI 生成内容'),
                ],
              ),
              if (meta.isNotEmpty)
                Padding(
                  padding: const EdgeInsets.only(top: 2),
                  child: Text(
                    meta,
                    style: theme.textTheme.bodySmall?.copyWith(
                      color: colors.onSurfaceVariant,
                      height: 1.45,
                    ),
                  ),
                ),
            ],
          ),
        ),
        if (kind != null) ...[const SizedBox(width: 8), _Label(kind!)],
      ],
    );
  }
}

class PostAiDisclosure extends StatelessWidget {
  const PostAiDisclosure({
    required this.value,
    required this.onChanged,
    this.explain = false,
    super.key,
  });
  final bool value, explain;
  final ValueChanged<bool>? onChanged;

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final colors = theme.colorScheme;
    return MergeSemantics(
      child: InkWell(
        onTap: onChanged == null ? null : () => onChanged!(!value),
        borderRadius: BorderRadius.circular(14),
        child: Padding(
          padding: const EdgeInsets.symmetric(vertical: 4),
          child: Row(
            children: [
              Icon(
                Icons.auto_awesome_outlined,
                color: value ? colors.primary : colors.onSurfaceVariant,
                size: 19,
              ),
              const SizedBox(width: 10),
              Expanded(
                child: Column(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  children: [
                    Text(
                      '包含 AI 生成内容',
                      style: theme.textTheme.bodyMedium?.copyWith(
                        fontWeight: FontWeight.w600,
                      ),
                    ),
                    if (explain)
                      Text(
                        'AI 起草或实质改写需标注，简单校对除外。',
                        style: theme.textTheme.bodySmall?.copyWith(
                          color: colors.onSurfaceVariant,
                          height: 1.6,
                        ),
                      ),
                  ],
                ),
              ),
              Checkbox(
                shape: const CircleBorder(),
                value: value,
                onChanged: onChanged == null
                    ? null
                    : (next) => onChanged!(next == true),
              ),
            ],
          ),
        ),
      ),
    );
  }
}

class _Label extends StatelessWidget {
  const _Label(this.text);
  final String text;

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    return DecoratedBox(
      decoration: BoxDecoration(
        borderRadius: BorderRadius.circular(8),
        color: theme.colorScheme.primaryContainer,
      ),
      child: Padding(
        padding: const EdgeInsets.symmetric(horizontal: 9, vertical: 4),
        child: Text(
          text,
          style: theme.textTheme.labelMedium?.copyWith(
            fontWeight: FontWeight.w600,
            color: theme.colorScheme.primary,
          ),
        ),
      ),
    );
  }
}

class _Hint extends StatelessWidget {
  const _Hint(this.text);
  final String text;
  @override
  Widget build(BuildContext context) => Padding(
    padding: const EdgeInsets.all(14),
    child: Text(
      text,
      textAlign: TextAlign.center,
      style: Theme.of(context).textTheme.bodySmall
          ?.copyWith(color: Theme.of(context).colorScheme.onSurfaceVariant),
    ),
  );
}

class _Retry extends StatelessWidget {
  const _Retry(this.label, this.retry);
  final String label;
  final VoidCallback retry;
  @override
  Widget build(BuildContext context) => TextButton.icon(
    onPressed: retry,
    icon: const Icon(Icons.refresh, size: 18),
    label: Text('$label，重试'),
  );
}

class PostMarkdown extends StatelessWidget {
  const PostMarkdown({
    required this.hub,
    required this.data,
    this.offline = false,
    this.small = false,
    this.preview = false,
    super.key,
  });
  final Hub hub;
  final String data;
  final bool offline, small, preview;

  Future<void> _open(BuildContext context, String raw) async {
    if (offline) {
      toast(context, '请在在线版本中打开链接');
      return;
    }
    try {
      final local = siteLink(raw);
      if (local != null) {
        final parts = local.pathSegments;
        final params = local.queryParameters;
        if (parts.length >= 2 &&
            parts.first == 'questions' &&
            validId(parts[1])) {
          final answer = parts.length == 3 || parts.length == 4
              ? _id(parts.last)
              : '';
          final comment = _id(params['commentId']);
          await hub.openPost(
            context,
            parts[1],
            answerId: answer.isEmpty ? null : answer,
            commentId: comment.isEmpty ? null : comment,
            chatSeq: int.tryParse(str(params['chatMessage'])),
            draftChat: params['draftChat'] == '1',
          );
        } else if (parts.length == 2 && parts.first == 'users') {
          await hub.openProfile(context, parts[1]);
        } else if (parts.length == 2 && parts.first == 'tags') {
          await hub.openSearch(context, tag: parts[1]);
        } else if (local.path == '/latest' && validId(params['chatPost'])) {
          await hub.openChat(context, questionId: params['chatPost']);
        } else {
          await hub.openWeb(local.toString().substring(site.length));
        }
        return;
      }
      final uri = Uri.tryParse(raw);
      if (uri == null ||
          !{'https', 'http'}.contains(uri.scheme) ||
          uri.host.isEmpty ||
          uri.host == siteUri.host ||
          uri.userInfo.isNotEmpty ||
          raw.contains('\\')) {
        toast(context, '无法打开此链接');
        return;
      }
      final allow = await showDialog<bool>(
        context: context,
        builder: (ctx) => AlertDialog(
          scrollable: true,
          title: const Text('在浏览器中打开外部链接？'),
          content: Text(uri.host),
          actions: [
            TextButton(
              onPressed: () => Navigator.pop(ctx),
              child: const Text('取消'),
            ),
            FilledButton(
              onPressed: () => Navigator.pop(ctx, true),
              child: const Text('打开'),
            ),
          ],
        ),
      );
      if (!context.mounted || allow != true) return;
      if (!await launchUrl(uri, mode: LaunchMode.externalApplication) &&
          context.mounted) {
        toast(context, '无法打开此链接');
      }
    } catch (e) {
      if (context.mounted) showFailure(context, e);
    }
  }

  @override
  Widget build(BuildContext context) {
    if (data.isEmpty) return const SizedBox.shrink();
    final theme = Theme.of(context);
    final colors = theme.colorScheme;
    final text = small ? theme.textTheme.bodyMedium : theme.textTheme.bodyLarge;
    final heading = theme.textTheme.titleMedium?.copyWith(
      fontWeight: FontWeight.w700,
      height: 1.5,
    );
    final body = MarkdownBody(
      data: data,
      extensionSet: md.ExtensionSet.gitHubFlavored,
      styleSheet: MarkdownStyleSheet.fromMaterialUiTheme(theme).copyWith(
        p: text?.copyWith(
          fontSize: small ? 14 : 16,
          height: small ? 1.65 : 1.8,
          letterSpacing: .1,
        ),
        h1: heading?.copyWith(fontSize: small ? 17 : 21),
        h2: heading?.copyWith(fontSize: small ? 16 : 19),
        h3: heading?.copyWith(fontSize: small ? 15 : 17),
        blockSpacing: small ? 8 : 15,
        a: TextStyle(
          color: colors.primary,
          fontWeight: FontWeight.w600,
          decoration: TextDecoration.underline,
          decorationColor: colors.primary.withValues(alpha: .45),
        ),
        code: theme.textTheme.bodyMedium?.copyWith(
          fontFamily: 'monospace',
          height: 1.55,
          backgroundColor: colors.surfaceContainerHigh,
        ),
        codeblockPadding: const EdgeInsets.all(14),
        codeblockDecoration: BoxDecoration(
          color: colors.surfaceContainerHigh,
          borderRadius: BorderRadius.circular(14),
        ),
        blockquote: text?.copyWith(color: colors.onSurfaceVariant, height: 1.7),
        blockquotePadding: const EdgeInsets.symmetric(
          horizontal: 14,
          vertical: 10,
        ),
        blockquoteDecoration: BoxDecoration(
          color: colors.surfaceContainerLow,
          border: Border(left: BorderSide(color: colors.primary, width: 3)),
        ),
      ),
      // Drafts have no link actions. Never let the Markdown renderer load a
      // local file or an arbitrary host, or request any offline image.
      onTapLink: preview ? null : (_, href, _) => _open(context, href ?? ''),
      imageBuilder: (uri, title, alt) {
        final url = offline ? null : imageUrl(uri.toString());
        final placeholder = Text(
          '〔${str(alt, '图片')}〕',
          style: theme.textTheme.bodySmall,
        );
        if (url == null)
          return preview ? const Text('〔外部图片，预览时不加载〕') : placeholder;
        final radius = BorderRadius.circular(small ? 10 : 16);
        final image = ClipRRect(
          borderRadius: radius,
          child: Container(
            color: colors.surfaceContainerLow,
            constraints: const BoxConstraints(maxHeight: 420),
            child: Image.network(
              url,
              // The paragraph constrains this to the available reading width,
              // including narrower lists and quotations. Don't crop tall art.
              width: small ? null : MediaQuery.sizeOf(context).width,
              fit: BoxFit.contain,
              cacheWidth: preview ? 1080 : null,
              semanticLabel: alt,
              // Reserve space while loading so the following paragraph and
              // reply controls don't start on top of a large illustration.
              frameBuilder: (_, child, frame, _) => frame != null
                  ? child
                  : AspectRatio(
                      aspectRatio: 16 / 9,
                      child: Icon(
                        Icons.landscape_outlined,
                        size: 28,
                        color: colors.outline,
                      ),
                    ),
              errorBuilder: (_, _, _) => Padding(
                padding: const EdgeInsets.all(12),
                child: preview ? const Text('〔图片暂时无法预览〕') : placeholder,
              ),
            ),
          ),
        );
        return preview
            ? image
            : InkWell(
                borderRadius: radius,
                onTap: () => hub.showImage(context, url),
                child: image,
              );
      },
    );
    return preview ? body : SelectionArea(child: body);
  }
}

// Each surface owns its own paging and reply target. A reply still belongs to
// the question/answer; only reply_comment_id points at the previous comment.
class _Comments extends StatefulWidget {
  const _Comments({
    required this.post,
    required this.parent,
    required this.target,
    super.key,
  });
  final _DetailState post;
  final Json parent;
  final String target;
  @override
  State<_Comments> createState() => _CommentsState();
}

class _CommentsState extends State<_Comments> {
  static const _size = 5;
  final _focusKey = GlobalKey();
  final _comments = <Json>[];
  final _drafts = <String, (String, bool)>{};
  _DetailState get post => widget.post;
  String get id => _id(widget.parent['id']);
  bool get isQuestion => id == post.qid;
  String get _label => isQuestion ? '评论帖子' : '评论此回答';
  int _page = 0, _count = 0, _request = 0;
  bool _open = false, _busy = false, _failed = false, _missing = false;
  String _focus = '';

  @override
  void initState() {
    super.initState();
    // Avoid fetching a separate page for every answer on first paint.
    if (isQuestion || widget.target.isNotEmpty) _load(target: widget.target);
  }

  Future<void> _load({String? target}) async {
    final request = ++_request;
    if (target != null) {
      _page = 0;
      _focus = target;
      _comments.clear();
    }
    final next = _page + 1;
    setState(() {
      _open = _busy = true;
      _failed = _missing = false;
    });
    try {
      final result = await post.hub.api.get('/comment/page', {
        'object_id': id,
        'page': next,
        'page_size': _size,
        'query_cond': 'created_at',
        if (next == 1 && _focus.isNotEmpty) 'comment_id': _focus,
      });
      if (!mounted || request != _request) return;
      // Answer can append the requested comment *in addition* to page_size.
      // Page offsets, not merged lengths, determine when to stop.
      final seen = _comments.map((e) => _alias(_id(e['comment_id']))).toSet();
      for (final c in rows(result)) {
        final cid = _id(c['comment_id']);
        if (cid.isEmpty || !_same(c['object_id'], id) || !seen.add(_alias(cid)))
          continue;
        _comments.add(Json.of(c));
      }
      _page = next;
      _count = numOf(obj(result)['count'] ?? _comments.length);
      if (isQuestion) post._commentCount.value = _count;
      if (_focus.isNotEmpty && next == 1) {
        _missing = !_comments.any((c) => _same(c['comment_id'], _focus));
        _reveal(_focusKey);
      }
    } catch (_) {
      if (mounted && request == _request) {
        _failed = true;
        if (_focus.isNotEmpty && next == 1) _reveal(_focusKey);
      }
    } finally {
      if (mounted && request == _request) setState(() => _busy = false);
    }
  }

  void write([Json? reply]) {
    final target = _id(reply?['comment_id']);
    if (reply != null && (target.isEmpty || !_same(reply['object_id'], id)))
      return;
    post._run('comment', () async {
      if (!mounted) return;
      final result = await showModalBottomSheet<String>(
        context: context,
        isScrollControlled: true,
        useSafeArea: true,
        backgroundColor: Theme.of(context).colorScheme.surface,
        shape: const RoundedRectangleBorder(
          borderRadius: BorderRadius.vertical(top: Radius.circular(24)),
        ),
        builder: _memberModal(
          post.hub,
          _WriteComment(
            hub: post.hub,
            parent: id,
            reply: target,
            title: reply == null ? _label : '回复 ${displayName(_author(reply))}',
            excerpt: reply == null ? '' : _body(reply),
            draft: _drafts[target],
            onChange: (value) => _drafts[target] = value,
          ),
        ),
      );
      if (!mounted || result == null) return;
      _drafts.remove(target);
      toast(context, '评论已提交');
      // Read back from the public scope: a submitted comment may need review.
      await _load(target: result);
    });
  }

  void _jump(String target) {
    if (_comments.any((c) => _same(c['comment_id'], target))) {
      setState(() {
        _focus = target;
        _missing = false;
      });
      _reveal(_focusKey);
    } else {
      _load(target: target);
    }
  }

  Widget _row(Json c) {
    final colors = Theme.of(context).colorScheme;
    final cid = _id(c['comment_id']);
    final focus = _same(cid, _focus);
    final parent = _id(c['reply_comment_id']);
    final liked = c['is_vote'] == true;
    return Container(
      key: focus ? _focusKey : ValueKey(cid),
      padding: const EdgeInsets.only(top: 12),
      decoration: BoxDecoration(
        color: focus ? colors.primary.withValues(alpha: .08) : null,
        border: Border(
          top: BorderSide(
            color: colors.outlineVariant.withValues(alpha: .55),
            width: .75,
          ),
        ),
      ),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          post._byline(c, comment: true),
          Padding(
            padding: const EdgeInsets.only(left: 40, top: 6),
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.stretch,
              children: [
                if (parent.isNotEmpty)
                  InkWell(
                    onTap: () => _jump(parent),
                    child: Padding(
                      padding: const EdgeInsets.symmetric(vertical: 6),
                      child: Row(
                        children: [
                          Icon(
                            Icons.subdirectory_arrow_right_rounded,
                            color: colors.primary,
                            size: 16,
                          ),
                          const SizedBox(width: 4),
                          Expanded(
                            child: Text(
                              '回复 ${str(c['reply_user_display_name'], str(c['reply_username'], '原评论'))}',
                              style: Theme.of(context).textTheme.labelMedium
                                  ?.copyWith(color: colors.primary),
                            ),
                          ),
                        ],
                      ),
                    ),
                  ),
                PostMarkdown(hub: post.hub, data: _body(c), small: true),
                Wrap(
                  spacing: 6,
                  crossAxisAlignment: WrapCrossAlignment.center,
                  children: [
                    TextButton.icon(
                      style: TextButton.styleFrom(
                        foregroundColor: liked
                            ? colors.primary
                            : colors.onSurfaceVariant,
                        padding: const EdgeInsets.symmetric(horizontal: 6),
                        minimumSize: const Size(44, 36),
                      ),
                      onPressed: () => post._vote(c),
                      icon: Icon(
                        liked
                            ? Icons.thumb_up_rounded
                            : Icons.thumb_up_alt_outlined,
                        size: 16,
                      ),
                      label: Text('${numOf(c['vote_count'])}'),
                    ),
                    TextButton.icon(
                      style: TextButton.styleFrom(
                        padding: const EdgeInsets.symmetric(horizontal: 6),
                        minimumSize: const Size(44, 36),
                      ),
                      onPressed: () => write(c),
                      icon: const Icon(Icons.reply_rounded, size: 17),
                      label: const Text('回复'),
                    ),
                    PopupMenuButton<String>(
                      tooltip: '评论操作',
                      icon: Icon(
                        Icons.more_horiz_rounded,
                        color: colors.onSurfaceVariant,
                        size: 19,
                      ),
                      itemBuilder: (_) => const [
                        PopupMenuItem(value: 'share', child: Text('分享评论')),
                        PopupMenuItem(value: 'report', child: Text('举报评论')),
                      ],
                      onSelected: (action) {
                        if (action == 'share') {
                          post._share(
                            answer: isQuestion ? null : id,
                            comment: cid,
                          );
                        } else {
                          post._report('comment', cid);
                        }
                      },
                    ),
                  ],
                ),
              ],
            ),
          ),
        ],
      ),
    );
  }

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final label = isQuestion ? '帖子评论' : '回答评论';
    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        Wrap(
          alignment: WrapAlignment.spaceBetween,
          crossAxisAlignment: WrapCrossAlignment.center,
          children: [
            TextButton.icon(
              style: TextButton.styleFrom(
                foregroundColor: theme.colorScheme.onSurface,
                textStyle: theme.textTheme.titleSmall?.copyWith(
                  fontWeight: FontWeight.w700,
                ),
                padding: EdgeInsets.zero,
              ),
              iconAlignment: IconAlignment.end,
              icon: Icon(
                _open ? Icons.expand_less_rounded : Icons.expand_more_rounded,
                size: 18,
              ),
              label: Text(_page > 0 ? '$label · $_count' : label),
              onPressed: () {
                if (!_open && _page == 0) {
                  _load();
                } else {
                  setState(() => _open = !_open);
                }
              },
            ),
            TextButton.icon(
              onPressed: write,
              style: TextButton.styleFrom(
                padding: const EdgeInsets.symmetric(horizontal: 10),
                minimumSize: const Size(0, 34),
                textStyle: theme.textTheme.labelMedium?.copyWith(
                  fontWeight: FontWeight.w600,
                ),
                backgroundColor: theme.colorScheme.primary.withValues(
                  alpha: .07,
                ),
              ),
              icon: const Icon(Icons.edit_outlined, size: 15),
              label: Text(_label),
            ),
          ],
        ),
        if (_open) ...[
          if (_missing)
            KeyedSubtree(key: _focusKey, child: const _Hint('这条评论暂不可见')),
          for (final c in _comments) _row(c),
          if (_busy)
            const LinearProgressIndicator()
          else if (_failed)
            KeyedSubtree(
              key: _page == 0 && _focus.isNotEmpty ? _focusKey : null,
              child: _Retry('评论加载失败', _load),
            )
          else if (_count > _page * _size)
            TextButton(onPressed: _load, child: const Text('更多评论'))
          else if (_comments.isEmpty && !_missing)
            const _Hint('还没有评论'),
        ],
      ],
    );
  }
}

// Modal routes can outlive the detail page that opened them. Drop the old
// user's editor (including its text controller) as soon as the session changes.
WidgetBuilder _memberModal(Hub hub, Widget editor) {
  final owner = hub.userId;
  return (_) => ListenableBuilder(
    listenable: hub,
    builder: (context, _) {
      if (hub.signedIn && owner == hub.userId) return editor;
      if (ModalRoute.isCurrentOf(context) == true) {
        WidgetsBinding.instance.addPostFrameCallback((_) {
          if (context.mounted && ModalRoute.of(context)?.isCurrent == true) {
            Navigator.pop(context);
          }
        });
      }
      return const SizedBox.shrink();
    },
  );
}

class _WriteComment extends StatefulWidget {
  const _WriteComment({
    required this.hub,
    required this.parent,
    required this.reply,
    required this.title,
    required this.excerpt,
    required this.draft,
    required this.onChange,
  });
  final Hub hub;
  final String parent, reply, title, excerpt;
  final (String, bool)? draft;
  final ValueChanged<(String, bool)> onChange;
  @override
  State<_WriteComment> createState() => _WriteCommentState();
}

class _WriteCommentState extends State<_WriteComment> {
  late final _input = TextEditingController(text: widget.draft?.$1);
  late bool _ai = widget.draft?.$2 ?? false;
  bool _sending = false;
  String? _error;

  @override
  void dispose() {
    _input.dispose();
    super.dispose();
  }

  void _change() {
    widget.onChange((_input.text, _ai));
    if (_error != null) setState(() => _error = null);
  }

  Future<void> _send() async {
    if (_sending) return;
    // Answer recognizes mentions from the rendered /users/... links.
    final text = _input.text.trim().replaceAllMapped(
      RegExp(r'(^|\s)@([\w.-]{1,50})(?=\s|$|[，。！？、,!?])'),
      (m) => '${m[1]}[@${m[2]}](/users/${m[2]})',
    );
    if (text.runes.length < 2 || text.runes.length > 600) {
      setState(() => _error = '评论应为 2～600 个字符（含提及链接）');
      return;
    }
    setState(() => _sending = true);
    try {
      final result = obj(
        await widget.hub.api.post('/comment', {
          'object_id': widget.parent,
          if (widget.reply.isNotEmpty) 'reply_comment_id': widget.reply,
          'original_text': text,
          'contains_ai_generated': _ai,
        }),
      );
      if (mounted) Navigator.pop(context, _id(result['comment_id']));
    } catch (e) {
      if (!mounted) return;
      setState(() {
        _sending = false;
        _error = e is ApiFailure ? e.message : '未能确认发送，请核对后重试';
      });
    }
  }

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final colors = theme.colorScheme;
    return PopScope(
      canPop: !_sending,
      child: SafeArea(
        top: false,
        child: Padding(
          padding: EdgeInsets.only(
            bottom: MediaQuery.viewInsetsOf(context).bottom,
          ),
          child: SingleChildScrollView(
            padding: const EdgeInsets.fromLTRB(18, 12, 18, 14),
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.stretch,
              mainAxisSize: MainAxisSize.min,
              children: [
                Row(
                  children: [
                    Avatar(widget.hub.user, size: 32),
                    const SizedBox(width: 10),
                    Expanded(
                      child: Text(
                        widget.title,
                        style: theme.textTheme.titleMedium?.copyWith(
                          fontWeight: FontWeight.w700,
                        ),
                        maxLines: 2,
                        overflow: TextOverflow.ellipsis,
                      ),
                    ),
                    IconButton(
                      tooltip: '关闭',
                      onPressed: _sending ? null : () => Navigator.pop(context),
                      icon: const Icon(Icons.close_rounded, size: 20),
                    ),
                  ],
                ),
                if (widget.excerpt.isNotEmpty)
                  Container(
                    margin: const EdgeInsets.only(top: 6, bottom: 8),
                    padding: const EdgeInsets.only(left: 10),
                    decoration: BoxDecoration(
                      border: Border(
                        left: BorderSide(color: colors.primary, width: 2),
                      ),
                    ),
                    child: Text(
                      widget.excerpt,
                      maxLines: 2,
                      overflow: TextOverflow.ellipsis,
                      style: theme.textTheme.bodySmall?.copyWith(
                        color: colors.onSurfaceVariant,
                        height: 1.6,
                      ),
                    ),
                  ),
                const SizedBox(height: 8),
                TextField(
                  controller: _input,
                  autofocus: true,
                  minLines: 3,
                  maxLines: 7,
                  maxLength: 600,
                  enabled: !_sending,
                  onChanged: (_) => _change(),
                  style: theme.textTheme.bodyLarge?.copyWith(height: 1.6),
                  decoration: InputDecoration(
                    hintText: '支持 Markdown 和 @用户名',
                    hintMaxLines: 2,
                    filled: true,
                    fillColor: colors.surfaceContainerLow,
                    border: OutlineInputBorder(
                      borderRadius: BorderRadius.circular(16),
                      borderSide: BorderSide.none,
                    ),
                    errorText: _error,
                    errorMaxLines: 4,
                  ),
                ),
                PostAiDisclosure(
                  value: _ai,
                  onChanged: _sending
                      ? null
                      : (value) {
                          setState(() => _ai = value);
                          _change();
                        },
                ),
                FilledButton.icon(
                  style: FilledButton.styleFrom(
                    minimumSize: const Size(0, 46),
                    shape: const StadiumBorder(),
                  ),
                  onPressed: _sending ? null : _send,
                  icon: const Icon(Icons.arrow_upward_rounded, size: 18),
                  label: Text(
                    _sending
                        ? '正在发送…'
                        : widget.reply.isEmpty
                        ? '发表评论'
                        : '发送回复',
                  ),
                ),
              ],
            ),
          ),
        ),
      ),
    );
  }
}

class _Report extends StatefulWidget {
  const _Report({
    required this.hub,
    required this.type,
    required this.id,
    required this.reasons,
  });
  final Hub hub;
  final String type, id;
  final List<Json> reasons;
  @override
  State<_Report> createState() => _ReportState();
}

class _ReportState extends State<_Report> {
  final _detail = TextEditingController();
  Json? _reason;
  String? _error;
  bool _busy = false;
  bool get _needsText => str(_reason?['content_type']).isNotEmpty;

  @override
  void dispose() {
    _detail.dispose();
    super.dispose();
  }

  Future<void> _send() async {
    if (_busy || _reason == null) return;
    final type = numOf(_reason!['reason_type']);
    final text = _needsText ? _detail.text.trim() : '';
    if (_needsText && text.isEmpty) {
      setState(() => _error = '请补充说明');
      return;
    }
    if (type == 60 && (!text.startsWith('$site/') || siteLink(text) == null)) {
      setState(() => _error = '请填写站内原帖的完整链接');
      return;
    }
    setState(() => _busy = true);
    try {
      await widget.hub.api.post('/report', {
        'object_id': widget.id,
        'report_type': type,
        'content': text,
      });
      if (mounted) Navigator.pop(context, true);
    } catch (e) {
      if (!mounted) return;
      setState(() {
        _busy = false;
        _error = e is ApiFailure ? e.message : '提交失败，请重试';
      });
    }
  }

  @override
  Widget build(BuildContext context) {
    const labels = {'question': '帖子', 'answer': '回答', 'comment': '评论'};
    return PopScope(
      canPop: !_busy,
      child: AlertDialog(
        title: Text('举报${labels[widget.type]}'),
        scrollable: true,
        content: Column(
          mainAxisSize: MainAxisSize.min,
          children: [
            for (final reason in widget.reasons)
              ListTile(
                contentPadding: EdgeInsets.zero,
                selected: _reason == reason,
                leading: Icon(
                  _reason == reason
                      ? Icons.radio_button_checked
                      : Icons.radio_button_unchecked,
                ),
                title: Text(str(reason['name'])),
                subtitle: str(reason['description']).isEmpty
                    ? null
                    : Text(plain(reason['description'])),
                onTap: _busy
                    ? null
                    : () => setState(() {
                        _reason = reason;
                        _error = null;
                        _detail.clear();
                      }),
              ),
            if (_needsText)
              TextField(
                controller: _detail,
                maxLength: 500,
                enabled: !_busy,
                maxLines: 3,
                decoration: InputDecoration(
                  hintText: str(_reason?['placeholder'], '补充说明'),
                ),
              ),
            if (_error != null)
              Text(
                _error!,
                style: TextStyle(color: Theme.of(context).colorScheme.error),
              ),
          ],
        ),
        actions: [
          TextButton(
            onPressed: _busy ? null : () => Navigator.pop(context),
            child: const Text('取消'),
          ),
          FilledButton(
            onPressed: _busy || _reason == null ? null : _send,
            child: const Text('提交举报'),
          ),
        ],
      ),
    );
  }
}

class _Poll extends StatefulWidget {
  const _Poll({required this.hub, required this.id, required this.expected});
  final Hub hub;
  final String id;
  final bool expected;
  @override
  State<_Poll> createState() => _PollState();
}

class _PollState extends State<_Poll> {
  Json _data = {};
  final _choices = <int>{};
  bool _loading = true, _error = false, _sending = false, _editing = false;
  String? _pending;
  int get _max => numOf(_data['max_choices']);
  bool get _results => _data['results_visible'] == true;

  @override
  void initState() {
    super.initState();
    _load();
  }

  Future<void> _load() async {
    setState(() {
      _loading = true;
      _error = false;
    });
    try {
      final poll = obj(
        await widget.hub.api.get(
          widget.hub.signedIn ? '/metar/polls/mine' : '/metar/polls',
          {'question_id': widget.id},
        ),
      );
      if (!mounted) return;
      if (poll['exists'] == true &&
          (!_same(poll['question_id'], widget.id) ||
              poll['options'] is! List ||
              numOf(poll['max_choices']) < 1)) {
        throw const FormatException();
      }
      _data = poll;
      _choices.clear();
      if (poll['selected'] is List)
        _choices.addAll((poll['selected'] as List).whereType<int>());
      _pending = null;
      _editing = !_results;
    } catch (_) {
      if (mounted) _error = true;
    } finally {
      if (mounted) setState(() => _loading = false);
    }
  }

  void _toggle(int index) {
    if (_max > 1 && _choices.length >= _max && !_choices.contains(index)) {
      toast(context, '最多选 $_max 项');
      return;
    }
    setState(() {
      if (_max == 1) _choices.clear();
      if (!_choices.add(index)) _choices.remove(index);
    });
  }

  Future<void> _send() async {
    if (_sending || _choices.isEmpty || _choices.length > _max) return;
    setState(() => _sending = true);
    try {
      if (!await widget.hub.requireLogin(context) || !mounted) return;
      // Freeze the ballot on uncertain delivery. A retry must reuse both the
      // same version and key, rather than silently casting a second vote.
      _pending ??= requestId();
      final receipt = obj(
        await widget.hub.api.post('/metar/polls/command', {
          'op': 'vote',
          'question_id': widget.id,
          'choices': _choices.toList()..sort(),
          'version': numOf(_data['version']),
        }, key: _pending),
      );
      if (!mounted) return;
      if (receipt['ok'] != true) throw const FormatException();
      toast(context, '投票已提交');
      await _load();
    } catch (e) {
      if (!mounted) return;
      showFailure(context, e);
      if (e is ApiFailure && e.status >= 400 && e.status < 500) {
        _pending = null;
        if (e.status == 409) await _load();
      }
    } finally {
      if (mounted) setState(() => _sending = false);
    }
  }

  @override
  Widget build(BuildContext context) {
    if (_loading)
      return widget.expected
          ? const LinearProgressIndicator()
          : const SizedBox.shrink();
    if (_error)
      return widget.expected || _data['exists'] == true
          ? _Retry('投票加载失败', _load)
          : const SizedBox.shrink();
    if (_data['exists'] != true) return const SizedBox.shrink();
    final options = _data['options'] as List;
    final counts = _data['counts'] is List ? _data['counts'] as List : const [];
    final total = numOf(_data['total']);
    final ended = _data['ended'] == true;
    final canVote = !ended && _data['can_vote'] == true;
    final active = canVote && _editing && !_sending && _pending == null;
    final closes = numOf(_data['closes_at']);
    final theme = Theme.of(context);
    final colors = theme.colorScheme;
    return Container(
      margin: const EdgeInsets.only(top: 16),
      padding: const EdgeInsets.all(14),
      decoration: BoxDecoration(
        color: colors.surfaceContainerLow,
        borderRadius: BorderRadius.circular(16),
      ),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          Text(str(_data['title']), style: theme.textTheme.titleMedium),
          const SizedBox(height: 6),
          Text(
            [
              _max == 1 ? '单选' : '最多选 $_max 项',
              if (_results) '$total 人参与' else '投票后查看结果',
              if (ended)
                '已结束'
              else if (closes > 0)
                '${DateTime.fromMillisecondsSinceEpoch(closes * 1000).toString().substring(0, 16)} 截止',
            ].join(' · '),
            style: theme.textTheme.bodySmall,
          ),
          const SizedBox(height: 8),
          for (var i = 0; i < options.length; i++)
            Builder(
              builder: (context) {
                final chosen = _choices.contains(i);
                final count = i < counts.length ? numOf(counts[i]) : 0;
                final fraction = total > 0
                    ? (count / total).clamp(0.0, 1.0)
                    : 0.0;
                return Semantics(
                  checked: chosen,
                  child: InkWell(
                    onTap: active ? () => _toggle(i) : null,
                    borderRadius: BorderRadius.circular(12),
                    child: Container(
                      decoration: BoxDecoration(
                        borderRadius: BorderRadius.circular(12),
                        color: chosen
                            ? colors.primary.withValues(alpha: .09)
                            : colors.surface,
                      ),
                      margin: const EdgeInsets.only(bottom: 8),
                      padding: const EdgeInsets.all(12),
                      child: Column(
                        crossAxisAlignment: CrossAxisAlignment.stretch,
                        children: [
                          Row(
                            children: [
                              Icon(
                                _max == 1
                                    ? (chosen
                                          ? Icons.check_circle_rounded
                                          : Icons.circle_outlined)
                                    : (chosen
                                          ? Icons.check_box_rounded
                                          : Icons
                                                .check_box_outline_blank_rounded),
                                size: 20,
                                color: chosen
                                    ? colors.primary
                                    : colors.onSurfaceVariant,
                              ),
                              const SizedBox(width: 8),
                              Expanded(child: Text(str(options[i]))),
                            ],
                          ),
                          if (_results) ...[
                            const SizedBox(height: 6),
                            LinearProgressIndicator(
                              minHeight: 5,
                              value: fraction,
                              borderRadius: BorderRadius.circular(4),
                            ),
                            Text(
                              '$count 票 · ${(fraction * 100).toStringAsFixed(1)}%',
                              textAlign: TextAlign.end,
                              style: theme.textTheme.labelSmall,
                            ),
                          ],
                        ],
                      ),
                    ),
                  ),
                );
              },
            ),
          if (canVote && !_editing)
            OutlinedButton(
              onPressed: () => setState(() => _editing = true),
              child: const Text('修改选择'),
            )
          else if (canVote) ...[
            FilledButton(
              onPressed: _sending || _choices.isEmpty ? null : _send,
              child: Text(
                _sending
                    ? '提交中…'
                    : _pending == null
                    ? '提交投票'
                    : '重试原投票',
              ),
            ),
            if (!_sending && _pending != null)
              TextButton(onPressed: _load, child: const Text('刷新核对结果')),
            const _Hint('其他成员看不到你的选择，管理员可查看投票明细。'),
          ] else if (!ended && !widget.hub.signedIn)
            TextButton(
              onPressed: () => widget.hub.requireLogin(context),
              child: const Text('登录后投票'),
            ),
        ],
      ),
    );
  }
}

// No lobby data in public history or offline snapshots. Only a deliberate
// selection may be sent to the local reader; draft insertion requires review.
class _Related extends StatefulWidget {
  const _Related({required this.post, super.key});
  final _DetailState post;
  @override
  State<_Related> createState() => _RelatedState();
}

class _RelatedState extends State<_Related> {
  _DetailState get post => widget.post;
  Hub get hub => post.hub;
  int get _focus => post.page.chatSeq ?? 0;
  final _targetKey = GlobalKey();
  final _reviewKey = GlobalKey();
  final _selected = <int>{};
  final _messages = <int, Json>{};
  final _summary = TextEditingController();
  Json _topic = {};
  Json? _pinned;
  Timer? _timer;
  int? _cursor;
  bool _expanded = false, _more = false, _review = false;
  bool _busy = false, _failed = false;
  bool get _eligible => hub.signedIn && numOf(hub.user?['mail_status']) != 2;
  bool get _write =>
      !post.closed &&
      post.question['answered'] != true &&
      str(obj(post.question['operation'])['type']).isEmpty;

  @override
  void initState() {
    super.initState();
    if (_eligible) _load();
  }

  @override
  void dispose() {
    _timer?.cancel();
    _summary.dispose();
    super.dispose();
  }

  bool _canSelect(Json line) =>
      _write &&
      str(line['body']).isNotEmpty &&
      (_topic['owner'] == true || _mine(hub, obj(line['sender'])));

  Future<Json> _fetch({int? before, int? version}) async {
    final id = post.qid;
    final result = obj(
      await hub.api.get('/metar/chat/messages', {
        'room_id': 'lobby',
        'question_id': id,
        if (before != null) 'before': before,
        if (version != null) 'version': version,
      }),
    );
    final topic = obj(result['topic']);
    if (topic.isEmpty ||
        !_same(topic['id'] ?? id, id) ||
        str(obj(result['room'])['kind'], 'lobby') != 'lobby' ||
        result['messages'] is! List ||
        result['cursor'] is! int) {
      throw const FormatException();
    }
    return result;
  }

  void _clearReview() {
    _selected.clear();
    _review = false;
    _summary.clear();
  }

  void _merge(Json data) {
    _topic = obj(data['topic']);
    for (final line in rows(data['messages'])) {
      final seq = numOf(line['seq']);
      if (seq <= 0 || !_same(line['question_id'] ?? post.qid, post.qid))
        continue;
      if (_pinned?['seq'] == seq) _pinned = null;
      if (line['removed'] == true) {
        _messages.remove(seq);
        if (_selected.contains(seq)) _clearReview();
      } else {
        _messages[seq] = line;
      }
    }
    if (_selected.any((s) => !_canSelect(_messages[s] ?? _pinned ?? {})))
      _clearReview();
  }

  void _schedule() {
    _timer?.cancel();
    if (!_expanded || _failed) return;
    _timer = Timer(const Duration(seconds: 20), () {
      if (!mounted || !_eligible) return;
      if (ModalRoute.of(context)?.isCurrent == true &&
          WidgetsBinding.instance.lifecycleState == AppLifecycleState.resumed) {
        _load();
      } else {
        _schedule();
      }
    });
  }

  Future<bool> _load({bool older = false}) async {
    if (_busy || !_eligible) return false;
    _timer?.cancel();
    final first = _cursor == null;
    setState(() {
      _busy = true;
      _failed = false;
    });
    try {
      if (older) {
        final data = await _fetch(before: _ordered.first);
        if (!mounted || !_eligible || numOf(data['cursor']) < _cursor!)
          return false;
        _more = data['has_more'] == true;
        _merge(data);
        // Do not advance the incremental cursor with a history page.
      } else {
        var pending = false;
        for (var i = 0; i < 5; i++) {
          final data = await _fetch(version: _cursor);
          if (!mounted || !_eligible) return false;
          final initial = _cursor == null;
          if (initial) _more = data['has_more'] == true;
          _cursor = numOf(data['cursor']);
          _merge(data);
          pending = !initial && data['has_more'] == true;
          if (!pending) break;
        }
        if (pending) return false;
      }
      if (first && _focus > 0) {
        _expanded = true;
        if (_more && _messages.isNotEmpty && _ordered.first > _focus) {
          final nearby = await _fetch(before: _focus + 1);
          if (!mounted || !_eligible) return false;
          // Keep a distant notification separate so the history cursor does
          // not skip the gap between it and the newest page.
          _pinned = rows(nearby['messages'])
              .where(
                (m) =>
                    numOf(m['seq']) == _focus &&
                    m['removed'] != true &&
                    _same(m['question_id'] ?? post.qid, post.qid),
              )
              .firstOrNull;
        }
        final hit = _messages[_focus] ?? _pinned;
        if (post.page.draftChat &&
            !post._draftOpened &&
            hit != null &&
            _canSelect(hit)) {
          post._draftOpened = true;
          _selected.add(_focus);
          _beginReview();
        } else {
          _reveal(_targetKey);
        }
      }
      return true;
    } catch (_) {
      if (!mounted) return false;
      _failed = true;
      _messages.clear();
      _topic = {};
      _cursor = null;
      _pinned = null;
      _clearReview();
      return false;
    } finally {
      if (mounted) {
        setState(() => _busy = false);
        _schedule();
      }
    }
  }

  List<int> get _ordered => _messages.keys.toList()..sort();

  void _beginReview() {
    final seqs = _selected.toList()..sort();
    _summary.text = seqs
        .map((s) => str((_messages[s] ?? _pinned)?['body']))
        .join('\n\n');
    setState(() => _review = true);
    _reveal(_reviewKey);
  }

  Future<void> _confirm() async {
    if (_summary.text.trim().isEmpty) {
      toast(context, '请先写下整理后的内容');
      return;
    }
    // Recheck visibility and consume any redactions before leaving the lobby.
    final fresh = await _load();
    if (!mounted) return;
    if (!fresh || !_review || !_eligible || _selected.isEmpty) {
      toast(context, '聊天内容已变化或无法核对，请重新选择');
      return;
    }
    final text = _summary.text.trim().replaceAllMapped(
      RegExp(r'[\\`*_{}\[\]()<>!#|~@&]'),
      (m) => '\\${m[0]}',
    );
    final source = '/latest?chatPost=${Uri.encodeQueryComponent(post.qid)}';
    setState(_clearReview);
    await post._compose('$text\n\n[整理自相关聊天 · 查看讨论过程]($source)');
  }

  Widget _line(Json line) {
    final seq = numOf(line['seq']);
    final focus = seq == _focus;
    final selected = _selected.contains(seq);
    final theme = Theme.of(context);
    final colors = theme.colorScheme;
    return Container(
      key: focus ? _targetKey : ValueKey(seq),
      margin: const EdgeInsets.only(top: 6),
      padding: const EdgeInsets.fromLTRB(8, 8, 4, 8),
      decoration: BoxDecoration(
        borderRadius: BorderRadius.circular(13),
        color: focus || selected
            ? colors.primary.withValues(alpha: .12)
            : colors.surface.withValues(alpha: .72),
      ),
      child: Row(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Avatar(line['sender'], size: 26),
          const SizedBox(width: 8),
          Expanded(
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.stretch,
              children: [
                Wrap(
                  alignment: WrapAlignment.spaceBetween,
                  spacing: 6,
                  runSpacing: 2,
                  crossAxisAlignment: WrapCrossAlignment.center,
                  children: [
                    Text(
                      displayName(line['sender']),
                      maxLines: 1,
                      overflow: TextOverflow.ellipsis,
                      style: theme.textTheme.labelLarge?.copyWith(
                        fontWeight: FontWeight.w700,
                      ),
                    ),
                    Text(
                      ago(line['created_at']),
                      style: theme.textTheme.labelSmall?.copyWith(
                        color: colors.onSurfaceVariant,
                      ),
                    ),
                  ],
                ),
                const SizedBox(height: 3),
                Text(
                  str(line['body'], '分享了这篇帖子'),
                  maxLines: _expanded ? null : 3,
                  overflow: _expanded ? null : TextOverflow.ellipsis,
                  style: theme.textTheme.bodyMedium?.copyWith(height: 1.55),
                ),
              ],
            ),
          ),
          if (_canSelect(line))
            Tooltip(
              message: '选入回答',
              child: Checkbox(
                shape: const CircleBorder(),
                semanticLabel: '选入回答',
                value: selected,
                onChanged:
                    _review || _busy || (!selected && _selected.length >= 10)
                    ? null
                    : (value) => setState(() {
                        if (value == true) {
                          _selected.add(seq);
                        } else {
                          _selected.remove(seq);
                        }
                      }),
              ),
            ),
        ],
      ),
    );
  }

  Future<void> _openChat() async {
    if (!await hub.requireLogin(context) || !mounted) return;
    await hub.openChat(context, questionId: post.qid);
    if (mounted) await _load();
  }

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final ordered = _ordered;
    final visible = _expanded || ordered.length <= 3
        ? ordered
        : ordered.sublist(ordered.length - 3);
    final count = numOf(_topic['count']);
    final colors = theme.colorScheme;
    return Container(
      margin: const EdgeInsets.only(top: 12),
      padding: const EdgeInsets.all(12),
      decoration: BoxDecoration(
        borderRadius: BorderRadius.circular(18),
        color: colors.primaryContainer,
      ),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          InkWell(
            onTap: _openChat,
            borderRadius: BorderRadius.circular(12),
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.stretch,
              children: [
                Wrap(
                  alignment: WrapAlignment.spaceBetween,
                  crossAxisAlignment: WrapCrossAlignment.center,
                  spacing: 6,
                  runSpacing: 4,
                  children: [
                    Row(
                      mainAxisSize: MainAxisSize.min,
                      children: [
                        Icon(
                          Icons.forum_rounded,
                          size: 19,
                          color: colors.primary,
                        ),
                        const SizedBox(width: 7),
                        Flexible(
                          child: Text(
                            '相关聊天',
                            style: theme.textTheme.titleSmall?.copyWith(
                              fontWeight: FontWeight.w700,
                            ),
                          ),
                        ),
                      ],
                    ),
                    Row(
                      mainAxisSize: MainAxisSize.min,
                      children: [
                        Flexible(
                          child: Text(
                            hub.signedIn ? '继续聊聊' : '登录后查看',
                            style: theme.textTheme.labelMedium?.copyWith(
                              fontWeight: FontWeight.w600,
                              color: colors.primary,
                            ),
                          ),
                        ),
                        Icon(
                          Icons.chevron_right_rounded,
                          size: 18,
                          color: colors.primary,
                        ),
                      ],
                    ),
                  ],
                ),
                if (!_eligible || _topic.isNotEmpty)
                  Padding(
                    padding: const EdgeInsets.only(top: 6, bottom: 2),
                    child: Text(
                      _eligible
                          ? '$count 条 · ${numOf(_topic['speakers'])} 人参与 · 成员可见'
                          : '仅已激活的社区成员可见',
                      style: theme.textTheme.bodySmall?.copyWith(
                        color: colors.onSurfaceVariant,
                      ),
                    ),
                  ),
              ],
            ),
          ),
          if (_eligible && _failed)
            _Retry('相关聊天加载失败', _load)
          else if (_eligible && _topic.isNotEmpty) ...[
            if (_expanded &&
                _focus > 0 &&
                !_messages.containsKey(_focus) &&
                _pinned == null)
              KeyedSubtree(key: _targetKey, child: const _Hint('目标聊天已撤回或不可见')),
            if (_expanded && _pinned != null) _line(_pinned!),
            if (_expanded && _more && ordered.isNotEmpty)
              TextButton(
                onPressed: _busy ? null : () => _load(older: true),
                child: const Text('加载更早的消息'),
              ),
            for (final seq in visible) _line(_messages[seq]!),
            Wrap(
              alignment: WrapAlignment.spaceBetween,
              children: [
                if (count > 3 || ordered.isNotEmpty)
                  TextButton(
                    onPressed: () {
                      setState(() => _expanded = !_expanded);
                      _schedule();
                    },
                    child: Text(_expanded ? '收起聊天' : '展开聊天（$count）'),
                  ),
                if (_selected.isNotEmpty && !_review)
                  TextButton.icon(
                    icon: const Icon(Icons.auto_awesome_outlined, size: 18),
                    label: const Text('小衡整理'),
                    onPressed: _busy
                        ? null
                        : () async {
                            final ok = await _load();
                            if (!context.mounted ||
                                !mounted ||
                                !ok ||
                                !_eligible ||
                                _selected.isEmpty)
                              return;
                            final parts = (_selected.toList()..sort()).map(
                              (seq) =>
                                  str((_messages[seq] ?? _pinned)?['body']),
                            );
                            await hub.assistant(
                              context,
                              title: '整理所选讨论',
                              text: parts.join('\n\n'),
                            );
                          },
                  ),
                if (_selected.isNotEmpty && !_review)
                  FilledButton(
                    style: FilledButton.styleFrom(shape: const StadiumBorder()),
                    onPressed: _busy ? null : _beginReview,
                    child: Text('整理为回答（${_selected.length}）'),
                  ),
              ],
            ),
            if (_review) ...[
              Padding(
                key: _reviewKey,
                padding: const EdgeInsets.symmetric(vertical: 12),
                child: const Text('回答将公开。请用自己的话总结，删除隐私内容，引用他人前请先征得同意。'),
              ),
              TextField(
                controller: _summary,
                minLines: 3,
                maxLines: 7,
                decoration: InputDecoration(
                  labelText: '审阅并改写',
                  filled: true,
                  fillColor: colors.surface,
                  border: OutlineInputBorder(
                    borderRadius: BorderRadius.circular(14),
                    borderSide: BorderSide.none,
                  ),
                ),
              ),
              const _Hint('将附上讨论链接，加入草稿不会直接发布。'),
              Wrap(
                spacing: 8,
                children: [
                  TextButton(
                    onPressed: _busy ? null : () => setState(_clearReview),
                    child: const Text('取消整理'),
                  ),
                  FilledButton(
                    onPressed: _busy ? null : _confirm,
                    child: const Text('确认，加入回答草稿'),
                  ),
                ],
              ),
            ],
          ],
          if (_busy) const LinearProgressIndicator(),
        ],
      ),
    );
  }
}
