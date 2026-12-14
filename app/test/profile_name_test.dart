import 'dart:async';
import 'dart:convert';
import 'dart:io';

import 'package:flutter_test/flutter_test.dart';
import 'package:hokm_app/game/online_game.dart';
import 'package:hokm_app/net/profile.dart';
import 'package:hokm_app/net/session.dart';
import 'package:shared_preferences/shared_preferences.dart';

void main() {
  for (final legacy in [false, true]) {
    test('profile name follows the authenticated socket, legacy=$legacy', () async {
      final server = await HttpServer.bind(InternetAddress.loopbackIPv4, 0);
      addTearDown(() => server.close(force: true));
      final address = '127.0.0.1:${server.port}';
      SharedPreferences.setMockInitialValues({'hokm.apiBase': 'http://$address'});
      final session = Session.instance;
      await session.load();
      await session.save(accessToken: 'original', id: 'user', name: 'old', code: 'ABC', guest: false);
      final game = OnlineGame();
      addTearDown(game.dispose);
      server.listen((request) async {
        if (request.uri.path == '/ws') {
          final socket = await WebSocketTransformer.upgrade(request);
          socket.listen((_) => socket.add(jsonEncode({'t': 'renamed', 'msg': 'نازنین'})));
          return;
        }
        expect(request.headers.value('Authorization'), 'Bearer original');
        final response = request.response;
        response.headers.contentType = ContentType.json;
        if (request.uri.path == '/v1/auth/name') {
          response.write(jsonEncode({'displayName': 'علی رضا'}));
        } else if (legacy && request.uri.path == '/v1/realtime/handshake') {
          response.statusCode = 404;
        } else {
          expect(request.uri.path, legacy ? '/v1/realtime/ticket' : '/v1/realtime/handshake');
          response.write(jsonEncode({
            'url': 'ws://$address/ws', 'ticket': 'ticket',
            if (!legacy) ...{
              'userId': 'user', 'displayName': 'بهار', 'isGuest': false, 'accessToken': 'fresh',
            },
          }));
        }
        await response.close();
      });
      expect(await Profile.instance.saveName('علی   رضا'), isNull);
      expect(session.displayName, 'علی رضا');
      await game.connect();
      expect(game.phase, OnlinePhase.idle);
      expect(session.displayName, legacy ? 'علی رضا' : 'بهار');
      final renamed = Completer<String?>();
      void changed() => renamed.complete(session.displayName);
      session.addListener(changed);
      addTearDown(() => session.removeListener(changed));
      await game.rename('نازنین');
      expect(await renamed.future.timeout(const Duration(seconds: 3)), 'نازنین');
    });
  }
}
