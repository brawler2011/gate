package observer

import (
	"testing"
	"uuid"

	"github.com/brawler2011/gate/backend/pkg"
	"github.com/stretchr/testify/require"
)

func TestRevocationTargetsAndDisconnect(t *testing.T) {
	s := &Observer{watches: newRegistry()}
	s.AccessReady(true)
	first, second := uuid.New(), uuid.New()
	a, release := s.watch(t.Context(), &first)
	b, detach := s.watch(t.Context(), &first)
	c, cleanup := s.watch(t.Context(), &second)
	defer cleanup()
	detach()
	s.Invalidate("contest:" + first.String())
	require.ErrorIs(t, <-a.revoked, pkg.ErrConflict)
	require.Empty(t, b.revoked)
	require.Empty(t, c.revoked)
	release()
	s.AccessReady(false)
	require.ErrorIs(t, <-c.revoked, pkg.ErrConflict)
	require.Empty(t, a.revoked)
}

func TestNoticePreemptsQueuedEvent(t *testing.T) {
	sub := newSubscription()
	sub.attach(newControlledConnection())
	sub.grant = &grant{revoked: make(chan error, 1)}
	sub.enqueue(&WrappedEvent{})
	sub.grant.revoked <- pkg.ErrConflict
	sub.run(func(*WrappedEvent) error { t.Fatal("sent queued event after revocation"); return nil })
	require.Empty(t, sub.outbox)
}
