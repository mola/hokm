import 'package:flutter/services.dart';

class LiveOutput {
  static const _channel = MethodChannel('ir.hokm/live_audio');
  final _pending = List.filled(4, 0);
  bool _open = false;

  Future<void> play(int seat, Uint8List pcm) async {
    if (_pending[seat] >= 3) return;
    _open = true;
    _pending[seat]++;
    try {
      await _channel.invokeMethod<void>('play', [seat, pcm]);
    } on PlatformException {
      return;
    } on MissingPluginException {
      return;
    } finally {
      _pending[seat]--;
    }
  }

  void close() {
    if (!_open) return;
    _open = false;
    _channel.invokeMethod<void>('close').ignore();
  }
}
