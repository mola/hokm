package hokm

import (
	"math/rand/v2"

	"hokm/engine/cards"
	"hokm/engine/proto"
)

// Bot difficulty levels, stable on the wire.
const (
	LevelEasy   = 1
	LevelNormal = 2
	LevelHard   = 3
)

// SearchSamples is how many hidden-hand worlds the hard bot samples per
// candidate move. Lowering it trades strength for speed in tests and load runs.
var SearchSamples = 32

// Policy chooses a card. It receives only what that seat may legally know, so a
// policy can never cheat by construction.
type Policy func(s *State, seat int, rng *rand.Rand) (cards.Card, error)

// PolicyFor maps a level to its policy.
func PolicyFor(level int) Policy {
	switch level {
	case LevelEasy:
		return easyPolicy
	case LevelHard:
		return hardPolicy
	}
	return normalPolicy
}

// Bot implements the engine.Game contract: it returns the move a bot seat
// should make, which the caller then applies like any other move.
func (s *State) Bot(seat, level int, seed int64) (proto.Move, error) {
	rng := rand.New(rand.NewPCG(uint64(seed), 0x9e3779b97f4a7c15))
	return s.BotMove(seat, level, rng)
}

// BotMove is Bot with an explicit RNG, used by the simulation harness.
func (s *State) BotMove(seat, level int, rng *rand.Rand) (proto.Move, error) {
	if seat < 0 || seat > 3 {
		return proto.Move{}, proto.Errf(proto.CodeBadMove, "seat %d out of range", seat)
	}
	switch s.Phase {
	case PhaseHokm:
		if seat != s.Hakem {
			return proto.Move{}, proto.Errf(proto.CodeNotYourTurn, "only the hakem chooses the trump")
		}
		return proto.Move{Kind: proto.KindHokm, Seat: seat, Suit: BotChoosesHokm(s, seat).String()}, nil
	case PhasePlay:
		if seat != s.Turn {
			return proto.Move{}, proto.Errf(proto.CodeNotYourTurn, "wait for seat %d", s.Turn)
		}
		c, err := PolicyFor(level)(s, seat, rng)
		if err != nil {
			return proto.Move{}, err
		}
		return proto.Move{Kind: proto.KindPlay, Seat: seat, Card: c.String()}, nil
	}
	return proto.Move{}, proto.Errf(proto.CodeWrongPhase, "no move for a bot in phase %s", s.Phase)
}

// BotChoosesHokm picks the suit the hakem holds most of, breaking ties by the
// strength of the holding.
func BotChoosesHokm(s *State, seat int) cards.Suit {
	hand := s.Hands[seat]
	best := cards.SuitNone
	bestCount, bestScore := -1, -1
	for _, su := range []cards.Suit{cards.Clubs, cards.Diamonds, cards.Hearts, cards.Spades} {
		holding := cards.CardsOfSuit(hand, su)
		score := 0
		for _, c := range holding {
			score += int(c.Rank())
		}
		if len(holding) > bestCount || (len(holding) == bestCount && score > bestScore) {
			best, bestCount, bestScore = su, len(holding), score
		}
	}
	if best == cards.SuitNone {
		return cards.Clubs
	}
	return best
}

func easyPolicy(s *State, seat int, rng *rand.Rand) (cards.Card, error) {
	legal := s.legalFor(seat)
	if len(legal) == 0 {
		return 0, proto.Errf(proto.CodeIllegalMove, "no legal card for seat %d", seat)
	}
	return legal[rng.IntN(len(legal))], nil
}

func normalPolicy(s *State, seat int, rng *rand.Rand) (cards.Card, error) {
	_ = rng
	legal := s.legalFor(seat)
	if len(legal) == 0 {
		return 0, proto.Errf(proto.CodeIllegalMove, "no legal card for seat %d", seat)
	}
	if len(legal) == 1 {
		return legal[0], nil
	}
	if len(s.Trick) == 0 {
		return leadChoice(s, seat, legal), nil
	}
	return followChoice(s, seat, legal), nil
}

// leadChoice draws trumps when holding length and the opponents are nearly out,
// otherwise leads the top of the longest side suit.
func leadChoice(s *State, seat int, legal []cards.Card) cards.Card {
	if s.Trump != cards.SuitNone {
		trumps := cards.CardsOfSuit(legal, s.Trump)
		if len(trumps) >= 3 && s.trumpsOutside(seat) <= 2 {
			return cards.Highest(trumps)
		}
	}
	bestSuit := legal[0].Suit()
	bestCount := 0
	for _, su := range []cards.Suit{cards.Clubs, cards.Diamonds, cards.Hearts, cards.Spades} {
		if su == s.Trump {
			continue
		}
		if n := len(cards.CardsOfSuit(legal, su)); n > bestCount {
			bestSuit, bestCount = su, n
		}
	}
	if bestCount == 0 {
		return cards.Highest(legal)
	}
	return cards.Highest(cards.CardsOfSuit(legal, bestSuit))
}

// followChoice ducks when the partner is winning, otherwise wins as cheaply as
// possible, otherwise discards its least useful card.
func followChoice(s *State, seat int, legal []cards.Card) cards.Card {
	inTrick := make([]cards.Card, len(s.Trick))
	for i, p := range s.Trick {
		inTrick[i] = p.Card
	}
	best := cards.WinningIndex(inTrick, s.Trump)
	if s.Trick[best].Seat == (seat+2)%4 {
		return dumpLow(legal, s.Trump)
	}
	var winners []cards.Card
	for _, c := range legal {
		if cards.Beats(c, s.Trick[best].Card, s.Trump) {
			winners = append(winners, c)
		}
	}
	if len(winners) > 0 {
		return cards.Lowest(winners)
	}
	return dumpLow(legal, s.Trump)
}

