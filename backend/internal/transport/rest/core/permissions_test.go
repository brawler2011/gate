package core

import (
	"context"
	"testing"
	"uuid"

	corev1 "github.com/brawler2011/gate/backend/contracts/core/v1"
	"github.com/brawler2011/gate/backend/internal/access"
	"github.com/brawler2011/gate/backend/internal/access/accesstest"
	m "github.com/brawler2011/gate/backend/internal/access/model"

	"github.com/stretchr/testify/require"
)

func TestMemberPermissionProjection(t *testing.T) {
	org, team, target := uuid.New(), uuid.New(), uuid.New()
	actor := m.User{Id: uuid.New(), Role: m.UserRoleUser}
	ctx := m.WithUser(context.Background(), actor)
	for _, tc := range []struct {
		role    m.OrganizationRole
		manager uuid.UUID
		allowed bool
	}{
		{m.OrganizationAdmin, org, true},
		{m.OrganizationMaintainer, org, false},
		{m.OrganizationMember, org, false},
		{m.OrganizationOwner, uuid.New(), false},
		{m.OrganizationAdmin, uuid.Nil(), false},
	} {
		loader := accesstest.Loader{Organizations: map[uuid.UUID]access.OrganizationFacts{org: {ID: org}}, Teams: map[uuid.UUID]access.TeamFacts{team: {ID: team, OrganizationID: org, OrganizationRole: tc.role}}}
		loader.Grant(org, actor.Id, string(tc.role))
		loader.Grant(team, actor.Id, string(m.TeamMaintainer))
		server := &CoreServer{Permissions: access.NewPermissions(loader)}
		manager := corev1.NewOptUUID(tc.manager)
		orgs, err := projectResponse(server, ctx, &corev1.ListOrganizationMembersResponseModel{Members: []corev1.OrganizationMemberModel{{UserID: target, OrganizationID: org, Role: corev1.OrganizationMemberModelRoleMember, ManagedByOrganizationID: manager}}})
		require.NoError(t, err)
		require.Equal(t, tc.allowed, orgs.Members[0].Permissions.ResetPassword)
		require.Equal(t, tc.role != m.OrganizationMember, orgs.Members[0].Permissions.EditDisplayName)
		if tc.role == m.OrganizationAdmin {
			require.Equal(t, []string{string(m.OrganizationMaintainer)}, orgs.Members[0].Permissions.AssignableRoles)
		} else if tc.role == m.OrganizationOwner {
			require.Equal(t, []string{string(m.OrganizationMaintainer), string(m.OrganizationAdmin), string(m.OrganizationOwner)}, orgs.Members[0].Permissions.AssignableRoles)
		}

		orgResp, err := projectResponse(server, ctx, &corev1.GetOrganizationResponseModel{Organization: corev1.OrganizationModel{ID: org}})
		require.NoError(t, err)
		switch tc.role {
		case m.OrganizationOwner:
			require.Equal(t, []string{"member", "maintainer", "admin", "owner"}, orgResp.Organization.Permissions.InviteRoles)
		case m.OrganizationAdmin, m.OrganizationMaintainer:
			require.Equal(t, []string{"member", "maintainer"}, orgResp.Organization.Permissions.InviteRoles)
		default:
			require.Empty(t, orgResp.Organization.Permissions.InviteRoles)
		}
		teams, err := projectResponse(server, ctx, &corev1.ListTeamMembersResponseModel{Members: []corev1.TeamMemberModel{{UserID: target, TeamID: team, ManagedByOrganizationID: manager}}})
		require.NoError(t, err)
		require.Equal(t, tc.allowed, teams.Members[0].Permissions.ResetPassword)
		require.Equal(t, tc.role != m.OrganizationMember, teams.Members[0].Permissions.EditDisplayName)

		teamResp, err := projectResponse(server, ctx, &corev1.GetTeamResponseModel{Team: corev1.TeamModel{ID: team}})
		require.NoError(t, err)
		require.Equal(t, tc.role == m.OrganizationAdmin || tc.role == m.OrganizationOwner, teamResp.Team.Permissions.ManageAccess)
	}
}

func TestDirectAccessPermissionProjection(t *testing.T) {
	org := uuid.New()
	contestOwned, contestMod := uuid.New(), uuid.New()
	probNone, probViewer, probEditor := uuid.New(), uuid.New(), uuid.New()
	actor := m.User{Id: uuid.New(), Role: m.UserRoleUser}
	ctx := m.WithUser(context.Background(), actor)

	loader := accesstest.Loader{
		Organizations: map[uuid.UUID]access.OrganizationFacts{org: {ID: org}},
		Contests: map[uuid.UUID]access.ContestFacts{
			contestOwned: {},
			contestMod:   {},
		},
	}
	loader.Grant(org, actor.Id, string(m.OrganizationAdmin))
	loader.Grant(contestOwned, actor.Id, string(m.ContestOwner))
	loader.Grant(contestMod, actor.Id, string(m.ContestModerator))
	server := &CoreServer{Permissions: access.NewPermissions(loader)}

	// User problem direct access: grant when empty, revoke only viewer, not editor.
	userProblems, err := projectDirectAccess(server, ctx, &corev1.ListDirectAccessOK{
		Items: []corev1.ListDirectAccessOKItemsItem{
			{ID: probNone, Role: ""},
			{ID: probViewer, Role: string(m.ProblemViewer)},
			{ID: probEditor, Role: string(m.ProblemEditor)},
		},
	}, org, false, false)
	require.NoError(t, err)
	require.Equal(t, corev1.DirectAccessPermissionsModel{Grant: true, Revoke: false}, userProblems.Items[0].Permissions)
	require.Equal(t, corev1.DirectAccessPermissionsModel{Grant: false, Revoke: true}, userProblems.Items[1].Permissions)
	require.Equal(t, corev1.DirectAccessPermissionsModel{Grant: false, Revoke: false}, userProblems.Items[2].Permissions)

	// Team contest direct access: revoking moderator depends on actual contest role, not org delete.
	teamContests, err := projectDirectAccess(server, ctx, &corev1.ListDirectAccessOK{
		Items: []corev1.ListDirectAccessOKItemsItem{
			{ID: contestMod, Role: ""},
			{ID: contestMod, Role: string(m.ContestParticipant)},
			{ID: contestMod, Role: string(m.ContestModerator)},
			{ID: contestOwned, Role: string(m.ContestModerator)},
		},
	}, org, true, true)
	require.NoError(t, err)
	require.Equal(t, corev1.DirectAccessPermissionsModel{Grant: true, Revoke: false}, teamContests.Items[0].Permissions)
	require.Equal(t, corev1.DirectAccessPermissionsModel{Grant: false, Revoke: true}, teamContests.Items[1].Permissions)
	require.Equal(t, corev1.DirectAccessPermissionsModel{Grant: false, Revoke: false}, teamContests.Items[2].Permissions)
	require.Equal(t, corev1.DirectAccessPermissionsModel{Grant: false, Revoke: true}, teamContests.Items[3].Permissions)
}
