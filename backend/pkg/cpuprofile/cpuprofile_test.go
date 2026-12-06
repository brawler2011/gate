package cpuprofile

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestFitRecoversIdleCosts(t *testing.T) {
	p := &Zen3
	var runs []Counts
	for _, fills := range [][2]uint64{{1e6, 1e4}, {2e4, 3e6}, {5e5, 5e5}, {1e3, 1e3}} {
		runs = append(runs, Counts{L3: fills[0], DRAM: fills[1], Wait: (25*fills[0] + 120*fills[1]) / 4})
	}
	costs, err := p.Fit(runs)
	require.NoError(t, err)
	assert.InDelta(t, 25, costs.L3, 0.01)
	assert.InDelta(t, 120, costs.DRAM, 0.01)

	_, err = p.Fit([]Counts{{L3: 1e6, DRAM: 2e6, Wait: 1e8}, {L3: 2e6, DRAM: 4e6, Wait: 2e8}})
	require.ErrorContains(t, err, "do not separate", "fills always in one proportion")
	_, err = p.Fit([]Counts{{L3: 1e6, Wait: 3e7}, {DRAM: 1e6, Wait: 1e6}})
	assert.ErrorContains(t, err, "implausible", "DRAM faster than L3")
}

func TestExcess(t *testing.T) {
	p, costs := &Zen3, Costs{L3: 25, DRAM: 120}
	// Idle, 1000 DRAM fills wait 120000 cycles: 30000 in units of 4.
	idle := Counts{DRAM: 1000, Wait: 30000, Busy: 100000}
	assert.Zero(t, p.Excess(idle, costs))
	slowed := idle
	slowed.Wait *= 2
	assert.InDelta(t, 50000, p.Excess(slowed, costs), 1e-6, "neighbours doubled the wait: half the busy cycles are theirs")
	faster := idle
	faster.Wait /= 2
	assert.Zero(t, p.Excess(faster, costs), "never adds time")
	assert.Zero(t, p.Excess(Counts{Busy: 5}, costs), "no fills")

	m := Meter{Profile: p, Costs: costs, Hz: 2e9}
	d, err := m.Excess("1000000 60000 100000 0 1000 0")
	require.NoError(t, err)
	assert.Equal(t, 25*time.Microsecond, d)
}

func TestReportsOfALostSetup(t *testing.T) {
	for name, report := range map[string]string{
		"meter failed":  "error: perf_event_open: No such file or directory",
		"multiplexed":   "1 2 3* 4 5 0",
		"prefetched":    "1 2 3 4 5 17",
		"missing value": "1 2 3 4 5",
	} {
		_, err := Zen3.ParseCounts(report)
		assert.ErrorIs(t, err, ErrSetup, name)
	}
}

func TestDetect(t *testing.T) {
	zen3 := "processor\t: 0\nvendor_id\t: AuthenticAMD\ncpu family\t: 25\nmodel\t\t: 80\nmodel name\t: AMD Ryzen 7 5825U\n\nprocessor\t: 1\nvendor_id\t: GenuineIntel\n"
	p, err := Detect(zen3)
	require.NoError(t, err)
	assert.Equal(t, "AMD Zen 3", p.Name)
	_, err = Detect("vendor_id\t: AuthenticAMD\ncpu family\t: 25\nmodel\t\t: 17\nmodel name\t: AMD EPYC 9454P\n")
	assert.ErrorContains(t, err, "no CPU profile for AMD EPYC 9454P (AuthenticAMD family 0x19 model 0x11)")
}
