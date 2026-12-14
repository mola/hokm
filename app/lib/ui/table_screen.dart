import 'dart:async';
import 'dart:math' as math;

import 'package:audioplayers/audioplayers.dart';
import 'package:flutter/material.dart';
import 'package:flutter/services.dart';

import '../engine/table_view.dart';
import '../game/card_theme.dart';
import '../net/session.dart';
import '../game/game_controller.dart';
import '../game/online_game.dart';
import '../net/voice.dart';
import 'avatars.dart';
import 'app_theme.dart';
import 'play_effects.dart';
import 'widgets/hakem_lot_overlay.dart';
import 'widgets/live_mic.dart';
import 'widgets/playing_card.dart';
import 'widgets/table_chrome.dart';

/// The table: seats, the trick under way, the hand, and the two overlays that
/// end a round and a match.
class TableScreen extends StatefulWidget {
  const TableScreen({super.key, required this.controller});

  /// Offline or online; the screen cannot tell the difference.
  final GameController controller;

  @override
  State<TableScreen> createState() => _TableScreenState();
}

class _TableScreenState extends State<TableScreen> {
  GameController get _game => widget.controller;

  @override
  void initState() {
    super.initState();
    _ticker = Timer.periodic(const Duration(seconds: 1), (_) {
      if (mounted && _turnDeadline != null) setState(() {});
    });
  }

  @override
  void dispose() {
    _ticker?.cancel();
    _shoutPlayer.dispose();
    super.dispose();
  }

  int? _secondsLeft(TableView view, int seat) {
    if (view.turnEndsInMs <= 0 || seat != view.turn) return null;
    final deadline = _turnDeadline;
    if (deadline == null) return null;
    final left = deadline.difference(DateTime.now()).inSeconds;
    return left < 0 ? 0 : left;
  }

  /// Identity of the draw already shown, so it is played once per match and
  /// not again on every rebuild.
  String? _shownLot;

  /// The draw is held here because the engine drops it from the view as soon as
  /// the trump is chosen — which a bot does within a second.
  HakemLot? _lotToShow;

  /// Countdown for the player who owes a move.
  DateTime? _turnDeadline;
  String? _turnKey;
  Timer? _ticker;

  /// Chat lines already announced, and whether the sheet is open (nothing to
  /// announce while the player is reading it).
  int _seenChat = 0;
  bool _chatOpen = false;

  /// The shout chosen for the next card, the card it was attached to, and
  /// how many shouts have gone off (each one re-runs the table jolt).
  PlayEffect? _armed;
  String? _slamCode;
  PlayEffect? _shout;
  int _shouts = 0;
  final AudioPlayer _shoutPlayer = AudioPlayer();
  final math.Random _random = math.Random();
  String _lastClip = '';

