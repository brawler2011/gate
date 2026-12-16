package ratelimit

import (
	"context"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/brawler2011/gate/backend/pkg"
	"github.com/stretchr/testify/require"
)

type clock struct{ at time.Time }

func (c *clock) set(at time.Time)        { c.at = at }
func (c *clock) advance(d time.Duration) { c.at = c.at.Add(d) }
func testLimiter() (*Limiter, *clock) {
	c := &clock{at: time.Now()}
	l := New(nil)
	l.Clock = func() time.Time { return c.at }
	return l, c
}

func requireLimited(t *testing.T, err error, retry time.Duration) {
	t.Helper()
	var limited *pkg.RateLimitError
	require.ErrorAs(t, err, &limited)
	require.Equal(t, retry, limited.RetryAfter)
}

func TestSubmissionQuotas(t *testing.T) {
	ctx := t.Context()
	for _, q := range SubmissionQuotas {
		l, _ := testLimiter()
		// Relax shorter windows to test each quota tier independently.
		quotas := append([]Quota(nil), SubmissionQuotas...)
		for i := range quotas {
			if quotas[i].Window < q.Window {
				quotas[i].Limit = q.Limit + 1
			}
		}
		for range q.Limit {
			require.NoError(t, l.Allow(ctx, "quota", quotas...))
		}
		requireLimited(t, l.Allow(ctx, "quota", quotas...), q.Window)
	}
}

func TestSlidingWindowExpiryAndIsolation(t *testing.T) {
	l, c := testLimiter()
	ctx := context.Background()
	q := Quota{2, time.Minute}
	require.NoError(t, l.Allow(ctx, "a", q))
	c.advance(30 * time.Second)
	require.NoError(t, l.Allow(ctx, "a", q))
	requireLimited(t, l.Allow(ctx, "a", q), 30*time.Second)
	require.NoError(t, l.Allow(ctx, "b", q))
	c.advance(30 * time.Second)
	require.NoError(t, l.Allow(ctx, "a", q))
	requireLimited(t, l.Allow(ctx, "a", q), 30*time.Second)
}

func TestDelayedHitKeepsOrder(t *testing.T) {
	l, c := testLimiter()
	ctx := context.Background()
	start := c.at
	q := Quota{2, time.Minute}
	c.set(start.Add(10 * time.Second))
	require.NoError(t, l.Allow(ctx, "a", q))
	// A request stamped earlier reaches the store after a newer hit.
	c.set(start)
	require.NoError(t, l.Allow(ctx, "a", q))
	c.set(start.Add(65 * time.Second))
	require.NoError(t, l.Allow(ctx, "a", q))
	requireLimited(t, l.Allow(ctx, "a", q), 5*time.Second)
}

func TestConcurrentQuota(t *testing.T) {
	l := New(nil)
	var accepted atomic.Int32
	var wg sync.WaitGroup
	for range 100 {
		wg.Go(func() {
			if l.Allow(context.Background(), "shared", Quota{10, time.Minute}) == nil {
				accepted.Add(1)
			}
		})
	}
	wg.Wait()
	require.EqualValues(t, 10, accepted.Load())
}
