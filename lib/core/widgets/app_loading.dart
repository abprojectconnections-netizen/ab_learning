// lib/core/widgets/app_loading.dart
import 'package:flutter/material.dart';
import '../theme/app_spacing.dart';

/// The loading indicator every screen and section shows while data loads.
class AppLoading extends StatelessWidget {
  final String? semanticsLabel;
  const AppLoading({super.key, this.semanticsLabel = 'กำลังโหลด'});

  @override
  Widget build(BuildContext context) {
    return Center(
      child: Padding(
        padding: const EdgeInsets.all(AppSpacing.xl),
        child: CircularProgressIndicator(semanticsLabel: semanticsLabel),
      ),
    );
  }
}
