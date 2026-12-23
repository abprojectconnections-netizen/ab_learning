// lib/features/discussion/presentation/screens/question_thread_screen.dart
import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';

import '../../../../core/router/route_paths.dart';
import '../../../../core/theme/app_colors.dart';
import '../../../../core/theme/app_spacing.dart';
import '../../../../core/theme/app_text_styles.dart';
import '../../../../core/widgets/app_button.dart';
import '../../../../core/widgets/app_loading.dart';
import '../../../../core/widgets/app_modal.dart';
import '../../../../core/widgets/app_page.dart';
import '../../../../core/widgets/app_section.dart';
import '../../../../core/widgets/empty_state.dart';
import '../../../../core/widgets/error_state.dart';
import '../../../report/data/report_repository.dart';
import '../../../report/presentation/report_dialog.dart';
import '../../domain/question_model.dart';
import '../providers/discussion_providers.dart';
import 'discussion_widgets.dart';

/// A question with its answers and a reply box.
class QuestionThreadScreen extends ConsumerStatefulWidget {
  final String questionId;
  const QuestionThreadScreen({super.key, required this.questionId});

  @override
  ConsumerState<QuestionThreadScreen> createState() => _QuestionThreadScreenState();
}

class _QuestionThreadScreenState extends ConsumerState<QuestionThreadScreen> {
  final _reply = TextEditingController();
  bool _sending = false;

  @override
  void dispose() {
    _reply.dispose();
    super.dispose();
  }

  void _refresh() {
    ref.invalidate(questionThreadProvider(widget.questionId));
    ref.invalidate(courseQuestionsProvider);
    ref.invalidate(instructorInboxProvider);
  }

  Future<void> _send() async {
    final text = _reply.text.trim();
    if (text.isEmpty) return;
    final messenger = ScaffoldMessenger.of(context);
    setState(() => _sending = true);
    try {
      await ref.read(discussionRepositoryProvider).answer(widget.questionId, text);
      _reply.clear();
      _refresh();
      qaToast(messenger, 'ส่งคำตอบแล้ว');
    } catch (e) {
      qaToast(messenger, qaError(e, 'ส่งคำตอบไม่สำเร็จ ลองอีกครั้ง'), ok: false);
    } finally {
      if (mounted) setState(() => _sending = false);
    }
  }

  Future<void> _deleteQuestion(CourseQuestion q) async {
    final ok = await AppModal.confirm(context,
        title: 'ลบคำถามนี้?', message: 'คำตอบทั้งหมดของคำถามนี้จะถูกลบด้วย', confirmLabel: 'ลบ', isDanger: true);
    if (ok != true || !mounted) return;
    final messenger = ScaffoldMessenger.of(context);
    final router = GoRouter.of(context);
    try {
      await ref.read(discussionRepositoryProvider).deleteQuestion(q.id);
      ref.invalidate(courseQuestionsProvider);
      ref.invalidate(instructorInboxProvider);
      qaToast(messenger, 'ลบคำถามแล้ว');
      if (router.canPop()) {
        router.pop();
      } else {
        router.go(RoutePaths.courseQuestions.replaceFirst(':courseId', q.courseId));
      }
    } catch (e) {
      qaToast(messenger, qaError(e, 'ลบคำถามไม่สำเร็จ'), ok: false);
    }
  }

  Future<void> _deleteAnswer(QuestionAnswer a) async {
    final ok = await AppModal.confirm(context,
        title: 'ลบคำตอบนี้?', message: 'ลบแล้วกู้คืนไม่ได้', confirmLabel: 'ลบ', isDanger: true);
    if (ok != true || !mounted) return;
    final messenger = ScaffoldMessenger.of(context);
    try {
      await ref.read(discussionRepositoryProvider).deleteAnswer(a.id);
      _refresh();
      qaToast(messenger, 'ลบคำตอบแล้ว');
    } catch (e) {
      qaToast(messenger, qaError(e, 'ลบคำตอบไม่สำเร็จ'), ok: false);
    }
  }

