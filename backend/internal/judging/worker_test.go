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

type stubGate struct {
	waitReady func(context.Context) bool
	admit     func(context.Context) bool
}

func (g stubGate) WaitReady(ctx context.Context) bool { return g.waitReady(ctx) }
func (g stubGate) Admit(ctx context.Context) bool     { return g.admit(ctx) }

func TestWorkerChecksAdmitBeforeClaimNext(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()

	jobs := &spyJobs{}
	admitCalled := make(chan struct{}, 1)
	w := &Worker{
		Jobs:    jobs,
		Workers: 1,
		Gate: stubGate{
			waitReady: func(context.Context) bool { return true },
			admit: func(context.Context) bool {
				select {
				case admitCalled <- struct{}{}:
				default:
				}
				return false
			},
		},
		Logger: slog.Default(),
	}

	done := make(chan error, 1)
	go func() { done <- w.Run(ctx) }()

	select {
	case <-admitCalled:
	case <-time.After(time.Second):
		t.Fatal("Admit was not called")
	}

	// Worker should stay parked without claiming any jobs until ctx is canceled.
	time.Sleep(30 * time.Millisecond)
	require.Zero(t, jobs.claims.Load(), "ClaimNext must not be called when Admit rejects")

	cancel()
	select {
	case err := <-done:
		require.NoError(t, err)
	case <-time.After(time.Second):
		t.Fatal("worker did not exit on cancel")
	}
}

func TestWorkerWaitsForGateReady(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()

	jobs := &spyJobs{}
	ready := make(chan struct{})
	claimed := make(chan struct{}, 1)
	w := &Worker{
		Jobs:    jobs,
		Workers: 1,
		Gate: stubGate{
			waitReady: func(ctx context.Context) bool {
				select {
				case <-ready:
					return true
				case <-ctx.Done():
					return false
				}
			},
			admit: func(context.Context) bool {
				select {
				case claimed <- struct{}{}:
				default:
				}
				return true
			},
		},
		Logger: slog.Default(),
	}

	done := make(chan error, 1)
	go func() { done <- w.Run(ctx) }()

	time.Sleep(30 * time.Millisecond)
	require.Zero(t, jobs.claims.Load(), "ClaimNext must not be called before WaitReady unblocks")

	close(ready)
	select {
	case <-claimed:
	case <-time.After(time.Second):
		t.Fatal("worker did not proceed after WaitReady unblocked")
	}

	cancel()
	select {
	case err := <-done:
		require.NoError(t, err)
	case <-time.After(time.Second):
		t.Fatal("worker did not exit on cancel")
	}
}
