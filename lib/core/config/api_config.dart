import 'package:flutter_riverpod/flutter_riverpod.dart';

/// Base URL of the AB Learning REST API (host only, e.g. https://api.example.com).
/// Supplied per environment with --dart-define=API_BASE_URL=...
///
/// When it is empty the app keeps using Firebase, so the REST backend can be
/// adopted one environment at a time.
const String kApiBaseUrl = String.fromEnvironment('API_BASE_URL');

final apiBaseUrlProvider = Provider<String>((ref) => kApiBaseUrl);

/// True when the app should talk to the Go + MySQL API instead of Firebase.
final useRestBackendProvider =
    Provider<bool>((ref) => ref.watch(apiBaseUrlProvider).trim().isNotEmpty);

/// How users sign in when the REST backend is used:
///   * empty / "api": email + password checked by the API (MySQL).
///   * "firebase": Firebase Authentication, then the ID token is exchanged
///     for an API session (POST /api/v1/auth/firebase). Roles stay in MySQL.
/// Supplied with --dart-define=AUTH_PROVIDER=firebase.
const String kAuthProvider = String.fromEnvironment('AUTH_PROVIDER');

/// Build environment (--dart-define=ENV=dev|test|staging|production).
const String kAppEnv = String.fromEnvironment('ENV', defaultValue: 'dev');

/// Staging builds opt in with --dart-define=SANDBOX_PAY=true, matching the
/// API's SANDBOX_PAY_ENABLED=true (never in production).
const bool kSandboxPay = bool.fromEnvironment('SANDBOX_PAY');

/// Local/test builds against the Go API can finish a checkout with the API's
/// sandbox payment simulator (POST /api/v1/sandbox/orders/{id}/pay). The API
/// offers it with APP_ENV dev/test, or staging with SANDBOX_PAY_ENABLED=true,
/// and PAYMENT_PROVIDER=sandbox.
final sandboxPaymentsProvider = Provider<bool>((ref) =>
    ref.watch(useRestBackendProvider) &&
    (kAppEnv == 'dev' || kAppEnv == 'test' || (kAppEnv == 'staging' && kSandboxPay)));

final useFirebaseLoginProvider = Provider<bool>((ref) =>
    ref.watch(useRestBackendProvider) &&
    kAuthProvider.trim().toLowerCase() == 'firebase');

/// TEST deployments without Cloud Functions (e.g. Firebase Spark plan): the
/// screens that normally call a function compute the same result from the
/// Firestore data the user may read, and actions are simulated in memory
/// only. Every such screen shows a "simulation mode" banner.
/// Supplied with --dart-define=MOCK_CLOUD_FUNCTIONS=true. Never in production.
const bool kMockCloudFunctions = bool.fromEnvironment('MOCK_CLOUD_FUNCTIONS');
