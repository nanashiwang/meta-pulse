import 'dart:async';

import 'package:material_ui/material_ui.dart';

import 'chat.dart';
import 'core.dart';

class MessagesPage extends StatelessWidget {
  const MessagesPage({
    required this.hub,
    this.notifications = false,
    super.key,
  });
  final Hub hub;
  final bool notifications;

  @override
  Widget build(BuildContext context) => ChatMemberGate(
    hub: hub,
    title: '消息',
    child: _Inbox(
      hub: hub,
      key: ValueKey(notifications),
      notifications: notifications,
    ),
  );
}

class _Inbox extends StatefulWidget {
  const _Inbox({required this.hub, required this.notifications, super.key});
  final Hub hub;
  final bool notifications;
  @override
  State<_Inbox> createState() => _InboxState();
}

class _InboxState extends State<_Inbox> {
  // Pick the populated tab on first entry; later refreshes retain the reader's choice.
  late bool _notices =
      widget.notifications ||
      (hub.unreadByTab.chats == 0 && hub.unreadByTab.notices > 0);
  Hub get hub => widget.hub;

  Future<void> _newChat(String action) async {
    final account = hub.userId;
    if (action == 'blocks') {
      await Navigator.push(
        context,
        MaterialPageRoute<void>(
          builder: (_) => ChatMemberGate(
            hub: hub,
            title: '屏蔽名单',
            child: _Blocked(hub: hub),
          ),
        ),
      );
      return;
    }
    Json? peer;
    if (action == 'direct') {
      peer = await pickChatMember(context, hub);
      if (!mounted || peer == null || !hub.signedIn || account != hub.userId)
        return;
    }
    if (!mounted) return;
    final room = await Navigator.push<String>(
      context,
      MaterialPageRoute<String>(
        builder: (_) => ChatMemberGate(
          hub: hub,
          title: '新建会话',
          child: _StartRoom(hub: hub, peer: peer),
        ),
      ),
    );
    if (!mounted || room == null || !hub.signedIn || account != hub.userId)
      return;
    if (_notices) setState(() => _notices = false);
    await hub.openChat(context, roomId: room);
  }

  @override
  Widget build(BuildContext context) {
    final colors = Theme.of(context).colorScheme;
    return Scaffold(
      backgroundColor: colors.surface,
      appBar: AppBar(
        backgroundColor: colors.surface,
        scrolledUnderElevation: 0,
        centerTitle: false,
        title: const Text(
          '消息',
          style: TextStyle(fontSize: 22, fontWeight: FontWeight.w800),
        ),
        actions: [
          PopupMenuButton<String>(
            tooltip: '新建会话',
            icon: DecoratedBox(
              decoration: BoxDecoration(
                color: colors.primary,
                shape: BoxShape.circle,
              ),
              child: Padding(
                padding: const EdgeInsets.all(5),
                child: Icon(
                  Icons.add_rounded,
                  color: colors.onPrimary,
                  size: 23,
                ),
              ),
            ),
            shape: RoundedRectangleBorder(
              borderRadius: BorderRadius.circular(20),
            ),
            onSelected: _newChat,
            itemBuilder: (_) => [
              for (final (op, icon, name) in const [
                ('direct', Icons.chat_bubble_outline_rounded, '发起私聊'),
                ('group', Icons.group_add_outlined, '创建群聊'),
                ('blocks', Icons.block, '屏蔽名单'),
              ])
                PopupMenuItem(
                  value: op,
                  child: Row(
                    children: [
                      Icon(icon, size: 20),
                      const SizedBox(width: 12),
                      Flexible(child: Text(name)),
                    ],
                  ),
                ),
            ],
          ),
          const SizedBox(width: 8),
        ],
      ),
      body: SafeArea(
        top: false,
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            ListenableBuilder(
              listenable: hub,
              builder: (context, _) {
                final counts = hub.unreadByTab;
                return SegmentedButton<bool>(
                  style: SegmentedButton.styleFrom(
                    backgroundColor: colors.surface,
                    selectedBackgroundColor: colors.surface,
                    side: BorderSide.none,
                    shape: const RoundedRectangleBorder(),
                    padding: const EdgeInsets.symmetric(horizontal: 14),
                  ),
                  segments: [
                    for (final (value, title, count) in [
                      (false, '会话', counts.chats),
                      (true, '通知', counts.notices),
                    ])
                      ButtonSegment(
                        value: value,
                        label: _tab(title, count, value == _notices, colors),
                      ),
                  ],
                  showSelectedIcon: false,
                  selected: {_notices},
                  onSelectionChanged: (v) => setState(() => _notices = v.first),
                );
              },
            ),
            Expanded(
              child: _notices
                  ? _Notifications(hub: hub)
                  : _Conversations(hub: hub),
            ),
          ],
        ),
      ),
    );
  }

  Widget _tab(String title, int count, bool selected, ColorScheme colors) =>
      Column(
        mainAxisSize: MainAxisSize.min,
        children: [
          Row(
            mainAxisSize: MainAxisSize.min,
            children: [
              Flexible(
                child: Text(
                  title,
                  style: TextStyle(
                    fontWeight: selected ? FontWeight.w800 : FontWeight.w500,
                    fontSize: 17,
                    color: selected
                        ? colors.onSurface
                        : colors.onSurfaceVariant,
                  ),
                ),
              ),
              if (count > 0) ...[const SizedBox(width: 6), _UnreadCount(count)],
            ],
          ),
          const SizedBox(height: 5),
          Transform.rotate(
            angle: -.08,
            child: AnimatedContainer(
              duration: const Duration(milliseconds: 160),
              width: selected ? 22 : 0,
              height: 4,
              decoration: BoxDecoration(
                color: colors.primary,
                borderRadius: BorderRadius.circular(4),
              ),
            ),
          ),
        ],
      );
}

