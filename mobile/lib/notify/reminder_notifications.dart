import 'package:flutter/foundation.dart';
import 'package:flutter/material.dart';
import 'package:flutter_local_notifications/flutter_local_notifications.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:timezone/timezone.dart' as tz;

import '../api/models.dart';
import '../state/data_providers.dart';
import '../state/providers.dart';
import '../theme.dart';

/// Notifications for reminders and due bills, scheduled on this phone from what
/// the server returned last. No push service is involved.

class PlannedNotification {
  final int id;
  final DateTime at;
  final String title;
  final String body;
  const PlannedNotification(this.id, this.at, this.title, this.body);
}

/// iOS keeps at most 64 pending notifications.
const _maxPlanned = 50;

List<PlannedNotification> planNotifications({
  required List<ReminderOccurrence> reminders,
  required List<Bill> bills,
  required int memberId,
  required DateTime now,
  required String Function(int idr) format,
}) {
  final out = <PlannedNotification>[];
  for (final r in reminders) {
    if (r.status == 'done' || r.status == 'missed') continue;
    if (r.assigneeId != null && r.assigneeId != memberId) continue;
    final at = r.snoozedUntil ?? r.dueAt;
    if (at == null || !at.isAfter(now)) continue;
    out.add(PlannedNotification(r.id * 2, at, r.title, r.notes.isEmpty ? 'Reminder' : r.notes));
  }
  for (final b in bills) {
    final due = b.paid || b.dueDate == null ? null : DateTime.tryParse(b.dueDate!);
    if (due == null) continue;
    final at = DateTime(due.year, due.month, due.day, 9); // morning of the due date, phone time
    if (!at.isAfter(now)) continue;
    out.add(PlannedNotification(b.id * 2 + 1, at, b.name,
        b.kind == 'loan' ? '${format(b.remaining)} owed to you is due today' : '${format(b.remaining)} is due today'));
  }
  out.sort((a, b) => a.at.compareTo(b.at));
  return out.length > _maxPlanned ? out.sublist(0, _maxPlanned) : out;
}

bool get notificationsSupported =>
    !kIsWeb && (defaultTargetPlatform == TargetPlatform.android || defaultTargetPlatform == TargetPlatform.iOS);

class ReminderNotifications {
  final _plugin = FlutterLocalNotificationsPlugin();
  bool _ready = false;
  Future<void> _queue = Future.value();

  Future<void> _init() async {
    if (_ready) return;
    await _plugin.initialize(const InitializationSettings(
      android: AndroidInitializationSettings('ic_notification'),
      iOS: DarwinInitializationSettings(
          requestAlertPermission: false, requestBadgePermission: false, requestSoundPermission: false),
    ));
    _ready = true;
  }

  /// Asks the system for permission; false when the person says no.
  Future<bool> requestPermission() async {
    await _init();
    final android = _plugin.resolvePlatformSpecificImplementation<AndroidFlutterLocalNotificationsPlugin>();
    if (android != null) return await android.requestNotificationsPermission() ?? true;
    final ios = _plugin.resolvePlatformSpecificImplementation<IOSFlutterLocalNotificationsPlugin>();
    return await ios?.requestPermissions(alert: true, badge: true, sound: true) ?? false;
  }

  /// Runs changes one after another so a slow sync can't undo a later cancel.
  Future<void> _serial(Future<void> Function() job) => _queue = _queue.then((_) => job()).catchError((_) {});

  Future<void> cancelAll() => _serial(() async {
        await _init();
        await _plugin.cancelAll();
      });

  Future<void> replace(List<PlannedNotification> planned, {required bool Function() stillWanted}) => _serial(() async {
        if (!stillWanted()) return;
        await _init();
        await _plugin.cancelAll();
        for (final n in planned) {
          await _plugin.zonedSchedule(
            n.id,
            n.title,
            n.body,
            // an absolute instant, so the phone's time zone doesn't matter
            tz.TZDateTime.from(n.at, tz.UTC),
            const NotificationDetails(
              android: AndroidNotificationDetails('reminders', 'Reminders and bills',
                  channelDescription: 'Reminders and bills that are due',
                  importance: Importance.high,
                  priority: Priority.high,
                  visibility: NotificationVisibility.private),
              iOS: DarwinNotificationDetails(),
            ),
            androidScheduleMode: AndroidScheduleMode.inexactAllowWhileIdle,
          );
        }
      });
}

final reminderNotificationsProvider = Provider<ReminderNotifications>((ref) => ReminderNotifications());

const _kEnabled = 'kinkit.notify';
const _kPromptSeen = 'kinkit.notifyPromptSeen';

