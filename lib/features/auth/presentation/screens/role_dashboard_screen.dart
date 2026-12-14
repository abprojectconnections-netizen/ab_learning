import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../../../core/config/api_config.dart';
import '../../../../core/network/api_exception.dart';
import '../../../../core/router/role_guard.dart';
import '../../../../core/theme/app_colors.dart';
import '../../../marketplace/presentation/providers/course_providers.dart';
import '../../../workspace/domain/workspace_models.dart';
import '../../../workspace/presentation/providers/workspace_providers.dart';

/// Role workspaces backed by live Firestore data (see workspace_providers).
/// Every mutation goes through the repositories, which enforce the same
/// permissions as firestore.rules / Cloud Functions.
class RoleDashboardScreen extends ConsumerStatefulWidget {
  const RoleDashboardScreen({super.key, required this.role});
  final UserRole role;

  @override
  ConsumerState<RoleDashboardScreen> createState() => _RoleDashboardScreenState();
}

class _RoleDashboardScreenState extends ConsumerState<RoleDashboardScreen> {
  final _titleController = TextEditingController();
  final _detailController = TextEditingController();
  int _selectedTab = 0;

  @override
  void dispose() {
    _titleController.dispose();
    _detailController.dispose();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    final spec = _spec(widget.role);
    if (spec == null) {
      return const Scaffold(body: Center(child: Text('ไม่พบหน้าสำหรับสิทธิ์นี้')));
    }
    final tabs = spec.tabs;
    _selectedTab = _selectedTab.clamp(0, tabs.length - 1);
    final width = MediaQuery.sizeOf(context).width;
    final metrics = _metricValues();
    return Scaffold(
      backgroundColor: AppColors.gray50,
      appBar: AppBar(
        title: Text(spec.title),
        actions: [
          Padding(
            padding: const EdgeInsets.only(right: 16),
            child: Center(
                child: Chip(
                    avatar: const Icon(Icons.verified_user_outlined, size: 17),
                    label: Text(spec.roleLabel))),
          ),
        ],
      ),
      body: Center(
        child: ConstrainedBox(
          constraints: const BoxConstraints(maxWidth: 1180),
          child: ListView(
            padding: EdgeInsets.all(width < 600 ? 16 : 28),
            children: [
              _HeroPanel(spec: spec, count: metrics.primary),
              const SizedBox(height: 20),
              _metricsGrid(metrics.items),
              const SizedBox(height: 24),
              SingleChildScrollView(
                scrollDirection: Axis.horizontal,
                child: Row(children: [
                  for (var i = 0; i < tabs.length; i++) ...[
                    if (i > 0) const SizedBox(width: 8),
                    ChoiceChip(
                        label: Text(tabs[i]),
                        selected: _selectedTab == i,
                        onSelected: (_) => setState(() => _selectedTab = i)),
                  ]
                ]),
              ),
              const SizedBox(height: 16),
              _content(),
            ],
          ),
        ),
      ),
      floatingActionButton: _actionFor(),
    );
  }

  // ---- metrics (derived from live providers) ------------------------------

  ({int primary, List<(String, String, IconData)> items}) _metricValues() {
    String n(AsyncValue<List<Object?>> a) => a.hasValue ? '${a.value!.length}' : '…';
    int c(AsyncValue<List<Object?>> a) => a.valueOrNull?.length ?? 0;
    switch (widget.role) {
      case UserRole.corporateAdmin:
      case UserRole.corporateManager:
        final members = ref.watch(orgMembersProvider);
        final paths = ref.watch(learningPathsProvider);
        final active = members.valueOrNull?.where((m) => m.isActive).length;
        return (primary: c(members), items: [
          ('สมาชิกทั้งหมด', n(members), Icons.groups_outlined),
          ('แผนการเรียน', n(paths), Icons.route_outlined),
          ('สมาชิกที่ใช้งานอยู่', active == null ? '…' : '$active', Icons.trending_up),
        ]);
      case UserRole.employer:
        final jobs = ref.watch(myJobsProvider);
        final apps = ref.watch(jobApplicationsProvider);
        final open = jobs.valueOrNull?.where((j) => j.isOpen).length;
        final fresh = apps.valueOrNull?.where((a) => a.status == 'new').length;
        return (primary: open ?? 0, items: [
          ('ตำแหน่งที่เปิด', open == null ? '…' : '$open', Icons.work_outline),
          ('ผู้สมัคร', n(apps), Icons.person_search_outlined),
          ('รอตรวจ', fresh == null ? '…' : '$fresh', Icons.inbox_outlined),
        ]);
      case UserRole.admin:
        final users = ref.watch(adminUsersProvider);
        final courses = ref.watch(pendingCoursesProvider);
        final sales = ref.watch(salesTodayProvider);
        return (primary: c(courses), items: [
          ('ผู้ใช้', n(users), Icons.people_outline),
          ('คอร์สรอตรวจ', n(courses), Icons.fact_check_outlined),
          ('ธุรกรรมวันนี้', sales.hasValue ? '${sales.value!.count}' : '…', Icons.bolt_outlined),
        ]);
      case UserRole.superAdmin:
        final users = ref.watch(adminUsersProvider);
        final audit = ref.watch(auditLogProvider);
        final roles = users.valueOrNull?.map((u) => u.role).toSet().length;
        return (primary: c(users), items: [
          ('บัญชีในระบบ', n(users), Icons.people_outline),
          ('บทบาทที่ใช้งาน', roles == null ? '…' : '$roles', Icons.admin_panel_settings_outlined),
          ('รายการตรวจสอบล่าสุด', n(audit), Icons.receipt_long_outlined),
        ]);
      default:
        return (primary: 0, items: const <(String, String, IconData)>[]);
    }
  }

  /// Cards size to their content, so they stay compact on wide screens (a
  /// grid aspect ratio made them very tall) and never clip larger text.
  Widget _metricsGrid(List<(String, String, IconData)> values) {
    Widget card((String, String, IconData) item) => Card(
          margin: EdgeInsets.zero,
          elevation: 0,
          color: Colors.white,
          shape: RoundedRectangleBorder(
              borderRadius: BorderRadius.circular(16),
              side: const BorderSide(color: AppColors.gray200)),
          child: Padding(
              padding: const EdgeInsets.all(16),
              child: Row(children: [
                CircleAvatar(
                    backgroundColor: AppColors.primary.withValues(alpha: .09),
                    child: Icon(item.$3, color: AppColors.primary)),
                const SizedBox(width: 14),
                Expanded(
                    child: Column(
                        crossAxisAlignment: CrossAxisAlignment.start,
                        mainAxisAlignment: MainAxisAlignment.center,
                        children: [
                      Text(item.$2,
                          style: const TextStyle(fontSize: 22, fontWeight: FontWeight.bold)),
                      Text(item.$1, style: const TextStyle(color: AppColors.gray600)),
                    ])),
              ])),
        );
    return LayoutBuilder(builder: (context, constraints) {
      if (constraints.maxWidth < 540) {
        return Column(children: [
          for (final (i, item) in values.indexed) ...[
            if (i > 0) const SizedBox(height: 12),
            card(item),
          ]
        ]);
      }
      return IntrinsicHeight(
        child: Row(crossAxisAlignment: CrossAxisAlignment.stretch, children: [
          for (final (i, item) in values.indexed) ...[
            if (i > 0) const SizedBox(width: 12),
            Expanded(child: card(item)),
          ]
        ]),
      );
    });
  }

