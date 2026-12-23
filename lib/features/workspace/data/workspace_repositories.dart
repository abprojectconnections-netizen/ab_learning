// lib/features/workspace/data/workspace_repositories.dart
import 'package:cloud_firestore/cloud_firestore.dart';
import 'package:cloud_functions/cloud_functions.dart';
import '../../../core/functions/cloud_callables.dart';
import 'package:firebase_auth/firebase_auth.dart';
import '../domain/workspace_models.dart';

String _uidOf(FirebaseAuth auth) {
  final uid = auth.currentUser?.uid;
  if (uid == null) throw StateError('Sign in required.');
  return uid;
}

// ---------------------------------------------------------------------------
// Corporate learning
// ---------------------------------------------------------------------------

abstract class OrgRepository {
  /// The caller's active membership (admin or manager), or null.
  Future<OrgMember?> myStaffMembership();
  Future<List<OrgMember>> members(String orgId);
  Future<void> addMember(String email, {bool manager = false});
  Future<void> setMemberStatus(String orgId, String uid, String status);
  Future<List<LearningPath>> paths(String orgId);
  Future<void> createPath(String orgId,
      {required String title,
      required String description,
      List<String> courseIds = const []});

  /// Active learning paths of every organization the signed-in user belongs to.
  Future<List<LearningPath>> myPaths();
  Future<void> setPathStatus(String pathId, String status);

  /// Edits a path's title and description; [courseIds], when given,
  /// replaces its course list.
  Future<void> updatePath(String pathId,
      {required String title, required String description, List<String>? courseIds});
  Future<List<TeamMemberProgress>> teamProgress();
}

class FirebaseOrgRepository implements OrgRepository {
  FirebaseOrgRepository({
    required FirebaseFirestore firestore,
    required FirebaseAuth auth,
    required FirebaseFunctions functions,
    CloudCallables? callables,
  })  : _db = firestore,
        _auth = auth,
        _callables = callables ?? FirebaseCloudCallables(functions);

  final FirebaseFirestore _db;
  final FirebaseAuth _auth;
  final CloudCallables _callables;

  OrgMember _member(Map<String, dynamic> d) => OrgMember(
        orgId: d['orgId'] as String? ?? '',
        uid: d['uid'] as String? ?? '',
        email: d['email'] as String? ?? '',
        displayName: d['displayName'] as String? ?? '',
        role: d['role'] as String? ?? 'member',
        status: d['status'] as String? ?? 'active',
      );

  @override
  Future<OrgMember?> myStaffMembership() async {
    final result = await _db
        .collection('org_members')
        .where('uid', isEqualTo: _uidOf(_auth))
        .where('status', isEqualTo: 'active')
        .get();
    for (final doc in result.docs) {
      final m = _member(doc.data());
      if (m.role == 'admin' || m.role == 'manager') return m;
    }
    return null;
  }

  @override
  Future<List<OrgMember>> members(String orgId) async {
    final result = await _db
        .collection('org_members')
        .where('orgId', isEqualTo: orgId)
        .orderBy('createdAt', descending: true)
        .get();
    return result.docs.map((d) => _member(d.data())).toList();
  }

  @override
  Future<void> addMember(String email, {bool manager = false}) async {
    await _callables.call(
        'addOrgMember', {'email': email, 'role': manager ? 'manager' : 'member'});
  }

  @override
  Future<void> setMemberStatus(String orgId, String uid, String status) {
    return _db.collection('org_members').doc('${orgId}_$uid').update({
      'status': status,
      'updatedAt': FieldValue.serverTimestamp(),
    });
  }

  LearningPath _pathFrom(QueryDocumentSnapshot<Map<String, dynamic>> doc) {
    final d = doc.data();
    return LearningPath(
      id: doc.id,
      orgId: d['orgId'] as String? ?? '',
      title: d['title'] as String? ?? '',
      description: d['description'] as String? ?? '',
      status: d['status'] as String? ?? 'draft',
      courseIds: (d['courseIds'] as List?)?.whereType<String>().toList() ?? const [],
    );
  }

