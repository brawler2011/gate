package core

import (
	"context"
	"io"
	"uuid"

	"github.com/brawler2011/gate/backend/pkg/outputs"

	"github.com/brawler2011/gate/backend/internal/invitations"

	paging "github.com/brawler2011/gate/backend/internal/page"

	"github.com/brawler2011/gate/backend/internal/blogs"
	"github.com/brawler2011/gate/backend/internal/identity"

	contests "github.com/brawler2011/gate/backend/internal/contests"
	"github.com/brawler2011/gate/backend/internal/problems"

	accessmodel "github.com/brawler2011/gate/backend/internal/access/model"
	contestsmodel "github.com/brawler2011/gate/backend/internal/contests/model"
	identitymodel "github.com/brawler2011/gate/backend/internal/identity/model"
	judgingmodel "github.com/brawler2011/gate/backend/internal/judging/model"
	organizationsmodel "github.com/brawler2011/gate/backend/internal/organizations/model"
	problemsmodel "github.com/brawler2011/gate/backend/internal/problems/model"
	submissionsmodel "github.com/brawler2011/gate/backend/internal/submissions/model"
)

type AuthUC interface {
	Register(ctx context.Context, username, email, password string) (accessmodel.User, error)
	CompleteAccountSetup(context.Context, string, string, string, string) (accessmodel.User, uuid.UUID, error)
	Login(ctx context.Context, identifier, password string) (accessmodel.User, uuid.UUID, error)
	Logout(ctx context.Context, sessionID uuid.UUID) error

	VerifyEmail(ctx context.Context, token string) (accessmodel.User, uuid.UUID, error)
	ResendVerificationEmail(ctx context.Context, identifier string) error
	ForgotPassword(ctx context.Context, identifier string) error
	ResetPassword(ctx context.Context, token, newPassword string) error
	ChangePassword(ctx context.Context, userID uuid.UUID, oldPassword, newPassword string) (uuid.UUID, error)
	RequestEmailChange(ctx context.Context, userID uuid.UUID, password, newEmail string) error
	ConfirmEmailChange(ctx context.Context, token string) error
}

type APIKeysUC interface {
	ListPersonalAPIKeys(ctx context.Context) ([]identitymodel.APIKey, error)
	CreatePersonalAPIKey(ctx context.Context, input identitymodel.CreateAPIKeyInput) (identitymodel.APIKey, string, error)
	RevokePersonalAPIKey(ctx context.Context, keyID uuid.UUID) error
	ListOrganizationAPIKeys(ctx context.Context, orgLogin string) ([]identitymodel.APIKey, error)
	CreateOrganizationAPIKey(ctx context.Context, orgLogin string, input identitymodel.CreateAPIKeyInput) (identitymodel.APIKey, string, error)
	RevokeOrganizationAPIKey(ctx context.Context, orgLogin string, keyID uuid.UUID) error
}