  // ---- content -------------------------------------------------------------

  Widget _content() => switch (widget.role) {
        UserRole.corporateAdmin => _corporateContent(canManage: true),
        UserRole.corporateManager => _corporateContent(canManage: false),
        UserRole.employer => _employerContent(),
        UserRole.admin => _adminContent(),
        UserRole.superAdmin => _superAdminContent(),
        _ => const SizedBox.shrink(),
      };

  Widget _corporateContent({required bool canManage}) {
    final staff = ref.watch(staffMembershipProvider);
    if (staff.hasValue && staff.value == null) {
      return _panel('ยังไม่มีองค์กร', 'บัญชีนี้ยังไม่ได้ถูกเชื่อมกับองค์กร กรุณาติดต่อผู้ดูแลระบบ', const SizedBox.shrink());
    }
    switch (_selectedTab) {
      case 0:
        if (canManage) {
          return _panel('สมาชิกองค์กร', 'จัดการสมาชิกและสถานะการใช้งาน',
              _asyncList<OrgMember>(ref.watch(orgMembersProvider), (m) {
            return _tile(m.displayName, '${m.email} · ${_roleLabel(m.role)}', m.isActive ? 'ใช้งานอยู่' : 'ระงับ', Icons.person_outline,
                trailing: m.role == 'admin'
                    ? null
                    : Switch(
                        value: m.isActive,
                        onChanged: (v) => _run(
                            () => ref.read(orgRepositoryProvider).setMemberStatus(m.orgId, m.uid, v ? 'active' : 'suspended'),
                            refresh: [orgMembersProvider, teamProgressProvider],
                            success: 'อัปเดตสถานะสมาชิกแล้ว')));
          }));
        }
        return _panel('ทีมของฉัน', 'ความคืบหน้ารายบุคคลในองค์กร',
            _asyncList<TeamMemberProgress>(ref.watch(teamProgressProvider), (t) {
          return _tile(t.displayName, '${t.email} · กำลังเรียน ${t.enrolledCourses} คอร์ส', 'เรียนจบ ${t.completedCourses}', Icons.person_outline);
        }));
      case 1:
        return _panel('แผนการเรียน', 'ชุดคอร์สที่องค์กรกำหนดให้ทีม',
            _asyncList<LearningPath>(ref.watch(learningPathsProvider), (p) {
          return _tile(p.title, p.description, _pathLabel(p.status), Icons.route_outlined,
              trailing: canManage
                  ? Wrap(crossAxisAlignment: WrapCrossAlignment.center, children: [
                      IconButton(tooltip: 'แก้ไขแผน', icon: const Icon(Icons.edit_outlined), onPressed: () => _editPath(p)),
                      Switch(
                          value: p.status == 'active',
                          onChanged: (v) => _run(
                              () => ref.read(orgRepositoryProvider).setPathStatus(p.id, v ? 'active' : 'draft'),
                              refresh: [learningPathsProvider],
                              success: 'อัปเดตสถานะแผนแล้ว')),
                    ])
                  : null);
        }));
      default:
        final team = ref.watch(teamProgressProvider);
        return _panel('รายงาน', 'สรุปการเรียนรู้ทั้งองค์กร', team.when(
          loading: _loading,
          error: (e, _) => _error(() => ref.invalidate(teamProgressProvider)),
          data: (rows) {
            final enrolled = rows.fold<int>(0, (a, r) => a + r.enrolledCourses);
            final completed = rows.fold<int>(0, (a, r) => a + r.completedCourses);
            final learners = rows.where((r) => r.completedCourses > 0).length;
            final rate = rows.isEmpty ? 0 : (learners * 100 / rows.length).round();
            return Column(children: [
              _tile('อัตราผู้เรียนจบอย่างน้อยหนึ่งคอร์ส', '$learners จาก ${rows.length} คน', '$rate%', Icons.analytics_outlined),
              _tile('คอร์สที่กำลังเรียน', 'รวมทุกคนในองค์กร', '$enrolled', Icons.menu_book_outlined),
              _tile('ใบประกาศนียบัตรที่ได้รับ', 'รวมทุกคนในองค์กร', '$completed', Icons.workspace_premium_outlined),
            ]);
          },
        ));
    }
  }

  Widget _employerContent() {
    if (_selectedTab == 0) {
      return _panel('ตำแหน่งงาน', 'จัดการประกาศงานของคุณ',
          _asyncList<JobPosting>(ref.watch(myJobsProvider), (j) {
        return _tile(j.title, j.location, j.isOpen ? 'เปิดรับสมัคร' : 'ปิดรับสมัคร', Icons.work_outline,
            trailing: Wrap(crossAxisAlignment: WrapCrossAlignment.center, children: [
              IconButton(tooltip: 'แก้ไขตำแหน่ง', icon: const Icon(Icons.edit_outlined), onPressed: () => _editJob(j)),
              Switch(
                  value: j.isOpen,
                  onChanged: (v) => _run(() => ref.read(recruitmentRepositoryProvider).setJobStatus(j.id, v ? 'open' : 'closed'),
                      refresh: [myJobsProvider], success: v ? 'เปิดรับสมัครแล้ว' : 'ปิดรับสมัครแล้ว')),
            ]));
      }));
    }
    final jobs = {for (final j in ref.watch(myJobsProvider).valueOrNull ?? const <JobPosting>[]) j.id: j.title};
    return _panel('ผู้สมัคร', 'อัปเดตขั้นตอนผู้สมัครในแต่ละตำแหน่ง',
        _asyncList<JobApplication>(ref.watch(jobApplicationsProvider), (a) {
      return _tile(a.candidateName, jobs[a.jobId] ?? a.jobId, _appLabel(a.status), Icons.account_circle_outlined,
          trailing: PopupMenuButton<String>(
              onSelected: (v) => _run(() => ref.read(recruitmentRepositoryProvider).setApplicationStatus(a.id, v),
                  refresh: [jobApplicationsProvider], success: 'อัปเดตสถานะผู้สมัครแล้ว'),
              itemBuilder: (_) => const [
                    PopupMenuItem(value: 'screened', child: Text('คัดกรองแล้ว')),
                    PopupMenuItem(value: 'interview', child: Text('นัดสัมภาษณ์')),
                    PopupMenuItem(value: 'offer', child: Text('เสนอจ้าง')),
                    PopupMenuItem(value: 'rejected', child: Text('ไม่ผ่าน')),
                  ],
              child: Chip(label: Text(_appLabel(a.status)))));
    }));
  }

