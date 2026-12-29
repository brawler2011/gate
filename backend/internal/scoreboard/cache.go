package scoreboard

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"strings"
	"sync"
	"time"
	"uuid"

	contestsmodel "github.com/brawler2011/gate/backend/internal/contests/model"
	"golang.org/x/sync/singleflight"
)

const (
	defaultMaxCacheEntries = 512
	defaultMaxCacheTTL     = 5 * time.Minute
	defaultDataCoalesce    = time.Second
	singleflightBuildTTL   = 15 * time.Second
)

// Snapshot is an immutable computed scoreboard with its ETag and phase-bounded expiry.
type Snapshot struct {
	Response   *contestsmodel.ScoreboardResponse
	ETag       string
	ValidUntil time.Time
	builtAt    time.Time
}

type cacheKey struct {
	contestID uuid.UUID
	unfrozen  bool
	virtual   bool
}

func (k cacheKey) String() string {
	return fmt.Sprintf("%s:%t:%t", k.contestID, k.unfrozen, k.virtual)
}

type snapshotCache struct {
	mu        sync.RWMutex
	ready     bool
	globalGen uint64
	gens      map[uuid.UUID]uint64
	entries   map[cacheKey]*Snapshot
	maxSize   int
	flights   singleflight.Group
}

func newSnapshotCache(maxSize int) *snapshotCache {
	if maxSize <= 0 {
		maxSize = defaultMaxCacheEntries
	}
	return &snapshotCache{
		gens:    make(map[uuid.UUID]uint64),
		entries: make(map[cacheKey]*Snapshot),
		maxSize: maxSize,
	}
}

func (c *snapshotCache) setReady(ready bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.ready = ready
	if !ready {
		c.clearLocked()
	}
}

func (c *snapshotCache) clearLocked() {
	c.globalGen++
	clear(c.entries)
	clear(c.gens)
}

func (c *snapshotCache) invalidateAll() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.clearLocked()
}

func (c *snapshotCache) invalidateContest(contestID uuid.UUID) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.gens[contestID]++
	for _, unfrozen := range []bool{false, true} {
		for _, virtual := range []bool{false, true} {
			delete(c.entries, cacheKey{contestID: contestID, unfrozen: unfrozen, virtual: virtual})
		}
	}
}

func (c *snapshotCache) invalidateContestData(contestID uuid.UUID) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.gens[contestID]++
	for _, unfrozen := range []bool{false, true} {
		for _, virtual := range []bool{false, true} {
			key := cacheKey{contestID: contestID, unfrozen: unfrozen, virtual: virtual}
			snap, ok := c.entries[key]
			if !ok {
				continue
			}
			// Clamp ValidUntil to builtAt + defaultDataCoalesce so rapid submissions rebuild at most once per second.
			limit := snap.builtAt.Add(defaultDataCoalesce)
			if limit.Before(snap.ValidUntil) {
				cp := *snap
				cp.ValidUntil = limit
				c.entries[key] = &cp
			}
		}
	}
}

func (c *snapshotCache) invalidateTarget(target string) {
	if target == "all" || target == "scoreboard_data:all" {
		c.invalidateAll()
		return
	}
	if raw, ok := strings.CutPrefix(target, "scoreboard_data:"); ok {
		if id, err := uuid.Parse(raw); err == nil {
			c.invalidateContestData(id)
		}
		return
	}
	for _, prefix := range []string{"scoreboard:", "contest:", "phase:"} {
		if raw, ok := strings.CutPrefix(target, prefix); ok {
			if id, err := uuid.Parse(raw); err == nil {
				c.invalidateContest(id)
			}
			return
		}
	}
}

func (c *snapshotCache) get(key cacheKey, now time.Time) (*Snapshot, bool) {
	c.mu.RLock()
	defer c.mu.RUnlock()
	if !c.ready {
		return nil, false
	}
	snap, ok := c.entries[key]
	if !ok || !now.Before(snap.ValidUntil) {
		return nil, false
	}
	return snap, true
}

func (c *snapshotCache) generation(contestID uuid.UUID) (uint64, uint64, bool) {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.globalGen, c.gens[contestID], c.ready
}

