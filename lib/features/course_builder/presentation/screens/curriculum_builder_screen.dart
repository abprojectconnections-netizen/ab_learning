// lib/features/course_builder/presentation/screens/curriculum_builder_screen.dart
import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';

import '../../../../core/network/api_exception.dart';
import '../../../../core/router/route_paths.dart';
import '../../../../core/theme/app_spacing.dart';
import '../../../../core/widgets/app_button.dart';
import '../../../../core/widgets/app_toast.dart';
import '../../../../core/widgets/error_state.dart';
import '../../../marketplace/domain/course_model.dart';
import '../../../marketplace/presentation/providers/course_providers.dart';

/// Instructor: manage an own course — edit its details, add/rename/delete
/// sections and lessons, then submit it for admin review. Changes are only
/// allowed while the course is a draft or was rejected.
class CurriculumBuilderScreen extends ConsumerStatefulWidget {
  final String courseId;
  const CurriculumBuilderScreen({super.key, required this.courseId});

  @override
  ConsumerState<CurriculumBuilderScreen> createState() => _CurriculumBuilderScreenState();
}

class _CurriculumBuilderScreenState extends ConsumerState<CurriculumBuilderScreen> {
  bool _busy = false;

  String get _courseId => widget.courseId;

  /// Runs one change, refreshes the course and reports the outcome.
  Future<bool> _run(Future<void> Function() action, {required String done}) async {
    if (_busy) return false;
    setState(() => _busy = true);
    try {
      await action();
      ref.invalidate(editableCourseProvider(_courseId));
      ref.invalidate(instructorCoursesProvider);
      if (mounted) AppToast.show(context, done, type: AppToastType.success);
      return true;
    } catch (e) {
      if (mounted) AppToast.show(context, _errorText(e), type: AppToastType.error);
      return false;
    } finally {
      if (mounted) setState(() => _busy = false);
    }
  }

  static String _errorText(Object e) {
    if (e is ApiException) {
      return switch (e.statusCode) {
        409 => 'แก้ไขไม่ได้ในสถานะนี้ (แก้ได้เฉพาะคอร์สแบบร่างหรือถูกปฏิเสธ)',
        422 when e.message.contains('have no uploaded video') =>
          'ยังมีบทเรียนวิดีโอที่ยังไม่ได้อัปโหลดวิดีโอ อัปโหลดให้ครบก่อนส่งตรวจ',
        422 => 'ข้อมูลไม่ครบหรือไม่ถูกต้อง: ${e.message}',
        403 => 'ไม่มีสิทธิ์แก้ไขคอร์สนี้',
        404 => 'ไม่พบข้อมูล อาจถูกลบไปแล้ว',
        _ => 'บันทึกไม่สำเร็จ (${e.statusCode})',
      };
    }
    if (e is UnsupportedError) return 'ระบบนี้ยังไม่รองรับการลบ';
    return 'บันทึกไม่สำเร็จ กรุณาลองใหม่';
  }

  Future<String?> _askName(String title, {String initial = ''}) {
    final ctrl = TextEditingController(text: initial);
    return showDialog<String>(
      context: context,
      builder: (ctx) => AlertDialog(
        title: Text(title),
        content: TextField(
          controller: ctrl,
          autofocus: true,
          maxLength: 200,
          decoration: const InputDecoration(labelText: 'ชื่อ'),
          onSubmitted: (v) => Navigator.pop(ctx, v.trim()),
        ),
        actions: [
          TextButton(onPressed: () => Navigator.pop(ctx), child: const Text('ยกเลิก')),
          FilledButton(onPressed: () => Navigator.pop(ctx, ctrl.text.trim()), child: const Text('บันทึก')),
        ],
      ),
    ).then((v) => (v == null || v.isEmpty) ? null : v);
  }

  Future<bool> _confirm(String message) async {
    final ok = await showDialog<bool>(
      context: context,
      builder: (ctx) => AlertDialog(
        title: const Text('ยืนยันการลบ'),
        content: Text('$message\nการลบนี้ย้อนกลับไม่ได้'),
        actions: [
          TextButton(onPressed: () => Navigator.pop(ctx, false), child: const Text('ยกเลิก')),
          FilledButton(
            style: FilledButton.styleFrom(backgroundColor: Theme.of(context).colorScheme.error),
            onPressed: () => Navigator.pop(ctx, true),
            child: const Text('ลบ'),
          ),
        ],
      ),
    );
    return ok == true;
  }

