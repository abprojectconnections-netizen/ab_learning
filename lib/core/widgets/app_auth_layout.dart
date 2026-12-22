// lib/core/widgets/app_auth_layout.dart
import 'package:flutter/material.dart';
import '../theme/app_colors.dart';
import '../theme/app_spacing.dart';
import '../theme/app_text_styles.dart';

/// Frame shared by sign-in, sign-up and password screens: one centered card
/// with the brand mark, a heading and the form.
class AppAuthLayout extends StatelessWidget {
  final String title;
  final String subtitle;
  final Widget child;

  const AppAuthLayout({super.key, required this.title, required this.subtitle, required this.child});

  @override
  Widget build(BuildContext context) {
    return Scaffold(
      backgroundColor: AppColors.background,
      appBar: AppBar(title: Text(title)),
      body: Center(
        child: SingleChildScrollView(
          padding: const EdgeInsets.all(AppSpacing.lg),
          child: ConstrainedBox(
            constraints: const BoxConstraints(maxWidth: 440),
            child: Card(
              margin: EdgeInsets.zero,
              child: Padding(
                padding: const EdgeInsets.all(AppSpacing.xl),
                child: Column(
                  mainAxisSize: MainAxisSize.min,
                  crossAxisAlignment: CrossAxisAlignment.stretch,
                  children: [
                    Center(
                      child: Container(
                        padding: const EdgeInsets.all(AppSpacing.md),
                        decoration: BoxDecoration(
                          gradient: AppColors.heroGradient,
                          borderRadius: BorderRadius.circular(AppSpacing.radiusCard),
                        ),
                        child: const Icon(Icons.school_rounded, color: Colors.white, size: 32),
                      ),
                    ),
                    const SizedBox(height: AppSpacing.lg),
                    Text(title, style: AppTextStyles.h2, textAlign: TextAlign.center),
                    const SizedBox(height: AppSpacing.xs),
                    Text(subtitle,
                        style: AppTextStyles.bodyMedium.copyWith(color: AppColors.gray600), textAlign: TextAlign.center),
                    const SizedBox(height: AppSpacing.xl),
                    child,
                  ],
                ),
              ),
            ),
          ),
        ),
      ),
    );
  }
}

/// Form-level error message (field errors use the field's errorText).
class AppInlineError extends StatelessWidget {
  final String message;
  const AppInlineError(this.message, {super.key});

  @override
  Widget build(BuildContext context) {
    return Container(
      margin: const EdgeInsets.only(bottom: AppSpacing.md),
      padding: const EdgeInsets.all(AppSpacing.md),
      decoration: BoxDecoration(
        color: AppColors.danger.withValues(alpha: .08),
        borderRadius: BorderRadius.circular(AppSpacing.radiusControl),
      ),
      child: Row(children: [
        const Icon(Icons.error_outline, color: AppColors.danger, size: 20),
        const SizedBox(width: AppSpacing.sm),
        Expanded(child: Text(message, style: AppTextStyles.bodyMedium.copyWith(color: AppColors.danger))),
      ]),
    );
  }
}
