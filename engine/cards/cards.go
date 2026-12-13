// Package cards holds the card primitives shared by every game in the
// platform: the 52-card deck, deterministic shuffling, and the generic
// trick-taking comparison rule. It has no dependency on any particular game.
package cards

import (
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"math/rand/v2"
	"sort"
	"strconv"
	"strings"
)

// Suit is a card suit. The order is fixed so that shuffles and JSON output are
// reproducible: clubs, diamonds, hearts, spades.
type Suit uint8

const (
	Clubs Suit = iota
	Diamonds
	Hearts
	Spades

	suitCount
)

// SuitNone marks "no trump chosen yet".
const SuitNone Suit = 0xff

// SuitCount is the number of real suits. It is untyped so it compares directly
// against Suit values.
const SuitCount = 4

func (s Suit) String() string {
	switch s {
	case Clubs:
		return "C"
	case Diamonds:
		return "D"
	case Hearts:
		return "H"
	case Spades:
		return "S"
	}
	return ""
}

// Persian returns the suit name as shown in the app.
func (s Suit) Persian() string {
	switch s {
	case Clubs:
		return "خاج"
	case Diamonds:
		return "خشت"
	case Hearts:
		return "دل"
	case Spades:
		return "پیک"
	}
	return ""
}

// MarshalText renders a suit as its single letter, or "" when there is none.
func (s Suit) MarshalText() ([]byte, error) { return []byte(s.String()), nil }

// UnmarshalText accepts the single letter, the full name, or "" for none.
func (s *Suit) UnmarshalText(b []byte) error {
	v := strings.TrimSpace(string(b))
	if v == "" {
		*s = SuitNone
		return nil
	}
	p, err := ParseSuit(v)
	if err != nil {
		return err
	}
	*s = p
	return nil
}

// ParseSuit accepts C/D/H/S in either case, plus full names.
func ParseSuit(v string) (Suit, error) {
	switch strings.ToUpper(strings.TrimSpace(v)) {
	case "C", "CLUB", "CLUBS":
		return Clubs, nil
	case "D", "DIAMOND", "DIAMONDS":
		return Diamonds, nil
	case "H", "HEART", "HEARTS":
		return Hearts, nil
	case "S", "SPADE", "SPADES":
		return Spades, nil
	}
	return SuitNone, fmt.Errorf("unknown suit %q", v)
}

// Rank runs from 2 to 14 with the ace high.
type Rank uint8

// Ace is the highest rank.
const Ace Rank = 14

func (r Rank) String() string {
	switch r {
	case 10:
		return "T"
	case 11:
		return "J"
	case 12:
		return "Q"
	case 13:
		return "K"
	case 14:
		return "A"
	}
	return strconv.Itoa(int(r))
}

// Card packs a suit and a rank into one byte: suit*13 + (rank-2).
type Card uint8

// NewCard builds a card, panicking on out-of-range input; the engine only
// builds cards from a full deck or from validated input.
func NewCard(s Suit, r Rank) Card {
	if s >= suitCount || r < 2 || r > Ace {
		panic(fmt.Sprintf("cards: invalid card %q/%d", s, r))
	}
	return Card(uint8(s)*13 + uint8(r) - 2)
}

// Suit reports the card's suit.
func (c Card) Suit() Suit { return Suit(uint8(c) / 13) }

// Rank reports the card's rank.
func (c Card) Rank() Rank { return Rank(uint8(c)%13 + 2) }

func (c Card) String() string { return c.Suit().String() + c.Rank().String() }

// Valid reports whether the card is inside the 52-card space.
func (c Card) Valid() bool { return int(c) < 52 }

// ParseCard accepts "S10", "ST", "s2", "HA".
func ParseCard(v string) (Card, error) {
	t := strings.ToUpper(strings.TrimSpace(v))
	if len(t) < 2 {
		return 0, fmt.Errorf("card %q too short", v)
	}
	s, err := ParseSuit(t[:1])
	if err != nil {
		return 0, err
	}
	switch t[1:] {
	case "2", "3", "4", "5", "6", "7", "8", "9":
		n, err := strconv.Atoi(t[1:])
		if err != nil {
			return 0, fmt.Errorf("card %q has an unknown rank", v)
		}
		return NewCard(s, Rank(n)), nil
	case "10", "T":
		return NewCard(s, 10), nil
	case "J":
		return NewCard(s, 11), nil
	case "Q":
		return NewCard(s, 12), nil
	case "K":
		return NewCard(s, 13), nil
	case "A":
		return NewCard(s, Ace), nil
	}
	return 0, fmt.Errorf("card %q has an unknown rank", v)
}

