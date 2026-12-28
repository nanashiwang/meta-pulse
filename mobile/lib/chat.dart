import 'dart:async';

import 'package:material_ui/material_ui.dart';
import 'package:flutter/services.dart';

import 'core.dart';

/// Keep the exact body and key together until the server confirms delivery.
/// No commands, drafts or chat history are written to the device.
class ChatCommand {
  ChatCommand(Json data) : body = Map.unmodifiable(data), key = requestId();

  final Json body;
  final String key;

  Future<Json> send(Api api) async {
    final result = obj(await api.post('/metar/chat/command', body, key: key));
    if (result['ok'] != true) throw const FormatException();
    return result;
  }
}

String chatRoomName(Json room) => room['kind'] == 'direct'
    ? displayName(room['peer'])
    : str(room['title'], '群聊');

Future<bool> chatConfirm(
  BuildContext context,
  String title,
  String detail, {
  String confirm = '确定',
}) async {
  return await showDialog<bool>(
        context: context,
        builder: (ctx) => AlertDialog(
          scrollable: true,
          title: Text(title),
          content: Text(detail),
          actions: [
            TextButton(
              onPressed: () => Navigator.pop(ctx),
              child: const Text('取消'),
            ),
            FilledButton(
              onPressed: () => Navigator.pop(ctx, true),
              child: Text(confirm),
            ),
          ],
        ),
      ) ??
      false;
}

class ChatMemberGate extends StatelessWidget {
  const ChatMemberGate({
    super.key,
    required this.hub,
    required this.title,
    required this.child,
  });
  final Hub hub;
  final String title;
  final Widget child;

  @override
  Widget build(BuildContext context) => ListenableBuilder(
    listenable: hub,
    builder: (context, _) => hub.signedIn
        ? KeyedSubtree(key: ValueKey((hub, hub.userId)), child: child)
        : Scaffold(
            appBar: AppBar(title: Text(title)),
            body: Center(
              child: FilledButton.icon(
                icon: const Icon(Icons.login),
                label: const Text('登录后查看消息'),
                onPressed: () => hub.requireLogin(context),
              ),
            ),
          ),
  );
}

/// A single non-overlapping poll per visible route. TickerMode also covers
/// tabs retained in the shell; isCurrent covers pushed routes and dialogs.
abstract class ChatSurfaceState<T extends StatefulWidget> extends State<T>
    with WidgetsBindingObserver {
  Hub get hub;
  Duration? get pollInterval;
  Future<bool> fetch();

  late final String account;
  bool _active = false, _visible = false, _busy = false, _again = false;
  Timer? _timer;
  int _failures = 0;
  bool _badgePending = false;

  bool get current => mounted && hub.signedIn && hub.userId == account;
  bool get foreground => current && _active && _visible;

  @override
  void initState() {
    super.initState();
    account = hub.userId;
    final binding = WidgetsBinding.instance;
    _active =
        binding.lifecycleState == null ||
        binding.lifecycleState == AppLifecycleState.resumed;
    binding.addObserver(this);
  }

  @override
  void didChangeDependencies() {
    super.didChangeDependencies();
    final visible =
        TickerMode.valuesOf(context).enabled &&
        (ModalRoute.isCurrentOf(context) ?? true);
    if (visible != _visible) {
      _visible = visible;
      _schedule(Duration.zero);
    }
  }

  @override
  void didChangeAppLifecycleState(AppLifecycleState state) {
    _active = state == AppLifecycleState.resumed;
    _schedule(Duration.zero);
  }

  void _schedule(Duration? delay) {
    _timer?.cancel();
    if (foreground && delay != null) _timer = Timer(delay, refreshNow);
  }

  Future<void> refreshNow() async {
    if (!foreground) return;
    if (_badgePending) updateBadge();
    if (_busy) {
      _again = true;
      return;
    }
    _timer?.cancel();
    _busy = true;
    try {
      final ok = await fetch();
      _failures = ok ? 0 : (_failures + 1).clamp(0, 4).toInt();
    } finally {
      _busy = false;
      if (foreground) {
        var delay = pollInterval;
        if (_again) {
          delay = Duration.zero;
        } else if (delay != null && _failures > 0) {
          delay = Duration(
            seconds: (3 << _failures).clamp(delay.inSeconds, 30).toInt(),
          );
        }
        _schedule(delay);
      }
      _again = false;
    }
  }

  void updateBadge() {
    _badgePending = !foreground;
    if (!_badgePending)
      unawaited(hub.refreshUnread().catchError((Object _) {}));
  }

  @override
  void dispose() {
    WidgetsBinding.instance.removeObserver(this);
    _timer?.cancel();
    super.dispose();
  }
}

class ChatPage extends StatelessWidget {
  const ChatPage({
    required this.hub,
    this.roomId = 'lobby',
    this.questionId,
    super.key,
  });
  final Hub hub;
  final String roomId;
  final String? questionId;

  @override
  Widget build(BuildContext context) {
    final question = roomId == 'lobby' ? str(questionId).trim() : '';
    return ChatMemberGate(
      hub: hub,
      title: roomId == 'lobby' ? '社区大厅' : '聊天',
      child: _Room(
        key: ValueKey((roomId, question)),
        hub: hub,
        id: roomId,
        question: question,
      ),
    );
  }
}

class _Room extends StatefulWidget {
  const _Room({
    super.key,
    required this.hub,
    required this.id,
    required this.question,
  });
  final Hub hub;
  final String id, question;

  @override
  State<_Room> createState() => _RoomState();
}

class _RoomState extends ChatSurfaceState<_Room> {
  @override
  Hub get hub => widget.hub;
  bool get _lobby => widget.id == 'lobby';
  bool get _linked => widget.question.isNotEmpty;
  bool get _closed => _room?['closed'] == true;
  int get _limit => _lobby ? 500 : 4000;
  final _text = TextEditingController();
  final _focus = FocusNode();
  final _scroll = ScrollController();
  final _messages = <int, Json>{};
  Json? _room, _topic;
  int? _cursor, _reply, _before, _frozenTail;
  int _tail = 0, _read = 0, _speakers = 0;
  int _generation = 0, _quietPolls = 0;
  bool _hasDraft = false;
  bool _more = false, _older = false, _catchingUp = false, _reading = false;
  bool _sending = false, _acting = false, _uploading = false, _denied = false;
  String? _error, _search;
  static const _searchBatch = 5;
  int _pagesLeft = 0, _searchRun = 0;
  ChatCommand? _pending;
  bool get _locked => _pending != null || _uploading;
  bool get _bottom => _scroll.hasClients && _scroll.position.pixels <= 12;

  @override
  Duration? get pollInterval {
    if (_denied) return null;
    if (_catchingUp) return const Duration(milliseconds: 180);
    if (!_lobby || _hasDraft || _quietPolls < 4)
      return const Duration(seconds: 3);
    return Duration(seconds: _quietPolls < 8 ? 6 : 12);
  }

  @override
  void initState() {
    super.initState();
    _scroll.addListener(_onScroll);
    // Rebuild for the draft/exit guard, not on each keystroke. This also
    // catches programmatic edits made by the emoji and image controls.
    _text.addListener(() {
      if (_text.text.isNotEmpty != _hasDraft) {
        setState(() => _hasDraft = _text.text.isNotEmpty);
      }
    });
  }

