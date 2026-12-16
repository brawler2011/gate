package contestsmodel

import (
	"time"
	"uuid"

	accessmodel "github.com/brawler2011/gate/backend/internal/access/model"
)

type ContestTeam struct {
	ContestID uuid.UUID
	TeamID    uuid.UUID
	Role      accessmodel.ContestRole
	TeamName  string
	TeamSlug  string
	CreatedAt time.Time
}
