import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../api/models.dart';
import '../state/data_providers.dart';
import '../state/providers.dart';
import '../theme.dart';
import '../util/dates.dart';
import '../widgets/amount_field.dart';
import '../widgets/async_view.dart';

const _kindLabels = {'bill': 'Bill', 'debt': 'Debt', 'loan': 'Loan given'};

void _changed(WidgetRef ref) {
  ref.invalidate(billsProvider);
  ref.invalidate(todayProvider);
}

/// Bills and debts the household owes, and money owed to it (web: Bills).
/// Family admins and parents edit; other readers look.
class BillsScreen extends ConsumerWidget {
  const BillsScreen({super.key});

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final bills = ref.watch(billsProvider);
    final canEdit = ref.watch(meProvider)?.canManage ?? false;

    Future<void> refresh() async {
      ref.invalidate(billsProvider);
      await ref.read(billsProvider.future);
    }

    return Scaffold(
      appBar: AppBar(title: const Text('Bills and debts')),
      floatingActionButton: canEdit
          ? FloatingActionButton.extended(
              heroTag: 'add-bill',
              onPressed: () => _openForm(context),
              icon: const Icon(Icons.add),
              label: const Text('Add'),
            )
          : null,
      body: PullToRefresh(
        onRefresh: refresh,
        child: AsyncView<List<Bill>>(
          value: bills,
          onRetry: refresh,
          builder: (list) {
            if (list.isEmpty) {
              return ListView(children: [
                EmptyState(
                  icon: Icons.receipt_long_outlined,
                  title: 'No bills or debts',
                  message: canEdit ? 'Tap Add to track one.' : 'A parent can add them.',
                ),
              ]);
            }
            final open = list.where((b) => !b.paid && b.kind != 'loan').toList();
            final owed = list.where((b) => !b.paid && b.kind == 'loan').toList();
            final paid = list.where((b) => b.paid).toList();
            return ListView(
              padding: const EdgeInsets.only(bottom: 96),
              children: [
                for (final (title, rows) in [('To pay', open), ('Owed to you', owed), ('Paid', paid)])
                  if (rows.isNotEmpty) ...[
                    SectionTitle(title),
                    Card(child: Column(children: [for (final b in rows) _BillTile(b)])),
                  ],
              ],
            );
          },
        ),
      ),
    );
  }
}

class _BillTile extends ConsumerWidget {
  final Bill bill;
  const _BillTile(this.bill);

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final money = ref.watch(moneyProvider);
    final p = context.palette;
    final b = bill;
    final parts = [
      _kindLabels[b.kind] ?? b.kind,
      if (b.dueDate != null) '${b.overdue ? 'Overdue since' : 'Due'} ${prettyDate(b.dueDate!)}',
      if (b.repeatMonthly) 'monthly',
      if (b.paidAmount > 0 && !b.paid) '${money.format(b.paidAmount)} paid',
    ];
    return ListTile(
      title: Text(b.name),
      subtitle: Text(parts.join(' · '), style: TextStyle(color: b.overdue ? p.danger : p.muted)),
      trailing: Text(money.format(b.paid ? b.amount : b.remaining),
          style: TextStyle(fontWeight: FontWeight.w700, color: p.text, fontFeatures: kTabular)),
      onTap: () => showModalBottomSheet<void>(
        context: context,
        isScrollControlled: true,
        useSafeArea: true,
        showDragHandle: true,
        builder: (_) => _BillSheet(b),
      ),
    );
  }
}

void _openForm(BuildContext context, [Bill? bill]) {
  showModalBottomSheet<void>(
    context: context,
    isScrollControlled: true,
    useSafeArea: true,
    showDragHandle: true,
    builder: (_) => _BillForm(bill),
  );
}

/// Details, payments (the latest can be undone) and actions.
class _BillSheet extends ConsumerStatefulWidget {
  final Bill bill;
  const _BillSheet(this.bill);

  @override
  ConsumerState<_BillSheet> createState() => _BillSheetState();
}

class _BillSheetState extends ConsumerState<_BillSheet> {
  late final Future<List<BillPayment>> _payments = ref.read(apiProvider).billPayments(widget.bill.id);
  bool _busy = false;

  /// Runs a change, then closes the sheet (the list shows the new state).
  Future<void> _run(Future<void> Function() job, String done) async {
    if (_busy) return;
    setState(() => _busy = true);
    try {
      await job();
      _changed(ref);
      if (!mounted) return;
      showSnack(context, done);
      Navigator.pop(context);
    } catch (e) {
      if (!mounted) return;
      showSnack(context, '$e', error: true);
      setState(() => _busy = false);
    }
  }

