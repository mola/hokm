import 'dart:convert';

import 'package:flutter/foundation.dart';
import 'package:flutter/services.dart';
import 'package:http/http.dart' as http;

/// Thrown when the rules engine rejects a call. The code is stable, so the UI
/// can translate it instead of showing the engine's English message.
class EngineException implements Exception {
  EngineException(this.code, this.message);

  final String code;
  final String message;

  @override
  String toString() => 'EngineException($code): $message';
}

/// How Dart reaches the engine. Only this varies between hosts; the rules never
/// do, and no rule is written in Dart.
abstract class EngineTransport {
  Future<String> call(String op, String body);
}

/// Android: the Go engine is bound with gomobile and served by MainActivity.
class PlatformChannelTransport implements EngineTransport {
  static const MethodChannel _channel = MethodChannel('ir.hokm/engine');

  @override
  Future<String> call(String op, String body) async {
    final String? raw;
    try {
      raw = await _channel.invokeMethod<String>('invoke', {
        'op': op,
        'body': body,
      });
    } on PlatformException catch (e) {
      throw EngineException('platform', e.message ?? 'engine unavailable');
    }
    if (raw == null || raw.isEmpty) {
      throw EngineException('empty', 'the engine returned nothing');
    }
    return raw;
  }
}

/// Web: the same bridge is exposed by the Go server at POST /v1/engine, so the
/// browser gets identical rules without shipping a second engine.
class HttpTransport implements EngineTransport {
  HttpTransport({String? baseUrl}) : baseUrl = baseUrl ?? _defaultBaseUrl();

  final String baseUrl;

  static String _defaultBaseUrl() {
    const configured = String.fromEnvironment('HOKM_API');
    if (configured.isNotEmpty) return configured;
    return Uri.base.origin;
  }

  @override
  Future<String> call(String op, String body) async {
    final response = await http.post(
      Uri.parse('$baseUrl/v1/engine'),
      headers: const {'Content-Type': 'application/json'},
      body: jsonEncode({
        'op': op,
        'body': jsonDecode(body.isEmpty ? '{}' : body),
      }),
    );
    if (response.statusCode != 200) {
      throw EngineException(
        'http',
        'engine endpoint returned ${response.statusCode}',
      );
    }
    return response.body;
  }
}

class EngineChannel {
  EngineChannel({EngineTransport? transport})
      : _transport = transport ?? defaultTransport();

  final EngineTransport _transport;

  static EngineTransport defaultTransport() {
    if (kIsWeb) return HttpTransport();
    return PlatformChannelTransport();
  }

  Future<Map<String, dynamic>> invoke(String op, [Object? body]) async {
    final encoded = body == null ? '{}' : jsonEncode(body);
    final raw = await _transport.call(op, encoded);
    final map = jsonDecode(raw) as Map<String, dynamic>;
    if (map['ok'] != true) {
      throw EngineException(
        (map['code'] as String?) ?? 'unknown',
        (map['error'] as String?) ?? 'engine rejected the call',
      );
    }
    return map;
  }
}
