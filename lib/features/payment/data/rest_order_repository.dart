// lib/features/payment/data/rest_order_repository.dart
//
// Orders and checkout against the Go API. Prices are always set by the server;
// payment completes through the provider's signed webhook, never the client.
import 'dart:convert';
import 'dart:math';

import '../../../core/network/api_client.dart';
import '../domain/order_model.dart';
import 'order_repository.dart';

class RestOrderRepository implements OrderRepository {
  RestOrderRepository(this._api, {Random? random})
      : _random = random ?? Random.secure();

  final ApiClient _api;
  final Random _random;

  @override
  Future<CheckoutStart> startCourseCheckout({
    required String courseId,
    required double expectedAmount,
    required String returnUrlTemplate,
    bool mockPayment = false,
  }) async {
    final id = int.tryParse(courseId);
    if (id == null) {
      throw ArgumentError.value(courseId, 'courseId', 'not a numeric id');
    }
    final res = await _api.post(
      '/api/v1/checkout',
      body: {
        'course_ids': [id],
        'method': 'card',
        'return_url': returnUrlTemplate,
      },
      headers: {'Idempotency-Key': _newIdempotencyKey()},
    );
    final json = jsonDecode(res.body) as Map<String, dynamic>;
    final url = json['checkout_url'];
    return CheckoutStart(
      orderId: '${json['order_id']}',
      checkoutUrl: url is String && url.startsWith('https://') ? url : null,
    );
  }

  @override
  Future<OrderModel> getOrderById(String orderId) async {
    final id = int.tryParse(orderId);
    if (id == null) {
      throw ArgumentError.value(orderId, 'orderId', 'not a numeric id');
    }
    final res = await _api.get('/api/v1/orders/$id');
    final o = jsonDecode(res.body) as Map<String, dynamic>;
    final items = (o['items'] as List?)?.whereType<Map<String, dynamic>>().toList() ??
        const <Map<String, dynamic>>[];
    final first = items.isEmpty ? null : items.first;
    return OrderModel(
      id: '${o['id']}',
      courseId: first == null ? '' : '${first['course_id']}',
      courseTitle: items.isEmpty
          ? '${o['order_code'] ?? ''}'
          : items.map((i) => '${i['title'] ?? ''}').join(', '),
      amount: (o['grand_total'] as num?)?.toDouble() ?? 0,
      status: switch ('${o['status']}') {
        'paid' => OrderStatus.paid,
        'failed' => OrderStatus.failed,
        'cancelled' => OrderStatus.cancelled,
        'refunded' => OrderStatus.refunded,
        _ => OrderStatus.pending,
      },
      createdAt:
          DateTime.tryParse('${o['created_at']}')?.toLocal() ?? DateTime.now(),
    );
  }

  // The Go API creates the order and the payment page in one request.
  @override
  Future<String> createOrder(String courseId, double amount) =>
      throw UnsupportedError('Use startCourseCheckout with the REST backend.');

  @override
  Future<String> startCheckout(String orderId, String returnUrl) =>
      throw UnsupportedError('Use startCourseCheckout with the REST backend.');

  /// Payments are confirmed only by the provider's signed webhook.
  @override
  Future<void> confirmMockPayment(String orderId) => throw UnsupportedError(
      'Client-side payment confirmation is not available with the REST backend.');

  @override
  Future<void> simulateSandboxPayment(String orderId, {required bool succeed}) async {
    final id = int.tryParse(orderId);
    if (id == null) {
      throw ArgumentError.value(orderId, 'orderId', 'not a numeric id');
    }
    await _api.post('/api/v1/sandbox/orders/$id/pay',
        body: {'result': succeed ? 'success' : 'failed'});
  }

  String _newIdempotencyKey() {
    final bytes = List<int>.generate(16, (_) => _random.nextInt(256));
    return 'app-${bytes.map((b) => b.toRadixString(16).padLeft(2, '0')).join()}';
  }
}
