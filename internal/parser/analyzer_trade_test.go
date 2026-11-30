package parser

import (
	"testing"

	"cs2-parser/internal/models"
)

func TestTradeFinalize(t *testing.T) {
	ms := &models.MatchStats{
		Players: map[uint64]*models.PlayerStats{
			1:  {SteamID: 1},
			2:  {SteamID: 2},
			3:  {SteamID: 3},
			10: {SteamID: 10},
		},
		Rounds: []*models.Round{
			// 3 avenges both 1 and 2 with one kill
			{Kills: []models.Kill{
				kill(10, 10, "T", 1, "CT"),
				kill(11, 10, "T", 2, "CT"),
				kill(13, 3, "CT", 10, "T"),
			}},
			// 2 avenges 1; 99 (traded, but unknown) is skipped without a panic
			{Kills: []models.Kill{
				kill(10, 10, "T", 1, "CT"),
				kill(12, 2, "CT", 10, "T"),
				kill(20, 10, "T", 99, "CT"),
			}},
			{Kills: []models.Kill{}},
		},
	}

	ta := newTradeAnalyzer()
	ta.Finalize(ms)
	// Called twice on purpose: the counters are rebuilt, not doubled
	ta.Finalize(ms)

	want := map[uint64][2]int{ // trade kills, traded deaths
		1:  {0, 2},
		2:  {1, 1},
		3:  {1, 0},
		10: {0, 0},
	}
	for id, w := range want {
		p := ms.Players[id]
		if got := [2]int{p.TradeKills, p.TradedDeaths}; got != w {
			t.Errorf("player %d trade kills/traded deaths = %v, want %v", id, got, w)
		}
	}
}
