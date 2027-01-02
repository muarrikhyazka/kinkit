import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../api/models.dart';
import '../state/data_providers.dart';
import '../state/providers.dart';
import '../theme.dart';
import '../util/dates.dart';
import '../widgets/async_view.dart';
import '../widgets/stat_card.dart';

/// Totals per event, or one event's breakdown (web: Dashboard > Events).
class EventsScreen extends ConsumerStatefulWidget {
  const EventsScreen({super.key});

  @override
  ConsumerState<EventsScreen> createState() => _EventsScreenState();
}

class _EventsScreenState extends ConsumerState<EventsScreen> {
  String? _event;

  @override
  Widget build(BuildContext context) {
    final value = ref.watch(eventReportProvider(_event));
    return PullToRefresh(
      onRefresh: () async {
        if (_event != null) ref.invalidate(eventSpendingProvider(_event!));
        ref.invalidate(eventReportProvider(_event));
        await ref.read(eventReportProvider(_event).future);
      },
      child: AsyncView<EventReport>(
        value: value,
        onRetry: () => ref.invalidate(eventReportProvider(_event)),
        builder: _body,
      ),
    );
  }

  Widget _body(EventReport report) {
    final money = ref.watch(moneyProvider);
    final p = context.palette;
    if (report.events.isEmpty) {
      return ListView(
        physics: const AlwaysScrollableScrollPhysics(),
        children: const [
          EmptyState(
            icon: Icons.sell_outlined,
            title: 'No events yet',
            message: 'Fill in Event when you add spending, or open a transaction and tap Add to event.',
          ),
        ],
      );
    }
    final current = report.events.where((e) => e.name == _event).firstOrNull;
    final topEvent = report.events.fold<int>(1, (m, e) => e.total > m ? e.total : m);
    final topCategory = report.byCategory.fold<int>(1, (m, c) => c.total > m ? c.total : m);
    final topDay = report.byDate.fold<int>(1, (m, d) => d.total > m ? d.total : m);
    final rows = current == null ? null : ref.watch(eventSpendingProvider(current.name)).valueOrNull?.rows;

    return ListView(
      physics: const AlwaysScrollableScrollPhysics(),
      padding: const EdgeInsets.only(bottom: 96),
      children: [
        Padding(
          padding: const EdgeInsets.fromLTRB(16, 12, 16, 8),
          child: DropdownButtonFormField<String?>(
            key: ValueKey(current?.name),
            value: current?.name,
            isExpanded: true,
            decoration: const InputDecoration(labelText: 'Event'),
            items: [
              const DropdownMenuItem<String?>(value: null, child: Text('All events')),
              for (final e in report.events) DropdownMenuItem<String?>(value: e.name, child: Text(e.name, overflow: TextOverflow.ellipsis)),
            ],
            onChanged: (v) => setState(() => _event = v),
          ),
        ),
        if (current == null) ...[
          const SectionTitle('Total spent per event'),
          Card(
            child: Column(
              children: [
                for (final e in report.events)
                  _bar(e.name, money.format(e.total), e.total / topEvent, p.primary, onTap: () => setState(() => _event = e.name)),
              ],
            ),
          ),
        ] else ...[
          StatGrid(children: [
            StatCard(label: 'Total spent', value: money.format(current.total), accent: p.danger, icon: Icons.shopping_bag_outlined),
            StatCard(label: 'Transactions', value: '${current.count}', accent: p.primary, icon: Icons.receipt_long_outlined),
          ]),
          const SectionTitle('By category'),
          Card(
            child: Column(
              children: [
                for (final c in report.byCategory) _bar(c.name, money.format(c.total), c.total / topCategory, categoryColor(c.name)),
              ],
            ),
          ),
          const SectionTitle('By day'),
          Card(
            child: Column(
              children: [
                for (final d in report.byDate) _bar(prettyDate(d.date), money.format(d.total), d.total / topDay, p.primary),
              ],
            ),
          ),
          if (rows != null && rows.isNotEmpty) ...[
            const SectionTitle('Transactions'),
            Card(
              child: Column(
                children: [
                  for (final s in rows)
                    ListTile(
                      dense: true,
                      title: Text(s.description.isEmpty ? (s.categoryName ?? 'Spending') : s.description, overflow: TextOverflow.ellipsis),
                      subtitle: Text('${prettyDate(s.txDate)} · ${s.categoryName ?? 'Other'}'),
                      trailing: Text(money.format(s.amount), style: const TextStyle(fontFeatures: kTabular)),
                    ),
                ],
              ),
            ),
          ],
        ],
      ],
    );
  }

  Widget _bar(String label, String amount, double ratio, Color color, {VoidCallback? onTap}) {
    return InkWell(
      onTap: onTap,
      child: Padding(
        padding: const EdgeInsets.symmetric(horizontal: 16, vertical: 12),
        child: Column(
          children: [
            Row(
              children: [
                Expanded(child: Text(label, overflow: TextOverflow.ellipsis)),
                Text(amount, style: const TextStyle(fontWeight: FontWeight.w600, fontFeatures: kTabular)),
              ],
            ),
            const SizedBox(height: 4),
            KProgressBar(value: ratio, color: color),
          ],
        ),
      ),
    );
  }
}
