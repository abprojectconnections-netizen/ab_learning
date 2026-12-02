import 'dart:convert';

import 'package:ab_learning/core/network/api_client.dart';
import 'package:ab_learning/features/jobs/data/rest_job_board_repository.dart';
import 'package:ab_learning/features/workspace/data/rest_recruitment_repository.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:http/http.dart' as http;
import 'package:http/testing.dart';

import 'support/fake_token_storage.dart';

http.Response json(Object body, [int status = 200]) => http.Response(
      jsonEncode(body),
      status,
      headers: {'content-type': 'application/json; charset=utf-8'},
    );

(ApiClient, List<http.Request>) client(
    Future<http.Response> Function(http.Request) handler) {
  final log = <http.Request>[];
  return (
    ApiClient(
      baseUrl: 'https://api.example.test',
      tokenStorage: FakeTokenStorage()..access = 'tok',
      client: MockClient((r) async {
        log.add(r);
        return handler(r);
      }),
    ),
    log
  );
}

void main() {
  group('RestJobBoardRepository', () {
    test('open jobs are public and show the company', () async {
      final (api, log) = client((r) async => json([
            {'id': 4, 'title': 'Go developer', 'location': 'Bangkok', 'company_name': 'Acme'},
            {'id': 5, 'title': 'Remote QA', 'location': '', 'company_name': 'Beta'},
          ]));
      final jobs = await RestJobBoardRepository(api).openJobs();
      expect(log.single.url.path, '/api/v1/jobs');
      expect(log.single.headers.containsKey('Authorization'), isFalse);
      expect(jobs.map((j) => j.location), ['Acme · Bangkok', 'Beta']);
    });

    test('applied ids and applying', () async {
      final (api, log) = client((r) async => r.method == 'GET'
          ? json({'job_ids': [4, 7]})
          : json({'application_id': 1}, 201));
      final repo = RestJobBoardRepository(api);
      expect(await repo.appliedJobIds(), {'4', '7'});
      await repo.apply('5');
      expect(log.last.url.path, '/api/v1/jobs/5/apply');
      expect(log.last.headers['Authorization'], 'Bearer tok');
    });

    test('a closed job reads as no longer open', () async {
      final (api, _) = client((r) async => json({'error': 'closed'}, 404));
      await expectLater(RestJobBoardRepository(api).apply('5'), throwsStateError);
    });
  });

  group('RestRecruitmentRepository', () {
    test('maps API application statuses to the pipeline', () async {
      final (api, _) = client((r) async => json([
            for (final s in ['submitted', 'reviewed', 'shortlisted', 'hired', 'rejected', 'weird'])
              {'id': 1, 'job_id': 4, 'name': 'Ada', 'status': s},
          ]));
      final apps = await RestRecruitmentRepository(api).applications();
      expect(apps.map((a) => a.status),
          ['new', 'screened', 'interview', 'offer', 'rejected', 'new']);
      expect(apps.first.jobId, '4');
    });

    test('pipeline moves are sent as API statuses', () async {
      final (api, log) = client((r) async => json({}));
      final repo = RestRecruitmentRepository(api);
      await repo.setApplicationStatus('9', 'interview');
      expect(log.single.method, 'PUT');
      expect(log.single.url.path, '/api/v1/employer/applications/9');
      expect(jsonDecode(log.single.body), {'status': 'shortlisted'});
      expect(() => repo.setApplicationStatus('9', 'new'), throwsArgumentError);
      expect(() => repo.setApplicationStatus('9', 'deleted'), throwsArgumentError);
    });

    test('jobs: list, create and close', () async {
      final (api, log) = client((r) async => r.method == 'GET'
          ? json([
              {'id': 4, 'title': 'Go dev', 'location': 'BKK', 'status': 'closed'},
            ])
          : json({'id': 4}, 201));
      final repo = RestRecruitmentRepository(api);
      expect((await repo.myJobs()).single.isOpen, isFalse);
      await repo.createJob(title: ' Go dev ', location: ' BKK ');
      expect(jsonDecode(log.last.body), {'title': 'Go dev', 'location': 'BKK'});
      await repo.setJobStatus('4', 'closed');
      expect(log.last.url.path, '/api/v1/employer/jobs/4');
      expect(() => repo.setJobStatus('4', 'archived'), throwsArgumentError);
    });
  });
}
