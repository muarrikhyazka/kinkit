import 'package:flutter/material.dart';
import 'package:flutter/services.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../api/models.dart';
import '../notify/reminder_notifications.dart';
import '../security/app_lock.dart';
import '../security/google_auth.dart';
import '../state/data_providers.dart';
import '../state/providers.dart';
import '../theme.dart';
import '../widgets/async_view.dart';

/// Settings sections for this phone (notifications, app lock) and the sign-in
/// security of the account (two-step, sign out everywhere, admin, deletion).

class PhoneSection extends ConsumerWidget {
  const PhoneSection({super.key});

  Future<void> _toggleNotify(BuildContext context, WidgetRef ref, bool on) async {
    final ok = await ref.read(notifyEnabledProvider.notifier).set(on);
    if (!ok && context.mounted) {
      showSnack(context, 'Notifications are blocked. Allow them for Kinkit in the phone settings.', error: true);
    }
  }

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final notify = ref.watch(notifyEnabledProvider);
    final locked = ref.watch(appLockEnabledProvider);
    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        const SectionTitle('This phone'),
        Card(
          child: Column(
            children: [
              if (notificationsSupported)
                SwitchListTile(
                  secondary: const Icon(Icons.notifications_outlined),
                  title: const Text('Reminder notifications'),
                  subtitle: const Text('Reminders and due bills. Open Kinkit now and then to pick up changes.'),
                  value: notify,
                  onChanged: (v) => _toggleNotify(context, ref, v),
                ),
              SwitchListTile(
                secondary: const Icon(Icons.lock_person_outlined),
                title: const Text('App lock'),
                subtitle: const Text('Ask for a PIN or biometrics when opening Kinkit'),
                value: locked,
                onChanged: (v) => v
                    ? Navigator.of(context).push(MaterialPageRoute<void>(builder: (_) => const SetPinScreen()))
                    : ref.read(lockConfigProvider.notifier).disable(),
              ),
            ],
          ),
        ),
      ],
    );
  }
}

/// Proves it is still you: {password} or {credential}; null when cancelled.
Future<Map<String, String>?> askReauth(BuildContext context, WidgetRef ref,
    {required String title, String? message, required String confirm, bool danger = false}) async {
  final hasPassword = ref.read(meProvider)?.hasPassword ?? true;
  if (hasPassword) {
    final password = await showDialog<String>(
      context: context,
      builder: (_) => _TextPrompt(
          title: title, message: message, label: 'Your password', confirm: confirm, obscure: true, danger: danger),
    );
    return password == null ? null : {'password': password};
  }
  // Google-only login: a fresh Google token is the proof.
  final clientId = await ref.read(googleClientIdProvider.future);
  if (!context.mounted) return null;
  if (clientId == null) {
    showSnack(context, 'This login uses Google. Do this on the web, or set a password with "Forgot password" first.',
        error: true);
    return null;
  }
  if (!await confirmDialog(context, title: title, message: message ?? '', confirm: confirm)) return null;
  try {
    final credential = await googleIdToken(clientId);
    return credential == null ? null : {'credential': credential};
  } catch (e) {
    if (context.mounted) showSnack(context, '$e', error: true);
    return null;
  }
}

class _TextPrompt extends StatefulWidget {
  final String title;
  final String? message;
  final String label;
  final String confirm;
  final bool obscure;
  final bool danger;
  const _TextPrompt(
      {required this.title,
      this.message,
      required this.label,
      required this.confirm,
      this.obscure = false,
      this.danger = false});

  @override
  State<_TextPrompt> createState() => _TextPromptState();
}

class _TextPromptState extends State<_TextPrompt> {
  final _text = TextEditingController();

  @override
  void dispose() {
    _text.dispose();
    super.dispose();
  }

  void _ok() {
    if (_text.text.isNotEmpty) Navigator.pop(context, _text.text);
  }

  @override
  Widget build(BuildContext context) {
    return AlertDialog(
      title: Text(widget.title),
      content: SingleChildScrollView(
        child: Column(
          mainAxisSize: MainAxisSize.min,
          crossAxisAlignment: CrossAxisAlignment.stretch,
          children: [
            if (widget.message != null) ...[Text(widget.message!), const SizedBox(height: 12)],
            TextField(
              controller: _text,
              autofocus: true,
              obscureText: widget.obscure,
              autocorrect: false,
              onSubmitted: (_) => _ok(),
              decoration: InputDecoration(labelText: widget.label),
            ),
          ],
        ),
      ),
      actions: [
        TextButton(onPressed: () => Navigator.pop(context), child: const Text('Cancel')),
        FilledButton(
          style: widget.danger ? FilledButton.styleFrom(backgroundColor: const Color(0xFFDC2626), foregroundColor: Colors.white) : null,
          onPressed: _ok,
          child: Text(widget.confirm),
        ),
      ],
    );
  }
}

