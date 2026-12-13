import 'package:flutter/foundation.dart';
import 'package:flutter/services.dart';

import 'copy_text_web.dart' if (dart.library.io) 'copy_text_stub.dart';

/// Puts [text] on the clipboard and says whether it got there.
///
/// A page opened over plain HTTP (not HTTPS, not localhost) has no clipboard
/// API in the browser, so the web build falls back to an old-style copy and,
/// failing that, the caller can tell the player to copy by hand.
Future<bool> copyText(String text) async {
  if (kIsWeb) return copyTextWeb(text);
  try {
    await Clipboard.setData(ClipboardData(text: text));
    return true;
  } catch (_) {
    return false;
  }
}
