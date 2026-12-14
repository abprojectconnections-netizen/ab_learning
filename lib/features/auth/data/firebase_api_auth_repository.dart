// lib/features/auth/data/firebase_api_auth_repository.dart
//
// Sign in with Firebase Authentication, then exchange the Firebase ID token
// for a Go + MySQL API session (POST /api/v1/auth/firebase). Every other
// request uses the API session; roles come from MySQL, not Firebase claims.
// Selected with --dart-define=API_BASE_URL=... --dart-define=AUTH_PROVIDER=firebase.
import 'dart:async';

import 'package:firebase_auth/firebase_auth.dart' as fb;

import '../../../core/network/api_exception.dart';
import '../domain/auth_failure.dart';
import '../domain/user_model.dart';
import 'auth_repository.dart';
import 'rest_auth_repository.dart';

/// The Firebase Authentication operations this flow needs. Kept small so the
/// repository can be tested without a Firebase app.
abstract class FirebaseCredentials {
  /// Signs in and returns a fresh ID token.
  Future<String> signIn(String email, String password);

  /// Creates the Firebase user and returns a fresh ID token.
  Future<String> register(String email, String password, String? displayName);

  /// Sends a verification email to the signed-in Firebase user, if any.
  Future<void> sendEmailVerification();

  Future<void> sendPasswordReset(String email);

  Future<void> signOut();
}

class FirebaseApiAuthRepository implements AuthRepository {
  FirebaseApiAuthRepository(this._firebase, this._api);

  final FirebaseCredentials _firebase;
  final RestAuthRepository _api;

  /// The API session is the source of truth for who is signed in.
  @override
  Stream<AppUser?> authStateChanges() => _api.authStateChanges();

  @override
  Future<AppUser> signIn(
      {required String email, required String password}) async {
    final idToken = await _firebase.signIn(email.trim(), password);
    return _exchange(idToken);
  }

  @override
  Future<AppUser> register({
    required String email,
    required String password,
    String? firstName,
    String? lastName,
  }) async {
    final name = '${firstName ?? ''} ${lastName ?? ''}'.trim();
    final idToken = await _firebase.register(
        email.trim(), password, name.isEmpty ? null : name);
    // New Firebase users are asked to verify their email; the API account is
    // created right away as a learner.
    unawaited(_firebase.sendEmailVerification().catchError((Object _) {}));
    return _exchange(idToken, firstName: firstName, lastName: lastName);
  }

  @override
  Future<void> signOut() async {
    await _api.signOut();
    await _firebase.signOut();
  }

  @override
  Future<void> sendPasswordReset(String email) =>
      _firebase.sendPasswordReset(email.trim());

  /// Passwords live in Firebase here: its own reset email links to a
  /// Firebase-hosted page, so the app's reset screen is not used.
  @override
  Future<void> confirmPasswordReset({
    required String token,
    required String newPassword,
  }) async {
    throw const AuthFailure(
        'บัญชีนี้รีเซ็ตรหัสผ่านผ่านลิงก์ในอีเมลจาก Firebase กรุณาใช้ลิงก์นั้น',
        code: 'reset-via-firebase');
  }

  Future<AppUser> _exchange(
    String idToken, {
    String? firstName,
    String? lastName,
  }) async {
    try {
      return await _api.signInWithFirebaseToken(idToken,
          firstName: firstName, lastName: lastName);
    } on ApiException catch (e) {
      final failure = apiFailureFor(e);
      if (failure.code == 'email-not-verified') {
        await _firebase.sendEmailVerification().catchError((Object _) {});
      }
      await _firebase.signOut();
      throw failure;
    } catch (_) {
      await _firebase.signOut();
      throw const AuthFailure(
          'เชื่อมต่อเซิร์ฟเวอร์ไม่ได้ กรุณาตรวจสอบว่า API ทำงานอยู่',
          code: 'api-unreachable');
    }
  }

