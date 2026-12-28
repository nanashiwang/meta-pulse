import 'dart:async';

import 'package:material_ui/material_ui.dart';
import 'package:share_plus/share_plus.dart';
import 'package:url_launcher/url_launcher.dart';

import 'assistant.dart';
import 'auth.dart';
import 'chat.dart';
import 'compose.dart';
import 'core.dart';
import 'creator.dart';
import 'feed.dart';
import 'inbox.dart';
import 'local.dart';
import 'post.dart';
import 'pulse.dart';
import 'pulse_state.dart';
import 'push.dart';

enum _Source { inbox, chat, topics }

class AppHub extends Hub with WidgetsBindingObserver {
  AppHub(this.library, {Api? client}) : api = client ?? Api() {
    api.challenge = (action) => verifyAction(nav, api, action);
    api.onExpired = _expired;
    alerts = DeviceAlerts(api, library.prefs, () => userId, (data) {
      final context = nav.currentContext;
      if (context == null || !signedIn) return;
      final room = str(data['room_id']);
      // Never use external URI data or treat a device token as a session.
      if (data['kind'] == 'chat' && RegExp(r'^[1-9]\d{0,18}$').hasMatch(room)) {
        unawaited(openChat(context, roomId: room));
      } else {
        unawaited(_openNotice(str(data['notification_id'])));
      }
    }, () => unawaited(refreshUnread()));
    library.switchAccount('');
  }
  Future<void> _openNotice(String id) async {
    final n = epoch;
    if (validId(id)) {
      try {
        // Resolve only in the authenticated inbox. Ignore untrusted push URLs.
        final data = await api.get('/notification/page', {
          'page': 1,
          'page_size': 20,
          'type': 'inbox',
        });
        final notice = rows(data).where((v) => str(v['id']) == id).firstOrNull;
        final ref = obj(notice?['object_info']), map = obj(ref['object_map']);
        final question = ref['object_type'] == 'question'
            ? ref['object_id']
            : map['question'];
        final answer = ref['object_type'] == 'answer'
            ? ref['object_id']
            : map['answer'];
        final comment = ref['object_type'] == 'comment'
            ? map['comment'] ?? ref['object_id']
            : null;
        if (_disposed || epoch != n) return;
        final context = nav.currentContext;
        if (notice != null &&
            validId(question) &&
            context != null &&
            context.mounted) {
          if (notice['is_read'] != true) {
            unawaited(
              api
                  .put('/notification/read/state', {'id': id})
                  .then<void>((_) => refreshUnread(), onError: (_) {}),
            );
          }
          await openPost(
            context,
            str(question),
            answerId: validId(answer) ? str(answer) : null,
            commentId: validId(comment) ? str(comment) : null,
          );
          return;
        }
      } catch (_) {
        /* Deleted or older target: continue to the full inbox. */
      }
    }
    final context = nav.currentContext;
    if (!_disposed && epoch == n && context != null && context.mounted)
      await openMessages(context, notifications: true);
  }

  final Library library;
  final nav = GlobalKey<NavigatorState>();
  final snackbar = GlobalKey<ScaffoldMessengerState>();
  @override
  final Api api;
  late final DeviceAlerts alerts;
  PulseState? _pulse;
  PulseState get pulse {
    if (_pulse?.owner != userId) _resetPulse();
    return _pulse ??= PulseState(api, library, userId);
  }

  void _resetPulse() {
    _pulse?.dispose();
    _pulse = null;
  }

  bool _openingPulse = false;
  @override
  Future<void> openPulse(BuildContext context) async {
    if (_openingPulse || _disposed) return;
    _openingPulse = true;
    try {
      if (!await requireLogin(context) || !signedIn || _disposed) return;
      await push(PulsePage(hub: this, state: pulse));
    } finally {
      _openingPulse = false;
    }
  }

