package access_test

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"
	"uuid"

	"github.com/brawler2011/gate/backend/internal/access"
	"github.com/brawler2011/gate/backend/internal/access/accesstest"
	m "github.com/brawler2011/gate/backend/internal/access/model"
	cm "github.com/brawler2011/gate/backend/internal/contests/model"
	"github.com/brawler2011/gate/backend/pkg"
)

// actor is a column of a policy matrix: who acts and which direct role the facts give them.
type actor struct {
	name string
	user m.User
	role string
}

func actors(roles ...string) []actor {
	user := func(role m.UserRole) m.User { return m.User{Id: uuid.New(), Role: role} }
	list := []actor{{"guest", m.Guest, ""}, {"outsider", user(m.UserRoleUser), ""}}
	for _, r := range roles {
		list = append(list, actor{r, user(m.UserRoleUser), r})
	}
	return append(list, actor{"site admin", user(m.UserRoleAdmin), ""})
}

// check compares one row: want holds a 1 or 0 per actor column.
func check(t *testing.T, row string, cols []actor, want string, allows func(actor) bool) {
	t.Helper()
	if len(want) != len(cols) {
		t.Fatalf("%s: pattern %q has %d columns, want %d", row, want, len(want), len(cols))
	}
	for i, a := range cols {
		if got := allows(a); got != (want[i] == '1') {
			t.Errorf("%s / %s: allowed=%v, want %v", row, a.name, got, !got)
		}
	}
}

func TestOrganizationPolicy(t *testing.T) {
	cols := actors("member", "maintainer", "admin", "owner")
	for _, tc := range []struct {
		action m.OrganizationAction
		join   m.JoinPolicy
		want   string
	}{
		{m.OrganizationView, m.JoinInviteOnly, "1111111"},
		{m.OrganizationListMembers, m.JoinInviteOnly, "0011111"},
		{m.OrganizationCreate, m.JoinInviteOnly, "0001111"},
		{m.OrganizationInvite, m.JoinInviteOnly, "0001111"},
		{m.OrganizationManage, m.JoinInviteOnly, "0000111"},
		{m.OrganizationManageMembers, m.JoinInviteOnly, "0000111"},
		{m.OrganizationDelete, m.JoinInviteOnly, "0000011"},
		{m.OrganizationJoin, m.JoinOpen, "0100001"},
		{m.OrganizationJoin, m.JoinByRequest, "0000000"},
		{m.OrganizationRequestJoin, m.JoinByRequest, "0100001"},
		{m.OrganizationRequestJoin, m.JoinInviteOnly, "0000000"},
		{m.OrganizationLeave, m.JoinOpen, "0011110"},
	} {
		check(t, fmt.Sprint(tc.action, " ", tc.join), cols, tc.want, func(a actor) bool {
			return access.OrganizationAllows(a.user, access.OrganizationFacts{Role: m.OrganizationRole(a.role), JoinPolicy: tc.join}, tc.action)
		})
	}
}

func TestTeamPolicy(t *testing.T) {
	// Columns starting with "org " hold that organization role and no team role.
	cols := actors("member", "maintainer", "org maintainer", "org admin")
	for _, tc := range []struct {
		action m.TeamAction
		want   string
	}{
		{m.TeamView, "0111111"},
		{m.TeamManage, "0001011"},
		{m.TeamDelete, "0001011"},
		{m.TeamLeave, "0011000"},
	} {
		check(t, fmt.Sprint(tc.action), cols, tc.want, func(a actor) bool {
			f := access.TeamFacts{Role: m.TeamRole(a.role)}
			if org, ok := strings.CutPrefix(a.role, "org "); ok {
				f = access.TeamFacts{OrganizationRole: m.OrganizationRole(org)}
			}
			return access.TeamAllows(a.user, f, tc.action)
		})
	}
}

