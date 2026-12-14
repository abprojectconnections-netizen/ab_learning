// lib/features/auth/presentation/screens/forgot_password_screen.dart
import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import '../providers/auth_providers.dart';
import '../../../../core/widgets/app_button.dart';
import '../../../../core/widgets/app_form_field.dart';
import '../../../../core/theme/app_spacing.dart';
import '../../../../core/theme/app_text_styles.dart';

class ForgotPasswordScreen extends ConsumerStatefulWidget {
  const ForgotPasswordScreen({super.key});
  @override
  ConsumerState<ForgotPasswordScreen> createState() => _ForgotPasswordScreenState();
}

class _ForgotPasswordScreenState extends ConsumerState<ForgotPasswordScreen> {
  final _emailCtrl = TextEditingController();
  bool _sent = false;
  bool _loading = false;

  String? _error;

  Future<void> _submit() async {
    final email = _emailCtrl.text.trim();
    if (!email.contains('@')) {
      setState(() => _error = 'กรุณากรอกอีเมลให้ถูกต้อง');
      return;
    }
    setState(() { _loading = true; _error = null; });
    try {
      await ref.read(authRepositoryProvider).sendPasswordReset(email);
      if (mounted) setState(() => _sent = true);
    } catch (_) {
      if (mounted) setState(() => _error = 'ส่งลิงก์ไม่สำเร็จ กรุณาลองใหม่อีกครั้ง');
    } finally {
      if (mounted) setState(() => _loading = false);
    }
  }

  @override
  Widget build(BuildContext context) {
    return Scaffold(
      appBar: AppBar(title: const Text('ลืมรหัสผ่าน')),
      body: Center(
        child: SizedBox(
          width: 400,
          child: Padding(
            padding: const EdgeInsets.all(AppSpacing.xl),
            child: _sent
                ? Text('ถ้ามีบัญชีที่ใช้อีเมล ${_emailCtrl.text.trim()} เราได้ส่งลิงก์ตั้งรหัสผ่านใหม่ไปแล้ว ลิงก์ใช้ได้ 1 ชั่วโมง กรุณาตรวจสอบกล่องจดหมาย (รวมถึงโฟลเดอร์สแปม)', style: AppTextStyles.bodyMedium)
                : Column(
                    mainAxisSize: MainAxisSize.min,
                    children: [
                      AppFormField(label: 'อีเมลที่ใช้สมัคร', controller: _emailCtrl, type: AppFormFieldType.email, errorText: _error),
                      const SizedBox(height: AppSpacing.lg),
                      AppButton(
                        label: 'ส่งลิงก์รีเซ็ตรหัสผ่าน',
                        isLoading: _loading,
                        fullWidth: true,
                        onPressed: _loading ? null : _submit,
                      ),
                    ],
                  ),
          ),
        ),
      ),
    );
  }
}