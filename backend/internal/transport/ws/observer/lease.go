package observer

import (
	"context"

	"github.com/brawler2011/gate/backend/internal/access"
	m "github.com/brawler2011/gate/backend/internal/access/model"
	"github.com/brawler2011/gate/backend/internal/transport/middleware"
	"github.com/brawler2011/gate/backend/pkg"
)

func (s *Observer) admit(ctx context.Context, f *SubmissionsFilter, contestEvents bool, g *grant) error {
	if err := middleware.AuthenticationError(ctx); err != nil {
		return err
	}
	user := m.UserFromContext(ctx)
	f.viewer = user.Id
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
	a, err := access.Contest(ctx, s.access, *f.ContestId, m.ContestView)
	if err != nil {
		return err
	}
	if a.Actor.Role != user.Role {
		return pkg.ErrConflict
	}
	list := a.Can(m.ContestListSubmissions) || a.Can(m.ContestViewScoreboard)
	own := a.Can(m.ContestListOwnSubmissions)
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
	if a.Can(m.ContestManage) {
		f.audience = access.AudienceManagers
	}
	f.Topics = []string{contestTopic(*f.ContestId, f.audience)}
	if own && f.audience != access.AudienceManagers {
		f.Topics = append(f.Topics, ownTopic(*f.ContestId, user.Id))
	}
	f.board = scoreboardConfigurationAt(a.Facts.Contest, a.Facts.Now)
	return s.validate(ctx, g)
}
