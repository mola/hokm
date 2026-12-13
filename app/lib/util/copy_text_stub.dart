import 'package:flutter/services.dart';

Future<bool> copyTextWeb(String text) async {
  await Clipboard.setData(ClipboardData(text: text));
  return true;
}
