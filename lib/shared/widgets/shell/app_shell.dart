import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';

import '../../../core/router/role_guard.dart';
import '../../../core/router/route_paths.dart';
import '../../../core/theme/app_colors.dart';
import '../../../core/theme/app_spacing.dart';
import '../../../core/theme/app_text_styles.dart';
import '../../../core/config/api_config.dart';
import '../../../core/widgets/mock_mode_banner.dart';
import '../../../features/auth/presentation/providers/auth_providers.dart';
import '../../../features/notification/presentation/providers/notification_provider.dart';
import 'app_menu.dart';

/// The frame around every page: a side menu on tablets and desktops, a
/// bottom bar on phones. Every role gets the same layout from [menuFor].
class AppShell extends ConsumerWidget {
  final Widget child;

  const AppShell({super.key, required this.child});

  /// Phones show at most this many role items before "เมนู" (more).
  static const _mobileMainSlots = 3;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final auth = ref.watch(authStateProvider);
    final role = auth.role;
    final menu = menuFor(role, courseQa: ref.watch(useRestBackendProvider));
    final signedIn = role != UserRole.guest;
    final unread = signedIn
        ? (ref.watch(notificationProvider).valueOrNull ?? const []).where((n) => !n.isRead).length
        : 0;
    final location = GoRouterState.of(context).uri.path;

    void signOut() {
      ref.read(authRepositoryProvider).signOut();
      context.go(RoutePaths.home);
    }

    final width = MediaQuery.sizeOf(context).width;
    // The page's route barrier blocks the semantics of everything painted
    // before it in the same container. Its own container keeps the side
    // menu visible to screen readers (and to the browser tests).
    final content = Semantics(
      container: true,
      explicitChildNodes: true,
      child: Column(children: [
        const MockModeBanner(),
        Expanded(child: child),
      ]),
    );

    if (width >= 600) {
      return Scaffold(
        backgroundColor: AppColors.background,
        body: Row(children: [
          _SideMenu(
            menu: menu,
            extended: width >= 1024,
            location: location,
            unread: unread,
            auth: auth,
            onSignOut: signedIn ? signOut : null,
          ),
          Expanded(child: content),
        ]),
      );
    }

    // Phones: the first role items, notifications, then "เมนู" for the rest.
    final all = menu.all;
    final bar = <AppMenuItem>[
      ...menu.main.take(signedIn ? _mobileMainSlots : menu.main.length),
      if (signedIn) notificationsItem,
    ];
    final overflow = all.where((i) => !bar.contains(i)).toList();
    final selectedAll = selectedIndex(all, location);
    final selectedItem = selectedAll == null ? null : all[selectedAll];
    var selected = selectedItem == null ? null : bar.indexOf(selectedItem);
    if (selected == -1) selected = bar.length; // lives under "เมนู"

    return Scaffold(
      body: content,
      bottomNavigationBar: NavigationBar(
        selectedIndex: selected ?? 0,
        indicatorColor: selected == null ? Colors.transparent : null,
        onDestinationSelected: (i) {
          if (i < bar.length) {
            context.go(bar[i].path);
          } else {
            _showMoreSheet(context, overflow, location, auth, signOut);
          }
        },
        destinations: [
          for (final item in bar)
            NavigationDestination(
              icon: _badged(item, Icon(item.icon), unread),
              selectedIcon: _badged(item, Icon(item.activeIcon), unread),
              label: item.barLabel,
              tooltip: item.label,
            ),
          if (signedIn)
            const NavigationDestination(
              icon: Icon(Icons.menu_rounded),
              selectedIcon: Icon(Icons.menu_open_rounded),
              label: 'เมนู',
              tooltip: 'เมนูทั้งหมด',
            ),
        ],
      ),
    );
  }

  void _showMoreSheet(BuildContext context, List<AppMenuItem> items, String location,
      AuthState auth, VoidCallback signOut) {
    showModalBottomSheet<void>(
      context: context,
      isScrollControlled: true,
      builder: (sheet) => SafeArea(
        child: SingleChildScrollView(
          padding: const EdgeInsets.fromLTRB(AppSpacing.lg, 0, AppSpacing.lg, AppSpacing.lg),
          child: Column(mainAxisSize: MainAxisSize.min, children: [
            _AccountCard(auth: auth),
            const SizedBox(height: AppSpacing.md),
            for (final item in items)
              _MenuTile(
                item: item,
                selected: selectedIndex([item], location) != null,
                extended: true,
                unread: 0,
                onTap: () {
                  Navigator.pop(sheet);
                  context.go(item.path);
                },
              ),
            const Divider(height: AppSpacing.xl),
            _SignOutTile(extended: true, onTap: () {
              Navigator.pop(sheet);
              signOut();
            }),
          ]),
        ),
      ),
    );
  }
}

Widget _badged(AppMenuItem item, Widget icon, int unread) {
  if (item.path != RoutePaths.notifications || unread == 0) return icon;
  return Badge(label: Text(unread > 99 ? '99+' : '$unread'), child: icon);
}

class _SideMenu extends StatelessWidget {
  final AppMenu menu;
  final bool extended;
  final String location;
  final int unread;
  final AuthState auth;
  final VoidCallback? onSignOut;

  const _SideMenu({
    required this.menu,
    required this.extended,
    required this.location,
    required this.unread,
    required this.auth,
    required this.onSignOut,
  });

