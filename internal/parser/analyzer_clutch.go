package parser

import (
	"cs2-parser/internal/models"

	dem "github.com/markus-wa/demoinfocs-golang/v5/pkg/demoinfocs"
)

// clutch is one 1vX situation: a player left alone against vs enemies.
type clutch struct {
	player uint64
	team   string
	vs     int // enemies alive when the clutch started
	won    bool
}

// otherTeam returns the opposing side, or "" for anything that isn't CT/T.
func otherTeam(team string) string {
	switch team {
	case "T":
		return "CT"
	case "CT":
		return "T"
	}
	return ""
}

// findClutches replays the round's deaths in order, starting from the roster,
// and returns every clutch: the moment a team is down to its last player while
// the other team still has someone alive. Each team clutches at most once per
// round, so a 1v1 gives two clutches (one won, one lost). A clutch is won when
// the clutcher's team wins the round, even if he died (bomb exploded).
func findClutches(r *models.Round) []clutch {
	// SteamID -> team, only for players still alive
	alive := make(map[uint64]string)
	for _, p := range r.Players {
		alive[p.SteamID] = p.Team
	}

	started := make(map[string]bool)
	var clutches []clutch

	// check looks at the current alive set and opens a clutch for any team
	// that just got down to one player. It's a closure: it reads and changes
	// alive, started and clutches from the enclosing function.
	check := func() {
		for _, team := range []string{"CT", "T"} {
			if started[team] {
				continue
			}

			mine, enemies := 0, 0
			var last uint64
			for id, t := range alive {
				switch t {
				case team:
					mine++
					last = id
				case otherTeam(team):
					enemies++
				}
			}

			if mine == 1 && enemies >= 1 {
				started[team] = true
				clutches = append(clutches, clutch{
					player: last,
					team:   team,
					vs:     enemies,
					// The winner is known from the start, no need for a second pass
					won: team == r.Winner,
				})
			}
		}
	}

	// A team can start the round already alone (the others left the match)
	check()
	for _, k := range r.Kills {
		// No-op for victims outside the roster (joined mid-round)
		delete(alive, k.Victim)
		check()
	}

	return clutches
}

type clutchAnalyzer struct{}

func newClutchAnalyzer() *clutchAnalyzer {
	return &clutchAnalyzer{}
}

var _ Analyzer = (*clutchAnalyzer)(nil)

// Register does nothing: clutches are computed from the saved rounds.
func (a *clutchAnalyzer) Register(dem.Parser) {}

// Finalize counts each player's clutches per size; index i is a 1v(i+1),
// anything above 1v5 (casual) goes into the 1v5 slot.
func (a *clutchAnalyzer) Finalize(ms *models.MatchStats) {
	for _, p := range ms.Players {
		p.Clutches = [5]int{}
		p.ClutchesWon = [5]int{}
	}

	for _, r := range ms.Rounds {
		for _, c := range findClutches(r) {
			p, ok := ms.Players[c.player]
			if !ok {
				continue
			}

			i := min(c.vs, 5) - 1
			p.Clutches[i]++
			if c.won {
				p.ClutchesWon[i]++
			}
		}
	}
}
