import 'dart:async';

import 'package:flutter/foundation.dart' show listEquals;
import 'package:material_ui/material_ui.dart';

import 'core.dart';

class FeedScroll extends InheritedWidget {
  const FeedScroll({super.key, required this.pulse, required super.child});
  final ValueNotifier<int> pulse;
  @override
  bool updateShouldNotify(FeedScroll old) => old.pulse != pulse;
}

class HomePage extends StatelessWidget {
  const HomePage({required this.hub, super.key});

  final Hub hub;

  @override
  Widget build(BuildContext context) => ListenableBuilder(
    listenable: hub,
    builder: (_, _) =>
        _Home(key: ValueKey((hub, hub.userId, hub.signedIn)), hub: hub),
  );
}

class SearchPage extends StatelessWidget {
  const SearchPage({
    required this.hub,
    this.query = '',
    this.tag = '',
    super.key,
  });

  final Hub hub;
  final String query;
  final String tag;

  @override
  Widget build(BuildContext context) => ListenableBuilder(
    listenable: hub,
    builder: (_, _) => _Search(
      key: ValueKey((hub, hub.userId, hub.signedIn, query, tag)),
      hub: hub,
      initialQuery: query.trim(),
      initialTag: tag.trim(),
    ),
  );
}

enum _Order {
  active('综合'),
  recommended('推荐'),
  following('关注'),
  help('求助'),
  newest('最新发布'),
  recent('最近活跃'),
  hot('热门'),
  score('高赞'),
  featured('精选'),
  unanswered('待回答');

  const _Order(this.label);
  final String label;

  bool get canTag =>
      this != following && this != featured && this != recommended;
}

const _kinds = {
  'discussion': '讨论',
  'help': '求助',
  'tutorial': '教程',
  'resource': '资源',
  'project': '项目',
  'poll': '投票',
};

const _sorts = {
  'relevance': '相关度',
  'newest': '最新发布',
  'active': '最近活跃',
  'score': '高赞',
};
const _scopes = {
  'all': '全部',
  'title': '仅标题',
  'post': '帖子',
  'answer': '回答',
  'solved': '已解决',
};
const _periods = {
  0: '不限时间',
  7: '近 7 天',
  30: '近 30 天',
  90: '近 90 天',
  365: '近一年',
};

typedef _Filters = ({String sort, String scope, int days, String author});
const _defaults = (sort: 'relevance', scope: 'all', days: 0, author: '');

String _slug(Json tag) => str(tag['slug_name']).trim();
String _tagName(Json tag) => str(tag['display_name'], _slug(tag));
String? _id(dynamic raw) {
  final id = str(raw);
  return validId(id) ? id : null;
}

bool _public(Json post) =>
    (!post.containsKey('show') || numOf(post['show']) == 1) &&
    !const {
      '10',
      '11',
      'deleted',
      'pending',
      'hidden',
    }.contains(str(post['status']));

// The creator feed flattens the author onto the event. Search wraps the
// question/answer in `object`; the normal stream already contains questions.
class _Entry {
  const _Entry(this.id, this.answerId, this.data, this.author);

  final String id;
  final String? answerId;
  final Json data;
  final Json author;
  String get username =>
      author['username'] is String ? (author['username'] as String).trim() : '';

  static _Entry? parse(
    Json row, {
    required bool following,
    required bool search,
  }) {
    final post = search ? obj(row['object']) : row;
    final answer = search && row['object_type'] == 'answer';
    final id = answer
        ? _id(post['question_id'])
        : _id(post['id']) ?? _id(post['question_id']);
    final answerId = answer ? _id(post['id']) : _id(post['answer_id']);
    if (id == null || (answer && answerId == null) || !_public(post)) {
      return null;
    }
    final author = following
        ? post
        : obj(
            post['user_info'] ??
                (post['operation_type'] == 'asked' ? post['operator'] : null),
          );
    return _Entry(id, answerId, post, author);
  }
}

// Only public candidates are requested. Interests and reading history never
// form part of a request. Keep ties in server order, including official pins.
Map<String, int> _affinity(Hub hub) {
  final scores = <String, int>{};
  for (final post in hub.history.where(_public).take(20)) {
    final tags = post['tags'];
    if (tags is! List) continue;
    for (final tag in tags) {
      final slug = tag is String ? tag.trim() : _slug(obj(tag));
      if (slug.isNotEmpty) scores[slug] = (scores[slug] ?? 0) + 1;
    }
  }
  for (final tag in hub.interests) {
    if (tag.isNotEmpty) scores[tag] = 100 + (scores[tag] ?? 0);
  }
  return scores;
}

List<_Entry> _rank(List<_Entry> entries, Map<String, int> weights) {
  if (weights.isEmpty) return entries;
  final scores = [
    for (final entry in entries)
      if (numOf(entry.data['pin']) == 2)
        1000000
      else
        rows(entry.data['tags'])
            .fold<int>(0, (n, t) => n + (weights[_slug(t)] ?? 0)),
  ];
  final order = List.generate(entries.length, (i) => i)
    ..sort((a, b) {
      final byScore = scores[b].compareTo(scores[a]);
      return byScore != 0 ? byScore : a.compareTo(b);
    });
  return [for (final index in order) entries[index]];
}

Future<List<Json>> _popularTags(Hub hub) async => rows(
  await hub.api.get('/tags/page', {
    'page': 1,
    'page_size': 48,
    'query_cond': 'popular',
  }),
).where((tag) => _slug(tag).isNotEmpty).toList();

Future<void> _chat(BuildContext context, Hub hub, [String? questionId]) async {
  if (!hub.signedIn && !await hub.requireLogin(context)) return;
  if (!context.mounted || !hub.signedIn) return;
  await hub.openChat(context, questionId: questionId);
}

// A new key disposes the old list and its scroll position on a filter change.
// Navigating to a post instead leaves the exact loaded list in place.
class _Results extends StatefulWidget {
  _Results({
    required this.hub,
    required this.onTag,
    this.order = _Order.active,
    this.tag = '',
    this.query = '',
    this.filters = _defaults,
    this.homeFilters,
    this.refreshTags,
  }) : super(key: ValueKey((order, tag, query, filters)));

  final Hub hub;
  final _Order order;
  final String tag;
  final String query;
  final _Filters filters;
  final ValueChanged<String> onTag;
  // A tag-only search also reads the question stream, but is not the home feed.
  final Widget? homeFilters;
  final VoidCallback? refreshTags;

  bool get search => query.isNotEmpty;
  bool get following => order == _Order.following;

  @override
  State<_Results> createState() => _ResultsState();
}

class _ResultsState extends State<_Results> {
  final _scroll = ScrollController(keepScrollOffset: false);
  ValueNotifier<int>? _pulse;
  void _backToTop() {
    if (mounted && _scroll.hasClients) {
      _scroll.animateTo(
        0,
        duration: const Duration(milliseconds: 300),
        curve: Curves.easeOut,
      );
    }
  }

