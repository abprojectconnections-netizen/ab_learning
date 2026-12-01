// lib/features/video_upload/data/rest_video_upload_repository.dart
import 'dart:convert';
import 'dart:typed_data';

import 'package:flutter/foundation.dart' show kIsWeb;

import '../../../core/network/api_client.dart';
import '../../learning/data/rest_progress_repository.dart';
import 'video_upload_repository.dart';

/// Lesson videos through the Go API: the file goes to the instructor upload
/// endpoint (type checked on the server), then the lesson is updated to point
/// at it. Playback uses short-lived signed URLs issued by the API.
class RestVideoUploadRepository implements VideoUploadRepository {
  RestVideoUploadRepository(this._api, {required this.apiBaseUrl});

  final ApiClient _api;
  final String apiBaseUrl;

  /// Progress is reported at the start and the end only: the HTTP client does
  /// not expose byte-level upload progress.
  @override
  Stream<VideoUploadProgress> uploadLessonVideo({
    required String courseId,
    required String lessonId,
    required int sizeBytes,
    required String contentType,
    String? filePath,
    Uint8List? bytes,
  }) async* {
    if (sizeBytes >= kMaxVideoBytes) {
      throw ArgumentError('Video must be smaller than 500 MB.');
    }
    final useFile = !kIsWeb && filePath != null;
    if (!useFile && bytes == null) {
      throw ArgumentError('Provide a file path (mobile) or bytes (web).');
    }
    // Validate the lesson before sending a large file.
    final lesson = await _lesson(courseId, lessonId);
    yield VideoUploadProgress(0, sizeBytes);
    final res = await _api.postFile(
      '/api/v1/instructor/uploads/video',
      bytes: useFile ? null : bytes,
      filePath: useFile ? filePath : null,
      filename: contentType == 'video/webm' ? 'lesson.webm' : 'lesson.mp4',
      uploadTimeout: const Duration(minutes: 30),
    );
    final url = (jsonDecode(res.body) as Map<String, dynamic>)['url'];
    if (url is! String || url.isEmpty) {
      throw const FormatException('Upload response has no url');
    }
    await _saveLesson(lesson, {'video_url': url, 'type': 'video'});
    yield VideoUploadProgress(sizeBytes, sizeBytes);
  }

  @override
  Future<void> setPreview(
      String courseId, String lessonId, bool isPreview) async {
    final lesson = await _lesson(courseId, lessonId);
    await _saveLesson(lesson, {'is_preview': isPreview});
  }

  @override
  Future<String> getVideoAccessUrl(String courseId, String lessonId) async {
    final url = await restLessonVideoUrl(_api, apiBaseUrl, lessonId);
    if (url == null) throw StateError('This lesson has no video yet.');
    return url;
  }

  /// The lesson as the course owner sees it (GET /instructor/courses/{id}).
  Future<Map<String, dynamic>> _lesson(String courseId, String lessonId) async {
    final cid = int.tryParse(courseId);
    final lid = int.tryParse(lessonId);
    if (cid == null || lid == null) {
      throw ArgumentError('courseId and lessonId must be numeric ids');
    }
    final res = await _api.get('/api/v1/instructor/courses/$cid');
    final course = jsonDecode(res.body) as Map<String, dynamic>;
    for (final s in (course['sections'] as List? ?? const [])
        .whereType<Map<String, dynamic>>()) {
      for (final l in (s['lessons'] as List? ?? const [])
          .whereType<Map<String, dynamic>>()) {
        if (l['id'] == lid) return l;
      }
    }
    throw StateError('Lesson $lessonId is not part of course $courseId.');
  }

  /// PUT /lessons/{id} needs the whole lesson; only [changes] differ.
  Future<void> _saveLesson(
      Map<String, dynamic> lesson, Map<String, Object?> changes) async {
    await _api.put('/api/v1/lessons/${lesson['id']}', body: {
      'section_id': lesson['section_id'],
      'title': lesson['title'],
      'type': lesson['type'],
      'video_url': lesson['video_url'] ?? '',
      'duration_seconds': lesson['duration_seconds'] ?? 0,
      'is_preview': lesson['is_preview'] == true,
      'sort_order': lesson['sort_order'] ?? 0,
      ...changes,
    });
  }
}
