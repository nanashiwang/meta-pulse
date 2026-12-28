import 'dart:async';
import 'dart:convert';
import 'dart:math';

import 'package:html/parser.dart' as html;
import 'package:html/dom.dart' as dom;
import 'package:http/http.dart' as http;
import 'package:image_picker/image_picker.dart';
import 'package:material_ui/material_ui.dart';

typedef Json = Map<String, dynamic>;
Json obj(dynamic v) => v is Json
    ? v
    : v is Map
    ? Map<String, dynamic>.from(v)
    : <String, dynamic>{};
List<Json> rows(dynamic v) {
  final dynamic data = v is List ? v : obj(v)['list'] ?? obj(v)['items'];
  return data is List ? data.whereType<Map>().map(obj).toList() : <Json>[];
}

String str(dynamic v, [String fallback = '']) =>
    v == null || v.toString().trim().isEmpty ? fallback : v.toString();
int numOf(dynamic v) => v is num ? v.toInt() : int.tryParse(str(v)) ?? 0;
String plain(dynamic v) {
  final doc = html.parseFragment(str(v));
  for (final node in doc.querySelectorAll(
    'script,style,template,iframe,object',
  )) {
    node.remove();
  }
  for (final el in doc.querySelectorAll('br,p,li,div,pre,h1,h2,h3')) {
    el.nodes.add(dom.Text(' '));
  }
  return (doc.text ?? '').replaceAll(RegExp(r'\s+'), ' ').trim();
}

String displayName(dynamic user) {
  final m = obj(user);
  return str(m['display_name'], str(m['username'], str(m['name'], '社区成员')));
}

String ago(dynamic time) {
  int stamp = numOf(time);
  if (stamp == 0)
    stamp = DateTime.tryParse(str(time))?.millisecondsSinceEpoch ?? 0;
  if (stamp <= 0 || stamp > 8640000000000000) return '';
  final d = DateTime.fromMillisecondsSinceEpoch(
    stamp < 100000000000 ? stamp * 1000 : stamp,
  );
  final diff = DateTime.now().difference(d);
  if (diff.inMinutes < 1) return '刚刚';
  if (diff.inHours < 1) return '${diff.inMinutes} 分钟前';
  if (diff.inDays < 1) return '${diff.inHours} 小时前';
  if (diff.inDays < 7) return '${diff.inDays} 天前';
  return '${d.year == DateTime.now().year ? '' : '${d.year} 年 '}${d.month} 月 ${d.day} 日';
}

const site = 'https://metarhub.com';
final siteUri = Uri.parse(site);
final _ids = RegExp(r'^[a-zA-Z0-9]{1,64}$');
bool validId(dynamic v) => str(v) != '0' && _ids.hasMatch(str(v));
final _rng = Random.secure();
String requestId() =>
    base64Url.encode(List<int>.generate(18, (_) => _rng.nextInt(256)));
Uri? siteLink(String raw) {
  if (raw.isEmpty ||
      raw.contains('\\') ||
      raw.startsWith('//') ||
      RegExp(
        r'[\x00-\x1f]|%2f|%5c',
        caseSensitive: false,
      ).hasMatch(raw.split('?').first))
    return null;
  final uri = Uri.tryParse(raw);
  if (uri == null ||
      uri.userInfo.isNotEmpty ||
      (!uri.isAbsolute && !raw.startsWith('/')))
    return null;
  final out = siteUri.resolveUri(uri);
  if (out.scheme != 'https' ||
      out.host != siteUri.host ||
      out.port != 443 ||
      out.path.startsWith('/answer/') ||
      out.path.startsWith('/api/') ||
      out.path.startsWith('/admin'))
    return null;
  return out;
}

String? imageUrl(dynamic raw) {
  if (raw is String && raw.trimLeft().startsWith('{')) {
    try {
      raw = jsonDecode(raw);
    } catch (_) {
      return null;
    }
  }
  if (raw is Map) {
    raw = raw['custom'] ?? raw['url'] ?? raw['src'];
  }
  final url = siteLink(str(raw).trim());
  if (url == null ||
      url.path.toLowerCase().endsWith('.svg') ||
      url.path.isEmpty)
    return null;
  return url.toString();
}

class ApiFailure implements Exception {
  const ApiFailure(this.status, this.code, this.message);
  final int status;
  final String code, message;
  @override
  String toString() => message;
}

