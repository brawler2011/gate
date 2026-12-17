package observer

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"
	"uuid"

	accessmodel "github.com/brawler2011/gate/backend/internal/access/model"
	contestsmodel "github.com/brawler2011/gate/backend/internal/contests/model"
	submissionsmodel "github.com/brawler2011/gate/backend/internal/submissions/model"
	"github.com/stretchr/testify/require"
)

type scoreboardStub struct {
	*accessStub
	rows      int
	snapshots atomic.Int32
}

func (s *scoreboardStub) result(userID uuid.UUID, unfrozen bool) *contestsmodel.ScoreboardResponse {
	contest, _ := s.GetContest(context.Background(), s.contest.ID)
	solved := !contest.IsFrozenAt(time.Now()) || unfrozen
	var count int32
	if solved {
		count = 1
	}
	return &contestsmodel.ScoreboardResponse{ContestID: contest.ID, IsFrozen: contest.IsFrozenAt(time.Now()),
		Problems: []contestsmodel.ScoreboardProblemHeader{}, Items: []contestsmodel.ScoreboardItem{{UserID: userID, Username: "alice",
			ProblemsSolved: count, ProblemResults: []contestsmodel.ContestProblemResult{}}}}
}

func (s *scoreboardStub) GetContestScoreboardUser(_ context.Context, _, userID uuid.UUID, unfrozen bool) (*contestsmodel.ScoreboardResponse, error) {
	s.rows++
	return s.result(userID, unfrozen), nil
}

func (s *scoreboardStub) ProjectScoreboard(_ context.Context, _ uuid.UUID, unfrozen bool) (*contestsmodel.ScoreboardResponse, error) {
	s.snapshots.Add(1)
	return s.result(uuid.Nil(), unfrozen), nil
}

func TestScoreboardProjectionIsSharedAcrossSpectators(t *testing.T) {
	for _, status := range []contestsmodel.FreezeStatus{contestsmodel.FreezeStatusAuto, contestsmodel.FreezeStatusFrozen} {
		t.Run(string(status), func(t *testing.T) {
			f := newWSFixture(t)
			f.publicSubmissions(status)
			source := &scoreboardStub{accessStub: f.stub}
			f.hub.scoreboard = source
			first := f.connect(t, f.path("submissions"))
			second := f.connect(t, f.path("submissions"))
			f.publish(t, submissionsmodel.SubmissionEventCompleted, &submissionsmodel.SubmissionCompletedEvent{Id: uuid.New(), SubmissionEventMeta: f.meta(uuid.New())})
			require.Equal(t, readPayload(t, first), readPayload(t, second))
			board := readPayload(t, first)
			require.Contains(t, board, "scoreboard")
			require.Equal(t, board, readPayload(t, second))
			expected := 1
			if status == contestsmodel.FreezeStatusFrozen {
				expected = 2
			}
			require.Equal(t, expected, source.rows)
			require.Zero(t, source.snapshots.Load())
		})
	}
}

func TestFrozenScoreboardFramesByAudience(t *testing.T) {
	for _, manager := range []bool{false, true} {
		t.Run(map[bool]string{false: "spectator", true: "manager"}[manager], func(t *testing.T) {
			f := newWSFixture(t)
			if manager {
				f.stub.role = accessmodel.ContestModerator
			}
			f.publicSubmissions(contestsmodel.FreezeStatusFrozen)
			source := &scoreboardStub{accessStub: f.stub}
			f.hub.scoreboard = source
			conn := f.connect(t, f.path("submissions"))
			f.publish(t, submissionsmodel.SubmissionEventCompleted, &submissionsmodel.SubmissionCompletedEvent{Id: uuid.New(), State: submissionsmodel.Accepted, SubmissionEventMeta: f.meta(uuid.New())})
			raw := readPayload(t, conn)
			if manager {
				require.InDelta(t, submissionsmodel.Accepted, raw["state"], 0)
			} else {
				require.Equal(t, true, raw["result_hidden"])
				require.NotContains(t, raw, "state")
			}
			public := readPayload(t, conn)
			require.Equal(t, false, public["unfrozen"])
			sb := public["scoreboard"].(map[string]any)
			require.InDelta(t, 0, sb["items"].([]any)[0].(map[string]any)["problems_solved"], 0)
			if manager {
				live := readPayload(t, conn)
				require.Equal(t, true, live["unfrozen"])
				require.InDelta(t, 1, live["scoreboard"].(map[string]any)["items"].([]any)[0].(map[string]any)["problems_solved"], 0)
			}
		})
	}
}

func TestFinishPublishesFinalSnapshotWithoutJudgeEvent(t *testing.T) {
	for _, status := range []string{"frozen", "unfrozen"} {
		t.Run(status, func(t *testing.T) {
			f := newWSFixture(t)
			end := time.Now().Add(300 * time.Millisecond)
			f.stub.contest.EndTime = &end
			f.publicSubmissions(contestsmodel.FreezeStatus(status))

			source := &scoreboardStub{accessStub: f.stub}
			f.hub.scoreboard = source
			conn := f.connect(t, f.path("submissions"))
			other := f.connect(t, f.path("submissions"))
			f.stub.change(func() { f.stub.permissionErr = errors.New("no per-viewer reads") })
			p := readPayload(t, conn)
			require.Equal(t, true, p["replace"])
			sb := p["scoreboard"].(map[string]any)
			require.Equal(t, false, sb["is_frozen"])
			require.InDelta(t, 1, sb["items"].([]any)[0].(map[string]any)["problems_solved"], 0)
			require.Equal(t, p, readPayload(t, other))
			require.Equal(t, int32(1), source.snapshots.Load())
			f.publish(t, submissionsmodel.SubmissionEventCompleted, &submissionsmodel.SubmissionCompletedEvent{Id: uuid.New(), State: 200, SubmissionEventMeta: f.meta(uuid.New())})
			require.InDelta(t, 200, readPayload(t, conn)["state"], 0)
		})
	}
}

func TestMonitorAudienceDoesNotPublishModeratorOnlySubmissions(t *testing.T) {
	f := newWSFixture(t)

	f.stub.contest.Settings.FreezeStatus = contestsmodel.FreezeStatusFrozen
	source := &scoreboardStub{accessStub: f.stub}
	f.hub.scoreboard = source
	conn := f.connect(t, f.path("submissions"))
	f.publish(t, submissionsmodel.SubmissionEventCompleted, &submissionsmodel.SubmissionCompletedEvent{Id: uuid.New(), State: 200, SubmissionEventMeta: f.meta(uuid.New())})
	p := readPayload(t, conn)
	require.Contains(t, p, "scoreboard")
	require.NotContains(t, p, "id")
	require.NotContains(t, p, "state")
}
