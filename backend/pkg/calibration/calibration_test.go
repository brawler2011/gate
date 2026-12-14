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

func TestCheckProfiles(t *testing.T) {
	assert.Empty(t, CheckProfiles(uniform(250*ms, 251*ms, 252*ms), Profiles, 0.02))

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
		reasons := CheckProfiles(tc.m, Profiles, 0.02)
		if assert.NotEmpty(t, reasons, name) {
			assert.Contains(t, reasons[0], tc.want, name)
		}
	}
}