void toast(BuildContext context, String text) {
  if (!context.mounted) return;
  final messenger = ScaffoldMessenger.maybeOf(context);
  messenger?.hideCurrentSnackBar();
  messenger?.showSnackBar(
    SnackBar(content: Text(text), behavior: SnackBarBehavior.floating),
  );
}

void showFailure(BuildContext context, Object error) =>
    toast(context, error is ApiFailure ? error.message : '暂时无法完成，请检查网络后重试');

class Avatar extends StatelessWidget {
  const Avatar(this.user, {super.key, this.size = 34});
  final dynamic user;
  final double size;
  @override
  Widget build(BuildContext context) {
    final name = displayName(user), url = imageUrl(obj(user)['avatar']);
    final theme = Theme.of(context).colorScheme;
    // Derive a stable initial from the member, never a placeholder identity.
    final key = str(obj(user)['id'], name);
    final color = const [
      Color(0xff2052e7),
      Color(0xff6849ce),
      Color(0xff0075a8),
      Color(0xff4257af),
    ][key.codeUnits.fold<int>(0, (v, unit) => v * 31 + unit) % 4];
    final light = theme.brightness == Brightness.light;
    return CircleAvatar(
      radius: size / 2,
      backgroundColor: Color.alphaBlend(
        color.withValues(alpha: light ? .11 : .32),
        theme.surface,
      ),
      foregroundColor: light ? color : theme.onSurface,
      foregroundImage: url == null ? null : NetworkImage(url),
      onForegroundImageError: url == null ? null : (_, _) {},
      child: Text(
        name.characters.first.toUpperCase(),
        maxLines: 1,
        textScaler: TextScaler.noScaling,
        style: TextStyle(fontSize: size * .4, fontWeight: FontWeight.w600),
      ),
    );
  }
}

class FailureView extends StatelessWidget {
  const FailureView({super.key, required this.retry, this.message = '暂时无法加载'});
  final VoidCallback retry;
  final String message;
  @override
  Widget build(BuildContext context) => Center(
    child: SingleChildScrollView(
      padding: const EdgeInsets.all(22),
      child: Column(
        mainAxisSize: MainAxisSize.min,
        children: [
          Icon(
            Icons.cloud_off_outlined,
            color: Theme.of(context).colorScheme.outline,
            size: 34,
          ),
          const SizedBox(height: 10),
          Text(message, textAlign: TextAlign.center),
          const SizedBox(height: 8),
          OutlinedButton(onPressed: retry, child: const Text('重新加载')),
        ],
      ),
    ),
  );
}

/// A single, fixed-origin boundary. No redirects, tokens in query parameters,
/// or automatic retries of writes. Account changes invalidate all in-flight reads.
class Api {
  Api({http.Client? client}) : _client = client ?? http.Client();
  final http.Client _client;
  String _token = '';
  int _revision = 0;
  void Function()? onExpired;
  Future<Json> Function(String action)? challenge;
  void setSession(String value) {
    _token = value;
    _revision++;
  }

  void dispose() => _client.close();
  static Uri endpoint(String path, Map<String, dynamic> params) {
    if (params.keys.any((k) => k.toLowerCase() == 'authorization') ||
        !RegExp(r'^/[a-zA-Z0-9_./-]+$').hasMatch(path) ||
        path.contains('..') ||
        path.contains('//'))
      throw const ApiFailure(400, 'invalid_path', '请求路径有误');
    return Uri.https(
      'metarhub.com',
      '/answer/api/v1$path',
      params.isEmpty
          ? null
          : {
              for (final e in params.entries)
                if (e.value != null) e.key: e.value.toString(),
            },
    );
  }

  Future<dynamic> get(String path, [Map<String, dynamic> query = const {}]) =>
      _send(http.Request('GET', endpoint(path, query)));
  Future<dynamic> post(String path, Json data, {String? key}) =>
      _write('POST', path, data, key: key);
  Future<dynamic> put(String path, Json data) => _write('PUT', path, data);
  Future<dynamic> delete(String path, Json data) =>
      _write('DELETE', path, data);

  // Only member-facing projections. No client-supplied account or reward values.
  Future<bool> pulseBound() async {
    final connectors = await get('/connector/user/info');
    if (connectors is List) {
      final matched = connectors.whereType<Map>().where(
        (item) => str(item['link']).contains('pulse_user_center'),
      );
      if (matched.length == 1 && matched.single['binding'] is bool) {
        return matched.single['binding'] as bool;
      }
    }
    throw const ApiFailure(503, 'binding_unavailable', '暂时无法确认绑定状态');
  }