  @override
  void didChangeDependencies() {
    super.didChangeDependencies();
    _pulse?.removeListener(_backToTop);
    _pulse = context.dependOnInheritedWidgetOfExactType<FeedScroll>()?.pulse;
    _pulse?.addListener(_backToTop);
  }

  final _entries = <_Entry>[];
  final _ranked = <_Entry>[];
  List<String> _scoredFor = const [];
  final _seen = <(String, String?)>{};
  final _chats = <String, int>{};
  // Re-ranking after an interest change can interleave later pages. Keep
  // the strip tied to the same first-page records, in current display order.
  final _firstBatch = <_Entry>{};
  int _next = 1;
  int _total = 0;
  int _generation = 0;
  bool _more = true;
  bool _busy = false;
  bool _failed = false;

  @override
  void initState() {
    super.initState();
    _scroll.addListener(_nearEnd);
    _load();
  }

  @override
  void dispose() {
    _pulse?.removeListener(_backToTop);
    _scroll.dispose();
    super.dispose();
  }

  @override
  void didUpdateWidget(_Results oldWidget) {
    super.didUpdateWidget(oldWidget);
    // An explicit preference change reorders existing public results locally.
    // An ordinary post visit must not move the reader's scroll position.
    if (widget.order == _Order.recommended &&
        !listEquals(_scoredFor, widget.hub.interests)) {
      _scoredFor = List.of(widget.hub.interests);
      _ranked
        ..clear()
        ..addAll(_rank(_entries, _affinity(widget.hub)));
    }
  }

  void _nearEnd() {
    if (_scroll.position.extentAfter < 260 && _more && !_failed && !_busy) {
      _load();
    }
  }

  Future<dynamic> _fetch(int page, int size) {
    final api = widget.hub.api;
    if (widget.following) {
      return api.get('/metar/creators/feed', {'page': page});
    }
    if (widget.search) {
      final f = widget.filters;
      return api.get('/search', {
        'q': widget.query,
        'page': page,
        'size': size,
        'order': f.sort,
        if (f.scope != 'all') 'scope': f.scope,
        if (f.days != 0) 'days': f.days,
        if (f.author.isNotEmpty) 'author': f.author,
        if (widget.tag.isNotEmpty) 'tag': widget.tag,
      });
    }
    final order = widget.order;
    return api.get('/question/page', {
      'page': page,
      'page_size': size,
      'order': switch (order) {
        _Order.recommended => 'active',
        _Order.help => 'newest',
        _Order.featured => 'score',
        _ => order.name,
      },
      if (order == _Order.featured)
        'tag': 'feeds'
      else if (widget.tag.isNotEmpty)
        'tag': widget.tag,
      if (order == _Order.help) ...{'metar_kind': 'help', 'unsolved': '1'},
    });
  }

  Future<void> _load({bool refresh = false}) async {
    if (!refresh && (_busy || !_more)) return;
    if (refresh) {
      _generation++;
      widget.refreshTags?.call();
    }
    final generation = _generation;
    final page = refresh ? 1 : _next;
    // Match the web stream: first 50, then page 6 onwards at 10 per page.
    // Creator pagination has its own fixed page size and a `more` flag.
    final size = widget.search
        ? 30
        : widget.following
        ? 20
        : page == 1
        ? 50
        : 10;
    setState(() {
      _busy = true;
      _failed = false;
    });
    try {
      final data = obj(await _fetch(page, size));
      if (!mounted || generation != _generation) return;
      final total = int.tryParse(str(data['count']));
      final raw = data[widget.following ? 'items' : 'list'];
      if (raw is! List ||
          (widget.following
              ? data['more'] is! bool
              : total == null || total < 0)) {
        throw const FormatException();
      }
      final batch = <_Entry>[];
      final keys = <(String, String?)>{};
      for (final row in rows(raw)) {
        final entry = _Entry.parse(
          row,
          following: widget.following,
          search: widget.search,
        );
        if (entry == null) continue;
        final key = (entry.id, entry.answerId);
        if ((refresh || !_seen.contains(key)) && keys.add(key)) {
          batch.add(entry);
        }
      }
      setState(() {
        if (refresh) {
          _entries.clear();
          _ranked.clear();
          _seen.clear();
          _chats.clear();
        }
        if (page == 1 && widget.homeFilters != null) {
          _firstBatch
            ..clear()
            ..addAll(batch);
        }
        _entries.addAll(batch);
        if (widget.order == _Order.recommended) {
          _scoredFor = List.of(widget.hub.interests);
          _ranked.addAll(_rank(batch, _affinity(widget.hub)));
        }
        _seen.addAll(keys);
        _total = total ?? 0;
        _more = widget.following
            ? data['more'] == true
            : raw.isNotEmpty && page * size < _total;
        _next = !widget.search && !widget.following && page == 1 ? 6 : page + 1;
        _busy = false;
      });
      // Send IDs in server order; do not disclose the local ranking.
      if (!widget.search && widget.hub.signedIn && batch.isNotEmpty) {
        unawaited(_loadChats(batch, generation));
      }
    } catch (error) {
      if (!mounted || generation != _generation) return;
      final preserve = refresh && _entries.isNotEmpty;
      setState(() {
        _busy = false;
        _failed = !preserve;
      });
      if (preserve) showFailure(context, error);
    }
  }

  Future<void> _loadChats(List<_Entry> entries, int generation) async {
    final hub = widget.hub;
    final user = hub.user;
    if (numOf(user?['mail_status']) != 1 ||
        const {'inactive', 'suspended', 'deleted'}.contains(user?['status'])) {
      return;
    }
    final owner = hub.userId;
    final ids = entries
        .map((e) => e.id)
        .where(RegExp(r'^[a-zA-Z0-9]{1,19}$').hasMatch)
        .toSet();
    if (ids.isEmpty) return;
    try {
      final counts = obj(
        await hub.api.get('/metar/chat/topics', {'ids': ids.join(',')}),
      );
      if (!mounted ||
          _generation != generation ||
          !hub.signedIn ||
          hub.userId != owner) {
        return;
      }
      setState(() {
        for (final id in ids) {
          _chats[id] = numOf(counts[id]);
        }
      });
    } catch (_) {
      // Chat is members-only and optional. Never fail the public list with it.
    }
  }

  Widget _tail(BuildContext context) {
    if (_failed && _entries.isEmpty) {
      return Padding(
        padding: const EdgeInsets.only(top: 56),
        child: FailureView(retry: () => _load()),
      );
    }
    if (_busy) {
      return Padding(
        padding: EdgeInsets.symmetric(vertical: _entries.isEmpty ? 72 : 20),
        child: const Center(child: CircularProgressIndicator.adaptive()),
      );
    }
    if (_more || _failed) {
      return Center(
        child: TextButton(
          onPressed: () => _load(),
          child: Text(_failed ? '重试加载' : '加载更多'),
        ),
      );
    }
    if (_entries.isEmpty) {
      return _Placeholder(
        icon: widget.search ? Icons.search_off_rounded : Icons.forum_outlined,
        message: widget.search
            ? '没有找到相关内容，试试其他关键词或移除筛选。'
            : widget.following
            ? '还没有关注动态，关注作者或专栏后再来看看。'
            : widget.order == _Order.help
            ? '目前没有待解决的求助。'
            : '这里还没有帖子。',
      );
    }
    return Padding(
      padding: const EdgeInsets.symmetric(vertical: 20),
      child: Center(
        child: Text('已全部加载', style: Theme.of(context).textTheme.bodySmall),
      ),
    );
  }

