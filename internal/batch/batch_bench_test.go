package batch

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"testing"

	"cs2-parser/internal/parser"
)

// BenchmarkRun parses a folder of real demos with different worker counts,
// so sequential (workers=1) and parallel runs can be compared directly.
// It needs real demos, so it's skipped unless CS2_BENCH_DEMOS points at a folder:
//
//	CS2_BENCH_DEMOS=../../demos go test ./internal/batch -run '^$' -bench . -benchtime 1x
func BenchmarkRun(b *testing.B) {
	dir := os.Getenv("CS2_BENCH_DEMOS")
	if dir == "" {
		b.Skip("set CS2_BENCH_DEMOS to a folder with .dem files")
	}

	demos, err := filepath.Glob(filepath.Join(dir, "*.dem"))
	if err != nil {
		b.Fatal(err)
	}
	if len(demos) == 0 {
		b.Fatalf("no .dem files in %s", dir)
	}

	counts := []int{1, 2, 4, runtime.NumCPU()}
	slices.Sort(counts)
	counts = slices.Compact(counts)

	for _, workers := range counts {
		b.Run(fmt.Sprintf("workers=%d", workers), func(b *testing.B) {
			iterations := 0
			for b.Loop() {
				iterations++
				for _, r := range Run(context.Background(), demos, workers, parser.ParseDemo, nil) {
					if r.Err != nil {
						b.Fatalf("%s: %v", r.Path, r.Err)
					}
				}
			}
			parsed := float64(len(demos) * iterations)
			b.ReportMetric(parsed/b.Elapsed().Seconds(), "demos/s")
		})
	}
}
