package parser

import (
	"cs2-parser/internal/models"

	dem "github.com/markus-wa/demoinfocs-golang/v5/pkg/demoinfocs"
)

type kastAnalyzer struct{}

func newKastAnalyzer() *kastAnalyzer {
	return &kastAnalyzer{}
}

var _ Analyzer = (*kastAnalyzer)(nil)

func (a *kastAnalyzer) Register(dem.Parser) {}

func (a *kastAnalyzer) Finalize(ms *models.MatchStats) {
	for _, p := range ms.Players {
		p.KASTRounds = 0
	}

	for _, r := range ms.Rounds {
		kast := kastPlayers(r)
		for _, rp := range r.Players {
			if kast[rp.SteamID] {
				if p, ok := ms.Players[rp.SteamID]; ok {
					p.KASTRounds++
				}
			}
		}
	}

	for _, p := range ms.Players {
		p.KAST = percentage(p.RoundsPlayed, p.KASTRounds)
	}
}
