import 'dart:convert';
import 'dart:typed_data';

import 'package:ab_learning/core/network/api_client.dart';
import 'package:ab_learning/features/video_upload/data/rest_video_upload_repository.dart';
import 'package:ab_learning/features/video_upload/data/video_upload_repository.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:http/http.dart' as http;
import 'package:http/testing.dart';

import 'support/fake_token_storage.dart';

http.Response json(Object body, [int status = 200]) => http.Response(
      jsonEncode(body),
      status,
      headers: {'content-type': 'application/json; charset=utf-8'},
    );

final course = {
  'id': 3,
  'title': 'Go',
  'sections': [
    {
      'id': 11,
      'title': 'Basics',
      'lessons': [
        {
          'id': 21,
          'section_id': 11,
          'title': 'Intro',
          'type': 'video',
          'video_url': '',
          'duration_seconds': 90,
          'is_preview': false,
          'sort_order': 1,
        },
      ],
    },
  ],
};

(RestVideoUploadRepository, List<http.BaseRequest>, List<String>) harness(
    Future<http.Response> Function(http.Request) handler) {
  final log = <http.BaseRequest>[];
  final bodies = <String>[];
  final api = ApiClient(
    baseUrl: 'https://api.example.test',
    tokenStorage: FakeTokenStorage()..access = 'tok',
    client: MockClient((r) async {
      log.add(r);
      bodies.add((r.headers['content-type'] ?? '').startsWith('multipart/')
          ? ''
          : r.body);
      return handler(r);
    }),
  );
  return (
    RestVideoUploadRepository(api, apiBaseUrl: 'https://api.example.test'),
    log,
    bodies
  );
}

void main() {
  test('uploads the video then points the lesson at it', () async {
    final (repo, log, bodies) = harness((r) async {
      if (r.url.path == '/api/v1/instructor/courses/3') return json(course);
      if (r.url.path == '/api/v1/instructor/uploads/video') {
        return json({'url': '/uploads/videos/abc.mp4', 'size_bytes': 4}, 201);
      }
      return json({'id': 21});
    });

    final progress = await repo
        .uploadLessonVideo(
          courseId: '3',
          lessonId: '21',
          sizeBytes: 4,
          contentType: 'video/mp4',
          bytes: Uint8List.fromList([0, 0, 0, 24]),
        )
        .toList();

    expect(progress.map((p) => p.fraction), [0, 1]);
    expect(log.map((r) => '${r.method} ${r.url.path}'), [
      'GET /api/v1/instructor/courses/3',
      'POST /api/v1/instructor/uploads/video',
      'PUT /api/v1/lessons/21',
    ]);
    expect(log[1].headers['content-type'], startsWith('multipart/form-data'));
    expect(jsonDecode(bodies[2]), {
      'section_id': 11,
      'title': 'Intro',
      'type': 'video',
      'video_url': '/uploads/videos/abc.mp4',
      'duration_seconds': 90,
      'is_preview': false,
      'sort_order': 1,
    });
  });

  test('a lesson outside the course is refused before uploading', () async {
    final (repo, log, _) = harness((r) async => json(course));
    await expectLater(
      repo
          .uploadLessonVideo(
              courseId: '3',
              lessonId: '99',
              sizeBytes: 4,
              contentType: 'video/mp4',
              bytes: Uint8List(4))
          .toList(),
      throwsStateError,
    );
    expect(log.where((r) => r.url.path.contains('uploads')), isEmpty);
  });

  test('oversized videos are refused locally', () async {
    final (repo, log, _) = harness((r) async => json(course));
    await expectLater(
      repo
          .uploadLessonVideo(
              courseId: '3',
              lessonId: '21',
              sizeBytes: kMaxVideoBytes,
              contentType: 'video/mp4',
              bytes: Uint8List(1))
          .toList(),
      throwsArgumentError,
    );
    expect(log, isEmpty);
  });

  test('setPreview keeps the rest of the lesson', () async {
    final (repo, log, bodies) = harness((r) async =>
        r.method == 'GET' ? json(course) : json({'id': 21}));
    await repo.setPreview('3', '21', true);
    final body = jsonDecode(bodies.last) as Map<String, dynamic>;
    expect(log.last.url.path, '/api/v1/lessons/21');
    expect(body['is_preview'], isTrue);
    expect(body['title'], 'Intro');
    expect(body['duration_seconds'], 90);
  });

  test('access url comes from the signed lesson endpoint', () async {
    final (repo, _, _) = harness((r) async => json({
          'id': 21,
          'video_url': '/uploads/videos/abc.mp4?exp=1&sig=ab',
        }));
    expect(await repo.getVideoAccessUrl('3', '21'),
        'https://api.example.test/uploads/videos/abc.mp4?exp=1&sig=ab');
  });

  test('ApiClient.postFile needs exactly one source', () async {
    final api = ApiClient(
        baseUrl: 'https://api.example.test',
        tokenStorage: FakeTokenStorage(),
        client: MockClient((r) async => json({})));
    expect(() => api.postFile('/x', filename: 'a'), throwsArgumentError);
    expect(
        () => api.postFile('/x', bytes: [1], filePath: '/tmp/a', filename: 'a'),
        throwsArgumentError);
  });
}
