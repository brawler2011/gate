package observer

import (
	"context"
	"testing"
	"testing/synctest"
	"time"
	"uuid"

	"github.com/brawler2011/gate/backend/internal/access"
	"github.com/brawler2011/gate/backend/pkg"
	"github.com/stretchr/testify/require"
)

type watchStore struct {
	states  map[access.WatchKey]access.WatchStatus
	batches [][]access.WatchKey
	err     error
}

func (store *watchStore) ObserverAccess(_ context.Context, keys []access.WatchKey) (map[access.WatchKey]access.WatchStatus, error) {
	store.batches = append(store.batches, keys)
	return store.states, store.err
}

func TestDeliveryChecks(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		s := &Observer{watches: newRegistry()}
		first, second := uuid.New(), uuid.New()
		key := access.WatchKey{Contest: first}
		expires := time.Now().Add(time.Second)
		store := &watchStore{states: map[access.WatchKey]access.WatchStatus{key: {Expires: expires}}}
		go func() { _ = s.RunAccessChecks(ctx, store) }()
		a, b, c := newSubscription(), newSubscription(), newSubscription()
		defer s.watches.add(ctx, a, uuid.Nil(), &first, nil)()
		detach := s.watches.add(ctx, b, uuid.Nil(), &first, nil)
		defer s.watches.add(ctx, c, uuid.Nil(), &second, nil)()
		<-a.wake
		<-b.wake
		<-c.wake
		results := make(chan error, 2)
		go func() { results <- a.verify() }()
		go func() { results <- b.verify() }()
		require.NoError(t, <-results)
		require.NoError(t, <-results)
		require.Equal(t, [][]access.WatchKey{{key}}, store.batches)
		require.Equal(t, expires, a.nextCheck)
		detach()
		s.Invalidate("contest:" + first.String())
		require.Len(t, a.wake, 1)
		require.Empty(t, b.wake)
		require.Empty(t, c.wake)
		time.Sleep(30 * time.Second)
		synctest.Wait()
		require.Len(t, c.wake, 1, "missed notification must be recovered")
		require.ErrorIs(t, a.verify(), pkg.ErrUnauthenticated)
		require.ErrorIs(t, c.verify(), pkg.ErrUnauthenticated)
		store.err = pkg.ErrInternal
		require.ErrorIs(t, a.verify(), pkg.ErrInternal)
	})
}
