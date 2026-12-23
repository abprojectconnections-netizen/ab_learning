// lib/features/report/presentation/report_dialog.dart
import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../../core/network/api_exception.dart';
import '../../../core/theme/app_colors.dart';
import '../../../core/theme/app_spacing.dart';
import '../../../core/theme/app_text_styles.dart';
import '../../../core/widgets/app_modal.dart';
import '../../../core/widgets/app_toast.dart';
import '../data/report_repository.dart';

const reportReasons = ['สแปมหรือโฆษณา', 'ถ้อยคำไม่สุภาพหรือคุกคาม', 'ข้อมูลผิดหรือทำให้เข้าใจผิด', 'ละเมิดลิขสิทธิ์', 'อื่น ๆ'];

/// Asks why, files the report and shows the outcome as a toast.
Future<void> showReportDialog(BuildContext context, ReportTarget target, String id) async {
  final messenger = ScaffoldMessenger.of(context);
  final created = await showDialog<bool>(context: context, builder: (_) => _ReportDialog(target: target, id: id));
  if (created == null) return;
  AppToast.showOn(
    messenger,
    created ? 'ส่งรายงานแล้ว ทีมผู้ดูแลจะตรวจสอบและแจ้งผลให้ทราบ' : 'คุณรายงาน${target.label}นี้ไว้แล้ว ทีมผู้ดูแลกำลังตรวจสอบ',
    type: AppToastType.success,
  );
}

/// The flag button used next to reportable content.
class ReportButton extends StatelessWidget {
  final ReportTarget target;
  final String id;
  final Color? color;
  const ReportButton({super.key, required this.target, required this.id, this.color});

  @override
  Widget build(BuildContext context) => IconButton(
        tooltip: 'รายงาน${target.label}',
        icon: Icon(Icons.flag_outlined, color: color ?? AppColors.gray500),
        onPressed: () => showReportDialog(context, target, id),
      );
}

class _ReportDialog extends ConsumerStatefulWidget {
  final ReportTarget target;
  final String id;
  const _ReportDialog({required this.target, required this.id});
  @override
  ConsumerState<_ReportDialog> createState() => _ReportDialogState();
}

class _ReportDialogState extends ConsumerState<_ReportDialog> {
  String? _reason;
  final _detail = TextEditingController();
  bool _sending = false;
  String? _error;

  @override
  void dispose() {
    _detail.dispose();
    super.dispose();
  }

  Future<void> _send() async {
    final detail = _detail.text.trim();
    if (_reason == null) {
      setState(() => _error = 'กรุณาเลือกเหตุผล');
      return;
    }
    if (_reason == reportReasons.last && detail.length < 3) {
      setState(() => _error = 'กรุณาอธิบายเพิ่มเติมอย่างน้อย 3 ตัวอักษร');
      return;
    }
    setState(() {
      _sending = true;
      _error = null;
    });
    try {
      final reason = detail.isEmpty ? _reason! : '${_reason!}: $detail';
      final created = await ref.read(reportRepositoryProvider).report(widget.target, widget.id, reason);
      if (mounted) Navigator.pop(context, created);
    } catch (e) {
      if (!mounted) return;
      setState(() {
        _sending = false;
        _error = e is ApiException && e.statusCode == 404
            ? 'ไม่พบ${widget.target.label}นี้ อาจถูกลบไปแล้ว'
            : 'ส่งรายงานไม่สำเร็จ ลองอีกครั้ง';
      });
    }
  }

  @override
  Widget build(BuildContext context) {
    return AlertDialog(
      title: Text('รายงาน${widget.target.label}', style: AppTextStyles.h3),
      content: SizedBox(
        width: 440,
        child: SingleChildScrollView(
          child: Column(mainAxisSize: MainAxisSize.min, crossAxisAlignment: CrossAxisAlignment.start, children: [
            const Text('ผู้ดูแลระบบจะเห็นรายงานนี้ ผู้ที่ถูกรายงานจะไม่เห็นชื่อของคุณ'),
            const SizedBox(height: AppSpacing.sm),
            Wrap(spacing: AppSpacing.sm, runSpacing: AppSpacing.xs, children: [
              for (final r in reportReasons)
                ChoiceChip(label: Text(r), selected: _reason == r, onSelected: (_) => setState(() => _reason = r)),
            ]),
            const SizedBox(height: AppSpacing.sm),
            TextField(
              controller: _detail,
              maxLength: 300,
              maxLines: 3,
              decoration: const InputDecoration(labelText: 'รายละเอียดเพิ่มเติม'),
            ),
            if (_error != null) Text(_error!, style: const TextStyle(color: AppColors.danger)),
          ]),
        ),
      ),
      actions: AppModal.actions(
        confirmLabel: 'ส่งรายงาน',
        isLoading: _sending,
        onConfirm: _sending ? null : _send,
        onCancel: () => Navigator.pop(context),
      ),
    );
  }
}