  Future<void> _editInfo(CourseModel course) async {
    final result = await showDialog<_CourseInfo>(
      context: context,
      builder: (_) => _CourseInfoDialog(course: course),
    );
    if (result == null) return;
    await _run(
      () => ref.read(courseRepositoryProvider).updateCourse(_courseId,
          title: result.title, description: result.description, price: result.price, categoryId: result.categoryId),
      done: 'บันทึกข้อมูลคอร์สแล้ว',
    );
  }

  Future<void> _deleteCourse(CourseModel course) async {
    if (!await _confirm('ลบคอร์ส "${course.title}" พร้อมบทเรียนทั้งหมด?')) return;
    final ok = await _run(() => ref.read(courseRepositoryProvider).deleteCourse(_courseId), done: 'ลบคอร์สแล้ว');
    if (ok && mounted) context.go(RoutePaths.instructorDashboard);
  }

  @override
  Widget build(BuildContext context) {
    final courseAsync = ref.watch(editableCourseProvider(_courseId));
    final repo = ref.watch(courseRepositoryProvider);
    final course = courseAsync.valueOrNull;
    final editable = course != null && (course.status == CourseStatus.draft || course.status == CourseStatus.rejected);
    final canDelete = repo.supportsDelete;

    return Scaffold(
      appBar: AppBar(
        title: Text(course?.title ?? 'จัดหลักสูตร'),
        actions: [
          if (editable)
            IconButton(
              tooltip: 'แก้ไขข้อมูลคอร์ส',
              icon: const Icon(Icons.edit_outlined),
              onPressed: _busy ? null : () => _editInfo(course),
            ),
          if (canDelete && course?.status == CourseStatus.draft)
            IconButton(
              tooltip: 'ลบคอร์ส',
              icon: const Icon(Icons.delete_outline),
              onPressed: _busy ? null : () => _deleteCourse(course!),
            ),
        ],
      ),
      body: courseAsync.when(
        loading: () => const Center(child: CircularProgressIndicator()),
        error: (e, st) => AppErrorState(
          message: 'โหลดข้อมูลไม่สำเร็จ',
          onRetry: () => ref.invalidate(editableCourseProvider(_courseId)),
        ),
        data: (course) {
          if (course == null) return const AppErrorState(message: 'ไม่พบคอร์สนี้');
          final sections = course.sections;
          final canPublish = editable && sections.any((s) => s.lectures.isNotEmpty);
          return Column(
            children: [
              if (_busy) const LinearProgressIndicator(minHeight: 2),
              Expanded(
                child: RefreshIndicator(
                  onRefresh: () => ref.refresh(editableCourseProvider(_courseId).future),
                  child: ListView(
                    padding: const EdgeInsets.all(AppSpacing.lg),
                    children: [
                      _StatusBanner(status: course.status),
                      const SizedBox(height: AppSpacing.md),
                      if (editable) ...[
                        AppButton(
                          label: 'เพิ่ม Section',
                          icon: Icons.add,
                          variant: AppButtonVariant.secondary,
                          onPressed: _busy
                              ? null
                              : () async {
                                  final name = await _askName('เพิ่ม Section', initial: 'Section ${sections.length + 1}');
                                  if (name == null) return;
                                  await _run(() => repo.addSection(_courseId, name), done: 'เพิ่ม Section แล้ว');
                                },
                        ),
                        const SizedBox(height: AppSpacing.sm),
                      ],
                      AppButton(
                        label: 'จัดการแบบทดสอบ',
                        icon: Icons.quiz_outlined,
                        variant: AppButtonVariant.secondary,
                        onPressed: () => context.push(RoutePaths.quizEditor.replaceFirst(':courseId', _courseId)),
                      ),
                      const SizedBox(height: AppSpacing.md),
                      if (sections.isEmpty)
                        const Padding(
                          padding: EdgeInsets.all(AppSpacing.xl),
                          child: Text('ยังไม่มี Section — กด "เพิ่ม Section" เพื่อเริ่มสร้างหลักสูตร', textAlign: TextAlign.center),
                        ),
                      for (final s in sections) _sectionCard(s, editable, canDelete),
                    ],
                  ),
                ),
              ),
              Padding(
                padding: const EdgeInsets.all(AppSpacing.xl),
                child: AppButton(
                  label: 'ส่งคอร์สให้แอดมินตรวจ',
                  fullWidth: true,
                  onPressed: !canPublish || _busy
                      ? null
                      : () async {
                          final ok = await _run(() => repo.publishCourse(_courseId), done: 'ส่งตรวจแล้ว รอแอดมินอนุมัติ');
                          if (ok && context.mounted) context.go(RoutePaths.instructorDashboard);
                        },
                ),
              ),
            ],
          );
        },
      ),
    );
  }

