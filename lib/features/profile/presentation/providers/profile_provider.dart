import 'package:cloud_firestore/cloud_firestore.dart';
import 'package:cloud_functions/cloud_functions.dart';
import 'package:firebase_auth/firebase_auth.dart' as fb;
import 'package:firebase_storage/firebase_storage.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import '../../../../core/functions/cloud_callables.dart';
import '../../../../core/config/api_config.dart';
import '../../../../core/network/api_providers.dart';
import '../../data/rest_profile_repository.dart';
import '../../data/profile_repository.dart';

/// Go + MySQL API when API_BASE_URL is defined, Firebase otherwise.
final profileRepositoryProvider = Provider<ProfileRepository>((ref) {
  if (ref.watch(useRestBackendProvider)) {
    return RestProfileRepository(ref.watch(apiClientProvider),
        apiBaseUrl: ref.watch(apiBaseUrlProvider));
  }
  return FirebaseProfileRepository(
    firestore: FirebaseFirestore.instance,
    auth: fb.FirebaseAuth.instance,
    storage: FirebaseStorage.instance,
    functions: FirebaseFunctions.instance,
    callables: ref.watch(cloudCallablesProvider),
  );
});

final myProfileProvider = FutureProvider.autoDispose<UserProfile>((ref) {
  return ref.watch(profileRepositoryProvider).getMyProfile();
});
