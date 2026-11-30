package parser

import (
	"testing"

	"cs2-parser/internal/models"
)

func TestKastFinalize(t *testing.T) {
	ms := &models.MatchStats{
		Players: map[uint64]*models.PlayerStats{
			1: {SteamID: 1, RoundsPlayed: 4},
			2: {SteamID: 2, RoundsPlayed: 4},
			3: {SteamID: 3, RoundsPlayed: 1}, // joined for the last round only
		},
		Rounds: []*models.Round{
			// 1 kills 2 (K), 2 dies untraded
			{
				Players: []models.RoundPlayer{{SteamID: 1, Team: "CT"}, {SteamID: 2, Team: "T"}},
				Kills:   []models.Kill{kill(10, 1, "CT", 2, "T")},
			},
			// Both survive (S)
			{Players: []models.RoundPlayer{{SteamID: 1, Team: "CT", Survived: true}, {SteamID: 2, Team: "T", Survived: true}}},
			// 2 kills 1 (K); 3 isn't in the roster yet, so his kill here must not count.
			// It comes 10s later on purpose: within 5s it would trade 1's death.
			{
				Players: []models.RoundPlayer{{SteamID: 1, Team: "CT"}, {SteamID: 2, Team: "T"}},
				Kills:   []models.Kill{kill(10, 2, "T", 1, "CT"), kill(20, 3, "CT", 2, "T")},
			},
			// Nobody does anything, 3 survives
			{
				Players: []models.RoundPlayer{{SteamID: 1, Team: "CT"}, {SteamID: 2, Team: "T"}, {SteamID: 3, Team: "CT", Survived: true}},
				Kills:   []models.Kill{{Time: 5, Victim: 1, VictimTeam: "CT"}, {Time: 6, Victim: 2, VictimTeam: "T"}},
			},
		},
	}

	ka := newKastAnalyzer()
	ka.Finalize(ms)
	// Called twice on purpose: the counters are rebuilt, not doubled
	ka.Finalize(ms)

	want := map[uint64][2]int{ // KAST rounds, KAST %
		1: {2, 50},  // rounds 1 and 2
		2: {2, 50},  // rounds 2 and 3
		3: {1, 100}, // round 4 only; the kill in round 3 is outside his rounds played
	}
	for id, w := range want {
		p := ms.Players[id]
		if got := [2]int{p.KASTRounds, p.KAST}; got != w {
			t.Errorf("player %d KAST rounds/%% = %v, want %v", id, got, w)
		}
	}
}