// hardPolicy samples worlds consistent with everything observed and plays each
// candidate out, keeping the one that gains the most tricks for the team.
func hardPolicy(s *State, seat int, rng *rand.Rand) (cards.Card, error) {
	legal := s.legalFor(seat)
	if len(legal) == 0 {
		return 0, proto.Errf(proto.CodeIllegalMove, "no legal card for seat %d", seat)
	}
	if len(legal) == 1 || SearchSamples <= 0 {
		return normalPolicy(s, seat, rng)
	}
	team := seat % 2
	bestCard := legal[0]
	bestScore := -1e9
	for _, cand := range legal {
		total, used := 0, 0
		for k := 0; k < SearchSamples; k++ {
			sim := s.sampleHidden(seat, rng)
			if sim.Phase != PhasePlay || sim.Turn != seat {
				break
			}
			if _, err := sim.play(seat, cand); err != nil {
				break
			}
			total += sim.playOut(team, rng)
			used++
		}
		if used == 0 {
			continue
		}
		score := float64(total) / float64(used)
		if score > bestScore+1e-9 {
			bestScore, bestCard = score, cand
		} else if score >= bestScore-1e-9 && cand.Rank() < bestCard.Rank() {
			bestCard = cand
		}
	}
	return bestCard, nil
}

// playOut finishes the current round from s, assuming every seat plays the
// heuristic policy, and returns the tricks my team gained.
func (s *State) playOut(team int, rng *rand.Rand) int {
	start := s.Tricks[team]
	for guard := 0; guard < 60 && s.Phase == PhasePlay; guard++ {
		seat := s.Turn
		c, err := normalPolicy(s, seat, rng)
		if err != nil {
			break
		}
		if _, err := s.play(seat, c); err != nil {
			break
		}
	}
	return s.Tricks[team] - start
}

// sampleHidden returns a copy whose other hands are re-dealt at random, subject
// to the voids and counts already observed. The real hidden cards are never
// exposed: on exhaustion a uniform deal is used instead.
func (s *State) sampleHidden(mySeat int, rng *rand.Rand) *State {
	sim := s.clone()

	known := make(map[cards.Card]bool, 52)
	for _, c := range s.Hands[mySeat] {
		known[c] = true
	}
	for _, p := range s.playedCards() {
		known[p.Card] = true
	}
	unknown := make([]cards.Card, 0, 52)
	for _, c := range cards.FullDeck() {
		if !known[c] {
			unknown = append(unknown, c)
		}
	}

	order := [3]int{(mySeat + 1) % 4, (mySeat + 2) % 4, (mySeat + 3) % 4}
	var counts [4]int
	need := 0
	for i := range s.Hands {
		counts[i] = len(s.Hands[i])
	}
	for _, o := range order {
		need += counts[o]
	}
	if need != len(unknown) {
		return sim
	}

	voids := s.voids()
	shuffled := make([]cards.Card, len(unknown))
	for attempt := 0; attempt < 120; attempt++ {
		copy(shuffled, unknown)
		rng.Shuffle(len(shuffled), func(i, j int) { shuffled[i], shuffled[j] = shuffled[j], shuffled[i] })
		if hands, ok := distribute(shuffled, order, counts, voids); ok {
			hands[mySeat] = append([]cards.Card(nil), s.Hands[mySeat]...)
			sim.Hands = hands
			return sim
		}
	}

	hands, _ := distribute(shuffled, order, counts, [4][4]bool{})
	hands[mySeat] = append([]cards.Card(nil), s.Hands[mySeat]...)
	sim.Hands = hands
	return sim
}

func distribute(shuffled []cards.Card, order [3]int, counts [4]int, voids [4][4]bool) ([4][]cards.Card, bool) {
	var hands [4][]cards.Card
	idx := 0
	for _, o := range order {
		h := append([]cards.Card(nil), shuffled[idx:idx+counts[o]]...)
		idx += counts[o]
		for _, c := range h {
			if voids[o][c.Suit()] {
				return hands, false
			}
		}
		hands[o] = h
	}
	return hands, true
}

// voids records, for every seat and suit, whether that seat has been seen
// discarding (so it holds no card of that suit).
func (s *State) voids() (v [4][4]bool) {
	inspect := func(plays []proto.PlayedCard) {
		if len(plays) == 0 {
			return
		}
		led := plays[0].Card.Suit()
		for _, p := range plays {
			if p.Card.Suit() != led {
				v[p.Seat][led] = true
			}
		}
	}
	for _, t := range s.History {
		inspect(t.Plays)
	}
	inspect(s.Trick)
	return v
}

func (s *State) playedCards() []proto.PlayedCard {
	out := make([]proto.PlayedCard, 0, 52)
	for _, t := range s.History {
		out = append(out, t.Plays...)
	}
	return append(out, s.Trick...)
}

// trumpsOutside counts trump cards that seat cannot see: still in other hands.
func (s *State) trumpsOutside(seat int) int {
	if s.Trump == cards.SuitNone {
		return 0
	}
	seen := 0
	for _, p := range s.playedCards() {
		if p.Card.Suit() == s.Trump {
			seen++
		}
	}
	return 13 - len(cards.CardsOfSuit(s.Hands[seat], s.Trump)) - seen
}

func dumpLow(legal []cards.Card, trump cards.Suit) cards.Card {
	side := make([]cards.Card, 0, len(legal))
	for _, c := range legal {
		if c.Suit() != trump {
			side = append(side, c)
		}
	}
	if len(side) > 0 {
		return cards.Lowest(side)
	}
	return cards.Lowest(legal)
}
