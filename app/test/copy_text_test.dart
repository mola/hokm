import 'package:flutter/services.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:hokm_app/util/copy_text.dart';

void main() {
  TestWidgetsFlutterBinding.ensureInitialized();

  test('copy puts the code on the clipboard', () async {
    String? copied;
    TestDefaultBinaryMessengerBinding.instance.defaultBinaryMessenger
        .setMockMethodCallHandler(SystemChannels.platform, (call) async {
      if (call.method == 'Clipboard.setData') {
        copied = (call.arguments as Map)['text'] as String;
      }
      return null;
    });

    expect(await copyText('AB12'), isTrue);
    expect(copied, 'AB12');
  });

  test('a refused copy is reported, not thrown', () async {
    TestDefaultBinaryMessengerBinding.instance.defaultBinaryMessenger
        .setMockMethodCallHandler(SystemChannels.platform, (call) async {
      throw PlatformException(code: 'denied');
    });

    expect(await copyText('AB12'), isFalse);
  });
}
