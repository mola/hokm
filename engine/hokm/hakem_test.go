package hokm

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"strings"
	"testing"

	"hokm/engine/cards"
	"hokm/engine/proto"
)

// The rule players expect: deal one card to each seat in turn, whoever gets the
// first ace becomes hakem. The lot must be reproducible from the round seed, so
// the published commitment covers it.
func TestFirstHakemIsTheSeatThatGetsTheAce(t *testing.T) {
	s, err := NewGame(nil, testSeed())
	if err != nil {
		t.Fatal(err)
	}
	if s.Config.HakemSelection != "ace" {
		t.Fatalf("default hakem selection is %q, want ace", s.Config.HakemSelection)
	}

	round := s.RoundSeed()
	lot := sha256.Sum256(append(round[:], []byte("lot-v1")...))
	deck := cards.Shuffle(lot)

	first := -1
	for i, c := range deck {
		if c.Rank() == cards.Ace {
			first = i
			break
		}
	}
	if first < 0 {
		t.Fatal("the lot deck has no ace")
	}
	if s.Hakem != first%4 {
		t.Fatalf("hakem is seat %d, but the first ace falls to seat %d", s.Hakem, first%4)
	}
}

func TestHakemIsDeterministicAndSpreadsAcrossSeats(t *testing.T) {
	seen := [4]int{}
	for i := 0; i < 200; i++ {
		s, err := NewGame(nil, proto.RandomSeed())
		if err != nil {
			t.Fatal(err)
		}
		seen[s.Hakem]++
	}
	for seat, n := range seen {
		if n == 0 {
			t.Fatalf("seat %d never became hakem over 200 matches: %v", seat, seen)
		}
	}

	first, err := NewGame(nil, testSeed())
	if err != nil {
		t.Fatal(err)
	}
	second, err := NewGame(nil, testSeed())
	if err != nil {
		t.Fatal(err)
	}
	if first.Hakem != second.Hakem {
		t.Fatalf("same seed gave hakem %d and %d", first.Hakem, second.Hakem)
	}
}

func TestHakemSelectionCanUseTheSeed(t *testing.T) {
	cfg, err := json.Marshal(map[string]any{"hakemSelection": "seed"})
	if err != nil {
		t.Fatal(err)
	}
	s, err := NewGame(cfg, testSeed())
	if err != nil {
		t.Fatal(err)
	}
	raw, err := hex.DecodeString(testSeed())
	if err != nil {
		t.Fatal(err)
	}
	want := int(binary.BigEndian.Uint32(raw[:4]) % 4)
	if s.Hakem != want {
		t.Fatalf("hakem is seat %d, want %d from the seed", s.Hakem, want)
	}
}

func TestHakemLotShowsEveryCardDealtUntilTheAce(t *testing.T) {
	s, err := NewGame(nil, testSeed())
	if err != nil {
		t.Fatal(err)
	}
	lot := s.HakemLot
	if lot == nil {
		t.Fatal("the engine must record the draw")
	}
	if len(lot.Deals) == 0 {
		t.Fatal("no cards were dealt")
	}

	// Cards go round the table one at a time, starting at seat 0.
	for i, deal := range lot.Deals {
		if deal.Seat != i%4 {
			t.Fatalf("deal %d went to seat %d, want %d", i, deal.Seat, i%4)
		}
	}

	last := lot.Deals[len(lot.Deals)-1]
	if last.Card != lot.Ace {
		t.Fatalf("the last card is %s, want the ace %s", last.Card, lot.Ace)
	}
	if last.Seat != lot.Seat || lot.Seat != s.Hakem {
		t.Fatalf("lot seat %d / ace seat %d / hakem %d disagree", lot.Seat, last.Seat, s.Hakem)
	}
	if !strings.HasSuffix(lot.Ace, "A") {
		t.Fatalf("%s is not an ace", lot.Ace)
	}

	// Dealing stops at the first ace: exactly one ace among the deals.
	aces := 0
	for _, deal := range lot.Deals {
		if strings.HasSuffix(deal.Card, "A") {
			aces++
		}
	}
	if aces != 1 {
		t.Fatalf("%d aces dealt, want exactly 1", aces)
	}

	// The view carries it only while the opening hakem is being shown.
	if v := s.TableView(0); v.HakemLot == nil {
		t.Fatal("round 1 must expose the draw")
	}
	if _, err := s.Apply(proto.Move{Kind: proto.KindHokm, Seat: s.Hakem, Suit: "S"}); err != nil {
		t.Fatal(err)
	}
	if v := s.TableView(0); v.HakemLot != nil {
		t.Fatal("the draw must not be replayed after the trump is chosen")
	}
}
