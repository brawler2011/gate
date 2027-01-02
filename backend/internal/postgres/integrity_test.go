//go:build integration

package postgres

import (
	"fmt"
	"testing"
	"time"
	"uuid"

	m "github.com/brawler2011/gate/backend/internal/access/model"
	"github.com/brawler2011/gate/backend/internal/integrity"
	"github.com/brawler2011/gate/backend/pkg"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/require"
)

func TestIntegrityQueue(t *testing.T) {
	pool, err := pgxpool.NewWithConfig(t.Context(), migratedSchema(t))
	require.NoError(t, err)
	t.Cleanup(pool.Close)
	f := seedSubmissions(t, pool, 21)
	fixtureExec(t, pool, "UPDATE submissions SET state = 101 WHERE id = $1", f.submission)
	var owner uuid.UUID
	require.NoError(t, pool.QueryRow(t.Context(), "SELECT id FROM users WHERE username = 'bench-owner'").Scan(&owner))
	ctx := m.WithUser(t.Context(), m.User{Id: owner, Role: m.UserRoleUser})
	repo := NewIntegrityRepo(pool)
	svc := integrity.Service{Access: NewAccess(pool), Transactions: NewIntegrityTransactions(pool), Reads: repo, Enabled: true}
	settings, err := svc.GetSettings(ctx, f.contest)
	require.NoError(t, err)
	require.Equal(t, integrity.Settings{ContestFormat: "onsite", PriorityMinSolved: 1}, settings)
	settings.ContestFormat = "online"
	settings.PriorityMinScore = 2.75
	require.NoError(t, svc.UpdateSettings(ctx, f.contest, settings))
	input := integrity.ReferenceInput{ProblemID: uuid.New(), Label: "author", SourceKind: "author", Language: "cpp", Code: "int main(){}"}
	_, err = svc.CreateReference(ctx, f.contest, input)
	require.ErrorIs(t, err, pkg.ErrNotFound)
	input.ProblemID = f.problem
	ref, err := svc.CreateReference(ctx, f.contest, input)
	require.NoError(t, err)
	require.ErrorIs(t, repo.DeleteReference(ctx, uuid.New(), ref.ID), pkg.ErrNotFound)
	run, err := svc.StartRun(ctx, f.contest)
	require.NoError(t, err)
	require.NoError(t, svc.UpdateSettings(ctx, f.contest, integrity.Settings{ContestFormat: "onsite"}))
	first, err := repo.ClaimRun(ctx, 0)
	require.NoError(t, err)
	require.NotNil(t, first)
	job, err := repo.ClaimRun(ctx, time.Minute)
	require.NoError(t, err)
	require.NotNil(t, job)
	require.Equal(t, run.ID, job.ID)
	require.Equal(t, settings, job.Settings)
	none, err := repo.ClaimRun(ctx, time.Minute)
	require.NoError(t, err)
	require.Nil(t, none)
	require.ErrorIs(t, repo.FinishRun(ctx, *first, integrity.Result{ErrorMessage: "stale"}), pkg.ErrConflict)
	inputs, err := repo.LoadInputs(ctx, job.ContestID)
	require.NoError(t, err)
	require.Len(t, inputs.Submissions, 21)
	require.Len(t, inputs.Problems, 10)
	require.Len(t, inputs.Participants, 100)
	require.Equal(t, []integrity.Reference{ref}, inputs.References)
	report := fmt.Sprintf(`{"suspects":[{"user_id":%q}],"pairs":[]}`, f.user)
	require.NoError(t, repo.FinishRun(ctx, *job, integrity.Result{Summary: []byte(`{"suspects_total":1}`), Report: []byte(report)}))
	_, err = repo.GetRun(ctx, uuid.New(), run.ID)
	require.ErrorIs(t, err, pkg.ErrNotFound)
	detail, err := svc.GetRun(ctx, f.contest, run.ID)
	require.NoError(t, err)
	require.Equal(t, "completed", detail.Run.Status)
	require.Len(t, detail.Submissions, 10)
	require.Equal(t, "CE", detail.Submissions[f.submission].Verdict)
	require.NotEmpty(t, detail.Submissions[f.submission].Code)
	require.Equal(t, ref, detail.References[ref.ID])
	require.NoError(t, svc.DeleteReference(ctx, f.contest, ref.ID))
	runs, err := svc.ListRuns(ctx, f.contest)
	require.NoError(t, err)
	require.Len(t, runs, 1)
	require.Empty(t, runs[0].Report)
	require.JSONEq(t, `{"suspects_total":1}`, string(runs[0].Summary))
}