  @override
  Future<List<LearningPath>> paths(String orgId) async {
    final result = await _db
        .collection('learning_paths')
        .where('orgId', isEqualTo: orgId)
        .orderBy('createdAt', descending: true)
        .get();
    return result.docs.map(_pathFrom).toList();
  }

  @override
  Future<List<LearningPath>> myPaths() async {
    // Membership query is allowed because each document's uid is the caller's.
    final memberships = await _db
        .collection('org_members')
        .where('uid', isEqualTo: _uidOf(_auth))
        .get();
    final orgIds = memberships.docs
        .where((m) => m.data()['status'] == 'active')
        .map((m) => m.data()['orgId'] as String?)
        .whereType<String>()
        .toSet();
    final paths = <LearningPath>[];
    for (final orgId in orgIds) {
      final result = await _db
          .collection('learning_paths')
          .where('orgId', isEqualTo: orgId)
          .orderBy('createdAt', descending: true)
          .get();
      paths.addAll(result.docs.map(_pathFrom).where((p) => p.status == 'active'));
    }
    return paths;
  }

  @override
  Future<void> createPath(String orgId,
      {required String title,
      required String description,
      List<String> courseIds = const []}) async {
    await _db.collection('learning_paths').add({
      'orgId': orgId,
      'title': title.trim(),
      'description': description.trim(),
      if (courseIds.isNotEmpty) 'courseIds': courseIds,
      'status': 'draft',
      'createdBy': _uidOf(_auth),
      'createdAt': FieldValue.serverTimestamp(),
    });
  }

  @override
  Future<void> updatePath(String pathId,
      {required String title, required String description, List<String>? courseIds}) {
    return _db.collection('learning_paths').doc(pathId).update({
      'title': title.trim(),
      'description': description.trim(),
      if (courseIds != null) 'courseIds': courseIds,
      'updatedAt': FieldValue.serverTimestamp(),
    });
  }

  @override
  Future<void> setPathStatus(String pathId, String status) {
    return _db.collection('learning_paths').doc(pathId).update({
      'status': status,
      'updatedAt': FieldValue.serverTimestamp(),
    });
  }

  @override
  Future<List<TeamMemberProgress>> teamProgress() async {
    final data = await _callables.call('getOrgTeamProgress');
    final rows = (data['members'] as List<Object?>? ?? const [])
        .cast<Map<Object?, Object?>>();
    return rows
        .map((r) => TeamMemberProgress(
              uid: r['uid'] as String? ?? '',
              displayName: r['displayName'] as String? ?? '',
              email: r['email'] as String? ?? '',
              memberStatus: r['memberStatus'] as String? ?? 'active',
              enrolledCourses: (r['enrolledCourses'] as num?)?.toInt() ?? 0,
              completedCourses: (r['completedCourses'] as num?)?.toInt() ?? 0,
            ))
        .toList();
  }
}

// ---------------------------------------------------------------------------
// Recruitment
// ---------------------------------------------------------------------------

abstract class RecruitmentRepository {
  Future<List<JobPosting>> myJobs();
  Future<void> createJob({required String title, required String location});
  Future<void> setJobStatus(String jobId, String status);

  /// Edits an own job's title, location and (Go API only) description.
  Future<void> updateJob(String jobId,
      {required String title, required String location, String description = ''});
  Future<List<JobApplication>> applications();
  Future<void> setApplicationStatus(String applicationId, String status);
}

class FirebaseRecruitmentRepository implements RecruitmentRepository {
  FirebaseRecruitmentRepository({
    required FirebaseFirestore firestore,
    required FirebaseAuth auth,
  })  : _db = firestore,
        _auth = auth;

  final FirebaseFirestore _db;
  final FirebaseAuth _auth;

