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

var settings = Settings{Repeats: 3, MaxSpread: 0.02}

func TestCheckRound(t *testing.T) {
	require.NoError(t, checkRound([]Run{{CPU: 3}, {CPU: 2}}, []int{2, 3}))
	require.Error(t, checkRound([]Run{{CPU: 2}, {CPU: 2}}, []int{2, 3}), "a late request reused a core")
	require.Error(t, checkRound([]Run{{CPU: 2}, {CPU: 4}}, []int{2, 3}))
}

func TestCheck(t *testing.T) {
	assert.Empty(t, settings.Check(uniform(250*ms, 251*ms, 252*ms)))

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
		reasons := settings.Check(tc.m)
		if assert.NotEmpty(t, reasons, name) {
			assert.Contains(t, reasons[0], tc.want, name)
		}
	}
}