  Future<void> _pay() async {
    final money = ref.read(moneyProvider);
    final b = widget.bill;
    final ctrl = TextEditingController();
    final form = GlobalKey<FormState>();
    // 0 = everything that is left
    final amount = await showDialog<num>(
      context: context,
      builder: (ctx) => AlertDialog(
        title: Text('Record payment: ${b.name}'),
        content: Form(
          key: form,
          child: AmountField(controller: ctrl, label: 'Part payment', currency: money.inputCurrency),
        ),
        actions: [
          TextButton(onPressed: () => Navigator.pop(ctx), child: const Text('Cancel')),
          TextButton(
            onPressed: () {
              if (form.currentState?.validate() ?? false) Navigator.pop(ctx, money.parseInput(ctrl.text));
            },
            child: const Text('Pay this amount'),
          ),
          FilledButton(onPressed: () => Navigator.pop(ctx, 0), child: Text('Pay all ${money.format(b.remaining)}')),
        ],
      ),
    );
    if (amount == null) return;
    final api = ref.read(apiProvider);
    await _run(
        () => amount == 0 ? api.payBill(b.id) : api.payBill(b.id, amount: amount, currency: money.sendCurrency),
        'Payment recorded');
  }

  Future<void> _delete() async {
    final ok = await confirmDialog(context,
        title: 'Delete "${widget.bill.name}"?', message: 'Its payment history goes with it.');
    if (ok) await _run(() => ref.read(apiProvider).deleteBill(widget.bill.id), 'Deleted');
  }

  @override
  Widget build(BuildContext context) {
    final b = widget.bill;
    final money = ref.watch(moneyProvider);
    final canEdit = ref.watch(meProvider)?.canManage ?? false;
    final p = context.palette;
    return SingleChildScrollView(
      padding: const EdgeInsets.fromLTRB(20, 0, 20, 20),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          Text(b.name, style: TextStyle(fontSize: 20, fontWeight: FontWeight.w700, color: p.text)),
          Text('${money.format(b.remaining)} left of ${money.format(b.amount)}', style: TextStyle(color: p.muted)),
          if (b.note.isNotEmpty) ...[const SizedBox(height: 8), Text(b.note)],
          const SizedBox(height: 8),
          FutureBuilder<List<BillPayment>>(
            future: _payments,
            builder: (context, snap) {
              if (snap.hasError) return Text("Couldn't load payments. ${snap.error}", style: TextStyle(color: p.danger));
              final list = snap.data;
              if (list == null) return const LinearProgressIndicator();
              if (list.isEmpty) return Text('No payments yet', style: TextStyle(color: p.muted));
              return Column(
                children: [
                  for (final (i, pay) in list.indexed)
                    ListTile(
                      contentPadding: EdgeInsets.zero,
                      title: Text(money.format(pay.amount)),
                      subtitle: Text([prettyDate(pay.paidOn), if (pay.memberName.isNotEmpty) pay.memberName].join(' · ')),
                      trailing: canEdit && i == 0
                          ? TextButton(
                              onPressed: _busy
                                  ? null
                                  : () => _run(
                                      () => ref.read(apiProvider).undoBillPayment(b.id, pay.id), 'Payment undone'),
                              child: const Text('Undo'),
                            )
                          : null,
                    ),
                ],
              );
            },
          ),
          if (canEdit) ...[
            const SizedBox(height: 12),
            if (!b.paid) FilledButton(onPressed: _busy ? null : _pay, child: const Text('Record payment')),
            const SizedBox(height: 8),
            OutlinedButton(
              onPressed: _busy
                  ? null
                  : () {
                      final nav = Navigator.of(context);
                      nav.pop();
                      _openForm(nav.context, b);
                    },
              child: const Text('Edit'),
            ),
            TextButton(
                onPressed: _busy ? null : _delete, child: Text('Delete', style: TextStyle(color: p.danger))),
          ],
        ],
      ),
    );
  }
}

class _BillForm extends ConsumerStatefulWidget {
  final Bill? bill;
  const _BillForm(this.bill);

  @override
  ConsumerState<_BillForm> createState() => _BillFormState();
}