  @override
  Widget build(BuildContext context) {
    final summary = widget.search && _entries.isNotEmpty;
    final filters = widget.homeFilters;
    final inset = filters != null || summary ? 1 : 0;
    final entries = widget.order == _Order.recommended ? _ranked : _entries;
    return RefreshIndicator(
      onRefresh: () => _load(refresh: true),
      child: ListView.builder(
        controller: _scroll,
        keyboardDismissBehavior: ScrollViewKeyboardDismissBehavior.onDrag,
        physics: const AlwaysScrollableScrollPhysics(),
        itemCount: _entries.length + inset + 1,
        itemBuilder: (context, i) {
          if (i == 0 && filters != null) {
            return Column(
              crossAxisAlignment: CrossAxisAlignment.stretch,
              children: [
                filters,
                if (!widget.hub.compact && _firstBatch.isNotEmpty)
                  _AuthorStrip(
                    hub: widget.hub,
                    entries: entries
                        .where(_firstBatch.contains)
                        .take(_firstBatch.length),
                  ),
              ],
            );
          }
          if (i == 0 && summary) {
            return Padding(
              padding: const EdgeInsets.fromLTRB(18, 10, 18, 2),
              child: Text(
                '找到 $_total 条结果',
                style: Theme.of(context).textTheme.labelMedium,
              ),
            );
          }
          if (i - inset == _entries.length) return _tail(context);
          final entry = entries[i - inset];
          return _Story(
            hub: widget.hub,
            entry: entry,
            following: widget.following,
            query: widget.query,
            onTag: widget.onTag,
            chatCount: _chats[entry.id],
          );
        },
      ),
    );
  }
}

extension _FeedColors on BuildContext {
  ColorScheme get palette => Theme.of(this).colorScheme;
  Color get accent => palette.primary;
}

class _AuthorStrip extends StatelessWidget {
  const _AuthorStrip({required this.hub, required this.entries});

  final Hub hub;
  final Iterable<_Entry> entries;

  @override
  Widget build(BuildContext context) {
    // Use the profile handle, not a display name or the last editor. Only
    // authors of already visible posts belong here; this is not presence.
    final seen = <String>{};
    final authors = entries
        .where(
          (e) => e.username.isNotEmpty && seen.add(e.username.toLowerCase()),
        )
        .take(10)
        .toList();
    if (authors.isEmpty) return const SizedBox.shrink();
    final colors = context.palette;
    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        SingleChildScrollView(
          key: const ValueKey('feed-authors'),
          scrollDirection: Axis.horizontal,
          padding: const EdgeInsets.fromLTRB(10, 7, 10, 12),
          child: Row(
            children: [
              for (final entry in authors)
                InkWell(
                  onTap: () => hub.openProfile(context, entry.username),
                  borderRadius: BorderRadius.circular(14),
                  child: SizedBox(
                    width: 62,
                    child: Column(
                      children: [
                        DecoratedBox(
                          decoration: BoxDecoration(
                            shape: BoxShape.circle,
                            border: Border.all(
                              color: colors.primary,
                              width: 1.8,
                            ),
                          ),
                          child: Padding(
                            padding: const EdgeInsets.all(4),
                            child: ExcludeSemantics(
                              child: Avatar(entry.author, size: 40),
                            ),
                          ),
                        ),
                        const SizedBox(height: 4),
                        Text(
                          displayName(entry.author),
                          maxLines: 1,
                          overflow: TextOverflow.ellipsis,
                          style: Theme.of(context).textTheme.labelSmall
                              ?.copyWith(
                                fontSize: 11.5,
                                color: colors.onSurface,
                                fontWeight: FontWeight.w500,
                              ),
                        ),
                      ],
                    ),
                  ),
                ),
            ],
          ),
        ),
        Divider(
          height: 1,
          indent: 16,
          endIndent: 16,
          color: colors.outlineVariant,
        ),
      ],
    );
  }
}

class _Home extends StatefulWidget {
  const _Home({required this.hub, super.key});
  final Hub hub;

  @override
  State<_Home> createState() => _HomeState();
}

class _HomeState extends State<_Home> {
  _Order _order = _Order.active;
  String _tag = '';
  List<Json> _popular = [];
  List<Json> _followed = [];
  int _generation = 0;
  bool _tagsFailed = false;
  bool _loadingTags = true;

  Hub get hub => widget.hub;

  @override
  void initState() {
    super.initState();
    _refreshTags();
  }

  void _refreshTags() {
    final generation = ++_generation;
    _tagsFailed = false;
    _loadingTags = true;
    unawaited(_readTags(generation, false));
    if (hub.signedIn) unawaited(_readTags(generation, true));
  }

  Future<void> _readTags(int generation, bool following) async {
    try {
      final result = following
          ? rows(await hub.api.get('/tags/following'))
          : await _popularTags(hub);
      if (!mounted || generation != _generation) return;
      setState(() {
        if (following) {
          _followed = result;
        } else {
          _popular = result;
          _loadingTags = false;
        }
      });
    } catch (_) {
      if (!mounted || generation != _generation) return;
      setState(() {
        _tagsFailed = true;
        if (!following) _loadingTags = false;
      });
    }
  }

  Map<String, String> get _tags => {
    for (final tag in _followed)
      if (_slug(tag).isNotEmpty) _slug(tag): _tagName(tag),
    for (final tag in hub.interests)
      if (tag.isNotEmpty) tag: tag,
    for (final tag in _popular) _slug(tag): _tagName(tag),
  };

  Future<void> _editInterests() async {
    final selected = hub.interests.toSet();
    final tags = _tags;
    final result = await showModalBottomSheet<List<String>>(
      context: context,
      isScrollControlled: true,
      useSafeArea: true,
      showDragHandle: true,
      builder: (context) => StatefulBuilder(
        builder: (context, update) {
          return FractionallySizedBox(
            heightFactor: .72,
            child: SafeArea(
              child: Padding(
                padding: const EdgeInsets.fromLTRB(20, 0, 20, 12),
                child: Column(
                  crossAxisAlignment: CrossAxisAlignment.stretch,
                  children: [
                    Text(
                      '感兴趣的标签',
                      style: Theme.of(context).textTheme.titleLarge,
                    ),
                    const SizedBox(height: 6),
                    const Text('仅用于本机推荐，不会改变你在社区的关注。'),
                    const SizedBox(height: 12),
                    Expanded(
                      child: SingleChildScrollView(
                        child: Wrap(
                          spacing: 8,
                          children: [
                            for (final tag in tags.entries)
                              FilterChip(
                                label: Text(
                                  tag.value,
                                  overflow: TextOverflow.ellipsis,
                                ),
                                selected: selected.contains(tag.key),
                                onSelected: (on) => update(() {
                                  if (on) {
                                    selected.add(tag.key);
                                  } else {
                                    selected.remove(tag.key);
                                  }
                                }),
                              ),
                          ],
                        ),
                      ),
                    ),
                    FilledButton(
                      onPressed: () =>
                          Navigator.pop(context, selected.toList()),
                      child: const Text('保存兴趣'),
                    ),
                  ],
                ),
              ),
            ),
          );
        },
      ),
    );
    if (result == null || !mounted) return;
    try {
      await hub.setInterests(result);
    } catch (error) {
      if (mounted) showFailure(context, error);
    }
  }

