package scoreboard_test

import (
	"context"
	"testing"
	"time"
	"uuid"

	contestsmodel "github.com/brawler2011/gate/backend/internal/contests/model"
	"github.com/brawler2011/gate/backend/internal/scoreboard"
	submissionsmodel "github.com/brawler2011/gate/backend/internal/submissions/model"
	"github.com/brawler2011/gate/backend/pkg/points"
	"github.com/stretchr/testify/require"
)

type stubStore struct {
	problems     []contestsmodel.ContestProblem
	participants map[uuid.UUID]contestsmodel.Participant
	virtualRuns  []contestsmodel.VirtualRun
	submissions  []contestsmodel.ScoreboardSubmission

	lastVirtualRunUserFilter *uuid.UUID
	lastVirtualSubUserFilter *uuid.UUID
}

func (s *stubStore) GetContestProblems(context.Context, uuid.UUID) ([]contestsmodel.ContestProblem, error) {
	return s.problems, nil
}

func (s *stubStore) ListContestParticipants(context.Context, uuid.UUID) (map[uuid.UUID]contestsmodel.Participant, error) {
	return s.participants, nil
}

func (s *stubStore) ListVirtualRuns(_ context.Context, _ uuid.UUID, userID *uuid.UUID) ([]contestsmodel.VirtualRun, error) {
	s.lastVirtualRunUserFilter = userID
	if userID == nil {
		return s.virtualRuns, nil
	}
	var filtered []contestsmodel.VirtualRun
	for _, r := range s.virtualRuns {
		if r.UserID == *userID {
			filtered = append(filtered, r)
		}
	}
	return filtered, nil
}

func (s *stubStore) GetScoreboardSubmissions(_ context.Context, filter contestsmodel.ScoreboardFilter) ([]contestsmodel.ScoreboardSubmission, error) {
	if filter.Kind == submissionsmodel.KindVirtual {
		s.lastVirtualSubUserFilter = filter.UserID
	}
	var out []contestsmodel.ScoreboardSubmission
	for _, sub := range s.submissions {
		if filter.UserID != nil && sub.UserID != *filter.UserID {
			continue
		}
		out = append(out, sub)
	}
	return out, nil
}

func TestReplayFiltersVirtualQueriesToCallerAndRanksByElapsedTime(t *testing.T) {
	start := time.Date(2026, 1, 1, 10, 0, 0, 0, time.UTC)
	end := start.Add(2 * time.Hour)
	replayStart := end.Add(3 * time.Hour)
	now := replayStart.Add(30 * time.Minute)

	officialID, callerID, otherVirtualID := uuid.New(), uuid.New(), uuid.New()
	problemID := uuid.New()

	callerRun := contestsmodel.VirtualRun{UserID: callerID, Username: "caller", StartedAt: replayStart, EndsAt: replayStart.Add(2 * time.Hour)}
	otherRun := contestsmodel.VirtualRun{UserID: otherVirtualID, Username: "other", StartedAt: replayStart.Add(-time.Hour), EndsAt: replayStart.Add(time.Hour)}

	store := &stubStore{
		problems:     []contestsmodel.ContestProblem{{ProblemID: problemID, Title: "A", Ordinal: 1}},
		participants: map[uuid.UUID]contestsmodel.Participant{officialID: {Username: "official"}},
		virtualRuns:  []contestsmodel.VirtualRun{callerRun, otherRun},
		submissions: []contestsmodel.ScoreboardSubmission{
			// Official solves at +20m, caller solves faster at +10m (even though wall clock is hours later).
			{UserID: officialID, ProblemID: problemID, SubmissionForScoreboard: contestsmodel.SubmissionForScoreboard{State: submissionsmodel.Accepted, CreatedAt: start.Add(20 * time.Minute)}},
			// Unsorted on purpose: WA at +5m appears after AC at +10m in the slice.
			{UserID: callerID, ProblemID: problemID, SubmissionForScoreboard: contestsmodel.SubmissionForScoreboard{State: submissionsmodel.Accepted, CreatedAt: replayStart.Add(10 * time.Minute)}},
			{UserID: callerID, ProblemID: problemID, SubmissionForScoreboard: contestsmodel.SubmissionForScoreboard{State: submissionsmodel.GotWA, CreatedAt: replayStart.Add(5 * time.Minute)}},
			{UserID: otherVirtualID, ProblemID: problemID, SubmissionForScoreboard: contestsmodel.SubmissionForScoreboard{State: submissionsmodel.Accepted, CreatedAt: otherRun.StartedAt.Add(1 * time.Minute)}},
		},
	}

	contest := contestsmodel.Contest{
		ID: uuid.New(), StartTime: &start, EndTime: &end,
		Settings: contestsmodel.ContestSettings{Penalty: 20, Ranking: contestsmodel.RankingICPC},
	}
	svc := scoreboard.NewService(store)

	// Virtual=false during replay: must filter DB queries to callerID only.
	resp, err := svc.Build(context.Background(), scoreboard.Request{
		Contest: contest, Now: now, Virtual: false, Replay: &callerRun, CallerID: callerID,
	})
	require.NoError(t, err)
	require.NotNil(t, store.lastVirtualRunUserFilter)
	require.Equal(t, callerID, *store.lastVirtualRunUserFilter)
	require.NotNil(t, store.lastVirtualSubUserFilter)
	require.Equal(t, callerID, *store.lastVirtualSubUserFilter)
	require.Len(t, resp.Items, 2)

	// Official has penalty 20 (0 WA + 20m); caller has penalty 30 (1 WA*20 + 10m), so official ranks first.
	require.Equal(t, "official", resp.Items[0].Username)
	require.EqualValues(t, 20, resp.Items[0].TotalPenalty)
	require.Equal(t, "caller", resp.Items[1].Username)
	require.True(t, resp.Items[1].Virtual)
	require.EqualValues(t, 30, resp.Items[1].TotalPenalty)
}

