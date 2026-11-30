package parser

import (
	"cs2-parser/internal/models"

	dem "github.com/markus-wa/demoinfocs-golang/v5/pkg/demoinfocs"
	"github.com/markus-wa/demoinfocs-golang/v5/pkg/demoinfocs/events"
)

type killsAnalyzer struct {
	m *match
}

func newKillsAnalyzer(m *match) *killsAnalyzer {
	return &killsAnalyzer{
		m: m,
	}
}

// Compile-time interface check
var _ Analyzer = (*killsAnalyzer)(nil)

func (a *killsAnalyzer) onKill(e events.Kill) {
	if !a.m.isInRound() || e.Victim == nil {
		return
	}

	k := models.Kill{
		Time:       a.m.roundTime(),
		Victim:     e.Victim.SteamID64,
		VictimTeam: sideName(e.Victim.Team),
		Headshot:   e.IsHeadshot,
	}

	if e.Killer != nil {
		k.Killer = e.Killer.SteamID64
		k.KillerTeam = sideName(e.Killer.Team)
	}

	if e.Assister != nil {
		k.Assister = e.Assister.SteamID64
		k.AssistedFlash = e.AssistedFlash
	}

	if e.Weapon != nil {
		k.Weapon = e.Weapon.String()
	}

	a.m.currentRound.Kills = append(a.m.currentRound.Kills, k)
}

func (a *killsAnalyzer) Register(p dem.Parser) {
	p.RegisterEventHandler(a.onKill)
}

func (a *killsAnalyzer) Finalize(_ *models.MatchStats) {}
