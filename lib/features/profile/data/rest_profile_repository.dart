// lib/features/profile/data/rest_profile_repository.dart
import 'dart:convert';
import 'dart:typed_data';

import '../../../core/network/api_client.dart';
import 'profile_repository.dart';

/// Profile from the Go API. The API stores first and last name separately;
/// the app edits one display name, split at the first space.
class RestProfileRepository implements ProfileRepository {
  RestProfileRepository(this._api, {required this.apiBaseUrl});

  final ApiClient _api;
  final String apiBaseUrl;

  Future<Map<String, dynamic>> _me() async =>
      jsonDecode((await _api.get('/api/v1/me')).body) as Map<String, dynamic>;

  @override
  Future<UserProfile> getMyProfile() async {
    final me = await _me();
    final name = '${me['first_name'] ?? ''} ${me['last_name'] ?? ''}'.trim();
    final avatar = me['avatar_url'];
    final bio = me['bio'];
    return UserProfile(
      uid: '${me['id']}',
      email: '${me['email'] ?? ''}',
      displayName: name,
      photoUrl: avatar is String && avatar.isNotEmpty
          ? Uri.parse(apiBaseUrl).resolve(avatar).toString()
          : null,
      bio: bio is String && bio.isNotEmpty ? bio : null,
    );
  }

  /// [photoUrl] is ignored: avatars are set only by [uploadAvatar], so a
  /// profile can never point at an arbitrary URL.
  @override
  Future<void> updateMyProfile({
    required String displayName,
    String? bio,
    String? photoUrl,
  }) async {
    final name = displayName.trim();
    if (name.isEmpty) throw ArgumentError('Display name is required.');
    final space = name.indexOf(' ');
    final first = space < 0 ? name : name.substring(0, space);
    var last = space < 0 ? '' : name.substring(space + 1).trim();
    if (last.isEmpty) {
      // Keep the stored last name when only one word was entered.
      last = '${(await _me())['last_name'] ?? ''}'.trim();
      if (last.isEmpty) last = first;
    }
    await _api.put('/api/v1/me', body: {
      'first_name': first,
      'last_name': last,
      if (bio != null) 'bio': bio.trim(),
    });
  }

  @override
  Future<String> uploadAvatar(Uint8List bytes, String contentType) async {
    if (bytes.length >= 5 * 1024 * 1024) {
      throw ArgumentError('Image must be smaller than 5 MB.');
    }
    final ext = switch (contentType) {
      'image/png' => 'png',
      'image/webp' => 'webp',
      _ => 'jpg',
    };
    final res = await _api.postFile('/api/v1/me/avatar',
        bytes: bytes, filename: 'avatar.$ext');
    final url = '${(jsonDecode(res.body) as Map<String, dynamic>)['avatar_url']}';
    return Uri.parse(apiBaseUrl).resolve(url).toString();
  }

  /// Account deletion is not offered by the API yet: payment and certificate
  /// records have retention rules that need a reviewed deletion process.
  @override
  Future<void> deleteMyAccount() async => throw const AccountDeletionBlocked(
      'การลบบัญชียังไม่เปิดให้ทำผ่านระบบนี้ กรุณาติดต่อผู้ดูแลระบบ');
}
