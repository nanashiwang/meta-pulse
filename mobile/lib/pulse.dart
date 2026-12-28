import 'dart:async';

import 'package:material_ui/material_ui.dart';

import 'hub.dart';
import 'pulse_stage.dart';
import 'pulse_state.dart';

bool _visible(BuildContext context) =>
    context.mounted &&
    (WidgetsBinding.instance.lifecycleState ?? AppLifecycleState.resumed) ==
        AppLifecycleState.resumed &&
    TickerMode.valuesOf(context).enabled &&
    ModalRoute.of(context)?.isCurrent == true;

/// Profile and full page use one account-scoped model, not two independent
/// claims. Only a visible surface refreshes or polls a pending receipt.
class _PulseView extends StatefulWidget {
  const _PulseView({
    required this.model,
    required this.details,
    required this.builder,
  });
  final PulseState model;
  final bool details;
  final WidgetBuilder builder;
  @override
  State<_PulseView> createState() => _PulseViewState();
}

class _PulseViewState extends State<_PulseView> with WidgetsBindingObserver {
  bool visible = false;
  bool foreground = true;
  Timer? _retry, _day;
  int attempts = 0;
  int _generation = 0;
  @override
  void initState() {
    super.initState();
    WidgetsBinding.instance.addObserver(this);
    foreground =
        (WidgetsBinding.instance.lifecycleState ?? AppLifecycleState.resumed) ==
        AppLifecycleState.resumed;
    widget.model.addListener(_changed);
  }

  @override
  void didUpdateWidget(_PulseView old) {
    super.didUpdateWidget(old);
    if (widget.model != old.model) {
      old.model.removeListener(_changed);
      widget.model.addListener(_changed);
      if (visible) _enter();
    }
  }

  bool get live => mounted && visible && foreground && widget.model.active;
  @override
  void didChangeDependencies() {
    super.didChangeDependencies();
    final next =
        TickerMode.valuesOf(context).enabled &&
        (ModalRoute.isCurrentOf(context) ?? true);
    if (next == visible) return;
    visible = next;
    if (visible) {
      _enter();
    } else {
      _pause();
    }
  }

  @override
  void didChangeAppLifecycleState(AppLifecycleState state) {
    foreground = state == AppLifecycleState.resumed;
    if (live) {
      _enter();
    } else {
      _pause();
    }
  }

  void _pause() {
    _generation++;
    _retry?.cancel();
    _day?.cancel();
  }

  void _enter() {
    _pause();
    attempts = 0;
    final version = _generation;
    WidgetsBinding.instance.addPostFrameCallback((_) {
      if (version != _generation || !live) return;
      unawaited(widget.model.refresh(details: widget.details));
      // This timer triggers a fresh server read only. Never derive eligibility
      // from the device clock or clear today's receipt optimistically.
      final beijing = DateTime.now().toUtc().add(const Duration(hours: 8));
      final tomorrow = DateTime.utc(
        beijing.year,
        beijing.month,
        beijing.day + 1,
        0,
        0,
        2,
      );
      _day = Timer(tomorrow.difference(beijing), () {
        if (live) _enter();
      });
    });
    WidgetsBinding.instance.ensureVisualUpdate();
  }

  void _changed() {
    if (!mounted) return;
    setState(() {});
    _retry?.cancel();
    final m = widget.model;
    if (m.checking || m.drawing) attempts = 0;
    final syncing = widget.details ? m.shouldRefresh : m.daily?.syncing == true;
    if (!live || m.busy || !syncing || attempts >= 6) return;
    _retry = Timer(const Duration(seconds: 5), () {
      if (!live) return;
      attempts++;
      unawaited(m.refresh(details: widget.details));
    });
  }

  @override
  void dispose() {
    _pause();
    widget.model.removeListener(_changed);
    WidgetsBinding.instance.removeObserver(this);
    super.dispose();
  }

  @override
  Widget build(BuildContext context) =>
      widget.model.active ? widget.builder(context) : const SizedBox.shrink();
}

class PulseShortcuts extends StatelessWidget {
  const PulseShortcuts({required this.hub, super.key});
  final AppHub hub;
  @override
  Widget build(BuildContext context) {
    if (!hub.signedIn) return _bar(context, null);
    final state = hub.pulse;
    return _PulseView(
      model: state,
      details: false,
      builder: (context) => _bar(context, state),
    );
  }

