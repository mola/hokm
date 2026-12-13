import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:hokm_app/engine/table_view.dart';
import 'package:hokm_app/ui/home_screen.dart';
import 'package:hokm_app/ui/widgets/playing_card.dart';

void main() {
  Future<void> showHome(WidgetTester tester, Size size) async {
    tester.view.devicePixelRatio = 1;
    tester.view.physicalSize = size;
    addTearDown(tester.view.reset);
    await tester.pumpWidget(const MaterialApp(home: HomeScreen()));
  }

  for (final (name, size) in [
    ('portrait', const Size(1080, 1920)),
    ('landscape', const Size(1920, 1080)),
  ]) {
    testWidgets('home screen offers the game in $name', (tester) async {
      await showHome(tester, size);

      for (final label in [
        'شروع بازی',
        'بازی آنلاین',
        'فروشگاه',
        'دستاوردها و تورنمنت',
        'دوستان',
      ]) {
        expect(find.text(label), findsOneWidget, reason: label);
      }
      expect(tester.takeException(), isNull);
    });
  }

  testWidgets('portrait home draws its own title', (tester) async {
    await showHome(tester, const Size(1080, 1920));
    expect(find.text('حکم'), findsOneWidget);
  });

  test('view parsing keeps the seat, the trick and legality', () {
    final view = TableView.fromJson({
      'game': 'hokm',
      'phase': 'play',
      'round': 2,
      'hakem': 1,
      'trump': 'S',
      'turn': 0,
      'you': 0,
      'hand': ['S2', 'H9'],
      'counts': [2, 3, 3, 3],
      'trick': [
        {'seat': 1, 'card': 'C7'},
      ],
      'leader': 1,
      'teamTricks': [3, 2],
      'scores': [1, 0],
      'legal': ['S2'],
      'lastTrick': null,
      'winnerTeam': -1,
      'over': false,
      'deckHash': 'ab' * 32,
      'turnSeconds': 25,
      'restCount': 0,
      'rounds': [],
    });

    expect(view.isMyTurn, isTrue);
    expect(view.mustChooseTrump, isFalse);
    expect(view.myTeam, 0);
    expect(view.cardOf(1), 'C7');
    expect(view.cardOf(2), isNull);
    expect(view.legal, ['S2']);
    expect(view.counts[3], 3);
  });

  test('card codes render the way players read them', () {
    expect(CardCode.rankLabel('ST'), '10');
    expect(CardCode.rankLabel('SA'), 'A');
    expect(CardCode.isRed('H9'), isTrue);
    expect(CardCode.isRed('S9'), isFalse);
    expect(CardCode.suitOfCard('DA'), '♦');
    expect(CardCode.suitPersian('S'), 'پیک');
  });
}
