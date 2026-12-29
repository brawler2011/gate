package identitymodel

import (
	"fmt"
	"slices"
	"strings"
	"time"
	"uuid"

	accessmodel "github.com/brawler2011/gate/backend/internal/access/model"
	"github.com/brawler2011/gate/backend/pkg"
)

type APIKeyScope string

const (
	APIKeyScopeContestsRead      APIKeyScope = "contests:read"
	APIKeyScopeContestsWrite     APIKeyScope = "contests:write"
	APIKeyScopeContestsModerate  APIKeyScope = "contests:moderate"
	APIKeyScopeSubmissionsRead   APIKeyScope = "submissions:read"
	APIKeyScopeSubmissionsImport APIKeyScope = "submissions:import"
	APIKeyScopeProblemsRead      APIKeyScope = "problems:read"
	APIKeyScopeProblemsWrite     APIKeyScope = "problems:write"
	APIKeyScopeOrganizationsRead APIKeyScope = "organizations:read"
)

const (
	MaxActiveAPIKeys = 20
	APIKeyPrefix     = "gate_"
)

func ValidAPIKeyScope(scope APIKeyScope) bool {
	switch scope {
	case APIKeyScopeContestsRead,
		APIKeyScopeContestsWrite,
		APIKeyScopeContestsModerate,
		APIKeyScopeSubmissionsRead,
		APIKeyScopeSubmissionsImport,
		APIKeyScopeProblemsRead,
		APIKeyScopeProblemsWrite,
		APIKeyScopeOrganizationsRead:
		return true
	default:
		return false
	}
}

type APIKey struct {
	ID                uuid.UUID
	UserID            *uuid.UUID
	OrganizationID    *uuid.UUID
	CreatedByUserID   *uuid.UUID
	CreatedByUsername *string
	Name              string
	Prefix            string
	Scopes            []APIKeyScope
	ExpiresAt         time.Time
	LastUsedAt        *time.Time
	RevokedAt         *time.Time
	CreatedAt         time.Time
}

func (k APIKey) HasScope(scope APIKeyScope) bool {
	return slices.Contains(k.Scopes, scope)
}

func (k APIKey) OrganizationActor() accessmodel.User {
	return accessmodel.User{OrganizationKey: accessmodel.NewOrganizationKey(k.ID, *k.OrganizationID, accessmodel.OrganizationKeyScopes{
		ProblemsRead: k.HasScope(APIKeyScopeProblemsRead), ProblemsWrite: k.HasScope(APIKeyScopeProblemsWrite),
		ContestsRead: k.HasScope(APIKeyScopeContestsRead), ContestsWrite: k.HasScope(APIKeyScopeContestsWrite),
		Moderate: k.HasScope(APIKeyScopeContestsModerate), SubmissionsRead: k.HasScope(APIKeyScopeSubmissionsRead),
		SubmissionsImport: k.HasScope(APIKeyScopeSubmissionsImport), OrganizationsRead: k.HasScope(APIKeyScopeOrganizationsRead),
	})}
}

func (k APIKey) IsActive(now time.Time) bool {
	return k.RevokedAt == nil && k.ExpiresAt.After(now)
}

type CreateAPIKeyInput struct {
	Name    string
	Scopes  []APIKeyScope
	TTLDays int
}

func (in *CreateAPIKeyInput) NormalizeAndValidate() error {
	in.Name = strings.TrimSpace(in.Name)
	if len(in.Name) == 0 || len(in.Name) > 100 {
		return pkg.Wrap(pkg.ErrInvalid, nil, "API key name must be between 1 and 100 characters")
	}
	if in.TTLDays != 30 && in.TTLDays != 90 {
		return pkg.Wrap(pkg.ErrInvalid, nil, "API key TTL must be 30 or 90 days")
	}
	if len(in.Scopes) == 0 {
		return pkg.Wrap(pkg.ErrInvalid, nil, "at least one scope is required")
	}
	seen := make(map[APIKeyScope]struct{}, len(in.Scopes))
	normalized := make([]APIKeyScope, 0, len(in.Scopes))
	for _, s := range in.Scopes {
		if !ValidAPIKeyScope(s) {
			return pkg.Wrap(pkg.ErrInvalid, nil, fmt.Sprintf("invalid API key scope: %s", s))
		}
		if _, dup := seen[s]; dup {
			continue
		}
		seen[s] = struct{}{}
		normalized = append(normalized, s)
	}
	in.Scopes = normalized
	return nil
}

type CreateAPIKeyParams struct {
	ID              uuid.UUID
	UserID          *uuid.UUID
	OrganizationID  *uuid.UUID
	CreatedByUserID *uuid.UUID
	Name            string
	Prefix          string
	KeyHash         string
	Scopes          []APIKeyScope
	ExpiresAt       time.Time
}
