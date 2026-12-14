import 'dart:async';

import 'package:flutter/material.dart';

import '../game/online_game.dart';
import '../net/api.dart';
import '../net/session.dart';
import '../util/copy_text.dart';
import 'avatars.dart';
import 'login_screen.dart';
import 'app_theme.dart';
import 'table_screen.dart';

/// Online entry: quick queue, or a private room shared by code, the way a
/// meeting link works.
class OnlineScreen extends StatefulWidget {
  const OnlineScreen({super.key, required this.baseUrl, this.level = 2});

  final String baseUrl;
  final int level;

  @override
  State<OnlineScreen> createState() => _OnlineScreenState();
}

class _OnlineScreenState extends State<OnlineScreen> {
  late final OnlineGame _game;

  @override
  void initState() {
    super.initState();
    _game = OnlineGame(baseUrl: widget.baseUrl, level: widget.level);
    unawaited(_game.connect());
  }

  @override
  void dispose() {
    _game.dispose();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    return AnimatedBuilder(
      animation: Listenable.merge([_game, Session.instance]),
      builder: (context, _) {
        if (_game.view != null) return TableScreen(controller: _game);
        return Scaffold(
          // The lobby keeps its action buttons at the bottom; letting the
          // keyboard shrink the body made that column overflow by a few pixels.
          resizeToAvoidBottomInset: false,
          body: Container(
            decoration: feltBackground,
            child: SafeArea(child: _body(context)),
          ),
        );
      },
    );
  }

  Widget _body(BuildContext context) {
    switch (_game.phase) {
      case OnlinePhase.idle:
        return _menu(context);
      case OnlinePhase.queued:
        return _centered(
          icon: Icons.search_rounded,
          title: 'در جستجوی بازیکن…',
          subtitle: 'اگر کسی پیدا نشود، جای خالی با ربات پر می‌شود',
          action: _leaveButton(context),
        );
      case OnlinePhase.lobby:
        return _lobby(context);
      case OnlinePhase.failed:
        return _centered(
          icon: Icons.cloud_off_rounded,
          title: 'اتصال برقرار نشد',
          subtitle: _game.error ?? 'خطای نامشخص',
          action: Column(
            children: [
              _ServerFix(
                initial: _game.baseUrl,
                onRetry: () => unawaited(_game.connect()),
              ),
              const SizedBox(height: 10),
              _leaveButton(context),
            ],
          ),
        );
      default:
        return const Center(child: CircularProgressIndicator(color: gold));
    }
  }

