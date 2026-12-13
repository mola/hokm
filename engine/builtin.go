package engine

import (
	"encoding/json"

	"hokm/engine/hokm"
)

// The registry is populated explicitly rather than by init side effects in the
// rules packages, so the set of playable games is visible in one place.
func init() {
	Register(hokm.GameID, GameType{
		New: func(cfg json.RawMessage, seed string) (Game, error) {
			s, err := hokm.NewGame(cfg, seed)
			if err != nil {
				return nil, err
			}
			return s, nil
		},
		Load: func(state json.RawMessage) (Game, error) {
			s, err := hokm.Load(state)
			if err != nil {
				return nil, err
			}
			return s, nil
		},
	})
}
