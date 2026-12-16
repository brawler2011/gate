//go:build integration

package postgres_test

import (
	"encoding/json"
	"io"
	"testing"
	"time"
	"uuid"

	"github.com/brawler2011/gate/backend/internal/postgres"
	"github.com/brawler2011/gate/backend/internal/problems/builder"
	model "github.com/brawler2011/gate/backend/internal/problems/model"
	"github.com/brawler2011/gate/backend/pkg"
	"github.com/brawler2011/gate/backend/pkg/sandbox"
	"github.com/brawler2011/gate/backend/tests/dbfixtures"
	"github.com/stretchr/testify/require"
)

func TestProblemDraftGeneratedInputsRespectRevisionAndLease(t *testing.T) {
	t.Parallel()
	for _, change := range []string{"none", "edit", "regenerate", "cancel", "expired"} {
		t.Run(change, func(t *testing.T) {
			ctx, pool, repo, org, d := draftFixture(t)
			generatedDraft(&d, "print(7)\n", "python3", "")
			d, err := repo.SaveDraft(ctx, d)
			require.NoError(t, err)
			_, err = repo.EnqueueBuild(ctx, d.ProblemID, d.Revision, postgres.ProblemBuildOptions{
				Languages: map[string]sandbox.Language{"python3": {Extensions: []string{"py"}}},
				Limits:    dbfixtures.BuildLimits(t), MaxAttempts: 2, Duration: time.Minute, Lease: time.Minute,
			})
			require.NoError(t, err)
			b, err := repo.ClaimBuild(ctx, time.Minute)
			require.NoError(t, err)
			switch change {
			case "edit", "regenerate":
				if change == "edit" {
					d.Title = "Edited during build"
				}
				d, err = repo.SaveDraft(ctx, d)
				require.NoError(t, err)
			case "cancel":
				require.NoError(t, repo.CancelBuild(ctx, b.ID))
			case "expired":
				_, err = pool.Exec(ctx, "UPDATE problem_builds SET lease_deadline=clock_timestamp()-interval '1 second' WHERE id=$1", b.ID)
				require.NoError(t, err)
			}
			o := model.NewStoredObject(org, model.UploadSpec{Purpose: "test-input", SHA256: "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855", Size: 0})
			err = repo.RecordGeneratedInputs(ctx, b.ID, *b.LeaseToken, []model.GeneratedInput{{TestID: d.Tests[0].ID, Object: o}})
			if change == "cancel" || change == "expired" {
				require.ErrorIs(t, err, pkg.ErrConflict)
			} else {
				require.NoError(t, err)
			}
			current, err := repo.GetDraft(ctx, d.ProblemID)
			require.NoError(t, err)
			if change != "none" {
				require.Equal(t, d.Revision, current.Revision)
				require.Nil(t, current.Tests[0].Input.ObjectID)
				retained := change == "edit" || change == "regenerate"
				require.Equal(t, retained, objectExists(t, ctx, pool, repo, o.ID))
				if retained {
					require.NoError(t, repo.FinishBuildAttempt(ctx, b.ID, *b.LeaseToken, json.RawMessage(`{"stage":"pipeline"}`), true))
					stored, err := repo.ClaimBuild(ctx, time.Minute)
					require.NoError(t, err)
					require.Equal(t, &o.ID, stored.Snapshot.Draft.Tests[0].Input.ObjectID)
				}
				return
			}
			require.Equal(t, d.Revision+1, current.Revision)
			require.Equal(t, &o.ID, current.Tests[0].Input.ObjectID)
			require.True(t, objectExists(t, ctx, pool, repo, o.ID))
			current.Generators[0].Source = "print(8)\n"
			current.Tests[0].Input.Key, err = current.GenerationKey(current.Tests[0].Input, nil)
			require.NoError(t, err)
			current, err = repo.SaveDraft(ctx, current)
			require.NoError(t, err)
			require.Nil(t, current.Tests[0].Input.ObjectID, "a client cannot bless old bytes with a new key")
			require.True(t, objectExists(t, ctx, pool, repo, o.ID), "the original build still owns its materialized input")
			require.NoError(t, repo.FinishBuildAttempt(ctx, b.ID, *b.LeaseToken, json.RawMessage(`{"stage":"pipeline"}`), true))
			retry, err := repo.ClaimBuild(ctx, time.Minute)
			require.NoError(t, err)
			require.Equal(t, b.ID, retry.ID)
			require.Equal(t, &o.ID, retry.Snapshot.Draft.Tests[0].Input.ObjectID)
			require.Contains(t, retry.Snapshot.InputObjects, o.ID)
		})
	}
}

