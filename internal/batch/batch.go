// Package batch parses many demos concurrently, with a cap on how many
// parses run at the same time.
package batch

import (
	"context"
	"fmt"
	"sync"
	"time"

	"cs2-parser/internal/models"

	"golang.org/x/sync/errgroup"
)

// ParseFunc parses one demo. parser.ParseDemo satisfies it.
type ParseFunc func(ctx context.Context, path string, onProgress func(float64)) (*models.MatchStats, error)

// Result is the outcome of one demo. Exactly one of Stats and Err is set.
type Result struct {
	Path     string
	Stats    *models.MatchStats
	Err      error
	Duration time.Duration

	// Skipped is true when ctx was cancelled before this demo got a worker,
	// so it was never parsed. Err is ctx's error in that case.
	Skipped bool
}

// Run parses every path with at most workers parses in flight. A demo that
// fails doesn't stop the others: its error is kept in its Result.
//
// Results are in the same order as paths. Once ctx is cancelled, running
// parses abort and the remaining demos are skipped.
//
// onDone, if not nil, is called after each parsed (not skipped) demo with
// how many have finished so far. Calls never overlap, so it can print or
// update state without locking.
func Run(ctx context.Context, paths []string, workers int, parse ParseFunc, onDone func(done int, r Result)) []Result {
	workers = max(workers, 1)

	// Each goroutine writes only its own index, and Wait happens before we
	// read: no mutex needed for the slice itself
	results := make([]Result, len(paths))

	var (
		mu   sync.Mutex
		done int
	)

	// Plain Group instead of WithContext: WithContext cancels everyone on the
	// first error, but one corrupt demo shouldn't abort the batch. Goroutines
	// always return nil, the group is only used for SetLimit + Wait
	var g errgroup.Group
	g.SetLimit(workers)

	for i, path := range paths {
		// Blocks while all workers are busy
		g.Go(func() error {
			if err := ctx.Err(); err != nil {
				results[i] = Result{Path: path, Err: err, Skipped: true}
				return nil
			}

			r := parseOne(ctx, path, parse)
			results[i] = r

			if onDone != nil {
				mu.Lock()
				done++
				onDone(done, r)
				mu.Unlock()
			}
			return nil
		})
	}

	_ = g.Wait()
	return results
}

// parseOne times a single parse and turns a panic into an error: a panic in
// a goroutine would otherwise crash the whole process, not just this demo.
func parseOne(ctx context.Context, path string, parse ParseFunc) (r Result) {
	r.Path = path
	start := time.Now()

	defer func() {
		r.Duration = time.Since(start)
		if p := recover(); p != nil {
			r.Stats = nil
			r.Err = fmt.Errorf("parser panicked: %v", p)
		}
	}()

	r.Stats, r.Err = parse(ctx, path, nil)
	return r
}
