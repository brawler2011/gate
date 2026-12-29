package access

import (
	"context"
	"uuid"

	m "github.com/brawler2011/gate/backend/internal/access/model"
	submissionsmodel "github.com/brawler2011/gate/backend/internal/submissions/model"
	"github.com/brawler2011/gate/backend/pkg"
)

// Actor reloads the caller so role and expiry changes apply to the next request; guests stay guests.
func Actor(ctx context.Context, l Loader) (m.User, error) {
	caller := m.UserFromContext(ctx)
	if caller.OrganizationKey == nil && caller.Id == uuid.Nil() {
		return m.Guest, nil
	}
	actor, err := l.Actor(ctx)
	if err != nil {
		return m.User{}, pkg.OnNotFound(err, pkg.ErrUnauthenticated, "")
	}
	return actor, nil
}

type OrganizationAccess struct {
	Actor m.User
	Facts OrganizationFacts
}

func (a OrganizationAccess) Can(action m.OrganizationAction) bool {
	return OrganizationAllows(a.Actor, a.Facts, action)
}

type TeamAccess struct {
	Actor m.User
	Facts TeamFacts
}

func (a TeamAccess) Can(action m.TeamAction) bool { return TeamAllows(a.Actor, a.Facts, action) }

type ProblemAccess struct {
	Actor m.User
	Facts ProblemFacts
}

func (a ProblemAccess) Can(action m.ProblemAction) bool {
	return ProblemAllows(a.Actor, a.Facts, action)
}

type ContestAccess struct {
	Actor m.User
	Facts ContestFacts
}

func (a ContestAccess) Can(action m.ContestAction) bool {
	return ContestAllows(a.Actor, a.Facts, action)
}

// Role is the caller's effective contest role; site administrators hold the top one.
func (a ContestAccess) Role() m.ContestRole {
	if r := rank(a.Actor, a.Facts.Role); r > 0 {
		return m.ContestRole(a.Facts.Role.Ladder()[r-1])
	}
	return ""
}

// Participates reports whether the caller competes as a participant; upsolvers only see their own submissions.
func (a ContestAccess) Participates() bool { return newContestState(a.Actor, a.Facts).participant }

// Audience returns the shared observer event stream for the caller.
func (a ContestAccess) Audience() ContestAudience {
	s := newContestState(a.Actor, a.Facts)
	switch {
	case s.key != nil || s.manager:
		return AudienceManagers
	case s.participant:
		return AudienceParticipants
	default:
		return AudiencePublic
	}
}

// Replaying reports whether the caller's virtual run is under way.
func (a ContestAccess) Replaying() bool { return newContestState(a.Actor, a.Facts).replaying }

// Submit authorizes a submission made now and classifies it.
func (a ContestAccess) Submit() (submissionsmodel.Kind, error) {
	s := newContestState(a.Actor, a.Facts)
	switch {
	case a.Can(m.ContestSubmit) && s.replaying:
		return submissionsmodel.KindVirtual, nil
	case a.Can(m.ContestSubmit) && s.finished:
		return submissionsmodel.KindUpsolving, nil
	case a.Can(m.ContestSubmit):
		return submissionsmodel.KindContest, nil
	case s.finished && s.view && !a.Actor.IsGuest() && !a.Facts.Contest.Settings.EnableUpsolving:
		return "", pkg.Wrap(pkg.ErrContestEnded, nil, "upsolving is disabled for this contest")
	case !s.started && !s.finished && s.participant:
		return "", pkg.Wrap(pkg.ErrContestNotStarted, nil, "contest has not started yet")
	}
	return "", decide(a.Actor, false, s.view)
}

type SubmissionRelation uint8

const (
	SubmissionOther SubmissionRelation = iota
	SubmissionOwn
)

func (a ContestAccess) SubmissionRelation(author *uuid.UUID) SubmissionRelation {
	if author != nil && !a.Actor.IsGuest() && *author == a.Actor.Id {
		return SubmissionOwn
	}
	return SubmissionOther
}

func (a ContestAccess) Submission(relation SubmissionRelation, virtual bool) SubmissionGrant {
	return newContestState(a.Actor, a.Facts).submission(relation, virtual)
}

// Organization authorizes action and returns the access for further checks on the same read.
func Organization(ctx context.Context, l Loader, id uuid.UUID, action m.OrganizationAction) (OrganizationAccess, error) {
	actor, facts, err := load(ctx, l, id, l.OrganizationFacts)
	a := OrganizationAccess{actor, facts}
	if err != nil {
		return a, err
	}
	return a, decide(actor, a.Can(action), a.Can(m.OrganizationView))
}

func Team(ctx context.Context, l Loader, id uuid.UUID, action m.TeamAction) (TeamAccess, error) {
	actor, facts, err := load(ctx, l, id, l.TeamFacts)
	a := TeamAccess{actor, facts}
	if err != nil {
		return a, err
	}
	return a, decide(actor, a.Can(action), a.Can(m.TeamView))
}

func Problem(ctx context.Context, l Loader, id uuid.UUID, action m.ProblemAction) (ProblemAccess, error) {
	actor, facts, err := load(ctx, l, id, l.ProblemFacts)
	a := ProblemAccess{actor, facts}
	if err != nil {
		return a, err
	}
	return a, decide(actor, a.Can(action), a.Can(m.ProblemView))
}

func Contest(ctx context.Context, l Loader, id uuid.UUID, action m.ContestAction) (ContestAccess, error) {
	actor, facts, err := load(ctx, l, id, l.ContestFacts)
	a := ContestAccess{actor, facts}
	if err != nil {
		return a, err
	}
	return a, decide(actor, a.Can(action), a.Can(m.ContestView))
}

