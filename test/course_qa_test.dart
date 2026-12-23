import 'dart:convert';

import 'package:ab_learning/core/network/api_client.dart';
import 'package:ab_learning/core/network/api_exception.dart';
import 'package:ab_learning/core/router/role_guard.dart';
import 'package:ab_learning/core/router/route_paths.dart';
import 'package:ab_learning/features/discussion/data/discussion_repository.dart';
import 'package:ab_learning/features/discussion/domain/question_model.dart';
import 'package:ab_learning/features/discussion/presentation/providers/discussion_providers.dart';
import 'package:ab_learning/features/discussion/presentation/screens/course_questions_screen.dart';
import 'package:ab_learning/features/discussion/presentation/screens/question_thread_screen.dart';
import 'package:ab_learning/shared/widgets/shell/app_menu.dart';
import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:http/http.dart' as http;
import 'package:http/testing.dart';

import 'support/fake_token_storage.dart';

http.Response _json(Object body, [int status = 200]) =>
    http.Response(jsonEncode(body), status, headers: {'content-type': 'application/json; charset=utf-8'});

Map<String, dynamic> _q(int id, {bool answered = false, bool mine = false}) => {
      'id': id,
      'course_id': 3,
      'course_title': 'Go 101',
      'title': 'คำถาม $id',
      'content': 'รายละเอียด $id',
      'author_name': 'Ann L',
      'answer_count': answered ? 1 : 0,
      'answered_by_instructor': answered,
      'is_mine': mine,
      'created_at': '2026-12-23T08:00:00Z',
    };

CourseQuestion _question(int id, {bool answered = false, bool mine = false}) =>
    CourseQuestion.fromJson(_q(id, answered: answered, mine: mine));

class _FakeRepo implements DiscussionRepository {
  _FakeRepo({this.questions = const [], this.answers = const [], this.listError});
  List<CourseQuestion> questions;
  List<QuestionAnswer> answers;
  Object? listError;
  final sent = <String>[];
  final deleted = <String>[];

  @override
  Future<QuestionPage> courseQuestions(String courseId, {bool unanswered = false}) async {
    if (listError != null) throw listError!;
    final items = questions.where((q) => !unanswered || !q.answeredByInstructor).toList();
    return QuestionPage(items, items.length);
  }

  @override
  Future<QuestionPage> instructorInbox({bool unanswered = false}) => courseQuestions('3', unanswered: unanswered);

  @override
  Future<QuestionThread> thread(String questionId) async =>
      QuestionThread(questions.firstWhere((q) => q.id == questionId), answers);

  @override
  Future<CourseQuestion> ask(String courseId, {required String title, required String content}) async =>
      _question(99, mine: true);

  @override
  Future<QuestionAnswer> answer(String questionId, String content) async {
    sent.add(content);
    return QuestionAnswer.fromJson({'id': 5, 'content': content, 'is_mine': true});
  }

  @override
  Future<void> deleteQuestion(String questionId) async => deleted.add('q$questionId');

  @override
  Future<void> deleteAnswer(String answerId) async => deleted.add('a$answerId');
}

Future<void> _pump(WidgetTester tester, _FakeRepo repo, Widget screen) async {
  await tester.pumpWidget(ProviderScope(
    overrides: [discussionRepositoryProvider.overrideWithValue(repo)],
    child: MaterialApp(home: screen),
  ));
  await tester.pumpAndSettle();
}