  @override
  void dispose() {
    _scroll.dispose();
    _focus.dispose();
    _text.dispose();
    super.dispose();
  }

  // The API has no transport cancellation. Invalidate the in-flight page and
  // stop queuing more; a late denial must still clear the room below.
  void _stopSearchBatch() {
    _searchRun++;
    _pagesLeft = 0;
  }

  void _changeSearch(String? value) {
    setState(() {
      _stopSearchBatch();
      _search = value?.trim().toLowerCase();
    });
  }

  @override
  void didChangeDependencies() {
    super.didChangeDependencies();
    if (!foreground) _stopSearchBatch();
  }

  @override
  void didChangeAppLifecycleState(AppLifecycleState state) {
    super.didChangeAppLifecycleState(state);
    if (!foreground && _pagesLeft > 0) setState(_stopSearchBatch);
  }

  void _clear() {
    _stopSearchBatch();
    _generation++;
    _quietPolls = 0;
    _room = _topic = null;
    _messages.clear();
    _cursor = _before = _reply = _frozenTail = null;
    _tail = _read = 0;
    _older = _more = _catchingUp = false;
    _pending = null;
    _search = null;
    _text.clear();
  }

  @override
  Future<bool> fetch() async {
    final generation = _generation;
    final run = _pagesLeft > 0 ? _searchRun : null;
    final before = _older || run != null ? _before : null;
    final history = before != null;
    final delta = !history && _cursor != null;
    try {
      final data = obj(
        await hub.api.get('/metar/chat/messages', {
          'room_id': widget.id,
          if (_linked) 'question_id': widget.question,
          if (history) 'before': before,
          if (delta) 'version': _cursor,
        }),
      );
      if (!current || generation != _generation) return true;
      final room = obj(data['room']);
      if (str(room['id']) != widget.id ||
          room['state'] != 'active' ||
          (room['kind'] == 'lobby') != _lobby ||
          (_linked && obj(data['topic']).isEmpty)) {
        setState(() {
          _clear();
          _denied = true;
          _error = '此会话暂不可用';
        });
        return false;
      }
      // A re-invitation starts a different history window even in the same room.
      if (_room != null && _room!['since_seq'] != room['since_seq']) {
        final searching = _search != null;
        setState(() {
          _clear();
          // Do not turn a search into a read receipt for the new membership.
          if (searching) _search = '';
        });
        unawaited(refreshNow());
        return true;
      }
      if (run != null && (run != _searchRun || !foreground)) return true;
      final batch = rows(data['messages']);
      // History is ascending with a strict exclusive upper bound. Never
      // advance on a repeated / invalid page or use its live version cursor.
      if (history) {
        var previous = numOf(room['since_seq']) - 1;
        for (final message in batch) {
          final seq = numOf(message['seq']);
          if (seq <= previous || seq <= 0 || seq >= before) {
            throw const FormatException();
          }
          previous = seq;
        }
      }
      setState(() {
        _denied = false;
        _error = null;
        _room = room;
        _topic = obj(data['topic']);
        _speakers = numOf(data['speakers']);
        _quietPolls = delta && batch.isEmpty ? _quietPolls + 1 : 0;
        if (!history) {
          _cursor = numOf(data['cursor'] ?? room['version']);
          _catchingUp = delta && data['has_more'] == true;
        }
        if (!delta) {
          _more = data['has_more'] == true && batch.isNotEmpty;
          if (batch.isNotEmpty) _before = numOf(batch.first['seq']);
        }
        if (!history && _tail > 0 && !_bottom && _search == null) {
          _frozenTail ??= _tail;
        }
        for (final m in batch) {
          final seq = numOf(m['seq']);
          // An old recall in a version page must not skip intervening history.
          if (seq < numOf(room['since_seq']) ||
              (delta && seq < (_before ?? 0))) {
            continue;
          }
          // A poll started before recall must not restore the deleted body.
          if (_messages[seq]?['removed'] == true && m['removed'] != true)
            continue;
          if (m['removed'] == true) {
            if (_reply == seq) _reply = null;
            if (_linked) {
              _messages.remove(seq);
              continue;
            }
          }
          _messages[seq] = m;
          if (seq > _tail) _tail = seq;
        }
        if (_linked && !_messages.containsKey(_tail)) {
          _tail = _messages.keys.fold<int>(
            0,
            (last, seq) => seq > last ? seq : last,
          );
        }
        if (history) _older = false;
        if (run != null) _pagesLeft = _more ? _pagesLeft - 1 : 0;
      });
      // Reuse the single-flight refresh queue, yielding between pages so a
      // cancel, text edit, route change or account change can interrupt it.
      if (run != null && _pagesLeft > 0) unawaited(refreshNow());
      if (_search == null) _afterLayout();
      return true;
    } catch (e) {
      if (!current || generation != _generation) return false;
      final denied =
          e is ApiFailure && const {400, 401, 403, 404}.contains(e.status);
      if (!denied && run != null && run != _searchRun) return true;
      setState(() {
        _older = false;
        if (run != null) _stopSearchBatch();
        if (denied) {
          _clear();
          _denied = true;
        }
        _error = e is ApiFailure
            ? e.message
            : history
            ? '历史消息加载失败，请重新加载'
            : '连接中断，请重试';
      });
      return false;
    }
  }

  void _onScroll() {
    if (!_bottom || _search != null) return;
    if (_frozenTail != null) setState(() => _frozenTail = null);
    _afterLayout();
  }

  void _afterLayout() {
    WidgetsBinding.instance.addPostFrameCallback((_) {
      if (foreground &&
          _bottom &&
          _search == null &&
          _frozenTail == null &&
          !_catchingUp) {
        unawaited(_markRead());
      }
    });
  }

  Future<void> _markRead() async {
    if (_reading ||
        _room == null ||
        (_lobby && !_linked) ||
        _tail <= _read ||
        _tail <= numOf(_room?['read_seq']) ||
        !_messages.containsKey(_tail))
      return;
    final seq = _tail;
    final since = _room!['since_seq'];
    _reading = true;
    try {
      await ChatCommand({
        'op': _linked ? 'read_topic' : 'read',
        'room_id': widget.id,
        'seq': seq,
        if (_linked) 'question_id': widget.question,
      }).send(hub.api);
      if (!mounted || !current || since != _room?['since_seq']) return;
      _read = seq;
      updateBadge();
    } catch (_) {
      // A later visible poll will re-check the server's monotone read cursor.
    } finally {
      _reading = false;
    }
  }

