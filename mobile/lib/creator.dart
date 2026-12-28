import 'dart:convert';

import 'package:material_ui/material_ui.dart';

import 'core.dart';
import 'discover.dart';

class CreatorPage extends StatelessWidget {
  const CreatorPage({required this.hub, required this.username, super.key});
  final Hub hub;
  final String username;

  @override
  Widget build(BuildContext context) => Scaffold(
    appBar: AppBar(
      title: const Text('创作者主页'),
      actions: [
        IconButton(
          tooltip: '分享主页',
          icon: const Icon(Icons.ios_share),
          onPressed: () => hub.share(
            '/latest?creator=${Uri.encodeQueryComponent(username)}',
          ),
        ),
      ],
    ),
    body: SafeArea(
      top: false,
      child: ListenableBuilder(
        listenable: hub,
        builder: (_, _) => DiscoveryBlock(
          key: ValueKey((hub.userId, hub.signedIn, username)),
          load: () async {
            final profile = obj(
              await hub.api.get('/metar/creators/profile', {
                'creator': username,
              }),
            );
            if (str(profile['username']).isEmpty) throw const FormatException();
            return profile;
          },
          content: (profile, refresh) => _Space(hub, profile, refresh),
        ),
      ),
    ),
  );
}

class _Space extends StatefulWidget {
  const _Space(this.hub, this.profile, this.refresh);
  final Hub hub;
  final Json profile;
  final VoidCallback refresh;

  @override
  State<_Space> createState() => _SpaceState();
}

class _SpaceState extends State<_Space> {
  String _tab = 'activity';

  @override
  Widget build(BuildContext context) {
    final hub = widget.hub;
    final data = widget.profile;
    final username = str(data['username']);
    final featured = rows(data['featured']);
    final header = Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        _ProfileCard(hub, data, widget.refresh),
        if (_tab == 'activity' && featured.isNotEmpty) ...[
          const SizedBox(height: 16),
          Text('精选文章', style: Theme.of(context).textTheme.titleMedium),
          for (final item in featured)
            ListTile(
              contentPadding: EdgeInsets.zero,
              leading: Icon(
                Icons.push_pin_outlined,
                color: Theme.of(context).colorScheme.primary,
              ),
              title: Text(str(item['title'])),
              onTap: () => hub.openPost(context, str(item['id'])),
            ),
        ],
        const SizedBox(height: 14),
        DiscoveryChoices(
          const {'activity': '动态', 'works': '作品', 'columns': '专栏'},
          _tab,
          (value) => setState(() => _tab = value),
        ),
        const SizedBox(height: 8),
      ],
    );
    if (_tab == 'works')
      return MarketWorks(hub: hub, creator: username, header: header);
    if (_tab == 'columns') {
      final columns = rows(data['columns']);
      return ListView(
        padding: const EdgeInsets.all(16),
        children: [
          header,
          if (columns.isEmpty) const Center(child: Text('还没有专栏')),
          for (final column in columns) CreatorColumnTile(hub, column),
        ],
      );
    }
    return DiscoveryFeed(
      header: header,
      empty: '还没有公开动态',
      fetch: (page) => hub.api.get('/metar/creators/activity', {
        'creator': username,
        'page': page,
      }),
      identity: (item) => (item['id'], item['answer_id']),
      item: (item, _, _) {
        final answer = str(item['answer_id']);
        return ListTile(
          contentPadding: EdgeInsets.zero,
          title: Text(str(item['title'])),
          subtitle: Text(
            '${answer.isEmpty ? '发布了帖子' : '回答了问题'} · ${ago(item['created'])}',
          ),
          trailing: const Icon(Icons.chevron_right),
          onTap: () => hub.openPost(
            context,
            str(item['id']),
            answerId: answer.isEmpty ? null : answer,
          ),
        );
      },
    );
  }
}

class _ProfileCard extends StatelessWidget {
  const _ProfileCard(this.hub, this.data, this.refresh);
  final Hub hub;
  final Json data;
  final VoidCallback refresh;

