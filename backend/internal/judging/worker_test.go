package judging

import (
	"context"
	"log/slog"
	"sync/atomic"
	"testing"
	"time"

	judgingmodel "github.com/brawler2011/gate/backend/internal/judging/model"
	"github.com/stretchr/testify/require"
)

type spyJobs struct {
	Jobs
	claims atomic.Int32
}

func (s *spyJobs) ClaimNext(context.Context) (judgingmodel.Job, bool, error) {
	s.claims.Add(1)
	return judgingmodel.Job{}, false, nil
}

type rejectAdmitGate struct{ called chan struct{} }

func (g rejectAdmitGate) WaitReady(context.Context) bool { return true }
func (g rejectAdmitGate) Admit(context.Context) bool {
	select {
	case g.called <- struct{}{}:
	default:
	}
	return false
}

func TestWorkerChecksAdmitBeforeClaimNext(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()

	jobs := &spyJobs{}
	gate := rejectAdmitGate{called: make(chan struct{}, 1)}
	w := &Worker{Jobs: jobs, Workers: 1, Gate: gate, Logger: slog.Default()}

	done := make(chan error, 1)
	go func() { done <- w.Run(ctx) }()

	select {
	case <-gate.called:
	case <-time.After(time.Second):
		t.Fatal("Admit was not called")
	}
	cancel()
	require.NoError(t, <-done)
	require.Zero(t, jobs.claims.Load(), "ClaimNext must not be called when Admit rejects")
}
