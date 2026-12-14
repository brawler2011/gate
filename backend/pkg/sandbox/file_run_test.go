package sandbox

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/brawler2011/gate/backend/pkg/bytesize"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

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
