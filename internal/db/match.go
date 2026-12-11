package db

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"cs2-parser/internal/aggregate"
	"cs2-parser/internal/models"

	"github.com/jackc/pgx/v5"
)

const (
	upsertMatchSQL = `
		INSERT INTO matches (hash, map_name, ct_name, ct_score, t_name, t_score, rounds, parser_version, stats)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
		ON CONFLICT (hash) DO UPDATE SET
			map_name = EXCLUDED.map_name,
			ct_name = EXCLUDED.ct_name,
			ct_score = EXCLUDED.ct_score,
			t_name = EXCLUDED.t_name,
			t_score = EXCLUDED.t_score,
			rounds = EXCLUDED.rounds,
			parser_version = EXCLUDED.parser_version,
			stats = EXCLUDED.stats
	`

	insertPlayerSQL = `
		INSERT INTO match_players (match_hash, steam_id, name, team, rounds_played, kills, deaths, assists, total_damage, headshots, utility_damage, enemies_flashed, opening_kills, opening_deaths, rounds_1k, rounds_2k, rounds_3k, rounds_4k, rounds_5k, trade_kills, traded_deaths, kast_rounds, clutches_1v1, clutches_1v2, clutches_1v3, clutches_1v4, clutches_1v5, clutches_won_1v1, clutches_won_1v2, clutches_won_1v3, clutches_won_1v4, clutches_won_1v5, rating)
		VALUES (@match_hash, @steam_id, @name, @team, @rounds_played, @kills, @deaths, @assists, @total_damage, @headshots, @utility_damage, @enemies_flashed, @opening_kills, @opening_deaths, @rounds_1k, @rounds_2k, @rounds_3k, @rounds_4k, @rounds_5k, @trade_kills, @traded_deaths, @kast_rounds, @clutches_1v1, @clutches_1v2, @clutches_1v3, @clutches_1v4, @clutches_1v5, @clutches_won_1v1, @clutches_won_1v2, @clutches_won_1v3, @clutches_won_1v4, @clutches_won_1v5, @rating)
	`

	listMatchesSQL = `
		SELECT hash, map_name, ct_name, ct_score, t_name, t_score, rounds, created_at
		FROM matches
		ORDER BY created_at DESC
		LIMIT $1 OFFSET $2
	`

	// Only counters are summed: ratios and rating are recomputed from the sums
	// by aggregate.FillRatios. GROUP BY makes an unknown player return no row
	// (instead of one row of NULL sums). The name is the one from the newest
	// match, like aggregate.Players. Column order = Scan order in GetPlayerTotals.
	playerTotalsSQL = `
		SELECT
			(array_agg(mp.name ORDER BY m.created_at DESC))[1],
			count(*),
			sum(mp.rounds_played),
			sum(mp.kills), sum(mp.deaths), sum(mp.assists),
			sum(mp.total_damage), sum(mp.headshots),
			sum(mp.utility_damage), sum(mp.enemies_flashed),
			sum(mp.opening_kills), sum(mp.opening_deaths),
			sum(mp.rounds_1k), sum(mp.rounds_2k), sum(mp.rounds_3k), sum(mp.rounds_4k), sum(mp.rounds_5k),
			sum(mp.trade_kills), sum(mp.traded_deaths),
			sum(mp.kast_rounds),
			sum(mp.clutches_1v1), sum(mp.clutches_1v2), sum(mp.clutches_1v3), sum(mp.clutches_1v4), sum(mp.clutches_1v5),
			sum(mp.clutches_won_1v1), sum(mp.clutches_won_1v2), sum(mp.clutches_won_1v3), sum(mp.clutches_won_1v4), sum(mp.clutches_won_1v5)
		FROM match_players mp
		JOIN matches m ON m.hash = mp.match_hash
		WHERE mp.steam_id = $1
		GROUP BY mp.steam_id
	`

	// The player's line comes straight from the match JSON, so it's exactly
	// what the scoreboard showed (per-match ADR over all match rounds etc.)
	// with nothing recomputed. Keys of "players" are strings (Go writes
	// map[uint64] keys as text), hence ::text: jsonb -> bigint doesn't exist
	// (query error), and with an int -> would index a JSON array, so NULL.
	playerMatchesSQL = `
		SELECT m.hash, m.map_name, m.ct_name, m.ct_score, m.t_name, m.t_score, m.rounds, m.created_at,
		       m.stats->'players'->(mp.steam_id::text)
		FROM match_players mp
		JOIN matches m ON m.hash = mp.match_hash
		WHERE mp.steam_id = $1
		ORDER BY m.created_at DESC
		LIMIT $2 OFFSET $3
	`
)

// ErrNotFound is returned when the requested match or player isn't stored
var ErrNotFound = errors.New("not found")

