import 'package:flutter/foundation.dart';
import 'package:shared_preferences/shared_preferences.dart';

/// The signed-in account, shared by the realtime socket and the REST client.
///
/// A guest session is also stored: it is what keeps a player's name, friends and
/// seat identity when they come back.
class Session extends ChangeNotifier {
  Session._();

  static final Session instance = Session._();

  static const String _kToken = 'hokm.session.token';
  static const String _kUser = 'hokm.session.user';
  static const String _kName = 'hokm.session.name';
  static const String _kCode = 'hokm.session.friendCode';
  static const String _kGuest = 'hokm.session.isGuest';
  static const String _kAvatar = 'hokm.session.avatar';

  String? token;
  String? userId;
  String? displayName;
  String? friendCode;
  String? avatar;
  bool isGuest = true;
  bool loaded = false;

  bool get signedIn => token != null;
  bool get hasAccount => token != null && !isGuest;

  Future<void> load() async {
    if (loaded) return;
    loaded = true;
    try {
      final prefs = await SharedPreferences.getInstance();
      token = prefs.getString(_kToken);
      userId = prefs.getString(_kUser);
      displayName = prefs.getString(_kName);
      friendCode = prefs.getString(_kCode);
      isGuest = prefs.getBool(_kGuest) ?? true;
      avatar = prefs.getString(_kAvatar);
    } catch (_) {
      // No store: stay signed out.
    }
    notifyListeners();
  }

  Future<void> save({
    required String accessToken,
    required String id,
    required String name,
    required String code,
    required bool guest,
    String? avatarToken,
  }) async {
    token = accessToken;
    userId = id;
    displayName = name;
    friendCode = code;
    isGuest = guest;
    if (avatarToken != null && avatarToken.isNotEmpty) avatar = avatarToken;
    notifyListeners();
    try {
      final prefs = await SharedPreferences.getInstance();
      await prefs.setString(_kToken, accessToken);
      await prefs.setString(_kUser, id);
      await prefs.setString(_kName, name);
      await prefs.setString(_kCode, code);
      await prefs.setBool(_kGuest, guest);
      if (avatar != null) await prefs.setString(_kAvatar, avatar!);
    } catch (_) {
      // Memory-only session is still usable.
    }
  }

  Future<void> rename(String name) async {
    displayName = name;
    notifyListeners();
    try {
      final prefs = await SharedPreferences.getInstance();
      await prefs.setString(_kName, name);
    } catch (_) {}
  }

  Future<void> setAvatar(String token) async {
    avatar = token;
    notifyListeners();
    try {
      final prefs = await SharedPreferences.getInstance();
      await prefs.setString(_kAvatar, token);
    } catch (_) {}
  }

  Future<void> clear() async {
    token = null;
    userId = null;
    displayName = null;
    friendCode = null;
    avatar = null;
    isGuest = true;
    notifyListeners();
    try {
      final prefs = await SharedPreferences.getInstance();
      for (final key in [_kToken, _kUser, _kName, _kCode, _kGuest]) {
        await prefs.remove(key);
      }
    } catch (_) {}
  }
}
