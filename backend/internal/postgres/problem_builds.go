package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"time"
	"uuid"

	sqlc "github.com/brawler2011/gate/backend/internal/postgres/sqlc"
	model "github.com/brawler2011/gate/backend/internal/problems/model"
	"github.com/brawler2011/gate/backend/pkg"
	"github.com/jackc/pgx/v5"
)

type ProblemBuildOptions = model.BuildOptions

func (r *ProblemDraftsRepo) EnqueueBuild(ctx context.Context, id uuid.UUID, expected int64, options ProblemBuildOptions) (uuid.UUID, error) {
	if options.MaxAttempts < 1 || options.Duration <= 0 || options.Lease <= 0 {
		return uuid.Nil(), pkg.ErrInvalid
	}
	return serializableRetry(func() (uuid.UUID, error) { return r.enqueueBuild(ctx, id, expected, options) })
}

func (r *ProblemDraftsRepo) enqueueBuild(ctx context.Context, id uuid.UUID, expected int64, options ProblemBuildOptions) (uuid.UUID, error) {
	tx, err := beginSerializable(ctx, r.pool)
	if err != nil {
		return uuid.Nil(), err
	}
	defer rollback(ctx, tx)
	q := sqlc.New(tx)
	if err := authorizeEdit(ctx, q, id); err != nil {
		return uuid.Nil(), err
	}
	revision, err := q.LockProblemDraft(ctx, id)
	if err != nil {
		return uuid.Nil(), dbError("enqueue build", err)
	}
	if revision != expected {
		return uuid.Nil(), pkg.ErrStaleRevision
	}
	org, err := q.ProblemOrganizationID(ctx, id)
	if err != nil {
		return uuid.Nil(), dbError("enqueue build", err)
	}
	draft, err := readProblemDraft(ctx, q, id)
	if err != nil {
		return uuid.Nil(), err
	}
	if err := draft.ValidateBuild(r.quotas, options.Languages); err != nil {
		return uuid.Nil(), pkg.Wrap(pkg.ErrInvalid, err, "draft cannot be built")
	}
	snapshot := model.BuildSnapshot{OrganizationID: org, Draft: draft, Limits: options.Limits, InputObjects: draft.InputObjects()}
	data, err := json.Marshal(snapshot)
	if err != nil {
		return uuid.Nil(), dbError("encode build snapshot", err)
	}
	buildID := uuid.New()
	if err := q.InsertProblemBuild(ctx, sqlc.InsertProblemBuildParams{
		ID: buildID, ProblemID: id, OrganizationID: org, Revision: revision, Snapshot: data,
		MaxAttempts: int32(options.MaxAttempts), DurationMs: options.Duration.Milliseconds(), //nolint:gosec // validated small attempt count
	}); err != nil {
		return uuid.Nil(), dbError("insert build", err)
	}
	return buildID, commitTx(ctx, tx)
}

func mapProblemBuild(b sqlc.ProblemBuild) (model.ProblemBuild, error) {
	result := model.ProblemBuild{
		ProblemBuildMetadata: model.ProblemBuildMetadata{
			ID: b.ID, ProblemID: b.ProblemID, OrganizationID: b.OrganizationID, Revision: b.Revision,
			State: b.State, Attempt: int(b.Attempt), MaxAttempts: int(b.MaxAttempts),
			Deadline: b.Deadline, CreatedAt: b.CreatedAt, FinishedAt: b.FinishedAt,
		},
		LeaseToken: b.LeaseToken, LeaseDeadline: b.LeaseDeadline,
	}
	if err := json.Unmarshal(b.Snapshot, &result.Snapshot); err != nil {
		return result, dbError("decode build snapshot", err)
	}
	return result, nil
}

func (r *ProblemDraftsRepo) GetBuild(ctx context.Context, id uuid.UUID) (model.ProblemBuildReport, error) {
	b, err := sqlc.New(r.pool).ReadProblemBuildReport(ctx, id)
	if err != nil {
		return model.ProblemBuildReport{}, dbError("get build", err)
	}
	result := model.ProblemBuildReport{
		ProblemBuildMetadata: model.ProblemBuildMetadata{
			ID: b.ID, ProblemID: b.ProblemID, OrganizationID: b.OrganizationID, Revision: b.Revision,
			State: b.State, Attempt: int(b.Attempt), MaxAttempts: int(b.MaxAttempts),
			Deadline: b.Deadline, CreatedAt: b.CreatedAt, FinishedAt: b.FinishedAt,
		},
		Diagnostic: b.Diagnostic, Warnings: b.Warnings,
	}
	if b.Solutions != nil {
		if err := json.Unmarshal(b.Solutions, &result.Solutions); err != nil {
			return result, dbError("decode build solutions", err)
		}
	}
	if b.ProgramTests != nil {
		if err := json.Unmarshal(b.ProgramTests, &result.ProgramTests); err != nil {
			return result, dbError("decode build program tests", err)
		}
	}
	return result, nil
}

