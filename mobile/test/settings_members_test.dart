import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:kinkit_mobile/api/models.dart';
import 'package:kinkit_mobile/screens/settings_screen.dart';
import 'package:kinkit_mobile/state/data_providers.dart';
import 'package:kinkit_mobile/state/providers.dart';
import 'package:kinkit_mobile/theme.dart';
import 'package:shared_preferences/shared_preferences.dart';

const _members = [
  FamilyMember(id: 1, email: 'budi@example.com', displayName: 'Budi', role: 'owner', allowanceMonthly: null, spentThisMonth: 90000),
  FamilyMember(
      id: 2, email: 'ayu@example.com', displayName: 'Ayu', role: 'kid', allowanceMonthly: 200000, spentThisMonth: 50000, isMe: true),
  FamilyMember(
      id: 3, email: 'dimas@example.com', displayName: 'Dimas', role: 'kid', allowanceMonthly: 150000, spentThisMonth: 30000),
];

Future<void> _pump(WidgetTester tester, {required String role, required List<FamilyMember> members}) async {
  tester.view.physicalSize = const Size(800, 4000);
  tester.view.devicePixelRatio = 1;
  addTearDown(tester.view.reset);
  SharedPreferences.setMockInitialValues({});
  final prefs = await SharedPreferences.getInstance();
  await tester.pumpWidget(ProviderScope(
    overrides: [
      sharedPrefsProvider.overrideWithValue(prefs),
      meProvider.overrideWithValue(Me(authenticated: true, memberId: 2, role: role, displayName: 'Ayu')),
      fxRatesProvider.overrideWith((ref) async => const FxRates()),
      familyProvider.overrideWith((ref) async => FamilyData(members: members)),
    ],
    child: MaterialApp(theme: buildTheme(Brightness.light), home: const SettingsScreen()),
  ));
  await tester.pumpAndSettle();
}

void main() {
  testWidgets('a kid sees their own spending and allowance, not the other members money', (tester) async {
    await _pump(tester, role: 'kid', members: _members);

    expect(find.textContaining('allowance Rp200.000'), findsOneWidget);
    expect(find.textContaining('spent Rp50.000'), findsOneWidget);
    expect(find.textContaining('Rp150.000'), findsNothing);
    expect(find.textContaining('Rp30.000'), findsNothing);
    expect(find.textContaining('Rp90.000'), findsNothing);
  });

  testWidgets('a parent sees every member money', (tester) async {
    await _pump(tester, role: 'parent', members: _members);

    expect(find.textContaining('allowance Rp200.000'), findsOneWidget);
    expect(find.textContaining('allowance Rp150.000'), findsOneWidget);
    expect(find.textContaining('spent Rp90.000'), findsOneWidget);
  });

  testWidgets('the web hint names the tab once and the role reads "Family admin"', (tester) async {
    await _pump(tester, role: 'owner', members: _members);

    expect(find.textContaining('Settings > Categories & accounts'), findsOneWidget);
    expect(find.textContaining('Family Admin'), findsNothing);
    expect(find.textContaining('Family admin'), findsWidgets);
  });
}
