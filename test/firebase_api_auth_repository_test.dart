import 'dart:convert';

import 'package:ab_learning/core/network/api_client.dart';
import 'package:ab_learning/core/network/api_exception.dart';
import 'package:ab_learning/core/network/api_providers.dart';
import 'package:ab_learning/features/auth/data/firebase_api_auth_repository.dart';
import 'package:ab_learning/features/auth/data/rest_auth_repository.dart';
import 'package:ab_learning/features/auth/domain/auth_failure.dart';
import 'package:ab_learning/features/auth/domain/user_model.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:http/http.dart' as http;
import 'package:http/testing.dart';

import 'support/fake_token_storage.dart';

class FakeFirebase implements FirebaseCredentials {
  String token = 'firebase-id-token';
  AuthFailure? failure;
  final List<String> calls = [];

  @override
  Future<String> signIn(String email, String password) async {
    calls.add('signIn:$email');
    if (failure != null) throw failure!;
    return token;
  }

  @override
  Future<String> register(
      String email, String password, String? displayName) async {
    calls.add('register:$email:$displayName');
    return token;
  }

  @override
  Future<void> sendEmailVerification() async => calls.add('verify');

  @override
  Future<void> sendPasswordReset(String email) async =>
      calls.add('reset:$email');

  @override
  Future<void> signOut() async => calls.add('signOut');
}

http.Response jsonResponse(Object body, [int status = 200]) => http.Response(
      jsonEncode(body),
      status,
      headers: {'content-type': 'application/json; charset=utf-8'},
    );

Map<String, dynamic> session(String role) => {
      'access_token': 'access-1',
      'refresh_token': 'refresh-1',
      'user': {
        'id': 9,
        'email': 'admin@ablearning.co',
        'role': role,
        'first_name': 'Demo',
        'last_name': 'Admin',
        'avatar_url': '',
        'instructor_verified': false,
      },
    };

class Harness {
  Harness(Future<http.Response> Function(http.Request request) handler)
      : tokens = FakeTokenStorage(),
        events = SessionEvents(),
        firebase = FakeFirebase() {
    api = ApiClient(
      baseUrl: 'https://api.example.test',
      tokenStorage: tokens,
      client: MockClient((request) async {
        requests.add(request);
        return handler(request);
      }),
      onSessionExpired: events.notifyExpired,
    );
    rest = RestAuthRepository(api, tokens, sessionExpired: events.expired);
    repo = FirebaseApiAuthRepository(firebase, rest);
  }

  final FakeTokenStorage tokens;
  final SessionEvents events;
  final FakeFirebase firebase;
  final List<http.Request> requests = [];
  late final ApiClient api;
  late final RestAuthRepository rest;
  late final FirebaseApiAuthRepository repo;

  void dispose() {
    rest.dispose();
    events.dispose();
    api.close();
  }
}

