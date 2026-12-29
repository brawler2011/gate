package access

import (
	"uuid"

	m "github.com/brawler2011/gate/backend/internal/access/model"
	contestsmodel "github.com/brawler2011/gate/backend/internal/contests/model"
)

// rank is the actor's strength on a resource: guests hold nothing and site administrators hold the top role.
func rank[R m.Role](actor m.User, role R) int {
	switch {
	case actor.IsGuest():
		return 0
	case actor.IsAdmin():
		return m.Rank(m.Top[R]())
	default:
		return m.Rank(role)
	}
}

func OrganizationAllows(actor m.User, f OrganizationFacts, action m.OrganizationAction) bool {
	if k := actor.OrganizationKey; k != nil {
		return k.OrganizationID == f.ID && k.OrganizationsRead && (action == m.OrganizationView || action == m.OrganizationListMembers || action == m.OrganizationListShares || action == m.OrganizationListAllFolders)
	}
	r := rank(actor, f.Role)
	user := !actor.IsGuest()
	switch action {
	case m.OrganizationView:
		return true
	case m.OrganizationListMembers:
		return r >= 1
	case m.OrganizationCreate, m.OrganizationInvite, m.OrganizationListAllFolders:
		return r >= 2
	case m.OrganizationManage, m.OrganizationManageMembers, m.OrganizationListShares:
		return r >= 3
	case m.OrganizationDelete:
		return r >= 4
	case m.OrganizationJoin:
		return user && f.Role == "" && f.JoinPolicy == m.JoinOpen
	case m.OrganizationRequestJoin:
		return user && f.Role == "" && f.JoinPolicy == m.JoinByRequest
	case m.OrganizationLeave:
		return user && f.Role != ""
	}
	return false
}

// teamRole lets organization administrators act as maintainers of every team.
func teamRole(actor m.User, f TeamFacts) m.TeamRole {
	if rank(actor, f.OrganizationRole) >= m.Rank(m.OrganizationAdmin) {
		return m.TeamMaintainer
	}
	return f.Role
}

func TeamAllows(actor m.User, f TeamFacts, action m.TeamAction) bool {
	if k := actor.OrganizationKey; k != nil {
		return k.OrganizationID == f.OrganizationID && action == m.TeamView && (k.OrganizationsRead || k.ContestsRead)
	}
	r := rank(actor, teamRole(actor, f))
	user := !actor.IsGuest()
	switch action {
	case m.TeamView:
		return user
	case m.TeamManage, m.TeamDelete:
		return r >= 2
	case m.TeamLeave:
		return user && f.Role != ""
	}
	return false
}

func ProblemAllows(actor m.User, f ProblemFacts, action m.ProblemAction) bool {
	if k := actor.OrganizationKey; k != nil {
		if k.OrganizationID != f.OrganizationID {
			return false
		}
		switch action {
		case m.ProblemView, m.ProblemRead:
			return k.ProblemsRead || k.ProblemsWrite
		case m.ProblemListMembers:
			return k.ProblemsRead
		case m.ProblemEdit:
			return k.ProblemsWrite
		case m.ProblemUse:
			return k.ContestsWrite
		}
		return false
	}
	r := rank(actor, f.Role)
	switch action {
	case m.ProblemView:
		return f.Public || r >= 1
	case m.ProblemUse:
		return !actor.IsGuest() && (f.Public || r >= 1)
	case m.ProblemRead:
		return r >= 1
	case m.ProblemEdit:
		return r >= 2
	case m.ProblemManage, m.ProblemListMembers:
		return r >= 3
	case m.ProblemDelete:
		return r >= 4
	}
	return false
}

type contestState struct {
	key                              *m.OrganizationKey
	authenticated                    bool
	rank                             int
	manager, view, started, finished bool
	// after selects the settings for a finished contest; a replay still runs under the "during" ones.
	after bool
	// competitor may submit or has submitted: a participant, a virtual runner, or anyone upsolving a finished contest.
	participant, competitor bool
	// virtual: the actor has a virtual run; replaying: it is under way.
	virtual, replaying bool
	f                  ContestFacts
}

