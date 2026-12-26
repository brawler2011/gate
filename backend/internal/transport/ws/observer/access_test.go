package observer

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
	"uuid"

	"github.com/brawler2011/gate/backend/internal/access"
	"github.com/brawler2011/gate/backend/internal/access/accesstest"
	accessmodel "github.com/brawler2011/gate/backend/internal/access/model"
	contestsmodel "github.com/brawler2011/gate/backend/internal/contests/model"
	submissionsmodel "github.com/brawler2011/gate/backend/internal/submissions/model"
	"github.com/brawler2011/gate/backend/internal/transport/middleware"
	"github.com/brawler2011/gate/backend/pkg"
	"github.com/gorilla/websocket"
	"github.com/stretchr/testify/require"
)

type accessStub struct {
	accesstest.Loader
	mu            sync.Mutex
	user          accessmodel.User
	role          accessmodel.ContestRole
	contest       contestsmodel.Contest
	authErr       error
	validationErr error
	expires       time.Time
	permissionErr error
	onPermissions func()
}

func (m *accessStub) Authenticate(context.Context, uuid.UUID) (accessmodel.User, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.user, m.authErr
}

func (m *accessStub) ValidateSession(context.Context, uuid.UUID) (accessmodel.User, time.Time, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.user, m.expires, m.validationErr
}

func (m *accessStub) Actor(context.Context) (accessmodel.User, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.user, nil
}

func (m *accessStub) ContestFacts(_ context.Context, _ uuid.UUID, ids []uuid.UUID) (map[uuid.UUID]access.ContestFacts, error) {
	m.mu.Lock()
	role, err, hook, c := m.role, m.permissionErr, m.onPermissions, m.contest
	m.onPermissions = nil
	m.mu.Unlock()
	if hook != nil {
		hook()
	}
	if err != nil {
		return nil, err
	}
	facts := map[uuid.UUID]access.ContestFacts{}
	for _, id := range ids {
		if id == c.ID {
			facts[id] = access.ContestFacts{Contest: c, Role: role, Now: time.Now()}
		}
	}
	return facts, nil
}

func (m *accessStub) GetContest(context.Context, uuid.UUID) (contestsmodel.Contest, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.contest, nil
}

func (m *accessStub) change(fn func()) { m.mu.Lock(); defer m.mu.Unlock(); fn() }

type wsFixture struct {
	observer *Observer
	stub     *accessStub
	hub      *Hub
	contests *ContestsHub
	server   *httptest.Server
	session  uuid.UUID
}

func newWSFixture(t *testing.T) *wsFixture {
	t.Helper()
	start := time.Now().Add(-time.Hour)
	stub := &accessStub{user: accessmodel.User{Id: uuid.New(), Role: accessmodel.UserRoleUser}, contest: contestsmodel.Contest{ID: uuid.New(), OrganizationID: uuid.New(), Visibility: "public", StartTime: &start, Settings: contestsmodel.ContestSettings{JoinPolicy: accessmodel.JoinOpen, FreezeStatus: contestsmodel.FreezeStatusAuto, Scoreboard: contestsmodel.Same(contestsmodel.ScopePublic), Submissions: contestsmodel.Same(contestsmodel.ScopeModerator), Sources: contestsmodel.Same(contestsmodel.ScopeModerator), Reports: contestsmodel.Same(contestsmodel.ScopeModerator), Feedback: contestsmodel.Same(contestsmodel.FeedbackVerdict)}}}
	f := &wsFixture{stub: stub, hub: NewHub(stub), contests: NewContestsHub(), session: uuid.New()}
	observer := NewObserver(f.hub, f.contests, NewImportsHub(), middleware.AuthMiddleware(stub, nil, middleware.ResponseErrorHandler(slog.Default())), stub, stub, nil)
	f.observer = observer
	observer.AccessReady(true)
	f.server = httptest.NewServer(observer.Handler())
	t.Cleanup(f.server.Close)
	return f
}

func (f *wsFixture) publicSubmissions(status contestsmodel.FreezeStatus) {
	settings := &f.stub.contest.Settings
	settings.JoinPolicy = accessmodel.JoinInviteOnly
	settings.Submissions = contestsmodel.Same(contestsmodel.ScopePublic)
	settings.FreezeStatus = status
}