class _UnreadCount extends StatelessWidget {
  const _UnreadCount(this.count);
  final int count;

  @override
  Widget build(BuildContext context) => Semantics(
    label: '$count 条未读',
    excludeSemantics: true,
    child: Badge.count(
      count: count,
      maxCount: 99,
      largeSize: 18,
      textStyle: Theme.of(context).textTheme.labelSmall
          ?.copyWith(fontSize: 11, height: 1.15, fontWeight: FontWeight.w700),
    ),
  );
}

class _StartRoom extends StatefulWidget {
  const _StartRoom({required this.hub, this.peer});
  final Hub hub;
  final Json? peer;
  @override
  State<_StartRoom> createState() => _StartRoomState();
}

class _StartRoomState extends State<_StartRoom> {
  final _title = TextEditingController();
  final _members = <String, Json>{};
  bool get _group => widget.peer == null;
  bool _busy = false;
  ChatCommand? _pending;
  bool get _editable => !_busy && _pending == null;

  @override
  void dispose() {
    _title.dispose();
    super.dispose();
  }

  Future<void> _invite() async {
    final person = await pickChatMember(
      context,
      widget.hub,
      exclude: _members.keys.toSet(),
    );
    if (!mounted || person == null || !_editable) return;
    setState(() => _members[str(person['id'])] = person);
  }

  Future<void> _create() async {
    if (_busy) return;
    final title = _title.text.trim();
    if (_group && (title.isEmpty || title.runes.length > 80)) {
      toast(context, '群名称需 1 至 80 字');
      return;
    }
    final command =
        _pending ??
        ChatCommand(
          _group
              ? {
                  'op': 'group',
                  'title': title,
                  'members': _members.keys.toList(),
                }
              : {'op': 'direct', 'target': str(widget.peer?['id'])},
        );
    setState(() {
      _busy = true;
      _pending = command;
    });
    try {
      final result = await command.send(widget.hub.api);
      final id = str(result['room_id']);
      if (id.isEmpty) throw const FormatException();
      if (mounted) Navigator.pop(context, id);
    } catch (e) {
      if (!mounted) return;
      setState(() {
        _busy = false;
        if (e is ApiFailure && [400, 401, 403, 409, 429].contains(e.status))
          _pending = null;
      });
      showFailure(context, e);
    }
  }

