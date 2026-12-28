import 'dart:async';
import 'dart:convert';

import 'package:material_ui/material_ui.dart';

import 'core.dart';
import 'post.dart'
    show PostAiDisclosure, PostByline, PostMarkdown, postTitleStyle;

const _kinds = {
  'discussion': ('讨论', '分享你的想法…'),
  'help': ('求助', '遇到了什么问题？试过哪些办法？'),
  'tutorial': ('教程', '写下步骤和心得…'),
  'resource': ('资源', '介绍资源、来源和用法…'),
  'project': ('项目', '介绍作品和最新进展…'),
  'poll': ('投票', '说说投票的背景…'),
};
const _durations = [1, 3, 7, 30];
const _maxTags = 5;

class ComposePage extends StatelessWidget {
  const ComposePage({
    required this.hub,
    this.questionId,
    this.initialText,
    this.kind,
    super.key,
  });

  final Hub hub;
  final String? questionId;
  final String? initialText;
  final String? kind;

  @override
  Widget build(BuildContext context) => ListenableBuilder(
    listenable: hub,
    builder: (context, _) {
      if (!hub.signedIn || hub.userId.isEmpty) {
        return Scaffold(
          appBar: AppBar(title: Text(questionId == null ? '写帖子' : '写回答')),
          body: SafeArea(
            child: Center(
              child: FilledButton.icon(
                icon: const Icon(Icons.login_rounded),
                label: const Text('登录后继续创作'),
                onPressed: () => hub.requireLogin(context),
              ),
            ),
          ),
        );
      }
      return _Editor(
        key: ValueKey((hub, hub.userId, questionId, kind)),
        page: this,
        owner: hub.userId,
      );
    },
  );
}

class _Editor extends StatefulWidget {
  const _Editor({required super.key, required this.page, required this.owner});
  final ComposePage page;
  final String owner;

  @override
  State<_Editor> createState() => _EditorState();
}

String _slug(Json tag) => str(tag['slug_name']).trim();
String _label(Json tag) => str(tag['display_name'], _slug(tag));
Json _tag(Json tag) => {'slug_name': _slug(tag), 'display_name': _label(tag)};

class _Poll {
  String title = '';
  List<String> options = ['', ''];
  int maxChoices = 1;
  int days = 7;

  _Poll([Json? saved]) {
    if (saved == null || saved.isEmpty) return;
    title = saved['title'] as String;
    options = List<String>.from(saved['options'] as List);
    maxChoices = numOf(saved['max_choices']);
    days = numOf(saved['days']);
    if (options.length < 2 ||
        options.length > 10 ||
        maxChoices < 1 ||
        maxChoices > options.length ||
        !_durations.contains(days)) {
      throw const FormatException();
    }
  }

  Json toJson({bool trim = false}) => {
    'title': trim ? title.trim() : title,
    'options': trim ? options.map((v) => v.trim()).toList() : options,
    'max_choices': maxChoices,
    'days': days,
  };

  String? validate() {
    bool valid(String text, int max) =>
        text.isNotEmpty &&
        text.runes.length <= max &&
        !RegExp(r'[\x00-\x1f\x7f]').hasMatch(text);
    if (!valid(title.trim(), 160)) return '请填写投票题目，不超过 160 个字符';
    final seen = <String>{};
    for (final option in options) {
      if (!valid(option.trim(), 100)) return '请填完整所有选项，每项不超过 100 个字符';
      if (!seen.add(option.trim().toLowerCase())) return '投票选项不能重复';
    }
    return null;
  }
}

// A single account-scoped record keeps the poll and its post together. Once
// Answer returns an ID, the only outstanding write is the original poll command.
class _Draft {
  String kind;
  String title = '';
  String content = '';
  bool ai = false;
  List<Json> tags = [];
  _Poll poll = _Poll();
  String postId = '';
  String pollKey = '';
  bool pendingReview = false;
  bool uncertain = false;

  _Draft(this.kind, String? saved) {
    if (saved == null || saved.isEmpty) return;
    // A plain-text answer may predate the structured editor.
    if (!saved.trimLeft().startsWith('{')) {
      content = saved;
      return;
    }
    final data = obj(jsonDecode(saved));
    content = data['content'] as String;
    ai = data['contains_ai_generated'] == true;
    uncertain = data['uncertain'] == true;
    if (kind.isEmpty) return;
    kind = str(data['metar_kind'], kind);
    if (!_kinds.containsKey(kind)) throw const FormatException();
    title = str(data['title']);
    tags = rows(data['tags']).map(_tag).toList();
    poll = _Poll(obj(data['poll']));
    postId = str(data['post_id']);
    pollKey = str(data['poll_key']);
    pendingReview = data['pending_review'] == true;
    if (postId.isNotEmpty &&
        (!isPoll ||
            !validId(postId) ||
            pollKey.isEmpty ||
            poll.validate() != null)) {
      throw const FormatException();
    }
  }

  bool get isPoll => kind == 'poll';
  bool get attaching => postId.isNotEmpty;

  Json payload(String? questionId) => {
    if (questionId != null)
      'question_id': questionId
    else ...{
      'title': title.trim(),
      'metar_kind': kind,
      'tags': tags,
    },
    // Keep Markdown indentation intact. Answer renders the HTML server-side.
    'content': content,
    'contains_ai_generated': ai,
  };

  String encode() => jsonEncode({
    'content': content,
    'contains_ai_generated': ai,
    if (uncertain) 'uncertain': true,
    if (kind.isNotEmpty) ...{
      'title': title,
      'metar_kind': kind,
      'tags': tags,
      'poll': poll.toJson(),
      if (attaching) ...{
        'post_id': postId,
        'poll_key': pollKey,
        'pending_review': pendingReview,
      },
    },
  });

