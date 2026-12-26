package organizationsmodel

import (
	"time"
	"uuid"

	accessmodel "github.com/brawler2011/gate/backend/internal/access/model"
)

type BatchCreateOrganizationUsersInput struct {
	Kind         accessmodel.UserKind
	TeamID       *uuid.UUID
	TeamName     *string
	OrgLogin     string
	Prefix       string
	Count        int32
	DisplayNames []string
	TTLDays      *int32
}

type BatchCreatedUserItem struct {
	ID          uuid.UUID
	DisplayName *string
	Username    string
	Password    string
	ExpiresAt   *time.Time
}

type BatchCreateOrganizationUsersResult struct {
	Team  Team
	Users []BatchCreatedUserItem
}
