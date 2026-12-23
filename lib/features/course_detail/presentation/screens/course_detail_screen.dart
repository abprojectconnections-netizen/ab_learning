// lib/features/course_detail/presentation/screens/course_detail_screen.dart
import 'package:flutter/material.dart';
import '../../../../core/widgets/app_page.dart';
import '../../../../core/widgets/app_loading.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';
import '../../../marketplace/presentation/providers/course_providers.dart';
import '../../../enrollment/presentation/providers/enrollment_providers.dart';
import '../../../../core/widgets/error_state.dart';
import '../../../../core/widgets/app_button.dart';
import '../../../../core/router/route_paths.dart';
import '../../../../core/config/api_config.dart';
import '../../../../core/router/role_guard.dart';
import '../../../auth/presentation/providers/auth_providers.dart';
import '../../../report/data/report_repository.dart';
import '../../../report/presentation/report_dialog.dart';
import '../../../../core/theme/app_colors.dart';
import '../../../../core/theme/app_text_styles.dart';
import '../../../../core/theme/app_spacing.dart';
import '../../../../core/widgets/course_thumbnail.dart';

class CourseDetailScreen extends ConsumerWidget {
  final String courseId;
  const CourseDetailScreen({super.key, required this.courseId});

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final courseAsync = ref.watch(courseByIdProvider(courseId));
    final isEnrolled = ref.watch(isEnrolledProvider(courseId));
    final hasQa = ref.watch(useRestBackendProvider);
    final signedIn = ref.watch(authStateProvider).role != UserRole.guest;

