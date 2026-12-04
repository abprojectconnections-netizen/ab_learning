// lib/features/revenue/data/mock_functions_payout_repository.dart
//
// Revenue without Cloud Functions, for TEST deployments only
// (--dart-define=MOCK_CLOUD_FUNCTIONS=true). The summary is computed with the
// same formula as functions/index.js `summarize` from the `sales` and
// `payouts` documents the instructor may read. Payout requests are simulated
// in memory: nothing is written, and they disappear on reload.
import 'package:cloud_firestore/cloud_firestore.dart';
import 'package:firebase_auth/firebase_auth.dart';

import '../domain/payout_model.dart';
import 'payout_repository.dart';

/// Mirrors platform_config/revenue in the demo seed. That document is
/// server-only (firestore.rules), so the client cannot read it.
const double kMockInstructorShare = 0.7;
const double kMockMinPayout = 1000;

/// One sale or payout as the summary needs it.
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

class MockFunctionsPayoutRepository implements PayoutRepository {
  MockFunctionsPayoutRepository({
    required FirebaseFirestore firestore,
    required FirebaseAuth auth,
    required PayoutRepository firestoreReads,
  })  : _firestore = firestore,
        _auth = auth,
        _reads = firestoreReads;

  final FirebaseFirestore _firestore;
  final FirebaseAuth _auth;

  /// History and sales lists already read Firestore directly.
  final PayoutRepository _reads;

  /// Simulated requests of this browser session.
  static final List<PayoutModel> _simulated = [];

  String get _uid {
    final uid = _auth.currentUser?.uid;
    if (uid == null) throw StateError('Sign in to view revenue.');
    return uid;
  }

  @override
  Future<RevenueSummary> getSummary() async {
    final uid = _uid;
    final results = await Future.wait([
      _firestore.collection('sales').where('instructorId', isEqualTo: uid).get(),
      _firestore.collection('payouts').where('instructorId', isEqualTo: uid).get(),
    ]);
    RevenueEntry entry(QueryDocumentSnapshot<Map<String, dynamic>> d) => (
          status: d.data()['status'] as String? ?? '',
          amount: (d.data()['amount'] as num?)?.toDouble() ?? 0,
        );
    return summarizeRevenue(
      sales: results[0].docs.map(entry),
      payouts: [
        ...results[1].docs.map(entry),
        for (final p in _simulated) (status: 'pending', amount: p.amount),
      ],
    );
  }

  @override
  Future<void> requestPayout(double amount) async {
    if (!(amount > 0)) throw ArgumentError('A positive amount is required.');
    if (amount < kMockMinPayout) {
      throw StateError('Minimum payout is $kMockMinPayout.');
    }
    final summary = await getSummary();
    if (amount > summary.balance) {
      throw StateError('Amount exceeds available balance.');
    }
    _simulated.insert(
      0,
      PayoutModel(
        id: 'simulated-${DateTime.now().millisecondsSinceEpoch}',
        amount: amount,
        status: PayoutStatus.pending,
        requestedAt: DateTime.now(),
      ),
    );
  }

  @override
  Future<List<PayoutModel>> getPayoutHistory() async =>
      [..._simulated, ...await _reads.getPayoutHistory()];

  @override
  Future<List<SalesRecord>> getSalesRecords() => _reads.getSalesRecords();

  /// For tests.
  static void resetSimulated() => _simulated.clear();
}
