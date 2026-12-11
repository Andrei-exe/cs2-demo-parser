package main

import (
	"context"
	"errors"
	"flag"
	"log"
	"math"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"cs2-parser/internal/db"
	"cs2-parser/internal/jobs"
	"cs2-parser/internal/models"
	parser "cs2-parser/internal/parser"
	"cs2-parser/internal/storage"

	fiber "github.com/gofiber/fiber/v3"
	cors "github.com/gofiber/fiber/v3/middleware/cors"
	"github.com/gofiber/fiber/v3/middleware/sse"
)

func main() {
	workers := flag.Int("workers", 2, "number of parallel parse workers")
	queueSize := flag.Int("queue", 10, "max jobs waiting in queue")
	timeout := flag.Duration("timeout", 2*time.Minute, "max time per parse")
	shutdownTimeout := flag.Duration("shutdown-timeout", 30*time.Second, "max time to wait for running jobs on shutdown")
	jobTTL := flag.Duration("job-ttl", 30*time.Minute, "how long finished jobs are kept in memory")
	storageDir := flag.String("storage", "./storage", "where demos and cached results are kept")
	dbURL := flag.String("db", "", "Postgres URL (default: $DATABASE_URL; empty = no database)")
	flag.Parse()

	if *dbURL == "" {
		*dbURL = os.Getenv("DATABASE_URL")
	}

	st, err := storage.New(*storageDir, parser.Version)
	if err != nil {
		log.Fatalf("Couldn't init storage: %v", err)
	}
	if err := st.ClearTmp(); err != nil {
		log.Fatalf("Couldn't clear storage tmp: %v", err)
	}

	var database *db.DB
	if *dbURL != "" {
		openCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		database, err = db.Open(openCtx, *dbURL)
		cancel()
		if err != nil {
			log.Fatalf("Couldn't connect to Postgres: %v", err)
		}
		defer database.Close()
		log.Println("Connected to Postgres")

		migCtx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		n, err := database.Migrate(migCtx)
		cancel()
		if err != nil {
			log.Fatalf("Couldn't migrate database: %v", err)
		}
		log.Printf("database schema up to date (%d migrations applied)", n)
	} else {
		log.Println("no database configured, results are only cached on disk")
	}

	saveToDB := func(hash string, res *models.MatchStats) {
		if database == nil || hash == "" {
			return
		}
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()

		// A DB failure is logged, the job still succeeds from the disk cache
		if err := database.SaveMatch(ctx, hash, parser.Version, res); err != nil {
			log.Printf("Couldn't save match %s to database: %v", hash, err)
		}
	}

	store := jobs.NewStore()

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	store.StartJanitor(ctx, *jobTTL, min(*jobTTL, time.Minute))
	context.AfterFunc(ctx, stop)

	workCtx, abortWork := context.WithCancel(context.Background())
	defer abortWork()

	pool := jobs.NewPool(store, parser.ParseDemo, *workers, *queueSize, *timeout)
	// Runs before the job is marked done: once the hash is released from
	// in-flight, the result is already on disk for the next upload
	pool.OnSuccess = func(job jobs.Job, res *models.MatchStats) {
		if job.Hash == "" {
			return
		}
		if err := st.SaveResult(job.Hash, res); err != nil {
			log.Printf("Couldn't cache result for %s: %v", job.Hash, err)
		}
		saveToDB(job.Hash, res)
	}
	pool.Start(workCtx)

	app := fiber.New(fiber.Config{
		BodyLimit: 500 * 1024 * 1024,
	})
	app.Use(cors.New())

	app.Post("/api/upload", func(c fiber.Ctx) error {
		file, err := c.FormFile("demo")
		if err != nil {
			return c.Status(400).JSON(fiber.Map{"error": "No file selected"})
		}

		if !strings.EqualFold(filepath.Ext(file.Filename), ".dem") {
			return c.Status(400).JSON(fiber.Map{"error": "Only .dem files are accepted"})
		}

		src, err := file.Open()
		if err != nil {
			return c.Status(500).JSON(fiber.Map{"error": "Couldn't read uploaded demo"})
		}
		defer func() { _ = src.Close() }()

		// One pass over the data: written to disk and hashed at the same time
		hash, err := st.SaveDemo(src)
		if err != nil {
			log.Printf("save demo: %v", err)
			return c.Status(500).JSON(fiber.Map{"error": "Couldn't save demo locally"})
		}

		// Claim the hash first and only then look in the cache. The pool writes
		// the result before releasing the hash, so there is no moment where a
		// finished demo is neither in-flight nor cached
		job, created := store.CreateOrGet(hash, st.DemoPath(hash))
		if !created {
			// Same demo is already queued or being parsed: follow that job
			return c.Status(fiber.StatusAccepted).JSON(fiber.Map{"job_id": job.ID})
		}

		res, err := st.LoadResult(hash)
		if err == nil {
			saveToDB(hash, res) // Fills the DB with results cached before it existed
			store.SetCached(job.ID, res)
			log.Printf("job %s served from cache (%s)", job.ID, hash)
			return c.Status(fiber.StatusAccepted).JSON(fiber.Map{"job_id": job.ID, "cached": true})
		}
		if !errors.Is(err, storage.ErrNotFound) {
			// Corrupt or unreadable cache entry: parse again, the new result overwrites it
			log.Printf("cached result for %s unusable, parsing again: %v", hash, err)
		}

		if err := pool.Submit(job.ID); err != nil {
			// The demo stays in storage: it's content-addressed, a retry reuses it
			store.Delete(job.ID)

			if errors.Is(err, jobs.ErrShuttingDown) {
				return c.Status(503).JSON(fiber.Map{"error": "Server is shutting down"})
			}

			c.Set("Retry-After", "10")
			return c.Status(503).JSON(fiber.Map{"error": "Server is busy, try again in a few seconds"})
		}

		return c.Status(fiber.StatusAccepted).JSON(fiber.Map{"job_id": job.ID})
	})

	app.Get("/api/jobs/:id", func(c fiber.Ctx) error {
		id := c.Params("id")
		job, ok := store.Get(id)
		if !ok {
			return c.Status(404).JSON(fiber.Map{"error": "Job not found"})
		}

		return c.JSON(job)
	})

	app.Get("/api/jobs/:id/events", func(c fiber.Ctx) error {
		if _, ok := store.Get(c.Params("id")); !ok {
			return c.Status(404).JSON(fiber.Map{"error": "Job not found"})
		}
		return c.Next()
	}, sse.New(sse.Config{
		Handler: func(c fiber.Ctx, stream *sse.Stream) error {
			id := strings.Clone(c.Params("id"))
			updates, unsubscribe, ok := store.Subscribe(id)
			if !ok {
				return nil
			}
			defer unsubscribe()

			send := func() (bool, error) {
				job, _ := store.Get(id)

				var err error
				switch job.Status {
				case jobs.StatusDone:
					err = stream.Event(sse.Event{Name: "done", Data: job})
				case jobs.StatusFailed:
					err = stream.Event(sse.Event{Name: "failed", Data: fiber.Map{"error": job.Error}})
				default:
					err = stream.Event(sse.Event{Name: "progress", Data: fiber.Map{"status": job.Status, "progress": job.Progress}})
				}

				return job.Status.IsFinal(), err
			}

			if done, err := send(); done || err != nil {
				return err
			}

			for {
				select {
				case <-updates:
					if done, err := send(); done || err != nil {
						return err
					}
				case <-stream.Done():
					return stream.Err()
				case <-ctx.Done():
					return nil
				}
			}
		},
	}))

	app.Get("/api/matches", func(c fiber.Ctx) error {
		if database == nil {
			return c.Status(503).JSON(fiber.Map{"error": "Database not configured"})
		}

		limit, offset := pageParams(c)

		dbCtx, cancel := context.WithTimeout(c.Context(), 5*time.Second)
		defer cancel()

		matches, err := database.ListMatches(dbCtx, limit, offset)
		if err != nil {
			log.Printf("list matches: %v", err)
			return c.Status(500).JSON(fiber.Map{"error": "Couldn't load matches"})
		}

		return c.JSON(fiber.Map{"matches": matches})
	})

	app.Get("/api/matches/:hash", func(c fiber.Ctx) error {
		if database == nil {
			return c.Status(503).JSON(fiber.Map{"error": "Database not configured"})
		}

		dbCtx, cancel := context.WithTimeout(c.Context(), 5*time.Second)
		defer cancel()

		ms, err := database.GetMatch(dbCtx, c.Params("hash"))
		if errors.Is(err, db.ErrNotFound) {
			return c.Status(404).JSON(fiber.Map{"error": "Match not found"})
		} else if err != nil {
			log.Printf("get match: %v", err)
			return c.Status(500).JSON(fiber.Map{"error": "Couldn't load match"})
		}

		return c.JSON(ms)
	})

	app.Get("/api/players/:steamid", func(c fiber.Ctx) error {
		if database == nil {
			return c.Status(503).JSON(fiber.Map{"error": "Database not configured"})
		}

		steamID, ok := parseSteamID(c)
		if !ok {
			return c.Status(400).JSON(fiber.Map{"error": "Invalid Steam ID"})
		}

		dbCtx, cancel := context.WithTimeout(c.Context(), 5*time.Second)
		defer cancel()

		totals, err := database.GetPlayerTotals(dbCtx, steamID)
		if errors.Is(err, db.ErrNotFound) {
			return c.Status(404).JSON(fiber.Map{"error": "Player not found"})
		} else if err != nil {
			log.Printf("get player %d: %v", steamID, err)
			return c.Status(500).JSON(fiber.Map{"error": "Couldn't load player"})
		}

		return c.JSON(totals)
	})

	// An unknown player gets an empty list: the profile route above is the
	// one that answers 404
	app.Get("/api/players/:steamid/matches", func(c fiber.Ctx) error {
		if database == nil {
			return c.Status(503).JSON(fiber.Map{"error": "Database not configured"})
		}

		steamID, ok := parseSteamID(c)
		if !ok {
			return c.Status(400).JSON(fiber.Map{"error": "Invalid Steam ID"})
		}
		limit, offset := pageParams(c)

		dbCtx, cancel := context.WithTimeout(c.Context(), 5*time.Second)
		defer cancel()

		matches, err := database.ListPlayerMatches(dbCtx, steamID, limit, offset)
		if err != nil {
			log.Printf("list matches of player %d: %v", steamID, err)
			return c.Status(500).JSON(fiber.Map{"error": "Couldn't load player matches"})
		}

		return c.JSON(fiber.Map{"matches": matches})
	})

	if err := app.Listen(":3000", fiber.ListenConfig{
		GracefulContext: ctx,
		ShutdownTimeout: 10 * time.Second,
	}); err != nil {
		log.Printf("server error: %v", err)
	}

	log.Println("HTTP stopped, waiting for running jobs...")
	shCtx, cancel := context.WithTimeout(context.Background(), *shutdownTimeout)
	defer cancel()

	if err := pool.Shutdown(shCtx); err != nil {
		log.Println("jobs didn't finish in time, aborting them")
		abortWork()
		pool.Wait()
	}
	log.Println("bye")
}

// parseSteamID reads the :steamid route param. It's checked before touching
// the DB: "abc" would otherwise reach Postgres as text for a bigint column and
// come back as a 500. 0 is "no player" (bots), and anything past MaxInt64
// can't be stored in bigint anyway.
func parseSteamID(c fiber.Ctx) (uint64, bool) {
	steamID, err := strconv.ParseUint(c.Params("steamid"), 10, 64)
	if err != nil || steamID == 0 || steamID > math.MaxInt64 {
		return 0, false
	}
	return steamID, true
}

// pageParams reads ?limit= and ?offset= for list routes. Missing or
// non-numeric values fall back to the defaults; limit is capped so one
// request can't ask for the whole table.
func pageParams(c fiber.Ctx) (limit, offset int) {
	limit = min(max(fiber.Query[int](c, "limit", 20), 1), 100)
	offset = max(fiber.Query[int](c, "offset", 0), 0)
	return limit, offset
}