  @override
  Widget build(BuildContext context) {
    return Scaffold(
      // One chat entry point: the labelled pill on the felt. A floating button
      // in the other corner made it look like two different features.
      body: Container(
        decoration: feltBackground,
        child: SafeArea(
          child: AnimatedBuilder(
            animation: Listenable.merge([_game, ThemeStore.instance]),
            builder: (context, _) {
              final view = _game.view;
              if (view == null) return _boot();
              final theme = ThemeStore.instance.theme;
              // A new frame re-arms the clock from the server's remaining time.
              final turnKey = '${view.rev}-${view.turn}-${view.turnEndsInMs}';
              if (turnKey != _turnKey) {
                _turnKey = turnKey;
                _turnDeadline = view.turnEndsInMs > 0
                    ? DateTime.now().add(
                        Duration(milliseconds: view.turnEndsInMs))
                    : null;
              }
              if (_game is OnlineGame) {
                WidgetsBinding.instance.addPostFrameCallback((_) {
                  if (mounted) _announceChat(_game as OnlineGame);
                });
              }
              final online = _game is OnlineGame ? _game as OnlineGame : null;
              final openChat = online != null &&
                      (!online.chatLocked || !online.voiceLocked)
                  ? () => _showChat(context, online)
                  : null;
              final lot = view.hakemLot;
              final lotKey = lot == null
                  ? null
                  : '${lot.deals.length}-${lot.ace}-${lot.seat}';
              // Capture the draw the first time it appears: the engine drops it
              // from the view as soon as trump is chosen, which a bot does in
              // under a second.
              if (lot != null && lotKey != _shownLot && _lotToShow == null) {
                _lotToShow = lot;
              }
              return Stack(
                children: [
                  Column(
                    children: [
                      _Header(
                        view: view,
                        onExit: () => Navigator.of(context).maybePop(),
                        onRestart: () => _game.newMatch(),
                        chat: openChat,
                      ),
                      Expanded(
                        child: Stack(
                          children: [
                            Positioned.fill(
                              child: TableShake(
                                tick: _shouts,
                                child: FeltTable(
                                  child: _Table(
                                    view: view,
                                    seatInfo: _game.seatInfo,
                                    online: _game.isOnline,
                                    theme: theme,
                                    secondsLeft: (seat) =>
                                        _secondsLeft(view, seat),
                                    slamCode: _slamCode,
                                  ),
                                ),
                              ),
                            ),
                            Positioned.fill(
                              child: IgnorePointer(
                                child: Align(
                                  alignment: const Alignment(0, 0.62),
                                  child: AnimatedSwitcher(
                                    duration:
                                        const Duration(milliseconds: 180),
                                    child: _shout == null
                                        ? const SizedBox.shrink()
                                        : ShoutBubble(
                                            key: ValueKey(_shouts),
                                            effect: _shout!,
                                          ),
                                  ),
                                ),
                              ),
                            ),
                            // Whose turn it is, in one glance: the acting
                            // player's portrait, large, over the felt.
                            if (view.phase == 'play' || view.phase == 'hokm')
                              Positioned(
                                top: 10,
                                left: 10,
                                child: AnimatedSwitcher(
                                  duration: const Duration(milliseconds: 200),
                                  child: _TurnFace(
                                    key: ValueKey(view.turn),
                                    info: _game.seatInfo(view.turn),
                                    label: _turnLabel(view),
                                  ),
                                ),
                              ),
                            if (online != null &&
                                online.liveAudio &&
                                online.phase == OnlinePhase.playing &&
                                !view.over)
                              Positioned(
                                left: 10,
                                bottom: 10,
                                child: LiveMic(key: ObjectKey(online), game: online),
                              ),
                            // The chat lives on the felt too, so it cannot be
                            // squeezed out of a crowded header.
                            if (openChat != null)
                              Positioned(
                                right: 10,
                                bottom: 10,
                                child: TextButton.icon(
                                  onPressed: openChat,
                                  icon: const Icon(
                                    Icons.chat_bubble_outline_rounded,
                                    size: 18,
                                    color: gold,
                                  ),
                                  label: const Text(
                                    'گفتگو',
                                    style: TextStyle(
                                        fontSize: 11, color: gold),
                                  ),
                                  style: TextButton.styleFrom(
                                    backgroundColor: const Color(0xCC120306),
                                    shape: RoundedRectangleBorder(
                                      borderRadius: BorderRadius.circular(20),
                                      side: BorderSide(
                                          color: gold.withValues(alpha: 0.4)),
                                    ),
                                  ),
                                ),
                              ),
                          ],
                        ),
                      ),
                      _Tray(
                        view: view,
                        theme: theme,
                        effect: _armed,
                        onEffect: (effect) => setState(() => _armed = effect),
                        onPlay: _play,
                        onTrump: _game.chooseTrump,
                      ),
                    ],
                  ),
                  if (_lotToShow != null)
                    HakemLotOverlay(
                      lot: _lotToShow!,
                      you: view.you,
                      theme: theme,
                      onDone: () => setState(() {
                        _shownLot = lotKey ?? _shownLot;
                        _lotToShow = null;
                      }),
                    ),
                  if (_game.error != null) _ErrorBar(message: _game.error!),
                  // Online rounds roll over on the server, so only the offline
                  // game needs the "next round" overlay.
                  if (view.roundOver && !_game.isOnline)
                    _DelayedOverlay(
                      builder: (_) =>
                          _RoundEndOverlay(view: view, onNext: _game.nextRound),
                    ),
                  if (view.over)
                    _MatchEndOverlay(
                      view: view,
                      onRestart: () => _game.newMatch(),
                      onExit: () => Navigator.of(context).maybePop(),
                    ),
                ],
              );
            },
          ),
        ),
      ),
    );
  }

  /// Whose turn it is, by name; "شما" when the clock is ours.
  String _turnLabel(TableView view) {
    if (view.turn == view.you) return 'شما';
    final name = _game.seatInfo(view.turn)?.name ?? '';
    return name.isNotEmpty ? name : 'نوبت';
  }

  /// Plays [code] with the armed shout, if any: the card slams down, the
  /// table jolts, the shout plays and, online, the others read it in the chat.
  Future<void> _play(String code) async {
    final effect = _armed;
    setState(() => _armed = null);
    if (effect == null) {
      await _game.playCard(code);
      return;
    }
    setState(() {
      _slamCode = code;
      _shout = effect;
      _shouts++;
    });
    _sound();
    if (_game is OnlineGame) await (_game as OnlineGame).sendChat(effect.caption);
    await _game.playCard(code);
    Timer(const Duration(milliseconds: 1900), () {
      if (mounted && _shout == effect) setState(() => _shout = null);
    });
  }

  Future<void> _sound() async {
    final clip = randomShoutClips(_random, last: _lastClip);
    _lastClip = clip;
    try {
      // The clip is read here and handed over as bytes: every platform takes
      // the same path, with nothing left to a platform's own asset lookup.
      final bytes = await rootBundle.load('assets/sounds/$clip.wav');
      await _shoutPlayer.stop();
      await _shoutPlayer.play(BytesSource(bytes.buffer.asUint8List()));
    } catch (error) {
      // No audio plugin (a test run) or a busy player: the card still plays.
      debugPrint('shout clip did not play: $error');
    }
  }

