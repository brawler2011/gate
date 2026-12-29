package organizations

import (
	"context"
	"uuid"

	"github.com/brawler2011/gate/backend/internal/access"
	paging "github.com/brawler2011/gate/backend/internal/page"

	notificationsmodel "github.com/brawler2011/gate/backend/internal/notifications/model"
	organizationsmodel "github.com/brawler2011/gate/backend/internal/organizations/model"
)

type NotificationsUC interface {
	SendEmail(context.Context, notificationsmodel.Notification)
}

type OrganizationsRepo interface {
	GetOrganizationByID(ctx context.Context, id uuid.UUID) (*organizationsmodel.Organization, error)
	GetOrganizationByLogin(ctx context.Context, login string) (*organizationsmodel.Organization, error)
	ListOrganizations(ctx context.Context, scope access.ListScope, filter *organizationsmodel.OrganizationFilter) ([]organizationsmodel.Organization, int32, error)

	ListMembersPage(ctx context.Context, orgID uuid.UUID, request paging.Request) ([]organizationsmodel.OrganizationMember, int32, error)

	GetPendingJoinRequest(ctx context.Context, orgID, userID uuid.UUID) (*organizationsmodel.OrganizationJoinRequest, error)
	ListJoinRequests(ctx context.Context, orgID uuid.UUID, status *string) ([]organizationsmodel.OrganizationJoinRequest, error)

	ListProblemShares(ctx context.Context, ownerOrgID uuid.UUID) ([]organizationsmodel.ProblemShare, error)
	ListContestFolders(ctx context.Context, a access.OrganizationAccess, orgID uuid.UUID) ([]organizationsmodel.ContestFolder, error)
}

type TeamsRepo interface {
	GetTeamByID(ctx context.Context, id uuid.UUID) (*organizationsmodel.Team, error)

	ListTeams(ctx context.Context, scope access.ListScope, filter *organizationsmodel.TeamsFilter) ([]organizationsmodel.Team, int32, error)

	ListTeamMembers(ctx context.Context, teamID uuid.UUID, request paging.Request) ([]organizationsmodel.TeamMember, int32, error)
}
