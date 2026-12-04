//go:build integration
// +build integration

package integration

import (
	"archive/zip"
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	corev1 "github.com/brawler2011/gate/backend/contracts/core/v1"
	accessmodel "github.com/brawler2011/gate/backend/internal/access/model"
	"github.com/brawler2011/gate/backend/pkg/formats/gfmt"
	"github.com/google/uuid"
	ht "github.com/ogen-go/ogen/http"
)

// Author packages import and build with the real judge.
func (s *IntegrationTestSuite) TestAuthorPackagesImportAndBuild() {
	packages, err := filepath.Glob("../../pkg/testdata/*/*")
	s.Require().NoError(err)
	s.Require().NotEmpty(packages)
	for _, dir := range packages {
		name := filepath.Base(filepath.Dir(dir)) + "/" + filepath.Base(dir)
		if name == "pcms2/interactive-guess" {
			continue // no main solution to interact with; see the draft import test
		}
		if name == "gfmt/a-plus-b" {
			continue // the builtin template, which TestBuiltinTemplatesBuildAndJudge builds
		}
		if name == "ejudge/contest" {
			continue // several problems, which TestEjudgeContestImport builds
		}
		// Builds claim the next queued build, so each package gets its own database.
		runIsolated(s.T(), name, func(s *IntegrationTestSuite) {
			admin := s.createUser("admin_import", accessmodel.UserRoleAdmin)
			org := s.createOrganization("import-org", "Import Organization", admin.Id)
			ctx := withTestUser(s.ctx, admin.Id)
			var archive bytes.Buffer
			w := zip.NewWriter(&archive)
			s.Require().NoError(w.AddFS(os.DirFS(dir)))
			s.Require().NoError(w.Close())
			problem := s.importProblem(admin.Id, org.ID, archive.Bytes())
			draft, err := s.client.GetProblemDraft(ctx, corev1.GetProblemDraftParams{ID: problem})
			s.Require().NoError(err)
			pkg := s.loadPackage(s.buildPackage(admin.Id, problem))
			built := pkg.Format.Problem
			if filepath.Base(filepath.Dir(dir)) == "polygon" {
				s.requirePolygonInputs(dir, pkg.Format)
			}
			role := "checker"
			if draft.Type == corev1.ProblemTypeInteractive {
				role = "interactor"
			}
			_, _, ok := built.Program(role)
			s.True(ok, "package has no %s", role)
			// A derived limit is a multiple of the rule's resolution; the TLE margin check passed with the build.
			if rule, ok := draft.TimeRule.Get(); ok && draft.TimeLimitMs.Null {
				s.Positive(built.Limits.TimeMs)
				s.Zero(int64(built.Limits.TimeMs)%rule.ResolutionMs, "derived limit %d ms", built.Limits.TimeMs)
			}
		})
	}
}

// An ejudge contest creates one problem per judged problem, with what each inherits from its abstract problem, and they build and judge.
func (s *IntegrationTestSuite) TestEjudgeContestImport() {
	admin := s.createUser("admin_ejudge", accessmodel.UserRoleAdmin)
	org := s.createOrganization("ejudge-org", "Ejudge Organization", admin.Id)
	ctx := withTestUser(s.ctx, admin.Id)
	var archive bytes.Buffer
	w := zip.NewWriter(&archive)
	s.Require().NoError(w.AddFS(os.DirFS("../../pkg/testdata/ejudge/contest")))
	s.Require().NoError(w.Close())
	imported := s.importArchive(admin.Id, org.ID, archive.Bytes(), "")
	s.Require().Equal(corev1.ProblemImportStatusDone, imported.Status, "%+v", imported.Error)
	s.Require().Len(imported.Problems, 3)
	for i, want := range []struct {
		title     string
		timeLimit int64
		maxScore  string
	}{{"Sum", 2000, "100.00"}, {"Maximum", 3000, "100.00"}, {"Half", 2000, "100.00"}} {
		problem := imported.Problems[i]
		s.Equal(want.title, problem.Title)
		draft, err := s.client.GetProblemDraft(ctx, corev1.GetProblemDraftParams{ID: problem.ID})
		s.Require().NoError(err)
		s.Equal([3]any{want.timeLimit, int64(128), corev1.ProblemGradingPoints}, [3]any{draft.TimeLimitMs.Value, draft.MemoryLimitMB, draft.Grading})
		built := s.loadPackage(s.buildPackage(admin.Id, problem.ID)).Format.Problem
		s.Equal(want.maxScore, built.MaxScore.String())
	}
}