  Widget _adminContent() {
    switch (_selectedTab) {
      case 0:
        final apps = ref.watch(pendingInstructorApplicationsProvider);
        return _panel('บัญชีผู้ใช้', 'อนุมัติผู้สอนและจัดการสถานะบัญชี', Column(children: [
          _asyncList<InstructorApplication>(apps, (a) {
            return _tile(a.displayName, ['สมัครเป็นผู้สอน', a.experience.trim()].where((s) => s.isNotEmpty).join(' · '), 'รอตรวจสอบ', Icons.co_present_outlined,
                trailing: IconButton(
                    tooltip: 'อนุมัติ',
                    onPressed: () => _run(() => ref.read(adminRepositoryProvider).approveInstructorApplication(a.id),
                        refresh: [pendingInstructorApplicationsProvider, adminUsersProvider], success: 'อนุมัติผู้สอนแล้ว'),
                    icon: const Icon(Icons.check_circle_outline, color: AppColors.success)));
          }, empty: ''),
          _asyncList<AdminUser>(ref.watch(adminUsersProvider), (u) {
            return _tile(u.displayName.isEmpty ? u.email : u.displayName, '${u.email} · ${_roleLabel(u.role)}', u.isActive ? 'ใช้งานอยู่' : 'ระงับ', Icons.person_outline,
                trailing: Wrap(crossAxisAlignment: WrapCrossAlignment.center, children: [
                  if (ref.watch(useFirebaseLoginProvider))
                    IconButton(
                        tooltip: 'ยกเลิกการผูกบัญชี Firebase',
                        onPressed: () => _unlinkFirebase(u),
                        icon: const Icon(Icons.link_off_rounded, color: AppColors.warning)),
                  Switch(
                      value: u.isActive,
                      onChanged: (v) => _run(() => ref.read(adminRepositoryProvider).setUserStatus(u.uid, v ? 'active' : 'suspended'),
                          refresh: [adminUsersProvider], success: 'อัปเดตสถานะบัญชีแล้ว')),
                ]));
          }),
        ]));
      case 1:
        return _panel('ตรวจสอบคอร์ส', 'คอร์สที่ผู้สอนส่งขอเผยแพร่',
            _asyncList<PendingCourse>(ref.watch(pendingCoursesProvider), (c) {
          return _tile(c.title, c.instructorName, 'รอตรวจ', Icons.menu_book_outlined,
              trailing: Wrap(spacing: 4, children: [
                IconButton(
                    tooltip: 'อนุมัติคอร์ส',
                    onPressed: () => _run(() => ref.read(adminRepositoryProvider).reviewCourse(c.id, approve: true),
                        refresh: [pendingCoursesProvider], success: 'อนุมัติคอร์สแล้ว'),
                    icon: const Icon(Icons.check_circle_outline, color: AppColors.success)),
                IconButton(
                    tooltip: 'ส่งกลับแก้ไข',
                    onPressed: () => _run(() => ref.read(adminRepositoryProvider).reviewCourse(c.id, approve: false),
                        refresh: [pendingCoursesProvider], success: 'ส่งกลับแก้ไขแล้ว'),
                    icon: const Icon(Icons.edit_outlined, color: AppColors.warning)),
              ]));
        }));
      case 3:
        return _catalogPanel('การชำระเงิน', 'ตรวจสอบการชำระเงินและคืนเงินให้ผู้เรียน', _paymentsList);
      case 4:
        return _catalogPanel('รีวิว', 'ลบรีวิวที่ไม่เหมาะสม (คะแนนคอร์สคำนวณใหม่อัตโนมัติ)', _reviewsList);
      case 5:
        return _catalogPanel('หมวดหมู่คอร์ส', 'เพิ่ม แก้ไข และลบหมวดหมู่ที่ยังไม่มีคอร์สใช้งาน', _categoriesList);
      default:
        return _panel('ธุรกรรม', 'ยอดขายของวันนี้และการจ่ายเงินผู้สอน', Column(children: [
          ref.watch(salesTodayProvider).when(
            loading: _loading,
            error: (e, _) => _error(() => ref.invalidate(salesTodayProvider)),
            data: (s) => _tile('รายการชำระเงิน', '${s.count} ธุรกรรมวันนี้', '฿${s.total.toStringAsFixed(0)}', Icons.payments_outlined),
          ),
          _asyncList<AdminPayout>(ref.watch(adminPayoutsProvider), (p) {
            final t = p.requestedAt;
            final when = t == null ? '' : ' · ขอเมื่อ ${t.day}/${t.month}/${t.year}';
            return _tile(p.instructorName, '฿${p.amount.toStringAsFixed(2)}$when', p.isPending ? 'รอจ่าย' : 'จ่ายแล้ว',
                Icons.account_balance_wallet_outlined,
                trailing: p.isPending
                    ? TextButton(onPressed: () => _confirmPayout(p), child: const Text('บันทึกว่าจ่ายแล้ว'))
                    : null);
          }, empty: 'ยังไม่มีคำขอถอนเงิน'),
        ]));
    }
  }

  /// Asks for the bank transfer reference before recording a payout as paid.
  Future<void> _confirmPayout(AdminPayout p) async {
    final controller = TextEditingController();
    final reference = await showDialog<String>(
      context: context,
      builder: (context) => AlertDialog(
        title: const Text('บันทึกการจ่ายเงิน'),
        content: Column(mainAxisSize: MainAxisSize.min, crossAxisAlignment: CrossAxisAlignment.start, children: [
          Text('${p.instructorName} · ฿${p.amount.toStringAsFixed(2)}'),
          const SizedBox(height: 8),
          const Text('ระบบไม่ได้โอนเงินให้ กรุณาโอนเงินก่อนแล้วกรอกเลขอ้างอิงการโอน'),
          const SizedBox(height: 12),
          TextField(
            controller: controller,
            autofocus: true,
            maxLength: 150,
            decoration: const InputDecoration(labelText: 'เลขอ้างอิงการโอน'),
          ),
        ]),
        actions: [
          TextButton(onPressed: () => Navigator.pop(context), child: const Text('ยกเลิก')),
          FilledButton(
            onPressed: () {
              final v = controller.text.trim();
              if (v.length >= 3) Navigator.pop(context, v);
            },
            child: const Text('บันทึก'),
          ),
        ],
      ),
    );
    controller.dispose();
    if (reference == null) return;
    await _run(() => ref.read(adminRepositoryProvider).markPayoutPaid(p.id, reference),
        refresh: [adminPayoutsProvider, auditLogProvider], success: 'บันทึกการจ่ายเงินแล้ว');
  }

  Widget _superAdminContent() {
    if (_selectedTab == 2) {
      return _catalogPanel('บทบาทและสิทธิ์', 'กำหนดว่าแต่ละบทบาททำอะไรได้บ้าง มีผลทันทีกับทุกคำขอ (Super Admin มีทุกสิทธิ์เสมอ)',
          _rolesList);
    }
    if (_selectedTab == 3) {
      return _catalogPanel('ตั้งค่าระบบ', 'แก้ไขได้เฉพาะค่าที่ระบบใช้งานจริง ค่าอื่นแสดงแหล่งที่มาเพื่อความโปร่งใส', _settingsList);
    }
    if (_selectedTab == 0) {
      return _panel('Role directory', 'เปลี่ยนบทบาทผู้ใช้ ทุกการเปลี่ยนแปลงถูกบันทึกใน audit log',
          _asyncList<AdminUser>(ref.watch(adminUsersProvider), (u) {
        return _tile(u.displayName.isEmpty ? u.email : u.displayName, u.email, _roleLabel(u.role), Icons.admin_panel_settings_outlined,
            trailing: PopupMenuButton<String>(
                tooltip: 'เปลี่ยนบทบาท',
                onSelected: (role) => _run(() => ref.read(adminRepositoryProvider).setUserRole(u.uid, role),
                    refresh: [adminUsersProvider, auditLogProvider], success: 'เปลี่ยนบทบาทแล้ว (ผู้ใช้ต้องเข้าสู่ระบบใหม่)'),
                itemBuilder: (_) => [
                      for (final r in _allRoles) PopupMenuItem(value: r, child: Text(_roleLabel(r))),
                    ],
                child: const Icon(Icons.more_vert)));
      }));
    }
    return _panel('Audit log', 'ประวัติการดำเนินการสำคัญของระบบ',
        _asyncList<AuditEntry>(ref.watch(auditLogProvider), (e) {
      final t = e.createdAt;
      final when = t == null ? '' : ' · ${t.day}/${t.month} ${t.hour}:${t.minute.toString().padLeft(2, '0')}';
      return _tile(e.action, '${e.targetType} · ${e.actorUid}$when', 'บันทึกแล้ว', Icons.fact_check_outlined);
    }));
  }

