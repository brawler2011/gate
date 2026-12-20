//go:build integration
// +build integration

package integration

import (
	"errors"
	"net/http"
	"uuid"

	corev1 "github.com/brawler2011/gate/backend/contracts/core/v1"
	accessmodel "github.com/brawler2011/gate/backend/internal/access/model"
)

func (s *IntegrationTestSuite) TestProblems() {
	admin := s.createUser("admin_problems", accessmodel.UserRoleAdmin)

	org := s.createOrganization("admin-org", "Admin Organization", admin.Id)

	var problemID uuid.UUID

	s.Run("CreateProblem", func() {
		title := "Test Problem"
		resp, err := s.client.CreateProblem(withTestUser(s.ctx, admin.Id), corev1.CreateProblemParams{
			Title:          title,
			OrganizationID: corev1.NewOptUUID(org.ID),
			TemplateID:     "builtin:a-plus-b",
		})
		s.Require().NoError(err)
		s.Require().NotNil(resp)
		problemID = resp.ID
	})

	s.Run("GetProblem", func() {
		resp, err := s.client.GetProblem(withTestUser(s.ctx, admin.Id), corev1.GetProblemParams{
			ID: problemID,
		})
		s.Require().NoError(err)
		s.Require().NotNil(resp)
		s.Equal(problemID, resp.Problem.ID)
	})

	s.Run("UpdateProblem", func() {
		visibility := "public"
		err := s.client.UpdateProblem(withTestUser(s.ctx, admin.Id), &corev1.UpdateProblemRequestModel{
			Visibility: corev1.NewOptString(visibility),
		}, corev1.UpdateProblemParams{
			ID: problemID,
		})
		s.Require().NoError(err)
	})

	s.Run("ListProblems", func() {
		resp, err := s.client.ListProblems(withTestUser(s.ctx, admin.Id), corev1.ListProblemsParams{
			Page:     corev1.NewOptInt32(1),
			PageSize: corev1.NewOptInt32(10),
		})
		s.Require().NoError(err)
		s.Require().NotNil(resp)
		s.GreaterOrEqual(len(resp.Problems), 1)
	})

	s.Run("ListProblemsOrdering", func() {
		secondResp, err := s.client.CreateProblem(withTestUser(s.ctx, admin.Id), corev1.CreateProblemParams{
			Title:          "Second Problem",
			OrganizationID: corev1.NewOptUUID(org.ID),
			TemplateID:     "builtin:a-plus-b",
		})
		s.Require().NoError(err)
		s.Require().NotNil(secondResp)
		secondProblemID := secondResp.ID

		// Explicit descending order puts the newest problem first.
		descResp, err := s.client.ListProblems(withTestUser(s.ctx, admin.Id), corev1.ListProblemsParams{
			OrganizationID: corev1.NewOptUUID(org.ID),
			Descending:     corev1.NewOptBool(true),
		})
		s.Require().NoError(err)
		s.Require().NotNil(descResp)
		s.Require().GreaterOrEqual(len(descResp.Problems), 2)
		s.Equal(secondProblemID, descResp.Problems[0].ID)
		s.Equal(problemID, descResp.Problems[1].ID)

		// Omitting the order defaults to newest first.
		defaultResp, err := s.client.ListProblems(withTestUser(s.ctx, admin.Id), corev1.ListProblemsParams{
			OrganizationID: corev1.NewOptUUID(org.ID),
		})
		s.Require().NoError(err)
		s.Require().NotNil(defaultResp)
		s.Require().GreaterOrEqual(len(defaultResp.Problems), 2)
		s.Equal(secondProblemID, defaultResp.Problems[0].ID)
		s.Equal(problemID, defaultResp.Problems[1].ID)

		// Ascending order puts the oldest problem first.
		ascResp, err := s.client.ListProblems(withTestUser(s.ctx, admin.Id), corev1.ListProblemsParams{
			OrganizationID: corev1.NewOptUUID(org.ID),
			Descending:     corev1.NewOptBool(false),
		})
		s.Require().NoError(err)
		s.Require().NotNil(ascResp)
		s.Require().GreaterOrEqual(len(ascResp.Problems), 2)
		s.Equal(problemID, ascResp.Problems[0].ID)
		s.Equal(secondProblemID, ascResp.Problems[1].ID)

		err = s.client.DeleteProblem(withTestUser(s.ctx, admin.Id), corev1.DeleteProblemParams{
			ID: secondProblemID,
		})
		s.Require().NoError(err)
	})

	s.Run("DeleteProblem", func() {
		err := s.client.DeleteProblem(withTestUser(s.ctx, admin.Id), corev1.DeleteProblemParams{
			ID: problemID,
		})
		s.Require().NoError(err)
	})
}

