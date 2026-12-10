package sandbox

import (
	"context"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSoloGateExclusivityAndFIFO(t *testing.T) {
	var g soloGate
	ctx := t.Context()

	// Two shared callers enter together.
	r1, err := g.acquire(ctx, false)
	require.NoError(t, err)
	r2, err := g.acquire(ctx, false)
	require.NoError(t, err)

	// Exclusive caller waits until both shared holders finish.
	exclusiveEntered := make(chan func(), 1)
	go func() {
		rel, err := g.acquire(ctx, true)
		assert.NoError(t, err)
		exclusiveEntered <- rel
	}()
	require.Eventually(t, func() bool {
		g.mu.Lock()
		defer g.mu.Unlock()
		return len(g.waiters) == 1
	}, time.Second, time.Millisecond)

	// A shared caller arriving after the queued exclusive caller must wait behind it (no writer starvation).
	r3Entered := make(chan func(), 1)
	go func() {
		rel, err := g.acquire(ctx, false)
		assert.NoError(t, err)
		r3Entered <- rel
	}()
	require.Eventually(t, func() bool {
		g.mu.Lock()
		defer g.mu.Unlock()
		return len(g.waiters) == 2
	}, time.Second, time.Millisecond)

	r1()
	select {
	case <-exclusiveEntered:
		t.Fatal("exclusive entered while a shared holder was active")
	case <-time.After(20 * time.Millisecond):
	}

	r2()
	exRel := <-exclusiveEntered
	select {
	case <-r3Entered:
		t.Fatal("shared entered while exclusive was active")
	case <-time.After(20 * time.Millisecond):
	}

	exRel()
	r3 := <-r3Entered
	r3()
}

func TestSoloGateCancelWakesBehind(t *testing.T) {
	var g soloGate
	ctx := t.Context()

	r1, err := g.acquire(ctx, false)
	require.NoError(t, err)

	exCtx, cancelEx := context.WithCancel(ctx)
	exErr := make(chan error, 1)
	go func() {
		_, err := g.acquire(exCtx, true)
		exErr <- err
	}()
	require.Eventually(t, func() bool {
		g.mu.Lock()
		defer g.mu.Unlock()
		return len(g.waiters) == 1
	}, time.Second, time.Millisecond)

	r2Entered := make(chan func(), 1)
	go func() {
		rel, err := g.acquire(ctx, false)
		assert.NoError(t, err)
		r2Entered <- rel
	}()
	require.Eventually(t, func() bool {
		g.mu.Lock()
		defer g.mu.Unlock()
		return len(g.waiters) == 2
	}, time.Second, time.Millisecond)

	// Canceling the waiting exclusive caller lets the queued shared caller join immediately.
	cancelEx()
	require.ErrorIs(t, <-exErr, context.Canceled)
	r2 := <-r2Entered
	r2()
	r1()
}

func TestSoloGateConcurrentInvariant(t *testing.T) {
	var g soloGate
	var activeShared, activeExclusive atomic.Int32
	var wg sync.WaitGroup
	for i := range 12 {
		exclusive := i%4 == 0
		wg.Go(func() {
			for range 25 {
				rel, err := g.acquire(t.Context(), exclusive)
				if err != nil {
					t.Errorf("acquire: %v", err)
					return
				}
				if exclusive {
					assert.Equal(t, int32(1), activeExclusive.Add(1))
					assert.Zero(t, activeShared.Load())
					time.Sleep(time.Millisecond)
					activeExclusive.Add(-1)
				} else {
					activeShared.Add(1)
					assert.Zero(t, activeExclusive.Load())
					time.Sleep(time.Millisecond)
					activeShared.Add(-1)
				}
				rel()
			}
		})
	}
	wg.Wait()
}
