package models

type Round struct {
	Number int    `json:"number"`
	Winner string `json:"winner"`

	OpeningKiller uint64 `json:"opening_killer,omitempty"`
	OpeningVictim uint64 `json:"opening_victim,omitempty"`

	Players []RoundPlayer `json:"players"`
	Kills   []Kill        `json:"kills"`
}

type RoundPlayer struct {
	SteamID  uint64 `json:"steam_id"`
	Team     string `json:"team"`
	Survived bool   `json:"survived"`
}

type Kill struct {
	Time          float64 `json:"time"`   // seconds elapsed from freeze time end
	Killer        uint64  `json:"killer"` // 0 if enemy died from fall dmg, bomb etc.
	KillerTeam    string  `json:"killer_team"`
	Victim        uint64  `json:"victim"`
	VictimTeam    string  `json:"victim_team"`
	Assister      uint64  `json:"assister,omitempty"`
	AssistedFlash bool    `json:"assisted_flash,omitempty"`
	Headshot      bool    `json:"headshot"`
	Weapon        string  `json:"weapon"`
}
