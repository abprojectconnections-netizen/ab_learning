// lib/features/discussion/presentation/screens/course_questions_screen.dart
import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';

import '../../../../core/router/route_paths.dart';
import '../../../../core/theme/app_spacing.dart';
import '../../../../core/theme/app_text_styles.dart';
import '../../../../core/widgets/app_loading.dart';
import '../../../../core/widgets/app_page.dart';
import '../../../../core/widgets/empty_state.dart';
import '../../../../core/widgets/error_state.dart';
import '../providers/discussion_providers.dart';
import 'discussion_widgets.dart';

/// A course's Q&A: enrolled learners and the instructor read and ask here.
class CourseQuestionsScreen extends ConsumerStatefulWidget {
  final String courseId;
  const CourseQuestionsScreen({super.key, required this.courseId});

  @override
  ConsumerState<CourseQuestionsScreen> createState() => _CourseQuestionsScreenState();
}

class _CourseQuestionsScreenState extends ConsumerState<CourseQuestionsScreen> {
  bool _unanswered = false;

  Future<void> _ask() async {
    final messenger = ScaffoldMessenger.of(context);
    final q = await showAskQuestionDialog(context, ref, widget.courseId);
    if (q == null || !mounted) return;
    ref.invalidate(courseQuestionsProvider);
    qaToast(messenger, 'ส่งคำถามแล้ว ผู้สอนจะได้รับการแจ้งเตือน');
    await context.push(RoutePaths.questionThread.replaceFirst(':questionId', q.id));
  }

  @override
  Widget build(BuildContext context) {
    final async = ref.watch(courseQuestionsProvider((widget.courseId, _unanswered)));
    final forbidden = async.hasError && isForbidden(async.error!);
    return AppPage(
      title: 'ถาม-ตอบในคอร์ส',
      padBody: false,
      floatingActionButton: forbidden
          ? null
          : FloatingActionButton.extended(
              onPressed: _ask, icon: const Icon(Icons.add_comment_outlined), label: const Text('ถามคำถาม')),
      body: async.when(
        loading: () => const AppLoading(),
        error: (e, _) => forbidden
            ? AppEmptyState(icon: Icons.lock_outline, message: qaError(e, ''))
            : AppErrorState(
                message: 'โหลดคำถามไม่สำเร็จ',
                onRetry: () => ref.invalidate(courseQuestionsProvider)),
        data: (page) => ListView(padding: AppPage.padding(context), children: [
          if (page.items.isNotEmpty) ...[
            Text(page.items.first.courseTitle, style: AppTextStyles.h3),
            const SizedBox(height: AppSpacing.sm),
          ],
          QaFilter(
            unanswered: _unanswered,
            unansweredLabel: 'รอผู้สอนตอบ',
            onChanged: (v) => setState(() => _unanswered = v),
          ),
          const SizedBox(height: AppSpacing.md),
          if (page.items.isEmpty)
            SizedBox(
              height: 320,
              child: AppEmptyState(
                icon: Icons.forum_outlined,
                message: _unanswered ? 'ไม่มีคำถามที่รอผู้สอนตอบ' : 'ยังไม่มีคำถามในคอร์สนี้ เริ่มถามคนแรกได้เลย',
                ctaLabel: _unanswered ? null : 'ถามคำถาม',
                onCta: _unanswered ? null : _ask,
              ),
            )
          else
            for (final q in page.items) QuestionTile(q: q),
        ]),
      ),
    );
  }
}
