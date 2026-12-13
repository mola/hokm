import 'dart:math' as math;

import 'package:flutter/material.dart';

import '../../game/card_theme.dart';

/// Helpers for the engine's two-character card codes ("S10" is written "ST").
class CardCode {
  static String suit(String card) => card.isEmpty ? '?' : card.substring(0, 1);

  static String rank(String card) => card.length > 1 ? card.substring(1) : '';

  static String rankLabel(String card) {
    final r = rank(card);
    return r == 'T' ? '10' : r;
  }

  static String suitSymbol(String suit) => switch (suit) {
        'C' => '♣',
        'D' => '♦',
        'H' => '♥',
        'S' => '♠',
        _ => '?',
      };

  static String suitOfCard(String card) => suitSymbol(suit(card));

  static bool isRed(String card) => suit(card) == 'H' || suit(card) == 'D';

  /// Suit names as Iranian players say them: پیک ♠، دل ♥، خشت ♦، خاج ♣.
  static String suitPersian(String suit) => switch (suit) {
        'C' => 'خاج',
        'D' => 'خشت',
        'H' => 'دل',
        'S' => 'پیک',
        _ => '—',
      };

  static const Map<String, String> suitNames = {
    'S': 'پیک',
    'H': 'دل',
    'D': 'خشت',
    'C': 'خاج',
  };
}

const Color cardRed = Color(0xFFC0392B);

/// One playing card, drawn from the selected theme.
class PlayingCard extends StatelessWidget {
  const PlayingCard({
    super.key,
    required this.code,
    this.width = 56,
    this.dimmed = false,
    this.highlighted = false,
    this.onTap,
    this.theme = classicTheme,
    this.faceDown = false,
  });

  final String code;
  final double width;
  final bool dimmed;
  final bool highlighted;
  final VoidCallback? onTap;
  final CardThemeDef theme;
  final bool faceDown;

  @override
  Widget build(BuildContext context) {
    final height = width * 1.45;
    final face = Container(
      width: width,
      height: height,
      decoration: BoxDecoration(
        color: faceDown ? null : theme.faceTint,
        gradient: faceDown
            ? LinearGradient(
                begin: Alignment.topLeft,
                end: Alignment.bottomRight,
                colors: [
                  theme.backBase,
                  Color.lerp(theme.backBase, Colors.black, 0.35)!,
                ],
              )
            : null,
        borderRadius: BorderRadius.circular(width * 0.13),
        border: Border.all(
          color: highlighted ? const Color(0xFFD8B44A) : Colors.black26,
          width: highlighted ? 2.6 : 1,
        ),
        boxShadow: [
          BoxShadow(
            color: Colors.black.withValues(alpha: 0.4),
            blurRadius: highlighted ? 10 : 6,
            offset: const Offset(0, 3),
          ),
        ],
      ),
      child: faceDown ? _back(width) : _face(width),
    );

    return Opacity(
      opacity: dimmed ? 0.45 : 1,
      child: GestureDetector(onTap: onTap, child: face),
    );
  }

  Widget _face(double width) {
    final red = CardCode.isRed(code);
    final color = red ? cardRed : theme.ink;

    return Directionality(
      textDirection: TextDirection.ltr,
      child: Stack(
        children: [
          Positioned(
            top: width * 0.07,
            left: width * 0.09,
            child: _corner(width, color),
          ),
          Center(
            child: Text(
              CardCode.suitOfCard(code),
              style: TextStyle(fontSize: width * 0.5, color: color),
            ),
          ),
          Positioned(
            bottom: width * 0.07,
            right: width * 0.09,
            child: Transform.rotate(angle: math.pi, child: _corner(width, color)),
          ),
        ],
      ),
    );
  }

  Widget _corner(double width, Color color) {
    return Column(
      crossAxisAlignment: CrossAxisAlignment.center,
      children: [
        Text(
          CardCode.rankLabel(code),
          style: TextStyle(
            fontFamily: 'Vazirmatn',
            fontSize: width * 0.27,
            height: 1,
            fontWeight: FontWeight.w700,
            color: color,
          ),
        ),
        Text(
          CardCode.suitOfCard(code),
          style: TextStyle(fontSize: width * 0.22, height: 1.1, color: color),
        ),
      ],
    );
  }

  Widget _back(double width) {
    return Padding(
      padding: EdgeInsets.all(width * 0.09),
      child: Container(
        decoration: BoxDecoration(
          borderRadius: BorderRadius.circular(width * 0.08),
          border: Border.all(color: theme.backAccent, width: 1.2),
        ),
        child: ClipRRect(
          borderRadius: BorderRadius.circular(width * 0.06),
          child: CustomPaint(
            painter: _BackPainter(style: theme.back, accent: theme.backAccent),
            // The glamour back IS the emblem; a disc on top would hide the heart.
            child: theme.back == CardBackStyle.glamour
                ? const SizedBox.expand()
                : Center(
              child: Container(
                width: width * 0.3,
                height: width * 0.3,
                decoration: BoxDecoration(
                  shape: BoxShape.circle,
                  color: theme.backBase,
                  border: Border.all(color: theme.backAccent, width: 1.4),
                ),
                child: Icon(
                  Icons.filter_vintage,
                  size: width * 0.17,
                  color: theme.backAccent,
                ),
              ),
            ),
          ),
        ),
      ),
    );
  }
}

class _BackPainter extends CustomPainter {
  _BackPainter({required this.style, required this.accent});

  final CardBackStyle style;
  final Color accent;

