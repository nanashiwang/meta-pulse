import 'dart:async';
import 'dart:io';

import 'package:flutter/services.dart';

import 'package:material_ui/material_ui.dart';

import 'core.dart';
import 'creator.dart' show ProfileBanner;
import 'discover.dart' show CommunityRow;
import 'hub.dart';
import 'post.dart';
import 'push.dart';

class MePage extends StatelessWidget {
  const MePage({required this.hub, super.key});
  final AppHub hub;
  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final c = theme.colorScheme;
    Future<void> list(String title, String type) async {
      if (type != 'offline' &&
          type != 'history' &&
          !await hub.requireLogin(context))
        return;
      await hub.push(_LibraryPage(hub: hub, title: title, type: type));
    }

    void settings() => hub.push(_Settings(hub));
    return Scaffold(
      backgroundColor: c.surfaceContainerLow,
      appBar: AppBar(
        title: Text(
          '我的',
          style: theme.textTheme.headlineSmall?.copyWith(
            fontWeight: FontWeight.w800,
          ),
        ),
        actions: [
          IconButton(
            tooltip: '设置',
            icon: const Icon(Icons.settings_outlined),
            onPressed: settings,
          ),
        ],
      ),
      body: SafeArea(
        top: false,
        child: ListView(
          padding: const EdgeInsets.fromLTRB(16, 8, 16, 30),
          children: [
            _MyProfile(hub),
            const SizedBox(height: 12),
            _LibraryShortcuts(offlineCount: hub.offline.length, open: list),
            _Group(
              title: '创作与互动',
              children: [
                CommunityRow(
                  icon: Icons.insights_rounded,
                  title: '创作者主页与数据',
                  onTap: () async {
                    if (await hub.requireLogin(context) && context.mounted) {
                      await hub.openProfile(
                        context,
                        str(hub.user?['username']),
                      );
                    }
                  },
                ),
                CommunityRow(
                  icon: Icons.edit_note_rounded,
                  title: '我的草稿',
                  onTap: () => list('我的草稿', 'drafts'),
                ),
                CommunityRow(
                  icon: Icons.forum_outlined,
                  title: '我回过的帖',
                  onTap: () => list('我回过的帖', 'replied'),
                ),
                CommunityRow(
                  icon: Icons.auto_awesome_outlined,
                  title: '小衡阅读助手',
                  onTap: () => hub.assistant(context),
                ),
              ],
            ),
            const SizedBox(height: 12),
            _Group(
              children: [
                CommunityRow(
                  icon: Icons.notifications_none_rounded,
                  title: '消息与免打扰',
                  onTap: () => hub.push(_NotificationSettings(hub)),
                ),
                CommunityRow(
                  icon: Icons.shield_outlined,
                  title: '设置与隐私',
                  onTap: settings,
                ),
              ],
            ),
          ],
        ),
      ),
    );
  }
}