  String? validate(Json settings, Json question, String? questionId) {
    if (content.runes.length > 65535) return '正文不能超过 65535 个字符';
    if (questionId != null) {
      if (!validId(questionId)) return '找不到要回答的帖子';
      if (numOf(question['status']) == 2) return '该帖已关闭，无法回答';
      if ((question['status'] != null && numOf(question['status']) != 1) ||
          numOf(question['show']) == 2)
        return '原帖暂不可见，无法回答';
      if (question['answered'] == true && settings['restrict_answer'] == true) {
        return '你已回答过这个问题，请到原帖编辑已有回答';
      }
      if (content.trim().runes.length < 6) return '回答至少需要 6 个字符';
      return null;
    }
    final length = title.trim().runes.length;
    if (length < 6 || length > 150) return '标题需要 6–150 个字符';
    // CheckAddQuestion uses Go len(content) for this configurable minimum.
    final min = numOf(settings['min_content']);
    if (utf8.encode(content.trim()).length < min) return '正文太短，至少需要 $min 字节';
    final count = numOf(settings['min_tags']);
    if (tags.length < count) return '请至少选择 $count 个标签';
    if (tags.length > _maxTags) return '最多选择 $_maxTags 个标签';
    final recommended = rows(settings['recommend_tags']).map(_slug).toSet();
    if (settings['required_tag'] == true &&
        recommended.isNotEmpty &&
        !tags.any((tag) => recommended.contains(_slug(tag)))) {
      return '请至少选择一个推荐标签';
    }
    return isPoll ? poll.validate() : null;
  }
}

class _EditorState extends State<_Editor> with WidgetsBindingObserver {
  late final Hub _hub = widget.page.hub;
  late final String? _qid = widget.page.questionId;
  late final String _kind = _answer
      ? ''
      : (_kinds.containsKey(widget.page.kind)
            ? widget.page.kind!
            : 'discussion');
  // A new, explicitly preselected kind must not replace the general post draft.
  late final String _key = _answer
      ? 'answer:$_qid'
      : (_kind == 'discussion' ? 'question' : 'question:$_kind');
  final _body = TextEditingController();
  final _focus = FocusNode();
  final _scroll = ScrollController();
  double _editOffset = 0;
  final _editor = GlobalKey();
  late _Draft _draft;
  Json _settings = {}, _question = {};
  bool _loading = true, _readFailed = false, _contextFailed = false;
  bool _preview = false, _uploading = false, _submitting = false;
  bool _dirty = false, _saveFailed = false, _restored = false;
  bool _appended = false, _confirming = false;
  String? _successId;
  Timer? _timer;
  Future<bool> _writes = Future.value(true);
  int _revision = 0;

  bool get _answer => _qid != null;
  bool get _active => mounted && _hub.signedIn && _hub.userId == widget.owner;
  bool get _busy => _confirming || _uploading || _submitting;
  bool get _done => _successId != null;

  @override
  void initState() {
    super.initState();
    WidgetsBinding.instance.addObserver(this);
    _restore();
    _loadContext();
  }

  Future<void> _restore() async {
    try {
      final text = await _hub.readDraft(_key);
      if (!_active) return;
      _draft = _Draft(_kind, text);
      _restored = text != null && text.isNotEmpty;
      final incoming = widget.page.initialText ?? '';
      if (incoming.trim().isNotEmpty &&
          !_draft.attaching &&
          _draft.content != incoming &&
          !_draft.content.endsWith('\n\n$incoming')) {
        // The discussion screen already reviewed and escaped this selection.
        // Never replace the user's Markdown, disclosure, or existing draft.
        if (_draft.content.isNotEmpty) _draft.content += '\n\n';
        _draft.content += incoming;
        _appended = true;
      }
      _body.value = TextEditingValue(
        text: _draft.content,
        selection: TextSelection.collapsed(offset: _draft.content.length),
      );
      setState(() => _loading = false);
      if (_appended) await _save();
    } catch (_) {
      if (_active) setState(() => _readFailed = true);
    }
  }

  // The editor is local-first. A failed lookup must not hide an existing draft
  // or silently change its tags. Answer always enforces final permissions.
  Future<void> _loadContext() async {
    if (_contextFailed) setState(() => _contextFailed = false);
    try {
      await Future.wait([
        _hub.api.get('/siteinfo').then((data) {
          if (_active) setState(() => _settings = obj(obj(data)['site_write']));
        }),
        if (_answer && validId(_qid))
          _hub.api.get('/question/info', {'id': _qid}).then((data) {
            if (_active) setState(() => _question = obj(data));
          }),
      ]);
    } catch (_) {
      if (_active) setState(() => _contextFailed = true);
    }
  }

  void _change() {
    _timer?.cancel();
    _revision++;
    setState(() => _dirty = true);
    _timer = Timer(const Duration(milliseconds: 400), _save);
  }

  // Serialize writes, including the final delete. A slow autosave must never
  // resurrect a successfully submitted draft or overtake a newer edit.
  Future<bool> _save({bool clear = false}) {
    _timer?.cancel();
    final revision = ++_revision;
    final value = clear ? null : _draft.encode();
    final owner = widget.owner;
    final key = _key;
    final hub = _hub;
    return _writes = _writes.then((_) async {
      if (!hub.signedIn || hub.userId != owner) return false;
      var ok = false;
      try {
        await hub.writeDraft(key, value);
        ok = true;
      } catch (_) {
        // Keep the editor intact, with a visible manual retry.
      }
      if (_active && revision == _revision) {
        setState(() {
          _saveFailed = !ok;
          _dirty = !ok;
          _restored = ok && !clear;
        });
      }
      return ok;
    });
  }

  @override
  void didChangeAppLifecycleState(AppLifecycleState state) {
    if (state != AppLifecycleState.resumed &&
        _timer?.isActive == true &&
        _active) {
      unawaited(_save());
    }
  }

  @override
  void dispose() {
    WidgetsBinding.instance.removeObserver(this);
    if (_timer?.isActive == true && _active) unawaited(_save());
    _timer?.cancel();
    _body.dispose();
    _focus.dispose();
    _scroll.dispose();
    super.dispose();
  }

  Future<bool> _confirm(
    String title,
    String message,
    String action, {
    String cancel = '取消',
  }) async {
    void close(BuildContext dialog, bool confirmed) {
      if (ModalRoute.isCurrentOf(dialog) == true) {
        Navigator.pop(dialog, confirmed);
      }
    }

    return await showDialog<bool>(
          context: context,
          builder: (dialog) => AlertDialog(
            title: Text(title),
            scrollable: true,
            content: Text(message),
            actions: [
              TextButton(
                onPressed: () => close(dialog, false),
                child: Text(cancel),
              ),
              FilledButton(
                onPressed: () => close(dialog, true),
                child: Text(action),
              ),
            ],
          ),
        ) ==
        true;
  }