  @override
  Widget build(BuildContext context) => Scaffold(
    appBar: AppBar(title: Text(_group ? '创建群聊' : '发起私聊')),
    body: SafeArea(
      child: ListView(
        padding: const EdgeInsets.all(16),
        children: [
          if (_group) ...[
            TextField(
              controller: _title,
              enabled: _editable,
              maxLength: 80,
              decoration: const InputDecoration(labelText: '群名称'),
            ),
            const Text('受邀成员确认后才能入群，只能查看加入后的消息。含你和待确认邀请最多 50 人。'),
            const SizedBox(height: 8),
            OutlinedButton.icon(
              onPressed: _editable && _members.length < 49 ? _invite : null,
              icon: const Icon(Icons.person_add_alt),
              label: Text('邀请成员 · ${_members.length}/49'),
            ),
            for (final p in _members.values)
              ListTile(
                leading: Avatar(p),
                title: Text(displayName(p)),
                subtitle: Text('@${p['username']}'),
                trailing: IconButton(
                  tooltip: '移除',
                  onPressed: !_editable
                      ? null
                      : () => setState(() => _members.remove(str(p['id']))),
                  icon: const Icon(Icons.close),
                ),
              ),
          ] else ...[
            ListTile(
              leading: Avatar(widget.peer, size: 44),
              title: Text(displayName(widget.peer)),
              subtitle: Text('@${widget.peer?['username']}'),
            ),
            const Text('如果你们已有私聊，将继续原来的会话。'),
          ],
          const SizedBox(height: 18),
          FilledButton(
            onPressed: _busy ? null : _create,
            child: Text(
              _busy
                  ? '请稍候…'
                  : _pending != null
                  ? '用原请求重试'
                  : _group
                  ? '创建群聊'
                  : '进入私聊',
            ),
          ),
          if (!_busy && _pending != null)
            TextButton(
              onPressed: () => setState(() => _pending = null),
              child: const Text('放弃重试'),
            ),
        ],
      ),
    ),
  );
}

class _Blocked extends StatefulWidget {
  const _Blocked({required this.hub});
  final Hub hub;
  @override
  State<_Blocked> createState() => _BlockedState();
}

class _BlockedState extends State<_Blocked> {
  List<Json>? _people;
  bool _failed = false, _busy = false;

  @override
  void initState() {
    super.initState();
    _load();
  }

  Future<void> _load() async {
    setState(() => _failed = false);
    try {
      final list = rows(await widget.hub.api.get('/metar/chat/blocks'));
      if (mounted) setState(() => _people = list);
    } catch (_) {
      if (mounted) setState(() => _failed = true);
    }
  }

  Future<void> _unblock(Json person) async {
    final ok = await chatConfirm(
      context,
      '解除屏蔽？',
      '允许${displayName(person)}与你私聊和互发群邀请。',
    );
    if (!mounted || !ok || _busy) return;
    setState(() => _busy = true);
    try {
      await ChatCommand({'op': 'unblock', 'target': str(person['id'])})
          .send(widget.hub.api);
      if (mounted)
        setState(() => _people = _people!.where((p) => p != person).toList());
    } catch (e) {
      if (mounted) showFailure(context, e);
    } finally {
      if (mounted) setState(() => _busy = false);
    }
  }

  @override
  Widget build(BuildContext context) => Scaffold(
    appBar: AppBar(title: const Text('屏蔽名单')),
    body: SafeArea(
      child: _failed
          ? FailureView(retry: _load)
          : _people == null
          ? const Center(child: CircularProgressIndicator())
          : _people!.isEmpty
          ? const Center(child: Text('暂无屏蔽成员'))
          : ListView(
              children: [
                for (final person in _people!)
                  ListTile(
                    leading: Avatar(person),
                    title: Text(displayName(person)),
                    subtitle: Text('@${person['username']}'),
                    trailing: TextButton(
                      onPressed: _busy ? null : () => _unblock(person),
                      child: const Text('解除屏蔽'),
                    ),
                  ),
              ],
            ),
    ),
  );
}

class _Conversations extends StatefulWidget {
  const _Conversations({required this.hub});
  final Hub hub;
  @override
  State<_Conversations> createState() => _ConversationsState();
}

class _ConversationsState extends ChatSurfaceState<_Conversations> {
  @override
  Hub get hub => widget.hub;
  @override
  Duration get pollInterval => const Duration(seconds: 12);
  List<Json>? _rooms;
  String _query = '';
  bool _failed = false;
  final _responding = <String>{};
  int _revision = 0;

  @override
  Future<bool> fetch() async {
    final revision = _revision;
    try {
      // The inbox pages by ID, not activity. Fetch the bounded membership
      // list (at most 100) before sorting. Dropped memberships disappear.
      final rooms = <String, Json>{};
      String before = '';
      for (var pageIndex = 0; pageIndex < 2; pageIndex++) {
        final page = obj(
          await hub.api.get('/metar/chat/inbox', {
            if (before.isNotEmpty) 'before': before,
          }),
        );
        if (!current || revision != _revision) return true;
        for (final room in rows(page['rooms'])) {
          if (room['state'] == 'active' || room['state'] == 'invited') {
            rooms[str(room['id'])] = room;
          }
        }
        final next = str(page['next']);
        if (next == before || next.isEmpty || rooms.length >= 100) break;
        if (!foreground) return true;
        before = next;
      }
      final sorted = rooms.values.toList()
        ..sort((a, b) {
          if (a['state'] != b['state']) return a['state'] == 'invited' ? -1 : 1;
          return numOf(b['updated_at']).compareTo(numOf(a['updated_at']));
        });
      setState(() {
        _rooms = sorted;
        _failed = false;
      });
      return true;
    } catch (e) {
      if (current && revision == _revision)
        setState(() {
          _failed = true;
          if (e is ApiFailure && (e.status == 401 || e.status == 403))
            _rooms = null;
        });
      return false;
    }
  }

