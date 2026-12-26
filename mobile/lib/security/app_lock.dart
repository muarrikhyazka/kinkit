import 'dart:convert';
import 'dart:math';

import 'package:crypto/crypto.dart';
import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_secure_storage/flutter_secure_storage.dart';
import 'package:local_auth/local_auth.dart';

import '../api/models.dart';
import '../state/providers.dart';
import '../theme.dart';
import '../widgets/kinkit_logo.dart';

/// Optional PIN (and biometric) lock for this phone. It guards the screen, not
/// the data: the session cookie stays where it was. Forgetting the PIN means
/// signing out.

const maxPinTries = 5;
const lockAfter = Duration(seconds: 60);

abstract class LockStore {
  Future<String?> read();
  Future<void> write(String? value);
}

class SecureLockStore implements LockStore {
  static const _key = 'kinkit.appLock';
  final _storage = const FlutterSecureStorage();

  @override
  Future<String?> read() => _storage.read(key: _key);

  @override
  Future<void> write(String? value) =>
      value == null ? _storage.delete(key: _key) : _storage.write(key: _key, value: value);
}

class MemoryLockStore implements LockStore {
  String? value;
  MemoryLockStore([this.value]);
  @override
  Future<String?> read() async => value;
  @override
  Future<void> write(String? v) async => value = v;
}

class LockConfig {
  final String owner; // who set it: another login is never locked by it
  final String salt;
  final String hash;
  final bool biometrics;
  final int failed;

  const LockConfig({required this.owner, required this.salt, required this.hash, this.biometrics = false, this.failed = 0});

  static LockConfig? decode(String? s) {
    if (s == null) return null;
    try {
      final j = jsonDecode(s) as Map<String, dynamic>;
      return LockConfig(
          owner: j['owner'] as String,
          salt: j['salt'] as String,
          hash: j['hash'] as String,
          biometrics: j['bio'] == true,
          failed: (j['failed'] as num?)?.toInt() ?? 0);
    } catch (_) {
      return null;
    }
  }

  String encode() => jsonEncode({'owner': owner, 'salt': salt, 'hash': hash, 'bio': biometrics, 'failed': failed});

  LockConfig copyWith({bool? biometrics, int? failed}) => LockConfig(
      owner: owner, salt: salt, hash: hash, biometrics: biometrics ?? this.biometrics, failed: failed ?? this.failed);
}

String hashPin(String salt, String pin) => sha256.convert(utf8.encode('$salt:$pin')).toString();

String lockOwner(String baseUrl, Me me) => '$baseUrl#${me.memberId}';

final lockStoreProvider = Provider<LockStore>((ref) => MemoryLockStore());

/// Read in main() before the first frame, so locked content never flashes.
final initialLockProvider = Provider<LockConfig?>((ref) => null);

class LockNotifier extends Notifier<LockConfig?> {
  @override
  LockConfig? build() => ref.watch(initialLockProvider);

  Future<void> _save(LockConfig? c) async {
    state = c;
    await ref.read(lockStoreProvider).write(c?.encode());
  }

  Future<void> enable(String owner, String pin, {bool biometrics = false}) {
    final r = Random.secure();
    final salt = base64Encode(List.generate(16, (_) => r.nextInt(256)));
    return _save(LockConfig(owner: owner, salt: salt, hash: hashPin(salt, pin), biometrics: biometrics));
  }

  Future<void> disable() => _save(null);

  /// True when the PIN is right. Wrong tries are counted across restarts.
  Future<bool> check(String pin) async {
    final c = state;
    if (c == null) return true;
    final ok = hashPin(c.salt, pin) == c.hash;
    await _save(c.copyWith(failed: ok ? 0 : c.failed + 1));
    return ok;
  }
}

final lockConfigProvider = NotifierProvider<LockNotifier, LockConfig?>(LockNotifier.new);

/// The lock only applies to the member who set it.
final appLockEnabledProvider = Provider<bool>((ref) {
  final me = ref.watch(meProvider);
  final c = ref.watch(lockConfigProvider);
  return me != null && c != null && c.owner == lockOwner(ref.watch(baseUrlProvider), me);
});

Future<bool> biometricsAvailable() async {
  try {
    final auth = LocalAuthentication();
    return await auth.canCheckBiometrics && (await auth.getAvailableBiometrics()).isNotEmpty;
  } catch (_) {
    return false;
  }
}

Future<bool> biometricUnlock() async {
  try {
    return await LocalAuthentication().authenticate(localizedReason: 'Unlock Kinkit', biometricOnly: true);
  } catch (_) {
    return false;
  }
}

