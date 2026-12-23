// lib/features/discussion/presentation/screens/discussion_widgets.dart
import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';

import '../../../../core/network/api_exception.dart';
import '../../../../core/router/route_paths.dart';
import '../../../../core/theme/app_colors.dart';
import '../../../../core/theme/app_spacing.dart';
import '../../../../core/theme/app_text_styles.dart';
import '../../../../core/widgets/app_modal.dart';
import '../../../../core/widgets/app_section.dart';
import '../../../../core/widgets/app_toast.dart';
import '../../domain/question_model.dart';
import '../providers/discussion_providers.dart';

String qaDate(DateTime t) =>
    '${t.day}/${t.month}/${t.year} ${t.hour}:${t.minute.toString().padLeft(2, '0')}';

/// Thai message for a failed Q&A call.
String qaError(Object e, String fallback) {
  if (e is ApiException) {
    if (e.statusCode == 403) return 'เฉพาะผู้เรียนที่ลงทะเบียนคอร์สนี้และผู้สอนเท่านั้นที่ใช้ถาม-ตอบได้';
    if (e.statusCode == 404) return 'ไม่พบคำถามนี้ อาจถูกลบไปแล้ว';
  }
  return fallback;
}

bool isForbidden(Object e) => e is ApiException && e.statusCode == 403;

/// "ทั้งหมด / ยังไม่มีผู้สอนตอบ" filter shared by the course list and the inbox.
class QaFilter extends StatelessWidget {
  final bool unanswered;
  final ValueChanged<bool> onChanged;
  final String unansweredLabel;
  const QaFilter({super.key, required this.unanswered, required this.onChanged, required this.unansweredLabel});

  @override
  Widget build(BuildContext context) => Wrap(spacing: AppSpacing.sm, children: [
        ChoiceChip(label: Text(unansweredLabel), selected: unanswered, onSelected: (_) => onChanged(true)),
        ChoiceChip(label: const Text('ทั้งหมด'), selected: !unanswered, onSelected: (_) => onChanged(false)),
      ]);
}

/// One question in a list; opens the thread.
class QuestionTile extends StatelessWidget {
  final CourseQuestion q;
  final bool showCourse;
  const QuestionTile({super.key, required this.q, this.showCourse = false});

  @override
  Widget build(BuildContext context) {
    final meta = [
      if (showCourse) q.courseTitle,
      q.isMine ? 'คุณ' : q.authorName,
      q.answerCount == 0 ? 'ยังไม่มีคำตอบ' : '${q.answerCount} คำตอบ',
      qaDate(q.createdAt),
    ].join(' · ');
    return AppListItem(
      icon: q.answeredByInstructor ? Icons.mark_chat_read_outlined : Icons.help_outline,
      title: q.title,
      subtitle: meta,
      highlighted: !q.answeredByInstructor,
      trailing: q.answeredByInstructor
          ? const Chip(label: Text('ผู้สอนตอบแล้ว'), visualDensity: VisualDensity.compact)
          : const Icon(Icons.chevron_right),
      onTap: () => context.push(RoutePaths.questionThread.replaceFirst(':questionId', q.id)),
    );
  }
}

/// The ask-a-question dialog. Returns the new question, or null if cancelled.
Future<CourseQuestion?> showAskQuestionDialog(BuildContext context, WidgetRef ref, String courseId) {
  return showDialog<CourseQuestion>(context: context, builder: (_) => _AskDialog(courseId: courseId));
}

class _AskDialog extends ConsumerStatefulWidget {
  final String courseId;
  const _AskDialog({required this.courseId});
  @override
  ConsumerState<_AskDialog> createState() => _AskDialogState();
}

class _AskDialogState extends ConsumerState<_AskDialog> {
  final _form = GlobalKey<FormState>();
  final _title = TextEditingController();
  final _content = TextEditingController();
  bool _saving = false;
  String? _error;

  @override
  void dispose() {
    _title.dispose();
    _content.dispose();
    super.dispose();
  }

  Future<void> _submit() async {
    if (!_form.currentState!.validate()) return;
    setState(() {
      _saving = true;
      _error = null;
    });
    try {
      final q = await ref
          .read(discussionRepositoryProvider)
          .ask(widget.courseId, title: _title.text.trim(), content: _content.text.trim());
      if (mounted) Navigator.pop(context, q);
    } catch (e) {
      if (mounted) {
        setState(() {
          _saving = false;
          _error = qaError(e, 'ส่งคำถามไม่สำเร็จ ลองอีกครั้ง');
        });
      }
    }
  }

  @override
  Widget build(BuildContext context) {
    return AlertDialog(
      title: Text('ถามผู้สอน', style: AppTextStyles.h3),
      content: SizedBox(
        width: 480,
        child: Form(
          key: _form,
          child: Column(mainAxisSize: MainAxisSize.min, crossAxisAlignment: CrossAxisAlignment.stretch, children: [
            TextFormField(
              controller: _title,
              maxLength: 200,
              decoration: const InputDecoration(labelText: 'หัวข้อคำถาม'),
              validator: (v) => (v ?? '').trim().isEmpty ? 'กรุณากรอกหัวข้อ' : null,
            ),
            const SizedBox(height: AppSpacing.sm),
            TextFormField(
              controller: _content,
              maxLength: 5000,
              minLines: 3,
              maxLines: 8,
              decoration: const InputDecoration(labelText: 'รายละเอียด', alignLabelWithHint: true),
              validator: (v) => (v ?? '').trim().isEmpty ? 'กรุณาอธิบายคำถาม' : null,
            ),
            if (_error != null) Text(_error!, style: const TextStyle(color: AppColors.danger)),
          ]),
        ),
      ),
      actions: AppModal.actions(
        confirmLabel: 'ส่งคำถาม',
        isLoading: _saving,
        onConfirm: _saving ? null : _submit,
        onCancel: () => Navigator.pop(context),
      ),
    );
  }
}

/// Shows a toast through the messenger captured before an await.
void qaToast(ScaffoldMessengerState m, String msg, {bool ok = true}) =>
    AppToast.showOn(m, msg, type: ok ? AppToastType.success : AppToastType.error);
