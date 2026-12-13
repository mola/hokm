import 'package:flutter/material.dart';
import 'package:flutter_localizations/flutter_localizations.dart';

import 'game/card_theme.dart';
import 'ui/app_theme.dart';
import 'ui/home_screen.dart';

Future<void> main() async {
  WidgetsFlutterBinding.ensureInitialized();
  await ThemeStore.instance.load();
  runApp(const HokmApp());
}

class HokmApp extends StatelessWidget {
  const HokmApp({super.key});

  @override
  Widget build(BuildContext context) {
    return MaterialApp(
      title: 'حکم',
      debugShowCheckedModeBanner: false,
      theme: buildTheme(),
      locale: const Locale('fa'),
      supportedLocales: const [Locale('fa'), Locale('en')],
      localizationsDelegates: const [
        GlobalMaterialLocalizations.delegate,
        GlobalWidgetsLocalizations.delegate,
        GlobalCupertinoLocalizations.delegate,
      ],
      home: const HomeScreen(),
    );
  }
}
