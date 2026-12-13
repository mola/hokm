package hokm

import (
	"encoding/hex"

	"hokm/engine/cards"
	"hokm/engine/proto"
)

// TableView is what one seat is allowed to know. It never contains another
// player's hand, so it is safe to send over the network.
type TableView struct {
	Game        string             `json:"game"`
	Phase       string             `json:"phase"`
	Round       int                `json:"round"`
	Hakem       int                `json:"hakem"`
	Trump       string             `json:"trump"`
	Turn        int                `json:"turn"`
	You         int                `json:"you"`
	Hand        []string           `json:"hand"`
	Counts      [4]int             `json:"counts"`
	Trick       []proto.PlayedCard `json:"trick"`
	Leader      int                `json:"leader"`
	TeamTricks  [2]int             `json:"teamTricks"`
	Scores      [2]int             `json:"scores"`
	Legal       []string           `json:"legal"`
	LastTrick   *proto.TrickResult `json:"lastTrick,omitempty"`
	Rounds      []RoundResult      `json:"rounds"`
	WinnerTeam  int                `json:"winnerTeam"`
	Over        bool               `json:"over"`
	DeckHash    string             `json:"deckHash"`
	RevealSeed  string             `json:"revealSeed,omitempty"`
	TurnSeconds int                `json:"turnSeconds"`
	RestCount   int                `json:"restCount"`
	// HakemLot is present only while the opening hakem is still being shown, so
	// a client joining later does not replay the draw.
	HakemLot *HakemLot `json:"hakemLot,omitempty"`
}

// View implements the engine.Game contract.
func (s *State) View(seat int) any { return s.TableView(seat) }

// TableView builds the redacted view for seat.
func (s *State) TableView(seat int) *TableView {
	v := &TableView{
		Game:        GameID,
		Phase:       s.Phase.String(),
		Round:       s.Round,
		Hakem:       s.Hakem,
		Trump:       s.Trump.String(),
		Turn:        s.Turn,
		You:         seat,
		Counts:      [4]int{},
		Trick:       append([]proto.PlayedCard(nil), s.Trick...),
		Leader:      s.Leader,
		TeamTricks:  s.Tricks,
		Scores:      s.Scores,
		Rounds:      append([]RoundResult(nil), s.Rounds...),
		WinnerTeam:  s.WinnerTeam,
		Over:        s.Over,
		DeckHash:    s.DeckHash,
		TurnSeconds: s.Config.TurnSeconds,
		RestCount:   len(s.Rest),
	}
	for i := range s.Hands {
		v.Counts[i] = len(s.Hands[i])
	}
	if seat >= 0 && seat <= 3 {
		v.Hand = cards.Strings(cards.Sorted(s.Hands[seat]))
		v.Legal = s.LegalMoves(seat)
	}
	if n := len(s.History); n > 0 {
		last := s.History[n-1]
		v.LastTrick = &last
	}
	if s.Round == 1 && s.Phase == PhaseHokm {
		v.HakemLot = s.HakemLot
	}
	if s.Phase == PhaseRoundEnd || s.Phase == PhaseMatchEnd {
		seed := s.RoundSeed()
		v.RevealSeed = hex.EncodeToString(seed[:])
	}
	return v
}
