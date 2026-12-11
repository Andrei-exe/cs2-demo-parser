// Package aggregate combines the stats of several matches into per-player totals.
package aggregate

import (
	"cmp"
	"math"
	"slices"

	"cs2-parser/internal/models"
	"cs2-parser/internal/rating"
)

// Players sums every player's stats across matches, keyed by SteamID so a
// player who changed nickname is still counted once. The name kept is the
// one from the last match in the slice. Nil matches are ignored.
//
// The result is sorted by rating, best first.
func Players(matches []*models.MatchStats) []*models.PlayerTotals {
	byID := make(map[uint64]*models.PlayerTotals)

	for _, m := range matches {
		if m == nil {
			continue
		}

		for id, p := range m.Players {
			if p == nil || id == 0 {
				continue
			}

			t, ok := byID[id]
			if !ok {
				t = &models.PlayerTotals{SteamID: id}
				byID[id] = t
			}

			if p.Name != "" {
				t.Name = p.Name
			}
			t.Matches++
			// Rounds actually played, unlike the per-match ADR (all match rounds,
			// like the scoreboard): one early leave shouldn't drag down a profile
			t.Rounds += p.RoundsPlayed

			t.Kills += p.Kills
			t.Deaths += p.Deaths
			t.Assists += p.Assists
			t.TotalDamage += p.TotalDamage
			t.Headshots += p.Headshots

			t.UtilityDamage += p.UtilityDamage
			t.EnemiesFlashed += p.EnemiesFlashed

			t.OpeningKills += p.OpeningKills
			t.OpeningDeaths += p.OpeningDeaths

			t.Rounds1K += p.Rounds1K
			t.Rounds2K += p.Rounds2K
			t.Rounds3K += p.Rounds3K
			t.Rounds4K += p.Rounds4K
			t.Rounds5K += p.Rounds5K

			t.TradeKills += p.TradeKills
			t.TradedDeaths += p.TradedDeaths

			t.KASTRounds += p.KASTRounds

			for i := range t.Clutches {
				t.Clutches[i] += p.Clutches[i]
				t.ClutchesWon[i] += p.ClutchesWon[i]
			}
		}
	}

	totals := make([]*models.PlayerTotals, 0, len(byID))
	for _, t := range byID {
		FillRatios(t)
		totals = append(totals, t)
	}

	// Map iteration order is random: sort so the output is stable
	slices.SortFunc(totals, func(a, b *models.PlayerTotals) int {
		if c := cmp.Compare(b.Rating, a.Rating); c != 0 {
			return c
		}
		return cmp.Compare(a.SteamID, b.SteamID)
	})

	return totals
}

// FillRatios computes t's derived stats (K/D, ADR, HS%, opening success,
// KAST%, rating) from its summed counters, which must already be set.
// Shared by Players and by the database, so a profile built either way
// comes out the same.
func FillRatios(t *models.PlayerTotals) {
	t.KD = ratio(t.Kills, t.Deaths, 2)
	if t.Deaths == 0 {
		// No deaths: K/D is conventionally just the kill count
		t.KD = float64(t.Kills)
	}
	t.ADR = ratio(t.TotalDamage, t.Rounds, 1)
	t.HeadshotPercentage = percentage(t.Kills, t.Headshots)
	t.OpeningSuccess = percentage(t.OpeningKills+t.OpeningDeaths, t.OpeningKills)
	t.KAST = percentage(t.Rounds, t.KASTRounds)
	t.Rating = rating.Compute(rating.Input{
		Kills:      t.Kills,
		Deaths:     t.Deaths,
		Assists:    t.Assists,
		KASTRounds: t.KASTRounds,
		Damage:     t.TotalDamage,
		Rounds:     t.Rounds,
	})
}

// ratio returns a/b rounded to the given number of decimals, or 0 when b is 0.
func ratio(a, b, decimals int) float64 {
	if b == 0 {
		return 0
	}
	scale := math.Pow10(decimals)
	return math.Round(float64(a)/float64(b)*scale) / scale
}

// percentage mirrors the parser's rounding, so totals and single matches agree.
func percentage(total, part int) int {
	if total == 0 {
		return 0
	}
	return int(math.Round(float64(part) / float64(total) * 100))
}