type ContestsUC interface {
	GetContest(ctx context.Context, id uuid.UUID) (contestsmodel.Contest, error)
	CreateContest(ctx context.Context, c *contestsmodel.CreateContestInput) (uuid.UUID, string, error)
	UpdateContest(ctx context.Context, c contestsmodel.ContestUpdateInput) error
	DeleteContest(ctx context.Context, id uuid.UUID) error

	UpdateContestMember(ctx context.Context, contestID, userID uuid.UUID, role accessmodel.ContestRole) error
	DeleteParticipant(ctx context.Context, c contestsmodel.ParticipantDeletion) error

	CreateContestTeam(ctx context.Context, contestID, teamID uuid.UUID, role accessmodel.ContestRole) error
	UpdateContestTeamRole(ctx context.Context, contestID, teamID uuid.UUID, role accessmodel.ContestRole) error
	DeleteContestTeam(ctx context.Context, contestID, teamID uuid.UUID) error

	CreateContestProblem(ctx context.Context, c contestsmodel.ContestProblemCreation) error

	DeleteContestProblem(ctx context.Context, c contestsmodel.ContestProblemDeletion) error
	ReorderContestProblems(ctx context.Context, contestId uuid.UUID, problems []contestsmodel.ContestProblemReorderItem) error
	UpdateContestProblemSettings(ctx context.Context, contestID, problemID uuid.UUID, patch contestsmodel.ContestProblemPatch) error

	GetContestScoreboardSnapshot(ctx context.Context, contestID uuid.UUID, unfrozen, virtual bool) (*contestsmodel.ScoreboardSnapshot, error)
	StartVirtualRun(ctx context.Context, contestID uuid.UUID) (contestsmodel.VirtualRun, error)
	FinishVirtualRun(ctx context.Context, contestID uuid.UUID) error

	BlockProblemForUser(ctx context.Context, contestID, userID, problemID uuid.UUID, reason *string) error
	UnblockProblemForUser(ctx context.Context, contestID, userID, problemID uuid.UUID, rejudgeSubmissions bool) error
	GetProblemBlockStatusForUser(ctx context.Context, contestID, userID, problemID uuid.UUID) (*contestsmodel.ContestUserProblemBlock, error)

	CreateJoinRequest(ctx context.Context, contestID uuid.UUID, message *string) (*contestsmodel.ContestJoinRequest, bool, error)
	ListJoinRequests(ctx context.Context, contestID uuid.UUID) ([]contestsmodel.ContestJoinRequest, error)
	CancelJoinRequest(ctx context.Context, contestID, requestID uuid.UUID) error
	ResolveJoinRequest(ctx context.Context, contestID, requestID uuid.UUID, approve bool) error

	GetContestTeams(context.Context, uuid.UUID) ([]contestsmodel.ContestTeam, error)
	ListContests(context.Context, contestsmodel.ListContestsFilter) (*contestsmodel.ContestsList, error)
	ListContestMembers(context.Context, contestsmodel.ParticipantsFilter) (*contestsmodel.ContestMembersList, error)
}

type DraftsUC interface {
	CreateDraft(ctx context.Context, creation *contestsmodel.ContestDraftCreation) (uuid.UUID, error)
	DeleteDraft(ctx context.Context, contestID, draftID uuid.UUID) error
	ListDrafts(ctx context.Context, filter contestsmodel.ContestDraftsFilter) (*contestsmodel.ContestDraftsList, error)
}

type NotificationsUC interface {
	MarkAsRead(ctx context.Context, id uuid.UUID) error
	MarkAllAsRead(ctx context.Context) error
}

type OrganizationsUC interface {
	UpdateMemberRole(context.Context, string, uuid.UUID, accessmodel.OrganizationRole) error
	ListDirectAccess(context.Context, string, organizationsmodel.AccessTarget, string, int32) ([]organizationsmodel.DirectAccess, error)
	SetDirectAccess(context.Context, string, organizationsmodel.AccessTarget, uuid.UUID, bool) error
	CreateOrganization(ctx context.Context, input *organizationsmodel.CreateOrganizationInput) (*organizationsmodel.Organization, error)
	GetOrganizationByLogin(ctx context.Context, login string) (*organizationsmodel.Organization, error)
	ListOrganizations(ctx context.Context, filter *organizationsmodel.OrganizationFilter) (*organizationsmodel.OrganizationList, error)
	UpdateOrganizationByLogin(ctx context.Context, login string, input *organizationsmodel.UpdateOrganizationInput) error
	DeleteOrganizationByLogin(ctx context.Context, login string) error

	AddMemberByLogin(ctx context.Context, login string, input *organizationsmodel.AddOrganizationMemberInput) error
	ListMembersByLogin(ctx context.Context, login string, request paging.Request) (*paging.List[organizationsmodel.OrganizationMember], error)
	RemoveMemberByLogin(ctx context.Context, login string, userID uuid.UUID) error
	ResetManagedPassword(context.Context, string, uuid.UUID, string) error
	UpdateMemberDisplayName(context.Context, string, uuid.UUID, string) error
	BatchCreateUsers(ctx context.Context, input organizationsmodel.BatchCreateOrganizationUsersInput) (*organizationsmodel.BatchCreateOrganizationUsersResult, error)

	CreateJoinRequest(ctx context.Context, orgLogin string, message *string) (*organizationsmodel.OrganizationJoinRequest, bool, error)
	ListJoinRequests(ctx context.Context, orgLogin string) ([]organizationsmodel.OrganizationJoinRequest, error)
	CancelJoinRequest(ctx context.Context, orgLogin string, requestID uuid.UUID) error
	ApproveJoinRequest(ctx context.Context, orgLogin string, requestID uuid.UUID, role accessmodel.OrganizationRole) error
	RejectJoinRequest(ctx context.Context, orgLogin string, requestID uuid.UUID) error
	GetMyPendingJoinRequest(ctx context.Context, orgLogin string) (*organizationsmodel.OrganizationJoinRequest, error)

	ListProblemShares(ctx context.Context, orgLogin string) ([]organizationsmodel.ProblemShare, error)
	AddProblemShare(ctx context.Context, orgLogin, targetLogin string) error
	RemoveProblemShare(ctx context.Context, orgLogin, targetLogin string) error

	ListContestFolders(ctx context.Context, orgLogin string) ([]organizationsmodel.ContestFolder, error)
	CreateContestFolder(ctx context.Context, orgLogin string, input organizationsmodel.CreateContestFolderInput) (uuid.UUID, error)
	UpdateContestFolder(ctx context.Context, orgLogin string, folderID uuid.UUID, input organizationsmodel.UpdateContestFolderInput) error
	DeleteContestFolder(ctx context.Context, orgLogin string, folderID uuid.UUID) error
	AddContestFolderTeam(ctx context.Context, orgLogin string, folderID, teamID uuid.UUID, role accessmodel.ContestRole) error
	RemoveContestFolderTeam(ctx context.Context, orgLogin string, folderID, teamID uuid.UUID) error
}