func TestOrganizationInvite(t *testing.T) {
	user := m.User{Id: uuid.New(), Role: m.UserRoleUser}
	for _, tc := range []struct {
		inviter, invitee m.OrganizationRole
		want             bool
	}{
		{m.OrganizationMember, m.OrganizationMember, false},
		{m.OrganizationMaintainer, m.OrganizationMember, true},
		{m.OrganizationMaintainer, m.OrganizationMaintainer, true},
		{m.OrganizationMaintainer, m.OrganizationAdmin, false},
		{m.OrganizationAdmin, m.OrganizationMaintainer, true},
		{m.OrganizationAdmin, m.OrganizationAdmin, false},
		{m.OrganizationOwner, m.OrganizationOwner, true},
		{m.OrganizationOwner, "superuser", false},
	} {
		a := access.OrganizationAccess{Actor: user, Facts: access.OrganizationFacts{Role: tc.inviter}}
		if got := a.Invite(uuid.New(), tc.invitee) == nil; got != tc.want {
			t.Errorf("%s invites %s: got %v, want %v", tc.inviter, tc.invitee, got, tc.want)
		}
	}
}

func TestProblemPolicy(t *testing.T) {
	cols := actors("viewer", "editor", "admin", "owner")
	for _, tc := range []struct {
		action m.ProblemAction
		public bool
		want   string
	}{
		{m.ProblemView, false, "0011111"},
		{m.ProblemView, true, "1111111"},
		{m.ProblemUse, false, "0011111"},
		{m.ProblemUse, true, "0111111"},
		{m.ProblemRead, true, "0011111"},
		{m.ProblemEdit, true, "0001111"},
		{m.ProblemManage, true, "0000111"},
		{m.ProblemDelete, true, "0000011"},
	} {
		check(t, fmt.Sprint(tc.action, " public=", tc.public), cols, tc.want, func(a actor) bool {
			return access.ProblemAllows(a.user, access.ProblemFacts{Role: m.ProblemRole(a.role), Public: tc.public}, tc.action)
		})
	}
}

type phase int

const (
	before phase = iota
	running
	finished
)

// contest is private, invite-only and running unless a case changes it; every audience is moderator-only and authors see verdicts.
func contest(p phase, change func(*cm.Contest)) (cm.Contest, time.Time) {
	start := time.Date(2026, 1, 1, 10, 0, 0, 0, time.UTC)
	end := start.Add(2 * time.Hour)
	now := map[phase]time.Time{before: start.Add(-time.Nanosecond), running: start, finished: end}[p]
	c := cm.Contest{Visibility: cm.ContestVisibilityPrivate, StartTime: &start, EndTime: &end, Settings: cm.ContestSettings{
		JoinPolicy: m.JoinInviteOnly,
		Scoreboard: cm.Same(cm.ScopeModerator), Submissions: cm.Same(cm.ScopeModerator),
		Sources: cm.Same(cm.ScopeModerator), Reports: cm.Same(cm.ScopeModerator), Feedback: cm.Same(cm.FeedbackVerdict),
	}}
	if change != nil {
		change(&c)
	}
	return c, now
}

func public(c *cm.Contest)    { c.Visibility = cm.ContestVisibilityPublic }
func noStart(c *cm.Contest)   { c.StartTime = nil }
func upsolving(c *cm.Contest) { c.Settings.EnableUpsolving = true }
func openEntry(c *cm.Contest) { public(c); c.Settings.JoinPolicy = m.JoinOpen }
func hidden(c *cm.Contest)    { c.Settings.HideStatements = true }
func monitor(s cm.ContestScope) func(*cm.Contest) {
	return func(c *cm.Contest) { c.Settings.Scoreboard = cm.Same(s) }
}
func pdfs(s cm.ContestScope) func(*cm.Contest) {
	return func(c *cm.Contest) { c.Settings.PDFs = s }
}
func feedback(during cm.FeedbackLevel) func(*cm.Contest) {
	return func(c *cm.Contest) { c.Settings.Feedback.During = during }
}
func both(a, b func(*cm.Contest)) func(*cm.Contest) { return func(c *cm.Contest) { a(c); b(c) } }

// phased shows the scoreboard to participants while the contest runs and to everyone after it ends.
func phased(c *cm.Contest) {
	c.Settings.Scoreboard = cm.Phased[cm.ContestScope]{During: cm.ScopeParticipant, After: cm.ScopePublic}
}

