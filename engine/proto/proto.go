// Package proto holds the wire types shared between the rules engines, the
// server's table actor, and the mobile/web bridge. Everything here is plain
// JSON-serialisable data with no game logic.
package proto

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"

	"hokm/engine/cards"
)

// Move kinds. A game validates which kinds it accepts.
const (
	KindHokm = "hokm" // Hokm: hakem names the trump suit
	KindPlay = "play" // play a card
	KindNext = "next" // advance past a round/pass boundary
	KindBid  = "bid"  // Shelem and other auction games
	KindPass = "pass" // decline to bid
)

// Rule error codes. Clients switch on these, so they are stable API.
const (
	CodeWrongPhase  = "wrong_phase"
	CodeNotYourTurn = "not_your_turn"
	CodeNotInHand   = "card_not_in_hand"
	CodeIllegalMove = "illegal_move"
	CodeMatchOver   = "match_over"
	CodeBadCard     = "bad_card"
	CodeBadSuit     = "bad_suit"
	CodeBadMove     = "bad_move"
	CodeBadState    = "bad_state"
)

// RuleError is an engine rejection with a stable machine code.
type RuleError struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

func (e *RuleError) Error() string { return e.Message }

// Errf builds a RuleError.
func Errf(code, format string, args ...any) error {
	return &RuleError{Code: code, Message: fmt.Sprintf(format, args...)}
}

// Code extracts the machine code from err, or "internal" when it is not a rule
// error.
func Code(err error) string {
	if e, ok := err.(*RuleError); ok {
		return e.Code
	}
	return "internal"
}

// Move is one player action. Fields a game does not use stay zero, which keeps
// a single shape for Hokm, Shelem and later games.
type Move struct {
	Kind   string `json:"kind"`
	Seat   int    `json:"seat"`
	Suit   string `json:"suit,omitempty"`
	Card   string `json:"card,omitempty"`
	Number int    `json:"number,omitempty"`
	Pass   bool   `json:"pass,omitempty"`
}

// Event is a state transition the client can render. Events are always sent in
// order and carry the revision implicitly through their position.
type Event struct {
	Type   string `json:"type"`
	Seat   int    `json:"seat,omitempty"`
	Card   string `json:"card,omitempty"`
	Suit   string `json:"suit,omitempty"`
	Team   int    `json:"team,omitempty"`
	Tricks [2]int `json:"tricks,omitempty"`
	Points int    `json:"points,omitempty"`
	Round  int    `json:"round,omitempty"`
	Number int    `json:"number,omitempty"`
	Text   string `json:"text,omitempty"`
}

// PlayedCard is a card placed in the current trick together with its owner.
type PlayedCard struct {
	Seat int        `json:"seat"`
	Card cards.Card `json:"card"`
}

// TrickResult is a completed trick.
type TrickResult struct {
	Leader int          `json:"leader"`
	Plays  []PlayedCard `json:"plays"`
	Winner int          `json:"winner"`
	Team   int          `json:"team"`
}

// RandomSeed returns a 32-byte seed as hex, suitable for cards.Shuffle.
func RandomSeed() string {
	var b [32]byte
	if _, err := rand.Read(b[:]); err != nil {
		panic(fmt.Sprintf("proto: cannot read entropy: %v", err))
	}
	return hex.EncodeToString(b[:])
}
