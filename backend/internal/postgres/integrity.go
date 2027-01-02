package postgres

import (
	"context"
	"errors"
	"time"
	"uuid"

	"github.com/brawler2011/gate/backend/internal/access"
	"github.com/brawler2011/gate/backend/internal/integrity"
	"github.com/brawler2011/gate/backend/internal/postgres/sqlc"
	"github.com/brawler2011/gate/backend/internal/scoreboard"
	sub "github.com/brawler2011/gate/backend/internal/submissions/model"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type IntegrityRepo struct {
	pool *pgxpool.Pool
	q    *sqlc.Queries
}

func NewIntegrityRepo(pool *pgxpool.Pool) *IntegrityRepo {
	return &IntegrityRepo{pool: pool, q: sqlc.New(pool)}
}

func NewIntegrityTransactions(pool *pgxpool.Pool) access.Transactions[integrity.TxStore] {
	return authorizing(pool, func(q *sqlc.Queries) integrity.TxStore {
		return struct {
			*IntegrityRepo
			Access
		}{&IntegrityRepo{q: q}, commandAccess(q)}
	})
}

func (r *IntegrityRepo) GetSettings(ctx context.Context, id uuid.UUID) (integrity.Settings, error) {
	row, err := r.q.GetIntegritySettings(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return integrity.Settings{ContestFormat: "onsite", PriorityMinSolved: 1}, nil
	}
	if err != nil {
		return integrity.Settings{}, dbError("get integrity settings", err)
	}
	return integrity.Settings{ContestFormat: row.ContestFormat, PriorityMinScore: row.PriorityMinScore, PriorityMinSolved: row.PriorityMinSolved}, nil
}

func (r *IntegrityRepo) UpdateSettings(ctx context.Context, id uuid.UUID, input integrity.Settings) error {
	return dbError("update integrity settings", r.q.UpdateIntegritySettings(ctx, sqlc.UpdateIntegritySettingsParams{
		ContestID: id, ContestFormat: input.ContestFormat, PriorityMinScore: input.PriorityMinScore, PriorityMinSolved: input.PriorityMinSolved,
	}))
}

func integrityReference(row sqlc.ContestReferenceSolution) integrity.Reference {
	return integrity.Reference{ID: row.ID, CreatedBy: row.CreatedBy, CreatedAt: row.CreatedAt,
		ReferenceInput: integrity.ReferenceInput{ProblemID: row.ProblemID, Label: row.Label, SourceKind: row.SourceKind, Language: row.Language, Code: row.Code}}
}

func (r *IntegrityRepo) ListReferences(ctx context.Context, id uuid.UUID) ([]integrity.Reference, error) {
	rows, err := r.q.ListIntegrityReferences(ctx, id)
	if err != nil {
		return nil, dbError("list integrity references", err)
	}
	refs := make([]integrity.Reference, len(rows))
	for i, row := range rows {
		refs[i] = integrityReference(row)
	}
	return refs, nil
}

func (r *IntegrityRepo) CreateReference(ctx context.Context, id uuid.UUID, input integrity.ReferenceInput, actor *uuid.UUID) (integrity.Reference, error) {
	row, err := r.q.CreateIntegrityReference(ctx, sqlc.CreateIntegrityReferenceParams{
		ID: uuid.New(), ContestID: id, ProblemID: input.ProblemID, Label: input.Label, SourceKind: input.SourceKind, Language: input.Language, Code: input.Code, CreatedBy: actor,
	})
	return integrityReference(row), dbError("create integrity reference", err)
}

func (r *IntegrityRepo) DeleteReference(ctx context.Context, id, refID uuid.UUID) error {
	_, err := r.q.DeleteIntegrityReference(ctx, sqlc.DeleteIntegrityReferenceParams{ContestID: id, ID: refID})
	return dbError("delete integrity reference", err)
}

func integrityRun(row sqlc.ContestIntegrityRun) integrity.Run {
	return integrity.Run{ID: row.ID, ContestID: row.ContestID, Status: row.Status,
		Settings: integrity.Settings{ContestFormat: row.ContestFormat, PriorityMinScore: row.PriorityMinScore, PriorityMinSolved: row.PriorityMinSolved},
		Summary:  row.SummaryJson, Report: row.ReportJson, ErrorMessage: row.ErrorMessage, CreatedBy: row.CreatedBy,
		CreatedAt: row.CreatedAt, StartedAt: row.StartedAt, FinishedAt: row.FinishedAt}
}

func (r *IntegrityRepo) StartRun(ctx context.Context, id uuid.UUID, settings integrity.Settings, actor *uuid.UUID) (integrity.Run, error) {
	row, err := r.q.StartIntegrityRun(ctx, sqlc.StartIntegrityRunParams{
		ID: uuid.New(), ContestID: id, ContestFormat: settings.ContestFormat, PriorityMinScore: settings.PriorityMinScore, PriorityMinSolved: settings.PriorityMinSolved, CreatedBy: actor,
	})
	return integrityRun(row), dbError("start integrity run", err)
}

func (r *IntegrityRepo) GetRun(ctx context.Context, id, runID uuid.UUID) (integrity.Run, error) {
	row, err := r.q.GetIntegrityRun(ctx, sqlc.GetIntegrityRunParams{ContestID: id, ID: runID})
	return integrityRun(row), dbError("get integrity run", err)
}

func (r *IntegrityRepo) ListRuns(ctx context.Context, id uuid.UUID) ([]integrity.Run, error) {
	rows, err := r.q.ListIntegrityRuns(ctx, id)
	if err != nil {
		return nil, dbError("list integrity runs", err)
	}
	runs := make([]integrity.Run, len(rows))
	for i, row := range rows {
		runs[i] = integrity.Run{ID: row.ID, ContestID: row.ContestID, Status: row.Status,
			Settings: integrity.Settings{ContestFormat: row.ContestFormat, PriorityMinScore: row.PriorityMinScore, PriorityMinSolved: row.PriorityMinSolved},
			Summary:  row.SummaryJson, ErrorMessage: row.ErrorMessage, CreatedBy: row.CreatedBy, CreatedAt: row.CreatedAt, StartedAt: row.StartedAt, FinishedAt: row.FinishedAt}
	}
	return runs, nil
}

func (r *IntegrityRepo) ClaimRun(ctx context.Context, lease time.Duration) (*integrity.Job, error) {
	row, err := r.q.ClaimIntegrityRun(ctx, lease.Seconds())
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, dbError("claim integrity run", err)
	}
	return &integrity.Job{Run: integrityRun(row), LeaseUntil: *row.LeaseUntil}, nil
}