func (s *IntegrationTestSuite) TestProblemTemplates() {
	admin := s.createUser("admin_templates", accessmodel.UserRoleAdmin)
	org := s.createOrganization("templates-org", "Templates Organization", admin.Id)

	var problemID uuid.UUID

	s.Run("CreateProblemA", func() {
		title := "Problem A"
		resp, err := s.client.CreateProblem(withTestUser(s.ctx, admin.Id), corev1.CreateProblemParams{
			Title:          title,
			OrganizationID: corev1.NewOptUUID(org.ID),
			TemplateID:     "builtin:a-plus-b",
		})
		s.Require().NoError(err)
		s.Require().NotNil(resp)
		problemID = resp.ID
	})

	// A problem without a package cannot become a template.
	s.Run("SetTemplateFailsNoPackages", func() {
		isTemplate := true
		err := s.client.UpdateProblem(withTestUser(s.ctx, admin.Id), &corev1.UpdateProblemRequestModel{
			IsTemplate: corev1.NewOptBool(isTemplate),
		}, corev1.UpdateProblemParams{
			ID: problemID,
		})
		s.Require().Error(err)
		s.Equal(http.StatusBadRequest, s.getStatusCode(err))
	})

	s.Run("BuildPackage", func() {
		s.onlyMainSolution(admin.Id, problemID)
		s.Require().NotEqual(uuid.Nil(), s.buildPackage(admin.Id, problemID))
	})

	// Forking needs ProblemRead on the source, not the template flag; public visibility is not enough.
	s.Run("ForkProblem", func() {
		maintainer := s.createUser("fork_maintainer", accessmodel.UserRoleUser)
		outsider := s.createUser("fork_outsider", accessmodel.UserRoleUser)
		s.Require().NoError(s.organizationsRepo.AddMember(s.ctx, org.ID, maintainer.Id, accessmodel.OrganizationMaintainer))
		_, err := s.dbPool.Exec(s.ctx, "UPDATE problems SET visibility='public' WHERE id=$1", problemID)
		s.Require().NoError(err)
		params := corev1.CreateProblemParams{Title: "Fork", OrganizationID: corev1.NewOptUUID(org.ID), TemplateID: problemID.String()}
		_, err = s.client.CreateProblem(withTestUser(s.ctx, outsider.Id), params)
		s.Require().Error(err)

		fork, err := s.client.CreateProblem(withTestUser(s.ctx, maintainer.Id), params)
		s.Require().NoError(err)
		ctx := withTestUser(s.ctx, maintainer.Id)
		draft, err := s.client.GetProblemDraft(ctx, corev1.GetProblemDraftParams{ID: fork.ID})
		s.Require().NoError(err)
		draft.Title = "Fork edited"
		_, err = s.client.SaveProblemDraft(ctx, draft, corev1.SaveProblemDraftParams{ID: fork.ID, ExpectedRevision: draft.Revision})
		s.Require().NoError(err)
		original, err := s.client.GetProblemDraft(withTestUser(s.ctx, admin.Id), corev1.GetProblemDraftParams{ID: problemID})
		s.Require().NoError(err)
		s.Equal("Problem A", original.Title)
	})

	// A published package allows the problem to become a template.
	s.Run("SetTemplateSucceeds", func() {
		isTemplate := true
		err := s.client.UpdateProblem(withTestUser(s.ctx, admin.Id), &corev1.UpdateProblemRequestModel{
			IsTemplate: corev1.NewOptBool(isTemplate),
		}, corev1.UpdateProblemParams{
			ID: problemID,
		})
		s.Require().NoError(err)

		getResp, err := s.client.GetProblem(withTestUser(s.ctx, admin.Id), corev1.GetProblemParams{
			ID: problemID,
		})
		s.Require().NoError(err)
		s.Require().NotNil(getResp)
		s.True(getResp.Problem.IsTemplate)
	})

	s.Run("ListProblemTemplates", func() {
		tmplResp, err := s.client.ListProblemTemplates(withTestUser(s.ctx, admin.Id), corev1.ListProblemTemplatesParams{
			OrganizationID: corev1.NewOptUUID(org.ID),
		})
		s.Require().NoError(err)
		s.Require().NotNil(tmplResp)
		s.GreaterOrEqual(len(tmplResp), 4)
	})

	s.Run("CreateProblemFromTemplate", func() {
		title := "Problem B"
		templateID := problemID.String()
		resp, err := s.client.CreateProblem(withTestUser(s.ctx, admin.Id), corev1.CreateProblemParams{
			Title:          title,
			OrganizationID: corev1.NewOptUUID(org.ID),
			TemplateID:     templateID,
		})
		s.Require().NoError(err)
		s.Require().NotNil(resp)
		newProblemID := resp.ID

		getResp, err := s.client.GetProblem(withTestUser(s.ctx, admin.Id), corev1.GetProblemParams{
			ID: newProblemID,
		})
		s.Require().NoError(err)
		s.Require().NotNil(getResp)
		s.Equal("Problem B", getResp.Problem.Title)
		s.False(getResp.Problem.IsTemplate)
	})
}