// MustParseCard is ParseCard for tests and fixtures.
func MustParseCard(v string) Card {
	c, err := ParseCard(v)
	if err != nil {
		panic(err)
	}
	return c
}

// MarshalText renders a card in compact form ("S10" becomes "ST").
func (c Card) MarshalText() ([]byte, error) { return []byte(c.String()), nil }

// UnmarshalText parses the compact form.
func (c *Card) UnmarshalText(b []byte) error {
	v, err := ParseCard(string(b))
	if err != nil {
		return err
	}
	*c = v
	return nil
}

// FullDeck returns all 52 cards in canonical order.
func FullDeck() []Card {
	deck := make([]Card, 0, 52)
	for s := Clubs; s < suitCount; s++ {
		for r := Rank(2); r <= Ace; r++ {
			deck = append(deck, NewCard(s, r))
		}
	}
	return deck
}

// Shuffle returns a fresh 52-card deck permuted deterministically from seed.
// The same seed always produces the same order, which is what makes a game
// provably replayable.
func Shuffle(seed [32]byte) []Card {
	deck := FullDeck()
	lo := binary.BigEndian.Uint64(seed[0:8])
	hi := binary.BigEndian.Uint64(seed[8:16])
	r := rand.New(rand.NewPCG(lo, hi))
	r.Shuffle(len(deck), func(i, j int) { deck[i], deck[j] = deck[j], deck[i] })
	return deck
}

// Commit is the value published before play, revealing only that a deck order
// is fixed. Seed itself is revealed once the round is over.
func Commit(seed [32]byte) string {
	h := sha256.Sum256(seed[:])
	return fmt.Sprintf("%x", h)
}

// WinningIndex returns the index of the winning card in a complete trick.
// A trump beats any non-trump; otherwise the highest card of the led suit wins.
func WinningIndex(trick []Card, trump Suit) int {
	best := 0
	for i := 1; i < len(trick); i++ {
		if Beats(trick[i], trick[best], trump) {
			best = i
		}
	}
	return best
}

// Beats reports whether a outranks b in a trick with the given trump suit.
func Beats(a, b Card, trump Suit) bool {
	if a.Suit() == b.Suit() {
		return a.Rank() > b.Rank()
	}
	return a.Suit() == trump
}

// CardsOfSuit returns the subset of hand in suit s, preserving order.
func CardsOfSuit(hand []Card, s Suit) []Card {
	out := make([]Card, 0, len(hand))
	for _, c := range hand {
		if c.Suit() == s {
			out = append(out, c)
		}
	}
	return out
}

// Contains reports whether hand holds c.
func Contains(hand []Card, c Card) bool {
	for _, h := range hand {
		if h == c {
			return true
		}
	}
	return false
}

// Remove deletes the first occurrence of c from hand.
func Remove(hand []Card, c Card) []Card {
	out := make([]Card, 0, len(hand))
	removed := false
	for _, h := range hand {
		if !removed && h == c {
			removed = true
			continue
		}
		out = append(out, h)
	}
	return out
}

// Sorted returns a copy of hand ordered by suit then rank.
func Sorted(hand []Card) []Card {
	out := append([]Card(nil), hand...)
	sort.Slice(out, func(i, j int) bool {
		if out[i].Suit() != out[j].Suit() {
			return out[i].Suit() < out[j].Suit()
		}
		return out[i].Rank() < out[j].Rank()
	})
	return out
}

// Highest returns the highest card, ignoring suit.
func Highest(cs []Card) Card {
	best := cs[0]
	for _, c := range cs[1:] {
		if c.Rank() > best.Rank() {
			best = c
		}
	}
	return best
}

// Lowest returns the lowest card, ignoring suit.
func Lowest(cs []Card) Card {
	best := cs[0]
	for _, c := range cs[1:] {
		if c.Rank() < best.Rank() {
			best = c
		}
	}
	return best
}

// Strings renders a hand for JSON.
func Strings(hand []Card) []string {
	out := make([]string, len(hand))
	for i, c := range hand {
		out[i] = c.String()
	}
	return out
}
