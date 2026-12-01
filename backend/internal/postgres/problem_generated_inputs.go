package postgres

import (
	"context"
	"encoding/json"

	sqlc "github.com/brawler2011/gate/backend/internal/postgres/sqlc"
	model "github.com/brawler2011/gate/backend/internal/problems/model"
	"github.com/brawler2011/gate/backend/pkg"
	"github.com/google/uuid"
)

func (r *ProblemDraftsRepo) RecordGeneratedInputs(ctx context.Context, id, token uuid.UUID, inputs []model.GeneratedInput) error {
	if len(inputs) == 0 {
		return nil
	}
	tx, err := beginReadCommitted(ctx, r.pool)
	if err != nil {
		return err
	}
	defer rollback(ctx, tx)
	q := sqlc.New(tx)
	row, err := q.LockProblemBuild(ctx, id)
	if err != nil {
		return dbError("save generated inputs", err)
	}
	b, err := mapProblemBuild(row)
	if err != nil {
		return err
	}
	d := &b.Snapshot.Draft
	digests, err := libraryDigests(ctx, q, *d)
	if err != nil {
		return err
	}
	byID := map[uuid.UUID]*model.DraftTest{}
	for i := range d.Tests {
		byID[d.Tests[i].ID] = &d.Tests[i]
	}
	objects := make([]model.StoredObject, 0, len(inputs))
	for _, input := range inputs {
		t, ok := byID[input.TestID]
		o := input.Object
		if !ok || t.Input.Mode != "generator" || o.OrganizationID != b.OrganizationID || o.Purpose != "test-input" || o.Size < 0 || o.Size > int64(b.Snapshot.Limits.ObjectBytes) {
			return pkg.ErrInvalid
		}
		key, err := d.GenerationKey(t.Input, digests)
		if err != nil {
			return err
		}
		if t.Input.ObjectID != nil && t.Input.Key == key {
			return pkg.ErrInvalid
		}
		t.Input.ObjectID, t.Input.Key = &o.ID, key
		objects = append(objects, o)
	}
	if err := insertObjects(ctx, tx, objects); err != nil {
		return err
	}
	// Retrying a build must reuse the inputs even if its author has since edited the draft.
	b.Snapshot.InputObjects = d.InputObjects()
	snapshot, err := json.Marshal(b.Snapshot)
	if err != nil {
		return dbError("encode generated inputs snapshot", err)
	}
	revision, err := q.LockProblemDraft(ctx, b.ProblemID)
	if err != nil {
		return dbError("save generated inputs", err)
	}
	if revision == b.Revision {
		current, err := readProblemDraft(ctx, q, b.ProblemID)
		if err != nil {
			return err
		}
		known := append(current.InputObjects(), objectIDs(objects)...)
		for i := range current.Tests {
			if saved, ok := byID[current.Tests[i].ID]; ok {
				current.Tests[i].Input = saved.Input
			}
		}
		current.Revision++
		if err := writeDraft(ctx, tx, current, known); err != nil {
			return err
		}
	}
	n, err := q.RecordBuildInputs(ctx, sqlc.RecordBuildInputsParams{ID: id, Token: &token, Snapshot: snapshot})
	if err != nil {
		return dbError("record generated inputs snapshot", err)
	}
	if n != 1 {
		return pkg.ErrConflict
	}
	return commitTx(ctx, tx)
}
