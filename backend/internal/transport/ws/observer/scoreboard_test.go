package observer

import (
	"testing"
	"uuid"

	accessmodel "github.com/brawler2011/gate/backend/internal/access/model"
	contestsmodel "github.com/brawler2011/gate/backend/internal/contests/model"
	submissionsmodel "github.com/brawler2011/gate/backend/internal/submissions/model"
	"github.com/stretchr/testify/require"
)

func TestScoreboardSignalOnContestCompletion(t *testing.T) {
	f := newWSFixture(t)
	f.publicSubmissions(contestsmodel.FreezeStatusFrozen)
	spectator := f.connect(t, f.path("submissions"))
	f.stub.change(func() { f.stub.role = accessmodel.ContestModerator })
	manager := f.connect(t, f.path("submissions"))

	event := &submissionsmodel.SubmissionCompletedEvent{Id: uuid.New(), State: submissionsmodel.Accepted, SubmissionEventMeta: f.meta(uuid.New())}
	f.publish(t, submissionsmodel.SubmissionEventCompleted, event)

	hidden := readPayload(t, spectator)
	require.Equal(t, true, hidden["result_hidden"])
	require.NotContains(t, hidden, "state")
	require.InDelta(t, submissionsmodel.Accepted, readPayload(t, manager)["state"], 0)

	signal := readPayload(t, spectator)
	require.Equal(t, f.stub.contest.ID.String(), signal["contest_id"])
	require.Equal(t, signal, readPayload(t, manager))

	// Both audiences continue receiving subsequent events cleanly.
	event.Id = uuid.New()
	f.publish(t, submissionsmodel.SubmissionEventCompleted, event)
	require.Equal(t, event.Id.String(), readPayload(t, spectator)["id"])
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

	// Frozen created event emits a scoreboard signal when attempts are visible.
	f.stub.change(func() { f.stub.contest.Settings.FreezeStatus = contestsmodel.FreezeStatusFrozen })
	frozenCreated := &submissionsmodel.SubmissionCreatedEvent{Id: uuid.New(), SubmissionEventMeta: f.meta(uuid.New())}
	f.publish(t, submissionsmodel.SubmissionEventCreated, frozenCreated)
	require.Equal(t, frozenCreated.Id.String(), readPayload(t, manager)["id"])
	require.Equal(t, f.stub.contest.ID.String(), readPayload(t, manager)["contest_id"])
}

func TestMonitorAudienceDoesNotPublishModeratorOnlySubmissions(t *testing.T) {
	f := newWSFixture(t)
	f.stub.contest.Settings.FreezeStatus = contestsmodel.FreezeStatusFrozen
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

	for _, target := range []string{"scoreboard:", "phase:"} {
		f.observer.Invalidate(target + f.stub.contest.ID.String())
		p := readPayload(t, conn)
		require.Equal(t, f.stub.contest.ID.String(), p["contest_id"])
	}
}
