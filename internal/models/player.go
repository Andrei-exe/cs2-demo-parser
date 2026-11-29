package models

type PlayerStats struct {
	SteamID      uint64 `json:"steam_id"`
	Name         string `json:"name"`
	Team         string `json:"team"`
	RoundsPlayed int    `json:"rounds_played"`

	Kills              int     `json:"kills"`
	Deaths             int     `json:"deaths"`
	Assists            int     `json:"assists"`
	TotalDamage        int     `json:"total_damage"`
	ADR                float64 `json:"adr"`
	Headshots          int     `json:"headshots"`
	HeadshotPercentage int     `json:"headshot_percentage"`

	UtilityDamage  int `json:"utility_damage"`
	EnemiesFlashed int `json:"enemies_flashed"`

	OpeningKills   int `json:"opening_kills"`
	OpeningDeaths  int `json:"opening_deaths"`
	OpeningSuccess int `json:"opening_success"`

	ChatMessages []string `json:"chat_messages"`
}