  /// Maps an API error from POST /api/v1/auth/firebase to a user message.
  static AuthFailure apiFailureFor(ApiException e) {
    final message = e.message.toLowerCase();
    return switch (e.statusCode) {
      403 when message.contains('not verified') => const AuthFailure(
          'บัญชีนี้มีอยู่ในระบบแล้ว กรุณายืนยันอีเมลก่อน '
          '(ส่งลิงก์ยืนยันไปที่อีเมลแล้ว) จากนั้นเข้าสู่ระบบอีกครั้ง',
          code: 'email-not-verified'),
      403 => const AuthFailure('บัญชีนี้ถูกระงับการใช้งาน',
          code: 'account-inactive'),
      409 => const AuthFailure(
          'อีเมลนี้ผูกกับบัญชี Firebase อื่นอยู่แล้ว กรุณาติดต่อผู้ดูแลระบบ',
          code: 'link-conflict'),
      401 => const AuthFailure('ยืนยันตัวตนกับ Firebase ไม่สำเร็จ กรุณาลองใหม่',
          code: 'invalid-firebase-token'),
      422 => const AuthFailure('บัญชี Firebase นี้ไม่มีอีเมล',
          code: 'no-email'),
      503 => const AuthFailure(
          'API ยังไม่ได้เปิดการเข้าสู่ระบบด้วย Firebase (ตั้งค่า FIREBASE_PROJECT_ID)',
          code: 'firebase-disabled'),
      _ => AuthFailure('เข้าสู่ระบบไม่สำเร็จ (HTTP ${e.statusCode})',
          code: 'api-error'),
    };
  }
}

/// [FirebaseCredentials] backed by the real Firebase Authentication SDK.
class FirebaseAuthCredentials implements FirebaseCredentials {
  FirebaseAuthCredentials(this._auth);

  final fb.FirebaseAuth _auth;

  @override
  Future<String> signIn(String email, String password) => _guard(() async {
        final cred = await _auth.signInWithEmailAndPassword(
            email: email, password: password);
        return _idToken(cred.user);
      });

  @override
  Future<String> register(
          String email, String password, String? displayName) =>
      _guard(() async {
        final cred = await _auth.createUserWithEmailAndPassword(
            email: email, password: password);
        if (displayName != null) {
          await cred.user?.updateDisplayName(displayName);
        }
        return _idToken(cred.user);
      });

  @override
  Future<void> sendEmailVerification() async {
    final user = _auth.currentUser;
    if (user != null && !user.emailVerified) {
      await user.sendEmailVerification();
    }
  }

  @override
  Future<void> sendPasswordReset(String email) =>
      _guard(() => _auth.sendPasswordResetEmail(email: email));

  @override
  Future<void> signOut() => _auth.signOut();

  static Future<String> _idToken(fb.User? user) async {
    final token = await user?.getIdToken(true);
    if (token == null || token.isEmpty) {
      throw const AuthFailure('ไม่ได้รับโทเค็นจาก Firebase กรุณาลองใหม่',
          code: 'no-id-token');
    }
    return token;
  }

  static Future<T> _guard<T>(Future<T> Function() run) async {
    try {
      return await run();
    } on fb.FirebaseAuthException catch (e) {
      throw firebaseFailureFor(e.code);
    }
  }

  /// Maps a Firebase Auth error code to a user message.
  static AuthFailure firebaseFailureFor(String code) => AuthFailure(
        switch (code) {
          'invalid-credential' ||
          'invalid-login-credentials' ||
          'wrong-password' ||
          'user-not-found' =>
            'อีเมลหรือรหัสผ่านไม่ถูกต้อง',
          'invalid-email' => 'รูปแบบอีเมลไม่ถูกต้อง',
          'user-disabled' => 'บัญชี Firebase นี้ถูกปิดใช้งาน',
          'email-already-in-use' => 'อีเมลนี้ถูกใช้สมัครแล้ว',
          'weak-password' => 'รหัสผ่านสั้นหรือง่ายเกินไป',
          'too-many-requests' => 'ลองหลายครั้งเกินไป กรุณารอสักครู่',
          'network-request-failed' => 'เชื่อมต่อ Firebase ไม่ได้',
          'operation-not-allowed' =>
            'ยังไม่ได้เปิดการเข้าสู่ระบบด้วยอีเมล/รหัสผ่านใน Firebase Console',
          _ => 'เข้าสู่ระบบไม่สำเร็จ ($code)',
        },
        code: code,
      );
}
