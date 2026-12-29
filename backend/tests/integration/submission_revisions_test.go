//go:build integration

package integration

import (
	"context"
	"time"
	"uuid"

	corev1 "github.com/brawler2011/gate/backend/contracts/core/v1"
	accessmodel "github.com/brawler2011/gate/backend/internal/access/model"
	contestsmodel "github.com/brawler2011/gate/backend/internal/contests/model"
	pgstore "github.com/brawler2011/gate/backend/internal/postgres"
	submissionsmodel "github.com/brawler2011/gate/backend/internal/submissions/model"
)

func (s *IntegrationTestSuite) TestSubmissionRevisionSnapshot() {
	suffix := uuid.New().String()[:8]
	user := s.createUser("revision_"+suffix, accessmodel.UserRoleAdmin)
	org := s.createOrganization("revision-"+suffix, "Revisions", user.Id)
	problem, err := s.client.CreateProblem(withTestUser(s.ctx, user.Id), corev1.CreateProblemParams{
		Title: "Revision", OrganizationID: corev1.NewOptUUID(org.ID), TemplateID: "builtin:a-plus-b"})
	s.Require().NoError(err)
	contest := uuid.New()
	s.Require().NoError(s.createContest(contestsmodel.CreateContestParams{
		ID: contest, OrganizationID: org.ID, Title: "Revision", Login: "revision-" + suffix, Visibility: contestsmodel.ContestVisibilityPublic}, user.Id))
	repo := pgstore.NewSubmissionsRepo(s.dbPool)
	creation := &submissionsmodel.SubmissionCreation{Kind: submissionsmodel.KindContest, ContestId: contest, ProblemId: problem.ID, UserId: user.Id, Language: "cpp17", Solution: "int main(){}"}
	first, err := repo.CreateSubmission(s.ctx, creation)
	s.Require().NoError(err)
	creation.Solution = "int main(){return 0;}"
	second, err := repo.CreateSubmission(s.ctx, creation)
	s.Require().NoError(err)
	filter := submissionsmodel.SubmissionsFilter{ContestId: &contest, PageSize: 15}
	rows, nextCursor, err := repo.ListSubmissions(s.ctx, filter)
	s.Require().NoError(err)
	s.Len(rows, 2)
	s.Nil(nextCursor)
	for _, row := range rows {
		s.EqualValues(1, row.Revision)
	}

	tx, err := s.dbPool.Begin(s.ctx)
	s.Require().NoError(err)
	defer func() { _ = tx.Rollback(s.ctx) }()
	_, err = repo.WithTx(tx).ResetSubmissionsState(s.ctx, submissionsmodel.RejudgeFilter{ContestID: contest, SubmissionID: &first})
	s.Require().NoError(err)
	finished := make(chan error, 1)
	go func() {
		change, updateErr := repo.UpdateSubmission(s.ctx, second, &submissionsmodel.SubmissionUpdate{State: submissionsmodel.Accepted})
		if updateErr == nil && change.Revision != 2 {
			finished <- context.Canceled
			return
		}
		finished <- updateErr
	}()
	select {
	case err := <-finished:
		s.Require().NoError(err, "independent submission must finish before rollback")
	case <-time.After(5 * time.Second):
		s.FailNow("independent submission blocked")
	}
	rows, _, err = repo.ListSubmissions(s.ctx, filter)
	s.Require().NoError(err)
	s.Len(rows, 2)
	s.Require().NoError(tx.Rollback(s.ctx))

	// Keyset pagination: pageSize=1 traverses both submissions without duplicates.
	page1, cursor1, err := repo.ListSubmissions(s.ctx, submissionsmodel.SubmissionsFilter{ContestId: &contest, PageSize: 1})
	s.Require().NoError(err)
	s.Require().Len(page1, 1)
	s.Require().NotNil(cursor1)
	page2, cursor2, err := repo.ListSubmissions(s.ctx, submissionsmodel.SubmissionsFilter{ContestId: &contest, PageSize: 1, Cursor: cursor1})
	s.Require().NoError(err)
	s.Require().Len(page2, 1)
	s.Nil(cursor2)
	s.NotEqual(page1[0].ID, page2[0].ID)

	saved := submissionsmodel.Saved
	filter.State = &saved
	rows, _, err = repo.ListSubmissions(s.ctx, filter)
	s.Require().NoError(err)
	s.Require().Len(rows, 1)
	s.Equal(submissionsmodel.Saved, rows[0].State)
	s.EqualValues(1, rows[0].Revision)
	_, err = repo.UpdateSubmission(s.ctx, first, &submissionsmodel.SubmissionUpdate{State: submissionsmodel.Accepted})
	s.Require().NoError(err)
	rows, _, err = repo.ListSubmissions(s.ctx, filter)
	s.Require().NoError(err)
	s.Empty(rows)
}
