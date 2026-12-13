import 'dart:async';
import 'dart:io';

import 'package:audioplayers/audioplayers.dart';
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

  bool get recording => _startedAt != null;

  /// Milliseconds recorded so far, for the "recording" indicator.
  int get elapsedMs => _startedAt == null
      ? 0
      : DateTime.now().difference(_startedAt!).inMilliseconds;

  /// Starts recording. Returns false when the microphone is not allowed.
  Future<bool> start() async {
    if (_startedAt != null) return true;
    if (!await _recorder.hasPermission()) return false;

    // A file, not a stream: the container is written properly and the upload
    // can retry it, which a raw chunk stream cannot.
    final dir = await getTemporaryDirectory();
    final path = '${dir.path}/hokm-${DateTime.now().millisecondsSinceEpoch}.m4a';
    await _recorder.start(
      const RecordConfig(encoder: AudioEncoder.aacLc, bitRate: 64000),
      path: path,
    );
    _path = path;
    _startedAt = DateTime.now();
    return true;
  }

  /// Stops recording and uploads. Returns the clip id and length, or null when
  /// nothing usable was captured.
  Future<({String id, int ms})?> stopAndUpload() async {
    final startedAt = _startedAt;
    if (startedAt == null) return null;
    _startedAt = null;

    final stopped = await _recorder.stop();
    final path = stopped ?? _path;
    _path = null;

    final ms = DateTime.now().difference(startedAt).inMilliseconds;
    if (path == null || ms < 400) return null;
    final file = File(path);
    if (!await file.exists() || await file.length() < 512) return null;

    final base = await resolveApiBase();
    final request = http.MultipartRequest('POST', Uri.parse('$base/v1/voice'));
    final token = Session.instance.token;
    if (token != null) request.headers['Authorization'] = 'Bearer $token';
    request.files.add(await http.MultipartFile.fromPath(
      'audio',
      path,
      contentType: MediaType('audio', 'mp4'),
    ));

    final res = await http.Response.fromStream(await request.send())
        .timeout(const Duration(seconds: 15));
    if (res.statusCode != 200) return null;

    unawaited(File(path).delete().catchError((_) => File(path)));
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