  Widget _bar(BuildContext context, PulseState? state) {
    final theme = Theme.of(context), c = theme.colorScheme;
    final status = state?.daily;
    final done = status?.done == true;
    final title = done ? (status!.flashOnly ? '今日已申领' : '今日已签到') : '每日签到';
    final hint = state == null
        ? '登录后查看'
        : state.checking
        ? '正在核实…'
        : state.bound == false
        ? '绑定后领取'
        : state.dailyError != null
        ? '查看签到状态'
        : done
        ? '查看到账明细'
        : status?.flashOnly == true
        ? '领取 0.01 闪'
        : status?.streak != null && status!.streak! > 0
        ? '已连签 ${status.streak} 天'
        : '查看今日权益';
    Widget entry(String label, String sub, IconData icon, VoidCallback? onTap) {
      return InkWell(
        onTap: onTap,
        child: Padding(
          padding: const EdgeInsets.symmetric(vertical: 15, horizontal: 12),
          child: Row(
            children: [
              DecoratedBox(
                decoration: BoxDecoration(
                  color: c.primaryContainer,
                  borderRadius: BorderRadius.circular(13),
                ),
                child: Padding(
                  padding: const EdgeInsets.all(8),
                  child: Icon(icon, color: c.primary, size: 22),
                ),
              ),
              const SizedBox(width: 9),
              Expanded(
                child: Column(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  children: [
                    Text(
                      label,
                      style: theme.textTheme.titleSmall?.copyWith(
                        fontWeight: FontWeight.w800,
                      ),
                    ),
                    const SizedBox(height: 3),
                    Text(
                      sub,
                      style: theme.textTheme.bodySmall?.copyWith(
                        color: c.onSurfaceVariant,
                      ),
                    ),
                  ],
                ),
              ),
            ],
          ),
        ),
      );
    }

    void open() => hub.openPulse(context);
    final left = entry(
      title,
      hint,
      done ? Icons.event_available_rounded : Icons.calendar_month_rounded,
      state?.checking == true
          ? null
          : state != null && state.canCheck && state.dailyError == null
          ? () => state.checkIn(visible: () => _visible(context))
          : open,
    );
    final right = entry(
      'Pulse 权益',
      state?.offer == null ? '抽奖与记录' : '${state!.offer!.tickets} 张可用券',
      Icons.bolt_rounded,
      open,
    );
    return Material(
      color: c.surface,
      borderRadius: BorderRadius.circular(20),
      clipBehavior: Clip.antiAlias,
      child: LayoutBuilder(
        builder: (context, box) {
          final narrow =
              box.maxWidth <
              2 * (74 + MediaQuery.textScalerOf(context).scale(14) * 5.3);
          return Column(
            crossAxisAlignment: CrossAxisAlignment.stretch,
            children: [
              if (narrow) ...[
                left,
                const Divider(height: 1, indent: 14, endIndent: 14),
                right,
              ] else
                Row(
                  children: [
                    Expanded(child: left),
                    Container(height: 32, width: 1, color: c.outlineVariant),
                    Expanded(child: right),
                  ],
                ),
              if (done || state?.dailyError != null || state?.checking == true)
                Semantics(
                  liveRegion: true,
                  child: Container(
                    margin: const EdgeInsets.fromLTRB(12, 0, 12, 12),
                    padding: const EdgeInsets.symmetric(
                      horizontal: 10,
                      vertical: 8,
                    ),
                    decoration: BoxDecoration(
                      color: c.surfaceContainerLow,
                      borderRadius: BorderRadius.circular(12),
                    ),
                    child: Text(
                      state?.checking == true
                          ? '正在确认今日签到…'
                          : state?.dailyError ?? status?.detail ?? '',
                      style: theme.textTheme.bodySmall?.copyWith(
                        color: c.onSurfaceVariant,
                        height: 1.55,
                      ),
                    ),
                  ),
                ),
            ],
          );
        },
      ),
    );
  }
}

class PulsePage extends StatefulWidget {
  const PulsePage({required this.hub, required this.state, super.key});
  final AppHub hub;
  final PulseState state;
  @override
  State<PulsePage> createState() => _PulsePageState();
}

class _PulsePageState extends State<PulsePage> {
  PulseState get model => widget.state;
  Future<void> _refresh() => model.refresh(details: true);
  bool get _onPage =>
      mounted &&
      model.active &&
      widget.hub.userId == model.owner &&
      _visible(context);