func TestOpenEndedContestTieBreakWithoutStartTime(t *testing.T) {
	problemID := uuid.New()
	aliceID, bobID := uuid.New(), uuid.New()
	t1 := time.Date(2026, 5, 1, 12, 0, 0, 0, time.UTC)
	t2 := t1.Add(5 * time.Minute)

	store := &stubStore{
		problems:     []contestsmodel.ContestProblem{{ProblemID: problemID, Title: "A", Ordinal: 1, MaxScore: 100 * points.Unit}},
		participants: map[uuid.UUID]contestsmodel.Participant{aliceID: {Username: "alice"}, bobID: {Username: "bob"}},
		submissions: []contestsmodel.ScoreboardSubmission{
			{UserID: bobID, ProblemID: problemID, SubmissionForScoreboard: contestsmodel.SubmissionForScoreboard{State: submissionsmodel.Accepted, Score: 100 * points.Unit, CreatedAt: t1}},
			{UserID: aliceID, ProblemID: problemID, SubmissionForScoreboard: contestsmodel.SubmissionForScoreboard{State: submissionsmodel.Accepted, Score: 100 * points.Unit, CreatedAt: t2}},
		},
	}

	contest := contestsmodel.Contest{
		ID: uuid.New(),
		Settings: contestsmodel.ContestSettings{
			Ranking:  contestsmodel.RankingPoints,
			TieBreak: contestsmodel.TieBreakTime,
		},
	}
	resp, err := scoreboard.NewService(store).Build(context.Background(), scoreboard.Request{Contest: contest, Now: t2.Add(time.Minute)})
	require.NoError(t, err)
	require.Len(t, resp.Items, 2)
	require.Equal(t, "bob", resp.Items[0].Username)
	require.EqualValues(t, 1, resp.Items[0].Rank)
	require.Equal(t, "alice", resp.Items[1].Username)
	require.EqualValues(t, 2, resp.Items[1].Rank)
}

func TestHiddenProblemsExcludedFromScoreboard(t *testing.T) {
	openID, closedID, hiddenID := uuid.New(), uuid.New(), uuid.New()
	aliceID := uuid.New()
	t1 := time.Date(2026, 5, 1, 12, 10, 0, 0, time.UTC)

	store := &stubStore{
		problems: []contestsmodel.ContestProblem{
			{ProblemID: openID, Title: "A", Ordinal: 1, Status: contestsmodel.ContestProblemStatusOpen},
			{ProblemID: closedID, Title: "B", Ordinal: 2, Status: contestsmodel.ContestProblemStatusClosed},
			{ProblemID: hiddenID, Title: "C", Ordinal: 3, Status: contestsmodel.ContestProblemStatusHidden},
		},
		participants: map[uuid.UUID]contestsmodel.Participant{aliceID: {Username: "alice"}},
		submissions: []contestsmodel.ScoreboardSubmission{
			{UserID: aliceID, ProblemID: openID, SubmissionForScoreboard: contestsmodel.SubmissionForScoreboard{State: submissionsmodel.Accepted, CreatedAt: t1}},
			{UserID: aliceID, ProblemID: closedID, SubmissionForScoreboard: contestsmodel.SubmissionForScoreboard{State: submissionsmodel.Accepted, CreatedAt: t1}},
			{UserID: aliceID, ProblemID: hiddenID, SubmissionForScoreboard: contestsmodel.SubmissionForScoreboard{State: submissionsmodel.Accepted, CreatedAt: t1}},
		},
	}

	contest := contestsmodel.Contest{
		ID:       uuid.New(),
		Settings: contestsmodel.ContestSettings{Penalty: 20, Ranking: contestsmodel.RankingICPC},
	}
	resp, err := scoreboard.NewService(store).Build(context.Background(), scoreboard.Request{Contest: contest, Now: t1.Add(time.Minute)})
	require.NoError(t, err)
	require.Len(t, resp.Problems, 2)
	require.Equal(t, []uuid.UUID{openID, closedID}, []uuid.UUID{resp.Problems[0].ProblemID, resp.Problems[1].ProblemID})
	require.Len(t, resp.Items, 1)
	require.EqualValues(t, 2, resp.Items[0].ProblemsSolved)
	require.Len(t, resp.Items[0].ProblemResults, 2)
}