  /// Every player sees an incoming line, even with the sheet closed: a small
  /// banner over the table with the sender's name.
  void _announceChat(OnlineGame game) {
    if (game.chat.length <= _seenChat) return;
    final line = game.chat.last;
    _seenChat = game.chat.length;
    if (_chatOpen) return;
    if (line.seat == (game.mySeat?.seat ?? -1)) return;

    ScaffoldMessenger.of(context)
      ..hideCurrentSnackBar()
      ..showSnackBar(SnackBar(
        duration: const Duration(seconds: 3),
        behavior: SnackBarBehavior.floating,
        backgroundColor: const Color(0xF21B0407),
        content: Row(
          children: [
            Icon(
              line.isVoice
                  ? Icons.graphic_eq_rounded
                  : Icons.chat_bubble_outline_rounded,
              size: 16,
              color: gold,
            ),
            const SizedBox(width: 8),
            Expanded(
              child: Text(
                '${line.from}: ${line.isVoice ? 'پیام صوتی' : line.text}',
                maxLines: 2,
                overflow: TextOverflow.ellipsis,
                style: const TextStyle(fontSize: 12, color: Colors.white),
              ),
            ),
          ],
        ),
      ));
  }

  Future<void> _showChat(BuildContext context, OnlineGame game) async {
    _chatOpen = true;
    _seenChat = game.chat.length;
    await showModalBottomSheet<void>(
      context: context,
      isScrollControlled: true,
      backgroundColor: const Color(0xFF2A0509),
      shape: const RoundedRectangleBorder(
        borderRadius: BorderRadius.vertical(top: Radius.circular(20)),
      ),
      builder: (_) => _ChatSheet(game: game),
    );
    _chatOpen = false;
  }

  Widget _boot() {
    if (_game.error != null) {
      return Center(
        child: Padding(
          padding: const EdgeInsets.all(28),
          child: Column(
            mainAxisSize: MainAxisSize.min,
            children: [
              const Icon(Icons.memory_rounded, size: 52, color: gold),
              const SizedBox(height: 14),
              const Text(
                'موتور بازی بارگذاری نشد',
                style: TextStyle(fontSize: 18, fontWeight: FontWeight.w700),
              ),
              const SizedBox(height: 8),
              Text(
                _game.error!,
                textAlign: TextAlign.center,
                style: const TextStyle(color: Colors.white60, fontSize: 13),
              ),
              const SizedBox(height: 22),
              ElevatedButton(
                onPressed: () => _game.newMatch(),
                child: const Text('تلاش دوباره'),
              ),
            ],
          ),
        ),
      );
    }
    return const Center(child: CircularProgressIndicator(color: gold));
  }
}

class _Header extends StatelessWidget {
  const _Header({
    required this.view,
    required this.onExit,
    required this.onRestart,
    this.chat,
  });

  final TableView view;
  final VoidCallback onExit;
  final VoidCallback onRestart;
  final VoidCallback? chat;

  @override
  Widget build(BuildContext context) {
    final us = view.scores[view.myTeam];
    final them = view.scores[1 - view.myTeam];
    return Padding(
      padding: const EdgeInsets.fromLTRB(8, 6, 8, 2),
      child: Row(
        children: [
          IconButton(
            onPressed: onExit,
            tooltip: 'خروج',
            icon: const Icon(Icons.arrow_forward_rounded, color: Colors.white70),
          ),
          Expanded(
            child: Wrap(
              alignment: WrapAlignment.center,
              spacing: 6,
              runSpacing: 4,
              children: [
                if (view.hakem == view.you)
                  const _Chip(label: 'شما حاکم هستید', highlight: true),
                _Chip(label: 'دست ${view.round}'),
                _Chip(
                  label: view.trump.isEmpty
                      ? 'حکم: —'
                      : 'حکم: ${CardCode.suitSymbol(view.trump)}',
                  highlight: view.trump.isNotEmpty,
                ),
                _Chip(label: 'ما $us — آنها $them'),
              ],
            ),
          ),
          if (chat != null)
            IconButton(
              onPressed: chat,
              tooltip: 'گفتگو',
              icon: const Icon(Icons.chat_bubble_outline_rounded,
                  color: Colors.white70),
            ),
          IconButton(
            onPressed: onRestart,
            tooltip: 'بازی جدید',
            icon: const Icon(Icons.refresh_rounded, color: Colors.white70),
          ),
        ],
      ),
    );
  }
}

class _Chip extends StatelessWidget {
  const _Chip({required this.label, this.highlight = false});

  final String label;
  final bool highlight;

  @override
  Widget build(BuildContext context) {
    return Container(
      padding: const EdgeInsets.symmetric(horizontal: 10, vertical: 5),
      decoration: BoxDecoration(
        color: highlight ? gold.withValues(alpha: 0.18) : Colors.black26,
        borderRadius: BorderRadius.circular(10),
        border: Border.all(
          color: highlight ? gold.withValues(alpha: 0.6) : Colors.white12,
        ),
      ),
      child: Text(
        label,
        style: TextStyle(
          fontSize: 12.5,
          color: highlight ? gold : Colors.white70,
          fontWeight: FontWeight.w600,
        ),
      ),
    );
  }
}

class _Table extends StatelessWidget {
  const _Table({
    required this.view,
    required this.seatInfo,
    required this.online,
    required this.theme,
    required this.secondsLeft,
    required this.slamCode,
  });