func generatedDraft(d *model.Draft, source, language string, files ...string) {
	main := "main"
	d.Generators = []model.DraftNamedProgram{named("gen", language, source)}
	d.Solutions = []model.DraftSolution{solutionProgram(main, "python3", "print(input())\n")}
	d.MainSolution = &main
	d.Checker = checker("python3", "import sys\nassert open(sys.argv[2]).read() == open(sys.argv[3]).read()\n")
	d.Validators = []model.DraftValidator{{DraftNamedProgram: named("validate", "python3", "assert input()\n")}}
	for i, file := range files {
		d.Tests = append(d.Tests, model.DraftTest{ID: uuid.New(), Ordinal: i + 1, GroupID: d.Testset.ID,
			Input:  model.DraftInput{Mode: "generator", Steps: []model.DraftStep{{Generator: "gen"}}, File: file},
			Answer: model.DraftAnswer{Mode: "generated", Solution: &main}})
	}
}

func TestPipelinePreservesGeneratedInputsAcrossEnvironmentChanges(t *testing.T) {
	t.Parallel()
	h := newPipelineHarness(t, 1<<20, 32<<20)
	h.options.MaxAttempts = 2
	h.save(t, func(d *model.Draft) {
		generatedDraft(d, "#include <iostream>\nint main(){std::cout << 7 << '\\n';}\n", "cpp17", "")
	})
	build := h.enqueueAndClaim(t)
	_, err := h.pipeline().Execute(h.ctx, build)
	require.NoError(t, err)
	d, err := h.repo.GetDraft(h.ctx, h.draft.ProblemID)
	require.NoError(t, err)
	input := d.Tests[0].Input
	require.NotNil(t, input.ObjectID)

	// An environment that can no longer compile the generator must still build the saved tests.
	cpp := h.options.Languages["cpp17"]
	broken := cpp
	broken.Compile = "/bin/false"
	h.options.Languages["cpp17"] = broken
	h.programs = sandbox.NewProgramCache(h.programs.Cache, h.services.client, h.services.files, sandbox.Image{Config: &sandbox.Config{Langs: h.options.Languages}})
	build = h.enqueueAndClaim(t)
	_, err = h.pipeline().Execute(h.ctx, build)
	require.NoError(t, err)
	d, err = h.repo.GetDraft(h.ctx, d.ProblemID)
	require.NoError(t, err)
	require.Equal(t, input, d.Tests[0].Input)

	h.save(t, func(d *model.Draft) { d.Validators[0].Source = "assert False, 'rejected saved input'\n" })
	build = h.enqueueAndClaim(t)
	_, err = h.pipeline().Execute(h.ctx, build)
	var failure *builder.Failure
	require.ErrorAs(t, err, &failure)
	require.Equal(t, "validate", failure.Stage)
	require.Contains(t, failure.Message, "saved input was preserved")
	d, err = h.repo.GetDraft(h.ctx, d.ProblemID)
	require.NoError(t, err)
	require.Equal(t, input, d.Tests[0].Input)

	h.options.Languages["cpp17"] = cpp
	h.programs = sandbox.NewProgramCache(h.programs.Cache, h.services.client, h.services.files, sandbox.Image{Config: &sandbox.Config{Langs: h.options.Languages}})
	h.save(t, func(d *model.Draft) {
		d.Tests[0].Input.ObjectID, d.Tests[0].Input.Key = nil, ""
		d.Validators[0].Source = "assert input()\n"
		d.Solutions[0].Source = "raise Exception('broken solution')\n"
	})
	build = h.enqueueAndClaim(t)
	_, err = h.pipeline().Execute(h.ctx, build)
	require.ErrorAs(t, err, &failure)
	require.Equal(t, "answer", failure.Stage)
	d, err = h.repo.GetDraft(h.ctx, d.ProblemID)
	require.NoError(t, err)
	require.NotNil(t, d.Tests[0].Input.ObjectID, "valid inputs survive later answer failure")
	require.NotEqual(t, input.ObjectID, d.Tests[0].Input.ObjectID)
	saved := d.Tests[0].Input
	require.NoError(t, h.repo.FinishBuildAttempt(h.ctx, build.ID, *build.LeaseToken, json.RawMessage(`{"stage":"pipeline"}`), true))
	retry, err := h.repo.ClaimBuild(h.ctx, time.Minute)
	require.NoError(t, err)
	require.Equal(t, build.ID, retry.ID)
	require.Equal(t, saved, retry.Snapshot.Draft.Tests[0].Input)
	h.options.Languages["cpp17"] = broken
	h.programs = sandbox.NewProgramCache(h.programs.Cache, h.services.client, h.services.files, sandbox.Image{Config: &sandbox.Config{Langs: h.options.Languages}})
	_, err = h.pipeline().Execute(h.ctx, retry)
	require.ErrorAs(t, err, &failure)
	require.Equal(t, "answer", failure.Stage, "retry reuses the saved input without compiling its generator")
}

