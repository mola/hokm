package hokm

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"strings"

	"hokm/engine/cards"
	"hokm/engine/proto"
)

// GameID identifies this rule set in the engine registry and on the wire.
const GameID = "hokm"

// tricksToWinRound is fixed at 7: thirteen tricks are dealt, so seven is a
// majority. Only MatchTargetPoints is configurable.
const tricksToWinRound = 7

// Phase is the point in the match life cycle the table is at.
type Phase uint8

const (
	// PhaseHokm: the hakem holds the first five cards and must name a trump.
	PhaseHokm Phase = iota
	// PhasePlay: cards are being played, one trick at a time.
	PhasePlay
	// PhaseRoundEnd: the round is scored; wait for a "next" move.
	PhaseRoundEnd
	// PhaseMatchEnd: a team reached the match target.
	PhaseMatchEnd
)

func (p Phase) String() string {
	switch p {
	case PhaseHokm:
		return "hokm"
	case PhasePlay:
		return "play"
	case PhaseRoundEnd:
		return "round_end"
	case PhaseMatchEnd:
		return "match_end"
	}
	return "unknown"
}

// LotDeal is one card turned over while drawing for the hakem.
type LotDeal struct {
	Seat int    `json:"seat"`
	Card string `json:"card"`
}

// HakemLot records the deal that decided the opening hakem, so the client can
// show the ritual instead of asserting the result.
type HakemLot struct {
	Seat  int       `json:"seat"`
	Ace   string    `json:"ace"`
	Deals []LotDeal `json:"deals"`
}

// RoundResult is the audit trail of one scored round.
type RoundResult struct {
	Round      int    `json:"round"`
	Hakem      int    `json:"hakem"`
	Trump      string `json:"trump"`
	Tricks     [2]int `json:"tricks"`
	WinnerTeam int    `json:"winnerTeam"`
	Points     int    `json:"points"`
	Kot        bool   `json:"kot"`
	Scores     [2]int `json:"scores"`
	Seed       string `json:"seed"`
}

// State is a complete Hokm match. It is pure data plus rules: no timers, no IO,
// no knowledge of who is a bot. The server owns identity and clocks; the client
// only ever sees View.
type State struct {
	Game      string              `json:"game"`
	Config    Config              `json:"config"`
	Seed      string              `json:"seed"`
	Round     int                 `json:"round"`
	Hakem     int                 `json:"hakem"`
	NextHakem int                 `json:"nextHakem"`
	Trump     cards.Suit          `json:"trump"`
	Phase     Phase               `json:"phase"`
	Hands     [4][]cards.Card     `json:"hands"`
	Rest      []cards.Card        `json:"rest"`
	Trick     []proto.PlayedCard  `json:"trick"`
	History   []proto.TrickResult `json:"history"`
	Tricks    [2]int              `json:"tricks"`
	Scores    [2]int              `json:"scores"`
	Rounds    []RoundResult       `json:"rounds"`

	Turn       int  `json:"turn"`
	Leader     int  `json:"leader"`
	Over       bool `json:"over"`
	WinnerTeam int  `json:"winnerTeam"`

	DeckHash      string    `json:"deckHash"`
	RevealedSeeds []string  `json:"revealedSeeds"`
	HakemLot      *HakemLot `json:"hakemLot,omitempty"`
}

// NewGame starts a match. seed is 32 bytes of hex; an empty seed is generated.
// The first hakem is derived from the seed so a match is reproducible from it.
func NewGame(rawConfig json.RawMessage, seed string) (*State, error) {
	cfg, err := ParseConfig(rawConfig)
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(seed) == "" {
		seed = proto.RandomSeed()
	}
	raw, err := hex.DecodeString(seed)
	if err != nil || len(raw) != 32 {
		return nil, proto.Errf(proto.CodeBadMove, "seed must be 32 bytes of hex")
	}
	s := &State{
		Game:       GameID,
		Config:     cfg,
		Seed:       strings.ToLower(seed),
		Round:      1,
		Trump:      cards.SuitNone,
		WinnerTeam: -1,
	}
	s.Hakem = s.firstHakem()
	s.startRound()
	return s, nil
}

