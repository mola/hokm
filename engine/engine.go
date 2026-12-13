// Package engine is the single entry point for game rules. It owns the registry
// of supported games and the JSON bridge that every host calls: the Go server
// in-process, Android through gomobile, and the browser through WASM.
//
// Adding a game means writing its rules package and registering it here; no
// host code changes, because every host is generic over this contract.
package engine

import (
	"encoding/json"
	"sort"

	"hokm/engine/proto"
)

// Game is the contract a rules package must satisfy. Everything is expressed in
// plain data so the same object drives the server's table actor and the offline
// client.
type Game interface {
	// ID is the registry key, e.g. "hokm".
	ID() string
	// Stage names the current step of the match, for UI switching.
	Stage() string
	// SeatToAct is the seat whose move is expected, or -1 when nobody may act.
	SeatToAct() int
	// IsOver reports whether the match is finished.
	IsOver() bool
	// LegalMoves lists the moves available to a seat (card codes for trick games).
	LegalMoves(seat int) []string
	// Apply validates and applies one move, returning the events it produced.
	Apply(m proto.Move) ([]proto.Event, error)
	// View is what a seat is allowed to know. Never contains hidden information.
	View(seat int) any
	// Snapshot is the complete state. Server-side only.
	Snapshot() any
	// Bot returns the move a bot seat would make, without applying it.
	Bot(seat, level int, seed int64) (proto.Move, error)
}

// GameType builds and restores a game.
type GameType struct {
	New  func(cfg json.RawMessage, seed string) (Game, error)
	Load func(state json.RawMessage) (Game, error)
}

// Revealer is implemented by games that publish a deck commitment and later
// reveal the seed that produced the deal.
type Revealer interface {
	Commitment() string
	Reveal() string
}

var registry = map[string]GameType{}

// Register adds a game. It is called from builtin.go, never at runtime.
func Register(id string, t GameType) { registry[id] = t }

// IDs lists the registered games, sorted.
func IDs() []string {
	out := make([]string, 0, len(registry))
	for id := range registry {
		out = append(out, id)
	}
	sort.Strings(out)
	return out
}

// New starts a match of the named game. cfg may be nil for game defaults.
func New(gameID string, cfg json.RawMessage, seed string) (Game, error) {
	t, ok := registry[gameID]
	if !ok {
		return nil, proto.Errf(proto.CodeBadMove, "unknown game %q", gameID)
	}
	return t.New(cfg, seed)
}

// Document is the portable state envelope passed between server, app and web.
// The app treats State as opaque except through this package.
type Document struct {
	Game  string          `json:"game"`
	State json.RawMessage `json:"state"`
}

// Response is the uniform result of every bridge call. Exactly one of the
// payload fields is set.
type Response struct {
	OK         bool          `json:"ok"`
	Code       string        `json:"code,omitempty"`
	Error      string        `json:"error,omitempty"`
	Doc        *Document     `json:"doc,omitempty"`
	Events     []proto.Event `json:"events,omitempty"`
	View       any           `json:"view,omitempty"`
	Cards      []string      `json:"cards,omitempty"`
	Move       *proto.Move   `json:"move,omitempty"`
	Games      []string      `json:"games,omitempty"`
	Commitment string        `json:"commitment,omitempty"`
	RevealSeed string        `json:"revealSeed,omitempty"`
}

func fromGame(g Game) *Document {
	raw, err := json.Marshal(g.Snapshot())
	if err != nil {
		return nil
	}
	return &Document{Game: g.ID(), State: raw}
}

// errResponse wraps an error into the uniform response shape.
func errResponse(err error) Response {
	if err == nil {
		return Response{OK: false, Code: "internal", Error: "unknown error"}
	}
	return Response{OK: false, Code: proto.Code(err), Error: err.Error()}
}

// Load restores a game from a Document.
func Load(doc Document) (Game, error) {
	t, ok := registry[doc.Game]
	if !ok {
		return nil, proto.Errf(proto.CodeBadMove, "unknown game %q", doc.Game)
	}
	raw, err := unwrapRaw(doc.State)
	if err != nil {
		return nil, err
	}
	return t.Load(raw)
}

// unwrapRaw tolerates a state that was passed as a JSON string instead of an
// embedded object, which happens when a host stores the document in a TEXT
// column.
func unwrapRaw(raw json.RawMessage) (json.RawMessage, error) {
	if len(raw) == 0 {
		return nil, proto.Errf(proto.CodeBadState, "document has no state")
	}
	if raw[0] == '"' {
		var s string
		if err := json.Unmarshal(raw, &s); err != nil {
			return nil, proto.Errf(proto.CodeBadState, "invalid state string: %v", err)
		}
		return json.RawMessage(s), nil
	}
	return raw, nil
}