class _MyProfile extends StatelessWidget {
  const _MyProfile(this.hub);
  final AppHub hub;

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final c = theme.colorScheme;
    final user = hub.user;
    final name = str(user?['username']);
    void profile() => hub.openProfile(context, name);
    return ProfileBanner(
      avatar: user == null
          ? ClipOval(
              child: Image.asset('assets/brand.png', width: 72, height: 72),
            )
          : Avatar(user, size: 72),
      name: user == null ? '加入 METAR 社区' : displayName(user),
      subtitle: user == null ? '交流经验 · 收藏好内容' : '@$name',
      onOpen: user == null ? null : profile,
      child: Column(
        children: [
          if (user != null) ...[
            _Growth(
              key: ValueKey((hub.userId, name)),
              hub: hub,
              username: name,
            ),
            const SizedBox(height: 16),
            Row(
              children: [
                for (final (field, label) in const [
                  ('question_count', '帖子'),
                  ('answer_count', '回答'),
                  ('rank', '声望'),
                ]) ...[
                  if (field != 'question_count')
                    Container(width: 1, height: 22, color: c.outlineVariant),
                  Expanded(
                    child: Column(
                      children: [
                        Text(
                          str(user[field], '—'),
                          textAlign: TextAlign.center,
                          style: theme.textTheme.titleLarge?.copyWith(
                            fontWeight: FontWeight.w800,
                          ),
                        ),
                        Text(
                          label,
                          style: theme.textTheme.bodySmall?.copyWith(
                            color: c.onSurfaceVariant,
                          ),
                        ),
                      ],
                    ),
                  ),
                ],
              ],
            ),
          ],
          const SizedBox(height: 14),
          if (user == null)
            FilledButton(
              style: FilledButton.styleFrom(
                shape: const StadiumBorder(),
                minimumSize: const Size(152, 44),
              ),
              onPressed: () => hub.requireLogin(context),
              child: const Text('登录 / 注册'),
            )
          else
            Wrap(
              alignment: WrapAlignment.center,
              spacing: 8,
              children: [
                FilledButton.icon(
                  style: FilledButton.styleFrom(shape: const StadiumBorder()),
                  onPressed: () => hub.compose(context),
                  icon: const Icon(Icons.edit_outlined, size: 18),
                  label: const Text('写帖子'),
                ),
                TextButton.icon(
                  onPressed: profile,
                  icon: const Icon(Icons.arrow_outward_rounded, size: 17),
                  label: const Text('查看主页'),
                ),
              ],
            ),
        ],
      ),
    );
  }
}

class _LibraryShortcuts extends StatelessWidget {
  const _LibraryShortcuts({required this.offlineCount, required this.open});
  final int offlineCount;
  final void Function(String title, String type) open;

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final c = theme.colorScheme;
    return _Group(
      children: [
        Row(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            for (final (icon, label, type) in const [
              (Icons.bookmarks_rounded, '我的收藏', 'saved'),
              (Icons.history_rounded, '阅读历史', 'history'),
              (Icons.download_done_rounded, '离线阅读', 'offline'),
            ])
              Expanded(
                child: InkWell(
                  onTap: () => open(label, type),
                  child: Padding(
                    padding: const EdgeInsets.symmetric(
                      vertical: 16,
                      horizontal: 3,
                    ),
                    child: Column(
                      children: [
                        Icon(icon, size: 25, color: c.primary),
                        const SizedBox(height: 7),
                        Text(
                          label,
                          textAlign: TextAlign.center,
                          style: theme.textTheme.labelLarge?.copyWith(
                            fontWeight: FontWeight.w700,
                          ),
                        ),
                        if (type == 'offline' && offlineCount > 0)
                          Text(
                            '已保存 $offlineCount 篇',
                            textAlign: TextAlign.center,
                            style: theme.textTheme.bodySmall?.copyWith(
                              color: c.onSurfaceVariant,
                            ),
                          ),
                      ],
                    ),
                  ),
                ),
              ),
          ],
        ),
      ],
    );
  }
}

class _Group extends StatelessWidget {
  const _Group({this.title, required this.children});
  final String? title;
  final List<Widget> children;

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        if (title != null)
          Padding(
            padding: const EdgeInsets.fromLTRB(4, 20, 4, 10),
            child: Semantics(
              header: true,
              child: Text(
                title!,
                style: theme.textTheme.titleMedium?.copyWith(
                  fontWeight: FontWeight.w800,
                ),
              ),
            ),
          ),
        Material(
          color: theme.colorScheme.surface,
          clipBehavior: Clip.antiAlias,
          borderRadius: BorderRadius.circular(20),
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.stretch,
            children: children,
          ),
        ),
      ],
    );
  }
}

class _Growth extends StatefulWidget {
  const _Growth({required this.hub, required this.username, super.key});
  final AppHub hub;
  final String username;
  @override
  State<_Growth> createState() => _GrowthState();
}