  final TableView view;
  final SeatInfo? Function(int seat) seatInfo;
  final bool online;
  final CardThemeDef theme;
  final int? Function(int seat) secondsLeft;

  /// The card the player just slammed down with a shout.
  final String? slamCode;

  SeatPlate _plate(int seat, String label) {
    final info = seatInfo(seat);
    // A seat can be a human's while a bot is playing it (they dropped and the
    // reconnect window closed). It must not read as a human seat with a bot's
    // moves, which is what made a name look like it belonged to an AI.
    final takenOver = info?.isTakenOver ?? false;
    final isBotSeat = info == null || info.isBot || takenOver;

    final mine = info != null && info.kind == 'human' && info.name.isNotEmpty &&
        info.userId.isNotEmpty &&
        info.userId == (Session.instance.userId ?? '');
    // A seat is called by who sits in it. The role ("رقیب", "شریک") only
    // stands in where there is no name to show.
    final name = info?.name ?? '';
    final shown = mine
        ? '$name (شما)'
        : name.isNotEmpty
            ? (takenOver ? '$name (ربات)' : name)
            : (isBotSeat ? 'ربات' : label);

    return SeatPlate(
      name: shown,
      cards: view.counts[seat],
      isBot: isBotSeat,
      isHakem: view.hakem == seat,
      isPartner: seat == (view.you + 2) % 4,
      takenOver: takenOver,
      auto: info?.auto ?? false,
      secondsLeft: secondsLeft(seat),
      avatar: info?.avatar ?? '',
      theme: theme,
      compact: true,
    );
  }

  @override
  Widget build(BuildContext context) {
    final you = view.you;
    final partner = (you + 2) % 4;
    final left = (you + 1) % 4;
    final right = (you + 3) % 4;

    return Padding(
      padding: const EdgeInsets.symmetric(horizontal: 8),
      child: Column(
        children: [
          const SizedBox(height: 6),
          _plate(partner, 'شریک'),
          const SizedBox(height: 8),
          Expanded(
            child: Row(
              textDirection: TextDirection.ltr,
              crossAxisAlignment: CrossAxisAlignment.stretch,
              children: [
                SizedBox(
                  width: 74,
                  child: Center(
                    child: _plate(left, 'رقیب'),
                  ),
                ),
                Expanded(
                  child:
                      _TrickBox(view: view, theme: theme, slamCode: slamCode),
                ),
                SizedBox(
                  width: 74,
                  child: Center(
                    child: _plate(right, 'رقیب'),
                  ),
                ),
              ],
            ),
          ),
          _StatusLine(view: view, online: online),
          const SizedBox(height: 2),
        ],
      ),
    );
  }
}

class _TrickBox extends StatelessWidget {
  const _TrickBox({
    required this.view,
    required this.theme,
    required this.slamCode,
  });

  final TableView view;
  final CardThemeDef theme;
  final String? slamCode;

  /// Where a seat's card flies in from, so the movement points at its owner.
  Offset _origin(int seat) {
    final you = view.you;
    if (seat == you) return const Offset(0, 74);
    if (seat == (you + 2) % 4) return const Offset(0, -74);
    if (seat == (you + 1) % 4) return const Offset(-74, 0);
    return const Offset(74, 0);
  }

  @override
  Widget build(BuildContext context) {
    final you = view.you;
    final partner = (you + 2) % 4;
    final left = (you + 1) % 4;
    final right = (you + 3) % 4;

    return LayoutBuilder(
      builder: (context, constraints) {
        final side = math.min(constraints.maxWidth, constraints.maxHeight);
        final cardWidth = math.min(52.0, math.max(30.0, side / 4.4));
        return Center(
          child: SizedBox(
            width: side,
            height: side,
            child: Stack(
              alignment: Alignment.center,
              children: [
                if (view.trump.isNotEmpty)
                  Opacity(
                    opacity: 0.16,
                    child: Text(
                      CardCode.suitSymbol(view.trump),
                      style: TextStyle(
                        fontSize: side * 0.8,
                        color: Colors.white,
                        height: 1,
                      ),
                    ),
                  ),
                Align(
                  alignment: Alignment.topCenter,
                  child: _slot(partner, cardWidth),
                ),
                Align(
                  alignment: Alignment.centerLeft,
                  child: _slot(left, cardWidth),
                ),
                Align(
                  alignment: Alignment.centerRight,
                  child: _slot(right, cardWidth),
                ),
                Align(
                  alignment: Alignment.bottomCenter,
                  child: _slot(you, cardWidth),
                ),
                _TrickScore(view: view),
              ],
            ),
          ),
        );
      },
    );
  }

  /// The trick that just finished. The engine clears the live trick the moment
  /// it resolves, so without this the fourth card is never drawn.
  TrickResult? get _settledTrick {
    if (view.trick.isNotEmpty) return null;
    final last = view.lastTrick;
    if (last == null || last.plays.length != 4) return null;
    return last;
  }