// Load restores a state from JSON, rejecting corrupted or tampered input.
func Load(raw json.RawMessage) (*State, error) {
	s := &State{}
	if err := json.Unmarshal(raw, s); err != nil {
		return nil, proto.Errf(proto.CodeBadState, "invalid state: %v", err)
	}
	if s.Game == "" {
		s.Game = GameID
	}
	if s.Game != GameID {
		return nil, proto.Errf(proto.CodeBadState, "state belongs to game %q", s.Game)
	}
	if s.Phase > PhaseMatchEnd {
		return nil, proto.Errf(proto.CodeBadState, "invalid phase %d", s.Phase)
	}
	if s.Config.MatchTargetPoints == 0 || s.Config.TurnSeconds == 0 {
		s.Config = s.Config.WithDefaults()
	}
	if err := s.Config.Validate(); err != nil {
		return nil, err
	}
	raw36, err := hex.DecodeString(s.Seed)
	if err != nil || len(raw36) != 32 {
		return nil, proto.Errf(proto.CodeBadState, "invalid seed")
	}
	if s.Hakem < 0 || s.Hakem > 3 {
		return nil, proto.Errf(proto.CodeBadState, "invalid hakem seat %d", s.Hakem)
	}
	if err := s.validateCards(); err != nil {
		return nil, err
	}
	return s, nil
}

// RoundSeed derives this round's deck seed. The master seed is never revealed;
// only the per-round value is, so future rounds stay unpredictable.
func (s *State) RoundSeed() [32]byte {
	raw, err := hex.DecodeString(s.Seed)
	if err != nil || len(raw) != 32 {
		panic("hokm: corrupted master seed")
	}
	var n [4]byte
	binary.BigEndian.PutUint32(n[:], uint32(s.Round))

	h := sha256.New()
	h.Write(raw)
	h.Write([]byte("hokm-round-v1"))
	h.Write(n[:])

	var out [32]byte
	copy(out[:], h.Sum(nil))
	return out
}

// firstHakem picks the opening hakem. By default one card is dealt to each seat
// in turn and the seat that receives the first ace takes the role, which is how
// a real table settles it. The lot is derived from the round seed, so the
// commitment published before play covers it and it can be checked on reveal.
func (s *State) firstHakem() int {
	if s.Config.HakemSelection == "seed" {
		raw, err := hex.DecodeString(s.Seed)
		if err != nil || len(raw) != 32 {
			panic("hokm: corrupted master seed")
		}
		return int(binary.BigEndian.Uint32(raw[:4]) % 4)
	}

	round := s.RoundSeed()
	lot := sha256.Sum256(append(round[:], []byte("lot-v1")...))
	deck := cards.Shuffle(lot)

	deals := make([]LotDeal, 0, 16)
	for i, c := range deck {
		seat := i % 4
		deals = append(deals, LotDeal{Seat: seat, Card: c.String()})
		if c.Rank() == cards.Ace {
			s.HakemLot = &HakemLot{Seat: seat, Ace: c.String(), Deals: deals}
			return seat
		}
	}
	return 0
}

// startRound shuffles, deals the opening hands and waits for the hakem.
func (s *State) startRound() {
	seed := s.RoundSeed()
	s.DeckHash = cards.Commit(seed)
	deck := cards.Shuffle(seed)

	s.Hands = [4][]cards.Card{}
	n := 0
	take := func(seat, k int) {
		s.Hands[seat] = append(s.Hands[seat], deck[n:n+k]...)
		n += k
	}
	take(s.Hakem, s.Config.FirstDealHakem)
	for i := 1; i < 4; i++ {
		take((s.Hakem+i)%4, s.Config.FirstDealOther)
	}
	for i := range s.Hands {
		s.Hands[i] = cards.Sorted(s.Hands[i])
	}

	if len(deck) > n {
		s.Rest = append([]cards.Card(nil), deck[n:]...)
	} else {
		s.Rest = nil
	}

	s.Trick = nil
	s.History = nil
	s.Tricks = [2]int{}
	s.Trump = cards.SuitNone
	s.Phase = PhaseHokm
	s.Turn = s.Hakem
	s.Leader = s.Hakem
	s.NextHakem = s.Hakem
}

