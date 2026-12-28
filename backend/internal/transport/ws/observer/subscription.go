package observer

import (
	"errors"
	"net/http"
	"sync"
	"time"
	"uuid"

	"github.com/brawler2011/gate/backend/pkg"
	"github.com/brawler2011/gate/backend/pkg/logging"
	"github.com/gorilla/websocket"
)

const (
	eventQueueCapacity = 1000
	writeTimeout       = 10 * time.Second
	readLimit          = 1024
)

type websocketConnection interface {
	SetWriteDeadline(time.Time) error
	WriteMessage(int, []byte) error
	WriteControl(int, []byte, time.Time) error
	SetReadLimit(int64)
	ReadMessage() (int, []byte, error)
	Close() error
}

// Never close the queue: broadcast can race with connection cleanup.
type subscription struct {
	id        uuid.UUID
	conn      websocketConnection
	outbox    chan *frames
	done      chan struct{}
	closeOnce sync.Once
	queueMu   sync.Mutex

	// Detach must tolerate repeated calls and run outside the hub lock.
	detach func()
}

func newSubscription() *subscription {
	return &subscription{
		id:     uuid.New(),
		outbox: make(chan *frames, eventQueueCapacity),
		done:   make(chan struct{}),
	}
}

// attach binds the upgraded connection; subscribing before the handshake lets a client's snapshot miss no event.
func (s *subscription) attach(conn websocketConnection) {
	s.queueMu.Lock()
	defer s.queueMu.Unlock()
	s.conn = conn
	select {
	case <-s.done:
		_ = conn.Close()
	default:
	}
}

// Unregister before sending a close frame so reconnects cannot match a previous subscription.
func (s *subscription) unregister() {
	if s.detach != nil {
		s.detach()
	}
}

// enqueue and invalidation share a lock so a closed queue cannot be repopulated.
func (s *subscription) enqueue(event *frames) bool {
	s.queueMu.Lock()
	defer s.queueMu.Unlock()
	select {
	case <-s.done:
		return true
	default:
	}
	select {
	case s.outbox <- event:
		return true
	default:
		return false
	}
}
func (s *subscription) close(reason string, err error) {
	s.closeOnce.Do(func() {
		s.unregister()
		s.queueMu.Lock()
		close(s.done)
	drain:
		for {
			select {
			case <-s.outbox:
			default:
				break drain
			}
		}
		conn := s.conn
		s.queueMu.Unlock()
		if conn != nil {
			_ = conn.Close()
		}
		logging.Component("ws").Info("websocket disconnected", "id", s.id, "reason", reason, "error", err)
	})
}

func (s *subscription) startReadPump() <-chan struct{} {
	readDone := make(chan struct{})
	s.conn.SetReadLimit(readLimit)
	go func() {
		defer close(readDone)
		for {
			if _, _, err := s.conn.ReadMessage(); err != nil {
				s.close("read failed", err)
				return
			}
		}
	}()
	return readDone
}

func (s *subscription) run(g *grant) {
	readDone := s.startReadPump()
	defer func() {
		s.close("sender stopped", nil)
		<-readDone
	}()

	var expired <-chan time.Time
	if !g.expires.IsZero() {
		expired = time.After(time.Until(g.expires))
	}
	for {
		var event *frames
		var err error
		select {
		case <-s.done:
			return
		case err = <-g.revoked:
		case <-expired:
			err = pkg.ErrUnauthenticated
		case event = <-s.outbox:
			// A notice wins over data already waiting in the outbox.
			select {
			case <-s.done:
				return
			case err = <-g.revoked:
			case <-expired:
				err = pkg.ErrUnauthenticated
			default:
			}
		}
		if err != nil {
			code := websocket.CloseTryAgainLater
			if errors.Is(err, pkg.ErrUnauthenticated) {
				code = websocket.ClosePolicyViolation
			}
			s.unregister()
			_ = s.conn.WriteControl(websocket.CloseMessage, websocket.FormatCloseMessage(code, http.StatusText(pkg.HTTPStatus(pkg.CodeOf(err)))), time.Now().Add(timeToClose))
			s.close("access invalidated", err)
			return
		}
		for _, payload := range [...][]byte{event.payload, event.scoreboard} {
			if len(payload) == 0 {
				continue
			}
			if err := writeEvent(s.conn, payload); err != nil {
				s.close("write failed", err)
				return
			}
		}
	}
}