func (f *wsFixture) invalidate() {
	f.observer.Invalidate("contest:" + f.stub.contest.ID.String())
}

func (f *wsFixture) dial(t *testing.T, path string, authenticated bool) (*websocket.Conn, *http.Response, error) {
	t.Helper()
	headers := http.Header{}
	if authenticated {
		headers.Set("Cookie", "session_id="+f.session.String())
	}
	conn, resp, err := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(f.server.URL, "http")+path, headers)
	if conn != nil {
		t.Cleanup(func() { _ = conn.Close() })
	}
	if err != nil {
		return conn, resp, fmt.Errorf("dial observer: %w", err)
	}
	return conn, resp, nil
}

func (f *wsFixture) connect(t *testing.T, path string) *websocket.Conn {
	t.Helper()
	conn, resp, err := f.dial(t, path, true)
	if resp != nil {
		require.NoError(t, resp.Body.Close())
	}
	require.NoError(t, err)
	return conn
}

func (f *wsFixture) path(kind string) string {
	return "/ws/" + kind + "?contestId=" + f.stub.contest.ID.String()
}

func (f *wsFixture) publish(t *testing.T, eventType string, event any) {
	t.Helper()
	if submission, ok := event.(submissionEvent); ok {
		require.NoError(t, f.hub.Handle(t.Context(), eventType, submission))
	} else {
		require.NoError(t, f.contests.publish(eventType, event))
	}
}

func (f *wsFixture) meta(author uuid.UUID) submissionsmodel.SubmissionEventMeta {
	return submissionsmodel.SubmissionEventMeta{UserId: &author, ContestId: &f.stub.contest.ID, ProblemId: ptrUUID(uuid.New()), Kind: submissionsmodel.KindContest, CreatedAt: time.Now(), Language: "cpp17"}
}

func ptrUUID(v uuid.UUID) *uuid.UUID { return &v }

func readSubmissionPayload(t *testing.T, conn *websocket.Conn) (string, map[string]any) {
	t.Helper()
	require.NoError(t, conn.SetReadDeadline(time.Now().Add(5*time.Second)))
	for {
		var frame struct {
			EventType string         `json:"event_type"`
			Payload   map[string]any `json:"payload"`
		}
		require.NoError(t, conn.ReadJSON(&frame))
		if frame.EventType == "scoreboard.updated" {
			continue
		}
		return frame.EventType, frame.Payload
	}
}

func readPayload(t *testing.T, conn *websocket.Conn) map[string]any {
	t.Helper()
	require.NoError(t, conn.SetReadDeadline(time.Now().Add(10*time.Second)))
	var msg struct {
		Payload map[string]any `json:"payload"`
	}
	require.NoError(t, conn.ReadJSON(&msg))
	return msg.Payload
}

func requireClose(t *testing.T, conn *websocket.Conn, code int) {
	t.Helper()
	require.NoError(t, conn.SetReadDeadline(time.Now().Add(10*time.Second)))
	_, _, err := conn.ReadMessage()
	require.True(t, websocket.IsCloseError(err, code), "expected %d, got %v", code, err)
}

func TestHandshake(t *testing.T) {
	for _, kind := range []string{"submissions", "contests"} {
		for _, test := range []struct {
			name   string
			auth   bool
			suffix string
			err    error
			public bool
			status int
		}{
			{name: "guest without audience", status: 401},
			{name: "malformed contest", auth: true, suffix: "&contestId=bad", status: 400},
			{name: "malformed user", auth: true, suffix: "&userId=bad", status: 400},
			{name: "missing contest", auth: true, err: pkg.ErrNotFound, status: 403},
			{name: "private stranger", auth: true, status: 403},
			{name: "database error", auth: true, err: errors.New("db unavailable"), status: 500},
			{name: "allowed", auth: true, public: true, status: 101},
		} {
			t.Run(kind+"/"+test.name, func(t *testing.T) {
				f := newWSFixture(t)
				if !test.public {
					f.stub.contest.Visibility = contestsmodel.ContestVisibilityPrivate
				}
				f.stub.permissionErr = test.err
				conn, resp, err := f.dial(t, f.path(kind)+test.suffix, test.auth)
				require.NotNil(t, resp)
				require.Equal(t, test.status, resp.StatusCode)
				if conn == nil {
					require.Error(t, err)
					require.NoError(t, resp.Body.Close())
				} else {
					require.NoError(t, err)
				}
			})
		}
	}
	t.Run("global admin only", func(t *testing.T) {
		f := newWSFixture(t)
		_, resp, err := f.dial(t, "/ws/submissions", true)
		require.Error(t, err)
		require.Equal(t, 403, resp.StatusCode)
		require.NoError(t, resp.Body.Close())
		f.stub.change(func() { f.stub.user.Role = accessmodel.UserRoleAdmin })
		conn := f.connect(t, "/ws/submissions")
		f.publish(t, submissionsmodel.SubmissionEventCreated, &submissionsmodel.SubmissionCreatedEvent{Id: uuid.New(), Source: "standalone"})
		require.Equal(t, "standalone", readPayload(t, conn)["source"])
	})
}

