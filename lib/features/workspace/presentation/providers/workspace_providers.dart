import 'package:cloud_firestore/cloud_firestore.dart';
import 'package:cloud_functions/cloud_functions.dart';
import 'package:firebase_auth/firebase_auth.dart' as fb;
import 'package:flutter_riverpod/flutter_riverpod.dart';
import '../../../../core/functions/cloud_callables.dart';
import '../../../../core/config/api_config.dart';
import '../../../../core/network/api_providers.dart';
import '../../data/rest_admin_repository.dart';
import '../../data/rest_org_repository.dart';
import '../../data/rest_recruitment_repository.dart';
import '../../data/workspace_repositories.dart';
import '../../domain/workspace_models.dart';

/// Go + MySQL API when API_BASE_URL is defined, Firebase otherwise.
final orgRepositoryProvider = Provider<OrgRepository>((ref) {
  if (ref.watch(useRestBackendProvider)) {
    return RestOrgRepository(ref.watch(apiClientProvider));
  }
  return FirebaseOrgRepository(
    firestore: FirebaseFirestore.instance,
    auth: fb.FirebaseAuth.instance,
    functions: FirebaseFunctions.instance,
    callables: ref.watch(cloudCallablesProvider),
  );
});

/// Go + MySQL API when API_BASE_URL is defined, Firebase otherwise.
final recruitmentRepositoryProvider = Provider<RecruitmentRepository>((ref) {
  if (ref.watch(useRestBackendProvider)) {
    return RestRecruitmentRepository(ref.watch(apiClientProvider));
  }
  return FirebaseRecruitmentRepository(
    firestore: FirebaseFirestore.instance,
    auth: fb.FirebaseAuth.instance,
  );
});

/// Go + MySQL API when API_BASE_URL is defined, Firebase otherwise.
final adminRepositoryProvider = Provider<AdminRepository>((ref) {
  if (ref.watch(useRestBackendProvider)) {
    return RestAdminRepository(ref.watch(apiClientProvider));
  }
  return FirebaseAdminRepository(
    firestore: FirebaseFirestore.instance,
    auth: fb.FirebaseAuth.instance,
    functions: FirebaseFunctions.instance,
    callables: ref.watch(cloudCallablesProvider),
  );
});

// ---- Corporate ----
final staffMembershipProvider = FutureProvider.autoDispose<OrgMember?>(
    (ref) => ref.watch(orgRepositoryProvider).myStaffMembership());

final orgMembersProvider = FutureProvider.autoDispose<List<OrgMember>>((ref) async {
  final me = await ref.watch(staffMembershipProvider.future);
  if (me == null) return const [];
  return ref.watch(orgRepositoryProvider).members(me.orgId);
});

final learningPathsProvider = FutureProvider.autoDispose<List<LearningPath>>((ref) async {
  final me = await ref.watch(staffMembershipProvider.future);
  if (me == null) return const [];
  return ref.watch(orgRepositoryProvider).paths(me.orgId);
});

/// Active learning paths for the signed-in member (any role).
final myLearningPathsProvider = FutureProvider.autoDispose<List<LearningPath>>(
    (ref) => ref.watch(orgRepositoryProvider).myPaths());

final teamProgressProvider = FutureProvider.autoDispose<List<TeamMemberProgress>>(
    (ref) => ref.watch(orgRepositoryProvider).teamProgress());

// ---- Recruitment ----
final myJobsProvider = FutureProvider.autoDispose<List<JobPosting>>(
    (ref) => ref.watch(recruitmentRepositoryProvider).myJobs());

final jobApplicationsProvider = FutureProvider.autoDispose<List<JobApplication>>(
    (ref) => ref.watch(recruitmentRepositoryProvider).applications());

// ---- Administration ----
final adminUsersProvider = FutureProvider.autoDispose<List<AdminUser>>(
    (ref) => ref.watch(adminRepositoryProvider).users());

final pendingInstructorApplicationsProvider =
    FutureProvider.autoDispose<List<InstructorApplication>>(
        (ref) => ref.watch(adminRepositoryProvider).pendingInstructorApplications());

final pendingCoursesProvider = FutureProvider.autoDispose<List<PendingCourse>>(
    (ref) => ref.watch(adminRepositoryProvider).pendingCourses());

final salesTodayProvider = FutureProvider.autoDispose<SalesToday>(
    (ref) => ref.watch(adminRepositoryProvider).salesToday());

final adminPayoutsProvider = FutureProvider.autoDispose<List<AdminPayout>>(
    (ref) => ref.watch(adminRepositoryProvider).payouts());

final auditLogProvider = FutureProvider.autoDispose<List<AuditEntry>>(
    (ref) => ref.watch(adminRepositoryProvider).auditLog());

// ---- Catalog administration (Go API) ----
final adminPaymentsProvider = FutureProvider.autoDispose<List<AdminPayment>>(
    (ref) => ref.watch(adminRepositoryProvider).payments());

/// Review moderation filter: free text and "rating at most" (0 = any).
final adminReviewFilterProvider = StateProvider.autoDispose<({String query, int maxRating})>(
    (ref) => (query: '', maxRating: 0));

final adminReviewsProvider = FutureProvider.autoDispose<List<AdminReview>>((ref) {
  final f = ref.watch(adminReviewFilterProvider);
  return ref.watch(adminRepositoryProvider).reviews(query: f.query, maxRating: f.maxRating);
});

/// Report queue filter: open, reviewed, dismissed or all.
final adminReportStatusProvider = StateProvider.autoDispose<String>((ref) => 'open');

final adminContentReportsProvider = FutureProvider.autoDispose<List<AdminContentReport>>(
    (ref) => ref.watch(adminRepositoryProvider).contentReports(status: ref.watch(adminReportStatusProvider)));

final adminCategoriesProvider = FutureProvider.autoDispose<List<AdminCategory>>(
    (ref) => ref.watch(adminRepositoryProvider).categories());

// ---- Roles & permissions, system settings (Go API, super admin) ----
final adminRolesProvider = FutureProvider.autoDispose<RolesOverview>(
    (ref) => ref.watch(adminRepositoryProvider).roles());

final adminSettingsProvider = FutureProvider.autoDispose<List<AppSetting>>(
    (ref) => ref.watch(adminRepositoryProvider).settings());
