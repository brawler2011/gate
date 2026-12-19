package observer

import (
	"context"
	"time"
	"uuid"

	accessmodel "github.com/brawler2011/gate/backend/internal/access/model"
	contestsmodel "github.com/brawler2011/gate/backend/internal/contests/model"
)

type SessionValidator interface {
	ValidateSession(ctx context.Context, sessionID uuid.UUID) (accessmodel.User, time.Time, error)
}

type APIKeyValidator interface {
	ValidateAPIKey(ctx context.Context, keyID uuid.UUID) (accessmodel.User, time.Time, error)
}

type ContestReader interface {
	GetContest(ctx context.Context, id uuid.UUID) (contestsmodel.Contest, error)
}