  Future<dynamic> dailySummary() {
    final request = http.Request(
      'GET',
      endpoint('/metar/experience/summary', {}),
    );
    request.headers['X-Metar-Checkin-Preview'] = '1';
    return _send(request);
  }

  Future<dynamic> checkIn() => post('/metar/experience/checkin', const {});

  // These authenticated views return a plain object, unlike Answer's envelope.
  Future<dynamic> pulseRules() => _send(
    http.Request('GET', endpoint('/metar/pulse/rules', {})),
    unwrapped: true,
  );
  Future<dynamic> pulseHistory({String? action}) => _send(
    http.Request(
      'GET',
      endpoint(
        '/metar/pulse/rewards',
        action == null ? {'limit': 50} : {'action_id': action},
      ),
    ),
    unwrapped: true,
  );
  Future<dynamic> pulseOnce(String id, String choice) => _write(
    'POST',
    '/metar/pulse/actions',
    {'action_id': id, 'protocol_version': 3, 'selection': choice},
    key: id,
    unwrapped: true,
  );

  static const _actions = {
    'POST /user/login/email': 'password',
    'POST /user/register/email': 'email',
    'POST /user/password/reset': 'email',
    'POST /question': 'question',
    'POST /question/answer': 'question',
    'POST /answer': 'answer',
    'POST /comment': 'comment',
    'POST /vote': 'vote',
    'POST /vote/up': 'vote',
    'POST /vote/down': 'vote',
    'POST /report': 'report',
  };
  Future<dynamic> _write(
    String method,
    String path,
    Json body, {
    String? key,
    bool unwrapped = false,
  }) async {
    final request = http.Request(method, endpoint(path, {}));
    final epoch = _revision;
    final action = _actions['$method $path'];
    final captcha = challenge;
    final fields = action != null && captcha != null
        ? await captcha(action)
        : <String, dynamic>{};
    if (epoch != _revision)
      throw const ApiFailure(401, 'changed', '登录状态已变化，请重试');
    request.headers['Content-Type'] = 'application/json; charset=utf-8';
    if (key != null) request.headers['Idempotency-Key'] = key;
    request.body = jsonEncode({...body, ...fields});
    return _send(request, unwrapped: unwrapped);
  }

  Future<dynamic> _send(
    http.BaseRequest request, {
    bool unwrapped = false,
  }) async {
    final epoch = _revision;
    request.followRedirects = false;
    request.headers.addAll({
      'Accept': 'application/json',
      'Accept-Language': 'zh-CN',
      if (_token.isNotEmpty) 'Authorization': _token,
      if (request.method != 'GET') ...{'Origin': site, 'X-Metar-Request': '1'},
    });
    try {
      final streamed = await _client
          .send(request)
          .timeout(const Duration(seconds: 25));
      final bytes = await streamed.stream
          .fold<List<int>>(<int>[], (body, chunk) {
            if (body.length + chunk.length > 12 * 1024 * 1024)
              throw const ApiFailure(413, 'too_large', '返回内容过大，请缩小查询范围');
            return body..addAll(chunk);
          })
          .timeout(const Duration(seconds: 25));
      if (epoch != _revision) throw const ApiFailure(401, 'changed', '登录状态已变化');
      final status = streamed.statusCode;
      if (status == 204) return true;
      Json envelope = {};
      try {
        envelope = obj(jsonDecode(utf8.decode(bytes)));
      } on FormatException {
        /* No raw gateway error text in the UI. */
      }
      final payload = envelope['data'];
      final code = str(
        envelope['error'],
        str(obj(payload)['error'], str(obj(payload)['type'], 'http_$status')),
      );
      if (status < 200 || status >= 300) {
        if (status == 401 && _token.isNotEmpty) onExpired?.call();
        final field = rows(payload).map((v) => v['error_field']).firstOrNull;
        final message = switch (status) {
          400 when field == 'captcha_code' => '验证未通过，请重新验证',
          400 when request.url.path.endsWith('/login/email') =>
            '邮箱或密码不正确，请核对后重试',
          400 when request.url.path.endsWith('/register/email') =>
            '请检查昵称、邮箱和密码，或改用已有账号登录',
          400 => '请检查填写的内容或更新应用后再试',
          401 => '登录已过期，请重新登录',
          403 => '暂时没有权限，请确认账号已激活',
          404 => '内容不存在或当前站点暂不支持该功能',
          409 => '内容已更新，请刷新后重试',
          413 => '内容过大，请缩小后重试',
          429 => '操作有些频繁，请稍后再试',
          _ => '服务暂不可用，请稍后重试',
        };
        throw ApiFailure(status, code, message);
      }
      if (unwrapped) {
        if (envelope.isEmpty ||
            envelope.containsKey('error') ||
            envelope.containsKey('data')) {
          throw const ApiFailure(502, 'bad_response', '服务响应异常，请稍后重试');
        }
        return envelope;
      }
      if (!envelope.containsKey('data') &&
          numOf(envelope['status']) != 200 &&
          numOf(envelope['status']) != 204)
        throw const ApiFailure(502, 'bad_response', '服务响应异常，请稍后重试');
      return payload;
    } on ApiFailure {
      rethrow;
    } on TimeoutException {
      throw const ApiFailure(0, 'timeout', '请求超时；提交结果请先核对再重试');
    } catch (_) {
      throw const ApiFailure(0, 'offline', '无法连接社区，请检查网络');
    }
  }

