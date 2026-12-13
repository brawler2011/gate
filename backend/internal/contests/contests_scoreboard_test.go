package contests_test

import (
	"context"
	"errors"
	"sort"
	"testing"
	"time"

	accessmodel "github.com/brawler2011/gate/backend/internal/access/model"

	contests "github.com/brawler2011/gate/backend/internal/contests"
	contestsmodel "github.com/brawler2011/gate/backend/internal/contests/model"
	submissionsmodel "github.com/brawler2011/gate/backend/internal/submissions/model"
	"github.com/brawler2011/gate/backend/pkg"
	"github.com/brawler2011/gate/backend/pkg/formats/spec"
	"github.com/brawler2011/gate/backend/pkg/points"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

type scoreboardKey struct{ contest, user, problem uuid.UUID }

func (*scoreboardRepo) QueueBooklets(context.Context, uuid.UUID) error { return nil }

type scoreboardRepo struct {
	historyErr error
	ContestsRepo
	contest     contestsmodel.Contest
	problems    []contestsmodel.ContestProblem
	users       map[uuid.UUID]string
	roles       map[uuid.UUID]accessmodel.ContestRole
	submissions map[uuid.UUID]submissionsmodel.Submission
	blocks      map[scoreboardKey]contestsmodel.ContestUserProblemBlock
}

func (r *scoreboardRepo) GetContest(_ context.Context, id uuid.UUID) (contestsmodel.Contest, error) {
	if id != r.contest.ID {
		return contestsmodel.Contest{}, pkg.ErrNotFound
	}
	return r.contest, nil
}

func (r *scoreboardRepo) GetContestMember(_ context.Context, input *contestsmodel.ContestPermissionGet) (contestsmodel.ContestMember, error) {
	role, ok := r.roles[input.UserId]
	if !ok || input.ContestId != r.contest.ID {
		return contestsmodel.ContestMember{}, pkg.ErrNotFound
	}
	return contestsmodel.ContestMember{ContestID: input.ContestId, UserID: input.UserId, ContestRole: role, Username: r.users[input.UserId]}, nil
}

func (r *scoreboardRepo) GetContestProblems(context.Context, uuid.UUID) ([]contestsmodel.ContestProblem, error) {
	return r.problems, nil
}

func (r *scoreboardRepo) GetContestProblem(_ context.Context, input contestsmodel.ContestProblemGet) (contestsmodel.ContestProblem, error) {
	for _, p := range r.problems {
		if p.ContestID == input.ContestId && p.ProblemID == input.ProblemId {
			return p, nil
		}
	}
	return contestsmodel.ContestProblem{}, pkg.ErrNotFound
}

func (r *scoreboardRepo) GetContestScoreboardSubmissions(_ context.Context, contest uuid.UUID) ([]contestsmodel.ScoreboardSubmission, error) {
	return r.scoreboardHistory(contest, nil), r.historyErr
}

func (r *scoreboardRepo) GetUserScoreboardSubmissions(_ context.Context, contest, user uuid.UUID) ([]contestsmodel.ScoreboardSubmission, error) {
	return r.scoreboardHistory(contest, &user), r.historyErr
}

func (r *scoreboardRepo) scoreboardHistory(contest uuid.UUID, user *uuid.UUID) []contestsmodel.ScoreboardSubmission {
	var rows []contestsmodel.ScoreboardSubmission
	for _, sub := range r.submissions {
		if sub.ContestID == nil || *sub.ContestID != contest || sub.CreatedBy == nil || sub.ProblemID == nil || (user != nil && *sub.CreatedBy != *user) {
			continue
		}
		rows = append(rows, contestsmodel.ScoreboardSubmission{UserID: *sub.CreatedBy, ProblemID: *sub.ProblemID,
			SubmissionForScoreboard: contestsmodel.SubmissionForScoreboard{State: sub.State, Score: sub.Score, CreatedAt: sub.CreatedAt}})
	}
	sort.Slice(rows, func(i, j int) bool {
		if rows[i].UserID != rows[j].UserID {
			return rows[i].UserID.String() < rows[j].UserID.String()
		}
		if rows[i].ProblemID != rows[j].ProblemID {
			return rows[i].ProblemID.String() < rows[j].ProblemID.String()
		}
		return rows[i].CreatedAt.Before(rows[j].CreatedAt)
	})
	return rows
}

func (r *scoreboardRepo) ListContestParticipants(context.Context, uuid.UUID) (map[uuid.UUID]string, error) {
	users := map[uuid.UUID]string{}
	for id, role := range r.roles {
		if role == accessmodel.ContestParticipant {
			users[id] = r.users[id]
		}
	}
	return users, nil
}

type scoreboardFixture struct {
	repo  *scoreboardRepo
	uc    *contests.ContestsUseCase
	users map[string]uuid.UUID
}

func newScoreboardFixture(names ...string) *scoreboardFixture {
	start := time.Date(2020, 1, 1, 10, 0, 0, 0, time.UTC)
	end := start.Add(2 * time.Hour)
	r := &scoreboardRepo{
		contest: contestsmodel.Contest{ID: uuid.New(), StartTime: &start, EndTime: &end, Settings: contestsmodel.ContestSettings{FreezeStatus: contestsmodel.FreezeStatusUnfrozen, FreezeDurationMinutes: new(int32(60))}},
		users:   map[uuid.UUID]string{}, roles: map[uuid.UUID]accessmodel.ContestRole{}, submissions: map[uuid.UUID]submissionsmodel.Submission{},
		blocks: map[scoreboardKey]contestsmodel.ContestUserProblemBlock{},
	}
	for i, name := range []string{"A", "B"} {
		r.problems = append(r.problems, contestsmodel.ContestProblem{ContestID: r.contest.ID, ProblemID: uuid.New(), Title: name, ShortName: name, Ordinal: i + 1})
	}
	f := &scoreboardFixture{repo: r, uc: contests.NewContestsUseCase(r, nil, nil, nil), users: map[string]uuid.UUID{}}
	for _, name := range names {
		id := uuid.New()
		f.users[name] = id
		r.users[id] = name
		r.roles[id] = accessmodel.ContestParticipant
	}
	return f
}

func (f *scoreboardFixture) submit(t *testing.T, user string, problem int, state submissionsmodel.State, offset time.Duration) uuid.UUID {
	t.Helper()
	id, contest, author, task := uuid.New(), f.repo.contest.ID, f.users[user], f.repo.problems[problem].ProblemID
	sub := submissionsmodel.Submission{ID: id, ContestID: &contest, CreatedBy: &author, ProblemID: &task, State: state, CreatedAt: f.repo.contest.StartTime.Add(offset)}
	f.repo.submissions[id] = sub
	return id
}

func (f *scoreboardFixture) scoreboard(t *testing.T, unfrozen bool) *contestsmodel.ScoreboardResponse {
	t.Helper()
	result, err := f.uc.ProjectScoreboard(accessmodel.WithReadTime(context.Background(), f.repo.contest.EndTime.Add(-time.Nanosecond)), f.repo.contest.ID, unfrozen)
	require.NoError(t, err)
	return result
}

func TestScoreboardPointsRanking(t *testing.T) {
	f := newScoreboardFixture("alice", "bob", "carol", "dave", "eve")
	f.repo.contest.Settings.Ranking = contestsmodel.RankingPoints
	f.repo.problems[0].Grading, f.repo.problems[0].MaxScore = spec.GradingPoints, 100*points.Unit
	f.repo.problems[1].Grading, f.repo.problems[1].MaxScore = "pass-fail", 50*points.Unit
	scored := func(user string, problem int, state submissionsmodel.State, score points.Value, minute int) {
		id := f.submit(t, user, problem, state, time.Duration(minute)*time.Minute)
		sub := f.repo.submissions[id]
		sub.Score = score * points.Unit
		f.repo.submissions[id] = sub
	}
	scored("alice", 0, submissionsmodel.Partial, 40, 10)
	scored("alice", 0, submissionsmodel.Partial, 30, 20)
	scored("alice", 0, submissionsmodel.Partial, 70, 30)
	scored("alice", 1, submissionsmodel.Accepted, 0, 40)
	scored("bob", 0, submissionsmodel.Partial, 70, 5)
	scored("bob", 1, submissionsmodel.GotWA, 0, 6)
	scored("bob", 1, submissionsmodel.Accepted, 0, 15)
	scored("carol", 0, submissionsmodel.Disqualified, 90, 10)
	scored("eve", 0, submissionsmodel.Partial, 50, 70)

	type row struct {
		name  string
		rank  int32
		score points.Value
	}
	rows := func(sb *contestsmodel.ScoreboardResponse) []row {
		var out []row
		for _, item := range sb.Items {
			out = append(out, row{item.Username, item.Rank, *item.Score / points.Unit})
		}
		return out
	}
	sb := f.scoreboard(t, false)
	require.Equal(t, []row{{"alice", 1, 120}, {"bob", 1, 120}, {"eve", 3, 50}, {"carol", 4, 0}, {"dave", 4, 0}}, rows(sb))
	alice := sb.Items[0].ProblemResults
	require.Equal(t, 70*points.Unit, *alice[0].Score)
	require.False(t, alice[0].Solved)
	require.EqualValues(t, 30, *alice[0].TimeMinutes)
	require.Equal(t, 50*points.Unit, *alice[1].Score)
	require.True(t, alice[1].Solved)
	require.Zero(t, sb.Items[0].TotalPenalty)

	f.repo.contest.Settings.TieBreak = contestsmodel.TieBreakTime
	require.Equal(t, []row{{"bob", 1, 120}, {"alice", 2, 120}, {"eve", 3, 50}, {"carol", 4, 0}, {"dave", 4, 0}}, rows(f.scoreboard(t, false)))

	f.repo.contest.Settings.FreezeStatus = contestsmodel.FreezeStatusAuto
	frozen := f.scoreboard(t, false)
	require.Equal(t, []row{{"bob", 1, 120}, {"alice", 2, 120}, {"carol", 3, 0}, {"dave", 3, 0}, {"eve", 3, 0}}, rows(frozen))
	require.EqualValues(t, 1, frozen.Items[4].ProblemResults[0].PendingAttempts)

	// A relinked package with a higher max lets a later acceptance score more.
	f.repo.contest.Settings.FreezeStatus = contestsmodel.FreezeStatusUnfrozen
	scored("dave", 0, submissionsmodel.Accepted, 50, 10)
	scored("dave", 0, submissionsmodel.Accepted, 100, 20)
	require.Contains(t, rows(f.scoreboard(t, false)), row{"dave", 3, 100})
}

func TestScoreboardRecomputesAfterEveryVerdict(t *testing.T) {
	f := newScoreboardFixture("alice")
	for _, tc := range []struct {
		state           submissionsmodel.State
		minute          int
		solved          bool
		failed, penalty int32
	}{
		{submissionsmodel.GotCE, 5, false, 0, 0}, {submissionsmodel.Saved, 6, false, 0, 0},
		{submissionsmodel.GotWA, 10, false, 1, 0}, {submissionsmodel.Disqualified, 15, false, 2, 0},
		{submissionsmodel.Accepted, 25, true, 2, 65}, {submissionsmodel.GotWA, 30, true, 2, 65},
	} {
		f.submit(t, "alice", 0, tc.state, time.Duration(tc.minute)*time.Minute)
		sb := f.scoreboard(t, false)
		require.Len(t, sb.Items, 1)
		require.Len(t, sb.Items[0].ProblemResults, 1)
		result := sb.Items[0].ProblemResults[0]
		require.Equal(t, tc.solved, result.Solved)
		require.Equal(t, tc.failed, result.FailedAttempts)
		require.Equal(t, tc.penalty, sb.Items[0].TotalPenalty)
		if tc.solved {
			require.NotNil(t, result.TimeMinutes)
			require.EqualValues(t, 25, *result.TimeMinutes)
		}
	}
}

func TestScoreboardFrozenAndLiveViews(t *testing.T) {
	f := newScoreboardFixture("alice", "bob", "charlie", "dave", "eve", "frank")
	for _, s := range []struct {
		user    string
		problem int
		state   submissionsmodel.State
		minute  int
	}{
		{"alice", 0, submissionsmodel.GotWA, 10}, {"alice", 0, submissionsmodel.Accepted, 15}, {"alice", 0, submissionsmodel.GotWA, 70},
		{"alice", 1, submissionsmodel.Accepted, 20},
		{"bob", 0, submissionsmodel.Accepted, 15}, {"bob", 1, submissionsmodel.GotWA, 20}, {"bob", 1, submissionsmodel.Accepted, 65},
		{"charlie", 0, submissionsmodel.GotWA, 10}, {"charlie", 0, submissionsmodel.GotWA, 70},
		{"dave", 0, submissionsmodel.GotWA, 70}, {"dave", 0, submissionsmodel.Accepted, 80},
		{"eve", 0, submissionsmodel.Accepted, 5}, {"eve", 0, submissionsmodel.GotWA, 12}, {"eve", 0, submissionsmodel.Accepted, 70}, {"eve", 0, submissionsmodel.GotWA, 75},
	} {
		f.submit(t, s.user, s.problem, s.state, time.Duration(s.minute)*time.Minute)
	}
	f.repo.contest.Settings.FreezeStatus = contestsmodel.FreezeStatusAuto
	frozen := f.scoreboard(t, false)
	require.True(t, frozen.IsFrozen)
	require.Equal(t, f.repo.contest.EndTime.Add(-time.Hour), *frozen.FreezeTime)
	require.Len(t, frozen.Items, 6)
	for i, expected := range []struct {
		name            string
		solved, penalty int32
	}{
		{"alice", 2, 55}, {"eve", 1, 5}, {"bob", 1, 15}, {"charlie", 0, 0}, {"dave", 0, 0}, {"frank", 0, 0},
	} {
		item := frozen.Items[i]
		require.Equal(t, expected.name, item.Username)
		require.Equal(t, expected.solved, item.ProblemsSolved)
		require.Equal(t, expected.penalty, item.TotalPenalty)
	}
	for _, tc := range []struct {
		user            string
		solved          bool
		failed, pending int32
	}{
		{"alice", true, 1, 0}, {"bob", true, 0, 0}, {"charlie", false, 1, 1}, {"dave", false, 0, 2}, {"eve", true, 0, 0},
	} {
		for _, item := range frozen.Items {
			if item.Username == tc.user {
				require.NotEmpty(t, item.ProblemResults)
				result := item.ProblemResults[0]
				require.Equal(t, tc.solved, result.Solved)
				require.Equal(t, tc.failed, result.FailedAttempts)
				require.Equal(t, tc.pending, result.PendingAttempts)
			}
		}
	}
	require.Empty(t, frozen.Items[5].ProblemResults)
	live := f.scoreboard(t, true)
	require.True(t, live.IsFrozen)
	require.Equal(t, "alice", live.Items[0].Username)
	require.Equal(t, "bob", live.Items[1].Username)
	require.EqualValues(t, 2, live.Items[1].ProblemsSolved)
	require.EqualValues(t, 100, live.Items[1].TotalPenalty)
	for _, item := range live.Items {
		for _, result := range item.ProblemResults {
			require.Zero(t, result.PendingAttempts)
		}
	}
	f.repo.contest.Settings.FreezeStatus = contestsmodel.FreezeStatusUnfrozen
	unfrozen := f.scoreboard(t, false)
	require.False(t, unfrozen.IsFrozen)
	require.Equal(t, live.Items, unfrozen.Items)
}

func TestScoreboardContestAndFreezeBoundaries(t *testing.T) {
	f := newScoreboardFixture("alice")
	f.repo.contest.Settings.FreezeStatus = contestsmodel.FreezeStatusAuto
	for _, s := range []struct {
		state  submissionsmodel.State
		offset time.Duration
	}{
		{submissionsmodel.Accepted, -time.Nanosecond}, {submissionsmodel.GotWA, 0}, {submissionsmodel.Accepted, time.Hour - time.Nanosecond},
		{submissionsmodel.GotWA, time.Hour}, {submissionsmodel.GotWA, time.Hour + time.Nanosecond},
		{submissionsmodel.GotCE, 70 * time.Minute}, {submissionsmodel.Saved, 75 * time.Minute},
		{submissionsmodel.GotWA, 2 * time.Hour}, {submissionsmodel.Accepted, 2*time.Hour + time.Nanosecond},
	} {
		f.submit(t, "alice", 0, s.state, s.offset)
	}
	for i, state := range []submissionsmodel.State{submissionsmodel.GotWA, submissionsmodel.GotTL, submissionsmodel.GotIL, submissionsmodel.GotML, submissionsmodel.GotRE, submissionsmodel.GotPE, submissionsmodel.Partial, submissionsmodel.GotOL} {
		f.submit(t, "alice", 1, state, time.Duration(i+1)*5*time.Minute)
	}
	// Before the freeze CE and Saved do not count; after it every attempt is pending; the contest end is exclusive.
	for _, sub := range []struct {
		state submissionsmodel.State
		at    time.Duration
	}{
		{submissionsmodel.GotCE, 30 * time.Minute}, {submissionsmodel.Saved, 35 * time.Minute},
		{submissionsmodel.GotCE, time.Hour}, {submissionsmodel.Saved, 75 * time.Minute},
		{submissionsmodel.Accepted, 2 * time.Hour}, {submissionsmodel.GotWA, 2*time.Hour + time.Nanosecond},
	} {
		f.submit(t, "alice", 1, sub.state, sub.at)
	}
	sb := f.scoreboard(t, false)
	require.Len(t, sb.Items, 1)
	require.EqualValues(t, 1, sb.Items[0].ProblemsSolved)
	require.EqualValues(t, 79, sb.Items[0].TotalPenalty)
	require.Len(t, sb.Items[0].ProblemResults, 2)
	a, b := sb.Items[0].ProblemResults[0], sb.Items[0].ProblemResults[1]
	require.True(t, a.Solved)
	require.EqualValues(t, 1, a.FailedAttempts)
	require.Zero(t, a.PendingAttempts)
	require.EqualValues(t, 59, *a.TimeMinutes)
	require.False(t, b.Solved)
	require.EqualValues(t, 8, b.FailedAttempts)
	require.EqualValues(t, 2, b.PendingAttempts)
	require.Zero(t, b.Penalty)
	live := f.scoreboard(t, true).Items[0]
	require.EqualValues(t, 1, live.ProblemsSolved)
	require.EqualValues(t, 79, live.TotalPenalty)
}

func TestScoreboardManualFreezeWithoutCutoff(t *testing.T) {
	f := newScoreboardFixture("alice")
	f.submit(t, "alice", 0, submissionsmodel.GotWA, 10*time.Minute)
	f.submit(t, "alice", 0, submissionsmodel.Accepted, 20*time.Minute)
	f.submit(t, "alice", 0, submissionsmodel.Saved, 25*time.Minute)
	f.submit(t, "alice", 0, submissionsmodel.GotCE, 30*time.Minute)
	f.repo.contest.Settings.FreezeStatus = contestsmodel.FreezeStatusFrozen
	f.repo.contest.Settings.FreezeDurationMinutes = nil
	sb := f.scoreboard(t, false)
	require.True(t, sb.IsFrozen)
	require.Nil(t, sb.FreezeTime)
	require.Len(t, sb.Items, 1)
	require.Zero(t, sb.Items[0].ProblemsSolved)
	require.Zero(t, sb.Items[0].TotalPenalty)
	require.Len(t, sb.Items[0].ProblemResults, 1)
	require.EqualValues(t, 4, sb.Items[0].ProblemResults[0].PendingAttempts)
	require.Zero(t, sb.Items[0].ProblemResults[0].FailedAttempts)
}

func TestScoreboardFreezeHidesAttempts(t *testing.T) {
	f := newScoreboardFixture("alice", "bob")
	f.submit(t, "alice", 0, submissionsmodel.GotWA, 10*time.Minute)
	f.submit(t, "alice", 0, submissionsmodel.Accepted, 70*time.Minute)
	f.submit(t, "bob", 0, submissionsmodel.Accepted, 70*time.Minute)
	f.repo.contest.Settings.FreezeStatus = contestsmodel.FreezeStatusAuto
	f.repo.contest.Settings.FreezeHidesAttempts = true
	sb := f.scoreboard(t, false)
	require.True(t, sb.IsFrozen)
	cells := map[string][]contestsmodel.ContestProblemResult{}
	for _, item := range sb.Items {
		cells[item.Username] = item.ProblemResults
	}
	require.Len(t, cells["alice"], 1)
	require.EqualValues(t, 1, cells["alice"][0].FailedAttempts)
	require.Zero(t, cells["alice"][0].PendingAttempts)
	require.Empty(t, cells["bob"], "attempts after the freeze leave no trace")
	require.EqualValues(t, 1, f.scoreboard(t, true).Items[0].ProblemsSolved)
}

func TestScoreboardPenaltyAndTieBreaks(t *testing.T) {
	f := newScoreboardFixture("alice", "bob", "charlie", "dave")
	f.submit(t, "alice", 0, submissionsmodel.GotWA, 3*time.Minute)
	f.submit(t, "alice", 0, submissionsmodel.Accepted, 5*time.Minute)
	f.submit(t, "bob", 0, submissionsmodel.Accepted, 25*time.Minute)
	sb := f.scoreboard(t, false)
	require.Len(t, sb.Items, 4)
	for i, name := range []string{"alice", "bob", "charlie", "dave"} {
		require.Equal(t, name, sb.Items[i].Username)
	}
	require.EqualValues(t, 25, sb.Items[0].TotalPenalty)
	require.EqualValues(t, 25, sb.Items[1].TotalPenalty)
	require.EqualValues(t, 20, sb.PenaltyPerAttempt)
	f.submit(t, "bob", 1, submissionsmodel.Accepted, 30*time.Minute)
	sb = f.scoreboard(t, false)
	require.Equal(t, "bob", sb.Items[0].Username)
	require.EqualValues(t, 2, sb.Items[0].ProblemsSolved)
	require.EqualValues(t, 55, sb.Items[0].TotalPenalty)
}

func TestScoreboardUserUpdateMatchesSnapshot(t *testing.T) {
	f := newScoreboardFixture("alice", "bob", "charlie", "idle")
	f.submit(t, "alice", 0, submissionsmodel.GotWA, 10*time.Minute)
	accepted := f.submit(t, "alice", 0, submissionsmodel.Accepted, 80*time.Minute)
	f.submit(t, "alice", 1, submissionsmodel.GotCE, 20*time.Minute)
	f.submit(t, "bob", 0, submissionsmodel.Saved, 70*time.Minute)
	f.submit(t, "charlie", 0, submissionsmodel.Accepted, -time.Minute)
	check := func() {
		t.Helper()
		for _, frozen := range []contestsmodel.FreezeStatus{contestsmodel.FreezeStatusUnfrozen, contestsmodel.FreezeStatusAuto, contestsmodel.FreezeStatusFrozen} {
			f.repo.contest.Settings.FreezeStatus = frozen
			for _, unfrozen := range []bool{false, true} {
				snapshot := f.scoreboard(t, unfrozen)
				for _, item := range snapshot.Items {
					update, err := f.uc.GetContestScoreboardUser(accessmodel.WithReadTime(context.Background(), f.repo.contest.EndTime.Add(-time.Nanosecond)), f.repo.contest.ID, item.UserID, unfrozen)
					require.NoError(t, err)
					require.Equal(t, snapshot.Problems, update.Problems)
					require.Equal(t, snapshot.IsFrozen, update.IsFrozen)
					require.Equal(t, snapshot.FreezeTime, update.FreezeTime)
					require.Equal(t, snapshot.PenaltyPerAttempt, update.PenaltyPerAttempt)
					require.Len(t, update.Items, 1)
					actual := update.Items[0]
					require.ElementsMatch(t, item.ProblemResults, actual.ProblemResults)
					// A single row cannot know its place; clients rank merged rows themselves.
					actual.ProblemResults, actual.Rank = item.ProblemResults, item.Rank
					require.Equal(t, item, actual)
				}
			}
		}
	}
	check()
	sub := f.repo.submissions[accepted]
	sub.State = submissionsmodel.Saved
	f.repo.submissions[accepted] = sub
	check()
	delete(f.repo.roles, f.users["alice"])
	update, err := f.uc.GetContestScoreboardUser(accessmodel.WithReadTime(context.Background(), f.repo.contest.EndTime.Add(-time.Nanosecond)), f.repo.contest.ID, f.users["alice"], false)
	require.NoError(t, err)
	require.Empty(t, update.Items)
}

func TestScoreboardHistoryErrors(t *testing.T) {
	f := newScoreboardFixture("alice")
	f.repo.contest.Settings.FreezeStatus = contestsmodel.FreezeStatusFrozen
	f.repo.historyErr = errors.New("history failed")
	result, err := f.uc.ProjectScoreboard(accessmodel.WithReadTime(context.Background(), f.repo.contest.EndTime.Add(-time.Nanosecond)), f.repo.contest.ID, false)
	require.ErrorIs(t, err, f.repo.historyErr)
	require.Nil(t, result)
	result, err = f.uc.GetContestScoreboardUser(accessmodel.WithReadTime(context.Background(), f.repo.contest.EndTime.Add(-time.Nanosecond)), f.repo.contest.ID, f.users["alice"], false)
	require.ErrorIs(t, err, f.repo.historyErr)
	require.Nil(t, result)
}