func (r *IntegrityRepo) FinishRun(ctx context.Context, job integrity.Job, result integrity.Result) error {
	params := sqlc.FinishIntegrityRunParams{ID: job.ID, LeaseUntil: &job.LeaseUntil, Status: "completed", SummaryJson: result.Summary, ReportJson: result.Report}
	if result.ErrorMessage != "" {
		params.Status = "failed"
		params.ErrorMessage = &result.ErrorMessage
		params.SummaryJson = []byte("{}")
		params.ReportJson = nil
	}
	n, err := r.q.FinishIntegrityRun(ctx, params)
	return finished("finish integrity run", n, err)
}

var integrityVerdicts = map[sub.State]string{
	sub.Saved: "PENDING", sub.GotCE: "CE", sub.GotTL: "TLE", sub.GotML: "MLE", sub.GotRE: "RE", sub.GotPE: "PE", sub.GotWA: "WA",
	sub.GotIE: "IE", sub.Partial: "PARTIAL", sub.GotOL: "OLE", sub.GotIL: "ILE", sub.Accepted: "AC", sub.Disqualified: "DQ",
}

func (r *IntegrityRepo) ListSubmissions(ctx context.Context, id uuid.UUID, users []uuid.UUID) ([]integrity.Submission, error) {
	rows, err := r.q.ListIntegritySubmissions(ctx, sqlc.ListIntegritySubmissionsParams{ContestID: id, UserIds: users})
	if err != nil {
		return nil, dbError("list integrity submissions", err)
	}
	subs := make([]integrity.Submission, len(rows))
	for i, row := range rows {
		subs[i] = integrity.Submission{ID: row.ID, UserID: *row.OwnerID, ProblemID: *row.ProblemID, Language: row.Language,
			Verdict: integrityVerdicts[row.State], Score: row.Score.Float64(), SubmittedAt: row.CreatedAt, Code: row.Source,
			CompilerOutput: row.CompilerOutput, Blocked: row.State == sub.Disqualified}
	}
	return subs, nil
}

func (r *IntegrityRepo) LoadInputs(ctx context.Context, id uuid.UUID) (integrity.Inputs, error) {
	return readSnapshot(ctx, r.pool, func(q *sqlc.Queries) (integrity.Inputs, error) {
		contests := &ContestsRepo{queries: q}
		repo := &IntegrityRepo{q: q}
		contest, err := contests.GetContest(ctx, id)
		if err != nil {
			return integrity.Inputs{}, err
		}
		board, err := scoreboard.NewService(contests).Build(ctx, scoreboard.Request{Contest: contest, Now: time.Now(), Unfrozen: true})
		if err != nil {
			return integrity.Inputs{}, err
		}
		// The scoreboard omits hidden problems. Their submissions still need problem metadata.
		problems, err := contests.GetContestProblems(ctx, id)
		if err != nil {
			return integrity.Inputs{}, err
		}
		subs, err := repo.ListSubmissions(ctx, id, nil)
		if err != nil {
			return integrity.Inputs{}, err
		}
		refs, err := repo.ListReferences(ctx, id)
		if err != nil {
			return integrity.Inputs{}, err
		}
		return integrity.Inputs{Contest: contest, Problems: problems, Participants: board.Items, Submissions: subs, References: refs}, nil
	})
}
