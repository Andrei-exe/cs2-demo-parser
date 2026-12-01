package parser

import (
	"cs2-parser/internal/models"
	"cs2-parser/internal/rating"

	dem "github.com/markus-wa/demoinfocs-golang/v5/pkg/demoinfocs"
)

type ratingAnalyzer struct{}

func newRatingAnalyzer() *ratingAnalyzer {
	return &ratingAnalyzer{}
}

var _ Analyzer = (*ratingAnalyzer)(nil)

func (a *ratingAnalyzer) Register(dem.Parser) {}

func (a *ratingAnalyzer) Finalize(ms *models.MatchStats) {
	for _, p := range ms.Players {
		p.Rating = rating.Compute(rating.Input{
			Kills:      p.Kills,
			Deaths:     p.Deaths,
			Assists:    p.Assists,
			KASTRounds: p.KASTRounds,
			Damage:     p.TotalDamage,
			Rounds:     p.RoundsPlayed,
		})
	}
}