  Future<void> _bind() async {
    if (!_onPage) return;
    final allowed = await showDialog<bool>(
      context: context,
      builder: (ctx) => AlertDialog(
        title: const Text('绑定元衡 API 账号'),
        content: const Text('将在系统浏览器打开社区绑定页。请确认登录的是同一社区账号，再按提示绑定。完成后回到这里刷新。'),
        actions: [
          TextButton(
            onPressed: () => Navigator.pop(ctx),
            child: const Text('取消'),
          ),
          FilledButton(
            onPressed: () => Navigator.pop(ctx, true),
            child: const Text('打开绑定页'),
          ),
        ],
      ),
    );
    if (allowed == true && _onPage && model.bound == false)
      await widget.hub.openWeb('/settings/binding');
  }

  Future<void> _confirm() async {
    if (!_onPage || model.busy) return;
    final offer = model.offer;
    final retry = model.pending;
    final ok = await showDialog<bool>(
      context: context,
      builder: (ctx) => AlertDialog(
        title: Text(retry ? '继续核对上次抽奖？' : '使用 1 张脉冲券？'),
        content: Text(
          retry
              ? '会先查找上次结果。确认没有记录时，仅继续原来那次抽奖，不发起新的一次。'
              : '当前有 ${offer?.tickets} 张可用券。${offer?.explanation ?? ''}。确认后将提交本次抽奖。',
        ),
        actions: [
          TextButton(
            onPressed: () => Navigator.pop(ctx),
            child: const Text('取消'),
          ),
          FilledButton(
            onPressed: () => Navigator.pop(ctx, true),
            child: Text(retry ? '核对并继续' : '确认开启'),
          ),
        ],
      ),
    );
    if (ok != true || !_onPage) return;
    await model.draw(offer, visible: () => _onPage, retry: retry);
  }

  @override
  Widget build(BuildContext context) =>
      _PulseView(model: model, details: true, builder: _page);
  Widget _page(BuildContext context) {
    final theme = Theme.of(context), c = theme.colorScheme;
    final offer = model.offer;
    final loading = model.busy && model.bound == null;
    final unbound = model.bound == false;
    final action = model.drawing
        ? '核对中…'
        : unbound
        ? '去绑定'
        : loading
        ? '读取中…'
        : model.canResume
        ? '核对上次结果'
        : offer == null ||
              model.pending ||
              (offer.choice != null && !model.canDraw && !model.busy)
        ? '刷新权益'
        : offer.choice == null
        ? '刷新券数'
        : '开启一次脉冲';
    final subtitle = unbound
        ? '绑定后查看本人的脉冲券'
        : model.canResume
        ? '上次结果尚未确认'
        : offer?.explanation ?? (loading ? '正在读取权益' : '等待核对可用券数');
    final latest = model.result;
    return Scaffold(
      backgroundColor: c.surfaceContainerLow,
      appBar: AppBar(
        title: const Text('Pulse 权益'),
        actions: [
          IconButton(
            tooltip: '刷新权益',
            onPressed: model.busy ? null : _refresh,
            icon: const Icon(Icons.refresh_rounded),
          ),
          const SizedBox(width: 6),
        ],
      ),
      body: SafeArea(
        top: false,
        child: RefreshIndicator(
          onRefresh: _refresh,
          child: ListView(
            physics: const AlwaysScrollableScrollPhysics(),
            padding: const EdgeInsets.fromLTRB(16, 14, 16, 32),
            children: [
              PulseStage(
                tickets: offer?.tickets,
                subtitle: subtitle,
                actionLabel: action,
                busy: model.busy,
                onAction: unbound
                    ? _bind
                    : model.canResume || model.canDraw
                    ? _confirm
                    : _refresh,
              ),
              if (model.warning != null)
                Padding(
                  padding: const EdgeInsets.fromLTRB(4, 10, 4, 0),
                  child: Semantics(
                    liveRegion: true,
                    child: Text(
                      model.warning!,
                      style: theme.textTheme.bodySmall?.copyWith(
                        color: c.onSurfaceVariant,
                      ),
                    ),
                  ),
                ),
              if (latest != null && model.bound == true) ...[
                const SizedBox(height: 12),
                _Surface(
                  child: Semantics(
                    liveRegion: true,
                    child: Column(
                      crossAxisAlignment: CrossAxisAlignment.start,
                      children: [
                        Text(
                          '最近一次抽奖',
                          style: theme.textTheme.labelLarge?.copyWith(
                            color: c.primary,
                            fontWeight: FontWeight.w700,
                          ),
                        ),
                        const SizedBox(height: 10),
                        _Result(reward: latest, unit: offer?.unit),
                      ],
                    ),
                  ),
                ),
              ],
              const SizedBox(height: 12),
              _DailyCard(model: model, bind: _bind),
              if (model.bound == true) ...[
                if (offer != null && offer.odds.isNotEmpty) ...[
                  const SizedBox(height: 12),
                  _Odds(offer),
                ],
                const SizedBox(height: 12),
                _History(model),
              ],
              const SizedBox(height: 14),
              Padding(
                padding: const EdgeInsets.symmetric(horizontal: 6),
                child: Text(
                  '每日按北京时间结算。签到资格、脉冲券和奖励以实际记录为准。',
                  style: theme.textTheme.bodySmall?.copyWith(
                    height: 1.6,
                    color: c.onSurfaceVariant,
                  ),
                ),
              ),
            ],
          ),
        ),
      ),
    );
  }
}

