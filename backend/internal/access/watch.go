package access

import (
	"time"
	"uuid"

	m "github.com/brawler2011/gate/backend/internal/access/model"
)

// WatchKey groups subscriptions that depend on the same credentials and grants.
type WatchKey struct {
	Session, User, Contest uuid.UUID
}

// WatchVersion is a change detector only. Delivery always authorizes against live facts.
type WatchVersion struct {
	UserRole                  m.UserRole
	Role                      m.ContestRole
	Updated, RunStart, RunEnd time.Time
}

type WatchStatus struct {
	Version WatchVersion
	Expires time.Time
}
