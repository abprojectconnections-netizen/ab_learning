// lib/features/workspace/domain/workspace_models.dart
// Read models for the corporate, recruitment and administration workspaces.

class OrgMember {
  final String orgId;
  final String uid;
  final String email;
  final String displayName;
  final String role; // admin | manager | member
  final String status; // active | suspended
  const OrgMember({
    required this.orgId,
    required this.uid,
    required this.email,
    required this.displayName,
    required this.role,
    required this.status,
  });
  bool get isActive => status == 'active';
}

class LearningPath {
  final String id;
  final String orgId;
  final String title;
  final String description;
  final String status; // draft | active | archived
  final List<String> courseIds;
  const LearningPath({
    required this.id,
    required this.orgId,
    required this.title,
    required this.description,
    required this.status,
    this.courseIds = const [],
  });
}

class TeamMemberProgress {
  final String uid;
  final String displayName;
  final String email;
  final String memberStatus;
  final int enrolledCourses;
  final int completedCourses;
  const TeamMemberProgress({
    required this.uid,
    required this.displayName,
    required this.email,
    required this.memberStatus,
    required this.enrolledCourses,
    required this.completedCourses,
  });
}

class JobPosting {
  final String id;
  final String title;
  final String location;
  final String status; // open | closed
  final String description;
  const JobPosting({
    required this.id,
    required this.title,
    required this.location,
    required this.status,
    this.description = '',
  });
  bool get isOpen => status == 'open';
}

class JobApplication {
  final String id;
  final String jobId;
  final String candidateName;
  final String status; // new | screened | interview | offer | rejected
  const JobApplication({
    required this.id,
    required this.jobId,
    required this.candidateName,
    required this.status,
  });
}

class AdminUser {
  final String uid;
  final String email;
  final String displayName;
  final String role;
  final String status;
  const AdminUser({
    required this.uid,
    required this.email,
    required this.displayName,
    required this.role,
    required this.status,
  });
  bool get isActive => status == 'active';
}

class PendingCourse {
  final String id;
  final String title;
  final String instructorName;
  const PendingCourse({
    required this.id,
    required this.title,
    required this.instructorName,
  });
}

class InstructorApplication {
  final String id;
  final String uid;
  final String displayName;
  final String experience;
  const InstructorApplication({
    required this.id,
    required this.uid,
    required this.displayName,
    required this.experience,
  });
}

class AuditEntry {
  final String id;
  final String action;
  final String actorUid;
  final String targetType;
  final DateTime? createdAt;
  const AuditEntry({
    required this.id,
    required this.action,
    required this.actorUid,
    required this.targetType,
    this.createdAt,
  });
}

/// An instructor payout request as the admin console shows it.
class AdminPayout {
  final String id;
  final String instructorName;
  final double amount;
  final String status; // pending | paid
  final DateTime? requestedAt;
  const AdminPayout({
    required this.id,
    required this.instructorName,
    required this.amount,
    required this.status,
    this.requestedAt,
  });
  bool get isPending => status == 'pending';
}

class SalesToday {
  final int count;
  final double total;
  const SalesToday({required this.count, required this.total});
}

/// A payment as administrators see it (Go API).
class AdminPayment {
  final String id;
  final String orderCode;
  final String userEmail;
  final double amount;
  final double refundedAmount;
  final String method;
  final String status; // pending | success | failed | refunded
  final String orderStatus;
  final DateTime? paidAt;
  const AdminPayment({
    required this.id,
    required this.orderCode,
    required this.userEmail,
    required this.amount,
    required this.refundedAmount,
    required this.method,
    required this.status,
    required this.orderStatus,
    this.paidAt,
  });
  double get refundable => (amount - refundedAmount).clamp(0, amount).toDouble();
  bool get canRefund => status == 'success' && refundable > 0;
}

/// A course review as moderators see it.
class AdminReview {
  final String id;
  final String courseId;
  final String courseTitle;
  final String reviewerName;
  final String reviewerEmail;
  final int rating;
  final String comment;
  final DateTime? createdAt;
  const AdminReview({
    required this.id,
    required this.courseId,
    required this.courseTitle,
    required this.reviewerName,
    required this.reviewerEmail,
    required this.rating,
    required this.comment,
    this.createdAt,
  });
}

/// A course category with how many courses use it.
class AdminCategory {
  final String id;
  final String nameTh;
  final String nameEn;
  final String slug;
  final int courseCount;
  const AdminCategory({
    required this.id,
    required this.nameTh,
    required this.nameEn,
    required this.slug,
    required this.courseCount,
  });
}

/// One permission code (resource.action) from the Go API.
class AdminPermission {
  final String code;
  final String description;
  const AdminPermission({required this.code, required this.description});
}

/// A role with the permissions it holds. [locked] roles (the super admin)
/// always hold everything and cannot be edited.
class AdminRole {
  final String code;
  final String nameTh;
  final String nameEn;
  final int userCount;
  final List<String> permissions;
  final bool locked;
  const AdminRole({
    required this.code,
    required this.nameTh,
    required this.nameEn,
    required this.userCount,
    required this.permissions,
    required this.locked,
  });
}

/// GET /admin/roles: every role, every permission, and the permissions that
/// can never be granted from the screen.
class RolesOverview {
  final List<AdminRole> roles;
  final List<AdminPermission> permissions;
  final Set<String> nonGrantable;
  const RolesOverview({required this.roles, required this.permissions, required this.nonGrantable});
}

/// One system setting. Only [editable] settings can be changed in the app;
/// [managedBy] says where the others come from: 'locked', 'env:NAME' or 'code'.
class AppSetting {
  final String key;
  final Object? value;
  final String description;
  final bool editable;
  final String managedBy;
  final String note;
  final double? min;
  final double? max;
  final String updatedBy;
  const AppSetting({
    required this.key,
    required this.value,
    required this.description,
    required this.editable,
    required this.managedBy,
    this.note = '',
    this.min,
    this.max,
    this.updatedBy = '',
  });
}

/// A user's report of a course, a course question or an answer.
class AdminContentReport {
  final String id;

  /// 'course', 'post' (a course question) or 'comment' (an answer).
  final String targetType;
  final String targetId;
  final String targetTitle;

  /// False once the reported content was deleted.
  final bool targetExists;
  final String courseId;
  final String questionId;
  final String reason;
  final String reporterName;
  final String reporterEmail;

  /// 'open', 'reviewed' or 'dismissed'.
  final String status;
  final String reviewNote;
  final DateTime? createdAt;

  const AdminContentReport({
    required this.id,
    required this.targetType,
    required this.targetId,
    required this.targetTitle,
    required this.targetExists,
    required this.courseId,
    required this.questionId,
    required this.reason,
    required this.reporterName,
    required this.reporterEmail,
    required this.status,
    this.reviewNote = '',
    this.createdAt,
  });

  bool get isOpen => status == 'open';

  /// Questions and answers can be removed from the report queue; courses go
  /// through course review instead.
  bool get canRemove => targetExists && (targetType == 'post' || targetType == 'comment');
}
