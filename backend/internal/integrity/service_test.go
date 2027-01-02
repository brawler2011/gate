package integrity

import (
	"context"
	"fmt"
	"testing"
	"uuid"

	"github.com/brawler2011/gate/backend/internal/access"
	"github.com/brawler2011/gate/backend/internal/access/accesstest"
	m "github.com/brawler2011/gate/backend/internal/access/model"
	"github.com/brawler2011/gate/backend/pkg"
	"github.com/stretchr/testify/require"
)

type testTransactions struct{ store TxStore }

func (tr testTransactions) Within(_ context.Context, fn func(TxStore) error) error {
	return fn(tr.store)
}

type testStore struct {
	access.Loader
	Commands
}

func TestIntegrityRequiresContestManagement(t *testing.T) {
	id := uuid.New()
	actor := m.User{Id: uuid.New(), Role: m.UserRoleUser}
	ctx := m.WithUser(t.Context(), actor)
	facts := &accesstest.Loader{Contests: map[uuid.UUID]access.ContestFacts{id: {}}}
	facts.Grant(id, actor.Id, string(m.ContestParticipant))
	svc := Service{Access: facts, Transactions: testTransactions{testStore{Loader: facts}}}

	_, err := svc.GetSettings(ctx, id)
	require.ErrorIs(t, err, pkg.ErrForbidden)
	require.ErrorIs(t, svc.UpdateSettings(ctx, id, Settings{}), pkg.ErrForbidden)
	_, err = svc.ListReferences(ctx, id)
	require.ErrorIs(t, err, pkg.ErrForbidden)
	_, err = svc.CreateReference(ctx, id, ReferenceInput{})
	require.ErrorIs(t, err, pkg.ErrForbidden)
	require.ErrorIs(t, svc.DeleteReference(ctx, id, uuid.New()), pkg.ErrForbidden)
	_, err = svc.StartRun(ctx, id)
	require.ErrorIs(t, err, pkg.ErrForbidden)
	_, err = svc.ListRuns(ctx, id)
	require.ErrorIs(t, err, pkg.ErrForbidden)
	_, err = svc.GetRun(ctx, id, uuid.New())
	require.ErrorIs(t, err, pkg.ErrForbidden)

	facts.Grant(id, actor.Id, string(m.ContestOwner))
	_, err = svc.StartRun(ctx, id)
	require.ErrorIs(t, err, pkg.ErrConflict)
	require.ErrorContains(t, err, "not configured")
	_, err = svc.GetRun(t.Context(), id, uuid.New())
	require.ErrorIs(t, err, pkg.ErrUnauthenticated)
}

func TestFlaggedUsersIncludePeersAndExcludeVirtualReferences(t *testing.T) {
	suspect, left, right := uuid.New(), uuid.New(), uuid.New()
	users, err := flaggedUsers([]byte(fmt.Sprintf(`{"suspects":[{"user_id":%q}],"pairs":[
 {"user1_id":%q,"user2_id":%q},
 {"user1_id":%q,"user2_id":"ref:example","is_reference_match":true}]}`, suspect, left, right, left)))
	require.NoError(t, err)
	require.ElementsMatch(t, []uuid.UUID{suspect, left, right}, users)
}
