package hokm

import "encoding/hex"

// Commitment returns the hash published before a round is played. It fixes one
// deck order without revealing it.
func (s *State) Commitment() string { return s.DeckHash }

// Reveal returns the round seed once the round is scored, so anyone can rebuild
// the deal and check the commitment. It stays empty during play.
func (s *State) Reveal() string {
	if s.Phase != PhaseRoundEnd && s.Phase != PhaseMatchEnd {
		return ""
	}
	seed := s.RoundSeed()
	return hex.EncodeToString(seed[:])
}
