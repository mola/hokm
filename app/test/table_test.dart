import 'dart:math' as math;

import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:hokm_app/engine/table_view.dart';
import 'package:hokm_app/game/game_controller.dart';
import 'package:hokm_app/game/online_game.dart';
import 'package:hokm_app/ui/play_effects.dart';
import 'package:hokm_app/ui/table_screen.dart';
import 'package:hokm_app/ui/widgets/playing_card.dart';

/// A controller that hands the table a fixed view, so the widgets can be
/// checked without a real match.
class _Stub extends GameController {
  _Stub(this._view);

  final TableView _view;

  @override
  TableView? get view => _view;
  @override
  String? get error => null;
  @override
  bool get isOnline => false;
  @override
  bool get busy => false;
  @override
  SeatInfo? seatInfo(int seat) =>
      SeatInfo(seat: seat, kind: seat == _view.you ? 'human' : 'bot', conn: 'online');

  @override
  Future<void> playCard(String card) async {}
  @override
  Future<void> chooseTrump(String suit) async {}
  @override
  Future<void> nextRound() async {}
  @override
  Future<void> newMatch() async {}
}

Map<String, dynamic> _viewJson({
  required List<Map<String, dynamic>> trick,
  Map<String, dynamic>? lastTrick,
  String phase = 'play',
  bool over = false,
}) => {
    'game': 'hokm',
    'phase': phase,
    'round': 1,
    'hakem': 0,
    'trump': 'S',
    'turn': 0,
    'you': 0,
    'hand': ['H2', 'H3', 'H4', 'H5', 'H6', 'H7', 'H8', 'H9', 'HT', 'HJ', 'HQ', 'HK', 'HA'],
    'counts': [13, 12, 12, 12],
    'trick': trick,
    'leader': 0,
    'teamTricks': [1, 0],
    'scores': [0, 0],
    'legal': ['H2'],
    'lastTrick': lastTrick,
    'winnerTeam': -1,
    'over': over,
    'deckHash': 'ab' * 32,
    'turnSeconds': 25,
    'restCount': 0,
  'rounds': const [],
};

TableView _view({
  required List<Map<String, dynamic>> trick,
  Map<String, dynamic>? lastTrick,
  String phase = 'play',
  bool over = false,
}) => TableView.fromJson(
      _viewJson(trick: trick, lastTrick: lastTrick, phase: phase, over: over),
    );

bool _renders(WidgetTester tester, String code) {
  return tester.any(
    find.byWidgetPredicate((w) => w is PlayingCard && w.code == code),
  );
}

class _OnlineTable extends OnlineGame {
  @override
  final TableView view = _view(trick: const []);

  @override
  OnlinePhase get phase => OnlinePhase.playing;
}

void main() {
  testWidgets('live mic is opt-in and independent of clips and chat', (tester) async {
    final game = _OnlineTable();
    addTearDown(game.dispose);
    await tester.pumpWidget(MaterialApp(home: TableScreen(controller: game)));
    expect(game.onLiveAudio, isNull);
    await game.createRoom(chatLocked: true, voiceLocked: true, liveAudio: true);
    await tester.pump();
    expect(find.text('نگه دار و حرف بزن'), findsOneWidget);
    expect(game.onLiveAudio, isNotNull);
    expect(find.text('گفتگو'), findsNothing);
    await game.leaveRoom();
    await tester.pump();
    expect(game.onLiveAudio, isNull);
  });

  for (final chat in [false, true]) {
    for (final voice in [false, true]) {
      testWidgets('room locks: text=$chat, voice=$voice', (tester) async {
        final game = _OnlineTable();
        addTearDown(game.dispose);
        await game.createRoom(chatLocked: chat, voiceLocked: voice);
        await tester.pumpWidget(MaterialApp(home: TableScreen(controller: game)));
        if (chat && voice) {
          expect(find.byIcon(Icons.chat_bubble_outline_rounded), findsNothing);
          return;
        }
        await tester.tap(find.text('گفتگو'));
        await tester.pumpAndSettle();
        expect(tester.widget<TextField>(find.byType(TextField)).enabled, !chat);
        final send = find.widgetWithIcon(IconButton, Icons.send_rounded);
        expect(tester.widget<IconButton>(send).onPressed != null, !chat);
        expect(find.byIcon(Icons.mic_rounded), voice ? findsNothing : findsOneWidget);
      });
    }
  }

  _botTakeoverMain();
  _namesMain();
  _shoutMain();

  testWidgets('the completed trick stays on the table', (tester) async {
    // The engine clears the live trick as soon as it resolves. The view still
    // carries it as lastTrick, and the fourth card must be visible.
    final view = _view(
      trick: const [],
      lastTrick: {
        'leader': 1,
        'plays': [
          {'seat': 1, 'card': 'C9'},
          {'seat': 2, 'card': 'C7'},
          {'seat': 3, 'card': 'C5'},
          {'seat': 0, 'card': 'S2'},
        ],
        'winner': 0,
        'team': 0,
      },
    );

    await tester.pumpWidget(MaterialApp(home: TableScreen(controller: _Stub(view))));
    await tester.pump();

    for (final code in ['C9', 'C7', 'C5', 'S2']) {
      expect(_renders(tester, code), isTrue, reason: '$code must be on the table');
    }
  });

  testWidgets('a trick under way shows the cards already played', (tester) async {
    final view = _view(
      trick: [
        {'seat': 1, 'card': 'DK'},
      ],
    );

    await tester.pumpWidget(MaterialApp(home: TableScreen(controller: _Stub(view))));
    await tester.pump();

    expect(_renders(tester, 'DK'), isTrue);
    // Seats that have not played still show their hand size.
    expect(find.text('12'), findsWidgets);
  });
}