  Widget _slot(int seat, double width) {
    final settled = _settledTrick;
    String? card;
    var winner = false;

    if (settled != null) {
      for (final played in settled.plays) {
        if (played.seat == seat) {
          card = played.card;
          winner = settled.winner == seat;
        }
      }
    } else {
      card = view.cardOf(seat);
    }

    if (card == null) {
      return EmptySeatSlot(count: view.counts[seat], width: width);
    }
    return AnimatedTrickCard(
      code: card,
      width: width,
      from: _origin(seat),
      winner: winner,
      slam: seat == view.you && card == slamCode,
      theme: theme,
    );
  }
}

class _TrickScore extends StatelessWidget {
  const _TrickScore({required this.view});

  final TableView view;

  @override
  Widget build(BuildContext context) {
    final mine = view.teamTricks[view.myTeam];
    final theirs = view.teamTricks[1 - view.myTeam];
    return Column(
      mainAxisSize: MainAxisSize.min,
      children: [
        Text(
          '$mine : $theirs',
          style: const TextStyle(
            fontSize: 20,
            fontWeight: FontWeight.w700,
            color: Colors.white70,
            height: 1,
          ),
        ),
        const Text(
          'دست‌های این دور',
          style: TextStyle(fontSize: 9.5, color: Colors.white38, height: 1.6),
        ),
      ],
    );
  }
}

class _StatusLine extends StatelessWidget {
  const _StatusLine({required this.view, required this.online});

  final TableView view;
  final bool online;

  @override
  Widget build(BuildContext context) {
    final text = view.mustChooseTrump
        ? 'خال حکم را انتخاب کنید'
        : view.isMyTurn
            ? 'نوبت شماست'
            : (online ? 'در انتظار بازیکن…' : 'نوبت ربات…');
    return Padding(
      padding: const EdgeInsets.only(bottom: 2),
      child: Text(
        text,
        style: TextStyle(
          fontSize: 11.5,
          color: view.isMyTurn ? gold : Colors.white38,
          fontWeight: FontWeight.w600,
        ),
      ),
    );
  }
}

class _Tray extends StatelessWidget {
  const _Tray({
    required this.view,
    required this.theme,
    required this.effect,
    required this.onEffect,
    required this.onPlay,
    required this.onTrump,
  });

  final TableView view;
  final CardThemeDef theme;
  final PlayEffect? effect;
  final ValueChanged<PlayEffect?> onEffect;
  final ValueChanged<String> onPlay;
  final ValueChanged<String> onTrump;

  @override
  Widget build(BuildContext context) {
    final showPicker = view.mustChooseTrump;
    final showHand = view.hand.isNotEmpty && !view.roundOver && !view.over;
    if (!showPicker && !showHand) return const SizedBox(height: 12);

    return Column(
      mainAxisSize: MainAxisSize.min,
      children: [
        if (showPicker) _TrumpPicker(onPick: onTrump),
        // A shout is offered when there is a card to attach one to.
        if (showHand && view.isMyTurn)
          EffectBar(selected: effect, onPick: onEffect),
        if (showHand) _Hand(view: view, onPlay: onPlay, theme: theme),
      ],
    );
  }
}

class _Hand extends StatelessWidget {
  const _Hand({required this.view, required this.onPlay, required this.theme});

  final TableView view;
  final ValueChanged<String> onPlay;
  final CardThemeDef theme;

  @override
  Widget build(BuildContext context) {
    final legal = view.legal.toSet();
    final myTurn = view.isMyTurn;

    return SizedBox(
      height: 104,
      child: LayoutBuilder(
        builder: (context, constraints) {
          final width = math.min(
            56.0,
            math.max(40.0, (constraints.maxWidth - 24) / 6.8),
          );
          return ListView.separated(
            scrollDirection: Axis.horizontal,
            padding: const EdgeInsets.symmetric(horizontal: 12, vertical: 8),
            itemCount: view.hand.length,
            separatorBuilder: (_, _) => const SizedBox(width: 6),
            itemBuilder: (context, index) {
              final code = view.hand[index];
              final isLegal = myTurn && legal.contains(code);
              return PlayingCard(
                code: code,
                width: width,
                dimmed: myTurn && !isLegal,
                highlighted: isLegal,
                theme: theme,
                onTap: isLegal ? () => onPlay(code) : null,
              );
            },
          );
        },
      ),
    );
  }
}

class _TrumpPicker extends StatelessWidget {
  const _TrumpPicker({required this.onPick});

  final ValueChanged<String> onPick;

  @override
  Widget build(BuildContext context) {
    return Container(
      margin: const EdgeInsets.fromLTRB(12, 4, 12, 4),
      padding: const EdgeInsets.symmetric(horizontal: 12, vertical: 8),
      decoration: BoxDecoration(
        color: Colors.black.withValues(alpha: 0.32),
        borderRadius: BorderRadius.circular(20),
        border: Border.all(color: gold.withValues(alpha: 0.45)),
      ),
      child: Column(
        mainAxisSize: MainAxisSize.min,
        children: [
          const Text(
            'شما حاکم هستید — خال حکم را انتخاب کنید',
            style: TextStyle(fontSize: 13.5, fontWeight: FontWeight.w700),
          ),
          const SizedBox(height: 8),
          Row(
            children: [
              for (final suit in const ['S', 'H', 'D', 'C'])
                Expanded(
                  child: Padding(
                    padding: const EdgeInsets.symmetric(horizontal: 4),
                    child: _SuitButton(suit: suit, onTap: () => onPick(suit)),
                  ),
                ),
            ],
          ),
        ],
      ),
    );
  }
}

