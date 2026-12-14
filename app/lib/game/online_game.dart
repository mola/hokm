import 'dart:async';
import 'dart:convert';

import 'package:http/http.dart' as http;

import '../net/api.dart';
import '../net/session.dart';
import 'package:web_socket_channel/web_socket_channel.dart';

import '../engine/table_view.dart';
import '../net/device.dart';
import 'game_controller.dart';

enum OnlinePhase { connecting, idle, queued, lobby, playing, ended, failed }

/// One line of table chat. Not persisted: the server keeps no history.
class ChatLine {
  const ChatLine({
    required this.seat,
    required this.from,
    required this.text,
    this.voiceMs = 0,
  });

  final int seat;
  final String from;
  final String text;

  /// Non-zero means this line is a voice clip: `text` is then the clip id.
  final int voiceMs;

  bool get isVoice => voiceMs > 0;
}

/// One player's view of a live table.
///
/// The server owns the game. This object authenticates, opens the socket, asks
/// the queue for a match, and renders whatever state frames arrive. It sends
/// moves; it never decides them.
class OnlineGame extends GameController {
  OnlineGame({String? baseUrl, this.level = 2})
      : baseUrl = baseUrl ?? defaultApiBase;

  /// Where the server lives. Editable at runtime: a phone cannot reach the
  /// emulator's loopback address.
  String baseUrl;
  final int level;

  WebSocketChannel? _channel;
  StreamSubscription<dynamic>? _sub;
  TableView? _view;
  String? _error;
  String? _tableId;
  int _you = 0;
  OnlinePhase _phase = OnlinePhase.connecting;
  final Map<int, SeatInfo> _seats = {};
  final List<ChatLine> _chat = [];

  // Room options, as set by the host and echoed to every guest.
  int roomTurnSeconds = 25;
  int roomTargets = 7;
  int roomBotLevel = 2;
  bool roomLocked = false;
  bool chatLocked = false;
  bool voiceLocked = false;
  bool liveAudio = false;
  void Function(int, String)? onLiveAudio;
  bool _disposed = false;
  String? _roomCode;
  bool _isHost = false;
  int _hostSeat = 0;
  int _retries = 0;
  bool _recovered = false;

  OnlinePhase get phase => _phase;
  String? get tableId => _tableId;
  String? get roomCode => _roomCode;
  bool get isHost => _isHost;
  int get hostSeat => _hostSeat;
  int get you => _you;

  /// Every seat of the room, filled or not.
  List<SeatInfo?> get lobbySeats =>
      List<SeatInfo?>.generate(4, (seat) => _seats[seat]);

  /// The seat that belongs to this account. Falls back to the index the server
  /// sent, which is only a hint.
  List<ChatLine> get chat => List.unmodifiable(_chat);

  void _readRoomOptions(Map<String, dynamic> map) {
    roomTurnSeconds = (map['turnSeconds'] as num?)?.toInt() ?? roomTurnSeconds;
    roomTargets = (map['matchTargetPoints'] as num?)?.toInt() ?? roomTargets;
    roomBotLevel = (map['botLevel'] as num?)?.toInt() ?? roomBotLevel;
    roomLocked = map['locked'] as bool? ?? roomLocked;
    chatLocked = map['chat_locked'] as bool? ?? chatLocked;
    voiceLocked = map['voice_locked'] as bool? ?? voiceLocked;
    liveAudio = map['live_audio'] as bool? ?? liveAudio;
  }

  /// Sends the chosen avatar; the server validates it against its own set.
  Future<void> setAvatar(String token) async {
    _send({'t': 'avatar', 'avatar': token});
    await Session.instance.setAvatar(token);
  }

  /// Changes a room option. Only the host may, and only before the start.
  Future<void> setOptions({
    int? turnSeconds,
    int? targets,
    int? botLevel,
    bool? chatLocked,
    bool? voiceLocked,
    bool? liveAudio,
    String? password,
    bool clearPassword = false,
  }) async {
    _send({
      't': 'options',
      'turnSeconds': ?turnSeconds,
      'matchTargetPoints': ?targets,
      'botLevel': ?botLevel,
      'chat_locked': ?chatLocked,
      'voice_locked': ?voiceLocked,
      'live_audio': ?liveAudio,
      'password': ?password,
      if (clearPassword) 'clearPassword': true,
    });
  }

  void sendLiveAudio(String chunk) {
    if (!_disposed && liveAudio && _phase == OnlinePhase.playing) {
      _send({'t': 'live_audio', 'text': chunk});
    }
  }