func (s *IntegrationTestSuite) TestBankSearch() {
	owner := s.createUser("teacher_search", accessmodel.UserRoleUser)
	org := s.createOrganization("bank", "Search bank", owner.Id)
	ctx := withTestUser(s.ctx, owner.Id)
	create := func(title string) *corev1.ProblemDraft {
		problem, err := s.client.CreateProblem(ctx, corev1.CreateProblemParams{Title: title, OrganizationID: corev1.NewOptUUID(org.ID), TemplateID: "builtin:a-plus-b"})
		s.Require().NoError(err)
		draft, err := s.client.GetProblemDraft(ctx, corev1.GetProblemDraftParams{ID: problem.ID})
		s.Require().NoError(err)
		return draft
	}
	d := create("Graphs 2")
	d.Tags = []string{"dijkstra"}
	d.Difficulty = corev1.NewOptInt32(1400)
	d.Origin = corev1.NewOptProblemOrigin(corev1.ProblemOrigin{Name: "Regional", ID: corev1.NewOptString("101")})
	d.Statements[0].Legend = "Count the lanterns. Comptez les étoiles."
	saved, err := s.client.SaveProblemDraft(ctx, d, corev1.SaveProblemDraftParams{ID: d.ProblemID, ExpectedRevision: d.Revision})
	s.Require().NoError(err)
	s.Require().Equal(d.Tags, saved.Tags)
	s.Require().Equal(d.Origin, saved.Origin)
	s.Require().NoError(s.client.UpdateProblem(ctx, &corev1.UpdateProblemRequestModel{Visibility: corev1.NewOptString("public")}, corev1.UpdateProblemParams{ID: d.ProblemID}))
	create("Алгоритм Дейкстра")
	for _, q := range []string{"дейкстра", "графы", "lanterns", "count glowing lanterns", "COMPTEZ mille étoiles", "Regional 101"} {
		params := corev1.ListProblemsParams{Search: corev1.NewOptString(q), OrganizationID: corev1.NewOptUUID(org.ID)}
		res, err := s.client.ListProblems(ctx, params)
		s.Require().NoError(err)
		s.Require().NotEmpty(res.Problems, q)
		s.Equal(d.ProblemID, res.Problems[0].ID, q)
		s.Equal(d.Tags, res.Problems[0].Tags)
		public, err := s.client.ListProblems(s.ctx, params)
		s.Require().NoError(err)
		s.Empty(public.Problems, q)
	}
	// A common word alone must not match an unrelated statement.
	for _, q := range []string{"the telescope", "les les télescopes"} {
		unrelated, err := s.client.ListProblems(ctx, corev1.ListProblemsParams{Search: corev1.NewOptString(q)})
		s.Require().NoError(err)
		s.Empty(unrelated.Problems, q)
	}
	params := corev1.ListProblemsParams{Tags: []string{"graphs", "shortest-paths"}, DifficultyMin: corev1.NewOptInt32(1400)}
	res, err := s.client.ListProblems(ctx, params)
	s.Require().NoError(err)
	s.Require().Len(res.Problems, 1)
	params.ExcludeTags = []string{"dijkstra"}
	res, err = s.client.ListProblems(ctx, params)
	s.Require().NoError(err)
	s.Empty(res.Problems)

	// Direct tags outrank inherited ones even when the latter also match the title.
	direct := create("Connectivity")
	direct.Tags = []string{"graphs"}
	_, err = s.client.SaveProblemDraft(ctx, direct, corev1.SaveProblemDraftParams{ID: direct.ProblemID, ExpectedRevision: direct.Revision})
	s.Require().NoError(err)
	res, err = s.client.ListProblems(ctx, corev1.ListProblemsParams{Search: corev1.NewOptString("graphs"), OrganizationID: corev1.NewOptUUID(org.ID)})
	s.Require().NoError(err)
	s.Require().Len(res.Problems, 2)
	s.Equal(direct.ProblemID, res.Problems[0].ID)
	s.Equal(d.ProblemID, res.Problems[1].ID)

	// An algorithm word inside a misspelled title should not bury the title.
	target := create("Graphs and Bridges in Winter")
	res, err = s.client.ListProblems(ctx, corev1.ListProblemsParams{Search: corev1.NewOptString("Graphs and Bridges in Winetr"), OrganizationID: corev1.NewOptUUID(org.ID)})
	s.Require().NoError(err)
	s.Require().NotEmpty(res.Problems)
	s.Equal(target.ProblemID, res.Problems[0].ID)

	s.encoderErr = errors.New("encoder offline")
	params = corev1.ListProblemsParams{Semantic: corev1.NewOptBool(true), Search: corev1.NewOptString("Graphs and Bridges in Winter"), OrganizationID: corev1.NewOptUUID(org.ID)}
	res, err = s.client.ListProblems(ctx, params)
	s.Require().NoError(err)
	s.False(res.Semantic.Or(true))
	s.Require().NotEmpty(res.Problems)
	s.Equal(target.ProblemID, res.Problems[0].ID)
	dictionary, err := s.client.ListProblemTags(ctx)
	s.Require().NoError(err)
	s.Require().NotEmpty(dictionary)
	params.Search = corev1.NewOptString("графы")
	res, err = s.client.ListProblems(ctx, params)
	s.Require().NoError(err)
	s.Require().NotEmpty(res.Problems)
}