void main() {
  group('RestDiscussionRepository', () {
    test('calls the Q&A endpoints with the right paths and bodies', () async {
      final calls = <String>[];
      final api = ApiClient(
        baseUrl: 'https://api.example.test',
        tokenStorage: FakeTokenStorage()..access = 'tok',
        client: MockClient((r) async {
          calls.add('${r.method} ${r.url.path}${r.url.hasQuery ? '?${r.url.query}' : ''} ${r.body}');
          if (r.method == 'DELETE') return http.Response('', 204);
          if (r.url.path.endsWith('/answers')) {
            return _json({'id': 5, 'content': 'ตอบ', 'author_name': 'Nina', 'is_instructor': true, 'is_mine': true}, 201);
          }
          if (r.method == 'POST') return _json(_q(9, mine: true), 201);
          if (r.url.path == '/api/v1/questions/9') {
            return _json({
              'question': _q(9, answered: true),
              'answers': [
                {'id': 5, 'content': 'ตอบ', 'author_name': 'Nina', 'is_instructor': true, 'is_mine': false}
              ]
            });
          }
          return _json({'items': [_q(9)], 'total': 4});
        }),
      );
      final repo = RestDiscussionRepository(api);

      final page = await repo.courseQuestions('3', unanswered: true);
      expect(page.total, 4);
      expect(page.items.single.title, 'คำถาม 9');
      await repo.instructorInbox();
      final t = await repo.thread('9');
      expect(t.question.answeredByInstructor, isTrue);
      expect(t.answers.single.isInstructor, isTrue);
      final q = await repo.ask('3', title: 'หัวข้อ', content: 'เนื้อหา');
      expect(q.isMine, isTrue);
      final a = await repo.answer('9', 'ตอบ');
      expect(a.id, '5');
      await repo.deleteAnswer('5');
      await repo.deleteQuestion('9');

      expect(calls, [
        'GET /api/v1/courses/3/questions?limit=100&unanswered=true ',
        'GET /api/v1/instructor/questions?limit=100 ',
        'GET /api/v1/questions/9 ',
        'POST /api/v1/courses/3/questions {"title":"หัวข้อ","content":"เนื้อหา"}',
        'POST /api/v1/questions/9/answers {"content":"ตอบ"}',
        'DELETE /api/v1/answers/5 ',
        'DELETE /api/v1/questions/9 ',
      ]);
      expect(() => repo.thread('../x'), throwsArgumentError);
    });
  });

  group('menu', () {
    test('instructors get the Q&A inbox only when the API backend is used', () {
      expect(menuFor(UserRole.instructor).all.map((i) => i.path), contains(RoutePaths.instructorQuestions));
      expect(menuFor(UserRole.instructor, courseQa: false).all.map((i) => i.path),
          isNot(contains(RoutePaths.instructorQuestions)));
      expect(menuFor(UserRole.learner).all.map((i) => i.path), isNot(contains(RoutePaths.instructorQuestions)));
    });
  });

  group('CourseQuestionsScreen', () {
    testWidgets('lists questions and filters to the unanswered ones', (tester) async {
      final repo = _FakeRepo(questions: [_question(1, answered: true), _question(2)]);
      await _pump(tester, repo, const CourseQuestionsScreen(courseId: '3'));
      expect(find.text('คำถาม 1'), findsOneWidget);
      expect(find.text('คำถาม 2'), findsOneWidget);
      expect(find.text('ผู้สอนตอบแล้ว'), findsOneWidget);

      await tester.tap(find.text('รอผู้สอนตอบ'));
      await tester.pumpAndSettle();
      expect(find.text('คำถาม 1'), findsNothing);
      expect(find.text('คำถาม 2'), findsOneWidget);
    });

    testWidgets('empty course invites the first question', (tester) async {
      await _pump(tester, _FakeRepo(), const CourseQuestionsScreen(courseId: '3'));
      expect(find.text('ยังไม่มีคำถามในคอร์สนี้ เริ่มถามคนแรกได้เลย'), findsOneWidget);
    });

    testWidgets('not enrolled: explains instead of an error, no ask button', (tester) async {
      final repo = _FakeRepo(listError: const ApiException(statusCode: 403, message: 'no'));
      await _pump(tester, repo, const CourseQuestionsScreen(courseId: '3'));
      expect(find.textContaining('เฉพาะผู้เรียนที่ลงทะเบียน'), findsOneWidget);
      expect(find.text('ถามคำถาม'), findsNothing);
    });

    testWidgets('the ask dialog validates before sending', (tester) async {
      await _pump(tester, _FakeRepo(questions: [_question(1)]), const CourseQuestionsScreen(courseId: '3'));
      await tester.tap(find.text('ถามคำถาม'));
      await tester.pumpAndSettle();
      await tester.tap(find.text('ส่งคำถาม'));
      await tester.pumpAndSettle();
      expect(find.text('กรุณากรอกหัวข้อ'), findsOneWidget);
      expect(find.text('กรุณาอธิบายคำถาม'), findsOneWidget);
      await tester.tap(find.text('ยกเลิก'));
      await tester.pumpAndSettle();
      expect(find.text('ถามผู้สอน'), findsNothing);
    });
  });

  group('QuestionThreadScreen', () {
    testWidgets('shows answers with the instructor badge and sends a reply', (tester) async {
      final repo = _FakeRepo(questions: [
        _question(1, mine: true)
      ], answers: [
        QuestionAnswer.fromJson({'id': 4, 'content': 'ใช้ map', 'author_name': 'Nina', 'is_instructor': true}),
        QuestionAnswer.fromJson({'id': 5, 'content': 'ขอบคุณครับ', 'author_name': 'Ann', 'is_mine': true}),
      ]);
      await _pump(tester, repo, const QuestionThreadScreen(questionId: '1'));
      expect(find.text('รายละเอียด 1'), findsOneWidget);
      expect(find.text('2 คำตอบ'), findsOneWidget);
      expect(find.text('ผู้สอน'), findsOneWidget);
      // Only my own question and answer can be deleted.
      expect(find.byTooltip('ลบคำถาม'), findsOneWidget);
      expect(find.byTooltip('ลบคำตอบ'), findsOneWidget);

      await tester.enterText(find.byType(TextField), '  ได้ผลแล้ว  ');
      await tester.ensureVisible(find.text('ส่งคำตอบ'));
      await tester.pumpAndSettle();
      await tester.tap(find.text('ส่งคำตอบ'));
      await tester.pumpAndSettle();
      expect(repo.sent, ['ได้ผลแล้ว']);

      await tester.ensureVisible(find.byTooltip('ลบคำตอบ'));
      await tester.pumpAndSettle();
      await tester.tap(find.byTooltip('ลบคำตอบ'));
      await tester.pumpAndSettle();
      await tester.tap(find.text('ลบ'));
      await tester.pumpAndSettle();
      expect(repo.deleted, ['a5']);
    });
  });
}