  Widget _rail() {
    final tags = _tags;
    if (_order == _Order.recommended) {
      return Padding(
        padding: const EdgeInsets.only(left: 16, right: 6),
        child: Row(
          children: [
            Icon(Icons.auto_awesome_outlined, size: 16, color: context.accent),
            const SizedBox(width: 6),
            Expanded(
              child: Text(
                _affinity(hub).isEmpty ? '先看综合，选兴趣后优先推荐' : '按兴趣和最近阅读在本机排序',
                style: Theme.of(context).textTheme.bodySmall,
              ),
            ),
            if (tags.isNotEmpty)
              TextButton(onPressed: _editInterests, child: const Text('选兴趣'))
            else if (_tagsFailed)
              TextButton(
                onPressed: () => setState(_refreshTags),
                child: const Text('重试标签'),
              ),
          ],
        ),
      );
    }
    if (!_order.canTag) {
      return Padding(
        padding: const EdgeInsets.symmetric(horizontal: 18, vertical: 12),
        child: Text(
          _order == _Order.following ? '关注的作者和专栏 · 最新帖子与回答' : '精选标签 · 按赞数排序',
          style: Theme.of(context).textTheme.bodySmall,
        ),
      );
    }
    final followed = _followed.map(_slug).toSet();
    final choices = {'', if (_tag.isNotEmpty) _tag, ...tags.keys};
    return SingleChildScrollView(
      key: ValueKey(_tag),
      scrollDirection: Axis.horizontal,
      padding: const EdgeInsets.symmetric(horizontal: 8),
      child: Row(
        children: [
          for (final tag in choices)
            Semantics(
              button: true,
              selected: tag == _tag,
              child: InkWell(
                onTap: () => setState(() => _tag = tag == _tag ? '' : tag),
                borderRadius: BorderRadius.circular(12),
                child: Padding(
                  padding: const EdgeInsets.symmetric(
                    horizontal: 8,
                    vertical: 10,
                  ),
                  child: Row(
                    children: [
                      Icon(
                        tag.isEmpty
                            ? Icons.sell_outlined
                            : followed.contains(tag)
                            ? Icons.star_rounded
                            : Icons.tag_rounded,
                        size: 15,
                        color: tag == _tag || followed.contains(tag)
                            ? context.accent
                            : context.palette.onSurfaceVariant,
                      ),
                      const SizedBox(width: 3),
                      ConstrainedBox(
                        constraints: const BoxConstraints(maxWidth: 148),
                        child: Text(
                          tag.isEmpty ? '全部标签' : tags[tag] ?? tag,
                          maxLines: 1,
                          overflow: TextOverflow.ellipsis,
                          style: Theme.of(context).textTheme.labelMedium
                              ?.copyWith(
                                color: tag == _tag
                                    ? context.accent
                                    : context.palette.onSurfaceVariant,
                                fontWeight: tag == _tag
                                    ? FontWeight.w700
                                    : FontWeight.w500,
                              ),
                        ),
                      ),
                    ],
                  ),
                ),
              ),
            ),
          if (_loadingTags && tags.isEmpty)
            const SizedBox.square(
              dimension: 16,
              child: CircularProgressIndicator(strokeWidth: 2),
            ),
          if (_tagsFailed)
            TextButton(
              onPressed: () => setState(_refreshTags),
              child: const Text('重试标签'),
            ),
        ],
      ),
    );
  }

  Future<void> _toggleDensity() async {
    try {
      await hub.setCompact(!hub.compact);
    } catch (error) {
      if (mounted) showFailure(context, error);
    }
  }