func (r *ProblemDraftsRepo) ClaimBuild(ctx context.Context, lease time.Duration) (model.ProblemBuild, error) {
	if lease <= 0 {
		return model.ProblemBuild{}, pkg.ErrInvalid
	}
	tx, err := beginReadCommitted(ctx, r.pool)
	if err != nil {
		return model.ProblemBuild{}, err
	}
	defer rollback(ctx, tx)
	q := sqlc.New(tx)
	id, err := q.NextProblemBuild(ctx)
	if errors.Is(err, pgx.ErrNoRows) {
		return model.ProblemBuild{}, nil
	}
	if err != nil {
		return model.ProblemBuild{}, dbError("select queued build", err)
	}
	exhausted, err := q.BuildExhausted(ctx, id)
	if err != nil {
		return model.ProblemBuild{}, dbError("check build budget", err)
	}
	if exhausted {
		if err := q.FailExhaustedBuild(ctx, id); err != nil {
			return model.ProblemBuild{}, dbError("fail exhausted build", err)
		}
		return model.ProblemBuild{}, commitTx(ctx, tx)
	}
	token := uuid.New()
	if err := q.StartBuildAttempt(ctx, sqlc.StartBuildAttemptParams{Token: &token, LeaseMs: lease.Milliseconds(), ID: id}); err != nil {
		return model.ProblemBuild{}, dbError("start build attempt", err)
	}
	row, err := q.ReadProblemBuild(ctx, id)
	if err != nil {
		return model.ProblemBuild{}, dbError("read claimed build", err)
	}
	build, err := mapProblemBuild(row)
	if err != nil {
		return build, err
	}
	if err := commitTx(ctx, tx); err != nil {
		return model.ProblemBuild{}, err
	}
	return build, nil
}

func (r *ProblemDraftsRepo) HeartbeatBuild(ctx context.Context, id, token uuid.UUID, lease time.Duration) error {
	if lease <= 0 {
		return pkg.ErrInvalid
	}
	tx, err := beginReadCommitted(ctx, r.pool)
	if err != nil {
		return err
	}
	defer rollback(ctx, tx)
	q := sqlc.New(tx)
	if _, err := q.LockProblemBuild(ctx, id); err != nil {
		return dbError("heartbeat build", err)
	}
	renewed, err := q.RenewBuildLease(ctx, sqlc.RenewBuildLeaseParams{LeaseMs: lease.Milliseconds(), ID: id, Token: &token})
	if err != nil {
		return dbError("renew build lease", err)
	}
	if renewed != 1 {
		return pkg.ErrConflict
	}
	return commitTx(ctx, tx)
}

func (r *ProblemDraftsRepo) FinishBuildAttempt(ctx context.Context, id, token uuid.UUID, diagnostic json.RawMessage, retry bool) error {
	if len(diagnostic) > 131072 || !json.Valid(diagnostic) {
		return pkg.ErrInvalid
	}
	tx, err := beginReadCommitted(ctx, r.pool)
	if err != nil {
		return err
	}
	defer rollback(ctx, tx)
	q := sqlc.New(tx)
	if _, err := q.LockProblemBuild(ctx, id); err != nil {
		return dbError("finish build attempt", err)
	}
	active, err := q.BuildAttemptActive(ctx, sqlc.BuildAttemptActiveParams{ID: id, LeaseToken: &token})
	if err != nil {
		return dbError("check build attempt", err)
	}
	if !active {
		return pkg.ErrConflict
	}
	if err := q.FinishBuildAttemptRow(ctx, sqlc.FinishBuildAttemptRowParams{Retry: retry, Diagnostic: diagnostic, ID: id, Token: &token}); err != nil {
		return dbError("finish build attempt", err)
	}
	return commitTx(ctx, tx)
}