  Widget _sectionCard(SectionModel s, bool editable, bool canDelete) {
    final repo = ref.read(courseRepositoryProvider);
    return Card(
      child: ExpansionTile(
        initiallyExpanded: true,
        title: Text(s.title),
        subtitle: Text('${s.lectures.length} บทเรียน'),
        trailing: !editable
            ? null
            : PopupMenuButton<String>(
                tooltip: 'จัดการ Section',
                onSelected: (v) async {
                  if (v == 'rename') {
                    final name = await _askName('เปลี่ยนชื่อ Section', initial: s.title);
                    if (name == null || name == s.title) return;
                    await _run(() => repo.renameSection(_courseId, s.id, name), done: 'เปลี่ยนชื่อแล้ว');
                  } else if (v == 'delete') {
                    if (!await _confirm('ลบ Section "${s.title}" และบทเรียนข้างใน ${s.lectures.length} บท?')) return;
                    await _run(() => repo.deleteSection(_courseId, s.id), done: 'ลบ Section แล้ว');
                  }
                },
                itemBuilder: (_) => [
                  const PopupMenuItem(value: 'rename', child: Text('เปลี่ยนชื่อ')),
                  if (canDelete) const PopupMenuItem(value: 'delete', child: Text('ลบ')),
                ],
              ),
        children: [
          for (final l in s.lectures)
            ListTile(
              title: Text(l.title),
              subtitle: Text(l.videoRef == null ? 'ยังไม่อัปโหลดวิดีโอ' : 'อัปโหลดแล้ว'),
              trailing: Row(
                mainAxisSize: MainAxisSize.min,
                children: [
                  if (editable)
                    IconButton(
                      tooltip: 'อัปโหลดวิดีโอ',
                      icon: const Icon(Icons.upload_file),
                      onPressed: () async {
                        await context.push(RoutePaths.uploadVideo
                            .replaceFirst(':courseId', _courseId)
                            .replaceFirst(':lectureId', l.id));
                        ref.invalidate(editableCourseProvider(_courseId));
                      },
                    ),
                  if (editable)
                    PopupMenuButton<String>(
                      tooltip: 'จัดการบทเรียน',
                      onSelected: (v) async {
                        if (v == 'rename') {
                          final name = await _askName('เปลี่ยนชื่อบทเรียน', initial: l.title);
                          if (name == null || name == l.title) return;
                          await _run(() => repo.renameLecture(_courseId, l.id, name), done: 'เปลี่ยนชื่อแล้ว');
                        } else if (v == 'delete') {
                          if (!await _confirm('ลบบทเรียน "${l.title}"?')) return;
                          await _run(() => repo.deleteLecture(_courseId, l.id), done: 'ลบบทเรียนแล้ว');
                        }
                      },
                      itemBuilder: (_) => [
                        const PopupMenuItem(value: 'rename', child: Text('เปลี่ยนชื่อ')),
                        if (canDelete) const PopupMenuItem(value: 'delete', child: Text('ลบ')),
                      ],
                    ),
                ],
              ),
            ),
          if (editable)
            Padding(
              padding: const EdgeInsets.all(AppSpacing.sm),
              child: AppButton(
                label: 'เพิ่มบทเรียน',
                icon: Icons.add,
                variant: AppButtonVariant.ghost,
                onPressed: _busy
                    ? null
                    : () async {
                        final name = await _askName('เพิ่มบทเรียน', initial: 'บทเรียนที่ ${s.lectures.length + 1}');
                        if (name == null) return;
                        await _run(() => repo.addLecture(_courseId, s.id, name), done: 'เพิ่มบทเรียนแล้ว');
                      },
              ),
            ),
        ],
      ),
    );
  }
}

