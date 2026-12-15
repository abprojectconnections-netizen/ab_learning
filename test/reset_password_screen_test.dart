import 'package:ab_learning/features/auth/data/auth_repository.dart';
import 'package:ab_learning/features/auth/domain/auth_failure.dart';
import 'package:ab_learning/features/auth/domain/user_model.dart';
import 'package:ab_learning/features/auth/presentation/providers/auth_providers.dart';
import 'package:ab_learning/features/auth/presentation/screens/reset_password_screen.dart';
import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';

class _FakeAuth implements AuthRepository {
  _FakeAuth({this.failure});

  final AuthFailure? failure;
  final calls = <(String, String)>[];

  @override
  Future<void> confirmPasswordReset(
      {required String token, required String newPassword}) async {
    calls.add((token, newPassword));
    if (failure != null) throw failure!;
  }

  @override
  Stream<AppUser?> authStateChanges() => const Stream.empty();
  @override
  Future<AppUser> signIn({required String email, required String password}) =>
      throw UnimplementedError();
  @override
  Future<AppUser> register(
          {required String email,
          required String password,
          String? firstName,
          String? lastName}) =>
      throw UnimplementedError();
  @override
  Future<void> signOut() async {}
  @override
  Future<void> sendPasswordReset(String email) async {}
}

Future<void> _pump(WidgetTester tester, _FakeAuth auth, String token) async {
  await tester.pumpWidget(ProviderScope(
    overrides: [authRepositoryProvider.overrideWith((ref) => auth)],
    child: MaterialApp(home: ResetPasswordScreen(token: token)),
  ));
}

Future<void> _fill(WidgetTester tester, String a, String b) async {
  final fields = find.byType(TextField);
  await tester.enterText(fields.at(0), a);
  await tester.enterText(fields.at(1), b);
  await tester.tap(find.text('บันทึกรหัสผ่านใหม่'));
  await tester.pumpAndSettle();
}

void main() {
  testWidgets('sets a new password from the link token', (tester) async {
    final auth = _FakeAuth();
    await _pump(tester, auth, 'tok-1');

    await _fill(tester, 'NewPass123!', 'NewPass123!');

    expect(auth.calls, [('tok-1', 'NewPass123!')]);
    expect(find.textContaining('ตั้งรหัสผ่านใหม่เรียบร้อยแล้ว'), findsOneWidget);
    expect(find.text('ไปหน้าเข้าสู่ระบบ'), findsOneWidget);
  });

  testWidgets('checks length and confirmation before calling the API',
      (tester) async {
    final auth = _FakeAuth();
    await _pump(tester, auth, 'tok-1');

    await _fill(tester, 'short', 'short');
    expect(find.textContaining('อย่างน้อย 8 ตัวอักษร'), findsOneWidget);

    await _fill(tester, 'NewPass123!', 'Different1!');
    expect(find.text('รหัสผ่านทั้งสองช่องไม่ตรงกัน'), findsOneWidget);
    expect(auth.calls, isEmpty);
  });

  testWidgets('an expired link shows the error and a way to ask again',
      (tester) async {
    final auth = _FakeAuth(
        failure: const AuthFailure('ลิงก์หมดอายุ', code: 'invalid-reset-token'));
    await _pump(tester, auth, 'old');

    await _fill(tester, 'NewPass123!', 'NewPass123!');

    expect(find.text('ลิงก์หมดอายุ'), findsOneWidget);
    expect(find.text('ขอลิงก์รีเซ็ตรหัสผ่านใหม่'), findsOneWidget);
  });

  testWidgets('a link without a token asks for a new link', (tester) async {
    await _pump(tester, _FakeAuth(), '');
    expect(find.byType(TextField), findsNothing);
    expect(find.text('ขอลิงก์รีเซ็ตรหัสผ่านใหม่'), findsOneWidget);
  });
}
