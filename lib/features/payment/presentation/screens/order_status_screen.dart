// lib/features/payment/presentation/screens/order_status_screen.dart
import 'dart:async';
import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';
import '../../../../core/router/route_paths.dart';
import '../providers/order_providers.dart';
import '../../../../core/config/api_config.dart';
import '../../../../core/network/api_exception.dart';
import '../../domain/order_model.dart';
import '../../../../core/widgets/error_state.dart';
import '../../../../core/widgets/status_badge.dart';
import '../../../../core/theme/app_spacing.dart';
import '../../../../core/theme/app_text_styles.dart';

class OrderStatusScreen extends ConsumerStatefulWidget {
  final String orderId;
  const OrderStatusScreen({super.key, required this.orderId});

  @override
  ConsumerState<OrderStatusScreen> createState() => _OrderStatusScreenState();
}

class _OrderStatusScreenState extends ConsumerState<OrderStatusScreen> {
  Timer? _poller;

  @override
  void initState() {
    super.initState();
    // The payment webhook completes asynchronously; poll while pending.
    _poller = Timer.periodic(const Duration(seconds: 3), (_) {
      final status = ref.read(orderByIdProvider(widget.orderId)).valueOrNull?.status;
      if (status != null && status != OrderStatus.pending) {
        _poller?.cancel();
        return;
      }
      ref.invalidate(orderByIdProvider(widget.orderId));
    });
  }

  @override
  void dispose() {
    _poller?.cancel();
    super.dispose();
  }

  bool _paying = false;

  Future<void> _simulate(bool succeed) async {
    setState(() => _paying = true);
    String message;
    try {
      await ref
          .read(orderRepositoryProvider)
          .simulateSandboxPayment(widget.orderId, succeed: succeed);
      ref.invalidate(orderByIdProvider(widget.orderId));
      message = succeed ? 'ชำระเงินสำเร็จ (Sandbox) ลงทะเบียนคอร์สแล้ว' : 'บันทึกการชำระเงินไม่สำเร็จ (Sandbox) แล้ว';
    } on ApiException catch (e) {
      message = switch (e.statusCode) {
        404 => 'ไม่มีรายการรอชำระสำหรับคำสั่งซื้อนี้',
        409 => 'API ไม่ได้ใช้ PAYMENT_PROVIDER=sandbox',
        _ => 'ทำรายการไม่สำเร็จ (HTTP ${e.statusCode})',
      };
    } catch (_) {
      message = 'ทำรายการไม่สำเร็จ กรุณาลองใหม่';
    }
    if (!mounted) return;
    setState(() => _paying = false);
    ScaffoldMessenger.of(context).showSnackBar(SnackBar(content: Text(message)));
  }

  @override
  Widget build(BuildContext context) {
    final orderId = widget.orderId;
    final orderAsync = ref.watch(orderByIdProvider(orderId));
    return Scaffold(
      appBar: AppBar(title: const Text('สถานะคำสั่งซื้อ')),
      body: orderAsync.when(
        loading: () => const Center(child: CircularProgressIndicator()),
        error: (e, st) => AppErrorState(
            message: 'โหลดสถานะไม่สำเร็จ',
            onRetry: () => ref.invalidate(orderByIdProvider(orderId))),
        data: (order) {
          final (icon, statusKind) = switch (order.status) {
            OrderStatus.pending => (Icons.hourglass_top, StatusKind.pending),
            OrderStatus.paid => (Icons.check_circle, StatusKind.paid),
            OrderStatus.failed => (Icons.error, StatusKind.failed),
            OrderStatus.cancelled => (Icons.cancel, StatusKind.failed),
            OrderStatus.refunded => (Icons.undo, StatusKind.refunded),
          };
          return Center(
            child: Padding(
              padding: const EdgeInsets.all(AppSpacing.xl),
              child: Column(
                mainAxisSize: MainAxisSize.min,
                children: [
                  Icon(icon, size: 64, color: Colors.blueAccent),
                  const SizedBox(height: AppSpacing.md),
                  Text('คำสั่งซื้อ #${order.id}', style: AppTextStyles.h3),
                  const SizedBox(height: AppSpacing.sm),
                  StatusBadge(kind: statusKind),
                  if (order.status == OrderStatus.pending && ref.watch(sandboxPaymentsProvider)) ...[
                    const SizedBox(height: AppSpacing.lg),
                    const Text('Sandbox: เลือกผลการชำระเงิน (ไม่มีเงินจริง)'),
                    const SizedBox(height: AppSpacing.sm),
                    Wrap(spacing: AppSpacing.sm, children: [
                      FilledButton.icon(
                          onPressed: _paying ? null : () => _simulate(true),
                          icon: const Icon(Icons.check),
                          label: const Text('ชำระเงินสำเร็จ (Sandbox)')),
                      OutlinedButton(
                          onPressed: _paying ? null : () => _simulate(false),
                          child: const Text('ชำระเงินไม่สำเร็จ')),
                    ]),
                  ],
                  if (order.status == OrderStatus.paid) ...[
                    const SizedBox(height: AppSpacing.lg),
                    FilledButton.icon(
                        onPressed: () => context.go(RoutePaths.myCourses),
                        icon: const Icon(Icons.play_circle_outline),
                        label: const Text('ไปที่การเรียนของฉัน')),
                  ] else if (order.status != OrderStatus.pending) ...[
                    const SizedBox(height: AppSpacing.lg),
                    OutlinedButton(
                        onPressed: () => context.go(RoutePaths.home),
                        child: const Text('กลับไปเลือกคอร์ส')),
                  ],
                ],
              ),
            ),
          );
        },
      ),
    );
  }
}
