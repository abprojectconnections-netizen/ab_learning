// lib/features/review/data/rest_review_repository.dart
import 'dart:convert';

import '../../../core/network/api_client.dart';
import '../domain/review_model.dart';
import 'review_repository.dart';

/// Course reviews from the Go API. The server allows one review per learner
/// per course (PUT replaces it) and only from enrolled learners.
class RestReviewRepository implements ReviewRepository {
  RestReviewRepository(this._api);

  final ApiClient _api;

  @override
  Future<List<ReviewModel>> getReviews(String courseId) async {
    final id = int.tryParse(courseId);
    if (id == null) return const [];
    final res = await _api.get('/api/v1/courses/$id/reviews?limit=50',
        authenticated: false);
    final body = jsonDecode(res.body) as Map<String, dynamic>;
    return (body['items'] as List? ?? const [])
        .whereType<Map<String, dynamic>>()
        .map((r) => ReviewModel(
              id: '${r['id']}',
              courseId: courseId,
              userName: '${r['reviewer_name'] ?? ''}',
              rating: ((r['rating'] as num?) ?? 0).toDouble(),
              comment: '${r['comment'] ?? ''}',
              createdAt: DateTime.tryParse('${r['created_at']}')?.toLocal() ??
                  DateTime.now(),
            ))
        .toList();
  }

  @override
  Future<void> submitReview({
    required String courseId,
    required int rating,
    required String comment,
  }) async {
    final id = int.tryParse(courseId);
    if (id == null) {
      throw ArgumentError.value(courseId, 'courseId', 'not a numeric id');
    }
    if (rating < 1 || rating > 5) {
      throw ArgumentError.value(rating, 'rating', 'must be 1-5');
    }
    await _api.put('/api/v1/courses/$id/reviews/me',
        body: {'rating': rating, 'comment': comment.trim()});
  }
}
