import 'package:cloud_firestore/cloud_firestore.dart';
import 'package:cloud_functions/cloud_functions.dart';
import 'package:firebase_auth/firebase_auth.dart' as fb;
import 'package:flutter_riverpod/flutter_riverpod.dart';
import '../../../../core/functions/cloud_callables.dart';
import '../../../../core/config/api_config.dart';
import '../../../../core/network/api_providers.dart';
import '../../data/certificate_repository.dart';
import '../../data/rest_certificate_repository.dart';
import '../../domain/certificate_model.dart';

/// Go + MySQL API when API_BASE_URL is defined, Firebase otherwise.
final certificateRepositoryProvider = Provider<CertificateRepository>((ref) {
  if (ref.watch(useRestBackendProvider)) {
    return RestCertificateRepository(ref.watch(apiClientProvider));
  }
  return FirebaseCertificateRepository(
    firestore: FirebaseFirestore.instance,
    auth: fb.FirebaseAuth.instance,
    functions: FirebaseFunctions.instance,
    callables: ref.watch(cloudCallablesProvider),
  );
});

final myCertificatesProvider = FutureProvider.autoDispose<List<CertificateModel>>((ref) {
  return ref.watch(certificateRepositoryProvider).getMyCertificates();
});
