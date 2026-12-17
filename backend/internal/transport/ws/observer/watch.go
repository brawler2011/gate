package observer

import (
	"context"
	"maps"
	"slices"
	"sync"
	"time"
	"uuid"

	"github.com/brawler2011/gate/backend/internal/access"
	"github.com/brawler2011/gate/backend/internal/transport/middleware"
	"github.com/brawler2011/gate/backend/pkg"
)

type WatchReader interface {
	ObserverAccess(context.Context, []access.WatchKey) (map[access.WatchKey]access.WatchStatus, error)
}

type checkResult struct {
	state access.WatchStatus
	err   error
}

type watchRegistry struct {
	mu      sync.Mutex
	targets map[string]map[*subscription]struct{}
	pending map[access.WatchKey][]chan checkResult
	wake    chan struct{}
	stopped chan struct{}
}

func newRegistry() *watchRegistry {
	return &watchRegistry{targets: make(map[string]map[*subscription]struct{}), wake: make(chan struct{}, 1), stopped: make(chan struct{})}
}

func (r *watchRegistry) add(ctx context.Context, sub *subscription, viewer uuid.UUID, contest *uuid.UUID, verify func(access.WatchVersion) error) func() {
	key := access.WatchKey{User: viewer}
	targets := []string{"all"}
	if session, err := middleware.GetSession(ctx); err == nil {
		key.Session = session.ID
		targets = append(targets, "user:"+viewer.String())
	}
	if contest != nil {
		key.Contest = *contest
		targets = append(targets, "contest:"+contest.String())
	}
	// Only the sender verifies a subscription, with one outstanding request at a time.
	reply := make(chan checkResult, 1)
	sub.verify = func() error {
		state, err := r.check(key, reply, sub.done)
		if err != nil {
			return err
		}
		sub.nextCheck = time.Time{}
		if verify != nil {
			if err := verify(state.Version); err != nil {
				return err
			}
		}
		if !state.Expires.IsZero() && (sub.nextCheck.IsZero() || state.Expires.Before(sub.nextCheck)) {
			sub.nextCheck = state.Expires
		}
		return nil
	}
	r.mu.Lock()
	for _, target := range targets {
		if r.targets[target] == nil {
			r.targets[target] = make(map[*subscription]struct{})
		}
		r.targets[target][sub] = struct{}{}
	}
	r.mu.Unlock()
	sub.recheck()
	return func() {
		r.mu.Lock()
		defer r.mu.Unlock()
		for _, target := range targets {
			delete(r.targets[target], sub)
			if len(r.targets[target]) == 0 {
				delete(r.targets, target)
			}
		}
	}
}

func (s *Observer) Invalidate(target string) {
	r := s.watches
	r.mu.Lock()
	defer r.mu.Unlock()
	for sub := range r.targets[target] {
		sub.recheck()
	}
}

func (r *watchRegistry) check(key access.WatchKey, reply chan checkResult, done <-chan struct{}) (access.WatchStatus, error) {
	r.mu.Lock()
	if r.pending == nil {
		r.pending = make(map[access.WatchKey][]chan checkResult)
		time.AfterFunc(time.Millisecond, func() { r.wake <- struct{}{} })
	}
	r.pending[key] = append(r.pending[key], reply)
	r.mu.Unlock()
	select {
	case <-r.stopped:
		return access.WatchStatus{}, context.Canceled
	case <-done:
		return access.WatchStatus{}, context.Canceled
	case result := <-reply:
		if result.err == nil && !result.state.Expires.IsZero() && !time.Now().Before(result.state.Expires) {
			return access.WatchStatus{}, pkg.ErrUnauthenticated
		}
		return result.state, result.err
	}
}

func (s *Observer) RunAccessChecks(ctx context.Context, reader WatchReader) error {
	r := s.watches
	defer close(r.stopped)
	ticker := time.NewTicker(30 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-ticker.C:
			s.Invalidate("all")
		case <-r.wake:
			r.flush(ctx, reader)
		}
	}
}

func (r *watchRegistry) flush(ctx context.Context, reader WatchReader) {
	// Detach before reading. A later delivery must never reuse an in-flight snapshot.
	r.mu.Lock()
	pending := r.pending
	r.pending = nil
	r.mu.Unlock()
	for batch := range slices.Chunk(slices.Collect(maps.Keys(pending)), 512) {
		states, err := reader.ObserverAccess(ctx, batch)
		for _, key := range batch {
			state, ok := states[key]
			result := checkResult{state, err}
			if err == nil && !ok {
				result.err = pkg.ErrUnauthenticated
			}
			for _, reply := range pending[key] {
				reply <- result
			}
		}
	}
}
