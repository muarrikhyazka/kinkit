import 'package:flutter/foundation.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:google_sign_in/google_sign_in.dart';

import '../state/providers.dart';

/// The server's Google client ID, or null when Google sign-in should be hidden.
/// Android only: iOS needs a build-time URL scheme for one specific client ID.
final googleClientIdProvider = FutureProvider.autoDispose<String?>((ref) async {
  if (kIsWeb || defaultTargetPlatform != TargetPlatform.android) return null;
  try {
    return await ref.watch(apiProvider).googleClientId();
  } catch (_) {
    return null;
  }
});

/// A fresh ID token for [clientId], or null if the person cancelled.
Future<String?> googleIdToken(String clientId) async {
  final google = GoogleSignIn(serverClientId: clientId, scopes: const ['email']);
  try {
    await google.signOut(); // always offer the account chooser
    final account = await google.signIn();
    if (account == null) return null;
    final token = (await account.authentication).idToken;
    if (token == null) throw const GoogleAuthException();
    return token;
  } on GoogleAuthException {
    rethrow;
  } catch (_) {
    throw const GoogleAuthException();
  }
}

class GoogleAuthException implements Exception {
  const GoogleAuthException();
  @override
  String toString() => 'Google sign-in failed. The server owner has to register this app '
      '(package name and signing fingerprint) with Google. Use your email and password instead.';
}
