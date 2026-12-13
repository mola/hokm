import 'package:flutter/foundation.dart';

import '../engine/table_view.dart';

/// One seat's identity as the server reports it. Bots are labelled, never
/// disguised: that is a product rule, not a display detail.
class SeatInfo {
  const SeatInfo({
    required this.seat,
    required this.kind,
    required this.conn,
    this.name = '',
    this.ready = false,
    this.userId = '',
    this.auto = false,
    this.avatar = '',
  });

  final int seat;
  final String kind; // human | bot
  final String conn; // online | reconnecting | bot_takeover
  final String name;
  final bool ready;
  final String userId;

  /// A human seat whose last move was played by the bot (they ran out of time).
  final bool auto;

  /// Avatar token, empty when the player has not chosen one.
  final String avatar;

  bool get isBot => kind == 'bot';
  bool get isTakenOver => conn == 'bot_takeover';

  factory SeatInfo.fromJson(Map<String, dynamic> json) => SeatInfo(
        seat: (json['seat'] as num?)?.toInt() ?? 0,
        kind: json['kind'] as String? ?? 'human',
        conn: json['conn'] as String? ?? 'online',
        name: json['name'] as String? ?? '',
        ready: json['ready'] as bool? ?? false,
        userId: json['userId'] as String? ?? '',
        auto: json['auto'] as bool? ?? false,
        avatar: json['avatar'] as String? ?? '',
      );
}

/// What the table screen needs from a game, whether it is against bots on the
/// device or against people over a socket. The screen never learns which.
abstract class GameController extends ChangeNotifier {
  TableView? get view;
  String? get error;
  bool get isOnline;
  bool get busy;

  SeatInfo? seatInfo(int seat);

  Future<void> playCard(String card);
  Future<void> chooseTrump(String suit);

  /// Only the offline game advances rounds itself; online rounds roll over on
  /// the server.
  Future<void> nextRound();

  Future<void> newMatch();
}
