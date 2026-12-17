package observer

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"time"

	"github.com/brawler2011/gate/backend/internal/access"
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

func (s *Observer) admit(ctx context.Context, f *SubmissionsFilter, contestEvents bool, g *grant) error {
	if err := middleware.AuthenticationError(ctx); err != nil {
		return err
	}
	user := accessmodel.UserFromContext(ctx)

	if f.ContestId == nil {
		if user.IsGuest() {
			return pkg.ErrUnauthenticated
		}
		if !user.IsAdmin() {
			return pkg.ErrForbidden
		}
		f.audience = access.AudienceManagers
		return s.validate(ctx, g)
	}
	a, err := access.Contest(ctx, s.access, *f.ContestId, accessmodel.ContestView)
	if err != nil {
		return err
	}
	if a.Actor.Role != user.Role {
		return pkg.ErrConflict
	}
	list := a.Can(accessmodel.ContestListSubmissions) || a.Can(accessmodel.ContestViewScoreboard)
	own := a.Can(accessmodel.ContestListOwnSubmissions)
	if !contestEvents && !list && !own {
		return pkg.ErrForbidden
	}
	if f.UserId != nil && *f.UserId != user.Id && !list {
		return pkg.ErrForbidden
	}
	f.audience = access.AudiencePublic
	if a.Participates() {
		f.audience = access.AudienceParticipants
	}
	if a.Can(accessmodel.ContestManage) {
		f.audience = access.AudienceManagers
	}
	if own && f.audience != access.AudienceManagers {
		f.owner = &user.Id
	}
	if !contestEvents {
		f.board = scoreboardConfigurationAt(a.Facts.Contest, a.Facts.Now)
	}
	return s.validate(ctx, g)
}

func (s *Observer) validate(ctx context.Context, grant *grant) error {
	if grant == nil {
		return pkg.ErrInternal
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

func writeEvent(conn websocketConnection, payload []byte) error {
	if err := conn.SetWriteDeadline(time.Now().Add(writeTimeout)); err != nil {
		return fmt.Errorf("set observer write deadline: %w", err)
	}
	if err := conn.WriteMessage(websocket.TextMessage, payload); err != nil {
		return fmt.Errorf("write observer event: %w", err)
	}
	return nil
}
