package calibration

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const ms = time.Millisecond

// uniform gives every profile the same runs on cpu2 and cpu3.
func uniform(times ...time.Duration) Measurements {
	m := Measurements{}
	for _, p := range Profiles {
		for _, cpu := range []int{2, 3} {
			for _, t := range times {
				m[p] = append(m[p], Run{CPU: cpu, Time: t})
			}
		}
	}
	return m
}

func TestCheckRound(t *testing.T) {
	require.NoError(t, checkRound([]Run{{CPU: 3}, {CPU: 2}}, []int{2, 3}))
	require.Error(t, checkRound([]Run{{CPU: 2}, {CPU: 2}}, []int{2, 3}), "a late request reused a core")
	require.Error(t, checkRound([]Run{{CPU: 2}, {CPU: 4}}, []int{2, 3}))
}

func TestCheckSolo(t *testing.T) {
	assert.Empty(t, CheckSolo(uniform(250*ms, 251*ms, 252*ms), CPUMaxSpread, MemMaxSpread))
	// 6% page-placement variance on random passes MemMaxSpread, while 5% on compute fails CPUMaxSpread.
	m := uniform(200 * ms)
	m["random"] = []Run{{CPU: 2, Time: 200 * ms}, {CPU: 2, Time: 212 * ms}}
	assert.Empty(t, CheckSolo(m, CPUMaxSpread, MemMaxSpread))
	m["compute"] = []Run{{CPU: 2, Time: 200 * ms}, {CPU: 2, Time: 210 * ms}}
	reasons := CheckSolo(m, CPUMaxSpread, MemMaxSpread)
	require.Len(t, reasons, 1)
	assert.Contains(t, reasons[0], "compute alone varies by 4.9%")
}

func TestCheck(t *testing.T) {
	assert.Empty(t, Check(uniform(250*ms, 251*ms, 252*ms), 0.02))

	noisy := uniform(200*ms, 200*ms, 210*ms)
	slowCore := uniform(200 * ms)
	for i := range slowCore["compute"] {
		if slowCore["compute"][i].CPU == 3 {
			slowCore["compute"][i].Time = 210 * ms
		}
	}
	for name, tc := range map[string]struct {
		m    Measurements
		want string
	}{
		"noisy core":      {noisy, "on cpu2 varies by 5.0%"},
		"cores differ":    {slowCore, "compute differs between cores by 4.9%"},
		"missing profile": {Measurements{"compute": {{CPU: 2, Time: ms}}}, "branchy: no runs"},
	} {
		reasons := Check(tc.m, 0.02)
		if assert.NotEmpty(t, reasons, name) {
			assert.Contains(t, reasons[0], tc.want, name)
		}
	}
}

func TestVerifyPolicy(t *testing.T) {
	solo := uniform(200 * ms)

	// Minimal contention floors at minVerifyFactor.
	quiet := uniform(210 * ms)
	res, reasons := VerifyPolicy(solo, quiet)
	require.Empty(t, reasons)
	require.NotNil(t, res.Verify)
	assert.InDelta(t, 1.05, res.Slowdown, 1e-6)
	assert.InDelta(t, 1.5, res.Verify.HardFactor, 1e-6)
	assert.InDelta(t, 0.95, res.Verify.Threshold, 1e-6)

	// Memory contention scales HardFactor above worst slowdown with headroom.
	loaded := uniform(200 * ms)
	loaded["stream"] = []Run{{CPU: 2, Time: 340 * ms}, {CPU: 3, Time: 360 * ms}} // 1.8x * 1.25 = 2.25 -> 2.3
	res, reasons = VerifyPolicy(solo, loaded)
	require.Empty(t, reasons)
	require.NotNil(t, res.Verify)
	assert.InDelta(t, 1.8, res.Slowdown, 1e-6)
	assert.InDelta(t, 2.3, res.Verify.HardFactor, 1e-6)

	// Oversubscribed memory channels fail calibration instead of silently weakening TLE checks.
	saturated := uniform(200 * ms)
	saturated["stream"] = []Run{{CPU: 2, Time: 700 * ms}} // 3.5x * 1.25 = 4.375 > 4.0
	_, reasons = VerifyPolicy(solo, saturated)
	require.Len(t, reasons, 1)
	assert.Contains(t, reasons[0], "neighbours slowed stream by 3.50x")
}