// dealRest completes every hand to thirteen after the trump is named.
func (s *State) dealRest() {
	seat := s.Hakem
	for guard := 0; len(s.Rest) > 0 && guard < 200; guard++ {
		if len(s.Hands[seat]) < 13 {
			s.Hands[seat] = append(s.Hands[seat], s.Rest[0])
			s.Rest = s.Rest[1:]
		}
		seat = (seat + 1) % 4
	}
	for i := range s.Hands {
		s.Hands[i] = cards.Sorted(s.Hands[i])
	}
}

func (s *State) chooseHokm(seat int, suit cards.Suit) ([]proto.Event, error) {
	if s.Phase != PhaseHokm {
		return nil, proto.Errf(proto.CodeWrongPhase, "trump can only be chosen after the first deal")
	}
	if seat != s.Hakem {
		return nil, proto.Errf(proto.CodeNotYourTurn, "only the hakem (seat %d) chooses the trump", s.Hakem)
	}
	if suit >= cards.SuitCount {
		return nil, proto.Errf(proto.CodeBadSuit, "invalid trump suit")
	}

	s.Trump = suit
	s.dealRest()
	s.Phase = PhasePlay
	s.Turn = s.Hakem
	s.Leader = s.Hakem

	return []proto.Event{
		{Type: "hokm_chosen", Seat: seat, Suit: suit.String()},
		{Type: "round_started", Seat: s.Hakem, Round: s.Round},
	}, nil
}

func (s *State) play(seat int, c cards.Card) ([]proto.Event, error) {
	if s.Over || s.Phase == PhaseMatchEnd {
		return nil, proto.Errf(proto.CodeMatchOver, "the match is over")
	}
	if s.Phase != PhasePlay {
		return nil, proto.Errf(proto.CodeWrongPhase, "cards cannot be played in phase %s", s.Phase)
	}
	if seat != s.Turn {
		return nil, proto.Errf(proto.CodeNotYourTurn, "wait for seat %d", s.Turn)
	}
	if !cards.Contains(s.Hands[seat], c) {
		return nil, proto.Errf(proto.CodeNotInHand, "seat %d does not hold %s", seat, c)
	}
	if !cards.Contains(s.legalFor(seat), c) {
		return nil, proto.Errf(proto.CodeIllegalMove, "%s is not legal here", c)
	}

	s.Hands[seat] = cards.Remove(s.Hands[seat], c)
	s.Trick = append(s.Trick, proto.PlayedCard{Seat: seat, Card: c})
	events := []proto.Event{{Type: "card_played", Seat: seat, Card: c.String()}}

	if len(s.Trick) == 4 {
		return append(events, s.resolveTrick()...), nil
	}
	s.Turn = (seat + 1) % 4
	return events, nil
}

// legalFor returns the cards seat may legally play right now.
func (s *State) legalFor(seat int) []cards.Card {
	hand := s.Hands[seat]
	if len(hand) == 0 {
		return nil
	}
	if len(s.Trick) == 0 {
		return append([]cards.Card(nil), hand...)
	}
	led := s.Trick[0].Card.Suit()
	if sameSuit := cards.CardsOfSuit(hand, led); len(sameSuit) > 0 {
		return sameSuit
	}
	if !s.Config.AllowAnyWhenVoid && s.Trump != cards.SuitNone && !s.partnerWinning(seat) {
		if trumps := cards.CardsOfSuit(hand, s.Trump); len(trumps) > 0 {
			return trumps
		}
	}
	return append([]cards.Card(nil), hand...)
}

