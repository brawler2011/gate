package judging

import (
	"context"
	"log/slog"
	"time"
	"uuid"

	judgingmodel "github.com/brawler2011/gate/backend/internal/judging/model"
)

const DefaultHeartbeatInterval = 15 * time.Second

type WorkerHeartbeatStore interface {
	UpsertHeartbeat(ctx context.Context, status judgingmodel.WorkerStatus) error
	DeleteHeartbeat(ctx context.Context, id uuid.UUID) error
	PruneStale(ctx context.Context) error
}

type WorkerHeartbeat struct {
	Store            WorkerHeartbeatStore
	ID               uuid.UUID
	Hostname         string
	Mode             string
	JudgeImageDigest string
	Concurrency      int32
	Status           func() (bool, []string)
	Wake             <-chan struct{}
	Interval         time.Duration
	Logger           *slog.Logger
}

func (h *WorkerHeartbeat) Run(ctx context.Context) error {
	interval := h.Interval
	if interval <= 0 {
		interval = DefaultHeartbeatInterval
	}
	logger := h.Logger
	if logger == nil {
		logger = slog.Default()
	}

	h.beat(ctx, logger)
	if err := h.Store.PruneStale(ctx); err != nil && ctx.Err() == nil {
		logger.WarnContext(ctx, "prune stale workers failed", "error", err)
	}

	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			shutdownCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 3*time.Second)
			defer cancel()
			if err := h.Store.DeleteHeartbeat(shutdownCtx, h.ID); err != nil {
				logger.WarnContext(shutdownCtx, "delete worker heartbeat failed", "error", err)
			}
			return nil
		case <-ticker.C:
			h.beat(ctx, logger)
		case <-h.Wake:
			h.beat(ctx, logger)
		}
	}
}

func (h *WorkerHeartbeat) beat(ctx context.Context, logger *slog.Logger) {
	ready, reasons := h.Status()
	err := h.Store.UpsertHeartbeat(ctx, judgingmodel.WorkerStatus{
		ID:               h.ID,
		Hostname:         h.Hostname,
		Mode:             h.Mode,
		Ready:            ready,
		Reasons:          reasons,
		JudgeImageDigest: h.JudgeImageDigest,
		Concurrency:      h.Concurrency,
	})
	if err != nil && ctx.Err() == nil {
		logger.WarnContext(ctx, "worker heartbeat failed", "error", err)
	}
}
