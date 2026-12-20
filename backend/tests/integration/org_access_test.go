//go:build integration

package integration

import (
	"uuid"

	corev1 "github.com/brawler2011/gate/backend/contracts/core/v1"
	accessmodel "github.com/brawler2011/gate/backend/internal/access/model"
	organizationsmodel "github.com/brawler2011/gate/backend/internal/organizations/model"
	"github.com/brawler2011/gate/backend/tests/dbfixtures"
)

func (s *IntegrationTestSuite) TestOrganizationDirectAccess() {
	owner := s.createUser("grant_owner", accessmodel.UserRoleUser)
	member := s.createUser("grant_member", accessmodel.UserRoleUser)
	org := s.createOrganization("grants", "Grants", owner.Id)
	s.Require().NoError(s.organizationsRepo.AddMember(s.ctx, org.ID, member.Id, accessmodel.OrganizationMember))
	team, err := s.teamsRepo.CreateTeam(s.ctx, &organizationsmodel.CreateTeamInput{OrganizationID: org.ID, Name: "Team", Slug: "team"})
	s.Require().NoError(err)
	s.Require().NoError(s.teamsRepo.AddTeamMember(s.ctx, team.ID, member.Id, accessmodel.TeamMember))
	problem, contest := uuid.New(), uuid.New()
	s.Require().NoError(dbfixtures.InsertProblem(s.ctx, s.dbPool, dbfixtures.ProblemSpec{ID: problem, OrganizationID: org.ID, Owner: owner.Id, Title: "Private"}))
	s.Require().NoError(dbfixtures.InsertContest(s.ctx, s.dbPool, dbfixtures.ContestSpec{ID: contest, OrganizationID: org.ID, Owner: owner.Id, Login: "private"}))
	ctx := withTestUser(s.ctx, owner.Id)
	other := withTestUser(s.ctx, member.Id)
	for _, resource := range []uuid.UUID{problem, contest} {
		p := corev1.SetDirectAccessParams{Login: org.Login, TargetID: team.ID, Team: true, Contest: resource == contest, ResourceID: resource, Grant: true}
		s.Equal(403, s.getStatusCode(s.client.SetDirectAccess(other, p)))
		s.Require().NoError(s.client.SetDirectAccess(ctx, p))
		check := func(want bool) {
			var got bool
			q := "SELECT EXISTS(SELECT FROM problem_access WHERE problem_id=$1 AND user_id=$2)"
			if p.Contest {
				q = "SELECT EXISTS(SELECT FROM contest_access WHERE contest_id=$1 AND user_id=$2)"
			}
			s.Require().NoError(s.dbPool.QueryRow(s.ctx, q, resource, member.Id).Scan(&got))
			s.Equal(want, got)
		}
		check(true)
		list, err := s.client.ListDirectAccess(ctx, corev1.ListDirectAccessParams{Login: org.Login, TargetID: member.Id, Contest: p.Contest})
		s.Require().NoError(err)
		s.Require().Len(list.Items, 1)
		s.Empty(list.Items[0].Role)
		direct := p
		direct.TargetID = member.Id
		direct.Team = false
		s.Require().NoError(s.client.SetDirectAccess(ctx, direct))
		p.Grant = false
		s.Require().NoError(s.client.SetDirectAccess(ctx, p))
		check(true)
		direct.Grant = false
		s.Require().NoError(s.client.SetDirectAccess(ctx, direct))
		check(false)
	}
	role := corev1.UpdateOrganizationMemberRoleParams{Login: org.Login, UserID: member.Id, Role: "admin"}
	s.Equal(403, s.getStatusCode(s.client.UpdateOrganizationMemberRole(other, role)))
	s.Require().NoError(s.client.UpdateOrganizationMemberRole(ctx, role))
	m, err := s.organizationsRepo.GetMember(s.ctx, org.ID, member.Id)
	s.Require().NoError(err)
	s.Equal(accessmodel.OrganizationAdmin, m.Role)
}

func (s *IntegrationTestSuite) TestOrganizationRequestNotification() {
	owner := s.createUser("request_owner", accessmodel.UserRoleUser)
	applicant := s.createUser("applicant", accessmodel.UserRoleUser)
	org := s.createOrganization("requests", "Requests", owner.Id)
	req, err := s.client.CreateOrganizationJoinRequest(withTestUser(s.ctx, applicant.Id), corev1.NewOptCreateOrganizationJoinRequestModel(corev1.CreateOrganizationJoinRequestModel{}), corev1.CreateOrganizationJoinRequestParams{Login: org.Login})
	s.Require().NoError(err)
	ctx := withTestUser(s.ctx, owner.Id)
	notification := func() corev1.NotificationModel {
		list, err := s.client.ListNotifications(ctx, corev1.ListNotificationsParams{})
		s.Require().NoError(err)
		s.Require().Len(list.Notifications, 1)
		return list.Notifications[0]
	}
	n := notification()
	s.Contains(n.Body, "@applicant")
	s.Equal("/requests/members", n.Link.Value)
	s.Contains(n.Data.Value, "request_id")
	s.Require().NoError(s.client.ResolveOrganizationJoinRequest(ctx, &corev1.ResolveOrganizationJoinRequestModel{Status: "rejected"}, corev1.ResolveOrganizationJoinRequestParams{Login: org.Login, ID: req.Request.Value.ID}))
	s.Equal("true", string(notification().Data.Value["resolved"]))
}
