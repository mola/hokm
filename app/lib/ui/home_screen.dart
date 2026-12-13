import 'dart:async';
import 'dart:convert';

import 'package:flutter/material.dart';
import 'package:image_picker/image_picker.dart';
import 'package:http/http.dart' as http;

import '../game/card_theme.dart';
import '../game/offline_game.dart';
import '../net/api.dart';
import '../net/profile.dart';
import '../net/session.dart';
import 'app_theme.dart';
import 'avatars.dart';
import 'login_screen.dart';
import 'friends_screen.dart';
import 'online_screen.dart';
import 'shop_screen.dart';
import 'table_screen.dart';
import 'tournaments_screen.dart';

class HomeScreen extends StatefulWidget {
  const HomeScreen({super.key});

  @override
  State<HomeScreen> createState() => _HomeScreenState();
}

class _HomeScreenState extends State<HomeScreen> {
  @override
  @override
  void initState() {
    super.initState();
    // The account (or guest session) is what the online screens build on.
    Session.instance.load();
  }

  /// Avatar, name and the way in: sign up with a phone number or Google, or
  /// just change the picture.
  Widget _accountStrip(BuildContext context) {
    return AnimatedBuilder(
      animation: Session.instance,
      builder: (context, _) {
        final session = Session.instance;
        final label = session.hasAccount
            ? (session.displayName ?? 'بازیکن')
            : 'ورود یا ثبت‌نام با شماره موبایل';
        return GestureDetector(
          onTap: () => _profileSheet(context),
          child: Container(
            padding: const EdgeInsets.symmetric(horizontal: 12, vertical: 10),
            decoration: BoxDecoration(
              color: Colors.black.withValues(alpha: 0.22),
              borderRadius: BorderRadius.circular(14),
              border: Border.all(
                color: session.hasAccount
                    ? gold.withValues(alpha: 0.45)
                    : Colors.white12,
              ),
            ),
            child: Row(
              children: [
                AvatarBadge(token: session.avatar, size: 42),
                const SizedBox(width: 10),
                Expanded(
                  child: Column(
                    crossAxisAlignment: CrossAxisAlignment.start,
                    children: [
                      Text(
                        label,
                        style: TextStyle(
                          fontSize: 13,
                          fontWeight: FontWeight.w700,
                          color: session.hasAccount ? Colors.white : gold,
                        ),
                      ),
                      Text(
                        session.hasAccount
                            ? (session.isGuest
                                ? 'حساب مهمان — با شماره موبایل به حساب دائمی تبدیل شو'
                                : 'دوست کد: ${session.friendCode ?? '—'}')
                            : 'بازی با مهمان هم ممکن است؛ حساب برای نگه‌داشتن پیشرفت است',
                        style: const TextStyle(fontSize: 10, color: Colors.white38),
                      ),
                    ],
                  ),
                ),
                const Icon(Icons.chevron_left_rounded, size: 18, color: Colors.white24),
              ],
            ),
          ),
        );
      },
    );
  }

  /// Picture and account actions in one sheet.
  Future<void> _profileSheet(BuildContext context) async {
    final picked = await showModalBottomSheet<String>(
      context: context,
      isScrollControlled: true,
      backgroundColor: const Color(0xFF2A0509),
      shape: const RoundedRectangleBorder(
        borderRadius: BorderRadius.vertical(top: Radius.circular(20)),
      ),
      builder: (context) => SafeArea(
        child: SingleChildScrollView(
          padding: const EdgeInsets.fromLTRB(16, 14, 16, 20),
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.stretch,
            children: [
              const Text(
                'تصویر پروفایل',
                textAlign: TextAlign.center,
                style: TextStyle(fontSize: 15, fontWeight: FontWeight.w700, color: gold),
              ),
              const SizedBox(height: 12),
              Wrap(
                spacing: 8,
                runSpacing: 8,
                children: [
                  for (final token in avatarPortraits)
                    GestureDetector(
                      onTap: () => Navigator.of(context).pop(token),
                      child: AvatarBadge(token: token, size: 44),
                    ),
                  for (final entry in avatarEmoji.entries)
                    GestureDetector(
                      onTap: () => Navigator.of(context).pop(entry.key),
                      child: AvatarBadge(token: entry.key, size: 44),
                    ),
                ],
              ),
              const SizedBox(height: 16),
              Row(
                children: [
                  Expanded(
                    child: OutlinedButton.icon(
                      onPressed: () => Navigator.of(context).pop('gallery'),
                      icon: const Icon(Icons.photo_library_rounded, size: 18),
                      label: const Text('از گالری', style: TextStyle(fontSize: 12)),
                    ),
                  ),
                  const SizedBox(width: 8),
                  Expanded(
                    child: OutlinedButton.icon(
                      onPressed: () => Navigator.of(context).pop('camera'),
                      icon: const Icon(Icons.photo_camera_rounded, size: 18),
                      label: const Text('دوربین', style: TextStyle(fontSize: 12)),
                    ),
                  ),
                ],
              ),
              const SizedBox(height: 10),
              ElevatedButton(
                onPressed: () => Navigator.of(context).pop('login'),
                child: const Text('ورود / ثبت‌نام با شماره موبایل'),
              ),
            ],
          ),
        ),
      ),
    );
    if (picked == null || !context.mounted) return;

