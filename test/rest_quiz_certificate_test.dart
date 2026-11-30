import 'dart:convert';

import 'package:ab_learning/core/network/api_client.dart';
import 'package:ab_learning/core/network/api_exception.dart';
import 'package:ab_learning/features/certificate/data/rest_certificate_repository.dart';
import 'package:ab_learning/features/quiz/data/rest_quiz_repository.dart';
import 'package:ab_learning/features/quiz/domain/quiz_model.dart';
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

final quizJson = {
  'id': 5,
  'course_id': 3,
  'lesson_id': null,
  'title': 'Final quiz',
  'pass_score_pct': 70.0,
  'questions': [
    {
      'id': 21,
      'question': '1 + 1 = ?',
      'choices': [
        {'id': 'a', 'text': '1'},
        {'id': 'b', 'text': '2'},
      ],
      'sort_order': 1,
    },
    {
      'id': 22,
      'question': 'Go is?',
      'choices': [
        {'id': 'x', 'text': 'compiled'},
        {'id': 'y', 'text': 'interpreted'},
      ],
      'sort_order': 2,
    },
  ],
};

void main() {
  group('RestQuizRepository', () {
    test('maps the course quiz without answer keys', () async {
      final (api, log) = client((r) async => json(quizJson));
      final quiz = await RestQuizRepository(api).getQuizForCourse('3');

      expect(log.single.url.path, '/api/v1/courses/3/quiz');
      expect(quiz!.id, '5');
      expect(quiz.lectureId, '');
      expect(quiz.passThresholdPercent, 70);
      expect(quiz.questions.map((q) => q.id), ['21', '22']);
      expect(quiz.questions.first.options, ['1', '2']);
    });

    test('a course without a quiz gives null', () async {
      final (api, _) = client((r) async => json({'error': 'no quiz'}, 404));
      expect(await RestQuizRepository(api).getQuizForCourse('3'), isNull);
    });

    test('submits choice ids for the selected option indexes', () async {
      final (api, log) = client((r) async {
        if (r.method == 'GET') return json(quizJson);
        return json({'score_pct': 50.0, 'passed': false, 'score': 1, 'total': 2});
      });
      final repo = RestQuizRepository(api);

      final result = await repo.submitQuiz('5', {'21': 1, '22': 1});

      expect(log.first.method, 'GET', reason: 'choice ids are loaded first');
      final post = log.last;
      expect(post.url.path, '/api/v1/quizzes/5/submit');
      expect(jsonDecode(post.body), {
        'answers': {'21': 'b', '22': 'y'},
      });
      expect(result.scorePercent, 50);
      expect(result.passed, isFalse);
    });

    test('an out-of-range answer is refused before submitting', () async {
      final (api, log) = client((r) async => json(quizJson));
      final repo = RestQuizRepository(api);
      await repo.getQuiz('5');
      await expectLater(repo.submitQuiz('5', {'21': 7}), throwsArgumentError);
      expect(log.where((r) => r.method == 'POST'), isEmpty);
    });

    test('instructor loads the quiz with its answer key', () async {
      final (api, log) = client((r) async => json({
            'id': 5,
            'lesson_id': 12,
            'title': 'Final quiz',
            'pass_score_pct': 80,
            'questions': [
              {'question': '1+1?', 'options': ['1', '2'], 'correct_index': 1},
            ],
          }));
      final draft = await RestQuizRepository(api).loadForEditing('3');
      expect(log.single.url.path, '/api/v1/instructor/courses/3/quiz');
      expect(draft!.id, '5');
      expect(draft.lectureId, '12');
      expect(draft.passThresholdPercent, 80);
      expect(draft.questions.single.correctIndex, 1);
    });

    test('a course without a quiz has nothing to edit', () async {
      final (api, _) = client((r) async => json({'error': 'not found'}, 404));
      expect(await RestQuizRepository(api).loadForEditing('3'), isNull);
    });

    test('instructor saves the quiz with PUT', () async {
      final (api, log) = client((r) async => json({'id': 5}));
      final id = await RestQuizRepository(api).saveQuiz(
        '3',
        const QuizDraft(
          lectureId: '',
          title: 'Final quiz',
          passThresholdPercent: 70,
          questions: [
            QuestionDraft(text: '1+1?', options: ['1', '2'], correctIndex: 1),
          ],
        ),
      );
      expect(id, '5');
      final r = log.single;
      expect(r.method, 'PUT');
      expect(r.url.path, '/api/v1/instructor/courses/3/quiz');
      expect(jsonDecode(r.body), {
        'lesson_id': null,
        'title': 'Final quiz',
        'pass_score_pct': 70,
        'questions': [
          {'question': '1+1?', 'options': ['1', '2'], 'correct_index': 1},
        ],
      });
    });
  });

  group('RestCertificateRepository', () {
    final certs = [
      {
        'id': 1,
        'course_id': 3,
        'certificate_code': 'AB-1234',
        'course_name': 'Go basics',
        'pdf_url': '/api/v1/certificates/1/download',
        'issued_at': '2026-11-30T08:00:00Z',
      },
    ];

    test('lists my certificates and confirms a claim', () async {
      final (api, _) = client((r) async => json(certs));
      final repo = RestCertificateRepository(api);
      final list = await repo.getMyCertificates();
      expect(list.single.courseId, '3');
      expect(list.single.verificationCode, 'AB-1234');
      expect(list.single.issuedAt.toUtc(), DateTime.utc(2026, 11, 30, 8));
      expect(await repo.claimCertificate('3'), isTrue);
      expect(await repo.claimCertificate('4'), isFalse);
    });

    test('verifies a code publicly', () async {
      final (api, log) = client((r) async => json({
            'certificate_code': 'AB-1234',
            'course_id': 3,
            'course_name': 'Go basics',
            'learner_name': 'Ada Lee',
            'issued_at': '2026-11-30T08:00:00Z',
          }));
      final v = await RestCertificateRepository(api).verifyByCode(' ab-1234 ');
      expect(log.single.url.path, '/api/v1/certificate-verifications/AB-1234');
      expect(log.single.headers.containsKey('Authorization'), isFalse);
      expect(v!.learnerName, 'Ada Lee');
    });

    test('unknown or malformed codes give null', () async {
      final (api, log) = client((r) async => json({'error': 'nf'}, 404));
      final repo = RestCertificateRepository(api);
      expect(await repo.verifyByCode('AB-0000'), isNull);
      expect(await repo.verifyByCode("x' or 1=1"), isNull);
      expect(await repo.verifyByCode(''), isNull);
      expect(log, hasLength(1), reason: 'malformed codes never reach the API');
    });

    test('server errors propagate', () async {
      final (api, _) = client((r) async => json({'error': 'boom'}, 500));
      await expectLater(RestCertificateRepository(api).verifyByCode('AB-1'),
          throwsA(isA<ApiException>()));
    });
  });
}