  Widget _cover(ColorScheme colors) {
    final background = str(data['background']);
    final cover = str(data['cover']);
    if (background == 'photo' && cover.isNotEmpty && cover.length <= 220000) {
      try {
        return Image.memory(
          base64Decode(cover),
          fit: BoxFit.cover,
          cacheWidth: 780,
          errorBuilder: (_, _, _) => ColoredBox(color: colors.primaryContainer),
        );
      } on FormatException {
        // Malformed optional artwork must not block reading a public profile.
      }
    }
    final color = switch (background) {
      'lake' => const Color(0xff32798c),
      'sunset' => const Color(0xffb9603c),
      'iris' => const Color(0xff7560ab),
      'ink' => const Color(0xff303e4b),
      _ =>
        RegExp(r'^#[0-9a-fA-F]{6}$').hasMatch(background)
            ? Color(0xff000000 | int.parse(background.substring(1), radix: 16))
            : const Color(0xff176b4c),
    };
    return DecoratedBox(
      decoration: BoxDecoration(
        gradient: LinearGradient(
          colors: [color, Color.lerp(color, colors.surface, .55)!],
          begin: Alignment.topLeft,
          end: Alignment.bottomRight,
        ),
      ),
    );
  }

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final username = str(data['username']);
    final frame = const {
      'bamboo': Color(0xff368663),
      'tide': Color(0xff468eae),
      'amber': Color(0xffc28732),
      'orbit': Color(0xff8466ad),
    }[data['avatar_frame']];
    final stats = obj(data['milestones']);
    final owner =
        hub.signedIn &&
        hub.userId.isNotEmpty &&
        hub.user?['username'] == username;
    return Card(
      margin: EdgeInsets.zero,
      elevation: 0,
      clipBehavior: Clip.antiAlias,
      color: theme.colorScheme.surfaceContainerLow,
      child: Column(
        children: [
          SizedBox(
            height: 76,
            width: double.infinity,
            child: _cover(theme.colorScheme),
          ),
          Padding(
            padding: const EdgeInsets.all(16),
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Row(
                  children: [
                    Container(
                      padding: frame == null ? null : const EdgeInsets.all(3),
                      decoration: frame == null
                          ? null
                          : BoxDecoration(
                              shape: BoxShape.circle,
                              border: Border.all(color: frame, width: 2),
                            ),
                      child: Avatar(data, size: 52),
                    ),
                    const SizedBox(width: 12),
                    Expanded(
                      child: Column(
                        crossAxisAlignment: CrossAxisAlignment.start,
                        children: [
                          Text(
                            displayName(data),
                            style: theme.textTheme.titleLarge,
                          ),
                          Text('@$username', style: theme.textTheme.bodySmall),
                        ],
                      ),
                    ),
                  ],
                ),
                const SizedBox(height: 12),
                Text(
                  [
                    if (data['level'] != null) 'Lv.${data['level']}',
                    if (data['followers'] != null) '${data['followers']} 位关注者',
                  ].join('    '),
                ),
                if (str(data['signature']).isNotEmpty)
                  Padding(
                    padding: const EdgeInsets.only(top: 10),
                    child: Text(str(data['signature'])),
                  ),
                if (data['badge_mode'] != 'hidden' && stats.isNotEmpty) ...[
                  const Divider(height: 24),
                  Wrap(
                    spacing: 16,
                    runSpacing: 6,
                    children: [
                      for (final entry in const {
                        'posts': '公开帖',
                        'accepted': '回答被采纳',
                        'collections': '获收藏',
                        'columns': '专栏',
                        'projects': '作品',
                      }.entries)
                        if (stats[entry.key] != null)
                          Text(
                            '${entry.value} ${stats[entry.key]}',
                            style: theme.textTheme.bodySmall,
                          ),
                    ],
                  ),
                ],
                const SizedBox(height: 12),
                CreatorFollow(
                  hub: hub,
                  target: {'creator': username},
                  refresh: refresh,
                  self: !owner
                      ? const SizedBox.shrink()
                      : Wrap(
                          spacing: 8,
                          children: [
                            FilledButton.tonalIcon(
                              icon: const Icon(Icons.insights),
                              label: const Text('创作数据'),
                              onPressed: () => openDiscovery(
                                context,
                                hub,
                                _Analytics(hub, hub.userId, username),
                              ),
                            ),
                            TextButton.icon(
                              onPressed: () =>
                                  hub.openWeb('/me?studio=profile'),
                              icon: const Icon(Icons.open_in_new, size: 16),
                              label: const Text('管理主页'),
                            ),
                          ],
                        ),
                ),
              ],
            ),
          ),
        ],
      ),
    );
  }
}

const _metrics = {
  'view_count': '浏览',
  'answer_count': '回答',
  'collection_count': '收藏',
  'vote_count': '净票',
};
const _sampleSize = 30;

// The regular public list resolves username server-side and exposes the actual
// per-post counters. The personal list can include hidden/pending submissions;
// the operation dashboard isn't a member API. Neither belongs in this sample.
class _Analytics extends StatefulWidget {
  const _Analytics(this.hub, this.owner, this.username);
  final Hub hub;
  final String owner, username;

  @override
  State<_Analytics> createState() => _AnalyticsState();
}

class _AnalyticsState extends State<_Analytics> {
  String _days = '30';
  String _sort = 'view_count';
  final _ranges = const {'7': '近 7 天', '30': '近 30 天', '0': '不限日期'};

  bool get _mine =>
      widget.hub.signedIn &&
      widget.hub.userId == widget.owner &&
      widget.hub.user?['username'] == widget.username;