func TestFrozenSubmissionFrames(t *testing.T) {
	f := newWSFixture(t)
	f.stub.role = accessmodel.ContestParticipant
	f.publicSubmissions(contestsmodel.FreezeStatusFrozen)
	other := uuid.New()
	meta := f.meta(other)
	created := &submissionsmodel.SubmissionCreatedEvent{SubmissionEventMeta: meta, Id: uuid.New(), State: submissionsmodel.Saved, Source: "secret code"}
	completed := &submissionsmodel.SubmissionCompletedEvent{SubmissionEventMeta: meta, Id: created.Id, State: submissionsmodel.Accepted, Score: 100, TimeStat: 42, MemoryStat: 256, Pretests: true}
	conn := f.connect(t, f.path("submissions"))
	f.publish(t, submissionsmodel.SubmissionEventCompleted, completed)
	f.publish(t, submissionsmodel.SubmissionEventCreated, created)
	var kinds []string
	for range 2 {
		eventType, payload := readSubmissionPayload(t, conn)
		kinds = append(kinds, eventType)
		require.Equal(t, map[string]any{
			"id": created.Id.String(), "revision": float64(meta.Revision), "result_hidden": true,
			"created_at": meta.CreatedAt.Format(time.RFC3339Nano), "updated_at": meta.UpdatedAt.Format(time.RFC3339Nano),
			"contest_id": meta.ContestId.String(), "user_id": other.String(),
			"problem_id": meta.ProblemId.String(), "language": meta.Language,
		}, payload)
	}
	require.ElementsMatch(t, []string{"submissions.created_hidden", "submissions.completed_hidden"}, kinds)
	// Hidden test progress never arrives; the own completion that follows remains complete.
	f.publish(t, submissionsmodel.SubmissionEventTestStarted, &submissionsmodel.SubmissionTestStartedEvent{SubmissionEventMeta: meta, Id: created.Id, Number: 99})
	own := *completed
	own.SubmissionEventMeta = f.meta(f.stub.user.Id)
	f.publish(t, submissionsmodel.SubmissionEventCompleted, &own)
	_, payload := readSubmissionPayload(t, conn)
	require.InDelta(t, float64(submissionsmodel.Accepted), payload["state"], 0)
	require.Equal(t, true, payload["pretests"])
	require.NotContains(t, payload, "result_hidden")
}

func TestConnectionLifetime(t *testing.T) {
	for _, kind := range []string{"submissions", "contests"} {
		t.Run(kind, func(t *testing.T) {
			f := newWSFixture(t)
			conn := f.connect(t, f.path(kind))
			f.stub.change(func() {
				f.stub.permissionErr = errors.New("access reader unavailable")
				f.stub.validationErr = errors.New("session reader unavailable")
			})
			if kind == "submissions" {
				f.publish(t, submissionsmodel.SubmissionEventCompleted, &submissionsmodel.SubmissionCompletedEvent{Id: uuid.New(), State: 200, SubmissionEventMeta: f.meta(f.stub.user.Id)})
				require.Contains(t, readPayload(t, conn), "id")
				require.Equal(t, f.stub.contest.ID.String(), readPayload(t, conn)["contest_id"])
			} else {
				f.publish(t, contestsmodel.ContestEventAnnouncementDeleted, &contestsmodel.ContestAnnouncementDeletedEvent{ContestID: f.stub.contest.ID, ID: uuid.New()})
				require.Contains(t, readPayload(t, conn), "id")
			}
			f.observer.AccessReady(false)
			requireClose(t, conn, websocket.CloseTryAgainLater)
		})
	}
}