  // ---- shared widgets & helpers -----------------------------------------------

  Widget _loading() => const Padding(padding: EdgeInsets.all(20), child: Center(child: CircularProgressIndicator()));

  Widget _error(VoidCallback retry) => Padding(
      padding: const EdgeInsets.all(20),
      child: Center(
          child: Column(children: [
        const Text('โหลดข้อมูลไม่สำเร็จ'),
        TextButton(onPressed: retry, child: const Text('ลองใหม่')),
      ])));

  Widget _asyncList<T>(AsyncValue<List<T>> async, Widget Function(T) item, {String empty = 'ยังไม่มีรายการ'}) {
    return async.when(
      loading: _loading,
      error: (e, _) => _error(() {}),
      data: (items) {
        if (items.isEmpty) {
          return empty.isEmpty
              ? const SizedBox.shrink()
              : Padding(padding: const EdgeInsets.all(20), child: Center(child: Text(empty)));
        }
        return Column(children: [for (final i in items) item(i)]);
      },
    );
  }

  Widget _panel(String title, String subtitle, Widget child) => Card(
        elevation: 0,
        color: Colors.white,
        shape: RoundedRectangleBorder(
            borderRadius: BorderRadius.circular(18), side: const BorderSide(color: AppColors.gray200)),
        child: Padding(
            padding: const EdgeInsets.all(20),
            child: Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
              Text(title, style: const TextStyle(fontWeight: FontWeight.bold, fontSize: 19)),
              const SizedBox(height: 4),
              Text(subtitle, style: const TextStyle(color: AppColors.gray600)),
              const SizedBox(height: 12),
              child,
            ])),
      );

  Widget _tile(String title, String detail, String status, IconData icon, {Widget? trailing}) => Card(
        elevation: 0,
        color: AppColors.gray50,
        child: ListTile(
            leading: CircleAvatar(backgroundColor: Colors.white, child: Icon(icon, color: AppColors.primary)),
            title: Text(title, style: const TextStyle(fontWeight: FontWeight.w600)),
            subtitle: Text([detail, status].where((s) => s.trim().isNotEmpty).join(' · ')),
            trailing: trailing),
      );

  /// Runs a repository action, refreshes the affected providers and reports
  /// the outcome. Permission failures from rules/functions surface as a toast.
  /// Asks for a reason, then unlinks the account from its Firebase user so the
  /// person can sign in again after re-creating their Firebase account.
  Future<void> _unlinkFirebase(AdminUser u) async {
    final controller = TextEditingController();
    final reason = await showDialog<String>(
      context: context,
      builder: (context) => AlertDialog(
        title: const Text('ยกเลิกการผูกบัญชี Firebase'),
        content: Column(mainAxisSize: MainAxisSize.min, crossAxisAlignment: CrossAxisAlignment.start, children: [
          Text('${u.email} จะผูกกับบัญชี Firebase ใหม่ได้ในการเข้าสู่ระบบครั้งถัดไป '
              '(ต้องยืนยันอีเมลแล้ว) บทบาทและข้อมูลเดิมยังอยู่ครบ'),
          const SizedBox(height: 12),
          TextField(
            controller: controller,
            autofocus: true,
            decoration: const InputDecoration(labelText: 'เหตุผล (บันทึกใน audit log)'),
          ),
        ]),
        actions: [
          TextButton(onPressed: () => Navigator.pop(context), child: const Text('ยกเลิก')),
          FilledButton(
              onPressed: () => Navigator.pop(context, controller.text.trim()),
              child: const Text('ยกเลิกการผูก')),
        ],
      ),
    );
    controller.dispose();
    if (reason == null) return;
    if (reason.length < 3) {
      _toast('กรุณาระบุเหตุผลอย่างน้อย 3 ตัวอักษร');
      return;
    }
    try {
      await ref.read(adminRepositoryProvider).unlinkFirebase(u.uid, reason: reason);
      ref.invalidate(adminUsersProvider);
      ref.invalidate(auditLogProvider);
      _toast('ยกเลิกการผูกแล้ว ผู้ใช้เข้าสู่ระบบด้วย Firebase ใหม่ได้');
    } on ApiException catch (e) {
      _toast(e.statusCode == 409 ? 'บัญชีนี้ยังไม่ได้ผูกกับ Firebase' : 'ดำเนินการไม่สำเร็จ (HTTP ${e.statusCode})');
    } catch (_) {
      _toast('ดำเนินการไม่สำเร็จ กรุณาลองใหม่');
    }
  }

  // ---- admin: payments, reviews, categories (Go API) ---------------------

  Widget _catalogPanel(String title, String subtitle, Widget Function() body) {
    if (!ref.watch(adminRepositoryProvider).supportsCatalog) {
      return _panel(title, subtitle,
          const Padding(padding: EdgeInsets.all(20), child: Text('ใช้งานได้เมื่อเชื่อมต่อ Go API (โหมด local / API_BASE_URL)')));
    }
    return _panel(title, subtitle, body());
  }

  static String _baht(double v) => '฿${v.toStringAsFixed(v.truncateToDouble() == v ? 0 : 2)}';

  Widget _paymentsList() => _asyncList<AdminPayment>(ref.watch(adminPaymentsProvider), (p) {
        final when = p.paidAt == null ? '' : ' · ${p.paidAt!.day}/${p.paidAt!.month}/${p.paidAt!.year}';
        final refunded = p.refundedAmount > 0 ? ' · คืนแล้ว ${_baht(p.refundedAmount)}' : '';
        return _tile('${p.orderCode} · ${_baht(p.amount)}', '${p.userEmail} · ${p.method}$when$refunded', _paymentLabel(p.status),
            Icons.receipt_long_outlined,
            trailing: p.canRefund
                ? TextButton.icon(onPressed: () => _refund(p), icon: const Icon(Icons.undo), label: const Text('คืนเงิน'))
                : null);
      }, empty: 'ยังไม่มีการชำระเงิน');

  Future<void> _refund(AdminPayment p) async {
    final values = await _FormDialog.show(
      context,
      title: 'คืนเงิน ${p.orderCode}',
      saveLabel: 'ยืนยันคืนเงิน',
      intro: Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
        Text('${p.userEmail} · คืนได้สูงสุด ${_baht(p.refundable)}'),
        const SizedBox(height: 4),
        const Text('ระบบจะคืนเงินผ่านผู้ให้บริการชำระเงิน (โหมดทดสอบในเครื่อง local) และย้อนกลับไม่ได้',
            style: TextStyle(color: AppColors.gray600)),
      ]),
      fields: [
        _Field('จำนวนเงินที่คืน (บาท)',
            initial: p.refundable.toStringAsFixed(2), keyboard: const TextInputType.numberWithOptions(decimal: true)),
        const _Field('เหตุผล (บันทึกใน audit log)', maxLength: 300),
      ],
      validate: (v) {
        final amount = double.tryParse(v[0]);
        if (amount == null || amount <= 0 || amount > p.refundable + 0.001) {
          return 'จำนวนเงินต้องมากกว่า 0 และไม่เกิน ${_baht(p.refundable)}';
        }
        if (v[1].length < 3) return 'กรุณาระบุเหตุผลอย่างน้อย 3 ตัวอักษร';
        return null;
      },
    );
    if (values == null) return;
    final value = double.parse(values[0]);
    final full = (value - p.refundable).abs() < 0.001;
    await _run(() => ref.read(adminRepositoryProvider).refundPayment(p.id, amount: full ? null : value, reason: values[1]),
        refresh: [adminPaymentsProvider, salesTodayProvider, auditLogProvider], success: 'คืนเงินแล้ว');
  }

  Widget _reviewsList() {
    final filter = ref.watch(adminReviewFilterProvider);
    return Column(children: [
      Row(children: [
        Expanded(
          child: TextField(
            decoration: const InputDecoration(prefixIcon: Icon(Icons.search), hintText: 'ค้นหาข้อความ ชื่อคอร์ส หรืออีเมล'),
            onSubmitted: (v) => ref.read(adminReviewFilterProvider.notifier).state = (query: v.trim(), maxRating: filter.maxRating),
          ),
        ),
        const SizedBox(width: 12),
        DropdownButton<int>(
          value: filter.maxRating,
          items: const [
            DropdownMenuItem(value: 0, child: Text('ทุกคะแนน')),
            DropdownMenuItem(value: 1, child: Text('1 ดาว')),
            DropdownMenuItem(value: 2, child: Text('≤ 2 ดาว')),
            DropdownMenuItem(value: 3, child: Text('≤ 3 ดาว')),
          ],
          onChanged: (v) => ref.read(adminReviewFilterProvider.notifier).state = (query: filter.query, maxRating: v ?? 0),
        ),
      ]),
      const SizedBox(height: 8),
      _asyncList<AdminReview>(ref.watch(adminReviewsProvider), (r) {
        final who = r.reviewerName.isEmpty ? r.reviewerEmail : '${r.reviewerName} (${r.reviewerEmail})';
        return _tile('${'★' * r.rating}${'☆' * (5 - r.rating)} ${r.courseTitle}',
            '$who · ${r.comment.isEmpty ? '(ไม่มีข้อความ)' : r.comment}', 'รีวิว', Icons.rate_review_outlined,
            trailing: IconButton(
                tooltip: 'ลบรีวิว',
                icon: const Icon(Icons.delete_outline, color: AppColors.danger),
                onPressed: () async {
                  if (!await _confirmDelete('ลบรีวิวของ $who ในคอร์ส "${r.courseTitle}"?')) return;
                  await _run(() => ref.read(adminRepositoryProvider).deleteReview(r.id),
                      refresh: [adminReviewsProvider, auditLogProvider], success: 'ลบรีวิวแล้ว');
                }));
      }, empty: 'ไม่พบรีวิว'),
    ]);
  }

  Widget _categoriesList() => _asyncList<AdminCategory>(ref.watch(adminCategoriesProvider), (c) {
        return _tile('${c.nameTh} · ${c.nameEn}', '${c.slug} · ${c.courseCount} คอร์ส', c.courseCount == 0 ? 'ว่าง' : 'ใช้งานอยู่',
            Icons.category_outlined,
            trailing: Wrap(children: [
              IconButton(tooltip: 'แก้ไขหมวดหมู่', icon: const Icon(Icons.edit_outlined), onPressed: () => _editCategory(c)),
              IconButton(
                  tooltip: c.courseCount == 0 ? 'ลบหมวดหมู่' : 'ลบไม่ได้: มีคอร์สใช้งานอยู่',
                  icon: const Icon(Icons.delete_outline),
                  onPressed: c.courseCount > 0
                      ? null
                      : () async {
                          if (!await _confirmDelete('ลบหมวดหมู่ "${c.nameTh}"?')) return;
                          await _run(() => ref.read(adminRepositoryProvider).deleteCategory(c.id),
                              refresh: [adminCategoriesProvider, categoriesProvider], success: 'ลบหมวดหมู่แล้ว');
                        }),
            ]));
      }, empty: 'ยังไม่มีหมวดหมู่');

  Future<void> _editCategory(AdminCategory? c) async {
    final values = await _FormDialog.show(
      context,
      title: c == null ? 'เพิ่มหมวดหมู่' : 'แก้ไขหมวดหมู่',
      fields: [
        _Field('ชื่อภาษาไทย', initial: c?.nameTh ?? '', maxLength: 100),
        _Field('ชื่อภาษาอังกฤษ', initial: c?.nameEn ?? '', maxLength: 100),
        _Field('Slug (เว้นว่างเพื่อสร้างจากชื่ออังกฤษ)', initial: c?.slug ?? '', maxLength: 120, hint: 'เช่น data-science'),
      ],
      validate: (v) => v[0].isEmpty || v[1].isEmpty ? 'กรุณากรอกชื่อทั้งภาษาไทยและภาษาอังกฤษ' : null,
    );
    if (values == null) return;
    await _run(() => ref.read(adminRepositoryProvider).saveCategory(id: c?.id, nameTh: values[0], nameEn: values[1], slug: values[2]),
        refresh: [adminCategoriesProvider, categoriesProvider], success: c == null ? 'เพิ่มหมวดหมู่แล้ว' : 'บันทึกหมวดหมู่แล้ว');
  }

  // ---- super admin: roles & permissions, settings ---------------------------

  Widget _rolesList() => ref.watch(adminRolesProvider).when(
        loading: _loading,
        error: (e, _) => _error(() => ref.invalidate(adminRolesProvider)),
        data: (o) => Column(children: [
          for (final r in o.roles)
            _tile(
                r.nameTh.isEmpty ? r.code : '${r.nameTh} (${r.code})',
                '${r.userCount} บัญชี · ${r.permissions.isEmpty ? 'ไม่มีสิทธิ์พิเศษ' : r.permissions.join(', ')}',
                r.locked ? 'ทุกสิทธิ์' : '${r.permissions.length} สิทธิ์',
                Icons.admin_panel_settings_outlined,
                trailing: IconButton(
                    tooltip: r.locked ? 'Super Admin มีทุกสิทธิ์เสมอ แก้ไขไม่ได้' : 'แก้ไขสิทธิ์',
                    icon: Icon(r.locked ? Icons.lock_outline : Icons.edit_outlined),
                    onPressed: r.locked ? null : () => _editRole(o, r))),
        ]),
      );

  Future<void> _editRole(RolesOverview o, AdminRole r) async {
    final selected = await showDialog<List<String>>(
        context: context, builder: (_) => _PermissionDialog(overview: o, role: r));
    if (selected == null) return;
    await _run(() => ref.read(adminRepositoryProvider).setRolePermissions(r.code, selected),
        refresh: [adminRolesProvider, auditLogProvider], success: 'บันทึกสิทธิ์ของ ${r.nameTh.isEmpty ? r.code : r.nameTh} แล้ว');
  }

  static String _settingValue(Object? v) => switch (v) {
        num n => n == n.truncate() ? '${n.toInt()}' : '$n',
        null => '-',
        _ => '$v',
      };

  static String _settingSource(AppSetting s) => switch (s.managedBy) {
        '' => s.updatedBy.isEmpty ? 'แก้ไขได้' : 'แก้ไขได้ · ล่าสุดโดย ${s.updatedBy}',
        'locked' => 'ล็อกไว้: ${s.note}',
        'code' => 'กำหนดในโค้ดของระบบ (แก้ไขในแอปไม่ได้)',
        final m when m.startsWith('env:') => 'ตั้งค่าผ่าน environment ${m.substring(4)} (แก้ไขในแอปไม่ได้)',
        final m => m,
      };

  Widget _settingsList() => _asyncList<AppSetting>(ref.watch(adminSettingsProvider), (s) {
        return _tile(s.key, '${s.description}\n${_settingSource(s)}', _settingValue(s.value),
            s.editable ? Icons.tune : Icons.lock_outline,
            trailing: s.editable
                ? IconButton(tooltip: 'แก้ไขค่า', icon: const Icon(Icons.edit_outlined), onPressed: () => _editSetting(s))
                : null);
      }, empty: 'ไม่พบการตั้งค่า');

  Future<void> _editSetting(AppSetting s) async {
    final min = s.min ?? double.negativeInfinity;
    final max = s.max ?? double.infinity;
    final range = s.min != null && s.max != null ? ' (${_settingValue(s.min)}–${_settingValue(s.max)})' : '';
    final values = await _FormDialog.show(
      context,
      title: 'แก้ไข ${s.key}',
      intro: Text(s.description),
      fields: [
        _Field('ค่าใหม่$range', initial: _settingValue(s.value), keyboard: const TextInputType.numberWithOptions(decimal: true)),
      ],
      validate: (v) {
        final n = double.tryParse(v[0]);
        if (n == null) return 'กรุณากรอกตัวเลข';
        if (n < min || n > max) return 'ค่าต้องอยู่ระหว่าง ${_settingValue(s.min)} ถึง ${_settingValue(s.max)}';
        return null;
      },
    );
    if (values == null) return;
    await _run(() => ref.read(adminRepositoryProvider).updateSetting(s.key, num.parse(values[0])),
        refresh: [adminSettingsProvider, auditLogProvider], success: 'บันทึก ${s.key} แล้ว');
  }

  Future<bool> _confirmDelete(String message) async {
    final ok = await showDialog<bool>(
      context: context,
      builder: (ctx) => AlertDialog(
        title: const Text('ยืนยันการลบ'),
        content: Text('$message\nการลบนี้ย้อนกลับไม่ได้'),
        actions: [
          TextButton(onPressed: () => Navigator.pop(ctx, false), child: const Text('ยกเลิก')),
          FilledButton(
              style: FilledButton.styleFrom(backgroundColor: AppColors.danger),
              onPressed: () => Navigator.pop(ctx, true),
              child: const Text('ลบ')),
        ],
      ),
    );
    return ok == true;
  }

  // ---- employer / corporate: edit -----------------------------------------

  Future<void> _editJob(JobPosting j) async {
    final restApi = ref.read(useRestBackendProvider);
    final values = await _FormDialog.show(
      context,
      title: 'แก้ไขตำแหน่งงาน',
      fields: [
        _Field('ชื่อตำแหน่ง', initial: j.title, maxLength: 200),
        _Field('สถานที่ / รูปแบบงาน', initial: j.location, maxLength: 150),
        if (restApi) _Field('รายละเอียดงาน', initial: j.description, maxLines: 5),
      ],
      validate: (v) => v[0].length < 3 ? 'ชื่อตำแหน่งต้องมีอย่างน้อย 3 ตัวอักษร' : null,
    );
    if (values == null) return;
    await _run(
        () => ref.read(recruitmentRepositoryProvider)
            .updateJob(j.id, title: values[0], location: values[1], description: restApi ? values[2] : ''),
        refresh: [myJobsProvider],
        success: 'บันทึกตำแหน่งงานแล้ว');
  }

  Future<void> _editPath(LearningPath p) async {
    final courses = {...p.courseIds};
    final values = await _FormDialog.show(
      context,
      title: 'แก้ไขแผนการเรียน',
      fields: [
        _Field('ชื่อแผน', initial: p.title, maxLength: 200),
        _Field('รายละเอียดแผน', initial: p.description, maxLength: 300),
      ],
      extra: Column(mainAxisSize: MainAxisSize.min, children: [
        const Align(alignment: Alignment.centerLeft, child: Text('คอร์สในแผน (เลือกได้สูงสุด 20)')),
        SizedBox(height: 200, width: 320, child: _CoursePicker(selected: courses)),
      ]),
      validate: (v) {
        if (v[0].isEmpty) return 'กรุณากรอกชื่อแผน';
        if (p.status == 'active' && courses.isEmpty) return 'แผนที่ใช้งานอยู่ต้องมีอย่างน้อย 1 คอร์ส';
        return null;
      },
    );
    if (values == null) return;
    await _run(
        () => ref.read(orgRepositoryProvider).updatePath(p.id, title: values[0], description: values[1], courseIds: courses.toList()),
        refresh: [learningPathsProvider, myLearningPathsProvider],
        success: 'บันทึกแผนการเรียนแล้ว');
  }

  Future<void> _run(Future<void> Function() action,
      {required List<ProviderOrFamily> refresh, required String success}) async {
    try {
      await action();
      for (final p in refresh) {
        ref.invalidate(p);
      }
      _toast(success);
    } on ApiException catch (e) {
      _toast(switch (e.statusCode) {
        409 => 'ทำรายการนี้ไม่ได้: ${e.message}',
        422 || 400 => 'ข้อมูลไม่ถูกต้อง: ${e.message}',
        403 => 'ไม่มีสิทธิ์ทำรายการนี้',
        404 => 'ไม่พบข้อมูล อาจถูกลบหรือเปลี่ยนไปแล้ว',
        _ => 'ดำเนินการไม่สำเร็จ (HTTP ${e.statusCode})',
      });
    } catch (_) {
      _toast('ดำเนินการไม่สำเร็จ กรุณาลองใหม่');
    }
  }

  void _toast(String text) {
    if (!mounted) return;
    ScaffoldMessenger.of(context).showSnackBar(SnackBar(content: Text(text), behavior: SnackBarBehavior.floating));
  }

  Widget? _actionFor() {
    if (widget.role == UserRole.admin && _selectedTab == 5 && ref.watch(adminRepositoryProvider).supportsCatalog) {
      return FloatingActionButton.extended(
          onPressed: () => _editCategory(null), icon: const Icon(Icons.add), label: const Text('เพิ่มหมวดหมู่'));
    }
    final isEmployer = widget.role == UserRole.employer;
    final isCorpAdmin = widget.role == UserRole.corporateAdmin;
    if (!isEmployer && !isCorpAdmin) return null;
    if (isCorpAdmin && _selectedTab > 1) return null;
    if (isEmployer && _selectedTab != 0) return null;
    return FloatingActionButton.extended(
        onPressed: () => _create(isEmployer),
        icon: const Icon(Icons.add),
        label: Text(isEmployer ? 'เพิ่มตำแหน่ง' : (_selectedTab == 1 ? 'สร้างแผนเรียน' : 'เพิ่มสมาชิก')));
  }

  Future<void> _create(bool employer) async {
    _titleController.clear();
    _detailController.clear();
    final creatingPath = !employer && _selectedTab == 1;
    final dialogTitle = employer ? 'สร้างตำแหน่งงาน' : creatingPath ? 'สร้างแผนการเรียน' : 'เพิ่มสมาชิกองค์กร';
    final addingMember = !employer && !creatingPath;
    final selectedCourses = <String>{};
    final ok = await showDialog<bool>(
        context: context,
        builder: (dialogContext) => AlertDialog(
              title: Text(dialogTitle),
              content: Column(mainAxisSize: MainAxisSize.min, children: [
                TextField(
                    controller: _titleController,
                    autofocus: true,
                    keyboardType: addingMember ? TextInputType.emailAddress : TextInputType.text,
                    decoration: InputDecoration(labelText: employer ? 'ชื่อตำแหน่ง' : creatingPath ? 'ชื่อแผน' : 'อีเมลของสมาชิก')),
                if (!addingMember) ...[
                  const SizedBox(height: 12),
                  TextField(
                      controller: _detailController,
                      decoration: InputDecoration(labelText: employer ? 'สถานที่ / รูปแบบงาน' : 'รายละเอียดแผน')),
                ],
                if (creatingPath) ...[
                  const SizedBox(height: 12),
                  const Align(alignment: Alignment.centerLeft, child: Text('คอร์สในแผน (เลือกได้สูงสุด 20)')),
                  SizedBox(height: 200, width: 320, child: _CoursePicker(selected: selectedCourses)),
                ],
              ]),
              actions: [
                TextButton(onPressed: () => Navigator.pop(dialogContext, false), child: const Text('ยกเลิก')),
                FilledButton(onPressed: () => Navigator.pop(dialogContext, true), child: const Text('บันทึก')),
              ],
            ));
    final first = _titleController.text.trim();
    final second = _detailController.text.trim();
    if (ok != true || first.isEmpty || (!addingMember && second.isEmpty)) return;
    if (employer) {
      await _run(() => ref.read(recruitmentRepositoryProvider).createJob(title: first, location: second),
          refresh: [myJobsProvider], success: 'เพิ่มตำแหน่งงานแล้ว');
    } else if (creatingPath) {
      final me = await ref.read(staffMembershipProvider.future);
      if (me == null) return _toast('ไม่พบองค์กรของคุณ');
      await _run(() => ref.read(orgRepositoryProvider).createPath(me.orgId, title: first, description: second, courseIds: selectedCourses.toList()),
          refresh: [learningPathsProvider], success: 'สร้างแผนการเรียนแล้ว');
    } else {
      await _run(() => ref.read(orgRepositoryProvider).addMember(first),
          refresh: [orgMembersProvider, teamProgressProvider], success: 'เพิ่มสมาชิกแล้ว');
    }
  }
}

