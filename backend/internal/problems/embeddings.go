package problems

import (
	"context"
	"time"

	"github.com/brawler2011/gate/backend/pkg/logging"
)

func (uc *ProblemsUseCase) IndexNext(ctx context.Context) (bool, error) {
	job, err := uc.repo.PendingEmbedding(ctx)
	if err != nil || job == nil {
		return false, err
	}
	vector, err := uc.encode(ctx, "title: "+job.Title+" | text: "+job.Body)
	if err != nil {
		return false, err
	}
	return true, uc.repo.StoreEmbedding(ctx, job, vector)
}

func (uc *ProblemsUseCase) RunIndexer(ctx context.Context) error {
	for ctx.Err() == nil {
		worked, err := uc.IndexNext(ctx)
		if !worked || err != nil {
			waitForIndexRetry(ctx, err)
		}
	}
	return nil
}

func waitForIndexRetry(ctx context.Context, err error) {
	delay := 2 * time.Second
	if err != nil && ctx.Err() == nil {
		logging.Component("embeddings").WarnContext(ctx, "problem indexing paused", "error", err)
		delay = 15 * time.Second
	}
	select {
	case <-ctx.Done():
	case <-time.After(delay):
	}
}
