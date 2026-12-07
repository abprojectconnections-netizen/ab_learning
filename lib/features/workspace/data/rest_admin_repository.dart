// lib/features/workspace/data/rest_admin_repository.dart
import 'dart:convert';

import '../../../core/network/api_client.dart';
import '../domain/workspace_models.dart';
import 'workspace_repositories.dart';

/// Administration over the Go API. The server enforces who may do what: only
/// a super admin can change roles or modify administrator accounts.
class RestAdminRepository implements AdminRepository {
  RestAdminRepository(this._api);

  final ApiClient _api;

  static const _roleToApi = {
    'learner': 'LEARNER',
    'instructor': 'INSTRUCTOR',
    'corporate_admin': 'CORP_ADMIN',
    'corporate_manager': 'CORP_MANAGER',
    'employer': 'EMPLOYER',
    'admin': 'ADMIN',
    'super_admin': 'SUPER_ADMIN',
  };
  static final _roleFromApi = {
    for (final e in _roleToApi.entries) e.value: e.key,
  };

  /// Text sent with "send back for changes"; the API requires a reason.
  static const rejectReason = 'กรุณาปรับปรุงเนื้อหาตามแนวทางของแพลตฟอร์มแล้วส่งตรวจอีกครั้ง';

  List<Map<String, dynamic>> _list(String body) {
    final d = jsonDecode(body);
    final items = d is Map<String, dynamic> ? d['items'] : d;
    return items is List ? items.whereType<Map<String, dynamic>>().toList() : const [];
  }

  static String _name(Map<String, dynamic> m) =>
      '${m['first_name'] ?? ''} ${m['last_name'] ?? ''}'.trim();

  static int _id(String v) {
    final id = int.tryParse(v);
    if (id == null) throw ArgumentError.value(v, 'id', 'not a numeric id');
    return id;
  }

  @override
  Future<List<AdminUser>> users() async {
    final rows = _list((await _api.get('/api/v1/admin/users?limit=200')).body);
    return rows
        .map((u) => AdminUser(
              uid: '${u['id']}',
              email: '${u['email'] ?? ''}',
              displayName: _name(u),
              role: _roleFromApi['${u['role']}'] ?? 'learner',
              status: '${u['status'] ?? 'active'}',
            ))
        .toList();
  }

  @override
  Future<void> setUserStatus(String uid, String status) async {
    if (!const {'active', 'suspended', 'deactivated'}.contains(status)) {
      throw ArgumentError.value(status, 'status');
    }
    await _api.put('/api/v1/admin/users/${_id(uid)}', body: {'status': status});
  }

  @override
  Future<void> unlinkFirebase(String uid, {required String reason}) async {
    await _api.post('/api/v1/admin/users/${_id(uid)}/firebase-unlink',
        body: {'reason': reason.trim()});
  }

  @override
  Future<void> setUserRole(String uid, String role) async {
    final apiRole = _roleToApi[role];
    if (apiRole == null) throw ArgumentError.value(role, 'role');
    await _api.put('/api/v1/admin/users/${_id(uid)}', body: {'role': apiRole});
  }

  @override
  Future<List<InstructorApplication>> pendingInstructorApplications() async {
    final rows =
        _list((await _api.get('/api/v1/admin/instructors/pending')).body);
    return rows
        .map((a) => InstructorApplication(
              id: '${a['id']}',
              uid: '${a['user_id']}',
              displayName: _name(a).isEmpty ? '${a['email'] ?? ''}' : _name(a),
              experience: '',
            ))
        .toList();
  }

  @override
  Future<void> approveInstructorApplication(String applicationId) async {
    await _api.post('/api/v1/admin/instructors/${_id(applicationId)}/approve');
  }

  @override
  Future<List<PendingCourse>> pendingCourses() async {
    final rows = _list((await _api.get('/api/v1/admin/courses/pending')).body);
    return rows
        .map((c) => PendingCourse(
              id: '${c['id']}',
              title: '${c['title'] ?? ''}',
              instructorName: '${c['instructor'] ?? ''}',
            ))
        .toList();
  }

  @override
  Future<void> reviewCourse(String courseId, {required bool approve}) async {
    final id = _id(courseId);
    if (approve) {
      await _api.post('/api/v1/admin/courses/$id/approve');
    } else {
      await _api.post('/api/v1/admin/courses/$id/reject',
          body: {'reason': rejectReason});
    }
  }

  @override
  Future<SalesToday> salesToday() async {
    final d = jsonDecode((await _api.get('/api/v1/admin/sales/today')).body)
        as Map<String, dynamic>;
    return SalesToday(
      count: (d['count'] as num?)?.toInt() ?? 0,
      total: (d['total'] as num?)?.toDouble() ?? 0,
    );
  }

  @override
  Future<List<AuditEntry>> auditLog({int limit = 50}) async {
    final rows = _list(
        (await _api.get('/api/v1/admin/audit-logs?limit=${limit.clamp(1, 200)}'))
            .body);
    return rows
        .map((e) => AuditEntry(
              id: '${e['id']}',
              action: '${e['action'] ?? ''}',
              actorUid: '${e['actor_email'] ?? e['actor_id'] ?? ''}',
              targetType: '${e['target_type'] ?? ''}',
              createdAt: DateTime.tryParse('${e['created_at']}')?.toLocal(),
            ))
        .toList();
  }

  @override
  Future<List<AdminPayout>> payouts() async {
    final rows = _list((await _api.get('/api/v1/admin/payouts?limit=200')).body);
    return rows
        .map((p) => AdminPayout(
              id: '${p['id']}',
              instructorName: '${p['instructor_name'] ?? ''}',
              amount: (p['amount'] as num?)?.toDouble() ?? 0,
              status: p['status'] == 'paid' ? 'paid' : 'pending',
              requestedAt: DateTime.tryParse('${p['requested_on']}'),
            ))
        .toList();
  }

  @override
  Future<void> markPayoutPaid(String payoutId, String reference) async {
    final ref = reference.trim();
    if (ref.length < 3 || ref.length > 150) {
      throw ArgumentError.value(reference, 'reference', 'must be 3-150 characters');
    }
    await _api.post('/api/v1/admin/payouts/${_id(payoutId)}/paid',
        body: {'reference': ref});
  }
}
