import 'dart:convert';

import 'package:material_ui/material_ui.dart';

import 'connect.dart';
import 'core.dart';

// Nested routes can outlive the tab that opened them (notably during login).
// Never reuse an authenticated list, relationship or pending write across users.
Future<void> openDiscovery(BuildContext context, Hub hub, Widget page) =>
    Navigator.of(context).push<void>(
      MaterialPageRoute(
        builder: (_) => _Session(hub: hub, child: page),
      ),
    );

class _Session extends StatelessWidget {
  const _Session({required this.hub, required this.child});
  final Hub hub;
  final Widget child;

  @override
  Widget build(BuildContext context) => ListenableBuilder(
    listenable: hub,
    builder: (_, child) => KeyedSubtree(
      key: ValueKey((
        hub.userId,
        hub.signedIn,
        hub.user?['username'],
        _inactive(hub),
      )),
      child: child!,
    ),
    child: child,
  );
}

class DiscoverPage extends StatelessWidget {
  const DiscoverPage({required this.hub, super.key});
  final Hub hub;

  @override
  Widget build(BuildContext context) => _Session(
    hub: hub,
    child: Scaffold(
      appBar: AppBar(
        title: Text(
          '发现',
          style: Theme.of(context).textTheme.headlineSmall
              ?.copyWith(fontWeight: FontWeight.w800),
        ),
        actions: [
          IconButton.filledTonal(
            tooltip: '搜索社区',
            style: IconButton.styleFrom(
              backgroundColor: Theme.of(context).colorScheme.primaryContainer,
              foregroundColor: Theme.of(context).colorScheme.onPrimaryContainer,
            ),
            icon: const Icon(Icons.search_rounded),
            onPressed: () => hub.openSearch(context),
          ),
          IconButton(
            tooltip: '小衡助手',
            icon: const Icon(Icons.auto_awesome_outlined),
            onPressed: () => hub.assistant(context),
          ),
          Builder(
            builder: (context) {
              final name = str(hub.user?['username']);
              if (!hub.signedIn || name.isEmpty) return const SizedBox.shrink();
              return IconButton(
                tooltip: '我的创作',
                icon: Avatar(hub.user, size: 28),
                onPressed: () => hub.openProfile(context, name),
              );
            },
          ),
        ],
      ),
      body: SafeArea(top: false, child: _Marketplace(hub: hub, home: true)),
    ),
  );
}

class _Shortcuts extends StatelessWidget {
  const _Shortcuts(this.hub);
  final Hub hub;

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final c = theme.colorScheme;
    final large = [
      (Icons.auto_stories_rounded, '知识库', _Reading(hub)),
      (Icons.history_edu_rounded, '作者专栏', _Columns(hub)),
    ];
    final small = [
      (Icons.tag_rounded, '类别与标签', _Directory(hub)),
      (Icons.event_available_rounded, '近期活动', _Events(hub)),
      (Icons.bar_chart_rounded, '排行榜', _Rankings(hub)),
      (Icons.widgets_rounded, '工具箱', _Tools(hub)),
    ];
    return LayoutBuilder(
      builder: (context, box) {
        final scale = MediaQuery.textScalerOf(context);
        // Keep both main entries side by side while four characters still fit.
        final pairWidth = 128 + scale.scale(14) * 8;
        final wide = box.maxWidth >= pairWidth;
        final showArrow = !wide || box.maxWidth >= pairWidth + 28;
        final columns = box.maxWidth >= scale.scale(12) * 22 ? 4 : 2;
        return Wrap(
          runSpacing: 8,
          spacing: 8,
          children: [
            for (final (icon, label, page) in large)
              SizedBox(
                width: wide ? (box.maxWidth - 8) / 2 : box.maxWidth,
                child: Material(
                  color: c.primaryContainer,
                  borderRadius: BorderRadius.circular(18),
                  clipBehavior: Clip.antiAlias,
                  child: InkWell(
                    onTap: () => openDiscovery(context, hub, page),
                    child: Padding(
                      padding: const EdgeInsets.symmetric(
                        horizontal: 12,
                        vertical: 16,
                      ),
                      child: Row(
                        children: [
                          Icon(icon, size: 23, color: c.primary),
                          const SizedBox(width: 8),
                          Expanded(
                            child: Text(
                              label,
                              style: theme.textTheme.titleSmall?.copyWith(
                                fontWeight: FontWeight.w700,
                              ),
                            ),
                          ),
                          if (showArrow)
                            Icon(
                              Icons.north_east_rounded,
                              size: 14,
                              color: c.primary,
                            ),
                        ],
                      ),
                    ),
                  ),
                ),
              ),
            for (final (icon, label, page) in small)
              SizedBox(
                width: (box.maxWidth + 8) / columns - 8,
                child: InkWell(
                  borderRadius: BorderRadius.circular(12),
                  onTap: () => openDiscovery(context, hub, page),
                  child: Padding(
                    padding: const EdgeInsets.symmetric(vertical: 9),
                    child: Flex(
                      direction: columns == 4 ? Axis.vertical : Axis.horizontal,
                      mainAxisAlignment: MainAxisAlignment.center,
                      mainAxisSize: MainAxisSize.min,
                      spacing: 6,
                      children: [
                        Icon(icon, color: c.primary, size: 23),
                        Flexible(
                          child: Text(
                            label,
                            textAlign: TextAlign.center,
                            style: theme.textTheme.labelMedium?.copyWith(
                              fontWeight: FontWeight.w600,
                            ),
                          ),
                        ),
                      ],
                    ),
                  ),
                ),
              ),
          ],
        );
      },
    );
  }
}

class DiscoveryChoices extends StatelessWidget {
  const DiscoveryChoices(this.labels, this.current, this.choose, {super.key});
  final Map<String, String> labels;
  final String current;
  final ValueChanged<String> choose;

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final c = theme.colorScheme;
    return SingleChildScrollView(
      scrollDirection: Axis.horizontal,
      child: Row(
        spacing: 10,
        children: [
          for (final label in labels.entries)
            Semantics(
              selected: label.key == current,
              button: true,
              child: Material(
                type: MaterialType.transparency,
                child: InkWell(
                  borderRadius: BorderRadius.circular(12),
                  onTap: () {
                    if (label.key != current) choose(label.key);
                  },
                  child: Container(
                    constraints: const BoxConstraints(
                      minHeight: 48,
                      minWidth: 48,
                    ),
                    padding: const EdgeInsets.fromLTRB(5, 9, 5, 5),
                    child: Column(
                      mainAxisAlignment: MainAxisAlignment.center,
                      children: [
                        Text(
                          label.value,
                          style: theme.textTheme.titleMedium?.copyWith(
                            fontWeight: label.key == current
                                ? FontWeight.w800
                                : FontWeight.w500,
                            color: label.key == current
                                ? c.onSurface
                                : c.onSurfaceVariant,
                          ),
                        ),
                        const SizedBox(height: 5),
                        Transform.rotate(
                          angle: -.08,
                          child: AnimatedContainer(
                            duration: const Duration(milliseconds: 150),
                            width: label.key == current ? 22 : 0,
                            height: 4,
                            decoration: BoxDecoration(
                              color: c.primary,
                              borderRadius: BorderRadius.circular(4),
                            ),
                          ),
                        ),
                      ],
                    ),
                  ),
                ),
              ),
            ),
        ],
      ),
    );
  }
}

