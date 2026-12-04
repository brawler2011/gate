//go:build integration

package integration

import (
	corev1 "github.com/brawler2011/gate/backend/contracts/core/v1"
	accessmodel "github.com/brawler2011/gate/backend/internal/access/model"
)

func (s *IntegrationTestSuite) TestCreateOrganizationStoresJoinPolicy() {
	admin := s.createUser("corg_admin", accessmodel.UserRoleAdmin)
	for login, policy := range map[string]corev1.OptCreateOrganizationJoinPolicy{
		"corg-default": {},
		"corg-open":    corev1.NewOptCreateOrganizationJoinPolicy(corev1.CreateOrganizationJoinPolicyOpen),
	} {
		created, err := s.client.CreateOrganization(withTestUser(s.ctx, admin.Id), corev1.CreateOrganizationParams{Name: login, Login: corev1.NewOptString(login), JoinPolicy: policy})
		s.Require().NoError(err)
		var stored string
		s.Require().NoError(s.dbPool.QueryRow(s.ctx, "SELECT join_policy FROM organizations WHERE id = $1", created.ID).Scan(&stored))
		s.Equal(string(policy.Or(corev1.CreateOrganizationJoinPolicyByRequest)), stored)
	}
}
