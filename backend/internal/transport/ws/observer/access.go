package observer

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"time"
	"uuid"

	"github.com/brawler2011/gate/backend/internal/access"
	accessmodel "github.com/brawler2011/gate/backend/internal/access/model"
	identitymodel "github.com/brawler2011/gate/backend/internal/identity/model"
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

func (s *Observer) loadContestAccess(ctx context.Context, contestID uuid.UUID) (access.ContestAccess, accessmodel.User, error) {
	if err := middleware.AuthenticationError(ctx); err != nil {
		return access.ContestAccess{}, accessmodel.User{}, err
	}
	user := accessmodel.UserFromContext(ctx)
	a, err := access.Contest(ctx, s.access, contestID, accessmodel.ContestView)
	if err != nil {
		return access.ContestAccess{}, accessmodel.User{}, err
	}
	if a.Actor.Role != user.Role {
		return access.ContestAccess{}, accessmodel.User{}, pkg.ErrConflict
	}
	return a, user, nil
}

func contestAudience(a access.ContestAccess) access.ContestAudience {
	if a.Actor.OrganizationKey != nil || a.Can(accessmodel.ContestManage) {
		return access.AudienceManagers
	}
	if a.Participates() {
		return access.AudienceParticipants
	}
	return access.AudiencePublic
}

func requireAPIKeyScope(ctx context.Context, scope identitymodel.APIKeyScope) error {
	key, ok := middleware.GetAPIKey(ctx)
	if !ok {
		return nil
	}
	if !key.HasScope(scope) {
		return pkg.Wrap(pkg.ErrForbidden, nil, fmt.Sprintf("API key is missing required scope %q", scope))
	}
	return nil
}

func (s *Observer) admitSubmissions(ctx context.Context, f *SubmissionsFilter, g *grant) error {
	if err := requireAPIKeyScope(ctx, identitymodel.APIKeyScopeSubmissionsRead); err != nil {
		return err
	}
	if f.ContestId == nil {
		if err := middleware.AuthenticationError(ctx); err != nil {
			return err
		}
		user := accessmodel.UserFromContext(ctx)
		if user.IsGuest() {
			return pkg.ErrUnauthenticated
		}
		if !user.IsAdmin() {
			return pkg.ErrForbidden
		}
		f.audience = access.AudienceManagers
		return s.validate(ctx, g)
	}
	a, user, err := s.loadContestAccess(ctx, *f.ContestId)
	if err != nil {
		return err
	}
	list := a.Can(accessmodel.ContestListSubmissions) || a.Can(accessmodel.ContestViewScoreboard)
	own := a.Can(accessmodel.ContestListOwnSubmissions)
	if !list && !own {
		return pkg.ErrForbidden
	}
	if f.UserId != nil && *f.UserId != user.Id && !list {
		return pkg.ErrForbidden
	}
	f.audience = contestAudience(a)
	if own && f.audience != access.AudienceManagers {
		f.owner = &user.Id
	}
	return s.validate(ctx, g)
}

func (s *Observer) admitContest(ctx context.Context, f *ContestFilter, g *grant) error {
	if err := requireAPIKeyScope(ctx, identitymodel.APIKeyScopeContestsRead); err != nil {
		return err
	}
	a, user, err := s.loadContestAccess(ctx, f.ContestId)
	if err != nil {
		return err
	}
	f.audience = contestAudience(a)
	if a.Can(accessmodel.ContestListOwnSubmissions) && f.audience != access.AudienceManagers {
		f.owner = &user.Id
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
	if key, ok := middleware.GetAPIKey(ctx); ok {
		if s.apiKeys == nil {
			return pkg.ErrUnauthenticated
		}
		user, expires, err := s.apiKeys.ValidateAPIKey(ctx, key.ID)
		if err != nil {
			return err
		}
		if user.Id != actor.Id || user.Role != actor.Role || !sameOrganizationKey(user.OrganizationKey, actor.OrganizationKey) {
			return pkg.ErrUnauthenticated
		}
		grant.expires = expires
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

func sameOrganizationKey(a, b *accessmodel.OrganizationKey) bool {
	if a == nil || b == nil {
		return a == b
	}
	return *a == *b
}