class _Surface extends StatelessWidget {
  const _Surface({required this.child});
  final Widget child;
  @override
  Widget build(BuildContext context) => Material(
    color: Theme.of(context).colorScheme.surface,
    borderRadius: BorderRadius.circular(20),
    clipBehavior: Clip.antiAlias,
    child: Padding(padding: const EdgeInsets.all(16), child: child),
  );
}

class _DailyCard extends StatelessWidget {
  const _DailyCard({required this.model, required this.bind});
  final PulseState model;
  final VoidCallback bind;
  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context), c = theme.colorScheme;
    final day = model.daily;
    final done = day?.done == true;
    final unbound = model.bound == false;
    final label = model.checking
        ? '核实中…'
        : done
        ? (day!.flashOnly ? '今日已申领' : '今日已签到')
        : unbound
        ? '绑定账号'
        : model.dailyError != null
        ? '刷新签到'
        : day?.flashOnly == true
        ? '领取 0.01 闪'
        : '立即签到';
    final note = unbound
        ? '请先绑定元衡 API 账号，才能签到并查看脉冲权益。'
        : model.dailyError ?? day?.detail ?? '正在读取今日签到…';
    final stats = [
      if (day?.streak != null && !day!.flashOnly) '连签 ${day.streak} 天',
      if (day?.experience != null) '${day!.experience} EXP',
    ];
    return _Surface(
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          Wrap(
            alignment: WrapAlignment.spaceBetween,
            crossAxisAlignment: WrapCrossAlignment.center,
            spacing: 6,
            runSpacing: 6,
            children: [
              Row(
                mainAxisSize: MainAxisSize.min,
                children: [
                  Icon(
                    done
                        ? Icons.event_available_rounded
                        : Icons.calendar_month_rounded,
                    color: c.primary,
                    size: 22,
                  ),
                  const SizedBox(width: 8),
                  Flexible(
                    child: Text(
                      '每日签到',
                      style: theme.textTheme.titleMedium?.copyWith(
                        fontWeight: FontWeight.w800,
                      ),
                    ),
                  ),
                ],
              ),
              if (stats.isNotEmpty)
                Text(
                  stats.join('  ·  '),
                  style: theme.textTheme.bodySmall?.copyWith(
                    color: c.onSurfaceVariant,
                  ),
                ),
            ],
          ),
          const SizedBox(height: 12),
          Semantics(
            liveRegion: true,
            child: Text(
              note,
              style: theme.textTheme.bodyMedium?.copyWith(height: 1.55),
            ),
          ),
          const SizedBox(height: 14),
          FilledButton.tonal(
            onPressed: model.busy || done
                ? null
                : unbound
                ? bind
                : model.dailyError != null
                ? () => model.refresh(details: true)
                : model.canCheck
                ? () => model.checkIn(
                    details: true,
                    visible: () => _visible(context),
                  )
                : null,
            child: Text(label),
          ),
        ],
      ),
    );
  }
}

