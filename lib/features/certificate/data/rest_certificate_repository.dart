// lib/features/certificate/data/rest_certificate_repository.dart
import 'dart:convert';

import '../../../core/network/api_client.dart';
import '../../../core/network/api_exception.dart';
import '../domain/certificate_model.dart';
import 'certificate_repository.dart';

/// Certificates from the Go API. The API issues a certificate itself when an
/// enrollment is completed, so "claiming" only checks that it exists.
class RestCertificateRepository implements CertificateRepository {
  RestCertificateRepository(this._api);

  final ApiClient _api;

  @override
  Future<List<CertificateModel>> getMyCertificates() async {
    final res = await _api.get('/api/v1/certificates');
    final body = jsonDecode(res.body);
    if (body is! List) return const [];
    return body
        .whereType<Map<String, dynamic>>()
        .map((c) => CertificateModel(
              id: '${c['id']}',
              courseId: '${c['course_id'] ?? ''}',
              courseTitle: '${c['course_name'] ?? ''}',
              learnerName: '',
              issuedAt: _date(c['issued_at']),
              verificationCode: '${c['certificate_code'] ?? ''}',
            ))
        .toList();
  }

  @override
  Future<CertificateModel?> verifyByCode(String code) async {
    final trimmed = code.trim().toUpperCase();
    if (trimmed.isEmpty ||
        trimmed.length > 40 ||
        !RegExp(r'^[A-Z0-9-]+$').hasMatch(trimmed)) {
      return null;
    }
    try {
      final res = await _api.get('/api/v1/certificate-verifications/$trimmed',
          authenticated: false);
      final c = jsonDecode(res.body) as Map<String, dynamic>;
      return CertificateModel(
        id: '${c['certificate_code']}',
        courseId: '${c['course_id'] ?? ''}',
        courseTitle: '${c['course_name'] ?? ''}',
        learnerName: '${c['learner_name'] ?? ''}',
        issuedAt: _date(c['issued_at']),
        verificationCode: '${c['certificate_code']}',
      );
    } on ApiException catch (e) {
      if (e.statusCode == 404) return null;
      rethrow;
    }
  }

  @override
  Future<bool> claimCertificate(String courseId) async {
    final mine = await getMyCertificates();
    return mine.any((c) => c.courseId == courseId);
  }

  static DateTime _date(Object? v) =>
      DateTime.tryParse('$v')?.toLocal() ?? DateTime.fromMillisecondsSinceEpoch(0);
}