  Widget _menu(BuildContext context) {
    return Padding(
      padding: const EdgeInsets.symmetric(horizontal: 22, vertical: 12),
      child: Column(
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
                  'بازی آنلاین',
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
          const SizedBox(height: 10),
          _accountChip(context),
          const Spacer(),
          _menuButton(
            icon: Icons.flash_on_rounded,
            title: 'بازی سریع',
            subtitle: 'صف عمومی؛ واردر بعدی را پیدا می‌کند',
            onTap: () => unawaited(_game.quickMatch()),
          ),
          const SizedBox(height: 12),
          _menuButton(
            icon: Icons.meeting_room_rounded,
            title: 'ساخت اتاق با دوستان',
            subtitle: 'یک کد می‌گیری و برای دوستانت می‌فرستی',
            onTap: () => _createRoom(),
          ),
          const SizedBox(height: 12),
          _menuButton(
            icon: Icons.qr_code_rounded,
            title: 'ورود با کد',
            subtitle: 'کد اتاق دوستت را وارد کن',
            onTap: () => _joinWithCode(context),
          ),
          const Spacer(),
          if (_game.phase == OnlinePhase.lobby)
            Padding(
              padding: const EdgeInsets.only(bottom: 4),
              child: TextButton.icon(
                onPressed: _createRoom,
                icon: const Icon(Icons.add_circle_outline_rounded, size: 16),
                label: const Text('اتاق تازه', style: TextStyle(fontSize: 12)),
              ),
            ),
          Text(
            'سرور: ${_game.baseUrl}',
            textDirection: TextDirection.ltr,
            style: const TextStyle(fontSize: 10, color: Colors.white24),
          ),
        ],
      ),
    );
  }

  /// Exchanges two seats: seats 1↔2 change who partners whom.
  Future<void> _swapSeats(BuildContext context) async {
    final names = <String>[];
    for (var i = 0; i < 4; i++) {
      final info = _game.lobbySeats[i];
      names.add(info == null
          ? 'صندلی ${i + 1}'
          : (info.name.isEmpty ? 'صندلی ${i + 1}' : info.name));
    }
    var a = 0;
    var b = 1;
    final result = await showDialog<bool>(
      context: context,
      builder: (context) => AlertDialog(
        backgroundColor: const Color(0xFF2A0509),
        title: const Text('جابه‌جایی صندلی', style: TextStyle(fontSize: 15)),
        content: StatefulBuilder(
          builder: (context, setState) => Column(
            mainAxisSize: MainAxisSize.min,
            children: [
              for (final which in [0, 1])
                DropdownButton<int>(
                  value: which == 0 ? a : b,
                  dropdownColor: const Color(0xFF2A0509),
                  isExpanded: true,
                  items: [
                    for (var i = 0; i < 4; i++)
                      DropdownMenuItem(value: i, child: Text(names[i])),
                  ],
                  onChanged: (v) => setState(() {
                    if (v == null) return;
                    if (which == 0) {
                      a = v;
                    } else {
                      b = v;
                    }
                  }),
                ),
              const SizedBox(height: 8),
              const Text(
                'صندلی ۱ و ۳ یک تیم‌اند، ۲ و ۴ تیم دیگر.',
                style: TextStyle(fontSize: 10.5, color: Colors.white38),
              ),
            ],
          ),
        ),
        actions: [
          TextButton(
            onPressed: () => Navigator.of(context).pop(false),
            child: const Text('انصراف'),
          ),
          ElevatedButton(
            onPressed: () => Navigator.of(context).pop(true),
            child: const Text('جابه‌جا کن'),
          ),
        ],
      ),
    );
    if (result == true) await _game.swapSeats(a, b);
  }

  /// Lets the player choose an avatar; it is stored on the account and shown
  /// on every seat they hold.
  Future<void> _pickAvatar(BuildContext context) async {
    final picked = await showDialog<String>(
      context: context,
      builder: (context) => AlertDialog(
        backgroundColor: const Color(0xFF2A0509),
        title: const Text('تصویر پروفایل', style: TextStyle(fontSize: 15)),
        content: Wrap(
          spacing: 10,
          runSpacing: 10,
          children: [
            for (final token in avatarPortraits)
              GestureDetector(
                onTap: () => Navigator.of(context).pop(token),
                child: AvatarBadge(token: token, size: 46),
              ),
            for (final entry in avatarEmoji.entries)
              GestureDetector(
                onTap: () => Navigator.of(context).pop(entry.key),
                child: AvatarBadge(
                  token: entry.key,
                  size: 46,
                ),
              ),
          ],
        ),
        actions: [
          TextButton(
            onPressed: () => Navigator.of(context).pop(),
            child: const Text('بستن'),
          ),
        ],
      ),
    );
    if (picked != null) await _game.setAvatar(picked);
  }

  Widget _roomOptions(BuildContext context) {
    final isHost = _game.isHost;
    final level = switch (_game.roomBotLevel) {
      1 => 'آسان',
      3 => 'سخت',
      _ => 'متوسط',
    };
    return Row(
      children: [
        Expanded(
          child: _OptionCard(
            icon: Icons.timer_outlined,
            label: 'زمان نوبت',
            value: '${_game.roomTurnSeconds} ثانیه',
            enabled: isHost,
            onTap: () => _pickNumber(
              title: 'زمان فکر کردن هر بازیکن',
              values: const [10, 20, 30, 45, 60],
              suffix: 'ثانیه',
              current: _game.roomTurnSeconds,
              onPicked: (v) => _game.setOptions(turnSeconds: v),
            ),
          ),
        ),
        const SizedBox(width: 6),
        Expanded(
          child: _OptionCard(
            icon: Icons.flag_outlined,
            label: 'امتیاز برد',
            value: '${_game.roomTargets} دست',
            enabled: isHost,
            onTap: () => _pickNumber(
              title: 'بازی تا چند دست؟',
              values: const [3, 5, 7, 10],
              suffix: 'دست',
              current: _game.roomTargets,
              onPicked: (v) => _game.setOptions(targets: v),
            ),
          ),
        ),
        const SizedBox(width: 6),
        Expanded(
          child: _OptionCard(
            icon: _game.roomLocked ? Icons.lock_rounded : Icons.lock_open_rounded,
            label: 'رمز اتاق',
            value: _game.roomLocked ? 'قفل' : 'باز',
            enabled: isHost,
            onTap: () => _editPassword(context),
          ),
        ),
        const SizedBox(width: 6),
        Expanded(
          child: _OptionCard(
            icon: Icons.smart_toy_outlined,
            label: 'ربات‌ها',
            value: level,
            enabled: isHost,
            onTap: () => _pickNumber(
              title: 'سطح ربات‌ها',
              values: const [1, 2, 3],
              suffix: '',
              current: _game.roomBotLevel,
              labels: const ['آسان', 'متوسط', 'سخت'],
              onPicked: (v) => _game.setOptions(botLevel: v),
            ),
          ),
        ),
      ],
    );
  }

  Future<void> _pickNumber({
    required String title,
    required List<int> values,
    required String suffix,
    required int current,
    required void Function(int value) onPicked,
    List<String>? labels,
  }) async {
    final picked = await showDialog<int>(
      context: context,
      builder: (context) => SimpleDialog(
        backgroundColor: const Color(0xFF2A0509),
        title: Text(title, style: const TextStyle(fontSize: 14)),
        children: [
          for (var i = 0; i < values.length; i++)
            SimpleDialogOption(
              onPressed: () => Navigator.of(context).pop(values[i]),
              child: Row(
                children: [
                  if (values[i] == current)
                    const Icon(Icons.check_rounded, size: 15, color: gold)
                  else
                    const SizedBox(width: 15),
                  const SizedBox(width: 8),
                  Text(
                    labels != null ? labels[i] : '${values[i]} $suffix',
                    style: const TextStyle(fontSize: 13, color: Colors.white),
                  ),
                ],
              ),
            ),
        ],
      ),
    );
    if (picked != null) onPicked(picked);
  }

  /// Sets or clears the room password.
  Future<void> _editPassword(BuildContext context) async {
    final controller = TextEditingController();
    final result = await showDialog<String>(
      context: context,
      builder: (context) => AlertDialog(
        backgroundColor: const Color(0xFF2A0509),
        title: const Text('رمز اتاق', style: TextStyle(fontSize: 15)),
        content: Column(
          mainAxisSize: MainAxisSize.min,
          children: [
            const Text(
              'بین ۴ تا ۱۶ نویسه. هر کسی بخواهد وارد شود باید آن را بداند.',
              style: TextStyle(fontSize: 12, height: 1.7, color: Colors.white54),
            ),
            const SizedBox(height: 10),
            TextField(
              controller: controller,
              autofocus: true,
              textDirection: TextDirection.ltr,
              maxLength: 16,
              style: const TextStyle(color: Colors.white),
              decoration: const InputDecoration(
                hintText: 'رمز جدید',
                counterText: '',
              ),
            ),
          ],
        ),
        actions: [
          TextButton(
            onPressed: () => Navigator.of(context).pop('clear'),
            child: const Text('بازکن'),
          ),
          ElevatedButton(
            onPressed: () => Navigator.of(context).pop(controller.text),
            child: const Text('قفل کن'),
          ),
        ],
      ),
    );
    controller.dispose();
    if (result == null) return;
    if (result == 'clear') {
      await _game.setOptions(clearPassword: true);
    } else if (result.trim().length >= 4) {
      await _game.setOptions(password: result.trim());
    }
  }

  /// Shows who is playing: a guest, or the signed-in account.
  Widget _accountChip(BuildContext context) {
    final session = Session.instance;
    final label = session.hasAccount
        ? 'حساب: ${session.displayName ?? 'بازیکن'}'
        : 'مهمان — برای ورود بزن';
    return GestureDetector(
      onTap: () => _openLogin(context),
      child: Container(
        padding: const EdgeInsets.symmetric(horizontal: 14, vertical: 10),
        decoration: BoxDecoration(
          color: Colors.black.withValues(alpha: 0.22),
          borderRadius: BorderRadius.circular(12),
          border: Border.all(
            color: session.hasAccount ? gold.withValues(alpha: 0.5) : Colors.white12,
          ),
        ),
        child: Row(
          children: [
            Icon(
              session.hasAccount ? Icons.verified_user_rounded : Icons.person_outline_rounded,
              size: 16,
              color: session.hasAccount ? gold : Colors.white54,
            ),
            const SizedBox(width: 8),
            Expanded(
              child: Text(
                label,
                style: TextStyle(
                  fontSize: 12,
                  color: session.hasAccount ? Colors.white : Colors.white54,
                ),
              ),
            ),
            const Icon(Icons.chevron_left_rounded, size: 16, color: Colors.white24),
          ],
        ),
      ),
    );
  }

  Future<void> _openLogin(BuildContext context) async {
    final signedIn = await Navigator.of(context).push<bool>(
      MaterialPageRoute<bool>(builder: (_) => const LoginScreen()),
    );
    if (signedIn == true) {
      // A new identity means a new seat name: reconnect with it.
      unawaited(_game.connect());
    }
  }

  Widget _menuButton({
    required IconData icon,
    required String title,
    required String subtitle,
    required VoidCallback onTap,
  }) {
    return GestureDetector(
      onTap: onTap,
      child: Container(
        padding: const EdgeInsets.symmetric(horizontal: 16, vertical: 15),
        decoration: BoxDecoration(
          borderRadius: BorderRadius.circular(18),
          gradient: const LinearGradient(
            begin: Alignment.topCenter,
            end: Alignment.bottomCenter,
            colors: [Color(0xFF5C121C), Color(0xFF34080E)],
          ),
          border: Border.all(color: gold.withValues(alpha: 0.45)),
        ),
        child: Row(
          children: [
            Icon(icon, color: gold, size: 24),
            const SizedBox(width: 14),
            Expanded(
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: [
                  Text(
                    title,
                    style: const TextStyle(
                      fontSize: 15,
                      fontWeight: FontWeight.w700,
                    ),
                  ),
                  const SizedBox(height: 3),
                  Text(
                    subtitle,
                    style: const TextStyle(
                      fontSize: 11.5,
                      color: Colors.white54,
                    ),
                  ),
                ],
              ),
            ),
            const Icon(Icons.chevron_left_rounded, color: Colors.white30),
          ],
        ),
      ),
    );
  }

  Future<void> _createRoom() async {
    var chatLocked = false;
    var voiceLocked = false;
    var liveAudio = false;
    final create = await showDialog<bool>(
      context: context,
      builder: (context) => StatefulBuilder(
        builder: (context, update) => AlertDialog(
          backgroundColor: const Color(0xFF2A0509),
          title: const Text('ساخت اتاق با دوستان'),
          scrollable: true,
          content: Column(
            mainAxisSize: MainAxisSize.min,
            children: [
              SwitchListTile(
                title: const Text('قفل گفتگوی متنی'),
                value: chatLocked,
                onChanged: (value) => update(() => chatLocked = value),
              ),
              SwitchListTile(
                title: const Text('قفل پیام صوتی'),
                value: voiceLocked,
                onChanged: (value) => update(() => voiceLocked = value),
              ),
              SwitchListTile(
                title: const Text('صدای زنده'),
                value: liveAudio,
                onChanged: (value) => update(() => liveAudio = value),
              ),
            ],
          ),
          actions: [
            TextButton(
              onPressed: () => Navigator.pop(context),
              child: const Text('انصراف'),
            ),
            ElevatedButton(
              onPressed: () => Navigator.pop(context, true),
              child: const Text('ساخت اتاق'),
            ),
          ],
        ),
      ),
    );
    if (create != true || !mounted) return;
    await _game.createRoom(
      chatLocked: chatLocked,
      voiceLocked: voiceLocked,
      liveAudio: liveAudio,
    );
  }

  Future<void> _joinWithCode(BuildContext context) async {
    final result = await showDialog<(String, String)>(
      context: context,
      builder: (context) => const _JoinDialog(),
    );
    if (result == null) return;
    await _game.joinRoom(result.$1, password: result.$2);
  }

  Future<String?> _ask(
    BuildContext context, {
    required String title,
    String hint = '',
    bool obscure = false,
    String confirm = 'تایید',
  }) {
    final controller = TextEditingController();
    return showDialog<String>(
      context: context,
      builder: (context) => AlertDialog(
        backgroundColor: const Color(0xFF2A0509),
        title: Text(title, style: const TextStyle(fontSize: 15)),
        content: TextField(
          controller: controller,
          obscureText: obscure,
          autofocus: true,
          style: const TextStyle(color: Colors.white),
          decoration: InputDecoration(hintText: hint),
          onSubmitted: (_) => Navigator.of(context).pop(controller.text),
        ),
        actions: [
          TextButton(
            onPressed: () => Navigator.of(context).pop(),
            child: const Text('انصراف'),
          ),
          ElevatedButton(
            onPressed: () => Navigator.of(context).pop(controller.text),
            child: Text(confirm),
          ),
        ],
      ),
    );
  }

  Widget _lobby(BuildContext context) {
    return CustomScrollView(
      slivers: [
        SliverFillRemaining(hasScrollBody: false, child: _lobbyContent(context)),
      ],
    );
  }

  Widget _lobbyContent(BuildContext context) {
    final code = _game.roomCode ?? '—';
    return Padding(
      padding: const EdgeInsets.symmetric(horizontal: 18, vertical: 10),
      child: Column(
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
                  'اتاق بازی',
                  textAlign: TextAlign.center,
                  style: TextStyle(
                    fontSize: 16,
                    fontWeight: FontWeight.w700,
                    color: gold,
                  ),
                ),
              ),
              const SizedBox(width: 48),
            ],
          ),
          const SizedBox(height: 6),
          GestureDetector(
            onTap: () => _copyCode(context, code),
            child: Container(
              padding: const EdgeInsets.symmetric(horizontal: 22, vertical: 14),
              decoration: BoxDecoration(
                color: const Color(0xFF2A0509),
                borderRadius: BorderRadius.circular(16),
                border: Border.all(color: gold.withValues(alpha: 0.7)),
              ),
              child: Column(
                children: [
                  const Text(
                    'کد اتاق',
                    style: TextStyle(fontSize: 11, color: Colors.white54),
                  ),
                  const SizedBox(height: 4),
                  SelectableText(
                    code,
                    style: const TextStyle(
                      fontSize: 28,
                      letterSpacing: 6,
                      fontWeight: FontWeight.w700,
                      color: gold,
                    ),
                  ),
                  const SizedBox(height: 4),
                  const Row(
                    mainAxisSize: MainAxisSize.min,
                    children: [
                      Icon(Icons.copy_rounded, size: 12, color: Colors.white38),
                      SizedBox(width: 4),
                      Text(
                        'برای کپی بزن',
                        style: TextStyle(fontSize: 10, color: Colors.white38),
                      ),
                    ],
                  ),
                ],
              ),
            ),
          ),
          const SizedBox(height: 8),
          const Text(
            'این کد را برای دوستانت بفرست تا به همین میز بیایند',
            style: TextStyle(fontSize: 11.5, color: Colors.white54),
          ),
          const SizedBox(height: 12),
          for (var seat = 0; seat < 4; seat++) _seatRow(seat),
          if (_game.isHost) ...[
            const SizedBox(height: 10),
            Row(
              children: [
                Expanded(
                  child: OutlinedButton.icon(
                    onPressed: () => _game.shuffleSeats(),
                    icon: const Icon(Icons.shuffle_rounded, size: 16),
                    label: const Text('هم‌تیمی تصادفی',
                        style: TextStyle(fontSize: 11.5)),
                  ),
                ),
                const SizedBox(width: 8),
                Expanded(
                  child: OutlinedButton.icon(
                    onPressed: () => _swapSeats(context),
                    icon: const Icon(Icons.swap_horiz_rounded, size: 16),
                    label: const Text('جابه‌جایی صندلی',
                        style: TextStyle(fontSize: 11.5)),
                  ),
                ),
              ],
            ),
          ],
          const SizedBox(height: 16),
          _roomOptions(context),
          const SizedBox(height: 6),
          Row(
            children: [
              Expanded(
                child: _OptionCard(
                  icon: _game.voiceLocked ? Icons.mic_off_outlined : Icons.mic_none,
                  label: 'پیام صوتی',
                  value: _game.voiceLocked ? 'غیرفعال' : 'فعال',
                  enabled: _game.isHost,
                  onTap: () => _game.setOptions(voiceLocked: !_game.voiceLocked),
                ),
              ),
              const SizedBox(width: 6),
              Expanded(
                child: _OptionCard(
                  icon: Icons.chat_bubble_outline_rounded,
                  label: 'گفتگوی متنی',
                  value: _game.chatLocked ? 'غیرفعال' : 'فعال',
                  enabled: _game.isHost,
                  onTap: () => _game.setOptions(chatLocked: !_game.chatLocked),
                ),
              ),
              const SizedBox(width: 6),
              Expanded(
                child: _OptionCard(
                  icon: Icons.graphic_eq_rounded,
                  label: 'صدای زنده',
                  value: _game.liveAudio ? 'فعال' : 'غیرفعال',
                  enabled: _game.isHost,
                  onTap: () => _game.setOptions(liveAudio: !_game.liveAudio),
                ),
              ),
              const SizedBox(width: 6),
              const Spacer(),
            ],
          ),
          const SizedBox(height: 12),
          const Spacer(),
          if (_game.isHost) ...[
            SizedBox(
              width: double.infinity,
              child: ElevatedButton(
                onPressed: _start,
                child: const Text('شروع بازی'),
              ),
            ),
            const Padding(
              padding: EdgeInsets.only(top: 6),
              child: Text(
                'وقتی همه آماده باشند می‌توانی شروع کنی؛ جای خالی با ربات پر می‌شود.',
                textAlign: TextAlign.center,
                style: TextStyle(fontSize: 10.5, color: Colors.white38),
              ),
            ),
          ] else
            SizedBox(
              width: double.infinity,
              child: ElevatedButton(
                onPressed: () => unawaited(
                  _game.setReady(!(_game.mySeat?.ready ?? false)),
                ),
                style: ElevatedButton.styleFrom(
                  backgroundColor:
                      (_game.mySeat?.ready ?? false) ? const Color(0xFF2F8F52) : gold,
                  foregroundColor:
                      (_game.mySeat?.ready ?? false) ? Colors.white : ink,
                ),
                child: Text(
                  (_game.mySeat?.ready ?? false) ? 'آماده‌ام ✓' : 'آماده‌ام',
                ),
              ),
            ),
          TextButton.icon(
            onPressed: _rename,
            icon: const Icon(Icons.edit_rounded, size: 15, color: Colors.white54),
            label: const Text(
              'تغییر نام',
              style: TextStyle(fontSize: 12, color: Colors.white54),
            ),
          ),
          TextButton(
            onPressed: () => Navigator.of(context).maybePop(),
            child: const Text(
              'خروج از اتاق',
              style: TextStyle(color: Colors.white38, fontSize: 12),
            ),
          ),
        ],
      ),
    );
  }

  Widget _seatRow(int seat) {
    final info = _game.lobbySeats[seat];
    final isMe = _game.seatIsMine(seat);
    final label = info == null
        ? 'جای خالی'
        : (info.isBot
            ? 'ربات'
            : (info.name.isEmpty
                ? (isMe ? 'شما' : 'بازیکن ${seat + 1}')
                : (isMe ? '${info.name} (شما)' : info.name)));
    final filled = info != null;
    final isHostSeat = seat == _game.hostSeat;
    final ready = info?.ready ?? false;

    return Container(
      margin: const EdgeInsets.symmetric(vertical: 3),
      padding: const EdgeInsets.symmetric(horizontal: 14, vertical: 10),
      decoration: BoxDecoration(
        borderRadius: BorderRadius.circular(12),
        color: filled ? const Color(0xFF1F6F45) : const Color(0xFF2A0509),
        border: Border.all(
          color: filled ? Colors.white24 : Colors.white12,
        ),
      ),
      child: Row(
        children: [
          if (filled && info.avatar.isNotEmpty)
            AvatarBadge(
              token: info.avatar,
              size: 22,
              onTap: isMe ? () => _pickAvatar(context) : null,
            )
          else
            Icon(
              filled ? Icons.person_rounded : Icons.person_outline_rounded,
              size: 16,
              color: Colors.white70,
            ),
          const SizedBox(width: 8),
          Text(
            label,
            style: TextStyle(
              fontSize: 12.5,
              color: filled ? Colors.white : Colors.white38,
            ),
          ),
          const Spacer(),
          if (isHostSeat)
            const Text(
              'میزبان',
              style: TextStyle(fontSize: 10, color: gold),
            )
          else if (filled && !(info?.isBot ?? true))
            Container(
              padding: const EdgeInsets.symmetric(horizontal: 7, vertical: 2),
              decoration: BoxDecoration(
                color: ready ? const Color(0xFF2F8F52) : const Color(0xFF3A3A3A),
                borderRadius: BorderRadius.circular(7),
              ),
              child: Text(
                ready ? 'آماده' : 'در انتظار',
                style: const TextStyle(fontSize: 9.5, color: Colors.white),
              ),
            ),
          const SizedBox(width: 6),
          Text(
            'صندلی ${seat + 1}',
            style: const TextStyle(fontSize: 10, color: Colors.white30),
          ),
        ],
      ),
    );
  }

  /// Starts the game. If somebody is not ready the host can start anyway, with
  /// bots taking the seats that are still empty — otherwise a forgetful friend
  /// blocks the table forever.
  Future<void> _start() async {
    final waiting = _game.lobbySeats
        .where((s) =>
            s != null &&
            s.kind == 'human' &&
            !s.ready &&
            s.seat != (_game.mySeat?.seat ?? -1))
        .toList();
    if (waiting.isEmpty) {
      await _game.startRoom();
      return;
    }

    final force = await showDialog<bool>(
      context: context,
      builder: (context) => AlertDialog(
        backgroundColor: const Color(0xFF2A0509),
        title: const Text('شروع بازی', style: TextStyle(fontSize: 15)),
        content: Text(
          '${waiting.length} بازیکن هنوز آماده نشده‌اند. با ربات شروع شود؟',
          style: const TextStyle(fontSize: 13, height: 1.7),
        ),
        actions: [
          TextButton(
            onPressed: () => Navigator.of(context).pop(false),
            child: const Text('صبر می‌کنم'),
          ),
          ElevatedButton(
            onPressed: () => Navigator.of(context).pop(true),
            child: const Text('شروع با ربات'),
          ),
        ],
      ),
    );
    if (force == true) await _game.startRoom(force: true);
  }

  Future<void> _rename() async {
    final controller = TextEditingController(text: _game.mySeat?.name ?? '');
    final name = await showDialog<String>(
      context: context,
      builder: (context) => AlertDialog(
        backgroundColor: const Color(0xFF2A0509),
        title: const Text('تغییر نام', style: TextStyle(fontSize: 15)),
        content: TextField(
          controller: controller,
          autofocus: true,
          maxLength: 24,
          style: const TextStyle(color: Colors.white),
          decoration: const InputDecoration(hintText: 'نام نمایشی'),
        ),
        actions: [
          TextButton(
            onPressed: () => Navigator.of(context).pop(),
            child: const Text('انصراف'),
          ),
          ElevatedButton(
            onPressed: () => Navigator.of(context).pop(controller.text),
            child: const Text('ذخیره'),
          ),
        ],
      ),
    );
    if (name != null) await _game.rename(name);
  }

  Future<void> _copyCode(BuildContext context, String code) async {
    final copied = await copyText(code);
    if (!context.mounted) return;
    ScaffoldMessenger.of(context).showSnackBar(
      SnackBar(
        content: Text(
          copied ? 'کد اتاق کپی شد' : 'کپی خودکار ممکن نشد؛ کد را دستی انتخاب کن',
        ),
        duration: const Duration(seconds: 2),
      ),
    );
  }

  Widget _leaveButton(BuildContext context) {
    return SizedBox(
      width: 210,
      child: OutlinedButton(
        onPressed: () => Navigator.of(context).maybePop(),
        child: const Text('بازگشت'),
      ),
    );
  }

  Widget _centered({
    required IconData icon,
    required String title,
    required String subtitle,
    required Widget action,
  }) {
    return Center(
      child: Container(
        margin: const EdgeInsets.symmetric(horizontal: 26),
        padding: const EdgeInsets.symmetric(horizontal: 22, vertical: 26),
        decoration: BoxDecoration(
          color: Colors.black.withValues(alpha: 0.28),
          borderRadius: BorderRadius.circular(22),
          border: Border.all(color: gold.withValues(alpha: 0.3)),
        ),
        child: Column(
          mainAxisSize: MainAxisSize.min,
          children: [
            Icon(icon, size: 42, color: gold),
            const SizedBox(height: 12),
            Text(
              title,
              textAlign: TextAlign.center,
              style: const TextStyle(fontSize: 17, fontWeight: FontWeight.w700),
            ),
            const SizedBox(height: 6),
            Text(
              subtitle,
              textAlign: TextAlign.center,
              style: const TextStyle(fontSize: 12, color: Colors.white54),
            ),
            const SizedBox(height: 18),
            action,
          ],
        ),
      ),
    );
  }
}