  void _togglePreview() {
    if (_busy) return;
    FocusScope.of(context).unfocus();
    if (!_preview && _scroll.hasClients) _editOffset = _scroll.offset;
    setState(() => _preview = !_preview);
    WidgetsBinding.instance.addPostFrameCallback((_) {
      if (!_active || !_scroll.hasClients) return;
      _scroll.jumpTo(
        _preview ? 0 : _editOffset.clamp(0.0, _scroll.position.maxScrollExtent),
      );
    });
  }

  Future<void> _back() async {
    if (_busy) return;
    if (_preview) {
      _togglePreview();
      return;
    }
    if (_dirty && !_done) {
      final ok = await _save();
      if (!_active || _busy) return;
      if (!ok && !await _confirm('草稿未保存', '离开会丢失本次修改。要继续吗？', '仍然离开')) return;
    }
    if (mounted &&
        _active &&
        ModalRoute.isCurrentOf(context) == true &&
        Navigator.canPop(context)) {
      Navigator.pop(context);
    }
  }

  // A permanently unavailable poll plugin must not lock the post editor.
  // Never discard the recovery record on an error or ordinary navigation.
  Future<void> _forgetPoll() async {
    if (_busy || !_draft.attaching) return;
    _confirming = true;
    try {
      final consent = await _confirm(
        '清除投票恢复记录？',
        '只清除这台设备上的记录，不删除帖子或已经保存的投票。清除后将无法从这里重试。',
        '确认清除',
      );
      if (!consent || !_active || !await _save(clear: true) || !_active) return;
      _newPost();
    } finally {
      _confirming = false;
      if (_active) setState(() {});
    }
  }

  void _newPost() {
    _body.clear();
    setState(() {
      _successId = null;
      _draft = _Draft(_kind, null);
      _appended = false;
    });
  }

  Future<void> _submit() async {
    if (!_active || _busy || _done || (!_preview && !_draft.attaching)) return;
    final retry = _draft.attaching;
    if (!retry) {
      final error = _draft.validate(_settings, _question, _qid);
      if (error != null) {
        toast(context, error);
        return;
      }
    }
    _confirming = true;
    try {
      final target = _answer ? '回答' : '帖子';
      final consent = await _confirm(
        retry ? '继续保存投票？' : '公开发布$target？',
        retry
            ? '帖子已经提交。本次只保存刚才预览的投票，不会重复发帖。'
            : '${_draft.uncertain ? '上次提交结果未知。请先在个人主页核对，避免重复发布。\n\n' : ''}'
                  '请确认已核对全文和 AI 标注，已移除隐私信息并获准引用他人内容。'
                  '${_draft.isPoll ? '\n发布后不能修改投票题目、选项和期限。' : ''}',
        retry ? '确认重试' : '确认发布',
        cancel: retry ? '稍后再试' : '再看看',
      );
      if (!_active || !consent) return;
      setState(() => _submitting = true);
      if (!retry) {
        // Native Answer writes are not replay-safe. An interruption, malformed
        // receipt or timeout must leave a warning rather than an automatic retry.
        final wasUncertain = _draft.uncertain;
        _draft.uncertain = true;
        if (!await _save() || !_active) {
          _draft.uncertain = wasUncertain;
          return;
        }
        final response = obj(
          await _hub.api.post(
            _answer ? '/answer' : '/question',
            _draft.payload(_qid),
          ),
        );
        if (!_active) return;
        final info = _answer ? obj(response['info']) : response;
        final id = str(info['id']).trim();
        if (!validId(id)) throw const FormatException();
        _draft.uncertain = false;
        _draft.pendingReview = numOf(info['status']) == 11;
        if (!_draft.isPoll) {
          await _finish(id);
          return;
        }
        _draft.postId = id;
        _draft.pollKey = requestId();
        setState(() => _preview = false);
      }
      // Persist the exact command before attaching it. Restoring this record
      // opens a read-only recovery screen; it never replays either write itself.
      if (!await _save() || !_active) return;
      final receipt = obj(
        await _hub.api.post('/metar/polls/command', {
          'op': 'create',
          'question_id': _draft.postId,
          'config': _draft.poll.toJson(trim: true),
          'version': 0,
        }, key: _draft.pollKey),
      );
      if (!_active) return;
      if (receipt['ok'] != true) throw const FormatException();
      await _finish(_draft.postId);
    } catch (error) {
      if (!_active) return;
      if (!_draft.attaching &&
          error is ApiFailure &&
          error.status >= 400 &&
          error.status < 500 &&
          error.status != 408) {
        _draft.uncertain = false;
        await _save();
      }
      if (mounted && _active) showFailure(context, error);
    } finally {
      _confirming = false;
      if (_active) setState(() => _submitting = false);
    }
  }

  Future<void> _finish(String id) async {
    setState(() {
      _successId = id;
      _preview = false;
    });
    _body.clear();
    final cleared = await _save(clear: true);
    if (!mounted || !_active || !cleared) return;
    if (ModalRoute.isCurrentOf(context) == true && Navigator.canPop(context)) {
      toast(context, _successMessage);
      Navigator.pop(context);
    }
  }

  String get _successMessage =>
      _draft.pendingReview ? '提交成功，等待审核' : (_answer ? '回答已发布' : '帖子已发布');

  Future<void> _chooseTags() async {
    FocusScope.of(context).unfocus();
    final result = await showModalBottomSheet<List<Json>>(
      context: context,
      isScrollControlled: true,
      useSafeArea: true,
      showDragHandle: true,
      backgroundColor: _colors.surface,
      builder: (_) => _TagSheet(
        hub: _hub,
        owner: widget.owner,
        selected: _draft.tags,
        settings: _settings,
      ),
    );
    if (!_active || result == null || _busy) return;
    _draft.tags = result;
    _change();
  }

