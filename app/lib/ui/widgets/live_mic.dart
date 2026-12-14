import 'dart:async';

import 'package:flutter/material.dart';

import '../../game/online_game.dart';
import '../../net/live_audio.dart';
import '../app_theme.dart';

class LiveMic extends StatefulWidget {
  const LiveMic({super.key, required this.game});

  final OnlineGame game;

  @override
  State<LiveMic> createState() => _LiveMicState();
}

class _LiveMicState extends State<LiveMic> {
  final _audio = LiveAudio();
  late final AppLifecycleListener _lifecycle;
  int? _pointer;
  bool _sending = false;

  @override
  void initState() {
    super.initState();
    widget.game.onLiveAudio = _audio.play;
    _lifecycle = AppLifecycleListener(onInactive: _stop);
  }

  Future<void> _start(PointerDownEvent event) async {
    if (_pointer != null) return;
    final pointer = event.pointer;
    setState(() => _pointer = pointer);
    final ready = await _audio.start((chunk) {
      if (mounted && _pointer == pointer) widget.game.sendLiveAudio(chunk);
    });
    if (!mounted || _pointer != pointer) return;
    if (ready) {
      setState(() => _sending = true);
    } else {
      _stop();
      ScaffoldMessenger.of(context).showSnackBar(
        const SnackBar(content: Text('دسترسی به میکروفون را بررسی کنید')),
      );
    }
  }

  void _stop() {
    if (_pointer == null) return;
    setState(() {
      _pointer = null;
      _sending = false;
    });
    unawaited(_audio.stop());
  }

  @override
  void dispose() {
    widget.game.onLiveAudio = null;
    _pointer = null;
    _lifecycle.dispose();
    _audio.dispose();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    return Listener(
      behavior: HitTestBehavior.opaque,
      onPointerDown: _start,
      onPointerUp: (event) {
        if (event.pointer == _pointer) _stop();
      },
      onPointerCancel: (event) {
        if (event.pointer == _pointer) _stop();
      },
      child: Container(
        constraints: const BoxConstraints(minHeight: 48),
        padding: const EdgeInsets.symmetric(horizontal: 10),
        decoration: BoxDecoration(
          color: _sending ? Colors.red.shade800 : const Color(0xCC120306),
          borderRadius: BorderRadius.circular(20),
          border: Border.all(color: gold.withValues(alpha: 0.4)),
        ),
        child: Row(
          mainAxisSize: MainAxisSize.min,
          children: [
            Icon(_sending ? Icons.graphic_eq : Icons.mic_none, color: gold, size: 18),
            const SizedBox(width: 4),
            Text(
              _sending ? 'در حال پخش' : _pointer == null ? 'نگه دار و حرف بزن' : 'در حال اتصال',
              style: const TextStyle(color: Colors.white, fontSize: 10),
            ),
          ],
        ),
      ),
    );
  }
}
