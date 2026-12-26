package contests

import (
	"context"
	"testing"
	"time"
	"uuid"

	"github.com/brawler2011/gate/backend/internal/access"
	"github.com/brawler2011/gate/backend/internal/access/accesstest"
	accessmodel "github.com/brawler2011/gate/backend/internal/access/model"

	contestsmodel "github.com/brawler2011/gate/backend/internal/contests/model"
	"github.com/brawler2011/gate/backend/pkg"
	"github.com/stretchr/testify/require"
)

type mockDraftsRepo struct {
	drafts map[uuid.UUID]contestsmodel.ContestDraft
}

func newMockDraftsRepo() *mockDraftsRepo {
	return &mockDraftsRepo{
		drafts: make(map[uuid.UUID]contestsmodel.ContestDraft),
	}
}

func (m *mockDraftsRepo) CreateDraft(ctx context.Context, userID uuid.UUID, creation *contestsmodel.ContestDraftCreation) (uuid.UUID, error) {
	id := uuid.New()
	m.drafts[id] = contestsmodel.ContestDraft{
		ID:        id,
		ContestID: creation.ContestID,
		UserID:    userID,
		Code:      creation.Code,
		CreatedAt: time.Now(),
		UpdatedAt: time.Now(),
	}
	return id, nil
}

func (m *mockDraftsRepo) GetDraft(ctx context.Context, id uuid.UUID) (contestsmodel.ContestDraft, error) {
	draft, ok := m.drafts[id]
	if !ok {
		return contestsmodel.ContestDraft{}, pkg.ErrNotFound
	}
	return draft, nil
}

func (m *mockDraftsRepo) GetDraftsCount(ctx context.Context, contestID, userID uuid.UUID) (int64, error) {
	var count int64
	for _, d := range m.drafts {
		if d.ContestID == contestID && d.UserID == userID {
			count++
		}
	}
	return count, nil
}

func (m *mockDraftsRepo) DeleteDraft(ctx context.Context, id uuid.UUID) error {
	if _, ok := m.drafts[id]; !ok {
		return pkg.ErrNotFound
	}
	delete(m.drafts, id)
	return nil
}

type draftTestStore struct {
	*mockDraftsRepo
	runningContests
}

// runningContests treats every id as a public, running contest anyone may enter.
type runningContests struct {
	accesstest.Loader
	noDrafts  bool
	unstarted bool
}

func (c runningContests) ContestFacts(_ context.Context, _ uuid.UUID, ids []uuid.UUID) (map[uuid.UUID]access.ContestFacts, error) {
	facts := map[uuid.UUID]access.ContestFacts{}
	now := time.Now()
	start := now.Add(-time.Hour)
	for _, id := range ids {
		settings := contestsmodel.ContestSettings{JoinPolicy: accessmodel.JoinOpen, EnableDrafts: !c.noDrafts}
		contest := contestsmodel.Contest{ID: id, Visibility: contestsmodel.ContestVisibilityPublic, Settings: settings}
		if !c.unstarted {
			contest.StartTime = &start
		}
		facts[id] = access.ContestFacts{Contest: contest, Now: now}
	}
	return facts, nil
}

func (m *mockDraftsRepo) ListDrafts(_ context.Context, userID uuid.UUID, filter contestsmodel.ContestDraftsFilter) (*contestsmodel.ContestDraftsList, error) {
	result := &contestsmodel.ContestDraftsList{}
	for _, draft := range m.drafts {
		if draft.ContestID == filter.ContestID && draft.UserID == userID {
			result.Drafts = append(result.Drafts, draft)
		}
	}
	return result, nil
}

func TestDisabledDraftsRejectEveryoneAndStayStored(t *testing.T) {
	repo := newMockDraftsRepo()
	author, contest := uuid.New(), uuid.New()
	id, err := repo.CreateDraft(context.Background(), author, &contestsmodel.ContestDraftCreation{ContestID: contest, Code: "kept"})
	require.NoError(t, err)
	useCase := func(disabled bool) *DraftsUseCase {
		store := draftTestStore{mockDraftsRepo: repo, runningContests: runningContests{noDrafts: disabled}}
		return NewDraftsUseCase(testTransactions[DraftTxStore]{store}, repo, store)
	}
	off := useCase(true)
	for name, user := range map[string]accessmodel.User{
		"author": {Id: author, Role: accessmodel.UserRoleUser},
		"admin":  {Id: uuid.New(), Role: accessmodel.UserRoleAdmin},
	} {
		ctx := accessmodel.WithUser(context.Background(), user)
		_, err := off.ListDrafts(ctx, contestsmodel.ContestDraftsFilter{ContestID: contest})
		require.ErrorIs(t, err, pkg.ErrDraftsDisabled, name)
		_, err = off.CreateDraft(ctx, &contestsmodel.ContestDraftCreation{ContestID: contest, Code: "new"})
		require.ErrorIs(t, err, pkg.ErrDraftsDisabled, name)
		require.ErrorIs(t, off.DeleteDraft(ctx, contest, id), pkg.ErrDraftsDisabled, name)
	}
	ctx := accessmodel.WithUser(context.Background(), accessmodel.User{Id: author, Role: accessmodel.UserRoleUser})
	list, err := useCase(false).ListDrafts(ctx, contestsmodel.ContestDraftsFilter{ContestID: contest})
	require.NoError(t, err)
	require.Len(t, list.Drafts, 1)
	require.Equal(t, id, list.Drafts[0].ID)
}

func TestUnstartedContestRejectsParticipantDrafts(t *testing.T) {
	repo := newMockDraftsRepo()
	author, contest := uuid.New(), uuid.New()
	id, err := repo.CreateDraft(context.Background(), author, &contestsmodel.ContestDraftCreation{ContestID: contest, Code: "kept"})
	require.NoError(t, err)
	store := draftTestStore{mockDraftsRepo: repo, runningContests: runningContests{unstarted: true}}
	uc := NewDraftsUseCase(testTransactions[DraftTxStore]{store}, repo, store)

	participantCtx := accessmodel.WithUser(context.Background(), accessmodel.User{Id: author, Role: accessmodel.UserRoleUser})
	_, err = uc.ListDrafts(participantCtx, contestsmodel.ContestDraftsFilter{ContestID: contest})
	require.ErrorIs(t, err, pkg.ErrContestNotStarted)
	_, err = uc.CreateDraft(participantCtx, &contestsmodel.ContestDraftCreation{ContestID: contest, Code: "new"})
	require.ErrorIs(t, err, pkg.ErrContestNotStarted)
	require.ErrorIs(t, uc.DeleteDraft(participantCtx, contest, id), pkg.ErrContestNotStarted)

	adminCtx := accessmodel.WithUser(context.Background(), accessmodel.User{Id: uuid.New(), Role: accessmodel.UserRoleAdmin})
	_, err = uc.CreateDraft(adminCtx, &contestsmodel.ContestDraftCreation{ContestID: contest, Code: "admin"})
	require.NoError(t, err)
}

func (draftTestStore) LockDraftOwner(context.Context, uuid.UUID, uuid.UUID) error { return nil }
