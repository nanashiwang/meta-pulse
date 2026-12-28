import 'package:flutter_test/flutter_test.dart';
import 'package:material_ui/material_ui.dart';
import 'package:metar_community/community_bar.dart';
import 'package:metar_community/main.dart';

void main() {
  for (final mode in Brightness.values) {
    test('cobalt foregrounds are readable in $mode', () {
      final c = metarTheme(mode).colorScheme;
      for (final (ink, paper) in [
        (c.primary, c.surface),
        (c.onPrimary, c.primary),
        (c.onPrimaryContainer, c.primaryContainer),
        (c.primary, c.primaryContainer),
        (c.onSurfaceVariant, c.surfaceContainerLow),
        (c.onSurface, c.surface),
      ]) {
        final values = [ink.computeLuminance(), paper.computeLuminance()]
          ..sort();
        expect(
          (values.last + .05) / (values.first + .05),
          greaterThanOrEqualTo(4.5),
          reason: '$ink on $paper',
        );
      }
    });
  }
  for (final platform in [TargetPlatform.android, TargetPlatform.iOS]) {
    testWidgets(
      'narrow $platform navigation preserves targets and unread count',
      (t) async {
        t.view.devicePixelRatio = 1;
        t.view.physicalSize = const Size(320, 640);
        addTearDown(t.view.resetPhysicalSize);
        addTearDown(t.view.resetDevicePixelRatio);
        final taps = <int>[];
        await t.pumpWidget(
          MaterialApp(
            theme: metarTheme(Brightness.dark).copyWith(platform: platform),
            home: MediaQuery(
              data: const MediaQueryData(
                padding: EdgeInsets.only(bottom: 24),
                textScaler: TextScaler.linear(1.6),
              ),
              child: Scaffold(
                bottomNavigationBar: CommunityBar(
                  selected: 0,
                  unread: 139,
                  onSelect: taps.add,
                ),
              ),
            ),
          ),
        );
        final publish = find.byTooltip('发布');
        expect(find.text('99+'), findsOneWidget);
        expect(find.bySemanticsLabel('消息，139 条未读'), findsOneWidget);
        expect(t.getSize(publish).shortestSide, greaterThanOrEqualTo(48));
        expect(t.getBottomRight(publish).dy, lessThanOrEqualTo(616));
        final positions = [
          for (final f in [
            find.text('首页'),
            find.text('发现'),
            publish,
            find.text('消息'),
            find.text('我的'),
          ])
            t.getCenter(f).dx,
        ];
        final order = platform == TargetPlatform.iOS
            ? [0, 1, 3, 4, 2]
            : [0, 1, 2, 3, 4];
        expect(
          order.map((i) => positions[i]),
          orderedEquals([...positions]..sort()),
        );
        await t.tap(find.text('消息'));
        await t.tap(publish);
        await t.pumpAndSettle();
        expect(taps, [3, 2]);
        expect(t.takeException(), isNull);
      },
    );
  }
}