func TestContestPolicy(t *testing.T) {
	cols := actors("participant", "moderator", "owner")
	for _, tc := range []struct {
		name   string
		action m.ContestAction
		phase  phase
		change func(*cm.Contest)
		want   string
	}{
		{"private", m.ContestView, before, nil, "001111"},
		{"public", m.ContestView, before, public, "111111"},
		{"before start", m.ContestViewProblems, before, public, "000111"},
		{"unset start", m.ContestViewProblems, running, both(public, noStart), "000111"},
		{"unset start statements", m.ContestViewStatements, running, both(public, noStart), "000111"},
		{"at start", m.ContestViewProblems, running, public, "111111"},
		{"private", m.ContestViewProblems, running, nil, "001111"},
		{"hidden statements keep the list", m.ContestViewProblems, running, hidden, "001111"},
		{"hidden statements", m.ContestViewStatements, running, hidden, "000111"},
		{"shown statements", m.ContestViewStatements, running, nil, "001111"},
		{"public pdfs", m.ContestDownloadPdfs, running, both(public, pdfs(cm.ScopePublic)), "111111"},
		{"participant pdfs", m.ContestDownloadPdfs, running, both(public, pdfs(cm.ScopeParticipant)), "001111"},
		{"moderator pdfs", m.ContestDownloadPdfs, running, both(public, pdfs(cm.ScopeModerator)), "000111"},
		{"pdfs of hidden statements", m.ContestDownloadPdfs, running, both(hidden, pdfs(cm.ScopePublic)), "000111"},
		{"", m.ContestManage, running, nil, "000111"},
		{"", m.ContestDelete, running, nil, "000011"},
		{"moderator scope", m.ContestViewScoreboard, running, public, "000111"},
		{"participant scope", m.ContestViewScoreboard, running, monitor(cm.ScopeParticipant), "001111"},
		{"public scope", m.ContestViewScoreboard, running, both(public, monitor(cm.ScopePublic)), "111111"},
		{"public scope before start", m.ContestViewScoreboard, before, both(public, monitor(cm.ScopePublic)), "000111"},
		{"public scope unset start", m.ContestViewScoreboard, running, both(both(public, noStart), monitor(cm.ScopePublic)), "000111"},
		{"public scope of a private contest", m.ContestViewScoreboard, running, monitor(cm.ScopePublic), "001111"},
		{"participants during", m.ContestViewScoreboard, running, both(public, phased), "001111"},
		{"everyone after", m.ContestViewScoreboard, finished, both(public, phased), "111111"},
		{"hidden own results", m.ContestViewScoreboard, running, both(both(public, monitor(cm.ScopePublic)), feedback(cm.FeedbackHidden)), "000111"},
		{"hidden own results after the end", m.ContestViewScoreboard, finished, both(both(public, monitor(cm.ScopePublic)), feedback(cm.FeedbackHidden)), "111111"},
		{"moderator scope", m.ContestListSubmissions, running, nil, "000111"},
		{"before start", m.ContestListOwnSubmissions, before, nil, "000111"},
		{"unset start", m.ContestListOwnSubmissions, running, both(openEntry, noStart), "000111"},
		{"", m.ContestListOwnSubmissions, running, nil, "001111"},
		{"upsolving", m.ContestListOwnSubmissions, finished, both(public, upsolving), "011111"},
		{"before start", m.ContestSubmit, before, nil, "000000"},
		{"unset start", m.ContestSubmit, running, both(openEntry, noStart), "000000"},
		{"invited", m.ContestSubmit, running, nil, "001111"},
		{"public by invitation", m.ContestSubmit, running, public, "001111"},
		{"open entry", m.ContestSubmit, running, openEntry, "011111"},
		{"finished", m.ContestSubmit, finished, openEntry, "000000"},
		{"upsolving private", m.ContestSubmit, finished, upsolving, "001111"},
		{"upsolving public", m.ContestSubmit, finished, both(public, upsolving), "011111"},
		{"upsolving before end", m.ContestSubmit, running, both(public, upsolving), "001111"},
	} {
		c, now := contest(tc.phase, tc.change)
		check(t, fmt.Sprint(tc.action, " ", tc.name), cols, tc.want, func(a actor) bool {
			return access.ContestAllows(a.user, access.ContestFacts{Contest: c, Role: m.ContestRole(a.role), Now: now}, tc.action)
		})
	}
}

