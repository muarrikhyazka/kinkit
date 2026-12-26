/// Build-time configuration.
///
/// The default server can be baked in at build time:
///   flutter run --dart-define=KINKIT_BASE_URL=https://kinkit.example.com
/// Users can always override it on the login screen (persisted).
class AppConfig {
  AppConfig._();

  static const String defaultBaseUrl = String.fromEnvironment(
    'KINKIT_BASE_URL',
    defaultValue: 'http://10.0.2.2:5000', // Android emulator -> host machine
  );

  /// Value stored in Spending.source for rows created from this app.
  static const String spendingSource = 'mobile';

  /// Spending.source for expenses saved from a reviewed payment notification.
  static const String notificationSource = 'notification';

  static const insecureMessage =
      'Use https:// for this server. Plain http would send your password unencrypted, '
      'so it is only allowed on a home network.';

  /// True for http:// to anything that is not on the local network or a VPN.
  /// Dart sockets ignore Android's cleartext policy, so the app checks itself.
  static bool isInsecureRemote(String url) {
    final u = Uri.tryParse(url);
    if (u == null || u.scheme != 'http') return false;
    final h = u.host.toLowerCase();
    if (h == 'localhost' || h == '::1' || (!h.contains('.') && !h.contains(':'))) return false;
    if (h.contains(':')) return !(h.startsWith('fd') || h.startsWith('fe80'));
    if (RegExp(r'\.(local|lan|home|internal)$').hasMatch(h)) return false;
    return !RegExp(r'^(10\.|127\.|192\.168\.|169\.254\.|172\.(1[6-9]|2\d|3[01])\.|100\.(6[4-9]|[7-9]\d|1[01]\d|12[0-7])\.)\d{1,3}(\.\d{1,3})*$')
        .hasMatch(h);
  }

  /// Normalises what a user typed into a usable origin:
  /// trims, adds https:// when no scheme, strips trailing slashes and a
  /// trailing "/api" (the client appends /api itself).
  static String normalizeBaseUrl(String input) {
    var s = input.trim();
    if (s.isEmpty) return defaultBaseUrl;
    if (!s.contains('://')) s = 'https://$s';
    while (s.endsWith('/')) {
      s = s.substring(0, s.length - 1);
    }
    if (s.endsWith('/api')) s = s.substring(0, s.length - 4);
    return s;
  }
}