  @override
  Future<List<JobPosting>> myJobs() async {
    final result = await _db
        .collection('job_postings')
        .where('employerId', isEqualTo: _uidOf(_auth))
        .orderBy('createdAt', descending: true)
        .get();
    return result.docs.map((doc) {
      final d = doc.data();
      return JobPosting(
        id: doc.id,
        title: d['title'] as String? ?? '',
        location: d['location'] as String? ?? '',
        status: d['status'] as String? ?? 'open',
      );
    }).toList();
  }

  @override
  Future<void> createJob({required String title, required String location}) async {
    await _db.collection('job_postings').add({
      'employerId': _uidOf(_auth),
      'title': title.trim(),
      'location': location.trim(),
      'status': 'open',
      'createdAt': FieldValue.serverTimestamp(),
    });
  }

  /// Firestore job postings have no description field (rules allow title
  /// and location only).
  @override
  Future<void> updateJob(String jobId,
      {required String title, required String location, String description = ''}) {
    return _db.collection('job_postings').doc(jobId).update({
      'title': title.trim(),
      'location': location.trim(),
      'updatedAt': FieldValue.serverTimestamp(),
    });
  }

  @override
  Future<void> setJobStatus(String jobId, String status) {
    return _db.collection('job_postings').doc(jobId).update({
      'status': status,
      'updatedAt': FieldValue.serverTimestamp(),
    });
  }

  @override
  Future<List<JobApplication>> applications() async {
    final result = await _db
        .collection('job_applications')
        .where('employerId', isEqualTo: _uidOf(_auth))
        .orderBy('createdAt', descending: true)
        .get();
    return result.docs.map((doc) {
      final d = doc.data();
      return JobApplication(
        id: doc.id,
        jobId: d['jobId'] as String? ?? '',
        candidateName: d['candidateName'] as String? ?? '',
        status: d['status'] as String? ?? 'new',
      );
    }).toList();
  }

  @override
  Future<void> setApplicationStatus(String applicationId, String status) {
    return _db.collection('job_applications').doc(applicationId).update({
      'status': status,
      'updatedAt': FieldValue.serverTimestamp(),
    });
  }
}

// ---------------------------------------------------------------------------
// Administration
// ---------------------------------------------------------------------------

abstract class AdminRepository {
  Future<List<AdminUser>> users();
  Future<void> setUserStatus(String uid, String status);

  /// Unlinks the account from its Firebase user so its next Firebase
  /// sign-in links again (Go API with AUTH_PROVIDER=firebase only).
  Future<void> unlinkFirebase(String uid, {required String reason});
  Future<void> setUserRole(String uid, String role); // super admin only
  Future<List<InstructorApplication>> pendingInstructorApplications();
  Future<void> approveInstructorApplication(String applicationId);
  Future<List<PendingCourse>> pendingCourses();
  Future<void> reviewCourse(String courseId, {required bool approve});
  Future<SalesToday> salesToday();
  Future<List<AuditEntry>> auditLog({int limit = 50});

  /// Instructor payout requests, pending first.
  Future<List<AdminPayout>> payouts();

  /// Records that a pending payout was paid outside the platform (e.g. a bank
  /// transfer). [reference] is the transfer reference; nothing is moved here.
  Future<void> markPayoutPaid(String payoutId, String reference);

  /// Payments, reviews and categories are managed through the Go API; the
  /// Firebase build has no such admin endpoints (the tabs say so).
  bool get supportsCatalog;

  Future<List<AdminPayment>> payments({String status = ''});

  /// Refunds [amount] (everything still refundable when null) back to the
  /// buyer through the payment provider (sandbox/test mode locally).
  Future<void> refundPayment(String paymentId, {double? amount, required String reason});

  Future<List<AdminReview>> reviews({String query = '', int maxRating = 0});
  Future<void> deleteReview(String reviewId);

  /// Content reports; [status] is open, reviewed, dismissed or all.
  Future<List<AdminContentReport>> contentReports({String status = 'open'});

