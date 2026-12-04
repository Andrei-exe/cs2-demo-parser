package models

import "time"

type MatchStats struct {
	MapName string                  `json:"map_name"`
	CT      TeamStats               `json:"ct"`
	T       TeamStats               `json:"t"`
	Players map[uint64]*PlayerStats `json:"players"`
	Rounds  []*Round                `json:"rounds"`
}

type TeamStats struct {
	Name  string `json:"name"`
	Score int    `json:"score"`
}

// MatchSummary is one stored match without its full stats, for listings
type MatchSummary struct {
	Hash      string    `json:"hash"`
	MapName   string    `json:"map_name"`
	CT        TeamStats `json:"ct"`
	T         TeamStats `json:"t"`
	Rounds    int       `json:"rounds"`
	CreatedAt time.Time `json:"created_at"`
}