/// Lets the player correct the server address. A phone cannot reach the
/// emulator's loopback address, so this has to be fixable inside the app.
/// One room option: an icon, a label and the current value.
class _OptionCard extends StatelessWidget {
  const _OptionCard({
    required this.icon,
    required this.label,
    required this.value,
    required this.enabled,
    required this.onTap,
  });

  final IconData icon;
  final String label;
  final String value;
  final bool enabled;
  final VoidCallback onTap;

  @override
  Widget build(BuildContext context) {
    final shade = enabled ? Colors.white : Colors.white38;
    return InkWell(
      onTap: enabled ? onTap : null,
      borderRadius: BorderRadius.circular(12),
      child: Container(
        padding: const EdgeInsets.symmetric(horizontal: 8, vertical: 9),
        decoration: BoxDecoration(
          color: Colors.black.withValues(alpha: 0.22),
          borderRadius: BorderRadius.circular(12),
          border: Border.all(
            color: enabled ? gold.withValues(alpha: 0.35) : Colors.white12,
          ),
        ),
        child: Column(
          children: [
            Icon(icon, size: 15, color: shade),
            const SizedBox(height: 3),
            Text(label, style: TextStyle(fontSize: 9.5, color: shade)),
            const SizedBox(height: 2),
            Text(
              value,
              style: TextStyle(
                fontSize: 11.5,
                fontWeight: FontWeight.w700,
                color: enabled ? gold : Colors.white38,
              ),
            ),
          ],
        ),
      ),
    );
  }
}

