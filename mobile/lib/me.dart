import 'dart:async';
import 'dart:io';

import 'package:flutter/services.dart';

import 'package:material_ui/material_ui.dart';

import 'core.dart';
import 'hub.dart';
import 'post.dart';
import 'push.dart';

class MePage extends StatelessWidget {
  const MePage({required this.hub, super.key});
  final AppHub hub;
  @override
  Widget build(BuildContext context) {
    final c = Theme.of(context).colorScheme;
    final user = hub.user;
    final name = str(user?['username']);
    Future<void> list(String title, String type) async {
      if (type != 'offline' &&
          type != 'history' &&
          !await hub.requireLogin(context))
        return;
      await hub.push(_LibraryPage(hub: hub, title: title, type: type));
    }

    Widget entry(
      IconData icon,
      String title,
      VoidCallback tap, {
      String? hint,
    }) => ListTile(
      leading: Icon(icon, color: c.primary),
      title: Text(title),
      subtitle: hint == null ? null : Text(hint),
      trailing: const Icon(Icons.chevron_right_rounded, size: 21),
      onTap: tap,
    );
    return Scaffold(
      appBar: AppBar(
        title: const Text('我的'),
        actions: [
          IconButton(
            tooltip: '设置',
            icon: const Icon(Icons.settings_outlined),
            onPressed: () => hub.push(_Settings(hub)),
          ),
        ],
      ),
      body: SafeArea(
        top: false,
        child: ListView(
          padding: const EdgeInsets.fromLTRB(16, 8, 16, 30),
          children: [
            DecoratedBox(
              decoration: BoxDecoration(
                gradient: LinearGradient(
                  colors: [c.primaryContainer, c.surfaceContainerHigh],
                  begin: Alignment.topLeft,
                  end: Alignment.bottomRight,
                ),
                borderRadius: BorderRadius.circular(23),
              ),
              child: Padding(
                padding: const EdgeInsets.all(20),
                child: Column(
                  children: [
                    Row(
                      children: [
                        if (user != null)
                          Avatar(user, size: 58)
                        else
                          ClipRRect(
                            borderRadius: BorderRadius.circular(15),
                            child: Image.asset(
                              'assets/brand.png',
                              width: 54,
                              height: 54,
                            ),
                          ),
                        const SizedBox(width: 14),
                        Expanded(
                          child: Column(
                            crossAxisAlignment: CrossAxisAlignment.start,
                            children: [
                              Text(
                                user != null
                                    ? displayName(user)
                                    : '加入 METAR 社区',
                                maxLines: 2,
                                overflow: TextOverflow.ellipsis,
                                style: Theme.of(context).textTheme.titleLarge
                                    ?.copyWith(fontWeight: FontWeight.bold),
                              ),
                              const SizedBox(height: 4),
                              Text(
                                user != null ? '@$name' : '交流经验 · 收藏好内容',
                                style: TextStyle(color: c.onSurfaceVariant),
                              ),
                            ],
                          ),
                        ),
                        if (user != null)
                          IconButton(
                            tooltip: '查看主页',
                            icon: const Icon(Icons.arrow_outward),
                            onPressed: () => hub.openProfile(context, name),
                          ),
                      ],
                    ),
                    const SizedBox(height: 20),
                    if (user != null)
                      Row(
                        children: [
                          for (final item in const [
                            ('question_count', '帖子'),
                            ('answer_count', '回答'),
                            ('rank', '声望'),
                          ])
                            Expanded(
                              child: Column(
                                children: [
                                  Text(
                                    str(user[item.$1], '—'),
                                    style: Theme.of(context)
                                        .textTheme
                                        .titleLarge
                                        ?.copyWith(fontWeight: FontWeight.bold),
                                  ),
                                  Text(item.$2),
                                ],
                              ),
                            ),
                        ],
                      )
                    else
                      SizedBox(
                        width: double.infinity,
                        child: FilledButton(
                          onPressed: () => hub.requireLogin(context),
                          child: const Text('登录 / 注册'),
                        ),
                      ),
                  ],
                ),
              ),
            ),
            if (user != null) ...[
              const SizedBox(height: 10),
              _Growth(hub: hub, username: name),
            ],
            const SizedBox(height: 16),
            Card(
              child: Column(
                children: [
                  entry(
                    Icons.bookmarks_outlined,
                    '我的收藏',
                    () => list('我的收藏', 'saved'),
                  ),
                  entry(
                    Icons.history_rounded,
                    '阅读历史',
                    () => list('阅读历史', 'history'),
                  ),
                  entry(
                    Icons.download_done_outlined,
                    '离线阅读',
                    () => list('离线阅读', 'offline'),
                    hint: hub.offline.isEmpty
                        ? null
                        : '已保存 ${hub.offline.length} 篇',
                  ),
                  entry(
                    Icons.forum_outlined,
                    '我回过的帖',
                    () => list('我回过的帖', 'replied'),
                  ),
                ],
              ),
            ),
            const SizedBox(height: 14),
            Card(
              child: Column(
                children: [
                  entry(Icons.insights_outlined, '创作者主页与数据', () async {
                    if (await hub.requireLogin(context) && context.mounted) {
                      await hub.openProfile(
                        context,
                        str(hub.user?['username']),
                      );
                    }
                  }),
                  entry(
                    Icons.edit_note_outlined,
                    '我的草稿',
                    () => list('我的草稿', 'drafts'),
                  ),
                  entry(
                    Icons.auto_awesome_outlined,
                    '小衡阅读助手',
                    () => hub.assistant(context),
                  ),
                  entry(
                    Icons.notifications_none_rounded,
                    '消息与免打扰',
                    () => hub.push(_NotificationSettings(hub)),
                  ),
                  entry(
                    Icons.shield_outlined,
                    '设置与隐私',
                    () => hub.push(_Settings(hub)),
                  ),
                ],
              ),
            ),
          ],
        ),
      ),
    );
  }
}

