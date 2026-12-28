import 'package:flutter_test/flutter_test.dart';
import 'package:material_ui/material_ui.dart';
import 'package:metar_community/pulse_stage.dart';

Widget _host({
  int? tickets = 7,
  String subtitle = '下一张 · 闪与经验',
  String action = '开启一次脉冲',
  VoidCallback? onAction,
  bool busy = false,
  bool reduceMotion = false,
  bool ticker = true,
  double scale = 1,
  Brightness brightness = Brightness.light,
}) => MaterialApp(
  theme: ThemeData(brightness: brightness),
  home: Scaffold(
    body: MediaQuery(
      data: MediaQueryData(
        textScaler: TextScaler.linear(scale),
        disableAnimations: reduceMotion,
      ),
      child: TickerMode(
        enabled: ticker,
        child: Align(
          alignment: Alignment.topCenter,
          child: SizedBox(
            width: 320,
            child: Padding(
              padding: const EdgeInsets.symmetric(horizontal: 16),
              child: PulseStage(
                tickets: tickets,
                subtitle: subtitle,
                actionLabel: action,
                onAction: onAction,
                busy: busy,
              ),
            ),
          ),
        ),
      ),
    ),
  ),
);

Future<void> _settle(WidgetTester tester) async {
  await tester.pumpAndSettle(
    const Duration(milliseconds: 50),
    EnginePhase.sendSemanticsUpdate,
    const Duration(seconds: 2),
  );
  expect(tester.binding.hasScheduledFrame, isFalse);
  expect(tester.takeException(), isNull);
}

void main() {
  final button = find.byType(FilledButton);
  final stage = find.byType(PulseStage);

  testWidgets('unknown tickets are distinct from a confirmed zero', (t) async {
    var taps = 0;
    await t.pumpWidget(
      _host(
        tickets: null,
        subtitle: '请先绑定元衡 API 账号',
        action: '去绑定',
        onAction: () => taps++,
      ),
    );
    await _settle(t);
    expect(find.text('可用脉冲券'), findsOneWidget);
    expect(find.text('—'), findsOneWidget);
    expect(find.text('0'), findsNothing);
    expect(find.bySemanticsLabel('可用脉冲券，数量未知'), findsOneWidget);
    expect(find.text('请先绑定元衡 API 账号'), findsOneWidget);
    expect(t.getSize(stage).height, inInclusiveRange(200, 235));
    await t.tap(find.text('去绑定'));
    expect(taps, 1);

    await t.pumpWidget(_host(tickets: 0));
    await _settle(t);
    expect(find.text('0'), findsOneWidget);
    expect(find.text('—'), findsNothing);
    expect(find.bySemanticsLabel('可用脉冲券，0 张'), findsOneWidget);
    expect(t.widget<FilledButton>(button).onPressed, isNull);
  });

  for (final mode in Brightness.values) {
    testWidgets('compact card and full-width accessible action in $mode', (
      t,
    ) async {
      var taps = 0;
      await t.pumpWidget(_host(brightness: mode, onAction: () => taps++));
      await _settle(t);
      expect(t.getSize(stage).height, inInclusiveRange(200, 235));
      expect(t.getSize(button).height, greaterThanOrEqualTo(48));
      expect(
        t.getSize(button).width,
        greaterThanOrEqualTo(t.getSize(stage).width - 32),
      );
      expect(find.text('下一张 · 闪与经验'), findsOneWidget);
      expect(find.bySemanticsLabel('可用脉冲券，7 张'), findsOneWidget);
      expect(
        t.getSemantics(button),
        isSemantics(
          isButton: true,
          hasEnabledState: true,
          isEnabled: true,
          hasTapAction: true,
          isFocusable: true,
          label: '开启一次脉冲',
        ),
      );
      await t.tap(button);
      await _settle(t);
      expect(taps, 1);
      expect(find.text('7'), findsOneWidget);
    });

    testWidgets('320-wide layout wraps large text in $mode', (t) async {
      await t.pumpWidget(
        _host(
          brightness: mode,
          tickets: 123456,
          scale: 2,
          busy: true,
          subtitle: '请先绑定元衡 API 账号',
          action: '核对上次结果',
        ),
      );
      await _settle(t);
      expect(find.bySemanticsLabel('可用脉冲券，123456 张'), findsOneWidget);
      expect(t.getSemantics(button).label, contains('处理中'));
      expect(t.getSemantics(button).label, contains('核对上次结果'));
      final bounds = t.getRect(stage);
      for (final text in ['可用脉冲券', '123456', '张', '请先绑定元衡 API 账号', '核对上次结果']) {
        final rect = t.getRect(find.text(text));
        expect(bounds.contains(rect.topLeft), isTrue, reason: text);
        expect(bounds.contains(rect.bottomRight), isTrue, reason: text);
      }
    });
  }

  testWidgets('busy settles and blocks taps until the parent re-enables it', (
    t,
  ) async {
    var taps = 0;
    Widget view(bool busy) =>
        _host(busy: busy, action: '核对上次结果', onAction: () => taps++);
    await t.pumpWidget(view(false));
    await _settle(t);
    await t.pumpWidget(view(true));
    await _settle(t);
    expect(t.widget<FilledButton>(button).onPressed, isNull);
    await t.tap(button);
    expect(taps, 0);
    await t.pumpWidget(view(false));
    await _settle(t);
    await t.tap(button);
    expect(taps, 1);
  });

  testWidgets('reduced motion and muted tickers keep the core still', (
    t,
  ) async {
    final motion = find.descendant(
      of: stage,
      matching: find.byType(TweenAnimationBuilder<double>),
    );
    await t.pumpWidget(_host());
    expect(motion, findsOneWidget);
    await t.pump(const Duration(milliseconds: 100));
    for (final busy in [false, true]) {
      await t.pumpWidget(_host(reduceMotion: true, busy: busy));
      expect(motion, findsNothing);
      await _settle(t);
      await t.pumpWidget(_host(ticker: false, busy: busy));
      expect(motion, findsNothing);
      await _settle(t);
    }
  });
}
