import 'dart:convert';

import 'package:ab_learning/core/network/api_client.dart';
import 'package:ab_learning/core/network/api_exception.dart';
import 'package:ab_learning/features/workspace/data/rest_admin_repository.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:http/http.dart' as http;
import 'package:http/testing.dart';

import 'support/fake_token_storage.dart';

http.Response json(Object body, [int status = 200]) => http.Response(
      jsonEncode(body),
      status,
      headers: {'content-type': 'application/json; charset=utf-8'},
    );

(RestAdminRepository, List<http.Request>) harness(
    Future<http.Response> Function(http.Request) handler) {
  final log = <http.Request>[];
  return (
    RestAdminRepository(ApiClient(
      baseUrl: 'https://api.example.test',
      tokenStorage: FakeTokenStorage()..access = 'tok',
      client: MockClient((r) async {
        log.add(r);
        return handler(r);
      }),
    )),
    log
  );
}

void main() {
  test('users map API role codes to app roles', () async {
    final (repo, _) = harness((r) async => json([
          {'id': 1, 'email': 'a@x.test', 'role': 'CORP_ADMIN', 'status': 'active', 'first_name': 'Ada', 'last_name': 'Lee'},
          {'id': 2, 'email': 'b@x.test', 'role': 'SUPER_ADMIN', 'status': 'suspended', 'first_name': '', 'last_name': ''},
        ]));
    final users = await repo.users();
    expect(users.map((u) => u.role), ['corporate_admin', 'super_admin']);
    expect(users.first.displayName, 'Ada Lee');
    expect(users.last.isActive, isFalse);
  });

  test('role and status changes use PUT with API codes', () async {
    final (repo, log) = harness((r) async => json({}));
    await repo.setUserRole('5', 'corporate_manager');
    await repo.setUserStatus('5', 'suspended');
    expect(log.map((r) => jsonDecode(r.body)), [
      {'role': 'CORP_MANAGER'},
      {'status': 'suspended'},
    ]);
    expect(log.first.url.path, '/api/v1/admin/users/5');
    expect(() => repo.setUserRole('5', 'god'), throwsArgumentError);
    expect(() => repo.setUserStatus('5', 'banned'), throwsArgumentError);
  });

  test('unlinking Firebase posts the reason; an unlinked account is 409',
      () async {
    final (repo, log) = harness((r) async => r.url.path.endsWith('/9/firebase-unlink')
        ? json({'error': 'invalid state for this action'}, 409)
        : json({'id': 5, 'firebase_linked': false}));
    await repo.unlinkFirebase('5', reason: '  re-created Firebase account ');
    expect(log.single.method, 'POST');
    expect(log.single.url.path, '/api/v1/admin/users/5/firebase-unlink');
    expect(jsonDecode(log.single.body), {'reason': 're-created Firebase account'});
    await expectLater(repo.unlinkFirebase('9', reason: 'again'),
        throwsA(isA<ApiException>().having((e) => e.statusCode, 's', 409)));
  });

  test('a refused role change surfaces 403', () async {
    final (repo, _) = harness((r) async => json({'error': 'only a super admin'}, 403));
    await expectLater(repo.setUserRole('5', 'admin'),
        throwsA(isA<ApiException>().having((e) => e.statusCode, 's', 403)));
  });

  test('course review: approve, and send back with a reason', () async {
    final (repo, log) = harness((r) async => json({}));
    await repo.reviewCourse('7', approve: true);
    await repo.reviewCourse('7', approve: false);
    expect(log[0].url.path, '/api/v1/admin/courses/7/approve');
    expect(log[1].url.path, '/api/v1/admin/courses/7/reject');
    expect(jsonDecode(log[1].body)['reason'], isNotEmpty);
  });

  test('pending instructors, pending courses, sales today and audit', () async {
    final (repo, log) = harness((r) async => switch (r.url.path) {
          '/api/v1/admin/instructors/pending' => json([
              {'id': 3, 'user_id': 9, 'email': 'i@x.test', 'first_name': '', 'last_name': ''},
            ]),
          '/api/v1/admin/courses/pending' => json([
              {'id': 7, 'title': 'Go', 'instructor': 'Nina Sato'},
            ]),
          '/api/v1/admin/sales/today' => json({'count': 4, 'total': 2800.5}),
          _ => json([
              {'id': 1, 'action': 'payment.refund', 'actor_email': 'admin@x.test', 'target_type': 'payment', 'created_at': '2026-12-02T01:00:00Z'},
            ]),
        });
    expect((await repo.pendingInstructorApplications()).single.displayName, 'i@x.test');
    expect((await repo.pendingCourses()).single.instructorName, 'Nina Sato');
    final s = await repo.salesToday();
    expect([s.count, s.total], [4, 2800.5]);
    final audit = await repo.auditLog(limit: 500);
    expect(audit.single.actorUid, 'admin@x.test');
    expect(log.last.url.queryParameters['limit'], '200');
  });

  test('payouts list and mark paid with a reference', () async {
    final (repo, log) = harness((r) async => r.method == 'GET'
        ? json([
            {'id': 4, 'instructor_name': 'Nina Sato', 'amount': 1500, 'status': 'pending', 'requested_on': '2026-12-01'},
            {'id': 3, 'instructor_name': 'Nina Sato', 'amount': 900, 'status': 'paid', 'requested_on': '2026-11-01'},
          ])
        : json({'status': 'paid'}));
    final list = await repo.payouts();
    expect(list.map((p) => p.isPending), [true, false]);
    expect(list.first.requestedAt, DateTime(2026, 12, 1));
    await repo.markPayoutPaid('4', ' TRX-001 ');
    expect(log.last.url.path, '/api/v1/admin/payouts/4/paid');
    expect(jsonDecode(log.last.body), {'reference': 'TRX-001'});
    expect(() => repo.markPayoutPaid('4', 'x'), throwsArgumentError);
  });

  group('payments, reviews and categories', () {
    test('payments map amounts and refund sends the reason', () async {
      final (repo, log) = harness((r) async => r.method == 'GET'
          ? json([
              {'id': 7, 'order_code': 'ORD-7', 'user_email': 'a@b.test', 'amount': 990, 'refunded_amount': 90,
               'method': 'card', 'status': 'success', 'order_status': 'paid', 'paid_at': '2026-12-01T03:00:00Z'},
            ])
          : json({'refund_id': 1}));
      final p = (await repo.payments(status: 'success')).single;
      expect(log.single.url.toString(), 'https://api.example.test/api/v1/admin/payments?status=success');
      expect(p.refundable, 900);
      expect(p.canRefund, isTrue);
      expect(p.paidAt, isNotNull);
      await repo.refundPayment('7', reason: ' duplicate ');
      await repo.refundPayment('7', amount: 100, reason: 'partial');
      expect(log[1].url.path, '/api/v1/admin/payments/7/refund');
      expect(jsonDecode(log[1].body), {'reason': 'duplicate'});
      expect(jsonDecode(log[2].body), {'amount': 100, 'reason': 'partial'});
      expect(repo.supportsCatalog, isTrue);
    });

    test('reviews filter and delete', () async {
      final (repo, log) = harness((r) async => r.method == 'GET'
          ? json([
              {'id': 5, 'course_id': 3, 'course_title': 'Go', 'reviewer_name': 'Ann', 'reviewer_email': 'a@b.test',
               'rating': 1, 'comment': 'spam', 'created_at': '2026-12-01T03:00:00Z'},
            ])
          : http.Response('', 204));
      final r = (await repo.reviews(query: ' spam ', maxRating: 2)).single;
      expect(log.single.url.queryParameters, {'q': 'spam', 'max_rating': '2'});
      expect((r.id, r.courseTitle, r.rating), ('5', 'Go', 1));
      await repo.reviews();
      expect(log[1].url.toString(), 'https://api.example.test/api/v1/admin/reviews');
      await repo.deleteReview('5');
      expect('${log[2].method} ${log[2].url.path}', 'DELETE /api/v1/admin/reviews/5');
    });

    test('categories list, create, edit and delete', () async {
      final (repo, log) = harness((r) async => switch (r.method) {
            'GET' => json([
                {'id': 1, 'name_th': 'โปรแกรม', 'name_en': 'Programming', 'slug': 'programming', 'course_count': 4},
              ]),
            'DELETE' => http.Response('', 204),
            _ => json({'id': 2}, r.method == 'POST' ? 201 : 200),
          });
      final c = (await repo.categories()).single;
      expect((c.id, c.slug, c.courseCount), ('1', 'programming', 4));
      await repo.saveCategory(nameTh: ' ข้อมูล ', nameEn: 'Data');
      await repo.saveCategory(id: '2', nameTh: 'ข้อมูล', nameEn: 'Data', slug: 'data-science');
      await repo.deleteCategory('2');
      expect(log.skip(1).map((r) => '${r.method} ${r.url.path}'), [
        'POST /api/v1/admin/categories',
        'PUT /api/v1/admin/categories/2',
        'DELETE /api/v1/admin/categories/2',
      ]);
      expect(jsonDecode(log[1].body), {'name_th': 'ข้อมูล', 'name_en': 'Data', 'slug': ''});
      expect(jsonDecode(log[2].body)['slug'], 'data-science');
    });

    test('conflicts surface as ApiException', () async {
      final (repo, _) = harness((r) async => json({'error': 'conflict: 3 course(s) still use this category'}, 409));
      await expectLater(repo.deleteCategory('1'),
          throwsA(isA<ApiException>().having((e) => e.statusCode, 'status', 409)));
    });
  });

  group('roles & permissions, settings', () {
    test('roles map permissions, locked roles and non-grantable codes', () async {
      final (repo, log) = harness((r) async => r.method == 'GET'
          ? json({
              'roles': [
                {'code': 'ADMIN', 'name_th': 'ผู้ดูแล', 'name_en': 'Admin', 'user_count': 2, 'permissions': ['audit.read'], 'locked': false},
                {'code': 'SUPER_ADMIN', 'name_th': 'สูงสุด', 'name_en': 'Super', 'user_count': 1, 'permissions': ['audit.read', 'role.manage'], 'locked': true},
              ],
              'permissions': [
                {'code': 'audit.read', 'description': 'View the audit log'},
                {'code': 'role.manage', 'description': 'Change role permissions'},
              ],
              'non_grantable': ['role.manage'],
            })
          : json({'role': 'ADMIN', 'permissions': []}));
      final o = await repo.roles();
      expect(o.roles.map((r) => (r.code, r.userCount, r.locked)), [('ADMIN', 2, false), ('SUPER_ADMIN', 1, true)]);
      expect(o.roles.first.permissions, ['audit.read']);
      expect(o.permissions.map((p) => p.code), ['audit.read', 'role.manage']);
      expect(o.nonGrantable, {'role.manage'});
      await repo.setRolePermissions('ADMIN', []);
      expect('${log[1].method} ${log[1].url.path}', 'PUT /api/v1/admin/roles/ADMIN/permissions');
      expect(jsonDecode(log[1].body), {'permissions': []});
    });

    test('settings map editability and send numeric values', () async {
      final (repo, log) = harness((r) async => r.method == 'GET'
          ? json([
              {'key': 'platform.fee_percent', 'value': 20, 'description': 'Fee', 'editable': true, 'managed_by': '', 'min': 0, 'max': 90, 'updated_by': 'super@x.test'},
              {'key': 'payments.mode', 'value': 'sandbox', 'description': 'Mode', 'editable': false, 'managed_by': 'locked', 'note': 'needs approval'},
            ])
          : http.Response('', 204));
      final s = await repo.settings();
      expect((s[0].editable, s[0].max, s[0].updatedBy, s[0].value), (true, 90.0, 'super@x.test', 20));
      expect((s[1].editable, s[1].managedBy, s[1].note, s[1].min), (false, 'locked', 'needs approval', null));
      await repo.updateSetting('platform.fee_percent', 25.5);
      expect('${log[1].method} ${log[1].url.path}', 'PUT /api/v1/admin/settings/platform.fee_percent');
      expect(jsonDecode(log[1].body), {'value': 25.5});
    });

    test('a locked setting surfaces the 409 as ApiException', () async {
      final (repo, _) = harness((r) async => json({'error': 'invalid state for this action: live payments need explicit authorization'}, 409));
      await expectLater(repo.updateSetting('payments.mode', 1),
          throwsA(isA<ApiException>().having((e) => e.statusCode, 'status', 409)));
    });
  });
}