// partnerWinning reports whether this seat's partner currently holds the
// winning card of the trick. A winning partner frees a void player to discard
// anything, unless the table asks for the strict rule.
func (s *State) partnerWinning(seat int) bool {
	if s.Config.RequireTrumpEvenIfPartnerWins || len(s.Trick) == 0 {
		return false
	}
	cs := make([]cards.Card, len(s.Trick))
	for i, p := range s.Trick {
		cs[i] = p.Card
	}
	best := cards.WinningIndex(cs, s.Trump)
	return s.Trick[best].Seat == (seat+2)%4
}

// Legal returns the legal cards as values.
func (s *State) Legal(seat int) []cards.Card {
	if s.Phase != PhasePlay || s.Over {
		return nil
	}
	if seat < 0 || seat > 3 {
		return nil
	}
	return s.legalFor(seat)
}

func (s *State) resolveTrick() []proto.Event {
	cardsInTrick := make([]cards.Card, len(s.Trick))
	for i, p := range s.Trick {
		cardsInTrick[i] = p.Card
	}
	idx := cards.WinningIndex(cardsInTrick, s.Trump)
	win := s.Trick[idx]
	team := win.Seat % 2

	s.Tricks[team]++
	s.History = append(s.History, proto.TrickResult{
		Leader: s.Trick[0].Seat,
		Plays:  append([]proto.PlayedCard(nil), s.Trick...),
		Winner: win.Seat,
		Team:   team,
	})
	s.Trick = nil
	s.Leader = win.Seat
	s.Turn = win.Seat

	events := []proto.Event{{
		Type:   "trick_won",
		Seat:   win.Seat,
		Card:   win.Card.String(),
		Team:   team,
		Tricks: s.Tricks,
	}}
	if s.Tricks[team] >= tricksToWinRound {
		events = append(events, s.finishRound(team)...)
	}
	return events
}

// finishRound scores the round. The hakem's team keeps the role when it wins;
// otherwise the role moves one seat counter-clockwise, which hands it to the
// team that just won.
func (s *State) finishRound(winnerTeam int) []proto.Event {
	hakemTeam := s.Hakem % 2

	points := 1
	kot := s.Tricks[1-winnerTeam] == 0
	if kot {
		points += s.Config.KotBonusPoints
	}
	s.Scores[winnerTeam] += points

	seed := s.RoundSeed()
	seedHex := hex.EncodeToString(seed[:])
	s.RevealedSeeds = append(s.RevealedSeeds, seedHex)
	s.Rounds = append(s.Rounds, RoundResult{
		Round:      s.Round,
		Hakem:      s.Hakem,
		Trump:      s.Trump.String(),
		Tricks:     s.Tricks,
		WinnerTeam: winnerTeam,
		Points:     points,
		Kot:        kot,
		Scores:     s.Scores,
		Seed:       seedHex,
	})

	if winnerTeam == hakemTeam {
		s.NextHakem = s.Hakem
	} else {
		s.NextHakem = (s.Hakem + 1) % 4
	}

	s.Phase = PhaseRoundEnd
	events := []proto.Event{{
		Type:   "round_scored",
		Team:   winnerTeam,
		Tricks: s.Tricks,
		Points: points,
		Round:  s.Round,
		Card:   seedHex,
	}}

	if s.Scores[winnerTeam] >= s.Config.MatchTargetPoints {
		s.Phase = PhaseMatchEnd
		s.Over = true
		s.WinnerTeam = winnerTeam
		events = append(events, proto.Event{
			Type:   "match_over",
			Team:   winnerTeam,
			Tricks: s.Tricks,
			Points: s.Scores[winnerTeam],
			Round:  s.Round,
		})
	}
	return events
}