    switch (picked) {
      case 'gallery':
        await Profile.instance.photo(ImageSource.gallery);
      case 'camera':
        await Profile.instance.photo(ImageSource.camera);
      case 'login':
        await Navigator.of(context).push<bool>(
          MaterialPageRoute<bool>(builder: (_) => const LoginScreen()),
        );
      default:
        await Profile.instance.save(picked);
    }
    if (context.mounted) setState(() {});
  }

  Widget build(BuildContext context) {
    return Scaffold(
      body: Container(
        decoration: feltBackground,
        child: SafeArea(
          child: Padding(
            padding: const EdgeInsets.symmetric(horizontal: 24, vertical: 16),
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.stretch,
              children: [
                const SizedBox(height: 28),
                const Text(
                  'حکم',
                  textAlign: TextAlign.center,
                  style: TextStyle(
                    fontSize: 46,
                    fontWeight: FontWeight.w700,
                    color: gold,
                    height: 1.1,
                  ),
                ),
                const SizedBox(height: 6),
                const Text(
                  'بازی پاسور ایرانی',
                  textAlign: TextAlign.center,
                  style: TextStyle(color: Colors.white60, fontSize: 14),
                ),
                const SizedBox(height: 18),
                _accountStrip(context),
                const Spacer(),
                ElevatedButton.icon(
                  onPressed: () => _pickLevel(context),
                  icon: const Icon(Icons.play_arrow_rounded, size: 26),
                  label: const Text('بازی آفلاین با ربات'),
                ),
                const SizedBox(height: 12),
                _OnlineTile(onTap: () => _playOnline(context)),
                const SizedBox(height: 10),
                _ShopTile(
                  themeName: ThemeStore.instance.theme.name,
                  onTap: () => _openShop(context),
                ),
                const SizedBox(height: 10),
                _NavTile(
                  icon: Icons.emoji_events_outlined,
                  label: 'تورنمنت و تقویم',
                  onTap: () => _open(context, const TournamentsScreen()),
                ),
                const SizedBox(height: 10),
                _NavTile(
                  icon: Icons.groups_outlined,
                  label: 'دوستان',
                  onTap: () => _open(context, const FriendsScreen()),
                ),
                const Spacer(),
                const _BuildStamp(),
              ],
            ),
          ),
        ),
      ),
    );
  }

  Future<void> _pickLevel(BuildContext context) async {
    final level = await showModalBottomSheet<int>(
      context: context,
      backgroundColor: const Color(0xFF0B4736),
      shape: const RoundedRectangleBorder(
        borderRadius: BorderRadius.vertical(top: Radius.circular(24)),
      ),
      builder: (context) => const _LevelSheet(),
    );
    if (level == null || !context.mounted) return;

    final game = OfflineGame(level: level);
    unawaited(game.start());
    await Navigator.of(context).push(
      MaterialPageRoute<void>(builder: (_) => TableScreen(controller: game)),
    );
    game.dispose();
  }

  Future<void> _open(BuildContext context, Widget screen) async {
    await Navigator.of(context).push(
      MaterialPageRoute<void>(builder: (_) => screen),
    );
  }

  Future<void> _openShop(BuildContext context) async {
    await Navigator.of(context).push(
      MaterialPageRoute<void>(builder: (_) => const ShopScreen()),
    );
  }

  Future<void> _playOnline(BuildContext context) async {
    await Navigator.of(context).push(
      MaterialPageRoute<void>(
        builder: (_) => OnlineScreen(baseUrl: defaultApiBase),
      ),
    );
  }
}

class _LevelSheet extends StatelessWidget {
  const _LevelSheet();

  @override
  Widget build(BuildContext context) {
    return SafeArea(
      child: Column(
        mainAxisSize: MainAxisSize.min,
        children: [
          const SizedBox(height: 16),
          const Text(
            'سطح ربات‌ها',
            style: TextStyle(fontSize: 18, fontWeight: FontWeight.w700),
          ),
          const SizedBox(height: 4),
          const Text(
            'دست‌ها ۱۳ کارتی است؛ ۷ دست اول، دور را می‌برد.',
            style: TextStyle(fontSize: 12, color: Colors.white54),
          ),
          const SizedBox(height: 8),
          _levelTile(context, 1, 'آسان', 'برای یاد گرفتن قواعد'),
          _levelTile(context, 2, 'متوسط', 'بازی معمولی'),
          _levelTile(context, 3, 'سخت', 'ربات کارت‌های بازی‌شده را می‌شمارد'),
          const SizedBox(height: 12),
        ],
      ),
    );
  }