class _BillFormState extends ConsumerState<_BillForm> {
  final _form = GlobalKey<FormState>();
  late final _money = ref.read(moneyProvider);
  late final _initialAmount = widget.bill == null ? '' : _money.inputText(widget.bill!.amount);
  late final _name = TextEditingController(text: widget.bill?.name ?? '');
  late final _amount = TextEditingController(text: _initialAmount);
  late final _note = TextEditingController(text: widget.bill?.note ?? '');
  late String _kind = widget.bill?.kind ?? 'bill';
  late String? _due = widget.bill?.dueDate;
  late bool _monthly = widget.bill?.repeatMonthly ?? false;
  bool _busy = false;
  String? _error;

  @override
  void dispose() {
    _name.dispose();
    _amount.dispose();
    _note.dispose();
    super.dispose();
  }

  Future<void> _pickDue() async {
    final d = await showDatePicker(
      context: context,
      initialDate: DateTime.tryParse(_due ?? '') ?? DateTime.now(),
      firstDate: DateTime(2000),
      lastDate: DateTime(2100),
    );
    if (d != null) setState(() => _due = isoDate(d));
  }

  Future<void> _save() async {
    if (_busy || !(_form.currentState?.validate() ?? false)) return;
    if (_monthly && _due == null) {
      setState(() => _error = 'A monthly bill needs a due date.');
      return;
    }
    setState(() {
      _busy = true;
      _error = null;
    });
    final bill = widget.bill;
    final body = <String, dynamic>{
      'name': _name.text.trim(),
      'kind': _kind,
      'due_date': _due ?? '',
      'repeat_monthly': _monthly,
      'note': _note.text.trim(),
      // unchanged amounts are not re-sent, so rounding never creeps in
      if (bill == null || _amount.text != _initialAmount) ...{
        'amount': _money.parseInput(_amount.text),
        if (_money.sendCurrency != null) 'currency': _money.sendCurrency,
      },
    };
    try {
      final api = ref.read(apiProvider);
      bill == null ? await api.createBill(body) : await api.updateBill(bill.id, body);
      _changed(ref);
      if (mounted) Navigator.pop(context);
    } catch (e) {
      if (mounted) {
        setState(() {
          _busy = false;
          _error = '$e';
        });
      }
    }
  }

  @override
  Widget build(BuildContext context) {
    final p = context.palette;
    return Padding(
      padding: EdgeInsets.fromLTRB(20, 0, 20, 20 + MediaQuery.of(context).viewInsets.bottom),
      child: Form(
        key: _form,
        child: SingleChildScrollView(
          child: Column(
            mainAxisSize: MainAxisSize.min,
            crossAxisAlignment: CrossAxisAlignment.stretch,
            children: [
              Text(widget.bill == null ? 'New bill or debt' : 'Edit',
                  style: TextStyle(fontSize: 20, fontWeight: FontWeight.w700, color: p.text)),
              const SizedBox(height: 12),
              SegmentedButton<String>(
                segments: [for (final e in _kindLabels.entries) ButtonSegment(value: e.key, label: Text(e.value))],
                selected: {_kind},
                onSelectionChanged: (s) => setState(() => _kind = s.first),
              ),
              const SizedBox(height: 12),
              TextFormField(
                controller: _name,
                textCapitalization: TextCapitalization.sentences,
                maxLength: 200,
                decoration: const InputDecoration(labelText: 'Name', counterText: ''),
                validator: (v) => (v ?? '').trim().isEmpty ? 'Enter a name' : null,
              ),
              const SizedBox(height: 12),
              AmountField(controller: _amount, label: 'Amount', currency: _money.inputCurrency),
              const SizedBox(height: 12),
              Row(children: [
                Expanded(
                  child: OutlinedButton.icon(
                    onPressed: _pickDue,
                    icon: const Icon(Icons.event),
                    label: Text(_due == null ? 'Due date (optional)' : 'Due ${prettyDate(_due!)}'),
                  ),
                ),
                if (_due != null)
                  IconButton(
                      tooltip: 'Clear due date',
                      onPressed: () => setState(() {
                            _due = null;
                            _monthly = false;
                          }),
                      icon: const Icon(Icons.close)),
              ]),
              SwitchListTile(
                contentPadding: EdgeInsets.zero,
                title: const Text('Repeats monthly'),
                value: _monthly,
                onChanged: (v) => setState(() => _monthly = v),
              ),
              TextFormField(
                controller: _note,
                maxLength: 1000,
                decoration: const InputDecoration(labelText: 'Note', counterText: ''),
              ),
              if (_error != null) ...[const SizedBox(height: 12), Text(_error!, style: TextStyle(color: p.danger))],
              const SizedBox(height: 16),
              FilledButton(onPressed: _busy ? null : _save, child: const Text('Save')),
            ],
          ),
        ),
      ),
    );
  }
}
