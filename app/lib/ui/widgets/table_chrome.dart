import 'package:flutter/material.dart';

import '../../game/card_theme.dart';
import 'playing_card.dart';
import '../avatars.dart';

/// The ornate table from the reference app: a dark wooden frame, a gold rim and
/// the green felt inside it.
class FeltTable extends StatelessWidget {
  const FeltTable({super.key, required this.child});

  final Widget child;

  @override
  Widget build(BuildContext context) {
    return Container(
      margin: const EdgeInsets.symmetric(horizontal: 8, vertical: 4),
      padding: const EdgeInsets.all(7),
      decoration: BoxDecoration(
        borderRadius: BorderRadius.circular(30),
        gradient: const LinearGradient(
          begin: Alignment.topCenter,
          end: Alignment.bottomCenter,
          colors: [Color(0xFF4E0D16), Color(0xFF2A0509)],
        ),
        border: Border.all(color: const Color(0xFF7B1019), width: 2),
        boxShadow: [
          BoxShadow(
            color: Colors.black.withValues(alpha: 0.45),
            blurRadius: 18,
            offset: const Offset(0, 8),
          ),
        ],
      ),
      child: Container(
        decoration: BoxDecoration(
          borderRadius: BorderRadius.circular(24),
          border: Border.all(color: const Color(0xFFD8B44A), width: 2.2),
        ),
        padding: const EdgeInsets.all(2),
        child: Container(
          decoration: BoxDecoration(
            borderRadius: BorderRadius.circular(22),
            gradient: const RadialGradient(
              center: Alignment(0, -0.25),
              radius: 1.05,
              colors: [Color(0xFF2F8F52), Color(0xFF175A34), Color(0xFF0E3D23)],
              stops: [0.0, 0.62, 1.0],
            ),
          ),
          child: ClipRRect(
            borderRadius: BorderRadius.circular(20),
            child: child,
          ),
        ),
      ),
    );
  }
}

/// A player's plate: avatar, name, coins and remaining cards, drawn like the
/// name plates on a real table.
class SeatPlate extends StatelessWidget {
  const SeatPlate({
    super.key,
    required this.name,
    required this.cards,
    required this.isBot,
    this.isHakem = false,
    this.isPartner = false,
    this.takenOver = false,
    this.auto = false,
    this.secondsLeft,
    this.avatar = '',
    this.theme = classicTheme,
    this.compact = false,
  });

  final String name;
  final int cards;
  final bool isBot;
  final bool isHakem;
  final bool isPartner;
  final bool takenOver;
  /// The bot played this seat's turn because the player did not.
  final bool auto;

  /// Countdown for the seat that owes a move; null when it is not their turn.
  final int? secondsLeft;

  /// Avatar token for a human seat.
  final String avatar;
  final CardThemeDef theme;
  final bool compact;

  @override
  Widget build(BuildContext context) {
    final accent = isPartner ? const Color(0xFFD8B44A) : Colors.white70;

    return Container(
      padding: EdgeInsets.symmetric(
        horizontal: compact ? 6 : 9,
        vertical: compact ? 4 : 6,
      ),
      decoration: BoxDecoration(
        borderRadius: BorderRadius.circular(14),
        gradient: const LinearGradient(
          begin: Alignment.topCenter,
          end: Alignment.bottomCenter,
          colors: [Color(0xFF5C121C), Color(0xFF3A0A11)],
        ),
        border: Border.all(
          color: accent.withValues(alpha: isPartner ? 0.85 : 0.35),
          width: isPartner ? 1.6 : 1,
        ),
        boxShadow: [
          BoxShadow(
            color: Colors.black.withValues(alpha: 0.35),
            blurRadius: 6,
            offset: const Offset(0, 2),
          ),
        ],
      ),
      child: Column(
        mainAxisSize: MainAxisSize.min,
        children: [
          Row(
            mainAxisSize: MainAxisSize.min,
            children: [
              if (isHakem)
                const Padding(
                  padding: EdgeInsetsDirectional.only(end: 3),
                  child: Icon(
                    Icons.workspace_premium_rounded,
                    size: 14,
                    color: Color(0xFFD8B44A),
                  ),
                ),
              Flexible(
                child: Text(
                  name,
                  maxLines: 1,
                  overflow: TextOverflow.ellipsis,
                  style: TextStyle(
                    fontSize: compact ? 10 : 11.5,
                    fontWeight: FontWeight.w700,
                    color: accent,
                  ),
                ),
              ),
            ],
          ),
          const SizedBox(height: 3),
          Row(
            mainAxisSize: MainAxisSize.min,
            children: [
              FanOfBacks(size: compact ? 11 : 13, theme: theme),
              const SizedBox(width: 4),
              if (avatar.isNotEmpty)
                AvatarBadge(token: avatar, size: compact ? 14 : 16)
              else
                Icon(
                  isBot ? Icons.smart_toy_rounded : Icons.person_rounded,
                  size: 12,
                  color: isBot ? Colors.white38 : const Color(0xFF7FD1A0),
                ),
              const SizedBox(width: 3),
              if (auto)
                const Padding(
                  padding: EdgeInsetsDirectional.only(end: 2),
                  child: Icon(
                    Icons.smart_toy_rounded,
                    size: 11,
                    color: Color(0xFFE8A0BF),
                  ),
                ),
              if (secondsLeft != null)
                Padding(
                  padding: const EdgeInsetsDirectional.only(end: 3),
                  child: Text(
                    '$secondsLeft',
                    style: TextStyle(
                      fontSize: compact ? 9.5 : 10.5,
                      fontWeight: FontWeight.w700,
                      color: secondsLeft! <= 5
                          ? const Color(0xFFF28B82)
                          : const Color(0xFFD8B44A),
                    ),
                  ),
                ),
              Text(
                takenOver ? '$cards ⟳' : '$cards',
                style: TextStyle(
                  fontSize: compact ? 9.5 : 10.5,
                  color: Colors.white70,
                  fontWeight: FontWeight.w600,
                ),
              ),
            ],
          ),
        ],
      ),
    );
  }
}
