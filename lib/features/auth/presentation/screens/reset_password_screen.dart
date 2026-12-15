// lib/features/auth/presentation/screens/reset_password_screen.dart
import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';
import '../../domain/auth_failure.dart';
import '../providers/auth_providers.dart';
import '../../../../core/router/route_paths.dart';
import '../../../../core/widgets/app_button.dart';
import '../../../../core/widgets/app_form_field.dart';
import '../../../../core/theme/app_spacing.dart';
import '../../../../core/theme/app_text_styles.dart';

/// Opened from the password-reset email: /#/reset-password?token=...
class ResetPasswordScreen extends ConsumerStatefulWidget {
  const ResetPasswordScreen({super.key, required this.token});

  final String token;

  @override
  ConsumerState<ResetPasswordScreen> createState() =>
      _ResetPasswordScreenState();
}

class _ResetPasswordScreenState extends ConsumerState<ResetPasswordScreen> {
  static const _minLength = 8;

  final _passwordCtrl = TextEditingController();
  final _confirmCtrl = TextEditingController();
  bool _loading = false;
  bool _done = false;
  String? _passwordError;
  String? _confirmError;
  String? _error;

  @override
  void dispose() {
    _passwordCtrl.dispose();
    _confirmCtrl.dispose();
    super.dispose();
  }

  Future<void> _submit() async {
    final password = _passwordCtrl.text;
    setState(() {
      _error = null;
      _passwordError = password.length < _minLength
          ? 'รหัสผ่านต้องมีอย่างน้อย $_minLength ตัวอักษร'
          : null;
      _confirmError =
          _confirmCtrl.text != password ? 'รหัสผ่านทั้งสองช่องไม่ตรงกัน' : null;
    });
    if (_passwordError != null || _confirmError != null) return;

    setState(() => _loading = true);
    try {
      await ref
          .read(authRepositoryProvider)
          .confirmPasswordReset(token: widget.token, newPassword: password);
      if (mounted) setState(() => _done = true);
    } on AuthFailure catch (e) {
      if (mounted) setState(() => _error = e.message);
    } catch (_) {
      if (mounted) {
        setState(
            () => _error = 'ตั้งรหัสผ่านใหม่ไม่สำเร็จ กรุณาลองใหม่อีกครั้ง');
      }
    } finally {
      if (mounted) setState(() => _loading = false);
    }
  }

  @override
  Widget build(BuildContext context) {
    return Scaffold(
      appBar: AppBar(title: const Text('ตั้งรหัสผ่านใหม่')),
      body: Center(
        child: SizedBox(
          width: 400,
          child: Padding(
            padding: const EdgeInsets.all(AppSpacing.xl),
            child: widget.token.trim().isEmpty
                ? _message(
                    'ลิงก์นี้ไม่สมบูรณ์ กรุณาเปิดลิงก์จากอีเมลอีกครั้ง หรือขอลิงก์ใหม่',
                    buttonLabel: 'ขอลิงก์รีเซ็ตรหัสผ่านใหม่',
                    route: RoutePaths.forgotPassword,
                  )
                : _done
                    ? _message(
                        'ตั้งรหัสผ่านใหม่เรียบร้อยแล้ว ระบบได้ออกจากระบบทุกอุปกรณ์ กรุณาเข้าสู่ระบบด้วยรหัสผ่านใหม่',
                        buttonLabel: 'ไปหน้าเข้าสู่ระบบ',
                        route: RoutePaths.login,
                      )
                    : _form(),
          ),
        ),
      ),
    );
  }

  Widget _form() {
    return Column(
      mainAxisSize: MainAxisSize.min,
      children: [
        AppFormField(
          label: 'รหัสผ่านใหม่',
          controller: _passwordCtrl,
          type: AppFormFieldType.password,
          errorText: _passwordError,
        ),
        const SizedBox(height: AppSpacing.md),
        AppFormField(
          label: 'ยืนยันรหัสผ่านใหม่',
          controller: _confirmCtrl,
          type: AppFormFieldType.password,
          errorText: _confirmError,
        ),
        const SizedBox(height: AppSpacing.lg),
        if (_error != null)
          Padding(
            padding: const EdgeInsets.only(bottom: AppSpacing.sm),
            child: Text(_error!, style: const TextStyle(color: Colors.red)),
          ),
        AppButton(
          label: 'บันทึกรหัสผ่านใหม่',
          isLoading: _loading,
          fullWidth: true,
          onPressed: _loading ? null : _submit,
        ),
        if (_error != null)
          AppButton(
            label: 'ขอลิงก์รีเซ็ตรหัสผ่านใหม่',
            variant: AppButtonVariant.ghost,
            onPressed: () => context.go(RoutePaths.forgotPassword),
          ),
      ],
    );
  }

  Widget _message(String text,
      {required String buttonLabel, required String route}) {
    return Column(
      mainAxisSize: MainAxisSize.min,
      children: [
        Text(text,
            style: AppTextStyles.bodyMedium, textAlign: TextAlign.center),
        const SizedBox(height: AppSpacing.lg),
        AppButton(
          label: buttonLabel,
          fullWidth: true,
          onPressed: () => context.go(route),
        ),
      ],
    );
  }
}
