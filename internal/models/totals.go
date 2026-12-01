package models

// PlayerTotals sums a player's stats over several matches. Ratios are
// recomputed from the summed counters, never averaged per match.
type PlayerTotals struct {
	SteamID uint64 `json:"steam_id"`
	Name    string `json:"name"`

	Matches int `json:"matches"`
	Rounds  int `json:"rounds"`

	Kills              int     `json:"kills"`
	Deaths             int     `json:"deaths"`
	Assists            int     `json:"assists"`
	KD                 float64 `json:"kd"`
	TotalDamage        int     `json:"total_damage"`
	ADR                float64 `json:"adr"`
	Rating             float64 `json:"rating"`
	Headshots          int     `json:"headshots"`
	HeadshotPercentage int     `json:"headshot_percentage"`

	UtilityDamage  int `json:"utility_damage"`
	EnemiesFlashed int `json:"enemies_flashed"`

	OpeningKills   int `json:"opening_kills"`
	OpeningDeaths  int `json:"opening_deaths"`
	OpeningSuccess int `json:"opening_success"`

	// Rounds with N kills
	Rounds1K int `json:"1k"`
	Rounds2K int `json:"2k"`
	Rounds3K int `json:"3k"`
	Rounds4K int `json:"4k"`
	Rounds5K int `json:"5k"`

	TradeKills   int `json:"trade_kills"`
	TradedDeaths int `json:"traded_deaths"`

	KAST       int `json:"kast"`
	KASTRounds int `json:"kast_rounds"`

	// Value on index i represents 1v(i+1) situation
	Clutches    [5]int `json:"clutches"`
	ClutchesWon [5]int `json:"clutches_won"`
}
