//go:build integration

package integration

import (
	"context"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"time"
	"uuid"

	access "github.com/brawler2011/gate/backend/internal/access"
	accessmodel "github.com/brawler2011/gate/backend/internal/access/model"
	contestsmodel "github.com/brawler2011/gate/backend/internal/contests/model"
	identity "github.com/brawler2011/gate/backend/internal/identity"
	organizationsmodel "github.com/brawler2011/gate/backend/internal/organizations/model"
	pgstore "github.com/brawler2011/gate/backend/internal/postgres"
	submissionsmodel "github.com/brawler2011/gate/backend/internal/submissions/model"
	"github.com/brawler2011/gate/backend/internal/transport/middleware"
	"github.com/brawler2011/gate/backend/internal/transport/ws/observer"
	"github.com/gorilla/websocket"
)

func (s *IntegrationTestSuite) TestObserverRoleSourcesAndRevocation() {
	suffix := uuid.New().String()[:8]
	owner := s.createUser("ws_owner_"+suffix, accessmodel.UserRoleUser)
	orgOwner := s.createUser("ws_org_owner_"+suffix, accessmodel.UserRoleUser)
	org := s.createOrganization("ws-"+suffix, "Observer", orgOwner.Id)
	contestID := uuid.New()
	start := time.Now().Add(-time.Hour)
	s.Require().NoError(s.createContest(contestsmodel.CreateContestParams{ID: contestID, OrganizationID: org.ID, Login: "ws-" + suffix, Title: "Observer", Visibility: contestsmodel.ContestVisibilityPrivate, StartTime: &start}, owner.Id))
	frozen := contestsmodel.FreezeStatusFrozen
	s.Require().NoError(s.contestsRepo.UpdateContest(s.ctx, contestsmodel.ContestUpdateInput{ID: contestID, Settings: contestsmodel.ContestSettingsPatch{FreezeStatus: &frozen}}))
	authRepo := pgstore.NewAuthRepo(s.dbPool)
	tx := pgstore.NewIdentityTransactions(s.dbPool)
	auth := identity.NewAuthUseCase(s.usersRepo, authRepo, tx, nil, nil)
	loader := pgstore.NewAccess(s.dbPool)
	hub := observer.NewHub(s.contestsRepo)
	contestHub := observer.NewContestsHub()
	ws := observer.NewObserver(hub, contestHub, observer.NewImportsHub(), middleware.AuthMiddleware(auth, nil, middleware.ResponseErrorHandler(slog.Default())), auth, loader, nil)
	ctx, cancel := context.WithCancel(s.ctx)
	var workers sync.WaitGroup
	defer workers.Wait()
	defer cancel()
	ready := make(chan struct{}, 1)
	var notifyMu sync.Mutex
	var notifyWaiters []func(string)
	waitNotify := func(want string) func() {
		ch := make(chan struct{}, 1)
		notifyMu.Lock()
		notifyWaiters = append(notifyWaiters, func(target string) {
			if target == want {
				select {
				case ch <- struct{}{}:
				default:
				}
			}
		})
		notifyMu.Unlock()
		return func() {
			select {
			case <-ch:
			case <-time.After(5 * time.Second):
				s.FailNowf("timed out waiting for access notification", "target=%s", want)
			}
		}
	}
	workers.Go(func() {
		_ = pgstore.ListenAccess(ctx, s.dbPool, func(active bool) {
			ws.AccessReady(active)
			if active {
				select {
				case ready <- struct{}{}:
				default:
				}
			}
		}, func(target string) {
			ws.Invalidate(target)
			notifyMu.Lock()
			waiters := slices.Clone(notifyWaiters)
			notifyMu.Unlock()
			for _, fn := range waiters {
				fn(target)
			}
		})
	})
	select {
	case <-ready:
	case <-time.After(5 * time.Second):
		s.FailNow("access listener did not start")
	}
	server := httptest.NewServer(ws.Handler())
	defer server.Close()
	team, err := s.teamsRepo.CreateTeam(s.ctx, &organizationsmodel.CreateTeamInput{OrganizationID: org.ID, Name: "WS team", Slug: "ws-" + suffix})
	s.Require().NoError(err)
	s.Require().NoError(s.contestsRepo.CreateContestTeam(s.ctx, contestID, team.ID, accessmodel.ContestModerator))
	for _, source := range []string{"global admin", "contest owner", "organization admin", "organization owner", "direct moderator", "team moderator", "participant", "stranger"} {
		s.Run(source, func() {
			user := owner
			if source == "organization owner" {
				user = orgOwner
			}
			if source != "contest owner" && source != "organization owner" {
				role := accessmodel.UserRoleUser
				if source == "global admin" {
					role = accessmodel.UserRoleAdmin
				}
				user = s.createUser("ws_"+strings.ReplaceAll(source, " ", "_")+"_"+suffix, role)
			}
			switch source {
			case "organization admin":
				await := waitNotify("user:" + user.Id.String())
				s.Require().NoError(s.organizationsRepo.AddMember(s.ctx, org.ID, user.Id, accessmodel.OrganizationAdmin))
				await()
			case "direct moderator":
				await := waitNotify("user:" + user.Id.String())
				s.Require().NoError(s.contestsRepo.CreateContestMember(s.ctx, &contestsmodel.CreateContestMemberParams{ContestId: contestID, UserId: user.Id, Role: accessmodel.ContestModerator}))
				await()
			case "participant":
				await := waitNotify("user:" + user.Id.String())
				s.Require().NoError(s.contestsRepo.CreateContestMember(s.ctx, &contestsmodel.CreateContestMemberParams{ContestId: contestID, UserId: user.Id, Role: accessmodel.ContestParticipant}))
				await()
			case "team moderator":
				await := waitNotify("user:" + user.Id.String())
				s.Require().NoError(s.teamsRepo.AddTeamMember(s.ctx, team.ID, user.Id, accessmodel.TeamMember))
				await()
			}
			sessionID := uuid.New()
			s.Require().NoError(authRepo.CreateSession(s.ctx, sessionID, user.Id, time.Now().Add(40*time.Minute)))
			headers := http.Header{"Cookie": []string{"session_id=" + sessionID.String()}}
			conn, resp, dialErr := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(server.URL, "http")+"/ws/submissions?contestId="+contestID.String(), headers)
			if resp != nil {
				s.Require().NoError(resp.Body.Close())
			}
			if source == "stranger" {
				s.Require().Error(dialErr)
				s.Require().Equal(403, resp.StatusCode)
				return
			}
			s.Require().NoError(dialErr)
			defer conn.Close()
			meta := submissionsmodel.SubmissionEventMeta{ContestId: &contestID, UserId: &owner.Id, Kind: submissionsmodel.KindContest, CreatedAt: time.Now()}
			completedEvent := submissionsmodel.SubmissionCompletedEvent{SubmissionEventMeta: meta, Id: uuid.New(), State: 200, Score: 100}
			createdEvent := submissionsmodel.SubmissionCreatedEvent{SubmissionEventMeta: meta, Id: completedEvent.Id, State: 1}
			if source == "participant" {
				s.Require().NoError(hub.Handle(s.ctx, submissionsmodel.SubmissionEventCreated, &createdEvent))
			} else {
				s.Require().NoError(hub.Handle(s.ctx, submissionsmodel.SubmissionEventCompleted, &completedEvent))
			}
			s.Require().NoError(conn.SetReadDeadline(time.Now().Add(3 * time.Second)))
			var msg struct {
				EventType string         `json:"event_type"`
				Payload   map[string]any `json:"payload"`
			}
			s.Require().NoError(conn.ReadJSON(&msg))
			if source == "participant" {
				// Monitor access alone cannot reveal moderator-only submission events.
				s.Require().Equal("scoreboard.updated", msg.EventType)
				s.Require().Equal(contestID.String(), msg.Payload["contest_id"])
				s.Require().NotContains(msg.Payload, "id")
				s.Require().NotContains(msg.Payload, "state")
			} else {
				s.Require().InDelta(200, msg.Payload["state"], 0)
			}
			granted, accessErr := access.Contest(accessmodel.WithUser(s.ctx, user), loader, contestID, accessmodel.ContestView)
			s.Require().NoError(accessErr)
			if granted.Can(accessmodel.ContestViewScoreboard) && source != "participant" {
				s.Require().NoError(conn.ReadJSON(&msg))
				s.Require().Equal("scoreboard.updated", msg.EventType)
				s.Require().Equal(contestID.String(), msg.Payload["contest_id"])
			}
			if source == "direct moderator" {
				s.Require().NoError(s.contestsRepo.UpdateContestMember(s.ctx, contestID, user.Id, accessmodel.ContestParticipant))
				_, _, closed := conn.ReadMessage()
				s.Require().True(websocket.IsCloseError(closed, websocket.CloseTryAgainLater), "%v", closed)
				var response *http.Response
				conn, response, dialErr = websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(server.URL, "http")+"/ws/submissions?contestId="+contestID.String(), headers)
				s.Require().NoError(dialErr)
				s.Require().NoError(response.Body.Close())
				defer conn.Close()
				s.Require().NoError(hub.Handle(s.ctx, submissionsmodel.SubmissionEventCreated, &createdEvent))
				s.Require().NoError(conn.SetReadDeadline(time.Now().Add(3 * time.Second)))
				// Decoding into a fresh struct prevents absent fields from surviving a previous frame.
				var downgraded struct {
					EventType string         `json:"event_type"`
					Payload   map[string]any `json:"payload"`
				}
				s.Require().NoError(conn.ReadJSON(&downgraded))
				s.Equal("scoreboard.updated", downgraded.EventType)
				s.Equal(contestID.String(), downgraded.Payload["contest_id"])
				s.NotContains(downgraded.Payload, "id")
				s.NotContains(downgraded.Payload, "state")
			}
			if source == "participant" {
				thaw := contestsmodel.FreezeStatusUnfrozen
				s.Require().NoError(s.contestsRepo.UpdateContest(s.ctx, contestsmodel.ContestUpdateInput{ID: contestID, Settings: contestsmodel.ContestSettingsPatch{FreezeStatus: &thaw}}))
				_, _, closed := conn.ReadMessage()
				s.Require().True(websocket.IsCloseError(closed, websocket.CloseTryAgainLater), "%v", closed)
				return
			}
			expected := websocket.ClosePolicyViolation
			if source == "team moderator" {
				s.Require().NoError(s.teamsRepo.RemoveTeamMember(s.ctx, team.ID, user.Id))
				expected = websocket.CloseTryAgainLater
			} else {
				s.Require().NoError(authRepo.DeleteSession(s.ctx, sessionID))
			}
			_, _, readErr := conn.ReadMessage()
			s.Require().True(websocket.IsCloseError(readErr, expected), "%v", readErr)
		})
	}
}
