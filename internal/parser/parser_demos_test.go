package parser

import (
	"context"
	"os"
	"path/filepath"
	"testing"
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
		})
	}
}
