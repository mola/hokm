import 'dart:async';

import 'package:flutter/material.dart';

import '../net/api_client.dart';
import '../net/session.dart';
import 'app_theme.dart';

/// Sign in with a phone number and the code the server sends. A guest session is
/// upgraded in place, so a player keeps their name, friends and seat.
class LoginScreen extends StatefulWidget {
  const LoginScreen({super.key});

  @override
  State<LoginScreen> createState() => _LoginScreenState();
}

class _LoginScreenState extends State<LoginScreen> {
  final ApiClient _api = ApiClient();
  final TextEditingController _phone = TextEditingController();
  final TextEditingController _code = TextEditingController();

  Map<String, dynamic>? _providers;
  String? _challengeId;
  String? _devCode;
  String? _error;
  bool _busy = false;

  @override
  void initState() {
    super.initState();
    unawaited(_loadProviders());
  }

  @override
  void dispose() {
    _phone.dispose();
    _code.dispose();
    super.dispose();
  }

  Future<void> _loadProviders() async {
    try {
      final data = await _api.providers();
      if (mounted) setState(() => _providers = data);
    } catch (_) {
      // The login form still works without the capability list.
    }
  }

  Future<void> _request() async {
    setState(() {
      _busy = true;
      _error = null;
    });
    try {
      final data = await _api.requestOtp(_phone.text);
      if (!mounted) return;
      setState(() {
        _challengeId = data['challengeId'] as String?;
        _devCode = data['devCode'] as String?;
      });
    } on ApiException catch (e) {
      if (mounted) setState(() => _error = _persianAuthError(e.code, e.message));
    } catch (e) {
      if (mounted) setState(() => _error = 'ارسال کد ممکن نشد');
    } finally {
      if (mounted) setState(() => _busy = false);
    }
  }

  Future<void> _verify() async {
    final challenge = _challengeId;
    if (challenge == null) return;
    setState(() {
      _busy = true;
      _error = null;
    });
    try {
      await _api.verifyOtp(challenge, _code.text);
      if (!mounted) return;
      Navigator.of(context).pop(true);
    } on ApiException catch (e) {
      if (mounted) setState(() => _error = _persianAuthError(e.code, e.message));
    } catch (e) {
      if (mounted) setState(() => _error = 'ورود ممکن نشد');
    } finally {
      if (mounted) setState(() => _busy = false);
    }
  }

  String _persianAuthError(String code, String fallback) => switch (code) {
        'bad_phone' => 'شماره موبایل معتبر نیست',
        'too_soon' => 'کمی صبر کن و دوباره تلاش کن',
        'wrong_code' => 'کد وارد شده درست نیست',
        'expired' => 'کد منقضی شده است؛ دوباره بگیر',
        'already_used' => 'این کد قبلاً استفاده شده است',
        'too_many_attempts' => 'تلاش‌های ناموفق زیاد بود',
        'sms_failed' => 'ارسال پیامک ممکن نشد',
        'google_unconfigured' => 'ورود با گوگل روی این سرور تنظیم نشده است',
        _ => fallback,
      };

