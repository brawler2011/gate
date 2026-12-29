package scoreboard_test

import (
	"context"
	"sync"
	"sync/atomic"
	"testing"
	"time"
	"uuid"

	contestsmodel "github.com/brawler2011/gate/backend/internal/contests/model"
	"github.com/brawler2011/gate/backend/internal/scoreboard"
	submissionsmodel "github.com/brawler2011/gate/backend/internal/submissions/model"
	"github.com/stretchr/testify/require"
)

type countingStore struct {
	mu           sync.Mutex
	problems     []contestsmodel.ContestProblem
	participants map[uuid.UUID]contestsmodel.Participant
	virtualRuns  []contestsmodel.VirtualRun
	submissions  []contestsmodel.ScoreboardSubmission

	builds atomic.Int32
	onLoad func(ctx context.Context)
}

func (s *countingStore) GetContestProblems(ctx context.Context, _ uuid.UUID) ([]contestsmodel.ContestProblem, error) {
	s.builds.Add(1)
	if s.onLoad != nil {
		s.onLoad(ctx)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]contestsmodel.ContestProblem(nil), s.problems...), nil
}

func (s *countingStore) ListContestParticipants(context.Context, uuid.UUID) (map[uuid.UUID]contestsmodel.Participant, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make(map[uuid.UUID]contestsmodel.Participant, len(s.participants))
	for k, v := range s.participants {
		out[k] = v
	}
	return out, nil
}

func (s *countingStore) ListVirtualRuns(_ context.Context, _ uuid.UUID, userID *uuid.UUID) ([]contestsmodel.VirtualRun, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if userID == nil {
		return append([]contestsmodel.VirtualRun(nil), s.virtualRuns...), nil
	}
	var out []contestsmodel.VirtualRun
	for _, r := range s.virtualRuns {
		if r.UserID == *userID {
			out = append(out, r)
		}
	}
	return out, nil
}

func (s *countingStore) GetScoreboardSubmissions(_ context.Context, filter contestsmodel.ScoreboardFilter) ([]contestsmodel.ScoreboardSubmission, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []contestsmodel.ScoreboardSubmission
	for _, sub := range s.submissions {
		if filter.UserID != nil && sub.UserID != *filter.UserID {
			continue
		}
		out = append(out, sub)
	}
	return out, nil
}

func TestSnapshotCacheHitInvalidationAndVariants(t *testing.T) {
	start := time.Date(2026, 6, 1, 10, 0, 0, 0, time.UTC)
	end := start.Add(2 * time.Hour)
	now := start.Add(10 * time.Minute)
	problemID := uuid.New()
	userID := uuid.New()
	contest := contestsmodel.Contest{
		ID:        uuid.New(),
		StartTime: &start,
		EndTime:   &end,
		Settings:  contestsmodel.ContestSettings{Penalty: 20, Ranking: contestsmodel.RankingICPC},
	}

	store := &countingStore{
		problems:     []contestsmodel.ContestProblem{{ProblemID: problemID, Title: "A", Ordinal: 1}},
		participants: map[uuid.UUID]contestsmodel.Participant{userID: {Username: "alice"}},
	}
	svc := scoreboard.NewService(store)

	// Cache starts disabled until listener reports ready.
	_, err := svc.GetSnapshot(context.Background(), scoreboard.Request{Contest: contest, Now: now})
	require.NoError(t, err)
	_, err = svc.GetSnapshot(context.Background(), scoreboard.Request{Contest: contest, Now: now})
	require.NoError(t, err)
	require.Equal(t, int32(2), store.builds.Load())

	svc.SetCacheReady(true)

	snap1, err := svc.GetSnapshot(context.Background(), scoreboard.Request{Contest: contest, Now: now})
	require.NoError(t, err)
	require.NotEmpty(t, snap1.ETag)
	require.Equal(t, int32(3), store.builds.Load())

	// Second read hits cache and returns the same ETag.
	snap2, err := svc.GetSnapshot(context.Background(), scoreboard.Request{Contest: contest, Now: now.Add(time.Second)})
	require.NoError(t, err)
	require.Equal(t, snap1.ETag, snap2.ETag)
	require.Equal(t, int32(3), store.builds.Load())

	// Different variant (unfrozen=true) misses independently.
	_, err = svc.GetSnapshot(context.Background(), scoreboard.Request{Contest: contest, Now: now, Unfrozen: true})
	require.NoError(t, err)
	require.Equal(t, int32(4), store.builds.Load())

	// Unrelated contest invalidation leaves this contest cached.
	svc.InvalidateTarget("scoreboard_data:" + uuid.New().String())
	_, err = svc.GetSnapshot(context.Background(), scoreboard.Request{Contest: contest, Now: now})
	require.NoError(t, err)
	require.Equal(t, int32(4), store.builds.Load())

	// Scoreboard data mutation invalidates and changes ETag once data updates.
	store.mu.Lock()
	store.submissions = append(store.submissions, contestsmodel.ScoreboardSubmission{
		UserID:    userID,
		ProblemID: problemID,
		SubmissionForScoreboard: contestsmodel.SubmissionForScoreboard{
			State:     submissionsmodel.Accepted,
			CreatedAt: start.Add(5 * time.Minute),
		},
	})
	store.mu.Unlock()
	svc.InvalidateTarget("scoreboard_data:" + contest.ID.String())

	// Within the 1s coalesce window, rapid data mutations still serve the cached snapshot.
	snapCoalesced, err := svc.GetSnapshot(context.Background(), scoreboard.Request{Contest: contest, Now: now.Add(500 * time.Millisecond)})
	require.NoError(t, err)
	require.Equal(t, snap1.ETag, snapCoalesced.ETag)
	require.Equal(t, int32(4), store.builds.Load())

	// Once the 1s coalesce window elapses, the next read rebuilds with the updated data.
	snap3, err := svc.GetSnapshot(context.Background(), scoreboard.Request{Contest: contest, Now: now.Add(time.Second)})
	require.NoError(t, err)
	require.Equal(t, int32(5), store.builds.Load())
	require.NotEqual(t, snap1.ETag, snap3.ETag)
	require.EqualValues(t, 1, snap3.Response.Items[0].ProblemsSolved)

	// Listener disconnect clears cache and disables caching until reconnected.
	svc.SetCacheReady(false)
	_, err = svc.GetSnapshot(context.Background(), scoreboard.Request{Contest: contest, Now: now})
	require.NoError(t, err)
	require.Equal(t, int32(6), store.builds.Load())
}

