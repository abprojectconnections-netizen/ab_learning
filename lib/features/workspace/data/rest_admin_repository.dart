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

  // ---- payments, reviews, categories --------------------------------------

  @override
  bool get supportsCatalog => true;

  static double _num(Object? v) => v is num ? v.toDouble() : double.tryParse('$v') ?? 0;

  @override
  Future<List<AdminPayment>> payments({String status = ''}) async {
    final path = status.isEmpty
        ? '/api/v1/admin/payments'
        : Uri(path: '/api/v1/admin/payments', queryParameters: {'status': status}).toString();
    return _list((await _api.get(path)).body)
        .map((p) => AdminPayment(
              id: '${p['id']}',
              orderCode: '${p['order_code'] ?? ''}',
              userEmail: '${p['user_email'] ?? ''}',
              amount: _num(p['amount']),
              refundedAmount: _num(p['refunded_amount']),
              method: '${p['method'] ?? ''}',
              status: '${p['status'] ?? ''}',
              orderStatus: '${p['order_status'] ?? ''}',
              paidAt: DateTime.tryParse('${p['paid_at'] ?? ''}')?.toLocal(),
            ))
        .toList();
  }

  @override
  Future<void> refundPayment(String paymentId, {double? amount, required String reason}) async {
    await _api.post('/api/v1/admin/payments/${_id(paymentId)}/refund', body: {
      if (amount != null) 'amount': amount,
      'reason': reason.trim(),
    });
  }

  @override
  Future<List<AdminReview>> reviews({String query = '', int maxRating = 0}) async {
    final q = {
      if (query.trim().isNotEmpty) 'q': query.trim(),
      if (maxRating > 0) 'max_rating': '$maxRating',
    };
    final path = Uri(path: '/api/v1/admin/reviews', queryParameters: q.isEmpty ? null : q).toString();
    return _list((await _api.get(path)).body)
        .map((r) => AdminReview(
              id: '${r['id']}',
              courseId: '${r['course_id']}',
              courseTitle: '${r['course_title'] ?? ''}',
              reviewerName: '${r['reviewer_name'] ?? ''}',
              reviewerEmail: '${r['reviewer_email'] ?? ''}',
              rating: (r['rating'] as num?)?.toInt() ?? 0,
              comment: '${r['comment'] ?? ''}',
              createdAt: DateTime.tryParse('${r['created_at'] ?? ''}')?.toLocal(),
            ))
        .toList();
  }

  @override
  Future<void> deleteReview(String reviewId) async {
    await _api.delete('/api/v1/admin/reviews/${_id(reviewId)}');
  }

  @override
  Future<List<AdminContentReport>> contentReports({String status = 'open'}) async {
    return _list((await _api.get('/api/v1/admin/reports?status=${Uri.encodeQueryComponent(status)}')).body)
        .map((r) => AdminContentReport(
              id: '${r['id']}',
              targetType: '${r['target_type'] ?? ''}',
              targetId: '${r['target_id'] ?? ''}',
              targetTitle: '${r['target_title'] ?? ''}',
              targetExists: r['target_exists'] == true,
              courseId: '${r['course_id'] ?? 0}',
              questionId: '${r['question_id'] ?? 0}',
              reason: '${r['reason'] ?? ''}',
              reporterName: '${r['reporter_name'] ?? ''}',
              reporterEmail: '${r['reporter_email'] ?? ''}',
              status: '${r['status'] ?? ''}',
              reviewNote: '${r['review_note'] ?? ''}',
              createdAt: DateTime.tryParse('${r['created_at']}')?.toLocal(),
            ))
        .toList();
  }

  @override
  Future<int> resolveContentReport(String reportId, {required String action, String note = ''}) async {
    final res = await _api.post('/api/v1/admin/reports/${_id(reportId)}/resolve', body: {'status': action, 'note': note});
    final body = jsonDecode(res.body);
    return body is Map<String, dynamic> ? (body['closed'] as num?)?.toInt() ?? 0 : 0;
  }

  @override
  Future<List<AdminCategory>> categories() async {
    return _list((await _api.get('/api/v1/admin/categories')).body)
        .map((c) => AdminCategory(
              id: '${c['id']}',
              nameTh: '${c['name_th'] ?? ''}',
              nameEn: '${c['name_en'] ?? ''}',
              slug: '${c['slug'] ?? ''}',
              courseCount: (c['course_count'] as num?)?.toInt() ?? 0,
            ))
        .toList();
  }

  @override
  Future<void> saveCategory({String? id, required String nameTh, required String nameEn, String slug = ''}) async {
    final body = {'name_th': nameTh.trim(), 'name_en': nameEn.trim(), 'slug': slug.trim()};
    if (id == null) {
      await _api.post('/api/v1/admin/categories', body: body);
    } else {
      await _api.put('/api/v1/admin/categories/${_id(id)}', body: body);
    }
  }

  @override
  Future<void> deleteCategory(String id) async {
    await _api.delete('/api/v1/admin/categories/${_id(id)}');
  }

  // ---- roles & permissions, settings ---------------------------------------

  @override
  Future<RolesOverview> roles() async {
    final d = jsonDecode((await _api.get('/api/v1/admin/roles')).body) as Map<String, dynamic>;
    List<Map<String, dynamic>> maps(Object? v) => v is List ? v.whereType<Map<String, dynamic>>().toList() : const [];
    List<String> strings(Object? v) => v is List ? v.map((e) => '$e').toList() : const [];
    return RolesOverview(
      roles: maps(d['roles'])
          .map((r) => AdminRole(
                code: '${r['code']}',
                nameTh: '${r['name_th'] ?? ''}',
                nameEn: '${r['name_en'] ?? ''}',
                userCount: (r['user_count'] as num?)?.toInt() ?? 0,
                permissions: strings(r['permissions']),
                locked: r['locked'] == true,
              ))
          .toList(),
      permissions: maps(d['permissions'])
          .map((p) => AdminPermission(code: '${p['code']}', description: '${p['description'] ?? ''}'))
          .toList(),
      nonGrantable: strings(d['non_grantable']).toSet(),
    );
  }

  @override
  Future<void> setRolePermissions(String roleCode, List<String> permissions) async {
    await _api.put('/api/v1/admin/roles/${Uri.encodeComponent(roleCode)}/permissions',
        body: {'permissions': permissions});
  }

  @override
  Future<List<AppSetting>> settings() async {
    double? opt(Object? v) => v is num ? v.toDouble() : null;
    return _list((await _api.get('/api/v1/admin/settings')).body)
        .map((s) => AppSetting(
              key: '${s['key']}',
              value: s['value'],
              description: '${s['description'] ?? ''}',
              editable: s['editable'] == true,
              managedBy: '${s['managed_by'] ?? ''}',
              note: '${s['note'] ?? ''}',
              min: opt(s['min']),
              max: opt(s['max']),
              updatedBy: '${s['updated_by'] ?? ''}',
            ))
        .toList();
  }

  @override
  Future<void> updateSetting(String key, num value) async {
    await _api.put('/api/v1/admin/settings/${Uri.encodeComponent(key)}', body: {'value': value});
  }
}