void _botTakeoverMain() {
  testWidgets('a seat a bot took over is not shown as its human', (tester) async {
    final view = TableView.fromJson({
      'game': 'hokm',
      'phase': 'play',
      'round': 1,
      'hakem': 0,
      'trump': 'S',
      'turn': 0,
      'you': 0,
      'hand': ['H2'],
      'counts': [1, 12, 13, 13],
      'trick': const [],
      'leader': 0,
      'teamTricks': [0, 0],
      'scores': [0, 0],
      'legal': ['H2'],
      'winnerTeam': -1,
      'over': false,
      'deckHash': 'ab' * 32,
      'turnSeconds': 25,
      'restCount': 0,
      'rounds': const [],
    });

    final stub = _TakeoverStub(view);
    await tester.pumpWidget(MaterialApp(home: TableScreen(controller: stub)));
    await tester.pump();

    // The partner seat belongs to a human who dropped; a bot is playing it.
    expect(find.text('علی (ربات)'), findsOneWidget);
  });
}

class _TakeoverStub extends _Stub {
  _TakeoverStub(super.view);

  @override
  SeatInfo? seatInfo(int seat) {
    if (seat == (view!.you + 2) % 4) {
      return const SeatInfo(
        seat: 2,
        kind: 'human',
        conn: 'bot_takeover',
        name: 'علی',
      );
    }
    return super.seatInfo(seat);
  }
}

/// A named table, online, where seat 0 is this device.
class _Named extends _Stub {
  _Named(super._view);

  String? played;
  bool online = true;

  @override
  bool get isOnline => online;
  @override
  SeatInfo? seatInfo(int seat) => SeatInfo(
        seat: seat,
        kind: 'human',
        conn: 'online',
        name: const ['من', 'سارا', 'رضا', 'مریم'][seat],
        userId: seat == 0 ? 'me' : 'u$seat',
      );
  @override
  Future<void> playCard(String card) async => played = card;
}

Future<void> _namedTable(WidgetTester tester, _Named game) async {
  tester.view.devicePixelRatio = 3;
  tester.view.physicalSize = const Size(1080, 1920);
  addTearDown(tester.view.reset);
  await tester.pumpWidget(MaterialApp(home: TableScreen(controller: game)));
  await tester.pump();
}

void _namesMain() {
  testWidgets('RTL names follow played cards from every seat', (tester) async {
    const cards = ['C9', 'C7', 'C5', 'S2'];
    for (var you = 0; you < 4; you++) {
      final game = _Named(TableView.fromJson({
        ..._viewJson(trick: [
          for (var seat = 0; seat < 4; seat++)
            {'seat': seat, 'card': cards[seat]},
        ]),
        'turn': you,
        'you': you,
      }));
      await tester.pumpWidget(MaterialApp(
        home: Directionality(
          textDirection: TextDirection.rtl,
          child: TableScreen(controller: game),
        ),
      ));
      Offset card(int seat) => tester.getCenter(find.byWidgetPredicate(
          (widget) => widget is AnimatedTrickCard && widget.code == cards[seat]));
      Offset name(int seat) =>
          tester.getCenter(find.text(game.seatInfo(seat)!.name));
      final left = (you + 1) % 4;
      final partner = (you + 2) % 4;
      final right = (you + 3) % 4;
      expect(name(left).dx, lessThan(card(left).dx));
      expect(name(right).dx, greaterThan(card(right).dx));
      expect(name(partner).dy, lessThan(card(partner).dy));
      expect(card(you).dy, greaterThan(card(left).dy));
    }
  });

  testWidgets('seats are named, not labelled by role', (tester) async {
    await _namedTable(tester, _Named(_view(trick: const [])));

    expect(find.text('سارا'), findsOneWidget);
    expect(find.text('مریم'), findsOneWidget);
    expect(find.textContaining('رقیب'), findsNothing);
    expect(find.textContaining('شریک'), findsNothing);
  });

  testWidgets('whose turn it is is shown by name', (tester) async {
    final view = TableView.fromJson(
      Map.of(_viewJson(trick: const []))..['turn'] = 1,
    );
    await _namedTable(tester, _Named(view));

    expect(find.text('سارا'), findsWidgets);
    expect(find.text('شما'), findsNothing);
  });

  testWidgets('a chosen shout rides along with the next card', (tester) async {
    final game = _Named(_view(trick: const []));
    await _namedTable(tester, game);

    const shout = PlayEffect.laugh;
    await tester.tap(find.text(shout.caption));
    await tester.pump();
    await tester.tap(find.byWidgetPredicate(
        (w) => w is PlayingCard && w.code == 'H2'));
    await tester.pump();

    expect(game.played, 'H2');
    expect(find.text('${shout.emoji} ${shout.caption}'), findsOneWidget);

    // Let the shout's own timer run out before the test ends.
    await tester.pump(const Duration(seconds: 2));
    await tester.pumpWidget(const SizedBox.shrink());
  });

  testWidgets('a card played without a shout stays quiet', (tester) async {
    final game = _Named(_view(trick: const []));
    await _namedTable(tester, game);

    await tester.tap(find.byWidgetPredicate(
        (w) => w is PlayingCard && w.code == 'H2'));
    await tester.pump();

    expect(game.played, 'H2');
    expect(find.byType(ShoutBubble), findsNothing);
  });
}

void _shoutMain() {
  test('a random shout clip is never the one before it', () {
    final random = math.Random(7);
    var last = randomShoutClips(random);
    for (var i = 0; i < 50; i++) {
      final clip = randomShoutClips(random, last: last);
      expect(shoutClips, contains(clip));
      expect(clip, isNot(last));
      last = clip;
    }
  });
}