  Future<void> _respond(Json room, bool accept) async {
    final id = str(room['id']);
    final ok = await chatConfirm(
      context,
      '${accept ? '加入' : '拒绝加入'}「${chatRoomName(room)}」？',
      accept ? '入群后只能查看之后的新消息。' : '拒绝后需要对方重新邀请才能入群。',
      confirm: accept ? '加入' : '拒绝',
    );
    if (!mounted || !current || !ok || _responding.contains(id)) return;
    setState(() => _responding.add(id));
    try {
      await ChatCommand({'op': accept ? 'accept' : 'decline', 'room_id': id})
          .send(hub.api);
      if (!mounted || !current) return;
      _revision++;
      setState(() => _rooms?.removeWhere((r) => r['id'] == id));
      updateBadge();
      if (accept) await hub.openChat(context, roomId: id);
    } catch (e) {
      if (mounted && current) showFailure(context, e);
    } finally {
      if (current) {
        setState(() => _responding.remove(id));
        unawaited(refreshNow());
      }
    }
  }

  @override
  Widget build(BuildContext context) {
    final visible = _rooms
        ?.where(
          (r) => [
            chatRoomName(r),
            obj(r['peer'])['username'],
          ].any((s) => str(s).toLowerCase().contains(_query)),
        )
        .toList();
    final colors = Theme.of(context).colorScheme;
    return RefreshIndicator(
      onRefresh: refreshNow,
      child: ListView(
        physics: const AlwaysScrollableScrollPhysics(),
        padding: const EdgeInsets.only(bottom: 24),
        children: [
          Padding(
            padding: const EdgeInsets.fromLTRB(16, 6, 16, 5),
            child: TextField(
              onChanged: (v) => setState(() => _query = v.trim().toLowerCase()),
              decoration: chatSearchDecoration(context, '搜索会话或用户名'),
            ),
          ),
          if (_query.isEmpty)
            _InboxRow(
              leading: const _ChannelIcon(Icons.forum_rounded, highlight: true),
              title: '社区大厅',
              marker: Icon(
                Icons.chevron_right_rounded,
                color: colors.onSurfaceVariant,
                size: 20,
              ),
              onTap: () => hub.openChat(context),
              children: const [Text('全体成员可见 · 按帖聊聊')],
            ),
          if (_failed) _Retry('会话暂时无法更新', refreshNow),
          if (visible == null && !_failed) const _Loading(),
          if (visible != null && visible.isEmpty && !_failed)
            _Empty(_query.isEmpty ? '暂无会话，点右上角 + 发起私聊或创建群聊' : '找不到匹配的会话'),
          for (final room in visible ?? <Json>[]) _tile(room),
        ],
      ),
    );
  }

  Widget _tile(Json room) {
    final id = str(room['id']);
    final invited = room['state'] == 'invited';
    final direct = room['kind'] == 'direct';
    final unread = numOf(room['unread']);
    final busy = _responding.contains(id);
    return _InboxRow(
      key: ValueKey(id),
      leading: direct
          ? Avatar(room['peer'], size: 44)
          : const _ChannelIcon(Icons.groups_rounded),
      title: chatRoomName(room),
      time: ago(room['updated_at']),
      marker: unread > 0 ? _UnreadCount(unread) : null,
      onTap: invited ? null : () => hub.openChat(context, roomId: id),
      children: [
        if (invited) ...[
          const Text('群聊邀请 · 确认后加入'),
          Wrap(
            spacing: 8,
            children: [
              FilledButton.tonal(
                style: FilledButton.styleFrom(
                  minimumSize: const Size(72, 34),
                  shape: const StadiumBorder(),
                ),
                onPressed: busy ? null : () => _respond(room, true),
                child: const Text('接受'),
              ),
              TextButton(
                onPressed: busy ? null : () => _respond(room, false),
                child: const Text('拒绝'),
              ),
            ],
          ),
        ] else
          Text(
            room['closed'] == true
                ? '已解散'
                : direct
                ? '私聊'
                : '群聊',
          ),
      ],
    );
  }
}