func newContestState(actor m.User, f ContestFacts) contestState {
	if k := actor.OrganizationKey; k != nil {
		s := contestStateFor(f, 0, false)
		s.key = k
		s.view = k.OrganizationID == f.Contest.OrganizationID && (k.ContestsRead || k.ContestsWrite || k.Moderate || k.SubmissionsRead)
		return s
	}
	return contestStateFor(f, rank(actor, f.Role), !actor.IsGuest())
}

func contestStateFor(f ContestFacts, r int, user bool) contestState {
	c := f.Contest
	public := c.Visibility == contestsmodel.ContestVisibilityPublic
	s := contestState{
		rank: r, authenticated: user,
		manager:  r >= 2,
		view:     public || r >= 1,
		started:  c.StartTime != nil && !f.Now.Before(*c.StartTime),
		finished: c.EndTime != nil && !f.Now.Before(*c.EndTime),
		f:        f,
	}
	s.participant = user && (r >= 1 || public && c.Settings.JoinPolicy == m.JoinOpen)
	s.virtual = user && s.view && f.Run != nil
	s.replaying = s.virtual && !f.Now.Before(f.Run.StartedAt) && f.Now.Before(f.Run.Over())
	s.competitor = s.participant || s.replaying || user && s.view && s.finished && (c.Settings.EnableUpsolving || s.virtual)
	s.after = s.finished && !s.replaying
	return s
}

// audience reports whether a setting admits the actor in the current phase; managers pass every setting.
func (s contestState) audience(rule contestsmodel.Phased[contestsmodel.ContestScope]) bool {
	switch rule.At(s.after) {
	case contestsmodel.ScopePublic:
		return s.manager || s.view && s.started
	case contestsmodel.ScopeParticipant:
		return s.manager || (s.participant || s.virtual) && s.started
	default:
		return s.manager
	}
}

func (s contestState) feedback() contestsmodel.FeedbackLevel {
	return s.f.Contest.Settings.Feedback.At(s.after)
}

func ContestAllows(actor m.User, f ContestFacts, action m.ContestAction) bool {
	return newContestState(actor, f).can(action)
}

func (s contestState) can(action m.ContestAction) bool {
	if k := s.key; k != nil {
		if !s.view {
			return false
		}
		switch action {
		case m.ContestView:
			return true
		case m.ContestViewProblems, m.ContestViewStatements, m.ContestViewTutorials, m.ContestDownloadPdfs, m.ContestViewScoreboard, m.ContestViewUnfrozenScoreboard, m.ContestListClarifications:
			return k.ContestsRead
		case m.ContestManage:
			return k.ContestsWrite
		case m.ContestModerate:
			return k.Moderate
		case m.ContestListSubmissions:
			return k.SubmissionsRead
		case m.ContestImportSubmissions:
			return k.SubmissionsImport
		}
		return false
	}
	f := s.f
	settings := f.Contest.Settings
	switch action {
	case m.ContestView:
		return s.view
	case m.ContestViewProblems:
		return s.manager || s.view && s.started
	case m.ContestViewStatements:
		return s.manager || s.view && s.started && !settings.HideStatements
	case m.ContestViewTutorials:
		return s.can(m.ContestViewStatements) && s.audience(settings.Tutorials)
	case m.ContestDownloadPdfs:
		return s.can(m.ContestViewStatements) && s.audience(contestsmodel.Same(settings.PDFs))
	case m.ContestManage, m.ContestModerate, m.ContestViewUnfrozenScoreboard, m.ContestListClarifications:
		return s.manager
	case m.ContestDelete:
		return s.rank >= 3
	case m.ContestViewScoreboard:
		// The scoreboard would reveal verdicts that authors may not see yet.
		return s.manager || s.audience(settings.Scoreboard) && s.feedback() != contestsmodel.FeedbackHidden
	case m.ContestListSubmissions:
		return s.audience(settings.Submissions)
	case m.ContestListOwnSubmissions:
		return s.manager || s.competitor && (s.started || s.finished)
	case m.ContestSubmit:
		switch {
		case s.replaying:
			return true
		case s.finished:
			return settings.EnableUpsolving && s.competitor
		}
		return s.started && s.participant
	case m.ContestStartVirtual:
		c := f.Contest
		return s.authenticated && s.view && s.finished && c.StartTime != nil && settings.AllowVirtual && f.Run == nil && !f.Competed
	}
	return false
}

