package db

import (
	"context"
	"os"
	"testing"
	"time"
)

// Tests that need a real Postgres run only when CS2_TEST_DATABASE_URL is set,
// so `go test ./...` and CI stay green without a database. A dedicated
// variable (not DATABASE_URL) so tests never hit a database by accident.
func testURL(t *testing.T) string {
	t.Helper()
	url := os.Getenv("CS2_TEST_DATABASE_URL")
	if url == "" {
		t.Skip("CS2_TEST_DATABASE_URL not set")
	}
	return url
}

func openTest(t *testing.T) *DB {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	d, err := Open(ctx, testURL(t))
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(d.Close)
	return d
}

func TestOpenInvalidURL(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	if d, err := Open(ctx, "not a url ://"); err == nil {
		d.Close()
		t.Fatal("Open accepted an invalid URL")
	}
}

func TestOpenUnreachable(t *testing.T) {
	// Port 1 is never Postgres: Open must fail at Ping instead of returning
	// a pool that only breaks on first use
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	start := time.Now()
	d, err := Open(ctx, "postgres://user:pass@127.0.0.1:1/db?sslmode=disable&connect_timeout=2")
	if err == nil {
		d.Close()
		t.Fatal("Open succeeded against an unreachable server")
	}
	if elapsed := time.Since(start); elapsed > 5*time.Second {
		t.Errorf("Open took %v, should give up within the context timeout", elapsed)
	}
}

func TestEmbeddedMigrations(t *testing.T) {
	// Catches a broken //go:embed pattern or a file outside migrations/
	entries, err := migrations.ReadDir("migrations")
	if err != nil {
		t.Fatalf("read embedded migrations: %v", err)
	}
	if len(entries) == 0 {
		t.Fatal("no migrations embedded")
	}
	if entries[0].Name() != "00001_init.sql" {
		t.Errorf("first migration = %q, want 00001_init.sql", entries[0].Name())
	}
}

func TestMigrateCreatesTablesAndIsIdempotent(t *testing.T) {
	d := openTest(t)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	if _, err := d.Migrate(ctx); err != nil {
		t.Fatalf("first Migrate: %v", err)
	}

	// Already applied: a second run must be a no-op
	n, err := d.Migrate(ctx)
	if err != nil {
		t.Fatalf("second Migrate: %v", err)
	}
	if n != 0 {
		t.Errorf("second Migrate applied %d migrations, want 0", n)
	}

	for _, table := range []string{"matches", "match_players"} {
		var exists bool
		err := d.pool.QueryRow(ctx,
			`SELECT EXISTS (SELECT 1 FROM information_schema.tables
			 WHERE table_schema = 'public' AND table_name = $1)`, table).Scan(&exists)
		if err != nil {
			t.Fatalf("check table %s: %v", table, err)
		}
		if !exists {
			t.Errorf("table %s missing after Migrate", table)
		}
	}
}
