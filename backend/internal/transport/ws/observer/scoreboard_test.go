package observer

import (
	"testing"
	"time"
	"uuid"

	accessmodel "github.com/brawler2011/gate/backend/internal/access/model"
	contestsmodel "github.com/brawler2011/gate/backend/internal/contests/model"
	submissionsmodel "github.com/brawler2011/gate/backend/internal/submissions/model"
	"github.com/stretchr/testify/require"
)

func TestScoreboardSignalRespectsFreezeVisibility(t *testing.T) {
	f := newWSFixture(t)
	f.publicSubmissions(contestsmodel.FreezeStatusFrozen)
	spectator := f.connect(t, f.path("submissions"))
	f.stub.change(func() { f.stub.role = accessmodel.ContestModerator })
	manager := f.connect(t, f.path("submissions"))

	// Post-freeze completion must notify managers (live view) without leaking to spectators.
	postFreeze := &submissionsmodel.SubmissionCompletedEvent{Id: uuid.New(), State: submissionsmodel.Accepted, SubmissionEventMeta: f.meta(uuid.New())}
	f.publish(t, submissionsmodel.SubmissionEventCompleted, postFreeze)

	hidden := readPayload(t, spectator)
	require.Equal(t, true, hidden["result_hidden"])
	require.NotContains(t, hidden, "state")
	require.InDelta(t, submissionsmodel.Accepted, readPayload(t, manager)["state"], 0)
	require.Equal(t, f.stub.contest.ID.String(), readPayload(t, manager)["contest_id"])

	// Next submission event reaches spectator directly with no intervening scoreboard signal.
	next := &submissionsmodel.SubmissionCompletedEvent{Id: uuid.New(), State: submissionsmodel.Accepted, SubmissionEventMeta: f.meta(uuid.New())}
	f.publish(t, submissionsmodel.SubmissionEventCompleted, next)
	require.Equal(t, next.Id.String(), readPayload(t, spectator)["id"])
	require.Equal(t, next.Id.String(), readPayload(t, manager)["id"])
	require.Equal(t, f.stub.contest.ID.String(), readPayload(t, manager)["contest_id"])

	// Post-freeze creation notifies spectators when attempts are visible, and stays silent when hidden.
	created := &submissionsmodel.SubmissionCreatedEvent{Id: uuid.New(), SubmissionEventMeta: f.meta(uuid.New())}
	f.publish(t, submissionsmodel.SubmissionEventCreated, created)
	require.Equal(t, created.Id.String(), readPayload(t, spectator)["id"])
	require.Equal(t, f.stub.contest.ID.String(), readPayload(t, spectator)["contest_id"])
	require.Equal(t, created.Id.String(), readPayload(t, manager)["id"])
	require.Equal(t, f.stub.contest.ID.String(), readPayload(t, manager)["contest_id"])

	f.stub.change(func() { f.stub.contest.Settings.FreezeHidesAttempts = true })
	hiddenCreated := &submissionsmodel.SubmissionCreatedEvent{Id: uuid.New(), SubmissionEventMeta: f.meta(uuid.New())}
	f.publish(t, submissionsmodel.SubmissionEventCreated, hiddenCreated)
	require.Equal(t, hiddenCreated.Id.String(), readPayload(t, spectator)["id"])
	require.Equal(t, hiddenCreated.Id.String(), readPayload(t, manager)["id"])

	// Pre-freeze completion judged during freeze still notifies spectators.
	freezeAt := time.Now().Add(-time.Minute)
	f.stub.change(func() { f.stub.contest.Settings.FreezeStartedAt = &freezeAt })
	preMeta := f.meta(uuid.New())
	preMeta.CreatedAt = freezeAt.Add(-time.Minute)
	preFreeze := &submissionsmodel.SubmissionCompletedEvent{Id: uuid.New(), State: submissionsmodel.Accepted, SubmissionEventMeta: preMeta}
	f.publish(t, submissionsmodel.SubmissionEventCompleted, preFreeze)
	require.Equal(t, preFreeze.Id.String(), readPayload(t, spectator)["id"])
	require.Equal(t, f.stub.contest.ID.String(), readPayload(t, spectator)["contest_id"])
}

