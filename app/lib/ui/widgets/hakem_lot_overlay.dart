import 'dart:async';

import 'package:flutter/material.dart';

import '../../engine/table_view.dart';
import '../../game/card_theme.dart';
import '../app_theme.dart';
import 'playing_card.dart';

/// The drawing for the opening hakem, played out the way a real table does it:
/// one card to each seat, in turn, until an ace (تک) appears. The seat that gets
/// it takes the role.
class HakemLotOverlay extends StatefulWidget {
  const HakemLotOverlay({
    super.key,
    required this.lot,
    required this.you,
    required this.theme,
    required this.onDone,
  });

  final HakemLot lot;
  final int you;
  final CardThemeDef theme;
  final VoidCallback onDone;

  @override
  State<HakemLotOverlay> createState() => _HakemLotOverlayState();
}

class _HakemLotOverlayState extends State<HakemLotOverlay> {
  int _shown = 0;
  bool _finished = false;
  final Map<int, String> _latest = {};
  Timer? _timer;

  @override
  void initState() {
    super.initState();
    _dealNext();
  }

  void _dealNext() {
    if (!mounted) return;
    final deals = widget.lot.deals;
    if (_shown >= deals.length) {
      setState(() => _finished = true);
      _timer = Timer(const Duration(milliseconds: 1700), _finish);
      return;
    }

    // Long draws are compressed: nobody needs to sit through 49 cards.
    final step = deals.length > 16 ? 70 : 190;
    _timer = Timer(Duration(milliseconds: step), () {
      if (!mounted) return;
      final deal = deals[_shown];
      setState(() {
        _latest[deal.seat] = deal.card;
        _shown++;
      });
      _dealNext();
    });
  }

  void _finish() {
    _timer?.cancel();
    if (mounted) widget.onDone();
  }

  @override
  void dispose() {
    _timer?.cancel();
    super.dispose();
  }

  String _seatName(int seat) {
    if (seat == widget.you) return 'شما';
    if (seat == (widget.you + 2) % 4) return 'شریک';
    return 'رقیب';
  }

  @override
  Widget build(BuildContext context) {
    final lot = widget.lot;
    final partner = (widget.you + 2) % 4;
    final left = (widget.you + 1) % 4;
    final right = (widget.you + 3) % 4;

    return Positioned.fill(
      child: GestureDetector(
        onTap: _finish,
        child: ColoredBox(
          color: Colors.black.withValues(alpha: 0.78),
          child: Center(
            child: Container(
              margin: const EdgeInsets.symmetric(horizontal: 20),
              padding: const EdgeInsets.fromLTRB(18, 20, 18, 12),
              decoration: BoxDecoration(
                borderRadius: BorderRadius.circular(24),
                gradient: const LinearGradient(
                  begin: Alignment.topCenter,
                  end: Alignment.bottomCenter,
                  colors: [Color(0xFF5C121C), Color(0xFF2A0509)],
                ),
                border: Border.all(color: gold.withValues(alpha: 0.5)),
              ),
              child: Column(
                mainAxisSize: MainAxisSize.min,
                children: [
                  const Text(
                    'قرعه‌کشی حاکم',
                    style: TextStyle(
                      fontSize: 19,
                      fontWeight: FontWeight.w700,
                      color: gold,
                    ),
                  ),
                  const SizedBox(height: 4),
                  const Text(
                    'تک به هر کس برسد، حاکم می‌شود',
                    style: TextStyle(fontSize: 11.5, color: Colors.white54),
                  ),
                  const SizedBox(height: 16),
                  SizedBox(
                    width: 290,
                    height: 290,
                    child: Stack(
                      alignment: Alignment.center,
                      children: [
                        Align(
                          alignment: Alignment.topCenter,
                          child: _slot(partner, compact: true),
                        ),
                        Align(
                          alignment: Alignment.centerLeft,
                          child: _slot(left, compact: true),
                        ),
                        Align(
                          alignment: Alignment.centerRight,
                          child: _slot(right, compact: true),
                        ),
                        Align(
                          alignment: Alignment.bottomCenter,
                          child: _slot(widget.you, compact: true),
                        ),
                        if (_shown > 0)
                          Text(
                            '${_shown}',
                            style: TextStyle(
                              fontSize: 12,
                              color: Colors.white.withValues(alpha: 0.25),
                            ),
                          ),
                      ],
                    ),
                  ),
                  const SizedBox(height: 10),
                  Text(
                    _finished
                        ? 'تک ${CardCode.suitOfCard(lot.ace)} برای '
                            '${_seatName(lot.seat)} — ${_seatName(lot.seat)} حاکم شد'
                        : 'در حال پخش کارت…',
                    textAlign: TextAlign.center,
                    style: TextStyle(
                      fontSize: 13,
                      fontWeight: FontWeight.w600,
                      color: _finished ? gold : Colors.white70,
                    ),
                  ),
                  TextButton(
                    onPressed: _finish,
                    child: const Text(
                      'رد کردن',
                      style: TextStyle(fontSize: 11.5, color: Colors.white38),
                    ),
                  ),
                ],
              ),
            ),
          ),
        ),
      ),
    );
  }

  Widget _slot(int seat, {bool compact = false}) {
    final card = _latest[seat];
    final isAce = card != null && card == widget.lot.ace;

    return SizedBox(
      width: 62,
      height: 96,
      child: Stack(
        alignment: Alignment.center,
        children: [
          if (card == null)
            Container(
              width: 50,
              height: 72,
              decoration: BoxDecoration(
                borderRadius: BorderRadius.circular(7),
                border: Border.all(color: Colors.white24),
              ),
              child: Center(
                child: Text(
                  _seatName(seat),
                  style: const TextStyle(fontSize: 9, color: Colors.white30),
                ),
              ),
            )
          else
            _FlipCard(
              code: card,
              theme: widget.theme,
              ace: isAce,
            ),
          if (isAce)
            const Positioned(
              top: 0,
              child: Icon(
                Icons.workspace_premium_rounded,
                size: 18,
                color: gold,
              ),
            ),
        ],
      ),
    );
  }
}

/// Turns a card over: it squashes on the X axis, swaps to the face at the
/// halfway point, and expands again.
class _FlipCard extends StatelessWidget {
  const _FlipCard({required this.code, required this.theme, required this.ace});

  final String code;
  final CardThemeDef theme;
  final bool ace;

  @override
  Widget build(BuildContext context) {
    return TweenAnimationBuilder<double>(
      key: ValueKey('lot-$code'),
      tween: Tween(begin: 0, end: 1),
      duration: const Duration(milliseconds: 230),
      curve: Curves.easeOut,
      builder: (context, t, _) {
        final faceUp = t > 0.5;
        final squeeze = ((t - 0.5).abs() * 2).clamp(0.06, 1.0);
        return Transform(
          alignment: Alignment.center,
          transform: Matrix4.identity()..scale(squeeze, 1.0),
          child: PlayingCard(
            code: faceUp ? code : 'S2',
            width: 50,
            theme: theme,
            faceDown: !faceUp,
            highlighted: faceUp && ace,
          ),
        );
      },
    );
  }
}