class _ServerFix extends StatefulWidget {
  const _ServerFix({required this.initial, required this.onRetry});

  final String initial;
  final VoidCallback onRetry;

  @override
  State<_ServerFix> createState() => _ServerFixState();
}

class _ServerFixState extends State<_ServerFix> {
  late final TextEditingController _controller =
      TextEditingController(text: widget.initial);
  bool _saving = false;

  @override
  void dispose() {
    _controller.dispose();
    super.dispose();
  }

  Future<void> _save() async {
    setState(() => _saving = true);
    await saveApiBase(_controller.text);
    if (!mounted) return;
    setState(() => _saving = false);
    widget.onRetry();
  }

  @override
  Widget build(BuildContext context) {
    return Column(
      children: [
        const Text(
          'نشانی سرور',
          style: TextStyle(fontSize: 11, color: Colors.white54),
        ),
        TextField(
          controller: _controller,
          textDirection: TextDirection.ltr,
          textAlign: TextAlign.center,
          keyboardType: TextInputType.url,
          style: const TextStyle(color: Colors.white, fontSize: 12.5),
          decoration: const InputDecoration(
            hintText: '192.168.1.10:8080',
            isDense: true,
          ),
        ),
        const SizedBox(height: 10),
        SizedBox(
          width: 230,
          child: ElevatedButton(
            onPressed: _saving ? null : _save,
            child: Text(_saving ? '…' : 'ذخیره و تلاش دوباره'),
          ),
        ),
      ],
    );
  }
}