func TestSourceDetailsAndModeratorDemotion(t *testing.T) {
	f := newWSFixture(t)
	f.stub.role = accessmodel.ContestModerator
	f.publicSubmissions(contestsmodel.FreezeStatusFrozen)
	conn := f.connect(t, f.path("submissions"))
	meta := f.meta(uuid.New())
	id := uuid.New()
	created := &submissionsmodel.SubmissionCreatedEvent{SubmissionEventMeta: meta, Id: id, State: 1, Source: "code"}
	f.publish(t, submissionsmodel.SubmissionEventCreated, created)
	_, payload := readSubmissionPayload(t, conn)
	require.Equal(t, "code", payload["source"])
	f.publish(t, submissionsmodel.SubmissionEventTestStarted, &submissionsmodel.SubmissionTestStartedEvent{SubmissionEventMeta: meta, Id: id, Number: 7})
	_, payload = readSubmissionPayload(t, conn)
	require.InDelta(t, float64(7), payload["number"], 0)
	f.stub.change(func() { f.stub.role = "" })
	f.invalidate()
	requireClose(t, conn, websocket.CloseTryAgainLater)
	conn = f.connect(t, f.path("submissions"))
	f.publish(t, submissionsmodel.SubmissionEventCreated, created)
	_, payload = readSubmissionPayload(t, conn)
	require.Equal(t, true, payload["result_hidden"])
	f.stub.change(func() {
		f.stub.contest.Settings.FreezeStatus = contestsmodel.FreezeStatusUnfrozen
	})
	f.publish(t, submissionsmodel.SubmissionEventCreated, created)
	_, payload = readSubmissionPayload(t, conn)
	require.NotContains(t, payload, "source")
	require.NotContains(t, payload, "result_hidden")
	f.publish(t, submissionsmodel.SubmissionEventTestStarted, &submissionsmodel.SubmissionTestStartedEvent{SubmissionEventMeta: meta, Id: id, Number: 7})
	f.publish(t, submissionsmodel.SubmissionEventCompleted, &submissionsmodel.SubmissionCompletedEvent{SubmissionEventMeta: meta, Id: id, State: 200})
	require.InDelta(t, float64(200), readPayload(t, conn)["state"], 0)
	require.Equal(t, f.stub.contest.ID.String(), readPayload(t, conn)["contest_id"])
	// A participant can reconnect to the own projection without review permission.
	f.stub.change(func() { f.stub.role = accessmodel.ContestParticipant })
	f.invalidate()
	requireClose(t, conn, websocket.CloseTryAgainLater)
	conn = f.connect(t, f.path("submissions"))
	created.SubmissionEventMeta = f.meta(f.stub.user.Id)
	f.publish(t, submissionsmodel.SubmissionEventCreated, created)
	require.Equal(t, "code", readPayload(t, conn)["source"])
}

func TestClarificationAudienceAfterReconnect(t *testing.T) {
	f := newWSFixture(t)
	f.stub.role = accessmodel.ContestModerator
	other := uuid.New()
	event := &contestsmodel.ContestClarificationCreatedEvent{ContestID: f.stub.contest.ID, UserID: other, ID: uuid.New(), Question: "private"}
	conn := f.connect(t, f.path("contests"))
	f.publish(t, contestsmodel.ContestEventClarificationCreated, event)
	require.Equal(t, "private", readPayload(t, conn)["question"])
	f.stub.change(func() { f.stub.role = accessmodel.ContestParticipant })
	f.invalidate()
	requireClose(t, conn, websocket.CloseTryAgainLater)
	conn = f.connect(t, f.path("contests"))
	f.publish(t, contestsmodel.ContestEventClarificationCreated, event)
	eventCopy := *event
	eventCopy.UserID = f.stub.user.Id
	eventCopy.Question = "mine"
	f.publish(t, contestsmodel.ContestEventClarificationCreated, &eventCopy)
	require.Equal(t, "mine", readPayload(t, conn)["question"])
	f.publish(t, contestsmodel.ContestEventAnnouncementDeleted, &contestsmodel.ContestAnnouncementDeletedEvent{ContestID: f.stub.contest.ID, ID: uuid.New()})
	require.Contains(t, readPayload(t, conn), "id")
}

