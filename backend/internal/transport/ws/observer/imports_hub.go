package observer

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"sync"
	"uuid"

	observerv1 "github.com/brawler2011/gate/backend/contracts/observer/v1"
	"github.com/brawler2011/gate/backend/internal/access"
	problemsmodel "github.com/brawler2011/gate/backend/internal/problems/model"
	"github.com/brawler2011/gate/backend/pkg"
)

// ImportReader admits a subscriber to an import only if it may read it.
type ImportReader interface {
	GetImport(context.Context, uuid.UUID) (problemsmodel.ProblemImport, error)
}

type importSubscriber struct {
	*subscription
	importID uuid.UUID
}

// ImportsHub tells the page of an import that it changed.
type ImportsHub struct {
	subscribers map[uuid.UUID]*importSubscriber
	mu          sync.Mutex
}

func NewImportsHub() *ImportsHub {
	return &ImportsHub{subscribers: make(map[uuid.UUID]*importSubscriber)}
}

func (h *ImportsHub) publish(id uuid.UUID) error {
	payload, err := json.Marshal(observerv1.ProblemImportUpdatedMessage{EventType: problemsmodel.ProblemImportUpdated, Payload: &observerv1.MessageProblemImportUpdated{Id: id}})
	if err != nil {
		return fmt.Errorf("encode import event: %w", err)
	}
	event := &WrappedEvent{EventType: problemsmodel.ProblemImportUpdated, DTOPayload: payload}
	var overflow []*subscription
	h.mu.Lock()
	for key, sub := range h.subscribers {
		if sub.importID == id && !sub.enqueue(event) {
			delete(h.subscribers, key)
			overflow = append(overflow, sub.subscription)
		}
	}
	h.mu.Unlock()
	for _, sub := range overflow {
		sub.close("event queue overflow", nil)
	}
	return nil
}

func (h *ImportsHub) subscribe(id uuid.UUID) *importSubscriber {
	h.mu.Lock()
	defer h.mu.Unlock()
	sub := &importSubscriber{subscription: newSubscription(), importID: id}
	h.subscribers[sub.id] = sub
	sub.detach = func() {
		h.mu.Lock()
		delete(h.subscribers, sub.id)
		h.mu.Unlock()
	}
	return sub
}

func (h *ImportsHub) closeAll(reason string) {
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

func (s *Observer) HandleImports(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	values := r.URL.Query()["importId"]
	var id uuid.UUID
	var err error
	if len(values) == 1 {
		id, err = uuid.Parse(values[0])
	}
	if len(values) != 1 || err != nil || id == uuid.Nil() {
		subscriptionError(w, r, pkg.Wrap(pkg.ErrInvalid, err, "invalid importId"))
		return
	}
	user, err := s.sessionActor(ctx)
	if err == nil && user.IsGuest() {
		err = pkg.ErrUnauthenticated
	}
	if err == nil {
		_, err = s.imports.GetImport(ctx, id)
	}
	if err != nil {
		subscriptionError(w, r, err)
		return
	}
	sub := s.importsHub.subscribe(id)
	conn, err := s.upgrader.Upgrade(w, r, http.Header{"X-Request-ID": w.Header().Values("X-Request-ID")})
	if err != nil {
		sub.close("upgrade failed", err)
		slog.WarnContext(ctx, "upgrade import websocket", "error", err)
		return
	}
	sub.attach(conn)
	// An import stays its starter's, so only the session can lapse.
	sub.verify = func() error {
		current, err := s.sessionActor(ctx)
		if err == nil && current.Id != user.Id {
			err = pkg.ErrUnauthenticated
		}
		return err
	}
	defer s.watches.add(ctx, sub.subscription, user.Id, nil, access.WatchVersion{UserRole: user.Role})()
	sub.run(func(event *WrappedEvent) error {
		return writeEvent(sub.conn, event.DTOPayload)
	})
}
