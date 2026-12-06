// Package cpuprofile describes, per CPU microarchitecture, how strict judging turns off prefetching and measures
// the memory wait that neighbouring judges add to a run.
package cpuprofile

import (
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"
)

// Profile is what the host checks, the meter and the verdict need to know about one microarchitecture.
type Profile struct {
	Name  string
	match func(cpu ID) bool
	// Raw PMU configs (PERF_TYPE_RAW) of the correction inputs, counted in user mode next to cycles.
	Wait, Busy, L3, DRAM uint64
	// WaitScale turns the Wait count into cycles.
	WaitScale float64
	// Prefetch counters stay 0 while the hardware prefetchers are off; runs check the first, probes all of them.
	Prefetch []uint64
	// PrefetchOff is the boot-time setting that turns the prefetchers off, for messages.
	PrefetchOff string
	// MBA value of an uncapped resctrl group, and the most the default group may get.
	MBAUncapped, MBABackground int
	// Startup calibration: runs per program, and the largest (max-min)/median of a program's times.
	Repeats   int
	MaxSpread float64
}

// ID is what /proc/cpuinfo says of the first CPU.
type ID struct {
	Vendor        string
	Family, Model int
	Name          string
}

func (id ID) String() string {
	return fmt.Sprintf("%s (%s family %#x model %#x)", id.Name, id.Vendor, id.Family, id.Model)
}

func between(v, lo, hi int) bool { return v >= lo && v <= hi }

// Zen3 counters: PPR for AMD family 19h. 0x162 counts L2 fill wait in units of 4 cycles.
var Zen3 = Profile{
	Name: "AMD Zen 3",
	match: func(cpu ID) bool {
		return cpu.Vendor == "AuthenticAMD" && cpu.Family == 0x19 &&
			(between(cpu.Model, 0x00, 0x0f) || between(cpu.Model, 0x20, 0x2f) || between(cpu.Model, 0x40, 0x5f))
	},
	Wait: 0x162, Busy: 0x16d, L3: 0x243, DRAM: 0x843, WaitScale: 4,
	Prefetch:      []uint64{0xff71, 0xff72},
	PrefetchOff:   "XMRig's ryzen_19h MSR preset (C001_1020/1021/1022/102B)",
	MBAUncapped:   2048,
	MBABackground: 8,
	Repeats:       5,
	MaxSpread:     0.05,
}

var profiles = []*Profile{&Zen3}

// ParseID reads the first processor of /proc/cpuinfo.
func ParseID(cpuinfo string) (ID, error) {
	var id ID
	seen := map[string]bool{}
	for line := range strings.Lines(cpuinfo) {
		key, value, ok := strings.Cut(line, ":")
		if !ok {
			if strings.TrimSpace(line) == "" && len(seen) > 0 {
				break
			}
			continue
		}
		key, value = strings.TrimSpace(key), strings.TrimSpace(value)
		var err error
		switch key {
		case "vendor_id":
			id.Vendor = value
		case "cpu family":
			id.Family, err = strconv.Atoi(value)
		case "model":
			id.Model, err = strconv.Atoi(value)
		case "model name":
			id.Name = value
		default:
			continue
		}
		if err != nil {
			return id, fmt.Errorf("parse /proc/cpuinfo %s %q", key, value)
		}
		seen[key] = true
	}
	if !seen["vendor_id"] || !seen["cpu family"] || !seen["model"] {
		return id, errors.New("/proc/cpuinfo names no vendor, family and model")
	}
	return id, nil
}

// Detect finds the profile of the CPU that /proc/cpuinfo describes.
func Detect(cpuinfo string) (*Profile, error) {
	id, err := ParseID(cpuinfo)
	if err != nil {
		return nil, err
	}
	for _, p := range profiles {
		if p.match(id) {
			return p, nil
		}
	}
	return nil, fmt.Errorf("strict judging has no CPU profile for %s", id)
}

// Events is the meter's event list: cycles, the correction inputs, then the prefetch counter runs check.
func (p *Profile) Events() string {
	return strings.Join([]string{"cycles", hex(p.Wait), hex(p.Busy), hex(p.L3), hex(p.DRAM), hex(p.Prefetch[0])}, ",")
}