class _GrowthState extends State<_Growth> {
  late final request = widget.hub.api.get('/metar/experience/profile', {
    'username': widget.username,
  });
  @override
  Widget build(BuildContext context) => FutureBuilder<dynamic>(
    future: request,
    builder: (context, snap) {
      final level = obj(obj(snap.data)['level']);
      if (level['number'] == null) return const SizedBox.shrink();
      final theme = Theme.of(context);
      final c = theme.colorScheme;
      return Container(
        margin: const EdgeInsets.only(top: 8),
        padding: const EdgeInsets.symmetric(horizontal: 10, vertical: 4),
        decoration: ShapeDecoration(
          shape: const StadiumBorder(),
          color: c.primaryContainer,
        ),
        child: Wrap(
          alignment: WrapAlignment.center,
          spacing: 5,
          crossAxisAlignment: WrapCrossAlignment.center,
          children: [
            Icon(
              Icons.workspace_premium_outlined,
              color: c.onPrimaryContainer,
              size: 16,
            ),
            Text(
              '社区成长',
              style: theme.textTheme.labelMedium?.copyWith(
                color: c.onPrimaryContainer,
              ),
            ),
            Text(
              'Lv.${numOf(level['number'])}',
              style: theme.textTheme.labelMedium?.copyWith(
                color: c.onPrimaryContainer,
                fontWeight: FontWeight.w800,
              ),
            ),
          ],
        ),
      );
    },
  );
}

class _LibraryPage extends StatefulWidget {
  const _LibraryPage({
    required this.hub,
    required this.title,
    required this.type,
  });
  final AppHub hub;
  final String title, type;
  @override
  State<_LibraryPage> createState() => _LibraryState();
}

class _LibraryState extends State<_LibraryPage> {
  AppHub get hub => widget.hub;
  String get type => widget.type;
  final List<Json> items = [];
  int page = 0;
  bool more = true, busy = false, failed = false;
  @override
  void initState() {
    super.initState();
    unawaited(load());
  }

  Future<void> load({bool reset = false}) async {
    if (busy) return;
    final owner = hub.library.scope;
    setState(() {
      failed = false;
      busy = true;
    });
    final next = reset ? 1 : page + 1;
    try {
      final List<Json> data;
      bool hasNext = false;
      if (type == 'offline') {
        data = hub.offline;
      } else if (type == 'history') {
        data = hub.history;
      } else if (type == 'drafts') {
        data = [];
        for (final key in await hub.library.drafts()) {
          if (!mounted || hub.library.scope != owner) return;
          data.add({
            'id': key,
            'title': key.startsWith('answer:')
                ? '回答草稿 · ${key.substring(7)}'
                : const {
                        'question': '日常讨论',
                        'question:help': '求助',
                        'question:tutorial': '教程',
                        'question:resource': '资源',
                        'question:project': '项目',
                        'question:poll': '投票',
                      }[key] ??
                      '帖子草稿',
          });
        }
      } else {
        final response = type == 'replied'
            ? await hub.api.get('/metar/replied-threads', {
                'page': next,
                'q': '',
              })
            : await hub.api.get('/personal/collection/page', {
                'page': next,
                'page_size': 20,
                'username': str(hub.user?['username']),
              });
        data = rows(response);
        hasNext =
            data.isNotEmpty &&
            (obj(response)['more'] == true ||
                numOf(obj(response)['count']) > next * 20);
      }
      if (!mounted || owner != hub.library.scope) return;
      setState(() {
        if (reset) items.clear();
        items.addAll(data);
        page = next;
        more = hasNext;
      });
    } catch (_) {
      if (mounted) setState(() => failed = true);
    } finally {
      if (mounted) setState(() => busy = false);
    }
  }

  Future<void> open(Json entry) async {
    final q = entry['question'] is Map ? obj(entry['question']) : entry;
    final id = str(q['question_id'], str(q['id']));
    if (type == 'drafts') {
      await hub.compose(
        context,
        questionId: id.startsWith('answer:') ? id.substring(7) : null,
        kind: id.startsWith('question:') ? id.substring(9) : null,
      );
      if (mounted) await load(reset: true);
    } else if (type == 'offline') {
      await hub.push(PostPage(hub: hub, id: id, snapshot: entry));
    } else if (validId(id)) {
      await hub.openPost(
        context,
        id,
        answerId: validId(q['answer_id']) ? str(q['answer_id']) : null,
        commentId: validId(q['comment_id']) ? str(q['comment_id']) : null,
      );
    } else {
      toast(context, '帖子已不可用');
    }
  }

