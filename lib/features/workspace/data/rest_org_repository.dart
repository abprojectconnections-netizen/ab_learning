// lib/features/workspace/data/rest_org_repository.dart
import 'dart:convert';

import '../../../core/network/api_client.dart';
import '../../../core/network/api_exception.dart';
import '../domain/workspace_models.dart';
import 'workspace_repositories.dart';

/// Corporate workspace over the Go API. A member's [OrgMember.uid] here is the
/// membership id (organization_users.id), which is what the API updates.
/// The API calls a suspended member "inactive" and a plain member "employee".
class RestOrgRepository implements OrgRepository {
  RestOrgRepository(this._api);

  final ApiClient _api;

  static String _memberRole(Object? r) => switch ('$r') {
        'admin' => 'admin',
        'manager' => 'manager',
        _ => 'member',
      };
  static String _memberStatus(Object? s) =>
      '$s' == 'inactive' ? 'suspended' : 'active';

  static int _id(String v) {
    final id = int.tryParse(v);
    if (id == null) throw ArgumentError.value(v, 'id', 'not a numeric id');
    return id;
  }

  /// Employees list (the API pages at 100 per request).
  Future<List<Map<String, dynamic>>> _employees() async {
    final out = <Map<String, dynamic>>[];
    for (var page = 1; page <= 20; page++) {
      final body = jsonDecode((await _api
              .get('/api/v1/corporate/employees?limit=100&page=$page'))
          .body);
      final rows = body is List
          ? body.whereType<Map<String, dynamic>>().toList()
          : const <Map<String, dynamic>>[];
      out.addAll(rows);
      if (rows.length < 100) break;
    }
    return out;
  }

  @override
  Future<OrgMember?> myStaffMembership() async {
    final Map<String, dynamic> m;
    try {
      m = jsonDecode((await _api.get('/api/v1/corporate/me')).body)
          as Map<String, dynamic>;
    } on ApiException catch (e) {
      // Not corporate staff (403) or not in an organization (404).
      if (e.statusCode == 403 || e.statusCode == 404) return null;
      rethrow;
    }
    final role = _memberRole(m['role_in_org']);
    if (role != 'admin' && role != 'manager') return null;
    return OrgMember(
      orgId: '${m['organization_id']}',
      uid: '',
      email: '',
      displayName: '${m['organization'] ?? ''}',
      role: role,
      status: _memberStatus(m['status']),
    );
  }

  @override
  Future<List<OrgMember>> members(String orgId) async {
    return (await _employees())
        .map((e) => OrgMember(
              orgId: orgId,
              uid: '${e['id']}',
              email: '${e['email'] ?? ''}',
              displayName: '${e['name'] ?? ''}',
              role: _memberRole(e['role_in_org']),
              status: _memberStatus(e['status']),
            ))
        .toList();
  }

  @override
  Future<void> addMember(String email, {bool manager = false}) async {
    await _api.post('/api/v1/corporate/employees', body: {
      'email': email.trim(),
      'role_in_org': manager ? 'manager' : 'employee',
    });
  }

  @override
  Future<void> setMemberStatus(String orgId, String uid, String status) async {
    if (status != 'active' && status != 'suspended') {
      throw ArgumentError.value(status, 'status');
    }
    await _api.put('/api/v1/corporate/employees/${_id(uid)}',
        body: {'status': status == 'suspended' ? 'inactive' : 'active'});
  }

  LearningPath _path(Map<String, dynamic> p, String orgId) => LearningPath(
        id: '${p['id']}',
        orgId: p['organization_id'] == null ? orgId : '${p['organization_id']}',
        title: '${p['name'] ?? ''}',
        description: '${p['goal'] ?? ''}',
        status: '${p['status'] ?? 'active'}',
        courseIds: [
          for (final c in (p['courses'] as List? ?? const [])
              .whereType<Map<String, dynamic>>())
            '${c['id']}',
        ],
      );

  @override
  Future<List<LearningPath>> paths(String orgId) async {
    final body = jsonDecode(
        (await _api.get('/api/v1/corporate/learning-paths')).body);
    if (body is! List) return const [];
    return body
        .whereType<Map<String, dynamic>>()
        .map((p) => _path(p, orgId))
        .toList();
  }

  @override
  Future<void> updatePath(String pathId,
      {required String title, required String description, List<String>? courseIds}) async {
    await _api.put('/api/v1/corporate/learning-paths/${_id(pathId)}', body: {
      'name': title.trim(),
      'goal': description.trim(),
      if (courseIds != null) 'course_ids': [for (final id in courseIds) _id(id)],
    });
  }

  /// New paths start as drafts (they may have no courses yet).
  @override
  Future<void> createPath(String orgId,
      {required String title,
      required String description,
      List<String> courseIds = const []}) async {
    await _api.post('/api/v1/corporate/learning-paths', body: {
      'name': title.trim(),
      'goal': description.trim(),
      'course_ids': [for (final id in courseIds) _id(id)],
      'status': 'draft',
    });
  }

  @override
  Future<List<LearningPath>> myPaths() async {
    final body =
        jsonDecode((await _api.get('/api/v1/me/learning-paths')).body);
    if (body is! List) return const [];
    return body
        .whereType<Map<String, dynamic>>()
        .map((p) => _path({...p, 'status': 'active'}, ''))
        .toList();
  }

  @override
  Future<void> setPathStatus(String pathId, String status) async {
    if (!const {'draft', 'active', 'archived'}.contains(status)) {
      throw ArgumentError.value(status, 'status');
    }
    await _api.put('/api/v1/corporate/learning-paths/${_id(pathId)}',
        body: {'status': status});
  }

  @override
  Future<List<TeamMemberProgress>> teamProgress() async {
    return (await _employees())
        .map((e) => TeamMemberProgress(
              uid: '${e['id']}',
              displayName: '${e['name'] ?? ''}',
              email: '${e['email'] ?? ''}',
              memberStatus: _memberStatus(e['status']),
              enrolledCourses: (e['courses_enrolled'] as num?)?.toInt() ?? 0,
              completedCourses: (e['courses_completed'] as num?)?.toInt() ?? 0,
            ))
        .toList();
  }
}