  @override
  Widget build(BuildContext context) {
    final wide =
        MediaQuery.sizeOf(context).width >= 500 &&
        MediaQuery.textScalerOf(context).scale(14) < 18;
    final showPulse =
        MediaQuery.sizeOf(context).width >= 375 &&
        MediaQuery.textScalerOf(context).scale(14) < 18;
    final tag = _order.canTag ? _tag : '';
    final colors = context.palette;
    return DefaultTabController(
      length: _Order.values.length,
      child: Scaffold(
        backgroundColor: colors.surface,
        appBar: AppBar(
          automaticallyImplyLeading: false,
          centerTitle: false,
          titleSpacing: MediaQuery.sizeOf(context).width < 360 ? 7 : 14,
          title: Row(
            mainAxisSize: MainAxisSize.min,
            children: [
              ClipRRect(
                borderRadius: BorderRadius.circular(5),
                // Use the full original mark without the launcher's safe margin.
                child: Transform.scale(
                  scale: 1024 / 728,
                  child: Image.asset(
                    'assets/brand.png',
                    width: 30,
                    height: 30,
                    excludeFromSemantics: true,
                  ),
                ),
              ),
              const SizedBox(width: 6),
              Flexible(
                child: FittedBox(
                  fit: BoxFit.scaleDown,
                  child: Text(
                    'metar',
                    textScaler: TextScaler.noScaling,
                    style: Theme.of(context).textTheme.titleLarge?.copyWith(
                      fontSize: 27,
                      height: 1,
                      fontWeight: FontWeight.w900,
                      letterSpacing: -1.1,
                      color: colors.onSurface,
                    ),
                  ),
                ),
              ),
            ],
          ),
          actions: [
            Padding(
              padding: const EdgeInsets.symmetric(vertical: 5),
              child: TextButton.icon(
                onPressed: () => hub.openPulse(context),
                style: TextButton.styleFrom(
                  foregroundColor: colors.primary,
                  backgroundColor: colors.primaryContainer,
                  minimumSize: const Size(48, 36),
                  padding: const EdgeInsets.symmetric(horizontal: 9),
                  shape: const StadiumBorder(),
                ),
                icon: const Icon(Icons.bolt_rounded, size: 18),
                label: ConstrainedBox(
                  constraints: const BoxConstraints(maxWidth: 80),
                  child: FittedBox(
                    fit: BoxFit.scaleDown,
                    child: Text(
                      showPulse ? '签到 · Pulse' : '签到',
                      semanticsLabel: '签到与 Pulse 权益',
                      textScaler: MediaQuery.textScalerOf(context)
                          .clamp(maxScaleFactor: 1.25),
                      style: const TextStyle(
                        fontWeight: FontWeight.w700,
                        fontSize: 13,
                      ),
                    ),
                  ),
                ),
              ),
            ),
            IconButton(
              tooltip: '搜索帖子和回答',
              onPressed: () => hub.openSearch(context, tag: tag),
              icon: const Icon(Icons.search_rounded),
            ),
            if (wide)
              TextButton.icon(
                icon: const Icon(Icons.forum_outlined, size: 19),
                label: const Text('公共聊天室'),
                onPressed: () => _chat(context, hub),
              )
            else
              IconButton(
                tooltip: '公共聊天室',
                icon: const Icon(Icons.forum_outlined, size: 22),
                onPressed: () => _chat(context, hub),
              ),
            if (hub.signedIn)
              IconButton(
                tooltip: '消息通知',
                onPressed: () => hub.openMessages(context, notifications: true),
                icon: Badge.count(
                  count: hub.unreadByTab.notices,
                  maxCount: 99,
                  isLabelVisible: hub.unreadByTab.notices > 0,
                  child: const Icon(Icons.notifications_none_rounded),
                ),
              ),
            const SizedBox(width: 6),
          ],
          bottom: PreferredSize(
            preferredSize: const Size.fromHeight(48),
            child: Row(
              children: [
                Expanded(
                  child: TabBar(
                    isScrollable: true,
                    tabAlignment: TabAlignment.start,
                    labelColor: colors.onSurface,
                    unselectedLabelColor: colors.onSurfaceVariant,
                    indicatorSize: TabBarIndicatorSize.label,
                    indicator: UnderlineTabIndicator(
                      borderSide: BorderSide(color: colors.primary, width: 4),
                      borderRadius: BorderRadius.circular(4),
                      insets: const EdgeInsets.fromLTRB(5, 0, 5, 4),
                    ),
                    padding: const EdgeInsets.symmetric(horizontal: 5),
                    labelPadding: const EdgeInsets.symmetric(horizontal: 11),
                    labelStyle: const TextStyle(
                      fontSize: 16,
                      fontWeight: FontWeight.w800,
                    ),
                    unselectedLabelStyle: const TextStyle(
                      fontSize: 15,
                      fontWeight: FontWeight.w500,
                    ),
                    dividerColor: Colors.transparent,
                    onTap: (index) =>
                        setState(() => _order = _Order.values[index]),
                    tabs: [
                      for (final order in _Order.values) Tab(text: order.label),
                    ],
                  ),
                ),
                IconButton(
                  tooltip: hub.compact ? '切换到丰富模式' : '切换到紧凑模式',
                  onPressed: _toggleDensity,
                  icon: Icon(
                    hub.compact
                        ? Icons.view_agenda_outlined
                        : Icons.view_headline_rounded,
                    size: 21,
                    color: colors.onSurfaceVariant,
                  ),
                ),
                const SizedBox(width: 4),
              ],
            ),
          ),
        ),
        body: SafeArea(
          top: false,
          child: _order == _Order.following && !hub.signedIn
              ? Column(
                  children: [
                    _rail(),
                    Expanded(
                      child: Center(
                        child: SingleChildScrollView(
                          child: _Placeholder(
                            icon: Icons.people_outline_rounded,
                            message: '登录后查看关注动态',
                            action: FilledButton(
                              onPressed: () => hub.requireLogin(context),
                              child: const Text('去登录'),
                            ),
                          ),
                        ),
                      ),
                    ),
                  ],
                )
              : _Results(
                  hub: hub,
                  order: _order,
                  tag: tag,
                  homeFilters: _rail(),
                  onTag: (slug) {
                    if (_order.canTag) {
                      setState(() => _tag = slug);
                    } else {
                      hub.openSearch(context, tag: slug);
                    }
                  },
                  refreshTags: _refreshTags,
                ),
        ),
      ),
    );
  }
}

final _upload = RegExp(
  r'^/uploads/post/[a-z0-9_-]{1,128}\.(?:png|jpe?g|webp|gif|avif)$',
  caseSensitive: false,
);

class _Story extends StatelessWidget {
  const _Story({
    required this.hub,
    required this.entry,
    required this.following,
    required this.query,
    required this.onTag,
    required this.chatCount,
  });

  final Hub hub;
  final _Entry entry;
  final bool following;
  final String query;
  final ValueChanged<String> onTag;
  final int? chatCount;

  Widget _headline(
    BuildContext context,
    String text,
    TextStyle style,
    int lines,
  ) {
    if (query.isEmpty) {
      return Text(
        text,
        maxLines: lines,
        overflow: TextOverflow.ellipsis,
        style: style,
      );
    }
    final pattern = RegExp(
      query.split(RegExp(r'\s+')).map(RegExp.escape).join('|'),
      caseSensitive: false,
    );
    final spans = <TextSpan>[];
    text.splitMapJoin(
      pattern,
      onMatch: (m) {
        spans.add(
          TextSpan(
            text: m[0],
            style: TextStyle(
              color: context.palette.onPrimaryContainer,
              backgroundColor: context.palette.primaryContainer,
              fontWeight: FontWeight.bold,
            ),
          ),
        );
        return '';
      },
      onNonMatch: (s) {
        spans.add(TextSpan(text: s));
        return '';
      },
    );
    return Text.rich(
      TextSpan(children: spans),
      style: style,
      maxLines: lines,
      overflow: TextOverflow.ellipsis,
    );
  }

