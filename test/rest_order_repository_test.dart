import 'dart:convert';

import 'package:ab_learning/core/network/api_client.dart';
import 'package:ab_learning/core/network/api_exception.dart';
import 'package:ab_learning/features/payment/data/rest_order_repository.dart';
import 'package:ab_learning/features/payment/domain/order_model.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:http/http.dart' as http;
import 'package:http/testing.dart';

import 'support/fake_token_storage.dart';

http.Response json(Object body, [int status = 200]) => http.Response(
      jsonEncode(body),
      status,
      headers: {'content-type': 'application/json; charset=utf-8'},
    );

(RestOrderRepository, List<http.Request>) harness(
    Future<http.Response> Function(http.Request) handler) {
  final log = <http.Request>[];
  final api = ApiClient(
    baseUrl: 'https://api.example.test',
    tokenStorage: FakeTokenStorage()..access = 'tok',
    client: MockClient((r) async {
      log.add(r);
      return handler(r);
    }),
  );
  return (RestOrderRepository(api), log);
}

void main() {
  const template = 'https://app.example.test/#/orders/{order_id}';

  test('checkout posts the course, return url template and an idempotency key',
      () async {
    final (repo, log) = harness((r) async => json({
          'order_id': 50,
          'status': 'pending',
          'amount': 700,
          'checkout_url': 'https://checkout.stripe.com/c/pay/cs_test_1',
        }, 201));

    final start = await repo.startCourseCheckout(
        courseId: '10', expectedAmount: 700, returnUrlTemplate: template);

    expect(start.orderId, '50');
    expect(start.checkoutUrl, 'https://checkout.stripe.com/c/pay/cs_test_1');
    final r = log.single;
    expect(r.url.path, '/api/v1/checkout');
    expect(r.headers['Authorization'], 'Bearer tok');
    expect(r.headers['Idempotency-Key'], matches(RegExp(r'^app-[0-9a-f]{32}$')));
    expect(jsonDecode(r.body), {
      'course_ids': [10],
      'method': 'card',
      'return_url': template,
    });
  });

  test('each checkout attempt uses a new idempotency key', () async {
    final (repo, log) = harness((r) async => json({'order_id': 1}, 201));
    await repo.startCourseCheckout(
        courseId: '10', expectedAmount: 1, returnUrlTemplate: template);
    await repo.startCourseCheckout(
        courseId: '10', expectedAmount: 1, returnUrlTemplate: template);
    expect(log[0].headers['Idempotency-Key'],
        isNot(log[1].headers['Idempotency-Key']));
  });

  test('sandbox provider has no payment page', () async {
    final (repo, _) = harness((r) async => json({'order_id': 7}, 201));
    final start = await repo.startCourseCheckout(
        courseId: '10', expectedAmount: 1, returnUrlTemplate: template);
    expect(start.checkoutUrl, isNull);
    expect(start.orderId, '7');
  });

  test('a non-https checkout url is never opened', () async {
    final (repo, _) = harness((r) async =>
        json({'order_id': 7, 'checkout_url': 'javascript:alert(1)'}, 201));
    final start = await repo.startCourseCheckout(
        courseId: '10', expectedAmount: 1, returnUrlTemplate: template);
    expect(start.checkoutUrl, isNull);
  });

  test('already enrolled surfaces 409', () async {
    final (repo, _) = harness((r) async =>
        json({'error': 'you are already enrolled'}, 409));
    await expectLater(
      repo.startCourseCheckout(
          courseId: '10', expectedAmount: 1, returnUrlTemplate: template),
      throwsA(isA<ApiException>().having((e) => e.statusCode, 'status', 409)),
    );
  });

  test('order status maps the API order', () async {
    final (repo, log) = harness((r) async => json({
          'id': 50,
          'order_code': 'ORD-1',
          'status': 'paid',
          'grand_total': 700,
          'created_at': '2026-11-29T10:00:00Z',
          'items': [
            {'course_id': 10, 'title': 'Go for beginners', 'price': 700},
          ],
          'payment': {'method': 'card', 'status': 'success'},
        }));

    final order = await repo.getOrderById('50');

    expect(log.single.url.path, '/api/v1/orders/50');
    expect(order.status, OrderStatus.paid);
    expect(order.courseId, '10');
    expect(order.courseTitle, 'Go for beginners');
    expect(order.amount, 700);
    expect(order.createdAt.toUtc(), DateTime.utc(2026, 11, 29, 10));
  });

  test('unknown statuses read as pending and refunded is kept', () async {
    for (final entry in {
      'pending': OrderStatus.pending,
      'refunded': OrderStatus.refunded,
      'failed': OrderStatus.failed,
      'something_new': OrderStatus.pending,
    }.entries) {
      final (repo, _) = harness((r) async =>
          json({'id': 1, 'status': entry.key, 'grand_total': 1, 'items': []}));
      expect((await repo.getOrderById('1')).status, entry.value,
          reason: entry.key);
    }
  });

  test('client-side confirmation and non-numeric ids are refused', () async {
    final (repo, log) = harness((r) async => json({}));
    expect(() => repo.confirmMockPayment('1'), throwsUnsupportedError);
    expect(() => repo.getOrderById('abc'), throwsArgumentError);
    expect(
        () => repo.startCourseCheckout(
            courseId: 'x', expectedAmount: 1, returnUrlTemplate: template),
        throwsArgumentError);
    expect(log, isEmpty);
  });
}
