import 'package:cloud_firestore/cloud_firestore.dart';
import 'package:firebase_auth/firebase_auth.dart' as fb;
import 'package:flutter_riverpod/flutter_riverpod.dart';
import '../../../../core/config/api_config.dart';
import '../../../../core/network/api_providers.dart';
import '../../data/rest_job_board_repository.dart';
import '../../data/job_board_repository.dart';

/// Go + MySQL API when API_BASE_URL is defined, Firebase otherwise.
final jobBoardRepositoryProvider = Provider<JobBoardRepository>((ref) {
  if (ref.watch(useRestBackendProvider)) {
    return RestJobBoardRepository(ref.watch(apiClientProvider));
  }
  return FirebaseJobBoardRepository(
    firestore: FirebaseFirestore.instance,
    auth: fb.FirebaseAuth.instance,
  );
});

final openJobsProvider = FutureProvider.autoDispose<List<JobOpening>>(
    (ref) => ref.watch(jobBoardRepositoryProvider).openJobs());

final appliedJobIdsProvider = FutureProvider.autoDispose<Set<String>>(
    (ref) => ref.watch(jobBoardRepositoryProvider).appliedJobIds());