// Stores a parsed match and its players in the database, replacing any earlier version of it
func (d *DB) SaveMatch(ctx context.Context, hash, parserVersion string, ms *models.MatchStats) error {
	stats, err := json.Marshal(ms)
	if err != nil {
		return fmt.Errorf("marshal stats: %w", err)
	}

	tx, err := d.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	_, err = tx.Exec(ctx, upsertMatchSQL, hash, ms.MapName, ms.CT.Name, ms.CT.Score, ms.T.Name, ms.T.Score, len(ms.Rounds), parserVersion, stats)
	if err != nil {
		return fmt.Errorf("upsert match: %w", err)
	}

	_, err = tx.Exec(ctx, "DELETE FROM match_players WHERE match_hash = $1", hash)
	if err != nil {
		return fmt.Errorf("player delete: %w", err)
	}

	for _, p := range ms.Players {
		if p == nil || p.SteamID == 0 {
			continue
		}
		args := pgx.NamedArgs{
			"match_hash":       hash,
			"steam_id":         p.SteamID,
			"name":             p.Name,
			"team":             p.Team,
			"rounds_played":    p.RoundsPlayed,
			"kills":            p.Kills,
			"deaths":           p.Deaths,
			"assists":          p.Assists,
			"total_damage":     p.TotalDamage,
			"headshots":        p.Headshots,
			"utility_damage":   p.UtilityDamage,
			"enemies_flashed":  p.EnemiesFlashed,
			"opening_kills":    p.OpeningKills,
			"opening_deaths":   p.OpeningDeaths,
			"rounds_1k":        p.Rounds1K,
			"rounds_2k":        p.Rounds2K,
			"rounds_3k":        p.Rounds3K,
			"rounds_4k":        p.Rounds4K,
			"rounds_5k":        p.Rounds5K,
			"trade_kills":      p.TradeKills,
			"traded_deaths":    p.TradedDeaths,
			"kast_rounds":      p.KASTRounds,
			"clutches_1v1":     p.Clutches[0],
			"clutches_1v2":     p.Clutches[1],
			"clutches_1v3":     p.Clutches[2],
			"clutches_1v4":     p.Clutches[3],
			"clutches_1v5":     p.Clutches[4],
			"clutches_won_1v1": p.ClutchesWon[0],
			"clutches_won_1v2": p.ClutchesWon[1],
			"clutches_won_1v3": p.ClutchesWon[2],
			"clutches_won_1v4": p.ClutchesWon[3],
			"clutches_won_1v5": p.ClutchesWon[4],
			"rating":           p.Rating,
		}
		if _, err := tx.Exec(ctx, insertPlayerSQL, args); err != nil {
			return fmt.Errorf("insert player %d: %w", p.SteamID, err)
		}
	}

	err = tx.Commit(ctx)
	if err != nil {
		return fmt.Errorf("commit: %w", err)
	}

	return nil
}

func (d *DB) ListMatches(ctx context.Context, limit, offset int) ([]models.MatchSummary, error) {
	rows, err := d.pool.Query(ctx, listMatchesSQL, limit, offset)
	if err != nil {
		return nil, fmt.Errorf("list matches: %w", err)
	}
	defer rows.Close()

	matches := []models.MatchSummary{}
	for rows.Next() {
		var m models.MatchSummary
		if err := rows.Scan(&m.Hash, &m.MapName, &m.CT.Name, &m.CT.Score, &m.T.Name, &m.T.Score, &m.Rounds, &m.CreatedAt); err != nil {
			return nil, fmt.Errorf("scan match: %w", err)
		}
		matches = append(matches, m)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list matches: %w", err)
	}

	return matches, nil
}

func (d *DB) GetMatch(ctx context.Context, hash string) (*models.MatchStats, error) {
	var stats []byte
	err := d.pool.QueryRow(ctx, "SELECT stats FROM matches WHERE hash = $1", hash).Scan(&stats)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	} else if err != nil {
		return nil, fmt.Errorf("get match: %w", err)
	}

	var ms models.MatchStats
	if err := json.Unmarshal(stats, &ms); err != nil {
		return nil, fmt.Errorf("unmarshal stats: %w", err)
	}

	return &ms, nil
}

// GetPlayerTotals sums a player's stats over every stored match, with the
// ratios and rating recomputed from the totals (same as aggregate.Players).
// Returns ErrNotFound if the player isn't in any stored match.
func (d *DB) GetPlayerTotals(ctx context.Context, steamID uint64) (*models.PlayerTotals, error) {
	t := &models.PlayerTotals{SteamID: steamID}
	err := d.pool.QueryRow(ctx, playerTotalsSQL, steamID).Scan(
		&t.Name,
		&t.Matches,
		&t.Rounds,
		&t.Kills, &t.Deaths, &t.Assists,
		&t.TotalDamage, &t.Headshots,
		&t.UtilityDamage, &t.EnemiesFlashed,
		&t.OpeningKills, &t.OpeningDeaths,
		&t.Rounds1K, &t.Rounds2K, &t.Rounds3K, &t.Rounds4K, &t.Rounds5K,
		&t.TradeKills, &t.TradedDeaths,
		&t.KASTRounds,
		&t.Clutches[0], &t.Clutches[1], &t.Clutches[2], &t.Clutches[3], &t.Clutches[4],
		&t.ClutchesWon[0], &t.ClutchesWon[1], &t.ClutchesWon[2], &t.ClutchesWon[3], &t.ClutchesWon[4],
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	} else if err != nil {
		return nil, fmt.Errorf("player totals %d: %w", steamID, err)
	}

	aggregate.FillRatios(t)
	return t, nil
}

// ListPlayerMatches returns the stored matches a player took part in, newest
// first, each with that player's own line. An unknown player gets an empty
// list, not ErrNotFound: the profile route is where a 404 belongs.
func (d *DB) ListPlayerMatches(ctx context.Context, steamID uint64, limit, offset int) ([]models.PlayerMatch, error) {
	rows, err := d.pool.Query(ctx, playerMatchesSQL, steamID, limit, offset)
	if err != nil {
		return nil, fmt.Errorf("list player matches %d: %w", steamID, err)
	}
	defer rows.Close()

	matches := []models.PlayerMatch{}
	for rows.Next() {
		var pm models.PlayerMatch
		// pgx decodes the jsonb column straight into *models.PlayerStats
		if err := rows.Scan(&pm.Hash, &pm.MapName, &pm.CT.Name, &pm.CT.Score, &pm.T.Name, &pm.T.Score,
			&pm.Rounds, &pm.CreatedAt, &pm.Player); err != nil {
			return nil, fmt.Errorf("scan player match: %w", err)
		}
		matches = append(matches, pm)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list player matches %d: %w", steamID, err)
	}

	return matches, nil
}
