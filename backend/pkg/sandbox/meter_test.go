package sandbox

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/brawler2011/gate/backend/pkg/bytesize"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// A metered run gets twice its limits; the corrected time then decides TLE, and a report the meter rejects stops judging.
func TestMeteredRun(t *testing.T) {
	lost := errors.New("multiplexed")
	excess := func(report string) (time.Duration, error) {
		if report == "bad" {
			return 0, lost
		}
		return time.ParseDuration(report) //nolint:wrapcheck // test double
	}
	limits := FileRunLimits{CPU: time.Second, Wall: 3 * time.Second, Memory: 64 * bytesize.MiB, Processes: 1, Output: bytesize.KiB, Diagnostic: bytesize.KiB}
	for name, tc := range map[string]struct {
		response string
		status   Status
		time     time.Duration
		err      error
	}{
		"corrected within the limit": {response: `{"status":"Accepted","time":1500000000,"files":{"meter":"600ms"}}`, status: StatusOK, time: 900 * time.Millisecond},
		"corrected past the limit":   {response: `{"status":"Accepted","time":1500000000,"files":{"meter":"200ms"}}`, status: StatusTLE, time: 1300 * time.Millisecond},
		"failed past the limit":      {response: `{"status":"Nonzero Exit Status","exitStatus":1,"time":1500000000,"files":{"meter":"200ms"}}`, status: StatusTLE, time: 1300 * time.Millisecond},
		"killed at twice the limit":  {response: `{"status":"Time Limit Exceeded","time":2000000000,"files":{"meter":""}}`, status: StatusTLE, time: 2 * time.Second},
		"program killed the meter":   {response: `{"status":"Signalled","exitStatus":9,"time":100000000,"files":{"meter":""}}`, status: StatusRE, time: 100 * time.Millisecond},
		"host lost its setup":        {response: `{"status":"Accepted","time":100000000,"files":{"meter":"bad"}}`, err: lost},
	} {
		t.Run(name, func(t *testing.T) {
			var got request
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				assert.NoError(t, json.NewDecoder(r.Body).Decode(&got))
				_, _ = w.Write([]byte("[" + tc.response + "]"))
			}))
			defer server.Close()
			client, err := NewClient(server.URL, server.Client())
			require.NoError(t, err)
			var heard error
			config := &Config{Langs: map[string]Language{"c": {Type: "compiler", CompileFile: "a.out", Execute: "${dir}/${name}"}}}
			sb := NewSandbox(client, config).WithMeter(&Meter{Events: "cycles", Excess: excess, Lost: func(err error) { heard = err }})
			r, err := sb.RunSolution(t.Context(), Executable{PrimaryFileID: "exe"}, "c", File{}, Streams{}, limits)
			require.Len(t, got.Cmd, 1)
			assert.Equal(t, []string{"/usr/bin/gate-meter", "cycles", "--", "./a.out"}, got.Cmd[0].Args)
			assert.Equal(t, uint64(2*time.Second), got.Cmd[0].CPULimit)
			assert.Equal(t, uint64(6*time.Second), got.Cmd[0].ClockLimit)
			assert.Equal(t, uint64(2), got.Cmd[0].ProcLimit)
			if tc.err != nil {
				require.ErrorIs(t, err, tc.err)
				assert.ErrorIs(t, heard, tc.err)
				return
			}
			require.NoError(t, err)
			assert.NoError(t, heard)
			assert.Equal(t, tc.status, r.Status)
			assert.Equal(t, tc.time, r.Time)
		})
	}
}