func TestSnapshotSingleflightCoalescesAndSurvivesLeaderCancel(t *testing.T) {
	start := time.Date(2026, 6, 1, 10, 0, 0, 0, time.UTC)
	end := start.Add(2 * time.Hour)
	now := start.Add(10 * time.Minute)
	contest := contestsmodel.Contest{
		ID:        uuid.New(),
		StartTime: &start,
		EndTime:   &end,
		Settings:  contestsmodel.ContestSettings{Penalty: 20, Ranking: contestsmodel.RankingICPC},
	}

	started := make(chan struct{})
	release := make(chan struct{})
	var startOnce sync.Once
	store := &countingStore{
		participants: map[uuid.UUID]contestsmodel.Participant{uuid.New(): {Username: "alice"}},
		onLoad: func(context.Context) {
			startOnce.Do(func() { close(started) })
			<-release
		},
	}
	svc := scoreboard.NewService(store)
	svc.SetCacheReady(true)

	leaderCtx, cancelLeader := context.WithCancel(context.Background())
	leaderErr := make(chan error, 1)
	go func() {
		_, err := svc.GetSnapshot(leaderCtx, scoreboard.Request{Contest: contest, Now: now})
		leaderErr <- err
	}()
	<-started

	const waiters = 16
	var wg sync.WaitGroup
	errs := make(chan error, waiters)
	etags := make(chan string, waiters)
	for range waiters {
		wg.Add(1)
		go func() {
			defer wg.Done()
			snap, err := svc.GetSnapshot(context.Background(), scoreboard.Request{Contest: contest, Now: now})
			if err != nil {
				errs <- err
				return
			}
			etags <- snap.ETag
		}()
	}

	// Cancel the leader while waiters are joined; the coalesced build must still succeed for waiters.
	cancelLeader()
	require.ErrorIs(t, <-leaderErr, context.Canceled)

	close(release)
	wg.Wait()
	close(errs)
	close(etags)

	for err := range errs {
		require.NoError(t, err)
	}
	var firstETag string
	count := 0
	for etag := range etags {
		if firstETag == "" {
			firstETag = etag
		}
		require.Equal(t, firstETag, etag)
		count++
	}
	require.Equal(t, waiters, count)
	require.Equal(t, int32(1), store.builds.Load())
}