func (r *ProblemDraftsRepo) RecordBuildSolutions(ctx context.Context, id, token uuid.UUID, results []model.SolutionResult, warnings []string) error {
	data, err := json.Marshal(results)
	if err != nil {
		return dbError("encode build solutions", err)
	}
	updated, err := sqlc.New(r.pool).RecordBuildSolutions(ctx, sqlc.RecordBuildSolutionsParams{Solutions: data, Warnings: append([]string{}, warnings...), ID: id, Token: &token})
	if err != nil {
		return dbError("record build solutions", err)
	}
	if updated != 1 {
		return pkg.ErrConflict
	}
	return nil
}

func (r *ProblemDraftsRepo) RecordBuildProgramTests(ctx context.Context, id, token uuid.UUID, results []model.ProgramTestResult) error {
	data, err := json.Marshal(results)
	if err != nil {
		return dbError("encode build program tests", err)
	}
	updated, err := sqlc.New(r.pool).RecordBuildProgramTests(ctx, sqlc.RecordBuildProgramTestsParams{ProgramTests: data, ID: id, Token: &token})
	if err != nil {
		return dbError("record build program tests", err)
	}
	if updated != 1 {
		return pkg.ErrConflict
	}
	return nil
}

func (r *ProblemDraftsRepo) RecoverBuilds(ctx context.Context) error {
	ids, err := sqlc.New(r.pool).ListRecoverableBuildIDs(ctx)
	if err != nil {
		return dbError("list recoverable builds", err)
	}
	for _, id := range ids {
		if err := r.recoverBuild(ctx, id); err != nil {
			return err
		}
	}
	return nil
}

func (r *ProblemDraftsRepo) recoverBuild(ctx context.Context, id uuid.UUID) error {
	tx, err := beginReadCommitted(ctx, r.pool)
	if err != nil {
		return err
	}
	defer rollback(ctx, tx)
	q := sqlc.New(tx)
	b, err := q.LockProblemBuild(ctx, id)
	if err != nil {
		return dbError("recover build", err)
	}
	if b.State != "running" || b.LeaseToken == nil {
		return nil
	}
	expired, err := q.BuildAttemptExpired(ctx, id)
	if err != nil {
		return dbError("check build attempt", err)
	}
	if !expired {
		return nil
	}
	if err := q.RequeueExpiredBuild(ctx, id); err != nil {
		return dbError("requeue expired build", err)
	}
	return commitTx(ctx, tx)
}

func (r *ProblemDraftsRepo) CancelBuild(ctx context.Context, id uuid.UUID) error {
	_, err := serializableRetry(func() (struct{}, error) { return struct{}{}, r.cancelBuild(ctx, id) })
	return err
}

func (r *ProblemDraftsRepo) cancelBuild(ctx context.Context, id uuid.UUID) error {
	tx, err := beginSerializable(ctx, r.pool)
	if err != nil {
		return err
	}
	defer rollback(ctx, tx)
	q := sqlc.New(tx)
	b, err := q.LockProblemBuild(ctx, id)
	if err != nil {
		return dbError("cancel build", err)
	}
	if err := authorizeEdit(ctx, q, b.ProblemID); err != nil {
		return err
	}
	if b.State != "queued" && b.State != "running" {
		return pkg.ErrBuildFinished
	}
	if err := q.CancelBuildRow(ctx, id); err != nil {
		return dbError("cancel build", err)
	}
	return commitTx(ctx, tx)
}

func (r *ProblemDraftsRepo) ListBuilds(ctx context.Context, id uuid.UUID) ([]model.ProblemBuildSummary, error) {
	rows, err := sqlc.New(r.pool).ListProblemBuildSummaries(ctx, id)
	if err != nil {
		return nil, dbError("list builds", err)
	}
	result := make([]model.ProblemBuildSummary, len(rows))
	for i, b := range rows {
		result[i] = model.ProblemBuildSummary{
			ProblemBuildMetadata: model.ProblemBuildMetadata{
				ID: b.ID, ProblemID: b.ProblemID, OrganizationID: b.OrganizationID, Revision: b.Revision,
				State: b.State, Attempt: int(b.Attempt), MaxAttempts: int(b.MaxAttempts),
				Deadline: b.Deadline, CreatedAt: b.CreatedAt, FinishedAt: b.FinishedAt,
			},
			HasMessages: b.HasMessages, HasSolutions: b.HasSolutions, HasProgramTests: b.HasProgramTests,
		}
	}
	return result, nil
}