// SubmissionGrant is what the actor may see of one contest submission.
type SubmissionGrant struct {
	Open, Source bool
	Results      contestsmodel.FeedbackLevel
	// Groups applies the package's per-group feedback policies, which bind while the contest runs.
	Groups bool
	// Unfrozen reports whether the actor bypasses contest freeze for submissions.
	Unfrozen bool
}

// submission grants authors their feedback level and others never more than the author sees.
// A virtual submission gets its author's level when the facts hold the author's run, else the stricter phase.
func (s contestState) submission(relation SubmissionRelation, virtual bool) SubmissionGrant {
	f := s.f
	settings := f.Contest.Settings
	if s.key != nil && !s.can(m.ContestListSubmissions) {
		return SubmissionGrant{Results: contestsmodel.FeedbackHidden}
	}
	if s.manager || s.key != nil {
		return SubmissionGrant{Open: true, Source: true, Results: contestsmodel.FeedbackFull, Unfrozen: true}
	}
	own := relation == SubmissionOwn && s.competitor && (s.started || s.finished)
	after := s.after
	if virtual {
		after = own && f.Run != nil && !f.Now.Before(f.Run.Over())
	}
	level := settings.Feedback.At(after)
	if virtual && (!own || f.Run == nil) {
		level = settings.Feedback.During.Meet(settings.Feedback.After)
	}
	if own {
		return SubmissionGrant{Open: true, Source: level != contestsmodel.FeedbackHidden, Results: level, Groups: !after}
	}
	reports, source := s.audience(settings.Reports), s.audience(settings.Sources)
	if !source && !reports && !s.audience(settings.Submissions) {
		return SubmissionGrant{Results: contestsmodel.FeedbackHidden}
	}
	if level == contestsmodel.FeedbackHidden {
		return SubmissionGrant{Open: true, Results: level}
	}
	if !reports {
		level = contestsmodel.FeedbackVerdict
	}
	return SubmissionGrant{Open: true, Source: source, Results: level, Groups: !after}
}

// ChangeRole decides setting target's role from current to next, where "" means no role.
// Members may only lower their own role; others need a stronger role than both, unless they hold the top role.
func ChangeRole[R m.Role](actor m.User, actorRole R, target uuid.UUID, current, next R) bool {
	from, to := m.Rank(current), m.Rank(next)
	if from < 0 || to < 0 || from == to {
		return false
	}
	if target == actor.Id {
		return to < from
	}
	r := rank(actor, actorRole)
	return r == m.Rank(m.Top[R]()) || r > from && r > to
}

// ContestAudience identifies the shared event stream, independent of any viewer ID.
type ContestAudience string

const (
	AudiencePublic       ContestAudience = "public"
	AudienceParticipants ContestAudience = "participants"
	AudienceManagers     ContestAudience = "managers"
	AudienceOwn          ContestAudience = "own"
)

type EventPermissions struct {
	Submissions, Scoreboard, Unfrozen bool
	Grant                             SubmissionGrant
}

func (audience ContestAudience) EventPermissions(f ContestFacts, virtual bool) EventPermissions {
	relation := SubmissionOther
	var role m.ContestRole
	switch audience {
	case AudienceManagers:
		role = m.ContestModerator
	case AudienceOwn:
		role = m.ContestParticipant
		relation = SubmissionOwn
	case AudienceParticipants:
		role = m.ContestParticipant
	case AudiencePublic:
	default:
		return EventPermissions{}
	}
	s := contestStateFor(f, m.Rank(role), audience != AudiencePublic)
	return EventPermissions{
		Submissions: relation == SubmissionOwn && s.can(m.ContestListOwnSubmissions) || s.can(m.ContestListSubmissions),
		Scoreboard:  relation != SubmissionOwn && s.can(m.ContestViewScoreboard),
		Unfrozen:    s.manager,
		Grant:       s.submission(relation, virtual),
	}
}

type ListKind uint8

const (
	ListOrganizations ListKind = iota
	ListTeams
	ListProblems
	ListContests
)

func keyAllowsList(k *m.OrganizationKey, kind ListKind) bool {
	switch kind {
	case ListOrganizations, ListTeams:
		return k.OrganizationsRead
	case ListProblems:
		return k.ProblemsRead
	case ListContests:
		return k.ContestsRead
	}
	return false
}