  Future<void> _send() async {
    if (!foreground || _sending || _uploading || _closed || _room == null)
      return;
    final text = _text.text.trim();
    if (text.isEmpty) return;
    if (text.runes.length > _limit || text.contains('\x00')) {
      toast(context, '请检查内容，每条消息最多 $_limit 字');
      return;
    }
    final parent = _messages[_reply];
    final question = _linked ? widget.question : str(parent?['question_id']);
    final command =
        _pending ??
        ChatCommand({
          'op': 'send',
          'room_id': widget.id,
          'body': text,
          if (_lobby && question.isNotEmpty) 'question_id': question,
          if (_lobby && question.isNotEmpty && _reply != null)
            'reply_to': _reply,
        });
    setState(() {
      _pending = command;
      _sending = true;
    });
    try {
      await command.send(hub.api);
      if (!mounted || !current || !identical(_pending, command)) return;
      setState(() {
        _text.clear();
        _reply = null;
        _pending = null;
        _frozenTail = null;
      });
      if (_scroll.hasClients) _scroll.jumpTo(0);
      unawaited(refreshNow());
    } catch (e) {
      if (!mounted || !current || !identical(_pending, command)) return;
      // A transport error is ambiguous. Keep the immutable command for retry;
      // only a definitive rejection makes this an editable draft again.
      if (e is ApiFailure && [400, 401, 403, 409, 429].contains(e.status)) {
        _pending = null;
        if (e.status == 401 ||
            e.code == 'account_unavailable' ||
            e.code == 'forbidden') {
          _clear();
          _error = e.message;
          _denied = true;
        }
      }
      if (e is ApiFailure && e.code == 'lobby_slow_mode') {
        toast(context, '大厅发言请间隔 2 秒');
      } else {
        showFailure(context, e);
      }
    } finally {
      if (current) setState(() => _sending = false);
    }
  }

  Future<void> _act(Json data, String success) async {
    if (!mounted || !current || _room == null || _acting) return;
    setState(() => _acting = true);
    try {
      await ChatCommand(data).send(hub.api);
      if (!mounted || !current) return;
      toast(context, success);
      if (data['op'] == 'leave') {
        setState(() {
          _clear();
          _denied = true;
          _error = '已退出群聊';
        });
        updateBadge();
        Navigator.of(context).maybePop();
        return;
      }
      if (data['op'] == 'recall') {
        final m = _messages[data['seq']];
        if (m != null) {
          _messages[numOf(m['seq'])] = {...m, 'removed': true, 'body': ''};
          if (_reply == m['seq']) _reply = null;
        }
      }
      unawaited(refreshNow());
    } catch (e) {
      if (mounted && current) showFailure(context, e);
    } finally {
      if (current) setState(() => _acting = false);
    }
  }

  void _insert(String value) {
    if (_locked || _closed) return;
    final selection = _text.selection;
    final start = selection.isValid ? selection.start : _text.text.length;
    final end = selection.isValid ? selection.end : start;
    _text.value = TextEditingValue(
      text: _text.text.replaceRange(start, end, value),
      selection: TextSelection.collapsed(offset: start + value.length),
    );
    _focus.requestFocus();
  }

  Future<void> _emoji() async {
    final emoji = await showModalBottomSheet<String>(
      context: context,
      useSafeArea: true,
      showDragHandle: true,
      builder: (ctx) => SafeArea(
        child: SingleChildScrollView(
          padding: const EdgeInsets.fromLTRB(12, 0, 12, 16),
          child: Wrap(
            alignment: WrapAlignment.center,
            children: [
              for (final e
                  in '😀 😆 😂 😊 🥰 😎 🤔 😅 🥲 🙃 🥳 🤝 👍 👏 🙏 💪 ❤️ 💚 🎉 🌱 ☕ 🚀 💡 ✅'
                      .split(' '))
                IconButton(
                  onPressed: () => Navigator.pop(ctx, e),
                  icon: Text(e, style: const TextStyle(fontSize: 25)),
                ),
            ],
          ),
        ),
      ),
    );
    if (current && emoji != null) _insert(emoji);
  }

  Future<void> _publicImage() async {
    if (!_lobby || _locked || _closed) return;
    final ok = await chatConfirm(
      context,
      '分享公开图片？',
      '选择图片就会上传到公开图床，任何拿到链接的人都能查看。即使不发送或撤回消息，图片也不会删除。请勿上传私人图片。',
      confirm: '选择并公开上传',
    );
    if (!mounted || !current || !ok || _room == null || _locked) return;
    setState(() => _uploading = true);
    try {
      final value = await hub.api.pickAndUploadImage();
      if (!mounted || !current || _room == null || value == null) return;
      final url = _publicPhoto(value);
      if (url == null) {
        toast(context, '图片链接不可用');
        return;
      }
      _uploading = false;
      _text.selection = TextSelection.collapsed(offset: _text.text.length);
      _insert('${_text.text.isEmpty ? '' : '\n'}$url');
    } catch (e) {
      if (mounted && current) showFailure(context, e);
    } finally {
      if (current) setState(() => _uploading = false);
    }
  }

  Future<void> _messageActions(int seq) async {
    final m = _messages[seq];
    if (m == null || m['removed'] == true || _acting) return;
    final sender = obj(m['sender']);
    final mine = str(sender['id']) == account;
    final username = str(sender['username']);
    final question = str(m['question_id']);
    final age =
        DateTime.now().millisecondsSinceEpoch ~/ 1000 - numOf(m['created_at']);
    final action = await _actions(context, displayName(sender), [
      if (!_closed && !_locked) (Icons.reply, '回复', 'reply'),
      (Icons.copy_outlined, '复制消息', 'copy'),
      if (_lobby && question.isNotEmpty)
        (Icons.article_outlined, '查看原帖', 'post'),
      if (username.isNotEmpty) (Icons.person_outline, '个人主页', 'profile'),
      if (mine && age <= 120) (Icons.undo, '撤回消息', 'recall'),
      if (!mine) (Icons.flag_outlined, '举报消息', 'report'),
      if (!mine) (Icons.block, '屏蔽成员', 'block'),
    ]);
    if (!mounted ||
        !current ||
        action == null ||
        !_messages.containsKey(seq) ||
        _messages[seq]?['removed'] == true)
      return;
    switch (action) {
      case 'reply':
        if (_locked) return;
        if (_search != null) _changeSearch(null);
        if (_lobby && question.isNotEmpty) {
          setState(() => _reply = seq);
          _focus.requestFocus();
        } else {
          // Non-topic messages accept text only; never copy an old body into
          // a new message, so removal or a new membership cannot reveal it.
          _insert('@${str(username, displayName(sender))} ');
        }
      case 'copy':
        await Clipboard.setData(ClipboardData(text: str(m['body'])));
        if (mounted && current) toast(context, '已复制');
      case 'post':
        await hub.openPost(context, question, chatSeq: seq);
      case 'profile':
        await hub.openProfile(context, username);
      case 'recall':
        if (await chatConfirm(
          context,
          '撤回消息？',
          '撤回后，其他成员将无法再看到这条消息。',
          confirm: '撤回',
        )) {
          await _act({'op': 'recall', 'room_id': widget.id, 'seq': seq}, '已撤回');
        }
      case 'report':
        final reason = await _prompt(
          context,
          '举报消息',
          '请说明原因，管理员将看到这条消息和举报原因',
          500,
        );
        if (reason != null) {
          await _act({
            'op': 'report',
            'room_id': widget.id,
            'seq': seq,
            'reason': reason,
          }, '举报已提交');
        }
      case 'block':
        await _block(sender);
    }
  }

  Future<void> _block(Json user) async {
    if (await chatConfirm(
      context,
      '屏蔽${displayName(user)}？',
      '双方将不能私聊或互发群邀请。已加入的共同群聊不受影响，可在消息页的屏蔽名单中解除。',
      confirm: '屏蔽',
    )) {
      await _act({'op': 'block', 'target': str(user['id'])}, '已屏蔽');
    }
  }

