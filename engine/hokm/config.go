package hokm

import (
	"encoding/json"

	"hokm/engine/proto"
)

// Config is the rule set for one match. Persian Hokm has regional variants;
// they are configuration, never code changes.
type Config struct {
	// MatchTargetPoints is how many round points win the match.
	MatchTargetPoints int `json:"matchTargetPoints"`
	// KotBonusPoints is added when a round is won 7-0 (a shut-out, "کوت").
	KotBonusPoints int `json:"kotBonusPoints"`
	// RequireTrumpEvenIfPartnerWins keeps the trump obligation when void in the
	// led suit even though the partner is already winning the trick. The common
	// table rule is the opposite: a winning partner frees you to discard, which
	// is why the default is false.
	RequireTrumpEvenIfPartnerWins bool `json:"requireTrumpEvenIfPartnerWins"`
	// AllowAnyWhenVoid permits discarding anything when void in the led suit.
	// The default (false) is the strict rule: void in the led suit forces a
	// trump if one is held.
	AllowAnyWhenVoid bool `json:"allowAnyWhenVoid"`
	// TurnSeconds is the per-turn clock. The engine does not run timers; the
	// server's table actor does, and uses this value.
	TurnSeconds int `json:"turnSeconds"`
	// HakemSelection is how the first hakem is decided: "ace" deals one card to
	// each seat and the seat that receives the first ace becomes hakem, the way
	// it is done at a real table; "seed" derives the seat from the seed.
	HakemSelection string `json:"hakemSelection"`
	// FirstDealHakem / FirstDealOther are the first-deal card counts.
	FirstDealHakem int `json:"firstDealHakem"`
	FirstDealOther int `json:"firstDealOther"`
}

// DefaultConfig returns the rules used unless a table asks otherwise.
func DefaultConfig() Config {
	return Config{
		MatchTargetPoints: 7,
		KotBonusPoints:    2,
		AllowAnyWhenVoid:  true,
		HakemSelection:    "ace",
		TurnSeconds:       25,
		FirstDealHakem:    5,
		FirstDealOther:    4,
	}
}

// WithDefaults fills unset fields and repairs an impossible deal shape.
func (c Config) WithDefaults() Config {
	d := DefaultConfig()
	if c.MatchTargetPoints <= 0 {
		c.MatchTargetPoints = d.MatchTargetPoints
	}
	if c.KotBonusPoints < 0 {
		c.KotBonusPoints = d.KotBonusPoints
	}
	if c.TurnSeconds <= 0 {
		c.TurnSeconds = d.TurnSeconds
	}
	if c.HakemSelection == "" {
		c.HakemSelection = d.HakemSelection
	}
	if c.FirstDealHakem <= 0 {
		c.FirstDealHakem = d.FirstDealHakem
	}
	if c.FirstDealOther <= 0 {
		c.FirstDealOther = d.FirstDealOther
	}
	if c.FirstDealHakem+c.FirstDealOther*3 > 52 {
		c.FirstDealHakem = d.FirstDealHakem
		c.FirstDealOther = d.FirstDealOther
	}
	return c
}

// Validate rejects a rule set the engine cannot play.
func (c Config) Validate() error {
	if c.MatchTargetPoints < 1 || c.MatchTargetPoints > 20 {
		return proto.Errf(proto.CodeBadMove, "matchTargetPoints must be 1..20, got %d", c.MatchTargetPoints)
	}
	if c.TurnSeconds < 5 || c.TurnSeconds > 300 {
		return proto.Errf(proto.CodeBadMove, "turnSeconds must be 5..300, got %d", c.TurnSeconds)
	}
	if c.FirstDealHakem < 1 || c.FirstDealOther < 1 {
		return proto.Errf(proto.CodeBadMove, "deal shape must be positive")
	}
	if c.HakemSelection != "ace" && c.HakemSelection != "seed" {
		return proto.Errf(proto.CodeBadMove, "hakemSelection must be ace or seed, got %q", c.HakemSelection)
	}
	return nil
}

// ParseConfig decodes a JSON config object, letting absent fields take their
// defaults.
func ParseConfig(raw json.RawMessage) (Config, error) {
	cfg := DefaultConfig()
	if len(raw) > 0 && string(raw) != "null" {
		if err := json.Unmarshal(raw, &cfg); err != nil {
			return cfg, proto.Errf(proto.CodeBadMove, "invalid config: %v", err)
		}
	}
	cfg = cfg.WithDefaults()
	if err := cfg.Validate(); err != nil {
		return cfg, err
	}
	return cfg, nil
}
