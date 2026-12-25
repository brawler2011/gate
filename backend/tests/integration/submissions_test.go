//go:build integration
// +build integration

package integration

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"time"
	"uuid"

	corev1 "github.com/brawler2011/gate/backend/contracts/core/v1"
	accessmodel "github.com/brawler2011/gate/backend/internal/access/model"
	"github.com/brawler2011/gate/backend/internal/contests"
	contestsmodel "github.com/brawler2011/gate/backend/internal/contests/model"
	"github.com/brawler2011/gate/backend/internal/identity"
	im "github.com/brawler2011/gate/backend/internal/identity/model"
	pgstore "github.com/brawler2011/gate/backend/internal/postgres"
	"github.com/brawler2011/gate/backend/pkg"
)

func (s *IntegrationTestSuite) TestSubmissions() {
	admin := s.createUser("admin_submissions", accessmodel.UserRoleAdmin)
	user := s.createUser("user_submissions", accessmodel.UserRoleUser)

	problemOrg := s.createOrganization("admin-submissions-org", "Admin Submissions Organization", admin.Id)

	contestOrg := s.createOrganization("contest-org", "Contest Organization", admin.Id)

	problemTitle := "Submission Problem"
	probResp, err := s.client.CreateProblem(withTestUser(s.ctx, admin.Id), corev1.CreateProblemParams{
		Title:          problemTitle,
		OrganizationID: corev1.NewOptUUID(problemOrg.ID),
		TemplateID:     "builtin:a-plus-b",
	})
	s.Require().NoError(err)
	s.Require().NotNil(probResp)
	problemID := probResp.ID

	packageID := s.createDummyProblemPackage(problemID, problemOrg.ID)

	contestID := uuid.New()
	err = s.createContest(contestsmodel.CreateContestParams{
		ID:             contestID,
		OrganizationID: contestOrg.ID,
		Title:          "Submission Contest",
		Login:          "submission-contest",
		Description:    "A test contest for submissions",
		Visibility:     contestsmodel.ContestVisibilityPrivate,
	}, admin.Id)
	s.Require().NoError(err)

	startTime := time.Now().Add(-1 * time.Hour)
	endTime := time.Now().Add(1 * time.Hour)
	err = s.contestsRepo.UpdateContest(s.ctx, contestsmodel.ContestUpdateInput{
		ID:           contestID,
		StartTime:    &startTime,
		StartTimeSet: true,
		EndTime:      &endTime,
		EndTimeSet:   true,
	})
	s.Require().NoError(err)

	err = s.contestsRepo.CreateContestProblem(s.ctx, contestsmodel.ContestProblemCreation{
		ContestId: contestID,
		ProblemId: problemID,
		PackageId: packageID,
	})
	s.Require().NoError(err)

	err = s.contestsRepo.CreateContestMember(s.ctx, &contestsmodel.CreateContestMemberParams{
		ContestId: contestID,
		UserId:    user.Id,
		Role:      accessmodel.ContestParticipant,
	})
	s.Require().NoError(err)

	var submissionID uuid.UUID
	s.Run("MirrorSubmission", func() {
		ctx := accessmodel.WithUser(s.ctx, admin)
		repo := pgstore.NewAPIKeysRepo(s.dbPool)
		keys := identity.NewAPIKeysUseCase(repo, pgstore.NewAPIKeyTransactions(s.dbPool), pgstore.NewAccess(s.dbPool), repo)
		input := im.CreateAPIKeyInput{Name: "gateway", TTLDays: 30, Scopes: []im.APIKeyScope{im.APIKeyScopeSubmissionsWrite}}
		_, _, err := keys.CreatePersonalAPIKey(ctx, input)
		s.Require().ErrorIs(err, pkg.ErrForbidden)
		_, err = s.client.CreateSubmission(withTestUser(s.ctx, admin.Id), &corev1.CreateSubmissionRequestModel{Submission: "print(1)"}, corev1.CreateSubmissionParams{ContestID: contestID, ProblemID: problemID, Language: "python3", UserID: corev1.NewOptUUID(user.Id)})
		s.Equal(http.StatusForbidden, s.getStatusCode(err))
		submit := func(token, target string, want int) string {
			path := "/submissions?contest_id=" + contestID.String() + "&problem_id=" + problemID.String() + "&language=python3"
			if target != "" {
				path += "&user_id=" + target
			}
			req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(`{"submission":"print(1)"}`))
			req.Header.Set("Authorization", "Bearer "+token)
			req.Header.Set("Content-Type", "application/json")
			w := httptest.NewRecorder()
			s.handler.ServeHTTP(w, req)
			s.Require().Equal(want, w.Code, w.Body.String())
			return w.Body.String()
		}
		_, outside, err := keys.CreateOrganizationAPIKey(ctx, problemOrg.Login, input)
		s.Require().NoError(err)
		submit(outside, user.Id.String(), http.StatusNotFound)
		key, token, err := keys.CreateOrganizationAPIKey(ctx, contestOrg.Login, input)
		s.Require().NoError(err)
		submit(token, "", http.StatusBadRequest)
		outsider := s.createUser("mirror_outsider", accessmodel.UserRoleUser)
		submit(token, outsider.Id.String(), http.StatusNotFound)
		var created corev1.CreationResponseModel
		s.Require().NoError(json.Unmarshal([]byte(submit(token, user.Id.String(), http.StatusOK)), &created))
		var owner, bot uuid.UUID
		s.Require().NoError(s.dbPool.QueryRow(ctx, "SELECT owner_id, submitted_by_key_id FROM submissions WHERE id=$1", created.ID).Scan(&owner, &bot))
		s.Equal(user.Id, owner)
		s.Equal(key.ID, bot)
		s.Equal(1, s.judgeJobCount(created.ID))
		input.Scopes = []im.APIKeyScope{im.APIKeyScopeContestsModerate}
		_, moderator, err := keys.CreateOrganizationAPIKey(ctx, contestOrg.Login, input)
		s.Require().NoError(err)
		submit(moderator, user.Id.String(), http.StatusForbidden)
	})

	s.Run("CreateSubmission", func() {
		resp, err := s.client.CreateSubmission(withTestUser(s.ctx, user.Id), &corev1.CreateSubmissionRequestModel{
			Submission: "print('hello')",
		}, corev1.CreateSubmissionParams{
			ProblemID: problemID,
			ContestID: contestID,
			Language:  "python3",
		})
		s.Require().NoError(err)
		s.Require().NotNil(resp)
		submissionID = resp.ID
		// Rapid consecutive submissions are valid; quotas impose no inter-submit delay.
		for range 2 {
			_, err := s.client.CreateSubmission(withTestUser(s.ctx, user.Id), &corev1.CreateSubmissionRequestModel{
				Submission: "print('hello')",
			}, corev1.CreateSubmissionParams{
				ProblemID: problemID, ContestID: contestID, Language: "python3",
			})
			s.Require().NoError(err)
		}
	})

	// Submissions accept only catalog configurations allowed by the contest.
	s.Run("ContestLanguageRestriction", func() {
		admin := withTestUser(s.ctx, admin.Id)
		contest := corev1.UpdateContestParams{ContestID: contestID}
		err := s.client.UpdateContest(admin, &corev1.UpdateContestRequestModel{Languages: []string{"cpp98"}}, contest)
		s.Equal(http.StatusBadRequest, s.getStatusCode(err))
		s.Require().NoError(s.client.UpdateContest(admin, &corev1.UpdateContestRequestModel{Languages: []string{"cpp17"}}, contest))
		got, err := s.client.GetContest(admin, corev1.GetContestParams{OrgLogin: contestOrg.Login, ContestLogin: "submission-contest"})
		s.Require().NoError(err)
		s.Equal([]string{"cpp17"}, got.Contest.Languages)

		submit := func(language string) error {
			_, err := s.client.CreateSubmission(withTestUser(s.ctx, user.Id), &corev1.CreateSubmissionRequestModel{Submission: "int main() {}"}, corev1.CreateSubmissionParams{
				ProblemID: problemID, ContestID: contestID, Language: language,
			})
			return err
		}
		s.Equal(http.StatusBadRequest, s.getStatusCode(submit("python3")))
		s.Equal(http.StatusBadRequest, s.getStatusCode(submit("cpp14")))
		s.Require().NoError(submit("cpp17"))

		// An empty language list allows the whole catalog.
		s.Require().NoError(s.client.UpdateContest(admin, &corev1.UpdateContestRequestModel{Languages: []string{}}, contest))
		s.Require().NoError(submit("python3"))
	})

	s.Run("GetSubmission", func() {
		resp, err := s.client.GetSubmission(withTestUser(s.ctx, user.Id), corev1.GetSubmissionParams{
			SubmissionID: submissionID,
		})
		s.Require().NoError(err)
		s.Require().NotNil(resp)
		s.Equal(submissionID, resp.Submission.ID)
	})

	s.Run("ListSubmissions", func() {
		resp, err := s.client.ListSubmissions(withTestUser(s.ctx, admin.Id), corev1.ListSubmissionsParams{
			Page:     corev1.NewOptInt32(1),
			PageSize: corev1.NewOptInt32(10),
		})
		s.Require().NoError(err)
		s.Require().NotNil(resp)
		s.GreaterOrEqual(len(resp.Submissions), 1)
	})
}