  // Use UTF-16 offsets from TextSelection; string length limits use runes.
  void _insert(String prefix, [String suffix = '', bool image = false]) {
    final value = _body.value;
    final selection = value.selection;
    final end = selection.isValid ? selection.end : value.text.length;
    final start = selection.isValid && !image ? selection.start : end;
    final selected = value.text.substring(start, end);
    final insert = '$prefix$selected$suffix';
    final text = value.text.replaceRange(start, end, insert);
    _body.value = TextEditingValue(
      text: text,
      selection: TextSelection(
        baseOffset: start + prefix.length,
        extentOffset: end + prefix.length,
      ),
    );
    _draft.content = text;
    _change();
    _focus.requestFocus();
    final field = _editor.currentContext;
    if (field != null && value.text.isEmpty) Scrollable.ensureVisible(field);
  }

  Future<void> _upload() async {
    if (_busy || _preview || !_active) return;
    _confirming = true;
    try {
      final consent = await _confirm(
        '插入图片？',
        '选中后图片将上传到公开图床。即使未发布，有链接的人也能查看，请勿选择私密图片。',
        '选择并上传',
      );
      if (!_active || !consent) return;
      setState(() => _uploading = true);
      final picked = await _hub.api.pickAndUploadImage();
      if (!_active || picked == null) return;
      final url = imageUrl(picked);
      if (url == null) throw const FormatException();
      final escaped = url.replaceAll('(', '%28').replaceAll(')', '%29');
      _insert('![图片]($escaped)\n', '', true);
    } catch (error) {
      if (mounted && _active) showFailure(context, error);
    } finally {
      _confirming = false;
      if (_active) setState(() => _uploading = false);
    }
  }

  ColorScheme get _colors => Theme.of(context).colorScheme;
  TextTheme get _text => Theme.of(context).textTheme;

  @override
  Widget build(BuildContext context) {
    final ready = !_loading && !_done;
    final recovery = ready && _draft.attaching;
    final title = _done
        ? '提交成功'
        : recovery
        ? '恢复投票'
        : _preview
        ? '发布预览'
        : _answer
        ? '写回答'
        : '写帖子';
    return PopScope(
      canPop: !_busy && !_preview && (!_dirty || _done),
      onPopInvokedWithResult: (didPop, _) {
        if (!didPop) _back();
      },
      child: Scaffold(
        backgroundColor: _colors.surface,
        appBar: AppBar(
          backgroundColor: _colors.surface,
          scrolledUnderElevation: 0,
          centerTitle: false,
          titleSpacing: _preview || Navigator.canPop(context) ? 0 : 18,
          leading: _preview || Navigator.canPop(context)
              ? IconButton(
                  tooltip: _preview
                      ? '返回编辑'
                      : MaterialLocalizations.of(context).backButtonTooltip,
                  icon: Icon(
                    _preview
                        ? Icons.arrow_back_ios_new_rounded
                        : Icons.close_rounded,
                    size: 21,
                  ),
                  onPressed: _busy ? null : _back,
                )
              : null,
          title: FittedBox(
            fit: BoxFit.scaleDown,
            child: Text(
              title,
              style: _text.titleMedium?.copyWith(fontWeight: FontWeight.w700),
            ),
          ),
          actions: [
            if (ready && !recovery)
              Padding(
                padding: const EdgeInsets.only(right: 14),
                child: FilledButton.icon(
                  style: FilledButton.styleFrom(
                    backgroundColor: _preview
                        ? _colors.primary
                        : _colors.primaryContainer,
                    foregroundColor: _preview
                        ? _colors.onPrimary
                        : _colors.primary,
                    minimumSize: const Size(0, 36),
                    shape: const StadiumBorder(),
                    padding: const EdgeInsets.symmetric(horizontal: 15),
                    textStyle: _text.labelLarge?.copyWith(
                      fontWeight: FontWeight.w700,
                    ),
                  ),
                  onPressed: _busy
                      ? null
                      : _preview
                      ? _submit
                      : _togglePreview,
                  icon: _submitting
                      ? const _Spinner()
                      : Icon(
                          _preview
                              ? Icons.arrow_upward_rounded
                              : Icons.visibility_outlined,
                          size: 17,
                        ),
                  label: Text(_preview ? '发布' : '预览'),
                ),
              ),
          ],
        ),
        body: SafeArea(
          top: false,
          child: Align(
            alignment: Alignment.topCenter,
            child: ConstrainedBox(
              constraints: const BoxConstraints(maxWidth: 720),
              child: _readFailed
                  ? FailureView(
                      message: '无法读取草稿，已暂停编辑以免覆盖原文',
                      retry: () {
                        setState(() => _readFailed = false);
                        _restore();
                      },
                    )
                  : _loading
                  ? const Center(child: CircularProgressIndicator())
                  : _done
                  ? _completed()
                  : _page(recovery),
            ),
          ),
        ),
      ),
    );
  }

  Widget _completed() => Center(
    child: SingleChildScrollView(
      padding: const EdgeInsets.all(24),
      child: Column(
        mainAxisSize: MainAxisSize.min,
        children: [
          Icon(Icons.check_circle_rounded, size: 52, color: _colors.primary),
          const SizedBox(height: 18),
          Text(_successMessage, style: _text.titleLarge),
          const SizedBox(height: 18),
          if (_saveFailed) _saveWarning(),
          if (!_draft.pendingReview)
            FilledButton(
              onPressed: () => _hub.openPost(
                context,
                _qid ?? _successId!,
                answerId: _answer ? _successId : null,
              ),
              child: const Text('查看帖子'),
            ),
          if (Navigator.canPop(context))
            TextButton(onPressed: _back, child: const Text('完成'))
          else if (!_answer && !_saveFailed)
            TextButton(
              onPressed: _busy ? null : _newPost,
              child: const Text('再写一篇'),
            ),
        ],
      ),
    ),
  );

