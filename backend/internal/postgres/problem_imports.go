package postgres

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	eventdata "github.com/brawler2011/gate/backend/internal/events"
	sqlc "github.com/brawler2011/gate/backend/internal/postgres/sqlc"
	model "github.com/brawler2011/gate/backend/internal/problems/model"
	"github.com/google/uuid"
)

func (r *ProblemDraftsRepo) CreateImport(ctx context.Context, imp model.ProblemImport, lease time.Time) error {
	stages, err := json.Marshal(imp.Stages)
	if err != nil {
		return fmt.Errorf("encode import stages: %w", err)
	}
	if err := sqlc.New(r.pool).CreateProblemImport(ctx, sqlc.CreateProblemImportParams{ID: imp.ID, OrganizationID: imp.OrganizationID, UserID: imp.UserID, ArchiveName: imp.ArchiveName, Stages: stages, LeaseUntil: lease}); err != nil {
		return dbError("create problem import", err)
	}
	return nil
}

func (r *ProblemDraftsRepo) UpdateImport(ctx context.Context, imp model.ProblemImport, lease time.Time) error {
	return updateImport(ctx, sqlc.New(r.pool), imp, lease)
}

func updateImport(ctx context.Context, q *sqlc.Queries, imp model.ProblemImport, lease time.Time) error {
	stages, err := json.Marshal(imp.Stages)
	if err != nil {
		return fmt.Errorf("encode import stages: %w", err)
	}
	var failure []byte
	if imp.Error != nil {
		if failure, err = json.Marshal(imp.Error); err != nil {
			return fmt.Errorf("encode import error: %w", err)
		}
	}
	ids := make([]uuid.UUID, len(imp.Problems))
	for i, p := range imp.Problems {
		ids[i] = p.ID
	}
	if err := q.UpdateProblemImport(ctx, sqlc.UpdateProblemImportParams{ID: imp.ID, Status: imp.Status, Stages: stages, Error: failure, ProblemIds: ids, LeaseUntil: lease}); err != nil {
		return dbError("update problem import", err)
	}
	payload, err := json.Marshal(eventdata.Notice{Type: model.ProblemImportUpdated, ID: imp.ID})
	if err != nil {
		return fmt.Errorf("encode notice: %w", err)
	}
	if err := q.NotifyEvents(ctx, string(payload)); err != nil {
		return dbError("notify", err)
	}
	return nil
}

func (r *ProblemDraftsRepo) GetImport(ctx context.Context, id uuid.UUID) (model.ProblemImport, error) {
	q := sqlc.New(r.pool)
	row, err := q.GetProblemImport(ctx, id)
	if err != nil {
		return model.ProblemImport{}, dbError("get problem import", err)
	}
	imp := model.ProblemImport{ID: row.ID, OrganizationID: row.OrganizationID, UserID: row.UserID, ArchiveName: row.ArchiveName, Status: row.Status, CreatedAt: row.CreatedAt, FinishedAt: row.FinishedAt, Problems: []model.ImportedProblem{}}
	if row.Interrupted {
		imp.Status = model.ImportInterrupted
	}
	if err := json.Unmarshal(row.Stages, &imp.Stages); err != nil {
		return model.ProblemImport{}, fmt.Errorf("decode import stages: %w", err)
	}
	if row.Error != nil {
		imp.Error = &model.ImportError{}
		if err := json.Unmarshal(row.Error, imp.Error); err != nil {
			return model.ProblemImport{}, fmt.Errorf("decode import error: %w", err)
		}
	}
	problems, err := q.ListImportedProblems(ctx, row.ProblemIds)
	if err != nil {
		return model.ProblemImport{}, dbError("list imported problems", err)
	}
	for _, p := range problems {
		imp.Problems = append(imp.Problems, model.ImportedProblem{ID: p.ProblemID, Title: p.Title})
	}
	return imp, nil
}
