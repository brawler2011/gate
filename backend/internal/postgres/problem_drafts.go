package postgres

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"uuid"

	sqlc "github.com/brawler2011/gate/backend/internal/postgres/sqlc"
	model "github.com/brawler2011/gate/backend/internal/problems/model"
	"github.com/brawler2011/gate/backend/pkg"
	"github.com/brawler2011/gate/backend/pkg/formats/spec"
	"github.com/jackc/pgx/v5/pgxpool"
)

type ProblemDraftsRepo struct {
	pool   *pgxpool.Pool
	q      *sqlc.Queries
	quotas model.DraftQuotas
}

func NewProblemDraftsRepo(pool *pgxpool.Pool, quotas model.DraftQuotas) *ProblemDraftsRepo {
	return &ProblemDraftsRepo{pool: pool, quotas: quotas}
}

func (r *ProblemDraftsRepo) inSerializable(ctx context.Context, fn func(*sqlc.Queries) error) error {
	if r.q != nil {
		return fn(r.q)
	}
	return inSerializableTx(ctx, r.pool, fn)
}

func readProblemDraft(ctx context.Context, q *sqlc.Queries, id uuid.UUID) (model.Draft, error) {
	row, err := q.ReadProblemDraft(ctx, id)
	if err != nil {
		return model.Draft{}, dbError("read problem draft", err)
	}
	d := model.Draft{ProblemID: row.ProblemID, Revision: row.Revision, Title: row.Title, Type: row.Type, Grading: row.Grading,
		TimeLimitMs: widen(row.TimeLimitMs), MemoryLimitMb: int(row.MemoryLimitMb), MaxScore: row.MaxScore}
	if err := json.Unmarshal(row.Content, &d.DraftContent); err != nil {
		return d, dbError("decode draft content", err)
	}
	d.Normalize()
	return d, nil
}

func (r *ProblemDraftsRepo) GetDraft(ctx context.Context, id uuid.UUID) (model.Draft, error) {
	return readProblemDraft(ctx, sqlc.New(r.pool), id)
}

func (r *ProblemDraftsRepo) SaveDraft(ctx context.Context, draft model.Draft) (model.Draft, error) {
	if err := draft.ComputeScores(); err != nil {
		return model.Draft{}, pkg.Wrap(pkg.ErrInvalid, err, "invalid weights")
	}
	var saved model.Draft
	err := r.inSerializable(ctx, func(q *sqlc.Queries) error {
		var err error
		saved, err = r.saveDraft(ctx, q, draft)
		return err
	})
	return saved, err
}

func (r *ProblemDraftsRepo) ReplaceDraft(ctx context.Context, draft model.Draft, objects []model.StoredObject) (model.Draft, error) {
	if err := draft.ComputeScores(); err != nil {
		return model.Draft{}, pkg.Wrap(pkg.ErrInvalid, err, "invalid weights")
	}
	var saved model.Draft
	err := r.inSerializable(ctx, func(q *sqlc.Queries) error {
		revision, err := q.LockProblemDraft(ctx, draft.ProblemID)
		if err != nil {
			return dbError("replace draft", err)
		}
		if revision != draft.Revision {
			return pkg.ErrStaleRevision
		}
		if err := draft.Validate(r.quotas); err != nil {
			return pkg.Wrap(pkg.ErrInvalid, err, "invalid draft")
		}
		if err := insertObjects(ctx, q, objects); err != nil {
			return err
		}
		draft.Revision++
		if err := writeDraft(ctx, q, draft, objectIDs(objects)); err != nil {
			return err
		}
		saved = draft
		return nil
	})
	return saved, err
}

