import 'dart:math' as math;

import 'package:material_ui/material_ui.dart';

/// A ticket display. The caller owns availability, wording and all actions.
class PulseStage extends StatelessWidget {
  const PulseStage({
    super.key,
    required this.tickets,
    required this.subtitle,
    required this.actionLabel,
    required this.onAction,
    this.busy = false,
  });

  final int? tickets;
  final String subtitle, actionLabel;
  final VoidCallback? onAction;
  final bool busy;

  @override
  Widget build(BuildContext context) {
    final dark = Theme.of(context).brightness == Brightness.dark;
    final animate =
        TickerMode.valuesOf(context).enabled &&
        !MediaQuery.disableAnimationsOf(context) &&
        !MediaQuery.accessibleNavigationOf(context);
    return Container(
      clipBehavior: Clip.antiAlias,
      decoration: BoxDecoration(
        borderRadius: BorderRadius.circular(22),
        border: Border.all(color: Color(dark ? 0xff324c83 : 0xff16367c)),
        gradient: const LinearGradient(
          begin: Alignment.bottomLeft,
          end: Alignment.topRight,
          colors: [Color(0xff080f26), Color(0xff10235a), Color(0xff132f78)],
        ),
      ),
      child: Column(
        mainAxisSize: MainAxisSize.min,
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          LayoutBuilder(
            builder: (context, constraints) {
              final width = constraints.maxWidth;
              final titleSize = MediaQuery.textScalerOf(context).scale(14);
              final artWidth = math.min(
                182.0,
                width * (titleSize > 21 ? .375 : .41),
              );
              final textWidth = width - artWidth - 28;
              return Stack(
                children: [
                  Positioned.fill(child: _artwork(artWidth, animate)),
                  Container(
                    constraints: const BoxConstraints(minHeight: 144),
                    alignment: Alignment.centerLeft,
                    padding: EdgeInsets.fromLTRB(18, 18, artWidth + 10, 16),
                    child: Column(
                      mainAxisSize: MainAxisSize.min,
                      crossAxisAlignment: CrossAxisAlignment.start,
                      children: [
                        _balance(showIcon: textWidth >= titleSize * 5 + 26),
                        if (subtitle.isNotEmpty) ...[
                          const SizedBox(height: 8),
                          Text(
                            subtitle,
                            style: const TextStyle(
                              fontSize: 13,
                              height: 1.45,
                              color: Color(0xffbcd3fc),
                            ),
                          ),
                        ],
                      ],
                    ),
                  ),
                ],
              );
            },
          ),
          Padding(
            padding: const EdgeInsets.fromLTRB(14, 0, 14, 14),
            child: FilledButton(
              onPressed: busy ? null : onAction,
              style: FilledButton.styleFrom(
                backgroundColor: const Color(0xff2153ed),
                foregroundColor: Colors.white,
                disabledBackgroundColor: const Color(0xff273e70),
                disabledForegroundColor: const Color(0xffc4d5f8),
                side: const BorderSide(color: Color(0x407dbbff)),
                padding: const EdgeInsets.symmetric(
                  horizontal: 16,
                  vertical: 12,
                ),
                minimumSize: const Size(0, 50),
                textStyle: Theme.of(context).textTheme.labelLarge?.copyWith(
                  fontSize: 16,
                  height: 1.4,
                  fontWeight: FontWeight.w700,
                ),
                animationDuration: animate
                    ? const Duration(milliseconds: 150)
                    : Duration.zero,
              ),
              child: Row(
                mainAxisAlignment: MainAxisAlignment.center,
                children: [
                  if (busy) ...[
                    const Icon(
                      Icons.hourglass_top_rounded,
                      size: 18,
                      semanticLabel: '处理中',
                    ),
                    const SizedBox(width: 8),
                  ],
                  Flexible(
                    child: Text(actionLabel, textAlign: TextAlign.center),
                  ),
                ],
              ),
            ),
          ),
        ],
      ),
    );
  }

  Widget _balance({required bool showIcon}) {
    return Semantics(
      container: true,
      excludeSemantics: true,
      label: tickets == null ? '可用脉冲券，数量未知' : '可用脉冲券，$tickets 张',
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Row(
            children: [
              if (showIcon) ...[
                const Icon(
                  Icons.confirmation_number_outlined,
                  size: 18,
                  color: Color(0xff96c5ff),
                ),
                const SizedBox(width: 7),
              ],
              const Flexible(
                child: Text(
                  '可用脉冲券',
                  style: TextStyle(
                    fontWeight: FontWeight.w600,
                    fontSize: 14,
                    height: 1.4,
                    color: Color(0xffe1edff),
                  ),
                ),
              ),
            ],
          ),
          const SizedBox(height: 6),
          FittedBox(
            fit: BoxFit.scaleDown,
            child: Row(
              mainAxisSize: MainAxisSize.min,
              crossAxisAlignment: CrossAxisAlignment.baseline,
              textBaseline: TextBaseline.alphabetic,
              children: [
                Text(
                  tickets?.toString() ?? '—',
                  style: const TextStyle(
                    fontSize: 48,
                    height: 1.1,
                    fontWeight: FontWeight.w800,
                    letterSpacing: -1,
                    color: Colors.white,
                  ),
                ),
                if (tickets != null)
                  const Padding(
                    padding: EdgeInsets.only(left: 5),
                    child: Text(
                      '张',
                      style: TextStyle(
                        fontSize: 16,
                        fontWeight: FontWeight.w600,
                        color: Color(0xffcedeef),
                      ),
                    ),
                  ),
              ],
            ),
          ),
        ],
      ),
    );
  }

  Widget _artwork(double width, bool animate) {
    Widget draw(double phase) =>
        CustomPaint(painter: _PulsePainter(width, phase));
    // Replay only on entry or a busy transition, never on ordinary data refreshes.
    return RepaintBoundary(
      child: animate
          ? TweenAnimationBuilder<double>(
              key: ValueKey(busy),
              tween: Tween(begin: 0, end: 1),
              duration: const Duration(milliseconds: 850),
              curve: Curves.easeOutCubic,
              builder: (_, value, _) => draw(value),
            )
          : draw(1),
    );
  }
}

