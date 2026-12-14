import 'dart:js_interop';
import 'dart:typed_data';

import 'package:web/web.dart' show AudioContext, Event, document;

class LiveOutput {
  AudioContext? _context;
  final _next = List.filled(4, 0.0);
  late final _unlock = ((Event _) {
    _context?.resume().toDart.ignore();
  }).toJS;

  AudioContext _open() {
    final context = AudioContext();
    document.addEventListener('click', _unlock, true.toJS);
    return context;
  }

  void play(int seat, Uint8List pcm) {
    final context = _context ??= _open();
    final now = context.currentTime;
    if (_next[seat] - now >= 0.3) return;
    final buffer = context.createBuffer(1, 1600, 16000);
    final samples = Float32List(1600);
    final bytes = ByteData.sublistView(pcm);
    for (var i = 0; i < samples.length; i++) {
      samples[i] = bytes.getInt16(i * 2, Endian.little) / 32768;
    }
    buffer.copyToChannel(samples.toJS, 0);
    final source = context.createBufferSource()..buffer = buffer;
    source.connect(context.destination);
    final start = _next[seat] > now ? _next[seat] : now + 0.04;
    source.start(start);
    _next[seat] = start + buffer.duration;
  }

  void close() {
    if (_context == null) return;
    document.removeEventListener('click', _unlock, true.toJS);
    _context!.close().toDart.ignore();
    _context = null;
    _next.fillRange(0, 4, 0.0);
  }
}
