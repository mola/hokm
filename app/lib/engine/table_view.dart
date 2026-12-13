/// Parsed shape of the engine's per-seat view.
///
/// Nothing here decides a rule: it only decodes what the Go engine already
/// decided. Keeping it dumb is what stops the client and the server from
/// drifting apart.
class PlayedCard {
  const PlayedCard({required this.seat, required this.card});

  final int seat;
  final String card;

  factory PlayedCard.fromJson(Map<String, dynamic> json) => PlayedCard(
        seat: (json['seat'] as num?)?.toInt() ?? 0,
        card: json['card'] as String? ?? '',
      );
}

class TrickResult {
  const TrickResult({
    required this.leader,
    required this.plays,
    required this.winner,
    required this.team,
  });

  final int leader;
  final List<PlayedCard> plays;
  final int winner;
  final int team;

  factory TrickResult.fromJson(Map<String, dynamic> json) => TrickResult(
        leader: (json['leader'] as num?)?.toInt() ?? 0,
        plays: ((json['plays'] as List?) ?? const [])
            .map((e) => PlayedCard.fromJson((e as Map).cast<String, dynamic>()))
            .toList(),
        winner: (json['winner'] as num?)?.toInt() ?? 0,
        team: (json['team'] as num?)?.toInt() ?? 0,
      );
}

class LotDeal {
  const LotDeal({required this.seat, required this.card});

  final int seat;
  final String card;

  factory LotDeal.fromJson(Map<String, dynamic> json) => LotDeal(
        seat: (json['seat'] as num?)?.toInt() ?? 0,
        card: json['card'] as String? ?? '',
      );
}

/// The draw that decided the opening hakem.
class HakemLot {
  const HakemLot({required this.seat, required this.ace, required this.deals});

  final int seat;
  final String ace;
  final List<LotDeal> deals;

  factory HakemLot.fromJson(Map<String, dynamic> json) => HakemLot(
        seat: (json['seat'] as num?)?.toInt() ?? 0,
        ace: json['ace'] as String? ?? '',
        deals: ((json['deals'] as List?) ?? const [])
            .map((e) => LotDeal.fromJson((e as Map).cast<String, dynamic>()))
            .toList(),
      );
}

class RoundResult {
  const RoundResult({
    required this.round,
    required this.hakem,
    required this.trump,
    required this.tricks,
    required this.winnerTeam,
    required this.points,
    required this.kot,
    required this.scores,
    required this.seed,
  });

  final int round;
  final int hakem;
  final String trump;
  final List<int> tricks;
  final int winnerTeam;
  final int points;
  final bool kot;
  final List<int> scores;
  final String seed;

  factory RoundResult.fromJson(Map<String, dynamic> json) => RoundResult(
        round: (json['round'] as num?)?.toInt() ?? 0,
        hakem: (json['hakem'] as num?)?.toInt() ?? 0,
        trump: json['trump'] as String? ?? '',
        tricks: _ints(json['tricks']),
        winnerTeam: (json['winnerTeam'] as num?)?.toInt() ?? 0,
        points: (json['points'] as num?)?.toInt() ?? 0,
        kot: json['kot'] as bool? ?? false,
        scores: _ints(json['scores']),
        seed: json['seed'] as String? ?? '',
      );
}

class TableView {
  const TableView({
    required this.phase,
    required this.round,
    required this.hakem,
    required this.trump,
    required this.turn,
    required this.you,
    required this.hand,
    required this.counts,
    required this.trick,
    required this.leader,
    required this.teamTricks,
    required this.scores,
    required this.legal,
    required this.lastTrick,
    required this.winnerTeam,
    required this.over,
    required this.deckHash,
    required this.revealSeed,
    required this.turnSeconds,
    required this.restCount,
    required this.rounds,
    this.hakemLot,
    this.turnEndsInMs = 0,
    this.rev = 0,
  });

  final String phase;
  final int round;
  final int hakem;
  final String trump;
  final int turn;
  final int you;
  final List<String> hand;
  final List<int> counts;
  final List<PlayedCard> trick;
  final int leader;
  final List<int> teamTricks;
  final List<int> scores;
  final List<String> legal;
  final TrickResult? lastTrick;
  final int winnerTeam;
  final bool over;
  final String deckHash;
  final String revealSeed;
  final int turnSeconds;
  final int restCount;
  final List<RoundResult> rounds;
  final HakemLot? hakemLot;

  /// Milliseconds left for the acting player, from the server.
  final int turnEndsInMs;

  /// Monotonic revision of the table state, used to detect a new frame.
  final int rev;

  factory TableView.fromJson(Map<String, dynamic> json) => TableView(
        phase: json['phase'] as String? ?? '',
        round: (json['round'] as num?)?.toInt() ?? 0,
        hakem: (json['hakem'] as num?)?.toInt() ?? 0,
        trump: json['trump'] as String? ?? '',
        turn: (json['turn'] as num?)?.toInt() ?? 0,
        you: (json['you'] as num?)?.toInt() ?? 0,
        hand: ((json['hand'] as List?) ?? const []).cast<String>(),
        counts: _ints(json['counts'], fill: 4),
        trick: ((json['trick'] as List?) ?? const [])
            .map((e) => PlayedCard.fromJson((e as Map).cast<String, dynamic>()))
            .toList(),
        leader: (json['leader'] as num?)?.toInt() ?? 0,
        teamTricks: _ints(json['teamTricks']),
        scores: _ints(json['scores']),
        legal: ((json['legal'] as List?) ?? const []).cast<String>(),
        lastTrick: json['lastTrick'] == null
            ? null
            : TrickResult.fromJson((json['lastTrick'] as Map).cast<String, dynamic>()),
        winnerTeam: (json['winnerTeam'] as num?)?.toInt() ?? -1,
        over: json['over'] as bool? ?? false,
        deckHash: json['deckHash'] as String? ?? '',
        revealSeed: json['revealSeed'] as String? ?? '',
        turnSeconds: (json['turnSeconds'] as num?)?.toInt() ?? 25,
        restCount: (json['restCount'] as num?)?.toInt() ?? 0,
        rounds: ((json['rounds'] as List?) ?? const [])
            .map((e) => RoundResult.fromJson((e as Map).cast<String, dynamic>()))
            .toList(),
        hakemLot: json['hakemLot'] == null
            ? null
            : HakemLot.fromJson((json['hakemLot'] as Map).cast<String, dynamic>()),
        turnEndsInMs: (json['turnEndsInMs'] as num?)?.toInt() ?? 0,
        rev: (json['rev'] as num?)?.toInt() ?? 0,
      );

  bool get isMyTurn => turn == you && (phase == 'play' || phase == 'hokm');
  bool get mustChooseTrump => phase == 'hokm' && turn == you;
  bool get roundOver => phase == 'round_end';
  int get myTeam => you % 2;

  /// Cards played by a specific seat in the trick under way.
  String? cardOf(int seat) {
    for (final p in trick) {
      if (p.seat == seat) return p.card;
    }
    return null;
  }
}

List<int> _ints(Object? raw, {int fill = 2}) {
  if (raw is List) {
    return raw.map((e) => (e as num).toInt()).toList();
  }
  return List<int>.filled(fill, 0);
}
