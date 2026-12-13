package hokm

import (
	"encoding/json"
	"strings"
	"testing"

	"hokm/engine/cards"
	"hokm/engine/proto"
)

func testSeed() string { return strings.Repeat("ab", 32) }

func newTestState() *State {
	return &State{
		Game:       GameID,
		Config:     DefaultConfig(),
		Seed:       testSeed(),
		Round:      1,
		Hakem:      0,
		Trump:      cards.Spades,
		WinnerTeam: -1,
	}
}

// trickState builds a play-phase state for seat 0 with the given hand and trick.
func trickState(trump cards.Suit, hand []string, trick []string, trickSeat []int) *State {
	s := newTestState()
	s.Phase = PhasePlay
	s.Trump = trump
	s.Turn = 0
	s.Leader = 0
	s.Hands[0] = cards.Sorted(parseAll(hand))
	for i, v := range trick {
		seat := i
		if i < len(trickSeat) {
			seat = trickSeat[i]
		}
		s.Trick = append(s.Trick, proto.PlayedCard{Seat: seat, Card: cards.MustParseCard(v)})
	}
	return s
}

func parseAll(vals []string) []cards.Card {
	out := make([]cards.Card, len(vals))
	for i, v := range vals {
		out[i] = cards.MustParseCard(v)
	}
	return out
}

func legalStrings(s *State, seat int) []string {
	return cards.Strings(s.Legal(seat))
}

func containsStr(list []string, want string) bool {
	for _, v := range list {
		if v == want {
			return true
		}
	}
	return false
}

func TestNewGameDealsTheOpeningHands(t *testing.T) {
	s, err := NewGame(nil, testSeed())
	if err != nil {
		t.Fatalf("NewGame: %v", err)
	}
	if s.Phase != PhaseHokm {
		t.Fatalf("phase %s, want hokm", s.Phase)
	}
	for seat := 0; seat < 4; seat++ {
		want := s.Config.FirstDealOther
		if seat == s.Hakem {
			want = s.Config.FirstDealHakem
		}
		if got := len(s.Hands[seat]); got != want {
			t.Fatalf("seat %d has %d cards, want %d", seat, got, want)
		}
	}
	if got, want := len(s.Rest), 52-s.Config.FirstDealHakem-3*s.Config.FirstDealOther; got != want {
		t.Fatalf("undealt pile is %d cards, want %d", got, want)
	}
	if err := s.validateCards(); err != nil {
		t.Fatalf("invariant broken: %v", err)
	}
	if s.Commitment() == "" {
		t.Fatal("deck commitment must be published before play")
	}
	if s.Reveal() != "" {
		t.Fatal("the seed must stay hidden during the round")
	}
}

func TestChoosingTrumpCompletesEveryHand(t *testing.T) {
	s, err := NewGame(nil, testSeed())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Apply(proto.Move{Kind: proto.KindHokm, Seat: s.Hakem, Suit: "H"}); err != nil {
		t.Fatalf("choose trump: %v", err)
	}
	if s.Phase != PhasePlay {
		t.Fatalf("phase %s, want play", s.Phase)
	}
	if len(s.Rest) != 0 {
		t.Fatalf("undealt pile still holds %d cards", len(s.Rest))
	}
	for seat := 0; seat < 4; seat++ {
		if got := len(s.Hands[seat]); got != 13 {
			t.Fatalf("seat %d has %d cards, want 13", seat, got)
		}
	}
	if s.Trump != cards.Hearts {
		t.Fatalf("trump is %s, want H", s.Trump)
	}
	if s.Turn != s.Hakem {
		t.Fatalf("turn is seat %d, want hakem %d", s.Turn, s.Hakem)
	}
}

func TestTrumpIsChosenOnlyByTheHakem(t *testing.T) {
	s, err := NewGame(nil, testSeed())
	if err != nil {
		t.Fatal(err)
	}
	other := (s.Hakem + 1) % 4
	_, err = s.Apply(proto.Move{Kind: proto.KindHokm, Seat: other, Suit: "S"})
	if code := proto.Code(err); code != proto.CodeNotYourTurn {
		t.Fatalf("code %q, want %q", code, proto.CodeNotYourTurn)
	}
}

