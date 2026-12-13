package hokm

import (
	"encoding/json"
	"math/rand/v2"

	"hokm/engine/proto"
)

// MatchOutcome summarises a simulated match. It exists for the strength and
// invariant harnesses, not for the product.
type MatchOutcome struct {
	WinnerTeam int
	Scores     [2]int
	Rounds     int
	Moves      int
}

// Simulate plays a whole match with the given per-seat policies (nil means the
// normal bot). It is deterministic for a given config, seed and sample count.
func Simulate(cfg Config, seed string, policies [4]Policy) (MatchOutcome, error) {
	cfg = cfg.WithDefaults()
	raw, err := json.Marshal(cfg)
	if err != nil {
		return MatchOutcome{}, err
	}
	s, err := NewGame(raw, seed)
	if err != nil {
		return MatchOutcome{}, err
	}
	rng := rand.New(rand.NewPCG(0x486f6b6d, 0x2d73696d))

	for moves := 0; moves < 5000; moves++ {
		switch s.Phase {
		case PhaseHokm:
			m := proto.Move{Kind: proto.KindHokm, Seat: s.Hakem, Suit: BotChoosesHokm(s, s.Hakem).String()}
			if _, err := s.Apply(m); err != nil {
				return MatchOutcome{}, err
			}
		case PhasePlay:
			policy := policies[s.Turn]
			if policy == nil {
				policy = PolicyFor(LevelNormal)
			}
			c, err := policy(s, s.Turn, rng)
			if err != nil {
				return MatchOutcome{}, err
			}
			if _, err := s.play(s.Turn, c); err != nil {
				return MatchOutcome{}, err
			}
		case PhaseRoundEnd:
			if _, err := s.Apply(proto.Move{Kind: proto.KindNext}); err != nil {
				return MatchOutcome{}, err
			}
		default:
			return MatchOutcome{
				WinnerTeam: s.WinnerTeam,
				Scores:     s.Scores,
				Rounds:     len(s.Rounds),
				Moves:      moves,
			}, nil
		}
	}
	return MatchOutcome{}, proto.Errf(proto.CodeBadState, "simulation did not terminate")
}

// PolicyFromLevel adapts a difficulty level to a policy.
func PolicyFromLevel(level int) Policy { return PolicyFor(level) }
