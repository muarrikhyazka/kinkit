import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:kinkit_tv/src/budget_gauge.dart';
import 'package:kinkit_tv/src/money.dart';
import 'package:kinkit_tv/src/theme.dart';

Widget _host(Widget child) => MaterialApp(
      home: Scaffold(
        body: SizedBox(width: 470, height: 300, child: child),
      ),
    );

void main() {
  final money = Money(currency: 'IDR');

  test('arc colour: primary under 80%, warning 80 to 100%, danger over 100%', () {
    expect(gaugeToneFor(0.79), TvColors.primary);
    expect(gaugeToneFor(0.8), TvColors.warning);
    expect(gaugeToneFor(1.0), TvColors.warning);
    expect(gaugeToneFor(1.01), TvColors.negative);
  });

  testWidgets('shows spent, percent and the three columns', (tester) async {
    final semantics = tester.ensureSemantics();
    await tester.pumpWidget(_host(BudgetGauge(
      budgeted: 3000000,
      spent: 2400000,
      income: 5000000,
      money: money,
    )));
    await tester.pumpAndSettle();

    expect(find.bySemanticsLabel('Spent Rp2.400.000 of Rp3.000.000 budget, 80 percent'), findsOneWidget);
    expect(find.text('Spent this month'), findsOneWidget);
    expect(find.text('80% of budget'), findsOneWidget);
    expect(find.text('Budgeted'), findsOneWidget);
    expect(find.text('Rp3.000.000'), findsOneWidget);
    expect(find.text('Left'), findsOneWidget);
    expect(find.text('Rp600.000'), findsOneWidget);
    expect(find.text('Income received'), findsOneWidget);
    expect(find.text('Rp5.000.000'), findsOneWidget);
    semantics.dispose();
  });

  testWidgets('over budget swaps Left for Over by with the positive overage', (tester) async {
    await tester.pumpWidget(_host(BudgetGauge(
      budgeted: 1000000,
      spent: 1500000,
      income: 2000000,
      money: money,
    )));
    await tester.pumpAndSettle();

    expect(find.text('Over by'), findsOneWidget);
    expect(find.text('Left'), findsNothing);
    expect(find.text('Rp500.000'), findsOneWidget);
  });

  testWidgets('no budget shows only the income column and the No budget set message', (tester) async {
    final semantics = tester.ensureSemantics();
    await tester.pumpWidget(_host(BudgetGauge(
      budgeted: 0,
      spent: 500000,
      income: 2000000,
      money: money,
    )));
    await tester.pumpAndSettle();

    expect(find.bySemanticsLabel('Spent Rp500.000. No budget set'), findsOneWidget);
    expect(find.text('No budget set'), findsOneWidget);
    expect(find.text('Budgeted'), findsNothing);
    expect(find.text('Left'), findsNothing);
    expect(find.text('Over by'), findsNothing);
    expect(find.text('Income received'), findsOneWidget);
    expect(find.text('Rp2.000.000'), findsOneWidget);
    semantics.dispose();
  });
}