  @override
  Widget build(BuildContext context) {
    final post = entry.data;
    final compact = hub.compact;
    final search = query.isNotEmpty;
    final tags = rows(post['tags']).where((t) => _slug(t).isNotEmpty);
    final comments = obj(post['comments']);
    final comment = numOf(comments['count']) > 0
        ? str(comments['text']).trim()
        : '';
    final accepted =
        post['accepted'] == true ||
        RegExp(r'^[1-9]\d*$').hasMatch(str(post['accepted_answer_id']));
    final label = following
        ? (entry.answerId == null ? '发布了帖子' : '回答了问题')
        : search
        ? (entry.answerId == null ? '帖子' : '回答')
        : tags.any((t) => _slug(t) == 'announcement')
        ? '公告'
        : _kinds[post['metar_kind']];
    final excerpt = str(post[search ? 'excerpt' : 'description']).trim();
    final cover = !compact && _upload.hasMatch(str(post['metar_thumbnail']))
        ? imageUrl(post['metar_thumbnail'])
        : null;
    final theme = Theme.of(context).textTheme;
    final muted = context.palette.onSurfaceVariant;
    void open() => hub.openPost(context, entry.id, answerId: entry.answerId);
    void openComment() => hub.openPost(
      context,
      entry.id,
      answerId: _id(comments['answer_id']),
      commentId: _id(comments['comment_id']),
    );
    final meta = _StoryMeta(
      entry: entry,
      hub: hub,
      time: ago(following ? post['created'] : post['created_at']),
      label: label,
    );
    final title = _headline(
      context,
      str(post['title'], '社区帖子'),
      theme.titleMedium!.copyWith(
        color: context.palette.onSurface,
        fontWeight: FontWeight.w700,
        fontSize: compact ? 16 : 18,
        letterSpacing: -.25,
        height: 1.38,
      ),
      compact ? 2 : 3,
    );
    return Material(
      color: context.palette.surface,
      child: InkWell(
        onTap: open,
        child: Padding(
          padding: EdgeInsets.fromLTRB(16, compact ? 10 : 16, 16, 0),
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.stretch,
            children: [
              if (compact) ...[
                title,
                const SizedBox(height: 5),
                meta,
              ] else ...[
                meta,
                const SizedBox(height: 10),
                title,
                if (excerpt.isNotEmpty) ...[
                  const SizedBox(height: 5),
                  _headline(
                    context,
                    excerpt,
                    theme.bodyMedium!.copyWith(color: muted, height: 1.6),
                    2,
                  ),
                ],
              ],
              if (tags.isNotEmpty ||
                  accepted ||
                  numOf(post['pin']) == 2 ||
                  post['contains_ai_generated'] == true)
                Padding(
                  padding: const EdgeInsets.only(top: 4),
                  child: DefaultTextStyle(
                    style: theme.labelMedium!.copyWith(color: context.accent),
                    child: Wrap(
                      spacing: 10,
                      crossAxisAlignment: WrapCrossAlignment.center,
                      children: [
                        if (numOf(post['pin']) == 2)
                          const Text(
                            '置顶',
                            style: TextStyle(fontWeight: FontWeight.bold),
                          ),
                        if (accepted)
                          Text(
                            label == '求助' ? '已解决' : '已采纳',
                            style: const TextStyle(fontWeight: FontWeight.bold),
                          ),
                        if (post['contains_ai_generated'] == true)
                          Text('含 AI 生成内容', style: TextStyle(color: muted)),
                        for (final tag in tags.take(compact ? 1 : 3))
                          InkWell(
                            onTap: () => onTag(_slug(tag)),
                            child: Padding(
                              padding: const EdgeInsets.symmetric(vertical: 6),
                              child: Text(
                                '# ${_tagName(tag)}',
                                maxLines: 1,
                                overflow: TextOverflow.ellipsis,
                              ),
                            ),
                          ),
                      ],
                    ),
                  ),
                ),
              if (cover != null) _Cover(cover),
              if (!compact && comment.isNotEmpty)
                Padding(
                  padding: const EdgeInsets.only(top: 10),
                  child: Material(
                    color: context.palette.surfaceContainerLow,
                    borderRadius: BorderRadius.circular(10),
                    child: InkWell(
                      borderRadius: BorderRadius.circular(10),
                      onTap: openComment,
                      child: Padding(
                        padding: const EdgeInsets.symmetric(
                          horizontal: 11,
                          vertical: 8,
                        ),
                        child: Text.rich(
                          TextSpan(
                            children: [
                              TextSpan(
                                text: '${str(comments['name'], '最新评论')}：',
                                style: TextStyle(
                                  color: context.accent,
                                  fontWeight: FontWeight.w700,
                                ),
                              ),
                              TextSpan(text: comment),
                            ],
                          ),
                          style: theme.bodySmall?.copyWith(
                            fontSize: 13,
                            color: muted,
                            height: 1.5,
                          ),
                          maxLines: 2,
                          overflow: TextOverflow.ellipsis,
                        ),
                      ),
                    ),
                  ),
                ),
              if (!search)
                Wrap(
                  spacing: 12,
                  alignment: WrapAlignment.spaceBetween,
                  children: [
                    if (!following) ...[
                      _Stat(
                        icon: Icons.reply_rounded,
                        text: post.containsKey('answer_count')
                            ? '${numOf(post['answer_count'])} 回答'
                            : '回答',
                        onTap: open,
                      ),
                      _Stat(
                        icon: Icons.mode_comment_outlined,
                        text: comments.containsKey('count')
                            ? '${numOf(comments['count'])} 评论'
                            : '评论',
                        onTap: openComment,
                      ),
                    ],
                    _Stat(
                      icon: Icons.forum_outlined,
                      text: (chatCount ?? 0) > 0 ? '聊聊 $chatCount' : '聊聊',
                      onTap: () => _chat(context, hub, entry.id),
                      color: context.accent,
                    ),
                  ],
                )
              else
                const SizedBox(height: 14),
              Divider(
                height: 1,
                color: context.palette.outlineVariant.withValues(alpha: .62),
              ),
            ],
          ),
        ),
      ),
    );
  }
}

class _StoryMeta extends StatelessWidget {
  const _StoryMeta({
    required this.entry,
    required this.hub,
    required this.time,
    required this.label,
  });

  final _Entry entry;
  final Hub hub;
  final String time;
  final String? label;

  @override
  Widget build(BuildContext context) {
    final colors = context.palette;
    final text = Theme.of(context).textTheme;
    final compact = hub.compact;
    final author = entry.author;
    final username = entry.username;
    return Row(
      children: [
        Expanded(
          child: Wrap(
            spacing: 9,
            crossAxisAlignment: WrapCrossAlignment.center,
            children: [
              InkWell(
                onTap: username.isEmpty
                    ? null
                    : () => hub.openProfile(context, username),
                borderRadius: BorderRadius.circular(10),
                child: Row(
                  mainAxisSize: MainAxisSize.min,
                  children: [
                    if (author.isNotEmpty) ...[
                      Avatar(author, size: compact ? 22 : 34),
                      const SizedBox(width: 8),
                    ],
                    Flexible(
                      child: Text(
                        author.isEmpty ? '作者未知' : displayName(author),
                        maxLines: 1,
                        overflow: TextOverflow.ellipsis,
                        style: text.labelLarge?.copyWith(
                          color: compact
                              ? colors.onSurfaceVariant
                              : colors.onSurface,
                          fontSize: compact ? 12 : 14,
                          fontWeight: compact
                              ? FontWeight.w500
                              : FontWeight.w700,
                        ),
                      ),
                    ),
                  ],
                ),
              ),
              if (time.isNotEmpty)
                Text(
                  time,
                  maxLines: 1,
                  overflow: TextOverflow.ellipsis,
                  style: text.bodySmall?.copyWith(
                    color: colors.onSurfaceVariant,
                  ),
                ),
            ],
          ),
        ),
        if (label != null) ...[
          const SizedBox(width: 8),
          Container(
            constraints: const BoxConstraints(maxWidth: 128),
            padding: EdgeInsets.symmetric(
              horizontal: 10,
              vertical: compact ? 2 : 4,
            ),
            decoration: BoxDecoration(
              color: colors.primaryContainer,
              borderRadius: BorderRadius.circular(24),
            ),
            child: Text(
              label!,
              style: text.labelMedium?.copyWith(
                color: colors.onPrimaryContainer,
                fontWeight: FontWeight.w600,
              ),
              maxLines: 1,
              overflow: TextOverflow.ellipsis,
            ),
          ),
        ],
      ],
    );
  }
}

class _Cover extends StatelessWidget {
  const _Cover(this.url);
  final String url;

