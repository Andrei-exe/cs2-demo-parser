package aggregate

import (
	"testing"

	"cs2-parser/internal/models"
	"cs2-parser/internal/rating"
)

func rounds(n int) []*models.Round {
	r := make([]*models.Round, n)
	for i := range r {
		r[i] = &models.Round{Number: i + 1}
	}
	return r
}

// find returns the totals for one SteamID, so tests don't depend on the sort order.
func find(t *testing.T, totals []*models.PlayerTotals, id uint64) *models.PlayerTotals {
	t.Helper()
	for _, p := range totals {
		if p.SteamID == id {
			return p
		}
	}
	t.Fatalf("player %d not in the totals", id)
	return nil
}

func TestPlayersSumsAcrossMatches(t *testing.T) {
	const alice, bob = 1, 2

	m1 := &models.MatchStats{
		Rounds: rounds(20),
		Players: map[uint64]*models.PlayerStats{
			alice: {Name: "alice_old", Kills: 20, Deaths: 10, Assists: 3, TotalDamage: 2000, Headshots: 10, OpeningKills: 3, OpeningDeaths: 1, RoundsPlayed: 20},
			bob:   {Name: "bob", Kills: 10, Deaths: 15, TotalDamage: 1000, Headshots: 2, RoundsPlayed: 20},
		},
	}
	m2 := &models.MatchStats{
		Rounds: rounds(30),
		Players: map[uint64]*models.PlayerStats{
			alice: {Name: "alice", Kills: 30, Deaths: 10, Assists: 2, TotalDamage: 3000, Headshots: 5, OpeningKills: 1, OpeningDeaths: 3, RoundsPlayed: 30},
		},
	}

	got := Players([]*models.MatchStats{m1, nil, m2})
	if len(got) != 2 {
		t.Fatalf("got %d players, want 2", len(got))
	}

	a := find(t, got, alice)
	if a.Name != "alice" {
		t.Errorf("name = %q, want the one from the last match", a.Name)
	}
	if a.Matches != 2 || a.Rounds != 50 {
		t.Errorf("matches/rounds = %d/%d, want 2/50", a.Matches, a.Rounds)
	}
	if a.Kills != 50 || a.Deaths != 20 || a.Assists != 5 {
		t.Errorf("K/D/A = %d/%d/%d, want 50/20/5", a.Kills, a.Deaths, a.Assists)
	}
	if a.KD != 2.5 {
		t.Errorf("KD = %v, want 2.5", a.KD)
	}
	// 5000 damage over 50 rounds, not the average of the two match ADRs (100 and 100)
	if a.ADR != 100 {
		t.Errorf("ADR = %v, want 100", a.ADR)
	}
	// 15 HS out of 50 kills = 30%; averaging per match would give (50+17)/2 = 33
	if a.HeadshotPercentage != 30 {
		t.Errorf("HS%% = %d, want 30", a.HeadshotPercentage)
	}
	if a.OpeningSuccess != 50 {
		t.Errorf("opening success = %d, want 50", a.OpeningSuccess)
	}

	b := find(t, got, bob)
	if b.Matches != 1 || b.Rounds != 20 || b.ADR != 50 {
		t.Errorf("bob = %+v, want 1 match, 20 rounds, ADR 50", b)
	}
}

func TestPlayersNoDeathsNoRounds(t *testing.T) {
	m := &models.MatchStats{
		Players: map[uint64]*models.PlayerStats{
			7: {Name: "x", Kills: 4, TotalDamage: 400},
		},
	}

	got := Players([]*models.MatchStats{m})
	if len(got) != 1 {
		t.Fatalf("got %d players, want 1", len(got))
	}
	if got[0].KD != 4 {
		t.Errorf("KD with 0 deaths = %v, want 4", got[0].KD)
	}
	// A demo where the match never went live has no rounds: no ADR, not a division by zero
	if got[0].ADR != 0 {
		t.Errorf("ADR with 0 rounds = %v, want 0", got[0].ADR)
	}
}

func TestPlayersSumsMultiKills(t *testing.T) {
	m1 := &models.MatchStats{Players: map[uint64]*models.PlayerStats{
		1: {Rounds1K: 5, Rounds2K: 3, Rounds3K: 1, Rounds5K: 1},
	}}
	m2 := &models.MatchStats{Players: map[uint64]*models.PlayerStats{
		1: {Rounds1K: 4, Rounds2K: 2, Rounds4K: 1},
	}}

	got := Players([]*models.MatchStats{m1, m2})
	if len(got) != 1 {
		t.Fatalf("got %d players, want 1", len(got))
	}

	p := got[0]
	gotK := [5]int{p.Rounds1K, p.Rounds2K, p.Rounds3K, p.Rounds4K, p.Rounds5K}
	if want := [5]int{9, 5, 1, 1, 1}; gotK != want {
		t.Errorf("1k..5k = %v, want %v", gotK, want)
	}
}

func TestPlayersSumsTrades(t *testing.T) {
	m1 := &models.MatchStats{Players: map[uint64]*models.PlayerStats{1: {TradeKills: 3, TradedDeaths: 2}}}
	m2 := &models.MatchStats{Players: map[uint64]*models.PlayerStats{1: {TradeKills: 1, TradedDeaths: 4}}}

	got := Players([]*models.MatchStats{m1, m2})
	if len(got) != 1 {
		t.Fatalf("got %d players, want 1", len(got))
	}
	if p := got[0]; p.TradeKills != 4 || p.TradedDeaths != 6 {
		t.Errorf("trade kills/traded deaths = %d/%d, want 4/6", p.TradeKills, p.TradedDeaths)
	}
}