type InvitationsUC interface {
	InviteToOrganization(ctx context.Context, orgLogin string, userID uuid.UUID, role accessmodel.OrganizationRole) (*invitations.Invitation, error)
	InviteToContest(ctx context.Context, contestID, userID uuid.UUID) (*invitations.Invitation, error)
	ListOrganizationInvitations(ctx context.Context, orgLogin string) ([]invitations.Invitation, error)
	ListContestInvitations(ctx context.Context, contestID uuid.UUID) ([]invitations.Invitation, error)
	CancelInvitation(ctx context.Context, id uuid.UUID) error
	AcceptInvitation(ctx context.Context, id uuid.UUID) error
	DeclineInvitation(ctx context.Context, id uuid.UUID) error

	JoinLink(ctx context.Context, target invitations.Target) (*string, error)
	ResetJoinLink(ctx context.Context, target invitations.Target) (string, error)
	DisableJoinLink(ctx context.Context, target invitations.Target) error
	LinkTarget(ctx context.Context, token string) (invitations.Target, error)
	FollowJoinLink(ctx context.Context, token string) (invitations.Target, error)
}

type ProblemsUC interface {
	GetProblemDetails(context.Context, uuid.UUID) (*problemsmodel.ProblemDetails, error)
	DeleteProblem(ctx context.Context, id uuid.UUID) error
	UpdateProblem(ctx context.Context, id uuid.UUID, problem *problemsmodel.ProblemUpdate) error

	CreateProblemMember(ctx context.Context, problemID, userID uuid.UUID, role accessmodel.ProblemRole) error
	UpdateProblemMemberRole(ctx context.Context, problemID, userID uuid.UUID, role accessmodel.ProblemRole) error
	RemoveProblemMember(ctx context.Context, problemID, userID uuid.UUID) error

	ListProblemMembers(context.Context, uuid.UUID, paging.Request) (*paging.List[problemsmodel.ProblemMember], error)
	ListProblems(context.Context, *problemsmodel.ProblemsFilter) (*problemsmodel.ProblemsList, error)
	ListTemplates(context.Context, uuid.UUID) ([]problems.Template, error)
}

type SubmissionsUC interface {
	CreateSubmission(ctx context.Context, creation *submissionsmodel.SubmissionCreation) (uuid.UUID, error)
	ImportSubmission(ctx context.Context, creation *submissionsmodel.SubmissionCreation) (uuid.UUID, error)
	CreateOutputsSubmission(ctx context.Context, creation *submissionsmodel.SubmissionCreation, archive outputs.Archive) (uuid.UUID, error)
	OpenOutputs(ctx context.Context, id uuid.UUID) (io.ReadCloser, error)
	GetSubmission(ctx context.Context, id uuid.UUID) (submissionsmodel.Submission, error)
	ListSubmissions(ctx context.Context, filter submissionsmodel.SubmissionsFilter) (*submissionsmodel.SubmissionsList, error)

	SetSubmissionBlocked(ctx context.Context, submissionID uuid.UUID, blocked bool, reason *string) error
	RejudgeSubmissions(ctx context.Context, filter submissionsmodel.RejudgeFilter) (int, error)
}