func TestFiltersNarrowAccessAndRequireMetadata(t *testing.T) {
	f := newWSFixture(t)
	f.stub.role = accessmodel.ContestParticipant
	f.stub.contest.Settings.Scoreboard = contestsmodel.Same(contestsmodel.ScopeModerator)
	conn := f.connect(t, f.path("submissions"))
	f.publish(t, submissionsmodel.SubmissionEventCompleted, &submissionsmodel.SubmissionCompletedEvent{SubmissionEventMeta: f.meta(uuid.New()), Id: uuid.New(), State: 106})
	own := &submissionsmodel.SubmissionCompletedEvent{SubmissionEventMeta: f.meta(f.stub.user.Id), Id: uuid.New(), State: 200}
	f.publish(t, submissionsmodel.SubmissionEventCompleted, own)
	require.Equal(t, own.Id.String(), readPayload(t, conn)["id"])
	for _, filter := range []*SubmissionsFilter{{ContestId: ptrUUID(uuid.New())}, {UserId: ptrUUID(uuid.New())}, {ProblemId: ptrUUID(uuid.New())}} {
		require.False(t, filter.Matches(&WrappedEvent{submissionMeta: &submissionsmodel.SubmissionEventMeta{}}))
	}
	_, resp, err := f.dial(t, f.path("submissions")+"&userId="+uuid.New().String(), true)
	require.Error(t, err)
	require.Equal(t, 403, resp.StatusCode)
	require.NoError(t, resp.Body.Close())
}

func TestRevocationDuringAdmission(t *testing.T) {
	f := newWSFixture(t)
	f.stub.onPermissions = f.invalidate
	conn := f.connect(t, f.path("submissions"))
	requireClose(t, conn, websocket.CloseTryAgainLater)
}

func TestExpiredSessionDuringAdmission(t *testing.T) {
	f := newWSFixture(t)
	f.stub.onPermissions = func() { f.stub.change(func() { f.stub.validationErr = pkg.ErrUnauthenticated }) }
	conn, resp, err := f.dial(t, f.path("submissions"), true)
	require.Error(t, err)
	require.Nil(t, conn)
	require.Equal(t, 401, resp.StatusCode)
	require.NoError(t, resp.Body.Close())
}

func TestIdleSessionDeadline(t *testing.T) {
	f := newWSFixture(t)
	f.stub.expires = time.Now().Add(150 * time.Millisecond)
	conn := f.connect(t, f.path("contests"))
	requireClose(t, conn, websocket.ClosePolicyViolation)
}

func TestLateVerdictDuringAutomaticFreeze(t *testing.T) {
	f := newWSFixture(t)
	f.publicSubmissions(contestsmodel.FreezeStatusAuto)
	end := time.Now().Add(30 * time.Minute)
	f.stub.contest.EndTime = &end
	f.stub.contest.Settings.FreezeDurationMinutes = new(int32(60))
	meta := f.meta(uuid.New())
	meta.CreatedAt = end.Add(-time.Hour - time.Nanosecond)
	conn := f.connect(t, f.path("submissions"))
	f.publish(t, submissionsmodel.SubmissionEventCompleted, &submissionsmodel.SubmissionCompletedEvent{SubmissionEventMeta: meta, Id: uuid.New(), State: 106, FailedTest: new(int32(7))})
	payload := readPayload(t, conn)
	require.Equal(t, true, payload["result_hidden"])
	require.NotContains(t, payload, "state")
	require.NotContains(t, payload, "failed_test")
}

