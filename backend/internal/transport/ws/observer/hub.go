package observer

import (
	"context"
	"sync"
	"time"
	"uuid"

	"github.com/brawler2011/gate/backend/internal/access"
	m "github.com/brawler2011/gate/backend/internal/access/model"
	contestsmodel "github.com/brawler2011/gate/backend/internal/contests/model"
	submissionsmodel "github.com/brawler2011/gate/backend/internal/submissions/model"
)

type WrappedEvent struct {
	submissionMeta     *submissionsmodel.SubmissionEventMeta
	projectionContest  *contestsmodel.Contest
	projections        map[access.ContestAudience]*frames
	boardOnly          bool
	EventType          string
	scoreboardPublic   []byte
	scoreboardUnfrozen []byte
}

type Subscriber struct {
	*subscription
	filter *SubmissionsFilter
}

type Hub struct {
	contests     ContestReader
	scoreboard   Scoreboard
	scoreboardMu sync.Mutex
	boards       map[uuid.UUID]*trackedBoard
	subscribers  map[uuid.UUID]*Subscriber
	mu           sync.RWMutex
}

func NewHub(contests ContestReader, scoreboard Scoreboard) *Hub {
	return &Hub{
		contests: contests, scoreboard: scoreboard, boards: make(map[uuid.UUID]*trackedBoard),
		subscribers: make(map[uuid.UUID]*Subscriber),
	}
}

type submissionEvent interface {
	Metadata() submissionsmodel.SubmissionEventMeta
}

func (h *Hub) Handle(ctx context.Context, eventType string, event submissionEvent) error {
	ctx = m.WithReadTime(ctx, time.Now().UTC())
	wrapped := &WrappedEvent{EventType: eventType, submissionMeta: new(event.Metadata())}
	recipients := h.recipients(wrapped)
	if len(recipients) == 0 {
		return nil
	}
	if err := h.projectScoreboard(ctx, wrapped); err != nil {
		return err
	}
	if err := h.projectFrames(ctx, wrapped, event); err != nil {
		return err
	}
	wrapped.broadcast(recipients)

	return nil
}

func (h *Hub) hasSubscribers() bool {
	h.mu.RLock()
	defer h.mu.RUnlock()
	return len(h.subscribers) > 0
}

func (h *Hub) subscribe(filter *SubmissionsFilter) *Subscriber {
	h.mu.Lock()
	defer h.mu.Unlock()
	sub := &Subscriber{subscription: newSubscription(), filter: filter}
	h.subscribers[sub.id] = sub
	sub.detach = func() {
		h.mu.Lock()
		delete(h.subscribers, sub.id)
		h.mu.Unlock()
	}
	return sub
}

// closeAll makes every client reconnect and refetch its snapshot.
func (h *Hub) closeAll(reason string) {
	h.mu.Lock()
	subs := make([]*subscription, 0, len(h.subscribers))
	for _, sub := range h.subscribers {
		subs = append(subs, sub.subscription)
	}
	h.mu.Unlock()
	for _, sub := range subs {
		sub.close(reason, nil)
	}
}

// Fix the recipients before projection so only views needed by this event are built.
func (h *Hub) recipients(event *WrappedEvent) []*Subscriber {
	h.mu.RLock()
	defer h.mu.RUnlock()
	event.projections = make(map[access.ContestAudience]*frames, 4)
	recipients := make([]*Subscriber, 0, len(h.subscribers))
	for _, sub := range h.subscribers {
		f := sub.filter
		if !f.Matches(event) {
			continue
		}
		recipients = append(recipients, sub)
		event.projections[f.audience] = nil
		if f.owns(event.submissionMeta) {
			event.projections[access.AudienceOwn] = nil
		}
	}
	return recipients
}

func (f *SubmissionsFilter) owns(meta *submissionsmodel.SubmissionEventMeta) bool {
	return f.owner != nil && meta.UserId != nil && *f.owner == *meta.UserId
}

func (event *WrappedEvent) broadcast(recipients []*Subscriber) {
	for _, sub := range recipients {
		out := event.projections[sub.filter.audience]
		if sub.filter.owns(event.submissionMeta) {
			own := *out
			own.payload = event.projections[access.AudienceOwn].payload
			out = &own
		}
		if len(out.payload) == 0 && len(out.public) == 0 && len(out.live) == 0 {
			continue
		}
		if !sub.enqueue(out) {
			sub.close("event queue overflow", nil)
		}
	}
}
