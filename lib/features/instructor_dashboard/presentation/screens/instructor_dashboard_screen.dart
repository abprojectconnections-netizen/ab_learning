// lib/features/instructor_dashboard/presentation/screens/instructor_dashboard_screen.dart
import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';
import '../../../auth/presentation/providers/auth_providers.dart';
import '../../../marketplace/presentation/providers/course_providers.dart';
import '../../../revenue/presentation/providers/payout_providers.dart';
import '../../../../core/widgets/error_state.dart';
import '../../../../core/widgets/app_button.dart';
import '../../../../core/router/route_paths.dart';
import '../../../../core/widgets/app_hero_banner.dart';
import '../../../../core/widgets/app_loading.dart';
import '../../../../core/widgets/app_page.dart';
import '../../../../core/widgets/app_section.dart';
import '../../../../core/widgets/app_stat_card.dart';
import '../../../../core/widgets/empty_state.dart';
import '../../../../core/widgets/course_thumbnail.dart';

class InstructorDashboardScreen extends ConsumerWidget {
  const InstructorDashboardScreen({super.key});

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final instructorId = ref.watch(authStateProvider).uid ?? '';
    final coursesAsync = ref.watch(instructorCoursesProvider(instructorId));
    final monthSales = ref.watch(salesThisMonthProvider).when(
          data: (v) => '฿${v.toStringAsFixed(0)}',
          loading: () => '…',
          error: (_, __) => '–',
        );
    return AppPage(
      title: 'แดชบอร์ดผู้สอน',
      floatingActionButton: FloatingActionButton.extended(
        onPressed: () => context.push(RoutePaths.courseCreate),
        icon: const Icon(Icons.add),
        label: const Text('สร้างคอร์สใหม่'),
      ),
      body: coursesAsync.when(
        loading: () => const AppLoading(),
        error: (e, st) => AppErrorState(
            message: 'โหลดข้อมูลไม่สำเร็จ',
            onRetry: () =>
                ref.invalidate(instructorCoursesProvider(instructorId))),
        data: (courses) {
          final totalStudents =
              courses.fold<int>(0, (sum, c) => sum + c.totalStudents);
          return ListView(
            padding: AppPage.padding(context),
            children: [
              const AppHeroBanner(
                heading: 'สร้างและดูแลคอร์สของคุณ',
                description: 'ติดตามผู้เรียน ยอดขาย และจัดการเนื้อหาคอร์สได้ในที่เดียว',
              ),
              AppStatGrid(cards: [
                AppStatCard(label: 'คอร์สทั้งหมด', value: '${courses.length}', icon: Icons.menu_book_outlined),
                AppStatCard(label: 'นักเรียนรวม', value: '$totalStudents', icon: Icons.groups_outlined),
                AppStatCard(label: 'ยอดขายเดือนนี้', value: monthSales, icon: Icons.payments_outlined),
              ]),
              AppSectionCard(
                title: 'คอร์สของฉัน',
                subtitle: 'แก้ไขหลักสูตร วิดีโอ และแบบทดสอบของแต่ละคอร์ส',
                child: courses.isEmpty
                    ? AppEmptyState(
                        message: 'ยังไม่มีคอร์ส เริ่มสร้างคอร์สแรกของคุณ',
                        ctaLabel: 'สร้างคอร์สใหม่',
                        onCta: () => context.push(RoutePaths.courseCreate))
                    : Column(children: [
                        for (final c in courses)
                          AppListItem(
                            leading: CourseThumbnail(url: c.thumbnailUrl, seed: c.title, width: 56, height: 56, iconSize: 22),
                            title: c.title,
                            subtitle: '${c.totalStudents} นักเรียน • ⭐ ${c.avgRating.toStringAsFixed(1)}',
                            onTap: () => context.push(RoutePaths.curriculumBuilder.replaceFirst(':courseId', c.id)),
                            // Phones keep the row for the title; the whole row opens the course.
                            trailing: MediaQuery.sizeOf(context).width < 600
                                ? const Icon(Icons.chevron_right)
                                : AppButton(
                                    label: 'จัดการ',
                                    variant: AppButtonVariant.secondary,
                                    onPressed: () =>
                                        context.push(RoutePaths.curriculumBuilder.replaceFirst(':courseId', c.id)),
                                  ),
                          ),
                      ]),
              ),
            ],
          );
        },
      ),
    );
  }
}
