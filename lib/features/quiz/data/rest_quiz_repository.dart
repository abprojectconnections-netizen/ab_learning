// lib/features/quiz/data/rest_quiz_repository.dart
import 'dart:convert';

import '../../../core/network/api_client.dart';
import '../../../core/network/api_exception.dart';
import '../domain/quiz_model.dart';
import 'quiz_repository.dart';

/// Quizzes from the Go API. Grading happens on the server; answer keys are
/// never sent to the client. The UI answers by option index, the API by
/// choice id, so the ids of each loaded quiz are kept here.
class RestQuizRepository implements QuizRepository {
  RestQuizRepository(this._api);

  final ApiClient _api;
  final Map<String, Map<String, List<String>>> _choiceIds = {};

  @override
  Future<QuizModel> getQuiz(String quizId) async {
    final id = _numeric(quizId, 'quizId');
    final res = await _api.get('/api/v1/quizzes/$id');
    return _quiz(jsonDecode(res.body) as Map<String, dynamic>);
  }

  @override
  Future<QuizModel?> getQuizForCourse(String courseId) async {
    final id = int.tryParse(courseId);
    if (id == null) return null;
    try {
      final res = await _api.get('/api/v1/courses/$id/quiz');
      return _quiz(jsonDecode(res.body) as Map<String, dynamic>);
    } on ApiException catch (e) {
      if (e.statusCode == 404) return null;
      rethrow;
    }
  }

  @override
  Future<QuizResult> submitQuiz(String quizId, Map<String, int> answers) async {
    final id = _numeric(quizId, 'quizId');
    if (!_choiceIds.containsKey(quizId)) await getQuiz(quizId);
    final choices = _choiceIds[quizId]!;
    final body = <String, String>{};
    answers.forEach((questionId, index) {
      final ids = choices[questionId];
      if (ids == null || index < 0 || index >= ids.length) {
        throw ArgumentError('Answer $index is not an option of question $questionId');
      }
      body[questionId] = ids[index];
    });
    final res =
        await _api.post('/api/v1/quizzes/$id/submit', body: {'answers': body});
    final r = jsonDecode(res.body) as Map<String, dynamic>;
    return QuizResult(
      scorePercent: ((r['score_pct'] as num?) ?? 0).round(),
      passed: r['passed'] == true,
    );
  }

  @override
  Future<QuizDraft?> loadForEditing(String courseId) => throw UnsupportedError(
      'Quiz editing is not available with the REST backend yet.');

  @override
  Future<String> saveQuiz(String courseId, QuizDraft draft) =>
      throw UnsupportedError(
          'Quiz editing is not available with the REST backend yet.');

  QuizModel _quiz(Map<String, dynamic> q) {
    final id = '${q['id']}';
    final questions = (q['questions'] as List? ?? const [])
        .whereType<Map<String, dynamic>>()
        .toList();
    final ids = <String, List<String>>{};
    final mapped = <QuizQuestion>[];
    for (final question in questions) {
      final qid = '${question['id']}';
      final choices = (question['choices'] as List? ?? const [])
          .whereType<Map<String, dynamic>>()
          .toList();
      ids[qid] = [for (final c in choices) '${c['id']}'];
      mapped.add(QuizQuestion(
        id: qid,
        questionText: '${question['question'] ?? ''}',
        options: [for (final c in choices) '${c['text'] ?? ''}'],
      ));
    }
    _choiceIds[id] = ids;
    final lesson = q['lesson_id'];
    return QuizModel(
      id: id,
      courseId: '${q['course_id'] ?? ''}',
      lectureId: lesson == null ? '' : '$lesson',
      title: '${q['title'] ?? ''}',
      passThresholdPercent: ((q['pass_score_pct'] as num?) ?? 70).round(),
      questions: mapped,
    );
  }

  static int _numeric(String value, String name) {
    final id = int.tryParse(value);
    if (id == null) throw ArgumentError.value(value, name, 'not a numeric id');
    return id;
  }
}
