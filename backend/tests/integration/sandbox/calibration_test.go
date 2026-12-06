//go:build integration

package sandbox_test

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/brawler2011/gate/backend/pkg/bytesize"
	"github.com/brawler2011/gate/backend/pkg/calibration"
	"github.com/brawler2011/gate/backend/pkg/cpuprofile"
	"github.com/brawler2011/gate/backend/pkg/sandbox"
	"github.com/brawler2011/gate/backend/tests/dbfixtures"
	"github.com/brawler2011/gate/backend/tests/judgeimage"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/wait"
)

// pinnedJudge starts go-judge with one run loop on each of CPUs 0 and 1.
func pinnedJudge(t *testing.T, ctx context.Context) (*sandbox.Client, *sandbox.FileTransport, *sandbox.Config) {
	t.Helper()
	image, err := judgeimage.Ref()
	require.NoError(t, err)
	req := testcontainers.ContainerRequest{
		Image:        image,
		ExposedPorts: []string{"5050/tcp"}, Privileged: true,
		Cmd:        []string{"-http-addr=0.0.0.0:5050", "-parallelism=2", "-cpuset=0,1", "-no-fallback"},
		WaitingFor: wait.ForHTTP("/version").WithPort("5050/tcp"),
	}
	c, err := testcontainers.GenericContainer(ctx, testcontainers.GenericContainerRequest{ContainerRequest: req, Started: true})
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, c.Terminate(context.Background(), testcontainers.StopTimeout(0))) })
	host, err := c.Host(ctx)
	require.NoError(t, err)
	port, err := c.MappedPort(ctx, "5050/tcp")
	require.NoError(t, err)
	base := fmt.Sprintf("http://%s:%s", host, port.Port())
	client, err := sandbox.NewClient(base, &http.Client{})
	require.NoError(t, err)
	files, err := sandbox.NewFileTransport(base, &http.Client{Timeout: time.Minute})
	require.NoError(t, err)
	cfg, err := sandbox.LoadConfig("../../../../judge/langs.toml", sandbox.VariantMinimal)
	require.NoError(t, err)
	return client, files, cfg
}

// The benchmark programs build with the judge image's compiler, and go-judge pins one run loop per listed core.
func TestIntegrationCalibration(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	client, files, cfg := pinnedJudge(t, ctx)

	probes, err := client.Probes(ctx, 2)
	require.NoError(t, err)
	assert.ElementsMatch(t, []string{"0", "1"}, []string{probes[0].CPUs, probes[1].CPUs})

	m, err := calibration.Measure(ctx, sandbox.NewSandbox(client, cfg), files, dbfixtures.BuildLimits(t).Compile, []int{0, 1}, 1)
	require.NoError(t, err)
	for _, profile := range calibration.Profiles {
		runs := m[profile]
		require.Len(t, runs, 2, profile)
		assert.ElementsMatch(t, []int{0, 1}, []int{runs[0].CPU, runs[1].CPU}, profile)
		for _, r := range runs {
			assert.Greater(t, r.Time, 10*time.Millisecond, profile)
		}
	}
}

// gate-meter counts a solution inside the sandbox; the solution can neither write the report nor open counters that would multiplex the meter's.
func TestIntegrationMeter(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	client, files, cfg := pinnedJudge(t, ctx)
	var report string
	sb := sandbox.NewSandbox(client, cfg).WithMeter(&sandbox.Meter{Events: cpuprofile.Zen3.Events(), Lost: func(error) {}, Excess: func(r string) (time.Duration, error) {
		report = r
		return 0, nil
	}})
	source := `#include <fcntl.h>
#include <linux/perf_event.h>
#include <stdio.h>
#include <string.h>
#include <sys/syscall.h>
#include <unistd.h>
int main(void) {
	char path[64];
	snprintf(path, sizeof path, "/proc/%d/fd/3", getppid());
	struct perf_event_attr a;
	memset(&a, 0, sizeof a);
	a.size = sizeof a;
	a.config = PERF_COUNT_HW_INSTRUCTIONS;
	a.exclude_kernel = 1;
	a.pinned = 1;
	long counter = syscall(SYS_perf_event_open, &a, 0, -1, -1, 0);
	volatile unsigned long s = 0;
	for (unsigned long i = 0; i < 100000000; i++) s += i;
	printf("%d %d\n", open(path, O_WRONLY) >= 0, counter >= 0);
	return 0;
}
`
	exe, err := sb.CompileWithLimits(ctx, []byte(source), "c", nil, dbfixtures.BuildLimits(t).Compile)
	require.NoError(t, err)
	limits := sandbox.FileRunLimits{CPU: 5 * time.Second, Wall: 10 * time.Second, Memory: 64 * bytesize.MiB, Processes: 1, Output: bytesize.KiB, Diagnostic: bytesize.KiB}
	r, err := sb.RunSolution(ctx, exe, "c", sandbox.File{}, sandbox.Streams{}, limits)
	require.NoError(t, err)
	if msg, ok := strings.CutPrefix(report, "error: perf_event_open: "); ok {
		t.Skipf("this host has no PMU for the meter: %s", msg)
	}
	require.Equal(t, sandbox.StatusOK, r.Status, string(r.Stderr))
	values, err := cpuprofile.ParseReport(report, 6)
	require.NoError(t, err, "report %q", report)
	assert.Greater(t, values[0], uint64(100_000_000), "user cycles of the loop")
	output, _, err := files.Preview(ctx, r.OutputID, 64)
	require.NoError(t, err)
	assert.Equal(t, "0 0\n", string(output), "the solution opened the meter's report or a counter")
}
