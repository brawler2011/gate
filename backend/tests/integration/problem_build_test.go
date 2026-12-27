//go:build integration
// +build integration

package integration

import (
	"io"
	"log/slog"
	"slices"
	"sync"
	"time"
	"uuid"

	"testing"

	corev1 "github.com/brawler2011/gate/backend/contracts/core/v1"
	accessmodel "github.com/brawler2011/gate/backend/internal/access/model"
	"github.com/brawler2011/gate/backend/internal/problems/builder"
	problemsmodel "github.com/brawler2011/gate/backend/internal/problems/model"
	"github.com/brawler2011/gate/backend/pkg/sandbox"
	"github.com/brawler2011/gate/backend/tests/dbfixtures"
	"github.com/stretchr/testify/require"
)

func (s *IntegrationTestSuite) buildPackage(userID, problemID uuid.UUID) uuid.UUID {
	s.T().Helper()
	return s.buildPackages(userID, []uuid.UUID{problemID})[0]
}

// buildPackages queues and claims builds sequentially (so ClaimBuild matches deterministically),
// then executes the heavy sandbox build pipelines concurrently.
func (s *IntegrationTestSuite) buildPackages(userID uuid.UUID, problemIDs []uuid.UUID) []uuid.UUID {
	s.T().Helper()
	ctx := withTestUser(s.ctx, userID)
	builds := make([]problemsmodel.ProblemBuild, len(problemIDs))
	for i, problemID := range problemIDs {
		draft, err := s.client.GetProblemDraft(ctx, corev1.GetProblemDraftParams{ID: problemID})
		s.Require().NoError(err)
		accepted, err := s.client.BuildProblemPackage(ctx, &corev1.BuildProblemPackageReq{ExpectedRevision: draft.Revision},
			corev1.BuildProblemPackageParams{ID: problemID})
		s.Require().NoError(err)
		// Without a heartbeat, the lease must cover the whole build under parallel test load.
		build, err := s.problemDrafts.ClaimBuild(s.ctx, 5*time.Minute)
		s.Require().NoError(err)
		s.Require().Equal(accepted.BuildID, build.ID)
		builds[i] = build
	}
	client, files := newGoJudge(s.T())
	typeset := dbfixtures.Typesetter(s.T())
	langs := testLanguages(s.T())
	programs := dbfixtures.Programs(s.T())
	parallelism := judgeParallelism(s.T())
	packageIDs := make([]uuid.UUID, len(builds))
	errs := make([]error, len(builds))
	var wg sync.WaitGroup
	for i, build := range builds {
		tempDir := dbfixtures.DiskTempDir(s.T())
		wg.Add(1)
		go func(idx int, b problemsmodel.ProblemBuild, dir string) {
			defer wg.Done()
			pipeline := builder.Pipeline{
				Repo: s.problemDrafts, Store: s.objectStore, Bucket: s.bucket,
				TempDir: dir, Client: client, Typeset: typeset, Files: files,
				Languages: langs, Programs: sandbox.NewProgramCache(programs, client, files, sandbox.Image{Config: langs}),
				Parallelism: parallelism, Logger: slog.New(slog.NewTextHandler(io.Discard, nil)),
			}
			packageIDs[idx], errs[idx] = pipeline.Execute(s.ctx, b)
		}(i, build, tempDir)
	}
	wg.Wait()
	for _, err := range errs {
		s.Require().NoError(err)
	}
	return packageIDs
}

// onlyMainSolution drops the other solutions for tests that do not judge them; the template's TLE and MLE ones dominate a build.
func (s *IntegrationTestSuite) onlyMainSolution(userID, problemID uuid.UUID) {
	s.T().Helper()
	ctx := withTestUser(s.ctx, userID)
	draft, err := s.client.GetProblemDraft(ctx, corev1.GetProblemDraftParams{ID: problemID})
	s.Require().NoError(err)
	main := draft.MainSolution.Or("")
	draft.Solutions = slices.DeleteFunc(draft.Solutions, func(sol corev1.ProblemDraftSolution) bool { return sol.Name != main })
	s.Require().Len(draft.Solutions, 1)
	_, err = s.client.SaveProblemDraft(ctx, draft, corev1.SaveProblemDraftParams{ID: problemID, ExpectedRevision: draft.Revision})
	s.Require().NoError(err)
}

func testLanguages(t *testing.T) *sandbox.Config {
	t.Helper()
	cfg, err := sandbox.LoadConfig("../../../judge/langs.toml", sandbox.VariantMinimal)
	require.NoError(t, err)
	return cfg
}

func testBuildOptions(t *testing.T) problemsmodel.BuildOptions {
	t.Helper()
	return problemsmodel.BuildOptions{
		Languages:   testLanguages(t).Langs,
		Limits:      dbfixtures.BuildLimits(t),
		MaxAttempts: 3, Duration: 10 * time.Minute, Lease: time.Minute,
	}
}

func (s *IntegrationTestSuite) TestProblemBuildHistoryAndReport() {
	owner := s.createUser("build_owner", accessmodel.UserRoleUser)
	org := s.createOrganization("build-history", "Build history", owner.Id)
	ctx := withTestUser(s.ctx, owner.Id)
	problem, err := s.client.CreateProblem(ctx, corev1.CreateProblemParams{Title: "History", OrganizationID: corev1.NewOptUUID(org.ID), TemplateID: "builtin:empty"})
	s.Require().NoError(err)

	// Old snapshots and unrelated reports need not decode for the selected report to be readable.
	_, err = s.dbPool.Exec(ctx, `INSERT INTO problem_builds
        (id, problem_id, organization_id, revision, state, max_attempts, created_at, deadline, finished_at, snapshot, solutions)
        SELECT lpad(n::text, 32, '0')::uuid, $1, $2, n, 'failed', 3, now(), now(), now(), '{"draft":false}', '[false]'
        FROM generate_series(1, 101) n`, problem.ID, org.ID)
	s.Require().NoError(err)
	_, err = s.dbPool.Exec(ctx, `UPDATE problem_builds SET created_at=created_at+interval '1 second',
        diagnostic='{"message":"failed"}', warnings=ARRAY['slow'], solutions='[{"name":"main","verdict":"WA"}]',
        program_tests='[{"id":"00000000-0000-0000-0000-000000000001","verdict":"valid"}]'
        WHERE problem_id=$1 AND revision=1`, problem.ID)
	s.Require().NoError(err)

	builds, err := s.client.ListProblemBuilds(ctx, corev1.ListProblemBuildsParams{ID: problem.ID})
	s.Require().NoError(err)
	s.Require().Len(builds, 100)
	s.Equal("00000000-0000-0000-0000-000000000001", builds[0].ID.String())
	s.Equal("00000000-0000-0000-0000-000000000101", builds[1].ID.String())
	s.Equal("00000000-0000-0000-0000-000000000003", builds[99].ID.String())
	s.True(builds[0].HasMessages && builds[0].HasSolutions && builds[0].HasProgramTests)
	s.False(builds[1].HasProgramTests || builds[1].HasMessages)

	report, err := s.client.GetProblemBuild(ctx, corev1.GetProblemBuildParams{ID: problem.ID, BuildId: builds[0].ID})
	s.Require().NoError(err)
	s.JSONEq(`"failed"`, string(report.Diagnostic.Value["message"]))
	s.Equal([]string{"slow"}, report.Warnings)
	s.Equal("main", report.Solutions[0].Name)
	s.Equal("valid", report.ProgramTests[0].Verdict)
}
