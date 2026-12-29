package middleware

import (
	corev1 "github.com/brawler2011/gate/backend/contracts/core/v1"
	identitymodel "github.com/brawler2011/gate/backend/internal/identity/model"
)

type operationPolicy struct {
	allowAPIKey  bool
	apiKeyScope  identitymodel.APIKeyScope
	adminOnly    bool
	personalOnly bool
	orgKeyOnly   bool
}

func apiKey(scope identitymodel.APIKeyScope) operationPolicy {
	return operationPolicy{allowAPIKey: true, apiKeyScope: scope}
}

func personalAPIKey(scope identitymodel.APIKeyScope) operationPolicy {
	return operationPolicy{allowAPIKey: true, apiKeyScope: scope, personalOnly: true}
}

func orgAPIKey(scope identitymodel.APIKeyScope) operationPolicy {
	return operationPolicy{allowAPIKey: true, apiKeyScope: scope, orgKeyOnly: true}
}

func adminOnly() operationPolicy {
	return operationPolicy{adminOnly: true}
}

// operationPolicies is the single source of truth for endpoint-level auth rules.
// Operations absent from this map (or with allowAPIKey=false) are cookie-session-only.
var operationPolicies = map[corev1.OperationName]operationPolicy{
	// admin-only (cookie session only)
	corev1.CreatePostOperation:              adminOnly(),
	corev1.PatchPostByIdOperation:           adminOnly(),
	corev1.DeletePostByIdOperation:          adminOnly(),
	corev1.ListSubmissionsOperation:         adminOnly(),
	corev1.AdminChangeEmailOperation:        adminOnly(),
	corev1.AdminSetPasswordOperation:        adminOnly(),
	corev1.AdminSendPasswordResetOperation:  adminOnly(),
	corev1.AdminResendVerificationOperation: adminOnly(),
	corev1.GetAdminStatusOperation:          adminOnly(),

	// personal API key (any scope)
	corev1.GetMeOperation: personalAPIKey(""),

	// contests:read
	corev1.ListContestsOperation:              apiKey(identitymodel.APIKeyScopeContestsRead),
	corev1.GetContestOperation:                apiKey(identitymodel.APIKeyScopeContestsRead),
	corev1.GetContestScoreboardOperation:      apiKey(identitymodel.APIKeyScopeContestsRead),
	corev1.ListContestMembersOperation:        apiKey(identitymodel.APIKeyScopeContestsRead),
	corev1.ListContestTeamsOperation:          apiKey(identitymodel.APIKeyScopeContestsRead),
	corev1.ListContestAnnouncementsOperation:  apiKey(identitymodel.APIKeyScopeContestsRead),
	corev1.ListContestClarificationsOperation: apiKey(identitymodel.APIKeyScopeContestsRead),

	// contests:write
	corev1.CreateContestOperation:              personalAPIKey(identitymodel.APIKeyScopeContestsWrite),
	corev1.UpdateContestOperation:              apiKey(identitymodel.APIKeyScopeContestsWrite),
	corev1.CreateContestProblemOperation:       apiKey(identitymodel.APIKeyScopeContestsWrite),
	corev1.ReorderContestProblemsOperation:     apiKey(identitymodel.APIKeyScopeContestsWrite),
	corev1.UpdateContestProblemOperation:       apiKey(identitymodel.APIKeyScopeContestsWrite),
	corev1.DeleteContestProblemOperation:       apiKey(identitymodel.APIKeyScopeContestsWrite),
	corev1.CreateContestAnnouncementOperation:  apiKey(identitymodel.APIKeyScopeContestsWrite),
	corev1.DeleteContestAnnouncementOperation:  apiKey(identitymodel.APIKeyScopeContestsWrite),
	corev1.AnswerContestClarificationOperation: apiKey(identitymodel.APIKeyScopeContestsWrite),
	corev1.ListContestInvitationsOperation:     apiKey(identitymodel.APIKeyScopeContestsWrite),
	corev1.InviteContestParticipantOperation:   apiKey(identitymodel.APIKeyScopeContestsWrite),
	corev1.GetContestJoinLinkOperation:         apiKey(identitymodel.APIKeyScopeContestsWrite),
	corev1.ResetContestJoinLinkOperation:       apiKey(identitymodel.APIKeyScopeContestsWrite),
	corev1.DisableContestJoinLinkOperation:     apiKey(identitymodel.APIKeyScopeContestsWrite),
	corev1.CreateContestTeamOperation:          apiKey(identitymodel.APIKeyScopeContestsWrite),
	corev1.UpdateContestTeamOperation:          apiKey(identitymodel.APIKeyScopeContestsWrite),
	corev1.DeleteContestTeamOperation:          apiKey(identitymodel.APIKeyScopeContestsWrite),
	corev1.ListContestJoinRequestsOperation:    apiKey(identitymodel.APIKeyScopeContestsWrite),
	corev1.ResolveContestJoinRequestOperation:  apiKey(identitymodel.APIKeyScopeContestsWrite),

	// submissions:read
	corev1.ListContestSubmissionsOperation:    apiKey(identitymodel.APIKeyScopeSubmissionsRead),
	corev1.GetSubmissionOperation:             apiKey(identitymodel.APIKeyScopeSubmissionsRead),
	corev1.DownloadSubmissionOutputsOperation: apiKey(identitymodel.APIKeyScopeSubmissionsRead),

	// submissions:import
	corev1.ImportContestSubmissionOperation: orgAPIKey(identitymodel.APIKeyScopeSubmissionsImport),

	// contests:moderate
	corev1.BlockProblemForUserOperation:           apiKey(identitymodel.APIKeyScopeContestsModerate),
	corev1.UnblockProblemForUserOperation:        apiKey(identitymodel.APIKeyScopeContestsModerate),
	corev1.GetProblemBlockStatusForUserOperation: apiKey(identitymodel.APIKeyScopeContestsModerate),
	corev1.UpdateSubmissionOperation:             apiKey(identitymodel.APIKeyScopeContestsModerate),
	corev1.RejudgeContestOperation:               apiKey(identitymodel.APIKeyScopeContestsModerate),
	corev1.DeleteContestMemberOperation:          apiKey(identitymodel.APIKeyScopeContestsModerate),
	corev1.UpdateContestMemberOperation:          apiKey(identitymodel.APIKeyScopeContestsModerate),

	// problems:read
	corev1.ListProblemTagsOperation:             apiKey(identitymodel.APIKeyScopeProblemsRead),
	corev1.ListProblemsOperation:                apiKey(identitymodel.APIKeyScopeProblemsRead),
	corev1.GetProblemOperation:                  apiKey(identitymodel.APIKeyScopeProblemsRead),
	corev1.ListProblemPackagesOperation:         apiKey(identitymodel.APIKeyScopeProblemsRead),
	corev1.DownloadProblemPackageOperation:      apiKey(identitymodel.APIKeyScopeProblemsRead),
	corev1.GetProblemAssetOperation:             apiKey(identitymodel.APIKeyScopeProblemsRead),
	corev1.DownloadProblemStatementPdfOperation: apiKey(identitymodel.APIKeyScopeProblemsRead),
	corev1.DownloadProblemFilesOperation:        apiKey(identitymodel.APIKeyScopeProblemsRead),
	corev1.ListProblemMembersOperation:          apiKey(identitymodel.APIKeyScopeProblemsRead),
	corev1.ListProblemTemplatesOperation:        apiKey(identitymodel.APIKeyScopeProblemsRead),
	corev1.GetLanguagesOperation:                apiKey(identitymodel.APIKeyScopeProblemsRead),
	corev1.GetStatementLanguagesOperation:       apiKey(identitymodel.APIKeyScopeProblemsRead),
	corev1.GetSystemLibraryOperation:            apiKey(identitymodel.APIKeyScopeProblemsRead),

	// problems:write
	corev1.CreateProblemOperation:                   personalAPIKey(identitymodel.APIKeyScopeProblemsWrite),
	corev1.UpdateProblemOperation:                   apiKey(identitymodel.APIKeyScopeProblemsWrite),
	corev1.ForkProblemOperation:                     personalAPIKey(identitymodel.APIKeyScopeProblemsWrite),
	corev1.GetProblemDraftOperation:                 apiKey(identitymodel.APIKeyScopeProblemsWrite),
	corev1.SaveProblemDraftOperation:                apiKey(identitymodel.APIKeyScopeProblemsWrite),
	corev1.UploadProblemDraftOperation:              apiKey(identitymodel.APIKeyScopeProblemsWrite),
	corev1.GetProblemDraftObjectOperation:           apiKey(identitymodel.APIKeyScopeProblemsWrite),
	corev1.ExportProblemDraftOperation:              apiKey(identitymodel.APIKeyScopeProblemsWrite),
	corev1.ImportProblemDraftOperation:              apiKey(identitymodel.APIKeyScopeProblemsWrite),
	corev1.StartProblemImportOperation:              personalAPIKey(identitymodel.APIKeyScopeProblemsWrite),
	corev1.GetProblemImportOperation:                personalAPIKey(identitymodel.APIKeyScopeProblemsWrite),
	corev1.BuildProblemPackageOperation:             apiKey(identitymodel.APIKeyScopeProblemsWrite),
	corev1.ListProblemBuildsOperation:               apiKey(identitymodel.APIKeyScopeProblemsWrite),
	corev1.GetProblemBuildOperation:                 apiKey(identitymodel.APIKeyScopeProblemsWrite),
	corev1.CancelProblemBuildOperation:              apiKey(identitymodel.APIKeyScopeProblemsWrite),
	corev1.PreviewProblemDraftStatementOperation:    apiKey(identitymodel.APIKeyScopeProblemsWrite),
	corev1.PreviewProblemDraftStatementPdfOperation: apiKey(identitymodel.APIKeyScopeProblemsWrite),

	// organizations:read
	corev1.ListOrganizationsOperation:             apiKey(identitymodel.APIKeyScopeOrganizationsRead),
	corev1.GetOrganizationOperation:               apiKey(identitymodel.APIKeyScopeOrganizationsRead),
	corev1.ListOrganizationMembersOperation:       apiKey(identitymodel.APIKeyScopeOrganizationsRead),
	corev1.ListOrganizationProblemSharesOperation: apiKey(identitymodel.APIKeyScopeOrganizationsRead),
	corev1.ListContestFoldersOperation:            apiKey(identitymodel.APIKeyScopeOrganizationsRead),
	corev1.ListTeamsOperation:                     apiKey(identitymodel.APIKeyScopeOrganizationsRead),
	corev1.GetTeamOperation:                       apiKey(identitymodel.APIKeyScopeOrganizationsRead),
	corev1.ListTeamMembersOperation:               apiKey(identitymodel.APIKeyScopeOrganizationsRead),
}

func RequiredAPIKeyScope(op corev1.OperationName) (identitymodel.APIKeyScope, bool) {
	p, ok := operationPolicies[op]
	return p.apiKeyScope, ok && p.allowAPIKey
}
