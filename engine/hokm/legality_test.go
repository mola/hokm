package hokm

import (
	"testing"

	"hokm/engine/cards"
	"hokm/engine/proto"
)

// The stated table rule: with none of the led suit, any card is allowed
// (trump included). That is the default, so the view must offer everything.
func TestViewOffersEverythingWhenVoid(t *testing.T) {
	s := trickState(cards.Spades, []string{"S5", "D3", "H9"}, []string{"C7"}, nil)
	if got := s.TableView(0).Legal; len(got) != 3 {
		t.Fatalf("void should allow any card, offered %v", got)
	}
}

// Strict Hokm still exists as a config switch.
func TestStrictTablesForceATrumpWhenVoid(t *testing.T) {
	s := trickState(cards.Spades, []string{"S5", "D3", "H9"}, []string{"C7"}, nil)
	s.Config.AllowAnyWhenVoid = false
	view := s.TableView(0)

	if len(view.Legal) != 1 || view.Legal[0] != "S5" {
		t.Fatalf("legal offered %v, want only S5 (the trump)", view.Legal)
	}
	if _, err := s.Apply(proto.Move{Kind: proto.KindPlay, Seat: 0, Card: "D3"}); err == nil {
		t.Fatal("a non-trump was accepted while void in the led suit")
	}
}

// Void with no trump is any card in both rule sets.
func TestViewOffersEverythingWhenVoidWithoutTrump(t *testing.T) {
	s := trickState(cards.Spades, []string{"D3", "H9"}, []string{"C7"}, nil)
	s.Config.AllowAnyWhenVoid = false
	if got := s.TableView(0).Legal; len(got) != 2 {
		t.Fatalf("legal offered %v, want both cards", got)
	}
}

// Following suit is mandatory even when holding trumps.
func TestViewOffersOnlyTheLedSuitWhenHeld(t *testing.T) {
	s := trickState(cards.Spades, []string{"C2", "S5", "D3"}, []string{"C7"}, nil)
	got := s.TableView(0).Legal
	if len(got) != 1 || got[0] != "C2" {
		t.Fatalf("legal offered %v, want only C2", got)
	}
}

// The table rule players expect: if my partner is already winning the trick, I
// may throw anything when I have none of the led suit instead of wasting a trump.
func TestPartnerWinningFreesTheVoid(t *testing.T) {
	s := trickState(cards.Spades, []string{"S5", "D3"}, []string{"CA"}, []int{2})
	s.Config.AllowAnyWhenVoid = false
	if got := s.TableView(0).Legal; len(got) != 2 {
		t.Fatalf("a winning partner should free the discard, offered %v", got)
	}

	// A strict table keeps the trump obligation.
	strict := trickState(cards.Spades, []string{"S5", "D3"}, []string{"CA"}, []int{2})
	strict.Config.AllowAnyWhenVoid = false
	strict.Config.RequireTrumpEvenIfPartnerWins = true
	if got := strict.TableView(0).Legal; len(got) != 1 || got[0] != "S5" {
		t.Fatalf("strict table offered %v, want only S5", got)
	}
}

// When the partner is not winning, the trump is still forced.
func TestVoidForcesATrumpWhenThePartnerIsNotWinning(t *testing.T) {
	// Right-hand opponent (seat 1) wins with the ace of clubs.
	s := trickState(cards.Spades, []string{"S5", "D3"}, []string{"CA"}, []int{1})
	s.Config.AllowAnyWhenVoid = false
	if got := s.TableView(0).Legal; len(got) != 1 || got[0] != "S5" {
		t.Fatalf("offered %v, want only S5", got)
	}
}
