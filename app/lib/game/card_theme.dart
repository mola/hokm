import 'dart:convert';

import 'package:flutter/material.dart';
import 'package:http/http.dart' as http;
import 'package:shared_preferences/shared_preferences.dart';

import '../net/api.dart';

/// How a card back is drawn. Each theme picks one.
enum CardBackStyle { classic, lattice, moon, wizard, western, glamour }

/// One purchasable card theme.
///
/// The colours are the whole theme: face tint, back palette and the accent used
/// for black suits, so a new theme is data, not new widgets.
class CardThemeDef {
  const CardThemeDef({
    required this.id,
    required this.name,
    required this.price,
    required this.back,
    required this.backBase,
    required this.backAccent,
    required this.faceTint,
    required this.ink,
  });

  final String id;
  final String name;
  final int price; // coins; 0 means free
  final CardBackStyle back;
  final Color backBase;
  final Color backAccent;
  final Color faceTint;
  final Color ink;

  bool get isFree => price == 0;

  factory CardThemeDef.fromJson(Map<String, dynamic> json) => CardThemeDef(
        id: json['id'] as String? ?? '',
        name: json['name'] as String? ?? '',
        price: (json['price'] as num?)?.toInt() ?? 0,
        back: _backFrom(json['back'] as String?),
        backBase: _hexColor(json['backBase'], classicTheme.backBase),
        backAccent: _hexColor(json['backAccent'], classicTheme.backAccent),
        faceTint: _hexColor(json['faceTint'], classicTheme.faceTint),
        ink: _hexColor(json['ink'], classicTheme.ink),
      );
}

/// The free theme, used before the store has loaded.
const CardThemeDef classicTheme = CardThemeDef(
  id: 'classic',
  name: 'بسته ساده',
  price: 0,
  back: CardBackStyle.classic,
  backBase: Color(0xFF7A1420),
  backAccent: Color(0xFFD8B44A),
  faceTint: Color(0xFFFDFCF7),
  ink: Color(0xFF212121),
);

const List<CardThemeDef> cardThemes = [
  classicTheme,
  CardThemeDef(
    id: 'french',
    name: 'بسته فرانسوی',
    price: 20000,
    back: CardBackStyle.lattice,
    backBase: Color(0xFF12224A),
    backAccent: Color(0xFFE3C46A),
    faceTint: Color(0xFFFBF9F2),
    ink: Color(0xFF1B2436),
  ),
  CardThemeDef(
    id: 'sorceress',
    name: 'بسته سوری',
    price: 6000,
    back: CardBackStyle.moon,
    backBase: Color(0xFF3B1B4E),
    backAccent: Color(0xFFE0B7FF),
    faceTint: Color(0xFFFBF7FD),
    ink: Color(0xFF2A1533),
  ),
  CardThemeDef(
    id: 'wizard',
    name: 'بسته جادوگر',
    price: 10000,
    back: CardBackStyle.wizard,
    backBase: Color(0xFF0D3B36),
    backAccent: Color(0xFF8FE3C6),
    faceTint: Color(0xFFF7FBF9),
    ink: Color(0xFF14332E),
  ),
  CardThemeDef(
    id: 'western',
    name: 'بسته وستن',
    price: 8000,
    back: CardBackStyle.western,
    backBase: Color(0xFF5A3517),
    backAccent: Color(0xFFE9C98B),
    faceTint: Color(0xFFFBF4E6),
    ink: Color(0xFF3A2412),
  ),
  // Glamour: black silk, rose gold and a heart.
  CardThemeDef(
    id: 'yeganeh',
    name: 'یگانه خاتون',
    price: 25000,
    back: CardBackStyle.glamour,
    backBase: Color(0xFF170710),
    backAccent: Color(0xFFE8A0BF),
    faceTint: Color(0xFFFFF6FA),
    ink: Color(0xFF3A0D22),
  ),
];

CardBackStyle _backFrom(String? raw) => switch (raw) {
      'lattice' => CardBackStyle.lattice,
      'moon' => CardBackStyle.moon,
      'wizard' => CardBackStyle.wizard,
      'western' => CardBackStyle.western,
      'glamour' => CardBackStyle.glamour,
      _ => CardBackStyle.classic,
    };

Color _hexColor(Object? raw, Color fallback) {
  if (raw is! String) return fallback;
  final cleaned = raw.replaceAll('#', '').trim();
  if (cleaned.length != 6) return fallback;
  final value = int.tryParse(cleaned, radix: 16);
  if (value == null) return fallback;
  return Color(0xFF000000 | value);
}

