import 'package:ab_learning/core/router/role_guard.dart';
import 'package:ab_learning/core/router/route_paths.dart';
import 'package:ab_learning/shared/widgets/shell/app_menu.dart';
import 'package:flutter_test/flutter_test.dart';

void main() {
  final signedIn = UserRole.values.where((r) => r != UserRole.guest);

  test('every signed-in role has the same account section and its home first', () {
    for (final role in signedIn) {
      final menu = menuFor(role);
      expect(menu.account.map((i) => i.path), [RoutePaths.notifications, RoutePaths.profile], reason: '$role');
      expect(menu.main.first.path, homePathForRole(role), reason: '$role');
      expect(menu.all.where((i) => i.label == 'ออกจากระบบ'), isEmpty, reason: 'sign-out is not a menu item');
    }
  });

  test('labels are Thai and paths are unique per role', () {
    for (final role in UserRole.values) {
      final all = menuFor(role).all;
      expect(all.map((i) => i.path).toSet().length, all.length, reason: '$role');
      for (final item in all) {
        expect(RegExp(r'[\u0E00-\u0E7F]').hasMatch(item.label), isTrue, reason: '${item.label} ($role)');
      }
      // Items that can sit in the phone bar (first three plus notifications).
      for (final item in [...menuFor(role).main.take(3), notificationsItem]) {
        expect(item.barLabel.length, lessThanOrEqualTo(12), reason: 'bar label "${item.barLabel}" wraps on phones');
      }
    }
  });

  test('the guest menu has no account section', () {
    final menu = menuFor(UserRole.guest);
    expect(menu.account, isEmpty);
    expect(menu.main.map((i) => i.path), contains(RoutePaths.login));
  });

  test('selectedIndex picks the longest matching path and home only matches itself', () {
    final items = menuFor(UserRole.instructor).all;
    String at(String location) {
      final i = selectedIndex(items, location);
      return i == null ? '-' : items[i].path;
    }

    expect(at('/instructor'), RoutePaths.instructorDashboard);
    expect(at('/instructor/revenue/history'), RoutePaths.payoutHistory);
    expect(at('/instructor/revenue'), RoutePaths.revenueBalance);
    expect(at('/instructor/courses/7/curriculum'), RoutePaths.instructorDashboard);
    expect(at('/'), RoutePaths.home);
    expect(at('/courses/3'), '-');
    expect(at('/instructorx'), '-');
  });

  test('roles have Thai names', () {
    for (final role in UserRole.values) {
      expect(RegExp(r'[\u0E00-\u0E7F]').hasMatch(roleLabelTh(role)), isTrue, reason: '$role');
    }
  });
}