func TestVirtualRunPolicy(t *testing.T) {
	cols := actors("participant", "moderator", "owner")
	replayable := func(c *cm.Contest) { public(c); monitor(cm.ScopeParticipant)(c); c.Settings.AllowVirtual = true }
	// active is under way at the finished-phase clock, over has already ended.
	active := func(now time.Time) *cm.VirtualRun { return &cm.VirtualRun{StartedAt: now, EndsAt: now.Add(time.Hour)} }
	over := func(now time.Time) *cm.VirtualRun {
		return &cm.VirtualRun{StartedAt: now.Add(-2 * time.Hour), EndsAt: now}
	}
	for _, tc := range []struct {
		name     string
		action   m.ContestAction
		phase    phase
		change   func(*cm.Contest)
		run      func(time.Time) *cm.VirtualRun
		competed bool
		want     string
	}{
		{"finished", m.ContestStartVirtual, finished, replayable, nil, false, "011111"},
		{"not allowed", m.ContestStartVirtual, finished, public, nil, false, "000000"},
		{"running", m.ContestStartVirtual, running, replayable, nil, false, "000000"},
		{"competed", m.ContestStartVirtual, finished, replayable, nil, true, "000000"},
		{"second run", m.ContestStartVirtual, finished, replayable, over, false, "000000"},
		{"private", m.ContestStartVirtual, finished, func(c *cm.Contest) { c.Settings.AllowVirtual = true }, nil, false, "001111"},
		{"during the run without upsolving", m.ContestSubmit, finished, replayable, active, false, "011111"},
		{"during the run after the end moved later", m.ContestSubmit, running, replayable, active, false, "011111"},
		{"after the run without upsolving", m.ContestSubmit, finished, replayable, over, false, "000000"},
		{"participant scope without a run", m.ContestViewScoreboard, finished, replayable, nil, false, "001111"},
		{"participant scope with a run", m.ContestViewScoreboard, finished, replayable, over, false, "011111"},
		{"own submissions after the run", m.ContestListOwnSubmissions, finished, replayable, over, false, "011111"},
	} {
		c, now := contest(tc.phase, tc.change)
		var run *cm.VirtualRun
		if tc.run != nil {
			run = tc.run(now)
		}
		check(t, fmt.Sprint(tc.action, " ", tc.name), cols, tc.want, func(a actor) bool {
			return access.ContestAllows(a.user, access.ContestFacts{Contest: c, Role: m.ContestRole(a.role), Now: now, Run: run, Competed: tc.competed}, tc.action)
		})
	}
}