  Widget _page(bool recovery) {
    final editing = !recovery && !_preview;
    return Column(
      children: [
        if (_uploading || _submitting)
          const LinearProgressIndicator(minHeight: 2),
        Expanded(
          child: SingleChildScrollView(
            controller: _scroll,
            keyboardDismissBehavior: ScrollViewKeyboardDismissBehavior.onDrag,
            padding: const EdgeInsets.fromLTRB(18, 12, 18, 24),
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.stretch,
              children: [
                if (_saveFailed) _saveWarning(),
                if (_draft.uncertain && !_submitting)
                  _notice('上次提交结果未确认。请先到个人主页核对，避免重复发布。', warning: true),
                if (recovery) ...[
                  _notice(
                    _submitting
                        ? '帖子已提交，正在保存投票…'
                        : '帖子已提交，投票尚未确认。重试只会保存这份投票，不会重复发帖。',
                    warning: !_submitting,
                  ),
                  Text(_draft.title, style: _text.titleLarge),
                  const SizedBox(height: 16),
                  _pollPreview(),
                  const SizedBox(height: 16),
                  FilledButton(
                    onPressed: _busy ? null : _submit,
                    child: const Text('重试保存投票'),
                  ),
                  if (!_draft.pendingReview)
                    TextButton(
                      onPressed: _busy
                          ? null
                          : () => _hub.openPost(context, _draft.postId),
                      child: const Text('查看原帖'),
                    ),
                  TextButton(
                    onPressed: _busy ? null : _forgetPoll,
                    child: Text('清除本机恢复记录', style: _text.bodySmall),
                  ),
                ] else ...[
                  if (_contextFailed)
                    _notice(
                      _answer ? '原帖信息或撰写设置加载失败' : '撰写设置加载失败',
                      action: _loadContext,
                    ),
                  if (_answer) _questionTitle(),
                  if (_appended && editing) _notice('已追加到草稿。公开前请检查引用和隐私。'),
                  if (editing)
                    AbsorbPointer(absorbing: _busy, child: _form())
                  else
                    _review(),
                ],
              ],
            ),
          ),
        ),
        if (editing) _toolbar(),
        if (_preview)
          Padding(
            padding: const EdgeInsets.symmetric(horizontal: 18, vertical: 8),
            child: SizedBox(
              width: double.infinity,
              child: TextButton.icon(
                style: TextButton.styleFrom(
                  foregroundColor: _colors.primary,
                  backgroundColor: _colors.primaryContainer,
                  minimumSize: const Size(0, 46),
                  shape: const StadiumBorder(),
                ),
                onPressed: _busy ? null : _togglePreview,
                icon: const Icon(Icons.edit_outlined, size: 18),
                label: const Text('继续编辑'),
              ),
            ),
          ),
      ],
    );
  }

  Widget _questionTitle() => Container(
    margin: const EdgeInsets.only(bottom: 18),
    padding: const EdgeInsets.only(left: 12),
    decoration: BoxDecoration(
      border: Border(left: BorderSide(color: _colors.primary, width: 3)),
    ),
    child: Text(
      str(_question['title'], '帖子 #$_qid'),
      style: _text.titleMedium?.copyWith(
        fontSize: 18,
        height: 1.5,
        fontWeight: FontWeight.w700,
      ),
    ),
  );

  Widget _saveWarning() => _notice(
    _done ? '内容已提交，本机草稿尚未清除' : '草稿未能存到本机',
    warning: true,
    action: () => _save(clear: _done),
  );

  Widget _notice(String message, {bool warning = false, VoidCallback? action}) {
    final color = warning ? _colors.error : _colors.primary;
    return Container(
      decoration: BoxDecoration(
        color: color.withValues(alpha: 0.08),
        borderRadius: BorderRadius.circular(14),
      ),
      padding: const EdgeInsets.symmetric(horizontal: 14, vertical: 12),
      margin: const EdgeInsets.only(bottom: 12),
      child: Row(
        children: [
          Icon(
            warning ? Icons.error_outline_rounded : Icons.info_outline_rounded,
            color: color,
            size: 18,
          ),
          const SizedBox(width: 8),
          Expanded(
            child: Text(
              message,
              style: _text.bodyMedium?.copyWith(color: color, height: 1.5),
            ),
          ),
          if (action != null)
            TextButton(
              onPressed: _busy ? null : action,
              child: const Text('重试'),
            ),
        ],
      ),
    );
  }

  // Keep the writing surface borderless even when the app theme outlines
  // focused form fields (poll options and search still use that treatment).
  InputDecoration _writingHint(String hint, TextStyle? style) =>
      InputDecoration.collapsed(
        hintText: hint,
        hintStyle: style?.copyWith(color: _colors.outline),
      ).copyWith(
        focusedBorder: InputBorder.none,
        enabledBorder: InputBorder.none,
      );

  Widget _form() => Column(
    crossAxisAlignment: CrossAxisAlignment.stretch,
    children: [
      if (!_answer) ...[
        _kindPicker(),
        const SizedBox(height: 18),
        TextFormField(
          key: const ValueKey('post-title'),
          initialValue: _draft.title,
          style: postTitleStyle(context),
          decoration: _writingHint('写个标题', postTitleStyle(context)),
          keyboardType: TextInputType.text,
          textInputAction: TextInputAction.next,
          maxLines: null,
          onChanged: (text) {
            _draft.title = text;
            _change();
          },
        ),
        Divider(
          height: 32,
          color: _colors.outlineVariant.withValues(alpha: .65),
        ),
      ],
      TextField(
        key: _editor,
        controller: _body,
        focusNode: _focus,
        minLines: _draft.isPoll ? 4 : 9,
        maxLines: null,
        keyboardType: TextInputType.multiline,
        textCapitalization: TextCapitalization.sentences,
        style: _text.bodyLarge?.copyWith(
          fontSize: 16,
          height: 1.8,
          letterSpacing: .1,
        ),
        decoration: _writingHint(
          _answer ? '分享你的解决方法…' : _kinds[_draft.kind]!.$2,
          _text.bodyLarge?.copyWith(height: 1.8),
        ),
        onChanged: (text) {
          _draft.content = text;
          _change();
        },
      ),
      Divider(height: 28, color: _colors.outlineVariant.withValues(alpha: .65)),
      if (!_answer) _tags(),
      if (_draft.isPoll) _pollForm(),
      PostAiDisclosure(
        explain: true,
        value: _draft.ai,
        onChanged: (enabled) {
          _draft.ai = enabled;
          _change();
        },
      ),
    ],
  );

  Widget _kindPicker() => LayoutBuilder(
    builder: (context, constraints) {
      final labelWidth = MediaQuery.textScalerOf(context).scale(13) * 2 + 18;
      final columns = constraints.maxWidth >= labelWidth * 6
          ? 6
          : constraints.maxWidth >= labelWidth * 3
          ? 3
          : 2;
      return Wrap(
        spacing: 4,
        runSpacing: 4,
        children: [
          for (final entry in _kinds.entries)
            SizedBox(
              width: ((constraints.maxWidth + 4) / columns - 4).floorToDouble(),
              child: Semantics(
                selected: entry.key == _draft.kind,
                child: TextButton(
                  style: TextButton.styleFrom(
                    padding: EdgeInsets.zero,
                    minimumSize: const Size(0, 36),
                    backgroundColor: entry.key == _draft.kind
                        ? _colors.primaryContainer
                        : null,
                    foregroundColor: entry.key == _draft.kind
                        ? _colors.primary
                        : _colors.onSurfaceVariant,
                    shape: RoundedRectangleBorder(
                      borderRadius: BorderRadius.circular(11),
                    ),
                    textStyle: _text.labelLarge?.copyWith(
                      fontSize: 13,
                      fontWeight: entry.key == _draft.kind
                          ? FontWeight.w700
                          : FontWeight.w500,
                    ),
                  ),
                  onPressed: () {
                    if (entry.key == _draft.kind) return;
                    _draft.kind = entry.key;
                    _change();
                  },
                  child: Text(entry.value.$1),
                ),
              ),
            ),
        ],
      );
    },
  );

  Widget _tags() => Wrap(
    spacing: 8,
    runSpacing: 2,
    crossAxisAlignment: WrapCrossAlignment.center,
    children: [
      for (final tag in _draft.tags)
        _tagChip(context, '# ${_label(tag)}', () {
          _draft.tags.remove(tag);
          _change();
        }),
      if (_draft.tags.length < _maxTags)
        TextButton.icon(
          style: TextButton.styleFrom(
            minimumSize: const Size(0, 34),
            padding: const EdgeInsets.symmetric(horizontal: 10),
            backgroundColor: _colors.surfaceContainerLow,
            shape: RoundedRectangleBorder(
              borderRadius: BorderRadius.circular(10),
            ),
          ),
          onPressed: _chooseTags,
          icon: const Icon(Icons.tag_rounded, size: 17),
          label: const Text('添加标签'),
        ),
    ],
  );

  Widget _toolbar() {
    final status = _saveFailed
        ? '未保存'
        : _dirty
        ? '保存中'
        : _restored
        ? '本机已存'
        : 'Markdown';
    final color = _saveFailed ? _colors.error : _colors.onSurfaceVariant;
    return Container(
      padding: const EdgeInsets.symmetric(horizontal: 10, vertical: 6),
      decoration: BoxDecoration(
        color: _colors.surface,
        border: Border(
          top: BorderSide(
            color: _colors.outlineVariant.withValues(alpha: .65),
            width: .75,
          ),
        ),
      ),
      child: Row(
        children: [
          IconButton(
            tooltip: '插入图片',
            style: IconButton.styleFrom(
              foregroundColor: _colors.primary,
              backgroundColor: _colors.primaryContainer,
              shape: RoundedRectangleBorder(
                borderRadius: BorderRadius.circular(12),
              ),
            ),
            onPressed: _busy ? null : _upload,
            icon: _uploading
                ? const _Spinner()
                : const Icon(Icons.add_photo_alternate_outlined, size: 22),
          ),
          const SizedBox(width: 4),
          Expanded(child: LayoutBuilder(builder: _formatTools)),
          Container(
            margin: const EdgeInsets.only(left: 6, right: 4),
            padding: const EdgeInsets.only(left: 10),
            // Reserve a stable slot so autosave doesn't move the tools.
            width: MediaQuery.textScalerOf(context)
                .scale(76)
                .clamp(76.0, 112.0),
            decoration: BoxDecoration(
              border: Border(left: BorderSide(color: _colors.outlineVariant)),
            ),
            child: DefaultTextStyle(
              style: _text.labelSmall!.copyWith(
                color: color,
                height: 1.5,
                fontWeight: FontWeight.w600,
              ),
              maxLines: 1,
              overflow: TextOverflow.ellipsis,
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.end,
                mainAxisSize: MainAxisSize.min,
                children: [
                  Text(status),
                  Text('${_draft.content.runes.length} 字'),
                ],
              ),
            ),
          ),
        ],
      ),
    );
  }

  Widget _formatTools(BuildContext context, BoxConstraints constraints) {
    const tools = [
      ('加粗', Icons.format_bold_rounded, '**', '**'),
      ('代码', Icons.code_rounded, '`', '`'),
      ('标题', Icons.title_rounded, '## ', ''),
      ('引用', Icons.format_quote_rounded, '> ', ''),
      ('列表', Icons.format_list_bulleted_rounded, '- ', ''),
    ];
    // Leave the status and image action visible without clipping the last tool.
    final slots = (constraints.maxWidth / 42).floor().clamp(1, tools.length);
    final visible = slots == tools.length ? slots : slots - 1;
    return Row(
      children: [
        for (final tool in tools.take(visible))
          Flexible(
            child: IconButton(
              tooltip: tool.$1,
              color: _colors.onSurface,
              icon: Icon(tool.$2, size: 22),
              onPressed: _busy ? null : () => _insert(tool.$3, tool.$4),
            ),
          ),
        if (visible < tools.length)
          Flexible(
            child: PopupMenuButton<int>(
              tooltip: '更多格式',
              enabled: !_busy,
              icon: const Icon(Icons.more_horiz_rounded),
              itemBuilder: (_) => [
                for (var i = visible; i < tools.length; i++)
                  PopupMenuItem(
                    value: i,
                    child: Row(
                      mainAxisSize: MainAxisSize.min,
                      children: [
                        Icon(tools[i].$2, size: 20),
                        const SizedBox(width: 10),
                        Text(tools[i].$1),
                      ],
                    ),
                  ),
              ],
              onSelected: (i) => _insert(tools[i].$3, tools[i].$4),
            ),
          ),
      ],
    );
  }

  Widget _pollForm() {
    final poll = _draft.poll;
    InputDecoration field(String title) => InputDecoration(
      labelText: title,
      filled: true,
      fillColor: _colors.surface,
      border: OutlineInputBorder(
        borderRadius: BorderRadius.circular(12),
        borderSide: BorderSide.none,
      ),
    );
    return _pollPanel([
      TextFormField(
        initialValue: poll.title,
        decoration: field('投票题目'),
        onChanged: (value) {
          poll.title = value;
          _change();
        },
      ),
      for (var i = 0; i < poll.options.length; i++) ...[
        const SizedBox(height: 10),
        TextFormField(
          key: ValueKey((poll.options.length, i)),
          initialValue: poll.options[i],
          decoration: field('选项 ${i + 1}').copyWith(
            suffixIcon: poll.options.length == 2
                ? null
                : IconButton(
                    tooltip: '删除选项 ${i + 1}',
                    icon: const Icon(
                      Icons.remove_circle_outline_rounded,
                      size: 19,
                    ),
                    onPressed: () {
                      poll.options.removeAt(i);
                      if (poll.maxChoices > poll.options.length)
                        poll.maxChoices--;
                      _change();
                    },
                  ),
          ),
          onChanged: (value) {
            poll.options[i] = value;
            _change();
          },
        ),
      ],
      if (poll.options.length < 10)
        Align(
          alignment: AlignmentDirectional.centerStart,
          child: TextButton.icon(
            onPressed: () {
              poll.options.add('');
              _change();
            },
            icon: const Icon(Icons.add_rounded),
            label: const Text('添加选项'),
          ),
        ),
      Wrap(
        spacing: 10,
        runSpacing: 8,
        children: [
          _pollMenu(poll.maxChoices, {
            for (var i = 1; i <= poll.options.length; i++) i: _limit(i),
          }, (value) => poll.maxChoices = value),
          _pollMenu(poll.days, {
            for (final day in _durations) day: '$day 天后截止',
          }, (value) => poll.days = value),
        ],
      ),
    ]);
  }

  Widget _pollMenu(
    int value,
    Map<int, String> labels,
    ValueChanged<int> update,
  ) => PopupMenuButton<int>(
    initialValue: value,
    onSelected: (next) {
      update(next);
      _change();
    },
    itemBuilder: (_) => [
      for (final entry in labels.entries)
        PopupMenuItem(value: entry.key, child: Text(entry.value)),
    ],
    child: Padding(
      padding: const EdgeInsets.symmetric(vertical: 10),
      child: Row(
        mainAxisSize: MainAxisSize.min,
        children: [
          Flexible(
            child: Text(
              labels[value]!,
              style: _text.labelLarge?.copyWith(color: _colors.primary),
            ),
          ),
          Icon(Icons.expand_more_rounded, size: 18, color: _colors.primary),
        ],
      ),
    ),
  );

  String _limit(int count) => count == 1 ? '单选' : '最多选 $count 项';

  Widget _pollPanel(List<Widget> children) => Container(
    margin: const EdgeInsets.symmetric(vertical: 12),
    padding: const EdgeInsets.all(14),
    decoration: BoxDecoration(
      color: _colors.primary.withValues(alpha: .06),
      borderRadius: BorderRadius.circular(18),
    ),
    child: Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: children,
    ),
  );

  Widget _pollPreview() {
    final poll = _draft.poll;
    return _pollPanel([
      Text(
        poll.title.trim(),
        style: _text.titleMedium?.copyWith(fontWeight: FontWeight.w700),
      ),
      Text(
        '${_limit(poll.maxChoices)} · ${poll.days} 天后截止',
        style: _text.bodySmall,
      ),
      for (final option in poll.options)
        Padding(
          padding: const EdgeInsets.only(top: 12),
          child: Row(
            children: [
              Icon(
                poll.maxChoices == 1
                    ? Icons.circle_outlined
                    : Icons.check_box_outline_blank_rounded,
                color: _colors.primary,
                size: 18,
              ),
              const SizedBox(width: 10),
              Expanded(child: Text(option.trim())),
            ],
          ),
        ),
    ]);
  }

  Widget _review() {
    final problem = _draft.validate(_settings, _question, _qid);
    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        if (problem != null) _notice(problem, warning: true),
        PostByline(
          user: obj(_hub.user),
          kind: _answer ? null : _kinds[_draft.kind]!.$1,
          size: _answer ? 36 : 42,
          meta: _draft.ai ? '含 AI 生成内容' : '未标注 AI 生成内容',
        ),
        const SizedBox(height: 14),
        if (!_answer) ...[
          Text(_draft.title.trim(), style: postTitleStyle(context)),
          const SizedBox(height: 14),
        ],
        if (_draft.content.trim().isNotEmpty)
          PostMarkdown(hub: _hub, data: _draft.content, preview: true)
        else
          Text(
            '暂无正文',
            style: _text.bodyMedium?.copyWith(color: _colors.onSurfaceVariant),
          ),
        if (!_answer && _draft.tags.isNotEmpty)
          Padding(
            padding: const EdgeInsets.only(top: 14),
            child: Wrap(
              spacing: 10,
              runSpacing: 8,
              children: [
                for (final tag in _draft.tags)
                  Text(
                    '# ${_label(tag)}',
                    style: _text.labelLarge?.copyWith(color: _colors.primary),
                  ),
              ],
            ),
          ),
        if (_draft.isPoll) _pollPreview(),
      ],
    );
  }
}