  /// Announces a recorded clip; the audio itself went up over HTTP.
  Future<void> sendVoice(String clipId, int ms) async {
    if (voiceLocked) return;
    _send({'t': 'voice', 'text': clipId, 'ms': ms});
  }

  /// Sends a table message. The server relays it to every seat at the table.
  Future<void> sendChat(String text) async {
    if (chatLocked) return;
    final trimmed = text.trim();
    if (trimmed.isEmpty) return;
    _send({'t': 'chat', 'text': trimmed});
  }

  SeatInfo? get mySeat {
    final me = Session.instance.userId;
    if (me != null && me.isNotEmpty) {
      for (final info in _seats.values) {
        if (info.userId == me) return info;
      }
    }
    return _seats[_you];
  }

  /// True when this seat is this device's account, whatever the index says.
  bool seatIsMine(int seat) {
    final info = _seats[seat];
    if (info == null) return false;
    final me = Session.instance.userId;
    if (me != null && me.isNotEmpty && info.userId.isNotEmpty) {
      return info.userId == me;
    }
    return seat == _you;
  }

  @override
  TableView? get view => _view;
  @override
  String? get error => _error;
  @override
  bool get isOnline => true;
  @override
  bool get busy => false;
  @override
  SeatInfo? seatInfo(int seat) => _seats[seat];

  /// Authenticates and opens the socket. With [resume] the current table is
  /// kept on screen while the server decides whether the seat is still ours.
  Future<void> connect({bool resume = false}) async {
    baseUrl = await resolveApiBase();
    if (!resume) {
      await _close();
      _phase = OnlinePhase.connecting;
      _error = null;
      _view = null;
      _tableId = null;
      _roomCode = null;
      _retries = 0;
      _recovered = false;
      _notify();
    }

    try {
      final socketUrl = await _ticket();
      final channel = WebSocketChannel.connect(Uri.parse(socketUrl));
      await channel.ready.timeout(const Duration(seconds: 6));
      _channel = channel;
      _sub = channel.stream.listen(
        _onData,
        onDone: _onDone,
        onError: (Object e) => _fail(e.toString()),
      );
      _retries = 0;
      if (resume) {
        _watchForResume();
      } else {
        _phase = OnlinePhase.idle;
      }
      _notify();
    } on TimeoutException {
      // One silent retry: a first packet after the app wakes often times out.
      if (!resume) {
        await Future<void>.delayed(const Duration(milliseconds: 600));
        return connect(resume: true);
      }
      _fail('سرور پاسخ نداد — نشانی سرور را بررسی کن؛ اگر VPN یا پروکسی داری، '
          'localhost را مستثنی کن');
    } catch (e) {
      if (!resume) {
        await Future<void>.delayed(const Duration(milliseconds: 600));
        return connect(resume: true);
      }
      _fail('اتصال برقرار نشد ($baseUrl)');
    }
  }

  /// If no state arrives, the seat is gone: fall back to the menu instead of
  /// leaving a frozen table on screen.
  void _watchForResume() {
    _recovered = false;
    Timer(const Duration(seconds: 4), () {
      if (_disposed || _recovered) return;
      _view = null;
      _tableId = null;
      _roomCode = null;
      _phase = OnlinePhase.idle;
      _error = null;
      _notify();
    });
  }

  /// Guest session and socket ticket in one request. Two sequential requests
  /// with no timeout meant a wrong address looked like "hangs, then fails".
  Future<String> _ticket() async {
    await Session.instance.load();
    final headers = <String, String>{'Content-Type': 'application/json'};
    final token = Session.instance.token;
    if (token != null) headers['Authorization'] = 'Bearer $token';

    final res = await http
        .post(
          Uri.parse('$baseUrl/v1/realtime/handshake'),
          headers: headers,
          body: jsonEncode({'deviceId': await deviceId()}),
        )
        .timeout(const Duration(seconds: 6));
    if (res.statusCode == 404) {
      // Server built before the one-request handshake existed: use the old
      // two-step flow rather than failing.
      return _legacyTicket();
    }
    if (res.statusCode != 200) {
      throw StateError('handshake failed (${res.statusCode})');
    }
    final body = jsonDecode(res.body) as Map;
    if (Session.instance.token == token && body['accessToken'] != null) {
      await _saveProfile(body);
    }
    return '${body['url']}?ticket=${body['ticket']}';
  }