  @override
  Widget build(BuildContext context) {
    final async = ref.watch(questionThreadProvider(widget.questionId));
    return AppPage(
      title: 'คำถาม',
      padBody: false,
      body: async.when(
        loading: () => const AppLoading(),
        error: (e, _) => isForbidden(e)
            ? AppEmptyState(icon: Icons.lock_outline, message: qaError(e, ''))
            : AppErrorState(
                message: qaError(e, 'โหลดคำถามไม่สำเร็จ'),
                onRetry: () => ref.invalidate(questionThreadProvider(widget.questionId))),
        data: (t) => ListView(padding: AppPage.padding(context), children: [
          AppSectionCard(
            title: t.question.title,
            subtitle: '${t.question.courseTitle} · ${t.question.isMine ? 'คุณ' : t.question.authorName} · ${qaDate(t.question.createdAt)}',
            trailing: t.question.isMine
                ? IconButton(
                    tooltip: 'ลบคำถาม',
                    icon: const Icon(Icons.delete_outline, color: AppColors.danger),
                    onPressed: () => _deleteQuestion(t.question),
                  )
                : ReportButton(target: ReportTarget.question, id: t.question.id),
            child: Text(t.question.content, style: AppTextStyles.bodyLarge),
          ),
          const SizedBox(height: AppSpacing.sectionGap),
          Text(t.answers.isEmpty ? 'ยังไม่มีคำตอบ' : '${t.answers.length} คำตอบ', style: AppTextStyles.h3),
          const SizedBox(height: AppSpacing.sm),
          for (final a in t.answers) _AnswerCard(a: a, onDelete: a.isMine ? () => _deleteAnswer(a) : null),
          const SizedBox(height: AppSpacing.md),
          AppSectionCard(
            child: Column(crossAxisAlignment: CrossAxisAlignment.stretch, children: [
              TextField(
                controller: _reply,
                minLines: 2,
                maxLines: 6,
                maxLength: 5000,
                decoration: const InputDecoration(labelText: 'คำตอบของคุณ', alignLabelWithHint: true),
              ),
              const SizedBox(height: AppSpacing.sm),
              Align(
                alignment: Alignment.centerRight,
                child: AppButton(label: 'ส่งคำตอบ', icon: Icons.send, isLoading: _sending, onPressed: _sending ? null : _send),
              ),
            ]),
          ),
        ]),
      ),
    );
  }
}

class _AnswerCard extends StatelessWidget {
  final QuestionAnswer a;
  final VoidCallback? onDelete;
  const _AnswerCard({required this.a, this.onDelete});

  @override
  Widget build(BuildContext context) {
    return Card(
      margin: const EdgeInsets.only(bottom: AppSpacing.sm),
      color: a.isInstructor ? AppColors.primarySoft : null,
      child: Padding(
        padding: const EdgeInsets.all(AppSpacing.lg),
        child: Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
          Row(children: [
            Expanded(
              child: Wrap(spacing: AppSpacing.sm, crossAxisAlignment: WrapCrossAlignment.center, children: [
                Text(a.isMine ? 'คุณ' : a.authorName, style: AppTextStyles.bodyMedium.copyWith(fontWeight: FontWeight.w600)),
                if (a.isInstructor) const Chip(label: Text('ผู้สอน'), visualDensity: VisualDensity.compact),
                Text(qaDate(a.createdAt), style: AppTextStyles.caption),
              ]),
            ),
            if (onDelete != null)
              IconButton(
                tooltip: 'ลบคำตอบ',
                icon: const Icon(Icons.delete_outline, color: AppColors.danger),
                onPressed: onDelete,
              )
            else
              ReportButton(target: ReportTarget.answer, id: a.id),
          ]),
          const SizedBox(height: AppSpacing.xs),
          Text(a.content, style: AppTextStyles.bodyMedium),
        ]),
      ),
    );
  }
}
