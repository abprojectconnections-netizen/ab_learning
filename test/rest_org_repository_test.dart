import 'dart:convert';

import 'package:ab_learning/core/network/api_client.dart';
import 'package:ab_learning/features/workspace/data/rest_org_repository.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:http/http.dart' as http;
import 'package:http/testing.dart';

import 'support/fake_token_storage.dart';

http.Response json(Object body, [int status = 200]) => http.Response(
      jsonEncode(body),
      status,
      headers: {'content-type': 'application/json; charset=utf-8'},
    );

(RestOrgRepository, List<http.Request>) harness(
    Future<http.Response> Function(http.Request) handler) {
  final log = <http.Request>[];
  return (
    RestOrgRepository(ApiClient(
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

final employees = [
  {'id': 11, 'user_id': 5, 'name': 'Ada Lee', 'email': 'ada@x.test', 'role_in_org': 'employee', 'status': 'active', 'courses_enrolled': 3, 'courses_completed': 1},
  {'id': 12, 'user_id': 6, 'name': 'Bo', 'email': 'bo@x.test', 'role_in_org': 'manager', 'status': 'inactive', 'courses_enrolled': 0, 'courses_completed': 0},
];

void main() {
  test('staff membership; non-staff gives null', () async {
    final (repo, _) = harness((r) async =>
        json({'organization_id': 4, 'organization': 'Acme', 'role_in_org': 'admin', 'status': 'active'}));
    final m = await repo.myStaffMembership();
    expect(m!.orgId, '4');
    expect(m.role, 'admin');

    for (final code in [403, 404]) {
      final (none, _) = harness((r) async => json({'error': 'x'}, code));
      expect(await none.myStaffMembership(), isNull, reason: '$code');
    }
    final (employee, _) = harness((r) async => json({'organization_id': 4, 'role_in_org': 'employee', 'status': 'active'}));
    expect(await employee.myStaffMembership(), isNull);
  });

  test('members and team progress map API names', () async {
    final (repo, log) = harness((r) async => json(employees));
    final members = await repo.members('4');
    expect(members.map((m) => m.role), ['member', 'manager']);
    expect(members.map((m) => m.status), ['active', 'suspended']);
    expect(members.first.uid, '11');
    expect(log.single.url.queryParameters['limit'], '100');
    final team = await repo.teamProgress();
    expect(team.first.enrolledCourses, 3);
    expect(team.first.completedCourses, 1);
  });

  test('member changes use API vocabulary', () async {
    final (repo, log) = harness((r) async => json({}));
    await repo.addMember(' bo@x.test ', manager: true);
    await repo.setMemberStatus('4', '12', 'suspended');
    expect(jsonDecode(log[0].body), {'email': 'bo@x.test', 'role_in_org': 'manager'});
    expect(log[1].url.path, '/api/v1/corporate/employees/12');
    expect(jsonDecode(log[1].body), {'status': 'inactive'});
    expect(() => repo.setMemberStatus('4', '12', 'deleted'), throwsArgumentError);
  });

  test('paths: list, create as draft, change status, my paths', () async {
    final (repo, log) = harness((r) async {
      if (r.url.path == '/api/v1/me/learning-paths') {
        return json([
          {'id': 2, 'organization_id': 4, 'name': 'Onboarding', 'goal': 'Start', 'courses': [{'id': 9, 'title': 'Go'}]},
        ]);
      }
      if (r.method == 'GET') {
        return json([
          {'id': 1, 'name': 'Draft', 'goal': '', 'status': 'draft', 'courses': []},
        ]);
      }
      return json({'id': 3}, 201);
    });
    final paths = await repo.paths('4');
    expect(paths.single.status, 'draft');
    expect(paths.single.orgId, '4');
    await repo.createPath('4', title: ' New ', description: ' Goal ', courseIds: ['9']);
    expect(jsonDecode(log.last.body),
        {'name': 'New', 'goal': 'Goal', 'course_ids': [9], 'status': 'draft'});
    await repo.setPathStatus('3', 'active');
    expect(log.last.url.path, '/api/v1/corporate/learning-paths/3');
    expect(() => repo.setPathStatus('3', 'published'), throwsArgumentError);
    final mine = await repo.myPaths();
    expect(mine.single.status, 'active');
    expect(mine.single.courseIds, ['9']);
    expect(mine.single.orgId, '4');
  });

  test('updatePath sends name, goal and the course list when given', () async {
    final (repo, log) = harness((r) async => json({'name': 'x'}));
    await repo.updatePath('4', title: ' Onboarding v2 ', description: 'Ship', courseIds: ['5', '6']);
    await repo.updatePath('4', title: 'Only text', description: '');
    expect(log.map((r) => '${r.method} ${r.url.path}').toSet(), {'PUT /api/v1/corporate/learning-paths/4'});
    expect(jsonDecode(log[0].body), {'name': 'Onboarding v2', 'goal': 'Ship', 'course_ids': [5, 6]});
    expect(jsonDecode(log[1].body), {'name': 'Only text', 'goal': ''});
  });
}