class _SuitButton extends StatelessWidget {
  const _SuitButton({required this.suit, required this.onTap});

  final String suit;
  final VoidCallback onTap;

  @override
  Widget build(BuildContext context) {
    final red = suit == 'H' || suit == 'D';
    return Material(
      color: Colors.white,
      borderRadius: BorderRadius.circular(12),
      child: InkWell(
        borderRadius: BorderRadius.circular(12),
        onTap: onTap,
        child: Padding(
          padding: const EdgeInsets.symmetric(vertical: 8),
          child: Column(
            children: [
              Text(
                CardCode.suitSymbol(suit),
                style: TextStyle(
                  fontSize: 22,
                  color: red ? cardRed : cardBlack,
                  height: 1.1,
                ),
              ),
              const SizedBox(height: 2),
              Text(
                CardCode.suitPersian(suit),
                style: TextStyle(
                  fontSize: 11.5,
                  color: red ? cardRed : cardBlack,
                  fontWeight: FontWeight.w600,
                ),
              ),
            ],
          ),
        ),
      ),
    );
  }
}

class _RoundEndOverlay extends StatelessWidget {
  const _RoundEndOverlay({required this.view, required this.onNext});

  final TableView view;
  final Future<void> Function() onNext;

  @override
  Widget build(BuildContext context) {
    final last = view.rounds.isEmpty ? null : view.rounds.last;
    final weWon = last != null && last.winnerTeam == view.myTeam;
    final mine = view.scores[view.myTeam];
    final theirs = view.scores[1 - view.myTeam];

    return _Barrier(
      child: Column(
        mainAxisSize: MainAxisSize.min,
        children: [
          Text(
            last?.kot == true ? 'کوت!' : 'دست ${view.round} تمام شد',
            style: const TextStyle(
              fontSize: 22,
              fontWeight: FontWeight.w700,
              color: gold,
            ),
          ),
          const SizedBox(height: 10),
          Text(
            weWon ? 'این دست را بردید' : 'این دست را باختید',
            style: const TextStyle(fontSize: 15),
          ),
          if (last != null)
            Padding(
              padding: const EdgeInsets.only(top: 4),
              child: Text(
                'دست‌ها ${last.tricks[view.myTeam]} — ${last.tricks[1 - view.myTeam]}'
                '  •  امتیاز این دست ${last.points}',
                style: const TextStyle(fontSize: 12.5, color: Colors.white60),
              ),
            ),
          const SizedBox(height: 10),
          Text(
            'امتیاز بازی:  ما $mine  —  آنها $theirs',
            style: const TextStyle(fontSize: 13.5, fontWeight: FontWeight.w600),
          ),
          if (view.revealSeed.length >= 8)
            Padding(
              padding: const EdgeInsets.only(top: 8),
              child: Text(
                'توزیع اثبات‌پذیر ✓ ${view.revealSeed.substring(0, 8)}',
                style: const TextStyle(fontSize: 10.5, color: Colors.white38),
              ),
            ),
          const SizedBox(height: 20),
          SizedBox(
            width: 190,
            child: ElevatedButton(
              onPressed: () => onNext(),
              child: const Text('دست بعدی'),
            ),
          ),
        ],
      ),
    );
  }
}

class _MatchEndOverlay extends StatelessWidget {
  const _MatchEndOverlay({
    required this.view,
    required this.onRestart,
    required this.onExit,
  });

  final TableView view;
  final VoidCallback onRestart;
  final VoidCallback onExit;

  @override
  Widget build(BuildContext context) {
    final won = view.winnerTeam == view.myTeam;
    return _Barrier(
      child: Column(
        mainAxisSize: MainAxisSize.min,
        children: [
          Icon(
            won ? Icons.emoji_events_rounded : Icons.sentiment_dissatisfied_rounded,
            size: 48,
            color: won ? gold : Colors.white38,
          ),
          const SizedBox(height: 10),
          Text(
            won ? 'بردید!' : 'باختید',
            style: TextStyle(
              fontSize: 24,
              fontWeight: FontWeight.w700,
              color: won ? gold : Colors.white70,
            ),
          ),
          const SizedBox(height: 8),
          Text(
            '${view.scores[view.myTeam]} — ${view.scores[1 - view.myTeam]}',
            style: const TextStyle(fontSize: 18, fontWeight: FontWeight.w600),
          ),
          const SizedBox(height: 4),
          Text(
            '${view.rounds.length} دست بازی شد',
            style: const TextStyle(fontSize: 12, color: Colors.white54),
          ),
          const SizedBox(height: 22),
          SizedBox(
            width: 200,
            child: ElevatedButton(
              onPressed: onRestart,
              child: const Text('بازی جدید'),
            ),
          ),
          const SizedBox(height: 8),
          SizedBox(
            width: 200,
            child: OutlinedButton(
              onPressed: onExit,
              child: const Text('بازگشت'),
            ),
          ),
        ],
      ),
    );
  }
}

/// Whose turn it is: their portrait (or a bot glyph) with a short label.
class _TurnFace extends StatelessWidget {
  const _TurnFace({super.key, required this.info, required this.label});

