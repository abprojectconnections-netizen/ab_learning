// lib/features/discussion/data/discussion_repository.dart
import 'dart:convert';

import '../../../core/network/api_client.dart';
import '../domain/question_model.dart';

/// Course Q&A. Only the Go API backend has it; the Firebase demo build hides
/// every entry point (see useRestBackendProvider).
abstract class DiscussionRepository {
  Future<QuestionPage> courseQuestions(String courseId, {bool unanswered = false});
  Future<QuestionPage> instructorInbox({bool unanswered = false});
  Future<QuestionThread> thread(String questionId);
  Future<CourseQuestion> ask(String courseId, {required String title, required String content});
  Future<QuestionAnswer> answer(String questionId, String content);
  Future<void> deleteQuestion(String questionId);
  Future<void> deleteAnswer(String answerId);
}

class RestDiscussionRepository implements DiscussionRepository {
  RestDiscussionRepository(this._api);
  final ApiClient _api;

  static String _id(String id) {
    if (int.tryParse(id) == null) throw ArgumentError.value(id, 'id', 'not a numeric id');
    return id;
  }

  static QuestionPage _page(String body) {
    final j = jsonDecode(body) as Map<String, dynamic>;
    final items = (j['items'] as List? ?? const [])
        .whereType<Map<String, dynamic>>()
        .map(CourseQuestion.fromJson)
        .toList();
    return QuestionPage(items, (j['total'] as num?)?.toInt() ?? items.length);
  }

  @override
  Future<QuestionPage> courseQuestions(String courseId, {bool unanswered = false}) async {
    final res = await _api.get('/api/v1/courses/${_id(courseId)}/questions?limit=100${unanswered ? '&unanswered=true' : ''}');
    return _page(res.body);
  }

  @override
  Future<QuestionPage> instructorInbox({bool unanswered = false}) async {
    final res = await _api.get('/api/v1/instructor/questions?limit=100${unanswered ? '&unanswered=true' : ''}');
    return _page(res.body);
  }

  @override
  Future<QuestionThread> thread(String questionId) async {
    final res = await _api.get('/api/v1/questions/${_id(questionId)}');
    final j = jsonDecode(res.body) as Map<String, dynamic>;
    return QuestionThread(
      CourseQuestion.fromJson(j['question'] as Map<String, dynamic>),
      (j['answers'] as List? ?? const [])
          .whereType<Map<String, dynamic>>()
          .map(QuestionAnswer.fromJson)
          .toList(),
    );
  }

  @override
  Future<CourseQuestion> ask(String courseId, {required String title, required String content}) async {
    final res = await _api.post('/api/v1/courses/${_id(courseId)}/questions',
        body: {'title': title, 'content': content});
    return CourseQuestion.fromJson(jsonDecode(res.body) as Map<String, dynamic>);
  }

  @override
  Future<QuestionAnswer> answer(String questionId, String content) async {
    final res = await _api.post('/api/v1/questions/${_id(questionId)}/answers', body: {'content': content});
    return QuestionAnswer.fromJson(jsonDecode(res.body) as Map<String, dynamic>);
  }

  @override
  Future<void> deleteQuestion(String questionId) => _api.delete('/api/v1/questions/${_id(questionId)}');

  @override
  Future<void> deleteAnswer(String answerId) => _api.delete('/api/v1/answers/${_id(answerId)}');
}
