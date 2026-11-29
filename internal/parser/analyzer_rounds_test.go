package parser

import (
	"testing"

	"cs2-parser/internal/models"
)

// setPresent fills the analyzer's snapshot as if the freeze time had just ended
// with the given players on CT/T.
func setPresent(a *roundsAnalyzer, ids ...uint64) {
	clear(a.present)
	for _, id := range ids {
		a.m.player(id, "")
		a.present[id] = struct{}{}
	}
}

func TestRoundsAnalyzerCountsRoundsPlayed(t *testing.T) {
	const starter, sub, leaver = 1, 2, 3

	m := newMatch()
	a := newRoundsAnalyzer(m)

	// Rounds 1-3: starter and leaver; rounds 4-5: starter and sub
	for range 3 {
		a.OnRoundStart(&models.Round{})
		setPresent(a, starter, leaver)
		a.OnRoundEnd(&models.Round{})
	}
	for range 2 {
		a.OnRoundStart(&models.Round{})
		setPresent(a, starter, sub)
		a.OnRoundEnd(&models.Round{})
	}

	want := map[uint64]int{starter: 5, sub: 2, leaver: 3}
	for id, n := range want {
		if got := m.data.Players[id].RoundsPlayed; got != n {
			t.Errorf("player %d rounds played = %d, want %d", id, got, n)
		}
	}
}

func TestRoundsAnalyzerRoundStartClearsSnapshot(t *testing.T) {
	m := newMatch()
	a := newRoundsAnalyzer(m)

	setPresent(a, 1)
	a.OnRoundStart(&models.Round{})
	a.OnRoundEnd(&models.Round{})

	// Nobody was snapshotted after the round started, so nobody played it
	if got := m.data.Players[1].RoundsPlayed; got != 0 {
		t.Errorf("rounds played = %d, want 0 (snapshot from before round start)", got)
	}
}

func TestRoundsAnalyzerMatchStartResets(t *testing.T) {
	m := newMatch()
	a := newRoundsAnalyzer(m)

	// Knife round / warmup counted before the match went live
	setPresent(a, 1, 2)
	a.OnRoundEnd(&models.Round{})

	a.OnMatchStart()

	for id, p := range m.data.Players {
		if p.RoundsPlayed != 0 {
			t.Errorf("player %d rounds played = %d after match start, want 0", id, p.RoundsPlayed)
		}
	}
	if len(a.present) != 0 {
		t.Errorf("snapshot has %d players after match start, want 0", len(a.present))
	}
}

func TestRoundsAnalyzerFinalizeADR(t *testing.T) {
	m := newMatch()
	a := newRoundsAnalyzer(m)

	for i := range 24 {
		m.data.Rounds = append(m.data.Rounds, &models.Round{Number: i + 1})
	}
	m.data.Players[1] = &models.PlayerStats{SteamID: 1, TotalDamage: 2000, RoundsPlayed: 24}
	m.data.Players[2] = &models.PlayerStats{SteamID: 2, TotalDamage: 1200, RoundsPlayed: 6} // left early
	m.data.Players[3] = &models.PlayerStats{SteamID: 3, TotalDamage: 0}                     // never played a live round

	a.Finalize(m.data)

	// Like the in-game scoreboard: divided by the match's 24 rounds, not by rounds played
	want := map[uint64]float64{1: 83.3, 2: 50, 3: 0}
	for id, adr := range want {
		if got := m.data.Players[id].ADR; got != adr {
			t.Errorf("player %d ADR = %v, want %v", id, got, adr)
		}
	}
}

func TestRatio(t *testing.T) {
	tests := []struct {
		a, b, decimals int
		want           float64
	}{
		{1000, 10, 1, 100},
		{2000, 24, 1, 83.3},
		{2, 3, 2, 0.67},
		{5, 0, 1, 0},
	}

	for _, tt := range tests {
		if got := ratio(tt.a, tt.b, tt.decimals); got != tt.want {
			t.Errorf("ratio(%d, %d, %d) = %v, want %v", tt.a, tt.b, tt.decimals, got, tt.want)
		}
	}
}
