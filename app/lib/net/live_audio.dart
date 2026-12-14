import 'dart:async';
import 'dart:convert';
import 'dart:math';

import 'package:flutter/foundation.dart';
import 'package:flutter/widgets.dart';
import 'package:record/record.dart';

import 'live_output_android.dart'
    if (dart.library.js_interop) 'live_output_web.dart';

class LiveAudio with WidgetsBindingObserver {
  LiveAudio() {
    WidgetsBinding.instance.addObserver(this);
  }

  static const _size = 3200;
  final _output = LiveOutput();
  AudioRecorder? _recorder;
  Future<void> _closing = Future.value();
  int _generation = 0;
  bool _disposed = false;
  bool _hidden = false;

  Future<bool> start(void Function(String) send) async {
    if (_disposed || _hidden || _recorder != null) return false;
    final generation = ++_generation;
    await _closing;
    if (generation != _generation) return false;
    final recorder = _recorder = AudioRecorder();
    void finish() {
      if (_recorder == recorder) unawaited(stop());
    }

    try {
      if (!kIsWeb && !await recorder.hasPermission()) {
        finish();
        return false;
      }
      if (_recorder != recorder) return false;
      final stream = await recorder.startStream(
        const RecordConfig(
          encoder: AudioEncoder.pcm16bits,
          sampleRate: 16000,
          numChannels: 1,
          echoCancel: true,
          noiseSuppress: true,
        ),
      );
      if (_recorder != recorder) return false;
      final frame = Uint8List(_size);
      var used = 0;
      stream.listen(
        (bytes) {
          var offset = 0;
          while (offset < bytes.length && _recorder == recorder) {
            final count = min(_size - used, bytes.length - offset);
            frame.setRange(used, used + count, bytes, offset);
            used += count;
            offset += count;
            if (used == _size) {
              used = 0;
              send(base64Encode(frame));
            }
          }
        },
        onDone: finish,
        onError: (Object _) => finish(),
        cancelOnError: true,
      );
      return true;
    } catch (_) {
      finish();
      return false;
    }
  }

  Future<void> stop() {
    _generation++;
    final recorder = _recorder;
    _recorder = null;
    if (recorder != null) {
      _closing = recorder.dispose().catchError((Object _) {});
    }
    return _closing;
  }

  void play(int seat, String base64) {
    if (_disposed ||
        _hidden ||
        seat < 0 ||
        seat >= 4 ||
        base64.length != 4268) {
      return;
    }
    try {
      final pcm = base64Decode(base64);
      if (pcm.length == _size) _output.play(seat, pcm);
    } on FormatException {
      return;
    }
  }

  @override
  void didChangeAppLifecycleState(AppLifecycleState state) {
    _hidden =
        state == AppLifecycleState.hidden ||
        state == AppLifecycleState.paused ||
        state == AppLifecycleState.detached;
    if (_hidden) {
      unawaited(stop());
      _output.close();
    }
  }

  void dispose() {
    if (_disposed) return;
    _disposed = true;
    WidgetsBinding.instance.removeObserver(this);
    unawaited(stop());
    _output.close();
  }
}
