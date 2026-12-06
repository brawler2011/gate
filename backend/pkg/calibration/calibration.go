// Package calibration sets a strict host's meter up: it checks that the prefetchers are off, fits the idle cost of a
// cache fill from runs alone, and checks that corrected times repeat with every judge core busy.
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
	"github.com/brawler2011/gate/backend/pkg/cpuprofile"
	"github.com/brawler2011/gate/backend/pkg/sandbox"
	"golang.org/x/sync/errgroup"
)

//go:embed programs/*.c
var programs embed.FS

// Profiles stress different parts of a core and fill from L3 and DRAM in different shares.
var Profiles = []string{"branchy", "compute", "l3", "random", "stream"}

// Host is where calibration runs: an unmetered sandbox on the judge cores of a CPU with a profile.
type Host struct {
	Sandbox *sandbox.Sandbox
	Files   *sandbox.FileTransport
	Compile sandbox.FileRunLimits
	Cores   []int
	Profile *cpuprofile.Profile
	// Hz is the judge cores' fixed frequency.
	Hz float64
}

// Run is one program's run: the CPU it ran on, its CPU time and the meter's report.
type Run struct {
	CPU    int
	Time   time.Duration
	Report string
}

// Measurements are every profile's runs.
type Measurements map[string][]Run

// Calibrate returns the meter for judging, or why the host is unfit.
func (h Host) Calibrate(ctx context.Context) (cpuprofile.Meter, []string) {
	p := h.Profile
	exes, err := h.compile(ctx)
	defer func() {
		for _, exe := range exes {
			release(h.Files, exe.PrimaryFileID)
		}
	}()
	if err != nil {
		return cpuprofile.Meter{}, []string{err.Error()}
	}
	if reasons := h.probe(ctx, exes["stream"]); len(reasons) > 0 {
		return cpuprofile.Meter{}, reasons
	}
	// Runs one at a time leave the other judge cores idle, so their fills wait as long as on an idle host.
	alone := h.Sandbox.WithMeter(h.meter(func(report string) (time.Duration, error) {
		_, err := p.ParseCounts(report)
		return 0, err
	}))
	var counts []cpuprofile.Counts
	for _, name := range Profiles {
		for range p.Repeats {
			r, err := run(ctx, alone, h.Files, exes[name])
			if err != nil {
				return cpuprofile.Meter{}, []string{fmt.Sprintf("run %s alone: %v", name, err)}
			}
			c, err := p.ParseCounts(r.Report)
			if err != nil {
				return cpuprofile.Meter{}, []string{err.Error()}
			}
			counts = append(counts, c)
		}
	}
	costs, err := p.Fit(counts)
	if err != nil {
		return cpuprofile.Meter{}, []string{err.Error()}
	}
	meter := cpuprofile.Meter{Profile: p, Costs: costs, Hz: h.Hz}
	loaded := h.Sandbox.WithMeter(h.meter(meter.Excess))
	m := Measurements{}
	for _, name := range Profiles {
		if m[name], err = measure(ctx, loaded, h.Files, exes[name], h.Cores, p.Repeats); err != nil {
			return meter, []string{fmt.Sprintf("run %s on every judge core: %v", name, err)}
		}
	}
	return meter, Check(m, p.MaxSpread)
}

// Probe runs a program on as many judge cores as are free and reports prefetches that any of them counted.
func (h Host) Probe(ctx context.Context) []string {
	source, err := programs.ReadFile("programs/stream.c")
	if err != nil {
		return []string{err.Error()}
	}
	exe, err := h.Sandbox.CompileWithLimits(ctx, source, "c", nil, h.Compile)
	if err != nil {
		return []string{fmt.Sprintf("compile the prefetch probe: %v", err)}
	}
	defer release(h.Files, exe.PrimaryFileID)
	return h.probe(ctx, exe)
}

