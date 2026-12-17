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
	require.ErrorIs(t, receive(t, a.revoked), pkg.ErrConflict)
	require.Empty(t, b.revoked)
	require.Empty(t, c.revoked)
	release()
	s.AccessReady(false)
	require.ErrorIs(t, receive(t, c.revoked), pkg.ErrConflict)
	require.Empty(t, a.revoked)
}

func TestNoticePreemptsQueuedEvent(t *testing.T) {
	sub := newSubscription()
	conn := newControlledConnection()
	close(conn.release)
	sub.attach(conn)
	g := &grant{revoked: make(chan error, 1)}
	sub.enqueue(&frames{payload: []byte("private")})
	g.revoked <- pkg.ErrConflict
	sub.run(g)
	require.Empty(t, conn.writes)
	require.Empty(t, sub.outbox)
}
