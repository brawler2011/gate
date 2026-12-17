package judging

import (
	"context"
	"fmt"
	"log/slog"
	"runtime/debug"
	"sync"
	"time"

	judgingmodel "github.com/brawler2011/gate/backend/internal/judging/model"
)

const (
	// Wakeups are best-effort, so idle workers also poll.
	pollInterval = 5 * time.Second
	retryDelay   = 5 * time.Second
	judgeTimeout = 5 * time.Minute
)

// Gate holds jobs in the queue while the host is unfit to judge.
type Gate interface {
	// WaitReady blocks until initial host checks finish or ctx is canceled, then reports whether judging is open.
	WaitReady(ctx context.Context) bool
	// Admit checks the host right before taking a job.
	Admit(ctx context.Context) bool
}

type Worker struct {
	Jobs    Jobs
	Judge   *JudgeUseCase
	Workers int
	Gate    Gate
	// Wake receives a value when a job may have become pending.
	Wake   <-chan struct{}
	Logger *slog.Logger
}

func (w *Worker) Run(ctx context.Context) error {
	w.Logger.Info("starting judge worker", "worker_count", w.Workers)
	var wg sync.WaitGroup
	for i := range w.Workers {
		wg.Go(func() { w.loop(ctx, w.Logger.With("worker_id", i)) })
	}
	wg.Wait()
	return nil
}

func (w *Worker) loop(ctx context.Context, logger *slog.Logger) {
	if !w.Gate.WaitReady(ctx) {
		<-ctx.Done()
		return
	}
	for ctx.Err() == nil {
		if !w.Gate.Admit(ctx) {
			<-ctx.Done()
			return
		}
		job, ok, err := w.Jobs.ClaimNext(ctx)
		if err != nil {
			logger.ErrorContext(ctx, "claim judge job", "error", err)
			sleep(ctx, nil, retryDelay)
			continue
		}
		if !ok {
			sleep(ctx, w.Wake, pollInterval)
			continue
		}
		_ = w.judge(ctx, job, logger.With("submission_id", job.SubmissionID, "job_id", job.ID, "attempt", job.Attempt))
	}
}

func (w *Worker) judge(ctx context.Context, job judgingmodel.Job, logger *slog.Logger) (err error) {
	ctx, cancel := context.WithTimeout(ctx, judgeTimeout)
	defer cancel()
	logger.InfoContext(ctx, "submission_judging_started", "event", "submission_judging_started", "queue_wait_ms", time.Since(job.CreatedAt).Milliseconds())
	start := time.Now()
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("judging panicked: %v\n%s", r, debug.Stack())
		}
		if err != nil {
			logger.ErrorContext(ctx, "submission_judging_failed", "event", "submission_judging_failed", "error", err, "duration_ms", time.Since(start).Milliseconds())
			return
		}
		logger.InfoContext(ctx, "submission_judging_completed", "event", "submission_judging_completed", "duration_ms", time.Since(start).Milliseconds())
	}()
	return w.Judge.JudgeSubmission(ctx, job)
}

func sleep(ctx context.Context, wake <-chan struct{}, d time.Duration) {
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
	case <-wake:
	case <-timer.C:
	}
}