  Json? _user;
  @override
  Json? get user => _user;
  @override
  String get userId => str(_user?['id']);
  @override
  bool get signedIn => userId.isNotEmpty;
  @override
  int get unread => unreadByTab.chats + unreadByTab.notices;
  @override
  ({int chats, int notices}) get unreadByTab => (
    chats: _counts[_Source.chat] ?? 0,
    notices: (_counts[_Source.inbox] ?? 0) + (_counts[_Source.topics] ?? 0),
  );
  @override
  bool get compact => library.compact;
  @override
  List<Json> get history => List.unmodifiable(library.history);
  @override
  List<Json> get offline => List.unmodifiable(library.offline);
  @override
  List<String> get interests => List.unmodifiable(library.interests);
  ThemeMode get theme =>
      ThemeMode.values.byName(library.prefs.getString('theme') ?? 'system');
  Timer? _poll;
  int epoch = 0;
  bool _disposed = false,
      restoring = true,
      _busyUnread = false,
      _foreground = true;
  bool get showingToasts =>
      library.prefs.getBool('${library.scope}.toasts') ?? true;
  bool _baseline = true;
  Future<void>? _sessionCleanup;
  Future<bool>? _login;
  Future<void> _forgetSession() async {
    try {
      await library.vault.delete(key: Library.session);
      await library.vault.delete(key: 'metar.snapshot.owner');
    } catch (_) {
      _message('无法清除系统存储，请在系统设置中检查应用数据');
    }
  }

  Future<void> initialize() async {
    WidgetsBinding.instance.addObserver(this);
    final n = epoch;
    try {
      final saved = await library.vault.read(key: Library.session);
      if (saved == null || saved.isEmpty || _disposed || n != epoch) return;
      api.setSession(saved);
      Json data;
      try {
        data = obj(
          await api.get('/user/info').timeout(const Duration(seconds: 6)),
        );
      } catch (error) {
        // A disconnected phone may open its public snapshots, but never restore
        // an authenticated UI or read private drafts based on cached identity.
        if (error is TimeoutException ||
            error is ApiFailure && error.status == 0) {
          final owner = await library.vault.read(key: 'metar.snapshot.owner');
          if (n == epoch && !_disposed && validId(owner))
            library.switchAccount(owner!);
        }
        rethrow;
      }
      if (_disposed || n != epoch) return;
      if (_available(data)) {
        _setMember(data);
      } else {
        api.setSession('');
        await _forgetSession();
      }
    } catch (_) {
      if (!_disposed && n == epoch) api.setSession('');
    } finally {
      if (!_disposed) {
        restoring = false;
        notifyListeners();
      }
    }
  }

  bool _available(Json member) =>
      validId(member['id']) &&
      numOf(member['mail_status']) == 1 &&
      !['suspended', 'deleted', 'inactive'].contains(str(member['status']));
  void _setMember(Json member) {
    _resetPulse();
    _user = Json.of(member)
      ..removeWhere(
        (k, _) =>
            k.contains('token') ||
            const {'pass', 'e_mail', 'mobile'}.contains(k),
      );
    library.switchAccount(userId);
    epoch++;
    _counts.clear();
    _baseline = true;
    notifyListeners();
    _schedule();
    unawaited(alerts.resume());
  }

  Future<void> _authorize(Json member) async {
    final value = str(member['access_token']);
    if (value.isEmpty || !_available(member))
      throw const ApiFailure(403, 'unavailable', '请先在邮箱中完成账号激活');
    // A previous account's asynchronous cleanup must finish before new writes.
    await _sessionCleanup;
    if (_disposed) return;
    await library.vault.write(
      key: 'metar.snapshot.owner',
      value: str(member['id']),
    );
    await library.vault.write(key: Library.session, value: value);
    api.setSession(value);
    _setMember(member);
  }

  void _expired() {
    if (_disposed) return;
    unawaited(alerts.disable(remote: false).catchError((_) {}));
    _clear();
  }

  void _clear() {
    _resetPulse();
    epoch++;
    _counts.clear();
    _poll?.cancel();
    _baseline = true;
    _user = null;
    api.setSession('');
    library.switchAccount('');
    _sessionCleanup = _forgetSession();
    nav.currentState?.popUntil((r) => r.isFirst);
    notifyListeners();
  }

  Future<void> logout() async {
    final n = epoch;
    try {
      await alerts.disable().timeout(const Duration(seconds: 6));
    } catch (_) {
      _message('无法确认设备解绑，请在系统设置中检查通知权限');
    }
    try {
      if (epoch == n)
        await api.get('/user/logout').timeout(const Duration(seconds: 6));
    } catch (_) {
      _message('已退出本机，远端会话注销未确认');
    }
    if (n == epoch && !_disposed) _clear();
  }

  @override
  Future<bool> requireLogin(BuildContext context) async {
    if (signedIn) return true;
    if (restoring || _disposed) return false;
    return _login ??= _ask().whenComplete(() => _login = null);
  }

