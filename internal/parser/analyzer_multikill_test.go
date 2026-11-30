package parser

import (
	"testing"

	"cs2-parser/internal/models"
)

// enemyKills returns n kills by killer on n different enemies.
func enemyKills(killer uint64, n int) []models.Kill {
	kills := make([]models.Kill, n)
	for i := range kills {
		kills[i] = models.Kill{Killer: killer, KillerTeam: "T", Victim: 100 + uint64(i), VictimTeam: "CT"}
	}
	return kills
}

func TestMultiKillFinalize(t *testing.T) {
	const a, b = 1, 2

	ms := &models.MatchStats{
		Players: map[uint64]*models.PlayerStats{
			a: {SteamID: a},
			b: {SteamID: b},
		},
		Rounds: []*models.Round{
			{Kills: enemyKills(a, 1)},
			{Kills: enemyKills(a, 2)},
			{Kills: enemyKills(a, 3)},
			{Kills: enemyKills(a, 4)},
			{Kills: enemyKills(a, 5)},
			{Kills: enemyKills(a, 7)}, // casual 10v10: still counts as a 5K
			{Kills: append(enemyKills(b, 2), enemyKills(a, 2)...)},
			// Teamkill + suicide: b gets nothing
			{Kills: []models.Kill{
				{Killer: b, KillerTeam: "CT", Victim: 3, VictimTeam: "CT"},
				{Killer: b, KillerTeam: "CT", Victim: b, VictimTeam: "CT"},
			}},
			{Kills: []models.Kill{}},
		},
	}

	mk := newMultiKillAnalyzer()
	mk.Finalize(ms)
	// Called twice on purpose: the counters are rebuilt, not doubled
	mk.Finalize(ms)

	check := func(id uint64, want [5]int) {
		t.Helper()
		p := ms.Players[id]
		got := [5]int{p.Rounds1K, p.Rounds2K, p.Rounds3K, p.Rounds4K, p.Rounds5K}
		if got != want {
			t.Errorf("player %d 1k..5k = %v, want %v", id, got, want)
		}
	}
	check(a, [5]int{1, 2, 1, 1, 2})
	check(b, [5]int{0, 1, 0, 0, 0})
}

func TestMultiKillSkipsUnknownKiller(t *testing.T) {
	ms := &models.MatchStats{
		Players: map[uint64]*models.PlayerStats{},
		Rounds:  []*models.Round{{Kills: enemyKills(42, 3)}},
	}

	// Killer missing from Players (e.g. never snapshotted): no panic, nothing added
	newMultiKillAnalyzer().Finalize(ms)

	if len(ms.Players) != 0 {
		t.Errorf("players = %v, want none created", ms.Players)
	}
}
