// lib/features/jobs/data/rest_job_board_repository.dart
import 'dart:convert';

import '../../../core/network/api_client.dart';
import '../../../core/network/api_exception.dart';
import 'job_board_repository.dart';

/// Learner job board over the Go API. The open-job list is public; applying
/// is checked on the server (open job, one application per person).
class RestJobBoardRepository implements JobBoardRepository {
  RestJobBoardRepository(this._api);

  final ApiClient _api;

  @override
  Future<List<JobOpening>> openJobs() async {
    final body = jsonDecode(
        (await _api.get('/api/v1/jobs', authenticated: false)).body);
    if (body is! List) return const [];
    return body
        .whereType<Map<String, dynamic>>()
        .map((j) {
          final company = '${j['company_name'] ?? ''}';
          final location = '${j['location'] ?? ''}';
          return JobOpening(
            id: '${j['id']}',
            title: '${j['title'] ?? ''}',
            location: [company, location].where((s) => s.isNotEmpty).join(' · '),
          );
        })
        .toList();
  }

  @override
  Future<Set<String>> appliedJobIds() async {
    final body = jsonDecode((await _api.get('/api/v1/me/job-applications')).body)
        as Map<String, dynamic>;
    return {for (final id in (body['job_ids'] as List? ?? const [])) '$id'};
  }

  @override
  Future<void> apply(String jobId) async {
    final id = int.tryParse(jobId);
    if (id == null) throw ArgumentError.value(jobId, 'jobId');
    try {
      await _api.post('/api/v1/jobs/$id/apply');
    } on ApiException catch (e) {
      if (e.statusCode == 404) {
        throw StateError('This position is no longer open.');
      }
      rethrow;
    }
  }
}
