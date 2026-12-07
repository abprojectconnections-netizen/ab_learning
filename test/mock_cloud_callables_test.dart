import 'package:ab_learning/core/functions/mock_cloud_callables.dart';
import 'package:ab_learning/core/widgets/mock_mode_banner.dart';
import 'package:cloud_firestore/cloud_firestore.dart';
import 'package:cloud_functions/cloud_functions.dart';
import 'package:firebase_auth/firebase_auth.dart';
import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';

/// Never touched by the cases below (they need no Firestore or Auth).
class _NoFirestore implements FirebaseFirestore {
  @override
  dynamic noSuchMethod(Invocation invocation) =>
      throw StateError('Firestore must not be used here');
}

class _NoAuth implements FirebaseAuth {
  @override
  dynamic noSuchMethod(Invocation invocation) =>
      throw StateError('Auth must not be used here');
}

MockCloudCallables mock() => MockCloudCallables(
    firestore: _NoFirestore(), auth: _NoAuth(), state: MockFunctionsState());

Matcher throwsFunctionsError(String code) => throwsA(
    isA<FirebaseFunctionsException>().having((e) => e.code, 'code', code));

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
        summarizeRevenue(
                sales: [(status: 'paid', amount: 333.33)], payouts: const [])
            .earned,
        233.33,
      );
    });
  });

  group('simulateQuizScore', () {
    test('scores answered questions against the pass threshold', () {
      final all = simulateQuizScore(
          questionIds: ['q1', 'q2'], answers: {'q1': 0, 'q2': 3});
      expect(all.scorePercent, 100);
      expect(all.passed, isTrue);

      final half = simulateQuizScore(
          questionIds: ['q1', 'q2'], answers: {'q1': 0, 'q9': 1});
      expect(half.scorePercent, 50);
      expect(half.passed, isFalse);

      final third = simulateQuizScore(
          questionIds: ['a', 'b', 'c'],
          answers: {'a': 1},
          passThresholdPercent: 30);
      expect(third.scorePercent, 33);
      expect(third.passed, isTrue);
    });

    test('a quiz without questions is rejected like the server does', () {
      expect(() => simulateQuizScore(questionIds: const [], answers: const {}),
          throwsFunctionsError('failed-precondition'));
    });
  });

  test('simulatedTeamCounts is stable and consistent', () {
    final a = simulatedTeamCounts('uid-123');
    expect(simulatedTeamCounts('uid-123'), a);
    expect(a.enrolled, inInclusiveRange(1, 6));
    expect(a.completed, inInclusiveRange(0, a.enrolled));
  });

  group('MockCloudCallables (no server writes)', () {
    test('certificates are never issued in simulation', () async {
      expect(await mock().call('claimCertificate', {'courseId': 'c1'}),
          {'issued': false, 'reason': 'simulated'});
    });

    test('checkout goes straight to the order status page', () async {
      final r = await mock().call('createCheckoutSession',
          {'transactionId': 't1', 'returnUrl': 'https://app/#/orders/t1'});
      expect(r['url'], 'https://app/#/orders/t1');
    });

    test('lessons play a sample video', () async {
      final r = await mock()
          .call('getVideoAccessUrl', {'courseId': 'c', 'lessonId': 'l'});
      expect(r['url'], kMockLessonVideoUrl);
    });

    test('admin actions succeed without changing anything', () async {
      final m = mock();
      for (final name in [
        'setUserRole',
        'adminSetUserStatus',
        'approveInstructorApplication',
        'confirmMockPayment',
      ]) {
        expect((await m.call(name, {'uid': 'u'}))['simulated'], isTrue,
            reason: name);
      }
    });

    test('marking a payout paid validates like the server, records nothing',
        () async {
      final m = mock();
      expect(
          await m.call('markPayoutPaid', {'payoutId': 'p1', 'reference': ' TX-123 '}),
          {'status': 'paid', 'simulated': true});
      expect(() => m.call('markPayoutPaid', {'payoutId': 'p1', 'reference': 'x'}),
          throwsFunctionsError('invalid-argument'));
      expect(() => m.call('markPayoutPaid', {'reference': 'TX-123'}),
          throwsFunctionsError('invalid-argument'));
    });

    test('a saved quiz draft is returned for editing', () async {
      final m = mock();
      final saved = await m.call('saveQuiz', {
        'courseId': 'c1',
        'title': 'Draft',
        'passThresholdPercent': 80,
        'questions': [
          {'text': 'Q', 'options': ['a', 'b'], 'correctIndex': 1}
        ],
      });
      final loaded = await m.call('getQuizForEditing', {'courseId': 'c1'});
      final quiz = loaded['quiz']! as Map;
      expect(quiz['id'], saved['quizId']);
      expect(quiz['title'], 'Draft');
      expect((quiz['questions'] as List).single['correctIndex'], 1);
    });

    test('account deletion is blocked, never performed', () {
      expect(() => mock().call('deleteMyAccount', {'confirm': 'DELETE'}),
          throwsFunctionsError('failed-precondition'));
    });

    test('invalid input and unknown functions fail clearly', () {
      expect(() => mock().call('addOrgMember', {'email': 'nope'}),
          throwsFunctionsError('invalid-argument'));
      expect(() => mock().call('doesNotExist'),
          throwsFunctionsError('unimplemented'));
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
