import 'package:ab_learning/core/widgets/mock_mode_banner.dart';
import 'package:ab_learning/features/revenue/data/mock_functions_payout_repository.dart';
import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';

void main() {
  group('summarizeRevenue (same rules as functions/index.js summarize)', () {
    test('counts only paid sales and the instructor share', () {
      final s = summarizeRevenue(
        sales: [
          (status: 'paid', amount: 1000),
          (status: 'paid', amount: 990),
          (status: 'refunded', amount: 500),
          (status: 'pending', amount: 300),
        ],
        payouts: const [],
      );
      expect(s.gross, 1990);
      expect(s.earned, 1393); // 1990 * 0.7
      expect(s.reserved, 0);
      expect(s.balance, 1393);
      expect(s.minPayout, kMockMinPayout);
    });

    test('reserves every payout except rejected ones', () {
      final s = summarizeRevenue(
        sales: [(status: 'paid', amount: 10000)],
        payouts: [
          (status: 'pending', amount: 1000),
          (status: 'paid', amount: 2000),
          (status: 'approved', amount: 500),
          (status: 'rejected', amount: 9999),
        ],
      );
      expect(s.earned, 7000);
      expect(s.reserved, 3500);
      expect(s.balance, 3500);
    });

    test('balance never goes below zero and rounds to 2 decimals', () {
      expect(
        summarizeRevenue(
          sales: [(status: 'paid', amount: 100)],
          payouts: [(status: 'pending', amount: 1000)],
        ).balance,
        0,
      );
      expect(
        summarizeRevenue(sales: [(status: 'paid', amount: 333.33)], payouts: const [])
            .earned,
        233.33,
      );
    });
  });

  testWidgets('MockModeBanner shows only in simulation mode', (tester) async {
    await tester.pumpWidget(const MaterialApp(
        home: Scaffold(body: MockModeBanner(enabled: true))));
    expect(find.textContaining('โหมดจำลอง'), findsOneWidget);

    await tester.pumpWidget(const MaterialApp(
        home: Scaffold(body: MockModeBanner(enabled: false))));
    expect(find.textContaining('โหมดจำลอง'), findsNothing);
  });
}