const _filters = {
  'all': '全部',
  'replies': '回复我的',
  'mentions': '提及我',
  'likes': '点赞',
  'chat': '相关聊天',
  'comments': '评论',
  'answers': '回答',
  'invites': '邀请',
  'achievement': '成就',
  'news': '科技动态',
};

class _Notifications extends StatefulWidget {
  const _Notifications({required this.hub});
  final Hub hub;
  @override
  State<_Notifications> createState() => _NotificationsState();
}

class _NotificationsState extends State<_Notifications> {
  String _filter = 'all';

  @override
  Widget build(BuildContext context) => Column(
    crossAxisAlignment: CrossAxisAlignment.start,
    children: [
      ChatFilters(
        options: _filters,
        selected: _filter,
        onSelected: (filter) => setState(() => _filter = filter),
      ),
      Expanded(
        child: _NoticeList(
          key: ValueKey(_filter),
          hub: widget.hub,
          filter: _filter,
        ),
      ),
    ],
  );
}

class _NoticeList extends StatefulWidget {
  const _NoticeList({required this.hub, required this.filter, super.key});
  final Hub hub;
  final String filter;
  @override
  State<_NoticeList> createState() => _NoticeListState();
}

/// Answer notifications and lobby notices are different stores. In particular,
/// a notice's preferred reply (seq) can precede its read boundary (through_seq).
class _NoticeListState extends ChatSurfaceState<_NoticeList> {
  @override
  Hub get hub => widget.hub;
  String get _filter => widget.filter;
  bool get _news => _filter == 'news';
  bool get _includeChat =>
      const {'all', 'chat', 'replies', 'mentions'}.contains(_filter);
  bool get _chatOnly => _filter == 'chat';
  bool get _achievements => _filter == 'achievement';
  bool get _canMarkAll => _filter == 'all' || _chatOnly || _achievements;
  @override
  Duration? get pollInterval =>
      _page > 1 || _news ? null : const Duration(seconds: 30);

  static const _size = 20;
  final _answer = <String, Json>{};
  List<Json> _topics = [];
  int _page = 0, _total = 0, _chatTotal = 0;
  // Reading one source must not discard a delayed response from the other.
  int _answerRevision = 0, _chatRevision = 0;
  bool _loading = true,
      _answerError = false,
      _chatError = false,
      _writing = false,
      _next = false;

  Future<bool> _answerPage(int page, int revision) async {
    try {
      final data = obj(
        await hub.api.get(_news ? '/question/page' : '/notification/page', {
          'page': page,
          'page_size': _size,
          if (_news) ...{
            'tag': 'news',
            'order': 'newest',
          } else ...{
            'type': _achievements ? 'achievement' : 'inbox',
            if (!_achievements) 'inbox_type': _filter,
          },
        }),
      );
      if (!current || revision != _answerRevision) return true;
      setState(() {
        if (page == 1) _answer.clear();
        for (final item in rows(data)) {
          _answer[str(item['id'])] = Json.of(item);
        }
        _page = page;
        _total = numOf(data['count']);
        _answerError = false;
      });
      return true;
    } catch (e) {
      if (current && revision == _answerRevision)
        setState(() {
          _answerError = true;
          if (e is ApiFailure && (e.status == 401 || e.status == 403))
            _answer.clear();
        });
      return false;
    }
  }

  Future<bool> _chatPage(int revision) async {
    try {
      final data = obj(await hub.api.get('/metar/chat/topic-notices'));
      if (!current || revision != _chatRevision) return true;
      setState(() {
        _topics = rows(data);
        _chatTotal = numOf(data['count']);
        _chatError = false;
      });
      return true;
    } catch (e) {
      if (current && revision == _chatRevision)
        setState(() {
          _chatError = true;
          if (e is ApiFailure && (e.status == 401 || e.status == 403)) {
            _topics = [];
            _chatTotal = 0;
          }
        });
      return false;
    }
  }

  @override
  Future<bool> fetch() async {
    if (_writing) return true;
    final next = _next;
    final ok = await Future.wait([
      if (!_chatOnly) _answerPage(next ? _page + 1 : 1, _answerRevision),
      if (_includeChat && !next) _chatPage(_chatRevision),
    ]);
    if (current)
      setState(() {
        _loading = false;
        if (next) _next = false;
      });
    return ok.every((v) => v);
  }

