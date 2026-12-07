// lib/features/payment/data/order_repository.dart
import '../domain/order_model.dart';

abstract class OrderRepository {
  Future<String> createOrder(String courseId, double amount); // TODO: Production เรียก Cloud Function createOrder()
  Future<OrderModel> getOrderById(String orderId);
  Future<void> confirmMockPayment(String orderId); // DEV project only

  /// Creates a Stripe Checkout Session server-side and returns its hosted URL.
  /// Enrollment is activated by the verified Stripe webhook, never the client.
  Future<String> startCheckout(String orderId, String returnUrl);

  /// Creates the order for one course and starts payment in one step.
  /// [returnUrlTemplate] is where the hosted payment page sends the user
  /// back; "{order_id}" in it is replaced with the new order id. With
  /// [mockPayment] (DEV Firebase only) the order is confirmed immediately.
  Future<CheckoutStart> startCourseCheckout({
    required String courseId,
    required double expectedAmount,
    required String returnUrlTemplate,
    bool mockPayment = false,
  });

  /// LOCAL/TEST with the Go API only: finishes a pending sandbox payment as
  /// the payment provider would (success or failure), through the same path
  /// as its signed webhook.
  Future<void> simulateSandboxPayment(String orderId, {required bool succeed}) =>
      throw UnsupportedError('Sandbox payments need the Go API backend.');
}

/// Result of [OrderRepository.startCourseCheckout]. When [checkoutUrl] is null
/// there is no payment page to open; show the order status instead.
class CheckoutStart {
  const CheckoutStart({required this.orderId, this.checkoutUrl});
  final String orderId;
  final String? checkoutUrl;
}
