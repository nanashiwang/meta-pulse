import 'dart:async';
import 'dart:convert';

import 'package:material_ui/material_ui.dart';
import 'package:flutter/services.dart';
import 'package:webview_flutter/webview_flutter.dart';

import 'core.dart';

/// Follow the same server-side action strategy as Answer. A challenge gets its
/// own widget, never receives forum credentials and is consumed by one submit.
Future<Json> verifyAction(
  GlobalKey<NavigatorState> nav,
  Api api,
  String action,
) async {
  final strategy = obj(
    await api.get('/user/action/record', {'action': action}),
  );
  const failed = ApiFailure(400, 'captcha', '验证服务暂不可用，请稍后再试');
  if (strategy['verify'] == false && action != 'email') return {};
  if (strategy['verify'] != true) throw failed;
  final response = obj(await api.get('/captcha/config'));
  final config = obj(response['config']);
  final key = str(config['key']);
  if (response['slug_name'] != 'metar_turnstile' ||
      !RegExp('^[a-zA-Z0-9_-]{4,120}\$').hasMatch(key) ||
      config['action'] != 'answer_captcha')
    throw failed;
  final context = nav.currentContext;
  if (context == null || !context.mounted) throw failed;
  final value = await showDialog<String>(
    context: context,
    builder: (_) => _Challenge(key),
  );
  if (value == null || value.isEmpty || value.length > 2048)
    throw const ApiFailure(400, 'captcha', '验证未完成，尚未提交');
  return {'captcha_id': str(strategy['captcha_id']), 'captcha_code': value};
}

class _Challenge extends StatefulWidget {
  const _Challenge(this.keyValue);
  final String keyValue;
  @override
  State<_Challenge> createState() => _ChallengeState();
}

class _ChallengeState extends State<_Challenge> {
  late final WebViewController controller;
  bool finished = false;
  Timer? timer;
  @override
  void initState() {
    super.initState();
    controller = WebViewController();
    unawaited(start());
  }

  void finish([String? result]) {
    if (finished || !mounted || ModalRoute.of(context)?.isCurrent != true)
      return;
    finished = true;
    Navigator.pop(context, result);
  }

  Future<void> start() async {
    timer = Timer(const Duration(minutes: 2), finish);
    try {
      await controller.setJavaScriptMode(JavaScriptMode.unrestricted);
      await controller.setNavigationDelegate(
        NavigationDelegate(
          onNavigationRequest: (r) {
            final uri = Uri.tryParse(r.url);
            if (uri == null) return NavigationDecision.prevent;
            if (!r.isMainFrame &&
                uri.scheme == 'https' &&
                uri.host == 'challenges.cloudflare.com')
              return NavigationDecision.navigate;
            return r.url == 'about:blank' || r.url == '$site/'
                ? NavigationDecision.navigate
                : NavigationDecision.prevent;
          },
        ),
      );
      await controller.addJavaScriptChannel(
        'Verification',
        onMessageReceived: (value) {
          finish(value.message);
        },
      );
      await controller.loadHtmlString(
        '''<!doctype html><html lang="zh"><head>
<meta name="viewport" content="width=device-width,initial-scale=1"><style>body{margin:6px;display:grid;place-items:center}</style></head><body><div id="challenge"></div>
<script>function ready(){turnstile.render('#challenge',{sitekey:${jsonEncode(widget.keyValue)},action:'answer_captcha',size:'compact',language:'zh-cn',callback:s=>Verification.postMessage(s),'expired-callback':()=>Verification.postMessage(''),'error-callback':()=>Verification.postMessage('')});}</script>
<script src="https://challenges.cloudflare.com/turnstile/v0/api.js?onload=ready&render=explicit" async defer></script></body></html>''',
        baseUrl: '$site/',
      );
    } catch (_) {
      finish();
    }
  }

  @override
  void dispose() {
    timer?.cancel();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) => AlertDialog(
    title: const Text('请完成社区验证'),
    content: SizedBox(
      width: 280,
      height: 176,
      child: WebViewWidget(controller: controller),
    ),
    actions: [TextButton(onPressed: finish, child: const Text('取消'))],
  );
}

class AccessPage extends StatefulWidget {
  const AccessPage({
    super.key,
    required this.api,
    required this.openWeb,
    required this.authorize,
  });
  final Api api;
  final Future<void> Function(String) openWeb;
  final Future<void> Function(Json) authorize;
  @override
  State<AccessPage> createState() => _AccessPageState();
}

class _AccessPageState extends State<AccessPage> {
  final email = TextEditingController(),
      pass = TextEditingController(),
      name = TextEditingController();
  bool creating = false, working = false, terms = false, obscure = true;
  String? error;
  @override
  void dispose() {
    email.dispose();
    pass.dispose();
    name.dispose();
    super.dispose();
  }

