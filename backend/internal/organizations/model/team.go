package organizationsmodel

import (
	"regexp"
	"strings"
	"time"
	"uuid"

	accessmodel "github.com/brawler2011/gate/backend/internal/access/model"

	paging "github.com/brawler2011/gate/backend/internal/page"
)

type Team struct {
	ID             uuid.UUID
	OrganizationID uuid.UUID
	Name           string
	Slug           string
	Description    string
	Archived       bool
	CreatedAt      time.Time
	UpdatedAt      time.Time
}

type TeamMember struct {
	Kind                    accessmodel.UserKind
	ManagedByOrganizationID *uuid.UUID
	TeamID                  uuid.UUID
	UserID                  uuid.UUID
	Role                    accessmodel.TeamRole
	DisplayName             *string
	Username                string
	Email                   string
	CreatedAt               time.Time
}

type CreateTeamInput struct {
	OrganizationID uuid.UUID
	Name           string
	Slug           string
	Description    string
}

type UpdateTeamInput struct {
	Name        *string
	Description *string
	Archived    *bool
}

type AddTeamMemberInput struct {
	TeamID uuid.UUID
	UserID uuid.UUID
	Role   accessmodel.TeamRole
}

type TeamsFilter struct {
	OrganizationID *uuid.UUID
	Search         string
	Archived       *bool
	Page           int32
	PageSize       int32
}

type TeamsList struct {
	Teams      []Team
	Pagination paging.Pagination
}

func GenerateLogin(name string) string {
	login := strings.ToLower(name)
	login = regexp.MustCompile(`[^a-z0-9-]+`).ReplaceAllString(login, "-")
	login = strings.Trim(login, "-")
	login = regexp.MustCompile(`-+`).ReplaceAllString(login, "-")
	return login
}
