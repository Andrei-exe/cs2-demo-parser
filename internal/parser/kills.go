package parser

import "cs2-parser/internal/models"

// Seconds within which a kill is considered a trade
const tradeWindow = 5.0

func isEnemyKill(k models.Kill) bool {
	if k.Killer != 0 && k.Killer != k.Victim && k.KillerTeam != "" && k.KillerTeam != k.VictimTeam {
		return true
	}
	return false
}

func enemyKillsPerPlayer(r *models.Round) map[uint64]int {
	count := make(map[uint64]int)
	for _, k := range r.Kills {
		if isEnemyKill(k) {
			count[k.Killer]++
		}
	}
	return count
}

func findTrades(kills []models.Kill) (tradeKills, tradedDeaths []int) {
	for j, avenge := range kills {
		if !isEnemyKill(avenge) {
			continue
		}
		isTrade := false
		for i := range j {
			death := kills[i]
			if isEnemyKill(death) && avenge.Victim == death.Killer && avenge.KillerTeam == death.VictimTeam && avenge.Time-death.Time <= tradeWindow {
				isTrade = true
				tradedDeaths = append(tradedDeaths, i)
			}
		}
		if isTrade {
			tradeKills = append(tradeKills, j)
		}
	}
	return tradeKills, tradedDeaths
}