class SecuritySection extends ConsumerStatefulWidget {
  const SecuritySection({super.key});

  @override
  ConsumerState<SecuritySection> createState() => _SecuritySectionState();
}

class _SecuritySectionState extends ConsumerState<SecuritySection> {
  bool _busy = false;

  Future<void> _run(Future<void> Function() job) async {
    if (_busy) return;
    setState(() => _busy = true);
    try {
      await job();
    } catch (e) {
      if (mounted) showSnack(context, '$e', error: true);
    } finally {
      if (mounted) setState(() => _busy = false);
    }
  }

  Future<void> _enableTwoFactor() => _run(() async {
        final auth = await askReauth(context, ref, title: 'Turn on two-step sign-in', confirm: 'Continue');
        if (auth == null) return;
        final setup = await ref.read(apiProvider).twoFactorSetup(auth);
        if (!mounted) return;
        await Navigator.of(context).push(MaterialPageRoute<void>(
            builder: (_) => TwoFactorSetupScreen(secret: setup.secret, otpauthUrl: setup.otpauthUrl)));
        await ref.read(authProvider.notifier).refresh();
      });

  Future<void> _disableTwoFactor() => _run(() async {
        final auth = await askReauth(context, ref, title: 'Turn off two-step sign-in', confirm: 'Continue');
        if (auth == null || !mounted) return;
        final code = await showDialog<String>(
          context: context,
          builder: (_) => const _TextPrompt(
              title: 'Two-step code', label: 'Code from your app, or a recovery code', confirm: 'Turn off'),
        );
        if (code == null) return;
        await ref.read(apiProvider).twoFactorDisable(auth, code.trim());
        await ref.read(authProvider.notifier).refresh();
        if (mounted) showSnack(context, 'Two-step sign-in is off');
      });

  Future<void> _signOutEverywhere() => _run(() async {
        final ok = await confirmDialog(context,
            title: 'Sign out everywhere?',
            message: 'Every other phone and browser signed in as you has to log in again. This phone stays signed in.',
            confirm: 'Sign out others');
        if (!ok) return;
        await ref.read(apiProvider).signOutEverywhere();
        if (mounted) showSnack(context, 'Signed out on your other devices');
      });

  Future<void> _transferAdmin() => _run(() async {
        final family = await ref.read(familyProvider.future);
        final others = family.members.where((m) => !m.isMe).toList();
        if (!mounted) return;
        if (others.isEmpty) {
          showSnack(context, 'Add another member first (on the web under Settings, Members).', error: true);
          return;
        }
        final target = await showDialog<FamilyMember>(
          context: context,
          builder: (ctx) => SimpleDialog(
            title: const Text('Who becomes family admin?'),
            children: [
              for (final m in others)
                SimpleDialogOption(
                    onPressed: () => Navigator.pop(ctx, m),
                    child: Padding(padding: const EdgeInsets.symmetric(vertical: 8), child: Text(m.displayName))),
            ],
          ),
        );
        if (target == null || !mounted) return;
        final auth = await askReauth(context, ref,
            title: 'Make ${target.displayName} family admin?',
            message: 'You become a parent. Only the new admin can give it back.',
            confirm: 'Transfer');
        if (auth == null) return;
        await ref.read(apiProvider).transferAdmin(target.id, auth);
        await ref.read(authProvider.notifier).refresh();
        ref.invalidate(familyProvider);
        if (mounted) showSnack(context, '${target.displayName} is now the family admin');
      });

  Future<void> _delete(bool owner) => _run(() async {
        final auth = await askReauth(context, ref,
            title: owner ? 'Delete the whole household?' : 'Delete your login?',
            message: owner
                ? 'This permanently deletes every member, all money records, reminders, chores, lists and photos. It cannot be undone.'
                : 'Your login is removed from the household. It cannot be undone.',
            confirm: 'Delete',
            danger: true);
        if (auth == null) return;
        await ref.read(authProvider.notifier).deleteAccount(auth);
      });

