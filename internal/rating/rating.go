// Package rating computes an HLTV 2.0-style rating (community approximation)
package rating

import "math"

type Input struct {
	Kills, Deaths, Assists int
	KASTRounds             int
	Damage                 int
	Rounds                 int // rounds played
}

const (
	kastWeight      = 0.0073
	kprWeight       = 0.3591
	dprWeight       = 0.5329
	impactWeight    = 0.2372
	adrWeight       = 0.0032
	intercept       = 0.1587
	kprImpact       = 2.13
	aprImpact       = 0.42
	interceptImpact = 0.41
)

func Compute(in Input) float64 {
	if in.Rounds == 0 {
		return 0
	}
	r := float64(in.Rounds)

	kpr, dpr, apr, adr := float64(in.Kills)/r, float64(in.Deaths)/r, float64(in.Assists)/r, float64(in.Damage)/r
	kast := 100 * float64(in.KASTRounds) / r

	impact := kprImpact*kpr + aprImpact*apr - interceptImpact
	playerRating := kastWeight*kast + kprWeight*kpr - dprWeight*dpr + impactWeight*impact + adrWeight*adr + intercept

	return math.Round(playerRating*100) / 100
}
