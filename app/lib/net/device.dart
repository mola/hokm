import 'dart:math';

import 'package:shared_preferences/shared_preferences.dart';

const String _kDevice = 'hokm.device';

/// The device identity used for guest sessions.
///
/// It is stored, not generated per launch, so a player keeps the same account —
/// and therefore the same seat at a table — across restarts.
Future<String> deviceId() async {
  try {
    final prefs = await SharedPreferences.getInstance();
    final existing = prefs.getString(_kDevice);
    if (existing != null && existing.length >= 8) return existing;

    final rnd = Random.secure();
    final id = List.generate(
      24,
      (_) => rnd.nextInt(256).toRadixString(16).padLeft(2, '0'),
    ).join();
    await prefs.setString(_kDevice, id);
    return id;
  } catch (_) {
    // No store available (tests): a session-only identity is fine.
    final rnd = Random.secure();
    return List.generate(
      24,
      (_) => rnd.nextInt(256).toRadixString(16).padLeft(2, '0'),
    ).join();
  }
}