const _allRoles = [
  'learner', 'instructor', 'corporate_admin', 'corporate_manager', 'employer', 'admin', 'super_admin',
];

String _roleLabel(String role) => switch (role) {
      'learner' => 'ผู้เรียน',
      'instructor' => 'ผู้สอน',
      'corporate_admin' => 'Corporate Admin',
      'corporate_manager' => 'Corporate Manager',
      'employer' => 'นายจ้าง',
      'admin' => 'ผู้ดูแลระบบ',
      'super_admin' => 'Super Admin',
      'manager' => 'ผู้จัดการทีม',
      'member' => 'สมาชิก',
      _ => role,
    };

String _pathLabel(String status) => switch (status) {
      'active' => 'กำลังใช้งาน',
      'archived' => 'เก็บถาวร',
      _ => 'ฉบับร่าง',
    };

String _paymentLabel(String status) => switch (status) {
      'success' => 'ชำระแล้ว',
      'pending' => 'รอชำระ',
      'failed' => 'ไม่สำเร็จ',
      'refunded' => 'คืนเงินแล้ว',
      _ => status,
    };

String _appLabel(String status) => switch (status) {
      'screened' => 'คัดกรองแล้ว',
      'interview' => 'สัมภาษณ์',
      'offer' => 'เสนอจ้าง',
      'rejected' => 'ไม่ผ่าน',
      _ => 'ใหม่',
    };