  /// Older servers: guest login, then a ticket.
  Future<String> _legacyTicket() async {
    if (Session.instance.token == null) {
      final guest = await http
          .post(
            Uri.parse('$baseUrl/v1/auth/guest'),
            headers: const {'Content-Type': 'application/json'},
            body: jsonEncode({'deviceId': await deviceId()}),
          )
          .timeout(const Duration(seconds: 6));
      if (guest.statusCode != 200) {
        throw StateError('guest login failed (${guest.statusCode})');
      }
      await _saveProfile(jsonDecode(guest.body) as Map);
    }
    final token = Session.instance.token;

    final res = await http
        .post(
          Uri.parse('$baseUrl/v1/realtime/ticket'),
          headers: {'Authorization': 'Bearer $token'},
        )
        .timeout(const Duration(seconds: 6));
    if (res.statusCode != 200) {
      throw StateError('ticket request failed (${res.statusCode})');
    }
    final body = jsonDecode(res.body) as Map;
    return '${body['url']}?ticket=${body['ticket']}';
  }

  Future<void> _saveProfile(Map body) => Session.instance.save(
        accessToken: body['accessToken'] as String,
        id: body['userId'] as String? ?? '',
        name: body['displayName'] as String? ?? 'بازیکن',
        code: body['friendCode'] as String? ?? '',
        guest: body['isGuest'] as bool? ?? true,
        avatarToken: body['avatar'] as String?,
      );

  void _onData(dynamic raw) {
    if (raw is! String) return;
    final map = jsonDecode(raw) as Map<String, dynamic>;
    if (map['t'] == 'state') _recovered = true;

    switch (map['t']) {
      case 'renamed':
        final name = map['msg'] as String?;
        if (name != null && name.isNotEmpty) {
          unawaited(Session.instance.rename(name));
        }
      case 'queued':
        _phase = OnlinePhase.queued;
      case 'room':
        _readRoomOptions(map);
        _roomCode = map['roomCode'] as String?;
        _isHost = map['host'] as bool? ?? false;
        _hostSeat = (map['hostSeat'] as num?)?.toInt() ?? 0;
        // The lobby has no state frame, so the seat must come from here.
        _you = (map['seat'] as num?)?.toInt() ?? _you;
        _readSeats(map['seats']);
        _phase = OnlinePhase.lobby;
      case 'lobby':
        _readSeats(map['seats']);
        _readRoomOptions(map);
        _hostSeat = (map['hostSeat'] as num?)?.toInt() ?? _hostSeat;
        _you = (map['seat'] as num?)?.toInt() ?? _you;
        _isHost = map['host'] as bool? ?? _isHost;
        _phase = OnlinePhase.lobby;
      case 'table':
        _readRoomOptions(map);
        _tableId = map['table'] as String?;
        _you = (map['seat'] as num?)?.toInt() ?? 0;
        _readSeats(map['seats']);
        _phase = OnlinePhase.playing;
      case 'state':
        _readRoomOptions(map);
        _readSeats(map['seats']);
        final rawView = map['view'];
        if (rawView is Map) {
          final viewMap = rawView.cast<String, dynamic>();
          viewMap['rev'] = map['rev'];
          _view = TableView.fromJson(viewMap);
          _you = _view!.you;
        }
        _phase = (map['over'] as bool? ?? false)
            ? OnlinePhase.ended
            : OnlinePhase.playing;
      case 'table_end':
        _phase = OnlinePhase.ended;
      case 'queue_left':
        _phase = OnlinePhase.queued;
      case 'error':
        _error = _persianRoomError(
          map['code'] as String? ?? '',
          map['msg'] as String? ?? 'server error',
        );
      case 'chat':
        _chat.add(ChatLine(
          seat: (map['seat'] as num?)?.toInt() ?? 0,
          from: map['from'] as String? ?? 'بازیکن',
          text: map['text'] as String? ?? '',
        ));
        if (_chat.length > 60) _chat.removeAt(0);
      case 'live_audio':
        if (liveAudio && _phase == OnlinePhase.playing && !_disposed) {
          onLiveAudio?.call(map['seat'] as int, map['text'] as String);
        }
        return;
      case 'voice':
        _chat.add(ChatLine(
          seat: (map['seat'] as num?)?.toInt() ?? 0,
          from: map['from'] as String? ?? 'بازیکن',
          text: map['text'] as String? ?? '',
          voiceMs: (map['ms'] as num?)?.toInt() ?? 1,
        ));
        if (_chat.length > 60) _chat.removeAt(0);
      case 'pong':
        return;
    }
    _notify();
  }

  String _persianRoomError(String code, String fallback) => switch (code) {
        'bad_code' => 'اتاقی با این کد پیدا نشد',
        'bad_password' => 'رمز اتاق درست نیست',
        'room_full' => 'اتاق پر است',
        'already_started' => 'این بازی شروع شده است',
        'not_host' => 'فقط میزبان می‌تواند شروع کند',
        'not_ready' => 'همهٔ بازیکنان هنوز آماده نشده‌اند',
        'bad_name' => 'نام باید بین ۲ تا ۲۴ حرف باشد',
        _ => fallback,
      };