Widget _tagChip(BuildContext context, String label, VoidCallback remove) {
  final colors = Theme.of(context).colorScheme;
  return InputChip(
    side: BorderSide.none,
    backgroundColor: colors.primaryContainer,
    labelStyle: TextStyle(color: colors.primary, fontWeight: FontWeight.w600),
    label: Text(label, overflow: TextOverflow.ellipsis),
    deleteIcon: Icon(Icons.close_rounded, color: colors.primary, size: 16),
    onDeleted: remove,
  );
}

class _Spinner extends StatelessWidget {
  const _Spinner();
  @override
  Widget build(BuildContext context) => const SizedBox.square(
    dimension: 18,
    child: CircularProgressIndicator(strokeWidth: 2),
  );
}

// Use existing Answer tags only. Searching may resolve a synonym to a canonical
// slug; never turn arbitrary input or a failed lookup into a tag creation.
class _TagSheet extends StatefulWidget {
  const _TagSheet({
    required this.hub,
    required this.owner,
    required this.selected,
    required this.settings,
  });
  final Hub hub;
  final String owner;
  final List<Json> selected;
  final Json settings;

  @override
  State<_TagSheet> createState() => _TagSheetState();
}

class _TagSheetState extends State<_TagSheet> {
  late final _selected = {for (final tag in widget.selected) _slug(tag): tag};
  String _query = '';
  List<Json> _matches = [];
  Timer? _timer;
  int _request = 0;
  bool _loading = true, _failed = false;

