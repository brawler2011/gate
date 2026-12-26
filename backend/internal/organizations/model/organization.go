package organizationsmodel

import (
	"time"
	"uuid"

	accessmodel "github.com/brawler2011/gate/backend/internal/access/model"

	paging "github.com/brawler2011/gate/backend/internal/page"
)

type RequestStatus string

const (
	RequestStatusPending  RequestStatus = "pending"
	RequestStatusApproved RequestStatus = "approved"
	RequestStatusRejected RequestStatus = "rejected"
	RequestStatusCanceled RequestStatus = "canceled"
)

type Organization struct {
	ID          uuid.UUID
	Login       string
	Name        string
	Description string
	AvatarURL   *string
	JoinPolicy  accessmodel.JoinPolicy
	// IANA time zone name, see ValidTimeZone.
	TimeZone  string
	CreatedAt time.Time
	UpdatedAt time.Time
}

// ValidTimeZone rejects names time.LoadLocation reads specially, so the stored zone means the same everywhere.
func ValidTimeZone(name string) bool {
	if name == "" || name == "Local" {
		return false
	}
	_, err := time.LoadLocation(name)
	return err == nil
}

type OrganizationMember struct {
	Kind                    accessmodel.UserKind
	ManagedByOrganizationID *uuid.UUID
	OrganizationID          uuid.UUID
	UserID                  uuid.UUID
	Role                    accessmodel.OrganizationRole
	DisplayName             *string
	Username                string
	Email                   string
	CreatedAt               time.Time
}

type OrganizationJoinRequest struct {
	ID                uuid.UUID
	OrganizationID    uuid.UUID
	OrganizationName  string
	OrganizationLogin string
	UserID            uuid.UUID
	Username          string
	Email             string
	Message           *string
	Status            RequestStatus
	ReviewedBy        *uuid.UUID
	ReviewerUsername  *string
	CreatedAt         time.Time
	UpdatedAt         time.Time
}

type CreateOrganizationInput struct {
	Login       string
	Name        string
	Description string
	AvatarURL   *string
	JoinPolicy  accessmodel.JoinPolicy
}

type UpdateOrganizationInput struct {
	Login       *string
	Name        *string
	Description *string
	AvatarURL   *string
	JoinPolicy  *accessmodel.JoinPolicy
	TimeZone    *string
}

type OrganizationFilter struct {
	Search   string
	Page     int32
	PageSize int32
}

type OrganizationList struct {
	Organizations []Organization
	Pagination    paging.Pagination
}

type AddOrganizationMemberInput struct {
	OrganizationID uuid.UUID
	UserID         uuid.UUID
	Role           accessmodel.OrganizationRole
}

type CreateOrganizationJoinRequestInput struct {
	OrganizationID uuid.UUID
	UserID         uuid.UUID
	Message        *string
}

type ProblemShare struct {
	OrganizationID uuid.UUID
	Login          string
	Name           string
	CreatedAt      time.Time
}

type ContestFolderTeam struct {
	TeamID       uuid.UUID
	TeamName     string
	TeamSlug     string
	TeamArchived bool
	Role         accessmodel.ContestRole
}

type ContestFolder struct {
	ID             uuid.UUID
	OrganizationID uuid.UUID
	ParentID       *uuid.UUID
	Title          string
	Archived       bool
	Teams          []ContestFolderTeam
	CreatedAt      time.Time
	UpdatedAt      time.Time
}

type CreateContestFolderInput struct {
	Title      string
	ParentID   *uuid.UUID
	CreateTeam bool
}

type UpdateContestFolderInput struct {
	Title        *string
	Archived     *bool
	ArchiveTeams bool
}

type AccessTarget struct {
	OrganizationID, ID uuid.UUID
	Team, Contest      bool
}
type DirectAccess struct {
	ID                       uuid.UUID
	Title, Role              string
	ContestLogin, Visibility string
	StartTime, EndTime       *time.Time
}

const AccessPageSize = 50
