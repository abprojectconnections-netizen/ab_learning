// lib/features/discussion/presentation/screens/instructor_questions_screen.dart
import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../../../core/theme/app_spacing.dart';
import '../../../../core/theme/app_text_styles.dart';
import '../../../../core/widgets/app_loading.dart';
import '../../../../core/widgets/app_page.dart';
import '../../../../core/widgets/empty_state.dart';
import '../../../../core/widgets/error_state.dart';
import '../providers/discussion_providers.dart';
import 'discussion_widgets.dart';

/// The instructor's inbox: learners' questions across all their courses.
class InstructorQuestionsScreen extends ConsumerStatefulWidget {
  const InstructorQuestionsScreen({super.key});

  @override
  ConsumerState<InstructorQuestionsScreen> createState() => _InstructorQuestionsScreenState();
}

class _InstructorQuestionsScreenState extends ConsumerState<InstructorQuestionsScreen> {
  bool _unanswered = true;

  @override
  Widget build(BuildContext context) {
    final async = ref.watch(instructorInboxProvider(_unanswered));
    return AppPage(
      title: 'คำถามจากผู้เรียน',
      padBody: false,
      actions: [
        IconButton(
          tooltip: 'รีเฟรช',
          icon: const Icon(Icons.refresh),
          onPressed: () => ref.invalidate(instructorInboxProvider),
        ),
      ],
      body: async.when(
        loading: () => const AppLoading(),
        error: (e, _) => AppErrorState(
            message: 'โหลดคำถามไม่สำเร็จ', onRetry: () => ref.invalidate(instructorInboxProvider)),
        data: (page) => ListView(padding: AppPage.padding(context), children: [
          Text(
            _unanswered ? 'รอคุณตอบ ${page.total} คำถาม' : 'คำถามทั้งหมด ${page.total} คำถาม',
            style: AppTextStyles.bodyMedium,
          ),
          const SizedBox(height: AppSpacing.sm),
          QaFilter(
            unanswered: _unanswered,
            unansweredLabel: 'รอคุณตอบ',
            onChanged: (v) => setState(() => _unanswered = v),
          ),
          const SizedBox(height: AppSpacing.md),
          if (page.items.isEmpty)
            SizedBox(
              height: 320,
              child: AppEmptyState(
                icon: Icons.mark_chat_read_outlined,
                message: _unanswered ? 'ตอบครบทุกคำถามแล้ว' : 'ยังไม่มีผู้เรียนถามคำถามในคอร์สของคุณ',
              ),
            )
          else
            for (final q in page.items) QuestionTile(q: q, showCourse: true),
        ]),
      ),
    );
  }
}
