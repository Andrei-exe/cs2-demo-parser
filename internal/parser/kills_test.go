package parser

import (
	"maps"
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