  Future<bool> _ask() async {
    await nav.currentState?.push<bool>(
      MaterialPageRoute(
        builder: (_) =>
            AccessPage(api: api, openWeb: openWeb, authorize: _authorize),
        fullscreenDialog: true,
      ),
    );
    return signedIn;
  }

  void _message(String text) {
    snackbar.currentState?.showSnackBar(
      SnackBar(content: Text(text), behavior: SnackBarBehavior.floating),
    );
  }

  @override
  void didChangeAppLifecycleState(AppLifecycleState state) {
    _foreground = state == AppLifecycleState.resumed;
    if (_foreground) {
      _baseline = true;
      _schedule();
    } else {
      _poll?.cancel();
    }
  }

  void _schedule() {
    _poll?.cancel();
    if (!signedIn || !_foreground || _disposed) return;
    unawaited(refreshUnread());
    _poll = Timer.periodic(
      const Duration(seconds: 30),
      (_) => unawaited(refreshUnread()),
    );
  }

  final _counts = <_Source, int>{};
  @override
  Future<void> refreshUnread() async {
    if (_busyUnread || !signedIn || !_foreground || _disposed) return;
    _busyUnread = true;
    final n = epoch;
    final previous = unreadByTab;
    final next = {..._counts};
    Future<void> count(
      _Source source,
      Future<dynamic> read,
      int Function(Json v) total,
    ) async {
      try {
        final data = obj(await read);
        next[source] = total(data);
      } catch (_) {
        /* Do not turn an outage into a fake zero. */
      }
    }

    try {
      await Future.wait([
        count(
          _Source.inbox,
          api.get('/notification/status', {'unread': '1'}),
          (v) => numOf(v['inbox']),
        ),
        count(
          _Source.chat,
          api.get('/metar/chat/summary'),
          (v) => numOf(v['unread']) + numOf(v['invites']),
        ),
        count(
          _Source.topics,
          api.get('/metar/chat/topic-notices'),
          (v) => numOf(v['count']),
        ),
      ]);
      if (_disposed || n != epoch || !_foreground) return;
      // A read in one source can offset a new message elsewhere. Compare each
      // separately and never announce an old backlog after an unavailable read.
      int delta(_Source s) =>
          _counts.containsKey(s) ? next[s]! - _counts[s]! : 0;
      final chat = delta(_Source.chat) > 0;
      final topics = delta(_Source.topics) > 0;
      final inbox = delta(_Source.inbox);
      final announce = !_baseline && showingToasts;
      _counts.addAll(next);
      _baseline = false;
      if (previous != unreadByTab) notifyListeners();
      if (announce) {
        bool alert = chat || topics;
        if (!alert && inbox > 0) {
          try {
            final events = rows(
              await api.get('/notification/page', {
                'type': 'inbox',
                'page': 1,
                'page_size': 8,
              }),
            );
            alert = events
                .take(inbox)
                .any(
                  (v) =>
                      v['is_read'] != true &&
                      const {
                        'reply_to_you',
                        'mention_you',
                        'comment_question',
                        'comment_answer',
                        'answer_the_question',
                        'accept_answer',
                      }.contains(str(v['notification_kind']).split('.').last),
                );
          } catch (_) {
            /* A failed preview must not suppress the badge update. */
          }
        }
        if (_disposed || n != epoch || !_foreground) return;
        if (alert && showingToasts)
          snackbar.currentState?.showSnackBar(
            SnackBar(
              content: Text(
                chat
                    ? '你有新的聊天消息'
                    : topics
                    ? '相关聊天有新消息'
                    : '有人回复或提及了你',
              ),
              duration: const Duration(seconds: 4),
              behavior: SnackBarBehavior.floating,
              action: SnackBarAction(
                label: '查看',
                onPressed: () {
                  final c = nav.currentContext;
                  if (c != null && n == epoch)
                    unawaited(openMessages(c, notifications: !chat));
                },
              ),
            ),
          );
      }
    } finally {
      _busyUnread = false;
      if (!_disposed && n != epoch && signedIn) unawaited(refreshUnread());
    }
  }

  Future<void> push(Widget widget) async {
    if (!_disposed)
      await nav.currentState?.push<void>(
        MaterialPageRoute(builder: (_) => widget),
      );
  }