func (s *IntegrationTestSuite) TestUnblockProblemQueuesOneRevision() {
	sub, contestID, problemID, userID := s.newJobSubmission()
	actor, err := s.usersRepo.GetUserById(s.ctx, userID)
	s.Require().NoError(err)
	ctx := accessmodel.WithUser(s.ctx, actor)
	uc := contests.NewContestsUseCase(s.contestsRepo, s.organizationsRepo, pgstore.NewContestCommandTransactions(s.dbPool), pgstore.NewAccess(s.dbPool))
	s.Require().NoError(uc.BlockProblemForUser(ctx, contestID, userID, problemID, nil))
	repo := pgstore.NewSubmissionsRepo(s.dbPool)
	before, err := repo.GetSubmission(s.ctx, sub)
	s.Require().NoError(err)
	s.Require().NoError(s.client.UnblockProblemForUser(withTestUser(s.ctx, userID), corev1.UnblockProblemForUserParams{
		ContestID: contestID, UserID: userID, ProblemID: problemID, RejudgeSubmissions: corev1.NewOptBool(true),
	}))
	after, err := repo.GetSubmission(s.ctx, sub)
	s.Require().NoError(err)
	s.Equal(before.Revision+1, after.Revision)
	s.Equal(1, s.judgeJobCount(sub))
}

