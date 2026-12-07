// lib/core/functions/mock_cloud_callables.dart
//
// Cloud Functions replacement for TEST deployments without Functions
// (Firebase Spark plan), enabled by --dart-define=MOCK_CLOUD_FUNCTIONS=true
// (scripts/deploy-test.ps1 -MockFunctions). Never used in production builds.
//
// * Reads use the Firestore data the signed-in user may read anyway, with the
//   same formulas as functions/index.js, so the numbers match the real thing.
// * Server-only writes (payouts, payments, grading, certificates, roles,
//   account deletion, ...) are SIMULATED in memory: nothing is written, and
//   the simulated state is lost on reload. The app shell shows a banner.
import 'dart:convert';

import 'package:cloud_firestore/cloud_firestore.dart';
import 'package:cloud_functions/cloud_functions.dart';
import 'package:firebase_auth/firebase_auth.dart';

import '../../features/revenue/domain/payout_model.dart';
import 'cloud_callables.dart';

/// Mirrors platform_config/revenue in the demo seed (that document is
/// server-only, so the client cannot read it).
const double kMockInstructorShare = 0.7;
const double kMockMinPayout = 1000;

/// A public sample video used for every lesson in simulation mode.
const String kMockLessonVideoUrl =
    'https://storage.googleapis.com/gtv-videos-bucket/sample/BigBuckBunny.mp4';

/// One sale or payout as the revenue summary needs it.
typedef RevenueEntry = ({String status, double amount});

/// Same rules as `summarize` in functions/index.js.
RevenueSummary summarizeRevenue({
  required Iterable<RevenueEntry> sales,
  required Iterable<RevenueEntry> payouts,
  double share = kMockInstructorShare,
  double minPayout = kMockMinPayout,
}) {
  double round2(double v) => (v * 100).roundToDouble() / 100;
  final gross = sales
      .where((s) => s.status == 'paid')
      .fold<double>(0, (sum, s) => sum + s.amount);
  final earned = round2(gross * share);
  final reserved = payouts
      .where((p) => p.status != 'rejected')
      .fold<double>(0, (sum, p) => sum + p.amount);
  final balance = earned - reserved;
  return RevenueSummary(
    gross: gross,
    earned: earned,
    reserved: reserved,
    balance: balance > 0 ? round2(balance) : 0,
    minPayout: minPayout,
  );
}

/// Simulated grading: the answer keys (quiz_answers) are server-only, so every
/// answered question counts as correct. Mirrors the server's rounding and
/// pass threshold.
({int scorePercent, bool passed}) simulateQuizScore({
  required List<String> questionIds,
  required Map<String, Object?> answers,
  int passThresholdPercent = 70,
}) {
  if (questionIds.isEmpty) {
    throw FirebaseFunctionsException(
        code: 'failed-precondition', message: 'Quiz has no questions.');
  }
  final answered = questionIds.where((id) => answers[id] is int).length;
  final score = (answered * 100 / questionIds.length).round();
  return (scorePercent: score, passed: score >= passThresholdPercent);
}

/// Stable pseudo counts for team progress (other members' enrollments are
/// not readable from the client).
({int enrolled, int completed}) simulatedTeamCounts(String uid) {
  final h = utf8.encode(uid).fold<int>(7, (a, b) => (a * 31 + b) & 0x7fffffff);
  final enrolled = 1 + h % 6;
  return (enrolled: enrolled, completed: (h ~/ 7) % (enrolled + 1));
}

/// In-memory state of simulated actions for this browser session.
class MockFunctionsState {
  final List<double> payouts = [];
  final Map<String, Map<String, Object?>> quizDrafts = {};
  int _seq = 0;
  String nextId(String prefix) => 'simulated-$prefix-${++_seq}';
}

class MockCloudCallables implements CloudCallables {
  MockCloudCallables({
    required FirebaseFirestore firestore,
    required FirebaseAuth auth,
    MockFunctionsState? state,
  })  : _db = firestore,
        _auth = auth,
        _state = state ?? _sessionState;

  static final MockFunctionsState _sessionState = MockFunctionsState();

  final FirebaseFirestore _db;
  final FirebaseAuth _auth;
  final MockFunctionsState _state;

  String get _uid {
    final uid = _auth.currentUser?.uid;
    if (uid == null) {
      throw FirebaseFunctionsException(
          code: 'unauthenticated', message: 'Sign in required.');
    }
    return uid;
  }

  Map<String, Object?> _args(Object? data) =>
      data is Map ? Map<String, Object?>.from(data) : const {};

