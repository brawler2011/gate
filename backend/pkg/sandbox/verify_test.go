package sandbox

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/brawler2011/gate/backend/pkg/bytesize"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestVerifyRunSolution(t *testing.T) {
	limits := FileRunLimits{CPU: time.Second, Wall: 3 * time.Second, Memory: 64 * bytesize.MiB, Processes: 1, Output: bytesize.KiB, Diagnostic: bytesize.KiB}
	verify := &Verify{Threshold: 0.95}
	cfg := &Config{Langs: map[string]Language{"c": {Type: "compiler", CompileFile: "a.out", Execute: "${dir}/${name}"}}}

	for name, tc := range map[string]struct {
		responses []string
		wantCalls int
		status    Status
		time      time.Duration
		outputID  string
		deleted   []string
	}{
		"fast pass skips solo": {
			responses: []string{`{"status":"Accepted","time":600000000,"runTime":650000000,"fileIds":{"stdout":"p1"}}`},
			wantCalls: 1, status: StatusOK, time: 600 * time.Millisecond, outputID: "p1",
		},
		"borderline CPU re-verifies solo": {
			responses: []string{
				`{"status":"Accepted","time":960000000,"runTime":980000000,"fileIds":{"stdout":"p1"}}`,
				`{"status":"Accepted","time":910000000,"runTime":920000000,"fileIds":{"stdout":"s1"}}`,
			},
			wantCalls: 2, status: StatusOK, time: 910 * time.Millisecond, outputID: "s1", deleted: []string{"p1"},
		},
		"low CPU near wall limit re-verifies solo": {
			responses: []string{
				`{"status":"Accepted","time":50000000,"runTime":2900000000,"fileIds":{"stdout":"p1"}}`,
				`{"status":"Time Limit Exceeded","time":50000000,"runTime":3000000000}`,
			},
			wantCalls: 2, status: StatusILE, time: 50 * time.Millisecond, deleted: []string{"p1"},
		},
		"parallel TLE saved by solo": {
			responses: []string{
				`{"status":"Time Limit Exceeded","time":1000000000,"runTime":1020000000,"fileIds":{"stdout":"p1"}}`,
				`{"status":"Accepted","time":820000000,"runTime":830000000,"fileIds":{"stdout":"s1"}}`,
			},
			wantCalls: 2, status: StatusOK, time: 820 * time.Millisecond, outputID: "s1", deleted: []string{"p1"},
		},
		"parallel TLE confirmed solo": {
			responses: []string{
				`{"status":"Time Limit Exceeded","time":1200000000,"runTime":1220000000}`,
				`{"status":"Accepted","time":1050000000,"runTime":1060000000}`,
			},
			wantCalls: 2, status: StatusTLE, time: 1050 * time.Millisecond,
		},
		"fast RE skips solo": {
			responses: []string{`{"status":"Nonzero Exit Status","exitStatus":1,"time":100000000,"runTime":120000000}`},
			wantCalls: 1, status: StatusRE, time: 100 * time.Millisecond,
		},
		"slow RE re-verifies solo": {
			responses: []string{
				`{"status":"Nonzero Exit Status","exitStatus":1,"time":960000000,"runTime":980000000}`,
				`{"status":"Time Limit Exceeded","time":1000000000,"runTime":1010000000}`,
			},
			wantCalls: 2, status: StatusTLE, time: time.Second,
		},
	} {
		t.Run(name, func(t *testing.T) {
			var mu sync.Mutex
			var calls []request
			var deleted []string
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method == http.MethodDelete {
					mu.Lock()
					deleted = append(deleted, strings.TrimPrefix(r.URL.Path, "/file/"))
					mu.Unlock()
					w.WriteHeader(http.StatusOK)
					return
				}
				var req request
				assert.NoError(t, json.NewDecoder(r.Body).Decode(&req))
				mu.Lock()
				idx := len(calls)
				calls = append(calls, req)
				mu.Unlock()
				if !assert.Less(t, idx, len(tc.responses)) {
					w.WriteHeader(http.StatusInternalServerError)
					return
				}
				_, _ = w.Write([]byte("[" + tc.responses[idx] + "]"))
			}))
			defer server.Close()
			client, err := NewClient(server.URL, server.Client())
			require.NoError(t, err)

			r, err := NewSandbox(client, cfg).WithVerify(verify).RunSolution(t.Context(), Executable{PrimaryFileID: "exe"}, "c", File{}, Streams{}, limits)
			require.NoError(t, err)
			require.Len(t, calls, tc.wantCalls)
			for _, call := range calls {
				assert.Equal(t, uint64(1200*time.Millisecond), call.Cmd[0].CPULimit)
				assert.Equal(t, uint64(3*time.Second), call.Cmd[0].ClockLimit)
			}
			assert.Equal(t, tc.status, r.Status)
			assert.Equal(t, tc.time, r.Time)
			assert.Equal(t, tc.outputID, r.OutputID)
			assert.Equal(t, tc.deleted, deleted)
		})
	}
}