func TestGroupFeedbackHidesFailedTest(t *testing.T) {
	for _, test := range []struct {
		name     string
		feedback string
		end      time.Duration
		shown    bool
	}{
		{"points during", "points", time.Hour, false},
		{"icpc during", "icpc", time.Hour, true},
		{"points after", "points", -time.Hour, true},
	} {
		t.Run(test.name, func(t *testing.T) {
			f := newWSFixture(t)
			f.stub.role = accessmodel.ContestParticipant
			end := time.Now().Add(test.end)
			f.stub.contest.EndTime = &end
			f.stub.contest.Settings = contestsmodel.ContestSettings{JoinPolicy: accessmodel.JoinInviteOnly, Submissions: contestsmodel.Same(contestsmodel.ScopeModerator), Sources: contestsmodel.Same(contestsmodel.ScopeModerator), Reports: contestsmodel.Same(contestsmodel.ScopeModerator), Feedback: contestsmodel.Same(contestsmodel.FeedbackFull)}
			meta := f.meta(f.stub.user.Id)
			meta.CreatedAt = end.Add(-2 * time.Hour)
			failed := int32(7)
			conn := f.connect(t, f.path("submissions"))
			f.publish(t, submissionsmodel.SubmissionEventCompleted, &submissionsmodel.SubmissionCompletedEvent{SubmissionEventMeta: meta, Id: uuid.New(), State: 106, FailedTest: &failed, FailedTestFeedback: test.feedback})
			payload := readPayload(t, conn)
			require.InDelta(t, 106, payload["state"], 0)
			if test.shown {
				require.InDelta(t, 7, payload["failed_test"], 0)
			} else {
				require.NotContains(t, payload, "failed_test")
			}
		})
	}
}

func TestPublicGuestAudience(t *testing.T) {
	f := newWSFixture(t)

	f.publicSubmissions(contestsmodel.FreezeStatusFrozen)
	conn, resp, err := f.dial(t, f.path("submissions"), false)
	require.NoError(t, err)
	require.NoError(t, resp.Body.Close())
	f.publish(t, submissionsmodel.SubmissionEventCompleted, &submissionsmodel.SubmissionCompletedEvent{Id: uuid.New(), State: 200, SubmissionEventMeta: f.meta(uuid.New())})
	payload := readPayload(t, conn)
	require.Equal(t, true, payload["result_hidden"])
	require.NotContains(t, payload, "state")
}

func TestUpsolverGetsPublicAudience(t *testing.T) {
	f := newWSFixture(t)
	end := time.Now().Add(-time.Minute)
	c := f.stub.contest
	c.EndTime = &end
	c.Settings.EnableUpsolving = true
	c.Settings.JoinPolicy = accessmodel.JoinInviteOnly
	c.Settings.Scoreboard = contestsmodel.Same(contestsmodel.ScopePublic)
	c.Settings.Submissions = contestsmodel.Same(contestsmodel.ScopeParticipant)
	f.stub.contest = c

	conn := f.connect(t, f.path("submissions"))
	f.publish(t, submissionsmodel.SubmissionEventCompleted, &submissionsmodel.SubmissionCompletedEvent{Id: uuid.New(), State: 200, SubmissionEventMeta: f.meta(uuid.New())})
	own := uuid.New()
	f.publish(t, submissionsmodel.SubmissionEventCompleted, &submissionsmodel.SubmissionCompletedEvent{Id: own, State: 200, SubmissionEventMeta: f.meta(f.stub.user.Id)})
	// Participant-scoped submissions of others must not reach an upsolver, so the first submission frame is its own.
	_, ownPayload := readSubmissionPayload(t, conn)
	require.Equal(t, own.String(), ownPayload["id"])
}

func TestInvalidSessionNeverDowngradesToPublicGuest(t *testing.T) {
	f := newWSFixture(t)

	f.stub.authErr = pkg.ErrUnauthenticated
	conn, response, err := f.dial(t, f.path("submissions"), true)
	require.Error(t, err)
	require.Nil(t, conn)
	require.Equal(t, 401, response.StatusCode)
	require.NoError(t, response.Body.Close())
}

func TestContestsRejectsSubmissionParams(t *testing.T) {
	f := newWSFixture(t)
	for _, path := range []string{
		"/ws/contests",
		fmt.Sprintf("/ws/contests?contestId=%s&userId=%s", f.stub.contest.ID, uuid.New()),
	} {
		conn, response, err := f.dial(t, path, true)
		require.Error(t, err, path)
		require.Nil(t, conn)
		require.Equal(t, http.StatusBadRequest, response.StatusCode, path)
		require.NoError(t, response.Body.Close())
	}
}
