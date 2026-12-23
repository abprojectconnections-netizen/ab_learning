import 'package:flutter/material.dart';

import '../../../core/router/role_guard.dart';
import '../../../core/router/route_paths.dart';

/// One entry of the app's navigation.
class AppMenuItem {
  final String label;
  final IconData icon;
  final IconData activeIcon;
  final String path;

  /// Label for the phone bottom bar, where long Thai labels would wrap.
  final String? short;

  const AppMenuItem(this.label, this.icon, this.activeIcon, this.path, {this.short});

  String get barLabel => short ?? label;
}

/// The central menu: every role gets the same structure.
///
/// * [main]: the role's own modules, its home first.
/// * [account]: the same for every signed-in role (notifications, profile).
///
/// Sign-out is not a menu item; the shell shows it with the account details.
class AppMenu {
  final List<AppMenuItem> main;
  final List<AppMenuItem> account;
  const AppMenu(this.main, this.account);

  List<AppMenuItem> get all => [...main, ...account];
}

const notificationsItem = AppMenuItem('การแจ้งเตือน', Icons.notifications_outlined,
    Icons.notifications_rounded, RoutePaths.notifications, short: 'แจ้งเตือน');
const _profile = AppMenuItem('โปรไฟล์', Icons.person_outline, Icons.person_rounded, RoutePaths.profile);
const _courses = AppMenuItem(
    'คอร์สทั้งหมด', Icons.storefront_outlined, Icons.storefront_rounded, RoutePaths.home, short: 'คอร์ส');
const _search = AppMenuItem('ค้นหา', Icons.search_outlined, Icons.search_rounded, RoutePaths.search);
const _verify = AppMenuItem(
    'ตรวจใบประกาศ', Icons.verified_outlined, Icons.verified_rounded, RoutePaths.certificateVerify);

const instructorQuestionsItem = AppMenuItem('คำถามจากผู้เรียน', Icons.forum_outlined,
    Icons.forum_rounded, RoutePaths.instructorQuestions, short: 'คำถาม');

/// [courseQa] is false in the Firebase demo build, which has no Q&A backend,
/// so no menu item leads to a screen that cannot load.
AppMenu menuFor(UserRole role, {bool courseQa = true}) {
  const account = [notificationsItem, _profile];
  return switch (role) {
    UserRole.guest => const AppMenu([
        AppMenuItem('หน้าแรก', Icons.home_outlined, Icons.home_rounded, RoutePaths.home),
        _search,
        _verify,
        AppMenuItem('เข้าสู่ระบบ', Icons.login_outlined, Icons.login_rounded, RoutePaths.login),
      ], []),
    UserRole.learner => const AppMenu([
        AppMenuItem('หน้าแรก', Icons.home_outlined, Icons.home_rounded, RoutePaths.home),
        _search,
        AppMenuItem('การเรียนของฉัน', Icons.school_outlined, Icons.school_rounded, RoutePaths.progress,
            short: 'การเรียน'),
        AppMenuItem('ใบประกาศ', Icons.workspace_premium_outlined, Icons.workspace_premium,
            RoutePaths.myCertificates),
        AppMenuItem('แผนการเรียน', Icons.route_outlined, Icons.route_rounded, RoutePaths.myLearningPaths),
        AppMenuItem('ตำแหน่งงาน', Icons.work_outline, Icons.work_rounded, RoutePaths.jobs),
      ], account),
    UserRole.instructor => AppMenu([
        const AppMenuItem('แดชบอร์ด', Icons.dashboard_outlined, Icons.dashboard_rounded,
            RoutePaths.instructorDashboard),
        const AppMenuItem('สร้างคอร์ส', Icons.add_box_outlined, Icons.add_box_rounded, RoutePaths.courseCreate),
        const AppMenuItem('ยอดขาย', Icons.bar_chart_outlined, Icons.bar_chart_rounded, RoutePaths.salesDashboard),
        if (courseQa) instructorQuestionsItem,
        const AppMenuItem('รายได้', Icons.account_balance_wallet_outlined,
            Icons.account_balance_wallet_rounded, RoutePaths.revenueBalance),
        const AppMenuItem('ประวัติการถอนเงิน', Icons.history_outlined, Icons.history_rounded,
            RoutePaths.payoutHistory),
        _courses,
      ], account),
    UserRole.corporateAdmin => const AppMenu([
        AppMenuItem('องค์กร', Icons.dashboard_outlined, Icons.dashboard_rounded,
            RoutePaths.corporateDashboard),
        _courses,
      ], account),
    UserRole.corporateManager => const AppMenu([
        AppMenuItem('ทีมของฉัน', Icons.dashboard_outlined, Icons.dashboard_rounded,
            RoutePaths.corporateDashboard),
        _courses,
      ], account),
    UserRole.employer => const AppMenu([
        AppMenuItem('สรรหาบุคลากร', Icons.dashboard_outlined, Icons.dashboard_rounded,
            RoutePaths.employerDashboard, short: 'สรรหา'),
        _courses,
      ], account),
    UserRole.admin => const AppMenu([
        AppMenuItem('ผู้ดูแลระบบ', Icons.admin_panel_settings_outlined,
            Icons.admin_panel_settings_rounded, RoutePaths.adminDashboard, short: 'แดชบอร์ด'),
        _courses,
      ], account),
    UserRole.superAdmin => const AppMenu([
        AppMenuItem('ผู้ดูแลระบบสูงสุด', Icons.security_outlined, Icons.security_rounded,
            RoutePaths.superAdminDashboard, short: 'แดชบอร์ด'),
        _courses,
      ], account),
  };
}

/// Index of the item that owns [location]: the longest matching path wins,
/// and home only matches itself.
int? selectedIndex(List<AppMenuItem> items, String location) {
  int? selected;
  var best = -1;
  for (var i = 0; i < items.length; i++) {
    final path = items[i].path;
    final matches = path == RoutePaths.home
        ? location == path
        : location == path || location.startsWith('$path/');
    if (matches && path.length > best) {
      selected = i;
      best = path.length;
    }
  }
  return selected;
}
