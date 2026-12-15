import 'dart:math' as math;

import 'package:flutter/material.dart';

import '../theme.dart';

/// Semicircle gauge for the month's budget use: spent against budgeted
/// expenses, with Budgeted, Left (or Over by) and Income received beneath.
///
/// The arc fills from the left end over the top. Its colour follows the
/// budget tier (primary below 80%, warning up to 100%, danger over), but the
/// percent and the Over by caption repeat that in text.
class BudgetGauge extends StatelessWidget {
  final int spent;
  final int budgeted;
  final int income;

  /// Formats an IDR amount in the household currency (MoneyFormatter.format).
  final String Function(int) format;

  const BudgetGauge({
    super.key,
    required this.spent,
    required this.budgeted,
    required this.income,
    required this.format,
  });

  static const _reveal = Duration(milliseconds: 400);
  static const _maxWidth = 420.0;

  @override
  Widget build(BuildContext context) {
    final p = context.palette;
    final hasBudget = budgeted > 0;
    final ratio = hasBudget ? spent / budgeted : 0.0;
    final percent = (ratio * 100).round();
    final fraction = ratio.clamp(0.0, 1.0).toDouble();
    final fill = ratio > 1
        ? p.danger
        : ratio >= 0.8
            ? p.warning
            : p.primary;
    final left = hasBudget ? budgeted - spent : 0;
    final over = hasBudget && left < 0;

    final spentText = format(spent);
    final label = hasBudget
        ? 'Spent $spentText of ${format(budgeted)} budget, $percent percent'
        : 'Spent $spentText. No budget set';

    return Semantics(
      label: label,
      child: ExcludeSemantics(
        child: LayoutBuilder(
          builder: (context, constraints) {
            final width = math.min(constraints.maxWidth, _maxWidth);
            final stroke = width * 0.14;
            final height = width / 2 + stroke / 2;
            final reduce = MediaQuery.of(context).disableAnimations;

            Widget arc(double shown) => CustomPaint(
                  size: Size(width, height),
                  painter: _ArcPainter(
                    progress: shown,
                    fill: fill,
                    track: p.borderStrong,
                    stroke: stroke,
                  ),
                );

            return Column(
              mainAxisSize: MainAxisSize.min,
              children: [
                SizedBox(
                  width: width,
                  height: height,
                  child: Stack(
                    children: [
                      reduce
                          ? arc(fraction)
                          : TweenAnimationBuilder<double>(
                              tween: Tween(begin: 0.0, end: fraction),
                              duration: _reveal,
                              curve: Curves.easeOutCubic,
                              builder: (_, v, __) => arc(v),
                            ),
                      Positioned.fill(
                        child: Align(
                          alignment: Alignment.bottomCenter,
                          child: Padding(
                            padding: EdgeInsets.only(bottom: stroke / 2 + 4),
                            child: SizedBox(
                              width: width * 0.5,
                              child: Column(
                                mainAxisSize: MainAxisSize.min,
                                children: [
                                  Text('Spent this month',
                                      style: TextStyle(fontSize: 12, color: p.muted)),
                                  FittedBox(
                                    fit: BoxFit.scaleDown,
                                    child: Text(
                                      spentText,
                                      style: TextStyle(
                                        fontSize: 28,
                                        fontWeight: FontWeight.w700,
                                        color: p.text,
                                        fontFeatures: kTabular,
                                      ),
                                    ),
                                  ),
                                  Text(
                                    hasBudget ? '$percent% of budget' : 'No budget set',
                                    style: TextStyle(fontSize: 12, color: p.muted),
                                  ),
                                ],
                              ),
                            ),
                          ),
                        ),
                      ),
                    ],
                  ),
                ),
                const SizedBox(height: 12),
                Row(
                  children: [
                    if (hasBudget) ...[
                      _Column(value: format(budgeted), caption: 'Budgeted', color: p.text),
                      _Column(
                        value: format(over ? -left : left),
                        caption: over ? 'Over by' : 'Left',
                        color: over ? p.danger : p.text,
                      ),
                    ],
                    _Column(value: format(income), caption: 'Income received', color: p.text),
                  ],
                ),
              ],
            );
          },
        ),
      ),
    );
  }
}

class _Column extends StatelessWidget {
  final String value;
  final String caption;
  final Color color;

  const _Column({required this.value, required this.caption, required this.color});

  @override
  Widget build(BuildContext context) {
    final p = context.palette;
    return Expanded(
      child: Column(
        children: [
          FittedBox(
            fit: BoxFit.scaleDown,
            child: Text(
              value,
              style: TextStyle(fontSize: 16, fontWeight: FontWeight.w600, color: color, fontFeatures: kTabular),
            ),
          ),
          const SizedBox(height: 2),
          Text(caption, textAlign: TextAlign.center, style: TextStyle(fontSize: 12, color: p.muted)),
        ],
      ),
    );
  }
}

/// Paints the track over the full half circle and the fill for [progress]
/// (0..1 of the arc). The canvas is width / 2 + stroke / 2 tall: the circle's
/// centre sits at width / 2 and the round caps at the ends fit inside it.
class _ArcPainter extends CustomPainter {
  final double progress;
  final Color fill;
  final Color track;
  final double stroke;

  const _ArcPainter({required this.progress, required this.fill, required this.track, required this.stroke});

  @override
  void paint(Canvas canvas, Size size) {
    final radius = (size.width - stroke) / 2;
    final centre = Offset(size.width / 2, size.height - stroke / 2);
    final rect = Rect.fromCircle(center: centre, radius: radius);
    final base = Paint()
      ..style = PaintingStyle.stroke
      ..strokeWidth = stroke
      ..strokeCap = StrokeCap.round
      ..isAntiAlias = true;

    canvas.drawArc(rect, math.pi, math.pi, false, base..color = track);
    if (progress > 0) {
      canvas.drawArc(rect, math.pi, math.pi * progress, false, base..color = fill);
    }
  }

  @override
  bool shouldRepaint(_ArcPainter old) =>
      old.progress != progress || old.fill != fill || old.track != track || old.stroke != stroke;
}
