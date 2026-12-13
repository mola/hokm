package hokm

import (
	"encoding/json"
	"testing"

	"hokm/engine/proto"
)

// The Dart client decodes these exact keys. Renaming one silently breaks the
// app with no compile error anywhere, so the wire shape is pinned by a test.
func TestViewJSONShapeIsStable(t *testing.T) {
	s, err := NewGame(nil, testSeed())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Apply(proto.Move{Kind: proto.KindHokm, Seat: s.Hakem, Suit: "S"}); err != nil {
		t.Fatal(err)
	}

	raw, err := json.Marshal(s.TableView(0))
	if err != nil {
		t.Fatal(err)
	}
	var got map[string]any
	if err := json.Unmarshal(raw, &got); err != nil {
		t.Fatal(err)
	}

	for _, key := range []string{
		"game", "phase", "round", "hakem", "trump", "turn", "you", "hand",
		"counts", "trick", "leader", "teamTricks", "scores", "legal",
		"winnerTeam", "over", "deckHash", "turnSeconds", "restCount", "rounds",
	} {
		if _, ok := got[key]; !ok {
			t.Errorf("view is missing %q, which the Dart client reads", key)
		}
	}

	for _, key := range []string{"hands", "seed", "rest"} {
		if _, ok := got[key]; ok {
			t.Errorf("view leaks private field %q", key)
		}
	}

	if hand, ok := got["hand"].([]any); !ok || len(hand) != 13 {
		t.Errorf("hand has %v cards, want 13", got["hand"])
	}
	if counts, ok := got["counts"].([]any); !ok || len(counts) != 4 {
		t.Errorf("counts is %v, want four seats", got["counts"])
	}
}