func TestSnapshotInvalidationDuringBuildDoesNotCacheStaleResult(t *testing.T) {
	start := time.Date(2026, 6, 1, 10, 0, 0, 0, time.UTC)
	end := start.Add(2 * time.Hour)
	now := start.Add(10 * time.Minute)
	problemID := uuid.New()
	userID := uuid.New()
	contest := contestsmodel.Contest{
		ID:        uuid.New(),
		StartTime: &start,
		EndTime:   &end,
		Settings:  contestsmodel.ContestSettings{Penalty: 20, Ranking: contestsmodel.RankingICPC},
	}

	firstBuild := true
	started := make(chan struct{})
	release := make(chan struct{})
	store := &countingStore{
		problems:     []contestsmodel.ContestProblem{{ProblemID: problemID, Title: "A", Ordinal: 1}},
		participants: map[uuid.UUID]contestsmodel.Participant{userID: {Username: "alice"}},
		onLoad: func(context.Context) {
			if firstBuild {
				firstBuild = false
				close(started)
				<-release
			}
		},
	}
	svc := scoreboard.NewService(store)
	svc.SetCacheReady(true)

	done := make(chan error, 1)
	go func() {
		_, err := svc.GetSnapshot(context.Background(), scoreboard.Request{Contest: contest, Now: now})
		done <- err
	}()
	<-started

	// Mutate and invalidate while the first build is still in flight.
	store.mu.Lock()
	store.submissions = append(store.submissions, contestsmodel.ScoreboardSubmission{
		UserID:    userID,
		ProblemID: problemID,
		SubmissionForScoreboard: contestsmodel.SubmissionForScoreboard{
			State:     submissionsmodel.Accepted,
			CreatedAt: start.Add(5 * time.Minute),
		},
	})
	store.mu.Unlock()
	svc.InvalidateTarget("scoreboard_data:" + contest.ID.String())
	close(release)

	require.NoError(t, <-done)

	// Next read must rebuild and observe the new submission rather than the stale in-flight snapshot.
	fresh, err := svc.GetSnapshot(context.Background(), scoreboard.Request{Contest: contest, Now: now})
	require.NoError(t, err)
	require.Equal(t, int32(2), store.builds.Load())
	require.EqualValues(t, 1, fresh.Response.Items[0].ProblemsSolved)
}

func TestSnapshotExpiresAtPhaseAndVirtualBoundaries(t *testing.T) {
	start := time.Date(2026, 6, 1, 10, 0, 0, 0, time.UTC)
	end := start.Add(2 * time.Hour)
	freeze := end.Add(-30 * time.Minute)
	unfreeze := end.Add(15 * time.Minute)
	problemID := uuid.New()
	userID := uuid.New()

	contest := contestsmodel.Contest{
		ID:        uuid.New(),
		StartTime: &start,
		EndTime:   &end,
		Settings: contestsmodel.ContestSettings{
			Penalty:               20,
			Ranking:               contestsmodel.RankingICPC,
			FreezeStatus:          contestsmodel.FreezeStatusAuto,
			FreezeDurationMinutes: new(int32(30)),
			UnfreezeTime:          &unfreeze,
		},
	}

	store := &countingStore{
		problems:     []contestsmodel.ContestProblem{{ProblemID: problemID, Title: "A", Ordinal: 1}},
		participants: map[uuid.UUID]contestsmodel.Participant{userID: {Username: "alice"}},
		submissions: []contestsmodel.ScoreboardSubmission{
			{
				UserID:    userID,
				ProblemID: problemID,
				SubmissionForScoreboard: contestsmodel.SubmissionForScoreboard{
					State:     submissionsmodel.Accepted,
					CreatedAt: freeze.Add(5 * time.Minute),
				},
			},
		},
	}
	svc := scoreboard.NewService(store)
	svc.SetCacheReady(true)

	// Just before auto-freeze: ValidUntil must be bounded to freeze.
	beforeFreeze, err := svc.GetSnapshot(context.Background(), scoreboard.Request{Contest: contest, Now: freeze.Add(-time.Minute)})
	require.NoError(t, err)
	require.False(t, beforeFreeze.Response.IsFrozen)
	require.Equal(t, freeze, beforeFreeze.ValidUntil)

	// At auto-freeze: cache entry expires without any invalidation event.
	atFreeze, err := svc.GetSnapshot(context.Background(), scoreboard.Request{Contest: contest, Now: freeze})
	require.NoError(t, err)
	require.True(t, atFreeze.Response.IsFrozen)
	require.EqualValues(t, 0, atFreeze.Response.Items[0].ProblemsSolved)
	require.Equal(t, int32(2), store.builds.Load())

	// Just before unfreeze: still frozen, bounded to unfreeze.
	beforeUnfreeze, err := svc.GetSnapshot(context.Background(), scoreboard.Request{Contest: contest, Now: unfreeze.Add(-time.Minute)})
	require.NoError(t, err)
	require.True(t, beforeUnfreeze.Response.IsFrozen)
	require.Equal(t, unfreeze, beforeUnfreeze.ValidUntil)

	// At unfreeze: automatically thaws without waiting for a mutation.
	atUnfreeze, err := svc.GetSnapshot(context.Background(), scoreboard.Request{Contest: contest, Now: unfreeze})
	require.NoError(t, err)
	require.False(t, atUnfreeze.Response.IsFrozen)
	require.EqualValues(t, 1, atUnfreeze.Response.Items[0].ProblemsSolved)

	// Virtual run freeze boundary bounds ValidUntil when Virtual=true.
	vrStart := unfreeze.Add(time.Hour)
	vrEnd := vrStart.Add(2 * time.Hour)
	vrFreeze := vrEnd.Add(-30 * time.Minute)
	store.mu.Lock()
	store.virtualRuns = []contestsmodel.VirtualRun{{
		UserID:    uuid.New(),
		Username:  "virt",
		StartedAt: vrStart,
		EndsAt:    vrEnd,
	}}
	store.mu.Unlock()

	virtSnap, err := svc.GetSnapshot(context.Background(), scoreboard.Request{
		Contest: contest,
		Now:     vrFreeze.Add(-time.Minute),
		Virtual: true,
	})
	require.NoError(t, err)
	require.Equal(t, vrFreeze, virtSnap.ValidUntil)
}

