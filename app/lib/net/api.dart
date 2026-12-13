import 'package:flutter/foundation.dart';
import 'package:shared_preferences/shared_preferences.dart';

const String _kApiBase = 'hokm.apiBase';

/// Where the API lives.
///
/// Web is served by the Go binary itself, so the origin is correct by
/// construction. Android defaults to the emulator's loopback to the host; a real
/// build points at the deployed host with
/// `--dart-define=HOKM_API=https://hokm.example`.
String get defaultApiBase {
  const configured = String.fromEnvironment('HOKM_API');
  if (configured.isNotEmpty) return configured;
  if (kIsWeb) return Uri.base.origin;
  // Emulator loopback. On a real phone this is unreachable, which is why the
  // address is editable in the app and remembered.
  return 'http://10.0.2.2:8080';
}

/// Where the app should talk to: the address saved in the app, else the default.
Future<String> resolveApiBase() async {
  try {
    final prefs = await SharedPreferences.getInstance();
    final saved = prefs.getString(_kApiBase);
    if (saved != null && saved.trim().isNotEmpty) return normalizeApiBase(saved);
  } catch (_) {
    // No store: fall through to the default.
  }
  return defaultApiBase;
}

/// Stores a new server address for the next request.
Future<void> saveApiBase(String url) async {
  try {
    final prefs = await SharedPreferences.getInstance();
    final normalized = normalizeApiBase(url);
    if (normalized.isEmpty) {
      await prefs.remove(_kApiBase);
    } else {
      await prefs.setString(_kApiBase, normalized);
    }
  } catch (_) {
    // Best effort; the caller reconnects with what it has.
  }
}

/// Accepts "192.168.1.5:8080" as well as a full URL.
String normalizeApiBase(String url) {
  var value = url.trim();
  if (value.isEmpty) return value;
  if (!value.startsWith('http://') && !value.startsWith('https://')) {
    value = 'http://$value';
  }
  while (value.endsWith('/')) {
    value = value.substring(0, value.length - 1);
  }
  return value;
}