/// Code plus optional password, returned together.
class _JoinDialog extends StatefulWidget {
  const _JoinDialog();

  @override
  State<_JoinDialog> createState() => _JoinDialogState();
}

class _JoinDialogState extends State<_JoinDialog> {
  final _code = TextEditingController();
  final _password = TextEditingController();

  @override
  void dispose() {
    _code.dispose();
    _password.dispose();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    return AlertDialog(
      backgroundColor: const Color(0xFF2A0509),
      title: const Text('ورود با کد اتاق', style: TextStyle(fontSize: 15)),
      content: Column(
        mainAxisSize: MainAxisSize.min,
        children: [
          TextField(
            controller: _code,
            autofocus: true,
            textCapitalization: TextCapitalization.characters,
            style: const TextStyle(
              color: Colors.white,
              letterSpacing: 4,
              fontSize: 18,
            ),
            decoration: const InputDecoration(
              labelText: 'کد اتاق',
              hintText: 'مثلاً AB12CD',
            ),
          ),
          const SizedBox(height: 10),
          TextField(
            controller: _password,
            obscureText: true,
            style: const TextStyle(color: Colors.white),
            decoration: const InputDecoration(
              labelText: 'رمز (اگر دارد)',
            ),
          ),
        ],
      ),
      actions: [
        TextButton(
          onPressed: () => Navigator.of(context).pop(),
          child: const Text('انصراف'),
        ),
        ElevatedButton(
          onPressed: () {
            final code = _code.text.trim();
            if (code.isEmpty) return;
            Navigator.of(context).pop((code, _password.text));
          },
          child: const Text('ورود'),
        ),
      ],
    );
  }
}