func TestPlayersKASTFromTotals(t *testing.T) {
	// 18/20 = 90% and 6/30 = 20%: the average of the two would be 55%,
	// the real share over all 50 rounds is 24/50 = 48%
	m1 := &models.MatchStats{Players: map[uint64]*models.PlayerStats{1: {RoundsPlayed: 20, KASTRounds: 18, KAST: 90}}}
	m2 := &models.MatchStats{Players: map[uint64]*models.PlayerStats{1: {RoundsPlayed: 30, KASTRounds: 6, KAST: 20}}}

	got := Players([]*models.MatchStats{m1, m2})
	if len(got) != 1 {
		t.Fatalf("got %d players, want 1", len(got))
	}
	if p := got[0]; p.KASTRounds != 24 || p.KAST != 48 {
		t.Errorf("KAST rounds/%% = %d/%d, want 24/48", p.KASTRounds, p.KAST)
	}
}

func TestPlayersSumsClutches(t *testing.T) {
	m1 := &models.MatchStats{Players: map[uint64]*models.PlayerStats{
		1: {Clutches: [5]int{3, 1, 0, 0, 0}, ClutchesWon: [5]int{2, 0, 0, 0, 0}},
	}}
	m2 := &models.MatchStats{Players: map[uint64]*models.PlayerStats{
		1: {Clutches: [5]int{1, 2, 1, 0, 1}, ClutchesWon: [5]int{1, 1, 0, 0, 1}},
	}}

	got := Players([]*models.MatchStats{m1, m2})
	if len(got) != 1 {
		t.Fatalf("got %d players, want 1", len(got))
	}

	p := got[0]
	if want := [5]int{4, 3, 1, 0, 1}; p.Clutches != want {
		t.Errorf("clutches = %v, want %v", p.Clutches, want)
	}
	if want := [5]int{3, 1, 0, 0, 1}; p.ClutchesWon != want {
		t.Errorf("clutches won = %v, want %v", p.ClutchesWon, want)
	}
}

func TestPlayersRatingFromTotalsAndSort(t *testing.T) {
	const star, bottom, mid = 1, 2, 3

	// Two matches for the star: the rating comes from the summed counters,
	// i.e. it equals the rating of one long 40-round match
	m1 := &models.MatchStats{Players: map[uint64]*models.PlayerStats{
		star:   {Kills: 20, Deaths: 10, Assists: 2, KASTRounds: 16, TotalDamage: 2000, RoundsPlayed: 20},
		bottom: {Kills: 5, Deaths: 18, Assists: 1, KASTRounds: 9, TotalDamage: 700, RoundsPlayed: 20},
	}}
	m2 := &models.MatchStats{Players: map[uint64]*models.PlayerStats{
		star: {Kills: 10, Deaths: 12, Assists: 4, KASTRounds: 14, TotalDamage: 1600, RoundsPlayed: 20},
		mid:  {Kills: 14, Deaths: 14, Assists: 3, KASTRounds: 14, TotalDamage: 1500, RoundsPlayed: 20},
	}}

	got := Players([]*models.MatchStats{m1, m2})

	want := rating.Compute(rating.Input{Kills: 30, Deaths: 22, Assists: 6, KASTRounds: 30, Damage: 3600, Rounds: 40})
	if s := find(t, got, star); s.Rating != want {
		t.Errorf("star rating = %v, want %v (computed from totals)", s.Rating, want)
	}

	// Best rating first
	if len(got) != 3 {
		t.Fatalf("got %d players, want 3", len(got))
	}
	order := [3]uint64{got[0].SteamID, got[1].SteamID, got[2].SteamID}
	if want := [3]uint64{star, mid, bottom}; order != want {
		t.Errorf("order = %v, want %v (best rating first)", order, want)
	}
}

func TestPlayersEmpty(t *testing.T) {
	if got := Players(nil); len(got) != 0 {
		t.Errorf("got %d players from no matches", len(got))
	}
}

func TestPlayersADRUsesRoundsPlayed(t *testing.T) {
	const sub, starter = 1, 2

	// A 30-round match where the sub only came in for the last 10 rounds
	m := &models.MatchStats{
		Rounds: rounds(30),
		Players: map[uint64]*models.PlayerStats{
			sub:     {Name: "sub", TotalDamage: 1000, RoundsPlayed: 10},
			starter: {Name: "starter", TotalDamage: 2400, RoundsPlayed: 30},
		},
	}

	got := Players([]*models.MatchStats{m})
	if len(got) != 2 {
		t.Fatalf("got %d players, want 2", len(got))
	}

	s := find(t, got, sub)
	if s.Rounds != 10 {
		t.Errorf("sub rounds = %d, want 10 (rounds played, not match rounds)", s.Rounds)
	}
	// 1000 / 10, not 1000 / 30 = 33.3
	if s.ADR != 100 {
		t.Errorf("sub ADR = %v, want 100", s.ADR)
	}

	if st := find(t, got, starter); st.Rounds != 30 || st.ADR != 80 {
		t.Errorf("starter rounds/ADR = %d/%v, want 30/80", st.Rounds, st.ADR)
	}
}
