package parser

import (
	"cmp"
	"cs2-parser/internal/models"
	"slices"

	dem "github.com/markus-wa/demoinfocs-golang/v5/pkg/demoinfocs"
	"github.com/markus-wa/demoinfocs-golang/v5/pkg/demoinfocs/events"
)

type roundsAnalyzer struct {
	m       *match
	present map[uint64]string
}

func newRoundsAnalyzer(m *match) *roundsAnalyzer {
	return &roundsAnalyzer{
		m:       m,
		present: make(map[uint64]string),
	}
}

// Compile-time interface checks
var _ Analyzer = (*roundsAnalyzer)(nil)
var _ MatchStartHook = (*roundsAnalyzer)(nil)
var _ RoundStartHook = (*roundsAnalyzer)(nil)
var _ RoundEndHook = (*roundsAnalyzer)(nil)

func (a *roundsAnalyzer) OnRoundStart(_ *models.Round) {
	a.snapshot()
}

func (a *roundsAnalyzer) onFreezetimeEnd(_ events.RoundFreezetimeEnd) {
	a.snapshot()
}

func (a *roundsAnalyzer) OnRoundEnd(r *models.Round) {
	a.commit(r, a.aliveNow())
}

// Records who is on CT/T right now
func (a *roundsAnalyzer) snapshot() {
	clear(a.present)
	if !a.m.isInRound() {
		return
	}

	for _, p := range a.m.parser.GameState().Participants().Playing() {
		if p != nil && p.SteamID64 != 0 && sideName(p.Team) != "" {
			a.m.player(p.SteamID64, p.Name)
			a.present[p.SteamID64] = sideName(p.Team)
		}
	}
}

func (a *roundsAnalyzer) OnMatchStart() {
	for _, p := range a.m.data.Players {
		p.RoundsPlayed = 0
	}
	clear(a.present)
}

func (a *roundsAnalyzer) aliveNow() map[uint64]bool {
	players := make(map[uint64]bool)
	for _, p := range a.m.parser.GameState().Participants().Playing() {
		if p != nil && p.SteamID64 != 0 && p.IsAlive() {
			players[p.SteamID64] = true
		}
	}
	return players
}

func (a *roundsAnalyzer) commit(r *models.Round, alive map[uint64]bool) {
	r.Players = make([]models.RoundPlayer, 0, len(a.present))
	for id, team := range a.present {
		if p, ok := a.m.data.Players[id]; ok {
			p.RoundsPlayed++
		}
		r.Players = append(r.Players, models.RoundPlayer{SteamID: id, Team: team, Survived: alive[id]})
	}
	slices.SortFunc(r.Players, func(x, y models.RoundPlayer) int { return cmp.Compare(x.SteamID, y.SteamID) })
}

func (a *roundsAnalyzer) Register(p dem.Parser) {
	p.RegisterEventHandler(a.onFreezetimeEnd)
}

// Match ADR divides by all the match's rounds, like the in-game scoreboard,
// so a player who left early is penalized for the rounds he missed.
// Totals across matches (aggregate.Players) divide by RoundsPlayed instead.
func (a *roundsAnalyzer) Finalize(ms *models.MatchStats) {
	for _, p := range ms.Players {
		p.ADR = ratio(p.TotalDamage, len(ms.Rounds), 1)
	}
}
