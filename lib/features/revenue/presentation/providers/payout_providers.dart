// lib/features/revenue/presentation/providers/payout_providers.dart
import 'package:cloud_firestore/cloud_firestore.dart';
import 'package:cloud_functions/cloud_functions.dart';
import 'package:firebase_auth/firebase_auth.dart' as fb;
import 'package:flutter_riverpod/flutter_riverpod.dart';
import '../../../../core/config/api_config.dart';
import '../../../../core/network/api_providers.dart';
import '../../data/mock_functions_payout_repository.dart';
import '../../data/payout_repository.dart';
import '../../data/rest_payout_repository.dart';
import '../../domain/payout_model.dart';

/// Go + MySQL API when API_BASE_URL is defined, Firebase otherwise.
final payoutRepositoryProvider = Provider<PayoutRepository>((ref) {
  if (ref.watch(useRestBackendProvider)) {
    return RestPayoutRepository(ref.watch(apiClientProvider));
  }
  final firebase = FirebasePayoutRepository(
    firestore: FirebaseFirestore.instance,
    auth: fb.FirebaseAuth.instance,
    functions: FirebaseFunctions.instance,
  );
  if (kMockCloudFunctions) {
    return MockFunctionsPayoutRepository(
      firestore: FirebaseFirestore.instance,
      auth: fb.FirebaseAuth.instance,
      firestoreReads: firebase,
    );
  }
  return firebase;
});

final revenueSummaryProvider = FutureProvider.autoDispose<RevenueSummary>((ref) {
  return ref.watch(payoutRepositoryProvider).getSummary();
});

final payoutHistoryProvider = FutureProvider.autoDispose<List<PayoutModel>>((ref) {
  return ref.watch(payoutRepositoryProvider).getPayoutHistory();
});

final salesRecordsProvider = FutureProvider.autoDispose<List<SalesRecord>>((ref) {
  return ref.watch(payoutRepositoryProvider).getSalesRecords();
});