  @override
  Widget build(BuildContext context) {
    final me = ref.watch(meProvider);
    if (me == null) return const SizedBox.shrink();
    final p = context.palette;
    final owner = me.role == 'owner';
    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        const SectionTitle('Security'),
        Card(
          child: Column(
            children: [
              ListTile(
                leading: const Icon(Icons.security_outlined),
                title: const Text('Two-step sign-in'),
                subtitle: Text(me.totpEnabled ? 'On' : 'Off. Adds a code from an authenticator app.'),
                enabled: !_busy,
                trailing: const Icon(Icons.chevron_right),
                onTap: me.totpEnabled ? _disableTwoFactor : _enableTwoFactor,
              ),
              ListTile(
                leading: const Icon(Icons.devices_other_outlined),
                title: const Text('Sign out everywhere'),
                enabled: !_busy,
                onTap: _signOutEverywhere,
              ),
              if (owner)
                ListTile(
                  leading: const Icon(Icons.admin_panel_settings_outlined),
                  title: const Text('Transfer family admin'),
                  enabled: !_busy,
                  onTap: _transferAdmin,
                ),
              ListTile(
                leading: Icon(Icons.delete_forever_outlined, color: p.danger),
                title: Text(owner ? 'Delete household and account' : 'Delete my account',
                    style: TextStyle(color: p.danger)),
                enabled: !_busy,
                onTap: () => _delete(owner),
              ),
            ],
          ),
        ),
      ],
    );
  }
}

/// Add the key to an authenticator app, confirm one code, keep the recovery codes.
class TwoFactorSetupScreen extends ConsumerStatefulWidget {
  final String secret;
  final String otpauthUrl;
  const TwoFactorSetupScreen({super.key, required this.secret, required this.otpauthUrl});

  @override
  ConsumerState<TwoFactorSetupScreen> createState() => _TwoFactorSetupScreenState();
}

class _TwoFactorSetupScreenState extends ConsumerState<TwoFactorSetupScreen> {
  final _code = TextEditingController();
  List<String>? _recovery;
  bool _busy = false;
  String? _error;

  @override
  void dispose() {
    _code.dispose();
    super.dispose();
  }

  Future<void> _copy(String text, String what) async {
    await Clipboard.setData(ClipboardData(text: text));
    if (mounted) showSnack(context, '$what copied');
  }

  Future<void> _enable() async {
    if (_busy) return;
    setState(() {
      _busy = true;
      _error = null;
    });
    try {
      final codes = await ref.read(apiProvider).twoFactorEnable(_code.text.trim());
      if (mounted) setState(() => _recovery = codes);
    } catch (e) {
      if (mounted) setState(() => _error = '$e');
    } finally {
      if (mounted) setState(() => _busy = false);
    }
  }

  @override
  Widget build(BuildContext context) {
    final p = context.palette;
    final recovery = _recovery;
    return Scaffold(
      appBar: AppBar(title: const Text('Two-step sign-in')),
      body: ListView(
        padding: const EdgeInsets.all(20),
        children: recovery == null
            ? [
                const Text('1. In your authenticator app, add an account and enter this setup key.'),
                const SizedBox(height: 8),
                SelectableText(widget.secret, style: TextStyle(fontSize: 18, fontWeight: FontWeight.w700, color: p.text)),
                Wrap(children: [
                  TextButton.icon(
                      onPressed: () => _copy(widget.secret, 'Key'), icon: const Icon(Icons.copy), label: const Text('Copy key')),
                  TextButton.icon(
                      onPressed: () => _copy(widget.otpauthUrl, 'Setup link'),
                      icon: const Icon(Icons.link),
                      label: const Text('Copy setup link')),
                ]),
                const SizedBox(height: 16),
                const Text('2. Type the 6-digit code the app shows.'),
                const SizedBox(height: 8),
                TextField(
                  controller: _code,
                  keyboardType: TextInputType.number,
                  autofillHints: const [AutofillHints.oneTimeCode],
                  onSubmitted: (_) => _enable(),
                  decoration: InputDecoration(labelText: 'Code', errorText: _error, errorMaxLines: 3),
                ),
                const SizedBox(height: 16),
                FilledButton(onPressed: _busy ? null : _enable, child: const Text('Turn on')),
              ]
            : [
                const Text('Two-step sign-in is on. Save these recovery codes somewhere safe. Each works once if you '
                    'lose your authenticator, and they are not shown again.'),
                const SizedBox(height: 12),
                SelectableText(recovery.join('\n'),
                    style: TextStyle(fontSize: 18, height: 1.6, color: p.text, fontFamily: 'monospace')),
                TextButton.icon(
                    onPressed: () => _copy(recovery.join('\n'), 'Recovery codes'),
                    icon: const Icon(Icons.copy),
                    label: const Text('Copy codes')),
                const SizedBox(height: 12),
                FilledButton(onPressed: () => Navigator.pop(context), child: const Text('I saved them')),
              ],
      ),
    );
  }
}
