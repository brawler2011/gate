package observer

import (
	"context"
	"sync"
	"time"
	"uuid"

	m "github.com/brawler2011/gate/backend/internal/access/model"
	contestsmodel "github.com/brawler2011/gate/backend/internal/contests/model"

	submissionsmodel "github.com/brawler2011/gate/backend/internal/submissions/model"
)

type WrappedEvent struct {
	submissionMeta          *submissionsmodel.SubmissionEventMeta
	projectionContest       *contestsmodel.Contest
	topics                  map[string]topicProjection
	configuration           string
	EventType               string
	RawEvent                any
	DTOPayload              []byte
	scoreboardPublic        []byte
	scoreboardUnfrozen      []byte
	scoreboardConfiguration string
}

type Subscriber struct {
	*subscription
	filter *SubmissionsFilter
}

type Hub struct {
	contests                 ContestReader
	scoreboard               Scoreboard
	scoreboardMu             sync.Mutex
	scoreboardConfigurations map[uuid.UUID]string
	scoreboardReferences     map[uuid.UUID]int
	finalSnapshots           map[uuid.UUID]finalSnapshot
	subscribers              map[uuid.UUID]*Subscriber
	mu                       sync.RWMutex
}

func NewHub(contests ContestReader, scoreboard Scoreboard) *Hub {
	return &Hub{
		contests: contests, scoreboard: scoreboard, finalSnapshots: make(map[uuid.UUID]finalSnapshot), scoreboardConfigurations: make(map[uuid.UUID]string), scoreboardReferences: make(map[uuid.UUID]int),
		subscribers: make(map[uuid.UUID]*Subscriber),
	}
}

type submissionEvent interface {
	Metadata() submissionsmodel.SubmissionEventMeta
}

func (h *Hub) Handle(ctx context.Context, eventType string, event submissionEvent) error {
	ctx = m.WithReadTime(ctx, time.Now().UTC())
	// Only routing metadata and the projected frames belong in the subscriber queue.
	wrapped := &WrappedEvent{EventType: eventType, submissionMeta: new(event.Metadata())}
	if err := h.projectScoreboard(ctx, wrapped); err != nil {
		return err
	}
	if err := h.projectTopics(ctx, wrapped, event); err != nil {
		return err
	}
	h.broadcast(wrapped)

	return nil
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

func (h *Hub) broadcast(event *WrappedEvent) {
	var overflow []*subscription
	h.mu.Lock()
	for id, sub := range h.subscribers {
		if sub.filter.Matches(event) {
			if !sub.enqueue(scopeEvent(event, sub.filter.Topics)) {
				delete(h.subscribers, id)
				overflow = append(overflow, sub.subscription)
			}
		}
	}
	h.mu.Unlock()

	for _, sub := range overflow {
		sub.close("event queue overflow", nil)
	}
}