func TestSnapshotReplayBypassesSharedCache(t *testing.T) {
	start := time.Date(2026, 6, 1, 10, 0, 0, 0, time.UTC)
	end := start.Add(2 * time.Hour)
	replayStart := end.Add(time.Hour)
	now := replayStart.Add(15 * time.Minute)
	problemID := uuid.New()
	officialID, callerID := uuid.New(), uuid.New()

	contest := contestsmodel.Contest{
		ID:        uuid.New(),
		StartTime: &start,
		EndTime:   &end,
		Settings:  contestsmodel.ContestSettings{Penalty: 20, Ranking: contestsmodel.RankingICPC},
	}
	callerRun := contestsmodel.VirtualRun{
		UserID:    callerID,
		Username:  "caller",
		StartedAt: replayStart,
		EndsAt:    replayStart.Add(2 * time.Hour),
	}

	store := &countingStore{
		problems:     []contestsmodel.ContestProblem{{ProblemID: problemID, Title: "A", Ordinal: 1}},
		participants: map[uuid.UUID]contestsmodel.Participant{officialID: {Username: "official"}},
		virtualRuns:  []contestsmodel.VirtualRun{callerRun},
		submissions: []contestsmodel.ScoreboardSubmission{
			{
				UserID:    officialID,
				ProblemID: problemID,
				SubmissionForScoreboard: contestsmodel.SubmissionForScoreboard{
					State:     submissionsmodel.Accepted,
					CreatedAt: start.Add(30 * time.Minute),
				},
			},
		},
	}
	svc := scoreboard.NewService(store)
	svc.SetCacheReady(true)

	// Populate official cache (official solve at +30m is visible after contest end).
	official, err := svc.GetSnapshot(context.Background(), scoreboard.Request{Contest: contest, Now: now})
	require.NoError(t, err)
	require.EqualValues(t, 1, official.Response.Items[0].ProblemsSolved)
	require.Equal(t, int32(1), store.builds.Load())

	// Replay at +15m must bypass the shared cache and not see the +30m solve.
	replay, err := svc.GetSnapshot(context.Background(), scoreboard.Request{
		Contest:  contest,
		Now:      now,
		Replay:   &callerRun,
		CallerID: callerID,
	})
	require.NoError(t, err)
	require.Empty(t, replay.ETag)
	require.Equal(t, int32(2), store.builds.Load())
	for _, item := range replay.Response.Items {
		if item.UserID == officialID {
			require.EqualValues(t, 0, item.ProblemsSolved)
		}
	}

	// Official cache remains intact and serves a hit.
	officialAgain, err := svc.GetSnapshot(context.Background(), scoreboard.Request{Contest: contest, Now: now})
	require.NoError(t, err)
	require.Equal(t, official.ETag, officialAgain.ETag)
	require.Equal(t, int32(2), store.builds.Load())
}
