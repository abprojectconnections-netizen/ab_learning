// lib/features/revenue/presentation/screens/revenue_balance_screen.dart
import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';
import '../providers/payout_providers.dart';
import '../../../../core/config/api_config.dart';
import '../../../../core/widgets/error_state.dart';
import '../../../../core/widgets/app_button.dart';
import '../../../../core/router/route_paths.dart';
import '../../../../core/theme/app_spacing.dart';
import '../../../../core/widgets/app_loading.dart';
import '../../../../core/widgets/app_page.dart';
import '../../../../core/widgets/app_section.dart';
import '../../../../core/widgets/app_stat_card.dart';
import '../../../../core/widgets/app_toast.dart';

class RevenueBalanceScreen extends ConsumerStatefulWidget {
  const RevenueBalanceScreen({super.key});
  @override
  ConsumerState<RevenueBalanceScreen> createState() => _RevenueBalanceScreenState();
}

class _RevenueBalanceScreenState extends ConsumerState<RevenueBalanceScreen> {
  bool _requesting = false;

  Future<void> _requestPayout(double balance) async {
    setState(() => _requesting = true);
    try {
      await ref.read(payoutRepositoryProvider).requestPayout(balance);
      ref.invalidate(revenueSummaryProvider);
      ref.invalidate(payoutHistoryProvider);
      if (mounted && kMockCloudFunctions) {
        AppToast.show(context, 'จำลองคำขอถอนเงินแล้ว (ยังไม่ได้บันทึกจริง)');
      } else if (mounted) {
        AppToast.show(context, 'ส่งคำขอถอนเงินแล้ว', type: AppToastType.success);
      }
    } catch (_) {
      if (mounted) {
        AppToast.show(context, 'ขอถอนเงินไม่สำเร็จ กรุณาลองใหม่', type: AppToastType.error);
      }
    } finally {
      if (mounted) setState(() => _requesting = false);
    }
  }

  @override
  Widget build(BuildContext context) {
    final balanceAsync = ref.watch(revenueSummaryProvider);
    return AppPage(
      title: 'รายได้',
      actions: [
        IconButton(
            tooltip: 'ประวัติการถอนเงิน',
            icon: const Icon(Icons.history),
            onPressed: () => context.push(RoutePaths.payoutHistory)),
      ],
      body: balanceAsync.when(
        loading: () => const AppLoading(),
        error: (e, st) => AppErrorState(message: 'โหลดยอดเงินไม่สำเร็จ', onRetry: () => ref.invalidate(revenueSummaryProvider)),
        data: (summary) {
          final balance = summary.balance;
          final minPayout = summary.minPayout;
          final canWithdraw = balance >= minPayout;
          return ListView(
            padding: const EdgeInsets.only(bottom: AppSpacing.xxxl),
            children: [
              AppStatGrid(cards: [
                AppStatCard(
                    label: 'ยอดคงเหลือที่ถอนได้', value: '฿${balance.toStringAsFixed(0)}', icon: Icons.account_balance_wallet_outlined),
                AppStatCard(
                    label: 'ยอดถอนขั้นต่ำ', value: '฿${minPayout.toStringAsFixed(0)}', icon: Icons.price_check_outlined),
              ]),
              AppSectionCard(
                title: 'ขอถอนเงิน',
                subtitle: canWithdraw
                    ? 'ระบบจะโอนยอดคงเหลือทั้งหมดเข้าบัญชีของคุณหลังผู้ดูแลระบบอนุมัติ'
                    : 'ยอดคงเหลือยังไม่ถึงขั้นต่ำ ฿${minPayout.toStringAsFixed(0)}',
                child: Wrap(spacing: AppSpacing.md, runSpacing: AppSpacing.sm, children: [
                  AppButton(
                    label: 'ขอถอนเงิน',
                    icon: Icons.payments_outlined,
                    isLoading: _requesting,
                    onPressed: (!canWithdraw || _requesting) ? null : () => _requestPayout(balance),
                  ),
                  AppButton(
                    label: 'ดูประวัติการถอนเงิน',
                    icon: Icons.history,
                    variant: AppButtonVariant.secondary,
                    onPressed: () => context.push(RoutePaths.payoutHistory),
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
