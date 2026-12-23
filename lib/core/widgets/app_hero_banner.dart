// lib/core/widgets/app_hero_banner.dart
import 'package:flutter/material.dart';
import '../theme/app_colors.dart';
import '../theme/app_spacing.dart';
import '../theme/app_text_styles.dart';

/// The banner at the top of each role's home page.
class AppHeroBanner extends StatelessWidget {
  final String heading;
  final String description;
  final String? metricValue;
  final String? metricLabel;

  const AppHeroBanner({
    super.key,
    required this.heading,
    required this.description,
    this.metricValue,
    this.metricLabel,
  });

  @override
  Widget build(BuildContext context) {
    final showMetric = metricValue != null && MediaQuery.sizeOf(context).width > 550;
    return Container(
      margin: const EdgeInsets.only(bottom: AppSpacing.sectionGap),
      padding: const EdgeInsets.all(AppSpacing.xl),
      decoration: BoxDecoration(
        gradient: AppColors.heroGradient,
        borderRadius: BorderRadius.circular(AppSpacing.radiusHero),
      ),
      child: Row(children: [
        Expanded(
          child: Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
            Text(heading, style: AppTextStyles.h2.copyWith(color: Colors.white)),
            const SizedBox(height: AppSpacing.sm),
            Text(description, style: AppTextStyles.bodyLarge.copyWith(color: Colors.white.withValues(alpha: .85))),
          ]),
        ),
        if (showMetric) ...[
          const SizedBox(width: AppSpacing.lg),
          Container(
            padding: const EdgeInsets.all(AppSpacing.lg),
            decoration: BoxDecoration(
              color: Colors.white.withValues(alpha: .15),
              borderRadius: BorderRadius.circular(AppSpacing.radiusCard),
            ),
            child: Column(children: [
              Text(metricValue!, style: AppTextStyles.h1.copyWith(color: Colors.white, fontSize: 28)),
              if (metricLabel != null)
                Text(metricLabel!, style: AppTextStyles.bodyMedium.copyWith(color: Colors.white.withValues(alpha: .85))),
            ]),
          ),
        ],
      ]),
    );
  }
}
