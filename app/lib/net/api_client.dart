import 'dart:convert';

import 'package:http/http.dart' as http;

import 'api.dart';
import 'device.dart';
import 'session.dart';

/// Small authenticated client for the account APIs (friends, tournaments).
///
/// It signs in as a guest on first use; the token lives in memory. The realtime
/// socket has its own ticket flow on the same account.
class ApiClient {
  ApiClient({String? baseUrl}) : _explicitBase = baseUrl;

  final String? _explicitBase;
  String baseUrl = defaultApiBase;

  String? _token;
  String? userId;
  String? friendCode;
  String? displayName;

  bool get signedIn => _token != null;

  Map<String, String> get _headers => {
        'Content-Type': 'application/json',
        if (_token != null) 'Authorization': 'Bearer $_token',
      };

  /// Guest sign-in, unless the player already has a session.
  Future<void> ensureSession() async {
    await Session.instance.load();
    if (Session.instance.token != null) {
      _token = Session.instance.token;
      userId = Session.instance.userId;
      friendCode = Session.instance.friendCode;
      displayName = Session.instance.displayName;
      return;
    }
    if (_token != null) return;
    baseUrl = _explicitBase ?? await resolveApiBase();
    final id = await deviceId();
    final res = await http
        .post(
          Uri.parse('$baseUrl/v1/auth/guest'),
          headers: const {'Content-Type': 'application/json'},
          body: jsonEncode({'deviceId': id}),
        )
        .timeout(const Duration(seconds: 6));
    if (res.statusCode != 200) {
      throw ApiException('http', 'guest login failed (${res.statusCode})');
    }
    final body = jsonDecode(res.body) as Map<String, dynamic>;
    _token = body['accessToken'] as String?;
    userId = body['userId'] as String?;
    friendCode = body['friendCode'] as String?;
    displayName = body['displayName'] as String?;
  }

  /// Which login methods the server offers.
  Future<Map<String, dynamic>> providers() async {
    final res = await http
        .get(Uri.parse('$baseUrl/v1/auth/providers'))
        .timeout(const Duration(seconds: 6));
    return _decode(res);
  }

  /// Asks for a login code. In development the server returns `devCode`
  /// because no SMS provider is configured.
  Future<Map<String, dynamic>> requestOtp(String phone) async {
    baseUrl = _explicitBase ?? await resolveApiBase();
    final res = await http
        .post(
          Uri.parse('$baseUrl/v1/auth/otp/request'),
          headers: const {'Content-Type': 'application/json'},
          body: jsonEncode({'phone': phone}),
        )
        .timeout(const Duration(seconds: 8));
    return _decode(res);
  }

  /// Verifies the code and stores the session, keeping the guest account when
  /// there is one.
  Future<Map<String, dynamic>> verifyOtp(String challengeId, String code) async {
    final headers = <String, String>{'Content-Type': 'application/json'};
    final existing = Session.instance.token;
    if (existing != null) headers['Authorization'] = 'Bearer $existing';

    final res = await http
        .post(
          Uri.parse('$baseUrl/v1/auth/otp/verify'),
          headers: headers,
          body: jsonEncode({'challengeId': challengeId, 'code': code}),
        )
        .timeout(const Duration(seconds: 8));
    final body = _decode(res);
    await _adopt(body);
    return body;
  }

  /// Google sign-in: the caller supplies an ID token from the platform SDK.
  Future<Map<String, dynamic>> loginWithGoogle(String idToken) async {
    final headers = <String, String>{'Content-Type': 'application/json'};
    final existing = Session.instance.token;
    if (existing != null) headers['Authorization'] = 'Bearer $existing';

    final res = await http
        .post(
          Uri.parse('$baseUrl/v1/auth/google'),
          headers: headers,
          body: jsonEncode({'idToken': idToken}),
        )
        .timeout(const Duration(seconds: 8));
    final body = _decode(res);
    await _adopt(body);
    return body;
  }

  Future<void> _adopt(Map<String, dynamic> body) async {
    _token = body['accessToken'] as String?;
    userId = body['userId'] as String?;
    friendCode = body['friendCode'] as String?;
    displayName = body['displayName'] as String?;
    if (_token == null) return;
    await Session.instance.save(
      accessToken: _token!,
      id: userId ?? '',
      name: displayName ?? 'بازیکن',
      code: friendCode ?? '',
      guest: body['isGuest'] as bool? ?? false,
      avatarToken: body['avatar'] as String?,
    );
  }

  Future<Map<String, dynamic>> get(String path) async {
    await ensureSession();
    final res = await http
        .get(Uri.parse('$baseUrl$path'), headers: _headers)
        .timeout(const Duration(seconds: 8));
    return _decode(res);
  }

  Future<Map<String, dynamic>> post(String path, [Object? body]) async {
    await ensureSession();
    final res = await http
        .post(
          Uri.parse('$baseUrl$path'),
          headers: _headers,
          body: jsonEncode(body ?? const {}),
        )
        .timeout(const Duration(seconds: 8));
    return _decode(res);
  }

  Future<Map<String, dynamic>> delete(String path) async {
    await ensureSession();
    final res = await http
        .delete(Uri.parse('$baseUrl$path'), headers: _headers)
        .timeout(const Duration(seconds: 8));
    return _decode(res);
  }

  Map<String, dynamic> _decode(http.Response res) {
    Map<String, dynamic> body;
    try {
      body = jsonDecode(res.body) as Map<String, dynamic>;
    } catch (_) {
      body = const {};
    }
    if (res.statusCode >= 400) {
      throw ApiException(
        (body['code'] as String?) ?? 'http_${res.statusCode}',
        (body['detail'] as String?) ?? 'request failed (${res.statusCode})',
      );
    }
    return body;
  }
}

class ApiException implements Exception {
  ApiException(this.code, this.message);

  final String code;
  final String message;

  @override
  String toString() => message;

  /// Persian text for the codes the server uses.
  String get persian => switch (code) {
        'not_found' => 'کدی با این شماره پیدا نشد',
        'self' => 'نمی‌توانی خودت را اضافه کنی',
        'already_friends' => 'قبلاً دوست هستید',
        'already_requested' => 'درخواست قبلی در انتظار است',
        'forbidden' => 'این درخواست برای شما نیست',
        'already_registered' => 'قبلاً ثبت‌نام کرده‌اید',
        'full' => 'ظرفیت تکمیل است',
        'closed' => 'ثبت‌نام بسته است',
        'bad_time' => 'زمان شروع باید در آینده باشد',
        'bad_name' => 'نام تورنمنت لازم است',
        'entry_fee_unsupported' => 'ورودی سکه هنوز فعال نیست',
        _ => message,
      };
}
