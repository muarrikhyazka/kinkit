import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../game/nav_mode.dart';
import '../game/town_map_screen.dart';
import '../state/providers.dart';
import '../theme.dart';
import '../widgets/quick_add_sheet.dart';
import 'chores_screen.dart';
import 'money_screen.dart';
import 'more_screen.dart';
import 'reminders_screen.dart';
import 'today_screen.dart';

/// Bottom navigation mirroring the web nav (routes.jsx):
/// Today · Reminders · Chores · Money · More. Leaderboard, Lists, Meals, Widgets,
/// Calendar and Settings live under More (web sidebar "Family" group).
/// With Settings > Navigation set to "Town map" the first tab is the walkable
/// town map instead of Today (Today is then the building in the middle).
class HomeShell extends ConsumerStatefulWidget {
  const HomeShell({super.key});

  @override
  ConsumerState<HomeShell> createState() => _HomeShellState();
}

class _HomeShellState extends ConsumerState<HomeShell> {
  String? _selected;

  static const _todayTab = _Tab('Today', Icons.wb_sunny_outlined, Icons.wb_sunny);
  static const _remindersTab = _Tab('Reminders', Icons.notifications_none, Icons.notifications);
  static const _choresTab = _Tab('Chores', Icons.checklist_outlined, Icons.checklist);
  static const _moneyTab = _Tab('Money', Icons.account_balance_wallet_outlined, Icons.account_balance_wallet);
  static const _moreTab = _Tab('More', Icons.menu, Icons.menu);

  // "Town" fits the bar; the screen itself is titled "Town map".
  static const _mapTab = _Tab('Town', Icons.map_outlined, Icons.map);

  @override
  Widget build(BuildContext context) {
    final me = ref.watch(meProvider);
    final townMap = ref.watch(navModeProvider) == NavMode.townMap;
    bool on(String module) => me?.has(module) ?? true;
    final pages = <(_Tab, Widget)>[
      townMap ? (_mapTab, const TownMapScreen()) : (_todayTab, const TodayScreen()),
      if (on('reminders')) (_remindersTab, const RemindersScreen()),
      if (on('chores')) (_choresTab, const ChoresScreen()),
      if (hasMoneySection(me)) (_moneyTab, const MoneyScreen()),
      (_moreTab, const MoreScreen()),
    ];
    final current = pages.indexWhere((p) => p.$1.label == _selected);
    final index = current < 0 ? 0 : current;
    final tab = pages[index].$1;
    final canAdd = me?.canAddSpending ?? false;
    // Quick add on Today and Money (Reminders/Chores have their own actions).
    final showFab = canAdd && (index == 0 || tab == _moneyTab);
    return Scaffold(
      body: IndexedStack(
        index: index,
        // Keyed so a page keeps its state when a feature above it is switched off.
        children: [for (final p in pages) KeyedSubtree(key: ValueKey(p.$1.label), child: p.$2)],
      ),
      floatingActionButton: showFab
          ? FloatingActionButton(
              heroTag: 'quick-add',
              tooltip: 'Quick add',
              onPressed: () => showQuickAdd(context, allowIncome: me?.canManage ?? false),
              child: const Icon(Icons.add),
            )
          : null,
      // White bar with a hairline and purple selection (web chrome counterpart).
      bottomNavigationBar: DecoratedBox(
        decoration: BoxDecoration(border: Border(top: BorderSide(color: context.palette.border))),
        child: NavigationBar(
          selectedIndex: index,
          onDestinationSelected: (i) => setState(() => _selected = pages[i].$1.label),
          destinations: [
            for (final p in pages)
              NavigationDestination(icon: Icon(p.$1.icon), selectedIcon: Icon(p.$1.selectedIcon), label: p.$1.label),
          ],
        ),
      ),
    );
  }
}

class _Tab {
  final String label;
  final IconData icon;
  final IconData selectedIcon;
  const _Tab(this.label, this.icon, this.selectedIcon);
}
