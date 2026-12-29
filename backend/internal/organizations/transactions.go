package organizations

import (
	"context"
	"uuid"

	"github.com/brawler2011/gate/backend/internal/access"
	accessmodel "github.com/brawler2011/gate/backend/internal/access/model"

	notificationsmodel "github.com/brawler2011/gate/backend/internal/notifications/model"

	identitymodel "github.com/brawler2011/gate/backend/internal/identity/model"
	organizationsmodel "github.com/brawler2011/gate/backend/internal/organizations/model"
)

type TeamTxStore interface {
	access.Loader
	GetTeamMember(context.Context, uuid.UUID, uuid.UUID) (*organizationsmodel.TeamMember, error)
	GetMember(context.Context, uuid.UUID, uuid.UUID) (*organizationsmodel.OrganizationMember, error)
	UpdateTeam(context.Context, uuid.UUID, *organizationsmodel.UpdateTeamInput) error
	DeleteTeam(context.Context, uuid.UUID) error
	UpdateTeamMemberRole(context.Context, uuid.UUID, uuid.UUID, accessmodel.TeamRole) error
	RemoveTeamMember(context.Context, uuid.UUID, uuid.UUID) error
	CreateTeam(ctx context.Context, input *organizationsmodel.CreateTeamInput) (*organizationsmodel.Team, error)
	AddTeamMember(ctx context.Context, teamID, userID uuid.UUID, role accessmodel.TeamRole) error
	AddTeamMembersBatch(ctx context.Context, teamID uuid.UUID, userIDs []uuid.UUID, role accessmodel.TeamRole) error
}

type TeamTransactions interface {
	Within(context.Context, func(TeamTxStore) error) error
}

type OrganizationTxStore interface {
	LockUser(context.Context, uuid.UUID) error
	UpdateUserPassword(context.Context, uuid.UUID, string) error
	DeleteSessionsByUserID(context.Context, uuid.UUID) error
	GetTeamByID(context.Context, uuid.UUID) (*organizationsmodel.Team, error)
	ListDirectAccess(context.Context, organizationsmodel.AccessTarget, string, int64) ([]organizationsmodel.DirectAccess, error)
	SetDirectAccess(context.Context, organizationsmodel.AccessTarget, uuid.UUID, bool, bool) error
	access.Loader
	GetOrganizationByID(context.Context, uuid.UUID) (*organizationsmodel.Organization, error)
	GetUserById(context.Context, uuid.UUID) (accessmodel.User, error)
	ListExistingUsernamesByPrefix(context.Context, string) ([]string, error)
	GetPendingJoinRequest(context.Context, uuid.UUID, uuid.UUID) (*organizationsmodel.OrganizationJoinRequest, error)
	UpdateOrganization(context.Context, uuid.UUID, *organizationsmodel.UpdateOrganizationInput) error
	QueueOrganizationBooklets(context.Context, uuid.UUID) error
	DeleteOrganization(context.Context, uuid.UUID) error
	AddMemberWithDisplayName(context.Context, uuid.UUID, uuid.UUID, accessmodel.OrganizationRole, *string) error
	AddMembersWithDisplayNamesBatch(context.Context, uuid.UUID, []uuid.UUID, accessmodel.OrganizationRole, []string) error
	UpdateMemberDisplayName(context.Context, uuid.UUID, uuid.UUID, *string) error
	UpdateMemberRole(context.Context, uuid.UUID, uuid.UUID, accessmodel.OrganizationRole) error
	RemoveMember(context.Context, uuid.UUID, uuid.UUID) error
	CreateJoinRequest(context.Context, *organizationsmodel.CreateOrganizationJoinRequestInput) (*organizationsmodel.OrganizationJoinRequest, error)
	ListAdminUserIDs(context.Context, uuid.UUID) ([]uuid.UUID, error)

	CreateNotification(context.Context, *notificationsmodel.CreateNotificationInput) (*notificationsmodel.Notification, error)
	CreateOrganization(ctx context.Context, input *organizationsmodel.CreateOrganizationInput) (*organizationsmodel.Organization, error)
	AddMember(ctx context.Context, orgID, userID uuid.UUID, role accessmodel.OrganizationRole) error
	CreateUser(ctx context.Context, params identitymodel.CreateUserParams) error
	CreateUsersBatch(ctx context.Context, users []identitymodel.CreateUserParams) error
	UpdateJoinRequestStatus(ctx context.Context, id uuid.UUID, status organizationsmodel.RequestStatus, reviewedBy *uuid.UUID) error
	GetJoinRequestByID(ctx context.Context, id uuid.UUID) (*organizationsmodel.OrganizationJoinRequest, error)
	GetMember(ctx context.Context, orgID, userID uuid.UUID) (*organizationsmodel.OrganizationMember, error)
	GetOrganizationByLogin(ctx context.Context, login string) (*organizationsmodel.Organization, error)
	AddProblemShare(ctx context.Context, ownerOrgID, targetOrgID uuid.UUID) error
	RemoveProblemShare(ctx context.Context, ownerOrgID, targetOrgID uuid.UUID) error

	CreateContestFolder(ctx context.Context, orgID uuid.UUID, parentID *uuid.UUID, title string) (*organizationsmodel.ContestFolder, error)
	GetContestFolderByID(ctx context.Context, id uuid.UUID) (*organizationsmodel.ContestFolder, error)
	UpdateContestFolder(ctx context.Context, id uuid.UUID, title *string, archived *bool) error
	ArchiveChildContestFolders(ctx context.Context, parentID uuid.UUID, archived bool) error
	ArchiveContestFolderTeams(ctx context.Context, folderID uuid.UUID, archived bool) error
	DeleteContestFolder(ctx context.Context, id uuid.UUID) error
	AddContestFolderTeam(ctx context.Context, folderID, teamID, orgID uuid.UUID, role accessmodel.ContestRole) error
	RemoveContestFolderTeam(ctx context.Context, folderID, teamID uuid.UUID) error
	CreateTeam(ctx context.Context, input *organizationsmodel.CreateTeamInput) (*organizationsmodel.Team, error)
	AddTeamMember(ctx context.Context, teamID, userID uuid.UUID, role accessmodel.TeamRole) error
	AddTeamMembersBatch(ctx context.Context, teamID uuid.UUID, userIDs []uuid.UUID, role accessmodel.TeamRole) error
}

type OrganizationTransactions interface {
	Within(context.Context, func(OrganizationTxStore) error) error
}
