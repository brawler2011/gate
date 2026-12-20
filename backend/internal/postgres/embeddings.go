package postgres

import (
	"context"
	"errors"

	"github.com/brawler2011/gate/backend/internal/postgres/sqlc"
	problemsmodel "github.com/brawler2011/gate/backend/internal/problems/model"
	"github.com/jackc/pgx/v5"
	"github.com/pgvector/pgvector-go"
)

func (r *ProblemsRepo) PendingEmbedding(ctx context.Context) (*problemsmodel.EmbeddingJob, error) {
	row, err := r.queries.PendingEmbedding(ctx)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, dbError("read pending embedding", err)
	}
	return &problemsmodel.EmbeddingJob{ProblemID: row.ProblemID, Generation: row.Generation, Title: row.Title, Body: row.Body}, nil
}

func (r *ProblemsRepo) StoreEmbedding(ctx context.Context, job *problemsmodel.EmbeddingJob, vector []float32) error {
	return dbError("store embedding", r.queries.StoreEmbedding(ctx, sqlc.StoreEmbeddingParams{ProblemID: job.ProblemID, Generation: job.Generation, Value: pgvector.NewVector(vector).String()}))
}
