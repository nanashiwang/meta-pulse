import 'dart:convert';

import 'package:flutter_secure_storage/flutter_secure_storage.dart';
import 'package:shared_preferences/shared_preferences.dart';

import 'core.dart';

/// Public reading data only. Never serialize a whole API object: it can contain
/// moderation controls, user-specific state, email addresses or other metadata.
Json? publicCopy(Json value, {bool answer = false, bool brief = false}) {
  final status = numOf(value['status']);
  if (!validId(value['id']) ||
      (answer
          ? status != 1
          : (status != 1 && status != 2) || numOf(value['show']) != 1))
    return null;
  final author = obj(value['user_info']);
  final tags = rows(value['tags']);
  return {
    for (final key in [
      'id',
      'question_id',
      'title',
      'show',
      'status',
      'answer_count',
      'vote_count',
      'accepted',
      'accepted_answer_id',
      'metar_kind',
      'create_time',
      'update_time',
      'contains_ai_generated',
      if (!brief) ...['content', 'html', 'description'],
    ])
      if (value[key] is String || value[key] is num || value[key] is bool)
        key: value[key],
    'tags': [
      for (final tag in tags)
        {
          'slug_name': str(tag['slug_name']),
          'display_name': str(tag['display_name']),
        },
    ],
    'user_info': {
      'username': str(author['username']),
      'display_name': str(author['display_name']),
    },
  };
}

class Library {
  Library(this.prefs, {FlutterSecureStorage? secure})
    : vault = secure ?? const FlutterSecureStorage();
  final SharedPreferences prefs;
  final FlutterSecureStorage vault;
  static const session = 'metar.session.v1';
  String scope = 'visitor';
  List<Json> history = [], offline = [];
  List<String> interests = [];
  bool get compact => prefs.getBool('compact') ?? false;
  List<Json> _items(String key) {
    try {
      return rows(jsonDecode(prefs.getString('$scope.$key') ?? '[]'));
    } catch (_) {
      return [];
    }
  }

  void switchAccount(String id) {
    scope = id.isEmpty ? 'visitor' : 'member.$id';
    history = _items('history');
    offline = _items('offline');
    interests = prefs.getStringList('$scope.interests') ?? [];
  }

  Future<void> remember(Json question) async {
    final entry = publicCopy(question, brief: true);
    if (entry == null || prefs.getBool('$scope.noHistory') == true) return;
    history = [
      {...entry, 'seen': DateTime.now().millisecondsSinceEpoch},
      ...history.where((it) => it['id'] != entry['id']).take(99),
    ];
    await prefs.setString('$scope.history', jsonEncode(history));
  }

  Future<void> save(Json question, List<Json> answers) async {
    final q = publicCopy(question);
    if (q == null) throw const ApiFailure(403, 'private', '仅可保存公开帖子');
    final safe = answers
        .where(
          (v) =>
              v['question_id'] == null || str(v['question_id']) == str(q['id']),
        )
        .map((v) => publicCopy(v, answer: true))
        .whereType<Json>()
        .toList();
    final owner = scope;
    final snapshot = {
      'question': q,
      'answers': safe,
      'saved': DateTime.now().millisecondsSinceEpoch,
    };
    final next = [
      snapshot,
      ...offline.where((it) => obj(it['question'])['id'] != q['id']),
    ];
    final text = jsonEncode(next);
    if (next.length > 40 || utf8.encode(text).length > 6000000)
      throw const ApiFailure(413, 'capacity', '离线空间不足，请先删除旧的离线副本');
    if (!await prefs.setString('$scope.offline', text))
      throw const ApiFailure(0, 'disk', '无法写入本机');
    if (scope == owner) offline = next;
  }

  Future<void> removeOffline(String id) async {
    offline = offline
        .where((v) => str(obj(v['question'])['id']) != id)
        .toList();
    await prefs.setString('$scope.offline', jsonEncode(offline));
  }

  Future<void> clearHistory() async {
    history = [];
    await prefs.remove('$scope.history');
  }

  Future<void> choose(List<String> tags) async {
    interests = tags
        .where((t) => t.trim().isNotEmpty)
        .toSet()
        .take(40)
        .toList();
    await prefs.setStringList('$scope.interests', interests);
  }

  // Protected editor drafts belong to one account. Never store chats here.
  String _key(String name) =>
      'metar.$scope.draft.${base64Url.encode(utf8.encode(name))}';
  Future<String?> readDraft(String name) => vault.read(key: _key(name));
  Future<void> writeDraft(String name, String? text) => text == null
      ? vault.delete(key: _key(name))
      : vault.write(key: _key(name), value: text);
  Future<List<String>> drafts() async {
    final prefix = 'metar.$scope.draft.';
    final keys = (await vault.readAll()).keys.where(
      (s) => s.startsWith(prefix),
    );
    return [
      for (final key in keys)
        utf8.decode(base64Url.decode(key.substring(prefix.length))),
    ];
  }
}
