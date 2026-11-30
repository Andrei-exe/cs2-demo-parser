package parser

import (
	"maps"
	"slices"
	"testing"

	"cs2-parser/internal/models"
)

func TestIsEnemyKill(t *testing.T) {
	tests := []struct {
		name string
		k    models.Kill
		want bool
	}{
		{"enemy", models.Kill{Killer: 1, KillerTeam: "T", Victim: 2, VictimTeam: "CT"}, true},
		{"teamkill", models.Kill{Killer: 1, KillerTeam: "T", Victim: 2, VictimTeam: "T"}, false},
		{"suicide", models.Kill{Killer: 1, KillerTeam: "T", Victim: 1, VictimTeam: "T"}, false},
		{"world", models.Kill{Victim: 2, VictimTeam: "CT"}, false},
		{"killer without a side", models.Kill{Killer: 1, Victim: 2, VictimTeam: "CT"}, false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := isEnemyKill(tt.k); got != tt.want {
				t.Errorf("isEnemyKill(%+v) = %v, want %v", tt.k, got, tt.want)
			}
		})
	}
}

func TestEnemyKillsPerPlayer(t *testing.T) {
	r := &models.Round{Kills: []models.Kill{
		{Killer: 1, KillerTeam: "T", Victim: 10, VictimTeam: "CT"},
		{Killer: 1, KillerTeam: "T", Victim: 11, VictimTeam: "CT"},
		{Killer: 1, KillerTeam: "T", Victim: 2, VictimTeam: "T"}, // teamkill: not counted
		{Killer: 10, KillerTeam: "CT", Victim: 1, VictimTeam: "T"},
		{Victim: 12, VictimTeam: "CT"},                           // world: no killer
		{Killer: 3, KillerTeam: "T", Victim: 3, VictimTeam: "T"}, // suicide: not counted
	}}

	got := enemyKillsPerPlayer(r)
	want := map[uint64]int{1: 2, 10: 1}
	if !maps.Equal(got, want) {
		t.Errorf("enemyKillsPerPlayer = %v, want %v", got, want)
	}

	if got := enemyKillsPerPlayer(&models.Round{}); len(got) != 0 {
		t.Errorf("round without kills = %v, want empty", got)
	}
}

// kill is a shorthand for an enemy (or team) kill at a given time.
func kill(at float64, killer uint64, killerTeam string, victim uint64, victimTeam string) models.Kill {
	return models.Kill{Time: at, Killer: killer, KillerTeam: killerTeam, Victim: victim, VictimTeam: victimTeam}
}

func TestFindTrades(t *testing.T) {
	// CT: 1, 2, 3   T: 10, 11
	tests := []struct {
		name             string
		kills            []models.Kill
		wantTradeKills   []int
		wantTradedDeaths []int
	}{
		{
			name: "trade then a late revenge",
			kills: []models.Kill{
				kill(14.31, 10, "T", 1, "CT"),
				kill(15.90, 2, "CT", 10, "T"), // avenges 1 after 1.59s
				kill(30.00, 11, "T", 2, "CT"),
				kill(41.20, 3, "CT", 11, "T"), // 11.2s later: too late
			},
			wantTradeKills:   []int{1},
			wantTradedDeaths: []int{0},
		},
		{
			name: "exactly on the window edge counts",
			kills: []models.Kill{
				kill(10, 10, "T", 1, "CT"),
				kill(15, 2, "CT", 10, "T"),
			},
			wantTradeKills:   []int{1},
			wantTradedDeaths: []int{0},
		},
		{
			name: "just past the window does not",
			kills: []models.Kill{
				kill(10, 10, "T", 1, "CT"),
				kill(15.01, 2, "CT", 10, "T"),
			},
		},
		{
			name: "same tick counts",
			kills: []models.Kill{
				kill(10, 10, "T", 1, "CT"),
				kill(10, 2, "CT", 10, "T"),
			},
			wantTradeKills:   []int{1},
			wantTradedDeaths: []int{0},
		},
		{
			name: "one kill avenges two deaths",
			kills: []models.Kill{
				kill(10, 10, "T", 1, "CT"),
				kill(11, 10, "T", 2, "CT"),
				kill(13, 3, "CT", 10, "T"),
			},
			wantTradeKills:   []int{2},
			wantTradedDeaths: []int{0, 1},
		},
		{
			name: "killing a different enemy is not a trade",
			kills: []models.Kill{
				kill(10, 10, "T", 1, "CT"),
				kill(11, 2, "CT", 11, "T"),
			},
		},
		{
			name: "a teamkilled player cannot be traded",
			kills: []models.Kill{
				kill(10, 10, "T", 11, "T"), // 10 teamkills 11
				kill(11, 1, "CT", 10, "T"),
			},
		},
		{
			name: "a teammate killing the killer is not a trade",
			kills: []models.Kill{
				kill(10, 10, "T", 1, "CT"),
				kill(11, 11, "T", 10, "T"), // teamkill on the killer
			},
		},
		{
			name: "world death has no killer to trade",
			kills: []models.Kill{
				{Time: 10, Victim: 1, VictimTeam: "CT"},
				kill(11, 2, "CT", 10, "T"),
			},
		},
		{
			name: "trade chain: each revenge is its own trade",
			kills: []models.Kill{
				kill(10, 10, "T", 1, "CT"),
				kill(11, 2, "CT", 10, "T"), // avenges 1
				kill(12, 11, "T", 2, "CT"), // avenges 10
			},
			wantTradeKills:   []int{1, 2},
			wantTradedDeaths: []int{0, 1},
		},
		{name: "no kills"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tradeKills, tradedDeaths := findTrades(tt.kills)
			if !slices.Equal(tradeKills, tt.wantTradeKills) {
				t.Errorf("trade kills = %v, want %v", tradeKills, tt.wantTradeKills)
			}
			if !slices.Equal(tradedDeaths, tt.wantTradedDeaths) {
				t.Errorf("traded deaths = %v, want %v", tradedDeaths, tt.wantTradedDeaths)
			}
		})
	}
}
