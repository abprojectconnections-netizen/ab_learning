import 'package:flutter/material.dart';
import '../../../../core/widgets/app_section.dart';
import '../../../../core/widgets/empty_state.dart';
import '../../../../core/widgets/error_state.dart';
import '../../../../core/widgets/app_loading.dart';
import '../../../../core/widgets/app_page.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';
import '../../../marketplace/presentation/providers/course_providers.dart';
import '../providers/workspace_providers.dart';

/// Learning paths assigned by the member's organization, with links to each course.
class MyLearningPathsScreen extends ConsumerWidget {
  const MyLearningPathsScreen({super.key});

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final paths = ref.watch(myLearningPathsProvider);
    return AppPage(
      title: 'แผนการเรียนขององค์กร',
      padBody: false,
      body: paths.when(
        loading: () => const AppLoading(),
        error: (_, __) => AppErrorState(
            message: 'โหลดแผนการเรียนไม่สำเร็จ', onRetry: () => ref.invalidate(myLearningPathsProvider)),
        data: (list) => list.isEmpty
            ? const AppEmptyState(message: 'ยังไม่มีแผนการเรียนจากองค์กรของคุณ', icon: Icons.route_outlined)
            : ListView(
                padding: AppPage.padding(context),
                children: [
                  for (final path in list)
                    AppSectionCard(
                        title: path.title,
                        subtitle: path.description.isEmpty ? null : path.description,
                        child: Column(
                          crossAxisAlignment: CrossAxisAlignment.start,
                          children: [
                            if (path.courseIds.isEmpty)
                              const Text('ยังไม่ได้กำหนดคอร์สในแผนนี้')
                            else
                              for (final id in path.courseIds)
                                _CourseTile(courseId: id),
                          ],
                        ),
                    ),
                ],
              ),
      ),
    );
  }
}

class _CourseTile extends ConsumerWidget {
  const _CourseTile({required this.courseId});

  final String courseId;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final course = ref.watch(courseByIdProvider(courseId));
    return course.when(
      loading: () => const LinearProgressIndicator(),
      error: (_, __) => const SizedBox.shrink(),
      data: (c) => c == null
          ? const SizedBox.shrink()
          : AppListItem(
              icon: Icons.play_circle_outline,
              title: c.title,
              trailing: const Icon(Icons.chevron_right),
              onTap: () => context.push('/courses/${c.id}'),
            ),
    );
  }
}