  /// Closes a report and every other open report on the same content:
  /// [action] is 'reviewed', 'dismissed' or 'remove' (delete the reported
  /// question or answer). Returns how many reports were closed.
  Future<int> resolveContentReport(String reportId, {required String action, String note = ''});

  Future<List<AdminCategory>> categories();

  /// Creates a category, or edits it when [id] is given. An empty [slug] is
  /// derived from the English name by the server.
  Future<void> saveCategory({String? id, required String nameTh, required String nameEn, String slug = ''});

  /// Deletes an unused category (the server refuses while courses use it).
  Future<void> deleteCategory(String id);

  /// Roles and their permissions (super admin; role.manage).
  Future<RolesOverview> roles();

  /// Replaces the permissions of [roleCode] (e.g. ADMIN). The server refuses
  /// the super admin role and role.manage.
  Future<void> setRolePermissions(String roleCode, List<String> permissions);

  /// System settings (super admin; settings.manage).
  Future<List<AppSetting>> settings();

  /// Changes a numeric setting; the server checks its range.
  Future<void> updateSetting(String key, num value);
}

class FirebaseAdminRepository implements AdminRepository {
  FirebaseAdminRepository({
    required FirebaseFirestore firestore,
    required FirebaseAuth auth,
    required FirebaseFunctions functions,
    CloudCallables? callables,
  })  : _db = firestore,
        _auth = auth,
        _callables = callables ?? FirebaseCloudCallables(functions);

  final FirebaseFirestore _db;
  final FirebaseAuth _auth;
  final CloudCallables _callables;

  @override
  Future<List<AdminUser>> users() async {
    final result = await _db.collection('users').limit(200).get();
    return result.docs.map((doc) {
      final d = doc.data();
      return AdminUser(
        uid: doc.id,
        email: d['email'] as String? ?? '',
        displayName: d['displayName'] as String? ?? '',
        role: d['role'] as String? ?? 'learner',
        status: d['status'] as String? ?? 'active',
      );
    }).toList();
  }

  @override
  Future<void> setUserStatus(String uid, String status) async {
    await _callables.call('adminSetUserStatus', {'uid': uid, 'status': status});
  }

  @override
  Future<void> setUserRole(String uid, String role) async {
    await _callables.call('setUserRole', {'uid': uid, 'role': role});
  }

  @override
  Future<void> unlinkFirebase(String uid, {required String reason}) =>
      throw UnsupportedError(
          'Firebase links exist only with the Go API backend (AUTH_PROVIDER=firebase).');

  @override
  Future<List<InstructorApplication>> pendingInstructorApplications() async {
    final result = await _db
        .collection('instructor_applications')
        .where('status', isEqualTo: 'pending')
        .orderBy('createdAt', descending: true)
        .get();
    return result.docs.map((doc) {
      final d = doc.data();
      return InstructorApplication(
        id: doc.id,
        uid: d['uid'] as String? ?? '',
        displayName: d['displayName'] as String? ?? '',
        experience: d['experience'] as String? ?? '',
      );
    }).toList();
  }

  @override
  Future<void> approveInstructorApplication(String applicationId) async {
    await _callables
        .call('approveInstructorApplication', {'applicationId': applicationId});
  }

  @override
  Future<List<PendingCourse>> pendingCourses() async {
    final result = await _db
        .collection('courses')
        .where('status', isEqualTo: 'pending_review')
        .orderBy('updatedAt', descending: true)
        .get();
    return result.docs.map((doc) {
      final d = doc.data();
      return PendingCourse(
        id: doc.id,
        title: d['title'] as String? ?? '',
        instructorName: d['instructorName'] as String? ?? '',
      );
    }).toList();
  }

  @override
  Future<void> reviewCourse(String courseId, {required bool approve}) {
    return _db.collection('courses').doc(courseId).update({
      'status': approve ? 'published' : 'rejected',
      'reviewedAt': FieldValue.serverTimestamp(),
      'reviewedBy': _uidOf(_auth),
      'updatedAt': FieldValue.serverTimestamp(),
    });
  }