CardThemeDef themeFromJson(Map<String, dynamic> json) =>
    CardThemeDef.fromJson(json);

CardThemeDef themeById(String id) {
  for (final t in cardThemes) {
    if (t.id == id) return t;
  }
  return classicTheme;
}

/// Owns the wallet, the purchased themes and the selection.
///
/// This wallet is local and seeded for building the shop UI. When store billing
/// lands it becomes a mirror of the server ledger; nothing in the UI assumes
/// otherwise, but no coin here is worth money.
class ThemeStore extends ChangeNotifier {
  ThemeStore._();

  static final ThemeStore instance = ThemeStore._();
  static const String _trialNote = 'سکه آزمایشی';

  static const String _kCoins = 'hokm.coins';
  static const String _kOwned = 'hokm.themes.owned';
  static const String _kSelected = 'hokm.themes.selected';

  int _coins = 250000;
  final Set<String> _owned = {classicTheme.id};
  String _selected = classicTheme.id;
  bool _loaded = false;
  List<CardThemeDef> _catalog = cardThemes;

  int get coins => _coins;
  String get trialNote => _trialNote;
  bool get loaded => _loaded;

  /// Everything the shop offers: fetched from the server, cached, with the
  /// bundled list as the offline fallback.
  List<CardThemeDef> get catalog => _catalog;

  CardThemeDef get theme => _catalog.firstWhere(
        (t) => t.id == _selected,
        orElse: () => _catalog.isEmpty ? classicTheme : _catalog.first,
      );

  bool owns(String id) => _owned.contains(id);

  Future<void> load() async {
    if (_loaded) return;
    try {
      final prefs = await SharedPreferences.getInstance();
      _coins = prefs.getInt(_kCoins) ?? _coins;
      _selected = prefs.getString(_kSelected) ?? _selected;
      final owned = prefs.getStringList(_kOwned);
      if (owned != null) {
        _owned
          ..clear()
          ..addAll(owned)
          ..add(classicTheme.id);
      }
    } catch (_) {
      // A missing store must not break the game; defaults are fine.
    }
    _loaded = true;
    notifyListeners();
    await loadCatalog();
  }

  /// Pulls the theme list so new designs reach the app without a release.
  Future<void> loadCatalog() async {
    try {
      final prefs = await SharedPreferences.getInstance();
      final cached = prefs.getString('hokm.themes.catalog');
      if (cached != null) _applyCatalog(jsonDecode(cached));
    } catch (_) {
      // No cache yet.
    }
    try {
      final base = await resolveApiBase();
      final res = await http
          .get(Uri.parse('$base/v1/store/card-themes'))
          .timeout(const Duration(seconds: 5));
      if (res.statusCode == 200) {
        final body = jsonDecode(res.body) as Map<String, dynamic>;
        _applyCatalog(body['themes']);
        final prefs = await SharedPreferences.getInstance();
        await prefs.setString('hokm.themes.catalog', res.body);
      }
    } catch (_) {
      // Offline: the bundled list stays in place.
    }
    notifyListeners();
  }

  void _applyCatalog(Object? raw) {
    if (raw is! List) return;
    final parsed = <CardThemeDef>[];
    for (final entry in raw) {
      if (entry is Map) {
        final theme = themeFromJson(entry.cast<String, dynamic>());
        if (theme.id.isNotEmpty && theme.name.isNotEmpty) parsed.add(theme);
      }
    }
    if (parsed.isNotEmpty) _catalog = parsed;
  }

  /// Buys and selects a theme. Returns false when the balance is too low.
  Future<bool> buy(CardThemeDef def) async {
    if (owns(def.id)) {
      await select(def.id);
      return true;
    }
    if (_coins < def.price) return false;
    _coins -= def.price;
    _owned.add(def.id);
    _selected = def.id;
    await _save();
    return true;
  }

  Future<void> select(String id) async {
    if (!owns(id)) return;
    _selected = id;
    await _save();
  }

  Future<void> _save() async {
    notifyListeners();
    try {
      final prefs = await SharedPreferences.getInstance();
      await prefs.setInt(_kCoins, _coins);
      await prefs.setStringList(_kOwned, _owned.toList());
      await prefs.setString(_kSelected, _selected);
    } catch (_) {
      // Persisting is best effort; the session keeps working.
    }
  }
}
