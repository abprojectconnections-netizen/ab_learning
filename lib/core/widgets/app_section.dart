// lib/core/widgets/app_section.dart
import 'package:flutter/material.dart';
import '../theme/app_colors.dart';
import '../theme/app_spacing.dart';
import '../theme/app_text_styles.dart';

/// A titled white panel. Every module groups its content in these.
class AppSectionCard extends StatelessWidget {
  final String? title;
  final String? subtitle;
  final Widget? trailing;
  final Widget child;
  final EdgeInsetsGeometry padding;

  const AppSectionCard({
    super.key,
    this.title,
    this.subtitle,
    this.trailing,
    required this.child,
    this.padding = const EdgeInsets.all(AppSpacing.xl),
  });

  @override
  Widget build(BuildContext context) {
    return Card(
      margin: const EdgeInsets.only(bottom: AppSpacing.lg),
      child: Padding(
        padding: padding,
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            if (title != null) ...[
              Row(children: [
                Expanded(
                  child: Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
                    Text(title!, style: AppTextStyles.h3),
                    if (subtitle != null) ...[
                      const SizedBox(height: AppSpacing.xs),
                      Text(subtitle!, style: AppTextStyles.bodyMedium.copyWith(color: AppColors.gray600)),
                    ],
                  ]),
                ),
                if (trailing != null) trailing!,
              ]),
              const SizedBox(height: AppSpacing.lg),
            ],
            child,
          ],
        ),
      ),
    );
  }
}

/// A row inside a section: tinted icon, title, detail line, optional action.
class AppListItem extends StatelessWidget {
  final IconData? icon;
  final Widget? leading;
  final String title;
  final String? subtitle;
  final Widget? trailing;
  final VoidCallback? onTap;

  /// Draws attention to the row (e.g. an unread notification).
  final bool highlighted;

  const AppListItem({
    super.key,
    this.icon,
    this.leading,
    required this.title,
    this.subtitle,
    this.trailing,
    this.onTap,
    this.highlighted = false,
  });

  @override
  Widget build(BuildContext context) {
    return Padding(
      padding: const EdgeInsets.only(bottom: AppSpacing.sm),
      child: Material(
        color: highlighted ? AppColors.primarySoft : AppColors.gray50,
        borderRadius: BorderRadius.circular(AppSpacing.radiusControl),
        child: ListTile(
          onTap: onTap,
          leading: leading ?? (icon == null ? null : AppIconBadge(icon: icon!)),
          title: Text(title, style: highlighted ? const TextStyle(fontWeight: FontWeight.w800) : null),
          subtitle: subtitle == null || subtitle!.trim().isEmpty ? null : Text(subtitle!),
          trailing: trailing,
        ),
      ),
    );
  }
}

/// Round tinted icon used by list items and stat cards.
class AppIconBadge extends StatelessWidget {
  final IconData icon;
  final double size;
  const AppIconBadge({super.key, required this.icon, this.size = 40});

  @override
  Widget build(BuildContext context) {
    return Container(
      width: size,
      height: size,
      decoration: const BoxDecoration(color: AppColors.primarySoft, shape: BoxShape.circle),
      child: Icon(icon, color: AppColors.primary, size: size * 0.5),
    );
  }
}
