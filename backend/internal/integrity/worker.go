package integrity

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"time"
	"uuid"

	contestsmodel "github.com/brawler2011/gate/backend/internal/contests/model"
)

const disabledMessage = "contest integrity analysis is not configured"

type Job struct {
	Run
	LeaseUntil time.Time
}

// Inputs is a consistent snapshot of the contest before any HTTP work starts.
type Inputs struct {
	Contest      contestsmodel.Contest
	Problems     []contestsmodel.ContestProblem
	Participants []contestsmodel.ScoreboardItem
	Submissions  []Submission
	References   []Reference
}

type Result struct {
	Summary, Report json.RawMessage
	ErrorMessage    string
}

type Queue interface {
	ClaimRun(context.Context, time.Duration) (*Job, error)
	LoadInputs(context.Context, uuid.UUID) (Inputs, error)
	FinishRun(context.Context, Job, Result) error
}

type Worker struct {
	Queue  Queue
	Client *Client
	Poll   time.Duration
	Logger *slog.Logger
}

const analysisLease = 10 * time.Minute

func (w *Worker) Run(ctx context.Context) error {
	for ctx.Err() == nil {
		job, err := w.Queue.ClaimRun(ctx, analysisLease)
		if err != nil && ctx.Err() == nil {
			w.Logger.ErrorContext(ctx, "claim integrity run", "error", err)
		}
		if job != nil {
			w.process(ctx, *job)
			continue
		}
		select {
		case <-ctx.Done():
		case <-time.After(w.Poll):
		}
	}
	return nil
}

func (w *Worker) process(ctx context.Context, job Job) {
	work, cancel := context.WithTimeout(ctx, analysisLease-10*time.Second)
	result, err := w.analyze(work, job)
	cancel()
	if ctx.Err() != nil {
		// Leave the lease for another worker on shutdown.
		return
	}
	log := w.Logger.With("contest_id", job.ContestID, "run_id", job.ID)
	if err != nil {
		log.WarnContext(ctx, "integrity analysis failed", "error", err)
		result = Result{ErrorMessage: "integrity analysis failed"}
		switch {
		case w.Client.URL == "":
			result.ErrorMessage = disabledMessage
		case errors.Is(err, context.DeadlineExceeded):
			result.ErrorMessage = "integrity analysis timed out"
		case errors.Is(err, errPayloadTooLarge):
			result.ErrorMessage = errPayloadTooLarge.Error()
		case errors.Is(err, errInvalidReport):
			result.ErrorMessage = errInvalidReport.Error()
		}
	}
	finish, stop := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer stop()
	if err := w.Queue.FinishRun(finish, job, result); err != nil {
		log.ErrorContext(ctx, "finish integrity run", "error", err)
	}
}

func (w *Worker) analyze(ctx context.Context, job Job) (Result, error) {
	if w.Client.URL == "" {
		return Result{}, errors.New(disabledMessage)
	}
	inputs, err := w.Queue.LoadInputs(ctx, job.ContestID)
	if err != nil {
		return Result{}, err
	}
	return w.Client.analyze(ctx, payload(job.Run, inputs))
}
