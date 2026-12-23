// test/support/fake_workspace.dart
//
// Stateful in-memory repositories for widget tests of the role workspaces.
import 'package:ab_learning/features/workspace/data/workspace_repositories.dart';
import 'package:ab_learning/features/workspace/domain/workspace_models.dart';

class FakeOrgRepository implements OrgRepository {
  final List<OrgMember> _members = [
    const OrgMember(orgId: 'org1', uid: 'admin-1', email: 'admin@acme.co', displayName: 'Acme Admin', role: 'admin', status: 'active'),
  ];
  final List<LearningPath> _paths = [];

  @override
  Future<OrgMember?> myStaffMembership() async => _members.first;

  @override
  Future<List<OrgMember>> members(String orgId) async => List.of(_members);

  @override
  Future<void> addMember(String email, {bool manager = false}) async {
    _members.add(OrgMember(
      orgId: 'org1',
      uid: 'uid-${_members.length}',
      email: email,
      displayName: email.split('@').first,
      role: manager ? 'manager' : 'member',
      status: 'active',
    ));
  }

  @override
  Future<void> setMemberStatus(String orgId, String uid, String status) async {
    final i = _members.indexWhere((m) => m.uid == uid);
    final m = _members[i];
    _members[i] = OrgMember(orgId: m.orgId, uid: m.uid, email: m.email, displayName: m.displayName, role: m.role, status: status);
  }

  @override
  Future<List<LearningPath>> paths(String orgId) async => List.of(_paths);

  @override
  Future<void> createPath(String orgId, {required String title, required String description, List<String> courseIds = const []}) async {
    _paths.add(LearningPath(id: 'p${_paths.length}', orgId: orgId, title: title, description: description, status: 'draft', courseIds: courseIds));
  }

  @override
  Future<List<LearningPath>> myPaths() async => _paths.where((p) => p.status == 'active').toList();

  void addActivePath(LearningPath path) => _paths.add(path);

  @override
  Future<void> setPathStatus(String pathId, String status) async {}

  @override
  Future<void> updatePath(String pathId,
      {required String title, required String description, List<String>? courseIds}) async {
    final i = _paths.indexWhere((p) => p.id == pathId);
    final p = _paths[i];
    _paths[i] = LearningPath(
        id: p.id, orgId: p.orgId, title: title, description: description, status: p.status, courseIds: courseIds ?? p.courseIds);
  }

  @override
  Future<List<TeamMemberProgress>> teamProgress() async => _members
      .map((m) => TeamMemberProgress(uid: m.uid, displayName: m.displayName, email: m.email, memberStatus: m.status, enrolledCourses: 0, completedCourses: 0))
      .toList();
}

class FakeRecruitmentRepository implements RecruitmentRepository {
  final List<JobPosting> _jobs = [];

  @override
  Future<List<JobPosting>> myJobs() async => List.of(_jobs);

  @override
  Future<void> createJob({required String title, required String location}) async {
    _jobs.add(JobPosting(id: 'j${_jobs.length}', title: title, location: location, status: 'open'));
  }

  @override
  Future<void> setJobStatus(String jobId, String status) async {}

  @override
  Future<void> updateJob(String jobId,
      {required String title, required String location, String description = ''}) async {
    final i = _jobs.indexWhere((j) => j.id == jobId);
    _jobs[i] = JobPosting(id: jobId, title: title, location: location, status: _jobs[i].status, description: description);
  }

  @override
  Future<List<JobApplication>> applications() async => const [];

  @override
  Future<void> setApplicationStatus(String applicationId, String status) async {}
}

class FakeAdminRepository implements AdminRepository {
  final List<AdminPayout> payoutList = [
    const AdminPayout(id: 'p1', instructorName: 'Nina', amount: 1500, status: 'pending'),
  ];
  String? lastPaidReference;

  @override
  Future<List<AdminPayout>> payouts() async => List.of(payoutList);

  @override
  Future<void> markPayoutPaid(String payoutId, String reference) async {
    final i = payoutList.indexWhere((p) => p.id == payoutId);
    final p = payoutList[i];
    payoutList[i] = AdminPayout(id: p.id, instructorName: p.instructorName, amount: p.amount, status: 'paid');
    lastPaidReference = reference;
  }

  final List<PendingCourse> _pending = [
    const PendingCourse(id: 'c1', title: 'Flutter พื้นฐาน', instructorName: 'Somchai'),
  ];
  String? lastReview;

  @override
  Future<List<AdminUser>> users() async => const [];

  @override
  Future<void> setUserStatus(String uid, String status) async {}

  @override
  Future<void> setUserRole(String uid, String role) async {}

  String? lastUnlink;

  @override
  Future<void> unlinkFirebase(String uid, {required String reason}) async {
    lastUnlink = '$uid:$reason';
  }

  @override
  Future<List<InstructorApplication>> pendingInstructorApplications() async => const [];

  @override
  Future<void> approveInstructorApplication(String applicationId) async {}

  @override
  Future<List<PendingCourse>> pendingCourses() async => List.of(_pending);

  @override
  Future<void> reviewCourse(String courseId, {required bool approve}) async {
    _pending.removeWhere((c) => c.id == courseId);
    lastReview = approve ? 'published' : 'rejected';
  }

  @override
  Future<SalesToday> salesToday() async => const SalesToday(count: 0, total: 0);