func TestVerifyInteractFilesRerunReleasesAndChecksWall(t *testing.T) {
	solLimits := FileRunLimits{CPU: time.Second, Wall: 3 * time.Second, Memory: 64 * bytesize.MiB, Processes: 1, Output: bytesize.KiB, Diagnostic: bytesize.KiB}
	auxLimits := FileRunLimits{CPU: 2 * time.Second, Wall: 4 * time.Second, Memory: 64 * bytesize.MiB, Processes: 1, Output: bytesize.KiB, Diagnostic: bytesize.KiB}
	cfg := &Config{Langs: map[string]Language{"c": {Type: "compiler", CompileFile: "a.out", Execute: "${dir}/${name}"}}}

	var calls []request
	var deleted []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodDelete {
			deleted = append(deleted, strings.TrimPrefix(r.URL.Path, "/file/"))
			w.WriteHeader(http.StatusOK)
			return
		}
		var req request
		assert.NoError(t, json.NewDecoder(r.Body).Decode(&req))
		calls = append(calls, req)
		if len(calls) == 1 {
			// Low CPU, but wall time exceeds 95% of solLimits.Wall.
			_, _ = w.Write([]byte(`[{"status":"Accepted","time":100000000,"runTime":2900000000},{"status":"Accepted","time":50000000,"runTime":2950000000,"fileIds":{"output.txt":"out1"}}]`))
			return
		}
		_, _ = w.Write([]byte(`[{"status":"Accepted","time":100000000,"runTime":800000000},{"status":"Accepted","time":40000000,"runTime":840000000,"fileIds":{"output.txt":"out2"}}]`))
	}))
	defer server.Close()
	client, err := NewClient(server.URL, server.Client())
	require.NoError(t, err)

	sb := NewSandbox(client, cfg).WithVerify(&Verify{Threshold: 0.95})
	res, err := sb.InteractFiles(t.Context(), Executable{PrimaryFileID: "sol"}, "c", Jury{Executable: Executable{PrimaryFileID: "intr"}, Language: "c"}, 0, FileID("in1"), File{}, nil, solLimits, auxLimits)
	require.NoError(t, err)
	require.Len(t, calls, 2)
	assert.Equal(t, uint64(1200*time.Millisecond), calls[0].Cmd[0].CPULimit)
	assert.Equal(t, uint64(4*time.Second), calls[0].Cmd[1].ClockLimit)
	assert.Equal(t, StatusOK, res.Status)
	assert.Equal(t, "out2", res.OutputID)
	assert.Equal(t, []string{"out1"}, deleted)
}

func TestWithOvershoot(t *testing.T) {
	assert.Equal(t, FileRunLimits{CPU: 250 * time.Millisecond, Wall: 250 * time.Millisecond}, withOvershoot(FileRunLimits{CPU: 50 * time.Millisecond, Wall: 150 * time.Millisecond}))
	assert.Equal(t, FileRunLimits{CPU: 5500 * time.Millisecond, Wall: 15 * time.Second}, withOvershoot(FileRunLimits{CPU: 5 * time.Second, Wall: 15 * time.Second}))
	assert.Equal(t, FileRunLimits{CPU: 16 * time.Second, Wall: 45 * time.Second}, withOvershoot(FileRunLimits{CPU: 15 * time.Second, Wall: 45 * time.Second}))
	assert.Equal(t, FileRunLimits{CPU: 0, Wall: time.Second}, withOvershoot(FileRunLimits{CPU: 0, Wall: time.Second}))
	assert.Equal(t, FileRunLimits{CPU: time.Second, Wall: 0}, withOvershoot(FileRunLimits{CPU: time.Second, Wall: 0}))
}