func (h Host) probe(ctx context.Context, exe sandbox.Executable) []string {
	p := h.Profile
	sb := h.Sandbox.WithMeter(&sandbox.Meter{Events: p.ProbeEvents(), Lost: func(error) {}, Excess: func(report string) (time.Duration, error) {
		_, err := cpuprofile.ParseReport(report, len(p.Prefetch))
		return 0, err
	}})
	var mu sync.Mutex
	var reasons []string
	g, ctx := errgroup.WithContext(ctx)
	for range h.Cores {
		g.Go(func() error {
			r, err := run(ctx, sb, h.Files, exe)
			if err != nil {
				return err
			}
			v, err := cpuprofile.ParseReport(r.Report, len(p.Prefetch))
			if err != nil {
				return err //nolint:wrapcheck // says what the meter reported
			}
			if slices.ContainsFunc(v, func(n uint64) bool { return n != 0 }) {
				mu.Lock()
				reasons = append(reasons, fmt.Sprintf("cpu%d prefetched (L2 prefetch counters %v); turn the prefetchers off with %s", r.CPU, v, p.PrefetchOff))
				mu.Unlock()
			}
			return nil
		})
	}
	if err := g.Wait(); err != nil {
		return []string{fmt.Sprintf("prefetch probe: %v", err)}
	}
	slices.Sort(reasons)
	return reasons
}

func (h Host) meter(excess func(string) (time.Duration, error)) *sandbox.Meter {
	return &sandbox.Meter{Events: h.Profile.Events(), Excess: excess, Lost: func(error) {}}
}

func (h Host) compile(ctx context.Context) (map[string]sandbox.Executable, error) {
	exes := map[string]sandbox.Executable{}
	for _, name := range Profiles {
		source, err := programs.ReadFile("programs/" + name + ".c")
		if err != nil {
			return exes, fmt.Errorf("read %s: %w", name, err)
		}
		exe, err := h.Sandbox.CompileWithLimits(ctx, source, "c", nil, h.Compile)
		if err != nil {
			return exes, fmt.Errorf("compile %s: %w", name, err)
		}
		exes[name] = exe
	}
	return exes, nil
}

// Measure runs each profile on all cores at once, repeats times, as judging loads them.
func Measure(ctx context.Context, sb *sandbox.Sandbox, files *sandbox.FileTransport, compile sandbox.FileRunLimits, cores []int, repeats int) (Measurements, error) {
	h := Host{Sandbox: sb, Files: files, Compile: compile}
	exes, err := h.compile(ctx)
	defer func() {
		for _, exe := range exes {
			release(files, exe.PrimaryFileID)
		}
	}()
	if err != nil {
		return nil, err
	}
	m := Measurements{}
	for _, name := range Profiles {
		if m[name], err = measure(ctx, sb, files, exes[name], cores, repeats); err != nil {
			return nil, fmt.Errorf("run %s: %w", name, err)
		}
	}
	return m, nil
}

var runLimits = sandbox.FileRunLimits{CPU: 10 * time.Second, Wall: 30 * time.Second, Memory: 256 * bytesize.MiB, Processes: 1, Output: bytesize.KiB, Diagnostic: bytesize.KiB}

// run reads the CPU the program printed to stderr.
func run(ctx context.Context, sb *sandbox.Sandbox, files *sandbox.FileTransport, exe sandbox.Executable) (Run, error) {
	r, err := sb.RunSolution(ctx, exe, "c", sandbox.File{}, sandbox.Streams{}, runLimits)
	if err != nil {
		return Run{}, err //nolint:wrapcheck // describes the run
	}
	release(files, r.OutputID)
	cpu, err := strconv.Atoi(strings.TrimSpace(string(r.Stderr)))
	if r.Status != sandbox.StatusOK || err != nil {
		return Run{}, fmt.Errorf("status %s, stderr %q", r.Status, r.Stderr)
	}
	return Run{CPU: cpu, Time: r.Time, Report: r.Report}, nil
}

func measure(ctx context.Context, sb *sandbox.Sandbox, files *sandbox.FileTransport, exe sandbox.Executable, cores []int, repeats int) ([]Run, error) {
	var runs []Run
	for range repeats {
		var mu sync.Mutex
		var round []Run
		g, ctx := errgroup.WithContext(ctx)
		for range cores {
			g.Go(func() error {
				r, err := run(ctx, sb, files, exe)
				if err != nil {
					return err
				}
				mu.Lock()
				round = append(round, r)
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

// Check reports the profiles whose times vary by more than maxSpread, on one core or between cores.
func Check(m Measurements, maxSpread float64) []string {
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
			if spread := spread(times); spread > maxSpread {
				fail("%s on cpu%d varies by %.1f%%", profile, cpu, spread*100)
			}
			coreMedians = append(coreMedians, median(times))
		}
		if spread := spread(coreMedians); spread > maxSpread {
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