  @override
  Widget build(BuildContext context) {
    final all = menu.all;
    final selected = selectedIndex(all, location);
    Widget tile(AppMenuItem item) => _MenuTile(
          item: item,
          selected: selected != null && all[selected] == item,
          extended: extended,
          unread: unread,
          onTap: () => context.go(item.path),
        );

    return Container(
      width: extended ? 260 : 80,
      decoration: const BoxDecoration(
        color: AppColors.surface,
        border: Border(right: BorderSide(color: AppColors.gray200)),
      ),
      child: Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
        Padding(
          padding: EdgeInsets.symmetric(horizontal: extended ? AppSpacing.xl : AppSpacing.lg, vertical: AppSpacing.xl),
          child: Row(children: [
            Container(
              padding: const EdgeInsets.all(AppSpacing.sm),
              decoration: BoxDecoration(
                gradient: AppColors.heroGradient,
                borderRadius: BorderRadius.circular(AppSpacing.radiusControl),
              ),
              child: const Icon(Icons.school_rounded, color: Colors.white, size: 24),
            ),
            if (extended) ...[
              const SizedBox(width: AppSpacing.md),
              Text('AB Learning', style: AppTextStyles.h3),
            ],
          ]),
        ),
        const Divider(height: 1),
        Expanded(
          child: ListView(
            padding: const EdgeInsets.symmetric(vertical: AppSpacing.lg, horizontal: AppSpacing.md),
            children: [
              for (final item in menu.main) tile(item),
              if (menu.account.isNotEmpty) ...[
                if (extended)
                  Padding(
                    padding: const EdgeInsets.fromLTRB(AppSpacing.lg, AppSpacing.lg, AppSpacing.lg, AppSpacing.sm),
                    child: Text('บัญชีของฉัน', style: AppTextStyles.caption.copyWith(fontWeight: FontWeight.w600)),
                  )
                else
                  const Divider(height: AppSpacing.xl),
                for (final item in menu.account) tile(item),
              ],
            ],
          ),
        ),
        if (onSignOut != null) ...[
          const Divider(height: 1),
          Padding(
            padding: const EdgeInsets.all(AppSpacing.md),
            child: Column(children: [
              if (extended) _AccountCard(auth: auth),
              _SignOutTile(extended: extended, onTap: onSignOut!),
            ]),
          ),
        ],
      ]),
    );
  }
}

class _MenuTile extends StatelessWidget {
  final AppMenuItem item;
  final bool selected;
  final bool extended;
  final int unread;
  final VoidCallback onTap;

  const _MenuTile({
    required this.item,
    required this.selected,
    required this.extended,
    required this.unread,
    required this.onTap,
  });

  @override
  Widget build(BuildContext context) {
    final color = selected ? AppColors.primary : AppColors.gray600;
    return Padding(
      padding: const EdgeInsets.only(bottom: AppSpacing.xs),
      child: Tooltip(
        message: extended ? '' : item.label,
        child: Material(
          color: selected ? AppColors.primarySoft : Colors.transparent,
          borderRadius: BorderRadius.circular(AppSpacing.radiusControl),
          child: InkWell(
            borderRadius: BorderRadius.circular(AppSpacing.radiusControl),
            onTap: onTap,
            child: Semantics(
              button: true,
              selected: selected,
              label: item.label,
              excludeSemantics: true,
              child: Padding(
                padding: EdgeInsets.symmetric(horizontal: extended ? AppSpacing.lg : AppSpacing.md, vertical: AppSpacing.md),
                child: Row(
                  mainAxisAlignment: extended ? MainAxisAlignment.start : MainAxisAlignment.center,
                  children: [
                    _badged(item, Icon(selected ? item.activeIcon : item.icon, color: color, size: 22), unread),
                    if (extended) ...[
                      const SizedBox(width: AppSpacing.md),
                      Expanded(
                        child: Text(
                          item.label,
                          style: AppTextStyles.bodyMedium.copyWith(
                            color: selected ? AppColors.primary : AppColors.gray700,
                            fontWeight: selected ? FontWeight.w700 : FontWeight.w500,
                          ),
                        ),
                      ),
                    ],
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

class _AccountCard extends StatelessWidget {
  final AuthState auth;
  const _AccountCard({required this.auth});

  @override
  Widget build(BuildContext context) {
    final name = (auth.displayName ?? '').trim().isNotEmpty ? auth.displayName!.trim() : (auth.email ?? '');
    return Padding(
      padding: const EdgeInsets.only(bottom: AppSpacing.sm),
      child: Row(children: [
        CircleAvatar(
          radius: 18,
          backgroundColor: AppColors.primarySoft,
          child: Text(name.isEmpty ? '?' : name.characters.first.toUpperCase(),
              style: AppTextStyles.bodyMedium.copyWith(color: AppColors.primary, fontWeight: FontWeight.w700)),
        ),
        const SizedBox(width: AppSpacing.md),
        Expanded(
          child: Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
            Text(name, maxLines: 1, overflow: TextOverflow.ellipsis,
                style: AppTextStyles.bodyMedium.copyWith(fontWeight: FontWeight.w600, color: AppColors.gray800)),
            Text(roleLabelTh(auth.role), style: AppTextStyles.caption),
          ]),
        ),
      ]),
    );
  }
}

class _SignOutTile extends StatelessWidget {
  final bool extended;
  final VoidCallback onTap;
  const _SignOutTile({required this.extended, required this.onTap});

  @override
  Widget build(BuildContext context) => _MenuTile(
        item: const AppMenuItem('ออกจากระบบ', Icons.logout_outlined, Icons.logout_rounded, '__logout'),
        selected: false,
        extended: extended,
        unread: 0,
        onTap: onTap,
      );
}
