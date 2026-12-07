#!/bin/sh
# load.sh - bounded load test for the go-conftext library and cft CLI.
#
# This is not a server, so there is no image and no port. The script builds
# ./cmd/cft once inside a golang container (no host Go toolchain), generates a
# large .cft document, then drives concurrent Parse/Serialize load through a
# stdlib-only Go generator run in the same container. No network, no module
# downloads.
#
# Scenarios: fmt (Parse+Serialize round-trip) and check (Parse only).
# Tune with DURATION and WORKERS in the environment.
#
#   DURATION=5 WORKERS=50 ./test/load.sh
set -u

IMAGE="${GOLANG_IMAGE:-golang:1.26-alpine}"
ROOT="$(cd "$(dirname "$0")/.." && pwd)"
WORK="$(mktemp -d /tmp/conftext-load-XXXXXX)"
DURATION="${DURATION:-5}"
WORKERS="${WORKERS:-50}"

cleanup() { rm -rf "$WORK"; }
trap cleanup EXIT

# ── Load generator: stdlib only, no module downloads ─────
mkdir -p "$WORK/load"
cat > "$WORK/load/go.mod" << 'MOD'
module conftext-load

go 1.21

require github.com/frinknet/go-conftext v0.0.0

replace github.com/frinknet/go-conftext => /src
MOD

cat > "$WORK/load/main.go" << 'GO'
package main

import (
	"fmt"
	"os"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	conftext "github.com/frinknet/go-conftext"
)

func envInt(k string, def int) int {
	if v := os.Getenv(k); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 {
			return n
		}
	}
	return def
}

// genDoc builds a large .cft document: frontmatter plus many typed sections.
func genDoc(sections int) []byte {
	var b strings.Builder
	b.WriteString("---\ntitle: Load Test\ncount: ")
	b.WriteString(strconv.Itoa(sections))
	b.WriteString("\ntags: [alpha, beta, gamma]\n---\n")
	for i := 0; i < sections; i++ {
		fmt.Fprintf(&b, "\n-- #sec%d:text\nline one of section %d\nline two of section %d\n", i, i, i)
	}
	return []byte(b.String())
}

func main() {
	workers := envInt("LOAD_WORKERS", 50)
	dur := time.Duration(envInt("LOAD_DURATION", 5)) * time.Second
	warmup := time.Duration(envInt("LOAD_WARMUP", 1)) * time.Second
	trials := envInt("LOAD_TRIALS", 3)
	sections := envInt("LOAD_SECTIONS", 200)
	scenario := os.Getenv("LOAD_SCENARIO")
	if scenario == "" {
		scenario = "fmt"
	}

	raw := genDoc(sections)

	// runOnce drives workers for one window and returns ok, fail and per-worker
	// latencies. The caller decides whether the window counts.
	runOnce := func(d time.Duration) (int64, int64, [][]time.Duration) {
		var ok, fail int64
		lat := make([][]time.Duration, workers)
		deadline := time.Now().Add(d)
		var wg sync.WaitGroup
		for w := 0; w < workers; w++ {
			wg.Add(1)
			go func(w int) {
				defer wg.Done()
				for time.Now().Before(deadline) {
					t0 := time.Now()
					var err error
					if scenario == "check" {
						_, err = conftext.Parse(raw)
					} else {
						var doc map[string]any
						doc, err = conftext.Parse(raw)
						if err == nil {
							_, err = conftext.Serialize(doc)
						}
					}
					lat[w] = append(lat[w], time.Since(t0))
					if err != nil {
						atomic.AddInt64(&fail, 1)
					} else {
						atomic.AddInt64(&ok, 1)
					}
				}
			}(w)
		}
		wg.Wait()
		return ok, fail, lat
	}

	// Warm up so the first measured trial is not skewed by cold-start setup.
	if warmup > 0 {
		runOnce(warmup)
	}

	// Measure several back-to-back trials and report the median throughput, so
	// a single noisy window (host CPU, thermal) does not decide the number.
	rates := make([]float64, 0, trials)
	all := make([]time.Duration, 0, workers*trials*64)
	var totalOK, totalFail int64
	for t := 0; t < trials; t++ {
		start := time.Now()
		ok, fail, lat := runOnce(dur)
		elapsed := time.Since(start)
		totalOK += ok
		totalFail += fail
		if elapsed > 0 {
			rates = append(rates, float64(ok)/elapsed.Seconds())
		}
		for _, s := range lat {
			all = append(all, s...)
		}
	}

	sort.Float64s(rates)
	median := 0.0
	if len(rates) > 0 {
		median = rates[len(rates)/2]
	}
	sort.Slice(all, func(i, j int) bool { return all[i] < all[j] })
	pct := func(p float64) string {
		if len(all) == 0 {
			return "-"
		}
		i := int(p * float64(len(all)-1))
		return fmt.Sprintf("%.3fms", float64(all[i].Microseconds())/1000.0)
	}

	total := totalOK + totalFail
	errPct := 0.0
	if total > 0 {
		errPct = 100 * float64(totalFail) / float64(total)
	}
	fmt.Printf("  scenario=%s sections=%d workers=%d duration=%s trials=%d warmup=%s\n", scenario, sections, workers, dur, trials, warmup)
	fmt.Printf("  ops=%d ok=%d fail=%d (%.1f%% errors)\n", total, totalOK, totalFail, errPct)
	if len(rates) > 0 {
		fmt.Printf("  throughput median=%.0f ops/s (min=%.0f max=%.0f) across %d trials\n", median, rates[0], rates[len(rates)-1], len(rates))
	}
	fmt.Printf("  latency p50=%s p90=%s p95=%s p99=%s\n", pct(0.50), pct(0.90), pct(0.95), pct(0.99))
	if totalOK == 0 {
		os.Exit(1)
	}
}
GO

echo "=== Building cft and running load ($IMAGE) ==="
timeout 300s docker run --rm \
	-v "$ROOT":/src \
	-v "$WORK/load":/work \
	-w /src \
	-e GOCACHE=/tmp/gocache \
	-e GOFLAGS=-mod=mod \
	-e LOAD_SCENARIO="${LOAD_SCENARIO:-fmt}" \
	-e LOAD_DURATION="$DURATION" \
	-e LOAD_WORKERS="$WORKERS" \
	-e LOAD_TRIALS="${LOAD_TRIALS:-3}" \
	-e LOAD_WARMUP="${LOAD_WARMUP:-1}" \
	-e LOAD_SECTIONS="${LOAD_SECTIONS:-200}" \
	-e GOMAXPROCS="${LOAD_GOMAXPROCS:-4}" \
	"$IMAGE" sh -c '
set -u
go build -o /work/cft ./cmd/cft || exit 99
cd /work
go run .
'

echo ""
echo "=== Done ==="