import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../api/models.dart';
import '../state/providers.dart';
import '../theme.dart';
import '../widgets/k_app_bar.dart';
import 'budget_screen.dart';
import 'dashboard_screen.dart';
import 'events_screen.dart';
import 'goals_screen.dart';
import 'income_screen.dart';
import 'spending_screen.dart';

/// Money section (web nav "Money": Dashboard, Transactions, Budget, Savings).
/// Kids see Dashboard + Spending only (routes.jsx READERS rule).
/// Whether the Money section has any page for this member.
bool hasMoneySection(Me? me) => me == null || me.has('money') || (me.canReadMoney && me.has('savings'));

class MoneyScreen extends ConsumerWidget {
  const MoneyScreen({super.key});

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final me = ref.watch(meProvider);
    final readMoney = me?.canReadMoney ?? false;
    final money = me?.has('money') ?? true;
    final tabs = <(String, Widget)>[
      if (money) ('Dashboard', const DashboardScreen(embedded: true)),
      if (money) ('Spending', const SpendingScreen()),
      if (money) ('Events', const EventsScreen()),
      if (money && readMoney) ('Income', const IncomeScreen()),
      if (money && readMoney) ('Budget', const BudgetScreen(embedded: true)),
      if (readMoney && (me?.has('savings') ?? true)) ('Goals', const GoalsScreen(embedded: true)),
    ];
    return DefaultTabController(
      key: ValueKey(tabs.length),
      length: tabs.length,
      child: Scaffold(
        appBar: kAppBar(
          context,
          'Money',
          bottom: TabBar(
            isScrollable: true,
            tabAlignment: TabAlignment.start,
            // On the indigo app bar: white text and a translucent white pill.
            // The pill is 40px inside a 44px tap target.
            labelColor: context.palette.onChrome,
            unselectedLabelColor: context.palette.chromeSoft,
            indicator: BoxDecoration(color: const Color(0x26FFFFFF), borderRadius: BorderRadius.circular(999)),
            indicatorSize: TabBarIndicatorSize.tab,
            indicatorPadding: const EdgeInsets.symmetric(vertical: 2),
            overlayColor: WidgetStatePropertyAll(context.palette.onChrome.withValues(alpha: 0.12)),
            tabs: [for (final t in tabs) Tab(height: 44, text: t.$1)],
          ),
        ),
        body: TabBarView(children: [for (final t in tabs) t.$2]),
      ),
    );
  }
}
