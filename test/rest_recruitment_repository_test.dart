import 'dart:convert';

import 'package:ab_learning/core/network/api_client.dart';
import 'package:ab_learning/features/workspace/data/rest_recruitment_repository.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:http/http.dart' as http;
import 'package:http/testing.dart';

import 'support/fake_token_storage.dart';

void main() {
  test('jobs keep their description and updateJob edits the details', () async {
    final log = <http.Request>[];
    final repo = RestRecruitmentRepository(ApiClient(
      baseUrl: 'https://api.example.test',
      tokenStorage: FakeTokenStorage()..access = 'tok',
      client: MockClient((r) async {
        log.add(r);
        return http.Response(
            jsonEncode(r.method == 'GET'
                ? [
                    {'id': 3, 'title': 'Go Dev', 'location': 'BKK', 'description': 'APIs', 'status': 'open'},
                  ]
                : {'title': 'x'}),
            200,
            headers: {'content-type': 'application/json'});
      }),
    ));
    final job = (await repo.myJobs()).single;
    expect((job.title, job.description, job.isOpen), ('Go Dev', 'APIs', true));
    await repo.updateJob('3', title: ' Senior Go Dev ', location: 'Chiang Mai', description: ' Build ');
    expect(log.last.method, 'PUT');
    expect(log.last.url.path, '/api/v1/employer/jobs/3');
    expect(jsonDecode(log.last.body), {'title': 'Senior Go Dev', 'location': 'Chiang Mai', 'description': 'Build'});
  });
}
