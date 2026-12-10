package sandbox

import (
	"context"
	"slices"
	"sync"
)

// soloGate serializes exclusive (solo) sandbox runs against shared parallel runs in FIFO order,
// so neither borderline verifications nor normal parallel runs starve.
type soloGate struct {
	mu        sync.Mutex
	shared    int
	exclusive bool
	waiters   []*soloWaiter
}

type soloWaiter struct {
	exclusive bool
	granted   bool
	ready     chan struct{}
}

func (g *soloGate) acquire(ctx context.Context, exclusive bool) (func(), error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	g.mu.Lock()
	if len(g.waiters) == 0 && !g.exclusive && (!exclusive || g.shared == 0) {
		if exclusive {
			g.exclusive = true
		} else {
			g.shared++
		}
		g.mu.Unlock()
		return g.releaser(exclusive), nil
	}
	w := &soloWaiter{exclusive: exclusive, ready: make(chan struct{})}
	g.waiters = append(g.waiters, w)
	g.mu.Unlock()

	select {
	case <-w.ready:
		return g.releaser(exclusive), nil
	case <-ctx.Done():
		g.mu.Lock()
		if w.granted {
			g.releaseLocked(exclusive)
		} else if i := slices.Index(g.waiters, w); i >= 0 {
			g.waiters = slices.Delete(g.waiters, i, i+1)
			if len(g.waiters) == 0 {
				g.waiters = nil
			}
			g.wakeLocked()
		}
		g.mu.Unlock()
		return nil, ctx.Err()
	}
}

func (g *soloGate) releaser(exclusive bool) func() {
	var once sync.Once
	return func() {
		once.Do(func() {
			g.mu.Lock()
			g.releaseLocked(exclusive)
			g.mu.Unlock()
		})
	}
}

func (g *soloGate) releaseLocked(exclusive bool) {
	if exclusive {
		g.exclusive = false
	} else {
		g.shared--
	}
	g.wakeLocked()
}

func (g *soloGate) wakeLocked() {
	for len(g.waiters) > 0 {
		w := g.waiters[0]
		if w.exclusive {
			if g.exclusive || g.shared > 0 {
				return
			}
			g.exclusive = true
		} else {
			if g.exclusive {
				return
			}
			g.shared++
		}
		g.waiters[0] = nil
		g.waiters = g.waiters[1:]
		if len(g.waiters) == 0 {
			g.waiters = nil
		}
		w.granted = true
		close(w.ready)
		if w.exclusive {
			return
		}
	}
}
