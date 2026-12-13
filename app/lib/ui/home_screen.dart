import 'dart:async';
import 'dart:convert';
import 'dart:math' as math;

import 'package:flutter/material.dart';
import 'package:http/http.dart' as http;

import '../game/offline_game.dart';
import '../net/api.dart';
import '../net/session.dart';
import 'app_theme.dart';
import 'avatars.dart';
import 'profile_screen.dart';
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

/// The small round buttons in the corners of the title screen.
class _RoundIcon extends StatelessWidget {
  const _RoundIcon({
    required this.icon,
    required this.onTap,
    this.tooltip,
  });

  final IconData icon;
  final VoidCallback onTap;
  final String? tooltip;

  @override
  Widget build(BuildContext context) {
    return Tooltip(
      message: tooltip ?? '',
      child: InkWell(
        onTap: onTap,
        customBorder: const CircleBorder(),
        child: Container(
          width: 38,
          height: 38,
          alignment: Alignment.center,
          decoration: BoxDecoration(
            shape: BoxShape.circle,
            color: Colors.black.withValues(alpha: 0.35),
            border: Border.all(color: gold.withValues(alpha: 0.55)),
          ),
          child: Icon(icon, size: 19, color: gold),
        ),
      ),
    );
  }
}

class _HomeScreenState extends State<HomeScreen> {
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
        return Material(
          color: Colors.transparent,
          child: InkWell(
            onTap: () => Navigator.of(context).push(
              MaterialPageRoute<void>(builder: (_) => const ProfileScreen()),
            ),
            borderRadius: BorderRadius.circular(14),
            child: Ink(
              padding: const EdgeInsets.fromLTRB(8, 6, 12, 6),
              decoration: BoxDecoration(
                color: Colors.black.withValues(alpha: 0.55),
                borderRadius: BorderRadius.circular(14),
                border: Border.all(
                  color: session.hasAccount
                      ? gold.withValues(alpha: 0.45)
                      : Colors.white24,
                ),
              ),
              child: Row(
                children: [
                  AvatarBadge(token: session.avatar, size: 34),
                  const SizedBox(width: 10),
                  Expanded(
                    child: Text(
                      label,
                      maxLines: 1,
                      overflow: TextOverflow.ellipsis,
                      style: TextStyle(
                        fontSize: 13,
                        fontWeight: FontWeight.w700,
                        color: session.hasAccount ? Colors.white : gold,
                      ),
                    ),
                  ),
                  const Icon(Icons.chevron_left_rounded, size: 18, color: Colors.white24),
                ],
              ),
            ),
          ),
        );
      },
    );
  }

  @override
  Widget build(BuildContext context) {
    return Scaffold(
      body: LayoutBuilder(
        builder: (context, constraints) {
          final size = Size(constraints.maxWidth, constraints.maxHeight);
          final landscape = size.width >= size.height;
          // The picture fills the screen and keeps its proportions, so the
          // places where its title ends and its table begins are known shares
          // of the fitted rectangle.
          final artSize = landscape ? const Size(1802, 873) : const Size(403, 873);
          final scale = math.max(
            size.width / artSize.width,
            size.height / artSize.height,
          );
          final art = Alignment.center.inscribe(artSize * scale, Offset.zero & size);
          final inset = MediaQuery.paddingOf(context);
          final panelTop = art.top + art.height * 0.376;
          var panelBottom = math.min(
            art.top + art.height * 0.802,
            size.height - inset.bottom - 78,
          );
          panelBottom = math.max(panelBottom, panelTop + 150);
          final columns = panelBottom - panelTop < 240 ? 2 : 1;
          final fit = math.min(
            1.0,
            (panelBottom - panelTop - 4) / (columns == 1 ? 284.0 : 188.0),
          );
          final panelWidth = landscape
              ? math.max(art.width * 500 / 1802, math.min(size.width * 0.62, 440))
              : math.min(size.width - 32, 340);

          final subtitle = Text(
            'بازی پاسور ایرانی',
            textAlign: TextAlign.center,
            style: TextStyle(
              fontSize: 13,
              fontWeight: FontWeight.w600,
              color: const Color(0xFFF6E3AE),
              shadows: const [Shadow(color: Color(0xCC000000), blurRadius: 8)],
            ),
          );

          return Stack(
            fit: StackFit.expand,
            children: [
              Image.asset(
                landscape
                    ? 'assets/images/menu_bg_landscape.jpg'
                    : 'assets/images/menu_bg_portrait.jpg',
                fit: BoxFit.cover,
                filterQuality: FilterQuality.medium,
              ),
              if (landscape)
                Positioned(
                  top: art.top + art.height * 0.309 - 10,
                  left: 0,
                  right: 0,
                  child: subtitle,
                )
              else
                Positioned(
                  top: inset.top + 58,
                  right: 20,
                  width: size.width * 0.55,
                  child: Column(
                    crossAxisAlignment: CrossAxisAlignment.start,
                    children: [
                      const SizedBox(
                        width: 44,
                        height: 28,
                        child: CustomPaint(painter: _CrownPainter()),
                      ),
                      const Text(
                        'حکم',
                        style: TextStyle(
                          fontSize: 58,
                          height: 1.05,
                          fontWeight: FontWeight.w700,
                          color: gold,
                          shadows: [
                            Shadow(color: Color(0x99000000), blurRadius: 14),
                            Shadow(color: Color(0x99D8B44A), blurRadius: 28),
                          ],
                        ),
                      ),
                      Padding(
                        padding: const EdgeInsets.only(right: 4),
                        child: subtitle,
                      ),
                    ],
                  ),
                ),
              Positioned(
                top: inset.top + 10,
                left: 16,
                right: 16,
                child: Row(
                  mainAxisAlignment: MainAxisAlignment.spaceBetween,
                  children: [
                    if (landscape)
                      _RoundIcon(
                        icon: Icons.person_outline_rounded,
                        tooltip: 'پروفایل',
                        onTap: () => Navigator.of(context).push(
                          MaterialPageRoute<void>(
                            builder: (_) => const ProfileScreen(),
                          ),
                        ),
                      ),
                    _RoundIcon(
                      icon: Icons.help_outline_rounded,
                      tooltip: 'درباره',
                      onTap: () => _about(context),
                    ),
                  ],
                ),
              ),
              Positioned(
                top: panelTop,
                left: 0,
                right: 0,
                height: panelBottom - panelTop,
                child: Center(
                  child: SizedBox(
                    width: panelWidth.toDouble(),
                    child: _MenuPanel(columns: columns, fit: fit, children: [
                      _StartButton(fit: fit, onTap: () => _pickLevel(context)),
                      _NavTile(
                        icon: Icons.public_rounded,
                        label: 'بازی آنلاین',
                        onTap: () => _playOnline(context),
                      ),
                      _NavTile(
                        icon: Icons.style_rounded,
                        label: 'فروشگاه',
                        onTap: () => _openShop(context),
                      ),
                      _NavTile(
                        icon: Icons.emoji_events_outlined,
                        label: 'دستاوردها و تورنمنت',
                        onTap: () => _open(context, const TournamentsScreen()),
                      ),
                      _NavTile(
                        icon: Icons.groups_outlined,
                        label: 'دوستان',
                        onTap: () => _open(context, const FriendsScreen()),
                      ),
                    ]),
                  ),
                ),
              ),
              Positioned(
                left: math.max(24, (size.width - 380) / 2),
                right: math.max(24, (size.width - 380) / 2),
                bottom: 8 + inset.bottom,
                child: Column(
                  mainAxisSize: MainAxisSize.min,
                  children: [
                    const _BuildStamp(),
                    const SizedBox(height: 6),
                    _accountStrip(context),
                  ],
                ),
              ),
            ],
          );
        },
      ),
    );
  }

  void _about(BuildContext context) {
    showDialog<void>(
      context: context,
      builder: (context) => AlertDialog(
        backgroundColor: const Color(0xFF2A0509),
        title: const Text('حکم', style: TextStyle(fontSize: 16)),
        content: const Text(
          'پاسور ایرانی برای چهار نفر در دو تیم. حکم را حاکم انتخاب می‌کند و '
          'دست‌ها تا رسیدن به امتیاز بازی ادامه دارد.\n\n'
          'بازی با ربات، بازی آنلاین با دوستان و فروشگاه دست‌ها.',
          style: TextStyle(fontSize: 12.5, height: 1.9),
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

/// A secondary menu entry: dark lacquer, a gold hairline and the icon in a
/// gold medallion at the right-hand end.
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
    return _LacqueredTile(
      onTap: onTap,
      child: Row(
        children: [
          _Medallion(icon: icon),
          Expanded(
            child: Text(
              label,
              textAlign: TextAlign.center,
              maxLines: 1,
              overflow: TextOverflow.ellipsis,
              style: const TextStyle(
                fontSize: 14.5,
                fontWeight: FontWeight.w600,
                color: Color(0xFFF6E3AE),
              ),
            ),
          ),
          const SizedBox(width: 12),
        ],
      ),
    );
  }
}

/// The framed dark pill every secondary entry sits in.
class _LacqueredTile extends StatelessWidget {
  const _LacqueredTile({required this.onTap, required this.child});

  final VoidCallback onTap;
  final Widget child;

  @override
  Widget build(BuildContext context) {
    return Material(
      color: Colors.transparent,
      child: InkWell(
        onTap: onTap,
        borderRadius: BorderRadius.circular(14),
        child: Ink(
          decoration: BoxDecoration(
            borderRadius: BorderRadius.circular(14),
            gradient: const LinearGradient(
              begin: Alignment.topCenter,
              end: Alignment.bottomCenter,
              colors: [Color(0xFF4A141C), Color(0xFF1C0509)],
            ),
            border: Border.all(color: gold.withValues(alpha: 0.65)),
          ),
          child: child,
        ),
      ),
    );
  }
}

class _Medallion extends StatelessWidget {
  const _Medallion({required this.icon});

  final IconData icon;

  @override
  Widget build(BuildContext context) {
    return Container(
      width: 28,
      height: 28,
      margin: const EdgeInsets.all(6),
      decoration: const BoxDecoration(
        shape: BoxShape.circle,
        gradient: RadialGradient(
          colors: [Color(0xFFF3DC9A), Color(0xFFB98514)],
        ),
      ),
      child: Icon(icon, size: 16, color: const Color(0xFF2A0509)),
    );
  }
}

/// The "start" button: a gold bar with a highlight running along its top.
class _StartButton extends StatelessWidget {
  const _StartButton({required this.fit, required this.onTap});

  final double fit;
  final VoidCallback onTap;

  @override
  Widget build(BuildContext context) {
    return Material(
      color: Colors.transparent,
      child: InkWell(
        onTap: onTap,
        borderRadius: BorderRadius.circular(25 * fit),
        child: Ink(
          height: 50 * fit,
          decoration: BoxDecoration(
            borderRadius: BorderRadius.circular(25 * fit),
            gradient: const LinearGradient(
              begin: Alignment.topCenter,
              end: Alignment.bottomCenter,
              colors: [Color(0xFFFFE9A8), Color(0xFFF5C542), Color(0xFFD2860F)],
            ),
            border: Border.all(color: const Color(0xFFFFF3CC), width: 1.5),
            boxShadow: const [
              BoxShadow(
                color: Color(0xB3FFB300),
                blurRadius: 24,
                spreadRadius: 2,
              ),
            ],
          ),
          child: Row(
            mainAxisAlignment: MainAxisAlignment.center,
            children: [
              Text(
                'شروع بازی',
                style: TextStyle(
                  fontSize: 18 * fit,
                  height: 1.1,
                  fontWeight: FontWeight.w800,
                  color: const Color(0xFF2A0509),
                ),
              ),
              SizedBox(width: 10 * fit),
              Icon(Icons.play_arrow_rounded,
                  size: 28 * fit, color: const Color(0xFF2A0509)),
            ],
          ),
        ),
      ),
    );
  }
}

/// The menu column: the gold start button over a grid of dark entries.
class _MenuPanel extends StatelessWidget {
  const _MenuPanel({
    required this.columns,
    required this.fit,
    required this.children,
  });

  final int columns;
  final double fit;
  final List<Widget> children;

  @override
  Widget build(BuildContext context) {
    final padding = 16.0 * fit;
    final gap = 8.0 * fit;
    return LayoutBuilder(
      builder: (context, constraints) => Container(
        padding: EdgeInsets.all(padding),
        decoration: BoxDecoration(
          borderRadius: BorderRadius.circular(20),
          gradient: const LinearGradient(
            begin: Alignment.topCenter,
            end: Alignment.bottomCenter,
            colors: [Color(0xF2260A0E), Color(0xF50D0306)],
          ),
          border: Border.all(color: gold.withValues(alpha: 0.35)),
        ),
        child: Column(
          mainAxisSize: MainAxisSize.min,
          children: [
            children.first,
            SizedBox(height: gap + 2 * fit),
            Flexible(
              child: GridView.count(
                shrinkWrap: true,
                padding: EdgeInsets.zero,
                physics: const NeverScrollableScrollPhysics(),
                crossAxisCount: columns,
                mainAxisSpacing: gap,
                crossAxisSpacing: gap,
                childAspectRatio:
                    (constraints.maxWidth - 2 * padding - (columns - 1) * gap) /
                    columns /
                    (44 * fit),
                children: children.skip(1).toList(),
              ),
            ),
          ],
        ),
      ),
    );
  }
}

/// A five-point crown for the portrait title; the landscape one is painted
/// into the artwork.
class _CrownPainter extends CustomPainter {
  const _CrownPainter();

  @override
  void paint(Canvas canvas, Size size) {
    final paint = Paint()..color = gold;
    final path = Path()
      ..moveTo(0, size.height * 0.78)
      ..lineTo(size.width * 0.08, size.height * 0.3)
      ..lineTo(size.width * 0.27, size.height * 0.55)
      ..lineTo(size.width * 0.5, size.height * 0.12)
      ..lineTo(size.width * 0.73, size.height * 0.55)
      ..lineTo(size.width * 0.92, size.height * 0.3)
      ..lineTo(size.width, size.height * 0.78)
      ..close();
    canvas.drawPath(path, paint);
    canvas.drawRect(
      Rect.fromLTWH(0, size.height * 0.8, size.width, size.height * 0.2),
      paint,
    );
  }

  @override
  bool shouldRepaint(_CrownPainter oldDelegate) => false;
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
