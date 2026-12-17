package observer

import (
	"sync"
	"uuid"

	"github.com/brawler2011/gate/backend/internal/access"
	contestsmodel "github.com/brawler2011/gate/backend/internal/contests/model"
	"github.com/brawler2011/gate/backend/pkg"
)

type ContestSubscriber struct {
	*subscription
	filter *SubmissionsFilter
}

type ContestsHub struct {
	subscribers map[uuid.UUID]*ContestSubscriber
	mu          sync.RWMutex
}

func NewContestsHub() *ContestsHub {
	return &ContestsHub{subscribers: make(map[uuid.UUID]*ContestSubscriber)}
}

func (h *ContestsHub) publish(eventType string, event any) error {
	clientPayload, err := ContestEnvelopeDTO(eventType, event)
	if err != nil {
		return err
	}
	var contest uuid.UUID
	var author *uuid.UUID
	switch e := event.(type) {
	case *contestsmodel.ContestAnnouncementCreatedEvent:
		contest = e.ContestID
	case *contestsmodel.ContestAnnouncementDeletedEvent:
		contest = e.ContestID
	case *contestsmodel.ContestClarificationCreatedEvent:
		contest, author = e.ContestID, &e.UserID
	case *contestsmodel.ContestClarificationAnsweredEvent:
		contest, author = e.ContestID, &e.UserID
	default:
		return pkg.ErrInvalid
	}
	h.broadcast(contest, author, &frames{payload: clientPayload})
	return nil
}

func (h *ContestsHub) hasSubscribers() bool {
	h.mu.RLock()
	defer h.mu.RUnlock()
	return len(h.subscribers) > 0
}

func (h *ContestsHub) subscribe(filter *SubmissionsFilter) *ContestSubscriber {
	h.mu.Lock()
	defer h.mu.Unlock()
	sub := &ContestSubscriber{subscription: newSubscription(), filter: filter}
	h.subscribers[sub.id] = sub
	sub.detach = func() {
		h.mu.Lock()
		delete(h.subscribers, sub.id)
		h.mu.Unlock()
	}
	return sub
}

func (h *ContestsHub) closeAll(reason string) {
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

func (h *ContestsHub) broadcast(contest uuid.UUID, author *uuid.UUID, event *frames) {
	var overflow []*subscription
	h.mu.Lock()
	for id, sub := range h.subscribers {
		f := sub.filter
		if *f.ContestId != contest {
			continue
		}
		if author != nil && f.audience != access.AudienceManagers && (f.owner == nil || *f.owner != *author) {
			continue
		}
		if !sub.enqueue(event) {
			delete(h.subscribers, id)
			overflow = append(overflow, sub.subscription)
		}
	}
	h.mu.Unlock()

	for _, sub := range overflow {
		sub.close("event queue overflow", nil)
	}
}
