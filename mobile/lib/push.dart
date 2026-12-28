import 'dart:async';
import 'dart:io';

import 'package:firebase_core/firebase_core.dart';
import 'package:firebase_messaging/firebase_messaging.dart';
import 'package:shared_preferences/shared_preferences.dart';

import 'core.dart';

/// No eager SDK initialisation or bundled project secrets. Device registration
/// requires an explicitly configured client, server and per-account consent.
class DeviceAlerts {
  DeviceAlerts(this.api, this.prefs, this.current, this.onOpen, this.onRefresh);
  final Api api;
  final SharedPreferences prefs;
  final String Function() current;
  final void Function(Json) onOpen;
  final void Function() onRefresh;
  static const String _app = String.fromEnvironment('METAR_FIREBASE_APP_ID');
  static const String _project = String.fromEnvironment(
    'METAR_FIREBASE_PROJECT_ID',
  );
  static const String _sender = String.fromEnvironment(
    'METAR_FIREBASE_SENDER_ID',
  );
  static const String _key = String.fromEnvironment('METAR_FIREBASE_API_KEY');
  static bool get configured =>
      [_app, _project, _sender, _key].every((s) => s.isNotEmpty);
  String get _scope => 'alerts.${current()}';
  bool get enabled =>
      current().isNotEmpty && prefs.getBool('$_scope.enabled') == true;
  bool get chat => prefs.getBool('$_scope.chat') ?? true;
  bool get notices => prefs.getBool('$_scope.notices') ?? true;
  int get start => prefs.getInt('$_scope.start') ?? -1;
  int get end => prefs.getInt('$_scope.end') ?? -1;
  StreamSubscription<String>? _rotation;
  StreamSubscription<RemoteMessage>? _tapped, _foreground;
  bool _opened = false;
  int _epoch = 0;
  Future<void> resume() async {
    if (!enabled || !configured) return;
    try {
      await enable(
        privateChat: chat,
        inbox: notices,
        from: start,
        to: end,
        interactive: false,
      );
    } catch (_) {
      /* Existing consent is not permission to interrupt browsing. */
    }
  }

  Future<void> enable({
    required bool privateChat,
    required bool inbox,
    required int from,
    required int to,
    bool interactive = true,
  }) async {
    final uid = current(), scope = _scope, rev = ++_epoch;
    bool valid() => uid.isNotEmpty && current() == uid && _epoch == rev;
    if (!configured || uid.isEmpty)
      throw const ApiFailure(503, 'unconfigured', '此构建未接入系统推送，请使用站内消息');
    if (!privateChat && !inbox)
      throw const ApiFailure(400, 'choices', '至少选择一种提醒，或关闭系统推送');
    if (obj(await api.get('/metar/mobile/push'))['enabled'] != true)
      throw const ApiFailure(503, 'unavailable', '社区暂未开启系统推送');
    if (!valid()) return;
    if (Firebase.apps.isEmpty) {
      await Firebase.initializeApp(
        options: const FirebaseOptions(
          apiKey: _key,
          appId: _app,
          messagingSenderId: _sender,
          projectId: _project,
          iosBundleId: 'com.metarhub.community',
        ),
      );
    }
    final messaging = FirebaseMessaging.instance;
    final permissions = interactive
        ? await messaging.requestPermission()
        : await messaging.getNotificationSettings();
    if (!valid()) return;
    if (![
      AuthorizationStatus.authorized,
      AuthorizationStatus.provisional,
    ].contains(permissions.authorizationStatus)) {
      throw const ApiFailure(403, 'denied', '请在系统设置中允许本应用发送通知');
    }
    if (Platform.isIOS) {
      String? apple;
      for (int i = 0; i < 6 && valid(); i++) {
        apple = await messaging.getAPNSToken();
        if (apple != null) break;
        await Future<void>.delayed(const Duration(milliseconds: 600));
      }
      if (apple == null) throw const ApiFailure(0, 'apns', '尚未取得苹果推送许可，请稍后重试');
    }
    if (!valid()) return;
    final install = prefs.getString('$scope.install') ?? requestId();
    await prefs.setString('$scope.install', install);
    Future<void> register(String token) async {
      if (!valid()) return;
      final r = obj(
        await api.post('/metar/mobile/push', {
          'op': 'register',
          'installation_id': install,
          'platform': Platform.isIOS ? 'ios' : 'android',
          'token': token,
          'chat': privateChat,
          'notifications': inbox,
          'quiet_start': from,
          'quiet_end': to,
        }, key: requestId()),
      );
      if (r['registered'] != true)
        throw const ApiFailure(503, 'register', '设备登记未确认');
    }

    // The delivery adapter targets FCM registration tokens, not installation IDs.
    // ignore: deprecated_member_use
    final token = await messaging.getToken();
    if (token == null) throw const ApiFailure(0, 'no_token', '当前设备没有可用的系统推送服务');
    await register(token);
    if (!valid()) return;
    await Future.wait([
      prefs.setBool('$scope.enabled', true),
      prefs.setBool('$scope.chat', privateChat),
      prefs.setBool('$scope.notices', inbox),
      prefs.setInt('$scope.start', from),
      prefs.setInt('$scope.end', to),
    ]);
    if (!valid()) return;
    await _rotation?.cancel();
    // ignore: deprecated_member_use
    _rotation = messaging.onTokenRefresh.listen((t) async {
      try {
        await register(t);
      } catch (_) {
        /* retry on next authenticated startup */
      }
    }, onError: (_) {});
    _tapped ??= FirebaseMessaging.onMessageOpenedApp.listen((message) {
      if (enabled) onOpen(message.data);
    });
    _foreground ??= FirebaseMessaging.onMessage.listen((_) {
      if (enabled) onRefresh();
    });
    if (!_opened) {
      _opened = true;
      final initial = await messaging.getInitialMessage();
      if (initial != null && valid()) onOpen(initial.data);
    }
  }

  Future<void> disable({bool remote = true}) async {
    final scope = _scope;
    final install = prefs.getString('$scope.install');
    _epoch++;
    await _rotation?.cancel();
    _rotation = null;
    await prefs.setBool('$scope.enabled', false);
    if (install == null) return;
    try {
      if (remote) {
        final data = obj(
          await api.post('/metar/mobile/push', {
            'op': 'remove',
            'installation_id': install,
            'quiet_start': -1,
            'quiet_end': -1,
          }, key: requestId()),
        );
        if (data['registered'] != false)
          throw const ApiFailure(0, 'unconfirmed', '设备取消登记未确认');
        await prefs.remove('$scope.install');
      }
    } finally {
      if (configured && Firebase.apps.isNotEmpty) {
        // ignore: deprecated_member_use
        await FirebaseMessaging.instance.deleteToken();
      }
    }
  }

  void dispose() {
    _epoch++;
    _rotation?.cancel();
    _foreground?.cancel();
    _tapped?.cancel();
  }
}