// A shared reading/menu row. Titles can wrap independently of the trailing action.
class CommunityRow extends StatelessWidget {
  const CommunityRow({
    required this.title,
    required this.onTap,
    this.hint,
    this.icon,
    this.maxLines,
    this.leading,
    this.trailing,
    this.selected = false,
    super.key,
  });
  final String title;
  final String? hint;
  final IconData? icon;
  final int? maxLines;
  final Widget? leading, trailing;
  final VoidCallback? onTap;
  final bool selected;

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final c = theme.colorScheme;
    return Material(
      color: selected ? c.primaryContainer : c.surface,
      child: InkWell(
        onTap: onTap,
        child: Padding(
          padding: const EdgeInsets.symmetric(horizontal: 14, vertical: 13),
          child: Row(
            children: [
              if (leading != null)
                leading!
              else if (icon != null)
                Container(
                  width: 36,
                  height: 36,
                  decoration: BoxDecoration(
                    color: c.primaryContainer.withValues(alpha: .6),
                    borderRadius: BorderRadius.circular(13),
                  ),
                  child: Icon(icon, size: 20, color: c.primary),
                ),
              if (leading != null || icon != null) const SizedBox(width: 12),
              Expanded(
                child: Column(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  children: [
                    Text(
                      title,
                      maxLines: maxLines,
                      overflow: maxLines != null ? TextOverflow.ellipsis : null,
                      style: theme.textTheme.titleMedium?.copyWith(
                        fontSize: 15,
                        fontWeight: FontWeight.w600,
                        height: 1.4,
                      ),
                    ),
                    if (hint != null && hint!.isNotEmpty) ...[
                      const SizedBox(height: 4),
                      Text(
                        hint!,
                        maxLines: maxLines,
                        overflow: maxLines != null
                            ? TextOverflow.ellipsis
                            : null,
                        style: theme.textTheme.bodySmall?.copyWith(
                          color: c.onSurfaceVariant,
                          height: 1.5,
                        ),
                      ),
                    ],
                  ],
                ),
              ),
              if (trailing != null || onTap != null) ...[
                const SizedBox(width: 6),
                trailing ??
                    Icon(
                      Icons.chevron_right_rounded,
                      color: c.outline,
                      size: 20,
                    ),
              ],
            ],
          ),
        ),
      ),
    );
  }
}

class _Busy extends StatelessWidget {
  const _Busy();
  @override
  Widget build(BuildContext context) => const Padding(
    padding: EdgeInsets.symmetric(vertical: 24),
    child: Center(
      child: SizedBox.square(
        dimension: 23,
        child: CircularProgressIndicator(strokeWidth: 2.4),
      ),
    ),
  );
}

// A separately retryable projection. Keep optional reads (relationship, etc.)
// outside the public page's critical path. Key each block by its query.
class DiscoveryBlock extends StatefulWidget {
  const DiscoveryBlock({
    required this.load,
    required this.content,
    this.inline = false,
    super.key,
  });
  final Future<dynamic> Function() load;
  final Widget Function(Json, VoidCallback) content;
  final bool inline;

  @override
  State<DiscoveryBlock> createState() => _DiscoveryBlockState();
}

class _DiscoveryBlockState extends State<DiscoveryBlock> {
  late Future<Json> _result = _read();
  Future<Json> _read() async {
    final data = obj(await widget.load());
    if (data.isEmpty) throw const FormatException();
    return data;
  }

  void _reload() => setState(() {
    _result = _read();
  });

  @override
  Widget build(BuildContext context) => FutureBuilder<Json>(
    key: ObjectKey(_result),
    future: _result,
    builder: (_, snapshot) {
      if (snapshot.connectionState != ConnectionState.done)
        return const _Busy();
      if (snapshot.hasError) {
        if (widget.inline) {
          return TextButton.icon(
            onPressed: _reload,
            icon: const Icon(Icons.refresh),
            label: const Text('状态读取失败，重试'),
          );
        }
        final error = snapshot.error;
        return FailureView(
          retry: _reload,
          message: error is ApiFailure && error.status == 404
              ? '内容不存在或已不可见'
              : '暂时无法加载',
        );
      }
      return widget.content(snapshot.requireData, _reload);
    },
  );
}

// Answer pages use list/count, marketplace uses items/count, and the other
// plugin projections provide items/more. Never turn a bad payload into zero.
class DiscoveryFeed extends StatefulWidget {
  const DiscoveryFeed({
    required this.fetch,
    required this.item,
    required this.empty,
    this.header,
    this.identity,
    super.key,
  });
  final Future<dynamic> Function(int page) fetch;
  final Widget Function(Json row, int index, VoidCallback refresh) item;
  final String empty;
  final Widget? header;
  final Object Function(Json)? identity;

  @override
  State<DiscoveryFeed> createState() => _DiscoveryFeedState();
}

class _DiscoveryFeedState extends State<DiscoveryFeed> {
  final _items = <Json>[];
  final _seen = <Object>{};
  int _page = 0, _received = 0, _generation = 0;
  bool _more = false, _busy = false;
  int? _failedPage;

  @override
  void initState() {
    super.initState();
    _refresh();
  }

  Future<void> _refresh() => _load(reset: true);
  // A command can change membership or registration. Do not leave a stale
  // action enabled while its authoritative read-back is pending or failed.
  void _invalidate() {
    if (!mounted) return;
    _items.clear();
    _refresh();
  }

  Future<void> _load({bool reset = false}) async {
    if (!mounted || (_busy && !reset)) return;
    final generation = ++_generation;
    final page = reset ? 1 : _page + 1;
    setState(() {
      _busy = true;
      _failedPage = null;
    });
    try {
      final raw = await widget.fetch(page);
      if (!mounted || generation != _generation) return;
      final data = obj(raw);
      final list = raw is List ? raw : data['items'] ?? data['list'];
      final count = int.tryParse(str(data['count']));
      if (list is! List ||
          (raw is! List &&
              data['more'] is! bool &&
              (count == null || count < 0))) {
        throw const FormatException();
      }
      final batch = rows(list);
      if (batch.length != list.length) throw const FormatException();
      if (reset) {
        _items.clear();
        _seen.clear();
        _received = 0;
      }
      _received += batch.length;
      _page = page;
      final identity = widget.identity;
      for (final row in batch) {
        if (identity == null || _seen.add(identity(row))) _items.add(row);
      }
      _more =
          batch.isNotEmpty &&
          (data['more'] == true || (count != null && _received < count));
    } catch (error) {
      if (!mounted || generation != _generation) return;
      _failedPage = page;
      if (error is ApiFailure && const {401, 403, 404}.contains(error.status)) {
        _items.clear();
        _seen.clear();
        _page = _received = 0;
        _failedPage = 1;
      }
    } finally {
      if (mounted && generation == _generation) setState(() => _busy = false);
    }
  }

  @override
  Widget build(BuildContext context) => RefreshIndicator(
    onRefresh: _refresh,
    child: ListView.builder(
      padding: const EdgeInsets.fromLTRB(16, 8, 16, 28),
      physics: const AlwaysScrollableScrollPhysics(),
      itemCount: _items.length + 2,
      itemBuilder: (_, i) {
        if (i == 0) return widget.header ?? const SizedBox.shrink();
        if (i <= _items.length)
          return widget.item(_items[i - 1], i - 1, _invalidate);
        if (_busy) return const _Busy();
        if (_failedPage != null) {
          return FailureView(
            message: _items.isEmpty
                ? '暂时无法加载'
                : _failedPage == 1
                ? '刷新失败，仍显示上次内容'
                : '加载下一页失败',
            retry: _failedPage == 1 ? _refresh : _load,
          );
        }
        if (_items.isEmpty) {
          return Padding(
            padding: const EdgeInsets.symmetric(vertical: 44),
            child: Text(widget.empty, textAlign: TextAlign.center),
          );
        }
        if (_more)
          return TextButton(onPressed: _load, child: const Text('加载更多'));
        return const SizedBox.shrink();
      },
    ),
  );
}

// One outstanding command per control. A timeout is not a rejection: only
// replay the original key and payload, never issue the opposite operation.
class _Actions extends StatefulWidget {
  const _Actions(this.hub, this.path, this.refresh, this.controls);
  final Hub hub;
  final String path;
  final VoidCallback refresh;
  final Widget Function(ValueChanged<Json>? send) controls;

  @override
  State<_Actions> createState() => _ActionsState();
}

class _ActionsState extends State<_Actions> with AutomaticKeepAliveClientMixin {
  late final String _actor = widget.hub.userId;
  bool _busy = false;
  (String, Json)? _pending;
  @override
  bool get wantKeepAlive => _pending != null;

