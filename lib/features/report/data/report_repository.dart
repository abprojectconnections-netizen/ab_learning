// lib/features/report/data/report_repository.dart
import 'dart:convert';

import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../../core/network/api_client.dart';
import '../../../core/network/api_providers.dart';

/// What can be reported. The values are the API's target types.
enum ReportTarget {
  course('course', 'คอร์ส'),
  question('post', 'คำถาม'),
  answer('comment', 'คำตอบ');

  const ReportTarget(this.api, this.label);
  final String api;
  final String label;
}

/// Files content reports with the Go API. Only the API backend has reports;
/// the Firebase demo build hides every report button.
class ReportRepository {
  ReportRepository(this._api);
  final ApiClient _api;

  /// Returns false when the caller had already reported this and the report
  /// is still open.
  Future<bool> report(ReportTarget target, String id, String reason) async {
    final targetId = int.tryParse(id);
    if (targetId == null) throw ArgumentError.value(id, 'id', 'not a numeric id');
    final res = await _api.post('/api/v1/reports',
        body: {'target_type': target.api, 'target_id': targetId, 'reason': reason});
    final body = jsonDecode(res.body);
    return body is Map<String, dynamic> ? body['created'] != false : true;
  }
}

final reportRepositoryProvider = Provider<ReportRepository>((ref) => ReportRepository(ref.watch(apiClientProvider)));