class _RoleSpec {
  const _RoleSpec(
      this.title, this.heading, this.description, this.roleLabel, this.tabs);
  final String title, heading, description, roleLabel;
  final List<String> tabs;
}

_RoleSpec? _spec(UserRole role) => switch (role) {
      UserRole.corporateAdmin => const _RoleSpec(
          'Corporate Admin Dashboard',
          'จัดการการเรียนรู้ทั้งองค์กร',
          'จัดทีม วางแผนทักษะ และติดตามผลการเรียนรู้ในพื้นที่เดียว',
          'Corporate Admin',
          ['สมาชิก', 'แผนการเรียน', 'รายงาน']),
      UserRole.corporateManager => const _RoleSpec(
          'Corporate Manager Dashboard',
          'พัฒนาทีมด้วยการเรียนรู้',
          'ติดตามความคืบหน้าและมอบหมายการเรียนให้ทีม',
          'Corporate Manager',
          ['ทีมของฉัน', 'แผนการเรียน', 'ความคืบหน้า']),
      UserRole.employer => const _RoleSpec(
          'Employer Dashboard',
          'สรรหาคนที่ใช่ให้ทีม',
          'จัดการประกาศงานและติดตามผู้สมัครในทุกขั้นตอน',
          'Employer',
          ['ตำแหน่งงาน', 'ผู้สมัคร']),
      UserRole.admin => const _RoleSpec(
          'Administration Dashboard',
          'ดูแลคุณภาพแพลตฟอร์ม',
          'จัดการบัญชี ตรวจสอบคอร์ส และติดตามกิจกรรมระบบ',
          'Administration',
          ['บัญชีผู้ใช้', 'ตรวจสอบคอร์ส', 'ธุรกรรม', 'การชำระเงิน', 'รีวิว', 'หมวดหมู่']),
      UserRole.superAdmin => const _RoleSpec(
          'Super Admin Dashboard',
          'กำกับนโยบายและสิทธิ์ระบบ',
          'ตรวจสอบบทบาทและ audit trail ด้วยสิทธิ์ระดับสูงแบบจำกัด',
          'Super Admin',
          ['Role directory', 'Audit logs', 'บทบาทและสิทธิ์', 'ตั้งค่าระบบ']),
      _ => null,
    };