  Widget _levelTile(BuildContext context, int level, String title, String subtitle) {
    return ListTile(
      onTap: () => Navigator.of(context).pop(level),
      leading: CircleAvatar(
        backgroundColor: gold.withValues(alpha: 0.18),
        foregroundColor: gold,
        child: Text('$level'),
      ),
      title: Text(title, style: const TextStyle(fontWeight: FontWeight.w600)),
      subtitle: Text(subtitle, style: const TextStyle(fontSize: 12)),
      trailing: const Icon(Icons.chevron_left_rounded, color: Colors.white38),
    );
  }
}

class _OnlineTile extends StatelessWidget {
  const _OnlineTile({required this.onTap});

  final VoidCallback onTap;

  @override
  Widget build(BuildContext context) {
    return OutlinedButton.icon(
      onPressed: onTap,
      icon: const Icon(Icons.public_rounded, size: 20),
      label: const SizedBox(
        width: double.infinity,
        child: Text('بازی آنلاین', textAlign: TextAlign.right),
      ),
      style: OutlinedButton.styleFrom(
        minimumSize: const Size.fromHeight(54),
        side: BorderSide(color: gold.withValues(alpha: 0.5)),
        foregroundColor: Colors.white,
      ),
    );
  }
}

class _ShopTile extends StatelessWidget {
  const _ShopTile({required this.themeName, required this.onTap});

  final String themeName;
  final VoidCallback onTap;

  @override
  Widget build(BuildContext context) {
    return OutlinedButton.icon(
      onPressed: onTap,
      icon: const Icon(Icons.style_rounded, size: 20),
      label: SizedBox(
        width: double.infinity,
        child: Text(
          'فروشگاه',
          textAlign: TextAlign.right,
          style: const TextStyle(fontSize: 14),
        ),
      ),
      style: OutlinedButton.styleFrom(
        minimumSize: const Size.fromHeight(54),
        side: BorderSide(color: gold.withValues(alpha: 0.35)),
        foregroundColor: Colors.white,
      ),
    );
  }
}

/// Shows the build of the server the app is talking to. It answers the
/// recurring question "did my rebuild actually reach the browser?" without
/// opening DevTools.
class _BuildStamp extends StatefulWidget {
  const _BuildStamp();

  @override
  State<_BuildStamp> createState() => _BuildStampState();
}

class _BuildStampState extends State<_BuildStamp> {
  String _label = 'نسخه ۰.۱ — بدون تبلیغ';

  @override
  void initState() {
    super.initState();
    _load();
  }

  Future<void> _load() async {
    try {
      final res = await http
          .get(Uri.parse('${defaultApiBase}/v1/version'))
          .timeout(const Duration(seconds: 3));
      if (res.statusCode != 200) return;
      final body = jsonDecode(res.body) as Map<String, dynamic>;
      final version = body['version'] as String?;
      final built = body['buildTime'] as String?;
      if (!mounted || version == null) return;
      final stamp = (built != null && built.length >= 16)
          ? built.substring(5, 16).replaceAll('T', ' ')
          : '';
      setState(() {
        _label = stamp.isEmpty
            ? 'نسخه $version'
            : 'نسخه $version · $stamp';
      });
    } catch (_) {
      // Offline or older server: keep the static label.
    }
  }

  @override
  Widget build(BuildContext context) {
    return Text(
      _label,
      textAlign: TextAlign.center,
      style: const TextStyle(color: Colors.white38, fontSize: 12),
    );
  }
}

class _NavTile extends StatelessWidget {
  const _NavTile({
    required this.icon,
    required this.label,
    required this.onTap,
  });

  final IconData icon;
  final String label;
  final VoidCallback onTap;

  @override
  Widget build(BuildContext context) {
    return OutlinedButton.icon(
      onPressed: onTap,
      icon: Icon(icon, size: 20),
      label: SizedBox(
        width: double.infinity,
        child: Text(label, textAlign: TextAlign.right, style: const TextStyle(fontSize: 14)),
      ),
      style: OutlinedButton.styleFrom(
        minimumSize: const Size.fromHeight(54),
        side: BorderSide(color: gold.withValues(alpha: 0.35)),
        foregroundColor: Colors.white,
      ),
    );
  }
}

class _ComingSoon extends StatelessWidget {
  const _ComingSoon({required this.icon, required this.label});

  final IconData icon;
  final String label;

  @override
  Widget build(BuildContext context) {
    return Container(
      padding: const EdgeInsets.symmetric(horizontal: 16, vertical: 14),
      decoration: BoxDecoration(
        borderRadius: BorderRadius.circular(16),
        border: Border.all(color: Colors.white12),
        color: Colors.black.withValues(alpha: 0.15),
      ),
      child: Row(
        children: [
          Icon(icon, color: Colors.white38, size: 20),
          const SizedBox(width: 12),
          Expanded(
            child: Text(
              label,
              style: const TextStyle(color: Colors.white54, fontSize: 15),
            ),
          ),
          Container(
            padding: const EdgeInsets.symmetric(horizontal: 8, vertical: 2),
            decoration: BoxDecoration(
              color: Colors.white12,
              borderRadius: BorderRadius.circular(8),
            ),
            child: const Text(
              'به‌زودی',
              style: TextStyle(fontSize: 11, color: Colors.white54),
            ),
          ),
        ],
      ),
    );
  }
}