func TestFollowSuitIsMandatory(t *testing.T) {
	s := trickState(cards.Spades, []string{"C2", "C9", "H5"}, []string{"C7"}, nil)
	got := legalStrings(s, 0)
	if len(got) != 2 || !containsStr(got, "C2") || !containsStr(got, "C9") {
		t.Fatalf("legal cards %v, want the two clubs", got)
	}
}

// The table rule: none of the led suit means any card is allowed.
func TestVoidInLedSuitAllowsAnyCard(t *testing.T) {
	s := trickState(cards.Spades, []string{"S5", "D3"}, []string{"C7"}, nil)
	if got := legalStrings(s, 0); len(got) != 2 {
		t.Fatalf("legal cards %v, want both", got)
	}

	// Strict Hokm is opt-in: a trump is then forced.
	strict := trickState(cards.Spades, []string{"S5", "D3"}, []string{"C7"}, nil)
	strict.Config.AllowAnyWhenVoid = false
	if got := legalStrings(strict, 0); len(got) != 1 || got[0] != "S5" {
		t.Fatalf("strict legal cards %v, want only S5", got)
	}
}

func TestVoidWithoutTrumpAllowsAnything(t *testing.T) {
	s := trickState(cards.Spades, []string{"H5", "D3"}, []string{"C7"}, nil)
	if got := legalStrings(s, 0); len(got) != 2 {
		t.Fatalf("legal cards %v, want both", got)
	}
}

func TestIllegalAndOutOfTurnMovesAreRejected(t *testing.T) {
	s := trickState(cards.Spades, []string{"C2", "H5"}, []string{"C7"}, nil)

	if _, err := s.Apply(proto.Move{Kind: proto.KindPlay, Seat: 1, Card: "C2"}); proto.Code(err) != proto.CodeNotYourTurn {
		t.Fatalf("out of turn: code %q", proto.Code(err))
	}
	if _, err := s.Apply(proto.Move{Kind: proto.KindPlay, Seat: 0, Card: "S2"}); proto.Code(err) != proto.CodeNotInHand {
		t.Fatalf("card not held: code %q", proto.Code(err))
	}
	if _, err := s.Apply(proto.Move{Kind: proto.KindPlay, Seat: 0, Card: "H5"}); proto.Code(err) != proto.CodeIllegalMove {
		t.Fatalf("must follow suit: code %q", proto.Code(err))
	}
	if _, err := s.Apply(proto.Move{Kind: proto.KindPlay, Seat: 0, Card: "ZZ"}); proto.Code(err) != proto.CodeBadCard {
		t.Fatalf("garbage card: code %q", proto.Code(err))
	}
}

func TestHakemKeepsTheRoleOnAWinningRound(t *testing.T) {
	s := newTestState()
	s.Tricks = [2]int{7, 4}
	s.finishRound(0)

	if s.Scores[0] != 1 || s.Scores[1] != 0 {
		t.Fatalf("scores %v, want [1 0]", s.Scores)
	}
	if s.NextHakem != 0 {
		t.Fatalf("next hakem %d, want 0 (the role stays)", s.NextHakem)
	}
	if s.Phase != PhaseRoundEnd {
		t.Fatalf("phase %s, want round_end", s.Phase)
	}
	if s.Reveal() == "" {
		t.Fatal("the round seed must be revealed once the round is scored")
	}
}

func TestLosingHakemHandsTheRoleToTheWinningTeam(t *testing.T) {
	s := newTestState()
	s.Tricks = [2]int{4, 7}
	s.finishRound(1)

	if s.Scores[1] != 1 {
		t.Fatalf("scores %v, want team 1 to score", s.Scores)
	}
	if s.NextHakem != 1 {
		t.Fatalf("next hakem %d, want 1", s.NextHakem)
	}
	if s.NextHakem%2 != 1 {
		t.Fatal("the new hakem must belong to the team that just won")
	}
}

