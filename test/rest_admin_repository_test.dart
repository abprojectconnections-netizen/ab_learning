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
}
