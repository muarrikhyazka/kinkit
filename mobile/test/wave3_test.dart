import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:kinkit_mobile/api/models.dart';
import 'package:kinkit_mobile/notify/reminder_notifications.dart';
import 'package:kinkit_mobile/security/app_lock.dart';
import 'package:kinkit_mobile/state/providers.dart';
import 'package:kinkit_mobile/theme.dart';
import 'package:kinkit_mobile/util/money.dart';

class _FixedUrl extends BaseUrlNotifier {
  @override
  String build() => 'x';
}

class _Restored extends AuthNotifier {
  @override
  Future<Me?> build() async => const Me(authenticated: true, memberId: 1);
}

void main() {
  test('typed amounts follow the household currency', () {
    const usd = MoneyFormatter(currency: 'USD', rates: {'USD': 0.0000625});
    expect(usd.inputCurrency, 'USD');
    expect(usd.sendCurrency, 'USD');
    expect(usd.inputText(8000000), '500');
    expect(usd.inputText(168000), '10.50');
    expect(usd.parseInput('12.50'), 12.5);

    const idr = MoneyFormatter();
    expect(idr.sendCurrency, isNull);
    expect(idr.inputText(48000), '48000');
    expect(idr.parseInput('25k'), 25000);

    // No rate: amounts stay IDR rather than being converted wrongly.
    expect(const MoneyFormatter(currency: 'USD', rates: {}).sendCurrency, isNull);
  });

  test('notifications cover my open reminders and unpaid due bills', () {
    final now = DateTime(2027, 1, 10, 12);
    ReminderOccurrence r(int id, {int? who, String status = 'pending', int hours = 1, DateTime? snoozed}) =>
        ReminderOccurrence(
            id: id, title: 'r$id', assigneeId: who, status: status, dueAt: now.add(Duration(hours: hours)), snoozedUntil: snoozed);
    final planned = planNotifications(
      reminders: [
        r(1),
        r(2, who: 7),
        r(3, who: 8),
        r(4, status: 'done'),
        r(5, hours: -1),
        r(6, hours: -1, status: 'snoozed', snoozed: now.add(const Duration(hours: 2))),
      ],
      bills: const [
        Bill(id: 1, name: 'Power', remaining: 100, dueDate: '2027-01-12'),
        Bill(id: 2, name: 'Paid', paid: true, dueDate: '2027-01-12'),
        Bill(id: 3, name: 'Past', remaining: 1, dueDate: '2027-01-10'),
      ],
      memberId: 7,
      now: now,
      format: (v) => 'Rp$v',
    );
    expect(planned.map((n) => n.title), ['r1', 'r2', 'r6', 'Power']);
    expect(planned.last.at, DateTime(2027, 1, 12, 9));
    expect({for (final n in planned) n.id}.length, planned.length);
  });

  test('the PIN is checked, hashed and wrong tries are counted', () async {
    final store = MemoryLockStore();
    final c = ProviderContainer(overrides: [lockStoreProvider.overrideWithValue(store)]);
    addTearDown(c.dispose);
    final lock = c.read(lockConfigProvider.notifier);
    await lock.enable('server#1', '1234');
    expect(store.value, isNot(contains('1234')));
    expect(await lock.check('0000'), isFalse);
    expect(LockConfig.decode(store.value)!.failed, 1);
    expect(await lock.check('1234'), isTrue);
    expect(LockConfig.decode(store.value)!.failed, 0);
    await lock.disable();
    expect(store.value, isNull);
  });

  testWidgets('a restored session starts locked and the PIN opens it', (tester) async {
    final store = MemoryLockStore();
    final config = LockConfig(owner: 'x#1', salt: 's', hash: hashPin('s', '1234'));
    await tester.pumpWidget(ProviderScope(
      overrides: [
        lockStoreProvider.overrideWithValue(store),
        initialLockProvider.overrideWithValue(config),
        baseUrlProvider.overrideWith(() => _FixedUrl()),
        authProvider.overrideWith(() => _Restored()),
      ],
      child: MaterialApp(
        theme: buildTheme(Brightness.light),
        builder: (context, child) => AppLockGate(child: child!),
        home: const Text('secret'),
      ),
    ));
    await tester.pumpAndSettle();
    expect(find.text('Enter your PIN'), findsOneWidget);
    expect(find.text('secret'), findsNothing);
    for (final d in ['1', '2', '3', '4']) {
      await tester.tap(find.text(d));
      await tester.pump();
    }
    await tester.tap(find.byIcon(Icons.check));
    await tester.pumpAndSettle();
    expect(find.text('secret'), findsOneWidget);
  });

  testWidgets('the PIN pad submits the typed digits', (tester) async {
    String? got;
    await tester.pumpWidget(MaterialApp(
      theme: buildTheme(Brightness.light),
      home: Scaffold(body: PinPad(title: 'Enter your PIN', onSubmit: (p) async => got = p)),
    ));
    for (final d in ['2', '5', '8', '0']) {
      await tester.tap(find.text(d));
      await tester.pump();
    }
    await tester.tap(find.byIcon(Icons.check));
    await tester.pump();
    expect(got, '2580');
  });
}