func TestPipelineAddsMissingFilesWithoutReplacingSavedInputs(t *testing.T) {
	t.Parallel()
	h := newPipelineHarness(t, 1<<20, 32<<20)
	h.save(t, func(d *model.Draft) {
		generatedDraft(d, "import random\nr = random.random()\nfor name in ['a', 'b', 'c']:\n open(name, 'w').write(f'{r} {name}\\n')\n", "python3", "a", "b")
		d.Tests[0].Sample = true
	})
	_, err := h.pipeline().Execute(h.ctx, h.enqueueAndClaim(t))
	require.NoError(t, err)
	d, err := h.repo.GetDraft(h.ctx, h.draft.ProblemID)
	require.NoError(t, err)
	first, second := d.Tests[0].Input, d.Tests[1].Input
	require.Equal(t, first.Key, second.Key, "files share the run's recipe key")
	object, err := h.repo.GetObject(h.ctx, *first.ObjectID)
	require.NoError(t, err)
	r, _, err := h.services.store.DownloadFile(h.ctx, h.services.bucket, object.Key, nil)
	require.NoError(t, err)
	data, err := io.ReadAll(r)
	require.NoError(t, err)
	require.NoError(t, r.Close())
	h.save(t, func(d *model.Draft) {
		next := d.Tests[0]
		next.ID, next.Ordinal = uuid.New(), 3
		next.Sample = false
		next.Input.File, next.Input.ObjectID, next.Input.Key = "c", nil, ""
		d.Tests = append(d.Tests, next)
	})
	pid, err := h.pipeline().Execute(h.ctx, h.enqueueAndClaim(t))
	require.NoError(t, err)
	d, err = h.repo.GetDraft(h.ctx, d.ProblemID)
	require.NoError(t, err)
	require.Equal(t, first, d.Tests[0].Input)
	require.Equal(t, second, d.Tests[1].Input)
	require.NotNil(t, d.Tests[2].Input.ObjectID)
	statement, err := h.repo.GetPackageStatement(h.ctx, pid)
	require.NoError(t, err)
	require.Len(t, statement.Samples, 1)
	require.Equal(t, string(data), statement.Samples[0].Input, "the package must contain the saved bytes, not the new run's output")

	h.save(t, func(d *model.Draft) { d.Tests[0].Input.ObjectID, d.Tests[0].Input.Key = nil, "" })
	d, err = h.repo.GetDraft(h.ctx, d.ProblemID)
	require.NoError(t, err)
	for _, test := range d.Tests {
		require.Nil(t, test.Input.ObjectID, "regenerating one file resets the shared run")
	}
}
