package parser

import "cs2-parser/internal/models"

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
