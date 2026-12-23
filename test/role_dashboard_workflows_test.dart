import 'package:ab_learning/core/router/role_guard.dart';
import 'package:ab_learning/features/auth/presentation/screens/role_dashboard_screen.dart';
import 'package:ab_learning/features/marketplace/presentation/providers/course_providers.dart';
import 'package:ab_learning/features/workspace/presentation/providers/workspace_providers.dart';
import 'package:flutter/material.dart';
import 'package:ab_learning/core/widgets/app_button.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'support/fake_workspace.dart';

Widget _app(UserRole role, List<Override> overrides) => ProviderScope(
      overrides: overrides,
      child: MaterialApp(home: RoleDashboardScreen(role: role)),
    );

void main() {
  testWidgets('corporate admin adds a member through the repository', (tester) async {
    await tester.pumpWidget(_app(UserRole.corporateAdmin, [
      orgRepositoryProvider.overrideWithValue(FakeOrgRepository()),
    ]));
    await tester.pumpAndSettle();
    expect(find.text('Acme Admin'), findsOneWidget);

    await tester.tap(find.text('เพิ่มสมาชิก'));
    await tester.pumpAndSettle();
    await tester.enterText(find.byType(TextField).at(0), 'newhire@acme.co');
    await tester.tap(find.text('บันทึก'));
    await tester.pumpAndSettle();
    expect(find.text('newhire'), findsOneWidget);
  });

  testWidgets('employer publishes a job opening through the repository', (tester) async {
    await tester.pumpWidget(_app(UserRole.employer, [
      recruitmentRepositoryProvider.overrideWithValue(FakeRecruitmentRepository()),
    ]));
    await tester.pumpAndSettle();
    expect(find.text('ยังไม่มีรายการ'), findsOneWidget);

    await tester.tap(find.text('เพิ่มตำแหน่ง'));
    await tester.pumpAndSettle();
    await tester.enterText(find.byType(TextField).at(0), 'QA Engineer');
    await tester.enterText(find.byType(TextField).at(1), 'Remote');
    await tester.tap(find.text('บันทึก'));
    await tester.pumpAndSettle();
    expect(find.text('QA Engineer'), findsOneWidget);
  });

  testWidgets('administrator approves a submitted course', (tester) async {
    final admin = FakeAdminRepository();
    await tester.pumpWidget(_app(UserRole.admin, [
      adminRepositoryProvider.overrideWithValue(admin),
    ]));
    await tester.pumpAndSettle();
    await tester.tap(find.text('ตรวจสอบคอร์ส'));
    await tester.pumpAndSettle();
    expect(find.text('Flutter พื้นฐาน'), findsOneWidget);

    final approve = find.byTooltip('อนุมัติคอร์ส');
    await tester.ensureVisible(approve); // the button is below the 600px test viewport
    await tester.pumpAndSettle();
    await tester.tap(approve);
    await tester.pumpAndSettle();
    expect(admin.lastReview, 'published');
    expect(find.text('Flutter พื้นฐาน'), findsNothing);
  });

  Future<void> openTab(WidgetTester tester, String label) async {
    final chip = find.widgetWithText(ChoiceChip, label);
    await tester.ensureVisible(chip);
    await tester.pumpAndSettle();
    await tester.tap(chip);
    await tester.pumpAndSettle();
  }

  /// Presses the IconButton/TextButton behind [f] (a tooltip or label) without
  /// depending on where it lands in the test viewport.
  Future<void> tapVisible(WidgetTester tester, Finder f) async {
    final button = find.ancestor(of: f, matching: find.byWidgetPredicate((w) => w is ButtonStyleButton || w is IconButton));
    final w = tester.widget(button.first);
    final onPressed = w is IconButton ? w.onPressed : (w as ButtonStyleButton).onPressed;
    expect(onPressed, isNotNull, reason: 'button is disabled');
    onPressed!();
    await tester.pumpAndSettle();
  }

  void tallView(WidgetTester tester) {
    tester.view.physicalSize = const Size(1400, 2600);
    tester.view.devicePixelRatio = 1;
    addTearDown(tester.view.reset);
  }

  testWidgets('administrator adds, edits and deletes a category', (tester) async {
    tallView(tester);
    final admin = FakeAdminRepository();
    await tester.pumpWidget(_app(UserRole.admin, [adminRepositoryProvider.overrideWithValue(admin)]));
    await tester.pumpAndSettle();
    await openTab(tester, 'หมวดหมู่');
    expect(find.text('โปรแกรมมิ่ง · Programming'), findsOneWidget);
    // In use: delete is disabled.
    expect(tester.widget<IconButton>(find.widgetWithIcon(IconButton, Icons.delete_outline)).onPressed, isNull);

    await tester.tap(find.text('เพิ่มหมวดหมู่'));
    await tester.pumpAndSettle();
    await tester.enterText(find.byType(TextField).at(0), 'ข้อมูล');
    await tester.enterText(find.byType(TextField).at(1), 'Data');
    await tester.tap(find.text('บันทึก'));
    await tester.pumpAndSettle();
    expect(admin.categoryList.last.nameEn, 'Data');
    expect(find.text('ข้อมูล · Data'), findsOneWidget);

    await tapVisible(tester, find.byTooltip('แก้ไขหมวดหมู่').last);
    await tester.enterText(find.byType(TextField).at(1), 'Data Science');
    await tester.tap(find.text('บันทึก'));
    await tester.pumpAndSettle();
    expect(find.text('ข้อมูล · Data Science'), findsOneWidget);

    await tapVisible(tester, find.byTooltip('ลบหมวดหมู่'));
    await tester.tap(find.widgetWithText(AppButton, 'ลบ'));
    await tester.pumpAndSettle();
    expect(admin.categoryList, hasLength(1));
  });

  testWidgets('administrator deletes an inappropriate review', (tester) async {
    tallView(tester);
    final admin = FakeAdminRepository();
    await tester.pumpWidget(_app(UserRole.admin, [adminRepositoryProvider.overrideWithValue(admin)]));
    await tester.pumpAndSettle();
    await openTab(tester, 'รีวิว');
    expect(find.textContaining('spam link'), findsOneWidget);
    await tapVisible(tester, find.byTooltip('ลบรีวิว'));
    await tester.tap(find.widgetWithText(AppButton, 'ลบ'));
    await tester.pumpAndSettle();
    expect(admin.reviewList, isEmpty);
    expect(find.text('ไม่พบรีวิว'), findsOneWidget);
  });

  testWidgets('administrator removes a reported answer from the report queue', (tester) async {
    tallView(tester);
    final admin = FakeAdminRepository();
    await tester.pumpWidget(_app(UserRole.admin, [adminRepositoryProvider.overrideWithValue(admin)]));
    await tester.pumpAndSettle();
    await openTab(tester, 'รายงานเนื้อหา');
    expect(find.textContaining('คำตอบ: คำตอบหยาบคาย'), findsOneWidget);
    expect(find.textContaining('เหตุผล: ไม่สุภาพ'), findsOneWidget);
    await tapVisible(tester, find.byTooltip('ลบเนื้อหานี้'));
    expect(find.text('การลบนี้ย้อนกลับไม่ได้'), findsOneWidget);
    await tester.enterText(find.widgetWithText(TextField, 'หมายเหตุ (ไม่บังคับ)'), 'ไม่สุภาพ');
    await tester.tap(find.widgetWithText(AppButton, 'ลบเนื้อหา'));
    await tester.pumpAndSettle();
    expect(admin.resolved, ['r1:remove']);
    expect(find.text('ไม่มีรายงานที่รอตรวจสอบ'), findsOneWidget);
  });

  testWidgets('administrator refunds a payment with a reason', (tester) async {
    tallView(tester);
    final admin = FakeAdminRepository();
    await tester.pumpWidget(_app(UserRole.admin, [adminRepositoryProvider.overrideWithValue(admin)]));
    await tester.pumpAndSettle();
    await openTab(tester, 'การชำระเงิน');
    expect(find.textContaining('ORD-1'), findsOneWidget);
    await tapVisible(tester, find.text('คืนเงิน'));
    // A reason is required.
    await tester.tap(find.text('ยืนยันคืนเงิน'));
    await tester.pumpAndSettle();
    expect(find.text('กรุณาระบุเหตุผลอย่างน้อย 3 ตัวอักษร'), findsOneWidget);
    await tester.enterText(find.byType(TextField).at(1), 'ลูกค้าขอยกเลิก');
    await tester.tap(find.text('ยืนยันคืนเงิน'));
    await tester.pumpAndSettle();
    expect(admin.lastRefund, 'pay1:all:ลูกค้าขอยกเลิก');
    expect(find.text('คืนเงิน'), findsNothing);
  });

  testWidgets('employer edits a job opening', (tester) async {
    tallView(tester);
    final jobs = FakeRecruitmentRepository();
    await jobs.createJob(title: 'QA Engineer', location: 'Remote');
    await tester.pumpWidget(_app(UserRole.employer, [recruitmentRepositoryProvider.overrideWithValue(jobs)]));
    await tester.pumpAndSettle();
    await tapVisible(tester, find.byTooltip('แก้ไขตำแหน่ง'));
    await tester.enterText(find.byType(TextField).at(0), 'Senior QA Engineer');
    await tester.tap(find.text('บันทึก'));
    await tester.pumpAndSettle();
    expect(find.text('Senior QA Engineer'), findsOneWidget);
  });

  testWidgets('corporate admin renames a learning path', (tester) async {
    tallView(tester);
    final org = FakeOrgRepository();
    await org.createPath('org1', title: 'Onboarding', description: 'Week 1');
    await tester.pumpWidget(_app(UserRole.corporateAdmin, [
      orgRepositoryProvider.overrideWithValue(org),
      publishedCoursesProvider.overrideWith((ref) async => const []),
    ]));
    await tester.pumpAndSettle();
    await openTab(tester, 'แผนการเรียน');
    await tapVisible(tester, find.byTooltip('แก้ไขแผน'));
    await tester.enterText(find.byType(TextField).at(0), 'Onboarding 2027');
    await tester.tap(find.text('บันทึก'));
    await tester.pumpAndSettle();
    expect(find.text('Onboarding 2027'), findsOneWidget);
  });

  testWidgets('super admin changes a role\'s permissions', (tester) async {
    tallView(tester);
    final admin = FakeAdminRepository();
    await tester.pumpWidget(_app(UserRole.superAdmin, [adminRepositoryProvider.overrideWithValue(admin)]));
    await tester.pumpAndSettle();
    await openTab(tester, 'บทบาทและสิทธิ์');
    expect(find.text('นายจ้าง (EMPLOYER)'), findsOneWidget);
    // The super admin role is locked.
    expect(tester.widget<IconButton>(find.widgetWithIcon(IconButton, Icons.lock_outline)).onPressed, isNull);

    await tapVisible(tester, find.byTooltip('แก้ไขสิทธิ์'));
    // role.manage can never be granted from the screen.
    expect(tester.widget<CheckboxListTile>(find.widgetWithText(CheckboxListTile, 'role.manage')).onChanged, isNull);
    await tester.tap(find.widgetWithText(CheckboxListTile, 'job.manage'));
    await tester.pumpAndSettle();
    await tester.tap(find.text('บันทึก'));
    await tester.pumpAndSettle();
    expect(admin.lastRolePermissions, 'EMPLOYER:');
    expect(find.textContaining('ไม่มีสิทธิ์พิเศษ · 0 สิทธิ์'), findsOneWidget);
  });

  testWidgets('super admin edits a setting within its range', (tester) async {
    tallView(tester);
    final admin = FakeAdminRepository();
    await tester.pumpWidget(_app(UserRole.superAdmin, [adminRepositoryProvider.overrideWithValue(admin)]));
    await tester.pumpAndSettle();
    await openTab(tester, 'ตั้งค่าระบบ');
    expect(find.text('payments.mode'), findsOneWidget);
    expect(find.textContaining('ล็อกไว้'), findsOneWidget);

    await tapVisible(tester, find.byTooltip('แก้ไขค่า'));
    await tester.enterText(find.byType(TextField), '95');
    await tester.tap(find.text('บันทึก'));
    await tester.pumpAndSettle();
    expect(find.text('ค่าต้องอยู่ระหว่าง 0 ถึง 90'), findsOneWidget);
    expect(admin.lastSetting, isNull);

    await tester.enterText(find.byType(TextField), '25');
    await tester.tap(find.text('บันทึก'));
    await tester.pumpAndSettle();
    expect(admin.lastSetting, 'platform.fee_percent=25');
    expect(find.textContaining('แก้ไขได้ · 25'), findsOneWidget);
  });
}
