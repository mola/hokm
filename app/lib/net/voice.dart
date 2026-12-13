import 'dart:async';
import 'dart:io';

import 'package:audioplayers/audioplayers.dart';
import 'package:flutter/foundation.dart';
import 'package:path_provider/path_provider.dart';
import 'package:http/http.dart' as http;
import 'package:http_parser/http_parser.dart';
import 'package:record/record.dart';

import 'api.dart';
import 'session.dart';

/// Records short clips, uploads them and plays what other players send.
///
/// The websocket only carries the clip id and its length; the audio goes over
/// HTTP, so a table stays cheap even when someone speaks.
class VoiceMessenger {
  static final VoiceMessenger instance = VoiceMessenger._();
  VoiceMessenger._();

  final AudioRecorder _recorder = AudioRecorder();
  final AudioPlayer _player = AudioPlayer();

  String? _path;
  DateTime? _startedAt;
  bool _webm = false;

  bool get recording => _startedAt != null;

  /// Milliseconds recorded so far, for the "recording" indicator.
  int get elapsedMs => _startedAt == null
      ? 0
      : DateTime.now().difference(_startedAt!).inMilliseconds;

  /// Starts recording. Returns false when the microphone is not allowed.
  Future<bool> start() async {
    if (_startedAt != null) return true;

    // On the web hasPermission() answers false without ever prompting, because
    // the browser only asks inside a user gesture. Starting the recorder is
    // that gesture: let it run and treat a rejection as "no permission".
    if (!kIsWeb && !await _recorder.hasPermission()) return false;

    final encoder = await _encoder();
    final config = RecordConfig(encoder: encoder, bitRate: 64000);
    try {
      if (kIsWeb) {
        // The browser records to a blob and returns its URL from stop().
        // The path is ignored by the web implementation, but the API requires
        // one; stop() still hands back a blob URL.
        await _recorder.start(config, path: 'hokm-clip.webm');
        _path = null;
        _webm = encoder == AudioEncoder.opus;
      } else {
        final dir = await getTemporaryDirectory();
        final path =
            '${dir.path}/hokm-${DateTime.now().millisecondsSinceEpoch}.m4a';
        await _recorder.start(config, path: path);
        _path = path;
      }
    } catch (_) {
      return false;
    }
    _startedAt = DateTime.now();
    return true;
  }

  /// Firefox cannot encode AAC, which is what the apps record with. On the
  /// web the clip is Opus in WebM where the browser can make one; AAC is
  /// the fallback for a browser that records it.
  Future<AudioEncoder> _encoder() async {
    if (kIsWeb && await _recorder.isEncoderSupported(AudioEncoder.opus)) {
      return AudioEncoder.opus;
    }
    return AudioEncoder.aacLc;
  }

  /// Stops recording and uploads. Returns the clip id and length, or null when
  /// nothing usable was captured.
  Future<({String id, int ms})?> stopAndUpload() async {
    final startedAt = _startedAt;
    if (startedAt == null) return null;
    _startedAt = null;

    final stopped = await _recorder.stop();
    final ms = DateTime.now().difference(startedAt).inMilliseconds;
    if (ms < 400) return null;

    final base = await resolveApiBase();
    final request = http.MultipartRequest('POST', Uri.parse('$base/v1/voice'));
    final token = Session.instance.token;
    if (token != null) request.headers['Authorization'] = 'Bearer $token';

    String? filePath;
    if (kIsWeb) {
      if (stopped == null) return null;
      // stopped is a blob: URL; fetch it back to bytes.
      final bytes = (await http.get(Uri.parse(stopped))).bodyBytes;
      if (bytes.length < 512) return null;
      request.files.add(http.MultipartFile.fromBytes(
        'audio',
        bytes,
        filename: _webm ? 'clip.webm' : 'clip.mp4',
        contentType: _webm ? MediaType('audio', 'webm') : MediaType('audio', 'mp4'),
      ));
    } else {
      filePath = stopped ?? _path;
      _path = null;
      if (filePath == null) return null;
      final file = File(filePath!);
      if (!await file.exists() || await file.length() < 512) return null;
      request.files.add(await http.MultipartFile.fromPath(
        'audio',
        filePath,
        contentType: MediaType('audio', 'mp4'),
      ));
    }

    final res = await http.Response.fromStream(await request.send())
        .timeout(const Duration(seconds: 20));
    final cleanup = filePath;
    if (cleanup != null) {
      unawaited(File(cleanup).delete().catchError((_) => File(cleanup)));
    }
    if (res.statusCode != 200) return null;

    final id = _jsonId(res.body);
    if (id == null) return null;
    return (id: id, ms: ms);
  }

  /// Plays a clip the table relayed.
  Future<void> play(String id) async {
    final base = await resolveApiBase();
    await _player.stop();
    await _player.play(UrlSource('$base/v1/voice/$id'));
  }

  Future<void> cancel() async {
    if (_startedAt == null) return;
    _startedAt = null;
    final path = await _recorder.stop();
    _path = null;
    if (path != null) unawaited(File(path).delete().catchError((_) => File(path)));
  }

  String? _jsonId(String body) {
    final match = RegExp(r'"id"\s*:\s*"([a-z0-9]{24})"').firstMatch(body);
    return match?.group(1);
  }
}
