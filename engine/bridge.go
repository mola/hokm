package engine

import (
	"encoding/json"

	"hokm/engine/proto"
)

// This file is the boundary the mobile and web clients call. Every function
// takes and returns JSON text so the same code can be bound with gomobile (Java
// strings) and compiled to WASM (JS strings) without any marshalling glue in
// the host language.

// GamesJSON lists the playable games.
func GamesJSON() string {
	return marshal(Response{OK: true, Games: IDs()})
}

// RandomSeedJSON returns a fresh 32-byte hex seed for a new match.
func RandomSeedJSON() string {
	return marshal(Response{OK: true, RevealSeed: proto.RandomSeed()})
}

type openRequest struct {
	Game   string          `json:"game"`
	Config json.RawMessage `json:"config"`
	Seed   string          `json:"seed"`
	// Seat pins whose view is returned. An offline client must set it: the view
	// is otherwise built for whoever acts next, and a controller that trusts
	// that value starts acting for the wrong player after the first bot move.
	Seat *int `json:"seat"`
}

// OpenJSON starts a match. Request: {"game":"hokm","config":{...},"seed":"hex"}.
func OpenJSON(req string) string {
	var r openRequest
	if err := json.Unmarshal([]byte(req), &r); err != nil {
		return marshal(errResponse(proto.Errf(proto.CodeBadMove, "invalid request: %v", err)))
	}
	if r.Game == "" {
		r.Game = "hokm"
	}
	g, err := New(r.Game, r.Config, r.Seed)
	if err != nil {
		return marshal(errResponse(err))
	}
	viewSeat := g.SeatToAct()
	if r.Seat != nil {
		viewSeat = *r.Seat
	}
	return marshal(Response{OK: true, Doc: fromGame(g), View: g.View(viewSeat)})
}

// ApplyJSON applies one move. Request: {"doc":{...},"move":{...}} where doc is
// the Document returned by OpenJSON.
func ApplyJSON(req string) string {
	var r struct {
		Doc  json.RawMessage `json:"doc"`
		Move json.RawMessage `json:"move"`
		// ViewSeat keeps the returned view on one player. Without it the view
		// flips to the mover, which is how a client ends up playing the wrong
		// seat.
		ViewSeat *int `json:"viewSeat"`
	}
	if err := json.Unmarshal([]byte(req), &r); err != nil {
		return marshal(errResponse(proto.Errf(proto.CodeBadMove, "invalid request: %v", err)))
	}
	g, err := loadDoc(r.Doc)
	if err != nil {
		return marshal(errResponse(err))
	}
	var m proto.Move
	if err := json.Unmarshal(r.Move, &m); err != nil {
		return marshal(errResponse(proto.Errf(proto.CodeBadMove, "invalid move: %v", err)))
	}
	events, err := g.Apply(m)
	if err != nil {
		return marshal(errResponse(err))
	}
	viewSeat := m.Seat
	if r.ViewSeat != nil {
		viewSeat = *r.ViewSeat
	}
	return marshal(Response{OK: true, Doc: fromGame(g), Events: events, View: g.View(viewSeat)})
}

// ViewJSON returns the redacted view for a seat. Request:
// {"doc":{...},"seat":0}.
func ViewJSON(req string) string {
	var r struct {
		Doc  json.RawMessage `json:"doc"`
		Seat int             `json:"seat"`
	}
	if err := json.Unmarshal([]byte(req), &r); err != nil {
		return marshal(errResponse(proto.Errf(proto.CodeBadMove, "invalid request: %v", err)))
	}
	g, err := loadDoc(r.Doc)
	if err != nil {
		return marshal(errResponse(err))
	}
	return marshal(Response{OK: true, Doc: fromGame(g), View: g.View(r.Seat)})
}

// LegalJSON lists the legal card codes for a seat.
func LegalJSON(req string) string {
	var r struct {
		Doc  json.RawMessage `json:"doc"`
		Seat int             `json:"seat"`
	}
	if err := json.Unmarshal([]byte(req), &r); err != nil {
		return marshal(errResponse(proto.Errf(proto.CodeBadMove, "invalid request: %v", err)))
	}
	g, err := loadDoc(r.Doc)
	if err != nil {
		return marshal(errResponse(err))
	}
	return marshal(Response{OK: true, Cards: g.LegalMoves(r.Seat), Doc: fromGame(g)})
}

// BotJSON returns the move a bot seat would make. Request:
// {"doc":{...},"seat":0,"level":2,"seed":12345}.
func BotJSON(req string) string {
	var r struct {
		Doc   json.RawMessage `json:"doc"`
		Seat  int             `json:"seat"`
		Level int             `json:"level"`
		Seed  int64           `json:"seed"`
	}
	if err := json.Unmarshal([]byte(req), &r); err != nil {
		return marshal(errResponse(proto.Errf(proto.CodeBadMove, "invalid request: %v", err)))
	}
	g, err := loadDoc(r.Doc)
	if err != nil {
		return marshal(errResponse(err))
	}
	if r.Level == 0 {
		r.Level = 2
	}
	m, err := g.Bot(r.Seat, r.Level, r.Seed)
	if err != nil {
		return marshal(errResponse(err))
	}
	return marshal(Response{OK: true, Move: &m})
}

// CommitmentJSON returns the deck commitment for the round in play.
func CommitmentJSON(req string) string {
	g, err := loadDocFromWrapper(req)
	if err != nil {
		return marshal(errResponse(err))
	}
	rev, ok := g.(Revealer)
	if !ok {
		return marshal(errResponse(proto.Errf(proto.CodeBadMove, "game %q has no commitment scheme", g.ID())))
	}
	return marshal(Response{OK: true, Commitment: rev.Commitment()})
}

// RevealJSON returns the round seed once the round is scored.
func RevealJSON(req string) string {
	g, err := loadDocFromWrapper(req)
	if err != nil {
		return marshal(errResponse(err))
	}
	rev, ok := g.(Revealer)
	if !ok {
		return marshal(errResponse(proto.Errf(proto.CodeBadMove, "game %q has no commitment scheme", g.ID())))
	}
	return marshal(Response{OK: true, RevealSeed: rev.Reveal()})
}

// loadDocFromWrapper accepts either {"doc":{...}} or a bare Document.
func loadDocFromWrapper(req string) (Game, error) {
	var wrapper struct {
		Doc json.RawMessage `json:"doc"`
	}
	if err := json.Unmarshal([]byte(req), &wrapper); err != nil {
		return nil, proto.Errf(proto.CodeBadState, "invalid request: %v", err)
	}
	raw := wrapper.Doc
	if len(raw) == 0 {
		raw = json.RawMessage(req)
	}
	return loadDoc(raw)
}

func loadDoc(raw json.RawMessage) (Game, error) {
	var doc Document
	if err := json.Unmarshal(raw, &doc); err != nil {
		return nil, proto.Errf(proto.CodeBadState, "invalid document: %v", err)
	}
	return Load(doc)
}

func marshal(r Response) string {
	b, err := json.Marshal(r)
	if err != nil {
		return `{"ok":false,"code":"internal","error":"cannot marshal response"}`
	}
	return string(b)
}