  Future<void> _send(Json body) async {
    if (!mounted ||
        _busy ||
        !widget.hub.signedIn ||
        widget.hub.userId != _actor)
      return;
    setState(() => _busy = true);
    final (key, command) = _pending ??= (requestId(), body);
    updateKeepAlive();
    var refresh = false;
    try {
      final receipt = obj(
        await widget.hub.api.post(widget.path, command, key: key),
      );
      if (!mounted || widget.hub.userId != _actor) return;
      final confirmed = switch (widget.path) {
        '/metar/creators/command' => receipt['ok'] == true,
        '/metar/events/command' => receipt['id'] == obj(command['event'])['id'],
        '/metar/marketplace/command' => receipt['following'] is bool,
        _ => false,
      };
      if (!confirmed) throw const FormatException();
      _pending = null;
      refresh = true;
    } catch (error) {
      if (!mounted || widget.hub.userId != _actor) return;
      if (error is ApiFailure &&
          error.status >= 400 &&
          error.status < 500 &&
          error.status != 408) {
        _pending = null;
        showFailure(context, error);
        refresh = const {401, 403, 404, 409}.contains(error.status);
      }
    } finally {
      if (mounted) {
        setState(() => _busy = false);
        updateKeepAlive();
      }
    }
    if (mounted && refresh) widget.refresh();
  }

  @override
  Widget build(BuildContext context) {
    super.build(context);
    final pending = _pending;
    if (pending != null && !_busy) {
      return TextButton.icon(
        onPressed: () => _send(pending.$2),
        icon: const Icon(Icons.refresh),
        label: const Text('结果未确认，重试原操作'),
      );
    }
    return widget.controls(_busy ? null : _send);
  }
}

bool _inactive(Hub hub) {
  final user = hub.user;
  return hub.signedIn &&
      ((user?['mail_status'] != null && numOf(user?['mail_status']) != 1) ||
          !const {'normal', '1'}.contains(str(user?['status'], 'normal')));
}

class CreatorFollow extends StatelessWidget {
  const CreatorFollow({
    required this.hub,
    required this.target,
    required this.refresh,
    required this.self,
    super.key,
  });
  final Hub hub;
  final Json target;
  final VoidCallback refresh;
  final Widget self;

  @override
  Widget build(BuildContext context) {
    final column = target.containsKey('column');
    final label = column ? '关注专栏' : '关注作者';
    if (!hub.signedIn) {
      return FilledButton.tonal(
        onPressed: () => hub.requireLogin(context),
        child: Text('登录后$label'),
      );
    }
    if (_inactive(hub)) return const Text('激活账号后可关注');
    return DiscoveryBlock(
      key: ValueKey((hub.userId, target['column'], target['creator'])),
      inline: true,
      load: () async {
        final state = obj(await hub.api.get('/metar/creators/state', target));
        if (state['self'] is! bool || state['following'] is! bool)
          throw const FormatException();
        return state;
      },
      content: (state, _) {
        if (state['self'] == true) return self;
        final following = state['following'] == true;
        final op = column
            ? (following ? 'unsubscribe' : 'subscribe')
            : (following ? 'unfollow' : 'follow');
        return _Actions(
          hub,
          '/metar/creators/command',
          refresh,
          (send) => FilledButton.icon(
            style: FilledButton.styleFrom(
              backgroundColor: following
                  ? Theme.of(context).colorScheme.primaryContainer
                  : null,
              foregroundColor: following
                  ? Theme.of(context).colorScheme.onPrimaryContainer
                  : null,
              minimumSize: const Size(128, 44),
              shape: const StadiumBorder(),
            ),
            onPressed: send == null ? null : () => send({'op': op, ...target}),
            icon: Icon(following ? Icons.done : Icons.add),
            label: Text(following ? '取消关注' : label),
          ),
        );
      },
    );
  }
}

const _workTypes = {
  'tool': '编程工具',
  'visual': '原创视觉',
  'animation': '动画',
  'game': '游戏',
  'workflow': '工作流',
  'prompt': '提示词',
  'model_practice': '模型实践',
  'other': '其他',
};
const _topics = {
  'build': '开发实战',
  'art': '视觉叙事',
  'play': '互动娱乐',
  'automation': '效率自动化',
  'learning': '学习分享',
  'research': '模型实验室',
};
const _uses = {
  'productivity': '效率工具',
  'content': '内容创作',
  'development': '开发工具',
  'education': '学习教育',
  'experiment': '趣味实验',
  'other': '其他',
};
const _stages = {
  'feedback': '征集反馈',
  'building': '开发中',
  'launched': '已有作品',
  'paused': '暂停',
};
const _capabilities = {'demo': '在线演示', 'github': 'GitHub 仓库'};
const _orders = {'featured': '精选优先', 'newest': '最新发布'};
const _feedback = {'useful': '有帮助', 'suggestion': '想看教程', 'issue': '遇到问题'};

class _Marketplace extends StatefulWidget {
  const _Marketplace({required this.hub, this.home = false, this.topic = ''});
  final Hub hub;
  final bool home;
  final String topic;

  @override
  State<_Marketplace> createState() => _MarketplaceState();
}

class _MarketplaceState extends State<_Marketplace> {
  String _tab = 'project';
  late Map<String, String> _filters = {
    if (widget.topic.isNotEmpty) 'topic': widget.topic,
  };
  Hub get hub => widget.hub;

  void _switch(String value) {
    if (value == 'following' && !hub.signedIn) {
      hub.requireLogin(context);
      return;
    }
    setState(() {
      _tab = value;
      _filters = {if (_filters.containsKey('q')) 'q': _filters['q']!};
    });
  }

  Future<void> _filter() async {
    final values = Map.of(_filters);
    final groups = {
      'order': _orders,
      if (_tab != 'idea') ...{
        'work_type': _workTypes,
        'topic': _topics,
        'capability': _capabilities,
      },
      'use_case': _uses,
    };
    final result = await showModalBottomSheet<Map<String, String>>(
      context: context,
      useSafeArea: true,
      isScrollControlled: true,
      showDragHandle: true,
      builder: (context) => StatefulBuilder(
        builder: (context, update) {
          return SafeArea(
            child: SingleChildScrollView(
              padding: EdgeInsets.fromLTRB(
                20,
                0,
                20,
                MediaQuery.viewInsetsOf(context).bottom + 20,
              ),
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: [
                  Text('筛选集市', style: Theme.of(context).textTheme.titleLarge),
                  const SizedBox(height: 14),
                  TextFormField(
                    initialValue: values['q'],
                    maxLength: 80,
                    decoration: const InputDecoration(
                      prefixIcon: Icon(Icons.search),
                      hintText: '标题、简介或技术栈',
                    ),
                    onChanged: (text) {
                      if (text.trim().isEmpty) {
                        values.remove('q');
                      } else {
                        values['q'] = text.trim();
                      }
                    },
                  ),
                  for (final group in groups.entries) ...[
                    Text(
                      const {
                        'order': '排序',
                        'work_type': '作品类型',
                        'topic': '专题',
                        'capability': '体验方式',
                        'use_case': '用途',
                      }[group.key]!,
                      style: Theme.of(context).textTheme.titleSmall,
                    ),
                    Wrap(
                      spacing: 6,
                      children: [
                        for (final choice in group.value.entries)
                          ChoiceChip(
                            label: Text(choice.value),
                            showCheckmark: false,
                            selected: values[group.key] == choice.key,
                            onSelected: (selected) => update(() {
                              if (selected) {
                                values[group.key] = choice.key;
                              } else {
                                values.remove(group.key);
                              }
                            }),
                          ),
                      ],
                    ),
                    const SizedBox(height: 12),
                  ],
                  OverflowBar(
                    alignment: MainAxisAlignment.end,
                    children: [
                      TextButton(
                        onPressed: () =>
                            Navigator.pop(context, <String, String>{}),
                        child: const Text('重置'),
                      ),
                      FilledButton(
                        onPressed: () => Navigator.pop(context, values),
                        child: const Text('查看结果'),
                      ),
                    ],
                  ),
                ],
              ),
            ),
          );
        },
      ),
    );
    if (mounted && result != null) setState(() => _filters = result);
  }

  @override
  Widget build(BuildContext context) {
    final labels = [
      for (final field in _filters.entries)
        switch (field.key) {
          'order' => _orders[field.value],
          'topic' => _topics[field.value],
          'work_type' => _workTypes[field.value],
          'use_case' => _uses[field.value],
          'capability' => _capabilities[field.value],
          _ => field.value,
        },
    ];
    final feed = MarketWorks(
      hub: hub,
      tab: _tab,
      filters: _filters,
      header: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          if (widget.home) ...[_Shortcuts(hub), const Divider(height: 20)],
          Row(
            children: [
              Expanded(
                child: Text(
                  widget.home ? '作品集市' : '浏览集市',
                  style: Theme.of(context).textTheme.titleLarge
                      ?.copyWith(fontWeight: FontWeight.w800),
                ),
              ),
              IconButton(
                tooltip: '搜索与筛选',
                icon: Badge(
                  isLabelVisible: _filters.isNotEmpty,
                  backgroundColor: Theme.of(context).colorScheme.primary,
                  child: const Icon(Icons.tune_rounded),
                ),
                onPressed: _filter,
              ),
              Tooltip(
                message: '网页投稿',
                child: FilledButton.icon(
                  style: FilledButton.styleFrom(
                    shape: const StadiumBorder(),
                    padding: const EdgeInsets.symmetric(horizontal: 14),
                    minimumSize: const Size(0, 36),
                  ),
                  icon: const Icon(Icons.add_rounded, size: 18),
                  label: const Text('投稿'),
                  onPressed: () => hub.openWeb(
                    Uri(
                      path: '/marketplace/publish',
                      queryParameters: {
                        'kind': _tab == 'idea' ? 'idea' : 'project',
                        if (_topics.containsKey(_filters['topic']))
                          'topic': _filters['topic']!,
                      },
                    ).toString(),
                  ),
                ),
              ),
            ],
          ),
          DiscoveryChoices(
            const {'project': '作品', 'idea': '想法', 'following': '已关注'},
            _tab,
            _switch,
          ),
          if (labels.isNotEmpty)
            Row(
              children: [
                Expanded(
                  child: Text(
                    labels.join(' · '),
                    maxLines: 2,
                    overflow: TextOverflow.ellipsis,
                  ),
                ),
                TextButton(
                  onPressed: () => setState(() => _filters = {}),
                  child: const Text('清除筛选'),
                ),
              ],
            ),
          const SizedBox(height: 10),
        ],
      ),
    );
    return widget.home
        ? feed
        : Scaffold(
            appBar: AppBar(title: const Text('作品集市')),
            body: SafeArea(top: false, child: feed),
          );
  }
}