class _PulsePainter extends CustomPainter {
  const _PulsePainter(this.width, this.phase);
  final double width, phase;

  @override
  void paint(Canvas canvas, Size size) {
    // Work in a fixed coordinate space so the crystal and both orbits scale together.
    canvas.translate(size.width - width / 2 - 8, size.height / 2 - 3);
    canvas.scale(math.min(width / 156, size.height / 140));
    final pulse = math.sin(phase * math.pi);
    final paint = Paint();
    void glow(Offset center, double radius, Color color) {
      final rect = Rect.fromCircle(center: center, radius: radius);
      canvas.drawCircle(
        center,
        radius,
        Paint()
          ..shader = RadialGradient(colors: [color, color.withAlpha(0)])
              .createShader(rect),
      );
    }

    glow(Offset.zero, 126, const Color(0xb41a52ff));
    glow(Offset.zero, 69 + 7 * pulse, const Color(0xff107dff));
    for (var i = 0; i < 68; i++) {
      final angle = i * 2.4;
      final radius = 33 + (i * 37 % 72);
      final p = Offset(
        radius * math.cos(angle),
        radius * .65 * math.sin(angle),
      );
      if (p.dx < -76) continue;
      paint.color = i.isEven
          ? const Color(0x8880baff)
          : const Color(0xa8cefaff);
      canvas.drawCircle(p, .4 + i % 5 * .16, paint);
    }
    canvas.save();
    canvas.translate(0, 57);
    canvas.scale(1, .15);
    glow(Offset.zero, 58, const Color(0xa0399dff));
    glow(Offset.zero, 26, const Color(0xf08aefff));
    canvas.restore();

    canvas.translate(0, -3 * pulse);
    // The back arcs disappear behind the crystal; the near arcs cross its facets.
    void orbit(
      double tilt,
      double radius,
      Color color,
      double point,
      bool front,
    ) {
      canvas.save();
      canvas.rotate(tilt);
      final oval = Rect.fromCenter(
        center: Offset.zero,
        width: 2 * radius,
        height: 48,
      );
      canvas.drawArc(
        oval,
        front ? 0 : math.pi,
        math.pi,
        false,
        Paint()
          ..style = PaintingStyle.stroke
          ..strokeWidth = front ? 1.2 : .8
          ..shader = LinearGradient(
            colors: [color, color.withAlpha(front ? 120 : 40), color],
          ).createShader(oval),
      );
      if (front) {
        final star = Offset(radius * math.cos(point), 24 * math.sin(point));
        glow(star, 9, color);
        canvas.drawCircle(star, 2, paint..color = Colors.white);
      }
      canvas.restore();
    }

    void tracks(bool front) {
      orbit(.57, 67, const Color(0xff949cff), 2.7 - .55 * (1 - phase), front);
      orbit(-.43, 79, const Color(0xff86faff), .44 + .8 * (1 - phase), front);
    }

    tracks(false);
    _crystal(canvas);
    glow(const Offset(0, -47), 10, const Color(0xd0c2ffff));
    glow(const Offset(0, 47), 7, const Color(0xd08cffff));
    tracks(true);
  }

  void _crystal(Canvas canvas) {
    const top = Offset(0, -48), bottom = Offset(0, 48);
    const left = Offset(-32, -4), right = Offset(32, -4);
    const a = Offset(-13, -12), b = Offset(13, -12), mid = Offset(0, 10);
    final line = Paint()
      ..style = PaintingStyle.stroke
      ..strokeWidth = .8
      ..color = const Color(0xb8c0faff);
    void face(Offset p, Offset q, Offset r, int start, int end) {
      final triangle = Path()..addPolygon([p, q, r], true);
      canvas.drawPath(
        triangle,
        Paint()
          ..shader = LinearGradient(
            begin: Alignment.topLeft,
            end: Alignment.bottomRight,
            colors: [Color(start), Color(end)],
          ).createShader(triangle.getBounds()),
      );
      canvas.drawPath(triangle, line);
    }

    face(top, left, a, 0xfff2ffff, 0xff158dff);
    face(top, a, b, 0xff94fcff, 0xff2565ff);
    face(top, b, right, 0xff7bafff, 0xff152dda);
    face(left, a, mid, 0xff155bff, 0xff4ceaff);
    face(a, b, mid, 0xff048bff, 0xffceffff);
    face(b, mid, right, 0xffbcffff, 0xff3785ff);
    face(left, mid, bottom, 0xff163bf6, 0xff39dcff);
    face(mid, right, bottom, 0xff195fff, 0xff1712ae);
    final bolt = Path()
      ..moveTo(6, -25)
      ..lineTo(-10, 3)
      ..lineTo(0, 3)
      ..lineTo(-5, 26)
      ..lineTo(11, -5)
      ..lineTo(1, -5)
      ..close();
    canvas.drawPath(
      bolt,
      Paint()
        ..color = const Color(0xff65faff)
        ..maskFilter = const MaskFilter.blur(BlurStyle.normal, 5),
    );
    canvas.drawPath(bolt, Paint()..color = Colors.white);
  }

  @override
  bool shouldRepaint(_PulsePainter oldDelegate) =>
      oldDelegate.phase != phase || oldDelegate.width != width;
}
