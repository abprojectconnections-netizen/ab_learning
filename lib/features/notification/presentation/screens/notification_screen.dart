import 'package:flutter/material.dart';
import '../../../../core/theme/app_text_styles.dart';
import '../../../../core/widgets/app_page.dart';
import '../../../../core/widgets/app_section.dart';
import '../../../../core/widgets/app_loading.dart';
import '../../../../core/widgets/app_toast.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import '../providers/notification_provider.dart';
import '../../../../core/widgets/empty_state.dart';
import '../../../../core/widgets/error_state.dart';

class NotificationScreen extends ConsumerWidget {
  const NotificationScreen({super.key});

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final notifsAsync = ref.watch(notificationProvider);

    return AppPage(
      title: 'การแจ้งเตือน',
      padBody: false,
      actions: [
          if (notifsAsync.valueOrNull?.any((n) => !n.isRead) ?? false)
            TextButton.icon(
              onPressed: () async {
                try {
                  await ref.read(notificationRepositoryProvider).markAllRead();
                } catch (_) {
                  if (context.mounted) {
                    AppToast.show(context, 'ทำเครื่องหมายว่าอ่านแล้วไม่สำเร็จ');
                  }
                }
              },
              style: TextButton.styleFrom(
                  foregroundColor:
                      Theme.of(context).appBarTheme.foregroundColor ?? Colors.white),
              icon: const Icon(Icons.done_all),
              label: const Text('อ่านทั้งหมดแล้ว'),
            ),
      ],
      body: notifsAsync.when(
        loading: () => const AppLoading(),
        error: (e, st) => AppErrorState(
            message: 'โหลดการแจ้งเตือนไม่สำเร็จ', onRetry: () => ref.invalidate(notificationProvider)),
        data: (notifs) => notifs.isEmpty
            ? const AppEmptyState(message: 'ยังไม่มีการแจ้งเตือนในขณะนี้', icon: Icons.notifications_none)
            : ListView.builder(
                padding: AppPage.padding(context),
                itemCount: notifs.length,
                itemBuilder: (context, index) {
                  final n = notifs[index];
                  final t = n.timestamp;
                  return AppListItem(
                    icon: n.isRead ? Icons.notifications_none : Icons.notifications_active_outlined,
                    title: n.title,
                    highlighted: !n.isRead,
                    subtitle: n.message,
                    trailing: Text(
                      '${t.day}/${t.month} ${t.hour}:${t.minute.toString().padLeft(2, '0')}',
                      style: AppTextStyles.caption,
                    ),
                    onTap: n.isRead
                        ? null
                        : () => ref.read(notificationRepositoryProvider).markRead(n.id),
                  );
                },
              ),
      ),
    );
  }
}