  List<Json> get _items {
    if (_news) return _answer.values.toList();
    final items = [
      ..._answer.values,
      for (final n in _topics)
        if (_chatOnly ||
            _filter == 'all' ||
            (_filter == 'mentions' && n['kind'] == 'mention') ||
            (_filter == 'replies' && n['kind'] == 'reply'))
          {...n, '_chat': true, 'update_time': n['created_at']},
    ];
    items.sort(
      (a, b) => numOf(b['update_time']).compareTo(numOf(a['update_time'])),
    );
    return items;
  }

  int _through(Json n) => numOf(n['through_seq'] ?? n['seq']);

  Future<void> _markTopic(int seq, [String? id]) async {
    await ChatCommand({
      'op': 'read_topic',
      'room_id': 'lobby',
      'seq': seq,
      if (id != null) 'question_id': id,
    }).send(hub.api);
  }

  Future<void> _markAll() async {
    if (_writing || !_canMarkAll) return;
    final through = _topics.fold<int>(
      0,
      (v, n) => _through(n) > v ? _through(n) : v,
    );
    final markChats = through > 0 && !_chatError;
    final markAnswer = !_chatOnly && !_answerError;
    if (!markAnswer && !markChats) return;
    final scope = [
      if (markAnswer) _achievements ? '成就' : '社区通知',
      if (markChats) '当前的聊天提醒',
    ].join('和');
    final ok = await chatConfirm(
      context,
      '全部标为已读？',
      '$scope将标为已读，不影响私聊和群聊。',
      confirm: '全部已读',
    );
    if (!mounted || !current || !ok || _writing) return;
    if (markAnswer) _answerRevision++;
    if (markChats) _chatRevision++;
    setState(() => _writing = true);
    var failed = false;
    if (markAnswer) {
      try {
        await hub.api.put('/notification/read/state/all', {
          'type': _achievements ? 'achievement' : 'inbox',
        });
        if (!current) return;
        for (final n in _answer.values) {
          n['is_read'] = true;
        }
      } catch (_) {
        failed = true;
      }
    }
    if (!current) return;
    if (markChats) {
      try {
        await _markTopic(through);
        if (!current) return;
        _topics = _topics.where((n) => _through(n) > through).toList();
        _chatTotal = _topics.length;
      } catch (_) {
        failed = true;
      }
    }
    if (!mounted || !current) return;
    setState(() => _writing = false);
    if (failed) toast(context, '部分已读操作未完成，请刷新后重试');
    updateBadge();
    unawaited(refreshNow());
  }

  Future<void> _read(Json item) async {
    if (_writing || item['is_read'] == true || !current) return;
    final chat = item['_chat'] == true;
    final id = str(item[chat ? 'question_id' : 'id']);
    if (!validId(id)) return;
    if (chat) {
      _chatRevision++;
    } else {
      _answerRevision++;
    }
    setState(() => _writing = true);
    try {
      if (chat) {
        await _markTopic(_through(item), id);
        if (!current) return;
        _topics.removeWhere(
          (n) => str(n['question_id']) == id && _through(n) <= _through(item),
        );
        if (_chatTotal > 0) _chatTotal--;
      } else {
        await hub.api.put('/notification/read/state', {'id': id});
        if (!current) return;
        _answer[id]?['is_read'] = true;
      }
      updateBadge();
    } catch (e) {
      if (mounted && foreground) showFailure(context, e);
    } finally {
      if (current) setState(() => _writing = false);
    }
  }

  Future<void> _open(Json n) async {
    if (_news) {
      if (validId(n['id'])) await hub.openPost(context, str(n['id']));
      return;
    }
    if (_writing) return;
    unawaited(_read(n));
    if (n['_chat'] == true) {
      if (validId(n['question_id'])) {
        await hub.openPost(
          context,
          str(n['question_id']),
          chatSeq: numOf(n['seq']),
        );
      }
      return;
    }
    final ref = obj(n['object_info']);
    final map = obj(ref['object_map']);
    final type = str(ref['object_type']);
    final id = str(ref['object_id']);
    final q = type == 'question' ? id : str(map['question']);
    final a = type == 'answer' ? id : str(map['answer']);
    final c = type == 'comment' ? str(map['comment'], id) : '';
    if (validId(q)) {
      await hub.openPost(
        context,
        q,
        answerId: validId(a) ? a : null,
        commentId: validId(c) ? c : null,
      );
    } else {
      final username = str(obj(n['user_info'])['username']);
      final (name, action) = _headline(n);
      await showDialog<void>(
        context: context,
        builder: (ctx) => AlertDialog(
          scrollable: true,
          title: Text(name == null ? action : '$name $action'),
          content: Text(plain(ref['title'])),
          actions: [
            if (username.isNotEmpty)
              TextButton(
                onPressed: () {
                  Navigator.pop(ctx);
                  hub.openProfile(context, username);
                },
                child: const Text('个人主页'),
              ),
            TextButton(
              onPressed: () => Navigator.pop(ctx),
              child: const Text('关闭'),
            ),
          ],
        ),
      );
    }
  }