// Upsolving submissions are judged and listed but never reach the standings, even when the end later moves past them.
func (s *IntegrationTestSuite) TestUpsolving() {
	admin := s.createUser("admin_upsolving", accessmodel.UserRoleAdmin)
	participant := s.createUser("participant_upsolving", accessmodel.UserRoleUser)
	outsider := s.createUser("outsider_upsolving", accessmodel.UserRoleUser)
	org := s.createOrganization("upsolving-org", "Upsolving Organization", admin.Id)
	problem, err := s.client.CreateProblem(withTestUser(s.ctx, admin.Id), corev1.CreateProblemParams{
		Title: "Upsolving Problem", OrganizationID: corev1.NewOptUUID(org.ID), TemplateID: "builtin:a-plus-b"})
	s.Require().NoError(err)
	contestID := uuid.New()
	s.Require().NoError(s.createContest(contestsmodel.CreateContestParams{ID: contestID, OrganizationID: org.ID, Title: "Upsolving",
		Login: "upsolving", Visibility: contestsmodel.ContestVisibilityPublic}, admin.Id))
	setEnd := func(end time.Time) {
		start := time.Now().Add(-2 * time.Hour)
		s.Require().NoError(s.contestsRepo.UpdateContest(s.ctx, contestsmodel.ContestUpdateInput{ID: contestID,
			StartTime: &start, StartTimeSet: true, EndTime: &end, EndTimeSet: true}))
	}
	setEnd(time.Now().Add(-time.Hour))
	s.Require().NoError(s.contestsRepo.CreateContestProblem(s.ctx, contestsmodel.ContestProblemCreation{
		ContestId: contestID, ProblemId: problem.ID, PackageId: s.createDummyProblemPackage(problem.ID, org.ID)}))
	s.Require().NoError(s.contestsRepo.CreateContestMember(s.ctx, &contestsmodel.CreateContestMemberParams{
		ContestId: contestID, UserId: participant.Id, Role: accessmodel.ContestParticipant}))
	submit := func(user uuid.UUID) (uuid.UUID, error) {
		resp, err := s.client.CreateSubmission(withTestUser(s.ctx, user), &corev1.CreateSubmissionRequestModel{Submission: "print(1)"},
			corev1.CreateSubmissionParams{ProblemID: problem.ID, ContestID: contestID, Language: "python3"})
		if err != nil {
			return uuid.Nil(), err
		}
		return resp.ID, nil
	}

	upsolved, err := submit(participant.Id)
	s.Require().NoError(err)
	_, err = submit(outsider.Id)
	s.Require().NoError(err, "anyone who can view a finished contest may upsolve")
	list, err := s.client.ListContestSubmissions(withTestUser(s.ctx, admin.Id), corev1.ListContestSubmissionsParams{ContestID: contestID})
	s.Require().NoError(err)
	s.Require().Len(list.Submissions, 2)
	for _, sub := range list.Submissions {
		s.Equal(corev1.SubmissionKindUpsolving, sub.Kind)
	}

	setEnd(time.Now().Add(time.Hour))
	s.Require().NoError(s.client.UpdateSubmission(withTestUser(s.ctx, admin.Id), &corev1.UpdateSubmissionRequestModel{Blocked: true},
		corev1.UpdateSubmissionParams{SubmissionID: upsolved}))
	res, err := s.client.GetContestScoreboard(withTestUser(s.ctx, admin.Id), corev1.GetContestScoreboardParams{ContestID: contestID})
	s.Require().NoError(err)
	okResp, ok := res.(*corev1.ScoreboardResponseModelHeaders)
	s.Require().True(ok, "expected 200 scoreboard response")
	board := okResp.Response
	s.Require().Len(board.Items, 1)
	for _, result := range board.Items[0].ProblemResults {
		s.False(result.Solved)
		s.Zero(result.FailedAttempts)
	}

	setEnd(time.Now().Add(-time.Hour))
	s.Require().NoError(s.client.UpdateContest(withTestUser(s.ctx, admin.Id), &corev1.UpdateContestRequestModel{EnableUpsolving: corev1.NewOptBool(false)},
		corev1.UpdateContestParams{ContestID: contestID}))
	_, err = submit(participant.Id)
	var problemErr *corev1.ProblemStatusCodeWithHeaders
	s.Require().ErrorAs(err, &problemErr)
	s.Equal(http.StatusConflict, problemErr.StatusCode)
	s.Equal(corev1.ErrorCodeContestEnded, problemErr.Response.Code)
}
