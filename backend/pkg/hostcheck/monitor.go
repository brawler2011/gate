package hostcheck

import (
	"context"
	"fmt"
	"log/slog"
	"slices"
	"strconv"
	"sync"
	"time"

	"github.com/brawler2011/gate/backend/pkg/sandbox"
)

const (
	sampleWindow = time.Second
	// Probes run for 500 ms; one that starts sooner after the first ran beside it.
	probeOverlap    = 400 * time.Millisecond
	recheckInterval = time.Hour
)

// Open lets a worker take jobs without host checks, as dirty mode does.
type Open struct{}

func (Open) Ready() bool                    { return true }
func (Open) WaitReady(context.Context) bool { return true }
func (Open) Admit(context.Context) bool     { return true }

// Monitor keeps judging closed until the host passes its checks, and closes it for good when a later check fails:
// a restart re-verifies the host, so a contest never runs on two configurations.
type Monitor struct {
	Host  Host
	Cores []int
	// Probes sends n programs to go-judge at once.
	Probes func(ctx context.Context, n int) ([]sandbox.Probe, error)
	// Calibrate runs once the host passes the other checks and reports why the host is unfit, if any.
	Calibrate func(ctx context.Context) []string
	// OnChange runs after initial checks finish or a later check fails.
	OnChange func()
	Logger   *slog.Logger

	mu      sync.Mutex
	checked bool
	ready   chan struct{}
	reasons []string
	last    counters
}

// Status reports whether the worker may take judging and build jobs, and if not, why.
func (m *Monitor) Status() (bool, []string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if !m.checked {
		return false, []string{"host checks are running"}
	}
	return len(m.reasons) == 0, m.reasons
}

// Ready is the cheap check for idle loops; Admit is the one before taking a job.
func (m *Monitor) Ready() bool {
	ok, _ := m.Status()
	return ok
}

func (m *Monitor) readyChan() <-chan struct{} {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.ready == nil {
		m.ready = make(chan struct{})
		if m.checked {
			close(m.ready)
		}
	}
	return m.ready
}

// WaitReady blocks until initial host checks finish or ctx is canceled, then reports whether judging is open.
func (m *Monitor) WaitReady(ctx context.Context) bool {
	select {
	case <-m.readyChan():
		return m.Ready()
	case <-ctx.Done():
		return false
	}
}

// Admit closes judging if a hypervisor stole time from the judge cores or they were throttled since the last call.
func (m *Monitor) Admit(ctx context.Context) bool {
	m.mu.Lock()
	if !m.checked || len(m.reasons) > 0 {
		m.mu.Unlock()
		return false
	}
	now, err := m.Host.counters(m.Cores)
	if err != nil {
		m.fail(ctx, []string{err.Error()})
		m.mu.Unlock()
		m.notify()
		return false
	}
	reasons := now.changed(m.last, m.Host.maxFrequencyDrift())
	m.last = now
	m.fail(ctx, reasons)
	m.mu.Unlock()
	if len(reasons) > 0 {
		m.notify()
		return false
	}
	return true
}

func (m *Monitor) Run(ctx context.Context) error {
	reasons := append(m.Host.Settings(m.Cores), ProcessAffinity(m.Cores)...)
	reasons = append(reasons, m.pinned(ctx)...)
	reasons = append(reasons, m.Host.Activity(ctx, m.Cores, sampleWindow, true)...)
	var baseline counters
	if len(reasons) == 0 {
		var unfit []string
		baseline, unfit = m.calibrate(ctx)
		reasons = append(reasons, unfit...)
	} else if _, err := m.Host.counters(m.Cores); err != nil {
		reasons = append(reasons, err.Error())
	}
	if ctx.Err() != nil {
		return nil
	}
	m.mu.Lock()
	m.checked, m.last = true, baseline
	m.fail(ctx, reasons)
	if m.ready == nil {
		m.ready = make(chan struct{})
	}
	close(m.ready)
	m.mu.Unlock()
	m.notify()
	if len(reasons) == 0 {
		m.Logger.InfoContext(ctx, "strict judging host checks passed", "cpus", m.Cores)
	}
	ticker := time.NewTicker(recheckInterval)
	defer ticker.Stop()
	for m.Ready() {
		select {
		case <-ctx.Done():
			return nil
		case <-ticker.C:
		}
		// Cores may be busy judging now, so only steal and interrupts count.
		reasons := append(m.Host.Settings(m.Cores), m.Host.Activity(ctx, m.Cores, sampleWindow, false)...)
		if ctx.Err() != nil {
			return nil
		}
		m.mu.Lock()
		m.fail(ctx, reasons)
		m.mu.Unlock()
		if len(reasons) > 0 {
			m.notify()
		}
		m.Admit(ctx)
	}
	<-ctx.Done()
	return nil
}

// calibrate fails on throttling or steal during it, which would skew the measurements and hide in the spread.
func (m *Monitor) calibrate(ctx context.Context) (counters, []string) {
	before, err := m.Host.counters(m.Cores)
	if err != nil {
		return nil, []string{err.Error()}
	}
	reasons := m.Calibrate(ctx)
	after, err := m.Host.counters(m.Cores)
	if err != nil {
		return nil, append(reasons, err.Error())
	}
	return after, append(reasons, after.changed(before, m.Host.maxFrequencyDrift())...)
}

// pinned checks that go-judge runs one program per judge core at a time, each on its own core:
// of one probe more than there are cores, the first ones cover the cores and the last waits.
func (m *Monitor) pinned(ctx context.Context) []string {
	n := len(m.Cores)
	probes, err := m.Probes(ctx, n+1)
	if err != nil {
		return []string{fmt.Sprintf("run in go-judge: %v", err)}
	}
	slices.SortFunc(probes, func(a, b sandbox.Probe) int { return a.Start.Compare(b.Start) })
	var f findings
	got := make([]int, n)
	want := slices.Clone(m.Cores)
	for i := range got {
		cpu, err := strconv.Atoi(probes[i].CPUs)
		if err != nil {
			f.add("go-judge ran a program on CPUs %q, want a single judge core", probes[i].CPUs)
			break
		}
		got[i] = cpu
	}
	slices.Sort(got)
	slices.Sort(want)
	if len(f) == 0 && !slices.Equal(got, want) {
		f.add("go-judge ran programs at once on CPUs %v, want one on each judge core %v", got, want)
	}
	if probes[n].Start.Sub(probes[0].Start) < probeOverlap {
		f.add("go-judge runs more than %d programs at once", n)
	}
	return f
}

// fail closes judging for good; the caller holds mu.
func (m *Monitor) fail(ctx context.Context, reasons []string) {
	m.reasons = append(m.reasons, reasons...)
	for _, r := range reasons {
		m.Logger.ErrorContext(ctx, "strict judging host check failed, judging paused until restart", "reason", r)
	}
}

func (m *Monitor) notify() {
	if m.OnChange != nil {
		m.OnChange()
	}
}
