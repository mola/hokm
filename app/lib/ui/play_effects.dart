import 'dart:math' as math;
import 'dart:math';

import 'package:flutter/material.dart';

import 'app_theme.dart';

/// A shout a player can attach to the card they are about to play.
enum PlayEffect {
  laugh('😂', 'هاهاها!'),
  cheer('🙋', 'هیییی!'),
  hooray('🎉', 'هورااا!'),
  wow('😲', 'واااو!');

  const PlayEffect(this.emoji, this.caption);

  final String emoji;

  /// What the table says, and what the other players read in the chat.
  final String caption;
}

/// Every shout in `assets/sounds/`. A play gets a random one, so the same
/// choice does not sound the same twice in a row.
const List<String> shoutClips = [
  'hahaha', 'hey', 'hooray', 'wow', 'yeah', 'yesss', 'bravo',
];

/// Picks a shout clip, never [last].
String randomShoutClips(Random random, {String? last}) {
  final pool = shoutClips.where((clip) => clip != last).toList();
  return pool[random.nextInt(pool.length)];
}

/// The row of shouts above the hand. Tapping one arms it; the next card that
/// is played lands with it.
class EffectBar extends StatelessWidget {
  const EffectBar({
    super.key,
    required this.selected,
    required this.onPick,
    this.onCancel,
  });

  final PlayEffect? selected;
  final ValueChanged<PlayEffect?> onPick;
  final VoidCallback? onCancel;

  @override
  Widget build(BuildContext context) {
    return SizedBox(
      height: 46,
      child: ListView(
        scrollDirection: Axis.horizontal,
        padding: const EdgeInsets.symmetric(horizontal: 12),
        children: [
          for (final effect in PlayEffect.values)
            Padding(
              padding: const EdgeInsets.symmetric(horizontal: 4),
              child: ChoiceChip(
                selected: selected == effect,
                onSelected: (on) => onPick(on ? effect : null),
                avatar: Text(effect.emoji, style: const TextStyle(fontSize: 15)),
                label: Text(
                  effect.caption,
                  style: TextStyle(
                    fontSize: 12.5,
                    fontWeight: FontWeight.w700,
                    color: selected == effect ? ink : Colors.white,
                  ),
                ),
                selectedColor: gold,
                backgroundColor: Colors.black.withValues(alpha: 0.4),
                side: BorderSide(
                  color: selected == effect
                      ? Colors.white
                      : gold.withValues(alpha: 0.5),
                ),
                showCheckmark: false,
              ),
            ),
        ],
      ),
    );
  }
}

/// Jolts the table once per [tick], then settles.
class TableShake extends StatelessWidget {
  const TableShake({
    super.key,
    required this.tick,
    required this.child,
  });

  final int tick;
  final Widget child;

  @override
  Widget build(BuildContext context) {
    return TweenAnimationBuilder<double>(
      key: ValueKey(tick),
      tween: Tween(begin: 0, end: 1),
      duration: const Duration(milliseconds: 520),
      curve: Curves.linear,
      builder: (context, t, child) {
        final decay = (1 - t) * (1 - t);
        final jolt = tick == 0 ? 0.0 : math.sin(t * 34) * 9 * decay;
        return Transform.translate(
          offset: Offset(jolt, jolt * 0.6),
          child: child,
        );
      },
      child: child,
    );
  }
}

/// The shout in words, bursting over the table for a moment.
class ShoutBubble extends StatelessWidget {
  const ShoutBubble({super.key, required this.effect});

  final PlayEffect effect;

  @override
  Widget build(BuildContext context) {
    return TweenAnimationBuilder<double>(
      tween: Tween(begin: 0, end: 1),
      duration: const Duration(milliseconds: 260),
      curve: Curves.elasticOut,
      builder: (context, t, child) => Transform.scale(
        scale: 0.4 + 0.6 * t,
        child: child,
      ),
      child: Container(
        padding: const EdgeInsets.symmetric(horizontal: 16, vertical: 8),
        decoration: BoxDecoration(
          color: const Color(0xF22A0509),
          borderRadius: BorderRadius.circular(22),
          border: Border.all(color: gold, width: 1.5),
          boxShadow: const [
            BoxShadow(color: Color(0x99000000), blurRadius: 16),
          ],
        ),
        child: Text(
          '${effect.emoji} ${effect.caption}',
          style: const TextStyle(
            fontSize: 19,
            fontWeight: FontWeight.w800,
            color: gold,
          ),
        ),
      ),
    );
  }
}
