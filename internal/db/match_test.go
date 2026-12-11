package db

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"math"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"cs2-parser/internal/aggregate"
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

func TestListMatchesNewestFirstWithPaging(t *testing.T) {
	d, ctx := migratedTest(t)

	// Fixed dates far in the future, so these three are the newest rows even
	// in a dev database that already holds real matches
	dates := []string{"2100-01-01", "2100-01-03", "2100-01-02"}
	hashes := make([]string, len(dates))
	for i, date := range dates {
		hashes[i] = testHash(t, d)
		ms := testMatch()
		ms.MapName = "de_test_" + date
		if err := d.SaveMatch(ctx, hashes[i], "1.0.0", ms); err != nil {
			t.Fatalf("SaveMatch: %v", err)
		}
		if _, err := d.pool.Exec(ctx, "UPDATE matches SET created_at = $1 WHERE hash = $2", date, hashes[i]); err != nil {
			t.Fatalf("set created_at: %v", err)
		}
	}

	first, err := d.ListMatches(ctx, 2, 0)
	if err != nil {
		t.Fatalf("ListMatches: %v", err)
	}
	if len(first) != 2 || first[0].Hash != hashes[1] || first[1].Hash != hashes[2] {
		t.Fatalf("first page = %v, want the 01-03 and 01-02 matches, newest first", summaryHashes(first))
	}

	m := first[0]
	if m.MapName != "de_test_2100-01-03" || m.CT != (models.TeamStats{Name: "Team A", Score: 2}) ||
		m.T != (models.TeamStats{Name: "Team B", Score: 1}) || m.Rounds != 3 {
		t.Errorf("summary = %+v, every column must land in its own field", m)
	}
	if want := time.Date(2100, 1, 3, 0, 0, 0, 0, time.UTC); !m.CreatedAt.Equal(want) {
		t.Errorf("created_at = %v, want %v", m.CreatedAt, want)
	}

	second, err := d.ListMatches(ctx, 1, 2)
	if err != nil {
		t.Fatalf("ListMatches page 2: %v", err)
	}
	if len(second) != 1 || second[0].Hash != hashes[0] {
		t.Errorf("offset 2 = %v, want the 01-01 match", summaryHashes(second))
	}
}

func TestListMatchesPastTheEndIsEmptyNotNil(t *testing.T) {
	d, ctx := migratedTest(t)

	got, err := d.ListMatches(ctx, 10, math.MaxInt32)
	if err != nil {
		t.Fatalf("ListMatches: %v", err)
	}
	// nil would be sent as "matches": null and break the frontend
	if got == nil || len(got) != 0 {
		t.Errorf("ListMatches past the end = %#v, want an empty non-nil slice", got)
	}
}

