package hostcheck

import (
	"fmt"
	"maps"
	"math/big"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/brawler2011/gate/backend/pkg/cpuprofile"
	"github.com/brawler2011/gate/backend/pkg/cpus"
)

// Profile detects the CPU's profile from /proc/cpuinfo.
func (h Host) Profile() (*cpuprofile.Profile, error) {
	data, err := os.ReadFile(filepath.Join(h.Proc, "cpuinfo"))
	if err != nil {
		return nil, fmt.Errorf("read /proc/cpuinfo: %w", err)
	}
	return cpuprofile.Detect(string(data)) //nolint:wrapcheck // names the CPU
}

// Frequency is the fixed frequency of the judge cores, in Hz.
func (h Host) Frequency(cores []int) (float64, error) {
	var khz uint64
	for _, c := range cores {
		n, err := readUint(filepath.Join(h.Sys, "devices/system/cpu", "cpu"+strconv.Itoa(c), "cpufreq/scaling_max_freq"))
		if err != nil {
			return 0, err
		}
		if khz != 0 && n != khz {
			return 0, fmt.Errorf("judge cores run at different frequencies: %d and %d kHz", khz, n)
		}
		khz = n
	}
	return float64(khz) * 1000, nil
}

// counting checks what the meter needs: a known CPU, user-mode counters for every user, and all of them free.
func (h Host) counting(f *findings) *cpuprofile.Profile {
	profile, err := h.Profile()
	if err != nil {
		f.add("%v", err)
	}
	if v, ok := f.read(filepath.Join(h.Proc, "sys/kernel/perf_event_paranoid")); ok {
		if n, err := strconv.Atoi(v); err != nil || n > 2 {
			f.add("kernel.perf_event_paranoid is %s; the meter needs at most 2", v)
		}
	}
	// The NMI watchdog takes a PMU counter, which the meter needs every one of.
	if v, err := os.ReadFile(filepath.Join(h.Proc, "sys/kernel/nmi_watchdog")); err == nil && strings.TrimSpace(string(v)) != "0" {
		f.add("kernel.nmi_watchdog is on")
	}
	// Transparent huge pages make page faults, and so system time, vary between runs of one program.
	if v, ok := f.read(filepath.Join(h.Sys, "kernel/mm/transparent_hugepage/enabled")); ok && !strings.Contains(v, "[never]") {
		f.add("transparent huge pages are not off: %s", v)
	}
	return profile
}

// schemata maps a resctrl resource to its value per cache domain.
type schemata map[string]map[string]string

func (f *findings) schemata(path string) schemata {
	text, ok := f.read(path)
	if !ok {
		return nil
	}
	s := schemata{}
	for line := range strings.Lines(text) {
		resource, domains, ok := strings.Cut(strings.TrimSpace(line), ":")
		if !ok {
			continue
		}
		s[resource] = map[string]string{}
		for d := range strings.SplitSeq(domains, ";") {
			id, value, _ := strings.Cut(d, "=")
			s[resource][strings.TrimSpace(id)] = strings.TrimSpace(value)
		}
	}
	return s
}

func (f *findings) mask(path, domain, value string) *big.Int {
	m, ok := new(big.Int).SetString(value, 16)
	if !ok {
		f.add("%s: invalid L3 mask %q in domain %s", path, value, domain)
		return new(big.Int)
	}
	return m
}

// resctrl checks that each judge core has every L3 way and full memory bandwidth, while the default group, where
// everything else runs, gets part of the ways and little bandwidth.
func (h Host) resctrl(f *findings, cores []int, profile *cpuprofile.Profile) {
	groups, err := cpus.ResctrlGroups(h.Resctrl)
	if err != nil {
		f.add("%v", err)
		return
	}
	rootPath := filepath.Join(h.Resctrl, "schemata")
	root := f.schemata(rootPath)
	if root != nil && root["L3"] == nil {
		f.add("resctrl has no L3 allocation (CAT)")
	}
	if root != nil && root["MB"] == nil {
		f.add("resctrl has no memory bandwidth allocation (MBA)")
	}
	// Judges see every way: a narrow partition makes misses depend on where a program's pages land.
	var all *big.Int
	if root != nil && root["L3"] != nil {
		allPath := filepath.Join(h.Resctrl, "info", "L3", "cbm_mask")
		if v, ok := f.read(allPath); ok {
			all = f.mask(allPath, "0", v)
		}
	}
	for domain, v := range root["L3"] {
		if all != nil && f.mask(rootPath, domain, v).Cmp(all) == 0 {
			f.add("the default resctrl group may fill every L3 way in domain %s; confine it to part of them", domain)
		}
	}
	for _, c := range cores {
		i := slices.IndexFunc(groups, func(g cpus.ResctrlGroup) bool { return slices.Equal(g.CPUs, []int{c}) })
		if i < 0 {
			f.add("cpu%d has no resctrl group of its own", c)
			continue
		}
		path := filepath.Join(groups[i].Dir, "schemata")
		s := f.schemata(path)
		for _, domain := range slices.Sorted(maps.Keys(s["L3"])) {
			if all != nil && f.mask(path, domain, s["L3"][domain]).Cmp(all) != 0 {
				f.add("cpu%d gets only some L3 ways in domain %s", c, domain)
			}
		}
		if profile == nil {
			continue
		}
		for domain, v := range s["MB"] {
			if v != strconv.Itoa(profile.MBAUncapped) {
				f.add("cpu%d: memory bandwidth is capped to MB %s in domain %s", c, v, domain)
			}
		}
	}
	if profile == nil {
		return
	}
	for domain, v := range root["MB"] {
		if n, err := strconv.Atoi(v); err != nil || n > profile.MBABackground {
			f.add("the default resctrl group gets MB %s in domain %s, more than %d", v, domain, profile.MBABackground)
		}
	}
}