  @override
  Widget build(BuildContext context) {
    final googleEnabled = _providers?['google'] == true;
    final smsEnabled = _providers?['sms'] == true;

    return Scaffold(
      backgroundColor: const Color(0xFF1B0407),
      // Expand: a scroll view is only as tall as its content, and without this
      // the felt stops halfway down the screen.
      body: SizedBox.expand(
        child: Container(
        decoration: feltBackground,
        child: SafeArea(
          child: SingleChildScrollView(
            padding: const EdgeInsets.fromLTRB(20, 8, 20, 24),
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.stretch,
              children: [
                Row(
                  children: [
                    IconButton(
                      onPressed: () => Navigator.of(context).maybePop(),
                      icon: const Icon(
                        Icons.arrow_forward_rounded,
                        color: Colors.white70,
                      ),
                    ),
                    const Expanded(
                      child: Text(
                        'ورود به حساب',
                        textAlign: TextAlign.center,
                        style: TextStyle(
                          fontSize: 18,
                          fontWeight: FontWeight.w700,
                          color: gold,
                        ),
                      ),
                    ),
                    const SizedBox(width: 48),
                  ],
                ),
                const SizedBox(height: 18),
                const Text(
                  'با شماره موبایل وارد شو تا نام، دوستان و رده‌ات روی حساب بماند.',
                  style: TextStyle(fontSize: 12.5, color: Colors.white54, height: 1.8),
                ),
                const SizedBox(height: 18),
                TextField(
                  controller: _phone,
                  keyboardType: TextInputType.phone,
                  textDirection: TextDirection.ltr,
                  style: const TextStyle(color: Colors.white, fontSize: 16),
                  decoration: const InputDecoration(
                    labelText: 'شماره موبایل',
                    hintText: '09123456789',
                  ),
                ),
                const SizedBox(height: 12),
                ElevatedButton(
                  onPressed: _busy || _challengeId != null ? null : _request,
                  child: Text(_challengeId == null ? 'ارسال کد' : 'کد ارسال شد'),
                ),
                if (_challengeId != null) ...[
                  const SizedBox(height: 18),
                  TextField(
                    controller: _code,
                    keyboardType: TextInputType.number,
                    textDirection: TextDirection.ltr,
                    maxLength: 6,
                    style: const TextStyle(
                      color: Colors.white,
                      fontSize: 20,
                      letterSpacing: 6,
                    ),
                    decoration: const InputDecoration(
                      labelText: 'کد ۶ رقمی',
                      counterText: '',
                    ),
                    onSubmitted: (_) => _verify(),
                  ),
                  if (_devCode != null)
                    Padding(
                      padding: const EdgeInsets.only(top: 4),
                      child: Text(
                        'پیامک تنظیم نشده؛ کد آزمایشی: $_devCode',
                        style: const TextStyle(fontSize: 11, color: Colors.white38),
                      ),
                    ),
                  const SizedBox(height: 12),
                  ElevatedButton(
                    onPressed: _busy ? null : _verify,
                    child: Text(_busy ? '…' : 'تایید و ورود'),
                  ),
                ],
                if (_error != null)
                  Padding(
                    padding: const EdgeInsets.only(top: 12),
                    child: Text(
                      _error!,
                      textAlign: TextAlign.center,
                      style: const TextStyle(color: Color(0xFFF28B82), fontSize: 12),
                    ),
                  ),
                if (!smsEnabled)
                  const Padding(
                    padding: EdgeInsets.only(top: 12),
                    child: Text(
                      'ارسال پیامک روی این سرور تنظیم نشده است؛ کد در پاسخ سرور برمی‌گردد.',
                      textAlign: TextAlign.center,
                      style: TextStyle(fontSize: 10.5, color: Colors.white24),
                    ),
                  ),
                const SizedBox(height: 24),
                Row(
                  children: const [
                    Expanded(child: Divider(color: Colors.white12)),
                    Padding(
                      padding: EdgeInsets.symmetric(horizontal: 10),
                      child: Text(
                        'یا',
                        style: TextStyle(fontSize: 11, color: Colors.white24),
                      ),
                    ),
                    Expanded(child: Divider(color: Colors.white12)),
                  ],
                ),
                const SizedBox(height: 12),
                OutlinedButton.icon(
                  onPressed: googleEnabled ? _googleNotWired : null,
                  icon: const Icon(Icons.g_mobiledata_rounded, size: 24),
                  label: Text(
                    googleEnabled
                        ? 'ورود با گوگل'
                        : 'ورود با گوگل روی این سرور تنظیم نشده',
                    style: const TextStyle(fontSize: 13),
                  ),
                ),
                const SizedBox(height: 10),
                const Text(
                  'بدون حساب هم می‌توانی بازی کنی؛ حساب فقط برای نگه‌داشتن پیشرفت است.',
                  textAlign: TextAlign.center,
                  style: TextStyle(fontSize: 10.5, color: Colors.white24, height: 1.6),
                ),
              ],
            ),
          ),
        ),
      ),
      ),
    );
  }

  void _googleNotWired() {
    showDialog<void>(
      context: context,
      builder: (context) => AlertDialog(
        backgroundColor: const Color(0xFF2A0509),
        title: const Text('ورود با گوگل', style: TextStyle(fontSize: 15)),
        content: const Text(
          'سرور آماده است، اما این نسخهٔ اپ هنوز کلید گوگل اندروید را ندارد.\n'
          'بعد از ساخت OAuth Client ID و گذاشتن آن در HOKM_GOOGLE_CLIENT_ID '
          'و افزودن SHA-1 امضا به کنسول گوگل، این دکمه فعال می‌شود.',
          style: TextStyle(fontSize: 12.5, height: 1.8),
        ),
        actions: [
          TextButton(
            onPressed: () => Navigator.of(context).pop(),
            child: const Text('باشه'),
          ),
        ],
      ),
    );
  }
}
