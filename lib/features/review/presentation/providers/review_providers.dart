import 'package:cloud_firestore/cloud_firestore.dart';
import 'package:firebase_auth/firebase_auth.dart' as fb;
import 'package:flutter_riverpod/flutter_riverpod.dart';
import '../../../../core/config/api_config.dart';
import '../../../../core/network/api_providers.dart';
import '../../data/rest_review_repository.dart';
import '../../data/review_repository.dart';
import '../../domain/review_model.dart';

/// Go + MySQL API when API_BASE_URL is defined, Firebase otherwise.
final reviewRepositoryProvider = Provider<ReviewRepository>((ref) {
  if (ref.watch(useRestBackendProvider)) {
    return RestReviewRepository(ref.watch(apiClientProvider));
  }
  return FirebaseReviewRepository(
    firestore: FirebaseFirestore.instance,
    auth: fb.FirebaseAuth.instance,
  );
});

final courseReviewsProvider =
    FutureProvider.autoDispose.family<List<ReviewModel>, String>((ref, courseId) {
  return ref.watch(reviewRepositoryProvider).getReviews(courseId);
});