func TestKotScoresTheBonus(t *testing.T) {
	s := newTestState()
	s.Tricks = [2]int{7, 0}
	s.finishRound(0)

	if s.Scores[0] != 1+s.Config.KotBonusPoints {
		t.Fatalf("score %d, want %d", s.Scores[0], 1+s.Config.KotBonusPoints)
	}
	if len(s.Rounds) != 1 || !s.Rounds[0].Kot {
		t.Fatalf("round log %+v, want a kot", s.Rounds)
	}
}

func TestReachingTheTargetEndsTheMatch(t *testing.T) {
	s := newTestState()
	s.Scores = [2]int{6, 0}
	s.Tricks = [2]int{7, 3}
	s.finishRound(0)

	if !s.Over || s.Phase != PhaseMatchEnd {
		t.Fatalf("over=%v phase=%s, want a finished match", s.Over, s.Phase)
	}
	if s.WinnerTeam != 0 {
		t.Fatalf("winner %d, want 0", s.WinnerTeam)
	}
	if s.SeatToAct() != -1 {
		t.Fatalf("no seat may act after the match, got %d", s.SeatToAct())
	}
	if _, err := s.Apply(proto.Move{Kind: proto.KindPlay, Seat: 0, Card: "C2"}); proto.Code(err) != proto.CodeMatchOver {
		t.Fatalf("code %q, want match_over", proto.Code(err))
	}
}

func TestNextRoundAdvancesTheHakemAndKeepsScore(t *testing.T) {
	s := newTestState()
	s.Tricks = [2]int{3, 7}
	s.finishRound(1)
	if _, err := s.Apply(proto.Move{Kind: proto.KindNext}); err != nil {
		t.Fatalf("next round: %v", err)
	}
	if s.Round != 2 || s.Hakem != 1 {
		t.Fatalf("round %d hakem %d, want round 2 hakem 1", s.Round, s.Hakem)
	}
	if s.Scores != [2]int{0, 1} {
		t.Fatalf("scores %v must survive the round change", s.Scores)
	}
	if s.Phase != PhaseHokm {
		t.Fatalf("phase %s, want hokm", s.Phase)
	}
	if err := s.validateCards(); err != nil {
		t.Fatalf("invariant broken after the new deal: %v", err)
	}
}

func TestMatchTerminatesAndKeepsEveryInvariant(t *testing.T) {
	raw, err := json.Marshal(DefaultConfig())
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 12; i++ {
		s, err := NewGame(raw, proto.RandomSeed())
		if err != nil {
			t.Fatalf("match %d: %v", i, err)
		}
		for moves := 0; moves < 5000 && !s.Over; moves++ {
			switch s.Phase {
			case PhaseHokm:
				mustApply(t, s, proto.Move{
					Kind: proto.KindHokm,
					Seat: s.Hakem,
					Suit: BotChoosesHokm(s, s.Hakem).String(),
				})
			case PhasePlay:
				m, err := s.Bot(s.Turn, LevelNormal, int64(moves))
				if err != nil {
					t.Fatalf("match %d move %d bot: %v", i, moves, err)
				}
				mustApply(t, s, m)
			case PhaseRoundEnd:
				mustApply(t, s, proto.Move{Kind: proto.KindNext})
			default:
				t.Fatalf("unexpected phase %s", s.Phase)
			}
			if err := s.validateCards(); err != nil {
				t.Fatalf("match %d move %d: %v", i, moves, err)
			}
			for seat := range s.Hands {
				if len(s.Hands[seat]) > 13 {
					t.Fatalf("seat %d holds %d cards", seat, len(s.Hands[seat]))
				}
			}
			if len(s.Trick) > 4 {
				t.Fatalf("trick holds %d cards", len(s.Trick))
			}
		}
		if !s.Over {
			t.Fatalf("match %d did not finish", i)
		}
		if s.Scores[s.WinnerTeam] < s.Config.MatchTargetPoints {
			t.Fatalf("winner scored %d, target %d", s.Scores[s.WinnerTeam], s.Config.MatchTargetPoints)
		}
	}
}