  @override
  Future<Map<Object?, Object?>> call(String name, [Object? data]) async {
    final args = _args(data);
    switch (name) {
      // ---- Revenue ------------------------------------------------------
      case 'getRevenueSummary':
        final s = await _revenueSummary();
        return {
          'gross': s.gross,
          'earned': s.earned,
          'reserved': s.reserved,
          'balance': s.balance,
          'minPayout': s.minPayout,
        };
      case 'requestPayout':
        final amount = (args['amount'] as num?)?.toDouble() ?? 0;
        if (!(amount > 0)) {
          throw FirebaseFunctionsException(
              code: 'invalid-argument', message: 'A positive amount is required.');
        }
        if (amount < kMockMinPayout) {
          throw FirebaseFunctionsException(
              code: 'failed-precondition', message: 'Minimum payout is $kMockMinPayout.');
        }
        if (amount > (await _revenueSummary()).balance) {
          throw FirebaseFunctionsException(
              code: 'failed-precondition', message: 'Amount exceeds available balance.');
        }
        _state.payouts.add(amount);
        return {'payoutId': _state.nextId('payout')};

      // ---- Quiz & certificates ------------------------------------------
      case 'submitQuiz':
        final quizId = args['quizId'] as String? ?? '';
        final quiz = await _db.collection('quizzes').doc(quizId).get();
        if (!quiz.exists) {
          throw FirebaseFunctionsException(code: 'not-found', message: 'Quiz was not found.');
        }
        final q = quiz.data()!;
        final ids = (q['questions'] as List? ?? const [])
            .whereType<Map>()
            .map((m) => m['id']?.toString() ?? '')
            .where((id) => id.isNotEmpty)
            .toList();
        final answers = _args(args['answers']);
        final result = simulateQuizScore(
          questionIds: ids,
          answers: answers,
          passThresholdPercent: (q['passThresholdPercent'] as num?)?.toInt() ?? 70,
        );
        return {
          'scorePercent': result.scorePercent,
          'passed': result.passed,
          'certificateIssued': false,
          'simulated': true,
        };
      case 'claimCertificate':
        // Certificates are server-issued; nothing is issued in simulation.
        return {'issued': false, 'reason': 'simulated'};
      case 'getQuizForEditing':
        final courseId = args['courseId'] as String? ?? '';
        final draft = _state.quizDrafts[courseId];
        if (draft != null) return {'quiz': draft};
        final found = await _db
            .collection('quizzes')
            .where('courseId', isEqualTo: courseId)
            .limit(1)
            .get();
        if (found.docs.isEmpty) return {'quiz': null};
        final d = found.docs.first.data();
        return {
          'quiz': {
            'id': found.docs.first.id,
            'lectureId': d['lectureId'],
            'title': d['title'],
            'passThresholdPercent': d['passThresholdPercent'] ?? 70,
            // The correct answers are server-only; they default to the first option.
            'questions': [
              for (final m in (d['questions'] as List? ?? const []).whereType<Map>())
                {'text': m['text'], 'options': m['options'] ?? const [], 'correctIndex': 0},
            ],
          },
        };
      case 'saveQuiz':
        final draftCourseId = args['courseId'] as String? ?? '';
        final id = args['quizId'] as String? ?? _state.nextId('quiz');
        _state.quizDrafts[draftCourseId] = {...args, 'id': id};
        return {'quizId': id};

      // ---- Payments & video ----------------------------------------------
      case 'createCheckoutSession':
        // Skip the hosted payment page: go straight to the order status page.
        final returnUrl = args['returnUrl'] as String? ?? '';
        return {'url': returnUrl};
      case 'confirmMockPayment':
        return {'simulated': true};
      case 'getVideoAccessUrl':
        return {'url': kMockLessonVideoUrl, 'simulated': true};

      // ---- Organization --------------------------------------------------
      case 'getOrgTeamProgress':
        final mine = await _db
            .collection('org_members')
            .where('uid', isEqualTo: _uid)
            .limit(1)
            .get();
        if (mine.docs.isEmpty) return {'members': const []};
        final orgId = mine.docs.first.data()['orgId'];
        final members =
            await _db.collection('org_members').where('orgId', isEqualTo: orgId).get();
        return {
          'members': [
            for (final doc in members.docs)
              () {
                final m = doc.data();
                final counts = simulatedTeamCounts(m['uid']?.toString() ?? doc.id);
                return {
                  'uid': m['uid'],
                  'displayName': m['displayName'],
                  'email': m['email'],
                  'memberStatus': m['status'] ?? 'active',
                  'enrolledCourses': counts.enrolled,
                  'completedCourses': counts.completed,
                };
              }(),
          ],
        };
      case 'addOrgMember':
        final email = (args['email'] as String? ?? '').trim();
        if (!email.contains('@')) {
          throw FirebaseFunctionsException(
              code: 'invalid-argument', message: 'A valid email is required.');
        }
        return {'memberId': _state.nextId('member')};

      // ---- Administration -------------------------------------------------
      case 'markPayoutPaid':
        // Same validation as functions/index.js; nothing is recorded.
        final reference = (args['reference'] as String? ?? '').trim();
        if ((args['payoutId'] as String? ?? '').isEmpty) {
          throw FirebaseFunctionsException(
              code: 'invalid-argument', message: 'payoutId is required.');
        }
        if (reference.length < 3 || reference.length > 150) {
          throw FirebaseFunctionsException(
              code: 'invalid-argument',
              message: 'A transfer reference (3-150 characters) is required.');
        }
        return {'status': 'paid', 'simulated': true};
      case 'setUserRole':
      case 'adminSetUserStatus':
      case 'approveInstructorApplication':
        return {'simulated': true};
      case 'deleteMyAccount':
        throw FirebaseFunctionsException(
          code: 'failed-precondition',
          message: 'โหมดจำลอง: ปิดการลบบัญชีไว้ จะใช้ได้เมื่อเปิด Cloud Functions',
        );
    }
    throw FirebaseFunctionsException(
        code: 'unimplemented', message: 'No simulation for function "$name".');
  }

  Future<RevenueSummary> _revenueSummary() async {
    final uid = _uid;
    final results = await Future.wait([
      _db.collection('sales').where('instructorId', isEqualTo: uid).get(),
      _db.collection('payouts').where('instructorId', isEqualTo: uid).get(),
    ]);
    RevenueEntry entry(QueryDocumentSnapshot<Map<String, dynamic>> d) => (
          status: d.data()['status'] as String? ?? '',
          amount: (d.data()['amount'] as num?)?.toDouble() ?? 0,
        );
    return summarizeRevenue(
      sales: results[0].docs.map(entry),
      payouts: [
        ...results[1].docs.map(entry),
        for (final amount in _state.payouts) (status: 'pending', amount: amount),
      ],
    );
  }
}
