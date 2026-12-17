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
	rows      int
	snapshots atomic.Int32
}

func (s *scoreboardStub) LoadScoreboard(_ context.Context, contest contestsmodel.Contest, user *uuid.UUID) (contestsmodel.ScoreboardProjection, error) {
	var id uuid.UUID
	if user == nil {
		s.snapshots.Add(1)
	} else {
		s.rows++
		id = *user
	}
	frozen := contest.IsFrozenAt(time.Now())
	return func(unfrozen bool) *contestsmodel.ScoreboardResponse {
		var count int32
		if !frozen || unfrozen {
			count = 1
		}
		return &contestsmodel.ScoreboardResponse{ContestID: contest.ID, IsFrozen: frozen,
			Problems: []contestsmodel.ScoreboardProblemHeader{}, Items: []contestsmodel.ScoreboardItem{{UserID: id, Username: "alice",
				ProblemsSolved: count, ProblemResults: []contestsmodel.ContestProblemResult{}}}}
	}, nil
}

func TestFrozenScoreboardSharedAcrossAudiences(t *testing.T) {
	f := newWSFixture(t)
	f.publicSubmissions(contestsmodel.FreezeStatusFrozen)
	source := &scoreboardStub{}
	f.hub.scoreboard = source
	spectator := f.connect(t, f.path("submissions"))
	f.stub.change(func() { f.stub.role = accessmodel.ContestModerator })
	manager := f.connect(t, f.path("submissions"))
	event := &submissionsmodel.SubmissionCompletedEvent{Id: uuid.New(), State: submissionsmodel.Accepted, SubmissionEventMeta: f.meta(uuid.New())}
	f.publish(t, submissionsmodel.SubmissionEventCompleted, event)
	require.Equal(t, 1, source.rows)
	require.Zero(t, source.snapshots.Load())

	hidden := readPayload(t, spectator)
	require.Equal(t, true, hidden["result_hidden"])
	require.NotContains(t, hidden, "state")
	require.InDelta(t, submissionsmodel.Accepted, readPayload(t, manager)["state"], 0)
	public := readPayload(t, spectator)
	require.Equal(t, public, readPayload(t, manager))
	require.Equal(t, false, public["unfrozen"])
	require.InDelta(t, 0, public["scoreboard"].(map[string]any)["items"].([]any)[0].(map[string]any)["problems_solved"], 0)
	live := readPayload(t, manager)
	require.Equal(t, true, live["unfrozen"])
	require.InDelta(t, 1, live["scoreboard"].(map[string]any)["items"].([]any)[0].(map[string]any)["problems_solved"], 0)

	// The spectator must receive the next verdict without an intervening live row.
	event.Id = uuid.New()
	f.publish(t, submissionsmodel.SubmissionEventCompleted, event)
	require.Equal(t, event.Id.String(), readPayload(t, spectator)["id"])
}

func TestFinishPublishesFinalSnapshotWithoutJudgeEvent(t *testing.T) {
	for _, status := range []string{"frozen", "unfrozen"} {
		t.Run(status, func(t *testing.T) {
			f := newWSFixture(t)
			end := time.Now().Add(300 * time.Millisecond)
			f.stub.contest.EndTime = &end
			f.publicSubmissions(contestsmodel.FreezeStatus(status))

			source := &scoreboardStub{}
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
	source := &scoreboardStub{}
	f.hub.scoreboard = source
	conn := f.connect(t, f.path("submissions"))
	f.publish(t, submissionsmodel.SubmissionEventCompleted, &submissionsmodel.SubmissionCompletedEvent{Id: uuid.New(), State: 200, SubmissionEventMeta: f.meta(uuid.New())})
	p := readPayload(t, conn)
	require.Contains(t, p, "scoreboard")
	require.NotContains(t, p, "id")
	require.NotContains(t, p, "state")
}

func TestScoreboardInvalidationForcesReplace(t *testing.T) {
	f := newWSFixture(t)
	f.publicSubmissions(contestsmodel.FreezeStatusUnfrozen)
	source := &scoreboardStub{}
	f.hub.scoreboard = source
	conn := f.connect(t, f.path("submissions"))

	f.observer.Invalidate("scoreboard:" + f.stub.contest.ID.String())
	p := readPayload(t, conn)
	require.Equal(t, true, p["replace"])
	require.Equal(t, int32(1), source.snapshots.Load())
}
