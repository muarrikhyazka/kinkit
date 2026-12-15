import 'dart:math' as math;

import 'package:flutter/material.dart';

import 'money.dart';
import 'theme.dart';

/// Arc colour for a spent / budget ratio: primary under 80%, warning from 80%
/// to 100%, danger above 100%.
Color gaugeToneFor(double ratio) {
  if (ratio > 1) return TvColors.negative;
  if (ratio >= 0.8) return TvColors.warning;
  return TvColors.primary;
}

/// Semicircle budget gauge for the TV money summary (10-foot sizing). The arc
/// shows spent against budgeted; the centre shows spent, and three columns
/// below show Budgeted, Left (or Over by) and Income received.
class BudgetGauge extends StatelessWidget {
  const BudgetGauge({
    super.key,
    required this.budgeted,
    required this.spent,
    required this.income,
    required this.money,
  });

  final int budgeted; // IDR, budgeted expenses this month
  final int spent; // IDR, actual spending this month
  final int income; // IDR, income received this month
  final Money money;

  /// Stroke width as a share of the arc diameter.
  static const strokeFraction = 0.14;

  /// Arc box height as a share of the diameter: the top half plus half a
  /// stroke for the round caps that hang below the centre line.
  static const _arcHeightFraction = 0.5 + strokeFraction / 2;
  static const _columnsHeight = 76.0;
  static const _gap = 12.0;
  static const _sweepDuration = Duration(milliseconds: 400);

  @override
  Widget build(BuildContext context) {
    final hasBudget = budgeted > 0;
    final ratio = hasBudget ? spent / budgeted : 0.0;
    final left = hasBudget ? budgeted - spent : 0;
    final over = left < 0;
    final percent = (ratio * 100).round();
    final spentText = money.format(spent);
    final reduceMotion = MediaQuery.maybeDisableAnimationsOf(context) ?? false;
    final tone = gaugeToneFor(ratio);

    return Semantics(
      label: hasBudget
          ? 'Spent $spentText of ${money.format(budgeted)} budget, $percent percent'
          : 'Spent $spentText. No budget set',
      container: true,
      excludeSemantics: true,
      child: LayoutBuilder(builder: (context, c) {
        final arcSpace = math.max(0.0, c.maxHeight - _columnsHeight - _gap);
        final diameter = math.min(c.maxWidth, arcSpace / _arcHeightFraction);
        final arcHeight = diameter * _arcHeightFraction;
        final centreTop = diameter * strokeFraction;
        final centreHeight = diameter * (0.5 - strokeFraction);

        return Column(mainAxisSize: MainAxisSize.max, children: [
          SizedBox(
            width: diameter,
            height: arcHeight,
            child: Stack(children: [
              Positioned.fill(
                child: TweenAnimationBuilder<double>(
                  tween: Tween<double>(begin: 0, end: hasBudget ? math.min(ratio, 1.0) : 0.0),
                  duration: reduceMotion ? Duration.zero : _sweepDuration,
                  builder: (context, value, _) => CustomPaint(
                    painter: _GaugePainter(fraction: value, color: tone),
                  ),
                ),
              ),
              Positioned(
                left: 0,
                right: 0,
                top: centreTop,
                height: centreHeight,
                child: Column(mainAxisAlignment: MainAxisAlignment.end, children: [
                  const Text('Spent this month', style: TextStyle(fontSize: 16, color: TvColors.muted)),
                  FittedBox(
                    fit: BoxFit.scaleDown,
                    child: Text(spentText,
                        style: const TextStyle(
                          fontSize: 40,
                          fontWeight: FontWeight.w700,
                          color: TvColors.text,
                          fontFeatures: [FontFeature.tabularFigures()],
                        )),
                  ),
                  Text(hasBudget ? '$percent% of budget' : 'No budget set',
                      style: const TextStyle(fontSize: 16, color: TvColors.muted)),
                ]),
              ),
            ]),
          ),
          const SizedBox(height: _gap),
          SizedBox(
            height: _columnsHeight,
            child: Row(children: [
              if (hasBudget) ...[
                Expanded(child: _GaugeStat(value: money.format(budgeted), caption: 'Budgeted')),
                Expanded(
                  child: over
                      ? _GaugeStat(value: money.format(-left), caption: 'Over by', color: TvColors.negative)
                      : _GaugeStat(value: money.format(left), caption: 'Left'),
                ),
              ],
              Expanded(child: _GaugeStat(value: money.format(income), caption: 'Income received')),
            ]),
          ),
        ]);
      }),
    );
  }
}

class _GaugeStat extends StatelessWidget {
  const _GaugeStat({required this.value, required this.caption, this.color = TvColors.text});
  final String value;
  final String caption;
  final Color color;

  @override
  Widget build(BuildContext context) {
    return Column(mainAxisAlignment: MainAxisAlignment.center, children: [
      FittedBox(
        fit: BoxFit.scaleDown,
        child: Text(value,
            style: TextStyle(
              fontSize: 24,
              fontWeight: FontWeight.w600,
              color: color,
              fontFeatures: const [FontFeature.tabularFigures()],
            )),
      ),
      const SizedBox(height: 2),
      FittedBox(
        fit: BoxFit.scaleDown,
        child: Text(caption, maxLines: 1, style: const TextStyle(fontSize: 20, color: TvColors.muted)),
      ),
    ]);
  }
}

class _GaugePainter extends CustomPainter {
  const _GaugePainter({required this.fraction, required this.color});

  final double fraction; // 0..1 of the arc filled
  final Color color;

  @override
  void paint(Canvas canvas, Size size) {
    final d = size.width;
    final stroke = d * BudgetGauge.strokeFraction;
    final rect = Rect.fromCircle(center: Offset(d / 2, d / 2), radius: d / 2 - stroke / 2);
    final track = Paint()
      ..style = PaintingStyle.stroke
      ..strokeWidth = stroke
      ..strokeCap = StrokeCap.round
      ..color = TvColors.border;
    canvas.drawArc(rect, math.pi, math.pi, false, track);
    if (fraction > 0) {
      final fill = Paint()
        ..style = PaintingStyle.stroke
        ..strokeWidth = stroke
        ..strokeCap = StrokeCap.round
        ..color = color;
      canvas.drawArc(rect, math.pi, math.pi * fraction, false, fill);
    }
  }

  @override
  bool shouldRepaint(_GaugePainter old) => old.fraction != fraction || old.color != color;
}
