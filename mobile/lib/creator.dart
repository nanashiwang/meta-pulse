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
        const SizedBox(height: 14),
        DiscoveryChoices(
          const {'activity': '动态', 'works': '作品', 'columns': '专栏'},
          _tab,
          (value) => setState(() => _tab = value),
        ),
        const SizedBox(height: 8),
        if (_tab == 'activity' && featured.isNotEmpty) ...[
          Text(
            '精选文章',
            style: Theme.of(context).textTheme.titleMedium
                ?.copyWith(fontWeight: FontWeight.w700),
          ),
          const SizedBox(height: 8),
          for (final item in featured)
            CommunityRow(
              icon: Icons.push_pin_outlined,
              title: str(item['title']),
              onTap: () => hub.openPost(context, str(item['id'])),
            ),
          const SizedBox(height: 18),
          Text(
            '最近动态',
            style: Theme.of(context).textTheme.titleMedium
                ?.copyWith(fontWeight: FontWeight.w700),
          ),
          const SizedBox(height: 8),
        ],
      ],
    );
    if (_tab == 'works')
      return MarketWorks(hub: hub, creator: username, header: header);
    if (_tab == 'columns') {
      final columns = rows(data['columns']);
      return ListView(
        padding: const EdgeInsets.fromLTRB(16, 8, 16, 28),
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
        return CommunityRow(
          icon: answer.isEmpty
              ? Icons.article_outlined
              : Icons.chat_bubble_outline_rounded,
          title: str(item['title']),
          hint: [
            answer.isEmpty ? '发布了帖子' : '回答了问题',
            if (ago(item['created']).isNotEmpty) ago(item['created']),
          ].join(' · '),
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

// Personal and public profiles share the same composition, never the same data.
class ProfileBanner extends StatelessWidget {
  const ProfileBanner({
    required this.avatar,
    required this.name,
    required this.subtitle,
    required this.child,
    this.cover,
    this.onOpen,
    super.key,
  });
  final Widget avatar, child;
  final Widget? cover;
  final String name, subtitle;
  final VoidCallback? onOpen;

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final c = theme.colorScheme;
    final portrait = Container(
      padding: const EdgeInsets.all(4),
      decoration: BoxDecoration(color: c.surface, shape: BoxShape.circle),
      child: avatar,
    );
    return Material(
      color: c.surface,
      shape: RoundedRectangleBorder(
        borderRadius: BorderRadius.circular(22),
        side: BorderSide(color: c.outlineVariant, width: .7),
      ),
      clipBehavior: Clip.antiAlias,
      child: Column(
        children: [
          Stack(
            alignment: Alignment.bottomCenter,
            children: [
              Padding(
                padding: const EdgeInsets.only(bottom: 40),
                child: SizedBox(
                  height: 90,
                  width: double.infinity,
                  child: cover ?? const _BlueCover(),
                ),
              ),
              if (onOpen == null)
                portrait
              else
                Tooltip(
                  message: '查看主页',
                  child: Semantics(
                    button: true,
                    child: GestureDetector(onTap: onOpen, child: portrait),
                  ),
                ),
            ],
          ),
          Padding(
            padding: const EdgeInsets.fromLTRB(16, 4, 16, 18),
            child: Column(
              children: [
                Text(
                  name,
                  textAlign: TextAlign.center,
                  style: theme.textTheme.headlineSmall?.copyWith(
                    fontWeight: FontWeight.w800,
                    height: 1.3,
                  ),
                ),
                if (subtitle.isNotEmpty) ...[
                  const SizedBox(height: 3),
                  Text(
                    subtitle,
                    textAlign: TextAlign.center,
                    style: theme.textTheme.bodyMedium?.copyWith(
                      color: c.onSurfaceVariant,
                    ),
                  ),
                ],
                child,
              ],
            ),
          ),
        ],
      ),
    );
  }
}

class _BlueCover extends StatelessWidget {
  const _BlueCover();
  @override
  Widget build(BuildContext context) {
    final c = Theme.of(context).colorScheme;
    return DecoratedBox(
      decoration: BoxDecoration(
        gradient: LinearGradient(
          begin: Alignment.topLeft,
          end: Alignment.bottomRight,
          colors: [c.primary, c.primaryContainer],
        ),
      ),
      child: Stack(
        children: [
          for (final (left, top, size) in const [
            (-50.0, -135.0, 215.0),
            (12.0, -144.0, 250.0),
          ])
            Positioned(
              left: left,
              top: top,
              child: Container(
                width: size,
                height: size,
                decoration: BoxDecoration(
                  shape: BoxShape.circle,
                  border: Border.all(
                    color: c.onPrimary.withValues(alpha: .14),
                    width: 23,
                  ),
                ),
              ),
            ),
          Positioned(
            right: 24,
            top: 20,
            child: Transform.rotate(
              angle: .14,
              child: Icon(
                Icons.auto_awesome_rounded,
                color: c.onPrimary.withValues(alpha: .6),
                size: 31,
              ),
            ),
          ),
        ],
      ),
    );
  }
}

class _ProfileCard extends StatelessWidget {
  const _ProfileCard(this.hub, this.data, this.refresh);
  final Hub hub;
  final Json data;
  final VoidCallback refresh;

  // Named covers and frames are the member’s chosen artwork, not app theme colors.
  Widget? _cover(ColorScheme colors) {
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
            : null,
    };
    if (color == null) return null;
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
    final c = theme.colorScheme;
    final milestones = {
      if (data['badge_mode'] != 'hidden')
        for (final entry in const {
          'posts': '公开帖',
          'accepted': '回答被采纳',
          'collections': '获收藏',
          'columns': '专栏',
          'projects': '作品',
        }.entries)
          if (stats[entry.key] != null) entry.value: stats[entry.key],
    };
    return ProfileBanner(
      cover: _cover(c),
      avatar: Container(
        padding: frame == null ? null : const EdgeInsets.all(3),
        decoration: frame == null
            ? null
            : BoxDecoration(
                shape: BoxShape.circle,
                border: Border.all(color: frame, width: 2),
              ),
        child: Avatar(data, size: 72),
      ),
      name: displayName(data),
      subtitle: '@$username',
      child: Column(
        children: [
          if (data['level'] != null || data['followers'] != null) ...[
            const SizedBox(height: 9),
            Wrap(
              alignment: WrapAlignment.center,
              crossAxisAlignment: WrapCrossAlignment.center,
              spacing: 12,
              runSpacing: 6,
              children: [
                if (data['level'] != null)
                  Container(
                    padding: const EdgeInsets.symmetric(
                      horizontal: 9,
                      vertical: 3,
                    ),
                    decoration: ShapeDecoration(
                      shape: const StadiumBorder(),
                      color: c.primaryContainer,
                    ),
                    child: Text(
                      'Lv.${data['level']}',
                      style: theme.textTheme.labelMedium?.copyWith(
                        color: c.onPrimaryContainer,
                        fontWeight: FontWeight.w700,
                      ),
                    ),
                  ),
                if (data['followers'] != null)
                  Text(
                    '${data['followers']} 位关注者',
                    style: theme.textTheme.labelLarge,
                  ),
              ],
            ),
          ],
          if (str(data['signature']).isNotEmpty) ...[
            const SizedBox(height: 10),
            Text(
              str(data['signature']),
              textAlign: TextAlign.center,
              style: theme.textTheme.bodyMedium?.copyWith(height: 1.55),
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
                    alignment: WrapAlignment.center,
                    spacing: 8,
                    children: [
                      FilledButton.icon(
                        style: FilledButton.styleFrom(
                          shape: const StadiumBorder(),
                        ),
                        icon: const Icon(Icons.insights),
                        label: const Text('创作数据'),
                        onPressed: () => openDiscovery(
                          context,
                          hub,
                          _Analytics(hub, hub.userId, username),
                        ),
                      ),
                      TextButton.icon(
                        onPressed: () => hub.openWeb('/me?studio=profile'),
                        icon: const Icon(Icons.open_in_new, size: 16),
                        label: const Text('管理主页'),
                      ),
                    ],
                  ),
          ),
          if (milestones.isNotEmpty) ...[
            Divider(height: 26, color: c.outlineVariant),
            Wrap(
              alignment: WrapAlignment.center,
              spacing: 16,
              runSpacing: 8,
              children: [
                for (final entry in milestones.entries)
                  Text.rich(
                    TextSpan(
                      text: '${entry.key} ',
                      children: [
                        TextSpan(
                          text: '${entry.value}',
                          style: TextStyle(
                            color: c.onSurface,
                            fontWeight: FontWeight.w700,
                          ),
                        ),
                      ],
                    ),
                    style: theme.textTheme.bodySmall?.copyWith(
                      color: c.onSurfaceVariant,
                    ),
                  ),
              ],
            ),
          ],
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
          CommunityRow(
            title: str(post['title']),
            hint: [
              for (final metric in _metrics.entries)
                '${metric.value} ${_value(post, metric.key) ?? '—'}',
            ].join(' · '),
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
