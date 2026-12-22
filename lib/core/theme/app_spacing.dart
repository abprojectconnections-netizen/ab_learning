// lib/core/theme/app_spacing.dart

/// Design Tokens — Spacing Scale (4/8/12/16/24/32/48px ตาม Phase 2)
class AppSpacing {
  AppSpacing._();

  static const double xs = 4;
  static const double sm = 8;
  static const double md = 12;
  static const double lg = 16;
  static const double xl = 24;
  static const double xxl = 32;
  static const double xxxl = 48;

  // Radius: controls (buttons, inputs, menus) < cards < banners.
  static const double radiusControl = 10;
  static const double radiusCard = 16;
  static const double radiusHero = 20;
  static const double radiusPill = 999;

  // Page layout shared by every screen (see AppPage).
  static const double pageMaxWidth = 1180;
  static const double pagePaddingMobile = 16;
  static const double pagePaddingWide = 28;
  static const double sectionGap = 24;
}