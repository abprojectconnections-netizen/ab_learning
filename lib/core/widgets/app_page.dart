// lib/core/widgets/app_page.dart
import 'package:flutter/material.dart';
import '../theme/app_colors.dart';
import '../theme/app_spacing.dart';

/// The page frame every screen uses: the same app bar, background, content
/// width and padding, so screens line up whichever module they belong to.
///
/// Give [children] for a scrolling list of sections, or [body] when the
/// screen manages its own scrolling (lists, async states).
class AppPage extends StatelessWidget {
  final String title;
  final List<Widget>? actions;
  final List<Widget>? children;
  final Widget? body;
  final Widget? floatingActionButton;
  final Widget? bottom;
  final double maxWidth;
  final bool padBody;

  const AppPage({
    super.key,
    required this.title,
    this.actions,
    this.children,
    this.body,
    this.floatingActionButton,
    this.bottom,
    this.maxWidth = AppSpacing.pageMaxWidth,
    this.padBody = true,
  }) : assert((children == null) != (body == null), 'give children or body');

  /// Horizontal and vertical page padding for the current width.
  static EdgeInsets padding(BuildContext context) {
    final wide = MediaQuery.sizeOf(context).width >= 600;
    final p = wide ? AppSpacing.pagePaddingWide : AppSpacing.pagePaddingMobile;
    // Extra room at the bottom so a floating button never covers the last item.
    return EdgeInsets.fromLTRB(p, p, p, p + AppSpacing.xxxl);
  }

  @override
  Widget build(BuildContext context) {
    final content = children != null
        ? ListView(padding: padding(context), children: children!)
        : padBody
            ? Padding(padding: padding(context).copyWith(bottom: 0), child: body)
            : body!;
    return Scaffold(
      backgroundColor: AppColors.background,
      appBar: AppBar(title: Text(title), actions: actions),
      floatingActionButton: floatingActionButton,
      bottomNavigationBar: bottom,
      body: Align(
        alignment: Alignment.topCenter,
        child: ConstrainedBox(
          constraints: BoxConstraints(maxWidth: maxWidth),
          child: content,
        ),
      ),
    );
  }
}
