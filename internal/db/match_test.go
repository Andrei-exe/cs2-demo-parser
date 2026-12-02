package db

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"math"
	"slices"
	"strings"
	"testing"
	"time"

	"cs2-parser/internal/models"
)

// migratedTest opens the test database, applies migrations and returns a
// context for the test body. Skipped without CS2_TEST_DATABASE_URL.
func migratedTest(t *testing.T) (*DB, context.Context) {
	t.Helper()
	d := openTest(t)

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	t.Cleanup(cancel)

	if _, err := d.Migrate(ctx); err != nil {
		t.Fatalf("Migrate: %v", err)
	}
	return d, ctx
}

// testHash returns a random valid hash and deletes that match (players go
// with it through ON DELETE CASCADE) when the test ends, so tests can share
// the dev database without leaving rows behind.
func testHash(t *testing.T, d *DB) string {
	t.Helper()
	b := make([]byte, 32)
	_, _ = rand.Read(b)
	hash := hex.EncodeToString(b)

	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if _, err := d.pool.Exec(ctx, "DELETE FROM matches WHERE hash = $1", hash); err != nil {
			t.Errorf("cleanup %s: %v", hash, err)
		}
	})
	return hash
}

func testMatch(players ...*models.PlayerStats) *models.MatchStats {
	ms := &models.MatchStats{
		MapName: "de_train",
		CT:      models.TeamStats{Name: "Team A", Score: 2},
		T:       models.TeamStats{Name: "Team B", Score: 1},
		Players: map[uint64]*models.PlayerStats{},
		Rounds:  []*models.Round{{Number: 1}, {Number: 2}, {Number: 3}},
	}
	for _, p := range players {
		ms.Players[p.SteamID] = p
	}
	return ms
}

func playerIDs(t *testing.T, ctx context.Context, d *DB, hash string) []uint64 {
	t.Helper()
	rows, err := d.pool.Query(ctx,
		"SELECT steam_id FROM match_players WHERE match_hash = $1 ORDER BY steam_id", hash)
	if err != nil {
		t.Fatalf("query players: %v", err)
	}
	defer rows.Close()

	var ids []uint64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			t.Fatalf("scan player: %v", err)
		}
		ids = append(ids, uint64(id))
	}
	if err := rows.Err(); err != nil {
		t.Fatalf("rows: %v", err)
	}
	return ids
}

func TestSaveMatchInsertsMatchAndPlayers(t *testing.T) {
	d, ctx := migratedTest(t)
	hash := testHash(t, d)

	full := &models.PlayerStats{
		SteamID: 76561198000000001, Name: "'); DROP TABLE matches; --", Team: "CT",
		RoundsPlayed: 3, Kills: 5, Deaths: 2, Assists: 1, TotalDamage: 420,
		Headshots: 3, UtilityDamage: 30, EnemiesFlashed: 4,
		OpeningKills: 2, OpeningDeaths: 1,
		Rounds1K: 1, Rounds2K: 2, Rounds3K: 0, Rounds4K: 0, Rounds5K: 0,
		TradeKills: 1, TradedDeaths: 1, KASTRounds: 3,
		Clutches:    [5]int{1, 0, 0, 0, 2},
		ClutchesWon: [5]int{1, 0, 0, 0, 1},
		Rating:      1.37,
	}
	other := &models.PlayerStats{SteamID: 76561198000000002, Name: "other", Team: "T", RoundsPlayed: 3}
	ms := testMatch(full, other)
	// Never stored as players: same guard as aggregate.Players
	ms.Players[0] = &models.PlayerStats{Name: "bot"}
	ms.Players[123] = nil

	if err := d.SaveMatch(ctx, hash, "9.9.9", ms); err != nil {
		t.Fatalf("SaveMatch: %v", err)
	}

	var (
		mapName, ctName, tName, version, statsMap string
		ctScore, tScore, rounds                   int
		createdAt                                 time.Time
	)
	err := d.pool.QueryRow(ctx, `
		SELECT map_name, ct_name, ct_score, t_name, t_score, rounds, parser_version,
		       created_at, stats->>'map_name'
		FROM matches WHERE hash = $1`, hash).
		Scan(&mapName, &ctName, &ctScore, &tName, &tScore, &rounds, &version, &createdAt, &statsMap)
	if err != nil {
		t.Fatalf("read match: %v", err)
	}
	if mapName != "de_train" || ctName != "Team A" || ctScore != 2 || tName != "Team B" || tScore != 1 {
		t.Errorf("match = %s %s %d-%d %s, want de_train Team A 2-1 Team B", mapName, ctName, ctScore, tScore, tName)
	}
	if rounds != 3 {
		t.Errorf("rounds = %d, want len(Rounds) = 3", rounds)
	}
	if version != "9.9.9" {
		t.Errorf("parser_version = %q, want 9.9.9", version)
	}
	if statsMap != "de_train" {
		t.Errorf("stats->>'map_name' = %q, want the whole MatchStats as JSON", statsMap)
	}
	if time.Since(createdAt) > time.Minute || createdAt.After(time.Now().Add(time.Minute)) {
		t.Errorf("created_at = %v, want about now (DEFAULT now())", createdAt)
	}

	if got, want := playerIDs(t, ctx, d, hash), []uint64{full.SteamID, other.SteamID}; !slices.Equal(got, want) {
		t.Errorf("players = %v, want %v (no bot, no nil)", got, want)
	}

	// Every column of one player, to catch a swapped or misspelled named arg
	var (
		name, team                                                           string
		roundsPlayed, kills, deaths, assists, dmg, hs, util, flashed, ok, od int
		k1, k2, k3, k4, k5, tk, td, kast                                     int
		c1, c2, c3, c4, c5, w1, w2, w3, w4, w5                               int
		rating                                                               float64
	)
	err = d.pool.QueryRow(ctx, `
		SELECT name, team, rounds_played, kills, deaths, assists, total_damage, headshots,
		       utility_damage, enemies_flashed, opening_kills, opening_deaths,
		       rounds_1k, rounds_2k, rounds_3k, rounds_4k, rounds_5k,
		       trade_kills, traded_deaths, kast_rounds,
		       clutches_1v1, clutches_1v2, clutches_1v3, clutches_1v4, clutches_1v5,
		       clutches_won_1v1, clutches_won_1v2, clutches_won_1v3, clutches_won_1v4, clutches_won_1v5,
		       rating
		FROM match_players WHERE match_hash = $1 AND steam_id = $2`, hash, full.SteamID).
		Scan(&name, &team, &roundsPlayed, &kills, &deaths, &assists, &dmg, &hs,
			&util, &flashed, &ok, &od,
			&k1, &k2, &k3, &k4, &k5,
			&tk, &td, &kast,
			&c1, &c2, &c3, &c4, &c5,
			&w1, &w2, &w3, &w4, &w5,
			&rating)
	if err != nil {
		t.Fatalf("read player: %v", err)
	}

	got := []int{roundsPlayed, kills, deaths, assists, dmg, hs, util, flashed, ok, od,
		k1, k2, k3, k4, k5, tk, td, kast, c1, c2, c3, c4, c5, w1, w2, w3, w4, w5}
	want := []int{3, 5, 2, 1, 420, 3, 30, 4, 2, 1,
		1, 2, 0, 0, 0, 1, 1, 3, 1, 0, 0, 0, 2, 1, 0, 0, 0, 1}
	if !slices.Equal(got, want) {
		t.Errorf("player counters =\n %v\nwant\n %v", got, want)
	}
	if name != full.Name || team != "CT" || rating != 1.37 {
		t.Errorf("player = %q %q %v, want %q CT 1.37", name, team, rating, full.Name)
	}
}

