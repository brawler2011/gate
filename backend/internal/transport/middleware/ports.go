package middleware

import (
	"context"
	"uuid"

	accessmodel "github.com/brawler2011/gate/backend/internal/access/model"
	identitymodel "github.com/brawler2011/gate/backend/internal/identity/model"
)

type AuthUC interface {
	Authenticate(ctx context.Context, sessionID uuid.UUID) (accessmodel.User, error)
}

type APIKeyAuthUC interface {
	AuthenticateAPIKey(ctx context.Context, rawToken string) (identitymodel.APIKey, accessmodel.User, error)
}