  @override
  Widget build(BuildContext context) => Scaffold(
    backgroundColor: Theme.of(context).colorScheme.surfaceContainerLow,
    appBar: AppBar(
      title: Text(widget.title),
      actions: [
        if (type == 'history' && items.isNotEmpty)
          TextButton(
            onPressed: () async {
              await hub.library.clearHistory();
              if (mounted) await load(reset: true);
            },
            child: const Text('清空'),
          ),
      ],
    ),
    body: SafeArea(
      child: RefreshIndicator(
        onRefresh: () => load(reset: true),
        child: ListView.builder(
          physics: const AlwaysScrollableScrollPhysics(),
          padding: const EdgeInsets.fromLTRB(16, 8, 16, 24),
          itemCount: items.length + 1,
          itemBuilder: (context, index) {
            if (index == items.length) {
              if (busy)
                return const Center(
                  child: Padding(
                    padding: EdgeInsets.all(36),
                    child: CircularProgressIndicator(),
                  ),
                );
              if (failed) return FailureView(retry: load);
              if (items.isEmpty)
                return Padding(
                  padding: const EdgeInsets.all(38),
                  child: Text(
                    type == 'offline' ? '在帖子菜单中选择离线保存，即可在这里阅读。' : '这里还没有内容',
                    textAlign: TextAlign.center,
                  ),
                );
              return more
                  ? TextButton(onPressed: load, child: const Text('加载更多'))
                  : const SizedBox.shrink();
            }
            final entry = items[index],
                q = entry['question'] is Map ? obj(entry['question']) : entry;
            final hint = type == 'offline'
                ? '${rows(entry['answers']).length} 条回答 · ${ago(entry['saved'])}保存'
                : str(
                    entry['preview'],
                    ago(entry['seen'] ?? entry['at'] ?? entry['create_time']),
                  );
            return Padding(
              padding: const EdgeInsets.only(bottom: 10),
              child: ClipRRect(
                borderRadius: BorderRadius.circular(18),
                child: CommunityRow(
                  title: str(q['title'], '帖子'),
                  maxLines: 2,
                  hint: hint.isEmpty ? null : plain(hint),
                  icon: switch (type) {
                    'saved' => Icons.bookmark_rounded,
                    'history' => Icons.history_rounded,
                    'offline' => Icons.download_done_rounded,
                    'drafts' => Icons.edit_note_rounded,
                    _ => Icons.forum_outlined,
                  },
                  onTap: () => open(entry),
                  trailing: type == 'offline'
                      ? IconButton(
                          tooltip: '删除离线副本',
                          onPressed: () async {
                            await hub.library.removeOffline(str(q['id']));
                            if (mounted) await load(reset: true);
                          },
                          icon: const Icon(Icons.delete_outline),
                        )
                      : null,
                ),
              ),
            );
          },
        ),
      ),
    ),
  );
}

class _Preference extends StatelessWidget {
  const _Preference(this.title, this.value, this.onChanged, {this.hint});
  final String title;
  final String? hint;
  final bool value;
  final ValueChanged<bool> onChanged;

  @override
  Widget build(BuildContext context) => MergeSemantics(
    child: CommunityRow(
      title: title,
      hint: hint,
      onTap: () => onChanged(!value),
      trailing: Switch.adaptive(
        value: value,
        onChanged: onChanged,
        activeTrackColor: Theme.of(context).colorScheme.primary,
      ),
    ),
  );
}