class MarketWorks extends StatelessWidget {
  const MarketWorks({
    required this.hub,
    required this.header,
    this.creator = '',
    this.tab = 'project',
    this.filters = const {},
    super.key,
  });
  final Hub hub;
  final Widget header;
  final String creator, tab;
  final Map<String, String> filters;

  @override
  Widget build(BuildContext context) {
    final following = tab == 'following';
    return DiscoveryFeed(
      key: ValueKey((creator, tab, jsonEncode(filters))),
      header: header,
      fetch: (page) =>
          hub.api.get('/metar/marketplace/${following ? 'mine' : 'items'}', {
            'page': page,
            'kind': following ? 'project' : tab,
            'order': following || creator.isNotEmpty ? 'newest' : 'featured',
            if (following) 'view': 'following',
            if (creator.isNotEmpty) 'creator': creator,
            ...filters,
          }),
      empty: creator.isNotEmpty
          ? '还没有公开的本人或团队作品'
          : following
          ? '暂无符合条件的关注作品'
          : '暂无符合条件的内容',
      identity: (row) => str(row['id']),
      item: (row, _, refresh) =>
          _MarketCard(hub, row, onReturn: following ? refresh : null),
    );
  }
}

String _workLabel(Json entry) => entry['kind'] == 'idea'
    ? _stages[entry['idea_stage']] ?? '想法'
    : _workTypes[entry['work_type']] ??
          (entry['display_mode'] == 'play' ? '游戏' : '其他');

String _marketMeta(Json entry) => [
  _topics[entry['topic']],
  _uses[entry['use_case']],
  if (str(entry['release_version']).isNotEmpty) str(entry['release_version']),
].whereType<String>().join('  ·  ');

class _MarketCard extends StatelessWidget {
  const _MarketCard(this.hub, this.item, {this.onReturn});
  final Hub hub;
  final Json item;
  final VoidCallback? onReturn;

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final c = theme.colorScheme;
    final entry = obj(item['entry']);
    final summary = str(entry['summary']);
    final meta = _marketMeta(entry);
    final cover = imageUrl(entry['cover_url']);
    return Padding(
      padding: const EdgeInsets.only(bottom: 4),
      child: Material(
        color: c.surface,
        child: InkWell(
          onTap: () async {
            await openDiscovery(
              context,
              hub,
              _WorkDetail(hub, str(item['id'])),
            );
            if (context.mounted) onReturn?.call();
          },
          child: Padding(
            padding: const EdgeInsets.only(top: 10),
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.stretch,
              children: [
                _Author(
                  hub,
                  obj(item['author']),
                  label: _workLabel(entry),
                  featured: item['featured'] == true,
                ),
                const SizedBox(height: 10),
                Text(
                  str(item['title']),
                  maxLines: 2,
                  overflow: TextOverflow.ellipsis,
                  style: theme.textTheme.titleLarge?.copyWith(
                    fontWeight: FontWeight.w800,
                    fontSize: 18,
                    height: 1.4,
                  ),
                ),
                if (cover != null) _WorkCover(hub, cover),
                if (summary.isNotEmpty) ...[
                  const SizedBox(height: 8),
                  Text(
                    summary,
                    maxLines: 3,
                    overflow: TextOverflow.ellipsis,
                    style: theme.textTheme.bodyMedium?.copyWith(
                      color: c.onSurfaceVariant,
                      height: 1.55,
                    ),
                  ),
                ],
                if (meta.isNotEmpty || item['view_count'] != null) ...[
                  const SizedBox(height: 12),
                  DefaultTextStyle(
                    style: theme.textTheme.bodySmall!.copyWith(
                      color: c.onSurfaceVariant,
                    ),
                    child: Wrap(
                      alignment: WrapAlignment.spaceBetween,
                      crossAxisAlignment: WrapCrossAlignment.center,
                      spacing: 12,
                      runSpacing: 4,
                      children: [
                        if (meta.isNotEmpty) Text(meta),
                        if (item['view_count'] != null)
                          Row(
                            mainAxisSize: MainAxisSize.min,
                            children: [
                              Icon(
                                Icons.visibility_outlined,
                                size: 15,
                                color: c.onSurfaceVariant,
                              ),
                              const SizedBox(width: 4),
                              Flexible(
                                child: Text('${item['view_count']} 次浏览'),
                              ),
                            ],
                          ),
                      ],
                    ),
                  ),
                ],
                const SizedBox(height: 16),
                Divider(color: c.outlineVariant, height: 1),
              ],
            ),
          ),
        ),
      ),
    );
  }
}

class _WorkCover extends StatelessWidget {
  const _WorkCover(this.hub, this.url, {this.detail = false});
  final Hub hub;
  final String url;
  final bool detail;

