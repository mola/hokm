package cards

import "testing"

func TestFullDeckIsFiftyTwoDistinctCards(t *testing.T) {
	deck := FullDeck()
	if len(deck) != 52 {
		t.Fatalf("deck has %d cards, want 52", len(deck))
	}
	seen := make(map[Card]bool, 52)
	for _, c := range deck {
		if !c.Valid() {
			t.Fatalf("card %d is outside the deck", c)
		}
		if seen[c] {
			t.Fatalf("duplicate card %s", c)
		}
		seen[c] = true
	}
}

func TestCardTextRoundTrip(t *testing.T) {
	for _, c := range FullDeck() {
		parsed, err := ParseCard(c.String())
		if err != nil {
			t.Fatalf("parse %q: %v", c.String(), err)
		}
		if parsed != c {
			t.Fatalf("round trip %q -> %s", c.String(), parsed)
		}
	}
	for _, tc := range []struct{ in, want string }{
		{"S10", "ST"},
		{"ht", "HT"},
		{"da", "DA"},
		{"c2", "C2"},
	} {
		c, err := ParseCard(tc.in)
		if err != nil {
			t.Fatalf("parse %q: %v", tc.in, err)
		}
		if c.String() != tc.want {
			t.Fatalf("parse %q gave %q, want %q", tc.in, c.String(), tc.want)
		}
	}
}

func TestParseCardRejectsGarbage(t *testing.T) {
	for _, v := range []string{"", "S", "X2", "S1", "S11", "ZZ", "10"} {
		if _, err := ParseCard(v); err == nil {
			t.Fatalf("ParseCard(%q) should have failed", v)
		}
	}
}

func TestShuffleIsDeterministicAndAPermutation(t *testing.T) {
	var seed [32]byte
	copy(seed[:], "seed-a")

	first := Shuffle(seed)
	second := Shuffle(seed)
	for i := range first {
		if first[i] != second[i] {
			t.Fatalf("same seed produced different decks at %d: %s vs %s", i, first[i], second[i])
		}
	}

	seen := make(map[Card]bool, 52)
	for _, c := range first {
		if seen[c] {
			t.Fatalf("shuffle duplicated %s", c)
		}
		seen[c] = true
	}

	var other [32]byte
	copy(other[:], "seed-b")
	third := Shuffle(other)
	identical := true
	for i := range first {
		if first[i] != third[i] {
			identical = false
			break
		}
	}
	if identical {
		t.Fatal("two different seeds produced the same deck")
	}
}

func TestCommitHidesTheSeed(t *testing.T) {
	var seed [32]byte
	copy(seed[:], "commit-me")
	commit := Commit(seed)
	if len(commit) != 64 {
		t.Fatalf("commitment is %d hex chars, want 64", len(commit))
	}
	var same [32]byte
	copy(same[:], "commit-me")
	if Commit(same) != commit {
		t.Fatal("commitment is not deterministic")
	}
	var different [32]byte
	copy(different[:], "commit-me2")
	if Commit(different) == commit {
		t.Fatal("different seeds produced the same commitment")
	}
}

func TestWinningIndex(t *testing.T) {
	tests := []struct {
		name  string
		trick []string
		trump Suit
		want  int
	}{
		{"highest of the led suit wins", []string{"C5", "C9", "C2", "C7"}, Hearts, 1},
		{"a trump beats the led suit", []string{"C5", "C9", "H2", "C7"}, Hearts, 2},
		{"the higher trump wins", []string{"C5", "S2", "H4", "H3"}, Hearts, 2},
		{"off suits never win", []string{"C5", "DA", "H9", "C7"}, Hearts, 2},
		{"first card wins when it is highest", []string{"SA", "C9", "H2", "C7"}, Spades, 0},
	}
	for _, tc := range tests {
		trick := make([]Card, len(tc.trick))
		for i, v := range tc.trick {
			trick[i] = MustParseCard(v)
		}
		if got := WinningIndex(trick, tc.trump); got != tc.want {
			t.Errorf("%s: winner index %d, want %d", tc.name, got, tc.want)
		}
	}
}

func TestSuitText(t *testing.T) {
	for _, su := range []Suit{Clubs, Diamonds, Hearts, Spades} {
		parsed, err := ParseSuit(su.String())
		if err != nil || parsed != su {
			t.Fatalf("suit %q round trip failed: %v", su, err)
		}
	}
	b, _ := SuitNone.MarshalText()
	if string(b) != "" {
		t.Fatalf("no-trump should marshal to empty, got %q", b)
	}
	var s Suit
	if err := s.UnmarshalText(nil); err != nil || s != SuitNone {
		t.Fatalf("empty text should mean no trump, got %v %v", s, err)
	}
}