  @override
  Future<void> openPost(
    BuildContext context,
    String id, {
    String? answerId,
    String? commentId,
    int? chatSeq,
    bool draftChat = false,
  }) async {
    if (!validId(id)) return;
    await push(
      PostPage(
        hub: this,
        id: id,
        answerId: answerId,
        commentId: commentId,
        chatSeq: chatSeq,
        draftChat: draftChat,
      ),
    );
  }

  @override
  Future<void> openChat(
    BuildContext context, {
    String roomId = 'lobby',
    String? questionId,
  }) async {
    if (!await requireLogin(context)) return;
    await push(ChatPage(hub: this, roomId: roomId, questionId: questionId));
    unawaited(refreshUnread());
  }

  @override
  Future<void> openMessages(
    BuildContext context, {
    bool notifications = false,
  }) async {
    if (!await requireLogin(context)) return;
    await push(MessagesPage(hub: this, notifications: notifications));
    unawaited(refreshUnread());
  }

  @override
  Future<void> openProfile(BuildContext context, String username) =>
      push(CreatorPage(hub: this, username: username));
  @override
  Future<void> openSearch(
    BuildContext context, {
    String query = '',
    String tag = '',
  }) => push(SearchPage(hub: this, query: query, tag: tag));
  @override
  Future<void> compose(
    BuildContext context, {
    String? questionId,
    String? initialText,
    String? kind,
  }) async {
    if (!await requireLogin(context)) return;
    await push(
      ComposePage(
        hub: this,
        questionId: questionId,
        initialText: initialText,
        kind: kind,
      ),
    );
  }

  @override
  Future<void> assistant(BuildContext context, {String? text, String? title}) =>
      push(AssistantPage(hub: this, text: text, title: title));
  @override
  Future<void> openWeb(String path) async {
    final url = siteLink(path);
    if (url == null) {
      _message('仅允许打开社区站内链接');
      return;
    }
    try {
      if (await launchUrl(url, mode: LaunchMode.externalApplication)) return;
    } catch (_) {}
    _message('无法打开系统浏览器');
  }

  @override
  Future<void> share(String path, {String? title}) async {
    final url = siteLink(path);
    if (url == null) return;
    final box = nav.currentContext?.findRenderObject();
    final rect = box is RenderBox && box.hasSize
        ? Rect.fromCenter(
            center: box.localToGlobal(box.size.center(Offset.zero)),
            width: 1,
            height: 1,
          )
        : null;
    try {
      await SharePlus.instance.share(
        ShareParams(
          text: [if (title != null) title, url.toString()].join('\n'),
          sharePositionOrigin: rect,
        ),
      );
    } catch (_) {
      _message('无法调起系统分享');
    }
  }

  @override
  Future<void> showImage(BuildContext context, String url) async {
    final safe = imageUrl(url);
    if (safe == null) return;
    await push(
      Scaffold(
        backgroundColor: Colors.black,
        appBar: AppBar(
          backgroundColor: Colors.black,
          foregroundColor: Colors.white,
        ),
        body: Center(
          child: InteractiveViewer(
            maxScale: 6,
            child: Image.network(
              safe,
              fit: BoxFit.contain,
              errorBuilder: (_, _, _) =>
                  const Text('图片暂时不可用', style: TextStyle(color: Colors.white)),
            ),
          ),
        ),
      ),
    );
  }

  @override
  Future<void> rememberPost(Json question) => library.remember(question);
  @override
  Future<void> saveOffline(Json question, List<Json> answers) async {
    await library.save(question, answers);
    if (!_disposed) notifyListeners();
  }

  @override
  Future<void> setCompact(bool value) async {
    await library.prefs.setBool('compact', value);
    if (!_disposed) notifyListeners();
  }

  @override
  Future<void> setInterests(List<String> tags) async {
    await library.choose(tags);
    if (!_disposed) notifyListeners();
  }

  @override
  Future<String?> readDraft(String key) =>
      signedIn ? library.readDraft(key) : Future.value(null);
  @override
  Future<void> writeDraft(String key, String? text) async {
    if (!signedIn) throw const ApiFailure(401, 'changed', '请重新登录');
    await library.writeDraft(key, text);
  }

  Future<void> setTheme(ThemeMode mode) async {
    await library.prefs.setString('theme', mode.name);
    if (!_disposed) notifyListeners();
  }

  @override
  void dispose() {
    _disposed = true;
    _resetPulse();
    epoch++;
    WidgetsBinding.instance.removeObserver(this);
    _poll?.cancel();
    alerts.dispose();
    api.dispose();
    super.dispose();
  }
}