  final SeatInfo? info;
  final String label;

  @override
  Widget build(BuildContext context) {
    final isBot = info == null || info!.isBot;
    final avatar = info?.avatar ?? '';
    return Column(
      mainAxisSize: MainAxisSize.min,
      children: [
        if (isBot || avatar.isEmpty)
          Container(
            width: 56,
            height: 56,
            alignment: Alignment.center,
            decoration: BoxDecoration(
              shape: BoxShape.circle,
              color: const Color(0xFF1B0407),
              border: Border.all(color: gold.withValues(alpha: 0.5)),
            ),
            child: Icon(
              isBot ? Icons.smart_toy_rounded : Icons.person_rounded,
              size: 26,
              color: isBot ? Colors.white38 : Colors.white70,
            ),
          )
        else
          AvatarBadge(token: avatar, size: 56),
        const SizedBox(height: 3),
        Text(
          label,
          style: const TextStyle(
            fontSize: 9.5,
            color: Color(0xFFD8B44A),
            fontWeight: FontWeight.w700,
          ),
        ),
      ],
    );
  }
}

/// The table chat: recent lines and an input. Nothing is stored.
class _ChatSheet extends StatefulWidget {
  const _ChatSheet({required this.game});

  final OnlineGame game;

  @override
  State<_ChatSheet> createState() => _ChatSheetState();
}

class _ChatSheetState extends State<_ChatSheet> {
  final TextEditingController _input = TextEditingController();
  final VoiceMessenger _voice = VoiceMessenger.instance;
  bool _busy = false;

  @override
  void dispose() {
    _input.dispose();
    super.dispose();
  }

  Future<void> _startVoice() async {
    if (widget.game.voiceLocked || _voice.recording) return;
    final started = await _voice.start();
    if (!mounted) return;
    if (!started) {
      ScaffoldMessenger.of(context).showSnackBar(
        const SnackBar(
          content: Text('ضبط صدا شروع نشد؛ در مرورگر اجازهٔ میکروفون را بده، '
              'یا در تنظیمات اندروید مجوز میکروفون را روشن کن'),
        ),
      );
      return;
    }
    setState(() {});
    Future.doWhile(() async {
      await Future<void>.delayed(const Duration(milliseconds: 400));
      if (!mounted || !_voice.recording) return false;
      setState(() {});
      return true;
    });
  }

  /// Release: upload and send. A tap that lasted under 0.4s sends nothing.
  Future<void> _finishVoice() async {
    if (!_voice.recording) return;
    if (widget.game.voiceLocked) {
      await _cancelVoice();
      return;
    }
    setState(() => _busy = true);
    final clip = await _voice.stopAndUpload();
    if (!mounted) return;
    setState(() => _busy = false);
    if (clip != null) {
      await widget.game.sendVoice(clip.id, clip.ms);
    } else {
      ScaffoldMessenger.of(context).showSnackBar(
        const SnackBar(content: Text('پیام صوتی کوتاه بود؛ نگه‌دار و حرف بزن')),
      );
    }
  }

  Future<void> _cancelVoice() async {
    await _voice.cancel();
    if (mounted) setState(() {});
  }

  void _send() {
    final text = _input.text.trim();
    if (text.isEmpty) return;
    widget.game.sendChat(text);
    _input.clear();
  }

