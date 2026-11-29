package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"runtime/pprof"
	"strings"
	"text/tabwriter"
	"time"

	"cs2-parser/internal/aggregate"
	"cs2-parser/internal/batch"
	"cs2-parser/internal/models"
	"cs2-parser/internal/parser"
)

// Each parse holds a whole demo's state in memory, so the default stays
// modest even on machines with many cores
var defaultWorkers = min(4, runtime.NumCPU())

func main() {
	// All the work is in run so its defers (profiles, signal handler) run
	// before exiting: os.Exit, like exit() in C, skips them
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}

func run() error {
	workers := flag.Int("workers", defaultWorkers, "how many demos to parse at the same time")
	asJSON := flag.Bool("json", false, "print the aggregated stats as JSON instead of a table")
	cpuProfile := flag.String("cpuprofile", "", "write a CPU profile to `file`")
	memProfile := flag.String("memprofile", "", "write an allocation profile to `file` when done")

	flag.Usage = func() {
		_, _ = fmt.Fprintf(flag.CommandLine.Output(), "Usage: go run ./cmd/cli [flags] <demo.dem | folder>...\n\n")
		_, _ = fmt.Fprintf(flag.CommandLine.Output(), "One demo prints its full stats as JSON. A folder or several demos are\n")
		_, _ = fmt.Fprintf(flag.CommandLine.Output(), "parsed in parallel and printed as per-player totals.\n\nFlags (must come before the paths):\n")
		flag.PrintDefaults()
	}
	flag.Parse()

	if flag.NArg() == 0 {
		flag.Usage()
		return errors.New("no demo or folder given")
	}
	if *workers < 1 {
		return fmt.Errorf("-workers must be at least 1, got %d", *workers)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()

	if *cpuProfile != "" {
		stopCPU, err := startCPUProfile(*cpuProfile)
		if err != nil {
			return err
		}
		defer stopCPU()
	}
	if *memProfile != "" {
		defer writeAllocProfile(*memProfile)
	}

	// A single file keeps the original behaviour: full match JSON on stdout
	if flag.NArg() == 1 {
		if info, err := os.Stat(flag.Arg(0)); err == nil && !info.IsDir() {
			return runSingle(ctx, flag.Arg(0))
		}
	}

	demos, err := collectDemos(flag.Args())
	if err != nil {
		return err
	}
	return runBatch(ctx, demos, *workers, *asJSON)
}

// collectDemos expands the arguments into a list of demo files. Folders
// contribute their .dem files (not recursive), files are taken as given.
// The same file named twice is only parsed once, so it isn't counted twice.
func collectDemos(args []string) ([]string, error) {
	var demos []string
	seen := make(map[string]bool)

	add := func(path string) {
		key := path
		if abs, err := filepath.Abs(path); err == nil {
			key = abs
		}
		if runtime.GOOS == "windows" {
			key = strings.ToLower(key) // Windows paths are case-insensitive
		}
		if !seen[key] {
			seen[key] = true
			demos = append(demos, path)
		}
	}

	for _, arg := range args {
		info, err := os.Stat(arg)
		if err != nil {
			return nil, fmt.Errorf("stat %s: %w", arg, err)
		}

		if !info.IsDir() {
			add(arg)
			continue
		}

		entries, err := os.ReadDir(arg)
		if err != nil {
			return nil, fmt.Errorf("read %s: %w", arg, err)
		}
		// ReadDir returns entries sorted by name, so the order is stable
		for _, e := range entries {
			if e.IsDir() || !strings.EqualFold(filepath.Ext(e.Name()), ".dem") {
				continue
			}
			add(filepath.Join(arg, e.Name()))
		}
	}

	if len(demos) == 0 {
		return nil, fmt.Errorf("no .dem files in %s", strings.Join(args, ", "))
	}
	return demos, nil
}

func runSingle(ctx context.Context, path string) error {
	stats, err := parser.ParseDemo(ctx, path, func(f float64) {
		fmt.Fprintf(os.Stderr, "\rParsing... %3.0f%%", f*100)
	})
	fmt.Fprintln(os.Stderr)
	if err != nil {
		return fmt.Errorf("parse %s: %w", path, err)
	}

	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	return enc.Encode(stats)
}

// matchSummary is one line per demo in the JSON output.
type matchSummary struct {
	File    string           `json:"file"`
	MapName string           `json:"map_name"`
	CT      models.TeamStats `json:"ct"`
	T       models.TeamStats `json:"t"`
	Rounds  int              `json:"rounds"`
}

type batchOutput struct {
	Matches []matchSummary         `json:"matches"`
	Players []*models.PlayerTotals `json:"players"`
}

func runBatch(ctx context.Context, demos []string, workers int, asJSON bool) error {
	workers = min(workers, len(demos))
	fmt.Fprintf(os.Stderr, "Parsing %d demos with %d workers...\n", len(demos), workers)

	start := time.Now()
	results := batch.Run(ctx, demos, workers, parser.ParseDemo, func(done int, r batch.Result) {
		name := filepath.Base(r.Path)
		took := r.Duration.Round(time.Millisecond)

		if r.Err != nil {
			fmt.Fprintf(os.Stderr, "[%d/%d] %s FAILED after %s: %v\n", done, len(demos), name, took, r.Err)
			return
		}
		fmt.Fprintf(os.Stderr, "[%d/%d] %s  %s %d-%d  (%s)\n",
			done, len(demos), name, r.Stats.MapName, r.Stats.CT.Score, r.Stats.T.Score, took)
	})
	wall := time.Since(start)

	var (
		matches   []*models.MatchStats
		summaries []matchSummary
		busy      time.Duration
		failed    int
		skipped   int
	)
	for _, r := range results {
		busy += r.Duration
		switch {
		case r.Skipped:
			skipped++
		case r.Err != nil:
			failed++
		default:
			matches = append(matches, r.Stats)
			summaries = append(summaries, matchSummary{
				File:    filepath.Base(r.Path),
				MapName: r.Stats.MapName,
				CT:      r.Stats.CT,
				T:       r.Stats.T,
				Rounds:  len(r.Stats.Rounds),
			})
		}
	}

	// Sum of per-demo times vs wall time: how much the workers overlapped.
	// With -workers 1 it's ~1x, that's the sequential baseline
	speedup := 0.0
	if wall > 0 {
		speedup = busy.Seconds() / wall.Seconds()
	}
	fmt.Fprintf(os.Stderr, "\nParsed %d/%d demos in %s (parse time summed: %s, speedup x%.2f)",
		len(matches), len(demos), wall.Round(time.Millisecond), busy.Round(time.Millisecond), speedup)
	if failed > 0 {
		fmt.Fprintf(os.Stderr, ", %d failed", failed)
	}
	if skipped > 0 {
		fmt.Fprintf(os.Stderr, ", %d skipped", skipped)
	}
	fmt.Fprintln(os.Stderr)

	if ctx.Err() != nil {
		return errors.New("interrupted")
	}
	if len(matches) == 0 {
		return errors.New("no demo could be parsed")
	}

	players := aggregate.Players(matches)

	if asJSON {
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		if err := enc.Encode(batchOutput{Matches: summaries, Players: players}); err != nil {
			return err
		}
	} else {
		fmt.Println()
		if err := printPlayers(players); err != nil {
			return err
		}
	}

	if failed > 0 {
		// The totals above are still printed, but a script should notice
		return fmt.Errorf("%d of %d demos failed", failed, len(demos))
	}
	return nil
}

func printPlayers(players []*models.PlayerTotals) error {
	w := tabwriter.NewWriter(os.Stdout, 0, 0, 2, ' ', tabwriter.AlignRight)
	if _, err := fmt.Fprintln(w, "PLAYER\tMAPS\tRNDS\tK\tD\tA\tK/D\tADR\tHS%\tOPEN K-D\tUTIL DMG\tFLASHED\t"); err != nil {
		return err
	}
	for _, p := range players {
		if _, err := fmt.Fprintf(w, "%s\t%d\t%d\t%d\t%d\t%d\t%.2f\t%.1f\t%d\t%d-%d\t%d\t%d\t\n",
			p.Name, p.Matches, p.Rounds, p.Kills, p.Deaths, p.Assists,
			p.KD, p.ADR, p.HeadshotPercentage,
			p.OpeningKills, p.OpeningDeaths, p.UtilityDamage, p.EnemiesFlashed); err != nil {
			return err
		}
	}
	return w.Flush()
}

// startCPUProfile starts sampling the CPU into path. The returned function
// stops sampling and closes the file; until it runs the profile is incomplete.
func startCPUProfile(path string) (func(), error) {
	f, err := os.Create(path)
	if err != nil {
		return nil, fmt.Errorf("create cpu profile: %w", err)
	}
	if err := pprof.StartCPUProfile(f); err != nil {
		_ = f.Close()
		return nil, fmt.Errorf("start cpu profile: %w", err)
	}

	return func() {
		pprof.StopCPUProfile()
		if err := f.Close(); err != nil {
			fmt.Fprintln(os.Stderr, "close cpu profile:", err)
		}
	}, nil
}

// writeAllocProfile writes every allocation made since the program started
// (not just what is still alive), which is what matters for a parser that
// churns through gigabytes of demo data.
func writeAllocProfile(path string) {
	f, err := os.Create(path)
	if err != nil {
		fmt.Fprintln(os.Stderr, "create mem profile:", err)
		return
	}
	defer func() { _ = f.Close() }()

	if err := pprof.Lookup("allocs").WriteTo(f, 0); err != nil {
		fmt.Fprintln(os.Stderr, "write mem profile:", err)
	}
}
