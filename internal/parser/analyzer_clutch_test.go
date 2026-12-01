package parser

import (
	"slices"
	"testing"

	"cs2-parser/internal/models"
)

// roster builds a round roster: ct and t are the SteamIDs on each side.
func roster(ct, t []uint64) []models.RoundPlayer {
	var players []models.RoundPlayer
	for _, id := range ct {
		players = append(players, models.RoundPlayer{SteamID: id, Team: "CT"})
	}
	for _, id := range t {
		players = append(players, models.RoundPlayer{SteamID: id, Team: "T"})
	}
	return players
}

func TestFindClutches(t *testing.T) {
	ct := []uint64{1, 2, 3, 4, 5}
	tt := []uint64{10, 11, 12, 13, 14}

	tests := []struct {
		name string
		r    *models.Round
		want []clutch
	}{
		{
			name: "1v5 won",
			r: &models.Round{
				Winner:  "CT",
				Players: roster(ct, tt),
				Kills: []models.Kill{
					kill(10, 13, "T", 2, "CT"),
					kill(11, 13, "T", 3, "CT"),
					kill(12, 14, "T", 4, "CT"),
					kill(13, 11, "T", 5, "CT"), // 1 alone vs all five
				},
			},
			want: []clutch{{player: 1, team: "CT", vs: 5, won: true}},
		},
		{
			name: "X is taken when the clutch starts, later kills don't change it",
			r: &models.Round{
				Winner:  "CT",
				Players: roster(ct, tt),
				Kills: []models.Kill{
					kill(10, 1, "CT", 13, "T"),
					kill(11, 1, "CT", 14, "T"),
					kill(12, 12, "T", 2, "CT"),
					kill(13, 11, "T", 3, "CT"),
					kill(14, 11, "T", 4, "CT"),
					kill(15, 11, "T", 5, "CT"), // 1 alone vs 10, 11, 12 → 1v3
					kill(20, 1, "CT", 10, "T"),
					kill(25, 1, "CT", 11, "T"), // 12 is now alone too: 1v1
					kill(30, 1, "CT", 12, "T"),
				},
			},
			want: []clutch{
				{player: 1, team: "CT", vs: 3, won: true},
				{player: 12, team: "T", vs: 1, won: false},
			},
		},
		{
			name: "1v1 gives a clutch to both sides",
			r: &models.Round{
				Winner:  "T",
				Players: roster([]uint64{1, 2}, []uint64{10, 11}),
				Kills: []models.Kill{
					kill(10, 10, "T", 2, "CT"), // CT: 1 alone vs 10, 11 → 1v2
					kill(11, 1, "CT", 11, "T"), // T: 10 alone vs 1 → 1v1
					kill(12, 10, "T", 1, "CT"),
				},
			},
			want: []clutch{
				{player: 1, team: "CT", vs: 2, won: false},
				{player: 10, team: "T", vs: 1, won: true},
			},
		},
		{
			name: "won after the clutcher died (bomb exploded)",
			r: &models.Round{
				Winner:  "T",
				Players: roster([]uint64{1, 2}, []uint64{10, 11}),
				Kills: []models.Kill{
					kill(10, 1, "CT", 11, "T"), // T: 10 alone vs 1, 2 → 1v2
					kill(20, 1, "CT", 10, "T"), // dies, but the bomb goes off
				},
			},
			want: []clutch{{player: 10, team: "T", vs: 2, won: true}},
		},
		{
			name: "team already alone at round start",
			r: &models.Round{
				Winner:  "CT",
				Players: roster([]uint64{1}, []uint64{10, 11, 12}),
			},
			want: []clutch{{player: 1, team: "CT", vs: 3, won: true}},
		},
		{
			name: "casual: more than 5 enemies is kept as is (the analyzer caps it)",
			r: &models.Round{
				Winner:  "T",
				Players: roster([]uint64{1}, []uint64{10, 11, 12, 13, 14, 15, 16}),
			},
			want: []clutch{{player: 1, team: "CT", vs: 7, won: false}},
		},
		{
			name: "victim outside the roster doesn't break the replay",
			r: &models.Round{
				Winner:  "CT",
				Players: roster([]uint64{1, 2}, []uint64{10, 11}),
				Kills:   []models.Kill{kill(10, 1, "CT", 99, "T")},
			},
		},
		{
			name: "no clutch when nobody dies",
			r: &models.Round{
				Winner:  "T",
				Players: roster(ct, tt),
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := findClutches(tt.r)
			if !slices.Equal(got, tt.want) {
				t.Errorf("findClutches = %+v, want %+v", got, tt.want)
			}
		})
	}
}

func TestClutchFinalize(t *testing.T) {
	ms := &models.MatchStats{
		Players: map[uint64]*models.PlayerStats{1: {SteamID: 1}, 10: {SteamID: 10}},
		Rounds: []*models.Round{
			// 1 left alone in a 1v2 (lost), then 10 alone in a 1v1 (won)
			{
				Winner:  "T",
				Players: roster([]uint64{1, 2}, []uint64{10, 11}),
				Kills: []models.Kill{
					kill(10, 10, "T", 2, "CT"),
					kill(11, 1, "CT", 11, "T"),
					kill(12, 10, "T", 1, "CT"),
				},
			},
			// Casual 1v7 won by 1: counted as a 1v5
			{Winner: "CT", Players: roster([]uint64{1}, []uint64{10, 11, 12, 13, 14, 15, 16})},
		},
	}

	ca := newClutchAnalyzer()
	ca.Finalize(ms)
	// Called twice on purpose: the counters are rebuilt, not doubled
	ca.Finalize(ms)

	p1, p10 := ms.Players[1], ms.Players[10]
	if want := [5]int{0, 1, 0, 0, 1}; p1.Clutches != want {
		t.Errorf("player 1 clutches = %v, want %v", p1.Clutches, want)
	}
	if want := [5]int{0, 0, 0, 0, 1}; p1.ClutchesWon != want {
		t.Errorf("player 1 clutches won = %v, want %v", p1.ClutchesWon, want)
	}
	if want := [5]int{1, 0, 0, 0, 0}; p10.Clutches != want || p10.ClutchesWon != want {
		t.Errorf("player 10 clutches/won = %v/%v, want %v/%v", p10.Clutches, p10.ClutchesWon, want, want)
	}
}