func (r *ProblemDraftsRepo) saveDraft(ctx context.Context, q *sqlc.Queries, draft model.Draft) (model.Draft, error) {
	revision, err := q.LockProblemDraft(ctx, draft.ProblemID)
	if err != nil {
		return model.Draft{}, dbError("save draft", err)
	}
	if revision != draft.Revision {
		return model.Draft{}, pkg.ErrStaleRevision
	}
	current, err := readProblemDraft(ctx, q, draft.ProblemID)
	if err != nil {
		return model.Draft{}, err
	}
	// Restore server-managed generation keys before Validate; ReconcileInputs then verifies or clears them.
	oldInputs := make(map[uuid.UUID]model.DraftInput, len(current.Tests))
	for _, t := range current.Tests {
		oldInputs[t.ID] = t.Input
	}
	for i := range draft.Tests {
		in, p := &draft.Tests[i].Input, oldInputs[draft.Tests[i].ID]
		if in.Mode == "generator" && in.ObjectID != nil && p.Mode == "generator" && p.ObjectID != nil && *in.ObjectID == *p.ObjectID {
			in.Key = p.Key
		}
	}
	if err := draft.Validate(r.quotas); err != nil {
		return model.Draft{}, pkg.Wrap(pkg.ErrInvalid, err, "invalid draft")
	}
	digests, err := libraryDigests(ctx, q, draft)
	if err != nil {
		return model.Draft{}, err
	}
	if err := draft.ReconcileInputs(current, digests); err != nil {
		return model.Draft{}, pkg.Wrap(pkg.ErrInvalid, err, "invalid generation recipe")
	}
	known, err := q.DraftObjectIDs(ctx, draft.ProblemID)
	if err != nil {
		return model.Draft{}, dbError("save draft", err)
	}
	draft.Revision++
	if err := writeDraft(ctx, q, draft, known); err != nil {
		return model.Draft{}, err
	}
	return draft, nil
}

func libraryDigests(ctx context.Context, q *sqlc.Queries, d model.Draft) (map[uuid.UUID]string, error) {
	ids := []uuid.UUID{}
	add := func(files model.DraftFiles) {
		for _, f := range files {
			if f.ObjectID != nil {
				ids = append(ids, *f.ObjectID)
			}
		}
	}
	add(d.Library)
	d.Programs(func(_ string, p *model.DraftProgram) { add(p.Files) })
	digests := map[uuid.UUID]string{}
	if len(ids) == 0 {
		return digests, nil
	}
	objects, err := q.ListStoredObjects(ctx, ids)
	if err != nil {
		return nil, dbError("read library digests", err)
	}
	for _, o := range objects {
		digests[o.ID] = o.Sha256
	}
	return digests, nil
}

// writeDraft accepts only objects in known, so a reference is always created with its object or copied from a live one,
// which object GC relies on.
func writeDraft(ctx context.Context, q *sqlc.Queries, d model.Draft, known []uuid.UUID) error {
	d.Normalize()
	objects := d.InputObjects()
	for _, id := range objects {
		if !slices.Contains(known, id) {
			return pkg.Wrap(pkg.ErrConflict, nil, "object "+id.String()+" is not part of this draft")
		}
	}
	content, err := json.Marshal(d.DraftContent)
	if err != nil {
		return dbError("encode draft content", err)
	}
	var titles, body []string
	if o := d.Origin; o != nil {
		titles = append(titles, o.Name, o.ID)
	}
	for _, st := range d.Statements {
		titles = append(titles, st.Title)
		body = append(body, st.Legend, st.Input, st.Output, st.Notes, st.Interaction, st.Scoring)
	}
	if err := q.UpdateProblemDraftRow(ctx, sqlc.UpdateProblemDraftRowParams{
		ProblemID: d.ProblemID, Revision: d.Revision, Title: d.Title, Type: d.Type, Grading: d.Grading,
		TimeLimitMs: narrow(d.TimeLimitMs), MemoryLimitMb: int32(d.MemoryLimitMb), MaxScore: d.MaxScore, //nolint:gosec // validated against quotas
		Content: content, ObjectIds: objects,
		SearchTitles: strings.Join(titles, " "), SearchBody: strings.Join(body, " "), SearchTags: spec.SearchTags(d.Tags),
	}); err != nil {
		return dbError("update draft", err)
	}
	return nil
}

func widen(v *int32) *int {
	if v == nil {
		return nil
	}
	n := int(*v)
	return &n
}

func narrow(v *int) *int32 {
	if v == nil {
		return nil
	}
	n := int32(*v) //nolint:gosec // validated against quotas
	return &n
}