  @override
  Widget build(BuildContext context) {
    return SafeArea(
      child: Padding(
        padding: EdgeInsets.only(
          bottom: MediaQuery.of(context).viewInsets.bottom,
        ),
        child: SizedBox(
          height: 340,
          child: AnimatedBuilder(
            animation: widget.game,
            builder: (context, _) {
              final lines = widget.game.chat;
              final canType = !widget.game.chatLocked && !_voice.recording;
              return Column(
                children: [
                  const Padding(
                    padding: EdgeInsets.symmetric(vertical: 10),
                    child: Text(
                      'گفتگوی میز',
                      style: TextStyle(
                        fontSize: 14,
                        fontWeight: FontWeight.w700,
                        color: gold,
                      ),
                    ),
                  ),
                  Expanded(
                    child: lines.isEmpty
                        ? const Center(
                            child: Text(
                              'هنوز پیامی نیست',
                              style: TextStyle(fontSize: 12, color: Colors.white38),
                            ),
                          )
                        : ListView.builder(
                            padding: const EdgeInsets.symmetric(horizontal: 14),
                            itemCount: lines.length,
                            itemBuilder: (context, i) {
                              final line = lines[i];
                              final mine = line.seat == (widget.game.mySeat?.seat ?? -1);
                              return Align(
                                alignment: mine
                                    ? Alignment.centerLeft
                                    : Alignment.centerRight,
                                child: Container(
                                  margin: const EdgeInsets.symmetric(vertical: 3),
                                  padding: const EdgeInsets.symmetric(
                                      horizontal: 10, vertical: 7),
                                  decoration: BoxDecoration(
                                    color: mine
                                        ? const Color(0xFF1F6F45)
                                        : const Color(0xFF3A0A11),
                                    borderRadius: BorderRadius.circular(10),
                                  ),
                                  child: Column(
                                    crossAxisAlignment: CrossAxisAlignment.start,
                                    children: [
                                      Text(
                                        line.from,
                                        style: const TextStyle(
                                          fontSize: 9.5,
                                          color: Colors.white54,
                                        ),
                                      ),
                                      if (line.isVoice)
                                        TextButton.icon(
                                          onPressed: () => _voice.play(line.text),
                                          icon: const Icon(
                                            Icons.play_arrow_rounded,
                                            size: 16,
                                            color: gold,
                                          ),
                                          label: Text(
                                            'پیام صوتی · ${(line.voiceMs / 1000).round()}″',
                                            style: const TextStyle(
                                              fontSize: 12,
                                              color: Colors.white,
                                            ),
                                          ),
                                        )
                                      else
                                        Text(
                                          line.text,
                                          style: const TextStyle(
                                            fontSize: 12.5,
                                            color: Colors.white,
                                          ),
                                        ),
                                    ],
                                  ),
                                ),
                              );
                            },
                          ),
                  ),
                  Padding(
                    padding: const EdgeInsets.fromLTRB(10, 4, 6, 10),
                    child: Row(
                      children: [
                        Expanded(
                          child: TextField(
                            controller: _input,
                            maxLength: 120,
                            style: const TextStyle(color: Colors.white, fontSize: 13),
                            decoration: InputDecoration(
                              hintText: widget.game.chatLocked
                                  ? 'گفتگوی متنی قفل است'
                                  : 'پیام…',
                              counterText: '',
                              isDense: true,
                            ),
                            onSubmitted: (_) => _send(),
                            enabled: canType,
                          ),
                        ),
                        // Pointer events, not long-press: a mouse release on the
                        // web cancels a long-press gesture, which is why a hold
                        // there did nothing.
                        Listener(
                          onPointerDown: widget.game.voiceLocked || _busy
                              ? null
                              : (_) => unawaited(_startVoice()),
                          onPointerUp: (_) => unawaited(_finishVoice()),
                          onPointerCancel: (_) => unawaited(_cancelVoice()),
                          child: Padding(
                            padding: const EdgeInsets.all(10),
                            child: _voice.recording
                                ? Text(
                                    '● ${(_voice.elapsedMs / 1000).toStringAsFixed(1)}s',
                                    style: const TextStyle(
                                      fontSize: 12,
                                      color: Color(0xFFF28B82),
                                      fontWeight: FontWeight.w700,
                                    ),
                                  )
                                : widget.game.voiceLocked
                                    ? const Icon(Icons.mic_off_rounded,
                                        size: 24, color: Colors.white38)
                                    : const Icon(Icons.mic_rounded,
                                        size: 24, color: gold),
                          ),
                        ),
                        IconButton(
                          onPressed: canType ? _send : null,
                          color: gold,
                          icon: const Icon(Icons.send_rounded),
                        ),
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
}

/// Shows its child after a short pause, so the deciding trick is seen before the
/// result covers the table.
class _DelayedOverlay extends StatefulWidget {
  const _DelayedOverlay({required this.builder});

  final WidgetBuilder builder;

  @override
  State<_DelayedOverlay> createState() => _DelayedOverlayState();
}

class _DelayedOverlayState extends State<_DelayedOverlay> {
  bool _visible = false;
  Timer? _timer;

  @override
  void initState() {
    super.initState();
    _timer = Timer(const Duration(milliseconds: 1600), () {
      if (mounted) setState(() => _visible = true);
    });
  }

  @override
  void dispose() {
    _timer?.cancel();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    if (!_visible) return const SizedBox.shrink();
    return widget.builder(context);
  }
}

class _Barrier extends StatelessWidget {
  const _Barrier({required this.child});

  final Widget child;

  @override
  Widget build(BuildContext context) {
    return Positioned.fill(
      child: ColoredBox(
        color: Colors.black.withValues(alpha: 0.62),
        child: Center(
          child: Container(
            margin: const EdgeInsets.symmetric(horizontal: 28),
            padding: const EdgeInsets.symmetric(horizontal: 22, vertical: 24),
            decoration: BoxDecoration(
              color: const Color(0xFF0B4736),
              borderRadius: BorderRadius.circular(24),
              border: Border.all(color: gold.withValues(alpha: 0.35)),
            ),
            child: child,
          ),
        ),
      ),
    );
  }
}

class _ErrorBar extends StatelessWidget {
  const _ErrorBar({required this.message});

  final String message;

  @override
  Widget build(BuildContext context) {
    return Positioned(
      left: 16,
      right: 16,
      bottom: 120,
      child: Container(
        padding: const EdgeInsets.symmetric(horizontal: 14, vertical: 10),
        decoration: BoxDecoration(
          color: const Color(0xFF7F1D1D).withValues(alpha: 0.92),
          borderRadius: BorderRadius.circular(14),
        ),
        child: Row(
          children: [
            const Icon(Icons.error_outline_rounded, size: 18, color: Colors.white),
            const SizedBox(width: 8),
            Expanded(
              child: Text(
                message,
                style: const TextStyle(fontSize: 12.5, color: Colors.white),
              ),
            ),
          ],
        ),
      ),
    );
  }
}