class _HeroPanel extends StatelessWidget {
  const _HeroPanel({required this.spec, required this.count});
  final _RoleSpec spec;
  final int count;
  @override
  Widget build(BuildContext context) => Container(
        padding: const EdgeInsets.all(24),
        decoration: BoxDecoration(
            gradient: const LinearGradient(
                colors: [Color(0xFF2649D8), Color(0xFF5478FF)]),
            borderRadius: BorderRadius.circular(20)),
        child: Row(children: [
          Expanded(
              child: Column(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  children: [
                Text(spec.heading,
                    style: const TextStyle(
                        color: Colors.white,
                        fontSize: 25,
                        fontWeight: FontWeight.bold)),
                const SizedBox(height: 8),
                Text(spec.description,
                    style:
                        const TextStyle(color: Colors.white70, fontSize: 15)),
              ])),
          const SizedBox(width: 16),
          if (MediaQuery.sizeOf(context).width > 550)
            Container(
              padding: const EdgeInsets.all(16),
              decoration: BoxDecoration(
                  color: Colors.white.withValues(alpha: .15),
                  borderRadius: BorderRadius.circular(16)),
              child: Column(children: [
                Text('$count',
                    style: const TextStyle(
                        color: Colors.white,
                        fontSize: 28,
                        fontWeight: FontWeight.bold)),
                const Text('รายการหลัก',
                    style: TextStyle(color: Colors.white70))
              ]),
            ),
        ]),
      );
}

