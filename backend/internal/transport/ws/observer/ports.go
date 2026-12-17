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

type ContestReader interface {
	GetContest(ctx context.Context, id uuid.UUID) (contestsmodel.Contest, error)
}

type Scoreboard interface {
	ProjectScoreboard(ctx context.Context, contestID uuid.UUID, unfrozen bool) (*contestsmodel.ScoreboardResponse, error)
	GetContestScoreboardUser(ctx context.Context, contestID, userID uuid.UUID, unfrozen bool) (*contestsmodel.ScoreboardResponse, error)
}