// ProbeEvents counts every prefetch counter.
func (p *Profile) ProbeEvents() string {
	list := make([]string, len(p.Prefetch))
	for i, e := range p.Prefetch {
		list[i] = hex(e)
	}
	return strings.Join(list, ",")
}

func hex(v uint64) string { return strconv.FormatUint(v, 16) }

// ErrSetup means the meter found the host no longer set up for strict judging.
var ErrSetup = errors.New("strict judging host setup lost")

// ParseReport reads the meter's values, failing when it could not count or the kernel multiplexed a counter.
func ParseReport(report string, n int) ([]uint64, error) {
	report = strings.TrimSpace(report)
	if msg, ok := strings.CutPrefix(report, "error: "); ok {
		return nil, fmt.Errorf("%w: meter: %s", ErrSetup, msg)
	}
	fields := strings.Fields(report)
	if len(fields) != n {
		return nil, fmt.Errorf("%w: meter reported %q, want %d values", ErrSetup, report, n)
	}
	values := make([]uint64, n)
	for i, f := range fields {
		if strings.HasSuffix(f, "*") {
			return nil, fmt.Errorf("%w: PMU counters were multiplexed", ErrSetup)
		}
		v, err := strconv.ParseUint(f, 10, 64)
		if err != nil {
			return nil, fmt.Errorf("%w: meter reported %q", ErrSetup, report)
		}
		values[i] = v
	}
	return values, nil
}

// Counts are one run's values of Events.
type Counts struct {
	Cycles, Wait, Busy, L3, DRAM, Prefetch uint64
}

// ParseCounts reads a run's report; prefetches mean the prefetchers are on again.
func (p *Profile) ParseCounts(report string) (Counts, error) {
	v, err := ParseReport(report, 6)
	if err != nil {
		return Counts{}, err
	}
	c := Counts{Cycles: v[0], Wait: v[1], Busy: v[2], L3: v[3], DRAM: v[4], Prefetch: v[5]}
	if c.Prefetch != 0 {
		return c, fmt.Errorf("%w: %d L2 prefetches; turn the prefetchers off with %s", ErrSetup, c.Prefetch, p.PrefetchOff)
	}
	return c, nil
}

// Costs are the idle cycles an L2 fill waits, by source, on this host with the other judges idle.
type Costs struct {
	L3, DRAM float64
}

// Excess is the part of the fill wait that neighbours added, in cycles: the cycles with a fill pending, scaled by
// how much longer the fills took than the same fills would on an idle host.
func (p *Profile) Excess(c Counts, costs Costs) float64 {
	wait := p.WaitScale * float64(c.Wait)
	if wait == 0 {
		return 0
	}
	idle := costs.L3*float64(c.L3) + costs.DRAM*float64(c.DRAM)
	return float64(c.Busy) * max(0, 1-idle/wait)
}

// Fit finds the idle costs from runs alone on the host: the least-squares solution of wait = a×L3 + b×DRAM.
func (p *Profile) Fit(runs []Counts) (Costs, error) {
	var ll, ld, dd, lw, dw float64
	for _, c := range runs {
		l, d, w := float64(c.L3), float64(c.DRAM), p.WaitScale*float64(c.Wait)
		ll, ld, dd, lw, dw = ll+l*l, ld+l*d, dd+d*d, lw+l*w, dw+d*w
	}
	det := ll*dd - ld*ld
	if det <= 1e-9*ll*dd {
		return Costs{}, errors.New("calibration runs do not separate L3 from DRAM fills")
	}
	costs := Costs{L3: (lw*dd - dw*ld) / det, DRAM: (dw*ll - lw*ld) / det}
	if costs.L3 <= 0 || costs.DRAM <= costs.L3 || math.IsNaN(costs.L3+costs.DRAM) {
		return costs, fmt.Errorf("idle fill costs %.1f (L3) and %.1f (DRAM) cycles are implausible", costs.L3, costs.DRAM)
	}
	return costs, nil
}

// Meter turns a run's report into the CPU time neighbours added, on a host whose judge cores run at a fixed frequency.
type Meter struct {
	Profile *Profile
	Costs   Costs
	Hz      float64
}

func (m Meter) Excess(report string) (time.Duration, error) {
	c, err := m.Profile.ParseCounts(report)
	if err != nil {
		return 0, err
	}
	return time.Duration(m.Profile.Excess(c, m.Costs) / m.Hz * float64(time.Second)), nil
}
