import 'dart:convert';

import 'package:ab_learning/core/network/api_client.dart';
import 'package:ab_learning/core/network/api_exception.dart';
import 'package:ab_learning/features/marketplace/data/rest_course_repository.dart';
import 'package:ab_learning/features/marketplace/domain/course_model.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:http/http.dart' as http;
import 'package:http/testing.dart';

import 'support/fake_token_storage.dart';

http.Response json(Object body, [int status = 200]) => http.Response(
      jsonEncode(body),
      status,
      headers: {'content-type': 'application/json; charset=utf-8'},
    );

Map<String, dynamic> apiCourse({
  int id = 3,
  double price = 1000,
  double? discount,
  String status = 'published',
}) =>
    {
      'id': id,
      'title': 'Go for beginners',
      'slug': 'go-for-beginners-abc123',
      'description': 'Learn Go',
      'thumbnail_url': '/uploads/images/a.png',
      'price': price,
      'discount_price': discount,
      'rating_avg': 4.5,
      'student_count': 12,
      'rating_count': 7,
      'level': 'beginner',
      'status': status,
      'category': 'programming',
      'instructor': {'id': 9, 'display_name': 'Ada Lee'},
    };

class Harness {
  Harness(Future<http.Response> Function(http.Request) handler) {
    api = ApiClient(
      baseUrl: 'https://api.example.test',
      tokenStorage: tokens,
      client: MockClient((r) async {
        requests.add(r);
        return handler(r);
      }),
    );
    repo = RestCourseRepository(api);
  }

  final tokens = FakeTokenStorage()..access = 'tok';
  final requests = <http.Request>[];
  late final ApiClient api;
  late final RestCourseRepository repo;
}