void main() {
  test('signs in with Firebase, exchanges the token and uses the API role',
      () async {
    final h = Harness((r) async => jsonResponse(session('ADMIN')));
    addTearDown(h.dispose);

    final user = await h.repo
        .signIn(email: ' admin@ablearning.co ', password: 'Password123!');

    expect(user.role, UserRoleType.admin);
    expect(user.uid, '9');
    expect(h.firebase.calls, ['signIn:admin@ablearning.co']);
    expect(h.requests.single.url.path, '/api/v1/auth/firebase');
    expect(h.requests.single.headers.containsKey('Authorization'), isFalse);
    expect(jsonDecode(h.requests.single.body), {'id_token': 'firebase-id-token'});
    expect(h.tokens.access, 'access-1');
    expect(h.tokens.refresh, 'refresh-1');
  });

  test('a Firebase error stops before calling the API', () async {
    final h = Harness((r) async => jsonResponse(session('ADMIN')));
    addTearDown(h.dispose);
    h.firebase.failure = FirebaseAuthCredentials.firebaseFailureFor(
        'invalid-credential');

    await expectLater(
      h.repo.signIn(email: 'a@x.test', password: 'wrong'),
      throwsA(isA<AuthFailure>()
          .having((f) => f.message, 'message', 'อีเมลหรือรหัสผ่านไม่ถูกต้อง')),
    );
    expect(h.requests, isEmpty);
    expect(h.tokens.access, isNull);
  });

  test('unverified email: sends verification, signs out of Firebase', () async {
    final h = Harness(
        (r) async => jsonResponse({'error': 'email is not verified'}, 403));
    addTearDown(h.dispose);

    await expectLater(
      h.repo.signIn(email: 'admin@ablearning.co', password: 'Password123!'),
      throwsA(isA<AuthFailure>()
          .having((f) => f.code, 'code', 'email-not-verified')),
    );
    expect(h.firebase.calls, containsAllInOrder(['verify', 'signOut']));
    expect(h.tokens.access, isNull);
  });

  test('API unreachable becomes a clear failure and signs out of Firebase',
      () async {
    final h = Harness((r) async => throw http.ClientException('refused'));
    addTearDown(h.dispose);

    await expectLater(
      h.repo.signIn(email: 'a@x.test', password: 'Password123!'),
      throwsA(
          isA<AuthFailure>().having((f) => f.code, 'code', 'api-unreachable')),
    );
    expect(h.firebase.calls.last, 'signOut');
  });

  test('register creates the Firebase user and sends names to the API',
      () async {
    final h = Harness((r) async => jsonResponse(session('LEARNER'), 200));
    addTearDown(h.dispose);

    final user = await h.repo.register(
        email: 'new@x.test',
        password: 'Password123!',
        firstName: 'Somchai',
        lastName: 'Jaidee');

    expect(user.role, UserRoleType.learner);
    expect(h.firebase.calls.first, 'register:new@x.test:Somchai Jaidee');
    expect(jsonDecode(h.requests.single.body), {
      'id_token': 'firebase-id-token',
      'first_name': 'Somchai',
      'last_name': 'Jaidee',
    });
  });

  test('sign out ends the API session and the Firebase session', () async {
    final h = Harness((r) async => r.url.path == '/api/v1/auth/logout'
        ? http.Response('', 204)
        : jsonResponse(session('LEARNER')));
    addTearDown(h.dispose);
    await h.repo.signIn(email: 'a@x.test', password: 'Password123!');

    await h.repo.signOut();

    expect(h.requests.last.url.path, '/api/v1/auth/logout');
    expect(h.tokens.access, isNull);
    expect(h.firebase.calls.last, 'signOut');
  });

  test('password reset goes through Firebase', () async {
    final h = Harness((r) async => jsonResponse({}));
    addTearDown(h.dispose);
    await h.repo.sendPasswordReset(' a@x.test ');
    expect(h.firebase.calls, ['reset:a@x.test']);
    expect(h.requests, isEmpty);
  });

  group('apiFailureFor', () {
    AuthFailure map(int status, String message) =>
        FirebaseApiAuthRepository.apiFailureFor(
            ApiException(statusCode: status, message: message));

    test('maps every API status to a distinct code', () {
      expect(map(403, 'email is not verified').code, 'email-not-verified');
      expect(map(403, 'account is suspended or deactivated').code,
          'account-inactive');
      expect(map(409, 'x').code, 'link-conflict');
      expect(map(401, 'x').code, 'invalid-firebase-token');
      expect(map(422, 'x').code, 'no-email');
      expect(map(503, 'x').code, 'firebase-disabled');
      expect(map(500, 'x').message, contains('500'));
    });
  });

  test('firebaseFailureFor keeps unknown codes visible', () {
    final f = FirebaseAuthCredentials.firebaseFailureFor('something-new');
    expect(f.code, 'something-new');
    expect(f.message, contains('something-new'));
    expect(
        FirebaseAuthCredentials.firebaseFailureFor('operation-not-allowed')
            .message,
        contains('Firebase Console'));
  });
}
