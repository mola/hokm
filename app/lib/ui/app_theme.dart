import 'package:flutter/material.dart';

/// Table felt and accents. The palette is deliberately dark so white cards and
/// the gold accents carry the contrast, which survives cheap phone screens.
const Color feltDark = Color(0xFF06382A);
const Color feltLight = Color(0xFF0E5C45);
const Color gold = Color(0xFFD8B44A);
const Color ink = Color(0xFF10221C);
const Color cardFace = Color(0xFFFDFCF7);
const Color cardBlack = Color(0xFF212121);

ThemeData buildTheme() {
  final scheme = ColorScheme.fromSeed(
    seedColor: gold,
    brightness: Brightness.dark,
  ).copyWith(
    primary: gold,
    secondary: const Color(0xFF6FBF8B),
    surface: feltDark,
  );

  final base = ThemeData(
    brightness: Brightness.dark,
    useMaterial3: true,
    colorScheme: scheme,
  );

  return base.copyWith(
    textTheme: base.textTheme.apply(
      fontFamily: 'Vazirmatn',
      bodyColor: Colors.white,
      displayColor: Colors.white,
    ),
    elevatedButtonTheme: ElevatedButtonThemeData(
      style: ElevatedButton.styleFrom(
        backgroundColor: gold,
        foregroundColor: ink,
        minimumSize: const Size.fromHeight(52),
        shape: RoundedRectangleBorder(borderRadius: BorderRadius.circular(16)),
        textStyle: const TextStyle(
          fontFamily: 'Vazirmatn',
          fontWeight: FontWeight.w700,
          fontSize: 16,
        ),
      ),
    ),
    outlinedButtonTheme: OutlinedButtonThemeData(
      style: OutlinedButton.styleFrom(
        foregroundColor: Colors.white,
        side: const BorderSide(color: Colors.white24),
        minimumSize: const Size.fromHeight(52),
        shape: RoundedRectangleBorder(borderRadius: BorderRadius.circular(16)),
      ),
    ),
    appBarTheme: const AppBarTheme(
      backgroundColor: Colors.transparent,
      elevation: 0,
      centerTitle: true,
    ),
  );
}

/// The app shell: dark burgundy with gold trim, matching the table frame.
const BoxDecoration feltBackground = BoxDecoration(
  gradient: LinearGradient(
    begin: Alignment.topCenter,
    end: Alignment.bottomCenter,
    colors: [Color(0xFF3A0A11), Color(0xFF1B0407)],
  ),
);