func TestScoreboardSignalSkipsVirtualAndUnfrozenCreated(t *testing.T) {
	f := newWSFixture(t)
	f.publicSubmissions(contestsmodel.FreezeStatusUnfrozen)
	f.stub.change(func() { f.stub.role = accessmodel.ContestModerator })
	manager := f.connect(t, f.path("submissions"))

	// Unfrozen created event must not trigger a scoreboard signal.
	created := &submissionsmodel.SubmissionCreatedEvent{Id: uuid.New(), SubmissionEventMeta: f.meta(uuid.New())}
	f.publish(t, submissionsmodel.SubmissionEventCreated, created)
	require.Equal(t, created.Id.String(), readPayload(t, manager)["id"])

	// Virtual and upsolving completions must not trigger a scoreboard signal.
	virtualMeta := f.meta(uuid.New())
	virtualMeta.Kind = submissionsmodel.KindVirtual
	virtualDone := &submissionsmodel.SubmissionCompletedEvent{Id: uuid.New(), State: submissionsmodel.Accepted, SubmissionEventMeta: virtualMeta}
	f.publish(t, submissionsmodel.SubmissionEventCompleted, virtualDone)
	require.Equal(t, virtualDone.Id.String(), readPayload(t, manager)["id"])

	upsolvingMeta := f.meta(uuid.New())
	upsolvingMeta.Kind = submissionsmodel.KindUpsolving
	upsolvingDone := &submissionsmodel.SubmissionCompletedEvent{Id: uuid.New(), State: submissionsmodel.Accepted, SubmissionEventMeta: upsolvingMeta}
	f.publish(t, submissionsmodel.SubmissionEventCompleted, upsolvingDone)
	require.Equal(t, upsolvingDone.Id.String(), readPayload(t, manager)["id"])

	// Contest completion emits a scoreboard signal.
	done := &submissionsmodel.SubmissionCompletedEvent{Id: uuid.New(), State: submissionsmodel.Accepted, SubmissionEventMeta: f.meta(uuid.New())}
	f.publish(t, submissionsmodel.SubmissionEventCompleted, done)
	require.Equal(t, done.Id.String(), readPayload(t, manager)["id"])
	require.Equal(t, f.stub.contest.ID.String(), readPayload(t, manager)["contest_id"])
}

func TestMonitorAudienceDoesNotPublishModeratorOnlySubmissions(t *testing.T) {
	f := newWSFixture(t)
	f.stub.contest.Settings.FreezeStatus = contestsmodel.FreezeStatusUnfrozen
	conn := f.connect(t, f.path("submissions"))

	f.publish(t, submissionsmodel.SubmissionEventCompleted, &submissionsmodel.SubmissionCompletedEvent{
		Id: uuid.New(), State: submissionsmodel.Accepted, SubmissionEventMeta: f.meta(uuid.New()),
	})
	p := readPayload(t, conn)
	require.Equal(t, f.stub.contest.ID.String(), p["contest_id"])
	require.NotContains(t, p, "id")
	require.NotContains(t, p, "state")
}

func TestScoreboardInvalidationEmitsSignal(t *testing.T) {
	f := newWSFixture(t)
	f.publicSubmissions(contestsmodel.FreezeStatusUnfrozen)
	conn := f.connect(t, f.path("submissions"))

	f.observer.Invalidate("scoreboard:" + f.stub.contest.ID.String())
	p := readPayload(t, conn)
	require.Equal(t, f.stub.contest.ID.String(), p["contest_id"])

	// Contest phase changes reconnect subscribers so clients refetch contest times and standings.
	f.observer.Invalidate("phase:" + f.stub.contest.ID.String())
	requireClose(t, conn, 1013)
}