// Contests authorizes action for every contest in ids in one batch load.
func Contests(ctx context.Context, l Loader, ids []uuid.UUID, action m.ContestAction) (map[uuid.UUID]ContestAccess, error) {
	if len(ids) == 0 {
		return map[uuid.UUID]ContestAccess{}, nil
	}
	actor, err := Actor(ctx, l)
	if err != nil {
		return nil, err
	}
	all, err := l.ContestFacts(ctx, actor.Id, ids)
	if err != nil {
		return nil, err
	}
	result := make(map[uuid.UUID]ContestAccess, len(ids))
	for _, id := range ids {
		facts, ok := all[id]
		if !ok {
			return nil, pkg.ErrNotFound
		}
		a := ContestAccess{actor, facts}
		if err := decide(actor, a.Can(action), a.Can(m.ContestView)); err != nil {
			return nil, err
		}
		result[id] = a
	}
	return result, nil
}

func load[F any](ctx context.Context, l Loader, id uuid.UUID, read func(context.Context, uuid.UUID, []uuid.UUID) (map[uuid.UUID]F, error)) (m.User, F, error) {
	var facts F
	actor, err := Actor(ctx, l)
	if err != nil {
		return actor, facts, err
	}
	all, err := read(ctx, actor.Id, []uuid.UUID{id})
	if err != nil {
		return actor, facts, err
	}
	facts, ok := all[id]
	if !ok {
		return actor, facts, pkg.ErrNotFound
	}
	return actor, facts, nil
}

// A denied guest must log in; a resource the caller cannot see is hidden, a visible one is forbidden.
func decide(actor m.User, allowed, visible bool) error {
	switch {
	case allowed:
		return nil
	case actor.IsGuest():
		return pkg.ErrUnauthenticated
	case visible:
		return pkg.ErrForbidden
	default:
		return pkg.ErrNotFound
	}
}

// ChangeMember authorizes setting target's role; next == "" removes it.
func (a OrganizationAccess) ChangeMember(target uuid.UUID, current, next m.OrganizationRole) error {
	return changeMember(a.Actor, target, a.Can(m.OrganizationManageMembers), a.Facts.Role, current, next)
}

func (a TeamAccess) ChangeMember(target uuid.UUID, current, next m.TeamRole) error {
	return changeMember(a.Actor, target, a.Can(m.TeamManage), teamRole(a.Actor, a.Facts), current, next)
}

// Invite authorizes inviting target as role: maintainers invite members and maintainers, stronger roles need member management.
func (a OrganizationAccess) Invite(target uuid.UUID, role m.OrganizationRole) error {
	if m.Rank(role) < 1 {
		return pkg.ErrForbidden
	}
	if m.Rank(role) <= m.Rank(m.OrganizationMaintainer) && a.Can(m.OrganizationInvite) {
		return nil
	}
	return a.ChangeMember(target, "", role)
}

func (a ProblemAccess) ChangeMember(target uuid.UUID, current, next m.ProblemRole) error {
	return changeMember(a.Actor, target, a.Can(m.ProblemManage), a.Facts.Role, current, next)
}

func (a ContestAccess) ChangeMember(target uuid.UUID, current, next m.ContestRole) error {
	if a.Actor.OrganizationKey != nil {
		if (a.Can(m.ContestManage) && current == "" && next == m.ContestParticipant) || (a.Can(m.ContestModerate) && current == m.ContestParticipant && next == "") {
			return nil
		}
		return pkg.ErrForbidden
	}
	return changeMember(a.Actor, target, a.Can(m.ContestManage), a.Facts.Role, current, next)
}

// ChangeTeam authorizes a team grant on the contest; a team is never the caller.
func (a ContestAccess) ChangeTeam(current, next m.ContestRole) error {
	if a.Actor.OrganizationKey != nil {
		if a.Can(m.ContestManage) && ((current == "" && next == m.ContestParticipant) || (current == m.ContestParticipant && next == "")) {
			return nil
		}
		return pkg.ErrForbidden
	}
	return changeMember(a.Actor, uuid.Nil(), a.Can(m.ContestManage), a.Facts.Role, current, next)
}

func changeMember[R m.Role](actor m.User, target uuid.UUID, manage bool, role, current, next R) error {
	if target != actor.Id && !manage {
		return pkg.ErrForbidden
	}
	if !ChangeRole(actor, role, target, current, next) {
		return pkg.ErrForbidden
	}
	return nil
}

// ListScope is an opaque capability token authorizing a list query.
// Obtain it via List so repositories never run unscoped queries.
type ListScope struct {
	viewerID       uuid.UUID
	all            bool
	guest          bool
	organizationID *uuid.UUID
	scopedByKey    bool
}

func (s ListScope) ViewerID() uuid.UUID        { return s.viewerID }
func (s ListScope) All() bool                  { return s.all }
func (s ListScope) Guest() bool                { return s.guest }
func (s ListScope) OrganizationID() *uuid.UUID { return s.organizationID }
func (s ListScope) ScopedByKey() bool          { return s.scopedByKey }

// List authorizes and scopes a list query, enforcing organization API key boundaries.
func List(ctx context.Context, l Loader, kind ListKind, orgID *uuid.UUID) (ListScope, error) {
	actor, err := Actor(ctx, l)
	if err != nil {
		return ListScope{}, err
	}
	scope := ListScope{
		viewerID:       actor.Id,
		all:            actor.IsAdmin(),
		guest:          actor.IsGuest(),
		organizationID: orgID,
	}
	if k := actor.OrganizationKey; k != nil {
		if !k.AllowsList(kind) || (orgID != nil && *orgID != k.OrganizationID) {
			return ListScope{}, pkg.ErrForbidden
		}
		id := k.OrganizationID
		scope.organizationID = &id
		scope.all = true
		scope.scopedByKey = true
	}
	return scope, nil
}