class _Appearance extends StatelessWidget {
  const _Appearance(this.mode, this.onChanged);
  final ThemeMode mode;
  final ValueChanged<ThemeMode> onChanged;

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final c = theme.colorScheme;
    return Padding(
      padding: const EdgeInsets.fromLTRB(12, 12, 12, 0),
      child: IntrinsicHeight(
        child: Row(
          crossAxisAlignment: CrossAxisAlignment.stretch,
          spacing: 8,
          children: [
            for (final (option, label, icon) in const [
              (ThemeMode.system, '跟随系统', Icons.brightness_auto_outlined),
              (ThemeMode.light, '浅色', Icons.light_mode_outlined),
              (ThemeMode.dark, '深色', Icons.dark_mode_outlined),
            ])
              Expanded(
                child: Semantics(
                  selected: mode == option,
                  button: true,
                  child: Material(
                    color: mode == option ? c.primary : c.surfaceContainerLow,
                    borderRadius: BorderRadius.circular(15),
                    clipBehavior: Clip.antiAlias,
                    child: InkWell(
                      onTap: () => onChanged(option),
                      child: Padding(
                        padding: const EdgeInsets.symmetric(vertical: 14),
                        child: Column(
                          mainAxisAlignment: MainAxisAlignment.center,
                          children: [
                            Icon(
                              icon,
                              size: 23,
                              color: mode == option
                                  ? c.onPrimary
                                  : c.onSurfaceVariant,
                            ),
                            const SizedBox(height: 7),
                            Text(
                              label,
                              textAlign: TextAlign.center,
                              style: theme.textTheme.labelLarge?.copyWith(
                                color: mode == option
                                    ? c.onPrimary
                                    : c.onSurface,
                              ),
                            ),
                          ],
                        ),
                      ),
                    ),
                  ),
                ),
              ),
          ],
        ),
      ),
    );
  }
}

class _Settings extends StatefulWidget {
  const _Settings(this.hub);
  final AppHub hub;
  @override
  State<_Settings> createState() => _SettingsState();
}