  @override
  Future<List<AdminPayout>> payouts() async {
    final result = await _db
        .collection('payouts')
        .orderBy('requestedAt', descending: true)
        .limit(100)
        .get();
    final names = <String, String>{};
    final out = <AdminPayout>[];
    for (final doc in result.docs) {
      final d = doc.data();
      final uid = '${d['instructorId'] ?? ''}';
      if (uid.isNotEmpty && !names.containsKey(uid)) {
        final user = await _db.collection('users').doc(uid).get();
        names[uid] = (user.data()?['displayName'] as String?) ??
            (user.data()?['email'] as String?) ??
            uid;
      }
      out.add(AdminPayout(
        id: doc.id,
        instructorName: names[uid] ?? uid,
        amount: (d['amount'] as num?)?.toDouble() ?? 0,
        status: '${d['status'] ?? 'pending'}',
        requestedAt: (d['requestedAt'] as Timestamp?)?.toDate(),
      ));
    }
    out.sort((a, b) => (b.isPending ? 1 : 0) - (a.isPending ? 1 : 0));
    return out;
  }

  @override
  Future<void> markPayoutPaid(String payoutId, String reference) async {
    await _callables.call(
        'markPayoutPaid', {'payoutId': payoutId, 'reference': reference.trim()});
  }

  @override
  Future<SalesToday> salesToday() async {
    final now = DateTime.now();
    final start = DateTime(now.year, now.month, now.day);
    final result = await _db
        .collection('sales')
        .where('createdAt', isGreaterThanOrEqualTo: Timestamp.fromDate(start))
        .get();
    var total = 0.0;
    for (final doc in result.docs) {
      if (doc.data()['status'] == 'paid') {
        total += (doc.data()['amount'] as num?)?.toDouble() ?? 0;
      }
    }
    return SalesToday(count: result.size, total: total);
  }

  @override
  Future<List<AuditEntry>> auditLog({int limit = 50}) async {
    final result = await _db
        .collection('audit_logs')
        .orderBy('createdAt', descending: true)
        .limit(limit)
        .get();
    return result.docs.map((doc) {
      final d = doc.data();
      return AuditEntry(
        id: doc.id,
        action: d['action'] as String? ?? '',
        actorUid: d['actorUid'] as String? ?? '',
        targetType: d['targetType'] as String? ?? '',
        createdAt: (d['createdAt'] as Timestamp?)?.toDate(),
      );
    }).toList();
  }

  @override
  bool get supportsCatalog => false;

  static Never _goApiOnly() =>
      throw UnsupportedError('Payments, reviews, categories, roles and settings are managed through the Go API.');

  @override
  Future<List<AdminPayment>> payments({String status = ''}) async => _goApiOnly();

  @override
  Future<void> refundPayment(String paymentId, {double? amount, required String reason}) async => _goApiOnly();

  @override
  Future<List<AdminReview>> reviews({String query = '', int maxRating = 0}) async => _goApiOnly();

  @override
  Future<void> deleteReview(String reviewId) async => _goApiOnly();

  @override
  Future<List<AdminContentReport>> contentReports({String status = 'open'}) async => _goApiOnly();

  @override
  Future<int> resolveContentReport(String reportId, {required String action, String note = ''}) async => _goApiOnly();

  @override
  Future<List<AdminCategory>> categories() async => _goApiOnly();

  @override
  Future<void> saveCategory({String? id, required String nameTh, required String nameEn, String slug = ''}) async =>
      _goApiOnly();

  @override
  Future<void> deleteCategory(String id) async => _goApiOnly();

  @override
  Future<RolesOverview> roles() async => _goApiOnly();

  @override
  Future<void> setRolePermissions(String roleCode, List<String> permissions) async => _goApiOnly();

  @override
  Future<List<AppSetting>> settings() async => _goApiOnly();

  @override
  Future<void> updateSetting(String key, num value) async => _goApiOnly();
}