  Future<void> submit() async {
    if (working) return;
    FocusScope.of(context).unfocus();
    final mail = email.text.trim();
    if (!mail.contains('@') ||
        pass.text.length < 8 ||
        pass.text.length > 32 ||
        (creating && name.text.trim().runes.length < 2)) {
      setState(
        () => error = '请输入有效邮箱和 8–32 位密码${creating ? '，昵称至少 2 个字' : ''}',
      );
      return;
    }
    if (!terms) {
      setState(() => error = '请先阅读并同意社区条款与隐私政策');
      return;
    }
    setState(() {
      working = true;
      error = null;
    });
    try {
      final data = obj(
        await widget.api.post(
          creating ? '/user/register/email' : '/user/login/email',
          {
            'e_mail': mail,
            'pass': pass.text,
            if (creating) 'name': name.text.trim(),
          },
        ),
      );
      if (!mounted) return;
      if (numOf(data['mail_status']) == 2 ||
          creating && str(data['access_token']).isEmpty) {
        setState(() {
          creating = false;
          pass.clear();
          error = '请打开邮箱中的验证链接，完成激活后再登录。';
        });
        return;
      }
      await widget.authorize(data);
      if (!mounted) return;
      TextInput.finishAutofillContext();
      Navigator.pop(context, true);
    } catch (e) {
      if (mounted)
        setState(() => error = e is ApiFailure ? e.message : '未能完成登录，请稍后再试');
    } finally {
      if (mounted) setState(() => working = false);
    }
  }

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    return Scaffold(
      appBar: AppBar(),
      body: SafeArea(
        child: Center(
          child: ConstrainedBox(
            constraints: const BoxConstraints(maxWidth: 480),
            child: AutofillGroup(
              child: ListView(
                padding: const EdgeInsets.fromLTRB(24, 8, 24, 36),
                children: [
                  Row(
                    children: [
                      ClipRRect(
                        borderRadius: BorderRadius.circular(12),
                        child: Image.asset(
                          'assets/brand.png',
                          width: 48,
                          height: 48,
                        ),
                      ),
                      const SizedBox(width: 12),
                      Text(
                        'metar',
                        style: theme.textTheme.titleLarge?.copyWith(
                          fontWeight: FontWeight.w900,
                          fontSize: 30,
                          letterSpacing: -1.2,
                        ),
                      ),
                    ],
                  ),
                  const SizedBox(height: 34),
                  Text(
                    creating ? '创建社区账号' : '欢迎回来',
                    style: theme.textTheme.headlineMedium?.copyWith(
                      fontWeight: FontWeight.w700,
                    ),
                  ),
                  const SizedBox(height: 6),
                  Text(
                    '使用论坛邮箱账号，不需要绑定 API 服务。',
                    style: theme.textTheme.bodyMedium?.copyWith(
                      color: theme.colorScheme.onSurfaceVariant,
                    ),
                  ),
                  const SizedBox(height: 28),
                  if (creating) ...[
                    TextField(
                      controller: name,
                      maxLength: 30,
                      decoration: const InputDecoration(
                        labelText: '公开昵称',
                        prefixIcon: Icon(Icons.person_outline),
                      ),
                    ),
                    const SizedBox(height: 10),
                  ],
                  TextField(
                    controller: email,
                    keyboardType: TextInputType.emailAddress,
                    autofillHints: const [AutofillHints.email],
                    autocorrect: false,
                    decoration: const InputDecoration(
                      labelText: '邮箱',
                      prefixIcon: Icon(Icons.mail_outline_rounded),
                    ),
                  ),
                  const SizedBox(height: 16),
                  TextField(
                    controller: pass,
                    obscureText: obscure,
                    autocorrect: false,
                    enableSuggestions: false,
                    autofillHints: [
                      creating
                          ? AutofillHints.newPassword
                          : AutofillHints.password,
                    ],
                    onSubmitted: (_) => submit(),
                    decoration: InputDecoration(
                      labelText: '密码',
                      prefixIcon: const Icon(Icons.lock_outline),
                      suffixIcon: IconButton(
                        tooltip: obscure ? '显示密码' : '隐藏密码',
                        onPressed: () => setState(() => obscure = !obscure),
                        icon: Icon(
                          obscure
                              ? Icons.visibility_outlined
                              : Icons.visibility_off_outlined,
                        ),
                      ),
                    ),
                  ),
                  const SizedBox(height: 12),
                  Row(
                    children: [
                      Checkbox(
                        value: terms,
                        onChanged: (v) => setState(() => terms = v == true),
                      ),
                      Expanded(
                        child: Wrap(
                          crossAxisAlignment: WrapCrossAlignment.center,
                          children: [
                            const Text('同意'),
                            TextButton(
                              onPressed: () => widget.openWeb('/tos'),
                              child: const Text('服务条款'),
                            ),
                            const Text('和'),
                            TextButton(
                              onPressed: () => widget.openWeb('/privacy'),
                              child: const Text('隐私政策'),
                            ),
                          ],
                        ),
                      ),
                    ],
                  ),
                  if (error != null)
                    Padding(
                      padding: const EdgeInsets.symmetric(vertical: 10),
                      child: Text(
                        error!,
                        style: TextStyle(color: theme.colorScheme.error),
                      ),
                    ),
                  FilledButton(
                    onPressed: working ? null : submit,
                    child: Text(
                      working
                          ? '正在验证…'
                          : creating
                          ? '注册社区账号'
                          : '登录',
                    ),
                  ),
                  Wrap(
                    alignment: WrapAlignment.spaceBetween,
                    children: [
                      TextButton(
                        onPressed: working
                            ? null
                            : () => setState(() {
                                creating = !creating;
                                terms = false;
                                error = null;
                              }),
                        child: Text(creating ? '已有账号，去登录' : '注册账号'),
                      ),
                      TextButton(
                        onPressed: () =>
                            widget.openWeb('/users/account-recovery'),
                        child: const Text('忘记密码？'),
                      ),
                    ],
                  ),
                  const SizedBox(height: 12),
                  Text(
                    '人机验证按社区策略触发。登录成功后，本机使用系统安全存储保管会话，不保存密码。',
                    style: theme.textTheme.bodySmall,
                  ),
                ],
              ),
            ),
          ),
        ),
      ),
    );
  }
}
