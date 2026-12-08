import 'dart:convert';

import 'package:ab_learning/core/network/api_client.dart';
import 'package:ab_learning/core/network/api_exception.dart';
import 'package:ab_learning/features/payment/data/rest_order_repository.dart';
import 'package:ab_learning/features/profile/data/instructor_application_repository.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:http/http.dart' as http;
import 'package:http/testing.dart';

import 'support/fake_token_storage.dart';

ApiClient client(List<http.Request> log, Future<http.Response> Function(http.Request) handler) {
  final tokens = FakeTokenStorage()..access = 'access-token';
  return ApiClient(
    baseUrl: 'https://api.example.test',
    tokenStorage: tokens,
    client: MockClient((r) async {
      log.add(r);
      return handler(r);
    }),
  );
}

http.Response json(Object body, [int status = 200]) => http.Response(jsonEncode(body), status,
    headers: {'content-type': 'application/json; charset=utf-8'});

void main() {
  group('sandbox payment (local Go API)', () {
    test('success and failure post to the sandbox endpoint', () async {
      final log = <http.Request>[];
      final repo = RestOrderRepository(client(log, (_) async => json({'outcome': 'processed'})));
      await repo.simulateSandboxPayment('42', succeed: true);
      await repo.simulateSandboxPayment('42', succeed: false);
      expect(log.map((r) => '${r.method} ${r.url.path}').toSet(), {'POST /api/v1/sandbox/orders/42/pay'});
      expect(log.map((r) => jsonDecode(r.body)['result']).toList(), ['success', 'failed']);
      expect(log.first.headers['Authorization'], 'Bearer access-token');
    });

    test('nothing to pay surfaces 404; ids must be numeric', () async {
      final repo = RestOrderRepository(client([], (_) async => json({'error': 'no pending payment'}, 404)));
      await expectLater(repo.simulateSandboxPayment('42', succeed: true),
          throwsA(isA<ApiException>().having((e) => e.statusCode, 'status', 404)));
      expect(() => repo.simulateSandboxPayment('abc', succeed: true), throwsArgumentError);
    });
  });

  group('instructor application (local Go API)', () {
    test('maps the status', () async {
      for (final (status, want) in [
        ('none', InstructorApplicationStatus.none),
        ('pending', InstructorApplicationStatus.pending),
        ('approved', InstructorApplicationStatus.approved),
      ]) {
        final repo = RestInstructorApplicationRepository(client([], (_) async => json({'status': status})));
        expect(await repo.myStatus(), want);
      }
    });

    test('applies with the trimmed experience; short text never reaches the API', () async {
      final log = <http.Request>[];
      final repo = RestInstructorApplicationRepository(client(log, (_) async => json({'status': 'pending'}, 201)));
      await repo.apply(displayName: 'Ann', experience: '  สอน Flutter และ Go มา 5 ปีในบริษัท  ');
      expect(log.single.url.path, '/api/v1/me/instructor-application');
      expect(jsonDecode(log.single.body), {'experience': 'สอน Flutter และ Go มา 5 ปีในบริษัท'});
      expect(() => repo.apply(displayName: 'Ann', experience: 'สั้น'), throwsArgumentError);
      expect(log, hasLength(1));
    });
  });
}