class _StatusBanner extends StatelessWidget {
  final CourseStatus status;
  const _StatusBanner({required this.status});

  @override
  Widget build(BuildContext context) {
    final (text, icon) = switch (status) {
      CourseStatus.draft => ('แบบร่าง — แก้ไขได้ทั้งหมด', Icons.edit_note),
      CourseStatus.rejected => ('ถูกปฏิเสธ — แก้ไขแล้วส่งตรวจใหม่ได้', Icons.report_outlined),
      CourseStatus.pendingReview => ('รอแอดมินตรวจ — แก้ไขไม่ได้ชั่วคราว', Icons.hourglass_top),
      CourseStatus.published => ('เผยแพร่แล้ว — แก้ไขไม่ได้', Icons.public),
      CourseStatus.archived => ('เก็บถาวร', Icons.archive_outlined),
    };
    return Card(
      color: Theme.of(context).colorScheme.surfaceContainerHighest,
      child: ListTile(leading: Icon(icon), title: Text(text)),
    );
  }
}

class _CourseInfo {
  final String title;
  final String description;
  final double price;
  final String categoryId;
  const _CourseInfo(this.title, this.description, this.price, this.categoryId);
}

class _CourseInfoDialog extends ConsumerStatefulWidget {
  final CourseModel course;
  const _CourseInfoDialog({required this.course});

  @override
  ConsumerState<_CourseInfoDialog> createState() => _CourseInfoDialogState();
}

class _CourseInfoDialogState extends ConsumerState<_CourseInfoDialog> {
  late final _title = TextEditingController(text: widget.course.title);
  late final _desc = TextEditingController(text: widget.course.description);
  late final _price = TextEditingController(
      text: (widget.course.originalPrice ?? widget.course.price).toStringAsFixed(0));
  late String? _category = widget.course.categoryId.isEmpty ? null : widget.course.categoryId;
  String? _error;

  @override
  void dispose() {
    _title.dispose();
    _desc.dispose();
    _price.dispose();
    super.dispose();
  }

  void _save() {
    final title = _title.text.trim();
    final price = double.tryParse(_price.text.trim());
    if (title.length < 3) return setState(() => _error = 'ชื่อคอร์สต้องมีอย่างน้อย 3 ตัวอักษร');
    if (price == null || price < 0) return setState(() => _error = 'กรุณาระบุราคาที่ถูกต้อง');
    if (_category == null) return setState(() => _error = 'กรุณาเลือกหมวดหมู่');
    Navigator.pop(context, _CourseInfo(title, _desc.text.trim(), price, _category!));
  }

  @override
  Widget build(BuildContext context) {
    final categories = ref.watch(categoriesProvider).valueOrNull ?? const <CategoryModel>[];
    return AlertDialog(
      title: const Text('แก้ไขข้อมูลคอร์ส'),
      content: SingleChildScrollView(
        child: Column(
          mainAxisSize: MainAxisSize.min,
          children: [
            TextField(controller: _title, maxLength: 200, decoration: const InputDecoration(labelText: 'ชื่อคอร์ส')),
            TextField(controller: _desc, maxLines: 4, decoration: const InputDecoration(labelText: 'คำอธิบาย')),
            TextField(
              controller: _price,
              keyboardType: const TextInputType.numberWithOptions(decimal: true),
              decoration: const InputDecoration(labelText: 'ราคา (บาท)'),
            ),
            DropdownButtonFormField<String>(
              initialValue: categories.any((c) => c.id == _category) ? _category : null,
              decoration: const InputDecoration(labelText: 'หมวดหมู่'),
              items: [for (final c in categories) DropdownMenuItem(value: c.id, child: Text(c.name))],
              onChanged: (v) => setState(() => _category = v),
            ),
            if (_error != null)
              Padding(
                padding: const EdgeInsets.only(top: AppSpacing.sm),
                child: Text(_error!, style: TextStyle(color: Theme.of(context).colorScheme.error)),
              ),
          ],
        ),
      ),
      actions: [
        TextButton(onPressed: () => Navigator.pop(context), child: const Text('ยกเลิก')),
        FilledButton(onPressed: _save, child: const Text('บันทึก')),
      ],
    );
  }
}