/// Checklist of published courses used when composing a learning path.
class _CoursePicker extends ConsumerStatefulWidget {
  const _CoursePicker({required this.selected});

  final Set<String> selected;

  @override
  ConsumerState<_CoursePicker> createState() => _CoursePickerState();
}

class _CoursePickerState extends ConsumerState<_CoursePicker> {
  @override
  Widget build(BuildContext context) {
    final courses = ref.watch(publishedCoursesProvider);
    return courses.when(
      loading: () => const Center(child: CircularProgressIndicator()),
      error: (_, __) => const Text('โหลดรายการคอร์สไม่สำเร็จ'),
      data: (list) => ListView(
        children: [
          for (final c in list)
            CheckboxListTile(
              dense: true,
              value: widget.selected.contains(c.id),
              title: Text(c.title),
              onChanged: (v) => setState(() {
                if (v == true) {
                  if (widget.selected.length < 20) widget.selected.add(c.id);
                } else {
                  widget.selected.remove(c.id);
                }
              }),
            ),
        ],
      ),
    );
  }
}

/// One text field of a [_FormDialog].
class _Field {
  const _Field(this.label, {this.initial = '', this.maxLength, this.maxLines = 1, this.keyboard, this.hint});
  final String label;
  final String initial;
  final int? maxLength;
  final int maxLines;
  final TextInputType? keyboard;
  final String? hint;
}

/// A dialog of text fields that owns (and disposes) its controllers, so they
/// outlive the closing animation. Returns the trimmed values, or null when
/// cancelled; [validate] keeps the dialog open with an error message.
class _FormDialog extends StatefulWidget {
  const _FormDialog({required this.title, required this.fields, this.intro, this.extra, this.validate, this.saveLabel = 'บันทึก'});

  final String title;
  final List<_Field> fields;
  final Widget? intro;
  final Widget? extra;
  final String? Function(List<String> values)? validate;
  final String saveLabel;

  static Future<List<String>?> show(BuildContext context,
          {required String title,
          required List<_Field> fields,
          Widget? intro,
          Widget? extra,
          String? Function(List<String> values)? validate,
          String saveLabel = 'บันทึก'}) =>
      showDialog<List<String>>(
        context: context,
        builder: (_) => _FormDialog(
            title: title, fields: fields, intro: intro, extra: extra, validate: validate, saveLabel: saveLabel),
      );

  @override
  State<_FormDialog> createState() => _FormDialogState();
}

class _FormDialogState extends State<_FormDialog> {
  late final List<TextEditingController> _controllers = [
    for (final f in widget.fields) TextEditingController(text: f.initial),
  ];
  String? _error;

  @override
  void dispose() {
    for (final c in _controllers) {
      c.dispose();
    }
    super.dispose();
  }

  void _save() {
    final values = [for (final c in _controllers) c.text.trim()];
    final error = widget.validate?.call(values);
    if (error != null) {
      setState(() => _error = error);
      return;
    }
    Navigator.pop(context, values);
  }

  @override
  Widget build(BuildContext context) {
    return AlertDialog(
      title: Text(widget.title),
      content: SingleChildScrollView(
        child: Column(mainAxisSize: MainAxisSize.min, crossAxisAlignment: CrossAxisAlignment.start, children: [
          if (widget.intro != null) ...[widget.intro!, const SizedBox(height: 12)],
          for (var i = 0; i < widget.fields.length; i++)
            TextField(
              controller: _controllers[i],
              autofocus: i == 0,
              maxLength: widget.fields[i].maxLength,
              maxLines: widget.fields[i].maxLines,
              keyboardType: widget.fields[i].keyboard,
              decoration: InputDecoration(labelText: widget.fields[i].label, hintText: widget.fields[i].hint),
            ),
          if (widget.extra != null) ...[const SizedBox(height: 8), widget.extra!],
          if (_error != null)
            Padding(
              padding: const EdgeInsets.only(top: 8),
              child: Text(_error!, style: const TextStyle(color: AppColors.danger)),
            ),
        ]),
      ),
      actions: [
        TextButton(onPressed: () => Navigator.pop(context), child: const Text('ยกเลิก')),
        FilledButton(onPressed: _save, child: Text(widget.saveLabel)),
      ],
    );
  }
}

/// Checkbox list of every permission for one role. Permissions the server
/// never grants from the screen (role.manage) are shown disabled.
class _PermissionDialog extends StatefulWidget {
  const _PermissionDialog({required this.overview, required this.role});
  final RolesOverview overview;
  final AdminRole role;

  @override
  State<_PermissionDialog> createState() => _PermissionDialogState();
}

class _PermissionDialogState extends State<_PermissionDialog> {
  late final Set<String> _selected = {...widget.role.permissions};

  @override
  Widget build(BuildContext context) {
    final r = widget.role;
    return AlertDialog(
      title: Text('สิทธิ์ของ ${r.nameTh.isEmpty ? r.code : r.nameTh}'),
      content: SizedBox(
        width: 420,
        child: ListView(shrinkWrap: true, children: [
          Text('มีผลกับ ${r.userCount} บัญชีทันทีที่บันทึก และบันทึกลง audit log'),
          const SizedBox(height: 8),
          for (final p in widget.overview.permissions)
            CheckboxListTile(
              dense: true,
              value: _selected.contains(p.code),
              title: Text(p.code),
              subtitle: Text(widget.overview.nonGrantable.contains(p.code) ? '${p.description} (เฉพาะ Super Admin)' : p.description),
              onChanged: widget.overview.nonGrantable.contains(p.code)
                  ? null
                  : (v) => setState(() => v == true ? _selected.add(p.code) : _selected.remove(p.code)),
            ),
        ]),
      ),
      actions: [
        TextButton(onPressed: () => Navigator.pop(context), child: const Text('ยกเลิก')),
        FilledButton(
            onPressed: () => Navigator.pop(context, [
                  for (final p in widget.overview.permissions)
                    if (_selected.contains(p.code)) p.code,
                ]),
            child: const Text('บันทึก')),
      ],
    );
  }
}