// An import reports its stages, takes the title given for a single problem, and records why it failed.
func (s *IntegrationTestSuite) TestImportRecordsProgressAndFailure() {
	admin := s.createUser("admin_progress", accessmodel.UserRoleAdmin)
	org := s.createOrganization("progress-org", "Progress Organization", admin.Id)
	var archive bytes.Buffer
	w := zip.NewWriter(&archive)
	s.Require().NoError(w.AddFS(os.DirFS("../../pkg/testdata/gfmt/a-plus-b")))
	s.Require().NoError(w.Close())

	done := s.importArchive(admin.Id, org.ID, archive.Bytes(), "Renamed")
	s.Require().Equal(corev1.ProblemImportStatusDone, done.Status, "%+v", done.Error)
	s.Require().Len(done.Problems, 1)
	s.Equal("Renamed", done.Problems[0].Title)
	for _, stage := range done.Stages {
		s.True(stage.FinishedAt.Set, "stage %s finished", stage.Name)
		for _, c := range stage.Counters {
			s.Equal(c.Total, c.Done, "%s counter of stage %s", c.Name, stage.Name)
		}
	}

	failed := s.importArchive(admin.Id, org.ID, []byte("not a zip"), "")
	s.Require().Equal(corev1.ProblemImportStatusFailed, failed.Status)
	s.Equal(corev1.ErrorCode("zip_invalid"), failed.Error.Value.Code)
	s.Empty(failed.Problems)
	extract := failed.Stages[0]
	s.Equal(corev1.ProblemImportStageNameExtract, extract.Name)
	s.True(extract.StartedAt.Set && !extract.FinishedAt.Set, "the failed stage is started but not finished")

	_, err := s.client.GetProblemImport(withTestUser(s.ctx, s.createUser("other_progress", accessmodel.UserRoleUser).Id), corev1.GetProblemImportParams{ID: done.ID})
	s.Equal(http.StatusNotFound, s.getStatusCode(err), "only the user who started an import sees it")
}

// importArchive starts an import through the API and waits for it to end.
func (s *IntegrationTestSuite) importArchive(userID, orgID uuid.UUID, archive []byte, title string) *corev1.ProblemImport {
	s.T().Helper()
	ctx := withTestUser(s.ctx, userID)
	req := &corev1.StartProblemImportReq{Package: ht.MultipartFile{Name: "package.zip", File: bytes.NewReader(archive), Size: int64(len(archive))}}
	if title != "" {
		req.Title = corev1.NewOptString(title)
	}
	imp, err := s.client.StartProblemImport(ctx, req, corev1.StartProblemImportParams{OrganizationID: corev1.NewOptUUID(orgID)})
	s.Require().NoError(err)
	for deadline := time.Now().Add(3 * time.Minute); imp.Status == corev1.ProblemImportStatusRunning; {
		s.Require().True(time.Now().Before(deadline), "import %s still runs", imp.ID)
		time.Sleep(50 * time.Millisecond)
		imp, err = s.client.GetProblemImport(ctx, corev1.GetProblemImportParams{ID: imp.ID})
		s.Require().NoError(err)
	}
	return imp
}

// importProblem imports an archive of one problem and returns the problem.
func (s *IntegrationTestSuite) importProblem(userID, orgID uuid.UUID, archive []byte) uuid.UUID {
	s.T().Helper()
	imp := s.importArchive(userID, orgID, archive, "")
	s.Require().Equal(corev1.ProblemImportStatusDone, imp.Status, "%+v", imp.Error)
	s.Require().Len(imp.Problems, 1)
	return imp.Problems[0].ID
}

// Built inputs match the Polygon package, including generated tests.
func (s *IntegrationTestSuite) requirePolygonInputs(dir string, built *gfmt.Built) {
	for _, gt := range built.Problem.Tests() {
		test := gt.Test
		want, err := os.ReadFile(filepath.Join(dir, "tests", fmt.Sprintf("%02d", test.Ordinal)))
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		s.Require().NoError(err)
		got, err := os.ReadFile(filepath.Join(built.Path, gfmt.TestFolder, test.Input))
		s.Require().NoError(err)
		// The import converts CRLF line endings of text files.
		s.Equal(strings.ReplaceAll(string(want), "\r\n", "\n"), string(got), "input of test %d", test.Ordinal)
	}
}