  (String?, String) _headline(Json n) {
    if (_news) return (null, plain(n['title']));
    if (n['_chat'] == true) {
      final action = switch (n['kind']) {
        'mention' => '在聊天中提到了你',
        'reply' => '在聊天中回复了你',
        'share' => '分享了你的帖子',
        _ => '参与了你订阅的讨论',
      };
      return (str(n['sender'], '社区成员'), action);
    }
    final action = plain(n['notification_action']);
    return (
      n['user_info'] == null ? null : displayName(n['user_info']),
      action.isEmpty ? (_achievements ? '社区成就' : '社区通知') : action,
    );
  }

  @override
  Widget build(BuildContext context) {
    final items = _items;
    final hasMore = _page * _size < _total;
    return RefreshIndicator(
      onRefresh: refreshNow,
      child: ListView.builder(
        padding: const EdgeInsets.only(bottom: 24),
        physics: const AlwaysScrollableScrollPhysics(),
        itemCount: items.length + 2,
        itemBuilder: (context, i) {
          if (i == 0)
            return Column(
              children: [
                if (_canMarkAll &&
                    items.isNotEmpty &&
                    ((!_chatOnly && !_answerError) ||
                        (_topics.isNotEmpty && !_chatError)))
                  Row(
                    children: [
                      const SizedBox(width: 16),
                      Expanded(
                        child: Text(
                          _chatOnly
                              ? '$_chatTotal 个未读话题'
                              : _achievements
                              ? '我的成就'
                              : '最近通知',
                          style: TextStyle(
                            fontSize: 13,
                            color: Theme.of(context)
                                .colorScheme
                                .onSurfaceVariant,
                          ),
                        ),
                      ),
                      TextButton.icon(
                        onPressed: _writing ? null : _markAll,
                        icon: const Icon(Icons.done_all_rounded, size: 17),
                        label: const Text(
                          '全部已读',
                          style: TextStyle(fontSize: 13),
                        ),
                      ),
                      const SizedBox(width: 6),
                    ],
                  ),
                if (_answerError)
                  _Retry(_news ? '动态暂不可用' : '社区通知暂不可用', refreshNow),
                if (_chatError) _Retry('聊天提醒暂不可用', refreshNow),
                if (items.isEmpty && _loading) const _Loading(),
                if (items.isEmpty && !_loading && !_answerError && !_chatError)
                  _Empty(
                    _news
                        ? '暂无科技动态'
                        : _chatOnly
                        ? '暂无未读的聊天提醒'
                        : '暂无通知',
                  ),
              ],
            );
          if (i == items.length + 1)
            return Column(
              children: [
                if (_includeChat && _chatTotal > _topics.length)
                  const Padding(
                    padding: EdgeInsets.all(12),
                    child: Text('显示最近 20 个话题，阅读后下拉刷新可查看更早提醒'),
                  ),
                if (hasMore)
                  TextButton(
                    onPressed: _next || _writing
                        ? null
                        : () {
                            setState(() => _next = true);
                            unawaited(refreshNow());
                          },
                    child: Text(_next ? '加载中…' : '加载更多'),
                  ),
              ],
            );
          return _tile(items[i - 1]);
        },
      ),
    );
  }

