import 'package:http/http.dart' as http;
import 'package:http_parser/http_parser.dart';
import 'package:image_picker/image_picker.dart';

import 'device.dart';

import 'dart:convert';

import 'api.dart';
import 'session.dart';

/// Portrait changes that belong to the account rather than one table: picking
/// a built-in avatar, or uploading a photo from the gallery or the camera.
class Profile {
  static final Profile instance = Profile._();
  Profile._();

  final ImagePicker _picker = ImagePicker();

  /// Picks a picture from [source], uploads it and returns the avatar token
  /// ("u" + id) that the server stored. Null when the user cancelled.
  Future<String?> photo(ImageSource source) async {
    final XFile? file = await _picker.pickImage(
      source: source,
      maxWidth: 512,
      maxHeight: 512,
      imageQuality: 85,
    );
    if (file == null) return null;

    final base = await resolveApiBase();
    final request = http.MultipartRequest('POST', Uri.parse('$base/v1/avatar'));
    final token = Session.instance.token;
    if (token != null) request.headers['Authorization'] = 'Bearer $token';
    request.files.add(await http.MultipartFile.fromPath(
      'image',
      file.path,
      contentType: MediaType('image', file.path.toLowerCase().endsWith('.png') ? 'png' : 'jpeg'),
    ));

    final res = await http.Response.fromStream(await request.send())
        .timeout(const Duration(seconds: 20));
    if (res.statusCode != 200) return null;
    final match = RegExp(r'"avatar"\s*:\s*"(u[a-z0-9]{12})"').firstMatch(res.body);
    final avatar = match?.group(1);
    if (avatar == null) return null;
    await save(avatar);
    return avatar;
  }

  /// Renames the account. Returns null on success, or the message to show.
  Future<String?> saveName(String name) async {
    final token = Session.instance.token;
    if (token == null) return 'ابتدا وارد شو';
    final trimmed = name.trim();
    if (trimmed.runes.length < 3) return 'نام باید حداقل ۳ نویسه باشد';
    try {
      final base = await resolveApiBase();
      final res = await http
          .post(
            Uri.parse('$base/v1/auth/name'),
            headers: {
              'Content-Type': 'application/json',
              'Authorization': 'Bearer $token',
            },
            body: '{"name":${jsonEncode(trimmed)}}',
          )
          .timeout(const Duration(seconds: 8));
      if (res.statusCode == 401) {
        // The stored token outlived the server's secret: renew and retry once.
        final renewed = await _renew();
        if (renewed) return saveName(name);
        return 'نشست منقضی شده؛ دوباره وارد شو';
      }
      if (res.statusCode == 200) {
        final body = jsonDecode(utf8.decode(res.bodyBytes)) as Map;
        await Session.instance.rename(body['displayName'] as String);
        return null;
      }
      return switch (res.statusCode) {
        409 => 'این نام قبلاً برده شده است',
        422 => 'نام باید بین ۳ تا ۲۴ نویسه باشد',
        _ => 'ذخیره نام ممکن نشد',
      };
    } catch (_) {
      return 'اتصال برقرار نشد';
    }
  }

  /// Replaces the session with a fresh guest one; the account keeps its name and
  /// friends because the identity is the device, not the token.
  Future<bool> _renew() async {
    try {
      await Session.instance.clear();
      final base = await resolveApiBase();
      final res = await http
          .post(
            Uri.parse('$base/v1/realtime/handshake'),
            headers: const {'Content-Type': 'application/json'},
            body: jsonEncode({'deviceId': await deviceId()}),
          )
          .timeout(const Duration(seconds: 8));
      if (res.statusCode != 200) return false;
      return true;
    } catch (_) {
      return false;
    }
  }

  /// Stores a token on the account. Best effort: the app keeps it locally even
  /// when the server is unreachable, so the choice is not lost.
  Future<void> save(String avatar) async {
    await Session.instance.setAvatar(avatar);
    final token = Session.instance.token;
    if (token == null) return;
    try {
      final base = await resolveApiBase();
      await http
          .post(
            Uri.parse('$base/v1/auth/avatar'),
            headers: {
              'Content-Type': 'application/json',
              'Authorization': 'Bearer $token',
            },
            body: '{"avatar":"$avatar"}',
          )
          .timeout(const Duration(seconds: 8));
    } catch (_) {
      // The local choice stands; the next login will not carry it.
    }
  }
}
