import 'package:cloud_firestore/cloud_firestore.dart';
import 'package:cloud_functions/cloud_functions.dart';
import 'package:firebase_storage/firebase_storage.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import '../../../../core/functions/cloud_callables.dart';
import '../../../../core/config/api_config.dart';
import '../../../../core/network/api_providers.dart';
import '../../../learning/data/rest_progress_repository.dart';
import '../../data/rest_video_upload_repository.dart';
import '../../data/video_upload_repository.dart';

/// Go + MySQL API when API_BASE_URL is defined, Firebase otherwise.
final videoUploadRepositoryProvider = Provider<VideoUploadRepository>((ref) {
  if (ref.watch(useRestBackendProvider)) {
    return RestVideoUploadRepository(ref.watch(apiClientProvider),
        apiBaseUrl: ref.watch(apiBaseUrlProvider));
  }
  return FirebaseVideoUploadRepository(
    firestore: FirebaseFirestore.instance,
    storage: FirebaseStorage.instance,
    functions: FirebaseFunctions.instance,
    callables: ref.watch(cloudCallablesProvider),
  );
});

typedef LessonKey = ({String courseId, String lessonId});

/// Signed playback URL for a lesson; null when the lesson has no video yet.
final videoAccessUrlProvider =
    FutureProvider.autoDispose.family<String?, LessonKey>((ref, key) async {
  if (ref.watch(useRestBackendProvider)) {
    return restLessonVideoUrl(ref.watch(apiClientProvider),
        ref.watch(apiBaseUrlProvider), key.lessonId);
  }
  try {
    return await ref
        .watch(videoUploadRepositoryProvider)
        .getVideoAccessUrl(key.courseId, key.lessonId);
  } on FirebaseFunctionsException catch (e) {
    if (e.code == 'failed-precondition') return null;
    rethrow;
  }
});