class _Growth extends StatefulWidget {
  const _Growth({required this.hub, required this.username});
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
      return Card(
        child: ListTile(
          leading: const Icon(Icons.workspace_premium_outlined),
          title: const Text('社区成长'),
          trailing: Text(
            'Lv.${numOf(level['number'])}',
            style: Theme.of(context).textTheme.titleMedium,
          ),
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
          padding: const EdgeInsets.only(bottom: 24),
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
            return ListTile(
              title: Text(
                str(q['title'], '帖子'),
                maxLines: 2,
                overflow: TextOverflow.ellipsis,
              ),
              subtitle: hint.isEmpty
                  ? null
                  : Text(
                      plain(hint),
                      maxLines: 2,
                      overflow: TextOverflow.ellipsis,
                    ),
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
                  : const Icon(Icons.chevron_right, size: 20),
            );
          },
        ),
      ),
    ),
  );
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
    appBar: AppBar(title: const Text('设置与隐私')),
    body: SafeArea(
      child: ListView(
        padding: const EdgeInsets.all(12),
        children: [
          const ListTile(title: Text('外观模式')),
          Center(
            child: SegmentedButton<ThemeMode>(
              segments: const [
                ButtonSegment(value: ThemeMode.system, label: Text('跟随系统')),
                ButtonSegment(value: ThemeMode.light, label: Text('浅色')),
                ButtonSegment(value: ThemeMode.dark, label: Text('深色')),
              ],
              selected: {hub.theme},
              showSelectedIcon: false,
              onSelectionChanged: (v) async {
                await hub.setTheme(v.first);
                if (mounted) setState(() {});
              },
            ),
          ),
          SwitchListTile(
            title: const Text('紧凑信息流'),
            value: hub.compact,
            onChanged: (v) async {
              await hub.setCompact(v);
              if (mounted) setState(() {});
            },
          ),
          SwitchListTile(
            title: const Text('记录阅读历史'),
            subtitle: const Text('仅本机保存，用于推荐和续读。'),
            value:
                hub.library.prefs.getBool('${hub.library.scope}.noHistory') !=
                true,
            onChanged: (v) async {
              await hub.library.prefs.setBool(
                '${hub.library.scope}.noHistory',
                !v,
              );
              if (mounted) setState(() {});
            },
          ),
          ListTile(
            title: const Text('清除阅读记录和推荐偏好'),
            onTap: () async {
              await hub.library.clearHistory();
              await hub.setInterests([]);
              if (context.mounted) toast(context, '已清除本机记录与推荐偏好');
            },
          ),
          const Divider(),
          ListTile(
            title: const Text('消息与免打扰'),
            trailing: const Icon(Icons.chevron_right),
            onTap: () => hub.push(_NotificationSettings(hub)),
          ),
          if (Platform.isAndroid)
            ListTile(
              leading: const Icon(Icons.open_in_new),
              title: const Text('打开元衡 App'),
              subtitle: const Text('仅启动已安装的应用，不传递账号或会话'),
              onTap: () async {
                bool opened = false;
                try {
                  opened =
                      await const MethodChannel('com.metarhub.community/local')
                          .invokeMethod<bool>('openCompanion') ??
                      false;
                } catch (_) {}
                if (context.mounted && !opened) toast(context, '未找到已安装的元衡 App');
              },
            ),
          for (final doc in const [
            ('社区守则', '/guidelines'),
            ('隐私政策', '/privacy'),
            ('服务条款', '/tos'),
            ('帮助中心', '/support'),
          ])
            ListTile(
              title: Text(doc.$1),
              trailing: const Icon(Icons.open_in_new, size: 18),
              onTap: () => hub.openWeb(doc.$2),
            ),
          if (hub.signedIn) ...[
            ListTile(
              title: const Text('申请注销社区账号'),
              subtitle: const Text('联系工作人员进行身份核验'),
              onTap: busy ? null : deleteAccount,
            ),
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
          const Center(child: Text('METAR 社区  ·  1.0 内测版')),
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
    appBar: AppBar(title: const Text('消息与免打扰')),
    body: SafeArea(
      child: ListView(
        padding: const EdgeInsets.all(12),
        children: [
          SwitchListTile(
            title: const Text('站内新消息提示'),
            subtitle: const Text('前台有新消息时显示简短提示，不展示私信正文。'),
            value: hub.showingToasts,
            onChanged: (v) async {
              await hub.library.prefs.setBool('${hub.library.scope}.toasts', v);
              if (mounted) setState(() {});
            },
          ),
          const Divider(),
          const ListTile(
            title: Text('系统推送'),
            subtitle: Text('开启后将通过系统推送服务登记本机。锁屏提示不含昵称、帖子标题及私信内容。'),
          ),
          if (!DeviceAlerts.configured)
            const Card(
              child: ListTile(
                leading: Icon(Icons.info_outline),
                title: Text('此内测包尚未配置系统推送'),
                subtitle: Text('应用打开时仍可查看未读消息。'),
              ),
            )
          else ...[
            SwitchListTile(
              title: const Text('聊天消息'),
              value: chat,
              onChanged: (v) => setState(() => chat = v),
            ),
            SwitchListTile(
              title: const Text('论坛互动'),
              value: notices,
              onChanged: (v) => setState(() => notices = v),
            ),
            SwitchListTile(
              title: const Text('夜间免打扰'),
              subtitle: const Text('北京时间 22:00 – 次日 08:00'),
              value: quiet,
              onChanged: (v) => setState(() => quiet = v),
            ),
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
