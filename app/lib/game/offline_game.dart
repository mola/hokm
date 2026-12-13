import 'dart:async';


import '../engine/engine_channel.dart';
import '../engine/table_view.dart';
import 'game_controller.dart';

/// Drives one offline match against three bots.
///
/// The engine is authoritative: this class only forwards taps, asks the engine
/// for a bot move when the turn belongs to a bot, and keeps the latest document
/// and view. It never decides legality, so a rule change never touches Dart.
class OfflineGame extends GameController {
  OfflineGame({this.level = 2});

  /// 1 easy, 2 normal, 3 hard. Mirrors the engine's levels.
  final int level;

  final EngineChannel _engine = EngineChannel();

  Map<String, dynamic>? _doc;
  TableView? _view;
  String? _error;
  String _commitment = '';
  bool _busy = false;
  bool _disposed = false;
  Timer? _botTimer;
  DateTime? _holdUntil;

  @override
  TableView? get view => _view;

  @override
  String? get error => _error;

  String get commitment => _commitment;

  @override
  bool get busy => _busy;

  @override
  bool get isOnline => false;

  /// Every seat but mine is a bot, and the UI says so.
  @override
  SeatInfo? seatInfo(int seat) {
    final me = _view?.you ?? 0;
    return SeatInfo(
      seat: seat,
      kind: seat == me ? 'human' : 'bot',
      conn: 'online',
    );
  }

  @override
  Future<void> newMatch() => start();

  Future<void> start({String? seed}) async {
    _botTimer?.cancel();
    _holdUntil = null;
    await _guard(() async {
      final res = await _engine.invoke('open', {
        'game': 'hokm',
        'seed': seed,
        'seat': 0,
        'config': {'matchTargetPoints': 7},
      });
      _doc = (res['doc'] as Map).cast<String, dynamic>();
      _view = TableView.fromJson((res['view'] as Map).cast<String, dynamic>());
      try {
        final c = await _engine.invoke('commitment', {'doc': _doc});
        _commitment = (c['commitment'] as String?) ?? '';
      } catch (_) {
        _commitment = '';
      }
      _notify();
    });
  }

  Future<void> playCard(String card) async {
    final view = _view;
    if (view == null || !view.isMyTurn) return;
    await _guard(() => _apply({'kind': 'play', 'seat': view.you, 'card': card}));
  }

  Future<void> chooseTrump(String suit) async {
    final view = _view;
    if (view == null || !view.mustChooseTrump) return;
    await _guard(() => _apply({'kind': 'hokm', 'seat': view.you, 'suit': suit}));
  }

  Future<void> nextRound() async {
    final view = _view;
    if (view == null || !view.roundOver) return;
    await _guard(() => _apply({'kind': 'next', 'seat': view.you}));
  }

  Future<void> _apply(Map<String, dynamic> move) async {
    final res = await _engine.invoke(
      'apply',
      {'doc': _doc, 'move': move, 'viewSeat': 0},
    );
    _doc = (res['doc'] as Map).cast<String, dynamic>();
    _view = TableView.fromJson((res['view'] as Map).cast<String, dynamic>());

    // A completed trick is cleared from the engine state immediately. Hold the
    // next action long enough for the player to see the fourth card and who
    // took the trick.
    if (_view!.trick.isEmpty && _view!.lastTrick != null) {
      _holdUntil = DateTime.now().add(const Duration(milliseconds: 1500));
    }
    _notify();
  }

  /// Queues one bot move, then re-checks: after it lands, the next seat may be a
  /// bot too, and the chain continues until it is the human's turn or the round
  /// is over.
  void _scheduleBots() {
    _botTimer?.cancel();
    final view = _view;
    if (view == null || _disposed || _busy) return;
    if (view.over || view.roundOver) return;
    if (view.isMyTurn) return;

    var wait = const Duration(milliseconds: 900);
    final hold = _holdUntil;
    if (hold != null) {
      final left = hold.difference(DateTime.now());
      if (left > Duration.zero) wait = left;
      _holdUntil = null;
    }

    _botTimer = Timer(wait, () async {
      if (_disposed) return;
      final current = _view;
      if (current == null || current.isMyTurn || current.over || current.roundOver) {
        return;
      }
      await _guard(() async {
        final res = await _engine.invoke('bot', {
          'doc': _doc,
          'seat': current.turn,
          'level': level,
          'seed': DateTime.now().microsecondsSinceEpoch % 1000000,
        });
        await _apply((res['move'] as Map).cast<String, dynamic>());
      });
    });
  }

  Future<void> _guard(Future<void> Function() body) async {
    if (_busy) return;
    _busy = true;
    _error = null;
    _notify();
    try {
      await body();
    } catch (e) {
      _error = e is EngineException ? _persianError(e) : e.toString();
    } finally {
      _busy = false;
      _notify();
    }
    // The chain is scheduled only once the guard has released, otherwise the
    // next bot move would be dropped by the busy check.
    _scheduleBots();
  }

  String _persianError(EngineException e) {
    return switch (e.code) {
      'not_your_turn' => 'نوبت شما نیست',
      'illegal_move' => 'این حرکت مجاز نیست',
      'card_not_in_hand' => 'این کارت در دست شما نیست',
      'match_over' => 'بازی تمام شده است',
      'platform' => 'موتور بازی در دسترس نیست (نسخه اندروید را اجرا کنید)',
      _ => e.message,
    };
  }

  void _notify() {
    if (!_disposed) notifyListeners();
  }

  @override
  void dispose() {
    _disposed = true;
    _botTimer?.cancel();
    super.dispose();
  }
}