func TestGetMatchRoundTrip(t *testing.T) {
	d, ctx := migratedTest(t)
	hash := testHash(t, d)

	p := &models.PlayerStats{
		SteamID: 76561198000000031, Name: "p", Team: "CT", RoundsPlayed: 3, Kills: 2,
		ADR: 81.5, Rating: 1.12, Clutches: [5]int{1}, ChatMessages: []string{"gg"},
	}
	want := testMatch(p)
	want.Rounds[0].Winner = "CT"
	want.Rounds[0].Players = []models.RoundPlayer{{SteamID: p.SteamID, Team: "CT", Survived: true}}
	want.Rounds[0].Kills = []models.Kill{{Time: 12.5, Killer: p.SteamID, KillerTeam: "CT", Victim: 1, VictimTeam: "T", Headshot: true, Weapon: "AK-47"}}

	if err := d.SaveMatch(ctx, hash, "1.0.0", want); err != nil {
		t.Fatalf("SaveMatch: %v", err)
	}

	got, err := d.GetMatch(ctx, hash)
	if err != nil {
		t.Fatalf("GetMatch: %v", err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("GetMatch returned a different match than was saved\n got %+v\nwant %+v", got, want)
	}
}

func TestGetMatchNotFound(t *testing.T) {
	d, ctx := migratedTest(t)

	_, err := d.GetMatch(ctx, strings.Repeat("0", 64))
	if !errors.Is(err, ErrNotFound) {
		t.Errorf("GetMatch(unknown) error = %v, want ErrNotFound", err)
	}
}

func summaryHashes(ms []models.MatchSummary) []string {
	out := make([]string, len(ms))
	for i, m := range ms {
		out[i] = m.Hash[:8]
	}
	return out
}

func TestGetPlayerTotalsMatchesAggregate(t *testing.T) {
	d, ctx := migratedTest(t)

	const id = 76561198000000041
	older := testMatch(
		&models.PlayerStats{
			SteamID: id, Name: "old name", Team: "CT", RoundsPlayed: 3,
			Kills: 4, Deaths: 2, Assists: 1, TotalDamage: 310, Headshots: 2,
			UtilityDamage: 12, EnemiesFlashed: 3, OpeningKills: 1, OpeningDeaths: 1,
			Rounds1K: 1, Rounds2K: 1, Rounds3K: 0, Rounds4K: 0, Rounds5K: 0,
			TradeKills: 1, TradedDeaths: 0, KASTRounds: 2,
			Clutches: [5]int{1, 1, 0, 0, 0}, ClutchesWon: [5]int{1, 0, 0, 0, 0},
			Rating: 1.5,
		},
		// Someone else in the same match: must not leak into the sums
		&models.PlayerStats{SteamID: 76561198000000042, Name: "other", Team: "T", RoundsPlayed: 3, Kills: 9},
	)
	newer := testMatch(&models.PlayerStats{
		SteamID: id, Name: "new name", Team: "T", RoundsPlayed: 2,
		Kills: 1, Deaths: 2, Assists: 0, TotalDamage: 95, Headshots: 1,
		UtilityDamage: 0, EnemiesFlashed: 1, OpeningKills: 0, OpeningDeaths: 1,
		Rounds1K: 1, TradeKills: 0, TradedDeaths: 1, KASTRounds: 1,
		Clutches: [5]int{0, 0, 0, 0, 1}, ClutchesWon: [5]int{0, 0, 0, 0, 1},
		Rating: 0.6,
	})

	// The newer match is saved first: the name must follow created_at, not
	// insertion order
	for _, m := range []struct {
		ms   *models.MatchStats
		date string
	}{{newer, "2100-02-02"}, {older, "2100-02-01"}} {
		hash := testHash(t, d)
		if err := d.SaveMatch(ctx, hash, "1.0.0", m.ms); err != nil {
			t.Fatalf("SaveMatch: %v", err)
		}
		if _, err := d.pool.Exec(ctx, "UPDATE matches SET created_at = $1 WHERE hash = $2", m.date, hash); err != nil {
			t.Fatalf("set created_at: %v", err)
		}
	}

	got, err := d.GetPlayerTotals(ctx, id)
	if err != nil {
		t.Fatalf("GetPlayerTotals: %v", err)
	}

	// aggregate.Players keeps the name of the last match in the slice, so
	// oldest first gives the same "newest name wins" rule
	var want *models.PlayerTotals
	for _, p := range aggregate.Players([]*models.MatchStats{older, newer}) {
		if p.SteamID == id {
			want = p
		}
	}
	if want == nil {
		t.Fatal("aggregate.Players didn't return the player")
	}

	if !reflect.DeepEqual(got, want) {
		t.Errorf("DB totals differ from aggregate.Players on the same matches\n got %+v\nwant %+v", got, want)
	}
	// Spelled out too, so a failure says what broke without diffing structs
	if got.Name != "new name" || got.Matches != 2 || got.Rounds != 5 || got.Kills != 5 {
		t.Errorf("name %q, matches %d, rounds %d, kills %d; want \"new name\", 2, 5, 5",
			got.Name, got.Matches, got.Rounds, got.Kills)
	}
	if got.Clutches != [5]int{1, 1, 0, 0, 1} || got.ClutchesWon != [5]int{1, 0, 0, 0, 1} {
		t.Errorf("clutches %v won %v, want [1 1 0 0 1] [1 0 0 0 1]", got.Clutches, got.ClutchesWon)
	}
	if got.Rating == 0 || got.ADR != 81 {
		t.Errorf("rating %v, ADR %v: ratios must be recomputed from the sums (ADR 405/5 = 81)", got.Rating, got.ADR)
	}
}

func TestGetPlayerTotalsNotFound(t *testing.T) {
	d, ctx := migratedTest(t)

	// No real SteamID64 is this small
	_, err := d.GetPlayerTotals(ctx, 12345)
	if !errors.Is(err, ErrNotFound) {
		t.Errorf("GetPlayerTotals(unknown) error = %v, want ErrNotFound", err)
	}
}

func TestListPlayerMatchesNewestFirstWithOwnLine(t *testing.T) {
	d, ctx := migratedTest(t)

	const id = 76561198000000051
	older := &models.PlayerStats{SteamID: id, Name: "p", Team: "CT", RoundsPlayed: 3, Kills: 7, ADR: 99.7, KAST: 67, Rating: 1.4}
	newer := &models.PlayerStats{SteamID: id, Name: "p", Team: "T", RoundsPlayed: 3, Kills: 1, ADR: 20.3, KAST: 33, Rating: 0.5}
	stranger := &models.PlayerStats{SteamID: 76561198000000052, Name: "x", Team: "CT"}

	hashes := map[string]string{}
	for _, m := range []struct {
		name string
		ms   *models.MatchStats
		date string
	}{
		{"older", testMatch(older, stranger), "2100-03-01"},
		{"newer", testMatch(newer), "2100-03-02"},
		{"without him", testMatch(stranger), "2100-03-03"},
	} {
		hash := testHash(t, d)
		hashes[m.name] = hash
		if err := d.SaveMatch(ctx, hash, "1.0.0", m.ms); err != nil {
			t.Fatalf("SaveMatch %s: %v", m.name, err)
		}
		if _, err := d.pool.Exec(ctx, "UPDATE matches SET created_at = $1 WHERE hash = $2", m.date, hash); err != nil {
			t.Fatalf("set created_at: %v", err)
		}
	}

	got, err := d.ListPlayerMatches(ctx, id, 10, 0)
	if err != nil {
		t.Fatalf("ListPlayerMatches: %v", err)
	}
	if len(got) != 2 || got[0].Hash != hashes["newer"] || got[1].Hash != hashes["older"] {
		t.Fatalf("matches = %d, want his 2 matches newest first (and not the one without him)", len(got))
	}

	// His line must be the one from that match's JSON, untouched
	if !reflect.DeepEqual(got[0].Player, newer) || !reflect.DeepEqual(got[1].Player, older) {
		t.Errorf("player lines =\n %+v\n %+v\nwant the saved PlayerStats of each match", got[0].Player, got[1].Player)
	}
	if got[0].MapName != "de_train" || got[0].Rounds != 3 || got[0].CT.Score != 2 {
		t.Errorf("summary = %+v, want the match summary next to his line", got[0].MatchSummary)
	}

	page2, err := d.ListPlayerMatches(ctx, id, 1, 1)
	if err != nil {
		t.Fatalf("ListPlayerMatches page 2: %v", err)
	}
	if len(page2) != 1 || page2[0].Hash != hashes["older"] {
		t.Errorf("limit 1 offset 1 = %d matches, want only the older one", len(page2))
	}
}

func TestListPlayerMatchesUnknownPlayerIsEmptyNotNil(t *testing.T) {
	d, ctx := migratedTest(t)

	got, err := d.ListPlayerMatches(ctx, 12345, 10, 0)
	if err != nil {
		t.Fatalf("ListPlayerMatches: %v", err)
	}
	if got == nil || len(got) != 0 {
		t.Errorf("unknown player = %#v, want an empty non-nil slice", got)
	}
}
