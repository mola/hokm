import 'package:flutter/material.dart';

/// The avatars the server accepts. Tokens travel on the wire; the picture is
/// chosen here so a bad token can never inject text into someone's seat.
const Map<String, String> avatarEmoji = {
  'fox': '🦊',
  'wolf': '🐺',
  'lion': '🦁',
  'tiger': '🐯',
  'panda': '🐼',
  'owl': '🦉',
  'frog': '🐸',
  'eagle': '🦅',
  'octopus': '🐙',
  'dragon': '🐲',
  'crown': '👑',
  'bolt': '⚡',
};

String avatarGlyph(String? token) => avatarEmoji[token] ?? '';

/// A round avatar badge. Falls back to the person icon when nothing is chosen.
class AvatarBadge extends StatelessWidget {
  const AvatarBadge({
    super.key,
    required this.token,
    this.size = 26,
    this.onTap,
  });

  final String? token;
  final double size;
  final VoidCallback? onTap;

  @override
  Widget build(BuildContext context) {
    final glyph = avatarGlyph(token);
    final child = Container(
      width: size,
      height: size,
      alignment: Alignment.center,
      decoration: BoxDecoration(
        shape: BoxShape.circle,
        color: const Color(0xFF3A0A11),
        border: Border.all(color: const Color(0xFFD8B44A).withValues(alpha: 0.55)),
      ),
      child: glyph.isEmpty
          ? Icon(Icons.person_rounded, size: size * 0.6, color: Colors.white70)
          : Text(glyph, style: TextStyle(fontSize: size * 0.55, height: 1)),
    );
    if (onTap == null) return child;
    return GestureDetector(onTap: onTap, child: child);
  }
}
