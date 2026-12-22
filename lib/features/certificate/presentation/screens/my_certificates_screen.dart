import 'package:flutter/material.dart';
import '../../../../core/widgets/app_loading.dart';
import '../../../../core/widgets/app_page.dart';
import '../../../../core/widgets/app_toast.dart';
import 'package:flutter/services.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import '../providers/certificate_providers.dart';
import '../../../../core/widgets/error_state.dart';
import '../../../../core/widgets/empty_state.dart';
import '../../../../core/widgets/certificate_card.dart';
import '../../../../core/theme/app_spacing.dart';

class MyCertificatesScreen extends ConsumerWidget {
  const MyCertificatesScreen({super.key});

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final certsAsync = ref.watch(myCertificatesProvider);

    return AppPage(
      title: 'ใบประกาศนียบัตรของฉัน',
      padBody: false,body: certsAsync.when(
        loading: () => const AppLoading(),
        error: (e, st) => AppErrorState(
            message: 'โหลดใบประกาศไม่สำเร็จ',
            onRetry: () => ref.invalidate(myCertificatesProvider)),
        data: (certs) => certs.isEmpty
          ? const AppEmptyState(message: 'ยังไม่มีใบประกาศนียบัตร เรียนให้จบคอร์ส 100% และผ่าน Quiz เพื่อรับใบนี้')
          : ListView.builder(
              padding: AppPage.padding(context),
              itemCount: certs.length,
              itemBuilder: (c, i) {
                final cert = certs[i];
                return Padding(
                  padding: const EdgeInsets.only(bottom: AppSpacing.md),
                  child: CertificateCard(
                    courseTitle: cert.courseTitle,
                    learnerName: cert.learnerName,
                    issuedAt: cert.issuedAt,
                    verificationCode: cert.verificationCode,
                    state: CertificateCardState.ready,
                    // PDF export is not implemented; share the verifiable code.
                    actionLabel: 'คัดลอกรหัสตรวจสอบ',
                    actionIcon: Icons.copy_outlined,
                    onDownload: () async {
                      await Clipboard.setData(ClipboardData(text: cert.verificationCode));
                      if (context.mounted) {
                        AppToast.show(context, 'คัดลอกรหัสตรวจสอบแล้ว');
                      }
                    },
                  ),
                );
              },
            ),
      ),
    );
  }
}