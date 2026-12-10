// Package calibration verifies repeatable solo timing on strict judge cores and measures worst-case neighbour slowdown
// to size the borderline solo-verification band.
package calibration

import (
	"context"
	"embed"
	"fmt"
	"maps"
	"math"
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

// Profiles stress ALU, branch prediction, DRAM latency and DRAM bandwidth.
var Profiles = []string{"branchy", "compute", "random", "stream"}

// cpuProfiles stay unaffected by memory neighbours, so parallel runs check every judge core's speed and uniformity.
var cpuProfiles = []string{"branchy", "compute"}

const (
	DefaultRepeats = 5
	// CPU-bound profiles vary by <1% on a steady host; memory-bound ones vary ~5-6% from 4 KiB page placement with THP off.
	CPUMaxSpread = 0.03
	MemMaxSpread = 0.10

	minVerifyFactor = 1.5
	maxVerifyFactor = 4.0
	verifyHeadroom  = 1.25
	verifyThreshold = 0.95
)

// Host is where calibration runs: a sandbox on the judge cores.
type Host struct {
	Sandbox *sandbox.Sandbox
	Files   *sandbox.FileTransport
	Compile sandbox.FileRunLimits
	Cores   []int
}

// Result is what startup calibration learned about the host.
type Result struct {
	// Verify is nil on a single judge core, where every run is already alone.
	Verify *sandbox.Verify
	// Slowdown is the largest loaded/solo ratio seen across Profiles.
	Slowdown float64
}

// Run is one program's run: the CPU it ran on and its CPU time.
type Run struct {
	CPU  int
	Time time.Duration
}

// Measurements are every profile's runs.
type Measurements map[string][]Run

// Calibrate checks solo repeatability, verifies core uniformity, and sizes borderline solo verification.
func (h Host) Calibrate(ctx context.Context) (Result, []string) {
	exes, err := h.compile(ctx)
	defer func() {
		for _, exe := range exes {
			release(h.Files, exe.PrimaryFileID)
		}
	}()
	if err != nil {
		return Result{}, []string{err.Error()}
	}
	soloSB := h.Sandbox.Solo()
	solo := Measurements{}
	for _, name := range Profiles {
		for range DefaultRepeats {
			r, err := run(ctx, soloSB, h.Files, exes[name])
			if err != nil {
				return Result{}, []string{fmt.Sprintf("run %s alone: %v", name, err)}
			}
			solo[name] = append(solo[name], r)
		}
	}
	if reasons := CheckSolo(solo, CPUMaxSpread, MemMaxSpread); len(reasons) > 0 {
		return Result{}, reasons
	}
	if len(h.Cores) <= 1 {
		return Result{Slowdown: 1}, nil
	}
	loaded := Measurements{}
	for _, name := range Profiles {
		if loaded[name], err = measure(ctx, h.Sandbox, h.Files, exes[name], h.Cores, DefaultRepeats); err != nil {
			return Result{}, []string{fmt.Sprintf("run %s on every judge core: %v", name, err)}
		}
	}
	reasons := CheckProfiles(loaded, cpuProfiles, CPUMaxSpread)
	res, verifyReasons := VerifyPolicy(solo, loaded)
	return res, append(reasons, verifyReasons...)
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
	h := Host{Sandbox: sb, Files: files, Compile: compile, Cores: cores}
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
	return Run{CPU: cpu, Time: r.Time}, nil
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

// CheckSolo reports profiles whose solo times vary beyond their spread limit (cpuSpread for CPU-bound, memSpread for memory-bound).
func CheckSolo(m Measurements, cpuSpread, memSpread float64) []string {
	var reasons []string
	for _, profile := range Profiles {
		runs := m[profile]
		if len(runs) == 0 {
			reasons = append(reasons, fmt.Sprintf("%s: no solo runs", profile))
			continue
		}
		times := make([]time.Duration, len(runs))
		for i, r := range runs {
			times[i] = r.Time
		}
		limit := memSpread
		if slices.Contains(cpuProfiles, profile) {
			limit = cpuSpread
		}
		if s := spread(times); s > limit {
			reasons = append(reasons, fmt.Sprintf("%s alone varies by %.1f%% (max %.1f%%)", profile, s*100, limit*100))
		}
	}
	return reasons
}

// Check reports the profiles whose times vary by more than maxSpread, on one core or between cores.
func Check(m Measurements, maxSpread float64) []string {
	return CheckProfiles(m, Profiles, maxSpread)
}

// CheckProfiles checks per-core and cross-core spread for the named profiles.
func CheckProfiles(m Measurements, profiles []string, maxSpread float64) []string {
	var reasons []string
	fail := func(format string, args ...any) { reasons = append(reasons, fmt.Sprintf(format, args...)) }
	for _, profile := range profiles {
		perCore := map[int][]time.Duration{}
		for _, r := range m[profile] {
			perCore[r.CPU] = append(perCore[r.CPU], r.Time)
		}
		if len(perCore) == 0 {
			fail("%s: no runs", profile)
			continue
		}
		var medians []time.Duration
		for _, cpu := range slices.Sorted(maps.Keys(perCore)) {
			times := perCore[cpu]
			if s := spread(times); s > maxSpread {
				fail("%s on cpu%d varies by %.1f%% (max %.1f%%)", profile, cpu, s*100, maxSpread*100)
			}
			medians = append(medians, median(times))
		}
		if s := spread(medians); s > maxSpread {
			fail("%s differs between cores by %.1f%% (max %.1f%%)", profile, s*100, maxSpread*100)
		}
	}
	return reasons
}

// VerifyPolicy sizes the parallel hard-limit factor from the worst loaded/solo slowdown across Profiles.
func VerifyPolicy(solo, loaded Measurements) (Result, []string) {
	var worst float64
	var worstProfile string
	for _, profile := range Profiles {
		if len(solo[profile]) == 0 || len(loaded[profile]) == 0 {
			return Result{}, []string{fmt.Sprintf("%s: missing solo or loaded runs", profile)}
		}
		soloTimes := make([]time.Duration, len(solo[profile]))
		for i, r := range solo[profile] {
			soloTimes[i] = r.Time
		}
		base := median(soloTimes)
		if base <= 0 {
			return Result{}, []string{fmt.Sprintf("%s: zero solo time", profile)}
		}
		var peak time.Duration
		for _, r := range loaded[profile] {
			peak = max(peak, r.Time)
		}
		if ratio := float64(peak) / float64(base); ratio > worst {
			worst, worstProfile = ratio, profile
		}
	}
	factor := math.Ceil(max(minVerifyFactor, worst*verifyHeadroom)*10) / 10
	if factor > maxVerifyFactor {
		return Result{Slowdown: worst}, []string{fmt.Sprintf("neighbours slowed %s by %.2fx (limit %.2fx); reduce judge.cpus", worstProfile, worst, maxVerifyFactor/verifyHeadroom)}
	}
	return Result{
		Verify:   &sandbox.Verify{HardFactor: factor, Threshold: verifyThreshold},
		Slowdown: worst,
	}, nil
}

func spread(times []time.Duration) float64 {
	m := median(times)
	if m == 0 {
		return 1
	}
	return float64(slices.Max(times)-slices.Min(times)) / float64(m)
}

func median(times []time.Duration) time.Duration {
	sorted := slices.Clone(times)
	slices.Sort(sorted)
	mid := len(sorted) / 2
	if len(sorted)%2 == 1 {
		return sorted[mid]
	}
	return (sorted[mid-1] + sorted[mid]) / 2
}
