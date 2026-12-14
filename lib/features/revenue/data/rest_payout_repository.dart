// lib/features/revenue/data/rest_payout_repository.dart
import 'dart:convert';

import '../../../core/network/api_client.dart';
import '../domain/payout_model.dart';
import 'payout_repository.dart';

/// Instructor revenue, sales and payout requests from the Go API. All amounts
/// are computed on the server.
class RestPayoutRepository implements PayoutRepository {
  RestPayoutRepository(this._api);

  final ApiClient _api;

  @override
  Future<RevenueSummary> getSummary() async {
    final d = jsonDecode(
            (await _api.get('/api/v1/instructor/revenue/summary')).body)
        as Map<String, dynamic>;
    double n(String k) => (d[k] as num?)?.toDouble() ?? 0;
    return RevenueSummary(
      gross: n('gross'),
      earned: n('earned'),
      reserved: n('reserved'),
      balance: n('balance'),
      minPayout: n('min_payout'),
    );
  }

  @override
  Future<void> requestPayout(double amount) async {
    if (amount <= 0) throw ArgumentError.value(amount, 'amount');
    await _api.post('/api/v1/instructor/payouts', body: {'amount': amount});
  }

  @override
  Future<List<PayoutModel>> getPayoutHistory() async {
    final d = jsonDecode((await _api.get('/api/v1/instructor/revenue')).body)
        as Map<String, dynamic>;
    return (d['payouts'] as List? ?? const [])
        .whereType<Map<String, dynamic>>()
        .map((p) => PayoutModel(
              id: '${p['id']}',
              amount: (p['net_amount'] as num?)?.toDouble() ?? 0,
              status: p['status'] == 'paid'
                  ? PayoutStatus.paid
                  : PayoutStatus.pending,
              requestedAt:
                  DateTime.tryParse('${p['period_end']}') ?? DateTime.now(),
            ))
        .toList();
  }

  @override
  Future<List<SalesRecord>> getSalesRecords() async {
    final body =
        jsonDecode((await _api.get('/api/v1/instructor/sales?limit=200')).body);
    if (body is! List) return const [];
    return body
        .whereType<Map<String, dynamic>>()
        .map((s) => SalesRecord(
              date: DateTime.tryParse('${s['date']}')?.toLocal() ??
                  DateTime.now(),
              courseTitle: '${s['course_title'] ?? ''}',
              buyerName: '${s['buyer_name'] ?? ''}',
              amount: (s['amount'] as num?)?.toDouble() ?? 0,
              status: switch (s['status']) {
                'refunded' => OrderStatusLite.refunded,
                'pending' => OrderStatusLite.pending,
                _ => OrderStatusLite.paid,
              },
            ))
        .toList();
  }

  /// Computed by the API (calendar month in Thailand time).
  @override
  Future<double> salesThisMonth() async {
    final d = jsonDecode(
            (await _api.get('/api/v1/instructor/dashboard')).body)
        as Map<String, dynamic>;
    return (d['revenue_month'] as num?)?.toDouble() ?? 0;
  }
}
