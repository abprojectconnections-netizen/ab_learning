import 'dart:convert';
import 'dart:typed_data';

import 'package:ab_learning/core/network/api_client.dart';
import 'package:ab_learning/features/profile/data/profile_repository.dart';
import 'package:ab_learning/features/profile/data/rest_profile_repository.dart';
import 'package:ab_learning/features/review/data/rest_review_repository.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:http/http.dart' as http;
import 'package:http/testing.dart';

import 'support/fake_token_storage.dart';

http.Response json(Object body, [int status = 200]) => http.Response(
      jsonEncode(body),
      status,
      headers: {'content-type': 'application/json; charset=utf-8'},
    );

(ApiClient, List<http.BaseRequest>, List<String>) client(
    Future<http.Response> Function(http.Request) handler) {
  final log = <http.BaseRequest>[];
  final bodies = <String>[];
  return (
    ApiClient(
      baseUrl: 'https://api.example.test',
      tokenStorage: FakeTokenStorage()..access = 'tok',
      client: MockClient((r) async {
        log.add(r);
        // Multipart bodies are binary; only JSON bodies are recorded as text.
        bodies.add((r.headers['content-type'] ?? '').startsWith('multipart/')
            ? ''
            : r.body);
        return handler(r);
      }),
    ),
    log,
    bodies
  );
}

final me = {
  'id': 7,
  'email': 'ada@example.test',
  'role': 'LEARNER',
  'first_name': 'Ada',
  'last_name': 'Lee',
  'avatar_url': '/uploads/images/abc.png',
  'bio': 'Hi',
};

void main() {
  group('RestReviewRepository', () {
    test('lists reviews publicly', () async {
      final (api, log, _) = client((r) async => json({
            'rating_avg': 4.5,
            'rating_count': 1,
            'items': [
              {
                'id': 3,
                'rating': 5,
                'comment': 'Great',
                'reviewer_name': 'Ada L.',
                'created_at': '2026-11-30T10:00:00Z',
              },
            ],
          }));
      final list = await RestReviewRepository(api).getReviews('9');
      expect(log.single.url.path, '/api/v1/courses/9/reviews');
      expect(log.single.headers.containsKey('Authorization'), isFalse);
      expect(list.single.userName, 'Ada L.');
      expect(list.single.rating, 5);
    });

    test('submits my review with PUT and validates the rating', () async {
      final (api, log, bodies) = client((r) async => json({'id': 3}));
      final repo = RestReviewRepository(api);
      await repo.submitReview(courseId: '9', rating: 4, comment: ' Good ');
      expect(log.single.method, 'PUT');
      expect(log.single.url.path, '/api/v1/courses/9/reviews/me');
      expect(jsonDecode(bodies.single), {'rating': 4, 'comment': 'Good'});
      expect(() => repo.submitReview(courseId: '9', rating: 6, comment: ''),
          throwsArgumentError);
    });
  });

  group('RestProfileRepository', () {
    test('maps /me and resolves the avatar against the API', () async {
      final (api, _, _) = client((r) async => json(me));
      final p = await RestProfileRepository(api,
              apiBaseUrl: 'https://api.example.test')
          .getMyProfile();
      expect(p.uid, '7');
      expect(p.displayName, 'Ada Lee');
      expect(p.photoUrl, 'https://api.example.test/uploads/images/abc.png');
      expect(p.bio, 'Hi');
    });

    test('splits the display name and never sends a photo url', () async {
      final (api, log, bodies) = client((r) async => json(me));
      await RestProfileRepository(api, apiBaseUrl: 'https://api.example.test')
          .updateMyProfile(
              displayName: ' Ada  Lovelace King ',
              bio: ' New bio ',
              photoUrl: 'https://evil.test/x.png');
      expect(log.single.method, 'PUT');
      expect(jsonDecode(bodies.single), {
        'first_name': 'Ada',
        'last_name': 'Lovelace King',
        'bio': 'New bio',
      });
    });

    test('a one-word name keeps the stored last name', () async {
      final (api, log, bodies) = client((r) async => json(me));
      await RestProfileRepository(api, apiBaseUrl: 'https://api.example.test')
          .updateMyProfile(displayName: 'Ada');
      expect(log.first.method, 'GET');
      expect(jsonDecode(bodies.last),
          {'first_name': 'Ada', 'last_name': 'Lee'});
    });

    test('avatar upload is multipart and size-limited', () async {
      final (api, log, _) = client(
          (r) async => json({'avatar_url': '/uploads/images/new.png'}));
      final repo =
          RestProfileRepository(api, apiBaseUrl: 'https://api.example.test');
      final url = await repo.uploadAvatar(
          Uint8List.fromList([137, 80, 78, 71]), 'image/png');
      expect(url, 'https://api.example.test/uploads/images/new.png');
      final r = log.single;
      expect(r.url.path, '/api/v1/me/avatar');
      expect(r.headers['Authorization'], 'Bearer tok');
      expect(r.headers['content-type'], startsWith('multipart/form-data'));
      expect(() => repo.uploadAvatar(Uint8List(5 * 1024 * 1024), 'image/png'),
          throwsArgumentError);
    });

    test('account deletion is reported as not available', () async {
      final (api, log, _) = client((r) async => json({}));
      await expectLater(
          RestProfileRepository(api, apiBaseUrl: 'https://api.example.test')
              .deleteMyAccount(),
          throwsA(isA<AccountDeletionBlocked>()));
      expect(log, isEmpty);
    });
  });
}