  Widget _tile(Json n) {
    final chat = n['_chat'] == true;
    final ref = obj(n['object_info']);
    final map = obj(ref['object_map']);
    final title = plain(
      _news
          ? n['description']
          : chat
          ? n['title']
          : ref['title'],
    );
    final preview = plain(map['comment_preview'] ?? map['answer_preview']);
    final unread = !_news && n['is_read'] != true;
    final colors = Theme.of(context).colorScheme;
    final (name, action) = _headline(n);
    return _InboxRow(
      leading: _news
          ? const _ChannelIcon(Icons.newspaper_rounded)
          : chat
          ? Avatar({'display_name': name}, size: 44)
          : n['user_info'] != null
          ? Avatar(n['user_info'], size: 44)
          : const _ChannelIcon(Icons.notifications_rounded),
      title: name ?? action,
      time: ago(n['update_time'] ?? n['created_at']),
      marker: unread
          ? Semantics(
              label: '未读',
              child: Badge(backgroundColor: colors.primary, smallSize: 8),
            )
          : null,
      onTap: () => _open(n),
      onLongPress: unread ? () => _read(n) : null,
      children: [
        if (name != null)
          Text(action, maxLines: 2, overflow: TextOverflow.ellipsis),
        if (preview.isNotEmpty)
          Padding(
            padding: const EdgeInsets.only(top: 5),
            child: Text(
              preview,
              maxLines: 2,
              overflow: TextOverflow.ellipsis,
              style: TextStyle(
                fontSize: 15,
                height: 1.5,
                color: colors.onSurface,
              ),
            ),
          ),
        if (title.isNotEmpty)
          Padding(
            padding: const EdgeInsets.only(top: 6),
            child: ChatQuote(title),
          ),
      ],
    );
  }
}

class _ChannelIcon extends StatelessWidget {
  const _ChannelIcon(this.icon, {this.highlight = false});
  final IconData icon;
  final bool highlight;

  @override
  Widget build(BuildContext context) {
    final colors = Theme.of(context).colorScheme;
    return Container(
      width: 44,
      height: 44,
      decoration: BoxDecoration(
        shape: BoxShape.circle,
        color: highlight ? colors.primary : colors.primaryContainer,
      ),
      child: Icon(
        icon,
        color: highlight ? colors.onPrimary : colors.primary,
        size: 23,
      ),
    );
  }
}

class _InboxRow extends StatelessWidget {
  const _InboxRow({
    super.key,
    required this.leading,
    required this.title,
    this.time = '',
    this.marker,
    this.onTap,
    this.onLongPress,
    required this.children,
  });

  final Widget leading;
  final String title, time;
  final Widget? marker;
  final VoidCallback? onTap, onLongPress;
  final List<Widget> children;

  Widget _heading(ColorScheme colors) => Row(
    children: [
      Expanded(
        child: Wrap(
          alignment: WrapAlignment.spaceBetween,
          crossAxisAlignment: WrapCrossAlignment.center,
          spacing: 8,
          children: [
            Text(
              title,
              maxLines: 2,
              overflow: TextOverflow.ellipsis,
              style: TextStyle(
                fontSize: 16,
                height: 1.4,
                color: colors.onSurface,
                fontWeight: FontWeight.w600,
              ),
            ),
            if (time.isNotEmpty)
              Text(time, style: const TextStyle(fontSize: 12)),
          ],
        ),
      ),
      if (marker != null) ...[const SizedBox(width: 8), marker!],
    ],
  );

  @override
  Widget build(BuildContext context) {
    final colors = Theme.of(context).colorScheme;
    return InkWell(
      onTap: onTap,
      onLongPress: onLongPress,
      child: Padding(
        padding: const EdgeInsets.fromLTRB(16, 14, 16, 0),
        child: Row(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            leading,
            const SizedBox(width: 12),
            Expanded(
              child: Container(
                padding: const EdgeInsets.only(bottom: 14),
                decoration: BoxDecoration(
                  border: Border(
                    bottom: BorderSide(color: colors.outlineVariant, width: .5),
                  ),
                ),
                child: DefaultTextStyle.merge(
                  style: TextStyle(
                    color: colors.onSurfaceVariant,
                    fontSize: 13,
                    height: 1.5,
                  ),
                  child: Column(
                    crossAxisAlignment: CrossAxisAlignment.start,
                    children: [
                      _heading(colors),
                      const SizedBox(height: 2),
                      ...children,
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
}

class _Retry extends StatelessWidget {
  const _Retry(this.text, this.retry);
  final String text;
  final VoidCallback retry;
  @override
  Widget build(BuildContext context) => ListTile(
    title: Text(text),
    trailing: TextButton(onPressed: retry, child: const Text('重试')),
  );
}

class _Loading extends StatelessWidget {
  const _Loading();
  @override
  Widget build(BuildContext context) => const Padding(
    padding: EdgeInsets.all(30),
    child: Center(child: CircularProgressIndicator()),
  );
}

class _Empty extends StatelessWidget {
  const _Empty(this.text);
  final String text;
  @override
  Widget build(BuildContext context) => Padding(
    padding: const EdgeInsets.all(32),
    child: Text(
      text,
      textAlign: TextAlign.center,
      style: TextStyle(color: Theme.of(context).colorScheme.onSurfaceVariant),
    ),
  );
}
