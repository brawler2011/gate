package identitymodel

import (
	"time"
	"uuid"
)

const SessionHardLifetime = 7 * 24 * time.Hour

type Session struct {
	ID        uuid.UUID
	UserID    uuid.UUID
	ExpiresAt time.Time
	CreatedAt time.Time
}

func (s Session) IsExpired() bool {
	return time.Now().After(s.ExpiresAt)
}