class _Odds extends StatelessWidget {
  const _Odds(this.offer);
  final PulseOffer offer;
  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final time = offer.expiry;
    return Material(
      color: theme.colorScheme.surface,
      borderRadius: BorderRadius.circular(20),
      clipBehavior: Clip.antiAlias,
      child: ExpansionTile(
        tilePadding: const EdgeInsets.symmetric(horizontal: 16),
        shape: const Border(),
        collapsedShape: const Border(),
        leading: Icon(
          Icons.pie_chart_outline_rounded,
          color: theme.colorScheme.primary,
        ),
        title: Text(
          offer.tickets == 0 ? '奖池与概率' : '下一张券的奖项与概率',
          style: theme.textTheme.titleSmall?.copyWith(
            fontWeight: FontWeight.w700,
          ),
        ),
        childrenPadding: const EdgeInsets.fromLTRB(16, 0, 16, 14),
        expandedCrossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          if (time != null && time.year > 2000)
            Padding(
              padding: const EdgeInsets.only(bottom: 10),
              child: Text('闪奖励资格至 ${_date(time)}（本地时间）'),
            ),
          for (final (prize, percent) in offer.odds)
            Padding(
              padding: const EdgeInsets.symmetric(vertical: 6),
              child: Wrap(
                alignment: WrapAlignment.spaceBetween,
                spacing: 8,
                children: [
                  Text(prize),
                  Text(
                    percent,
                    style: TextStyle(
                      color: theme.colorScheme.primary,
                      fontWeight: FontWeight.w700,
                    ),
                  ),
                ],
              ),
            ),
          if (offer.bonus != null)
            Padding(
              padding: const EdgeInsets.only(top: 10),
              child: Text('另有 ${offer.bonus}% 概率加送社区经验。'),
            ),
        ],
      ),
    );
  }
}

String _date(DateTime d) {
  String two(int n) => n.toString().padLeft(2, '0');
  return '${d.year}-${two(d.month)}-${two(d.day)} ${two(d.hour)}:${two(d.minute)}';
}

class _History extends StatefulWidget {
  const _History(this.model);
  final PulseState model;
  @override
  State<_History> createState() => _HistoryState();
}

class _HistoryState extends State<_History> {
  bool all = false;
  @override
  Widget build(BuildContext context) {
    final m = widget.model, theme = Theme.of(context);
    final items = m.history;
    return _Surface(
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          Text(
            '我的抽奖记录',
            style: theme.textTheme.titleMedium?.copyWith(
              fontWeight: FontWeight.w800,
            ),
          ),
          if (items == null || items.isEmpty)
            Padding(
              padding: const EdgeInsets.only(top: 12),
              child: Text(
                m.historyError ?? (m.busy ? '正在读取…' : '还没有抽奖记录'),
                style: theme.textTheme.bodyMedium?.copyWith(
                  color: theme.colorScheme.onSurfaceVariant,
                ),
              ),
            )
          else ...[
            for (final item in items.take(all ? 50 : 5)) ...[
              const SizedBox(height: 14),
              _Result(reward: item, unit: m.offer?.unit),
            ],
            if (items.length > 5)
              TextButton(
                onPressed: () => setState(() => all = !all),
                child: Text(all ? '收起记录' : '查看最近 ${items.length} 条'),
              ),
          ],
        ],
      ),
    );
  }
}

class _Result extends StatelessWidget {
  const _Result({required this.reward, required this.unit});
  final PulseReward reward;
  final int? unit;
  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context), c = theme.colorScheme;
    final date = reward.created;
    return Row(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        CircleAvatar(
          radius: 18,
          backgroundColor: c.primaryContainer,
          foregroundColor: c.primary,
          child: Icon(
            reward.type == 'community_exp'
                ? Icons.auto_awesome_rounded
                : Icons.bolt_rounded,
            size: 20,
          ),
        ),
        const SizedBox(width: 10),
        Expanded(
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.stretch,
            children: [
              Wrap(
                alignment: WrapAlignment.spaceBetween,
                spacing: 8,
                runSpacing: 4,
                children: [
                  Text(
                    reward.value(unit),
                    style: theme.textTheme.titleSmall?.copyWith(
                      fontWeight: FontWeight.w700,
                    ),
                  ),
                  Text(
                    reward.status,
                    style: theme.textTheme.bodySmall?.copyWith(
                      color: reward.status == '已到账'
                          ? c.primary
                          : c.onSurfaceVariant,
                    ),
                  ),
                ],
              ),
              if (reward.bonus != null)
                Text(reward.bonus!, style: theme.textTheme.bodySmall),
              if (date != null)
                Text(
                  _date(date),
                  style: theme.textTheme.bodySmall?.copyWith(
                    color: c.onSurfaceVariant,
                  ),
                ),
            ],
          ),
        ),
      ],
    );
  }
}
