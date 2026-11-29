package batch

import (
	"context"
	"errors"
	"fmt"
	"sync/atomic"
	"testing"
	"time"

	"cs2-parser/internal/models"
)

func paths(n int) []string {
	p := make([]string, n)
	for i := range p {
		p[i] = fmt.Sprintf("demo%d.dem", i)
	}
	return p
}

func TestRunKeepsOrderAndIsolatesErrors(t *testing.T) {
	errBad := errors.New("corrupt demo")

	parse := func(_ context.Context, path string, _ func(float64)) (*models.MatchStats, error) {
		if path == "demo2.dem" {
			return nil, errBad
		}
		// Finish in reverse order so a result written to the wrong slot would show
		idx := int(path[len("demo")] - '0')
		time.Sleep(time.Duration(5-idx) * 3 * time.Millisecond)
		return &models.MatchStats{MapName: path}, nil
	}

	calls := 0
	results := Run(context.Background(), paths(5), 3, parse, func(done int, _ Result) {
		calls++
		if done != calls {
			t.Errorf("done = %d on call %d", done, calls)
		}
	})

	if calls != 5 {
		t.Errorf("onDone called %d times, want 5", calls)
	}
	for i, r := range results {
		want := fmt.Sprintf("demo%d.dem", i)
		if r.Path != want {
			t.Errorf("results[%d].Path = %s, want %s", i, r.Path, want)
		}
		if i == 2 {
			if !errors.Is(r.Err, errBad) || r.Stats != nil {
				t.Errorf("results[2] = %+v, want errBad", r)
			}
			continue
		}
		if r.Err != nil || r.Stats == nil || r.Stats.MapName != want {
			t.Errorf("results[%d] = %+v, want stats for %s", i, r, want)
		}
	}
}

func TestRunRespectsWorkerLimit(t *testing.T) {
	const workers = 3
	var running, peak atomic.Int32

	parse := func(context.Context, string, func(float64)) (*models.MatchStats, error) {
		n := running.Add(1)
		for {
			p := peak.Load()
			if n <= p || peak.CompareAndSwap(p, n) {
				break
			}
		}
		time.Sleep(5 * time.Millisecond)
		running.Add(-1)
		return &models.MatchStats{}, nil
	}

	Run(context.Background(), paths(12), workers, parse, nil)

	if got := peak.Load(); got > workers {
		t.Errorf("peak concurrency = %d, want at most %d", got, workers)
	}
	if got := peak.Load(); got < 2 {
		t.Errorf("peak concurrency = %d, demos never ran in parallel", got)
	}
}

func TestRunSkipsAfterCancel(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())

	parse := func(ctx context.Context, path string, _ func(float64)) (*models.MatchStats, error) {
		if path == "demo0.dem" {
			cancel()
		}
		return &models.MatchStats{}, ctx.Err()
	}

	// One worker: demo0 cancels, every later demo must be skipped, not parsed
	results := Run(ctx, paths(4), 1, parse, nil)

	if results[0].Skipped {
		t.Error("demo0 was started, it shouldn't be marked skipped")
	}
	for _, r := range results[1:] {
		if !r.Skipped || !errors.Is(r.Err, context.Canceled) {
			t.Errorf("%s = %+v, want skipped with context.Canceled", r.Path, r)
		}
	}
}

func TestRunRecoversPanic(t *testing.T) {
	parse := func(_ context.Context, path string, _ func(float64)) (*models.MatchStats, error) {
		if path == "demo1.dem" {
			panic("boom")
		}
		return &models.MatchStats{}, nil
	}

	results := Run(context.Background(), paths(3), 2, parse, nil)

	if results[1].Err == nil || results[1].Stats != nil {
		t.Errorf("panicking demo = %+v, want an error", results[1])
	}
	if results[0].Err != nil || results[2].Err != nil {
		t.Error("a panic in one demo affected the others")
	}
}

func TestRunZeroWorkersStillRuns(t *testing.T) {
	parse := func(context.Context, string, func(float64)) (*models.MatchStats, error) {
		return &models.MatchStats{}, nil
	}

	results := Run(context.Background(), paths(2), 0, parse, nil)
	for _, r := range results {
		if r.Err != nil {
			t.Errorf("%s: %v", r.Path, r.Err)
		}
	}
}