func TestInteractFilesClockLimitIsILE(t *testing.T) {
	solLimits := FileRunLimits{CPU: time.Second, Wall: 3 * time.Second, Memory: 64 * bytesize.MiB, Processes: 1, Output: bytesize.KiB, Diagnostic: bytesize.KiB}
	auxLimits := FileRunLimits{CPU: 2 * time.Second, Wall: 4 * time.Second, Memory: 64 * bytesize.MiB, Processes: 1, Output: bytesize.KiB, Diagnostic: bytesize.KiB}
	cfg := &Config{Langs: map[string]Language{"c": {Type: "compiler", CompileFile: "a.out", Execute: "${dir}/${name}"}}}

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`[{"status":"Time Limit Exceeded","time":20000000,"runTime":3000000000},{"status":"Accepted","time":10000000,"runTime":3000000000}]`))
	}))
	defer server.Close()
	client, err := NewClient(server.URL, server.Client())
	require.NoError(t, err)

	res, err := NewSandbox(client, cfg).InteractFiles(t.Context(), Executable{PrimaryFileID: "sol"}, "c", Jury{Executable: Executable{PrimaryFileID: "intr"}, Language: "c"}, 0, FileID("in1"), File{}, nil, solLimits, auxLimits)
	require.NoError(t, err)
	assert.Equal(t, StatusILE, res.Status)
	assert.Equal(t, StatusILE, res.SolutionResult.Status)
	assert.Equal(t, 20*time.Millisecond, res.SolutionResult.Time)
}

func TestSoloRunBlocksConcurrentSharedRuns(t *testing.T) {
	limits := FileRunLimits{CPU: time.Second, Wall: 3 * time.Second, Memory: 64 * bytesize.MiB, Processes: 1, Output: bytesize.KiB, Diagnostic: bytesize.KiB}
	cfg := &Config{Langs: map[string]Language{"c": {Type: "compiler", CompileFile: "a.out", Execute: "${dir}/${name}"}}}

	var inFlight atomic.Int32
	soloStarted := make(chan struct{})
	releaseSolo := make(chan struct{})
	var sawOverlap atomic.Bool
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req request
		assert.NoError(t, json.NewDecoder(r.Body).Decode(&req))
		if inFlight.Add(1) > 1 {
			sawOverlap.Store(true)
		}
		defer inFlight.Add(-1)
		if req.Cmd[0].CopyIn["a.out"].FileID != nil && *req.Cmd[0].CopyIn["a.out"].FileID == "solo" {
			close(soloStarted)
			<-releaseSolo
		}
		_, _ = w.Write([]byte(`[{"status":"Accepted","time":100000000}]`))
	}))
	defer server.Close()
	client, err := NewClient(server.URL, server.Client())
	require.NoError(t, err)
	sb := NewSandbox(client, cfg)

	doneSolo := make(chan error, 1)
	go func() {
		_, err := sb.Solo().RunSolution(t.Context(), Executable{PrimaryFileID: "solo"}, "c", File{}, Streams{}, limits)
		doneSolo <- err
	}()
	<-soloStarted

	doneShared := make(chan error, 1)
	go func() {
		_, err := sb.RunSolution(t.Context(), Executable{PrimaryFileID: "shared"}, "c", File{}, Streams{}, limits)
		doneShared <- err
	}()
	select {
	case err := <-doneShared:
		t.Fatalf("shared run completed while solo run held the client: %v", err)
	case <-time.After(30 * time.Millisecond):
	}

	close(releaseSolo)
	require.NoError(t, <-doneSolo)
	require.NoError(t, <-doneShared)
	assert.False(t, sawOverlap.Load())
}
