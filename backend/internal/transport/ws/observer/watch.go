package observer

import (
	"context"
	"log/slog"
	"slices"
	"sync"
	"time"
	"uuid"

	"github.com/brawler2011/gate/backend/internal/access"
	"github.com/brawler2011/gate/backend/internal/transport/middleware"
)

type WatchReader interface {
	ObserverAccess(context.Context, []access.WatchKey) (map[access.WatchKey]access.WatchStatus, error)
}

type watch struct {
	key        access.WatchKey
	version    access.WatchVersion
	sub        *subscription
	expiration *time.Timer
}

type watchRegistry struct {
	mu      sync.Mutex
	targets map[string]map[*watch]struct{}
	pending map[*watch]struct{}
	wake    chan struct{}
}

func newRegistry() *watchRegistry {
	return &watchRegistry{targets: make(map[string]map[*watch]struct{}), pending: make(map[*watch]struct{}), wake: make(chan struct{}, 1)}
}

func (r *watchRegistry) add(ctx context.Context, sub *subscription, viewer uuid.UUID, contest *uuid.UUID, version access.WatchVersion) func() {
	w := &watch{sub: sub, key: access.WatchKey{User: viewer}, version: version}
	targets := []string{"all"}
	if session, err := middleware.GetSession(ctx); err == nil {
		w.key.Session = session.ID
		targets = append(targets, "user:"+viewer.String())
	}
	if contest != nil {
		w.key.Contest = *contest
		targets = append(targets, "contest:"+contest.String())
	}
	r.mu.Lock()
	for _, target := range targets {
		if r.targets[target] == nil {
			r.targets[target] = make(map[*watch]struct{})
		}
		r.targets[target][w] = struct{}{}
	}
	// Cover a commit between admission and registration, and arm session expiry.
	r.schedule(w)
	r.mu.Unlock()
	return func() {
		r.mu.Lock()
		defer r.mu.Unlock()
		for _, target := range targets {
			delete(r.targets[target], w)
			if len(r.targets[target]) == 0 {
				delete(r.targets, target)
			}
		}
		delete(r.pending, w)
		if w.expiration != nil {
			w.expiration.Stop()
		}
	}
}

func (r *watchRegistry) schedule(w *watch) {
	r.pending[w] = struct{}{}
	select {
	case r.wake <- struct{}{}:
	default:
	}
}

func (s *Observer) Invalidate(target string) {
	r := s.watches
	r.mu.Lock()
	defer r.mu.Unlock()
	for w := range r.targets[target] {
		r.schedule(w)
	}
}

func (s *Observer) RunAccessChecks(ctx context.Context, reader WatchReader) error {
	ticker := time.NewTicker(30 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-ticker.C:
			s.Invalidate("all")
		case <-s.watches.wake:
			s.watches.check(ctx, reader)
		}
	}
}

func (r *watchRegistry) check(ctx context.Context, reader WatchReader) {
	r.mu.Lock()
	pending := r.pending
	r.pending = make(map[*watch]struct{})
	r.mu.Unlock()
	groups := make(map[access.WatchKey][]*watch)
	keys := make([]access.WatchKey, 0, len(pending))
	for w := range pending {
		if groups[w.key] == nil {
			keys = append(keys, w.key)
		}
		groups[w.key] = append(groups[w.key], w)
	}
	for batch := range slices.Chunk(keys, 512) {
		states, err := reader.ObserverAccess(ctx, batch)
		if err != nil {
			slog.WarnContext(ctx, "check observer grants", "error", err)
			continue
		}
		r.mu.Lock()
		for _, key := range batch {
			state, ok := states[key]
			for _, w := range groups[key] {
				if _, live := r.targets["all"][w]; !live {
					continue
				}
				if w.expiration != nil {
					w.expiration.Stop()
				}
				remaining := time.Until(state.Expires)
				if !ok || state.Version != w.version || !state.Expires.IsZero() && remaining <= 0 {
					w.sub.recheck()
					w.version = state.Version
				}
				if remaining > 0 {
					w.expiration = time.AfterFunc(remaining, func() {
						r.mu.Lock()
						defer r.mu.Unlock()
						if _, live := r.targets["all"][w]; live {
							r.schedule(w)
						}
					})
				}
			}
		}
		r.mu.Unlock()
	}
}
