package parser

import (
	"cs2-parser/internal/models"

	dem "github.com/markus-wa/demoinfocs-golang/v5/pkg/demoinfocs"
)

type multiKillAnalyzer struct{}

func newMultiKillAnalyzer() *multiKillAnalyzer {
	return &multiKillAnalyzer{}
}

var _ Analyzer = (*multiKillAnalyzer)(nil)

// Analyzer only works on saved rounds
func (a *multiKillAnalyzer) Register(_ dem.Parser) {}

func (a *multiKillAnalyzer) Finalize(ms *models.MatchStats) {
	for _, p := range ms.Players {
		p.Rounds1K = 0
		p.Rounds2K = 0
		p.Rounds3K = 0
		p.Rounds4K = 0
		p.Rounds5K = 0
	}

	for _, r := range ms.Rounds {
		for id, n := range enemyKillsPerPlayer(r) {
			if p, ok := ms.Players[id]; ok {
				switch {
				case n == 1:
					p.Rounds1K++
				case n == 2:
					p.Rounds2K++
				case n == 3:
					p.Rounds3K++
				case n == 4:
					p.Rounds4K++
				case n >= 5:
					p.Rounds5K++
				}
			}
		}
	}
}
