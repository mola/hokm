# Hokm rules as implemented

`engine/hokm` is the only source of truth. This document exists so the rules can
be reviewed by a player, not just a programmer.

## Match shape

Four players, two teams, partners sit opposite: seats 0 and 2 against 1 and 3.
Teams are fixed for the whole match; the *hakem* (the player who names trump)
rotates. A match is a series of rounds, and the first team to
`MatchTargetPoints` round points wins.

## Choosing the first hakem

One card is dealt to each seat in turn, starting at seat 0, and the seat that
receives the first ace (تک) takes the role — the way a real table settles it.
The lot is derived from the round seed, so the deck commitment published before
play covers it and revealing the seed lets anyone check the choice. Set
`hakemSelection` to `"seed"` to derive the seat from the seed hash instead.

Every later hakem follows from the round result: the winner of a round keeps the
role when it was theirs, otherwise the role moves one seat counter-clockwise.

## A round

1. **Opening deal.** The hakem takes `FirstDealHakem` (5) cards, each other seat
   takes `FirstDealOther` (4). 17 cards are out, 35 remain undealt.
2. **Trump.** Only the hakem may act, and only by naming a suit, using the five
   cards already in hand. If the hakem does nothing for `TurnSeconds` the server
   plays the longest suit for them.
3. **Completion.** The remaining 35 cards are dealt one at a time starting at
   the hakem, skipping full hands: the hakem ends with 13, every seat with 13.
4. **Play.** Thirteen tricks. The hakem leads the first; the winner of a trick
   leads the next.
5. **Score.** The first team to 7 tricks takes the round; the remaining
   tricks are not played.
   - winner gains 1 point;
   - a shut-out (opponent took 0 tricks, کوت) adds `KotBonusPoints` (2);
   - if the winning team is the hakem's team, the hakem keeps the role;
     otherwise the role moves one seat counter-clockwise, which lands it on the
     team that just won.

## Legality

- A player must follow the led suit when able.
- With none of the led suit, a player **may play any card**, trump included.
  This is `allowAnyWhenVoid`, on by default: it is the rule most tables play.
  Strict Hokm, where a void player must play a trump if they hold one, is the
  same switch turned off; `requireTrumpEvenIfPartnerWins` then decides whether a
  winning partner still lets them discard.
  Setting `AllowAnyWhenVoid` switches to the looser regional rule.
- A trick is won by the highest trump if any trump was played, otherwise by the
  highest card of the led suit.

## Configuration

| Field | Default | Meaning |
|---|---|---|
| `matchTargetPoints` | 7 | round points needed to win the match |
| `kotBonusPoints` | 2 | extra points for a 7-0 round |
| `allowAnyWhenVoid` | false | true = discarding anything is allowed when void |
| `turnSeconds` | 25 | server-enforced clock, echoed to clients |
| `firstDealHakem` | 5 | first-deal cards for the hakem |
| `firstDealOther` | 4 | first-deal cards for everyone else |

All of these are per-table, so a private room can run a house variant without a
code change.

## Fairness

The match seed is 32 random bytes. Each round derives its own deck seed from
`sha256(matchSeed ‖ "hokm-round-v1" ‖ roundNumber)`, and the server publishes
`sha256(roundSeed)` before the first card is played. When the round is scored the
round seed is revealed, so anyone can rebuild the deal and check the commitment.
The master seed is never revealed, which keeps later rounds unpredictable.

## What is guaranteed by code

- Exactly 52 distinct cards across hands, the undealt pile, the current trick and
  the trick history, in every state. `Load` rejects any state that breaks this,
  so a corrupted or tampered document never reaches a table.
- Every mutation goes through `Apply`, which validates phase, turn, possession
  and suit obligation. Illegal moves return a stable code, never a silent no-op.
- `View(seat)` contains only that seat's cards. The full state never crosses the
  network; it stays in the server process.
- Bots receive the same restricted information: the hard bot samples hidden
  hands consistent with observed voids, so it cannot cheat by construction.

## Tests

`go test ./engine/...` covers: deal sizes, trump selection rights, follow-suit,
the void rule in both settings, trick winner with and without trumps, scoring,
shut-outs, hakem rotation, match end, twelve full bot matches with invariants
checked after *every* move, determinism from a seed, tamper rejection, view
redaction, and a strength check that the hard bot beats the easy bot.
