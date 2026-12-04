package postgres

import (
	"context"
	"time"

	"github.com/brawler2011/gate/backend/internal/access"
	accessmodel "github.com/brawler2011/gate/backend/internal/access/model"
	sqlc "github.com/brawler2011/gate/backend/internal/postgres/sqlc"
	model "github.com/brawler2011/gate/backend/internal/problems/model"
	"github.com/brawler2011/gate/backend/pkg"
	"github.com/google/uuid"
)

// FinalizeCreate creates the problems together, so an archive of several imports whole or not at all; imp, if any, records them.
func (r *ProblemDraftsRepo) FinalizeCreate(ctx context.Context, org, user uuid.UUID, created []model.CreatedDraft, imp *model.ProblemImport) error {
	for i := range created {
		if err := created[i].Draft.ComputeScores(); err != nil {
			return pkg.Wrap(pkg.ErrInvalid, err, "invalid weights")
		}
		if err := created[i].Draft.Validate(r.quotas); err != nil {
			return pkg.Wrap(pkg.ErrInvalid, err, "invalid template")
		}
	}
	_, err := serializableRetry(func() (struct{}, error) { return struct{}{}, r.finalizeCreate(ctx, org, user, created, imp) })
	return err
}

func (r *ProblemDraftsRepo) finalizeCreate(ctx context.Context, org, user uuid.UUID, created []model.CreatedDraft, imp *model.ProblemImport) error {
	tx, err := beginSerializable(ctx, r.pool)
	if err != nil {
		return err
	}
	defer rollback(ctx, tx)
	q := sqlc.New(tx)
	if _, err := access.Organization(ctx, commandAccess(q), org, accessmodel.OrganizationCreate); err != nil {
		return err
	}
	repo := &ProblemsRepo{queries: q}
	for _, c := range created {
		draft := c.Draft
		if err := repo.CreateProblem(ctx, &model.CreateProblemParams{ID: draft.ProblemID, OrganizationID: org, Title: draft.Title, ShortName: draft.ShortName, Visibility: model.ProblemVisibilityPrivate}); err != nil {
			return err
		}
		if err := repo.CreateProblemMember(ctx, &model.CreateProblemMemberParams{ProblemID: draft.ProblemID, UserID: user, Role: accessmodel.ProblemOwner}); err != nil {
			return err
		}
		if err := insertObjects(ctx, tx, c.Objects); err != nil {
			return err
		}
		if err := writeDraft(ctx, tx, draft, objectIDs(c.Objects)); err != nil {
			return err
		}
	}
	if imp != nil {
		if err := updateImport(ctx, q, *imp, time.Now()); err != nil {
			return err
		}
	}
	return commitTx(ctx, tx)
}