func (c *snapshotCache) putIfFresh(key cacheKey, globalGen, contestGen uint64, snap *Snapshot) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if !c.ready || c.globalGen != globalGen || c.gens[key.contestID] != contestGen {
		return
	}
	if len(c.entries) >= c.maxSize {
		if _, exists := c.entries[key]; !exists {
			// Evict expired entries first; if still full, drop the earliest-expiring one.
			now := time.Now().UTC()
			var victim cacheKey
			var victimUntil time.Time
			for k, v := range c.entries {
				if !now.Before(v.ValidUntil) {
					delete(c.entries, k)
					continue
				}
				if victimUntil.IsZero() || v.ValidUntil.Before(victimUntil) {
					victim = k
					victimUntil = v.ValidUntil
				}
			}
			if len(c.entries) >= c.maxSize && !victimUntil.IsZero() {
				delete(c.entries, victim)
			}
		}
	}
	c.entries[key] = snap
}

// SetCacheReady enables or disables snapshot caching. Disabling clears all cached entries.
func (s *Service) SetCacheReady(ready bool) {
	s.cache.setReady(ready)
}

// InvalidateTarget processes a Postgres gate_access notification target.
func (s *Service) InvalidateTarget(target string) {
	s.cache.invalidateTarget(target)
}

// GetSnapshot returns a scoreboard snapshot, using the cache and singleflight for non-replay views.
func (s *Service) GetSnapshot(ctx context.Context, req Request) (*Snapshot, error) {
	// Per-caller virtual replays depend on the caller's own elapsed clock and must never share cache entries.
	if req.Replay != nil {
		resp, _, err := s.build(ctx, req)
		if err != nil {
			return nil, err
		}
		return &Snapshot{Response: resp}, nil
	}

	key := cacheKey{
		contestID: req.Contest.ID,
		unfrozen:  req.Unfrozen,
		virtual:   req.Virtual,
	}
	if snap, ok := s.cache.get(key, req.Now); ok {
		return snap, nil
	}

	snap, err := s.loadCoalesced(ctx, key, req)
	if err != nil {
		return nil, err
	}
	// If a joined singleflight result crossed a phase boundary relative to this caller's clock, rebuild once.
	if !req.Now.Before(snap.ValidUntil) {
		return s.buildSnapshot(ctx, key, req)
	}
	return snap, nil
}

func (s *Service) loadCoalesced(ctx context.Context, key cacheKey, req Request) (*Snapshot, error) {
	ch := s.cache.flights.DoChan(key.String(), func() (any, error) {
		// Re-check cache in case a preceding flight populated it before this caller entered DoChan.
		if snap, ok := s.cache.get(key, req.Now); ok {
			return snap, nil
		}
		// Detach from the leader's cancellation so one disconnected viewer does not fail all coalesced waiters.
		buildCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), singleflightBuildTTL)
		defer cancel()
		return s.buildSnapshot(buildCtx, key, req)
	})
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case res := <-ch:
		if res.Err != nil {
			return nil, res.Err
		}
		return res.Val.(*Snapshot), nil
	}
}

func (s *Service) buildSnapshot(ctx context.Context, key cacheKey, req Request) (*Snapshot, error) {
	globalGen, contestGen, ready := s.cache.generation(key.contestID)
	resp, virtualRuns, err := s.build(ctx, req)
	if err != nil {
		return nil, err
	}
	etag, err := computeETag(resp)
	if err != nil {
		return nil, err
	}
	snap := &Snapshot{
		Response:   resp,
		ETag:       etag,
		ValidUntil: nextPhaseBoundary(req.Now, req.Contest, virtualRuns),
		builtAt:    req.Now,
	}
	if ready {
		s.cache.putIfFresh(key, globalGen, contestGen, snap)
	}
	return snap, nil
}

func nextPhaseBoundary(now time.Time, contest contestsmodel.Contest, virtualRuns []contestsmodel.VirtualRun) time.Time {
	limit := now.Add(defaultMaxCacheTTL)
	bound := func(t *time.Time) {
		if t != nil && t.After(now) && t.Before(limit) {
			limit = *t
		}
	}
	bound(contest.StartTime)
	bound(contest.GetFreezeTime())
	bound(contest.EndTime)
	bound(contest.Settings.UnfreezeTime)

	if contest.StartTime != nil && contest.EndTime != nil {
		for _, vr := range virtualRuns {
			shifted := contest.Shift(vr)
			over := vr.Over()
			bound(&vr.StartedAt)
			bound(shifted.GetFreezeTime())
			bound(&over)
			bound(shifted.EndTime)
		}
	}
	return limit
}

func computeETag(resp *contestsmodel.ScoreboardResponse) (string, error) {
	data, err := json.Marshal(resp)
	if err != nil {
		return "", fmt.Errorf("marshal scoreboard for etag: %w", err)
	}
	sum := sha256.Sum256(data)
	return fmt.Sprintf(`"%x"`, sum[:16]), nil
}
