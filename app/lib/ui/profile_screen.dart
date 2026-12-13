import 'dart:async';

import 'package:flutter/material.dart';
import 'package:image_picker/image_picker.dart';

import '../net/profile.dart';
import '../net/session.dart';
import 'app_theme.dart';
import 'avatars.dart';
import 'login_screen.dart';

/// The account as a page of its own: a large portrait, the name (unique, so
/// players are recognisable), every picture to choose from, and the way out.
class ProfileScreen extends StatefulWidget {
  const ProfileScreen({super.key});

  @override
  State<ProfileScreen> createState() => _ProfileScreenState();
}

class _ProfileScreenState extends State<ProfileScreen> {
  late final TextEditingController _name =
      TextEditingController(text: Session.instance.displayName ?? '');
  String? _error;
  bool _saving = false;
  bool _uploading = false;

  @override
  void initState() {
    super.initState();
    unawaited(Session.instance.load());
  }

  @override
  void dispose() {
    _name.dispose();
    super.dispose();
  }

  Future<void> _saveName() async {
    setState(() {
      _saving = true;
      _error = null;
    });
    final error = await Profile.instance.saveName(_name.text);
    if (!mounted) return;
    setState(() {
      _saving = false;
      _error = error;
    });
    if (error == null) {
      ScaffoldMessenger.of(context).showSnackBar(
        const SnackBar(content: Text('نام ذخیره شد')),
      );
    }
  }

  Future<void> _pick(ImageSource source) async {
    setState(() => _uploading = true);
    final token = await Profile.instance.photo(source);
    if (!mounted) return;
    setState(() => _uploading = false);
    if (token == null) {
      ScaffoldMessenger.of(context).showSnackBar(
        const SnackBar(content: Text('تصویری انتخاب نشد')),
      );
    }
  }

  void _choose(String token) {
    unawaited(Profile.instance.save(token));
    setState(() {});
  }

  @override
  Widget build(BuildContext context) {
    return Scaffold(
      body: Container(
        decoration: feltBackground,
        child: SafeArea(
          child: AnimatedBuilder(
            animation: Session.instance,
            builder: (context, _) {
              final session = Session.instance;
              return Column(
                crossAxisAlignment: CrossAxisAlignment.stretch,
                children: [
                  Row(
                    children: [
                      IconButton(
                        onPressed: () => Navigator.of(context).maybePop(),
                        icon: const Icon(Icons.arrow_forward_rounded,
                            color: Colors.white70),
                      ),
                      const Expanded(
                        child: Text(
                          'پروفایل',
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
                  Expanded(
                    child: ListView(
                      padding: const EdgeInsets.fromLTRB(20, 4, 20, 24),
                      children: [
                        Center(
                          child: Column(
                            children: [
                              AvatarBadge(token: session.avatar, size: 108),
                              const SizedBox(height: 8),
                              Text(
                                session.hasAccount
                                    ? (session.displayName ?? 'بازیکن')
                                    : 'مهمان',
                                style: const TextStyle(
                                  fontSize: 16,
                                  fontWeight: FontWeight.w700,
                                  color: Colors.white,
                                ),
                              ),
                              if (session.hasAccount)
                                Text(
                                  'دوست کد: ${session.friendCode ?? '—'}',
                                  style: const TextStyle(
                                      fontSize: 10.5, color: Colors.white38),
                                ),
                            ],
                          ),
                        ),
                        const SizedBox(height: 20),
                        if (session.hasAccount) ...[
                          TextField(
                            controller: _name,
                            maxLength: 24,
                            textAlign: TextAlign.center,
                            style: const TextStyle(
                                color: Colors.white, fontSize: 16),
                            decoration: const InputDecoration(
                              labelText: 'نام نمایشی (یکتا)',
                              counterText: '',
                              helperText: 'همین نام را بازیکنان روی میز می‌بینند',
                              helperStyle: TextStyle(fontSize: 10),
                            ),
                            onSubmitted: (_) => _saveName(),
                          ),
                          if (_error != null)
                            Padding(
                              padding: const EdgeInsets.only(top: 6),
                              child: Text(
                                _error!,
                                textAlign: TextAlign.center,
                                style: const TextStyle(
                                    fontSize: 11.5, color: Color(0xFFF28B82)),
                              ),
                            ),
                          const SizedBox(height: 8),
                          ElevatedButton(
                            onPressed: _saving ? null : _saveName,
                            child: Text(_saving ? '…' : 'ذخیره نام'),
                          ),
                          const SizedBox(height: 18),
                        ] else
                          ElevatedButton(
                            onPressed: () async {
                              await Navigator.of(context).push<bool>(
                                MaterialPageRoute<bool>(
                                    builder: (_) => const LoginScreen()),
                              );
                              if (mounted) setState(() {});
                            },
                            child: const Text('ورود / ثبت‌نام با شماره موبایل'),
                          ),
                        const Text(
                          'تصویر پروفایل',
                          style: TextStyle(fontSize: 12, color: Colors.white54),
                        ),
                        const SizedBox(height: 8),
                        Wrap(
                          spacing: 8,
                          runSpacing: 8,
                          children: [
                            for (final token in avatarPortraits)
                              _choice(token, session.avatar == token),
                            for (final entry in avatarEmoji.entries)
                              _choice(entry.key, session.avatar == entry.key),
                          ],
                        ),
                        const SizedBox(height: 16),
                        Row(
                          children: [
                            Expanded(
                              child: OutlinedButton.icon(
                                onPressed: _uploading
                                    ? null
                                    : () => _pick(ImageSource.gallery),
                                icon: const Icon(Icons.photo_library_rounded,
                                    size: 18),
                                label: const Text('از گالری',
                                    style: TextStyle(fontSize: 12)),
                              ),
                            ),
                            const SizedBox(width: 8),
                            Expanded(
                              child: OutlinedButton.icon(
                                onPressed: _uploading
                                    ? null
                                    : () => _pick(ImageSource.camera),
                                icon: const Icon(Icons.photo_camera_rounded,
                                    size: 18),
                                label: const Text('دوربین',
                                    style: TextStyle(fontSize: 12)),
                              ),
                            ),
                          ],
                        ),
                        if (session.hasAccount) ...[
                          const SizedBox(height: 22),
                          TextButton(
                            onPressed: () async {
                              await Session.instance.clear();
                              if (context.mounted) Navigator.of(context).maybePop();
                            },
                            child: const Text(
                              'خروج از حساب',
                              style: TextStyle(
                                  fontSize: 12, color: Color(0xFFF28B82)),
                            ),
                          ),
                        ],
                      ],
                    ),
                  ),
                ],
              );
            },
          ),
        ),
      ),
    );
  }

  Widget _choice(String token, bool selected) {
    return GestureDetector(
      onTap: () => _choose(token),
      child: Container(
        padding: const EdgeInsets.all(2),
        decoration: BoxDecoration(
          shape: BoxShape.circle,
          border: Border.all(
            color: selected ? gold : Colors.transparent,
            width: 2,
          ),
        ),
        child: AvatarBadge(token: token, size: 48),
      ),
    );
  }
}