  @override
  void paint(Canvas canvas, Size size) {
    final paint = Paint()
      ..color = accent.withValues(alpha: 0.35)
      ..strokeWidth = 0.9
      ..style = PaintingStyle.stroke;

    switch (style) {
      case CardBackStyle.classic:
        canvas.drawRect(
          Rect.fromLTWH(3, 3, size.width - 6, size.height - 6),
          paint,
        );
      case CardBackStyle.lattice:
        for (double d = -size.height; d < size.width; d += 7) {
          canvas.drawLine(
            Offset(d, 0),
            Offset(d + size.height, size.height),
            paint,
          );
        }
      case CardBackStyle.moon:
        canvas.drawCircle(
          Offset(size.width / 2, size.height / 2),
          size.width * 0.34,
          paint,
        );
        canvas.drawCircle(
          Offset(size.width / 2, size.height / 2),
          size.width * 0.22,
          paint,
        );
      case CardBackStyle.wizard:
        final path = Path();
        for (var i = 0; i < 5; i++) {
          final angle = -math.pi / 2 + i * 2 * math.pi / 5;
          final r = size.width * 0.4;
          final p = Offset(
            size.width / 2 + r * math.cos(angle),
            size.height / 2 + r * math.sin(angle),
          );
          i == 0 ? path.moveTo(p.dx, p.dy) : path.lineTo(p.dx, p.dy);
        }
        path.close();
        canvas.drawPath(path, paint);
      case CardBackStyle.western:
        for (var i = 1; i < 4; i++) {
          final y = size.height * i / 4;
          canvas.drawLine(Offset(4, y), Offset(size.width - 4, y), paint);
        }
      case CardBackStyle.glamour:
        // Black silk with a rose-gold heart and two sparkles.
        final heart = Paint()
          ..color = accent.withValues(alpha: 0.75)
          ..strokeWidth = 1.4
          ..style = PaintingStyle.stroke;
        final cx = size.width / 2;
        final cy = size.height * 0.46;
        final r = size.width * 0.27;
        final path = Path()
          ..moveTo(cx, cy + r * 0.9)
          ..cubicTo(cx - r * 1.5, cy - r * 0.15, cx - r * 0.5,
              cy - r * 1.3, cx, cy - r * 0.45)
          ..cubicTo(cx + r * 0.5, cy - r * 1.3, cx + r * 1.5, cy - r * 0.15,
              cx, cy + r * 0.9);
        canvas.drawPath(path, heart);
        for (final spark in [Offset(cx - r, cy + r), Offset(cx + r, cy - r)]) {
          canvas.drawLine(spark.translate(-2.5, 0), spark.translate(2.5, 0), heart);
          canvas.drawLine(spark.translate(0, -2.5), spark.translate(0, 2.5), heart);
        }
    }
  }

  @override
  bool shouldRepaint(_BackPainter old) =>
      old.style != style || old.accent != accent;
}

/// A card that flies in and lands on the table.
///
/// [from] is where it comes from (the owner's side), so the movement points at
/// the seat that played it. The scale overshoot gives the slap as it lands.
class AnimatedTrickCard extends StatelessWidget {
  const AnimatedTrickCard({
    super.key,
    required this.code,
    required this.width,
    required this.from,
    this.winner = false,
    this.slam = false,
    this.theme = classicTheme,
  });

  final String code;
  final double width;
  final Offset from;
  final bool winner;

  /// Lands hard and from close up, with a shout attached to the play.
  final bool slam;
  final CardThemeDef theme;

  @override
  Widget build(BuildContext context) {
    return TweenAnimationBuilder<double>(
      key: ValueKey('trick-$code-$width'),
      tween: Tween(begin: 0, end: 1),
      duration: Duration(milliseconds: slam ? 230 : 340),
      curve: slam ? Curves.easeInCubic : Curves.easeOutCubic,
      builder: (context, t, child) {
        // No rotation: the card travels and lands, it does not spin. The slight
        // overshoot is the "slap" on the table; a slammed card comes down from
        // much closer and much faster.
        final scale = slam ? 2.1 - 1.1 * t : 1.12 - 0.12 * t;
        return Transform.translate(
          offset: from * (1 - t),
          child: Transform.scale(scale: scale, child: child),
        );
      },
      child: PlayingCard(
        code: code,
        width: width,
        highlighted: winner,
        theme: theme,
      ),
    );
  }
}

/// Three card backs fanned out, so a seat reads as occupied.
class FanOfBacks extends StatelessWidget {
  const FanOfBacks({super.key, this.size = 16, this.theme = classicTheme});

  final double size;
  final CardThemeDef theme;

  @override
  Widget build(BuildContext context) {
    return SizedBox(
      width: size * 1.9,
      height: size * 1.5,
      child: Stack(
        alignment: Alignment.bottomCenter,
        children: [
          for (final angle in [-0.35, 0.0, 0.35])
            Transform.rotate(
              angle: angle,
              alignment: Alignment.bottomCenter,
              child: PlayingCard(
                code: 'S2',
                width: size,
                theme: theme,
                faceDown: true,
              ),
            ),
        ],
      ),
    );
  }
}

/// Placeholder for a seat that has not played into the current trick yet.
class EmptySeatSlot extends StatelessWidget {
  const EmptySeatSlot({super.key, required this.count, this.width = 56});

  final int count;
  final double width;

  @override
  Widget build(BuildContext context) {
    return Container(
      width: width,
      height: width * 1.45,
      decoration: BoxDecoration(
        borderRadius: BorderRadius.circular(width * 0.13),
        border: Border.all(color: Colors.white24),
        color: Colors.black.withValues(alpha: 0.12),
      ),
      child: Center(
        child: Text(
          '$count',
          style: TextStyle(
            fontSize: width * 0.34,
            color: Colors.white54,
            fontWeight: FontWeight.w700,
          ),
        ),
      ),
    );
  }
}
