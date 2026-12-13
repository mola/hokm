import 'package:flutter/material.dart';

import '../net/api.dart';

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

/// An uploaded portrait: the token is "u" + the server's id.
bool isUploadedAvatar(String? token) =>
    token != null && RegExp(r'^u[a-z0-9]{12}$').hasMatch(token);

/// Portrait avatars cropped from the two provided sheets: f01…f12 (fantasy
/// heroes) and g01…g12 (glamour).
final RegExp _assetToken = RegExp(r'^[fg]\d{2}$');

String? avatarAsset(String? token) {
  if (token == null || !_assetToken.hasMatch(token)) return null;
  return 'assets/avatars/$token.png';
}

/// Every picture the picker offers, portraits first.
const List<String> avatarPortraits = [
  'f01', 'f02', 'f03', 'f04', 'f05', 'f06', 'f07', 'f08', 'f09', 'f10', 'f11', 'f12',
  'g01', 'g02', 'g03', 'g04', 'g05', 'g06', 'g07', 'g08', 'g09', 'g10', 'g11', 'g12',
];

/// The gold ring every portrait sits in.
Widget _framed(double size, Widget child, VoidCallback? onTap) {
  final box = Container(
    width: size,
    height: size,
    decoration: BoxDecoration(
      shape: BoxShape.circle,
      border: Border.all(
        color: const Color(0xFFD8B44A).withValues(alpha: 0.7),
        width: size >= 34 ? 1.6 : 1.2,
      ),
    ),
    child: ClipOval(child: child),
  );
  if (onTap == null) return box;
  return GestureDetector(onTap: onTap, child: box);
}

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
    final asset = avatarAsset(token);
    if (isUploadedAvatar(token)) {
      final id = token!.substring(1);
      return _framed(
        size,
        FutureBuilder<String>(
          future: resolveApiBase(),
          builder: (context, base) => Image.network(
            '${base.data ?? defaultApiBase}/v1/avatar/$id',
            width: size,
            height: size,
            fit: BoxFit.cover,
            errorBuilder: (_, __, ___) =>
                Icon(Icons.person_rounded, size: size * 0.6, color: Colors.white70),
          ),
        ),
        onTap,
      );
    }
    if (asset != null) {
      final picture = ClipOval(
        child: Image.asset(
          asset,
          width: size,
          height: size,
          fit: BoxFit.cover,
          filterQuality: FilterQuality.medium,
        ),
      );
      return _framed(size, picture, onTap);
    }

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