func mustApply(t *testing.T, s *State, m proto.Move) []proto.Event {
	t.Helper()
	events, err := s.Apply(m)
	if err != nil {
		t.Fatalf("apply %+v: %v", m, err)
	}
	return events
}

func TestSimulationIsDeterministic(t *testing.T) {
	cfg := DefaultConfig()
	seed := proto.RandomSeed()

	first, err := Simulate(cfg, seed, [4]Policy{})
	if err != nil {
		t.Fatalf("simulate: %v", err)
	}
	second, err := Simulate(cfg, seed, [4]Policy{})
	if err != nil {
		t.Fatalf("simulate: %v", err)
	}
	if first != second {
		t.Fatalf("same seed produced %+v and %+v", first, second)
	}
	if second.WinnerTeam < 0 || second.WinnerTeam > 1 {
		t.Fatalf("winner team %d", second.WinnerTeam)
	}
	if second.Scores[second.WinnerTeam] < cfg.MatchTargetPoints {
		t.Fatalf("winner scored %d, target %d", second.Scores[second.WinnerTeam], cfg.MatchTargetPoints)
	}
}

func TestHardBotBeatsEasyBot(t *testing.T) {
	saved := SearchSamples
	SearchSamples = 6
	defer func() { SearchSamples = saved }()

	const matches = 40
	wins := 0
	for i := 0; i < matches; i++ {
		policies := [4]Policy{
			PolicyFor(LevelHard), PolicyFor(LevelEasy), PolicyFor(LevelHard), PolicyFor(LevelEasy),
		}
		out, err := Simulate(DefaultConfig(), proto.RandomSeed(), policies)
		if err != nil {
			t.Fatalf("match %d: %v", i, err)
		}
		if out.WinnerTeam == 0 {
			wins++
		}
	}
	if wins <= matches/2 {
		t.Fatalf("hard bot won %d of %d matches; the search is not paying off", wins, matches)
	}
	t.Logf("hard bot won %d of %d matches", wins, matches)
}

func TestLoadRejectsTamperedState(t *testing.T) {
	s, err := NewGame(nil, testSeed())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Apply(proto.Move{Kind: proto.KindHokm, Seat: s.Hakem, Suit: "C"}); err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal(s)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Load(raw); err != nil {
		t.Fatalf("clean state failed to load: %v", err)
	}

	bad := *s
	bad.Hands = s.Hands
	bad.Hands[1] = append([]cards.Card(nil), s.Hands[1]...)
	bad.Hands[1][0] = s.Hands[0][0]
	raw, err = json.Marshal(&bad)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Load(raw); err == nil {
		t.Fatal("a state with a duplicated card must be rejected")
	}
	if _, err := Load(json.RawMessage(`{"game":"hokm"}`)); err == nil {
		t.Fatal("a state with 0 cards must be rejected")
	}
}

func TestViewNeverLeaksOtherHands(t *testing.T) {
	s, err := NewGame(nil, testSeed())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Apply(proto.Move{Kind: proto.KindHokm, Seat: s.Hakem, Suit: "C"}); err != nil {
		t.Fatal(err)
	}
	for seat := 0; seat < 4; seat++ {
		v := s.TableView(seat)
		if len(v.Hand) != 13 {
			t.Fatalf("seat %d sees %d cards", seat, len(v.Hand))
		}
		encoded, err := json.Marshal(v)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(encoded), `"hands"`) || strings.Contains(string(encoded), `"seed":"`) {
			t.Fatalf("view for seat %d leaks private data: %s", seat, encoded)
		}
		for _, c := range v.Hand {
			if !containsStr(cards.Strings(s.Hands[seat]), c) {
				t.Fatalf("seat %d sees a card it does not hold", seat)
			}
		}
	}
}
