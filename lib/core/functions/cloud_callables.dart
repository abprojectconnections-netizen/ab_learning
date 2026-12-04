// lib/core/functions/cloud_callables.dart
import 'package:cloud_firestore/cloud_firestore.dart';
import 'package:cloud_functions/cloud_functions.dart';
import 'package:firebase_auth/firebase_auth.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../config/api_config.dart';
import 'mock_cloud_callables.dart';

/// Calls a Cloud Function by name. Repositories use this instead of
/// FirebaseFunctions directly so TEST deployments without Cloud Functions can
/// swap in [MockCloudCallables] (see mock_cloud_callables.dart).
abstract class CloudCallables {
  /// Returns the function's result map (empty when it returns nothing).
  /// Errors are thrown as [FirebaseFunctionsException], as the real SDK does.
  Future<Map<Object?, Object?>> call(String name, [Object? data]);
}

class FirebaseCloudCallables implements CloudCallables {
  FirebaseCloudCallables(this._functions);

  final FirebaseFunctions _functions;

  @override
  Future<Map<Object?, Object?>> call(String name, [Object? data]) async {
    final response = await _functions.httpsCallable(name).call<Object?>(data);
    final result = response.data;
    return result is Map ? Map<Object?, Object?>.from(result) : const {};
  }
}

/// Real Cloud Functions, or the in-browser simulation when the build sets
/// MOCK_CLOUD_FUNCTIONS=true (TEST deployments without Functions only).
final cloudCallablesProvider = Provider<CloudCallables>((ref) {
  if (kMockCloudFunctions) {
    return MockCloudCallables(
        firestore: FirebaseFirestore.instance, auth: FirebaseAuth.instance);
  }
  return FirebaseCloudCallables(FirebaseFunctions.instance);
});