  void _readSeats(Object? raw) {
    if (raw is! List) return;
    _seats.clear();
    for (final entry in raw) {
      if (entry is Map) {
        final info = SeatInfo.fromJson(entry.cast<String, dynamic>());
        _seats[info.seat] = info;
      }
    }
  }

  void _send(Map<String, dynamic> frame) {
    _channel?.sink.add(jsonEncode(frame));
  }

  /// A dropped socket is retried, not fatal: the server holds the seat for a
  /// grace period and hands it back to the same account.
  void _onDone() {
    if (_disposed || _phase == OnlinePhase.ended) return;
    liveAudio = false;
    if (_retries >= 4) {
      _fail('اتصال قطع شد');
      return;
    }
    _retries++;
    _error = 'اتصال قطع شد — تلاش دوباره (${_retries} از ۴)';
    _notify();
    Timer(const Duration(seconds: 2), () {
      if (!_disposed) unawaited(connect(resume: true));
    });
  }

  void _fail(String message) {
    _error = message;
    _phase = OnlinePhase.failed;
    _notify();
  }

  /// Joins the public queue; bots fill in after a short wait.
  Future<void> quickMatch() async {
    liveAudio = chatLocked = voiceLocked = false;
    _error = null;
    _phase = OnlinePhase.queued;
    _send({'t': 'queue', 'level': level});
    _notify();
  }

  /// Opens a private room and returns its code through [roomCode].
  Future<void> createRoom({
    String password = '',
    bool chatLocked = false,
    bool voiceLocked = false,
    bool liveAudio = false,
  }) async {
    await leaveRoom();
    _error = null;
    this.chatLocked = chatLocked;
    this.voiceLocked = voiceLocked;
    this.liveAudio = liveAudio;
    _send({
      't': 'create',
      'level': level,
      'password': password.trim(),
      'chat_locked': chatLocked,
      'voice_locked': voiceLocked,
      'live_audio': liveAudio,
    });
  }

  Future<void> joinRoom(String code, {String password = ''}) async {
    liveAudio = chatLocked = voiceLocked = false;
    _error = null;
    _send({
      't': 'join',
      'code': code.trim().toUpperCase(),
      'password': password.trim(),
    });
  }

  /// Host only: fills the empty seats with bots and starts. The server refuses
  /// while another player is not ready.
  /// Exchanges two seats (host only): seats a and a+2 form a team.
  Future<void> swapSeats(int a, int b) async {
    _send({'t': 'swap', 'seat': a, 'b': b});
  }

  /// Draws partners at random, host only, before the game starts.
  Future<void> shuffleSeats() async {
    _send({'t': 'shuffle'});
  }

  /// Leaves the current table. The server frees the seat on the next frame.
  Future<void> leaveRoom() async {
    liveAudio = false;
    _send({'t': 'leave'});
    _seats.clear();
    _phase = OnlinePhase.idle;
    notifyListeners();
  }

  Future<void> startRoom({bool force = false}) async {
    _send({'t': 'start', 'force': force});
  }

  /// Marks this player ready (or not) in a waiting room.
  Future<void> setReady(bool ready) async {
    _send({'t': 'ready', 'ready': ready});
  }

  /// Changes the seat name; the server persists it on the account.
  Future<void> rename(String name) async {
    final trimmed = name.trim();
    if (trimmed.length < 2) return;
    _send({'t': 'rename', 'name': trimmed});
  }

  @override
  Future<void> playCard(String card) async {
    if (_view == null || _view!.turn != _you) return;
    _send({
      't': 'move',
      'move': {'kind': 'play', 'seat': _you, 'card': card},
    });
  }

  @override
  Future<void> chooseTrump(String suit) async {
    _send({
      't': 'move',
      'move': {'kind': 'hokm', 'seat': _you, 'suit': suit},
    });
  }

  /// The server rolls rounds over on its own.
  @override
  Future<void> nextRound() async {}

  @override
  Future<void> newMatch() => connect();

  Future<void> _close() async {
    await _sub?.cancel();
    _sub = null;
    try {
      await _channel?.sink.close();
    } catch (_) {
      // already gone
    }
    _channel = null;
  }

  void _notify() {
    if (!_disposed) notifyListeners();
  }

  @override
  void dispose() {
    _disposed = true;
    unawaited(_close());
    super.dispose();
  }
}
