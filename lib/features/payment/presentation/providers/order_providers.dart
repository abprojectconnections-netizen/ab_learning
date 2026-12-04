// lib/features/payment/presentation/providers/order_providers.dart
import 'package:flutter_riverpod/flutter_riverpod.dart';
import '../../../../core/functions/cloud_callables.dart';
import 'package:cloud_firestore/cloud_firestore.dart';
import 'package:cloud_functions/cloud_functions.dart';
import 'package:firebase_auth/firebase_auth.dart' as fb;
import '../../../../core/config/api_config.dart';
import '../../../../core/network/api_providers.dart';
import '../../data/firebase_order_repository.dart';
import '../../data/rest_order_repository.dart';
import '../../data/order_repository.dart';
import '../../domain/order_model.dart';

/// Go + MySQL API when API_BASE_URL is defined, Firebase otherwise.
final orderRepositoryProvider = Provider<OrderRepository>((ref) {
  if (ref.watch(useRestBackendProvider)) {
    return RestOrderRepository(ref.watch(apiClientProvider));
  }
  return FirebaseOrderRepository(
    firestore: FirebaseFirestore.instance,
    auth: fb.FirebaseAuth.instance,
    functions: FirebaseFunctions.instance,
    callables: ref.watch(cloudCallablesProvider),
  );
});

final orderByIdProvider =
    FutureProvider.autoDispose.family<OrderModel, String>((ref, orderId) {
  return ref.watch(orderRepositoryProvider).getOrderById(orderId);
});