  @override
  Widget build(BuildContext context) => LayoutBuilder(
    builder: (context, box) {
      final pixels = (box.maxWidth * MediaQuery.devicePixelRatioOf(context))
          .ceil();
      return Image.network(
        url,
        cacheWidth: pixels.clamp(1, 1440),
        fit: BoxFit.cover,
        excludeFromSemantics: true,
        frameBuilder: (context, image, _, _) => Padding(
          padding: const EdgeInsets.only(top: 10),
          child: ClipRRect(
            borderRadius: BorderRadius.circular(13),
            child: detail
                ? Semantics(
                    button: true,
                    label: '查看作品封面',
                    child: GestureDetector(
                      onTap: () => hub.showImage(context, url),
                      child: image,
                    ),
                  )
                : AspectRatio(
                    aspectRatio: 1.96,
                    child: ColoredBox(
                      color: Theme.of(context).colorScheme.surfaceContainerLow,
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

class _Author extends StatelessWidget {
  const _Author(
    this.hub,
    this.author, {
    this.label,
    this.featured = false,
    this.caption,
  });
  final Hub hub;
  final Json author;
  final String? label, caption;
  final bool featured;

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final c = theme.colorScheme;
    final username = str(author['username']);
    final byline = caption ?? (username.isEmpty ? '' : '@$username');
    return Row(
      children: [
        Expanded(
          child: InkWell(
            borderRadius: BorderRadius.circular(16),
            onTap: username.isEmpty
                ? null
                : () => hub.openProfile(context, username),
            child: Padding(
              padding: const EdgeInsets.symmetric(vertical: 3),
              child: Row(
                children: [
                  Avatar(author, size: 38),
                  const SizedBox(width: 10),
                  Expanded(
                    child: Column(
                      crossAxisAlignment: CrossAxisAlignment.start,
                      children: [
                        Text(
                          displayName(author),
                          maxLines: 1,
                          overflow: TextOverflow.ellipsis,
                          style: theme.textTheme.titleSmall?.copyWith(
                            fontWeight: FontWeight.w700,
                          ),
                        ),
                        if (byline.isNotEmpty)
                          Text(
                            byline,
                            maxLines: caption == null ? 1 : 2,
                            overflow: TextOverflow.ellipsis,
                            style: theme.textTheme.bodySmall?.copyWith(
                              color: c.onSurfaceVariant,
                            ),
                          ),
                      ],
                    ),
                  ),
                  if (label == null && username.isNotEmpty)
                    Icon(
                      Icons.chevron_right_rounded,
                      color: c.outline,
                      size: 20,
                    ),
                ],
              ),
            ),
          ),
        ),
        if (label != null) ...[
          const SizedBox(width: 8),
          Container(
            constraints: const BoxConstraints(maxWidth: 132),
            padding: const EdgeInsets.symmetric(horizontal: 10, vertical: 5),
            decoration: BoxDecoration(
              color: c.primaryContainer,
              borderRadius: BorderRadius.circular(16),
            ),
            child: DefaultTextStyle(
              style: theme.textTheme.labelMedium!.copyWith(
                color: c.primary,
                fontWeight: FontWeight.w700,
              ),
              child: Wrap(
                alignment: WrapAlignment.center,
                spacing: 6,
                children: [if (featured) const Text('精选'), Text(label!)],
              ),
            ),
          ),
        ],
      ],
    );
  }
}

class _WorkDetail extends StatelessWidget {
  const _WorkDetail(this.hub, this.id);
  final Hub hub;
  final String id;

  @override
  Widget build(BuildContext context) {
    final path = '/marketplace/item/${Uri.encodeComponent(id)}';
    final theme = Theme.of(context);
    return Scaffold(
      appBar: AppBar(
        title: const Text('集市详情'),
        actions: [
          IconButton(
            tooltip: '分享',
            onPressed: () => hub.share(path),
            icon: const Icon(Icons.ios_share),
          ),
        ],
      ),
      body: SafeArea(
        top: false,
        child: DiscoveryBlock(
          load: () async {
            if (!RegExp(r'^[1-9][0-9]*$').hasMatch(id))
              throw const FormatException();
            final data = obj(await hub.api.get('/metar/marketplace/items/$id'));
            if (str(obj(data['item'])['id']) != id)
              throw const FormatException();
            return data;
          },
          content: (data, refresh) {
            final item = obj(data['item']);
            final entry = obj(item['entry']);
            final work = entry['kind'] == 'project';
            final demo = str(entry['demo_url']).isNotEmpty;
            final repo = str(entry['github_url']).isNotEmpty;
            final cover = imageUrl(entry['cover_url']);
            final discussion = obj(data['discussion']);
            final source = obj(data['source']);
            final details = {
              '原作者': entry['original_author'],
              '技术栈': entry['tech_stack'],
              '发布声明': const {
                'original': '本人或团队原创',
                'authorized': '已获授权推荐',
              }[entry['rights']],
              '许可': entry['license'],
              '授权说明': entry['rights_note'],
              if (demo)
                '演示费用': const {
                  'free': '免费',
                  'freemium': '有限免费',
                  'paid': '收费',
                }[entry['pricing']],
              '访问条件': entry['access_note'],
              '数据去向': entry['data_note'],
            };
            return ListView(
              padding: const EdgeInsets.all(18),
              children: [
                _Author(
                  hub,
                  obj(item['author']),
                  label: _workLabel(entry),
                  featured: item['featured'] == true,
                ),
                const SizedBox(height: 14),
                Text(
                  str(item['title']),
                  style: theme.textTheme.headlineSmall?.copyWith(
                    fontWeight: FontWeight.w800,
                  ),
                ),
                if (_marketMeta(entry).isNotEmpty)
                  Padding(
                    padding: const EdgeInsets.only(top: 6),
                    child: Text(
                      _marketMeta(entry),
                      style: theme.textTheme.labelLarge?.copyWith(
                        color: theme.colorScheme.primary,
                      ),
                    ),
                  ),
                if (cover != null) _WorkCover(hub, cover, detail: true),
                if (str(entry['summary']).isNotEmpty) ...[
                  const SizedBox(height: 12),
                  Text(
                    str(entry['summary']),
                    style: theme.textTheme.bodyLarge?.copyWith(height: 1.6),
                  ),
                ],
                const SizedBox(height: 14),
                if (str(entry['question_id']).isNotEmpty)
                  FilledButton.icon(
                    icon: const Icon(Icons.forum_outlined),
                    label: const Text('查看原帖与回答'),
                    onPressed: () =>
                        hub.openPost(context, str(entry['question_id'])),
                  ),
                if (str(discussion['id']).isNotEmpty)
                  TextButton(
                    onPressed: () =>
                        hub.openPost(context, str(discussion['id'])),
                    child: Text('关联讨论 · ${str(discussion['title'])}'),
                  ),
                const Divider(height: 28),
                for (final field in details.entries)
                  if (str(field.value).isNotEmpty)
                    Padding(
                      padding: const EdgeInsets.only(bottom: 8),
                      child: Text('${field.key}  ·  ${field.value}'),
                    ),
                if (demo && item['demo_status'] != 'available')
                  const Text('演示暂不可用'),
                if (repo || (demo && item['demo_status'] == 'available'))
                  OutlinedButton.icon(
                    icon: const Icon(Icons.open_in_new),
                    label: const Text('在网页查看外部链接'),
                    onPressed: () => hub.openWeb(path),
                  ),
                if (work) ...[
                  const SizedBox(height: 16),
                  Text('作品反馈', style: theme.textTheme.titleMedium),
                  _WorkActions(hub, id, obj(data['counts']), refresh),
                  if (rows(data['releases']).isNotEmpty) ...[
                    const Divider(height: 28),
                    Text('更新记录', style: theme.textTheme.titleMedium),
                    for (final release in rows(data['releases']))
                      CommunityRow(
                        icon: Icons.update_rounded,
                        title:
                            '${release['version']} · ${ago(release['published_at'])}',
                        hint: str(release['changelog']),
                        onTap: null,
                      ),
                  ],
                ],
                if (source.isNotEmpty || rows(data['projects']).isNotEmpty) ...[
                  const Divider(height: 28),
                  Text(
                    work ? '来源想法' : '相关作品',
                    style: theme.textTheme.titleMedium,
                  ),
                  if (source.isNotEmpty) _MarketCard(hub, source),
                  for (final project in rows(data['projects']))
                    _MarketCard(hub, project),
                ],
              ],
            );
          },
        ),
      ),
    );
  }
}

class _WorkActions extends StatelessWidget {
  const _WorkActions(this.hub, this.id, this.counts, this.refresh);
  final Hub hub;
  final String id;
  final Json counts;
  final VoidCallback refresh;

  @override
  Widget build(BuildContext context) => Column(
    crossAxisAlignment: CrossAxisAlignment.start,
    children: [
      Wrap(
        spacing: 12,
        children: [
          for (final entry in const {'followers': '关注', ..._feedback}.entries)
            if (counts[entry.key] != null)
              Text('${entry.value} ${counts[entry.key]}'),
        ],
      ),
      if (!hub.signedIn)
        TextButton(
          onPressed: () => hub.requireLogin(context),
          child: const Text('登录后关注或反馈'),
        )
      else if (_inactive(hub))
        const Text('激活账号后可关注或反馈')
      else
        DiscoveryBlock(
          inline: true,
          load: () async {
            final state = obj(
              await hub.api.get('/metar/marketplace/mine', {
                'view': 'activity',
                'id': id,
              }),
            );
            if (state['following'] is! bool) throw const FormatException();
            return state;
          },
          content: (state, _) {
            final following = state['following'] == true;
            return _Actions(
              hub,
              '/metar/marketplace/command',
              refresh,
              (send) => Column(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: [
                  FilledButton.tonal(
                    onPressed: send == null
                        ? null
                        : () => send({
                            'op': following ? 'unfollow' : 'follow',
                            'id': id,
                          }),
                    child: Text(following ? '取消关注作品' : '关注作品'),
                  ),
                  if (state['can_feedback'] == true) ...[
                    Wrap(
                      spacing: 6,
                      children: [
                        for (final choice in _feedback.entries)
                          ChoiceChip(
                            label: Text(choice.value),
                            selected: state['feedback'] == choice.key,
                            onSelected: send == null
                                ? null
                                : (selected) => send({
                                    'op': 'feedback',
                                    'id': id,
                                    'feedback': selected ? choice.key : '',
                                  }),
                          ),
                      ],
                    ),
                    Text(
                      '每人一项，再点可撤回。',
                      style: Theme.of(context).textTheme.bodySmall,
                    ),
                  ],
                ],
              ),
            );
          },
        ),
    ],
  );
}

class _Columns extends StatefulWidget {
  const _Columns(this.hub);
  final Hub hub;

  @override
  State<_Columns> createState() => _ColumnsState();
}

class _ColumnsState extends State<_Columns> {
  bool _following = false;

  @override
  Widget build(BuildContext context) {
    final hub = widget.hub;
    return Scaffold(
      appBar: AppBar(
        title: const Text('作者专栏'),
        actions: [
          IconButton(
            tooltip: '查找创作者',
            onPressed: () => _findCreator(context, hub),
            icon: const Icon(Icons.person_search_outlined),
          ),
        ],
      ),
      body: SafeArea(
        top: false,
        child: DiscoveryFeed(
          key: ValueKey(_following),
          header: DiscoveryChoices(
            const {'library': '全部专栏', 'following': '已关注'},
            _following ? 'following' : 'library',
            (choice) {
              if (choice == 'following' && !hub.signedIn) {
                hub.requireLogin(context);
              } else {
                setState(() => _following = choice == 'following');
              }
            },
          ),
          empty: _following ? '还没有关注专栏' : '暂无公开专栏',
          fetch: (page) => hub.api.get(
            '/metar/creators/${_following ? 'following' : 'library'}',
            {'page': page, if (_following) 'kind': 'columns'},
          ),
          identity: (row) => str(row['id']),
          item: (row, _, refresh) =>
              CreatorColumnTile(hub, row, onReturn: refresh),
        ),
      ),
    );
  }
}

class CreatorColumnTile extends StatelessWidget {
  const CreatorColumnTile(this.hub, this.column, {this.onReturn, super.key});
  final Hub hub;
  final Json column;
  final VoidCallback? onReturn;

  @override
  Widget build(BuildContext context) {
    final info = [
      displayName(column['author']),
      if (column['count'] != null) '${column['count']} 篇',
      if (column['subscribers'] != null) '${column['subscribers']} 人关注',
    ];
    return CommunityRow(
      leading: Avatar(column['author'], size: 42),
      title: str(column['name']),
      hint: info.join(' · '),
      onTap: () async {
        await openDiscovery(
          context,
          hub,
          _ColumnDetail(hub, str(column['id'])),
        );
        if (context.mounted) onReturn?.call();
      },
    );
  }
}

class _ColumnDetail extends StatelessWidget {
  const _ColumnDetail(this.hub, this.id);
  final Hub hub;
  final String id;

  @override
  Widget build(BuildContext context) => Scaffold(
    appBar: AppBar(
      title: const Text('专栏目录'),
      actions: [
        IconButton(
          tooltip: '分享专栏',
          icon: const Icon(Icons.ios_share),
          onPressed: () =>
              hub.share('/latest?column=${Uri.encodeQueryComponent(id)}'),
        ),
      ],
    ),
    body: SafeArea(
      top: false,
      child: DiscoveryBlock(
        load: () => hub.api.get('/metar/creators/column', {'column': id}),
        content: (data, refresh) {
          final posts = rows(data['posts']);
          return ListView(
            padding: const EdgeInsets.all(18),
            children: [
              _Author(hub, obj(data['author'])),
              const SizedBox(height: 12),
              Text(
                str(data['name']),
                style: Theme.of(context).textTheme.headlineSmall
                    ?.copyWith(fontWeight: FontWeight.w800),
              ),
              if (str(data['description']).isNotEmpty) ...[
                const SizedBox(height: 8),
                Text(
                  str(data['description']),
                  style: Theme.of(context).textTheme.bodyMedium
                      ?.copyWith(height: 1.6),
                ),
              ],
              const SizedBox(height: 10),
              CreatorFollow(
                hub: hub,
                target: {'column': id},
                refresh: refresh,
                self: TextButton.icon(
                  onPressed: () => hub.openWeb('/me?studio=columns'),
                  icon: const Icon(Icons.open_in_new),
                  label: const Text('管理专栏'),
                ),
              ),
              const Divider(height: 24),
              if (posts.isEmpty) const Text('暂无公开文章'),
              for (final (i, post) in posts.indexed)
                CommunityRow(
                  leading: Text(
                    '${i + 1}'.padLeft(2, '0'),
                    style: Theme.of(context).textTheme.titleMedium?.copyWith(
                      color: Theme.of(context).colorScheme.primary,
                      fontWeight: FontWeight.w800,
                    ),
                  ),
                  title: str(post['title']),
                  onTap: () => hub.openPost(context, str(post['id'])),
                ),
            ],
          );
        },
      ),
    ),
  );
}

class _Directory extends StatefulWidget {
  const _Directory(this.hub);
  final Hub hub;

  @override
  State<_Directory> createState() => _DirectoryState();
}

class _DirectoryState extends State<_Directory> {
  bool _tags = false;

  Future<dynamic> _fetch(int page) async {
    final api = widget.hub.api;
    if (_tags) {
      return api.get('/tags/page', {
        'query_cond': 'popular',
        'page': page,
        'page_size': 48,
      });
    }
    final site = obj(await api.get('/siteinfo'));
    final recommended = obj(site['site_write'])['recommend_tags'];
    if (recommended is! List) throw const FormatException();
    final bySlug = <String, Json>{
      'vibe-coding': {'slug_name': 'vibe-coding', 'display_name': '作品集市'},
    };
    for (final tag in rows(recommended)) {
      final slug = str(tag['slug_name']);
      if (slug.isNotEmpty) bySlug.putIfAbsent(slug, () => tag);
    }
    // An optional display order may refer to retired categories. It is not
    // itself a source of public tags, and its absence must not hide the rest.
    if (!mounted) return const <Json>[];
    try {
      final order = obj(await api.get('/metar/taxonomy/order'))['categories'];
      if (order is List) {
        return [
          for (final slug in {...order, ...bySlug.keys})
            if (bySlug.containsKey(slug)) bySlug[slug]!,
        ];
      }
    } catch (_) {
      /* Use the site's recommendation order. */
    }
    return bySlug.values.toList();
  }

  @override
  Widget build(BuildContext context) {
    final hub = widget.hub;
    return Scaffold(
      appBar: AppBar(title: const Text('类别与标签')),
      body: SafeArea(
        top: false,
        child: DiscoveryFeed(
          key: ValueKey(_tags),
          header: DiscoveryChoices(
            const {'categories': '社区类别', 'tags': '热门标签'},
            _tags ? 'tags' : 'categories',
            (key) => setState(() => _tags = key == 'tags'),
          ),
          fetch: _fetch,
          identity: (tag) => str(tag['slug_name']),
          empty: '还没有可浏览的标签',
          item: (tag, _, _) {
            final slug = str(tag['slug_name']);
            final name = str(tag['display_name'], slug);
            return CommunityRow(
              icon: _tags ? Icons.tag_rounded : Icons.folder_outlined,
              title: name,
              hint: tag['question_count'] == null
                  ? null
                  : '${tag['question_count']} 篇帖子',
              onTap: slug.isEmpty
                  ? null
                  : () => openDiscovery(
                      context,
                      hub,
                      slug == 'vibe-coding'
                          ? _Marketplace(hub: hub)
                          : _Reading(hub, slug: slug, title: name),
                    ),
            );
          },
        ),
      ),
    );
  }
}

class _Reading extends StatefulWidget {
  const _Reading(this.hub, {this.slug = '', this.title = '知识库'});
  final Hub hub;
  final String slug, title;

  @override
  State<_Reading> createState() => _ReadingState();
}

class _ReadingState extends State<_Reading> {
  late String _view = widget.slug.isEmpty ? 'tutorial' : 'newest';

  @override
  Widget build(BuildContext context) {
    final hub = widget.hub;
    final tag = widget.slug;
    final kind = const {'tutorial', 'resource'}.contains(_view);
    return Scaffold(
      appBar: AppBar(
        title: Text(widget.title),
        actions: [
          IconButton(
            tooltip: '论坛搜索',
            icon: const Icon(Icons.search),
            onPressed: () => hub.openSearch(context, tag: tag),
          ),
        ],
      ),
      body: SafeArea(
        top: false,
        child: DiscoveryFeed(
          key: ValueKey(_view),
          header: Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              if (tag.isEmpty)
                Wrap(
                  children: [
                    TextButton.icon(
                      onPressed: () =>
                          openDiscovery(context, hub, _Columns(hub)),
                      icon: const Icon(Icons.book_outlined),
                      label: const Text('作者专栏'),
                    ),
                    TextButton.icon(
                      onPressed: () => hub.openWeb('/blog/'),
                      icon: const Icon(Icons.open_in_new),
                      label: const Text('技术博客'),
                    ),
                  ],
                ),
              DiscoveryChoices(
                {
                  'tutorial': '教程',
                  'resource': '资源',
                  'score': '高分帖',
                  if (tag.isNotEmpty) 'newest': '全部',
                },
                _view,
                (key) => setState(() => _view = key),
              ),
            ],
          ),
          fetch: (page) => hub.api.get('/question/page', {
            'page': page,
            'page_size': 20,
            'order': kind ? 'newest' : _view,
            if (kind) 'metar_kind': _view,
            if (tag.isNotEmpty) 'tag': tag,
          }),
          identity: (row) => str(row['id']),
          empty: '暂无相关文章',
          item: (post, _, _) {
            if (numOf(post['show']) == 2 ||
                const {10, 11}.contains(numOf(post['status']))) {
              return const SizedBox.shrink();
            }
            final author = obj(post['user_info']);
            final summary = plain(post['description']);
            final theme = Theme.of(context);
            return Material(
              color: theme.colorScheme.surface,
              child: InkWell(
                onTap: () => hub.openPost(context, str(post['id'])),
                child: Padding(
                  padding: const EdgeInsets.symmetric(
                    vertical: 14,
                    horizontal: 12,
                  ),
                  child: Column(
                    crossAxisAlignment: CrossAxisAlignment.stretch,
                    children: [
                      _Author(
                        hub,
                        author,
                        caption: [
                          if (ago(post['created_at']).isNotEmpty)
                            ago(post['created_at']),
                          if (post['contains_ai_generated'] == true) '含 AI 内容',
                        ].join(' · '),
                      ),
                      const SizedBox(height: 8),
                      Text(
                        str(post['title']),
                        style: theme.textTheme.titleMedium?.copyWith(
                          fontWeight: FontWeight.w700,
                        ),
                      ),
                      if (summary.isNotEmpty) ...[
                        const SizedBox(height: 4),
                        Text(
                          summary,
                          maxLines: 2,
                          overflow: TextOverflow.ellipsis,
                          style: theme.textTheme.bodyMedium?.copyWith(
                            color: theme.colorScheme.onSurfaceVariant,
                          ),
                        ),
                      ],
                    ],
                  ),
                ),
              ),
            );
          },
        ),
      ),
    );
  }
}

Future<void> _findCreator(BuildContext context, Hub hub) async {
  var username = '';
  final name = await showDialog<String>(
    context: context,
    builder: (context) => AlertDialog(
      title: const Text('查找创作者'),
      content: TextField(
        autofocus: true,
        maxLength: 50,
        decoration: const InputDecoration(hintText: '输入用户名'),
        onChanged: (v) => username = v.trim(),
        onSubmitted: (v) => Navigator.pop(context, v.trim()),
      ),
      actions: [
        TextButton(
          onPressed: () => Navigator.pop(context),
          child: const Text('取消'),
        ),
        FilledButton(
          onPressed: () => Navigator.pop(context, username),
          child: const Text('查看主页'),
        ),
      ],
    ),
  );
  if (context.mounted && name != null && name.isNotEmpty)
    hub.openProfile(context, name);
}

class _Tools extends StatelessWidget {
  const _Tools(this.hub);
  final Hub hub;

  @override
  Widget build(BuildContext context) => Scaffold(
    appBar: AppBar(title: const Text('工具箱')),
    body: SafeArea(
      top: false,
      child: ListView(
        padding: const EdgeInsets.all(16),
        children: [
          CommunityRow(
            icon: Icons.auto_awesome_outlined,
            title: '小衡助手',
            hint: '在本机处理文本',
            onTap: () => hub.assistant(context),
          ),
          CommunityRow(
            icon: Icons.manage_search,
            title: '小衡 · 社区检索',
            hint: '联网查找公开讨论和已采纳答案',
            onTap: () => openDiscovery(context, hub, ConnectSearch(hub: hub)),
          ),
          CommunityRow(
            icon: Icons.person_search_outlined,
            title: '查找创作者',
            hint: '按用户名访问公开主页',
            onTap: () => _findCreator(context, hub),
          ),
          CommunityRow(
            icon: Icons.leaderboard_outlined,
            title: '社区排行榜',
            onTap: () => openDiscovery(context, hub, _Rankings(hub)),
          ),
          const SizedBox(height: 14),
          for (final (label, path, icon) in const [
            ('模型榜', '/models/leaderboard', Icons.analytics_outlined),
            ('MCP 连接中心', '/connect', Icons.link),
            ('AI 工具市场', '/connect/market', Icons.storefront_outlined),
            ('小衡 · 联网助手', '/connect/assistant', Icons.travel_explore),
            ('Claude 访问环境检测', '/tools/network', Icons.network_check),
            ('社区周报草稿', '/knowledge?view=week', Icons.article_outlined),
            ('代码助手', '/knowledge?view=code', Icons.code),
          ])
            CommunityRow(
              icon: icon,
              title: label,
              trailing: const Icon(Icons.open_in_new, semanticLabel: '在浏览器中打开'),
              onTap: () => hub.openWeb(path),
            ),
        ],
      ),
    ),
  );
}

class _Events extends StatefulWidget {
  const _Events(this.hub);
  final Hub hub;

  @override
  State<_Events> createState() => _EventsState();
}

class _EventsState extends State<_Events> {
  bool _past = false;

  @override
  Widget build(BuildContext context) {
    final hub = widget.hub;
    final member = hub.signedIn && !_inactive(hub);
    return Scaffold(
      appBar: AppBar(title: const Text('社区活动')),
      body: SafeArea(
        top: false,
        child: DiscoveryFeed(
          key: ValueKey((_past, member)),
          header: Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              DiscoveryChoices(
                const {'recent': '近期活动', 'past': '往期活动'},
                _past ? 'past' : 'recent',
                (key) => setState(() => _past = key == 'past'),
              ),
              Padding(
                padding: const EdgeInsets.symmetric(vertical: 8),
                child: Text(
                  '免费报名 · 时间按设备时区显示',
                  style: Theme.of(context).textTheme.bodySmall,
                ),
              ),
            ],
          ),
          fetch: (page) => hub.api.get(
            member ? '/metar/events/mine' : '/metar/events',
            {'page': page, if (_past) 'past': '1'},
          ),
          empty: _past ? '没有往期活动' : '暂无近期活动',
          identity: (row) => str(row['id']),
          item: (event, _, refresh) => _EventCard(
            hub,
            event,
            refresh,
            _past,
            key: ValueKey(event['id']),
          ),
        ),
      ),
    );
  }
}

String _eventDate(dynamic value) {
  final seconds = numOf(value);
  if (seconds <= 0 || seconds > 8640000000000) return '时间待确认';
  return DateTime.fromMillisecondsSinceEpoch(seconds * 1000)
      .toLocal()
      .toString()
      .substring(0, 16);
}

class _EventCard extends StatelessWidget {
  const _EventCard(this.hub, this.data, this.refresh, this.past, {super.key});
  final Hub hub;
  final Json data;
  final VoidCallback refresh;
  final bool past;

  Future<void> _confirm(
    BuildContext context,
    bool joined,
    ValueChanged<Json> send,
  ) async {
    final actor = hub.userId;
    final ok = await showDialog<bool>(
      context: context,
      builder: (context) => AlertDialog(
        title: Text(joined ? '取消报名？' : '确认免费报名？'),
        content: Text(
          '${str(data['title'])}\n${_eventDate(data['starts_at'])}',
        ),
        actions: [
          TextButton(
            onPressed: () => Navigator.pop(context),
            child: const Text('返回'),
          ),
          FilledButton(
            onPressed: () => Navigator.pop(context, true),
            child: const Text('确认'),
          ),
        ],
      ),
    );
    if (!context.mounted || ok != true || actor != hub.userId || !hub.signedIn)
      return;
    send({
      'op': joined ? 'leave' : 'join',
      'event': {'id': data['id'], 'version': data['version']},
    });
  }

  @override
  Widget build(BuildContext context) {
    final now = DateTime.now().millisecondsSinceEpoch ~/ 1000;
    final cancelled = data['status'] == 'cancelled';
    final ended = past || numOf(data['ends_at']) <= now;
    final joined = data['joined'] == true;
    final full = numOf(data['registered_count']) >= numOf(data['capacity']);
    final started = numOf(data['starts_at']) <= now;
    final closed = numOf(data['deadline']) <= now;
    final label = cancelled
        ? '已取消'
        : ended
        ? '已结束'
        : started
        ? '进行中'
        : '即将开始';
    final body = str(data['body']);
    final prefix = RegExp(r'^\[metar-marketplace-topic:([a-z]+)\]\r?\n')
        .firstMatch(body);
    final topic = prefix?.group(1);
    final linked = _topics.containsKey(topic);
    final theme = Theme.of(context);
    return Card(
      elevation: 0,
      margin: const EdgeInsets.only(bottom: 12),
      color: theme.colorScheme.surfaceContainerLow,
      child: Padding(
        padding: const EdgeInsets.all(16),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.stretch,
          children: [
            Text(
              label,
              style: theme.textTheme.labelLarge?.copyWith(
                color: theme.colorScheme.primary,
              ),
            ),
            Text(str(data['title']), style: theme.textTheme.titleLarge),
            const SizedBox(height: 12),
            Text(linked ? body.substring(prefix!.end) : body),
            if (linked && !cancelled)
              Align(
                alignment: Alignment.centerLeft,
                child: TextButton(
                  onPressed: () => openDiscovery(
                    context,
                    hub,
                    _Marketplace(hub: hub, topic: topic!),
                  ),
                  child: Text('集市专题 · ${_topics[topic]}'),
                ),
              ),
            const Divider(height: 24),
            Text(
              '${_eventDate(data['starts_at'])} 至 ${_eventDate(data['ends_at'])}',
            ),
            if (str(data['location']).isNotEmpty)
              Text('参与方式 · ${data['location']}'),
            Text('报名截止 · ${_eventDate(data['deadline'])}'),
            Text(
              '已报名 ${str(data['registered_count'], '—')} / ${str(data['capacity'], '—')} 人',
            ),
            const SizedBox(height: 8),
            if (cancelled || ended || data['status'] != 'published') ...[
              if (joined) const Text('我已报名'),
            ] else if (!joined && (closed || full))
              Text(closed ? '报名已截止' : '名额已满')
            else if (!hub.signedIn)
              OutlinedButton(
                onPressed: () => hub.requireLogin(context),
                child: const Text('登录后报名'),
              )
            else if (_inactive(hub))
              const Text('激活账号后可报名')
            else
              _Actions(
                hub,
                '/metar/events/command',
                refresh,
                (send) => FilledButton.tonal(
                  onPressed: send == null
                      ? null
                      : () => _confirm(context, joined, send),
                  child: Text(joined ? '已报名 · 取消报名' : '报名参加'),
                ),
              ),
          ],
        ),
      ),
    );
  }
}

const _boards = {
  'reputation': '声望榜',
  'level': '等级榜',
  'posts': '发帖榜',
  'answers': '回答榜',
};
const _ranges = {
  'reputation': '近 7 天声望增长',
  'level': '按累计社区经验排序',
  'posts': '累计公开有效帖子',
  'answers': '累计公开有效回答，不含评论',
};

class _Rankings extends StatefulWidget {
  const _Rankings(this.hub);
  final Hub hub;

  @override
  State<_Rankings> createState() => _RankingsState();
}

class _RankingsState extends State<_Rankings> {
  String _board = 'reputation';

  Future<List<Json>> _load(String board) async {
    final reputation = board == 'reputation';
    final api = widget.hub.api;
    final data = obj(
      await (reputation
          ? api.get('/user/ranking')
          : api.get('/metar/ranking', {'kind': board})),
    );
    final users = data[reputation ? 'users_with_the_most_reputation' : 'users'];
    if (users is! List || (!reputation && data['kind'] != board))
      throw const FormatException();
    final excluded = rows(data['staffs'])
        .map((u) => str(u['username']))
        .toSet();
    return rows(users)
        .where((u) {
          final name = str(u['username']);
          return name.isNotEmpty &&
              !const {2, 3}.contains(numOf(u['role_id'])) &&
              numOf(u[reputation ? 'rank' : 'value']) > 0 &&
              excluded.add(name);
        })
        .take(100)
        .toList();
  }

  @override
  Widget build(BuildContext context) {
    final hub = widget.hub;
    final board = _board;
    final theme = Theme.of(context);
    return Scaffold(
      appBar: AppBar(title: const Text('社区排行榜')),
      body: SafeArea(
        top: false,
        child: DiscoveryFeed(
          key: ValueKey(board),
          header: Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              DiscoveryChoices(
                _boards,
                board,
                (key) => setState(() => _board = key),
              ),
              Padding(
                padding: const EdgeInsets.symmetric(vertical: 12),
                child: Text(
                  '${_ranges[board]}。最多展示 100 人，工作人员不参与排名。',
                  style: theme.textTheme.bodySmall,
                ),
              ),
            ],
          ),
          fetch: (_) => _load(board),
          empty: '暂无符合条件的成员',
          item: (user, index, _) {
            final name = str(user['username']);
            final value = switch (board) {
              'reputation' => '+${user['rank']}',
              'level' => 'Lv.${user['level']} · ${user['value']} EXP',
              'posts' => '${user['value']} 篇帖子',
              _ => '${user['value']} 条回答',
            };
            return CommunityRow(
              selected: hub.user?['username'] == name,
              leading: Row(
                mainAxisSize: MainAxisSize.min,
                children: [
                  SizedBox(
                    width: 42,
                    child: Text(
                      '${index + 1}',
                      textAlign: TextAlign.center,
                      style: theme.textTheme.titleSmall?.copyWith(
                        color: index < 3 ? theme.colorScheme.primary : null,
                      ),
                    ),
                  ),
                  Avatar(user),
                ],
              ),
              title: displayName(user),
              hint: value,
              onTap: () => hub.openProfile(context, name),
            );
          },
        ),
      ),
    );
  }
}