  Future<void> _roomActions() async {
    final room = _room;
    if (room == null || _acting) return;
    final direct = room['kind'] == 'direct';
    final group = room['kind'] == 'group';
    final owner = group && str(room['owner_id']) == account && !_closed;
    final members = rows(room['members']);
    final peer = obj(room['peer']);
    final action = await _actions(context, _title, [
      (Icons.search, '搜索聊天记录', 'search'),
      if (_linked) (Icons.forum_outlined, '全部大厅消息', 'lobby'),
      if (direct && str(peer['username']).isNotEmpty)
        (Icons.person_outline, '个人主页', 'profile'),
      if (direct && peer.isNotEmpty) (Icons.block, '屏蔽成员', 'block'),
      if (group) (Icons.people_outline, '群成员 · ${members.length}', 'members'),
      if (owner && members.length < 50)
        (Icons.person_add_alt, '邀请成员', 'invite'),
      if (owner) (Icons.edit_outlined, '修改群名称', 'rename'),
      if (owner) (Icons.group_off_outlined, '解散群聊', 'close'),
      if (group && !owner) (Icons.logout, '退出群聊', 'leave'),
    ]);
    if (!mounted || !current || action == null || _room == null) return;
    switch (action) {
      case 'search':
        _changeSearch('');
      case 'lobby':
        await hub.openChat(context);
      case 'profile':
        await hub.openProfile(context, str(peer['username']));
      case 'block':
        await _block(peer);
      case 'members':
        final person = await showModalBottomSheet<Json>(
          context: context,
          useSafeArea: true,
          showDragHandle: true,
          builder: (ctx) => SafeArea(
            child: ListView.builder(
              shrinkWrap: true,
              itemCount: members.length,
              itemBuilder: (_, i) {
                final p = members[i];
                return ListTile(
                  leading: Avatar(p),
                  title: Text(displayName(p)),
                  subtitle: Text(
                    p['state'] == 'invited'
                        ? '等待确认'
                        : p['id'] == room['owner_id']
                        ? '群主'
                        : '@${p['username']}',
                  ),
                  onTap: () => Navigator.pop(ctx, p),
                );
              },
            ),
          ),
        );
        if (current && person != null) await _memberActions(person, owner);
      case 'invite':
        final user = await pickChatMember(
          context,
          hub,
          exclude: {for (final p in members) str(p['id'])},
        );
        if (!mounted || !current || user == null) return;
        if (await chatConfirm(
          context,
          '邀请${displayName(user)}？',
          '对方确认后才能入群，只能看到加入后的消息。',
          confirm: '邀请',
        )) {
          await _act({
            'op': 'invite',
            'room_id': widget.id,
            'target': str(user['id']),
          }, '邀请已发送');
        }
      case 'rename':
        final name = await _prompt(
          context,
          '修改群名称',
          '群名称',
          80,
          initial: _title,
        );
        if (name != null)
          await _act({
            'op': 'rename',
            'room_id': widget.id,
            'title': name,
          }, '群名称已修改');
      case 'leave':
      case 'close':
        final close = action == 'close';
        final title = close ? '解散群聊' : '退出群聊';
        if (await chatConfirm(
          context,
          '$title？',
          close ? '邀请将取消，群聊变为只读，成员仍可查看历史。' : '退出后不能再查看这些聊天记录，即使重新加入也不会恢复。',
          confirm: title,
        )) {
          await _act({
            'op': action,
            'room_id': widget.id,
          }, close ? '群聊已解散' : '已退出群聊');
        }
    }
  }

  Future<void> _memberActions(Json person, bool owner) async {
    final id = str(person['id']);
    final active = person['state'] == 'active';
    final manage = owner && id != account;
    final name = displayName(person);
    final action = await _actions(context, name, [
      (Icons.person_outline, '个人主页', 'profile'),
      if (manage && active) (Icons.swap_horiz, '转让群主', 'transfer'),
      if (manage)
        (Icons.person_remove_outlined, active ? '移出群聊' : '取消邀请', 'remove'),
    ]);
    if (!mounted || !current || action == null) return;
    if (action == 'profile') {
      await hub.openProfile(context, str(person['username']));
      return;
    }
    final transfer = action == 'transfer';
    if (await chatConfirm(
      context,
      transfer
          ? '转让给$name？'
          : active
          ? '移出$name？'
          : '取消对$name的邀请？',
      transfer ? '转让后你将失去群管理权限。' : '对方将不能查看此群的聊天记录。',
    )) {
      await _act({
        'op': action,
        'room_id': widget.id,
        'target': id,
      }, transfer ? '群主已转让' : '已更新群成员');
    }
  }

  String get _title => _linked
      ? '相关聊天'
      : _lobby
      ? '社区大厅'
      : _room == null
      ? '聊天'
      : chatRoomName(_room!);
  String get _subtitle {
    if (_linked)
      return '成员可见 · ${numOf(_topic?['speakers'])} 人 · ${numOf(_topic?['count'])} 条讨论';
    if (_lobby) return '近 10 分钟 $_speakers 人发言';
    if (_closed) return '已解散 · 只读';
    if (_room?['kind'] == 'group') {
      final n = rows(_room?['members'])
          .where((m) => m['state'] == 'active')
          .length;
      return '$n 名成员';
    }
    return '私聊';
  }