  @override
  Widget build(BuildContext context) => LayoutBuilder(
    builder: (context, bounds) {
      final pixels = (bounds.maxWidth * MediaQuery.devicePixelRatioOf(context))
          .ceil();
      return Image(
        // Bound very tall screenshots as well as landscape photos.
        image: ResizeImage(
          NetworkImage(url),
          width: pixels.clamp(1, 1440),
          height: 1440,
          policy: ResizeImagePolicy.fit,
        ),
        fit: BoxFit.cover,
        excludeFromSemantics: true,
        // Reserve the frame while loading, but collapse it on a broken upload.
        frameBuilder: (context, image, _, _) => Padding(
          padding: const EdgeInsets.only(top: 10),
          child: ClipRRect(
            borderRadius: BorderRadius.circular(13),
            child: AspectRatio(
              aspectRatio: 1.96,
              child: ColoredBox(
                color: context.palette.surfaceContainerLow,
                child: image,
              ),
            ),
          ),
        ),
        errorBuilder: (_, _, _) => const SizedBox.shrink(),
      );
    },
  );
}

class _Stat extends StatelessWidget {
  const _Stat({
    required this.icon,
    required this.text,
    required this.onTap,
    this.color,
  });
  final IconData icon;
  final String text;
  final VoidCallback onTap;
  final Color? color;

  @override
  Widget build(BuildContext context) {
    final ink = color ?? context.palette.onSurfaceVariant;
    return InkWell(
      onTap: onTap,
      borderRadius: BorderRadius.circular(8),
      child: Padding(
        padding: const EdgeInsets.symmetric(horizontal: 2, vertical: 12),
        child: Row(
          mainAxisSize: MainAxisSize.min,
          children: [
            Icon(icon, size: 18, color: ink),
            const SizedBox(width: 5),
            Flexible(
              child: Text(
                text,
                style: Theme.of(context).textTheme.labelMedium?.copyWith(
                  color: ink,
                  fontSize: 13,
                  fontWeight: color == null ? FontWeight.w500 : FontWeight.w700,
                ),
              ),
            ),
          ],
        ),
      ),
    );
  }
}

class _Placeholder extends StatelessWidget {
  const _Placeholder({required this.icon, required this.message, this.action});
  final IconData icon;
  final String message;
  final Widget? action;

  @override
  Widget build(BuildContext context) => Center(
    child: Padding(
      padding: const EdgeInsets.symmetric(vertical: 44, horizontal: 28),
      child: Column(
        mainAxisSize: MainAxisSize.min,
        children: [
          Icon(icon, size: 38, color: context.accent),
          const SizedBox(height: 14),
          Text(
            message,
            textAlign: TextAlign.center,
            style: TextStyle(color: context.palette.onSurfaceVariant),
          ),
          if (action != null) ...[const SizedBox(height: 16), action!],
        ],
      ),
    ),
  );
}

class _Search extends StatefulWidget {
  const _Search({
    required this.hub,
    required this.initialQuery,
    required this.initialTag,
    super.key,
  });
  final Hub hub;
  final String initialQuery;
  final String initialTag;

  @override
  State<_Search> createState() => _SearchState();
}

class _SearchState extends State<_Search> {
  late final _input = TextEditingController(text: widget.initialQuery);
  late String _query = widget.initialQuery;
  late String _tag = widget.initialTag;
  _Filters _filters = _defaults;
  final _recent = <String>[];
  int _revision = 0;

  @override
  void dispose() {
    _input.dispose();
    super.dispose();
  }

  void _submit(String text) {
    FocusScope.of(context).unfocus();
    setState(() {
      _query = text.trim();
      if (_input.text != _query) _input.text = _query;
      if (_query.isNotEmpty && _query.runes.length <= 60) {
        _recent.remove(_query);
        _recent.insert(0, _query);
        if (_recent.length > 8) _recent.removeLast();
      }
      _revision++;
    });
  }

  void _selectTag(String slug) {
    _tag = slug;
    _submit(_input.text);
  }

  Future<void> _editFilters() async {
    FocusScope.of(context).unfocus();
    final result = await showModalBottomSheet<(_Filters, String)>(
      context: context,
      isScrollControlled: true,
      useSafeArea: true,
      showDragHandle: true,
      builder: (_) => _FilterSheet(filters: _filters, tag: _tag),
    );
    if (result == null || !mounted) return;
    _filters = result.$1;
    _selectTag(result.$2);
  }

  Widget _body() {
    if (_query.runes.length > 60 || _tag.runes.length > 64) {
      return const SingleChildScrollView(
        child: _Placeholder(
          icon: Icons.text_fields_rounded,
          message: '关键词最多 60 个字符，标签最多 64 个字符。',
        ),
      );
    }
    if (_query.isEmpty && _filters != _defaults) {
      return const SingleChildScrollView(
        child: _Placeholder(
          icon: Icons.manage_search_rounded,
          message: '输入关键词即可应用筛选条件。',
        ),
      );
    }
    if (_query.isEmpty && _tag.isEmpty) {
      return _ExploreTags(
        hub: widget.hub,
        recent: _recent,
        onQuery: _submit,
        onClear: () => setState(_recent.clear),
        onTag: _selectTag,
      );
    }
    // Answer requires a keyword for full-text search. A bare tag is a real
    // question stream, not an invented wildcard or a search for the slug.
    return KeyedSubtree(
      key: ValueKey(_revision),
      child: _Results(
        hub: widget.hub,
        query: _query,
        filters: _filters,
        tag: _tag,
        onTag: _selectTag,
      ),
    );
  }

  @override
  Widget build(BuildContext context) {
    final f = _filters;
    final condensed = [
      if (f.scope != 'all') _scopes[f.scope],
      if (f.sort != 'relevance') _sorts[f.sort],
      if (f.days != 0) _periods[f.days],
      if (f.author.isNotEmpty) '@${f.author}',
    ];
    return Scaffold(
      appBar: AppBar(
        titleSpacing: 6,
        centerTitle: false,
        title: TextField(
          controller: _input,
          autofocus: _query.isEmpty && _tag.isEmpty,
          textInputAction: TextInputAction.search,
          onSubmitted: _submit,
          decoration: InputDecoration(
            hintText: '搜索帖子和回答',
            filled: true,
            fillColor: context.palette.surfaceContainerLow,
            isDense: true,
            contentPadding: const EdgeInsets.symmetric(
              horizontal: 16,
              vertical: 10,
            ),
            border: OutlineInputBorder(
              borderRadius: BorderRadius.circular(24),
              borderSide: BorderSide.none,
            ),
            suffixIcon: ValueListenableBuilder(
              valueListenable: _input,
              builder: (context, value, _) => value.text.isEmpty
                  ? const SizedBox.shrink()
                  : IconButton(
                      tooltip: '清除关键词',
                      onPressed: () => _submit(''),
                      icon: const Icon(Icons.cancel_outlined, size: 19),
                    ),
            ),
          ),
        ),
        actions: [
          TextButton(
            onPressed: () => _submit(_input.text),
            child: const Text('搜索'),
          ),
        ],
      ),
      body: SafeArea(
        top: false,
        child: Column(
          children: [
            Row(
              children: [
                const SizedBox(width: 8),
                TextButton.icon(
                  onPressed: _editFilters,
                  icon: const Icon(Icons.tune_rounded, size: 19),
                  label: const Text('筛选'),
                ),
                Expanded(
                  child: SingleChildScrollView(
                    scrollDirection: Axis.horizontal,
                    child: Row(
                      children: [
                        if (_tag.isNotEmpty)
                          InputChip(
                            label: Text('# $_tag'),
                            onDeleted: () => _selectTag(''),
                            deleteButtonTooltipMessage: '移除标签筛选',
                          ),
                        if (condensed.isNotEmpty)
                          Padding(
                            padding: const EdgeInsets.symmetric(horizontal: 6),
                            child: InputChip(
                              label: Text(condensed.join(' · ')),
                              onPressed: _editFilters,
                              deleteButtonTooltipMessage: '清除筛选',
                              onDeleted: () {
                                _filters = _defaults;
                                _submit(_input.text);
                              },
                            ),
                          ),
                        if (_tag.isEmpty && condensed.isEmpty)
                          Text(
                            '全部内容 · 相关度',
                            style: Theme.of(context).textTheme.bodySmall
                                ?.copyWith(
                                  color: context.palette.onSurfaceVariant,
                                ),
                          ),
                      ],
                    ),
                  ),
                ),
              ],
            ),
            const Divider(height: 1),
            Expanded(child: _body()),
          ],
        ),
      ),
    );
  }
}

