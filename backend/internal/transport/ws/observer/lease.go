package observer

import (
	"context"
	"time"
	"uuid"

	"github.com/brawler2011/gate/backend/internal/access"
	m "github.com/brawler2011/gate/backend/internal/access/model"
	"github.com/brawler2011/gate/backend/pkg"
)

type leaseState struct {
	viewer        uuid.UUID
	audience      access.ContestAudience
	shared, own   bool
	configuration topicConfig
	version       access.WatchVersion
	next          time.Time
}

func (s *Observer) readLease(ctx context.Context, f *SubmissionsFilter, contestEvents bool) (leaseState, error) {
	user, a, err := s.currentAccess(ctx, f)
	if err != nil {
		return leaseState{}, err
	}
	state := leaseState{viewer: user.Id, version: access.WatchVersion{UserRole: user.Role}}
	if a == nil {
		return state, nil
	}
	if a.Actor.Role != user.Role {
		return leaseState{}, pkg.ErrConflict
	}
	if !contestEvents && !submissionAccess(user, a, f) {
		return leaseState{}, pkg.ErrForbidden
	}
	list := a.Can(m.ContestListSubmissions) || a.Can(m.ContestViewScoreboard)
	if f.UserId != nil && *f.UserId != user.Id && !list {
		return leaseState{}, pkg.ErrForbidden
	}
	state.audience = access.AudiencePublic
	if a.Participates() {
		state.audience = access.AudienceParticipants
	}
	if a.Can(m.ContestManage) {
		state.audience = access.AudienceManagers
	}
	state.shared = contestEvents || list
	state.own = a.Can(m.ContestListOwnSubmissions) && state.audience != access.AudienceManagers

	// Events and leases must use the same contest projection.
	c, err := s.contests.GetContest(ctx, *f.ContestId)
	if err != nil {
		return leaseState{}, err
	}
	if !c.UpdatedAt.Equal(a.Facts.Contest.UpdatedAt) {
		return leaseState{}, pkg.ErrConflict
	}
	now := a.Facts.Now
	state.configuration = topicConfigurationAt(c, now)
	state.version.Updated = c.UpdatedAt.UTC()
	state.version.Role = a.Facts.Role
	if run := a.Facts.Run; run != nil {
		state.version.RunStart = run.StartedAt.UTC()
		state.version.RunEnd = run.Over().UTC()
	}
	board := state.configuration.board
	for _, boundary := range []time.Time{board.Start, board.End, board.Freeze, instant(c.Settings.UnfreezeTime), state.version.RunStart, state.version.RunEnd} {
		if boundary.After(now) && (state.next.IsZero() || boundary.Before(state.next)) {
			state.next = boundary
		}
	}
	// Credentials can be revoked while grants are loaded.
	current, err := s.sessionActor(ctx)
	if err != nil {
		return leaseState{}, err
	}
	if current.Id != user.Id || current.Role != user.Role {
		return leaseState{}, pkg.ErrUnauthenticated
	}
	return state, nil
}

type lease struct {
	initial       leaseState
	contestEvents bool
}

func (s *Observer) admit(ctx context.Context, f *SubmissionsFilter, contestEvents bool) (lease, error) {
	initial, err := s.readLease(ctx, f, contestEvents)
	if err != nil {
		return lease{}, err
	}
	f.viewer, f.audience, f.configuration = initial.viewer, initial.audience, initial.configuration
	if initial.shared {
		f.Topics = append(f.Topics, contestTopic(*f.ContestId, initial.audience))
	}
	if initial.own {
		f.Topics = append(f.Topics, ownTopic(*f.ContestId, initial.viewer))
	}
	return lease{initial, contestEvents}, nil
}

func (s *Observer) watchLease(ctx context.Context, sub *subscription, f *SubmissionsFilter, l lease) func() {
	initial := l.initial
	return s.watches.add(ctx, sub, initial.viewer, f.ContestId, func(version access.WatchVersion) error {
		sub.nextCheck = initial.next
		if version == initial.version && (initial.next.IsZero() || time.Now().Before(initial.next)) {
			return nil
		}
		current, err := s.readLease(m.WithReadTime(ctx, time.Now()), f, l.contestEvents)
		if err != nil {
			return err
		}
		if current.viewer != initial.viewer || current.audience != initial.audience || current.shared != initial.shared || current.own != initial.own || !current.configuration.equal(initial.configuration) {
			return pkg.ErrConflict
		}
		initial = current
		sub.nextCheck = current.next
		return nil
	})
}