func (s *State) nextRound() ([]proto.Event, error) {
	if s.Phase != PhaseRoundEnd {
		return nil, proto.Errf(proto.CodeWrongPhase, "no round to advance from")
	}
	s.Hakem = s.NextHakem
	s.Round++
	s.startRound()
	return []proto.Event{{Type: "round_started", Seat: s.Hakem, Round: s.Round}}, nil
}

// Apply validates and applies one move, returning the events it produced.
func (s *State) Apply(m proto.Move) ([]proto.Event, error) {
	switch m.Kind {
	case proto.KindHokm:
		suit, err := cards.ParseSuit(m.Suit)
		if err != nil {
			return nil, proto.Errf(proto.CodeBadSuit, "%v", err)
		}
		return s.chooseHokm(m.Seat, suit)
	case proto.KindPlay:
		c, err := cards.ParseCard(m.Card)
		if err != nil {
			return nil, proto.Errf(proto.CodeBadCard, "%v", err)
		}
		return s.play(m.Seat, c)
	case proto.KindNext:
		return s.nextRound()
	}
	return nil, proto.Errf(proto.CodeBadMove, "move kind %q is not part of Hokm", m.Kind)
}

// ID implements the engine.Game contract.
func (s *State) ID() string { return GameID }

// Stage implements the engine.Game contract.
func (s *State) Stage() string { return s.Phase.String() }

// SeatToAct implements the engine.Game contract. It returns -1 when nobody can
// act.
func (s *State) SeatToAct() int {
	if s.Phase == PhasePlay || s.Phase == PhaseHokm {
		return s.Turn
	}
	return -1
}

// IsOver implements the engine.Game contract.
func (s *State) IsOver() bool { return s.Over }

// Snapshot implements the engine.Game contract. It includes every hand, so it
// must never be sent to a client; use View for that.
func (s *State) Snapshot() any { return s }

// LegalMoves implements the engine.Game contract, returning card codes.
func (s *State) LegalMoves(seat int) []string { return cards.Strings(s.Legal(seat)) }

// clone deep-copies the state. Used by the search-based bot; slices are copied
// so the original is never mutated.
func (s *State) clone() *State {
	c := *s
	c.Hands = [4][]cards.Card{}
	for i := range s.Hands {
		c.Hands[i] = append([]cards.Card(nil), s.Hands[i]...)
	}
	c.Rest = append([]cards.Card(nil), s.Rest...)
	c.Trick = append([]proto.PlayedCard(nil), s.Trick...)
	c.History = append([]proto.TrickResult(nil), s.History...)
	for i := range c.History {
		c.History[i].Plays = append([]proto.PlayedCard(nil), s.History[i].Plays...)
	}
	c.Rounds = append([]RoundResult(nil), s.Rounds...)
	c.RevealedSeeds = append([]string(nil), s.RevealedSeeds...)
	return &c
}

// validateCards enforces the invariant every legal state satisfies: exactly 52
// distinct cards spread over hands, the undealt pile, the current trick and
// history.
func (s *State) validateCards() error {
	var seen [52]bool
	total := 0
	add := func(c cards.Card) error {
		if !c.Valid() {
			return proto.Errf(proto.CodeBadState, "card value %d out of range", c)
		}
		if seen[int(c)] {
			return proto.Errf(proto.CodeBadState, "duplicate card %s", c)
		}
		seen[int(c)] = true
		total++
		return nil
	}
	for seat := range s.Hands {
		for _, c := range s.Hands[seat] {
			if err := add(c); err != nil {
				return err
			}
		}
	}
	for _, c := range s.Rest {
		if err := add(c); err != nil {
			return err
		}
	}
	for _, p := range s.Trick {
		if err := add(p.Card); err != nil {
			return err
		}
	}
	for _, t := range s.History {
		for _, p := range t.Plays {
			if err := add(p.Card); err != nil {
				return err
			}
		}
	}
	if total != 52 {
		return proto.Errf(proto.CodeBadState, "expected 52 cards, found %d", total)
	}
	return nil
}
