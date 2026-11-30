// lib/features/learning/data/rest_progress_repository.dart
import 'dart:convert';

import '../../../core/network/api_client.dart';
import '../../../core/network/api_exception.dart';
import '../domain/progress_model.dart';
import 'progress_repository.dart';

/// Learning progress from the Go API. The server recomputes the course
/// percentage and issues the certificate when the course is completed.
class RestProgressRepository implements ProgressRepository {
  RestProgressRepository(this._api);

  final ApiClient _api;

  @override
  Future<ProgressModel> getProgress(String courseId) async {
    final id = int.tryParse(courseId);
    if (id == null) return ProgressModel(courseId: courseId);
    final Map<String, dynamic> p;
    try {
      final res = await _api.get('/api/v1/me/courses/$id/progress');
      p = jsonDecode(res.body) as Map<String, dynamic>;
    } on ApiException catch (e) {
      // Not enrolled yet: no progress rather than an error.
      if (e.statusCode == 404) return ProgressModel(courseId: courseId);
      rethrow;
    }
    final last = p['last_lesson_id'];
    return ProgressModel(
      courseId: courseId,
      completedLectureIds: [
        for (final v in (p['completed_lesson_ids'] as List? ?? const [])) '$v',
      ],
      lastWatchedLectureId: last == null ? null : '$last',
      percentComplete: (p['progress'] as num?)?.toDouble() ?? 0,
    );
  }

  @override
  Future<List<EnrolledCourseSummary>> getMyEnrolledCourses() async {
    final res = await _api.get('/api/v1/me/courses');
    final body = jsonDecode(res.body);
    if (body is! List) return const [];
    return body
        .whereType<Map<String, dynamic>>()
        .map((c) => EnrolledCourseSummary(
              courseId: '${c['id']}',
              title: '${c['title'] ?? ''}',
              thumbnailUrl: (c['thumbnail_url'] as String?) ?? '',
              percentComplete: (c['progress'] as num?)?.toDouble() ?? 0,
            ))
        .toList();
  }

  /// [percent] >= 100 marks the lesson completed; anything less records that
  /// the learner is watching it. Completed lessons never go back.
  @override
  Future<void> updateLastWatched(
      String courseId, String lectureId, double percent) async {
    final id = int.tryParse(lectureId);
    if (id == null) {
      throw ArgumentError.value(lectureId, 'lectureId', 'not a numeric id');
    }
    await _api.post('/api/v1/lessons/$id/progress', body: {
      'watched_seconds': 0,
      'status': percent >= 100 ? 'completed' : 'in_progress',
    });
  }
}

/// Resolves a lesson's playable URL from GET /lessons/{id}. The server returns
/// it only for preview lessons or enrolled learners. Relative URLs (local
/// uploads) are resolved against the API base URL.
Future<String?> restLessonVideoUrl(
    ApiClient api, String apiBaseUrl, String lessonId) async {
  final id = int.tryParse(lessonId);
  if (id == null) return null;
  final res = await api.get('/api/v1/lessons/$id');
  final lesson = jsonDecode(res.body) as Map<String, dynamic>;
  final url = lesson['video_url'];
  if (url is! String || url.isEmpty) return null;
  final resolved = Uri.parse(apiBaseUrl).resolve(url);
  if (resolved.scheme != 'https' && resolved.scheme != 'http') return null;
  return resolved.toString();
}