void main() {
  test('published courses map prices, category slug and instructor', () async {
    final h = Harness((r) async => json([
          apiCourse(),
          apiCourse(id: 4, price: 1000, discount: 700),
        ]));

    final courses = await h.repo.getPublishedCourses(categoryId: 'programming');

    expect(h.requests.single.url.path, '/api/v1/courses');
    expect(h.requests.single.url.queryParameters['category'], 'programming');
    expect(h.requests.single.headers.containsKey('Authorization'), isFalse);
    expect(courses, hasLength(2));
    expect(courses[0].id, '3');
    expect(courses[0].price, 1000);
    expect(courses[0].originalPrice, isNull);
    expect(courses[0].categoryId, 'programming');
    expect(courses[0].instructorId, '9');
    expect(courses[0].instructorName, 'Ada Lee');
    expect(courses[0].status, CourseStatus.published);
    expect(courses[0].avgRating, 4.5);
    expect(courses[0].totalStudents, 12);
    expect(courses[0].totalReviews, 7);
    expect(courses[1].price, 700, reason: 'discount is the selling price');
    expect(courses[1].originalPrice, 1000);
  });

  test('search sends the trimmed query', () async {
    final h = Harness((r) async => json([apiCourse()]));
    await h.repo.searchCourses('  go lang ');
    expect(h.requests.single.url.path, '/api/v1/search');
    expect(h.requests.single.url.queryParameters['q'], 'go lang');
  });

  test('categories use the slug as id and prefer the Thai name', () async {
    final h = Harness((r) async => json([
          {'id': 1, 'name_th': 'โปรแกรมมิ่ง', 'name_en': 'Programming', 'slug': 'programming'},
          {'id': 2, 'name_th': '', 'name_en': 'Design', 'slug': 'design'},
        ]));
    final cats = await h.repo.getCategories();
    expect(cats.map((c) => c.id), ['programming', 'design']);
    expect(cats.map((c) => c.name), ['โปรแกรมมิ่ง', 'Design']);
  });

  test('course detail merges the curriculum', () async {
    final h = Harness((r) async {
      if (r.url.path.endsWith('/curriculum')) {
        return json([
          {
            'id': 11,
            'title': 'Basics',
            'lessons': [
              {'id': 21, 'title': 'Intro', 'duration_seconds': 90, 'is_preview': true, 'video_url': '/uploads/videos/a.mp4'},
              {'id': 22, 'title': 'Loops', 'duration_seconds': 0, 'is_preview': false, 'video_url': ''},
            ],
          },
          {'id': 12, 'title': 'Empty section', 'lessons': null},
        ]);
      }
      return json(apiCourse());
    });

    final course = await h.repo.getCourseById('3');

    expect(course, isNotNull);
    expect(course!.sections, hasLength(2));
    final lectures = course.sections[0].lectures;
    expect(lectures[0].isPreview, isTrue);
    expect(lectures[0].videoRef, '/uploads/videos/a.mp4');
    expect(lectures[1].videoRef, isNull, reason: 'empty URL means not uploaded');
    expect(lectures[1].order, 1);
    expect(course.sections[1].lectures, isEmpty);
  });

  test('unknown or non-numeric course id returns null', () async {
    final h = Harness((r) async => json({'error': 'course not found'}, 404));
    expect(await h.repo.getCourseById('999'), isNull);
    expect(await h.repo.getCourseById('abc'), isNull);
    expect(h.requests, hasLength(1), reason: 'non-numeric ids never hit the API');
  });

  test('server errors other than 404 propagate', () async {
    final h = Harness((r) async => json({'error': 'internal error'}, 500));
    await expectLater(h.repo.getCourseById('3'), throwsA(isA<ApiException>()));
  });

  test('createCourse resolves the category slug to its numeric id', () async {
    final h = Harness((r) async {
      if (r.url.path == '/api/v1/categories') {
        return json([
          {'id': 5, 'name_th': 'x', 'name_en': 'x', 'slug': 'programming'},
        ]);
      }
      return json({'id': 42}, 201);
    });

    final id = await h.repo.createCourse(
        title: 'New', description: 'd', price: 500, categoryId: 'programming');

    expect(id, '42');
    final post = h.requests.last;
    expect(post.method, 'POST');
    expect(post.url.path, '/api/v1/instructor/courses');
    expect(post.headers['Authorization'], 'Bearer tok');
    expect(jsonDecode(post.body), {
      'title': 'New',
      'description': 'd',
      'price': 500,
      'category_id': 5,
    });
  });

  test('createCourse rejects an unknown category without posting', () async {
    final h = Harness((r) async => json([]));
    await expectLater(
      h.repo.createCourse(
          title: 'New', description: 'd', price: 1, categoryId: 'nope'),
      throwsA(isA<ApiException>()),
    );
    expect(h.requests.where((r) => r.method == 'POST'), isEmpty);
  });

  test('sections, lectures and submit use the instructor endpoints', () async {
    final h = Harness((r) async => json({'id': 1}, 201));

    await h.repo.addSection('3', 'Basics');
    await h.repo.addLecture('3', '11', 'Intro');
    await h.repo.publishCourse('3');

    expect(h.requests[0].url.path, '/api/v1/course-sections');
    expect(jsonDecode(h.requests[0].body), {'course_id': 3, 'title': 'Basics'});
    expect(h.requests[1].url.path, '/api/v1/lessons');
    expect(jsonDecode(h.requests[1].body),
        {'section_id': 11, 'title': 'Intro', 'type': 'video'});
    expect(h.requests[2].url.path, '/api/v1/instructor/courses/3/submit');
    expect(() => h.repo.publishCourse('abc'), throwsArgumentError);
  });

  test('instructor courses require the signed-in session', () async {
    final h = Harness((r) async => json([apiCourse(status: 'pending_review')]));
    final list = await h.repo.getInstructorCourses('ignored');
    expect(h.requests.single.headers['Authorization'], 'Bearer tok');
    expect(list.single.status, CourseStatus.pendingReview);
  });

  group('instructor manages an own course', () {
    Map<String, dynamic> owned() => {
          ...apiCourse(status: 'draft', discount: 800),
          'language': 'th',
          'sections': [
            {
              'id': 11,
              'course_id': 3,
              'title': 'Intro',
              'sort_order': 2,
              'lessons': [
                {
                  'id': 21,
                  'section_id': 11,
                  'title': 'Hello',
                  'type': 'video',
                  'video_url': '/uploads/videos/a.mp4',
                  'duration_seconds': 90,
                  'is_preview': true,
                  'sort_order': 4,
                },
              ],
            },
          ],
        };
    Future<http.Response> api(http.Request r) async {
      if (r.method == 'GET' && r.url.path == '/api/v1/instructor/courses/3') return json(owned());
      if (r.method == 'GET' && r.url.path == '/api/v1/categories') {
        return json([
          {'id': 1, 'slug': 'programming'},
          {'id': 2, 'slug': 'design'},
        ]);
      }
      return r.method == 'DELETE' ? http.Response('', 204) : json({'ok': true});
    }

    test('drafts load from the instructor endpoint, not the public one', () async {
      final h = Harness(api);
      final c = await h.repo.getCourseForEditing('3');
      expect(h.requests.single.url.path, '/api/v1/instructor/courses/3');
      expect(c!.status, CourseStatus.draft);
      expect(c.sections.single.title, 'Intro');
      expect(c.sections.single.lectures.single.videoRef, '/uploads/videos/a.mp4');

      final missing = Harness((_) async => json({'error': 'not found'}, 404));
      expect(await missing.repo.getCourseForEditing('3'), isNull);
      expect(await missing.repo.getCourseForEditing('abc'), isNull);
    });

    test('updateCourse keeps the fields the form does not edit', () async {
      final h = Harness(api);
      await h.repo.updateCourse('3', title: ' New ', description: 'D', price: 500, categoryId: 'design');
      final put = h.requests.singleWhere((r) => r.method == 'PUT');
      expect(put.url.path, '/api/v1/instructor/courses/3');
      expect(jsonDecode(put.body), {
        'title': 'New',
        'description': 'D',
        'price': 500,
        'category_id': 2,
        'level': 'beginner',
        'language': 'th',
        'thumbnail_url': '/uploads/images/a.png',
        'discount_price': 800,
      });
      await expectLater(
          h.repo.updateCourse('3', title: 'x', description: '', price: 1, categoryId: 'nope'),
          throwsA(isA<ApiException>().having((e) => e.statusCode, 'status', 422)));
    });

    test('renaming keeps order, type, video and preview', () async {
      final h = Harness(api);
      await h.repo.renameSection('3', '11', ' Basics ');
      await h.repo.renameLecture('3', '21', 'Hi');
      final puts = h.requests.where((r) => r.method == 'PUT').toList();
      expect(puts[0].url.path, '/api/v1/course-sections/11');
      expect(jsonDecode(puts[0].body), {'course_id': 3, 'title': 'Basics', 'sort_order': 2});
      expect(puts[1].url.path, '/api/v1/lessons/21');
      expect(jsonDecode(puts[1].body), {
        'section_id': 11,
        'title': 'Hi',
        'type': 'video',
        'video_url': '/uploads/videos/a.mp4',
        'duration_seconds': 90,
        'is_preview': true,
        'sort_order': 4,
      });
      await expectLater(h.repo.renameLecture('3', '99', 'x'),
          throwsA(isA<ApiException>().having((e) => e.statusCode, 'status', 404)));
    });

    test('deletes call the owner endpoints', () async {
      final h = Harness(api);
      expect(h.repo.supportsDelete, isTrue);
      await h.repo.deleteLecture('3', '21');
      await h.repo.deleteSection('3', '11');
      await h.repo.deleteCourse('3');
      expect(h.requests.map((r) => '${r.method} ${r.url.path}'), [
        'DELETE /api/v1/lessons/21',
        'DELETE /api/v1/course-sections/11',
        'DELETE /api/v1/instructor/courses/3',
      ]);
      expect(h.requests.first.headers['Authorization'], 'Bearer tok');
    });
  });
}
