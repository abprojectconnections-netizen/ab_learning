// lib/core/widgets/app_stat_card.dart
import 'package:flutter/material.dart';
import '../theme/app_colors.dart';
import '../theme/app_spacing.dart';
import '../theme/app_text_styles.dart';
import 'app_section.dart';

/// One key number. Dashboards of every role show their numbers with these.
class AppStatCard extends StatelessWidget {
  final String label;
  final String value;
  final IconData icon;
  const AppStatCard({super.key, required this.label, required this.value, required this.icon});

  @override
  Widget build(BuildContext context) {
    return Card(
      margin: EdgeInsets.zero,
      child: Padding(
        padding: const EdgeInsets.all(AppSpacing.lg),
        child: Row(children: [
          AppIconBadge(icon: icon),
          const SizedBox(width: AppSpacing.md),
          Expanded(
            child: Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
              Text(value, style: AppTextStyles.h2.copyWith(fontSize: 22)),
              Text(label, style: AppTextStyles.bodyMedium.copyWith(color: AppColors.gray600)),
            ]),
          ),
        ]),
      ),
    );
  }
}

/// Stat cards side by side on wide screens, stacked on phones.
class AppStatGrid extends StatelessWidget {
  final List<AppStatCard> cards;
  const AppStatGrid({super.key, required this.cards});

  @override
  Widget build(BuildContext context) {
    return Padding(
      padding: const EdgeInsets.only(bottom: AppSpacing.sectionGap),
      child: LayoutBuilder(builder: (context, constraints) {
        if (constraints.maxWidth < 540) {
          return Column(children: [
            for (final (i, c) in cards.indexed) ...[
              if (i > 0) const SizedBox(height: AppSpacing.md),
              c,
            ]
          ]);
        }
        return IntrinsicHeight(
          child: Row(crossAxisAlignment: CrossAxisAlignment.stretch, children: [
            for (final (i, c) in cards.indexed) ...[
              if (i > 0) const SizedBox(width: AppSpacing.md),
              Expanded(child: c),
            ]
          ]),
        );
      }),
    );
  }
}
