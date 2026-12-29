package accessmodel

import "uuid"

type ListKind uint8

const (
	ListOrganizations ListKind = iota
	ListTeams
	ListProblems
	ListContests
)

// OrganizationKeyScopes lists the capabilities granted to an organization API key at construction time.
type OrganizationKeyScopes struct {
	ProblemsRead, ProblemsWrite, ContestsRead, ContestsWrite bool
	Moderate, SubmissionsRead, SubmissionsImport             bool
	OrganizationsRead                                        bool
}

// OrganizationKey is an authenticated caller without a user ID, role or membership.
// Scope flags stay unexported so permission decisions stay in access policies.
type OrganizationKey struct {
	ID, OrganizationID uuid.UUID
	scopes             OrganizationKeyScopes
}

func NewOrganizationKey(id, organizationID uuid.UUID, scopes OrganizationKeyScopes) *OrganizationKey {
	return &OrganizationKey{ID: id, OrganizationID: organizationID, scopes: scopes}
}

func (k *OrganizationKey) Equal(other *OrganizationKey) bool {
	if k == nil || other == nil {
		return k == other
	}
	return *k == *other
}

func (k *OrganizationKey) AllowsOrganization(orgID uuid.UUID, action OrganizationAction) bool {
	if k == nil || k.OrganizationID != orgID || !k.scopes.OrganizationsRead {
		return false
	}
	switch action {
	case OrganizationView, OrganizationListMembers, OrganizationListShares, OrganizationListAllFolders:
		return true
	}
	return false
}

func (k *OrganizationKey) AllowsTeam(orgID uuid.UUID, action TeamAction) bool {
	return k != nil && k.OrganizationID == orgID && action == TeamView && (k.scopes.OrganizationsRead || k.scopes.ContestsRead)
}

func (k *OrganizationKey) AllowsProblem(orgID uuid.UUID, action ProblemAction) bool {
	if k == nil || k.OrganizationID != orgID {
		return false
	}
	switch action {
	case ProblemView, ProblemRead:
		return k.scopes.ProblemsRead || k.scopes.ProblemsWrite
	case ProblemListMembers:
		return k.scopes.ProblemsRead
	case ProblemEdit:
		return k.scopes.ProblemsWrite
	case ProblemUse:
		return k.scopes.ContestsWrite
	}
	return false
}

func (k *OrganizationKey) AllowsContest(orgID uuid.UUID, action ContestAction) bool {
	if k == nil || k.OrganizationID != orgID {
		return false
	}
	s := k.scopes
	if !s.ContestsRead && !s.ContestsWrite && !s.Moderate && !s.SubmissionsRead {
		return false
	}
	switch action {
	case ContestView:
		return true
	case ContestViewProblems, ContestViewStatements, ContestViewTutorials, ContestDownloadPdfs,
		ContestViewScoreboard, ContestViewUnfrozenScoreboard, ContestListClarifications:
		return s.ContestsRead
	case ContestManage:
		return s.ContestsWrite
	case ContestModerate:
		return s.Moderate
	case ContestListSubmissions:
		return s.SubmissionsRead
	case ContestImportSubmissions:
		return s.SubmissionsImport
	}
	return false
}

func (k *OrganizationKey) AllowsList(kind ListKind) bool {
	if k == nil {
		return false
	}
	switch kind {
	case ListOrganizations, ListTeams:
		return k.scopes.OrganizationsRead
	case ListProblems:
		return k.scopes.ProblemsRead
	case ListContests:
		return k.scopes.ContestsRead
	}
	return false
}