class _SettingsState extends State<_Settings> {
  AppHub get hub => widget.hub;
  bool busy = false;
  String? _receiptKey, _lastChoice;
  Future<void> deleteAccount() async {
    final actor = hub.userId;
    String? choice;
    var agree = false;
    final confirmed = await showDialog<bool>(
      context: context,
      builder: (ctx) => StatefulBuilder(
        builder: (ctx, update) => AlertDialog(
          title: const Text('申请注销社区账号'),
          content: SingleChildScrollView(
            child: Column(
              mainAxisSize: MainAxisSize.min,
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                const Text('注销完成后将无法继续用此账号登录。请按隐私政策选择公开内容的处理方式。'),
                const SizedBox(height: 12),
                for (final value in const [
                  ('delete', '删除我的公开内容'),
                  ('anonymize', '匿名保留公开内容'),
                ])
                  ListTile(
                    contentPadding: EdgeInsets.zero,
                    leading: Icon(
                      choice == value.$1
                          ? Icons.radio_button_checked
                          : Icons.radio_button_off,
                    ),
                    title: Text(value.$2),
                    onTap: () => update(() => choice = value.$1),
                  ),
                const Text('申请会以一条私信发给社区管理员，需人工核验。可在私聊中跟进或请求取消。申请本身不会立即删除数据。'),
                CheckboxListTile(
                  contentPadding: EdgeInsets.zero,
                  controlAffinity: ListTileControlAffinity.leading,
                  title: const Text('我确认申请注销'),
                  value: agree,
                  onChanged: (v) => update(() => agree = v == true),
                ),
              ],
            ),
          ),
          actions: [
            TextButton(
              onPressed: () => Navigator.pop(ctx, false),
              child: const Text('取消'),
            ),
            FilledButton(
              onPressed: agree && choice != null
                  ? () => Navigator.pop(ctx, true)
                  : null,
              child: const Text('提交注销申请'),
            ),
          ],
        ),
      ),
    );
    if (confirmed != true || !mounted || actor != hub.userId || choice == null)
      return;
    setState(() => busy = true);
    if (_lastChoice != choice) {
      _receiptKey = requestId();
      _lastChoice = choice;
    }
    try {
      final response = obj(
        await hub.api.post('/metar/chat/command', {
          'op': 'request_closure',
          'reason': choice,
        }, key: _receiptKey),
      );
      if (!mounted || actor != hub.userId) return;
      final room = str(response['room_id']);
      if (response['ok'] != true ||
          !RegExp(r'^[1-9]\d*$').hasMatch(room) ||
          numOf(response['seq']) < 1)
        throw const ApiFailure(503, 'support', '提交未确认，请在消息中核对');
      _receiptKey = null;
      _lastChoice = null;
      toast(context, '已提交注销申请，请在私聊中跟进');
      await hub.openChat(context, roomId: room);
    } catch (e) {
      if (mounted)
        toast(
          context,
          e is ApiFailure && e.status == 429
              ? '请先在私信中核对进度，每天限提交一次。'
              : '提交未确认，请在消息中核对或按隐私政策联系管理员。',
        );
    } finally {
      if (mounted) setState(() => busy = false);
    }
  }

  @override
  Widget build(BuildContext context) => Scaffold(
    backgroundColor: Theme.of(context).colorScheme.surfaceContainerLow,
    appBar: AppBar(title: const Text('设置与隐私')),
    body: SafeArea(
      child: ListView(
        padding: const EdgeInsets.fromLTRB(16, 0, 16, 30),
        children: [
          _Group(
            title: '外观模式',
            children: [
              _Appearance(hub.theme, (mode) async {
                await hub.setTheme(mode);
                if (mounted) setState(() {});
              }),
              _Preference('紧凑信息流', hub.compact, (v) async {
                await hub.setCompact(v);
                if (mounted) setState(() {});
              }),
            ],
          ),
          _Group(
            title: '阅读与消息',
            children: [
              _Preference(
                '记录阅读历史',
                hub.library.prefs.getBool('${hub.library.scope}.noHistory') !=
                    true,
                (v) async {
                  await hub.library.prefs.setBool(
                    '${hub.library.scope}.noHistory',
                    !v,
                  );
                  if (mounted) setState(() {});
                },
                hint: '仅本机保存，用于推荐和续读。',
              ),
              CommunityRow(
                title: '清除阅读记录和推荐偏好',
                icon: Icons.cleaning_services_outlined,
                onTap: () async {
                  await hub.library.clearHistory();
                  await hub.setInterests([]);
                  if (context.mounted) toast(context, '已清除本机记录与推荐偏好');
                },
              ),
              CommunityRow(
                title: '消息与免打扰',
                icon: Icons.notifications_none_rounded,
                onTap: () => hub.push(_NotificationSettings(hub)),
              ),
            ],
          ),
          _Group(
            title: '关于社区',
            children: [
              if (Platform.isAndroid)
                CommunityRow(
                  icon: Icons.open_in_new,
                  title: '打开元衡 App',
                  hint: '仅启动已安装的应用，不传递账号或会话',
                  onTap: () async {
                    bool opened = false;
                    try {
                      opened =
                          await const MethodChannel(
                            'com.metarhub.community/local',
                          ).invokeMethod<bool>('openCompanion') ??
                          false;
                    } catch (_) {}
                    if (context.mounted && !opened)
                      toast(context, '未找到已安装的元衡 App');
                  },
                ),
              for (final doc in const [
                ('社区守则', '/guidelines'),
                ('隐私政策', '/privacy'),
                ('服务条款', '/tos'),
                ('帮助中心', '/support'),
              ])
                CommunityRow(
                  title: doc.$1,
                  trailing: Icon(
                    Icons.open_in_new,
                    size: 17,
                    color: Theme.of(context).colorScheme.onSurfaceVariant,
                  ),
                  onTap: () => hub.openWeb(doc.$2),
                ),
            ],
          ),
          if (hub.signedIn) ...[
            _Group(
              title: '账号',
              children: [
                CommunityRow(
                  icon: Icons.manage_accounts_outlined,
                  title: '申请注销社区账号',
                  hint: '联系工作人员进行身份核验',
                  onTap: busy ? null : deleteAccount,
                ),
              ],
            ),
            const SizedBox(height: 16),
            OutlinedButton(
              onPressed: busy
                  ? null
                  : () async {
                      setState(() => busy = true);
                      await hub.logout();
                    },
              child: const Text('退出登录'),
            ),
          ],
          const SizedBox(height: 22),
          Center(
            child: Text(
              'METAR 社区 · 1.1 内测版',
              style: Theme.of(context).textTheme.bodySmall?.copyWith(
                color: Theme.of(context).colorScheme.onSurfaceVariant,
              ),
            ),
          ),
        ],
      ),
    ),
  );
}