func TestSubmissionPolicy(t *testing.T) {
	cols := actors("participant", "moderator", "owner")
	author := cols[2].user.Id
	open := func(g access.SubmissionGrant) bool { return g.Open }
	source := func(g access.SubmissionGrant) bool { return g.Source }
	tests := func(g access.SubmissionGrant) bool { return g.Results.Tests() }
	verdict := func(g access.SubmissionGrant) bool { return g.Results != cm.FeedbackHidden }
	others := func(scope cm.ContestScope) func(*cm.Contest) {
		return func(c *cm.Contest) {
			public(c)
			c.Settings.Submissions = cm.Same(scope)
			c.Settings.Reports = cm.Same(scope)
		}
	}
	for _, tc := range []struct {
		name    string
		see     func(access.SubmissionGrant) bool
		author  uuid.UUID
		phase   phase
		change  func(*cm.Contest)
		want    string
		virtual bool
	}{
		{"own opens", open, author, running, nil, "001111", false},
		{"own stays closed before start", open, author, before, nil, "000111", false},
		{"own stays closed without start", open, author, running, noStart, "000111", false},
		{"another's stays closed", open, uuid.New(), running, nil, "000111", false},
		{"own verdict", verdict, author, running, nil, "001111", false},
		{"own tests at verdict level", tests, author, running, nil, "000111", false},
		{"own tests", tests, author, running, feedback(cm.FeedbackTests), "001111", false},
		{"own results hidden", verdict, author, running, feedback(cm.FeedbackHidden), "000111", false},
		{"own code hidden", source, author, running, feedback(cm.FeedbackHidden), "000111", false},
		{"own results after the end", tests, author, finished, both(feedback(cm.FeedbackHidden), func(c *cm.Contest) { c.Settings.Feedback.After = cm.FeedbackFull }), "001111", false},
		{"public list", open, uuid.New(), running, others(cm.ScopePublic), "111111", false},
		{"public reports", tests, uuid.New(), running, both(others(cm.ScopePublic), feedback(cm.FeedbackFull)), "111111", false},
		{"reports for moderators", tests, uuid.New(), running, both(others(cm.ScopeModerator), feedback(cm.FeedbackFull)), "000111", false},
		{"never more than the author", tests, uuid.New(), running, others(cm.ScopePublic), "000111", false},
		{"author's hidden results", verdict, uuid.New(), running, both(others(cm.ScopePublic), feedback(cm.FeedbackHidden)), "000111", false},
		{"code after the end", source, uuid.New(), finished, func(c *cm.Contest) { public(c); c.Settings.Sources.After = cm.ScopePublic }, "111111", false},
		{"code while running", source, uuid.New(), running, func(c *cm.Contest) { public(c); c.Settings.Sources.After = cm.ScopePublic }, "000111", false},
		{"code the author cannot see", source, uuid.New(), running, both(func(c *cm.Contest) { public(c); c.Settings.Sources = cm.Same(cm.ScopePublic) }, feedback(cm.FeedbackHidden)), "000111", false},
		{"reports alone open", open, uuid.New(), running, func(c *cm.Contest) { public(c); c.Settings.Reports = cm.Same(cm.ScopePublic) }, "111111", false},
		{"a virtual run keeps its level after the end", tests, uuid.New(), finished, both(others(cm.ScopePublic), func(c *cm.Contest) { c.Settings.Feedback.After = cm.FeedbackFull }), "000111", true},
		{"a virtual run never shows more than the stricter phase", tests, uuid.New(), finished, both(others(cm.ScopePublic), func(c *cm.Contest) {
			c.Settings.Feedback = cm.Phased[cm.FeedbackLevel]{During: cm.FeedbackFull, After: cm.FeedbackHidden}
		}), "000111", true},
		{"own virtual submissions without a finished run", tests, author, finished, func(c *cm.Contest) { upsolving(c); c.Settings.Feedback.After = cm.FeedbackFull }, "000111", true},
	} {
		c, now := contest(tc.phase, tc.change)
		check(t, tc.name, cols, tc.want, func(a actor) bool {
			viewer := access.ContestAccess{Actor: a.user, Facts: access.ContestFacts{Contest: c, Role: m.ContestRole(a.role), Now: now}}
			return tc.see(viewer.Submission(viewer.SubmissionRelation(&tc.author), tc.virtual))
		})
	}
}

func TestChangeRole(t *testing.T) {
	user := m.User{Id: uuid.New(), Role: m.UserRoleUser}
	admin := m.User{Id: uuid.New(), Role: m.UserRoleAdmin}
	other := uuid.New()
	for _, tc := range []struct {
		name          string
		actor         m.User
		role          m.ProblemRole
		target        uuid.UUID
		current, next m.ProblemRole
		want          bool
	}{
		{"owner adds an owner", user, m.ProblemOwner, other, "", m.ProblemOwner, true},
		{"owner removes an owner", user, m.ProblemOwner, other, m.ProblemOwner, "", true},
		{"admin adds an editor", user, m.ProblemAdmin, other, "", m.ProblemEditor, true},
		{"admin cannot add a peer", user, m.ProblemAdmin, other, "", m.ProblemAdmin, false},
		{"admin cannot demote a peer", user, m.ProblemAdmin, other, m.ProblemAdmin, m.ProblemViewer, false},
		{"admin cannot remove an owner", user, m.ProblemAdmin, other, m.ProblemOwner, "", false},
		{"editor adds a viewer", user, m.ProblemEditor, other, "", m.ProblemViewer, true},
		{"viewer cannot grant", user, m.ProblemViewer, other, "", m.ProblemViewer, false},
		{"member lowers own role", user, m.ProblemEditor, user.Id, m.ProblemEditor, m.ProblemViewer, true},
		{"member leaves", user, m.ProblemEditor, user.Id, m.ProblemEditor, "", true},
		{"owner cannot raise own role", user, m.ProblemAdmin, user.Id, m.ProblemAdmin, m.ProblemOwner, false},
		{"site admin grants owner", admin, "", other, "", m.ProblemOwner, true},
		{"guest grants nothing", m.Guest, "", other, "", m.ProblemViewer, false},
		{"unchanged role", user, m.ProblemOwner, other, m.ProblemViewer, m.ProblemViewer, false},
		{"unknown role", user, m.ProblemOwner, other, "", "superuser", false},
	} {
		if got := access.ChangeRole(tc.actor, tc.role, tc.target, tc.current, tc.next); got != tc.want {
			t.Errorf("%s: got %v, want %v", tc.name, got, tc.want)
		}
	}
}

