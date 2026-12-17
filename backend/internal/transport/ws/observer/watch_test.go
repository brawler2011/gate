package observer

import (
	"context"
	"testing"
	"testing/synctest"
	"time"
	"uuid"

	"github.com/brawler2011/gate/backend/internal/access"
	"github.com/stretchr/testify/require"
)

type watchStore map[access.WatchKey]access.WatchStatus

func (store watchStore) ObserverAccess(_ context.Context, keys []access.WatchKey) (map[access.WatchKey]access.WatchStatus, error) {
	result := make(map[access.WatchKey]access.WatchStatus)
	for _, key := range keys {
		if status, ok := store[key]; ok {
			result[key] = status
		}
	}
	return result, nil
}

func TestIdleGrantChangesAndExpiry(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		s := &Observer{watches: newRegistry()}
		first, second := uuid.New(), uuid.New()
		viewer := uuid.New()
		key1, key2 := access.WatchKey{User: viewer, Contest: first}, access.WatchKey{User: viewer, Contest: second}
		version := access.WatchVersion{Role: "participant"}
		store := watchStore{key1: {Version: version}, key2: {Version: version}}
		a, b, c := newSubscription(), newSubscription(), newSubscription()
		defer s.watches.add(ctx, a, viewer, &first, version)()
		detach := s.watches.add(ctx, b, viewer, &first, version)
		defer s.watches.add(ctx, c, viewer, &second, version)()
		go func() { _ = s.RunAccessChecks(ctx, store) }()
		synctest.Wait()
		require.Empty(t, a.wake)
		require.Empty(t, c.wake)
		detach()
		delete(store, key1)
		delete(store, key2)
		s.Invalidate("contest:" + first.String())
		synctest.Wait()
		require.Len(t, a.wake, 1)
		require.Empty(t, b.wake)
		require.Empty(t, c.wake)
		time.Sleep(30 * time.Second)
		synctest.Wait()
		require.Len(t, c.wake, 1, "missed notification must be recovered")
		<-c.wake
		store[key2] = access.WatchStatus{Version: version, Expires: time.Now().Add(time.Second)}
		s.Invalidate("all")
		synctest.Wait()
		<-c.wake
		time.Sleep(time.Second)
		synctest.Wait()
		require.Len(t, c.wake, 1, "session expiry must wake an idle subscriber")
	})
}
