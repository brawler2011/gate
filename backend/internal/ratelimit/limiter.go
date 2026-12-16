// Package ratelimit implements sliding-window quotas.
package ratelimit

import (
	"context"
	"slices"
	"sync"
	"time"
	"uuid"

	"github.com/brawler2011/gate/backend/pkg"
	"github.com/valkey-io/valkey-go"
)

type Quota struct {
	Limit  int
	Window time.Duration
}

func (l *Limiter) Submission(ctx context.Context, userID uuid.UUID) error {
	return l.Allow(ctx, "submissions:"+userID.String(), SubmissionQuotas...)
}

var (
	EmailQuotas      = []Quota{{5, 5 * time.Minute}, {20, time.Hour}, {50, 24 * time.Hour}}
	SubmissionQuotas = []Quota{{60, 5 * time.Minute}, {300, time.Hour}}
)

// Limiter keeps request quotas in process memory and auth quotas in Valkey.
type Limiter struct {
	shared    valkey.Client
	KeyPrefix string
	// Clock overrides the local and Valkey clocks in tests.
	Clock func() time.Time

	mu      sync.Mutex
	entries map[string]memoryEntry
	swept   time.Time
}

type memoryEntry struct {
	hits    []time.Time
	expires time.Time
}

func New(shared valkey.Client) *Limiter {
	return &Limiter{shared: shared, entries: make(map[string]memoryEntry)}
}

func (l *Limiter) Allow(_ context.Context, key string, quotas ...Quota) error {
	if l == nil {
		return nil
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	clock := l.Clock
	if clock == nil {
		clock = time.Now
	}
	now := clock().UTC().Truncate(time.Microsecond)
	if now.Sub(l.swept) >= time.Minute {
		for k, e := range l.entries {
			if !e.expires.After(now) {
				delete(l.entries, k)
			}
		}
		l.swept = now
	}

	var retention, retry time.Duration
	for _, q := range quotas {
		retention = max(retention, q.Window)
	}
	hits := l.entries[key].hits
	hits = hits[after(hits, now.Add(-retention)):]
	for _, q := range quotas {
		if len(hits) >= q.Limit {
			retry = max(retry, hits[len(hits)-q.Limit].Add(q.Window).Sub(now))
		}
	}
	if retry > 0 {
		return &pkg.RateLimitError{RetryAfter: retry}
	}
	hits = slices.Insert(hits, after(hits, now), now)
	l.entries[key] = memoryEntry{hits: hits, expires: hits[len(hits)-1].Add(retention)}
	return nil
}

func after(hits []time.Time, t time.Time) int {
	i, _ := slices.BinarySearchFunc(hits, t, func(hit, t time.Time) int {
		if hit.After(t) {
			return 1
		}
		return -1
	})
	return i
}
