import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:hokm_app/ui/shop_screen.dart';

void main() {
  testWidgets('the shop uses the width: one row of tiles on a wide screen',
      (tester) async {
    tester.view.physicalSize = const Size(1600, 900);
    tester.view.devicePixelRatio = 1.0;
    addTearDown(tester.view.reset);

    await tester.pumpWidget(const MaterialApp(home: ShopScreen()));
    await tester.pump();

    // With a capped tile width at least four designs share the first row on a
    // 1600px screen; the old fixed two-column grid put the third one below.
    final first = tester.getTopLeft(find.text('بسته ساده')).dy;
    final fourth = tester.getTopLeft(find.text('بسته سوری')).dy;
    expect((first - fourth).abs(), lessThan(6));
  });

  testWidgets('the catalogue includes a design from the server list',
      (tester) async {
    await tester.pumpWidget(const MaterialApp(home: ShopScreen()));
    await tester.pump();

    expect(find.text('یگانه خاتون'), findsOneWidget);
  });
}