/// Covers the whole app (above the navigator, so dialogs and sheets too) on
/// start and after [lockAfter] in the background.
class AppLockGate extends ConsumerStatefulWidget {
  final Widget child;
  final DateTime Function() clock;
  const AppLockGate({super.key, required this.child, this.clock = DateTime.now});

  @override
  ConsumerState<AppLockGate> createState() => _AppLockGateState();
}

class _AppLockGateState extends ConsumerState<AppLockGate> with WidgetsBindingObserver {
  // Locked until unlocked or signed in by hand, so a restored session never shows first.
  bool _locked = true;
  DateTime? _leftAt;

  @override
  void initState() {
    super.initState();
    WidgetsBinding.instance.addObserver(this);
  }

  @override
  void dispose() {
    WidgetsBinding.instance.removeObserver(this);
    super.dispose();
  }

  @override
  void didChangeAppLifecycleState(AppLifecycleState state) {
    if (state == AppLifecycleState.paused || state == AppLifecycleState.hidden) {
      _leftAt ??= widget.clock();
    } else if (state == AppLifecycleState.resumed) {
      final left = _leftAt;
      _leftAt = null;
      if (left != null && widget.clock().difference(left) >= lockAfter && ref.read(appLockEnabledProvider)) {
        setState(() => _locked = true);
      }
    }
  }

  @override
  Widget build(BuildContext context) {
    ref.listen(authProvider, (prev, next) {
      // From the login screen (confirmed signed out) to signed in: just authenticated.
      // A retry after a startup error is still a restored session.
      if (prev is AsyncData<Me?> && prev.value == null && next.valueOrNull != null) setState(() => _locked = false);
    });
    ref.listen(lockConfigProvider, (prev, next) {
      if (prev == null && next != null) setState(() => _locked = false); // PIN just chosen
    });
    final enabled = ref.watch(appLockEnabledProvider);
    final locked = _locked && enabled;
    return Stack(
      children: [
        Offstage(offstage: locked, child: ExcludeFocus(excluding: locked, child: widget.child)),
        if (locked)
          LockScreen(
            onUnlock: () => setState(() => _locked = false),
            onSignOut: () async {
              await ref.read(authProvider.notifier).logout();
              if (mounted) setState(() => _locked = false);
            },
          ),
      ],
    );
  }
}

/// Number pad. No text field, so it needs no overlay or keyboard.
class PinPad extends StatefulWidget {
  final String title;
  final String? error;
  final Future<void> Function(String pin) onSubmit;
  final Widget? footer;
  const PinPad({super.key, required this.title, this.error, required this.onSubmit, this.footer});

  @override
  State<PinPad> createState() => _PinPadState();
}

class _PinPadState extends State<PinPad> {
  String _pin = '';
  bool _busy = false;

  Future<void> _submit() async {
    if (_busy || _pin.length < 4) return;
    final pin = _pin;
    setState(() {
      _busy = true;
      _pin = '';
    });
    await widget.onSubmit(pin);
    if (mounted) setState(() => _busy = false);
  }

  void _type(String d) {
    if (_pin.length < 6) setState(() => _pin += d);
  }

  Widget _key(Widget child, VoidCallback? onTap, String label) => SizedBox(
        width: 72,
        height: 56,
        child: Semantics(
          label: label,
          button: true,
          excludeSemantics: true,
          onTap: onTap,
          child: TextButton(onPressed: onTap, child: child),
        ),
      );

  @override
  Widget build(BuildContext context) {
    final p = context.palette;
    Widget digit(String d) => _key(Text(d, style: TextStyle(fontSize: 24, color: p.text)), () => _type(d), d);
    return Column(
      mainAxisSize: MainAxisSize.min,
      children: [
        Text(widget.title, style: TextStyle(fontSize: 18, fontWeight: FontWeight.w600, color: p.text)),
        const SizedBox(height: 12),
        Semantics(
          liveRegion: true,
          label: '${_pin.length} digits entered',
          child: SizedBox(
            height: 28,
            child: Text('•' * _pin.length, style: TextStyle(fontSize: 24, letterSpacing: 6, color: p.text)),
          ),
        ),
        SizedBox(
          height: 24,
          child: widget.error == null
              ? null
              : Semantics(liveRegion: true, child: Text(widget.error!, style: TextStyle(color: p.danger))),
        ),
        for (final row in const [
          ['1', '2', '3'],
          ['4', '5', '6'],
          ['7', '8', '9'],
        ])
          Row(mainAxisSize: MainAxisSize.min, children: [for (final d in row) digit(d)]),
        Row(mainAxisSize: MainAxisSize.min, children: [
          _key(const Icon(Icons.backspace_outlined), _pin.isEmpty ? null : () => setState(() => _pin = _pin.substring(0, _pin.length - 1)),
              'Delete digit'),
          digit('0'),
          _key(const Icon(Icons.check), _pin.length >= 4 && !_busy ? _submit : null, 'Confirm PIN'),
        ]),
        if (widget.footer != null) ...[const SizedBox(height: 16), widget.footer!],
      ],
    );
  }
}

