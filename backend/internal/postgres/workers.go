package postgres

import (
	"context"
	"time"
	"uuid"

	judgingmodel "github.com/brawler2011/gate/backend/internal/judging/model"
	sqlc "github.com/brawler2011/gate/backend/internal/postgres/sqlc"
	"github.com/jackc/pgx/v5/pgxpool"
)

const WorkerStaleAfter = 45 * time.Second

type WorkersRepo struct {
	pool    *pgxpool.Pool
	queries *sqlc.Queries
}

func NewWorkersRepo(pool *pgxpool.Pool) *WorkersRepo {
	return &WorkersRepo{pool: pool, queries: sqlc.New(pool)}
}

func (r *WorkersRepo) UpsertHeartbeat(ctx context.Context, w judgingmodel.WorkerStatus) error {
	reasons := w.Reasons
	if reasons == nil {
		reasons = []string{}
	}
	if err := r.queries.UpsertWorkerHeartbeat(ctx, sqlc.UpsertWorkerHeartbeatParams{
		ID:               w.ID,
		Hostname:         w.Hostname,
		Mode:             w.Mode,
		Ready:            w.Ready,
		Reasons:          reasons,
		JudgeImageDigest: w.JudgeImageDigest,
		Concurrency:      w.Concurrency,
	}); err != nil {
		return dbError("upsert worker heartbeat", err)
	}
	return nil
}

func (r *WorkersRepo) DeleteHeartbeat(ctx context.Context, id uuid.UUID) error {
	if err := r.queries.DeleteWorkerHeartbeat(ctx, id); err != nil {
		return dbError("delete worker heartbeat", err)
	}
	return nil
}

func (r *WorkersRepo) PruneStale(ctx context.Context) error {
	if err := r.queries.PruneStaleWorkers(ctx); err != nil {
		return dbError("prune stale workers", err)
	}
	return nil
}

func (r *WorkersRepo) HasReadyWorker(ctx context.Context) (bool, error) {
	ready, err := r.queries.HasReadyWorker(ctx, WorkerStaleAfter.Seconds())
	if err != nil {
		return false, dbError("check ready worker", err)
	}
	return ready, nil
}

func (r *WorkersRepo) SystemStatus(ctx context.Context) (judgingmodel.SystemStatus, error) {
	return readSnapshot(ctx, r.pool, func(q *sqlc.Queries) (judgingmodel.SystemStatus, error) {
		rows, err := q.ListActiveWorkers(ctx, WorkerStaleAfter.Seconds())
		if err != nil {
			return judgingmodel.SystemStatus{}, dbError("list active workers", err)
		}
		queues, err := q.GetQueueStatus(ctx)
		if err != nil {
			return judgingmodel.SystemStatus{}, dbError("get queue status", err)
		}
		workers := make([]judgingmodel.WorkerStatus, 0, len(rows))
		anyReady := false
		for _, row := range rows {
			if row.Ready {
				anyReady = true
			}
			reasons := row.Reasons
			if reasons == nil {
				reasons = []string{}
			}
			workers = append(workers, judgingmodel.WorkerStatus{
				ID:               row.ID,
				Hostname:         row.Hostname,
				Mode:             row.Mode,
				Ready:            row.Ready,
				Reasons:          reasons,
				JudgeImageDigest: row.JudgeImageDigest,
				Concurrency:      row.Concurrency,
				StartedAt:        row.StartedAt,
				LastSeenAt:       row.LastSeenAt,
			})
		}
		return judgingmodel.SystemStatus{
			Ready:   anyReady,
			Workers: workers,
			JudgeQueue: judgingmodel.QueueStatus{
				Pending:              queues.JudgePending,
				Running:              queues.JudgeRunning,
				OldestPendingSeconds: nonNegativePtr(queues.JudgeOldestPendingSeconds),
			},
			BuildQueue: judgingmodel.QueueStatus{
				Pending:              queues.BuildPending,
				Running:              queues.BuildRunning,
				OldestPendingSeconds: nonNegativePtr(queues.BuildOldestPendingSeconds),
			},
		}, nil
	})
}

func nonNegativePtr(v float64) *float64 {
	if v < 0 {
		return nil
	}
	return &v
}
