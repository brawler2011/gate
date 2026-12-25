package middleware

import (
	corev1 "github.com/brawler2011/gate/backend/contracts/core/v1"
	identitymodel "github.com/brawler2011/gate/backend/internal/identity/model"
)

// apiKeyOperationScopes defines the explicit allowlist of operations accessible with an API key.
// An empty scope value means any valid API key may call the operation (e.g. GetMe).
// Any operation absent from this map is cookie-session-only (default-deny).
var apiKeyOperationScopes = map[corev1.OperationName]identitymodel.APIKeyScope{
	corev1.GetMeOperation: "",

	// contests:read
	corev1.ListContestsOperation:              identitymodel.APIKeyScopeContestsRead,
	corev1.GetContestOperation:                identitymodel.APIKeyScopeContestsRead,
	corev1.GetContestScoreboardOperation:      identitymodel.APIKeyScopeContestsRead,
	corev1.ListContestMembersOperation:        identitymodel.APIKeyScopeContestsRead,
	corev1.ListContestTeamsOperation:          identitymodel.APIKeyScopeContestsRead,
	corev1.ListContestAnnouncementsOperation:  identitymodel.APIKeyScopeContestsRead,
	corev1.ListContestClarificationsOperation: identitymodel.APIKeyScopeContestsRead,

	// contests:write
	corev1.CreateContestOperation:              identitymodel.APIKeyScopeContestsWrite,
	corev1.UpdateContestOperation:              identitymodel.APIKeyScopeContestsWrite,
	corev1.CreateContestProblemOperation:       identitymodel.APIKeyScopeContestsWrite,
	corev1.ReorderContestProblemsOperation:     identitymodel.APIKeyScopeContestsWrite,
	corev1.UpdateContestProblemOperation:       identitymodel.APIKeyScopeContestsWrite,
	corev1.DeleteContestProblemOperation:       identitymodel.APIKeyScopeContestsWrite,
	corev1.CreateContestAnnouncementOperation:  identitymodel.APIKeyScopeContestsWrite,
	corev1.DeleteContestAnnouncementOperation:  identitymodel.APIKeyScopeContestsWrite,
	corev1.AnswerContestClarificationOperation: identitymodel.APIKeyScopeContestsWrite,
	corev1.ListContestInvitationsOperation:     identitymodel.APIKeyScopeContestsWrite,
	corev1.InviteContestParticipantOperation:   identitymodel.APIKeyScopeContestsWrite,
	corev1.GetContestJoinLinkOperation:         identitymodel.APIKeyScopeContestsWrite,
	corev1.ResetContestJoinLinkOperation:       identitymodel.APIKeyScopeContestsWrite,
	corev1.DisableContestJoinLinkOperation:     identitymodel.APIKeyScopeContestsWrite,
	corev1.CreateContestTeamOperation:          identitymodel.APIKeyScopeContestsWrite,
	corev1.UpdateContestTeamOperation:          identitymodel.APIKeyScopeContestsWrite,
	corev1.DeleteContestTeamOperation:          identitymodel.APIKeyScopeContestsWrite,
	corev1.ListContestJoinRequestsOperation:    identitymodel.APIKeyScopeContestsWrite,
	corev1.ResolveContestJoinRequestOperation:  identitymodel.APIKeyScopeContestsWrite,

	// submissions:write
	corev1.CreateSubmissionOperation:        identitymodel.APIKeyScopeSubmissionsWrite,
	corev1.CreateOutputsSubmissionOperation: identitymodel.APIKeyScopeSubmissionsWrite,

	// submissions:read
	corev1.ListContestSubmissionsOperation:    identitymodel.APIKeyScopeSubmissionsRead,
	corev1.GetSubmissionOperation:             identitymodel.APIKeyScopeSubmissionsRead,
	corev1.DownloadSubmissionOutputsOperation: identitymodel.APIKeyScopeSubmissionsRead,

	// contests:moderate
	corev1.BlockProblemForUserOperation:          identitymodel.APIKeyScopeContestsModerate,
	corev1.UnblockProblemForUserOperation:        identitymodel.APIKeyScopeContestsModerate,
	corev1.GetProblemBlockStatusForUserOperation: identitymodel.APIKeyScopeContestsModerate,
	corev1.UpdateSubmissionOperation:             identitymodel.APIKeyScopeContestsModerate,
	corev1.RejudgeContestOperation:               identitymodel.APIKeyScopeContestsModerate,
	corev1.DeleteContestMemberOperation:          identitymodel.APIKeyScopeContestsModerate,
	corev1.UpdateContestMemberOperation:          identitymodel.APIKeyScopeContestsModerate,

	// problems:read
	corev1.ListProblemTagsOperation:             identitymodel.APIKeyScopeProblemsRead,
	corev1.ListProblemsOperation:                identitymodel.APIKeyScopeProblemsRead,
	corev1.GetProblemOperation:                  identitymodel.APIKeyScopeProblemsRead,
	corev1.ListProblemPackagesOperation:         identitymodel.APIKeyScopeProblemsRead,
	corev1.DownloadProblemPackageOperation:      identitymodel.APIKeyScopeProblemsRead,
	corev1.GetProblemAssetOperation:             identitymodel.APIKeyScopeProblemsRead,
	corev1.DownloadProblemStatementPdfOperation: identitymodel.APIKeyScopeProblemsRead,
	corev1.DownloadProblemFilesOperation:        identitymodel.APIKeyScopeProblemsRead,
	corev1.ListProblemMembersOperation:          identitymodel.APIKeyScopeProblemsRead,
	corev1.ListProblemTemplatesOperation:        identitymodel.APIKeyScopeProblemsRead,
	corev1.GetLanguagesOperation:                identitymodel.APIKeyScopeProblemsRead,
	corev1.GetStatementLanguagesOperation:       identitymodel.APIKeyScopeProblemsRead,
	corev1.GetSystemLibraryOperation:            identitymodel.APIKeyScopeProblemsRead,

	// problems:write
	corev1.CreateProblemOperation:                   identitymodel.APIKeyScopeProblemsWrite,
	corev1.UpdateProblemOperation:                   identitymodel.APIKeyScopeProblemsWrite,
	corev1.ForkProblemOperation:                     identitymodel.APIKeyScopeProblemsWrite,
	corev1.GetProblemDraftOperation:                 identitymodel.APIKeyScopeProblemsWrite,
	corev1.SaveProblemDraftOperation:                identitymodel.APIKeyScopeProblemsWrite,
	corev1.UploadProblemDraftOperation:              identitymodel.APIKeyScopeProblemsWrite,
	corev1.GetProblemDraftObjectOperation:           identitymodel.APIKeyScopeProblemsWrite,
	corev1.ExportProblemDraftOperation:              identitymodel.APIKeyScopeProblemsWrite,
	corev1.ImportProblemDraftOperation:              identitymodel.APIKeyScopeProblemsWrite,
	corev1.StartProblemImportOperation:              identitymodel.APIKeyScopeProblemsWrite,
	corev1.GetProblemImportOperation:                identitymodel.APIKeyScopeProblemsWrite,
	corev1.BuildProblemPackageOperation:             identitymodel.APIKeyScopeProblemsWrite,
	corev1.ListProblemBuildsOperation:               identitymodel.APIKeyScopeProblemsWrite,
	corev1.GetProblemBuildOperation:                 identitymodel.APIKeyScopeProblemsWrite,
	corev1.CancelProblemBuildOperation:              identitymodel.APIKeyScopeProblemsWrite,
	corev1.PreviewProblemDraftStatementOperation:    identitymodel.APIKeyScopeProblemsWrite,
	corev1.PreviewProblemDraftStatementPdfOperation: identitymodel.APIKeyScopeProblemsWrite,

	// organizations:read
	corev1.ListOrganizationsOperation:             identitymodel.APIKeyScopeOrganizationsRead,
	corev1.GetOrganizationOperation:               identitymodel.APIKeyScopeOrganizationsRead,
	corev1.ListOrganizationMembersOperation:       identitymodel.APIKeyScopeOrganizationsRead,
	corev1.ListOrganizationProblemSharesOperation: identitymodel.APIKeyScopeOrganizationsRead,
	corev1.ListContestFoldersOperation:            identitymodel.APIKeyScopeOrganizationsRead,
	corev1.ListTeamsOperation:                     identitymodel.APIKeyScopeOrganizationsRead,
	corev1.GetTeamOperation:                       identitymodel.APIKeyScopeOrganizationsRead,
	corev1.ListTeamMembersOperation:               identitymodel.APIKeyScopeOrganizationsRead,
}

func RequiredAPIKeyScope(op corev1.OperationName) (identitymodel.APIKeyScope, bool) {
	scope, ok := apiKeyOperationScopes[op]
	return scope, ok
}
