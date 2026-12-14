import 'dart:convert';

import 'package:ab_learning/core/network/api_client.dart';
import 'package:ab_learning/core/network/api_exception.dart';
import 'package:ab_learning/features/revenue/data/rest_payout_repository.dart';
import 'package:ab_learning/features/revenue/domain/payout_model.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:http/http.dart' as http;
import 'package:http/testing.dart';

import 'support/fake_token_storage.dart';

http.Response json(Object body, [int status = 200]) => http.Response(
      jsonEncode(body),
      status,
      headers: {'content-type': 'application/json; charset=utf-8'},
    );

(RestPayoutRepository, List<http.Request>) harness(
    Future<http.Response> Function(http.Request) handler) {
  final log = <http.Request>[];
  return (
    RestPayoutRepository(ApiClient(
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
  test('sales this month comes from the instructor dashboard', () async {
    final (repo, log) = harness((r) async =>
        json({'revenue_total': 4200, 'revenue_month': 790}));
    expect(await repo.salesThisMonth(), 790);
    expect(log.single.url.path, '/api/v1/instructor/dashboard');
  });

  test('summary maps server-computed amounts', () async {
    final (repo, log) = harness((r) async => json({
          'gross': 5000,
          'fee_percent': 20,
          'earned': 4000,
          'reserved': 1000,
          'paid_out': 1000,
          'balance': 2000,
          'min_payout': 500,
        }));
    final s = await repo.getSummary();
    expect(log.single.url.path, '/api/v1/instructor/revenue/summary');
    expect([s.gross, s.earned, s.reserved, s.balance, s.minPayout],
        [5000, 4000, 1000, 2000, 500]);
  });

  test('payout request posts the amount and surfaces validation errors',
      () async {
    final (repo, log) = harness((r) async =>
        json({'error': 'the minimum payout is 500.00'}, 422));
    await expectLater(repo.requestPayout(100),
        throwsA(isA<ApiException>().having((e) => e.statusCode, 's', 422)));
    expect(log.single.url.path, '/api/v1/instructor/payouts');
    expect(jsonDecode(log.single.body), {'amount': 100});
    expect(() => repo.requestPayout(0), throwsArgumentError);
  });

  test('payout history and sales are mapped', () async {
    final (repo, _) = harness((r) async {
      if (r.url.path == '/api/v1/instructor/revenue') {
        return json({
          'payouts': [
            {'id': 9, 'period_end': '2026-11-30', 'net_amount': 1500, 'status': 'pending'},
            {'id': 8, 'period_end': '2026-10-31', 'net_amount': 900, 'status': 'paid'},
          ],
        });
      }
      return json([
        {
          'order_item_id': 1,
          'date': '2026-11-29T10:00:00Z',
          'course_id': 3,
          'course_title': 'Go',
          'buyer_name': 'Ada L.',
          'amount': 700,
          'status': 'refunded',
        },
      ]);
    });
    final payouts = await repo.getPayoutHistory();
    expect(payouts.map((p) => p.status), [PayoutStatus.pending, PayoutStatus.paid]);
    expect(payouts.first.amount, 1500);
    final sales = await repo.getSalesRecords();
    expect(sales.single.buyerName, 'Ada L.');
    expect(sales.single.status, OrderStatusLite.refunded);
  });
}
