import 'dart:convert';

import 'package:ab_learning/core/network/api_client.dart';
import 'package:ab_learning/core/network/api_exception.dart';
import 'package:ab_learning/features/learning/data/rest_progress_repository.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:http/http.dart' as http;
import 'package:http/testing.dart';

import 'support/fake_token_storage.dart';

http.Response json(Object body, [int status = 200]) => http.Response(
      jsonEncode(body),
      status,
      headers: {'content-type': 'application/json; charset=utf-8'},
    );

(ApiClient, List<http.Request>) client(
    Future<http.Response> Function(http.Request) handler) {
  final log = <http.Request>[];
  return (
    ApiClient(
      baseUrl: 'https://api.example.test',
      tokenStorage: FakeTokenStorage()..access = 'tok',
      client: MockClient((r) async {
        log.add(r);
        return handler(r);
      }),
    ),
    log
  );
}

void main() {
  test('course progress maps completed lessons and resume point', () async {
    final (api, log) = client((r) async => json({
          'course_id': 3,
          'enrollment_id': 9,
          'progress': 66.67,
          'status': 'in_progress',
          'last_lesson_id': 11,
          'completed_lesson_ids': [10, 12],
        }));

    final p = await RestProgressRepository(api).getProgress('3');

    expect(log.single.url.path, '/api/v1/me/courses/3/progress');
    expect(p.completedLectureIds, ['10', '12']);
    expect(p.lastWatchedLectureId, '11');
    expect(p.percentComplete, closeTo(66.67, 0.001));
  });

  test('not enrolled means empty progress, other errors propagate', () async {
    final (api404, _) =
        client((r) async => json({'error': 'not enrolled'}, 404));
    final empty = await RestProgressRepository(api404).getProgress('3');
    expect(empty.completedLectureIds, isEmpty);
    expect(empty.percentComplete, 0);

    final (api500, _) = client((r) async => json({'error': 'boom'}, 500));
    await expectLater(RestProgressRepository(api500).getProgress('3'),
        throwsA(isA<ApiException>()));
  });

  test('my courses map to summaries', () async {
    final (api, _) = client((r) async => json([
          {'id': 3, 'title': 'Go', 'thumbnail_url': '/uploads/images/a.png', 'progress': 50},
          {'id': 4, 'title': 'SQL', 'progress': 0},
        ]));
    final list = await RestProgressRepository(api).getMyEnrolledCourses();
    expect(list.map((c) => c.courseId), ['3', '4']);
    expect(list[0].percentComplete, 50);
    expect(list[1].thumbnailUrl, '');
  });

  test('marking a lesson posts completed or in_progress', () async {
    final (api, log) = client((r) async => json({'lesson': {}}));
    final repo = RestProgressRepository(api);
    await repo.updateLastWatched('3', '10', 100);
    await repo.updateLastWatched('3', '11', 40);
    expect(log[0].url.path, '/api/v1/lessons/10/progress');
    expect(jsonDecode(log[0].body)['status'], 'completed');
    expect(jsonDecode(log[1].body)['status'], 'in_progress');
    expect(() => repo.updateLastWatched('3', 'abc', 100), throwsArgumentError);
  });

  test('lesson video url is resolved against the API base', () async {
    final (api, log) = client((r) async =>
        json({'id': 10, 'video_url': '/uploads/videos/a.mp4'}));
    expect(await restLessonVideoUrl(api, 'https://api.example.test', '10'),
        'https://api.example.test/uploads/videos/a.mp4');
    expect(log.single.url.path, '/api/v1/lessons/10');
    expect(log.single.headers['Authorization'], 'Bearer tok');
  });

  test('missing or unsafe video urls give null', () async {
    for (final body in [
      {'id': 10},
      {'id': 10, 'video_url': ''},
      {'id': 10, 'video_url': 'javascript:alert(1)'},
    ]) {
      final (api, _) = client((r) async => json(body));
      expect(await restLessonVideoUrl(api, 'https://api.example.test', '10'),
          isNull,
          reason: '$body');
    }
  });

  test('a locked lesson surfaces the API error', () async {
    final (api, _) = client((r) async => json({'error': 'enroll first'}, 403));
    await expectLater(
        restLessonVideoUrl(api, 'https://api.example.test', '10'),
        throwsA(isA<ApiException>()));
  });
}
