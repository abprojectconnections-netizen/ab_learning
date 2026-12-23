import 'dart:convert';

import 'package:ab_learning/core/network/api_client.dart';
import 'package:ab_learning/core/network/api_exception.dart';
import 'package:ab_learning/features/report/data/report_repository.dart';
import 'package:ab_learning/features/report/presentation/report_dialog.dart';
import 'package:ab_learning/features/workspace/data/rest_admin_repository.dart';
import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:http/http.dart' as http;
import 'package:http/testing.dart';

import 'support/fake_token_storage.dart';

http.Response _json(Object body, [int status = 200]) =>
    http.Response(jsonEncode(body), status, headers: {'content-type': 'application/json; charset=utf-8'});

ApiClient _client(List<String> calls, http.Response Function(http.Request) reply) => ApiClient(
      baseUrl: 'https://api.example.test',
      tokenStorage: FakeTokenStorage()..access = 'tok',
      client: MockClient((r) async {
        calls.add('${r.method} ${r.url.path}${r.url.hasQuery ? '?${r.url.query}' : ''} ${r.body}');
        return reply(r);
      }),
    );

class _FakeReports implements ReportRepository {
  final filed = <String>[];
  Object? error;
  bool created = true;
  @override
  Future<bool> report(ReportTarget target, String id, String reason) async {
    if (error != null) throw error!;
    filed.add('${target.api}:$id:$reason');
    return created;
  }
}

Future<void> _openDialog(WidgetTester tester, _FakeReports repo) async {
  await tester.pumpWidget(ProviderScope(
    overrides: [reportRepositoryProvider.overrideWithValue(repo)],
    child: const MaterialApp(home: Scaffold(body: Center(child: ReportButton(target: ReportTarget.answer, id: '11')))),
  ));
  await tester.tap(find.byTooltip('รายงานคำตอบ'));
  await tester.pumpAndSettle();
}

void main() {
  test('ReportRepository posts the target and reason', () async {
    final calls = <String>[];
    final repo = ReportRepository(_client(calls, (_) => _json({'id': 3, 'created': false})));
    expect(await repo.report(ReportTarget.question, '5', 'สแปม'), isFalse);
    expect(calls.single, 'POST /api/v1/reports {"target_type":"post","target_id":5,"reason":"สแปม"}');
    expect(() => repo.report(ReportTarget.course, 'x', 'สแปม'), throwsArgumentError);
  });

  test('RestAdminRepository lists and resolves content reports', () async {
    final calls = <String>[];
    final repo = RestAdminRepository(_client(calls, (r) {
      if (r.method == 'POST') return _json({'closed': 2});
      return _json([
        {
          'id': 12, 'target_type': 'comment', 'target_id': 11, 'target_title': 'คำตอบ', 'target_exists': true,
          'course_id': 3, 'question_id': 5, 'reason': 'ไม่สุภาพ', 'reporter_name': 'Ann', 'reporter_email': 'a@x.test',
          'status': 'open', 'review_note': '', 'created_at': '2026-12-23T10:00:00Z'
        },
        {
          'id': 13, 'target_type': 'course', 'target_id': 3, 'target_title': 'Go', 'target_exists': true,
          'course_id': 3, 'question_id': 0, 'reason': 'เก่า', 'reporter_name': '', 'reporter_email': 'b@x.test',
          'status': 'open'
        },
      ]);
    }));
    final list = await repo.contentReports(status: 'all');
    expect(list.map((r) => r.canRemove), [true, false]);
    expect(list.first.questionId, '5');
    expect(await repo.resolveContentReport('12', action: 'remove', note: 'ลบ'), 2);
    expect(calls, [
      'GET /api/v1/admin/reports?status=all ',
      'POST /api/v1/admin/reports/12/resolve {"status":"remove","note":"ลบ"}',
    ]);
  });

  testWidgets('report dialog needs a reason, then files it', (tester) async {
    final repo = _FakeReports();
    await _openDialog(tester, repo);
    await tester.tap(find.text('ส่งรายงาน'));
    await tester.pumpAndSettle();
    expect(find.text('กรุณาเลือกเหตุผล'), findsOneWidget);
    await tester.tap(find.text('ถ้อยคำไม่สุภาพหรือคุกคาม'));
    await tester.enterText(find.byType(TextField), ' ด่าผู้เรียนคนอื่น ');
    await tester.tap(find.text('ส่งรายงาน'));
    await tester.pumpAndSettle();
    expect(repo.filed, ['comment:11:ถ้อยคำไม่สุภาพหรือคุกคาม: ด่าผู้เรียนคนอื่น']);
    expect(find.textContaining('ส่งรายงานแล้ว'), findsOneWidget);
  });

  testWidgets('"other" needs an explanation; a repeat report says so', (tester) async {
    final repo = _FakeReports()..created = false;
    await _openDialog(tester, repo);
    await tester.tap(find.text('อื่น ๆ'));
    await tester.tap(find.text('ส่งรายงาน'));
    await tester.pumpAndSettle();
    expect(find.textContaining('กรุณาอธิบายเพิ่มเติม'), findsOneWidget);
    await tester.enterText(find.byType(TextField), 'ลิงก์อันตราย');
    await tester.tap(find.text('ส่งรายงาน'));
    await tester.pumpAndSettle();
    expect(find.textContaining('คุณรายงานคำตอบนี้ไว้แล้ว'), findsOneWidget);
  });

  testWidgets('a deleted target shows a clear error and keeps the dialog open', (tester) async {
    final repo = _FakeReports()..error = const ApiException(statusCode: 404, message: 'not found');
    await _openDialog(tester, repo);
    await tester.tap(find.text('สแปมหรือโฆษณา'));
    await tester.tap(find.text('ส่งรายงาน'));
    await tester.pumpAndSettle();
    expect(find.text('ไม่พบคำตอบนี้ อาจถูกลบไปแล้ว'), findsOneWidget);
    expect(find.text('รายงานคำตอบ'), findsOneWidget);
  });
}
