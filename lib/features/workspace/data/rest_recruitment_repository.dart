// lib/features/workspace/data/rest_recruitment_repository.dart
import 'dart:convert';

import '../../../core/network/api_client.dart';
import '../domain/workspace_models.dart';
import 'workspace_repositories.dart';

/// Employer workspace over the Go API. The app's pipeline names map to the
/// API's application statuses one to one.
class RestRecruitmentRepository implements RecruitmentRepository {
  RestRecruitmentRepository(this._api);

  final ApiClient _api;

  static const _toApi = {
    'new': 'submitted',
    'screened': 'reviewed',
    'interview': 'shortlisted',
    'offer': 'hired',
    'rejected': 'rejected',
  };
  static final _fromApi = {for (final e in _toApi.entries) e.value: e.key};

  @override
  Future<List<JobPosting>> myJobs() async {
    final body = jsonDecode((await _api.get('/api/v1/employer/jobs')).body);
    if (body is! List) return const [];
    return body
        .whereType<Map<String, dynamic>>()
        .map((j) => JobPosting(
              id: '${j['id']}',
              title: '${j['title'] ?? ''}',
              location: '${j['location'] ?? ''}',
              status: j['status'] == 'closed' ? 'closed' : 'open',
              description: '${j['description'] ?? ''}',
            ))
        .toList();
  }

  @override
  Future<void> createJob(
      {required String title, required String location}) async {
    await _api.post('/api/v1/employer/jobs',
        body: {'title': title.trim(), 'location': location.trim()});
  }

  @override
  Future<void> setJobStatus(String jobId, String status) async {
    if (status != 'open' && status != 'closed') {
      throw ArgumentError.value(status, 'status', 'must be open or closed');
    }
    await _api.put('/api/v1/employer/jobs/${_id(jobId)}',
        body: {'status': status});
  }

  @override
  Future<void> updateJob(String jobId,
      {required String title, required String location, String description = ''}) async {
    await _api.put('/api/v1/employer/jobs/${_id(jobId)}', body: {
      'title': title.trim(),
      'location': location.trim(),
      'description': description.trim(),
    });
  }

  @override
  Future<List<JobApplication>> applications() async {
    final body =
        jsonDecode((await _api.get('/api/v1/employer/applications')).body);
    if (body is! List) return const [];
    return body
        .whereType<Map<String, dynamic>>()
        .map((a) => JobApplication(
              id: '${a['id']}',
              jobId: '${a['job_id'] ?? ''}',
              candidateName: '${a['name'] ?? ''}',
              status: _fromApi['${a['status']}'] ?? 'new',
            ))
        .toList();
  }

  @override
  Future<void> setApplicationStatus(String applicationId, String status) async {
    final apiStatus = _toApi[status];
    // "submitted" is where an application starts; it cannot be set again.
    if (apiStatus == null || apiStatus == 'submitted') {
      throw ArgumentError.value(status, 'status');
    }
    await _api.put('/api/v1/employer/applications/${_id(applicationId)}',
        body: {'status': apiStatus});
  }

  static int _id(String v) {
    final id = int.tryParse(v);
    if (id == null) throw ArgumentError.value(v, 'id', 'not a numeric id');
    return id;
  }
}
