package parser

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"cs2-parser/internal/models"
	"cs2-parser/internal/rating"
)

// TestParseDemoInvariants parses real demos and checks properties that must
// hold for any match, whatever the stats are. It needs real demos, so it's
// skipped unless CS2_BENCH_DEMOS points at a folder:
//
//	CS2_BENCH_DEMOS=../../demos go test ./internal/parser -run Invariants -v
func TestParseDemoInvariants(t *testing.T) {
	dir := os.Getenv("CS2_BENCH_DEMOS")
	if dir == "" {
		t.Skip("set CS2_BENCH_DEMOS to a folder with .dem files")
	}

	demos, err := filepath.Glob(filepath.Join(dir, "*.dem"))
	if err != nil {
		t.Fatal(err)
	}
	if len(demos) == 0 {
		t.Fatalf("no .dem files in %s", dir)
	}

	for _, path := range demos {
		t.Run(filepath.Base(path), func(t *testing.T) {
			t.Parallel()

			m, err := ParseDemo(context.Background(), path, nil)
			if err != nil {
				t.Fatalf("parse: %v", err)
			}

			n := len(m.Rounds)
			if n == 0 {
				t.Fatal("no rounds parsed")
			}

			// Every committed round has a winner, so the final score adds up to the round count
			if got := m.CT.Score + m.T.Score; got != n {
				t.Errorf("score %d + %d = %d, want %d rounds", m.CT.Score, m.T.Score, got, n)
			}
			for i, r := range m.Rounds {
				if r.Number != i+1 {
					t.Errorf("round at index %d has number %d, want %d", i, r.Number, i+1)
				}
			}

			// Nobody plays more rounds than the match had, and at least one
			// player played them all (catches an off-by-one on the first round,
			// where MatchStarted arrives after RoundFreezetimeEnd)
			most := 0
			for id, p := range m.Players {
				if p.RoundsPlayed < 0 || p.RoundsPlayed > n {
					t.Errorf("player %d (%s) rounds played = %d, want 0..%d", id, p.Name, p.RoundsPlayed, n)
				}
				most = max(most, p.RoundsPlayed)

				if want := ratio(p.TotalDamage, n, 1); p.ADR != want {
					t.Errorf("player %d (%s) ADR = %v, want %v", id, p.Name, p.ADR, want)
				}
			}
			if most != n {
				t.Errorf("max rounds played = %d, want %d (every round should have someone who played it)", most, n)
			}

			checkRoundEvents(t, m.Rounds)
			checkMultiKills(t, m)
			checkTrades(t, m)
			checkKAST(t, m)
			checkClutches(t, m)
			checkRating(t, m)
		})
	}
}

// checkMultiKills checks that the 1K..5K counters agree with the kill log:
// every enemy kill lands in exactly one bucket, and nobody has more
// multi-kill rounds than rounds played.
func checkMultiKills(t *testing.T, m *models.MatchStats) {
	t.Helper()

	// Enemy kills from the log, capped at 5 per round like the 5K bucket
	logged := make(map[uint64]int)
	for _, r := range m.Rounds {
		for id, n := range enemyKillsPerPlayer(r) {
			logged[id] += min(n, 5)
		}
	}

	for id, p := range m.Players {
		rounds := p.Rounds1K + p.Rounds2K + p.Rounds3K + p.Rounds4K + p.Rounds5K
		if rounds > p.RoundsPlayed {
			t.Errorf("player %d (%s): %d rounds with kills, but only %d rounds played", id, p.Name, rounds, p.RoundsPlayed)
		}

		weighted := p.Rounds1K + 2*p.Rounds2K + 3*p.Rounds3K + 4*p.Rounds4K + 5*p.Rounds5K
		if weighted != logged[id] {
			t.Errorf("player %d (%s): 1k..5k add up to %d kills, log has %d enemy kills", id, p.Name, weighted, logged[id])
		}
	}
}

// checkTrades checks the trade counters against the kill log: a player can't
// trade more than his enemy kills or be traded more than he died, and every
// trade kill avenges at least one death.
func checkTrades(t *testing.T, m *models.MatchStats) {
	t.Helper()

	enemyKills := make(map[uint64]int)
	deaths := make(map[uint64]int)
	for _, r := range m.Rounds {
		for _, k := range r.Kills {
			if isEnemyKill(k) {
				enemyKills[k.Killer]++
			}
			deaths[k.Victim]++
		}
	}

	tradeKills, tradedDeaths := 0, 0
	for id, p := range m.Players {
		if p.TradeKills > enemyKills[id] {
			t.Errorf("player %d (%s): %d trade kills, only %d enemy kills", id, p.Name, p.TradeKills, enemyKills[id])
		}
		if p.TradedDeaths > deaths[id] {
			t.Errorf("player %d (%s): %d traded deaths, only %d deaths", id, p.Name, p.TradedDeaths, deaths[id])
		}
		tradeKills += p.TradeKills
		tradedDeaths += p.TradedDeaths
	}

	if tradeKills > tradedDeaths {
		t.Errorf("%d trade kills but only %d traded deaths", tradeKills, tradedDeaths)
	}
	// Any real match has trades; zero means the analyzer isn't running
	if tradeKills == 0 {
		t.Error("no trade kills in the whole match")
	}
}

