// lib/features/profile/presentation/screens/profile_view_screen.dart
import 'package:flutter/material.dart';
import '../../../../core/widgets/app_page.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';
import '../../../auth/presentation/providers/auth_providers.dart';
import '../../../../core/router/role_guard.dart';
import '../../../../core/router/route_paths.dart';
import '../../../../core/widgets/app_button.dart';
import '../../../../core/widgets/app_section.dart';
import '../../../../core/theme/app_colors.dart';
import '../../../../core/theme/app_spacing.dart';
import '../../../../core/theme/app_text_styles.dart';
import '../widgets/instructor_application_card.dart';

class ProfileViewScreen extends ConsumerWidget {
  const ProfileViewScreen({super.key});

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final auth = ref.watch(authStateProvider);
    final name = (auth.displayName ?? '').trim();
    return AppPage(
      title: 'โปรไฟล์',
      maxWidth: 760,
      children: [
        AppSectionCard(
          child: Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
          Row(children: [
            CircleAvatar(
              radius: 36,
              backgroundColor: AppColors.primarySoft,
              child: Text(
                (name.isNotEmpty ? name : (auth.email ?? '?')).characters.first.toUpperCase(),
                style: AppTextStyles.h2.copyWith(color: AppColors.primary),
              ),
            ),
            const SizedBox(width: AppSpacing.lg),
            Expanded(
              child: Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
                Text(name.isNotEmpty ? name : 'ยังไม่ได้ตั้งชื่อ', style: AppTextStyles.h3),
                if ((auth.email ?? '').isNotEmpty) Text(auth.email!, style: AppTextStyles.bodyMedium),
                const SizedBox(height: AppSpacing.sm),
                Chip(
                  avatar: const Icon(Icons.verified_user_outlined, size: 16, color: AppColors.primary),
                  label: Text(roleLabelTh(auth.role)),
                ),
              ]),
            ),
          ]),
          const SizedBox(height: AppSpacing.lg),
          AppButton(
            label: 'แก้ไขโปรไฟล์',
            icon: Icons.edit_outlined,
            variant: AppButtonVariant.secondary,
            onPressed: () => context.push(RoutePaths.profileEdit),
          ),
          ]),
        ),
        if (auth.role == UserRole.learner) ...[
          AppSectionCard(
            title: 'ทางลัด',
            child: Column(children: [
              AppListItem(
                icon: Icons.work_outline,
                title: 'ตำแหน่งงานที่เปิดรับ',
                trailing: const Icon(Icons.chevron_right),
                onTap: () => context.push(RoutePaths.jobs),
              ),
              AppListItem(
                icon: Icons.route_outlined,
                title: 'แผนการเรียนขององค์กร',
                trailing: const Icon(Icons.chevron_right),
                onTap: () => context.push(RoutePaths.myLearningPaths),
              ),
            ]),
          ),
          InstructorApplicationCard(displayName: auth.displayName ?? ''),
        ],
      ],
    );
  }
}
