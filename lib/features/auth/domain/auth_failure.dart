// lib/features/auth/domain/auth_failure.dart

/// A sign-in or registration error whose [message] is safe to show the user.
class AuthFailure implements Exception {
  const AuthFailure(this.message, {this.code});

  /// User-facing (Thai) explanation.
  final String message;

  /// Machine-readable cause, e.g. a Firebase error code or `email-not-verified`.
  final String? code;

  @override
  String toString() => 'AuthFailure(${code ?? '-'}): $message';
}
