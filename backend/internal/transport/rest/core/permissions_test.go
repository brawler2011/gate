package core

import (
	"context"
	"reflect"
	"testing"
	"uuid"

	corev1 "github.com/brawler2011/gate/backend/contracts/core/v1"
	"github.com/brawler2011/gate/backend/internal/access"
	"github.com/brawler2011/gate/backend/internal/access/accesstest"
	m "github.com/brawler2011/gate/backend/internal/access/model"

	"github.com/stretchr/testify/require"
)

func checkAllTruePermissions[P, M any](t *testing.T, convert func(P) M) {
	t.Helper()
	var src P
	sv := reflect.ValueOf(&src).Elem()
	for i := range sv.NumField() {
		sv.Field(i).SetBool(true)
	}
	dst := convert(src)
	dv := reflect.ValueOf(dst)
	require.Equal(t, sv.NumField(), dv.NumField(), "field count mismatch between %T and %T", src, dst)
	for i := range dv.NumField() {
		require.True(t, dv.Field(i).Bool(), "%T.%s was not mapped", dst, dv.Type().Field(i).Name)
	}
}

func TestPermissionsDTOMapsAllFields(t *testing.T) {
	checkAllTruePermissions(t, organizationPermissionsDTO)
	checkAllTruePermissions(t, teamPermissionsDTO)
	checkAllTruePermissions(t, problemPermissionsDTO)
	checkAllTruePermissions(t, contestPermissionsDTO)
	checkAllTruePermissions(t, contestProblemPermissionsDTO)
	checkAllTruePermissions(t, memberPermissionsDTO)
}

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
		orgs, err := projectResponse(server, ctx, &corev1.ListOrganizationMembersResponseModel{Members: []corev1.OrganizationMemberModel{{UserID: target, OrganizationID: org, ManagedByOrganizationID: manager}}})
		require.NoError(t, err)
		require.Equal(t, tc.allowed, orgs.Members[0].Permissions.ResetPassword)
		require.Equal(t, tc.role != m.OrganizationMember, orgs.Members[0].Permissions.EditDisplayName)
		teams, err := projectResponse(server, ctx, &corev1.ListTeamMembersResponseModel{Members: []corev1.TeamMemberModel{{UserID: target, TeamID: team, ManagedByOrganizationID: manager}}})
		require.NoError(t, err)
		require.Equal(t, tc.allowed, teams.Members[0].Permissions.ResetPassword)
		require.Equal(t, tc.role != m.OrganizationMember, teams.Members[0].Permissions.EditDisplayName)
	}
}
