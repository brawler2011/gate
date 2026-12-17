package observer

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"time"

	accessmodel "github.com/brawler2011/gate/backend/internal/access/model"
	"github.com/brawler2011/gate/backend/internal/transport/middleware"
	"github.com/brawler2011/gate/backend/pkg"
	"github.com/gorilla/websocket"
)

// subscriptionError answers a rejected upgrade like any API error; a hidden resource reads as forbidden.
func subscriptionError(w http.ResponseWriter, r *http.Request, err error) {
	if errors.Is(err, pkg.ErrNotFound) {
		err = pkg.Wrap(pkg.ErrForbidden, err, "")
	}
	middleware.ResponseErrorHandler(slog.Default())(r.Context(), w, r, err)
}

func (s *Observer) validate(ctx context.Context, grant *grant) error {
	if grant == nil {
		return pkg.ErrInternal
	}
	if err := middleware.AuthenticationError(ctx); err != nil {
		return err
	}
	actor := accessmodel.UserFromContext(ctx)
	if actor.IsGuest() {
		return nil
	}
	session, err := middleware.GetSession(ctx)
	if err != nil {
		return err
	}
	user, expires, err := s.sessions.ValidateSession(ctx, session.ID)
	if err != nil {
		return err
	}
	if user.Id != actor.Id || user.Role != actor.Role {
		return pkg.ErrUnauthenticated
	}
	grant.expires = expires
	return nil
}

func closeVerification(conn eventConnection, err error) error {
	code := websocket.CloseInternalServerErr
	switch {
	case errors.Is(err, pkg.ErrForbidden) || errors.Is(err, pkg.ErrNotFound) || errors.Is(err, pkg.ErrUnauthenticated):
		code = websocket.ClosePolicyViolation
	case errors.Is(err, pkg.ErrConflict):
		// Access or topic configuration changed under the subscription; resubscribing resolves it.
		code = websocket.CloseTryAgainLater
	}
	_ = conn.WriteControl(websocket.CloseMessage, websocket.FormatCloseMessage(code, http.StatusText(pkg.HTTPStatus(pkg.CodeOf(err)))), time.Now().Add(timeToClose))
	return err
}

func (s *Observer) sendSubmission(filter *SubmissionsFilter, event *WrappedEvent, conn eventConnection) error {
	meta := event.submissionMeta
	if meta == nil {
		return closeVerification(conn, pkg.ErrInternal)
	}
	if meta.ContestId == nil {
		return writeEvent(conn, event.DTOPayload)
	}
	audience, viewer := filter.audience, filter.viewer
	p := event.topics[contestTopic(*meta.ContestId, audience)]
	if own, ok := event.topics[ownTopic(*meta.ContestId, viewer)]; ok && audience != "managers" {
		p.submissions = own.submissions
	}
	for _, payload := range append(p.submissions, p.scoreboard...) {
		if err := writeEvent(conn, payload); err != nil {
			return err
		}
	}
	return nil
}

func (s *Observer) sendContest(filter *SubmissionsFilter, event *WrappedEvent, conn eventConnection) error {
	p, ok := event.topics[contestTopic(*filter.ContestId, filter.audience)]
	if !ok {
		p = event.topics[ownTopic(*filter.ContestId, filter.viewer)]
	}
	for _, payload := range p.submissions {
		if err := writeEvent(conn, payload); err != nil {
			return err
		}
	}
	return nil
}

func writeEvent(conn eventConnection, payload []byte) error {
	if err := conn.SetWriteDeadline(time.Now().Add(writeTimeout)); err != nil {
		return fmt.Errorf("set observer write deadline: %w", err)
	}
	if err := conn.WriteMessage(websocket.TextMessage, payload); err != nil {
		return fmt.Errorf("write observer event: %w", err)
	}
	return nil
}