  @override
  Future<List<AuditEntry>> auditLog({int limit = 50}) async => const [];

  @override
  bool get supportsCatalog => true;

  final List<AdminPayment> paymentList = [
    const AdminPayment(id: 'pay1', orderCode: 'ORD-1', userEmail: 'ann@example.test', amount: 990, refundedAmount: 0,
        method: 'card', status: 'success', orderStatus: 'paid'),
  ];
  String? lastRefund;

  @override
  Future<List<AdminPayment>> payments({String status = ''}) async => List.of(paymentList);

  @override
  Future<void> refundPayment(String paymentId, {double? amount, required String reason}) async {
    lastRefund = '$paymentId:${amount ?? 'all'}:$reason';
    final i = paymentList.indexWhere((p) => p.id == paymentId);
    final p = paymentList[i];
    paymentList[i] = AdminPayment(id: p.id, orderCode: p.orderCode, userEmail: p.userEmail, amount: p.amount,
        refundedAmount: p.amount, method: p.method, status: 'refunded', orderStatus: 'refunded');
  }

  final List<AdminReview> reviewList = [
    const AdminReview(id: 'r1', courseId: 'c1', courseTitle: 'Flutter พื้นฐาน', reviewerName: 'Ann', reviewerEmail: 'ann@example.test',
        rating: 1, comment: 'spam link'),
  ];

  @override
  Future<List<AdminReview>> reviews({String query = '', int maxRating = 0}) async => List.of(reviewList);

  @override
  Future<void> deleteReview(String reviewId) async => reviewList.removeWhere((r) => r.id == reviewId);

  final List<AdminContentReport> reportList = [
    const AdminContentReport(
        id: 'r1', targetType: 'comment', targetId: '11', targetTitle: 'คำตอบหยาบคาย', targetExists: true,
        courseId: '3', questionId: '5', reason: 'ไม่สุภาพ', reporterName: 'Ann', reporterEmail: 'ann@example.test',
        status: 'open'),
  ];
  final resolved = <String>[];

  @override
  Future<List<AdminContentReport>> contentReports({String status = 'open'}) async =>
      reportList.where((r) => status == 'all' || r.status == status).toList();

  @override
  Future<int> resolveContentReport(String reportId, {required String action, String note = ''}) async {
    resolved.add('$reportId:$action');
    reportList.removeWhere((r) => r.id == reportId);
    return 1;
  }

  final List<AdminCategory> categoryList = [
    const AdminCategory(id: '1', nameTh: 'โปรแกรมมิ่ง', nameEn: 'Programming', slug: 'programming', courseCount: 3),
  ];

  @override
  Future<List<AdminCategory>> categories() async => List.of(categoryList);

  @override
  Future<void> saveCategory({String? id, required String nameTh, required String nameEn, String slug = ''}) async {
    final c = AdminCategory(id: id ?? '${categoryList.length + 1}', nameTh: nameTh, nameEn: nameEn,
        slug: slug.isEmpty ? nameEn.toLowerCase() : slug, courseCount: 0);
    final i = categoryList.indexWhere((x) => x.id == id);
    if (i >= 0) {
      categoryList[i] = c;
    } else {
      categoryList.add(c);
    }
  }

  @override
  Future<void> deleteCategory(String id) async => categoryList.removeWhere((c) => c.id == id);

  final List<AdminRole> roleList = [
    const AdminRole(code: 'EMPLOYER', nameTh: 'นายจ้าง', nameEn: 'Employer', userCount: 2, permissions: ['job.manage'], locked: false),
    const AdminRole(code: 'SUPER_ADMIN', nameTh: 'ผู้ดูแลระบบสูงสุด', nameEn: 'Super Admin', userCount: 1,
        permissions: ['job.manage', 'role.manage'], locked: true),
  ];
  String? lastRolePermissions;

  @override
  Future<RolesOverview> roles() async => RolesOverview(
        roles: List.of(roleList),
        permissions: const [
          AdminPermission(code: 'job.manage', description: 'Manage job postings and applications'),
          AdminPermission(code: 'role.manage', description: 'Change role permissions'),
        ],
        nonGrantable: const {'role.manage'},
      );

  @override
  Future<void> setRolePermissions(String roleCode, List<String> permissions) async {
    lastRolePermissions = '$roleCode:${permissions.join(',')}';
    final i = roleList.indexWhere((r) => r.code == roleCode);
    final r = roleList[i];
    roleList[i] = AdminRole(code: r.code, nameTh: r.nameTh, nameEn: r.nameEn, userCount: r.userCount,
        permissions: permissions, locked: r.locked);
  }

  final Map<String, num> settingValues = {'platform.fee_percent': 20};
  String? lastSetting;

  @override
  Future<List<AppSetting>> settings() async => [
        AppSetting(key: 'platform.fee_percent', value: settingValues['platform.fee_percent'], description: 'Platform fee',
            editable: true, managedBy: '', min: 0, max: 90),
        const AppSetting(key: 'payments.mode', value: 'sandbox', description: 'Payment mode', editable: false,
            managedBy: 'locked', note: 'live payments need explicit authorization'),
      ];

  @override
  Future<void> updateSetting(String key, num value) async {
    lastSetting = '$key=$value';
    settingValues[key] = value;
  }
}