  Future<String?> pickAndUploadImage() async {
    final epoch = _revision;
    if (_token.isEmpty) throw const ApiFailure(401, 'login', '请先登录');
    final image = await ImagePicker().pickImage(
      source: ImageSource.gallery,
      requestFullMetadata: false,
      imageQuality: 90,
      maxWidth: 2560,
      maxHeight: 2560,
    );
    if (image == null) return null;
    if (await image.length() > 10 * 1024 * 1024)
      throw const ApiFailure(413, 'image', '请选择 10 MB 以内的图片');
    final extension = image.name.split('.').last.toLowerCase();
    if (!const {
      'jpg',
      'jpeg',
      'png',
      'webp',
      'gif',
      'avif',
    }.contains(extension)) {
      throw const ApiFailure(
        400,
        'extension',
        '请选择 JPEG、PNG、WebP、GIF 或 AVIF 图片',
      );
    }
    final req = http.MultipartRequest('POST', endpoint('/file', {}));
    req.fields['source'] = 'post';
    req.files.add(
      await http.MultipartFile.fromPath(
        'file',
        image.path,
        filename: 'image.$extension',
        contentType: http.MediaType(
          'image',
          extension == 'jpg' ? 'jpeg' : extension,
        ),
      ),
    );
    if (epoch != _revision) throw const ApiFailure(401, 'changed', '账号已切换');
    final result = await _send(req);
    final url = imageUrl(result);
    if (url == null) throw const ApiFailure(502, 'upload', '图片地址不可用，请重新选择');
    return url;
  }
}

abstract class Hub extends ChangeNotifier {
  Api get api;
  Json? get user;
  String get userId;
  bool get signedIn;
  int get unread;
  ({int chats, int notices}) get unreadByTab;
  bool get compact;
  Future<bool> requireLogin(BuildContext context);
  Future<void> refreshUnread();
  Future<void> openPost(
    BuildContext context,
    String id, {
    String? answerId,
    String? commentId,
    int? chatSeq,
    bool draftChat = false,
  });
  Future<void> openChat(
    BuildContext context, {
    String roomId = 'lobby',
    String? questionId,
  });
  Future<void> openProfile(BuildContext context, String username);
  Future<void> openSearch(
    BuildContext context, {
    String query = '',
    String tag = '',
  });
  Future<void> openMessages(BuildContext context, {bool notifications = false});
  Future<void> openPulse(BuildContext context);
  Future<void> compose(
    BuildContext context, {
    String? questionId,
    String? initialText,
    String? kind,
  });
  Future<void> openWeb(String path);
  Future<void> share(String path, {String? title});
  Future<void> showImage(BuildContext context, String url);
  Future<void> rememberPost(Json question);
  Future<void> saveOffline(Json question, List<Json> answers);
  Future<void> setCompact(bool value);
  List<Json> get history;
  List<Json> get offline;
  List<String> get interests;
  Future<void> setInterests(List<String> tags);
  Future<String?> readDraft(String key);
  Future<void> writeDraft(String key, String? text);
  Future<void> assistant(BuildContext context, {String? text, String? title});
}