func TestEventAudienceSeparatesAuthorFeedback(t *testing.T) {
	c, now := contest(running, public)
	c.Settings.Feedback = cm.Same(cm.FeedbackFull)
	c.Settings.Submissions = cm.Same(cm.ScopeParticipant)
	c.Settings.Reports = cm.Same(cm.ScopeModerator)
	c.Settings.Sources = cm.Same(cm.ScopeModerator)
	facts := access.ContestFacts{Contest: c, Now: now}
	for _, tc := range []struct {
		audience     access.ContestAudience
		list, source bool
		results      cm.FeedbackLevel
	}{
		{access.AudiencePublic, false, false, cm.FeedbackHidden},
		{access.AudienceParticipants, true, false, cm.FeedbackVerdict},
		{access.AudienceOwn, true, true, cm.FeedbackFull},
		{access.AudienceManagers, true, true, cm.FeedbackFull},
	} {
		got := tc.audience.EventPermissions(facts, false)
		if got.Submissions != tc.list || got.Grant.Source != tc.source || got.Grant.Results != tc.results {
			t.Errorf("%s: unexpected event permissions %+v", tc.audience, got)
		}
	}
}

func TestOrganizationKeyScopes(t *testing.T) {
	org, keyID := uuid.New(), uuid.New()
	scopes := m.OrganizationKeyScopes{OrganizationsRead: true, ProblemsRead: true, ContestsRead: true}
	makeAccess := func(keyOrg uuid.UUID, sc m.OrganizationKeyScopes) (access.OrganizationAccess, access.ProblemAccess, access.ContestAccess) {
		actor := m.User{OrganizationKey: m.NewOrganizationKey(keyID, keyOrg, sc)}
		return access.OrganizationAccess{Actor: actor, Facts: access.OrganizationFacts{ID: org}},
			access.ProblemAccess{Actor: actor, Facts: access.ProblemFacts{OrganizationID: org, Public: true}},
			access.ContestAccess{Actor: actor, Facts: access.ContestFacts{Contest: cm.Contest{OrganizationID: org, Visibility: cm.ContestVisibilityPublic}}}
	}
	organization, problem, contest := makeAccess(org, scopes)
	if !organization.Can(m.OrganizationListMembers) || !organization.Can(m.OrganizationListAllFolders) || !problem.Can(m.ProblemRead) || !contest.Can(m.ContestViewScoreboard) || !contest.Can(m.ContestViewUnfrozenScoreboard) || !contest.Can(m.ContestListClarifications) {
		t.Fatal("read scopes must grant access within the organization")
	}
	if contest.Audience() != access.AudienceManagers {
		t.Fatalf("expected organization key audience %q, got %q", access.AudienceManagers, contest.Audience())
	}
	if organization.Can(m.OrganizationManage) || organization.Can(m.OrganizationCreate) || problem.Can(m.ProblemEdit) || contest.Can(m.ContestManage) || contest.Can(m.ContestModerate) || contest.Submission(access.SubmissionOther, false).Open || contest.Submission(access.SubmissionOther, false).Unfrozen {
		t.Fatal("read scopes granted additional privileges")
	}
	scopes.Moderate = true
	_, _, contest = makeAccess(org, scopes)
	if !contest.Can(m.ContestModerate) || contest.Can(m.ContestManage) || contest.ChangeMember(uuid.New(), m.ContestOwner, "") == nil {
		t.Fatal("moderation must not grant contest management or owner changes")
	}
	scopes.ProblemsWrite, scopes.ContestsWrite, scopes.SubmissionsRead = true, true, true
	organization, problem, contest = makeAccess(org, scopes)
	if !problem.Can(m.ProblemEdit) || !contest.Can(m.ContestManage) || !contest.Submission(access.SubmissionOther, false).Open || !contest.Submission(access.SubmissionOther, false).Unfrozen {
		t.Fatal("missing explicit grants")
	}
	if organization.Can(m.OrganizationCreate) || contest.Can(m.ContestDelete) || contest.Can(m.ContestSubmit) || contest.Can(m.ContestImportSubmissions) || contest.Participates() || problem.Can(m.ProblemManage) || problem.Can(m.ProblemDelete) {
		t.Fatal("a key cannot create, own, compete, or import without submissions:import")
	}
	scopes.SubmissionsImport = true
	_, _, contest = makeAccess(org, scopes)
	if !contest.Can(m.ContestImportSubmissions) {
		t.Fatal("submissions:import must grant ContestImportSubmissions within the organization")
	}
	humanAdmin := access.ContestAccess{Actor: m.User{Id: uuid.New(), Role: m.UserRoleAdmin}, Facts: contest.Facts}
	if humanAdmin.Can(m.ContestImportSubmissions) {
		t.Fatal("human users must not be allowed to import submissions")
	}
	organization, problem, contest = makeAccess(uuid.New(), scopes)
	if organization.Can(m.OrganizationView) || organization.Can(m.OrganizationListAllFolders) || problem.Can(m.ProblemView) || contest.Can(m.ContestView) || contest.Can(m.ContestViewUnfrozenScoreboard) || contest.Can(m.ContestListClarifications) || contest.Can(m.ContestImportSubmissions) || contest.Submission(access.SubmissionOther, false).Open {
		t.Fatal("key reached a public resource outside its organization")
	}
}

