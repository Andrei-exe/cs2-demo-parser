package parser

import (
	"cs2-parser/internal/models"

	dem "github.com/markus-wa/demoinfocs-golang/v5/pkg/demoinfocs"
)

type tradeAnalyzer struct{}

func newTradeAnalyzer() *tradeAnalyzer {
	return &tradeAnalyzer{}
}

var _ Analyzer = (*tradeAnalyzer)(nil)

func (a *tradeAnalyzer) Register(_ dem.Parser) {}

func (a *tradeAnalyzer) Finalize(ms *models.MatchStats) {
	for _, p := range ms.Players {
		p.TradeKills = 0
		p.TradedDeaths = 0
	}
	for _, r := range ms.Rounds {
		tradeKills, tradedDeaths := findTrades(r.Kills)
		for _, j := range tradeKills {
			if p, ok := ms.Players[r.Kills[j].Killer]; ok {
				p.TradeKills++
			}
		}
		for _, i := range tradedDeaths {
			if p, ok := ms.Players[r.Kills[i].Victim]; ok {
				p.TradedDeaths++
			}
		}
	}
}
