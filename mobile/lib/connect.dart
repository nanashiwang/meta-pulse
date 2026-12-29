import 'dart:async';
import 'dart:convert';

import 'package:http/http.dart' as http;
import 'package:material_ui/material_ui.dart';

import 'core.dart';

/// Separate from Api: this explicit public search never acquires Answer's
/// session, uploads local drafts, persists queries, or follows redirects.
class CommunityLookup {
  CommunityLookup({http.Client? client}) : _client = client ?? http.Client();
  final http.Client _client;
  void close() => _client.close();

  static final _private = RegExp(
    r'[@<>`{}\[\]\\\x00-\x1f]|://|(?:\d[ ().+-]*){9,}|(?:sk|ghp)[-_][\w-]{5,}|\b(?:bearer|authorization|cookie|password|api[_ -]?key|secret)\b|密码|密钥|令牌|[\w-]{32,}',
    caseSensitive: false,
  );

  Future<List<Json>> search(String raw, {required bool solved}) async {
    final q = raw.trim();
    if (q.isEmpty || q.runes.length > 60 || _private.hasMatch(q)) {
      throw const ApiFailure(
        400,
        'keywords',
        '请输入 1–60 字的公开关键词，不要输入链接、凭据或个人信息。',
      );
    }
    final request = http.Request('POST', siteUri.resolve('/connect/api/tool'))
      ..followRedirects = false
      ..headers.addAll({
        'Origin': site,
        'Content-Type': 'application/json',
        'Accept': 'application/json',
      })
      ..bodyBytes = utf8.encode(
        jsonEncode({
          'name': solved ? 'search_solved' : 'search_forum',
          'arguments': {'q': q, 'page_size': 10},
        }),
      );
    final response = await _client
        .send(request)
        .timeout(const Duration(seconds: 12));
    const unavailable = ApiFailure(503, 'connect', '社区检索暂时不可用，请稍后再试。');
    if (response.statusCode != 200) throw unavailable;
    final buffer = <int>[];
    await for (final chunk in response.stream.timeout(
      const Duration(seconds: 10),
    )) {
      if (buffer.length + chunk.length > 524288) throw unavailable;
      buffer.addAll(chunk);
    }
    final result = obj(obj(jsonDecode(utf8.decode(buffer)))['result']);
    if (result['items'] is! List) throw unavailable;
    return rows(result)
        .where(
          (row) =>
              validId(row['question_id']) &&
              row['title'] is String &&
              str(row['title']).trim().isNotEmpty &&
              (!solved || row['solved'] == true),
        )
        .take(10)
        .toList();
  }
}

class ConnectSearch extends StatefulWidget {
  const ConnectSearch({super.key, required this.hub});
  final Hub hub;
  @override
  State<ConnectSearch> createState() => _ConnectSearchState();
}

class _ConnectSearchState extends State<ConnectSearch> {
  final _lookup = CommunityLookup();
  final _text = TextEditingController();
  bool _solved = true, _loading = false;
  List<Json>? _hits;
  @override
  void dispose() {
    _lookup.close();
    _text.dispose();
    super.dispose();
  }

  Future<void> _find() async {
    if (_loading) return;
    FocusScope.of(context).unfocus();
    setState(() {
      _loading = true;
      _hits = null;
    });
    try {
      final values = await _lookup.search(_text.text, solved: _solved);
      if (mounted) setState(() => _hits = values);
    } catch (e) {
      if (mounted) showFailure(context, e);
    } finally {
      if (mounted) setState(() => _loading = false);
    }
  }

  @override
  Widget build(BuildContext context) => Scaffold(
    appBar: AppBar(title: const Text('小衡 · 社区检索')),
    body: SafeArea(
      child: ListView(
        padding: const EdgeInsets.all(18),
        children: [
          Text('从真实讨论里找答案', style: Theme.of(context).textTheme.titleLarge),
          const SizedBox(height: 8),
          const Text('仅点击查询后将关键词发送到元衡论坛。不要粘贴代码、凭据或隐私信息。结果来自公开帖子，请核对原文。'),
          const SizedBox(height: 18),
          TextField(
            controller: _text,
            enabled: !_loading,
            maxLength: 60,
            decoration: const InputDecoration(
              labelText: '公开关键词',
              hintText: '例如：模型上下文长度',
            ),
            textInputAction: TextInputAction.search,
            onSubmitted: (_) => _find(),
            onChanged: (_) {
              if (_hits != null) setState(() => _hits = null);
            },
          ),
          SwitchListTile(
            contentPadding: EdgeInsets.zero,
            title: const Text('仅看已采纳答案的帖子'),
            value: _solved,
            onChanged: _loading
                ? null
                : (value) => setState(() {
                    _solved = value;
                    _hits = null;
                  }),
          ),
          FilledButton.icon(
            onPressed: _loading ? null : _find,
            icon: const Icon(Icons.search),
            label: Text(_loading ? '查询中…' : '联网查询'),
          ),
          const SizedBox(height: 16),
          if (_hits?.isEmpty == true) const Text('没有找到匹配的公开讨论，试试其他关键词。'),
          for (final item in _hits ?? <Json>[])
            Card(
              child: ListTile(
                title: Text(str(item['title'])),
                subtitle: Text(
                  str(item['excerpt'], '查看原文'),
                  maxLines: 3,
                  overflow: TextOverflow.ellipsis,
                ),
                trailing: const Icon(Icons.chevron_right),
                onTap: () => widget.hub.openPost(
                  context,
                  str(item['question_id']),
                  answerId: validId(item['answer_id'])
                      ? str(item['answer_id'])
                      : null,
                ),
              ),
            ),
        ],
      ),
    ),
  );
}
