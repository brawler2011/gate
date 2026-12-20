package observer

import (
	"context"
	"strings"
	"sync"
	"time"
	"uuid"

	"github.com/brawler2011/gate/backend/internal/transport/middleware"
	"github.com/brawler2011/gate/backend/pkg"
)

type grant struct {
	revoked chan error
	expires time.Time
}

type watchRegistry struct {
	sync.Mutex
	ready   bool
	targets map[string]map[*grant]struct{}
}

func newRegistry() *watchRegistry {
	return &watchRegistry{targets: make(map[string]map[*grant]struct{})}
}

// Register before loading permissions so a concurrent revocation also covers the handshake.
func (s *Observer) watch(ctx context.Context, contest *uuid.UUID) (*grant, func()) {
	g := &grant{revoked: make(chan error, 1)}
	targets := []string{"all"}
	if session, err := middleware.GetSession(ctx); err == nil {
		targets = append(targets, "user:"+session.UserID.String(), "session:"+session.ID.String())
	} else if key, ok := middleware.GetAPIKey(ctx); ok {
		targets = append(targets, "api_key:"+key.ID.String())
		if key.UserID != nil {
			targets = append(targets, "user:"+key.UserID.String())
		}
	}
	if contest != nil {
		targets = append(targets, "contest:"+contest.String())
	}
	r := s.watches
	r.Lock()
	defer r.Unlock()
	if !r.ready {
		return nil, func() {}
	}
	for _, target := range targets {
		if r.targets[target] == nil {
			r.targets[target] = make(map[*grant]struct{})
		}
		r.targets[target][g] = struct{}{}
	}
	return g, func() {
		r.Lock()
		defer r.Unlock()
		for _, target := range targets {
			delete(r.targets[target], g)
			if len(r.targets[target]) == 0 {
				delete(r.targets, target)
			}
		}
	}
}

func (s *Observer) AccessReady(ready bool) {
	r := s.watches
	r.Lock()
	defer r.Unlock()
	r.ready = ready
	if !ready {
		r.invalidate("all")
	}
}

func (s *Observer) Invalidate(target string) {
	if raw, ok := strings.CutPrefix(target, "phase:"); ok {
		target = "contest:" + raw
	}
	if raw, ok := strings.CutPrefix(target, "scoreboard:"); ok {
		if id, err := uuid.Parse(raw); err == nil {
			s.hub.notifyScoreboard(id)
		}
		return
	}
	r := s.watches
	r.Lock()
	defer r.Unlock()
	r.invalidate(target)
}

func (r *watchRegistry) invalidate(target string) {
	err := pkg.ErrConflict
	if strings.HasPrefix(target, "session:") || strings.HasPrefix(target, "api_key:") {
		err = pkg.ErrUnauthenticated
	}
	for g := range r.targets[target] {
		select {
		case g.revoked <- err:
		default:
		}
	}
}