func TestSaveMatchResaveReplacesPlayersKeepsCreatedAt(t *testing.T) {
	d, ctx := migratedTest(t)
	hash := testHash(t, d)

	a := &models.PlayerStats{SteamID: 76561198000000011, Name: "a", Team: "CT"}
	b := &models.PlayerStats{SteamID: 76561198000000012, Name: "b", Team: "T"}
	c := &models.PlayerStats{SteamID: 76561198000000013, Name: "c", Team: "T"}

	if err := d.SaveMatch(ctx, hash, "1.0.0", testMatch(a, b)); err != nil {
		t.Fatalf("first SaveMatch: %v", err)
	}
	var firstCreated time.Time
	if err := d.pool.QueryRow(ctx, "SELECT created_at FROM matches WHERE hash = $1", hash).Scan(&firstCreated); err != nil {
		t.Fatalf("read created_at: %v", err)
	}

	// Same demo parsed again by a newer parser: new numbers, new player set
	again := testMatch(b, c)
	again.CT.Score = 13
	if err := d.SaveMatch(ctx, hash, "2.0.0", again); err != nil {
		t.Fatalf("second SaveMatch: %v", err)
	}

	var (
		count   int
		version string
		ctScore int
		created time.Time
	)
	err := d.pool.QueryRow(ctx,
		"SELECT count(*) OVER (), parser_version, ct_score, created_at FROM matches WHERE hash = $1", hash).
		Scan(&count, &version, &ctScore, &created)
	if err != nil {
		t.Fatalf("read match: %v", err)
	}
	if count != 1 {
		t.Errorf("%d rows for one hash, want 1", count)
	}
	if version != "2.0.0" || ctScore != 13 {
		t.Errorf("after resave: version %q, ct_score %d; want 2.0.0, 13", version, ctScore)
	}
	if !created.Equal(firstCreated) {
		t.Errorf("created_at changed on resave: %v -> %v, want first upload time kept", firstCreated, created)
	}
	if got, want := playerIDs(t, ctx, d, hash), []uint64{b.SteamID, c.SteamID}; !slices.Equal(got, want) {
		t.Errorf("players after resave = %v, want %v (old ones deleted)", got, want)
	}
}

func TestSaveMatchRollsBackOnError(t *testing.T) {
	d, ctx := migratedTest(t)
	hash := testHash(t, d)

	// Doesn't fit in bigint, so the player insert fails after the match row
	// was already written inside the transaction
	bad := &models.PlayerStats{SteamID: math.MaxUint64, Name: "overflow", Team: "CT"}
	good := &models.PlayerStats{SteamID: 76561198000000021, Name: "good", Team: "T"}

	err := d.SaveMatch(ctx, hash, "1.0.0", testMatch(good, bad))
	if err == nil {
		t.Fatal("SaveMatch succeeded with a steam_id that doesn't fit in bigint")
	}
	// Must fail at the player, after the match row was written; failing
	// earlier wouldn't prove anything about the rollback
	if !strings.Contains(err.Error(), "insert player") {
		t.Fatalf("SaveMatch failed before the player insert: %v", err)
	}

	var matches int
	if err := d.pool.QueryRow(ctx, "SELECT count(*) FROM matches WHERE hash = $1", hash).Scan(&matches); err != nil {
		t.Fatalf("count matches: %v", err)
	}
	if matches != 0 {
		t.Errorf("match row left behind after a failed save, want the whole transaction rolled back")
	}
	if ids := playerIDs(t, ctx, d, hash); len(ids) != 0 {
		t.Errorf("players left behind after a failed save: %v", ids)
	}
}