class LockScreen extends ConsumerStatefulWidget {
  final VoidCallback onUnlock;
  final Future<void> Function() onSignOut;
  const LockScreen({super.key, required this.onUnlock, required this.onSignOut});

  @override
  ConsumerState<LockScreen> createState() => _LockScreenState();
}

class _LockScreenState extends ConsumerState<LockScreen> {
  String? _error;

  @override
  void initState() {
    super.initState();
    if (ref.read(lockConfigProvider)?.biometrics ?? false) {
      WidgetsBinding.instance.addPostFrameCallback((_) => _biometric());
    }
  }

  Future<void> _biometric() async {
    if (await biometricUnlock() && mounted) widget.onUnlock();
  }

  Future<void> _submit(String pin) async {
    final ok = await ref.read(lockConfigProvider.notifier).check(pin);
    if (!mounted) return;
    if (ok) return widget.onUnlock();
    final left = maxPinTries - (ref.read(lockConfigProvider)?.failed ?? 0);
    if (left <= 0) return widget.onSignOut();
    setState(() => _error = 'Wrong PIN. $left ${left == 1 ? 'try' : 'tries'} left.');
  }

  @override
  Widget build(BuildContext context) {
    final biometrics = ref.watch(lockConfigProvider)?.biometrics ?? false;
    return Scaffold(
      body: SafeArea(
        child: Center(
          child: SingleChildScrollView(
            child: Column(
              mainAxisSize: MainAxisSize.min,
              children: [
                const KinkitLogo(size: 48),
                const SizedBox(height: 16),
                PinPad(
                  title: 'Enter your PIN',
                  error: _error,
                  onSubmit: _submit,
                  footer: Column(
                    children: [
                      if (biometrics)
                        TextButton.icon(
                            onPressed: _biometric, icon: const Icon(Icons.fingerprint), label: const Text('Use biometrics')),
                      TextButton(onPressed: widget.onSignOut, child: const Text('Forgot PIN? Sign out')),
                    ],
                  ),
                ),
              ],
            ),
          ),
        ),
      ),
    );
  }
}

/// Settings: choose a PIN twice, then optionally allow biometrics.
class SetPinScreen extends ConsumerStatefulWidget {
  const SetPinScreen({super.key});

  @override
  ConsumerState<SetPinScreen> createState() => _SetPinScreenState();
}

class _SetPinScreenState extends ConsumerState<SetPinScreen> {
  String? _first;
  String? _error;

  Future<void> _submit(String pin) async {
    if (_first == null) {
      setState(() {
        _first = pin;
        _error = null;
      });
      return;
    }
    if (pin != _first) {
      setState(() {
        _first = null;
        _error = "The PINs didn't match. Start again.";
      });
      return;
    }
    final me = ref.read(meProvider);
    if (me == null) return;
    var bio = false;
    if (await biometricsAvailable() && mounted) {
      bio = await showDialog<bool>(
            context: context,
            builder: (ctx) => AlertDialog(
              title: const Text('Unlock with biometrics too?'),
              actions: [
                TextButton(onPressed: () => Navigator.pop(ctx, false), child: const Text('PIN only')),
                FilledButton(onPressed: () => Navigator.pop(ctx, true), child: const Text('Use biometrics')),
              ],
            ),
          ) ??
          false;
    }
    await ref.read(lockConfigProvider.notifier).enable(lockOwner(ref.read(baseUrlProvider), me), pin, biometrics: bio);
    if (mounted) Navigator.pop(context);
  }

  @override
  Widget build(BuildContext context) {
    return Scaffold(
      appBar: AppBar(title: const Text('App lock')),
      body: Center(
        child: SingleChildScrollView(
          child: PinPad(
            title: _first == null ? 'Choose a PIN (4 to 6 digits)' : 'Enter the PIN again',
            error: _error,
            onSubmit: _submit,
          ),
        ),
      ),
    );
  }
}
