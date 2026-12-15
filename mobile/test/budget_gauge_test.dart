import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:kinkit_mobile/theme.dart';
import 'package:kinkit_mobile/widgets/budget_gauge.dart';

String _money(int v) => 'Rp$v';

Widget _app(Widget child, {Brightness brightness = Brightness.light}) => MaterialApp(
      theme: buildTheme(brightness),
      home: Scaffold(body: Padding(padding: const EdgeInsets.all(16), child: child)),
    );

void main() {
  testWidgets('shows the spent amount, budget and income', (tester) async {
    await tester.pumpWidget(_app(BudgetGauge(
      spent: 2400000,
      budgeted: 3000000,
      income: 5000000,
      format: _money,
    )));
    await tester.pumpAndSettle();
    expect(find.text('Rp2400000'), findsOneWidget);
    expect(find.text('Rp3000000'), findsOneWidget);
    expect(find.text('Rp600000'), findsOneWidget);
    expect(find.text('Rp5000000'), findsOneWidget);
    expect(find.text('Budgeted'), findsOneWidget);
    expect(find.text('Left'), findsOneWidget);
    expect(find.text('Income received'), findsOneWidget);
    expect(find.text('80% of budget'), findsOneWidget);
  });

  testWidgets('shows Over by with the overage when spending passes the budget', (tester) async {
    await tester.pumpWidget(_app(BudgetGauge(
      spent: 3500000,
      budgeted: 3000000,
      income: 0,
      format: _money,
    )));
    await tester.pumpAndSettle();
    expect(find.text('Over by'), findsOneWidget);
    expect(find.text('Rp500000'), findsOneWidget);
    expect(find.text('Left'), findsNothing);
  });

  testWidgets('shows No budget set when budgeted is 0', (tester) async {
    await tester.pumpWidget(_app(BudgetGauge(
      spent: 2400000,
      budgeted: 0,
      income: 0,
      format: _money,
    )));
    await tester.pumpAndSettle();
    expect(find.text('No budget set'), findsOneWidget);
    expect(find.text('Rp2400000'), findsOneWidget);
  });

  testWidgets('semantics label carries the spent amount and the percent', (tester) async {
    final handle = tester.ensureSemantics();
    await tester.pumpWidget(_app(BudgetGauge(
      spent: 2400000,
      budgeted: 3000000,
      income: 0,
      format: _money,
    )));
    await tester.pumpAndSettle();
    expect(
      find.bySemanticsLabel(RegExp(r'Spent Rp2400000 of Rp3000000 budget, 80 percent')),
      findsOneWidget,
    );
    handle.dispose();
  });

  testWidgets('renders in dark mode without errors', (tester) async {
    await tester.pumpWidget(_app(
      BudgetGauge(spent: 3500000, budgeted: 3000000, income: 0, format: _money),
      brightness: Brightness.dark,
    ));
    await tester.pumpAndSettle();
    expect(find.text('Over by'), findsOneWidget);
  });
}