class _ExploreTags extends StatefulWidget {
  const _ExploreTags({
    required this.hub,
    required this.recent,
    required this.onQuery,
    required this.onClear,
    required this.onTag,
  });
  final Hub hub;
  final List<String> recent;
  final ValueChanged<String> onQuery;
  final VoidCallback onClear;
  final ValueChanged<String> onTag;

  @override
  State<_ExploreTags> createState() => _ExploreTagsState();
}

class _ExploreTagsState extends State<_ExploreTags> {
  late Future<List<Json>> _tags = _popularTags(widget.hub);

  @override
  Widget build(BuildContext context) {
    final style = Theme.of(context).textTheme.titleMedium
        ?.copyWith(fontWeight: FontWeight.bold);
    return ListView(
      padding: const EdgeInsets.all(18),
      keyboardDismissBehavior: ScrollViewKeyboardDismissBehavior.onDrag,
      children: [
        if (widget.recent.isNotEmpty) ...[
          Row(
            children: [
              Expanded(child: Text('本次搜索', style: style)),
              TextButton(onPressed: widget.onClear, child: const Text('清除')),
            ],
          ),
          Wrap(
            spacing: 8,
            children: [
              for (final text in widget.recent)
                ActionChip(
                  label: Text(text, overflow: TextOverflow.ellipsis),
                  onPressed: () => widget.onQuery(text),
                ),
            ],
          ),
          const SizedBox(height: 18),
        ],
        Text('热门标签', style: style),
        const SizedBox(height: 10),
        FutureBuilder<List<Json>>(
          future: _tags,
          builder: (context, snapshot) {
            if (snapshot.connectionState != ConnectionState.done)
              return const LinearProgressIndicator();
            if (snapshot.hasError) {
              return FailureView(
                message: '标签加载失败',
                retry: () => setState(() => _tags = _popularTags(widget.hub)),
              );
            }
            if (snapshot.data!.isEmpty) return const Text('暂无热门标签，输入关键词搜索社区。');
            return Wrap(
              spacing: 8,
              runSpacing: 4,
              children: [
                for (final tag in snapshot.data!)
                  ActionChip(
                    label: Text(
                      '# ${_tagName(tag)}',
                      overflow: TextOverflow.ellipsis,
                    ),
                    onPressed: () => widget.onTag(_slug(tag)),
                  ),
              ],
            );
          },
        ),
      ],
    );
  }
}

class _FilterSheet extends StatefulWidget {
  const _FilterSheet({required this.filters, required this.tag});
  final _Filters filters;
  final String tag;

  @override
  State<_FilterSheet> createState() => _FilterSheetState();
}

class _FilterSheetState extends State<_FilterSheet> {
  late final _author = TextEditingController(text: widget.filters.author);
  late final _tag = TextEditingController(text: widget.tag);
  late String _sort = widget.filters.sort;
  late String _scope = widget.filters.scope;
  late int _days = widget.filters.days;
  String? _error;

  @override
  void dispose() {
    _author.dispose();
    _tag.dispose();
    super.dispose();
  }

  void _apply() {
    final author = _author.text.trim().replaceFirst(RegExp(r'^@'), '').trim();
    final tag = _tag.text.trim().replaceFirst(RegExp(r'^#'), '').trim();
    if (author.runes.length > 50 || tag.runes.length > 64) {
      setState(() => _error = '用户名最多 50 个字符，标签最多 64 个字符。');
      return;
    }
    Navigator.pop(context, (
      (sort: _sort, scope: _scope, days: _days, author: author),
      tag,
    ));
  }

  void _reset() => setState(() {
    _author.clear();
    _tag.clear();
    _sort = _defaults.sort;
    _scope = _defaults.scope;
    _days = _defaults.days;
    _error = null;
  });

  Widget _options<T>(
    String title,
    Map<T, String> choices,
    T selected,
    ValueChanged<T> onSelect,
  ) {
    return Padding(
      padding: const EdgeInsets.only(bottom: 12),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Text(title, style: Theme.of(context).textTheme.titleSmall),
          Wrap(
            spacing: 8,
            children: [
              for (final entry in choices.entries)
                ChoiceChip(
                  label: Text(entry.value),
                  selected: selected == entry.key,
                  showCheckmark: false,
                  onSelected: (_) => setState(() => onSelect(entry.key)),
                ),
            ],
          ),
        ],
      ),
    );
  }

  @override
  Widget build(BuildContext context) => SafeArea(
    child: SingleChildScrollView(
      padding: EdgeInsets.fromLTRB(
        20,
        0,
        20,
        MediaQuery.viewInsetsOf(context).bottom + 16,
      ),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          Row(
            children: [
              Expanded(
                child: Text(
                  '排序与筛选',
                  style: Theme.of(context).textTheme.titleLarge,
                ),
              ),
              TextButton(onPressed: _reset, child: const Text('重置')),
            ],
          ),
          _options('范围', _scopes, _scope, (value) => _scope = value),
          _options('排序', _sorts, _sort, (value) => _sort = value),
          _options('时间', _periods, _days, (value) => _days = value),
          TextField(
            controller: _author,
            textInputAction: TextInputAction.next,
            decoration: const InputDecoration(
              labelText: '作者用户名',
              prefixText: '@ ',
            ),
          ),
          TextField(
            controller: _tag,
            textInputAction: TextInputAction.done,
            onSubmitted: (_) => _apply(),
            decoration: const InputDecoration(
              labelText: '标签短名',
              prefixText: '# ',
            ),
          ),
          if (_error != null)
            Text(_error!, style: TextStyle(color: context.palette.error)),
          const SizedBox(height: 18),
          FilledButton(onPressed: _apply, child: const Text('应用筛选')),
        ],
      ),
    ),
  );
}