  @override
  Widget build(BuildContext context) {
    final colors = Theme.of(context).colorScheme;
    final room = _room;
    final composing = room != null && _search == null && !_closed;
    return PopScope<void>(
      canPop: _pending == null && !_hasDraft,
      onPopInvokedWithResult: (popped, _) async {
        if (popped || !current) return;
        final ok = await chatConfirm(
          context,
          '离开聊天？',
          _pending != null ? '发送结果尚未确认。离开后将无法用原请求重试。' : '离开后会丢弃当前输入的内容。',
          confirm: '离开',
        );
        if (ok && context.mounted && current) Navigator.of(context).pop();
      },
      child: Scaffold(
        backgroundColor: colors.surface,
        appBar: AppBar(
          backgroundColor: colors.surface,
          scrolledUnderElevation: 0,
          centerTitle: false,
          titleSpacing: Navigator.canPop(context) ? 2 : 16,
          title: Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              Text(
                _title,
                maxLines: 1,
                overflow: TextOverflow.ellipsis,
                style: const TextStyle(
                  fontSize: 18,
                  height: 1.3,
                  fontWeight: FontWeight.w700,
                ),
              ),
              if (room != null &&
                  MediaQuery.textScalerOf(context).scale(12) < 18)
                Text(
                  _subtitle,
                  maxLines: 1,
                  overflow: TextOverflow.ellipsis,
                  style: TextStyle(
                    fontSize: 12,
                    height: 1.45,
                    fontWeight: FontWeight.w400,
                    color: colors.onSurfaceVariant,
                  ),
                ),
            ],
          ),
          actions: [
            if (room != null && _lobby && !_linked)
              IconButton(
                tooltip: '按帖聊聊',
                icon: const Icon(Icons.tag_rounded, size: 22),
                onPressed: () => Navigator.push(
                  context,
                  MaterialPageRoute<void>(
                    builder: (_) => ChatMemberGate(
                      hub: hub,
                      title: '按帖聊聊',
                      child: _Topics(hub: hub),
                    ),
                  ),
                ),
              ),
            if (room != null)
              IconButton(
                tooltip: '聊天选项',
                icon: const Icon(Icons.more_horiz_rounded),
                onPressed: _acting ? null : _roomActions,
              ),
          ],
        ),
        // Keep feedback above the input, including after a lost response.
        bottomNavigationBar: !composing
            ? null
            : Padding(
                padding: EdgeInsets.only(
                  bottom: MediaQuery.viewInsetsOf(context).bottom,
                ),
                child: SafeArea(top: false, child: _composer(colors)),
              ),
        body: SafeArea(
          top: false,
          bottom: !composing,
          child: room == null
              ? _error == null
                    ? const Center(child: CircularProgressIndicator())
                    : FailureView(retry: refreshNow, message: _error!)
              : Column(
                  children: [
                    if (_search != null)
                      Padding(
                        padding: const EdgeInsets.symmetric(
                          horizontal: 12,
                          vertical: 4,
                        ),
                        child: TextField(
                          key: ValueKey(_generation),
                          autofocus: true,
                          autocorrect: false,
                          enableSuggestions: false,
                          enableIMEPersonalizedLearning: false,
                          onChanged: _changeSearch,
                          decoration: chatSearchDecoration(
                            context,
                            '搜索已加载的消息',
                            suffixIcon: IconButton(
                              tooltip: '结束搜索',
                              icon: const Icon(Icons.close),
                              onPressed: () {
                                _changeSearch(null);
                                _afterLayout();
                              },
                            ),
                          ),
                        ),
                      ),
                    if (_search?.isNotEmpty == true) _searchControls(),
                    if (_linked && _search == null) _topicBanner(colors),
                    if (_error != null)
                      Material(
                        color: colors.errorContainer,
                        child: Row(
                          children: [
                            const SizedBox(width: 12),
                            Expanded(
                              child: Text(
                                _error!,
                                maxLines: 2,
                                overflow: TextOverflow.ellipsis,
                                style: TextStyle(
                                  color: colors.onErrorContainer,
                                ),
                              ),
                            ),
                            TextButton(
                              onPressed: refreshNow,
                              child: const Text('重试'),
                            ),
                          ],
                        ),
                      ),
                    Expanded(
                      child: ColoredBox(
                        color: colors.surfaceContainerLow,
                        child: _timeline(),
                      ),
                    ),
                    if (_search == null && _closed)
                      const Padding(
                        padding: EdgeInsets.all(14),
                        child: Text('群聊已解散，仅可查看历史消息'),
                      ),
                  ],
                ),
        ),
      ),
    );
  }

  Widget _topicBanner(ColorScheme colors) {
    final watching = _topic?['watching'] == true;
    return Material(
      color: colors.primaryContainer,
      child: Row(
        children: [
          Expanded(
            child: InkWell(
              onTap: () => hub.openPost(context, widget.question),
              child: Padding(
                padding: const EdgeInsets.fromLTRB(16, 10, 4, 10),
                child: Row(
                  children: [
                    Expanded(
                      child: Text(
                        '原帖 · ${str(_topic?['title'])}',
                        maxLines: 2,
                        overflow: TextOverflow.ellipsis,
                        style: TextStyle(
                          fontSize: 13,
                          height: 1.45,
                          color: colors.primary,
                          fontWeight: FontWeight.w600,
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
              ),
            ),
          ),
          TextButton(
            onPressed: _acting
                ? null
                : () => _act({
                    'op': watching ? 'unwatch' : 'watch',
                    'room_id': 'lobby',
                    'question_id': widget.question,
                  }, watching ? '已取消订阅' : '新讨论会出现在消息通知里'),
            child: Text(watching ? '取消订阅' : '订阅'),
          ),
          const SizedBox(width: 4),
        ],
      ),
    );
  }

  Widget _searchControls() {
    final busy = _pagesLeft > 0;
    return Padding(
      padding: const EdgeInsets.symmetric(horizontal: 14),
      child: Row(
        children: [
          Expanded(
            child: Text(
              busy
                  ? '已搜 ${_searchBatch - _pagesLeft} / $_searchBatch 页'
                  : _more
                  ? '仅在本机匹配'
                  : '已搜索全部可见记录',
              style: Theme.of(context).textTheme.bodySmall,
            ),
          ),
          if (busy)
            TextButton(
              onPressed: () => setState(_stopSearchBatch),
              child: const Text('停止搜索'),
            )
          else if (_more)
            TextButton(
              onPressed: _older
                  ? null
                  : () {
                      if (!foreground || _before == null || _pagesLeft > 0)
                        return;
                      FocusScope.of(context).unfocus();
                      setState(() {
                        _searchRun++;
                        _pagesLeft = _searchBatch;
                      });
                      unawaited(refreshNow());
                    },
              child: const Text('再搜 5 页'),
            ),
        ],
      ),
    );
  }

  Widget _timeline() {
    final query = _search;
    final ids = _messages.keys.where((id) {
      if (query == null) return _frozenTail == null || id <= _frozenTail!;
      final m = _messages[id]!;
      return m['removed'] != true &&
          [
            m['body'],
            m['question_title'],
            displayName(m['sender']),
            obj(m['sender'])['username'],
          ].any((t) => str(t).toLowerCase().contains(query));
    }).toList()..sort((a, b) => b.compareTo(a));
    final unseen = _frozenTail != null && _tail > _frozenTail! && query == null;
    return Stack(
      fit: StackFit.expand,
      children: [
        ListView.builder(
          controller: _scroll,
          reverse: true,
          padding: const EdgeInsets.symmetric(vertical: 8),
          keyboardDismissBehavior: ScrollViewKeyboardDismissBehavior.onDrag,
          itemCount: ids.length + 1,
          itemBuilder: (_, i) {
            if (i == ids.length) {
              if (!_more || query?.isNotEmpty == true)
                return const SizedBox.shrink();
              return Center(
                child: TextButton(
                  onPressed: _older
                      ? null
                      : () {
                          setState(() => _older = true);
                          unawaited(refreshNow());
                        },
                  child: Text(_older ? '加载中…' : '加载更早消息'),
                ),
              );
            }
            return _bubble(ids[i]);
          },
        ),
        if (ids.isEmpty)
          Center(
            child: Text(
              query != null
                  ? '已加载的记录中没有匹配项'
                  : _linked
                  ? '来聊聊这篇帖子吧'
                  : '还没有消息',
              textAlign: TextAlign.center,
              style: TextStyle(
                color: Theme.of(context).colorScheme.onSurfaceVariant,
              ),
            ),
          ),
        if (unseen)
          Positioned(
            right: 12,
            bottom: 12,
            child: FilledButton.tonalIcon(
              onPressed: () {
                setState(() => _frozenTail = null);
                _scroll.jumpTo(0);
                _afterLayout();
              },
              icon: const Icon(Icons.arrow_downward, size: 18),
              label: const Text('新消息'),
            ),
          ),
      ],
    );
  }

  Widget _bubble(int seq) {
    final m = _messages[seq]!;
    final colors = Theme.of(context).colorScheme;
    if (m['removed'] == true) {
      return Padding(
        padding: const EdgeInsets.all(8),
        child: Center(
          child: Text(
            '消息已撤回或移除',
            style: TextStyle(fontSize: 12, color: colors.onSurfaceVariant),
          ),
        ),
      );
    }
    final sender = obj(m['sender']);
    final mine = str(sender['id']) == account;
    final username = str(sender['username']);
    final time = ago(m['created_at']);
    final question = str(m['question_id']);
    final parent = _messages[numOf(m['reply_to'])];
    final text = str(m['body']);
    final last = text.split('\n').last;
    final photo = _lobby ? _publicPhoto(last) : null;
    final body = photo == null
        ? text
        : text.substring(0, text.length - last.length).trimRight();
    final ink = mine ? colors.onPrimary : colors.onSurface;
    final accent = mine ? colors.onPrimary : colors.primary;
    const round = Radius.circular(20), tip = Radius.circular(4);
    return Padding(
      key: ValueKey(seq),
      padding: const EdgeInsets.symmetric(horizontal: 14, vertical: 10),
      child: Row(
        textDirection: mine ? TextDirection.rtl : TextDirection.ltr,
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          InkWell(
            customBorder: const CircleBorder(),
            onTap: username.isEmpty
                ? null
                : () => hub.openProfile(context, username),
            child: Avatar(sender, size: 36),
          ),
          const SizedBox(width: 9),
          Flexible(
            child: ConstrainedBox(
              constraints: const BoxConstraints(maxWidth: 540),
              child: Column(
                crossAxisAlignment: mine
                    ? CrossAxisAlignment.end
                    : CrossAxisAlignment.start,
                children: [
                  Wrap(
                    alignment: mine ? WrapAlignment.end : WrapAlignment.start,
                    crossAxisAlignment: WrapCrossAlignment.center,
                    spacing: 8,
                    children: [
                      Text(
                        mine
                            ? str(sender['display_name'], '我')
                            : displayName(sender),
                        maxLines: 1,
                        overflow: TextOverflow.ellipsis,
                        style: TextStyle(
                          fontSize: 13,
                          fontWeight: FontWeight.w600,
                          color: colors.onSurface,
                        ),
                      ),
                      if (time.isNotEmpty)
                        Text(
                          time,
                          style: TextStyle(
                            fontSize: 12,
                            color: colors.onSurfaceVariant,
                          ),
                        ),
                    ],
                  ),
                  const SizedBox(height: 5),
                  Material(
                    color: mine
                        ? colors.primary
                        : colors.brightness == Brightness.dark
                        ? colors.surfaceContainerHigh
                        : colors.surface,
                    borderRadius: BorderRadius.only(
                      topLeft: mine ? round : tip,
                      topRight: mine ? tip : round,
                      bottomLeft: round,
                      bottomRight: round,
                    ),
                    clipBehavior: Clip.antiAlias,
                    child: InkWell(
                      onLongPress: () => _messageActions(seq),
                      onTap: () => _messageActions(seq),
                      child: Padding(
                        padding: const EdgeInsets.symmetric(
                          horizontal: 14,
                          vertical: 10,
                        ),
                        child: Column(
                          crossAxisAlignment: CrossAxisAlignment.start,
                          children: [
                            if (_lobby && !_linked && question.isNotEmpty)
                              InkWell(
                                onTap: () =>
                                    hub.openChat(context, questionId: question),
                                child: Padding(
                                  padding: const EdgeInsets.only(bottom: 6),
                                  child: Text(
                                    '# ${str(m['question_title'], '相关聊天')}',
                                    maxLines: 2,
                                    overflow: TextOverflow.ellipsis,
                                    style: TextStyle(
                                      fontSize: 13,
                                      color: accent,
                                      fontWeight: FontWeight.w600,
                                    ),
                                  ),
                                ),
                              ),
                            if (numOf(m['reply_to']) > 0)
                              Padding(
                                padding: const EdgeInsets.only(bottom: 6),
                                child: ChatQuote(
                                  parent == null || parent['removed'] == true
                                      ? '回复了一条消息'
                                      : '${displayName(parent['sender'])}：${str(parent['body'])}',
                                  color: mine ? ink : colors.onSurfaceVariant,
                                ),
                              ),
                            if (body.isNotEmpty)
                              Text(
                                body,
                                style: TextStyle(
                                  height: 1.5,
                                  fontSize: 15,
                                  color: ink,
                                ),
                              ),
                            if (photo != null)
                              TextButton.icon(
                                style: TextButton.styleFrom(
                                  foregroundColor: accent,
                                  iconColor: accent,
                                ),
                                onPressed: () => hub.showImage(context, photo),
                                icon: const Icon(
                                  Icons.photo_outlined,
                                  size: 19,
                                ),
                                label: const Text('查看图片'),
                              ),
                          ],
                        ),
                      ),
                    ),
                  ),
                ],
              ),
            ),
          ),
          const SizedBox(width: 18),
        ],
      ),
    );
  }

  Widget _composer(ColorScheme colors) {
    final reply = _messages[_reply];
    final busy = _sending || _uploading;
    final canSend = !_locked && _hasDraft;
    return Column(
      mainAxisSize: MainAxisSize.min,
      children: [
        if (_pending != null && !_sending)
          Material(
            color: colors.errorContainer,
            child: Row(
              children: [
                const SizedBox(width: 14),
                Expanded(
                  child: Text(
                    '发送未确认',
                    maxLines: 2,
                    overflow: TextOverflow.ellipsis,
                    style: TextStyle(
                      color: colors.onErrorContainer,
                      fontSize: 13,
                    ),
                  ),
                ),
                TextButton(
                  onPressed: () => setState(() => _pending = null),
                  child: const Text('放弃重试'),
                ),
                TextButton(onPressed: _send, child: const Text('重试')),
              ],
            ),
          ),
        if (reply != null && reply['removed'] != true)
          Row(
            children: [
              const SizedBox(width: 16),
              Expanded(
                child: ChatQuote(
                  '回复 ${displayName(reply['sender'])} · ${str(reply['body'])}',
                  maxLines: 1,
                ),
              ),
              IconButton(
                tooltip: '取消回复',
                onPressed: _locked ? null : () => setState(() => _reply = null),
                icon: const Icon(Icons.close_rounded, size: 19),
              ),
            ],
          ),
        Padding(
          padding: const EdgeInsets.fromLTRB(12, 8, 10, 8),
          child: Row(
            crossAxisAlignment: CrossAxisAlignment.end,
            children: [
              Expanded(child: _inputBar(colors)),
              const SizedBox(width: 6),
              IconButton.filled(
                tooltip: '发送',
                onPressed: canSend ? _send : null,
                style: IconButton.styleFrom(
                  shape: const CircleBorder(),
                  minimumSize: const Size.square(44),
                  backgroundColor: colors.primary,
                  disabledBackgroundColor: colors.primaryContainer,
                ),
                icon: busy
                    ? SizedBox.square(
                        dimension: 18,
                        child: CircularProgressIndicator(
                          strokeWidth: 2,
                          color: colors.onPrimaryContainer,
                        ),
                      )
                    : Transform.rotate(
                        angle: -.6,
                        child: Icon(
                          Icons.send_rounded,
                          size: 21,
                          color: canSend
                              ? colors.onPrimary
                              : colors.onPrimaryContainer,
                        ),
                      ),
              ),
            ],
          ),
        ),
      ],
    );
  }

  Widget _inputBar(ColorScheme colors) {
    final height =
        MediaQuery.sizeOf(context).height -
        MediaQuery.viewInsetsOf(context).bottom;
    return Material(
      color: colors.surfaceContainer,
      borderRadius: BorderRadius.circular(24),
      child: Row(
        crossAxisAlignment: CrossAxisAlignment.end,
        children: [
          IconButton(
            tooltip: '表情',
            onPressed: _locked ? null : _emoji,
            color: colors.onSurfaceVariant,
            icon: const Icon(Icons.mood_rounded),
          ),
          Expanded(
            child: TextField(
              key: const ValueKey('chat-input'),
              controller: _text,
              focusNode: _focus,
              minLines: 1,
              maxLines: height < 420 ? 2 : 4,
              readOnly: _locked,
              autocorrect: false,
              enableSuggestions: false,
              enableIMEPersonalizedLearning: false,
              style: TextStyle(
                fontSize: 15,
                height: 1.4,
                color: colors.onSurface,
              ),
              decoration: InputDecoration(
                hintText: _lobby ? '对全体成员说…' : '输入消息…',
                hintMaxLines: 1,
                hintStyle: TextStyle(color: colors.onSurfaceVariant),
                filled: false,
                isDense: true,
                contentPadding: const EdgeInsets.symmetric(vertical: 13),
                border: InputBorder.none,
                enabledBorder: InputBorder.none,
                focusedBorder: InputBorder.none,
              ),
            ),
          ),
          if (_lobby)
            IconButton(
              tooltip: '分享公开图片',
              onPressed: _locked ? null : _publicImage,
              color: colors.onSurfaceVariant,
              icon: const Icon(Icons.image_outlined, size: 23),
            )
          else
            const SizedBox(width: 16),
        ],
      ),
    );
  }
}

// Never turn arbitrary message text into a network request or an external URL.
String? _publicPhoto(String value) {
  if (!value.contains('/uploads/post/')) return null;
  final url = imageUrl(value);
  final uri = url == null ? null : Uri.tryParse(url);
  if (uri == null ||
      uri.scheme != 'https' ||
      uri.userInfo.isNotEmpty ||
      uri.hasQuery ||
      uri.hasFragment ||
      !RegExp(
        r'^/uploads/post/[a-zA-Z0-9_-]{1,128}\.(?:png|jpe?g|webp|gif|avif)$',
        caseSensitive: false,
      ).hasMatch(uri.path))
    return null;
  return url;
}

Future<String?> _actions(
  BuildContext context,
  String title,
  List<(IconData, String, String)> options,
) => showModalBottomSheet<String>(
  context: context,
  useSafeArea: true,
  showDragHandle: true,
  builder: (ctx) => SafeArea(
    child: ListView(
      shrinkWrap: true,
      children: [
        Padding(
          padding: const EdgeInsets.fromLTRB(18, 0, 18, 10),
          child: Text(
            title,
            maxLines: 2,
            overflow: TextOverflow.ellipsis,
            style: Theme.of(ctx).textTheme.titleMedium,
          ),
        ),
        for (final (icon, label, value) in options)
          ListTile(
            leading: Icon(icon),
            title: Text(label),
            onTap: () => Navigator.pop(ctx, value),
          ),
      ],
    ),
  ),
);

Future<String?> _prompt(
  BuildContext context,
  String title,
  String label,
  int max, {
  String initial = '',
}) {
  var value = initial;
  return showDialog<String>(
    context: context,
    builder: (ctx) => AlertDialog(
      scrollable: true,
      title: Text(title),
      content: TextFormField(
        initialValue: initial,
        autofocus: true,
        maxLength: max,
        maxLines: 3,
        minLines: 1,
        decoration: InputDecoration(helperText: label, helperMaxLines: 4),
        onChanged: (v) => value = v.trim(),
      ),
      actions: [
        TextButton(
          onPressed: () => Navigator.pop(ctx),
          child: const Text('取消'),
        ),
        FilledButton(
          onPressed: () {
            if (value.isNotEmpty && value.runes.length <= max)
              Navigator.pop(ctx, value);
          },
          child: const Text('确定'),
        ),
      ],
    ),
  );
}

Future<Json?> pickChatMember(
  BuildContext context,
  Hub hub, {
  Set<String> exclude = const {},
}) => Navigator.push<Json>(
  context,
  MaterialPageRoute<Json>(
    builder: (_) => ChatMemberGate(
      hub: hub,
      title: '查找成员',
      child: _MemberPicker(hub: hub, exclude: exclude),
    ),
  ),
);

class _MemberPicker extends StatefulWidget {
  const _MemberPicker({required this.hub, required this.exclude});
  final Hub hub;
  final Set<String> exclude;
  @override
  State<_MemberPicker> createState() => _MemberPickerState();
}

class _MemberPickerState extends State<_MemberPicker> {
  String _query = '';
  List<Json>? _people;
  bool _loading = false, _failed = false;
  int _revision = 0;
  Timer? _timer;

  @override
  void dispose() {
    _timer?.cancel();
    super.dispose();
  }

  void _change(String input) {
    _timer?.cancel();
    _revision++;
    setState(() {
      _query = input.trim().replaceFirst(RegExp('^@'), '');
      _failed = false;
      _loading = false;
      _people = null;
    });
    if (_query.runes.length >= 2 && _query.runes.length <= 50) {
      _timer = Timer(const Duration(milliseconds: 350), _find);
    }
  }

  Future<void> _find() async {
    _timer?.cancel();
    if (_loading || _query.runes.length < 2 || _query.runes.length > 50) return;
    final revision = ++_revision;
    setState(() {
      _loading = true;
      _failed = false;
    });
    try {
      final result = await widget.hub.api.get('/metar/chat/people', {
        'q': _query,
      });
      if (!mounted || revision != _revision) return;
      setState(
        () =>
            _people = rows(result)
                .where((p) => !widget.exclude.contains(str(p['id'])))
                .toList(),
      );
    } catch (_) {
      if (mounted && revision == _revision) setState(() => _failed = true);
    } finally {
      if (mounted && revision == _revision) setState(() => _loading = false);
    }
  }

  @override
  Widget build(BuildContext context) => Scaffold(
    appBar: AppBar(title: const Text('查找成员')),
    body: SafeArea(
      child: Column(
        children: [
          Padding(
            padding: const EdgeInsets.all(12),
            child: TextField(
              autofocus: true,
              autocorrect: false,
              onChanged: _change,
              onSubmitted: (_) => _find(),
              textInputAction: TextInputAction.search,
              decoration: chatSearchDecoration(
                context,
                '输入用户名，至少 2 个字符',
                prefixIcon: null,
                suffixIcon: IconButton(
                  tooltip: '搜索',
                  onPressed: _find,
                  icon: const Icon(Icons.search_rounded),
                ),
              ),
            ),
          ),
          Expanded(
            child: _loading
                ? const Center(child: CircularProgressIndicator())
                : _failed
                ? FailureView(retry: _find)
                : _people == null
                ? const SizedBox.shrink()
                : _people!.isEmpty
                ? const Center(child: Text('没有匹配的可选成员'))
                : ListView(
                    children: [
                      for (final p in _people!)
                        ListTile(
                          leading: Avatar(p),
                          title: Text(displayName(p)),
                          subtitle: Text('@${p['username']}'),
                          onTap: () => Navigator.pop(context, p),
                        ),
                    ],
                  ),
          ),
        ],
      ),
    ),
  );
}

class _Topics extends StatefulWidget {
  const _Topics({required this.hub});
  final Hub hub;
  @override
  State<_Topics> createState() => _TopicsState();
}

class _TopicsState extends State<_Topics> {
  String _tag = '', _query = '';
  List<Json>? _posts;
  Json? _counts;
  bool _failed = false;
  int _revision = 0;

  @override
  void initState() {
    super.initState();
    _load();
  }

  Future<void> _load() async {
    final revision = ++_revision;
    setState(() {
      _failed = false;
      _posts = null;
      _counts = null;
    });
    try {
      final search = _query.isNotEmpty;
      final data = await widget.hub.api.get(
        search ? '/search' : '/question/page',
        {
          'page': 1,
          if (_tag.isNotEmpty) 'tag': _tag,
          if (search) ...{
            'q': _query,
            'size': 25,
            'scope': 'post',
            'order': 'relevance',
          } else ...{
            'page_size': 25,
            'order': 'newest',
          },
        },
      );
      if (!mounted || revision != _revision) return;
      final posts = rows(data)
          .where((r) => !search || r['object_type'] == 'question')
          .map((r) => search ? obj(r['object']) : r)
          .where((q) => RegExp(r'^[0-9a-zA-Z]{1,19}$').hasMatch(str(q['id'])))
          .toList();
      setState(() => _posts = posts);
      if (posts.isNotEmpty) {
        final result = await widget.hub.api.get('/metar/chat/topics', {
          'ids': posts.map((q) => q['id']).toSet().join(','),
        });
        if (mounted && revision == _revision)
          setState(() => _counts = obj(result));
      }
    } catch (_) {
      // Counts are optional: never hide the underlying public posts on failure.
      if (mounted && revision == _revision && _posts == null)
        setState(() => _failed = true);
    }
  }

  @override
  Widget build(BuildContext context) => Scaffold(
    appBar: AppBar(title: const Text('按帖聊聊')),
    body: SafeArea(
      child: Column(
        children: [
          Padding(
            padding: const EdgeInsets.symmetric(horizontal: 14),
            child: TextField(
              textInputAction: TextInputAction.search,
              decoration: chatSearchDecoration(context, '搜索公开帖子'),
              onSubmitted: (v) {
                _query = v.trim();
                _load();
              },
            ),
          ),
          ChatFilters(
            options: const {'': '最新帖子', 'news': '科技动态', 'announcement': '站务公告'},
            selected: _tag,
            onSelected: (tag) {
              _tag = tag;
              _load();
            },
          ),
          Expanded(
            child: _failed
                ? FailureView(retry: _load)
                : _posts == null
                ? const Center(child: CircularProgressIndicator())
                : _posts!.isEmpty
                ? const Center(child: Text('暂无帖子'))
                : RefreshIndicator(
                    onRefresh: _load,
                    child: ListView(
                      physics: const AlwaysScrollableScrollPhysics(),
                      children: [
                        for (final post in _posts!)
                          ListTile(
                            title: Text(
                              plain(post['title']),
                              maxLines: 2,
                              overflow: TextOverflow.ellipsis,
                            ),
                            subtitle: Text(
                              _counts == null
                                  ? ago(post['created_at'])
                                  : '${ago(post['created_at'])}  ·  ${_counts![str(post['id'])] ?? 0} 条聊天',
                            ),
                            trailing: IconButton(
                              tooltip: '查看原帖',
                              icon: const Icon(Icons.article_outlined),
                              onPressed: () =>
                                  widget.hub.openPost(context, str(post['id'])),
                            ),
                            onTap: () => widget.hub.openChat(
                              context,
                              questionId: str(post['id']),
                            ),
                          ),
                      ],
                    ),
                  ),
          ),
        ],
      ),
    ),
  );
}

InputDecoration chatSearchDecoration(
  BuildContext context,
  String hint, {
  Widget? prefixIcon = const Icon(Icons.search_rounded, size: 21),
  Widget? suffixIcon,
}) {
  final colors = Theme.of(context).colorScheme;
  final border = OutlineInputBorder(
    borderSide: BorderSide.none,
    borderRadius: BorderRadius.circular(24),
  );
  return InputDecoration(
    isDense: true,
    filled: true,
    fillColor: colors.surfaceContainerLow,
    hintText: hint,
    hintMaxLines: 1,
    hintStyle: TextStyle(color: colors.onSurfaceVariant, fontSize: 14),
    prefixIcon: prefixIcon,
    suffixIcon: suffixIcon,
    contentPadding: const EdgeInsets.symmetric(horizontal: 16, vertical: 11),
    border: border,
    enabledBorder: border,
    focusedBorder: border.copyWith(
      borderSide: BorderSide(color: colors.primary),
    ),
  );
}

class ChatFilters extends StatelessWidget {
  const ChatFilters({
    super.key,
    required this.options,
    required this.selected,
    required this.onSelected,
  });

  final Map<String, String> options;
  final String selected;
  final ValueChanged<String> onSelected;

  @override
  Widget build(BuildContext context) {
    final colors = Theme.of(context).colorScheme;
    final label = Theme.of(context).textTheme.labelLarge;
    return SingleChildScrollView(
      scrollDirection: Axis.horizontal,
      padding: const EdgeInsets.symmetric(horizontal: 12, vertical: 3),
      child: Row(
        spacing: 4,
        children: [
          for (final entry in options.entries)
            Semantics(
              selected: selected == entry.key,
              child: TextButton(
                style: TextButton.styleFrom(
                  minimumSize: const Size(0, 32),
                  padding: const EdgeInsets.symmetric(
                    horizontal: 13,
                    vertical: 6,
                  ),
                  shape: const StadiumBorder(),
                  foregroundColor: selected == entry.key
                      ? colors.primary
                      : colors.onSurfaceVariant,
                  backgroundColor: selected == entry.key
                      ? colors.primaryContainer
                      : null,
                  textStyle: label?.copyWith(
                    fontSize: 13,
                    fontWeight: selected == entry.key
                        ? FontWeight.w700
                        : FontWeight.w500,
                  ),
                ),
                onPressed: () => onSelected(entry.key),
                child: Text(entry.value),
              ),
            ),
        ],
      ),
    );
  }
}

class ChatQuote extends StatelessWidget {
  const ChatQuote(this.text, {super.key, this.color, this.maxLines = 2});
  final String text;
  final Color? color;
  final int maxLines;

  @override
  Widget build(BuildContext context) {
    final ink = color ?? Theme.of(context).colorScheme.onSurfaceVariant;
    return Container(
      padding: const EdgeInsets.only(left: 9),
      decoration: BoxDecoration(
        border: Border(
          left: BorderSide(color: ink.withValues(alpha: .32), width: 2),
        ),
      ),
      child: Text(
        text,
        maxLines: maxLines,
        overflow: TextOverflow.ellipsis,
        style: TextStyle(fontSize: 13, height: 1.45, color: ink),
      ),
    );
  }
}
