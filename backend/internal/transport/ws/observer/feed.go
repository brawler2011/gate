package observer

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"uuid"

	contestsmodel "github.com/brawler2011/gate/backend/internal/contests/model"
	eventdata "github.com/brawler2011/gate/backend/internal/events"
	problemsmodel "github.com/brawler2011/gate/backend/internal/problems/model"
	sm "github.com/brawler2011/gate/backend/internal/submissions/model"
	"github.com/brawler2011/gate/backend/pkg"
	"github.com/brawler2011/gate/backend/pkg/logging"
)

// Records reads the rows that notices name.
type Records interface {
	GetSubmission(ctx context.Context, id uuid.UUID) (sm.Submission, error)
	GetAnnouncementByID(ctx context.Context, id uuid.UUID) (*contestsmodel.ContestAnnouncement, error)
	GetClarificationByID(ctx context.Context, id uuid.UUID) (*contestsmodel.ContestClarification, error)
}

// Feed turns change notices into hub events by reading the current rows.
type Feed struct {
	Hub      *Hub
	Contests *ContestsHub
	Imports  *ImportsHub
	Records  Records
}

// Resync makes every client reconnect and refetch its snapshot.
func (f *Feed) Resync() {
	f.Hub.closeAll("resync")
	f.Contests.closeAll("resync")
	f.Imports.closeAll("resync")
}

func (f *Feed) Handle(ctx context.Context, payload string) {
	var notice eventdata.Notice
	if err := json.Unmarshal([]byte(payload), &notice); err != nil {
		logging.Component("ws").ErrorContext(ctx, "decode notice", "error", err)
		return
	}
	err := f.deliver(ctx, notice)
	// The row was deleted after the notice.
	if errors.Is(err, pkg.ErrNotFound) {
		return
	}
	if err != nil {
		logging.Component("ws").ErrorContext(ctx, "deliver notice", "type", notice.Type, "id", notice.ID, "error", err)
		f.Resync()
	}
}

func (f *Feed) deliver(ctx context.Context, n eventdata.Notice) error {
	switch n.Type {
	case problemsmodel.ProblemImportUpdated:
		return f.Imports.publish(n.ID)
	case contestsmodel.ContestEventAnnouncementCreated:
		if !f.Contests.hasSubscribers() {
			return nil
		}
		a, err := f.Records.GetAnnouncementByID(ctx, n.ID)
		if err != nil {
			return err
		}
		return f.Contests.publish(n.Type, new(a.CreatedEvent()))
	case contestsmodel.ContestEventAnnouncementDeleted:
		if n.ContestID == nil {
			return fmt.Errorf("deleted announcement %s has no contest", n.ID)
		}
		return f.Contests.publish(n.Type, &contestsmodel.ContestAnnouncementDeletedEvent{ID: n.ID, ContestID: *n.ContestID})
	case contestsmodel.ContestEventClarificationCreated, contestsmodel.ContestEventClarificationAnswered:
		if !f.Contests.hasSubscribers() {
			return nil
		}
		c, err := f.Records.GetClarificationByID(ctx, n.ID)
		if err != nil {
			return err
		}
		if n.Type == contestsmodel.ContestEventClarificationCreated {
			return f.Contests.publish(n.Type, new(c.CreatedEvent()))
		}
		return f.Contests.publish(n.Type, new(c.AnsweredEvent()))
	case sm.SubmissionEventCreated, sm.SubmissionEventQueued, sm.SubmissionEventCompilingStarted,
		sm.SubmissionEventTestingStarted, sm.SubmissionEventTestStarted, sm.SubmissionEventCompleted:
		if !f.Hub.hasSubscribers() {
			return nil
		}
		s, err := f.Records.GetSubmission(ctx, n.ID)
		if err != nil {
			return err
		}
		// A late progress notice of a finished attempt would otherwise carry the final revision and never clear.
		if n.Type != sm.SubmissionEventCreated && n.Type != sm.SubmissionEventCompleted && s.State != sm.Saved {
			return nil
		}
		switch n.Type {
		case sm.SubmissionEventCreated:
			return f.Hub.Handle(ctx, n.Type, new(s.CreatedEvent()))
		case sm.SubmissionEventCompleted:
			return f.Hub.Handle(ctx, n.Type, new(s.CompletedEvent()))
		case sm.SubmissionEventTestStarted:
			return f.Hub.Handle(ctx, n.Type, &sm.SubmissionTestStartedEvent{SubmissionEventMeta: s.EventMeta(), Id: s.ID, Number: n.Number})
		default:
			return f.Hub.Handle(ctx, n.Type, &sm.SubmissionProgressEvent{SubmissionEventMeta: s.EventMeta(), Id: s.ID})
		}
	default:
		return fmt.Errorf("unknown notice type %q", n.Type)
	}
}