class NotifyEnabledNotifier extends Notifier<bool> {
  @override
  bool build() => ref.watch(sharedPrefsProvider).getBool(_kEnabled) ?? false;

  /// Returns false when the system permission was refused.
  Future<bool> set(bool on) async {
    final service = ref.read(reminderNotificationsProvider);
    if (on && !await service.requestPermission()) return false;
    await ref.read(sharedPrefsProvider).setBool(_kEnabled, on);
    state = on;
    on ? await syncNotifications(ref.read) : await service.cancelAll();
    return true;
  }
}

final notifyEnabledProvider = NotifierProvider<NotifyEnabledNotifier, bool>(NotifyEnabledNotifier.new);

typedef Reader = T Function<T>(ProviderListenable<T> provider);

/// Fetches what is coming up and replaces the scheduled notifications. On a
/// network error the previous schedule stays.
Future<void> syncNotifications(Reader read) async {
  final me = read(meProvider);
  if (me == null || !read(notifyEnabledProvider) || !notificationsSupported) return;
  try {
    final api = read(apiProvider);
    final reminders = await api.upcomingReminders(days: 14);
    var bills = const <Bill>[];
    if (me.canReadMoney) {
      try {
        bills = await api.bills();
      } catch (_) {} // older server without bills
    }
    final planned = planNotifications(
        reminders: reminders,
        bills: bills,
        memberId: me.memberId,
        now: DateTime.now(),
        format: read(moneyProvider).format);
    await read(reminderNotificationsProvider)
        .replace(planned, stillWanted: () => read(meProvider)?.memberId == me.memberId && read(notifyEnabledProvider));
  } catch (_) {}
}

/// Keeps the schedule fresh while signed in: on start, on resume, and whenever
/// Today (which every reminder or bill change invalidates) reloads.
class NotificationSync extends ConsumerStatefulWidget {
  final Widget child;
  const NotificationSync({super.key, required this.child});

  @override
  ConsumerState<NotificationSync> createState() => _NotificationSyncState();
}

class _NotificationSyncState extends ConsumerState<NotificationSync> with WidgetsBindingObserver {
  @override
  void initState() {
    super.initState();
    WidgetsBinding.instance.addObserver(this);
    WidgetsBinding.instance.addPostFrameCallback((_) => _sync());
  }

  @override
  void dispose() {
    WidgetsBinding.instance.removeObserver(this);
    super.dispose();
  }

  void _sync() {
    if (mounted) syncNotifications(ref.read);
  }

  @override
  void didChangeAppLifecycleState(AppLifecycleState state) {
    if (state == AppLifecycleState.resumed) _sync();
  }

  @override
  Widget build(BuildContext context) {
    if (ref.watch(notifyEnabledProvider)) {
      ref.listen(todayProvider, (prev, next) {
        if (next.hasValue && !next.isLoading && (prev?.isLoading ?? false)) _sync();
      });
    }
    return widget.child;
  }
}

/// One-time offer shown where reminders live.
class NotifyPromptCard extends ConsumerStatefulWidget {
  const NotifyPromptCard({super.key});

  @override
  ConsumerState<NotifyPromptCard> createState() => _NotifyPromptCardState();
}

class _NotifyPromptCardState extends ConsumerState<NotifyPromptCard> {
  Future<void> _dismiss() async {
    await ref.read(sharedPrefsProvider).setBool(_kPromptSeen, true);
    if (mounted) setState(() {});
  }

  Future<void> _turnOn() async {
    final ok = await ref.read(notifyEnabledProvider.notifier).set(true);
    if (!mounted) return;
    if (!ok) {
      ScaffoldMessenger.of(context).showSnackBar(
          const SnackBar(content: Text('Notifications are blocked. Allow them for Kinkit in the phone settings.')));
    }
    await _dismiss();
  }

  @override
  Widget build(BuildContext context) {
    final seen = ref.watch(sharedPrefsProvider).getBool(_kPromptSeen) ?? false;
    if (!notificationsSupported || seen || ref.watch(notifyEnabledProvider)) return const SizedBox.shrink();
    return Card(
      child: Padding(
        padding: const EdgeInsets.fromLTRB(16, 12, 16, 8),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.stretch,
          children: [
            Text('Get reminders and due bills as notifications on this phone.',
                style: TextStyle(color: context.palette.text)),
            Row(
              mainAxisAlignment: MainAxisAlignment.end,
              children: [
                TextButton(onPressed: _dismiss, child: const Text('Not now')),
                TextButton(onPressed: _turnOn, child: const Text('Turn on')),
              ],
            ),
          ],
        ),
      ),
    );
  }
}
