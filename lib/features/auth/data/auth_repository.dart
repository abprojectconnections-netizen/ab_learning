// lib/features/auth/data/auth_repository.dart
import '../domain/user_model.dart';

abstract class AuthRepository {
  Stream<AppUser?> authStateChanges();
  Future<AppUser> signIn({required String email, required String password});
  Future<AppUser> register({
    required String email,
    required String password,
    String? firstName,
    String? lastName,
  });
  Future<void> signOut();
  Future<void> sendPasswordReset(String email);

  /// Sets a new password with the token from a password-reset email.
  /// Throws [AuthFailure] when the link is invalid/expired or the password
  /// is too weak.
  Future<void> confirmPasswordReset({
    required String token,
    required String newPassword,
  });
}