type TeamsUC interface {
	CreateTeam(ctx context.Context, input *organizationsmodel.CreateTeamInput) (*organizationsmodel.Team, error)
	GetTeam(ctx context.Context, teamID uuid.UUID) (*organizationsmodel.Team, error)
	ListTeams(ctx context.Context, filter *organizationsmodel.TeamsFilter) (*organizationsmodel.TeamsList, error)
	UpdateTeam(ctx context.Context, teamID uuid.UUID, input *organizationsmodel.UpdateTeamInput) error
	DeleteTeam(ctx context.Context, teamID uuid.UUID) error

	AddTeamMember(ctx context.Context, input *organizationsmodel.AddTeamMemberInput) error
	ListTeamMembers(ctx context.Context, teamID uuid.UUID, request paging.Request) (*paging.List[organizationsmodel.TeamMember], error)
	UpdateTeamMemberRole(ctx context.Context, teamID, userID uuid.UUID, role accessmodel.TeamRole) error
	RemoveTeamMember(ctx context.Context, teamID, userID uuid.UUID) error
}

type UsersUC interface {
	UpdateUser(ctx context.Context, input identitymodel.UpdateUserInput) error
	ClaimTemporaryUser(ctx context.Context, caller accessmodel.User, input identitymodel.ClaimTemporaryUserInput) (identitymodel.ClaimTemporaryUserResult, error)
	AdminSetPassword(ctx context.Context, username, newPassword string) error
	AdminSendPasswordReset(ctx context.Context, username string) error
	AdminChangeEmail(ctx context.Context, username, newEmail string, withConfirmation bool) error
	AdminResendVerification(ctx context.Context, username string) error
}

type ContestDetails interface {
	GetContestDetails(context.Context, string, string) (*contests.ContestDetails, error)
	GetContestProblemDetails(context.Context, uuid.UUID, uuid.UUID) (*contests.ContestProblemDetails, error)
	OpenProblemPDF(ctx context.Context, contestID, problemID uuid.UUID, language string) (io.ReadCloser, error)
	OpenProblemFiles(ctx context.Context, contestID, problemID uuid.UUID) (io.ReadCloser, error)
	OpenProblemAsset(context.Context, uuid.UUID, uuid.UUID, string) (io.ReadCloser, string, error)
}

type BookletsReader interface {
	List(ctx context.Context, contestID uuid.UUID) ([]contests.BookletStatus, error)
	Open(ctx context.Context, contestID uuid.UUID, language string) (io.ReadCloser, error)
}

type AvatarsUC interface {
	UploadAvatar(ctx context.Context, username string, fileReader io.Reader, filename, contentType string) (uuid.UUID, error)
	DeleteAvatar(ctx context.Context, username string) error
	GetAvatar(ctx context.Context, username string, ifNoneMatch *string) (identity.AvatarImage, error)
}

type BlogsUC interface {
	CreatePost(ctx context.Context, title, text, description string, imageReader io.Reader, filename string) (uuid.UUID, error)
	UpdatePost(ctx context.Context, id uuid.UUID, title, text, description *string, imageReader io.Reader, filename string) error
	DeletePost(ctx context.Context, id uuid.UUID) error
	GetPostImage(ctx context.Context, imageKey string, ifNoneMatch *string) (blogs.PostImage, error)
}

type AnnouncementsUC interface {
	CreateAnnouncement(ctx context.Context, input *contestsmodel.CreateContestAnnouncementInput) (*contestsmodel.ContestAnnouncement, error)
	DeleteAnnouncement(ctx context.Context, announcementID, contestID uuid.UUID) error
	ListAnnouncements(ctx context.Context, contestID uuid.UUID, page, pageSize int32) (*contestsmodel.ContestAnnouncementsList, error)
}

type ClarificationsUC interface {
	CreateClarification(ctx context.Context, input *contestsmodel.CreateContestClarificationInput) (*contestsmodel.ContestClarification, error)
	AnswerClarification(ctx context.Context, input *contestsmodel.AnswerContestClarificationInput) (*contestsmodel.ContestClarification, error)
	ListClarifications(context.Context, uuid.UUID, *contestsmodel.ContestClarificationsFilter) (*contestsmodel.ContestClarificationsList, error)
}

type SystemStatusReader interface {
	SystemStatus(ctx context.Context) (judgingmodel.SystemStatus, error)
}