func TestListScoping(t *testing.T) {
	org, other := uuid.New(), uuid.New()
	loader := accesstest.Loader{}

	guestScope, err := access.List(context.Background(), loader, access.ListTeams, &org)
	if err != nil || !guestScope.Guest() || guestScope.All() || guestScope.ScopedByKey() || guestScope.OrganizationID() == nil || *guestScope.OrganizationID() != org {
		t.Fatalf("unexpected guest scope: %+v, err=%v", guestScope, err)
	}

	admin := m.User{Id: uuid.New(), Role: m.UserRoleAdmin}
	adminScope, err := access.List(m.WithUser(context.Background(), admin), loader, access.ListContests, nil)
	if err != nil || !adminScope.All() || adminScope.ScopedByKey() || adminScope.ViewerID() != admin.Id {
		t.Fatalf("unexpected admin scope: %+v, err=%v", adminScope, err)
	}

	key := m.NewOrganizationKey(uuid.New(), org, m.OrganizationKeyScopes{ProblemsRead: true})
	keyCtx := m.WithUser(context.Background(), m.User{OrganizationKey: key})

	probScope, err := access.List(keyCtx, loader, access.ListProblems, nil)
	if err != nil || !probScope.All() || !probScope.ScopedByKey() || probScope.OrganizationID() == nil || *probScope.OrganizationID() != org {
		t.Fatalf("unexpected key problem scope: %+v, err=%v", probScope, err)
	}
	if _, err := access.List(keyCtx, loader, access.ListProblems, &other); !errors.Is(err, pkg.ErrForbidden) {
		t.Fatalf("expected forbidden for foreign org filter, got %v", err)
	}
	if _, err := access.List(keyCtx, loader, access.ListContests, nil); !errors.Is(err, pkg.ErrForbidden) {
		t.Fatalf("expected forbidden for missing contests:read scope, got %v", err)
	}
}
