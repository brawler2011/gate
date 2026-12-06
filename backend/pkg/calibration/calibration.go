// Package calibration checks that judge cores run programs in repeatable time.
package calibration

import (
	"context"
	"embed"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/brawler2011/gate/backend/pkg/bytesize"
	"github.com/brawler2011/gate/backend/pkg/sandbox"
	"golang.org/x/sync/errgroup"
)

//go:embed programs/*.c
var programs embed.FS

// Profiles stress different parts of a core, so a core unsteady in one of them shows.
var Profiles = []string{"branchy", "compute", "random", "stream"}

type Settings struct {
	Repeats int `yaml:"repeats"`
	// Largest (max-min)/median of a profile's times, on one core and between cores.
	MaxSpread float64 `yaml:"max_spread"`
}

// Run is one program's run: the CPU it ran on and its CPU time.
type Run struct {
	CPU  int
	Time time.Duration
}

// Measurements are every profile's runs.
type Measurements map[string][]Run

// Measure runs each profile on all cores at once, repeats times, as judging loads them.
func Measure(ctx context.Context, sb *sandbox.Sandbox, files *sandbox.FileTransport, compile sandbox.FileRunLimits, cores []int, repeats int) (Measurements, error) {
	m := Measurements{}
	for _, profile := range Profiles {
		source, err := programs.ReadFile("programs/" + profile + ".c")
		if err != nil {
			return nil, fmt.Errorf("read %s: %w", profile, err)
		}
		exe, err := sb.CompileWithLimits(ctx, source, "c", nil, compile)
		if err != nil {
			return nil, fmt.Errorf("compile %s: %w", profile, err)
		}
		runs, err := measure(ctx, sb, files, exe, cores, repeats)
		release(files, exe.PrimaryFileID)
		if err != nil {
			return nil, fmt.Errorf("run %s: %w", profile, err)
		}
		m[profile] = runs
	}
	return m, nil
}

var runLimits = sandbox.FileRunLimits{CPU: 10 * time.Second, Wall: 30 * time.Second, Memory: 256 * bytesize.MiB, Processes: 1, Output: bytesize.KiB, Diagnostic: bytesize.KiB}

func measure(ctx context.Context, sb *sandbox.Sandbox, files *sandbox.FileTransport, exe sandbox.Executable, cores []int, repeats int) ([]Run, error) {
	var runs []Run
	for range repeats {
		var mu sync.Mutex
		var round []Run
		g, ctx := errgroup.WithContext(ctx)
		for range cores {
			g.Go(func() error {
				r, err := sb.RunSolution(ctx, exe, "c", sandbox.File{}, sandbox.Streams{}, runLimits)
				if err != nil {
					return err //nolint:wrapcheck // describes the run
				}
				release(files, r.OutputID)
				cpu, err := strconv.Atoi(strings.TrimSpace(string(r.Stderr)))
				if r.Status != sandbox.StatusOK || err != nil {
					return fmt.Errorf("status %s, stderr %q", r.Status, r.Stderr)
				}
				mu.Lock()
				round = append(round, Run{CPU: cpu, Time: r.Time})
				mu.Unlock()
				return nil
			})
		}
		if err := g.Wait(); err != nil {
			return nil, err //nolint:wrapcheck // describes the run
		}
		if err := checkRound(round, cores); err != nil {
			return nil, err
		}
		runs = append(runs, round...)
	}
	return runs, nil
}

// checkRound requires one run on each core: a late request can land on a core that already finished its run.
func checkRound(round []Run, cores []int) error {
	got := make([]int, len(round))
	for i, r := range round {
		got[i] = r.CPU
	}
	slices.Sort(got)
	if !slices.Equal(got, cores) {
		return fmt.Errorf("a round ran on CPUs %v, want one run on each of %v", got, cores)
	}
	return nil
}

func release(files *sandbox.FileTransport, id string) {
	if id == "" {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_ = files.Delete(ctx, id)
}

// Check reports the profiles whose times vary too much.
func (s Settings) Check(m Measurements) []string {
	var reasons []string
	fail := func(format string, args ...any) { reasons = append(reasons, fmt.Sprintf(format, args...)) }
	for _, profile := range Profiles {
		perCore := map[int][]time.Duration{}
		for _, r := range m[profile] {
			perCore[r.CPU] = append(perCore[r.CPU], r.Time)
		}
		if len(perCore) == 0 {
			fail("%s: no runs", profile)
			continue
		}
		var coreMedians []time.Duration
		for _, cpu := range slices.Sorted(maps.Keys(perCore)) {
			times := perCore[cpu]
			if spread := spread(times); spread > s.MaxSpread {
				fail("%s on cpu%d varies by %.1f%%", profile, cpu, spread*100)
			}
			coreMedians = append(coreMedians, median(times))
		}
		if spread := spread(coreMedians); spread > s.MaxSpread {
			fail("%s differs between cores by %.1f%%", profile, spread*100)
		}
	}
	return reasons
}

func median(times []time.Duration) time.Duration {
	sorted := slices.Sorted(slices.Values(times))
	n := len(sorted)
	if n%2 == 1 {
		return sorted[n/2]
	}
	return (sorted[n/2-1] + sorted[n/2]) / 2
}

func spread(times []time.Duration) float64 {
	return float64(slices.Max(times)-slices.Min(times)) / float64(median(times))
}