  Future<Json> _read() async {
    if (!_mine) throw StateError('session');
    final data = obj(
      await widget.hub.api.get('/question/page', {
        'username': widget.username,
        'order': 'newest',
        'page': 1,
        'page_size': _sampleSize,
        if (_days != '0') 'in_days': int.parse(_days),
      }),
    );
    if (!mounted || !_mine || data['list'] is! List)
      throw const FormatException();
    return data;
  }

  int? _value(Json item, String key) {
    final n = int.tryParse(str(item[key]));
    return n == null || (n < 0 && key != 'vote_count') ? null : n;
  }

  String _date(int seconds) {
    final date = DateTime.fromMillisecondsSinceEpoch(seconds * 1000);
    return date.toIso8601String().split('T').first;
  }

  Widget _results(Json data, VoidCallback reload) {
    final ids = <String>{};
    final posts = rows(data).take(_sampleSize).where((post) {
      final id = str(post['id']);
      return obj(post['user_info'])['username'] == widget.username &&
          numOf(post['show']) == 1 &&
          const {1, 2}.contains(numOf(post['status'])) &&
          id.isNotEmpty &&
          ids.add(id);
    }).toList();
    if (posts.isEmpty) {
      return Center(
        child: Text(rows(data).isEmpty ? '这个范围内还没有公开帖子' : '没有可核实的本人公开帖子'),
      );
    }
    final dates =
        posts
            .map((post) => numOf(post['created_at']))
            .where((n) => n > 0 && n < 8640000000000)
            .toList()
          ..sort();
    String total(String key) {
      var sum = 0;
      for (final post in posts) {
        final value = _value(post, key);
        if (value == null) return '—';
        sum += value;
      }
      return '$sum';
    }

    posts.sort((a, b) {
      final x = _value(a, _sort), y = _value(b, _sort);
      if (x == null) return y == null ? 0 : 1;
      return y == null ? -1 : y.compareTo(x);
    });
    final theme = Theme.of(context);
    return ListView(
      padding: const EdgeInsets.fromLTRB(16, 0, 16, 24),
      children: [
        Card(
          margin: EdgeInsets.zero,
          color: theme.colorScheme.primaryContainer,
          elevation: 0,
          child: Padding(
            padding: const EdgeInsets.all(16),
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Text(
                  '样本 · ${posts.length} 篇公开帖',
                  style: theme.textTheme.titleMedium,
                ),
                if (dates.length == posts.length)
                  Text(
                    '发布于 ${_date(dates.first)} 至 ${_date(dates.last)}',
                    style: theme.textTheme.bodySmall,
                  ),
                const SizedBox(height: 12),
                Wrap(
                  spacing: 22,
                  runSpacing: 12,
                  children: [
                    for (final entry in _metrics.entries)
                      Column(
                        crossAxisAlignment: CrossAxisAlignment.start,
                        children: [
                          Text(
                            total(entry.key),
                            style: theme.textTheme.titleLarge,
                          ),
                          Text(entry.value),
                        ],
                      ),
                  ],
                ),
              ],
            ),
          ),
        ),
        const SizedBox(height: 12),
        Text(
          '按发布时间筛选，取最新列表第 1 页（置顶优先，最多 $_sampleSize 篇）。仅合计样本的累计数，不是区间增量；浏览不去重。缺少数据的指标显示“—”。',
          style: theme.textTheme.bodySmall,
        ),
        const SizedBox(height: 18),
        Row(
          children: [
            Expanded(child: Text('帖子明细', style: theme.textTheme.titleMedium)),
            IconButton(
              tooltip: '刷新数据',
              onPressed: reload,
              icon: const Icon(Icons.refresh),
            ),
          ],
        ),
        DiscoveryChoices(_metrics, _sort, (key) => setState(() => _sort = key)),
        for (final post in posts)
          ListTile(
            contentPadding: EdgeInsets.zero,
            title: Text(str(post['title'])),
            subtitle: Text(
              [
                for (final metric in _metrics.entries)
                  '${metric.value} ${_value(post, metric.key) ?? '—'}',
              ].join(' · '),
            ),
            onTap: () => widget.hub.openPost(context, str(post['id'])),
          ),
      ],
    );
  }

  @override
  Widget build(BuildContext context) => Scaffold(
    appBar: AppBar(title: const Text('创作数据')),
    body: SafeArea(
      top: false,
      child: !_mine
          ? const Center(child: Text('请使用原账号查看'))
          : Column(
              children: [
                Padding(
                  padding: const EdgeInsets.fromLTRB(16, 0, 16, 12),
                  child: DiscoveryChoices(
                    _ranges,
                    _days,
                    (days) => setState(() => _days = days),
                  ),
                ),
                Expanded(
                  child: DiscoveryBlock(
                    key: ValueKey(_days),
                    load: _read,
                    content: _results,
                  ),
                ),
              ],
            ),
    ),
  );
}