class _NotificationSettings extends StatefulWidget {
  const _NotificationSettings(this.hub);
  final AppHub hub;
  @override
  State<_NotificationSettings> createState() => _AlertState();
}

class _AlertState extends State<_NotificationSettings> {
  AppHub get hub => widget.hub;
  late bool chat = hub.alerts.chat,
      notices = hub.alerts.notices,
      quiet = hub.alerts.start >= 0;
  bool busy = false;
  Future<void> apply(bool value) async {
    if (!await hub.requireLogin(context) || !mounted) return;
    setState(() => busy = true);
    try {
      if (value) {
        await hub.alerts.enable(
          privateChat: chat,
          inbox: notices,
          from: quiet ? 22 : -1,
          to: quiet ? 8 : -1,
        );
      } else {
        await hub.alerts.disable();
      }
      if (mounted) toast(context, value ? '已更新设备提醒' : '已关闭设备提醒');
    } catch (e) {
      if (mounted) showFailure(context, e);
    } finally {
      if (mounted) setState(() => busy = false);
    }
  }

  @override
  Widget build(BuildContext context) => Scaffold(
    backgroundColor: Theme.of(context).colorScheme.surfaceContainerLow,
    appBar: AppBar(title: const Text('消息与免打扰')),
    body: SafeArea(
      child: ListView(
        padding: const EdgeInsets.fromLTRB(16, 12, 16, 30),
        children: [
          _Group(
            children: [
              _Preference('站内新消息提示', hub.showingToasts, (v) async {
                await hub.library.prefs.setBool(
                  '${hub.library.scope}.toasts',
                  v,
                );
                if (mounted) setState(() {});
              }, hint: '前台有新消息时显示简短提示，不展示私信正文。'),
            ],
          ),
          _Group(
            title: '系统推送',
            children: [
              Padding(
                padding: const EdgeInsets.all(16),
                child: Text(
                  '开启后将通过系统推送服务登记本机。锁屏提示不含昵称、帖子标题及私信内容。',
                  style: Theme.of(context).textTheme.bodyMedium?.copyWith(
                    color: Theme.of(context).colorScheme.onSurfaceVariant,
                    height: 1.6,
                  ),
                ),
              ),
              if (!DeviceAlerts.configured)
                const CommunityRow(
                  icon: Icons.info_outline,
                  title: '此内测包尚未配置系统推送',
                  hint: '应用打开时仍可查看未读消息。',
                  onTap: null,
                )
              else ...[
                _Preference('聊天消息', chat, (v) => setState(() => chat = v)),
                _Preference(
                  '论坛互动',
                  notices,
                  (v) => setState(() => notices = v),
                ),
                _Preference(
                  '夜间免打扰',
                  quiet,
                  (v) => setState(() => quiet = v),
                  hint: '北京时间 22:00 – 次日 08:00',
                ),
              ],
            ],
          ),
          if (DeviceAlerts.configured) ...[
            const SizedBox(height: 18),
            FilledButton(
              onPressed: busy ? null : () => apply(true),
              child: Text(hub.alerts.enabled ? '更新提醒设置' : '允许并开启推送'),
            ),
            if (hub.alerts.enabled)
              TextButton(
                onPressed: busy ? null : () => apply(false),
                child: const Text('关闭系统推送'),
              ),
          ],
        ],
      ),
    ),
  );
}