// checkKAST checks KAST against what it is made of: never more KAST rounds than
// rounds played, and every round with a kill or a survival is a KAST round.
func checkKAST(t *testing.T, m *models.MatchStats) {
	t.Helper()

	// Lower bound: rounds where the player had a K or an S (A and T only add more)
	atLeast := make(map[uint64]int)
	for _, r := range m.Rounds {
		killed := enemyKillsPerPlayer(r)
		for _, p := range r.Players {
			if p.Survived || killed[p.SteamID] > 0 {
				atLeast[p.SteamID]++
			}
		}
	}

	for id, p := range m.Players {
		if p.KASTRounds > p.RoundsPlayed {
			t.Errorf("player %d (%s): %d KAST rounds, only %d rounds played", id, p.Name, p.KASTRounds, p.RoundsPlayed)
		}
		if p.KASTRounds < atLeast[id] {
			t.Errorf("player %d (%s): %d KAST rounds, but %d rounds with a kill or a survival", id, p.Name, p.KASTRounds, atLeast[id])
		}
		if want := percentage(p.RoundsPlayed, p.KASTRounds); p.KAST != want {
			t.Errorf("player %d (%s): KAST = %d%%, want %d%%", id, p.Name, p.KAST, want)
		}
	}
}

// checkClutches checks that a round has at most two clutches (one per team),
// that nobody wins more clutches than he played, and that the per-player
// counters add up to the clutches found in the rounds.
func checkClutches(t *testing.T, m *models.MatchStats) {
	t.Helper()

	inRounds := 0
	for _, r := range m.Rounds {
		cs := findClutches(r)
		if len(cs) > 2 {
			t.Errorf("round %d: %d clutches, want at most 2", r.Number, len(cs))
		}
		for _, c := range cs {
			if _, ok := m.Players[c.player]; ok {
				inRounds++
			}
		}
	}

	counted := 0
	for id, p := range m.Players {
		for i := range p.Clutches {
			if p.ClutchesWon[i] > p.Clutches[i] {
				t.Errorf("player %d (%s): won %d 1v%d clutches out of %d", id, p.Name, p.ClutchesWon[i], i+1, p.Clutches[i])
			}
			counted += p.Clutches[i]
		}
	}

	if counted != inRounds {
		t.Errorf("players have %d clutches in total, the rounds have %d", counted, inRounds)
	}
	// Any real match has clutches; zero means the analyzer isn't running
	if counted == 0 {
		t.Error("no clutches in the whole match")
	}
}

// checkRating checks that each rating matches rating.Compute on the player's
// final stats. A mismatch means the rating analyzer ran before score or KAST
// finished (wrong order in ParseDemo).
func checkRating(t *testing.T, m *models.MatchStats) {
	t.Helper()

	for id, p := range m.Players {
		want := rating.Compute(rating.Input{
			Kills: p.Kills, Deaths: p.Deaths, Assists: p.Assists,
			KASTRounds: p.KASTRounds, Damage: p.TotalDamage, Rounds: p.RoundsPlayed,
		})
		if p.Rating != want {
			t.Errorf("player %d (%s): rating %v, want %v from his final stats", id, p.Name, p.Rating, want)
		}
		if p.RoundsPlayed > 0 && p.Rating <= 0 {
			t.Errorf("player %d (%s): rating %v for %d rounds played", id, p.Name, p.Rating, p.RoundsPlayed)
		}
	}
}

// checkRoundEvents checks the per-round roster and kill log.
func checkRoundEvents(t *testing.T, rounds []*models.Round) {
	t.Helper()

	kills := 0
	for _, r := range rounds {
		kills += len(r.Kills)

		if r.Players == nil || r.Kills == nil {
			t.Errorf("round %d: players/kills is nil (would be null in JSON)", r.Number)
		}

		// Roster: sorted by SteamID with no duplicates, everyone on a side
		inRound := make(map[uint64]models.RoundPlayer, len(r.Players))
		for i, p := range r.Players {
			if i > 0 && r.Players[i-1].SteamID >= p.SteamID {
				t.Errorf("round %d: players not sorted/unique at index %d", r.Number, i)
			}
			if p.Team != "CT" && p.Team != "T" {
				t.Errorf("round %d: player %d has team %q", r.Number, p.SteamID, p.Team)
			}
			inRound[p.SteamID] = p
		}
		if len(r.Players) == 0 {
			t.Errorf("round %d: no players", r.Number)
		}

		// Kill log: in time order, everyone dies at most once, and the dead didn't survive
		dead := make(map[uint64]bool)
		for i, k := range r.Kills {
			if k.Time < 0 {
				t.Errorf("round %d kill %d: negative time %v", r.Number, i, k.Time)
			}
			if i > 0 && k.Time < r.Kills[i-1].Time {
				t.Errorf("round %d kill %d: time %v before previous kill %v", r.Number, i, k.Time, r.Kills[i-1].Time)
			}
			if k.Victim == 0 {
				t.Errorf("round %d kill %d: no victim", r.Number, i)
				continue
			}
			if dead[k.Victim] {
				t.Errorf("round %d: player %d died twice", r.Number, k.Victim)
			}
			dead[k.Victim] = true

			if p, ok := inRound[k.Victim]; ok {
				if p.Survived {
					t.Errorf("round %d: player %d died but is marked as survived", r.Number, k.Victim)
				}
				if p.Team != k.VictimTeam {
					t.Errorf("round %d: victim %d team %q in kill, %q in roster", r.Number, k.Victim, k.VictimTeam, p.Team)
				}
			}
		}
	}

	// Catches an analyzer that is written but never added to ParseDemo
	if kills == 0 {
		t.Error("no kills recorded in the whole match")
	}
}
