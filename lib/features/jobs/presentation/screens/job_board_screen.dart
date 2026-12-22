// lib/features/jobs/presentation/screens/job_board_screen.dart
import 'package:flutter/material.dart';
import '../../../../core/widgets/app_section.dart';
import '../../../../core/widgets/app_button.dart';
import '../../../../core/widgets/app_loading.dart';
import '../../../../core/widgets/app_page.dart';
import '../../../../core/widgets/app_toast.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import '../providers/job_board_providers.dart';
import '../../../../core/widgets/empty_state.dart';
import '../../../../core/widgets/error_state.dart';

class JobBoardScreen extends ConsumerStatefulWidget {
  const JobBoardScreen({super.key});
  @override
  ConsumerState<JobBoardScreen> createState() => _JobBoardScreenState();
}

class _JobBoardScreenState extends ConsumerState<JobBoardScreen> {
  final Set<String> _applying = {};

  Future<void> _apply(String jobId) async {
    setState(() => _applying.add(jobId));
    try {
      await ref.read(jobBoardRepositoryProvider).apply(jobId);
      ref.invalidate(appliedJobIdsProvider);
      _toast('ส่งใบสมัครแล้ว');
    } catch (_) {
      _toast('สมัครไม่สำเร็จ ตำแหน่งอาจปิดรับแล้ว');
      ref.invalidate(openJobsProvider);
    } finally {
      if (mounted) setState(() => _applying.remove(jobId));
    }
  }

  void _toast(String text) {
    if (!mounted) return;
    AppToast.show(context, text);
  }

  @override
  Widget build(BuildContext context) {
    final jobs = ref.watch(openJobsProvider);
    final applied = ref.watch(appliedJobIdsProvider).valueOrNull ?? const <String>{};
    return AppPage(
      title: 'ตำแหน่งงานที่เปิดรับ',
      padBody: false,body: jobs.when(
        loading: () => const AppLoading(),
        error: (e, st) => AppErrorState(
            message: 'โหลดตำแหน่งงานไม่สำเร็จ',
            onRetry: () => ref.invalidate(openJobsProvider)),
        data: (items) => items.isEmpty
            ? const AppEmptyState(message: 'ยังไม่มีตำแหน่งงานที่เปิดรับ')
            : ListView.builder(
                padding: AppPage.padding(context),
                itemCount: items.length,
                itemBuilder: (context, i) {
                  final job = items[i];
                  final done = applied.contains(job.id);
                  return AppListItem(
                    icon: Icons.work_outline,
                    title: job.title,
                    subtitle: job.location,
                    trailing: done
                        ? const Chip(avatar: Icon(Icons.check, size: 16), label: Text('สมัครแล้ว'))
                        : AppButton(
                            label: 'สมัคร',
                            isLoading: _applying.contains(job.id),
                            onPressed: () => _apply(job.id),
                          ),
                  );
                },
              ),
      ),
    );
  }
}
