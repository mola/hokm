package engine

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
)

func mustMap(t *testing.T, v any) map[string]any {
	t.Helper()
	m, ok := v.(map[string]any)
	if !ok {
		t.Fatalf("expected an object, got %T", v)
	}
	return m
}

func decode(t *testing.T, raw string) map[string]any {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal([]byte(raw), &m); err != nil {
		t.Fatalf("invalid bridge response %q: %v", raw, err)
	}
	return m
}

func TestGamesListsHokm(t *testing.T) {
	body := GamesJSON()
	if !strings.Contains(body, "hokm") {
		t.Fatalf("registry does not advertise hokm: %s", body)
	}
}

func TestOpenJSONIsReproducibleFromTheSeed(t *testing.T) {
	seed := mustMap(t, decode(t, RandomSeedJSON()))["revealSeed"].(string)
	first := decode(t, OpenJSON(fmt.Sprintf(`{"game":"hokm","seed":%q}`, seed)))
	second := decode(t, OpenJSON(fmt.Sprintf(`{"game":"hokm","seed":%q}`, seed)))

	firstDoc, err := json.Marshal(first["doc"])
	if err != nil {
		t.Fatal(err)
	}
	secondDoc, err := json.Marshal(second["doc"])
	if err != nil {
		t.Fatal(err)
	}
	if string(firstDoc) != string(secondDoc) {
		t.Fatal("the same seed must produce the same match")
	}
}

func TestBridgeOfflineFlow(t *testing.T) {
	seed := mustMap(t, decode(t, RandomSeedJSON()))["revealSeed"].(string)
	state := decode(t, OpenJSON(fmt.Sprintf(`{"game":"hokm","seed":%q}`, seed)))
	if state["ok"] != true {
		t.Fatalf("open failed: %v", state)
	}
	doc, err := json.Marshal(state["doc"])
	if err != nil {
		t.Fatal(err)
	}

	commit := decode(t, CommitmentJSON(fmt.Sprintf(`{"doc":%s}`, doc)))
	if len(commit["commitment"].(string)) != 64 {
		t.Fatalf("commitment %v is not a 32-byte hash", commit["commitment"])
	}
	reveal := decode(t, RevealJSON(fmt.Sprintf(`{"doc":%s}`, doc)))
	if _, present := reveal["revealSeed"]; present {
		t.Fatal("the seed must not be revealed during play")
	}

	view := mustMap(t, state["view"])
	for step := 0; step < 24; step++ {
		seat := int(view["turn"].(float64))
		bot := decode(t, BotJSON(fmt.Sprintf(`{"doc":%s,"seat":%d,"level":3,"seed":%d}`, doc, seat, step)))
		if bot["ok"] != true {
			t.Fatalf("step %d: bot failed: %v", step, bot)
		}
		move, err := json.Marshal(bot["move"])
		if err != nil {
			t.Fatal(err)
		}
		applied := decode(t, ApplyJSON(fmt.Sprintf(`{"doc":%s,"move":%s}`, doc, move)))
		if applied["ok"] != true {
			t.Fatalf("step %d: apply failed for move %s: %v", step, move, applied)
		}
		doc, err = json.Marshal(applied["doc"])
		if err != nil {
			t.Fatal(err)
		}
		view = mustMap(t, applied["view"])
	}

	if _, leaked := view["hands"]; leaked {
		t.Fatal("the bridge view leaked the full hands")
	}
	hand, ok := view["hand"].([]any)
	if !ok || len(hand) == 0 || len(hand) > 13 {
		t.Fatalf("view hand is %v, want between 1 and 13 cards", view["hand"])
	}

	legal := decode(t, LegalJSON(fmt.Sprintf(`{"doc":%s,"seat":0}`, doc)))
	if legal["ok"] != true {
		t.Fatalf("legal failed: %v", legal)
	}
}

func TestBridgeRejectsUnknownGame(t *testing.T) {
	r := decode(t, OpenJSON(`{"game":"chess"}`))
	if r["ok"] != false {
		t.Fatalf("unknown game was accepted: %v", r)
	}
	if r["code"] != "bad_move" {
		t.Fatalf("code %v, want bad_move", r["code"])
	}
}

func TestBridgeRejectsIllegalMoveWithACode(t *testing.T) {
	seed := mustMap(t, decode(t, RandomSeedJSON()))["revealSeed"].(string)
	state := decode(t, OpenJSON(fmt.Sprintf(`{"game":"hokm","seed":%q}`, seed)))
	doc, err := json.Marshal(state["doc"])
	if err != nil {
		t.Fatal(err)
	}
	applied := decode(t, ApplyJSON(fmt.Sprintf(`{"doc":%s,"move":{"kind":"play","seat":0,"card":"C2"}}`, doc)))
	if applied["ok"] != false {
		t.Fatalf("an illegal move was accepted: %v", applied)
	}
	if applied["code"] == "" || applied["code"] == nil {
		t.Fatalf("rejection has no machine code: %v", applied)
	}
}

func TestBridgeRejectsCorruptDocument(t *testing.T) {
	r := decode(t, ApplyJSON(`{"doc":{"game":"hokm","state":{"game":"hokm"}},"move":{"kind":"next"}}`))
	if r["ok"] != false || r["code"] != "bad_state" {
		t.Fatalf("corrupt state was accepted: %v", r)
	}
}

// The offline controller keeps one seat for the whole match. The bridge must
// return that seat's view even when a bot moved last, otherwise the client
// starts playing the wrong hand and the game runs away on its own.
func TestBridgeKeepsTheViewOnThePinnedSeat(t *testing.T) {
	for attempt := 0; attempt < 80; attempt++ {
		seed := mustMap(t, decode(t, RandomSeedJSON()))["revealSeed"].(string)

		unpinned := decode(t, OpenJSON(fmt.Sprintf(`{"game":"hokm","seed":%q}`, seed)))
		unpinnedView := mustMap(t, unpinned["view"])
		hakem := int(unpinnedView["hakem"].(float64))
		if hakem == 0 {
			continue // need a match where the hakem is not the pinned seat
		}
		if got := int(unpinnedView["you"].(float64)); got != hakem {
			t.Fatalf("unpinned view is for seat %d, expected the acting hakem %d", got, hakem)
		}

		pinned := decode(t, OpenJSON(fmt.Sprintf(`{"game":"hokm","seed":%q,"seat":0}`, seed)))
		view := mustMap(t, pinned["view"])
		if got := int(view["you"].(float64)); got != 0 {
			t.Fatalf("pinned view is for seat %d, want 0", got)
		}

		doc, err := json.Marshal(pinned["doc"])
		if err != nil {
			t.Fatal(err)
		}
		seat := int(view["turn"].(float64))
		bot := decode(t, BotJSON(fmt.Sprintf(`{"doc":%s,"seat":%d,"level":2,"seed":1}`, doc, seat)))
		move, err := json.Marshal(bot["move"])
		if err != nil {
			t.Fatal(err)
		}
		applied := decode(t, ApplyJSON(fmt.Sprintf(`{"doc":%s,"move":%s,"viewSeat":0}`, doc, move)))
		after := mustMap(t, applied["view"])
		if got := int(after["you"].(float64)); got != 0 {
			t.Fatalf("after a move by seat %d the view belongs to seat %d", seat, got)
		}
		return
	}
	t.Fatal("no seed produced a hakem other than seat 0")
}