  @override
  void initState() {
    super.initState();
    _search();
  }

  @override
  void dispose() {
    _timer?.cancel();
    super.dispose();
  }

  Future<void> _search() async {
    final request = ++_request;
    if (!widget.hub.signedIn || widget.hub.userId != widget.owner) return;
    try {
      final data = await widget.hub.api.get('/question/tags', {
        if (_query.isNotEmpty) 'tag': _query,
      });
      if (!mounted || request != _request) return;
      setState(() {
        _matches = rows(data);
        _loading = false;
      });
    } catch (_) {
      if (!mounted || request != _request) return;
      setState(() {
        _failed = true;
        _loading = false;
      });
    }
  }

  void _schedule(String value) {
    _timer?.cancel();
    _request++;
    setState(() {
      _query = value.trim();
      _matches = [];
      _loading = true;
      _failed = false;
    });
    _timer = Timer(const Duration(milliseconds: 280), _search);
  }

  @override
  Widget build(BuildContext context) {
    final colors = Theme.of(context).colorScheme;
    final recommended = rows(widget.settings['recommend_tags']);
    final recommendedSlugs = recommended.map(_slug).toSet();
    final reserved = rows(widget.settings['reserved_tags']).map(_slug).toSet();
    final requireRecommended = widget.settings['required_tag'] == true;
    final tags = <String, Json>{
      if (_query.isEmpty)
        for (final tag in recommended) _slug(tag): tag,
      for (final tag in _matches) _slug(tag): tag,
    }..remove('');
    return Padding(
      padding: EdgeInsets.only(bottom: MediaQuery.viewInsetsOf(context).bottom),
      child: FractionallySizedBox(
        heightFactor: .85,
        child: SafeArea(
          top: false,
          child: Padding(
            padding: const EdgeInsets.symmetric(horizontal: 20),
            child: Column(
              children: [
                Row(
                  children: [
                    Expanded(
                      child: Text(
                        '标签  ${_selected.length}/$_maxTags',
                        style: Theme.of(context).textTheme.titleMedium
                            ?.copyWith(fontWeight: FontWeight.w700),
                      ),
                    ),
                    TextButton(
                      onPressed: () =>
                          Navigator.pop(context, _selected.values.toList()),
                      child: const Text('完成'),
                    ),
                  ],
                ),
                Expanded(
                  child: ListView(
                    children: [
                      TextField(
                        decoration: InputDecoration(
                          hintText: '搜索已有标签',
                          prefixIcon: const Icon(Icons.search_rounded),
                          filled: true,
                          fillColor: colors.surfaceContainerLow,
                          border: OutlineInputBorder(
                            borderRadius: BorderRadius.circular(14),
                            borderSide: BorderSide.none,
                          ),
                        ),
                        onChanged: _schedule,
                      ),
                      const SizedBox(height: 12),
                      if (_selected.isNotEmpty) ...[
                        Wrap(
                          spacing: 8,
                          children: [
                            for (final tag in _selected.values)
                              _tagChip(
                                context,
                                _label(tag),
                                () => setState(
                                  () => _selected.remove(_slug(tag)),
                                ),
                              ),
                          ],
                        ),
                        const Divider(height: 24),
                      ],
                      if (recommended.isNotEmpty)
                        Padding(
                          padding: const EdgeInsets.only(bottom: 10),
                          child: Text(
                            requireRecommended ? '★ 推荐标签，至少选一个' : '★ 推荐标签',
                            style: Theme.of(context).textTheme.labelMedium
                                ?.copyWith(
                                  color: Theme.of(context).colorScheme.primary,
                                ),
                          ),
                        ),
                      if (_loading) const LinearProgressIndicator(),
                      if (_failed)
                        TextButton.icon(
                          onPressed: () => _schedule(_query),
                          icon: const Icon(Icons.refresh_rounded),
                          label: const Text('标签加载失败，点此重试'),
                        ),
                      if (!_loading && !_failed && tags.isEmpty)
                        const Text('没有找到匹配的标签'),
                      Wrap(
                        spacing: 8,
                        runSpacing: 4,
                        children: [
                          for (final entry in tags.entries)
                            FilterChip(
                              side: BorderSide.none,
                              backgroundColor: colors.surfaceContainerLow,
                              selectedColor: colors.primary.withValues(
                                alpha: .12,
                              ),
                              checkmarkColor: colors.primary,
                              labelStyle: TextStyle(
                                color: _selected.containsKey(entry.key)
                                    ? colors.primary
                                    : colors.onSurface,
                              ),
                              avatar:
                                  reserved.contains(entry.key) ||
                                      entry.value['reserved'] == true
                                  ? const Tooltip(
                                      message: '站务保留标签',
                                      child: Icon(Icons.lock_outline, size: 16),
                                    )
                                  : recommendedSlugs.contains(entry.key)
                                  ? const Icon(Icons.star_rounded, size: 18)
                                  : null,
                              label: Text(
                                _label(entry.value),
                                overflow: TextOverflow.ellipsis,
                              ),
                              selected: _selected.containsKey(entry.key),
                              onSelected:
                                  _selected.length >= _maxTags &&
                                      !_selected.containsKey(entry.key)
                                  ? null
                                  : (value) {
                                      setState(() {
                                        if (value) {
                                          _selected[entry.key] = _tag(
                                            entry.value,
                                          );
                                        } else {
                                          _selected.remove(entry.key);
                                        }
                                      });
                                    },
                            ),
                        ],
                      ),
                    ],
                  ),
                ),
              ],
            ),
          ),
        ),
      ),
    );
  }
}