    return Scaffold(
      backgroundColor: AppColors.gray50,
      body: courseAsync.when(
        loading: () => const AppLoading(),
        error: (e, st) => AppErrorState(message: 'โหลดข้อมูลคอร์สไม่สำเร็จ', onRetry: () => ref.invalidate(courseByIdProvider(courseId))),
        data: (course) {
          if (course == null) return const AppErrorState(message: 'ไม่พบคอร์สนี้ในระบบ');

          return CustomScrollView(
            slivers: [
              // App Bar แบบยุบได้พร้อมรูปภาพปก
              SliverAppBar(
                expandedHeight: 280,
                pinned: true,
                actions: [
                  if (hasQa && signedIn)
                    ReportButton(target: ReportTarget.course, id: course.id, color: Colors.white),
                ],
                flexibleSpace: FlexibleSpaceBar(
                  background: Stack(
                    fit: StackFit.expand,
                    children: [
                      CourseThumbnail(url: course.thumbnailUrl, seed: course.title, iconSize: 64),
                      const DecoratedBox(
                        decoration: BoxDecoration(
                          gradient: LinearGradient(
                            colors: [Colors.black54, Colors.transparent],
                            begin: Alignment.bottomCenter,
                            end: Alignment.topCenter,
                          ),
                        ),
                      ),
                    ],
                  ),
                ),
              ),

              // เนื้อหารายละเอียดคอร์ส
              SliverToBoxAdapter(
                child: Padding(
                  padding: AppPage.padding(context),
                  child: LayoutBuilder(builder: (context, constraints) {
                    final info = Column(
                          crossAxisAlignment: CrossAxisAlignment.start,
                          children: [
                            Container(
                              padding: const EdgeInsets.symmetric(horizontal: 10, vertical: 4),
                              decoration: BoxDecoration(
                                color: AppColors.primary.withValues(alpha: 0.1),
                                borderRadius: BorderRadius.circular(AppSpacing.radiusPill),
                              ),
                              child: const Text('คอร์สยอดนิยม', style: TextStyle(color: AppColors.primary, fontWeight: FontWeight.bold, fontSize: 12)),
                            ),
                            const SizedBox(height: 12),
                            Text(course.title, style: AppTextStyles.h1.copyWith(fontSize: 26)),
                            const SizedBox(height: 8),
                            Text(course.description, style: AppTextStyles.bodyLarge.copyWith(color: AppColors.gray600)),
                            const SizedBox(height: 16),
                            Row(
                              children: [
                                const Icon(Icons.person_outline, size: 18, color: AppColors.gray500),
                                const SizedBox(width: 6),
                                Text('ผู้สอน: ${course.instructorName}', style: AppTextStyles.bodyMedium.copyWith(fontWeight: FontWeight.w600)),
                                const SizedBox(width: 24),
                                const Icon(Icons.star_rounded, size: 18, color: Colors.amber),
                                const SizedBox(width: 2),
                                Text(
                                    course.totalReviews > 0
                                        ? '${course.avgRating.toStringAsFixed(1)} (${course.totalReviews} รีวิว)'
                                        : 'ยังไม่มีรีวิว',
                                    style: AppTextStyles.bodyMedium),
                              ],
                            ),
                            const Divider(height: 48),
                            Text('เนื้อหาภายในคอร์ส', style: AppTextStyles.h3),
                            const SizedBox(height: 12),
                            ...course.sections.map((section) => Card(
                              margin: const EdgeInsets.only(bottom: AppSpacing.sm),
                              clipBehavior: Clip.antiAlias,
                              child: ExpansionTile(
                                shape: const Border(),
                                collapsedShape: const Border(),
                                title: Text(section.title, style: const TextStyle(fontWeight: FontWeight.bold)),
                                children: section.lectures.map((lecture) => ListTile(
                                  dense: true,
                                  leading: Icon(lecture.isPreview ? Icons.play_circle_outline : Icons.lock_outline, color: AppColors.primary),
                                  title: Text(lecture.title),
                                  trailing: lecture.isPreview ? const Text('ดูตัวอย่างฟรี', style: TextStyle(color: AppColors.primary, fontSize: 12)) : null,
                                )).toList(),
                              ),
                            )),
                          ],
                        );
                    final priceCard = Card(
                          margin: EdgeInsets.zero,
                          child: Padding(
                          padding: const EdgeInsets.all(AppSpacing.xl),
                          child: Column(
                            crossAxisAlignment: CrossAxisAlignment.start,
                            children: [
                              Text(
                                '฿${course.price.toStringAsFixed(0)}',
                                style: AppTextStyles.h1.copyWith(color: AppColors.primary, fontSize: 32),
                              ),
                              const SizedBox(height: 16),
                              const Text('✓ เข้าถึงเนื้อหาได้ตลอดชีพ\n✓ ใบประกาศนียบัตรหลังเรียนจบ\n✓ แบบทดสอบวัดความรู้', style: TextStyle(height: 1.6, color: AppColors.gray600)),
                              const SizedBox(height: 24),
                              
                              // เช็คว่าซื้อแล้วหรือยัง ถ้าซื้อแล้วเปลี่ยนปุ่มเป็น "เข้าสู่บทเรียน"
                              AppButton(
                                label: isEnrolled ? 'เข้าสู่บทเรียน' : 'สั่งซื้อคอร์สนี้',
                                fullWidth: true,
                                icon: isEnrolled ? Icons.school : Icons.shopping_cart_checkout,
                                onPressed: () {
                                  if (isEnrolled) {
                                    context.push(RoutePaths.videoLearning.replaceFirst(':courseId', course.id).replaceFirst(':lectureId', 'l1'));
                                  } else {
                                    context.push(RoutePaths.checkout.replaceFirst(':courseId', course.id));
                                  }
                                },
                              ),
                              if (isEnrolled && hasQa) ...[
                                const SizedBox(height: AppSpacing.sm),
                                AppButton(
                                  label: 'ถาม-ตอบกับผู้สอน',
                                  variant: AppButtonVariant.secondary,
                                  fullWidth: true,
                                  icon: Icons.forum_outlined,
                                  onPressed: () => context.push(
                                      RoutePaths.courseQuestions.replaceFirst(':courseId', course.id)),
                                ),
                              ],
                            ],
                          ),
                        ));
                    // Phones: price and buy button first, then the course outline.
                    if (constraints.maxWidth < 760) {
                      return Column(crossAxisAlignment: CrossAxisAlignment.stretch, children: [
                        priceCard,
                        const SizedBox(height: AppSpacing.xl),
                        info,
                      ]);
                    }
                    return Row(
                      crossAxisAlignment: CrossAxisAlignment.start,
                      children: [
                        Expanded(flex: 2, child: info),
                        const SizedBox(width: 32),
                        Expanded(flex: 1, child: priceCard),
                      ],
                    );
                  }),
                ),
              ),
            ],
          );
        },
      ),
    );
  }
}